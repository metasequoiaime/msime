//! G5 插件表只接收宿主已经解析的内容；刷新和失败诊断沿用 host-api 的表替换顺序。

use crate::abi::{input_str, msime_engine_input, Failure};
use crate::input::with_input;
use msime_engine::{CommandTableEntry, HelpcodeKeymap, MentionEntry, QuickPhraseEntry};
use msime_engine_runtime::session::initial_tables::InitialTables;
use msime_engine_runtime::session::standalone::TypingEffect;
use msime_engine_runtime::support::diagnostics;
use serde::de::{MapAccess, Visitor};
use serde::{Deserialize, Deserializer};
use std::collections::HashMap;
use std::ffi::c_char;
use std::fmt;
use std::marker::PhantomData;
use std::sync::Arc;

// serde 的结构体默认也接受数组；边界明确要求对象，同时从原始 MapAccess 解码以保留重复字段检查。
pub(crate) struct Object<T>(pub(crate) T);
impl<'de, T: Deserialize<'de>> Deserialize<'de> for Object<T> {
    fn deserialize<D: Deserializer<'de>>(deserializer: D) -> Result<Self, D::Error> {
        struct ObjectVisitor<T>(PhantomData<T>);
        impl<'de, T: Deserialize<'de>> Visitor<'de> for ObjectVisitor<T> {
            type Value = Object<T>;
            fn expecting(&self, formatter: &mut fmt::Formatter<'_>) -> fmt::Result {
                formatter.write_str("an object")
            }
            fn visit_map<M: MapAccess<'de>>(self, map: M) -> Result<Self::Value, M::Error> {
                T::deserialize(serde::de::value::MapAccessDeserializer::new(map)).map(Object)
            }
        }
        deserializer.deserialize_map(ObjectVisitor(PhantomData))
    }
}

fn present<'de, D: Deserializer<'de>, T: Deserialize<'de>>(
    deserializer: D,
) -> Result<Option<T>, D::Error> {
    T::deserialize(deserializer).map(Some)
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct Tables {
    #[serde(default, deserialize_with = "present")]
    command_table: Option<Vec<Object<Command>>>,
    #[serde(default, deserialize_with = "present")]
    mention_entries: Option<Vec<Object<Mention>>>,
    #[serde(default, deserialize_with = "present")]
    quick_phrase_table: Option<Vec<Object<Phrase>>>,
    #[serde(default, deserialize_with = "present")]
    helpcode_table: Option<Option<HashMap<String, String>>>,
    #[serde(default, deserialize_with = "present")]
    typing_effect: Option<Object<TypingEffect>>,
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct Command {
    trigger: String,
    title: String,
    template: String,
}
#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct Mention {
    text: String,
    key: String,
    phone: String,
}
#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct Phrase {
    key: String,
    text: String,
}

/// 构造与 live 替换只经过这一份原文解码和类型转换，保留对象形状与重复字段校验。
pub(crate) fn decode_tables(text: &str) -> crate::abi::Outcome<InitialTables> {
    let Object(tables): Object<Tables> =
        serde_json::from_str(text).map_err(|_| Failure::invalid("invalid tables JSON object"))?;
    Ok(InitialTables {
        command_table: tables.command_table.map(|rows| {
            rows.into_iter()
                .map(|Object(row)| CommandTableEntry {
                    trigger: row.trigger,
                    title: row.title,
                    template: row.template,
                })
                .collect()
        }),
        mention_entries: tables.mention_entries.map(|rows| {
            rows.into_iter()
                .map(|Object(row)| MentionEntry {
                    text: row.text,
                    key: row.key,
                    phone: row.phone,
                })
                .collect()
        }),
        quick_phrase_table: tables.quick_phrase_table.map(|rows| {
            rows.into_iter()
                .map(|Object(row)| QuickPhraseEntry {
                    key: row.key,
                    text: row.text,
                })
                .collect()
        }),
        helpcode_table: tables
            .helpcode_table
            .map(|codes| codes.map(|codes| Arc::new(HelpcodeKeymap::from_codes(codes)))),
        typing_effect: tables.typing_effect.map(|Object(effect)| effect),
    })
}

