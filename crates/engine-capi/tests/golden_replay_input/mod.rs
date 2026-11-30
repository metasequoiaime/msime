//! 经正式输入句柄逐步对照核心 golden；不借用 v1 会话驱动输入。

use super::*;
use msime_engine_runtime::prefs::{edition::EditionTyping, typing::TypingPreferences};
use std::collections::BTreeSet;
use std::mem::size_of;

mod boundaries;
mod candidate_driver;
mod comparison;
mod host_boundaries;
mod mode_driver;
mod online_driver;
use boundaries::G1_EXCEPTIONS;

const REPLAYED_FLOOR: usize = 300 - G1_EXCEPTIONS.len();

#[test]
fn scripted_scenarios_match_the_core_api_through_input_handles() {
    let _engine = engine_lock();
    let work = tempfile::tempdir().unwrap();
    let scenarios = replay::selected_scenarios();
    let full_run = scenarios.len() == replay::selected_scenarios_from(None).len();
    let declared: BTreeMap<_, _> = G1_EXCEPTIONS.iter().copied().collect();
    assert_eq!(declared.len(), G1_EXCEPTIONS.len(), "重复的 G1 例外名称");
    let mut selected_exceptions = BTreeSet::new();
    let mut observed_exceptions = BTreeSet::new();
    let mut replayed = 0;
    let mut failures = Vec::new();
    for path in &scenarios {
        let spec = read_json(path);
        let name = spec["name"].as_str().unwrap();
        if declared.contains_key(name) {
            selected_exceptions.insert(name.to_owned());
        }
        let outcome = panic::catch_unwind(AssertUnwindSafe(|| {
            let mut expected = core_document(&spec, &work.path().join("core"));
            let (actual, unavailable) = partial_document(&spec, &work.path().join("input"));
            if let Some((step, _)) = &unavailable {
                // 缺入口只限制这个步骤及之后；已完成的前缀仍逐字段对照，不能由后面的不可达操作掩盖差异。
                expected["steps"].as_array_mut().unwrap().truncate(*step);
                expected.as_object_mut().unwrap().remove("final_journal");
            }
            let differences = comparison::compare(name, &expected, &actual);
            comparison::capture(name, &expected, &actual, &unavailable, &differences);
            (differences, unavailable)
        }));
        match outcome {
            Ok((differences, None)) if differences.is_empty() => replayed += 1,
            Ok((differences, None))
                if declared.contains_key(name)
                    && boundaries::expected_differences(name, &differences) =>
            {
                observed_exceptions.insert(name.to_owned());
            }
            Ok((differences, Some((step, operation))))
                if declared.contains_key(name)
                    && boundaries::expected_prefix_differences(name, &differences)
                    && boundaries::expected_unavailable_at(name, step, &operation) =>
            {
                observed_exceptions.insert(name.to_owned());
            }
            Ok((differences, unavailable)) => failures.push(format!(
                "{name}: {} differences; unavailable={unavailable:?}\n{}",
                differences.len(),
                differences
                    .iter()
                    .take(MAX_DIFFS_PER_SCENARIO)
                    .cloned()
                    .collect::<Vec<_>>()
                    .join("\n")
            )),
            Err(payload) => failures.push(format!("{name}: {}", panic_message(payload.as_ref()))),
        }
        assert_eq!(msime_engine_close_databases(), MSIME_ENGINE_OK);
    }
    eprintln!(
        "G1 golden replay: {replayed} of {} scenarios replayed, {} documented exceptions, {} unexpected failures",
        scenarios.len(),
        observed_exceptions.len(),
        failures.len()
    );
    assert_eq!(
        observed_exceptions,
        selected_exceptions,
        "例外的步骤、前缀或差异已变化，必须重新审阅 G1_EXCEPTIONS：\n{}",
        failures.join("\n")
    );
    assert!(failures.is_empty(), "{}", failures.join("\n"));
    if full_run {
        assert_eq!(
            selected_exceptions.len(),
            G1_EXCEPTIONS.len(),
            "例外名称必须对应真实场景"
        );
        assert_eq!(replayed, REPLAYED_FLOOR);
    }
}

