use super::*;
use msime_client_core::preferences::InputScheme;

#[test]
fn wanxiang_helpcode_download_imports_into_mobile_pinyin_sessions() {
    let directory = tempfile::tempdir().unwrap();
    let state = directory.path().join("state");
    let table = include_str!("../../../../resources/helpcodes/import/wanxiang-wx-helpcode.txt");
    let request = serde_json::to_vec(&json!({
        "state_root": state,
        "action": {
            "operation": "import_helpcode_table",
            "file_name": "wanxiang-wx-helpcode.txt",
            "text": table,
        },
    }))
    .unwrap();
    let imported = read(unsafe { msime_client_plugins(request.as_ptr(), request.len()) });
    assert_eq!(imported["ok"], true, "{imported}");
    assert_eq!(imported["value"]["name"], "万象辅助码");
    assert_eq!(imported["value"]["entries"], 43_288);
    let id = imported["value"]["id"].as_str().unwrap();
    let codes =
        msime_client_services::plugins::helpcode_pack::load_codes(&state.join("plugins"), id)
            .unwrap();
    assert_eq!(codes.get("𠼞").map(String::as_str), Some("ry"));

    for scheme in [InputScheme::Quanpin, InputScheme::Shuangpin] {
        let mut preferences = chinese_preferences();
        preferences.scheme = scheme;
        preferences.quanpin_helpcode.enabled = true;
        preferences.shuangpin_helpcode.enabled = true;
        preferences.plugins.helpcode_pack_quanpin = id.to_owned();
        preferences.plugins.helpcode_pack_shuangpin = id.to_owned();
        let handle = plugin_host(directory.path(), preferences);
        assert_eq!(session_helpcode(handle).as_deref(), Some("rx"));
        assert_eq!(read(msime_client_destroy(handle))["ok"], true);
    }
}
