#include "../settings/DictionaryCollectionsLauncher.h"
#include "../settings/QuanpinAutocorrectLauncher.h"
#include "../settings/LocalTranslationLauncher.h"
#include "../settings/QuickPhraseClearLauncher.h"
#include "../settings/AddWordLauncher.h"
#include "ClientEngine.h"
#include "../../../common/HostApiString.h"
#include "../candidates/EmbeddedTranslation.h"
#include "LinuxEdition.h"
#include "KeyRouterAdapter.h"
#include "ToggleHotkeyChord.h"
#include "BackspaceHoldPolicy.h"
#include "../clipboard/ClipboardText.h"
#include "../clipboard/ClipboardAtomicWrite.h"
#include "../system/ChineseTextConversion.h"
#include "../system/CapsLockRelease.h"
#include "../../../../shared/input/CapsLockTap.h"
#include "HelpcodeDefaults.h"
#include "HelpcodePack.h"
#include "HelpcodeSchemaNames.h"
#include "NavigationBindings.h"
#include "NativeCompose.h"
#include "PhrasePreedit.h"
#include "CaretEditSuffix.h"
#include "HelpcodeTrigger.h"
#include "JapaneseConversion.h"
#include "KoreanHanja.h"
#include "InputSchemes.h"
#include "CandidateSkinCatalog.h"
#include "GlobalTheme.h"
#include "DictionaryQuiesceLease.h"
#include "InputModeIndicator.h"
#include "MenuLabels.h"
#include "VocabularyDue.h"
#include "ViewComposition.h"
#include "NextWordPrediction.h"
#include "ReplacedProgram.h"
#include "SmartPunctuationSpace.h"
#include "SmartPunctuationChoice.h"
#include "SmartPunctuationContext.h"
#include "SpellingSymbols.h"
#include "PreparePaths.h"
#include "LocalModeSwitches.h"
#include "WordCharacterBinding.h"
#include "SurroundingCharacters.h"
#include "../voice/VoiceAction.h"
#include "../voice/VoiceHoldChord.h"
#include "../voice/VoiceHotwords.h"
#include "../voice/VoiceProviderOptions.h"
#include "../voice/VoicePunctuation.h"
#include "../voice/VoiceWorker.h"
#include "../overlay/WaveOverlayModel.h"
#include "../overlay/WaveOverlayIbusSurface.h"
#include "../overlay/WaveOverlaySurfaceFactory.h"
#include "../overlay/ModeBadgePlacement.h"
#ifdef MSIME_IBUS_MODE_BADGE
#include "../overlay/ModeBadgeSurface.h"
#endif
#include "../overlay/FloatingPanelColors.h"
#include "../overlay/FloatingToolbarModel.h"
#include "../candidates/CandidateMenuController.h"
#include "../candidates/CandidateShortcutAction.h"
#include "../overlay/ShuangpinKeymapModel.h"
#ifdef MSIME_LINUX_FLOATING_PANELS
#include "../overlay/FloatingToolbar.h"
#include "../overlay/ShuangpinKeymapX11Surface.h"
#endif
#include "../candidates/CandidateColors.h"
#include "../candidates/CandidatePalette.h"
#include "../candidates/CandidateFontPolicy.h"
#include "../candidates/PanelRestoreRecord.h"
#include "../candidates/CandidateActionPolicy.h"
#include "../candidates/CandidateActionName.h"
#include "../candidates/PersonalWordbook.h"
#include "../candidates/ReadAloud.h"
#include "../candidates/CandidateLocalModeLabels.h"
#include "../candidates/CandidatePanelStatus.h"
#include "../candidates/GnomeLookupPage.h"
#include "../candidates/CandidateScriptAnnotation.h"
#include "../candidates/CandidateRowText.h"
#include "../candidates/CandidateCorrectionDisplay.h"
#include "../candidates/CandidatePronunciation.h"
#include "../candidates/CandidateSources.h"
#include "ShiftCandidateTap.h"
#include "CharacterSetTogglePolicy.h"
#include "../candidates/CandidateTranslationPolicy.h"
#include "../candidates/CandidateTranslationScope.h"
#include "../candidates/PairedPunctuation.h"
#include "../candidates/PairedCaretForward.h"
#include "../candidates/ShuangpinProfileNames.h"
#include "../candidates/WubiProfileNames.h"
#include "ClientInputModeMemory.h"
#include "AppInputModeRules.h"
#include "../system/DiagnosticLog.h"
#include "../system/KeySound.h"
#include "../system/LifecycleFeedback.h"
#include "../system/PanelInputChannel.h"
#include "../system/TypingStatistics.h"
#include "../system/TypingKeyPressRequest.h"
#include "msime_client.h"
#include <algorithm>
#include <atomic>
#include <array>
#include <cctype>
#include <cmath>
#include <filesystem>
#include <fstream>
#include <fcntl.h>
#include <glib-unix.h>
#include <initializer_list>
#include <memory>
#include <nlohmann/json.hpp>
#include <optional>
#include <set>
#include <tuple>
#include <cstdlib>
#include <stdexcept>
#include <string_view>
#include <sys/file.h>
#include <unistd.h>
#include <vector>

using Json = nlohmann::json;
namespace {
struct State;
}
struct MsimeIbusEngine {
  IBusEngine parent;
  State *state;
};
struct MsimeIbusEngineClass {
  IBusEngineClass parent;
};
namespace {
// 主题目录由共享层发布，这个宿主不存 id 或标题的副本；菜单是这份目录加上运行配置里列出的外部皮肤。
std::vector<msime::linux_host::ThemeChoice> theme_choices();
Json configured;
// Which language dictionaries the configured options name, worked out when they are loaded (msime_ibus_configure) so the key path never looks at the disk.
msime::linux_host::LanguageDictionaryAvailability configured_dictionaries;
uint64_t configuration_generation = 0;
std::atomic<uint64_t> next_client_token{1};
// Store acceptance is shared by all contexts and survives session recreation.
// Effective runtime revisions also include local overrides and are independent.
std::string accepted_preferences_directory;
Json accepted_preferences_snapshot;
bool menu_save_pending = false;
uint64_t menu_status_generation = 0;

// GNOME Shell starts ibus-daemon with its panel disabled and draws the candidate popup itself from the shell theme, so neither the panel font nor the colour attributes reach it. The desktop name says which session this is, and the shell's bus name confirms the shell is the one running; the answer holds for the life of the process.
bool candidate_panel_is_gnome_shell() {
  static const bool gnome_shell = [] {
    if (!msime::linux_host::candidate_desktop_is_gnome_shell(g_getenv("XDG_CURRENT_DESKTOP")))
      return false;
    GError *error = nullptr;
    auto *connection = g_bus_get_sync(G_BUS_TYPE_SESSION, nullptr, &error);
    if (!connection) {
      g_clear_error(&error);
      return true;
    }
    auto *reply = g_dbus_connection_call_sync(
        connection, "org.freedesktop.DBus", "/org/freedesktop/DBus", "org.freedesktop.DBus",
        "NameHasOwner", g_variant_new("(s)", "org.gnome.Shell"), G_VARIANT_TYPE("(b)"),
        G_DBUS_CALL_FLAGS_NONE, 1000, nullptr, &error);
    g_object_unref(connection);
    if (!reply) {
      g_clear_error(&error);
      return true;
    }
    gboolean owned = FALSE;
    g_variant_get(reply, "(b)", &owned);
    g_variant_unref(reply);
    return owned == TRUE;
  }();
  return gnome_shell;
}

// 告诉设置页桌面面板会忽略哪些候选外观设置（见 candidates/CandidatePanelStatus.h）：GNOME Shell 全部忽略，别的 IBus 面板忽略圆角、边框和皮肤装饰图。内容没变时不重写文件。
void publish_candidate_panel_status() {
  const auto file = msime::linux_host::candidate_panel_status_file(g_get_user_runtime_dir());
  if (!file) return;
  msime::linux_host::write_candidate_panel_status(
      *file, msime::linux_host::candidate_panel_status_document(
                 "ibus", msime::linux_host::ibus_candidate_panel_limit(candidate_panel_is_gnome_shell())));
}

// The panel keys are the desktop's, so before one changes, what it held is recorded for msime-linux-setup --unregister (see PanelRestoreRecord.h): the user's own value, or null for a key left at the schema default, which uninstall resets. A failed record does not hold the change back.
void record_ibus_panel_takeover(GSettings *settings, const char *key, const Json &written) {
  const auto file = msime::linux_host::panel_restore_file(std::getenv("XDG_STATE_HOME"), std::getenv("HOME"));
  if (!file) return;
  Json current(nullptr);
  if (auto *value = g_settings_get_user_value(settings, key)) {
    if (g_variant_is_of_type(value, G_VARIANT_TYPE_STRING))
      current = g_variant_get_string(value, nullptr);
    else if (g_variant_is_of_type(value, G_VARIANT_TYPE_BOOLEAN))
      current = static_cast<bool>(g_variant_get_boolean(value));
    g_variant_unref(value);
  }
  msime::linux_host::record_panel_takeover(*file, "ibus", key, current, written);
}

// The IBus panel draws the candidate list from one font description the whole desktop shares, the same pair of keys ibus-setup writes. A desktop without the schema has nothing to write and is left alone, and so is GNOME Shell: its popup follows the shell theme, and turning on use-custom-font there would only change ibus-setup's own panel for a panel that never shows.
msime::linux_host::CandidateFontSync candidate_font_sync;
void apply_candidate_panel_font(const Json &preferences) {
  publish_candidate_panel_status();
  if (candidate_panel_is_gnome_shell()) return;
  const auto description = candidate_font_sync.next(msime::linux_host::read_candidate_font(preferences));
  if (!description) return;
  auto *source = g_settings_schema_source_get_default();
  auto *schema = source ? g_settings_schema_source_lookup(source, "org.freedesktop.ibus.panel", TRUE)
                        : nullptr;
  if (!schema) return;
  const bool writable = g_settings_schema_has_key(schema, "custom-font") &&
                        g_settings_schema_has_key(schema, "use-custom-font");
  g_settings_schema_unref(schema);
  if (!writable) return;
  auto *settings = g_settings_new("org.freedesktop.ibus.panel");
  record_ibus_panel_takeover(settings, "custom-font", Json(*description));
  record_ibus_panel_takeover(settings, "use-custom-font", Json(true));
  const bool font_written = g_settings_set_string(settings, "custom-font", description->c_str());
  const bool enabled = g_settings_set_boolean(settings, "use-custom-font", TRUE);
  g_object_unref(settings);
  if (font_written && enabled) candidate_font_sync.mark_applied(*description);
}

bool system_dark = false;
msime::linux_host::CandidateTheme candidate_theme(const Json &preferences);
std::optional<bool> global_input_enabled;
// 应用例外的停留在进程范围：IBus 可能给每个上下文一个引擎实例，同一个程序的几个上下文属于同一次停留（AppInputModeRules.h）。
msime::linux_host::AppInputModeRuleStay app_rule_stay;
// The shared preference defaults, read once from the Host API rather than
// restated here. A nested preference object is optional as a whole but requires
// every one of its members, so patching a single key into an object the
// runtime-options document happens to omit produces a partial object the API
// rejects - and the host then cannot create a session at all.
const Json &shared_preference_defaults() {
  static const Json defaults = [] {
    auto owned = msime::host_api::own_string(msime_client_default_preferences());
    if (!owned)
      return Json::object();
    auto document = Json::parse(owned.get(), nullptr, false);
    if (document.is_discarded() || !document.is_object() ||
        !document.value("ok", false))
      return Json::object();
    auto value = document.at("value");
    return value.is_object() ? value : Json::object();
  }();
  return defaults;
}
// Patch `overrides` into the named nested preference object, completing any
// member the document omits from the shared defaults.
void patch_preference_object(Json &preferences, const char *name,
                             const Json &overrides) {
  auto &target = preferences[name];
  if (!target.is_object())
    target = Json::object();
  const auto &defaults = shared_preference_defaults().value(name, Json::object());
  if (defaults.is_object())
    for (const auto &[key, value] : defaults.items())
      if (!target.contains(key))
        target[key] = value;
  for (const auto &[key, value] : overrides.items())
    target[key] = value;
}
void register_properties(IBusEngine *engine);
void page(IBusEngine *engine, uint32_t command);
void pointer_turn(IBusEngine *engine);
// 整份回复，失败时也原样返回，供需要分辨失败原因的调用方使用（见 open 里的建会话）。
Json host_reply(char *raw) {
  auto owned = msime::host_api::own_string(raw);
  if (!raw)
    throw std::runtime_error("Missing host response");
  return Json::parse(raw);
}
Json response(char *raw) {
  auto document = host_reply(raw);
  if (!document.at("ok").get<bool>())
    throw std::runtime_error("Host operation failed");
  return document.at("value");
}
std::vector<msime::linux_host::ThemeChoice> theme_choices() {
  static const Json catalog = [] {
    try {
      return response(msime_client_theme_catalog());
    } catch (const std::exception &) {
      return Json::object();
    }
  }();
  return msime::linux_host::theme_choices(catalog, msime::linux_host::parse_configured_skins(configured));
}
// The candidate colours for one preferences document, resolved by the shared layer (msime_client_resolve_theme) in the given mode. The package is a catalogue entry the shared layer reads strictly, and one it refuses fails the whole call, so that costs only the package: the theme is resolved again without it. A call that still fails draws the native tokens.
msime::linux_host::CandidateTheme theme_in_mode(const Json &preferences, bool dark) {
  const auto catalog =
      configured.is_object() ? configured.value("candidate_skin_catalog", Json(nullptr)) : Json(nullptr);
  auto request = msime::linux_host::candidate_theme_request(preferences, dark, catalog);
  while (true) {
    try {
      const auto encoded = request.dump();
      return msime::linux_host::candidate_theme_colors(
          response(msime_client_resolve_theme(reinterpret_cast<const uint8_t *>(encoded.data()), encoded.size())),
          dark);
    } catch (const std::exception &) {
      if (!request.contains("package")) break;
      request.erase("package");
    }
  }
  return msime::linux_host::candidate_theme_colors(Json::object(), dark);
}
// The candidate window's theme, in the mode candidate_theme settles on.
msime::linux_host::CandidateTheme candidate_theme(const Json &preferences) {
  return theme_in_mode(preferences, msime::linux_host::candidate_dark_theme(preferences, system_dark));
}
IBusOrientation candidate_orientation(const Json &preferences);
std::string preedit_style(const Json &preferences);
bool launch_desktop_panel(const char *panel);
enum class MenuPreference { Toolbar, CloudCandidates, CandidateTranslations, TranslationLanguage, CandidateTheme, PreeditStyle, CandidateLayout, GlobalTheme, CandidatePageSize, FrequencyMode, FrequencyTriggerCount, FrequencyLinearStep, Learning, ShuangpinPreedit, CantoneseReading, WubiCodeHint, WubiAutoCommitUnique, SmartPunctuation, SmartPunctuationRepeat, PairedPunctuation, PunctuationLock, AutocorrectTransposition, AutocorrectNeighbor, EnglishCandidates, EmojiCandidates, KaomojiCandidates, SymbolCandidates, QuanpinHelpcode, ShuangpinHelpcode, QuanpinHelpcodeSchema, ShuangpinHelpcodeSchema, ShuangpinProfile, InputScheme, JapaneseToggle, NineKey, LocalMode, NumberRowSelection, WordCharacter, TraditionalOutput, CantoneseSimplifiedOutput, ChinesePunctuation, ClipboardHistoryEnabled, CharacterWidth, VoiceEnabled };
void save_menu_preference(IBusEngine *engine, MenuPreference preference, Json value);
struct FailedMenuSave {
  MenuPreference preference;
  Json value;
  std::string directory;
  uint64_t configuration;
};
std::optional<FailedMenuSave> failed_menu_save;

void voice_cancel(IBusEngine *engine);
void voice_stop(IBusEngine *engine);
std::string configured_clipboard_path(const Json &options) {
  const auto explicit_path = options.value("clipboard_history_path", std::string{});
  if (!explicit_path.empty())
    return explicit_path;
  const auto directory = options.value("preferences_directory", std::string{});
  if (directory.empty() || directory.front() != '/')
    return {};
  return (std::filesystem::path(directory) / "clipboard_history.json").string();
}
std::string provider_socket_fallback(const Json &options, const char *option,
                                      const char *environment, const char *filename) {
  auto value = options.value(option, std::string{});
  if (!value.empty())
    return value;
  if (const auto *socket = g_getenv(environment); socket && *socket)
    return socket;
  const auto *runtime = g_get_user_runtime_dir();
  if (!runtime || !*runtime)
    return {};
  const auto candidate = std::filesystem::path(runtime) / MSIME_EDITION_CLIENT_DIRECTORY / filename;
  std::error_code error;
  return std::filesystem::is_socket(candidate, error) ? candidate.string() : std::string{};
}
struct State;
bool script_conversion_applies(const Json &context);
std::string traditional_display(const State &s, const Json &context,
                                std::string text);
struct State {
  msime::linux_host::NativeCompose native_compose;
  MsimeVoiceWorker voice_worker;
  uint64_t session = 0;
  uint64_t client_token = 0;
  uint64_t focus_epoch = 0;
  msime::linux_host::KeyRouterAdapter key_router;
  Json view;
  Json rendered_view;
  // IBus reports only the row index for a candidate click. Keep the exact
  // candidate page that was most recently handed to the panel so an
  // asynchronous Engine refresh cannot make that index resolve against a
  // different page.
  Json rendered_candidates = Json::array();
  msime::linux_host::GnomeLookupPage rendered_lookup;
  // Ctrl+Enter can expose multiple senses as a short-lived Linux-native
  // candidate page. Keep the Engine view immutable while that page is shown.
  bool translation_candidates_active = false;
  Json translation_saved_view;
  std::vector<std::string> translation_options;
  size_t translation_page = 0;
  size_t translation_cursor = 0;
  int rendered_scheme = 255;
  uint64_t rendered_session = 0;
  bool focused = false;
  std::string focused_context;
  std::string focused_client;
  bool blocked = false;
  // 这一段词库忙碌已经记过日志（open）；会话建起来后清掉。
  bool dictionary_busy_noted = false;
  bool private_input = false;
  // 输入框最近一次报告的提示位（content_type）。private_input 把隐私和不做拼写检查并成一个判断，管学习和联网；生命周期核心要的字段属性按这里逐个标志换算，见 report_field_traits。
  guint content_hints = 0;
  // 生命周期核心现在知道的字段属性，变了才重新报告。
  msime::linux_host::FieldTraitsReport field_traits;
  // 背景音乐经 msime_client_set_active 最近一次告诉核心的激活状态，见 sync_music。
  msime::linux_host::MusicActivity music;
  // 生命周期核心最近一次报告的连击数（msime_client_key 的返回值或派发回复的 feedback），画在候选辅助行末尾；以及按住的那个键，自动重复照画但不计连击。
  uint32_t typing_combo = 0;
  msime::linux_host::KeyRepeat key_repeat;
  // Per-key press counts for the key heatmap, written in batches; see KeyPressCounter.
  msime::linux_host::KeyPressCounter key_presses;
  guint preferences_timer = 0;
  bool preferences_loading = false;
  // IBus hide notifications can trail the next confirmed candidate update;
  // retain the last lookup table for one short grace window while invalidating
  // its action snapshot immediately.
  guint candidate_hide_source = 0;
  // GNOME Shell rebuilds the whole nested property menu on every update.
  // Candidate identity changes on each letter, so publish the menu only after
  // the user pauses instead of making the desktop rebuild it per keystroke.
  guint candidate_properties_source = 0;
  uint64_t candidate_hide_serial = 0;
  uint64_t seen_menu_status_generation = 0;
  uint64_t seen_menu_configuration = 0;
  bool input_enabled = true;
  bool mode_scope_global = false;
  msime::linux_host::ClientInputModeMemory app_input_modes;
  bool chinese_punctuation = true;
  bool properties_registered = false;
  // 获得焦点时读到的「背单词（今日待复习 N）…」文字，没有待复习时为空。
  std::optional<std::string> vocabulary_due;
  // 「背单词」一行最近一次发布时是否可见：render 据此只在开始或结束组字的那一下更新它（sync_vocabulary_row）。
  bool vocabulary_row_shown = false;
  std::optional<bool> english_override;
  std::optional<bool> dedicated_english_override;
  std::optional<bool> cloud_candidates_override;
  std::optional<bool> candidate_translations_override;
  std::optional<bool> traditional_output_override;
  std::optional<bool> emoji_override;
  std::optional<bool> kaomoji_override;
  std::optional<bool> symbol_override;
  std::optional<bool> punctuation_override, helpcode_override;
  // What the session was last told. The runtime keeps the host's punctuation
  // toggle as an override that outranks the preferences it is handed, so a
  // preference change only reaches the session when the host re-states it.
  std::optional<bool> session_chinese_punctuation;
  // The width the session was last told. update_preferences never touches the runtime's width, so a preference or menu change reaches the session only when the host re-states it.
  std::optional<bool> session_fullwidth;
  // The Caps Lock state the session was last told; see sync_caps_lock(). A new session starts unlocked.
  bool session_caps_lock = false;
  std::optional<bool> autocorrect_transposition_override, autocorrect_neighbor_override;
  bool show_helpcode_in_candidate_window = true;
  std::optional<bool> word_character_override;
  std::optional<bool> smart_punctuation_override, smart_repeat_override, paired_punctuation_override;
  std::optional<std::string> punctuation_lock_override;
  std::optional<uint8_t> candidate_page_size_override;
  std::optional<std::string> frequency_mode_override, helpcode_schema_override;
  std::optional<uint8_t> frequency_trigger_count_override, frequency_linear_step_override;
  std::optional<bool> learning_override;
  std::optional<bool> shuangpin_preedit_override;
  std::optional<bool> cantonese_reading_override;
  std::optional<bool> wubi_code_hint_override;
  std::optional<bool> wubi_auto_commit_unique_override;
  std::optional<std::string> layout_override, preedit_override, theme_override;
  std::optional<std::string> scheme_override, shuangpin_profile_override;
  // A 主题 menu choice being saved, as theme_choice_change writes it.
  std::optional<Json> theme_choice_override;
  std::optional<std::string> translation_target_language_override;
  std::optional<bool> nine_key_override;
  Json local_mode_overrides = Json::object();
  bool fullwidth = false;
  bool english_mode = false;
  bool traditional_output = false;
  bool cantonese_simplified_output = false;
  // 偏好 `traditional_chinese_variant` 的编号（0 s2t、1 s2tw、2 s2twp）。
  uint32_t traditional_variant = 0;
  std::string candidate_preedit_style = "pinyin";
  bool show_candidate_page_number = true;
  msime::linux_host::CandidateCorrectionDisplay candidate_correction_display =
      msime::linux_host::CandidateCorrectionDisplay::Full;
  bool learning = true;
  uint8_t frequency_trigger_count = 1;
  uint8_t frequency_linear_step = 1;
  bool shuangpin_preedit_uses_raw = true;
  bool cantonese_reading = false;
  bool wubi_code_hint = true;
  bool wubi_auto_commit_unique = true;
  bool smart_punctuation = true;
  bool smart_punctuation_repeat = true;
  bool smart_punctuation_space_convert = false;
  // Which preceding characters keep a smart mark ASCII: the settings page's "direct digit" and "direct letter" switches, which the shared route (and so the Fcitx5 host) already honours.
  bool smart_punctuation_direct_digit = true;
  bool smart_punctuation_direct_letter = true;
  bool paired_punctuation = true;
  bool pure_shift_candidate = false;
  msime::linux_host::ShiftCandidateTap shift_candidate_tap;
  bool shift_tap_select_candidates = false;
  bool pure_ctrl_candidate = false;
  bool shift_down = false;
  // Wayland 下 Shift 还按着时不能转发方向键，排到松开 Shift 再发。
  msime::linux_host::PairedCaretQueue<guint> pending_caret;
  bool ctrl_down = false;
  bool right_ctrl_down = false;
  bool left_ctrl_down = false;
  bool mode_chord_held = false;
  // Ctrl+Shift+F owns its stroke the way mode_chord_held owns Space: repeats while it is held toggle nothing, even while the first toggle's save is still pending.
  bool character_set_chord_held = false;
  // Ctrl+Shift+J 同样一次按下只切换一次。
  bool japanese_chord_held = false;
  std::set<guint> host_shortcut_strokes;
  gint64 modifier_toggle_deadline = 0;
  void reset_mode_modifiers() {
    pure_shift_candidate = false;
    shift_candidate_tap = {};
    pure_ctrl_candidate = false;
    shift_down = false;
    ctrl_down = false;
    right_ctrl_down = false;
    left_ctrl_down = false;
    modifier_toggle_deadline = 0;
    caps_lock_tap.reset();
    caps_lock_down = false;
    mode_chord_held = false;
    character_set_chord_held = false;
    japanese_chord_held = false;
    host_shortcut_strokes.clear();
    // 换焦点或重置后，旧输入框排队的方向键不能发到新的输入框。
    pending_caret.clear();
  }
  bool mode_shift_enabled = true;
  bool mode_ctrl_enabled = false;
  bool mode_ctrl_space_enabled = true;
  bool mode_ctrl_alt_space_enabled = true;
  // 单按 Caps Lock 切换中英文（缺省关）、判定状态，以及 Caps Lock 是否按着（自动重复的按下不重新计时）。
  bool mode_caps_lock_enabled = false;
  msime::input::CapsLockTap caps_lock_tap;
  bool caps_lock_down = false;
  bool character_set_shortcut_enabled = true;
  // Ctrl+Shift+J 在中文方案和日语之间切换（keybindings.toggle_japanese_ctrl_shift_j），缺省关。
  bool japanese_toggle_enabled = false;
  bool number_row_selection = true;
  std::optional<bool> number_row_override;
  char last_smart_punctuation = 0;
  gint64 last_smart_punctuation_time = 0;
  // A deleted ASCII smart mark keeps this caret position on the Chinese path
  // when the same key is immediately retyped, matching the Windows behavior.
  char smart_punctuation_rejected = 0;
  // The Chinese mark Engine just committed with nothing composing. A bare
  // Space arriving next takes that mark back to ASCII; any other key disarms
  // it. `space_convert_preceding` is the character that stood
  // in front of the mark when it was committed - the document usually holds the
  // same mark in several places, and moving the caret inside one window is not
  // a focus change, so the rewrite re-reads both characters before touching
  // anything. An empty value means the mark was committed at the start of the
  // document and there is nothing to fingerprint.
  std::string space_convert_mark;
  // `、` 上屏时产生它的键：顿号有两个可配键，空格反查按它和 View 的顿号开关定 ASCII 孪生。
  char space_convert_key = 0;
  std::string space_convert_preceding;
  std::string punctuation_lock = "follow";
  std::string preedit_style = "raw";
  std::optional<guint> candidate_text_color, candidate_background_color;
  std::optional<guint> candidate_number_color, candidate_accent_color;
  std::optional<guint> candidate_selected_color;
  std::optional<guint> candidate_selected_text_color;
  std::optional<guint> candidate_selected_number_color;
  std::optional<guint> candidate_translation_color;
  IBusOrientation candidate_orientation = IBUS_ORIENTATION_VERTICAL;
  msime::linux_host::NavigationBindings navigation;
  msime::linux_host::WordCharacterBinding word_character;
  msime::linux_host::PairedPunctuationTracker paired_tracker;
  // Quote and book-title state for Chinese marks committed in English mode under the Chinese punctuation lock or after Ctrl+.; reset on every mode switch.
  msime::linux_host::EnglishPunctuationState english_punctuation;
  // Ctrl+. pressed in English mode under the "follow" lock: English mode types Chinese punctuation until the next Chinese/English switch, as Windows does with its punctuation compartment on and the IME closed. Kept apart from chinese_punctuation, which a focus or preference refresh re-derives from the saved preference.
  bool english_chinese_punctuation = false;
  // Japanese converts with Space and commits with Enter; see core/JapaneseConversion.h.
  msime::linux_host::JapaneseConversion japanese_conversion;
  msime::linux_host::BackspaceHoldPolicy backspace_hold;
  // 自己上屏、出了上屏后联想之后紧跟着的 reset 不收起联想（NextWordPrediction.h）。
  msime::linux_host::PredictionResetEcho prediction_echo;
  std::string ai_context;
  // surrounding text 不可用时，只用本会话由输入法自己上屏的末尾文本判断智能标点；任何交给应用的按键、光标移动或删除都会使它失效。
  std::string smart_punctuation_shadow;
  bool smart_punctuation_shadow_valid = false;
  // 最近一次转发给应用的 ASCII 字母或数字，只保留到紧接着的智能标点，用来覆盖客户端发布的过期光标位置。
  std::optional<unsigned char> smart_punctuation_passthrough;
  // 最近一次由输入法自己上屏文本的末字节。Firefox 可能在提交后继续发布旧 surrounding，临时值用来识别这类过期前文并保留数字/字母直出区分。
  std::optional<unsigned char> smart_punctuation_commit_last;
  // 提交前输入框发布的 surrounding 快照。只有后续仍收到同一份内容和光标位置时，才把它视为客户端尚未刷新的旧前文。
  bool smart_punctuation_commit_snapshot_valid = false;
  std::string smart_punctuation_commit_snapshot;
  guint smart_punctuation_commit_snapshot_cursor = 0;
  guint smart_punctuation_commit_snapshot_anchor = 0;
  std::string smart_punctuation_inline_preedit;
  std::optional<msime::linux_host::StalePreeditSurrounding> smart_punctuation_stale_preedit;
  void forget_smart_punctuation_passthrough() {
    smart_punctuation_passthrough.reset();
  }
  void forget_smart_punctuation_commit() {
    smart_punctuation_commit_last.reset();
    smart_punctuation_commit_snapshot_valid = false;
    smart_punctuation_commit_snapshot.clear();
    smart_punctuation_commit_snapshot_cursor = 0;
    smart_punctuation_commit_snapshot_anchor = 0;
    smart_punctuation_stale_preedit.reset();
  }
  void remember_smart_punctuation_commit(const std::string &text) {
    forget_smart_punctuation_passthrough();
    if (!focused || blocked || private_input) {
      smart_punctuation_shadow.clear();
      smart_punctuation_shadow_valid = false;
      forget_smart_punctuation_commit();
      return;
    }
    if (!text.empty()) {
      smart_punctuation_commit_snapshot_valid = surrounding_valid;
      if (surrounding_valid) {
        smart_punctuation_commit_snapshot = surrounding_text;
        smart_punctuation_commit_snapshot_cursor = surrounding_cursor;
        smart_punctuation_commit_snapshot_anchor = surrounding_anchor;
      } else {
        smart_punctuation_commit_snapshot.clear();
        smart_punctuation_commit_snapshot_cursor = 0;
        smart_punctuation_commit_snapshot_anchor = 0;
      }
      smart_punctuation_commit_last = static_cast<unsigned char>(text.back());
      smart_punctuation_stale_preedit =
          smart_punctuation && surrounding_valid && !surrounding_utf16
              ? msime::linux_host::stale_preedit_surrounding(
                    surrounding_text, surrounding_cursor, surrounding_anchor,
                    smart_punctuation_inline_preedit, text)
              : std::nullopt;
    } else {
      forget_smart_punctuation_commit();
    }
    smart_punctuation_shadow += text;
    if (smart_punctuation_shadow.size() > 1024) {
      size_t cut = smart_punctuation_shadow.size() - 1024;
      while (cut < smart_punctuation_shadow.size() &&
             (static_cast<unsigned char>(smart_punctuation_shadow[cut]) & 0xc0) == 0x80)
        ++cut;
      smart_punctuation_shadow.erase(0, cut);
    }
    smart_punctuation_shadow_valid = true;
  }
  // IBus clients such as terminal emulators may not publish surrounding text.
  // Keep the last bare ASCII letter or digit that this input context forwarded
  // so the next smart-punctuation key can still honor the direct-after-digit
  // and direct-after-letter settings. Any other forwarded key invalidates it
  // at the call site below.
  void remember_smart_punctuation_forwarded_key(guint key) {
    if (!focused || blocked || private_input || key > 0x7f ||
        !g_ascii_isalnum(static_cast<gchar>(key))) {
      forget_smart_punctuation_shadow();
      return;
    }
    forget_smart_punctuation_commit();
    smart_punctuation_passthrough = static_cast<unsigned char>(key);
  }
  void forget_smart_punctuation_shadow() {
    smart_punctuation_shadow.clear();
    smart_punctuation_shadow_valid = false;
    forget_smart_punctuation_commit();
    forget_smart_punctuation_passthrough();
  }
  void erase_smart_punctuation_shadow_last() {
    if (!smart_punctuation_shadow_valid || smart_punctuation_shadow.empty()) {
      forget_smart_punctuation_shadow();
      return;
    }
    size_t last = smart_punctuation_shadow.size() - 1;
    while (last > 0 &&
           (static_cast<unsigned char>(smart_punctuation_shadow[last]) & 0xc0) == 0x80)
      --last;
    smart_punctuation_shadow.erase(last);
  }
  void remember_commit(const std::string &text) {
    if (!focused || blocked || private_input) {
      ai_context.clear();
      return;
    }
    ai_context += text;
    if (ai_context.size() > 1024) {
      size_t cut = ai_context.size() - 1024;
      while (cut < ai_context.size() &&
             (static_cast<unsigned char>(ai_context[cut]) & 0xc0) == 0x80)
        ++cut;
      ai_context.erase(0, cut);
    }
  }
  std::string clipboard_history_path, online_provider_socket,
      translation_provider_socket;
  std::string voice_provider_socket, voice_language = "zh-cn";
  bool voice_enabled = true;
  bool voice_hotkey_ralt = true;
  bool voice_hotkey_ctrl_win = false;
  bool voice_hotkey_rctrl_ralt = false;
  // 空格锁定固定为开，不读存下的 `hotkey_hold_space_lock`：空格只在按住录音组合键期间才被拦下，平常打字不受影响，设置页也不再给这个开关（`voice_space_lock_switch`）。
  bool voice_hotkey_hold_space_lock = true;
  bool voice_hotkey_ctrl_f9 = true;
  msime::host_api::ToggleHotkeyChord voice_toggle_chord;
  // 选中文字造词（#11949）的快捷键，未设置时为空、从不匹配。
  msime::host_api::ToggleHotkeyChord add_word_chord;
  // `keybindings.open_cloud_clipboard`（#11677），缺省不绑定。
  msime::host_api::ToggleHotkeyChord cloud_clipboard_chord;
  // The lock state as the last key event reported it; IBus sends no event of its own when it changes.
  bool caps_lock = false;
  // 当前模式来自这次聚焦的应用例外，用户还没有手动切换：全局作用域不拿全局状态覆盖它。
  bool app_rule_active = false;
  // Key ownership lasts until release, independently of provider completion.
  std::set<guint> voice_consumed_keys;
  guint voice_hold_key = 0;
  // 这次按住右 Alt 自己开始的录音的代次，按住只是接管或停止已有录音时为 0。按住期间按了组合键，只取消代次对得上的这一段（#10580）。
  uint64_t voice_hold_generation = 0;
  bool voice_space_consumed = false;
  bool voice_space_locked = false;
  bool voice_active = false;
  bool voice_stopping = false;
  bool voice_requires_control = false;
  uint64_t voice_generation = 0;
  uint64_t voice_failure_id = 0;
  // 中英文切换提示：辅助区域短暂显示「中」或「英」。代次用于丢弃过期的隐藏回调，
  // 与语音失败提示同一套做法。
  uint64_t mode_hint_id = 0;
  // 切换徽章的颜色，与语音浮层一样取解析出的主题，明暗跟随颜色模式。
  msime::linux_host::FloatingSurfaceColors mode_badge_colors{};
  // 悬浮工具栏的颜色，与切换徽章取同一个主题（明暗跟随颜色模式）；双拼键位图在候选窗旁打开，与 macOS 一样按候选窗的明暗和配色画。
  msime::linux_host::FloatingToolbarColors floating_toolbar_colors{};
  msime::linux_host::ShuangpinKeymapColors keymap_colors{};
#ifdef MSIME_IBUS_MODE_BADGE
  // 获得焦点时的光标徽章正在等客户端报光标（见 show_input_mode_hint）；代次丢弃过期的等待超时。徽章表面本身整个进程共用一块（process_mode_badge）。
  bool mode_hint_after_focus = false;
  uint64_t mode_hint_focus_id = 0;
#endif
  // 辅助区域的一次性提示（右键菜单弹不出来时的快捷键提示、朗读失败等）。代次用于丢弃过期的恢复回调。
  uint64_t candidate_menu_hint_id = 0;
  std::string voice_preedit;
  std::string voice_transcript;
  std::string voice_phase = msime::linux_host::kVoiceStatusRecording;
  std::optional<unsigned> voice_level;
  msime::linux_host::WaveOverlayModel wave_overlay;
  std::unique_ptr<msime::linux_host::WaveOverlaySurface> wave_overlay_surface;
  bool wave_overlay_visible = false;
  // 16 ms 的波形动画和浮层显示连接的监听；两者只在画出来的浮层显示时运行（`sync_wave_overlay_sources`）。
  guint wave_overlay_timer = 0;
  guint wave_overlay_watch = 0;
  int wave_overlay_watch_fd = -1;
  // 识别进行中点了确认：这次录音余下的时间里浮条一直收着，结果照常上屏，与 macOS 的 `dismissProcessing` 一样。
  bool wave_overlay_dismissed = false;
  // 候选右键菜单（CandidateMenuController.h）：IBus 面板没有逐候选菜单接口，GNOME Shell 会话由随装扩展画，其余会话由宿主自绘；弹不出来时退回 show_candidate_menu_hint 的快捷键提示。
  msime::linux_host::CandidateMenuController candidate_menu;
  std::shared_ptr<std::atomic_bool> alive =
      std::make_shared<std::atomic_bool>(true);
  std::vector<std::string> clipboard_items_cache;
  uint64_t clipboard_generation = 0;
  bool clipboard_loading = false, clipboard_loaded = false;
  bool clipboard_enabled = true;
  uint64_t applied_preferences_revision = 0;
  uint64_t applied_display_generation = 0;
  Json applied_preferences_snapshot;
  GFileMonitor *clipboard_monitor = nullptr;
  GFile *clipboard_watch_file = nullptr;
  void stop_clipboard_monitor() {
    if (clipboard_monitor) {
      g_file_monitor_cancel(clipboard_monitor);
      g_clear_object(&clipboard_monitor);
    }
    g_clear_object(&clipboard_watch_file);
  }
  // 把大写锁定报告给会话（msime_client_set_caps_lock），「大写锁定时使用英文标点」才在这个宿主上生效。会话不从别处得知它、新会话从关开始，所以建会话时和每个键分发之前比较会话上次收到的值，变了才报告。
  void sync_caps_lock() {
    if (!session || session_caps_lock == caps_lock)
      return;
    response(msime_client_set_caps_lock(session, caps_lock));
    session_caps_lock = caps_lock;
  }
  void remember_app_input_mode() {
    if (!mode_scope_global)
      app_input_modes.remember(focused_client, input_enabled);
  }
  // A client identity that arrives after an anonymous focus describes the focus
  // already on screen, not a new one. Carry the mode the user is looking at
  // into that identity, unless we already remember one for it.
  void adopt_app_input_mode(std::string_view client) {
    if (mode_scope_global || client.empty() || app_input_modes.knows(client))
      return;
    app_input_modes.remember(client, input_enabled);
  }
  void restore_app_input_mode() {
    if (mode_scope_global)
      return;
    const auto fallback = configured.value("preferences", Json::object())
                              .value("default_ime_mode", "chinese") != "english";
    input_enabled = app_input_modes.restore(focused_client, fallback);
  }
  // 应用例外（`app_input_mode_rules`）排在作用域和记忆前面：焦点从别的程序进入有规则的程序时从规则的模式开始，两种作用域下都是，全局状态不动；用户在这次停留里手动切换后让位（`yield_app_input_mode_rule`），离开再回来重新生效。程序名只有 GTK 输入法模块经 IBus 1.5.27 起的客户端名给出（`ibus_app_rule_program`），Qt、XIM、GNOME Wayland 下经 GNOME Shell 转发的程序和更早的 IBus 是匿名的，规则对它们不生效。
  void apply_app_input_mode_rule() {
    const auto program = msime::linux_host::ibus_app_rule_program(focused_client);
    // 有客户端名却没有程序名（Qt 插件的 `QIBusInputContext`、`xim`、GNOME Wayland 下所有程序共用的 `gnome-shell`）是确实换了客户端，这次停留结束；空客户端名是 IBus 还没协商出身份的那次聚焦，`fake` 是没有输入框的窗口，都认不出离没离开当前程序，停留保持不变。
    if (program.empty() && !focused_client.empty() && focused_client != "fake")
      app_rule_stay.leave();
    else
      app_rule_stay.enter(program);
    const auto rule = msime::linux_host::app_input_mode_rule_start(
        configured.value("preferences", Json::object()), program, app_rule_stay);
    app_rule_active = rule.has_value();
    if (rule)
      input_enabled = *rule;
  }
  // 用户手动切换了中英文：规则在这次停留里让位，此后照常按作用域走。
  void yield_app_input_mode_rule() {
    app_rule_stay.yield(msime::linux_host::ibus_app_rule_program(focused_client));
    app_rule_active = false;
  }
  void configure_clipboard(std::string path, bool enabled) {
    if (!path.empty() && path.front() != '/')
      path.clear();
    if (path == clipboard_history_path && enabled == clipboard_enabled)
      return;
    stop_clipboard_monitor();
    ++clipboard_generation;
    clipboard_loaded = false;
    clipboard_items_cache.clear();
    clipboard_history_path = std::move(path);
    clipboard_enabled = enabled;
  }
  std::array<bool, 2> online_loading{};
  bool translation_loading = false;
  guint online_delay_source = 0;
  guint ai_delay_source = 0;
  guint translation_delay_source = 0;
  guint settled_rerank_source = 0;
  bool cloud_candidates = true;
  bool candidate_translations = true;
  bool candidate_english_gloss = false;
  // 「显示读音」（偏好 candidate_pronunciation，默认关闭）：释义后面标英文音标（CandidatePronunciation.h）。
  bool candidate_pronunciation = false;
  // 翻译工作线程查到的读音，按发给读音表的文本存；换焦点、换偏好时随 invalidate_providers 一起清掉。
  msime::linux_host::CandidatePronunciations pronunciations;
  // 候选词翻译开着且范围是「仅当前高亮」（CandidateTranslationScope.h）。
  bool translation_scope_highlighted = true;
  // 「仅当前高亮」时主查询的回答：高亮移开再移回来时直接交给 Rust，不再问 provider。
  msime::linux_host::TranslationAnswerCache translation_answers;
  bool translation_reset_pending = false;
  uint64_t sentence_translation_generation = 0;
  std::string translation_target_language = "en";
  msime::translation::EmbeddedState embedded_translation;
  uint64_t provider_epoch = 0;
  std::string translation_dispatched_query;
  // 不等停键就查的本机词典释义（local_gloss_dispatch）：和问翻译服务的那条各走各的，互不等待。
  bool gloss_loading = false;
  std::string gloss_dispatched_query;
  std::array<std::string, 2> online_dispatched_query;
  void invalidate_providers() {
    embedded_translation.cancel();
    if (online_delay_source) {
      const auto source = online_delay_source;
      online_delay_source = 0;
      g_source_remove(source);
    }
    if (ai_delay_source) {
      const auto source = ai_delay_source;
      ai_delay_source = 0;
      g_source_remove(source);
    }
    if (translation_delay_source) {
      const auto source = translation_delay_source;
      translation_delay_source = 0;
      g_source_remove(source);
    }
    if (settled_rerank_source) {
      const auto source = settled_rerank_source;
      settled_rerank_source = 0;
      g_source_remove(source);
    }
    ++provider_epoch;
    online_loading.fill(false);
    translation_loading = false;
    gloss_loading = false;
    gloss_dispatched_query.clear();
    sentence_translation_generation = 0;
    translation_dispatched_query.clear();
    translation_answers.clear();
    pronunciations.clear();
    for (auto &query : online_dispatched_query) query.clear();
  }
  std::string surrounding_text;
  bool surrounding_valid = false;
  bool surrounding_utf16 = false;
  // Preserve client units until use: focus identity may arrive after text.
  guint surrounding_cursor = 0;
  guint surrounding_anchor = 0;
  ~State() {
    alive->store(false);
    close();
  }
  // 收起语音浮层并停掉它的帧动画和显示连接监听，与 `hide_wave_overlay` 相同，只是不需要 `IBusEngine`。会话的每条出口都经过 `close()`：`guarded()` 兜底和词典维护释放会话之后不再走 `render()`，浮层如果留着，重置过的模型会让 16 ms 的帧定时器一直重画一排圆点。
  void release_wave_overlay() {
    if (wave_overlay_surface && wave_overlay_visible)
      wave_overlay_surface->hide();
    wave_overlay_visible = false;
    if (wave_overlay_timer)
      g_source_remove(wave_overlay_timer);
    wave_overlay_timer = 0;
    if (wave_overlay_watch)
      g_source_remove(wave_overlay_watch);
    wave_overlay_watch = 0;
    wave_overlay_watch_fd = -1;
  }
  void close() {
    session_chinese_punctuation.reset();
    session_fullwidth.reset();
    session_caps_lock = false;
    candidate_menu.release();
    if (candidate_hide_source) {
      const auto source = candidate_hide_source;
      candidate_hide_source = 0;
      g_source_remove(source);
    }
    if (candidate_properties_source) {
      const auto source = candidate_properties_source;
      candidate_properties_source = 0;
      g_source_remove(source);
    }
    ++candidate_hide_serial;
    translation_reset_pending = false;
    applied_preferences_revision = 0;
    applied_preferences_snapshot = nullptr;
    stop_clipboard_monitor();
    ai_context.clear();
    forget_smart_punctuation_shadow();
    if (voice_active && !voice_provider_socket.empty())
      msime::host_api::discard_string(msime_client_voice_provider_cancel(
          reinterpret_cast<const uint8_t *>(voice_provider_socket.data()),
          voice_provider_socket.size(), voice_generation));
    if (voice_active && session)
      msime::host_api::discard_string(msime_client_voice_cancel(session));
    music.release(session, msime_client_set_active);
    field_traits.reset();
    // The combo lives in the session; the next one starts from none.
    typing_combo = 0;
    key_repeat.reset();
    voice_active = false;
    voice_generation = 0;
    voice_preedit.clear();
    voice_transcript.clear();
    release_wave_overlay();
    wave_overlay.reset();
    voice_consumed_keys.clear();
    voice_hold_key = 0;
    voice_hold_generation = 0;
    voice_space_consumed = false;
    voice_space_locked = false;
    reset_mode_modifiers();
    voice_worker.cancel_async();
    invalidate_providers();
    ++clipboard_generation;
    clipboard_loading = false;
    clipboard_loaded = false;
    clipboard_items_cache.clear();
    if (session)
      msime::host_api::discard_string(msime_client_destroy(session));
    session = 0;
    if (focused && client_token != 0)
      key_router.set_lease(
          {client_token, focus_epoch,
           msime::linux_host::KeyRouterAdapter::lease_token(client_token,
                                                             session)});
    view = nullptr;
    rendered_view = nullptr;
    rendered_candidates = Json::array();
    rendered_scheme = 255;
    rendered_session = 0;
    surrounding_text.clear();
    surrounding_valid = false;
    surrounding_cursor = 0;
    surrounding_anchor = 0;
    last_smart_punctuation = 0;
    last_smart_punctuation_time = 0;
    smart_punctuation_rejected = 0;
    space_convert_mark.clear();
    space_convert_key = 0;
    space_convert_preceding.clear();
    paired_tracker.clear();
    japanese_conversion.reset();
    backspace_hold.reset();
  }
  // 把输入框的属性报告给生命周期核心，变了才调用：IBUS_INPUT_HINT_PRIVATE 按最严处理成 SECURE 加 PRIVATE，IBUS_INPUT_HINT_NO_SPELLCHECK 只报 NO_SPELLCHECK（LifecycleFeedback.h）。密码、PIN、数字一类用途根本不建会话。
  void report_field_traits() {
    field_traits.sync(session, current_field_traits(), msime_client_set_field_traits);
  }
  uint32_t current_field_traits() const {
    return msime::linux_host::lifecycle_field_traits(
        (content_hints & IBUS_INPUT_HINT_PRIVATE) != 0,
        (content_hints & IBUS_INPUT_HINT_NO_SPELLCHECK) != 0);
  }
  // 本宿主对 msime_client_focus 的唯一调用。获得焦点（true）之前不论属性变没变都先报告一次（FieldTraitsReport::confirm）：同一个会话重新获得焦点、切换方案或中英文时 report_field_traits 的去重会省掉这次报告，而脚本运行时要在每次获得焦点之后先看到属性确认才往脚本投递事件。
  char *focus_session(bool focused) {
    if (focused)
      field_traits.confirm(session, current_field_traits(), msime_client_set_field_traits);
    return msime_client_focus(session, focused);
  }
  void open() {
    auto options = configured;
    auto &base_preferences = options["preferences"];
    mode_scope_global =
        base_preferences.value("ime_mode_scope", "app") == "global";
    if (mode_scope_global) {
      if (!global_input_enabled)
        global_input_enabled =
            base_preferences.value("default_ime_mode", "chinese") != "english";
      if (!session && !app_rule_active)
        input_enabled = *global_input_enabled;
    }
    if (session || blocked || !focused || !input_enabled)
      return;
    // Dictionary maintenance is running from the settings window; keys go to the application until it is done.
    if (msime::linux_host::dictionary_quiesced(options.value("user_data", std::string{})))
      return;
    number_row_selection = number_row_override.value_or(
        options.value("preferences", Json::object()).value("number_row_selection", true));
    auto &preferences = options["preferences"];
    if (punctuation_override) preferences["chinese_punctuation"] = *punctuation_override;
    if (paired_punctuation_override) preferences["paired_punctuation"] = *paired_punctuation_override;
    if (punctuation_lock_override) preferences["punctuation_lock"] = *punctuation_lock_override;
    if (scheme_override) preferences["scheme"] = *scheme_override;
    if (shuangpin_profile_override) preferences["shuangpin_profile"] = *shuangpin_profile_override;
    if (candidate_page_size_override) preferences["candidate_page_size"] = *candidate_page_size_override;
    fullwidth = preferences.value("character_width", "halfwidth") == "fullwidth";
    if (layout_override) preferences["candidate_layout"] = *layout_override;
    if (preedit_override) preferences["tsf_preedit_style"] = *preedit_override;
    if (theme_override) preferences["candidate_theme"] = *theme_override;
    if (theme_choice_override) msime::linux_host::apply_theme_choice(preferences, *theme_choice_override);
    // Default snapshots omit the empty quanpin override object.
    if (!preferences.contains("quanpin"))
      preferences["quanpin"] = Json::object();
    auto &quanpin = preferences["quanpin"];
    if (autocorrect_transposition_override)
      quanpin["autocorrect_transposition"] = *autocorrect_transposition_override;
    if (autocorrect_neighbor_override)
      quanpin["autocorrect_neighbor"] = *autocorrect_neighbor_override;
    if (frequency_mode_override) preferences["frequency"]["mode"] = *frequency_mode_override;
    if (frequency_trigger_count_override)
      preferences["frequency"]["trigger_count"] = *frequency_trigger_count_override;
    if (frequency_linear_step_override)
      preferences["frequency"]["linear_step"] = *frequency_linear_step_override;
    if (learning_override) preferences["learning"] = *learning_override;
    if (shuangpin_preedit_override)
      preferences["shuangpin_preedit_uses_raw"] = *shuangpin_preedit_override;
    if (cantonese_reading_override)
      preferences["cantonese_reading"] = *cantonese_reading_override;
    if (wubi_code_hint_override)
      preferences["wubi_code_hint"] = *wubi_code_hint_override;
    if (wubi_auto_commit_unique_override)
      preferences["wubi_auto_commit_unique"] = *wubi_auto_commit_unique_override;
    const auto active_scheme = preferences.value("scheme", "quanpin");
    if (active_scheme == "quanpin" || active_scheme == "shuangpin") {
      if (helpcode_override) preferences[active_scheme + "_helpcode"]["enabled"] = *helpcode_override;
      if (helpcode_schema_override)
        msime::linux_host::apply_helpcode_schema_choice(preferences, active_scheme, *helpcode_schema_override);
      show_helpcode_in_candidate_window = preferences.value(
          active_scheme + "_helpcode", Json::object())
          .value("show_in_candidate_window",
                 msime::linux_host::default_show_helpcode(active_scheme));
    } else {
      show_helpcode_in_candidate_window = true;
    }
    configure_clipboard(configured_clipboard_path(options),
                        preferences.value("clipboard_history", false));
    online_provider_socket = provider_socket_fallback(
        options, "online_provider_socket", "MSIME_ONLINE_PROVIDER_SOCKET", "online.sock");
    translation_provider_socket = provider_socket_fallback(
        options, "translation_provider_socket", "MSIME_TRANSLATION_PROVIDER_SOCKET",
        "translation.sock");
    if (translation_provider_socket.empty())
      translation_provider_socket = online_provider_socket;
    voice_provider_socket = provider_socket_fallback(
        options, "voice_provider_socket", "MSIME_VOICE_PROVIDER_SOCKET", "voice.sock");
    const auto voice_preferences = preferences.value("voice_input", Json::object());
    voice_enabled = voice_preferences.value("enabled", true);
    voice_language = voice_preferences.value("language", std::string("zh-cn"));
    voice_hotkey_ralt = voice_preferences.value("hotkey_ralt", true);
    voice_hotkey_ctrl_win = voice_preferences.value("hotkey_ctrl_win", false);
    voice_hotkey_rctrl_ralt = voice_preferences.value("hotkey_rctrl_ralt", false);
    voice_hotkey_ctrl_f9 = voice_preferences.value("hotkey_ctrl_f9", true);
    voice_toggle_chord = msime::host_api::decode_toggle_hotkey(preferences, "voice_input");
    add_word_chord = msime::host_api::decode_toggle_hotkey(preferences, "add_selected_word");
    cloud_clipboard_chord = msime::host_api::decode_toggle_hotkey(preferences, "cloud_clipboard");
    const auto keybindings = preferences.value("keybindings", Json::object());
    mode_ctrl_space_enabled = keybindings.value("switch_language_ctrl_space", true);
    mode_shift_enabled = keybindings.value("switch_language_shift", true);
    shift_tap_select_candidates = keybindings.value("shift_tap_select_candidates", false);
    mode_ctrl_enabled = keybindings.value("switch_language_ctrl", false);
    mode_ctrl_alt_space_enabled =
        keybindings.value("switch_language_ctrl_alt_space", true);
    mode_caps_lock_enabled = keybindings.value("switch_language_caps_lock", false);
    character_set_shortcut_enabled =
        keybindings.value("toggle_character_set_ctrl_shift_f", true);
    japanese_toggle_enabled = keybindings.value("toggle_japanese_ctrl_shift_j", false);
    traditional_output = traditional_output_override.value_or(
        preferences.value("traditional_chinese_output", false));
    cantonese_simplified_output = preferences.value("cantonese_simplified_output", false);
    traditional_variant = msime_linux_traditional_variant(
        preferences.value("traditional_chinese_variant", std::string("s2t")));
    cloud_candidates = cloud_candidates_override.value_or(
        preferences.value("cloud_candidates", true));
    candidate_translations = candidate_translations_override.value_or(
        preferences.value("candidate_translations", true));
    candidate_english_gloss = preferences.value("candidate_english_gloss", false);
    candidate_pronunciation = preferences.value("candidate_pronunciation", false);
    translation_target_language = translation_target_language_override.value_or(
        preferences.value("translation_target_language", "en"));
    if (english_override || emoji_override || kaomoji_override || symbol_override) {
      Json mixed = Json::object();
      if (english_override) mixed["english"] = *english_override;
      if (emoji_override) mixed["emoji"] = *emoji_override;
      if (kaomoji_override) mixed["kaomoji"] = *kaomoji_override;
      if (symbol_override) mixed["symbols"] = *symbol_override;
      patch_preference_object(options["preferences"], "mixed_input", mixed);
    }
    if (!local_mode_overrides.empty())
      patch_preference_object(options["preferences"], "local_modes",
                              local_mode_overrides);
    if (private_input)
      options["preferences"]["learning"] = false;
    options.erase("candidate_skin_catalog");
    // The built-in sound packs of this installation, unless the runtime options name others; resolved once, from the executable, as the resource bundle is.
    if (!options.contains("sound_packs")) {
      static const std::string sound_packs = [] {
        std::error_code error;
        const auto executable = std::filesystem::read_symlink("/proc/self/exe", error);
        return error ? std::string{} : msime_linux::installed_sound_pack_directory(executable);
      }();
      if (!sound_packs.empty())
        options["sound_packs"] = sound_packs;
    }
    // This host draws view.phrase_prefix ahead of the reading, so a phrase assembled out of
    // several selections stays in the composition instead of reaching the document one piece at a
    // time. Requesting it and drawing it are one decision; see PhrasePreedit.h.
    options["phrase_preedit"] = true;
    options["korean_romaja"] = true;
    // 和 macOS 一样让快捷短语编码参与普通候选：中文模式下直接打编码，展开就混在普通候选里（没学过时排在首页最后），仍可按 Shift+K 进入 K 模式。这是宿主能力，不写进偏好；设置页据 `HostCapabilities.quick_phrase_candidates` 说明这一点。
    options["quick_phrase_candidates"] = true;
    auto encoded = options.dump();
    auto bindings =
        msime::linux_host::NavigationBindings::read(options.at("preferences"));
    auto edge_binding = msime::linux_host::WordCharacterBinding::read(
        options.at("preferences"));
    auto created = host_reply(msime_client_create(
        reinterpret_cast<const uint8_t *>(encoded.data()), encoded.size()));
    // 设置页持着独占词库锁（导入、清除学习数据），而租约还没挂上或已经过期：与上面看到租约时一样不开会话、按键交给应用，等维护做完再建，不当成宿主操作失败。日志每段忙碌只记一条（#9918）。
    if (msime::linux_host::defer_session_for_dictionary_maintenance(
            created, dictionary_busy_noted, [] {
              msime_linux_diagnostic_write("dictionary_busy operation=session_create");
            }))
      return;
    if (!created.at("ok").get<bool>())
      throw std::runtime_error("Host operation failed");
    view = created.at("value");
    session = view.at("session").get<uint64_t>();
    // 按键音、上屏音、打字特效和背景音乐都交给生命周期核心（msime_client.h 的 MSIME_LIFECYCLE_FEEDBACK）；字段属性在第一个键之前就报告。
    msime_client_set_lifecycle(session, MSIME_LIFECYCLE_FEEDBACK);
    report_field_traits();
    translation_reset_pending = false;
    key_router.set_lease(
        {client_token, focus_epoch,
         msime::linux_host::KeyRouterAdapter::lease_token(client_token,
                                                           session)});
    view = response(msime_client_set_character_width(session, fullwidth));
    session_fullwidth = fullwidth;
    // CN/EN passthrough defaults are independent of the English candidate mode.
    english_mode = dedicated_english_override.value_or(false);
    view = response(msime_client_set_english_mode(session, english_mode));
    sync_caps_lock();
    if (active_scheme == "quanpin" && nine_key_override)
      view = response(msime_client_set_nine_key_mode(session, *nine_key_override));
    chinese_punctuation = punctuation_override.value_or(
        options.at("preferences").value("chinese_punctuation", true));
    session_chinese_punctuation = chinese_punctuation;
    smart_punctuation = smart_punctuation_override.value_or(preferences.value("smart_punctuation", true));
    smart_punctuation_repeat = smart_repeat_override.value_or(preferences.value("smart_punctuation_repeat", true));
    smart_punctuation_space_convert =
        preferences.value("smart_punctuation_space_convert", false);
    smart_punctuation_direct_digit = preferences.value("smart_punctuation_direct_digit", true);
    smart_punctuation_direct_letter = preferences.value("smart_punctuation_direct_letter", true);
    paired_punctuation = options.at("preferences").value("paired_punctuation", true);
    punctuation_lock = preferences.value("punctuation_lock", "follow");
    if (punctuation_lock == "chinese")
      chinese_punctuation = true;
    else if (punctuation_lock == "english")
      chinese_punctuation = false;
    const auto colors = candidate_theme(options.at("preferences")).colors;
    candidate_text_color = colors.text;
    candidate_number_color = colors.number;
    candidate_translation_color = colors.translation;
    candidate_accent_color = colors.accent;
    candidate_background_color = colors.background;
    candidate_selected_color = colors.selected;
    candidate_selected_text_color = colors.selected_text;
    candidate_selected_number_color = colors.selected_number;
    candidate_orientation = ::candidate_orientation(options.at("preferences"));
    preedit_style = ::preedit_style(options.at("preferences"));
    candidate_preedit_style =
        preferences.value("candidate_preedit_style", "pinyin");
    show_candidate_page_number = preferences.value("show_candidate_page_number", true);
    candidate_correction_display = msime::linux_host::candidate_correction_display(preferences);
    if (candidate_preedit_style != "empty")
      candidate_preedit_style = "pinyin";
    learning = options.at("preferences").value("learning", true);
    const auto frequency_preferences = options.at("preferences").value("frequency", Json::object());
    frequency_trigger_count = static_cast<uint8_t>(std::clamp(
        frequency_preferences.value("trigger_count", 1), 1, 10));
    frequency_linear_step = static_cast<uint8_t>(std::clamp(
        frequency_preferences.value("linear_step", 1), 1, 10));
    shuangpin_preedit_uses_raw = options.at("preferences").value(
        "shuangpin_preedit_uses_raw", true);
    cantonese_reading = options.at("preferences").value("cantonese_reading", false);
    wubi_code_hint = options.at("preferences").value("wubi_code_hint", true);
    wubi_auto_commit_unique = options.at("preferences").value("wubi_auto_commit_unique", true);
    view = response(
        msime_client_set_chinese_punctuation(session, chinese_punctuation));
    navigation = bindings;
    word_character = edge_binding;
    if (word_character_override)
      word_character.enabled = *word_character_override;
    Json initial_snapshot{{"preferences", configured.at("preferences")}};
    apply_session_overrides(initial_snapshot);
    applied_preferences_snapshot =
        std::move(initial_snapshot.at("preferences"));
  }
  void refresh_host_preferences(const Json &preferences) {
    apply_candidate_panel_font(preferences);
    const auto diagnostic = preferences.value("diagnostic_log", Json::object());
    msime_linux_diagnostic_configure(
        configured.value("preferences_directory", std::string{}),
        diagnostic.is_object() && diagnostic.value("server", false));
    const bool previous_paired_punctuation = paired_punctuation;
    const bool previous_chinese_punctuation = chinese_punctuation;
    const bool previous_fullwidth = fullwidth;
    configure_clipboard(configured_clipboard_path(configured),
                        preferences.value("clipboard_history", false));
    mode_scope_global = preferences.value("ime_mode_scope", "app") == "global";
    if (mode_scope_global) {
      if (!global_input_enabled)
        global_input_enabled =
            preferences.value("default_ime_mode", "chinese") != "english";
      if (!session && !app_rule_active)
        input_enabled = *global_input_enabled;
    }
    navigation = msime::linux_host::NavigationBindings::read(preferences);
    word_character = msime::linux_host::WordCharacterBinding::read(preferences);
    if (word_character_override)
      word_character.enabled = *word_character_override;
    number_row_selection = number_row_override.value_or(
        preferences.value("number_row_selection", true));
    smart_punctuation = smart_punctuation_override.value_or(
        preferences.value("smart_punctuation", true));
    smart_punctuation_repeat = smart_repeat_override.value_or(
        preferences.value("smart_punctuation_repeat", true));
    smart_punctuation_space_convert =
        preferences.value("smart_punctuation_space_convert", false);
    smart_punctuation_direct_digit = preferences.value("smart_punctuation_direct_digit", true);
    smart_punctuation_direct_letter = preferences.value("smart_punctuation_direct_letter", true);
    paired_punctuation = paired_punctuation_override.value_or(
        preferences.value("paired_punctuation", true));
    punctuation_lock = punctuation_lock_override.value_or(
        preferences.value("punctuation_lock", "follow"));
    chinese_punctuation = punctuation_override.value_or(
        preferences.value("chinese_punctuation", true));
    fullwidth = preferences.value("character_width", "halfwidth") == "fullwidth";
    if (punctuation_lock == "chinese")
      chinese_punctuation = true;
    else if (punctuation_lock == "english")
      chinese_punctuation = false;
    if (paired_punctuation != previous_paired_punctuation ||
        chinese_punctuation != previous_chinese_punctuation ||
        fullwidth != previous_fullwidth)
      paired_tracker.clear();
    if (!smart_punctuation || !smart_punctuation_repeat) {
      last_smart_punctuation = 0;
      last_smart_punctuation_time = 0;
      smart_punctuation_rejected = 0;
    }
    if (!smart_punctuation || !smart_punctuation_space_convert ||
        !chinese_punctuation) {
      space_convert_mark.clear();
      space_convert_preceding.clear();
    }
    traditional_output = traditional_output_override.value_or(
        preferences.value("traditional_chinese_output", false));
    cantonese_simplified_output = preferences.value("cantonese_simplified_output", false);
    traditional_variant = msime_linux_traditional_variant(
        preferences.value("traditional_chinese_variant", std::string("s2t")));
    const bool next_cloud_candidates = cloud_candidates_override.value_or(
        preferences.value("cloud_candidates", true));
    if (next_cloud_candidates != cloud_candidates)
      invalidate_providers();
    cloud_candidates = next_cloud_candidates;
    const bool next_candidate_translations = candidate_translations_override.value_or(
        preferences.value("candidate_translations", true));
    const bool next_candidate_english_gloss =
        preferences.value("candidate_english_gloss", false);
    const bool next_translation_scope_highlighted =
        msime::linux_host::translation_scope_highlighted(next_candidate_translations, preferences);
    if (next_candidate_translations != candidate_translations ||
        next_candidate_english_gloss != candidate_english_gloss ||
        next_translation_scope_highlighted != translation_scope_highlighted) {
      translation_reset_pending = true;
      invalidate_providers();
    }
    candidate_translations = next_candidate_translations;
    candidate_english_gloss = next_candidate_english_gloss;
    candidate_pronunciation = preferences.value("candidate_pronunciation", false);
    translation_scope_highlighted = next_translation_scope_highlighted;
    const auto next_translation_target_language = translation_target_language_override.value_or(
        preferences.value("translation_target_language", "en"));
    if (next_translation_target_language != translation_target_language) {
      translation_reset_pending = true;
      invalidate_providers();
    }
    translation_target_language = next_translation_target_language;
    auto display_preferences = preferences;
    if (layout_override)
      display_preferences["candidate_layout"] = *layout_override;
    if (theme_override)
      display_preferences["candidate_theme"] = *theme_override;
    if (theme_choice_override)
      msime::linux_host::apply_theme_choice(display_preferences, *theme_choice_override);
    const auto resolved_candidate_theme = candidate_theme(display_preferences);
    const auto &colors = resolved_candidate_theme.colors;
    candidate_text_color = colors.text;
    candidate_number_color = colors.number;
    candidate_translation_color = colors.translation;
    candidate_accent_color = colors.accent;
    candidate_background_color = colors.background;
    candidate_selected_color = colors.selected;
    candidate_selected_text_color = colors.selected_text;
    candidate_selected_number_color = colors.selected_number;
    candidate_orientation = ::candidate_orientation(display_preferences);
    preedit_style = preedit_override.value_or(::preedit_style(display_preferences));
    candidate_preedit_style = preferences.value("candidate_preedit_style", "pinyin");
    show_candidate_page_number = preferences.value("show_candidate_page_number", true);
    candidate_correction_display = msime::linux_host::candidate_correction_display(preferences);
    if (candidate_preedit_style != "empty")
      candidate_preedit_style = "pinyin";
    const auto active_scheme = scheme_override.value_or(
        preferences.value("scheme", "quanpin"));
    if (active_scheme == "quanpin" || active_scheme == "shuangpin")
      show_helpcode_in_candidate_window = preferences.value(
          active_scheme + "_helpcode", Json::object())
          .value("show_in_candidate_window",
                 msime::linux_host::default_show_helpcode(active_scheme));
    else
      show_helpcode_in_candidate_window = true;
    learning = learning_override.value_or(preferences.value("learning", true));
    const auto frequency_preferences = preferences.value("frequency", Json::object());
    frequency_trigger_count = frequency_trigger_count_override.value_or(static_cast<uint8_t>(std::clamp(
        frequency_preferences.value("trigger_count", 1), 1, 10)));
    frequency_linear_step = frequency_linear_step_override.value_or(static_cast<uint8_t>(std::clamp(
        frequency_preferences.value("linear_step", 1), 1, 10)));
    shuangpin_preedit_uses_raw = shuangpin_preedit_override.value_or(
        preferences.value("shuangpin_preedit_uses_raw", true));
    cantonese_reading = cantonese_reading_override.value_or(
        preferences.value("cantonese_reading", false));
    wubi_code_hint = wubi_code_hint_override.value_or(
        preferences.value("wubi_code_hint", true));
    wubi_auto_commit_unique = wubi_auto_commit_unique_override.value_or(
        preferences.value("wubi_auto_commit_unique", true));
    const auto voice = preferences.value("voice_input", Json::object());
    // 语音浮层的明暗跟随颜色模式（各界面一律跟随，存下的 voice_theme 不再读），颜色取候选窗解析出的主题（与悬浮工具栏取法相同），所以浮层与面板同一套主题；固定明暗的主题照样盖过它。
    const auto voice_theme = theme_in_mode(
        display_preferences, !msime_voice_overlay_light_theme("follow", preferences.value("theme", "dark"), system_dark));
    wave_overlay.light_theme = !voice_theme.dark;
    wave_overlay.palette = msime::linux_host::floating_surface_colors(voice_theme);
    // 切换徽章与 Fcitx5 的一样跟随颜色模式（surface_dark_theme），不看候选窗的明暗设置。
    const auto surface_theme =
        theme_in_mode(display_preferences, msime::linux_host::surface_dark_theme(preferences, system_dark));
    mode_badge_colors = msime::linux_host::floating_surface_colors(surface_theme);
    floating_toolbar_colors = msime::linux_host::floating_toolbar_colors(surface_theme);
    keymap_colors = msime::linux_host::shuangpin_keymap_colors(resolved_candidate_theme);
    voice_enabled = voice.value("enabled", true);
    voice_language = voice.value("language", std::string("zh-cn"));
    voice_hotkey_ralt = voice.value("hotkey_ralt", true);
    voice_hotkey_ctrl_win = voice.value("hotkey_ctrl_win", false);
    voice_hotkey_rctrl_ralt = voice.value("hotkey_rctrl_ralt", false);
    voice_hotkey_ctrl_f9 = voice.value("hotkey_ctrl_f9", true);
    voice_toggle_chord = msime::host_api::decode_toggle_hotkey(preferences, "voice_input");
    add_word_chord = msime::host_api::decode_toggle_hotkey(preferences, "add_selected_word");
    cloud_clipboard_chord = msime::host_api::decode_toggle_hotkey(preferences, "cloud_clipboard");
    const auto keybindings = preferences.value("keybindings", Json::object());
    mode_ctrl_space_enabled = keybindings.value("switch_language_ctrl_space", true);
    mode_shift_enabled = keybindings.value("switch_language_shift", true);
    shift_tap_select_candidates = keybindings.value("shift_tap_select_candidates", false);
    mode_ctrl_enabled = keybindings.value("switch_language_ctrl", false);
    mode_ctrl_alt_space_enabled =
        keybindings.value("switch_language_ctrl_alt_space", true);
    mode_caps_lock_enabled = keybindings.value("switch_language_caps_lock", false);
    character_set_shortcut_enabled =
        keybindings.value("toggle_character_set_ctrl_shift_f", true);
    japanese_toggle_enabled = keybindings.value("toggle_japanese_ctrl_shift_j", false);
  }
  bool refresh_provider_sockets(IBusEngine *engine) {
    const auto online = provider_socket_fallback(
        configured, "online_provider_socket", "MSIME_ONLINE_PROVIDER_SOCKET", "online.sock");
    const auto translation = [&] {
      auto socket = provider_socket_fallback(
          configured, "translation_provider_socket", "MSIME_TRANSLATION_PROVIDER_SOCKET",
          "translation.sock");
      return socket.empty() ? online : socket;
    }();
    const auto voice = provider_socket_fallback(
        configured, "voice_provider_socket", "MSIME_VOICE_PROVIDER_SOCKET", "voice.sock");
    const bool voice_changed = voice != voice_provider_socket;
    const bool online_socket_changed = online != online_provider_socket;
    const bool online_changed = online_socket_changed ||
                                translation != translation_provider_socket;
    if (translation != translation_provider_socket)
      translation_reset_pending = true;
    // Cancel against the old endpoint before replacing it, so the previous
    // provider does not keep recording after an environment/config change.
    if (voice_changed && voice_active)
      voice_cancel(engine);
    if (online_changed)
      invalidate_providers();
    if (online_socket_changed && session) {
      view = response(msime_client_clear_online_candidates(session, 0)).at("view");
      view = response(msime_client_clear_online_candidates(session, 1)).at("view");
    }
    online_provider_socket = online;
    translation_provider_socket = translation;
    voice_provider_socket = voice;
    return voice_changed || online_changed;
  }
  void apply_session_overrides(Json &options) const {
    auto &preferences = options["preferences"];
    if (cloud_candidates_override)
      preferences["cloud_candidates"] = *cloud_candidates_override;
    if (candidate_translations_override)
      preferences["candidate_translations"] = *candidate_translations_override;
    if (translation_target_language_override)
      preferences["translation_target_language"] = *translation_target_language_override;
    if (punctuation_override)
      preferences["chinese_punctuation"] = *punctuation_override;
    if (paired_punctuation_override)
      preferences["paired_punctuation"] = *paired_punctuation_override;
    if (punctuation_lock_override)
      preferences["punctuation_lock"] = *punctuation_lock_override;
    if (scheme_override)
      preferences["scheme"] = *scheme_override;
    if (shuangpin_profile_override)
      preferences["shuangpin_profile"] = *shuangpin_profile_override;
    if (candidate_page_size_override)
      preferences["candidate_page_size"] = *candidate_page_size_override;
    if (layout_override)
      preferences["candidate_layout"] = *layout_override;
    if (preedit_override)
      preferences["tsf_preedit_style"] = *preedit_override;
    if (theme_override)
      preferences["candidate_theme"] = *theme_override;
    if (theme_choice_override)
      msime::linux_host::apply_theme_choice(preferences, *theme_choice_override);
    if (!preferences.contains("quanpin"))
      preferences["quanpin"] = Json::object();
    auto &quanpin = preferences["quanpin"];
    if (autocorrect_transposition_override)
      quanpin["autocorrect_transposition"] = *autocorrect_transposition_override;
    if (autocorrect_neighbor_override)
      quanpin["autocorrect_neighbor"] = *autocorrect_neighbor_override;
    if (frequency_mode_override)
      preferences["frequency"]["mode"] = *frequency_mode_override;
    if (frequency_trigger_count_override)
      preferences["frequency"]["trigger_count"] = *frequency_trigger_count_override;
    if (frequency_linear_step_override)
      preferences["frequency"]["linear_step"] = *frequency_linear_step_override;
    if (learning_override)
      preferences["learning"] = *learning_override;
    if (shuangpin_preedit_override)
      preferences["shuangpin_preedit_uses_raw"] = *shuangpin_preedit_override;
    if (cantonese_reading_override)
      preferences["cantonese_reading"] = *cantonese_reading_override;
    if (wubi_code_hint_override)
      preferences["wubi_code_hint"] = *wubi_code_hint_override;
    if (wubi_auto_commit_unique_override)
      preferences["wubi_auto_commit_unique"] = *wubi_auto_commit_unique_override;
    const auto active_scheme = preferences.value("scheme", "quanpin");
    if (active_scheme == "quanpin" || active_scheme == "shuangpin") {
      if (helpcode_override)
        preferences[active_scheme + "_helpcode"]["enabled"] = *helpcode_override;
      if (helpcode_schema_override)
        msime::linux_host::apply_helpcode_schema_choice(preferences, active_scheme, *helpcode_schema_override);
    }
    if (english_override)
      preferences["mixed_input"]["english"] = *english_override;
    if (emoji_override)
      preferences["mixed_input"]["emoji"] = *emoji_override;
    if (kaomoji_override)
      preferences["mixed_input"]["kaomoji"] = *kaomoji_override;
    if (symbol_override)
      preferences["mixed_input"]["symbols"] = *symbol_override;
    auto &local_modes = preferences["local_modes"];
    for (const auto &[key, value] : local_mode_overrides.items())
      local_modes[key] = value;
    if (private_input)
      preferences["learning"] = false;
  }
};
// The scheme the Engine runs for this context: the menu's choice or the configured one, given way to the last Chinese scheme as host-api does when Cantonese, Zhuyin or Stroke has no dictionary installed here (InputSchemes.h). The menus, the indicator and the key rules follow this one, so none of them claims a scheme the user is not typing in.
std::string effective_scheme(const State &s) {
  const auto &preferences = configured.at("preferences");
  return msime::linux_host::effective_input_scheme(
      s.scheme_override.value_or(preferences.value("scheme", std::string("quanpin"))),
      preferences.value("last_chinese_scheme", std::string("quanpin")), configured_dictionaries);
}
int character_set_scheme(const State &s) {
  return msime::linux_host::scheme_number(effective_scheme(s));
}
bool character_set_checked(const State &s) {
  return msime::linux_host::character_set::checked(
      character_set_scheme(s), s.traditional_output, s.cantonese_simplified_output);
}
// 本版本提供、这台机器上也能运行的方案（粤拼、注音、笔画要有词库）。菜单和工具栏只列这些。
bool scheme_offered(std::string_view scheme) {
  return msime::linux_host::input_scheme_available(scheme, configured_dictionaries);
}
// 方案在菜单里的名字：双拼带当前键位方案，五笔带码表版本，与 macOS 一致（MenuLabels.h）。
std::string scheme_title(const State &s, std::string_view scheme) {
  const auto &preferences = configured.at("preferences");
  return msime::linux_host::scheme_menu_title(
      scheme, s.shuangpin_profile_override.value_or(preferences.value("shuangpin_profile", std::string("xiaohe"))),
      preferences.value("wubi_profile", std::string("wubi86")));
}
// 只转换基础中文方案：假名、谚文、越南文和藏文不是中文，粤拼和注音本来就写繁体字，笔画候选按 msime-stroke.db 里存的字形原样取用（`script_conversion_applies`）。
bool script_conversion_applies(const Json &context) {
  return context.is_object() &&
         context.value("script_conversion", true) &&
         msime::linux_host::scheme::ScriptConversionApplies(context.value("scheme", 255)) &&
         context.value("local_mode", "none") != "unicode";
}
std::string traditional_display(const State &s, const Json &context,
                                std::string text) {
  if (s.traditional_output && script_conversion_applies(context))
    text = msime_linux_simplified_to_traditional(text, s.traditional_variant);
  return text;
}
constexpr size_t kClipboardStoreBytes = 1024 * 1024;
constexpr size_t kMaxClipboardItems = 50;

std::optional<Json> read_clipboard_store(const std::filesystem::path &path) {
  const auto payload = msime::linux_host::read_clipboard_file(path, kClipboardStoreBytes);
  if (!payload) return std::nullopt;
  try {
    return Json::parse(*payload);
  } catch (...) {
    return std::nullopt;
  }
}

std::vector<std::string> clipboard_items(const std::string &path) {
  std::vector<std::string> items;
  items.reserve(kMaxClipboardItems);
  if (path.empty() || path.size() > 4096) return items;
  const auto value = read_clipboard_store(std::filesystem::path(path));
  if (!value || !value->is_array()) return items;
  for (const auto &entry : *value) {
    if (items.size() == kMaxClipboardItems) break;
    if (!entry.is_string()) continue;
    auto text = entry.get<std::string>();
    if (text.size() > 12000) continue;
    if (!text.empty()) items.push_back(std::move(text));
  }
  return items;
}
bool clipboard_delete(const std::string &path, const std::optional<std::string> &text) {
  if (path.empty() || path.size() > 4096)
    return false;
  const int lock = msime::linux_host::open_clipboard_lock(std::filesystem::path(path));
  if (lock < 0 || flock(lock, LOCK_EX) != 0) {
    if (lock >= 0)
      close(lock);
    return false;
  }
  bool removed = false;
  try {
    if (!text) {
      removed = msime::linux_host::remove_clipboard_file(std::filesystem::path(path));
    } else {
      auto value = read_clipboard_store(std::filesystem::path(path));
      if (value && value->is_array()) {
        const auto entry = std::find(value->begin(), value->end(), Json(*text));
        if (entry == value->end()) {
          flock(lock, LOCK_UN);
          close(lock);
          return true;
        }
        value->erase(entry);
        removed = msime::linux_host::write_clipboard_file_atomically(
            std::filesystem::path(path), value->dump());
      }
    }
  } catch (...) {
  }
  flock(lock, LOCK_UN);
  close(lock);
  return removed;
}
State &state(IBusEngine *engine);
// 辅助区域的短暂提示，约 1.5 秒后恢复页码；`message` 为空时是右键菜单弹不出来时的候选维护快捷键提示。
void show_candidate_menu_hint(IBusEngine *engine, uint64_t generation, const std::string &message = {});
// Shared by every engine in this process: the statistics store is one per preferences directory, not one per input context.
msime::linux_host::TypingStatisticsSwitch typing_statistics_switch{msime_client_typing_statistics_enabled};
struct TypingStatisticsTask {
  std::string directory;
  std::string text;
  std::string source;
  std::string day;
  int hour = 0;
};

void record_typing_statistics(IBusEngine *engine, std::string text,
                              msime::linux_host::TypingSource source) {
  // With statistics off nothing below runs: no date, no request, no worker, no store lock.
  if (!typing_statistics_switch.enabled())
    return;
  // Private fields (passwords, no-spellcheck) never reach the statistics store, matching the Fcitx5 host.
  if (text.empty() || state(engine).private_input)
    return;
  const auto directory = configured.value("preferences_directory", std::string{});
  if (directory.empty() || directory.front() != '/')
    return;
  GDateTime *now = g_date_time_new_now_local();
  if (!now)
    return;
  gchar *formatted_day = g_date_time_format(now, "%Y-%m-%d");
  // Read the hour from the same instant as the day, before it is released: two
  // calls either side of midnight would file the commit under one day and the
  // other day's hour.
  const int hour = g_date_time_get_hour(now);
  g_date_time_unref(now);
  if (!formatted_day)
    return;
  TypingStatisticsTask request{
      directory, std::move(text),
      std::string(msime::linux_host::typing_source_id(source)), formatted_day,
      hour};
  g_free(formatted_day);
  auto task = g_task_new(G_OBJECT(engine), nullptr, nullptr, nullptr);
  g_task_set_task_data(task, new TypingStatisticsTask(std::move(request)),
                       [](gpointer value) {
                         delete static_cast<TypingStatisticsTask *>(value);
                       });
  g_task_run_in_thread(task, [](GTask *task, gpointer, gpointer data,
                                GCancellable *) {
    const auto &request = *static_cast<TypingStatisticsTask *>(data);
    try {
      const auto encoded = Json{
          {"directory", request.directory},
          {"action", Json{{"operation", "record"},
                            {"text", request.text},
                            {"source", request.source},
                            {"day", request.day},
                            {"hour", request.hour}}}}
                                .dump();
      auto *raw = msime_client_typing_statistics(
          reinterpret_cast<const uint8_t *>(encoded.data()), encoded.size());
      if (raw)
        msime::host_api::discard_string(raw);
    } catch (...) {
      // Statistics are best effort and must never affect text commitment.
    }
    g_task_return_boolean(task, TRUE);
  });
  g_object_unref(task);
}

// 在调用线程上写出一批按键总计和按下时的来源快照。
void write_key_presses(const msime::linux_host::KeyPressBatch &request) {
  try {
    const auto encoded = msime::linux_host::typing_key_press_request(request).dump();
    auto *raw = msime_client_typing_statistics(
        reinterpret_cast<const uint8_t *>(encoded.data()), encoded.size());
    if (raw)
      msime::host_api::discard_string(raw);
  } catch (...) {
    // 统计失败不能影响输入。
  }
}
// Key press writes still running on worker threads, which msime_ibus_shutdown_key_presses waits for.
msime::linux_host::PendingWrites key_press_writes;
// Set once the IBus main loop has quit: the process is about to exit, and a write handed to a worker thread now would die with it.
bool key_presses_shutting_down = false;
// Every live engine's state, so the last batches can be written at shutdown whether or not the factory destroys its engines first.
std::set<State *> key_press_states;
// Writes a batch of key press counts on a worker thread, or on this one once the process is shutting down. The task has no source object because destroy() flushes too, while the engine is being disposed.
void flush_key_presses(std::optional<msime::linux_host::KeyPressBatch> batch) {
  // Presses counted before statistics were turned off are dropped rather than sent; the store would not write them either.
  if (!batch || !typing_statistics_switch.enabled())
    return;
  if (key_presses_shutting_down) {
    write_key_presses(*batch);
    return;
  }
  auto task = g_task_new(nullptr, nullptr, nullptr, nullptr);
  g_task_set_task_data(task, new msime::linux_host::KeyPressBatch(std::move(*batch)),
                       [](gpointer value) {
                         delete static_cast<msime::linux_host::KeyPressBatch *>(value);
                       });
  key_press_writes.begin();
  g_task_run_in_thread(task, [](GTask *task, gpointer, gpointer data,
                                GCancellable *) {
    write_key_presses(*static_cast<msime::linux_host::KeyPressBatch *>(data));
    key_press_writes.end();
    g_task_return_boolean(task, TRUE);
  });
  g_object_unref(task);
}

msime::linux_host::TypingSource typing_source(const State &s);

// 在引擎处理前记录物理键，包含组字键和透传键。IBus 没有事件时间，沿用到达时间排除合成重复。
void count_key_press(IBusEngine *engine, guint keycode, guint flags) {
  auto &s = state(engine);
  if (flags & IBUS_RELEASE_MASK) {
    s.key_presses.up(keycode, g_get_monotonic_time());
    return;
  }
  // With statistics off nothing is buffered; password, PIN, number and private fields are never counted, the same contexts commits are not recorded in.
  if (keycode == 0 || !typing_statistics_switch.enabled() || !s.focused || s.blocked ||
      s.private_input)
    return;
  const auto now = g_get_monotonic_time();
  const auto id = s.key_presses.down(
      keycode, now, msime::linux_host::KeyPressCounter::kArrivalRepeatGapMicroseconds);
  if (id.empty())
    return;
  const auto directory = configured.value("preferences_directory", std::string{});
  if (directory.empty() || directory.front() != '/')
    return;
  const auto day = msime::linux_host::local_day(std::time(nullptr));
  if (day.empty())
    return;
  const auto source = msime::linux_host::typing_key_press_source(
      s.input_enabled, s.view, [&s] { return typing_source(s); });
  flush_key_presses(s.key_presses.add(id, directory, day, now, source));
}

msime::linux_host::TypingSource typing_source(const State &s) {
  const auto preferences = configured.find("preferences");
  const auto profile = s.shuangpin_profile_override ? *s.shuangpin_profile_override
      : preferences == configured.end() ? std::string("xiaohe")
      : preferences->value("shuangpin_profile", std::string("xiaohe"));
  return msime::linux_host::resolve_typing_source(
      s.view.value("scheme", -1), s.view.value("nine_key", false),
      s.english_mode, s.view.value("local_mode", "none"), profile);
}

// Record the exact text sent to IBus after each route's output conversion. `typing_statistics` is false for text the Engine generated rather than the user typed out (the expression, command and mention modes), which the statistics leave out.
void commit_text(
    IBusEngine *engine, const std::string &text,
    std::optional<msime::linux_host::TypingSource> source_override = std::nullopt,
    bool typing_statistics = true) {
  if (text.empty())
    return;
  auto &s = state(engine);
  ibus_engine_commit_text(engine, ibus_text_new_from_string(text.c_str()));
  // Only derive the source from the Engine view when the caller did not name one: English mode and sessionless voice commits have no view, and value_or would evaluate typing_source eagerly and throw on it.
  if (typing_statistics)
    record_typing_statistics(engine, text,
                             source_override ? *source_override : typing_source(s));
  s.remember_commit(text);
  s.remember_smart_punctuation_commit(text);
}
// 背景音乐只在本输入法获得焦点、没有录音时可以播放。这里只告诉生命周期核心本会话是否激活（msime_client_set_active），变了才说；核心记着哪个会话是音乐的所有者，再按字段属性决定：隐私字段（报成 SECURE）里不放，只带不做拼写检查的普通字段照常放。IBus 的两个输入上下文先进后出时，后获得焦点的那个成为所有者，先失焦的那个关不掉它的音乐。State::close 在会话销毁前告诉核心本会话停用。
void sync_music(IBusEngine *engine) {
  auto &s = state(engine);
  s.music.sync(s.session, s.focused && !s.blocked && !s.voice_active, msime_client_set_active);
}
void publish_mode(IBusEngine *engine, bool registration = false);
void sync_global_input_mode(IBusEngine *engine);
// 切换提示的来由：真正的切换，获得焦点（#2589），以及获得焦点后等到光标位置（或等满时间）的那一次。
enum class ModeHintTrigger { Switch, FocusEntered, FocusSettled };
void show_input_mode_hint(IBusEngine *engine, ModeHintTrigger trigger = ModeHintTrigger::Switch);
#ifdef MSIME_IBUS_MODE_BADGE
void dismiss_mode_badge(const IBusEngine *engine);
#endif
void voice_cancel(IBusEngine *engine);
bool launch_desktop_panel(const char *panel) {
  if (panel && std::string_view(panel) == msime::linux_host::kQuanpinAutocorrectPanel)
    return msime::linux_host::launch_quanpin_autocorrect(configured.value("preferences_directory", std::string{}));
  if (panel && std::string_view(panel) == "dictionary-groups")
    return msime::linux_host::launch_dictionary_collections(configured.value("preferences_directory", std::string{}));
  if (panel && std::string_view(panel) == "local-translation")
    return msime::linux_host::launch_local_translation(configured.value("preferences_directory", std::string{}));
  if (panel && std::string_view(panel) == "quick-phrase-clear")
    return msime::linux_host::launch_quick_phrase_clear();
  const auto *command = g_getenv("MSIME_CLIENT_SETTINGS_COMMAND");
  if (!command || !*command)
    command = MSIME_EDITION_SETTINGS_PROGRAM;
  const std::string requested = panel ? panel : "";
  // About, help, feedback and the local dictionary are settings sections rather than desktop surfaces, so each travels as "settings:<category>"; the bare section name is not a route head and would be rejected by the shared parser.
  const bool settings_page = requested == "about" || requested == "help" ||
                             requested == "feedback" || requested == "dictionary";
  std::string route_argument =
      "--route=" + (settings_page ? std::string("settings:") + requested : requested);
  gchar *argv[] = {const_cast<gchar *>(command), route_argument.data(), nullptr};
  GError *error = nullptr;
  const auto started = g_spawn_async(
      nullptr, argv, nullptr, G_SPAWN_SEARCH_PATH, nullptr, nullptr,
      nullptr, &error);
  if (error)
    g_error_free(error);
  return started != FALSE;
}
// Set by the maintenance stop shortcut so main() can tell the launcher's supervisor not to restart this process.
bool maintenance_stop_requested = false;
bool restart_ibus_service() {
  gchar *argv[] = {const_cast<gchar *>("ibus"),
                   const_cast<gchar *>("restart"), nullptr};
  GError *error = nullptr;
  const auto started = g_spawn_async(nullptr, argv, nullptr,
                                     G_SPAWN_SEARCH_PATH, nullptr, nullptr,
                                     nullptr, &error);
  if (error)
    g_error_free(error);
  return started != FALSE;
}

// 一个面板入口在菜单里的位置。Top 是 macOS 输入法菜单中间那组工具（表情、云剪贴板、云词库、屏幕键盘、手写），Footer 是菜单末尾的设置和关于，Extra 是 macOS 菜单里没有、Linux 放在顶层 macOS 那部分之后的入口（词库…），Tools 收在「桌面工具」子菜单里。键不随位置变，激活与按键更新都不受影响。
enum class DesktopPanelSlot { Top, Footer, Extra, Tools };
struct DesktopPanelAction {
  const char *property;
  const char *panel;
  const char *label;
  DesktopPanelSlot slot;
};
// 同一位置内按 macOS 菜单的顺序排列。
#ifdef MSIME_HAS_QUANPIN_AUTOCORRECT_SETTINGS
constexpr DesktopPanelAction quanpin_autocorrect_action{
    "DesktopTools/QuanpinAutocorrect", msime::linux_host::kQuanpinAutocorrectPanel,
    msime::linux_host::kQuanpinAutocorrectLabel, DesktopPanelSlot::Tools};
#endif
constexpr DesktopPanelAction desktop_panel_actions[] = {
#ifdef MSIME_HAS_QUANPIN_AUTOCORRECT_SETTINGS
    quanpin_autocorrect_action,
#endif
    {"DesktopTools/Emoji", "emoji", msime::linux_host::menu_label::kEmojiPanel, DesktopPanelSlot::Top},
    {"DesktopTools/CloudClipboard", "cloud-clipboard", msime::linux_host::menu_label::kCloudClipboard, DesktopPanelSlot::Top},
    {"DesktopTools/CloudDictionary", "cloud-dictionary", msime::linux_host::menu_label::kCloudDictionary, DesktopPanelSlot::Top},
    {"DesktopTools/Keyboard", "keyboard", msime::linux_host::menu_label::kScreenKeyboard, DesktopPanelSlot::Top},
    {"DesktopTools/Handwriting", "handwriting", msime::linux_host::menu_label::kHandwriting, DesktopPanelSlot::Top},
#ifdef MSIME_HAS_LOCAL_TRANSLATION_SETTINGS
    {"DesktopTools/LocalTranslation", "local-translation", "本地模型翻译…", DesktopPanelSlot::Footer},
#endif
#ifdef MSIME_HAS_DICTIONARY_COLLECTIONS
    {"DesktopTools/DictionaryGroups", "dictionary-groups", "词库分组…", DesktopPanelSlot::Footer},
#endif
    {"DesktopTools/Settings", "settings", msime::linux_host::menu_label::kSettings, DesktopPanelSlot::Footer},
    {"DesktopTools/About", "about", msime::linux_host::menu_label::kAbout, DesktopPanelSlot::Footer},
    {"DesktopTools/Dictionary", "dictionary", msime::linux_host::menu_label::kDictionary, DesktopPanelSlot::Extra},
#ifdef MSIME_HAS_QUICK_PHRASE_CLEAR_SETTINGS
    {"DesktopTools/QuickPhraseClear", "quick-phrase-clear", "清空快捷短语…", DesktopPanelSlot::Extra},
#endif
    {"DesktopTools/Clipboard", "clipboard", msime::linux_host::menu_label::kLocalClipboard, DesktopPanelSlot::Tools},
    {"DesktopTools/Voice", "voice", msime::linux_host::menu_label::kVoicePanel, DesktopPanelSlot::Tools},
    {"DesktopTools/Help", "help", msime::linux_host::menu_label::kHelp, DesktopPanelSlot::Tools},
    {"DesktopTools/Feedback", "feedback", msime::linux_host::menu_label::kFeedback, DesktopPanelSlot::Tools},
};

// 本版本是否提供这个面板。手写识别器只认汉字，不提供手写的版本（日文、越南文和藏文版的 `MSIME_EDITION_HANDWRITING` 为 0，它们的安装包里也没有手写模型）既不在菜单里列出，也不打开手写识别板。
constexpr bool desktop_panel_offered(const DesktopPanelAction &action) {
  return MSIME_EDITION_HANDWRITING != 0 || std::string_view(action.panel) != "handwriting";
}

// A menu separator. ibus-ui-gtk3 draws it as a rule and ends the radio group before it; keys must stay unique because panels find properties by key.
IBusProperty *menu_separator(const char *key) {
  return ibus_property_new(key, PROP_TYPE_SEPARATOR, ibus_text_new_from_static_string(""), "",
                           ibus_text_new_from_static_string(""), FALSE, TRUE, PROP_STATE_UNCHECKED, nullptr);
}

// A sub-menu that only holds other properties. It is registered once and never updated as a container: every leaf inside keeps its own key and is updated by that key, which panels resolve through the nesting.
IBusProperty *menu_group(const char *key, const char *label, const char *tooltip,
                         std::initializer_list<IBusProperty *> items) {
  auto list = ibus_prop_list_new();
  for (auto *item : items) ibus_prop_list_append(list, item);
  return ibus_property_new(key, PROP_TYPE_MENU, ibus_text_new_from_static_string(label), "",
                           ibus_text_new_from_static_string(tooltip), TRUE, TRUE, PROP_STATE_UNCHECKED, list);
}

// Update a menu whose children are fixed, children first: IBus panels apply an update to the property with the same key and never to its sub-properties, so a radio chosen from outside the menu would otherwise stay unmarked until the next registration.
// 子菜单里还有子菜单（工具栏里的「切换输入方案」）时同样先更新它的条目。
void update_menu_property(IBusEngine *engine, IBusProperty *menu) {
  if (auto *items = ibus_property_get_sub_props(menu))
    for (guint index = 0; auto *item = ibus_prop_list_get(items, index); ++index) {
      if (ibus_property_get_prop_type(item) == PROP_TYPE_SEPARATOR) continue;
      if (ibus_property_get_prop_type(item) == PROP_TYPE_MENU) update_menu_property(engine, item);
      else ibus_engine_update_property(engine, item);
    }
  ibus_engine_update_property(engine, menu);
}

IBusProperty *desktop_panel_property(IBusEngine *engine, const DesktopPanelAction &action) {
  const auto &s = state(engine);
  return ibus_property_new(
      action.property, PROP_TYPE_NORMAL,
      ibus_text_new_from_static_string(action.label), "",
      ibus_text_new_from_static_string(action.label),
      s.focused && !s.blocked &&
          (std::string(action.property) != "DesktopTools/Voice" || s.voice_enabled),
      TRUE, PROP_STATE_UNCHECKED, nullptr);
}

// 「背单词（今日待复习 N）…」，在「桌面工具」子菜单里（GNOME Shell 的精简菜单里在顶层）。不放属性菜单顶层：kimpanel 的 IBus 后端把顶层属性画成面板上一直在的按钮，那就成了常驻的角标，而这一行只该在用户点开菜单时看得到。张数在获得焦点时读一次（focus_in 写进 State::vocabulary_due），这里只按记下的文字和当前状态决定显示与否，不读盘：publish_mode 在模式和开关变化时都会走到这里，不能每次都去读进度文档。属性总是注册，没有待复习、正在组字、失焦或被挡时设成不可见，属性树的形状因此不随计数变化。组字的开始和结束由 render 经 sync_vocabulary_row 跟上。点下去打开共享应用的背单词面板。
bool vocabulary_row_wanted(const State &s) {
  // 还没有会话时 view 是 null，不能对它取值。
  const bool composing = s.view.is_object() &&
                         msime::linux_host::view_has_composition(
                             s.view.value("editing_text", std::string{}),
                             !s.view.value("candidates", Json::array()).empty(),
                             s.view.value("phrase_prefix", std::string{}));
  return s.vocabulary_due && !composing && s.focused && !s.blocked;
}
IBusProperty *vocabulary_due_property(IBusEngine *engine) {
  auto &s = state(engine);
  const bool shown = vocabulary_row_wanted(s);
  s.vocabulary_row_shown = shown;
  return ibus_property_new(
      "DesktopTools/Vocabulary", PROP_TYPE_NORMAL,
      ibus_text_new_from_string(shown ? s.vocabulary_due->c_str() : "背单词…"), "",
      ibus_text_new_from_static_string("打开背单词面板"), shown, shown, PROP_STATE_UNCHECKED, nullptr);
}
// 每次绘制都会走到这里，但只在可见与否真的变了（开始或结束组字）时才发一次属性更新：属性菜单正开着时组字，这一行随即收起。
void sync_vocabulary_row(IBusEngine *engine) {
  const auto &s = state(engine);
  if (!s.properties_registered || vocabulary_row_wanted(s) == s.vocabulary_row_shown) return;
  ibus_engine_update_property(engine, vocabulary_due_property(engine));
}

IBusProperty *desktop_tools_property(IBusEngine *engine) {
  const auto &s = state(engine);
  auto items = ibus_prop_list_new();
  const auto directory = configured.value("preferences_directory", std::string{});
  const bool can_retry = failed_menu_save &&
      failed_menu_save->directory == directory &&
      failed_menu_save->configuration == configuration_generation;
  ibus_prop_list_append(items, ibus_property_new(
      "DesktopTools/RetrySave", PROP_TYPE_NORMAL,
      ibus_text_new_from_static_string(menu_save_pending ? "正在保存设置…" : "设置未保存，点击重试"), "",
      ibus_text_new_from_static_string("重新读取最新设置并重试上次菜单修改"),
      can_retry && !menu_save_pending && s.focused && !s.blocked,
      menu_save_pending || can_retry, PROP_STATE_UNCHECKED, nullptr));
  ibus_prop_list_append(items, vocabulary_due_property(engine));
  for (const auto &action : desktop_panel_actions)
    if (action.slot == DesktopPanelSlot::Tools && desktop_panel_offered(action))
      ibus_prop_list_append(items, desktop_panel_property(engine, action));
  ibus_prop_list_append(items, ibus_property_new(
      "DesktopTools/VoiceEnabled", PROP_TYPE_TOGGLE,
      ibus_text_new_from_static_string("启用语音输入"), "",
      ibus_text_new_from_static_string("启用或停用语音快捷键和录音入口"),
      s.focused && !s.blocked && !menu_save_pending && !directory.empty() &&
          directory.front() == '/',
      TRUE, s.voice_enabled ? PROP_STATE_CHECKED : PROP_STATE_UNCHECKED, nullptr));
  return ibus_property_new(
      "DesktopTools", PROP_TYPE_MENU,
      ibus_text_new_from_static_string("桌面工具"), "",
      ibus_text_new_from_static_string("打开水杉桌面面板"),
      s.focused && !s.blocked, TRUE, PROP_STATE_UNCHECKED, items);
}

// 「显示工具栏」开关，对应 macOS 输入法菜单的「悬浮工具栏」，放在顶层工具那组的开头：它同时开关悬浮工具栏和下面的「工具栏」子菜单。键仍是 DesktopTools/ToolbarEnabled，激活走原来的保存路径。
IBusProperty *toolbar_enabled_property(IBusEngine *engine) {
  const auto &s = state(engine);
  const auto directory = configured.value("preferences_directory", std::string{});
  const bool toolbar_enabled = configured.at("preferences")
      .value("floating_toolbar", Json::object()).value("enabled", true);
  return ibus_property_new(
      "DesktopTools/ToolbarEnabled", PROP_TYPE_TOGGLE,
      ibus_text_new_from_static_string(msime::linux_host::menu_label::kToolbarEnabled), "",
      ibus_text_new_from_static_string("显示或隐藏悬浮工具栏和这个菜单里的「工具栏」子菜单"),
      s.focused && !s.blocked && !menu_save_pending &&
          !directory.empty() && directory.front() == '/',
      TRUE, toolbar_enabled ? PROP_STATE_CHECKED : PROP_STATE_UNCHECKED, nullptr);
}

// 输入方案在菜单里的属性键，菜单与工具栏的方案子菜单都映射到它。
const char *scheme_property_key(std::string_view scheme) {
  if (scheme == "shuangpin") return "Scheme/Shuangpin";
  if (scheme == "wubi") return "Scheme/Wubi";
  if (scheme == "japanese") return "Scheme/Japanese";
  if (scheme == "korean") return "Scheme/Korean";
  if (scheme == "cantonese") return "Scheme/Cantonese";
  if (scheme == "zhuyin") return "Scheme/Zhuyin";
  if (scheme == "vietnamese") return "Scheme/Vietnamese";
  if (scheme == "tibetan") return "Scheme/Tibetan";
  if (scheme == "stroke") return "Scheme/Stroke";
  return "Scheme/Quanpin";
}

// 工具栏子菜单，对应 macOS 悬浮工具栏：按钮的顺序和默认开关与 macOS 相同（FloatingToolbarPanel.mm，默认值见 preferences.rs 的 FloatingToolbarPreferences），其后是 macOS 工具栏齿轮菜单里的宣传、官网、帮助、关于与反馈。english_mode 管的是中英文那一项（macOS 的 _inputModeButton），macOS 工具栏没有「英文候选模式」，它只在菜单顶层。文案与菜单顶层和 Fcitx5 的「工具栏」子菜单相同，取自 MenuLabels.h。
IBusProperty *toolbar_property(IBusEngine *engine) {
  const auto &s = state(engine);
  const auto toolbar = configured.at("preferences").value(
      "floating_toolbar", Json::object());
  const bool available = toolbar.value("enabled", true) && s.focused && !s.blocked;
  auto items = ibus_prop_list_new();
  const auto append_toggle = [&](const char *name, const char *label,
                                 const char *hint, bool available, bool checked) {
    if (!available)
      return;
    ibus_prop_list_append(
        items, ibus_property_new(
                   name, PROP_TYPE_TOGGLE, ibus_text_new_from_static_string(label),
                   "", ibus_text_new_from_static_string(hint), TRUE, TRUE,
                   checked ? PROP_STATE_CHECKED : PROP_STATE_UNCHECKED, nullptr));
  };
  const auto append_action = [&](const char *name, const char *label,
                                 const char *hint, bool available) {
    if (!available)
      return;
    ibus_prop_list_append(
        items, ibus_property_new(
                   name, PROP_TYPE_NORMAL, ibus_text_new_from_static_string(label),
                   "", ibus_text_new_from_static_string(hint), TRUE, TRUE,
                   PROP_STATE_UNCHECKED, nullptr));
  };
  append_toggle("Toolbar/InputMode", msime::linux_host::menu_label::kChineseInput, "切换中文输入与直接输入",
                available && toolbar.value("english_mode", true), s.input_enabled);
  // 切换输入方案：macOS 的按钮弹出与输入法菜单同一份方案菜单，这里是同样内容的子菜单；条目的键与菜单里的不同（IBus 按键找属性，键不能重复），激活时转给菜单里对应的方案。
  if (available && toolbar.value("input_scheme", true)) {
    auto schemes = ibus_prop_list_new();
    const auto active = effective_scheme(s);
    for (const char *scheme : msime::linux_host::kSchemeMenuOrder) {
      if (!scheme_offered(scheme)) continue;
      const auto title = scheme_title(s, scheme);
      ibus_prop_list_append(schemes, ibus_property_new(
          (std::string("Toolbar/InputScheme/") + scheme).c_str(), PROP_TYPE_RADIO,
          ibus_text_new_from_string(title.c_str()), "",
          ibus_text_new_from_static_string("切换输入方案"), !menu_save_pending, TRUE,
          active == scheme ? PROP_STATE_CHECKED : PROP_STATE_UNCHECKED, nullptr));
    }
    ibus_prop_list_append(items, ibus_property_new(
        "Toolbar/InputScheme", PROP_TYPE_MENU,
        ibus_text_new_from_string(msime::linux_host::menu_heading(
            msime::linux_host::menu_label::kScheme, scheme_title(s, active)).c_str()), "",
        ibus_text_new_from_static_string("选择输入方案"), TRUE, TRUE, PROP_STATE_UNCHECKED, schemes));
  }
  append_toggle("Toolbar/Punctuation", msime::linux_host::menu_label::kChinesePunctuation, "切换中文或英文标点",
                available && toolbar.value("punctuation", true), s.chinese_punctuation);
  append_toggle("Toolbar/Fullwidth", msime::linux_host::menu_label::kFullwidth, "切换 ASCII 全角或半角输出",
                available && toolbar.value("fullwidth", true), s.fullwidth);
  const auto character_scheme = character_set_scheme(s);
  const auto character_label = msime::linux_host::character_set::follows_cantonese(character_scheme)
      ? msime::linux_host::character_set::label(character_scheme)
      : msime::linux_host::menu_label::kTraditionalOutput;
  append_toggle("Toolbar/CharacterSet", character_label,
                msime::linux_host::character_set::hint(character_scheme),
                available && toolbar.value("character_set", true), character_set_checked(s));
  // 表情、手写、屏幕键盘和语音四个按钮默认关，与共享默认值（preferences.rs）一致。
  append_action("Toolbar/Emoji", msime::linux_host::menu_label::kEmojiPanel, "打开 Emoji、颜文字和符号面板",
                available && toolbar.value("emoji", false));
  append_action("Toolbar/Handwriting", msime::linux_host::menu_label::kHandwriting, "打开手写识别板",
                available && MSIME_EDITION_HANDWRITING != 0 && toolbar.value("handwriting", false));
  append_action("Toolbar/ScreenKeyboard", msime::linux_host::menu_label::kScreenKeyboard, "打开屏幕键盘面板",
                available && toolbar.value("screen_keyboard", false));
  append_toggle("Toolbar/Voice", msime::linux_host::menu_label::kVoice, "开始录音，再点一次结束录音并上屏",
                available && toolbar.value("voice", false) && s.voice_enabled &&
                    !s.voice_provider_socket.empty(),
                s.voice_active);
  append_action("Toolbar/Settings", msime::linux_host::menu_label::kSettings, "打开" MSIME_EDITION_DISPLAY_NAME "设置",
                available && toolbar.value("settings", true));
  if (available) {
    ibus_prop_list_append(items, menu_separator("Toolbar/Separator"));
    append_action("Toolbar/Promotion", msime::linux_host::menu_label::kPromotion, "在光标处插入一段水杉输入法介绍", true);
    append_action("Toolbar/Website", msime::linux_host::menu_label::kWebsite, "在浏览器中打开水杉输入法官网", true);
    append_action("Toolbar/Help", msime::linux_host::menu_label::kHelp, "打开设置里的帮助", true);
    append_action("Toolbar/About", msime::linux_host::menu_label::kAbout, "打开设置里的关于页", true);
    append_action("Toolbar/Feedback", msime::linux_host::menu_label::kFeedback, "打开设置里的问题反馈", true);
  }
  return ibus_property_new(
      "LinuxToolbar", PROP_TYPE_MENU,
      ibus_text_new_from_static_string("工具栏"), "",
      ibus_text_new_from_static_string("Linux 原生输入法工具栏"), available,
      toolbar.value("enabled", true),
      PROP_STATE_UNCHECKED, items);
}

struct ClipboardTask {
  std::string path;
  uint64_t generation;
};
void clipboard_schedule(IBusEngine *engine);
void watch_clipboard_history(IBusEngine *engine) {
  auto &s = state(engine);
  const auto previous_path = s.clipboard_history_path;
  s.configure_clipboard(configured_clipboard_path(configured),
                        s.clipboard_enabled);
  if (previous_path != s.clipboard_history_path && s.focused && !s.blocked)
    publish_mode(engine);
  if (!s.clipboard_enabled || !s.focused || s.blocked || !s.input_enabled ||
      s.clipboard_history_path.empty()) {
    s.stop_clipboard_monitor();
    return;
  }
  auto target = g_file_new_for_path(s.clipboard_history_path.c_str());
  if (s.clipboard_monitor && !g_file_monitor_is_cancelled(s.clipboard_monitor) &&
      s.clipboard_watch_file && g_file_equal(target, s.clipboard_watch_file)) {
    g_object_unref(target);
    return;
  }
  s.stop_clipboard_monitor();
  auto parent = g_file_get_parent(target);
  if (!parent) {
    g_object_unref(target);
    return;
  }
  // Watch the directory so atomic replace and delete/recreate keep working.
  s.clipboard_monitor = g_file_monitor_directory(
      parent, G_FILE_MONITOR_WATCH_MOVES, nullptr, nullptr);
  g_object_unref(parent);
  if (!s.clipboard_monitor) {
    g_object_unref(target);
    return;
  }
  s.clipboard_watch_file = target;
  g_file_monitor_set_rate_limit(s.clipboard_monitor, 100);
  g_signal_connect(s.clipboard_monitor, "changed",
      G_CALLBACK(+[](GFileMonitor *, GFile *file, GFile *other,
                     GFileMonitorEvent, gpointer data) {
        auto engine = IBUS_ENGINE(data);
        auto &s = state(engine);
        if (!s.clipboard_enabled || !s.clipboard_watch_file || !s.focused || s.blocked || !s.input_enabled)
          return;
        if ((!file || !g_file_equal(file, s.clipboard_watch_file)) &&
            (!other || !g_file_equal(other, s.clipboard_watch_file)))
          return;
        ++s.clipboard_generation;
        s.clipboard_loaded = false;
        s.clipboard_items_cache.clear();
        publish_mode(engine);
      }), engine);
  // A monitor may have been unavailable when the directory did not exist.
  // Reload after attaching to close that gap.
  ++s.clipboard_generation;
  s.clipboard_loaded = false;
  clipboard_schedule(engine);
}
void clipboard_complete(GObject *source, GAsyncResult *result, gpointer);
void clipboard_schedule(IBusEngine *engine) {
  auto &s = state(engine);
  if (!s.clipboard_enabled || s.clipboard_history_path.empty() || s.clipboard_loading || !s.focused ||
      s.blocked || !s.input_enabled || s.clipboard_loaded)
    return;
  s.clipboard_loading = true;
  auto task = g_task_new(G_OBJECT(engine), nullptr, clipboard_complete, nullptr);
  g_task_set_task_data(task,
                       new ClipboardTask{s.clipboard_history_path,
                                         s.clipboard_generation},
                       [](gpointer value) { delete static_cast<ClipboardTask *>(value); });
  g_task_run_in_thread(task, [](GTask *task, gpointer, gpointer data, GCancellable *) {
    const auto &request = *static_cast<ClipboardTask *>(data);
    g_task_return_pointer(task, new std::vector<std::string>(clipboard_items(request.path)),
                          [](gpointer value) {
                            delete static_cast<std::vector<std::string> *>(value);
                          });
  });
  g_object_unref(task);
}
std::string fullwidth_text(const std::string &text) {
  std::string result;
  for (unsigned char c : text) {
    if (c >= 0x21 && c <= 0x7e) {
      const uint32_t code = c + 0xfee0;
      result.push_back(static_cast<char>(0xe0 | (code >> 12)));
      result.push_back(static_cast<char>(0x80 | ((code >> 6) & 0x3f)));
      result.push_back(static_cast<char>(0x80 | (code & 0x3f)));
    } else if (c == ' ') {
      result.append("\xe3\x80\x80");
    } else {
      // Preserve complete UTF-8 sequences byte-for-byte.
      result.push_back(static_cast<char>(c));
    }
  }
  return result;
}
IBusOrientation candidate_orientation(const Json &preferences) {
  return preferences.value("candidate_layout", "vertical") == "horizontal"
             ? IBUS_ORIENTATION_HORIZONTAL
             : IBUS_ORIENTATION_VERTICAL;
}
std::string preedit_style(const Json &preferences) {
  const auto style = preferences.value("tsf_preedit_style", "raw");
  return style == "pinyin" || style == "empty" ? style : "raw";
}
// The mapping itself is shared with the Fcitx5 host; this keeps the pointer
// shape its existing callers use. A string_view over a literal is NUL
// terminated, so data() is a valid C string here.
const char *smart_punctuation_pair(char value) {
  const auto mark = msime::linux_host::chinese_punctuation_mark(value);
  return mark.empty() ? nullptr : mark.data();
}
// 英文模式下的中文标点按最近一次 View 报告的样式出字（`punctuation_marks`，host-api 已解析好 corner_when_traditional）。
msime::linux_host::PunctuationMarks view_punctuation_marks(const Json &view) {
  if (!view.is_object()) return {};
  const auto marks = view.value("punctuation_marks", Json::object());
  if (!marks.is_object()) return {};
  return msime::linux_host::punctuation_marks_from_view(
      marks.value("quotes", std::string{}), marks.value("brackets", std::string{}),
        marks.value("enumeration_comma_backslash", true), marks.value("enumeration_comma_slash", false),
        msime::linux_host::preserve_english_from_view(marks));
}
// 设成保留英文的键在中文标点下是普通字符：不补全、不跨过、不走成对标点那条路。
bool preserves_english_key(const Json &view, guint key) {
  return key <= 0x7f && view_punctuation_marks(view).preserves_english(static_cast<char>(key));
}
using msime::linux_host::normalize_punctuation_pair;
using msime::linux_host::paired_closing_from_text;
using msime::linux_host::PunctuationPairMode;
bool is_smart_punctuation_key(guint key) {
  return key <= 0x7f &&
         msime::linux_host::is_smart_punctuation_key(static_cast<char>(key));
}
bool is_ascii_alphanumeric(unsigned char value) {
  return (value >= '0' && value <= '9') ||
         (value >= 'A' && value <= 'Z') ||
         (value >= 'a' && value <= 'z');
}
std::size_t surrounding_byte_offset(const State &s, guint offset) {
  const auto *utf8 = s.surrounding_text.c_str();
  const auto *position = utf8;
  // IBus uses code points; QIBusInputContext forwards QString UTF-16 units.
  while (*position) {
    const guint units = s.surrounding_utf16 &&
                        g_utf8_get_char(position) > 0xffff ? 2 : 1;
    if (offset < units)
      break;
    offset -= units;
    position = g_utf8_next_char(position);
  }
  return static_cast<std::size_t>(position - utf8);
}
bool smart_punctuation_keeps_ascii_after(const State &s, unsigned char value) {
  if (value >= 0x80) return false;
  if (value >= '0' && value <= '9') return s.smart_punctuation_direct_digit;
  return is_ascii_alphanumeric(value) && s.smart_punctuation_direct_letter;
}
bool smart_punctuation_preceded_by_ascii_alphanumeric(const State &s) {
  // A highlighted candidate is the preceding text for punctuation finishing
  // an active composition. This mirrors the Windows TSF path, while IBus
  // surrounding text supplies the document character for a pure punctuation
  // input.
  if (s.view.is_object()) {
    const auto candidates = s.view.value("candidates", Json::array());
    if (candidates.is_array()) {
      for (const auto &candidate : candidates) {
        if (!candidate.is_object() || !candidate.value("highlighted", false))
          continue;
        const auto text = candidate.value("text", std::string{});
        if (text.empty())
          break;
        const auto last = static_cast<unsigned char>(text.back());
        return smart_punctuation_keeps_ascii_after(s, last);
      }
    }
  }
  if (!s.surrounding_valid) {
    if (s.smart_punctuation_passthrough) {
      return smart_punctuation_keeps_ascii_after(
          s, *s.smart_punctuation_passthrough);
    }
    if (!s.smart_punctuation_shadow_valid || s.smart_punctuation_shadow.empty())
      return false;
    const auto last = static_cast<unsigned char>(s.smart_punctuation_shadow.back());
    return smart_punctuation_keeps_ascii_after(s, last);
  }
  // 客户端尚未更新 surrounding（或重复发布提交前快照）时，暂以内存中最近一次由输入法上屏的末字节为准，同时遵守数字/字母直出开关。
  if (s.smart_punctuation_commit_last) {
    return smart_punctuation_keeps_ascii_after(s, *s.smart_punctuation_commit_last);
  }
  const auto &surrounding = s.surrounding_text;
  // A commit replaces the selection, so inspect the character before its start.
  const auto cursor = surrounding_byte_offset(
      s, std::min(s.surrounding_cursor, s.surrounding_anchor));
  if (cursor == 0)
    return s.smart_punctuation_passthrough &&
           smart_punctuation_keeps_ascii_after(s, *s.smart_punctuation_passthrough);
  const auto value = static_cast<unsigned char>(surrounding[cursor - 1]);
  // A UTF-8 continuation byte means the preceding code point is non-ASCII.
  if (is_ascii_alphanumeric(value))
    return smart_punctuation_keeps_ascii_after(s, value);
  return s.smart_punctuation_passthrough &&
         smart_punctuation_keeps_ascii_after(s, *s.smart_punctuation_passthrough);
}
bool smart_punctuation_repeat_matches_document(const State &s) {
  if (s.surrounding_valid && s.surrounding_cursor != s.surrounding_anchor)
    return false;
  auto previous = msime::linux_host::ascii_mark_text(s.last_smart_punctuation,
                                                     s.fullwidth);
  if (!s.surrounding_valid) {
    return s.smart_punctuation_shadow_valid &&
           s.smart_punctuation_shadow.size() >= previous.size() &&
           s.smart_punctuation_shadow.compare(
               s.smart_punctuation_shadow.size() - previous.size(), previous.size(), previous) == 0;
  }
  const auto cursor = surrounding_byte_offset(s, s.surrounding_cursor);
  return cursor >= previous.size() &&
         s.surrounding_text.compare(cursor - previous.size(), previous.size(),
                                    previous) == 0;
}
// The `count` code points standing in front of the caret, oldest first. A
// shorter result means the document starts there; std::nullopt means the caret
// is not a plain insertion point or the host published no usable text, which is
// not the same thing as "nothing precedes it".
std::optional<std::vector<std::string>> surrounding_preceding_characters(
    const State &s, std::size_t count) {
  if (!s.surrounding_valid || s.surrounding_cursor != s.surrounding_anchor)
    return std::nullopt;
  return msime::linux_host::preceding_characters_from_byte_offset(
      s.surrounding_text, surrounding_byte_offset(s, s.surrounding_cursor), count);
}
// 逻辑光标右侧的字符，计入 Wayland 下还排着没发出的方向键，与 Fcitx5 的 followingCharacter 一致。
std::optional<std::string> surrounding_following_character(const State &s) {
  if (!s.surrounding_valid || s.surrounding_cursor != s.surrounding_anchor)
    return std::nullopt;
  // 成对标点的右半都在 BMP 内，一个方向键在码位和 UTF-16 下都正好是一个单位。
  const long cursor = static_cast<long>(s.surrounding_cursor) +
                      s.pending_caret.net_offset(IBUS_Left);
  if (cursor < 0) return std::nullopt;
  const auto offset = surrounding_byte_offset(s, static_cast<guint>(cursor));
  if (offset >= s.surrounding_text.size())
    return std::string{};
  const auto *start = s.surrounding_text.c_str() + offset;
  const auto codepoint = g_utf8_get_char_validated(start, -1);
  if (codepoint == static_cast<gunichar>(-1) ||
      codepoint == static_cast<gunichar>(-2))
    return std::nullopt;
  const auto *end = g_utf8_next_char(start);
  return std::string(start, static_cast<std::size_t>(end - start));
}
// A Space right after a Chinese mark the user did not want takes that mark back
// to ASCII. It re-reads the document first for the reason the source's own fix
// records: the same mark usually stands in more than one place, and moving the
// caret inside a window is not a focus change, so the mark in front of the
// caret has to still be the one that was committed and has to still follow the
// character it followed. A successful rewrite consumes the Space.
bool convert_smart_punctuation_space(IBusEngine *engine) {
  auto &s = state(engine);
  const auto mark = std::move(s.space_convert_mark);
  const auto convert_key = s.space_convert_key;
  const auto expected_preceding = std::move(s.space_convert_preceding);
  s.space_convert_mark.clear();
  s.space_convert_key = 0;
  s.space_convert_preceding.clear();
  if (mark.empty() || !s.smart_punctuation ||
      !s.smart_punctuation_space_convert || !s.chinese_punctuation)
    return false;
  if (!s.view.value("editing_text", std::string{}).empty() ||
      !s.view.value("candidates", Json::array()).empty())
    return false;
  const auto replacement = msime::linux_host::space_conversion_ascii_text(
      mark, convert_key, view_punctuation_marks(s.view));
  if (replacement.empty())
    return false;
  const auto characters = surrounding_preceding_characters(s, 2);
  if (!characters || !msime::linux_host::space_conversion_matches_document(
                         mark, expected_preceding, *characters))
    return false;
  ibus_engine_delete_surrounding_text(engine, -1, 1);
  // The mark was replaced in the editor, not appended.
  if (!s.ai_context.empty()) {
    std::size_t last = s.ai_context.size() - 1;
    while (last > 0 &&
           (static_cast<unsigned char>(s.ai_context[last]) & 0xc0) == 0x80)
      --last;
    s.ai_context.erase(last);
  }
  s.erase_smart_punctuation_shadow_last();
  commit_text(engine, replacement);
  return true;
}
// 转发的方向键必须 press 和 release 成对发出。只发 press 会让客户端以为方向键一直按着，触发自动重复，光标一路冲到行首；Fcitx5 的 forwardCaret 同样成对发送。
void emit_paired_caret(IBusEngine *engine, guint keyval) {
  const guint keycode = msime::linux_host::paired_caret_keycode(keyval == IBUS_Left);
  ibus_engine_forward_key_event(engine, keyval, keycode, 0);
  ibus_engine_forward_key_event(engine, keyval, keycode, IBUS_RELEASE_MASK);
}
void forward_paired_caret(IBusEngine *engine, guint keyval, bool shift_held) {
  const msime::linux_host::PairedCaretForward policy{
      std::getenv("WAYLAND_DISPLAY") != nullptr, shift_held};
  if (policy.defer()) {
    state(engine).pending_caret.push(keyval);
    return;
  }
  emit_paired_caret(engine, keyval);
}
void flush_paired_caret(IBusEngine *engine) {
  const auto queued = state(engine).pending_caret.take();
  for (const guint keyval : queued)
    emit_paired_caret(engine, keyval);
}
bool try_skip_paired_closing(IBusEngine *engine, guint key, guint flags) {
  auto &s = state(engine);
  if (msime::linux_host::paired_punctuation_excluded_client(s.focused_client))
    return false;
  if (key > 0x7f) return false;
  std::uint32_t paired_modifiers = 0;
  if (flags & IBUS_CONTROL_MASK)
    paired_modifiers |= static_cast<std::uint32_t>(
        msime::linux_host::PairedPunctuationModifier::Control);
  if (flags & IBUS_MOD1_MASK)
    paired_modifiers |= static_cast<std::uint32_t>(
        msime::linux_host::PairedPunctuationModifier::Alt);
  if (flags & IBUS_MOD4_MASK)
    paired_modifiers |= static_cast<std::uint32_t>(
        msime::linux_host::PairedPunctuationModifier::Super);
  if (flags & IBUS_SUPER_MASK)
    paired_modifiers |= static_cast<std::uint32_t>(
        msime::linux_host::PairedPunctuationModifier::Super);
  if (flags & IBUS_META_MASK)
    paired_modifiers |= static_cast<std::uint32_t>(
        msime::linux_host::PairedPunctuationModifier::Meta);
  if (flags & IBUS_HYPER_MASK)
    paired_modifiers |= static_cast<std::uint32_t>(
        msime::linux_host::PairedPunctuationModifier::Hyper);
  if (flags & IBUS_MOD5_MASK)
    paired_modifiers |= static_cast<std::uint32_t>(
        msime::linux_host::PairedPunctuationModifier::Mod5);
  const bool japanese = msime::linux_host::japanese_punctuation(s.view);
  if (!japanese && preserves_english_key(s.view, key)) return false;
  const auto closing = msime::linux_host::paired_closing_for_key(
      static_cast<char>(key), s.fullwidth, s.paired_tracker,
      view_punctuation_marks(s.view).corner_quotes, japanese);
  if (!closing) return false;
  const auto following = surrounding_following_character(s);
  const bool modifiers_allowed =
      msime::linux_host::paired_closing_modifiers_allowed(paired_modifiers);
  if (!s.paired_tracker.consume(*closing, following.value_or(""),
                                following.has_value(), modifiers_allowed))
    return false;
  s.last_smart_punctuation = 0;
  s.last_smart_punctuation_time = 0;
  s.smart_punctuation_rejected = 0;
  // The paired mark is already in the document. Move over it without sending
  // the user's closing key through Engine, which would insert a duplicate.
  forward_paired_caret(engine, IBUS_Right, (flags & IBUS_SHIFT_MASK) != 0);
  return true;
}
constexpr gint64 kSmartPunctuationRepeatIntervalUs = 2 * G_USEC_PER_SEC;

struct OnlineTask {
  uint64_t session;
  uint64_t epoch;
  std::string query;
  std::string socket;
  std::string provider_query;
  uint8_t source;
  bool ai_cache_only = false;
};
struct TranslationTask {
  uint64_t session;
  uint64_t epoch;
  std::string query;
  std::string socket;
  std::string resources;
  std::string gloss_query;
  bool offline = false;
  Json local_translations = Json::array();
  // The offline glosses come from a non-English dictionary, which the user's own translator outranks: it is asked about every candidate and its answers replace the dictionary's (prefer_online_glosses).
  bool prefer_online = false;
  // 这是翻译查询 gloss_query（整页离线释义）的一次查询：只查离线词典，不连 provider，回答交给 Rust 时每条标 "gloss": true。
  bool gloss = false;
  // 「仅当前高亮」时主查询的缓存键（translation_answer_key）；整条查询做完且有回答时按它记下，高亮移回来时复用。
  std::string answer_key = {};
  // gloss_query 查完之后接着发的主查询。
  std::shared_ptr<TranslationTask> then = {};
  // 打开「显示读音」时，工作线程为这一份的回答查读音（CandidatePronunciation.h）：目标语言、补充目录（偏好目录下的 resource-packs），查到的 {文本: 读音} 写进 pronunciations，translation_complete 在主线程收下。
  bool pronounce = false;
  std::string target_language = {};
  std::string pronunciation_root = {};
  Json pronunciations = Json::object();
  msime::translation::EmbeddedState::Token local_cancel = {};
  // 不等停键就查的本机词典释义，做完由 local_gloss_complete 收下。
  bool immediate = false;
};
// prefer_online_glosses over the JSON translation lists the host API exchanges.
Json prefer_online_translations(const Json &glosses, const Json &online) {
  std::vector<std::pair<std::string, std::string>> merged, answers;
  const auto read = [](const Json &values, auto &into) {
    if (!values.is_array()) return;
    into.reserve(into.size() + values.size());
    for (const auto &item : values)
      if (item.is_object())
        into.emplace_back(item.value("text", std::string{}),
                          item.value("translation", std::string{}));
  };
  read(glosses, merged);
  read(online, answers);
  msime::linux_host::prefer_online_glosses(merged, answers);
  auto result = Json::array();
  for (const auto &[text, translation] : merged)
    result.push_back({{"text", text}, {"translation", translation}});
  return result;
}
bool apply(IBusEngine *engine, char *raw,
           PunctuationPairMode pair_mode = PunctuationPairMode::Unpaired,
           bool *pair_inserted = nullptr,
           std::optional<std::string> space_convert_preceding = std::nullopt,
           char space_convert_key = 0);
void render(IBusEngine *engine, const Json &view);
void exit_translation_candidates(IBusEngine *engine);
void render_translation_candidates(IBusEngine *engine);
void apply_live_preferences(IBusEngine *engine, Json snapshot);
// 悬浮工具栏和双拼键位图，定义在切换徽章之后；没有 X11 绘制的构建里都是空操作。
void sync_floating_toolbar(IBusEngine *engine, bool focus_entered = false);
void floating_toolbar_focus_in(IBusEngine *engine);
void floating_toolbar_focus_out(IBusEngine *engine);
void floating_toolbar_release(IBusEngine *engine);
void floating_toolbar_note_input(IBusEngine *engine);
void sync_shuangpin_keymap(IBusEngine *engine, const Json &view);
void hide_shuangpin_keymap();
void sync_session_preferences(IBusEngine *engine) {
  auto &s = state(engine);
  apply_live_preferences(engine, Json{
      {"format_version", 1},
      {"preferences", s.applied_preferences_snapshot.is_object()
                          ? s.applied_preferences_snapshot
                          : configured.at("preferences")}});
}
void clear_candidate_translations(IBusEngine *engine) {
  auto &s = state(engine);
  if (!s.session || !s.view.is_object())
    return;
  constexpr uint8_t empty[] = {'[', ']'};
  auto result = response(msime_client_apply_translations(
      s.session, s.view.value("generation", uint64_t{0}), empty, sizeof(empty)));
  s.view = result.at("view");
  s.translation_reset_pending = false;
  render(engine, s.view);
}
void translation_complete(GObject *source, GAsyncResult *result, gpointer);
bool translation_request_is_stale(IBusEngine *engine, const std::string &encoded) {
  try {
    const auto request = Json::parse(encoded);
    const auto generation = request.at("generation").get<uint64_t>();
    auto &s = state(engine);
    if (!s.session)
      return false;
    const auto current = response(msime_client_translation_query(s.session));
    return current.is_object() &&
           current.value("generation", generation) != generation;
  } catch (...) {
    return false;
  }
}
void start_translation_task(IBusEngine *engine, TranslationTask request) {
  auto *task_data = new TranslationTask(std::move(request));
  (task_data->immediate ? state(engine).gloss_loading : state(engine).translation_loading) = true;
  auto task = g_task_new(G_OBJECT(engine), nullptr, translation_complete, nullptr);
  g_task_set_task_data(task, task_data, [](gpointer value) { delete static_cast<TranslationTask *>(value); });
  g_task_run_in_thread(task, [](GTask *task, gpointer, gpointer data, GCancellable *) {
    auto &request = *static_cast<TranslationTask *>(data);
    auto *raw = request.local_cancel
        ? msime::linux_host::embedded_translation(Json::parse(request.query), request.local_cancel).release()
        : request.offline
        ? msime_client_candidate_gloss_request(
              reinterpret_cast<const uint8_t *>(request.gloss_query.data()), request.gloss_query.size(),
              reinterpret_cast<const uint8_t *>(request.resources.data()), request.resources.size())
        : msime_client_translation_provider_request(
              reinterpret_cast<const uint8_t *>(request.query.data()), request.query.size(),
              reinterpret_cast<const uint8_t *>(request.socket.data()), request.socket.size());
    // Persistence is display-data I/O and stays on this worker. View updates
    // still pass the session/epoch/generation checks in translation_complete.
    if (!request.offline && raw) {
      try {
        const auto query = Json::parse(request.query);
        const auto result = Json::parse(raw);
        const auto user_data = Json::parse(request.gloss_query).value("user_data", std::string{});
        if (query.value("target_language", std::string{}) == "en" &&
            result.value("ok", false) && !user_data.empty()) {
          const auto save = Json{{"target_language", "en"},
                                 {"translations", result.at("value").at("translations")}}.dump();
          msime::host_api::discard_string(msime_client_translation_gloss_save(
              reinterpret_cast<const uint8_t *>(save.data()), save.size(),
              reinterpret_cast<const uint8_t *>(user_data.data()), user_data.size()));
        }
      } catch (...) {}
    }
    // 读音表也是本机文件，同样在这个线程上读；只问这一段的回答，前一段的已经问过了。
    if (request.pronounce && raw) {
      try {
        const auto document = Json::parse(raw);
        if (document.value("ok", false) && document.at("value").is_object()) {
          const auto generation = Json::parse(request.query).at("generation").get<uint64_t>();
          request.pronunciations = msime::linux_host::lookup_translation_pronunciations(
              document.at("value").value("translations", Json::array()), {request.target_language}, generation,
              request.pronunciation_root, [&](const std::string &lookup) {
                try {
                  return response(msime_client_pronunciation_request(
                      reinterpret_cast<const uint8_t *>(lookup.data()), lookup.size(),
                      reinterpret_cast<const uint8_t *>(request.resources.data()), request.resources.size()));
                } catch (...) { return Json(); }
              });
        }
      } catch (...) {}
    }
    g_task_return_pointer(task, raw, [](gpointer value) { msime::host_api::discard_string(static_cast<char *>(value)); });
  });
  g_object_unref(task);
}
// 把一份翻译查询文档变成一次查询：目标语言是英语、或装了目标语言的离线词典时先查离线词典，候选词翻译开着、查询点名了服务时再把没查到的交给 provider。gloss 为真时这份是 gloss_query（整页离线释义）：走同一条路径，但不连 provider，回答标 "gloss": true。两样都用不上时没有这次查询。
std::optional<TranslationTask> translation_task(IBusEngine *engine, Json query, bool gloss) {
  auto &s = state(engine);
  if (!gloss && query.value("provider", std::string{}) == "local") {
    TranslationTask task{s.session, s.provider_epoch, query.dump(), {}, {}, "{}"};
    task.local_cancel = s.embedded_translation.begin(std::to_string(query.at("generation").get<uint64_t>()));
    task.answer_key = msime::linux_host::translation_answer_key(query);
    return task;
  }
  const bool online_translation = !gloss && s.candidate_translations &&
      !s.translation_provider_socket.empty() &&
      msime::linux_host::translation_query_reaches_service(query);
  const auto &target = s.translation_target_language;
  const auto installed = query.value("offline_gloss_languages", Json::array());
  const bool dictionary = target != "en" && installed.is_array() &&
      std::find(installed.begin(), installed.end(), target) != installed.end();
  const bool offline_gloss = target == "en" || dictionary;
  if (!offline_gloss && !online_translation) return std::nullopt;
  query["target_language"] = target;
  // 离线词典查询里的候选和 provider 收到的文字都取自这份查询：「仅当前高亮」时主查询只有高亮那一个候选，不能换成视图的整页。socket 协议只收候选文字（与 Host API 的 TranslationQuery 一致），丢掉来源之前先按每个候选自己的来源剔除只展示原文的行（CandidateTranslationScope.h）。
  auto lookup = Json{{"generation", query.at("generation")},
                     {"user_data", configured.value("user_data", std::string{})},
                     {"candidates", msime::linux_host::translation_lookup_candidates(query.at("candidates"))}};
  if (dictionary) lookup["target_language"] = target;
  query["candidates"] = msime::linux_host::translation_provider_texts(query.at("candidates"));
  TranslationTask task{s.session, s.provider_epoch, query.dump(),
                       online_translation ? s.translation_provider_socket : std::string{},
                       configured.value("resources", std::string{}), lookup.dump(), offline_gloss,
                       Json::array(), dictionary};
  task.gloss = gloss;
  task.pronounce = s.candidate_pronunciation;
  task.target_language = target;
  task.pronunciation_root = msime::linux_host::pronunciation_supplementary_root(
      configured.value("preferences_directory", std::string{}));
  if (!gloss) task.answer_key = msime::linux_host::translation_answer_key(std::move(query));
  return task;
}
void translation_dispatch(IBusEngine *engine) {
  auto &s = state(engine);
  const auto local_mode = s.view.value("local_mode", std::string("none"));
  // Either switch can reach an offline gloss: English, or an installed non-English dictionary, which only the query below can name. The command mode may hold /fy, whose query is asked for whatever they say.
  if (!(s.candidate_english_gloss || s.candidate_translations || local_mode == "command") ||
      s.translation_loading || !s.session ||
      !s.focused || s.blocked || !s.input_enabled || s.private_input ||
      !s.view.value("candidates", Json::array()).size())
    return;
  try {
    auto query = response(msime_client_translation_query(s.session));
    if (query.is_null() || !query.is_object()) return;
    // /fy asks the selected service alone, in the query's own target language, and answers with a row rather than a gloss (CandidateTranslationPolicy.h): no offline dictionary, no other service, no gloss cache.
    if (msime::linux_host::command_translation_query(local_mode,
                                                     query.value("sentence", false))) {
      if (query.value("provider", std::string{}) == "local") {
        if (query.dump() == s.translation_dispatched_query) return;
        s.translation_dispatched_query = query.dump();
        if (auto task = translation_task(engine, query, false)) start_translation_task(engine, std::move(*task));
        return;
      }
      if (s.translation_provider_socket.empty()) return;
      auto texts = Json::array();
      for (const auto &candidate : query.at("candidates"))
        texts.push_back(candidate.at("text"));
      query["candidates"] = std::move(texts);
      const auto encoded = query.dump();
      if (encoded == s.translation_dispatched_query) return;
      s.translation_dispatched_query = encoded;
      start_translation_task(engine, TranslationTask{
          s.session, s.provider_epoch, encoded, s.translation_provider_socket,
          configured.value("resources", std::string{}),
          Json{{"generation", query.at("generation")}, {"candidates", Json::array()}}.dump(),
          false, Json::array(), false});
      return;
    }
    if (!(s.candidate_english_gloss || s.candidate_translations)) return;
    // 「仅当前高亮」：主查询只有高亮那一个候选，带着所选的服务；gloss_query 是整页的离线释义，不带服务（CandidateTranslationScope.h）。范围是「全部」时没有 gloss_query，主查询就是原来的整份查询。
    const auto generation = query.at("generation").get<uint64_t>();
    auto parts = msime::linux_host::split_translation_query(std::move(query));
    std::optional<TranslationTask> primary, gloss;
    if (parts.main.is_object()) primary = translation_task(engine, std::move(parts.main), false);
    if (parts.gloss.is_object()) gloss = translation_task(engine, std::move(parts.gloss), true);
    if (!primary && !gloss) return;
    const auto encoded = primary ? primary->query : gloss->query;
    // Applying a gloss redraws the same generation. Do not start another
    // provider request until the query or provider configuration changes.
    if (encoded == s.translation_dispatched_query) return;
    s.translation_dispatched_query = encoded;
    if (primary && !s.translation_scope_highlighted) primary->answer_key.clear();
    // 高亮移回一个问过的候选：代次推进了，查询的其余部分不变，记下的回答直接交给 Rust，不再问 provider。
    if (primary && !primary->answer_key.empty()) {
      if (const auto *answers = s.translation_answers.find(primary->answer_key)) {
        const auto cached = answers->dump();
        auto applied = response(msime_client_apply_translations(
            s.session, generation, reinterpret_cast<const uint8_t *>(cached.data()), cached.size()));
        s.view = applied.at("view");
        render(engine, s.view);
        primary.reset();
      }
    }
    // 整页离线释义先查（只读本机词典，很快），查完再接着发主查询。
    if (gloss) {
      if (primary) gloss->then = std::make_shared<TranslationTask>(std::move(*primary));
      start_translation_task(engine, std::move(*gloss));
    } else if (primary) {
      start_translation_task(engine, std::move(*primary));
    }
  } catch (...) { s.translation_loading = false; }
}

// Translate only after an explicit menu action. Candidate glosses retain
// their normal 40-character bound; this separate single-item request keeps a
// long composition off the network path while the user is typing.
void translate_sentence(IBusEngine *engine) {
  constexpr size_t kMaxSentenceChars = 512;
  auto &s = state(engine);
  if (s.translation_loading || !s.session || !s.focused || s.blocked ||
      !s.input_enabled || s.private_input)
    return;
  try {
    auto query = response(msime_client_translation_query(s.session));
    const auto candidates = s.view.value("candidates", Json::array());
    if (!query.is_object() || !candidates.is_array() || candidates.empty())
      return;
    const Json *selected = &candidates.front();
    for (const auto &candidate : candidates)
      if (candidate.value("highlighted", false)) { selected = &candidate; break; }
    const auto text = selected->value("text", std::string{});
    if (text.empty() || msime::linux_host::utf8_scalar_count(text) > kMaxSentenceChars)
      return;
    if (query.value("provider", std::string{}) == "local") {
      query["sentence"] = true;
      query["candidates"] = Json::array({Json{{"text", text}}});
      query.erase("gloss_query");
      s.sentence_translation_generation = query.at("generation").get<uint64_t>();
      if (auto task = translation_task(engine, query, false)) start_translation_task(engine, std::move(*task));
      return;
    }
    if (s.translation_provider_socket.empty()) return;
    query["sentence"] = true;
    query["target_language"] = s.translation_target_language;
    query["candidates"] = Json::array({text});
    // 整句翻译只发这一句；「仅当前高亮」时查询带着的整页离线释义不跟着发给 provider。
    query.erase("gloss_query");
    const auto encoded = query.dump();
    s.sentence_translation_generation = query.at("generation").get<uint64_t>();
    const auto source = selected->value("source", uint8_t{0});
    const auto gloss_query = Json{
        {"generation", query.at("generation")},
        {"user_data", configured.value("user_data", std::string{})},
        {"candidates", Json::array({Json{{"text", text}, {"source", source}}})}}
                                 .dump();
    start_translation_task(engine, TranslationTask{
        s.session, s.provider_epoch, encoded, s.translation_provider_socket,
        configured.value("resources", std::string{}), gloss_query,
        false, Json::array(), false});
  } catch (...) { s.translation_loading = false; }
}
// 新的一页先查本机词典并画出释义，不等下面的 500 ms，也不等上一页还没答完的翻译服务；要问的服务仍由 translation_dispatch 发。
void local_gloss_dispatch(IBusEngine *engine) {
  auto &s = state(engine);
  if (s.gloss_loading) return;
  try {
    auto query = response(msime_client_translation_query(s.session));
    if (!query.is_object()) return;
    auto encoded = query.dump();
    if (encoded == s.gloss_dispatched_query) return;
    s.gloss_dispatched_query = std::move(encoded);
    auto local = msime::linux_host::local_gloss_query(std::move(query));
    if (!local) return;
    auto task = translation_task(engine, std::move(local->query), local->gloss);
    if (!task || !task->offline) return;
    task->immediate = true;
    start_translation_task(engine, std::move(*task));
  } catch (...) { s.gloss_loading = false; }
}
// Match the Windows translation worker's 500ms idle window. Only copy
// the current Engine query when dispatching, never at the first keystroke.
/// How long the composition has to stand still before the larger model ranks it.
///
/// Shorter than the 500ms the cloud and translation paths wait, because this one is local and its
/// result changes what the user is looking at rather than annotating it. Long enough that it does
/// not fire between the keystrokes of ordinary typing, which is what keeps the 24M model off the
/// keystroke path where it measures p95 153ms against a 16ms frame.
constexpr guint kSettledRerankDelayMs = 150;

/// Re-rank the visible candidates with the settled model once typing stops.
///
/// Every keystroke reschedules, so the pass only runs when the user actually pauses. The runtime
/// reports whether the order moved and the window is only redrawn when it did: repainting an
/// identical candidate list on every pause is a flicker with no explanation behind it.
///
/// Inert unless a settled model was installed — `msime_client_rerank_settled` answers `moved:
/// false` immediately when none is attached, which is every installation that ships one model.
void settled_rerank_schedule(IBusEngine *engine) {
  auto &s = state(engine);
  if (s.settled_rerank_source) {
    const auto source = s.settled_rerank_source;
    s.settled_rerank_source = 0;
    g_source_remove(source);
  }
  if (!s.session || !s.focused || s.blocked || !s.input_enabled ||
      s.view.value("candidates", Json::array()).empty())
    return;
  s.settled_rerank_source = g_timeout_add_full(
      G_PRIORITY_DEFAULT, kSettledRerankDelayMs,
      [](gpointer data) -> gboolean {
        auto *engine = IBUS_ENGINE(data);
        auto &s = state(engine);
        s.settled_rerank_source = 0;
        if (!s.session) return G_SOURCE_REMOVE;
        try {
          const auto applied = response(msime_client_rerank_settled(s.session));
          if (applied.value("moved", false) && applied.contains("view")) {
            s.view = applied.at("view");
            render(engine, s.view);
          }
        } catch (...) {
        }
        return G_SOURCE_REMOVE;
      },
      g_object_ref(engine), [](gpointer data) { g_object_unref(data); });
}

void translation_schedule(IBusEngine *engine) {
  auto &s = state(engine);
  s.embedded_translation.observe(std::to_string(s.view.value("generation", uint64_t{0})));
  if (s.translation_delay_source) {
    const auto source = s.translation_delay_source;
    s.translation_delay_source = 0;
    g_source_remove(source);
  }
  // The same switches reach every gloss, offline or online; translation_dispatch decides which applies once it has the query. The command mode may hold /fy, which does not depend on them.
  if (!(s.candidate_english_gloss || s.candidate_translations ||
        s.view.value("local_mode", std::string("none")) == "command") ||
      !s.session || !s.focused || s.blocked || !s.input_enabled || s.private_input ||
      s.view.value("candidates", Json::array()).empty())
    return;
  local_gloss_dispatch(engine);
  s.translation_delay_source = g_timeout_add_full(
      G_PRIORITY_DEFAULT, 500,
      [](gpointer data) -> gboolean {
        auto *engine = IBUS_ENGINE(data);
        state(engine).translation_delay_source = 0;
        translation_dispatch(engine);
        return G_SOURCE_REMOVE;
      },
      g_object_ref(engine), [](gpointer data) { g_object_unref(data); });
}
void online_complete(GObject *source, GAsyncResult *result, gpointer);
bool online_request_is_stale(IBusEngine *engine, const std::string &encoded) {
  try {
    const auto request = Json::parse(encoded);
    const auto generation = request.at("generation").get<uint64_t>();
    auto &s = state(engine);
    if (!s.session)
      return false;
    const auto current = response(msime_client_online_query(s.session));
    return current.is_object() &&
           current.value("generation", generation) != generation;
  } catch (...) {
    return false;
  }
}
// 这次组字不会向 AI 发问，或发问落空（失败、空回答、被拒）时告诉 Host API（#6888）。共享内核已经不放 AI 占位行，这个调用答 applied:false、不改候选列表；调用和接口留着不变；答 applied:false 时什么都不画。
void resolve_ai_seat(IBusEngine *engine, const std::string &query) {
  auto &s = state(engine);
  if (!s.session || query.empty())
    return;
  try {
    auto resolved = response(msime_client_resolve_online_candidates(
        s.session, reinterpret_cast<const uint8_t *>(query.data()), query.size(), 1));
    if (!resolved.value("applied", false))
      return;
    s.view = resolved.at("view");
    render(engine, s.view);
  } catch (...) {}
}
// 不会向 AI 发问的状态（没有在线服务、私密输入框）下，直接告诉 Host API 当前组字没有 AI 回答。
void resolve_ai_seat_without_provider(IBusEngine *engine) {
  auto &s = state(engine);
  if (!s.session || !s.focused || s.blocked || !s.input_enabled)
    return;
  try {
    const auto query = response(msime_client_online_query(s.session));
    if (!query.is_object() || !query.value("ai_eligible", false))
      return;
    const auto ai = query.value("ai_assistant", Json());
    if (ai.is_object() && ai.value("enabled", false))
      resolve_ai_seat(engine, query.dump());
  } catch (...) {}
}
// Send one source's provider request. The AI source is sent twice per input change: a cache-only probe at once, then the network request after its own idle delay.
void online_dispatch(IBusEngine *engine, uint8_t only_source, bool ai_cache_only = false) {
  auto &s = state(engine);
  // Private and no-spellcheck fields stay offline, matching Fcitx5 privateInput().
  if (s.online_provider_socket.empty() || !s.session ||
      !s.focused || s.blocked || !s.input_enabled || s.private_input)
    return;
  try {
    auto query = response(msime_client_online_query(s.session));
    if (query.is_object()) {
      query["cloud_candidates"] = s.cloud_candidates;
      if (s.applied_preferences_snapshot.is_object()) {
        const auto desired = s.applied_preferences_snapshot.value("ai_assistant", Json::object());
        const auto current = query.value("ai_assistant", Json::object());
        bool matches = desired.value("enabled", false) && current.value("enabled", false);
        // 引擎可能等组字结束才应用偏好，不能再用已被替换的 AI 设置发出请求。
        // 不比较 candidate_limit：Linux 的候选数量由 host-api 固定（client-core 的 `HostPlatform::fixed_ai_candidate_limit`），查询里永远是固定值，而 desired 是文档里存的原值，存的不是 3 时两边永远不等，AI 请求就再也发不出去。推迟应用的偏好改动也改不了这个固定值，没有什么要防。
        for (const auto *key : {"provider", "model", "endpoint",
                                "prompt_id", "prompt_custom_1",
                                "prompt_custom_2", "prompt_custom_3"}) {
          if (desired.contains(key) &&
              (!current.contains(key) || desired.at(key) != current.at(key)))
            matches = false;
        }
        if (!matches) {
          // Eligibility is part of Engine's response identity. Remove the
          // provider configuration rather than changing that identity.
          query.erase("ai_assistant");
        }
      }
    }
    if (!query.is_object()) return;
    const auto ai = query.value("ai_assistant", Json::object());
    const bool ai_requested = query.value("ai_eligible", false) &&
                              ai.is_object() && ai.value("enabled", false);
    if (!(s.cloud_candidates && query.value("cloud_eligible", false)) && !ai_requested)
      return;
    // The runtime puts its own commit history in every query; never let it leave a private field.
    if (s.private_input)
      query.erase("ai_context");
    else if (ai_requested)
      query["ai_context"] = s.ai_context;
    const auto encoded = query.dump();
    // Keep the original Engine identity for application, while each transport
    // request enables only one source. Fast cloud results need not wait for AI.
    std::vector<std::unique_ptr<OnlineTask>> requests;
    requests.reserve(2);
    for (uint8_t source = 0; source < 2; ++source) {
      if (source != only_source) continue;
      // Each source has one in-flight request and its own duplicate guard. A pending AI result must not delay cloud for a newer composition.
      if (s.online_loading[source] || encoded == s.online_dispatched_query[source]) continue;
      if (source == 0 && !(s.cloud_candidates && query.value("cloud_eligible", false))) continue;
      if (source == 1 && !ai_requested) continue;
      auto provider_query = query;
      if (source == 0) {
        provider_query.erase("ai_assistant");
        provider_query.erase("ai_context");
      } else {
        provider_query["cloud_candidates"] = false;
        if (ai_cache_only) provider_query["ai_cache_only"] = true;
      }
      requests.push_back(std::make_unique<OnlineTask>(OnlineTask{
          s.session, s.provider_epoch, encoded, s.online_provider_socket,
          provider_query.dump(), source, ai_cache_only}));
    }
    for (auto &request : requests) {
      s.online_dispatched_query[request->source] = encoded;
      s.online_loading[request->source] = true;
      auto task = g_task_new(G_OBJECT(engine), nullptr, online_complete, nullptr);
      g_task_set_task_data(task, request.release(), [](gpointer value) {
        delete static_cast<OnlineTask *>(value);
      });
      g_task_run_in_thread(task, [](GTask *task, gpointer, gpointer data, GCancellable *) {
        auto &request = *static_cast<OnlineTask *>(data);
        auto *raw = msime_client_online_provider_request(
            reinterpret_cast<const uint8_t *>(request.provider_query.data()), request.provider_query.size(),
            reinterpret_cast<const uint8_t *>(request.socket.data()), request.socket.size());
        g_task_return_pointer(task, raw, [](gpointer value) {
          msime::host_api::discard_string(static_cast<char *>(value));
        });
      });
      g_object_unref(task);
    }
  } catch (...) {}
}
// Match Windows cloud_ime's 500ms and ai_assistant's 650ms idle delays without sleeping on the IBus input thread. Read the latest Engine query only when a timer fires.
constexpr guint kCloudIdleDelayMs = 500;
constexpr guint kAiIdleDelayMs = 650;
void online_schedule(IBusEngine *engine) {
  auto &s = state(engine);
  for (auto *pending : {&s.online_delay_source, &s.ai_delay_source}) {
    if (*pending) {
      const auto source = *pending;
      *pending = 0;
      g_source_remove(source);
    }
  }
  if (s.online_provider_socket.empty() || !s.session || !s.focused ||
      s.blocked || !s.input_enabled || s.private_input) {
    resolve_ai_seat_without_provider(engine);
    return;
  }
  s.online_delay_source = g_timeout_add_full(
      G_PRIORITY_DEFAULT, kCloudIdleDelayMs,
      [](gpointer data) -> gboolean {
        auto *engine = IBUS_ENGINE(data);
        state(engine).online_delay_source = 0;
        online_dispatch(engine, 0);
        return G_SOURCE_REMOVE;
      },
      g_object_ref(engine), [](gpointer data) { g_object_unref(data); });
  s.ai_delay_source = g_timeout_add_full(
      G_PRIORITY_DEFAULT, kAiIdleDelayMs,
      [](gpointer data) -> gboolean {
        auto *engine = IBUS_ENGINE(data);
        state(engine).ai_delay_source = 0;
        online_dispatch(engine, 1);
        return G_SOURCE_REMOVE;
      },
      g_object_ref(engine), [](gpointer data) { g_object_unref(data); });
  // Windows AiAssistant shows a cached answer without waiting for the idle delay. The probe never reaches the network, so it needs no debounce.
  online_dispatch(engine, 1, true);
}
void local_gloss_complete(IBusEngine *engine, const TranslationTask &request, const char *raw) {
  auto &s = state(engine);
  s.gloss_loading = false;
  if (!s.focused || s.blocked || !s.input_enabled || s.private_input) return;
  // 查的时候又打了字：这一页的作废，接着查现在这一页。
  if (translation_request_is_stale(engine, request.query)) {
    local_gloss_dispatch(engine);
    return;
  }
  if (!raw) return;
  try {
    const auto generation = Json::parse(request.query).at("generation").get<uint64_t>();
    // 问服务的那条已经开始查同一页，它自己先查词典；晚到的这一份不能盖掉服务的译文。
    if (!s.translation_dispatched_query.empty() &&
        Json::parse(s.translation_dispatched_query).value("generation", uint64_t{0}) == generation)
      return;
    const auto document = Json::parse(raw);
    if (!document.value("ok", false)) return;
    const auto translations = document.at("value").value("translations", Json::array());
    if (!translations.is_array() || translations.empty()) return;
    if (s.candidate_pronunciation) s.pronunciations.store(request.pronunciations);
    const auto encoded =
        (request.gloss ? msime::linux_host::mark_gloss_answers(translations) : translations).dump();
    auto applied = response(msime_client_apply_translations(
        s.session, generation, reinterpret_cast<const uint8_t *>(encoded.data()), encoded.size()));
    s.view = applied.at("view");
    render(engine, s.view);
  } catch (...) {}
}
void translation_complete(GObject *source, GAsyncResult *result, gpointer) {
  auto *self = reinterpret_cast<MsimeIbusEngine *>(source);
  if (!self->state) {
    msime::host_api::discard_string(static_cast<char *>(
        g_task_propagate_pointer(G_TASK(result), nullptr)));
    return;
  }
  auto engine = IBUS_ENGINE(source);
  auto &s = state(engine);
  auto raw = msime::host_api::own_string(
      static_cast<char *>(g_task_propagate_pointer(G_TASK(result), nullptr)));
  const auto *request = static_cast<const TranslationTask *>(
      g_task_get_task_data(G_TASK(result)));
  if (!request || request->session != s.session || request->epoch != s.provider_epoch)
    return;
  if (request->immediate) {
    local_gloss_complete(engine, *request, raw.get());
    return;
  }
  s.translation_loading = false;
  if (!s.session || !s.focused || s.blocked || !s.input_enabled)
    return;
  if (translation_request_is_stale(engine, request->query)) {
    translation_schedule(engine);
    settled_rerank_schedule(engine);
    return;
  }
  auto translations = request->local_translations;
  bool provider_response_valid = false;
  bool provider_answered = false;
  if (raw) {
    try {
      const auto document = Json::parse(raw.get());
      if (document.value("ok", false)) {
        const auto &value = document.at("value");
        if (value.is_object() && value.at("translations").is_array()) {
          const auto &remote = value.at("translations");
          provider_response_valid = true;
          provider_answered = !remote.empty();
          if (request->prefer_online && !request->offline)
            translations = prefer_online_translations(translations, remote);
          else
            for (const auto &item : remote)
              translations.push_back(item);
        }
      }
    } catch (...) {}
  }
  try {
    auto query = Json::parse(request->query);
    if (msime::linux_host::should_retry_translation_after_provider(
            !request->offline, provider_response_valid, provider_answered) &&
        s.translation_dispatched_query == request->query)
      s.translation_dispatched_query.clear();
    const auto generation = query.at("generation").get<uint64_t>();
    if (s.candidate_pronunciation) s.pronunciations.store(request->pronunciations);
    if (!translations.empty()) {
      // gloss_query 的回答是整页的离线释义，标上 "gloss": true，「仅当前高亮」时 Rust 照旧画在每一行。
      const auto encoded =
          (request->gloss ? msime::linux_host::mark_gloss_answers(translations) : translations).dump();
      auto applied = response(msime_client_apply_translations(
          s.session, generation, reinterpret_cast<const uint8_t *>(encoded.data()), encoded.size()));
      s.view = applied.at("view");
    }
    render(engine, s.view);
    // Publish local hits before starting network work, and only send misses; a non-English dictionary's hits are asked about again, since the provider outranks it.
    if (request->offline && !request->socket.empty()) {
      auto missing = Json::array();
      for (const auto &text : query.at("candidates")) {
        const bool found = !request->prefer_online &&
            std::any_of(translations.begin(), translations.end(),
                        [&](const Json &item) { return item.at("text") == text; });
        if (!found) missing.push_back(text);
      }
      if (!missing.empty()) {
        query["candidates"] = std::move(missing);
        auto next = *request;
        next.query = query.dump();
        next.offline = false;
        next.local_translations = std::move(translations);
        start_translation_task(engine, std::move(next));
        return;
      }
    }
    // 这一份查完了。「仅当前高亮」时记下主查询的回答，高亮移回来时复用；provider 没答上来的不记，下一次照常重试。
    if (!request->answer_key.empty() && (request->offline || provider_answered))
      s.translation_answers.store(request->answer_key, translations);
    // gloss_query 查完，接着发主查询。
    if (request->then) start_translation_task(engine, TranslationTask(*request->then));
  } catch (...) {}
}
void online_complete(GObject *source, GAsyncResult *result, gpointer) {
  auto *self = reinterpret_cast<MsimeIbusEngine *>(source);
  if (!self->state) {
    msime::host_api::discard_string(static_cast<char *>(
        g_task_propagate_pointer(G_TASK(result), nullptr)));
    return;
  }
  auto engine = IBUS_ENGINE(source);
  auto &s = state(engine);
  auto raw = msime::host_api::own_string(
      static_cast<char *>(g_task_propagate_pointer(G_TASK(result), nullptr)));
  const auto *request = static_cast<const OnlineTask *>(
      g_task_get_task_data(G_TASK(result)));
  if (!request || request->source >= s.online_loading.size() ||
      request->session != s.session || request->epoch != s.provider_epoch)
    return;
  s.online_loading[request->source] = false;
  if (!s.session || !s.focused || s.blocked || !s.input_enabled)
    return;
  const auto retry_empty_ai = [&] {
    if (request->source == 1 &&
        s.online_dispatched_query[1] == request->query) {
      s.online_dispatched_query[1].clear();
      // A missed cache probe hands over to the network request. If the AI idle timer fired while the probe was still in flight, that request was skipped, so send it now.
      if (request->ai_cache_only && !s.ai_delay_source)
        online_dispatch(engine, 1);
    }
  };
  if (online_request_is_stale(engine, request->query)) {
    online_schedule(engine);
    return;
  }
  // 网络请求（不是只查缓存的探测）落空：除了留着下次重试，还告诉 Host API 这次没有回答。
  const auto empty_ai = [&] {
    retry_empty_ai();
    if (request->source == 1 && !request->ai_cache_only)
      resolve_ai_seat(engine, request->query);
  };
  if (!raw) {
    empty_ai();
    return;
  }
  try {
    const auto document = Json::parse(raw.get());
    if (!document.value("ok", false)) {
      empty_ai();
      return;
    }
    const auto value = document.at("value");
    if (!value.is_object()) {
      empty_ai();
      return;
    }
    const auto candidates = value.value("candidates", Json());
    if (!candidates.is_array() || candidates.size() > 11) {
      empty_ai();
      return;
    }
    Json groups[2] = {Json::array(), Json::array()};
    for (const auto &item : candidates) {
      const auto candidate = item.value("text", std::string{});
      const auto source = item.value("source", 255);
      if (candidate.empty() || source != request->source ||
          (!s.cloud_candidates && source == 0)) continue;
      groups[source].push_back(candidate);
    }
    if (groups[request->source].empty()) {
      empty_ai();
      return;
    }
    bool ai_applied = false;
    for (uint8_t source = 0; source < 2; ++source) {
      if (groups[source].empty()) continue;
      const auto encoded = groups[source].dump();
      auto applied = response(msime_client_apply_online_candidates(
          s.session, reinterpret_cast<const uint8_t *>(request->query.data()), request->query.size(),
          reinterpret_cast<const uint8_t *>(encoded.data()), encoded.size(), source));
      s.view = applied.at("view");
      if (source == 1) {
        if (applied.value("applied", false))
          ai_applied = true;
        else
          empty_ai();
      }
    }
    render(engine, s.view);
    // AI insertion changes the visible candidate generation just like cloud
    // insertion. Refresh translations immediately for the AI path so the new
    // row and its neighbours are not left unannotated during the idle delay.
    // Cloud-only updates retain the normal 500ms debounce.
    if (ai_applied)
      translation_dispatch(engine);
    else
      translation_schedule(engine);
    settled_rerank_schedule(engine);
  } catch (...) {}
}
} // namespace

G_DEFINE_TYPE(MsimeIbusEngine, msime_ibus_engine, IBUS_TYPE_ENGINE)

namespace {
State &state(IBusEngine *engine) {
  return *reinterpret_cast<MsimeIbusEngine *>(engine)->state;
}
void clipboard_complete(GObject *source, GAsyncResult *result, gpointer) {
  auto self = reinterpret_cast<MsimeIbusEngine *>(source);
  if (!self->state)
    return;
  auto &s = *self->state;
  s.clipboard_loading = false;
  auto request = static_cast<ClipboardTask *>(
      g_task_get_task_data(G_TASK(result)));
  // Always propagate the task result, including stale completions, so its
  // destroy notifier releases the worker allocation.
  auto *items = static_cast<std::vector<std::string> *>(
      g_task_propagate_pointer(G_TASK(result), nullptr));
  if (!s.clipboard_enabled || request->generation != s.clipboard_generation || !s.focused || s.blocked ||
      request->path != s.clipboard_history_path) {
    delete items;
    clipboard_schedule(IBUS_ENGINE(source));
    return;
  }
  if (!items)
    return;
  ++s.clipboard_generation;
  s.clipboard_items_cache = std::move(*items);
  s.clipboard_loaded = true;
  delete items;
  publish_mode(IBUS_ENGINE(source));
}
// 这一行候选此刻在面板上显示的释义，条件和 render 里画释义的那段相同；不显示时为空。「加入生词本」只收用户看得见的释义。
std::string displayed_candidate_gloss(const State &s, const Json &candidate) {
  const bool shown = s.candidate_translations ||
                     (s.candidate_english_gloss && s.translation_target_language == "en") ||
                     candidate.value("id", Json::object()).value("generation", uint64_t{0}) ==
                         s.sentence_translation_generation;
  if (!shown || s.translation_reset_pending || !candidate.contains("translation") ||
      !candidate.at("translation").is_string())
    return {};
  auto translation = candidate.at("translation").get<std::string>();
  return translation.size() <= 4096 ? translation : std::string{};
}
std::string candidate_action_name(const char *action, const Json &id) {
  // 与 GNOME Shell 扩展共用同一份编码（CandidateActionName.h），保证扩展回传的
  // action_name 能被这里的 property_activate 分支按身份核对并分发。
  return msime::linux_host::candidate_action_name(
      action, id.at("session").get<uint64_t>(), id.at("generation").get<uint64_t>(),
      id.at("index").get<size_t>());
}
std::string nine_key_spelling_action_name(uint64_t session, uint64_t generation,
                                          size_t index) {
  return "NineKeySpelling/" + std::to_string(session) + "/" +
         std::to_string(generation) + "/" + std::to_string(index);
}
IBusProperty *nine_key_spellings(IBusEngine *engine) {
  const auto &s = state(engine);
  auto menu = ibus_prop_list_new();
  const auto spellings = s.rendered_view.is_object()
                             ? s.rendered_view.value("nine_key_spellings", Json::array())
                             : Json::array();
  const bool available = s.session && s.focused && !s.blocked && s.input_enabled &&
                         s.rendered_session == s.session && s.rendered_view.is_object() &&
                         s.rendered_view.value("nine_key", false) && spellings.is_array();
  bool has_items = false;
  if (available) {
    const auto generation = s.rendered_view.value("generation", uint64_t{0});
    for (size_t index = 0; index < spellings.size(); ++index) {
      if (!spellings.at(index).is_string())
        continue;
      auto spelling = spellings.at(index).get<std::string>();
      if (spelling.empty() || spelling.size() > 64)
        continue;
      const auto name = nine_key_spelling_action_name(s.session, generation, index);
      const auto label = std::to_string(index + 1) + ". " + spelling;
      ibus_prop_list_append(menu, ibus_property_new(
          name.c_str(), PROP_TYPE_NORMAL, ibus_text_new_from_string(label.c_str()),
          "", ibus_text_new_from_static_string("选择九键拼音"), TRUE, TRUE,
          PROP_STATE_UNCHECKED, nullptr));
      has_items = true;
    }
  }
  const bool enabled = available && has_items;
  return ibus_property_new(
      "NineKeySpellings", PROP_TYPE_MENU,
      ibus_text_new_from_static_string("九键拼音"), "",
      ibus_text_new_from_static_string("选择九键数字对应的拼音"), enabled, TRUE,
      PROP_STATE_UNCHECKED, menu);
}
IBusProperty *candidate_actions(IBusEngine *engine) {
  const auto &s = state(engine);
  auto items = ibus_prop_list_new();
  // Candidate actions must describe the same page that was last handed to
  // IBus. The live Engine view can advance before the panel redraws (and is
  // retained while voice owns the preedit), so reading it here can bind a
  // menu action to an invisible or newer candidate.
  const auto candidates = s.rendered_candidates.is_array()
                              ? s.rendered_candidates
                              : Json::array();
  const auto scheme = s.rendered_scheme;
  const bool actions_available = s.focused && !s.blocked && s.input_enabled &&
                                 s.session && s.rendered_session == s.session;
  bool editable_candidates = false;
  for (size_t index = 0; index < candidates.size(); ++index) {
    const auto &candidate = candidates.at(index);
    if (!candidate.is_object() || !candidate.contains("id") ||
        !candidate.at("id").is_object())
      continue;
    const auto &id = candidate.at("id");
    if (!id.contains("session") || !id.contains("generation") || !id.contains("index") ||
        !id.at("session").is_number_unsigned() || !id.at("generation").is_number_unsigned() ||
        !id.at("index").is_number_unsigned())
      continue;
    // Engine only persists operations for local dictionary and English dictionary entries. Dynamic and local-mode candidates, and those of every scheme outside the main Chinese lexicon, have no user-dictionary identity to mutate.
    const auto source = candidate.value("source", 0);
    if (!msime::linux_host::candidate_dictionary_actions_available(scheme, source))
      continue;
    editable_candidates = true;
    const auto slot = index + 1;
    auto actions = ibus_prop_list_new();
    const auto candidate_text = candidate.value("text", std::string{});
    auto preview = candidate_text;
    msime_clipboard_truncate(preview, 48);
    const auto entry_label = std::to_string(slot) + ". " + preview;
    const auto entry_name = candidate_action_name("CandidateEntry", id);
    auto entry = ibus_property_new(
        entry_name.c_str(), PROP_TYPE_MENU,
        ibus_text_new_from_string(entry_label.c_str()), "",
        ibus_text_new_from_static_string("选择此候选的操作"), actions_available, TRUE,
        PROP_STATE_UNCHECKED, actions);
    ibus_prop_list_append(items, entry);
    const auto fixed_position = candidate.value("fixed_position", 0);
    // The parent entry already names the slot ("N. preview"), so the items carry only the action, worded like the Windows candidate menu.
    std::vector<std::pair<const char *, std::string>> candidate_commands;
    candidate_commands.reserve(7);
    // 顺序照 macOS 的「候选操作」菜单：置顶、固定排位（第 1–5 位、取消固定）、删除（CandidateActionPolicy.h）。
    candidate_commands.emplace_back("CandidatePin", msime::linux_host::candidate_pin_label_with_shortcut);
    for (const char *fix : {"CandidateFix1", "CandidateFix2", "CandidateFix3",
                            "CandidateFix4", "CandidateFix5"})
      candidate_commands.emplace_back(
          fix, msime::linux_host::candidate_fix_label_with_shortcut(fix[12] - '0'));
    for (const auto &[action, title] : candidate_commands) {
      const auto name = candidate_action_name(action, candidate.at("id"));
      const auto state = g_str_has_prefix(action, "CandidateFix") &&
                                 fixed_position ==
                                     std::stoi(std::string(action).substr(12))
                             ? PROP_STATE_CHECKED
                             : PROP_STATE_UNCHECKED;
      ibus_prop_list_append(actions, ibus_property_new(
          name.c_str(), PROP_TYPE_NORMAL, ibus_text_new_from_string(title.c_str()), "",
          ibus_text_new_from_static_string("操作当前页候选"), actions_available, TRUE,
          state, nullptr));
    }
    const auto clear_name = candidate_action_name("CandidateClear", candidate.at("id"));
    ibus_prop_list_append(actions, ibus_property_new(
        clear_name.c_str(), PROP_TYPE_NORMAL,
        ibus_text_new_from_static_string(msime::linux_host::candidate_clear_fix_label_with_shortcut), "",
        ibus_text_new_from_static_string("取消当前候选的位置固定"),
        actions_available && fixed_position > 0, TRUE,
        PROP_STATE_UNCHECKED, nullptr));
    if (msime::linux_host::candidate_dictionary_removal_available(
            scheme, source, candidate_text)) {
      const auto remove_name = candidate_action_name("CandidateRemove", candidate.at("id"));
      ibus_prop_list_append(actions, ibus_property_new(
          remove_name.c_str(), PROP_TYPE_NORMAL,
          ibus_text_new_from_static_string(msime::linux_host::candidate_remove_label_with_shortcut), "",
          ibus_text_new_from_static_string("操作当前页候选"), actions_available, TRUE,
          PROP_STATE_UNCHECKED, nullptr));
    }
    // 和 macOS、Windows 的候选菜单一样，「朗读」「加入生词本」在最后一组：「加入生词本」只在这一行显示着释义时出现，「朗读」在有能读的英文、本机又装着 spd-say 时排在它前面。
    const auto gloss = displayed_candidate_gloss(s, candidate);
    const bool read_aloud = msime::linux_host::read_aloud_available() &&
                            msime::read_aloud::text_for(candidate_text, gloss).has_value();
    if (read_aloud || !gloss.empty()) {
      const auto separator_name = candidate_action_name("CandidateSeparator", candidate.at("id"));
      ibus_prop_list_append(actions, ibus_property_new(
          separator_name.c_str(), PROP_TYPE_SEPARATOR, nullptr, "", nullptr, TRUE, TRUE,
          PROP_STATE_UNCHECKED, nullptr));
    }
    if (read_aloud) {
      const auto read_name = candidate_action_name("CandidateReadAloud", candidate.at("id"));
      ibus_prop_list_append(actions, ibus_property_new(
          read_name.c_str(), PROP_TYPE_NORMAL,
          ibus_text_new_from_static_string(msime::read_aloud::kMenuLabel), "",
          ibus_text_new_from_static_string("用系统语音读出这个英文单词"),
          actions_available, TRUE, PROP_STATE_UNCHECKED, nullptr));
    }
    if (!gloss.empty()) {
      const auto personal_name = candidate_action_name("CandidatePersonalWordbook", candidate.at("id"));
      ibus_prop_list_append(actions, ibus_property_new(
          personal_name.c_str(), PROP_TYPE_NORMAL,
          ibus_text_new_from_static_string(msime::linux_host::candidate_personal_wordbook_label), "",
          ibus_text_new_from_static_string("把候选旁显示的释义收进背单词的生词本"),
          actions_available, TRUE, PROP_STATE_UNCHECKED, nullptr));
    }
  }
  const auto page = s.rendered_view.is_object()
                        ? s.rendered_view.value("page", size_t{0})
                        : size_t{0};
  const auto page_count = s.rendered_view.is_object()
                              ? s.rendered_view.value("page_count", size_t{0})
                              : size_t{0};
  const bool paging_available = actions_available && !candidates.empty() &&
                                page_count > 1;
  auto paging = ibus_prop_list_new();
  ibus_prop_list_append(
      paging, ibus_property_new(
                  "CandidatePreviousPage", PROP_TYPE_NORMAL,
                  ibus_text_new_from_static_string("上一页"), "",
                  ibus_text_new_from_static_string("显示上一页候选"),
                  paging_available && page > 0, TRUE, PROP_STATE_UNCHECKED, nullptr));
  ibus_prop_list_append(
      paging, ibus_property_new(
                  "CandidateNextPage", PROP_TYPE_NORMAL,
                  ibus_text_new_from_static_string("下一页"), "",
                  ibus_text_new_from_static_string("显示下一页候选"),
                  paging_available && page + 1 < page_count, TRUE,
                  PROP_STATE_UNCHECKED, nullptr));
  ibus_prop_list_append(
      items, ibus_property_new(
                 "CandidatePaging", PROP_TYPE_MENU,
                 ibus_text_new_from_static_string("候选翻页"), "",
                 ibus_text_new_from_static_string("切换候选页"), paging_available,
                 TRUE, PROP_STATE_UNCHECKED, paging));
  return ibus_property_new("CandidateActions", PROP_TYPE_MENU,
      ibus_text_new_from_static_string("候选操作"), "",
      ibus_text_new_from_static_string("固定或删除当前页候选"),
      s.session && s.focused && !s.blocked && s.input_enabled && editable_candidates,
      TRUE, PROP_STATE_UNCHECKED, items);
}
void cancel_candidate_properties(IBusEngine *engine) {
  auto &s = state(engine);
  if (!s.candidate_properties_source) return;
  const auto source = s.candidate_properties_source;
  s.candidate_properties_source = 0;
  g_source_remove(source);
}
void publish_candidate_properties(IBusEngine *engine) {
  cancel_candidate_properties(engine);
  if (candidate_panel_is_gnome_shell()) return;
  ibus_engine_update_property(engine, candidate_actions(engine));
  ibus_engine_update_property(engine, nine_key_spellings(engine));
}
void schedule_candidate_properties(IBusEngine *engine) {
  cancel_candidate_properties(engine);
  if (candidate_panel_is_gnome_shell()) return;
  state(engine).candidate_properties_source = g_timeout_add_full(
      G_PRIORITY_DEFAULT, 400,
      [](gpointer data) -> gboolean {
        auto *engine = IBUS_ENGINE(data);
        state(engine).candidate_properties_source = 0;
        ibus_engine_update_property(engine, candidate_actions(engine));
        ibus_engine_update_property(engine, nine_key_spellings(engine));
        return G_SOURCE_REMOVE;
      },
      g_object_ref(engine), [](gpointer data) { g_object_unref(data); });
}
IBusProperty *input_mode_property(IBusEngine *engine) {
  const auto &s = state(engine);
  const auto scheme = effective_scheme(s);
  auto *property = ibus_property_new(
      "InputMode", PROP_TYPE_TOGGLE,
      ibus_text_new_from_static_string(msime::linux_host::menu_label::kChineseInput), "",
      ibus_text_new_from_static_string(s.input_enabled ? "使用当前输入方案"
                                                       : "直接输入（不转换）"),
      s.focused && !s.blocked, TRUE,
      s.input_enabled ? PROP_STATE_CHECKED : PROP_STATE_UNCHECKED, nullptr);
  // 与 Fcitx5 的状态文字和 macOS 的输入模式图标同一套字：中、双、五……英。
  const char *symbol = "中";
  switch (msime::linux_host::input_mode_indicator(s.input_enabled, scheme, s.caps_lock)) {
  case msime::linux_host::InputModeIndicator::Chinese: symbol = "中"; break;
  case msime::linux_host::InputModeIndicator::Shuangpin: symbol = "双"; break;
  case msime::linux_host::InputModeIndicator::Wubi: symbol = "五"; break;
  case msime::linux_host::InputModeIndicator::Japanese: symbol = "日"; break;
  case msime::linux_host::InputModeIndicator::Korean: symbol = "한"; break;
  case msime::linux_host::InputModeIndicator::Cantonese: symbol = "粤"; break;
  case msime::linux_host::InputModeIndicator::Zhuyin: symbol = "注"; break;
  case msime::linux_host::InputModeIndicator::Stroke: symbol = "笔"; break;
  case msime::linux_host::InputModeIndicator::Vietnamese: symbol = "越"; break;
  case msime::linux_host::InputModeIndicator::Tibetan: symbol = "藏"; break;
  case msime::linux_host::InputModeIndicator::English: symbol = "英"; break;
  case msime::linux_host::InputModeIndicator::CapsLock: symbol = "⇪"; break;
  }
  ibus_property_set_symbol(property, ibus_text_new_from_static_string(symbol));
  return property;
}
IBusProperty *gnome_settings_property(IBusEngine *engine) {
  const auto &s = state(engine);
  // Keep one direct action in GNOME Shell's input-source menu without
  // reintroducing the nested DesktopTools property tree that caused Shell
  // actor and GC churn. The existing activation path launches the native
  // Linux settings launcher, which hosts the shared settings surface.
  return ibus_property_new(
      "DesktopTools/Settings", PROP_TYPE_NORMAL,
      ibus_text_new_from_static_string(msime::linux_host::menu_label::kSettings), "",
      ibus_text_new_from_static_string("打开" MSIME_EDITION_DISPLAY_NAME "设置"),
      s.focused && !s.blocked, TRUE, PROP_STATE_UNCHECKED, nullptr);
}
IBusProperty *cantonese_reading_property(const State &s, bool active, bool visible) {
  return ibus_property_new(
      "CantoneseReading", PROP_TYPE_TOGGLE,
      ibus_text_new_from_static_string("显示粤拼读音"), "",
      ibus_text_new_from_static_string("在粤拼候选后显示完整粤拼"),
      s.focused && !s.blocked && s.input_enabled && active && !menu_save_pending,
      visible, s.cantonese_reading ? PROP_STATE_CHECKED : PROP_STATE_UNCHECKED, nullptr);
}
void publish_mode(IBusEngine *engine, bool registration) {
  auto &s = state(engine);
  // 模式、开关或偏好变了的地方都会走到这里；悬浮工具栏跟着刷新（只有属主的状态会画出来）。
  sync_floating_toolbar(engine);
  // GNOME Shell renders IBus properties inside its own input-source menu.
  // Repeatedly replacing this host's large nested property tree made Shell
  // rebuild actors and collect them until the whole desktop froze.
  if (candidate_panel_is_gnome_shell()) {
    auto *mode = input_mode_property(engine);
    auto *settings = gnome_settings_property(engine);
#ifdef MSIME_HAS_QUANPIN_AUTOCORRECT_SETTINGS
    auto *autocorrect = desktop_panel_property(engine, quanpin_autocorrect_action);
#endif
    const bool cantonese = effective_scheme(s) == "cantonese";
    // 先注册属性键，切入或退出粤拼时只更新该属性的可见性。
    auto *reading = msime::linux_host::edition_offers_scheme("cantonese")
        ? cantonese_reading_property(s, cantonese, cantonese) : nullptr;
    if (registration) {
      auto *properties = ibus_prop_list_new();
      ibus_prop_list_append(properties, mode);
      ibus_prop_list_append(properties, settings);
#ifdef MSIME_HAS_QUANPIN_AUTOCORRECT_SETTINGS
      ibus_prop_list_append(properties, autocorrect);
#endif
      if (reading) ibus_prop_list_append(properties, reading);
      ibus_prop_list_append(properties, vocabulary_due_property(engine));
      ibus_engine_register_properties(engine, properties);
    } else {
      ibus_engine_update_property(engine, mode);
      ibus_engine_update_property(engine, settings);
#ifdef MSIME_HAS_QUANPIN_AUTOCORRECT_SETTINGS
      ibus_engine_update_property(engine, autocorrect);
#endif
      if (reading) ibus_engine_update_property(engine, reading);
      ibus_engine_update_property(engine, vocabulary_due_property(engine));
    }
    return;
  }
  const auto themes = theme_choices();
  // 没有可写的偏好存储时，菜单的选择只存在这里；它写进任一槽位（`candidate_skin` 或 `candidate_skin_dark`）的皮肤包不再列出时就丢掉它。
  if (s.theme_choice_override) {
    const auto custom = s.theme_choice_override->value("custom_theme", Json::object());
    for (const char *slot : {"candidate_skin", "candidate_skin_dark"}) {
      const auto package = custom.value(slot, Json(nullptr));
      if (package.is_string() && !msime::linux_host::find_theme_choice(themes, package.get<std::string>())) {
        s.theme_choice_override.reset();
        break;
      }
    }
  }
  clipboard_schedule(engine);
  auto toolbar = toolbar_property(engine);
  // The scheme the Engine runs: a Cantonese, Zhuyin or Stroke preference without its dictionary falls back, and the menu checks the fallback.
  const auto active_scheme = effective_scheme(s);
  const int active_scheme_number = msime::linux_host::scheme_number(active_scheme);
  const bool japanese_scheme = active_scheme_number == msime::linux_host::scheme::Japanese;
  const bool korean_scheme = active_scheme_number == msime::linux_host::scheme::Korean;
  const bool vietnamese_scheme = active_scheme_number == msime::linux_host::scheme::Vietnamese;
  const bool tibetan_scheme = active_scheme_number == msime::linux_host::scheme::Tibetan;
  const bool chinese_scheme = msime::linux_host::scheme::IsChinese(active_scheme_number);
  const auto mixed_input = configured.at("preferences").value(
      "mixed_input", Json::object());
  const auto mixed_input_value = [&](const char *key, bool fallback) {
    if (!mixed_input.is_object()) return fallback;
    const auto value = mixed_input.find(key);
    return value != mixed_input.end() && value->is_boolean()
               ? value->get<bool>()
               : fallback;
  };
  const bool english_candidates = s.english_override.value_or(
      mixed_input_value("english", true));
  const bool emoji_candidates = s.emoji_override.value_or(
      mixed_input_value("emoji", false));
  const bool kaomoji_candidates = s.kaomoji_override.value_or(
      mixed_input_value("kaomoji", false));
  // 符号混输默认开，共享文档开着时不写这个键，所以缺键读作开。
  const bool symbol_candidates = s.symbol_override.value_or(
      mixed_input_value("symbols", true));
  const bool nine_key = active_scheme == "quanpin" && s.view.is_object() &&
                        s.view.value("nine_key", false);
  const bool helpcode = (active_scheme == "quanpin" || active_scheme == "shuangpin") &&
      s.helpcode_override.value_or(configured.at("preferences")
          .value(active_scheme + "_helpcode", Json::object()).value("enabled", true));
  const auto layout = s.layout_override.value_or(
      configured.at("preferences").value("candidate_layout", "vertical"));
  const auto preedit = s.preedit_override.value_or(
      configured.at("preferences").value("tsf_preedit_style", "raw"));
  const auto theme = s.theme_override.value_or(
      configured.at("preferences").value("candidate_theme", "follow"));
  auto theme_preferences = configured.at("preferences");
  if (s.theme_choice_override) msime::linux_host::apply_theme_choice(theme_preferences, *s.theme_choice_override);
  // 两个槽位各放一款皮肤时，菜单勾选候选窗当前明暗下画的那款，所以这里带上会话的候选明暗覆盖。
  theme_preferences["candidate_theme"] = theme;
  const auto global_theme = msime::linux_host::current_theme_choice(
      theme_preferences, themes, msime::linux_host::candidate_dark_theme(theme_preferences, system_dark));
  auto property = input_mode_property(engine);
  const auto voice_label = s.voice_active && !s.voice_phase.empty()
      ? (s.voice_space_locked && !s.voice_stopping
             ? std::string("录音已锁定") : s.voice_phase)
      : std::string(msime::linux_host::menu_label::kVoice);
  auto voice = ibus_property_new(
      "VoiceInput", PROP_TYPE_TOGGLE,
      ibus_text_new_from_string(voice_label.c_str()), "",
      ibus_text_new_from_static_string("点击开始录音，再次点击结束录音并提交识别结果；Esc 取消"),
      s.focused && !s.blocked && s.voice_enabled &&
          !s.voice_provider_socket.empty() && !(s.voice_active && s.voice_stopping),
      TRUE, s.voice_active ? PROP_STATE_CHECKED : PROP_STATE_UNCHECKED, nullptr);
  auto voice_cancel_property = ibus_property_new(
      "VoiceCancel", PROP_TYPE_NORMAL,
      ibus_text_new_from_static_string("取消语音输入"), "",
      ibus_text_new_from_static_string("取消当前录音、识别或润色，不提交语音结果"),
      s.focused && !s.blocked && s.voice_active,
      s.voice_active, PROP_STATE_UNCHECKED, nullptr);
  auto cloud = ibus_property_new(
      "CloudCandidates", PROP_TYPE_TOGGLE,
      ibus_text_new_from_static_string("云联想"), "",
      ibus_text_new_from_static_string("通过用户管理的 provider 请求云候选"),
      s.focused && !s.blocked && s.input_enabled && s.session &&
          !s.online_provider_socket.empty() && !menu_save_pending,
      TRUE, s.cloud_candidates ? PROP_STATE_CHECKED : PROP_STATE_UNCHECKED, nullptr);
  auto translations = ibus_property_new(
      "CandidateTranslations", PROP_TYPE_TOGGLE,
      ibus_text_new_from_static_string("显示译文"), "",
      ibus_text_new_from_static_string("通过用户管理的 provider 请求候选翻译"),
      s.focused && !s.blocked && s.input_enabled && s.session &&
          !s.translation_provider_socket.empty() && !menu_save_pending,
      TRUE, s.candidate_translations ? PROP_STATE_CHECKED : PROP_STATE_UNCHECKED,
      nullptr);
  auto sentence_translation = ibus_property_new(
      "TranslateSentence", PROP_TYPE_NORMAL,
      ibus_text_new_from_static_string("翻译当前句子"), "",
      ibus_text_new_from_static_string("手动翻译当前首选候选句子，结果显示在候选区"),
      s.focused && !s.blocked && s.input_enabled && s.session &&
          !s.translation_provider_socket.empty() && !s.translation_loading,
      TRUE, PROP_STATE_UNCHECKED, nullptr);
  auto translation_language = ibus_property_new(
      "TranslationLanguage", PROP_TYPE_MENU,
      ibus_text_new_from_static_string("翻译目标语言"), "",
      ibus_text_new_from_static_string("选择候选翻译的目标语言"),
      s.focused && !s.blocked && s.input_enabled && s.session &&
          !s.translation_provider_socket.empty() && !menu_save_pending,
      TRUE, PROP_STATE_UNCHECKED, nullptr);
  auto translation_language_menu = ibus_prop_list_new();
  const bool translation_available = s.focused && !s.blocked && s.input_enabled &&
      s.session && !s.translation_provider_socket.empty() && !menu_save_pending;
  for (const auto &[value, label] : {std::pair{"en", "英语"},
                                     std::pair{"fr", "法语"},
                                     std::pair{"ja", "日语"},
                                     std::pair{"es", "西班牙语"},
                                     std::pair{"ru", "俄语"},
                                     std::pair{"de", "德语"},
                                     std::pair{"ko", "韩语"}}) {
    auto item = ibus_property_new(
        (std::string("TranslationLanguage/") + value).c_str(), PROP_TYPE_RADIO,
        ibus_text_new_from_static_string(label), "",
        ibus_text_new_from_static_string("切换候选翻译目标语言"), translation_available, TRUE,
        s.translation_target_language == value ? PROP_STATE_CHECKED
                                                : PROP_STATE_UNCHECKED,
        nullptr);
    ibus_prop_list_append(translation_language_menu, item);
  }
  ibus_property_set_sub_props(translation_language, translation_language_menu);
  auto punctuation = ibus_property_new(
      "Punctuation", PROP_TYPE_TOGGLE,
      ibus_text_new_from_static_string(msime::linux_host::menu_label::kChinesePunctuation), "",
      ibus_text_new_from_static_string("切换中文或英文标点"),
      s.focused && !s.blocked && s.input_enabled && s.session && !menu_save_pending, TRUE,
      s.chinese_punctuation ? PROP_STATE_CHECKED : PROP_STATE_UNCHECKED,
      nullptr);
  auto smart_punctuation = ibus_property_new(
      "SmartPunctuation", PROP_TYPE_TOGGLE,
      ibus_text_new_from_static_string("智能标点"), "",
      ibus_text_new_from_static_string("按上下文选择标点形式"),
      s.focused && !s.blocked && s.input_enabled && !menu_save_pending, TRUE,
      s.smart_punctuation ? PROP_STATE_CHECKED : PROP_STATE_UNCHECKED, nullptr);
  auto smart_repeat = ibus_property_new(
      "SmartPunctuationRepeat", PROP_TYPE_TOGGLE,
      ibus_text_new_from_static_string("重复标点转中文"), "",
      ibus_text_new_from_static_string("短时间重复输入 ASCII 标点时替换为中文标点"),
      s.focused && !s.blocked && s.input_enabled && !menu_save_pending, TRUE,
      s.smart_punctuation_repeat ? PROP_STATE_CHECKED : PROP_STATE_UNCHECKED,
      nullptr);
  auto paired = ibus_property_new(
      "PairedPunctuation", PROP_TYPE_TOGGLE,
      ibus_text_new_from_static_string("成对标点"), "",
      ibus_text_new_from_static_string("输入成对引号和括号"),
      s.focused && !s.blocked && s.input_enabled && !menu_save_pending, TRUE,
      s.paired_punctuation ? PROP_STATE_CHECKED : PROP_STATE_UNCHECKED, nullptr);
  auto punctuation_lock = ibus_property_new(
      "PunctuationLock", PROP_TYPE_MENU,
      ibus_text_new_from_static_string("标点锁定"), "",
      ibus_text_new_from_static_string("跟随输入模式或固定中文/英文标点"),
      s.focused && !s.blocked && s.input_enabled && !menu_save_pending, TRUE, PROP_STATE_UNCHECKED,
      nullptr);
  auto punctuation_lock_menu = ibus_prop_list_new();
  const bool punctuation_available = s.focused && !s.blocked && s.input_enabled &&
      s.session && !menu_save_pending;
  for (const auto &[value, label] : {std::pair{"follow", "跟随"},
                                     std::pair{"chinese", "固定中文"},
                                     std::pair{"english", "固定英文"}}) {
    auto item = ibus_property_new(
        (std::string("PunctuationLock/") + value).c_str(), PROP_TYPE_RADIO,
        ibus_text_new_from_string(label), "",
        ibus_text_new_from_static_string("选择标点锁定策略"), punctuation_available, TRUE,
        s.punctuation_lock == value ? PROP_STATE_CHECKED : PROP_STATE_UNCHECKED,
        nullptr);
    ibus_prop_list_append(punctuation_lock_menu, item);
  }
  ibus_property_set_sub_props(punctuation_lock, punctuation_lock_menu);
  auto character_mode = ibus_property_new(
      "CharacterMode", PROP_TYPE_TOGGLE,
      ibus_text_new_from_static_string(msime::linux_host::menu_label::kFullwidth), "",
      ibus_text_new_from_static_string("切换 ASCII 全角或半角输出"),
      s.focused && !s.blocked && s.input_enabled && !menu_save_pending, TRUE,
      s.fullwidth ? PROP_STATE_CHECKED : PROP_STATE_UNCHECKED, nullptr);
  auto traditional = ibus_property_new(
      "TraditionalOutput", PROP_TYPE_TOGGLE,
      ibus_text_new_from_static_string(msime::linux_host::character_set::label(active_scheme_number)), "",
      ibus_text_new_from_static_string(msime::linux_host::character_set::hint(active_scheme_number)),
      s.focused && !s.blocked && s.input_enabled && s.session &&
          (msime::linux_host::scheme::ScriptConversionApplies(active_scheme_number) ||
           msime::linux_host::character_set::follows_cantonese(active_scheme_number)) && !menu_save_pending,
      TRUE, character_set_checked(s) ? PROP_STATE_CHECKED : PROP_STATE_UNCHECKED,
      nullptr);
  auto english = ibus_property_new(
      "EnglishCandidates", PROP_TYPE_TOGGLE,
      ibus_text_new_from_static_string(msime::linux_host::menu_label::kMixedEnglish), "",
      ibus_text_new_from_static_string("在中文方案中补充英文候选"),
      s.focused && !s.blocked && s.input_enabled && !menu_save_pending, TRUE,
      english_candidates ? PROP_STATE_CHECKED : PROP_STATE_UNCHECKED, nullptr);
  auto english_mode = ibus_property_new(
      "EnglishMode", PROP_TYPE_TOGGLE,
      ibus_text_new_from_static_string(msime::linux_host::menu_label::kEnglishCandidateMode), "",
      ibus_text_new_from_static_string("切换 Engine 的独立英文候选模式"),
      s.focused && !s.blocked && s.input_enabled && s.session, TRUE,
      s.english_mode ? PROP_STATE_CHECKED : PROP_STATE_UNCHECKED, nullptr);
  auto helpcode_property = ibus_property_new(
      "Helpcode", PROP_TYPE_TOGGLE,
      ibus_text_new_from_static_string("辅助码"), "",
      ibus_text_new_from_static_string("启用候选辅助码提示"),
      s.focused && !s.blocked && s.input_enabled &&
          (active_scheme == "quanpin" || active_scheme == "shuangpin") && !menu_save_pending, TRUE,
      helpcode ? PROP_STATE_CHECKED : PROP_STATE_UNCHECKED, nullptr);
  auto helpcode_schema = ibus_property_new(
      "HelpcodeSchema", PROP_TYPE_MENU,
      ibus_text_new_from_static_string("辅助码方案"), "",
      ibus_text_new_from_static_string("选择辅助码编码方案"),
      s.focused && !s.blocked && s.input_enabled &&
          (active_scheme == "quanpin" || active_scheme == "shuangpin") && !menu_save_pending, TRUE,
      PROP_STATE_UNCHECKED, nullptr);
  auto helpcode_schema_menu = ibus_prop_list_new();
  const auto schema = s.helpcode_schema_override.value_or(
      configured.at("preferences").value(active_scheme + "_helpcode", Json::object())
          .value("schema", std::string(msime::linux_host::default_helpcode_schema(
                               active_scheme))));
  // 选了辅助码表包时生效的是包而不是 schema（core/HelpcodePack.h）。菜单里的方案选择本身就会停用包，所以有了这次选择（无存储时的 override）就不再看包。
  const auto active_helpcode_pack = s.helpcode_schema_override
      ? std::string{} : msime::linux_host::helpcode_pack(configured.at("preferences"), active_scheme);
  // 这一项始终在列表里，只是没选包时隐藏：IBus 面板只按键更新已有的子项，增删子项要等下一次注册才看得到（见 update_menu_property）。它只表明插件在生效，不能点选；选下面任一内置方案即停用插件，与设置页一致。
  auto helpcode_schema_pack = ibus_property_new(
      "HelpcodeSchemaPack", PROP_TYPE_RADIO,
      ibus_text_new_from_string(("插件：" + active_helpcode_pack).c_str()), "",
      ibus_text_new_from_static_string("辅助码表插件正在生效，选择下面的内置方案即停用它"),
      FALSE, !active_helpcode_pack.empty(),
      active_helpcode_pack.empty() ? PROP_STATE_UNCHECKED : PROP_STATE_CHECKED, nullptr);
  ibus_property_set_visible(helpcode_schema_pack, !active_helpcode_pack.empty());
  ibus_prop_list_append(helpcode_schema_menu, helpcode_schema_pack);
  for (const auto &[value, label] : msime::linux_host::kHelpcodeSchemaNames) {
    auto item = ibus_property_new(
        (std::string("HelpcodeSchema/") + value).c_str(), PROP_TYPE_RADIO,
        ibus_text_new_from_static_string(label), "",
        ibus_text_new_from_static_string("切换辅助码方案"),
        s.focused && !s.blocked && s.input_enabled &&
            (active_scheme == "quanpin" || active_scheme == "shuangpin") &&
            !menu_save_pending,
        TRUE,
        active_helpcode_pack.empty() && schema == value ? PROP_STATE_CHECKED : PROP_STATE_UNCHECKED, nullptr);
    ibus_prop_list_append(helpcode_schema_menu, item);
  }
  ibus_property_set_sub_props(helpcode_schema, helpcode_schema_menu);
  auto emoji = ibus_property_new(
      "EmojiCandidates", PROP_TYPE_TOGGLE,
      ibus_text_new_from_static_string("Emoji 候选"), "",
      ibus_text_new_from_static_string("在中文方案中补充 Emoji 候选"),
      s.focused && !s.blocked && s.input_enabled && !menu_save_pending, TRUE,
      emoji_candidates ? PROP_STATE_CHECKED : PROP_STATE_UNCHECKED, nullptr);
  auto kaomoji = ibus_property_new(
      "KaomojiCandidates", PROP_TYPE_TOGGLE,
      ibus_text_new_from_static_string("颜文字候选"), "",
      ibus_text_new_from_static_string("在中文方案中补充颜文字候选"),
      s.focused && !s.blocked && s.input_enabled && !menu_save_pending, TRUE,
      kaomoji_candidates ? PROP_STATE_CHECKED : PROP_STATE_UNCHECKED, nullptr);
  auto symbol_candidates_property = ibus_property_new(
      "SymbolCandidates", PROP_TYPE_TOGGLE,
      ibus_text_new_from_static_string("符号候选"), "",
      ibus_text_new_from_static_string("在中文方案中补充符号候选"),
      s.focused && !s.blocked && s.input_enabled && !menu_save_pending, TRUE,
      symbol_candidates ? PROP_STATE_CHECKED : PROP_STATE_UNCHECKED, nullptr);
  const bool clipboard_available = s.clipboard_enabled && s.input_enabled &&
                                   !s.clipboard_history_path.empty();
  const bool clipboard_menu_available = s.focused && !s.blocked &&
                                       clipboard_available;
  auto clipboard = ibus_property_new(
      "ClipboardHistory", PROP_TYPE_MENU,
      ibus_text_new_from_static_string("剪贴板历史"), "",
      ibus_text_new_from_static_string("浏览、提交和管理最近 50 条历史文本"),
      s.focused && !s.blocked,
      TRUE, PROP_STATE_UNCHECKED, nullptr);
  auto clipboard_menu = ibus_prop_list_new();
  const auto preferences_directory =
      configured.value("preferences_directory", std::string{});
  auto clipboard_toggle = ibus_property_new(
      "ClipboardHistory/Enabled", PROP_TYPE_TOGGLE,
      ibus_text_new_from_static_string("启用历史采集"), "",
      ibus_text_new_from_static_string("启用或停用本地剪贴板历史记录"),
      s.focused && !s.blocked && !menu_save_pending &&
          !preferences_directory.empty() &&
          preferences_directory.front() == '/',
      TRUE,
      s.clipboard_enabled ? PROP_STATE_CHECKED : PROP_STATE_UNCHECKED, nullptr);
  ibus_prop_list_append(clipboard_menu, clipboard_toggle);
  auto open_clipboard = ibus_property_new(
      "ClipboardHistory/OpenPanel", PROP_TYPE_NORMAL,
      ibus_text_new_from_static_string("打开历史面板"), "",
      ibus_text_new_from_static_string("搜索、管理或主动开启本地剪贴板历史"),
      s.focused && !s.blocked, TRUE, PROP_STATE_UNCHECKED, nullptr);
  ibus_prop_list_append(clipboard_menu, open_clipboard);
  const auto &items = s.clipboard_items_cache;
  auto refresh_clipboard = ibus_property_new(
      "ClipboardHistory/Refresh", PROP_TYPE_NORMAL,
      ibus_text_new_from_static_string("刷新历史"), "",
      ibus_text_new_from_static_string("重新加载本地历史列表"),
      clipboard_menu_available && !s.clipboard_loading, TRUE, PROP_STATE_UNCHECKED, nullptr);
  ibus_prop_list_append(clipboard_menu, refresh_clipboard);
  IBusPropList *page = nullptr;
  for (size_t index = 0; clipboard_available && index < items.size(); ++index) {
    if (index % 10 == 0) {
      page = ibus_prop_list_new();
      const auto label = std::to_string(index + 1) + "–" +
                         std::to_string(std::min(index + 10, items.size()));
      auto group = ibus_property_new(
          (std::string("ClipboardHistoryPage/") + std::to_string(index / 10)).c_str(),
          PROP_TYPE_MENU, ibus_text_new_from_string(label.c_str()), "",
          ibus_text_new_from_static_string("浏览这一组历史"), clipboard_menu_available, TRUE,
          PROP_STATE_UNCHECKED, page);
      ibus_prop_list_append(clipboard_menu, group);
    }
    auto preview = items[index];
    for (char &character : preview) {
      if (character == '\r' || character == '\n' || character == '\t')
        character = ' ';
    }
    msime_clipboard_truncate(preview, 48);
    const auto label = std::to_string(index + 1) + ". " + preview;
    const auto identity = std::to_string(s.clipboard_generation) + "/" + std::to_string(index);
    auto item = ibus_property_new(
        (std::string("ClipboardHistory/") + identity).c_str(),
        PROP_TYPE_NORMAL, ibus_text_new_from_string(label.c_str()), "",
        ibus_text_new_from_static_string("提交历史文本"), clipboard_menu_available, TRUE,
        PROP_STATE_UNCHECKED, nullptr);
    ibus_prop_list_append(page, item);
    auto remove = ibus_property_new(
        (std::string("ClipboardHistory/Remove/") + identity).c_str(),
        PROP_TYPE_NORMAL,
        ibus_text_new_from_string((std::string("删除 ") + std::to_string(index + 1)).c_str()),
        "", ibus_text_new_from_static_string("删除这一条历史文本"), clipboard_menu_available, TRUE,
        PROP_STATE_UNCHECKED, nullptr);
    ibus_prop_list_append(page, remove);
  }
  auto clear_clipboard = ibus_property_new(
      (std::string("ClipboardHistory/Clear/") +
       std::to_string(s.clipboard_generation))
          .c_str(),
      PROP_TYPE_NORMAL, ibus_text_new_from_static_string("清空历史"), "",
      ibus_text_new_from_static_string("删除本地剪贴板历史文件"),
      clipboard_menu_available && !items.empty(), TRUE, PROP_STATE_UNCHECKED,
      nullptr);
  ibus_prop_list_append(clipboard_menu, clear_clipboard);
  ibus_property_set_sub_props(clipboard, clipboard_menu);
  auto layout_property = ibus_property_new(
      "CandidateLayout", PROP_TYPE_MENU,
      ibus_text_new_from_static_string("候选布局"), "",
      ibus_text_new_from_static_string("选择候选排列方向"),
      s.focused && !s.blocked && !menu_save_pending, TRUE, PROP_STATE_UNCHECKED, nullptr);
  auto layout_menu = ibus_prop_list_new();
  const bool policy_available = s.focused && !s.blocked && s.input_enabled &&
      s.session && !menu_save_pending;
  auto vertical = ibus_property_new(
      "CandidateLayout/Vertical", PROP_TYPE_RADIO,
      ibus_text_new_from_static_string("竖排"), "",
      ibus_text_new_from_static_string("竖直排列候选"), policy_available, TRUE,
      layout == "vertical" ? PROP_STATE_CHECKED : PROP_STATE_UNCHECKED,
      nullptr);
  auto horizontal = ibus_property_new(
      "CandidateLayout/Horizontal", PROP_TYPE_RADIO,
      ibus_text_new_from_static_string("横排"), "",
      ibus_text_new_from_static_string("水平排列候选"), policy_available, TRUE,
      layout == "horizontal" ? PROP_STATE_CHECKED : PROP_STATE_UNCHECKED,
      nullptr);
  ibus_prop_list_append(layout_menu, vertical);
  ibus_prop_list_append(layout_menu, horizontal);
  ibus_property_set_sub_props(layout_property, layout_menu);
  auto page_size_property = ibus_property_new(
      "CandidatePageSize", PROP_TYPE_MENU,
      ibus_text_new_from_static_string("候选数量"), "",
      ibus_text_new_from_static_string("选择每页显示的候选数量"),
      s.focused && !s.blocked && s.input_enabled && !menu_save_pending, TRUE, PROP_STATE_UNCHECKED,
      nullptr);
  auto page_size_menu = ibus_prop_list_new();
  const auto page_size = s.candidate_page_size_override.value_or(
      configured.at("preferences").value("candidate_page_size", 6));
  // 1–10：第十个候选由 0 键选（candidate_digit_slot）。
  for (uint8_t value = 1; value <= 10; ++value) {
    auto item = ibus_property_new(
        (std::string("CandidatePageSize/") + std::to_string(value)).c_str(),
        PROP_TYPE_RADIO, ibus_text_new_from_string(std::to_string(value).c_str()),
        "", ibus_text_new_from_static_string("设置候选页大小"), policy_available, TRUE,
        page_size == value ? PROP_STATE_CHECKED : PROP_STATE_UNCHECKED, nullptr);
    ibus_prop_list_append(page_size_menu, item);
  }
  ibus_property_set_sub_props(page_size_property, page_size_menu);
  auto frequency_property = ibus_property_new(
      "FrequencyMode", PROP_TYPE_MENU,
      ibus_text_new_from_static_string("词频调节"), "",
      ibus_text_new_from_static_string("选择学习词频调节策略"),
      s.focused && !s.blocked && s.input_enabled && !menu_save_pending, TRUE, PROP_STATE_UNCHECKED,
      nullptr);
  auto frequency_menu = ibus_prop_list_new();
  const auto frequency = s.frequency_mode_override.value_or(
      configured.at("preferences").value("frequency", Json::object())
          .value("mode", "promote"));
  for (const auto &[value, label] : {std::pair{"disabled", "禁用"},
                                     std::pair{"pin", "固定"},
                                     std::pair{"halve", "减半"},
                                     std::pair{"linear", "线性"},
                                     std::pair{"promote", "提升"}}) {
    auto item = ibus_property_new(
        (std::string("FrequencyMode/") + value).c_str(), PROP_TYPE_RADIO,
        ibus_text_new_from_static_string(label), "",
        ibus_text_new_from_static_string("设置词频调节模式"), policy_available, TRUE,
        frequency == value ? PROP_STATE_CHECKED : PROP_STATE_UNCHECKED, nullptr);
    ibus_prop_list_append(frequency_menu, item);
  }
  ibus_property_set_sub_props(frequency_property, frequency_menu);
  auto frequency_trigger_property = ibus_property_new(
      "FrequencyTriggerCount", PROP_TYPE_MENU,
      ibus_text_new_from_static_string("词频触发次数"), "",
      ibus_text_new_from_static_string("选择候选学习触发次数"),
      s.focused && !s.blocked && s.input_enabled && !menu_save_pending, TRUE,
      PROP_STATE_UNCHECKED, nullptr);
  auto frequency_trigger_menu = ibus_prop_list_new();
  for (uint8_t value = 1; value <= 10; ++value) {
    auto item = ibus_property_new(
        (std::string("FrequencyTriggerCount/") + std::to_string(value)).c_str(),
        PROP_TYPE_RADIO, ibus_text_new_from_string((std::to_string(value) + " 次").c_str()), "",
        ibus_text_new_from_static_string("设置候选学习触发次数"), policy_available, TRUE,
        s.frequency_trigger_count == value ? PROP_STATE_CHECKED : PROP_STATE_UNCHECKED, nullptr);
    ibus_prop_list_append(frequency_trigger_menu, item);
  }
  ibus_property_set_sub_props(frequency_trigger_property, frequency_trigger_menu);
  auto frequency_step_property = ibus_property_new(
      "FrequencyLinearStep", PROP_TYPE_MENU,
      ibus_text_new_from_static_string("线性调整步长"), "",
      ibus_text_new_from_static_string("选择线性词频调整步长"),
      s.focused && !s.blocked && s.input_enabled && !menu_save_pending, TRUE,
      PROP_STATE_UNCHECKED, nullptr);
  auto frequency_step_menu = ibus_prop_list_new();
  for (uint8_t value = 1; value <= 10; ++value) {
    auto item = ibus_property_new(
        (std::string("FrequencyLinearStep/") + std::to_string(value)).c_str(),
        PROP_TYPE_RADIO, ibus_text_new_from_string((std::to_string(value) + " 次").c_str()), "",
        ibus_text_new_from_static_string("设置线性词频调整步长"), policy_available, TRUE,
        s.frequency_linear_step == value ? PROP_STATE_CHECKED : PROP_STATE_UNCHECKED, nullptr);
    ibus_prop_list_append(frequency_step_menu, item);
  }
  ibus_property_set_sub_props(frequency_step_property, frequency_step_menu);
  auto learning_property = ibus_property_new(
      "Learning", PROP_TYPE_TOGGLE,
      ibus_text_new_from_static_string("学习候选词频"), "",
      ibus_text_new_from_static_string("记录候选选择并调整词频"),
      policy_available && !s.private_input, TRUE,
      s.learning ? PROP_STATE_CHECKED : PROP_STATE_UNCHECKED, nullptr);
  auto number_row_property = ibus_property_new(
      "NumberRowSelection", PROP_TYPE_TOGGLE,
      ibus_text_new_from_static_string("数字选词"), "",
      ibus_text_new_from_static_string("使用数字键选择候选词"),
      s.focused && !s.blocked && s.input_enabled && !nine_key && !menu_save_pending, TRUE,
      s.number_row_selection && !nine_key ? PROP_STATE_CHECKED : PROP_STATE_UNCHECKED, nullptr);
  auto nine_key_property = ibus_property_new(
      "NineKey", PROP_TYPE_TOGGLE,
      ibus_text_new_from_static_string("九键输入"), "",
      ibus_text_new_from_static_string("使用数字键输入全拼并选择拼音候选"),
      s.focused && !s.blocked && s.input_enabled && active_scheme == "quanpin" && !menu_save_pending,
      TRUE, nine_key ? PROP_STATE_CHECKED : PROP_STATE_UNCHECKED, nullptr);
  auto nine_key_spellings_property = nine_key_spellings(engine);
  auto local_modes_property = ibus_property_new(
      "LocalModes", PROP_TYPE_MENU,
      ibus_text_new_from_static_string("快捷模式"), "",
      ibus_text_new_from_static_string("启用或停用快捷模式"),
      s.focused && !s.blocked && s.input_enabled && !menu_save_pending, TRUE, PROP_STATE_UNCHECKED,
      nullptr);
  auto local_modes_menu = ibus_prop_list_new();
  const auto configured_local_modes = configured.at("preferences").value(
      "local_modes", Json::object());
  const std::pair<const char *, const char *> local_mode_options[] = {
      {"unicode", "Unicode（U 模式）"},
      {"date_time", "日期时间（T 模式）"},
      {"quick_phrase", "快捷短语（K 模式）"},
      {"emoji", "Emoji（E 模式）"},
      {"kaomoji", "颜文字（M 模式）"},
      {"super_jianpin", "超级简拼（J 模式）"},
      {"temporary_english", "临时英文（Y 模式）"},
      {"temporary_japanese", "临时日文（R 模式）"},
      {"chaizi", "拆字（C 模式）"},
      {"expression", "计算与数字（V 模式）"},
      {"command", "指令（/ 模式）"},
      {"mention", "名单（@ 模式）"}};
  for (const auto &[key, label] : local_mode_options) {
    // 不带临时日文的版本（五笔版）不列这个本地模式：宿主库在这些版本里总是把它关掉，列出来也打不开。
    if (!MSIME_EDITION_TEMPORARY_JAPANESE && std::string_view(key) == "temporary_japanese") continue;
    const bool enabled = s.local_mode_overrides.contains(key)
                             ? s.local_mode_overrides.at(key).get<bool>()
                             : configured_local_modes.value(
                                   key, msime::linux_host::local_mode_enabled_by_default(key));
    auto item = ibus_property_new(
        (std::string("LocalModes/") + key).c_str(), PROP_TYPE_TOGGLE,
        ibus_text_new_from_static_string(label), "",
        ibus_text_new_from_static_string("快捷模式"),
        s.focused && !s.blocked && s.input_enabled && !menu_save_pending, TRUE,
        enabled ? PROP_STATE_CHECKED : PROP_STATE_UNCHECKED, nullptr);
    ibus_prop_list_append(local_modes_menu, item);
  }
  ibus_property_set_sub_props(local_modes_property, local_modes_menu);
  auto word_character_property = ibus_property_new(
      "WordCharacter", PROP_TYPE_TOGGLE,
      ibus_text_new_from_static_string("以词定字"), "",
      ibus_text_new_from_static_string("使用减号/等号或方括号选择词语首末汉字"),
      s.focused && !s.blocked && s.input_enabled && !menu_save_pending, TRUE,
      s.word_character.enabled ? PROP_STATE_CHECKED : PROP_STATE_UNCHECKED, nullptr);
  auto preedit_property = ibus_property_new(
      "PreeditStyle", PROP_TYPE_MENU,
      ibus_text_new_from_static_string("预编辑显示"), "",
      ibus_text_new_from_static_string("选择预编辑显示方式"),
      s.focused && !s.blocked && !menu_save_pending, TRUE, PROP_STATE_UNCHECKED, nullptr);
  auto preedit_menu = ibus_prop_list_new();
  const std::pair<const char *, const char *> preedit_options[] = {
      {"raw", "编码"}, {"pinyin", "拼音"}, {"empty", "隐藏"}};
  for (const auto &[value, label] : preedit_options) {
    auto item = ibus_property_new(
        (std::string("PreeditStyle/") + value).c_str(), PROP_TYPE_RADIO,
        ibus_text_new_from_string(label), "",
        ibus_text_new_from_static_string("选择预编辑显示方式"), !menu_save_pending, TRUE,
        preedit == value ? PROP_STATE_CHECKED : PROP_STATE_UNCHECKED,
        nullptr);
    ibus_prop_list_append(preedit_menu, item);
  }
  ibus_property_set_sub_props(preedit_property, preedit_menu);
  // 双拼原始预编辑和五笔剩余编码只在各自的方案下生效，本版本没有那个方案就隐藏。
  auto shuangpin_preedit_property = ibus_property_new(
      "ShuangpinPreedit", PROP_TYPE_TOGGLE,
      ibus_text_new_from_static_string("双拼原始预编辑"), "",
      ibus_text_new_from_static_string("双拼输入时显示原始双拼编码"),
      s.focused && !s.blocked && s.input_enabled && active_scheme == "shuangpin" &&
          !menu_save_pending,
      msime::linux_host::edition_offers_scheme("shuangpin"), s.shuangpin_preedit_uses_raw ? PROP_STATE_CHECKED : PROP_STATE_UNCHECKED,
      nullptr);
  auto reading_property = cantonese_reading_property(
      s, active_scheme == "cantonese", msime::linux_host::edition_offers_scheme("cantonese"));
  auto wubi_code_hint_property = ibus_property_new(
      "WubiCodeHint", PROP_TYPE_TOGGLE,
      ibus_text_new_from_static_string("五笔剩余编码"), "",
      ibus_text_new_from_static_string("在五笔候选后显示尚未输入的编码"),
      s.focused && !s.blocked && s.input_enabled && active_scheme == "wubi" &&
          !menu_save_pending,
      msime::linux_host::edition_offers_scheme("wubi"), s.wubi_code_hint ? PROP_STATE_CHECKED : PROP_STATE_UNCHECKED, nullptr);
  auto wubi_auto_commit_unique_property = ibus_property_new(
      "WubiAutoCommitUnique", PROP_TYPE_TOGGLE,
      ibus_text_new_from_static_string("五笔四码唯一自动上屏"), "",
      ibus_text_new_from_static_string("五笔输入达到四码且只有一个候选时自动提交，关闭后用空格或数字键选它"),
      s.focused && !s.blocked && s.input_enabled && active_scheme == "wubi" &&
          !menu_save_pending,
      msime::linux_host::edition_offers_scheme("wubi"),
      s.wubi_auto_commit_unique ? PROP_STATE_CHECKED : PROP_STATE_UNCHECKED, nullptr);
  auto theme_property = ibus_property_new(
      "CandidateTheme", PROP_TYPE_MENU,
      ibus_text_new_from_static_string("候选明暗"), "",
      ibus_text_new_from_static_string("选择候选窗口明暗"),
      s.focused && !s.blocked && !menu_save_pending, TRUE, PROP_STATE_UNCHECKED, nullptr);
  auto theme_menu = ibus_prop_list_new();
  const std::pair<const char *, const char *> theme_options[] = {
      {"follow", "跟随颜色模式"}, {"light", "浅色"}, {"dark", "深色"}};
  for (const auto &[value, label] : theme_options) {
    auto item = ibus_property_new(
        (std::string("CandidateTheme/") + value).c_str(), PROP_TYPE_RADIO,
        ibus_text_new_from_string(label), "",
        ibus_text_new_from_static_string("选择候选明暗"), !menu_save_pending, TRUE,
        theme == value ? PROP_STATE_CHECKED : PROP_STATE_UNCHECKED, nullptr);
    ibus_prop_list_append(theme_menu, item);
  }
  ibus_property_set_sub_props(theme_property, theme_menu);
  // 这一行带上当前主题的名字，写法与 macOS 的「主题（水杉）」相同。
  const auto *current_theme = msime::linux_host::find_theme_choice(themes, global_theme);
  auto global_theme_property = ibus_property_new(
      "GlobalTheme", PROP_TYPE_MENU,
      ibus_text_new_from_string(msime::linux_host::menu_heading(
          msime::linux_host::menu_label::kTheme, current_theme ? current_theme->title : std::string()).c_str()), "",
      ibus_text_new_from_static_string("选择候选窗口、菜单与工具栏的主题"),
      s.focused && !s.blocked && !menu_save_pending, TRUE, PROP_STATE_UNCHECKED, nullptr);
  auto global_theme_menu = ibus_prop_list_new();
  for (const auto &entry : themes)
    ibus_prop_list_append(global_theme_menu, ibus_property_new(
        (std::string("GlobalTheme/") + entry.id).c_str(), PROP_TYPE_RADIO,
        ibus_text_new_from_string(entry.title.c_str()), "",
        ibus_text_new_from_static_string(entry.package_base ? "外部候选皮肤，使用自定义主题" : "选择主题"),
        !menu_save_pending, TRUE,
        global_theme == entry.id ? PROP_STATE_CHECKED : PROP_STATE_UNCHECKED, nullptr));
  ibus_property_set_sub_props(global_theme_property, global_theme_menu);
  // 输入语言（日语、韩语、越南语、藏文）只列本版本提供的；一个都没有时（五笔版、拼音版）也不列「中文」和分隔线，菜单里只剩中文方案。名字与 macOS 子菜单相同（MenuLabels.h），两组内部都按 Engine 的方案顺序排。macOS 是一个不分组的单选列表；这里保留「中文」一行（回到上次用的中文方案）和两组单选，去掉它要先定产品行为。
  const std::tuple<const char *, const char *, const char *, bool> scheme_languages[] = {
      {"japanese", "Scheme/Japanese", "使用日语罗马字方案", japanese_scheme},
      {"korean", "Scheme/Korean", "使用韩语两套式方案", korean_scheme},
      {"vietnamese", "Scheme/Vietnamese", "使用越南语输入方案", vietnamese_scheme},
      {"tibetan", "Scheme/Tibetan", "使用藏文威利转写方案", tibetan_scheme}};
  bool scheme_languages_offered = false;
  for (const auto &language : scheme_languages)
    scheme_languages_offered = scheme_languages_offered || msime::linux_host::edition_offers_scheme(std::get<0>(language));
  // 这一行带上正在用的方案的名字，与 macOS 的「输入方案（双拼（小鹤））」相同。
  auto scheme = ibus_property_new(
      "Scheme", PROP_TYPE_MENU,
      ibus_text_new_from_string(msime::linux_host::menu_heading(
          msime::linux_host::menu_label::kScheme, scheme_title(s, active_scheme)).c_str()), "",
      ibus_text_new_from_static_string(scheme_languages_offered ? "选择中文、日语、韩语、越南语或藏文输入方案"
                                                                : "选择中文输入方案"),
      s.focused && !s.blocked && !menu_save_pending, TRUE, PROP_STATE_UNCHECKED, nullptr);
  auto scheme_menu = ibus_prop_list_new();
  if (scheme_languages_offered) {
    ibus_prop_list_append(scheme_menu, ibus_property_new(
        "Scheme/Chinese", PROP_TYPE_RADIO,
        ibus_text_new_from_static_string("中文"), "",
        ibus_text_new_from_static_string("使用当前中文方案"), !menu_save_pending, TRUE,
        chinese_scheme ? PROP_STATE_CHECKED : PROP_STATE_UNCHECKED, nullptr));
    for (const auto &[value, name, tooltip, checked] : scheme_languages) {
      if (!msime::linux_host::edition_offers_scheme(value)) continue;
      ibus_prop_list_append(scheme_menu, ibus_property_new(
          name, PROP_TYPE_RADIO,
          ibus_text_new_from_string(scheme_title(s, value).c_str()), "",
          ibus_text_new_from_static_string(tooltip), !menu_save_pending, TRUE,
          checked ? PROP_STATE_CHECKED : PROP_STATE_UNCHECKED, nullptr));
    }
    // The input languages and the Chinese schemes are two radio groups; without the rule ibus-ui-gtk3 joins them and marks only one of the two checked entries.
    ibus_prop_list_append(scheme_menu, menu_separator("Scheme/Separator"));
  }
  // Cantonese, Zhuyin and Stroke are offered only when their dictionary is installed: host-api would fall back from each of them without it.
  for (const char *value : msime::linux_host::kSchemeMenuOrder) {
    if (!msime::linux_host::scheme::IsChinese(msime::linux_host::scheme_number(value)) || !scheme_offered(value)) continue;
    auto item = ibus_property_new(
        scheme_property_key(value), PROP_TYPE_RADIO,
        ibus_text_new_from_string(scheme_title(s, value).c_str()), "",
        ibus_text_new_from_static_string("直接选择中文输入方案"), !menu_save_pending, TRUE,
        chinese_scheme && active_scheme == value ? PROP_STATE_CHECKED : PROP_STATE_UNCHECKED,
        nullptr);
    ibus_prop_list_append(scheme_menu, item);
  }
  ibus_property_set_sub_props(scheme, scheme_menu);
  // 不带双拼的版本（五笔版）隐藏双拼键位方案。
  auto profile = ibus_property_new(
      "ShuangpinProfile", PROP_TYPE_MENU,
      ibus_text_new_from_static_string("双拼方案"), "",
      ibus_text_new_from_static_string("选择双拼键位方案"),
      s.focused && !s.blocked && !menu_save_pending,
      msime::linux_host::edition_offers_scheme("shuangpin"), PROP_STATE_UNCHECKED, nullptr);
  auto profile_menu = ibus_prop_list_new();
  const auto configured_profile = s.shuangpin_profile_override.value_or(
      configured.at("preferences").value("shuangpin_profile", "xiaohe"));
  for (const auto &[value, label] : msime::linux_host::kShuangpinProfileNames) {
    auto item = ibus_property_new(
        (std::string("ShuangpinProfile/") + value).c_str(), PROP_TYPE_RADIO,
        ibus_text_new_from_static_string(label), "",
        ibus_text_new_from_static_string("切换双拼键位方案"), !menu_save_pending, TRUE,
        configured_profile == value ? PROP_STATE_CHECKED : PROP_STATE_UNCHECKED,
        nullptr);
    ibus_prop_list_append(profile_menu, item);
  }
  ibus_property_set_sub_props(profile, profile_menu);
  // 顶层按 macOS 输入法菜单的顺序排（InputController.mm 的 `menu`）：中文输入、英文候选模式；繁体输出、全角字符、中文标点、显示译文；输入方案、主题；显示工具栏（与紧跟的「工具栏」子菜单）、表情面板、云剪贴板、云词库、屏幕键盘、手写、语音；设置、关于。各组之间用分隔线隔开。macOS 的「中文输入」「英文输入」是一对单选，这里仍是一个 InputMode 开关（勾选即中文）：它同时是面板显示 中/英 的那个属性，激活协议也被面板和测试依赖。macOS 菜单之后才是 Linux 独有的入口：词库…、随会话变化的候选操作、九键拼音和剪贴板，再是三个选项子菜单和「桌面工具」。嵌套不改变键，激活与下面按键更新都不受影响。
  std::vector<IBusProperty *> top_panel_actions, footer_panel_actions, extra_panel_actions;
  for (const auto &action : desktop_panel_actions) {
    if (!desktop_panel_offered(action)) continue;
    if (action.slot == DesktopPanelSlot::Top) top_panel_actions.push_back(desktop_panel_property(engine, action));
    else if (action.slot == DesktopPanelSlot::Footer) footer_panel_actions.push_back(desktop_panel_property(engine, action));
    else if (action.slot == DesktopPanelSlot::Extra) extra_panel_actions.push_back(desktop_panel_property(engine, action));
  }
  auto toolbar_enabled = toolbar_enabled_property(engine);
  if (registration) {
    auto properties = ibus_prop_list_new();
    ibus_prop_list_append(properties, property);
    ibus_prop_list_append(properties, english_mode);
    ibus_prop_list_append(properties, menu_separator("Separator/Mode"));
    ibus_prop_list_append(properties, traditional);
    ibus_prop_list_append(properties, character_mode);
    ibus_prop_list_append(properties, punctuation);
    ibus_prop_list_append(properties, translations);
    ibus_prop_list_append(properties, menu_separator("Separator/Switches"));
    ibus_prop_list_append(properties, scheme);
    ibus_prop_list_append(properties, global_theme_property);
    ibus_prop_list_append(properties, menu_separator("Separator/Scheme"));
    ibus_prop_list_append(properties, toolbar_enabled);
    ibus_prop_list_append(properties, toolbar);
    for (auto *action : top_panel_actions) ibus_prop_list_append(properties, action);
    ibus_prop_list_append(properties, voice);
    ibus_prop_list_append(properties, voice_cancel_property);
    ibus_prop_list_append(properties, menu_separator("Separator/Tools"));
    for (auto *action : footer_panel_actions) ibus_prop_list_append(properties, action);
    ibus_prop_list_append(properties, menu_separator("Separator/Design"));
    for (auto *action : extra_panel_actions) ibus_prop_list_append(properties, action);
    ibus_prop_list_append(properties, candidate_actions(engine));
    ibus_prop_list_append(properties, nine_key_spellings_property);
    ibus_prop_list_append(properties, clipboard);
    ibus_prop_list_append(properties, menu_group(
        "Group/Input", "输入选项", "方案细节、混合候选与按键选项",
        {profile, helpcode_property, helpcode_schema, english, symbol_candidates_property, emoji, kaomoji, cloud,
         nine_key_property, number_row_property, word_character_property, local_modes_property}));
    ibus_prop_list_append(properties, menu_group(
        "Group/Punctuation", "标点与翻译", "标点细节与候选翻译",
        {smart_punctuation, smart_repeat, paired, punctuation_lock, menu_separator("Group/Punctuation/Separator"),
         sentence_translation, translation_language}));
    ibus_prop_list_append(properties, menu_group(
        "Group/Candidate", "候选与词频", "候选窗口、编码显示与词频学习",
        {layout_property, page_size_property, theme_property, preedit_property, shuangpin_preedit_property,
         reading_property, wubi_code_hint_property, wubi_auto_commit_unique_property,
         menu_separator("Group/Candidate/Separator"), learning_property,
         frequency_property, frequency_trigger_property, frequency_step_property}));
    ibus_prop_list_append(properties, desktop_tools_property(engine));
    ibus_engine_register_properties(engine, properties);
  } else {
    ibus_engine_update_property(engine, property);
    ibus_engine_update_property(engine, english_mode);
    ibus_engine_update_property(engine, character_mode);
    ibus_engine_update_property(engine, punctuation);
    ibus_engine_update_property(engine, translations);
    update_menu_property(engine, scheme);
    update_menu_property(engine, global_theme_property);
    ibus_engine_update_property(engine, toolbar_enabled);
    for (auto *list : {&top_panel_actions, &footer_panel_actions, &extra_panel_actions})
      for (auto *action : *list) ibus_engine_update_property(engine, action);
    ibus_engine_update_property(engine, voice);
    ibus_engine_update_property(engine, voice_cancel_property);
    ibus_engine_update_property(engine, vocabulary_due_property(engine));
    ibus_engine_update_property(engine, candidate_actions(engine));
    ibus_engine_update_property(engine, nine_key_spellings_property);
    ibus_engine_update_property(engine, clipboard);
    ibus_engine_update_property(engine, profile);
    ibus_engine_update_property(engine, helpcode_property);
    update_menu_property(engine, helpcode_schema);
    ibus_engine_update_property(engine, traditional);
    ibus_engine_update_property(engine, english);
    ibus_engine_update_property(engine, symbol_candidates_property);
    ibus_engine_update_property(engine, emoji);
    ibus_engine_update_property(engine, kaomoji);
    ibus_engine_update_property(engine, cloud);
    ibus_engine_update_property(engine, nine_key_property);
    ibus_engine_update_property(engine, number_row_property);
    ibus_engine_update_property(engine, word_character_property);
    ibus_engine_update_property(engine, local_modes_property);
    ibus_engine_update_property(engine, smart_punctuation);
    ibus_engine_update_property(engine, smart_repeat);
    ibus_engine_update_property(engine, paired);
    ibus_engine_update_property(engine, punctuation_lock);
    ibus_engine_update_property(engine, sentence_translation);
    ibus_engine_update_property(engine, translation_language);
    ibus_engine_update_property(engine, layout_property);
    ibus_engine_update_property(engine, page_size_property);
    ibus_engine_update_property(engine, theme_property);
    ibus_engine_update_property(engine, preedit_property);
    ibus_engine_update_property(engine, shuangpin_preedit_property);
    ibus_engine_update_property(engine, reading_property);
    ibus_engine_update_property(engine, wubi_code_hint_property);
    ibus_engine_update_property(engine, wubi_auto_commit_unique_property);
    ibus_engine_update_property(engine, learning_property);
    ibus_engine_update_property(engine, frequency_property);
    ibus_engine_update_property(engine, frequency_trigger_property);
    ibus_engine_update_property(engine, frequency_step_property);
    update_menu_property(engine, toolbar);
    ibus_engine_update_property(engine, desktop_tools_property(engine));
  }
}
struct CandidateHideRequest {
  IBusEngine *engine;
  std::shared_ptr<std::atomic_bool> alive;
  uint64_t serial;
};

gboolean apply_candidate_hide(gpointer data) {
  auto *request = static_cast<CandidateHideRequest *>(data);
  if (!request->alive->load())
    return G_SOURCE_REMOVE;
  auto &s = state(request->engine);
  if (s.candidate_hide_serial != request->serial)
    return G_SOURCE_REMOVE;
  s.candidate_hide_source = 0;
  ibus_engine_hide_lookup_table(request->engine);
  ibus_engine_hide_auxiliary_text(request->engine);
  s.rendered_view = nullptr;
  s.rendered_candidates = Json::array();
  s.rendered_scheme = 255;
  s.rendered_session = 0;
  publish_candidate_properties(request->engine);
  return G_SOURCE_REMOVE;
}

void destroy_candidate_hide_request(gpointer data) {
  auto *request = static_cast<CandidateHideRequest *>(data);
  g_object_unref(request->engine);
  delete request;
}

void cancel_candidate_hide(IBusEngine *engine) {
  auto &s = state(engine);
  ++s.candidate_hide_serial;
  if (s.candidate_hide_source) {
    const auto source = s.candidate_hide_source;
    s.candidate_hide_source = 0;
    g_source_remove(source);
  }
}

void schedule_candidate_hide(IBusEngine *engine) {
  auto &s = state(engine);
  cancel_candidate_hide(engine);
  const auto serial = s.candidate_hide_serial;
  auto *request = new CandidateHideRequest{
      IBUS_ENGINE(g_object_ref(engine)), s.alive, serial};
  s.candidate_hide_source = g_timeout_add_full(
      G_PRIORITY_DEFAULT, 24, apply_candidate_hide, request,
      destroy_candidate_hide_request);
}

void clear(IBusEngine *engine) {
  cancel_candidate_hide(engine);
  hide_shuangpin_keymap();
  auto &s = state(engine);
  // 会话的每条出口都收起右键自绘菜单（focus_out、禁用、会话重建都经过 clear）。
  s.candidate_menu.release();
  if (s.translation_candidates_active && s.translation_saved_view.is_object())
    s.view = std::move(s.translation_saved_view);
  s.translation_candidates_active = false;
  s.translation_saved_view = nullptr;
  s.translation_options.clear();
  s.translation_page = 0;
  s.translation_cursor = 0;
  s.smart_punctuation_inline_preedit.clear();
  ibus_engine_update_preedit_text_with_mode(
      engine, ibus_text_new_from_static_string(""), 0, FALSE,
      IBUS_ENGINE_PREEDIT_CLEAR);
  ibus_engine_hide_lookup_table(engine);
  ibus_engine_hide_auxiliary_text(engine);
  s.rendered_view = nullptr;
  s.rendered_candidates = Json::array();
  s.rendered_scheme = 255;
  s.rendered_session = 0;
  publish_candidate_properties(engine);
}
// 中英模式切换时，「跟随」让英文模式用英文标点，中文模式恢复已保存的起始标点；固定锁定值保持不变。切换会取消 Ctrl+. 的临时选择，但不改偏好文件。要在 open() 之后调用，因为新会话从偏好重建标点状态。
void resync_punctuation_for_mode(IBusEngine *engine) {
  auto &s = state(engine);
  s.english_punctuation = {};
  s.english_chinese_punctuation = false;
  if (s.punctuation_lock != "follow")
    return;
  s.punctuation_override.reset();
  s.chinese_punctuation = s.input_enabled &&
                          configured.at("preferences").value("chinese_punctuation", true);
  if (s.session && s.session_chinese_punctuation != s.chinese_punctuation) {
    s.view = response(
        msime_client_set_chinese_punctuation(s.session, s.chinese_punctuation));
    s.session_chinese_punctuation = s.chinese_punctuation;
  }
}
void sync_global_input_mode(IBusEngine *engine) {
  auto &s = state(engine);
  if (!s.mode_scope_global || !global_input_enabled || s.app_rule_active ||
      s.input_enabled == *global_input_enabled)
    return;
  if (!*global_input_enabled && s.voice_active)
    voice_cancel(engine);
  s.invalidate_providers();
  if (!*global_input_enabled && s.session)
    apply(engine, msime_client_command(s.session, MSIME_COMMIT_RAW));
  s.input_enabled = *global_input_enabled;
  s.open();
  resync_punctuation_for_mode(engine);
  if (s.session)
    apply(engine, s.focus_session(s.input_enabled));
  clear(engine);
  publish_mode(engine);
}
[[maybe_unused]] void publish_input_enabled(IBusEngine *engine, bool enabled) {
  auto property = ibus_property_new(
      "InputEnabled", PROP_TYPE_TOGGLE,
      ibus_text_new_from_static_string("输入启用"), "",
      ibus_text_new_from_static_string("启用或停用当前 Linux 输入会话"), TRUE,
      TRUE, enabled ? PROP_STATE_CHECKED : PROP_STATE_UNCHECKED, nullptr);
  ibus_engine_update_property(engine, property);
}
[[maybe_unused]] void publish_punctuation(IBusEngine *engine, bool enabled) {
  auto property = ibus_property_new(
      "ChinesePunctuation", PROP_TYPE_TOGGLE,
      ibus_text_new_from_static_string("中文标点"), "",
      ibus_text_new_from_static_string("启用中文标点转换"), TRUE, TRUE,
      enabled ? PROP_STATE_CHECKED : PROP_STATE_UNCHECKED, nullptr);
  ibus_engine_update_property(engine, property);
}
[[maybe_unused]] void publish_character_width(IBusEngine *engine, bool fullwidth) {
  auto property = ibus_property_new(
      "CharacterWidth", PROP_TYPE_TOGGLE, ibus_text_new_from_static_string("全角字符"), "",
      ibus_text_new_from_static_string("切换 ASCII 字符的全角/半角输出"), TRUE, TRUE,
      fullwidth ? PROP_STATE_CHECKED : PROP_STATE_UNCHECKED, nullptr);
  ibus_engine_update_property(engine, property);
}
[[maybe_unused]] void publish_expressive(IBusEngine *engine, const State &s) {
  const auto preferences = configured.at("preferences").value("mixed_input", Json::object());
  const auto value = [&](const std::optional<bool> &override_value,
                         const char *key, bool fallback) {
    return override_value.value_or(preferences.value(key, fallback));
  };
  for (const auto &[name, label, key, fallback] : {
           std::tuple<const char *, const char *, const char *, bool>{
               "EnglishCandidates", "英文候选", "english", true},
           {"EmojiCandidates", "Emoji候选", "emoji", true},
           {"KaomojiCandidates", "颜文字候选", "kaomoji", false},
           {"SymbolCandidates", "符号候选", "symbols", true}}) {
    const auto &override_value = std::string(key) == "english"
                                     ? s.english_override
                                     : std::string(key) == "emoji"
                                           ? s.emoji_override
                                           : std::string(key) == "kaomoji"
                                                 ? s.kaomoji_override
                                                 : s.symbol_override;
    auto property = ibus_property_new(
        name, PROP_TYPE_TOGGLE, ibus_text_new_from_string(label), "",
        ibus_text_new_from_static_string("在中文方案中补充表达候选"), !menu_save_pending, TRUE,
        value(override_value, key, fallback) ? PROP_STATE_CHECKED
                                              : PROP_STATE_UNCHECKED,
        nullptr);
    ibus_engine_update_property(engine, property);
    }
}
// A composition is drawn single-underlined, the IBus convention and what the Fcitx5 host does with TextFormatFlag::Underline; it is this platform's form of the dotted TF_LS_DOT attribute Windows gives its composition. Empty text and the clear paths carry no attribute.
void underline_preedit(IBusText *text, guint length) {
  if (length == 0)
    return;
  ibus_text_append_attribute(text, IBUS_ATTR_TYPE_UNDERLINE,
                             IBUS_ATTR_UNDERLINE_SINGLE, 0,
                             static_cast<gint>(length));
}
// 候选页上方的辅助行：候选预编辑显示拼音时的拼音、本地模式、光标后编辑生效时的「候选编辑：光标后」、打字连击（有的时候），页码排在最后。GNOME Shell 和 IBus 面板把这一行左对齐画成一个标签，页码放在最前面会挡在拼音前头；macOS 首行把「1 / 3」靠右画在拼音后面，这里照那个顺序排。提示排在连击前面，连击数随按键变宽变窄时提示不跟着挪（CaretEditSuffix.h）。
std::string candidate_aux_text(IBusEngine *engine, const Json &view) {
  std::string aux;
  const auto append = [&aux](const std::string &part) {
    if (part.empty()) return;
    if (!aux.empty()) aux += "  · ";
    aux += part;
  };
  if (state(engine).candidate_preedit_style == "pinyin") {
    const auto candidate_preedit = view.value("preedit", std::string{});
    if (!candidate_preedit.empty()) {
      const auto editing_text = view.value("editing_text", std::string{});
      const auto caret = view.value("caret_position", editing_text.size());
      const auto preedit_caret = view.find("preedit_caret");
      append(msime::linux_host::candidate_preedit_with_caret(
          candidate_preedit, editing_text, caret,
          preedit_caret != view.end() && preedit_caret->is_number_unsigned()
              ? std::optional<std::size_t>(preedit_caret->get<std::size_t>())
              : std::nullopt));
    }
  }
  const auto mode = view.at("local_mode").get<std::string>();
  if (const char *label = msime::linux_host::candidate_local_mode_label(mode)) append(label);
  msime::linux_host::append_caret_edit_suffix_hint(aux, msime::linux_host::caret_edit_suffix(view), "  · ");
  append(msime::linux_host::typing_combo_label(state(engine).typing_combo));
  if (state(engine).show_candidate_page_number)
    append(msime::linux_host::candidate_page_indicator(view.at("page").get<size_t>(),
                                                        view.at("page_count").get<size_t>()));
  return aux;
}
// 语音浮层事件源所属的引擎及其存活标记：比引擎活得久的事件源看到标记已清除，就移除自己，不碰已释放的状态。
struct WaveOverlaySource {
  IBusEngine *engine;
  std::shared_ptr<std::atomic_bool> alive;
};
void delete_wave_overlay_source(gpointer data) { delete static_cast<WaveOverlaySource *>(data); }
void sync_wave_overlay_sources(IBusEngine *engine);
// 波形的一帧（16 ms）：波形条向最新的麦克风音量移动，浮层重画。
gboolean wave_overlay_frame(gpointer data) {
  auto *source = static_cast<WaveOverlaySource *>(data);
  if (!source->alive->load())
    return G_SOURCE_REMOVE;
  auto &s = state(source->engine);
  if (!s.wave_overlay_visible || !s.wave_overlay_surface || !s.wave_overlay_surface->animates() ||
      !s.wave_overlay.animates()) {
    s.wave_overlay_timer = 0;
    return G_SOURCE_REMOVE;
  }
  s.wave_overlay.advance(static_cast<double>(g_get_monotonic_time()) / G_USEC_PER_SEC);
  // `update()` 还会读取 Xlib 或 libwayland 已经排进队列的指针和 expose 事件。
  s.wave_overlay_surface->update(s.wave_overlay);
  return G_SOURCE_CONTINUE;
}
// 浮层的显示连接可读了：操作按钮上的点击或 expose 现在就处理，不等下一次重画。
gboolean wave_overlay_events(gint, GIOCondition condition, gpointer data) {
  auto *source = static_cast<WaveOverlaySource *>(data);
  if (!source->alive->load())
    return G_SOURCE_REMOVE;
  auto &s = state(source->engine);
  if (!s.wave_overlay_visible || !s.wave_overlay_surface ||
      (condition & (G_IO_ERR | G_IO_HUP | G_IO_NVAL))) {
    s.wave_overlay_watch = 0;
    s.wave_overlay_watch_fd = -1;
    return G_SOURCE_REMOVE;
  }
  s.wave_overlay_surface->dispatch_events();
  return G_SOURCE_CONTINUE;
}
// 按屏幕上的实际情况启停波形动画和事件监听：画出来的浮层显示波形时跑动画，只要画出来的浮层在显示就监听。辅助文本回退两者都不需要。
void sync_wave_overlay_sources(IBusEngine *engine) {
  auto &s = state(engine);
  auto *surface = s.wave_overlay_surface.get();
  const bool shown = surface && s.wave_overlay_visible;
  const bool animate = shown && surface->animates() && s.wave_overlay.animates();
  if (animate && !s.wave_overlay_timer) {
    s.wave_overlay_timer = g_timeout_add_full(
        G_PRIORITY_DEFAULT, msime::linux_host::kWaveOverlayFrameMilliseconds, wave_overlay_frame,
        new WaveOverlaySource{engine, s.alive}, delete_wave_overlay_source);
  } else if (!animate && s.wave_overlay_timer) {
    g_source_remove(s.wave_overlay_timer);
    s.wave_overlay_timer = 0;
    // 下一段波形从圆点开始，与 macOS 在动画停止时复位波形条一样。
    s.wave_overlay.levels.fill(0.0f);
  }
  const int fd = shown ? surface->event_fd() : -1;
  if (fd != s.wave_overlay_watch_fd) {
    if (s.wave_overlay_watch)
      g_source_remove(s.wave_overlay_watch);
    s.wave_overlay_watch = 0;
    s.wave_overlay_watch_fd = fd;
    if (fd >= 0)
      s.wave_overlay_watch = g_unix_fd_add_full(G_PRIORITY_DEFAULT, fd, G_IO_IN, wave_overlay_events,
                                                new WaveOverlaySource{engine, s.alive},
                                                delete_wave_overlay_source);
  }
}
// 按 `s.wave_overlay` 显示或重画语音浮层。
void present_wave_overlay(IBusEngine *engine) {
  auto &s = state(engine);
  if (!s.wave_overlay_surface)
    return;
  if (s.wave_overlay_visible)
    s.wave_overlay_surface->update(s.wave_overlay);
  else
    s.wave_overlay_visible = s.wave_overlay_surface->show(s.wave_overlay);
  sync_wave_overlay_sources(engine);
}
void hide_wave_overlay(IBusEngine *engine) {
  auto &s = state(engine);
  if (s.wave_overlay_surface && s.wave_overlay_visible)
    s.wave_overlay_surface->hide();
  s.wave_overlay_visible = false;
  sync_wave_overlay_sources(engine);
}
void render(IBusEngine *engine, const Json &view) {
  state(engine).smart_punctuation_inline_preedit.clear();
  sync_shuangpin_keymap(engine, view);
  sync_vocabulary_row(engine);
  // 每一帧渲染都收起右键自绘菜单：选择动作、翻页或输入变化都会触发渲染，菜单与组字一起消失。
  state(engine).candidate_menu.release();
  const bool hide_pending = state(engine).candidate_hide_source != 0;
  cancel_candidate_hide(engine);
  // Engine caret offsets refer to ASCII editing_text, never the display
  // preedit.
  const auto style = state(engine).preedit_style;
  if (state(engine).voice_active) {
    auto &s = state(engine);
    const auto voice_length =
        static_cast<guint>(g_utf8_strlen(s.voice_preedit.c_str(), -1));
    auto voice_text = ibus_text_new_from_string(s.voice_preedit.c_str());
    underline_preedit(voice_text, voice_length);
    ibus_engine_update_preedit_text_with_mode(
        engine, voice_text, voice_length, !s.voice_preedit.empty(),
        IBUS_ENGINE_PREEDIT_CLEAR);
    ibus_engine_hide_lookup_table(engine);
    // The cancelled hide would have taken the auxiliary line down with the list; the line is otherwise left alone, because the input mode hint may be showing on it.
    if (hide_pending)
      ibus_engine_hide_auxiliary_text(engine);
    s.rendered_candidates = Json::array();
    s.rendered_scheme = 255;
    s.rendered_session = 0;
    s.rendered_view = nullptr;
    publish_candidate_properties(engine);
    s.wave_overlay.status = s.voice_phase;
    s.wave_overlay.listening = !s.voice_phase.empty() && !s.voice_stopping;
    s.wave_overlay.locked = s.voice_space_locked && s.wave_overlay.listening;
    if (s.wave_overlay_dismissed || s.voice_phase.empty())
      hide_wave_overlay(engine);
    else
      present_wave_overlay(engine);
    return;
  }
  // 浮层画出的失败提示在用户继续打字时保持不动，与 macOS 和 Fcitx5 宿主一样；Esc、焦点变化、下一次录音或六秒到期会收起它。如果提示显示在辅助行上，就把这一行让回给候选。
  if (auto &s = state(engine); s.wave_overlay_visible &&
      !(s.wave_overlay.failure && s.wave_overlay_surface && s.wave_overlay_surface->animates()))
    hide_wave_overlay(engine);
  // 临时译文页只在它自己画出的那一页上有效（render_translation_candidates 给它的视图带上 translation_page）。别的视图画上来，例如菜单改每页候选数、异步到达的译文或云候选、偏好更新换掉了 s.view，译文页就已经不在面板上了：丢掉它的状态，也不恢复保存的视图，之后的点选、数字键和 Esc 才作用于面板上真正显示的候选，而不是按一页已经不在的译文去选，或者把一份过时的视图恢复回来。
  if (state(engine).translation_candidates_active && !view.contains("translation_page")) {
    auto &s = state(engine);
    s.translation_candidates_active = false;
    s.translation_saved_view = nullptr;
    s.translation_options.clear();
    s.translation_page = 0;
    s.translation_cursor = 0;
  }
  // 整句改字：不管预编辑样式，行内显示已选的词加改好的整句，光标在焦点字前；焦点那一段用双下划线，其余单下划线，IBus 按 Unicode 标量计位置。
  const auto conversion = msime::linux_host::conversion_preedit(view);
  if (conversion.active) {
    auto conversion_text = ibus_text_new_from_string(conversion.text.c_str());
    const auto length = static_cast<guint>(msime::linux_host::utf8_scalar_count(conversion.text));
    const auto focus_start = static_cast<guint>(conversion.caret_scalars);
    const auto focus_end = static_cast<guint>(conversion.focus_end_scalars);
    if (focus_start > 0)
      ibus_text_append_attribute(conversion_text, IBUS_ATTR_TYPE_UNDERLINE, IBUS_ATTR_UNDERLINE_SINGLE, 0, static_cast<gint>(focus_start));
    if (focus_end > focus_start)
      ibus_text_append_attribute(conversion_text, IBUS_ATTR_TYPE_UNDERLINE, IBUS_ATTR_UNDERLINE_DOUBLE, static_cast<gint>(focus_start), static_cast<gint>(focus_end));
    if (length > focus_end)
      ibus_text_append_attribute(conversion_text, IBUS_ATTR_TYPE_UNDERLINE, IBUS_ATTR_UNDERLINE_SINGLE, static_cast<gint>(focus_end), static_cast<gint>(length));
    ibus_engine_update_preedit_text_with_mode(engine, conversion_text, focus_start, TRUE, IBUS_ENGINE_PREEDIT_CLEAR);
  } else {
    // 韩文、注音、越南文或藏文的组字是用户已经写下的文字，所以不论预编辑样式如何，都按拼音样式内嵌显示，光标在末尾：在候选列表打开之前没有候选窗可以显示它。客户端失焦时 IBus 会自己上屏 COMMIT 模式的预编辑，打开的组字就是这样到达被离开的客户端的（见 focus_out）。
    const int rules_scheme = msime::linux_host::scheme_rules(view);
    const bool always_inline = rules_scheme >= 0 && msime::linux_host::scheme::AlwaysInlinePreedit(rules_scheme);
    auto text = style == "pinyin" || always_inline ? view.at("preedit").get<std::string>()
                                                   : view.at("editing_text").get<std::string>();
    auto caret = view.at("caret_position").get<size_t>();
    // The check is about the letters the Engine produced, so it runs before the kana replace them
    // below; run after, it rejected every Japanese composition in the raw style. An inline composition is not the raw letters (a Vietnamese word is not ASCII).
    if (style == "raw" && !always_inline && (caret > text.size() ||
        std::any_of(text.begin(), text.end(),
                    [](unsigned char c) { return c < 0x20 || c > 0x7e; })))
      throw std::runtime_error("Invalid editing text");
    // A Japanese composition is かな, not the letters that produced it; see PhrasePreedit.h for the
    // one case that keeps the letters.
    const auto reading = view.value("reading", std::string{});
    if (msime::linux_host::composition_shows_reading(
            reading, caret, view.value("editing_text", std::string{}).size())) {
      text = reading;
      caret = reading.size();
    } else if (style == "raw" && !always_inline) {
      // 按键原文里没有辅助码前导键，画原文时插回去，光标跟着后移（#10731）。
      msime::linux_host::insert_helpcode_trigger(view, text, caret);
    }
    // A phrase being assembled leads the reading, exactly as the reference draws
    // `word_for_creating_word`, so the piece the user has already picked is on screen instead of
    // being committed into the document a fragment at a time. It is prepended after the check above,
    // which is about the reading the Engine produced: the piece is Han text and asking it to be
    // printable ASCII would reject every phrase.
    const auto phrase_prefix = view.value("phrase_prefix", std::string{});
    const auto composed = msime::linux_host::compose_phrase_preedit(phrase_prefix, text, caret);
    text = composed.text;
    // IBus counts the cursor in Unicode scalars, and the piece is not ASCII.
    auto preedit_text = ibus_text_new_from_string(text.c_str());
    const auto preedit_length = static_cast<guint>(composed.scalars);
    const auto prefix_length = static_cast<guint>(composed.prefix_scalars);
    // 正在组词时，已选的那一段单下划线，还在输入的读音双下划线（phrase_preedit_has_clauses），和上面整句改字的焦点子句同一种画法。没有已选段时整段照旧单下划线。
    if ((style != "empty" || always_inline) && msime::linux_host::phrase_preedit_has_clauses(composed)) {
      ibus_text_append_attribute(preedit_text, IBUS_ATTR_TYPE_UNDERLINE, IBUS_ATTR_UNDERLINE_SINGLE, 0,
                                 static_cast<gint>(prefix_length));
      ibus_text_append_attribute(preedit_text, IBUS_ATTR_TYPE_UNDERLINE, IBUS_ATTR_UNDERLINE_DOUBLE,
                                 static_cast<gint>(prefix_length), static_cast<gint>(preedit_length));
    } else if (style != "empty" || always_inline) {
      underline_preedit(preedit_text, preedit_length);
    }
    const bool show_inline = (style != "empty" || always_inline) && !text.empty();
    ibus_engine_update_preedit_text_with_mode(
        engine, preedit_text,
        static_cast<guint>(style == "raw" && !always_inline
                               ? composed.caret_scalars
                               : msime::linux_host::utf8_scalar_count(text)),
        show_inline, always_inline ? IBUS_ENGINE_PREEDIT_COMMIT : IBUS_ENGINE_PREEDIT_CLEAR);
    if (show_inline && state(engine).smart_punctuation &&
        !state(engine).blocked && !state(engine).private_input)
      state(engine).smart_punctuation_inline_preedit = std::move(text);
  }
  // 云候选的占位席位（来源 15）选不中，不画也不占序号：它后面每一行的数字都往前挪一位（CandidateSources.h）。这里画出来的就是这一页看得见的行，`rendered_candidates` 也存这一份，点选、数字键和右键动作都按它。
  const auto candidates =
      msime::linux_host::visible_page(view.at("candidates"));
  if (candidates.empty()) {
    auto &s = state(engine);
    const bool had_candidates = s.rendered_candidates.is_array() &&
                                !s.rendered_candidates.empty();
    s.rendered_candidates = Json::array();
    s.rendered_scheme = 255;
    s.rendered_session = 0;
    s.rendered_view = nullptr;
    publish_candidate_properties(engine);
    // The auxiliary line goes down with the list, never ahead of it: hiding it alone shrinks a window that is still showing, and GNOME then moves a window above the cursor to below it before the list hides.
    if (had_candidates) {
      schedule_candidate_hide(engine);
    } else {
      ibus_engine_hide_lookup_table(engine);
      ibus_engine_hide_auxiliary_text(engine);
    }
    return;
  }
  const auto auxiliary = candidate_aux_text(engine, view);
  ibus_engine_update_auxiliary_text(
      engine, ibus_text_new_from_string(auxiliary.c_str()), !auxiliary.empty());
  auto table = ibus_lookup_table_new(static_cast<guint>(candidates.size()), 0,
                                     TRUE, FALSE);
  ibus_lookup_table_set_orientation(table, state(engine).candidate_orientation);
  const auto lookup = msime::linux_host::GnomeLookupPage::for_panel(
      candidate_panel_is_gnome_shell(), state(engine).show_candidate_page_number,
      view.value("page", size_t{0}), view.value("page_count", size_t{0}), candidates.size());
  for (size_t i = 0; i < lookup.prefix; ++i)
    ibus_lookup_table_append_candidate(table, ibus_text_new_from_static_string(""));
  size_t cursor = 0;
  const auto caret_edit = msime::linux_host::caret_edit_suffix(view);
  for (size_t index = 0; index < candidates.size(); ++index) {
    // 只是这一行画出来的样子：纠错标注档位去掉的星号和原始拼写不影响 rendered_candidates，点选仍按候选身份。
    const auto candidate = msime::linux_host::candidate_for_correction_display(
        candidates.at(index), view, state(engine).candidate_correction_display);
    auto value = candidate.at("text").get<std::string>();
    // 光标后编辑里首选开头固定的那几个字画淡（下面的 dim_end）。字数取自原文的前缀，简繁转换之后再按这一行显示出来的字数截一次，区间不会越出这一行。
    const auto dim_scalars = msime::linux_host::caret_edit_dim_scalars(caret_edit, candidate);
    if (candidate.value("corrected", false))
      value += "*";
    // The gloss is kept apart until the row is converted, so its character range is known for a skin's translation colour.
    std::string gloss;
    const auto &engine_state = state(engine);
    const bool show_translations =
        engine_state.candidate_translations ||
        (engine_state.candidate_english_gloss &&
         engine_state.translation_target_language == "en") ||
        candidate.value("id", Json::object()).value("generation", uint64_t{0}) ==
            engine_state.sentence_translation_generation;
    // A Hanja row's 훈음 opens the gloss whatever the translation settings say, so it reads as the row's secondary line rather than as part of the candidate; a translation follows it. IBus has no second line, and the gloss is display text only: the row is chosen by index.
    const auto hanja_gloss = msime::linux_host::korean_hanja_gloss(view, candidate);
    if (!hanja_gloss.empty() && hanja_gloss.size() <= 4096 && value.size() <= 4096)
      gloss = " · " + hanja_gloss;
    if (show_translations && !engine_state.translation_reset_pending &&
        candidate.contains("translation") && !candidate.at("translation").is_null()) {
      auto translation = candidate.at("translation").get<std::string>();
      // IBus lookup rows are plain text; preserve the candidate and expose the optional gloss without allowing an oversized provider result to destabilize the panel.
      // 打开「显示读音」时，音标接在它那一行释义后面（IBus 的候选行没有第二行，CandidatePronunciation.h）。
      const auto pronunciation = engine_state.pronunciations.candidate(
          candidate.at("text").get<std::string>(), translation,
          engine_state.candidate_pronunciation
              ? std::vector<std::string>{engine_state.translation_target_language}
              : std::vector<std::string>{});
      if (!translation.empty() && translation.size() <= 4096 &&
          value.size() <= 4096)
        gloss += " · " + msime::linux_host::candidate_gloss_inline_readings(translation, pronunciation);
    }
    std::string tail;
    // Engine 候选来源 12 是 AI 占位行，来源 15 是云候选占位行，下面都画成次要色。
    const auto source = candidate.value("source", 0);
    const bool online_placeholder = source == 12 || source == 15;
    const auto fixed_position = candidate.value("fixed_position", 0);
    // macOS 只用 #379AD3 的字色标出固定排位的行。GNOME Shell 等面板不认 IBus 的颜色属性，所以行尾仍留「固定 N」文字，颜色画不出来时也看得出这一行被固定了。
    tail += msime::linux_host::candidate_fixed_position_marker(
        static_cast<std::uint64_t>(std::max(0, fixed_position)));
    const auto annotation = candidate.value("annotation", std::string{});
    // In / and @ the annotation is the command title or the place's province and city, part of the row rather than a reading aid, so the helpcode switch does not hide it. The other local modes (super jianpin, quick phrase and the rest) still carry helpcodes there and follow it.
    // 五笔方案的注释由引擎决定：「五笔剩余编码」关掉时引擎不再给五笔原生候选附编码，拼音来的候选（混输拼音、`z` 反查）照旧附，与其他五个宿主相同（#10790），所以这里不再按这个开关整段隐藏；五笔方案的 show_helpcode_in_candidate_window 恒为真。
    const auto local_mode = view.value("local_mode", std::string("none"));
    const bool local_mode_annotation =
        local_mode == "command" || local_mode == "mention";
    // A Hanja row's annotation is its 훈음, already drawn in the gloss above.
    // 注释括起来紧贴候选字，云和 AI 角标隔一个空格跟在后面，与 macOS 候选窗和 Fcitx5 宿主的写法相同（CandidateRowText.h）。
    if (!annotation.empty() && hanja_gloss.empty() &&
        (local_mode_annotation || state(engine).show_helpcode_in_candidate_window))
      value += msime::linux_host::candidate_annotation_text(annotation);
    value += msime::linux_host::candidate_source_badge(static_cast<std::uint64_t>(source));
    // Converted piece by piece: the separators already split them, and the gloss's range then stays exact whatever the conversion does to lengths.
    if (source != 18)
      value = traditional_display(state(engine), view, std::move(value));
    const auto dim_end = static_cast<guint>(std::min<size_t>(
        dim_scalars, static_cast<size_t>(g_utf8_strlen(value.c_str(), -1))));
    const auto gloss_start = static_cast<guint>(g_utf8_strlen(value.c_str(), -1));
    if (!gloss.empty())
      value += traditional_display(state(engine), view, std::move(gloss));
    const auto gloss_end = static_cast<guint>(g_utf8_strlen(value.c_str(), -1));
    if (!tail.empty())
      value += traditional_display(state(engine), view, std::move(tail));
    // 脚本插件的注释排在整行最后，不受辅助码开关和本地模式影响，也不做繁体转换：那是插件自己写的文字。它的区间记下来，下面用序号的颜色画。
    const auto script_annotation = msime::linux_host::candidate_script_annotation(candidate);
    const auto script_start = static_cast<guint>(g_utf8_strlen(value.c_str(), -1));
    value += msime::linux_host::candidate_script_annotation_suffix(script_annotation);
    const auto script_end = static_cast<guint>(g_utf8_strlen(value.c_str(), -1));
    auto text = ibus_text_new_from_string(value.c_str());
    const bool highlighted = candidate.at("highlighted").get<bool>();
    const auto row_text_color =
        highlighted && state(engine).candidate_selected_text_color
            ? state(engine).candidate_selected_text_color
            : state(engine).candidate_text_color;
    // 选中行的文字色对所有候选都生效；固定排位的行只在未选中时画 macOS 和 Windows 的 #379AD3（CandidateRowText.h 说明了选中行为什么不画）。
    if (highlighted && row_text_color)
      ibus_text_append_attribute(text, IBUS_ATTR_TYPE_FOREGROUND,
                                 *row_text_color, 0, G_MAXUINT);
    else if (fixed_position > 0)
      ibus_text_append_attribute(
          text, IBUS_ATTR_TYPE_FOREGROUND,
          msime::linux_host::kCandidateFixedPositionColor, 0, G_MAXUINT);
    else if (row_text_color)
      ibus_text_append_attribute(text, IBUS_ATTR_TYPE_FOREGROUND,
                                 *row_text_color, 0, G_MAXUINT);
    // AI 占位行用序号的颜色（没有主题色时用灰色）画，追加在行颜色之后所以盖过它。
    if (online_placeholder)
      ibus_text_append_attribute(
          text, IBUS_ATTR_TYPE_FOREGROUND,
          state(engine).candidate_number_color.value_or(0x8a8a8a), 0, G_MAXUINT);
    // A skin's translation colour over the gloss, appended after the row colour so it wins where they overlap. Whether the desktop panel honours a ranged attribute is up to the panel.
    if (gloss_end > gloss_start && state(engine).candidate_translation_color)
      ibus_text_append_attribute(text, IBUS_ATTR_TYPE_FOREGROUND,
                                 *state(engine).candidate_translation_color,
                                 gloss_start, gloss_end);
    const auto row_number_color =
        highlighted && state(engine).candidate_selected_number_color
            ? state(engine).candidate_selected_number_color
            : state(engine).candidate_number_color;
    // 插件注释用这一行序号的颜色（次要色），追加在行颜色之后所以盖过它；皮肤没给序号颜色时不加，靠括号区分。
    if (script_end > script_start && row_number_color)
      ibus_text_append_attribute(text, IBUS_ATTR_TYPE_FOREGROUND, *row_number_color,
                                 script_start, script_end);
    // 光标后编辑：首选开头固定的那几个字用这一行序号的颜色（次要色）画，皮肤没给时用灰色，和 AI 占位行同一种画淡的办法；追加在行颜色之后所以盖过它。GNOME Shell 等不认 IBus 颜色属性的面板照常画成一种颜色。
    if (dim_end > 0)
      ibus_text_append_attribute(text, IBUS_ATTR_TYPE_FOREGROUND,
                                 row_number_color.value_or(0x8a8a8a), 0, dim_end);
    const auto row_background =
        highlighted && state(engine).candidate_selected_color
            ? state(engine).candidate_selected_color
            : state(engine).candidate_background_color;
    if (row_background)
      ibus_text_append_attribute(
          text, IBUS_ATTR_TYPE_BACKGROUND, *row_background, 0, G_MAXUINT);
    ibus_lookup_table_append_candidate(table, text);
    // 序号与选它的数字键一致：第十个由 0 键选，标 0。
    auto label = msime::linux_host::candidate_index_label(index);
    auto label_text = ibus_text_new_from_string(label.c_str());
    if (row_number_color)
      ibus_text_append_attribute(label_text, IBUS_ATTR_TYPE_FOREGROUND,
                                 *row_number_color, 0, G_MAXUINT);
    if (row_background)
      ibus_text_append_attribute(label_text, IBUS_ATTR_TYPE_BACKGROUND,
                                 *row_background, 0, G_MAXUINT);
    ibus_lookup_table_append_label(table, label_text);
    if (highlighted) cursor = index;
  }
  if (lookup.has_next)
    ibus_lookup_table_append_candidate(table, ibus_text_new_from_static_string(""));
  ibus_lookup_table_set_cursor_pos(table, static_cast<guint>(lookup.prefix + cursor));
  ibus_engine_update_lookup_table(engine, table, TRUE);
  auto &s = state(engine);
  s.rendered_view = view;
  s.rendered_candidates = candidates;
  s.rendered_lookup = lookup;
  s.rendered_scheme = view.value("scheme", 255);
  s.rendered_session = s.session;
  schedule_candidate_properties(engine);
}
void render_translation_candidates(IBusEngine *engine) {
  auto &s = state(engine);
  if (!s.translation_candidates_active || !s.translation_saved_view.is_object() ||
      s.translation_options.empty())
    return;
  const auto saved_page_size = s.translation_saved_view.value("page_size", size_t{9});
  const auto page_size = std::clamp(saved_page_size, size_t{1}, size_t{9});
  const auto page_count = (s.translation_options.size() + page_size - 1) / page_size;
  s.translation_page = std::min(s.translation_page, page_count - 1);
  const auto start = s.translation_page * page_size;
  s.translation_cursor = std::min(s.translation_cursor,
                                  s.translation_options.size() - start - 1);
  auto overlay = s.translation_saved_view;
  overlay["page"] = s.translation_page;
  // 宿主自己的标记：这份视图是哪一页译文。它随 render 进入 rendered_view，点选据此确认面板上正是这一页（见 candidate_clicked），render 据此认出别的视图换掉了译文页。
  overlay["translation_page"] = s.translation_page;
  overlay["page_size"] = page_size;
  overlay["page_count"] = page_count;
  overlay["candidates"] = Json::array();
  const auto end = std::min(start + page_size, s.translation_options.size());
  for (size_t index = start; index < end; ++index) {
    Json candidate = Json::object();
    candidate["text"] = s.translation_options.at(index);
    candidate["highlighted"] = index - start == s.translation_cursor;
    candidate["source"] = 5;
    candidate["fixed_position"] = 0;
    candidate["annotation"] = "";
    candidate["id"] = {{"session", s.session},
                        {"generation", overlay.value("generation", uint64_t{0})},
                        {"index", index}};
    overlay["candidates"].push_back(std::move(candidate));
  }
  s.view = std::move(overlay);
  render(engine, s.view);
}
void exit_translation_candidates(IBusEngine *engine) {
  auto &s = state(engine);
  if (!s.translation_candidates_active)
    return;
  s.translation_candidates_active = false;
  if (s.translation_saved_view.is_object())
    s.view = std::move(s.translation_saved_view);
  s.translation_options.clear();
  s.translation_page = 0;
  s.translation_cursor = 0;
  render(engine, s.view);
}
bool commit_translation_candidate(IBusEngine *engine, size_t index) {
  auto &s = state(engine);
  if (!s.translation_candidates_active || index >= s.translation_options.size())
    return false;
  const auto text = s.translation_options.at(index);
  exit_translation_candidates(engine);
  commit_text(engine, text);
  // 译文是宿主自己写进文档的，丢弃组字时告诉生命周期核心组字是这样结束的，而不是被取消（对会话的作用同 MSIME_CANCEL）。
  (void)apply(engine, msime_client_command(s.session, MSIME_CANCEL_AFTER_HOST_COMMIT));
  return true;
}
bool apply_result(IBusEngine *engine, const Json &result,
                  PunctuationPairMode pair_mode = PunctuationPairMode::Unpaired,
                  bool *pair_inserted = nullptr,
                  std::optional<std::string> space_convert_preceding = std::nullopt,
                  char space_convert_key = 0) {
  if (pair_inserted) *pair_inserted = false;
  const auto &commit = result.at("commit");
  if (commit.is_string()) {
    auto text = commit.get<std::string>();
    auto &s = state(engine);
    const auto context = result.value("commit_context", Json(nullptr));
    text = traditional_display(s, context, std::move(text));
    // `、` 的 ASCII 孪生按产生它的键和 View 的顿号开关定（enumerationComma 段）。
    const auto space_convert_ascii =
        space_convert_preceding
            ? msime::linux_host::smart_punctuation_ascii_mark(
                  text, space_convert_key, view_punctuation_marks(s.view))
            : 0;
    const auto space_convert_mark =
        space_convert_ascii == 0 ? std::string{} : text;
    const bool inserted_pair = normalize_punctuation_pair(text, pair_mode);
    if (pair_inserted) *pair_inserted = inserted_pair;
    if (s.smart_punctuation && text.size() == 1 &&
        smart_punctuation_pair(text.front())) {
      s.last_smart_punctuation = text.front();
      s.last_smart_punctuation_time = g_get_monotonic_time();
    } else if (text.size() != 1 || !smart_punctuation_pair(text.front())) {
      s.last_smart_punctuation = 0;
      s.last_smart_punctuation_time = 0;
    }
    // 韩文、越南文和藏文上屏的是谚文、拉丁字母或藏文旁边的半角 ASCII 标点，运行时已经不转换它们，宿主也不能把它们变成全角。专用英文模式在每个方案里都保持自己的规则，所以它的上屏照常变成全角。
    const auto &commit_context = result.contains("commit_context") ? result.at("commit_context") : Json(nullptr);
    const auto narrow_scheme = [](int scheme) {
      return scheme >= 0 && scheme < static_cast<int>(msime::linux_host::kInputSchemeIds.size()) &&
             !msime::linux_host::scheme::WidensFullWidth(scheme);
    };
    const bool narrow_commit =
        ((commit_context.is_object() && narrow_scheme(commit_context.value("scheme", 0))) ||
         narrow_scheme(result.at("view").value("scheme", 0))) &&
        !result.at("view").value("dedicated_english", false);
    if (state(engine).fullwidth && !narrow_commit)
      text = fullwidth_text(text);
    if (!text.empty()) {
      commit_text(engine, text, std::nullopt,
                  !context.is_object() || context.value("typing_statistics", true));
      // 上屏音（或随上屏前进的旋律音符）由生命周期核心在这次派发里出过了，排在按键音之后；隐私字段里核心什么都不出。回复的 feedback 带着上屏之后的打字特效：上屏不计数，只报告连击现在的样子，停顿后断掉的连击就这样让下面画出的辅助行跟着清掉。focus 等不是派发的调用没有它，连击照旧。
      if (const auto effect = msime::linux_host::reply_typing_effect(result))
        s.typing_combo = msime::linux_host::typing_effect_combo(*effect);
      if (space_convert_ascii != 0 && !inserted_pair) {
        // Preserve Engine's actual half (notably opening/closing quotes).
        s.space_convert_mark = space_convert_mark;
        s.space_convert_key = space_convert_key;
        s.space_convert_preceding = std::move(*space_convert_preceding);
      }
      if (inserted_pair) {
        if (const auto closing = paired_closing_from_text(text))
          s.paired_tracker.push(*closing);
      }
    }
  }
  state(engine).view = result.at("view");
  if (commit.is_string())
    state(engine).prediction_echo.committed(
        msime::linux_host::view_is_prediction(state(engine).view), g_get_monotonic_time() / 1000);
  render(engine, state(engine).view);
  online_schedule(engine);
  translation_schedule(engine);
  settled_rerank_schedule(engine);
  return result.at("handled").get<bool>();
}
bool apply(IBusEngine *engine, char *raw, PunctuationPairMode pair_mode,
           bool *pair_inserted, std::optional<std::string> space_convert_preceding,
           char space_convert_key) {
  return apply_result(engine, response(raw), pair_mode, pair_inserted,
                      std::move(space_convert_preceding), space_convert_key);
}
template <class F> void guarded(IBusEngine *engine, const char *operation, F action) noexcept {
  try {
    action();
  } catch (...) {
    // Never log the raw error or response: either can include input or paths.
    g_warning("MSIME preview host operation failed: %s", operation);
    msime_linux_diagnostic_write(
        std::string("operation_failed operation=") + operation);
    state(engine).close();
    clear(engine);
    publish_mode(engine);
  }
}
struct VoiceResult {
  IBusEngine *engine;
  std::shared_ptr<std::atomic_bool> alive;
  uint64_t generation;
  uint64_t focus_epoch;
  uint64_t session;
  std::string text;
  bool final = true;
  unsigned level = 0;
  bool provider_failed = false;
  bool inline_preedit = false;
  std::string provider_error{};
  // 开始录音时的语音标点方式，最终结果上屏前按它处理（VoicePunctuation.h）。
  std::string punctuation_mode{"auto"};
};
struct VoiceFailureNotice {
  IBusEngine *engine;
  std::shared_ptr<std::atomic_bool> alive;
  uint64_t id;
};
struct VoiceStreamContext {
  MsimeVoiceWorker::Progress progress;
  std::function<void(uint8_t)> status;
  std::function<void(float)> level;
  std::function<bool()> cancelled;
};
extern "C" bool voice_provider_cancelled(void *context) noexcept {
  auto *stream = static_cast<VoiceStreamContext *>(context);
  try {
    return !stream || !stream->cancelled || stream->cancelled();
  } catch (...) {
    return true;
  }
}
extern "C" void voice_provider_level_update(float level, void *context) {
  auto *stream = static_cast<VoiceStreamContext *>(context);
  try {
    if (stream && stream->level && level >= 0.0f && level <= 1.0f) stream->level(level);
  } catch (...) {}
}
extern "C" void voice_provider_status_update(uint8_t phase, void *context) {
  auto *stream = static_cast<VoiceStreamContext *>(context);
  try {
    if (stream && stream->status && phase <= 2) stream->status(phase);
  } catch (...) {}
}
extern "C" void voice_provider_stream_update(const uint8_t *text,
                                               size_t length, bool final,
                                               void *context) {
  auto *stream = static_cast<VoiceStreamContext *>(context);
  if (!stream || !stream->progress || !text || length == 0 || length > 4096)
    return;
  try {
    stream->progress(msime_voice_bound_result(
                         std::string(reinterpret_cast<const char *>(text), length)),
                     final);
  } catch (...) {
    // Provider callbacks cross a C ABI; allocation or queue failures must not
    // escape into the provider worker and terminate the input method.
  }
}
// English mode has no Engine session to issue a voice generation, so the host numbers those recordings itself. The top bit keeps them apart from Engine generations, which count up from 1 in every session, so a late callback of one kind can never match a recording of the other.
uint64_t next_sessionless_voice_generation() {
  static uint64_t counter = 0;
  return (uint64_t{1} << 63) | (++counter & ~(uint64_t{1} << 63));
}
// A callback still belongs to the recording on screen. A recording bound to an Engine session also ends with that session; one started in English mode has no session, and its host-issued generation is enough. The input mode is deliberately not checked: switching between Chinese and English does not end a recording, as on Windows.
bool voice_result_current(const State &s, uint64_t generation, uint64_t session,
                          uint64_t focus_epoch) {
  return s.voice_active && s.voice_generation == generation &&
         (session == 0 || s.session == session) &&
         s.focus_epoch == focus_epoch && s.focused && !s.blocked;
}
// A recording can end in English mode with no Engine view to draw; then the voice preedit and the wave overlay have to come down here, since clear() does not touch the overlay the way render() does.
void render_after_voice(IBusEngine *engine) {
  auto &s = state(engine);
  if (s.session) {
    render(engine, s.view);
    return;
  }
  hide_wave_overlay(engine);
  s.wave_overlay.reset();
  clear(engine);
}
// 由方案决定繁体输出转换是否适用。没有 Engine 视图时（英文模式）取 Engine 将要运行的方案，所以日文、韩文、粤拼、注音、越南文、藏文和笔画的文字仍然不被改动。
Json voice_commit_context(const State &s) {
  if (s.view.is_object())
    return Json{{"scheme", s.view.value("scheme", 0)}, {"local_mode", "none"}};
  return Json{{"scheme", std::max(0, msime::linux_host::scheme_number(effective_scheme(s)))},
              {"local_mode", "none"}};
}
void voice_cancel(IBusEngine *engine) {
  auto &s = state(engine);
  const bool was_active = s.voice_active;
  if (s.voice_active && !s.voice_provider_socket.empty())
    msime::host_api::discard_string(msime_client_voice_provider_cancel(
        reinterpret_cast<const uint8_t *>(s.voice_provider_socket.data()),
        s.voice_provider_socket.size(), s.voice_generation));
  if (s.voice_active && s.session)
    msime::host_api::discard_string(msime_client_voice_cancel(s.session));
  s.voice_active = false;
  s.voice_stopping = false;
  s.voice_phase = msime::linux_host::kVoiceStatusRecording;
  s.voice_level.reset();
  s.wave_overlay.reset();
  hide_wave_overlay(engine);
  s.voice_generation = 0;

  s.voice_preedit.clear();
  s.voice_transcript.clear();
  s.wave_overlay.transcript.clear();
  s.voice_space_locked = false;
  s.voice_worker.cancel_async();
  if (s.session || was_active)
    render_after_voice(engine);
  publish_mode(engine);
}
void show_voice_failure(IBusEngine *engine, const char *message) {
  auto &s = state(engine);
  ++s.voice_failure_id;
  if (s.voice_failure_id == 0)
    ++s.voice_failure_id;
  s.wave_overlay.reset();
  s.wave_overlay.status = message;
  s.wave_overlay.show_transcript = false;
  s.wave_overlay.failure = true;
  s.wave_overlay.listening = false;
  s.wave_overlay_dismissed = false;
  // 提示只由浮层承载，与 macOS 一样：画得出浮层时就是那块浮层，画不出时 `FallbackSurface` 退到 `WaveOverlayIbusSurface`，把同一条消息写上辅助行。这里不再另写一份辅助行，否则浮层收起之后那份副本还留在候选窗里；`hide_wave_overlay` 收起浮层时，两种情况都一并收掉。
  present_wave_overlay(engine);
  auto *notice = new VoiceFailureNotice{engine, s.alive, s.voice_failure_id};
  // macOS 的浮层把失败提示保留六秒；Esc、焦点变化或下一次录音会提前收起它，继续打字时画出来的提示保持不动（见 `render`）。
  g_timeout_add_full(
      G_PRIORITY_DEFAULT, msime::linux_host::kWaveOverlayFailureMilliseconds,
      +[](gpointer data) -> gboolean {
        std::unique_ptr<VoiceFailureNotice> notice(
            static_cast<VoiceFailureNotice *>(data));
        if (!notice->alive->load())
          return G_SOURCE_REMOVE;
        auto &s = state(notice->engine);
        if (!s.voice_active &&
            s.voice_failure_id == notice->id && s.wave_overlay_visible) {
          hide_wave_overlay(notice->engine);
          s.wave_overlay.reset();
        }
        return G_SOURCE_REMOVE;
      },
      notice, nullptr);
}
void voice_stop(IBusEngine *engine) {
  auto &s = state(engine);
  if (!s.voice_active || s.voice_stopping || s.voice_provider_socket.empty())
    return;
  auto owned = msime::host_api::own_string(
      msime_client_voice_provider_stop(
          reinterpret_cast<const uint8_t *>(s.voice_provider_socket.data()),
          s.voice_provider_socket.size(), s.voice_generation));
  bool stopped = false;
  if (owned) {
    try {
      const auto result = Json::parse(owned.get());
      stopped = result.at("ok").get<bool>() && result.at("value").get<bool>();
    } catch (...) {
      stopped = false;
    }
  }
  if (!stopped) {
    voice_cancel(engine);
    show_voice_failure(
        engine, "结束录音失败，本次语音已取消，请检查语音服务后重试");
  } else {
    s.voice_stopping = true;
    s.voice_phase = msime::linux_host::kVoiceStatusRecognizing;
    s.wave_overlay.compact_status = msime::linux_host::WaveOverlayModel::CompactStatus::Recognizing;
    render(engine, s.view);
    s.voice_space_locked = false;
    publish_mode(engine);
  }
}
void voice_start_impl(IBusEngine *engine) {
  auto &s = state(engine);
  // Voice input stays available in English mode, as on Windows, where it is not part of the IME's open state.
  if (!s.voice_enabled || s.voice_provider_socket.empty() ||
      !s.focused || s.blocked || s.voice_active)
    return;
  const auto provider_options = msime::linux_host::voice_provider_options(
      configured.value("preferences", Json::object()));
  // 与语音服务选项同时取下，录音中途改设置从下一次识别起作用。
  const auto punctuation_mode = msime::linux_host::voice_punctuation_mode(
      configured.value("preferences", Json::object()));
  // On-device recognition takes the user's dictionary words as hotwords; the worker reads them with the options sessions are opened with, which carry the dictionary paths.
  Json hotword_options;
  if (msime::linux_host::voice_wants_hotwords(provider_options) && configured.is_object()) {
    hotword_options = configured;
    hotword_options.erase("candidate_skin_catalog");
  }
  uint64_t generation = 0;
  if (s.session) {
    const auto editing_text =
        s.view.value("editing_text", std::string{});
    const auto candidates = s.view.value("candidates", Json::array());
    if (!editing_text.empty() ||
        (candidates.is_array() && !candidates.empty()))
      apply(engine, msime_client_command(s.session, MSIME_CANCEL));
    generation = response(msime_client_voice_start(s.session)).get<uint64_t>();
  } else {
    // English mode has no composition to cancel and no Engine to hand the result to; the result is committed as recognised.
    generation = next_sessionless_voice_generation();
  }
  const auto session_id = s.session;
  const auto focus_epoch = s.focus_epoch;
  s.voice_active = true;
  sync_music(engine);
  s.voice_phase.clear();
  s.voice_level.reset();
  s.wave_overlay.reset();
  s.wave_overlay_dismissed = false;
  s.voice_stopping = false;
  s.voice_generation = generation;
  s.voice_space_locked = false;
  const auto socket = s.voice_provider_socket;
  const auto language = s.voice_language;
  // IBus commit is the only voice commit path on Linux and the settings page offers no strategy, so a stored commit_mode must not turn the inline preedit off.
  const bool stream_inline_preedit = msime_voice_stream_inline_enabled(
      provider_options.value("stream_inline_preedit", false),
      provider_options.value("asr_provider", std::string{"local"}), "tsf");
  const auto alive = s.alive;
  const auto provider_succeeded = std::make_shared<std::atomic_bool>(false);
  // Written by the stream task and read by the result callback, which the worker runs afterwards on the same thread.
  const auto provider_error = std::make_shared<std::string>();
  s.voice_worker.run_stream(
      [socket, language, generation, session_id, focus_epoch, engine, alive, provider_succeeded,
       provider_error, provider_options, hotword_options](const std::atomic_bool &cancelled,
                         const MsimeVoiceWorker::Progress &progress) {
        if (cancelled.load())
          return std::string{};
        const auto query = msime::linux_host::voice_query(language, generation, provider_options, hotword_options).dump();
        VoiceStreamContext stream{progress, [engine, alive, generation, session_id, focus_epoch, &cancelled](uint8_t phase) {
          if (cancelled.load()) return;
          const char *labels[] = {msime::linux_host::kVoiceStatusRecording,
                                  msime::linux_host::kVoiceStatusRecognizing,
                                  msime::linux_host::kVoiceStatusProcessing};
          auto *result = new VoiceResult{engine, alive, generation, focus_epoch, session_id, labels[phase], false};
          g_idle_add_full(G_PRIORITY_DEFAULT, +[](gpointer data) -> gboolean {
            std::unique_ptr<VoiceResult> result(static_cast<VoiceResult *>(data));
            if (!result->alive->load()) return G_SOURCE_REMOVE;
            auto &s = state(result->engine);
            if (!voice_result_current(s, result->generation, result->session,
                                      result->focus_epoch))
              return G_SOURCE_REMOVE;
            const bool recording = result->text == msime::linux_host::kVoiceStatusRecording;
            if (s.voice_stopping && recording) return G_SOURCE_REMOVE;
            s.voice_phase = std::move(result->text);
            if (recording)
              s.wave_overlay.compact_status = msime::linux_host::WaveOverlayModel::CompactStatus::None;
            else if (s.voice_phase == msime::linux_host::kVoiceStatusRecognizing)
              s.wave_overlay.compact_status = msime::linux_host::WaveOverlayModel::CompactStatus::Recognizing;
            else
              s.wave_overlay.compact_status = msime::linux_host::WaveOverlayModel::CompactStatus::Processing;
            if (!recording) s.voice_stopping = true;
            render(result->engine, s.view);
            publish_mode(result->engine);
            return G_SOURCE_REMOVE;
          }, result, nullptr);
        }, [engine, alive, generation, session_id, focus_epoch, &cancelled](float level) {
          if (cancelled.load()) return;
          auto *result = new VoiceResult{engine, alive, generation, focus_epoch, session_id, {}, false,
              static_cast<unsigned>(level * 10.0f + 0.5f)};
          g_idle_add_full(G_PRIORITY_DEFAULT, +[](gpointer data) -> gboolean {
            std::unique_ptr<VoiceResult> result(static_cast<VoiceResult *>(data));
            if (!result->alive->load()) return G_SOURCE_REMOVE;
            auto &s = state(result->engine);
            if (s.voice_stopping ||
                !voice_result_current(s, result->generation, result->session,
                                      result->focus_epoch))
              return G_SOURCE_REMOVE;
            if (s.voice_level != result->level) {
              const bool capture_ready = s.voice_phase.empty();
              if (capture_ready)
                s.voice_phase = msime::linux_host::kVoiceStatusRecording;
              s.voice_level = result->level;
              s.wave_overlay.set_input_level(result->level / 10.0f);
              // 浮层出现后的音量由动画帧读取，辅助文本需要重画。
              if (capture_ready || !s.wave_overlay_surface || !s.wave_overlay_surface->animates())
                render(result->engine, s.view);
              if (capture_ready)
                publish_mode(result->engine);
            }
            return G_SOURCE_REMOVE;
          }, result, nullptr);
        }, [&cancelled] { return cancelled.load(); }};
        auto *raw = msime_client_voice_provider_stream_feedback_cancelled(
            reinterpret_cast<const uint8_t *>(query.data()), query.size(),
            reinterpret_cast<const uint8_t *>(socket.data()), socket.size(),
            voice_provider_stream_update, voice_provider_status_update,
            voice_provider_level_update, voice_provider_cancelled, &stream);
        auto owned = msime::host_api::own_string(raw);
        if (cancelled.load() || !raw)
          return std::string{};
        try {
          const auto document = Json::parse(raw);
          if (!document.value("ok", false)) {
            *provider_error = document.value("error", std::string{});
            return std::string{};
          }
          const auto value = document.at("value");
          if (!value.is_object())
            return std::string{};
          auto text = msime_voice_bound_result(value.value("text", std::string{}));
          provider_succeeded->store(true);
          return text;
        } catch (...) {
          return std::string{};
        }
      },
      [engine, alive, generation, session_id, focus_epoch,
       stream_inline_preedit](std::string text, bool final) {
        if (final || text.empty())
          return;
        auto *result = new VoiceResult{engine, alive, generation, focus_epoch, session_id,
                                       std::move(text), false};
        result->inline_preedit = stream_inline_preedit;
        g_idle_add_full(
            G_PRIORITY_DEFAULT,
            +[](gpointer data) -> gboolean {
              std::unique_ptr<VoiceResult> result(static_cast<VoiceResult *>(data));
              if (!result->alive->load())
                return G_SOURCE_REMOVE;
              auto &s = state(result->engine);
              if (!voice_result_current(s, result->generation, result->session,
                                        result->focus_epoch))
                return G_SOURCE_REMOVE;
              auto text = msime_voice_bound_result(std::move(result->text));
              const bool capture_ready = s.voice_phase.empty() && !text.empty();
              if (capture_ready)
                s.voice_phase = msime::linux_host::kVoiceStatusRecording;
              if (result->inline_preedit) {
                s.voice_preedit = std::move(text);
                s.voice_transcript.clear();
                s.wave_overlay.transcript.clear();
              } else {
                s.voice_transcript = std::move(text);
                s.wave_overlay.set_transcript(s.voice_transcript);
                s.voice_preedit.clear();
              }
              render(result->engine, s.view);
              if (capture_ready)
                publish_mode(result->engine);
              return G_SOURCE_REMOVE;
            },
            result, nullptr);
      },
      [engine, alive, generation, session_id, focus_epoch, provider_succeeded, provider_error,
       punctuation_mode](std::string text) {
        auto *result = new VoiceResult{engine, alive, generation, focus_epoch, session_id, std::move(text),
                                       true, 0, !provider_succeeded->load()};
        result->provider_error = *provider_error;
        result->punctuation_mode = punctuation_mode;
        g_idle_add_full(
            G_PRIORITY_DEFAULT,
            +[](gpointer data) -> gboolean {
              std::unique_ptr<VoiceResult> result(static_cast<VoiceResult *>(data));
              if (!result->alive->load())
                return G_SOURCE_REMOVE;
              auto &s = state(result->engine);
              if (!voice_result_current(s, result->generation, result->session,
                                        result->focus_epoch))
                return G_SOURCE_REMOVE;
              auto recognised_text = msime_voice_result_or_transcript(
                  std::move(result->text), s.voice_transcript, s.voice_preedit);
              // 语音标点在退回中间转写之后处理，只剩标点、处理后为空时同样提示没有识别到文字，而不是把带标点的中间转写上屏。
              const bool recognised_before_punctuation = !recognised_text.empty();
              auto text = msime::linux_host::voice_punctuated(std::move(recognised_text),
                                                              result->punctuation_mode);
              try {
                if (text.empty()) {
                  msime::host_api::discard_string(msime_client_voice_cancel(s.session));
                  s.voice_active = false;
                  s.voice_generation = 0;
                  s.voice_preedit.clear();
                  s.voice_transcript.clear();
                  s.wave_overlay.transcript.clear();
                  s.voice_space_locked = false;
                  render_after_voice(result->engine);
                  publish_mode(result->engine);
                  show_voice_failure(result->engine,
                                     result->provider_failed && !recognised_before_punctuation
                                         ? msime_voice_provider_failure_notice(result->provider_error)
                                         : "未识别到文字，请重新录音");
                  return G_SOURCE_REMOVE;
                }
                // A recording started in English mode has no Engine session to confirm its generation, so the provider text is committed as recognised; the currency check above already stands in for the Engine's.
                auto recognised = text;
                if (result->session != 0) {
                  auto applied = response(msime_client_voice_apply(
                      s.session, result->generation,
                      reinterpret_cast<const uint8_t *>(text.data()), text.size()));
                  if (!applied.is_string())
                    throw std::runtime_error("Voice result was rejected");
                  recognised = applied.get<std::string>();
                }
                s.voice_active = false;
                s.voice_generation = 0;
                s.voice_preedit.clear();
                s.voice_transcript.clear();
                s.wave_overlay.transcript.clear();
                s.voice_space_locked = false;
                auto committed = traditional_display(
                    s, voice_commit_context(s), std::move(recognised));
                if (s.fullwidth)
                  committed = fullwidth_text(std::move(committed));
                commit_text(result->engine, committed,
                            msime::linux_host::TypingSource::Voice);
                render_after_voice(result->engine);
                publish_mode(result->engine);
              } catch (...) {
                // The shared Engine route can be refused after recognition
                // (for example while focus is being torn down). Preserve the
                // transcript rather than losing the completed recording.
                try {
                  auto fallback = traditional_display(
                      s, voice_commit_context(s), std::move(text));
                  if (s.fullwidth)
                    fallback = fullwidth_text(std::move(fallback));
                  commit_text(result->engine, fallback,
                              msime::linux_host::TypingSource::Voice);
                  s.voice_active = false;
                  s.voice_generation = 0;
                  s.voice_preedit.clear();
                  s.voice_transcript.clear();
                  s.wave_overlay.transcript.clear();
                  s.voice_space_locked = false;
                  msime::host_api::discard_string(msime_client_voice_cancel(s.session));
                  render_after_voice(result->engine);
                  publish_mode(result->engine);
                } catch (...) {
                  s.voice_active = false;
                  s.voice_generation = 0;
                  s.voice_preedit.clear();
                  s.voice_transcript.clear();
                  s.wave_overlay.transcript.clear();
                  s.voice_space_locked = false;
                  msime::host_api::discard_string(msime_client_voice_cancel(s.session));
                  render_after_voice(result->engine);
                  publish_mode(result->engine);
                  show_voice_failure(result->engine,
                                     "语音结果处理失败，请重新录音");
                }
              }
              return G_SOURCE_REMOVE;
            },
            result, nullptr);
      });
  render(engine, s.view);
  publish_mode(engine);
}
void voice_start(IBusEngine *engine) {
  try {
    voice_start_impl(engine);
  } catch (...) {
    // Configuration and Host API errors may contain private values. Only
    // show a fixed message after dropping any partially started generation.
    voice_cancel(engine);
    show_voice_failure(
        engine, "无法启动语音输入，请检查语音设置后重试");
  }
}
// Super reaches IBus as MOD4, as the virtual SUPER bit, or as both, depending on the client (GTK3 adds SUPER next to MOD4, some clients send only one). Fold them into MOD4 so every exact modifier match sees one Super.
guint canonical_modifiers(guint flags) {
  const guint m = flags & (IBUS_CONTROL_MASK | IBUS_SHIFT_MASK |
                           IBUS_MOD1_MASK | IBUS_MOD4_MASK | IBUS_SUPER_MASK |
                           IBUS_META_MASK | IBUS_HYPER_MASK | IBUS_MOD5_MASK);
  if (m & (IBUS_MOD4_MASK | IBUS_SUPER_MASK))
    return (m & ~IBUS_SUPER_MASK) | IBUS_MOD4_MASK;
  return m;
}
// 自定义切换键精确匹配修饰键；真实事件使用 evdev 位置，合成事件回退到规范化符号。
bool voice_toggle_hotkey(const State &s, guint key, guint modifiers, guint keycode = 0) {
  const guint allowed = IBUS_CONTROL_MASK | IBUS_MOD1_MASK | IBUS_SHIFT_MASK | IBUS_MOD4_MASK;
  return (modifiers & ~allowed) == 0 && s.voice_toggle_chord.matches(
      msime::linux_host::toggle_key_name(key, keycode), modifiers & IBUS_CONTROL_MASK,
      modifiers & IBUS_MOD1_MASK, modifiers & IBUS_SHIFT_MASK, modifiers & IBUS_MOD4_MASK);
}
// 选中文字造词（#11949）：修饰键与主键的匹配规则同自定义语音切换键。
bool add_word_hotkey(const State &s, guint key, guint modifiers, guint keycode) {
  const guint allowed = IBUS_CONTROL_MASK | IBUS_MOD1_MASK | IBUS_SHIFT_MASK | IBUS_MOD4_MASK;
  return (modifiers & ~allowed) == 0 && s.add_word_chord.matches(
      msime::linux_host::toggle_key_name(key, keycode), modifiers & IBUS_CONTROL_MASK,
      modifiers & IBUS_MOD1_MASK, modifiers & IBUS_SHIFT_MASK, modifiers & IBUS_MOD4_MASK);
}
// 组字中（有读音、候选或已选片段）快捷键照常交给组字，不打开窗口。
bool add_word_blocked_by_composition(const State &s) {
  return s.view.is_object() &&
         msime::linux_host::view_has_composition(s.view.value("editing_text", std::string{}),
                                                 !s.view.value("candidates", Json::array()).empty(),
                                                 s.view.value("phrase_prefix", std::string{}));
}
// 输入框发布了 surrounding text 就取光标与锚点之间的文字（Qt 客户端按 UTF-16 码元计），没发布或光标等于锚点时让窗口读 PRIMARY 选区。
bool launch_add_selected_word(const State &s) {
  std::optional<std::string> text;
  if (s.surrounding_valid)
    text = msime::linux_host::surrounding_selection(
        s.surrounding_text, s.surrounding_cursor, s.surrounding_anchor,
        s.surrounding_utf16 ? msime::linux_host::SurroundingOffsetUnit::Utf16
                            : msime::linux_host::SurroundingOffsetUnit::CodePoint);
  return msime::linux_host::launch_add_word(configured.value("preferences_directory", std::string{}), text,
                                            effective_scheme(s));
}
// 打开云剪贴板的快捷键，认键方式与自定义语音键相同。
bool cloud_clipboard_hotkey(const State &s, guint key, guint modifiers, guint keycode = 0) {
  const guint allowed = IBUS_CONTROL_MASK | IBUS_MOD1_MASK | IBUS_SHIFT_MASK | IBUS_MOD4_MASK;
  return (modifiers & ~allowed) == 0 && s.cloud_clipboard_chord.matches(
      msime::linux_host::toggle_key_name(key, keycode), modifiers & IBUS_CONTROL_MASK,
      modifiers & IBUS_MOD1_MASK, modifiers & IBUS_SHIFT_MASK, modifiers & IBUS_MOD4_MASK);
}
// 按住录音按物理修饰键判定；不同桌面传入的状态可能尚未包含该键自己的位。
bool voice_hotkey(const State &s, guint key, guint modifiers) {
  if (key == IBUS_F9 && modifiers == IBUS_CONTROL_MASK)
    return s.voice_hotkey_ctrl_f9;
  if (key == IBUS_Alt_R) {
    const guint m = modifiers & ~IBUS_MOD1_MASK;
    if (m == IBUS_CONTROL_MASK)
      return s.voice_hotkey_rctrl_ralt && s.right_ctrl_down;
    if (m == 0)
      return s.voice_hotkey_ralt;
    return false;
  }
  if (key == IBUS_Super_L || key == IBUS_Super_R) {
    const guint m = modifiers & ~(IBUS_MOD4_MASK | IBUS_SUPER_MASK);
    if (m == IBUS_CONTROL_MASK)
      return s.voice_hotkey_ctrl_win;
  }
  return false;
}
void set_surrounding(IBusEngine *engine, IBusText *text, guint cursor, guint anchor) {
  // Keep platform context available without feeding it into Engine composition.
  auto &s = state(engine);
  if (text) {
    s.smart_punctuation_shadow.clear();
    s.smart_punctuation_shadow_valid = false;
    // 保留刚转发的字母或数字到下一次智能标点；部分客户端在按键后重复发布旧的 surrounding text。
    const auto *value = ibus_text_get_text(text);
    const std::string incoming = value ? value : "";
    const bool same_as_commit_snapshot =
        s.smart_punctuation_commit_snapshot_valid &&
        s.smart_punctuation_commit_snapshot == incoming &&
        s.smart_punctuation_commit_snapshot_cursor == cursor &&
        s.smart_punctuation_commit_snapshot_anchor == anchor;
    const bool old_marked_text = s.smart_punctuation_stale_preedit &&
        s.smart_punctuation_stale_preedit->matches(incoming, cursor, anchor);
    if (!same_as_commit_snapshot && !old_marked_text)
      s.forget_smart_punctuation_commit();
  } else {
    s.forget_smart_punctuation_commit();
  }
  s.surrounding_valid = text != nullptr;
  s.surrounding_text = text && ibus_text_get_text(text) ? ibus_text_get_text(text) : "";
  s.surrounding_cursor = cursor;
  s.surrounding_anchor = anchor;
}
// The desktop panels type through this engine when it holds the focus; see PanelInputChannel.h. IBus gives every input context its own engine object, so the focused one is tracked here rather than in State.
IBusEngine *panel_input_engine = nullptr;
uint64_t panel_input_generation = 0;
msime::linux_host::PanelInputSocket panel_input_socket;
msime::linux_host::PanelInputBroker panel_input_broker;
guint panel_input_timer = 0;
gboolean process_key(IBusEngine *engine, guint key, guint keycode, guint flags);

msime::linux_host::PanelInputDelivery panel_input_deliver(
    const msime::linux_host::PanelInputRequest &request) {
  using msime::linux_host::PanelInputDelivery;
  using msime::linux_host::PanelInputRequest;
  auto *engine = panel_input_engine;
  if (!engine || !state(engine).focused) return PanelInputDelivery::NoFocus;
  if (state(engine).blocked) return PanelInputDelivery::Restricted;
  if (request.kind == PanelInputRequest::Kind::Text) {
    // 面板自行记录打字统计，但文本仍要经过同一影子前文记录，以便 surrounding 不可用时智能标点保持一致。
    ibus_engine_commit_text(engine, ibus_text_new_from_string(request.text.c_str()));
    if (!request.text.empty()) state(engine).remember_smart_punctuation_commit(request.text);
    return PanelInputDelivery::Delivered;
  }
  auto keyval = ibus_keyval_from_name(request.key.c_str());
  if (keyval == IBUS_VoidSymbol) return PanelInputDelivery::Invalid;
  guint modifiers = 0;
  if (request.shift) {
    modifiers |= IBUS_SHIFT_MASK;
    keyval = ibus_keyval_to_upper(keyval);
  }
  if (request.control) modifiers |= IBUS_CONTROL_MASK;
  if (request.alt) modifiers |= IBUS_MOD1_MASK;
  if (request.super) modifiers |= IBUS_SUPER_MASK | IBUS_MOD4_MASK;
  // The panel knows nothing of the lock; carry the one the last real key reported so this stroke does not flip the CapsLock indicator.
  if (state(engine).caps_lock) {
    modifiers |= IBUS_LOCK_MASK;
    // The panel sends letters lowercase; apply the lock the way xkb does for a physical key, so the stroke meets the CapsLock passthrough as an uppercase letter (and Shift under the lock gives lowercase).
    if (keyval < 0x80 && g_ascii_isalpha(static_cast<gchar>(keyval)))
      keyval = request.shift ? ibus_keyval_to_lower(keyval) : ibus_keyval_to_upper(keyval);
  }
  // Through this engine first, the way SendInput passes through the IME on Windows: letters compose, and digits, Space and BackSpace act on an open composition.
  msime::linux_host::deliver_panel_key_stroke(
      [&](bool release) {
        // A screen-keyboard key is a key press like a physical one, and the Fcitx5 host counts it because it arrives through the same keyEvent.
        count_key_press(engine, request.keycode, modifiers | (release ? IBUS_RELEASE_MASK : 0));
        return process_key(engine, keyval, request.keycode,
                           modifiers | (release ? IBUS_RELEASE_MASK : 0)) != FALSE;
      },
      [&](bool release) {
        ibus_engine_forward_key_event(engine, keyval, request.keycode,
                                      modifiers | (release ? IBUS_RELEASE_MASK : 0));
      });
  return PanelInputDelivery::Delivered;
}

void panel_input_pump() {
  panel_input_broker.pump(
      msime::linux_host::panel_input_monotonic_us(),
      [] {
        return msime::linux_host::PanelInputFocus{
            panel_input_engine && state(panel_input_engine).focused, panel_input_generation};
      },
      panel_input_deliver, msime::linux_host::PanelInputSocket::reply_and_close);
  if (!panel_input_broker.empty() && !panel_input_timer)
    panel_input_timer = g_timeout_add(50, [](gpointer) -> gboolean {
      panel_input_pump();
      if (!panel_input_broker.empty()) return G_SOURCE_CONTINUE;
      panel_input_timer = 0;
      return G_SOURCE_REMOVE;
    }, nullptr);
}

void panel_input_listen() {
  if (panel_input_socket.listening() ||
      !panel_input_socket.open(msime::linux_host::panel_input_socket_path()))
    return;
  g_unix_fd_add(panel_input_socket.fd(), G_IO_IN, [](gint, GIOCondition, gpointer) -> gboolean {
    if (auto accepted = panel_input_socket.accept_request()) {
      if (auto request = msime::linux_host::parse_panel_input_request(accepted->second)) {
        if (!panel_input_broker.submit(accepted->first, std::move(*request),
                                       msime::linux_host::panel_input_monotonic_us()))
          msime::linux_host::PanelInputSocket::reply_and_close(
              accepted->first, msime::linux_host::panel_input_error_reply("no_focus"));
      } else
        msime::linux_host::PanelInputSocket::reply_and_close(
            accepted->first, msime::linux_host::panel_input_error_reply("invalid"));
      panel_input_pump();
    }
    return G_SOURCE_CONTINUE;
  }, nullptr);
}

// Set once a package upgrade replaced msime-linux-ibus under this process and the host quit for it; main() turns it into msime_ibus_upgraded_exit so the launcher starts the new build at once.
bool upgrade_restart_requested = false;
bool upgrade_restart_scheduled = false;
struct UpgradeRestart {
  IBusEngine *engine;
  std::shared_ptr<std::atomic_bool> alive;
};
// The Windows installer stops the IME before it replaces the files and starts the new one afterwards; here the host notices on a focus change that its program was replaced and quits so the launcher starts the new build. It runs from an idle source so the focus-in that noticed it is answered first, and only while nothing is being composed or recorded, since the new process starts empty; otherwise a later focus change tries again. A removed program (the package was uninstalled) is left running: there is nothing to restart into, so quitting would only take the input method away early (the launcher does not restart a host whose program is gone).
void schedule_upgrade_restart(IBusEngine *engine) {
  if (upgrade_restart_requested || upgrade_restart_scheduled ||
      msime::linux_host::running_executable_state() !=
          msime::linux_host::ProgramFileState::Replaced)
    return;
  upgrade_restart_scheduled = true;
  g_idle_add_full(
      G_PRIORITY_DEFAULT_IDLE,
      +[](gpointer data) -> gboolean {
        upgrade_restart_scheduled = false;
        const auto *restart = static_cast<UpgradeRestart *>(data);
        if (upgrade_restart_requested || !restart->alive->load())
          return G_SOURCE_REMOVE;
        const auto &s = state(restart->engine);
        bool busy = s.translation_candidates_active || s.voice_active || s.voice_stopping;
        if (s.view.is_object()) {
          const auto editing = s.view.find("editing_text");
          const auto candidates = s.view.find("candidates");
          busy = busy ||
                 (editing != s.view.end() && editing->is_string() &&
                  !editing->get_ref<const std::string &>().empty()) ||
                 (candidates != s.view.end() && candidates->is_array() && !candidates->empty());
        }
        if (!s.focused || busy)
          return G_SOURCE_REMOVE;
        msime_linux_diagnostic_write("upgrade_restart");
        upgrade_restart_requested = true;
        ibus_quit();
        return G_SOURCE_REMOVE;
      },
      new UpgradeRestart{engine, state(engine).alive},
      +[](gpointer data) { delete static_cast<UpgradeRestart *>(data); });
}
void focus_in(IBusEngine *engine) {
  guarded(engine, "focus_in", [&] {
    auto &s = state(engine);
    const bool already_focused = s.focused;
    const auto previous_session = s.session;
    s.focused = true;
    panel_input_engine = engine;
    ++panel_input_generation;
    panel_input_listen();
    msime_linux_diagnostic_write("focus_in");
    ++s.focus_epoch;
    ibus_engine_get_surrounding_text(engine, nullptr, nullptr, nullptr);
    // Host shortcuts and presentation also apply before a runtime is needed.
    s.refresh_host_preferences(configured.at("preferences"));
    // open() only resolves provider sockets when it creates a session, so an English-mode context would otherwise wait for the reload timer before voice input is reachable.
    if (!s.session)
      s.refresh_provider_sockets(engine);
    const bool mode_before_restore = s.input_enabled;
    s.restore_app_input_mode();
    s.apply_app_input_mode_rule();
    s.open();
    // Windows re-resolves punctuation on every OPENCLOSE change, including one the focus brings, so a Ctrl+. choice or override from the previous app does not outlive the switch.
    if (s.input_enabled != mode_before_restore)
      resync_punctuation_for_mode(engine);
    s.key_router.set_lease(
        {s.client_token, s.focus_epoch,
         msime::linux_host::KeyRouterAdapter::lease_token(s.client_token,
                                                           s.session)});
    watch_clipboard_history(engine);
    sync_global_input_mode(engine);
    // IBus may replay focus after negotiating client identity. Re-focusing
    // the same runtime would cancel input already typed during negotiation.
    // 例外是名字带来了另一个模式（应用例外）：会话要照切换中英文时那样按新模式聚焦。
    const bool mode_changed = s.input_enabled != mode_before_restore;
    if (s.session && (!already_focused || s.session != previous_session || mode_changed))
      apply(engine, s.focus_session(s.input_enabled));
    // 今日待复习只在获得焦点时读一次，之后的属性更新都用这一份（vocabulary_due_property）。
    if (!already_focused)
      s.vocabulary_due = s.blocked ? std::nullopt
                                   : msime::linux_host::vocabulary_due_label(configured, false);
    if (!s.properties_registered &&
        g_getenv("MSIME_DISABLE_IBUS_PROPERTIES") == nullptr) {
      register_properties(engine);
      s.properties_registered = true;
    } else if (s.properties_registered &&
               (!already_focused || s.session != previous_session || mode_changed)) {
      // FocusOut disabled the existing menu. Refresh its state on activation
      // without re-registering it or disturbing repeated focus negotiation.
      publish_mode(engine);
    }
    // 聚焦提示由独立偏好控制（#2589、#9154）。IBus 协商身份时重发的是同一焦点，不应再次盖住已开始的输入；敏感输入框仍不提示。
    if (!already_focused)
      show_input_mode_hint(engine, ModeHintTrigger::FocusEntered);
    floating_toolbar_focus_in(engine);
    sync_music(engine);
    schedule_upgrade_restart(engine);
  });
}
void focus_out(IBusEngine *engine) {
  guarded(engine, "focus_out", [&] {
    auto &s = state(engine);
    flush_key_presses(s.key_presses.take());
    s.key_presses.forget_held();
    s.remember_app_input_mode();
    msime_linux_diagnostic_write("focus_out");
    voice_cancel(engine);
    s.key_router.cancel(
        {s.client_token, s.focus_epoch,
         msime::linux_host::KeyRouterAdapter::lease_token(s.client_token,
                                                           s.session)});
    s.voice_consumed_keys.clear();
    s.voice_hold_key = 0;
    s.voice_hold_generation = 0;
    s.voice_space_consumed = false;
    s.focused = false;
#ifdef MSIME_IBUS_MODE_BADGE
    s.mode_hint_after_focus = false;
    dismiss_mode_badge(engine);
#endif
    if (panel_input_engine == engine) panel_input_engine = nullptr;
    ++s.focus_epoch;
    s.focused_context.clear();
    s.focused_client.clear();
    s.surrounding_utf16 = false;
    s.stop_clipboard_monitor();
    s.native_compose.reset();
    s.reset_mode_modifiers();
    s.backspace_hold.reset();
    s.key_repeat.reset();
    s.ai_context.clear();
    s.forget_smart_punctuation_shadow();
    s.invalidate_providers();
    s.surrounding_text.clear();
    s.surrounding_valid = false;
    s.surrounding_cursor = 0;
    s.surrounding_anchor = 0;
    s.last_smart_punctuation = 0;
    s.last_smart_punctuation_time = 0;
    s.smart_punctuation_rejected = 0;
    s.paired_tracker.clear();
    sync_music(engine);
    // 离开客户端时上屏打开的韩文音节、注音转换、越南文单词或藏文音节串（`commits_on_blur`）。render() 用 IBUS_ENGINE_PREEDIT_COMMIT 模式画它，所以 IBus 已经把这段预编辑交给了被离开的客户端；这里再上屏运行时的副本会打两遍，或者打进下一个获得焦点的客户端。会话仍然结束它，不留下任何正在组字的内容。
    const int blur_scheme = msime::linux_host::scheme_rules(s.view);
    const bool blur_composition =
        s.session && blur_scheme >= 0 && msime::linux_host::scheme::CommitsOnBlur(blur_scheme) &&
        !s.view.value("editing_text", std::string{}).empty();
    if (blur_composition) {
      // The source is read from the view the composition was typed under, before the focus result replaces it.
      const auto source = typing_source(s);
      const auto left = response(s.focus_session(false));
      // IBus writes the syllable as the preedit, not through commit_text, so it is counted here as typed text.
      if (left.contains("commit") && left.at("commit").is_string())
        record_typing_statistics(engine, left.at("commit").get<std::string>(), source);
      s.view = left.at("view");
    } else if (s.session)
      apply(engine, s.focus_session(false));
    clear(engine);
    publish_mode(engine);
    floating_toolbar_focus_out(engine);
  });
}
// 「宣传水杉输入法」：先把正在输入的组字上屏，再插入固定的产品介绍（kPromotionText），不改动用户常用语。由工具栏菜单项进入。
void commit_promotion(IBusEngine *engine) {
  auto &s = state(engine);
  if (s.session && !s.view.at("editing_text").get<std::string>().empty())
    apply(engine, msime_client_command(s.session, MSIME_FINISH_COMPOSITION));
  commit_text(engine, msime::linux_host::kPromotionText, msime::linux_host::TypingSource::Local);
}
void property_activate(IBusEngine *engine, const gchar *name, guint value) {
  const std::string candidate_name = name ? name : "";
  if (candidate_name == "InputEnabled" || candidate_name == "ChinesePunctuation" ||
      candidate_name == "CharacterWidth") {
    const char *target = candidate_name == "InputEnabled" ? "InputMode"
        : candidate_name == "ChinesePunctuation" ? "Punctuation" : "CharacterMode";
    property_activate(engine, target, value);
    return;
  }
  if (candidate_name == "CandidatePreviousPage" ||
      candidate_name == "CandidateNextPage") {
    if (value != PROP_STATE_UNCHECKED && value != PROP_STATE_CHECKED)
      return;
    // 托盘菜单「候选翻页」里的上一页、下一页也是指针翻页，同面板的翻页按钮一样先开启新的一轮。
    pointer_turn(engine);
    page(engine, candidate_name == "CandidatePreviousPage"
                   ? MSIME_PREVIOUS_PAGE
                   : MSIME_NEXT_PAGE);
    return;
  }
  if (candidate_name.rfind("CandidateReadAloud", 0) == 0) {
    if (value != PROP_STATE_UNCHECKED && value != PROP_STATE_CHECKED)
      return;
    guarded(engine, "candidate_read_aloud", [&] {
      auto &s = state(engine);
      if (!s.session || !s.focused || s.blocked || !s.input_enabled)
        return;
      if (s.rendered_session != s.session || !s.rendered_candidates.is_array() ||
          !s.rendered_view.is_object() ||
          s.rendered_view.value("generation", uint64_t{0}) !=
              s.view.value("generation", uint64_t{0}))
        return;
      for (const auto &candidate : s.rendered_candidates) {
        if (candidate_name != candidate_action_name("CandidateReadAloud", candidate.at("id")))
          continue;
        // 不经过 Engine，组字不变；起不来 spd-say 时用辅助区域那句提示告诉用户。
        const auto text = msime::read_aloud::text_for(candidate.value("text", std::string{}),
                                                      displayed_candidate_gloss(s, candidate));
        if (text && !msime::linux_host::read_aloud(*text))
          show_candidate_menu_hint(engine, s.rendered_view.value("generation", uint64_t{0}),
                                   msime::linux_host::read_aloud_failure_notice);
        return;
      }
    });
    return;
  }
  if (candidate_name.rfind("CandidatePersonalWordbook", 0) == 0) {
    if (value != PROP_STATE_UNCHECKED && value != PROP_STATE_CHECKED)
      return;
    guarded(engine, "candidate_personal_wordbook", [&] {
      auto &s = state(engine);
      if (!s.session || !s.focused || s.blocked || !s.input_enabled)
        return;
      if (s.rendered_session != s.session || !s.rendered_candidates.is_array() ||
          !s.rendered_view.is_object() ||
          s.rendered_view.value("generation", uint64_t{0}) !=
              s.view.value("generation", uint64_t{0}))
        return;
      for (const auto &candidate : s.rendered_candidates) {
        if (candidate_name != candidate_action_name("CandidatePersonalWordbook", candidate.at("id")))
          continue;
        const auto gloss = displayed_candidate_gloss(s, candidate);
        if (gloss.empty())
          return;
        // 不经过 Engine，组字不变；结果用辅助区域那句提示告诉用户。
        const auto notice = msime::linux_host::add_to_personal_wordbook(
            configured.value("preferences_directory", std::string{}),
            candidate.value("text", std::string{}), gloss);
        show_candidate_menu_hint(engine, s.rendered_view.value("generation", uint64_t{0}), notice);
        return;
      }
    });
    return;
  }
  if (candidate_name.rfind("CandidatePin", 0) == 0 ||
      candidate_name.rfind("CandidateRemove", 0) == 0 ||
      candidate_name.rfind("CandidateFix", 0) == 0 ||
      candidate_name.rfind("CandidateClear", 0) == 0) {
    guarded(engine, "candidate_property", [&] {
      auto &s = state(engine);
      if (!s.session || !s.focused || s.blocked || !s.input_enabled)
        return;
      if (s.rendered_session != s.session || !s.rendered_candidates.is_array() ||
          !s.rendered_view.is_object() ||
          s.rendered_view.value("generation", uint64_t{0}) !=
              s.view.value("generation", uint64_t{0}))
        return;
      for (const auto &candidate : s.rendered_candidates) {
        const auto &id = candidate.at("id");
        const bool pin = candidate_name == candidate_action_name("CandidatePin", id);
        const bool remove = candidate_name == candidate_action_name("CandidateRemove", id);
        const bool clear = candidate_name == candidate_action_name("CandidateClear", id);
        uint8_t position = 0;
        for (uint8_t slot = 1; slot <= 5; ++slot) {
          if (candidate_name == candidate_action_name(
                  (std::string("CandidateFix") + std::to_string(slot)).c_str(), id)) {
            position = slot;
            break;
          }
        }
        if (!pin && !remove && !clear && position == 0)
          continue;
        if (id.at("session").get<uint64_t>() != s.session)
          return;
        const auto source = candidate.value("source", 0);
        if (!msime::linux_host::candidate_dictionary_actions_available(s.rendered_scheme, source))
          return;
        const auto generation = id.at("generation").get<uint64_t>();
        const auto index = id.at("index").get<size_t>();
        if (remove && !msime::linux_host::candidate_dictionary_removal_available(
                          s.rendered_scheme, source,
                          candidate.value("text", std::string{})))
          return;
        if (pin)
          apply(engine, msime_client_pin_candidate(s.session, generation, index));
        else if (remove)
          apply(engine, msime_client_remove_candidate(s.session, generation, index));
        else if (clear)
          apply(engine, msime_client_clear_candidate_position(s.session, generation, index));
        else
          apply(engine, msime_client_fix_candidate_position(s.session, generation, index, position));
        return;
      }
    });
    return;
  }
  if (candidate_name.rfind("NineKeySpelling/", 0) == 0) {
    guarded(engine, "nine_key_spelling", [&] {
      auto &s = state(engine);
      if (!s.session || !s.focused || s.blocked || !s.input_enabled ||
          s.rendered_session != s.session || !s.rendered_view.is_object() ||
          !s.rendered_view.value("nine_key", false) ||
          s.rendered_view.value("generation", uint64_t{0}) !=
              s.view.value("generation", uint64_t{0}))
        return;
      const auto spellings = s.rendered_view.value("nine_key_spellings", Json::array());
      if (!spellings.is_array())
        return;
      const auto generation = s.rendered_view.value("generation", uint64_t{0});
      for (size_t index = 0; index < spellings.size(); ++index) {
        if (!spellings.at(index).is_string() ||
            candidate_name != nine_key_spelling_action_name(s.session, generation, index))
          continue;
        apply(engine, msime_client_choose_nine_key_spelling(
                         s.session, generation, index));
        return;
      }
    });
    return;
  }
  auto &s = state(engine);
  const std::string property_name = name ? name : "";
  if (property_name == "VoiceCancel") {
    if (s.focused && !s.blocked && s.voice_active)
      guarded(engine, "voice_menu_cancel", [&] { voice_cancel(engine); });
    return;
  }
  if (property_name == "ClipboardHistory/OpenPanel") {
    if (s.focused && !s.blocked && !launch_desktop_panel("clipboard"))
      g_warning("Cannot start MSIME clipboard panel launcher");
    return;
  }
  if (property_name == "TranslateSentence") {
    if (s.focused && !s.blocked && s.input_enabled && s.session)
      guarded(engine, "translate_sentence", [&] { translate_sentence(engine); });
    return;
  }
  if (property_name.rfind("DesktopTools/", 0) == 0) {
    if (!s.focused || s.blocked)
      return;
    if (property_name == "DesktopTools/VoiceEnabled") {
      if (menu_save_pending || !s.focused || s.blocked ||
          (value != PROP_STATE_CHECKED && value != PROP_STATE_UNCHECKED))
        return;
      save_menu_preference(engine, MenuPreference::VoiceEnabled, value == PROP_STATE_CHECKED);
      return;
    }
    if (property_name == "DesktopTools/RetrySave") {
      if (!menu_save_pending && failed_menu_save &&
          failed_menu_save->configuration == configuration_generation &&
          failed_menu_save->directory == configured.value("preferences_directory", std::string{})) {
        const auto retry = *failed_menu_save;
        save_menu_preference(engine, retry.preference, retry.value);
      }
      return;
    }
    if (property_name == "DesktopTools/ToolbarEnabled") {
      if (value == PROP_STATE_CHECKED || value == PROP_STATE_UNCHECKED)
        save_menu_preference(engine, MenuPreference::Toolbar, value == PROP_STATE_CHECKED);
      return;
    }
    if (property_name == "DesktopTools/Vocabulary") {
      if (!launch_desktop_panel(msime::vocabulary_due::kPanelRoute))
        g_warning("Cannot start MSIME desktop panel launcher");
      return;
    }
    for (const auto &action : desktop_panel_actions) {
      if (property_name == action.property) {
        if (!desktop_panel_offered(action)) return;
        if (!launch_desktop_panel(action.panel))
          g_warning("Cannot start MSIME desktop panel launcher");
        return;
      }
    }
    return;
  }
  if (property_name.rfind("Toolbar/", 0) == 0) {
    if (!s.focused || s.blocked)
      return;
    for (const auto &[key, panel] : {std::pair{"Toolbar/Emoji", "emoji"}, std::pair{"Toolbar/ScreenKeyboard", "keyboard"},
                                     std::pair{"Toolbar/Handwriting", "handwriting"}, std::pair{"Toolbar/Settings", "settings"},
                                     std::pair{"Toolbar/Help", "help"}, std::pair{"Toolbar/About", "about"},
                                     std::pair{"Toolbar/Feedback", "feedback"}}) {
      if (property_name != key) continue;
      if (std::string_view(panel) == "handwriting" && MSIME_EDITION_HANDWRITING == 0) return;
      if (!launch_desktop_panel(panel))
        g_warning("Cannot start MSIME desktop panel launcher");
      return;
    }
    if (property_name == "Toolbar/Promotion") {
      guarded(engine, "toolbar_promotion", [&] { commit_promotion(engine); });
      return;
    }
    if (property_name == "Toolbar/Website") {
      GError *error = nullptr;
      if (!g_app_info_launch_default_for_uri(msime::linux_host::kWebsiteUrl, nullptr, &error))
        g_warning("Cannot open %s", msime::linux_host::kWebsiteUrl);
      if (error) g_error_free(error);
      return;
    }
    // 工具栏的方案子菜单转给菜单里同一个方案的属性，走同一条保存路径。
    if (property_name.rfind("Toolbar/InputScheme/", 0) == 0) {
      if (value != PROP_STATE_CHECKED) return;
      const auto scheme = property_name.substr(std::string("Toolbar/InputScheme/").size());
      if (!scheme_offered(scheme)) return;
      property_activate(engine, scheme_property_key(scheme), PROP_STATE_CHECKED);
      return;
    }
    const char *target =
        property_name == "Toolbar/InputMode" ? "InputMode"
        : property_name == "Toolbar/Fullwidth" ? "CharacterMode"
        : property_name == "Toolbar/Punctuation" ? "Punctuation"
        : property_name == "Toolbar/CharacterSet" ? "TraditionalOutput"
        : property_name == "Toolbar/Voice" ? "VoiceInput"
        : nullptr;
    if (target && (value == PROP_STATE_CHECKED || value == PROP_STATE_UNCHECKED))
      property_activate(engine, target, value);
    return;
  }
  const bool clipboard_item =
      property_name.rfind("ClipboardHistory/", 0) == 0 &&
      property_name != "ClipboardHistory/Refresh" &&
      property_name != "ClipboardHistory/Latest" &&
      property_name.rfind("ClipboardHistory/Clear/", 0) != 0 &&
      property_name.rfind("ClipboardHistory/Remove/", 0) != 0;
  const bool clipboard_remove = property_name.rfind("ClipboardHistory/Remove/", 0) == 0;
  const bool clipboard_clear =
      property_name.rfind("ClipboardHistory/Clear/", 0) == 0;
  if (!name ||
      (!(clipboard_item || clipboard_remove || clipboard_clear) &&
       property_name != "ClipboardHistory/Refresh" &&
       std::string(name) != "InputMode" &&
       std::string(name) != "ClipboardHistory/Enabled" &&
       std::string(name) != "VoiceInput" &&
       std::string(name) != "CloudCandidates" &&
       std::string(name) != "CandidateTranslations" &&
       property_name != "CantoneseReading" &&
       property_name.rfind("TranslationLanguage/", 0) != 0 &&
       std::string(name) != "Punctuation" &&
       std::string(name) != "SmartPunctuation" &&
       std::string(name) != "SmartPunctuationRepeat" &&
       std::string(name) != "PairedPunctuation" &&
       std::string(name) != "PunctuationLock/follow" &&
       std::string(name) != "PunctuationLock/chinese" &&
       std::string(name) != "PunctuationLock/english" &&
       std::string(name) != "CharacterMode" &&
       std::string(name) != "TraditionalOutput" &&
       std::string(name) != "EnglishCandidates" &&
       std::string(name) != "EnglishMode" &&
       std::string(name) != "Helpcode" &&
       property_name.rfind("HelpcodeSchema/", 0) != 0 &&
       std::string(name) != "EmojiCandidates" &&
       std::string(name) != "KaomojiCandidates" &&
       std::string(name) != "SymbolCandidates" &&
       std::string(name) != "CandidateLayout/Vertical" &&
       std::string(name) != "CandidateLayout/Horizontal" &&
       property_name.rfind("GlobalTheme/", 0) != 0 &&
       property_name.rfind("CandidatePageSize/", 0) != 0 &&
       property_name.rfind("FrequencyMode/", 0) != 0 &&
       std::string(name) != "NumberRowSelection" &&
       std::string(name) != "NineKey" &&
       property_name.rfind("LocalModes/", 0) != 0 &&
       std::string(name) != "WordCharacter" &&
       std::string(name) != "PreeditStyle/raw" &&
       std::string(name) != "PreeditStyle/pinyin" &&
       std::string(name) != "PreeditStyle/empty" &&
       std::string(name) != "CandidateTheme/follow" &&
       std::string(name) != "CandidateTheme/light" &&
       std::string(name) != "CandidateTheme/dark" &&
       std::string(name) != "Scheme/Chinese" &&
       std::string(name) != "Scheme/Japanese" &&
       std::string(name) != "Scheme/Korean" &&
       property_name != "Scheme/Quanpin" &&
       property_name != "Scheme/Shuangpin" && property_name != "Scheme/Wubi" &&
       property_name != "Scheme/Cantonese" && property_name != "Scheme/Zhuyin" &&
       property_name != "Scheme/Vietnamese" && property_name != "Scheme/Tibetan" &&
       property_name != "Scheme/Stroke" &&
       property_name.rfind("ShuangpinProfile/", 0) != 0) ||
      !s.focused || s.blocked ||
      (value != PROP_STATE_CHECKED && value != PROP_STATE_UNCHECKED))
    return;
  guarded(engine, "property_activate", [&] {
    const auto mixed_input = configured.at("preferences").value(
        "mixed_input", Json::object());
    const auto mixed_input_value = [&](const char *key, bool fallback) {
      if (!mixed_input.is_object()) return fallback;
      const auto setting = mixed_input.find(key);
      return setting != mixed_input.end() && setting->is_boolean()
                 ? setting->get<bool>()
                 : fallback;
    };
    if (property_name == "ClipboardHistory/Enabled") {
      if (menu_save_pending || !s.focused || s.blocked) return;
      save_menu_preference(engine, MenuPreference::ClipboardHistoryEnabled, value == PROP_STATE_CHECKED);
      publish_mode(engine);
      return;
    }
    if (property_name.rfind("ClipboardHistory/", 0) == 0 &&
        (!s.clipboard_enabled || !s.input_enabled))
      return;
    if (property_name == "VoiceInput") {
      if (!s.voice_enabled || s.voice_provider_socket.empty())
        return;
      if (value == PROP_STATE_CHECKED)
        voice_start(engine);
      else if (s.voice_active)
        voice_stop(engine);
      return;
    }
    if (property_name == "CloudCandidates") {
      const bool enabled = value == PROP_STATE_CHECKED;
      if (menu_save_pending || enabled == s.cloud_candidates)
        return;
      const auto directory = configured.value("preferences_directory", std::string{});
      if (!directory.empty() && directory.front() == '/') {
        save_menu_preference(engine, MenuPreference::CloudCandidates, enabled);
        return;
      }
      s.cloud_candidates_override = enabled;
      s.cloud_candidates = enabled;
      s.invalidate_providers();
      // The session refuses cloud answers its own preferences turn off, and one opened while the override was off keeps them off until it hears otherwise.
      sync_session_preferences(engine);
      publish_mode(engine);
      if (enabled) online_schedule(engine);
      return;
    }
    if (property_name == "CandidateTranslations") {
      const bool enabled = value == PROP_STATE_CHECKED;
      if (menu_save_pending || enabled == s.candidate_translations)
        return;
      const auto directory = configured.value("preferences_directory", std::string{});
      if (!directory.empty() && directory.front() == '/') {
        save_menu_preference(engine, MenuPreference::CandidateTranslations, enabled);
        return;
      }
      s.candidate_translations_override = enabled;
      s.candidate_translations = enabled;
      s.invalidate_providers();
      sync_session_preferences(engine);
      clear_candidate_translations(engine);
      publish_mode(engine);
      if (enabled)
        translation_schedule(engine);
    settled_rerank_schedule(engine);
      return;
    }
    if (property_name.rfind("TranslationLanguage/", 0) == 0) {
      if (value != PROP_STATE_CHECKED || menu_save_pending)
        return;
      const auto selected = property_name.substr(
          std::string("TranslationLanguage/").size());
      if (selected != "en" && selected != "fr" && selected != "ja" &&
          selected != "es" && selected != "ru" && selected != "de" &&
          selected != "ko")
        return;
      if (selected == s.translation_target_language)
        return;
      const auto directory = configured.value("preferences_directory", std::string{});
      if (!directory.empty() && directory.front() == '/') {
        save_menu_preference(engine, MenuPreference::TranslationLanguage, selected);
        return;
      }
      s.translation_target_language_override = selected;
      s.translation_target_language = selected;
      s.invalidate_providers();
      sync_session_preferences(engine);
      clear_candidate_translations(engine);
      publish_mode(engine);
      if (s.candidate_translations)
        translation_schedule(engine);
    settled_rerank_schedule(engine);
      return;
    }
    if (property_name == "NumberRowSelection") {
      if (s.view.value("nine_key", false) || menu_save_pending ||
          s.number_row_selection == (value == PROP_STATE_CHECKED))
        return;
      const auto directory = configured.value("preferences_directory", std::string{});
      if (!directory.empty() && directory.front() == '/') {
        save_menu_preference(engine, MenuPreference::NumberRowSelection, value == PROP_STATE_CHECKED);
        return;
      }
      s.number_row_selection = value == PROP_STATE_CHECKED;
      s.number_row_override = s.number_row_selection;
      publish_mode(engine);
      return;
    }
    if (property_name == "NineKey") {
      const bool enabled = value == PROP_STATE_CHECKED;
      const auto active_scheme = effective_scheme(s);
      if (menu_save_pending || active_scheme != "quanpin" ||
          s.view.value("nine_key", false) == enabled)
        return;
      const auto directory = configured.value("preferences_directory", std::string{});
      if (!directory.empty() && directory.front() == '/') {
        save_menu_preference(engine, MenuPreference::NineKey, enabled);
        return;
      }
      if (s.session)
        apply(engine, msime_client_command(s.session, MSIME_FINISH_COMPOSITION));
      s.close();
      s.nine_key_override = enabled;
      s.open();
      if (s.session)
        apply(engine, s.focus_session(true));
      publish_mode(engine);
      return;
    }
    if (property_name.rfind("LocalModes/", 0) == 0) {
      const auto key = property_name.substr(std::string("LocalModes/").size());
      const auto allowed = [](const std::string &value) {
        return value == "unicode" || value == "date_time" ||
               value == "quick_phrase" || value == "emoji" ||
               value == "kaomoji" || value == "super_jianpin" ||
               value == "temporary_english" || value == "temporary_japanese" ||
               value == "chaizi" || value == "expression" || value == "command" ||
               value == "mention";
      };
      if (!allowed(key))
        return;
      const auto configured_modes = configured.at("preferences").value(
          "local_modes", Json::object());
      const bool current = s.local_mode_overrides.contains(key)
                               ? s.local_mode_overrides.at(key).get<bool>()
                               : configured_modes.value(
                                     key, msime::linux_host::local_mode_enabled_by_default(key));
      const bool enabled = value == PROP_STATE_CHECKED;
      if (current == enabled)
        return;
      if (menu_save_pending) return;
      const auto directory = configured.value("preferences_directory", std::string{});
      if (!directory.empty() && directory.front() == '/') {
        // Persist first. The save callback applies the accepted snapshot and
        // recreates the runtime through apply_live_preferences; a failed or
        // conflicting write must not leave a session-only value visible.
        save_menu_preference(engine, MenuPreference::LocalMode,
                             Json{{"key", key}, {"enabled", enabled}});
        return;
      }
      if (s.session)
        apply(engine, msime_client_command(s.session, MSIME_FINISH_COMPOSITION));
      s.close();
      s.local_mode_overrides[key] = enabled;
      s.open();
      if (s.session)
        apply(engine, s.focus_session(true));
      publish_mode(engine);
      return;
    }
    if (property_name == "WordCharacter") {
      const bool enabled = value == PROP_STATE_CHECKED;
      if (menu_save_pending || s.word_character_override.value_or(s.word_character.enabled) == enabled)
        return;
      const auto directory = configured.value("preferences_directory", std::string{});
      if (!directory.empty() && directory.front() == '/') {
        save_menu_preference(engine, MenuPreference::WordCharacter, enabled);
        return;
      }
      s.word_character_override = enabled;
      s.word_character.enabled = enabled;
      publish_mode(engine);
      return;
    }
    if (property_name.rfind("HelpcodeSchema/", 0) == 0) {
      const auto selected = property_name.substr(std::string("HelpcodeSchema/").size());
      if (selected != "lantian" && selected != "ziranma" && selected != "shouyou2_0" &&
          selected != "shouyouplus" && selected != "xiaohe" && selected != "jiajia" &&
          selected != "wubi86")
        return;
      const auto active_scheme = effective_scheme(s);
      if (active_scheme != "quanpin" && active_scheme != "shuangpin")
        return;
      // 辅助码表包生效时，选回存着的那个方案也是一次切换：它要停用插件。
      const bool pack_active = !s.helpcode_schema_override &&
          !msime::linux_host::helpcode_pack(configured.at("preferences"), active_scheme).empty();
      if (!pack_active &&
          s.helpcode_schema_override.value_or(
              configured.at("preferences").value(active_scheme + "_helpcode", Json::object())
                  .value("schema", std::string(msime::linux_host::default_helpcode_schema(
                                       active_scheme)))) == selected)
        return;
      if (menu_save_pending || value != PROP_STATE_CHECKED) return;
      const auto directory = configured.value("preferences_directory", std::string{});
      if (!directory.empty() && directory.front() == '/') {
        save_menu_preference(engine, active_scheme == "quanpin" ? MenuPreference::QuanpinHelpcodeSchema
                                                                : MenuPreference::ShuangpinHelpcodeSchema, selected);
        return;
      }
      if (s.session)
        apply(engine, msime_client_command(s.session, MSIME_FINISH_COMPOSITION));
      s.close();
      s.helpcode_schema_override = selected;
      s.open();
      if (s.session)
        apply(engine, s.focus_session(true));
      publish_mode(engine);
      return;
    }
    if (property_name.rfind("FrequencyMode/", 0) == 0) {
      if (value != PROP_STATE_CHECKED || menu_save_pending) return;
      const auto selected = property_name.substr(std::string("FrequencyMode/").size());
      if (selected != "disabled" && selected != "pin" && selected != "halve" &&
          selected != "linear" && selected != "promote")
        return;
      if (s.frequency_mode_override.value_or(
              configured.at("preferences").value("frequency", Json::object())
                  .value("mode", "promote")) == selected)
        return;
      const auto directory = configured.value("preferences_directory", std::string{});
      if (!directory.empty() && directory.front() == '/') {
        save_menu_preference(engine, MenuPreference::FrequencyMode, selected);
        return;
      }
      if (s.session)
        apply(engine, msime_client_command(s.session, MSIME_FINISH_COMPOSITION));
      s.close();
      s.frequency_mode_override = selected;
      s.open();
      if (s.session)
        apply(engine, s.focus_session(true));
      publish_mode(engine);
      return;
    }
    const auto restart_with_frequency_override = [&](std::optional<uint8_t> trigger,
                                                      std::optional<uint8_t> step) {
      if (s.session)
        apply(engine, msime_client_command(s.session, MSIME_FINISH_COMPOSITION));
      s.close();
      if (trigger) s.frequency_trigger_count_override = *trigger;
      if (step) s.frequency_linear_step_override = *step;
      s.open();
      if (s.session)
        apply(engine, s.focus_session(true));
      publish_mode(engine);
    };
    if (property_name.rfind("FrequencyTriggerCount/", 0) == 0) {
      if (value != PROP_STATE_CHECKED || menu_save_pending) return;
      const auto suffix = property_name.substr(std::string("FrequencyTriggerCount/").size());
      if (suffix.size() != 1 || suffix.front() < '1' || suffix.front() > '9') {
        if (suffix != "10") return;
      }
      const auto selected = static_cast<uint8_t>(std::stoi(suffix));
      if (s.frequency_trigger_count == selected) return;
      const auto directory = configured.value("preferences_directory", std::string{});
      if (!directory.empty() && directory.front() == '/') {
        save_menu_preference(engine, MenuPreference::FrequencyTriggerCount, selected);
        return;
      }
      restart_with_frequency_override(selected, std::nullopt);
      return;
    }
    if (property_name.rfind("FrequencyLinearStep/", 0) == 0) {
      if (value != PROP_STATE_CHECKED || menu_save_pending) return;
      const auto suffix = property_name.substr(std::string("FrequencyLinearStep/").size());
      if (suffix.size() != 1 || suffix.front() < '1' || suffix.front() > '9') {
        if (suffix != "10") return;
      }
      const auto selected = static_cast<uint8_t>(std::stoi(suffix));
      if (s.frequency_linear_step == selected) return;
      const auto directory = configured.value("preferences_directory", std::string{});
      if (!directory.empty() && directory.front() == '/') {
        save_menu_preference(engine, MenuPreference::FrequencyLinearStep, selected);
        return;
      }
      restart_with_frequency_override(std::nullopt, selected);
      return;
    }
    if (property_name == "Learning") {
      if (menu_save_pending || s.private_input) return;
      const bool enabled = value == PROP_STATE_CHECKED;
      if (enabled == s.learning) return;
      const auto directory = configured.value("preferences_directory", std::string{});
      if (!directory.empty() && directory.front() == '/') {
        save_menu_preference(engine, MenuPreference::Learning, enabled);
        return;
      }
      if (s.session)
        apply(engine, msime_client_command(s.session, MSIME_FINISH_COMPOSITION));
      s.close();
      s.learning_override = enabled;
      s.open();
      if (s.session)
        apply(engine, s.focus_session(true));
      publish_mode(engine);
      return;
    }
    if (property_name == "ShuangpinPreedit") {
      const auto active_scheme = effective_scheme(s);
      if (active_scheme != "shuangpin" || menu_save_pending)
        return;
      const bool enabled = value == PROP_STATE_CHECKED;
      if (enabled == s.shuangpin_preedit_uses_raw)
        return;
      const auto directory = configured.value("preferences_directory", std::string{});
      if (!directory.empty() && directory.front() == '/') {
        save_menu_preference(engine, MenuPreference::ShuangpinPreedit, enabled);
        return;
      }
      if (s.session)
        apply(engine, msime_client_command(s.session, MSIME_FINISH_COMPOSITION));
      s.close();
      s.shuangpin_preedit_override = enabled;
      s.open();
      if (s.session)
        apply(engine, s.focus_session(true));
      publish_mode(engine);
      return;
    }
    if (property_name == "WubiCodeHint" || property_name == "CantoneseReading") {
      const bool cantonese = property_name == "CantoneseReading";
      if (!s.input_enabled || effective_scheme(s) != (cantonese ? "cantonese" : "wubi") || menu_save_pending)
        return;
      const bool enabled = value == PROP_STATE_CHECKED;
      if (enabled == (cantonese ? s.cantonese_reading : s.wubi_code_hint))
        return;
      const auto directory = configured.value("preferences_directory", std::string{});
      if (!directory.empty() && directory.front() == '/') {
        save_menu_preference(engine, cantonese ? MenuPreference::CantoneseReading
                                             : MenuPreference::WubiCodeHint, enabled);
        return;
      }
      // 没有偏好目录时只能重建会话，把本次的注释开关交给引擎。
      if (s.session)
        apply(engine, msime_client_command(s.session, MSIME_FINISH_COMPOSITION));
      s.close();
      if (cantonese) s.cantonese_reading_override = enabled;
      else s.wubi_code_hint_override = enabled;
      s.open();
      if (s.session)
        apply(engine, s.focus_session(true));
      publish_mode(engine);
      return;
    }
    if (property_name == "WubiAutoCommitUnique") {
      const auto active_scheme = effective_scheme(s);
      if (active_scheme != "wubi" || menu_save_pending)
        return;
      const bool enabled = value == PROP_STATE_CHECKED;
      if (enabled == s.wubi_auto_commit_unique)
        return;
      const auto directory = configured.value("preferences_directory", std::string{});
      if (!directory.empty() && directory.front() == '/') {
        save_menu_preference(engine, MenuPreference::WubiAutoCommitUnique, enabled);
        return;
      }
      // 和上面的双拼原始预编辑一样：这个开关由 runtime 判定，没有偏好目录就不会重读，
      // 只能重建会话把 override 交给它，否则菜单显示已关、四码唯一仍然自动上屏。
      if (s.session)
        apply(engine, msime_client_command(s.session, MSIME_FINISH_COMPOSITION));
      s.close();
      s.wubi_auto_commit_unique_override = enabled;
      s.open();
      if (s.session)
        apply(engine, s.focus_session(true));
      publish_mode(engine);
      return;
    }
    if (property_name.rfind("CandidatePageSize/", 0) == 0) {
      try {
        if (value != PROP_STATE_CHECKED || menu_save_pending) return;
        const auto suffix = property_name.substr(std::string("CandidatePageSize/").size());
        uint8_t selected = 0;
        if (suffix == "10")
          selected = 10;
        else if (suffix.size() == 1 && suffix.front() >= '1' && suffix.front() <= '9')
          selected = static_cast<uint8_t>(suffix.front() - '0');
        else
          return;
        if (s.candidate_page_size_override.value_or(
                configured.at("preferences").value("candidate_page_size", 6)) == selected)
          return;
        const auto directory = configured.value("preferences_directory", std::string{});
        if (!directory.empty() && directory.front() == '/') {
          save_menu_preference(engine, MenuPreference::CandidatePageSize, selected);
          return;
        }
        if (!s.session) return;
        s.candidate_page_size_override = static_cast<uint8_t>(selected);
        s.view = response(msime_client_set_candidate_page_size(
                         s.session, static_cast<uint8_t>(selected))).at("view");
        render(engine, s.view);
        publish_mode(engine);
      } catch (...) {
      }
      return;
    }
    if (property_name.rfind("ShuangpinProfile/", 0) == 0) {
      if (value != PROP_STATE_CHECKED || menu_save_pending) return;
      const auto selected = property_name.substr(std::string("ShuangpinProfile/").size());
      if (std::none_of(msime::linux_host::kShuangpinProfileNames.begin(),
                       msime::linux_host::kShuangpinProfileNames.end(),
                       [&](const auto &profile) { return selected == profile.value; }))
        return;
      if (s.shuangpin_profile_override.value_or(
              configured.at("preferences").value("shuangpin_profile", "xiaohe")) == selected)
        return;
      const auto directory = configured.value("preferences_directory", std::string{});
      if (!directory.empty() && directory.front() == '/') {
        save_menu_preference(engine, MenuPreference::ShuangpinProfile, selected);
        return;
      }
      if (s.session)
        apply(engine, msime_client_command(s.session, MSIME_FINISH_COMPOSITION));
      s.close();
      s.shuangpin_profile_override = selected;
      s.open();
      if (s.session)
        apply(engine, s.focus_session(true));
      publish_mode(engine);
      return;
    }
    if (property_name == "ClipboardHistory/Refresh") {
      if (!s.input_enabled || s.clipboard_history_path.empty())
        return;
      ++s.clipboard_generation;
      s.clipboard_items_cache.clear();
      s.clipboard_loaded = false;
      publish_mode(engine);
      return;
    }
    if (clipboard_remove || clipboard_item) {
      for (size_t index = 0; index < s.clipboard_items_cache.size(); ++index) {
        const auto expected = std::string(clipboard_remove
            ? "ClipboardHistory/Remove/" : "ClipboardHistory/") +
            std::to_string(s.clipboard_generation) + "/" + std::to_string(index);
        if (property_name != expected)
          continue;
        const auto text = s.clipboard_items_cache[index];
        if (clipboard_remove) {
          if (clipboard_delete(s.clipboard_history_path, text)) {
            s.clipboard_items_cache.clear();
            s.clipboard_loaded = false;
            ++s.clipboard_generation;
            publish_mode(engine);
          }
        } else {
          commit_text(engine, text);
        }
        return;
      }
      return;
    }
    if (clipboard_clear) {
      const auto expected = std::string("ClipboardHistory/Clear/") +
                            std::to_string(s.clipboard_generation);
      if (property_name != expected)
        return;
      if (!clipboard_delete(s.clipboard_history_path, std::nullopt))
        return;
      s.clipboard_items_cache.clear();
      s.clipboard_loaded = false;
      ++s.clipboard_generation;
      publish_mode(engine);
      return;
    }
    if (property_name == "PairedPunctuation") {
      if (menu_save_pending || (value == PROP_STATE_CHECKED) == s.paired_punctuation) return;
      const auto directory = configured.value("preferences_directory", std::string{});
      if (!directory.empty() && directory.front() == '/') {
        save_menu_preference(engine, MenuPreference::PairedPunctuation, value == PROP_STATE_CHECKED);
        return;
      }
      const bool enabled = value == PROP_STATE_CHECKED;
      if (s.session) {
        s.view = response(msime_client_set_paired_punctuation(s.session, enabled));
        render(engine, s.view);
      }
      s.paired_punctuation_override = enabled;
      s.paired_punctuation = enabled;
      s.paired_tracker.clear();
      publish_mode(engine);
      return;
    }
    if (std::string(name) == "SmartPunctuation") {
      if (menu_save_pending || (value == PROP_STATE_CHECKED) == s.smart_punctuation) return;
      const auto directory = configured.value("preferences_directory", std::string{});
      if (!directory.empty() && directory.front() == '/') {
        save_menu_preference(engine, MenuPreference::SmartPunctuation, value == PROP_STATE_CHECKED);
        return;
      }
      s.smart_punctuation = value == PROP_STATE_CHECKED;
      s.smart_punctuation_override = s.smart_punctuation;
      if (!s.smart_punctuation) {
        s.last_smart_punctuation = 0;
        s.smart_punctuation_rejected = 0;
      }
      publish_mode(engine);
      return;
    }
    if (std::string(name) == "SmartPunctuationRepeat") {
      if (menu_save_pending || (value == PROP_STATE_CHECKED) == s.smart_punctuation_repeat) return;
      const auto directory = configured.value("preferences_directory", std::string{});
      if (!directory.empty() && directory.front() == '/') {
        save_menu_preference(engine, MenuPreference::SmartPunctuationRepeat, value == PROP_STATE_CHECKED);
        return;
      }
      s.smart_punctuation_repeat = value == PROP_STATE_CHECKED;
      s.smart_repeat_override = s.smart_punctuation_repeat;
      if (!s.smart_punctuation_repeat) {
        s.last_smart_punctuation = 0;
        s.smart_punctuation_rejected = 0;
      }
      publish_mode(engine);
      return;
    }
    if (std::string(name) == "CharacterMode") {
      if (menu_save_pending || s.fullwidth == (value == PROP_STATE_CHECKED)) return;
      const auto directory = configured.value("preferences_directory", std::string{});
      if (!directory.empty() && directory.front() == '/') {
        save_menu_preference(engine, MenuPreference::CharacterWidth,
                             value == PROP_STATE_CHECKED);
        return;
      }
      s.fullwidth = value == PROP_STATE_CHECKED;
      s.paired_tracker.clear();
      if (s.session) {
        s.view = response(msime_client_set_character_width(s.session, s.fullwidth));
        s.session_fullwidth = s.fullwidth;
        render(engine, s.view);
      }
      publish_mode(engine);
      return;
    }
    if (std::string(name) == "TraditionalOutput") {
      const int scheme_number = character_set_scheme(s);
      const bool cantonese = msime::linux_host::character_set::follows_cantonese(scheme_number);
      if (!msime::linux_host::scheme::ScriptConversionApplies(scheme_number) && !cantonese)
        return;
      const bool enabled = value == PROP_STATE_CHECKED;
      if (menu_save_pending || character_set_checked(s) == enabled) return;
      const auto directory = configured.value("preferences_directory", std::string{});
      if (!directory.empty() && directory.front() == '/') {
        save_menu_preference(engine,
                             cantonese ? MenuPreference::CantoneseSimplifiedOutput
                                       : MenuPreference::TraditionalOutput,
                             enabled);
        return;
      }
      if (cantonese)
        s.cantonese_simplified_output = enabled;
      else {
        s.traditional_output = enabled;
        s.traditional_output_override = s.traditional_output;
      }
      render(engine, s.view);
      publish_mode(engine);
      return;
    }
    if (std::string(name).rfind("CandidateTheme/", 0) == 0) {
      const auto selected = std::string(name).substr(std::string("CandidateTheme/").size());
      if (value != PROP_STATE_CHECKED || menu_save_pending)
        return;
      if (s.theme_override.value_or(
              configured.at("preferences").value("candidate_theme", "follow")) == selected)
        return;
      const auto directory = configured.value("preferences_directory", std::string{});
      if (!directory.empty() && directory.front() == '/') {
        save_menu_preference(engine, MenuPreference::CandidateTheme, selected);
        return;
      }
      if (s.session)
        apply(engine, msime_client_command(s.session, MSIME_FINISH_COMPOSITION));
      s.close();
      s.theme_override = selected;
      s.open();
      if (s.session)
        apply(engine, s.focus_session(true));
      publish_mode(engine);
      return;
    }
    if (std::string(name).rfind("GlobalTheme/", 0) == 0) {
      const auto selected = std::string(name).substr(std::string("GlobalTheme/").size());
      if (value != PROP_STATE_CHECKED || menu_save_pending)
        return;
      auto preferences = configured.at("preferences");
      if (s.theme_choice_override) msime::linux_host::apply_theme_choice(preferences, *s.theme_choice_override);
      // 只能选菜单列出的条目，选中已经勾着的那项什么也不改。勾选按候选窗当前的明暗判断，与 publish_mode 发布菜单时一致。
      const auto themes = theme_choices();
      auto mode_preferences = preferences;
      if (s.theme_override) mode_preferences["candidate_theme"] = *s.theme_override;
      if (msime::linux_host::current_theme_choice(
              preferences, themes, msime::linux_host::candidate_dark_theme(mode_preferences, system_dark)) == selected)
        return;
      auto change = msime::linux_host::theme_choice_change(preferences, themes, selected);
      if (!change) return;
      // 自定义 while the custom theme is drawn over a listed package changes no preference; republish so the panel checks the package entry again rather than the radio just clicked.
      auto chosen = preferences;
      msime::linux_host::apply_theme_choice(chosen, *change);
      if (chosen == preferences) {
        publish_mode(engine);
        return;
      }
      const auto directory = configured.value("preferences_directory", std::string{});
      if (!directory.empty() && directory.front() == '/') {
        save_menu_preference(engine, MenuPreference::GlobalTheme, std::move(*change));
        return;
      }
      if (s.session)
        apply(engine, msime_client_command(s.session, MSIME_FINISH_COMPOSITION));
      s.close();
      // Later choices stack on an unsaved one; a removal stays a null so it still removes the stored key.
      if (s.theme_choice_override) {
        (*s.theme_choice_override)["global_theme"] = change->at("global_theme");
        // Held in a local: items() only refers to the JSON it iterates, and the temporary value() returns would be gone before the loop body runs.
        const Json custom_theme = change->value("custom_theme", Json::object());
        for (const auto &[key, item] : custom_theme.items())
          (*s.theme_choice_override)["custom_theme"][key] = item;
      } else {
        s.theme_choice_override = std::move(*change);
      }
      s.open();
      if (s.session)
        apply(engine, s.focus_session(true));
      publish_mode(engine);
      return;
    }
    if (std::string(name).rfind("PreeditStyle/", 0) == 0) {
      const auto selected = std::string(name).substr(std::string("PreeditStyle/").size());
      if (value != PROP_STATE_CHECKED || menu_save_pending)
        return;
      if (s.preedit_override.value_or(
              configured.at("preferences").value("tsf_preedit_style", "raw")) == selected)
        return;
      const auto directory = configured.value("preferences_directory", std::string{});
      if (!directory.empty() && directory.front() == '/') {
        save_menu_preference(engine, MenuPreference::PreeditStyle, selected);
        return;
      }
      if (s.session)
        apply(engine, msime_client_command(s.session, MSIME_FINISH_COMPOSITION));
      s.close();
      s.preedit_override = selected;
      s.open();
      if (s.session)
        apply(engine, s.focus_session(true));
      publish_mode(engine);
      return;
    }
    if (std::string(name) == "CandidateLayout/Vertical" ||
        std::string(name) == "CandidateLayout/Horizontal") {
      const auto selected = std::string(name) == "CandidateLayout/Horizontal"
                                ? "horizontal" : "vertical";
      if (value != PROP_STATE_CHECKED || menu_save_pending)
        return;
      if (s.layout_override.value_or(
              configured.at("preferences").value("candidate_layout", "vertical")) == selected)
        return;
      const auto directory = configured.value("preferences_directory", std::string{});
      if (!directory.empty() && directory.front() == '/') {
        save_menu_preference(engine, MenuPreference::CandidateLayout, selected);
        return;
      }
      if (s.session)
        apply(engine, msime_client_command(s.session, MSIME_FINISH_COMPOSITION));
      s.close();
      s.layout_override = selected;
      s.open();
      if (s.session)
        apply(engine, s.focus_session(true));
      publish_mode(engine);
      return;
    }
    if (std::string(name) == "EmojiCandidates" ||
        std::string(name) == "KaomojiCandidates" ||
        std::string(name) == "SymbolCandidates") {
      const bool enabled = value == PROP_STATE_CHECKED;
      const bool emoji = std::string(name) == "EmojiCandidates";
      const bool symbols = std::string(name) == "SymbolCandidates";
      auto &setting_override = emoji ? s.emoji_override
                               : symbols ? s.symbol_override
                                         : s.kaomoji_override;
      const auto key = emoji ? "emoji" : symbols ? "symbols" : "kaomoji";
      // 符号混输默认开，缺键读作开；emoji、颜文字缺键读作关。
      if (setting_override.value_or(mixed_input_value(key, symbols)) == enabled)
        return;
      if (menu_save_pending) return;
      const auto directory = configured.value("preferences_directory", std::string{});
      if (!directory.empty() && directory.front() == '/') {
        save_menu_preference(engine, emoji ? MenuPreference::EmojiCandidates
                                     : symbols ? MenuPreference::SymbolCandidates
                                               : MenuPreference::KaomojiCandidates,
                             enabled);
        return;
      }
      if (s.session)
        apply(engine, msime_client_command(s.session, MSIME_FINISH_COMPOSITION));
      s.close();
      setting_override = enabled;
      s.open();
      if (s.session)
        apply(engine, s.focus_session(true));
      publish_mode(engine);
      return;
    }
    if (std::string(name) == "EnglishCandidates") {
      const bool enabled = value == PROP_STATE_CHECKED;
      if (s.english_override.value_or(mixed_input_value("english", true)) == enabled)
        return;
      if (menu_save_pending) return;
      const auto directory = configured.value("preferences_directory", std::string{});
      if (!directory.empty() && directory.front() == '/') {
        save_menu_preference(engine, MenuPreference::EnglishCandidates, enabled);
        return;
      }
      if (s.session)
        apply(engine, msime_client_command(s.session, MSIME_FINISH_COMPOSITION));
      s.close();
      s.english_override = enabled;
      s.open();
      if (s.session)
        apply(engine, s.focus_session(true));
      publish_mode(engine);
      return;
    }
    if (std::string(name) == "EnglishMode") {
      const bool enabled = value == PROP_STATE_CHECKED;
      if (!s.input_enabled || !s.session || s.english_mode == enabled)
        return;
      s.view = response(msime_client_set_english_mode(s.session, enabled));
      s.english_mode = enabled;
      s.dedicated_english_override = enabled;
      render(engine, s.view);
      publish_mode(engine);
      return;
    }
    if (std::string(name) == "Helpcode") {
      const bool enabled = value == PROP_STATE_CHECKED;
      const auto active_scheme = effective_scheme(s);
      if (active_scheme != "quanpin" && active_scheme != "shuangpin")
        return;
      const bool current = s.helpcode_override.value_or(
          configured.at("preferences").value(active_scheme + "_helpcode", Json::object())
              .value("enabled", true));
      if (current == enabled)
        return;
      if (menu_save_pending) return;
      const auto directory = configured.value("preferences_directory", std::string{});
      if (!directory.empty() && directory.front() == '/') {
        save_menu_preference(engine, active_scheme == "quanpin" ? MenuPreference::QuanpinHelpcode
                                                                : MenuPreference::ShuangpinHelpcode, enabled);
        return;
      }
      if (s.session)
        apply(engine, msime_client_command(s.session, MSIME_FINISH_COMPOSITION));
      s.close();
      s.helpcode_override = enabled;
      s.open();
      if (s.session)
        apply(engine, s.focus_session(true));
      publish_mode(engine);
      return;
    }
    if (std::string(name).rfind("Scheme/", 0) == 0) {
      if (value != PROP_STATE_CHECKED || menu_save_pending) return;
      auto selected = property_name == "Scheme/Japanese" ? std::string("japanese")
          : property_name == "Scheme/Korean" ? std::string("korean")
          : property_name == "Scheme/Quanpin" ? std::string("quanpin")
          : property_name == "Scheme/Shuangpin" ? std::string("shuangpin")
          : property_name == "Scheme/Wubi" ? std::string("wubi")
          : property_name == "Scheme/Cantonese" ? std::string("cantonese")
          : property_name == "Scheme/Zhuyin" ? std::string("zhuyin")
          : property_name == "Scheme/Stroke" ? std::string("stroke")
          : property_name == "Scheme/Vietnamese" ? std::string("vietnamese")
          : property_name == "Scheme/Tibetan" ? std::string("tibetan")
          : configured.at("preferences").value("last_chinese_scheme", std::string("quanpin"));
      // A scheme this host does not know, or Cantonese, Zhuyin and Stroke once their dictionary is gone, is saved as the scheme host-api would run instead.
      selected = msime::linux_host::effective_input_scheme(
          selected, configured.at("preferences").value("last_chinese_scheme", std::string("quanpin")), configured_dictionaries);
      if (s.scheme_override.value_or(
              configured.at("preferences").value("scheme", "quanpin")) == selected) return;
      const auto directory = configured.value("preferences_directory", std::string{});
      if (!directory.empty() && directory.front() == '/') {
        save_menu_preference(engine, MenuPreference::InputScheme, selected);
        return;
      }
      // Scheme-specific session overrides must not leak into the newly
      // selected scheme. Shared preferences remain intact and are reloaded
      // by the recreated Engine session.
      s.helpcode_override.reset();
      s.helpcode_schema_override.reset();
      s.autocorrect_transposition_override.reset();
      s.autocorrect_neighbor_override.reset();
      s.nine_key_override.reset();
      s.shuangpin_profile_override.reset();
      if (s.session)
        apply(engine, msime_client_command(s.session, MSIME_FINISH_COMPOSITION));
      s.close();
      s.scheme_override = selected;
      s.open();
      if (s.session)
        apply(engine, s.focus_session(true));
      publish_mode(engine);
      return;
    }
    const bool enabled = value == PROP_STATE_CHECKED;
    if (std::string(name).rfind("PunctuationLock/", 0) == 0) {
      const auto selected = std::string(name).substr(std::string("PunctuationLock/").size());
      if (value != PROP_STATE_CHECKED || menu_save_pending || selected == s.punctuation_lock)
        return;
      const auto directory = configured.value("preferences_directory", std::string{});
      if (!directory.empty() && directory.front() == '/') {
        save_menu_preference(engine, MenuPreference::PunctuationLock, selected);
        return;
      }
      if (s.session) {
        s.view = response(msime_client_set_punctuation_lock(
            s.session, selected == "chinese" ? 1 : selected == "english" ? 2 : 0));
        render(engine, s.view);
      }
      s.punctuation_lock_override = selected;
      s.punctuation_lock = selected;
      s.paired_tracker.clear();
      {
        const bool chinese = selected == "follow"
                                  ? s.punctuation_override.value_or(configured.at("preferences").value("chinese_punctuation", true))
                                  : selected == "chinese";
        if (s.session) {
          s.view = response(msime_client_set_chinese_punctuation(s.session, chinese));
          s.session_chinese_punctuation = chinese;
          render(engine, s.view);
        }
        s.chinese_punctuation = chinese;
      }
      publish_mode(engine);
      return;
    }
    if (std::string(name) == "Punctuation") {
      if (!s.input_enabled || !s.session || menu_save_pending)
        return;
      // A pinned lock holds, as Windows routes the toolbar switch through ResolvePunctuationOpen: nothing changes and nothing is saved. Republishing puts the toggle back.
      if (s.punctuation_lock != "follow") {
        publish_mode(engine);
        return;
      }
      const auto directory = configured.value("preferences_directory", std::string{});
      if (!directory.empty() && directory.front() == '/') {
        save_menu_preference(engine, MenuPreference::ChinesePunctuation, enabled);
        return;
      }
      s.view =
          response(msime_client_set_chinese_punctuation(s.session, enabled));
      s.session_chinese_punctuation = enabled;
      s.chinese_punctuation = enabled;
      s.punctuation_override = enabled;
      s.paired_tracker.clear();
      publish_mode(engine);
      return;
    }
    if (enabled != s.input_enabled) {
      // A recording survives the switch, as with the mode shortcuts in toggle_input_mode.
      s.invalidate_providers();
      if (!enabled && s.session)
        apply(engine,
              msime_client_command(s.session, MSIME_COMMIT_RAW));
      if (s.mode_scope_global)
        global_input_enabled = enabled;
      s.input_enabled = enabled;
      s.yield_app_input_mode_rule();
      s.open();
      resync_punctuation_for_mode(engine);
      if (s.session)
        apply(engine, s.focus_session(enabled));
      clear(engine);
      if (s.voice_active)
        render(engine, s.view);
    }
    publish_mode(engine);
  });
}
void reset(IBusEngine *engine) {
  guarded(engine, "reset", [&] {
    state(engine).host_shortcut_strokes.clear();
    state(engine).shift_candidate_tap.interrupt();
    state(engine).candidate_menu.release();
    // A chord release that never arrives must not swallow the next stroke of the same key.
    state(engine).mode_chord_held = false;
    state(engine).character_set_chord_held = false;
    state(engine).japanese_chord_held = false;
    state(engine).ai_context.clear();
    state(engine).forget_smart_punctuation_shadow();
    state(engine).native_compose.reset();
    state(engine).backspace_hold.reset();
    if (state(engine).voice_active)
      voice_cancel(engine);
    state(engine).voice_consumed_keys.clear();
    state(engine).voice_hold_key = 0;
    state(engine).voice_hold_generation = 0;
    state(engine).voice_space_consumed = false;
    state(engine).last_smart_punctuation = 0;
    state(engine).last_smart_punctuation_time = 0;
    state(engine).smart_punctuation_rejected = 0;
    state(engine).paired_tracker.clear();
    // 自己上屏之后客户端回头送来的 reset 是上屏的回声，不是光标移动，联想留着（NextWordPrediction.h）。
    if (state(engine).prediction_echo.keeps(msime::linux_host::view_is_prediction(state(engine).view),
                                            g_get_monotonic_time() / 1000))
      return;
    state(engine).prediction_echo.forget();
    if (state(engine).session)
      apply(engine, msime_client_command(state(engine).session, MSIME_CANCEL));
    clear(engine);
  });
}
void content_type(IBusEngine *engine, guint purpose, guint hints) {
  guarded(engine, "content_type", [&] {
    auto &s = state(engine);
    s.content_hints = hints;
    bool blocked = purpose == IBUS_INPUT_PURPOSE_PASSWORD ||
                   purpose == IBUS_INPUT_PURPOSE_PIN ||
                   purpose == IBUS_INPUT_PURPOSE_NUMBER ||
                   purpose == IBUS_INPUT_PURPOSE_DIGITS ||
                   purpose == IBUS_INPUT_PURPOSE_PHONE;
    bool private_input =
        (hints & (IBUS_INPUT_HINT_PRIVATE | IBUS_INPUT_HINT_NO_SPELLCHECK)) !=
        0;
    if (blocked == s.blocked && private_input == s.private_input) {
      // 会话照旧，但隐私和不做拼写检查之间的切换也会改变字段属性；现在就报告，音乐不等下一个键。
      s.report_field_traits();
      return;
    }
    s.close();
    clear(engine);
    s.blocked = blocked;
    s.private_input = private_input;
    s.open();
    if (s.session)
      apply(engine, s.focus_session(true));
    sync_music(engine);
    publish_mode(engine);
  });
}
bool modifier(guint key) {
  return (key >= IBUS_Shift_L && key <= IBUS_Hyper_R) || key == IBUS_Num_Lock ||
         key == IBUS_Scroll_Lock || key == IBUS_Mode_switch ||
         key == IBUS_ISO_Level3_Shift || key == IBUS_ISO_Level5_Shift;
}
std::optional<size_t> candidate_digit_slot(guint key, guint keycode,
                                           guint flags, const Json &view) {
  if (!view.is_object() ||
      view.value("local_mode", std::string("none")) == "unknown")
    return std::nullopt;
  const auto modifiers = flags &
      (IBUS_CONTROL_MASK | IBUS_SHIFT_MASK | IBUS_MOD1_MASK | IBUS_MOD4_MASK |
       IBUS_SUPER_MASK | IBUS_META_MASK | IBUS_HYPER_MASK | IBUS_MOD5_MASK);
  // Digits are input in the modes that spell with them (unicode, expression): the Engine lists them in spelling_symbols.
  const bool spelling_digits = msime::linux_host::spelling_digits(view);
  const bool shifted = (modifiers & IBUS_SHIFT_MASK) != 0;
  // Windows uses Shift+the physical number row for Unicode candidates, while
  // ordinary modes use the unmodified row. IBus exposes the shifted symbols
  // as key values, so map those symbols back to their physical slots.
  if (modifiers != (spelling_digits ? IBUS_SHIFT_MASK : 0))
    return std::nullopt;
  if (!spelling_digits) {
    // IBus clients send evdev codes (GTK subtracts 8 from XKB hardware
    // codes). The number row is 2..11 (1..9,0); this preserves physical-key
    // selection when the active layout produces symbols such as '&' or 'é'.
    if (keycode >= 2 && keycode <= 11)
      return keycode == 11 ? 9 : static_cast<size_t>(keycode - 2);
    if (key >= IBUS_1 && key <= IBUS_9)
      return static_cast<size_t>(key - IBUS_1);
    if (key == IBUS_0)
      return 9;
    if (key >= IBUS_KP_1 && key <= IBUS_KP_9)
      return static_cast<size_t>(key - IBUS_KP_1);
    if (key == IBUS_KP_0)
      return 9;
    return std::nullopt;
  }
  if (!shifted)
    return std::nullopt;
  // A shifted number-row symbol the mode spells with (the expression mode's % ^ * ( )) is input, not the slot under it. A digit still picks: that is what Shift gives on AZERTY, and on the keypad of some X11 layouts.
  const gunichar shifted_character = ibus_keyval_to_unicode(key);
  if ((shifted_character < '0' || shifted_character > '9') &&
      msime::linux_host::spelling_symbol(view, shifted_character))
    return std::nullopt;
  if (keycode >= 2 && keycode <= 11)
    return keycode == 11 ? 9 : static_cast<size_t>(keycode - 2);
  switch (key) {
  case '!': return 0;
  case '@': return 1;
  case '#': return 2;
  case '$': return 3;
  case '%': return 4;
  case '^': return 5;
  case '&': return 6;
  case '*': return 7;
  case '(': return 8;
  case ')': return 9;
  // Some X11 layouts keep keypad keysyms unchanged with Shift.
  case IBUS_KP_1: return 0;
  case IBUS_KP_2: return 1;
  case IBUS_KP_3: return 2;
  case IBUS_KP_4: return 3;
  case IBUS_KP_5: return 4;
  case IBUS_KP_6: return 5;
  case IBUS_KP_7: return 6;
  case IBUS_KP_8: return 7;
  case IBUS_KP_9: return 8;
  case IBUS_KP_0: return 9;
  default: return std::nullopt;
  }
}
std::optional<char> keypad_punctuation(guint key) {
  switch (key) {
  case IBUS_KP_Decimal:
    return '.';
  case IBUS_KP_Separator:
    return ',';
  case IBUS_KP_Subtract:
    return '-';
  case IBUS_KP_Add:
    return '+';
  case IBUS_KP_Divide:
    return '/';
  case IBUS_KP_Multiply:
    return '*';
#ifdef IBUS_KP_Equal
  case IBUS_KP_Equal:
    return '=';
#endif
  default:
    return std::nullopt;
  }
}
bool microsoft_shuangpin_ing_key(const Json &view, guint key, guint modifiers) {
  if (key != IBUS_semicolon || modifiers != 0 ||
      !view.value("microsoft_shuangpin", false))
    return false;
  const auto editing_text = view.value("editing_text", std::string{});
  const auto caret = std::min<std::size_t>(
      view.value("caret_position", editing_text.size()), editing_text.size());
  const auto separator = caret == 0
                             ? std::string::npos
                             : editing_text.rfind('\'', caret - 1);
  const auto chunk_start = separator == std::string::npos ? 0 : separator + 1;
  return (caret - chunk_start) % 2 == 1;
}
bool unicode_plus_key(const Json &view, guint key, guint modifiers) {
  return key == '+' && modifiers == IBUS_SHIFT_MASK &&
         view.value("local_mode", std::string("none")) == "unicode" &&
         view.value("editing_text", std::string{}) == "U";
}
struct ModeHintNotice {
  IBusEngine *engine;
  std::shared_ptr<std::atomic_bool> alive;
  uint64_t id;
};
#ifdef MSIME_IBUS_MODE_BADGE
// IBus 引擎拿不到每个客户端的显示类型；只有纯 X11 会话（没有 WAYLAND_DISPLAY）里，客户端经 set_cursor_location 报的光标位置才一定是根窗口坐标。Wayland 会话里 Xwayland 客户端也是根坐标，但同一个引擎还服务 Wayland 原生客户端，分不出来就不冒险。
bool mode_badge_x11_session() {
  const char *wayland = std::getenv("WAYLAND_DISPLAY");
  const char *x11 = std::getenv("DISPLAY");
  return (!wayland || !*wayland) && x11 && *x11;
}
// 整个引擎进程只有一块切换徽章，与 macOS 只有一个提示面板相同。IBus 为每个输入上下文建一个引擎对象，徽章若跟着引擎走，每个获得过焦点的输入框都会各占一条 X 或 Wayland 连接直到它销毁，快速切换输入框时还会在几个光标下同时留着几块徽章；共用一块时新的提示替换屏幕上那块。第一次真要画时才建（见 mode_badge_surface_wanted），拿不到后端时记下来不再重试。代次丢弃过期的淡出回调。
struct ProcessModeBadge {
  std::unique_ptr<msime::linux_host::ModeBadgeSurface> surface;
  bool unavailable = false;
  uint64_t id = 0;
  int fade_step = 0;
  // 屏幕上那块是为哪个引擎显示的，只拿来比较、从不解引用，见 dismiss_mode_badge。
  const IBusEngine *owner = nullptr;
};
ProcessModeBadge &process_mode_badge() {
  static ProcessModeBadge badge;
  return badge;
}
msime::linux_host::ModeBadgeSurface *mode_badge_surface() {
  auto &badge = process_mode_badge();
  if (!badge.surface && !badge.unavailable) {
    badge.surface = msime::linux_host::ModeBadgeSurface::create();
    badge.unavailable = !badge.surface;
  }
  return badge.surface.get();
}
// 徽章显示 0.6 秒，再分几帧在 0.18 秒里淡出（ModeBadgeTiming），与 macOS 相同；后端做不到半透明时直接隐藏。徽章不属于哪个引擎，回调只认代次。
void schedule_mode_badge_fade(guint interval) {
  g_timeout_add_full(
      G_PRIORITY_DEFAULT, interval,
      +[](gpointer data) -> gboolean {
        auto &badge = process_mode_badge();
        if (badge.id != *static_cast<uint64_t *>(data) || !badge.surface)
          return G_SOURCE_REMOVE;
        using Timing = msime::linux_host::ModeBadgeTiming;
        ++badge.fade_step;
        const double alpha = msime::linux_host::mode_badge_fade_alpha(badge.fade_step);
        if (alpha > 0.0 && badge.surface->set_opacity(alpha))
          schedule_mode_badge_fade(Timing::fade_ms / Timing::fade_steps);
        else
          badge.surface->hide();
        return G_SOURCE_REMOVE;
      },
      new uint64_t(process_mode_badge().id), +[](gpointer data) { delete static_cast<uint64_t *>(data); });
}
// 离开输入框时立刻收起徽章并作废它的淡出回调，与 macOS 在 deactivateServer: 里 orderOut 提示面板相同。只收这个引擎自己的那条提示：新输入框先获得焦点、旧的后失焦时，屏幕上那块已经属于新输入框。
void dismiss_mode_badge(const IBusEngine *engine) {
  auto &badge = process_mode_badge();
  if (!badge.surface || badge.owner != engine)
    return;
  badge.owner = nullptr;
  ++badge.id;
  badge.surface->hide();
}
// 获得焦点后等到了光标位置，或等满 ModeBadgeTiming::focus_caret_wait_ms：放那条一直在等的提示，只放一次。
void settle_focus_mode_hint(IBusEngine *engine) {
  auto &s = state(engine);
  if (!s.mode_hint_after_focus)
    return;
  s.mode_hint_after_focus = false;
  show_input_mode_hint(engine, ModeHintTrigger::FocusSettled);
}
#endif
#ifdef MSIME_LINUX_FLOATING_PANELS
// 悬浮工具栏的状态，取自这个上下文：中英文、英文候选模式、大写锁定、方案、标点、全半角、简繁，以及方案菜单（只列本版本提供、这台机器上也能运行的方案，与菜单相同）。
msime::linux_host::FloatingToolbarState floating_toolbar_state(const State &s) {
  msime::linux_host::FloatingToolbarState toolbar;
  toolbar.input_enabled = s.input_enabled;
  toolbar.english_candidates = s.english_mode;
  toolbar.caps_lock = s.caps_lock;
  toolbar.scheme = effective_scheme(s);
  toolbar.scheme_title = scheme_title(s, toolbar.scheme);
  toolbar.chinese_punctuation = s.chinese_punctuation;
  toolbar.fullwidth = s.fullwidth;
  toolbar.traditional = s.traditional_output;
  for (const char *scheme : msime::linux_host::kSchemeMenuOrder)
    if (scheme_offered(scheme)) toolbar.schemes.push_back({scheme, scheme_title(s, scheme)});
  return toolbar;
}
msime::linux_host::FloatingToolbarConfig floating_toolbar_config(const State &s) {
  return msime::linux_host::floating_toolbar_config(configured.at("preferences"), MSIME_EDITION_HANDWRITING != 0,
                                                    s.voice_enabled && !s.voice_provider_socket.empty());
}
// GLib 主循环上的 OverlayLoop（见 OverlayLoop.h）。令牌析构时撤掉源；定时器触发前先清掉源的编号，回调里换掉自己的令牌也不会重复撤销。
struct GlibOverlaySource {
  guint id = 0;
  std::function<void()> callback;
  ~GlibOverlaySource() {
    if (id) g_source_remove(id);
  }
};
using GlibOverlayWeak = std::weak_ptr<GlibOverlaySource>;
void delete_glib_overlay_weak(gpointer data) { delete static_cast<GlibOverlayWeak *>(data); }
msime::linux_host::OverlayLoop glib_overlay_loop() {
  msime::linux_host::OverlayLoop loop;
  loop.watch = [](int fd, std::function<void()> ready) -> msime::linux_host::OverlayLoop::Token {
    auto source = std::make_shared<GlibOverlaySource>();
    source->callback = std::move(ready);
    source->id = g_unix_fd_add_full(
        G_PRIORITY_DEFAULT, fd, G_IO_IN,
        +[](gint, GIOCondition, gpointer data) -> gboolean {
          auto source = static_cast<GlibOverlayWeak *>(data)->lock();
          if (!source) return G_SOURCE_REMOVE;
          auto callback = source->callback;
          source.reset();
          callback();
          return G_SOURCE_CONTINUE;
        },
        new GlibOverlayWeak(source), delete_glib_overlay_weak);
    return source;
  };
  loop.timer = [](int milliseconds, std::function<void()> fire) -> msime::linux_host::OverlayLoop::Token {
    auto source = std::make_shared<GlibOverlaySource>();
    source->callback = std::move(fire);
    source->id = g_timeout_add_full(
        G_PRIORITY_DEFAULT, static_cast<guint>(std::max(0, milliseconds)),
        +[](gpointer data) -> gboolean {
          auto source = static_cast<GlibOverlayWeak *>(data)->lock();
          if (!source) return G_SOURCE_REMOVE;
          source->id = 0;
          auto callback = std::move(source->callback);
          source.reset();
          callback();
          return G_SOURCE_REMOVE;
        },
        new GlibOverlayWeak(source), delete_glib_overlay_weak);
    return source;
  };
  return loop;
}
// 工具栏上的按钮和菜单项，照「工具栏」子菜单里同一项的路径去做（property_activate 的 Toolbar/ 分支）。切换类的动作和宣传语要往有焦点的输入框里写，属主失焦时那条路径自己会拒绝，工具栏这时把它们画成不能用（Options::actions_need_focus）；打开面板、官网和隐藏工具栏不需要输入框，直接做。
void floating_toolbar_action(IBusEngine *engine, msime::linux_host::FloatingToolbarAction action,
                             const std::string &argument) {
  using Action = msime::linux_host::FloatingToolbarAction;
  guarded(engine, "floating_toolbar", [&] {
    auto &s = state(engine);
    const auto toggle = [&](const char *property, bool current) {
      property_activate(engine, property, current ? PROP_STATE_UNCHECKED : PROP_STATE_CHECKED);
    };
    const auto launch = [](const char *panel) {
      if (!launch_desktop_panel(panel)) g_warning("Cannot start MSIME desktop panel launcher");
    };
    switch (action) {
    case Action::ToggleInputMode:
      // 「En」时回到中文：退出英文候选模式，而不是关掉中文输入，与 macOS 相同。
      if (msime::linux_host::floating_toolbar_input_mode_leaves_english_candidates(floating_toolbar_state(s)))
        property_activate(engine, "EnglishMode", PROP_STATE_UNCHECKED);
      else
        toggle("InputMode", s.input_enabled);
      break;
    case Action::SelectScheme:
      if (scheme_offered(argument)) property_activate(engine, scheme_property_key(argument), PROP_STATE_CHECKED);
      break;
    case Action::TogglePunctuation: toggle("Punctuation", s.chinese_punctuation); break;
    case Action::ToggleFullwidth: toggle("CharacterMode", s.fullwidth); break;
    case Action::ToggleCharacterSet: toggle("TraditionalOutput", character_set_checked(s)); break;
    case Action::ToggleVoice: toggle("VoiceInput", s.voice_active); break;
    case Action::Promotion: property_activate(engine, "Toolbar/Promotion", PROP_STATE_UNCHECKED); break;
    case Action::OpenEmoji: launch("emoji"); break;
    case Action::OpenHandwriting:
      if (MSIME_EDITION_HANDWRITING != 0) launch("handwriting");
      break;
    case Action::OpenScreenKeyboard: launch("keyboard"); break;
    case Action::OpenSettings: launch("settings"); break;
    case Action::Help: launch("help"); break;
    case Action::About: launch("about"); break;
    case Action::Feedback: launch("feedback"); break;
    case Action::Website: {
      GError *error = nullptr;
      if (!g_app_info_launch_default_for_uri(msime::linux_host::kWebsiteUrl, nullptr, &error))
        g_warning("Cannot open %s", msime::linux_host::kWebsiteUrl);
      if (error) g_error_free(error);
      break;
    }
    // 「隐藏悬浮状态栏」写共享偏好 floating_toolbar.enabled，与菜单里取消「显示工具栏」同一条保存路径；保存完成后的 publish_mode 收起工具栏。
    case Action::Hide: save_menu_preference(engine, MenuPreference::Toolbar, false); break;
    }
  });
}
// 整个引擎进程只有一条悬浮工具栏，与 macOS 的 sharedPanel 相同：IBus 为每个输入上下文建一个引擎对象，工具栏跟着当前属主（获得焦点的那个引擎）走。只在开关开着时才建，建不出来（没有 X 服务器）时记下来不再重试，之后只有菜单里的「工具栏」子菜单。
struct ProcessFloatingToolbar {
  std::unique_ptr<msime::linux_host::FloatingToolbar> toolbar;
  bool unavailable = false;
};
ProcessFloatingToolbar &process_floating_toolbar() {
  static ProcessFloatingToolbar toolbar;
  return toolbar;
}
msime::linux_host::FloatingToolbar *floating_toolbar(bool create) {
  auto &shared = process_floating_toolbar();
  if (!shared.toolbar && create && !shared.unavailable) {
    msime::linux_host::FloatingToolbar::Options options;
    options.icon_path = MSIME_MODE_BADGE_ICON;
    options.display_name = MSIME_EDITION_DISPLAY_NAME;
    const char *wayland = std::getenv("WAYLAND_DISPLAY");
    if (auto file = msime::linux_host::floating_toolbar_position_path(
            std::getenv("XDG_STATE_HOME"), std::getenv("HOME"), MSIME_EDITION_CLIENT_DIRECTORY, wayland && *wayland))
      options.position_file = *file;
    options.hide_on_focus_out = wayland && *wayland;
    options.actions_need_focus = true;
    auto loop = glib_overlay_loop();
    shared.toolbar = msime::linux_host::FloatingToolbar::create(
        loop,
        [](msime::linux_host::FloatingToolbar::Owner owner, msime::linux_host::FloatingToolbarAction action,
           const std::string &argument) {
          floating_toolbar_action(IBUS_ENGINE(const_cast<void *>(owner)), action, argument);
        },
        std::move(options), msime::linux_host::FloatingToolbar::default_surfaces(loop));
    shared.unavailable = !shared.toolbar;
  }
  return shared.toolbar.get();
}
// 整个进程只有一块双拼键位图，与切换徽章一样，新的一帧替换屏幕上那块。
std::unique_ptr<msime::linux_host::ShuangpinKeymapX11Surface> &process_shuangpin_keymap() {
  static std::unique_ptr<msime::linux_host::ShuangpinKeymapX11Surface> keymap;
  return keymap;
}
#endif
// 偏好、主题或模式变了：把开关、外观和这个上下文的状态交给工具栏，只有属主的状态会画出来。获得焦点的上下文在工具栏还没有属主时接手（例如刚在设置里打开工具栏），IBus 自己的 "fake" 上下文（没有输入框获得焦点）不接手。
void sync_floating_toolbar([[maybe_unused]] IBusEngine *engine, [[maybe_unused]] bool focus_entered) {
#ifdef MSIME_LINUX_FLOATING_PANELS
  auto &s = state(engine);
  if (!configured.contains("preferences")) return;
  const bool can_own = s.focused && s.focused_client != "fake";
  const auto config = floating_toolbar_config(s);
  // 只在开关开着、有上下文能接手时才建：失焦的上下文刷新菜单时不为它连 X 服务器。
  auto *toolbar = floating_toolbar(config.enabled && can_own);
  if (!toolbar) return;
  toolbar->configure(config, s.floating_toolbar_colors);
  if (can_own && (focus_entered || !toolbar->owner()))
    toolbar->activate(engine, floating_toolbar_state(s));
  else
    toolbar->update(engine, floating_toolbar_state(s));
#endif
}
// 获得焦点：工具栏的属主交给这个上下文，与 macOS 的 activateServer: 相同。
void floating_toolbar_focus_in(IBusEngine *engine) { sync_floating_toolbar(engine, true); }
void floating_toolbar_focus_out([[maybe_unused]] IBusEngine *engine) {
#ifdef MSIME_LINUX_FLOATING_PANELS
  if (auto *toolbar = floating_toolbar(false)) toolbar->focus_out(engine);
#endif
}
// 换到别的输入法或引擎销毁：工具栏收起并放开属主，与 macOS 的 deactivateForInputSourceSwitch 相同。
void floating_toolbar_release([[maybe_unused]] IBusEngine *engine) {
#ifdef MSIME_LINUX_FLOATING_PANELS
  if (auto *toolbar = floating_toolbar(false)) toolbar->deactivate(engine);
#endif
}
void floating_toolbar_note_input([[maybe_unused]] IBusEngine *engine) {
#ifdef MSIME_LINUX_FLOATING_PANELS
  if (auto *toolbar = floating_toolbar(false)) toolbar->note_input(engine);
#endif
}
// 双拼键位图，条件与 macOS 的 updateKeymapPanel 相同：中文输入开着、偏好打开、双拼组字中（shuangpin_keymap_hint）。只在纯 X11 会话里画：IBus 引擎分不出客户端的显示类型，只有那里 set_cursor_location 报的一定是根窗口坐标（见 mode_badge_x11_session）。光标矩形不可用时不画。
void sync_shuangpin_keymap([[maybe_unused]] IBusEngine *engine, [[maybe_unused]] const Json &view) {
#ifdef MSIME_LINUX_FLOATING_PANELS
  auto &s = state(engine);
  auto &keymap = process_shuangpin_keymap();
  std::optional<msime::linux_host::ShuangpinKeymapHint> hint;
  if (configured.contains("preferences") && s.focused && !s.blocked && s.input_enabled && !s.voice_active &&
      mode_badge_x11_session() && msime::linux_host::shuangpin_keymap_preference(configured.at("preferences")))
    hint = msime::linux_host::shuangpin_keymap_hint(view);
  if (!hint) {
    if (keymap) keymap->hide();
    return;
  }
  if (!keymap) keymap = std::make_unique<msime::linux_host::ShuangpinKeymapX11Surface>();
  const auto &preferences = configured.at("preferences");
  const auto candidates = view.value("candidates", Json::array());
  const bool preedit_row = s.candidate_preedit_style == "pinyin" && !view.value("preedit", std::string{}).empty();
  msime::linux_host::ShuangpinKeymapAnchor anchor{
      engine->cursor_area.x, engine->cursor_area.y, engine->cursor_area.width, engine->cursor_area.height,
      msime::linux_host::shuangpin_keymap_candidate_clearance(
          msime::linux_host::scaled_candidate_font_size(msime::linux_host::read_candidate_font(preferences)), 1.0,
          s.candidate_orientation == IBUS_ORIENTATION_HORIZONTAL, candidates.is_array() ? msime::linux_host::visible_page_size(candidates) : 0,
          preedit_row),
      // IBus 的候选窗由桌面面板画，宿主拿不到它的矩形，只能按字号估计。
      std::nullopt};
  keymap->show("", *hint, s.keymap_colors, anchor);
#endif
}
void hide_shuangpin_keymap() {
#ifdef MSIME_LINUX_FLOATING_PANELS
  if (auto &keymap = process_shuangpin_keymap()) keymap->hide();
#endif
}
// 短暂显示「中」或「英」；切换由 input_mode_hud 控制，聚焦及其延迟回调由 input_mode_focus_hud 控制。
//
// macOS 只在光标旁显示一块徽章。这里能做到时也一样：X11 会话里自绘徽章按 macOS 的规则放到光标下方，不再发辅助文本。做不到时（Wayland 会话、没有可用的后端）用辅助文本：它由 panel 按当前输入上下文摆放，因此也跟着输入点走；用户打开「显示水杉图标」时另在屏幕角上显示带标志的徽章，因为辅助文本带不了图。规则与 Fcitx5 宿主相同，见 ModeBadgePlacement.h 的 mode_badge_hint。
//
// 隐藏辅助文本时先确认辅助区域还属于这条提示：用户可能在这 0.6 秒内已经开始打字，那时辅助文本是候选页码，收掉它等于替用户关掉正在看的东西。代次和组合状态两道都查。
//
// 这 0.6 秒里会话可能已经被关掉（换到密码框、用途不同的输入框，偏好保存触发重建，或 `guarded()` 兜底），`s.view` 于是回到 null。回调外面没有 `guarded()`，这里抛出的异常会直接让宿主 abort（#6675），所以组合状态只能经 `view_is_composing()` 读，它对 null 视图回答「没有组字」。
void show_input_mode_hint(IBusEngine *engine, [[maybe_unused]] ModeHintTrigger trigger) {
  auto &s = state(engine);
#ifdef MSIME_IBUS_MODE_BADGE
  // 新的提示取代还在等光标的那条获得焦点提示。
  if (trigger != ModeHintTrigger::FocusSettled)
    s.mode_hint_after_focus = false;
#endif
  if (!configured.contains("preferences"))
    return;
  const auto &preferences = configured.at("preferences");
  if (!(trigger == ModeHintTrigger::Switch ? preferences.value("input_mode_hud", true)
                                          : preferences.value("input_mode_focus_hud", false)))
    return;
  // IBus 自己的 "fake" 上下文也不显示：全局引擎下没有输入框获得焦点时，守护进程让它获得焦点，这时没有可以显示模式的输入框。面板把这样的提示画进 X11 候选窗，Hyprland 会把它映射成一个抢焦点的独立窗口。
  if (!s.focused || s.blocked || s.focused_client == "fake")
    return;
  const char *label = s.input_enabled ? "中" : "英";
  auto hint = msime::linux_host::ModeBadgeHint::PanelText;
#ifdef MSIME_IBUS_MODE_BADGE
  // 标志跟随「显示水杉图标」（show_app_logo，默认关），与 macOS 一致。
  const bool show_logo = configured.at("preferences").value("show_app_logo", false);
  const bool allow_corner = preferences.value("input_mode_corner_hud", true);
  const bool x11_session = mode_badge_x11_session();
  auto *badge =
      msime::linux_host::mode_badge_surface_wanted(x11_session, show_logo, allow_corner) ? mode_badge_surface() : nullptr;
  hint = msime::linux_host::mode_badge_hint(badge != nullptr, badge && badge->follows_caret(), x11_session,
                                          show_logo, allow_corner);
  // 获得焦点时客户端还没报光标：GTK、Qt 的输入法模块在 FocusIn 之后才在空闲回调里补报 set_cursor_location，这时的 cursor_area 还是上一个位置或全 0。先等它报来（set_cursor_location 里放），最多等 focus_caret_wait_ms。
  if (hint == msime::linux_host::ModeBadgeHint::CaretBadge && trigger == ModeHintTrigger::FocusEntered) {
    s.mode_hint_after_focus = true;
    ++s.mode_hint_focus_id;
    g_timeout_add_full(
        G_PRIORITY_DEFAULT, msime::linux_host::ModeBadgeTiming::focus_caret_wait_ms,
        +[](gpointer data) -> gboolean {
          std::unique_ptr<ModeHintNotice> notice(static_cast<ModeHintNotice *>(data));
          if (!notice->alive->load() || state(notice->engine).mode_hint_focus_id != notice->id)
            return G_SOURCE_REMOVE;
          guarded(notice->engine, "mode_hint_focus_wait", [&] { settle_focus_mode_hint(notice->engine); });
          return G_SOURCE_REMOVE;
        },
        new ModeHintNotice{engine, s.alive, s.mode_hint_focus_id}, nullptr);
    return;
  }
  const msime::linux_host::ModeBadgeCaret caret_area{engine->cursor_area.x, engine->cursor_area.y,
                                                     engine->cursor_area.width, engine->cursor_area.height};
  if (trigger == ModeHintTrigger::FocusSettled)
    hint = msime::linux_host::mode_badge_focus_hint(hint, caret_area);
  if (hint != msime::linux_host::ModeBadgeHint::PanelText) {
    std::optional<msime::linux_host::ModeBadgeCaret> caret;
    if (hint == msime::linux_host::ModeBadgeHint::CaretBadge)
      caret = caret_area;
    const msime::linux_host::ModeBadgeStyle style{msime::linux_host::ModeBadgeMetrics{}, s.mode_badge_colors};
    if (badge->show(label, show_logo ? MSIME_MODE_BADGE_ICON : "", style, caret)) {
      auto &shared = process_mode_badge();
      ++shared.id;
      shared.fade_step = 0;
      shared.owner = engine;
      schedule_mode_badge_fade(msime::linux_host::ModeBadgeTiming::visible_ms);
    } else {
      hint = msime::linux_host::ModeBadgeHint::PanelText;
    }
  }
#endif
  if (hint == msime::linux_host::ModeBadgeHint::CaretBadge)
    return;
  ++s.mode_hint_id;
  if (s.mode_hint_id == 0)
    ++s.mode_hint_id;
  ibus_engine_update_auxiliary_text(engine, ibus_text_new_from_string(label), TRUE);
  auto *notice = new ModeHintNotice{engine, s.alive, s.mode_hint_id};
  g_timeout_add_full(
      G_PRIORITY_DEFAULT, msime::linux_host::ModeBadgeTiming::visible_ms,
      +[](gpointer data) -> gboolean {
        std::unique_ptr<ModeHintNotice> notice(static_cast<ModeHintNotice *>(data));
        if (!notice->alive->load())
          return G_SOURCE_REMOVE;
        auto &s = state(notice->engine);
        const bool composing = msime::linux_host::view_is_composing(s.view);
        if (s.mode_hint_id == notice->id && !composing)
          ibus_engine_hide_auxiliary_text(notice->engine);
        return G_SOURCE_REMOVE;
      },
      notice, nullptr);
}
void toggle_input_mode(IBusEngine *engine) {
  auto &s = state(engine);
  s.native_compose.reset();
  s.paired_tracker.clear();
  // A recording survives the switch, as on Windows: voice input does not depend on the input mode.
  s.invalidate_providers();
  // Windows mode switching commits the reading string, not the candidate.
  if (s.input_enabled && s.session)
    apply(engine, msime_client_command(s.session, MSIME_COMMIT_RAW));
  s.input_enabled = !s.input_enabled;
  s.yield_app_input_mode_rule();
  s.remember_app_input_mode();
  if (s.mode_scope_global)
    global_input_enabled = s.input_enabled;
  s.open();
  resync_punctuation_for_mode(engine);
  if (s.session)
    apply(engine, s.focus_session(s.input_enabled));
  clear(engine);
  if (s.voice_active)
    render(engine, s.view);
  publish_mode(engine);
  show_input_mode_hint(engine);
}
// Ctrl+Shift+J：当前跑的是中文方案就切到日语，是日语等外语就回到 last_chinese_scheme（InputSchemes.h 的 japanese_toggle_target）。和属性菜单的「输入方案」一样经 save_menu_preference 写进存储，由 host-api 在组字结束、运行时空闲后应用；菜单只在目标是中文方案时记 last_chinese_scheme，所以离开中文时这里把当时跑的中文方案一起写进去。没有偏好存储的预览实例不处理，组合键交给应用。上一次保存还没落盘时紧接着再按（快速按两下想切回去），这一下吃掉但不切换，和 Windows 工作线程忙时一样，不让浏览器拿去开开发者工具；返回值表示按键归不归输入法。
bool toggle_japanese_scheme(IBusEngine *engine) {
  auto &s = state(engine);
  const auto directory = configured.value("preferences_directory", std::string{});
  if (directory.empty() || directory.front() != '/')
    return false;
  const auto running = effective_scheme(s);
  const auto next = msime::linux_host::japanese_toggle_target(
      running, configured.at("preferences").value("last_chinese_scheme", std::string("quanpin")),
      configured_dictionaries);
  if (next.empty())
    return false;
  if (menu_save_pending)
    return true;
  const bool leaving_chinese =
      msime::linux_host::scheme::IsChinese(msime::linux_host::scheme_number(running));
  save_menu_preference(engine, MenuPreference::JapaneseToggle,
                       Json{{"scheme", next}, {"last_chinese_scheme", leaving_chinese ? running : next}});
  return true;
}
void select_shift_candidate(IBusEngine *engine, size_t slot) {
  auto &s = state(engine);
  if ((s.content_hints & IBUS_INPUT_HINT_PRIVATE) || !s.session ||
      s.rendered_session != s.session || slot >= s.rendered_candidates.size() || !s.rendered_view.is_object() ||
      !s.view.is_object() ||
      s.rendered_view.value("generation", uint64_t{0}) != s.view.value("generation", uint64_t{0}))
    return;
  const auto &id = s.rendered_candidates.at(slot).at("id");
  const auto generation = id.at("generation").get<uint64_t>();
  if (id.at("session").get<uint64_t>() != s.session ||
      generation != s.rendered_view.value("generation", uint64_t{0}))
    return;
  const auto index = id.at("index").get<size_t>();
  if (s.translation_candidates_active) {
    if (s.rendered_view.value("translation_page", SIZE_MAX) == s.translation_page &&
        index < s.translation_options.size())
      commit_translation_candidate(engine, index);
    return;
  }
  apply(engine, msime_client_select(s.session, generation, index));
}

gboolean process_key(IBusEngine *engine, guint key, guint keycode, guint flags) {
  auto &s = state(engine);
  // A router lease cannot be issued before engine construction completes.
  if (s.client_token == 0)
    return FALSE;
  const msime_client_key_event routed_event = {
      {s.client_token, s.focus_epoch,
       msime::linux_host::KeyRouterAdapter::lease_token(s.client_token,
                                                         s.session)},
      msime::linux_host::KeyRouterAdapter::virtual_key(key), keycode,
      msime::linux_host::KeyRouterAdapter::modifiers(
          (flags & IBUS_SHIFT_MASK) != 0, (flags & IBUS_CONTROL_MASK) != 0,
          (flags & IBUS_MOD1_MASK) != 0,
          (flags & (IBUS_MOD4_MASK | IBUS_SUPER_MASK)) != 0),
      key <= 0xffffu ? key : 0u, false};
  const auto dispatch_result = s.key_router.check(routed_event);
  if (dispatch_result != MSIME_CLIENT_KEY_SENT)
    return FALSE;
  const bool shift_key = key == IBUS_Shift_L || key == IBUS_Shift_R;
  const bool ctrl_key = key == IBUS_Control_L || key == IBUS_Control_R;
  const bool release = (flags & IBUS_RELEASE_MASK) != 0;
  using msime::linux_host::ShiftSide;
  const auto shift_slot = s.shift_candidate_tap.observe(
      shift_key ? std::optional{key == IBUS_Shift_L ? ShiftSide::Left : ShiftSide::Right} : std::nullopt,
      release);
  // Wayland 下排队的方向键在 Shift 松开时补发，避免被应用当成选中文字；放在所有提前返回之前，免得 Shift 松开被别的分支吞掉后队列残留。
  if (shift_key && release) flush_paired_caret(engine);
  // Esc 收起语音失败提示，与 macOS 一样，这个键照常交给编辑器或当前组字。
  if (!release && key == IBUS_Escape && !s.voice_active && s.wave_overlay.failure &&
      s.wave_overlay_visible) {
    hide_wave_overlay(engine);
    s.wave_overlay.reset();
  }
  if (!release &&
      (key == IBUS_BackSpace || key == IBUS_Delete || key == IBUS_KP_Delete ||
       key == IBUS_Left || key == IBUS_KP_Left || key == IBUS_Right ||
       key == IBUS_KP_Right || key == IBUS_Up || key == IBUS_KP_Up ||
       key == IBUS_Down || key == IBUS_KP_Down || key == IBUS_Home ||
       key == IBUS_KP_Home || key == IBUS_End || key == IBUS_KP_End ||
       key == IBUS_Page_Up || key == IBUS_KP_Page_Up || key == IBUS_Page_Down ||
       key == IBUS_KP_Page_Down))
    s.forget_smart_punctuation_shadow();
  // Pressing CapsLock reports the old lock state and releasing it the new one, so every event is checked.
  if (const bool caps_lock = (flags & IBUS_LOCK_MASK) != 0; caps_lock != s.caps_lock) {
    s.caps_lock = caps_lock;
    publish_mode(engine);
  }
  guarded(engine, "process_key", [&] { s.sync_caps_lock(); });
  // 单按 Caps Lock 切换中英文。认的是 Caps_Lock 这个符号：被 xkb 选项改成 Control 或 Escape 的 Caps Lock 键不算，被改成 Caps_Lock 的 Shift 键（evdev 键码 42、54）也不算。按下时布防（按下事件带的是按下前的锁定状态），别的键按下取消，松开时认定为轻点就先撤回大写锁定、成功后切换；松开本身照常交给应用，和裸 Shift 一样。
  const bool caps_lock_key = key == IBUS_Caps_Lock && keycode != 42 && keycode != 54;
  if (!caps_lock_key) {
    if (!release) s.caps_lock_tap.interrupt();
  } else if (!release) {
    if (!s.caps_lock_down) {
      s.caps_lock_down = true;
      const bool enabled = s.mode_caps_lock_enabled && s.focused && !s.blocked &&
                           msime::linux_host::caps_lock_release_available();
      const bool others = (flags & (IBUS_SHIFT_MASK | IBUS_CONTROL_MASK | IBUS_MOD1_MASK | IBUS_MOD4_MASK |
                                    IBUS_SUPER_MASK | IBUS_META_MASK | IBUS_HYPER_MASK)) != 0;
      s.caps_lock_tap.press(g_get_monotonic_time() / 1000, enabled, (flags & IBUS_LOCK_MASK) != 0, others);
    }
  } else {
    s.caps_lock_down = false;
    // 撤不回大写锁定就不切换：切到英文却留着大写锁定，比什么都不做更糟。
    if (s.caps_lock_tap.release(g_get_monotonic_time() / 1000) && s.focused && !s.blocked &&
        msime::linux_host::release_caps_lock()) {
      s.caps_lock = false;
      publish_mode(engine);
      guarded(engine, "process_key", [&] { toggle_input_mode(engine); });
      return FALSE;
    }
  }
  if (key == IBUS_BackSpace && release) {
    const bool owned = s.backspace_hold.armed();
    s.backspace_hold.release();
    if (owned) return TRUE;
  } else if (!release && key != IBUS_BackSpace) {
    s.backspace_hold.reset();
  }
  // Physical key identity survives releasing Shift before the letter. Use a
  // normalized keysym only for synthetic events without a hardware keycode.
  const guint host_stroke = keycode != 0 ? keycode
      : (msime::linux_host::toggle_key_symbol(key) | 0x80000000u);
  if (s.host_shortcut_strokes.count(host_stroke) != 0) {
    if (release) s.host_shortcut_strokes.erase(host_stroke);
    return TRUE;
  }
  // A held key can repeat after stop, cancellation or a fast final result.
  // Keep consuming its stroke even if modifiers or voice settings changed.
  if (!release &&
      (s.voice_consumed_keys.count(key) != 0 ||
       (key == IBUS_space && s.voice_space_consumed)))
    return TRUE;
  const bool repeated_modifier = !release &&
      ((shift_key && s.shift_down) || (ctrl_key && s.ctrl_down));
  if (shift_key) s.shift_down = !release;
  if (key == IBUS_Control_R) s.right_ctrl_down = !release;
  if (key == IBUS_Control_L) s.left_ctrl_down = !release;
  if (ctrl_key) s.ctrl_down = s.right_ctrl_down || s.left_ctrl_down;
  const guint chord_modifiers = flags &
      (IBUS_CONTROL_MASK | IBUS_MOD1_MASK | IBUS_MOD4_MASK | IBUS_SUPER_MASK |
       IBUS_META_MASK | IBUS_HYPER_MASK | IBUS_MOD5_MASK);
  if (shift_key && (flags & IBUS_RELEASE_MASK)) {
    if (!s.pure_shift_candidate || chord_modifiers ||
        g_get_monotonic_time() >= s.modifier_toggle_deadline) {
      s.pure_shift_candidate = false;
      return FALSE;
    }
    s.pure_shift_candidate = false;
    if (!s.focused || s.blocked || (s.shift_tap_select_candidates && !shift_slot))
      return FALSE;
    guarded(engine, "process_key", [&] {
      if (s.shift_tap_select_candidates && s.input_enabled && !s.rendered_candidates.empty()) {
        select_shift_candidate(engine, *shift_slot);
      } else if (s.mode_shift_enabled) {
        toggle_input_mode(engine);
      }
    });
    // Windows toggles on the bare modifier release but still lets the application see it, so a program tracking Shift state does not keep it latched.
    return FALSE;
  }
  if (shift_key && !(flags & IBUS_RELEASE_MASK)) {
    if (repeated_modifier) return FALSE;
    s.modifier_toggle_deadline = g_get_monotonic_time() + 500000;
    s.pure_ctrl_candidate = false;
    // A modifier already held when Shift arrives makes this a chord.
    // Ignore Caps/Num Lock; IBus includes Shift in the modifier mask for
    // the Shift key event itself.
    s.pure_shift_candidate =
        (s.mode_shift_enabled || s.shift_tap_select_candidates) &&
        s.focused && !s.blocked && chord_modifiers == 0;
    return FALSE;
  }
  if (ctrl_key && (flags & IBUS_RELEASE_MASK)) {
    if (s.voice_requires_control && s.voice_hold_key &&
        (s.voice_hold_key == IBUS_Alt_R ? !s.right_ctrl_down : !s.ctrl_down)) {
      s.voice_hold_key = 0;
      s.voice_requires_control = false;
      s.pure_ctrl_candidate = false;
      if (s.voice_active && !s.voice_space_locked)
        guarded(engine, "voice_control_release", [&] { voice_stop(engine); });
      return FALSE;
    }
    if (!s.mode_ctrl_enabled || !s.pure_ctrl_candidate ||
        (chord_modifiers & ~IBUS_CONTROL_MASK) ||
        (flags & IBUS_SHIFT_MASK) ||
        g_get_monotonic_time() >= s.modifier_toggle_deadline) {
      s.pure_ctrl_candidate = false;
      return FALSE;
    }
    s.pure_ctrl_candidate = false;
    if (!s.focused || s.blocked)
      return FALSE;
    guarded(engine, "process_key", [&] { toggle_input_mode(engine); });
    // As with Shift: toggle, then let the application see the release.
    return FALSE;
  }
  if (ctrl_key && !(flags & IBUS_RELEASE_MASK)) {
    if (repeated_modifier) return FALSE;
    s.modifier_toggle_deadline = g_get_monotonic_time() + 500000;
    s.pure_shift_candidate = false;
    s.pure_ctrl_candidate =
        s.mode_ctrl_enabled && s.focused && !s.blocked &&
        (chord_modifiers & ~IBUS_CONTROL_MASK) == 0 &&
        (flags & IBUS_SHIFT_MASK) == 0;
    return FALSE;
  }
  // Own the complete consumed Space stroke. Modifier release order and
  // preference changes must not reinterpret repeats as another shortcut.
  if (key == IBUS_space && s.mode_chord_held) {
    if (release) s.mode_chord_held = false;
    return TRUE;
  }
  if ((key == IBUS_f || key == IBUS_F) && s.character_set_chord_held) {
    if (release) s.character_set_chord_held = false;
    return TRUE;
  }
  if ((key == IBUS_j || key == IBUS_J) && s.japanese_chord_held) {
    if (release) s.japanese_chord_held = false;
    return TRUE;
  }
  if (flags & IBUS_RELEASE_MASK) {
    if (key == IBUS_space && s.voice_space_consumed) {
      s.voice_space_consumed = false;
      return TRUE;
    }
    if (s.voice_consumed_keys.erase(key) != 0) {
      if (s.voice_hold_key == key) {
        s.voice_hold_key = 0;
        s.voice_requires_control = false;
        if (s.voice_active && !s.voice_space_locked)
          guarded(engine, "voice_hotkey_release", [&] { voice_stop(engine); });
      }
      return TRUE;
    }
    return FALSE;
  }
  s.pure_shift_candidate = false;
  s.pure_ctrl_candidate = false;
  // 按住右 Alt（或右 Ctrl+右 Alt）时又按下一个非修饰键，用户按的是组合键而不是要说话（#10580，对齐 Windows #10581）：按住就此结束，这次按住自己开始、还没锁定的录音取消、不上屏。
  // 按键本身照常往下走，它的修饰状态里本来就带着 Alt，应用收到的是组合键，不必像 Windows 那样补发修饰键。Alt_R 留在 voice_consumed_keys 里，它的自动重复和松开仍被吞掉；voice_hold_key 已清零，松开时不再结束录音。
  // 哪些键算组合键见 voice_hold_becomes_chord：修饰键还在拼组合，Esc 保持取消，空格锁定开着时空格保持锁定，已锁定的按住是用户要留下的听写。Ctrl+Win 吞的是 Win，不在此列。
  if (s.voice_hold_key == IBUS_Alt_R &&
      msime::linux_host::voice_hold_becomes_chord(key, s.voice_hotkey_hold_space_lock, s.voice_space_locked)) {
    const bool drop = s.voice_hold_generation != 0 && s.voice_hold_generation == s.voice_generation &&
                      s.voice_active && !s.voice_stopping;
    s.voice_hold_key = 0;
    s.voice_requires_control = false;
    s.voice_hold_generation = 0;
    if (drop)
      guarded(engine, "voice_hold_chord", [&] { voice_cancel(engine); });
  }
  const guint modifiers = canonical_modifiers(flags);
  if (s.voice_enabled && !s.voice_provider_socket.empty() && s.focused && !s.blocked &&
      voice_toggle_hotkey(s, key, modifiers, keycode)) {
    s.host_shortcut_strokes.insert(host_stroke);
    guarded(engine, "voice_toggle_hotkey", [&] {
      if (s.voice_active) voice_stop(engine);
      else voice_start(engine);
    });
    return TRUE;
  }
  if (s.focused && !s.blocked && !s.private_input && add_word_hotkey(s, key, modifiers, keycode) &&
      !add_word_blocked_by_composition(s)) {
    if (!launch_add_selected_word(s)) return FALSE;
    s.host_shortcut_strokes.insert(host_stroke);
    return TRUE;
  }
  const bool screen_keyboard_key =
      (key == IBUS_k || key == IBUS_K) &&
      modifiers == (IBUS_CONTROL_MASK | IBUS_SHIFT_MASK | IBUS_MOD4_MASK);
  if (!release && screen_keyboard_key && s.focused && !s.blocked) {
    if (!launch_desktop_panel("keyboard")) return FALSE;
    s.host_shortcut_strokes.insert(host_stroke);
    return TRUE;
  }
  // #11677：打开云剪贴板，和菜单里的「云剪贴板…」是同一个面板。只在水杉是当前输入法、按键经 IBus 送到这里时生效；密码框里交给应用。正在输入的内容先上屏。整次按键（含自动重复和松开）记在 host_shortcut_strokes 里，面板只开一次。
  if (!release && s.focused && !s.blocked && cloud_clipboard_hotkey(s, key, modifiers, keycode)) {
    // 和 macOS 一样，先把正在输入的内容上屏，面板里选的条目再插到光标处。
    if (s.session && (!s.view.value("editing_text", std::string{}).empty() ||
                      !s.view.value("phrase_prefix", std::string{}).empty()))
      apply(engine, msime_client_command(s.session, MSIME_FINISH_COMPOSITION));
    if (!launch_desktop_panel("cloud-clipboard")) return FALSE;
    s.host_shortcut_strokes.insert(host_stroke);
    return TRUE;
  }
  const bool maintenance_restart_key =
      (key == IBUS_r || key == IBUS_R) &&
      modifiers == (IBUS_CONTROL_MASK | IBUS_SHIFT_MASK | IBUS_MOD1_MASK);
  if (!release && maintenance_restart_key && s.focused && !s.blocked) {
    if (!restart_ibus_service()) return FALSE;
    s.host_shortcut_strokes.insert(host_stroke);
    return TRUE;
  }
  const bool maintenance_clear_cache_key =
      (key == IBUS_c || key == IBUS_C) &&
      modifiers == (IBUS_CONTROL_MASK | IBUS_SHIFT_MASK | IBUS_MOD1_MASK);
  if (!release && maintenance_clear_cache_key && s.focused && !s.blocked) {
    s.host_shortcut_strokes.insert(host_stroke);
    guarded(engine, "reset_engine_cache", [&] {
      s.open();
      if (s.session)
        apply(engine, msime_client_reset_cache(s.session));
    });
    return TRUE;
  }
  const bool maintenance_exit_key =
      (key == IBUS_t || key == IBUS_T) &&
      modifiers == (IBUS_CONTROL_MASK | IBUS_SHIFT_MASK | IBUS_MOD1_MASK);
  if (!release && maintenance_exit_key && s.focused && !s.blocked) {
    s.host_shortcut_strokes.insert(host_stroke);
    // Match the Windows maintenance shortcut: stop this user-owned IBus preview process without touching another IBus daemon or input source. main() turns the flag into msime_ibus_maintenance_stop_exit so the launcher's crash supervisor lets it stay stopped.
    maintenance_stop_requested = true;
    ibus_quit();
    return TRUE;
  }
  const bool dedicated_english_toggle =
      (key == IBUS_e || key == IBUS_E) &&
      modifiers == (IBUS_CONTROL_MASK | IBUS_SHIFT_MASK);
  const bool ctrl_alt_space =
      key == IBUS_space &&
      modifiers == (IBUS_CONTROL_MASK | IBUS_MOD1_MASK);
  const bool ctrl_space = key == IBUS_space && modifiers == IBUS_CONTROL_MASK;
  if ((ctrl_space && !s.mode_ctrl_space_enabled) ||
      (ctrl_alt_space && !s.mode_ctrl_alt_space_enabled))
    return FALSE;
  const bool mode_toggle = ctrl_space || ctrl_alt_space;
  const bool fullwidth_toggle = key == IBUS_space &&
                                modifiers == (IBUS_CONTROL_MASK | IBUS_SHIFT_MASK);
  const bool punctuation_toggle = modifiers == IBUS_CONTROL_MASK && key == IBUS_period;
  const bool character_set_chord =
      (key == IBUS_f || key == IBUS_F) &&
      modifiers == (IBUS_CONTROL_MASK | IBUS_SHIFT_MASK);
  if (character_set_chord && !s.character_set_shortcut_enabled)
    return FALSE;
  const bool character_set_toggle = character_set_chord;
  // Disabling IME spelling must not disable the system layout's Compose table.
  // GTK's asynchronous IBus passthrough does not perform dead-key composition.
  // A voice hold key must reach the voice path even with a dead key pending: X11/GDK/mutter send Alt_R with no modifier bits, and xkb_compose ignores modifier keysyms, so feeding it would swallow the press. Windows starts voice regardless of dead-key state.
  const bool voice_hotkey_match =
      s.voice_enabled && !s.voice_provider_socket.empty() && voice_hotkey(s, key, modifiers);
  if (s.focused && !s.blocked && !s.input_enabled && !release) {
    if (!voice_hotkey_match && (modifiers & ~(IBUS_SHIFT_MASK | IBUS_MOD5_MASK)) == 0) {
      if (const auto text = s.native_compose.feed(key)) {
        if (!text->empty())
          commit_text(engine, *text, msime::linux_host::TypingSource::English);
        return TRUE;
      }
    } else {
      s.native_compose.reset();
    }
  }
  // English mode still honours fullwidth output, the "always Chinese punctuation" lock and a Ctrl+. choice made in English mode, as Windows does with the IME closed; everything else passes through.
  if (s.focused && !s.blocked && !s.input_enabled && !release &&
      (modifiers & ~(IBUS_SHIFT_MASK | IBUS_MOD5_MASK)) == 0) {
    const bool keypad = key >= IBUS_KP_Space && key <= IBUS_KP_9;
    const auto text = msime::linux_host::english_mode_output(
        ibus_keyval_to_unicode(key), keypad,
        s.punctuation_lock == "chinese" ||
            (s.punctuation_lock == "follow" && s.english_chinese_punctuation),
        s.fullwidth, s.english_punctuation, view_punctuation_marks(s.view));
    if (!text.empty()) {
      commit_text(engine, text, msime::linux_host::TypingSource::English);
      return TRUE;
    }
  }
  // Voice shortcuts, Esc during a recording and the hold-to-record Space lock stay live in English mode, as on Windows.
  const bool voice_key =
      (s.voice_enabled && !s.voice_provider_socket.empty() && voice_hotkey(s, key, modifiers)) ||
      (s.voice_active && (key == IBUS_Escape || (key == IBUS_space && s.voice_hold_key != 0)));
  if (!s.focused || s.blocked ||
      (!s.input_enabled && !mode_toggle && !fullwidth_toggle && !punctuation_toggle && !voice_key) ||
      (flags & IBUS_RELEASE_MASK))
    return FALSE;
  // Windows locks an active hold-to-record shortcut when Space is pressed.
  // IBus exposes the same interaction as key events; consume both halves of
  // the Space stroke so it cannot leak into the focused editor while voice
  // recognition is active. With the option disabled, Space follows the
  // regular editor/Engine path. Menu and Ctrl+F9 recordings have no held
  // shortcut, and recognition/polishing can no longer be locked. Use the
  // active hold captured on key-down: extra modifiers pressed afterwards
  // must not invalidate it. Releasing a required key clears voice_hold_key.
  if (s.voice_active && !s.voice_stopping && s.voice_hotkey_hold_space_lock &&
      key == IBUS_space && s.voice_hold_key != 0) {
    s.voice_space_consumed = true;
    if (!s.voice_space_locked) {
      guarded(engine, "voice_space_lock", [&] {
        s.voice_space_locked = true;
        render(engine, s.view);
        publish_mode(engine);
      });
    }
    return TRUE;
  }
  if (character_set_toggle) {
    if (!msime::linux_host::scheme::ScriptConversionApplies(
            msime::linux_host::scheme_number(effective_scheme(s))))
      return FALSE;
    if (menu_save_pending)
      return FALSE;
    s.character_set_chord_held = true;
    const bool next = !s.traditional_output;
    const auto directory = configured.value("preferences_directory", std::string{});
    if (!directory.empty() && directory.front() == '/') {
      save_menu_preference(engine, MenuPreference::TraditionalOutput, next);
      return TRUE;
    }
    guarded(engine, "toggle_character_set", [&] {
      s.open();
      if (!s.session)
        return;
      s.traditional_output = next;
      s.traditional_output_override = s.traditional_output;
      render(engine, s.view);
      publish_mode(engine);
    });
    return TRUE;
  }
  // 英文模式在上面已经交给应用；Engine 自己的英文模式（Ctrl+Shift+E）里同样交给应用，和 Windows 一致。
  if (s.japanese_toggle_enabled && (key == IBUS_j || key == IBUS_J) &&
      modifiers == (IBUS_CONTROL_MASK | IBUS_SHIFT_MASK) &&
      s.view.is_object() && !s.view.value("dedicated_english", false)) {
    if (!toggle_japanese_scheme(engine))
      return FALSE;
    s.japanese_chord_held = true;
    return TRUE;
  }
  if (fullwidth_toggle) {
    s.mode_chord_held = true;
    s.fullwidth = !s.fullwidth;
    s.paired_tracker.clear();
    guarded(engine, "toggle_character_width", [&] {
      s.open();
      if (s.session) {
        s.view = response(msime_client_set_character_width(s.session, s.fullwidth));
        s.session_fullwidth = s.fullwidth;
        render(engine, s.view);
      }
      publish_mode(engine);
    });
    return TRUE;
  }
  const auto maintenance_candidate_slot =
      msime::linux_host::candidate_removal_slot(key, keycode);
  const bool maintenance_candidate_key =
      modifiers == (IBUS_CONTROL_MASK | IBUS_SHIFT_MASK | IBUS_MOD1_MASK) &&
      maintenance_candidate_slot.has_value();
  if (maintenance_candidate_key) {
    const auto &candidates = s.rendered_candidates;
    const auto index = maintenance_candidate_slot;
    if (!index || s.rendered_session != s.session || !candidates.is_array() ||
        *index >= candidates.size() || !s.rendered_view.is_object() ||
        !s.view.is_object() ||
        s.rendered_view.value("generation", uint64_t{0}) !=
            s.view.value("generation", uint64_t{0}))
      return FALSE;
    const auto &candidate = candidates.at(*index);
    if (!candidate.is_object() || !candidate.contains("id"))
      return FALSE;
    const auto &id = candidate.at("id");
    if (!id.is_object() || id.value("session", uint64_t{0}) != s.session)
      return FALSE;
    const auto source = candidate.value("source", 0);
    if (!msime::linux_host::candidate_dictionary_removal_available(
        s.rendered_scheme, source,
        candidate.value("text", std::string{})))
      return FALSE;
    guarded(engine, "remove_candidate_shortcut", [&] {
      apply(engine, msime_client_remove_candidate(
          s.session, id.at("generation").get<uint64_t>(),
          id.at("index").get<size_t>()));
    });
    return TRUE;
  }
  // 候选维护快捷键（Ctrl+Delete 删除高亮、Ctrl+↑ 置顶、Ctrl+Shift+1..5 固定排位、Ctrl+0 取消固定）落在本页高亮的那一行，围栏与分派和「候选操作」属性菜单是同一条路（CandidateShortcutAction.h、property_activate）。围栏不通过时按键照常往下走、交给后面的组字路径（带 Ctrl 的键先取消或结束组字），不能 `return FALSE` 把这些键在组字还开着时原样交给应用。
  if (!release && s.focused && !s.blocked) {
    if (const auto action = msime::linux_host::candidate_shortcut_action(
            s.rendered_view, s.view, s.rendered_candidates, s.session, s.rendered_session,
            s.rendered_scheme, msime::linux_host::candidate_maintenance_shortcut(key, modifiers, keycode))) {
      s.host_shortcut_strokes.insert(host_stroke);
      property_activate(engine, action->c_str(), PROP_STATE_UNCHECKED);
      return TRUE;
    }
  }
  if (modifier(key) &&
      !(s.voice_enabled && !s.voice_provider_socket.empty() && voice_hotkey(s, key, modifiers)))
    return FALSE;
  if (key == IBUS_BackSpace) {
    if (s.last_smart_punctuation != 0) {
      s.smart_punctuation_rejected = s.last_smart_punctuation;
      s.last_smart_punctuation = 0;
      s.last_smart_punctuation_time = 0;
    }
  } else if (s.smart_punctuation_rejected != 0 &&
             s.smart_punctuation_rejected != static_cast<char>(key)) {
    s.smart_punctuation_rejected = 0;
  }
  // Only a Space arriving immediately after the mark, with nothing in between,
  // can take it back; anything else means the user moved on.
  if (!s.space_convert_mark.empty() && !(key == IBUS_space && modifiers == 0)) {
    s.space_convert_mark.clear();
    s.space_convert_key = 0;
    s.space_convert_preceding.clear();
  }
  bool handled = false;
  // 韩文输入半角 ASCII 标点，中文标点的各项辅助都不适用；它的字母是谚文字母，大小写只由 Shift 决定（见 msime_client.h 的 MsimeCommand 说明）。越南文和藏文在拉丁字母或藏文旁边输入同样的半角标点，注音则从 Engine 取中文标点，不用宿主的智能标点和成对标点辅助（`host_smart_punctuation`）。这四个方案在按键离开组字时都把组字写出去而不是丢弃（`commits_on_blur`），并让光标停在末尾（`locks_caret`）。专用英文模式在每个方案里都保持自己的规则。
  const auto active_input_scheme = effective_scheme(s);
  const int key_scheme = s.english_mode ? -1 : msime::linux_host::scheme_number(active_input_scheme);
  const bool korean_scheme = key_scheme == msime::linux_host::scheme::Korean;
  const bool zhuyin_scheme = key_scheme == msime::linux_host::scheme::Zhuyin;
  const bool vietnamese_scheme = key_scheme == msime::linux_host::scheme::Vietnamese;
  const bool tibetan_scheme = key_scheme == msime::linux_host::scheme::Tibetan;
  const bool commits_on_blur = korean_scheme || zhuyin_scheme || vietnamese_scheme || tibetan_scheme;
  const bool locks_caret = commits_on_blur;
  const bool narrow_scheme = korean_scheme || vietnamese_scheme || tibetan_scheme;
  const bool without_host_punctuation = korean_scheme || zhuyin_scheme || vietnamese_scheme || tibetan_scheme;
  if (!release &&
      !((modifiers & ~IBUS_SHIFT_MASK) == 0 && is_smart_punctuation_key(key))) {
    s.forget_smart_punctuation_passthrough();
    s.forget_smart_punctuation_commit();
  }
  const auto fullwidth_idle_commit = [&](guint value) {
    if (!s.fullwidth || narrow_scheme || value < 0x21 || value > 0x7e)
      return false;
    const auto editing_text = s.view.value("editing_text", std::string{});
    const auto candidates = s.view.value("candidates", Json::array());
    if (!editing_text.empty() || (candidates.is_array() && !candidates.empty()))
      return false;
    auto text = fullwidth_text(std::string(1, static_cast<char>(value)));
    commit_text(engine, text);
    return true;
  };
  guarded(engine, "process_key", [&] {
    s.open();
    // 上屏后联想（NextWordPrediction.h）：空格和选词数字照常走下面按渲染行 id 选词的路径（select_rendered_highlight 与数字选词），点选走 candidate_clicked；别的键先收起建议，再按没有候选的状态走，逗号句号这些翻页键因此照常出中文标点，回车照常换行。Esc 收起后不再交给应用。
    s.prediction_echo.forget();
    const bool prediction = msime::linux_host::view_is_prediction(s.view);
    bool picks = false;
    if (prediction && modifiers == 0) {
      if (key == IBUS_space) {
        picks = true;
      } else if (s.number_row_selection && s.rendered_session == s.session &&
                 s.rendered_candidates.is_array()) {
        const auto slot = candidate_digit_slot(key, keycode, flags, s.rendered_view);
        picks = slot && *slot < s.rendered_candidates.size();
      }
    }
    switch (msime::linux_host::prediction_key(prediction, key == IBUS_Escape && modifiers == 0, picks)) {
    case msime::linux_host::PredictionKey::Route:
    case msime::linux_host::PredictionKey::Pick:
      break;
    case msime::linux_host::PredictionKey::DismissThenRoute:
      apply(engine, msime_client_command(s.session, MSIME_CANCEL));
      break;
    case msime::linux_host::PredictionKey::Close:
      apply(engine, msime_client_command(s.session, MSIME_CANCEL));
      handled = true;
      return;
    }
    const bool bare_backspace = key == IBUS_BackSpace && modifiers == 0;
    if (!bare_backspace) {
      s.backspace_hold.reset();
    } else {
      const bool composing =
          !s.view.value("editing_text", std::string{}).empty() ||
          !s.view.value("candidates", Json::array()).empty();
      if (s.backspace_hold.press(composing)) {
        handled = true;
        return;
      }
    }
    if (s.translation_candidates_active) {
      const auto page_size = std::clamp(
          s.translation_saved_view.value("page_size", size_t{9}), size_t{1},
          size_t{9});
      const auto page_count = (s.translation_options.size() + page_size - 1) /
                              page_size;
      const auto no_modifiers = modifiers == 0;
      if (modifiers == IBUS_CONTROL_MASK &&
          (key == IBUS_Return || key == IBUS_KP_Enter)) {
        handled = true;
        return;
      }
      if (no_modifiers && (key == IBUS_space ||
                          (key >= '1' && key <= '9') ||
                          (key >= IBUS_KP_1 && key <= IBUS_KP_9))) {
        const auto slot = key == IBUS_space
                              ? s.translation_cursor
                              : static_cast<size_t>(
                                    key >= IBUS_KP_1
                                        ? key - IBUS_KP_1
                                        : key - '1');
        const auto index = s.translation_page * page_size + slot;
        if (index < s.translation_options.size())
          handled = commit_translation_candidate(engine, index);
        else
          handled = true;
        return;
      }
      if (no_modifiers && (key == IBUS_Up || key == IBUS_KP_Up ||
                           key == IBUS_Down || key == IBUS_KP_Down)) {
        const auto page_start = s.translation_page * page_size;
        const auto page_end = std::min(page_start + page_size,
                                       s.translation_options.size());
        if (key == IBUS_Up || key == IBUS_KP_Up)
          s.translation_cursor = s.translation_cursor == 0
                                    ? s.translation_cursor
                                    : s.translation_cursor - 1;
        else if (s.translation_cursor + 1 < page_end - page_start)
          ++s.translation_cursor;
        render_translation_candidates(engine);
        handled = true;
        return;
      }
      // With the shared navigation.tab binding enabled, Tab and Shift+Tab page the senses exactly as they page an ordinary candidate list. With it disabled Tab keeps leaving the temporary page below.
      const bool tab_page =
          s.navigation.tab && (modifiers & ~IBUS_SHIFT_MASK) == 0 &&
          (key == IBUS_Tab || key == IBUS_KP_Tab || key == IBUS_ISO_Left_Tab);
      if (tab_page ||
          (no_modifiers && (key == IBUS_Page_Up || key == IBUS_KP_Page_Up ||
                            key == IBUS_Page_Down || key == IBUS_KP_Page_Down))) {
        const bool previous =
            tab_page ? (modifiers & IBUS_SHIFT_MASK) != 0 ||
                           key == IBUS_ISO_Left_Tab
                     : key == IBUS_Page_Up || key == IBUS_KP_Page_Up;
        if (previous)
          s.translation_page = s.translation_page == 0
                                   ? 0
                                   : s.translation_page - 1;
        else if (s.translation_page + 1 < page_count)
          ++s.translation_page;
        s.translation_cursor = 0;
        render_translation_candidates(engine);
        handled = true;
        return;
      }
      // Escape and every other key leave the temporary page first, then use
      // the normal Engine path so composition cancellation/editing semantics
      // stay identical to an ordinary candidate page.
      exit_translation_candidates(engine);
    }
    const auto &active_scheme = active_input_scheme;
    // Match the configured Windows Japanese mode, not temporary R mode: the physical minus key extends romaji and stops acting as a page key. '=' still pages there when minus/equal paging is on (#12004).
    const bool japanese_scheme = active_scheme == "japanese";
    const bool japanese_long_vowel =
        japanese_scheme && key == IBUS_minus && modifiers == 0;
    if (dedicated_english_toggle) {
      if (!s.session)
        return;
      const bool enabled = !s.english_mode;
      s.view = response(msime_client_set_english_mode(s.session, enabled));
      s.english_mode = enabled;
      s.dedicated_english_override = enabled;
      render(engine, s.view);
      publish_mode(engine);
      handled = true;
      return;
    }
    if (mode_toggle) {
      // Plain Ctrl+Space owns its stroke too: its auto-repeat used to flip the input mode on every repeat.
      s.mode_chord_held = true;
      toggle_input_mode(engine);
      handled = true;
      return;
    }
    if (!voice_hotkey_match && (modifiers & ~(IBUS_SHIFT_MASK | IBUS_MOD5_MASK)) == 0) {
      if (const auto text = s.native_compose.feed(key)) {
        if (!s.view.value("editing_text", std::string{}).empty() ||
            !s.view.value("candidates", Json::array()).empty())
          apply(engine, msime_client_command(s.session, MSIME_COMMIT_RAW));
        if (!text->empty()) commit_text(engine, *text);
        handled = true;
        return;
      }
    } else {
      s.native_compose.reset();
    }
    if (voice_hotkey(s, key, modifiers) && s.voice_enabled &&
        !s.voice_provider_socket.empty()) {
      // Windows keeps one active hold chord; another hold shortcut cannot
      // replace it. Ctrl+F9 has an independent consumed-key lifetime.
      if (key != IBUS_F9 && s.voice_hold_key != 0)
        return;
      s.voice_consumed_keys.insert(key);
      const bool was_active = s.voice_active;
      // Hold shortcuts start/continue recording; only a locked recording
      // turns their next press into Stop. Ctrl+F9 always toggles recording.
      if (s.voice_active) {
        if (key == IBUS_F9 || s.voice_space_locked)
          voice_stop(engine);
      } else {
        voice_start(engine);
      }
      // A hold chord may take over a recording started from the menu or
      // Ctrl+F9. Releasing its Ctrl must stop just like releasing Win/RAlt.
      if (key != IBUS_F9) {
        s.voice_hold_key = key;
        s.voice_requires_control = (modifiers & IBUS_CONTROL_MASK) != 0;
        // 只有这次按住开始的录音记下代次；接管或停止已有录音时记 0，组合键不动它。
        s.voice_hold_generation = !was_active && s.voice_active ? s.voice_generation : 0;
      }
      handled = true;
      return;
    }
    if (key == IBUS_Escape && s.voice_active) {
      voice_cancel(engine);
      handled = true;
      return;
    }
    // Windows eats Ctrl+. with the IME closed too and flips its punctuation compartment, which a pinned lock holds in place. The choice is session-only: it is never saved, and the next Chinese/English switch (resync_punctuation_for_mode) undoes it.
    if (punctuation_toggle && !s.input_enabled) {
      if (s.punctuation_lock == "follow") {
        s.english_chinese_punctuation = !s.english_chinese_punctuation;
        s.chinese_punctuation = s.english_chinese_punctuation;
        s.punctuation_override = s.chinese_punctuation;
        if (s.session) {
          s.view = response(msime_client_set_chinese_punctuation(
              s.session, s.chinese_punctuation));
          s.session_chinese_punctuation = s.chinese_punctuation;
        }
        publish_mode(engine);
      }
      handled = true;
      return;
    }
    if (!s.input_enabled)
      return;
    if (!s.view.at("focused").get<bool>())
      apply(engine, s.focus_session(true));
    // A key the active local mode or scheme spells with is input before any binding below can claim it: a page key, a paired bracket, smart punctuation or a candidate digit (SpellingSymbols.h). Space is one of them only while a Zhuyin syllable composes, where it is the first tone.
    if ((modifiers & ~IBUS_SHIFT_MASK) == 0) {
      const gunichar spelled = ibus_keyval_to_unicode(key);
      // IBus clients send evdev codes, where the number row is 2..11.
      const bool picks = msime::linux_host::number_row_picks(
          s.view, spelled, (flags & IBUS_SHIFT_MASK) != 0, keycode >= 2 && keycode <= 11,
          s.number_row_selection && !s.view.value("nine_key", false) &&
              s.rendered_session == s.session && s.rendered_candidates.is_array() &&
              !s.rendered_candidates.empty());
      if ((!picks && msime::linux_host::engine_spelling(s.view, spelled)) ||
          (modifiers == 0 && spelled == U' ' && msime::linux_host::spelling_space(s.view))) {
        handled = apply(engine, msime_client_character(
                                    s.session, static_cast<uint8_t>(spelled),
                                    (flags & IBUS_SHIFT_MASK) != 0));
        return;
      }
    }
    if (try_skip_paired_closing(engine, key, flags)) {
      handled = true;
      return;
    }
    // Hangul_Hanja, or a bare F9, converts the composing Korean syllable to Hanja, the keys of ibus-hangul and fcitx5-hangul; pressed again with the list open it closes it (msime_client.h, MSIME_OPEN_CANDIDATE_LIST). A composing Zhuyin conversion opens its candidate list with the same keys. Ctrl+F9 is the voice toggle above. While a composition is open the key stays the input method's whatever the Engine answers: a lone jamo has no Hanja, and the end of this function would write the composition out and hand the key to the application. With nothing composing it is the application's as before.
    if (modifiers == 0 && msime::linux_host::korean_hanja_key(key) &&
        msime::linux_host::candidate_list_composition(s.view)) {
      apply(engine, msime_client_command(s.session, MSIME_OPEN_CANDIDATE_LIST));
      handled = true;
      return;
    }
    // Down opens the list of a composing Zhuyin conversion, as in libchewing, before the navigation binding below can treat it as a key with no list to move in.
    if (modifiers == 0 && (key == IBUS_Down || key == IBUS_KP_Down) &&
        msime::linux_host::zhuyin_list_down_key(s.view)) {
      apply(engine, msime_client_command(s.session, MSIME_OPEN_CANDIDATE_LIST));
      handled = true;
      return;
    }
    // With its Hanja list open a Korean syllable has candidates, which the candidate keys below act on as for any list; so does a Zhuyin conversion with its list open.
    const bool korean_hanja_list = msime::linux_host::korean_hanja_list_open(s.view);
    const bool opened_list = msime::linux_host::opened_candidate_list(s.view);
    // 与 Windows（korean_hanja_key）和 macOS 一致：候选列表打开时组字里没有光标，四个方向键都移高亮（←↑ 上一个、→↓ 下一个），不看导航开关。
    if (opened_list && modifiers == 0 &&
        (key == IBUS_Left || key == IBUS_KP_Left || key == IBUS_Up || key == IBUS_KP_Up ||
         key == IBUS_Right || key == IBUS_KP_Right || key == IBUS_Down || key == IBUS_KP_Down)) {
      const bool backwards = key == IBUS_Left || key == IBUS_KP_Left || key == IBUS_Up || key == IBUS_KP_Up;
      s.paired_tracker.clear();
      apply(engine, msime_client_command(s.session, backwards ? MSIME_PREVIOUS_CANDIDATE : MSIME_NEXT_CANDIDATE));
      handled = true;
      return;
    }
    if (key == IBUS_BackSpace || key == IBUS_Delete || key == IBUS_KP_Delete ||
        key == IBUS_Return || key == IBUS_KP_Enter || key == IBUS_Escape ||
        key == IBUS_Left || key == IBUS_KP_Left || key == IBUS_Right ||
        key == IBUS_KP_Right || key == IBUS_Up || key == IBUS_KP_Up ||
        key == IBUS_Down || key == IBUS_KP_Down || key == IBUS_Home ||
        key == IBUS_KP_Home || key == IBUS_End || key == IBUS_KP_End ||
        key == IBUS_Page_Up || key == IBUS_KP_Page_Up ||
        key == IBUS_Page_Down || key == IBUS_KP_Page_Down || key == IBUS_Tab ||
        key == IBUS_KP_Tab || key == IBUS_ISO_Left_Tab)
      s.paired_tracker.clear();
    // 与 Windows TSF 一致：CapsLock 打开时，新组字开头的大写字母属于编辑器。IBus 在修饰键掩码里给出锁定状态并保留大写 keysym，所以这一击原样放过，不开始拼音组字。韩文按键不论 CapsLock 如何都是谚文字母，越南文单词可以以大写开头，藏文威利转写的大写字母是另一个字母，所以这三个方案仍然组字。
    if (!(key_scheme >= 0 && msime::linux_host::scheme::CapsLockBypassExempt(key_scheme)) && (flags & IBUS_LOCK_MASK) && key >= 'A' && key <= 'Z' &&
        s.view.at("editing_text").get<std::string>().empty() &&
        s.view.at("candidates").empty())
      return;
    // Apply configured candidate bindings before punctuation can consume them. The marks among them stay punctuation while a Korean Hanja list is open, as they are with no list (KoreanHanja.h): the Engine closes the list and writes the Hangul with the mark. Tab, Page Up/Down and the arrows still page and move.
    const bool korean_hanja_mark =
        korean_hanja_list && msime::linux_host::korean_hanja_punctuation_key(key);
    if ((modifiers & ~IBUS_SHIFT_MASK) == 0 &&
        !s.view.at("candidates").empty() && !korean_hanja_mark) {
      if (!japanese_long_vowel) {
        if (const auto edge =
                s.word_character.edge(key, (flags & IBUS_SHIFT_MASK) != 0)) {
          // Edge selection is an identity-bearing action. Resolve the
          // highlighted candidate from the page actually handed to IBus,
          // rather than a newer live view that may still be awaiting redraw.
          const bool rendered_current =
              s.rendered_session == s.session && s.rendered_view.is_object() &&
              s.rendered_candidates.is_array() &&
              !s.rendered_candidates.empty() &&
              s.rendered_view.value("generation", uint64_t{0}) ==
                  s.view.value("generation", uint64_t{0});
          if (rendered_current) {
            for (const auto &candidate : s.rendered_candidates) {
              if (!candidate.is_object() ||
                  !candidate.value("highlighted", false))
                continue;
              const auto &id = candidate.value("id", Json::object());
              if (!id.is_object() ||
                  id.value("session", uint64_t{0}) != s.session)
                return;
              handled = apply(engine,
                              msime_client_select_edge(
                                  s.session, id.value("generation", uint64_t{0}),
                                  id.value("index", size_t{0}), *edge));
              if (!handled)
                handled =
                    apply(engine, msime_client_punctuation(
                                      s.session, static_cast<uint8_t>(key)));
              return;
            }
          }
        }
      }
      if (!japanese_long_vowel) {
        if (const auto navigation =
                s.navigation.command(key, (flags & IBUS_SHIFT_MASK) != 0)) {
          handled = apply(engine, msime_client_command(s.session, *navigation));
          return;
        }
      }
    }
    if (!s.view.at("candidates").empty()) {
      if (const auto touch_navigation =
              msime::linux_host::touch_keyboard_command(key)) {
        // Touch-keyboard page events carry no generation. Keep them aligned
        // with the page handed to IBus, just like wheel and native page
        // callbacks, so a delayed event cannot page a newer live view.
        if (s.rendered_session != s.session || !s.rendered_view.is_object() ||
            !s.rendered_candidates.is_array() ||
            s.rendered_candidates.empty() ||
            s.rendered_view.value("generation", uint64_t{0}) !=
                s.view.value("generation", uint64_t{0}))
          return;
        handled = apply(engine, msime_client_command(
                                   s.session, *touch_navigation));
        return;
      }
    }
    // 分段编辑与 Fcitx5、Windows 组字编辑器和 macOS 保持一致：组字时 Shift+左右和 Ctrl+左右（只按这一个修饰键）在所有方案里都按音节移动拼音光标，全拼和双拼也一样；Ctrl+退格删除一段，Shift+退格不在此列。共享运行时在横排候选窗里会把字母光标命令换成移动候选，但从不换分段命令，所以高亮停在哪个候选上，这两个组合键都编辑拼音。分段边界归共享运行时（局部模式下退回一个原始字符），宿主只守住修饰键的边界并转发命令。没有组字时这些组合键仍是应用的快捷键。
    const bool ctrl_only = modifiers == IBUS_CONTROL_MASK &&
                           !(flags & IBUS_RELEASE_MASK);
    const bool shift_only = modifiers == IBUS_SHIFT_MASK &&
                            !(flags & IBUS_RELEASE_MASK);
    const bool left = key == IBUS_Left || key == IBUS_KP_Left;
    const bool right = key == IBUS_Right || key == IBUS_KP_Right;
    const bool segment_edit_key =
        (ctrl_only && (key == IBUS_BackSpace || left || right)) ||
        (shift_only && (left || right));
    const auto active_editing = s.view.value("editing_text", std::string{});
    const auto active_candidates = s.view.value("candidates", Json::array());
    // 韩文音节、注音转换、越南文单词和藏文音节串都没有分段：这些组合键在下面照旧结束它，并仍然作为应用的快捷键。
    if (!locks_caret && segment_edit_key &&
        (!active_editing.empty() ||
         (active_candidates.is_array() && !active_candidates.empty()))) {
      const uint32_t segment_command =
          key == IBUS_BackSpace
              ? MSIME_BACKSPACE_SEGMENT
              : (left ? MSIME_MOVE_LEFT_SEGMENT : MSIME_MOVE_RIGHT_SEGMENT);
      handled = apply(engine,
                      msime_client_command(s.session, segment_command));
      return;
    }
    // Windows uses Ctrl+Enter to commit the highlighted candidate's
    // translation. A single gloss commits directly; multiple senses become a
    // temporary IBus-native candidate page backed by the saved Engine view.
    // The rendered identity fence prevents a delayed translation from being
    // committed for a newer page than the user saw.
    if (ctrl_only && (key == IBUS_Return || key == IBUS_KP_Enter) &&
        s.candidate_translations && s.rendered_session == s.session &&
        s.rendered_candidates.is_array() && !s.rendered_candidates.empty() &&
        s.rendered_view.is_object() &&
        s.rendered_view.value("generation", uint64_t{0}) ==
            s.view.value("generation", uint64_t{0})) {
      for (const auto &candidate : s.rendered_candidates) {
        if (!candidate.is_object() || !candidate.value("highlighted", false))
          continue;
        const auto translation = candidate.value("translation", std::string{});
        if (translation.empty() || translation.size() > 4096)
          break;
        const auto senses = msime::linux_host::split_translation_gloss(translation);
        if (senses.empty())
          break;
        if (senses.size() == 1) {
          commit_text(engine, senses.front());
          // 同 commit_translation_candidate：宿主写入的译文，组字按 HostCommit 结束。
          (void)apply(engine, msime_client_command(s.session, MSIME_CANCEL_AFTER_HOST_COMMIT));
          handled = true;
          return;
        }
        s.translation_saved_view = s.view;
        s.translation_options = senses;
        s.translation_candidates_active = true;
        s.translation_page = 0;
        s.translation_cursor = 0;
        render_translation_candidates(engine);
        handled = true;
        return;
      }
    }
    // Disabled navigation keys belong to the application, including when a
    // composition is active. Finalize that composition first so the editor
    // never receives a navigation key while stale preedit is still owned by
    // the IBus engine.
    // Only bare or Shift-modified navigation keys take this path. A Ctrl/Alt/Super/AltGr chord (Ctrl+Tab, Ctrl+PageDown) is an application shortcut and falls through to the generic modifier branch below, which cancels the composition (or finishes a Korean syllable) before forwarding it, matching the Fcitx5 host.
    if ((modifiers & ~IBUS_SHIFT_MASK) == 0 &&
        msime::linux_host::navigation_key(key)) {
      const bool binding_enabled = s.navigation.command(
          key, (flags & IBUS_SHIFT_MASK) != 0).has_value();
      // 韩文音节除非打开了汉字列表，否则没有候选页可供绑定操作，所以这个键总是结束它并交给应用。列表打开时，已启用的绑定在上面已经处理；未启用的和任何列表一样属于应用，FINISH 写出谚文，而候选命令会写出高亮的汉字。注音转换、越南文单词和藏文音节串也这样结束：FINISH 写出组字内容，从不写候选；藏文若改发候选命令会多带一个音节点。
      if ((!binding_enabled || commits_on_blur) &&
          (!s.view.at("editing_text").get<std::string>().empty() ||
           !s.view.at("candidates").empty()))
        apply(engine, msime_client_command(s.session, korean_hanja_list || zhuyin_scheme || vietnamese_scheme || tibetan_scheme
                                                          ? MSIME_FINISH_COMPOSITION
                                                          : MSIME_COMMIT_CANDIDATE));
      return;
    }
    if (modifiers == IBUS_CONTROL_MASK && key == IBUS_period) {
      // A pinned lock holds here too, as Windows resolves Ctrl+. through ResolvePunctuationOpen: the chord is eaten and changes nothing.
      if (s.punctuation_lock != "follow") {
        handled = true;
        return;
      }
      s.chinese_punctuation = !s.chinese_punctuation;
      s.punctuation_override = s.chinese_punctuation;
      s.view = response(msime_client_set_chinese_punctuation(
          s.session, s.chinese_punctuation));
      s.session_chinese_punctuation = s.chinese_punctuation;
      render(engine, s.view);
      publish_mode(engine);
      handled = true;
      return;
    }
    // AltGr selects layout text, not an application shortcut. Finish spelling
    // before forwarding it, without applying candidate or punctuation bindings.
    if ((modifiers & ~IBUS_SHIFT_MASK) == IBUS_MOD5_MASK &&
        g_unichar_isprint(ibus_keyval_to_unicode(key))) {
      apply(engine, msime_client_command(s.session, MSIME_COMMIT_RAW));
      return;
    }
    if (flags &
        (IBUS_CONTROL_MASK | IBUS_MOD1_MASK | IBUS_MOD4_MASK | IBUS_SUPER_MASK |
         IBUS_META_MASK | IBUS_HYPER_MASK | IBUS_MOD5_MASK)) {
      // 韩文音节、注音转换、越南文单词或藏文音节串已经是文字，所以快捷键结束它而不是丢弃它。
      if (commits_on_blur && !s.view.at("editing_text").get<std::string>().empty())
        apply(engine, msime_client_command(s.session, MSIME_FINISH_COMPOSITION));
      else
        apply(engine, msime_client_command(s.session, MSIME_CANCEL));
      return;
    }
    if (s.number_row_selection && !s.view.value("nine_key", false) &&
        s.rendered_session == s.session && s.rendered_candidates.is_array() &&
        !s.rendered_candidates.empty()) {
      if (const auto index =
              candidate_digit_slot(key, keycode, flags, s.rendered_view)) {
        // A digit past the end of a Hanja or Zhuyin page picks nothing and is swallowed, as the runtime swallows it, rather than typed beside the open composition.
        if (*index >= s.rendered_candidates.size()) {
          handled = opened_list;
          return;
        }
        const auto &candidate = s.rendered_candidates.at(*index);
        const auto &id = candidate.at("id");
        if (id.at("session").get<uint64_t>() != s.session) return;
        handled = apply(engine, msime_client_select(
            s.session, id.at("generation").get<uint64_t>(),
            id.at("index").get<size_t>()));
        return;
      }
    }
    // Nothing rendered yet is not an ordinary candidate digit, and asking the
    // rendered view about it is what broke: `rendered_view` is null until the
    // first render, and reading it came before the identity fences that would
    // have stopped short of it. Every session rebuild - a Chinese/English
    // toggle, a menu override with no shared preferences directory to save
    // into, a scheme change - resets it, so the next key threw, was swallowed by
    // `guarded`, and was lost.
    const bool ordinary_candidate_digit =
        !s.english_mode && s.rendered_session == s.session &&
        s.rendered_candidates.is_array() && !s.rendered_candidates.empty() &&
        s.rendered_view.is_object() &&
        s.rendered_view.value("local_mode", "none") == "none" &&
        !s.rendered_view.value("nine_key", false) &&
        ((key >= IBUS_0 && key <= IBUS_9) ||
         (key >= IBUS_KP_0 && key <= IBUS_KP_9));
    if (ordinary_candidate_digit &&
        (!s.number_row_selection || modifiers != 0)) {
      // The shared runtime's character action has a legacy numeric fallback that selects candidates. Keep that fallback behind the Linux host toggle, and never turn shifted digits into candidate selection.
      // A digit released while a Korean Hanja list or a Zhuyin list is open ends the composition first, as a digit does with no Hanja list: the composition is written and the digit follows it, rather than the digit landing in the document before a composition and list left hanging.
      if (opened_list)
        apply(engine, msime_client_command(s.session, MSIME_FINISH_COMPOSITION));
      return;
    }
    if (const auto keypad = keypad_punctuation(key)) {
      const auto &editing_text = s.view.at("editing_text").get<std::string>();
      const auto &candidates = s.view.at("candidates");
      const bool has_composition = !editing_text.empty() ||
                                   (candidates.is_array() && !candidates.empty());
      if (*keypad == '.' || has_composition) {
        handled = apply(engine, msime_client_punctuation_ascii(
            s.session, static_cast<uint8_t>(*keypad)));
        if (!handled && *keypad == '.') {
          auto text = std::string(".");
          if (s.fullwidth && !narrow_scheme)
            text = fullwidth_text(text);
          commit_text(engine, text);
          handled = true;
        }
      } else {
        // Arithmetic keypad marks keep the normal Engine punctuation policy
        // while remaining outside the configurable minus/equal paging keys.
        handled = apply(engine, msime_client_punctuation(
            s.session, static_cast<uint8_t>(*keypad)));
      }
      if (!handled)
        handled = fullwidth_idle_commit(static_cast<guint>(*keypad));
      return;
    }
    if (microsoft_shuangpin_ing_key(s.view, key, modifiers)) {
      handled = apply(engine, msime_client_character(s.session, ';', false));
      return;
    }
    if (unicode_plus_key(s.view, key, modifiers)) {
      handled = apply(engine, msime_client_character(s.session, '+', true));
      return;
    }
    if (japanese_long_vowel) {
      handled = apply(engine, msime_client_character(s.session, '-', false));
      return;
    }
    const auto &editing_text = s.view.at("editing_text").get<std::string>();
    const bool paired_punctuation_enabled =
        s.paired_punctuation &&
        !msime::linux_host::paired_punctuation_excluded_client(
            s.focused_client) &&
        (msime::linux_host::japanese_punctuation(s.view) || !preserves_english_key(s.view, key));
    if (!without_host_punctuation && s.chinese_punctuation && paired_punctuation_enabled &&
        !(flags & (IBUS_CONTROL_MASK | IBUS_MOD1_MASK | IBUS_SUPER_MASK)) &&
        (key == IBUS_quotedbl ||
         (key == IBUS_apostrophe && editing_text.empty()))) {
      const auto pair_mode = key == IBUS_quotedbl
                                 ? PunctuationPairMode::DoubleQuote
                                 : PunctuationPairMode::SingleQuote;
      bool pair_inserted = false;
      handled = apply(engine, msime_client_punctuation(
                                   s.session, static_cast<uint8_t>(key)),
                               pair_mode, &pair_inserted);
      if (!handled)
        handled = fullwidth_idle_commit(key);
      // 只有确实补进右半边时才退光标；引擎没补成（例如全角回退只上屏一个符号）时把光标留在符号之后。
      if (handled && pair_inserted)
        forward_paired_caret(engine, IBUS_Left, s.shift_down);
      return;
    }
    if (!without_host_punctuation && s.chinese_punctuation && paired_punctuation_enabled &&
        !(flags & (IBUS_CONTROL_MASK | IBUS_MOD1_MASK | IBUS_SUPER_MASK)) &&
        (key == '(' || key == '[' || key == '<' || key == '{')) {
      const auto pair_mode = key == '{' ? PunctuationPairMode::Brace
                                        : PunctuationPairMode::Bracket;
      // `{` 和其他成对键一样交给引擎的中文标点表：中文标点下出「（契约第 5 版），由 Brace 模式补」。
      bool pair_inserted = false;
      const bool engine_handled = apply(
          engine, msime_client_punctuation(s.session, static_cast<uint8_t>(key)),
          pair_mode, &pair_inserted);
      handled = engine_handled;
      if (engine_handled && pair_inserted && key == '<')
        (void)response(msime_client_balance_paired_punctuation_after_auto_close(
            s.session, static_cast<uint8_t>(key)));
      // 引擎没有处理（专用英文空闲时写 ASCII 标点、交回宿主）时保留原来的花括号成对补全。
      if (!handled && key == '{') {
        auto text = std::string("{}");
        if (s.fullwidth)
          text = fullwidth_text(std::move(text));
        commit_text(engine, text);
        s.paired_tracker.push(s.fullwidth ? "｝" : "}");
        pair_inserted = true;
        handled = true;
      }
      if (!handled)
        handled = fullwidth_idle_commit(key);
      if (handled && pair_inserted)
        forward_paired_caret(engine, IBUS_Left, s.shift_down);
      return;
    }
    // 记下的是一个 ASCII 标点字符，键值是无符号的。char 在此平台有符号，直接比较既
    // 触发 -Werror=sign-compare（新编译器上整个 IBus 宿主因此编不出来），也会让任何
    // 高位为 1 的字节提升成一个巨大的无符号数去和键值比。按 unsigned char 取值。
    // 设成保留英文的键不会因为连按或跟在字母数字后而变成中文标点，按普通字符交给下面的标点路线（引擎交回宿主）。
    const bool preserved_english_key =
        !msime::linux_host::japanese_punctuation(s.view) && preserves_english_key(s.view, key);
    if (!without_host_punctuation && !preserved_english_key && s.chinese_punctuation && s.smart_punctuation_repeat &&
        static_cast<guint>(static_cast<unsigned char>(s.last_smart_punctuation)) == key &&
        s.last_smart_punctuation_time != 0 &&
        g_get_monotonic_time() - s.last_smart_punctuation_time <=
            kSmartPunctuationRepeatIntervalUs &&
        smart_punctuation_repeat_matches_document(s) &&
        s.view.at("editing_text").get<std::string>().empty()) {
      s.forget_smart_punctuation_passthrough();
      if (const auto *replacement = smart_punctuation_pair(static_cast<char>(key))) {
        ibus_engine_delete_surrounding_text(engine, -1, 1);
        // The preceding mark was replaced in the editor, not appended.
        if (!s.ai_context.empty()) {
          size_t last = s.ai_context.size() - 1;
          while (last > 0 &&
                 (static_cast<unsigned char>(s.ai_context[last]) & 0xc0) == 0x80)
            --last;
          s.ai_context.erase(last);
        }
        s.erase_smart_punctuation_shadow_last();
        commit_text(engine, replacement);
        s.last_smart_punctuation = 0;
        s.last_smart_punctuation_time = 0;
        handled = true;
        return;
        }
    }
    if (!without_host_punctuation && !preserved_english_key && s.chinese_punctuation && s.smart_punctuation &&
        is_smart_punctuation_key(key) &&
        s.smart_punctuation_rejected != static_cast<char>(key) &&
        smart_punctuation_preceded_by_ascii_alphanumeric(s)) {
      const auto &editing_text = s.view.at("editing_text").get<std::string>();
      const auto &candidates = s.view.at("candidates");
      const bool has_composition = !editing_text.empty() ||
                                   (candidates.is_array() && !candidates.empty());
      if (has_composition) {
        handled = apply(engine, msime_client_punctuation_ascii(
                                  s.session, static_cast<uint8_t>(key)));
      } else {
        std::string text(1, static_cast<char>(key));
        if (s.fullwidth)
          text = fullwidth_text(text);
        commit_text(engine, text);
        s.last_smart_punctuation = static_cast<char>(key);
        s.last_smart_punctuation_time = g_get_monotonic_time();
        handled = true;
      }
      s.forget_smart_punctuation_passthrough();
      return;
    }
    const bool has_composition =
        !s.view.at("editing_text").get<std::string>().empty();
    const bool candidate_active =
        s.view.at("candidates").is_array() && !s.view.at("candidates").empty();
    const auto local_mode = s.view.value("local_mode", std::string("none"));
    // Japanese decides Space and Enter differently; the reading is what a conversion belongs to,
    // and what Enter commits when no conversion was started. See core/JapaneseConversion.h.
    const bool japanese_composition = s.view.value("scheme", 0) == 3;
    const auto japanese_reading = s.view.value("editing_text", std::string{});
    const bool lowercase_letter =
        (key >= 'a' && key <= 'z');
    const bool uppercase_letter =
        (key >= 'A' && key <= 'Z');
    const bool helpcode =
        (active_scheme == "quanpin" || active_scheme == "shuangpin") &&
        s.helpcode_override.value_or(
            configured.at("preferences")
                .value(active_scheme + "_helpcode", Json::object())
                .value("enabled", true));
    const bool accepted_letter =
        local_mode == "quick_phrase"
            ? lowercase_letter
            : local_mode == "unicode"
                  ? ((key >= 'a' && key <= 'f') ||
                     (key >= 'A' && key <= 'F'))
                  : local_mode == "date_time"
                        ? lowercase_letter
                        : local_mode != "none"
                              ? lowercase_letter || uppercase_letter
                              : lowercase_letter ||
                                    (uppercase_letter &&
                                     (helpcode || s.english_mode));
    const bool spelling_digits = msime::linux_host::spelling_digits(s.view);
    const bool nine_key_digit =
        !spelling_digits && s.view.value("nine_key", false) &&
        ((key >= IBUS_KP_2 && key <= IBUS_KP_9) ||
         (key >= '2' && key <= '9'));
    const bool spelling_digit =
        spelling_digits && key >= '0' && key <= '9' &&
        (modifiers & IBUS_SHIFT_MASK) == 0;
    const bool microsoft_ing =
        microsoft_shuangpin_ing_key(s.view, key, modifiers);
    const bool unicode_plus = unicode_plus_key(s.view, key, modifiers);
    const auto caret_position = s.view.value(
        "caret_position", s.view.value("editing_text", std::string{}).size());
    const bool accepted_apostrophe =
        key == IBUS_apostrophe && has_composition && caret_position != 0 &&
        ((local_mode == "none" && active_scheme != "wubi" && active_scheme != "zhuyin" &&
          active_scheme != "vietnamese" && active_scheme != "tibetan" && active_scheme != "stroke") ||
         local_mode == "emoji" || local_mode == "kaomoji" ||
         local_mode == "temporary_japanese");
    const bool candidate_input =
        candidate_active &&
        (accepted_letter || nine_key_digit || spelling_digit || microsoft_ing ||
         unicode_plus || accepted_apostrophe);
    if (candidate_input) {
      // Candidate visibility does not end composition. Engine owns how the
      // next spelling key extends the current input or local mode.
      if (microsoft_ing) {
        handled = apply(engine, msime_client_character(
                                   s.session, ';', false));
      } else if (unicode_plus) {
        handled = apply(engine, msime_client_character(
                                   s.session, '+', true));
      } else if (key >= IBUS_KP_0 && key <= IBUS_KP_9) {
        handled = apply(engine, msime_client_character(
                                   s.session,
                                   static_cast<uint8_t>('0' + key - IBUS_KP_0),
                                   false));
      } else {
        const auto input_value =
            (flags & IBUS_SHIFT_MASK) && key >= 'a' && key <= 'z'
                ? key - 'a' + 'A'
                : key;
        handled = apply(engine, msime_client_character(
            s.session, static_cast<uint8_t>(input_value),
            (flags & IBUS_SHIFT_MASK) != 0));
      }
      return;
    }
    const char ascii = static_cast<char>(key);
    // 拼写中的撇号是 Engine 的输入字符，但韩文、注音和越南文除外：在这些方案里它和别的标点一样跟在打开的组字后面。藏文的撇号列在 spelling_symbols 里，在前面已经作为字符交给 Engine。
    if (key >= 0x21 && key <= 0x7e &&
        std::ispunct(static_cast<unsigned char>(ascii)) != 0 &&
        (ascii != '\'' || !has_composition || commits_on_blur)) {
      // Engine is about to commit the Chinese mark for this key. Record what
      // the caret follows now, while the document still predates the commit;
      // a Space arriving next checks both characters before rewriting either.
      const bool arm_space_convert =
          !without_host_punctuation && s.smart_punctuation && s.smart_punctuation_space_convert &&
          s.chinese_punctuation &&
          msime::linux_host::is_space_conversion_key(
              ascii, view_punctuation_marks(s.view)) &&
          !has_composition && !candidate_active;
      std::string armed_preceding;
      if (arm_space_convert) {
        const auto preceding = surrounding_preceding_characters(s, 1);
        if (preceding && !preceding->empty())
          armed_preceding = preceding->front();
      }
      std::optional<std::string> space_convert_preceding;
      if (arm_space_convert)
        space_convert_preceding = armed_preceding;
      handled = apply(
          engine,
          msime_client_punctuation(s.session, static_cast<uint8_t>(ascii)),
          PunctuationPairMode::Unpaired, nullptr, std::move(space_convert_preceding),
          ascii);
      if (!handled)
        handled = fullwidth_idle_commit(key);
      if (is_smart_punctuation_key(key))
        s.smart_punctuation_rejected = 0;
      return;
    }
    if (!s.view.at("candidates").empty() &&
        (key == IBUS_Home || key == IBUS_KP_Home || key == IBUS_End ||
         key == IBUS_KP_End)) {
      // Home 分两段：高亮不在首选时回到首选，已在首选时把拼音光标移到开头（msime_client.h 的 MSIME_FIRST_CANDIDATE_OR_HOME）。End 仍只跳到末选。
      const auto command = (key == IBUS_Home || key == IBUS_KP_Home)
                               ? MSIME_FIRST_CANDIDATE_OR_HOME
                               : MSIME_LAST_CANDIDATE;
      handled = apply(engine, msime_client_command(s.session, command));
      return;
    }
    // Settle Space (and Return in a Korean Hanja or Zhuyin list) against the candidate page most recently handed to the IBus panel. Engine may have rebuilt or reordered its live view while the panel was still processing the previous update; selecting by the rendered candidate identity keeps the key aligned with what the user was shown, just like the Windows painted-page selection fence.
    const auto select_rendered_highlight = [&] {
      if (!candidate_active || s.rendered_session != s.session ||
          !s.rendered_candidates.is_array() || s.rendered_candidates.empty())
        return false;
      for (const auto &candidate : s.rendered_candidates) {
        if (!candidate.is_object() || !candidate.value("highlighted", false))
          continue;
        const auto &id = candidate.value("id", Json::object());
        if (!id.is_object() || id.value("session", uint64_t{0}) != s.session)
          return false;
        return apply(engine, msime_client_select(
            s.session, id.value("generation", uint64_t{0}),
            id.value("index", size_t{0})));
      }
      return false;
    };
    uint32_t command = UINT32_MAX;
    switch (key) {
    case IBUS_BackSpace:
      // Incremental candidates remain visible while Engine edits spelling.
      command = MSIME_BACKSPACE;
      break;
    case IBUS_Return:
    case IBUS_KP_Enter:
      // With a Korean Hanja list or a Zhuyin list open Return chooses the highlighted candidate, as Space does; otherwise it writes the composition out and breaks the line.
      if (opened_list) {
        if (select_rendered_highlight()) {
          handled = true;
          return;
        }
        command = MSIME_COMMIT_CANDIDATE;
        break;
      }
      // Japanese commits the kana, or the conversion the user stepped to with Space. Sending the
      // raw-input command here - which every scheme used to do - commits the romaji.
      if (japanese_composition && has_composition) {
        using Action = msime::linux_host::JapaneseConversion::Action;
        const auto action = s.japanese_conversion.enter(japanese_reading);
        if (action == Action::CommitCandidate) {
          // Select by the identity of the candidate that is on screen, the same fence Space uses
          // below: the live view may already be a generation ahead of what the user is looking at.
          // 日文转换只认看得见的行：云占位席位不占一个候选（CandidateSources.h）。
          const auto &page = s.view.at("candidates");
          const auto candidates =
              page.is_array() ? msime::linux_host::visible_page(page) : Json::array();
          const auto index = s.japanese_conversion.index();
          if (index < candidates.size()) {
            const auto &id = candidates[index].value("id", Json::object());
            if (id.is_object() && id.value("session", uint64_t{0}) == s.session) {
              handled = apply(engine, msime_client_select(
                  s.session, id.value("generation", uint64_t{0}),
                  id.value("index", size_t{0})));
              if (handled) {
                s.japanese_conversion.reset();
                return;
              }
            }
          }
        }
        s.japanese_conversion.reset();
        if (action == Action::CommitReading) {
          handled = apply(engine, msime_client_command(s.session, MSIME_COMMIT_READING));
          if (handled)
            return;
        }
      }
      command = MSIME_COMMIT_RAW;
      break;
    case IBUS_Escape:
      // 自绘右键菜单显示着时 Esc 只收菜单；否则照常取消组字（CandidateMenuController::consume_escape）。
      if (state(engine).candidate_menu.consume_escape()) {
        handled = true;
        return;
      }
      command = MSIME_CANCEL;
      break;
    case IBUS_space:
      if (modifiers == 0 && convert_smart_punctuation_space(engine)) {
        handled = true;
        return;
      }
      if (s.fullwidth && !narrow_scheme && !has_composition && !candidate_active) {
        commit_text(engine, "\xe3\x80\x80");
        handled = true;
        return;
      }
      // Japanese converts rather than committing: the first press starts the conversion and
      // later ones step through it, which is the only way to reach the second candidate.
      if (japanese_composition && has_composition) {
        using Action = msime::linux_host::JapaneseConversion::Action;
        // 日文转换按看得见的行数步进：云占位席位不占一个候选（CandidateSources.h）。
        const auto candidates = msime::linux_host::visible_page(s.view.at("candidates"));
        const int first_source = candidates.empty() ? -1 : candidates[0].value("source", -1);
        const auto action =
            s.japanese_conversion.space(japanese_reading, candidates.size(), first_source);
        if (action == Action::Start) {
          handled = true;
          return;
        }
        if (action == Action::StepNext || action == Action::StepFirst) {
          handled = apply(engine, msime_client_command(
              s.session, action == Action::StepFirst ? MSIME_FIRST_CANDIDATE
                                                      : MSIME_NEXT_CANDIDATE));
          if (handled)
            return;
        }
      }
      if (select_rendered_highlight()) {
        handled = true;
        return;
      }
      command = MSIME_COMMIT_CANDIDATE;
      break;
    // 全拼和双拼里左右键是整句改字的光标键，引擎进不了改字时自己按字母光标处理。
    case IBUS_Left:
    case IBUS_KP_Left:
      command = msime::linux_host::edits_sentence(s.view) ? MSIME_CONVERSION_LEFT : MSIME_MOVE_LEFT;
      break;
    case IBUS_Right:
    case IBUS_KP_Right:
      command = msime::linux_host::edits_sentence(s.view) ? MSIME_CONVERSION_RIGHT : MSIME_MOVE_RIGHT;
      break;
    case IBUS_Home:
    case IBUS_KP_Home:
      command = MSIME_MOVE_HOME;
      break;
    case IBUS_End:
    case IBUS_KP_End:
      command = MSIME_MOVE_END;
      break;
    case IBUS_Delete:
    case IBUS_KP_Delete:
      command = MSIME_DELETE_FORWARD;
      break;
    }
    if (command != UINT32_MAX)
      handled = apply(engine, msime_client_command(s.session, command));
    else if (korean_scheme && ((key >= 'a' && key <= 'z') || (key >= 'A' && key <= 'Z')))
      // Shift decides the jamo (Shift+R is ㄲ, R alone ㄱ) and CapsLock does not, so the letter is sent in the case Shift gives it rather than the case of the keysym.
      handled = apply(engine, msime_client_character(
          s.session,
          static_cast<uint8_t>((flags & IBUS_SHIFT_MASK)
                                   ? g_ascii_toupper(static_cast<gchar>(key))
                                   : g_ascii_tolower(static_cast<gchar>(key))),
          (flags & IBUS_SHIFT_MASK) != 0));
    else if (key >= IBUS_KP_0 && key <= IBUS_KP_9)
      handled = apply(
          engine,
          msime_client_character(
              s.session, static_cast<uint8_t>('0' + key - IBUS_KP_0), false));
    else if (key >= 0x21 && key <= 0x7e)
      handled = apply(engine, msime_client_character(
          s.session,
          static_cast<uint8_t>((flags & IBUS_SHIFT_MASK) && key >= 'a' &&
                                       key <= 'z'
                                   ? key - 'a' + 'A'
                                   : key),
          (flags & IBUS_SHIFT_MASK) != 0));
    else if (g_unichar_isprint(ibus_keyval_to_unicode(key)) &&
             (!s.view.value("editing_text", std::string{}).empty() ||
              !s.view.value("candidates", Json::array()).empty())) {
      // IBus keysyms may encode Unicode with a 0x01000000 prefix.
      // Windows finalizes the active TSF composition before handing an
      // unsupported printable key back to the application. Preserve the
      // same text while allowing IBus to deliver the original keyval.
      apply(engine, msime_client_command(s.session, MSIME_COMMIT_RAW));
      handled = false;
    } else if (commits_on_blur && has_composition)
      // 其他按键像空格那样结束韩文音节，注音转换、越南文单词和藏文音节串也一样：组字内容保留下来，按键交给应用。
      apply(engine, msime_client_command(s.session, MSIME_FINISH_COMPOSITION));
    else
      apply(engine, msime_client_command(s.session, MSIME_CANCEL));
    if (!handled) {
      guint fullwidth_value = key;
      if (key >= IBUS_KP_0 && key <= IBUS_KP_9)
        fullwidth_value = '0' + key - IBUS_KP_0;
      handled = fullwidth_idle_commit(fullwidth_value);
    }
  });
  if (!handled && !release) {
    if (modifiers == 0 && key <= 0x7f &&
        g_ascii_isalnum(static_cast<gchar>(key)))
      s.remember_smart_punctuation_forwarded_key(key);
    else
      s.forget_smart_punctuation_shadow();
  }
  return handled;
}
struct CandidateMenuHintNotice {
  IBusEngine *engine;
  std::shared_ptr<std::atomic_bool> alive;
  uint64_t id;
  uint64_t session;
  uint64_t generation;
};
// 辅助区域的一次性提示，约 1.5 秒后恢复页码：朗读失败、加入生词本的结果等。不带文案时是右键菜单弹不出来（GNOME 扩展没启用、连不上 X）的回退，列出候选维护的四组快捷键（CandidateActionPolicy.h）。
//
// 恢复前确认辅助区域仍属于这条提示：期间任何重绘都已换上新的页码，只有同一会话、同一代次仍在显示时才重绘一次。这个回调同样没有 `guarded()` 兜底，读 `s.view` 之前先确认它是对象，理由同输入模式提示（#6675）。
void show_candidate_menu_hint(IBusEngine *engine, uint64_t generation, const std::string &message) {
  auto &s = state(engine);
  ++s.candidate_menu_hint_id;
  if (s.candidate_menu_hint_id == 0)
    ++s.candidate_menu_hint_id;
  ibus_engine_update_auxiliary_text(
      engine,
      message.empty()
          ? ibus_text_new_from_static_string(msime::linux_host::candidate_maintenance_shortcut_hint)
          : ibus_text_new_from_string(message.c_str()),
      TRUE);
  auto *notice = new CandidateMenuHintNotice{engine, s.alive, s.candidate_menu_hint_id,
                                             s.session, generation};
  g_timeout_add_full(
      G_PRIORITY_DEFAULT, 1500,
      +[](gpointer data) -> gboolean {
        std::unique_ptr<CandidateMenuHintNotice> notice(
            static_cast<CandidateMenuHintNotice *>(data));
        if (!notice->alive->load())
          return G_SOURCE_REMOVE;
        auto *engine = notice->engine;
        auto &s = state(engine);
        if (s.candidate_menu_hint_id != notice->id || !s.focused || s.blocked ||
            s.voice_active || s.translation_candidates_active ||
            !s.session || s.session != notice->session ||
            s.rendered_session != s.session || !s.rendered_view.is_object() ||
            s.rendered_view.value("generation", uint64_t{0}) != notice->generation ||
            !s.view.is_object() ||
            s.view.value("generation", uint64_t{0}) != notice->generation)
          return G_SOURCE_REMOVE;
        guarded(engine, "candidate_menu_hint", [&] { render(engine, s.view); });
        return G_SOURCE_REMOVE;
      },
      notice, nullptr);
}

// 指针点选和翻页同样先开启新的一轮（msime_client.h 的顺序契约）：MSIME_KEY_POINTER 不出声、不画。
void pointer_turn(IBusEngine *engine) {
  auto &s = state(engine);
  s.shift_candidate_tap.interrupt();
  if (!s.session)
    return;
  s.report_field_traits();
  msime_client_key(s.session, MSIME_KEY_POINTER);
}
// Modifier and button masks in the state argument are ignored, as the Windows candidate window commits regardless of modifiers; NumLock (Mod2) alone would otherwise block every click.
void candidate_clicked(IBusEngine *engine, guint index, guint button,
                       G_GNUC_UNUSED guint flags) {
  if ((button < 1 || button > 5) || !state(engine).focused ||
      state(engine).blocked || !state(engine).input_enabled) return;
  guarded(engine, "candidate_clicked", [&] {
    auto &s = state(engine);
    // IBus 的点击只带槽位号，指的是面板正显示的那份快照：滚轮和点选都先确认快照还属于本会话、还是当前这一代（滚轮事件在 IBus 收起候选表之后还可能到达），再从快照里取被点那一行的身份，不在点击时按当前状态重新算。没通过的点击什么都不做，也不开新的一轮：MSIME_KEY_POINTER 只报给真正派发的点击，与 macOS 一致。落后的选择交给运行时会被拒绝，而拒绝在 guarded 里会关掉会话、丢掉组字。
    if (!s.session || s.rendered_session != s.session ||
        !s.rendered_candidates.is_array() || s.rendered_candidates.empty() ||
        !s.rendered_view.is_object() || !s.view.is_object() ||
        s.rendered_view.value("generation", uint64_t{0}) !=
            s.view.value("generation", uint64_t{0}))
      return;
    if (button == 1)
      index = static_cast<guint>(s.rendered_lookup.clicked_slot(index));
    if (s.translation_candidates_active) {
      // 面板上必须正是当前这一页译文：快照的 translation_page 由 render_translation_candidates 写入，别的视图没有它。
      const auto rendered_page = s.rendered_view.find("translation_page");
      if (rendered_page == s.rendered_view.end() || *rendered_page != s.translation_page)
        return;
      const auto page_size = std::clamp(
          s.translation_saved_view.value("page_size", size_t{9}), size_t{1},
          size_t{9});
      const auto page_count = (s.translation_options.size() + page_size - 1) /
                              page_size;
      if (button >= 4) {
        // Same mapping and 鼠标滚轮 gate as the ordinary candidate page below: with the switch off the wheel does nothing, as on Windows.
        const auto wheel = s.navigation.wheel_command(button);
        if (!wheel)
          return;
        pointer_turn(engine);
        if (*wheel == MSIME_PREVIOUS_PAGE && s.translation_page > 0)
          --s.translation_page;
        else if (*wheel == MSIME_NEXT_PAGE && s.translation_page + 1 < page_count)
          ++s.translation_page;
        s.translation_cursor = 0;
        render_translation_candidates(engine);
        return;
      }
      // 选哪一条译文取自渲染时写进这一行 id 的全局序号。
      if (button != 1 || index >= s.rendered_candidates.size())
        return;
      const auto &row = s.rendered_candidates.at(index);
      if (!row.is_object() || !row.contains("id"))
        return;
      const auto &row_id = row.at("id");
      if (!row_id.is_object() || row_id.value("session", uint64_t{0}) != s.session)
        return;
      const auto option = row_id.value("index", s.translation_options.size());
      if (option >= s.translation_options.size())
        return;
      pointer_turn(engine);
      (void)commit_translation_candidate(engine, option);
      return;
    }
    if (button >= 4) {
      if (const auto wheel = s.navigation.wheel_command(button)) {
        pointer_turn(engine);
        apply(engine, msime_client_command(s.session, *wheel));
      }
      return;
    }
    const auto &candidates = s.rendered_candidates;
    if (index >= candidates.size()) return;
    const auto &entry = candidates.at(index);
    if (!entry.is_object() || !entry.contains("id")) return;
    const auto &id = entry.at("id");
    if (!id.is_object() || id.at("session").get<uint64_t>() != s.session) return;
    const auto generation = id.at("generation").get<uint64_t>();
    const auto global_index = id.at("index").get<size_t>();
    const auto source = entry.value("source", 0);
    const auto scheme = s.rendered_scheme;
    if (button == 3) {
      // The fences above establish the candidate, not the view it was rendered from, and
      // rendered_view is null until the first render and again after every session rebuild.
      // value() throws on null, guarded swallows the throw, and the whole click disappears into a
      // warning line. The flyout needs a rendered view to anchor to.
      if (msime::linux_host::candidate_dictionary_actions_available(scheme, source) &&
          s.rendered_view.is_object()) {
        const auto rendered_generation = s.rendered_view.value("generation", uint64_t{0});
        const auto items = msime::linux_host::candidate_menu_items(
            msime::linux_host::candidate_dictionary_removal_available(
                scheme, source, entry.value("text", std::string{})),
            true,
            static_cast<uint8_t>(entry.value("fixed_position", 0)));
        const msime::linux_host::CandidateMenuController::Target target{s.session, generation,
                                                                       global_index};
        // GNOME Shell 把候选框画成合成器 actor，压在所有 X11 客户端窗口之上，宿主自绘浮层躲不开，改由扩展画；其余会话自绘，纯 X11 跟随指针，KDE Plasma、sway 这类 Wayland 会话里 Xwayland 的指针坐标是陈旧的，改按 IBus 上报的光标矩形摆（CandidateMenuPlacement.h）。两条路的点击都回到 property_activate 核对身份。
        const char *wayland = std::getenv("WAYLAND_DISPLAY");
        const bool shown =
            candidate_panel_is_gnome_shell()
                ? s.candidate_menu.show_in_shell(items, target)
                : s.candidate_menu.show_overlay(
                      items, target, s.floating_toolbar_colors,
                      msime::linux_host::candidate_menu_anchor(
                          wayland && *wayland, engine->cursor_area.x, engine->cursor_area.y,
                          engine->cursor_area.width, engine->cursor_area.height),
                      [engine](const std::string &action) {
                        property_activate(engine, action.c_str(), PROP_STATE_UNCHECKED);
                      });
        // 扩展没启用（随包安装、不替用户启用）、超时或连不上 X 时，在辅助区域提示快捷键。
        if (!shown)
          show_candidate_menu_hint(engine, rendered_generation);
      }
    } else {
      if (source < 0 || source > UINT8_MAX) return;
      const auto &drawn = entry.at("text").get_ref<const std::string &>();
      pointer_turn(engine);
      const auto reply = host_reply(msime_client_select_checked(
          s.session, generation, global_index, reinterpret_cast<const uint8_t *>(drawn.data()),
          drawn.size(), static_cast<uint8_t>(source)));
      // 普通身份失配不清理会话，下一个按键仍能接着原来的组字。
      if (reply.at("ok").get<bool>()) apply_result(engine, reply.at("value"));
    }
  });
}
void page(IBusEngine *engine, uint32_t command) {
  guarded(engine, "page", [&] {
    auto &s = state(engine);
    if (s.translation_candidates_active) {
      const auto page_size = std::clamp(
          s.translation_saved_view.value("page_size", size_t{9}), size_t{1},
          size_t{9});
      const auto page_count = (s.translation_options.size() + page_size - 1) /
                              page_size;
      if (command == MSIME_PREVIOUS_PAGE && s.translation_page > 0)
        --s.translation_page;
      else if (command == MSIME_NEXT_PAGE && s.translation_page + 1 < page_count)
        ++s.translation_page;
      else
        return;
      s.translation_cursor = 0;
      render_translation_candidates(engine);
      return;
    }
    // IBus page/cursor callbacks carry no generation. Fence them to the
    // candidate page currently owned by the panel so a delayed callback
    // cannot page a newer Engine view that has not been rendered yet.
    if (s.session && s.focused && !s.blocked && s.input_enabled &&
        s.rendered_session == s.session && s.rendered_view.is_object() &&
        s.rendered_candidates.is_array() && !s.rendered_candidates.empty() &&
        s.rendered_view.value("generation", uint64_t{0}) ==
            s.view.value("generation", uint64_t{0}))
      apply(engine, msime_client_command(s.session, command));
  });
}
struct PreferencesRead {
  std::string directory;
  uint64_t session;
  uint64_t configuration_generation;
};
void apply_live_preferences(IBusEngine *engine, Json snapshot) {
  auto &s = state(engine);
  if (!s.focused || s.blocked)
    return;
  s.apply_session_overrides(snapshot);
  const auto &preferences = snapshot.at("preferences");
  if (!s.session) {
    if (preferences != s.applied_preferences_snapshot ||
        s.applied_display_generation != configuration_generation) {
      s.refresh_host_preferences(preferences);
      s.applied_preferences_snapshot = preferences;
      s.applied_display_generation = configuration_generation;
      publish_mode(engine);
    }
    if (candidate_font_sync.pending()) apply_candidate_panel_font(preferences);
    sync_global_input_mode(engine);
    // An English-mode recording has no session but still ends when voice input is turned off.
    if (s.voice_active && !s.voice_enabled)
      voice_cancel(engine);
    return;
  }
  if (preferences == s.applied_preferences_snapshot) {
    sync_global_input_mode(engine);
    if (candidate_font_sync.pending()) apply_candidate_panel_font(preferences);
    const bool display_changed = s.applied_display_generation != configuration_generation;
    if (display_changed)
      s.refresh_host_preferences(preferences);
    // A menu save whose snapshot a concurrent read already applied has set only the host flag; the session learns the width here.
    const bool width_changed = s.session && s.session_fullwidth != s.fullwidth;
    if (width_changed) {
      s.view = response(msime_client_set_character_width(s.session, s.fullwidth));
      s.session_fullwidth = s.fullwidth;
    }
    if (display_changed || width_changed) {
      render(engine, s.view);
      publish_mode(engine);
    }
    s.applied_display_generation = configuration_generation;
    return;
  }
  // Store revisions belong to the store. The runtime needs an increasing
  // revision for each effective change, including local menu overrides.
  snapshot["revision"] = s.applied_preferences_revision + 1;
  const auto encoded = snapshot.dump();
  auto updated = response(msime_client_update_preferences(
      s.session, reinterpret_cast<const uint8_t *>(encoded.data()), encoded.size()));
  ++s.applied_preferences_revision;
  // 声音设置变了而本会话正激活着：再声明一次激活。进程里什么声音都没开时核心不起播放器，激活那一刻的音乐请求就没人收到；不重新声明，刚在设置里打开的背景音乐要等到下一次换焦点才响。
  if (s.music.told() && (!s.applied_preferences_snapshot.is_object() ||
                         s.applied_preferences_snapshot.value("plugins", Json(nullptr)) !=
                             preferences.value("plugins", Json(nullptr))))
    msime_client_set_active(s.session, true);
  if (s.applied_preferences_snapshot.is_object() &&
      s.applied_preferences_snapshot.value("ai_assistant", Json(nullptr)) !=
          preferences.value("ai_assistant", Json(nullptr))) {
    s.invalidate_providers();
    s.ai_context.clear();
  }
  if (s.applied_preferences_snapshot.is_object()) {
    for (const auto *key : {"candidate_translations", "candidate_english_gloss",
                            "candidate_pronunciation",
                            "translation_target_language",
                            "translation_secondary_language", "local_translation", "translation_account",
                            "custom_translation", "niutrans", "tencent_tmt"}) {
      if (s.applied_preferences_snapshot.value(key, Json(nullptr)) ==
          preferences.value(key, Json(nullptr)))
        continue;
      s.invalidate_providers();
      s.translation_reset_pending = true;
      break;
    }
  }
  s.applied_preferences_snapshot = preferences;
  s.refresh_host_preferences(preferences);
  msime_linux_diagnostic_write("preferences_applied");
  s.applied_display_generation = configuration_generation;
  // Subsequent mode synchronization or voice cancellation may replace this
  // view. Do not restore the pre-transition snapshot after those actions.
  s.view = updated.at("view");
  // update_preferences does not disturb the runtime's punctuation override, so
  // a preference that moved the effective value has to be re-stated or the
  // session keeps converting with the value the last menu toggle left behind.
  if (s.session_chinese_punctuation != s.chinese_punctuation) {
    s.view = response(
        msime_client_set_chinese_punctuation(s.session, s.chinese_punctuation));
    s.session_chinese_punctuation = s.chinese_punctuation;
  }
  // The same holds for the width: without this the host maps idle ASCII at one width while the session commits its compositions at the other.
  if (s.session_fullwidth != s.fullwidth) {
    s.view = response(msime_client_set_character_width(s.session, s.fullwidth));
    s.session_fullwidth = s.fullwidth;
  }
  sync_global_input_mode(engine);
  if (s.voice_active && !s.voice_enabled)
    voice_cancel(engine);
  if (s.translation_reset_pending)
    clear_candidate_translations(engine);
  render(engine, s.view);
  publish_mode(engine);
  translation_schedule(engine);
  settled_rerank_schedule(engine);
  online_schedule(engine);
}
struct MenuPreferenceSave {
  std::string directory;
  uint64_t configuration;
  MenuPreference preference;
  Json value;
  std::string user_data;
};
void save_menu_preference(IBusEngine *engine, MenuPreference preference, Json value) {
  const auto directory = configured.value("preferences_directory", std::string{});
  if (menu_save_pending || directory.empty() || directory.front() != '/')
    return;
  menu_save_pending = true;
  ++menu_status_generation;
  failed_menu_save.reset();
  publish_mode(engine);
  auto task = g_task_new(G_OBJECT(engine), nullptr,
      +[](GObject *source, GAsyncResult *result, gpointer) {
        menu_save_pending = false;
        ++menu_status_generation;
        auto self = reinterpret_cast<MsimeIbusEngine *>(source);
        std::unique_ptr<Json> snapshot(static_cast<Json *>(
            g_task_propagate_pointer(G_TASK(result), nullptr)));
        if (!self->state) return;
        const auto &request = *static_cast<MenuPreferenceSave *>(
            g_task_get_task_data(G_TASK(result)));
        guarded(IBUS_ENGINE(source), "menu_preference_save", [&] {
          if (request.configuration != configuration_generation) return;
          if (!snapshot) {
            failed_menu_save = FailedMenuSave{request.preference, request.value,
                                             request.directory, request.configuration};
            g_warning("Cannot save MSIME menu preference");
            msime_linux_diagnostic_write("menu_save_failed");
            publish_mode(IBUS_ENGINE(source));
            return;
          }
          // A concurrent reader may already have accepted a newer store revision.
          if (accepted_preferences_directory == request.directory &&
              !accepted_preferences_snapshot.is_null() &&
              accepted_preferences_snapshot.at("revision").get<uint64_t>() >
                  snapshot->at("revision").get<uint64_t>()) {
            *snapshot = accepted_preferences_snapshot;
          }
          if (request.preference == MenuPreference::CloudCandidates)
            self->state->cloud_candidates_override.reset();
          if (request.preference == MenuPreference::CandidateTranslations)
            self->state->candidate_translations_override.reset();
          if (request.preference == MenuPreference::TranslationLanguage)
            self->state->translation_target_language_override.reset();
          if (request.preference == MenuPreference::CandidateTheme)
            self->state->theme_override.reset();
          if (request.preference == MenuPreference::PreeditStyle)
            self->state->preedit_override.reset();
          if (request.preference == MenuPreference::CandidateLayout)
            self->state->layout_override.reset();
          if (request.preference == MenuPreference::GlobalTheme)
            self->state->theme_choice_override.reset();
          if (request.preference == MenuPreference::CandidatePageSize)
            self->state->candidate_page_size_override.reset();
          if (request.preference == MenuPreference::FrequencyMode)
            self->state->frequency_mode_override.reset();
          if (request.preference == MenuPreference::FrequencyTriggerCount)
            self->state->frequency_trigger_count_override.reset();
          if (request.preference == MenuPreference::FrequencyLinearStep)
            self->state->frequency_linear_step_override.reset();
          if (request.preference == MenuPreference::Learning)
            self->state->learning_override.reset();
          if (request.preference == MenuPreference::ShuangpinPreedit)
            self->state->shuangpin_preedit_override.reset();
          if (request.preference == MenuPreference::CantoneseReading)
            self->state->cantonese_reading_override.reset();
          if (request.preference == MenuPreference::WubiCodeHint)
            self->state->wubi_code_hint_override.reset();
          if (request.preference == MenuPreference::WubiAutoCommitUnique)
            self->state->wubi_auto_commit_unique_override.reset();
          if (request.preference == MenuPreference::SmartPunctuation)
            self->state->smart_punctuation_override.reset();
          if (request.preference == MenuPreference::SmartPunctuationRepeat)
            self->state->smart_repeat_override.reset();
          if (request.preference == MenuPreference::PairedPunctuation)
            self->state->paired_punctuation_override.reset();
          if (request.preference == MenuPreference::PunctuationLock)
            self->state->punctuation_lock_override.reset();
          if (request.preference == MenuPreference::AutocorrectTransposition)
            self->state->autocorrect_transposition_override.reset();
          if (request.preference == MenuPreference::AutocorrectNeighbor)
            self->state->autocorrect_neighbor_override.reset();
          if (request.preference == MenuPreference::EnglishCandidates)
            self->state->english_override.reset();
          if (request.preference == MenuPreference::EmojiCandidates)
            self->state->emoji_override.reset();
          if (request.preference == MenuPreference::KaomojiCandidates)
            self->state->kaomoji_override.reset();
          if (request.preference == MenuPreference::SymbolCandidates)
            self->state->symbol_override.reset();
          if (request.preference == MenuPreference::QuanpinHelpcode &&
              self->state->scheme_override.value_or(configured.at("preferences").value("scheme", "quanpin")) == "quanpin")
            self->state->helpcode_override.reset();
          if (request.preference == MenuPreference::QuanpinHelpcodeSchema &&
              self->state->scheme_override.value_or(configured.at("preferences").value("scheme", "quanpin")) == "quanpin")
            self->state->helpcode_schema_override.reset();
          if (request.preference == MenuPreference::ShuangpinHelpcode &&
              self->state->scheme_override.value_or(configured.at("preferences").value("scheme", "quanpin")) == "shuangpin")
            self->state->helpcode_override.reset();
          if (request.preference == MenuPreference::ShuangpinHelpcodeSchema &&
              self->state->scheme_override.value_or(configured.at("preferences").value("scheme", "quanpin")) == "shuangpin")
            self->state->helpcode_schema_override.reset();
          if (request.preference == MenuPreference::ShuangpinProfile)
            self->state->shuangpin_profile_override.reset();
          if (request.preference == MenuPreference::InputScheme ||
              request.preference == MenuPreference::JapaneseToggle)
            self->state->scheme_override.reset();
          if (request.preference == MenuPreference::NineKey)
            self->state->nine_key_override.reset();
          if (request.preference == MenuPreference::LocalMode)
            self->state->local_mode_overrides.erase(request.value.at("key").get<std::string>());
          if (request.preference == MenuPreference::NumberRowSelection)
            self->state->number_row_override.reset();
          if (request.preference == MenuPreference::WordCharacter)
            self->state->word_character_override.reset();
          if (request.preference == MenuPreference::TraditionalOutput)
            self->state->traditional_output_override.reset();
          if (request.preference == MenuPreference::ChinesePunctuation)
            self->state->punctuation_override.reset();
          if (request.preference == MenuPreference::CharacterWidth)
            self->state->paired_tracker.clear();
          // Taken from the snapshot about to be applied, not the request: a newer revision another writer saved may have replaced it above, and apply_live_preferences re-states this flag to the session.
          if (request.preference == MenuPreference::CharacterWidth)
            self->state->fullwidth =
                snapshot->at("preferences").value("character_width", "halfwidth") == "fullwidth";
          if (request.preference == MenuPreference::VoiceEnabled)
            self->state->voice_enabled = request.value.get<bool>();
          accepted_preferences_directory = request.directory;
          accepted_preferences_snapshot = *snapshot;
          configured["preferences"] = snapshot->at("preferences");
          msime_linux_diagnostic_write("menu_save_succeeded");
          apply_live_preferences(IBUS_ENGINE(source), *snapshot);
          publish_mode(IBUS_ENGINE(source));
        });
      }, nullptr);
  g_task_set_task_data(task, new MenuPreferenceSave{directory, configuration_generation, preference, std::move(value),
                                                    configured.value("user_data", std::string{})},
      +[](gpointer value) { delete static_cast<MenuPreferenceSave *>(value); });
  g_task_run_in_thread(task,
      +[](GTask *task, gpointer, gpointer data, GCancellable *) {
        const auto &request = *static_cast<MenuPreferenceSave *>(data);
        Json *saved = nullptr;
        try {
          // The launcher refreshes `configured` only every few seconds, so a data directory move can be copying this root, or have taken it away, under a save; a held save fails like a conflict and can be retried (core/DictionaryQuiesceLease.h).
          if (msime::linux_host::preference_save_held(request.user_data))
            throw std::runtime_error("MSIME preferences held");
          const auto *path = reinterpret_cast<const uint8_t *>(request.directory.data());
          auto snapshot = response(msime_client_load_preferences(path, request.directory.size()));
          const auto revision = snapshot.at("revision").get<uint64_t>();
          switch (request.preference) {
          case MenuPreference::CandidateTheme:
            snapshot["preferences"]["candidate_theme"] = request.value;
            break;
          case MenuPreference::PreeditStyle:
            snapshot["preferences"]["tsf_preedit_style"] = request.value;
            break;
          case MenuPreference::CandidateLayout:
            snapshot["preferences"]["candidate_layout"] = request.value;
            break;
          case MenuPreference::GlobalTheme:
            msime::linux_host::apply_theme_choice(snapshot["preferences"], request.value);
            break;
          case MenuPreference::CandidatePageSize:
            snapshot["preferences"]["candidate_page_size"] = request.value;
            break;
          case MenuPreference::FrequencyMode:
            snapshot["preferences"]["frequency"]["mode"] = request.value;
            break;
          case MenuPreference::FrequencyTriggerCount:
            snapshot["preferences"]["frequency"]["trigger_count"] = request.value;
            break;
          case MenuPreference::FrequencyLinearStep:
            snapshot["preferences"]["frequency"]["linear_step"] = request.value;
            break;
          case MenuPreference::Learning:
            snapshot["preferences"]["learning"] = request.value;
            break;
          case MenuPreference::ShuangpinPreedit:
            snapshot["preferences"]["shuangpin_preedit_uses_raw"] = request.value;
            break;
          case MenuPreference::CantoneseReading:
            snapshot["preferences"]["cantonese_reading"] = request.value;
            break;
          case MenuPreference::WubiCodeHint:
            snapshot["preferences"]["wubi_code_hint"] = request.value;
            break;
          case MenuPreference::WubiAutoCommitUnique:
            snapshot["preferences"]["wubi_auto_commit_unique"] = request.value;
            break;
          case MenuPreference::SmartPunctuation:
            // 连同数字后、字母后直出一起写，与设置页相同（SmartPunctuationChoice.h）。
            msime::linux_host::apply_smart_punctuation_choice(snapshot["preferences"], request.value.get<bool>());
            break;
          case MenuPreference::SmartPunctuationRepeat:
            snapshot["preferences"]["smart_punctuation_repeat"] = request.value;
            break;
          case MenuPreference::PairedPunctuation:
            snapshot["preferences"]["paired_punctuation"] = request.value;
            break;
          case MenuPreference::PunctuationLock:
            snapshot["preferences"]["punctuation_lock"] = request.value;
            break;
          case MenuPreference::AutocorrectTransposition:
            snapshot["preferences"]["quanpin"]["autocorrect_transposition"] = request.value;
            break;
          case MenuPreference::AutocorrectNeighbor:
            snapshot["preferences"]["quanpin"]["autocorrect_neighbor"] = request.value;
            break;
          case MenuPreference::EnglishCandidates:
            snapshot["preferences"]["mixed_input"]["english"] = request.value;
            break;
          case MenuPreference::EmojiCandidates:
            snapshot["preferences"]["mixed_input"]["emoji"] = request.value;
            break;
          case MenuPreference::KaomojiCandidates:
            snapshot["preferences"]["mixed_input"]["kaomoji"] = request.value;
            break;
          case MenuPreference::SymbolCandidates:
            snapshot["preferences"]["mixed_input"]["symbols"] = request.value;
            break;
          case MenuPreference::QuanpinHelpcode:
            snapshot["preferences"]["quanpin_helpcode"]["enabled"] = request.value;
            break;
          case MenuPreference::QuanpinHelpcodeSchema:
            // 与设置页同一约定：选内置方案即停用这个方案的辅助码表插件（core/HelpcodePack.h）。
            msime::linux_host::apply_helpcode_schema_choice(snapshot["preferences"], "quanpin", request.value.get<std::string>());
            break;
          case MenuPreference::ShuangpinHelpcode:
            snapshot["preferences"]["shuangpin_helpcode"]["enabled"] = request.value;
            break;
          case MenuPreference::ShuangpinHelpcodeSchema:
            msime::linux_host::apply_helpcode_schema_choice(snapshot["preferences"], "shuangpin", request.value.get<std::string>());
            break;
          case MenuPreference::ShuangpinProfile:
            snapshot["preferences"]["shuangpin_profile"] = request.value;
            break;
          case MenuPreference::InputScheme:
            snapshot["preferences"]["scheme"] = request.value;
            // 只有中文方案才是「中文」入口要回到的方案；日文、韩文、越南文和藏文是与它并列的输入语言。
            if (msime::linux_host::scheme::IsChinese(
                    msime::linux_host::scheme_number(request.value.get<std::string>())))
              snapshot["preferences"]["last_chinese_scheme"] = request.value;
            break;
          case MenuPreference::JapaneseToggle:
            // 目标方案和要记住的中文方案在按键时就定下了：离开中文时记下当时跑的中文方案，回到中文时记下目标本身。
            snapshot["preferences"]["scheme"] = request.value.at("scheme");
            snapshot["preferences"]["last_chinese_scheme"] = request.value.at("last_chinese_scheme");
            break;
          case MenuPreference::NineKey:
            snapshot["preferences"]["touch_keyboard_layout"] =
                request.value.get<bool>() ? "nine_key" : "twenty_six_key";
            break;
          case MenuPreference::LocalMode:
            snapshot["preferences"]["local_modes"][request.value.at("key").get<std::string>()] =
                request.value.at("enabled");
            break;
          case MenuPreference::NumberRowSelection:
            snapshot["preferences"]["number_row_selection"] = request.value;
            break;
          case MenuPreference::WordCharacter:
            snapshot["preferences"]["word_character"]["enabled"] = request.value;
            break;
          case MenuPreference::TraditionalOutput:
            snapshot["preferences"]["traditional_chinese_output"] = request.value;
            break;
          case MenuPreference::CantoneseSimplifiedOutput:
            snapshot["preferences"]["cantonese_simplified_output"] = request.value;
            break;
          case MenuPreference::ChinesePunctuation:
            snapshot["preferences"]["chinese_punctuation"] = request.value;
            break;
          case MenuPreference::ClipboardHistoryEnabled:
            snapshot["preferences"]["clipboard_history"] = request.value;
            break;
          case MenuPreference::CharacterWidth:
            snapshot["preferences"]["character_width"] = request.value.get<bool>() ? "fullwidth" : "halfwidth";
            break;
          case MenuPreference::VoiceEnabled:
            snapshot["preferences"]["voice_input"]["enabled"] = request.value;
            break;
          case MenuPreference::Toolbar:
            snapshot["preferences"]["floating_toolbar"]["enabled"] = request.value;
            break;
          case MenuPreference::CloudCandidates:
            snapshot["preferences"]["cloud_candidates"] = request.value;
            break;
          case MenuPreference::CandidateTranslations:
            snapshot["preferences"]["candidate_translations"] = request.value;
            break;
          case MenuPreference::TranslationLanguage:
            snapshot["preferences"]["translation_target_language"] = request.value;
            break;
          }
          const auto encoded = snapshot.dump();
          saved = new Json(response(msime_client_save_preferences(
              path, request.directory.size(), revision,
              reinterpret_cast<const uint8_t *>(encoded.data()), encoded.size())));
        } catch (...) {
          // Revision conflicts and storage errors leave the visible setting unchanged.
        }
        g_task_return_pointer(task, saved,
            +[](gpointer value) { delete static_cast<Json *>(value); });
      });
  g_object_unref(task);
}
gboolean reload_preferences(gpointer data) {
  auto engine = IBUS_ENGINE(data);
  auto &s = state(engine);
  flush_key_presses(s.key_presses.take_due(g_get_monotonic_time()));
  // Release the session, and with it the shared dictionary lock, when the settings window asks for maintenance. The composition is finished first, so nothing typed is lost; open() starts a new session once the lease is gone.
  if (s.session && msime::linux_host::dictionary_quiesced(configured.value("user_data", std::string{}))) {
    guarded(engine, "dictionary_quiesce", [&] {
      apply(engine, msime_client_command(s.session, MSIME_FINISH_COMPOSITION));
      s.close();
      clear(engine);
      msime_linux_diagnostic_write("dictionary_quiesce_released");
    });
  }
  // Saving is shared across contexts, but only the initiating context receives
  // the task callback. Refresh status even when preferences did not change or
  // a preference read is still in flight (including failed saves).
  if (s.focused && !s.blocked &&
      (s.seen_menu_status_generation != menu_status_generation ||
       s.seen_menu_configuration != configuration_generation)) {
    guarded(engine, "menu_status", [&] {
      publish_mode(engine);
      s.seen_menu_status_generation = menu_status_generation;
      s.seen_menu_configuration = configuration_generation;
    });
  }
  watch_clipboard_history(engine);
  guarded(engine, "provider_discovery", [&] {
    if (s.refresh_provider_sockets(engine) && s.focused && !s.blocked) {
      if (s.translation_reset_pending)
        clear_candidate_translations(engine);
      if (s.session && s.view.is_object())
        render(engine, s.view);
      publish_mode(engine);
      online_schedule(engine);
      translation_schedule(engine);
    settled_rerank_schedule(engine);
    }
  });
  if (s.preferences_loading)
    return G_SOURCE_CONTINUE;
  const auto directory = configured.find("preferences_directory");
  if (directory == configured.end() || !directory->is_string() ||
      directory->get<std::string>().empty() ||
      directory->get<std::string>().front() != '/') {
    guarded(engine, "runtime_preferences", [&] {
      apply_live_preferences(engine, Json{{"format_version", 1}, {"revision", 0},
                                         {"preferences", configured.at("preferences")}});
    });
    return G_SOURCE_CONTINUE;
  }
  s.preferences_loading = true;
  auto task = g_task_new(G_OBJECT(engine), nullptr,
                         +[](GObject *source, GAsyncResult *result, gpointer) {
                           auto self = reinterpret_cast<MsimeIbusEngine *>(source);
                           auto raw = msime::host_api::own_string(
                               static_cast<char *>(g_task_propagate_pointer(
                                   G_TASK(result), nullptr)));
                           if (!self->state)
                             return;
                           auto &s = *self->state;
                           s.preferences_loading = false;
                           const auto *request = static_cast<const PreferencesRead *>(
                               g_task_get_task_data(G_TASK(result)));
                           if (!request || !raw ||
                               request->configuration_generation != configuration_generation)
                             return;
                           try {
                             auto snapshot = response(raw.release());
                             if (snapshot.is_null())
                               return;
                             const auto revision = snapshot.at("revision").get<uint64_t>();
                             if (accepted_preferences_directory == request->directory &&
                                 !accepted_preferences_snapshot.is_null()) {
                               const auto accepted_revision =
                                   accepted_preferences_snapshot.at("revision").get<uint64_t>();
                               if (revision < accepted_revision ||
                                   (revision == accepted_revision &&
                                    snapshot.at("preferences") !=
                                        accepted_preferences_snapshot.at("preferences")))
                                 return;
                             }
                             accepted_preferences_directory = request->directory;
                             accepted_preferences_snapshot = snapshot;
                             configured["preferences"] = snapshot.at("preferences");
                             if (s.session != request->session || !s.focused ||
                                 s.blocked)
                               return;
                             apply_live_preferences(IBUS_ENGINE(source), std::move(snapshot));
                           } catch (...) {
                             // Retry on the next tick without logging paths or input.
                           }
                         },
                         nullptr);
  g_task_set_task_data(
      task,
      new PreferencesRead{directory->get<std::string>(), s.session, configuration_generation},
      +[](gpointer value) { delete static_cast<PreferencesRead *>(value); });
  g_task_run_in_thread(
      task,
      +[](GTask *task, gpointer, gpointer data, GCancellable *) {
        const auto &path = static_cast<PreferencesRead *>(data)->directory;
        typing_statistics_switch.refresh(path);
        g_task_return_pointer(
            task,
            msime_client_try_load_preferences(
                reinterpret_cast<const uint8_t *>(path.data()), path.size()),
            +[](gpointer value) {
              msime::host_api::discard_string(static_cast<char *>(value));
            });
      });
  g_object_unref(task);
  return G_SOURCE_CONTINUE;
}
void register_properties(IBusEngine *engine) {
  publish_mode(engine, true);
}
void destroy(IBusObject *object) {
  auto self = reinterpret_cast<MsimeIbusEngine *>(object);
  if (panel_input_engine == IBUS_ENGINE(object)) panel_input_engine = nullptr;
  // 工具栏的属主是引擎对象本身，销毁前先放开，按钮之后不会再指向它。
  floating_toolbar_release(IBUS_ENGINE(object));
  if (self->state && self->state->preferences_timer)
    g_source_remove(self->state->preferences_timer);
  if (self->state) {
    flush_key_presses(self->state->key_presses.take());
    key_press_states.erase(self->state);
  }
  delete self->state;
  self->state = nullptr;
  IBUS_OBJECT_CLASS(msime_ibus_engine_parent_class)->destroy(object);
}
// 一次按下交给生命周期核心：每个打字键，只要中文输入开着、没有在录音，不论之后是引擎还是应用拿走这个键。先比较并报告字段属性，再调 msime_client_key，都在引擎处理这个键之前，这是顺序契约（msime_client.h），按键音因此排在这个键带来的上屏音前面；隐私字段里核心不出声也不画。松开、单独的修饰键和快捷键不算打字（key_press_sounds），不开新的一轮。录音中按 Esc 取消录音的那个键也不出声：这里读到的是引擎处理前的状态，录音还在。打字特效的连击数现在就记下，引擎处理时画出的候选辅助行用的就是它。
void key_down(IBusEngine *engine, guint key, guint keycode, guint flags) {
  auto &s = state(engine);
  const bool release = (flags & IBUS_RELEASE_MASK) != 0;
  // 按硬件键码认自动重复：修饰键先松开时松开事件的 keyval 和按下时不同（见 KeyRepeat）。
  if (release)
    s.key_repeat.release(keycode);
  const bool shortcut =
      (flags & (IBUS_CONTROL_MASK | IBUS_MOD1_MASK | IBUS_MOD4_MASK | IBUS_SUPER_MASK |
                IBUS_META_MASK | IBUS_HYPER_MASK)) != 0;
  if (!msime::linux_host::key_press_sounds(release, modifier(key), shortcut))
    return;
  // 会话由 process_key 惰性创建：词库维护结束后、或 guarded 出错关掉会话后，聚焦期间的第一个键到这里时还没有会话。和 Fcitx5 的 ensure() 一样先在这里打开，这个键才有按键音，它引起的派发也才属于它自己这一轮。条件和 process_key 走到它自己的 open() 时一样（聚焦、没被挡、中文输入开着）；open() 在词库维护中什么都不做，会话已在时 process_key 随后的 open() 就成了空操作。
  if (!s.session && s.client_token != 0 && s.focused && !s.blocked && s.input_enabled &&
      !s.voice_active)
    guarded(engine, "key_down", [&] { s.open(); });
  if (!s.session || !s.focused || s.blocked || !s.input_enabled || s.voice_active)
    return;
  const bool repeat = s.key_repeat.press(keycode);
  s.report_field_traits();
  // 自动重复的按下不出按键音、不画特效、不动连击，与 macOS 在调用处用 `!event.isARepeat` 挡掉自动重复相同，按住退格或空格时只在第一次按下响一声；但仍开新的一轮，否则按住期间的每次派发共用第一次按下那一轮的脚本 fuel（见 lifecycle_silent_turn）。
  if (repeat) {
    msime_client_key(s.session, msime::linux_host::lifecycle_silent_turn());
    return;
  }
  // Linux 只显示打字特效里的连击数，在候选辅助行的末尾。
  s.typing_combo = msime::linux_host::typing_effect_combo(msime_client_key(
      s.session, msime::linux_host::lifecycle_key(msime::linux_host::key_sound_class(key), false)));
}
// 引擎处理完这个键之后：焦点、录音这些状态已经定下来，同步背景音乐。连击数变了就用面板手里的那一页单独重画辅助行，这个键交给了应用、没有经过 render 时也一样。
void key_settled(IBusEngine *engine, uint32_t combo_before) {
  auto &s = state(engine);
  sync_music(engine);
  if (s.typing_combo == combo_before)
    return;
  if (s.rendered_session == s.session && s.rendered_view.is_object() &&
      s.rendered_candidates.is_array() && !s.rendered_candidates.empty()) {
    const auto auxiliary = candidate_aux_text(engine, s.rendered_view);
    ibus_engine_update_auxiliary_text(
        engine, ibus_text_new_from_string(auxiliary.c_str()), !auxiliary.empty());
  }
}
// Characters the IME hands back to the application are still typed text: Windows counts them in the statistics (ShouldCountPassthroughChar), so English-mode letters and Chinese-mode keys the Engine declines show up in the daily totals. Keys the IME consumed already recorded their committed text.
gboolean process_key_and_count(IBusEngine *engine, guint key, guint keycode,
                               guint flags) {
#ifdef MSIME_IBUS_MODE_BADGE
  // 开始打字就撤掉还在等光标的获得焦点提示：候选窗马上出现在光标下方，徽章这时再放上去会盖住它。
  if ((flags & IBUS_RELEASE_MASK) == 0)
    state(engine).mode_hint_after_focus = false;
#endif
  count_key_press(engine, keycode, flags);
  // 每一次按下都让空闲隐藏的工具栏回来并重新计时，与 macOS 的 wakeForInputDelegate: 相同。
  if (!(flags & IBUS_RELEASE_MASK))
    floating_toolbar_note_input(engine);
  const auto combo_before = state(engine).typing_combo;
  key_down(engine, key, keycode, flags);
  const gboolean handled = process_key(engine, key, keycode, flags);
  key_settled(engine, combo_before);
  if (handled || (flags & IBUS_RELEASE_MASK) || !typing_statistics_switch.enabled())
    return handled;
  const auto &s = state(engine);
  if (!s.focused || s.blocked || s.private_input)
    return handled;
  msime::linux_host::PassthroughModifiers held;
  held.control = (flags & IBUS_CONTROL_MASK) != 0;
  held.alt = (flags & IBUS_MOD1_MASK) != 0;
  held.super = (flags & (IBUS_MOD4_MASK | IBUS_SUPER_MASK)) != 0;
  held.hyper = (flags & IBUS_HYPER_MASK) != 0;
  held.meta = (flags & IBUS_META_MASK) != 0;
  const gunichar character = ibus_keyval_to_unicode(key);
  if (!msime::linux_host::should_count_passthrough_character(character, held))
    return handled;
  gchar encoded[8] = {};
  const auto length = g_unichar_to_utf8(character, encoded);
  record_typing_statistics(
      engine, std::string(encoded, static_cast<std::size_t>(length)),
      s.input_enabled ? typing_source(s) : msime::linux_host::TypingSource::English);
  return handled;
}
} // namespace

static void msime_ibus_engine_init(MsimeIbusEngine *engine) {
  engine->state = new State();
  key_press_states.insert(engine->state);
  engine->state->wave_overlay_surface =
      msime::linux_host::create_wave_overlay_surface(
          IBUS_ENGINE(engine), [engine](msime::linux_host::WaveOverlayModel::Action action) {
            auto *ibus_engine = IBUS_ENGINE(engine);
            auto &s = state(ibus_engine);
            if (action == msime::linux_host::WaveOverlayModel::Action::Cancel) {
              voice_cancel(ibus_engine);
            } else if (s.voice_active && s.voice_stopping) {
              // 识别或润色进行中点确认只收起浮条，与 macOS 的 `dismissProcessing` 一样；结果到达后照常上屏。
              s.wave_overlay_dismissed = true;
              hide_wave_overlay(ibus_engine);
            } else {
              voice_stop(ibus_engine);
            }
          });
  engine->state->client_token = next_client_token.fetch_add(1, std::memory_order_relaxed);
  // Seed once per host instance; refocus or session recreation keeps user choice.
  if (configured.is_object())
    engine->state->input_enabled = configured.at("preferences").value(
        "default_ime_mode", "chinese") != "english";
  engine->state->preferences_timer =
      g_timeout_add(1000, reload_preferences, engine);
}
static void msime_ibus_engine_class_init(MsimeIbusEngineClass *klass) {
  auto engine = IBUS_ENGINE_CLASS(klass);
  engine->process_key_event = process_key_and_count;
  engine->property_activate = property_activate;
  engine->enable = [](IBusEngine *engine) {
    // Advertise surrounding-text use so native IM modules send document updates.
    ibus_engine_get_surrounding_text(engine, nullptr, nullptr, nullptr);
  };
  engine->focus_in = focus_in;
  engine->focus_out = focus_out;
#ifdef MSIME_IBUS_MODE_BADGE
  // 获得焦点后在等光标的切换徽章，客户端一报光标就放（见 show_input_mode_hint）。先交给 IBusEngine 自己的处理，cursor_area 由它维护。报来的若是全 0 的矩形（还没有光标，见 mode_badge_caret_usable），接着等下一次报告或等满时间。
  engine->set_cursor_location = [](IBusEngine *engine, gint x, gint y, gint w, gint h) {
    if (auto *parent = IBUS_ENGINE_CLASS(msime_ibus_engine_parent_class)->set_cursor_location)
      parent(engine, x, y, w, h);
    if (!msime::linux_host::mode_badge_caret_usable({x, y, w, h}))
      return;
    guarded(engine, "set_cursor_location", [&] { settle_focus_mode_hint(engine); });
  };
#endif
#if IBUS_CHECK_VERSION(1, 5, 27)
  engine->focus_in_id = [](IBusEngine *engine, const gchar *context, const gchar *client) {
    auto &s = state(engine);
    const std::string next_client = client ? client : "";
    const std::string next_context = context ? context : "";
    // IBus negotiates identity: the daemon may focus the engine first and name
    // the context and client a moment later. That second call is the same focus
    // arriving with a name, so take the name in place. Tearing the runtime down
    // here would throw away whatever the user typed during the negotiation.
    const bool naming_current_focus =
        s.focused && s.focused_context.empty() && s.focused_client.empty();
    if (s.focused && !naming_current_focus && s.focused_client != next_client)
      s.remember_app_input_mode();
    if (s.focused && !naming_current_focus &&
        (s.focused_context != next_context || s.focused_client != next_client))
      focus_out(engine);
    if (naming_current_focus)
      s.adopt_app_input_mode(next_client);
    s.focused_context = next_context;
    s.focused_client = next_client;
    s.surrounding_utf16 = g_strcmp0(client, "QIBusInputContext") == 0;
    focus_in(engine);
  };
  engine->focus_out_id = [](IBusEngine *engine, const gchar *context) {
    const auto &current = state(engine).focused_context;
    if (!current.empty() && current != (context ? context : ""))
      return;
    focus_out(engine);
  };
#endif
  engine->disable = [](IBusEngine *engine) {
    focus_out(engine);
    floating_toolbar_release(engine);
    guarded(engine, "disable", [&] {
      // IBus disables the old engine when changing input sources. Unlike a
      // focus transfer, reactivation must start from the configured CN/EN mode.
      global_input_enabled.reset();
      app_rule_stay = {};
      state(engine).app_rule_active = false;
      // The daemon clears properties on disable; register them on reactivation.
      state(engine).properties_registered = false;
      state(engine).app_input_modes.clear();
      state(engine).input_enabled = configured.at("preferences").value(
          "default_ime_mode", "chinese") != "english";
    });
  };
  engine->reset = reset;
  engine->set_content_type = content_type;
  engine->set_surrounding_text = set_surrounding;
  engine->candidate_clicked = candidate_clicked;
  engine->page_up = [](IBusEngine *e) {
    pointer_turn(e);
    page(e, MSIME_PREVIOUS_PAGE);
  };
  engine->page_down = [](IBusEngine *e) {
    pointer_turn(e);
    page(e, MSIME_NEXT_PAGE);
  };
  // The IBus GTK panel and GNOME Shell raise cursor_up/down for the wheel over the candidate window; keyboard arrows never come this way, they arrive through process_key_event and NavigationBindings. As on Windows, the wheel pages when 鼠标滚轮 is on and does nothing otherwise.
  engine->cursor_up = [](IBusEngine *e) {
    if (!state(e).navigation.mouse_wheel) return;
    pointer_turn(e);
    page(e, MSIME_PREVIOUS_PAGE);
  };
  engine->cursor_down = [](IBusEngine *e) {
    if (!state(e).navigation.mouse_wheel) return;
    pointer_turn(e);
    page(e, MSIME_NEXT_PAGE);
  };
  IBUS_OBJECT_CLASS(klass)->destroy = destroy;
}
void msime_ibus_configure(const std::string &options) {
  if (options.size() > 1048576 || msime_client_abi_version() != 3)
    throw std::runtime_error("Invalid host configuration");
  auto next = Json::parse(options);
  if (!next.is_object() || !next.contains("preferences") ||
      !next.at("preferences").is_object())
    throw std::runtime_error("Invalid host preferences");
  // Every load looks again, unchanged options included: a dictionary installed since the last one is offered from the next reload.
  configured_dictionaries = msime::linux_host::language_dictionary_availability(next);
  if (next != configured) {
    configured = std::move(next);
    ++configuration_generation;
    // Startup, or runtime options that may name another store: no engine is ticking yet at startup, and the first commits should not wait a tick for the switch.
    const auto directory = configured.find("preferences_directory");
    typing_statistics_switch.refresh(directory != configured.end() && directory->is_string()
                                         ? directory->get<std::string>()
                                         : std::string{});
  }
}
void msime_ibus_shutdown_key_presses() {
  key_presses_shutting_down = true;
  for (auto *state : key_press_states)
    flush_key_presses(state->key_presses.take());
  // A store write takes milliseconds; the bound only keeps a wedged store from holding the exit.
  key_press_writes.wait_idle(std::chrono::seconds(2));
}
bool msime_ibus_maintenance_stop_requested() { return maintenance_stop_requested; }
bool msime_ibus_upgrade_restart_requested() { return upgrade_restart_requested; }
void msime_ibus_set_system_dark(bool dark) {
  if (system_dark != dark) {
    system_dark = dark;
    ++configuration_generation;
  }
}
