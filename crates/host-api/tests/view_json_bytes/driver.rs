//! 宿主 golden 的两套真实 ABI 驱动；共享的部分只处理夹具与参数编号，不实现会话规则。

use msime_engine_capi as engine;
use msime_host_api as host;
use serde::{Deserialize, Serialize};
use serde_json::{json, Value};
use std::collections::HashMap;
use std::ffi::{c_char, CStr};
use std::path::Path;
use std::ptr::null_mut;

#[derive(Clone, Copy, PartialEq, Eq)]
pub enum Arm {
    Host,
    Input,
}
impl Arm {
    pub fn name(self) -> &'static str {
        match self {
            Self::Host => "host",
            Self::Input => "input",
        }
    }
}

#[derive(Debug, PartialEq, Eq, Serialize, Deserialize)]
pub struct Snapshot {
    pub label: String,
    pub raw: String,
    pub ok: bool,
}

pub fn stage(root: &Path, scenario: &Value) {
    if root.exists() {
        std::fs::remove_dir_all(root).unwrap();
    }
    for directory in ["resources", "dictionaries", "user", "cache"] {
        std::fs::create_dir_all(root.join(directory)).unwrap();
    }
    if let Some(databases) = scenario["fixture"]["databases"].as_object() {
        for (name, sql) in databases {
            for directory in ["resources", "dictionaries"] {
                rusqlite::Connection::open(root.join(directory).join(name))
                    .unwrap()
                    .execute_batch(sql.as_str().unwrap())
                    .unwrap();
            }
        }
    }
    if let Some(files) = scenario["fixture"]["files"].as_object() {
        for (relative, text) in files {
            let path = root.join(relative);
            std::fs::create_dir_all(path.parent().unwrap()).unwrap();
            std::fs::write(path, text.as_str().unwrap()).unwrap();
        }
    }
}

fn merge(base: &mut Value, patch: &Value) {
    if let (Some(base), Some(patch)) = (base.as_object_mut(), patch.as_object()) {
        for (key, value) in patch {
            match base.get_mut(key) {
                Some(slot) if slot.is_object() && value.is_object() => merge(slot, value),
                _ => {
                    base.insert(key.clone(), value.clone());
                }
            }
        }
    } else {
        *base = patch.clone();
    }
}

fn expand(value: &Value, root: &str) -> Value {
    match value {
        Value::String(text) => Value::String(text.replace("$ROOT", root)),
        Value::Array(items) => Value::Array(items.iter().map(|item| expand(item, root)).collect()),
        Value::Object(fields) => Value::Object(
            fields
                .iter()
                .map(|(key, value)| (key.clone(), expand(value, root)))
                .collect(),
        ),
        other => other.clone(),
    }
}

