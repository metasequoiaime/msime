//! `quiesce::quiesce_state` against the reader cases of `platforms/common/tests/dictionary_quiesce_lease.cpp`: the format cases of `dictionary_quiesce_lease_live`, and on the file system the missing, relative, staged, FIFO, hard-linked, symlinked and oversized leases. The writer half of that test (raise and lower) belongs to client-services and is not ported.

use msime_engine_runtime::quiesce::{
    lease_live, quiesce_state, quiesce_state_at, LEASE_NAME, MAX_LEASE_BYTES,
};
use std::path::Path;

fn write_lease(directory: &Path, contents: &[u8]) {
    std::fs::write(directory.join(LEASE_NAME), contents).unwrap();
}

#[test]
fn the_format_matches_the_cpp_reader() {
    assert!(lease_live(b"1010000", 1_000_000));
    assert!(lease_live(b"1010000\n", 1_000_000));
    assert!(lease_live(b"1030000", 1_000_000));
    // Expired, or further out than any real lease (a clock jump or a stray file), is ignored.
    assert!(!lease_live(b"1000000", 1_000_000));
    assert!(!lease_live(b"999999", 1_000_000));
    assert!(!lease_live(b"1030001", 1_000_000));
    assert!(!lease_live(b"", 1_000_000));
    assert!(!lease_live(b"10x0000", 1_000_000));
    assert!(!lease_live(b"-1010000", 1_000_000));
    assert!(!lease_live(b"99999999999999999999999", 1_000_000));
    // Only the first line counts: every writer puts its owner line after the expiry.
    assert!(lease_live(b"1030000\n999 0\n", 1_000_000));
    assert!(!lease_live(b"\n1030000", 1_000_000));
    assert!(!lease_live(b"1030000 \n", 1_000_000));
}

#[test]
fn no_lease_and_unusable_paths_are_not_quiesced() {
    let root = tempfile::tempdir().unwrap();
    assert!(!quiesce_state_at(root.path(), 1_000_000));
    assert!(!quiesce_state_at(Path::new(""), 1_000_000));
    assert!(!quiesce_state_at(Path::new("relative"), 1_000_000));
    assert!(!quiesce_state(root.path()));
}

#[test]
fn a_live_lease_quiesces_until_it_expires() {
    let root = tempfile::tempdir().unwrap();
    write_lease(root.path(), b"1005000");
    assert!(quiesce_state_at(root.path(), 1_000_000));
    let mut trailing = root.path().as_os_str().to_owned();
    trailing.push("/");
    assert!(quiesce_state_at(Path::new(&trailing), 1_000_000));
    assert!(!quiesce_state_at(root.path(), 1_006_000));
    // The bound the C++ test checks on a lease raised at 1000000.
    write_lease(root.path(), b"1030000\nwriter 1\n");
    assert!(quiesce_state_at(root.path(), 1_000_000));
    assert!(quiesce_state_at(root.path(), 1_029_999));
    assert!(!quiesce_state_at(root.path(), 1_030_000));
}

#[test]
fn a_staged_lease_is_not_the_lease() {
    let root = tempfile::tempdir().unwrap();
    std::fs::write(root.path().join(format!("{LEASE_NAME}.4242")), b"1030000\n").unwrap();
    assert!(!quiesce_state_at(root.path(), 1_000_000));
}

#[test]
fn an_oversized_lease_is_read_only_from_its_start() {
    let root = tempfile::tempdir().unwrap();
    write_lease(root.path(), &vec![b'x'; MAX_LEASE_BYTES as usize + 1]);
    assert!(!quiesce_state_at(root.path(), 1_000_000));
    let mut long = b"1030000\n".to_vec();
    long.resize(MAX_LEASE_BYTES as usize * 4, b'y');
    write_lease(root.path(), &long);
    assert!(quiesce_state_at(root.path(), 1_000_000));
}

#[cfg(unix)]
#[test]
fn a_planted_fifo_is_rejected_without_blocking() {
    let root = tempfile::tempdir().unwrap();
    let path = root.path().join(LEASE_NAME);
    let made = std::process::Command::new("mkfifo")
        .arg(&path)
        .status()
        .unwrap();
    assert!(made.success());
    assert!(!quiesce_state_at(root.path(), 1_000_000));
}

#[cfg(unix)]
#[test]
fn a_hard_linked_lease_is_not_a_lease() {
    let outside = tempfile::tempdir().unwrap();
    let root = tempfile::tempdir().unwrap();
    let target = outside.path().join("target");
    std::fs::write(&target, b"1030000\n").unwrap();
    std::fs::hard_link(&target, root.path().join(LEASE_NAME)).unwrap();
    assert!(!quiesce_state_at(root.path(), 1_000_000));
    assert!(target.exists());
}

#[cfg(unix)]
#[test]
fn a_symlinked_lease_or_user_data_is_not_followed() {
    use std::os::unix::fs::symlink;

    let outside = tempfile::tempdir().unwrap();
    std::fs::write(outside.path().join(LEASE_NAME), b"1005000\n").unwrap();
    let links = tempfile::tempdir().unwrap();
    // The user data directory itself is a symbolic link.
    let linked = links.path().join("linked-user-data");
    symlink(outside.path(), &linked).unwrap();
    assert!(!quiesce_state_at(&linked, 1_000_000));
    // An ancestor of the user data directory is a symbolic link.
    std::fs::create_dir(outside.path().join("data")).unwrap();
    std::fs::write(outside.path().join("data").join(LEASE_NAME), b"1005000\n").unwrap();
    assert!(!quiesce_state_at(&linked.join("data"), 1_000_000));
    // The lease is a symbolic link to a live lease elsewhere.
    let root = tempfile::tempdir().unwrap();
    symlink(
        outside.path().join(LEASE_NAME),
        root.path().join(LEASE_NAME),
    )
    .unwrap();
    assert!(!quiesce_state_at(root.path(), 1_000_000));
    // The same leases read directly are live, so the links are what is refused.
    assert!(quiesce_state_at(outside.path(), 1_000_000));
    assert!(quiesce_state_at(&outside.path().join("data"), 1_000_000));
}
