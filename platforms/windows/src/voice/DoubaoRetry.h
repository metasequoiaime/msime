#pragma once
#include <algorithm>
#include <chrono>
#include <condition_variable>
#include <cstddef>
#include <cstdint>
#include <mutex>
#include <vector>

namespace msime::windows {
// 不截取录音的一部分重发。超过一分钟后连前缀一起放弃，原流式发送照常进行。
inline constexpr std::size_t doubao_retry_limit = 16000 * 60;

inline void keep_doubao_audio(std::vector<float> &audio, std::size_t captured,
                              const float *samples, std::size_t frames) {
  if (captured != audio.size())
    return;
  if (captured > doubao_retry_limit || frames > doubao_retry_limit - captured) {
    std::vector<float>().swap(audio);
    return;
  }
  audio.insert(audio.end(), samples, samples + frames);
}

// 等待只在原来的识别任务上发生。代次不匹配、过期或已消费的确认都不能再次发送。
class DoubaoRetryPrompt {
public:
  using Clock = std::chrono::steady_clock;

  void offer(uint64_t session, Clock::time_point deadline) {
    std::lock_guard lock(mutex_);
    session_ = session;
    deadline_ = deadline;
    accepted_ = false;
  }

  bool accept(uint64_t session) {
    std::lock_guard lock(mutex_);
    if (!session || session != session_ || accepted_ || Clock::now() >= deadline_)
      return false;
    accepted_ = true;
    wake_.notify_all();
    return true;
  }

  void cancel() {
    std::lock_guard lock(mutex_);
    session_ = 0;
    wake_.notify_all();
  }

  bool wait(uint64_t session) {
    std::unique_lock lock(mutex_);
    const auto deadline = deadline_;
    wake_.wait_until(lock, deadline, [&] { return session != session_ || accepted_; });
    if (session != session_)
      return false;
    session_ = 0;
    return accepted_;
  }

private:
  std::mutex mutex_;
  std::condition_variable wake_;
  uint64_t session_ = 0;
  Clock::time_point deadline_;
  bool accepted_ = false;
};

// 重发按原采集节奏喂给客户端，不能一次塞满它的十秒发送队列。
template <class Send, class Pause>
bool replay_doubao_audio(const std::vector<float> &audio, Send send, Pause pause) {
  constexpr std::size_t chunk = 3200;
  if (audio.empty() || audio.size() > doubao_retry_limit)
    return false;
  for (std::size_t offset = 0; offset < audio.size(); offset += chunk) {
    if (offset)
      pause(std::chrono::milliseconds(200));
    if (!send(audio.data() + offset, (std::min)(chunk, audio.size() - offset)))
      return false;
  }
  return true;
}
} // namespace msime::windows
