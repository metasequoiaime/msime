#pragma once

// Single wire contract for Windows TSF and Server. This header has no runtime
// dependency on the engine or the Windows SDK. UTF-16 and alignment are explicit
// so the same ABI assertions can run on every platform and on x86/x64 Windows.
#include <cstddef>
#include <cstdint>
#include <optional>
#include <string>
#include <string_view>
#include <vector>
#include "ipc_protocol_limits.h"
#include "msime_edition.h"
#ifdef _WIN32
using FanyImeWireChar = wchar_t;
#else
using FanyImeWireChar = char16_t;
#endif

// 管道和下面的命名事件都带版本后缀（msime_edition.h 的 MSIME_EDITION_NAME_SUFFIX）：几个版本的 Server 可以同时运行，每个版本的 TSF 只连自己版本的 Server。full 的后缀是 `.full`；不带后缀的名字属于 msime-windows，本仓库的版本都不用，所以也能和它同时运行。crates/client-core 的 `WindowsIdentity::pipe_name` 按同一规则拼出 Rust 侧连接的名字。
inline const wchar_t *FANY_IME_NAMED_PIPE = L"\\\\.\\pipe\\FanyImeNamedPipe" MSIME_EDITION_NAME_SUFFIX;
inline const wchar_t *FANY_IME_TO_TSF_NAMED_PIPE = L"\\\\.\\pipe\\FanyImeToTsfNamedPipe" MSIME_EDITION_NAME_SUFFIX;
inline const wchar_t *FANY_IME_TO_TSF_WORKER_THREAD_NAMED_PIPE = L"\\\\.\\pipe\\FanyImeToTsfWorkerThreadNamedPipe" MSIME_EDITION_NAME_SUFFIX;
inline const wchar_t *FANY_IME_AUX_NAMED_PIPE = L"\\\\.\\pipe\\FanyImeAuxNamedPipe" MSIME_EDITION_NAME_SUFFIX;
inline const wchar_t *FANY_IME_TSF_DIAGNOSTIC_NAMED_PIPE = L"\\\\.\\pipe\\FanyImeTsfDiagnosticNamedPipe" MSIME_EDITION_NAME_SUFFIX;
inline constexpr uint32_t FANY_IME_TSF_DIAGNOSTIC_MAGIC = 0x474F4C54; // "TLOG"
inline constexpr uint32_t FANY_IME_TSF_DIAGNOSTIC_VERSION = 1;
inline constexpr size_t FANY_IME_TSF_DIAGNOSTIC_MAX_FRAME_BYTES = 16 * 1024;
inline constexpr uint64_t FANY_IME_UNSOLICITED_REQUEST_ID = 0;
inline constexpr uint64_t FANY_IME_NO_REQUEST_ID = UINT64_MAX;

// TSF diagnostics are assembled as UTF-16 records, but the Server log and
// diagnostic batch contract use UTF-8. Keep the conversion here so both sides
// share the same surrogate and size semantics without depending on a platform
// conversion API.
inline std::optional<std::string> diagnostic_utf8(std::u16string_view text) {
    std::string result;
    result.reserve(text.size());
    for (size_t index = 0; index < text.size(); ++index) {
        uint32_t scalar = text[index];
        if (scalar >= 0xd800 && scalar <= 0xdbff) {
            if (index + 1 >= text.size())
                return std::nullopt;
            const uint32_t low = text[++index];
            if (low < 0xdc00 || low > 0xdfff)
                return std::nullopt;
            scalar = 0x10000 + ((scalar - 0xd800) << 10) + (low - 0xdc00);
        } else if (scalar >= 0xdc00 && scalar <= 0xdfff) {
            return std::nullopt;
        }
        if (scalar <= 0x7f) {
            result.push_back(static_cast<char>(scalar));
        } else if (scalar <= 0x7ff) {
            result.push_back(static_cast<char>(0xc0 | (scalar >> 6)));
            result.push_back(static_cast<char>(0x80 | (scalar & 0x3f)));
        } else if (scalar <= 0xffff) {
            result.push_back(static_cast<char>(0xe0 | (scalar >> 12)));
            result.push_back(static_cast<char>(0x80 | ((scalar >> 6) & 0x3f)));
            result.push_back(static_cast<char>(0x80 | (scalar & 0x3f)));
        } else {
            result.push_back(static_cast<char>(0xf0 | (scalar >> 18)));
            result.push_back(static_cast<char>(0x80 | ((scalar >> 12) & 0x3f)));
            result.push_back(static_cast<char>(0x80 | ((scalar >> 6) & 0x3f)));
            result.push_back(static_cast<char>(0x80 | (scalar & 0x3f)));
        }
    }
    return result;
}

