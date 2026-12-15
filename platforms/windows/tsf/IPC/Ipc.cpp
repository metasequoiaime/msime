#include "Ipc.h"
#include "ReplyWaitPolicy.h"
#include "PipeRecoveryPolicy.h"
#include "quick_phrase_cursor_pipe.h"
#include "AuxNamedpipeSender.h"
#include "../../../../shared/contracts/ipc_negotiation.h"
#include "../../common/PipeMetadata.h"
#include <algorithm>
#include <cstring>
#include <cwctype>
#include <debugapi.h>
#include <deque>
#include <handleapi.h>
#include <map>
#include <mutex>
#include <minwindef.h>
#include <utility>
#include <winnt.h>
#include <winuser.h>
#include "Globals.h"
#include "FanyDefines.h"
#include "MetasequoiaIME.h"
#include "CompositionProcessorEngine.h"
#include <fmt/xchar.h>
#include "../Utils/PerfTimer.h"

static thread_local HANDLE hPipe = nullptr;
static thread_local uint32_t negotiatedServerCapabilities = 0;
static thread_local std::atomic<uint32_t> *boundWorkerServerCapabilities = nullptr;
// 本线程当前字段的属性（FanyImeFieldTraits），由 NoteFieldTraitsForServer 记下；还没观察过时不报。
static thread_local bool fieldTraitsObserved = false;
static thread_local uint32_t observedFieldTraits = 0;
// 本条 Main 连接上已经报给 Server 的属性。每次协商成功都清掉：新的连接可能连着一个刚启动的 Server，它还不知道。
static thread_local bool fieldTraitsDelivered = false;
static thread_local uint32_t deliveredFieldTraits = 0;
static thread_local HANDLE hFromServerPipe = nullptr;
static thread_local HANDLE hToTsfWorkerThreadPipe = nullptr;

static thread_local FanyImeNamedpipeData namedpipeData = {};
static thread_local FanyImeNamedpipeDataToTsf namedpipeDataFromServer = {};
static thread_local FanyImeNamedpipeDataToTsf transportUnavailableReply = {};
static thread_local std::map<uint64_t, FanyImeNamedpipeDataToTsf> pendingReplies;
static thread_local std::deque<FanyImeNamedpipeDataToTsf> unsolicitedReplies;
static thread_local uint64_t nextRequestId = 0;
static thread_local uint64_t nextFocusSessionToken = 0;
static thread_local const void *boundFocusStateOwner = nullptr;
static thread_local bool *boundFocusResetPending = nullptr;
static thread_local bool *boundActivationRequired = nullptr;
static thread_local std::atomic<uint64_t> *boundExpectedWorkerFocusToken = nullptr;
static thread_local std::atomic<bool> *boundLocalSessionResetPending = nullptr;
static thread_local std::atomic<UINT> *boundLocalSessionResetToken = nullptr;
static thread_local std::atomic<bool> *boundWorkerCommitReady = nullptr;
static thread_local std::atomic<uint64_t> *boundAcknowledgedWorkerFocusToken = nullptr;
static thread_local std::atomic<HANDLE> *boundWorkerPipeHandle = nullptr;
static thread_local std::atomic<UINT> *boundWorkerPipeGeneration = nullptr;

/* Data size transfered from Server process */
static const int ServerDtPipeDataSize = 512;

