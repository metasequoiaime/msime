#include "UnixCoreClient.h"

#include <algorithm>
#include <array>
#include <cerrno>
#include <condition_variable>
#include <cstring>
#include <deque>
#include <fcntl.h>
#include <map>
#include <mutex>
#include <poll.h>
#include <set>
#include <sys/socket.h>
#include <sys/stat.h>
#include <sys/un.h>
#include <thread>
#include <unistd.h>

namespace msime::core_ipc {
namespace {
using Clock = std::chrono::steady_clock;
using JSON = nlohmann::json;
constexpr std::size_t max_frame = 1U << 20;
constexpr std::size_t max_pending = 64;
constexpr std::uint64_t max_id = (std::uint64_t{1} << 53) - 1;

Error check_timeout(std::chrono::milliseconds timeout) {
  if (timeout <= std::chrono::milliseconds::zero()) return Error::Timeout;
  return timeout > std::chrono::hours(24) ? Error::Protocol : Error::Ok;
}

class File final {
public:
  explicit File(int descriptor = -1) : descriptor_(descriptor) {}
  ~File() { if (descriptor_ >= 0) ::close(descriptor_); }
  int get() const { return descriptor_; }
  int release() { const int result = descriptor_; descriptor_ = -1; return result; }
  void reset(int descriptor) { if (descriptor_ >= 0) ::close(descriptor_); descriptor_ = descriptor; }
  File(const File &) = delete;
  File &operator=(const File &) = delete;
private:
  int descriptor_;
};

bool cancelled(const std::atomic<bool> *token) { return token && token->load(); }

Error wait_socket(int socket, short events, Clock::time_point deadline,
                  const std::atomic<bool> *token = nullptr) {
  for (;;) {
    if (cancelled(token)) return Error::Cancelled;
    const auto now = Clock::now();
    if (now >= deadline) return Error::Timeout;
    auto duration = std::chrono::duration_cast<std::chrono::milliseconds>(deadline - now);
    duration = std::min(duration, token ? std::chrono::milliseconds(50) : std::chrono::milliseconds(5000));
    pollfd descriptor{socket, events, 0};
    const int result = ::poll(&descriptor, 1, static_cast<int>(std::max<std::int64_t>(1, duration.count())));
    if (result > 0) return descriptor.revents & POLLNVAL ? Error::IO : Error::Ok;
    if (result < 0 && errno != EINTR) return Error::IO;
  }
}

// 只认 macOS 自带的根目录别名；用户创建的路径链接仍由逐级 O_NOFOLLOW 拒绝。
std::string system_path(std::string path) {
#if defined(__APPLE__)
  for (const auto *name : {"tmp", "var", "etc"}) {
    const std::string prefix = std::string("/") + name;
    if (path.compare(0, prefix.size() + 1, prefix + "/") != 0) continue;
    std::array<char, 128> target{};
    const auto size = ::readlink(prefix.c_str(), target.data(), target.size());
    if (size <= 0 || static_cast<std::size_t>(size) >= target.size()) continue;
    const std::string destination(target.data(), static_cast<std::size_t>(size));
    if (destination == "/private" + prefix || destination == "private" + prefix)
      path = "/private" + path;
  }
#endif
  return path;
}

Error check_endpoint(const std::string &path, File &directory) {
  const auto separator = path.find_last_of('/');
  const auto parent = path.substr(0, separator);
  const auto name = path.substr(separator + 1);
  if (name.empty() || name == "." || name == "..") return Error::InvalidPath;
  directory.reset(::open("/", O_RDONLY | O_DIRECTORY | O_CLOEXEC));
  if (directory.get() < 0) return Error::IO;
  std::size_t begin = 1;
  while (begin < parent.size()) {
    auto end = parent.find('/', begin);
    if (end == std::string::npos) end = parent.size();
    const auto component = parent.substr(begin, end - begin);
    if (!component.empty()) {
      const int next = ::openat(directory.get(), component.c_str(),
                                O_RDONLY | O_DIRECTORY | O_NOFOLLOW | O_CLOEXEC | O_NONBLOCK);
      if (next < 0) return Error::InvalidPath;
      directory.reset(next);
    }
    begin = end + 1;
  }
  struct stat metadata{};
  if (::fstat(directory.get(), &metadata) != 0) return Error::IO;
  if (metadata.st_uid != ::geteuid() || (metadata.st_mode & 0777) != 0700) return Error::Peer;
  if (::fstatat(directory.get(), name.c_str(), &metadata, AT_SYMLINK_NOFOLLOW) != 0) return Error::IO;
  if (!S_ISSOCK(metadata.st_mode) || metadata.st_uid != ::geteuid() ||
      (metadata.st_mode & 0777) != 0600) return Error::Peer;
  return Error::Ok;
}

Error peer(int socket) {
#if defined(__linux__)
  ucred credentials{};
  socklen_t size = sizeof(credentials);
  if (::getsockopt(socket, SOL_SOCKET, SO_PEERCRED, &credentials, &size) != 0 || size != sizeof(credentials))
    return Error::Peer;
  return credentials.uid == ::geteuid() ? Error::Ok : Error::Peer;
#elif defined(__APPLE__)
  uid_t user;
  gid_t group;
  if (::getpeereid(socket, &user, &group) != 0) return Error::Peer;
  return user == ::geteuid() ? Error::Ok : Error::Peer;
#else
  (void)socket;
  return Error::Peer;
#endif
}

bool envelope(const JSON &value) {
  if (!value.is_object() || !value.contains("ok") || !value["ok"].is_boolean()) return false;
  return value["ok"].get<bool>() || (value.contains("error") && value["error"].is_string());
}

JSON control(const std::string &bytes) {
  bool duplicate = false;
  std::set<std::string> keys;
  auto result = JSON::parse(bytes, [&](int depth, JSON::parse_event_t event, JSON &value) {
    if (depth == 1 && event == JSON::parse_event_t::key && !keys.insert(value.get<std::string>()).second)
      duplicate = true;
    return true;
  });
  if (duplicate || !result.is_object() || result.size() != 2) return nullptr;
  return result;
}

} // 匿名命名空间

struct UnixCoreClient::State {
  struct Pending { bool done = false; JSON value; std::condition_variable wake; };
  explicit State(int descriptor) : socket(descriptor) {}
  int socket;
  std::thread reader;
  std::mutex mutex;
  std::mutex close_mutex;
  std::timed_mutex writer;
  std::condition_variable events_ready;
  Error failure = Error::Ok;
  std::uint64_t next = 0;
  std::map<std::uint64_t, std::shared_ptr<Pending>> pending;
  std::deque<JSON> events;

