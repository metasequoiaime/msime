//! 合成网盘与可控时钟执行真实调度、加密和事务路径。
use super::*;
use std::sync::atomic::{AtomicU64, Ordering};

struct TestClock(AtomicU64);
impl TestClock {
    fn new() -> Arc<Self> {
        Arc::new(Self(AtomicU64::new(1_000_000)))
    }
    fn advance(&self, elapsed: u64) {
        self.0.fetch_add(elapsed, Ordering::SeqCst);
    }
}
impl Environment for TestClock {
    fn now_ms(&self) -> u64 {
        self.0.load(Ordering::SeqCst)
    }
    fn sleep(&self, duration: Duration) {
        self.advance(duration.as_millis() as u64);
    }
}

fn scheduled_service(
    root: &std::path::Path,
    drive: &Arc<Drive>,
    clock: &Arc<TestClock>,
) -> SettingsWebDav {
    let mut service = service(root, drive, "laptop");
    service.clock = clock.clone();
    service
}

#[test]
fn changes_debounce_across_restarts_and_local_only_fields_do_not_upload() {
    let root = tempfile::tempdir().unwrap();
    let drive = Arc::new(Drive::default());
    let clock = TestClock::new();
    let service = scheduled_service(root.path(), &drive, &clock);
    let settings = preferences(root.path(), "laptop");
    let first = service
        .run_scheduled(&settings, SettingsSyncTrigger::Manual)
        .unwrap();
    assert!(first.report.unwrap().unwrap().uploaded);
    assert!(!first.status.pending_changes);
    let requests = drive.0.lock().unwrap().requests.len();

    edit(&settings, |value| value.candidate_page_size = 9);
    let marked = service
        .run_scheduled(&settings, SettingsSyncTrigger::LocalChange)
        .unwrap();
    assert!(!marked.network && marked.status.pending_changes);
    assert_eq!(marked.next_check_ms, 60_000);
    assert_eq!(drive.0.lock().unwrap().requests.len(), requests);
    let restarted = scheduled_service(root.path(), &drive, &clock);
    clock.advance(59_999);
    assert!(
        !restarted
            .run_scheduled(&settings, SettingsSyncTrigger::Periodic)
            .unwrap()
            .network
    );
    clock.advance(1);
    let sent = restarted
        .run_scheduled(&settings, SettingsSyncTrigger::Periodic)
        .unwrap();
    assert!(sent.report.unwrap().unwrap().uploaded);
    assert!(!sent.status.pending_changes);

    let requests = drive.0.lock().unwrap().requests.len();
    edit(&settings, |value| {
        value.voice_input.asr_token = "synthetic-private-token".into()
    });
    let local = restarted
        .run_scheduled(&settings, SettingsSyncTrigger::LocalChange)
        .unwrap();
    assert!(!local.network && !local.status.pending_changes);
    assert_eq!(drive.0.lock().unwrap().requests.len(), requests);
}

#[test]
fn network_failures_persist_backoff_but_manual_retry_keeps_its_budget() {
    let root = tempfile::tempdir().unwrap();
    let drive = Arc::new(Drive::default());
    let clock = TestClock::new();
    let service = scheduled_service(root.path(), &drive, &clock);
    let settings = preferences(root.path(), "laptop");
    service
        .run_scheduled(&settings, SettingsSyncTrigger::Manual)
        .unwrap()
        .report
        .unwrap()
        .unwrap();
    drive.0.lock().unwrap().unauthorized = true;
    clock.advance(60_000);
    let failed = service
        .run_scheduled(&settings, SettingsSyncTrigger::Opened)
        .unwrap();
    assert!(failed.network);
    assert_eq!(failed.report.unwrap().unwrap_err(), "relay_unauthorized");
    assert_eq!(
        failed.status.last_error.as_deref(),
        Some("relay_unauthorized")
    );
    let requests = drive.0.lock().unwrap().requests.len();
    edit(&settings, |value| value.candidate_page_size = 9);
    clock.advance(60_000);
    let restarted = scheduled_service(root.path(), &drive, &clock);
    assert!(
        !restarted
            .run_scheduled(&settings, SettingsSyncTrigger::LocalChange)
            .unwrap()
            .network
    );
    assert_eq!(drive.0.lock().unwrap().requests.len(), requests);
    assert!(
        restarted
            .run_scheduled(&settings, SettingsSyncTrigger::Manual)
            .unwrap()
            .network
    );
    assert!(drive.0.lock().unwrap().requests.len() > requests);
}