namespace
{
constexpr size_t MaxPendingReplyCount = 64;
constexpr size_t MaxDiagnosticRecordCount = 256;
constexpr size_t MaxDiagnosticQueuedUnits = 32 * 1024;
constexpr DWORD DiagnosticFlushDelayMs = 250;
std::mutex diagnosticLogMutex;
std::deque<std::wstring> diagnosticLogRecords;
size_t diagnosticLogQueuedUnits = 0;
uint32_t diagnosticLogDroppedCount = 0;
bool diagnosticFlushScheduled = false;
std::atomic<uint64_t> issue47Sequence{0};

std::optional<std::string> diagnostic_record_utf8(std::wstring_view record)
{
    static_assert(sizeof(wchar_t) == sizeof(char16_t));
    std::u16string utf16;
    utf16.reserve(record.size());
    for (const wchar_t unit : record)
    {
        utf16.push_back(static_cast<char16_t>(unit));
    }
    return diagnostic_utf8(utf16);
}

void CALLBACK FlushTsfDiagnosticLogs(PTP_CALLBACK_INSTANCE, PVOID);

// The pipe names are machine-global, so another logged-on user can create them
// first. Only talk to a server in this session; this queries the handle alone,
// so it also works in app container and low integrity hosts. It does not tell
// apart two accounts sharing one session.
bool IsPipeServerInOwnSession(HANDLE pipe)
{
    ULONG serverSession = 0;
    DWORD ownSession = 0;
    return GetNamedPipeServerSessionId(pipe, &serverSession) &&
           ProcessIdToSessionId(GetCurrentProcessId(), &ownSession) && serverSession == ownSession;
}

void ScheduleDiagnosticFlushLocked()
{
    if (diagnosticFlushScheduled)
    {
        return;
    }
    // Each submission takes its own loader reference; the callback hands it to
    // FreeLibraryWhenCallbackReturns. The COM lock count cannot pin the DLL.
    HMODULE module = nullptr;
    if (!GetModuleHandleExW(GET_MODULE_HANDLE_EX_FLAG_FROM_ADDRESS, reinterpret_cast<LPCWSTR>(&FlushTsfDiagnosticLogs),
                            &module))
    {
        return;
    }
    diagnosticFlushScheduled = true;
    if (!TrySubmitThreadpoolCallback(FlushTsfDiagnosticLogs, module, nullptr))
    {
        diagnosticFlushScheduled = false;
        FreeLibrary(module);
    }
}

bool SendDiagnosticBatch(const FanyImeTsfDiagnosticBatchHeader &header, const std::string &payload)
{
    HANDLE pipe = INVALID_HANDLE_VALUE;
    for (int attempt = 0; attempt < 2; ++attempt)
    {
        pipe = CreateFileW(FANY_IME_TSF_DIAGNOSTIC_NAMED_PIPE, GENERIC_WRITE, 0, nullptr, OPEN_EXISTING,
                           SECURITY_SQOS_PRESENT | SECURITY_IDENTIFICATION, nullptr);
        if (pipe != INVALID_HANDLE_VALUE)
        {
            break;
        }
        if (GetLastError() != ERROR_PIPE_BUSY || !WaitNamedPipeW(FANY_IME_TSF_DIAGNOSTIC_NAMED_PIPE, 20))
        {
            break;
        }
    }
    if (pipe == INVALID_HANDLE_VALUE)
    {
        return false;
    }
    if (!IsPipeServerInOwnSession(pipe))
    {
        CloseHandle(pipe);
        return false;
    }

    const size_t payloadBytes = payload.size();
    std::vector<unsigned char> frame(sizeof(header) + payloadBytes);
    memcpy(frame.data(), &header, sizeof(header));
    if (payloadBytes != 0)
    {
        memcpy(frame.data() + sizeof(header), payload.data(), payloadBytes);
    }
    DWORD bytesWritten = 0;
    const BOOL writeResult = WriteFile(pipe, frame.data(), static_cast<DWORD>(frame.size()), &bytesWritten, nullptr);
    CloseHandle(pipe);
    return writeResult && bytesWritten == frame.size();
}

void CALLBACK FlushTsfDiagnosticLogs(PTP_CALLBACK_INSTANCE instance, PVOID context)
{
    FreeLibraryWhenCallbackReturns(instance, static_cast<HMODULE>(context));
    Sleep(DiagnosticFlushDelayMs);

    FanyImeTsfDiagnosticBatchHeader header;
    std::vector<std::string> batchRecords;
    batchRecords.reserve(MaxDiagnosticRecordCount);
    size_t batchBytes = 0;
    bool loggingDisabled = false;
    {
        std::lock_guard lock(diagnosticLogMutex);
        if (!Global::TsfDiagnosticLogEnabled.load(std::memory_order_relaxed))
        {
            diagnosticLogRecords.clear();
            diagnosticLogQueuedUnits = 0;
            diagnosticLogDroppedCount = 0;
            diagnosticFlushScheduled = false;
            loggingDisabled = true;
        }
        else
        {
            const size_t maxPayloadBytes =
                FANY_IME_TSF_DIAGNOSTIC_MAX_FRAME_BYTES - sizeof(FanyImeTsfDiagnosticBatchHeader);
            while (!diagnosticLogRecords.empty())
            {
                const std::wstring &record = diagnosticLogRecords.front();
                const auto recordUnits = record.size();
                const auto encoded = diagnostic_record_utf8(record);
                if (!encoded)
                {
                    diagnosticLogRecords.pop_front();
                    diagnosticLogQueuedUnits -= recordUnits;
                    ++diagnosticLogDroppedCount;
                    continue;
                }
                if (encoded->size() > maxPayloadBytes ||
                    (!batchRecords.empty() && batchBytes + encoded->size() > maxPayloadBytes))
                {
                    if (encoded->size() > maxPayloadBytes)
                    {
                        diagnosticLogRecords.pop_front();
                        diagnosticLogQueuedUnits -= recordUnits;
                        ++diagnosticLogDroppedCount;
                        continue;
                    }
                    break;
                }
                batchBytes += encoded->size();
                diagnosticLogQueuedUnits -= record.size();
                batchRecords.push_back(*encoded);
                diagnosticLogRecords.pop_front();
                ++header.record_count;
                if (batchBytes == maxPayloadBytes)
                {
                    break;
                }
            }
            header.dropped_count = diagnosticLogDroppedCount;
            header.source_process_id = GetCurrentProcessId();
            diagnosticLogDroppedCount = 0;
        }
    }
    if (loggingDisabled)
    {
        return;
    }

    std::string payload;
    payload.reserve(batchBytes);
    for (const std::string &record : batchRecords)
    {
        payload += record;
    }
    header.payload_bytes = static_cast<uint32_t>(payload.size());

    const bool sent = header.record_count != 0 && SendDiagnosticBatch(header, payload);
    {
        std::lock_guard lock(diagnosticLogMutex);
        if (!sent)
        {
            diagnosticLogDroppedCount += header.record_count;
        }
        diagnosticFlushScheduled = false;
        if (!diagnosticLogRecords.empty())
        {
            ScheduleDiagnosticFlushLocked();
        }
    }
}
// These tokens fence messages that can outlive a CMetasequoiaIME instance.
// Per-instance counters can collide after HWND/HANDLE reuse during a rapid
// deactivate/reactivate cycle.
std::atomic<UINT> nextLocalSessionResetToken{0};
std::atomic<UINT> nextWorkerPipeGeneration{0};

uint64_t NextProtocolId(uint64_t &counter)
{
    do
    {
        ++counter;
    } while (counter == FANY_IME_UNSOLICITED_REQUEST_ID || counter == FANY_IME_NO_REQUEST_ID);
    return counter;
}

UINT NextAtomicNonzeroToken(std::atomic<UINT> &counter)
{
    UINT token = 0;
    do
    {
        token = counter.fetch_add(1, std::memory_order_acq_rel) + 1;
    } while (token == 0);
    return token;
}

bool IsLocalSessionResetPending()
{
    return boundLocalSessionResetPending && boundLocalSessionResetPending->load(std::memory_order_acquire);
}

bool IsExpectedWorkerFocusAcknowledged()
{
    if (!boundWorkerCommitReady)
    {
        return true;
    }
    if (!boundExpectedWorkerFocusToken || !boundAcknowledgedWorkerFocusToken)
    {
        return boundWorkerCommitReady->load(std::memory_order_acquire);
    }
    const uint64_t expected = boundExpectedWorkerFocusToken->load(std::memory_order_acquire);
    return expected != 0 && boundWorkerCommitReady->load(std::memory_order_acquire) &&
           boundAcknowledgedWorkerFocusToken->load(std::memory_order_acquire) == expected;
}

void PublishWorkerPipeHandleIfChanged(HANDLE workerPipe)
{
    if (!boundWorkerPipeHandle || boundWorkerPipeHandle->load(std::memory_order_acquire) == workerPipe)
    {
        return;
    }
    if (boundWorkerPipeGeneration)
    {
        boundWorkerPipeGeneration->store(NextAtomicNonzeroToken(nextWorkerPipeGeneration), std::memory_order_release);
    }
    boundWorkerPipeHandle->store(workerPipe, std::memory_order_release);
}

inline bool IsValidPipeHandle(HANDLE hPipeHandle)
{
    return hPipeHandle != nullptr && hPipeHandle != INVALID_HANDLE_VALUE;
}

double GetElapsedMilliseconds(const LARGE_INTEGER &startCounter, const LARGE_INTEGER &endCounter,
                              const LARGE_INTEGER &frequency)
{
    return static_cast<double>(endCounter.QuadPart - startCounter.QuadPart) * 1000.0 /
           static_cast<double>(frequency.QuadPart);
}

uint64_t GetPipeClientId()
{
    thread_local const uint64_t clientId =
        (static_cast<uint64_t>(GetCurrentProcessId()) << 32) | static_cast<uint64_t>(GetCurrentThreadId());
    return clientId;
}

void ClosePipeHandleIfValid(HANDLE &hPipeHandle)
{
    if (IsValidPipeHandle(hPipeHandle))
    {
        CloseHandle(hPipeHandle);
    }
    hPipeHandle = nullptr;
}

void RequestNamedpipeReconnect()
{
    MarkNamedpipeSessionDirty();
    if (Global::msgWndHandle && IsWindow(Global::msgWndHandle))
    {
        PostMessage(Global::msgWndHandle, WM_IpcReconnect, 0, 0);
    }
}

bool IsValidServerReply(const FanyImeNamedpipeDataToTsf &reply)
{
    const auto metadata = FanyImeQuickPhraseCursorPipe::Decode(reply.msg_type, reply.candidate_string,
        std::size(reply.candidate_string), false,
        (negotiatedServerCapabilities & FanyImeProtocol::QuickPhraseCursor) != 0);
    if (!metadata || metadata->messageType > Global::DataFromServerMsgType::ProtocolMismatch)
    {
        return false;
    }

    for (const wchar_t ch : reply.candidate_string)
    {
        if (ch == L'\0')
        {
            return true;
        }
    }
    return false;
}

void CachePendingReply(const FanyImeNamedpipeDataToTsf &reply)
{
    if (reply.msg_type == Global::DataFromServerMsgType::PipeReady ||
        FanyImeProtocol::IsNegotiationReply(reply.msg_type))
    {
        return;
    }
    if (reply.request_id == FANY_IME_UNSOLICITED_REQUEST_ID)
    {
        unsolicitedReplies.push_back(reply);
        while (unsolicitedReplies.size() > MaxPendingReplyCount)
        {
            unsolicitedReplies.pop_front();
        }
        return;
    }
    pendingReplies[reply.request_id] = reply;
    while (pendingReplies.size() > MaxPendingReplyCount)
    {
        pendingReplies.erase(pendingReplies.begin());
    }
}

bool WriteOverlappedWithTimeout(HANDLE hPipeHandle, const void *data, DWORD size, DWORD &bytesWritten)
{
    OVERLAPPED overlapped = {};
    overlapped.hEvent = CreateEventW(nullptr, TRUE, FALSE, nullptr);
    if (!overlapped.hEvent)
    {
        return false;
    }

    BOOL writeResult = WriteFile(hPipeHandle, data, size, &bytesWritten, &overlapped);
    if (!writeResult && GetLastError() == ERROR_IO_PENDING)
    {
        const DWORD waitResult = WaitForSingleObject(overlapped.hEvent, 50);
        if (waitResult == WAIT_OBJECT_0)
        {
            writeResult = GetOverlappedResult(hPipeHandle, &overlapped, &bytesWritten, FALSE);
        }
        else
        {
            CancelIoEx(hPipeHandle, &overlapped);
            // Cancellation can lose a race with normal completion. Preserve a
            // successfully completed hello instead of closing a healthy pipe.
            writeResult = GetOverlappedResult(hPipeHandle, &overlapped, &bytesWritten, TRUE);
        }
    }

    CloseHandle(overlapped.hEvent);
    return writeResult && bytesWritten == size;
}

enum class OverlappedReadResult
{
    Completed,
    TimedOut,
    Failed,
};

OverlappedReadResult ReadOverlappedWithTimeout(HANDLE hPipeHandle, void *data, DWORD size, DWORD timeoutMs,
                                               DWORD &bytesRead)
{
    bytesRead = 0;
    OVERLAPPED overlapped = {};
    overlapped.hEvent = CreateEventW(nullptr, TRUE, FALSE, nullptr);
    if (!overlapped.hEvent)
    {
        return OverlappedReadResult::Failed;
    }

    BOOL readResult = ReadFile(hPipeHandle, data, size, &bytesRead, &overlapped);
    if (!readResult && GetLastError() == ERROR_IO_PENDING)
    {
        const DWORD waitResult = WaitForSingleObject(overlapped.hEvent, timeoutMs);
        if (waitResult == WAIT_OBJECT_0)
        {
            readResult = GetOverlappedResult(hPipeHandle, &overlapped, &bytesRead, FALSE);
        }
        else
        {
            CancelIoEx(hPipeHandle, &overlapped);
            const BOOL completed = GetOverlappedResult(hPipeHandle, &overlapped, &bytesRead, TRUE);
            const DWORD completionError = completed ? ERROR_SUCCESS : GetLastError();
            CloseHandle(overlapped.hEvent);
            if (completed)
            {
                return OverlappedReadResult::Completed;
            }
            return waitResult == WAIT_TIMEOUT && completionError == ERROR_OPERATION_ABORTED
                       ? OverlappedReadResult::TimedOut
                       : OverlappedReadResult::Failed;
        }
    }

    CloseHandle(overlapped.hEvent);
    return readResult ? OverlappedReadResult::Completed : OverlappedReadResult::Failed;
}

bool WaitForReplyPipeReady(HANDLE hPipeHandle)
{
    constexpr DWORD readyTimeoutMs = 250;
    const ULONGLONG deadline = GetTickCount64() + readyTimeoutMs;

    while (true)
    {
        const ULONGLONG now = GetTickCount64();
        if (now >= deadline)
        {
            return false;
        }

        FanyImeNamedpipeDataToTsf reply = {};
        DWORD bytesRead = 0;
        const DWORD remainingMs = static_cast<DWORD>(deadline - now);
        const OverlappedReadResult result =
            ReadOverlappedWithTimeout(hPipeHandle, &reply, sizeof(reply), remainingMs, bytesRead);
        if (result != OverlappedReadResult::Completed || bytesRead != sizeof(reply) || !IsValidServerReply(reply))
        {
            return false;
        }

        if (reply.msg_type == Global::DataFromServerMsgType::PipeReady)
        {
            return reply.request_id == FANY_IME_UNSOLICITED_REQUEST_ID;
        }

        // A reconnect can race with a reply already queued by the Server.
        // Preserve it for its owning edit session and continue waiting for the
        // explicit endpoint-registration acknowledgement.
        CachePendingReply(reply);
    }
}

bool WaitForWorkerPipeReady(HANDLE hPipeHandle)
{
    constexpr DWORD readyTimeoutMs = 250;
    FanyImeNamedpipeDataToTsfWorkerThread reply = {};
    DWORD bytesRead = 0;
    const OverlappedReadResult result =
        ReadOverlappedWithTimeout(hPipeHandle, &reply, sizeof(reply), readyTimeoutMs, bytesRead);
    return result == OverlappedReadResult::Completed && bytesRead == sizeof(reply) &&
           reply.msg_type == Global::DataToTsfWorkerThreadMsgType::PipeReady && reply.data[0] == L'\0';
}

bool WaitForProtocolReady(uint64_t requestId)
{
    negotiatedServerCapabilities = 0;
    if (boundWorkerServerCapabilities) boundWorkerServerCapabilities->store(0, std::memory_order_release);
    const ULONGLONG deadline = GetTickCount64() + 250;
    while (GetTickCount64() < deadline)
    {
        FanyImeNamedpipeDataToTsf reply{};
        DWORD bytesRead = 0;
        const ULONGLONG now = GetTickCount64();
        if (now >= deadline)
            return false;
        const auto result = ReadOverlappedWithTimeout(hFromServerPipe, &reply, sizeof(reply),
                                                      static_cast<DWORD>(deadline - now), bytesRead);
        if (result != OverlappedReadResult::Completed || bytesRead != sizeof(reply) || !IsValidServerReply(reply))
            return false;
        if (FanyImeProtocol::IsNegotiationReply(reply.msg_type) && reply.request_id == requestId)
        {
            const bool accepted = FanyImeProtocol::AcceptReply(reply, requestId);
            if (accepted)
            {
                negotiatedServerCapabilities = FanyImeProtocol::ReplyCapabilities(reply);
                if (boundWorkerServerCapabilities)
                    boundWorkerServerCapabilities->store(negotiatedServerCapabilities, std::memory_order_release);
                fieldTraitsDelivered = false;
            }
            return accepted;
        }
        CachePendingReply(reply);
    }
    return false;
}

bool WritePipeHello(HANDLE hPipeHandle, UINT pipeRole)
{
    DWORD bytesWritten = 0;
    if (pipeRole == FanyImePipeRole::Main)
    {
        const auto hello =
            FanyImeProtocol::Hello(GetPipeClientId(), NextProtocolId(nextRequestId),
                                   FanyImeProtocol::Capabilities | FanyImeProtocol::CharacterSetShortcut |
                                       FanyImeProtocol::CandidateContinuation |
                                       FanyImeProtocol::UiLessCandidates | FanyImeProtocol::CheckedUiLessSelection |
                      FanyImeProtocol::HostOnlineCandidates | FanyImeProtocol::GroupedPanelKeys |
                      FanyImeProtocol::OrderedPreferences |
                                       FanyImeProtocol::KeyboardCompositionCancel |
                                       FanyImeProtocol::GameHostCandidate | FanyImeProtocol::FieldTraits |
                                       FanyImeProtocol::QuickPhraseCursor | FanyImeProtocol::CloudClipboardShortcut |
                                       FanyImeProtocol::JapaneseToggleShortcut |
                                       FanyImeProtocol::ShiftCandidateSelection |
                                       FanyImeProtocol::TrilingualCycle);
        BOOL ret = WriteFile(hPipeHandle, &hello, sizeof(hello), &bytesWritten, NULL);
        // Never authorize keys from merely writing a hello. An old Server
        // without negotiation times out into the existing raw-input fallback.
        return ret && bytesWritten == sizeof(hello) && WaitForProtocolReady(hello.request_id);
    }

    FanyImePipeHello hello = {};
    hello.client_id = GetPipeClientId();
    hello.pipe_role = pipeRole;
    return WriteOverlappedWithTimeout(hPipeHandle, &hello, sizeof(hello), bytesWritten);
}

bool TryOpenClientPipe(HANDLE &hPipeHandle, const wchar_t *pipeName, UINT pipeRole)
{
    if (IsValidPipeHandle(hPipeHandle))
    {
        if (pipeRole == FanyImePipeRole::ToTsfWorkerThread && boundWorkerPipeHandle &&
            boundWorkerPipeHandle->load(std::memory_order_acquire) != hPipeHandle)
        {
            // IpcWorkerThread clears the published atomic only after its
            // OVERLAPPED read has completed. A still-nonnull TLS handle is
            // therefore a stale endpoint and is now safe to close/re-register;
            // do not publish it again before the queued disconnect message.
            MarkNamedpipeSessionDirty();
            ClosePipeHandleIfValid(hPipeHandle);
        }
        else
        {
            if (pipeRole != FanyImePipeRole::ToTsf)
            {
                // Main is synchronous and is validated by its NOWAIT write. The
                // worker pipe can have a read outstanding on another thread, which
                // is responsible for reporting disconnection.
                return true;
            }

            // The reply pipe is overlapped and has no outstanding operation here,
            // so PeekNamedPipe is a nonblocking liveness probe. A stale non-null
            // HANDLE after Server restart must not authorize the first new key.
            DWORD bytesAvailable = 0;
            if (PeekNamedPipe(hPipeHandle, nullptr, 0, nullptr, &bytesAvailable, nullptr))
            {
                return true;
            }

            MarkNamedpipeSessionDirty();
            ClosePipeHandleIfValid(hPipeHandle);
            ResetNamedpipeReplyState();
        }
    }

    // The pipe name lives in the machine-global namespace, so whichever
    // process answers is not necessarily the Server, nor even the same
    // account. SECURITY_SQOS_PRESENT | SECURITY_IDENTIFICATION lets it check
    // who connected but never act as this thread, which matters most for the
    // app container and low integrity hosts the TIP is loaded into.
    const DWORD flags = SECURITY_SQOS_PRESENT | SECURITY_IDENTIFICATION |
                        (pipeRole == FanyImePipeRole::Main ? 0 : FILE_FLAG_OVERLAPPED);
    HANDLE openedPipe = CreateFile(   //
        pipeName,                     //
        GENERIC_READ | GENERIC_WRITE, //
        0,                            //
        nullptr,                      //
        OPEN_EXISTING,                //
        flags,                        //
        nullptr                       //
    );

    if (openedPipe == INVALID_HANDLE_VALUE)
    {
        if (GetLastError() == ERROR_PIPE_BUSY && WaitNamedPipeW(pipeName, 10))
        {
            openedPipe = CreateFileW(pipeName, GENERIC_READ | GENERIC_WRITE, 0, nullptr, OPEN_EXISTING, flags, nullptr);
        }
    }

    if (openedPipe == INVALID_HANDLE_VALUE)
    {
        return false;
    }
    if (!IsPipeServerInOwnSession(openedPipe))
    {
        // Nothing, not even the hello, goes to a server in another session.
        CloseHandle(openedPipe);
        return false;
    }

    hPipeHandle = openedPipe;
    // Main writes are NOWAIT. Both receive pipes use true overlapped I/O with
    // explicit deadlines, so neither can stall the host UI thread.
    DWORD readMode = PIPE_READMODE_MESSAGE | (pipeRole == FanyImePipeRole::Main ? PIPE_NOWAIT : PIPE_WAIT);
    if (!SetNamedPipeHandleState(hPipeHandle, &readMode, nullptr, nullptr))
    {
        ClosePipeHandleIfValid(hPipeHandle);
        return false;
    }
    if (!WritePipeHello(hPipeHandle, pipeRole))
    {
        ClosePipeHandleIfValid(hPipeHandle);
        return false;
    }
    if (pipeRole == FanyImePipeRole::ToTsf && !WaitForReplyPipeReady(hPipeHandle))
    {
        // A successful CreateFile/hello write does not mean the Server has
        // registered this reverse endpoint yet. Do not allow a key request to
        // overtake registration and lose its reply.
        ClosePipeHandleIfValid(hPipeHandle);
        return false;
    }
    if (pipeRole == FanyImePipeRole::ToTsfWorkerThread && !WaitForWorkerPipeReady(hPipeHandle))
    {
        // Do not publish a worker handle until the Server has installed the
        // exact endpoint. This prevents Main/Activated from overtaking the
        // worker hello on cold start or under scheduler pressure.
        ClosePipeHandleIfValid(hPipeHandle);
        return false;
    }
    if (pipeRole == FanyImePipeRole::ToTsfWorkerThread)
    {
        // Every physical worker endpoint needs a new activation token.  A
        // registration ACK only proves that the endpoint exists; it does not
        // authorize commits from the preceding endpoint/focus generation.
        RequireNamedpipeFocusActivation();
    }
    if (msime::windows::tsf::ReopenMainAfterPipeOpen(pipeRole))
    {
        ClosePipeHandleIfValid(hPipe);
    }
    return true;
}
} // namespace