fn preferences(options: &SessionOptions) -> Value {
    let mut value = serde_json::to_value(TypingPreferences::defaults(
        EditionTyping::full(),
        msime_engine_runtime::platform::compiled_platform(),
    ))
    .unwrap();
    value["scheme"] = json!(scheme_name(options.scheme));
    value["shuangpin_profile"] = json!(options.shuangpin_profile.name());
    value["korean"] = json!({"layout":match options.korean_layout {KoreanLayout::Dubeolsik=>"dubeolsik",KoreanLayout::Romaja=>"romaja"}});
    value["shuangpin_preedit_uses_raw"] = json!(options.shuangpin_preedit_uses_raw);
    value["shuangpin_preedit_separated"] = json!(options.shuangpin_preedit_separated);
    value["vietnamese"] = json!({"input_method": if options.vietnamese_input_method == InputMethod::Vni {"vni"} else {"telex"}, "tone_style":if options.vietnamese_tone_style == ToneStyle::Classic {"classic"} else {"modern"}});
    value["learning"] = json!(options.learning);
    value["enter_learns_english_word"] = json!(options.learn_english_on_enter);
    value["quanpin"] = json!({"autocorrect_transposition":options.autocorrect_types & autocorrect_type::TRANSPOSITION != 0,"autocorrect_neighbor":options.autocorrect_types & autocorrect_type::NEIGHBOR != 0});
    for key in ["quanpin_helpcode", "shuangpin_helpcode"] {
        value[key] = json!({"enabled":options.helpcode,"schema":options.helpcode_schema,"show_in_candidate_window":true,"trigger_key":""});
    }
    value["chinese_punctuation"] = json!(options.chinese_punctuation);
    value["paired_punctuation"] = json!(options.paired_punctuation);
    value["punctuation_lock"] =
        json!(["follow", "chinese", "english"][options.punctuation_lock as usize]);
    value["frequency"] = json!({"mode":options.frequency.mode.name(),"trigger_count":options.frequency.trigger_count,"linear_step":options.frequency.linear_step});
    value["fuzzy_pinyin"] = json!({"enabled":options.fuzzy_pinyin.rules != 0,"rules":FUZZY_RULES.iter().filter(|(bit,_)| options.fuzzy_pinyin.rules & bit != 0).map(|(_,name)| name.replace('_', "-")).collect::<Vec<_>>()});
    value["fuzzy_pinyin"]["seeded"] = json!(true);
    value["wubi_mixed_pinyin"] = json!(options.wubi.mixed_pinyin);
    value["wubi_z_wildcard"] = json!(options.wubi.z_wildcard);
    // 核心快照只带原始候选注释，不追加宿主的五笔反查码提示。
    value["wubi_code_hint"] = json!(false);
    // Core Session 不做宿主的四码自动提交和第五码顶字；通过正式可达偏好关闭编排，不改变产品默认值。
    value["wubi_auto_commit_unique"] = json!(false);
    value["wubi_fifth_code_top_commit"] = json!(false);
    value["wubi_profile"] = json!(match options.wubi.profile {
        WubiProfileKind::Wubi86 => "wubi86",
        WubiProfileKind::Wubi98 => "wubi98",
        WubiProfileKind::WubiXsj => "wubixsj",
    });
    value["mixed_input"] = json!({"english":options.english.mixed_candidates,"minimum_prefix":options.english.minimum_prefix,"emoji":options.expressive.emoji_candidates,"kaomoji":options.expressive.kaomoji_candidates,"quick_phrase":false,"first_page_count":options.english.first_page_count,"symbols":options.expressive.symbol_candidates,"japanese":options.japanese_mixing});
    for (name, enabled) in [
        ("unicode", options.local_modes.unicode),
        ("date_time", options.local_modes.date_time),
        ("quick_phrase", options.local_modes.quick_phrase),
        ("emoji", options.local_modes.emoji),
        ("kaomoji", options.local_modes.kaomoji),
        ("super_jianpin", options.local_modes.super_jianpin),
        ("temporary_english", options.local_modes.temporary_english),
        ("temporary_japanese", options.local_modes.temporary_japanese),
        ("expression", options.local_modes.expression),
        ("command", options.local_modes.command),
        ("mention", options.local_modes.mention),
        ("shift_letter_entry", options.local_modes.shift_letter_entry),
    ] {
        value["local_modes"][name] = json!(enabled);
    }
    value["local_modes"]["date_time_inline"] = json!(options.local_modes.date_time_inline);
    value["local_modes"]["date_time_menu"] = json!(options.local_modes.date_time_menu);
    value["local_modes"]["super_jianpin_slash"] = json!(options.local_modes.super_jianpin_slash);
    value["local_modes"]["chaizi"] = json!(options.local_modes.chaizi);
    value["local_modes"]["symbol"] = json!(options.local_modes.symbol);
    value["cloud_candidates"] = json!(false);
    value["ai_assistant"]["enabled"] = json!(false);
    value["candidate_page_size"] = json!(6);
    value["smart_punctuation"] = json!(false);
    value["sentence_association"]["neural_keyboard"] =
        json!(options.sentence_association.neural_keyboard);
    // 这是显式快照，三个完整文档标记阻止旧文档迁移覆盖夹具选择。
    for marker in [
        "smart_punctuation_migrated",
        "translation_ai_migrated",
        "keyboard_reranker_migrated",
    ] {
        value[marker] = json!(true);
    }
    value["next_word_prediction"] = json!(options.next_word_prediction);
    value["single_character_only"] = json!(options.single_character_only);
    value["caret_edit_suffix"] = json!(options.caret_edit_suffix);
    value
}

struct Input(*mut msime_engine_input);

impl Drop for Input {
    fn drop(&mut self) {
        assert_eq!(
            unsafe { msime_engine_input_free(self.0) },
            MSIME_ENGINE_OK,
            "{}",
            last_error()
        );
    }
}

impl Input {
    fn new(document: &Value) -> Self {
        let text = document.to_string();
        let mut raw = ptr::null_mut();
        assert_eq!(
            unsafe { msime_engine_input_new(text.as_ptr().cast(), text.len(), &mut raw) },
            MSIME_ENGINE_OK,
            "{}",
            last_error()
        );
        let input = Self(raw);
        let field = msime_engine_field {
            struct_size: size_of::<msime_engine_field>() as u32,
            op: MSIME_ENGINE_FOCUS,
            traits: 0,
        };
        assert_eq!(
            unsafe { msime_engine_input_focus(raw, &field, ptr::null_mut()) },
            MSIME_ENGINE_OK,
            "{}",
            last_error()
        );
        input
    }

    fn view(&self) -> Value {
        let mut output = ptr::null_mut();
        assert_eq!(
            unsafe { msime_engine_input_view_json(self.0, &mut output) },
            MSIME_ENGINE_OK,
            "{}",
            last_error()
        );
        serde_json::from_str(&take_string(output)).unwrap()
    }

