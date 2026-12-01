// 中日英循环切换（keybindings.trilingual_cycle）在 TSF 和 Server 里的接线。翻译层 common/TrilingualCycle.h 由 windows-trilingual-cycle 拿真实的 msime_client_language_cycle 测，Server 写回什么由 windows-input-scheme-traits 测；这里的接线要整个 TIP 才编得起来，所以和 japanese_toggle 一样检查源码。从仓库根目录运行，或传入 TSF 源码目录。
#include <cstdio>
#include <cstdlib>
#include <fstream>
#include <sstream>
#include <string>

namespace {
int failures = 0;

void check(bool condition, const char *what) {
    if (!condition) {
        std::fprintf(stderr, "FAIL: %s\n", what);
        ++failures;
    }
}

std::string read(const std::string &path) {
    std::ifstream file(path);
    if (!file) {
        std::fprintf(stderr, "FAIL: cannot open %s\n", path.c_str());
        std::exit(EXIT_FAILURE);
    }
    std::ostringstream text;
    text << file.rdbuf();
    return text.str();
}

void expect(const std::string &text, const char *needle, bool present, const char *what) {
    check((text.find(needle) != std::string::npos) == present, what);
}

std::string body_of(const std::string &text, const char *signature) {
    const auto start = text.find(signature);
    check(start != std::string::npos, signature);
    if (start == std::string::npos) return {};
    return text.substr(start, text.find("\n}\n", start) - start);
}

void wiring(const std::string &root) {
    // 「切换中英文」的四个入口（Shift、单击 Ctrl、Ctrl+Alt+Space、Caps Lock）都汇到 OnPreservedKey 的 ToggleImeMode 分支，循环就接在这里。
    const std::string engine = read(root + "/Composition/CompositionProcessorEngine.cpp");
    const auto target = body_of(engine, "int CCompositionProcessorEngine::TrilingualCycleTarget(");
    expect(target, "!serverAvailable", true, "with the Server unavailable the key stays a two-state toggle");
    expect(target, "msime::windows::scheme::offers_japanese_toggle()", true, "an edition without both ends stays a two-state toggle");
    expect(target, "SupportsTrilingualCycle()", true, "an old Server that cannot switch the scheme keeps the two-state toggle");
    expect(target, ".trilingual_cycle", true, "the switch gates it");
    expect(target, "msime::windows::cycle::Next(", true, "the order comes from the shared state machine");
    const auto preserved = body_of(engine, "void CCompositionProcessorEngine::OnPreservedKey(");
    expect(preserved, "TrilingualCycleTarget(wasOpen, composing, notifyServer != FALSE)", true, "the preserved key asks for the cycle step");
    expect(preserved, "msime::windows::cycle::OpenAfter(mode)", true, "the step decides the open state");
    expect(preserved, "msime::windows::cycle::SchemeRequest(mode,", true, "the step decides the scheme request");
    expect(preserved, "if (isOpen == wasOpen)", true, "Chinese to Japanese leaves the open state and punctuation alone");
    // 中英开关不变时也照旧通知 Server（清掉它那边的组字）并请求本地原样上屏。
    expect(preserved, "*pNeedToggleIMEMode = TRUE;", true, "the raw commit still runs");

    const std::string sink = read(root + "/Key/KeyEventSink.cpp");
    const auto dispatch = body_of(sink, "void CMetasequoiaIME::_DispatchPreservedKey(");
    const auto take = dispatch.find("TakeTrilingualCycleRequest()");
    check(take != std::string::npos, "the dispatcher sends the scheme request");
    check(take < dispatch.find("FUNCTION_TOGGLE_IME_MODE"), "the request goes out before the local raw commit");
    const auto send = body_of(sink, "void CMetasequoiaIME::_SendTrilingualCycleRequest(");
    expect(send, "WriteDataToNamedPipe(keycode, L'\\0', 0b011u", true, "the request carries Ctrl+Shift like the shared predicate");
    expect(send, "_preferenceBarrier.begin(", true, "later keys wait for the new scheme");
    expect(send, "_preferenceBarrier.sent(requestId)", true, "the barrier waits for this request's revision");
    expect(send, "MarkNamedpipeSessionDirtyForOwner(this)", true, "an ambiguous send resets the session instead of replaying");
    // 排队时的投影和真正执行时用同一条规则。
    const auto projection = body_of(sink, "void CMetasequoiaIME::_ApplyDeferredPreservedKeyProjection(");
    expect(projection, "TrilingualCycleTarget(", true, "the deferred projection follows the cycle");

    const std::string ipc = read(root + "/IPC/Ipc.cpp");
    expect(ipc, "FanyImeProtocol::TrilingualCycle);", true, "the TIP advertises the capability in its hello");
    expect(ipc, "(negotiatedServerCapabilities & FanyImeProtocol::TrilingualCycle) != 0", true, "support follows the negotiated capabilities");
    expect(read(root + "/IPC/Ipc.h"), "bool SupportsTrilingualCycle();", true, "the query is declared");

    expect(read(root + "/Utils/FanyUtils.cpp"), "keybindings.value(\"trilingual_cycle\", false)", true,
           "the switch is read from the shared keybindings and defaults off");
    expect(read(root + "/Utils/FanyUtils.h"), "bool trilingual_cycle = false;", true, "an unreadable store leaves it off");

    // Server 侧：生产环境宣告这一位，请求不看会话的中英状态，交给和 Ctrl+Shift+J 同一个工作线程写偏好，并照样回报修订。
    const std::string server = read(root + "/../src/entrypoints/server_main.cpp");
    expect(server, "FanyImeProtocol::TrilingualCycle)", true, "the production Server advertises the capability");
    expect(server, "msime::windows::scheme::trilingual_cycle_write(", true, "the worker writes what windows-input-scheme-traits tests");
    expect(server, "SchemeSwitch::CycleToJapanese", true, "the direction reaches the worker");
    const std::string dispatcher = read(root + "/../src/system/ProductionDispatcher.h");
    expect(dispatcher, "FanyImeProtocol::IsTrilingualCycleRequest(", true, "the production handler recognizes the request");
    expect(dispatcher, "state.trilingual_cycle_enabled()", true, "the Server follows the same switch");
    expect(dispatcher, "}, false);", true, "the request does not wait for the Server's copy of the open state");
    expect(read(root + "/../src/ipc/SessionPump.cpp"), "FanyImeProtocol::IsSchemeSwitchRequest(", true,
           "both scheme requests report the ordered preference revision");
    expect(read(root + "/../src/input/InputQueue.cpp"), ".value(\"trilingual_cycle\", false)", true,
           "the Server reads the switch from the published preferences");
}
} // namespace

int main(int argc, char **argv) {
    wiring(argc > 1 ? argv[1] : "platforms/windows/tsf");
    if (failures != 0) return EXIT_FAILURE;
    std::puts("trilingual cycle: ok");
    return EXIT_SUCCESS;
}
