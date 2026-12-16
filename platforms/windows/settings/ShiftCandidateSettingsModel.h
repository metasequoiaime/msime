#pragma once

namespace msime::settings::shift_candidate {

inline constexpr auto title = L"左右 Shift 选词";
inline constexpr auto help =
    L"候选出现时单按左 Shift 选第二项，单按右 Shift 选第三项。没有候选时仍按中英切换设置处理。";
inline constexpr auto field = L"keybindings.shift_tap_select_candidates";

} // namespace msime::settings::shift_candidate