    fn call(
        &self,
        call: impl FnOnce(*mut msime_engine_input, *mut msime_engine_input_result) -> i32,
        roots: &[String],
    ) -> Value {
        let mut output: msime_engine_input_result = unsafe { std::mem::zeroed() };
        output.struct_size = size_of::<msime_engine_input_result>() as u32;
        let status = call(self.0, &mut output);
        if status != MSIME_ENGINE_OK {
            return json!({"error":scrub(&last_error(),roots)});
        }
        // 在任何后续句柄调用之前复制借用字符串。
        let mut value = json!({"handled":output.status & MSIME_ENGINE_INPUT_HANDLED != 0});
        if output.status & MSIME_ENGINE_INPUT_HAS_COMMIT != 0 {
            value["commit"] = json!(lent(output.commit));
        }
        if output.status & MSIME_ENGINE_INPUT_HAS_DIAGNOSTIC != 0 {
            value["diagnostic"] = json!(scrub(&lent(output.diagnostic), roots));
        }
        value
    }

    fn key(&self, byte: u8, kind: u32, shift: bool, roots: &[String]) -> Value {
        let key = msime_engine_key_event {
            struct_size: size_of::<msime_engine_key_event>() as u32,
            kind,
            codepoint: u32::from(byte),
            modifiers: if shift {
                MSIME_ENGINE_INPUT_KEY_SHIFT
            } else {
                0
            },
            press: 0,
            caps_lock: 0,
            context_before: 0,
            geometry_id: 0,
            x: 0.0,
            y: 0.0,
        };
        self.call(|s, r| unsafe { msime_engine_input_key(s, &key, r) }, roots)
    }

    fn mode(&self, mode: u32, value: i64) -> i32 {
        unsafe { msime_engine_input_set_mode(self.0, mode, value, ptr::null_mut()) }
    }

    fn expand_initial_candidates(&self) -> bool {
        let generation = self.view()["generation"].as_u64().unwrap();
        let mut output = ptr::null_mut();
        assert_eq!(
            unsafe { msime_engine_input_candidates_json(self.0, 0, 0, &mut output) },
            MSIME_ENGINE_OK,
            "{}",
            last_error()
        );
        let expanded: Value = serde_json::from_str(&take_string(output)).unwrap();
        // 正式完整候选入口仅在 engine 真正展开暂扣尾部时换代；比行数能表达扩限但未新增行的情况。
        expanded["generation"].as_u64().unwrap() != generation
    }
}

struct Scenario {
    base: CapiScenario,
    input: Option<Input>,
    revision: u64,
    open_count: usize,
    cloud: bool,
    ai: bool,
}

fn document(spec: &Value, work: &Path) -> Value {
    let (value, unavailable) = partial_document(spec, work);
    assert!(
        unavailable.is_none(),
        "unavailable operation: {unavailable:?}"
    );
    value
}

fn partial_document(spec: &Value, work: &Path) -> (Value, Option<(usize, String)>) {
    let name = spec["name"].as_str().unwrap();
    let root = std::path::absolute(work.join(name)).unwrap();
    std::fs::create_dir_all(&root).unwrap();
    let mut options = reference_options();
    let options_spec = spec.get("options").cloned().unwrap_or_else(|| json!({}));
    apply_options(&mut options, &options_spec);
    let resources = root.join("resources");
    let mut scenario = Scenario {
        base: CapiScenario {
            root: root.clone(),
            resources: resources.clone(),
            roots: root_spellings(&root),
            options,
            content_id: options_spec["content_id"].as_str().unwrap_or("v1").into(),
            page_size: options_spec["page_size"].as_u64().unwrap_or(6) as usize,
            page: 0,
            paths: CapiPaths {
                resources: utf8(&resources),
                user_data: utf8(&root.join("user")),
                cache: utf8(&root.join("cache")),
                dictionaries: String::new(),
            },
            session: None,
        },
        input: None,
        revision: 1,
        open_count: 0,
        cloud: uses_online_source(spec, "cloud", CandidateSource::CloudSuggestion),
        ai: uses_online_source(spec, "ai", CandidateSource::AiSuggestion),
    };
    stage_fixture(&spec["fixture"], &resources);
    scenario.open();
    let mut steps = vec![json!({"op":"open","view":scenario.view()})];
    let mut unavailable = None;
    for (index, step) in spec["steps"].as_array().unwrap().iter().enumerate() {
        if step["op"] == "apply_online_candidates"
            && online_driver::kind(online_driver::source(&step["source"])).is_none()
        {
            unavailable = Some((
                index + 1,
                format!("apply_online_candidates source={}", step["source"]),
            ));
            break;
        }
        if matches!(
            step["op"].as_str(),
            Some("reset_context" | "set_personal_context_enabled")
        ) {
            unavailable = Some((index + 1, step["op"].as_str().unwrap().to_owned()));
            break;
        }
        if step["op"] == "finish" {
            if let Some(candidate) = step["arg"].as_u64() {
                let mut raw = ptr::null_mut();
                assert_eq!(
                    unsafe {
                        msime_engine_input_candidates_json(scenario.input().0, 0, 0, &mut raw)
                    },
                    MSIME_ENGINE_OK
                );
                let all: Value = serde_json::from_str(&take_string(raw)).unwrap();
                if candidate as usize >= all["candidates"].as_array().unwrap().len() {
                    unavailable = Some((index + 1, "finish out-of-range index".to_owned()));
                    break;
                }
            }
        }
        match scenario.step(step) {
            Ok(recorded) => steps.push(recorded),
            Err(operation) => {
                unavailable = Some((index + 1, operation));
                break;
            }
        }
    }
    scenario.close();
    let mut out = json!({"name":name,"steps":steps});
    if unavailable.is_none() && spec["dump_journal_at_end"].as_bool().unwrap_or(false) {
        out["final_journal"] = journal_tables(&scenario.base.paths.runtime().user(USER_JOURNAL));
    }
    assert_eq!(msime_engine_close_databases(), MSIME_ENGINE_OK);
    std::fs::remove_dir_all(&root).unwrap();
    (out, unavailable)
}