inline const std::vector<std::wstring> FANY_IME_EVENT_ARRAY = {
    L"FanyImeKeyEvent" MSIME_EDITION_NAME_SUFFIX,           // Event sent to UI process to notify time to update UI by new pinyin_string
    L"FanyHideCandidateWndEvent" MSIME_EDITION_NAME_SUFFIX, // Event sent to UI process to notify time to hide candidate window
    L"FanyShowCandidateWndEvent" MSIME_EDITION_NAME_SUFFIX, // Event sent to UI process to notify time to show candidate window
    L"FanyMoveCandidateWndEvent" MSIME_EDITION_NAME_SUFFIX, // Event sent to UI process to notify time to move candidate window
};

//
// Main-pipe frame from the TSF to the Server. Candidates are resolved by the Server, so the frame carries only the key and the pinyin.
//
// event_type
//   0: FanyImeKeyEvent
//   1: FanyHideCandidateWndEvent
//   2: FanyShowCandidateWndEvent
//   3: FanyMoveCandidateWndEvent
//   4: FanyLangbarRightClickEvent (sent on Aux, never on Main)
//
struct alignas(8) FanyImeNamedpipeData
{
    std::uint32_t event_type;
    uint64_t client_id = 0;
    uint64_t request_id = 0;
    std::uint32_t keycode;
    FanyImeWireChar wch;
    std::uint32_t modifiers_down = 0;
    int point[2] = {100, 100};
    int pinyin_length = 0;
    FanyImeWireChar pinyin_string[128];
};

namespace FanyImePipeEventType
{
constexpr std::uint32_t KeyEvent = 0;
constexpr std::uint32_t HideCandidateWnd = 1;
constexpr std::uint32_t ShowCandidateWnd = 2;
constexpr std::uint32_t MoveCandidateWnd = 3;
constexpr std::uint32_t LangbarRightClick = 4; // Aux text protocol; not accepted on Main
constexpr std::uint32_t ClientHello = 10;
constexpr std::uint32_t ClientActivated = 11;
constexpr std::uint32_t ClientDeactivated = 12; // terminal TIP switch; toolbar hidden
constexpr std::uint32_t StatusSnapshot = 13;    // wch: CapsLock 1/0
constexpr std::uint32_t ClientSuspended = 14;   // temporary focus route reset; toolbar kept
// Same payload as StatusSnapshot, but additionally asserts that this client
// owns thread focus right now. Sent when document focus returns to a session
// the Server may have re-routed to another client meanwhile; without the
// ownership claim the Server would discard it as an inactive-client event.
constexpr std::uint32_t FocusRestored = 15;
// The TSF auto-closed a paired punctuation whose opening half the Server may have resolved, so the Engine's nesting count must be paid back as if the closing key had been typed. keycode: the opening key, always '<'. No reply.
constexpr std::uint32_t PairedPunctuationAutoClosed = 16;
// TIP 报告当前字段的属性，keycode 是 FanyImeFieldTraits 的位，没有回复。属性属于这个客户端而不是哪一次焦点：Server 不管它此刻是否持有焦点都收下，下一次激活和之后的每个键都按它算。只在协商到 FanyImeProtocol::FieldTraits 之后发送，旧 Server 不认这个事件，会把它当作非法帧断开连接；旧 TIP 不发，Server 那边的属性保持未知。TIP 在按键、状态快照和 FocusRestored 之前比较一次，变了才发，换了 Main 连接后重发。
constexpr std::uint32_t FieldTraits = 17;
// TIP 认出「打开云剪贴板」快捷键（#11677），请 Server 打开云剪贴板面板。没有载荷，也没有回复；Server 只接受当前持有焦点的客户端发来的这一条。只在协商到 FanyImeProtocol::CloudClipboardShortcut 之后发送。
constexpr std::uint32_t OpenCloudClipboard = 18;
// 应用自绘候选窗确认 Server 发布的可选快照。详见 uiless_selection.h。
constexpr std::uint32_t UiLessSelect = 19;
constexpr std::uint32_t IMESwitch = 7;
constexpr std::uint32_t PuncSwitch = 8;
constexpr std::uint32_t DoubleSingleByteSwitch = 9;
constexpr bool IsRouteDeactivation(std::uint32_t event_type)
{
    return event_type == ClientDeactivated || event_type == ClientSuspended;
}
constexpr bool IsTerminalDeactivation(std::uint32_t event_type)
{
    return event_type == ClientDeactivated;
}
} // namespace FanyImePipeEventType