  void fail(Error error) {
    std::lock_guard guard(mutex);
    if (failure != Error::Ok) return;
    failure = error;
    // fd 在 reader 结束且 writer 退出后才关闭；这里仅唤醒阻塞 I/O。
    ::shutdown(socket, SHUT_RDWR);
    for (const auto &entry : pending) entry.second->wake.notify_all();
    events_ready.notify_all();
  }

  bool read(void *buffer, std::size_t length) {
    auto *data = static_cast<char *>(buffer);
    while (length) {
      const auto count = ::recv(socket, data, length, 0);
      if (count > 0) { data += count; length -= static_cast<std::size_t>(count); continue; }
      if (count < 0 && errno == EINTR) continue;
      if (count < 0 && (errno == EAGAIN || errno == EWOULDBLOCK)) {
        pollfd descriptor{socket, POLLIN, 0};
        int result;
        do { result = ::poll(&descriptor, 1, -1); } while (result < 0 && errno == EINTR);
        if (result > 0 && !(descriptor.revents & POLLNVAL)) continue;
      }
      return false;
    }
    return true;
  }

  void receive() {
    try {
      for (;;) {
        std::array<unsigned char, 4> header{};
        if (!read(header.data(), header.size())) { fail(Error::Closed); return; }
        const std::uint32_t length = std::uint32_t(header[0]) | (std::uint32_t(header[1]) << 8) |
            (std::uint32_t(header[2]) << 16) | (std::uint32_t(header[3]) << 24);
        if (length == 0 || length > max_frame) { fail(Error::Protocol); return; }
        std::string bytes(length, '\0');
        if (!read(bytes.data(), bytes.size())) { fail(Error::Closed); return; }
        auto message = control(bytes);
        if (message.is_null()) { fail(Error::Protocol); return; }
        std::unique_lock lock(mutex);
        if (message.contains("id") && message["id"].is_number_unsigned() && message.contains("envelope") &&
            envelope(message["envelope"])) {
          const auto id = message["id"].get<std::uint64_t>();
          if (id == 0 || id > next) { lock.unlock(); fail(Error::Protocol); return; }
          const auto entry = pending.find(id);
          if (entry != pending.end()) {
            entry->second->value = std::move(message["envelope"]);
            entry->second->done = true;
            entry->second->wake.notify_all();
            pending.erase(entry);
          }
        } else if (message.contains("event") && message["event"].is_string() &&
                   !message["event"].get_ref<const std::string &>().empty() && message.contains("data")) {
          if (events.size() >= max_pending) { lock.unlock(); fail(Error::Protocol); return; }
          events.push_back(std::move(message));
          events_ready.notify_one();
        } else { lock.unlock(); fail(Error::Protocol); return; }
      }
    } catch (...) { fail(Error::Protocol); }
  }

