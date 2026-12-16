//! 原生设置页控件的显示与可用规则：哪一行出现（`offered`）、出现时能不能改（`enabled`）。规则只在这里写一份，宿主照结果画，不各自按平台、版本或其他偏好判断；没有出现的行连同「?」一起不画，出现但不能改的行只禁用控件本身，「?」照样能点开。

use super::{ChineseScheme, InputScheme, Preferences};
use crate::edition::Edition;
use crate::host_surface::HostPlatform;
use serde::Serialize;

/// 「反引号后按部件拼音筛选」（#11804）。
pub const COMPONENT_FILTER_BACKTICK: &str = "quanpin_helpcode.component_filter_backtick";
/// 「单按 Shift 切英文后输出大写」（#11846）。
pub const SHIFT_TAP_UPPERCASE_ENGLISH: &str = "keybindings.shift_tap_uppercase_english";
/// 「左右 Shift 选词」（#12401）。
pub const SHIFT_TAP_SELECT_CANDIDATES: &str = "keybindings.shift_tap_select_candidates";
/// 「长按左 Option 打开符号面板」（#11859）。
pub const SYMBOL_PANEL_LEFT_OPTION_HOLD: &str = "keybindings.symbol_panel_left_option_hold";
/// 「五笔自造词位置」（#11863）。
pub const WUBI_PHRASE_PLACEMENT: &str = "wubi_phrase_placement";
/// 「保留英文的标点」（#11890）。
pub const PRESERVE_ENGLISH_PUNCTUATION: &str = "preserve_english_punctuation";
/// 「自动下载更新」（#11681）。
pub const UPDATE_AUTO_DOWNLOAD: &str = "update_auto_download";
/// 「选中文字造词」的快捷键（#11949）。
pub const ADD_SELECTED_WORD: &str = "keybindings.add_selected_word";
/// 「打开云剪贴板」快捷键（#11677）。
pub const OPEN_CLOUD_CLIPBOARD: &str = "keybindings.open_cloud_clipboard";
/// 「打开本地剪贴板」快捷键（#11390）。
pub const OPEN_LOCAL_CLIPBOARD: &str = "keybindings.open_local_clipboard";
/// 四类全拼纠错，顺序和原生输入页一致。
pub const QUANPIN_AUTOCORRECT_NEIGHBOR: &str = "quanpin.autocorrect_neighbor";
pub const QUANPIN_AUTOCORRECT_TRANSPOSITION: &str = "quanpin.autocorrect_transposition";
pub const QUANPIN_AUTOCORRECT_MISSING: &str = "quanpin.autocorrect_missing";
pub const QUANPIN_AUTOCORRECT_EXTRA: &str = "quanpin.autocorrect_extra";
/// 「候选纠错标注」（#12068）。
pub const CANDIDATE_CORRECTION_DISPLAY: &str = "candidate_correction_display";

/// 算规则要用到的宿主状态。
#[derive(Debug, Clone, Copy)]
pub struct SettingsHost<'a> {
    pub platform: HostPlatform,
    /// 偏好目录所属的版本，见 [`super::PreferencesStore::edition`]。
    pub edition: &'a Edition,
    /// 宿主报告的、用户已经加进系统输入法列表的方案。macOS 上每个方案是菜单栏里一个单独的输入模式，没加进列表的方案用户切不过去，它专属的设置也就用不上。
    pub enabled_input_modes: &'a [InputScheme],
}

/// 一行设置的状态。`key` 是它在偏好文档里的路径，嵌套键用 `.` 连接。
#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize)]
pub struct ControlState {
    pub key: &'static str,
    pub offered: bool,
    /// 没出现的行一律为假。
    pub enabled: bool,
    /// 由共享规则解析的开关状态，例如缺字段时的全拼纠错读法。
    #[serde(skip_serializing_if = "Option::is_none")]
    pub effective_value: Option<bool>,
}

