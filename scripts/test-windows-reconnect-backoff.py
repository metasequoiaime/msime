#!/usr/bin/env python3
"""重放 TSF 窗口的重连、无组字重置和定时器，验证失败时不会连续堵住宿主消息队列。"""
from pathlib import Path
import shutil
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parent.parent
SOURCE = ROOT / "platforms/windows/tsf/IME/MetasequoiaIME.cpp"

HARNESS = r'''
#include <algorithm>
#include <atomic>
#include <cstdio>
#include <deque>
#include <vector>
using UINT = unsigned;
using std::min;
enum { WM_IpcReconnect, WM_ConnectNamedpipe, WM_DisconnectNamedpipe, WM_TIMER, WM_IpcSessionDirty };
enum { TIMER_CONNECT_ALL_NAMEDPIPE = 1, TIMER_CONNECT_TO_TSF_NAMEDPIPE = 2 };
namespace Global { bool g_connected = true; }
// 延迟常量
struct Owner {
    int _msgWndHandle = 1;
    UINT _ipcReconnectDelayMs = CONNECT_NAMEDPIPE_RETRY_INTERVAL_MS;
    UINT _ipcConsecutiveFailures = 0;
    bool _ipcReconnectTimerArmed = false;
    std::atomic<bool> _localSessionResetPending{false};
    std::atomic<UINT> _localSessionResetToken{0};
    UINT attempts = 0, snapshots = 0, drains = 0, resumed = 0, timer = 0;
    bool available = false, timerAvailable = true;
    std::deque<int> posted;
    bool IsWindow(int window) { return window != 0; }
    bool PostMessage(int, int message, int, int) { posted.push_back(message); return true; }
    UINT SetTimer(int, UINT id, UINT milliseconds, void *) {
        if (!timerAvailable) return 0;
        timer = milliseconds;
        return id;
    }
    void KillTimer(int, UINT id) { if (id == TIMER_CONNECT_ALL_NAMEDPIPE) timer = 0; }
    bool EnsureNamedpipeFocusSessionActivated() {
        ++attempts;
        if (available) return true;
        // 焦点回执没到，传输层标记会话失效并通知拥有它的 UI 线程。
        if (!_localSessionResetPending.exchange(true)) {
            ++_localSessionResetToken;
            posted.push_back(WM_IpcSessionDirty);
        }
        return false;
    }
    void _NoteFieldTraitsForServer() {}
    void FlushNamedpipeFocusSessionReset() {}
    void SendCurrentImeStatusSnapshot(Owner *) { ++snapshots; }
    void _ScheduleDeferredKeyDownDrain() { ++drains; }
    void _TryLeaveServerUnavailableFallback() { ++resumed; }
    void _RequestLocalSessionReset(void *, UINT resetToken) {
        const bool needsCancel = false;
        // 无组字重置
    }
    void deliver(int message, UINT wParam = 0) {
        auto *pIME = this;
        const int hWnd = _msgWndHandle;
        switch (message) {
        // 焦点进入离开
        // 重连消息
        case WM_IpcSessionDirty:
            _RequestLocalSessionReset(nullptr, _localSessionResetToken.load());
            break;
        case WM_TIMER:
            // 定时重连
            break;
        }
    }
    bool drain() {
        // 始终得不到回执时，旧逻辑会在两种消息间无限来回，限制步数以便测试能退出。
        for (int i = 0; !posted.empty() && i < 20; ++i) {
            const int next = posted.front();
            posted.pop_front();
            deliver(next);
        }
        return posted.empty();
    }
};
#define CHECK(x) do { if (!(x)) { std::fprintf(stderr, "failure at %d, attempts=%u\n", __LINE__, owner.attempts); return 1; } } while (false)
int main() {
    Owner owner;
    owner.deliver(WM_ConnectNamedpipe);
    CHECK(owner.drain() && owner.attempts == 1 && owner.timer == 50);
    for (UINT next : {100u, 200u, 400u, 800u, 1600u, 2000u, 2000u}) {
        const UINT before = owner.attempts;
        owner.deliver(WM_IpcReconnect);
        CHECK(owner.attempts == before);
        owner.deliver(WM_TIMER, TIMER_CONNECT_ALL_NAMEDPIPE);
        CHECK(owner.drain() && owner.attempts == before + 1 && owner.timer == next);
    }
    owner.available = true;
    owner.deliver(WM_TIMER, TIMER_CONNECT_ALL_NAMEDPIPE);
    CHECK(owner.drain() && !owner.timer && owner.snapshots == 1 && owner.resumed == 1);
    owner.available = false;
    owner.deliver(WM_IpcReconnect);
    CHECK(owner.drain() && owner.timer == 50);
    Global::g_connected = false;
    owner.deliver(WM_DisconnectNamedpipe);
    CHECK(!owner.timer);
    Global::g_connected = true;
    owner.available = true;
    owner.deliver(WM_ConnectNamedpipe);
    CHECK(owner.drain() && owner.snapshots == 2 && !owner.timer);
    owner.available = false;
    owner.deliver(WM_IpcReconnect);
    CHECK(owner.drain() && owner.timer == 50);
    owner.available = true;
    owner.deliver(WM_ConnectNamedpipe);
    CHECK(owner.drain() && owner.snapshots == 3 && !owner.timer);
    owner.available = false;
    owner.timerAvailable = false;
    owner.deliver(WM_IpcReconnect);
    owner.available = true;
    CHECK(owner.drain() && owner.snapshots == 4);
    std::puts("Windows TSF 重连退避、恢复、失焦和定时器失败回归通过");
}
'''


def main() -> None:
    compiler = shutil.which("c++") or shutil.which("clang++") or shutil.which("g++")
    if not compiler:
        print("skipped: 没有可用的 C++ 编译器")
        return
    text = SOURCE.read_text(encoding="utf-8")

    def between(start: str, end: str) -> str:
        begin = text.index(start)
        return text[begin:text.index(end, begin)]

    source = HARNESS.replace("// 延迟常量", between(
        "constexpr UINT CONNECT_NAMEDPIPE_RETRY_INTERVAL_MS", "constexpr UINT IPC_FAILURES_BEFORE_SERVER_LAUNCH"
    )).replace("// 无组字重置", between(
        "    if (!needsCancel)", "    ITfContext *resetContext"
    )).replace("// 焦点进入离开", between(
        "    case WM_ConnectNamedpipe:", "    case WM_ConnectToTsfNamedpipe:"
    )).replace("// 重连消息", between(
        "    case WM_IpcReconnect:", "    case WM_ApplyPreferenceTransition:"
    )).replace("// 定时重连", between(
        "        if (wParam == TIMER_CONNECT_ALL_NAMEDPIPE)", "        if (wParam == TIMER_CONNECT_TO_TSF_NAMEDPIPE)"
    ))
    with tempfile.TemporaryDirectory(prefix="msime-reconnect-") as temporary:
        unit = Path(temporary) / "test.cpp"
        binary = Path(temporary) / "test"
        unit.write_text(source, encoding="utf-8")
        subprocess.run([compiler, "-std=c++17", "-Wall", "-Wextra", "-Werror", str(unit), "-o", str(binary)], check=True)
        subprocess.run([str(binary)], check=True)


if __name__ == "__main__":
    main()
