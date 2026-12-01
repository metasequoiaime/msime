// 中日英循环切换在 Windows TIP 一侧的翻译（common/TrilingualCycle.h）：按下「切换中英文」时的状态交给真实的 msime_client_language_cycle，答复翻译成中英开关和要不要请 Server 换方案。TIP 里的接线要整个 DLL 才编得起来，由 tsf/tests/input/trilingual_cycle.cpp 检查源码；Server 写回什么由 windows-input-scheme-traits 的 trilingual_cycle_write 用例钉住。
#include "TrilingualCycle.h"

#include <cassert>
#include <cstdint>

using namespace msime::windows;
using cycle::Mode;

namespace {
struct State {
    bool open;
    int running;
};

// 按一次循环键：问共享状态机，按答复换中英开关；要换方案时按 Server 的规则（scheme::trilingual_cycle_write 在全版本、词库都在时的结果）换上去，last 记着回中文时去哪个方案。
State press(State state, int &last, std::uint32_t *request = nullptr)
{
    const auto step = cycle::Next(true, state.open, state.running, false);
    assert(step.has_value());
    const auto sent = cycle::SchemeRequest(step->mode, state.running);
    if (request)
        *request = sent;
    State next{cycle::OpenAfter(step->mode), state.running};
    if (sent == FanyImeProtocol::TrilingualCycleToJapanese)
    {
        if (scheme::IsChinese(state.running))
            last = state.running;
        next.running = scheme::Japanese;
    }
    else if (sent == FanyImeProtocol::TrilingualCycleToChinese)
    {
        next.running = last;
    }
    return next;
}
} // namespace

