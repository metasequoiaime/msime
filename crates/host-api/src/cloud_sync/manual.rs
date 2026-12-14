//! 桌面端一次性合并用户词条。只补双方缺失的词，不设置自动同步开关，
//! 不用本机快照覆盖账号的调频、固定排位和其他设备刚刚写入的词。

use super::{
    identity, import_word, policy, snapshot_words, stored_identity, HostInputs, HostLocal,
    SyncLocal,
};
use crate::cloud_dictionary::account::dictionary_kind;
use msime_client_services::account::{
    AccountApi, AccountError, AccountSessionStorage, BackendAccountSession,
};
use serde_json::{json, Value};
use std::collections::BTreeMap;

const STORAGE: &str = "dictionary_storage";

fn words(file: &std::path::Path) -> Result<BTreeMap<String, policy::Word>, String> {
    let mut words = BTreeMap::new();
    for word in snapshot_words(file)? {
        // 与手机端共用身份规则，已经存在的词即使权重不同也不改。
        if let Some(id) = stored_identity(&word) {
            words.entry(id).or_insert(word);
        }
    }
    Ok(words)
}

pub(crate) fn merge<A: AccountApi, S: AccountSessionStorage>(
    session: &BackendAccountSession<A, S>,
    expected_user: &str,
    options: Value,
) -> Result<Value, String> {
    let code = |error: AccountError| error.code().to_owned();
    let (user, generation) = identity(session)
        .map_err(code)?
        .ok_or("account_unauthorized")?;
    if user != expected_user || expected_user.is_empty() {
        return Err("dictionary_account_changed".into());
    }
    let local = HostLocal {
        preferences: Default::default(),
        options: Some(options),
        snapshot_queue: None,
        inputs: HostInputs::default(),
    };
    let work = tempfile::Builder::new()
        .prefix("merge-")
        .tempdir_in(local.dictionary_preferences()?)
        .map_err(|_| STORAGE)?;
    let upload = work.path().join("local.ndjson");
    let download = work.path().join("cloud.ndjson");
    // 与自动同步相同，只导出用户词条。先验证本机可读，再请求云端。
    let exported = local.dictionary_call(json!({
        "operation": "export_snapshot", "destination": upload,
    }))?;
    session
        .authenticated_as(&user, generation, |api, token| {
            api.dictionary_snapshot_download(&download, token)
        })
        .map_err(|failure| failure.code().to_owned())?;
    session
        .with_generation(generation, Some(&user), || Ok(()))
        .map_err(code)?;
    local.snapshot_revision(&download)?;
    let here = words(&upload)?;
    let there = words(&download)?;
    let mut added = 0;
    let mut sent = 0;
    let mut skipped = exported["skipped"].as_u64().unwrap_or(0);
    let mut more = false;

    // 每次至多处理一批，重试时重新求差集。只调用新增接口，不用整份上传来补词。
    for (id, word) in &there {
        if here.contains_key(id) {
            continue;
        }
        let Some(entry) = import_word(word) else {
            skipped += 1;
            continue;
        };
        if added == policy::PERSONAL_IMPORT_BATCH {
            more = true;
            break;
        }
        let kind = if word.kind == "quick" {
            "quick_phrase"
        } else {
            &word.kind
        };
        let action = json!({"operation": "edit", "previous": null,
            "replacement": {"kind": kind, "key": entry.key, "value": entry.value, "weight": entry.weight},
            "request_id": msime_client_core::uuid::Uuid::new_v4().to_string()});
        let options = local.options()?;
        session
            .with_generation(generation, Some(&user), || {
                Ok(crate::settings_dictionary::request(options, &action, || {}))
            })
            .map_err(code)??;
        added += 1;
    }
    for (id, word) in &here {
        if there.contains_key(id) {
            continue;
        }
        let Ok(kind) = dictionary_kind(&word.kind) else {
            skipped += 1;
            continue;
        };
        if sent == policy::PERSONAL_IMPORT_BATCH {
            more = true;
            break;
        }
        session
            .authenticated_as(&user, generation, |api, token| {
                api.add_dictionary(kind, &word.key, &word.value, word.weight, token)
                    .map_err(Into::into)
            })
            .map_err(|failure| failure.code().to_owned())?;
        sent += 1;
    }
    session
        .with_generation(generation, Some(&user), || Ok(()))
        .map_err(code)?;
    Ok(json!({"added": added, "sent": sent, "skipped": skipped, "more": more}))
}