impl Scenario {
    fn input(&self) -> &Input {
        self.input.as_ref().unwrap()
    }
    fn close(&mut self) {
        self.input = None;
        flush_learning();
    }
    fn open(&mut self) {
        self.base.paths.prepare(&self.base.content_id).unwrap();
        let mut pref = self.preferences();
        pref["candidate_page_size"] = json!(self.base.page_size);
        let languages: Map<String, Value> = [
            ("cantonese", CANTONESE_DICTIONARY),
            ("zhuyin", ZHUYIN_DICTIONARY),
            ("stroke", STROKE_DICTIONARY),
        ]
        .into_iter()
        .filter_map(|(key, name)| {
            let path = self.base.resources.join(name);
            path.exists().then(|| (key.to_owned(), json!(path)))
        })
        .collect();
        let document = json!({"api_version":1,"paths":{"resources":self.base.paths.resources,"dictionaries":self.base.paths.dictionaries,"user_data":self.base.paths.user_data,"cache":self.base.paths.cache},"preferences":{"doc":{"format_version":1,"revision":1,"preferences":pref}},"surface":"desktop","statistics":false,"host":{"keyboard_reranker":false,"phrase_preedit":false,"korean_romaja":true},"resolved":{"language_dictionaries":languages,"wubi_dictionary":self.base.resources.join("msime-pinyin.db")}});
        if let Some(directory) = std::env::var_os("MSIME_GOLDEN_INPUT_DOCUMENTS") {
            let directory = PathBuf::from(directory);
            std::fs::create_dir_all(&directory).unwrap();
            let name = self.base.root.file_name().unwrap();
            let file = if self.open_count == 0 {
                directory.join(name).with_extension("json")
            } else {
                directory.join(format!(
                    "{}-open-{}.json",
                    name.to_string_lossy(),
                    self.open_count
                ))
            };
            std::fs::write(file, document.to_string()).unwrap();
        }
        self.open_count += 1;
        self.input = Some(Input::new(&document));
    }

    fn preferences(&self) -> Value {
        let mut pref = preferences(&self.base.options);
        if self.cloud {
            // 场景自己提供合成回包；正式 G3 仍要求在线开关和原查询身份，不经任何 HTTP 客户端。
            pref["cloud_candidates"] = json!(true);
            pref["cloud_candidate_provider"]["cache_enabled"] = json!(false);
        }
        if self.ai {
            pref["ai_assistant"]["enabled"] = json!(true);
            pref["ai_assistant"]["endpoint"] = json!("https://fixture.invalid/ai");
            pref["ai_assistant"]["model"] = json!("synthetic-golden-model");
        }
        pref
    }

