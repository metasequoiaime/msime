#include <initializer_list>
#include "../../settings/DictionaryCollectionsLayout.h"

using namespace msime::settings::collections_layout;

int main() {
  for (int scale : {100, 125, 150, 175, 200}) {
    const auto px = [scale](int dip) { return (dip * scale + 50) / 100; };
    if (px(button_left(0)) != px(inset) ||
        px(button_left(button_count - 1) + button_width) != px(inset + content))
      return 1;
    for (int i = 1; i < button_count; ++i)
      if (px(button_left(i)) <= px(button_left(i - 1) + button_width))
        return 2;
  }
  for (int count : {-1, 0, 1, 2, 32}) {
    if (available(true, count).rename || available(true, count).modify)
      return 3;
    if (available(false, count).rename != (count == 1) ||
        available(false, count).modify != (count > 0))
      return 4;
  }
}