void BindNamedpipeFocusState(const void *owner, bool *focusResetPending, bool *activationRequired,
                             std::atomic<uint64_t> *expectedWorkerFocusToken,
                             std::atomic<bool> *localSessionResetPending, std::atomic<UINT> *localSessionResetToken,
                             std::atomic<bool> *workerCommitReady, std::atomic<uint64_t> *acknowledgedWorkerFocusToken,
                             std::atomic<HANDLE> *workerPipeHandle, std::atomic<UINT> *workerPipeGeneration,
                             std::atomic<uint32_t> *workerServerCapabilities)
{
    boundFocusStateOwner = owner;
    boundFocusResetPending = focusResetPending;
    boundActivationRequired = activationRequired;
    boundExpectedWorkerFocusToken = expectedWorkerFocusToken;
    boundLocalSessionResetPending = localSessionResetPending;
    boundLocalSessionResetToken = localSessionResetToken;
    boundWorkerCommitReady = workerCommitReady;
    boundAcknowledgedWorkerFocusToken = acknowledgedWorkerFocusToken;
    boundWorkerPipeHandle = workerPipeHandle;
    boundWorkerPipeGeneration = workerPipeGeneration;
    boundWorkerServerCapabilities = workerServerCapabilities;
    if (boundWorkerServerCapabilities)
        boundWorkerServerCapabilities->store(negotiatedServerCapabilities, std::memory_order_release);
}