    fn reload(&mut self) -> i32 {
        self.revision += 1;
        let document =
            json!({"format_version":1,"revision":self.revision,"preferences":self.preferences()})
                .to_string();
        unsafe {
            msime_engine_input_reload(self.input().0, document.as_ptr().cast(), document.len())
        }
    }
    fn view(&self) -> Value {
        let view = self.input().view();
        let candidates=view["candidates"].as_array().unwrap().iter().map(|c|json!({"word":c["text"],"code":c["code"],"annotation":c["annotation"],"source":c["source"],"corrected":c["corrected"],"fixed_position":c["fixed_position"]})).collect::<Vec<_>>();
        json!({"scheme":view["scheme"],"local_mode":view["local_mode"],"prediction":view["prediction"].as_bool().unwrap_or(false),"dedicated_english":view["dedicated_english"],"candidate_list_open":view["candidate_list_open"],"caret_byte":view["caret_position"],"conversion_focus_scalar":[view["conversion_focus_start"],view["conversion_focus_end"]],"preedit":view["preedit"],"editing_text":view["editing_text"],"conversion":view["conversion"],"spelling_symbols":view["spelling_symbols"],"candidates":candidates,"nine_key_spellings":view["nine_key_spellings"],"nine_key_reading":view["nine_key_reading"],"nine_key_strokes":view["nine_key_strokes"],"grid_helpcode_display":view["grid_helpcode_display"].as_str().unwrap_or("")})
    }
    fn step(&mut self, step: &Value) -> Result<Value, String> {
        let op = step["op"].as_str().unwrap();
        let arg = &step["arg"];
        let mut out = Map::new();
        out.insert("op".into(), json!(op));
        if !arg.is_null() {
            out.insert("arg".into(), arg.clone());
        }
        if let Some(result) = self.dispatch(op, arg, step, &mut out)? {
            out.insert("result".into(), result);
        }
        out.insert("view".into(), self.view());
        self.base.page = self.input().view()["page"].as_u64().unwrap() as usize;
        Ok(Value::Object(out))
    }
    fn dispatch(
        &mut self,
        op: &str,
        arg: &Value,
        step: &Value,
        out: &mut Map<String, Value>,
    ) -> Result<Option<Value>, String> {
        let roots = &self.base.roots;
        Ok(match op {
            "type" | "grid_key" => {
                let mut unhandled = Vec::new();
                let mut commit = None::<String>;
                let mut diagnostics = Vec::new();
                let mut errors = Vec::new();
                for (index, byte) in arg.as_str().unwrap().bytes().enumerate() {
                    let result = if op == "grid_key" {
                        self.input().call(
                            |s, r| unsafe {
                                msime_engine_input_grid_key(
                                    s,
                                    u32::from(byte),
                                    MSIME_ENGINE_GRID_KEY,
                                    r,
                                )
                            },
                            roots,
                        )
                    } else {
                        self.input()
                            .key(byte, MSIME_ENGINE_INPUT_KEY_CHAR, false, roots)
                    };
                    if result["handled"] == false {
                        unhandled.push(index);
                    }
                    if let Some(s) = result["commit"].as_str() {
                        commit.get_or_insert_default().push_str(s);
                    }
                    if let Some(d) = result.get("diagnostic") {
                        diagnostics.push(d.clone());
                    }
                    if let Some(e) = result.get("error") {
                        errors.push(json!({"error":e}));
                    }
                }
                let mut value = json!({"handled":unhandled.is_empty()});
                if !unhandled.is_empty() {
                    value["unhandled_at"] = json!(unhandled);
                }
                if let Some(c) = commit {
                    value["commit"] = json!(c);
                }
                if !diagnostics.is_empty() {
                    value["diagnostics"] = json!(diagnostics);
                }
                if !errors.is_empty() {
                    value["errors"] = json!(errors);
                }
                Some(value)
            }
            "char" | "punctuation" => Some(self.input().key(
                arg.as_str().unwrap().as_bytes()[0],
                if op == "char" {
                    MSIME_ENGINE_INPUT_KEY_CHAR
                } else {
                    MSIME_ENGINE_INPUT_KEY_PUNCT
                },
                step["shift"].as_bool().unwrap_or(false),
                roots,
            )),
            "command" => {
                let command = match Command::from_name(arg.as_str().unwrap()).unwrap() {
                    Command::Backspace => 0,
                    Command::CommitCandidate => 1,
                    Command::CommitRaw => 2,
                    Command::Cancel => 3,
                    Command::MoveLeft => 4,
                    Command::MoveRight => 5,
                    Command::MoveHome => 6,
                    Command::MoveEnd => 7,
                    Command::DeleteForward => 8,
                    Command::CycleKanaVariant => 10,
                    Command::CommitReading => 11,
                    Command::CommitRawWithoutLearning => 15,
                    Command::ConvertHanja => 16,
                    Command::ConversionLeft => 17,
                    Command::ConversionRight => 18,
                };
                Some(self.input().call(
                    |s, r| unsafe { msime_engine_input_command(s, command, r) },
                    roots,
                ))
            }
            "set_nine_key_enabled"
            | "set_key_grid"
            | "set_dedicated_english"
            | "set_chinese_punctuation_enabled"
            | "set_paired_punctuation_enabled"
            | "set_punctuation_lock" => {
                let (mode, value) = match op {
                    "set_nine_key_enabled" => (
                        MSIME_ENGINE_INPUT_MODE_NINE_KEY,
                        i64::from(arg.as_bool().unwrap()),
                    ),
                    "set_key_grid" => (
                        MSIME_ENGINE_INPUT_MODE_KEY_GRID,
                        match arg.as_str().unwrap() {
                            "none" => 0,
                            "nine_key" => 1,
                            "fourteen_key" => 2,
                            "nine_key_shuangpin" => 3,
                            "eighteen_key" => 4,
                            _ => panic!("unknown grid"),
                        },
                    ),
                    "set_dedicated_english" => (
                        MSIME_ENGINE_INPUT_MODE_ENGLISH,
                        i64::from(arg.as_bool().unwrap()),
                    ),
                    "set_chinese_punctuation_enabled" => (
                        MSIME_ENGINE_INPUT_MODE_CHINESE_PUNCT,
                        i64::from(arg.as_bool().unwrap()),
                    ),
                    "set_paired_punctuation_enabled" => (
                        MSIME_ENGINE_INPUT_MODE_PAIRED_PUNCT,
                        i64::from(arg.as_bool().unwrap()),
                    ),
                    _ => (MSIME_ENGINE_INPUT_MODE_PUNCT_LOCK, arg.as_i64().unwrap()),
                };
                let status = self.input().mode(mode, value);
                (status != MSIME_ENGINE_OK).then(|| json!({"error":scrub(&last_error(),roots)}))
            }
            "reset_cache" => {
                assert_eq!(
                    unsafe { msime_engine_input_reset_cache(self.input().0) },
                    MSIME_ENGINE_OK
                );
                None
            }
            "expand_initial_candidates" => {
                Some(json!({"grew":self.input().expand_initial_candidates()}))
            }
            "balance_paired_punctuation_after_auto_close" => {
                let text = arg.as_str().unwrap();
                assert_eq!(
                    unsafe {
                        msime_engine_input_balance_paired(
                            self.input().0,
                            text.as_ptr().cast(),
                            text.len(),
                            ptr::null_mut(),
                        )
                    },
                    MSIME_ENGINE_OK
                );
                None
            }
            "reopen" | "new_generation" => {
                self.close();
                if op == "new_generation" {
                    self.base.content_id = arg.as_str().unwrap().into();
                } else if let Some(changed) = step.get("options") {
                    apply_options(&mut self.base.options, changed);
                }
                self.open();
                None
            }
            "dump_journal" | "query" | "validate_entry" | "dict_list" => {
                self.base.dispatch(op, arg, step, out)
            }
            "candidate_key" => {
                let key = arg.as_str().unwrap().as_bytes()[0];
                assert!((b'1'..=b'9').contains(&key));
                let view = self.input().view();
                // 核心的数字键入口在 VNI/注音拼写时回到字符入口；空闲数字也必须作为字符交给宿主，不能伪造候选索引。
                let spelling_digit = matches!(
                    self.base.options.scheme,
                    SchemeType::Vietnamese | SchemeType::Zhuyin
                ) && view["spelling_symbols"]
                    .as_str()
                    .unwrap()
                    .as_bytes()
                    .contains(&key);
                if spelling_digit || view["preedit"].as_str().unwrap().is_empty() {
                    return Ok(Some(self.input().key(
                        key,
                        MSIME_ENGINE_INPUT_KEY_CHAR,
                        false,
                        roots,
                    )));
                }
                let generation = view["generation"].as_u64().unwrap();
                let index = (view["page"].as_u64().unwrap() * view["page_size"].as_u64().unwrap())
                    as u32
                    + u32::from(key - b'1');
                Some(self.input().call(
                    |s, r| unsafe {
                        msime_engine_input_select(s, generation, index, MSIME_ENGINE_SELECT, 0, r)
                    },
                    roots,
                ))
            }
            "finish" => {
                let index = arg.as_u64().unwrap_or(0) as u32;
                // 正式 ABI 通过候选导航设置高亮，再用 Finish 结束组字；SelectAny 在韩文汉字表中会选汉字，不能代替 Finish。
                self.input().call(
                    |s, r| unsafe { msime_engine_input_command(s, 104, r) },
                    roots,
                );
                for _ in 0..index {
                    self.input().call(
                        |s, r| unsafe { msime_engine_input_command(s, 102, r) },
                        roots,
                    );
                }
                Some(
                    self.input()
                        .call(|s, r| unsafe { msime_engine_input_command(s, 9, r) }, roots),
                )
            }
            "select" | "select_on_page" | "select_edge" | "pin" | "remove" | "fix_position"
            | "clear_position" => {
                let view = self.input().view();
                let index = if let Some(index) = arg.as_u64() {
                    if op == "select_on_page" {
                        self.base.page * self.base.page_size + index as usize
                    } else {
                        index as usize
                    }
                } else {
                    let mut output = ptr::null_mut();
                    assert_eq!(
                        unsafe {
                            msime_engine_input_candidates_json(self.input().0, 0, 0, &mut output)
                        },
                        MSIME_ENGINE_OK
                    );
                    let all: Value = serde_json::from_str(&take_string(output)).unwrap();
                    all["candidates"]
                        .as_array()
                        .unwrap()
                        .iter()
                        .position(|c| c["text"] == arg["word"])
                        .ok_or_else(|| {
                            format!("{op} candidate word={}", arg["word"].as_str().unwrap())
                        })?
                } as u32;
                let generation = self.input().view()["generation"].as_u64().unwrap();
                let _ = view;
                if op == "select_edge" {
                    let edge = if step["edge"] == "first" {
                        MSIME_ENGINE_EDGE_FIRST_HAN
                    } else {
                        MSIME_ENGINE_EDGE_LAST_HAN
                    };
                    return Ok(Some(self.input().call(
                        |s, r| unsafe {
                            msime_engine_input_select_edge(s, generation, index, edge, r)
                        },
                        roots,
                    )));
                }
                let operation = match op {
                    "select" | "select_on_page" => MSIME_ENGINE_SELECT_ANY,
                    "pin" => MSIME_ENGINE_SELECT_PIN,
                    "remove" => MSIME_ENGINE_SELECT_REMOVE,
                    "fix_position" => MSIME_ENGINE_SELECT_FIX_POSITION,
                    _ => MSIME_ENGINE_SELECT_CLEAR_POSITION,
                };
                let position = step["position"].as_i64().unwrap_or(0) as i32;
                Some(self.input().call(
                    |s, r| unsafe {
                        msime_engine_input_select(s, generation, index, operation, position, r)
                    },
                    roots,
                ))
            }
            "choose_nine_key_spelling" => {
                let view = self.input().view();
                let index = arg.as_u64().map(|n| n as usize).unwrap_or_else(|| {
                    view["nine_key_spellings"]
                        .as_array()
                        .unwrap()
                        .iter()
                        .position(|s| s == &arg["spelling"])
                        .unwrap()
                });
                let generation = view["generation"].as_u64().unwrap();
                Some(self.input().call(
                    |s, r| unsafe {
                        msime_engine_input_nine_key(
                            s,
                            MSIME_ENGINE_NINE_KEY_CHOOSE_SPELLING,
                            generation,
                            index as u32,
                            ptr::null(),
                            0,
                            r,
                        )
                    },
                    roots,
                ))
            }
            "page" => {
                let target = moved_page(self.base.page, arg);
                while self.base.page < target {
                    self.input().call(
                        |s, r| unsafe { msime_engine_input_command(s, 100, r) },
                        roots,
                    );
                    self.base.page += 1;
                }
                while self.base.page > target {
                    self.input().call(
                        |s, r| unsafe { msime_engine_input_command(s, 101, r) },
                        roots,
                    );
                    self.base.page -= 1;
                }
                None
            }
            "apply_online_candidates" => {
                let source = online_driver::source(&step["source"]);
                let kind = online_driver::kind(source).expect("checked formal online source");
                let mut output = ptr::null_mut();
                assert_eq!(
                    unsafe { msime_engine_input_pending_query(self.input().0, kind, &mut output) },
                    MSIME_ENGINE_OK,
                    "{}",
                    last_error()
                );
                let query: Value = serde_json::from_str(&take_string(output)).unwrap();
                if query.is_null() {
                    return Ok(Some(json!({"applied":false,"no_query":true})));
                }
                let generation = query["generation"].as_u64().unwrap();
                let text = json!({"op":"candidates","query":query,"source":kind,"candidates":arg})
                    .to_string();
                let mut result: msime_engine_input_result = unsafe { std::mem::zeroed() };
                result.struct_size = size_of::<msime_engine_input_result>() as u32;
                assert_eq!(
                    unsafe {
                        msime_engine_input_apply_online(
                            self.input().0,
                            generation,
                            kind,
                            text.as_ptr().cast(),
                            text.len(),
                            &mut result,
                        )
                    },
                    MSIME_ENGINE_OK,
                    "{}",
                    last_error()
                );
                Some(json!({"applied":result.answer!=0}))
            }
            "dict_edit" => {
                self.close();
                let text=json!({"previous":arg["previous"],"replacement":arg["replacement"],"request_id":arg["request_id"].as_str().unwrap_or_default()}).to_string();
                let status = unsafe {
                    msime_engine_user_dict_edit(
                        &self.base.paths.abi(),
                        text.as_ptr().cast(),
                        text.len(),
                    )
                };
                let result = if status == MSIME_ENGINE_OK {
                    json!({"success":true})
                } else {
                    json!({"success":false,"error":scrub(&last_error(),&self.base.roots)})
                };
                self.open();
                Some(result)
            }
            "switch_scheme" => {
                self.base.options.scheme = (0..=u8::MAX)
                    .filter_map(SchemeType::from_u8)
                    .find(|scheme| scheme_name(*scheme) == arg.as_str().unwrap())
                    .unwrap();
                let status = self.reload();
                (status != MSIME_ENGINE_OK)
                    .then(|| json!({"error":scrub(&last_error(),&self.base.roots)}))
            }
            "set_helpcode_schema" => {
                self.base.options.helpcode_schema = arg.as_str().unwrap().into();
                Some(json!({"accepted":self.reload()==MSIME_ENGINE_OK}))
            }
            "set_helpcode_enabled" | "set_wubi_mixed_pinyin" => {
                if op == "set_helpcode_enabled" {
                    self.base.options.helpcode = arg.as_bool().unwrap();
                } else {
                    self.base.options.wubi.mixed_pinyin = arg.as_bool().unwrap();
                }
                let status = self.reload();
                (status != MSIME_ENGINE_OK)
                    .then(|| json!({"error":scrub(&last_error(),&self.base.roots)}))
            }
            _ => panic!("G1 adapter has no mapping for {op}"),
        })
    }
}

