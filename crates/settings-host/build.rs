//! The release date `YYYY-MM-DD` the NSGo about page writes after the version, baked in as `MSIME_APP_RELEASE_DATE` and handed to the dispatcher's `support.app_info` at init (`msime_host_api::dispatch::set_release_date`).
//!
//! Ported from the Tauri shell's build script (apps/desktop/src-tauri/build.rs, `bake_release_date`), with the same sources in the same order: `MSIME_RELEASE_DATE` given by the release script (a container build has no `.git`, so the script on the host computes it and passes it in); `platforms/<os>/release-date.txt` of the platform being built, which scripts that make source tarballs write and the repository does not hold; the commit date of the source tree's HEAD (`git log -1 --format=%cs`), which is the release day since the release workflow builds from the release merge on main. With none of them it is the empty string and the page shows the version alone.
//!
//! It lives here, in the library the desktop settings app loads, and not in msime-host-api: watching git HEAD there would rebuild that crate and everything above it after every commit.

use std::{env, fs, path::Path, process::Command};

fn bake_release_date() {
    println!("cargo:rerun-if-env-changed=MSIME_RELEASE_DATE");
    let manifest = env::var("CARGO_MANIFEST_DIR").expect("cargo sets CARGO_MANIFEST_DIR");
    let root = Path::new(&manifest).join("../..");
    let date = explicit_release_date()
        .or_else(|| release_date_file(&root))
        .or_else(|| git_commit_date(&root))
        .unwrap_or_default();
    println!("cargo:rustc-env=MSIME_APP_RELEASE_DATE={date}");
}

/// The shape the about page accepts: a four-digit year, month 01-12 and day 01-31.
fn is_release_date(value: &str) -> bool {
    let bytes = value.as_bytes();
    let shaped = bytes.len() == 10
        && bytes.iter().enumerate().all(|(index, byte)| match index {
            4 | 7 => *byte == b'-',
            _ => byte.is_ascii_digit(),
        });
    shaped
        && (1..=12).contains(&value[5..7].parse::<u8>().unwrap_or(0))
        && (1..=31).contains(&value[8..10].parse::<u8>().unwrap_or(0))
}

/// An explicit date that is malformed fails the build: it only comes from the release script and workflow, and dropping it quietly would ship a package without its date unnoticed. An empty value counts as none.
fn explicit_release_date() -> Option<String> {
    let value = env::var("MSIME_RELEASE_DATE").ok()?;
    let value = value.trim();
    if value.is_empty() {
        return None;
    }
    assert!(
        is_release_date(value),
        "MSIME_RELEASE_DATE must be YYYY-MM-DD, not {value:?}"
    );
    Some(value.to_owned())
}

/// The `release-date.txt` of the platform being built in a source tarball, the platform chosen as for `version.txt`. Only the three desktops have one.
fn release_date_file(root: &Path) -> Option<String> {
    let platform = match env::var("CARGO_CFG_TARGET_OS").ok()?.as_str() {
        "macos" => "macos",
        "linux" => "linux",
        "windows" => "windows",
        _ => return None,
    };
    let file = root
        .join("platforms")
        .join(platform)
        .join("release-date.txt");
    let text = fs::read_to_string(&file).ok()?;
    // Registered only when the file exists: registering a missing file would rerun this script on every build.
    println!("cargo:rerun-if-changed={}", file.display());
    let value = text.trim();
    assert!(
        is_release_date(value),
        "{} must hold YYYY-MM-DD, not {value:?}",
        file.display()
    );
    Some(value.to_owned())
}

fn git(root: &Path, args: &[&str]) -> Option<String> {
    let output = Command::new("git")
        .arg("-C")
        .arg(root)
        .args(args)
        .output()
        .ok()?;
    if !output.status.success() {
        return None;
    }
    let text = String::from_utf8(output.stdout).ok()?;
    Some(text.trim().to_owned()).filter(|text| !text.is_empty())
}

/// The commit date of the source tree's HEAD; None without git, outside a repository, or when the git in a container does not accept the checkout (a worktree whose `.git` points at a host path, a different owner).
fn git_commit_date(root: &Path) -> Option<String> {
    // Only this source tree's own repository counts: sources unpacked inside another checkout (src/ under an AUR package repository) would find that repository, whose commit date has nothing to do with this release.
    let toplevel = git(root, &["rev-parse", "--show-toplevel"])?;
    if fs::canonicalize(toplevel).ok()? != fs::canonicalize(root).ok()? {
        return None;
    }
    // Committing, switching branches and resetting rewrite HEAD, its reflog or the branch file it points at; watching those keeps the date current, and cargo does not rerun this script while their contents stay.
    watch_git_path(root, "HEAD");
    watch_git_path(root, "logs/HEAD");
    if let Some(branch) = git(root, &["symbolic-ref", "-q", "HEAD"]) {
        watch_git_path(root, &branch);
    }
    let date = git(root, &["log", "-1", "--format=%cs"])?;
    is_release_date(&date).then_some(date)
}

fn watch_git_path(root: &Path, name: &str) {
    let Some(path) = git(root, &["rev-parse", "--git-path", name]) else {
        return;
    };
    // `--git-path` answers a path relative to the `-C` directory or an absolute one, and join is right for both. A branch packed into packed-refs has no file of its own and is not registered.
    let path = root.join(path);
    if path.is_file() {
        println!("cargo:rerun-if-changed={}", path.display());
    }
}

fn main() {
    bake_release_date();
}