uint64_t GetNamedpipeClientId()
{
    return GetPipeClientId();
}

uint64_t GetNamedpipeFocusToken()
{
    return boundExpectedWorkerFocusToken ? boundExpectedWorkerFocusToken->load(std::memory_order_acquire) : 0;
}

void UnbindNamedpipeFocusState(const void *owner)
{
    if (owner == nullptr || boundFocusStateOwner != owner)
    {
        return;
    }
    if (boundWorkerServerCapabilities) boundWorkerServerCapabilities->store(0, std::memory_order_release);
    boundWorkerServerCapabilities = nullptr;
    boundFocusStateOwner = nullptr;
    boundFocusResetPending = nullptr;
    boundActivationRequired = nullptr;
    boundExpectedWorkerFocusToken = nullptr;
    boundLocalSessionResetPending = nullptr;
    boundLocalSessionResetToken = nullptr;
    boundWorkerCommitReady = nullptr;
    boundAcknowledgedWorkerFocusToken = nullptr;
    boundWorkerPipeHandle = nullptr;
    boundWorkerPipeGeneration = nullptr;
}

bool IsNamedpipeFocusStateOwner(const void *owner)
{
    return owner != nullptr && boundFocusStateOwner == owner;
}

UINT BeginNamedpipeLocalSessionReset()
{
    if (!boundLocalSessionResetPending || !boundLocalSessionResetToken)
    {
        return 0;
    }
    const UINT token = NextAtomicNonzeroToken(nextLocalSessionResetToken);
    boundLocalSessionResetToken->store(token, std::memory_order_release);
    boundLocalSessionResetPending->store(true, std::memory_order_release);
    return token;
}

void InvalidateNamedpipeWorkerGeneration()
{
    if (boundWorkerPipeGeneration)
    {
        boundWorkerPipeGeneration->store(NextAtomicNonzeroToken(nextWorkerPipeGeneration), std::memory_order_release);
    }
}

void RequireNamedpipeFocusActivation()
{
    if (boundActivationRequired)
    {
        *boundActivationRequired = true;
    }
    const uint64_t token = NextProtocolId(nextFocusSessionToken);
    if (boundExpectedWorkerFocusToken)
    {
        boundExpectedWorkerFocusToken->store(token, std::memory_order_release);
    }
    if (boundWorkerCommitReady)
    {
        boundWorkerCommitReady->store(false, std::memory_order_release);
    }
    if (boundAcknowledgedWorkerFocusToken)
    {
        boundAcknowledgedWorkerFocusToken->store(0, std::memory_order_release);
    }
}

void MarkNamedpipeFocusLost()
{
    if (boundFocusResetPending)
    {
        *boundFocusResetPending = true;
    }
    if (boundActivationRequired)
    {
        *boundActivationRequired = false;
    }
    if (boundExpectedWorkerFocusToken)
    {
        boundExpectedWorkerFocusToken->store(0, std::memory_order_release);
    }
    if (boundWorkerCommitReady)
    {
        boundWorkerCommitReady->store(false, std::memory_order_release);
    }
    if (boundAcknowledgedWorkerFocusToken)
    {
        boundAcknowledgedWorkerFocusToken->store(0, std::memory_order_release);
    }
    // Frames from the focus epoch that just ended must not survive into the
    // next explicit activation. This handle has no outstanding worker read.
    ClosePipeHandleIfValid(hFromServerPipe);
    ResetNamedpipeReplyState();
}

void MarkNamedpipeSessionDirty()
{
    // A transport failure must not manufacture a focus transition. Preserve
    // a real OnKillThreadFocus suspension that is already pending, but leave
    // a currently focused session's flag false.
    RequireNamedpipeFocusActivation();
    ClosePipeHandleIfValid(hFromServerPipe);
    ResetNamedpipeReplyState();

    bool shouldPostReset = false;
    UINT resetToken = 0;
    if (boundLocalSessionResetPending && !boundLocalSessionResetPending->exchange(true, std::memory_order_acq_rel))
    {
        resetToken = BeginNamedpipeLocalSessionReset();
        shouldPostReset = resetToken != 0;
    }
    bool resetDelivered = !shouldPostReset;
    const HWND ownerWindow = Global::msgWndHandle;
    if (shouldPostReset && ownerWindow && IsWindow(ownerWindow))
    {
        resetDelivered = PostMessage(ownerWindow, WM_IpcSessionDirty, static_cast<WPARAM>(resetToken), 0) != FALSE;
        if (!resetDelivered && GetWindowThreadProcessId(ownerWindow, nullptr) == GetCurrentThreadId())
        {
            SendMessage(ownerWindow, WM_IpcSessionDirty, static_cast<WPARAM>(resetToken), 0);
            resetDelivered = true;
        }
    }
    if (shouldPostReset && !resetDelivered && boundLocalSessionResetPending && boundLocalSessionResetToken &&
        boundLocalSessionResetToken->load(std::memory_order_acquire) == resetToken)
    {
        // No message can run the local cancel.  Release only the exact token;
        // the activation/transport dirty flags remain and the next key will
        // retry the lifecycle handshake.
        boundLocalSessionResetPending->store(false, std::memory_order_release);
    }
}

bool MarkNamedpipeSessionDirtyForOwner(const void *owner)
{
    if (!IsNamedpipeFocusStateOwner(owner))
    {
        return false;
    }
    MarkNamedpipeSessionDirty();
    return true;
}

int InitNamedpipe()
{
    return ConnectToAllNamedpipe();
}

int ConnectToAllNamedpipe()
{
    if (!TryOpenClientPipe(hFromServerPipe, FANY_IME_TO_TSF_NAMED_PIPE, FanyImePipeRole::ToTsf))
    {
        return 0;
    }
    if (!TryOpenClientPipe(hToTsfWorkerThreadPipe, FANY_IME_TO_TSF_WORKER_THREAD_NAMED_PIPE,
                           FanyImePipeRole::ToTsfWorkerThread))
    {
        return 0;
    }

    // Publish the ACKed worker endpoint before attempting Main. If Main is
    // unavailable, the next retry must keep this healthy endpoint instead of
    // mistaking its still-private TLS handle for a stale registration.
    PublishWorkerPipeHandleIfChanged(hToTsfWorkerThreadPipe);
    if (IsLocalSessionResetPending())
    {
        return 0;
    }

    // Open Main last. Once it exists, a key may be sent immediately, so both
    // reverse channels must already have completed their hello handshakes.
    return TryOpenClientPipe(hPipe, FANY_IME_NAMED_PIPE, FanyImePipeRole::Main) ? 1 : 0;
}

int ConnectToTsfNamedpipe()
{
    return TryOpenClientPipe(hFromServerPipe, FANY_IME_TO_TSF_NAMED_PIPE, FanyImePipeRole::ToTsf) ? 1 : 0;
}

int CloseIpc()
{
    //
    // Namedpipe
    //
    CloseNamedpipe();

    //
    // Events
    //
    for (const auto &eventName : FANY_IME_EVENT_ARRAY)
    {
        HANDLE hEvent = OpenEventW( //
            EVENT_ALL_ACCESS,       //
            FALSE,                  //
            eventName.c_str()       //
        );                          //
        if (hEvent)
        {
            CloseHandle(hEvent);
        }
    }

    return 0;
}

int CloseNamedpipe()
{
    negotiatedServerCapabilities = 0;
    if (boundWorkerServerCapabilities) boundWorkerServerCapabilities->store(0, std::memory_order_release);
    ClosePipeHandleIfValid(hPipe);
    ClosePipeHandleIfValid(hFromServerPipe);
    ClosePipeHandleIfValid(hToTsfWorkerThreadPipe);
    ResetNamedpipeReplyState();
    return 0;
}

void ResetNamedpipeReplyState()
{
    pendingReplies.clear();
    unsolicitedReplies.clear();
}

bool SupportsQuickPhraseCursor()
{
    return hPipe && hPipe != INVALID_HANDLE_VALUE &&
           (negotiatedServerCapabilities & FanyImeProtocol::QuickPhraseCursor) != 0;
}

bool SupportsCharacterSetShortcut()
{
    return hPipe && hPipe != INVALID_HANDLE_VALUE &&
           (negotiatedServerCapabilities & FanyImeProtocol::CharacterSetShortcut) != 0;
}

bool SupportsShiftCandidateSelection()
{
    return hPipe && hPipe != INVALID_HANDLE_VALUE &&
           (negotiatedServerCapabilities & FanyImeProtocol::ShiftCandidateSelection) != 0;
}

bool SupportsGroupedPanelKeys()
{
    return hPipe && hPipe != INVALID_HANDLE_VALUE &&
           (negotiatedServerCapabilities & FanyImeProtocol::GroupedPanelKeys) != 0;
}

bool SupportsOrderedPreferences()
{
    return hPipe && hPipe != INVALID_HANDLE_VALUE &&
           (negotiatedServerCapabilities & FanyImeProtocol::OrderedPreferences) != 0;
}

bool SupportsJapaneseToggleShortcut()
{
    return hPipe && hPipe != INVALID_HANDLE_VALUE &&
           (negotiatedServerCapabilities & FanyImeProtocol::JapaneseToggleShortcut) != 0;
}

bool SupportsTrilingualCycle()
{
    return hPipe && hPipe != INVALID_HANDLE_VALUE &&
           (negotiatedServerCapabilities & FanyImeProtocol::TrilingualCycle) != 0;
}

