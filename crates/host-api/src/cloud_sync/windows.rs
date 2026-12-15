//! Windows 账号词库用共享同步状态机，激活和合并都只在能独占词库时执行。

use super::*;
use msime_client_services::dictionary::access::DictionaryAccess;

pub(crate) fn snapshot_directory(store: &SyncStateStore) -> PathBuf {
    store.directory().join("dictionary-snapshots")
}

fn dictionary_path<'a>(options: &'a Value, key: &str) -> Result<&'a Path, String> {
    options[key]
        .as_str()
        .map(Path::new)
        .filter(|path| path.is_absolute())
        .ok_or_else(|| INVALID.to_owned())
}

pub(crate) fn check_account<A: AccountApi, S: AccountSessionStorage>(
    session: &BackendAccountSession<A, S>,
    expected: &str,
) -> Result<u64, String> {
    match identity(session).map_err(|error| error.code().to_owned())? {
        Some((account, generation)) if account == expected => Ok(generation),
        _ => Err("dictionary_account_changed".to_owned()),
    }
}

pub(crate) fn set_enabled<A: AccountApi, S: AccountSessionStorage>(
    session: &BackendAccountSession<A, S>,
    store: &SyncStateStore,
    expected: &str,
    enabled: bool,
    now_ms: u64,
) -> Result<Value, String> {
    let generation = check_account(session, expected)?;
    session
        .with_generation(generation, Some(expected), || {
            Ok(store.update(|state| {
                state.reconcile(Some(expected));
                state
                    .set_enabled(enabled)
                    .map(|()| status_value(state, now_ms))
            }))
        })
        .map_err(|error| error.code().to_owned())?
        .map_err(storage)?
        .map_err(|_| SIGNED_OUT.to_owned())
}

/// 在原生账号层清除会话的同一把锁里关停同步，避免退出后立即登录同一账号绕过轮询。
pub(crate) fn clear_on_account_exit(directory: &Path, owner: Option<&str>) {
    let store = SyncStateStore::new(directory);
    let Ok(saved) = store.peek() else {
        return;
    };
    if saved.account_id.is_empty() || owner.is_some_and(|id| id != saved.account_id) {
        return;
    }
    let local = HostLocal {
        preferences: PathBuf::new(),
        options: None,
        snapshot_queue: Some(snapshot_directory(&store)),
        inputs: HostInputs::default(),
    };
    let _ = sign_out(&store, &local, 0);
}

pub(crate) fn run_dictionary<A: AccountApi, S: AccountSessionStorage>(
    session: &BackendAccountSession<A, S>,
    store: &SyncStateStore,
    local: &HostLocal,
    trigger: Trigger,
    choice: Option<Choice>,
    now_ms: u64,
    expected: Option<&str>,
) -> Result<Value, String> {
    let saved = store.peek().map_err(storage)?;
    if !saved.enabled {
        return Ok(skipped("disabled", &saved, now_ms));
    }
    activate_for_current_account(session, store, local, expected)?;
    let result = run_checked(
        session,
        store,
        local,
        RunRequest {
            trigger,
            choice,
            capabilities: Capabilities {
                dictionary: true,
                ..Capabilities::default()
            },
            settings_locked: false,
            excluded_phrase_texts: Vec::new(),
        },
        now_ms,
        expected,
    )?;
    if trigger.forced() && result["outcome"] == "done" {
        activate_for_current_account(session, store, local, expected)?;
    }
    Ok(result)
}

fn activate_for_current_account<A: AccountApi, S: AccountSessionStorage>(
    session: &BackendAccountSession<A, S>,
    store: &SyncStateStore,
    local: &HostLocal,
    expected: Option<&str>,
) -> Result<(), String> {
    let Ok(Some((account, generation))) = identity(session) else {
        return Ok(());
    };
    if expected.is_some_and(|id| id != account) {
        return Err("dictionary_account_changed".to_owned());
    }
    session
        .with_generation(generation, Some(&account), || {
            Ok((|| {
                let state = store.peek().map_err(storage)?;
                if state.enabled && state.account_id == account {
                    publish_and_activate(local, &account)?;
                }
                Ok(())
            })())
        })
        .map_err(|error| error.code().to_owned())?
}

fn publish_and_activate(local: &HostLocal, account: &str) -> Result<(), String> {
    let options = local.options()?;
    let directory = local.snapshot_queue.as_ref().ok_or(INVALID)?;
    let state = crate::snapshot_queue_json(
        json!({
            "operation": "state",
            "directory": directory,
            "options": options,
        })
        .to_string()
        .as_bytes(),
    )?;
    let request = &state["request"];
    if !matches!(request["status"].as_str(), Some("queued" | "preparing")) {
        return Ok(());
    }
    let owner = request["accountId"].as_str().ok_or(STORAGE)?;
    if owner != account {
        // 当前账号开启同步时，把之前登录排下的快照取消，避免挡住新账号的下载。
        return local.queue()?.cancel(owner).map_err(storage);
    }
    if local.inputs.windows_release_dictionary {
        return crate::cloud_dictionary::full_backup::process_queue_at(options, account, directory)
            .map(|_| ())
            .map_err(str::to_owned);
    }
    let user = dictionary_path(options, "user_data")?;
    let dictionaries = dictionary_path(options, "dictionaries")?;
    let available =
        DictionaryAccess::try_maintenance(user, dictionaries).map_err(|_| STORAGE.to_owned())?;
    if available.is_none() {
        return Ok(());
    }
    drop(available);
    let staging = user
        .parent()
        .ok_or_else(|| INVALID.to_owned())?
        .join("dictionary-snapshot-staging");
    crate::cloud_dictionary::snapshot_files::prepare_snapshot_directory(&staging)
        .map_err(|_| STORAGE.to_owned())?;
    crate::snapshot_queue_json(
        json!({
            "operation": "process",
            "directory": directory,
            "staging_root": staging,
            "options": options,
            "account_id": account,
        })
        .to_string()
        .as_bytes(),
    )?;
    Ok(())
}

