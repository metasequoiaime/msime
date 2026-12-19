use super::*;
use crate::voice::local_models::Fetched;
use std::cell::RefCell;

const BODY: &[u8] = b"MZ synthetic installer bytes";
const NAME: &str = "MetasequoiaIME-Full_Setup_v9.9.9.exe";
const ORIGIN: &str = "https://github.com/metasequoiaime/msime/releases/download/windows-v9.9.9/MetasequoiaIME-Full_Setup_v9.9.9.exe";

/// 按地址前缀给字节，记下每次请求的地址和起点；没有登记的源当作连不上。
#[derive(Default)]
struct Sources {
    bodies: Vec<(&'static str, Vec<u8>)>,
    requests: RefCell<Vec<(String, u64)>>,
}

impl Sources {
    fn origin(body: &[u8]) -> Self {
        Self {
            bodies: vec![("https://github.com/", body.to_vec())],
            ..Self::default()
        }
    }
}

impl Fetcher for Sources {
    fn fetch<'a>(&'a self, url: &str, offset: u64) -> Result<Fetched<'a>, LocalModelError> {
        self.requests.borrow_mut().push((url.to_owned(), offset));
        let (_, body) = self
            .bodies
            .iter()
            .find(|(prefix, _)| url.starts_with(prefix))
            .ok_or_else(|| LocalModelError::Network("unreachable".into()))?;
        Ok(Fetched {
            reader: Box::new(&body[offset as usize..]),
            offset,
        })
    }
}

fn installer() -> Installer {
    Installer {
        release_url: format!("{RELEASE_PAGE}windows-v9.9.9"),
        name: NAME.into(),
        size: BODY.len() as u64,
        sha256: hex::encode(Sha256::digest(BODY)),
    }
}

fn run(
    directory: &Path,
    installer: &Installer,
    sources: &Sources,
) -> Result<PathBuf, UpdateDownloadError> {
    download_with(
        directory,
        installer,
        &[],
        sources,
        &mut |_| {},
        &AtomicBool::new(false),
    )
}

fn files(directory: &Path) -> Vec<String> {
    let mut names: Vec<String> = fs::read_dir(directory)
        .unwrap()
        .map(|entry| entry.unwrap().file_name().into_string().unwrap())
        .collect();
    names.sort();
    names
}

#[test]
fn a_verified_installer_is_published_after_trying_the_project_mirror() {
    let temporary = tempfile::tempdir().unwrap();
    // 更新目录还不存在时自己建。
    let directory = temporary.path().join("MSIME").join("update");
    let sources = Sources::origin(BODY);
    let mut reported = Vec::new();
    let path = download_with(
        &directory,
        &installer(),
        &[],
        &sources,
        &mut |bytes| reported.push(bytes),
        &AtomicBool::new(false),
    )
    .unwrap();
    assert_eq!(path, directory.join("installers").join(NAME));
    assert_eq!(fs::read(&path).unwrap(), BODY);
    assert_eq!(reported.last(), Some(&(BODY.len() as u64)));
    assert_eq!(
        *sources.requests.borrow(),
        [
            (format!("https://dl.msime.app/gh/{ORIGIN}"), 0),
            (ORIGIN.to_owned(), 0)
        ]
    );
    assert_eq!(files(&directory), ["installers", LOCK_FILE]);

    // 再点一次只核对本地文件，不联网。
    let offline = Sources::default();
    assert_eq!(run(&directory, &installer(), &offline).unwrap(), path);
    assert!(offline.requests.borrow().is_empty());
}

#[test]
fn a_tampered_or_older_installer_is_replaced() {
    let temporary = tempfile::tempdir().unwrap();
    let directory = temporary.path();
    let path = run(directory, &installer(), &Sources::origin(BODY)).unwrap();
    // 长度相同、内容被换掉的文件不能当成已经下好。
    let mut tampered = BODY.to_vec();
    tampered[0] ^= 1;
    fs::write(&path, &tampered).unwrap();
    fs::write(directory.join("installers/older.exe"), b"old").unwrap();
    run(directory, &installer(), &Sources::origin(BODY)).unwrap();
    assert_eq!(fs::read(&path).unwrap(), BODY);
    assert_eq!(files(&directory.join("installers")), [NAME]);
}

#[test]
fn bytes_that_do_not_match_the_release_are_never_published() {
    let temporary = tempfile::tempdir().unwrap();
    let mut wrong = BODY.to_vec();
    wrong[3] ^= 1;
    assert_eq!(
        run(temporary.path(), &installer(), &Sources::origin(&wrong)),
        Err(UpdateDownloadError::Integrity)
    );
    assert!(files(&temporary.path().join("installers")).is_empty());
    assert_eq!(
        run(temporary.path(), &installer(), &Sources::default()),
        Err(UpdateDownloadError::Network)
    );
}

#[test]
fn cancelling_keeps_what_was_downloaded_for_the_next_attempt() {
    let temporary = tempfile::tempdir().unwrap();
    let cancel = AtomicBool::new(false);
    let sources = Sources::origin(BODY);
    let cancelled = download_with(
        temporary.path(),
        &installer(),
        &[],
        &sources,
        &mut |_| cancel.store(true, Ordering::Relaxed),
        &cancel,
    );
    assert_eq!(cancelled, Err(UpdateDownloadError::Cancelled));
    assert!(files(&temporary.path().join("installers")).is_empty());
    assert_eq!(files(&temporary.path().join(".partial-installer")).len(), 1);
    run(temporary.path(), &installer(), &Sources::origin(BODY)).unwrap();
}

#[test]
fn only_assets_of_this_repository_are_downloaded() {
    let temporary = tempfile::tempdir().unwrap();
    let valid = installer();
    let with = |change: &dyn Fn(&mut Installer)| {
        let mut changed = valid.clone();
        change(&mut changed);
        changed
    };
    for invalid in [
        with(&|it| {
            it.release_url = "https://github.com/someone/msime/releases/tag/windows-v9.9.9".into()
        }),
        with(&|it| it.release_url = format!("{RELEASE_PAGE}../../evil")),
        with(&|it| it.release_url = RELEASE_PAGE.into()),
        with(&|it| it.name = "../setup.exe".into()),
        with(&|it| it.name = ".hidden.exe".into()),
        with(&|it| it.name = "setup.exe?x".into()),
        with(&|it| it.size = 0),
        with(&|it| it.size = MAX_INSTALLER_BYTES + 1),
        with(&|it| it.sha256 = valid.sha256.to_uppercase()),
        with(&|it| it.sha256.clear()),
    ] {
        let sources = Sources::origin(BODY);
        assert_eq!(
            run(temporary.path(), &invalid, &sources),
            Err(UpdateDownloadError::Invalid),
            "{invalid:?}"
        );
        assert!(sources.requests.borrow().is_empty());
    }
}

#[test]
fn a_second_download_into_the_same_directory_is_refused() {
    let temporary = tempfile::tempdir().unwrap();
    let root = open_private_directory(temporary.path()).unwrap();
    let held = ScopedFileLock::try_exclusive(
        open_private_lock_file_at(&root, OsStr::new(LOCK_FILE)).unwrap(),
    )
    .unwrap()
    .unwrap();
    assert_eq!(
        run(temporary.path(), &installer(), &Sources::origin(BODY)),
        Err(UpdateDownloadError::Busy)
    );
    drop(held);
    run(temporary.path(), &installer(), &Sources::origin(BODY)).unwrap();
}