bool SupportsCloudClipboardShortcut()
{
    return hPipe && hPipe != INVALID_HANDLE_VALUE &&
           (negotiatedServerCapabilities & FanyImeProtocol::CloudClipboardShortcut) != 0;
}

bool SupportsCheckedUiLessSelection()
{
    return hPipe && hPipe != INVALID_HANDLE_VALUE &&
           (negotiatedServerCapabilities & FanyImeProtocol::CheckedUiLessSelection) != 0;
}

void Global::ResetForcedOverlayAnchor()
{
    if (Global::ForceOverlayCandidate)
    {
        Global::Point[0] = 0;
        Global::Point[1] = Global::INVALID_Y;
    }
}

bool SupportsGameHostCandidate()
{
    return hPipe && hPipe != INVALID_HANDLE_VALUE &&
           (negotiatedServerCapabilities & FanyImeProtocol::GameHostCandidate) != 0;
}

bool SupportsFieldTraits()
{
    return hPipe && hPipe != INVALID_HANDLE_VALUE &&
           (negotiatedServerCapabilities & FanyImeProtocol::FieldTraits) != 0;
}

void NoteFieldTraitsForServer(uint32_t traits)
{
    observedFieldTraits = traits & FanyImeFieldTraits::Reported;
    fieldTraitsObserved = true;
}

bool SupportsKeyboardCompositionCancel(const void *owner)
{
    return IsNamedpipeFocusStateOwner(owner) && hPipe && hPipe != INVALID_HANDLE_VALUE &&
           (negotiatedServerCapabilities & FanyImeProtocol::KeyboardCompositionCancel) != 0;
}

HANDLE GetToTsfWorkerThreadNamedpipe()
{
    return hToTsfWorkerThreadPipe;
}

/**
 * @brief
 *
 * @param keycode
 * @param modifiers_down
 * @param point
 * @param pinyin_length
 * @param pinyin_string
 * @param write_flag
 * @return int
 */
int WriteDataToNamedPipe(              //
    UINT keycode,                      //
    WCHAR wch,                         //
    UINT modifiers_down,               //
    const int point[2],                //
    int pinyin_length,                 //
    const std::wstring &pinyin_string, //
    UINT write_flag                    //
)
{
    // Every logical event starts from a clean packet so status/UI events can
    // never leak key or pinyin data from the preceding request.
    namedpipeData = {};

    if (write_flag >> 0 & 1u)
    {
        namedpipeData.keycode = keycode;
    }

    if (write_flag >> 1 & 1u)
    {
        namedpipeData.wch = wch;
    }

    if (write_flag >> 2 & 1u)
    {
        namedpipeData.modifiers_down = modifiers_down;
    }

    if (write_flag >> 3 & 1u)
    {
        namedpipeData.point[0] = point[0];
        namedpipeData.point[1] = point[1];
    }

    if (write_flag >> 4 & 1u)
    {
        namedpipeData.pinyin_length = max(0, min(pinyin_length, 127));
    }

    if (write_flag >> 5 & 1u)
    {
        const size_t copyLength = min(pinyin_string.size(), _countof(namedpipeData.pinyin_string) - 1);
        wmemcpy(namedpipeData.pinyin_string, pinyin_string.data(), copyLength);
        namedpipeData.pinyin_string[copyLength] = L'\0';
        namedpipeData.pinyin_length = static_cast<int>(copyLength);
    }

    return 0;
}

KeyEventSendResult SendKeyEventToUIProcess(uint64_t *requestId)
{
    return SendKeyEventToUIProcessViaNamedPipe(requestId);
}

void DebugTsfKeyLatency(const wchar_t *stage, uint64_t requestId, double elapsedMs, HRESULT result)
{
    constexpr double kSlowStageThresholdMs = 8.0;
    if (!Global::TsfDiagnosticLogEnabled.load(std::memory_order_relaxed) ||
        (elapsedMs < kSlowStageThresholdMs && SUCCEEDED(result)))
    {
        return;
    }

    const std::wstring message =
        fmt::format(L"[msime][key-latency] side=tsf stage={} request={} elapsed_ms={:.3f} result=0x{:08X} process={}\n",
                    stage, requestId, elapsedMs, static_cast<unsigned long>(result),
                    Global::current_process_name.empty() ? L"unknown" : Global::current_process_name);
    QueueTsfDiagnosticLog(message);
}

void DebugTsfSmartPunctuation(WCHAR preceding, bool shadowValid, bool asciiResult)
{
    if (!Global::TsfDiagnosticLogEnabled.load(std::memory_order_relaxed))
    {
        return;
    }

    // Only the class of the character is recorded: the preceding character is
    // the user's text, and which key asked is what the settings page already
    // says. Both facts stay classes, so the log cannot be read as content.
    const wchar_t *before = L"other";
    if (preceding == 0)
    {
        before = L"none";
    }
    else if (preceding >= L'0' && preceding <= L'9')
    {
        before = L"digit";
    }
    else if ((preceding >= L'A' && preceding <= L'Z') || (preceding >= L'a' && preceding <= L'z'))
    {
        before = L"letter";
    }

    const std::wstring message = fmt::format(L"[msime][smart-punctuation] before={} shadow={} result={} process={}\n",
                                             before, shadowValid ? L"yes" : L"no",
                                             asciiResult ? L"ascii" : L"chinese",
                                             Global::current_process_name.empty() ? L"unknown"
                                                                                 : Global::current_process_name);
    QueueTsfDiagnosticLog(message);
}

void DebugTsfIssue47(const wchar_t *stage, uint64_t requestId, UINT code, WCHAR wch, UINT category, UINT function,
                     int eaten, BOOL composing, size_t virtualKeyLength, HRESULT result, uint64_t correlationToken)
{
    if (!Global::TsfDiagnosticLogEnabled.load(std::memory_order_relaxed))
    {
        return;
    }

    // This is an explicitly enabled, short-lived diagnostic trace. Keep both
    // the VK and translated code point so a TestKeyDown can be matched to the
    // exact OnKeyDown/edit-session path. Composition/candidate/document text
    // is deliberately still excluded.
    const wchar_t *keyClass = L"other";
    if (wch != L'\0' && std::iswprint(static_cast<wint_t>(wch)) != 0)
    {
        keyClass = L"printable";
    }
    else if (code == VK_BACK)
    {
        keyClass = L"backspace";
    }
    else if (code == VK_DELETE)
    {
        keyClass = L"delete";
    }
    else if (code == VK_LEFT || code == VK_RIGHT || code == VK_UP || code == VK_DOWN || code == VK_HOME ||
             code == VK_END || code == VK_PRIOR || code == VK_NEXT)
    {
        keyClass = L"navigation";
    }
    else if (code == VK_SHIFT || code == VK_CONTROL || code == VK_MENU || code == VK_LWIN || code == VK_RWIN)
    {
        keyClass = L"modifier";
    }
    else if (code == VK_RETURN || code == VK_SPACE || code == VK_TAB || code == VK_ESCAPE)
    {
        keyClass = L"control";
    }
    const wchar_t keyText[2] = {wch != L'\0' && std::iswprint(static_cast<wint_t>(wch)) != 0 ? wch : L'-', L'\0'};

    const uint64_t sequence = issue47Sequence.fetch_add(1, std::memory_order_relaxed) + 1;
    const std::wstring message =
        fmt::format(L"[msime][issue47] seq={} stage={} request={} vk=0x{:02X} wch=U+{:04X} key={} "
                    L"key_class={} category={} function={} eaten={} composing={} buffer_len={} "
                    L"result=0x{:08X} correlation={} process={}\n",
                    sequence, stage, requestId, code, static_cast<unsigned int>(wch), keyText, keyClass, category,
                    function, eaten, composing ? 1 : 0, virtualKeyLength, static_cast<unsigned long>(result),
                    correlationToken, Global::current_process_name.empty() ? L"unknown" : Global::current_process_name);
    QueueTsfDiagnosticLog(message);
}

void QueueTsfDiagnosticLog(const std::wstring &line)
{
    if (!Global::TsfDiagnosticLogEnabled.load(std::memory_order_relaxed))
    {
        return;
    }

    std::wstring sanitized = line;
    for (wchar_t &ch : sanitized)
    {
        if (ch == L'\r' || ch == L'\n')
        {
            ch = L' ';
        }
    }
    while (!sanitized.empty() && sanitized.back() == L' ')
    {
        sanitized.pop_back();
    }
    constexpr size_t MaxSingleRecordUnits = 1024;
    if (sanitized.size() > MaxSingleRecordUnits)
    {
        sanitized.resize(MaxSingleRecordUnits);
    }
    SYSTEMTIME sourceTime{};
    GetLocalTime(&sourceTime);
    sanitized =
        fmt::format(L"[tsf source={:04}-{:02}-{:02} {:02}:{:02}:{:02}.{:03} p{}:t{} tick={}] {}\n", sourceTime.wYear,
                    sourceTime.wMonth, sourceTime.wDay, sourceTime.wHour, sourceTime.wMinute, sourceTime.wSecond,
                    sourceTime.wMilliseconds, GetCurrentProcessId(), GetCurrentThreadId(), GetTickCount64(), sanitized);

    std::lock_guard lock(diagnosticLogMutex);
    while (!diagnosticLogRecords.empty() && (diagnosticLogRecords.size() >= MaxDiagnosticRecordCount ||
                                             diagnosticLogQueuedUnits + sanitized.size() > MaxDiagnosticQueuedUnits))
    {
        diagnosticLogQueuedUnits -= diagnosticLogRecords.front().size();
        diagnosticLogRecords.pop_front();
        ++diagnosticLogDroppedCount;
    }
    diagnosticLogQueuedUnits += sanitized.size();
    diagnosticLogRecords.push_back(std::move(sanitized));
    ScheduleDiagnosticFlushLocked();
}