fn host_text(raw: *mut c_char) -> String {
    assert!(!raw.is_null());
    // SAFETY: 字符串由本库交出，复制原始 UTF-8 后仅释放一次。
    unsafe {
        let text = CStr::from_ptr(raw).to_str().unwrap().to_owned();
        host::msime_client_string_free(raw);
        text
    }
}
fn host_value(raw: *mut c_char) -> Value {
    serde_json::from_str(&host_text(raw)).unwrap()
}
fn host_ok(raw: *mut c_char) -> bool {
    host_value(raw)["ok"] == true
}
fn engine_text(raw: *mut c_char) -> String {
    assert!(!raw.is_null());
    // SAFETY: 与 host_text 相同，使用该 ABI 的正式释放入口。
    unsafe {
        let text = CStr::from_ptr(raw).to_str().unwrap().to_owned();
        engine::msime_engine_string_free(raw);
        text
    }
}
fn number(value: &Value) -> u64 {
    value.as_u64().unwrap()
}
fn byte(value: &Value) -> u8 {
    let text = value.as_str().unwrap();
    assert_eq!(text.len(), 1);
    text.as_bytes()[0]
}
fn character(arg: &Value) -> (u8, bool) {
    if arg.is_string() {
        let key = byte(arg);
        (key, key.is_ascii_uppercase())
    } else {
        (byte(&arg["char"]), arg["shift"].as_bool().unwrap_or(false))
    }
}
fn float(value: &Value) -> f32 {
    match value.as_str() {
        Some("nan") => f32::NAN,
        Some("inf") => f32::INFINITY,
        Some("-inf") => f32::NEG_INFINITY,
        _ => value.as_f64().unwrap() as f32,
    }
}
fn source(value: &Value) -> u32 {
    match value.as_str() {
        Some("cloud") => 0,
        Some("ai") => 1,
        _ => u32::try_from(number(value)).unwrap(),
    }
}
fn online_kind(source: u32) -> u32 {
    if source <= 1 {
        source
    } else {
        u32::MAX
    }
}
fn key_event(kind: u32, codepoint: u32, shift: bool) -> engine::msime_engine_key_event {
    engine::msime_engine_key_event {
        struct_size: std::mem::size_of::<engine::msime_engine_key_event>() as u32,
        kind,
        codepoint,
        modifiers: u32::from(shift),
        press: 0,
        caps_lock: 0,
        context_before: 0,
        geometry_id: 0,
        x: 0.0,
        y: 0.0,
    }
}
fn command(value: &Value) -> u32 {
    let Some(name) = value.as_str() else {
        return number(value).try_into().unwrap();
    };
    match name {
        "backspace" => 0,
        "commit_candidate" => 1,
        "commit_raw" => 2,
        "cancel" => 3,
        "move_left" => 4,
        "move_right" => 5,
        "move_home" => 6,
        "move_end" => 7,
        "delete_forward" => 8,
        "finish_composition" => 9,
        "cycle_kana_variant" => 10,
        "commit_reading" => 11,
        "backspace_segment" => 12,
        "move_left_segment" => 13,
        "move_right_segment" => 14,
        "commit_raw_without_learning" => 15,
        "convert_hanja" | "open_candidate_list" => 16,
        "conversion_left" => 17,
        "conversion_right" => 18,
        "cancel_after_host_commit" => 19,
        "finish_on_focus_loss" => 20,
        "next_page" | "page_down" => 100,
        "previous_page" | "page_up" => 101,
        "next_candidate" | "down" => 102,
        "previous_candidate" | "up" => 103,
        "first_candidate" => 104,
        "last_candidate" => 105,
        "first_candidate_or_home" => 106,
        _ => panic!("unknown command {name}"),
    }
}

// 复用旧宿主的包验证器和行合并器，从同一夹具解析初始表；不预灌数据库，也不在构造后刷新代次。
fn resolved_phrase_tables(options: &Value) -> Option<String> {
    let directory = options["preferences_directory"].as_str()?;
    if options["preferences"]["local_modes"]["quick_phrase"] != true {
        return None;
    }
    let enabled: Vec<String> =
        serde_json::from_value(options["preferences"]["plugins"]["phrase_tables"].clone()).unwrap();
    let rows = msime_client_services::plugins::phrase_table::enabled_phrases(
        &Path::new(directory).join("plugins"),
        None,
        &enabled,
    );
    (!rows.is_empty()).then(|| json!({"quick_phrase_table":rows}).to_string())
}

pub struct Driver {
    arm: Arm,
    host: u64,
    input: *mut engine::msime_engine_input,
    preferences: Value,
    queries: HashMap<String, (Value, Value)>,
    caps_lock: bool,
}