/// 替换请求中出现的插件表；省略的键保持原值，空数组清空表，`helpcode_table: null` 回到方案自己的表。刷新失败只报告诊断，不改变返回成功的契约；JSON 形状错误在任何替换之前拒绝。符号集属于宿主的符号目录查询，不是这里的表。
///
/// # Safety
/// `input` 是有效输入句柄，`json` 指向 `len` 个调用期间不变的可读字节。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_input_tables_set(
    input: *mut msime_engine_input,
    json: *const c_char,
    len: usize,
) -> i32 {
    with_input(input, |state| {
        // SAFETY: 调用方保证缓冲区有效，句柄的 owner 和重入检查已完成。
        let text = unsafe { input_str(json, len, "tables JSON") }?;
        let tables = decode_tables(text)?;
        let session = state.session.input_mut();
        if let Some(table) = tables.command_table {
            if let Err(error) = session.runtime.set_command_table(&table) {
                diagnostics::report("command table view not refreshed", &error.to_string());
            }
            session.options.command_table = table;
        }
        if let Some(entries) = tables.mention_entries {
            if let Err(error) = session.runtime.set_mention_entries(&entries) {
                diagnostics::report("mention list view not refreshed", &error.to_string());
            }
            session.options.mention_entries = entries;
        }
        if let Some(table) = tables.quick_phrase_table {
            if let Err(error) = session.runtime.set_quick_phrase_table(&table) {
                diagnostics::report("quick phrase view not refreshed", &error.to_string());
            }
            session.options.quick_phrase_table = table;
        }
        if let Some(table) = tables.helpcode_table {
            match session.runtime.set_helpcode_table(table.clone()) {
                Ok(()) => session.options.helpcode_table = table,
                Err(error) => {
                    diagnostics::report("helpcode table not replaced", &error.to_string())
                }
            }
        }
        session.refresh_plugin_commands();
        if let Some(effect) = tables.typing_effect {
            state.session.set_typing_effect(effect);
        }
        Ok(())
    })
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::input::test_support;
    use crate::*;
    use msime_engine_runtime::session::standalone::HOST_JSON_LIMIT;

    fn with_handle(body: impl FnOnce(*mut msime_engine_input)) {
        let fixture = test_support::Fixture::new();
        let text = fixture.document.to_string();
        let mut handle = std::ptr::null_mut();
        assert_eq!(
            unsafe { msime_engine_input_new(text.as_ptr().cast(), text.len(), &mut handle) },
            MSIME_ENGINE_OK
        );
        body(handle);
        assert_eq!(unsafe { msime_engine_input_free(handle) }, MSIME_ENGINE_OK);
    }

    fn set(handle: *mut msime_engine_input, text: &str) -> i32 {
        unsafe { msime_engine_input_tables_set(handle, text.as_ptr().cast(), text.len()) }
    }

    #[test]
    fn tables_keep_absent_values_and_clear_only_present_tables() {
        with_handle(|handle| {
            let initial = r#"{"command_table":[{"trigger":"hello","title":"问候","template":"合成问候"}],"mention_entries":[{"text":"合成联系人","key":"he'cheng","phone":"000"}],"quick_phrase_table":[{"key":"hello","text":"合成短语"}],"helpcode_table":{"你":"ab"},"typing_effect":{"style":1,"combo_counter":true,"tier_sound":true}}"#;
            assert_eq!(set(handle, initial), MSIME_ENGINE_OK);
            let mut generation = 0;
            assert_eq!(
                with_input(handle, |state| {
                    let input = state.session.input();
                    assert_eq!(input.options.command_table[0].template, "合成问候");
                    assert_eq!(input.options.mention_entries[0].phone, "000");
                    assert_eq!(input.options.quick_phrase_table[0].text, "合成短语");
                    assert_eq!(
                        input.options.helpcode_table,
                        Some(Arc::new(HelpcodeKeymap::from_codes(HashMap::from([(
                            "你".into(),
                            "ab".into()
                        )]))))
                    );
                    generation = input.runtime.view().generation;
                    Ok(())
                }),
                MSIME_ENGINE_OK
            );
            assert_eq!(set(handle, "{}"), MSIME_ENGINE_OK);
            assert_eq!(
                with_input(handle, |state| {
                    assert_eq!(state.session.input().runtime.view().generation, generation);
                    assert_eq!(state.session.input().options.command_table.len(), 1);
                    Ok(())
                }),
                MSIME_ENGINE_OK
            );
            assert_eq!(
                set(handle, r#"{"command_table":[],"helpcode_table":null}"#),
                MSIME_ENGINE_OK
            );
            assert_eq!(
                with_input(handle, |state| {
                    let options = &state.session.input().options;
                    assert!(options.command_table.is_empty());
                    assert!(options.helpcode_table.is_none());
                    assert_eq!(options.mention_entries.len(), 1);
                    assert_eq!(options.quick_phrase_table.len(), 1);
                    Ok(())
                }),
                MSIME_ENGINE_OK
            );
        });
    }

    #[test]
    fn invalid_objects_never_partially_apply_and_duplicate_struct_fields_are_rejected() {
        with_handle(|handle| {
            for text in [
                "[]",
                "null",
                r#"{"command_table":null}"#,
                r#"{"unknown":[]}"#,
                r#"{"command_table":[],"command_table":[]}"#,
                r#"{"command_table":[["hello","title","text"]]}"#,
                r#"{"command_table":[{"trigger":"hello","title":"a","template":"b","trigger":"other"}]}"#,
                r#"{"mention_entries":[{"text":"a","key":"a","phone":"","unknown":0}]}"#,
                r#"{"quick_phrase_table":[{"key":"a","text":"b","text":"c"}]}"#,
                r#"{"typing_effect":[1,true,true]}"#,
                r#"{"typing_effect":{"style":1,"style":2}}"#,
                r#"{"command_table":[{"trigger":"hello","title":"a","template":"b"}],"typing_effect":null}"#,
            ] {
                assert_eq!(set(handle, text), MSIME_ENGINE_INVALID_ARGUMENT, "{text}");
                assert_eq!(
                    with_input(handle, |state| {
                        assert!(state.session.input().options.command_table.is_empty());
                        assert_eq!(state.session.input().runtime.view().generation, 0);
                        Ok(())
                    }),
                    MSIME_ENGINE_OK
                );
            }
        });
    }

    #[test]
    fn typing_effect_uses_existing_settings_and_absence_keeps_it_while_empty_object_resets_it() {
        use msime_engine_runtime::typing_effect::{
            ANSWER_COUNT, ANSWER_STYLE_SHIFT, ANSWER_TIER_SOUND,
        };
        with_handle(|handle| {
            assert_eq!(
                set(
                    handle,
                    r#"{"typing_effect":{"style":3,"combo_counter":false,"tier_sound":true}}"#
                ),
                MSIME_ENGINE_OK
            );
            let mut answer = 0;
            assert_eq!(
                unsafe { msime_engine_input_typing_effect(handle, 0, &mut answer) },
                MSIME_ENGINE_OK
            );
            assert_eq!(answer, 3 << ANSWER_STYLE_SHIFT);
            assert_eq!(answer & (ANSWER_COUNT | ANSWER_TIER_SOUND), 0);
            assert_eq!(set(handle, r#"{"command_table":[]}"#), MSIME_ENGINE_OK);
            assert_eq!(
                unsafe { msime_engine_input_typing_effect(handle, 0, &mut answer) },
                MSIME_ENGINE_OK
            );
            assert_eq!(answer, 3 << ANSWER_STYLE_SHIFT);
            assert_eq!(
                set(
                    handle,
                    r#"{"typing_effect":{"style":2,"combo_counter":true,"tier_sound":false}}"#
                ),
                MSIME_ENGINE_OK
            );
            assert_eq!(
                unsafe { msime_engine_input_typing_effect(handle, 0, &mut answer) },
                MSIME_ENGINE_OK
            );
            assert_eq!(answer, (2 << ANSWER_STYLE_SHIFT) | 1);
            assert_eq!(set(handle, r#"{"typing_effect":{}}"#), MSIME_ENGINE_OK);
            assert_eq!(
                unsafe { msime_engine_input_typing_effect(handle, 0, &mut answer) },
                MSIME_ENGINE_OK
            );
            assert_eq!(answer, 0);
        });
    }

    #[test]
    fn a_resolved_table_larger_than_the_preferences_document_limit_is_not_a_preferences_document() {
        with_handle(|handle| {
            // 多个合规短语插件合并后可超过偏好文档的 1 MiB；每行仍是四个小写字母和 199 个 UTF-16 单元的文本，行数低于 Engine 的 8192 行上限。
            let rows: Vec<_> = (0..2048usize)
                .map(|index| {
                    let key: String = [
                        b'a',
                        b'a' + ((index / 676) % 26) as u8,
                        b'a' + ((index / 26) % 26) as u8,
                        b'a' + (index % 26) as u8,
                    ]
                    .into_iter()
                    .map(char::from)
                    .collect();
                    serde_json::json!({"key":key,"text":"合".repeat(199)})
                })
                .collect();
            let text = serde_json::json!({"quick_phrase_table":rows}).to_string();
            assert!(text.len() > HOST_JSON_LIMIT);
            assert_eq!(set(handle, &text), MSIME_ENGINE_OK);
            assert_eq!(
                with_input(handle, |state| {
                    assert_eq!(state.session.input().options.quick_phrase_table.len(), 2048);
                    assert_eq!(
                        state.session.input().options.quick_phrase_table[0]
                            .text
                            .encode_utf16()
                            .count(),
                        199
                    );
                    Ok(())
                }),
                MSIME_ENGINE_OK
            );
        });
    }

    #[test]
    fn an_unrefreshable_phrase_table_reports_but_keeps_new_options_and_succeeds() {
        use std::ffi::CStr;
        use std::sync::Mutex;
        static LINES: Mutex<Vec<String>> = Mutex::new(Vec::new());
        unsafe extern "C" fn sink(line: *const c_char) {
            let text = unsafe { CStr::from_ptr(line) }
                .to_string_lossy()
                .into_owned();
            LINES.lock().unwrap().push(text);
        }
        struct Sink;
        impl Drop for Sink {
            fn drop(&mut self) {
                diagnostics::set_sink(None);
            }
        }
        let fixture = test_support::Fixture::new();
        for directory in ["resources", "dictionaries"] {
            std::fs::remove_file(fixture.root.path().join(directory).join("msime-pinyin.db"))
                .unwrap();
        }
        let text = fixture.document.to_string();
        let mut handle = std::ptr::null_mut();
        assert_eq!(
            unsafe { msime_engine_input_new(text.as_ptr().cast(), text.len(), &mut handle) },
            MSIME_ENGINE_OK
        );
        assert_eq!(
            set(handle, r#"{"helpcode_table":{"你":"ab"}}"#),
            MSIME_ENGINE_OK
        );
        assert_eq!(
            with_input(handle, |state| {
                state.session.focus(true).unwrap();
                state
                    .session
                    .dispatch(
                        msime_engine_runtime::session::actions::character(b'K', true),
                        None,
                    )
                    .unwrap();
                for byte in b"dh" {
                    state
                        .session
                        .dispatch(
                            msime_engine_runtime::session::actions::character(*byte, false),
                            None,
                        )
                        .unwrap();
                }
                assert_eq!(
                    state.session.input().runtime.view().local_mode,
                    "quick_phrase"
                );
                Ok(())
            }),
            MSIME_ENGINE_OK
        );
        LINES.lock().unwrap().clear();
        diagnostics::set_sink(Some(sink));
        let _sink = Sink;
        assert_eq!(
            set(
                handle,
                r#"{"command_table":[{"trigger":"sig","title":"签名","template":"新签名"}],"mention_entries":[{"text":"合成名字","key":"he'cheng","phone":""}],"quick_phrase_table":[{"key":"dh","text":"新短语"}],"helpcode_table":null}"#
            ),
            MSIME_ENGINE_OK
        );
        let categories: Vec<_> = LINES
            .lock()
            .unwrap()
            .iter()
            .filter_map(|line| {
                line.split_once(':')
                    .map(|(category, _)| category.to_owned())
            })
            .filter(|category| {
                [
                    "command table view not refreshed",
                    "mention list view not refreshed",
                    "quick phrase view not refreshed",
                    "helpcode table not replaced",
                ]
                .contains(&category.as_str())
            })
            .collect();
        assert_eq!(categories, ["quick phrase view not refreshed"]);
        assert_eq!(
            with_input(handle, |state| {
                let options = &state.session.input().options;
                assert_eq!(options.command_table[0].template, "新签名");
                assert_eq!(options.mention_entries[0].text, "合成名字");
                assert_eq!(options.quick_phrase_table[0].text, "新短语");
                assert!(options.helpcode_table.is_none());
                Ok(())
            }),
            MSIME_ENGINE_OK
        );
        assert_eq!(unsafe { msime_engine_input_free(handle) }, MSIME_ENGINE_OK);
    }
}
