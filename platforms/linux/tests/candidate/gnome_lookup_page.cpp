#include "candidates/GnomeLookupPage.h"

#include <cassert>
#include <initializer_list>
#include <limits>

using msime::linux_host::GnomeLookupPage;

int main() {
  // 按 GNOME Shell 读取 IBus 表的方式算页数、当前页、可见范围和按钮状态。
  auto check = [](std::size_t page, std::size_t pages, std::size_t rows,
                  bool previous, bool next) {
    const auto plan = GnomeLookupPage::for_panel(true, true, page, pages, rows);
    const auto total = plan.prefix + rows + plan.has_next;
    const auto count = (total + rows - 1) / rows;
    for (std::size_t slot = 0; slot < rows; ++slot) {
      const auto cursor = plan.prefix + slot;
      const auto current = cursor / rows;
      assert((current > 0) == previous);
      assert((current + 1 < count) == next);
      assert(current * rows == plan.prefix);
      assert(cursor % rows == slot);
      assert(plan.clicked_slot(slot) == slot);
      assert(plan.clicked_slot(cursor) == slot);
    }
    assert(plan.clicked_slot(plan.prefix + rows) >= rows);
  };
  check(0, 15, 10, false, true);
  check(6, 15, 9, true, true);
  check(14, 15, 3, true, false);
  check(1, std::numeric_limits<std::size_t>::max(), 1, true, true);
  check(0, 1, 5, false, false);
  for (const auto plan : {GnomeLookupPage::for_panel(false, true, 1, 3, 5),
                          GnomeLookupPage::for_panel(true, false, 1, 3, 5),
                          GnomeLookupPage::for_panel(true, true, 3, 3, 5),
                          GnomeLookupPage::for_panel(true, true, 1, 3, 0)}) {
    assert(plan.prefix == 0 && !plan.has_next);
    assert(plan.clicked_slot(5) == 5);
  }
}
