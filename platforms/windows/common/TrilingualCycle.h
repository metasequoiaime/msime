#pragma once

#include "InputSchemeTraits.h"
#include "msime_client.h"
#include "../../common/HostApiString.h"
#include "../../../shared/contracts/ipc_negotiation.h"

#include <cstdint>
#include <nlohmann/json.hpp>
#include <optional>

// 中日英循环切换（`keybindings.trilingual_cycle`）在 Windows TIP 这一侧只做两件事：把按下「切换中英文」那一刻的中英开关和正在跑的方案交给 `msime_client_language_cycle`，把它的答复翻译成 TIP 要做的事。循环顺序本身在 crates/client-core/src/language_cycle.rs，和 macOS 的 platforms/macos/src/input/TrilingualCycleRouting.h 用同一份。
//
// Windows 上中英开关在 TIP（键盘开关 compartment），方案在 Server 写的偏好里，所以一步拆成两半：TIP 自己换中英开关、原样上屏正在组的字；要换方案时发一个 FanyImeProtocol::TrilingualCycle 请求，由 Server 从存储算出目标方案写回（scheme::trilingual_cycle_write）。
namespace msime::windows::cycle
{
// `msime_client_language_cycle` 的 mode：0 中文、1 日文、2 英文。
enum class Mode : int
{
    Chinese = 0,
    Japanese = 1,
    English = 2,
};

// 中英开关关着是英文；开着时日语方案是日文，其他方案都算中文那一态（韩文、越南文、藏文也是：Engine 仍在组字，循环键先把原文上屏再去日文），和 macOS 的 ModeCode 一样。
constexpr Mode CurrentMode(bool open, int running)
{
    return !open ? Mode::English : running == scheme::Japanese ? Mode::Japanese : Mode::Chinese;
}

struct Step
{
    Mode mode = Mode::Chinese;
    bool commitRaw = false;
};

// 解析 `msime_client_language_cycle` 的响应：`value` 为 null 是不接管，对象是 {mode, scheme, commit_raw}。形状不对时按不接管处理，TIP 退回二态切换，绝不按猜出来的目标换模式。
inline std::optional<Step> ParseResponse(const char *raw)
{
    if (raw == nullptr)
        return std::nullopt;
    const auto document = nlohmann::json::parse(raw, nullptr, false);
    if (document.is_discarded() || !document.is_object() || !document.value("ok", false))
        return std::nullopt;
    const auto value = document.find("value");
    if (value == document.end() || !value->is_object())
        return std::nullopt;
    const auto mode = value->find("mode");
    const auto commitRaw = value->find("commit_raw");
    if (mode == value->end() || commitRaw == value->end() || !mode->is_number_unsigned() || !commitRaw->is_boolean())
        return std::nullopt;
    const auto code = mode->get<unsigned>();
    if (code > static_cast<unsigned>(Mode::English))
        return std::nullopt;
    return Step{static_cast<Mode>(code), commitRaw->get<bool>()};
}

// 按下循环键的那一刻问共享状态机下一步。`enabled` 是 keybindings.trilingual_cycle，`running` 是 TIP 正在按它键入的方案（Global::InputModeScheme）。关着、方案号不对或答复不对时为空，调用方照旧二态切换。上次的中文方案不传（-1）：回中文时去哪个方案由 Server 从存储算，TIP 只用答复里的模式和 commit_raw。
inline std::optional<Step> Next(bool enabled, bool open, int running, bool composing)
{
    if (running < scheme::Quanpin || running > scheme::Stroke)
        return std::nullopt;
    const auto response = msime::host_api::own_string(
        msime_client_language_cycle(enabled, static_cast<std::uint8_t>(CurrentMode(open, running)),
                                    static_cast<std::uint8_t>(running), -1, composing));
    return ParseResponse(response.get());
}

// 这一步换完之后中英开关的状态：只有英文是关着的。
constexpr bool OpenAfter(Mode target) { return target != Mode::English; }

// 这一步要 Server 换方案时返回请求的 keycode（FanyImeProtocol::TrilingualCycleToJapanese / TrilingualCycleToChinese），不用换时为 0：去日文时跑的不是日语就要换；回中文时跑的不是中文方案（英文之前停在日语、韩文等上）才要换，已经是中文方案就留在它上面；去英文只关中英开关，方案不动，回中文时才知道要回哪一个。
constexpr std::uint32_t SchemeRequest(Mode target, int running)
{
    switch (target)
    {
    case Mode::Japanese:
        return running == scheme::Japanese ? 0u : FanyImeProtocol::TrilingualCycleToJapanese;
    case Mode::Chinese:
        return scheme::IsChinese(running) ? 0u : FanyImeProtocol::TrilingualCycleToChinese;
    case Mode::English:
        break;
    }
    return 0u;
}
} // namespace msime::windows::cycle
