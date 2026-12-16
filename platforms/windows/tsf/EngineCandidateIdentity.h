#pragma once

#include <cstddef>
#include <cstdint>
#include <string>

namespace msime::tsf {
struct EngineCandidateIdentity {
  uint64_t session = 0;
  uint64_t generation = 0;
  std::size_t index = 0;
  std::string text;
  unsigned source = 0;

  bool matches(uint64_t current_session, uint64_t current_generation) const {
    return session != 0 && generation != 0 &&
           session == current_session && generation == current_generation;
  }
};
}
