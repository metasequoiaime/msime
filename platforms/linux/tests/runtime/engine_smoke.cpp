#include "../src/candidates/CandidateActionPolicy.h"
#include "../src/core/ClientEngine.h"
#include "../src/core/LinuxEdition.h"
#include "../src/core/NextWordPrediction.h"
#include "../../../common/HostApiString.h"
#include "../../../common/VocabularyDueMenu.h"
#include "msime_client.h"
#include "system/CapsLockRelease.h"
#include <algorithm>
#include <cerrno>
#include <cstdlib>
#include <fcntl.h>
#include <filesystem>
#include <fstream>
#include <iostream>
#include <iterator>
#include <map>
#include <memory>
#include <nlohmann/json.hpp>
#include <poll.h>
#include <stdexcept>
#include <system_error>
#include <cstring>
#include <sys/file.h>
#include <sys/socket.h>
#include <sys/un.h>
#include <sys/wait.h>
#include <unistd.h>
#include <vector>
#include <xkbcommon/xkbcommon-keysyms.h>
#include "../voice/voice_provider_fixture.h"
#include "../dictionary/translation_provider_fixture.h"

namespace {
void require(bool condition, const char *message) {
  if (!condition)
    throw std::runtime_error(message);
}

int lock_test_preferences(const std::filesystem::path &root, const char *purpose) {
  const int fd = open((root / "preferences.lock").c_str(),
                      O_CREAT | O_RDWR | O_CLOEXEC, 0600);
  if (fd < 0) {
    const int error = errno;
    throw std::system_error(error, std::generic_category(),
                            std::string("Cannot open preferences lock for ") + purpose);
  }

  // 宿主的后台读取也会短暂持锁。等待它释放后，夹具仍须持有独占锁才开始操作。
  const auto deadline = g_get_monotonic_time() + 2000000;
  while (flock(fd, LOCK_EX | LOCK_NB) != 0) {
    const int error = errno;
    if ((error != EWOULDBLOCK && error != EINTR) ||
        g_get_monotonic_time() >= deadline) {
      close(fd);
      throw std::system_error(error, std::generic_category(),
                              std::string("Cannot acquire preferences lock for ") + purpose);
    }
    g_usleep(1000);
  }
  return fd;
}

struct ForwardedKey {
  guint keyval = 0;
  guint keycode = 0;
  guint state = 0;
};
struct PreeditAttribute {
  guint type = 0;
  guint value = 0;
  guint start = 0;
  guint end = 0;
};
struct Observation {
  std::string committed;
  std::vector<ForwardedKey> forwarded;
  std::string preedit;
  // Attributes carried by the last UpdatePreeditText, as the client receives them over D-Bus.
  std::vector<PreeditAttribute> preedit_attributes;
  std::string auxiliary;
  std::string voice_label;
  gboolean auxiliary_visible = FALSE;
  // UpdateAuxiliaryText 显示出这一行的次数，测试据此区分一次提示和两次，不必等到超时。
  int auxiliary_shows = 0;
  // HideLookupTable and HideAuxiliaryText in the order they arrived.
  std::vector<std::string> hides;
  std::vector<std::string> candidates;
  std::vector<std::string> labels;
  std::string forbidden_gloss;
  bool forbidden_gloss_seen = false;
  guint first_candidate_color = 0;
  guint first_candidate_background = 0;
  guint second_candidate_background = 0;
  // The second row is not highlighted, so it carries the picked text and number colours themselves.
  guint second_candidate_color = 0;
  guint second_candidate_number_color = 0;
  guint first_candidate_number_color = 0;
  std::string first_candidate_fix_name;
  std::string first_candidate_clear_name;
  // Page positions of the rows the host offers candidate actions for, which it does only for dictionary rows (see candidate_actions in ClientEngine.cpp). Generated sentences are absent.
  std::vector<guint> dictionary_slots;
  // How many candidate menus have arrived. The host publishes one on a timer after the page changes, so this is what says the slots above belong to the page on screen.
  unsigned candidate_menus = 0;
  std::string clipboard_clear_name;
  bool desktop_help = false;
  bool desktop_feedback = false;
  bool desktop_dictionary = false;
  // 「背单词（今日待复习 N）…」最近一次注册或更新时可不可见、写的是什么。
  bool vocabulary_visible = false;
  std::string vocabulary_label;
  // 是否在某次注册里见过它（任何一层）。
  bool vocabulary_registered = false;
  // Keys of the last RegisterProperties, top level only, in menu order.
  std::vector<std::string> registered_keys;
  bool cantonese_reading_visible = false;
  bool cantonese_reading_sensitive = false;
  bool cantonese_reading_checked = false;
  // The 输入方案 menu's entries as it was last sent, each with whether it is checked. An update sends the entries before the menu, so the list is whole once the menu itself arrives.
  std::map<std::string, bool> scheme_entries;
  // 方案菜单在异步保存结束前不可操作；勾选与文件一致还不足以表示保存回调已结束。
  bool scheme_sensitive = false;
  bool lookup_visible = false;
  bool preedit_visible = false;
  guint cursor = 0;
  guint preedit_cursor = 0;
  // IBUS_ENGINE_PREEDIT_CLEAR or IBUS_ENGINE_PREEDIT_COMMIT: what IBus does with the preedit when the client loses focus.
  guint preedit_mode = IBUS_ENGINE_PREEDIT_CLEAR;
  bool mode_registered = false;
  bool input_enabled = false;
  bool english_mode = false;
  bool emoji_candidates = false;
  std::string global_theme;
  bool traditional_output = false;
  // The CharacterMode menu item, which shows the host's width flag.
  bool character_width = false;
  bool mode_sensitive = false;
  bool smart_punctuation_sensitive = false;
  bool smart_punctuation_enabled = false;
  bool clipboard_toggle_sensitive = false;
  bool clipboard_clear_sensitive = false;
  bool punctuation_enabled = false;
  bool autocorrect_properties_registered = false;
  bool autocorrect_transposition = false;
  bool autocorrect_neighbor = false;
  // The active helpcode-pack marker is kept in the fixed IBus menu so it can
  // appear after a preference reload; it must stay hidden when no pack is
  // selected.
  bool helpcode_schema_pack_visible = false;
  bool learning_enabled = false;
  bool learning_sensitive = false;
  int delete_surrounding_calls = 0;
  gint delete_surrounding_offset = 0;
  guint delete_surrounding_count = 0;
};
// The whole composition carries one single underline, as the Fcitx5 host draws it.
bool preedit_underlined(const Observation &seen) {
  const auto length = static_cast<guint>(g_utf8_strlen(seen.preedit.c_str(), -1));
  if (length == 0 || seen.preedit_attributes.size() != 1)
    return false;
  const auto &attribute = seen.preedit_attributes.front();
  return attribute.type == IBUS_ATTR_TYPE_UNDERLINE &&
         attribute.value == IBUS_ATTR_UNDERLINE_SINGLE && attribute.start == 0 &&
         attribute.end == length;
}
void signal(GDBusConnection *, const gchar *, const gchar *, const gchar *,
            const gchar *name, GVariant *parameters, gpointer data) {
  auto &seen = *static_cast<Observation *>(data);
  if (std::string(name) == "HidePreeditText") {
    seen.preedit_visible = false;
    return;
  }
  if (std::string(name) == "HideLookupTable") {
    seen.hides.emplace_back(name);
    seen.lookup_visible = false;
    return;
  }
  if (std::string(name) == "HideAuxiliaryText") {
    seen.hides.emplace_back(name);
    seen.auxiliary.clear();
    seen.auxiliary_visible = FALSE;
    return;
  }
  if (std::string(name) == "ForwardKeyEvent") {
    ForwardedKey forwarded;
    g_variant_get(parameters, "(uuu)", &forwarded.keyval, &forwarded.keycode, &forwarded.state);
    seen.forwarded.push_back(forwarded);
    return;
  }
  if (std::string(name) == "DeleteSurroundingText") {
    g_variant_get(parameters, "(iu)", &seen.delete_surrounding_offset,
                  &seen.delete_surrounding_count);
    ++seen.delete_surrounding_calls;
    return;
  }
  if (std::string(name) != "CommitText" &&
      std::string(name) != "UpdatePreeditText" &&
      std::string(name) != "UpdateLookupTable" &&
      std::string(name) != "UpdateAuxiliaryText" &&
      std::string(name) != "RegisterProperties" &&
      std::string(name) != "UpdateProperty")
    return;
  GVariant *encoded = g_variant_get_child_value(parameters, 0);
  auto object = ibus_serializable_deserialize(encoded);
  g_variant_unref(encoded);
  if (!object)
    std::abort();
  g_object_ref_sink(object);
  if (std::string(name) == "UpdateAuxiliaryText") {
    seen.auxiliary = ibus_text_get_text(IBUS_TEXT(object));
    g_variant_get_child(parameters, 1, "b", &seen.auxiliary_visible);
    if (seen.auxiliary_visible)
      ++seen.auxiliary_shows;
  }
  auto observe_property = [&](auto &&self, IBusProperty *property) -> void {
    const std::string key = ibus_property_get_key(property);
    if (key == "CandidateActions") {
      ++seen.candidate_menus;
      seen.first_candidate_fix_name.clear();
      seen.first_candidate_clear_name.clear();
      seen.dictionary_slots.clear();
    }
    if (key.rfind("CandidateEntry/", 0) == 0) {
      // The entry label is "<slot>. <text>" with a 1-based page slot.
      const std::string label = ibus_text_get_text(ibus_property_get_label(property));
      const auto slot = std::strtoul(label.c_str(), nullptr, 10);
      if (slot > 0) seen.dictionary_slots.push_back(static_cast<guint>(slot - 1));
    }
    if (key == "ClipboardHistory") {
      seen.clipboard_clear_name.clear();
      seen.clipboard_clear_sensitive = false;
    }
    if (key == "Scheme") {
      seen.scheme_entries.clear();
      seen.scheme_sensitive = ibus_property_get_sensitive(property);
    }
    if (key.rfind("Scheme/", 0) == 0 && ibus_property_get_prop_type(property) == PROP_TYPE_RADIO)
      seen.scheme_entries[key] = ibus_property_get_state(property) == PROP_STATE_CHECKED;
    if (key == "DesktopTools/Help") seen.desktop_help = true;
    if (key == "DesktopTools/Feedback") seen.desktop_feedback = true;
    if (key == "DesktopTools/Dictionary") seen.desktop_dictionary = true;
    if (seen.first_candidate_fix_name.empty() &&
        (key == "CandidateFix1" || key.rfind("CandidateFix1/", 0) == 0))
      seen.first_candidate_fix_name = key;
    if (seen.first_candidate_clear_name.empty() &&
        (key == "CandidateClear" || key.rfind("CandidateClear/", 0) == 0))
      seen.first_candidate_clear_name = key;
    if (key == "VoiceInput")
      seen.voice_label = ibus_text_get_text(ibus_property_get_label(property));
    if (key == "InputMode") {
      seen.input_enabled =
          ibus_property_get_state(property) == PROP_STATE_CHECKED;
      seen.mode_sensitive = ibus_property_get_sensitive(property);
    }
    if (key == "Learning") {
      seen.learning_enabled = ibus_property_get_state(property) == PROP_STATE_CHECKED;
      seen.learning_sensitive = ibus_property_get_sensitive(property);
    }
    if (key == "SmartPunctuation") {
      seen.smart_punctuation_sensitive = ibus_property_get_sensitive(property);
      seen.smart_punctuation_enabled = ibus_property_get_state(property) == PROP_STATE_CHECKED;
    }
    if (key == "ClipboardHistory/Enabled")
      seen.clipboard_toggle_sensitive = ibus_property_get_sensitive(property);
    if (key.rfind("ClipboardHistory/Clear/", 0) == 0) {
      seen.clipboard_clear_name = key;
      seen.clipboard_clear_sensitive = ibus_property_get_sensitive(property);
    }
    if (key == "EnglishMode")
      seen.english_mode = ibus_property_get_state(property) == PROP_STATE_CHECKED;
    if (key == "HelpcodeSchemaPack")
      seen.helpcode_schema_pack_visible = ibus_property_get_visible(property);
    if (key == "EmojiCandidates")
      seen.emoji_candidates = ibus_property_get_state(property) == PROP_STATE_CHECKED;
    if (key.rfind("GlobalTheme/", 0) == 0 &&
        ibus_property_get_state(property) == PROP_STATE_CHECKED)
      seen.global_theme = key.substr(std::string("GlobalTheme/").size());
    if (key == "TraditionalOutput")
      seen.traditional_output = ibus_property_get_state(property) == PROP_STATE_CHECKED;
    if (key == "CantoneseReading") {
      seen.cantonese_reading_visible = ibus_property_get_visible(property);
      seen.cantonese_reading_sensitive = ibus_property_get_sensitive(property);
      seen.cantonese_reading_checked = ibus_property_get_state(property) == PROP_STATE_CHECKED;
    }
    if (key == "DesktopTools/Vocabulary") {
      if (std::string(name) == "RegisterProperties") seen.vocabulary_registered = true;
      seen.vocabulary_visible = ibus_property_get_visible(property);
      seen.vocabulary_label = ibus_text_get_text(ibus_property_get_label(property));
    }
    if (key == "CharacterMode")
      seen.character_width = ibus_property_get_state(property) == PROP_STATE_CHECKED;
    if (key == "Punctuation")
      seen.punctuation_enabled =
          ibus_property_get_state(property) == PROP_STATE_CHECKED;
    if (key == "AutocorrectTransposition")
      seen.autocorrect_properties_registered = true;
    if (key == "AutocorrectNeighbor")
      seen.autocorrect_properties_registered = true;
    if (key == "AutocorrectTransposition")
      seen.autocorrect_transposition =
          ibus_property_get_state(property) == PROP_STATE_CHECKED;
    if (key == "AutocorrectNeighbor")
      seen.autocorrect_neighbor =
          ibus_property_get_state(property) == PROP_STATE_CHECKED;
    if (auto sub_properties = ibus_property_get_sub_props(property))
      for (guint i = 0; auto child = ibus_prop_list_get(sub_properties, i); ++i)
        self(self, child);
  };
  if (std::string(name) == "RegisterProperties") {
    auto properties = IBUS_PROP_LIST(object);
    seen.registered_keys.clear();
    for (guint i = 0; auto property = ibus_prop_list_get(properties, i); ++i) {
      seen.registered_keys.push_back(ibus_property_get_key(property));
      observe_property(observe_property, property);
      if (std::string(ibus_property_get_key(property)) == "InputMode")
        seen.mode_registered = true;
    }
  }
  if (std::string(name) == "UpdateProperty")
    observe_property(observe_property, IBUS_PROPERTY(object));
  if (std::string(name) == "CommitText")
    seen.committed += ibus_text_get_text(IBUS_TEXT(object));
  if (std::string(name) == "UpdatePreeditText") {
    g_variant_get_child(parameters, 1, "u", &seen.preedit_cursor);
    seen.preedit = ibus_text_get_text(IBUS_TEXT(object));
    seen.preedit_attributes.clear();
    if (auto attributes = ibus_text_get_attributes(IBUS_TEXT(object)))
      for (guint i = 0; auto attribute = ibus_attr_list_get(attributes, i); ++i)
        seen.preedit_attributes.push_back(
            {ibus_attribute_get_attr_type(attribute), ibus_attribute_get_value(attribute),
             ibus_attribute_get_start_index(attribute), ibus_attribute_get_end_index(attribute)});
    gboolean visible;
    g_variant_get_child(parameters, 2, "b", &visible);
    seen.preedit_visible = visible;
    if (g_variant_n_children(parameters) > 3)
      g_variant_get_child(parameters, 3, "u", &seen.preedit_mode);
  }
  if (std::string(name) == "UpdateLookupTable") {
    seen.candidates.clear();
    seen.labels.clear();
    auto table = IBUS_LOOKUP_TABLE(object);
    seen.cursor = ibus_lookup_table_get_cursor_pos(table);
    for (guint i = 0; i < ibus_lookup_table_get_number_of_candidates(table);
         ++i) {
      seen.candidates.emplace_back(
          ibus_text_get_text(ibus_lookup_table_get_candidate(table, i)));
      if (!seen.forbidden_gloss.empty() &&
          seen.candidates.back().find(seen.forbidden_gloss) != std::string::npos)
        seen.forbidden_gloss_seen = true;
      // GNOME 多页候选表会在当前页前后放空占位行（GnomeLookupPage），序号标签仍按单页行数提供。
      if (auto *label = ibus_lookup_table_get_label(table, i))
        seen.labels.emplace_back(ibus_text_get_text(label));
    }
    if (ibus_lookup_table_get_number_of_candidates(table) != 0) {
      auto text = ibus_lookup_table_get_candidate(table, 0);
      if (auto attributes = ibus_text_get_attributes(text)) {
        if (auto attribute = ibus_attr_list_get(attributes, 0))
          seen.first_candidate_color = ibus_attribute_get_value(attribute);
        if (auto attribute = ibus_attr_list_get(attributes, 1))
          seen.first_candidate_background = ibus_attribute_get_value(attribute);
      }
      if (ibus_lookup_table_get_number_of_candidates(table) > 1) {
        if (auto second = ibus_text_get_attributes(ibus_lookup_table_get_candidate(table, 1))) {
          if (auto attribute = ibus_attr_list_get(second, 0))
            seen.second_candidate_color = ibus_attribute_get_value(attribute);
          if (auto attribute = ibus_attr_list_get(second, 1))
            seen.second_candidate_background = ibus_attribute_get_value(attribute);
        }
        if (auto *second_label = ibus_lookup_table_get_label(table, 1))
          if (auto label_attributes = ibus_text_get_attributes(second_label))
            if (auto attribute = ibus_attr_list_get(label_attributes, 0))
              seen.second_candidate_number_color = ibus_attribute_get_value(attribute);
      }
      if (auto *label = ibus_lookup_table_get_label(table, 0))
        if (auto label_attributes = ibus_text_get_attributes(label))
          if (auto attribute = ibus_attr_list_get(label_attributes, 0))
            seen.first_candidate_number_color = ibus_attribute_get_value(attribute);
    }
    gboolean visible;
    g_variant_get_child(parameters, 1, "b", &visible);
    seen.lookup_visible = visible;
  }
  g_object_unref(object);
}
struct Call {
  bool done = false;
  GVariant *result = nullptr;
  GError *error = nullptr;
};
GVariant *call(GDBusConnection *connection, const char *destination,
               const char *method, GVariant *parameters) {
  Call pending;
  const char *interface = std::string(method) == "Set"
                              ? "org.freedesktop.DBus.Properties"
                              : "org.freedesktop.IBus.Engine";
  g_dbus_connection_call(
      connection, destination, "/app/msime/test/engine", interface, method,
      parameters, nullptr, G_DBUS_CALL_FLAGS_NONE, 5000, nullptr,
      +[](GObject *source, GAsyncResult *result, gpointer data) {
        auto &p = *static_cast<Call *>(data);
        p.result = g_dbus_connection_call_finish(G_DBUS_CONNECTION(source),
                                                 result, &p.error);
        p.done = true;
      },
      &pending);
  while (!pending.done)
    g_main_context_iteration(nullptr, TRUE);
  if (pending.error) {
    // This connection carries only the isolated synthetic test fixture.
    std::string message = std::string(method) + ": " + pending.error->message;
    g_error_free(pending.error);
    throw std::runtime_error(message);
  }
  while (g_main_context_iteration(nullptr, FALSE)) {
  }
  return pending.result;
}
} // namespace

int main(int argc, char **argv) {
  if (argc != 2 && !(argc == 3 && (std::string(argv[2]) == "--helpcode-trigger" ||
                                  std::string(argv[2]) == "--voice-hotkey" ||
                                  std::string(argv[2]) == "--add-word-hotkey" ||
                                  std::string(argv[2]) == "--cloud-clipboard-hotkey" ||
                                  std::string(argv[2]) == "--page-number" ||
                                  std::string(argv[2]) == "--ctrl-space" ||
                                  std::string(argv[2]) == "--empty-translation" ||
                                  std::string(argv[2]) == "--translation-scope" ||
                                  std::string(argv[2]) == "--cantonese-reading" ||
                                  std::string(argv[2]) == "--gnome-cantonese-reading" ||
                                  std::string(argv[2]) == "--caps-lock" ||
                                  std::string(argv[2]) == "--app-rules" ||
                                  std::string(argv[2]) == "--japanese-toggle" ||
                                  std::string(argv[2]) == "--japanese-paired" ||
                                  std::string(argv[2]) == "--chaizi" ||
                                  std::string(argv[2]) == "--online-socket-switch" ||
                                  std::string(argv[2]) == "--stale-candidate-click" ||
                                  std::string(argv[2]) == "--prediction" ||
                                  std::string(argv[2]) == "--shift-candidates")))
    return 2;
  try {
    const bool gnome_cantonese = argc == 3 && std::string(argv[2]) == "--gnome-cantonese-reading";
    const bool cantonese_reading = gnome_cantonese || (argc == 3 && std::string(argv[2]) == "--cantonese-reading");
    // This fixture asserts RegisterProperties and must exercise the real menu path.
    g_unsetenv("MSIME_DISABLE_IBUS_PROPERTIES");
    // 宿主按桌面名判断是不是 GNOME Shell（候选面板状态见下），在 GNOME 桌面里跑这个测试也不能改变它的结论。
    if (gnome_cantonese) g_setenv("XDG_CURRENT_DESKTOP", "GNOME", TRUE);
    else g_unsetenv("XDG_CURRENT_DESKTOP");
    // Synthetic fixture only; the production host does not invoke this
    // bootstrap.
    gchar *temporary = g_dir_make_tmp("msime-ibus-test-XXXXXX", nullptr);
    require(temporary != nullptr, "Cannot create test directory");
    std::filesystem::path root(temporary);
    g_free(temporary);
    const auto compose_file = root / "compose.fixture";
    std::ofstream(compose_file) << "include \"%L\"\n"
                                << "<dead_circumflex> <e> : \"ê\"\n";
    g_setenv("XCOMPOSEFILE", compose_file.c_str(), TRUE);
    struct Cleanup {
      std::filesystem::path path;
      ~Cleanup() {
        std::error_code error;
        std::filesystem::remove_all(path, error);
      }
    } cleanup{root};
    // The panel input socket lives under the runtime directory. Give the fixture its own, so it never meets a live host's socket.
    const auto runtime = root / "runtime";
    std::filesystem::create_directory(runtime);
    std::filesystem::permissions(runtime, std::filesystem::perms::owner_all,
                                 std::filesystem::perm_options::replace);
    g_setenv("XDG_RUNTIME_DIR", runtime.c_str(), TRUE);
    auto bootstrap = nlohmann::json{
        {"resources", argv[1]},
        {"state_root",
         root.string()}}.dump();
    auto prepared = msime::host_api::own_string(msime_client_prepare_host(
        reinterpret_cast<const uint8_t *>(bootstrap.data()), bootstrap.size()));
    auto result = nlohmann::json::parse(prepared.get());
    require(result.at("ok").get<bool>(), "Locked dictionary bootstrap failed");
    auto options = result.at("value");
    const auto voice_socket = (root / "voice.sock").string();
    VoiceProviderFixture voice_provider(voice_socket);
    options["voice_provider_socket"] = voice_socket;
    options["preferences"]["learning"] = false;
    if (argc == 3 && std::string(argv[2]) == "--helpcode-trigger") {
      options["helpcode_fallback_resources"] = MSIME_HELPCODE_FIXTURE_RESOURCES;
      options["preferences"]["shuangpin_profile"] = "microsoft";
      options["preferences"]["cloud_candidates"] = false;
      options["preferences"]["ai_assistant"]["enabled"] = false;
      for (const auto *family : {"quanpin_helpcode", "shuangpin_helpcode"})
        options["preferences"][family] = {{"enabled", true}, {"schema", "xiaohe"},
            {"show_in_candidate_window", false}, {"trigger_key", std::string(family) == "quanpin_helpcode" ? "/" : ";"}};
    }
    options["preferences"]["candidate_translations"] = false;
    // 资源验收只核对宿主行为；逐键神经重排的模型耗时受 runner 负载影响，关闭它避免把候选顺序和时序测试变成性能门禁。
    options["preferences"]["sentence_association"]["neural_keyboard"] = false;
    options["preferences"]["local_modes"]["chaizi"] = false;
    options["preferences"]["keybindings"]["switch_language_ctrl"] = true;
    options["preferences"]["voice_input"]["hotkey_ctrl_win"] = true;
    options["preferences"]["voice_input"]["stream_inline_preedit"] = true;
    // A stored commit strategy, which the Linux settings page does not offer and the hosts ignore: the streaming voice preedit asserted below must still appear.
    options["preferences"]["voice_input"]["commit_mode"] = "ctrl_v";
    options["preferences"]["voice_input"]["hotkey_rctrl_ralt"] = true;
    options["preferences"]["global_theme"] = "custom";
    options["preferences"]["custom_theme"]["candidate_colors"] = {
        {"text", "#123456"}, {"surface", "#654321"}, {"number", "#abcdef"}, {"selected", "#204060"}};
    options["preferences"]["candidate_page_size"] = 2;
    options["preferences"]["default_ime_mode"] = "chinese";
    // 本夹具验证聚焦提示的生命周期，显式开启；默认关闭由 mode_hint_lifecycle 单独验证。
    options["preferences"]["input_mode_focus_hud"] = true;
    options["preferences"]["smart_punctuation_space_convert"] = true;
    // Keep the mixed-Emoji path below explicit; the missing-field fallback is
    // checked separately before the main fixture starts.
    options["preferences"]["mixed_input"]["emoji"] = true;
    std::ofstream(root / "preferences.json") << nlohmann::json{
        {"format_version", 1},
        {"revision", 0},
        {"preferences", options.at("preferences")}}.dump();
    msime_ibus_configure(options.dump());
    ibus_init();
    auto bus = g_test_dbus_new(G_TEST_DBUS_NONE);
    g_test_dbus_up(bus);
    // g_test_dbus_up() calls g_test_dbus_unset(), which clears XDG_RUNTIME_DIR so a test never reaches the user's bus. Set it again, or the host has no runtime directory and the panel input socket never opens.
    g_setenv("XDG_RUNTIME_DIR", runtime.c_str(), TRUE);
    auto connect = [&] {
      return g_dbus_connection_new_for_address_sync(
          g_test_dbus_get_bus_address(bus),
          static_cast<GDBusConnectionFlags>(
              G_DBUS_CONNECTION_FLAGS_AUTHENTICATION_CLIENT |
              G_DBUS_CONNECTION_FLAGS_MESSAGE_BUS_CONNECTION),
          nullptr, nullptr, nullptr);
    };
    auto server = connect();
    auto client = connect();
    require(server && client, "Private D-Bus unavailable");
    if (gnome_cantonese) {
      auto *reply = g_dbus_connection_call_sync(
          server, "org.freedesktop.DBus", "/org/freedesktop/DBus", "org.freedesktop.DBus",
          "RequestName", g_variant_new("(su)", "org.gnome.Shell", 0u),
          G_VARIANT_TYPE("(u)"), G_DBUS_CALL_FLAGS_NONE, 1000, nullptr, nullptr);
      require(reply != nullptr, "测试总线无法注册 GNOME Shell 名称");
      guint result = 0;
      g_variant_get(reply, "(u)", &result);
      g_variant_unref(reply);
      require(result == 1, "测试连接没有取得 GNOME Shell 名称");
    }
    auto create_engine = [&] {
      auto created = IBUS_ENGINE(
          g_object_new(msime_ibus_engine_get_type(), "engine-name",
                     "msime-linux", "object-path",
                     "/app/msime/test/engine", "connection", server, nullptr));
      g_object_ref_sink(created);
      return created;
    };
    Observation seen;
    auto missing_emoji_options = options;
    missing_emoji_options["preferences"].erase("mixed_input");
    missing_emoji_options["preferences"].erase("global_theme");
    // What this case is about is the absent mixed_input object: the default it
    // falls back to, and the menu still being able to flip it. With a shared
    // preferences directory configured the menu flips it by saving a revision in
    // the background instead, so the assertions below would be racing a write
    // rather than reading a decision. Other cases in this fixture drop the
    // directory for the same reason.
    missing_emoji_options.erase("preferences_directory");
    msime_ibus_configure(missing_emoji_options.dump());
    auto engine = create_engine();
    const char *destination = g_dbus_connection_get_unique_name(server);
    guint subscription = g_dbus_connection_signal_subscribe(
        client, destination, "org.freedesktop.IBus.Engine", nullptr,
        "/app/msime/test/engine", nullptr, G_DBUS_SIGNAL_FLAGS_NONE, signal,
        &seen, nullptr);
    auto invoke = [&](const char *method, GVariant *params = nullptr) {
      auto value = call(client, destination, method, params);
      g_variant_unref(value);
    };
    auto key = [&](guint value, guint flags = 0) {
      auto reply = call(client, destination, "ProcessKeyEvent",
                        g_variant_new("(uuu)", value, 0, flags));
      gboolean handled;
      g_variant_get(reply, "(b)", &handled);
      g_variant_unref(reply);
      return handled != FALSE;
    };
    // Direct class calls make no D-Bus round trip, so the signals an observation
    // comes from are still queued when the call returns. Wait for the
    // observation itself rather than draining whatever happens to be pending.
    auto wait_until = [&](auto ready) {
      const auto deadline = g_get_monotonic_time() + 15 * G_USEC_PER_SEC;
      while (!ready() && g_get_monotonic_time() < deadline) {
        while (g_main_context_iteration(nullptr, FALSE)) {}
        g_usleep(1000);
      }
      return ready();
    };
    // The lookup table only ever carries the page the panel shows, so a
    // candidate the engine ranks past the first page has to be paged to before
    // it can be selected. Returns its index on the page it was found, or -1.
    auto page_to = [&](const std::string &wanted) {
      for (int page = 0; page < 24; ++page) {
        const auto found = std::find(seen.candidates.begin(), seen.candidates.end(), wanted);
        if (found != seen.candidates.end())
          return static_cast<int>(found - seen.candidates.begin());
        const auto before = seen.candidates;
        if (!key(IBUS_Page_Down) || seen.candidates == before)
          break;
      }
      return -1;
    };
    // The host hides the candidate window on a 24ms timer rather than in the
    // turn that empties it, so a composition that briefly has no candidates does
    // not flicker the panel. Anything asserting that the window is gone has to
    // wait for that timer instead of reading a value deliberately not there yet.
    auto settle_lookup = [&] {
      const auto deadline = g_get_monotonic_time() + 2 * G_USEC_PER_SEC;
      while (seen.lookup_visible && g_get_monotonic_time() < deadline) {
        while (g_main_context_iteration(nullptr, FALSE)) {}
        g_usleep(1000);
      }
    };
    // Fifty-six call sites share this, and "Phrase key not consumed" named none
    // of them. Number the calls and say which key: a failure here otherwise costs
    // a bisection through the whole fixture to find out where it happened.
    int phrase_calls = 0;
    auto phrase = [&] {
      const int call = ++phrase_calls;
      for (char c : std::string("nihao"))
        require(key(c), ("Phrase key '" + std::string(1, c) + "' not consumed in phrase() call " +
                         std::to_string(call))
                            .c_str());
    };
    const auto check_custom_voice_hotkey = [&] {
      // 自定义切换在英文态走真实 IBus 入口和合成语音服务，重复按下不停止，完整松键后再按才结束。
      const auto voice_starts = voice_provider.started.load();
      auto custom_stops = voice_provider.stop_requests.load();
      require(!key(IBUS_F8, IBUS_CONTROL_MASK | IBUS_MOD1_MASK | IBUS_SHIFT_MASK),
              "custom voice shortcut accepted extra Shift");
      require(key(IBUS_F8, IBUS_CONTROL_MASK | IBUS_MOD1_MASK),
              "custom voice shortcut was not consumed");
      require(wait_until([&] { return voice_provider.started.load() == voice_starts + 1; }),
              "custom voice shortcut did not start the provider");
      require(key(IBUS_F8, IBUS_CONTROL_MASK | IBUS_MOD1_MASK) &&
                  voice_provider.stop_requests.load() == custom_stops,
              "custom voice shortcut repeat stopped the recording");
      require(key(IBUS_F8, IBUS_RELEASE_MASK), "custom voice release was not consumed");
      require(key(IBUS_F8, IBUS_CONTROL_MASK | IBUS_MOD1_MASK) &&
                  key(IBUS_F8, IBUS_RELEASE_MASK), "custom voice shortcut did not stop recording");
      require(wait_until([&] { return voice_provider.stop_requests.load() == custom_stops + 1; }),
              "custom voice stop did not reach the provider");
      voice_provider.release_final = true;
      require(wait_until([&] { return seen.committed == "synthetic voice"; }),
              "custom voice result was not committed");
      require(!seen.input_enabled, "custom voice shortcut changed the input mode");
      seen.committed.clear();
    };
    const auto finish = [&] {
      g_dbus_connection_signal_unsubscribe(client, subscription);
      ibus_object_destroy(IBUS_OBJECT(engine));
      g_object_unref(engine);
      g_dbus_connection_close_sync(client, nullptr, nullptr);
      g_dbus_connection_close_sync(server, nullptr, nullptr);
      g_object_unref(client);
      g_object_unref(server);
      g_test_dbus_down(bus);
      g_object_unref(bus);
    };
    if (argc == 3 && std::string(argv[2]) == "--shift-candidates") {
      auto enabled = options;
      enabled.erase("preferences_directory");
      enabled["preferences"]["candidate_page_size"] = 3;
      enabled["preferences"]["cloud_candidates"] = false;
      enabled["preferences"]["keybindings"]["switch_language_shift"] = false;
      enabled["preferences"]["keybindings"]["shift_tap_select_candidates"] = true;
      msime_ibus_configure(enabled.dump());
      invoke("FocusIn");
      const auto release_shift = [&](guint sym) { return key(sym, IBUS_RELEASE_MASK | IBUS_SHIFT_MASK); };
      const auto compose = [&] {
        require(key('n') && key('i') && seen.lookup_visible && seen.candidates.size() == 3,
                "Shift candidate fixture needs three visible rows");
      };
      const auto commit_digit = [&](guint digit) {
        compose();
        require(key(digit) && !seen.committed.empty(), "The numeric baseline must commit a row");
        auto committed = std::move(seen.committed);
        seen.committed.clear();
        return committed;
      };
      const auto second = commit_digit('2');
      const auto third = commit_digit('3');
      require(second != third, "The second and third numeric baselines must be distinct");
      compose();
      require(!release_shift(IBUS_Shift_L) && seen.committed.empty(),
              "Unmatched Shift release selected a row");
      require(!key(IBUS_Shift_L) && !key(IBUS_Shift_R, IBUS_SHIFT_MASK) &&
                  !release_shift(IBUS_Shift_L) && !release_shift(IBUS_Shift_R) &&
                  seen.committed.empty() && seen.input_enabled,
              "Overlapping Shift keys selected a row or switched mode");
      require(!key(IBUS_Shift_L) && !key(IBUS_Alt_L, IBUS_SHIFT_MASK) &&
                  !release_shift(IBUS_Shift_L) && seen.committed.empty() && seen.input_enabled,
              "Shift chord selected a row or switched mode");
      for (guint sym : {IBUS_Shift_L, IBUS_Shift_R}) {
        const auto &expected = sym == IBUS_Shift_L ? second : third;
        require(!key(sym) && !key(sym, IBUS_SHIFT_MASK) && !release_shift(sym),
                "Shift candidate tap intercepted the modifier stroke");
        require(seen.committed == expected && seen.input_enabled,
                "Shift candidate tap did not commit its visible slot");
        seen.committed.clear();
        if (sym == IBUS_Shift_L) compose();
      }
      invoke("Reset");
      require(!key(IBUS_Shift_L) && !release_shift(IBUS_Shift_L) && seen.input_enabled,
              "Shift candidate binding enabled language toggle");
      finish();
      std::cout << "IBus 左右 Shift 选词通过\n";
      return 0;
    }
    if (cantonese_reading) {
      const auto dictionaries = root / "language-dictionaries";
      std::filesystem::create_directory(dictionaries);
      std::string python = "python3";
      std::string fixture = MSIME_CANTONESE_DICTIONARY_FIXTURE;
      auto dictionary_directory = dictionaries.string();
      gchar *arguments[] = {python.data(), fixture.data(), dictionary_directory.data(), nullptr};
      gint status = 0;
      require(g_spawn_sync(nullptr, arguments, nullptr, G_SPAWN_SEARCH_PATH,
                           nullptr, nullptr, nullptr, nullptr, &status, nullptr) &&
                  WIFEXITED(status) && WEXITSTATUS(status) == 0,
              "测试粤拼词库写入失败");
      const auto socket = (root / "translation.sock").string();
      TranslationProviderFixture provider(socket);
      options["language_dictionaries"] = dictionaries.string();
      options["translation_provider_socket"] = socket;
      auto &preferences = options["preferences"];
      preferences["scheme"] = "cantonese";
      preferences.erase("cantonese_reading");
      preferences["candidate_translations"] = true;
      preferences["translation_target_language"] = "fr";
      preferences["candidate_english_gloss"] = false;
      preferences["mixed_input"]["emoji"] = false;
      std::ofstream(root / "preferences.json") << nlohmann::json{
          {"format_version", 1}, {"revision", 0}, {"preferences", preferences}}.dump();
      ibus_object_destroy(IBUS_OBJECT(engine));
      g_object_unref(engine);
      msime_ibus_configure(options.dump());
      engine = create_engine();
      seen = Observation{};
      invoke("FocusIn");
      require(wait_until([&] { return seen.cantonese_reading_sensitive; }),
              "IBus 菜单没有可用的粤拼读音开关");
      require(seen.cantonese_reading_visible && !seen.cantonese_reading_checked,
              "IBus 菜单应注册默认关闭的读音开关");
      if (gnome_cantonese)
        require(seen.registered_keys == std::vector<std::string>{
                    "InputMode", "DesktopTools/Settings",
#ifdef MSIME_HAS_QUANPIN_AUTOCORRECT_SETTINGS
                    "DesktopTools/QuanpinAutocorrect",
#endif
                    "CantoneseReading", "DesktopTools/Vocabulary"},
                "GNOME 紧凑菜单应把粤拼读音直接列在顶层");
      const auto compose = [&] {
        seen.candidates.clear();
        for (char c : std::string("neih")) require(key(c), "IBus 未接受粤拼按键");
      };
      const auto first_row = [&](const std::string &text) {
        return !seen.candidates.empty() && seen.candidates.front() == text;
      };
      compose();
      require(wait_until([&] { return first_row("你好"); }),
              "关闭粤拼读音时应显示原候选");
      const auto preedit = seen.preedit;
      invoke("Reset");
      invoke("PropertyActivate", g_variant_new("(su)", "CantoneseReading", PROP_STATE_CHECKED));
      require(wait_until([&] { return seen.cantonese_reading_checked && seen.cantonese_reading_sensitive; }),
              "打开粤拼读音后菜单没有更新勾选状态");
      std::ifstream saved(root / "preferences.json");
      require(nlohmann::json::parse(saved).at("preferences").value("cantonese_reading", false),
              "IBus 菜单没有保存粤拼读音偏好");
      compose();
      require(wait_until([&] { return first_row("你好(nei hou)"); }),
              "粤拼候选应同时显示原词和完整读音");
      require(seen.preedit == preedit, "粤拼读音改变了预编辑");
      require(key(IBUS_space) && seen.committed == "你好", "粤拼读音进入了上屏文字");
      invoke("PropertyActivate", g_variant_new("(su)", "Scheme/Quanpin", PROP_STATE_CHECKED));
      require(wait_until([&] {
        if (seen.cantonese_reading_sensitive) return false;
        if (gnome_cantonese) return !seen.cantonese_reading_visible;
        const auto quanpin = seen.scheme_entries.find("Scheme/Quanpin");
        return seen.scheme_sensitive && quanpin != seen.scheme_entries.end() && quanpin->second;
      }), "切入普通话方案后仍可切换粤拼读音");
      phrase();
      require(wait_until([&] { return first_row("你好 · synthetic gloss"); }),
              "已开启的粤拼读音影响了普通话候选");
      finish();
      return 0;
    }
    if (argc == 3 && std::string(argv[2]) == "--add-word-hotkey") {
      // 选中文字造词（#11949）：快捷键走真实 IBus 入口，把状态目录和方案经参数、选区经 MSIME_ADD_WORD_TEXT 交给添加词条窗口。PATH 最前面放一个只记录参数的假窗口程序，样例文字都是合成的。
      const auto bin = root / "bin";
      std::filesystem::create_directory(bin);
      const auto marker = root / "add-word-launches.log";
      const auto program = bin / (MSIME_EDITION_PACKAGE "-add-word");
      std::ofstream(program) << "#!/bin/sh\nprintf '%s|' \"$@\" >> \"" << marker.string()
                             << "\"\nif [ \"${MSIME_ADD_WORD_TEXT+set}\" = set ]; then printf 'text=%s|' \"$MSIME_ADD_WORD_TEXT\" >> \""
                             << marker.string() << "\"; fi\nprintf '\\n' >> \"" << marker.string() << "\"\n";
      std::filesystem::permissions(program,
                                   std::filesystem::perms::owner_read | std::filesystem::perms::owner_write |
                                       std::filesystem::perms::owner_exec,
                                   std::filesystem::perm_options::replace);
      const char *search = g_getenv("PATH");
      g_unsetenv("MSIME_ADD_WORD_TEXT");
      g_setenv("PATH", (bin.string() + ":" + (search && *search ? search : "/usr/bin:/bin")).c_str(), TRUE);
      ibus_object_destroy(IBUS_OBJECT(engine));
      g_object_unref(engine);
      auto add_word_options = options;
      add_word_options["preferences"]["scheme"] = "quanpin";
      add_word_options["preferences"]["default_ime_mode"] = "chinese";
      add_word_options["preferences"]["keybindings"]["add_selected_word"] = "Ctrl+Alt+F7";
      // 有 preferences_directory 时引擎每秒重读一次偏好存储，并以存储为准（reload_preferences）。夹具开头存进去的是主用例的偏好，里面没有这个快捷键：只改内存里的选项，第一次重读就把快捷键换回未绑定，之后的按键漏给应用。重读落在哪两次按键之间取决于 runner 的快慢，测试因此时过时不过。把这里的偏好也存进去，什么时候重读都读到同一份。
      const std::filesystem::path store = add_word_options.at("preferences_directory").get<std::string>();
      std::ofstream(store / "next.json") << nlohmann::json{
          {"format_version", 1}, {"revision", 1}, {"preferences", add_word_options.at("preferences")}}.dump();
      std::filesystem::rename(store / "next.json", store / "preferences.json");
      msime_ibus_configure(add_word_options.dump());
      engine = create_engine();
      seen = Observation{};
      invoke("FocusIn");
      // 假窗口程序分三次追加参数、文字和换行，只数已经写到换行的行：半行也算一次的话，wait_until 会在文字写进去之前就拿最后一行去比。
      const auto launches = [&] {
        std::vector<std::string> lines;
        std::ifstream input(marker);
        const std::string content{std::istreambuf_iterator<char>(input), std::istreambuf_iterator<char>()};
        for (std::size_t start = 0, end; (end = content.find('\n', start)) != std::string::npos; start = end + 1)
          lines.push_back(content.substr(start, end - start));
        return lines;
      };
      const auto expected = "--state-root|" + add_word_options.at("preferences_directory").get<std::string>() + "|";
      const auto select = [&](const char *value, guint cursor, guint anchor) {
        auto text = ibus_text_new_from_string(value);
        g_object_ref_sink(text);
        invoke("SetSurroundingText", g_variant_new("(vuu)", ibus_serializable_serialize(IBUS_SERIALIZABLE(text)),
                                                   cursor, anchor));
        g_object_unref(text);
      };
      const guint chord = IBUS_CONTROL_MASK | IBUS_MOD1_MASK;
      const auto press = [&](const std::string &arguments, const char *message) {
        const auto before = launches().size();
        require(key(IBUS_F7, chord), message);
        require(key(IBUS_F7, chord), "add word shortcut repeat leaked to the application");
        require(key(IBUS_F7, IBUS_RELEASE_MASK), "add word shortcut release leaked to the application");
        require(wait_until([&] { return launches().size() == before + 1; }) &&
                    launches().back() == expected + arguments,
                message);
      };
      require(!key(IBUS_F7, chord | IBUS_SHIFT_MASK), "add word shortcut accepted extra Shift");
      press("--scheme|quanpin|", "no surrounding text did not leave the selection to PRIMARY");
      select("甲乙丙丁", 1, 3);
      press("--scheme|quanpin|text=乙丙|", "selected text was not passed to the window");
      select("甲乙丙丁", 3, 1);
      press("--scheme|quanpin|text=乙丙|", "selection with the anchor after the cursor was not passed");
      select("甲乙", 2, 2);
      press("--scheme|quanpin|", "a collapsed selection did not leave the selection to PRIMARY");
      // 组字中快捷键交给组字，不打开窗口。
      const auto before = launches().size();
      require(key(IBUS_n), "composition key was not consumed");
      key(IBUS_F7, chord);
      key(IBUS_F7, IBUS_RELEASE_MASK);
      g_usleep(300000);
      require(launches().size() == before, "add word shortcut opened the window while composing");
      key(IBUS_Escape);
      invoke("FocusOut");
      finish();
      std::cout << "IBus 选中文字造词快捷键、选区、方案与组字中放行通过\n";
      return 0;
    }
    if (argc == 3 && std::string(argv[2]) == "--voice-hotkey") {
      // 专项直接建立语音上下文；完整验收的候选面板断言仍由原入口执行。
      ibus_object_destroy(IBUS_OBJECT(engine));
      g_object_unref(engine);
      auto voice_options = options;
      voice_options.erase("preferences_directory");
      voice_options["preferences"]["ime_mode_scope"] = "app";
      voice_options["preferences"]["default_ime_mode"] = "english";
      voice_options["preferences"]["keybindings"]["toggle_voice_input"] = "Ctrl+Alt+F8";
      msime_ibus_configure(voice_options.dump());
      engine = create_engine();
      seen = Observation{};
      invoke("FocusIn");
      check_custom_voice_hotkey();
      invoke("FocusOut");
      finish();
      std::cout << "IBus 自定义语音切换、修饰键、重复、松键与合成结果上屏通过\n";
      return 0;
    }
    if (argc == 3 && std::string(argv[2]) == "--cloud-clipboard-hotkey") {
      // #11677：打开云剪贴板的快捷键走真实 IBus 入口，面板由替身启动器记下路由；英文态同样生效，密码框里交给应用。
      ibus_object_destroy(IBUS_OBJECT(engine));
      g_object_unref(engine);
      const auto panel_marker = root / "cloud-clipboard-launches.log";
      const auto panel_launcher = root / "cloud-clipboard-launcher";
      std::ofstream(panel_launcher)
          << "#!/bin/sh\ncase \"$1\" in --route=*) route=${1#--route=} ;; *) route=\"unexpected: $*\" ;; esac\nprintf '%s\\n' \"$route\" >> \""
          << panel_marker.string() << "\"\n";
      std::filesystem::permissions(panel_launcher,
                                   std::filesystem::perms::owner_read |
                                       std::filesystem::perms::owner_write |
                                       std::filesystem::perms::owner_exec,
                                   std::filesystem::perm_options::replace);
      g_setenv("MSIME_CLIENT_SETTINGS_COMMAND", panel_launcher.c_str(), TRUE);
      const auto routes = [&] {
        std::vector<std::string> found;
        std::ifstream input(panel_marker);
        for (std::string route; std::getline(input, route);) found.push_back(std::move(route));
        return found;
      };
      const auto settle = [&] {
        g_usleep(200000);
        while (g_main_context_iteration(nullptr, FALSE)) {}
      };
      auto clipboard_options = options;
      clipboard_options.erase("preferences_directory");
      clipboard_options["preferences"]["ime_mode_scope"] = "app";
      clipboard_options["preferences"]["default_ime_mode"] = "english";
      clipboard_options["preferences"]["keybindings"]["open_cloud_clipboard"] = "Ctrl+Alt+KeyV";
      msime_ibus_configure(clipboard_options.dump());
      engine = create_engine();
      seen = Observation{};
      invoke("FocusIn");
      const guint chord = IBUS_CONTROL_MASK | IBUS_MOD1_MASK;
      require(!key(IBUS_v, chord | IBUS_SHIFT_MASK), "cloud clipboard shortcut accepted extra Shift");
      require(!key(IBUS_v, IBUS_CONTROL_MASK), "cloud clipboard shortcut accepted a missing Alt");
      require(key(IBUS_v, chord), "cloud clipboard shortcut was not consumed");
      require(wait_until([&] { return routes().size() == 1; }) && routes().front() == "cloud-clipboard",
              "cloud clipboard shortcut did not launch the cloud clipboard panel");
      require(key(IBUS_v, chord), "cloud clipboard repeat was not consumed");
      require(key(IBUS_v, chord | IBUS_RELEASE_MASK), "cloud clipboard release was not consumed");
      settle();
      require(routes().size() == 1, "cloud clipboard repeat launched the panel again");
      require(key(IBUS_v, chord) && key(IBUS_v, chord | IBUS_RELEASE_MASK),
              "a fresh cloud clipboard stroke was not consumed");
      require(wait_until([&] { return routes().size() == 2; }), "a fresh stroke did not launch the panel");
      invoke("Set", g_variant_new("(ssv)", "org.freedesktop.IBus.Engine", "ContentType",
                                  g_variant_new("(uu)", IBUS_INPUT_PURPOSE_PASSWORD, 0)));
      require(!key(IBUS_v, chord), "cloud clipboard shortcut was taken in a password field");
      key(IBUS_v, chord | IBUS_RELEASE_MASK);
      settle();
      require(routes().size() == 2, "cloud clipboard panel launched from a password field");
      invoke("FocusOut");
      // 中文态正在输入时，和 macOS 一样先把组字上屏，再打开面板。
      ibus_object_destroy(IBUS_OBJECT(engine));
      g_object_unref(engine);
      clipboard_options["preferences"]["default_ime_mode"] = "chinese";
      msime_ibus_configure(clipboard_options.dump());
      engine = create_engine();
      seen = Observation{};
      invoke("FocusIn");
      phrase();
      require(wait_until([&] { return !seen.preedit.empty(); }), "the phrase did not compose before the shortcut");
      require(key(IBUS_v, chord) && key(IBUS_v, chord | IBUS_RELEASE_MASK),
              "cloud clipboard shortcut was not consumed while composing");
      require(wait_until([&] { return !seen.committed.empty() && seen.preedit.empty(); }),
              "cloud clipboard shortcut did not commit the composition first");
      require(wait_until([&] { return routes().size() == 3; }), "cloud clipboard shortcut did not open the panel while composing");
      invoke("FocusOut");
      g_unsetenv("MSIME_CLIENT_SETTINGS_COMMAND");
      finish();
      std::cout << "IBus 打开云剪贴板快捷键、修饰键、重复、松键、密码框与先上屏组字通过\n";
      return 0;
    }
#if IBUS_CHECK_VERSION(1, 5, 27)
    // 全局引擎下没有输入框获得焦点时，IBus 让自己的 "fake" 上下文获得焦点，这时没有可以显示模式的输入框。信号按顺序到达，所以只有 fake 焦点没显示提示时，下面输入框的提示才是第一次。
    invoke("FocusInId", g_variant_new("(ss)", "/org/freedesktop/IBus/InputContext_1", "fake"));
    invoke("FocusOut");
#endif
    invoke("FocusIn");
    // #2589: a new focus shows the current mode the way a switch does, then the hint goes away by itself. The replay IBus sends while it names the client is the same focus and must not show it again.
    require(wait_until([&] { return seen.auxiliary == "中" && seen.auxiliary_visible; }),
            "Focus did not show the input mode");
    require(seen.auxiliary_shows == 1, "Focusing IBus's fake context showed the input mode");
    require(wait_until([&] { return !seen.auxiliary_visible; }), "Focus mode hint did not hide");
    invoke("FocusIn");
    require(!wait_until([&] { return seen.auxiliary_visible; }) || seen.auxiliary != "中",
            "A repeated focus showed the input mode again");
    // GNOME Shell 以外，IBus 宿主告诉设置页它的面板只接收字体和颜色（candidate-panel.json 的 ibus_panel），设置页据此说明圆角和皮肤的装饰图不生效。目录名随安装版本，所以按文件名找。
    const auto panel_status = [&] {
      std::error_code error;
      for (const auto &entry : std::filesystem::recursive_directory_iterator(runtime, error))
        if (entry.path().filename() == "candidate-panel.json") {
          std::ifstream in(entry.path(), std::ios::binary);
          return std::string(std::istreambuf_iterator<char>(in), {});
        }
      return std::string{};
    };
    require(wait_until([&] { return panel_status() == "{\"host\":\"ibus\",\"limit\":\"ibus_panel\"}\n"; }),
            ("IBus 宿主没有在候选面板状态里报告 ibus_panel：[" + panel_status() + "]").c_str());
    if (argc == 3 && std::string(argv[2]) == "--helpcode-trigger") {
      for (const auto *scheme : {"Scheme/Quanpin", "Scheme/Shuangpin"}) {
        invoke("PropertyActivate", g_variant_new("(su)", scheme, PROP_STATE_CHECKED));
        const char trigger = std::string(scheme) == "Scheme/Quanpin" ? '/' : ';';
        require(key('n') && key('i') && key(trigger), "辅助码前导键未被 IBus 接收");
        // 前导键不进按键原文、不上屏，但行内原始按键样式把它插回组字末尾显示（#10731）。
        require(seen.preedit == std::string("ni") + trigger && seen.committed.empty(),
                ("前导键应显示在行内组字末尾，且不上屏：" + nlohmann::json{{"preedit", seen.preedit},
                    {"committed", seen.committed}, {"scheme", scheme}}.dump()).c_str());
        require(key('f') && key('r'), "辅助码字母未被 IBus 接收");
        require(seen.preedit == (trigger == ';' ? "nifR" : "niFR") && seen.lookup_visible && !seen.candidates.empty() && seen.candidates.front() == "拟",
                "IBus 的前导键没有触发双辅助码筛选");
        const bool committed = key(IBUS_space);
        require(committed && seen.committed == "拟",
                ("IBus 辅助码候选没有正确上屏：" + nlohmann::json{{"preedit", seen.preedit},
                    {"committed", seen.committed}, {"candidates", seen.candidates}, {"scheme", scheme}}.dump()).c_str());
        seen.committed.clear();
        require(key('n') && key('i') && seen.preedit == "ni", "选词后前导状态未结束");
        require(key(trigger) && key(IBUS_BackSpace) && seen.preedit == "ni",
                "没有输入码时退格不应删除拼音");
        key(IBUS_Escape);
        if (trigger == ';') {
          require(key('n') && key(';') && seen.preedit == "n;" && seen.committed.empty(),
                  "微软双拼半音节的分号韵母被前导键抢走");
          key(IBUS_Escape);
        }
      }
      finish();
      std::cout << "IBus 全拼、双拼辅助码前导键、筛选、上屏和退格通过\n";
      return 0;
    }
    if (argc == 3 && std::string(argv[2]) == "--online-socket-switch") {
      const auto socket = (root / "online.sock").string();
      TranslationProviderFixture provider(socket);
      provider.return_online_candidate = true;
      auto online = options;
      online.erase("preferences_directory");
      online["online_provider_socket"] = socket;
      online["preferences"]["cloud_candidates"] = true;
      online["preferences"]["candidate_translations"] = false;
      online["preferences"]["ai_assistant"]["enabled"] = false;
      ibus_object_destroy(IBUS_OBJECT(engine));
      g_object_unref(engine);
      msime_ibus_configure(online.dump());
      engine = create_engine();
      seen = Observation{};
      invoke("FocusIn");
      phrase();
      const auto has_old_candidate = [&] {
        return std::find(seen.candidates.begin(), seen.candidates.end(), "云端测试 ☁️") !=
               seen.candidates.end();
      };
      require(wait_until(has_old_candidate), "Synthetic online candidate did not appear");
      online["online_provider_socket"] = (root / "missing-online.sock").string();
      msime_ibus_configure(online.dump());
      require(wait_until([&] { return !has_old_candidate(); }),
              "Changing the online socket left the previous provider's cloud candidate visible");
      require(seen.preedit == "nihao", "Changing the online socket ended the active composition");
      finish();
      return 0;
    }
    if (argc == 3 && std::string(argv[2]) == "--empty-translation") {
      const auto socket = (root / "empty-translation.sock").string();
      TranslationProviderFixture provider(socket);
      auto translated = options;
      translated.erase("preferences_directory");
      translated["translation_provider_socket"] = socket;
      translated["preferences"]["translation_target_language"] = "fr";
      translated["preferences"]["candidate_translations"] = true;
      translated["preferences"]["candidate_english_gloss"] = false;
      ibus_object_destroy(IBUS_OBJECT(engine));
      g_object_unref(engine);
      msime_ibus_configure(translated.dump());
      engine = create_engine();
      seen = Observation{};
      invoke("FocusIn");
      phrase();
      const auto has_gloss = [&] {
        return !seen.candidates.empty() &&
               seen.candidates.front().find("synthetic gloss") != std::string::npos;
      };
      require(wait_until(has_gloss), "空回包测试先显示合成译文");
      provider.empty_translations = true;
      invoke("PropertyActivate", g_variant_new("(su)", "TranslateSentence", PROP_STATE_CHECKED));
      require(wait_until([&] { return provider.requests >= 2; }), "整句翻译请求应到达合成服务");
      const auto settled = g_get_monotonic_time() + G_USEC_PER_SEC;
      while (g_get_monotonic_time() < settled) {
        while (g_main_context_iteration(nullptr, FALSE)) {}
        g_usleep(1000);
      }
      require(has_gloss(), "IBus 异步空回包不能清掉当前候选释义");
      invoke("PropertyActivate", g_variant_new("(su)", "CandidateTranslations", PROP_STATE_UNCHECKED));
      require(!has_gloss(), "主动关闭翻译仍应清理当前候选释义");
      finish();
      return 0;
    }
    // 候选词翻译「仅当前高亮」（偏好缺键时就是它）：只为高亮的候选问 provider，译文只画在高亮行；高亮移到别的候选后单独为它问一次，移回问过的候选时直接画记下的译文，不再问 provider。
    if (argc == 3 && std::string(argv[2]) == "--translation-scope") {
      const auto socket = (root / "translation-scope.sock").string();
      TranslationProviderFixture provider(socket);
      auto translated = options;
      translated.erase("preferences_directory");
      translated["translation_provider_socket"] = socket;
      // 法语目标：随包的离线词典只有英文，译文只能来自合成服务；不开离线英文释义，没有 gloss_query。
      translated["preferences"]["translation_target_language"] = "fr";
      translated["preferences"]["candidate_translations"] = true;
      translated["preferences"]["candidate_english_gloss"] = false;
      translated["preferences"]["cloud_candidates"] = false;
      translated["preferences"]["ai_assistant"]["enabled"] = false;
      translated["preferences"].erase("candidate_translation_scope");
      // 资源夹具开了混排 Emoji，nihao 的第二个候选就成了 👋，而 Emoji 行不带译文（source_gets_no_gloss），高亮移过去也不会去问。这里要的是两个都能译的词。
      translated["preferences"]["mixed_input"]["emoji"] = false;
      ibus_object_destroy(IBUS_OBJECT(engine));
      g_object_unref(engine);
      msime_ibus_configure(translated.dump());
      engine = create_engine();
      seen = Observation{};
      invoke("FocusIn");
      phrase();
      const auto glossed = [&](size_t row) {
        return row < seen.candidates.size() &&
               seen.candidates[row].find("synthetic gloss") != std::string::npos;
      };
      require(wait_until([&] { return glossed(0); }), "高亮的第一个候选没有显示合成译文");
      require(seen.candidates.size() > 1 && !glossed(1), "非高亮的候选也画了译文");
      auto asked = provider.translation_requests();
      require(asked.size() == 1 && asked.front().size() == 1, "第一次请求不是只问高亮的那一个候选");
      const auto first = asked.front().front();
      require(key(IBUS_Down) && wait_until([&] { return seen.cursor == 1; }), "Down 没有把高亮移到第二个候选");
      if (!wait_until([&] { return glossed(1) && !glossed(0); })) {
        std::string observed;
        for (const auto &candidate : seen.candidates) observed += "[" + candidate + "]";
        std::string requested;
        for (const auto &request : provider.translation_requests()) {
          requested += "{";
          for (const auto &text : request) requested += "[" + text + "]";
          requested += "}";
        }
        require(false, ("高亮移走后译文没有跟着走: candidates=" + observed + " cursor=" + std::to_string(seen.cursor) +
                        " requests=" + requested)
                           .c_str());
      }
      asked = provider.translation_requests();
      require(asked.size() == 2 && asked.back().size() == 1 && asked.back().front() != first,
              "高亮移到第二个候选后没有只为它单独请求一次");
      require(key(IBUS_Up) && wait_until([&] { return seen.cursor == 0 && glossed(0) && !glossed(1); }),
              "移回第一个候选时没有直接画出记下的译文");
      // 等过 500 ms 的停顿：移回问过的候选不再问 provider。
      const auto settled = g_get_monotonic_time() + 2 * G_USEC_PER_SEC;
      while (g_get_monotonic_time() < settled) {
        while (g_main_context_iteration(nullptr, FALSE)) {}
        g_usleep(1000);
      }
      require(provider.translation_requests().size() == 2 && glossed(0) && !glossed(1),
              "移回问过的候选又问了一次 provider");
      finish();
      return 0;
    }
    // 多义译文临时页上的点选。IBus 的点击只带槽位号，宿主要按面板上实际显示的那一页去解释它。默认模式的流程停在更前面一处与此无关的失败上，到不了这里，所以单独成一个模式。
    // 上屏后联想（#9433）：和普通候选一样，点选、数字键选本页对应的一行、空格选高亮的首行；越过本页的数字、回车和标点照常输入，标点仍是中文标点，逗号句号不翻页；Esc 收起；上屏之后紧跟着的 Reset 回声不收起，之后的 Reset 收起。
    if (argc == 3 && std::string(argv[2]) == "--prediction") {
      auto predicting = options;
      predicting.erase("preferences_directory");
      predicting["preferences"]["next_word_prediction"] = true;
      predicting["preferences"]["candidate_page_size"] = 5;
      ibus_object_destroy(IBUS_OBJECT(engine));
      g_object_unref(engine);
      msime_ibus_configure(predicting.dump());
      engine = create_engine();
      seen = Observation{};
      invoke("FocusIn");
      // 打 zhong，点选「中」，等联想出来。返回面板上的这一页联想。
      const auto suggest = [&] {
        for (char c : std::string("zhong"))
          require(key(c), "拼音按键没有被处理");
        const int slot = page_to("中");
        require(slot >= 0, "候选里没有「中」");
        const auto before = seen.committed;
        invoke("CandidateClicked", g_variant_new("(uuu)", static_cast<guint>(slot), 1, 0));
        require(seen.committed == before + "中", ("点选没有上屏「中」：committed=[" + seen.committed + "]").c_str());
        require(wait_until([&] { return seen.lookup_visible && seen.candidates.size() >= 2; }),
                "上屏「中」之后没有显示至少两行联想");
        require(seen.preedit.empty(), "联想不应有预编辑");
        return seen.candidates;
      };
      const auto dismissed = [&](const char *what) {
        settle_lookup();
        require(!seen.lookup_visible, (std::string(what) + "之后联想还在").c_str());
      };
      // 上屏之后紧跟着的 Reset 是客户端对这次上屏的回声，联想留着；窗口过了之后的 Reset 是光标移动，收起。
      suggest();
      invoke("Reset");
      require(seen.lookup_visible, "上屏之后紧跟着的 Reset 收起了联想");
      g_usleep((msime::linux_host::PredictionResetEcho::kWindowMs + 100) * 1000);
      invoke("Reset");
      dismissed("光标移动的 Reset");
      // 数字键选本页对应的一行（数字行和小键盘一样），空格选高亮的首行；上屏的是这一行，接着给出下一组联想。
      for (const auto &[pick, row] : {std::pair<guint, size_t>{'1', 0}, std::pair<guint, size_t>{IBUS_KP_2, 1},
                                      std::pair<guint, size_t>{IBUS_space, 0}}) {
        const auto page = suggest();
        const auto before = seen.committed;
        require(key(pick), "联想时选词键没有被处理");
        require(seen.committed == before + page.at(row),
                ("联想时选词键没有上屏对应的一行：row=[" + page.at(row) + "] committed=[" + seen.committed + "]").c_str());
      }
      // 越过本页行数的数字不选词：收起联想，交给应用照常输入。
      {
        const auto page = suggest();
        require(page.size() < 9, "联想一页不该有九行");
        const auto before = seen.committed;
        require(!key('9'), "越过本页的数字应交给应用");
        require(seen.committed == before, ("越过本页的数字选了联想：committed=[" + seen.committed + "]").c_str());
        dismissed("越过本页的数字");
      }
      suggest();
      auto before = seen.committed;
      require(!key(IBUS_Return), "联想时回车应交给应用");
      require(seen.committed == before, "联想时回车上屏了联想");
      dismissed("回车");
      // 逗号和句号原本是翻页键（comma_period 默认开）：联想时它们照常走中文标点，不能变成半角符号交给应用，也不能翻页。
      for (const auto &[mark, chinese] : {std::pair<guint, std::string>{IBUS_comma, "，"},
                                          std::pair<guint, std::string>{IBUS_period, "。"}}) {
        suggest();
        before = seen.committed;
        require(key(mark), "联想时标点没有走中文标点");
        require(seen.committed == before + chinese,
                ("联想时标点没有上屏中文标点：committed=[" + seen.committed + "]").c_str());
        dismissed("标点");
      }
      suggest();
      before = seen.committed;
      require(key(IBUS_Escape), "联想时 Esc 应被输入法吃掉");
      require(seen.committed == before, "Esc 上屏了联想");
      dismissed("Esc");
      // 按住退格：联想不算组字，每一次重复都交给应用删字，不会在第一下之后被吞掉。
      suggest();
      require(!key(IBUS_BackSpace) && !key(IBUS_BackSpace), "联想时按住退格被输入法吞掉了");
      dismissed("退格");
      // 点选联想上屏它，接着给出下一组联想。
      const auto page = suggest();
      before = seen.committed;
      invoke("CandidateClicked", g_variant_new("(uuu)", 1, 1, 0));
      require(seen.committed == before + page.at(1),
              ("点选联想没有上屏被点的那一行：row=[" + page.at(1) + "] committed=[" + seen.committed + "]").c_str());
      require(seen.preedit.empty(), "点选联想之后不应有预编辑");
      std::cout << "IBus 上屏后联想按键与点选回归通过\n";
      finish();
      return 0;
    }
    if (argc == 3 && std::string(argv[2]) == "--stale-candidate-click") {
      const auto socket = (root / "stale-candidate-click.sock").string();
      TranslationProviderFixture provider(socket);
      provider.multi_sense = true;
      const auto open_senses = [&](size_t page_size) {
        auto translated = options;
        translated.erase("preferences_directory");
        translated["translation_provider_socket"] = socket;
        translated["preferences"]["candidate_translations"] = true;
        translated["preferences"]["candidate_page_size"] = page_size;
        // 与默认模式的多义用例同理：英文目标会被随包的离线词典以单义抢答，换成别的语言才走到合成服务。
        translated["preferences"]["translation_target_language"] = "ja";
        ibus_object_destroy(IBUS_OBJECT(engine));
        g_object_unref(engine);
        msime_ibus_configure(translated.dump());
        engine = create_engine();
        seen = Observation{};
        invoke("FocusIn");
        phrase();
        require(wait_until([&] {
                  return !seen.candidates.empty() &&
                         seen.candidates.front().find("first sense") != std::string::npos;
                }),
                "多义译文没有显示在候选上");
        seen.committed.clear();
        auto opened = call(client, destination, "ProcessKeyEvent",
                           g_variant_new("(uuu)", IBUS_Return, 0, IBUS_CONTROL_MASK));
        g_variant_unref(opened);
      };
      // 第二页译文上的点选按渲染时记下的全局序号选，选中的是面板上被点的那一条。
      open_senses(1);
      require(seen.candidates == std::vector<std::string>{"first sense"},
              "Ctrl+Enter 没有打开每页一条的译文页");
      require(key(IBUS_Page_Down) && seen.candidates == std::vector<std::string>{"second sense"},
              "Page Down 没有翻到第二页译文");
      invoke("CandidateClicked", g_variant_new("(uuu)", 0, 1, 0));
      require(seen.committed == "second sense",
              ("第二页译文的点选没有上屏被点的那一条：committed=[" + seen.committed + "]").c_str());
      // 译文页开着时别的视图换掉了它。这里是菜单改每页候选数：组字中页长要等组字结束才变，但宿主照样换上会话当前的视图并画出来；异步到达的译文、云候选和偏好更新同样会换掉 s.view。面板上显示的已经是普通候选，点选和数字键都要作用于它们，而不是按一页已经不在的译文去选。
      for (const bool click : {true, false}) {
        open_senses(2);
        require(seen.candidates == std::vector<std::string>{"first sense", "second sense"},
                "Ctrl+Enter 没有打开译文页");
        invoke("PropertyActivate", g_variant_new("(su)", "CandidatePageSize/3", PROP_STATE_CHECKED));
        require(!seen.candidates.empty() && seen.candidates.front() != "first sense",
                "菜单改每页候选数没有换掉译文页");
        const auto shown = seen.candidates.front();
        if (click)
          invoke("CandidateClicked", g_variant_new("(uuu)", 0, 1, 0));
        else
          require(key('1'), "数字键 1 没有被处理");
        require(!seen.committed.empty() && seen.committed.find("sense") == std::string::npos &&
                    shown.rfind(seen.committed, 0) == 0,
                (std::string(click ? "点选" : "数字键") +
                 "上屏的不是面板上显示的第一个候选：shown=[" + shown + "] committed=[" +
                 seen.committed + "]")
                    .c_str());
      }
      // 普通候选页走同一道快照栅栏：第二页的点选按快照里的全局序号选；Reset 清掉快照之后，点选和滚轮什么都不做。默认模式里有同样的用例，但它在这之前就停下了。
      auto plain = options;
      plain.erase("preferences_directory");
      ibus_object_destroy(IBUS_OBJECT(engine));
      g_object_unref(engine);
      msime_ibus_configure(plain.dump());
      engine = create_engine();
      seen = Observation{};
      invoke("FocusIn");
      phrase();
      const auto first_page = seen.candidates;
      require(key(IBUS_Page_Down) && !seen.candidates.empty() && seen.candidates != first_page,
              "Page Down 没有翻到第二页候选");
      const auto second_page_first = seen.candidates.front();
      invoke("CandidateClicked", g_variant_new("(uuu)", 0, 1, 0));
      require(!seen.committed.empty() && second_page_first.rfind(seen.committed, 0) == 0,
              ("第二页的点选没有按全局序号选：shown=[" + second_page_first + "] committed=[" +
               seen.committed + "]")
                  .c_str());
      phrase();
      invoke("Reset");
      const auto committed_before_reset_click = seen.committed;
      invoke("CandidateClicked", g_variant_new("(uuu)", 0, 1, 0));
      invoke("CandidateClicked", g_variant_new("(uuu)", 0, 4, 0));
      settle_lookup();
      require(seen.committed == committed_before_reset_click && !seen.lookup_visible,
              "Reset 之后的点选或滚轮动了已经清掉的快照");
      finish();
      return 0;
    }
    if (argc == 3 && std::string(argv[2]) == "--ctrl-space") {
      // 初始英文模式不创建 Engine 会话，正是系统 Compose 需要覆盖的空 view 生命周期。
      auto english_options = options;
      english_options["preferences"]["default_ime_mode"] = "english";
      ibus_object_destroy(IBUS_OBJECT(engine));
      g_object_unref(engine);
      msime_ibus_configure(english_options.dump());
      engine = create_engine();
      seen = Observation{};
      invoke("FocusIn");
      require(wait_until([&] { return !seen.input_enabled; }), "English default mode fixture failed");
      require(key(XKB_KEY_dead_circumflex), "Compose dead key was not consumed in initial English mode");
      require(key(XKB_KEY_e), "Compose completion was not consumed in initial English mode");
      require(seen.committed == "ê", "Initial English Compose did not commit its composed text");
      ibus_object_destroy(IBUS_OBJECT(engine));
      g_object_unref(engine);
      msime_ibus_configure(options.dump());
      engine = create_engine();
      seen = Observation{};
      invoke("FocusIn");
      const auto chord = [&] {
        const bool pressed = key(IBUS_space, IBUS_CONTROL_MASK);
        require(key(IBUS_space, IBUS_CONTROL_MASK | IBUS_RELEASE_MASK) == pressed,
                "Ctrl+Space press and release have different ownership");
        return pressed;
      };
      require(chord() && !seen.input_enabled && chord() && seen.input_enabled,
              "Default Ctrl+Space does not switch in both directions");
      const auto set_binding = [&](bool enabled) {
        nlohmann::json snapshot;
        std::ifstream(root / "preferences.json") >> snapshot;
        snapshot["revision"] = snapshot.at("revision").get<uint64_t>() + 1;
        snapshot["preferences"]["keybindings"]["switch_language_ctrl_space"] = enabled;
        std::ofstream(root / "next.json") << snapshot.dump();
        std::filesystem::rename(root / "next.json", root / "preferences.json");
      };
      set_binding(false);
      require(wait_until([&] {
                if (!chord()) return true;
                chord();
                return false;
              }), "Disabled Ctrl+Space did not hot-reload");
      for (guint mode : {guint(PROP_STATE_CHECKED), guint(PROP_STATE_UNCHECKED)}) {
        invoke("PropertyActivate", g_variant_new("(su)", "InputMode", mode));
        const bool before = seen.input_enabled;
        for (int repeat = 0; repeat < 3; ++repeat)
          require(!key(IBUS_space, IBUS_CONTROL_MASK) && seen.input_enabled == before,
                  "Disabled Ctrl+Space press was intercepted or switched mode");
        require(!key(IBUS_space, IBUS_CONTROL_MASK | IBUS_RELEASE_MASK),
                "Disabled Ctrl+Space release was intercepted");
      }
      invoke("PropertyActivate", g_variant_new("(su)", "InputMode", PROP_STATE_CHECKED));
      phrase();
      const auto committed = seen.committed;
      require(!chord() && seen.preedit == "nihao" && seen.committed == committed,
              "Disabled Ctrl+Space changed the active composition");
      invoke("Reset");
      set_binding(true);
      require(wait_until([&] { return chord(); }), "Enabled Ctrl+Space did not hot-reload");
      invoke("PropertyActivate", g_variant_new("(su)", "InputMode", PROP_STATE_CHECKED));
      for (int repeat = 0; repeat < 3; ++repeat)
        require(key(IBUS_space, IBUS_CONTROL_MASK) && !seen.input_enabled,
                "Held Ctrl+Space toggled more than once");
      require(key(IBUS_space, IBUS_RELEASE_MASK) && !seen.input_enabled,
              "Consumed Ctrl+Space release escaped after Ctrl was released");
      require(chord() && seen.input_enabled, "Ctrl+Space did not restore Chinese mode");
      invoke("Disable");
      finish();
      std::cout << "IBus Ctrl+Space defaults, passthrough, hot-reload and repeat passed\n";
      return 0;
    }
    // 单按 Caps Lock 切换中英文，从真实的 process_key 驱动。撤回大写锁定换成测试的实现：数撤回了几次，也能让它失败，不碰 X 服务器。按下事件带按下前的锁定状态，松开事件带按下后的。
    if (argc == 3 && std::string(argv[2]) == "--caps-lock") {
      static int releases = 0;
      static bool release_works = true;
      msime::linux_host::replace_caps_lock_release_for_testing(+[] { return true; }, +[] {
        ++releases;
        return release_works;
      });
      msime_ibus_configure(options.dump());
      invoke("FocusIn");
      require(wait_until([&] { return seen.input_enabled; }), "Caps Lock test does not start in Chinese");
      // 大写锁定从关到开的一次按下和松开；松开本身永远不吃掉，和裸 Shift 一样。
      const auto tap = [&](guint extra = 0) {
        require(!key(IBUS_Caps_Lock, extra), "Caps Lock press was consumed");
        require(!key(IBUS_Caps_Lock, extra | IBUS_LOCK_MASK | IBUS_RELEASE_MASK), "Caps Lock release was consumed");
      };
      // 缺省关：轻点只是大写锁定，不撤回也不切换。
      tap();
      require(seen.input_enabled && releases == 0, "Caps Lock switched with the preference off");
      const auto set_binding = [&](bool enabled) {
        nlohmann::json snapshot;
        std::ifstream(root / "preferences.json") >> snapshot;
        snapshot["revision"] = snapshot.at("revision").get<uint64_t>() + 1;
        snapshot["preferences"]["keybindings"]["switch_language_caps_lock"] = enabled;
        std::ofstream(root / "next.json") << snapshot.dump();
        std::filesystem::rename(root / "next.json", root / "preferences.json");
      };
      set_binding(true);
      // wait_until 到点后还会再问一次，所以认定之后不再轻点。
      bool switched = false;
      require(wait_until([&] {
                if (!switched) {
                  tap();
                  switched = !seen.input_enabled;
                }
                return switched;
              }),
              "Enabling Caps Lock switching did not hot-reload");
      require(releases == 1, "a tap released Caps Lock other than once");
      // 英文透传时同样处理，切回中文。
      tap();
      require(seen.input_enabled && releases == 2, "a Caps Lock tap did not switch back from English passthrough");
      // 按住超过 300 毫秒是要大写锁定。
      require(!key(IBUS_Caps_Lock), "held Caps Lock press was consumed");
      g_usleep(350 * 1000);
      require(!key(IBUS_Caps_Lock, IBUS_LOCK_MASK | IBUS_RELEASE_MASK), "held Caps Lock release was consumed");
      require(seen.input_enabled && releases == 2, "a long Caps Lock press switched or released the lock");
      // 大写锁定开着时按 Caps Lock 是关掉它。
      require(!key(IBUS_Caps_Lock, IBUS_LOCK_MASK) && !key(IBUS_Caps_Lock, IBUS_RELEASE_MASK),
              "Caps Lock that turns the lock off was consumed");
      require(seen.input_enabled && releases == 2, "turning Caps Lock off switched");
      // 按着 Caps Lock 打字是在用大写锁定。
      require(!key(IBUS_Caps_Lock), "Caps Lock press before a letter was consumed");
      require(!key('A', IBUS_LOCK_MASK) && !key('A', IBUS_LOCK_MASK | IBUS_RELEASE_MASK),
              "a Caps Lock letter was composed");
      require(!key(IBUS_Caps_Lock, IBUS_LOCK_MASK | IBUS_RELEASE_MASK), "Caps Lock release after a letter was consumed");
      require(seen.input_enabled && releases == 2, "typing while Caps Lock was held switched");
      // 和修饰键一起按是组合键。
      tap(IBUS_SHIFT_MASK);
      require(seen.input_enabled && releases == 2, "Shift+Caps Lock switched");
      // 撤不回大写锁定就不切换。
      release_works = false;
      tap();
      require(seen.input_enabled && releases == 3, "a Caps Lock tap switched although the lock stayed on");
      release_works = true;
      // 组字中先上屏原文再切换，和裸 Shift 一样。
      const auto committed = seen.committed;
      require(key('n') && key('i') && seen.preedit == "ni", "Caps Lock composition test did not compose");
      tap();
      require(!seen.input_enabled && seen.committed == committed + "ni" && releases == 4,
              "a Caps Lock tap did not commit the reading before switching");
      tap();
      require(seen.input_enabled, "a Caps Lock tap did not switch back after the commit");
      set_binding(false);
      bool ignored = false;
      require(wait_until([&] {
                if (!ignored) {
                  const int before = releases;
                  tap();
                  ignored = releases == before;
                }
                return ignored;
              }),
              "Disabling Caps Lock switching did not hot-reload");
      // 「大写锁定时使用英文标点」：宿主把每个键带的锁定状态报告给会话，锁定时没有组字的标点交给应用，即英文标点。智能标点关掉，免得前文决定标点。
      // 上面探测热重载时，关掉之前的每次轻点都切换了一次中英文，停在哪个模式取决于重载前轻点了几次；下面的标点用例要从中文开始。
      if (!seen.input_enabled) {
        key(IBUS_Control_L, IBUS_CONTROL_MASK);
        key(IBUS_Control_L, IBUS_RELEASE_MASK);
      }
      require(wait_until([&] { return seen.input_enabled; }),
              "the Caps Lock punctuation case did not start in Chinese");
      require(seen.smart_punctuation_enabled, "the Caps Lock fixture did not start with smart punctuation on");
      {
        nlohmann::json snapshot;
        std::ifstream(root / "preferences.json") >> snapshot;
        snapshot["revision"] = snapshot.at("revision").get<uint64_t>() + 1;
        snapshot["preferences"]["caps_lock_ascii_punctuation"] = true;
        snapshot["preferences"]["smart_punctuation"] = false;
        std::ofstream(root / "next.json") << snapshot.dump();
        std::filesystem::rename(root / "next.json", root / "preferences.json");
      }
      // 宿主每秒读一次偏好存储，读到后在同一次处理里更新会话并重新发布属性。不按键，等「智能标点」属性变成关，确认这份偏好已经生效，不按固定时长等。
      require(wait_until([&] { return !seen.smart_punctuation_enabled; }),
              "Caps Lock punctuation preferences did not hot-reload");
      {
        const auto before = seen.committed;
        const bool consumed = key(',');
        require(consumed && seen.committed == before + "，",
                ("a comma without Caps Lock did not commit Chinese punctuation: consumed=" +
                 std::to_string(consumed) + " committed=[" + seen.committed.substr(std::min(before.size(), seen.committed.size())) +
                 "] input_enabled=" + std::to_string(seen.input_enabled) + " preedit=[" + seen.preedit + "] lookup=" +
                 std::to_string(seen.lookup_visible) + " punctuation=" + std::to_string(seen.punctuation_enabled))
                    .c_str());
        require(!key(',', IBUS_LOCK_MASK) && seen.committed == before + "，",
                "a comma under Caps Lock was not left to the application as English punctuation");
        require(key(',') && seen.committed == before + "，，",
                "releasing Caps Lock did not bring Chinese punctuation back");
      }
      invoke("Disable");
      finish();
      msime::linux_host::replace_caps_lock_release_for_testing(nullptr, nullptr);
      std::cout << "IBus Caps Lock tap, long press, chords, failed release, hot-reload and Caps Lock punctuation passed\n";
      return 0;
    }
    // 应用例外单独成一个入口，不排在默认流程后面，免得前面的用例失败时它跑不到。
    if (argc == 3 && std::string(argv[2]) == "--app-rules") {
#if IBUS_CHECK_VERSION(1, 5, 27)
      // 应用例外：GTK 输入法模块在客户端名里带程序名（gtk3-im:<程序名>）。焦点进入有规则的程序从规则的模式开始；手动切换后同一程序的另一个上下文仍是手动选的模式；换到别的程序再回来，规则重新生效；匿名客户端不套用。
      {
        auto ruled = options;
        ruled.erase("preferences_directory");
        ruled["preferences"]["ime_mode_scope"] = "app";
        ruled["preferences"]["default_ime_mode"] = "chinese";
        ruled["preferences"]["keybindings"]["switch_language_shift"] = true;
        ruled["preferences"]["app_input_mode_rules"] = {{"Synthetic-Ruled", "english"}};
        msime_ibus_configure(ruled.dump());
        invoke("FocusOut");
        ibus_object_destroy(IBUS_OBJECT(engine));
        g_object_unref(engine);
        engine = create_engine();
        seen = Observation{};
        // 停用清掉宿主的应用记忆、全局模式和应用例外的停留，从 default_ime_mode 开始。
        invoke("Disable");
        const auto composes = [&] {
          const bool consumed = key('n');
          if (consumed) {
            key(IBUS_Escape);
            key(IBUS_Escape, IBUS_RELEASE_MASK);
          }
          key('n', IBUS_RELEASE_MASK);
          return consumed;
        };
        invoke("FocusInId", g_variant_new("(ss)", "/app/msime/test/ruled", "gtk3-im:synthetic-ruled"));
        require(!composes(), "a ruled program did not start in its rule's English mode");
        require(!key(IBUS_Shift_L) && !key(IBUS_Shift_L, IBUS_RELEASE_MASK) && seen.input_enabled,
                "Shift did not switch the ruled program to Chinese");
        invoke("FocusInId", g_variant_new("(ss)", "/app/msime/test/ruled-2", "gtk3-im:synthetic-ruled"));
        require(composes(), "another context of the same program put the rule back over the user's switch");
        invoke("FocusInId", g_variant_new("(ss)", "/app/msime/test/other", "gtk3-im:synthetic-other"));
        require(composes(), "an unruled program did not start in the default Chinese mode");
        invoke("FocusInId", g_variant_new("(ss)", "/app/msime/test/ruled", "gtk3-im:synthetic-ruled"));
        require(!composes() && !seen.input_enabled, "coming back from another program did not apply the rule again");
        invoke("FocusInId", g_variant_new("(ss)", "/app/msime/test/qt", "QIBusInputContext"));
        require(composes(), "an anonymous Qt client took a rule");
        // 有客户端名、没有程序名的客户端是另一个程序，经过它再回来，手动切换过的程序重新套用规则；IBus 的 fake 上下文认不出离没离开，停留保持不变。
        invoke("FocusInId", g_variant_new("(ss)", "/app/msime/test/ruled", "gtk3-im:synthetic-ruled"));
        require(!key(IBUS_Shift_L) && !key(IBUS_Shift_L, IBUS_RELEASE_MASK) && seen.input_enabled,
                "Shift did not switch the ruled program to Chinese again");
        invoke("FocusInId", g_variant_new("(ss)", "/app/msime/test/fake", "fake"));
        invoke("FocusInId", g_variant_new("(ss)", "/app/msime/test/ruled", "gtk3-im:synthetic-ruled"));
        require(composes(), "IBus's fake context ended the stay");
        invoke("FocusInId", g_variant_new("(ss)", "/app/msime/test/qt", "QIBusInputContext"));
        invoke("FocusInId", g_variant_new("(ss)", "/app/msime/test/ruled", "gtk3-im:synthetic-ruled"));
        require(!composes() && !seen.input_enabled, "an anonymous Qt client did not end the stay");
        invoke("FocusOut");
        ibus_object_destroy(IBUS_OBJECT(engine));
        g_object_unref(engine);
        // 全局作用域：规则定下的模式不改全局状态，离开有规则的程序后别的程序仍是全局的中文；在有规则的程序里手动切换才改全局状态。
        auto global = ruled;
        global["preferences"]["ime_mode_scope"] = "global";
        msime_ibus_configure(global.dump());
        engine = create_engine();
        seen = Observation{};
        // 同样先停用，全局模式不受前面应用作用域那段的影响。
        invoke("Disable");
        invoke("FocusInId", g_variant_new("(ss)", "/app/msime/test/other", "gtk3-im:synthetic-other"));
        require(composes(), "an unruled program did not start in the global Chinese mode");
        invoke("FocusInId", g_variant_new("(ss)", "/app/msime/test/ruled", "gtk3-im:synthetic-ruled"));
        require(!composes() && !seen.input_enabled, "a ruled program did not start in its rule's mode under global scope");
        invoke("FocusInId", g_variant_new("(ss)", "/app/msime/test/other", "gtk3-im:synthetic-other"));
        require(composes() && seen.input_enabled, "a ruled program changed the global mode");
        invoke("FocusInId", g_variant_new("(ss)", "/app/msime/test/ruled", "gtk3-im:synthetic-ruled"));
        require(!composes(), "re-entering a ruled program under global scope did not apply the rule");
        require(!key(IBUS_Shift_L) && !key(IBUS_Shift_L, IBUS_RELEASE_MASK) && seen.input_enabled,
                "Shift did not switch the ruled program to Chinese under global scope");
        require(!key(IBUS_Shift_L) && !key(IBUS_Shift_L, IBUS_RELEASE_MASK) && !seen.input_enabled,
                "Shift did not switch the ruled program back to English under global scope");
        invoke("FocusInId", g_variant_new("(ss)", "/app/msime/test/other", "gtk3-im:synthetic-other"));
        require(!composes() && !seen.input_enabled,
                "a manual switch in a ruled program did not reach the global mode");
        invoke("FocusOut");
      }
      invoke("Disable");
      finish();
      std::cout << "IBus app input mode rules: start mode, manual switch yield, re-entry, anonymous clients and global scope passed\n";
      return 0;
#else
      // 1.5.27 以前的 IBus 没有 focus_in_id，宿主拿不到客户端名，规则在这里本来就不生效。
      finish();
      return 77;
#endif
    }
    // Ctrl+Shift+J 在中文方案和日语之间切换，从真实的 process_key 驱动：缺省关时交给应用；打开后中文方案去日语并把这个中文方案写进 last_chinese_scheme，再按回到它；一次按下只切换一次；英文模式和 Engine 的英文模式里交给应用。
    if (argc == 3 && std::string(argv[2]) == "--japanese-toggle") {
      msime_ibus_configure(options.dump());
      invoke("FocusIn");
      require(wait_until([&] { return seen.input_enabled; }), "Ctrl+Shift+J test does not start in Chinese");
      const guint chord_mask = IBUS_CONTROL_MASK | IBUS_SHIFT_MASK;
      // 一次按下和松开；松开的归属和按下一致。
      const auto chord = [&] {
        const bool pressed = key(IBUS_J, chord_mask);
        require(key(IBUS_j, chord_mask | IBUS_RELEASE_MASK) == pressed,
                "Ctrl+Shift+J press and release have different ownership");
        return pressed;
      };
      const auto stored = [&] {
        nlohmann::json snapshot;
        std::ifstream(root / "preferences.json") >> snapshot;
        return snapshot.at("preferences");
      };
      const auto stored_revision = [&] {
        try {
          nlohmann::json snapshot;
          std::ifstream(root / "preferences.json") >> snapshot;
          return snapshot.at("revision").get<uint64_t>();
        } catch (...) {
          return uint64_t{0};
        }
      };
      const auto stored_becomes = [&](const char *scheme, const char *last) {
        return wait_until([&] {
          try {
            const auto preferences = stored();
            return preferences.value("scheme", std::string("quanpin")) == scheme &&
                   preferences.value("last_chinese_scheme", std::string("quanpin")) == last;
          } catch (...) {
            return false;
          }
        });
      };
      const auto set_preferences = [&](bool enabled, const char *scheme, const char *last) {
        nlohmann::json snapshot;
        std::ifstream(root / "preferences.json") >> snapshot;
        snapshot["revision"] = snapshot.at("revision").get<uint64_t>() + 1;
        snapshot["preferences"]["keybindings"]["toggle_japanese_ctrl_shift_j"] = enabled;
        snapshot["preferences"]["scheme"] = scheme;
        snapshot["preferences"]["last_chinese_scheme"] = last;
        std::ofstream(root / "next.json") << snapshot.dump();
        std::filesystem::rename(root / "next.json", root / "preferences.json");
      };
      // 缺省关：组合键交给应用，方案不变。
      require(!chord() && stored().value("scheme", std::string("quanpin")) == "quanpin",
              "Ctrl+Shift+J was taken with the preference off");
      // 打开后从双拼出发；存储里记着的上一个中文方案故意是全拼，切走时要换成双拼。
      set_preferences(true, "shuangpin", "quanpin");
      bool switched = false;
      require(wait_until([&] {
                if (!switched) switched = chord();
                return switched;
              }),
              "Enabling Ctrl+Shift+J did not hot-reload");
      require(stored_becomes("japanese", "shuangpin"),
              "Ctrl+Shift+J did not switch shuangpin to Japanese and remember shuangpin");
      require(wait_until([&] { return seen.scheme_entries["Scheme/Japanese"]; }),
              "the scheme menu does not show Japanese after Ctrl+Shift+J");
      require(key('a') && wait_until([&] {
                return !seen.candidates.empty() && seen.candidates.front().find("あ") != std::string::npos;
              }),
              "Ctrl+Shift+J did not switch the Engine to Japanese");
      invoke("Reset");
      // 按住时的自动重复归这次按下，不再切换。
      require(key(IBUS_J, chord_mask), "Ctrl+Shift+J back to Chinese was not taken");
      for (int repeat = 0; repeat < 3; ++repeat)
        require(key(IBUS_J, chord_mask), "a held Ctrl+Shift+J repeat escaped");
      require(key(IBUS_j, chord_mask | IBUS_RELEASE_MASK), "the Ctrl+Shift+J release escaped");
      require(stored_becomes("shuangpin", "shuangpin"), "Ctrl+Shift+J did not return from Japanese to shuangpin");
      // 偏好轮询可能先于保存完成回调发布新方案，菜单恢复可操作后才接受下一次切换。
      const auto settled = [&] {
        try {
          const auto scheme = stored().value("scheme", std::string("quanpin"));
          return seen.scheme_sensitive &&
                 seen.scheme_entries[scheme == "japanese" ? "Scheme/Japanese" : "Scheme/Shuangpin"];
        } catch (...) {
          return false;
        }
      };
      const auto stored_scheme = [&] {
        try {
          return stored().value("scheme", std::string("quanpin"));
        } catch (...) {
          return std::string{};
        }
      };
      // 快速连按两下想切过去再切回来：第二下赶上第一次保存还没落盘时吃掉但不切换，落盘之后则照常切回；哪种情况都不能交给应用，否则浏览器会拿它开开发者工具。两种情况取决于保存线程的快慢，所以之后按存储实际的样子补按，回到双拼再往下测。
      require(wait_until(settled), "the store did not settle before the double press");
      const auto revision = stored_revision();
      require(chord(), "the first of two quick Ctrl+Shift+J presses was not taken");
      require(chord(), "the second of two quick Ctrl+Shift+J presses reached the application");
      require(wait_until([&] { return stored_revision() > revision && settled(); }),
              "the first of two quick Ctrl+Shift+J presses was not saved");
      for (int attempt = 0; attempt < 5 && !(stored_scheme() == "shuangpin" && settled()); ++attempt) {
        if (stored_scheme() == "japanese")
          require(chord(), "Ctrl+Shift+J back to shuangpin after the double press was not taken");
        wait_until([&] { return stored_scheme() == "shuangpin" && settled(); });
      }
      require(stored_becomes("shuangpin", "shuangpin"), "the double press did not end back on shuangpin");
      require(wait_until(settled), "the store did not settle before the blocked save");
      // 用偏好锁固定保存中状态，验证勾选和文件仍一致时也不能把禁用菜单当作完成。
      const auto blocked_revision = stored_revision();
      const int pending_scheme_lock = lock_test_preferences(root, "pending Japanese scheme");
      const bool first_taken = chord();
      const bool pending_observed = wait_until([&] { return !seen.scheme_sensitive; });
      const bool pending_settled = settled();
      const bool second_taken = chord();
      const auto pending_revision = stored_revision();
      flock(pending_scheme_lock, LOCK_UN);
      close(pending_scheme_lock);
      require(first_taken && second_taken, "a pending Japanese toggle reached the application");
      require(pending_observed && !pending_settled,
              "the disabled scheme menu was mistaken for a completed save");
      require(pending_revision == blocked_revision,
              "Japanese toggle changed preferences while their lock was held");
      require(stored_becomes("japanese", "shuangpin") && wait_until(settled),
              "the blocked Japanese toggle did not finish after unlocking");
      require(chord() && stored_becomes("shuangpin", "shuangpin") && wait_until(settled),
              "Japanese toggle did not return to shuangpin after the blocked save");
      // 英文模式交给应用。
      invoke("PropertyActivate", g_variant_new("(su)", "InputMode", PROP_STATE_UNCHECKED));
      require(wait_until([&] { return !seen.input_enabled; }), "English mode fixture failed");
      require(!chord() && stored_becomes("shuangpin", "shuangpin"), "Ctrl+Shift+J was taken in English mode");
      invoke("PropertyActivate", g_variant_new("(su)", "InputMode", PROP_STATE_CHECKED));
      require(wait_until([&] { return seen.input_enabled; }), "Chinese mode fixture failed");
      // Engine 自己的英文模式（Ctrl+Shift+E）里 IBus 仍是中文状态，这时同样交给应用。
      require(key(IBUS_E, chord_mask) && wait_until([&] { return seen.english_mode; }),
              "dedicated English fixture failed");
      key(IBUS_e, chord_mask | IBUS_RELEASE_MASK);
      require(!chord() && stored_becomes("shuangpin", "shuangpin"),
              "Ctrl+Shift+J was taken in the Engine's English mode");
      require(key(IBUS_E, chord_mask) && wait_until([&] { return !seen.english_mode; }),
              "leaving dedicated English failed");
      key(IBUS_e, chord_mask | IBUS_RELEASE_MASK);
      // 关掉后又交给应用。热重载之前按下的仍会切换，那次保存落盘、菜单跟上之后再按，直到不再被吃掉。赶上保存还没落盘的那一下被吃掉却不切换，等不到变化，所以每次只等一轮、按次数收尾。
      set_preferences(false, "shuangpin", "shuangpin");
      bool ignored = false;
      for (int attempt = 0; attempt < 10 && !ignored; ++attempt) {
        wait_until(settled);
        const auto before = stored_scheme();
        if (!chord())
          ignored = true;
        else
          wait_until([&] { return stored_scheme() != before && settled(); });
      }
      require(ignored, "Disabling Ctrl+Shift+J did not hot-reload");
      const auto last = stored();
      for (int repeat = 0; repeat < 3; ++repeat)
        require(!chord(), "a disabled Ctrl+Shift+J was taken");
      require(stored() == last, "a disabled Ctrl+Shift+J changed the scheme");
      invoke("Disable");
      finish();
      std::cout << "IBus Ctrl+Shift+J Japanese toggle, repeat, English modes and hot-reload passed\n";
      return 0;
    }
    // 日语方案的成对标点：`[` `{` 按日文表出「」/『』，宿主补另一半后才退光标；`<` 不在日文表里，全角回退只上屏 ＜，不能把光标退到它前面。
    if (argc == 3 && std::string(argv[2]) == "--japanese-paired") {
      auto japanese_options = options;
      japanese_options["preferences"]["scheme"] = "japanese";
      japanese_options["preferences"]["character_width"] = "fullwidth";
      ibus_object_destroy(IBUS_OBJECT(engine));
      g_object_unref(engine);
      msime_ibus_configure(japanese_options.dump());
      engine = create_engine();
      seen = Observation{};
      invoke("FocusIn");
      require(wait_until([&] { return seen.input_enabled; }), "Japanese paired test does not start enabled");
      const auto caret_pair = [&](guint keyval) {
        int press = 0;
        int release = 0;
        for (const auto &forwarded : seen.forwarded) {
          if (forwarded.keyval != keyval) continue;
          if ((forwarded.state & IBUS_RELEASE_MASK) != 0)
            ++release;
          else
            ++press;
        }
        return press == 1 && release == 1;
      };
      for (const auto &[keyval, expected] : {
               std::pair<guint, const char *>{'[', "「」"},
               std::pair<guint, const char *>{'{', "『』"}}) {
        invoke("Reset");
        seen.committed.clear();
        seen.forwarded.clear();
        require(key(keyval), "Japanese paired key was not consumed");
        require(wait_until([&] {
                  return seen.committed == expected && caret_pair(IBUS_Left);
                }),
                ("Japanese pair or caret mismatch: committed=[" + seen.committed + "]").c_str());
      }
      const auto editor_holds = [&](const char *value, guint cursor) {
        auto text = ibus_text_new_from_string(value);
        g_object_ref_sink(text);
        invoke("SetSurroundingText",
               g_variant_new("(vuu)", ibus_serializable_serialize(IBUS_SERIALIZABLE(text)),
                             cursor, cursor));
        g_object_unref(text);
      };
      for (const auto &[open_key, close_key] : {
               std::pair<guint, guint>{'[', ']'}, std::pair<guint, guint>{'{', '}'}}) {
        invoke("Reset");
        seen.committed.clear();
        seen.forwarded.clear();
        require(key(open_key) && wait_until([&] { return caret_pair(IBUS_Left); }),
                "Japanese pair was not inserted before the closing key");
        const auto committed_pair = seen.committed;
        // 宿主退光标后文档里是完整一对，光标夹在中间；跨过右半要先看到文档里的右半。
        editor_holds(committed_pair.c_str(), 1);
        seen.forwarded.clear();
        require(key(close_key) && wait_until([&] { return caret_pair(IBUS_Right); }),
                "Japanese closing key did not step over the paired mark");
        require(seen.committed == committed_pair,
                "Japanese closing key inserted another mark instead of stepping over");
      }
      invoke("Reset");
      seen.committed.clear();
      seen.forwarded.clear();
      require(key('<'), "Unmapped Japanese punctuation key was not consumed");
      require(wait_until([&] { return seen.committed == "＜"; }),
              ("Fullwidth fallback did not commit ＜: committed=[" + seen.committed + "]").c_str());
      for (int attempt = 0; attempt < 20; ++attempt) {
        while (g_main_context_iteration(nullptr, FALSE)) {}
        g_usleep(1000);
      }
      require(seen.forwarded.empty(),
              "Unpaired fullwidth punctuation moved the caret before the committed mark");
      invoke("Disable");
      finish();
      std::cout << "IBus Japanese paired punctuation and caret forwarding passed\n";
      return 0;
    }
    // 拆字反查在桌面默认关：偏好里没有这个键时 Shift+C 留给应用。从快捷模式菜单打开后 Shift+C 进入，跟在部件后面的 ' 由 Engine 列进 spelling_symbols，IBus 把它当字符交给 Engine 当部件分隔符；空格上屏首行。再关掉又交给应用。
    if (argc == 3 && std::string(argv[2]) == "--chaizi") {
      // 资源夹具给其余用例显式关了拆字；这里要验的是偏好里没有这个键时的桌面默认，所以把键拿掉，连同已写下的偏好文件。
      options["preferences"]["local_modes"].erase("chaizi");
      std::ofstream(root / "preferences.json") << nlohmann::json{
          {"format_version", 1}, {"revision", 0}, {"preferences", options.at("preferences")}}.dump();
      msime_ibus_configure(options.dump());
      invoke("FocusIn");
      require(wait_until([&] { return seen.input_enabled; }), "chaizi test does not start in Chinese");
      // 自 #8809 起关着的快捷模式不再把 Shift+字母交还应用：引擎把大写字母当拼音组字（engine 的 disabled_shift_shortcuts_leave_every_capital_available_for_pinyin），只有「Shift+字母进入快捷模式」总开关关掉才交还。所以开关的效果按进没进拆字模式判断：Shift+C 再打 huo 时，候选窗辅助行带不带「拆字」模式标签。
      const auto chaizi_after_huo = [&] {
        invoke("Reset");
        seen.committed.clear();
        const bool typed = key('c', IBUS_SHIFT_MASK) && key('h') && key('u') && key('o');
        while (g_main_context_iteration(nullptr, FALSE)) {}
        return typed && seen.auxiliary.find("拆字") != std::string::npos;
      };
      const auto stored_chaizi = [&](bool expected) {
        return wait_until([&] {
          try {
            nlohmann::json snapshot;
            std::ifstream(root / "preferences.json") >> snapshot;
            return snapshot.at("preferences").at("local_modes").value("chaizi", !expected) == expected;
          } catch (...) {
            return false;
          }
        });
      };
      require(!chaizi_after_huo() && seen.committed.empty(),
              ("Shift+C entered the chaizi mode while the chaizi switch was absent: aux=[" + seen.auxiliary + "]").c_str());
      invoke("Reset");
      invoke("PropertyActivate", g_variant_new("(su)", "LocalModes/chaizi", PROP_STATE_CHECKED));
      require(stored_chaizi(true), "Chaizi enable was not persisted");
      // 菜单开关先保存，保存回调再应用新快照，所以等到 Shift+C 进了拆字模式为止。
      bool entered = false;
      require(wait_until([&] {
                if (!entered) entered = chaizi_after_huo();
                return entered;
              }),
              "Shift+C did not enter the chaizi mode once it was on");
      for (const guint keyval : {guint(IBUS_apostrophe), guint('h'), guint('u'), guint('o'), guint('h'),
                                 guint('u'), guint('o')})
        require(key(keyval), "The chaizi mode did not take a component letter or the separator");
      require(seen.lookup_visible && !seen.candidates.empty() &&
                  seen.candidates.front().find("焱") != std::string::npos,
              "The chaizi mode did not find 焱 from huo'huohuo");
      require(key(IBUS_space) && seen.committed == "焱" && !seen.preedit_visible,
              "Space did not commit the chaizi row");
      invoke("PropertyActivate", g_variant_new("(su)", "LocalModes/chaizi", PROP_STATE_UNCHECKED));
      require(stored_chaizi(false), "Chaizi disable was not persisted");
      seen.committed.clear();
      bool released = false;
      require(wait_until([&] {
                if (!released) released = !chaizi_after_huo();
                return released;
              }),
              "Turning chaizi off did not stop Shift+C from entering the chaizi mode");
      require(seen.committed.empty(), "a disabled Shift+C committed text");
      invoke("Reset");
      invoke("Disable");
      finish();
      std::cout << "IBus chaizi switch, Shift+C entry, apostrophe separator and commit passed\n";
      return 0;
    }
    if (argc == 3) {
      auto visibility = options;
      visibility.erase("preferences_directory");
      visibility["preferences"]["candidate_preedit_style"] = "empty";
      visibility["preferences"].erase("show_candidate_page_number");
      const auto compose = [&] {
        msime_ibus_configure(visibility.dump());
        invoke("FocusIn");
        invoke("Reset");
        phrase();
      };
      compose();
      require(seen.auxiliary.rfind("1 / ", 0) == 0 && seen.auxiliary_visible,
              "Legacy page indicator missing");
      visibility["preferences"]["show_candidate_page_number"] = false;
      msime_ibus_configure(visibility.dump());
      require(wait_until([&] { return seen.auxiliary.empty() && !seen.auxiliary_visible; }) &&
                  seen.lookup_visible && seen.preedit == "nihao",
              "Page visibility did not hot-reload or hid the candidates");
      const auto first = seen.candidates;
      require(key(IBUS_Page_Down) && seen.candidates != first && seen.auxiliary.empty(),
              "Hidden indicator broke forward paging");
      require(key(IBUS_Page_Up) && seen.candidates == first,
              "Hidden indicator broke backward paging");
      require(key(IBUS_space) && seen.committed == "你好",
              "Hidden indicator broke selection");
      visibility["preferences"]["show_candidate_page_number"] = true;
      compose();
      require(seen.auxiliary.rfind("1 / ", 0) == 0, "Re-enabled page indicator missing");
      // GNOME Shell 把辅助行画成一个左对齐标签；拼音在前、页码在后，与 macOS 首行的顺序一致。
      visibility["preferences"]["candidate_preedit_style"] = "pinyin";
      compose();
      {
        const auto reading = seen.auxiliary.find("ni");
        const auto indicator = seen.auxiliary.rfind("  · 1 / ");
        require(reading != std::string::npos && indicator != std::string::npos && reading < indicator &&
                    seen.auxiliary.find('/', indicator + 8) == std::string::npos && seen.auxiliary_visible,
                "Page indicator did not trail the reading");
      }
      visibility["preferences"]["show_candidate_page_number"] = false;
      visibility["preferences"]["candidate_preedit_style"] = "pinyin";
      compose();
      require(seen.auxiliary.find("ni") != std::string::npos &&
                  seen.auxiliary.find('/') == std::string::npos &&
                  seen.auxiliary.rfind("  · ", 0) != 0 && seen.auxiliary_visible,
              "Page visibility changed the independent reading or left a separator");
      invoke("Disable");
      finish();
      std::cout << "IBus page-number visibility, paging and selection passed\n";
      return 0;
    }
    // #3759: hiding the auxiliary line ahead of the list shrinks a window that is still showing, and GNOME then moves it from above the cursor to below it until the list hides.
    phrase();
    require(seen.lookup_visible, "Phrase did not show candidates");
    seen.hides.clear();
    require(key(IBUS_space) && seen.committed == "你好" &&
                wait_until([&] { return !seen.lookup_visible && !seen.auxiliary_visible; }) &&
                !seen.hides.empty() && seen.hides.front() == "HideLookupTable",
            "Selection hid the auxiliary line before the candidate list");
    seen.committed.clear();
    require(!seen.emoji_candidates,
            "Missing mixed Emoji preference did not default to disabled");
    require(seen.global_theme == "system",
            "Missing global theme preference did not use the shared default");
    IBUS_ENGINE_GET_CLASS(engine)->property_activate(
        IBUS_ENGINE(engine), "EmojiCandidates", PROP_STATE_CHECKED);
    // property_activate is a direct call, so unlike invoke() it makes no round
    // trip that would deliver the property signal this observation comes from.
    // Wait for the observation rather than for a duration: draining only what
    // happens to be pending reads a value that may not have arrived yet, which is
    // how this passed under one timing and failed under another.
    const auto emoji_deadline = g_get_monotonic_time() + 5 * G_USEC_PER_SEC;
    while (!seen.emoji_candidates && g_get_monotonic_time() < emoji_deadline)
      g_main_context_iteration(nullptr, FALSE) || (g_usleep(1000), false);
    require(seen.emoji_candidates,
            "Missing mixed input object could not activate Emoji candidates");
    invoke("FocusOut");
    // Host shortcuts must load and reload while English passthrough has no
    // Engine session. Keep this store separate from the remaining fixtures.
    ibus_object_destroy(IBUS_OBJECT(engine));
    g_object_unref(engine);
    auto live_options = options;
    auto &live_preferences = live_options["preferences"];
    live_preferences["default_ime_mode"] = "english";
    live_preferences["keybindings"]["switch_language_shift"] = false;
    live_preferences["keybindings"]["switch_language_ctrl"] = false;
    const auto live_directory = root / "passthrough-preferences";
    std::filesystem::create_directory(live_directory);
    live_options["preferences_directory"] = live_directory.string();
    auto save_live_preferences = [&](unsigned revision) {
      std::ofstream(live_directory / "next.json") << nlohmann::json{
          {"format_version", 1}, {"revision", revision},
          {"preferences", live_preferences}}.dump();
      std::filesystem::rename(live_directory / "next.json", live_directory / "preferences.json");
    };
    save_live_preferences(1);
    msime_ibus_configure(live_options.dump());
    engine = create_engine();
    seen = Observation{};
    invoke("FocusIn");
    require(!key(IBUS_Shift_L, IBUS_SHIFT_MASK) &&
                !key(IBUS_Shift_L, IBUS_RELEASE_MASK) && !seen.input_enabled,
            "Passthrough ignored the disabled Shift mode shortcut");
    require(!key(IBUS_Control_L, IBUS_CONTROL_MASK) &&
                !key(IBUS_Control_L, IBUS_RELEASE_MASK) && !seen.input_enabled,
            "Passthrough ignored the disabled Ctrl mode shortcut");
    live_preferences["keybindings"]["switch_language_ctrl"] = true;
    save_live_preferences(2);
    // The bare modifier release toggles but is never consumed, so the toggle is read from the published mode rather than from the return value.
    const auto live_deadline = g_get_monotonic_time() + 5 * G_USEC_PER_SEC;
    while (!seen.input_enabled && g_get_monotonic_time() < live_deadline) {
      require(!key(IBUS_Control_L, IBUS_CONTROL_MASK), "Ctrl press was intercepted");
      require(!key(IBUS_Control_L, IBUS_RELEASE_MASK), "Ctrl release was consumed");
      if (!seen.input_enabled) g_usleep(50000);
    }
    require(seen.input_enabled,
            "Host shortcuts did not reload without an Engine session");
    phrase();
    require(!seen.english_mode && seen.preedit == "nihao",
            "Reloaded mode shortcut did not open Chinese input");
    live_preferences["ime_mode_scope"] = "global";
    save_live_preferences(3);
    const auto scope_deadline = g_get_monotonic_time() + 5 * G_USEC_PER_SEC;
    while (seen.input_enabled && g_get_monotonic_time() < scope_deadline) {
      while (g_main_context_iteration(nullptr, FALSE)) {}
      g_usleep(1000);
    }
    require(!seen.input_enabled && seen.committed == "nihao",
            "Global mode synchronization did not finish the reading string");
    require(!key('n') && !seen.preedit_visible && !seen.lookup_visible,
            "Preference refresh restored composition after switching to passthrough");
    seen.committed.clear();
    invoke("Reset");
    // English mode keeps fullwidth output and the "always Chinese punctuation" lock, as Windows does with the IME closed. The injected options are the authority here, so no preferences directory is read back.
    {
      ibus_object_destroy(IBUS_OBJECT(engine));
      g_object_unref(engine);
      auto english = options;
      english.erase("preferences_directory");
      english["preferences"]["ime_mode_scope"] = "app";
      english["preferences"]["default_ime_mode"] = "english";
      english["preferences"]["character_width"] = "fullwidth";
      english["preferences"]["punctuation_lock"] = "chinese";
      msime_ibus_configure(english.dump());
      engine = create_engine();
      seen = Observation{};
      invoke("FocusIn");
      if (seen.input_enabled) {
        key(IBUS_space, IBUS_CONTROL_MASK);
        key(IBUS_space, IBUS_CONTROL_MASK | IBUS_RELEASE_MASK);
      }
      require(!seen.input_enabled, "English output fixture did not start in English mode");
      require(key('a') && seen.committed == "ａ",
              "Fullwidth English mode did not widen a letter");
      seen.committed.clear();
      require(key(IBUS_space) && seen.committed == "\u3000",
              "Fullwidth English mode did not widen Space");
      seen.committed.clear();
      require(key(IBUS_comma) && seen.committed == "，",
              "Chinese punctuation lock did not convert a comma in English mode");
      seen.committed.clear();
      require(key(IBUS_quotedbl, IBUS_SHIFT_MASK) && key(IBUS_quotedbl, IBUS_SHIFT_MASK) &&
                  seen.committed == "“”",
              "Chinese punctuation lock did not alternate quotes in English mode");
      seen.committed.clear();
      // A pinned lock holds the punctuation in place, as Windows resolves Ctrl+. through the lock: the chord is eaten and changes nothing.
      require(key(IBUS_period, IBUS_CONTROL_MASK) && seen.committed.empty(),
              "English-mode Ctrl+. was not consumed under the Chinese punctuation lock");
      require(key(IBUS_comma) && seen.committed == "，",
              "English-mode Ctrl+. overrode the Chinese punctuation lock");
      seen.committed.clear();
      require(!key(IBUS_a, IBUS_CONTROL_MASK) && seen.committed.empty(),
              "English mode output swallowed a Ctrl shortcut");
      require(!key('a', IBUS_RELEASE_MASK) && seen.committed.empty(),
              "English mode output handled a key release");
      invoke("FocusOut");
      ibus_object_destroy(IBUS_OBJECT(engine));
      g_object_unref(engine);
      // Voice input is not part of the input mode, as on Windows: it records in English mode, where no Engine session exists yet, and switching modes mid-recording does not cancel it.
      auto english_voice = options;
      english_voice.erase("preferences_directory");
      english_voice["preferences"]["ime_mode_scope"] = "app";
      english_voice["preferences"]["default_ime_mode"] = "english";
      english_voice["preferences"]["keybindings"]["switch_language_shift"] = true;
      english_voice["preferences"]["keybindings"]["toggle_voice_input"] = "Ctrl+Alt+F8";
      msime_ibus_configure(english_voice.dump());
      engine = create_engine();
      seen = Observation{};
      invoke("FocusIn");
      require(!seen.input_enabled, "English voice fixture did not start in English mode");
      // The menu entry records too, and Esc still cancels, without an Engine session.
      auto voice_starts = voice_provider.started.load();
      auto voice_cancels = voice_provider.cancelled.load();
      auto voice_finals = voice_provider.finished.load();
      invoke("PropertyActivate", g_variant_new("(su)", "VoiceInput", PROP_STATE_CHECKED));
      require(wait_until([&] { return voice_provider.started.load() == voice_starts + 1; }),
              "Voice menu did not start recording in English mode");
      voice_provider.release_partial = true;
      require(wait_until([&] { return seen.preedit == "测试😀" && seen.preedit_visible; }),
              "English-mode recording did not show streaming preedit");
      require(preedit_underlined(seen), "Streaming voice preedit was not single-underlined");
      require(key(IBUS_Escape) && !seen.preedit_visible && seen.committed.empty(),
              "Esc did not cancel an English-mode recording");
      require(wait_until([&] { return voice_provider.cancelled.load() == voice_cancels + 1; }),
              "Esc did not cancel English-mode capture at the provider");
      voice_provider.release_final = true;
      require(wait_until([&] { return voice_provider.finished.load() == voice_finals + 1; }),
              "Cancelled English-mode provider did not finish");
      check_custom_voice_hotkey();
      // Ctrl+F9 starts, stops and commits a recording without ever leaving English mode, so the result lands with no Engine session or view to render.
      voice_starts = voice_provider.started.load();
      voice_cancels = voice_provider.cancelled.load();
      auto voice_stops = voice_provider.stop_requests.load();
      require(key(IBUS_F9, IBUS_CONTROL_MASK) &&
                  key(IBUS_F9, IBUS_CONTROL_MASK | IBUS_RELEASE_MASK),
              "Ctrl+F9 was not consumed in English mode");
      require(wait_until([&] { return voice_provider.started.load() == voice_starts + 1; }),
              "Ctrl+F9 did not start recording in English mode");
      require(key(IBUS_F9, IBUS_CONTROL_MASK) &&
                  key(IBUS_F9, IBUS_CONTROL_MASK | IBUS_RELEASE_MASK),
              "Ctrl+F9 did not stop an English-mode recording");
      require(wait_until([&] { return voice_provider.stop_requests.load() == voice_stops + 1; }),
              "Ctrl+F9 stop did not reach the provider in English mode");
      voice_provider.release_final = true;
      require(wait_until([&] { return !seen.committed.empty(); }),
              "English-mode recording without a mode switch did not commit");
      require(seen.committed == "synthetic voice" && !seen.preedit_visible &&
                  !seen.input_enabled && voice_provider.cancelled.load() == voice_cancels,
              "English-mode recording did not commit the provider text once and stay in English mode");
      seen.committed.clear();
      // A pending dead key does not swallow Right Alt in English mode either; real clients send it with state 0.
      voice_starts = voice_provider.started.load();
      voice_stops = voice_provider.stop_requests.load();
      require(key(IBUS_dead_acute), "Dead key was not held by the system Compose table in English mode");
      key(IBUS_dead_acute, IBUS_RELEASE_MASK);
      require(key(IBUS_Alt_R), "Right Alt was swallowed by a pending dead key in English mode");
      require(wait_until([&] { return voice_provider.started.load() == voice_starts + 1; }),
              "Right Alt did not start recording with a dead key pending in English mode");
      require(key(IBUS_Alt_R, IBUS_MOD1_MASK | IBUS_RELEASE_MASK),
              "Right Alt release leaked after a dead-key voice hold in English mode");
      require(wait_until([&] { return voice_provider.stop_requests.load() == voice_stops + 1; }),
              "Right Alt release did not stop the English-mode recording");
      voice_provider.release_final = true;
      require(wait_until([&] { return seen.committed == "synthetic voice"; }),
              "English-mode dead-key voice hold did not commit");
      seen.committed.clear();
      // Ctrl+F9 starts a recording in English mode; a Shift switch to Chinese leaves it running, and the provider text is committed without an Engine session to confirm it.
      voice_starts = voice_provider.started.load();
      voice_cancels = voice_provider.cancelled.load();
      voice_stops = voice_provider.stop_requests.load();
      require(key(IBUS_F9, IBUS_CONTROL_MASK) &&
                  key(IBUS_F9, IBUS_CONTROL_MASK | IBUS_RELEASE_MASK),
              "Ctrl+F9 was not consumed in English mode");
      require(wait_until([&] { return voice_provider.started.load() == voice_starts + 1; }),
              "Ctrl+F9 did not start recording in English mode");
      voice_provider.release_partial = true;
      require(wait_until([&] { return seen.preedit == "测试😀" && seen.preedit_visible; }),
              "Ctrl+F9 English-mode recording did not show streaming preedit");
      require(!key(IBUS_Shift_L) && !key(IBUS_Shift_L, IBUS_RELEASE_MASK) && seen.input_enabled,
              "Shift did not switch to Chinese during an English-mode recording");
      require(seen.preedit == "测试😀" && seen.preedit_visible,
              "Switching modes took down the voice preedit");
      require(key(IBUS_F9, IBUS_CONTROL_MASK) &&
                  key(IBUS_F9, IBUS_CONTROL_MASK | IBUS_RELEASE_MASK),
              "Ctrl+F9 did not stop the recording after the mode switch");
      require(wait_until([&] { return voice_provider.stop_requests.load() == voice_stops + 1; }),
              "Ctrl+F9 stop did not reach the provider after the mode switch");
      voice_provider.release_final = true;
      require(wait_until([&] { return seen.committed == "synthetic voice"; }),
              "English-mode recording did not commit the provider text");
      // 上屏和收起语音预编辑是两次信号，负载高时后者晚一拍到，等它而不是读同一轮的值。
      require(wait_until([&] { return !seen.preedit_visible; }) && voice_provider.cancelled.load() == voice_cancels,
              ("Switching modes cancelled an English-mode recording: cancels=" +
               std::to_string(voice_provider.cancelled.load() - voice_cancels) +
               " preedit_visible=" + std::to_string(seen.preedit_visible))
                  .c_str());
      seen.committed.clear();
      // A recording bound to the Engine session in Chinese mode survives a switch to English and still goes through the Engine.
      voice_starts = voice_provider.started.load();
      voice_stops = voice_provider.stop_requests.load();
      require(key(IBUS_F9, IBUS_CONTROL_MASK) &&
                  key(IBUS_F9, IBUS_CONTROL_MASK | IBUS_RELEASE_MASK),
              "Ctrl+F9 was not consumed in Chinese mode");
      require(wait_until([&] { return voice_provider.started.load() == voice_starts + 1; }),
              "Ctrl+F9 did not start recording in Chinese mode");
      require(!key(IBUS_Shift_L) && !key(IBUS_Shift_L, IBUS_RELEASE_MASK) && !seen.input_enabled,
              "Shift did not switch to English during a Chinese-mode recording");
      require(key(IBUS_F9, IBUS_CONTROL_MASK) &&
                  key(IBUS_F9, IBUS_CONTROL_MASK | IBUS_RELEASE_MASK),
              "Ctrl+F9 did not stop the Chinese-mode recording in English mode");
      require(wait_until([&] { return voice_provider.stop_requests.load() == voice_stops + 1; }),
              "Ctrl+F9 stop did not reach the provider in English mode");
      voice_provider.release_final = true;
      require(wait_until([&] { return seen.committed == "synthetic voice"; }),
              "Chinese-mode recording did not commit after switching to English");
      require(voice_provider.cancelled.load() == voice_cancels,
              "Switching to English cancelled a Chinese-mode recording");
      seen.committed.clear();
      invoke("FocusOut");
      ibus_object_destroy(IBUS_OBJECT(engine));
      g_object_unref(engine);
      // Under the "follow" lock the mode switch re-resolves punctuation: a Ctrl+. choice made in Chinese mode does not survive a round trip through English mode, and English mode leaves ASCII marks alone.
      auto follow = options;
      follow.erase("preferences_directory");
      follow["preferences"]["ime_mode_scope"] = "app";
      follow["preferences"]["default_ime_mode"] = "chinese";
      follow["preferences"]["character_width"] = "halfwidth";
      follow["preferences"]["punctuation_lock"] = "follow";
      follow["preferences"]["chinese_punctuation"] = true;
      follow["preferences"]["keybindings"]["switch_language_shift"] = true;
      msime_ibus_configure(follow.dump());
      engine = create_engine();
      seen = Observation{};
      invoke("FocusIn");
      if (!seen.input_enabled) {
        key(IBUS_space, IBUS_CONTROL_MASK);
        key(IBUS_space, IBUS_CONTROL_MASK | IBUS_RELEASE_MASK);
      }
      require(seen.input_enabled && seen.punctuation_enabled,
              "Follow fixture did not start in Chinese mode with Chinese punctuation");
      require(key(IBUS_period, IBUS_CONTROL_MASK) && !seen.punctuation_enabled,
              "Ctrl+. did not turn Chinese punctuation off in the follow fixture");
      require(!key(IBUS_Shift_L) && !key(IBUS_Shift_L, IBUS_RELEASE_MASK) &&
                  !seen.input_enabled,
              "Bare Shift release was consumed or did not enter English mode");
      require(!key(IBUS_comma) && seen.committed.empty(),
              "Follow lock converted a comma in English mode");
      require(!key(IBUS_Shift_L) && !key(IBUS_Shift_L, IBUS_RELEASE_MASK) &&
                  seen.input_enabled,
              "Bare Shift release was consumed or did not restore Chinese mode");
      require(seen.punctuation_enabled,
              "Switching back to Chinese mode under the follow lock did not restore Chinese punctuation");
      // Ctrl+. in English mode turns Chinese punctuation on for English mode too, as Windows does with the IME closed; a refocus keeps it and the next mode switch drops it.
      require(!key(IBUS_Shift_L) && !key(IBUS_Shift_L, IBUS_RELEASE_MASK) &&
                  !seen.input_enabled && !seen.punctuation_enabled,
              "Follow fixture did not return to English mode with ASCII punctuation");
      require(key(IBUS_period, IBUS_CONTROL_MASK) && seen.committed.empty() &&
                  seen.punctuation_enabled,
              "English-mode Ctrl+. was not consumed or did not turn Chinese punctuation on");
      require(!key(IBUS_period, IBUS_CONTROL_MASK | IBUS_RELEASE_MASK),
              "English-mode Ctrl+. release was consumed");
      require(key(IBUS_comma) && seen.committed == "，",
              "English mode did not convert a comma after Ctrl+.");
      seen.committed.clear();
      invoke("FocusOut");
      invoke("FocusIn");
      require(!seen.input_enabled && key(IBUS_comma) && seen.committed == "，",
              "Refocus dropped the English-mode Ctrl+. choice");
      seen.committed.clear();
      require(!key(IBUS_Shift_L) && !key(IBUS_Shift_L, IBUS_RELEASE_MASK) &&
                  seen.input_enabled,
              "Bare Shift did not switch to Chinese after English-mode Ctrl+.");
      require(!key(IBUS_Shift_L) && !key(IBUS_Shift_L, IBUS_RELEASE_MASK) &&
                  !seen.input_enabled,
              "Bare Shift did not switch back to English after English-mode Ctrl+.");
      require(!key(IBUS_comma) && seen.committed.empty() && !seen.punctuation_enabled,
              "A mode round trip did not drop the English-mode Ctrl+. choice");
#if IBUS_CHECK_VERSION(1, 5, 27)
      // A mode the focus restores is a mode switch too: toggling Ctrl+. twice in an English app leaves nothing behind for a Chinese app focused next.
      invoke("FocusInId", g_variant_new("(ss)", "/app/msime/test/english-app", "msime-english-app"));
      require(!seen.input_enabled, "Naming the English-mode focus changed its mode");
      for (int press = 0; press < 2; ++press) {
        require(key(IBUS_period, IBUS_CONTROL_MASK) &&
                    !key(IBUS_period, IBUS_CONTROL_MASK | IBUS_RELEASE_MASK),
                "English-mode Ctrl+. was not consumed in a named app");
        require(seen.punctuation_enabled == (press == 0),
                "English-mode Ctrl+. did not toggle punctuation in a named app");
      }
      require(!seen.punctuation_enabled,
              "Two English-mode Ctrl+. presses did not return to ASCII punctuation");
      invoke("FocusInId", g_variant_new("(ss)", "/app/msime/test/chinese-app", "msime-chinese-app"));
      require(seen.input_enabled && seen.punctuation_enabled,
              "An app restored to Chinese inherited the English-mode Ctrl+. choice of the previous app");
#endif
      invoke("FocusOut");
      ibus_object_destroy(IBUS_OBJECT(engine));
      g_object_unref(engine);
      // 已保存的默认英文标点在中文模式里也要生效，中英模式往返不能把它改回中文。
      auto saved_english = follow;
      saved_english["preferences"]["chinese_punctuation"] = false;
      msime_ibus_configure(saved_english.dump());
      engine = create_engine();
      seen = Observation{};
      invoke("FocusIn");
      if (!seen.input_enabled) {
        key(IBUS_space, IBUS_CONTROL_MASK);
        key(IBUS_space, IBUS_CONTROL_MASK | IBUS_RELEASE_MASK);
      }
      require(seen.input_enabled && !seen.punctuation_enabled,
              "Saved English punctuation did not apply in Chinese mode");
      require(!key(IBUS_Shift_L) && !key(IBUS_Shift_L, IBUS_RELEASE_MASK) &&
                  !seen.input_enabled && !seen.punctuation_enabled,
              "Saved English punctuation changed when entering English mode");
      require(!key(IBUS_Shift_L) && !key(IBUS_Shift_L, IBUS_RELEASE_MASK) &&
                  seen.input_enabled && !seen.punctuation_enabled,
              "Returning to Chinese mode ignored saved English punctuation");
      invoke("FocusOut");
      ibus_object_destroy(IBUS_OBJECT(engine));
      g_object_unref(engine);
      // The "always English punctuation" lock keeps English mode ASCII whatever Ctrl+. says.
      auto english_lock = follow;
      english_lock["preferences"]["default_ime_mode"] = "english";
      english_lock["preferences"]["punctuation_lock"] = "english";
      msime_ibus_configure(english_lock.dump());
      engine = create_engine();
      seen = Observation{};
      invoke("FocusIn");
      require(!seen.input_enabled, "English lock fixture did not start in English mode");
      require(key(IBUS_period, IBUS_CONTROL_MASK) && seen.committed.empty(),
              "English-mode Ctrl+. was not consumed under the English punctuation lock");
      require(!key(IBUS_comma) && seen.committed.empty(),
              "English punctuation lock converted a comma after Ctrl+. in English mode");
      invoke("FocusOut");
      ibus_object_destroy(IBUS_OBJECT(engine));
      g_object_unref(engine);
      // The same lock holds in Chinese mode, as Windows resolves Ctrl+. and the toolbar switch through ResolvePunctuationOpen: the chord is eaten and Chinese punctuation stays off.
      auto chinese_english_lock = english_lock;
      chinese_english_lock["preferences"]["default_ime_mode"] = "chinese";
      msime_ibus_configure(chinese_english_lock.dump());
      engine = create_engine();
      seen = Observation{};
      invoke("FocusIn");
      if (!seen.input_enabled) {
        key(IBUS_space, IBUS_CONTROL_MASK);
        key(IBUS_space, IBUS_CONTROL_MASK | IBUS_RELEASE_MASK);
      }
      require(seen.input_enabled && !seen.punctuation_enabled,
              "Chinese-mode English lock fixture did not start in Chinese mode with ASCII punctuation");
      require(key(IBUS_period, IBUS_CONTROL_MASK) && seen.committed.empty() &&
                  !seen.punctuation_enabled,
              "Chinese-mode Ctrl+. was not consumed or overrode the English punctuation lock");
      key(IBUS_period, IBUS_CONTROL_MASK | IBUS_RELEASE_MASK);
      invoke("PropertyActivate", g_variant_new("(su)", "Punctuation", PROP_STATE_CHECKED));
      require(!seen.punctuation_enabled,
              "The Chinese punctuation menu overrode the English punctuation lock");
      key(IBUS_comma);
      require(seen.committed.find("，") == std::string::npos,
              "Chinese mode converted a comma under the English punctuation lock");
      seen.committed.clear();
      invoke("FocusOut");
      ibus_object_destroy(IBUS_OBJECT(engine));
      g_object_unref(engine);
      // With smart punctuation off, Chinese punctuation mode types the Chinese mark for every key, as Windows _ResolveSmartPunctuation returns ResolvePunctuation unchanged.
      auto smart_off = follow;
      smart_off["preferences"]["smart_punctuation"] = false;
      msime_ibus_configure(smart_off.dump());
      engine = create_engine();
      seen = Observation{};
      invoke("FocusIn");
      if (!seen.input_enabled) {
        key(IBUS_space, IBUS_CONTROL_MASK);
        key(IBUS_space, IBUS_CONTROL_MASK | IBUS_RELEASE_MASK);
      }
      require(seen.input_enabled && seen.punctuation_enabled,
              "Smart-off fixture did not start in Chinese mode with Chinese punctuation");
      require(key(IBUS_comma) && seen.committed == "，",
              "Chinese punctuation with smart punctuation off did not convert a comma");
      seen.committed.clear();
      require(key(IBUS_period) && seen.committed == "。",
              "Chinese punctuation with smart punctuation off did not convert a period");
      seen.committed.clear();
      invoke("FocusOut");
      ibus_object_destroy(IBUS_OBJECT(engine));
      g_object_unref(engine);
      // 重复标点转中文 depends only on smart punctuation and its repeat switch, as Windows _CanInterceptSmartPunctuationRevert does; paired completion is a separate feature. The mock editor publishes what it holds before each key.
      auto repeat_unpaired = follow;
      repeat_unpaired["preferences"]["paired_punctuation"] = false;
      repeat_unpaired["preferences"]["smart_punctuation"] = true;
      repeat_unpaired["preferences"]["smart_punctuation_repeat"] = true;
      msime_ibus_configure(repeat_unpaired.dump());
      engine = create_engine();
      seen = Observation{};
      invoke("FocusIn");
      if (!seen.input_enabled) {
        key(IBUS_space, IBUS_CONTROL_MASK);
        key(IBUS_space, IBUS_CONTROL_MASK | IBUS_RELEASE_MASK);
      }
      require(seen.input_enabled && seen.punctuation_enabled,
              "Unpaired repeat fixture did not start in Chinese mode with Chinese punctuation");
      auto editor_holds = [&](const char *value, guint cursor) {
        auto text = ibus_text_new_from_string(value);
        g_object_ref_sink(text);
        invoke("SetSurroundingText",
               g_variant_new("(vuu)", ibus_serializable_serialize(IBUS_SERIALIZABLE(text)),
                             cursor, cursor));
        g_object_unref(text);
      };
      editor_holds("a", 1);
      require(key(IBUS_comma) && seen.committed == ",",
              "Smart punctuation did not keep a comma after a letter ASCII");
      editor_holds("a,", 2);
      const auto deletes_before_repeat = seen.delete_surrounding_calls;
      require(key(IBUS_comma) && seen.committed == ",，" &&
                  seen.delete_surrounding_calls == deletes_before_repeat + 1 &&
                  seen.delete_surrounding_offset == -1 && seen.delete_surrounding_count == 1,
              "A repeated comma did not turn Chinese with paired completion off");
      seen.committed.clear();
      invoke("FocusOut");
      ibus_object_destroy(IBUS_OBJECT(engine));
      g_object_unref(engine);
      // Terminal-style IBus clients may not publish surrounding text. A bare
      // ASCII digit forwarded by the input context must still be remembered so
      // the next smart-punctuation key can honor the direct-after-digit setting.
      msime_ibus_configure(follow.dump());
      engine = create_engine();
      seen = Observation{};
      invoke("FocusIn");
      IBUS_ENGINE_GET_CLASS(engine)->set_surrounding_text(engine, nullptr, 0, 0);
      require(!key('7'), "A bare ASCII digit was unexpectedly consumed");
      require(key(IBUS_period) && seen.committed == ".",
              "IBus did not keep a forwarded ASCII digit as smart-punctuation context");
      seen.committed.clear();
      require(key(IBUS_comma) && seen.committed == "，",
              "IBus retained a forwarded digit after the punctuation boundary");
      seen.committed.clear();
      auto stale_surrounding = ibus_text_new_from_static_string("stale");
      g_object_ref_sink(stale_surrounding);
      IBUS_ENGINE_GET_CLASS(engine)->set_surrounding_text(engine, stale_surrounding, 0, 0);
      require(!key('7'), "A forwarded digit with stale surrounding text was consumed");
      IBUS_ENGINE_GET_CLASS(engine)->set_surrounding_text(engine, stale_surrounding, 0, 0);
      g_object_unref(stale_surrounding);
      require(key(IBUS_period) && seen.committed == ".",
              "IBus did not use forwarded digit context when the cursor position was stale");
      // 编辑器更新了真实 surrounding 后，不能继续沿用上一次中文上屏的过期类别。
      struct NativeSurroundingCase {
        const char *text;
        guint cursor;
        const char *expected;
      };
      for (const auto &test : {NativeSurroundingCase{"a尾", 1, "."},
                               NativeSurroundingCase{"中1尾", 2, "."},
                               NativeSurroundingCase{"A中尾", 2, "。"},
                               NativeSurroundingCase{"尾", 0, "。"}}) {
        auto current = ibus_text_new_from_static_string(test.text);
        g_object_ref_sink(current);
        IBUS_ENGINE_GET_CLASS(engine)->set_surrounding_text(engine, current, test.cursor, test.cursor);
        seen.committed.clear();
        require(key(IBUS_period), "Native surrounding punctuation was not consumed");
        g_object_unref(current);
        require(seen.committed == test.expected,
                ("Native surrounding punctuation used the wrong context: committed=[" +
                 seen.committed + "]")
                    .c_str());
      }
      // Firefox 可能在引擎上屏中文短语后继续发布旧的 ASCII 组字内容。
      // 下一次标点应依据已上屏的中文末尾，而不是这段过期内容。
      invoke("Reset");
      seen.committed.clear();
      auto stale_after_commit = ibus_text_new_from_static_string("old");
      g_object_ref_sink(stale_after_commit);
      IBUS_ENGINE_GET_CLASS(engine)->set_surrounding_text(engine, stale_after_commit, 3, 3);
      phrase();
      require(key(IBUS_space), "Chinese phrase could not be committed before the stale surrounding check");
      settle_lookup();
      require(seen.committed == "你好",
              ("Chinese phrase commit differed before stale surrounding check: committed=[" +
               seen.committed + "]")
                  .c_str());
      seen.committed.clear();
      IBUS_ENGINE_GET_CLASS(engine)->set_surrounding_text(engine, stale_after_commit, 3, 3);
      // 真实键盘输入冒号携带 Shift 修饰位，不能在进入智能标点前清掉临时上屏快照。
      require(key(':', IBUS_SHIFT_MASK),
              "Shifted punctuation key after stale post-commit surrounding was not consumed");
      g_object_unref(stale_after_commit);
      require(seen.committed == "：",
              ("Stale ASCII surrounding changed Chinese punctuation after a Chinese commit: committed=[" +
               seen.committed + "]")
                  .c_str());
      // Firefox 会在中文提交后短暂重发带旧标记拼音的前文。
      invoke("Reset");
      auto context_before_preedit = ibus_text_new_from_static_string("a");
      g_object_ref_sink(context_before_preedit);
      IBUS_ENGINE_GET_CLASS(engine)->set_surrounding_text(engine, context_before_preedit, 1, 1);
      g_object_unref(context_before_preedit);
      seen.committed.clear();
      phrase();
      require(key(IBUS_space), "Chinese phrase could not be committed before stale preedit");
      settle_lookup();
      require(seen.committed == "你好", "Chinese phrase did not commit before stale preedit");
      auto stale_preedit = ibus_text_new_from_static_string("anihao");
      g_object_ref_sink(stale_preedit);
      IBUS_ENGINE_GET_CLASS(engine)->set_surrounding_text(engine, stale_preedit, 3, 3);
      g_object_unref(stale_preedit);
      seen.committed.clear();
      require(key(':', IBUS_SHIFT_MASK), "Shift colon after stale preedit was not consumed");
      require(seen.committed == "：",
              ("Firefox stale marked spelling changed the Chinese colon: committed=[" +
               seen.committed + "]").c_str());
      invoke("FocusOut");
    }
    for (const auto *scope : {"app", "global"}) {
      ibus_object_destroy(IBUS_OBJECT(engine));
      g_object_unref(engine);
      auto initial = options;
      initial["preferences"].erase("default_ime_mode");
      initial["preferences"]["ime_mode_scope"] = scope;
      initial["preferences"]["keybindings"]["switch_language_shift"] = false;
      initial.erase("preferences_directory");
      msime_ibus_configure(initial.dump());
      engine = create_engine();
      seen = Observation{};
      invoke("FocusIn");
      require(seen.mode_registered && seen.input_enabled &&
                  !seen.preedit_visible && !seen.lookup_visible,
              "Missing default mode did not use Windows Chinese input");
      invoke("FocusOut");
      invoke("FocusIn");
      require(seen.mode_sensitive && seen.input_enabled && seen.smart_punctuation_sensitive,
              "Chinese refocus did not restore the mode menu with a session");
      // The configured Ctrl shortcut switches the mode and the scope remembers the new one - that is what Windows does, whichever scope is configured, and what this host does. Like Windows, the release toggles but still reaches the application, so the switch is read from the published mode. Toggle twice, and check the mode each time.
      require(!key(IBUS_Control_L, IBUS_CONTROL_MASK) &&
                  !key(IBUS_Control_L, IBUS_RELEASE_MASK),
              "Configured Ctrl shortcut consumed a modifier event");
      require(!seen.input_enabled,
              "Configured Ctrl shortcut did not leave Chinese input");
      require(!key(IBUS_Control_L, IBUS_CONTROL_MASK) &&
                  !key(IBUS_Control_L, IBUS_RELEASE_MASK),
              "Configured Ctrl shortcut consumed a modifier event in passthrough");
      require(seen.input_enabled,
              "Configured Ctrl shortcut did not return to Chinese input");
      phrase();
      require(seen.input_enabled && !seen.english_mode && seen.preedit == "nihao" &&
                  !seen.candidates.empty() && seen.candidates.front() == "你好",
              "Chinese default did not restore Chinese candidates");
      require(preedit_underlined(seen), "Typed composition preedit was not single-underlined");
      invoke("Reset");
      invoke("FocusOut");
      invoke("FocusIn");
      require(seen.input_enabled && key('n') && !seen.english_mode,
              "Refocus failed to preserve the selected Chinese mode");
      invoke("Reset");
      invoke("PropertyActivate", g_variant_new("(su)", "ShuangpinProfile/ziranma", PROP_STATE_CHECKED));
      require(seen.input_enabled && key('n') && !seen.english_mode,
              "Session recreation failed to preserve the selected Chinese mode");
      invoke("Reset");
      ibus_object_destroy(IBUS_OBJECT(engine));
      g_object_unref(engine);
      engine = create_engine();
      seen = Observation{};
      invoke("FocusIn");
      require(seen.input_enabled && key('n') && !seen.english_mode,
              "New host did not apply the Chinese default after mode reset");
      invoke("Reset");
      // Switching input sources disables the engine; ordinary refocus above
      // must preserve mode, but reactivation starts from the configured default.
      invoke("PropertyActivate", g_variant_new("(su)", "InputMode", PROP_STATE_CHECKED));
      invoke("Disable");
      invoke("FocusIn");
      invoke("Enable");
      require(key('n'), "Input source reactivation did not restore the Chinese default");
      require(seen.input_enabled && seen.mode_sensitive && seen.preedit_visible,
              "Input source reactivation did not restore the Chinese presentation");
    }
    ibus_object_destroy(IBUS_OBJECT(engine));
    g_object_unref(engine);
    {
      const auto socket = (root / "online.sock").string();
      TranslationProviderFixture provider(socket);
      auto online = options;
      online.erase("preferences_directory");
      online["online_provider_socket"] = socket;
      online["preferences"]["cloud_candidates"] = true;
      online["preferences"]["candidate_page_size"] = 9;
      online["preferences"]["ai_assistant"]["enabled"] = false;
      msime_ibus_configure(online.dump());
      engine = create_engine();
      seen = Observation{};
      invoke("FocusIn");
      auto settle_online = [&] {
        const auto deadline = g_get_monotonic_time() + 1700000;
        while (g_get_monotonic_time() < deadline) {
          while (g_main_context_iteration(nullptr, FALSE)) {}
          g_usleep(1000);
        }
      };
      // Online requests are debounced, so settling for a fixed duration before
      // reading an exact count is a race the loaded machine loses. Wait for the
      // request to arrive, then settle to prove no second one follows it.
      auto await_online = [&](unsigned expected) {
        const auto deadline = g_get_monotonic_time() + 5 * G_USEC_PER_SEC;
        while (provider.online_requests.load() < expected &&
               g_get_monotonic_time() < deadline) {
          while (g_main_context_iteration(nullptr, FALSE)) {}
          g_usleep(1000);
        }
        settle_online();
        return provider.online_requests.load() == expected;
      };
      phrase();
      require(await_online(1),
              ("Synthetic online provider request count is not 1: " +
               std::to_string(provider.online_requests))
                  .c_str());
      invoke("Reset");
      phrase();
      require(await_online(2),
              ("New input did not request cloud candidates exactly once: " +
               std::to_string(provider.online_requests))
                  .c_str());
      invoke("PropertyActivate", g_variant_new("(su)", "CloudCandidates", PROP_STATE_UNCHECKED));
      invoke("Reset");
      phrase();
      settle_online();
      require(provider.online_requests == 2,
              "Disabled cloud and AI still dispatched an online request");
      provider.return_online_candidate = true;
      invoke("PropertyActivate", g_variant_new("(su)", "CloudCandidates", PROP_STATE_CHECKED));
      require(await_online(3),
              ("Re-enabled cloud candidates did not request input: " +
               std::to_string(provider.online_requests))
                  .c_str());
      require(std::any_of(seen.candidates.begin(), seen.candidates.end(),
                          [](const std::string &text) { return text == "云端测试 ☁️"; }),
              "Cloud reply lost Engine identity when AI was disabled");
      online["online_provider_socket"] = (root / "missing-online.sock").string();
      msime_ibus_configure(online.dump());
      require(wait_until([&] {
                return std::find(seen.candidates.begin(), seen.candidates.end(), "云端测试 ☁️") ==
                       seen.candidates.end();
              }), "Changing the online socket left the previous provider's cloud candidate visible");
      require(seen.preedit == "nihao", "Changing the online socket ended the active composition");
      ibus_object_destroy(IBUS_OBJECT(engine));
      g_object_unref(engine);
      provider.return_online_candidate = false;
      online["online_provider_socket"] = socket;
      online["preferences"]["cloud_candidates"] = false;
      online["preferences"]["ai_assistant"]["enabled"] = true;
      // Candidate translations share the fixture socket through the online fallback, so the private-field block below can prove translation requests stop there too.
      online["preferences"]["candidate_translations"] = true;
      online["preferences"]["translation_target_language"] = "fr";
      msime_ibus_configure(online.dump());
      engine = create_engine();
      seen = Observation{};
      invoke("FocusIn");
      for (char c : std::string("zaijian"))
        require(key(c), "AI-only fixture input was not consumed");
      settle_online();
      require(provider.online_requests == 4,
              ("Disabling cloud also disabled configured AI requests: " +
               std::to_string(provider.online_requests))
                  .c_str());
      // Windows AiAssistant shows a cached answer before the idle delay, so every input change also sends an immediate cache-only probe; those never reach the network and are not part of the debounced count above.
      require(provider.ai_cache_probes > 0, "AI input did not send the immediate cache probe");
      // Private and no-spellcheck fields keep their pinyin and committed text on the machine, as Fcitx5 does: no cloud, AI or translation request while typing there, and nothing committed there reaches the next field's AI context.
      require(provider.requests > 0, "Ordinary field did not request candidate translations");
      auto content_hints = [&](guint hints) {
        invoke("Set", g_variant_new("(ssv)", "org.freedesktop.IBus.Engine", "ContentType",
                                    g_variant_new("(uu)", IBUS_INPUT_PURPOSE_FREE_FORM, hints)));
      };
      content_hints(IBUS_INPUT_HINT_PRIVATE);
      const auto translations_before = provider.requests.load();
      const auto probes_before = provider.ai_cache_probes.load();
      const auto private_before = seen.committed;
      phrase();
      require(key(IBUS_space) && seen.committed == private_before + "你好",
              "Private field did not commit the phrase");
      for (char c : std::string("zaijian"))
        require(key(c), "Private field input was not consumed");
      settle_online();
      require(provider.online_requests == 4,
              ("Private field dispatched an online request: " +
               std::to_string(provider.online_requests))
                  .c_str());
      require(provider.requests == translations_before,
              "Private field dispatched a candidate translation request");
      require(provider.ai_cache_probes == probes_before,
              "Private field dispatched an AI cache probe");
      content_hints(0);
      for (char c : std::string("zaijian"))
        require(key(c), "Ordinary field input was not consumed after a private field");
      require(await_online(5),
              ("Ordinary field after a private field did not resume AI requests: " +
               std::to_string(provider.online_requests))
                  .c_str());
      require(provider.requests > translations_before,
              "Ordinary field after a private field did not resume candidate translations");
      const auto contexts = provider.online_ai_contexts();
      require(!contexts.empty() && contexts.back().find("你好") == std::string::npos,
              "Text committed in a private field reached the next AI context");
      content_hints(IBUS_INPUT_HINT_NO_SPELLCHECK);
      const auto no_spellcheck_translations = provider.requests.load();
      for (char c : std::string("zaijian"))
        require(key(c), "No-spellcheck field input was not consumed");
      settle_online();
      require(provider.online_requests == 5, "No-spellcheck field dispatched an online request");
      require(provider.requests == no_spellcheck_translations,
              "No-spellcheck field dispatched a candidate translation request");
      ibus_object_destroy(IBUS_OBJECT(engine));
      g_object_unref(engine);
    }
    {
      auto offline = options;
      offline.erase("preferences_directory");
      offline["preferences"]["candidate_translations"] = false;
      offline["preferences"]["candidate_english_gloss"] = true;
      msime_ibus_configure(offline.dump());
      engine = create_engine();
      seen = Observation{};
      invoke("FocusIn");
      phrase();
      const auto deadline = g_get_monotonic_time() + 2000000;
      while ((seen.candidates.empty() || seen.candidates.front().find(" · ") == std::string::npos) &&
             g_get_monotonic_time() < deadline) {
        while (g_main_context_iteration(nullptr, FALSE)) {}
        g_usleep(1000);
      }
      require(!seen.candidates.empty() && seen.candidates.front().find("你好 · ") == 0,
              "Packaged offline gloss did not render without a provider");
      require(seen.preedit == "nihao" && seen.committed.empty(),
              "Offline gloss changed the active composition");
      require(key(IBUS_space) && seen.committed == "你好",
              "Offline gloss leaked into committed candidate text");
      ibus_object_destroy(IBUS_OBJECT(engine));
      g_object_unref(engine);
    }
    {
      auto offline = options;
      offline.erase("preferences_directory");
      offline["preferences"]["candidate_translations"] = false;
      offline["preferences"]["candidate_english_gloss"] = false;
      msime_ibus_configure(offline.dump());
      engine = create_engine();
      seen = Observation{};
      invoke("FocusIn");
      phrase();
      const auto deadline = g_get_monotonic_time() + 800000;
      while (g_get_monotonic_time() < deadline) {
        while (g_main_context_iteration(nullptr, FALSE)) {}
        g_usleep(1000);
      }
      require(std::none_of(seen.candidates.begin(), seen.candidates.end(),
                           [](const std::string &text) {
                             return text.find(" · ") != std::string::npos;
                           }),
              "Disabled English gloss unexpectedly rendered");
      ibus_object_destroy(IBUS_OBJECT(engine));
      g_object_unref(engine);
    }
    {
      const auto socket = (root / "translation.sock").string();
      TranslationProviderFixture provider(socket);
      auto translated = options;
      translated.erase("preferences_directory");
      translated["translation_provider_socket"] = socket;
      translated["preferences"]["translation_target_language"] = "fr";
      translated["preferences"]["candidate_page_size"] = 9;
      translated["preferences"]["candidate_translations"] = false;
      // 这一段核对整页的离线命中与在线补查（其他行的未命中去问 provider），是「全部」范围的行为；「仅当前高亮」见 --translation-scope。
      translated["preferences"]["candidate_translation_scope"] = "all";
      msime_ibus_configure(translated.dump());
      engine = create_engine();
      seen = Observation{};
      invoke("FocusIn");
      auto translated_page = [&] {
        return !seen.candidates.empty() &&
               seen.candidates.front().find("synthetic gloss") != std::string::npos;
      };
      auto wait_translation = [&] {
        const auto deadline = g_get_monotonic_time() + 2000000;
        while (!translated_page() && g_get_monotonic_time() < deadline) {
          while (g_main_context_iteration(nullptr, FALSE)) {}
          g_usleep(1000);
        }
        require(translated_page(), "Synthetic candidate translation did not render");
      };
      phrase();
      require(!translated_page(), "Initially disabled translations showed glosses");
      invoke("PropertyActivate", g_variant_new("(su)", "CandidateTranslations", PROP_STATE_CHECKED));
      require(seen.preedit == "nihao" && seen.committed.empty(),
              "Enabling translation disturbed the active composition");
      wait_translation();
      const auto settled = g_get_monotonic_time() + 1200000;
      while (g_get_monotonic_time() < settled) {
        while (g_main_context_iteration(nullptr, FALSE)) {}
        g_usleep(1000);
      }
      require(provider.requests == 1, "Unchanged translation page repeated provider requests");
      invoke("PropertyActivate", g_variant_new("(su)", "TranslationLanguage/de", PROP_STATE_CHECKED));
      wait_translation();
      require(provider.requests == 2, "Translation target change did not request a new page");
      invoke("Reset");
      phrase();
      wait_translation();
      require(provider.requests == 3, "New composition reused a stale translation request");
      invoke("PropertyActivate", g_variant_new("(su)", "CandidateTranslations", PROP_STATE_UNCHECKED));
      require(!translated_page(), "Disabling candidate translations left glosses visible");
      invoke("PropertyActivate", g_variant_new("(su)", "CandidateTranslations", PROP_STATE_CHECKED));
      wait_translation();
      require(provider.requests == 4, "Re-enabling translation did not refresh the current page");
      provider.hold_responses = true;
      invoke("PropertyActivate", g_variant_new("(su)", "TranslationLanguage/en", PROP_STATE_CHECKED));
      const auto local_deadline = g_get_monotonic_time() + 2000000;
      while ((provider.requests < 5 || seen.candidates.empty() ||
              seen.candidates.front().find("你好 · ") != 0 || translated_page()) &&
             g_get_monotonic_time() < local_deadline) {
        while (g_main_context_iteration(nullptr, FALSE)) {}
        g_usleep(1000);
      }
      require(provider.requests == 5 && !seen.candidates.empty() &&
                  seen.candidates.front().find("你好 · ") == 0 && !translated_page(),
              "Offline hits waited for the online fallback response");
      const auto local_hit = seen.candidates.front();
      require(provider.english_greeting_requests == 0,
              "Offline dictionary hit was also sent to the online provider");
      provider.hold_responses = false;
      // Releasing the provider is not the last step: the reply is read on a
      // worker thread, merged on an idle turn, and any re-query behind it waits
      // out the 500ms translation debounce and a 150ms settle tick. Two seconds
      // covered that only when the machine was idle. This asserts that the miss
      // eventually merges, not how fast.
      const auto remote_deadline = g_get_monotonic_time() + 8 * G_USEC_PER_SEC;
      auto has_remote_gloss = [&] {
        return std::any_of(seen.candidates.begin(), seen.candidates.end(),
            [](const std::string &text) { return text.find("synthetic gloss") != std::string::npos; });
      };
      while (!has_remote_gloss() && g_get_monotonic_time() < remote_deadline) {
        while (g_main_context_iteration(nullptr, FALSE)) {}
        g_usleep(1000);
      }
      {
        std::string observed;
        for (const auto &candidate : seen.candidates)
          observed += "[" + candidate + "]";
        require(has_remote_gloss() &&
                  std::find(seen.candidates.begin(), seen.candidates.end(), local_hit) !=
                      seen.candidates.end(),
                ("Online misses did not merge with the displayed offline hits: gloss=" +
                 std::to_string(has_remote_gloss()) + " local_hit=[" + local_hit +
                 "] candidates=" + observed)
                    .c_str());
      }
      // A fresh host with no online socket must reuse the persisted misses.
      ibus_object_destroy(IBUS_OBJECT(engine));
      g_object_unref(engine);
      auto learned = translated;
      learned.erase("translation_provider_socket");
      learned["preferences"]["candidate_translations"] = true;
      learned["preferences"]["translation_target_language"] = "en";
      msime_ibus_configure(learned.dump());
      engine = create_engine();
      seen = Observation{};
      invoke("FocusIn");
      phrase();
      const auto learned_deadline = g_get_monotonic_time() + 2000000;
      while (!has_remote_gloss() && g_get_monotonic_time() < learned_deadline) {
        while (g_main_context_iteration(nullptr, FALSE)) {}
        g_usleep(1000);
      }
      require(has_remote_gloss() && provider.requests == 5,
              "Learned translation did not survive host restart without an online provider");
      ibus_object_destroy(IBUS_OBJECT(engine));
      g_object_unref(engine);
      learned["translation_provider_socket"] = socket;
      msime_ibus_configure(learned.dump());
      engine = create_engine();
      seen = Observation{};
      invoke("FocusIn");
      provider.tag_responses = true;
      // Observe every publication, not only the final page: a stale gloss
      // must never flash after changing target, composition or focus.
      for (unsigned boundary : {0u, 1u, 2u}) {
        provider.hold_responses = true;
        const auto previous = provider.requests.load();
        invoke("PropertyActivate", g_variant_new("(su)", "TranslationLanguage/fr", PROP_STATE_CHECKED));
        invoke("Reset");
        phrase();
        const auto pending_deadline = g_get_monotonic_time() + 2000000;
        while (provider.requests == previous && g_get_monotonic_time() < pending_deadline) {
          while (g_main_context_iteration(nullptr, FALSE)) {}
          g_usleep(1000);
        }
        require(provider.requests == previous + 1, "Delayed translation request did not start");
        seen.forbidden_gloss = "synthetic gloss [" + std::to_string(previous + 1) + "]";
        seen.forbidden_gloss_seen = false;
        if (boundary == 0) {
          invoke("PropertyActivate", g_variant_new("(su)", "TranslationLanguage/de", PROP_STATE_CHECKED));
        } else {
          if (boundary == 2) {
            invoke("FocusOut");
            invoke("FocusIn");
          } else {
            invoke("Reset");
          }
          phrase();
        }
        provider.hold_responses = false;
        const auto expected = "synthetic gloss [" + std::to_string(previous + 2) + "]";
        const auto replacement_deadline = g_get_monotonic_time() + 2500000;
        auto replacement_visible = [&] {
          return !seen.candidates.empty() && seen.candidates.front().find(expected) != std::string::npos;
        };
        while (!replacement_visible() && g_get_monotonic_time() < replacement_deadline) {
          while (g_main_context_iteration(nullptr, FALSE)) {}
          g_usleep(1000);
        }
        require(replacement_visible() && provider.requests == previous + 2,
                "New translation state did not replace the delayed request");
        require(!seen.forbidden_gloss_seen,
                "Delayed translation was published across a state boundary");
        require(seen.preedit == "nihao" && seen.committed.empty(),
                "Delayed translation changed composition or committed text");
        seen.forbidden_gloss.clear();
      }
      ibus_object_destroy(IBUS_OBJECT(engine));
      g_object_unref(engine);
    }
    {
      const auto socket = (root / "translation-preferences.sock").string();
      TranslationProviderFixture provider(socket);
      provider.tag_responses = true;
      const auto directory = root / "translation-preferences";
      std::filesystem::create_directory(directory);
      auto translated = options;
      translated["translation_provider_socket"] = socket;
      translated["preferences_directory"] = directory.string();
      translated["preferences"]["candidate_translations"] = true;
      translated["preferences"]["candidate_english_gloss"] = false;
      translated["preferences"]["translation_target_language"] = "fr";
      translated["preferences"]["custom_translation"]["enabled"] = false;
      translated["preferences"]["niutrans"]["enabled"] = false;
      auto save = [&](unsigned revision) {
        std::ofstream(directory / "next.json") << nlohmann::json{
            {"format_version", 1}, {"revision", revision},
            {"preferences", translated.at("preferences")}}.dump();
        std::filesystem::rename(directory / "next.json",
                                directory / "preferences.json");
      };
      save(1);
      msime_ibus_configure(translated.dump());
      engine = create_engine();
      seen = Observation{};
      invoke("FocusIn");
      phrase();
      const auto first_deadline =
          g_get_monotonic_time() + 3 * G_USEC_PER_SEC;
      while ((seen.candidates.empty() ||
              seen.candidates.front().find("synthetic gloss [1]") ==
                  std::string::npos) &&
             g_get_monotonic_time() < first_deadline) {
        while (g_main_context_iteration(nullptr, FALSE)) {}
        g_usleep(1000);
      }
      require(provider.requests == 1 && !seen.candidates.empty() &&
                  seen.candidates.front().find("synthetic gloss [1]") !=
                      std::string::npos,
              "Initial translation provider result did not render");
      seen.committed.clear();
      auto translation_commit = call(
          client, destination, "ProcessKeyEvent",
          g_variant_new("(uuu)", IBUS_Return, 0, IBUS_CONTROL_MASK));
      gboolean translation_handled = FALSE;
      g_variant_get(translation_commit, "(b)", &translation_handled);
      g_variant_unref(translation_commit);
      // The candidate window is hidden on a 24ms timer, not in the same turn as
      // the commit: the host defers it so a composition that briefly empties its
      // candidate list does not flicker the panel. Wait for the condition rather
      // than reading a value that is deliberately not there yet.
      const auto translation_hidden = g_get_monotonic_time() + 2 * G_USEC_PER_SEC;
      while (seen.lookup_visible && g_get_monotonic_time() < translation_hidden) {
        while (g_main_context_iteration(nullptr, FALSE)) {}
        g_usleep(1000);
      }
      require(translation_handled &&
                  seen.committed.find("synthetic gloss [1]") != std::string::npos &&
                  !seen.preedit_visible && !seen.lookup_visible,
              ("Ctrl+Enter did not commit the rendered candidate translation: handled=" +
               std::to_string(static_cast<int>(translation_handled)) + " committed=[" +
               seen.committed + "] preedit=" + std::to_string(seen.preedit_visible) +
               " lookup=" + std::to_string(seen.lookup_visible))
                  .c_str());
      invoke("Reset");
      provider.hold_responses = true;
      translated["preferences"]["niutrans"] = {
          {"enabled", true}, {"app_id", "synthetic-app"},
          {"apikey", "synthetic-key"}};
      save(2);
      // Ctrl+Enter above committed the gloss and cancelled the composition, so
      // there are no candidates left. `translation_schedule` returns early when
      // the view has none - correctly, since there is nothing to translate - so
      // without composing again this wait could never end. What is checked here
      // is therefore that the next composition asks the provider again rather
      // than reusing the gloss from before the preference change; it does not
      // also prove the request was made for candidates that were already on
      // screen, which this fixture has no composition left to show.
      phrase();
      const auto changed_deadline =
          g_get_monotonic_time() + 5 * G_USEC_PER_SEC;
      auto old_translation_visible = [&] {
        return std::any_of(
            seen.candidates.begin(), seen.candidates.end(),
            [](const std::string &text) {
              return text.find("synthetic gloss [1]") != std::string::npos;
            });
      };
      while ((provider.requests < 2 || old_translation_visible()) &&
             g_get_monotonic_time() < changed_deadline) {
        while (g_main_context_iteration(nullptr, FALSE)) {}
        g_usleep(1000);
      }
      require(provider.requests == 2,
              "NiuTrans preference change did not request a new translation");
      require(!old_translation_visible(),
              "NiuTrans preference change left the previous provider gloss visible");
      provider.hold_responses = false;
      const auto replacement_deadline =
          g_get_monotonic_time() + 3 * G_USEC_PER_SEC;
      while ((seen.candidates.empty() ||
              seen.candidates.front().find("synthetic gloss [2]") ==
                  std::string::npos) &&
             g_get_monotonic_time() < replacement_deadline) {
        while (g_main_context_iteration(nullptr, FALSE)) {}
        g_usleep(1000);
      }
      require(!seen.candidates.empty() &&
                  seen.candidates.front().find("synthetic gloss [2]") !=
                      std::string::npos,
              "Updated translation provider result did not replace the cleared gloss");
      ibus_object_destroy(IBUS_OBJECT(engine));
      g_object_unref(engine);
    }
    {
      const auto socket = (root / "translation-multi-sense.sock").string();
      TranslationProviderFixture provider(socket);
      provider.multi_sense = true;
      auto translated = options;
      translated.erase("preferences_directory");
      translated["translation_provider_socket"] = socket;
      translated["preferences"]["candidate_translations"] = true;
      translated["preferences"]["candidate_page_size"] = 2;
      // Not English. The packaged msime-english.db answers 你好 offline with the single
      // sense "hello", and an offline hit is shown without ever reaching the
      // provider - which is the documented behaviour and what Windows does. With
      // English as the target, the provider's multi-sense gloss therefore landed
      // on the second candidate only, the highlighted one carried "hello", and
      // Ctrl+Enter committed that single sense instead of opening the page this
      // case exists to check. Any other target language goes straight online.
      translated["preferences"]["translation_target_language"] = "ja";
      msime_ibus_configure(translated.dump());
      engine = create_engine();
      seen = Observation{};
      invoke("FocusIn");
      phrase();
      const auto deadline = g_get_monotonic_time() + 3000000;
      while ((seen.candidates.empty() ||
              seen.candidates.front().find("first sense") == std::string::npos) &&
             g_get_monotonic_time() < deadline) {
        while (g_main_context_iteration(nullptr, FALSE)) {}
        g_usleep(1000);
      }
      require(provider.requests == 1 && !seen.candidates.empty(),
              "Multi-sense translation did not render");
      seen.committed.clear();
      auto translation_commit = call(
          client, destination, "ProcessKeyEvent",
          g_variant_new("(uuu)", IBUS_Return, 0, IBUS_CONTROL_MASK));
      gboolean translation_handled = FALSE;
      g_variant_get(translation_commit, "(b)", &translation_handled);
      g_variant_unref(translation_commit);
      {
        std::string shown;
        for (const auto &candidate : seen.candidates)
          shown += (shown.empty() ? "" : "|") + candidate;
        require(translation_handled && seen.candidates.size() == 2 &&
                    seen.candidates[0] == "first sense" &&
                    seen.candidates[1] == "second sense" && seen.committed.empty(),
                ("Ctrl+Enter did not open the multi-sense translation page: handled=" +
                 std::to_string(static_cast<int>(translation_handled)) + " candidates=[" +
                 shown + "] committed=[" + seen.committed + "]")
                    .c_str());
      }
      invoke("CandidateClicked", g_variant_new("(uuu)", 1, 1, 0));
      // The candidate window closes on the host's 24ms anti-flicker timer, not in
      // the same turn as the commit; wait for it rather than for a duration.
      const auto sense_hidden = g_get_monotonic_time() + 2 * G_USEC_PER_SEC;
      while (seen.lookup_visible && g_get_monotonic_time() < sense_hidden) {
        while (g_main_context_iteration(nullptr, FALSE)) {}
        g_usleep(1000);
      }
      require(seen.committed == "second sense" && !seen.preedit_visible &&
                  !seen.lookup_visible,
              ("Selecting a translated sense did not commit and close the page: committed=[" +
               seen.committed + "] preedit=" + std::to_string(seen.preedit_visible) +
               " lookup=" + std::to_string(seen.lookup_visible))
                  .c_str());
      ibus_object_destroy(IBUS_OBJECT(engine));
      g_object_unref(engine);
    }
    // A panel that reports the wheel as CandidateClicked button 4/5 pages the translated senses only with 鼠标滚轮 on; with it off the wheel does nothing, as on Windows and on the ordinary candidate page. One sense per page so a page change is visible.
    {
      const auto socket = (root / "translation-wheel.sock").string();
      TranslationProviderFixture provider(socket);
      provider.multi_sense = true;
      for (const bool wheel : {false, true}) {
        auto translated = options;
        translated.erase("preferences_directory");
        translated["translation_provider_socket"] = socket;
        translated["preferences"]["candidate_translations"] = true;
        translated["preferences"]["candidate_page_size"] = 1;
        translated["preferences"]["translation_target_language"] = "ja";
        translated["preferences"]["navigation"]["mouse_wheel"] = wheel;
        msime_ibus_configure(translated.dump());
        engine = create_engine();
        seen = Observation{};
        invoke("FocusIn");
        phrase();
        const auto deadline = g_get_monotonic_time() + 3000000;
        while ((seen.candidates.empty() ||
                seen.candidates.front().find("first sense") == std::string::npos) &&
               g_get_monotonic_time() < deadline) {
          while (g_main_context_iteration(nullptr, FALSE)) {}
          g_usleep(1000);
        }
        require(!seen.candidates.empty() &&
                    seen.candidates.front().find("first sense") != std::string::npos,
                "Multi-sense translation did not render for the wheel check");
        seen.committed.clear();
        auto opened = call(client, destination, "ProcessKeyEvent",
                           g_variant_new("(uuu)", IBUS_Return, 0, IBUS_CONTROL_MASK));
        g_variant_unref(opened);
        require(seen.candidates == std::vector<std::string>{"first sense"},
                "Ctrl+Enter did not open the one-per-page translation list");
        invoke("CandidateClicked", g_variant_new("(uuu)", 0, 5, 0));
        const auto expected = wheel ? "second sense" : "first sense";
        require(seen.candidates == std::vector<std::string>{expected} &&
                    seen.committed.empty() && seen.lookup_visible,
                (std::string(wheel ? "Wheel with 鼠标滚轮 on did not page"
                                   : "Wheel with 鼠标滚轮 off paged") +
                 " the translation list: shown=[" +
                 (seen.candidates.empty() ? std::string{} : seen.candidates.front()) + "]")
                    .c_str());
        ibus_object_destroy(IBUS_OBJECT(engine));
        g_object_unref(engine);
      }
    }
    // Tab and Shift+Tab page the translated senses like an ordinary candidate page while the shared Tab binding is on. With it off Tab keeps leaving the temporary page: the ordinary candidate is committed and the key goes to the application. One sense per page so a page change is visible.
    {
      const auto socket = (root / "translation-tab.sock").string();
      TranslationProviderFixture provider(socket);
      provider.multi_sense = true;
      for (const bool tab : {true, false}) {
        auto translated = options;
        translated.erase("preferences_directory");
        translated["translation_provider_socket"] = socket;
        translated["preferences"]["candidate_translations"] = true;
        translated["preferences"]["candidate_page_size"] = 1;
        translated["preferences"]["translation_target_language"] = "ja";
        translated["preferences"]["navigation"]["tab"] = tab;
        msime_ibus_configure(translated.dump());
        engine = create_engine();
        seen = Observation{};
        invoke("FocusIn");
        phrase();
        require(wait_until([&] {
                  return !seen.candidates.empty() &&
                         seen.candidates.front().find("first sense") != std::string::npos;
                }),
                "Multi-sense translation did not render for the Tab check");
        seen.committed.clear();
        auto opened = call(client, destination, "ProcessKeyEvent",
                           g_variant_new("(uuu)", IBUS_Return, 0, IBUS_CONTROL_MASK));
        g_variant_unref(opened);
        require(seen.candidates == std::vector<std::string>{"first sense"},
                "Ctrl+Enter did not open the one-per-page translation list for the Tab check");
        auto shown = [&] {
          return seen.candidates.empty() ? std::string{} : seen.candidates.front();
        };
        if (tab) {
          const auto expect_page = [&](bool handled, const char *expected, const char *what) {
            require(handled && seen.candidates == std::vector<std::string>{expected} &&
                        seen.committed.empty() && seen.lookup_visible,
                    (std::string(what) + " did not page the translation list: handled=" +
                     std::to_string(handled) + " shown=[" + shown() + "] committed=[" +
                     seen.committed + "]")
                        .c_str());
          };
          expect_page(key(IBUS_Tab), "second sense", "Tab");
          // The last page stays put, as Page Down does on the translation list.
          expect_page(key(IBUS_Tab), "second sense", "Tab on the last page");
          expect_page(key(IBUS_ISO_Left_Tab, IBUS_SHIFT_MASK), "first sense", "Shift+ISO_Left_Tab");
          expect_page(key(IBUS_Tab), "second sense", "Tab after paging back");
          expect_page(key(IBUS_Tab, IBUS_SHIFT_MASK), "first sense", "Shift+Tab");
        } else {
          const bool tab_forwarded = !key(IBUS_Tab);
          settle_lookup();
          require(tab_forwarded && !seen.committed.empty() &&
                      seen.committed.find("sense") == std::string::npos &&
                      !seen.preedit_visible && !seen.lookup_visible,
                  ("Disabled Tab did not leave the translation list for the application: forwarded=" +
                   std::to_string(tab_forwarded) + " committed=[" + seen.committed +
                   "] preedit=" + std::to_string(seen.preedit_visible) + " lookup=" +
                   std::to_string(seen.lookup_visible))
                      .c_str());
        }
        ibus_object_destroy(IBUS_OBJECT(engine));
        g_object_unref(engine);
      }
    }
    {
      const auto oversized_history_path = root / "clipboard-oversized-history.json";
      std::ofstream(oversized_history_path)
          << nlohmann::json::array({"synthetic-old", std::string(1024 * 1024, 'x')}).dump();
      auto oversized_clipboard = options;
      oversized_clipboard["clipboard_history_path"] = oversized_history_path.string();
      oversized_clipboard["preferences"]["clipboard_history"] = true;
      msime_ibus_configure(oversized_clipboard.dump());
      engine = create_engine();
      seen = Observation{};
      invoke("FocusIn");
      const auto oversized_deadline = g_get_monotonic_time() + 3000000;
      while (seen.clipboard_clear_name.empty() &&
             g_get_monotonic_time() < oversized_deadline) {
        while (g_main_context_iteration(nullptr, FALSE)) {
        }
        g_usleep(1000);
      }
      require(!seen.clipboard_clear_name.empty(),
              "Oversized clipboard history did not finish loading");
      require(!seen.clipboard_clear_sensitive,
              "Oversized clipboard history exposed entries to the menu");
      ibus_object_destroy(IBUS_OBJECT(engine));
      g_object_unref(engine);
    }
    {
      const auto history_path = root / "clipboard-generation-history.json";
      std::ofstream(history_path)
          << nlohmann::json::array({"synthetic-old"}).dump();
      auto clipboard = options;
      clipboard["clipboard_history_path"] = history_path.string();
      clipboard["preferences"]["clipboard_history"] = true;
      msime_ibus_configure(clipboard.dump());
      engine = create_engine();
      seen = Observation{};
      invoke("FocusIn");
      auto wait_clipboard = [&](auto ready) {
        const auto deadline = g_get_monotonic_time() + 3000000;
        while (!ready() && g_get_monotonic_time() < deadline) {
          while (g_main_context_iteration(nullptr, FALSE)) {
          }
          g_usleep(1000);
        }
        return ready();
      };
      require(wait_clipboard([&] {
                return seen.clipboard_clear_sensitive &&
                       !seen.clipboard_clear_name.empty();
              }),
              "Synthetic clipboard history did not publish a clear action");
      const auto stale_clear = seen.clipboard_clear_name;
      const auto replacement = history_path.string() + ".next";
      std::ofstream(replacement)
          << nlohmann::json::array({"synthetic-new"}).dump();
      std::filesystem::rename(replacement, history_path);
      require(wait_clipboard([&] {
                return seen.clipboard_clear_sensitive &&
                       seen.clipboard_clear_name != stale_clear;
              }),
              "Clipboard replacement did not publish a fresh clear action");
      invoke("PropertyActivate",
             g_variant_new("(su)", stale_clear.c_str(), PROP_STATE_UNCHECKED));
      require(std::filesystem::exists(history_path) &&
                  nlohmann::json::parse(std::ifstream(history_path)) ==
                      nlohmann::json::array({"synthetic-new"}),
              "Stale clipboard clear action deleted refreshed history");
      invoke("PropertyActivate",
             g_variant_new("(su)", seen.clipboard_clear_name.c_str(),
                           PROP_STATE_UNCHECKED));
      require(!std::filesystem::exists(history_path),
              "Current clipboard clear action did not delete history");
      ibus_object_destroy(IBUS_OBJECT(engine));
      g_object_unref(engine);
    }
    msime_ibus_configure(options.dump());
    engine = create_engine();
    seen = Observation{};
    invoke("FocusIn");
    require(seen.mode_registered && seen.input_enabled && seen.mode_sensitive &&
                seen.clipboard_toggle_sensitive,
            "Initial input and clipboard properties were not available");
    require(seen.desktop_help && seen.desktop_feedback && seen.desktop_dictionary,
            "Linux desktop tools did not publish help, feedback and dictionary routes");
    require(!seen.helpcode_schema_pack_visible,
            "IBus exposed an empty helpcode-pack marker without a selected pack");
    // The marker stays in the same fixed menu when a pack becomes configured,
    // but its visibility must flip on for the active pack.
    ibus_object_destroy(IBUS_OBJECT(engine));
    g_object_unref(engine);
    auto packed_options = options;
    packed_options["preferences"]["plugins"]["helpcode_pack_quanpin"] = "synthetic-pack";
    msime_ibus_configure(packed_options.dump());
    engine = create_engine();
    seen = Observation{};
    invoke("FocusIn");
    require(seen.helpcode_schema_pack_visible,
            "IBus hid the active helpcode-pack marker");
    ibus_object_destroy(IBUS_OBJECT(engine));
    g_object_unref(engine);
    msime_ibus_configure(options.dump());
    engine = create_engine();
    seen = Observation{};
    invoke("FocusIn");
    {
      // 顶层按 macOS 输入法菜单的顺序：中文输入、英文候选模式；繁体、全角、标点、译文；输入方案、主题；显示工具栏与工具栏子菜单、表情面板、云剪贴板、云词库、屏幕键盘、手写、语音；设置、关于；之后才是 Linux 独有的词库…。背单词不在顶层（kimpanel 会把顶层属性画成常驻按钮），在「桌面工具」子菜单里，没有待复习时注册成不可见。
      std::vector<std::string> design{
          "InputMode", "EnglishMode", "Separator/Mode", "TraditionalOutput", "CharacterMode", "Punctuation",
          "CandidateTranslations", "Separator/Switches", "Scheme", "GlobalTheme", "Separator/Scheme",
          "DesktopTools/ToolbarEnabled", "LinuxToolbar", "DesktopTools/Emoji", "DesktopTools/CloudClipboard",
          "DesktopTools/CloudDictionary", "DesktopTools/Keyboard", "DesktopTools/Handwriting", "VoiceInput",
          "VoiceCancel", "Separator/Tools", "DesktopTools/Settings", "DesktopTools/About", "Separator/Design",
          "DesktopTools/Dictionary"};
#ifdef MSIME_HAS_QUICK_PHRASE_CLEAR_SETTINGS
      design.push_back("DesktopTools/QuickPhraseClear");
#endif
      require(seen.registered_keys.size() > design.size() &&
                  std::equal(design.begin(), design.end(), seen.registered_keys.begin()),
              "IBus properties were not registered in the macOS menu order");
      require(std::find(seen.registered_keys.begin(), seen.registered_keys.end(), "DesktopTools/Vocabulary") ==
                      seen.registered_keys.end() &&
                  seen.vocabulary_registered,
              "The vocabulary row was not registered inside 桌面工具");
      require(!seen.vocabulary_visible,
              "The vocabulary row was shown for a profile that never opened 背单词");
    }
    {
      const auto panel_marker = root / "panel-launches.log";
      const auto panel_launcher = root / "panel-launcher";
      std::ofstream(panel_launcher)
          << "#!/bin/sh\ncase \"$1\" in --route=*) route=${1#--route=} ;; *) route=\"unexpected: $*\" ;; esac\nprintf '%s\\n' \"$route\" >> \""
          << panel_marker.string() << "\"\n";
      std::filesystem::permissions(panel_launcher,
                                   std::filesystem::perms::owner_read |
                                       std::filesystem::perms::owner_write |
                                       std::filesystem::perms::owner_exec,
                                   std::filesystem::perm_options::replace);
      auto panel_routes = [&] {
        std::vector<std::string> routes;
        std::ifstream input(panel_marker);
        for (std::string route; std::getline(input, route);)
          routes.push_back(std::move(route));
        return routes;
      };
      auto wait_panel = [&](auto ready) {
        const auto deadline = g_get_monotonic_time() + 2000000;
        while (!ready() && g_get_monotonic_time() < deadline) {
          while (g_main_context_iteration(nullptr, FALSE)) {
          }
          g_usleep(1000);
        }
        return ready();
      };
      g_setenv("MSIME_CLIENT_SETTINGS_COMMAND", panel_launcher.c_str(), TRUE);
      invoke("PropertyActivate",
             g_variant_new("(su)", "Toolbar/Emoji", PROP_STATE_UNCHECKED));
      require(wait_panel([&] { return panel_routes().size() == 1; }) &&
                  panel_routes().front() == "emoji",
              "Active toolbar panel action did not launch its route");
      invoke("FocusOut");
      invoke("PropertyActivate",
             g_variant_new("(su)", "Toolbar/Emoji", PROP_STATE_UNCHECKED));
      g_usleep(100000);
      while (g_main_context_iteration(nullptr, FALSE)) {
      }
      require(panel_routes().size() == 1,
              "Stale toolbar panel action launched after focus out");
      invoke("FocusIn");
      invoke("Set", g_variant_new(
                        "(ssv)", "org.freedesktop.IBus.Engine", "ContentType",
                        g_variant_new("(uu)", IBUS_INPUT_PURPOSE_PASSWORD, 0)));
      invoke("PropertyActivate",
             g_variant_new("(su)", "Toolbar/Emoji", PROP_STATE_UNCHECKED));
      g_usleep(100000);
      while (g_main_context_iteration(nullptr, FALSE)) {
      }
      require(panel_routes().size() == 1,
              "Toolbar panel action launched in a restricted field");
      invoke("Set",
             g_variant_new(
                 "(ssv)", "org.freedesktop.IBus.Engine", "ContentType",
                 g_variant_new("(uu)", IBUS_INPUT_PURPOSE_FREE_FORM, 0)));
      invoke("PropertyActivate",
             g_variant_new("(su)", "DesktopTools/Help", PROP_STATE_UNCHECKED));
      invoke("PropertyActivate",
             g_variant_new("(su)", "DesktopTools/Feedback", PROP_STATE_UNCHECKED));
      invoke("PropertyActivate",
             g_variant_new("(su)", "DesktopTools/Dictionary", PROP_STATE_UNCHECKED));
      require(wait_panel([&] { return panel_routes().size() == 4; }),
              "Desktop help, feedback and dictionary actions did not launch settings routes");
      const auto routes = panel_routes();
      require(routes[1] == "settings:help" && routes[2] == "settings:feedback" &&
                  routes[3] == "settings:dictionary",
              "Desktop help, feedback and dictionary actions used incorrect settings routes");
      // Ctrl+Shift+Super+K opens the screen keyboard whether the client reports Super as MOD4, as the virtual SUPER bit, or as both (GTK3).
      for (guint super_bits : {guint(IBUS_MOD4_MASK), guint(IBUS_MOD4_MASK | IBUS_SUPER_MASK),
                               guint(IBUS_SUPER_MASK)}) {
        const auto launches = panel_routes().size();
        const guint chord = IBUS_CONTROL_MASK | IBUS_SHIFT_MASK | super_bits;
        require(key(IBUS_K, chord) && key(IBUS_K, chord | IBUS_RELEASE_MASK),
                "Ctrl+Shift+Super+K was not consumed for every Super encoding");
        require(wait_panel([&] { return panel_routes().size() == launches + 1; }) &&
                    panel_routes().back() == "keyboard",
                "Ctrl+Shift+Super+K did not launch the screen keyboard");
      }
      // 背单词：经与设置应用相同的 C ABI 导入两个合成词，再次获得焦点时「背单词（今日待复习 2）…」可见，点它按 vocabulary 路由打开面板；删掉这本书后又不可见，后面的检查不受影响。
      {
        const auto directory = options.at("preferences_directory").get<std::string>();
        const auto review = [&](const nlohmann::json &action) {
          const auto request = nlohmann::json{
              {"directory", directory}, {"resources", directory},
              {"day", msime::vocabulary_due::local_day(std::time(nullptr))},
              {"action", action}}.dump();
          auto raw = msime::host_api::own_string(msime_client_vocabulary_review(
              reinterpret_cast<const uint8_t *>(request.data()), request.size()));
          const auto response = nlohmann::json::parse(raw ? raw.get() : "{}", nullptr, false);
          require(!response.is_discarded() && response.value("ok", false),
                  "The synthetic vocabulary request failed");
          return response.at("value");
        };
        const auto book = review({{"operation", "import"}, {"name", "合成词表"},
                                  {"text", "alpha,adj. 甲\nbeta,adj. 乙\n"}})
                              .at("settings").at("wordbook").get<std::string>();
        invoke("FocusOut");
        invoke("FocusIn");
        require(seen.vocabulary_visible && seen.vocabulary_label == "背单词（今日待复习 2）…",
                "The vocabulary row did not show today's due count after focus");
        // 组字一开始这一行就收起，取消组字后又回来，不等下一次获得焦点。
        require(key('n') && wait_until([&] { return !seen.vocabulary_visible; }),
                "The vocabulary row stayed visible while composing");
        require(key(IBUS_Escape) && wait_until([&] { return seen.vocabulary_visible; }) &&
                    seen.vocabulary_label == "背单词（今日待复习 2）…",
                "The vocabulary row did not come back after the composition ended");
        const auto launches = panel_routes().size();
        invoke("PropertyActivate",
               g_variant_new("(su)", "DesktopTools/Vocabulary", PROP_STATE_UNCHECKED));
        require(wait_panel([&] { return panel_routes().size() == launches + 1; }) &&
                    panel_routes().back() == "vocabulary",
                "The vocabulary row did not open the vocabulary panel");
        review({{"operation", "remove"}, {"wordbook", book}});
        invoke("FocusOut");
        invoke("FocusIn");
        require(!seen.vocabulary_visible, "The vocabulary row stayed after the book was removed");
      }
      g_unsetenv("MSIME_CLIENT_SETTINGS_COMMAND");
    }
    auto relative_preferences = options;
    relative_preferences["preferences_directory"] = "relative";
    invoke("FocusOut");
    msime_ibus_configure(relative_preferences.dump());
    invoke("FocusIn");
    require(!seen.clipboard_toggle_sensitive,
            "Relative preferences directory enabled the clipboard toggle");
    invoke("FocusOut");
    msime_ibus_configure(options.dump());
    invoke("FocusIn");
    require(seen.clipboard_toggle_sensitive,
            "Absolute preferences directory did not restore the clipboard toggle");
    for (const bool enabled : {false, true}) {
      invoke("PropertyActivate", g_variant_new("(su)", "InputMode",
          enabled ? PROP_STATE_CHECKED : PROP_STATE_UNCHECKED));
      invoke("FocusOut");
      require(!seen.mode_sensitive && !seen.smart_punctuation_sensitive,
              "Unfocused input menus remained available");
      invoke("FocusIn");
      require(seen.mode_sensitive && seen.input_enabled == enabled &&
                  seen.smart_punctuation_sensitive == enabled,
              ("Refocus did not restore mode-dependent menu availability: wanted=" +
               std::to_string(enabled) + " mode_sensitive=" +
               std::to_string(seen.mode_sensitive) + " input_enabled=" +
               std::to_string(seen.input_enabled) + " smart_punctuation_sensitive=" +
               std::to_string(seen.smart_punctuation_sensitive))
                  .c_str());
    }
    invoke("Set", g_variant_new("(ssv)", "org.freedesktop.IBus.Engine", "ContentType",
                               g_variant_new("(uu)", IBUS_INPUT_PURPOSE_PASSWORD, 0)));
    invoke("FocusOut");
    invoke("FocusIn");
    require(!seen.mode_sensitive && !seen.smart_punctuation_sensitive && !key('n'),
            "Refocus enabled input menus in a blocked field");
    invoke("Set", g_variant_new("(ssv)", "org.freedesktop.IBus.Engine", "ContentType",
                               g_variant_new("(uu)", IBUS_INPUT_PURPOSE_FREE_FORM, 0)));
    invoke("PropertyActivate", g_variant_new("(su)", "InputMode", PROP_STATE_UNCHECKED));
    invoke("Disable");
    invoke("Enable");
    invoke("FocusIn");
    require(seen.input_enabled && key('n') && !seen.english_mode,
            "Input source reactivation did not restore default Chinese");
    invoke("Reset");
    phrase();
    invoke("FocusIn");
    require(seen.preedit_visible && seen.preedit == "nihao",
            "Repeated focus cancelled active composition");
#if IBUS_CHECK_VERSION(1, 5, 27)
    invoke("FocusInId", g_variant_new("(ss)", "/app/msime/test/context1", "msime-test"));
    require(seen.preedit_visible && seen.preedit == "nihao",
            "Delayed focus identity cancelled composition");
    invoke("FocusInId", g_variant_new("(ss)", "/app/msime/test/context1", "msime-test"));
    require(seen.preedit_visible && seen.preedit == "nihao",
            "Repeated focus identity cancelled composition");
    invoke("FocusInId", g_variant_new("(ss)", "/app/msime/test/context2", "msime-test"));
    require(!seen.preedit_visible && !seen.lookup_visible && !key(IBUS_Return),
            "Different context retained old composition");
    phrase();
    invoke("FocusOutId", g_variant_new("(s)", "/app/msime/test/context1"));
    require(seen.preedit_visible && seen.preedit == "nihao" && key('x'),
            "Old context focus loss cancelled the active context");
    invoke("FocusOutId", g_variant_new("(s)", "/app/msime/test/context2"));
    require(!seen.preedit_visible && !seen.lookup_visible && !key('n'),
            "Current context focus loss did not stop input");
    invoke("FocusIn");
    phrase();
    invoke("FocusOutId", g_variant_new("(s)", "/app/msime/test/legacy"));
    require(!seen.preedit_visible && !key('n'),
            "Focus loss without a known context identity did not stop input");
    invoke("FocusIn");
    // Client identity can arrive after surrounding text during negotiation.
    // Qt reports UTF-16 positions; other IBus clients report code points.
    for (const bool qt : {true, false}) {
      for (const int selection : {0, 1, -1}) {
        invoke("FocusOut");
        invoke("FocusIn");
        auto text = ibus_text_new_from_string("😀7水");
        g_object_ref_sink(text);
        const guint start = qt ? 3 : 2;
        const guint end = selection ? start + 1 : start;
        invoke("SetSurroundingText", g_variant_new("(vuu)",
            ibus_serializable_serialize(IBUS_SERIALIZABLE(text)),
            selection < 0 ? start : end, selection < 0 ? end : start));
        g_object_unref(text);
        invoke("FocusInId", g_variant_new("(ss)", "/app/msime/test/surrounding",
            qt ? "QIBusInputContext" : "msime-test"));
        const auto before = seen.committed;
        require(key(IBUS_period) && seen.committed == before + ".",
                "Delayed client identity lost the surrounding selection start");
      }
    }
    invoke("FocusOut");
    invoke("FocusIn");
    seen.committed.clear();
#endif
    const auto wait_saved_preferences = [&](const auto &ready) {
      const auto deadline = g_get_monotonic_time() + 2 * G_USEC_PER_SEC;
      gint64 ready_since = 0;
      while (g_get_monotonic_time() < deadline) {
        while (g_main_context_iteration(nullptr, FALSE)) {}
        try {
          std::ifstream input(root / "preferences.json");
          nlohmann::json snapshot;
          input >> snapshot;
          if (ready(snapshot.at("preferences"))) {
            if (ready_since == 0)
              ready_since = g_get_monotonic_time();
            if (g_get_monotonic_time() - ready_since >= 50000)
              return true;
          } else {
            ready_since = 0;
          }
        } catch (...) {}
        g_usleep(1000);
      }
      return false;
    };
    invoke("PropertyActivate",
           g_variant_new("(su)", "DesktopTools/VoiceEnabled",
                         PROP_STATE_INCONSISTENT));
    invoke("PropertyActivate",
           g_variant_new("(su)", "NumberRowSelection", PROP_STATE_UNCHECKED));
    require(wait_saved_preferences([](const nlohmann::json &preferences) {
              return !preferences.value("number_row_selection", true) &&
                     preferences.value("voice_input", nlohmann::json::object())
                         .value("enabled", true);
            }),
            "Invalid desktop voice state occupied the menu save slot");
    phrase();
    const auto number_row_commit = seen.committed;
    require(!key(IBUS_1) && seen.committed == number_row_commit &&
                seen.preedit == "nihao" && seen.lookup_visible,
            "Disabled number-row selection did not release the digit");
    invoke("Reset");
    invoke("FocusOut");
    invoke("FocusIn");
    phrase();
    require(!key(IBUS_1) && seen.committed == number_row_commit,
            "Disabled number-row selection did not survive refocus");
    invoke("Reset");
    invoke("PropertyActivate",
           g_variant_new("(su)", "NumberRowSelection", PROP_STATE_CHECKED));
    require(wait_saved_preferences([](const nlohmann::json &preferences) {
              return preferences.value("number_row_selection", false);
            }),
            "Number-row selection restore was not persisted");
    phrase();
    const auto first_numbered_candidate = seen.candidates.front();
    require(key(IBUS_1) &&
                seen.committed == number_row_commit + first_numbered_candidate,
            "Restored number-row selection did not select the candidate");
    seen.committed.clear();
    invoke("Reset");
    require(!seen.autocorrect_properties_registered,
            "Autocorrect controls unexpectedly appeared in the IBus menu");
    invoke("PropertyActivate",
           g_variant_new("(su)", "CharacterMode", PROP_STATE_CHECKED));
    require(wait_saved_preferences([](const nlohmann::json &preferences) {
              return preferences.value("character_width", "halfwidth") ==
                     "fullwidth";
            }),
            "Fullwidth character mode was not persisted");
    // The saved width has to reach the session as well as the host flag: the raw spelling Enter commits is widened by the session, the idle digit after it by the host.
    const auto width_committed = seen.committed;
    const auto width_probe = [&] {
      seen.committed.clear();
      phrase();
      require(key(IBUS_Return), "Width probe spelling was not committed");
      settle_lookup();
      key('1');
      const auto committed = seen.committed;
      seen.committed.clear();
      return committed;
    };
    require(wait_until([&] { return seen.character_width; }),
            "Fullwidth menu save did not reach the host flag");
    require(width_probe() == "ｎｉｈａｏ１",
            "Fullwidth menu save did not reach the session");
    invoke("PropertyActivate",
           g_variant_new("(su)", "CharacterMode", PROP_STATE_UNCHECKED));
    require(wait_saved_preferences([](const nlohmann::json &preferences) {
              return preferences.value("character_width", "fullwidth") ==
                     "halfwidth";
            }),
            "Halfwidth character mode was not restored");
    require(wait_until([&] { return !seen.character_width; }) && width_probe() == "nihao",
            "Halfwidth menu save did not reach the session");
    // The settings page writes the store; the open session follows it on the next poll, with no focus change.
    const auto store_width = [&](const char *width) {
      nlohmann::json snapshot;
      {
        std::ifstream input(root / "preferences.json");
        input >> snapshot;
      }
      snapshot["revision"] = snapshot.at("revision").get<uint64_t>() + 1;
      snapshot["preferences"]["character_width"] = width;
      std::ofstream(root / "width-next.json") << snapshot.dump();
      std::filesystem::rename(root / "width-next.json", root / "preferences.json");
    };
    store_width("fullwidth");
    require(wait_until([&] { return seen.character_width; }) && width_probe() == "ｎｉｈａｏ１",
            "A fullwidth store did not reach the open session");
    store_width("halfwidth");
    require(wait_until([&] { return !seen.character_width; }) && width_probe() == "nihao",
            "A halfwidth store did not reach the open session");
    seen.committed = width_committed;
    require(seen.punctuation_enabled, "Chinese punctuation was not enabled");
    invoke("PropertyActivate",
           g_variant_new("(su)", "PunctuationLock/english", PROP_STATE_CHECKED));
    require(wait_saved_preferences([](const nlohmann::json &preferences) {
              return preferences.value("punctuation_lock", "follow") ==
                     "english";
            }),
            "English punctuation lock was not persisted");
    invoke("PropertyActivate",
           g_variant_new("(su)", "PunctuationLock/follow", PROP_STATE_CHECKED));
    require(wait_saved_preferences([](const nlohmann::json &preferences) {
              return preferences.value("punctuation_lock", "english") ==
                     "follow";
            }),
            "Follow punctuation lock was not restored");
    auto mode = [&](guint value) {
      invoke("PropertyActivate", g_variant_new("(su)", "InputMode", value));
    };
    require(key(IBUS_e, IBUS_CONTROL_MASK | IBUS_SHIFT_MASK),
            "Ctrl+Shift+E was not consumed");
    require(seen.english_mode && seen.input_enabled, "Ctrl+Shift+E did not enter dedicated English mode");
    require(key(IBUS_e, IBUS_CONTROL_MASK | IBUS_SHIFT_MASK),
            "Ctrl+Shift+E could not restore the input mode");
    require(!seen.english_mode && seen.input_enabled, "Ctrl+Shift+E did not restore Chinese mode");
    require(key(IBUS_space, IBUS_CONTROL_MASK | IBUS_MOD1_MASK),
            "Ctrl+Alt+Space was not consumed");
    require(!seen.input_enabled, "Ctrl+Alt+Space did not enter English mode");
    require(key(IBUS_space, IBUS_CONTROL_MASK | IBUS_MOD1_MASK | IBUS_RELEASE_MASK),
            "Ctrl+Alt+Space release was not consumed");
    require(key(IBUS_space, IBUS_CONTROL_MASK | IBUS_MOD1_MASK),
            "Ctrl+Alt+Space could not restore input mode");
    require(seen.input_enabled, "Ctrl+Alt+Space did not restore input mode");
    require(key(IBUS_space, IBUS_CONTROL_MASK | IBUS_MOD1_MASK | IBUS_RELEASE_MASK),
            "Ctrl+Alt+Space restore release was not consumed");
    require(key(IBUS_space, IBUS_CONTROL_MASK), "Ctrl+Space was not consumed");
    require(!seen.input_enabled, "Ctrl+Space did not enter English mode");
    require(key(IBUS_space, IBUS_CONTROL_MASK | IBUS_RELEASE_MASK),
            "Ctrl+Space release was not consumed");
    require(key(IBUS_space, IBUS_CONTROL_MASK),
            "Ctrl+Space could not restore input mode");
    require(seen.input_enabled, "Ctrl+Space did not restore input mode");
    require(key(IBUS_space, IBUS_CONTROL_MASK | IBUS_RELEASE_MASK),
            "Ctrl+Space restore release was not consumed");
    // Holding Ctrl+Space auto-repeats the press; the mode flips once for the whole stroke, as on Windows.
    for (int press = 0; press < 3; ++press)
      require(key(IBUS_space, IBUS_CONTROL_MASK) && !seen.input_enabled,
              "Held Ctrl+Space toggled the input mode more than once");
    require(key(IBUS_space, IBUS_CONTROL_MASK | IBUS_RELEASE_MASK) && !seen.input_enabled,
            "Held Ctrl+Space release was not consumed");
    require(key(IBUS_space, IBUS_CONTROL_MASK) &&
                key(IBUS_space, IBUS_CONTROL_MASK | IBUS_RELEASE_MASK) && seen.input_enabled,
            "Ctrl+Space after a held stroke did not toggle again");
    // Once Ctrl+Alt+Space is consumed, the entire Space stroke belongs to
    // the shortcut even if its modifiers or configured binding change.
    for (guint remaining : {0u, guint(IBUS_CONTROL_MASK), guint(IBUS_MOD1_MASK),
                            guint(IBUS_CONTROL_MASK | IBUS_MOD1_MASK)}) {
      for (bool disable_binding : {false, true}) {
        require(key(IBUS_space, IBUS_CONTROL_MASK | IBUS_MOD1_MASK) &&
                    !seen.input_enabled,
                "Mode chord fixture did not disable input");
        if (disable_binding) {
          auto disabled = options;
          // Keep the store out of it: with a preferences directory the reload
          // tick re-reads the file and puts the binding back, so whether this
          // sees the injected preference depends on where the tick lands.
          disabled.erase("preferences_directory");
          disabled["preferences"]["keybindings"]["switch_language_ctrl_alt_space"] = false;
          msime_ibus_configure(disabled.dump());
          invoke("FocusIn");
        }
        require(key(IBUS_space, remaining) && !seen.input_enabled,
                "Consumed mode chord repeat escaped after modifiers or binding changed");
        require(key(IBUS_space, remaining | IBUS_RELEASE_MASK) && !seen.input_enabled,
                "Consumed mode chord release escaped after modifiers or binding changed");
        msime_ibus_configure(options.dump());
        invoke("FocusIn");
        require(!key(IBUS_space),
                "Completed mode chord consumed the next independent Space stroke");
        mode(PROP_STATE_CHECKED);
      }
    }
    require(key(IBUS_space, IBUS_CONTROL_MASK | IBUS_MOD1_MASK) && !seen.input_enabled,
            "Focus mode chord fixture did not disable input");
    invoke("FocusOut");
    invoke("FocusIn");
    require(key(IBUS_space, IBUS_CONTROL_MASK | IBUS_MOD1_MASK) && seen.input_enabled,
            "Consumed mode chord crossed a focus boundary");
    require(key(IBUS_space, IBUS_RELEASE_MASK),
            "Refocused mode chord release was not consumed");
    // Modifier chords must never be mistaken for a bare Ctrl/Shift release.
    for (bool ctrl_first : {true, false}) {
      for (bool ctrl_release_first : {true, false}) {
        const guint first = ctrl_first ? IBUS_Control_L : IBUS_Shift_L;
        const guint second = ctrl_first ? IBUS_Shift_L : IBUS_Control_L;
        const guint first_mask = ctrl_first ? IBUS_CONTROL_MASK : IBUS_SHIFT_MASK;
        require(!key(first, first_mask), "Modifier press was intercepted");
        require(!key(second, IBUS_CONTROL_MASK | IBUS_SHIFT_MASK),
                "Modifier chord press was intercepted");
        const guint released = ctrl_release_first ? IBUS_Control_L : IBUS_Shift_L;
        const guint remaining = ctrl_release_first ? IBUS_Shift_L : IBUS_Control_L;
        const guint remaining_mask = ctrl_release_first ? IBUS_SHIFT_MASK : IBUS_CONTROL_MASK;
        require(!key(released, IBUS_RELEASE_MASK | IBUS_CONTROL_MASK | IBUS_SHIFT_MASK),
                "Modifier chord release toggled input");
        require(!key(remaining, IBUS_RELEASE_MASK | remaining_mask) && seen.input_enabled,
                "Modifier chord tail toggled input");
      }
    }
    for (guint modifier_key : {IBUS_Control_L, IBUS_Shift_L}) {
      require(!key(modifier_key), "Bare modifier press was intercepted");
      // Windows toggles on the bare release and still lets the application see it.
      require(!key(modifier_key, IBUS_RELEASE_MASK) && !seen.input_enabled,
              "Bare modifier release was consumed or no longer disabled input");
      require(!key(modifier_key), "Bare modifier restore press was intercepted");
      require(!key(modifier_key, IBUS_RELEASE_MASK) && seen.input_enabled,
              "Bare modifier release was consumed or no longer restored input");
    }
    // Preferences can change while a modifier is held; release uses the
    // current binding without committing or clearing the active composition.
    for (guint modifier_key : {IBUS_Control_L, IBUS_Control_R,
                               IBUS_Shift_L, IBUS_Shift_R}) {
      phrase();
      require(!key(modifier_key), "Reconfigured modifier press was intercepted");
      auto disabled = options;
      // As above: the injected binding has to be the authority for this moment,
      // not a value the next reload tick can overwrite from the file.
      disabled.erase("preferences_directory");
      const bool ctrl = modifier_key == IBUS_Control_L || modifier_key == IBUS_Control_R;
      disabled["preferences"]["keybindings"][ctrl ? "switch_language_ctrl"
                                                   : "switch_language_shift"] = false;
      msime_ibus_configure(disabled.dump());
      invoke("FocusIn");
      require(!key(modifier_key, IBUS_RELEASE_MASK) && seen.input_enabled,
              "Disabled modifier binding toggled input on release");
      require(seen.preedit_visible && seen.preedit == "nihao" && seen.committed.empty(),
              "Disabled modifier binding changed the active composition");
      msime_ibus_configure(options.dump());
      invoke("FocusIn");
      invoke("Reset");
    }
    for (guint modifier_key : {IBUS_Control_L, IBUS_Shift_L}) {
      require(!key(modifier_key), "Held modifier press was intercepted");
      g_usleep(350000);
      require(!key(modifier_key), "Repeated modifier press was intercepted");
      g_usleep(250000);
      require(!key(modifier_key, IBUS_RELEASE_MASK) && seen.input_enabled,
              "Long modifier hold or repeat extended the mode-toggle deadline");
      require(!key(modifier_key), "Focus fixture modifier press was intercepted");
      invoke("FocusOut");
      invoke("FocusIn");
      require(!key(modifier_key, IBUS_RELEASE_MASK) && seen.input_enabled,
              "Modifier release crossed a focus boundary");
    }
    require(seen.committed.empty(), "Mode setup unexpectedly committed text");
    auto wait_voice = [&](auto ready) {
      const auto deadline = g_get_monotonic_time() + 2000000;
      while (!ready() && g_get_monotonic_time() < deadline) {
        while (g_main_context_iteration(nullptr, FALSE)) {}
        g_usleep(1000);
      }
      return ready();
    };
    // The English-mode voice cases above already used the shared provider fixture, whose counters only grow.
    const auto base_voice_starts = voice_provider.started.load();
    const auto base_voice_cancels = voice_provider.cancelled.load();
    const auto base_voice_finals = voice_provider.finished.load();
    invoke("PropertyActivate", g_variant_new("(su)", "VoiceInput", PROP_STATE_CHECKED));
    require(wait_voice([&] { return voice_provider.started.load() == base_voice_starts + 1; }),
            "Synthetic voice capture did not start");
    require(seen.voice_label != "正在录音…" && seen.auxiliary.rfind("正在录音…", 0) != 0,
            "IBus 在采集就绪前显示录音状态");
    voice_provider.release_recording = true;
    require(wait_voice([&] { return seen.voice_label == "正在录音…"; }),
            "IBus 在采集就绪后未显示录音状态");
    require(seen.first_candidate_fix_name.empty() &&
                seen.first_candidate_clear_name.empty(),
            "Voice overlay retained stale candidate actions");
    voice_provider.release_partial = true;
    require(wait_voice([&] { return seen.preedit == "测试😀" && seen.preedit_visible; }),
            "Streaming voice did not publish synthetic preedit");
    require(seen.preedit_cursor == 3 && seen.committed.empty(),
            "Streaming voice cursor was not a Unicode character offset");
    invoke("PropertyActivate", g_variant_new("(su)", "CharacterMode", PROP_STATE_UNCHECKED));
    require(seen.preedit == "测试😀" && seen.preedit_cursor == 3 && seen.preedit_visible,
            "Voice preedit redraw used a UTF-8 byte offset");
    // Switching modes through the menu keeps the recording, like the mode shortcuts.
    mode(PROP_STATE_UNCHECKED);
    require(!seen.input_enabled && seen.preedit == "测试😀" && seen.preedit_visible,
            "Disabling input through the menu took down the voice recording");
    mode(PROP_STATE_CHECKED);
    require(seen.input_enabled && seen.preedit == "测试😀" && seen.preedit_visible,
            "Re-enabling input through the menu took down the voice recording");
    require(key(IBUS_Escape) && !seen.preedit_visible,
            "Voice cancellation left streaming preedit visible");
    require(wait_voice([&] { return voice_provider.cancelled.load() == base_voice_cancels + 1; }),
            "Esc did not cancel voice capture after the menu mode switches");
    voice_provider.release_final = true;
    require(wait_voice([&] { return voice_provider.finished.load() == base_voice_finals + 1; }),
            "Synthetic late voice result did not finish");
    const auto voice_settle = g_get_monotonic_time() + 100000;
    while (g_get_monotonic_time() < voice_settle) {
      while (g_main_context_iteration(nullptr, FALSE)) {}
      g_usleep(1000);
    }
    require(seen.committed.empty() && seen.input_enabled,
            "Cancelled voice result committed late");
    invoke("PropertyActivate", g_variant_new("(su)", "VoiceInput", PROP_STATE_CHECKED));
    require(wait_voice([&] { return voice_provider.started.load() == base_voice_starts + 2; }),
            "Voice capture could not restart after cancellation");
    voice_provider.release_final = true;
    const bool fresh_committed = wait_voice([&] { return seen.committed == "synthetic voice"; });
    require(fresh_committed,
            "Fresh voice result did not commit after cancellation");
    seen.committed.clear();
    // Recreating the Engine session on the same IBus object must invalidate
    // callbacks from the old session, even when the voice generation resets.
    const auto recreate_starts = voice_provider.started.load();
    const auto recreate_finals = voice_provider.finished.load();
    invoke("PropertyActivate", g_variant_new("(su)", "VoiceInput", PROP_STATE_CHECKED));
    require(wait_voice([&] { return voice_provider.started.load() == recreate_starts + 1; }),
            "Session-recreation voice fixture did not start");
    // Deliver the old result before rebuilding, but leave its idle callback
    // queued so the replacement session is active when it is dispatched.
    voice_provider.release_final = true;
    const auto old_result_deadline = g_get_monotonic_time() + 2000000;
    while (voice_provider.finished.load() < recreate_finals + 1 &&
           g_get_monotonic_time() < old_result_deadline)
      g_usleep(1000);
    require(voice_provider.finished.load() == recreate_finals + 1,
            "Session-recreation fixture did not produce the old result");
    g_usleep(50000);
    // The rebuild has to happen without running the main loop, so the queued
    // callback from the old session is still waiting when the replacement
    // opens. A content-type transition rebuilds the session in place; a menu
    // preference cannot be used here, because with a stored preferences
    // directory it only schedules a save and updates the session that exists.
    IBUS_ENGINE_GET_CLASS(engine)->set_content_type(
        engine, IBUS_INPUT_PURPOSE_FREE_FORM, IBUS_INPUT_HINT_PRIVATE);
    IBUS_ENGINE_GET_CLASS(engine)->property_activate(
        engine, "VoiceInput", PROP_STATE_CHECKED);
    require(wait_voice([&] { return voice_provider.started.load() == recreate_starts + 2; }),
            "Voice capture did not restart after Engine session recreation");
    const auto recreate_settle = g_get_monotonic_time() + 100000;
    while (g_get_monotonic_time() < recreate_settle) {
      while (g_main_context_iteration(nullptr, FALSE)) {}
      g_usleep(1000);
    }
    require(seen.committed.empty(),
            "Old-session voice result committed after Engine session recreation");
    voice_provider.release_final = true;
    require(wait_voice([&] { return seen.committed == "synthetic voice"; }),
            "Current-session voice result did not commit after recreation");
    seen.committed.clear();
    // 上面的隐私字段是直接调类方法设的，libibus 缓存的 ContentType 还是之前 D-Bus 设的 (FREE_FORM, 0)；这里再经 D-Bus 设同一个值会被 libibus 当成没变而不转给宿主，宿主就一直停在隐私字段里（不记智能标点的影子前文，后面的用例因此失败）。所以同样直接调类方法换回普通字段。
    IBUS_ENGINE_GET_CLASS(engine)->set_content_type(engine, IBUS_INPUT_PURPOSE_FREE_FORM, 0);
    const auto escape_starts = voice_provider.started.load();
    const auto escape_cancels = voice_provider.cancelled.load();
    const auto escape_finals = voice_provider.finished.load();
    invoke("PropertyActivate", g_variant_new("(su)", "VoiceInput", PROP_STATE_CHECKED));
    require(wait_voice([&] { return voice_provider.started.load() == escape_starts + 1; }),
            "Streaming Escape fixture did not start");
    voice_provider.release_partial = true;
    require(wait_voice([&] { return seen.preedit == "测试😀" && seen.preedit_visible; }),
            "Streaming Escape fixture did not show preedit");
    require(key(IBUS_Escape) && !seen.preedit_visible && seen.committed.empty(),
            "Escape did not clear voice preedit without committing");
    require(wait_voice([&] { return voice_provider.cancelled.load() == escape_cancels + 1; }),
            "Escape did not cancel streaming capture");
    voice_provider.release_partial = true;
    voice_provider.release_final = true;
    require(wait_voice([&] { return voice_provider.finished.load() == escape_finals + 1; }),
            "Cancelled streaming provider did not finish");

    for (guint released_modifiers : {guint(0), guint(IBUS_MOD1_MASK)}) {
      const auto starts = voice_provider.started.load();
      const auto stops = voice_provider.stop_requests.load();
      require(key(IBUS_Alt_R, IBUS_MOD1_MASK), "Right Alt did not start hold recording");
      require(wait_voice([&] { return voice_provider.started.load() == starts + 1; }),
              "Hold recording did not reach the provider");
      require(key(IBUS_Alt_R, IBUS_RELEASE_MASK | released_modifiers),
              "Hold recording release was not consumed");
      require(wait_voice([&] { return voice_provider.stop_requests.load() == stops + 1; }),
              "Hold recording release did not stop capture");
      voice_provider.release_final = true;
      require(wait_voice([&] { return seen.committed == "synthetic voice"; }),
              "Stopping hold recording discarded final recognition");
      seen.committed.clear();
    }
    const auto before_wrong_ctrl = voice_provider.started.load();
    require(!key(IBUS_Control_L, IBUS_CONTROL_MASK) &&
                !key(IBUS_Alt_R, IBUS_CONTROL_MASK | IBUS_MOD1_MASK),
            "Left Ctrl incorrectly activated the right-Ctrl voice shortcut");
    key(IBUS_Alt_R, IBUS_RELEASE_MASK | IBUS_CONTROL_MASK);
    key(IBUS_Control_L, IBUS_RELEASE_MASK);
    require(voice_provider.started.load() == before_wrong_ctrl && seen.input_enabled,
            "Left Ctrl voice chord changed capture or input mode");
    require(!key(IBUS_Control_R, IBUS_CONTROL_MASK), "Right Ctrl fixture press was intercepted");
    invoke("FocusOut");
    invoke("FocusIn");
    require(!key(IBUS_Alt_R, IBUS_CONTROL_MASK | IBUS_MOD1_MASK),
            "Right Ctrl voice state crossed a focus boundary");
    key(IBUS_Alt_R, IBUS_RELEASE_MASK | IBUS_CONTROL_MASK);
    key(IBUS_Control_R, IBUS_RELEASE_MASK);
    for (auto chord : {std::pair<guint, guint>{IBUS_Alt_R, IBUS_CONTROL_MASK | IBUS_MOD1_MASK},
                       {IBUS_Super_L, IBUS_CONTROL_MASK | IBUS_MOD4_MASK},
                       {IBUS_Super_R, IBUS_CONTROL_MASK | IBUS_MOD4_MASK}}) {
      const auto starts = voice_provider.started.load();
      const auto stops = voice_provider.stop_requests.load();
      require(!key(IBUS_Control_R, IBUS_CONTROL_MASK), "Voice chord Ctrl press was intercepted");
      require(key(chord.first, chord.second), "Modifier voice chord was filtered out");
      require(wait_voice([&] { return voice_provider.started.load() == starts + 1; }),
              "Modifier voice chord did not reach provider");
      require(key(chord.first, IBUS_RELEASE_MASK), "Modifier voice chord release was not consumed");
      // A bare Ctrl release is never consumed, even when it toggles, so the mode itself is what shows a toggle.
      const bool mode_before_release = seen.input_enabled;
      require(!key(IBUS_Control_R, IBUS_RELEASE_MASK) &&
                  seen.input_enabled == mode_before_release,
              "Voice chord Ctrl release toggled input");
      require(wait_voice([&] { return voice_provider.stop_requests.load() == stops + 1; }),
              "Modifier voice chord release did not stop capture");
      voice_provider.release_final = true;
      require(wait_voice([&] { return seen.committed == "synthetic voice"; }),
              "Modifier voice chord lost final recognition");
      seen.committed.clear();
    }
    require(!key(IBUS_Alt_R, IBUS_CONTROL_MASK | IBUS_MOD1_MASK),
            "Released right Ctrl remained eligible for voice capture");
    key(IBUS_Alt_R, IBUS_RELEASE_MASK | IBUS_CONTROL_MASK);
    for (auto chord : {std::pair<guint, guint>{IBUS_Alt_R, IBUS_MOD1_MASK},
                       {IBUS_Super_L, IBUS_MOD4_MASK}, {IBUS_Super_R, IBUS_MOD4_MASK}}) {
      const auto starts = voice_provider.started.load();
      const auto stops = voice_provider.stop_requests.load();
      const guint control = chord.first == IBUS_Alt_R ? IBUS_Control_R : IBUS_Control_L;
      require(!key(control, IBUS_CONTROL_MASK) && key(chord.first, IBUS_CONTROL_MASK | chord.second),
              "Ctrl-first release fixture did not start recording");
      require(wait_voice([&] { return voice_provider.started.load() == starts + 1; }),
              "Ctrl-first release fixture did not reach provider");
      require(!key(control, IBUS_RELEASE_MASK | chord.second),
              "Voice chord intercepted the Ctrl release delivered to the editor");
      require(wait_voice([&] { return voice_provider.stop_requests.load() == stops + 1; }),
              "Releasing Ctrl before the voice key did not stop recording");
      require(key(chord.first, IBUS_RELEASE_MASK), "Voice chord tail release was not consumed");
      voice_provider.release_final = true;
      require(wait_voice([&] { return seen.committed == "synthetic voice"; }),
              "Ctrl-first release discarded final recognition");
      require(voice_provider.stop_requests.load() == stops + 1,
              "Voice chord tail sent a duplicate stop request");
      seen.committed.clear();
    }
    for (guint held_control : {guint(0), guint(IBUS_CONTROL_MASK)}) {
      const auto locked_starts = voice_provider.started.load();
      const auto locked_stops = voice_provider.stop_requests.load();
      if (held_control) require(!key(IBUS_Control_R, IBUS_CONTROL_MASK), "Locked Ctrl press was intercepted");
      require(key(IBUS_Alt_R, IBUS_MOD1_MASK | held_control), "Locked recording did not start");
      require(wait_voice([&] { return voice_provider.started.load() == locked_starts + 1; }),
              "Locked recording did not reach provider");
      require(key(IBUS_space, IBUS_MOD1_MASK | held_control) &&
                  key(IBUS_space, IBUS_MOD1_MASK | held_control | IBUS_RELEASE_MASK),
              "Space did not lock recording while Alt was held");
      if (held_control) require(!key(IBUS_Control_R, IBUS_MOD1_MASK | IBUS_RELEASE_MASK), "Locked Ctrl release was intercepted");
      require(key(IBUS_Alt_R, IBUS_RELEASE_MASK), "Locked Alt release was not consumed");
      require(key(IBUS_F9, IBUS_CONTROL_MASK), "Ctrl+F9 did not stop locked recording");
      require(wait_voice([&] { return voice_provider.stop_requests.load() == locked_stops + 1; }),
              "Locked recording stopped on release or did not stop on Ctrl+F9");
      key(IBUS_F9, IBUS_CONTROL_MASK | IBUS_RELEASE_MASK);
      voice_provider.release_final = true;
      require(wait_voice([&] { return seen.committed == "synthetic voice"; }),
              "Locked recording lost final recognition");
      require(voice_provider.stop_requests.load() == locked_stops + 1,
              "Locked recording sent duplicate stop requests");
      seen.committed.clear();
    }
    // 按住右 Alt 时再按别的键是组合键（#10580，对齐 Windows #10581）：按键带着 Alt 交给应用，这次按住开始的录音取消、不上屏，右 Alt 的重复和松开仍被吞掉、不再结束录音。右 Ctrl+右 Alt 同样适用。
    for (guint held_control : {guint(0), guint(IBUS_CONTROL_MASK)}) {
      const auto starts = voice_provider.started.load();
      const auto stops = voice_provider.stop_requests.load();
      const auto cancels = voice_provider.cancelled.load();
      const auto finals = voice_provider.finished.load();
      if (held_control) require(!key(IBUS_Control_R, IBUS_CONTROL_MASK), "Chord Ctrl press was intercepted");
      require(key(IBUS_Alt_R, IBUS_MOD1_MASK | held_control), "Chord fixture hold did not start");
      require(wait_voice([&] { return voice_provider.started.load() == starts + 1; }),
              "Chord fixture hold did not reach the provider");
      require(!key(IBUS_F10, IBUS_MOD1_MASK | held_control),
              "A key pressed during a right-Alt hold was not handed to the application");
      require(wait_voice([&] { return voice_provider.cancelled.load() == cancels + 1; }),
              "A chord during a right-Alt hold did not cancel the recording the hold started");
      key(IBUS_F10, IBUS_MOD1_MASK | held_control | IBUS_RELEASE_MASK);
      require(key(IBUS_Alt_R, IBUS_MOD1_MASK | held_control),
              "Right Alt auto-repeat after a chord was not consumed");
      require(voice_provider.started.load() == starts + 1,
              "Right Alt auto-repeat after a chord started another recording");
      require(key(IBUS_Alt_R, IBUS_MOD1_MASK | held_control | IBUS_RELEASE_MASK),
              "Right Alt release after a chord was not consumed");
      if (held_control) require(!key(IBUS_Control_R, IBUS_CONTROL_MASK | IBUS_RELEASE_MASK), "Chord Ctrl release was intercepted");
      voice_provider.release_final = true;
      require(wait_voice([&] { return voice_provider.finished.load() == finals + 1; }),
              "Cancelled chord recording did not finish at the provider");
      const auto chord_settle = g_get_monotonic_time() + 100000;
      while (g_get_monotonic_time() < chord_settle) {
        while (g_main_context_iteration(nullptr, FALSE)) {}
        g_usleep(1000);
      }
      require(seen.committed.empty() && voice_provider.stop_requests.load() == stops,
              "A chord during a right-Alt hold still stopped or committed the recording");
    }
    {
      // 按住之前就在录的听写（Ctrl+F9）不是这次按住开始的，组合键不取消它；右 Alt 松开也不再结束它，听写照常继续。
      const auto starts = voice_provider.started.load();
      const auto stops = voice_provider.stop_requests.load();
      const auto cancels = voice_provider.cancelled.load();
      require(key(IBUS_F9, IBUS_CONTROL_MASK), "Ctrl+F9 did not start the chord dictation fixture");
      key(IBUS_F9, IBUS_CONTROL_MASK | IBUS_RELEASE_MASK);
      require(wait_voice([&] { return voice_provider.started.load() == starts + 1; }),
              "Chord dictation fixture did not reach the provider");
      require(key(IBUS_Alt_R, IBUS_MOD1_MASK), "Right Alt during dictation was not consumed");
      require(!key(IBUS_F10, IBUS_MOD1_MASK), "A chord during dictation was not handed to the application");
      key(IBUS_F10, IBUS_MOD1_MASK | IBUS_RELEASE_MASK);
      require(key(IBUS_Alt_R, IBUS_MOD1_MASK | IBUS_RELEASE_MASK), "Right Alt release during dictation was not consumed");
      g_usleep(50000);
      while (g_main_context_iteration(nullptr, FALSE)) {}
      require(voice_provider.cancelled.load() == cancels && voice_provider.stop_requests.load() == stops,
              "A chord cancelled or stopped a dictation the hold did not start");
      require(key(IBUS_F9, IBUS_CONTROL_MASK), "Ctrl+F9 did not stop the chord dictation fixture");
      key(IBUS_F9, IBUS_CONTROL_MASK | IBUS_RELEASE_MASK);
      require(wait_voice([&] { return voice_provider.stop_requests.load() == stops + 1; }),
              "Ctrl+F9 did not stop the dictation after a chord");
      voice_provider.release_final = true;
      require(wait_voice([&] { return seen.committed == "synthetic voice"; }),
              "Dictation kept through a chord lost its final recognition");
      seen.committed.clear();
    }
    // Real IBus clients (X11, GDK, mutter) report the modifier state from before the key, so a hold key's own bit is missing on its press, and GTK3 adds the virtual SUPER bit next to MOD4. The shortcuts follow the physical key, as on Windows.
    auto physical_hold = [&](guint control, guint hold, guint state, const char *what) {
      const auto starts = voice_provider.started.load();
      const auto stops = voice_provider.stop_requests.load();
      if (control) require(!key(control, IBUS_CONTROL_MASK), what);
      require(key(hold, state), what);
      require(wait_voice([&] { return voice_provider.started.load() == starts + 1; }), what);
      require(key(hold, state | IBUS_RELEASE_MASK), what);
      require(wait_voice([&] { return voice_provider.stop_requests.load() == stops + 1; }), what);
      if (control) require(!key(control, IBUS_CONTROL_MASK | IBUS_RELEASE_MASK), what);
      voice_provider.release_final = true;
      require(wait_voice([&] { return seen.committed == "synthetic voice"; }), what);
      seen.committed.clear();
    };
    physical_hold(0, IBUS_Alt_R, 0, "Right Alt without its own MOD1 bit did not hold-record");
    // A pending dead key must not swallow the hold key: xkb_compose ignores modifier keysyms, so a state-0 Alt_R fed to it would stay "composing".
    require(key(IBUS_dead_acute), "Dead key was not held by the system Compose table");
    key(IBUS_dead_acute, IBUS_RELEASE_MASK);
    physical_hold(0, IBUS_Alt_R, 0, "Right Alt did not hold-record with a dead key pending");
    physical_hold(IBUS_Control_R, IBUS_Alt_R, IBUS_CONTROL_MASK,
                  "RCtrl+RAlt without the MOD1 bit did not hold-record");
    for (guint super_key : {IBUS_Super_L, IBUS_Super_R})
      for (guint state : {guint(IBUS_CONTROL_MASK),
                          guint(IBUS_CONTROL_MASK | IBUS_MOD4_MASK | IBUS_SUPER_MASK),
                          guint(IBUS_CONTROL_MASK | IBUS_SUPER_MASK)})
        physical_hold(IBUS_Control_L, super_key, state,
                      "Ctrl+Win did not hold-record for every Super encoding");
    {
      const auto starts = voice_provider.started.load();
      const bool mode_before = seen.input_enabled;
      require(!key(IBUS_Control_L, IBUS_CONTROL_MASK) && !key(IBUS_Alt_R, IBUS_CONTROL_MASK),
              "Left Ctrl with Right Alt matched the right-Ctrl voice shortcut");
      key(IBUS_Alt_R, IBUS_RELEASE_MASK | IBUS_CONTROL_MASK | IBUS_MOD1_MASK);
      key(IBUS_Control_L, IBUS_RELEASE_MASK | IBUS_CONTROL_MASK);
      require(!key(IBUS_Alt_R, IBUS_SHIFT_MASK), "Shift+Right Alt matched a voice shortcut");
      key(IBUS_Alt_R, IBUS_RELEASE_MASK | IBUS_SHIFT_MASK | IBUS_MOD1_MASK);
      g_usleep(50000);
      while (g_main_context_iteration(nullptr, FALSE)) {}
      require(voice_provider.started.load() == starts && seen.input_enabled == mode_before,
              "Unmatched Right Alt chords changed capture or input mode");
    }
    {
      auto ralt_off = options;
      // Keep the store out of it, as with the mode chord fixture: the reload tick would otherwise restore the stored preference.
      ralt_off.erase("preferences_directory");
      ralt_off["preferences"]["voice_input"]["hotkey_ralt"] = false;
      msime_ibus_configure(ralt_off.dump());
      invoke("FocusIn");
      const auto starts = voice_provider.started.load();
      require(!key(IBUS_Alt_R) && !key(IBUS_Alt_R, IBUS_MOD1_MASK | IBUS_RELEASE_MASK),
              "Right Alt was consumed with its voice shortcut disabled");
      g_usleep(50000);
      while (g_main_context_iteration(nullptr, FALSE)) {}
      require(voice_provider.started.load() == starts,
              "Right Alt started voice with its shortcut disabled");
      msime_ibus_configure(options.dump());
      invoke("FocusIn");
    }



    for (guint modifier_key : {IBUS_Control_L, IBUS_Shift_L}) {
      phrase();
      require(!key(modifier_key), "Composing modifier press was intercepted");
      require(!key(modifier_key, IBUS_RELEASE_MASK) && !seen.input_enabled &&
                  seen.committed == "nihao" && !seen.preedit_visible && !seen.lookup_visible,
              "Bare modifier did not switch mode and commit original spelling");
      require(!key('a'), "Direct mode intercepted text after modifier toggle");
      require(!key(modifier_key, IBUS_RELEASE_MASK) && seen.committed == "nihao",
              "Repeated modifier release committed twice");
      require(!key(modifier_key) && !key(modifier_key, IBUS_RELEASE_MASK) && seen.input_enabled,
              "Modifier did not restore mode after composition");
      seen.committed.clear();
    }

    for (guint toggle_mask : {guint(IBUS_CONTROL_MASK),
                              guint(IBUS_CONTROL_MASK | IBUS_MOD1_MASK)}) {
      phrase();
      require(key(IBUS_space, toggle_mask) && !seen.input_enabled &&
                  seen.committed == "nihao" && !seen.preedit_visible && !seen.lookup_visible,
              "Space shortcut did not switch mode and commit original spelling");
      key(IBUS_space, toggle_mask | IBUS_RELEASE_MASK);
      require(key(IBUS_space, toggle_mask) && seen.input_enabled && seen.committed == "nihao",
              "Space shortcut restore committed twice");
      key(IBUS_space, toggle_mask | IBUS_RELEASE_MASK);
      seen.committed.clear();
    }
    phrase();
    require(seen.committed.empty(), "Phrase unexpectedly committed before selection");
    require(key(IBUS_period, IBUS_CONTROL_MASK),
            "Ctrl+. punctuation toggle was not consumed");
    require(!seen.punctuation_enabled,
            "Ctrl+. did not toggle punctuation state");
    require(key(IBUS_period, IBUS_CONTROL_MASK),
            "Ctrl+. punctuation restore was not consumed");
    require(seen.punctuation_enabled,
            "Ctrl+. did not restore punctuation state");
    require(seen.committed.empty(), "Punctuation toggle unexpectedly committed text");
    invoke("CursorDown");
    require(seen.committed.empty(), "CursorDown unexpectedly committed text");
    const std::string mode_commit = "nihao";
    mode(PROP_STATE_UNCHECKED);
    require(!seen.input_enabled, "Direct mode remained enabled");
    require(seen.committed == mode_commit, "Direct mode did not commit original spelling");
    require(!seen.preedit_visible, "Direct mode left preedit visible");
    require(!seen.lookup_visible, "Direct mode left candidates visible");
    mode(PROP_STATE_UNCHECKED);
    require(seen.committed == mode_commit,
            "Repeated mode request committed twice");
    for (guint direct :
         std::vector<guint>{'n', ',', '1', IBUS_space, IBUS_Tab, IBUS_Down})
      require(!key(direct), "Direct input mode consumed an editor key");
    invoke("CandidateClicked", g_variant_new("(uuu)", 0, 1, 0));
    invoke("PageDown");
    require(seen.committed == mode_commit && !seen.lookup_visible,
            "Stale panel action modified direct input");
    invoke("FocusOut");
    mode(PROP_STATE_CHECKED);
    require(!seen.input_enabled && !seen.mode_sensitive,
            "Unfocused mode activation was accepted");
    invoke("FocusIn");
    require(!seen.input_enabled && !key('n'), "Focus reset direct input mode");
    mode(PROP_STATE_INCONSISTENT);
    invoke("PropertyActivate",
           g_variant_new("(su)", "Unknown", PROP_STATE_CHECKED));
    require(!seen.input_enabled, "Invalid property activation changed mode");
    mode(PROP_STATE_CHECKED);
    require(seen.input_enabled, "Input mode did not recover");
    seen.committed.clear();
    // A visible incremental candidate list must not turn editing into cancel
    // or make Enter select a candidate instead of committing raw spelling.
    phrase();
    require(key(IBUS_BackSpace) && seen.preedit == "niha" &&
                seen.preedit_visible && seen.committed.empty(),
            "Backspace cancelled incremental composition instead of deleting one key");
    invoke("Reset");
    for (guint delete_key : {IBUS_Delete, IBUS_KP_Delete}) {
      phrase();
      // Ctrl+左把光标移到 ni|hao，Delete 删掉光标后的 h。
      require(key(IBUS_Left, IBUS_CONTROL_MASK) && key(delete_key) && seen.preedit == "niao" &&
                  seen.preedit_visible && seen.committed.empty(),
              "Forward delete cancelled incremental composition instead of editing at caret");
      invoke("Reset");
    }
    for (guint enter_key : {IBUS_Return, IBUS_KP_Enter}) {
      phrase();
      const bool enter_handled = key(enter_key);
      settle_lookup();
      require(enter_handled && seen.committed == "nihao" &&
                  !seen.preedit_visible && !seen.lookup_visible,
              ("Enter selected an incremental candidate instead of raw spelling: handled=" +
               std::to_string(enter_handled) + " committed=[" + seen.committed +
               "] preedit=" + std::to_string(seen.preedit_visible) + " lookup=" +
               std::to_string(seen.lookup_visible))
                  .c_str());
      seen.committed.clear();
    }
    // 全拼里 Ctrl+左右和 Shift+左右都按音节移动拼音光标（分段命令，运行时不会把它换成移动候选），Ctrl+退格删除左侧拼音段；不带修饰键的左右键用于整句改字。
    phrase();
    require(key(IBUS_Left, IBUS_CONTROL_MASK) && seen.preedit_cursor == 2,
            "Ctrl+Left did not move to the preceding pinyin segment");
    require(key(IBUS_Right, IBUS_CONTROL_MASK) && seen.preedit_cursor == 5,
            "Ctrl+Right did not move to the following pinyin segment");
    require(key(IBUS_BackSpace, IBUS_CONTROL_MASK) && seen.preedit == "ni" &&
                seen.preedit_cursor == 2,
            "Ctrl+Backspace did not remove one pinyin segment");
    invoke("Reset");
    // 按住 Shift 再按方向键是组合键：光标按音节移动，松开 Shift 不切换中英文，组字原样保留。
    phrase();
    require(!key(IBUS_Shift_L) && key(IBUS_Left, IBUS_SHIFT_MASK) && seen.preedit_cursor == 2,
            "Shift+Left did not move to the preceding pinyin segment");
    require(!key(IBUS_Shift_L, IBUS_RELEASE_MASK | IBUS_SHIFT_MASK) && seen.input_enabled &&
                seen.preedit == "nihao" && seen.committed.empty(),
            "Releasing Shift after Shift+Left toggled the input mode or changed the composition");
    require(!key(IBUS_Shift_L) && key(IBUS_Right, IBUS_SHIFT_MASK) && seen.preedit_cursor == 5,
            "Shift+Right did not move to the following pinyin segment");
    require(!key(IBUS_Shift_L, IBUS_RELEASE_MASK | IBUS_SHIFT_MASK) && seen.input_enabled,
            "Releasing Shift after Shift+Right toggled the input mode");
    // 候选窗显示时的 Home：高亮不在首选时先回到首选，拼音光标不动；已在首选时把拼音光标移到开头。
    require(key(IBUS_Down) && key(IBUS_Home) && seen.preedit_cursor == 5,
            "Home off the first candidate moved the pinyin caret instead of the highlight");
    require(key(IBUS_Home) && seen.preedit_cursor == 0 && seen.preedit == "nihao",
            "Home on the first candidate did not move the pinyin caret to the start");
    invoke("Reset");
    // 没有组字时 Shift+左右和 Ctrl+左右仍是应用的按键。
    require(!key(IBUS_Left, IBUS_SHIFT_MASK) && !key(IBUS_Right, IBUS_SHIFT_MASK) &&
                !key(IBUS_Left, IBUS_CONTROL_MASK) && !key(IBUS_Right, IBUS_CONTROL_MASK) &&
                seen.committed.empty(),
            "Idle Shift or Ctrl arrow was intercepted");
    for (guint idle_key : {IBUS_BackSpace, IBUS_Delete, IBUS_KP_Delete,
                           IBUS_Return, IBUS_KP_Enter})
      require(!key(idle_key) && seen.committed.empty(),
              "Idle composition edit key was intercepted");
    seen.first_candidate_fix_name.clear();
    seen.first_candidate_clear_name.clear();
    phrase();
    require(seen.preedit_visible && seen.preedit == "nihao",
            "Preedit signal missing");
    require(seen.lookup_visible && seen.candidates.size() == 2 &&
                seen.candidates[0] == "你好",
            "Candidate signal mismatch");
    require(!seen.labels.empty() && seen.labels.front().rfind("1", 0) == 0,
            "Candidate numeric label missing");
    require(seen.second_candidate_color == 0x123456,
            "Candidate text color attribute missing");
    // 自选的选中色按亮度配黑字或白字（client-core 的 `theme.rs`），所以夹具里的深色填充得到白字。
    require(seen.first_candidate_color == 0xffffff,
            "Highlighted candidate text is not readable on the picked selection colour");
    require(seen.first_candidate_background == 0x204060,
            "Selected candidate color attribute missing");
    // 存下的编号色 #abcdef 不再读（编号色跟随主题，HostCapabilities::candidate_number_color 在 Linux 为假）：编号色由文字颜色 #123456 按 PICKED_NUMBER_ALPHA（0x9D）推出，再合成到表面色 #654321 上。
    require(seen.second_candidate_number_color == 0x323a42,
            "Candidate number color is not derived from the picked text color");
    // The host publishes the candidate menu on a 400ms timer after the page changes, so wait for it rather than reading it in the turn that drew the page.
    const auto candidate_actions_deadline = g_get_monotonic_time() + 2 * G_USEC_PER_SEC;
    while ((seen.first_candidate_fix_name.empty() || seen.first_candidate_clear_name.empty()) &&
           g_get_monotonic_time() < candidate_actions_deadline) {
      while (g_main_context_iteration(nullptr, FALSE)) {}
      g_usleep(1000);
    }
    require(!seen.first_candidate_fix_name.empty() &&
                !seen.first_candidate_clear_name.empty(),
            "Candidate position actions were not published");
    invoke("PropertyActivate",
           g_variant_new("(su)", seen.first_candidate_fix_name.c_str(),
                         PROP_STATE_UNCHECKED));
    require(seen.candidates.front().find("固定1") != std::string::npos,
            "Candidate position action did not fix the highlighted candidate");
    require(seen.first_candidate_color == 0xffffff,
            "Highlighted fixed candidate did not keep selected-row text color");
    // 固定排位的行未选中时画 macOS 的固定色 #379AD3（不随主题变），选中时照旧用选中文字色。
    require(key(IBUS_Down) && wait_until([&] { return seen.cursor == 1; }) &&
                seen.first_candidate_color == 0x379AD3,
            "Unselected fixed candidate was not drawn in the fixed-position colour");
    require(key(IBUS_Up) && wait_until([&] { return seen.cursor == 0; }) &&
                seen.first_candidate_color == 0xffffff,
            "Highlighting the fixed candidate again did not restore the selected-row text colour");
    // Candidate actions are named by the generation they act on, and fixing advanced it, so the clear action is the one the republished menu carries; the one read before the fix is stale and refused.
    seen.first_candidate_clear_name.clear();
    require(wait_until([&] { return !seen.first_candidate_clear_name.empty(); }),
            "Fixed candidate did not republish its clear action");
    invoke("PropertyActivate",
           g_variant_new("(su)", seen.first_candidate_clear_name.c_str(),
                         PROP_STATE_UNCHECKED));
    require(seen.candidates.front().find("固定") == std::string::npos,
            "Candidate position clear did not release the fixed candidate");
    // 候选窗拼音行显示的是分词后的 ni'hao，不是按键原文 nihao：光标按引擎给的 View.preedit_caret 放，音节边界上落在隔音符前面。
    require(key(IBUS_Left, IBUS_CONTROL_MASK) &&
                wait_until([&] { return seen.auxiliary.find("ni|'hao") != std::string::npos; }),
            ("Candidate auxiliary text did not expose the preedit caret: aux=[" + seen.auxiliary +
             "] preedit=[" + seen.preedit + "] cursor=" + std::to_string(seen.preedit_cursor))
                .c_str());
    const auto stale_candidate_action = seen.first_candidate_fix_name;
    invoke("Reset");
    const auto committed_before_stale_action = seen.committed;
    invoke("PropertyActivate",
           g_variant_new("(su)", stale_candidate_action.c_str(),
                         PROP_STATE_UNCHECKED));
    require(seen.committed == committed_before_stale_action,
            "Stale candidate action mutated a cleared snapshot");
    const auto stale_wheel_candidates = seen.candidates;
    invoke("CandidateClicked", g_variant_new("(uuu)", 0, 4, 0));
    require(seen.candidates == stale_wheel_candidates && !seen.lookup_visible,
            "Stale candidate wheel event mutated a cleared snapshot");
    phrase();
    require(!key(IBUS_Shift_L) && !key('n', IBUS_RELEASE_MASK),
            "Modifier/release was consumed");
    require(seen.preedit == "nihao", "Modifier/release canceled composition");
    require(key(IBUS_space), "Space not handled");
    require(!key(IBUS_Shift_L, IBUS_RELEASE_MASK) && seen.input_enabled,
            "Shift chord tail toggled input after Space");
    settle_lookup();
    require(seen.committed == "你好" && !seen.preedit_visible &&
                !seen.lookup_visible,
            "Commit/clear signal mismatch");
    require(!key(IBUS_Shift_L) && !key(IBUS_Shift_L, IBUS_RELEASE_MASK),
            "Pure Shift consumed a modifier event");
    require(!seen.input_enabled, "Pure Shift did not enter direct mode");
    require(!key(IBUS_Shift_L) && !key(IBUS_Shift_L, IBUS_RELEASE_MASK),
            "Pure Shift consumed a modifier event on restore");
    require(seen.input_enabled, "Pure Shift did not restore input mode");
    phrase();
    require(key(IBUS_End), "End did not move to the page edge");
    require(key(IBUS_Home), "Home did not move to the page edge");
    const auto property_first_page = seen.candidates;
    IBUS_ENGINE_GET_CLASS(engine)->property_activate(
        IBUS_ENGINE(engine), "CandidateNextPage", PROP_STATE_UNCHECKED);
    require(wait_until([&] { return seen.candidates != property_first_page; }) &&
                seen.lookup_visible && !seen.candidates.empty(),
            "Candidate panel next-page action did not use shared paging");
    IBUS_ENGINE_GET_CLASS(engine)->property_activate(
        IBUS_ENGINE(engine), "CandidatePreviousPage", PROP_STATE_UNCHECKED);
    require(wait_until([&] { return seen.candidates == property_first_page; }),
            "Candidate panel previous-page action did not restore the shared page");
    invoke("PageDown");
    require(seen.lookup_visible && !seen.candidates.empty(),
            "Shared next page missing");
    auto selected = seen.candidates.front();
    invoke("CandidateClicked", g_variant_new("(uuu)", 0, 1, 0));
    require(seen.committed == "你好" + selected,
            "Candidate click did not use shared global index");
    invoke("Reset");
    const auto committed_before_stale_click = seen.committed;
    invoke("CandidateClicked", g_variant_new("(uuu)", 0, 1, 0));
    settle_lookup();
    require(seen.committed == committed_before_stale_click &&
                !seen.lookup_visible,
            "Candidate click used a cleared rendered snapshot");
    require(key(','), "Punctuation not consumed");
    require(seen.committed == "你好" + selected + "，",
            "Chinese punctuation not applied");
    require(key(IBUS_quotedbl), "Paired quote was not consumed");
    require(seen.committed == "你好" + selected + "，“”",
            "Paired quote output mismatch");
    auto paired_book_titles = seen.committed;
    require(key('<') && key('<'), "Paired book title marks were not consumed");
    require(seen.committed == paired_book_titles + "《》《》",
            "Auto-closed book title marks left Engine nesting elevated");

    // A successful punctuation-space rewrite edits the preceding mark and
    // consumes Space. The mock editor publishes the post-commit surrounding
    // text explicitly, just as a real IBus client does before the next key.
    invoke("Reset");
    seen.committed.clear();
    auto publish_surrounding = [&](const char *value, guint cursor) {
      auto text = ibus_text_new_from_string(value);
      g_object_ref_sink(text);
      invoke("SetSurroundingText",
             g_variant_new("(vuu)",
                           ibus_serializable_serialize(IBUS_SERIALIZABLE(text)),
                           cursor, cursor));
      g_object_unref(text);
    };
    publish_surrounding("好", 1);
    require(key(';') && seen.committed == "；",
            "Space-convert fixture punctuation was not committed");
    publish_surrounding("好；", 2);
    const auto deletes_before_space = seen.delete_surrounding_calls;
    require(
        key(IBUS_space) && seen.committed == "；; " &&
            seen.delete_surrounding_calls == deletes_before_space + 1 &&
            seen.delete_surrounding_offset == -1 &&
            seen.delete_surrounding_count == 1,
        "Smart punctuation rewrite did not replace the mark and consume Space");

    // Auto-completed pairs are deliberately outside the gesture: rewriting
    // only the left half would orphan the closing half.
    publish_surrounding("好", 1);
    require(key(IBUS_quotedbl) && seen.committed == "；; “”",
            "Paired quote fixture was not committed");
    publish_surrounding("好“”", 2);
    const auto deletes_before_pair_space = seen.delete_surrounding_calls;
    require(!key(IBUS_space) &&
                seen.delete_surrounding_calls == deletes_before_pair_space,
            "Space conversion rewrote an auto-completed punctuation pair");

    // Mixed input keeps the ordinary Chinese session while inserting the
    // fixed-resource English/Emoji candidate into the same lookup table.
    invoke("Reset");
    seen.committed.clear();
    for (const char character : std::string("xiaolian"))
      require(key(static_cast<guint>(character)), "Mixed Emoji input was not consumed");
    const auto mixed_emoji = std::find(seen.candidates.begin(), seen.candidates.end(), "😀");
    require(mixed_emoji != seen.candidates.end(),
            "Mixed Emoji candidate was not exposed in the Chinese session");
    const auto mixed_emoji_index = static_cast<guint>(mixed_emoji - seen.candidates.begin());
    invoke("CandidateClicked", g_variant_new("(uuu)", mixed_emoji_index, 1, 0));
    settle_lookup();
    require(seen.committed == "😀" && !seen.preedit_visible && !seen.lookup_visible,
            "Mixed Emoji candidate was not committed through IBus");

    invoke("Reset");
    seen.committed.clear();
    for (const char character : std::string("hello"))
      require(key(static_cast<guint>(character)), "Mixed English input was not consumed");
    const auto mixed_english = std::find(seen.candidates.begin(), seen.candidates.end(), "hello");
    require(mixed_english != seen.candidates.end(),
            "Mixed English candidate was not exposed at the configured prefix threshold");
    const auto mixed_english_index = static_cast<guint>(mixed_english - seen.candidates.begin());
    invoke("CandidateClicked", g_variant_new("(uuu)", mixed_english_index, 1, 0));
    settle_lookup();
    require(seen.committed == "hello" && !seen.preedit_visible && !seen.lookup_visible,
            "Mixed English candidate was not committed through IBus");

    invoke("Reset");
    require(key('u', IBUS_SHIFT_MASK), "Shift+U Unicode mode was not consumed");
    require(seen.preedit_visible && seen.preedit == "U",
            "Shift+U did not enter Unicode mode");
    require(key(IBUS_Escape), "Unicode mode could not be canceled");
    require(key('t', IBUS_SHIFT_MASK), "Shift+T date-time mode was not consumed");
    require(seen.preedit_visible && seen.preedit == "T",
            "Shift+T did not enter date-time mode");
    require(key(IBUS_Escape), "Date-time mode could not be canceled");
    require(key('k', IBUS_SHIFT_MASK), "Shift+K quick-phrase mode was not consumed");
    require(seen.preedit_visible && seen.preedit == "K",
            "Shift+K did not enter quick-phrase mode");
    require(key(IBUS_Escape), "Quick-phrase mode could not be canceled");
    require(key('e', IBUS_SHIFT_MASK), "Shift+E emoji mode was not consumed");
    require(seen.preedit_visible && seen.preedit == "E",
            "Shift+E did not enter emoji mode");
    require(key(IBUS_Escape), "Emoji mode could not be canceled");
    require(key('m', IBUS_SHIFT_MASK), "Shift+M kaomoji mode was not consumed");
    require(seen.preedit_visible && seen.preedit == "M",
            "Shift+M did not enter kaomoji mode");
    require(key(IBUS_Escape), "Kaomoji mode could not be canceled");
    require(key('j', IBUS_SHIFT_MASK), "Shift+J super-jianpin mode was not consumed");
    require(seen.preedit_visible && seen.preedit == "J",
            "Shift+J did not enter super-jianpin mode");
    require(key(IBUS_Escape), "Super-jianpin mode could not be canceled");
    require(key('y', IBUS_SHIFT_MASK), "Shift+Y temporary English mode was not consumed");
    require(seen.preedit_visible && seen.preedit == "Y",
            "Shift+Y did not enter temporary English mode");
    require(key(IBUS_Escape), "Temporary English mode could not be canceled");
    require(key('r', IBUS_SHIFT_MASK), "Shift+R temporary Japanese mode was not consumed");
    require(seen.preedit_visible && seen.preedit == "R",
            "Shift+R did not enter temporary Japanese mode");
    require(key(IBUS_Escape), "Temporary Japanese mode could not be canceled");

    // Local-mode submissions must traverse the IBus bridge as commits, not
    // merely expose a display prefix. These inputs are fixed, public fixtures
    // and do not contain user-provided text.
    invoke("Reset");
    seen.committed.clear();
    require(key('u', IBUS_SHIFT_MASK), "Unicode mode could not restart");
    for (const char character : std::string("4e00"))
      require(key(static_cast<guint>(character)), "Unicode scalar input was not consumed");
    require(seen.preedit == "U4e00" && seen.candidates.size() == 1 &&
                seen.candidates.front() == "一",
            "Unicode mode did not expose the deterministic scalar candidate");
    const bool settled_commit_1 = key(IBUS_space);
    settle_lookup();
    require(settled_commit_1 && seen.committed == "一" && !seen.preedit_visible &&
                !seen.lookup_visible,
            "Unicode candidate was not committed through IBus");

    // surrounding text 无效时，输入法自己刚上屏的 ASCII 数字仍应作为智能标点前文。
    // Unicode 模式生成固定的数字，避免把测试依赖到编辑器原有内容。
    invoke("Reset");
    seen.committed.clear();
    require(key('u', IBUS_SHIFT_MASK), "Unicode mode could not start for smart punctuation shadow");
    for (const char character : std::string("0030"))
      require(key(static_cast<guint>(character)), "Unicode digit input was not consumed");
    require(key(IBUS_space) && seen.committed == "0",
            "Unicode mode did not commit the synthetic ASCII digit");
    require(!key(IBUS_space, IBUS_RELEASE_MASK),
            "Unicode Space release was unexpectedly consumed");
    IBUS_ENGINE_GET_CLASS(engine)->set_surrounding_text(engine, nullptr, 0, 0);
    require(key(IBUS_period) && seen.committed == "0.",
            ("IBus did not keep an input-method ASCII digit as smart-punctuation context: committed=[" +
             seen.committed + "]")
                .c_str());

    invoke("Reset");
    seen.committed.clear();
    require(key('t', IBUS_SHIFT_MASK), "Date-time mode could not restart");
    for (const char character : std::string("rq"))
      require(key(static_cast<guint>(character)), "Date-time keyword input was not consumed");
    {
      // The lookup table carries one page, so the whole date list is only
      // observable by paging through it. Windows shows the same seventeen
      // formats behind its own pager.
      std::vector<std::string> paged;
      for (int page = 0; page < 24; ++page) {
        const auto before = seen.candidates;
        for (const auto &candidate : seen.candidates)
          if (std::find(paged.begin(), paged.end(), candidate) == paged.end())
            paged.push_back(candidate);
        if (!key(IBUS_Page_Down) || seen.candidates == before)
          break;
      }
      std::string observed;
      for (const auto &candidate : paged)
        observed += "[" + candidate + "]";
      require(paged.size() >= 13 && !paged.front().empty(),
              ("Date-time mode did not expose current date candidates: count=" +
               std::to_string(paged.size()) + " candidates=" + observed)
                  .c_str());
    }
    const bool settled_commit_2 = key(IBUS_space);
    settle_lookup();
    require(settled_commit_2 && !seen.committed.empty() && !seen.preedit_visible &&
                !seen.lookup_visible,
            "Date-time candidate was not committed through IBus");

    invoke("Reset");
    seen.committed.clear();
    require(key('k', IBUS_SHIFT_MASK), "Quick-phrase mode could not restart");
    for (const char character : std::string("yyds"))
      require(key(static_cast<guint>(character)), "Quick-phrase input was not consumed");
    require(std::any_of(seen.candidates.begin(), seen.candidates.end(),
                        [](const std::string &candidate) { return candidate == "永远滴神"; }),
            "Quick-phrase fixture candidate was not exposed");
    const bool settled_commit_3 = key(IBUS_space);
    settle_lookup();
    require(settled_commit_3 && seen.committed == "永远滴神" && !seen.preedit_visible &&
                !seen.lookup_visible,
            "Quick-phrase candidate was not committed through IBus");

    invoke("Reset");
    seen.committed.clear();
    require(key('j', IBUS_SHIFT_MASK), "Super-jianpin mode could not restart");
    for (const char character : std::string("nh"))
      require(key(static_cast<guint>(character)), "Super-jianpin input was not consumed");
    // The engine ranks 女孩/你会 above 你好 for this code, so the fixture pages to
    // the candidate instead of assuming it leads the list.
    const int jianpin_index = page_to("你好");
    {
      std::string observed;
      for (const auto &candidate : seen.candidates)
        observed += "[" + candidate + "]";
      require(jianpin_index >= 0,
              ("Super-jianpin fixture candidate was not exposed: preedit=[" + seen.preedit +
               "] last page=" + observed)
                  .c_str());
    }
    invoke("CandidateClicked",
           g_variant_new("(uuu)", static_cast<guint>(jianpin_index), 1, 0));
    settle_lookup();
    require(seen.committed == "你好" && !seen.preedit_visible && !seen.lookup_visible,
            ("Super-jianpin candidate was not committed through IBus: committed=[" +
             seen.committed + "]")
                .c_str());

    invoke("Reset");
    seen.committed.clear();
    require(key('y', IBUS_SHIFT_MASK), "Temporary English mode could not restart");
    for (const char character : std::string("MSIME"))
      require(key(static_cast<guint>(character)), "Temporary English input was not consumed");
    require(seen.preedit == "YMSIME" && seen.candidates.size() >= 1 &&
                seen.candidates.front() == "MSIME",
            "Temporary English mode did not expose its raw candidate");
    const bool settled_commit_5 = key(IBUS_Return);
    settle_lookup();
    require(settled_commit_5 && seen.committed == "YMSIME" && !seen.preedit_visible &&
                !seen.lookup_visible,
            ("Temporary English raw text was not committed through IBus: handled=" +
             std::to_string(settled_commit_5) + " committed=[" + seen.committed +
             "] preedit=[" + seen.preedit + "] preedit_visible=" +
             std::to_string(seen.preedit_visible) + " lookup_visible=" +
             std::to_string(seen.lookup_visible)).c_str());

    invoke("Reset");
    seen.committed.clear();
    require(key('e', IBUS_SHIFT_MASK), "Emoji mode could not restart");
    for (const char character : std::string("xiaolian"))
      require(key(static_cast<guint>(character)), "Emoji keyword input was not consumed");
    require(!seen.candidates.empty() && seen.candidates.front() == "😀",
            "Emoji mode did not expose the locked-resource fixture candidate");
    const bool settled_commit_6 = key(IBUS_space);
    settle_lookup();
    require(settled_commit_6 && seen.committed == "😀" && !seen.preedit_visible &&
                !seen.lookup_visible,
            "Emoji candidate was not committed through IBus");

    invoke("Reset");
    seen.committed.clear();
    require(key('m', IBUS_SHIFT_MASK), "Kaomoji mode could not restart");
    for (const char character : std::string("kiss"))
      require(key(static_cast<guint>(character)), "Kaomoji keyword input was not consumed");
    require(!seen.candidates.empty() && seen.candidates.front() == "!(*￣(￣　*)",
            "Kaomoji mode did not expose the locked-resource fixture candidate");
    const bool settled_commit_7 = key(IBUS_space);
    settle_lookup();
    require(settled_commit_7 && seen.committed == "!(*￣(￣　*)" && !seen.preedit_visible &&
                !seen.lookup_visible,
            "Kaomoji candidate was not committed through IBus");

    // R mode owns the visible prefix but never forwards it to the Japanese
    // Engine. A candidate commit must therefore restore the Chinese session,
    // and the next letter must start a normal Chinese composition again.
    invoke("Reset");
    seen.committed.clear();
    require(key('r', IBUS_SHIFT_MASK), "Temporary Japanese mode could not restart");
    require(key('k') && key('a'), "Temporary Japanese Romaji input was not consumed");
    require(std::any_of(seen.candidates.begin(), seen.candidates.end(),
                        [](const std::string &candidate) { return candidate.find("か") != std::string::npos; }),
            "Temporary Japanese Romaji candidates were not exposed");
    require(key(IBUS_space), "Temporary Japanese candidate was not committed");
    require(seen.committed.find("か") != std::string::npos,
            "Temporary Japanese candidate commit did not reach IBus");
    require(key('n') && seen.preedit == "n",
            "Temporary Japanese candidate commit did not restore Chinese input");

    // 回车按共享契约原样上屏含入口字母的预编辑，再恢复中文会话。
    invoke("Reset");
    seen.committed.clear();
    require(key('r', IBUS_SHIFT_MASK) && key('k') && key('a') && key(IBUS_Return),
            "Temporary Japanese raw Enter path was not consumed");
    require(seen.committed == "Rka",
            "临时日文回车未原样上屏包含入口字母的预编辑");
    require(key('n') && seen.preedit == "n",
            "Temporary Japanese raw Enter did not restore Chinese input");

    // Backspace on the bare display prefix cancels R mode without emitting R.
    invoke("Reset");
    seen.committed.clear();
    require(key('r', IBUS_SHIFT_MASK) && seen.preedit == "R" && key(IBUS_BackSpace),
            "Backspace did not cancel a bare temporary Japanese prefix");
    require(seen.committed.empty() && !seen.preedit_visible,
            "Bare temporary Japanese prefix escaped after Backspace");

    // The Linux local-mode preference is the shared equivalent of Windows' r_mode switch. 关掉的只是临时日文这一个模式：自 #8809 起引擎把 Shift+R 当成拼音里的大写字母（engine 的 disabled_shift_shortcuts_leave_every_capital_available_for_pinyin），只有「Shift+字母进入快捷模式」总开关关掉才把大写交还应用。所以这里核对的是 Shift+R 再打 a 不进日文：开着时候选窗辅助行带「日文」模式标签，关掉后没有。
    const auto japanese_label_after_ra = [&] {
      invoke("Reset");
      seen.committed.clear();
      const bool typed = key('r', IBUS_SHIFT_MASK) && key('a');
      settle_lookup();
      const bool labelled = seen.auxiliary.find("日文") != std::string::npos;
      const auto observed = "typed=" + std::to_string(typed) + " preedit=[" + seen.preedit +
                            "] aux=[" + seen.auxiliary + "] committed=[" + seen.committed + "]";
      invoke("Reset");
      seen.committed.clear();
      return std::make_pair(typed && labelled, observed);
    };
    {
      const auto [labelled, observed] = japanese_label_after_ra();
      require(labelled, ("Enabled temporary Japanese mode did not label Shift+R a: " + observed).c_str());
    }
    invoke("PropertyActivate",
           g_variant_new("(su)", "LocalModes/temporary_japanese", PROP_STATE_UNCHECKED));
    seen.committed.clear();
    // With a stored preferences directory the menu toggle is a save, not an
    // immediate switch: it is written, read back and only then applied to the
    // session. Asserting the key in the same turn tests the old preference.
    require(wait_saved_preferences([](const nlohmann::json &preferences) {
              return !preferences.at("local_modes")
                          .at("temporary_japanese").get<bool>();
            }),
            "Temporary Japanese disable was not persisted");
    bool japanese_released = false;
    std::string japanese_observed;
    for (int attempt = 0; attempt < 200 && !japanese_released; ++attempt) {
      const auto [labelled, observed] = japanese_label_after_ra();
      japanese_released = !labelled && observed.rfind("typed=1", 0) == 0;
      if (!japanese_released) {
        japanese_observed = observed;
        while (g_main_context_iteration(nullptr, FALSE)) {}
        g_usleep(10000);
      }
    }
    require(japanese_released,
            ("Disabled temporary Japanese mode still entered Japanese on Shift+R: " + japanese_observed).c_str());
    invoke("PropertyActivate",
           g_variant_new("(su)", "LocalModes/temporary_japanese", PROP_STATE_CHECKED));
    require(wait_saved_preferences([](const nlohmann::json &preferences) {
              return preferences.at("local_modes")
                  .at("temporary_japanese").get<bool>();
            }),
            "Temporary Japanese restore was not persisted");
    invoke("Reset");
    invoke("PropertyActivate",
           g_variant_new("(su)", "Scheme/Japanese", PROP_STATE_CHECKED));
    require(wait_saved_preferences([](const nlohmann::json &preferences) {
              return preferences.value("scheme", "quanpin") == "japanese";
            }),
            "Japanese scheme was not persisted");
    require(key('a'), "Japanese scheme did not consume Romaji input");
    require(seen.lookup_visible && !seen.candidates.empty() &&
                seen.candidates.front().find("あ") != std::string::npos,
            "Japanese scheme menu did not switch the Engine");
    const auto japanese_commit = seen.committed;
    // The composition shows the kana the letters make, so the long-vowel mark joins it as ー.
    require(key(IBUS_minus) && seen.preedit == "あー" && seen.lookup_visible &&
                seen.committed == japanese_commit,
            "Japanese minus was intercepted by candidate paging");
    invoke("Reset");
    require(
        key(IBUS_minus) && seen.preedit == "ー" && seen.candidates.size() == 2 &&
            seen.candidates[0] == "ー" && seen.candidates[1] == "-",
        "Bare Japanese minus did not offer long-vowel and hyphen candidates");
    invoke("Reset");
    // 日语只把 - 留给长音；开着「减号/等号翻页」（默认）时 = 翻到下一页，不提交候选（#12004）。
    require(key('k') && key('o') && key('u') && seen.lookup_visible,
            "Japanese kou did not open candidates");
    const auto japanese_first_page = seen.candidates;
    const auto japanese_reading = seen.preedit;
    const bool settled_equal_page = key(IBUS_equal);
    settle_lookup();
    require(settled_equal_page && seen.candidates != japanese_first_page &&
                seen.preedit == japanese_reading && seen.lookup_visible &&
                seen.committed == japanese_commit,
            "Japanese equal key did not page candidates with minus/equal paging on");
    invoke("Reset");
    invoke("PropertyActivate",
           g_variant_new("(su)", "Scheme/Chinese", PROP_STATE_CHECKED));
    require(wait_saved_preferences([](const nlohmann::json &preferences) {
              return preferences.value("scheme", "japanese") == "quanpin";
            }),
            "Chinese scheme was not restored");
    // Korean composes Dubeolsik jamo into a Hangul syllable drawn inline in COMMIT mode, so IBus hands it to the client being left on a focus change. Starting a new syllable commits the previous one, the keys that end a syllable commit it and still reach the application, and punctuation stays ASCII.
    invoke("PropertyActivate",
           g_variant_new("(su)", "Scheme/Korean", PROP_STATE_CHECKED));
    require(wait_saved_preferences([](const nlohmann::json &preferences) {
              return preferences.value("scheme", "quanpin") == "korean" &&
                     preferences.value("last_chinese_scheme", "quanpin") == "quanpin";
            }),
            "Korean scheme was not persisted, or it replaced the last Chinese scheme");
    {
      const auto before = seen.committed;
      require(key('d') && key('k') && key('s') && seen.preedit == "안" &&
                  seen.preedit_visible && seen.preedit_cursor == 1 &&
                  seen.preedit_mode == IBUS_ENGINE_PREEDIT_COMMIT &&
                  !seen.lookup_visible && seen.committed == before,
              "Korean syllable was not drawn inline in commit mode");
      require(key('s') && seen.committed == before + "안" && seen.preedit == "ㄴ",
              "A new Korean syllable did not commit the previous one");
      require(key('u') && key('d') && seen.preedit == "녕",
              "Korean vowel did not join the open syllable");
      require(key(IBUS_BackSpace) && seen.preedit == "녀",
              "Backspace did not remove one jamo");
      require(!key(IBUS_space) && seen.committed == before + "안녀" &&
                  !seen.preedit_visible,
              "Space did not commit the Korean syllable and reach the application");
      require(key('R', IBUS_SHIFT_MASK) && seen.preedit == "ㄲ",
              "Shift+R did not type ㄲ");
      require(key(IBUS_Escape) && !seen.preedit_visible &&
                  seen.committed == before + "안녀",
              "Escape did not discard the Korean syllable");
      require(key('R', IBUS_LOCK_MASK) && seen.preedit == "ㄱ",
              "CapsLock shifted a Korean jamo");
      require(key('k') && key('.') && seen.committed == before + "안녀가." &&
                  !seen.preedit_visible,
              "A mark did not follow the Korean syllable in one commit");
      require(!key('.') && !key('.') && seen.committed == before + "안녀가.",
              "An idle Korean mark was not left to the application as ASCII");
      require(key('r') && key('k') && !key('1') &&
                  seen.committed == before + "안녀가.가" && !seen.preedit_visible,
              "A digit did not end the Korean syllable");
      // Hangul_Hanja or a bare F9 converts the composing syllable to Hanja (msime_client.h, MSIME_CONVERT_HANJA). With the list open the candidate keys choose, Escape only closes it, a paging mark writes the Hangul with it, and a trigger is never passed on while a syllable composes.
      auto hanja_commit = seen.committed;
      require(!key(IBUS_F9) && !key(IBUS_Hangul_Hanja) && seen.committed == hanja_commit,
              "A Hanja key with nothing composing was not left to the application");
      require(key('g') && key('k') && key('s') && key(IBUS_Hangul_Hanja) && seen.lookup_visible &&
                  !seen.candidates.empty() &&
                  seen.candidates.front() == "韓 · 나라 이름 한, 한나라 한" &&
                  seen.preedit == "한" && seen.committed == hanja_commit,
              "Hangul_Hanja did not open the Hanja list with its 훈음 as the row's gloss");
      require(key(IBUS_F9) && seen.preedit == "한" && seen.committed == hanja_commit,
              "The trigger did not keep the syllable when closing the list");
      settle_lookup();
      require(!seen.lookup_visible, "The trigger did not close the Hanja list");
      require(key(IBUS_F9) && seen.lookup_visible && key(IBUS_Down) && key(IBUS_Return) &&
                  seen.committed == hanja_commit + "漢" && !seen.preedit_visible,
              "Return did not choose the highlighted Hanja");
      hanja_commit = seen.committed;
      require(key('g') && key('k') && key('s') && key(IBUS_F9) && key(IBUS_space) &&
                  seen.committed == hanja_commit + "韓",
              "Space did not choose the highlighted Hanja");
      hanja_commit = seen.committed;
      require(key('g') && key('k') && key('s') && key(IBUS_F9) && key(IBUS_2) &&
                  seen.committed == hanja_commit + "漢",
              "A digit did not choose from the Hanja page");
      hanja_commit = seen.committed;
      require(key('g') && key('k') && key('s') && key(IBUS_F9) && key(IBUS_Escape) &&
                  seen.preedit == "한" && seen.committed == hanja_commit,
              "Escape did not close the Hanja list and keep the syllable");
      require(key(IBUS_F9) && key(IBUS_period) && seen.committed == hanja_commit + "한." &&
                  !seen.preedit_visible,
              "A paging mark turned a page instead of writing the Hangul with it");
      hanja_commit = seen.committed;
      require(key('r') && key(IBUS_F9) && seen.preedit == "ㄱ" && seen.committed == hanja_commit,
              "The trigger of a lone jamo was passed on");
      require(key(IBUS_Escape) && !seen.preedit_visible, "Escape did not discard the lone jamo");
      // With number-row selection off a digit is the application's, and it must not land in the document before a syllable and list left hanging: the Hangul is written first.
      invoke("PropertyActivate",
             g_variant_new("(su)", "NumberRowSelection", PROP_STATE_UNCHECKED));
      require(wait_saved_preferences([](const nlohmann::json &preferences) {
                return !preferences.value("number_row_selection", true);
              }),
              "Korean number-row selection was not turned off");
      require(key('g') && key('k') && key('s') && key(IBUS_F9) && seen.lookup_visible &&
                  !key(IBUS_1) && seen.committed == hanja_commit + "한" && !seen.preedit_visible,
              "With number-row selection off a digit did not write the Hangul before reaching the application");
      invoke("PropertyActivate",
             g_variant_new("(su)", "NumberRowSelection", PROP_STATE_CHECKED));
      require(wait_saved_preferences([](const nlohmann::json &preferences) {
                return preferences.value("number_row_selection", false);
              }),
              "Korean number-row selection was not restored");
    }
    invoke("Reset");
    invoke("PropertyActivate",
           g_variant_new("(su)", "Scheme/Chinese", PROP_STATE_CHECKED));
    require(wait_saved_preferences([](const nlohmann::json &preferences) {
              return preferences.value("scheme", "korean") == "quanpin";
            }),
            "Chinese scheme was not restored from Korean");
    invoke("PropertyActivate",
           g_variant_new("(su)", "Scheme/Wubi", PROP_STATE_CHECKED));
    require(wait_saved_preferences([](const nlohmann::json &preferences) {
              return preferences.value("scheme", "quanpin") == "wubi";
            }),
            "Wubi scheme was not persisted");
    require(key('a'), "Explicit Wubi scheme did not switch the Engine");
    invoke("Reset");
    invoke("PropertyActivate",
           g_variant_new("(su)", "Scheme/Quanpin", PROP_STATE_CHECKED));
    require(wait_saved_preferences([](const nlohmann::json &preferences) {
              return preferences.value("scheme", "wubi") == "quanpin";
            }),
            "Quanpin scheme was not restored");
    auto committed = seen.committed;
    phrase();
    const int pending_punctuation_lock =
        lock_test_preferences(root, "pending punctuation");
    invoke("PropertyActivate",
           g_variant_new("(su)", "ChinesePunctuation", PROP_STATE_UNCHECKED));
    require(seen.punctuation_enabled && seen.preedit_visible &&
                seen.preedit == "nihao" && seen.lookup_visible &&
                seen.committed == committed,
            "Pending punctuation save changed the active session");
    flock(pending_punctuation_lock, LOCK_UN);
    close(pending_punctuation_lock);
    require(wait_saved_preferences([](const nlohmann::json &preferences) {
              return !preferences.value("chinese_punctuation", true);
            }) && !seen.punctuation_enabled,
            "English punctuation mode was not persisted");
    require(seen.preedit_visible && seen.preedit == "nihao" &&
                seen.lookup_visible && seen.committed == committed,
            "Punctuation toggle lost composition or committed input");
    invoke("Reset");
    {
      const bool comma_handled = key(',');
      require(!comma_handled && seen.committed == committed,
              ("English punctuation should pass through when idle: handled=" +
               std::to_string(comma_handled) + " committed=[" + seen.committed +
               "] before=[" + committed + "] preedit=[" + seen.preedit + "]")
                  .c_str());
    }
    invoke("PropertyActivate",
           g_variant_new("(su)", "ChinesePunctuation", PROP_STATE_CHECKED));
    require(wait_saved_preferences([](const nlohmann::json &preferences) {
              return preferences.value("chinese_punctuation", false);
            }),
            "Chinese punctuation mode was not restored");
    require(key(','), "Restored Chinese punctuation was not consumed");
    require(seen.committed == committed + "，",
            "Restored punctuation mode did not reach the session");
    // Numpad arithmetic keys are not the configurable minus/equal paging
    // bindings. When a candidate is highlighted they must finish that
    // candidate and append their literal ASCII mark, matching Windows' VK
    // arithmetic punctuation path (including keypad decimal).
    for (const auto &[keypad, mark] : std::vector<std::pair<guint, char>>{
             {IBUS_KP_Decimal, '.'},
             {IBUS_KP_Subtract, '-'},
             {IBUS_KP_Add, '+'},
             {IBUS_KP_Divide, '/'},
             {IBUS_KP_Multiply, '*'}}) {
      invoke("Reset");
      phrase();
      const auto highlighted = seen.candidates.front();
      const auto prefix = seen.committed;
      require(key(keypad), "Keypad punctuation was not consumed");
      require(seen.committed == prefix + highlighted + mark,
              "Keypad punctuation did not finish the highlighted candidate literally");
      settle_lookup();
      require(!seen.preedit_visible && !seen.lookup_visible,
              "Keypad punctuation left the candidate view visible");
    }
    committed = seen.committed;
    phrase();
    require(key(IBUS_KP_Page_Down), "Keypad paging not consumed");
    auto numbered = seen.candidates.front();
    require(key(IBUS_KP_1) && seen.committed == committed + numbered,
            "Keypad digit did not select the shared page");
    invoke("Reset");
    committed = seen.committed;
    phrase();
    require(!key('c', IBUS_CONTROL_MASK) && !seen.preedit_visible,
            "Shortcut was intercepted or left stale composition");
    require(seen.committed == committed,
            "Shortcut unexpectedly committed input");
    require(key(IBUS_space, IBUS_CONTROL_MASK) &&
                key(IBUS_space, IBUS_CONTROL_MASK | IBUS_RELEASE_MASK),
            "Control-space toggle was not handled");
    require(!key('n'), "Disabled input consumed a character");
    invoke("PropertyActivate",
           g_variant_new("(su)", "InputEnabled", PROP_STATE_CHECKED));
    require(key('n'), "InputEnabled property did not re-enable input");
    invoke("Reset");
    require(key(IBUS_space, IBUS_CONTROL_MASK) &&
                key(IBUS_space, IBUS_CONTROL_MASK | IBUS_RELEASE_MASK),
            "Control-space disable was not handled");
    require(!key('n'), "Disabled input consumed a character after property toggle");
    require(key(IBUS_space, IBUS_CONTROL_MASK) &&
                key(IBUS_space, IBUS_CONTROL_MASK | IBUS_RELEASE_MASK),
            "Control-space re-enable was not handled");
    require(key('n'), "Re-enabled input did not consume a character");
    invoke("Reset");
    invoke("Reset");
    invoke("FocusOut");
    settle_lookup();
    require(!seen.preedit_visible && !seen.lookup_visible && !key('n'),
            "Focus loss did not clear and stop input");
    invoke("Set", g_variant_new(
                      "(ssv)", "org.freedesktop.IBus.Engine", "ContentType",
                      g_variant_new("(uu)", IBUS_INPUT_PURPOSE_PASSWORD, 0)));
    invoke("FocusIn");
    require(!seen.mode_sensitive, "Password field exposed a mode switch");
    mode(PROP_STATE_UNCHECKED);
    require(seen.input_enabled, "Password field accepted a mode change");
    require(!key('n') && !seen.preedit_visible && seen.committed == committed,
            "Password input reached engine");
    invoke("Set",
           g_variant_new("(ssv)", "org.freedesktop.IBus.Engine", "ContentType",
                         g_variant_new("(uu)", IBUS_INPUT_PURPOSE_FREE_FORM,
                                       IBUS_INPUT_HINT_PRIVATE)));
    phrase();
    require(key(IBUS_space) && seen.committed == committed + "你好",
            "Private text focus did not recover");
    invoke("FocusOut");
    invoke("FocusIn");
    const int pending_width_lock = lock_test_preferences(root, "pending character width");
    invoke("PropertyActivate", g_variant_new("(su)", "CharacterWidth", 1));
    require(!key('1') && seen.committed == committed + "你好",
            "Pending fullwidth save changed idle character handling");
    flock(pending_width_lock, LOCK_UN);
    close(pending_width_lock);
    require(wait_saved_preferences([](const nlohmann::json &preferences) {
              return preferences.value("character_width", "halfwidth") ==
                     "fullwidth";
            }),
            "Fullwidth idle mode was not persisted");
    require(key('1'), "Fullwidth idle digit was not handled");
    require(seen.committed == committed + "你好１", "Fullwidth ASCII commit mismatch");
    invoke("PropertyActivate", g_variant_new("(su)", "CharacterWidth", 0));
    require(wait_saved_preferences([](const nlohmann::json &preferences) {
              return preferences.value("character_width", "fullwidth") ==
                     "halfwidth";
            }),
            "Halfwidth idle mode was not restored");
    require(!key('2'), "Halfwidth idle digit was intercepted");
    require(seen.committed == committed + "你好１", "Halfwidth ASCII commit mismatch");
    auto settle = [&] {
      const auto deadline = g_get_monotonic_time() + 2200000;
      while (g_get_monotonic_time() < deadline) {
        while (g_main_context_iteration(nullptr, FALSE)) {}
        g_usleep(1000);
      }
    };
    require(!seen.traditional_output, "Traditional output did not start disabled");
    // Holding Ctrl+Shift+F auto-repeats the press. A repeat while the first toggle's save is pending belongs to the shortcut instead of reaching the editor, and one after the save landed does not flip the setting back.
    require(key(IBUS_f, IBUS_CONTROL_MASK | IBUS_SHIFT_MASK),
            "Ctrl+Shift+F was not consumed");
    require(key(IBUS_f, IBUS_CONTROL_MASK | IBUS_SHIFT_MASK),
            "Ctrl+Shift+F repeat during the pending save reached the editor");
    settle();
    require(seen.traditional_output, "First Ctrl+Shift+F did not apply traditional output");
    require(key(IBUS_f, IBUS_CONTROL_MASK | IBUS_SHIFT_MASK),
            "Ctrl+Shift+F repeat after the save was not consumed");
    settle();
    require(seen.traditional_output, "Held Ctrl+Shift+F repeat toggled the character set back");
    require(key(IBUS_f, IBUS_CONTROL_MASK | IBUS_RELEASE_MASK),
            "Ctrl+Shift+F release was not consumed");
    settle();
    std::ifstream saved_preferences(root / "preferences.json");
    nlohmann::json saved_snapshot;
    saved_preferences >> saved_snapshot;
    require(saved_snapshot.at("preferences").at("traditional_chinese_output").get<bool>(),
            "Ctrl+Shift+F did not persist traditional output");
    require(seen.traditional_output,
            "Persisted traditional output was not applied to the active session");
    invoke("PropertyActivate",
           g_variant_new("(su)", "TraditionalOutput", PROP_STATE_UNCHECKED));
    settle();
    require(!seen.traditional_output,
            "Traditional output preference did not restore after the shortcut test");
    std::ifstream current_preferences(root / "preferences.json");
    nlohmann::json current_snapshot;
    current_preferences >> current_snapshot;
    const auto first_external_revision =
        current_snapshot.at("revision").get<uint64_t>() + 1;
    auto save = [&](uint64_t revision, size_t page_size) {
      auto preferences = options.at("preferences");
      preferences["candidate_page_size"] = page_size;
      preferences["learning"] = true;
      preferences["frequency"]["mode"] = "pin";
      preferences["frequency"]["trigger_count"] = 1;
      preferences["mixed_input"]["emoji"] = false;
      preferences["custom_theme"]["candidate_colors"]["text"] = "#abcdef";
      auto snapshot = nlohmann::json{{"format_version", 1},
                                     {"revision", revision},
                                     {"preferences", preferences}};
      std::ofstream(root / "preferences.next") << snapshot.dump();
      std::filesystem::rename(root / "preferences.next", root / "preferences.json");
    };
    phrase();
    save(first_external_revision, 3);
    settle();
    require(seen.preedit == "nihao" && seen.candidates.size() == 2,
            "Preferences interrupted the active composition");
    invoke("Reset");
    phrase();
    require(seen.candidates.size() == 3,
            "Deferred preferences did not apply after reset");
    require(seen.second_candidate_color == 0xabcdef,
            "Reloaded candidate text color did not apply");
    std::ofstream(root / "preferences.json") << "invalid";
    settle();
    require(seen.preedit == "nihao" && seen.candidates.size() == 3,
            "Malformed preferences disturbed composition");
    invoke("Reset");
    save(first_external_revision - 1, 4);
    settle();
    phrase();
    require(seen.candidates.size() == 3,
            "Stale revision replaced live settings");
    invoke("Reset");
    save(first_external_revision, 4);
    settle();
    phrase();
    require(seen.candidates.size() == 3,
            "Conflicting revision replaced live settings");
    invoke("Reset");
    invoke("FocusOut");
    invoke("FocusIn");
    settle();
    phrase();
    require(seen.candidates.size() == 3,
            "Conflicting revision replaced settings after focus recovery");
    invoke("Reset");
    const int lock = lock_test_preferences(root, "synthetic writer");
    save(first_external_revision + 1, 4);
    settle();
    phrase();
    require(seen.candidates.size() == 3, "Reader ignored the writer lock");
    invoke("Reset");
    flock(lock, LOCK_UN);
    close(lock);
    settle();
    phrase();
    require(seen.candidates.size() == 4,
            "Settings did not recover after writer unlock");
    // Only a dictionary row has a weight for the configured frequency mode to move. The lattice puts its generated sentences for nihao (倪好, 你号, ...) straight after the exact dictionary hits at the top, so the first two-character rows after 你好 are usually generated. Selecting one of those stores it as a user phrase instead (the Engine's standalone sentence learning, ported from MSIME-Windows 01c5bca3), which ignores the frequency mode and gives the row a fixed starting weight; it is not expected to come first. Learn a two-character dictionary row - one that shares nihao's two segments - wherever it is paged to. Returns its page position, or -1 if none shows up.
    auto dictionary_two_segment_index = [&] {
      auto menus = seen.candidate_menus;
      for (int page = 0; page < 24; ++page) {
        // The slots come with the candidate menu, which the host publishes 400ms after the page changes; reading them sooner reads the previous page's, or none.
        wait_until([&] { return seen.candidate_menus != menus; });
        for (const auto slot : seen.dictionary_slots)
          if ((page > 0 || slot > 0) && slot < seen.candidates.size() &&
              g_utf8_strlen(seen.candidates[slot].c_str(), -1) == 2)
            return static_cast<int>(slot);
        const auto before = seen.candidates;
        menus = seen.candidate_menus;
        if (!key(IBUS_Page_Down) || seen.candidates == before)
          break;
      }
      return -1;
    };
    auto private_candidates = seen.candidates;
    const int private_learn = dictionary_two_segment_index();
    require(private_learn >= 0,
            "Private session exposed no two-segment dictionary candidate to learn");
    invoke("CandidateClicked",
           g_variant_new("(uuu)", static_cast<guint>(private_learn), 1, 0));
    phrase();
    require(seen.candidates == private_candidates,
            "Reload enabled frequency learning in a private session");
    invoke("Reset");
    invoke("Set",
           g_variant_new("(ssv)", "org.freedesktop.IBus.Engine", "ContentType",
                         g_variant_new("(uu)", IBUS_INPUT_PURPOSE_FREE_FORM, 0)));
    settle();
    phrase();
    const int learn_index = dictionary_two_segment_index();
    require(learn_index >= 0,
            "Normal session exposed no two-segment dictionary candidate to learn");
    auto learned = seen.candidates.at(static_cast<std::size_t>(learn_index));
    const auto before_learning = seen.candidates;
    invoke("CandidateClicked",
           g_variant_new("(uuu)", static_cast<guint>(learn_index), 1, 0));
    const auto committed_learning = seen.committed;
    phrase();
    {
      std::string observed;
      for (const auto &candidate : seen.candidates)
        observed += "[" + candidate + "]";
      std::string before;
      for (const auto &candidate : before_learning)
        before += "[" + candidate + "]";
      std::string journal = "missing";
      {
        std::error_code error;
        for (const auto &entry :
             std::filesystem::recursive_directory_iterator(root, error)) {
          if (entry.path().filename() == "msime_user.db")
            journal = entry.path().string() + " size=" +
                      std::to_string(std::filesystem::file_size(entry.path(), error));
        }
      }
      require(seen.candidates.front() == learned,
              ("Normal session did not restore configured frequency learning: learned=[" +
               learned + "] committed=[" + committed_learning + "] before=" + before +
               " after=" + observed + " journal=" + journal +
               " learning=" + std::to_string(seen.learning_enabled) +
               " learning_sensitive=" + std::to_string(seen.learning_sensitive))
                  .c_str());
    }
    invoke("Reset");
    // Right-click is the Windows context menu, which changes nothing until an action is picked. IBus has no per-candidate menu; without the GNOME extension or an X connection (as here) the menu cannot open, so the click leaves the user dictionary alone and the auxiliary line lists the candidate maintenance shortcuts instead of pinning. The old pin raised the row's weight, so a dictionary row paged past the top would have come first on the retyped page.
    {
      phrase();
      const auto baseline = seen.candidates;
      const int target = dictionary_two_segment_index();
      require(target >= 0, "Fixture exposed no dictionary candidate past the top to right-click");
      const auto page_before = seen.candidates;
      const auto aux_before = seen.auxiliary;
      const auto committed_before = seen.committed;
      invoke("CandidateClicked", g_variant_new("(uuu)", static_cast<guint>(target), 3, 0));
      require(seen.candidates == page_before && seen.committed == committed_before &&
                  seen.preedit == "nihao" && seen.lookup_visible &&
                  seen.auxiliary == msime::linux_host::candidate_maintenance_shortcut_hint,
              ("Right-click changed the composition or showed no menu hint: aux=[" +
               seen.auxiliary + "]")
                  .c_str());
      require(wait_until([&] { return seen.auxiliary == aux_before; }),
              ("Right-click hint did not give the page number back: aux=[" + seen.auxiliary +
               "] expected=[" + aux_before + "]")
                  .c_str());
      invoke("Reset");
      phrase();
      require(seen.candidates == baseline, "Right-click changed the user dictionary order");
      invoke("Reset");
    }
    struct Binding {
      const char *name;
      guint next;
      guint previous;
      bool candidate;
    };
    const std::vector<Binding> bindings = {
        {"minus_equal", IBUS_equal, IBUS_minus, false},
        {"comma_period", IBUS_period, IBUS_comma, false},
        {"brackets", IBUS_bracketright, IBUS_bracketleft, false},
        {"tab", IBUS_Tab, IBUS_ISO_Left_Tab, false},
        {"page_up_down", IBUS_KP_Page_Down, IBUS_KP_Page_Up, false},
        {"arrows", IBUS_KP_Down, IBUS_KP_Up, true}};
    // Paging bindings are mutually exclusive with word-to-character. Disable
    // the latter explicitly now that it follows the enabled Windows default.
    options["preferences"]["word_character"]["enabled"] = false;
    uint64_t revision = first_external_revision + 2;
    for (const auto &binding : bindings) {
      for (const auto &item : bindings)
        options["preferences"]["navigation"][item.name] = false;
      options["preferences"]["navigation"][binding.name] = true;
      phrase();
      auto first_page = seen.candidates;
      auto before_commit = seen.committed;
      save(revision++, 4);
      settle();
      require(seen.preedit == "nihao", "Binding update canceled composition");
      require(key(binding.next), "Configured forward binding was not handled");
      require(binding.candidate ? seen.cursor == 1
                                : seen.candidates != first_page,
              "Configured forward binding did not move candidates");
      require(key(binding.previous,
                  binding.previous == IBUS_ISO_Left_Tab ? IBUS_SHIFT_MASK : 0),
              "Configured backward binding was not handled");
      require(
          seen.candidates == first_page && seen.cursor == 0 &&
              seen.committed == before_commit,
          "Navigation changed input or failed to return to first candidate");
      // A Ctrl chord on an enabled navigation key is the application's shortcut (Ctrl+Tab switches tabs, Ctrl+PageDown switches documents), not paging. Like Ctrl+a and the Fcitx5 host it cancels the composition and goes to the application, so no preedit is left behind in the editor.
      const std::string binding_name = binding.name;
      if (binding_name == "tab" || binding_name == "page_up_down") {
        const std::vector<std::pair<guint, guint>> chords =
            binding_name == "tab"
                ? std::vector<std::pair<guint, guint>>{
                      {IBUS_Tab, IBUS_CONTROL_MASK},
                      {IBUS_ISO_Left_Tab, IBUS_CONTROL_MASK | IBUS_SHIFT_MASK}}
                : std::vector<std::pair<guint, guint>>{
                      {IBUS_Page_Down, IBUS_CONTROL_MASK},
                      {IBUS_Page_Up, IBUS_CONTROL_MASK}};
        for (const auto &chord : chords) {
          invoke("Reset");
          phrase();
          require(seen.preedit == "nihao" && !seen.candidates.empty(),
                  "Modified navigation fixture did not show candidates");
          const auto committed_before = seen.committed;
          const bool chord_forwarded = !key(chord.first, chord.second);
          settle_lookup();
          require(chord_forwarded && seen.committed == committed_before &&
                      !seen.preedit_visible && !seen.lookup_visible,
                  ("Modified navigation key paged or left the composition behind: key=" +
                   std::to_string(chord.first) + " state=" + std::to_string(chord.second) +
                   " forwarded=" + std::to_string(chord_forwarded) + " committed=[" +
                   seen.committed + "] expected=[" + committed_before + "] preedit=" +
                   std::to_string(seen.preedit_visible) + " lookup=" +
                   std::to_string(seen.lookup_visible))
                      .c_str());
        }
        // The bare binding still pages after a cancelled chord.
        phrase();
        const auto chord_first_page = seen.candidates;
        require(key(binding.next) && seen.candidates != chord_first_page,
                "Navigation binding stopped paging after a modified chord");
        require(key(binding.previous,
                    binding.previous == IBUS_ISO_Left_Tab ? IBUS_SHIFT_MASK : 0) &&
                    seen.candidates == chord_first_page,
                "Navigation binding did not page back after a modified chord");
      }
      invoke("Reset");
    }
    // The panel wheel arrives as cursor_up/down. As on Windows it pages only with 鼠标滚轮 on and otherwise does nothing; keyboard arrows stay on the key path above.
    for (const bool wheel : {false, true}) {
      options["preferences"]["navigation"]["mouse_wheel"] = wheel;
      save(revision++, 4);
      settle();
      phrase();
      const auto wheel_first_page = seen.candidates;
      const auto wheel_committed = seen.committed;
      invoke("CursorDown");
      if (wheel)
        require(wait_until([&] { return seen.candidates != wheel_first_page; }) &&
                    seen.cursor == 0 && seen.committed == wheel_committed,
                "Wheel with 鼠标滚轮 on did not page the candidates");
      else
        require(seen.candidates == wheel_first_page && seen.cursor == 0 &&
                    seen.committed == wheel_committed && seen.preedit == "nihao",
                "Wheel with 鼠标滚轮 off moved the page or the highlight");
      invoke("CursorUp");
      require(seen.candidates == wheel_first_page && seen.cursor == 0 &&
                  seen.committed == wheel_committed,
              "Wheel up did not return to the first page");
      invoke("Reset");
    }
    options["preferences"]["navigation"]["mouse_wheel"] = false;
    // NumLock (Mod2) or a button mask in the panel's state argument must not block a click, as the Windows candidate window commits regardless of modifiers.
    for (const guint click_state : {guint(IBUS_MOD2_MASK), guint(IBUS_BUTTON1_MASK)}) {
      phrase();
      const auto expected = seen.committed + seen.candidates.front();
      invoke("CandidateClicked", g_variant_new("(uuu)", 0, 1, click_state));
      settle_lookup();
      require(seen.committed == expected && !seen.preedit_visible && !seen.lookup_visible,
              ("Candidate click with state " + std::to_string(click_state) +
               " did not select: committed=[" + seen.committed + "] expected=[" + expected + "]")
                  .c_str());
    }
    for (const auto &binding : bindings)
      options["preferences"]["navigation"][binding.name] = false;
    save(revision++, 4);
    settle();
    for (guint native_key : {IBUS_Tab, IBUS_ISO_Left_Tab, IBUS_Page_Down,
                             IBUS_Page_Up, IBUS_Down, IBUS_Up}) {
      require(!key(native_key), "Idle native navigation was consumed");
      phrase();
      auto expected = seen.committed + seen.candidates.front();
      // The key is what finishes the composition here, so the panel can only be
      // gone after it has been pressed.
      const bool native_forwarded = !key(native_key);
      settle_lookup();
      require(native_forwarded && seen.committed == expected &&
                  !seen.preedit_visible && !seen.lookup_visible,
              ("Disabled navigation lost input or intercepted the editor key: forwarded=" +
               std::to_string(native_forwarded) + " committed=[" + seen.committed +
               "] expected=[" + expected + "] preedit=" +
               std::to_string(seen.preedit_visible) + " lookup=" +
               std::to_string(seen.lookup_visible))
                  .c_str());
    }
    phrase();
    auto expected_punctuation = seen.committed + seen.candidates.front() + "。";
    require(key(IBUS_period) && seen.committed == expected_punctuation,
            "Disabled period paging did not restore punctuation");
    options["preferences"]["navigation"]["minus_equal"] = true;
    save(revision++, 4);
    settle();
    require(key('U', IBUS_SHIFT_MASK), "Unicode entry failed");
    require(key('+', IBUS_SHIFT_MASK) && seen.preedit == "U+",
            "Equal-key paging intercepted Unicode plus");
    for (char c : std::string("4e2d"))
      require(key(c), "Unicode digit failed");
    require(seen.preedit == "U+4e2d", "Unicode sequence was not preserved");
    require(seen.auxiliary.find("U+") != std::string::npos,
            "Unicode candidate mode indicator missing");
    invoke("Reset");
    require(seen.auxiliary.empty(), "Reset left a stale mode indicator");
    auto edge_text = [](const std::string &text, bool last) {
      auto length = g_utf8_strlen(text.c_str(), -1);
      require(length >= 1, "Expected a nonempty fixture candidate");
      gchar *part = g_utf8_substring(text.c_str(), last ? length - 1 : 0,
                                     last ? length : 1);
      std::string result(part);
      g_free(part);
      return result;
    };
    for (bool minus : {false, true}) {
      const char *group = minus ? "minus_equal" : "brackets";
      for (const auto &binding : bindings)
        options["preferences"]["navigation"][binding.name] = false;
      options["preferences"]["word_character"] = {{"enabled", true},
                                                  {"keys", group}};
      phrase();
      save(revision++, 4);
      settle();
      require(seen.preedit == "nihao", "Edge binding update canceled input");
      auto first = seen.committed + edge_text(seen.candidates.front(), false);
      require(key(minus ? IBUS_minus : IBUS_bracketleft) &&
                  seen.committed == first && !seen.preedit_visible,
              "First Han binding failed");
      phrase();
      invoke("PageDown");
      auto last =
          seen.committed + edge_text(seen.candidates.at(seen.cursor), true);
      const bool settled_commit_9 = key(minus ? IBUS_equal : IBUS_bracketright);
      settle_lookup();
      require(settled_commit_9 &&
                  seen.committed == last && !seen.lookup_visible,
              "Last Han binding did not use the displayed global candidate");
      // An invalid simultaneous paging binding must not replace live settings.
      options["preferences"]["navigation"][group] = true;
      save(revision++, 4);
      settle();
      phrase();
      first = seen.committed + edge_text(seen.candidates.front(), false);
      require(key(minus ? IBUS_minus : IBUS_bracketleft) &&
                  seen.committed == first,
              "Conflicting settings replaced the live edge binding");
      options["preferences"]["navigation"][group] = false;
    }
    // A Unicode Latin candidate contains no Han: finish it, then insert the
    // requested punctuation through the shared runtime rather than dropping it.
    options["preferences"]["word_character"]["keys"] = "brackets";
    save(revision++, 4);
    settle();
    require(key('U', IBUS_SHIFT_MASK), "Non-Han fixture entry failed");
    for (char c : std::string("0041"))
      require(key(c), "Non-Han fixture digit failed");
    auto non_han = seen.committed + "A";
    require(key(IBUS_bracketright) && seen.committed.find(non_han) == 0 &&
                seen.committed.size() > non_han.size() && !seen.preedit_visible,
            "Non-Han edge fallback lost candidate or punctuation");
    options["preferences"]["word_character"]["enabled"] = false;
    save(revision++, 4);
    settle();
    phrase();
    auto disabled = seen.committed + seen.candidates.front();
    require(key(IBUS_bracketright) && seen.committed.find(disabled) == 0 &&
                seen.committed.size() > disabled.size() &&
                !seen.preedit_visible,
            "Disabled edge binding did not restore normal punctuation");
    options["preferences"]["word_character"]["enabled"] = true;
    options.erase("preferences_directory");
    msime_ibus_configure(options.dump());
    invoke("Set",
           g_variant_new("(ssv)", "org.freedesktop.IBus.Engine", "ContentType",
                         g_variant_new("(uu)", IBUS_INPUT_PURPOSE_FREE_FORM,
                                       IBUS_INPUT_HINT_PRIVATE)));
    phrase();
    auto startup = seen.committed + edge_text(seen.candidates.front(), false);
    require(key(IBUS_bracketleft) && seen.committed == startup,
            "Startup edge binding required a preferences reload");
    require(key('U', IBUS_SHIFT_MASK), "Non-BMP fixture entry failed");
    for (char c : std::string("20000"))
      require(key(c), "Non-BMP fixture digit failed");
    auto supplementary = seen.committed + "𠀀";
    require(key(IBUS_bracketright) && seen.committed == supplementary,
            "Supplementary Han selection split a Unicode character");
    phrase();
    auto shifted = seen.committed + seen.candidates.front();
    require(key(IBUS_braceright, IBUS_SHIFT_MASK) &&
                seen.committed.find(shifted) == 0 &&
                seen.committed.size() > shifted.size(),
            "Shifted symbol triggered word-to-character selection");
    ibus_object_destroy(IBUS_OBJECT(engine));
    g_object_unref(engine);
    auto external_skin = options;
    external_skin.erase("preferences_directory");
    external_skin["candidate_skin_catalog"] = {
        {"scanned", true},
        {"packages",
         {{{"id", "sakura"},
           {"title", "樱花"},
           {"base", "system"},
           {"layouts", {"horizontal", "vertical"}},
           {"candidate", {{"light", {{"surface", "#654321"}, {"selected", "#fedcba"}}}}}}}}};
    external_skin["preferences"]["candidate_theme"] = "light";
    external_skin["preferences"]["custom_theme"] = {
        {"candidate_skin", "sakura"}, {"candidate_colors", {{"surface", "#123456"}}}};
    msime_ibus_configure(external_skin.dump());
    engine = create_engine();
    seen = Observation{};
    invoke("FocusIn");
    phrase();
    require(
        seen.second_candidate_background == 0x123456,
        "Custom candidate surface color was overwritten by an external skin");
    require(seen.first_candidate_background == 0xfedcba,
            "External skin selected color was not drawn");
    require(seen.global_theme == "sakura",
            "Theme menu did not show the external skin drawn");
    // Screen keyboard keys arrive over panel-input.sock and go through the engine before the editor, the way SendInput passes through the IME on Windows. Text from handwriting, emoji and voice is still committed as it is.
    {
      require(key(IBUS_Escape), "Screen keyboard fixture could not cancel the composition");
      const auto panel_socket = runtime / "msime-client" / "panel-input.sock";
      require(std::filesystem::exists(panel_socket), "Panel input socket did not open on focus");
      // The host serves the socket from this thread's main loop, so keep iterating it until the reply arrives.
      auto panel = [&](const nlohmann::json &request) {
        std::string reply;
        const int fd = socket(AF_UNIX, SOCK_STREAM | SOCK_CLOEXEC, 0);
        require(fd >= 0, "Panel input client socket");
        sockaddr_un address{};
        address.sun_family = AF_UNIX;
        std::strncpy(address.sun_path, panel_socket.c_str(), sizeof(address.sun_path) - 1);
        const auto line = request.dump() + "\n";
        if (::connect(fd, reinterpret_cast<sockaddr *>(&address), sizeof(address)) == 0 &&
            send(fd, line.data(), line.size(), MSG_NOSIGNAL) == static_cast<ssize_t>(line.size())) {
          const auto deadline = g_get_monotonic_time() + 5 * G_USEC_PER_SEC;
          while (reply.find('\n') == std::string::npos && g_get_monotonic_time() < deadline) {
            while (g_main_context_iteration(nullptr, FALSE)) {}
            pollfd ready{fd, POLLIN, 0};
            if (poll(&ready, 1, 1) <= 0) continue;
            char buffer[256];
            const auto count = recv(fd, buffer, sizeof(buffer), 0);
            if (count <= 0) break;
            reply.append(buffer, static_cast<size_t>(count));
          }
        }
        close(fd);
        return reply == "{\"ok\":true}\n";
      };
      // Evdev codes, as the panel sends them.
      auto panel_key = [&](const char *name, guint keycode) {
        return panel({{"op", "key"}, {"key", name}, {"keycode", keycode}});
      };
      seen.forwarded.clear();
      auto before = seen.committed;
      require(panel_key("n", 49) && panel_key("i", 23) && panel_key("h", 35) &&
                  panel_key("a", 30) && panel_key("o", 24),
              "Screen keyboard letters were refused");
      require(wait_until([&] { return seen.preedit_visible && seen.preedit == "nihao"; }) &&
                  !seen.candidates.empty(),
              "Screen keyboard letters did not compose");
      // Earlier sections select and learn nihao candidates, so the first one is whatever the ranking now puts there, as every other phrase() check in this file assumes.
      // 第一次画出 nihao 的那一页之后，后台整句结果还会再换一次首选（负载高时更晚），读早了，下面空格上屏的就不是这里记下的那条。等候选连续 300 ms 不变再读。
      {
        auto stable_since = g_get_monotonic_time();
        auto last = seen.candidates;
        const auto deadline = stable_since + 5 * G_USEC_PER_SEC;
        while (g_get_monotonic_time() - stable_since < 300000 && g_get_monotonic_time() < deadline) {
          while (g_main_context_iteration(nullptr, FALSE)) {}
          if (seen.candidates != last) {
            last = seen.candidates;
            stable_since = g_get_monotonic_time();
          }
          g_usleep(1000);
        }
      }
      require(!seen.candidates.empty() && seen.cursor == 0,
              "Screen keyboard composition lost its candidates or highlight");
      const auto composed = before + seen.candidates.front();
      require(panel_key("space", 57), "Screen keyboard Space was refused");
      require(wait_until([&] { return seen.committed != before; }) &&
                  seen.committed == composed && seen.forwarded.empty(),
              ("Screen keyboard typed raw letters instead of composing: committed=[" + seen.committed +
               "] expected=[" + composed + "] forwarded=" + std::to_string(seen.forwarded.size()))
                  .c_str());
      // A composition started on the physical keyboard: the screen keyboard's digits select from it and its BackSpace edits it.
      phrase();
      require(seen.candidates.size() >= 2, "Screen keyboard selection fixture has one candidate");
      const auto second = seen.committed + seen.candidates.at(1);
      require(panel_key("2", 3), "Screen keyboard digit was refused");
      require(wait_until([&] { return seen.committed == second; }) && seen.forwarded.empty(),
              "Screen keyboard digit did not select the second candidate");
      // A candidate shorter than the reading leaves the rest composing.
      key(IBUS_Escape);
      phrase();
      require(panel_key("BackSpace", 14), "Screen keyboard BackSpace was refused");
      require(wait_until([&] { return seen.preedit == "niha"; }) && seen.forwarded.empty(),
              "Screen keyboard BackSpace did not edit the composition");
      require(key(IBUS_Escape), "Screen keyboard fixture could not cancel the composition");
      // With nothing to compose, the whole stroke goes on to the editor.
      require(panel_key("BackSpace", 14), "Idle screen keyboard BackSpace was refused");
      require(wait_until([&] { return seen.forwarded.size() == 2; }) &&
                  seen.forwarded[0].keyval == IBUS_BackSpace && seen.forwarded[0].keycode == 14 &&
                  (seen.forwarded[0].state & IBUS_RELEASE_MASK) == 0 &&
                  seen.forwarded[1].keyval == IBUS_BackSpace &&
                  (seen.forwarded[1].state & IBUS_RELEASE_MASK) != 0,
              "Idle screen keyboard BackSpace did not reach the editor as one stroke");
      before = seen.committed;
      require(panel({{"op", "text"}, {"text", "好"}}), "Panel text was refused");
      require(wait_until([&] { return seen.committed == before + "好"; }) &&
                  seen.forwarded.size() == 2,
              "Panel text did not commit as it is");
      before = seen.committed;
      require(panel({{"op", "text"}, {"text", "0"}}),
              "Panel ASCII text was refused");
      require(wait_until([&] { return seen.committed == before + "0"; }),
              "Panel ASCII text did not commit");
      IBUS_ENGINE_GET_CLASS(engine)->set_surrounding_text(engine, nullptr, 0, 0);
      // 和上面 Unicode 模式上屏的数字一样：影子前文里末尾是 ASCII 数字，智能标点由宿主自己上屏半角「.」（处理了这个键），不出「。」。这里原先写成「不处理、什么都不上屏」，与宿主在 #8402 里实现的行为相反，默认分支一直没进 CI，所以没人发现。
      const bool panel_period_handled = key(IBUS_period);
      require(panel_period_handled && seen.committed == before + "0.",
              ("Panel ASCII text did not provide smart-punctuation shadow context: handled=" +
               std::to_string(panel_period_handled) + " committed=[" + seen.committed.substr(before.size()) + "]")
                  .c_str());
      // Under CapsLock a physical letter arrives uppercase with the lock and goes to the editor; the screen keyboard's lowercase letter has to do the same rather than start a composition.
      require(!key('N', IBUS_LOCK_MASK) && !key('N', IBUS_LOCK_MASK | IBUS_RELEASE_MASK) &&
                  !seen.preedit_visible,
              "CapsLock letter was composed");
      seen.forwarded.clear();
      require(panel_key("n", 49), "Screen keyboard letter under CapsLock was refused");
      require(wait_until([&] { return seen.forwarded.size() == 2; }) &&
                  seen.forwarded[0].keyval == 'N' && seen.forwarded[1].keyval == 'N' &&
                  (seen.forwarded[0].state & IBUS_RELEASE_MASK) == 0 &&
                  (seen.forwarded[1].state & IBUS_RELEASE_MASK) != 0 && !seen.preedit_visible,
              "Screen keyboard letter under CapsLock did not reach the editor uppercase");
      // A key without the lock reports it off again.
      key(IBUS_Escape);
      key(IBUS_Escape, IBUS_RELEASE_MASK);
      // In English mode the engine passes the letter on untouched, as one whole stroke.
      require(key(IBUS_space, IBUS_CONTROL_MASK) &&
                  key(IBUS_space, IBUS_CONTROL_MASK | IBUS_RELEASE_MASK) && !seen.input_enabled,
              "Ctrl+Space did not enter English mode for the screen keyboard");
      seen.forwarded.clear();
      require(panel_key("n", 49), "Screen keyboard letter in English mode was refused");
      require(wait_until([&] { return seen.forwarded.size() == 2; }) &&
                  seen.forwarded[0].keyval == 'n' && seen.forwarded[0].keycode == 49 &&
                  (seen.forwarded[0].state & IBUS_RELEASE_MASK) == 0 &&
                  seen.forwarded[1].keyval == 'n' &&
                  (seen.forwarded[1].state & IBUS_RELEASE_MASK) != 0 && !seen.preedit_visible,
              "Screen keyboard letter in English mode did not reach the editor as one stroke");
      require(key(IBUS_space, IBUS_CONTROL_MASK) &&
                  key(IBUS_space, IBUS_CONTROL_MASK | IBUS_RELEASE_MASK) && seen.input_enabled,
              "Ctrl+Space did not restore Chinese mode after the screen keyboard");
    }
    invoke("Disable");
    require(!key('n'), "Disabled engine consumed input");
    // 注音、越南文、藏文和笔画各自跑在单独的引擎上，上面的用例不受它们留下的状态影响。注入的选项是权威来源，所以从菜单选的方案立即生效，而不是经由偏好存储。
    {
      const auto dictionaries = root / "language-dictionaries";
      std::filesystem::create_directory(dictionaries);
      auto languages = options;
      languages.erase("preferences_directory");
      languages["language_dictionaries"] = dictionaries.string();
      languages["preferences"]["scheme"] = "zhuyin";
      languages["preferences"]["last_chinese_scheme"] = "quanpin";
      languages["preferences"]["character_width"] = "halfwidth";
      languages["preferences"]["vietnamese"]["input_method"] = "vni";
      const auto restart = [&] {
        ibus_object_destroy(IBUS_OBJECT(engine));
        g_object_unref(engine);
        msime_ibus_configure(languages.dump());
        engine = create_engine();
        seen = Observation{};
        invoke("FocusIn");
      };
      const auto offered = [&](const char *entry) { return seen.scheme_entries.count(entry) != 0; };
      const auto checked = [&](const char *entry) {
        const auto found = seen.scheme_entries.find(entry);
        return found != seen.scheme_entries.end() && found->second;
      };
      // Zhuyin saved as the scheme while its dictionary is missing: host-api runs the last Chinese scheme instead, and the menu neither offers Zhuyin nor claims it is in use.
      restart();
      require(offered("Scheme/Quanpin") && offered("Scheme/Vietnamese") && !offered("Scheme/Zhuyin") &&
                  !offered("Scheme/Cantonese") && !offered("Scheme/Stroke"),
              "The scheme menu offered Zhuyin or Stroke without its dictionary");
      require(checked("Scheme/Chinese") && checked("Scheme/Quanpin"),
              "The scheme menu did not mark the quanpin fallback of a missing Zhuyin dictionary");
      require(key('n') && seen.preedit == "n" && seen.lookup_visible && !seen.candidates.empty(),
              "A missing Zhuyin dictionary did not fall back to quanpin");
      invoke("Reset");
      invoke("PropertyActivate", g_variant_new("(su)", "Scheme/Zhuyin", PROP_STATE_CHECKED));
      require(key('n') && seen.preedit == "n" && seen.lookup_visible,
              "Zhuyin was selected without its dictionary");
      invoke("Reset");
      invoke("PropertyActivate", g_variant_new("(su)", "Scheme/Stroke", PROP_STATE_CHECKED));
      require(key('n') && seen.preedit == "n" && seen.lookup_visible && !checked("Scheme/Stroke"),
              "Stroke was selected without its dictionary");
      invoke("Reset");
      // With the dictionary installed the saved Zhuyin runs and is offered.
      const auto fixture = std::string("python3 '") + MSIME_ZHUYIN_DICTIONARY_FIXTURE + "' '" + dictionaries.string() + "'";
      require(std::system(fixture.c_str()) == 0, "Zhuyin dictionary fixture was not written");
      restart();
      require(offered("Scheme/Zhuyin") && checked("Scheme/Chinese") && checked("Scheme/Zhuyin") &&
                  !checked("Scheme/Quanpin") && !offered("Scheme/Cantonese"),
              "The scheme menu did not offer and mark Zhuyin with its dictionary installed");
      // 1 8 spells ㄅㄚ: the digit is a bopomofo key, not a candidate shortcut, and Space is the first tone, which converts without opening a list.
      auto before = seen.committed;
      require(key('1') && seen.preedit_visible && key('8') && seen.committed == before,
              "Zhuyin did not spell with the digit row");
      require(key(IBUS_space) && seen.preedit == "八" && seen.committed == before &&
                  seen.preedit_mode == IBUS_ENGINE_PREEDIT_COMMIT,
              "Space did not give the Zhuyin syllable its first tone");
      settle_lookup();
      require(!seen.lookup_visible, "The first tone opened the Zhuyin list");
      require(key(IBUS_Down) && seen.lookup_visible && seen.candidates.size() == 2 &&
                  seen.candidates[0].rfind("八", 0) == 0 && seen.candidates[1].rfind("巴", 0) == 0,
              "Down did not open the Zhuyin list");
      require(key('2') && seen.preedit == "巴" && seen.committed == before,
              "A digit did not pick from the open Zhuyin list without committing");
      settle_lookup();
      require(!seen.lookup_visible, "Picking a Zhuyin candidate left the list open");
      require(key(IBUS_Down) && seen.lookup_visible && key('1') && seen.preedit == "八" &&
                  seen.committed == before,
              "1 did not pick the first row of the Zhuyin list");
      require(key(IBUS_Return) && seen.committed == before + "八" && !seen.preedit_visible,
              "Return did not commit the Zhuyin conversion");
      // F9 opens the list too, Escape closes it and keeps the conversion, and a second Escape discards it.
      before = seen.committed;
      require(key('1') && key('8') && key(IBUS_space) && key(IBUS_F9) && seen.lookup_visible,
              "F9 did not open the Zhuyin list");
      require(key(IBUS_Escape) && seen.preedit == "八", "Escape did not close the Zhuyin list");
      settle_lookup();
      require(!seen.lookup_visible && key(IBUS_Escape) && !seen.preedit_visible && seen.committed == before,
              "Escape did not discard the Zhuyin conversion");
      // The comma is ㄝ on the Dachen keyboard, not Chinese punctuation.
      require(key(IBUS_comma) && key(IBUS_space) && seen.preedit == "欸" && seen.committed == before,
              "The comma did not spell ㄝ");
      require(key(IBUS_Return) && seen.committed == before + "欸", "Return did not commit 欸");
      // Vietnamese: VNI digits mark the word, drawn inline in COMMIT mode, and it never opens a list.
      invoke("PropertyActivate", g_variant_new("(su)", "Scheme/Vietnamese", PROP_STATE_CHECKED));
      require(wait_until([&] { return checked("Scheme/Vietnamese") && !checked("Scheme/Chinese"); }),
              "The scheme menu did not select Vietnamese");
      before = seen.committed;
      require(!key('6') && seen.committed == before, "An idle VNI digit was not left to the application");
      for (char c : std::string("viet65"))
        require(key(c), "A VNI key was not consumed");
      require(seen.preedit == "việt" && seen.preedit_visible && seen.preedit_mode == IBUS_ENGINE_PREEDIT_COMMIT &&
                  seen.committed == before,
              "VNI digits did not compose việt inline");
      settle_lookup();
      require(!seen.lookup_visible, "Vietnamese opened a candidate list");
      // A mark follows the word as ASCII, also with fullwidth output on, and an idle mark is the application's.
      invoke("PropertyActivate", g_variant_new("(su)", "CharacterMode", PROP_STATE_CHECKED));
      require(wait_until([&] { return seen.character_width; }), "Fullwidth output was not turned on");
      key(IBUS_comma);
      require(seen.committed == before + "việt," && !seen.preedit_visible,
              "The comma after a Vietnamese word was not committed as ASCII with it");
      require(!key(IBUS_comma) && seen.committed == before + "việt,",
              "An idle Vietnamese comma was widened or kept from the application");
      require(key('a') && seen.preedit == "a" && !key(IBUS_space) && seen.committed == before + "việt,a",
              "Space did not commit the Vietnamese word unwidened and reach the application");
      invoke("PropertyActivate", g_variant_new("(su)", "CharacterMode", PROP_STATE_UNCHECKED));
      require(wait_until([&] { return !seen.character_width; }), "Fullwidth output was not turned off");
      // Caps Lock types a capital, which starts a word rather than going to the application.
      before = seen.committed;
      require(key('A', IBUS_LOCK_MASK) && seen.preedit == "A" && seen.committed == before,
              "Caps Lock did not start a Vietnamese word with a capital");
      require(!key(IBUS_Return) && seen.committed == before + "A" && !seen.preedit_visible,
              "Return did not commit the Vietnamese word and reach the application");
      // Leaving the field hands the word to the client in COMMIT mode, so the host commits nothing of its own and the next field starts empty.
      before = seen.committed;
      require(key('v') && key('i') && seen.preedit == "vi" && seen.preedit_mode == IBUS_ENGINE_PREEDIT_COMMIT,
              "Vietnamese word for the focus change");
      invoke("FocusOut");
      require(wait_until([&] { return !seen.preedit_visible; }) && seen.committed == before,
              "Focus out did not leave the Vietnamese word to IBus");
      invoke("FocusIn");
      require(key('a') && seen.preedit == "a" && seen.committed == before,
              "The Vietnamese word survived the focus change");
      invoke("Reset");
      // 藏文：威利原文在 COMMIT 模式下内嵌显示为转换后的藏文，从不打开列表。空格带音节点上屏、斜杠带垂符上屏，两者都被吞掉；回车只上屏藏文，同样被吞掉。
      require(offered("Scheme/Tibetan"), "The scheme menu did not offer Tibetan");
      invoke("PropertyActivate", g_variant_new("(su)", "Scheme/Tibetan", PROP_STATE_CHECKED));
      require(wait_until([&] { return checked("Scheme/Tibetan") && !checked("Scheme/Vietnamese") &&
                                      !checked("Scheme/Chinese"); }),
              "The scheme menu did not select Tibetan");
      before = seen.committed;
      require(!key('1') && seen.committed == before, "An idle digit was not left to the application in Tibetan");
      for (char c : std::string("bkra"))
        require(key(c), "A Wylie letter was not consumed");
      require(seen.preedit == "བཀྲ" && seen.preedit_visible && seen.preedit_mode == IBUS_ENGINE_PREEDIT_COMMIT &&
                  seen.committed == before,
              "Wylie did not compose བཀྲ inline");
      settle_lookup();
      require(!seen.lookup_visible, "Tibetan opened a candidate list");
      require(key(IBUS_space) && seen.committed == before + "བཀྲ་" && !seen.preedit_visible,
              "Space did not commit the Tibetan syllable with a tsheg and keep the key");
      for (char c : std::string("shis"))
        require(key(c), "A Wylie letter was not consumed");
      require(key(IBUS_slash) && seen.committed == before + "བཀྲ་ཤིས།" && !seen.preedit_visible,
              "The slash did not commit the Tibetan syllable with a shad");
      require(key(IBUS_slash) && seen.committed == before + "བཀྲ་ཤིས།།", "An idle slash did not write a shad");
      // 撇号在空闲时也是拼写（achung 开头的音节），加号是叠写；带 Shift 或 CapsLock 的大写字母是另一个字母，不交给应用。
      before = seen.committed;
      require(key(IBUS_apostrophe) && key('o') && key('d') && seen.preedit == "འོད" && seen.committed == before,
              "An apostrophe did not start an achung syllable");
      require(key(IBUS_Return) && seen.committed == before + "འོད" && !seen.preedit_visible,
              "Return did not commit the Tibetan syllable without a tsheg and keep the key");
      before = seen.committed;
      require(key('p') && key('a') && key('d') && key(IBUS_plus, IBUS_SHIFT_MASK) && key('m') && key('a') &&
                  seen.preedit == "པདྨ" && seen.committed == before,
              "The plus did not stack the Wylie letters");
      require(key(IBUS_Return) && seen.committed == before + "པདྨ", "Return did not commit the stacked syllable");
      before = seen.committed;
      require(key('T', IBUS_SHIFT_MASK) && key('a') && seen.preedit == "ཊ" && seen.committed == before,
              "Shift did not type the uppercase Wylie letter");
      require(key(IBUS_Return) && seen.committed == before + "ཊ", "Return did not commit the retroflex letter");
      before = seen.committed;
      require(key('D', IBUS_LOCK_MASK) && key('a', IBUS_LOCK_MASK) && seen.preedit == "ཌ" && seen.committed == before,
              "Caps Lock did not start a Tibetan syllable with the uppercase Wylie letter");
      require(key(IBUS_Return) && seen.committed == before + "ཌ", "Return did not commit the Caps Lock syllable");
      // 第一次 Esc 把显示退回威利原文，Backspace 删一个原文按键，第二次 Esc 丢弃组字。
      before = seen.committed;
      require(key('k') && key('a') && seen.preedit == "ཀ" && key(IBUS_Escape) && seen.preedit == "ka" &&
                  seen.committed == before,
              "Escape did not restore the raw Wylie");
      require(key(IBUS_Escape) && !seen.preedit_visible && seen.committed == before,
              "A second Escape did not discard the Tibetan composition");
      require(key('k') && key('a') && key(IBUS_BackSpace) && seen.preedit == "ཀ" && seen.committed == before,
              "Backspace did not take back one Wylie key");
      require(key(IBUS_Escape) && key(IBUS_Escape) && !seen.preedit_visible, "The Tibetan composition was not discarded");
      // 其他标点跟在藏文后面写成 ASCII，全角输出打开时也一样；空闲的标点和空格都交给应用，不变全角。
      invoke("PropertyActivate", g_variant_new("(su)", "CharacterMode", PROP_STATE_CHECKED));
      require(wait_until([&] { return seen.character_width; }), "Fullwidth output was not turned on");
      before = seen.committed;
      require(key('k') && key('a') && seen.preedit == "ཀ", "Wylie did not compose before the comma");
      key(IBUS_comma);
      require(seen.committed == before + "ཀ," && !seen.preedit_visible,
              "The comma after a Tibetan syllable was not committed as ASCII with it");
      require(!key(IBUS_comma) && !key(IBUS_space) && seen.committed == before + "ཀ,",
              "An idle Tibetan comma or space was widened or kept from the application");
      invoke("PropertyActivate", g_variant_new("(su)", "CharacterMode", PROP_STATE_UNCHECKED));
      require(wait_until([&] { return !seen.character_width; }), "Fullwidth output was not turned off");
      // 导航键先把藏文按显示写出去（不带音节点），再交给应用。
      before = seen.committed;
      require(key('k') && key('a') && !key(IBUS_Left) && seen.committed == before + "ཀ" && !seen.preedit_visible,
              "Left did not write the Tibetan syllable out without a tsheg and reach the application");
      // 离开输入框时组字以 COMMIT 模式交给客户端，宿主自己不上屏，下一个输入框从空开始。
      before = seen.committed;
      require(key('k') && key('a') && seen.preedit == "ཀ" && seen.preedit_mode == IBUS_ENGINE_PREEDIT_COMMIT,
              "Tibetan syllable for the focus change");
      invoke("FocusOut");
      require(wait_until([&] { return !seen.preedit_visible; }) && seen.committed == before,
              "Focus out did not leave the Tibetan syllable to IBus");
      invoke("FocusIn");
      require(key('g') && key('a') && seen.preedit == "ག" && seen.committed == before,
              "The Tibetan syllable survived the focus change");
      invoke("Reset");
      // 笔画：装好 msime-stroke.db 并重新读取选项后出现在菜单里，并从菜单选中，这样能发现 PropertyActivate 白名单或 id 映射漏掉的 Scheme/Stroke 一项。
      const auto stroke_fixture =
          std::string("python3 '") + MSIME_STROKE_DICTIONARY_FIXTURE + "' '" + dictionaries.string() + "'";
      require(std::system(stroke_fixture.c_str()) == 0, "Stroke dictionary fixture was not written");
      languages["preferences"]["scheme"] = "quanpin";
      // The shared fixture pages two candidates at a time; the stroke lists below are read as one page.
      languages["preferences"]["candidate_page_size"] = 5;
      restart();
      require(offered("Scheme/Stroke") && offered("Scheme/Zhuyin") && !checked("Scheme/Stroke") &&
                  checked("Scheme/Quanpin"),
              "The scheme menu did not offer Stroke with its dictionary installed");
      invoke("PropertyActivate", g_variant_new("(su)", "Scheme/Stroke", PROP_STATE_CHECKED));
      require(wait_until([&] { return checked("Scheme/Stroke") && checked("Scheme/Chinese"); }),
              "The scheme menu did not select Stroke");
      // 空闲时只有五个笔画字母开始组合：通配符 x 和其他字母都交给应用。
      before = seen.committed;
      require(!key('x') && !seen.preedit_visible && !key('a') && !seen.preedit_visible && seen.committed == before,
              "An idle Stroke wildcard or other letter was not left to the application");
      // 原样预编辑样式画出 Engine 放在 `reading` 里的笔画字形，editing_text 仍是 ASCII 字母，所以原样样式的可打印 ASCII 检查不会拒绝它。
      require(key('h') && seen.preedit_visible && seen.preedit == "一" && seen.lookup_visible &&
                  !seen.candidates.empty() && seen.candidates[0].rfind("一", 0) == 0,
              "h did not compose the stroke 一");
      require(key('s') && seen.preedit == "一丨" && seen.candidates.size() >= 3 &&
                  seen.candidates[0].rfind("十", 0) == 0 && seen.candidates[1].rfind("木", 0) == 0 &&
                  seen.candidates[2].rfind("古", 0) == 0,
              "h s did not list 十 exactly and then its completions");
      // 组字中其他字母被吞掉，组合不变。
      require(key('q') && seen.preedit == "一丨" && seen.committed == before,
              "A non-stroke letter changed the Stroke composition");
      require(key(IBUS_space) && seen.committed == before + "十" && !seen.preedit_visible,
              "Space did not commit the highlighted Stroke candidate");
      // 组字中 x 是通配符：h x 先列出两笔的码，再列更长的。
      before = seen.committed;
      require(key('h') && key('x') && seen.preedit == "一＊" && seen.candidates.size() >= 2 &&
                  seen.candidates[0].rfind("十", 0) == 0 && seen.candidates[1].rfind("二", 0) == 0,
              "The Stroke wildcard did not match any one stroke");
      require(key('2') && seen.committed == before + "二" && !seen.preedit_visible,
              "A digit did not pick the Stroke candidate");
      // Backspace 删掉最后一笔，回车写出键入的字母，Esc 清空。
      before = seen.committed;
      require(key('h') && key('s') && key(IBUS_BackSpace) && seen.preedit == "一" && seen.committed == before,
              "Backspace did not remove the last stroke");
      require(key('s') && key(IBUS_Return) && seen.committed == before + "hs" && !seen.preedit_visible,
              "Return did not commit the typed stroke letters");
      before = seen.committed;
      require(key('p') && key('n') && seen.preedit == "丿丶" && key(IBUS_Escape) && !seen.preedit_visible &&
                  seen.committed == before,
              "Escape did not clear the Stroke composition");
      invoke("Reset");
    }
    finish();
    std::cout << "IBus D-Bus shared-runtime acceptance passed\n";
  } catch (const std::exception &error) {
    std::cerr << error.what() << '\n';
    return 1;
  }
}