#[test]
fn failed_requests_exhaust_the_persisted_budget_and_a_new_config_cannot_refill_it() {
    let root = tempfile::tempdir().unwrap();
    let drive = Arc::new(Drive::default());
    drive.0.lock().unwrap().unauthorized = true;
    let clock = TestClock::new();
    let service = scheduled_service(root.path(), &drive, &clock);
    let settings = preferences(root.path(), "laptop");
    for _ in 0..65 {
        service
            .run_scheduled(&settings, SettingsSyncTrigger::Manual)
            .unwrap();
    }
    assert_eq!(drive.0.lock().unwrap().requests.len(), 60);
    let mut restarted = scheduled_service(root.path(), &drive, &clock);
    restarted.config = RelayConfig::webdav(
        "https://other.example.test/dav",
        "other-synthetic-user",
        "synthetic-password",
    )
    .unwrap();
    let limited = restarted
        .run_scheduled(&settings, SettingsSyncTrigger::Manual)
        .unwrap();
    assert!(!limited.network);
    assert!(limited.status.budget_wait_until.is_some());
    assert_eq!(drive.0.lock().unwrap().requests.len(), 60);
    clock.advance(30 * 60 * 1000);
    assert!(
        restarted
            .run_scheduled(&settings, SettingsSyncTrigger::Manual)
            .unwrap()
            .network
    );
    assert_eq!(drive.0.lock().unwrap().requests.len(), 61);
}

#[test]
fn every_request_is_privately_charged_before_the_transport_sees_it() {
    struct Observed {
        drive: Arc<Drive>,
        file: PathBuf,
    }
    impl DavHttp for Observed {
        fn send(&self, request: &DavRequest<'_>) -> Result<DavResponse, RelayError> {
            let bytes = std::fs::read(&self.file).unwrap();
            let state: serde_json::Value = serde_json::from_slice(&bytes).unwrap();
            let charged = state["schedule"]["requests"].as_array().unwrap().len();
            assert_eq!(charged, self.drive.0.lock().unwrap().requests.len() + 1);
            assert!(!String::from_utf8_lossy(&bytes).contains("synthetic-password"));
            self.drive.send(request)
        }
    }
    let root = tempfile::tempdir().unwrap();
    let drive = Arc::new(Drive::default());
    let clock = TestClock::new();
    let mut service = scheduled_service(root.path(), &drive, &clock);
    service.http = Arc::new(Observed {
        drive: drive.clone(),
        file: service.directory.join("settings-sync-schedule"),
    });
    let result = service
        .run_scheduled(
            &preferences(root.path(), "laptop"),
            SettingsSyncTrigger::Manual,
        )
        .unwrap();
    assert!(result.report.unwrap().is_ok());
    assert!(!drive.0.lock().unwrap().requests.is_empty());
}

#[test]
fn a_new_edit_during_upload_remains_pending_instead_of_becoming_the_acknowledged_baseline() {
    let root = tempfile::tempdir().unwrap();
    let drive = Arc::new(Drive::default());
    let clock = TestClock::new();
    let service = scheduled_service(root.path(), &drive, &clock);
    let settings = preferences(root.path(), "laptop");
    let concurrent = preferences(root.path(), "laptop");
    drive.0.lock().unwrap().append_hook = Some(Box::new(move || {
        edit(&concurrent, |value| value.candidate_page_size = 9);
    }));
    let result = service
        .run_scheduled(&settings, SettingsSyncTrigger::Manual)
        .unwrap();
    assert!(result.report.unwrap().is_ok());
    assert!(result.status.pending_changes);
    assert_eq!(settings.load().unwrap().preferences.candidate_page_size, 9);
    assert_eq!(result.next_check_ms, 60_000);
}

