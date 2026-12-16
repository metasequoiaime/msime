#pragma once

#include "KeyEventSendResult.h"
#include "VoiceCompositionPipe.h"
#include <Windows.h>
#include <atomic>
#include <cstddef>
#include <cstdint>
#include <string>
#include <vector>

#include "../../../../shared/contracts/uiless_selection.h"
#include "../Global/CandidateOverlayHostPolicy.h"
#include "../Global/PunctuationModePolicy.h"
#include "../../common/DedicatedEnglishMirror.h"
#include "../../common/InputSchemeTraits.h"

int InitNamedpipe();
int ConnectToAllNamedpipe();
int ConnectToTsfNamedpipe();
int CloseIpc();
int CloseNamedpipe();
void ResetNamedpipeReplyState();
HANDLE GetToTsfWorkerThreadNamedpipe();
void BindNamedpipeFocusState(
    _In_ const void *owner, _In_opt_ bool *focusResetPending, _In_opt_ bool *activationRequired,
    _In_opt_ std::atomic<uint64_t> *expectedWorkerFocusToken, _In_opt_ std::atomic<bool> *localSessionResetPending,
    _In_opt_ std::atomic<UINT> *localSessionResetToken, _In_opt_ std::atomic<bool> *workerCommitReady,
    _In_opt_ std::atomic<uint64_t> *acknowledgedWorkerFocusToken, _In_opt_ std::atomic<HANDLE> *workerPipeHandle,
    _In_opt_ std::atomic<UINT> *workerPipeGeneration,
    _In_opt_ std::atomic<uint32_t> *workerServerCapabilities = nullptr);
void UnbindNamedpipeFocusState(_In_ const void *owner);
bool IsNamedpipeFocusStateOwner(_In_ const void *owner);
UINT BeginNamedpipeLocalSessionReset();
void InvalidateNamedpipeWorkerGeneration();
void MarkNamedpipeFocusLost();
void RequireNamedpipeFocusActivation();
void MarkNamedpipeSessionDirty();
bool MarkNamedpipeSessionDirtyForOwner(_In_ const void *owner);
bool EnsureNamedpipeFocusSessionActivated();
bool SupportsQuickPhraseCursor();
bool SupportsCharacterSetShortcut();
// Server 处理 Ctrl+Shift+J 中日切换（协商到 FanyImeProtocol::JapaneseToggleShortcut）。
bool SupportsJapaneseToggleShortcut();
// Server 处理中日英循环换方案的请求（协商到 FanyImeProtocol::TrilingualCycle）。
bool SupportsTrilingualCycle();
// Server 认得 OpenCloudClipboard 事件（协商到 FanyImeProtocol::CloudClipboardShortcut，#11677）。
bool SupportsCloudClipboardShortcut();
bool SupportsGroupedPanelKeys();
bool SupportsShiftCandidateSelection();
bool SupportsOrderedPreferences();
bool SupportsGameHostCandidate();
bool SupportsKeyboardCompositionCancel(_In_ const void *owner);
// Server 认得 FieldTraits 事件（协商到 FanyImeProtocol::FieldTraits）。
bool SupportsFieldTraits();
bool SupportsCheckedUiLessSelection();
bool SendCheckedUiLessSelection(const FanyImeUiLessSelection::Request &);
// 记下本线程当前字段的属性（FanyImeFieldTraits::Observe 的值）。下一次发按键、状态快照或 FocusRestored 时，属性和这条连接上报过的不同、或者这条连接还没报过，就先发一个 FieldTraits 事件；Server 没协商到时什么都不发。
void NoteFieldTraitsForServer(uint32_t traits);
bool FlushNamedpipeFocusSessionReset();
bool FlushNamedpipeImeDeactivation(uint64_t focusToken = 0);
// 本线程当前的焦点令牌，也就是 ClientActivated 交给 Server 的那个；线程没有焦点时为 0。Aux 管道上的 KeySound 带着它，Server 只让正持有这个焦点的会话出声。
uint64_t GetNamedpipeFocusToken();
// 本线程的管道客户端号 (pid << 32) | tid，和 Hello 里报给 Server 的相同。
uint64_t GetNamedpipeClientId();