pub(super) fn merge_local(
    local: &HostLocal,
    held: &HashSet<String>,
    cloud: &[policy::Word],
) -> Result<(), MergeStop> {
    use msime_engine::host::{DictionaryEdit, DictionaryInsertPolicy};

    let document = local.options()?;
    let options = crate::HostOptions::from_document(document.clone())
        .ok_or_else(|| STORAGE.to_owned())?
        .into_engine_options();
    let mut entries = Vec::new();
    let mut seen = HashSet::new();
    let mut already_present = 0;
    let mut remaining = false;
    for word in cloud {
        let id = stored_identity(word).ok_or_else(|| MERGE_REJECTED.to_owned())?;
        if !seen.insert(id.clone()) {
            continue;
        }
        if held.contains(&id) {
            already_present += 1;
            continue;
        }
        if entries.len() == policy::PERSONAL_IMPORT_BATCH {
            remaining = true;
            continue;
        }
        let entry = import_word(word).ok_or_else(|| MERGE_REJECTED.to_owned())?;
        let entry = crate::dictionary::personal_engine_entry(&entry);
        let request_id = msime_client_core::uuid::Uuid::new_v4().to_string();
        crate::validate_personal_dictionary_edit(&options, None, Some(&entry), &request_id)
            .map_err(|_| MERGE_REJECTED.to_owned())?;
        entries.push((entry, request_id));
    }
    if entries.is_empty() {
        return Ok(());
    }
    let edits: Vec<_> = entries
        .iter()
        .map(|(entry, request_id)| DictionaryEdit {
            previous: None,
            replacement: Some(entry),
            request_id,
            insert_policy: DictionaryInsertPolicy::KeepPersonal,
        })
        .collect();
    use msime_client_services::dictionary::quiesce::{QuiescedHosts, BUSY};
    let apply = || {
        let _access = DictionaryAccess::try_maintenance(
            Path::new(&options.user_data),
            Path::new(&options.dictionaries),
        )
        .map_err(storage)?
        .ok_or_else(|| BUSY.to_owned())?;
        msime_engine::host::dictionary_edit_batch(&options, &edits).map_err(storage)
    };
    let applied = if local.inputs.windows_release_dictionary {
        QuiescedHosts::new(Some(&options.user_data), || {}).run(apply)
    } else {
        apply()
    }
    .map_err(|reason| {
        if reason == BUSY {
            MERGE_PENDING.to_owned()
        } else {
            reason
        }
    })?;
    if applied.iter().any(Result::is_err) {
        return Err(MERGE_REJECTED.to_owned().into());
    }
    if remaining {
        return Err(MergeStop {
            reason: MERGE_PENDING.to_owned(),
            queued: true,
            present: Some(already_present + applied.len()),
        });
    }
    Ok(())
}

mod worker {
    use super::*;
    use std::sync::{mpsc, Arc, Mutex};
    use std::time::{Duration, SystemTime, UNIX_EPOCH};

    // 轮次节流仍由共享状态机负责。这个间隔只决定何时查看开关和重试未激活的快照。
    const POLL: Duration = Duration::from_secs(30);
    static SIGNAL: Mutex<Option<mpsc::Sender<()>>> = Mutex::new(None);

    pub(crate) fn start<A, S>(
        session: Arc<BackendAccountSession<A, S>>,
        store: SyncStateStore,
        local: HostLocal,
    ) -> Result<Value, String>
    where
        A: AccountApi + Send + Sync + 'static,
        S: AccountSessionStorage + Send + Sync + 'static,
    {
        let mut signal = SIGNAL.lock().map_err(storage)?;
        if signal.is_some() {
            return Ok(json!({}));
        }
        let (stop, stopped) = mpsc::channel();
        std::thread::Builder::new()
            .name("msime-account-dictionary".to_owned())
            .spawn(move || {
                while matches!(stopped.try_recv(), Err(mpsc::TryRecvError::Empty)) {
                    let now = SystemTime::now()
                        .duration_since(UNIX_EPOCH)
                        .map_or(0, |time| time.as_millis() as u64);
                    // 错误和退避都由共享状态机记录，不让后台异常带走输入法。
                    let _ = std::panic::catch_unwind(std::panic::AssertUnwindSafe(|| {
                        run_dictionary(&session, &store, &local, Trigger::Active, None, now, None)
                    }));
                    if stopped.recv_timeout(POLL) != Err(mpsc::RecvTimeoutError::Timeout) {
                        break;
                    }
                }
            })
            .map_err(storage)?;
        *signal = Some(stop);
        Ok(json!({}))
    }

    pub(crate) fn stop() -> Result<Value, String> {
        if let Some(signal) = SIGNAL.lock().map_err(storage)?.take() {
            let _ = signal.send(());
        }
        Ok(json!({}))
    }
}

pub(crate) use worker::{start, stop};
