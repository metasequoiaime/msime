// Spike client for core-ipc/v1 (design section 3.5): connects to the Go echo server over a Unix stream socket or a Windows named pipe, checks dispatch.describe, then times echo round trips of a fixed request frame size and prints one JSON line with the percentiles.
//
// It builds and checks JSON as exact byte strings because the spike server's replies are deterministic; the production core_client uses a real JSON library, whose parse cost is not in these numbers.
//
// Usage: ipc_client --endpoint PATH [--size BYTES] [--iterations N] [--warmup N] [--label TEXT] [--once]
// Exit codes: 0 success, 1 usage, 2 connect failed, 3 connection closed by the server (peer rejected), 4 protocol mismatch.

#include <algorithm>
#include <chrono>
#include <cmath>
#include <cstdint>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <string>
#include <unordered_map>
#include <vector>

#ifdef _WIN32
#include <windows.h>
#else
#include <cerrno>
#include <sys/socket.h>
#include <sys/un.h>
#include <unistd.h>
#endif

namespace {

constexpr uint32_t kMaxFrame = 1u << 20;

enum Exit { kOk = 0, kUsage = 1, kConnect = 2, kClosed = 3, kProtocol = 4 };

class Channel {
 public:
  Channel() = default;
  Channel(const Channel&) = delete;
  Channel& operator=(const Channel&) = delete;
  ~Channel() { close(); }

#ifdef _WIN32
  bool open(const std::string& endpoint, std::string& error) {
    handle_ = CreateFileA(endpoint.c_str(), GENERIC_READ | GENERIC_WRITE, 0, nullptr, OPEN_EXISTING,
                          SECURITY_SQOS_PRESENT | SECURITY_IDENTIFICATION, nullptr);
    if (handle_ == INVALID_HANDLE_VALUE) {
      error = "CreateFile failed: " + std::to_string(GetLastError());
      return false;
    }
    return true;
  }

  bool write_all(const char* data, size_t size) {
    while (size > 0) {
      DWORD written = 0;
      if (!WriteFile(handle_, data, static_cast<DWORD>(size), &written, nullptr)) return false;
      data += written;
      size -= written;
    }
    return true;
  }

  bool read_all(char* data, size_t size) {
    while (size > 0) {
      DWORD got = 0;
      if (!ReadFile(handle_, data, static_cast<DWORD>(size), &got, nullptr) || got == 0) return false;
      data += got;
      size -= got;
    }
    return true;
  }

  void close() {
    if (handle_ != INVALID_HANDLE_VALUE) CloseHandle(handle_);
    handle_ = INVALID_HANDLE_VALUE;
  }

 private:
  HANDLE handle_ = INVALID_HANDLE_VALUE;
#else
  bool open(const std::string& endpoint, std::string& error) {
    sockaddr_un addr{};
    addr.sun_family = AF_UNIX;
    // Keep one byte for the NUL, so the limit is the same as the Go server's: 103 bytes on macOS, 107 on Linux.
    if (endpoint.size() >= sizeof(addr.sun_path)) {
      error = "socket path is " + std::to_string(endpoint.size()) + " bytes, sun_path holds " + std::to_string(sizeof(addr.sun_path));
      return false;
    }
    std::memcpy(addr.sun_path, endpoint.data(), endpoint.size());
    fd_ = socket(AF_UNIX, SOCK_STREAM, 0);
    if (fd_ < 0) {
      error = std::string("socket: ") + std::strerror(errno);
      return false;
    }
#ifdef SO_NOSIGPIPE
    int one = 1;
    setsockopt(fd_, SOL_SOCKET, SO_NOSIGPIPE, &one, sizeof(one));
#endif
    if (connect(fd_, reinterpret_cast<sockaddr*>(&addr), sizeof(addr)) != 0) {
      error = std::string("connect: ") + std::strerror(errno);
      return false;
    }
    return true;
  }

