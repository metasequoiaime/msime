#pragma once

namespace msime::settings::collections_layout {

// 列表、名称框、三个选项和底部操作共用相同的左右边缘。先划分逻辑坐标，再按控件两端换算像素。
constexpr int inset = 20;
constexpr int content = 700;
constexpr int button_count = 7;
constexpr int button_gap = 14;
constexpr int button_width = (content - (button_count - 1) * button_gap) / button_count;
constexpr int button_left(int index) { return inset + index * (button_width + button_gap); }

struct Actions {
  bool rename;
  bool modify;
};

constexpr Actions available(bool busy, int selected) {
  return {!busy && selected == 1, !busy && selected > 0};
}

} // namespace msime::settings::collections_layout