fn uses_online_source(spec: &Value, name: &str, source: CandidateSource) -> bool {
    spec["steps"].as_array().unwrap().iter().any(|step| {
        step["op"] == "apply_online_candidates"
            && (step["source"] == name || step["source"] == source_constant(source))
    })
}

fn core_document(spec: &Value, work: &Path) -> Value {
    let page_size = spec["options"]["page_size"].as_u64().unwrap_or(6) as usize;
    let mut views = Vec::new();
    let recorded = replay::replay_scenario_observed(spec, work, |session| {
        let snapshot = session.display_snapshot();
        let candidates=snapshot.candidates.iter().enumerate().map(|(i,c)|json!({"word":c.word.as_str(),"code":c.pinyin.as_str(),"annotation":snapshot.candidate_annotations.get(i).cloned().unwrap_or_default(),"source":source_constant(c.source),"corrected":!c.corrected_from.as_str().is_empty(),"fixed_position":c.fixed_position})).collect::<Vec<_>>();
        views.push(json!({"scheme":scheme_constant(snapshot.scheme),"local_mode":snapshot.local_mode.name(),"prediction":snapshot.prediction,"dedicated_english":snapshot.dedicated_english,"candidate_list_open":snapshot.candidate_list_open,"caret_byte":snapshot.caret_position,"conversion_focus_scalar":[snapshot.conversion_focus.0,snapshot.conversion_focus.1],"preedit":snapshot.preedit,"editing_text":snapshot.editing_text,"conversion":snapshot.conversion,"spelling_symbols":snapshot.spelling_symbols,"candidates":candidates,"nine_key_spellings":snapshot.nine_key_spellings,"nine_key_reading":snapshot.nine_key_reading,"nine_key_strokes":snapshot.nine_key_strokes,"grid_helpcode_display":snapshot.grid_helpcode_display}));
    });
    let mut page = 0;
    let mut previous_key = Value::Null;
    let steps = recorded["steps"]
        .as_array()
        .unwrap()
        .iter()
        .zip(views)
        .map(|(step, mut view)| {
            let op = step["op"].as_str().unwrap();
            let key = json!([
                view["editing_text"],
                view["candidates"]
                    .as_array()
                    .unwrap()
                    .iter()
                    .map(|c| c["word"].clone())
                    .collect::<Vec<_>>()
            ]);
            if op == "page" {
                page = moved_page(page, &step["arg"]);
            } else if !keeps_page(op) && key != previous_key {
                page = 0;
            }
            previous_key = key;
            let all = view["candidates"].as_array().unwrap();
            view["candidates"] = json!(all
                .iter()
                .skip(page * page_size)
                .take(page_size)
                .cloned()
                .collect::<Vec<_>>());
            let mut out = Map::new();
            for key in ["op", "arg", "result", "journal", "rows"] {
                if let Some(value) = step.get(key) {
                    out.insert(key.into(), value.clone());
                }
            }
            out.insert("view".into(), view);
            Value::Object(out)
        })
        .collect::<Vec<_>>();
    let mut out = json!({"name":recorded["name"],"steps":steps});
    if let Some(j) = recorded.get("final_journal") {
        out["final_journal"] = j.clone();
    }
    out
}

