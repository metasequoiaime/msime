#include "../../src/voice/DoubaoRetry.h"
#include "../../src/voice/VoiceSessionEpoch.h"
#include <cstdlib>
#include <future>
#include <stdexcept>
#include <thread>
#include <vector>

using msime::windows::VoiceSessionEpoch;
using msime::windows::DoubaoRetryPrompt;
using msime::windows::doubao_finish_pending;
using msime::windows::doubao_retry_limit;
using msime::windows::keep_doubao_audio;
using msime::windows::replay_doubao_audio;
static void require(bool value) {
  if (!value)
    std::abort();
}

static void test_doubao_retry() {
  require(!doubao_finish_pending(0, 0, true));
  require(doubao_finish_pending(1, 1, true));
  require(!doubao_finish_pending(2, 1, true));
  require(!doubao_finish_pending(1, 1, false));

  DoubaoRetryPrompt prompt;
  using Clock = DoubaoRetryPrompt::Clock;
  const auto later = Clock::now() + std::chrono::seconds(2);
  prompt.offer(1, later);
  require(!prompt.accept(2));
  require(prompt.accept(1));
  require(!prompt.accept(1));
  require(prompt.wait(1));
  require(!prompt.accept(1));
  prompt.offer(2, Clock::now());
  require(!prompt.accept(2));
  require(!prompt.wait(2));
  prompt.offer(3, later);
  auto pending = std::async(std::launch::async, [&] { return prompt.wait(3); });
  prompt.cancel();
  require(!pending.get());
  require(!prompt.accept(3));

  std::vector<float> input(doubao_retry_limit + 1, 0.25f);
  std::vector<float> audio;
  keep_doubao_audio(audio, 0, input.data(), doubao_retry_limit);
  require(audio.size() == doubao_retry_limit);
  keep_doubao_audio(audio, audio.size(), input.data(), 1);
  keep_doubao_audio(audio, input.size(), input.data(), 1);
  require(audio.empty());

  input[3200] = -0.5f;
  keep_doubao_audio(audio, 0, input.data(), 3200);
  keep_doubao_audio(audio, 3200, input.data() + 3200, 3201);
  std::vector<float> sent;
  int pauses = 0;
  require(replay_doubao_audio(audio, [&](const float *part, std::size_t count) {
    require(count <= 3200);
    sent.insert(sent.end(), part, part + count);
    return true;
  }, [&](auto delay) {
    require(delay == std::chrono::milliseconds(200));
    ++pauses;
  }));
  require(sent == audio && pauses == 2);
  int calls = 0;
  require(!replay_doubao_audio(audio, [&](const float *, std::size_t) {
    return ++calls < 2;
  }, [](auto) {}));
  require(calls == 2);
}

int main() {
  test_doubao_retry();
  VoiceSessionEpoch epoch;
  const auto first = epoch.fetch_add(1) + 1;
  int effects = 0;
  require(epoch.with_current(first, [&] { ++effects; }));
  const auto second = epoch.fetch_add(1) + 1;
  // Late transcript, clear, cancel and commit effects are all rejected.
  for (int i = 0; i < 4; ++i)
    require(!epoch.with_current(first, [&] { ++effects; }));
  require(effects == 1);
  require(epoch.with_current(second, [&] { ++effects; }));
  require(effects == 2);
  // An effect that throws cannot strand the gate.
  try {
    epoch.with_current(second, [] { throw std::runtime_error("fixture"); });
    std::abort();
  } catch (const std::runtime_error &) {
  }
  require(epoch.fetch_add(1) == second);

  // Hold an accepted completion inside the gate while another thread tries
  // to advance. The new session's effect must follow, never be cleared by it.
  for (int iteration = 0; iteration < 100; ++iteration) {
    VoiceSessionEpoch concurrent;
    std::promise<void> entered, release, advancing;
    auto allowed = release.get_future();
    std::vector<int> order;
    std::thread completion([&] {
      require(concurrent.with_current(0, [&] {
        entered.set_value();
        allowed.wait();
        order.push_back(1);
      }));
    });
    entered.get_future().wait();
    std::thread next([&] {
      advancing.set_value();
      const auto generation = concurrent.fetch_add(1) + 1;
      require(concurrent.with_current(generation, [&] { order.push_back(2); }));
    });
    advancing.get_future().wait();
    release.set_value();
    completion.join();
    next.join();
    require((order == std::vector<int>{1, 2}));
    require(!concurrent.with_current(0, [&] { order.clear(); }));
    require(order.size() == 2);
  }
}
