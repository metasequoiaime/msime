//! 迁移期 Go 对照入口；忽略的测试仅对调用方提供的合成目录操作，不进入产品导出。
#![cfg(any(
    target_os = "macos",
    target_os = "windows",
    all(target_os = "linux", not(target_env = "ohos"))
))]

use msime_client_services::plugins::{script_settings, script_storage};
use serde::Deserialize;
use std::path::PathBuf;

#[derive(Deserialize)]
struct Request {
    root: PathBuf,
    id: String,
    epoch: u64,
    data: Vec<u8>,
}

#[test]
#[ignore = "由 Go bridge 测试显式传入合成请求和输出路径"]
fn compare_storage() {
    let input = std::env::var_os("MSIME_SCRIPT_STORAGE_REQUESTS").expect("synthetic request file");
    let output =
        std::env::var_os("MSIME_SCRIPT_STORAGE_RESPONSES").expect("synthetic response file");
    let requests: Vec<Request> = serde_json::from_slice(&std::fs::read(input).unwrap()).unwrap();
    let results: Vec<_> = requests
        .into_iter()
        .map(|request| {
            let before_epoch = script_settings::read(&request.root).storage_epoch(&request.id);
            let before = script_storage::read(&request.root, &request.id);
            let result = script_storage::write(
                &request.root,
                &request.id,
                request.epoch,
                &request.data,
            );
            let status = match result {
                Ok(script_storage::Written::Saved) => "saved",
                Ok(script_storage::Written::Refused) => "refused",
                Err(_) => "error",
            };
            let after_epoch = script_settings::read(&request.root).storage_epoch(&request.id);
            let after = script_storage::read(&request.root, &request.id);
            serde_json::json!({"status":status,"before":before,"before_epoch":before_epoch,"after":after,"after_epoch":after_epoch})
        })
        .collect();
    std::fs::write(output, serde_json::to_vec(&results).unwrap()).unwrap();
}

#[derive(Deserialize)]
struct RuntimeRequest {
    root: PathBuf,
    builtin_packs: Option<PathBuf>,
}

#[test]
#[ignore = "由 Go bridge 测试显式传入合成请求和输出路径"]
fn compare_runtime() {
    use msime_client_services::plugins::{script_commands, script_grants, script_pack};
    use serde_json::{json, Value};
    let input = std::env::var_os("MSIME_SCRIPT_RUNTIME_REQUESTS").expect("synthetic requests");
    let output = std::env::var_os("MSIME_SCRIPT_RUNTIME_RESPONSES").expect("synthetic responses");
    let requests: Vec<RuntimeRequest> =
        serde_json::from_slice(&std::fs::read(input).unwrap()).unwrap();
    let results:Vec<_>=requests.into_iter().map(|request| {
        let grants=script_grants::read(&request.root);
        let settings=script_settings::read(&request.root);
        let mut packs=Vec::new();
        let mut issues=Vec::new();
        for grant in grants.enabled() {
            let loaded=script_pack::load(&request.root,request.builtin_packs.as_deref(),&grant.id);
            let mut module=Vec::new();
            let mut data=Vec::new();
            let pending=!loaded.as_ref().is_ok_and(|loaded|loaded.pack.content_hash==grant.hash);
            let declaration=if !pending {
                let loaded=loaded.unwrap(); module=loaded.wasm; data=loaded.data; Some(loaded.pack)
            } else {
                let issue=match loaded {
                    Ok(_)=>json!({"id":grant.id,"reason":"changed"}),
                    Err(detail)=>json!({"id":grant.id,"reason":"missing","detail":detail}),
                };
                issues.push(issue);
                script_pack::declared(&request.root,request.builtin_packs.as_deref(),&grant.id).ok()
            };
            let granted:Vec<_>=grant.granted.iter().map(|capability|capability.as_str()).collect();
            let mut pack=json!({"id":grant.id,"hash":grant.hash,"module":module,"granted":granted,"declaration":{"permissions":[],"hooks":[],"memory_pages":16}});
            if pending { pack["pending"]=Value::Bool(true); }
            if let Some(declaration)=declaration {
                let declared=serde_json::to_value(&declaration).unwrap();
                pack["declaration"]=json!({"permissions":declared["permissions"],"hooks":declared["hooks"],"memory_pages":declared["memory_pages"]});
                let empty=serde_json::Map::new();
                let values=script_pack::setting_values(&declaration.settings,settings.values(&grant.id).unwrap_or(&empty));
                if !values.is_empty(){pack["settings"]=json!(values);}
                let commands:Vec<_>=script_commands::granted_commands_of(&request.root,request.builtin_packs.as_deref(),&grant.id,grant.granted).into_iter().map(|command| {
                    let mut value=json!({"trigger":command.trigger,"title":command.title});
                    if command.arguments.is_extended(){value["extended"]=Value::Bool(true);}
                    value
                }).collect();
                if !commands.is_empty(){pack["commands"]=json!(commands);}
            }
            if !data.is_empty(){pack["data"]=json!(data);}
            packs.push(pack);
        }
        json!({"document":{"packs":packs,"grants_revision":{"epoch":grants.revision_epoch,"value":grants.revision}},"revision_epoch":grants.revision_epoch,"revision":grants.revision,"settings_revision":settings.revision,"issues":issues})
    }).collect();
    std::fs::write(output, serde_json::to_vec(&results).unwrap()).unwrap();
}

#[derive(Deserialize)]
struct HealthRequest {
    user_data: PathBuf,
    records: Vec<serde_json::Value>,
}

#[test]
#[ignore = "由 Go bridge 测试传入合成健康记录和目录"]
fn compare_health_write() {
    let input =
        std::env::var_os("MSIME_SCRIPT_HEALTH_REQUESTS").expect("synthetic health requests");
    let output =
        std::env::var_os("MSIME_SCRIPT_HEALTH_RESPONSES").expect("synthetic health responses");
    let requests: Vec<HealthRequest> =
        serde_json::from_slice(&std::fs::read(input).unwrap()).unwrap();
    let results: Vec<_> = requests
        .into_iter()
        .map(|mut request| {
            request.records.sort_by(|a, b| {
                (a["id"].as_str(), a["hash"].as_str()).cmp(&(b["id"].as_str(), b["hash"].as_str()))
            });
            let document = serde_json::json!({"format_version":1,"plugins":request.records});
            let bytes = serde_json::to_vec_pretty(&document).unwrap();
            msime_client_core::file_lock::replace_private_file(
                request.user_data.join("script-health.json"),
                &bytes,
            )
            .is_ok()
        })
        .collect();
    std::fs::write(output, serde_json::to_vec(&results).unwrap()).unwrap();
}