// FieldTraits 事件的载荷。位值和 crates/host-api/include/msime_client.h 的 MSIME_TRAIT_SECURE、MSIME_TRAIT_ELEVATED 相同（platforms/windows/src/input/LifecyclePolicy.h 里有静态断言），这个头不依赖那份 C 头。
namespace FanyImeFieldTraits
{
// 密码框：TIP 只能从「键盘停用或空上下文」认出它（KeyPressStatistics.h 的 ShouldCountKeyPress 用同一个判据），安全桌面（登录、UAC）也算。
constexpr std::uint32_t Secure = 0x01u;
// 客户端进程以管理员身份运行（TokenElevation），或者查不出来（见 ProcessElevated）。
constexpr std::uint32_t Elevated = 0x40u;
// TIP 会报的全部位；其余位的 FieldTraits 帧是非法帧。
constexpr std::uint32_t Reported = Secure | Elevated;
// TIP 查进程令牌的结果：`queried` 是 OpenProcessToken 和 GetTokenInformation(TokenElevation) 都成功了，`tokenElevated` 是查到的 TokenIsElevated。查不出来时当作提权：「提权窗口里不运行脚本」靠的就是这一位，少报会让它落空；ELEVATED 不让声音和特效静音，多报一次用户察觉不到。
constexpr bool ProcessElevated(bool queried, bool tokenElevated)
{
    return !queried || tokenElevated;
}
constexpr std::uint32_t Observe(bool keyboardDisabled, bool secureMode, bool elevated)
{
    return (keyboardDisabled || secureMode ? Secure : 0u) | (elevated ? Elevated : 0u);
}
} // namespace FanyImeFieldTraits

// OR'd into modifiers_down on Main-pipe packets. Server strips it before any
// key-modifier policy runs. Used so UILess hosts (games) never get an HWND.
namespace FanyImePipeFlags
{
constexpr std::uint32_t UiLess = 0x80000000u;
// 仅在协商到 UiLessCandidates 后设置：TIP 没有有效的本地引擎会话，请 Server 推送候选页。
constexpr std::uint32_t ServerUiLessCandidates = 0x08000000u;
} // namespace FanyImePipeFlags

namespace FanyImePipeRole
{
constexpr std::uint32_t Main = 0;
constexpr std::uint32_t ToTsf = 1;
constexpr std::uint32_t ToTsfWorkerThread = 2;
} // namespace FanyImePipeRole

// Tauri-to-Server voice control messages use the authenticated Main-pipe
// client lease. The Server must validate client_id and activation_epoch with
// PipeRegistry; generation is a non-zero session value used for cancellation.
namespace FanyImeVoiceControl
{
constexpr std::uint32_t Start = 1;
constexpr std::uint32_t Stop = 2;
constexpr std::uint32_t Cancel = 3;
constexpr std::size_t MaxMessageChars = 96;
} // namespace FanyImeVoiceControl