KeyEventSendResult SendKeyEventToUIProcess(_Out_opt_ uint64_t *requestId = nullptr);
void DebugTsfKeyLatency(_In_z_ const wchar_t *stage, uint64_t requestId, double elapsedMs, HRESULT result);
// 智能标点每次决议只记类别：前文是数字、字母还是别的（读不到记 none），本进程的前文影子
// 当时是否有效，以及出的是 ASCII 还是中文标点。不记字符、不记按的是哪个键，与 macOS 的
// `[smart-punctuation]` 同一条约定。QQ 这类读不回前文的宿主里，「时好时坏」只能靠它看出来。
void DebugTsfSmartPunctuation(WCHAR preceding, bool shadowValid, bool asciiResult);
void DebugTsfIssue47(_In_z_ const wchar_t *stage, uint64_t requestId, UINT code, WCHAR wch, UINT category,
                     UINT function, int eaten, BOOL composing, size_t virtualKeyLength, HRESULT result,
                     uint64_t correlationToken = 0);
void QueueTsfDiagnosticLog(const std::wstring &line);
int SendHideCandidateWndEventToUIProcess();
int SendShowCandidateWndEventToUIProcess();
int SendMoveCandidateWndEventToUIProcess();
int SendLangbarRightClickEventToUIProcess(const RECT *prcArea);
int SendIMEActivationEventToUIProcessViaNamedPipe();
int SendIMEDeactivationEventToUIProcessViaNamedPipe();
int SendClientActivatedEventToServerViaNamedPipe(uint64_t focusToken);
int SendClientDeactivatedEventToServerViaNamedPipe(uint64_t focusToken = 0);
int SendClientSuspendedEventToServerViaNamedPipe();
int SendIMEStatusSnapshotToUIProcessViaNamedPipe(bool kbdIsOpen, bool fullwidthIsOpen, bool puncIsOpen,
                                                 bool assertsFocusOwnership = false);
int SendIMEStatusEventToUIProcessViaNamedPipe(bool kbdIsOpen, bool fullwidthIsOpen, bool puncIsOpen);
int SendIMESwitchEventToUIProcessViaNamedPipe(UINT uImeStatus);
int SendPuncSwitchEventToUIProcessViaNamedPipe(BOOL isPunc);
int SendPairedPunctuationAutoClosedToServerViaNamedPipe(WCHAR opening);
// 请 Server 打开云剪贴板面板；只在 SupportsCloudClipboardShortcut() 为真时调用。
int SendOpenCloudClipboardToServerViaNamedPipe();
int SendDoubleSingleByteSwitchEventToUIProcessViaNamedPipe(BOOL isDoubleSingleByte);

bool SendToAuxNamedpipe(const std::wstring &pipeData, bool waitForAcknowledgement = false);

//
// For named pipe
//
int WriteDataToNamedPipe(              //
    UINT keycode,                      //
    WCHAR wch,                         //
    UINT modifiers_down,               //
    const int point[2],                //
    int pinyin_length,                 //
    const std::wstring &pinyin_string, //
    UINT write_flag                    //
);
KeyEventSendResult SendKeyEventToUIProcessViaNamedPipe(_Out_opt_ uint64_t *requestId = nullptr);
int SendHideCandidateWndEventToUIProcessViaNamedPipe();
int SendShowCandidateWndEventToUIProcessViaNamedPipe();
int SendMoveCandidateWndEventToUIProcessViaNamedPipe();
int SendLangbarRightClickEventToUIProcessViaNamedPipe(const RECT *prcArea);
void ClearNamedpipeDataIfExists();
struct FanyImeNamedpipeDataToTsf *TryReadDataFromServerPipeWithTimeout(uint64_t expectedRequestId);
// When abortTransportOnTimeout is false, a missed reply leaves the pipe up and
// returns a non-TransportUnavailable empty frame for the caller to fall back.
struct FanyImeNamedpipeDataToTsf *TryReadDataFromServerPipeWithTimeout(uint64_t expectedRequestId,
                                                                       bool abortTransportOnTimeout);