int main()
{
    // 请求的形状：Ctrl+Shift 加两个保留的虚拟键码，和 Ctrl+Shift+J、Ctrl+Shift+F 都不重叠；能力位是可选的。
    static_assert(FanyImeProtocol::IsTrilingualCycleRequest(FanyImeProtocol::TrilingualCycleToJapanese, 3));
    static_assert(FanyImeProtocol::IsTrilingualCycleRequest(FanyImeProtocol::TrilingualCycleToChinese, 3));
    static_assert(!FanyImeProtocol::IsTrilingualCycleRequest(FanyImeProtocol::TrilingualCycleToJapanese, 0));
    static_assert(!FanyImeProtocol::IsTrilingualCycleRequest(FanyImeProtocol::TrilingualCycleToChinese, 7));
    static_assert(!FanyImeProtocol::IsTrilingualCycleRequest('J', 3) && !FanyImeProtocol::IsJapaneseToggleShortcut(FanyImeProtocol::TrilingualCycleToJapanese, 3));
    static_assert(FanyImeProtocol::IsSchemeSwitchRequest('J', 3) &&
                  FanyImeProtocol::IsSchemeSwitchRequest(FanyImeProtocol::TrilingualCycleToChinese, 3));
    static_assert(!FanyImeProtocol::IsSchemeSwitchRequest('F', 3));
    static_assert((FanyImeProtocol::Capabilities & FanyImeProtocol::TrilingualCycle) == 0 &&
                  (FanyImeProtocol::RequiredCapabilities & FanyImeProtocol::TrilingualCycle) == 0);
    static_assert((FanyImeProtocol::TrilingualCycle & (FanyImeProtocol::JapaneseToggleShortcut | FanyImeProtocol::QuickPhraseCursor |
                                                      FanyImeProtocol::OrderedPreferences)) == 0);

    // 按下那一刻的模式：关着是英文；开着时日语是日文，其他方案（包括韩文、越南文、藏文）是中文，和 macOS 一样。
    static_assert(cycle::CurrentMode(false, scheme::Japanese) == Mode::English);
    static_assert(cycle::CurrentMode(false, scheme::Quanpin) == Mode::English);
    static_assert(cycle::CurrentMode(true, scheme::Japanese) == Mode::Japanese);
    for (const int chinese_state : {scheme::Quanpin, scheme::Wubi, scheme::Korean, scheme::Vietnamese, scheme::Tibetan, scheme::Stroke})
        assert(cycle::CurrentMode(true, chinese_state) == Mode::Chinese);

    // 开关关着时共享状态机不接管，TIP 照旧二态切换。
    assert(!cycle::Next(false, true, scheme::Quanpin, false));
    assert(!cycle::Next(false, false, scheme::Japanese, true));
    // 方案号越界时不问，也照旧二态切换。
    assert(!cycle::Next(true, true, -1, false));
    assert(!cycle::Next(true, true, scheme::Stroke + 1, false));

    // 中 → 日：中英开关不动，请 Server 换到日语。
    const auto japanese = cycle::Next(true, true, scheme::Shuangpin, false);
    assert(japanese && japanese->mode == Mode::Japanese && !japanese->commitRaw);
    assert(cycle::OpenAfter(japanese->mode));
    assert(cycle::SchemeRequest(japanese->mode, scheme::Shuangpin) == FanyImeProtocol::TrilingualCycleToJapanese);
    // 韩文也算中文那一态，下一步去日文。
    const auto from_korean = cycle::Next(true, true, scheme::Korean, false);
    assert(from_korean && from_korean->mode == Mode::Japanese);
    assert(cycle::SchemeRequest(from_korean->mode, scheme::Korean) == FanyImeProtocol::TrilingualCycleToJapanese);
    // 有组字时先原样上屏。
    const auto composing = cycle::Next(true, true, scheme::Quanpin, true);
    assert(composing && composing->mode == Mode::Japanese && composing->commitRaw);

    // 日 → 英：关上中英开关，不换方案。
    const auto english = cycle::Next(true, true, scheme::Japanese, true);
    assert(english && english->mode == Mode::English && english->commitRaw);
    assert(!cycle::OpenAfter(english->mode));
    assert(cycle::SchemeRequest(english->mode, scheme::Japanese) == 0u);

    // 英 → 中：打开中英开关；停在日语上时请 Server 回中文方案，已经是中文方案时留在它上面。
    const auto chinese = cycle::Next(true, false, scheme::Japanese, false);
    assert(chinese && chinese->mode == Mode::Chinese && cycle::OpenAfter(chinese->mode));
    assert(cycle::SchemeRequest(chinese->mode, scheme::Japanese) == FanyImeProtocol::TrilingualCycleToChinese);
    assert(cycle::SchemeRequest(Mode::Chinese, scheme::Korean) == FanyImeProtocol::TrilingualCycleToChinese);
    assert(cycle::SchemeRequest(Mode::Chinese, scheme::Wubi) == 0u);
    assert(cycle::SchemeRequest(Mode::Japanese, scheme::Japanese) == 0u);

    // 走完整一圈：五笔 → 日语 → 英文 → 回到五笔，第二圈一样。
    int last = scheme::Quanpin;
    State state{true, scheme::Wubi};
    for (int round = 0; round < 2; ++round)
    {
        std::uint32_t request = 0;
        state = press(state, last, &request);
        assert(state.open && state.running == scheme::Japanese && last == scheme::Wubi);
        assert(request == FanyImeProtocol::TrilingualCycleToJapanese);
        state = press(state, last, &request);
        assert(!state.open && state.running == scheme::Japanese && request == 0u);
        state = press(state, last, &request);
        assert(state.open && state.running == scheme::Wubi && request == FanyImeProtocol::TrilingualCycleToChinese);
    }

    // 答复形状不对时一律按不接管处理，不按猜出来的目标换模式。
    assert(!cycle::ParseResponse(nullptr));
    assert(!cycle::ParseResponse("not json"));
    assert(!cycle::ParseResponse("[]"));
    assert(!cycle::ParseResponse(R"({"ok":false,"error":"invalid_language_cycle_mode"})"));
    assert(!cycle::ParseResponse(R"({"ok":true,"value":null})"));
    assert(!cycle::ParseResponse(R"({"ok":true,"value":{"mode":3,"scheme":null,"commit_raw":false}})"));
    assert(!cycle::ParseResponse(R"({"ok":true,"value":{"mode":-1,"scheme":null,"commit_raw":false}})"));
    assert(!cycle::ParseResponse(R"({"ok":true,"value":{"mode":"1","scheme":3,"commit_raw":false}})"));
    assert(!cycle::ParseResponse(R"({"ok":true,"value":{"mode":1,"scheme":3}})"));
    const auto parsed = cycle::ParseResponse(R"({"ok":true,"value":{"mode":2,"scheme":null,"commit_raw":true}})");
    assert(parsed && parsed->mode == Mode::English && parsed->commitRaw);
    return 0;
}