impl Driver {
    pub fn open(arm: Arm, root: &Path, scenario: &Value) -> Self {
        let mut preferences = host_value(host::msime_client_default_preferences())["value"].take();
        if let Some(patch) = scenario["options"].get("preferences") {
            merge(&mut preferences, patch);
        }
        let mut options = json!({"api_version":1,"resources":root.join("resources"),"user_data":root.join("user"),"cache":root.join("cache"),"dictionaries":root.join("dictionaries"),"preferences":preferences});
        if let Some(extra) = scenario["options"]["host"].as_object() {
            for (key, value) in extra {
                options[key] = expand(value, root.to_str().unwrap());
            }
        }
        let mut driver = Self {
            arm,
            host: 0,
            input: null_mut(),
            preferences: options["preferences"].clone(),
            queries: HashMap::new(),
            caps_lock: false,
        };
        if arm == Arm::Host {
            let text = options.to_string();
            // SAFETY: 原始 HostOptions 缓冲区覆盖同步调用。
            let created =
                host_value(unsafe { host::msime_client_create(text.as_ptr(), text.len()) });
            assert_eq!(created["ok"], true, "create: {created}");
            driver.host = number(&created["value"]["session"]);
        } else {
            let mut capabilities = json!({});
            for name in [
                "phrase_preedit",
                "read_only_state",
                "quick_phrase_candidates",
                "korean_romaja",
                "selection_statistics",
                "keyboard_reranker",
                "pause_rerank",
            ] {
                if let Some(value) = options.get(name) {
                    capabilities[name] = value.clone();
                }
            }
            // 语料的 HostOptions 没有已解析下载路径；随包资源仍交给相同的 Engine 默认路径。修订号从 0 开始，语料中的显式更新从 1 开始。
            let mut document = json!({"api_version":1,"paths":{"resources":options["resources"],"user_data":options["user_data"],"cache":options["cache"],"dictionaries":options["dictionaries"]},"preferences":{"doc":{"format_version":1,"revision":0,"preferences":driver.preferences}},"surface":scenario["surface"],"statistics":true,"host":capabilities});
            if let Some(state) = options.get("preferences_directory") {
                document["paths"]["state"] = state.clone();
            }
            let text = document.to_string();
            let tables = resolved_phrase_tables(&options);
            // SAFETY: 输出句柄可写，宿主与表缓冲均覆盖同步调用；无表仍走原构造入口。
            let status = unsafe {
                match tables.as_ref() {
                    Some(tables) => engine::msime_engine_input_new_with_tables(
                        text.as_ptr().cast(),
                        text.len(),
                        tables.as_ptr().cast(),
                        tables.len(),
                        &mut driver.input,
                    ),
                    None => engine::msime_engine_input_new(
                        text.as_ptr().cast(),
                        text.len(),
                        &mut driver.input,
                    ),
                }
            };
            assert_eq!(
                status,
                engine::MSIME_ENGINE_OK,
                "input_new: {}",
                driver.error()
            );
        }
        driver
    }

    fn error(&self) -> String {
        // SAFETY: 本线程错误文本由库持有，立刻复制。
        unsafe {
            CStr::from_ptr(engine::msime_engine_last_error())
                .to_str()
                .unwrap()
                .to_owned()
        }
    }

    pub fn raw_view(&self) -> String {
        if self.arm == Arm::Host {
            return host_text(host::msime_client_view(self.host));
        }
        let mut raw = null_mut();
        // SAFETY: 句柄仍在创建线程，输出指针可写。
        let status = unsafe { engine::msime_engine_input_view_json(self.input, &mut raw) };
        assert_eq!(
            status,
            engine::MSIME_ENGINE_OK,
            "view_json: {}",
            self.error()
        );
        format!("{{\"ok\":true,\"value\":{}}}", engine_text(raw))
    }

    fn view(&self) -> Value {
        serde_json::from_str::<Value>(&self.raw_view()).unwrap()["value"].take()
    }

    fn rows(&self, all: bool) -> Value {
        if !all {
            return self.view();
        }
        if self.arm == Arm::Host {
            return host_value(host::msime_client_all_candidates(self.host))["value"].take();
        }
        let mut raw = null_mut();
        // SAFETY: 同 raw_view；count=0 与宿主 all_candidates 对应。
        let status =
            unsafe { engine::msime_engine_input_candidates_json(self.input, 0, 0, &mut raw) };
        assert_eq!(status, 0, "all_candidates: {}", self.error());
        serde_json::from_str(&engine_text(raw)).unwrap()
    }

    fn generation(current: &Value, arg: &Value) -> u64 {
        let current = current.as_u64().unwrap_or(0);
        if arg["stale"].as_bool().unwrap_or(false) {
            if current == 0 {
                1
            } else {
                current - 1
            }
        } else {
            current
        }
    }

    fn candidate(&self, arg: &Value, all: bool) -> (u64, usize) {
        let list = self.rows(all);
        let candidates = list["candidates"].as_array().cloned().unwrap_or_default();
        let index = if let Some(text) = arg["text"].as_str() {
            number(
                &candidates
                    .iter()
                    .find(|row| row["text"] == text)
                    .unwrap_or_else(|| panic!("missing candidate {text}: {list}"))["id"]["index"],
            ) as usize
        } else if let Some(global) = arg.get("global") {
            number(global) as usize
        } else {
            let position = number(&arg["index"]) as usize;
            if all {
                position
            } else {
                candidates
                    .get(position)
                    .map_or(position, |row| number(&row["id"]["index"]) as usize)
            }
        };
        (Self::generation(&list["generation"], arg), index)
    }