/// 在日志末尾追加 `count` 次真实的设置修改，返回最后的候选个数。
fn append_edits(service: &SettingsWebDav, settings: &PreferencesStore, count: usize) -> usize {
    let mut size = 0;
    for step in 0..count {
        // 避开出厂值 6，末次修改一定与新设备的默认值不同。
        size = 7 + step % 3;
        edit(settings, |value| value.candidate_page_size = size as _);
        assert!(service.run(settings).unwrap().uploaded);
    }
    size
}

fn page_size(settings: &PreferencesStore) -> usize {
    settings.load().unwrap().preferences.candidate_page_size as usize
}

#[test]
fn a_history_longer_than_one_budget_window_is_joined_over_several_rounds() {
    let root = tempfile::tempdir().unwrap();
    let drive = Arc::new(Drive::default());
    let clock = TestClock::new();
    let laptop = service(root.path(), &drive, "laptop");
    let laptop_settings = preferences(root.path(), "laptop");
    laptop.run(&laptop_settings).unwrap();
    let expected = append_edits(&laptop, &laptop_settings, 80);

    let mut phone = service(root.path(), &drive, "phone");
    phone.clock = clock.clone();
    let phone_settings = preferences(root.path(), "phone");
    laptop.approve(&phone.devices().unwrap().device_id).unwrap();
    let mut rounds = 0;
    loop {
        rounds += 1;
        assert!(rounds <= 5, "加入一直没有完成");
        let run = phone
            .run_scheduled(&phone_settings, SettingsSyncTrigger::Manual)
            .unwrap();
        match run.report.unwrap() {
            Ok(report) => {
                assert!(report.downloaded && !report.uploaded);
                break;
            }
            Err(code) => assert_eq!(code, "webdav_rate_limited"),
        }
        clock.advance(30 * 60 * 1000);
    }
    assert!(rounds > 1);
    assert_eq!(page_size(&phone_settings), expected);
    assert!(!phone.directory.join("settings-sync-checkpoint").exists());
}

#[test]
fn a_checkpoint_does_not_hide_a_replaced_or_removed_history() {
    let root = tempfile::tempdir().unwrap();
    let drive = Arc::new(Drive::default());
    let clock = TestClock::new();
    let (laptop, mut phone, laptop_settings, phone_settings) = paired(root.path(), &drive);
    phone.clock = clock.clone();
    append_edits(&laptop, &laptop_settings, 80);
    let interrupted = phone
        .run_scheduled(&phone_settings, SettingsSyncTrigger::Manual)
        .unwrap();
    assert!(interrupted.report.unwrap().is_err());
    assert!(phone.directory.join("settings-sync-checkpoint").exists());
    let before = phone_settings.load().unwrap();

    // 整条历史被清空：断点不能代替已确认的链头放行。
    drive
        .0
        .lock()
        .unwrap()
        .files
        .retain(|path, _| !path.starts_with("msime-settings/v1/e-"));
    assert_eq!(
        phone.run(&phone_settings).unwrap_err(),
        SettingsWebDavError::Relay(RelayError::Rollback)
    );
    assert_eq!(phone_settings.load().unwrap(), before);
}

#[test]
fn an_unreadable_checkpoint_only_costs_a_full_pull() {
    let root = tempfile::tempdir().unwrap();
    let drive = Arc::new(Drive::default());
    let (laptop, phone, laptop_settings, phone_settings) = paired(root.path(), &drive);
    let expected = append_edits(&laptop, &laptop_settings, 4);
    std::fs::write(phone.directory.join("settings-sync-checkpoint"), b"{").unwrap();
    assert!(phone.run(&phone_settings).unwrap().downloaded);
    assert_eq!(page_size(&phone_settings), expected);
}
