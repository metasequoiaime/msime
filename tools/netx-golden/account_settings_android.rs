// 直接录制原 Android 设置导出、应用、宿主白名单和皮肤库函数，不读设备或连接后端。
use msime_client_core::preferences::Preferences;
use msime_client_services::account::{
    settings_sync::*, AccountPreferenceSchema, AccountPreferenceValue, AccountPreferences,
};
use serde_json::{json, Value};
use std::collections::BTreeMap;

fn merge(target: &mut Value, patch: &Value) {
    if let (Some(target), Some(patch)) = (target.as_object_mut(), patch.as_object()) {
        for (key, value) in patch {
            match target.get_mut(key) {
                Some(current) if current.is_object() && value.is_object() => merge(current, value),
                _ => {
                    target.insert(key.clone(), value.clone());
                }
            }
        }
    }
}

fn main() {
    let input: Vec<Value> = serde_json::from_reader(std::io::stdin().lock()).expect("合成输入");
    let output:Vec<Value>=input.iter().map(|row| {
        let values:BTreeMap<String,AccountPreferenceValue>=serde_json::from_value(row["settings"].clone()).expect("合成设置");
        let cloud=AccountPreferences{revision:3,settings:values.clone()};
        let mut fields=serde_json::Map::new();
        for (key,value) in &values { fields.insert(key.clone(),json!({"type":value.kind()})); }
        if let Some(overrides)=row["fields"].as_object() { for (key,value) in overrides { fields.insert(key.clone(),json!({"type":value})); } }
        if let Some(omitted)=row["omitted"].as_array() { for key in omitted { fields.remove(key.as_str().expect("合成字段")); } }
        let schema:AccountPreferenceSchema=serde_json::from_value(json!({"fields":fields,"maximum_bytes":1048576,"update_mode":"replace","revision_required":true})).expect("合成字段表");
        let mut document=serde_json::to_value(Preferences::default()).unwrap();merge(&mut document,&row["shared"]);
        let local:Preferences=serde_json::from_value(document).expect("合成偏好");
        let feedback:Option<HostKeyboardFeedback>=serde_json::from_value(row["feedback"].clone()).expect("合成反馈");
        match row["op"].as_str().expect("合成操作") {
            "export"=>match export_android_settings(&local,feedback.as_ref()) { Ok(settings)=>json!({"settings":settings}),Err(error)=>json!({"error":error.code()}) },
            "insert_local"=>{
                let mut settings=values;
                let local=serde_json::from_value(row["local"].clone()).expect("合成本地设置");
                let rejected=insert_android_local_settings(&mut settings,&local);
                json!({"settings":settings,"rejected":rejected})
            },
            "local"=>match android_local_settings(&cloud,&schema) { Ok((settings,skipped))=>json!({"settings":settings,"skipped":skipped}),Err(error)=>json!({"error":error.code()}) },
            "library"=>{
                let library=row["library"].as_str().expect("合成皮肤库");
                let mut settings=values;
                let inserted=insert_custom_keyboard_skins(&mut settings,library);
                let read=match custom_keyboard_skins(&cloud,&schema) { Err(error)=>json!({"error":error.code()}),Ok(None)=>json!({"present":false}),Ok(Some(Err(())))=>json!({"present":true,"skipped":true}),Ok(Some(Ok(value)))=>json!({"present":true,"skipped":false,"value":value}) };
                json!({"valid":valid_custom_keyboard_skins(library),"inserted":inserted,"settings":settings,"read":read})
            },
            "needs_feedback"=>json!({"needs":needs_host_feedback(&cloud,&schema)}),
            "apply"=>match apply_android_settings(&local,&cloud,&schema,feedback) {
                Err(error)=>json!({"error":error.code()}),
                Ok(applied)=>{
                    let before=serde_json::to_value(&local).unwrap();let mut changed=serde_json::to_value(applied.preferences).unwrap();
                    changed.as_object_mut().unwrap().retain(|key,value|before.get(key)!=Some(value));
                    json!({"changed":changed,"feedback":applied.feedback,"skipped":applied.skipped})
                }
            },
            _=>panic!("未知合成操作")
        }
    }).collect();
    serde_json::to_writer(
        std::io::stdout().lock(),
        &json!({"defaults":Preferences::default(),"output":output}),
    )
    .expect("记录结果");
}