    fn key(&self, mut event: engine::msime_engine_key_event) -> bool {
        event.caps_lock = u32::from(self.caps_lock);
        // SAFETY: 结构体完整，结果允许为空；会话和事件均活到调用结束。
        unsafe { engine::msime_engine_input_key(self.input, &event, null_mut()) == 0 }
    }

    fn focus(&self, op: u32, traits: u32) -> bool {
        let field = engine::msime_engine_field {
            struct_size: std::mem::size_of::<engine::msime_engine_field>() as u32,
            op,
            traits,
        };
        // SAFETY: 同 key。
        unsafe { engine::msime_engine_input_focus(self.input, &field, null_mut()) == 0 }
    }

    pub fn run(&mut self, index: usize, op: &str, arg: &Value) -> Vec<Snapshot> {
        let mut result = Vec::new();
        if matches!(op, "type" | "grid_key") {
            for (offset, value) in arg.as_str().unwrap().bytes().enumerate() {
                let ok = if op == "type" {
                    self.step("char", &json!({"char":char::from(value).to_string(),"shift":value.is_ascii_uppercase()}))
                } else {
                    self.step("grid_character", &json!(value))
                };
                result.push(Snapshot {
                    label: format!("{index}:{op}:{offset}"),
                    raw: self.raw_view(),
                    ok,
                });
            }
        } else {
            let ok = self.step(op, arg);
            result.push(Snapshot {
                label: format!("{index}:{op}"),
                raw: self.raw_view(),
                ok,
            });
        }
        result
    }

