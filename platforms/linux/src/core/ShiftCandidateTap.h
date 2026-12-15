#pragma once

#include <cstddef>
#include <optional>

namespace msime::linux_host {

enum class ShiftSide : unsigned { Left = 1, Right = 2 };

// 选词只接受同侧完整轻点。重复按下不重新布防，两侧重叠或夹入其他按键则取消整轮。
class ShiftCandidateTap {
public:
  std::optional<std::size_t> observe(std::optional<ShiftSide> side, bool release) {
    if (!side) {
      if (!release) interrupt();
      return std::nullopt;
    }
    const auto mask = static_cast<unsigned>(*side);
    if (!release) {
      if ((down_ & mask) == 0) {
        armed_ = down_ == 0;
        down_ |= mask;
      }
      return std::nullopt;
    }
    if ((down_ & mask) == 0) {
      interrupt();
      return std::nullopt;
    }
    down_ &= ~mask;
    const bool tapped = armed_;
    interrupt();
    if (!tapped) return std::nullopt;
    return *side == ShiftSide::Left ? 1 : 2;
  }

  void interrupt() { armed_ = false; }

private:
  unsigned down_ = 0;
  bool armed_ = false;
};

} // namespace msime::linux_host