  bool write_all(const char* data, size_t size) {
#ifdef MSG_NOSIGNAL
    constexpr int flags = MSG_NOSIGNAL;
#else
    constexpr int flags = 0;
#endif
    while (size > 0) {
      ssize_t n = send(fd_, data, size, flags);
      if (n < 0 && errno == EINTR) continue;
      if (n <= 0) return false;
      data += n;
      size -= static_cast<size_t>(n);
    }
    return true;
  }

  bool read_all(char* data, size_t size) {
    while (size > 0) {
      ssize_t n = recv(fd_, data, size, 0);
      if (n < 0 && errno == EINTR) continue;
      if (n <= 0) return false;
      data += n;
      size -= static_cast<size_t>(n);
    }
    return true;
  }

  void close() {
    if (fd_ >= 0) ::close(fd_);
    fd_ = -1;
  }

 private:
  int fd_ = -1;
#endif
};

// Sends one frame and reads one reply frame into reply. Returns kOk, kClosed or kProtocol.
int call(Channel& channel, std::string& frame, const std::string& body, std::string& reply) {
  const auto n = static_cast<uint32_t>(body.size());
  frame.clear();
  for (int shift = 0; shift < 32; shift += 8) frame.push_back(static_cast<char>((n >> shift) & 0xff));
  frame.append(body);
  if (!channel.write_all(frame.data(), frame.size())) return kClosed;
  unsigned char header[4];
  if (!channel.read_all(reinterpret_cast<char*>(header), sizeof(header))) return kClosed;
  const uint32_t length = uint32_t(header[0]) | uint32_t(header[1]) << 8 | uint32_t(header[2]) << 16 | uint32_t(header[3]) << 24;
  if (length > kMaxFrame) return kProtocol;
  reply.resize(length);
  if (length > 0 && !channel.read_all(&reply[0], length)) return kClosed;
  return kOk;
}

// Payload of exactly size bytes: whole "水杉输入法msime-ipc-" units (25 bytes, so multi-byte UTF-8 goes through the server's decoder) padded with ASCII.
const std::string& payload(size_t size) {
  static std::unordered_map<size_t, std::string> cache;
  auto it = cache.find(size);
  if (it != cache.end()) return it->second;
  static const std::string unit = "\xe6\xb0\xb4\xe6\x9d\x89\xe8\xbe\x93\xe5\x85\xa5\xe6\xb3\x95msime-ipc-";
  std::string data;
  data.reserve(size);
  while (data.size() + unit.size() <= size) data.append(unit);
  data.append(size - data.size(), 'x');
  return cache.emplace(size, std::move(data)).first->second;
}

double micros(uint64_t ns) { return static_cast<double>(ns) / 1000.0; }

uint64_t nearest_rank(const std::vector<uint64_t>& sorted, double q) {
  auto rank = static_cast<size_t>(std::ceil(q * static_cast<double>(sorted.size())));
  if (rank == 0) rank = 1;
  return sorted[std::min(rank, sorted.size()) - 1];
}

struct Options {
  std::string endpoint;
  std::string label = "run";
  size_t size = 4096;
  size_t iterations = 100000;
  size_t warmup = 1000;
  bool once = false;
};

bool parse(int argc, char** argv, Options& options) {
  for (int i = 1; i < argc; ++i) {
    std::string arg = argv[i];
    auto value = [&](const char* name) -> const char* {
      if (i + 1 >= argc) {
        std::fprintf(stderr, "%s needs a value\n", name);
        return nullptr;
      }
      return argv[++i];
    };
    const char* v = nullptr;
    if (arg == "--once") {
      options.once = true;
    } else if (arg == "--endpoint") {
      if (!(v = value("--endpoint"))) return false;
      options.endpoint = v;
    } else if (arg == "--label") {
      if (!(v = value("--label"))) return false;
      options.label = v;
    } else if (arg == "--size") {
      if (!(v = value("--size"))) return false;
      options.size = std::strtoull(v, nullptr, 10);
    } else if (arg == "--iterations") {
      if (!(v = value("--iterations"))) return false;
      options.iterations = std::strtoull(v, nullptr, 10);
    } else if (arg == "--warmup") {
      if (!(v = value("--warmup"))) return false;
      options.warmup = std::strtoull(v, nullptr, 10);
    } else {
      std::fprintf(stderr, "unknown argument %s\n", arg.c_str());
      return false;
    }
  }
  if (options.endpoint.empty() || options.size == 0 || options.size > kMaxFrame || options.iterations == 0) {
    std::fprintf(stderr, "usage: ipc_client --endpoint PATH [--size BYTES] [--iterations N] [--warmup N] [--label TEXT] [--once]\n");
    return false;
  }
  return true;
}

}  // namespace