  Error write(const std::string &bytes, Clock::time_point deadline, const std::atomic<bool> *token) {
    std::array<unsigned char, 4> header{};
    for (unsigned shift = 0; shift != 32; shift += 8)
      header[shift / 8] = static_cast<unsigned char>((bytes.size() >> shift) & 255);
    const std::array<std::pair<const char *, std::size_t>, 2> parts{{
        {reinterpret_cast<const char *>(header.data()), header.size()}, {bytes.data(), bytes.size()}}};
    for (const auto &part : parts) {
      auto *data = part.first;
      auto remaining = part.second;
      while (remaining) {
        const auto ready = wait_socket(socket, POLLOUT, deadline, token);
        if (ready != Error::Ok) return ready;
#if defined(MSG_NOSIGNAL)
        const int flags = MSG_NOSIGNAL;
#else
        const int flags = 0;
#endif
        const auto count = ::send(socket, data, remaining, flags);
        if (count > 0) { data += count; remaining -= static_cast<std::size_t>(count); continue; }
        if (count < 0 && (errno == EINTR || errno == EAGAIN || errno == EWOULDBLOCK)) continue;
        return Error::IO;
      }
    }
    return Error::Ok;
  }
};

UnixCoreClient::UnixCoreClient(int socket) : state_(std::make_unique<State>(socket)) {
  state_->reader = std::thread([state = state_.get()] { state->receive(); });
}

std::unique_ptr<UnixCoreClient> UnixCoreClient::connect(
    const std::string &input, Error &error, std::chrono::milliseconds timeout) {
  error = check_timeout(timeout);
  if (error != Error::Ok) return nullptr;
  error = Error::InvalidPath;
  if (input.empty() || input[0] != '/' || input.find('\0') != std::string::npos) return nullptr;
  const auto path = system_path(input);
  sockaddr_un address{};
  if (input.size() >= sizeof(address.sun_path)) return nullptr;
  File directory;
  if ((error = check_endpoint(path, directory)) != Error::Ok) return nullptr;
  const auto deadline = Clock::now() + std::min(timeout, std::chrono::milliseconds(5000));
#if defined(__linux__)
  File socket(::socket(AF_UNIX, SOCK_STREAM | SOCK_CLOEXEC | SOCK_NONBLOCK, 0));
#else
  File socket(::socket(AF_UNIX, SOCK_STREAM, 0));
#endif
  error = Error::IO;
  if (socket.get() < 0) return nullptr;
#if !defined(__linux__)
  if (::fcntl(socket.get(), F_SETFD, FD_CLOEXEC) != 0 ||
      ::fcntl(socket.get(), F_SETFL, O_NONBLOCK) != 0) return nullptr;
  const int no_signal = 1;
  if (::setsockopt(socket.get(), SOL_SOCKET, SO_NOSIGPIPE, &no_signal, sizeof(no_signal)) != 0) return nullptr;
#endif
  address.sun_family = AF_UNIX;
#if defined(__APPLE__)
  address.sun_len = sizeof(address);
#endif
  std::memcpy(address.sun_path, input.c_str(), input.size() + 1);
  if (::connect(socket.get(), reinterpret_cast<sockaddr *>(&address), sizeof(address)) != 0) {
    if (errno != EINPROGRESS && errno != EAGAIN) return nullptr;
    if ((error = wait_socket(socket.get(), POLLOUT, deadline)) != Error::Ok) return nullptr;
    int reason = 0;
    socklen_t size = sizeof(reason);
    if (::getsockopt(socket.get(), SOL_SOCKET, SO_ERROR, &reason, &size) != 0 || reason != 0) {
      error = Error::IO;
      return nullptr;
    }
  }
  if ((error = peer(socket.get())) != Error::Ok) return nullptr;
  // 线程构造失败时仍由 File 持有 fd；成功后才交给 client。
  auto client = std::unique_ptr<UnixCoreClient>(new UnixCoreClient(socket.get()));
  socket.release();
  auto remaining = std::chrono::duration_cast<std::chrono::milliseconds>(deadline - Clock::now());
  const auto description = client->call("dispatch.describe", nullptr, remaining);
  error = description.error;
  if (!description) return nullptr;
  const auto &value = description.value;
  const auto matches_version = [](const JSON &document, const char *key, int expected) {
    const auto entry = document.find(key);
    return entry != document.end() && entry->is_number_integer() && *entry == expected;
  };
  if (!value.value("ok", false) || !value.contains("value") || !value["value"].is_object() ||
      !matches_version(value["value"], "abi", 3) || !matches_version(value["value"], "dispatch", 1)) {
    error = Error::Protocol;
    return nullptr;
  }
  error = Error::Ok;
  return client;
}

UnixCoreClient::~UnixCoreClient() { close(); }

Result UnixCoreClient::call(const std::string &method, const JSON &params,
                            std::chrono::milliseconds timeout, const std::atomic<bool> *token) {
  try { return call_raw(method, params.dump(), timeout, token); }
  catch (...) { return {nullptr, Error::Protocol}; }
}

Result UnixCoreClient::call_raw(const std::string &method, const std::string &params,
                                std::chrono::milliseconds timeout, const std::atomic<bool> *token) {
  if (const auto error = check_timeout(timeout); error != Error::Ok) return {nullptr, error};
  const auto deadline = Clock::now() + timeout;
  if (method.empty() || params.size() > max_frame || !JSON::accept(params)) return {nullptr, Error::Protocol};
  std::unique_lock<std::timed_mutex> sending(state_->writer, std::defer_lock);
  while (!sending.try_lock_for(std::chrono::milliseconds(1))) {
    if (cancelled(token)) return {nullptr, Error::Cancelled};
    if (Clock::now() >= deadline) return {nullptr, Error::Timeout};
  }
  if (cancelled(token)) return {nullptr, Error::Cancelled};
  if (Clock::now() >= deadline) return {nullptr, Error::Timeout};
  auto pending = std::make_shared<State::Pending>();
  std::unique_lock lock(state_->mutex);
  if (state_->failure != Error::Ok) return {nullptr, state_->failure};
  if (state_->pending.size() >= max_pending) return {nullptr, Error::Busy};
  if (state_->next == max_id) return {nullptr, Error::Protocol};
  const auto id = state_->next + 1;
  std::string bytes;
  try { bytes = "{\"id\":" + std::to_string(id) + ",\"method\":" + JSON(method).dump() + ",\"params\":" + params + "}"; }
  catch (...) { return {nullptr, Error::Protocol}; }
  if (bytes.size() > max_frame) return {nullptr, Error::Protocol};
  state_->next = id;
  state_->pending.emplace(id, pending);
  lock.unlock();
  const auto error = state_->write(bytes, std::min(deadline, Clock::now() + std::chrono::seconds(5)), token);
  sending.unlock();
  if (error != Error::Ok) state_->fail(error);
  lock.lock();
  for (;;) {
    if (pending->done) return {std::move(pending->value), Error::Ok};
    Error result = state_->failure;
    if (result == Error::Ok && cancelled(token)) result = Error::Cancelled;
    if (result == Error::Ok && Clock::now() >= deadline) result = Error::Timeout;
    if (result != Error::Ok) { state_->pending.erase(id); return {nullptr, result}; }
    pending->wake.wait_until(lock, token ? std::min(deadline, Clock::now() + std::chrono::milliseconds(50)) : deadline);
  }
}

Result UnixCoreClient::take_event(std::chrono::milliseconds timeout) {
  if (timeout < std::chrono::milliseconds::zero()) return {nullptr, Error::Timeout};
  if (timeout > std::chrono::hours(24)) return {nullptr, Error::Protocol};
  std::unique_lock lock(state_->mutex);
  if (!state_->events_ready.wait_for(lock, timeout, [&] {
        return !state_->events.empty() || state_->failure != Error::Ok;
      })) return {nullptr, Error::Timeout};
  if (state_->events.empty()) return {nullptr, state_->failure};
  auto event = std::move(state_->events.front());
  state_->events.pop_front();
  return {std::move(event), Error::Ok};
}

void UnixCoreClient::close() {
  std::lock_guard closing(state_->close_mutex);
  state_->fail(Error::Closed);
  if (state_->reader.joinable()) state_->reader.join();
  std::lock_guard writing(state_->writer);
  std::lock_guard lock(state_->mutex);
  if (state_->socket >= 0) { ::close(state_->socket); state_->socket = -1; }
}

} // 命名空间 msime::core_ipc