struct alignas(8) FanyImePipeHello
{
    uint64_t client_id = 0;
    std::uint32_t pipe_role = 0;
};

// First frame on the dedicated voice-control pipe. It binds the connection
// to a client before any lifecycle command is accepted; this is distinct from
// the reverse-pipe hello and carries an explicit protocol identity.
struct alignas(8) FanyImeVoiceControlHello
{
    std::uint32_t magic = 0x56434C31; // "VCL1"
    std::uint32_t version = 1;
    std::uint64_t client_id = 0;
};

//
// Data received from server end
//
// msg_type
//   0: success
//   1: candidate index out of range error
//
struct alignas(8) FanyImeNamedpipeDataToTsf
{
    std::uint32_t msg_type;
    uint64_t request_id = 0;
    FanyImeWireChar candidate_string[FanyImePipeLimits::CandidateTextCapacity];
};

//
// Data sent to tsf worker thread
//
// msg_type
//   0: IME switch to EN
//   1: IME switch to CN
//
// data
//   Not used now.
//
//
struct FanyImeNamedpipeDataToTsfWorkerThread
{
    std::uint32_t msg_type;
    FanyImeWireChar data[FanyImePipeLimits::CandidateTextCapacity];
};

struct FanyImeTsfDiagnosticBatchHeader
{
    uint32_t magic = FANY_IME_TSF_DIAGNOSTIC_MAGIC;
    uint32_t version = FANY_IME_TSF_DIAGNOSTIC_VERSION;
    uint32_t header_size = 28;
    // UTF-8 bytes immediately following this header.
    uint32_t payload_bytes = 0;
    uint32_t record_count = 0;
    uint32_t dropped_count = 0;
    uint32_t source_process_id = 0;
};

static_assert(sizeof(FanyImeWireChar) == 2, "The IPC ABI requires 16-bit FanyImeWireChar.");
static_assert(offsetof(FanyImeNamedpipeData, client_id) == 8);
static_assert(offsetof(FanyImeNamedpipeData, request_id) == 16);
static_assert(offsetof(FanyImeNamedpipeData, keycode) == 24);
static_assert(offsetof(FanyImeNamedpipeData, pinyin_string) == 48);
static_assert(sizeof(FanyImeNamedpipeData) == 304);
static_assert(offsetof(FanyImeNamedpipeDataToTsf, request_id) == 8);
static_assert(offsetof(FanyImeNamedpipeDataToTsf, candidate_string) == 16);
static_assert(sizeof(FanyImeNamedpipeDataToTsf) == 416);
static_assert(sizeof(FanyImePipeHello) == 16);
static_assert(sizeof(FanyImeVoiceControlHello) == 16);
static_assert(sizeof(FanyImeNamedpipeDataToTsfWorkerThread) == 404);
static_assert(sizeof(FanyImeTsfDiagnosticBatchHeader) == 28);

namespace FanyImeReplyType
{
constexpr std::uint32_t Normal = 0;
constexpr std::uint32_t OutofRange = 1;
constexpr std::uint32_t NeedToCreateWord = 2;
constexpr std::uint32_t Preedit = 3;
constexpr std::uint32_t NavigationIgnored = 4;
constexpr std::uint32_t MoveSelectionPrevious = 5;
constexpr std::uint32_t MoveSelectionNext = 6;
constexpr std::uint32_t MovePagePrevious = 7;
constexpr std::uint32_t MovePageNext = 8;
// Reverse-pipe registration acknowledgement. This frame is consumed during
// the ToTsf pipe handshake and is never exposed as a key reply.
constexpr std::uint32_t PipeReady = 9;
// candidate_string is the complete text to commit; do not append punctuation.
constexpr std::uint32_t CommitExactText = 10;
// UILess hosts (games): candidate_string = preedit + L'\t' + cand1,cand2,...
// Plain words only — no helpcodes — so ITfCandidateListUIElement::GetString
// matches Microsoft IME behavior for host-drawn candidate UI.
constexpr std::uint32_t UiLessComposition = 11;
// Registration-only replies, consumed before a new client may send keys.
constexpr std::uint32_t ProtocolReady = 12;
constexpr std::uint32_t ProtocolMismatch = 13;
// Local-only result. It is never sent over the pipe and must never be
// interpreted as candidate text to commit.
constexpr std::uint32_t TransportUnavailable = static_cast<std::uint32_t>(-1);
// 同样只在 TIP 本地使用、从不上管道：软等待没等到这个请求的回包，管道仍然可用。不是候选文字，也不是 Server 的决定（不能当成 Normal 或 NavigationIgnored）。
constexpr std::uint32_t ReplyMissed = static_cast<std::uint32_t>(-2);
} // namespace FanyImeReplyType

