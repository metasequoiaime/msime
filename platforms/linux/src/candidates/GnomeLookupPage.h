#pragma once

#include <cstddef>

namespace msime::linux_host {

// GNOME Shell 从候选总数和光标位置推算翻页按钮。引擎只给当前页，
// 在它前后至多各标记一页，避免随词库命中数分配占位行。真实页码仍在辅助行。
struct GnomeLookupPage {
  std::size_t prefix = 0;
  bool has_next = false;

  static GnomeLookupPage for_panel(bool gnome, bool show_pages,
                                   std::size_t page, std::size_t pages,
                                   std::size_t visible) {
    if (!gnome || !show_pages || pages < 2 || page >= pages || !visible)
      return {};
    return {page ? visible : 0, page < pages - 1};
  }

  // 候选窗点击回传页内序号，屏幕键盘建议回传表内序号。只折回当前页，
  // 不对任意越界序号取模，否则过期点击可能选中另一行。
  std::size_t clicked_slot(std::size_t index) const {
    return prefix && index >= prefix ? index - prefix : index;
  }
};

}  // namespace msime::linux_host