int SendHideCandidateWndEventToUIProcess()
{
    return SendHideCandidateWndEventToUIProcessViaNamedPipe();
}

int SendShowCandidateWndEventToUIProcess()
{
    return SendShowCandidateWndEventToUIProcessViaNamedPipe();
}

int SendMoveCandidateWndEventToUIProcess()
{
    return SendMoveCandidateWndEventToUIProcessViaNamedPipe();
}

int SendLangbarRightClickEventToUIProcess(const RECT *prcArea)
{
    return SendLangbarRightClickEventToUIProcessViaNamedPipe(prcArea);
}

//
// Named pipe
//

bool SendToNamedpipe(bool *deliveryAmbiguous = nullptr)
{
    if (deliveryAmbiguous)
    {
        *deliveryAmbiguous = false;
    }
    FanyImeNamedpipeData packet = namedpipeData;
    packet.client_id = GetPipeClientId();
    const bool isLifecyclePacket = packet.event_type == FanyImePipeEventType::ClientHello ||
                                   packet.event_type == FanyImePipeEventType::ClientActivated ||
                                   packet.event_type == FanyImePipeEventType::ClientDeactivated ||
                                   packet.event_type == FanyImePipeEventType::ClientSuspended;

    // Tell Server never to raise an IME HWND for UILess hosts (games / fullscreen).
    if (Global::IsUiLessMode() && (packet.event_type == FanyImePipeEventType::KeyEvent ||
                                   packet.event_type == FanyImePipeEventType::ShowCandidateWnd ||
                                   packet.event_type == FanyImePipeEventType::MoveCandidateWnd ||
                                   packet.event_type == FanyImePipeEventType::HideCandidateWnd))
    {
        packet.modifiers_down |= FanyImePipeFlags::UiLess;
    }
    if (packet.event_type == FanyImePipeEventType::ClientActivated && Global::HostUiLessMode)
    {
        packet.keycode = 1;
    }

    // Lifecycle packets are used by Ensure... itself. Every other packet is
    // authorized only after reverse registration, worker publication, exact
    // token activation, and the worker's FocusSessionReady echo. Preserve the
    // staged packet because Ensure... emits lifecycle packets through this
    // same thread-local buffer.
    if (!isLifecyclePacket)
    {
        if (!Global::g_connected || !EnsureNamedpipeFocusSessionActivated())
        {
            namedpipeData = packet;
            return false;
        }
        namedpipeData = packet;
    }

    const bool mainPipeWasOpen = IsValidPipeHandle(hPipe);

    if (!TryOpenClientPipe(hPipe, FANY_IME_NAMED_PIPE, FanyImePipeRole::Main))
    {
        RequestNamedpipeReconnect();
        return false;
    }

    // A newly opened Main cannot authorize an ordinary packet by itself. In
    // normal operation the barrier above already opened Main; reaching this
    // branch means the transport changed underneath that barrier.
    if (!isLifecyclePacket && !mainPipeWasOpen)
    {
        RequestNamedpipeReconnect();
        return false;
    }
    if (!isLifecyclePacket && (IsLocalSessionResetPending() || !IsExpectedWorkerFocusAcknowledged()))
    {
        // The worker reader can report a disconnect concurrently with the UI
        // thread returning from Ensure. Recheck the exact acknowledgement at
        // the final write boundary instead of sending into an epoch whose
        // result channel has already disappeared.
        RequestNamedpipeReconnect();
        return false;
    }

    // 只有旧管道路径请求 Server 页面；有效的 TIP 会话要保留自己的候选身份。
    if ((packet.modifiers_down & FanyImePipeFlags::UiLess) &&
        (negotiatedServerCapabilities & FanyImeProtocol::UiLessCandidates))
    {
        const auto *service = static_cast<const CMetasequoiaIME *>(boundFocusStateOwner);
        auto *engine = service ? service->GetCompositionProcessorEngine() : nullptr;
        auto *host = engine ? engine->GetHostEngineAdapter() : nullptr;
        if (!host || !host->valid())
            packet.modifiers_down |= FanyImePipeFlags::ServerUiLessCandidates;
    }

    // 强制叠加的游戏会话。放在最终的重连和确认检查之后：Main 管道在 EnsureNamedpipeFocusSessionActivated 里才打开并协商，放在前面的话，首次按键和 Server 重启后的第一次按键都拿不到协商结果。
    if (Global::ForceOverlayCandidate && (packet.event_type == FanyImePipeEventType::KeyEvent ||
                                          packet.event_type == FanyImePipeEventType::ShowCandidateWnd ||
                                          packet.event_type == FanyImePipeEventType::MoveCandidateWnd ||
                                          packet.event_type == FanyImePipeEventType::HideCandidateWnd))
    {
        // GameHost 只能设在这四类包上，StatusSnapshot/FocusRestored 带上它会被读错全角状态或判为非法帧。按键包本身不带坐标，WriteDataToNamedPipe 清空后是 (100,100)，这里补上当前锚点，没有锚点时是 INVALID_Y。坐标也只在协商到能力位后才补：旧 Server 对 INVALID_Y 的可见快照只隐藏、不发渲染回执，每个选词键都会白等回执超时。
        if (SupportsGameHostCandidate())
        {
            packet.modifiers_down |= msime::windows::PipeMetadata::GameHost;
            if (packet.event_type == FanyImePipeEventType::KeyEvent)
            {
                packet.point[0] = Global::Point[0];
                packet.point[1] = Global::Point[1];
            }
        }
    }

    // 字段属性排在 ClientActivated、按键、状态快照和 FocusRestored 前面，同一条 Main 连接按序投递，Server 处理它们之前已经知道这个字段是不是密码框：激活时 Server 先报属性再让会话成为背景音乐的所有者，用的就是这一次的属性。也放在最终检查之后，理由同上：协商结果要等 Main 打开之后才有。只在协商到 FieldTraits 时发，旧 Server 会把这个事件当作非法帧断开连接。
    if (fieldTraitsObserved && SupportsFieldTraits() &&
        (!fieldTraitsDelivered || deliveredFieldTraits != observedFieldTraits) &&
        (packet.event_type == FanyImePipeEventType::ClientActivated ||
         packet.event_type == FanyImePipeEventType::KeyEvent ||
         packet.event_type == FanyImePipeEventType::StatusSnapshot ||
         packet.event_type == FanyImePipeEventType::FocusRestored))
    {
        FanyImeNamedpipeData traits{};
        traits.event_type = FanyImePipeEventType::FieldTraits;
        traits.client_id = packet.client_id;
        traits.keycode = observedFieldTraits;
        DWORD traitsWritten = 0;
        if (!WriteFile(hPipe, &traits, sizeof(traits), &traitsWritten, nullptr) || traitsWritten != sizeof(traits))
        {
            // 后面的包还没写，这次送达是确定的失败，不是含糊的；连接照常重建，新连接协商后重报属性。
            ClosePipeHandleIfValid(hPipe);
            RequestNamedpipeReconnect();
            return false;
        }
        fieldTraitsDelivered = true;
        deliveredFieldTraits = observedFieldTraits;
    }

    if (packet.event_type == FanyImePipeEventType::UiLessSelect)
    {
        const auto request = FanyImeUiLessSelection::Decode(packet);
        if (!SupportsCheckedUiLessSelection() || !request || request->focus != GetNamedpipeFocusToken())
            return false;
    }
    DWORD bytesWritten = 0;
    if (WriteFile(hPipe, &packet, sizeof(packet), &bytesWritten, nullptr) && bytesWritten == sizeof(packet))
    {
        return true;
    }

    // Delivery is ambiguous after any failed write. Never replay an old
    // activation token, key, status, or UI command on a replacement Main.
    // The reconnect timer performs the complete reset/deactivate/activate
    // transaction, followed by a fresh full status snapshot.
    if (deliveryAmbiguous)
    {
        *deliveryAmbiguous = true;
    }
    ClosePipeHandleIfValid(hPipe);
    RequestNamedpipeReconnect();
    return false;
}

/**
 * @brief Clear namedpipe data if exists, cause sometimes there may be some useless data sent by last key event from
 * server
 *
 */
void ClearNamedpipeDataIfExists()
{
    // Request IDs make destructive draining both unnecessary and incorrect: an async edit session may still own any frame currently in this pipe. Mismatched replies are retained by TryReadData... in pendingReplies.
}

/**
 * @brief Try to read selected candiate string data from server pipe with timeout
 *
 * @return struct FanyImeNamedpipeDataToTsf*
 */
struct FanyImeNamedpipeDataToTsf *TryReadDataFromServerPipeWithTimeout(uint64_t expectedRequestId)
{
    return TryReadDataFromServerPipeWithTimeout(expectedRequestId, true);
}

struct FanyImeNamedpipeDataToTsf *TryReadDataFromServerPipeWithTimeout(uint64_t expectedRequestId,
                                                                       bool abortTransportOnTimeout)
{
    return TryReadDataFromServerPipeWithTimeout(
        expectedRequestId, abortTransportOnTimeout,
        msime::windows::tsf::ServerReplyWaitBudgetMs(abortTransportOnTimeout));
}