    fn step(&mut self, op: &str, arg: &Value) -> bool {
        let h = self.host;
        let i = self.input;
        macro_rules! call {
            ($old:expr, $new:expr) => {
                if self.arm == Arm::Host {
                    host_ok($old)
                } else {
                    $new == engine::MSIME_ENGINE_OK
                }
            };
        }
        // SAFETY: 这里唯一的边界是两套 ABI。所有句柄由本线程创建，临时字符串、结构体及数组覆盖同步调用，借出指针不跨入口保留。
        unsafe {
            match op {
                "char" => {
                    let (key, shift) = character(arg);
                    if self.arm == Arm::Host {
                        host_ok(host::msime_client_character(h, key, shift))
                    } else {
                        self.key(key_event(0, key.into(), shift))
                    }
                }
                "touch" => {
                    let (key, shift) = character(arg);
                    let geometry = number(&arg["geometry"]) as u32;
                    let (x, y) = (float(&arg["x"]), float(&arg["y"]));
                    if self.arm == Arm::Host {
                        host_ok(host::msime_client_touch_character(
                            h, key, shift, geometry, x, y,
                        ))
                    } else {
                        let mut event = key_event(4, key.into(), shift);
                        event.geometry_id = geometry;
                        event.x = x;
                        event.y = y;
                        self.key(event)
                    }
                }
                "punctuation" | "punctuation_ascii" | "punctuation_with_context" => {
                    let key = byte(if op == "punctuation_with_context" {
                        &arg["char"]
                    } else {
                        arg
                    });
                    let context = if op == "punctuation_with_context" {
                        number(&arg["preceding"]) as u32
                    } else {
                        0
                    };
                    if self.arm == Arm::Host {
                        host_ok(match op {
                            "punctuation_ascii" => host::msime_client_punctuation_ascii(h, key),
                            "punctuation_with_context" => {
                                host::msime_client_punctuation_with_context(h, key, context)
                            }
                            _ => host::msime_client_punctuation(h, key),
                        })
                    } else {
                        let mut event = key_event(
                            if op == "punctuation_ascii" { 2 } else { 1 },
                            key.into(),
                            false,
                        );
                        event.context_before = context;
                        self.key(event)
                    }
                }
                "command" => {
                    let command = command(arg);
                    call!(
                        host::msime_client_command(h, command),
                        engine::msime_engine_input_command(i, command, null_mut())
                    )
                }
                "select" | "select_any" | "pin" | "remove" | "fix_position" | "clear_position" => {
                    let (generation, index) = self.candidate(arg, op == "select_any");
                    let position = arg["position"].as_u64().unwrap_or(0) as u8;
                    if self.arm == Arm::Host {
                        host_ok(match op {
                            "select" => host::msime_client_select(h, generation, index),
                            "select_any" => {
                                host::msime_client_select_any_candidate(h, generation, index)
                            }
                            "pin" => host::msime_client_pin_candidate(h, generation, index),
                            "remove" => host::msime_client_remove_candidate(h, generation, index),
                            "fix_position" => host::msime_client_fix_candidate_position(
                                h, generation, index, position,
                            ),
                            _ => host::msime_client_clear_candidate_position(h, generation, index),
                        })
                    } else {
                        let action = match op {
                            "select" => 0,
                            "select_any" => 1,
                            "pin" => 2,
                            "remove" => 3,
                            "fix_position" => 4,
                            _ => 5,
                        };
                        engine::msime_engine_input_select(
                            i,
                            generation,
                            index as u32,
                            action,
                            position.into(),
                            null_mut(),
                        ) == 0
                    }
                }
                "select_edge" => {
                    let (generation, index) = self.candidate(arg, false);
                    let edge = match arg["edge"].as_str() {
                        Some("first") => 0,
                        Some("last") => 1,
                        _ => number(&arg["edge"]) as u8,
                    };
                    call!(
                        host::msime_client_select_edge(h, generation, index, edge),
                        engine::msime_engine_input_select_edge(
                            i,
                            generation,
                            index as u32,
                            edge.into(),
                            null_mut()
                        )
                    )
                }
                "choose_nine_key_spelling" => {
                    let view = self.view();
                    let spellings = view["nine_key_spellings"]
                        .as_array()
                        .cloned()
                        .unwrap_or_default();
                    let index = arg["spelling"].as_str().map_or_else(
                        || number(&arg["index"]) as usize,
                        |spelling| spellings.iter().position(|item| item == spelling).unwrap(),
                    );
                    let generation = Self::generation(&view["generation"], arg);
                    call!(
                        host::msime_client_choose_nine_key_spelling(h, generation, index),
                        engine::msime_engine_input_nine_key(
                            i,
                            0,
                            generation,
                            index as u32,
                            std::ptr::null(),
                            0,
                            null_mut()
                        )
                    )
                }
                "set_key_geometry" => {
                    let text = if arg.is_null() {
                        String::new()
                    } else {
                        arg.to_string()
                    };
                    call!(
                        host::msime_client_set_key_geometry(h, text.as_ptr(), text.len()),
                        engine::msime_engine_input_set_key_geometry(
                            i,
                            text.as_ptr().cast(),
                            text.len()
                        )
                    )
                }
                "grid_character" => {
                    let key = number(arg) as u8;
                    call!(
                        host::msime_client_grid_key(h, key),
                        engine::msime_engine_input_grid_key(i, key.into(), 0, null_mut())
                    )
                }
                "grid_helpcode" => {
                    let op = number(&arg["op"]) as u8;
                    let key = arg
                        .get("letter")
                        .filter(|value| value.is_string())
                        .map_or(0, byte);
                    call!(
                        host::msime_client_grid_helpcode(h, op, key),
                        engine::msime_engine_input_grid_key(
                            i,
                            key.into(),
                            u32::from(op) + 1,
                            null_mut()
                        )
                    )
                }
                "balance_paired_punctuation" => {
                    let key = byte(arg);
                    call!(
                        host::msime_client_balance_paired_punctuation_after_auto_close(h, key),
                        engine::msime_engine_input_balance_paired(
                            i,
                            (&key as *const u8).cast(),
                            1,
                            null_mut()
                        )
                    )
                }
                "focus" => {
                    let active = arg.as_bool().unwrap();
                    if self.arm == Arm::Host {
                        host_ok(host::msime_client_focus(h, active))
                    } else {
                        self.focus(if active { 0 } else { 1 }, 0)
                    }
                }
                "set_field_traits" => {
                    let traits = number(arg) as u32;
                    if self.arm == Arm::Host {
                        host::msime_client_set_field_traits(h, traits);
                        true
                    } else {
                        self.focus(4, traits)
                    }
                }
                "set_active" => {
                    let active = arg.as_bool().unwrap();
                    if self.arm == Arm::Host {
                        host::msime_client_set_active(h, active);
                        true
                    } else {
                        self.focus(if active { 2 } else { 3 }, 0)
                    }
                }
                "key" => {
                    let press = number(arg) as u32;
                    if self.arm == Arm::Host {
                        host::msime_client_key(h, press);
                        true
                    } else {
                        let mut event = key_event(3, 0, false);
                        event.press = press;
                        self.key(event)
                    }
                }
                "view" => {
                    self.raw_view();
                    true
                }
                "all_candidates" => {
                    self.rows(true);
                    true
                }
                "candidate_range" => {
                    let start = number(&arg["start"]) as usize;
                    let count = number(&arg["count"]) as usize;
                    let mut raw = null_mut();
                    if self.arm == Arm::Host {
                        host_ok(host::msime_client_candidate_range(h, start, count))
                    } else {
                        let status = engine::msime_engine_input_candidates_json(
                            i,
                            start as u32,
                            count as u32,
                            &mut raw,
                        );
                        if status == 0 {
                            engine_text(raw);
                        }
                        status == 0
                    }
                }
                "reset_cache" => call!(
                    host::msime_client_reset_cache(h),
                    engine::msime_engine_input_reset_cache(i)
                ),
                "update_preferences" => {
                    if let Some(patch) = arg.get("patch") {
                        merge(&mut self.preferences, patch)
                    }
                    let text=json!({"format_version":1,"revision":number(&arg["revision"]),"preferences":self.preferences}).to_string();
                    call!(
                        host::msime_client_update_preferences(h, text.as_ptr(), text.len()),
                        engine::msime_engine_input_reload(i, text.as_ptr().cast(), text.len())
                    )
                }
                "online_query" => {
                    let query = if self.arm == Arm::Host {
                        host_value(host::msime_client_online_query(h))["value"].take()
                    } else {
                        let mut raw = null_mut();
                        let status = engine::msime_engine_input_pending_query(i, 0, &mut raw);
                        assert_eq!(status, 0, "pending_query: {}", self.error());
                        serde_json::from_str(&engine_text(raw)).unwrap()
                    };
                    if !query.is_null() {
                        self.queries.insert(
                            arg.as_str().unwrap_or("current").to_owned(),
                            (query, self.preferences["cloud_candidate_provider"].clone()),
                        );
                    }
                    true
                }
                "apply_online_candidate"
                | "apply_online_candidates"
                | "apply_cloud_response"
                | "resolve_online_candidates" => {
                    let name = arg["query"].as_str().unwrap_or("current");
                    let (query, provider) = self
                        .queries
                        .get(name)
                        .cloned()
                        .unwrap_or_else(|| (Value::String(name.to_owned()), Value::Null));
                    let text = if query.is_string() {
                        query.as_str().unwrap().to_owned()
                    } else {
                        query.to_string()
                    };
                    let source = if op == "apply_cloud_response" {
                        0
                    } else {
                        source(&arg["source"])
                    };
                    if self.arm == Arm::Host {
                        let payload = if op == "apply_online_candidate" {
                            arg["candidate"].as_str().unwrap().to_owned()
                        } else if op == "apply_cloud_response" {
                            arg["body"].as_str().unwrap().to_owned()
                        } else {
                            arg["candidates"].to_string()
                        };
                        host_ok(match op {
                            "apply_online_candidate" => host::msime_client_apply_online_candidate(
                                h,
                                text.as_ptr(),
                                text.len(),
                                payload.as_ptr(),
                                payload.len(),
                                source as u8,
                            ),
                            "apply_online_candidates" => {
                                host::msime_client_apply_online_candidates(
                                    h,
                                    text.as_ptr(),
                                    text.len(),
                                    payload.as_ptr(),
                                    payload.len(),
                                    source as u8,
                                )
                            }
                            "apply_cloud_response" => host::msime_client_apply_cloud_response(
                                h,
                                text.as_ptr(),
                                text.len(),
                                payload.as_ptr(),
                                payload.len(),
                            ),
                            _ => host::msime_client_resolve_online_candidates(
                                h,
                                text.as_ptr(),
                                text.len(),
                                source as u8,
                            ),
                        })
                    } else {
                        let action = match op {
                            "apply_online_candidate" => "candidate",
                            "apply_online_candidates" => "candidates",
                            "apply_cloud_response" => "cloud_response",
                            _ => "resolve",
                        };
                        let mut answer = json!({"op":action,"query":query,"source":source});
                        for key in ["candidate", "candidates", "body"] {
                            if let Some(value) = arg.get(key) {
                                answer[key] = value.clone();
                            }
                        }
                        if op == "apply_cloud_response" {
                            answer["provider_json"] = provider;
                        }
                        let generation = query["generation"].as_u64().unwrap_or(0);
                        let text = answer.to_string();
                        engine::msime_engine_input_apply_online(
                            i,
                            generation,
                            online_kind(source),
                            text.as_ptr().cast(),
                            text.len(),
                            null_mut(),
                        ) == 0
                    }
                }
                "clear_online_candidates" => {
                    let source = source(&arg["source"]);
                    call!(
                        host::msime_client_clear_online_candidates(h, source as u8),
                        engine::msime_engine_input_clear_online(i, online_kind(source), null_mut())
                    )
                }
                "set_ai_credential" => {
                    let token = arg.as_str().unwrap();
                    call!(
                        host::msime_client_set_ai_credential(h, token.as_ptr(), token.len()),
                        engine::msime_engine_input_set_ai_credential(
                            i,
                            token.as_ptr().cast(),
                            token.len()
                        )
                    )
                }
                "set_lifecycle" => {
                    let value = number(arg) as u32;
                    if self.arm == Arm::Host {
                        host::msime_client_set_lifecycle(h, value);
                        true
                    } else {
                        engine::msime_engine_input_set_mode(i, 12, value.into(), null_mut()) == 0
                    }
                }
                _ => self.mode_step(op, arg),
            }
        }
    }