// 显式给出等待预算（毫秒）。两参数版本按 ServerReplyWaitBudgetMs(abortTransportOnTimeout) 取预算；Server 一定会回、回包又决定上屏哪个词的软回包（宿主会话里的数字选词）用这个版本等到第二级上限，等不到仍不拆管道。
struct FanyImeNamedpipeDataToTsf *TryReadDataFromServerPipeWithTimeout(uint64_t expectedRequestId,
                                                                       bool abortTransportOnTimeout,
                                                                       std::size_t waitBudgetMs);
struct FanyImeNamedpipeDataToTsf *ReadDataFromServerViaNamedPipe(uint64_t expectedRequestId);

//
// Modifiers:
//     0b00000001: Shift
//     0b00000010: Control
//     0b00000100: Alt
// TODO: Make it able to denote explicit modifiers, e.g. LShift, RShift, we could use left keys
//
namespace Global
{
inline thread_local UINT Keycode = 0;
inline thread_local WCHAR wch = L'\0';
inline thread_local UINT ModifiersDown = 0;
inline thread_local int Point[2] = {100, 100};
inline thread_local int PinyinLength = 0;
extern thread_local std::wstring PinyinString;

// TF_TMF_UIELEMENTENABLEDONLY at ActivateEx, and/or BeginUIElement pbShow=FALSE.
inline thread_local bool HostUiLessMode = false;
inline thread_local bool CandidateUiLessMode = false;
inline bool IsUiLessMode()
{
    return HostUiLessMode || CandidateUiLessMode;
}
// 本次激活命中了游戏候选窗策略（CandidateOverlayHostPolicy.h）：不向 Server 报 UILess，也不调 BeginUIElement，候选由水杉的候选窗画。
inline thread_local bool ForceOverlayCandidate = false;
// 强制叠加时组字结束就把 Global::Point 复位成 {0, INVALID_Y}：下一次组字的第一个按键先于 _StartCandidateList 发出，不复位就会带着上一个输入框的坐标。只在组字真正结束时调，候选列表关闭而组字继续（韩文 Hanja、注音）时不调。
void ResetForcedOverlayAnchor();
extern thread_local CandidateOverlayDecision GameOverlayDecision;

inline thread_local int firefox_like_cnt = 0; // Apps like firefox, e.g. firefox, zen...
extern thread_local std::wstring current_process_name;

inline thread_local wchar_t app_name[512] = {0};

namespace DataFromServerMsgType = FanyImeReplyType;

namespace DataToTsfWorkerThreadMsgType = FanyImeWorkerReplyType;

inline std::atomic<int> PunctuationLockMode{PunctuationLock::Follow};
// 已存的 `chinese_punctuation`（中文模式下的起始标点），与 PunctuationLockMode 一起由 FanyUtils::RefreshPunctuationLockFromConfig 从内存快照刷新；还没有快照时按出厂默认的中文标点。
inline std::atomic_bool SavedChinesePunctuation{true};

// 显式请求的标点（Ctrl+.、工具栏、托盘、conversion mode），规则见 PunctuationModePolicy.h 的 PunctuationOpenForRequest。
inline BOOL ResolvePunctuationOpen(BOOL requested)
{
    return PunctuationOpenForRequest(PunctuationLockMode.load(std::memory_order_relaxed), requested != FALSE) ? TRUE
                                                                                                             : FALSE;
}

// 激活和切换中英文时标点回到的状态，规则见 PunctuationModePolicy.h 的 PunctuationOpenForImeMode。
inline BOOL ResolveImeModePunctuationOpen(BOOL imeOpen)
{
    return PunctuationOpenForImeMode(PunctuationLockMode.load(std::memory_order_relaxed), imeOpen != FALSE,
                                     SavedChinesePunctuation.load(std::memory_order_relaxed))
               ? TRUE
               : FALSE;
}

inline bool IsPunctuationLocked()
{
    return PunctuationLockMode.load(std::memory_order_relaxed) != PunctuationLock::Follow;
}

inline std::atomic_bool PagingCommaPeriodEnabled{false};
// 在 Server 送来已存的设置之前（包括 worker 短暂重连期间）保持关：智能标点虽然默认开，但用户可能关掉了它，没拿到设置就改写标点会违背用户的选择；Server 一连上就按偏好文档发来真实的值。
inline std::atomic_bool SmartPunctuationEnabled{false};
inline std::atomic_bool SmartPunctuationRepeatToChineseEnabled{false};
inline std::atomic_bool SmartPunctuationSpaceConvertEnabled{false};
inline std::atomic_bool SmartPunctuationDirectDigitEnabled{false};
inline std::atomic_bool SmartPunctuationDirectLetterEnabled{false};
// Default on until the Server sends the persisted setting.
inline std::atomic_bool PairedPunctuationEnabled{true};
inline std::atomic_bool MicrosoftShuangpinEnabled{false};
// 组字时 ';' 和 '\'' 选第二、第三个候选。Server 用 SecondThirdCandidateChanged 推送之前保持关闭，两个键照常是标点。
inline std::atomic_bool SecondThirdCandidateEnabled{false};
// 两个选词字符及开关在一份原子快照里，未收到配置时保持关闭。
inline std::atomic_uint32_t WubiCandidateKeys{0};
// 引号与方头括号样式，Server 用 PunctuationMarksChanged 推送之前是弯引号、实心括号。GetPunctuation 按它们换字（PairedPunctuationHostPolicy.h 的 StyledPunctuation）。
inline std::atomic_bool CornerQuotes{false};
inline std::atomic_bool HollowBrackets{false};
// 中文标点下保留英文的键（位集按标点契约 `preserve_english` 顺序，common/PreservedEnglishPunctuation.h）。Server 用 PreserveEnglishPunctuationChanged 推送之前为空。GetPunctuation 对这些键出键本身。
inline std::atomic_uint32_t PreservedEnglishPunctuation{0};
// 大写锁定时使用英文标点（偏好 `caps_lock_ascii_punctuation`，#11789）。Server 用 CapsLockAsciiPunctuationChanged 推送之前保持关闭。
inline std::atomic_bool CapsLockAsciiPunctuationEnabled{false};
// The scheme the TIP keys before its host session answers a key: scheme::mode_scheme of the mode the Server last announced in InputModeChanged, or of the scheme the preferences run before it has (common/InputSchemeTraits.h). The pinyin and shape schemes all read as quanpin, which they key alike.
inline std::atomic_int InputModeScheme{0};
// 任务栏模式图标显示的模式：Server 上次在 InputModeChanged 里给的码（scheme::input_mode_code），双拼和五笔也各有自己的码；Server 还没给时是偏好里正在运行的方案。只有语言栏读它，键入看上面的 InputModeScheme。
inline std::atomic_int InputModeIndicator{L'0'};
// The V, "/" and "@" local modes, off until the Server sends LocalModeTriggersChanged: while off their keys route exactly as before the modes existed.
inline std::atomic_bool ExpressionModeEnabled{false};
inline std::atomic_bool CommandModeEnabled{false};
inline std::atomic_bool MentionModeEnabled{false};
// 焦点会话的 Engine 处于它自己的英文模式，TIP 从 compartment 看不到（那里仍是中文）：Server 用 DedicatedEnglishChanged 推送权威值，TIP 吞下 Ctrl+Shift+E 时先行翻转，见 DedicatedEnglishMirror。打开时，笔画方案空闲时的字母交给 Engine 而不是应用（scheme::LetterPassesWhileIdle）。
inline msime::windows::DedicatedEnglishMirror DedicatedEnglish;
inline std::atomic_bool CapsLockEnabled{false};
inline std::atomic_bool TsfDiagnosticLogEnabled{false};
inline thread_local bool g_connected = false;

} // namespace Global