struct FanyImeNamedpipeDataToTsf *TryReadDataFromServerPipeWithTimeout(uint64_t expectedRequestId,
                                                                       bool abortTransportOnTimeout,
                                                                       std::size_t waitBudgetMs)
{
    PerfTimer replyWaitTimer;

    auto transportUnavailable = []() {
        transportUnavailableReply = {};
        transportUnavailableReply.msg_type = Global::DataFromServerMsgType::TransportUnavailable;
        return &transportUnavailableReply;
    };
    auto softMiss = [](uint64_t requestId) {
        // 不是 TransportUnavailable：预编辑的等待方退回本地读音，不拆回包管道。也不是 Normal：数字选词会把它当成 Server「整段上屏了空文字」，见 SoftReplyMiss。
        namedpipeDataFromServer = msime::windows::tsf::SoftReplyMiss(requestId);
        return &namedpipeDataFromServer;
    };

    if (expectedRequestId == FANY_IME_NO_REQUEST_ID)
    {
        return transportUnavailable();
    }

    if (expectedRequestId == FANY_IME_UNSOLICITED_REQUEST_ID && !unsolicitedReplies.empty())
    {
        namedpipeDataFromServer = unsolicitedReplies.front();
        unsolicitedReplies.pop_front();
        return &namedpipeDataFromServer;
    }
    const auto cached = pendingReplies.find(expectedRequestId);
    if (expectedRequestId != FANY_IME_UNSOLICITED_REQUEST_ID && cached != pendingReplies.end())
    {
        namedpipeDataFromServer = cached->second;
        pendingReplies.erase(cached);
        return &namedpipeDataFromServer;
    }

    if (!IsValidPipeHandle(hFromServerPipe))
    {
        if (!TryOpenClientPipe(hFromServerPipe, FANY_IME_TO_TSF_NAMED_PIPE, FanyImePipeRole::ToTsf))
        {
            RequestNamedpipeReconnect();
            return transportUnavailable();
        }
    }

    // 预算由调用方给出：必须确认的回包在管道没报错时等到第二级上限，Server 只是慢（CPU 被占满）不当成断线；软回包一般只等第一级。
    const ULONGLONG deadline = GetTickCount64() + waitBudgetMs;

    while (true)
    {
        DWORD bytesRead = 0;
        namedpipeDataFromServer = {};
        const ULONGLONG now = GetTickCount64();
        const DWORD remainingMs = now >= deadline ? 0 : static_cast<DWORD>(deadline - now);
        const OverlappedReadResult readResult = ReadOverlappedWithTimeout(
            hFromServerPipe, &namedpipeDataFromServer, sizeof(namedpipeDataFromServer), remainingMs, bytesRead);
        if (readResult == OverlappedReadResult::TimedOut)
        {
            DebugTsfKeyLatency(L"reply-wait-timeout", expectedRequestId, replyWaitTimer.ElapsedMs(),
                               HRESULT_FROM_WIN32(ERROR_TIMEOUT));
            if (!abortTransportOnTimeout)
            {
                return softMiss(expectedRequestId);
            }
            ClosePipeHandleIfValid(hFromServerPipe);
            RequestNamedpipeReconnect();
            return transportUnavailable();
        }
        if (readResult == OverlappedReadResult::Failed)
        {
            DebugTsfKeyLatency(L"reply-read-failed", expectedRequestId, replyWaitTimer.ElapsedMs(), E_FAIL);
            ClosePipeHandleIfValid(hFromServerPipe);
            pendingReplies.clear();
            unsolicitedReplies.clear();
            RequestNamedpipeReconnect();
            return transportUnavailable();
        }
        if (bytesRead != sizeof(namedpipeDataFromServer))
        {
            DebugTsfKeyLatency(L"reply-size-invalid", expectedRequestId, replyWaitTimer.ElapsedMs(), E_FAIL);
            ClosePipeHandleIfValid(hFromServerPipe);
            pendingReplies.clear();
            unsolicitedReplies.clear();
            RequestNamedpipeReconnect();
            return transportUnavailable();
        }
        if (!IsValidServerReply(namedpipeDataFromServer))
        {
            DebugTsfKeyLatency(L"reply-frame-invalid", expectedRequestId, replyWaitTimer.ElapsedMs(), E_FAIL);
            ClosePipeHandleIfValid(hFromServerPipe);
            pendingReplies.clear();
            unsolicitedReplies.clear();
            RequestNamedpipeReconnect();
            return transportUnavailable();
        }

        // A delayed reply from a timed-out key must not be consumed as the
        // reply for the next key.
        if (namedpipeDataFromServer.msg_type != Global::DataFromServerMsgType::PipeReady &&
            !FanyImeProtocol::IsNegotiationReply(namedpipeDataFromServer.msg_type) &&
            namedpipeDataFromServer.request_id == expectedRequestId)
        {
            const double elapsedMs = replyWaitTimer.ElapsedMs();
            DebugTsfKeyLatency(msime::windows::tsf::IsSlowServerReply(elapsedMs) ? L"reply-wait-slow" : L"reply-wait",
                               expectedRequestId, elapsedMs, S_OK);
            return &namedpipeDataFromServer;
        }

        // Another async edit session owns this frame. Keep it bounded and let
        // that session retrieve it by its explicit request ID later.
        CachePendingReply(namedpipeDataFromServer);

        if (GetTickCount64() >= deadline)
        {
            break;
        }
    }

    // We consumed only other request IDs until this request's deadline. The
    // Server may already have committed a selection, so preserving local
    // composition would split the two state machines. Treat this exactly like
    // a broken transport and schedule a tokenized reset plus local cancel.
    if (!abortTransportOnTimeout)
    {
        DebugTsfKeyLatency(L"reply-soft-miss", expectedRequestId, replyWaitTimer.ElapsedMs(), S_FALSE);
        return softMiss(expectedRequestId);
    }
    DebugTsfKeyLatency(L"reply-id-timeout", expectedRequestId, replyWaitTimer.ElapsedMs(),
                       HRESULT_FROM_WIN32(ERROR_TIMEOUT));
    ClosePipeHandleIfValid(hFromServerPipe);
    RequestNamedpipeReconnect();
    return transportUnavailable();
}

/**
 * @brief Read data sent by server
 *
 * TODO: Cancel when time exceed, we should set a timeout
 *
 * @return struct FanyImeNamedpipeDataToTsf*
 */
struct FanyImeNamedpipeDataToTsf *ReadDataFromServerViaNamedPipe(uint64_t expectedRequestId)
{
    return TryReadDataFromServerPipeWithTimeout(expectedRequestId);
}

/**
 * @brief 即用即断，不要求一直连接，但是，要让 Server 端的管道一直在 connect 状态阻塞住等待连接
 *
 * @param pipeData
 */
bool SendToAuxNamedpipe(const std::wstring &pipeData, bool waitForAcknowledgement)
{
    return msime::windows::detail::SendToAuxNamedpipe(FANY_IME_AUX_NAMED_PIPE, pipeData, waitForAcknowledgement);
}

/**
 * event_type
 *   0: FanyImeKeyEvent
 *   1: FanyHideCandidateWndEvent
 *   2: FanyShowCandidateWndEvent
 *   3: FanyMoveCandidateWndEvent
 */
KeyEventSendResult SendKeyEventToUIProcessViaNamedPipe(uint64_t *requestId)
{
    if (requestId)
    {
        *requestId = FANY_IME_NO_REQUEST_ID;
    }

    // Lifecycle packets share the thread-local staging buffer with key data.
    // Preserve the fully populated key packet while Ensure... emits the
    // pending Deactivated/Activated handshake; otherwise the first key after
    // a focus or transport reset is silently replaced with an empty packet.
    const FanyImeNamedpipeData keyPacket = namedpipeData;

    // Focus changes and transport replacement are transactional: reverse and
    // worker endpoints, Deactivated reset, and explicit tokenized Activated
    // must all precede the first key.
    if (!EnsureNamedpipeFocusSessionActivated())
    {
        namedpipeData = keyPacket;
        RequestNamedpipeReconnect();
        return KeyEventSendResult::DefinitelyNotSent;
    }
    if (IsLocalSessionResetPending())
    {
        namedpipeData = keyPacket;
        return KeyEventSendResult::DefinitelyNotSent;
    }

    const uint64_t newRequestId = NextProtocolId(nextRequestId);
    namedpipeData = keyPacket;
    namedpipeData.request_id = newRequestId;
    namedpipeData.event_type = FanyImePipeEventType::KeyEvent;
    bool deliveryAmbiguous = false;
    if (!SendToNamedpipe(&deliveryAmbiguous))
    {
        return deliveryAmbiguous ? KeyEventSendResult::DeliveryAmbiguous : KeyEventSendResult::DefinitelyNotSent;
    }
    if (requestId)
    {
        *requestId = newRequestId;
    }
    return KeyEventSendResult::Sent;
}

int SendHideCandidateWndEventToUIProcessViaNamedPipe()
{
    namedpipeData = {};
    namedpipeData.event_type = FanyImePipeEventType::HideCandidateWnd;
    SendToNamedpipe();

    return 0;
}

int SendShowCandidateWndEventToUIProcessViaNamedPipe()
{
    // CandidateListUIPresenter stages the text/caret payload immediately
    // before this call. Preserve that payload and overwrite only routing
    // fields for this logical event.
    namedpipeData.request_id = 0;
    namedpipeData.event_type = FanyImePipeEventType::ShowCandidateWnd;
    SendToNamedpipe();

    return 0;
}

int SendMoveCandidateWndEventToUIProcessViaNamedPipe()
{
    // The caller has already staged the new caret point in namedpipeData.
    namedpipeData.request_id = 0;
    namedpipeData.event_type = FanyImePipeEventType::MoveCandidateWnd;
    SendToNamedpipe();

    return 0;
}