    fn mode_step(&mut self, op: &str, arg: &Value) -> bool {
        let boolean = matches!(
            op,
            "set_chinese_punctuation"
                | "set_paired_punctuation"
                | "set_english_mode"
                | "set_character_width"
                | "set_multilingual_output"
                | "set_nine_key_mode"
                | "set_caps_lock"
                | "set_private_session"
        );
        let value = if boolean {
            i64::from(arg.as_bool().unwrap())
        } else {
            arg.as_u64()
                .unwrap_or_else(|| panic!("no G1 equivalent for {op}")) as i64
        };
        if op == "set_caps_lock" {
            self.caps_lock = value != 0;
        }
        if self.arm == Arm::Host {
            host_ok(match op {
                "set_chinese_punctuation" => {
                    host::msime_client_set_chinese_punctuation(self.host, value != 0)
                }
                "set_paired_punctuation" => {
                    host::msime_client_set_paired_punctuation(self.host, value != 0)
                }
                "set_punctuation_lock" => {
                    host::msime_client_set_punctuation_lock(self.host, value as u8)
                }
                "set_english_mode" => host::msime_client_set_english_mode(self.host, value != 0),
                "set_character_width" => {
                    host::msime_client_set_character_width(self.host, value != 0)
                }
                "set_multilingual_output" => {
                    host::msime_client_set_multilingual_output(self.host, value != 0)
                }
                "set_nine_key_mode" => host::msime_client_set_nine_key_mode(self.host, value != 0),
                "set_key_grid" => host::msime_client_set_key_grid(self.host, value as u8),
                "set_caps_lock" => host::msime_client_set_caps_lock(self.host, value != 0),
                "set_candidate_page_size" => {
                    host::msime_client_set_candidate_page_size(self.host, value as u8)
                }
                "set_private_session" => {
                    host::msime_client_set_private_session(self.host, value != 0)
                }
                _ => panic!("unknown host mode {op}"),
            })
        } else {
            let mode = match op {
                "set_chinese_punctuation" => 1,
                "set_paired_punctuation" => 2,
                "set_punctuation_lock" => 3,
                "set_english_mode" => 4,
                "set_character_width" => 5,
                "set_multilingual_output" => 6,
                "set_nine_key_mode" => 7,
                "set_key_grid" => 8,
                "set_caps_lock" => 9,
                "set_candidate_page_size" => 10,
                "set_private_session" => 11,
                _ => panic!("no G1 equivalent for {op}"),
            };
            // SAFETY: 句柄有效，applied 是可选输出。
            unsafe { engine::msime_engine_input_set_mode(self.input, mode, value, null_mut()) == 0 }
        }
    }

    pub fn close(&mut self) {
        if self.arm == Arm::Host && self.host != 0 {
            assert!(host_ok(host::msime_client_destroy(self.host)));
            self.host = 0;
        }
        if self.arm == Arm::Input && !self.input.is_null() {
            // SAFETY: 只释放本线程仍有效的句柄，不在释放之后读取 View。
            assert_eq!(
                unsafe { engine::msime_engine_input_free(self.input) },
                0,
                "free: {}",
                self.error()
            );
            self.input = null_mut();
        }
    }
}

impl Drop for Driver {
    fn drop(&mut self) {
        self.close();
    }
}
