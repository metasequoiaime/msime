// 具备 X11 SDK 时按真实宿主的包含顺序编译，公共接口不能碰撞 None／Success 宏。
#if __has_include(<X11/Xlib.h>)
#include <X11/Xlib.h>
#endif
#include "UnixCoreClient.h"
#include "../../src/providers/dictionary_core_request.h"

#include <atomic>
#include <algorithm>
#include <chrono>
#include <iostream>
#include <string>
#include <thread>
#include <vector>

using namespace std::chrono_literals;
using msime::core_ipc::Error;
using msime::core_ipc::UnixCoreClient;
using JSON = nlohmann::json;

int main(int argc, char **argv) {
  if (argc != 3) return 2;
  try {
    const std::string mode(argv[1]), path(argv[2]);
    if (mode == "dictionary") return msime::linux_host::dictionary_core_request(path, std::cin, std::cout);
    Error error;
    auto client = UnixCoreClient::connect(path, error, 1s);
    if (mode == "peer") return !client && error == Error::Peer ? 0 : 3;
    if (mode == "path") return !client && error == Error::InvalidPath ? 0 : 3;
    if (mode == "reject") return !client && error == Error::Protocol ? 0 : 3;
    if (mode == "handshake-timeout") return !client && error == Error::Timeout ? 0 : 3;
    if (!client) return 4;
    if (mode == "benchmark") {
      const std::string data(4094, 's');
      std::vector<std::int64_t> samples;
      for (int i = 0; i < 2100; ++i) {
        const auto start = std::chrono::steady_clock::now();
        const auto response = client->call("echo", data);
        const auto elapsed = std::chrono::steady_clock::now() - start;
        if (!response || response.value["value"] != data) return 19;
        if (i >= 100) samples.push_back(std::chrono::duration_cast<std::chrono::nanoseconds>(elapsed).count());
      }
      std::sort(samples.begin(), samples.end());
#if defined(__OPTIMIZE__)
      const bool optimized = true;
#else
      const bool optimized = false;
#endif
      std::cout << JSON{{"p99_ns", samples[(samples.size() - 1) * 99 / 100]},
                       {"samples", samples.size()}, {"optimized", optimized}}.dump() << '\n';
      return 0;
    }
    if (mode == "fault" || mode == "truncated") {
      const auto response = client->call("echo", nullptr, 1s);
      return !response && response.error == (mode == "fault" ? Error::Protocol : Error::Closed) ? 0 : 5;
    }
    if (mode == "boundary") {
      const auto response = client->call("echo", nullptr, 1s);
      const auto overhead = JSON{{"id", 2}, {"envelope", {{"ok", true}, {"value", ""}}}}.dump().size();
      return response && response.value["value"].get_ref<const std::string &>().size() == (1U << 20) - overhead ? 0 : 5;
    }
    if (mode == "capacity") {
      std::atomic<int> failed{0};
      std::vector<std::thread> workers;
      for (int i = 0; i < 64; ++i) workers.emplace_back([&] {
        const auto result = client->call("hold", nullptr);
        if (result || result.error != Error::Closed) ++failed;
      });
      const auto event = client->take_event(2s);
      const auto busy = client->call("extra", nullptr);
      const bool correct = event && event.value["event"] == "capacity" && !busy && busy.error == Error::Busy;
      client->close();
      for (auto &worker : workers) worker.join();
      return correct && failed == 0 ? 0 : 6;
    }
    if (mode == "close") {
      std::atomic<bool> ended{false};
      std::thread worker([&] {
        const auto result = client->call("wait", nullptr);
        ended = !result && result.error == Error::Closed;
      });
      // 服务端只在处理器实际进入后推送，关闭不靠睡眠猜测时序。
      const auto event = client->take_event(1s);
      client->close();
      worker.join();
      return event && ended ? 0 : 7;
    }
    if (mode != "roundtrip") return 2;
    std::atomic<int> failed{0};
    std::vector<std::thread> workers;
    for (int i = 0; i < 12; ++i) workers.emplace_back([&, i] {
      const auto result = client->call("echo", i);
      if (!result || !result.value["ok"].get<bool>() || result.value["value"] != i) ++failed;
    });
    for (auto &worker : workers) worker.join();
    if (failed) return 8;
    const auto raw = client->call_raw("raw", " {\"x\":1,\"x\":2,\"n\":18446744073709551615} ");
    if (!raw || raw.value["value"] != true) return 9;
    const auto timed = client->call("slow", nullptr, 20ms);
    if (timed || timed.error != Error::Timeout) return 10;
    std::atomic<bool> token{false};
    std::atomic<bool> abandoned{false};
    std::thread waiting([&] {
      const auto result = client->call("cancel_wait", nullptr, 2s, &token);
      abandoned = !result && result.error == Error::Cancelled;
    });
    const auto ready = client->take_event(1s);
    token = true;
    waiting.join();
    if (!abandoned || !ready || ready.value["event"] != "cancel.ready") return 11;
    const auto later = client->call("delayed_echo", "after");
    if (!later || later.value["value"] != "after") return 12;
    const auto push = client->call("push", nullptr);
    const auto event = client->take_event(1s);
    if (!push || !event || event.value != JSON{{"event", "config.changed"}, {"data", {{"generation", 7}}}}) return 13;
    if (client->call_raw("echo", std::string((1U << 20) + 1, ' '))) return 14;
    if (client->call_raw("echo", "\"" + std::string((1U << 20) - 2, 's') + "\"")) return 14;
    if (client->call("\xff", nullptr)) return 15;
    if (client->call_raw("echo", "{")) return 16;
    if (client->call("echo", nullptr, std::chrono::milliseconds::max()).error != Error::Protocol) return 16;
    if (client->call("echo", nullptr, 0ms).error != Error::Timeout) return 16;
    if (client->take_event(std::chrono::milliseconds::max()).error != Error::Protocol) return 16;
    if (client->take_event(std::chrono::milliseconds::min()).error != Error::Timeout) return 16;
    const auto intact = client->call("echo", 42);
    if (!intact || intact.value["value"] != 42) return 17;
    client->close();
    client->close();
    if (client->call("echo", nullptr).error != Error::Closed) return 18;
    return 0;
  } catch (...) {
    // 验收仅返回封闭状态码，不回显请求、路径或异常内容。
    return 99;
  }
}