int SendLangbarRightClickEventToUIProcessViaNamedPipe(const RECT *prcArea)
{
    // Menu is global UI: send on the session-less Aux pipe so a suspended /
    // unfocused TIP can still ask Server to show it. Do not use Main / focus
    // session activation — that path is intentionally down after focus loss.
    if (!prcArea)
    {
        return -1;
    }
    SendToAuxNamedpipe(
        fmt::format(L"LangbarRightClick|{}|{}|{}|{}", prcArea->left, prcArea->top, prcArea->right, prcArea->bottom));
    return 0;
}

int SendIMEActivationEventToUIProcessViaNamedPipe()
{
    SendToAuxNamedpipe(L"IMEActivation");

    return 0;
}

int SendClientActivatedEventToServerViaNamedPipe(uint64_t focusToken)
{
    if (focusToken == 0)
    {
        return -1;
    }
    namedpipeData = {};
    namedpipeData.event_type = FanyImePipeEventType::ClientActivated;
    namedpipeData.request_id = focusToken;
    return SendToNamedpipe() ? 0 : -1;
}

int SendClientDeactivatedEventToServerViaNamedPipe(uint64_t focusToken)
{
    namedpipeData = {};
    namedpipeData.event_type = FanyImePipeEventType::ClientDeactivated;
    namedpipeData.request_id = focusToken;
    return SendToNamedpipe() ? 0 : -1;
}

int SendClientSuspendedEventToServerViaNamedPipe()
{
    namedpipeData = {};
    namedpipeData.event_type = FanyImePipeEventType::ClientSuspended;
    const bool sent = SendToNamedpipe();
    return sent ? 0 : -1;
}

bool FlushNamedpipeFocusSessionReset()
{
    if (!boundFocusResetPending || !*boundFocusResetPending)
    {
        return true;
    }
    if (SendClientSuspendedEventToServerViaNamedPipe() != 0)
    {
        return false;
    }
    *boundFocusResetPending = false;
    return true;
}

bool FlushNamedpipeImeDeactivation(uint64_t focusToken)
{
    if (focusToken == 0 && boundExpectedWorkerFocusToken)
    {
        focusToken = boundExpectedWorkerFocusToken->load(std::memory_order_acquire);
    }
    if (SendClientDeactivatedEventToServerViaNamedPipe(focusToken) != 0)
    {
        // Deactivate is about to destroy the message window and all persistent
        // pipes, so its normal reconnect path cannot repair this final write.
        // Use a PID-validated, focus-token-checked Aux request and wait briefly
        // for the Server to confirm that it fenced the exact old session.
        if (focusToken == 0 ||
            !SendToAuxNamedpipe(fmt::format(L"TerminalDeactivation|{}|{}", GetPipeClientId(), focusToken), true))
        {
            return false;
        }
    }
    if (boundFocusResetPending)
    {
        *boundFocusResetPending = false;
    }
    return true;
}

bool EnsureNamedpipeFocusSessionActivated()
{
    if (IsLocalSessionResetPending())
    {
        return false;
    }
    // Connect reverse channels before Main, then establish lifecycle ordering.
    if (!ConnectToAllNamedpipe())
    {
        return false;
    }
    if (IsLocalSessionResetPending())
    {
        return false;
    }

    // A lifecycle write can itself discover a stale Main handle and mark the
    // session dirty. Iterate a small bounded number of times so the newly
    // generated token is the one ultimately acknowledged by the worker pipe.
    for (int attempt = 0; attempt < 3; ++attempt)
    {
        if (IsLocalSessionResetPending())
        {
            return false;
        }
        if (!FlushNamedpipeFocusSessionReset())
        {
            return false;
        }
        if (IsLocalSessionResetPending())
        {
            return false;
        }
        if (!boundActivationRequired || !*boundActivationRequired)
        {
            if (IsExpectedWorkerFocusAcknowledged())
            {
                return true;
            }
            break;
        }

        const uint64_t token =
            boundExpectedWorkerFocusToken ? boundExpectedWorkerFocusToken->load(std::memory_order_acquire) : 0;
        if (SendClientActivatedEventToServerViaNamedPipe(token) != 0)
        {
            return false;
        }
        if (IsLocalSessionResetPending())
        {
            return false;
        }

        const bool tokenStillCurrent =
            !boundExpectedWorkerFocusToken || boundExpectedWorkerFocusToken->load(std::memory_order_acquire) == token;
        if (tokenStillCurrent && boundActivationRequired)
        {
            *boundActivationRequired = false;
        }
        if ((!boundFocusResetPending || !*boundFocusResetPending) &&
            (!boundActivationRequired || !*boundActivationRequired))
        {
            break;
        }
    }

    // ClientActivated 不算完成，要等 worker 通道把 focus token 原样回执回来。这个回执是
    // 「这次会话可以发普通包」的唯一凭据，也挡住 OnKill 之前缓存的旧标记。
    //
    // 这里的 `boundWorkerCommitReady` 是**指针**，判的是这次激活有没有绑定 worker 通道，
    // 不是它指向的值——`RequireNamedpipeFocusActivation` 只 store(false)，指针仍然非空。
    // 所以绑定之后这段一定会等；等不到就是传输失败（FocusEchoOutcomeFor），要换一代激活
    // 令牌、关掉反向下行管道，交给重连定时器重建，而不是把「没确认」当成「已就绪」。
    // 等待预算和按键回包共用同一个现场值。
    if (boundWorkerCommitReady)
    {
        const ULONGLONG deadline = GetTickCount64() + msime::windows::tsf::kServerReplyWaitTimeoutMs;
        bool acknowledged = false;
        while (GetTickCount64() < deadline)
        {
            if (IsLocalSessionResetPending())
            {
                return false;
            }
            if (IsExpectedWorkerFocusAcknowledged())
            {
                acknowledged = true;
                break;
            }
            Sleep(1);
        }
        if (msime::windows::tsf::FocusEchoOutcomeFor(acknowledged, false) ==
            msime::windows::tsf::FocusEchoOutcome::ResetTransport)
        {
            MarkNamedpipeSessionDirty();
        }
    }
    return IsExpectedWorkerFocusAcknowledged();
}

/**
 * @brief Send IME status to UI process via named pipe
 *
 * @param kbdIsOpen
 * @param fullwidthIsOpen
 * @param puncIsOpen
 * @return int
 */
int SendIMEStatusEventToUIProcessViaNamedPipe(bool kbdIsOpen, bool fullwidthIsOpen, bool puncIsOpen)
{
    return SendIMEStatusSnapshotToUIProcessViaNamedPipe(kbdIsOpen, fullwidthIsOpen, puncIsOpen);
}

int SendIMEStatusSnapshotToUIProcessViaNamedPipe(bool kbdIsOpen, bool fullwidthIsOpen, bool puncIsOpen,
                                                 bool assertsFocusOwnership)
{
    if (!Global::g_connected)
    {
        return -1;
    }

    namedpipeData = {};
    namedpipeData.event_type =
        assertsFocusOwnership ? FanyImePipeEventType::FocusRestored : FanyImePipeEventType::StatusSnapshot;
    namedpipeData.keycode = kbdIsOpen ? 1u : 0u;
    namedpipeData.modifiers_down = fullwidthIsOpen ? 1u : 0u;
    namedpipeData.pinyin_length = puncIsOpen ? 1 : 0;
    namedpipeData.wch = (GetKeyState(VK_CAPITAL) & 0x0001) != 0 ? 1 : 0;
    const bool sent = SendToNamedpipe();
    return sent ? 0 : -1;
}

int SendIMEDeactivationEventToUIProcessViaNamedPipe()
{
    SendToAuxNamedpipe(L"IMEDeactivation");

    return 0;
}

int SendIMESwitchEventToUIProcessViaNamedPipe(UINT uImeStatus)
{
    namedpipeData = {};
    namedpipeData.event_type = FanyImePipeEventType::IMESwitch;
    /* 利用其他的字段，把 IME 的中英状态传递过去 */
    namedpipeData.keycode = uImeStatus;
    SendToNamedpipe();

    return 0;
}

int SendPuncSwitchEventToUIProcessViaNamedPipe(BOOL isPunc)
{
    namedpipeData = {};
    namedpipeData.event_type = FanyImePipeEventType::PuncSwitch;
    /* 利用其他的字段，把标点符号的中英状态传递过去 */
    namedpipeData.keycode = isPunc;
    SendToNamedpipe();

    return 0;
}

int SendPairedPunctuationAutoClosedToServerViaNamedPipe(WCHAR opening)
{
    namedpipeData = {};
    namedpipeData.event_type = FanyImePipeEventType::PairedPunctuationAutoClosed;
    // The opening key whose nesting the Server's Engine pays back; no reply follows.
    namedpipeData.keycode = opening;
    SendToNamedpipe();

    return 0;
}

bool SendCheckedUiLessSelection(const FanyImeUiLessSelection::Request &request)
{
    if (!SupportsCheckedUiLessSelection() || request.focus != GetNamedpipeFocusToken())
        return false;
    namedpipeData = FanyImeUiLessSelection::Encode(request);
    return SendToNamedpipe();
}

int SendOpenCloudClipboardToServerViaNamedPipe()
{
    // 没有载荷、没有回复：Server 照托盘「云剪贴板」那一行打开面板。调用方已经确认协商到 CloudClipboardShortcut。
    namedpipeData = {};
    namedpipeData.event_type = FanyImePipeEventType::OpenCloudClipboard;
    SendToNamedpipe();

    return 0;
}

int SendDoubleSingleByteSwitchEventToUIProcessViaNamedPipe(BOOL isDoubleSingleByte)
{
    namedpipeData = {};
    namedpipeData.event_type = FanyImePipeEventType::DoubleSingleByteSwitch;
    /* 利用其他的字段，把全角/半角的状态传递过去 */
    namedpipeData.keycode = isDoubleSingleByte;
    SendToNamedpipe();

    return 0;
}