namespace FanyImeWorkerReplyType
{
constexpr std::uint32_t SwitchToEnglish = 0;
constexpr std::uint32_t SwitchToChinese = 1;
constexpr std::uint32_t SwitchToPuncEn = 2;
constexpr std::uint32_t SwitchToPuncCn = 3;
constexpr std::uint32_t SwitchToFullwidth = 4;
constexpr std::uint32_t SwitchToHalfwidth = 5;
constexpr std::uint32_t CommitCurCandidate = 6;
constexpr std::uint32_t PagingCommaPeriodChanged = 7;
constexpr std::uint32_t FocusSessionReady = 8;
// Worker-endpoint registration acknowledgement. It is consumed before the
// handle is published to IpcWorkerThread and before Main can be opened.
constexpr std::uint32_t PipeReady = 9;
// Unsolicited text insert (voice ASR, etc.). Does not finalize candidates.
constexpr std::uint32_t InsertText = 10;
// Smart punctuation after ASCII letters/digits (',' '.' ':'). Payload "0"/"1".
constexpr std::uint32_t SmartPunctuationChanged = 11;
// Auto-complete opening paired punctuation and leave the caret inside. Payload "0"/"1".
constexpr std::uint32_t PairedPunctuationChanged = 12;
// Whether ';' is an input key for the Microsoft shuangpin profile.
constexpr std::uint32_t MicrosoftShuangpinChanged = 13;
// Replace a repeated smart ASCII punctuation with its Chinese mapping.
constexpr std::uint32_t SmartPunctuationRepeatToChineseChanged = 14;
// Streaming ASR: replace the inline composition with this full snapshot.
constexpr std::uint32_t UpdateVoiceComposition = 15;
// Streaming ASR: abort the voice composition without committing.
constexpr std::uint32_t CancelVoiceComposition = 16;
// Streaming ASR: replace the inline composition with this snapshot and commit.
constexpr std::uint32_t CommitVoiceComposition = 17;
// 载荷是一个字符，表示所配置方案的类别："0" 全拼，"1" 日文，"2" 韩文，"3" 粤拼，"4" 注音，"5" 越南文，"6" 藏文，"7" 笔画，"8" 双拼，"9" 五笔（platforms/windows/common/InputSchemeTraits.h 的 InputMode）。"8"、"9" 只决定任务栏图标，TIP 按全拼键入它们。DLL 把不认识的码读成 "0"。
constexpr std::uint32_t InputModeChanged = 18;
// Payload "1" when Caps Lock is on. Server is the source of truth.
constexpr std::uint32_t CapsLockChanged = 19;
// Enables buffered TSF diagnostics sent to Server. Payload "0"/"1".
constexpr std::uint32_t TsfDiagnosticLogChanged = 20;
// Payload "0" follow IME, "1" always Chinese punctuation, "2" always English punctuation.
constexpr std::uint32_t PunctuationLockChanged = 21;
// Optional negotiated keyboard cancellation; see keyboard_composition_pipe.h.
// Never commits text or changes the CN/EN compartment. Payload: focus token.
constexpr std::uint32_t CancelKeyboardComposition = 22;
// Commit a completed Wubi code while preserving letters already buffered after it.
// Payload: "<consumed>\t<text>".
constexpr std::uint32_t CommitCandidateAndContinue = 27;
// Which of the V, "/" and "@" local modes the Engine opens, so the TIP routes their keys as composition input. Payload: three '0'/'1' flags in that order. Each is already false in a scheme where the Engine does not open its mode: V opens only in the pinyin schemes (`opens_local_modes`), "/" and "@" in the pinyin schemes and Wubi (`opens_table_modes`), so a Wubi "/" with the command flag on is expected. All three are false in the Engine's own English mode.
constexpr std::uint32_t LocalModeTriggersChanged = 28;
// Payload "1" while the focused client's Engine is in its own English mode (Ctrl+Shift+E, the toolbar or tray English), "0" otherwise. The TIP keeps reporting Chinese there, so this is the only way it learns that every letter belongs to the Engine: under Stroke it otherwise hands idle letters other than the five strokes to the application (InputSchemeTraits.h LetterPassesWhileIdle).
constexpr std::uint32_t DedicatedEnglishChanged = 29;
// 载荷为 "1" 时组字中的 ';' 和 '\'' 选第二、第三个候选（偏好 `second_third_candidate`），否则为 "0"。只有打开时 TIP 才把这两个键归类为数字选词；两边共用的规则在 platforms/windows/common/SecondThirdCandidatePolicy.h。旧版 TIP 丢弃这个帧，两个键照常是标点。
constexpr std::uint32_t SecondThirdCandidateChanged = 30;
// 引号与方头括号样式（偏好 `quote_style`、`bracket_style`，Server 已按繁体输出开关解析 `corner_when_traditional`）。载荷 "q<0|1>b<0|1>"：q1 时 TIP 的 '\'' 出「」、'"' 出『』，b1 时 '[' ']' 出〖〗。旧版 TIP 丢弃这个帧，照旧出弯引号和实心括号。
constexpr std::uint32_t PunctuationMarksChanged = 31;
// 五笔快捷选词：载荷为开关 0/1 和两个 ASCII 标点。TIP 作为字符交给共享会话，候选不足时由原标点路径处理。
constexpr std::uint32_t WubiCandidateSelectionChanged = 32;
// 已协商的无上屏候选选择，按 candidate_continuation_pipe.h 分帧传输。
constexpr std::uint32_t CandidateContinuation = 33;
// UI-less 宿主的后台候选页更新，载荷见 uiless_page.h。35 沿用来源仓库，34 留空。
constexpr std::uint32_t UiLessCandidatesChanged = 35;
// 有效 TIP 会话的异步候选操作，沿用分帧传输，不传 Server 候选身份。
constexpr std::uint32_t HostOnlineCandidates = 36;
// 已协商的偏好修订广播或焦点请求回执，载荷见 preference_transition.h。
constexpr std::uint32_t PreferenceTransition = 37;
// 中文标点下保留英文的键（偏好 `preserve_english_punctuation`，标点契约第 7 版 `preserveEnglish` 段）。载荷 "p" 后跟集合里的键，按契约顺序；空集合是 "p"。TIP 的标点表对这些键出键本身。旧版 TIP 丢弃这个帧，这些键照旧出中文标点。
constexpr std::uint32_t PreserveEnglishPunctuationChanged = 38;
// 大写锁定时使用英文标点（偏好 `caps_lock_ascii_punctuation`，#11789）。载荷 "0"/"1"；打开且大写锁定开启时，中文模式空闲态标点按英文标点输出，标点锁为始终中文标点时不受影响。旧版 TIP 丢弃这个帧，保持关闭。
constexpr std::uint32_t CapsLockAsciiPunctuationChanged = 39;
constexpr std::uint32_t MaxKnown = CapsLockAsciiPunctuationChanged;
// Source compatibility for the Server's historical spellings.
constexpr std::uint32_t SwitchToEn = SwitchToEnglish;
constexpr std::uint32_t SwitchToCn = SwitchToChinese;
constexpr std::uint32_t CommitCandidate = CommitCurCandidate;
} // namespace FanyImeWorkerReplyType
