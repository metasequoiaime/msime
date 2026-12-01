use super::*;

fn provider(path: &Path) -> (HostClipboardProvider, Rc<RefCell<ClipboardCommandState>>) {
    let state = Rc::new(RefCell::new(ClipboardCommandState::new(
        Some(path.to_owned()),
        true,
        50,
        false,
    )));
    (HostClipboardProvider::new(Rc::clone(&state)), state)
}

fn query(provider: &mut HostClipboardProvider, argument: &str) -> Vec<String> {
    let mut rows = Vec::new();
    provider.provide(argument, &mut rows);
    rows.into_iter().map(|row| row.commit).collect()
}

#[test]
fn filtering_reuses_history_and_observes_changed_and_deleted_files() {
    let root = tempfile::tempdir().unwrap();
    let path = root.path().join("clipboard_history.json");
    std::fs::write(&path, r#"["synthetic-FOO", "synthetic-bar"]"#).unwrap();
    let (mut provider, state) = provider(&path);

    assert_eq!(query(&mut provider, ""), ["synthetic-FOO", "synthetic-bar"]);
    for argument in ["f", "fo", "foo", "", "bar"] {
        assert!(!query(&mut provider, argument).is_empty());
    }
    assert_eq!(state.borrow().history_loads, 1);

    // 只改变 mtime、保留长度也要重载；不依赖文件系统时间戳的粒度或等待。
    std::fs::write(&path, r#"["synthetic-NEW", "synthetic-bar"]"#).unwrap();
    let modified = state.borrow().history.as_ref().unwrap().version.modified;
    std::fs::File::options()
        .write(true)
        .open(&path)
        .unwrap()
        .set_modified(modified + std::time::Duration::from_secs(2))
        .unwrap();
    assert_eq!(query(&mut provider, "new"), ["synthetic-NEW"]);
    assert_eq!(state.borrow().history_loads, 2);

    // 只改变长度、保留 mtime 也要重载。
    let modified = state.borrow().history.as_ref().unwrap().version.modified;
    std::fs::write(&path, r#"["synthetic-longer-new-value"]"#).unwrap();
    std::fs::File::options()
        .write(true)
        .open(&path)
        .unwrap()
        .set_modified(modified)
        .unwrap();
    assert_eq!(query(&mut provider, "new"), ["synthetic-longer-new-value"]);
    assert_eq!(state.borrow().history_loads, 3);

    std::fs::write(&path, "invalid synthetic document").unwrap();
    assert!(query(&mut provider, "").is_empty());
    assert!(state.borrow().history.is_none());
    std::fs::remove_file(&path).unwrap();
    assert!(query(&mut provider, "").is_empty());
    std::fs::write(&path, r#"["synthetic-restored"]"#).unwrap();
    assert_eq!(query(&mut provider, ""), ["synthetic-restored"]);
}

#[test]
fn path_preferences_and_privacy_changes_discard_cached_history() {
    let root = tempfile::tempdir().unwrap();
    let path = root.path().join("clipboard_history.json");
    let other = root.path().join("other.json");
    std::fs::write(&path, r#"["synthetic-first"]"#).unwrap();
    std::fs::write(&other, r#"["synthetic-other"]"#).unwrap();
    let (mut provider, state) = provider(&path);
    assert_eq!(query(&mut provider, ""), ["synthetic-first"]);
    state.borrow_mut().path = Some(other);
    assert_eq!(query(&mut provider, ""), ["synthetic-other"]);
    assert_eq!(state.borrow().history_loads, 2);

    state.borrow_mut().set_preferences(true, 100);
    assert!(state.borrow().history.is_none());
    assert_eq!(query(&mut provider, ""), ["synthetic-other"]);
    state.borrow_mut().set_preferences(false, 100);
    assert!(state.borrow().history.is_none());
    assert!(query(&mut provider, "").is_empty());
    state.borrow_mut().set_preferences(true, 100);
    assert_eq!(query(&mut provider, ""), ["synthetic-other"]);
    state.borrow_mut().set_private_session(true);
    assert!(state.borrow().history.is_none());
    assert!(query(&mut provider, "").is_empty());
    state.borrow_mut().set_private_session(false);
    assert_eq!(query(&mut provider, ""), ["synthetic-other"]);
    state.borrow_mut().attach_lifecycle();
    assert!(state.borrow().history.is_none());
    assert!(query(&mut provider, "").is_empty());
    state.borrow_mut().traits_reported(TRAIT_KNOWN);
    assert_eq!(query(&mut provider, ""), ["synthetic-other"]);
    state
        .borrow_mut()
        .traits_reported(TRAIT_KNOWN | TRAIT_SECURE);
    assert!(state.borrow().history.is_none());
    assert!(query(&mut provider, "").is_empty());
}

#[cfg(unix)]
#[test]
fn replacing_history_with_symlink_discards_cached_rows() {
    let root = tempfile::tempdir().unwrap();
    let path = root.path().join("clipboard_history.json");
    let other = root.path().join("other.json");
    std::fs::write(&path, r#"["synthetic-first"]"#).unwrap();
    std::fs::write(&other, r#"["synthetic-other"]"#).unwrap();
    let (mut provider, state) = provider(&path);
    assert_eq!(query(&mut provider, ""), ["synthetic-first"]);
    std::fs::remove_file(&path).unwrap();
    std::os::unix::fs::symlink(other, &path).unwrap();
    assert!(query(&mut provider, "").is_empty());
    assert!(state.borrow().history.is_none());
}
