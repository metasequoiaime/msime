#include "../../../common/ToggleHotkeyChord.h"
#include "../input/ToggleHotkeyChord.h"
#include "../../../shared/contracts/windows_ipc.h"
#include "../../compat/WindowsDpi.h"
#include "../../../common/HostApiString.h"
#include "../../../common/ChineseTextConversion.h"
#include "AuxListener.h"
#include "VoiceTheme.h"
#include "CandidateAppearance.h"
#include "CandidateCanvasImages.h"
#include "CandidateSkin.h"
#include "CandidateThemeSettings.h"
#include "SkinResourceRevision.h"
#include "SkinTypingStatistics.h"
#include "DesktopCandidates.h"
#include "CandidateWindowStyleSettings.h"
#include "ClipboardHistory.h"
#include "CloudClipboardAutoSync.h"
#include "ComponentFailure.h"
#include "DiagnosticListener.h"
#include "DedicatedEnglishMailbox.h"
#include "EditPolicy.h"
#include "DiagnosticLog.h"
#include "FloatingToolbarVisibilityPolicy.h"
#include "FirstRun.h"
#include "FloatingToolbarWindow.h"
#include "FloatingToolbarPosition.h"
#include "ToolbarTooltips.h"
#include "SystemPanels.h"
#include "FocusedSession.h"
#include "ClientAgent.h"
#include "InputSchemeTraits.h"
#include "../common/CharacterSetOutputPolicy.h"
#include "../common/PreservedEnglishPunctuation.h"
#include "../common/SelectionWordRequest.h"
#include "FullscreenForeground.h"
#include "HostApiDiagnosticLine.h"
#include "HelpcodeRoot.h"
#include "SoundPackRoot.h"
#include "PluginPackRoot.h"
#include "RerankModelRoot.h"
#include "MaintenanceHotkey.h"
#include "NativeTextInput.h"
#include "ModeAuthority.h"
#include "AppInputModeRules.h"
#include "InputModeHudWindow.h"
#include "InputModeHudTarget.h"
#include "InputStateHudFeedback.h"
#include "TypingEffectOverlay.h"
#include "TypingFeedbackPreference.h"
#include "ShuangpinKeymapWindow.h"
#include "ProcessImageName.h"
#include "ModeMailbox.h"
#include "PreviewConfig.h"
#include "PreviewDispatcher.h"
#include "ProcessPriority.h"
#include "ProductionDispatcher.h"
#include "ProductionPipeNames.h"
#include "ProviderToken.h"
#include "SecureFieldProbe.h"
#include "ServerLaunch.h"
#include "ShellLauncher.h"
#include "StateRootLease.h"
#include "SystemAudioMuter.h"
#include "ToolbarModeCommand.h"
#include "TrayMenuDispatch.h"
#include "TrayMenuWindow.h"
#include "UpdateNotifier.h"
#include "../../common/UpdateRecordDirectory.h"
#include "../../../common/VocabularyDueMenu.h"
#include "../../../common/ReadAloudText.h"
#include "DictionarySyncSchedule.h"
#include "AccountDictionarySyncWorker.h"
#include "DictionarySyncWorker.h"
#include "SettingsSyncWorker.h"
#include "../../common/DictionarySyncDirectory.h"
#include "VoiceControllerListener.h"
#include "VoiceHotkey.h"
#include "VoiceInputSession.h"
#include "VoiceSessionPolicy.h"
#include "SystemSpeech.h"
#include "WatchdogPolicy.h"
#include "Telemetry.h"
#include "TelemetryConsent.h"
#include "RevisionFence.h"
#include "TsfConfigDeliveryTracker.h"
#include "WindowsServer.h"
#include "ipc_negotiation.h"
#include <windows.h>
#include <iostream>
#include <map>
#include <memory>
#include <mutex>
#include <set>
#include <unordered_map>
#include <cstdlib>
#include <exception>
#include <thread>
#include <curl/curl.h>
#ifdef _WIN32
#include "StateDirectory.h"
#endif