// 真实 reader 也必须保留夹具里显式关闭的开关，不能只比较直接反序列化出的 TypingPreferences。
#[test]
fn input_preferences_keep_explicit_flags_after_reader_migrations() {
    let mut fields = preferences(&reference_options());
    fields["sentence_association"]["neural_keyboard"] = json!(false);
    let document = json!({"format_version":1,"revision":1,"preferences":fields}).to_string();
    let read = msime_engine_runtime::prefs::reader::decode(document.as_bytes()).unwrap();
    assert!(!read.typing.smart_punctuation);
    assert!(!read.typing.sentence_association.neural_keyboard);
}

// 偏好中的模糊音标识和 v1 JSON 的标识不同；先核对文档真正恢复了原位掩码，避免新版 reader 把未知枚举静默丢掉。
#[test]
fn input_preferences_preserve_every_fuzzy_rule() {
    for bit in 0..11 {
        let mut options = reference_options();
        options.fuzzy_pinyin.rules = 1 << bit;
        let typed: TypingPreferences = serde_json::from_value(preferences(&options)).unwrap();
        assert_eq!(
            typed.fuzzy_pinyin.active_rules(),
            options.fuzzy_pinyin.rules
        );
    }
}

#[test]
fn input_preferences_preserve_both_shuangpin_preedit_controls() {
    for raw in [false, true] {
        for separated in [false, true] {
            let mut options = reference_options();
            options.shuangpin_preedit_uses_raw = raw;
            options.shuangpin_preedit_separated = separated;
            let document =
                json!({"format_version":1,"revision":1,"preferences":preferences(&options)})
                    .to_string();
            let read = msime_engine_runtime::prefs::reader::decode(document.as_bytes()).unwrap();
            assert_eq!(read.typing.shuangpin_preedit_uses_raw, raw);
            assert_eq!(read.typing.shuangpin_preedit_separated, separated);
        }
    }
}