int main(int argc, char** argv) {
  Options options;
  if (!parse(argc, argv, options)) return kUsage;

  Channel channel;
  std::string error;
  if (!channel.open(options.endpoint, error)) {
    std::fprintf(stderr, "connect failed: %s\n", error.c_str());
    return kConnect;
  }

  std::string frame, reply, body, expected;
  frame.reserve(options.size + 4);
  reply.reserve(options.size + 64);
  int rc = call(channel, frame, R"({"id":0,"method":"dispatch.describe"})", reply);
  if (rc != kOk) {
    std::fprintf(stderr, rc == kClosed ? "server closed the connection\n" : "oversized reply\n");
    return rc;
  }
  if (reply.find(R"({"id":0,"envelope":{"ok":true,"value":{"abi":3,"dispatch":1,)") != 0) {
    std::fprintf(stderr, "unexpected describe reply: %s\n", reply.c_str());
    return kProtocol;
  }

  const size_t runs = options.once ? 1 : options.warmup + options.iterations;
  std::vector<uint64_t> samples;
  samples.reserve(options.once ? 1 : options.iterations);
  size_t reply_size = 0;
  for (size_t i = 0; i < runs; ++i) {
    const std::string id = std::to_string(i + 1);
    const std::string prefix = R"({"id":)" + id + R"(,"method":"echo","params":{"data":")";
    const std::string suffix = R"("}})";
    if (prefix.size() + suffix.size() >= options.size) {
      std::fprintf(stderr, "--size %zu is smaller than the request envelope\n", options.size);
      return kUsage;
    }
    const std::string& data = payload(options.size - prefix.size() - suffix.size());
    body.clear();
    body.append(prefix).append(data).append(suffix);

    const auto start = std::chrono::steady_clock::now();
    rc = call(channel, frame, body, reply);
    const auto end = std::chrono::steady_clock::now();
    if (rc != kOk) {
      std::fprintf(stderr, rc == kClosed ? "server closed the connection\n" : "oversized reply\n");
      return rc;
    }

    expected.clear();
    expected.append(R"({"id":)").append(id).append(R"(,"envelope":{"ok":true,"value":{"data":")").append(data).append(R"("}}})");
    if (reply != expected) {
      std::fprintf(stderr, "reply %zu does not echo the request (%zu bytes, expected %zu)\n", i + 1, reply.size(), expected.size());
      return kProtocol;
    }
    reply_size = reply.size();
    if (options.once || i >= options.warmup) {
      samples.push_back(static_cast<uint64_t>(std::chrono::duration_cast<std::chrono::nanoseconds>(end - start).count()));
    }
  }

  std::sort(samples.begin(), samples.end());
  long double total = 0;
  for (uint64_t s : samples) total += s;
  std::printf(
      "{\"label\":\"%s\",\"size\":%zu,\"reply_size\":%zu,\"iterations\":%zu,\"warmup\":%zu,"
      "\"min_us\":%.2f,\"p50_us\":%.2f,\"p99_us\":%.2f,\"p999_us\":%.2f,\"max_us\":%.2f,\"mean_us\":%.2f}\n",
      options.label.c_str(), options.size, reply_size, samples.size(), options.once ? 0 : options.warmup,
      micros(samples.front()), micros(nearest_rank(samples, 0.50)), micros(nearest_rank(samples, 0.99)),
      micros(nearest_rank(samples, 0.999)), micros(samples.back()),
      static_cast<double>(total / samples.size()) / 1000.0);
  return kOk;
}
