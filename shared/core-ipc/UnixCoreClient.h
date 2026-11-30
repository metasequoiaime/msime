#pragma once

#include <atomic>
#include <chrono>
#include <memory>
#include <nlohmann/json.hpp>
#include <string>

namespace msime::core_ipc {

enum class Error { Ok, InvalidPath, Peer, IO, Protocol, Busy, Timeout, Cancelled, Closed };

struct Result {
  nlohmann::json value;
  Error error = Error::Ok;
  explicit operator bool() const { return error == Error::Ok; }
};

// 对象须比调用线程活得更久。Close 可与 Call 并发；取消等待不表示服务事务回滚。
class UnixCoreClient final {
public:
  static std::unique_ptr<UnixCoreClient> connect(
      const std::string &path, Error &error,
      std::chrono::milliseconds timeout = std::chrono::seconds(5));
  ~UnixCoreClient();
  UnixCoreClient(const UnixCoreClient &) = delete;
  UnixCoreClient &operator=(const UnixCoreClient &) = delete;

  // 调用等待期限须大于零且不超过 24 小时；单次握手和写入始终不超过 5 秒。
  Result call(const std::string &method, const nlohmann::json &params,
              std::chrono::milliseconds timeout = std::chrono::seconds(5),
              const std::atomic<bool> *cancelled = nullptr);
  // 保留参数原字节，让业务层判断重复字段、未知字段和精确整数，不在宿主重写。
  Result call_raw(const std::string &method, const std::string &params,
                  std::chrono::milliseconds timeout = std::chrono::seconds(5),
                  const std::atomic<bool> *cancelled = nullptr);
  // 不在读取线程执行宿主回调，避免宿主回调重入 Call 而阻塞应答分发。
  Result take_event(std::chrono::milliseconds timeout);
  void close();

private:
  struct State;
  explicit UnixCoreClient(int socket);
  std::unique_ptr<State> state_;
};

} // 命名空间 msime::core_ipc