#[test]
fn input_full_candidate_panel_reports_real_initial_expansion_and_then_no_growth() {
    let _engine = engine_lock();
    let work = tempfile::tempdir().unwrap();
    // 和核心 session/tests.rs 的 initial_fixture 一样，30 个单字超过声母首批 24 行，第二次展开必须返回 false。
    let rows = (0..30)
        .map(|index| {
            format!(
                "('ni','n','{}',{})",
                char::from_u32(0x4e00 + index).unwrap(),
                1000 - index
            )
        })
        .collect::<Vec<_>>()
        .join(",");
    let sql = format!("CREATE TABLE tbl_1_n(key TEXT,jp TEXT,value TEXT,weight INTEGER);INSERT INTO tbl_1_n VALUES{rows};");
    let spec = json!({"name":"synthetic_g1_initial_expansion","fixture":{"databases":{"msime-pinyin.db":sql}},"steps":[{"op":"type","arg":"n"},{"op":"expand_initial_candidates"},{"op":"expand_initial_candidates"}]});
    let expected = core_document(&spec, &work.path().join("core"));
    assert_eq!(expected["steps"][2]["result"]["grew"], true);
    assert_eq!(expected["steps"][3]["result"]["grew"], false);
    let actual = document(&spec, &work.path().join("input"));
    assert_eq!(actual, expected);
}

#[test]
fn input_wubi_host_auto_commit_preferences_represent_the_core_dispatch() {
    let _engine = engine_lock();
    let work = tempfile::tempdir().unwrap();
    let selected = replay::selected_scenarios_from(Some("wubi_mixed_native_four_code"));
    let spec = read_json(&selected[0]);
    let mut options = reference_options();
    apply_options(&mut options, &spec["options"]);
    let typed: TypingPreferences = serde_json::from_value(preferences(&options)).unwrap();
    assert!(!typed.wubi_auto_commit_unique);
    assert!(!typed.wubi_fifth_code_top_commit);
    let expected = core_document(&spec, &work.path().join("core"));
    // 完整的四码场景不由宿主提前提交；第五码的混输扩展另按 Runtime 正式行为验收。
    assert!(expected["steps"][1]["result"].get("commit").is_none());
    let actual = document(&spec, &work.path().join("input"));
    assert_eq!(actual, expected);
}

#[test]
fn input_finish_closes_the_hanja_list_without_selecting_a_hanja_candidate() {
    let _engine = engine_lock();
    let work = tempfile::tempdir().unwrap();
    let selected = replay::selected_scenarios_from(Some("ko_hanja_conversion"));
    let spec = read_json(&selected[0]);
    let expected = core_document(&spec, &work.path().join("core"));
    assert_eq!(expected["steps"][18]["result"]["commit"], "님");
    let actual = document(&spec, &work.path().join("input"));
    assert_eq!(actual, expected);
}
