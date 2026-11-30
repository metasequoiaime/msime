use super::*;

#[test]
fn a_discarded_refresh_invalidates_the_previous_same_user_generation() {
    discarded_refresh_generation(false);
}

#[test]
fn a_discarded_refresh_does_not_publish_a_new_login_when_generation_is_exhausted() {
    discarded_refresh_generation(true);
}

fn discarded_refresh_generation(exhausted: bool) {
    let directory = tempfile::tempdir().unwrap();
    session_file(directory.path())
        .save(&SavedAccountSession {
            tokens: tokens(b'a', b'b', 900),
            expires_at_unix_ms: valid_future_expiry(),
            session_id: Some(uuid::Uuid::nil()),
        })
        .unwrap();
    let mut backend = RotatingBackend::new(&token(b'b'));
    let other = directory.path().to_path_buf();
    backend.during_refresh = Some(Arc::new(move || {
        // 刷新成功后的防护本来就要处理不遵守刷新锁的写入方；同账号的新登录也必须作废旧代次。
        session_file(&other)
            .save(&SavedAccountSession {
                tokens: tokens(b'e', b'f', 900),
                expires_at_unix_ms: valid_future_expiry(),
                session_id: Some(
                    uuid::Uuid::parse_str("00000000-0000-4000-8000-000000000002").unwrap(),
                ),
            })
            .unwrap();
    }));
    let session = BackendAccountSession::new(backend, session_file(directory.path()));
    if exhausted {
        session.set_generation_for_test(u64::MAX - 1);
    }
    let (user_id, access, generation) = session.credentials_with_generation(None, None).unwrap();
    let expected = if exhausted {
        AccountError::Unavailable
    } else {
        AccountError::Cancelled
    };
    assert_eq!(session.access_token(Some(&access)), Err(expected.clone()));
    let mut wrote = false;
    assert_eq!(
        session.with_generation(generation, Some(&user_id), || {
            wrote = true;
            Ok(())
        }),
        Err(expected)
    );
    assert!(!wrote);
}