namespace {
constexpr std::size_t kMaxConfigBytes = 16 * 1024;
// Win7 包的设置是系统原生窗口，见 ShellSurfaces.h 的 shell_executable_names。
#if defined(MSIME_WINDOWS7_CLIENT) && MSIME_WINDOWS7_CLIENT
constexpr bool windows7_client = true;
#else
constexpr bool windows7_client = false;
#endif

// The desktop shell is packaged beside this Server; a development build points
// at another copy with the same variable the Linux host reads.
std::filesystem::path executable_directory() {
  std::vector<wchar_t> path(32768);
  const DWORD length =
      GetModuleFileNameW(nullptr, path.data(), static_cast<DWORD>(path.size()));
  if (!length || length == path.size())
    return {};
  return std::filesystem::path(std::wstring(path.data(), length)).parent_path();
}
std::wstring voice_audio_path(const msime::windows::PreviewConfig &config,
                              const wchar_t *filename) {
  const auto executable = executable_directory();
  const std::array<std::filesystem::path, 5> candidates = {
      config.state_root / "audios" / filename,
      config.resources / "audios" / filename,
      config.resources / "assets" / "audios" / filename,
      executable / "assets" / "audios" / filename,
      executable.parent_path() / "share" / "msime" / "audios" / filename};
  std::error_code error;
  for (const auto &candidate : candidates)
    if (std::filesystem::is_regular_file(candidate, error))
      return candidate.wstring();
  return {};
}
std::wstring configured_shell_command() {
  std::vector<wchar_t> value(32768);
  const DWORD length = GetEnvironmentVariableW(
      L"MSIME_CLIENT_SETTINGS_COMMAND", value.data(),
      static_cast<DWORD>(value.size()));
  return length && length < value.size() ? std::wstring(value.data(), length)
                                         : std::wstring{};
}
// Resolve the global theme for one surface through the shared layer. Appearance is not worth failing a running Server over, so a refused request or an unreadable answer draws the native tokens.
msime::windows::CandidateThemeResolution
resolve_theme(const nlohmann::json &request) {
  try {
    const auto body = request.dump();
    auto owned = msime::host_api::own_string(
        msime_client_resolve_theme(
            reinterpret_cast<const uint8_t *>(body.data()), body.size()));
    if (!owned)
      return {};
    const auto document = nlohmann::json::parse(owned.get(), nullptr, false);
    if (document.is_discarded() || !document.is_object() ||
        !document.value("ok", false) || !document.contains("value"))
      return {};
    if (auto theme =
            msime::windows::candidate_theme_resolution(document.at("value")))
      return *theme;
  } catch (const std::exception &) {
  }
  return {};
}
// The global theme picker's ids and titles. The catalog is built into the shared layer and cannot change while the Server runs, so it is read once; an unreadable answer leaves the tray's 主题 row without a title.
nlohmann::json theme_catalog() {
  try {
    auto owned = msime::host_api::own_string(msime_client_theme_catalog());
    if (owned)
      return nlohmann::json::parse(owned.get(), nullptr, false);
  } catch (const std::exception &) {
  }
  return nlohmann::json();
}
// 今日待复习的张数（msime_client_vocabulary_due_count），读不出来时是 -1。目录与设置窗口、共享应用的背单词页相同：状态目录、Server 所在的目录（内置词书装在它的 wordbooks 下）和状态目录下的插件目录。托盘卡片打开时调一次，读进度文档和选中的一本书，不在按键路径上。
int32_t vocabulary_due_count(const std::filesystem::path &state_root,
                             const std::filesystem::path &resources) {
  const auto day = msime::vocabulary_due::local_day(std::time(nullptr));
  if (day.empty() || state_root.empty() || resources.empty())
    return -1;
  try {
    const auto request = nlohmann::json{
        {"directory", state_root.u8string()},
        {"resources", resources.u8string()},
        {"plugins", (state_root / L"plugins").u8string()},
        {"day", day}}.dump();
    return msime_client_vocabulary_due_count(
        reinterpret_cast<const uint8_t *>(request.data()), request.size());
  } catch (...) {
    // 路径转不成 UTF-8：当作读不出来，这一行不列出。
    return -1;
  }
}
// The artwork and minimum width of the package a resolved theme draws. The theme names the package only when it is drawn in this layout and mode, so there is no gate here.
msime::windows::CandidateSkinAssets
resolve_skin_assets(const std::filesystem::path &root, const std::string &id) {
  if (root.empty() || id.empty())
    return {};
  try {
    const auto directory = root.u8string();
    auto owned = msime::host_api::own_string(
        msime_client_skin_catalog(
            reinterpret_cast<const uint8_t *>(directory.data()),
            directory.size()));
    if (owned) {
      const auto catalog = nlohmann::json::parse(owned.get(), nullptr, false);
      if (!catalog.is_discarded() && catalog.value("ok", false))
        return msime::windows::candidate_skin_assets(catalog.at("value"), id,
                                                     root);
    }
  } catch (const std::exception &) {
  }
  return {};
}
std::atomic<bool> stopping{false};
std::atomic<bool> restart_requested{false};
// Set by the maintenance stop shortcut. The Watchdog reads any other exit as a crash and starts the Server again, so a user's stop has to leave with stop_exit_code, as the reference's window hook does.
std::atomic<bool> stop_requested{false};
BOOL WINAPI console_control(DWORD event) {
  if (event != CTRL_C_EVENT && event != CTRL_BREAK_EVENT)
    return FALSE;
  stopping.store(true);
  return TRUE;
}
struct ConsoleControl {
  ConsoleControl() {
    if (!SetConsoleCtrlHandler(console_control, TRUE))
      throw std::runtime_error("Console control unavailable");
  }
  ~ConsoleControl() { SetConsoleCtrlHandler(console_control, FALSE); }
};
// The Server is a windows-subsystem program, so a managed launch (Watchdog or TSF DLL) never opens a console window. A preview or --help run from a terminal attaches to that terminal instead, so its status lines and Ctrl+C still work there. A managed launch never attaches: the TSF DLL starts the Server from inside whatever application has focus, and that may itself be a console program whose window must not receive our output.
void attach_launching_console(const msime::windows::ServerLaunch &launch) {
  if (launch.kind == msime::windows::ServerLaunchKind::Managed ||
      !AttachConsole(ATTACH_PARENT_PROCESS))
    return;
  FILE *stream = nullptr;
  freopen_s(&stream, "CONOUT$", "w", stdout);
  freopen_s(&stream, "CONOUT$", "w", stderr);
  std::cout.clear();
  std::cerr.clear();
}
bool contains(const std::filesystem::path &parent,
              const std::filesystem::path &child) {
  auto p = parent.begin(), c = child.begin();
  for (; p != parent.end(); ++p, ++c)
    if (c == child.end() || CompareStringOrdinal(p->c_str(), -1, c->c_str(), -1,
                                                 TRUE) != CSTR_EQUAL)
      return false;
  return true;
}
std::filesystem::path production_state_directory() {
#ifdef _WIN32
  return msime::windows::resolve_state_directory();
#else
  return {};
#endif
}
// The anonymous account's secret and tokens belong to the Windows user running this Server, so they live in that user's %LOCALAPPDATA%\<本版本的用户目录>\account（full 是 %LOCALAPPDATA%\MSIME\account，版本表 platforms.windows.user_data_directory）。The state root is no place for them: an installed Server's is the installer's DataDir, one directory for the whole machine that every user may modify. 每个版本各自登录，退出一个版本的账号不会删掉另一个版本的令牌。
std::filesystem::path anonymous_account_directory() {
#ifdef _WIN32
  PWSTR local = nullptr;
  if (FAILED(SHGetKnownFolderPath(FOLDERID_LocalAppData, 0, nullptr, &local))) {
    CoTaskMemFree(local);
    return {};
  }
  const auto directory = std::filesystem::path(local) / MSIME_EDITION_USER_DATA_DIRECTORY / L"account";
  CoTaskMemFree(local);
  return directory;
#else
  return {};
#endif
}
// 本机自报的 User-Agent（#8201 的 P11）：Rust 拼出，注册匿名账号时带上，服务端「我的设备」据此显示 windows、版本号和设备。拼不出时为空，注册照旧不带它。
std::string windows_client_agent() {
  const auto device = msime::windows::windows_device_model();
  const auto system = msime::windows::windows_system_description();
  const auto request =
      nlohmann::json{{"platform", "windows"},
                     {"version", MSIME_WINDOWS_VERSION},
                     {"device", device.empty() ? nlohmann::json(nullptr) : nlohmann::json(device)},
                     {"system", system.empty() ? nlohmann::json(nullptr) : nlohmann::json(system)},
                     {"edition", MSIME_EDITION_ID}}
          .dump(-1, ' ', false, nlohmann::json::error_handler_t::replace);
  const auto raw = msime::host_api::own_string(msime_client_client_agent(
      reinterpret_cast<const uint8_t *>(request.data()), request.size()));
  if (!raw)
    return {};
  const auto document = nlohmann::json::parse(raw.get(), nullptr, false);
  if (!document.is_object() || !document.value("ok", false) || !document.contains("value") ||
      !document.at("value").is_string())
    return {};
  return document.at("value").get<std::string>();
}
// 使用统计的目录：msime::telemetry::default_directory() 是 %LOCALAPPDATA%\MSIME，本版本换成同级的用户目录（版本表 platforms.windows.user_data_directory），各版本的安装 id 和事件队列互不相干。full 的目录名就是 MSIME，结果与 default_directory() 相同。
std::filesystem::path edition_telemetry_directory() {
  const auto shared = msime::telemetry::default_directory();
  if (shared.empty())
    return {};
  return shared.parent_path() / MSIME_EDITION_USER_DATA_DIRECTORY;
}
std::string read_document(const std::filesystem::path &path) {
  const auto document = msime::windows::read_private_file(path, kMaxConfigBytes);
  if (!document)
    throw std::runtime_error("Configuration unavailable");
  return *document;
}
void write_document_atomic(const std::filesystem::path &path, const std::string &document) {
  if (document.size() > kMaxConfigBytes)
    throw std::runtime_error("Configuration document oversized");
#ifdef _WIN32
  msime::windows::reject_reparse_ancestors(path.parent_path());
#endif
  wchar_t temporary_name[MAX_PATH] = {};
  if (!GetTempFileNameW(path.parent_path().c_str(), L"msi", 0, temporary_name))
    throw std::runtime_error("Configuration temporary file unavailable");
  const std::filesystem::path temporary(temporary_name);
  HANDLE handle = CreateFileW(temporary.c_str(), GENERIC_WRITE, 0, nullptr,
                              OPEN_EXISTING,
                              FILE_ATTRIBUTE_NORMAL | FILE_FLAG_OPEN_REPARSE_POINT,
                              nullptr);
  if (handle == INVALID_HANDLE_VALUE || !msime::windows::handle_is_trusted_file(handle)) {
    if (handle != INVALID_HANDLE_VALUE)
      CloseHandle(handle);
    (void)msime::windows::remove_private_file(temporary);
    throw std::runtime_error("Configuration temporary file unavailable");
  }
  DWORD written = 0;
  const bool complete = document.size() <= MAXDWORD &&
                        WriteFile(handle, document.data(),
                                  static_cast<DWORD>(document.size()), &written,
                                  nullptr) &&
                        written == static_cast<DWORD>(document.size()) &&
                        FlushFileBuffers(handle);
  CloseHandle(handle);
  if (!complete) {
    (void)msime::windows::remove_private_file(temporary);
    throw std::runtime_error("Configuration write failed");
  }
  if (!MoveFileExW(temporary.c_str(), path.c_str(),
                   MOVEFILE_REPLACE_EXISTING | MOVEFILE_WRITE_THROUGH)) {
    (void)msime::windows::remove_private_file(temporary);
    throw std::runtime_error("Configuration replace failed");
  }
}
// 原生工具栏和 TSF 快捷键共用带修订号的偏好存储和单次工作线程，界面和输入队列不等存储锁。
bool persist_character_set_output(const std::filesystem::path &directory,
                                  std::atomic<bool> &state,
                                  const std::string &scheme,
                                  std::optional<bool> desired = std::nullopt,
                                  std::optional<bool> *changed = nullptr) {
  if (changed) changed->reset();
  try {
    const auto root = directory.u8string();
    auto loaded = msime::host_api::own_string(
        msime_client_load_preferences(
            reinterpret_cast<const uint8_t *>(root.data()), root.size()));
    if (!loaded)
      return false;
    const auto response = nlohmann::json::parse(loaded.get());
    if (!response.value("ok", false) || !response.at("value").is_object())
      return false;
    auto snapshot = response.at("value");
    const auto revision = snapshot.at("revision").get<uint64_t>();
    auto &preferences = snapshot.at("preferences");
    const bool enabled = msime::windows::character_set::is_traditional(
        scheme, preferences.value("traditional_chinese_output", false),
        preferences.value("cantonese_simplified_output", false));
    const bool next = desired.value_or(!enabled);
    if (next == enabled) {
      state.store(next, std::memory_order_release);
      return true;
    }
    preferences[msime::windows::character_set::preference_key(scheme)] =
        msime::windows::character_set::stored_value(scheme, next);
    const auto serialized = snapshot.dump();
    auto saved = msime::host_api::own_string(
        msime_client_save_preferences(
            reinterpret_cast<const uint8_t *>(root.data()), root.size(),
            revision,
            reinterpret_cast<const uint8_t *>(serialized.data()),
            serialized.size()));
    if (!saved)
      return false;
    const auto saved_response = nlohmann::json::parse(saved.get());
    if (!saved_response.value("ok", false) ||
        !saved_response.at("value").is_object())
      return false;
    state.store(next, std::memory_order_release);
    if (changed) *changed = next;
    return true;
  } catch (...) {
    return false;
  }
}

// 工具栏和托盘只显示当前方案真正会用到的字形状态；日语、韩语、越南语和藏文沿用原来的隐藏规则。
bool displayed_character_set_output(const nlohmann::json &preferences,
                                    const std::string &scheme) {
  if (msime::windows::character_set::is_cantonese(scheme))
    return msime::windows::character_set::is_traditional(
        scheme, preferences.value("traditional_chinese_output", false),
        preferences.value("cantonese_simplified_output", false));
  return preferences.value("traditional_chinese_output", false) &&
         msime::windows::scheme::ScriptConversionApplies(
             msime::windows::scheme::scheme_from_name(scheme));
}
// 把安装器「联网功能」页的选择写进刚准备好的共享偏好（Linux 的 msime-linux-prepare 做同样的事）。失败时保持共享默认值，也就是关闭，不阻止输入法启动。
void record_installer_cloud_choice(const std::filesystem::path &directory, bool enabled) {
  try {
    const auto root = directory.u8string();
    auto loaded = msime::host_api::own_string(
        msime_client_load_preferences(
            reinterpret_cast<const uint8_t *>(root.data()), root.size()));
    if (!loaded)
      return;
    const auto response = nlohmann::json::parse(loaded.get());
    if (!response.value("ok", false) || !response.at("value").is_object())
      return;
    auto snapshot = response.at("value");
    const auto revision = snapshot.at("revision").get<uint64_t>();
    snapshot.at("preferences")["cloud_candidates"] = enabled;
    const auto serialized = snapshot.dump();
    auto saved = msime::host_api::own_string(
        msime_client_save_preferences(
            reinterpret_cast<const uint8_t *>(root.data()), root.size(),
            revision,
            reinterpret_cast<const uint8_t *>(serialized.data()),
            serialized.size()));
  } catch (...) {
  }
}
// Read the stored preferences block, or nothing if it cannot be read. The
// shipped card has usable built-in defaults, so an unreadable store degrades
// to those rather than stopping the IME from starting.
std::optional<nlohmann::json>
load_preference_block(const std::filesystem::path &directory) {
  try {
    const auto root = directory.u8string();
    auto loaded = msime::host_api::own_string(
        msime_client_load_preferences(
            reinterpret_cast<const uint8_t *>(root.data()), root.size()));
    if (!loaded)
      return std::nullopt;
    const auto response = nlohmann::json::parse(loaded.get());
    if (!response.value("ok", false) || !response.at("value").is_object())
      return std::nullopt;
    const auto &snapshot = response.at("value");
    if (!snapshot.contains("preferences") ||
        !snapshot.at("preferences").is_object())
      return std::nullopt;
    return snapshot.at("preferences");
  } catch (...) {
    return std::nullopt;
  }
}
// "system" follows Windows. Absent or unreadable, keep the shipped dark card
// rather than guessing light and flashing a white panel over a dark desktop.
bool system_prefers_dark() {
  DWORD light = 0;
  DWORD size = sizeof(light);
  if (RegGetValueW(HKEY_CURRENT_USER,
                   L"Software\\Microsoft\\Windows\\CurrentVersion\\Themes\\"
                   L"Personalize",
                   L"AppsUseLightTheme", RRF_RT_REG_DWORD, nullptr, &light,
                   &size) != ERROR_SUCCESS)
    return true;
  return light == 0;
}
// Flip a stored boolean through the same revisioned store the settings shell
// uses. The tray rows used to change only an in-process flag, so the choice was
// forgotten on every Server restart and disagreed with the settings page.
bool toggle_stored_flag(const std::filesystem::path &directory,
                        const char *section, const char *field, bool fallback,
                        bool &result) {
  try {
    const auto root = directory.u8string();
    auto loaded = msime::host_api::own_string(
        msime_client_load_preferences(
            reinterpret_cast<const uint8_t *>(root.data()), root.size()));
    if (!loaded)
      return false;
    const auto response = nlohmann::json::parse(loaded.get());
    if (!response.value("ok", false) || !response.at("value").is_object())
      return false;
    auto snapshot = response.at("value");
    const auto revision = snapshot.at("revision").get<uint64_t>();
    auto &preferences = snapshot.at("preferences");
    bool current = fallback;
    if (section) {
      if (!preferences.contains(section) || !preferences.at(section).is_object())
        preferences[section] = nlohmann::json::object();
      current = preferences.at(section).value(field, fallback);
      preferences[section][field] = !current;
    } else {
      current = preferences.value(field, fallback);
      preferences[field] = !current;
    }
    const auto serialized = snapshot.dump();
    auto saved = msime::host_api::own_string(
        msime_client_save_preferences(
            reinterpret_cast<const uint8_t *>(root.data()), root.size(),
            revision, reinterpret_cast<const uint8_t *>(serialized.data()),
            serialized.size()));
    if (!saved)
      return false;
    const auto saved_response = nlohmann::json::parse(saved.get());
    if (!saved_response.value("ok", false) ||
        !saved_response.at("value").is_object())
      return false;
    result = !current;
    return true;
  } catch (...) {
    return false;
  }
}
// 通过带版本的存储选择输入方案，并像设置页一样维护 last_chinese_scheme：中文方案（包括粤拼、注音和笔画）也是日文、韩文、越南文和藏文切回时回到的方案，选择这些语言之一时记住被替换的中文方案。在它们之间切换保留记住的方案，因为它们都不是存储会接受的中文方案。
bool store_input_scheme(const std::filesystem::path &directory,
                        const std::string &scheme, bool &changed) {
  changed = false;
  try {
    const auto root = directory.u8string();
    auto loaded = msime::host_api::own_string(
        msime_client_load_preferences(
            reinterpret_cast<const uint8_t *>(root.data()), root.size()));
    if (!loaded)
      return false;
    const auto response = nlohmann::json::parse(loaded.get());
    if (!response.value("ok", false) || !response.at("value").is_object())
      return false;
    auto snapshot = response.at("value");
    const auto revision = snapshot.at("revision").get<uint64_t>();
    auto &preferences = snapshot.at("preferences");
    const auto current =
        preferences.contains("scheme") && preferences.at("scheme").is_string()
            ? preferences.at("scheme").get<std::string>()
            : std::string("quanpin");
    if (current == scheme)
      return true;
    // 粤拼、注音和笔画是中文方案，和其他中文方案一样被记住；日文、韩文、越南文和藏文各是独立的语言（client-core 的 ChineseScheme）。
    if (msime::windows::scheme::is_chinese_scheme_name(scheme))
      preferences["last_chinese_scheme"] = scheme;
    else if (msime::windows::scheme::is_chinese_scheme_name(current))
      preferences["last_chinese_scheme"] = current;
    preferences["scheme"] = scheme;
    const auto serialized = snapshot.dump();
    auto saved = msime::host_api::own_string(
        msime_client_save_preferences(
            reinterpret_cast<const uint8_t *>(root.data()), root.size(),
            revision, reinterpret_cast<const uint8_t *>(serialized.data()),
            serialized.size()));
    if (!saved)
      return false;
    const auto saved_response = nlohmann::json::parse(saved.get());
    changed = saved_response.value("ok", false) &&
              saved_response.at("value").is_object();
    return changed;
  } catch (...) {
    return false;
  }
}
// 换方案的三种按键请求：Ctrl+Shift+J 在中文和日语之间来回，中日英循环去日语或回中文（方向由 TIP 定，见 FanyImeProtocol::TrilingualCycle）。
enum class SchemeSwitch { ToggleJapanese, CycleToJapanese, CycleToChinese };
// Ctrl+Shift+J 和中日英循环的目标从存储算出，请求只保留完成通知、发起窗口和是哪一种请求。
struct JapaneseToggleRequest {
  std::shared_ptr<std::promise<std::optional<msime::windows::PreferenceSnapshot>>> completion;
  uintptr_t foreground = reinterpret_cast<uintptr_t>(GetForegroundWindow());
  SchemeSwitch kind = SchemeSwitch::ToggleJapanese;
};
// Ctrl+Shift+J：从存储读出偏好，按 Engine 实际运行的方案算出目标和要记的 last_chinese_scheme（scheme::japanese_toggle_write），带 revision 写回，和 store_input_scheme 一样维护 last_chinese_scheme。在工作线程上运行，读和写之间别的界面写进去的新修订会让保存失败，这一次按键就不切换，不会覆盖别人的写入。成功时返回写进去的方案，不切换或失败时为空。
// 中日英循环用同一条路，只是目标按 TIP 给的方向由 scheme::trilingual_cycle_write 算出。
std::optional<std::string> toggle_japanese_scheme(
    const std::filesystem::path &directory,
    msime::windows::scheme::LanguageDictionaryPresence installed,
    SchemeSwitch kind = SchemeSwitch::ToggleJapanese) {
  try {
    const auto root = directory.u8string();
    auto loaded = msime::host_api::own_string(
        msime_client_load_preferences(
            reinterpret_cast<const uint8_t *>(root.data()), root.size()));
    if (!loaded)
      return std::nullopt;
    const auto response = nlohmann::json::parse(loaded.get());
    if (!response.value("ok", false) || !response.at("value").is_object())
      return std::nullopt;
    auto snapshot = response.at("value");
    const auto revision = snapshot.at("revision").get<uint64_t>();
    auto &preferences = snapshot.at("preferences");
    const auto stored_scheme = preferences.value("scheme", std::string("quanpin"));
    const auto last_chinese =
        preferences.value("last_chinese_scheme", std::string("quanpin"));
    const auto write =
        kind == SchemeSwitch::ToggleJapanese
            ? msime::windows::scheme::japanese_toggle_write(stored_scheme, last_chinese, installed)
            : msime::windows::scheme::trilingual_cycle_write(
                  stored_scheme, last_chinese, installed,
                  kind == SchemeSwitch::CycleToJapanese);
    if (write.scheme < 0)
      return std::nullopt;
    const std::string next(msime::windows::scheme::scheme_name(write.scheme));
    if (write.last_chinese_scheme >= 0)
      preferences["last_chinese_scheme"] = std::string(
          msime::windows::scheme::scheme_name(write.last_chinese_scheme));
    preferences["scheme"] = next;
    const auto serialized = snapshot.dump();
    auto saved = msime::host_api::own_string(
        msime_client_save_preferences(
            reinterpret_cast<const uint8_t *>(root.data()), root.size(),
            revision, reinterpret_cast<const uint8_t *>(serialized.data()),
            serialized.size()));
    if (!saved)
      return std::nullopt;
    const auto saved_response = nlohmann::json::parse(saved.get());
    if (!saved_response.value("ok", false) ||
        !saved_response.at("value").is_object())
      return std::nullopt;
    return next;
  } catch (...) {
    return std::nullopt;
  }
}
// The Cantonese, Zhuyin and Stroke dictionaries the package installed beside the resources, where host-api looks for them (language_dictionaries_beside). They arrive with a package, so one look at startup holds for the process.
msime::windows::scheme::LanguageDictionaryPresence
installed_language_dictionaries(const std::filesystem::path &resources) {
  const auto directory = resources.parent_path() / L"language-dictionaries";
  std::error_code error;
  return {std::filesystem::is_regular_file(directory / L"msime-cantonese.db", error),
          std::filesystem::is_regular_file(directory / L"msime-zhuyin.db", error),
          std::filesystem::is_regular_file(directory / L"msime-stroke.db", error)};
}
// The scheme the Engine runs for the stored preferences, which is the stored one unless it needs a dictionary that is not installed.
std::string running_scheme(
    const nlohmann::json &preferences,
    msime::windows::scheme::LanguageDictionaryPresence installed) {
  return std::string(msime::windows::scheme::scheme_name(
      msime::windows::scheme::effective_scheme(
          preferences.value("scheme", std::string("quanpin")),
          preferences.value("last_chinese_scheme", std::string("quanpin")),
          installed)));
}
// 托盘主题页选中的主题，通过带版本的存储写进 global_theme，和 macOS 输入菜单的 selectGlobalTheme: 一样只换这一项；自定义主题的底色和皮肤包留给设置页。已经是这个主题时不写。
bool store_global_theme(const std::filesystem::path &directory,
                        const std::string &theme) {
  try {
    const auto root = directory.u8string();
    auto loaded = msime::host_api::own_string(msime_client_load_preferences(
        reinterpret_cast<const uint8_t *>(root.data()), root.size()));
    if (!loaded)
      return false;
    const auto response = nlohmann::json::parse(loaded.get());
    if (!response.value("ok", false) || !response.at("value").is_object())
      return false;
    auto snapshot = response.at("value");
    const auto revision = snapshot.at("revision").get<uint64_t>();
    auto &preferences = snapshot.at("preferences");
    if (preferences.contains("global_theme") &&
        preferences.at("global_theme") == theme)
      return true;
    preferences["global_theme"] = theme;
    const auto serialized = snapshot.dump();
    auto saved = msime::host_api::own_string(msime_client_save_preferences(
        reinterpret_cast<const uint8_t *>(root.data()), root.size(), revision,
        reinterpret_cast<const uint8_t *>(serialized.data()), serialized.size()));
    if (!saved)
      return false;
    const auto saved_response = nlohmann::json::parse(saved.get());
    return saved_response.value("ok", false) &&
           saved_response.at("value").is_object();
  } catch (...) {
    return false;
  }
}
// The stored preferences the tray card shows. The preference monitor publishes them and the UI thread reads them whenever the card is built.
struct TrayMenuPreferences {
  bool translations = true;
  std::string scheme = "quanpin";
  std::string shuangpin_profile = "xiaohe";
  std::string wubi_profile = "wubi86";
  std::string language_hint;
  // 「繁体输出」旁是否写出 Ctrl + Shift + F，和「中文标点」是否被 punctuation_lock 钉住。
  bool character_set_shortcut = true;
  bool punctuation_locked = false;
};
TrayMenuPreferences tray_menu_preferences(
    const nlohmann::json &preferences,
    msime::windows::scheme::LanguageDictionaryPresence installed) {
  TrayMenuPreferences result;
  result.translations = preferences.value("candidate_translations", true);
  // The scheme that runs, so a Cantonese, Zhuyin or Stroke choice made before its dictionary was installed checks the scheme the Engine fell back to, as the macOS input menu does.
  result.scheme = running_scheme(preferences, installed);
  result.shuangpin_profile =
      preferences.value("shuangpin_profile", std::string("xiaohe"));
  result.wubi_profile = preferences.value("wubi_profile", std::string("wubi86"));
  // The same defaults the TIP reads (FanyUtils::ReadConfiguredSwitchLanguageHotkeys).
  const auto bindings =
      preferences.value("keybindings", nlohmann::json::object());
  result.language_hint = msime::windows::tray_menu_language_hint(
      bindings.value("switch_language_shift", true),
      bindings.value("switch_language_ctrl", false),
      bindings.value("switch_language_ctrl_alt_space", true));
  // 与 TIP 读的默认值相同（FanyUtils::ReadConfiguredSwitchLanguageHotkeys 和 tsf_local_config 的 punctuation_lock）。
  result.character_set_shortcut =
      bindings.value("toggle_character_set_ctrl_shift_f", true);
  const auto lock = preferences.value("punctuation_lock", std::string("follow"));
  result.punctuation_locked = lock == "chinese" || lock == "english";
  return result;
}
// HUD 和菜单共用方案名称，避免双拼、五笔的配置名在两处不一致。
msime::windows::InputStateHudText scheme_hud(const TrayMenuPreferences &preferences) {
  msime::windows::TrayMenuState state;
  state.scheme = preferences.scheme;
  state.shuangpin_profile = preferences.shuangpin_profile;
  state.wubi_profile = preferences.wubi_profile;
  for (const auto &item : msime::windows::tray_menu_scheme_items({}, state)) {
    const auto *name = msime::windows::tray_menu_scheme(item.command);
    if (!name || preferences.scheme != name) continue;
    const int count = MultiByteToWideChar(CP_UTF8, MB_ERR_INVALID_CHARS,
        item.label.data(), static_cast<int>(item.label.size()), nullptr, 0);
    if (count <= 0) break;
    std::wstring title(static_cast<size_t>(count), L'\0');
    if (MultiByteToWideChar(CP_UTF8, MB_ERR_INVALID_CHARS, item.label.data(),
        static_cast<int>(item.label.size()), title.data(), count) != count) break;
    return {title, L"输入方案：" + title};
  }
  return {};
}
// 候选右键菜单「加入生词本」：在工作线程上把候选原文、显示着的释义和读音交给共享层，返回它答的那句提示（UTF-8 转成宽字符），交不出去或存储出错时返回「无法加入生词本」。释义怎么变成卡片、提示怎么说都在 `msime_client_personal_wordbook_add`。
std::wstring add_to_personal_wordbook(const std::filesystem::path &state_root,
                                      const msime::windows::CandidateWindow::PersonalWordbookRequest &request) {
  const std::wstring failed = L"无法加入生词本";
  std::string body;
  try {
    body = nlohmann::json{{"directory", state_root.u8string()},
                          {"candidate", request.candidate},
                          {"gloss", request.gloss},
                          {"pronunciation", request.pronunciation}}
               .dump();
  } catch (const nlohmann::json::exception &) {
    return failed; // 候选或释义不是有效的 UTF-8。
  }
  auto reply = msime::host_api::own_string(msime_client_personal_wordbook_add(
      reinterpret_cast<const uint8_t *>(body.data()), body.size()));
  if (!reply)
    return failed;
  const auto envelope = nlohmann::json::parse(reply.get(), nullptr, false);
  if (!envelope.is_object() || envelope.value("ok", false) != true || !envelope.contains("value") ||
      !envelope.at("value").is_object() || !envelope.at("value").contains("notice") ||
      !envelope.at("value").at("notice").is_string())
    return failed;
  const auto notice = envelope.at("value").at("notice").get<std::string>();
  const int count = MultiByteToWideChar(CP_UTF8, MB_ERR_INVALID_CHARS, notice.data(),
                                        static_cast<int>(notice.size()), nullptr, 0);
  if (count <= 0)
    return failed;
  std::wstring text(static_cast<size_t>(count), L'\0');
  if (MultiByteToWideChar(CP_UTF8, MB_ERR_INVALID_CHARS, notice.data(),
                          static_cast<int>(notice.size()), text.data(), count) != count)
    return failed;
  return text;
}
// Map the shared preferences onto the settings the TIP keeps in its own
// globals. The TIP consumes every one of these, but nothing ever sent them, so
// they sat at their compiled defaults: turning smart or paired punctuation off
// did nothing, the Microsoft shuangpin ';' key was never enabled, and the
// inline preedit style stayed "raw" whatever the user picked.
// The token for the provider actually in use.
//
// Tokens are kept one per provider so switching provider restores the matching key instead of sending the previous provider's key to the new endpoint.
msime::windows::TsfLocalConfig tsf_local_config(
    const nlohmann::json &preferences,
    msime::windows::scheme::LanguageDictionaryPresence installed) {
  msime::windows::TsfLocalConfig config;
  // The TIP keys the scheme the Engine runs: Zhuyin chosen without msime-zhuyin.db runs a pinyin scheme, and keying it as Zhuyin would swallow the tone digits.
  const auto scheme = running_scheme(preferences, installed);
  const auto navigation =
      preferences.value("navigation", nlohmann::json::object());
  config.paging_comma_period = navigation.value("comma_period", true);
  config.preedit_style = msime::windows::tsf_preedit_style(preferences);
  // PreviewConfig spells the pass-through case "local"; the TIP spells it "raw".
  if (config.preedit_style == "local")
    config.preedit_style = "raw";
  // 回退值与 client-core 的 smart_punctuation_default 相同：智能标点、重复转中文和两种直出默认开，空格转换默认关。偏好经 msime_client_load_preferences 读出，总带着这些键（macOS、Windows 上旧文档存着的旧默认 false 已在读入时一次性改过来），回退值只在键缺失时起作用。
  config.smart_punctuation = preferences.value("smart_punctuation", true);
  config.smart_punctuation_repeat_to_chinese =
      preferences.value("smart_punctuation_repeat", true);
  config.smart_punctuation_space_convert =
      preferences.value("smart_punctuation_space_convert", false);
  config.smart_punctuation_direct_digit =
      preferences.value("smart_punctuation_direct_digit", true);
  config.smart_punctuation_direct_letter =
      preferences.value("smart_punctuation_direct_letter", true);
  config.paired_punctuation = preferences.value("paired_punctuation", true);
  // 不只看方案名：自定义方案把韵母或零声母编码放在 `;` 上时，TIP 同样要把 `;` 当输入键。
  config.microsoft_shuangpin =
      scheme == "shuangpin" && msime::windows::shuangpin_uses_semicolon_key(preferences);
  config.input_mode = msime::windows::scheme::input_mode(scheme);
  config.tsf_diagnostic_log =
      preferences.value("diagnostic_log", nlohmann::json::object())
          .value("tsf", false);
  const auto lock = preferences.value("punctuation_lock", std::string("follow"));
  config.punctuation_lock = lock == "chinese" ? 1 : lock == "english" ? 2 : 0;
  // The Engine opens V only in the pinyin schemes (`opens_local_modes`), and "/" and "@" in the pinyin schemes and Wubi (`opens_table_modes`); apply_local_mode_switches gates each switch on the common/InputSchemeTraits.h mirror that scripts/test-scheme-traits-parity.py checks. The switches are left out of the stored document while off.
  const auto local_modes =
      preferences.value("local_modes", nlohmann::json::object());
  msime::windows::apply_local_mode_switches(
      config, msime::windows::scheme::scheme_from_name(scheme),
      local_modes.value("expression", false),
      local_modes.value("command", false),
      local_modes.value("mention", false));
  // 与按键路由读同一个字段（InputState 经 preference_navigation），TIP 和 Server 对这两个键的归类才一致。
  config.second_third_candidate = msime::windows::preference_second_third_candidate(preferences);
  const auto wubi_selection = preferences.value("wubi_candidate_selection", nlohmann::json::object());
  config.wubi_candidate_selection = wubi_selection.value("enabled", false);
  const auto second = wubi_selection.value("second_key", std::string(";"));
  const auto third = wubi_selection.value("third_key", std::string("'"));
  if (second.size() == 1 && third.size() == 1) {
    config.wubi_second_key = static_cast<unsigned char>(second[0]);
    config.wubi_third_key = static_cast<unsigned char>(third[0]);
  } else {
    config.wubi_candidate_selection = false;
  }
  // 引号与方头括号样式：TIP 自己的标点表按它换字。缺键就是缺省（偏好文档不写等于缺省的值）。
  const auto string_preference = [&preferences](const char *key) {
    const auto found = preferences.find(key);
    return found != preferences.end() && found->is_string() ? found->get<std::string>() : std::string();
  };
  msime::windows::apply_punctuation_marks(config, string_preference("quote_style"),
                                          string_preference("bracket_style"),
                                          preferences.value("traditional_chinese_output", false));
  // 保留英文的键（#11890）：TIP 自己的标点表对它们出键本身。缺键是空集合。
  std::string preserved;
  const auto preserve = preferences.find("preserve_english_punctuation");
  if (preserve != preferences.end() && preserve->is_array())
    for (const auto &key : *preserve)
      if (key.is_string() && key.get_ref<const std::string &>().size() == 1)
        preserved.push_back(key.get_ref<const std::string &>()[0]);
  config.preserve_english = msime::windows::preserved_english_mask(preserved);
  // 大写锁定时使用英文标点（#11789）：缺键保持默认关。
  config.caps_lock_ascii_punctuation =
      preferences.value("caps_lock_ascii_punctuation", false);
  return config;
}

// 会话控制器停下的原因，写进停止那一行；与 ControllerFailure 一一对应。
const char *controller_failure_name(msime::windows::ControllerFailure failure) {
  using msime::windows::ControllerFailure;
  switch (failure) {
  case ControllerFailure::None:
    return "none";
  case ControllerFailure::Service:
    return "service";
  case ControllerFailure::InputQueue:
    return "input queue";
  case ControllerFailure::SessionWorkers:
    return "session workers";
  case ControllerFailure::Control:
    return "control";
  case ControllerFailure::Preferences:
    return "preferences";
  }
  return "unknown";
}

void apply_diagnostic_log(msime::windows::DiagnosticLog &log,
                          const nlohmann::json &preferences) {
  const auto switches =
      preferences.value("diagnostic_log", nlohmann::json::object());
  log.set_enabled(switches.value("server", false), switches.value("tsf", false));
}

// host-api 诊断出口写入的日志。只赋值一次，指向进程内不析构的对象，见 main 里登记出口的地方。
std::atomic<msime::windows::DiagnosticLog *> host_api_diagnostic_log{nullptr};

// 登记给 msime_client_set_diagnostic_sink 的出口：音效包、音乐包、辅助码包载入失败和音频设备打不开这类 host-api 自行恢复的失败，在 Server 开着日志时写成 "host_api: <category>"（HostApiDiagnosticLine.h），关着时丢弃，不留到以后；空指针与 macOS 的 msime_macos_diagnostic_host_line 一样整条丢弃。任何线程都可能调用，只拿日志自己的锁，不调用 msime_client 函数，不抛异常。
void write_host_api_diagnostic(const char *line) noexcept {
  auto *log = host_api_diagnostic_log.load(std::memory_order_acquire);
  if (!line || !log || !log->server_enabled())
    return;
  try {
    log->server(msime::windows::host_api_diagnostic_line(line));
  } catch (...) {
  }
}

std::string production_preview_document(const std::string &runtime_document,
                                        const std::filesystem::path &fallback) {
  const auto host = nlohmann::json::parse(runtime_document);
  if (!host.is_object() || !host.at("resources").is_string())
    throw std::invalid_argument("Invalid production host options");
  const auto state = host.value("preferences_directory", fallback.u8string());
  if (state.empty())
    throw std::invalid_argument("Production state directory unavailable");
  nlohmann::json document{
      {"format_version", 1},
      {"resources", host.at("resources")},
      {"state_root", state},
      {"pipe_namespace", "production"},
      {"preedit_style", "local"},
  };
  const auto preferences = load_preference_block(std::filesystem::u8path(state));
  if (!preferences)
    return document.dump();
  document["preedit_style"] =
      msime::windows::tsf_preedit_style(*preferences);
  document["appearance"] = msime::windows::candidate_appearance(
      std::filesystem::u8path(state), *preferences, system_prefers_dark());
  msime::windows::apply_floating_toolbar(document, *preferences);
  // Last line of defence. The field filtering above is deliberately
  // conservative, but a preference shape nobody anticipated must still not
  // cost the user their IME: if the assembled document would not load, drop
  // the appearance and start with the built-in card.
  try {
    msime::windows::PreviewConfig::parse(document.dump());
  } catch (...) {
    document.erase("appearance");
    document.erase("floating_toolbar_enabled");
    document.erase("floating_toolbar_scale");
    document.erase("floating_toolbar_font_size");
    document.erase("floating_toolbar_items");
    document["preedit_style"] = "local";
  }
  return document.dump();
}
// 本版本的 TIP 有没有活动的输入模式，用一个命名的手动重置事件告诉别的版本的 Server：有信号表示活动。名字后面接版本后缀（full 是 .full）。只有生产 Server 发布它，预览实例不碰。
constexpr wchar_t server_mode_active_event_prefix[] = L"Local\\MetasequoiaImeServer_ModeActive";
// 另一个版本的 TIP 是否有活动的输入模式：看那个版本的 Server 发布的事件。那个版本没在运行时事件不存在，按不活动处理。
bool other_edition_mode_active() {
  for (const wchar_t *suffix : {MSIME_EDITIONS_NAME_SUFFIXES}) {
    if (std::wstring_view(suffix) == MSIME_EDITION_NAME_SUFFIX)
      continue;
    const std::wstring name = std::wstring(server_mode_active_event_prefix) + suffix;
    if (HANDLE event = OpenEventW(SYNCHRONIZE, FALSE, name.c_str())) {
      const bool active = WaitForSingleObject(event, 0) == WAIT_OBJECT_0;
      CloseHandle(event);
      if (active)
        return true;
    }
  }
  return false;
}
class ProductionInstance final {
public:
  ProductionInstance() {
    handle_ = CreateMutexW(nullptr, FALSE,
                           L"Local\\MetasequoiaImeServer_SingleInstance" MSIME_EDITION_NAME_SUFFIX);
    if (!handle_)
      throw std::runtime_error("Server instance guard unavailable");
    already_running_ = GetLastError() == ERROR_ALREADY_EXISTS;
    // 建不出来时别的版本只是看不到本版本的模式，维护快捷键在没有任何版本活动时照样有人处理，所以不算启动失败。
    if (!already_running_)
      mode_active_ = CreateEventW(nullptr, TRUE, FALSE,
                                  (std::wstring(server_mode_active_event_prefix) + MSIME_EDITION_NAME_SUFFIX).c_str());
  }
  ~ProductionInstance() {
    if (mode_active_) {
      ResetEvent(mode_active_);
      CloseHandle(mode_active_);
    }
    if (handle_)
      CloseHandle(handle_);
  }
  bool already_running() const { return already_running_; }
  // 主循环每一轮发布一次本版本的模式是否活动，只在变化时改事件。
  void publish_mode_active(bool active) {
    if (!mode_active_ || active == mode_active_published_)
      return;
    mode_active_published_ = active;
    if (active)
      SetEvent(mode_active_);
    else
      ResetEvent(mode_active_);
  }
private:
  HANDLE handle_ = nullptr;
  HANDLE mode_active_ = nullptr;
  bool mode_active_published_ = false;
  bool already_running_ = false;
};
// A Server that TSF revived after a crash (--production) has no Watchdog above it, so it starts the one packaged beside it, as the reference Server does. The Watchdog adopts this running Server instead of launching a second one, holds its own single-instance mutex, and exits on its own when the TIP profile is not enabled.
void start_watchdog(const std::filesystem::path &directory) {
  const auto watchdog = directory / L"MetasequoiaImeWatchdog.exe";
  if (directory.empty() || GetFileAttributesW(watchdog.c_str()) == INVALID_FILE_ATTRIBUTES)
    return;
  std::wstring command = L"\"" + watchdog.wstring() + L"\"";
  STARTUPINFOW startup{};
  startup.cb = sizeof(startup);
  PROCESS_INFORMATION process{};
  if (CreateProcessW(watchdog.c_str(), command.data(), nullptr, nullptr, FALSE, 0,
                     nullptr, directory.c_str(), &startup, &process)) {
    CloseHandle(process.hThread);
    CloseHandle(process.hProcess);
  }
}
// 诊断日志里前台呈现方式的名字。
const char *foreground_presentation_name(
    msime::windows::ForegroundPresentation value) {
  switch (value) {
  case msime::windows::ForegroundPresentation::Fullscreen:
    return "fullscreen";
  case msime::windows::ForegroundPresentation::ExclusiveFullscreen:
    return "exclusive";
  case msime::windows::ForegroundPresentation::Windowed:
    break;
  }
  return "windowed";
}
} // namespace
int wmain(int argc, wchar_t **argv) {
  // 先析构会话和翻译 worker，再等待共享模型释放；不在 DLL 加载器锁内等待。
  struct EmbeddedTranslationShutdown {
    ~EmbeddedTranslationShutdown() { msime_client_local_translation_shutdown(); }
  } embedded_translation_shutdown;

  // 登录任务的默认 Priority 7 把 CPU 调度类和内存优先级一起压低，看门狗和它拉起的
  // Server 都继承这个状态；TSF 拉起、手工启动和以后的拉起路径也可能带进来。复位放在
  // 任何业务线程创建之前，失败只记一行，不阻止启动。
  const auto process_priority =
      msime::windows::restore_interactive_process_priority();
  msime::windows::compat::initialize_windows7_process_dpi();
  // Before any thread exists: libcurl's global init is not thread-safe, and the online workers use it.
  curl_global_init(CURL_GLOBAL_DEFAULT);
  // Crash capture only writes this session's crash record to disk, and only once telemetry::begin armed it with the user's consent; the next start reports it.
  std::set_terminate([] {
    msime::telemetry::record_terminate();
    std::abort();
  });
  msime::telemetry::install_crash_handlers();
  using namespace msime::windows;
  const auto launch = parse_server_arguments(argc, argv);
  attach_launching_console(launch);
  if (launch.kind == ServerLaunchKind::Help) {
    std::cout << "MSIME Server: --config <absolute-json-path>\n"
                 "Managed launches use the installed TSF pipe names; preview "
                 "launches use names from the config. Ctrl+C stops.\n"
                 "Unsupported routes (including unobserved Enter) disconnect.\n";
    return 0;
  }
  const bool production = launch.kind == ServerLaunchKind::Managed;
  if (launch.kind == ServerLaunchKind::Invalid)
    return 2;
  // 只报告固定阶段，不把可能带路径、账号或凭据的异常内容写到日志。
  const char* startup_stage = "configuration";
  try {
    const auto default_state = production_state_directory();
    std::unique_ptr<ProductionInstance> instance;
    bool prepared_now = false;
    if (production) {
      instance = std::make_unique<ProductionInstance>();
      if (instance->already_running())
        return 0;
      if (!launch.supervised)
        start_watchdog(executable_directory());
      // 首次准备失败需要可见的重试入口，不能让无控制台启动只留下标准错误。
      for (;;) {
        try {
          prepared_now = prepare_first_run(executable_directory(), default_state,
                           [](const std::string &request) {
            auto response = msime::host_api::own_string(
                msime_client_prepare_host(
                    reinterpret_cast<const uint8_t *>(request.data()), request.size()));
            if (!response)
              throw std::runtime_error("Host preparation failed");
            return std::string(response.get());
          });
          break;
        } catch (...) {
          if (MessageBoxW(nullptr, L"运行资源未能准备完成。请确认安装文件完整、数据目录可写，然后重试。", L"水杉输入法首次准备", MB_RETRYCANCEL | MB_ICONWARNING | MB_SETFOREGROUND) != IDRETRY)
            throw;
        }
      }
      // 只在这次刚准备好状态时采用安装器的选择；已有状态属于用户，文件照样删掉。
      if (const auto cloud = take_installer_cloud_choice(default_state); prepared_now && cloud)
        record_installer_cloud_choice(default_state, *cloud);
    }
    const std::filesystem::path config_path =
        production ? default_state / L"runtime-options.json"
                    : std::filesystem::path(launch.config);
    if (!config_path.is_absolute())
      throw std::invalid_argument("Relative config path");
    auto document = read_document(config_path);
    if (production)
      document = production_preview_document(document, default_state);
    auto config = PreviewConfig::parse(document);
    config.resources = std::filesystem::canonical(config.resources);
    reject_reparse_ancestors(config.state_root);
    config.state_root = std::filesystem::weakly_canonical(config.state_root);
    if (contains(config.resources, config.state_root) ||
        contains(config.state_root, config.resources))
      throw std::invalid_argument("Resources and state must be disjoint");
    StateRootLease lease(config.state_root);
    // host-api 要求登记过的诊断出口在进程余下的时间里一直可调用，音频线程上的报告可能晚于 main 返回，所以这份日志有意分配后不析构。出口在首个会话之前登记，会话创建时报告的辅助码回退才进得了日志；开关在下面读完偏好后才打开，之前的报告照样丢弃。
    auto &diagnostic_log = *new DiagnosticLog(config.state_root / L"logs" / L"server.log");
    host_api_diagnostic_log.store(&diagnostic_log, std::memory_order_release);
    msime_client_set_diagnostic_sink(write_host_api_diagnostic);
    // 只在失败时留痕：这两项各自独立，任一失败都不影响其余启动步骤。
    if (!process_priority.cpu_ok)
      diagnostic_log.server("Failed to restore NORMAL_PRIORITY_CLASS: error " +
                            std::to_string(process_priority.cpu_error));
    if (!process_priority.memory_ok)
      diagnostic_log.server("Failed to restore MEMORY_PRIORITY_NORMAL: error " +
                            std::to_string(process_priority.memory_error));
    // 脚本插件只在 Server 里运行；TIP 和 Server 共用同一份宿主 DLL，但 TIP 从不调用它（scripts/test-script-plugin-hosts.py）。开发构建和 release 构建一样打开：授权由设置应用（platforms/windows/settings）的授权页写入，那里写明了同一用户下的其他程序能伪造授权；提权窗口（ELEVATED）里从不运行脚本（msime_client.h）。
    msime_client_scripts_enable(true);
    // Operator notices go to the terminal of a preview run and, when the server switch is on, to the diagnostic file - the only place a managed Server's notices can be read.
    const auto notice = [&diagnostic_log](const std::string &line) {
      std::cerr << line << "\n";
      diagnostic_log.server(line);
    };
    startup_stage = "console_control";
    ConsoleControl console;
    startup_stage = "host_prepare";
    auto bootstrap_document =
        nlohmann::json{{"resources", config.resources.u8string()},
                       {"state_root", config.state_root.u8string()}};
    // 不是 full 的版本把版本 id 交给宿主库：它按版本选资源锁、收窄方案，并在状态根里记下版本。full 不带这个键，请求与引入版本之前相同。
    if constexpr (!MSIME_EDITION_IS_FULL)
      bootstrap_document["edition"] = MSIME_EDITION_ID;
    // 会话用的是这里准备出的文档，runtime-options.json 却只在首次运行时写下。设置窗口、msime-mcp 和各应用里的 TIP 都照那份文件工作，升级换了词库代次后它们还在旧代次上，设置里新增的词条写进旧代次，输入法看不到（#9434）。让宿主库把这次的代次写回文件。
    if (production)
      bootstrap_document["runtime_options"] = config_path.u8string();
    const auto bootstrap = bootstrap_document.dump();
    auto response = msime::host_api::own_string(
        msime_client_prepare_host(
            reinterpret_cast<const uint8_t *>(bootstrap.data()),
            bootstrap.size()));
    if (!response)
      throw std::runtime_error("Host preparation failed");
    const auto prepared = nlohmann::json::parse(response.get());
    if (!prepared.at("ok").get<bool>())
      throw std::runtime_error("Host preparation failed");
    if (stopping.load())
      return 0;
    startup_stage = "services";
    apply_diagnostic_log(diagnostic_log, prepared.at("value").at("preferences"));
    // Usage reporting, on unless the user turned usage_reporting off: one session per Server process, kept in this Windows user's %LOCALAPPDATA%\MSIME. begin closes the previous session (session_crash only when it left a crash record) and queues today's active; it is file I/O only. Delivery runs on a thread that is never joined, so an unreachable endpoint cannot delay the Server and exiting mid-request only leaves the events queued for the next start.
    startup_stage = "telemetry";
    std::optional<msime::telemetry::ConsentObserver> reporting_observer;
    if (const auto telemetry_directory = edition_telemetry_directory(); !telemetry_directory.empty()) {
      // 持久偏好与队列绑定同一授权代次；观察不等待网络，迟到的发布回调不覆盖当前授权。
      msime::telemetry::begin({"windows", MSIME_WINDOWS_VERSION, telemetry_directory, std::nullopt, config.state_root});
      reporting_observer.emplace();
      msime::telemetry::start_flushing();
    }
    // The user's anonymous MSIME account is registered on the first run after install, as on every other platform; once anonymous-session.json exists this is a file read. It runs off the main thread for the same reason as the telemetry event, and a failure (offline, rate limited) is simply retried on the next start.
    startup_stage = "anonymous_account";
    if (const auto account = anonymous_account_directory(); production && !account.empty()) {
      // 选了「水杉账号」时候选释义用这个目录里的会话：设置应用登录的账号优先，没有登录时用这里注册的匿名账号。
      const auto utf8_directory = account.u8string();
      const std::string directory(utf8_directory.begin(), utf8_directory.end());
      const auto agent = windows_client_agent();
      msime::windows::TranslationWorker::set_account_directory(directory, agent);
      std::thread([directory, agent] {
        auto request = nlohmann::json{{"directory", directory}};
        if (!agent.empty())
          request["client_agent"] = agent;
        const auto body = request.dump(-1, ' ', false, nlohmann::json::error_handler_t::replace);
        auto result = msime::host_api::own_string(
            msime_client_ensure_anonymous_account_with_agent(
                reinterpret_cast<const uint8_t *>(body.data()), body.size()));
      }).detach();
    }
    diagnostic_log.server(std::string(production ? "Production" : "Preview") +
                          " Server starting");
    startup_stage = "preferences";
    const auto language_dictionaries =
        installed_language_dictionaries(config.resources);
    const auto &prepared_preferences = prepared.at("value").at("preferences");
    const auto prepared_scheme = running_scheme(prepared_preferences, language_dictionaries);
    auto traditional_output = std::make_shared<std::atomic<bool>>(
        displayed_character_set_output(prepared_preferences, prepared_scheme));
    auto tsf_config = std::make_shared<msime::windows::TsfLocalConfig>(
        tsf_local_config(prepared.at("value").at("preferences"),
                         language_dictionaries));
    auto tsf_config_mutex = std::make_shared<std::mutex>();
    auto tray_preferences = std::make_shared<TrayMenuPreferences>(
        tray_menu_preferences(prepared.at("value").at("preferences"),
                              language_dictionaries));
    auto tray_preferences_mutex = std::make_shared<std::mutex>();
    // Set on every publication and on each focus session, so a TIP that
    // registers later is not left holding compiled defaults. A revision is
    // used instead of a bool so an older send cannot clear a newer update.
    auto tsf_config_revision = std::make_shared<msime::windows::RevisionFence>();
    // 工具栏、托盘菜单、语音浮层一律跟随颜色模式（HostCapabilities::surface_themes_follow），不读存下的 toolbar_theme、menu_theme、voice_theme；三个原子量照旧由偏好发布更新，只是都由全局的 `theme` 算出。
    // Cross-application CN/EN authority, when the user asked for one state to
    // follow them between applications.
    auto mode_scope_global = std::make_shared<std::atomic<bool>>(
        prepared.at("value").at("preferences")
            .value("ime_mode_scope", std::string("app")) == "global");
    // 应用例外（按进程基名固定起始模式）和中英文切换提示的开关，同样随偏好发布更新。规则表只在焦点进入新的客户端时读一次，用锁保护就够了。
    auto app_mode_rules = std::make_shared<std::pair<std::mutex, AppInputModeRules>>();
    app_mode_rules->second =
        ReadAppInputModeRules(prepared.at("value").at("preferences"));
    auto input_mode_hud_enabled = std::make_shared<std::atomic<bool>>(
        prepared.at("value").at("preferences").value("input_mode_hud", true));
    // 徽标画不画 logo 单独跟着 `show_app_logo` 走，不借工具栏那份设置：工具栏尺寸越界时那份设置不发布，logo 不该跟着丢。
    auto input_mode_hud_logo = std::make_shared<std::atomic<bool>>(
        hud_show_app_logo(prepared.at("value").at("preferences")));
    // "follow" 取全局的 `theme`，它的 "system" 再交给 Windows 的应用模式。
    const auto followed_surface_theme = [&] {
      const auto &stored = prepared.at("value").at("preferences");
      return surface_theme_mode("follow", stored.value("theme", std::string("dark")));
    };
    auto menu_theme = std::make_shared<std::atomic<SurfaceThemeMode>>(followed_surface_theme());
    auto toolbar_theme = std::make_shared<std::atomic<SurfaceThemeMode>>(followed_surface_theme());
    auto voice_theme = std::make_shared<std::atomic<SurfaceThemeMode>>(followed_surface_theme());
    auto toolbar_enabled = std::make_shared<std::atomic<bool>>(
        prepared.at("value").at("preferences")
            .value("floating_toolbar", nlohmann::json::object())
            .value("enabled", true));
    // 候选窗口跟随光标, likewise published rather than read once.
    auto follow_cursor = std::make_shared<std::atomic<bool>>(
        prepared.at("value").at("preferences")
            .value("candidate_follow_cursor", true));
    // 游戏兜底锚点放客户区上部。多数游戏的聊天输入框在左下角，默认的落点就是按那里定的；
    // 输入框在画面上沿的游戏（DNF）把这一项打开，候选窗才落在输入处附近。
    auto game_anchor_top = std::make_shared<std::atomic<bool>>(
        prepared.at("value").at("preferences")
            .value("game_compatibility", nlohmann::json::object())
            .value("overlay_anchor_top", false));
    // 「输入时显示双拼键位提示」（共享偏好 `shuangpin_keymap_hint`，没选过时文档里没有这一项，按关处理），同样经原子量发布，改了设置不用重启 Server。
    auto shuangpin_keymap_enabled = std::make_shared<std::atomic<bool>>(
        shuangpin_keymap_preference(prepared.at("value").at("preferences")));
    // 按键音或打字特效开着没有：Aux 管道的 KeySound 只在开着时回 "OK"，同样经原子量发布。
    auto typing_feedback = std::make_shared<std::atomic<bool>>(
        typing_feedback_wanted(prepared.at("value").at("preferences")));
    // 「鼠标滚轮翻页」同样经原子量发布，候选窗每轮取用，改了设置不用重启 Server。
    auto candidate_mouse_wheel = std::make_shared<std::atomic<bool>>(
        config.navigation.mouse_wheel);
    // 更新通道（共享偏好 `update_channel`，归一成 stable、beta、nightly），后台更新检查的线程每次调用前读它，同样随偏好发布更新。
    auto update_channel = std::make_shared<std::pair<std::mutex, std::string>>();
    update_channel->second = update_channel_preference(prepared.at("value").at("preferences"));
    // 「自动下载更新」（偏好 `update_auto_download`）和下载镜像（`voice_input.asr_model_mirror`）：后台检查发现新版本时要不要先把安装包下好、先试哪个镜像，同样随偏好发布更新；下载途中关掉开关会让下载停下。
    auto update_auto_download = std::make_shared<std::atomic<bool>>(
        update_auto_download_preference(prepared.at("value").at("preferences")));
    auto update_mirror = std::make_shared<std::pair<std::mutex, std::string>>();
    update_mirror->second = update_download_mirror(prepared.at("value").at("preferences"));
    // 「我的词条」经 WebDAV 网盘的自动同步（DictionarySyncWorker.h）：先建出来接住偏好里网盘配置的变化和候选窗口删词的通知，受管理的 Server 进入消息循环之前才起工作线程。
    auto dictionary_sync = std::make_shared<DictionarySyncWorker>(
        dictionary_sync_configured(prepared.at("value").at("preferences")));
    // The TSF Ctrl+Shift+F route is delivered through the same bounded worker
    // as the toolbar button. It must exist before WindowsServer construction:
    // a newly connected client may dispatch its first key immediately.
    startup_stage = "workers";
    InputStateHudFeedback hud_feedback;
    // 提示由别的线程发布或改变，界面线程绘制，而界面线程在消息循环里最多等 50 毫秒才看一轮。给界面线程投一条空消息把这一轮叫醒，提示不必等满这一拍才出现。两处要叫醒：信箱里发布了提示（切简繁、日语、清缓存这些工作线程），以及管道上的模式事件落地（单按 Shift 切中英文走的是这条，界面线程靠读模式才知道要出提示，见下面的 pump_presentation.mode_event）。
    const DWORD ui_thread = GetCurrentThreadId();
    const auto wake_ui_thread = [ui_thread] { PostThreadMessageW(ui_thread, WM_NULL, 0, 0); };
    hud_feedback.set_wake(wake_ui_thread);
    InputStateHudModeTracker hud_mode_tracker;
    CharacterSetClickWorker character_set_clicks(
        [traditional_output, &hud_feedback, directory = config.state_root,
         tray_preferences, tray_preferences_mutex](
            const CharacterSetClick &click) {
          const auto foreground = click.foreground ? click.foreground :
              reinterpret_cast<uintptr_t>(GetForegroundWindow());
          std::string scheme;
          {
            std::lock_guard<std::mutex> lock(*tray_preferences_mutex);
            scheme = tray_preferences->scheme;
          }
          std::optional<bool> changed;
          if (persist_character_set_output(directory, *traditional_output, scheme,
                                           click.desired, &changed) && changed)
            hud_feedback.publish(character_set_hud(*changed), {}, foreground);
        });
    // TSF 的 Ctrl+Shift+J 同样经一个有界工作线程写偏好，同样要在 WindowsServer 构造之前就有。写成功后立刻更新托盘看到的方案，并唤醒偏好监视器，让当前会话尽快切换方案。
    auto wake_preferences =
        std::make_shared<std::pair<std::mutex, std::function<void()>>>();
    SingleClickWorker<JapaneseToggleRequest> japanese_toggles(
        [directory = config.state_root, language_dictionaries, tray_preferences,
         tray_preferences_mutex, wake_preferences, &hud_feedback](const JapaneseToggleRequest &request) {
          const auto foreground = request.foreground;
          const auto scheme =
              toggle_japanese_scheme(directory, language_dictionaries, request.kind);
          if (!scheme) {
            request.completion->set_value(std::nullopt);
            return;
          }
          // 再读取得至少刚保存的完整修订；不把保存前的快照交给输入队列。
          try {
            request.completion->set_value(PreferenceSnapshot::load(directory.u8string()));
          } catch (...) {
            request.completion->set_exception(std::current_exception());
            return;
          }
          {
            std::lock_guard<std::mutex> lock(*tray_preferences_mutex);
            tray_preferences->scheme = *scheme;
            hud_feedback.publish(scheme_hud(*tray_preferences), {}, foreground);
          }
          std::lock_guard lock(wake_preferences->first);
          if (wake_preferences->second)
            wake_preferences->second();
        });
    auto candidate_fonts = std::make_shared<CandidateFontMailbox>();
    auto candidate_style = std::make_shared<CandidateWindowStyleMailbox>();
    auto toolbar_settings = std::make_shared<FloatingToolbarMailbox>();
    auto candidate_theme = std::make_shared<CandidateThemeMailbox>();
    // logo 开关、页码开关和释义预留行数从启动时的偏好取，第一次发布之前候选卡片就按它们排版。预留行数还要看装了哪些离线释义词典，启动时查一次。
    const auto offline_gloss_languages = installed_offline_gloss_languages(config.resources);
    const auto stored_candidate_layout =
        candidate_layout_settings(prepared.at("value").at("preferences"), offline_gloss_languages)
            .value_or(CandidateLayoutSettings{});
    auto candidate_layout = std::make_shared<std::atomic<unsigned>>(
        CandidateLayoutSettings{
            config.horizontal_candidates, config.candidate_show_preedit,
            config.candidate_show_preedit_area, true,
            stored_candidate_layout.show_app_logo,
            stored_candidate_layout.reserved_gloss_lines,
            stored_candidate_layout.show_page_number,
            stored_candidate_layout.correction_display}
            .encode());
    auto candidate_cloud_badge = std::make_shared<std::atomic<bool>>(
        prepared.at("value").at("preferences").value("candidate_cloud_badge", true));
    // Keep the native listener on the same file used by the shared desktop
    // shell; this is the cross-process handoff for the clipboard panel.
    ClipboardHistory clipboard_history(config.state_root / "clipboard_history.json");
    clipboard_history.set_enabled(
        prepared.at("value").at("preferences").value("clipboard_history", false));
    clipboard_history.set_limit(
        prepared.at("value").at("preferences").value("clipboard_history_limit", 50u));
    auto voice_config = std::make_shared<VoiceInputConfig>();
    auto voice_config_mutex = std::make_shared<std::mutex>();
    // Local recognition reads the user's dictionary words through these options. Listing the dictionary needs only the paths, which do not change while the Server runs, so the startup document serves every later preference snapshot.
    const auto voice_host_options =
        std::make_shared<const std::string>(prepared.at("value").dump());
    voice_config->host_options = voice_host_options;
    WindowsServerOptions options;
    options.pipes.names = production ? production_pipe_names()
                                     : config.pipe_names();
    // 启动时检查设置和各面板的宿主。云剪贴板按自己的路由检查，管道协议只在该宿主可用时宣告快捷键。
    const auto shell_directory = executable_directory();
    const auto configured_shell = configured_shell_command();
    const auto settings_request = shell_surface_request(TrayMenuCommand::OpenSettings);
    const auto handwriting_request = shell_surface_request(TrayMenuCommand::OpenHandwritingPanel);
    const auto cloud_clipboard_request = shell_surface_request(TrayMenuCommand::OpenCloudClipboard);
    const auto cloud_dictionary_request = shell_surface_request(TrayMenuCommand::OpenCloudDictionary);
    const auto vocabulary_request = shell_surface_request(TrayMenuCommand::OpenVocabulary);
    const auto settings_shell = settings_request
                                    ? shell_executable(shell_directory, configured_shell,
                                                       *settings_request)
                                    : std::nullopt;
    const bool handwriting_available = MSIME_EDITION_HANDWRITING != 0 && handwriting_request &&
        shell_executable(shell_directory, {}, *handwriting_request).has_value();
    const bool cloud_clipboard_available = cloud_clipboard_request &&
        shell_executable(shell_directory, {}, *cloud_clipboard_request).has_value();
    // GameHostCandidate 在开发版和预览版里也宣告，否则它们永远走不到游戏会话的兜底定位和独占抑制。FieldTraits 同理：没有它，密码框里的音乐和提权窗口的属性在开发版里无从验证。
    // 未协商到云剪贴板能力时，TIP 将组合键交给应用。
    const uint32_t cloud_clipboard_shortcut =
        cloud_clipboard_available ? FanyImeProtocol::CloudClipboardShortcut : 0u;
    options.pipes.capabilities =
        production ? (FanyImeProtocol::Capabilities |
                      FanyImeProtocol::CharacterSetShortcut |
                      FanyImeProtocol::CandidateContinuation |
                      FanyImeProtocol::UiLessCandidates |
                      FanyImeProtocol::CheckedUiLessSelection |
                      FanyImeProtocol::HostOnlineCandidates |
                      FanyImeProtocol::GroupedPanelKeys |
                      FanyImeProtocol::ShiftCandidateSelection |
                      FanyImeProtocol::OrderedPreferences |
                      FanyImeProtocol::GameHostCandidate |
                      FanyImeProtocol::FieldTraits |
                      FanyImeProtocol::QuickPhraseCursor | cloud_clipboard_shortcut |
                      FanyImeProtocol::JapaneseToggleShortcut |
                      FanyImeProtocol::TrilingualCycle)
                   : (FanyImeProtocol::RequiredCapabilities |
                      FanyImeProtocol::CandidateContinuation |
                      FanyImeProtocol::UiLessCandidates |
                      FanyImeProtocol::CheckedUiLessSelection |
                      FanyImeProtocol::HostOnlineCandidates |
                      FanyImeProtocol::GroupedPanelKeys |
                      FanyImeProtocol::ShiftCandidateSelection |
                      FanyImeProtocol::OrderedPreferences |
                      FanyImeProtocol::GameHostCandidate |
                      FanyImeProtocol::FieldTraits | FanyImeProtocol::QuickPhraseCursor |
                      cloud_clipboard_shortcut);
    // 管道对端身份对不上时记下 pid 和错误码，用来区分「DLL 加载了但 Server 拒了连接」和「DLL 根本没加载」，比如反作弊剥掉了 Server 打开游戏进程所需的权限。
    // 在握手线程上运行，而 notice 会写盘：反作弊持续拒绝时 TSF 每次重连都会走到这里，所以同一个 pid 一分钟只记一条，免得拖慢排队中的握手。
    auto identity_rejected_logged =
        std::make_shared<std::pair<std::mutex, std::unordered_map<DWORD, uint64_t>>>();
    options.pipes.identity_rejected = [&notice, identity_rejected_logged](DWORD pid, DWORD error) {
      const uint64_t now = GetTickCount64();
      {
        std::lock_guard<std::mutex> lock(identity_rejected_logged->first);
        auto &logged = identity_rejected_logged->second;
        const auto found = logged.find(pid);
        if (found != logged.end() && now - found->second < 60000)
          return;
        if (logged.size() >= 64)
          logged.clear();
        logged[pid] = now;
      }
      notice("Pipe identity rejected: pid=" + std::to_string(pid) +
             " error=" + std::to_string(error));
    };
    options.preferences_directory = config.state_root.u8string();
    options.candidate_cloud_badge = candidate_cloud_badge;
    options.preferences_published =
        [&, voice_config, voice_config_mutex, voice_host_options, traditional_output,
         toolbar_enabled, follow_cursor, game_anchor_top, shuangpin_keymap_enabled, typing_feedback, candidate_mouse_wheel, voice_theme, candidate_fonts, candidate_style,
         toolbar_theme, menu_theme, mode_scope_global, app_mode_rules,
         input_mode_hud_enabled, input_mode_hud_logo, tsf_config, candidate_layout,
         tsf_config_mutex, tray_preferences, tray_preferences_mutex,
         tsf_config_revision, candidate_theme, toolbar_settings, candidate_cloud_badge,
         language_dictionaries, update_channel, update_auto_download, update_mirror,
         dictionary_sync](const PreferenceSnapshot &snapshot) {
          const auto preferences =
              nlohmann::json::parse(snapshot.serialized()).at("preferences");
          candidate_theme->publish(preferences);
          apply_diagnostic_log(diagnostic_log, preferences);
          // Turning reporting off clears what is queued and disarms crash capture at once; turning it on starts a session as a Server start would.
          msime::telemetry::set_enabled(msime::windows::usage_reporting_enabled(preferences));
          if (auto settings = floating_toolbar_settings(preferences))
            toolbar_settings->publish(snapshot.revision(), *settings);
          if (auto fonts = candidate_font_settings(preferences))
            candidate_fonts->publish(snapshot.revision(), std::move(*fonts));
          if (auto style = candidate_window_style(preferences))
            candidate_style->publish(snapshot.revision(), *style);
          if (auto layout = candidate_layout_settings(preferences, offline_gloss_languages))
            candidate_layout->store(layout->encode(), std::memory_order_release);
          candidate_cloud_badge->store(
              preferences.value("candidate_cloud_badge", true), std::memory_order_release);
          traditional_output->store(
              preferences.value("traditional_chinese_output", false),
              std::memory_order_release);
          clipboard_history.set_enabled(
              preferences.value("clipboard_history", false));
          clipboard_history.set_limit(
              preferences.value("clipboard_history_limit", 50u));
          mode_scope_global->store(
              preferences.value("ime_mode_scope", std::string("app")) ==
                  "global",
              std::memory_order_release);
          {
            auto rules = ReadAppInputModeRules(preferences);
            std::lock_guard<std::mutex> lock(app_mode_rules->first);
            app_mode_rules->second = std::move(rules);
          }
          input_mode_hud_enabled->store(preferences.value("input_mode_hud", true),
                                        std::memory_order_release);
          input_mode_hud_logo->store(hud_show_app_logo(preferences), std::memory_order_release);
          {
            auto channel = update_channel_preference(preferences);
            std::lock_guard<std::mutex> lock(update_channel->first);
            update_channel->second = std::move(channel);
          }
          update_auto_download->store(update_auto_download_preference(preferences),
                                      std::memory_order_release);
          {
            auto mirror = update_download_mirror(preferences);
            std::lock_guard<std::mutex> lock(update_mirror->first);
            update_mirror->second = std::move(mirror);
          }
          // 设置窗口测试连接通过并保存了网盘、或者清掉了它：自动同步跟着开始或停下。
          dictionary_sync->configure(dictionary_sync_configured(preferences));
          // 工具栏、托盘菜单和语音浮层跟随颜色模式，只看全局的 `theme`（见上面三个原子量的说明）。语音浮层在后面才建，所以经原子量交给循环去套用。
          const auto surface_mode =
              surface_theme_mode("follow", preferences.value("theme", std::string("dark")));
          menu_theme->store(surface_mode, std::memory_order_release);
          toolbar_theme->store(surface_mode, std::memory_order_release);
          // Publish the TSF-local settings; the loop pushes them to the
          // focused TIP, since the server is constructed after this handler.
          {
            std::lock_guard<std::mutex> lock(*tsf_config_mutex);
            const bool dedicated_english = tsf_config->dedicated_english;
            *tsf_config = tsf_local_config(preferences, language_dictionaries);
            tsf_config->dedicated_english = dedicated_english;
            tsf_config->preference_revision = snapshot.revision();
            tsf_config_revision->mark_changed();
          }
          {
            auto menu = tray_menu_preferences(preferences, language_dictionaries);
            std::lock_guard<std::mutex> lock(*tray_preferences_mutex);
            *tray_preferences = std::move(menu);
          }
          voice_theme->store(surface_mode, std::memory_order_release);
          // The settings page owns this too; without reconciling it here the
          // toolbar only followed the preference across a restart.
          const auto toolbar_preferences =
              preferences.value("floating_toolbar", nlohmann::json::object());
          toolbar_enabled->store(toolbar_preferences.value("enabled", true),
                                 std::memory_order_release);
          follow_cursor->store(
              preferences.value("candidate_follow_cursor", true),
              std::memory_order_release);
          game_anchor_top->store(
              preferences.value("game_compatibility", nlohmann::json::object())
                  .value("overlay_anchor_top", false),
              std::memory_order_release);
          shuangpin_keymap_enabled->store(shuangpin_keymap_preference(preferences),
                                          std::memory_order_release);
          typing_feedback->store(typing_feedback_wanted(preferences),
                                 std::memory_order_release);
          candidate_mouse_wheel->store(
              preferences.value("navigation", nlohmann::json::object())
                  .value("mouse_wheel", false),
              std::memory_order_release);
          const auto input = preferences.value("voice_input", nlohmann::json::object());
          VoiceInputConfig next;
          next.capture = voice_capture_selection(input);
          next.enabled = input.value("enabled", true);
          // 开始、结束提示音只跟总开关 sound_enabled：设置页不再给这两个开关（`voice_cue_switches` 为 false），存下的值不再读，start_sound、end_sound 保持默认的 true。
          next.sound_enabled = input.value("sound_enabled", true);
          next.mute_system_audio = input.value("mute_system_audio", false);
          next.hotkey_ralt = input.value("hotkey_ralt", true);
          next.hotkey_ctrl_f9 = input.value("hotkey_ctrl_f9", true);
          const auto voice_chord = msime::host_api::decode_toggle_hotkey(preferences, "voice_input");
          next.toggle_hotkey = {toggle_key_code(voice_chord.key), voice_chord.ctrl,
                               voice_chord.alt, voice_chord.shift, voice_chord.meta};
          next.hotkey_ctrl_win = input.value("hotkey_ctrl_win", false);
          next.hotkey_rctrl_ralt = input.value("hotkey_rctrl_ralt", false);
          // 空格锁定固定为开（hotkey_hold_space_lock 保持默认的 true）：空格只在按住录音组合键期间才被拦下，平常打字不受影响，设置页也不再给这个开关（`voice_space_lock_switch`）。
          next.stream_inline_preedit = input.value("stream_inline_preedit", true);
          next.commit_mode = input.value("commit_mode", std::string{"tsf"});
          next.punctuation_mode = input.value("punctuation_mode", std::string{"auto"});
          next.endpoint = input.value("asr_endpoint", std::string{});
          next.model = input.value("asr_model", std::string{});
          // Read before the tokens: the slot lookup is keyed on them.
          next.asr_provider = input.value("asr_provider", std::string{"local"});
          next.asr_model_path = input.value("asr_model_path", std::string{});
          next.host_options = voice_host_options;
          next.polish_provider = input.value("polish_provider", std::string{});
          next.token = provider_token(input, "asr_tokens", "asr_token",
                                      next.asr_provider);
          next.app_key = input.value("asr_app_key", std::string{});
          next.doubao_auth_mode = input.value("doubao_auth_mode", std::string{});
          next.resource_id = doubao_resource_id(input.value("asr_resource_id", std::string{}));
          next.enable_itn = input.value("doubao_enable_itn", true);
          next.enable_punc = input.value("doubao_enable_punc", true);
          next.enable_ddc = input.value("doubao_enable_ddc", false);
          next.boosting_table_id = input.value("doubao_boosting_table_id", std::string{});
          next.language = input.value("language", std::string{"zh-cn"});
          next.polish_enabled = input.value("polish_enabled", false);
          next.polish_text = input.value("polish_text", false);
          next.polish_token = provider_token(input, "polish_tokens",
                                             "polish_token",
                                             next.polish_provider);
          next.polish_thinking = input.value("polish_thinking", std::string{"disabled"});
          next.polish_endpoint = input.value("polish_endpoint", std::string{});
          next.polish_model = input.value("polish_model", std::string{});
          next.polish_prompt_id = input.value("polish_prompt_id", std::string{"cleanup"});
          next.polish_prompt_custom_1 = input.value("polish_prompt_custom_1", std::string{});
          next.polish_prompt_custom_2 = input.value("polish_prompt_custom_2", std::string{});
          next.polish_prompt_custom_3 = input.value("polish_prompt_custom_3", std::string{});
          const auto next_scheme = running_scheme(preferences, language_dictionaries);
          next.traditional_output = displayed_character_set_output(preferences, next_scheme);
          const auto variant = preferences.value("traditional_chinese_variant", nlohmann::json("s2t"));
          next.traditional_variant = variant.is_string()
              ? msime::host_api::traditional_variant_code(variant.get<std::string>())
              : 0;
          std::lock_guard lock(*voice_config_mutex);
          *voice_config = std::move(next);
        };
    auto session_options = prepared.at("value");
    name_builtin_sound_packs(session_options, config.state_root);
    name_builtin_helpcodes(session_options, config.state_root);
    name_official_plugin_packs(session_options, executable_directory());
    name_rerank_models(session_options, executable_directory());
    startup_stage = "pipe_server";
    SessionPump::Presentation pump_presentation;
    pump_presentation.delivered = [&](const FocusLease &lease, const PendingReply &reply,
                                     const FanyImeNamedpipeData &) {
      if (reply.dedicated_english_change)
        hud_feedback.publish(dedicated_english_hud(*reply.dedicated_english_change), lease);
    };
    // 模式事件落地、焦点锁放开之后叫醒界面线程，它这一轮就能读到新模式并出中英切换提示。
    pump_presentation.mode_event = [wake_ui_thread](const FocusLease &) { wake_ui_thread(); };
    // TIP 认出「打开云剪贴板」快捷键（#11677）：管道线程只记下请求、叫醒界面线程，界面线程照托盘「云剪贴板」那一行打开面板（tray_command），密码框里同样拒绝。
    auto cloud_clipboard_requested = std::make_shared<std::atomic<bool>>(false);
    pump_presentation.open_cloud_clipboard = [cloud_clipboard_requested, wake_ui_thread](const FocusLease &) {
      cloud_clipboard_requested->store(true, std::memory_order_release);
      wake_ui_thread();
    };
    // 单个按键被拒（RequestRejected）只断开那一个客户端，原因写进 Server 日志；不然日志里只剩随后的重连，看不出是哪一项校验没过。
    pump_presentation.rejected = [&diagnostic_log](const std::string &line) {
      diagnostic_log.server(line);
    };
    WindowsServer server(
        options, session_options.dump(),
        production
              ? production_key_handler(
                  [&character_set_clicks](bool desired) {
                    return character_set_clicks.submit(
                        CharacterSetClick{desired, reinterpret_cast<uintptr_t>(GetForegroundWindow())});
                  },
                  [&japanese_toggles]() -> PreferenceChange {
                    auto completion = std::make_shared<std::promise<std::optional<PreferenceSnapshot>>>();
                    auto result = completion->get_future().share();
                    if (!japanese_toggles.submit(JapaneseToggleRequest{completion})) return false;
                    return result;
                  },
                  // 中日英循环和 Ctrl+Shift+J 共用一个工作线程：两者都只写方案，一次只有一个在路上。
                  [&japanese_toggles](bool toward_japanese) -> PreferenceChange {
                    auto completion = std::make_shared<std::promise<std::optional<PreferenceSnapshot>>>();
                    auto result = completion->get_future().share();
                    JapaneseToggleRequest request{completion};
                    request.kind = toward_japanese ? SchemeSwitch::CycleToJapanese
                                                   : SchemeSwitch::CycleToChinese;
                    if (!japanese_toggles.submit(request)) return false;
                    return result;
                  })
            : preview_key_handler(config),
        [&](const FocusRoute &route, const FanyImeNamedpipeData &packet) {
          if (!route.route) return true;
          std::optional<InputStateHudText> feedback;
          switch (packet.event_type) {
          case FanyImePipeEventType::StatusSnapshot:
          case FanyImePipeEventType::FocusRestored:
            (void)hud_mode_tracker.observe(*route.route, packet.modifiers_down != 0,
                                          packet.pinyin_length != 0, false);
            break;
          case FanyImePipeEventType::DoubleSingleByteSwitch:
            feedback = hud_mode_tracker.observe(*route.route, packet.keycode != 0, {}, true);
            break;
          case FanyImePipeEventType::PuncSwitch:
            feedback = hud_mode_tracker.observe(*route.route, {}, packet.keycode != 0, true);
            break;
          }
          if (feedback) hud_feedback.publish(std::move(*feedback), *route.route);
          return true;
        }, std::move(pump_presentation));
    // Server 构造期间已可接收切换；安装与调用共用锁，异常展开也先撤销并等完旧回调。
    struct PreferenceWakeBinding {
      decltype(wake_preferences) &callback;
      ~PreferenceWakeBinding() {
        std::lock_guard lock(callback->first);
        callback->second = {};
      }
    } preference_wake_binding{wake_preferences};
    {
      std::lock_guard lock(wake_preferences->first);
      wake_preferences->second = [&server] { server.wake_preferences(); };
      // 补查构造期间已完成、当时尚无回调接收的偏好写入。
      wake_preferences->second();
    }
    // Its palette is applied once the theme is resolved, alongside the toolbar's.
    startup_stage = "voice_overlay";
    WaveOverlay voice_overlay;
    VoiceInputSession *voice_session = nullptr;
    if (!voice_overlay.init(
            GetModuleHandleW(nullptr), [&voice_session](WaveOverlay::Action action) {
              if (!voice_session)
                return;
              if (action == WaveOverlay::Action::Cancel)
                voice_session->cancel();
              else if (action == WaveOverlay::Action::Retry)
                voice_session->confirm_retry();
              else if (voice_session->recording())
                voice_session->stop();
              // 识别或润色中点 ✓：只收起浮层，结果照常上屏，与 macOS 一致。
              else
                voice_session->dismiss_processing();
            }))
      throw std::runtime_error("Voice overlay unavailable");
    startup_stage = "voice_session";
    auto voice = std::make_unique<VoiceInputSession>(
        voice_overlay,
        [&] {
          const auto view = server.mode_view();
          return view ? std::optional<FocusLease>(view->lease) : std::nullopt;
        },
        [&](const FocusLease &lease, uint32_t message, std::wstring_view text,
            wchar_t generation) {
          return server.send_voice_composition(lease, message, text, generation);
        },
        [voice_config, voice_config_mutex] {
          std::lock_guard lock(*voice_config_mutex);
          return *voice_config;
        },
        [&](const FocusLease &lease) { return server.focus_current(lease); },
        // 原生语音上屏后记录来源 voice 的文字与采集时长；统计关闭时共享入口不写。全屏应用前台时里程碑提示音保持安静，与其他统计来源一致。
        [statistics_directory = config.state_root.u8string()](const std::string &text, uint64_t milliseconds) {
          record_typing_statistics_async(
              statistics_directory, text, TypingSource::Voice,
              foreground_mutes_typing_audio(GetForegroundWindow()));
          record_voice_duration_async(statistics_directory, milliseconds);
        });
    voice_session = voice.get();
    VoiceControllerMailbox voice_controller_mailbox;
    VoiceControllerDispatch voice_controller_dispatch(
        {[&]() -> std::optional<FocusLease> {
           const auto view = server.mode_view();
           return view ? std::optional<FocusLease>(view->lease) : std::nullopt;
         },
         [&](const FocusLease &lease) { return server.focus_current(lease); },
         [&](std::string_view language) {
           return voice->start_review(language);
         },
         [&](const auto &result) { return voice->stop_review(result); },
         [&](const auto &result) { return voice->cancel_review(result); }});
    DWORD voice_controller_error = ERROR_SUCCESS;
    auto voice_controller = VoiceControllerListener::create(
        voice_controller_mailbox, voice_controller_error);
    if (!voice_controller)
      notice("Voice controller unavailable; native input remains enabled");
    configure_audio_mute_state_path(
        (config.state_root / "voice_system_audio_mute_state.txt").wstring());
    (void)voice->init_cues(voice_audio_path(config, L"start.mp3"),
                           voice_audio_path(config, L"end.mp3"));
    VoiceHotkeyController voice_hotkeys(
        *voice,
        [voice_config, voice_config_mutex] {
          std::lock_guard lock(*voice_config_mutex);
          return *voice_config;
        },
        // 钩子在自己的线程上问。mode_view() 遇到锁忙也返回空，录音中当成「输入法不在」会把听写取消掉，所以录音中再用 mode_active() 分清是忙还是真的不在。
        [&, session = voice.get()] {
          return server.mode_view().has_value() ||
                 (session->recording() && server.mode_active());
        });
    CloudClipboardAutoSync cloud_clipboard(
        config.state_root, production ? anonymous_account_directory() : config.state_root);
    ClipboardMonitor clipboard_monitor(
        clipboard_history, [&](std::string text) {
          text = normalize_clipboard_text(std::move(text));
          const auto request = nlohmann::json{
              {"directory", config.state_root.u8string()},
              {"text", text}}.dump();
          // The shared writer preserves pinned entries, timestamps and the
          // preference/history locking used by the Tauri panel.
          auto reply = msime::host_api::own_string(
              msime_client_capture_clipboard_history(
                  reinterpret_cast<const uint8_t *>(request.data()), request.size()));
        });
    // Clipboard history is an optional convenience, so a monitor that cannot
    // start leaves it inert rather than taking the IME down with it. Failing
    // here used to cost the user all text input because a message-only window
    // or a class registration failed.
    if (!clipboard_monitor.start())
      notice("Clipboard history unavailable; continuing without it");
    AccountDictionarySyncWorker account_dictionary_sync;
    CandidateClickWorker clicks([&](const CandidateClick &click) {
      if (click.action == CandidateAction::Select) {
        if (server.request_selection(click.lease, click.session,
                                     click.generation, click.index,
                                     click.translation_page,
                                     click.selection) ==
            SelectionRequestResult::Failed)
          throw std::runtime_error("Candidate selection failed");
        return;
      }
      const auto acted = server.request_candidate_action(
          click.lease, click.session, click.generation, click.index,
          click.translation_page, click.action, click.position);
      if (acted == CandidateActionRequestResult::Failed)
          throw std::runtime_error("Candidate action failed");
      // 删掉的可能是「我的词条」里的词：让自动同步记一次本机改动（只记录、不联网），不在这个线程上等它。
      if (acted == CandidateActionRequestResult::Sent && click.action == CandidateAction::Remove) {
        dictionary_sync->note_local_change();
        account_dictionary_sync.note_dictionary_change();
      }
    });
    CandidatePageWorker pages([&](const CandidatePage &page) {
      if (server.request_page(page) == CandidatePageRequestResult::Failed)
        throw std::runtime_error("Candidate paging failed");
    });
    ModeClickWorker mode_clicks([&](const ModeClick &click) {
      if (click.mode == WorkerMode::English && server.dedicated_english_state(click.lease).value_or(false)) {
        bool changed = false;
        if (!server.exit_dedicated_english(click.lease, &changed))
          throw std::runtime_error("Dedicated English exit failed");
        if (changed) hud_feedback.publish(dedicated_english_hud(false), click.lease);
        return;
      }
      if (server.request_mode(click.lease, click.mode) == ModeRequestResult::WriteFailed)
        throw std::runtime_error("Mode request failed");
    });
    DedicatedEnglishMailbox english_state;
    SingleClickWorker<FocusLease> english_reads([&](const FocusLease &lease) {
      if (auto value = server.dedicated_english_state(lease))
        english_state.publish(lease, *value);
    });
    uint64_t english_read_at = 0;
    struct ClickShutdown {
      WindowsServer &server;
      CandidateClickWorker &clicks;
      CandidatePageWorker &pages;
      ModeClickWorker &modes;
      CharacterSetClickWorker &character_sets;
      SingleClickWorker<JapaneseToggleRequest> &japanese;
      SingleClickWorker<FocusLease> &english;
      ~ClickShutdown() {
        clicks.request_stop();
        pages.request_stop();
        modes.request_stop();
        character_sets.request_stop();
        japanese.request_stop();
        english.request_stop();
        server.request_stop();
        clicks.stop();
        pages.stop();
        modes.stop();
        character_sets.stop();
        japanese.stop();
        english.stop();
      }
    } click_shutdown{server, clicks, pages, mode_clicks, character_set_clicks, japanese_toggles, english_reads};
    // 托盘「英文候选模式」：在焦点会话上设置 Engine 的英文模式，最多等 2 秒，所以不在 UI 线程上做。成功后立刻发布，下一轮循环就把新状态推给 TIP（DedicatedEnglishChanged），重新打开的卡片也不必等 250 毫秒一次的读取。声明在 click_shutdown 之后，先于它析构，等它做完时 Server 仍在运行。
    SingleClickWorker<DedicatedEnglishSwitch> english_switches(
        [&](const DedicatedEnglishSwitch &request) {
          bool changed = false;
          if (server.set_dedicated_english(request.lease, request.enabled, &changed)) {
            english_state.publish(request.lease, request.enabled);
            if (changed)
              hud_feedback.publish(dedicated_english_hud(request.enabled), request.lease);
          }
        });
    // 候选右键菜单「加入生词本」：要取词书目录的文件锁、读写生词本，所以不在候选窗的 UI 线程上做。一次只做一个，用户连点时多出来的那几下丢掉。提示回到主循环，和输入状态的提示走同一个 HUD。声明在 candidates 之前，后于它析构：候选窗停下以后不会再交东西过来。
    SingleClickWorker<CandidateWindow::PersonalWordbookRequest> personal_wordbook(
        [&hud_feedback, directory = config.state_root](const CandidateWindow::PersonalWordbookRequest &request) {
          const auto notice = add_to_personal_wordbook(directory, request);
          hud_feedback.publish({notice, notice, true});
        });
    // 候选右键菜单「朗读」：SAPI 读完才返回，所以不在候选窗的 UI 线程上做。一次只读一个，正在读时多点的那几下丢掉；没有可用的声音时提示走同一个 HUD。声明位置与 personal_wordbook 相同的理由。
    SingleClickWorker<std::string> read_aloud(
        [&hud_feedback](const std::string &text) {
          if (const auto problem = msime::windows::speak_english(text))
            hud_feedback.publish({*problem, *problem, true});
        });
    startup_stage = "candidate_window";
    DesktopCandidateSettings candidate_settings;
    // 启动配置里没有字重，先按常规画；读到偏好后字重随 candidate_font_settings 一起发过来。
    candidate_settings.fonts = {config.candidate_font, config.candidate_fallback_fonts,
        static_cast<unsigned>(config.candidate_font_size),
        static_cast<unsigned>(config.candidate_preedit_font_size),
        candidate_regular_font_weight};
    if (const auto fonts = candidate_font_settings(prepared.at("value").at("preferences")))
      candidate_settings.fonts.han_family = fonts->han_family;
    candidate_settings.layout = CandidateLayoutSettings::decode(candidate_layout->load(std::memory_order_acquire));
    candidate_settings.mouse_wheel = candidate_mouse_wheel->load(std::memory_order_acquire);
    DesktopCandidates candidates({
        [&] { return server.candidate_view(); },
        [&](const CandidateClick &click) { (void)clicks.submit(click); },
        [&](const CandidatePage &page) { (void)pages.submit(page); },
        [&](const CandidatePresentation &value) { server.candidate_rendered(value.lease, value.render_serial); },
        [&](const FocusLease &lease, bool open) { server.set_candidate_expansion(lease, open); },
        [&](const FocusLease &lease) { return server.candidate_lease_current(lease); },
        [&](const CandidateWindow::PersonalWordbookRequest &request) { (void)personal_wordbook.submit(request); },
        {msime::read_aloud::text_for, [&](const std::string &text) { (void)read_aloud.submit(text); }}});
    // 空格、数字键和点选的渲染屏障要等回执时叫醒候选窗立即绘制，屏障的 30 毫秒只花在真正的绘制上，不花在两级 16 毫秒的轮询上（#9519）。守卫声明在 candidates 之后、先于它析构：撤掉之后 Server 不会再调用这个回调。
    server.set_candidate_render_request([&candidates] { candidates.wake(); });
    struct CandidateRenderRequestGuard {
      WindowsServer &server;
      ~CandidateRenderRequestGuard() { server.set_candidate_render_request({}); }
    } candidate_render_request_guard{server};
    // The global theme colours the card, the toolbar and the menus. Each surface resolves it in its own mode, and the answers are kept until the theme, the layout or the package on disk changes, so the shared layer's disk read never runs inside a draw.
    startup_stage = "candidate_theme";
    auto current_candidate_theme = candidate_theme_values(
        prepared.at("value").at("preferences"));
    std::map<std::string, CandidateThemeResolution> resolved_themes;
    AppliedSkinStatistics applied_skin_statistics;
    // Package assets by id, read from the catalog once per package and forgotten with the resolved themes.
    std::map<std::string, msime::windows::CandidateSkinAssets> skin_assets;
    auto package_assets = [&](const std::string &id)
        -> const msime::windows::CandidateSkinAssets & {
      auto found = skin_assets.find(id);
      if (found == skin_assets.end())
        found = skin_assets.emplace(id, resolve_skin_assets(config.skin_directory, id))
                    .first;
      return found->second;
    };
    auto resolved_theme = [&](bool dark, bool horizontal,
                              bool canvas_panel_drawn = false) -> const CandidateThemeResolution & {
      const auto request = candidate_theme_request(current_candidate_theme, dark, horizontal,
                                                   config.skin_directory, canvas_panel_drawn);
      auto key = request.dump();
      auto found = resolved_themes.find(key);
      if (found == resolved_themes.end())
        found = resolved_themes.emplace(std::move(key), resolve_theme(request))
                    .first;
      return found->second;
    };
    // The card's palette for a resolved theme: the shared resolution, with the package's extra slots (candidate_text, preedit, selected row, bar and menu colours) the resolution does not carry, under the user's pickers. 不画 canvas 面板的界面（工具条、菜单、语音浮层、双拼键位图，以及面板图解不出来的候选卡片）拿到的是共享 catalog 给 canvas 包的不透明 `canvas` 外观可读配色，与其他宿主相同。
    auto card_palette = [&](const CandidateThemeResolution &theme, bool dark) {
      return apply_candidate_skin_extra_slots(
          candidate_theme_palette(theme, dark),
          package_assets(theme.candidate_skin).candidate_colors,
          candidate_theme_pickers(current_candidate_theme), theme.dark.value_or(dark));
    };
    // 候选卡片在这一种明暗下要画的 canvas 画布：按卡片实际的明暗选面板图，面板和挂件都用 WIC 确认解得出来。不是 canvas 包时为空。
    auto card_canvas = [&](const CandidateThemeResolution &theme, bool dark) {
      return candidate_canvas_drawable(package_assets(theme.candidate_skin).canvas_skin,
                                       !theme.dark.value_or(dark),
                                       candidate_canvas_image_decodes);
    };
    // 候选卡片自己的配色：面板画得出来时向共享层要 `canvas_panel_drawn` 的解析，取包为贴图挑的原配色（取色器照旧优先）；否则就是 card_palette。
    auto card_canvas_palette = [&](const CandidateThemeResolution &theme, bool dark, bool horizontal,
                                   const msime::windows::CandidateSkinCanvas &canvas) {
      return candidate_canvas_panel_drawn(canvas)
                 ? card_palette(resolved_theme(dark, horizontal, true), dark)
                 : card_palette(theme, dark);
    };
    // canvas 包的面板图或挂件解不出来（文件损坏、系统没有对应的解码器）时，每款包记一次。
    std::set<std::string> canvas_skins_noticed;
    auto notice_canvas_skin = [&](const std::string &id,
                                  const msime::windows::CandidateSkinAssets &assets,
                                  const msime::windows::CandidateSkinCanvas &drawn) {
      if (!assets.canvas_skin.active || !canvas_skins_noticed.insert(id).second)
        return;
      if (assets.canvas_skin.border && !candidate_canvas_panel_drawn(drawn))
        notice("Candidate skin " + id +
               ": the canvas border_image does not decode, so the card uses the opaque canvas look");
      if (const auto dropped =
              assets.canvas_skin.decorations.size() - drawn.decorations.size())
        notice("Candidate skin " + id + ": " + std::to_string(dropped) +
               " canvas decoration image(s) do not decode and are not drawn");
    };
    bool candidate_theme_dirty = true;
    bool candidate_dark_applied = config.dark_theme;
    bool candidate_horizontal_applied = config.horizontal_candidates;
    std::string candidate_skin_applied;
    // Bumped whenever the card's theme is re-resolved, so the toolbar and the menu follow it.
    uint64_t candidate_theme_generation = 0;
    uint64_t candidate_theme_check_at = 0;
    bool system_dark = system_prefers_dark();
    SkinResourceRevision candidate_skin_revision;
    {
      const auto &theme =
          resolved_theme(config.dark_theme, config.horizontal_candidates);
      const auto canvas = card_canvas(theme, config.dark_theme);
      auto palette = card_canvas_palette(theme, config.dark_theme,
                                         config.horizontal_candidates, canvas);
      auto keymap_palette = card_palette(theme, config.dark_theme);
      const auto &assets = package_assets(theme.candidate_skin);
      if (config.candidate_selected_bar)
        palette.show_selected_bar = keymap_palette.show_selected_bar =
            *config.candidate_selected_bar;
      candidate_settings.palette = palette;
      candidate_settings.keymap_palette = keymap_palette;
      // An external package may ask for a wider card than the font implies; the artwork is drawn against that width.
      candidate_settings.min_width = assets.min_width;
      candidate_settings.decoration = assets.decoration;
      candidate_settings.background = assets.background;
      candidate_settings.skin_radius = assets.corner_radius;
      candidate_settings.skin_layout = assets.layout;
      candidate_settings.skin_font = assets.font_family;
      candidate_settings.animation = assets.animation;
      candidate_settings.canvas = canvas;
      notice_canvas_skin(theme.candidate_skin, assets, canvas);
      candidate_skin_applied = theme.candidate_skin;
    }
    candidate_settings.follow_cursor = follow_cursor->load(std::memory_order_acquire);
    candidate_settings.game_anchor_top = game_anchor_top->load(std::memory_order_acquire);
    candidate_settings.keymap_enabled = shuangpin_keymap_enabled->load(std::memory_order_acquire);
    candidates.start(candidate_settings);
    // The toolbar and the menus draw the card's theme in their own light/dark mode, with the card's layout deciding whether a package is drawn.
    auto surface_palette = [&](bool dark) {
      return card_palette(resolved_theme(dark, candidate_horizontal_applied), dark);
    };
    // The toolbar's palette in `dark`: the theme's, with the toolbar colours and radius of the package that theme draws in that mode.
    auto toolbar_surface_palette = [&](bool dark) {
      const auto &theme = resolved_theme(dark, candidate_horizontal_applied);
      return apply_toolbar_skin(
          toolbar_palette(card_palette(theme, dark)),
          package_assets(theme.candidate_skin).toolbar, dark);
    };
    bool toolbar_visible = toolbar_enabled->load(std::memory_order_acquire);
    startup_stage = "floating_toolbar";
    FloatingToolbarWindow toolbar(
        [&] { return server.mode_view(); },
        [&](const ModeClick &click) { (void)mode_clicks.submit(click); });
    // The toolbar follows the global theme in its own light/dark mode.
    bool toolbar_dark_applied = !surface_theme_is_light(
        toolbar_theme->load(std::memory_order_acquire), system_dark);
    uint64_t toolbar_theme_applied = candidate_theme_generation;
    toolbar.set_palette(toolbar_surface_palette(toolbar_dark_applied));
    {
      const auto &theme = resolved_theme(toolbar_dark_applied, candidate_horizontal_applied);
      const auto &assets = package_assets(theme.candidate_skin);
      toolbar.set_image_skin(assets.toolbar_image, assets.toolbar_directory);
    }
    // 中英文切换提示，穿工具栏的配色，按 `show_app_logo` 画不画 logo；尺寸是自己的固定紧凑尺寸，不跟工具栏的字号和缩放。建不出窗口时记一条诊断，Server 照常服务输入，和工具栏失败时一样。
    std::optional<InputModeHudWindow> mode_hud;
    try {
      mode_hud.emplace();
      mode_hud->set_palette(toolbar_surface_palette(toolbar_dark_applied));
      mode_hud->set_show_logo(input_mode_hud_logo->load(std::memory_order_acquire));
    } catch (const std::exception &) {
      mode_hud.reset();
      notice("Input mode HUD unavailable; continuing without it");
    }
    bool mode_hud_failure_reported = false;
    // 应用例外按焦点客户端的进程查，结果留到换客户端为止，免得每一轮都去开进程句柄。
    uint32_t mode_rule_pid = 0;
    std::optional<bool> mode_rule;
    // The voice overlay draws the theme too, in its own light/dark mode, as the tray menu does.
    bool voice_dark_applied = !surface_theme_is_light(
        voice_theme->load(std::memory_order_acquire), system_dark);
    uint64_t voice_theme_applied = candidate_theme_generation;
    voice_overlay.set_palette(surface_palette(voice_dark_applied));
    toolbar.set_scale(config.floating_toolbar_scale);
    toolbar.set_font_size(config.floating_toolbar_font_size);
    toolbar.set_items(config.floating_toolbar_items);
    // 共享偏好里的切换输入方案、手写、语音按钮和 logo 开关不在启动配置里。第一份偏好快照要等偏好监视器发布，这里先按已经读到的偏好画，免得工具栏先以旧的按钮组出现、随即变宽。
    if (const auto settings =
            floating_toolbar_settings(prepared.at("value").at("preferences")))
      toolbar.set_settings(*settings);
    // 生产 Server 的位置记在状态目录的单独文件里（FloatingToolbarPosition.h），预览实例仍写在自己的配置文件里。
    const auto toolbar_position_path = config.state_root / floating_toolbar_position_file;
    if (production)
      if (const auto stored = read_private_file(toolbar_position_path, 4096))
        if (const auto position = parse_floating_toolbar_position(*stored)) {
          config.floating_toolbar_x = position->x;
          config.floating_toolbar_y = position->y;
        }
    if (config.floating_toolbar_x && config.floating_toolbar_y)
      toolbar.set_position(POINT{*config.floating_toolbar_x, *config.floating_toolbar_y});
    if (production) {
      toolbar.set_position_changed([toolbar_position_path](POINT position) {
        try {
          write_document_atomic(
              toolbar_position_path,
              serialize_floating_toolbar_position(
                  {static_cast<int>(position.x), static_cast<int>(position.y)}));
        } catch (...) {
          // 写不进去只是下次启动回到默认位置，不能因此停掉输入服务。
        }
      });
    } else {
      toolbar.set_position_changed([&document, &config_path](POINT position) {
        try {
          auto updated = nlohmann::json::parse(document);
          updated["floating_toolbar_x"] = position.x;
          updated["floating_toolbar_y"] = position.y;
          const auto serialized = updated.dump();
          write_document_atomic(config_path, serialized);
          document = serialized;
        } catch (...) {
          // A transient write failure must not tear down the input server.
        }
      });
    }
    toolbar.set_active_reader([&] { return server.mode_active(); });
    toolbar.set_character_set_reader([traditional_output] {
      return std::optional<bool>(
          traditional_output->load(std::memory_order_acquire));
    });
    const ShellLaunchContext shell_context =
        server_shell_context(config.state_root, config_path, production);
    const auto launch_shell = [&](const ShellSurfaceRequest &request) {
      const auto executable =
          shell_executable(shell_directory, configured_shell, request);
      return executable && launch_shell_surface(*executable, request, shell_context);
    };
    // 首次准备运行配置后立即打开设置首页。安装器只负责安装文件和启动 Server，
    // 如果这里不接上，Windows 用户必须自己从开始菜单找到设置窗口，输入法的首次设置
    // 就没有完成闭环。设置窗口顶部会继续显示“去添加/设为默认”的状态卡；已有状态的
    // Server 启动（包括 TSF 按需拉起）不重复打扰用户。
    if (prepared_now && settings_request)
      (void)launch_shell(*settings_request);
    // 表情和屏幕键盘先打开原生面板宿主。宿主文件缺失或进程创建失败时，打开系统表情面板（Win+.）或屏幕键盘（osk.exe）。
    const auto open_emoji = [&] {
      const auto request = shell_surface_request(TrayMenuCommand::OpenEmojiPanel);
      return (request && launch_shell(*request)) || open_system_emoji_panel();
    };
    const auto open_screen_keyboard = [&] {
      const auto request = shell_surface_request(TrayMenuCommand::OpenKeyboardPanel);
      return (request && launch_shell(*request)) || open_system_screen_keyboard();
    };
    toolbar.set_character_set_action([&] {
      (void)character_set_clicks.submit(CharacterSetClick{{}, reinterpret_cast<uintptr_t>(GetForegroundWindow())});
    });
    toolbar.set_shell_available(settings_shell.has_value(), handwriting_available);
    toolbar.set_settings_action([&] {
      const auto request = shell_surface_request(TrayMenuCommand::OpenSettings);
      if (request) (void)launch_shell(*request);
    });
    toolbar.set_emoji_action([&] { (void)open_emoji(); });
    toolbar.set_keyboard_action([&] { (void)open_screen_keyboard(); });
    toolbar.set_handwriting_action([&] {
      if (handwriting_available) (void)launch_shell(*handwriting_request);
    });
    // 与托盘的语音一行和语音快捷键的切换走同一个会话：没在录就开始，在录就结束。
    toolbar.set_voice_action([&] { (void)voice->toggle(); });
    TrayMenuCapabilities menu_capabilities;
    menu_capabilities.emoji_panel = true;
    // 手写模型只认汉字，不提供手写的版本（日文、越南文和藏文版）托盘菜单里没有手写，安装包里也没有手写模型。
    menu_capabilities.handwriting_panel = handwriting_available;
    menu_capabilities.keyboard_panel = true;
    menu_capabilities.voice_input = true;
    menu_capabilities.settings = settings_shell.has_value();
    menu_capabilities.cloud_clipboard = cloud_clipboard_available;
    menu_capabilities.cloud_dictionary = cloud_dictionary_request &&
        shell_executable(shell_directory, {}, *cloud_dictionary_request).has_value();
    menu_capabilities.vocabulary_panel = vocabulary_request &&
        shell_executable(shell_directory, {}, *vocabulary_request).has_value();
    menu_capabilities.cantonese = language_dictionaries.cantonese;
    menu_capabilities.zhuyin = language_dictionaries.zhuyin;
    menu_capabilities.stroke = language_dictionaries.stroke;
    const auto themes = theme_catalog();
    // 托盘主题页的行，目录在 Server 运行期间不变，读一次。
    std::vector<TrayMenuTheme> theme_rows;
    for (auto &[id, title] : theme_catalog_entries(themes))
      theme_rows.push_back({std::move(id), std::move(title)});
    // 托盘卡片和悬浮工具栏的两个弹出菜单（切换输入方案、右键实用菜单）共用这一个命令处理和这一份状态，所以同一行从哪里点都走同一条路径。
    const auto tray_command = [&](TrayMenuCommand command) -> bool {
          const auto command_foreground = reinterpret_cast<uintptr_t>(GetForegroundWindow());
          // The mode rows send what the toolbar button for the same mode sends, to the focused TIP, through the same worker. The card never takes focus, so the session the rows were drawn for is still the focused one.
          if (tray_menu_mode_row(command)) {
            const auto view = server.mode_view();
            if (!view)
              return false;
            const auto request = tray_menu_mode_command(
                command, view->chinese, view->fullwidth,
                view->chinese_punctuation,
                english_state.snapshot(view->lease).value_or(false));
            if (!request.known)
              return false;
            if (!request.mode)
              return true;
            return mode_clicks.submit(ModeClick{view->lease, *request.mode});
          }
          // Stored preferences go through the revisioned store the settings app uses, and are published here at once, as the toolbar row does, so a card reopened before the file monitor reports the change does not show the old value.
          if (command == TrayMenuCommand::ToggleTranslations) {
            bool current = true;
            {
              std::lock_guard<std::mutex> lock(*tray_preferences_mutex);
              current = tray_preferences->translations;
            }
            bool next = !current;
            if (!toggle_stored_flag(config.state_root, nullptr,
                                    "candidate_translations", current, next))
              return false;
            std::lock_guard<std::mutex> lock(*tray_preferences_mutex);
            tray_preferences->translations = next;
            hud_feedback.publish(translations_hud(next), {}, command_foreground);
            return true;
          }
          if (const char *scheme = tray_menu_scheme(command)) {
            bool changed = false;
            if (!store_input_scheme(config.state_root, scheme, changed))
              return false;
            std::lock_guard<std::mutex> lock(*tray_preferences_mutex);
            tray_preferences->scheme = scheme;
            if (changed)
              hud_feedback.publish(scheme_hud(*tray_preferences), {}, command_foreground);
            return true;
          }
          // 工具栏右键菜单的「隐藏悬浮状态栏」和托盘的工具栏开关写同一个偏好，与 macOS 一样把开关记成关，重启后也不再出现。
          if (command == TrayMenuCommand::ToggleFloatingToolbar ||
              command == TrayMenuCommand::HideFloatingToolbar) {
            if (command == TrayMenuCommand::HideFloatingToolbar && !toolbar_visible)
              return true;
            // Write it back, so the choice survives a restart and the settings
            // page and this row cannot disagree. A store that refuses the write
            // leaves the row unhandled rather than showing a state that was
            // never saved.
            bool next = !toolbar_visible;
            if (!toggle_stored_flag(config.state_root, "floating_toolbar",
                                    "enabled", toolbar_visible, next))
              return false;
            // Publish immediately as well as writing the store: the file
            // monitor reports the change a moment later, and the refresh loop
            // reads this flag, so without it the toolbar would flip back until
            // the monitor caught up.
            toolbar_enabled->store(next, std::memory_order_release);
            toolbar_visible = next;
            if (!toolbar_visible)
              toolbar.hide();
            return true;
          }
          if (command == TrayMenuCommand::ToggleVoiceInput)
            return voice->toggle();
          if (command == TrayMenuCommand::OpenEmojiPanel)
            return open_emoji();
          if (command == TrayMenuCommand::OpenKeyboardPanel)
            return open_screen_keyboard();
          if (command == TrayMenuCommand::OpenSystemEmoji)
            return open_system_emoji_panel();
          if (command == TrayMenuCommand::OpenWebsite)
            return open_web_page(toolbar_website_url);
          if (command == TrayMenuCommand::OpenPromotion) {
            constexpr wchar_t text[] = L"水杉输入法\n一款博采众长的输入法，目前正在广纳言路，茁壮成长中\n官网：https://msime.app/\nGit 项目：https://github.com/metasequoiaime/msime";
            return msimeui::NativeTextInputTarget::Capture().Insert(text);
          }
          // 繁体输出和工具栏的简繁按钮、Ctrl+Shift+F 走同一个工作线程，翻转存储的 traditional_chinese_output。
          if (command == TrayMenuCommand::ToggleTraditionalOutput)
            return character_set_clicks.submit(CharacterSetClick{{}, command_foreground});
          // 英文候选模式按 TIP 报告的状态进入或退出 Engine 的英文模式，规则和 TIP 的 Ctrl+Shift+E 相同（tray_menu_dedicated_english_action）。
          if (command == TrayMenuCommand::ToggleDedicatedEnglish) {
            const auto view = server.mode_view();
            if (!view)
              return false;
            std::string scheme;
            {
              std::lock_guard<std::mutex> lock(*tray_preferences_mutex);
              scheme = tray_preferences->scheme;
            }
            const auto action = tray_menu_dedicated_english_action(
                view->chinese, english_state.snapshot(view->lease).value_or(false),
                scheme);
            if (action == TrayMenuEnglishAction::Unavailable)
              return false;
            return english_switches.submit(DedicatedEnglishSwitch{
                view->lease, action == TrayMenuEnglishAction::Enter});
          }
          // 焦点在密码框里时不打开云剪贴板，响一声，卡片留着，和 macOS 在安全输入期间拒绝一样。等 UI Automation 最多 250 毫秒。
          if (command == TrayMenuCommand::OpenCloudClipboard &&
              !cloud_clipboard_may_open(
                  focused_field_kind(std::chrono::milliseconds(250)))) {
            MessageBeep(MB_OK);
            return false;
          }
          const auto request = shell_surface_request(command);
          // Report only what was observed: a row that could not start the
          // shell stays unhandled, so the menu does not close on a promise.
          return request && launch_shell(*request);
    };
    const auto tray_state = [&] {
          TrayMenuState state;
          state.floating_toolbar = toolbar_visible;
          if (const auto view = server.mode_view()) {
            state.chinese = view->chinese;
            state.fullwidth = view->fullwidth;
            state.chinese_punctuation = view->chinese_punctuation;
            state.dedicated_english =
                english_state.snapshot(view->lease).value_or(false);
          }
          {
            std::lock_guard<std::mutex> lock(*tray_preferences_mutex);
            state.translations = tray_preferences->translations;
            state.scheme = tray_preferences->scheme;
            state.shuangpin_profile = tray_preferences->shuangpin_profile;
            state.wubi_profile = tray_preferences->wubi_profile;
            state.language_hint = tray_preferences->language_hint;
            state.character_set_shortcut = tray_preferences->character_set_shortcut;
            state.punctuation_locked = tray_preferences->punctuation_locked;
          }
          state.traditional_output =
              traditional_output->load(std::memory_order_acquire);
          // candidate_theme_values keeps global_theme only when it is a string.
          state.theme = current_candidate_theme.value("global_theme", std::string("system"));
          state.theme_title = theme_catalog_title(themes, state.theme);
          state.themes = theme_rows;
          return state;
    };
    // 托盘卡片另外带上今日待复习：只有卡片列「背单词」一行，悬浮工具栏的方案菜单也取 tray_state，不必为它读进度。候选窗开着就是在组字，这时不读也不列。
    const auto tray_card_state = [&] {
          auto state = tray_state();
          const auto shown = server.candidate_view();
          state.composing = shown && shown->visible;
          if (!state.composing && menu_capabilities.vocabulary_panel)
            state.vocabulary_due = vocabulary_due_count(config.state_root, shell_directory);
          return state;
    };
    startup_stage = "tray_menu";
    TrayMenuWindow tray(menu_capabilities, tray_command, tray_card_state);
    // 主题页的一行写存储的 global_theme；偏好监视器随后把新主题发布给候选窗、工具栏和这张卡片。只接受目录里有的主题。
    tray.set_theme_action([&](const std::string &theme) {
      const bool listed = std::any_of(
          theme_rows.begin(), theme_rows.end(),
          [&](const TrayMenuTheme &row) { return row.id == theme; });
      return listed && store_global_theme(config.state_root, theme);
    });
    // 悬浮工具栏的两个弹出菜单，画法与托盘卡片相同。方案菜单只放「输入方案」那一组行，缺词典跑不起来的方案不列出，与 macOS 工具栏的方案菜单一样；右键菜单是 macOS 设置按钮的实用菜单。
    TrayMenuWindow scheme_menu(
        [&] { return tray_menu_scheme_items(menu_capabilities, tray_state(), true); },
        tray_command);
    TrayMenuWindow utility_menu(
        [&] { return toolbar_utility_menu_items(menu_capabilities); }, tray_command);
    // 弹出菜单和托盘卡片一样不抢焦点，靠下面的循环轮询指针决定何时收起（tray_menu_dismissal）。`dismissed_at` 记下轮询收起它的时刻：在打开它的按钮上再按一下时，按下那一刻轮询已经把它收起，松开时不应当又把它打开。
    struct ToolbarPopup {
      TrayMenuWindow &menu;
      uint64_t shown_at = 0;
      uint64_t pointer_left_at = 0;
      uint64_t dismissed_at = 0;
      HWND foreground = nullptr;
    };
    ToolbarPopup scheme_popup{scheme_menu};
    ToolbarPopup utility_popup{utility_menu};
    // The menu follows the global theme in its own light/dark mode, like the toolbar.
    bool menu_dark_applied = !surface_theme_is_light(
        menu_theme->load(std::memory_order_acquire), system_dark);
    uint64_t menu_theme_applied = candidate_theme_generation;
    tray.set_palette(tray_menu_palette(surface_palette(menu_dark_applied)));
    // 再按一次打开它的按钮就收起；刚被轮询收起的不立刻重开。打开时取菜单当前的明暗配色，另一个弹出菜单和托盘卡片先收起。
    const auto toggle_popup = [&](ToolbarPopup &popup, ToolbarPopup &other,
                                  const ToolbarMenuAnchor &anchor) {
      const uint64_t now = GetTickCount64();
      if (popup.menu.visible()) {
        popup.menu.hide();
        return;
      }
      if (now - popup.dismissed_at < tray_menu_debounce_milliseconds)
        return;
      other.menu.hide();
      tray.hide();
      popup.menu.set_palette(tray_menu_palette(surface_palette(menu_dark_applied)));
      if (popup.menu.open_beside(anchor.center_x, anchor.top, anchor.bottom)) {
        popup.shown_at = now;
        popup.pointer_left_at = now;
        popup.foreground = GetForegroundWindow();
      }
    };
    toolbar.set_input_scheme_action([&](const ToolbarMenuAnchor &anchor) {
      toggle_popup(scheme_popup, utility_popup, anchor);
    });
    toolbar.set_context_menu_action([&](const ToolbarMenuAnchor &anchor) {
      toggle_popup(utility_popup, scheme_popup, anchor);
    });
    toolbar.set_hide_action([&] { (void)tray_command(TrayMenuCommand::HideFloatingToolbar); });
    // 空闲隐藏：按键（下面的维护钩子报告，加上 Server 经管道收到的按键）、在工具栏上按鼠标都重新计时。
    FloatingToolbarIdleTimer toolbar_idle;
    toolbar.set_activity_action([&] { toolbar_idle.note_input(GetTickCount64()); });
    // The Server is the Caps Lock authority: the TIP only sampled GetKeyState
    // at activation, so pressing Caps mid-session left its indicator stale.
    ModeAuthorityState mode_authority;
    // Seeded from the configured default, and marked as seeded so the first
    // client does not silently become the authority. 默认输入状态 is documented
    // as the state a new focus session starts in, so pushing it to the first
    // client is the behaviour that option promises.
    mode_authority.chinese =
        prepared.at("value").at("preferences")
            .value("default_ime_mode", std::string("chinese")) != "english";
    mode_authority.seeded = true;
    std::atomic<bool> caps_lock{(GetKeyState(VK_CAPITAL) & 1) != 0};
    msime::windows::RevisionFence caps_lock_revision;
    // Starts true: the Server is launched by the TIP, so the IME is active by
    // the time this runs, and waiting for the first edge would hide the toolbar
    // until the user switched focus once.
    std::atomic<bool> ime_active{true};
    // The language bar sends a right click over the Aux pipe; without a
    // listener the tray menu - and with it every shared-shell entry - is
    // unreachable. A failure here costs the menu, never the IME.
    TrayMenuMailbox tray_mailbox;
    // 选中文字造词（#11949）：Aux 线程只核对、限频、写请求，再把「打开新增词条」交给界面线程。拉起设置窗口要 CreateProcessW 加最多 1.5 秒的 WaitForInputIdle，放在 Aux 的单实例管道上会让这段时间里 TIP 发来的激活、键数统计和终端停用应答全部落空。只留最新一次，连发不会排队。
    std::atomic<bool> selection_word_launch{false};
    // Both statistics sinks below answer from this, never from the store: a key batch split over several Aux messages would otherwise have each message wait on the previous one's detached write for the store lock, past the DLL's 150 ms answer window. Declared before the listener so it outlives every sink call.
    const TypingStatisticsSwitch statistics_switch(
        [directory = config.state_root.u8string()] {
          return msime_client_typing_statistics_enabled(
              reinterpret_cast<const uint8_t *>(directory.data()),
              directory.size());
        },
        std::chrono::seconds(5));
    DWORD aux_error = ERROR_SUCCESS;
    const std::wstring aux_name =
        production ? FANY_IME_AUX_NAMED_PIPE : config.aux_pipe_name();
    auto aux = AuxListener::create(
        aux_name,
        [&tray_mailbox](const TrayMenuAnchor &anchor) {
          tray_mailbox.publish(anchor);
        },
        aux_error,
        [&selection_word_launch, wake_ui_thread, state_root = config.state_root,
         last_selection_word = std::make_shared<std::atomic<std::int64_t>>(0)](const std::wstring &message) {
          if (message == L"RestartServer") {
            restart_requested.store(true);
            stopping.store(true);
          }
          // 选中文字造词（#11949）：TIP 读到的选区交给设置窗口的「新增词条」。一秒内只开一次，按住快捷键或别的进程连发都不会刷出一串窗口。Win7 包的设置不预填，不把原文写进状态目录。
          if (const auto word = msime::windows::selection_word::parse_aux_message(message)) {
            const auto now = msime::windows::selection_word::now_ms();
            auto last = last_selection_word->load();
            if (now - last >= 1000 && last_selection_word->compare_exchange_strong(last, now) &&
                (windows7_client || msime::windows::selection_word::write_request(state_root, *word, now))) {
              selection_word_launch.store(true, std::memory_order_release);
              wake_ui_thread();
            }
          }
        },
        [&ime_active](AuxActivation activation) {
          ime_active.store(activation == AuxActivation::Activated,
                           std::memory_order_release);
        },
        // The DLL falls back to this when its Main-pipe deactivate write
        // fails, then polls for a literal "OK" for up to 150 ms - blocking the
        // sending TSF thread for that whole window when nobody answers. The
        // answer is only sent once the named client really is not focused
        // under that token, so an "OK" never reports a teardown that did not
        // happen.
        [&server](const AuxTerminalDeactivation &terminal) {
          return server.deactivate_terminal(terminal.client_id,
                                            terminal.focus_token);
        },
        // Dictionary maintenance runs in the settings process and needs the
        // exclusive lock every Engine session holds a share of. Releasing it
        // means dropping the sessions: the Engine has those files open, and
        // leaving it alive while they are swapped underneath would have it
        // reading a tree that no longer exists. The clients stay connected
        // and get a session back on resume.
        [&server](AuxDictionaryMaintenance request) {
          return request == AuxDictionaryMaintenance::Quiesce
                     ? server.quiesce_dictionaries()
                     : server.resume_dictionaries();
        },
        // Keys the TIP passed straight to the application - English mode, digits and punctuation the Engine declined - never reach a session, so the commit path cannot count them. The DLL batches them here instead. Refusing while statistics are off makes the DLL back off rather than keep sending characters nobody records.
        [statistics_directory = config.state_root.u8string(),
         &statistics_switch](const AuxTypingStatistics &batch) {
          if (!statistics_switch.enabled())
            return false;
          const int wide_size = static_cast<int>(batch.characters.size());
          const int size = WideCharToMultiByte(
              CP_UTF8, WC_ERR_INVALID_CHARS, batch.characters.data(), wide_size,
              nullptr, 0, nullptr, nullptr);
          if (size <= 0)
            return false;
          std::string text(static_cast<size_t>(size), '\0');
          if (WideCharToMultiByte(CP_UTF8, WC_ERR_INVALID_CHARS,
                                  batch.characters.data(), wide_size,
                                  text.data(), size, nullptr, nullptr) != size)
            return false;
          // A milestone's jingle stays quiet behind a full-screen application, as every other effect sound does.
          record_typing_statistics_async(
              statistics_directory, text,
              batch.english ? TypingSource::English : TypingSource::Unknown,
              foreground_mutes_typing_audio(GetForegroundWindow()));
          return true;
        },
        // Per-key press counts for the key heatmap. The DLL counts them because only it sees the scan code, and it buffers nothing until a probe is answered here, so refusing while statistics are off is what keeps every host process from counting at all. The ids are ASCII by the time the parser accepted them; which ones are canonical is the shared store's rule.
        [statistics_directory = config.state_root.u8string(),
         &statistics_switch](const AuxTypingKeys &batch) {
          if (!statistics_switch.enabled())
            return false;
          if (batch.counts.empty())
            return true;
          // Narrowed unit by unit, which is lossless only because the parser admitted nothing but ASCII; constructing std::string from wide iterators narrows implicitly, and MSVC's /WX rejects that (C4244).
          const auto ascii = [](const std::wstring &value) {
            std::string narrow;
            narrow.reserve(value.size());
            for (const wchar_t unit : value)
              narrow.push_back(static_cast<char>(unit));
            return narrow;
          };
          std::map<std::string, uint64_t> keys;
          for (const auto &[key, count] : batch.counts)
            keys.emplace(ascii(key), count);
          record_typing_keys_async(statistics_directory, ascii(batch.day), keys, ascii(batch.source));
          return true;
        },
        // TIP 交给应用的键：没有组字时的空格、回车、退格、数字这些不经过会话的按键路径，TIP 单独报来，排进输入队列出按键音、计入连击，不等它执行。按键音和打字特效都关着时不排、不回 "OK"，TIP 就停一阵不发。
        [&server, typing_feedback](const AuxKeySound &key) {
          if (!typing_feedback->load(std::memory_order_acquire))
            return false;
          server.passthrough_key(key.client_id, key.focus_token, key.key_class);
          return true;
        });
    // The fifth pipe: TIP diagnostics. The TIP has always produced batches on
    // it; nothing ever listened, so enabling diagnostic logging produced
    // nothing at all. Session-less like the Aux endpoint, because a TIP that
    // is failing to compose is exactly the one whose diagnostics matter.
    DWORD diagnostic_error = ERROR_SUCCESS;
    auto diagnostics = DiagnosticListener::create(
        FANY_IME_TSF_DIAGNOSTIC_NAMED_PIPE,
        [&diagnostic_log](const DiagnosticBatch &batch) {
          std::string header = "TSF diagnostics pid=" +
                               std::to_string(batch.source_process_id) +
                               " records=" + std::to_string(batch.record_count);
          // A gap in the log is worth saying out loud rather than leaving the
          // reader to wonder why the sequence jumps.
          if (batch.dropped_count)
            header += " dropped=" + std::to_string(batch.dropped_count);
          std::cerr << header << "\n" << batch.payload << "\n";
          diagnostic_log.tsf(header + "\r\n" + batch.payload);
        },
        diagnostic_error);
    if (!diagnostics)
      notice("TSF diagnostics unavailable; continuing without them");
    if (!aux)
      notice("Tray menu unavailable: language bar endpoint not started");
    // The four shortcuts the shared settings page documents. They must work
    // while another application has focus, so they sit on a low-level keyboard
    // hook rather than the TSF key sink.
    MaintenanceHotkeyController maintenance([&](MaintenanceHotkey hotkey) {
      // 几个版本的 Server 同时运行时，各自的低级键盘钩子都会看到这个按键，后装的钩子先看到，处理了就吞掉。焦点上的 TIP 属于别的版本时交给下一个钩子，让那个版本的 Server 处理；没有任何版本的模式活动时（焦点在别的输入法上，或 TIP 会话在崩溃后断开，正是要用重启快捷键的时候）谁先看到谁处理，不能都放过。只装一个版本时与引入版本之前相同。
      if (hotkey.action != MaintenanceAction::DeleteCandidate &&
          !server.mode_active() && other_edition_mode_active())
        return false;
      switch (hotkey.action) {
      case MaintenanceAction::Restart:
        restart_requested.store(true);
        stopping.store(true);
        return true;
      case MaintenanceAction::Stop:
        stop_requested.store(true);
        stopping.store(true);
        return true;
      case MaintenanceAction::ClearCache: {
        const auto foreground = reinterpret_cast<uintptr_t>(GetForegroundWindow());
        if (!server.reset_cache()) return false;
        hud_feedback.publish({L"缓存已清理", L"输入缓存已清理"}, {}, foreground);
        return true;
      }
      // 与工具栏和托盘的键盘入口走同一条路：共享应用不在或起不来时退回系统屏幕键盘 osk.exe。
      case MaintenanceAction::OpenScreenKeyboard:
        return open_screen_keyboard();
      case MaintenanceAction::DeleteCandidate: {
        // Only meaningful while a candidate list is on screen; otherwise the
        // stroke belongs to the focused application and must not be eaten.
        const auto view = server.candidate_view();
        if (!view || !view->visible || hotkey.slot >= view->candidates.size())
          return false;
        const auto &candidate = view->candidates[hotkey.slot];
        const bool removed = server.request_candidate_action(
                                 view->lease, candidate.session, candidate.generation,
                                 candidate.index, view->translation_page,
                                 CandidateAction::Remove) ==
                             CandidateActionRequestResult::Sent;
        // 与候选菜单的删除相同，记一次「我的词条」的本机改动。
        if (removed) {
          dictionary_sync->note_local_change();
          account_dictionary_sync.note_dictionary_change();
        }
        return removed;
      }
      }
      return false;
    },
    [&](bool caps) {
      // The Server owns the indicator; publish and let the loop deliver it, so
      // the hook callback never touches the transport.
      caps_lock.store(caps, std::memory_order_release);
      caps_lock_revision.mark_changed();
    },
    // 每次真实按键都让空闲隐藏的工具栏回来并重新计时，与 macOS 每个按键都唤醒工具栏一致。
    [&] { toolbar_idle.note_input(GetTickCount64()); });
    if (!maintenance.installed())
      notice("Maintenance shortcuts unavailable; continuing without them");
    uint64_t tray_shown_at = 0;
    uint64_t pointer_left_at = 0;
    HWND tray_foreground = nullptr;
    // Keep the operator-facing status truthful in both launch modes. The
    // managed Server uses the production TSF pipe, while the preview binary
    // uses an isolated endpoint; conflating them makes support logs suggest
    // that a preview instance is serving the installed input method.
    std::cout << (production ? "Production" : "Preview")
              << " Server running; candidate selection and mode controls enabled.\n";
    // 工具栏失败不结束 Server：它只是方便切换模式的附件，Server 记一条诊断、去掉工具栏继续服务输入。曾经它也在这个条件里，某台 Windows 11 上工具栏一失败 Server 就在启动后约 100 ms 退出，日志却只写了一句正常停止。
    bool toolbar_failure_reported = false;
    // 主桌面的前台呈现方式变化与 QUNS 耗时；候选窗的诊断由所属桌面线程汇总。
    auto logged_presentation = ForegroundPresentation::Windowed;
    bool quns_cost_logged = false;
    msime::windows::TsfConfigDeliveryTracker tsf_config_delivery;
    uint64_t caps_lock_applied_revision = 0;
    uint64_t caps_lock_session_applied_revision = 0;
    // 后台更新检查只在受管理的 Server 里做：预览实例是开发和测试用的，不该替用户联网，也不该弹通知。线程五分钟后第一次调用共享层，之后每小时一次（UpdateNotifier.h）；有新版本时弹一个临时的通知区域气泡，点它和托盘的「关于」一样打开设置窗口的「关于」页。记录放在本用户的目录（UpdateRecordDirectory.h）而不是状态根：安装后的状态根整台机器共用，几个用户共用一份「提醒过哪个构建」会让后登录的用户收不到通知。拿不到这个目录或建不出窗口时只记一条诊断，不影响输入。
    startup_stage = "update_notifier";
    std::optional<UpdateNotifier> update_notifier;
    if (production) {
      try {
        const auto record_directory = msime::windows::update_record_directory();
        if (record_directory.empty())
          throw std::runtime_error("Update record directory unavailable");
        UpdateNotifier::Options update_options;
        const auto record_directory_utf8 = record_directory.u8string();
        update_options.directory.assign(record_directory_utf8.begin(), record_directory_utf8.end());
#if defined(MSIME_WINDOWS7_CLIENT) && MSIME_WINDOWS7_CLIENT
        update_options.windows7 = true;
#endif
        update_options.architecture = std::string(update_build_architecture());
        update_options.version = MSIME_WINDOWS_VERSION;
        update_options.edition = MSIME_EDITION_ID;
        update_options.product_name = MSIME_EDITION_DISPLAY_NAME;
        update_options.channel = [update_channel] {
          std::lock_guard<std::mutex> lock(update_channel->first);
          return update_channel->second;
        };
        update_options.auto_download = [update_auto_download] {
          return update_auto_download->load(std::memory_order_acquire);
        };
        update_options.mirror = [update_mirror] {
          std::lock_guard<std::mutex> lock(update_mirror->first);
          return update_mirror->second;
        };
        update_options.open_about = [&] {
          const auto request = shell_surface_request(TrayMenuCommand::OpenAbout);
          return request && launch_shell(*request);
        };
        // 诊断日志有意不析构（见上面登记诊断出口处），工作线程在 Server 退出途中晚回来时写它也安全；不经过 notice，它是 wmain 里的局部变量。
        update_options.log = [log = &diagnostic_log](const std::string &line) { log->server(line); };
        update_notifier.emplace(std::move(update_options));
      } catch (const std::exception &) {
        update_notifier.reset();
        notice("Update notifier unavailable; continuing without background update checks");
      }
    }
    // 「我的词条」的自动同步同样只在受管理的 Server 里做（预览实例不替用户联网）。同步目录是本用户的 %LOCALAPPDATA%\<本版本的用户目录>\dictionary-sync（DictionarySyncDirectory.h），与设置窗口同一个，一个安装只有一份设备身份；不放状态根，那里整台机器共用、每个用户都能改。偏好里没配网盘时线程只是等着，不调用共享层。拿不到目录或起不了线程时只记一条诊断，不影响输入。
    startup_stage = "dictionary_sync";
    if (production) {
      try {
        const auto sync_directory = msime::windows::dictionary_sync_directory();
        if (sync_directory.empty())
          throw std::runtime_error("Dictionary sync directory unavailable");
        DictionarySyncWorker::Options sync_options;
        sync_options.host_options = prepared.at("value");
        const auto sync_directory_utf8 = sync_directory.u8string();
        sync_options.directory.assign(sync_directory_utf8.begin(), sync_directory_utf8.end());
        // 诊断日志有意不析构（见上面登记诊断出口处），工作线程在 Server 退出途中晚回来时写它也安全。
        sync_options.log = [log = &diagnostic_log](const std::string &line) { log->server(line); };
        dictionary_sync->start(std::move(sync_options));
      } catch (const std::exception &) {
        notice("Dictionary sync unavailable; continuing without automatic dictionary sync");
      }
    }
    startup_stage = "settings_sync";
    SettingsSyncWorker settings_sync;
    if (production && !settings_sync.start(true, prepared.at("value")))
      notice("Settings sync unavailable; continuing without automatic settings sync");
    if (production)
      account_dictionary_sync.start(anonymous_account_directory(), prepared.at("value"));
    startup_stage = "message_loop";
    while (!stopping.load() && server.failure() == ControllerFailure::None &&
           !candidates.failed() && !clicks.failed() && !pages.failed() &&
           !mode_clicks.failed() &&
           !character_set_clicks.failed() && !english_reads.failed() &&
           !english_switches.failed()) {
      if (!toolbar_failure_reported && toolbar.failed()) {
        toolbar_failure_reported = true;
        toolbar.hide();
        notice(component_failure("Floating toolbar", toolbar.failure_site()) +
               "; continuing without it");
      }
      MSG message{};
      // Bound each batch so a message flood cannot starve stop/focus polling.
      for (size_t i = 0;
           i < 64 && PeekMessageW(&message, nullptr, 0, 0, PM_REMOVE); ++i) {
        if (message.message == WM_QUIT) {
          stopping.store(true);
          break;
        }
        TranslateMessage(&message);
        DispatchMessageW(&message);
      }
      if (stopping.load())
        break;
      // 快捷键与托盘使用同一个云剪贴板入口。
      if (cloud_clipboard_requested->exchange(false, std::memory_order_acq_rel) &&
          menu_capabilities.cloud_clipboard)
        (void)tray_command(TrayMenuCommand::OpenCloudClipboard);
      voice_hotkeys.refresh();
      voice->maintain();
      voice_controller_dispatch.maintain();
      if (auto request = voice_controller_mailbox.take())
        request->complete(voice_controller_dispatch.dispatch(request->channel,
                                                             request->request));
      if (auto fonts = candidate_fonts->take())
        candidate_settings.fonts = *fonts;
      if (auto style = candidate_style->take())
        candidate_settings.style = *style;
      const auto next_candidate_layout = CandidateLayoutSettings::decode(
          candidate_layout->load(std::memory_order_acquire));
      candidate_settings.layout = next_candidate_layout;
      if (auto theme = candidate_theme->take()) {
        if (*theme != current_candidate_theme) {
          current_candidate_theme = std::move(*theme);
          resolved_themes.clear();
          skin_assets.clear();
          candidate_theme_dirty = true;
        }
      }
      const bool candidate_horizontal = next_candidate_layout.horizontal;
      const auto theme_now = GetTickCount64();
      if (candidate_theme_dirty || candidate_horizontal != candidate_horizontal_applied ||
          theme_now >= candidate_theme_check_at) {
        candidate_theme_check_at = theme_now + 500;
        system_dark = system_prefers_dark();
        // 被编辑的包重新解析：颜色经共享层，装饰图来自目录。浅色和深色两个槽位的包都监视，工具条、语音浮层和菜单按自己的明暗可能画其中任一个。
        const bool skin_resources_changed = candidate_skin_revision.changed(
            config.skin_directory,
            candidate_theme_packages(current_candidate_theme));
        if (skin_resources_changed) {
          resolved_themes.clear();
          skin_assets.clear();
        }
        const bool dark =
            candidate_theme_dark(current_candidate_theme, system_dark);
        if (candidate_theme_dirty || skin_resources_changed || dark != candidate_dark_applied ||
            candidate_horizontal != candidate_horizontal_applied) {
          const auto &theme = resolved_theme(dark, candidate_horizontal);
          // 面板图跟着明暗换（`light_source`），所以每次重新套用配色都重新选一次画布。
          const auto canvas = card_canvas(theme, dark);
          auto next_palette = card_canvas_palette(theme, dark, candidate_horizontal, canvas);
          auto keymap_palette = card_palette(theme, dark);
          if (config.candidate_selected_bar)
            next_palette.show_selected_bar = keymap_palette.show_selected_bar =
                *config.candidate_selected_bar;
          candidate_settings.palette = next_palette;
          candidate_settings.canvas = canvas;
          candidate_settings.keymap_palette = keymap_palette;
          if (skin_resources_changed || theme.candidate_skin != candidate_skin_applied) {
            const auto &assets = package_assets(theme.candidate_skin);
            ++candidate_settings.image_revision;
            candidate_settings.min_width = assets.min_width;
            candidate_settings.decoration = assets.decoration;
            candidate_settings.background = assets.background;
            candidate_settings.skin_radius = assets.corner_radius;
            candidate_settings.skin_layout = assets.layout;
            candidate_settings.skin_font = assets.font_family;
            candidate_settings.animation = assets.animation;
            notice_canvas_skin(theme.candidate_skin, assets, canvas);
            candidate_skin_applied = theme.candidate_skin;
          }
          candidate_dark_applied = dark;
          candidate_horizontal_applied = candidate_horizontal;
          if (auto id = applied_skin_statistics.observe(
                  current_candidate_theme.value("global_theme", std::string("system")),
                  theme.candidate_skin))
            record_skin_statistics_async(config.state_root.u8string(), *id);
          candidate_theme_dirty = false;
          ++candidate_settings.appearance_revision;
          ++candidate_theme_generation;
        }
      }
      // 前台和它的呈现方式每轮只算一次：候选窗的兜底定位、独占抑制、锁存、置顶和工具栏的全屏判断都用这一份。
      const HWND foreground = GetForegroundWindow();
      std::optional<uint64_t> quns_microseconds;
      const auto presentation = foreground_presentation(
          foreground, GetTickCount64(),
          quns_cost_logged ? nullptr : &quns_microseconds);
      if (quns_microseconds) {
        quns_cost_logged = true;
        notice("Foreground QUNS query took " +
               std::to_string(*quns_microseconds) + " us");
      }
      if (presentation != logged_presentation) {
        logged_presentation = presentation;
        notice(std::string("Foreground presentation: ") +
               foreground_presentation_name(presentation));
      }
      for (auto &line : candidates.take_diagnostics())
        notice(std::move(line));
      // The settings page may have published a new value since the last pass.
      toolbar_visible = toolbar_enabled->load(std::memory_order_acquire);
      if (auto settings = toolbar_settings->take())
        toolbar.set_settings(*settings);
      if (mode_hud)
        mode_hud->set_show_logo(input_mode_hud_logo->load(std::memory_order_acquire));
      if (const bool dark = !surface_theme_is_light(
              voice_theme->load(std::memory_order_acquire), system_dark);
          dark != voice_dark_applied || voice_theme_applied != candidate_theme_generation) {
        voice_dark_applied = dark;
        voice_theme_applied = candidate_theme_generation;
        voice_overlay.set_palette(surface_palette(dark));
      }
      if (const bool dark = !surface_theme_is_light(
              menu_theme->load(std::memory_order_acquire), system_dark);
          dark != menu_dark_applied || menu_theme_applied != candidate_theme_generation) {
        menu_dark_applied = dark;
        menu_theme_applied = candidate_theme_generation;
        tray.set_palette(tray_menu_palette(surface_palette(dark)));
      }
      if (const bool dark = !surface_theme_is_light(
              toolbar_theme->load(std::memory_order_acquire), system_dark);
          dark != toolbar_dark_applied || toolbar_theme_applied != candidate_theme_generation) {
        toolbar_dark_applied = dark;
        toolbar_theme_applied = candidate_theme_generation;
        toolbar.set_palette(toolbar_surface_palette(dark));
        const auto &theme = resolved_theme(dark, candidate_horizontal_applied);
        const auto &assets = package_assets(theme.candidate_skin);
        toolbar.set_image_skin(assets.toolbar_image, assets.toolbar_directory);
        if (mode_hud)
          mode_hud->set_palette(toolbar_surface_palette(dark));
      }
      // The toolbar is topmost, so without this it floats over full-screen
      // video and presentations. ShouldShowFloatingToolbar was ported long ago
      // but nothing ever supplied its fullscreen argument, leaving the whole
      // predicate dead outside its unit test.
      // Push the TSF-local settings whenever they changed, so turning smart
      // punctuation off takes effect on the text being typed now.
      const auto current_tsf_config_revision = tsf_config_revision->snapshot();
      const auto current_tsf_tickets = server.current_tsf_tickets();
      if (tsf_config_delivery.needs_send(current_tsf_config_revision, current_tsf_tickets)) {
        // 配置属于每条已注册的 TSF 管道，不依赖当前是否已经建立焦点会话。
        // 开始菜单、搜索框等宿主可能在 mode_view() 为空时先完成注册；若在这里等待焦点，TIP 会一直保留编译时默认值。
        msime::windows::TsfLocalConfig pending;
        {
          std::lock_guard<std::mutex> lock(*tsf_config_mutex);
          pending = *tsf_config;
        }
        if (server.send_tsf_config(pending) &&
            tsf_config_revision->is_current(current_tsf_config_revision))
          tsf_config_delivery.mark_sent(current_tsf_config_revision, current_tsf_tickets);
      }
      // One CN/EN state follows the user between applications when the scope
      // is global. Each TSF client keeps its own mode, so a newly focused one
      // reports whatever it holds and the Server pushes its own back.
      // 应用例外排在作用域前面：焦点进入有规则的应用时推规则里的模式。
      {
        const auto view = server.mode_view();
        const bool focused = view.has_value() && view->chinese.has_value();
        const uint64_t client = focused ? view->lease.transport.client : 0;
        const uint32_t app = focused ? client_pid(view->lease.transport) : 0;
        // 焦点令牌是每个 TIP 线程自己数的，两个应用常拿着同一个数字，所以按客户端和令牌一起认会话。
        if (focused && (client != mode_authority.client ||
                        view->lease.token != mode_authority.session || app != mode_rule_pid)) {
          mode_rule_pid = app;
          mode_rule.reset();
          if (const auto process = process_image_base_name(app)) {
            std::lock_guard<std::mutex> lock(app_mode_rules->first);
            mode_rule = AppInputModeRuleFor(app_mode_rules->second, *process);
          }
        }
        const auto decision = mode_authority_step(
            mode_authority, mode_scope_global->load(std::memory_order_acquire),
            focused, client, view ? view->lease.token : 0,
            view && view->chinese ? *view->chinese : true, app,
            focused ? mode_rule : std::nullopt);
        mode_authority = decision.next;
        // 事务锁正忙（这个客户端的激活或按键正在处理）时 request_mode 什么也不发；记下来下一轮重推，不留着一个没发出去的「已推送」。
        if (decision.push && view &&
            server.request_mode(view->lease, decision.push_chinese ? WorkerMode::Chinese
                                                                   : WorkerMode::English) !=
                ModeRequestResult::Sent)
          mode_authority = mode_authority_push_failed(mode_authority);
        // mode_view 也会因锁忙返回空，仍有活动会话时留到下一轮校验，不能误当失焦丢掉提示。
        std::optional<InputStateHudText> feedback;
        if (view || !server.mode_active())
          feedback = hud_feedback.take(view ? std::optional<FocusLease>(view->lease) : std::nullopt,
                                       reinterpret_cast<uintptr_t>(foreground));
        const bool language_switch = !feedback && decision.user_changed && view && view->chinese;
        if (language_switch) {
          std::lock_guard lock(*tray_preferences_mutex);
          feedback = input_language_hud(*view->chinese, tray_preferences->scheme);
        }
        if (mode_hud && should_show_input_mode_hud(
                input_mode_hud_enabled->load(std::memory_order_acquire) ||
                    (feedback && feedback->answers_action),
                feedback.has_value(),
                presentation != ForegroundPresentation::Windowed)) {
          auto caret = InputModeHudWindow::system_caret(foreground);
          if (!caret)
            if (const auto shown = server.candidate_view();
                view &&
                shown && shown->lease.token == view->lease.token &&
                shown->lease.epoch == view->lease.epoch &&
                same_ticket(shown->lease.transport, view->lease.transport) &&
                shown->caret_anchor_known) {
              const long line = MulDiv(20, static_cast<int>(msime::windows::compat::system_dpi()), USER_DEFAULT_SCREEN_DPI);
              caret = HudRect{shown->caret_anchor_x, shown->caret_anchor_y - line,
                              shown->caret_anchor_x + 1, shown->caret_anchor_y};
            }
          if (!language_switch || input_language_hud_target(
                  foreground, caret && input_mode_hud_usable_caret(*caret)))
            mode_hud->show(std::move(*feedback), caret, foreground);
        }
        if (mode_hud && mode_hud->failed() && !mode_hud_failure_reported) {
          mode_hud_failure_reported = true;
          notice(component_failure("Input mode HUD", mode_hud->failure_site()) +
                 "; continuing without it");
        }
      }
      candidate_settings.follow_cursor =
          follow_cursor->load(std::memory_order_acquire);
      candidate_settings.game_anchor_top =
          game_anchor_top->load(std::memory_order_acquire);
      candidate_settings.mouse_wheel =
          candidate_mouse_wheel->load(std::memory_order_acquire);
      candidate_settings.keymap_enabled = shuangpin_keymap_enabled->load(std::memory_order_acquire);
      candidates.publish(candidate_settings);
      // 语言按钮在 Caps Lock 开着时显示 'A'，日文模式显示 日，韩文模式显示 한，粤拼、注音、越南文、藏文、笔画分别显示 粤、注、越、ཀ、笔（任务栏语言栏图标的藏文仍是「藏」），引擎自己的英文模式显示不带下划线的 "En"，所以它要跟随这些状态。Caps Lock 开着时显示 中 会让用户误判下一个字母键的作用。
      {
        ToolbarLanguageState language;
        language.caps_lock = caps_lock.load(std::memory_order_acquire);
        if (const auto view = server.mode_view()) {
          language.dedicated_english = english_state.snapshot(view->lease).value_or(false);
          const auto now = GetTickCount64();
          if (now >= english_read_at && english_reads.submit(view->lease))
            english_read_at = now + 250;
        }
        {
          std::lock_guard<std::mutex> lock(*tsf_config_mutex);
          language.mode = tsf_config->input_mode;
          // The TIP's V-mode key rule follows the focused session's English mode (Ctrl+Shift+E, the toolbar exit, a focus change): the next pass pushes the trigger frame again.
          if (tsf_config->dedicated_english != language.dedicated_english) {
            tsf_config->dedicated_english = language.dedicated_english;
            tsf_config_revision->mark_changed();
          }
        }
        // 正在运行的方案：语言按钮在双拼和五笔下显示 双 和 五，悬停提示带上方案名。
        {
          std::lock_guard<std::mutex> lock(*tray_preferences_mutex);
          language.scheme = msime::windows::scheme::scheme_from_name(tray_preferences->scheme);
          toolbar.set_scheme_title(toolbar_scheme_title(tray_preferences->scheme,
                                                        tray_preferences->shuangpin_profile,
                                                        tray_preferences->wubi_profile));
        }
        toolbar.set_language_state(language);
      }
      const auto current_caps_lock_revision = caps_lock_revision.snapshot();
      if (current_caps_lock_revision != caps_lock_session_applied_revision) {
        const bool enabled = caps_lock.load(std::memory_order_acquire);
        if (server.set_caps_lock(enabled) &&
            caps_lock_revision.is_current(current_caps_lock_revision))
          caps_lock_session_applied_revision = current_caps_lock_revision;
      }
      if (current_caps_lock_revision != caps_lock_applied_revision) {
        if (const auto view = server.mode_view()) {
          const bool enabled = caps_lock.load(std::memory_order_acquire);
          if (server.send_caps_lock(view->lease, enabled) &&
              caps_lock_revision.is_current(current_caps_lock_revision))
            caps_lock_applied_revision = current_caps_lock_revision;
        }
      }
      const bool fullscreen = presentation != ForegroundPresentation::Windowed;
      // 临时失焦（如 Win+.）时模式快照会读空，但会话仍在。只有真正停用或断开后才收起工具栏和菜单。
      const bool ime_now_active =
          ime_active.load(std::memory_order_acquire) && server.mode_active();
      const bool show_toolbar = ShouldShowFloatingToolbar(
          toolbar_visible, fullscreen, ime_now_active);
      // 工具栏的弹出菜单开着时用户正在用它，不算空闲。
      if (scheme_menu.visible() || utility_menu.visible())
        toolbar_idle.note_input(GetTickCount64());
      // 钩子看不到的按键（屏幕键盘等注入的按键、发往提权窗口的按键、钩子没装上）只要经过了 Server，也让工具栏回来。
      toolbar_idle.note_key_activity(ServerKeyActivity::instance().count(), GetTickCount64());
      const bool toolbar_idle_hidden =
          toolbar_idle.idle_hidden(GetTickCount64(), toolbar_visible && ime_now_active);
      toolbar.refresh(show_toolbar && !toolbar_idle_hidden);
      // 工具栏不在了，从它弹出的菜单也不该留着。
      if (!show_toolbar) {
        scheme_menu.hide();
        utility_menu.hide();
      }
      // 与托盘、工具栏打开设置一样在界面线程拉起窗口；没拉起来就删掉刚写的请求。
      if (selection_word_launch.exchange(false, std::memory_order_acq_rel) &&
          !launch_shell(ShellSurfaceRequest{{}, std::string(msime::windows::selection_word::route_page)}) &&
          !windows7_client)
        msime::windows::selection_word::discard_request(config.state_root);
      // The listener thread owns no window; the anchor is applied here, on the
      // thread that created the tray card.
      const uint64_t now = GetTickCount64();
      if (const auto anchor = tray_mailbox.take()) {
        switch (tray_menu_request_action(tray.visible(), now, tray_shown_at)) {
        case TrayMenuRequestAction::Show: {
          // The reference presenter resolves its theme on every opening.
          // Sample Windows now rather than relying on the periodic candidate
          // theme check, so a menu opened immediately after a system theme
          // change never flashes the previous palette.
          const bool dark = !surface_theme_is_light(
              menu_theme->load(std::memory_order_acquire),
              system_prefers_dark());
          if (dark != menu_dark_applied ||
              menu_theme_applied != candidate_theme_generation) {
            menu_dark_applied = dark;
            menu_theme_applied = candidate_theme_generation;
            tray.set_palette(tray_menu_palette(surface_palette(dark)));
          }
          if (tray.open(anchor->center_x, anchor->top)) {
            tray_shown_at = now;
            pointer_left_at = now;
            tray_foreground = GetForegroundWindow();
          }
          break;
        }
        case TrayMenuRequestAction::Hide:
          tray.hide();
          break;
        case TrayMenuRequestAction::None:
          break;
        }
      }
      if (tray.visible()) {
        const bool inside = tray.pointer_inside();
        if (inside)
          pointer_left_at = now;
        // 用键盘导航时指针多半停在卡片外的托盘图标上，按键也算在用卡片，不按闲置收起。
        pointer_left_at = (std::max)(pointer_left_at, tray.keyboard_activity());
        const bool button_down =
            (GetAsyncKeyState(VK_LBUTTON) | GetAsyncKeyState(VK_RBUTTON)) &
            0x8000;
        if (tray_menu_dismissal(true, now, tray_shown_at, pointer_left_at,
                                inside, button_down != 0,
                                GetForegroundWindow() != tray_foreground))
          tray.hide();
      }
      for (auto *popup : {&scheme_popup, &utility_popup}) {
        if (!popup->menu.visible())
          continue;
        const bool inside = popup->menu.pointer_inside();
        if (inside)
          popup->pointer_left_at = now;
        // 和托盘卡片一样，用键盘导航时指针多半还停在打开它的工具栏按钮上，按键也算在用菜单。
        popup->pointer_left_at =
            (std::max)(popup->pointer_left_at, popup->menu.keyboard_activity());
        const bool button_down =
            (GetAsyncKeyState(VK_LBUTTON) | GetAsyncKeyState(VK_RBUTTON)) & 0x8000;
        if (tray_menu_dismissal(true, now, popup->shown_at, popup->pointer_left_at,
                                inside, button_down != 0,
                                GetForegroundWindow() != popup->foreground)) {
          popup->menu.hide();
          popup->dismissed_at = now;
        }
      }
      if (instance)
        instance->publish_mode_active(server.mode_active());
      if (MsgWaitForMultipleObjectsEx(0, nullptr, 50, QS_ALLINPUT,
                                      MWMO_INPUTAVAILABLE) == WAIT_FAILED)
        throw std::runtime_error("Candidate message wait failed");
    }
    // 先停后台更新检查：它最多等两秒，正在联网时放手让线程自己结束，不拖住下面的停机。
    if (update_notifier)
      update_notifier->stop();
    // 自动同步同理：正在联网时最多等两秒，之后放手。
    dictionary_sync->stop();
    settings_sync.stop();
    account_dictionary_sync.stop();
    candidates.stop();
    for (auto &line : candidates.take_diagnostics())
      notice(std::move(line));
    // Stop I/O first; it invalidates queued work without waiting for this
    // thread. Retire the matching review before Server/focus teardown.
    if (voice_controller)
      voice_controller->stop();
    voice_controller_dispatch.retire();
    toolbar.hide();
    // Stop the listener and close the mailbox before the window goes away, so a
    // late anchor cannot reach a card that is being destroyed.
    if (aux)
      aux->stop();
    tray_mailbox.stop();
    tray.hide();
    clicks.request_stop();
    character_set_clicks.request_stop();
    mode_clicks.request_stop();
    english_reads.request_stop();
    english_switches.request_stop();
    server.stop();
    clicks.stop();
    character_set_clicks.stop();
    mode_clicks.stop();
    english_reads.stop();
    english_switches.stop();
    // Every way out of the message loop is a normal end of this session.
    msime::telemetry::end();
    if (restart_requested.load()) {
      diagnostic_log.server("Server stopping: restart requested");
      return msime::windows::watchdog::restart_exit_code;
    }
    if (stop_requested.load()) {
      diagnostic_log.server("Server stopping: stop requested");
      return msime::windows::watchdog::stop_exit_code;
    }
    // 每个能结束主循环的组件都要在这一行里点名，否则日志只说"有组件失败"，无从查起。翻页曾经结束主循环却被记成正常停止。
    std::vector<std::string> failures;
    if (const auto failure = server.failure(); failure != ControllerFailure::None)
      failures.push_back(std::string("session controller failed (") +
                         controller_failure_name(failure) + ")");
    if (candidates.failed())
      failures.push_back(component_failure("candidate desktop coordinator", std::nullopt));
    if (clicks.failed())
      failures.push_back(component_failure("candidate click worker", std::nullopt));
    if (pages.failed())
      failures.push_back(component_failure("candidate page worker", std::nullopt));
    if (mode_clicks.failed())
      failures.push_back(component_failure("mode click worker", std::nullopt));
    if (character_set_clicks.failed())
      failures.push_back(component_failure("character set click worker", std::nullopt));
    if (english_reads.failed())
      failures.push_back(component_failure("English state reader", std::nullopt));
    if (english_switches.failed())
      failures.push_back(component_failure("English mode switcher", std::nullopt));
    diagnostic_log.server(server_stop_line(failures));
    return failures.empty() ? 0 : 1;
  } catch (...) {
    const std::string line =
        std::string("Server failed at stage=") + startup_stage +
        "; verify configuration, resources, state ownership and pipe availability.";
    std::cerr << line << "\n";
    // 受管启动没有控制台，标准错误会被丢弃；而在读到偏好之前失败时服务端开关还没打开，
    // 两条出口同时哑掉，启动失败就完全不可见——资源目录被增删一个文件后 host_prepare
    // 抛出异常，server.log 里连一行都没有，看起来就是 Watchdog 反复拉不起 Server。
    // 致命失败只此一行，临时打开开关把它写进日志，随后进程就退出。
    if (auto *log = host_api_diagnostic_log.load(std::memory_order_acquire)) {
      log->set_enabled(true, log->tsf_enabled());
      log->server(line);
    }
    return 1;
  }
}