/// 「保留英文的标点」里的一个键。`key` 是写进 `preserve_english_punctuation` 的值，`ascii` 是保留英文时上屏的字（与 `key` 相同），`chinese` 是不保留时它在中文标点下出的字。
#[derive(Debug, Clone, PartialEq, Eq, Serialize)]
pub struct PreservableKey {
    pub key: String,
    pub ascii: String,
    pub chinese: &'static str,
}

/// 原生设置页要的全部规则结果。
#[derive(Debug, Clone, PartialEq, Eq, Serialize)]
pub struct ControlsView {
    /// 固定顺序为 #11804、#11846、#11859、#11863、#11890、#11681、#11949、#11677、#11390、#12401、#12346 四类全拼纠错、#12068。
    pub controls: Vec<ControlState>,
    /// 标点契约 `preserveEnglish` 段的全部键，按契约顺序，见 [`crate::punctuation::preservable_english_catalog`]。
    pub preserve_english_keys: Vec<PreservableKey>,
}

impl ControlsView {
    /// `key` 那一行的状态；不是本模块的键时为 `None`。
    pub fn control(&self, key: &str) -> Option<ControlState> {
        self.controls
            .iter()
            .copied()
            .find(|control| control.key == key)
    }
}

/// 按偏好和宿主算出每一行的状态。纯计算，不读写文件。
pub fn settings_controls(preferences: &Preferences, host: &SettingsHost<'_>) -> ControlsView {
    let macos = host.platform == HostPlatform::Macos;
    let row = |key, offered: bool, enabled: bool| ControlState {
        key,
        offered,
        enabled: offered && enabled,
        effective_value: None,
    };
    let quanpin_autocorrect = macos && host.edition.offers(InputScheme::Quanpin);
    let autocorrect_row = |key, enabled| ControlState {
        effective_value: quanpin_autocorrect.then_some(enabled),
        ..row(key, quanpin_autocorrect, true)
    };
    // 保留英文只作用在中文标点表上：引擎给日文方案换日文标点表，韩文、越南文、藏文方案不出中文标点、一律写半角 ASCII（`msime_engine` 的 `uses_chinese_punctuation` 和 `is_japanese` 两个分支），剩下的正好是中文方案。
    let chinese_punctuation_table = host
        .edition
        .input_schemes
        .iter()
        .any(|scheme| ChineseScheme::of(*scheme).is_some());
    let wubi_enabled = host.edition.offers(InputScheme::Wubi)
        && host.enabled_input_modes.contains(&InputScheme::Wubi);
    ControlsView {
        controls: vec![
            // 只在 `quanpin_helpcode` 里读，与辅助码开关和码表无关。
            row(
                COMPONENT_FILTER_BACKTICK,
                host.edition.offers(InputScheme::Quanpin),
                true,
            ),
            // 只有 macOS 宿主读。单按 Shift 切换关掉时这一行变灰而不是消失，免得行随别的开关忽隐忽现（#10708）。
            row(
                SHIFT_TAP_UPPERCASE_ENGLISH,
                macos,
                preferences.keybindings.switch_language_shift,
            ),
            row(SYMBOL_PANEL_LEFT_OPTION_HOLD, macos, true),
            // 自造词受学习开关控制，关掉学习时不会造词，这一行也就不出现；与 Windows `wubi_phrase_placement_offered` 相同。
            row(
                WUBI_PHRASE_PLACEMENT,
                wubi_enabled && preferences.learning,
                true,
            ),
            row(
                PRESERVE_ENGLISH_PUNCTUATION,
                chinese_punctuation_table,
                true,
            ),
            // 下载由 macOS 设置应用的 Sparkle 执行。
            row(UPDATE_AUTO_DOWNLOAD, macos, true),
            // 读别的应用里选中的文字、打开添加个人词条窗口的是三个桌面宿主。
            row(ADD_SELECTED_WORD, host.platform.is_desktop(), true),
            // 原生设置页里只有 macOS 有云剪贴板面板；Windows 的录键在它自己的原生设置里，iOS 没有这个面板。
            row(OPEN_CLOUD_CLIPBOARD, macos, true),
            row(OPEN_LOCAL_CLIPBOARD, macos, true),
            // Windows 使用自己的原生页面。macOS 的选词和模式切换彼此独立。
            row(SHIFT_TAP_SELECT_CANDIDATES, macos, true),
            autocorrect_row(
                QUANPIN_AUTOCORRECT_NEIGHBOR,
                preferences.quanpin.autocorrect_neighbor,
            ),
            autocorrect_row(
                QUANPIN_AUTOCORRECT_TRANSPOSITION,
                preferences.quanpin.autocorrect_transposition,
            ),
            autocorrect_row(
                QUANPIN_AUTOCORRECT_MISSING,
                preferences.quanpin.autocorrect_missing_enabled(),
            ),
            autocorrect_row(
                QUANPIN_AUTOCORRECT_EXTRA,
                preferences.quanpin.autocorrect_extra_enabled(),
            ),
            row(
                CANDIDATE_CORRECTION_DISPLAY,
                macos
                    && (host.edition.offers(InputScheme::Quanpin)
                        || host.edition.offers(InputScheme::Shuangpin)),
                true,
            ),
        ],
        preserve_english_keys: crate::punctuation::preservable_english_catalog()
            .map(|(key, chinese)| PreservableKey {
                key: key.to_string(),
                ascii: key.to_string(),
                chinese,
            })
            .collect(),
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    const PLATFORMS: [HostPlatform; 6] = [
        HostPlatform::Windows,
        HostPlatform::Macos,
        HostPlatform::Linux,
        HostPlatform::Android,
        HostPlatform::Ios,
        HostPlatform::Harmony,
    ];

    /// 版本表直接从契约文件读，不经 `Edition::all()`：规则要对表里每个版本都成立，测试不能和被测代码共用同一份解析。
    fn contract_editions() -> Vec<(String, Vec<String>)> {
        let table: serde_json::Value =
            serde_json::from_str(include_str!("../../../../shared/contracts/editions.json"))
                .expect("editions.json");
        table["editions"]
            .as_array()
            .expect("editions")
            .iter()
            .map(|edition| {
                let schemes = edition["input_schemes"]
                    .as_array()
                    .expect("input_schemes")
                    .iter()
                    .map(|scheme| scheme.as_str().expect("scheme").to_owned())
                    .collect();
                (edition["id"].as_str().expect("id").to_owned(), schemes)
            })
            .collect()
    }

    fn all_schemes(edition: &Edition) -> Vec<InputScheme> {
        edition.input_schemes.clone()
    }

    fn view(
        preferences: &Preferences,
        platform: HostPlatform,
        edition: &Edition,
        modes: &[InputScheme],
    ) -> ControlsView {
        settings_controls(
            preferences,
            &SettingsHost {
                platform,
                edition,
                enabled_input_modes: modes,
            },
        )
    }

    #[test]
    fn controls_are_listed_in_a_fixed_order() {
        let keys: Vec<&str> = view(
            &Preferences::default(),
            HostPlatform::Macos,
            Edition::full(),
            &[],
        )
        .controls
        .iter()
        .map(|control| control.key)
        .collect();
        assert_eq!(
            keys,
            [
                COMPONENT_FILTER_BACKTICK,
                SHIFT_TAP_UPPERCASE_ENGLISH,
                SYMBOL_PANEL_LEFT_OPTION_HOLD,
                WUBI_PHRASE_PLACEMENT,
                PRESERVE_ENGLISH_PUNCTUATION,
                UPDATE_AUTO_DOWNLOAD,
                ADD_SELECTED_WORD,
                OPEN_CLOUD_CLIPBOARD,
                OPEN_LOCAL_CLIPBOARD,
                SHIFT_TAP_SELECT_CANDIDATES,
                QUANPIN_AUTOCORRECT_NEIGHBOR,
                QUANPIN_AUTOCORRECT_TRANSPOSITION,
                QUANPIN_AUTOCORRECT_MISSING,
                QUANPIN_AUTOCORRECT_EXTRA,
                CANDIDATE_CORRECTION_DISPLAY,
            ]
        );
    }

    #[test]
    fn quanpin_autocorrect_projects_values_in_macos_editions_that_offer_quanpin() {
        for (id, schemes) in contract_editions() {
            let edition = Edition::by_id(&id).expect("edition");
            let has_quanpin = schemes.iter().any(|scheme| scheme == "quanpin");
            for platform in PLATFORMS {
                let mut preferences = Preferences::for_edition(edition);
                preferences.quanpin.autocorrect_neighbor = false;
                preferences.quanpin.autocorrect_transposition = false;
                preferences.quanpin.autocorrect_extra = Some(true);
                let offered = platform == HostPlatform::Macos && has_quanpin;
                let view = view(&preferences, platform, edition, &[]);
                for (key, enabled) in [
                    (QUANPIN_AUTOCORRECT_NEIGHBOR, false),
                    (QUANPIN_AUTOCORRECT_TRANSPOSITION, false),
                    (QUANPIN_AUTOCORRECT_MISSING, false),
                    (QUANPIN_AUTOCORRECT_EXTRA, true),
                ] {
                    let state = view.control(key).unwrap();
                    assert_eq!(state.offered, offered, "{id} {platform:?} {key}");
                    assert_eq!(state.enabled, offered, "{id} {platform:?} {key}");
                    assert_eq!(state.effective_value, offered.then_some(enabled));
                }
            }
        }
    }

    #[test]
    fn correction_display_is_offered_for_mac_pinyin_editions() {
        for (id, offered) in [("full", true), ("pinyin", true), ("japanese", false)] {
            let edition = Edition::by_id(id).unwrap();
            for platform in PLATFORMS {
                let control = view(&Preferences::for_edition(edition), platform, edition, &[])
                    .control(CANDIDATE_CORRECTION_DISPLAY)
                    .unwrap();
                assert_eq!(control.offered, offered && platform == HostPlatform::Macos);
                assert_eq!(control.enabled, control.offered);
            }
        }
    }

    #[test]
    fn every_contract_edition_is_known() {
        let ids: Vec<String> = contract_editions().into_iter().map(|(id, _)| id).collect();
        let known: Vec<String> = Edition::all().iter().map(|e| e.id.clone()).collect();
        assert_eq!(ids, known);
        assert!(!ids.is_empty());
    }

    #[test]
    fn backtick_filter_follows_quanpin_in_every_edition() {
        for (id, schemes) in contract_editions() {
            let edition = Edition::by_id(&id).expect("edition");
            let quanpin = schemes.iter().any(|scheme| scheme == "quanpin");
            for platform in PLATFORMS {
                for helpcode_enabled in [false, true] {
                    let mut preferences = Preferences::for_edition(edition);
                    preferences.quanpin_helpcode.enabled = helpcode_enabled;
                    let control = view(&preferences, platform, edition, &all_schemes(edition))
                        .control(COMPONENT_FILTER_BACKTICK)
                        .unwrap();
                    assert_eq!(control.offered, quanpin, "{id} {platform:?}");
                    assert_eq!(control.enabled, quanpin, "{id} {platform:?}");
                }
            }
        }
    }

    #[test]
    fn macos_only_rows_are_offered_on_macos_in_every_edition() {
        for (id, _) in contract_editions() {
            let edition = Edition::by_id(&id).expect("edition");
            for platform in PLATFORMS {
                let macos = platform == HostPlatform::Macos;
                let controls = view(
                    &Preferences::for_edition(edition),
                    platform,
                    edition,
                    &all_schemes(edition),
                );
                for key in [
                    SYMBOL_PANEL_LEFT_OPTION_HOLD,
                    UPDATE_AUTO_DOWNLOAD,
                    OPEN_CLOUD_CLIPBOARD,
                    OPEN_LOCAL_CLIPBOARD,
                ] {
                    let control = controls.control(key).unwrap();
                    assert_eq!(control.offered, macos, "{id} {platform:?} {key}");
                    assert_eq!(control.enabled, macos, "{id} {platform:?} {key}");
                }
            }
        }
    }

    #[test]
    fn add_selected_word_is_offered_on_the_desktop_hosts_in_every_edition() {
        for (id, _) in contract_editions() {
            let edition = Edition::by_id(&id).expect("edition");
            for platform in PLATFORMS {
                let control = view(
                    &Preferences::for_edition(edition),
                    platform,
                    edition,
                    &all_schemes(edition),
                )
                .control(ADD_SELECTED_WORD)
                .unwrap();
                let desktop = matches!(
                    platform,
                    HostPlatform::Windows | HostPlatform::Macos | HostPlatform::Linux
                );
                assert_eq!(control.offered, desktop, "{id} {platform:?}");
                assert_eq!(control.enabled, desktop, "{id} {platform:?}");
            }
        }
    }

    #[test]
    fn shift_uppercase_is_offered_on_macos_and_disabled_without_shift_switching() {
        for (id, _) in contract_editions() {
            let edition = Edition::by_id(&id).expect("edition");
            for platform in PLATFORMS {
                for shift in [false, true] {
                    let mut preferences = Preferences::for_edition(edition);
                    preferences.keybindings.switch_language_shift = shift;
                    let controls = view(&preferences, platform, edition, &all_schemes(edition));
                    let control = controls.control(SHIFT_TAP_UPPERCASE_ENGLISH).unwrap();
                    let macos = platform == HostPlatform::Macos;
                    assert_eq!(control.offered, macos, "{id} {platform:?}");
                    assert_eq!(control.enabled, macos && shift, "{id} {platform:?} {shift}");
                    let select = controls.control(SHIFT_TAP_SELECT_CANDIDATES).unwrap();
                    assert_eq!(select.offered, macos, "{id} {platform:?}");
                    assert_eq!(select.enabled, macos, "{id} {platform:?} {shift}");
                }
            }
        }
    }

    #[test]
    fn wubi_placement_needs_the_wubi_scheme_its_input_mode_and_learning() {
        for (id, schemes) in contract_editions() {
            let edition = Edition::by_id(&id).expect("edition");
            let wubi = schemes.iter().any(|scheme| scheme == "wubi");
            for platform in PLATFORMS {
                for learning in [false, true] {
                    let mut preferences = Preferences::for_edition(edition);
                    preferences.learning = learning;
                    for (modes, mode_enabled) in [
                        (all_schemes(edition), wubi),
                        (vec![InputScheme::Wubi], wubi),
                        (
                            all_schemes(edition)
                                .into_iter()
                                .filter(|scheme| *scheme != InputScheme::Wubi)
                                .collect(),
                            false,
                        ),
                        (Vec::new(), false),
                    ] {
                        let control = view(&preferences, platform, edition, &modes)
                            .control(WUBI_PHRASE_PLACEMENT)
                            .unwrap();
                        let offered = wubi && mode_enabled && learning;
                        assert_eq!(control.offered, offered, "{id} {platform:?} {modes:?}");
                        assert_eq!(control.enabled, offered, "{id} {platform:?} {modes:?}");
                    }
                }
            }
        }
    }

    /// 中文标点表的方案名单在测试里单独写一份，与引擎 `uses_chinese_punctuation` 为真且不是日文的方案相同，不经 `ChineseScheme::of`。
    #[test]
    fn preserve_english_follows_the_chinese_punctuation_table_in_every_edition() {
        const CHINESE_TABLE: [&str; 6] = [
            "quanpin",
            "shuangpin",
            "wubi",
            "cantonese",
            "zhuyin",
            "stroke",
        ];
        for (id, schemes) in contract_editions() {
            let edition = Edition::by_id(&id).expect("edition");
            let chinese_table = schemes
                .iter()
                .any(|scheme| CHINESE_TABLE.contains(&scheme.as_str()));
            for platform in PLATFORMS {
                let control = view(
                    &Preferences::for_edition(edition),
                    platform,
                    edition,
                    &all_schemes(edition),
                )
                .control(PRESERVE_ENGLISH_PUNCTUATION)
                .unwrap();
                assert_eq!(control.offered, chinese_table, "{id} {platform:?}");
                assert_eq!(control.enabled, chinese_table, "{id} {platform:?}");
            }
        }
        // 日文版换日文标点表，越南文和藏文版不出中文标点，三者都没有这一行；full 和拼音、五笔版有。
        for (id, offered) in [
            ("japanese", false),
            ("vietnamese", false),
            ("tibetan", false),
            ("full", true),
            ("pinyin", true),
            ("wubi", true),
        ] {
            let edition = Edition::by_id(id).unwrap();
            let control = view(
                &Preferences::for_edition(edition),
                HostPlatform::Macos,
                edition,
                &[],
            )
            .control(PRESERVE_ENGLISH_PUNCTUATION)
            .unwrap();
            assert_eq!(control.offered, offered, "{id}");
        }
    }

    #[test]
    fn japanese_and_vietnamese_editions_hide_the_quanpin_and_wubi_rows() {
        for id in ["japanese", "vietnamese"] {
            let edition = Edition::by_id(id).unwrap();
            let controls = view(
                &Preferences::for_edition(edition),
                HostPlatform::Macos,
                edition,
                &[InputScheme::Wubi, InputScheme::Quanpin],
            );
            for key in [COMPONENT_FILTER_BACKTICK, WUBI_PHRASE_PLACEMENT] {
                assert!(!controls.control(key).unwrap().offered, "{id} {key}");
            }
        }
    }

    /// 键的顺序和原本出的字都直接对照 `policy.json` 的 `preserveEnglish` 段。
    #[test]
    fn preserve_english_keys_follow_the_contract_order() {
        let spec: serde_json::Value = serde_json::from_str(include_str!(
            "../../../../shared/contracts/punctuation/policy.json"
        ))
        .expect("policy.json");
        let contract: Vec<String> = spec["preserveEnglish"]
            .as_array()
            .expect("preserveEnglish")
            .iter()
            .map(|key| key.as_str().expect("key").to_owned())
            .collect();
        let keys = view(
            &Preferences::default(),
            HostPlatform::Macos,
            Edition::full(),
            &[],
        )
        .preserve_english_keys;
        assert_eq!(keys.len(), 21);
        assert_eq!(
            keys.iter().map(|key| key.key.clone()).collect::<Vec<_>>(),
            contract
        );
        for key in &keys {
            assert_eq!(key.ascii, key.key);
            assert!(!key.chinese.is_empty());
            assert!(!key.chinese.is_ascii(), "{}", key.key);
        }
        assert_eq!(keys[0].chinese, "，");
        assert_eq!(keys[17].chinese, "“ ”");
    }

    #[test]
    fn the_view_serializes_with_snake_case_fields() {
        let value = serde_json::to_value(view(
            &Preferences::default(),
            HostPlatform::Macos,
            Edition::full(),
            &[InputScheme::Wubi],
        ))
        .unwrap();
        assert_eq!(
            value["controls"][0],
            serde_json::json!({"key": COMPONENT_FILTER_BACKTICK, "offered": true, "enabled": true})
        );
        assert_eq!(
            value["preserve_english_keys"][1],
            serde_json::json!({"key": ".", "ascii": ".", "chinese": "。"})
        );
    }
}
