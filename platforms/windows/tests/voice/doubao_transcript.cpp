#include "DoubaoResponse.h"

#include <iostream>
#include <stdexcept>
#include <string>
#include <vector>

using namespace msime::windows;
namespace {
void require(bool value, int line) {
  if (!value)
    throw std::runtime_error("doubao transcript failed at line " + std::to_string(line));
}
#define REQUIRE(value) require((value), __LINE__)
} // namespace

int main() {
  try {
    using nlohmann::json;
    const auto frame = [](bool last, const std::string &payload) {
      return json{{"ok", true}, {"value", {{"last", last}, {"payload", payload}}}};
    };
    std::vector<std::string> previews;
    const auto replay = [&](const std::vector<json> &messages, bool sent = true) {
      previews.clear();
      auto it = messages.begin();
      return receive_doubao_result(
          [&] { return it == messages.end() ? json{} : *it++; },
          std::atomic_bool{sent}, [&](const std::string &text) { previews.push_back(text); });
    };
    const auto first = frame(false, R"({"result":{"text":"甲"}})");
    const auto last = frame(true, R"({"result":[{"text":"甲"},{"text":"乙"}]})");
    auto complete = replay({first, first, last});
    REQUIRE(complete.error.empty() && complete.text == "甲乙");
    REQUIRE(previews == (std::vector<std::string>{"甲", "甲乙"}));
    // 只确认结束的末帧可以沿用预览；没有末帧、过早的末帧和错误帧都不行。
    REQUIRE(replay({first, frame(true, "{}")}).text == "甲");
    auto silence = replay({frame(true, R"({"result":{"text":""}})")});
    REQUIRE(silence.text.empty() && silence.error.empty());
    const auto disconnect = replay({first});
    const auto invalid = replay({first, frame(true, "{")});
    const auto provider = replay({first, json::parse(R"({"ok":true,"value":{"error_code":45000001}})")});
    REQUIRE(disconnect.error != invalid.error);
    REQUIRE(provider.error.find("45000001") != std::string::npos);
    for (const auto &failure : {
             replay({}), disconnect, invalid, provider, replay({first, last}, false),
             replay({first, json::parse(R"({"ok":false})")}),
             replay({first, frame(true, R"({"error":{"code":42}})")}),
             replay({first, frame(true, R"({"payload_msg":{"code":42}})")}),
             replay({first, frame(true, R"({"result":[{"text":"甲"},{"text":null}]})")}),
             replay({first, frame(true, R"({"result":{"text":7}})")})}) {
      REQUIRE(failure.text.empty() && !failure.error.empty());
    }
    // bigmodel_async: "result" is an object.
    REQUIRE(doubao_transcript(json::parse(R"({"result":{"text":"合成文本"}})")) == "合成文本");
    // bigmodel_nostream: "result" is a list of segments, joined in order. This shape used to yield nothing, so the whole recording was lost.
    REQUIRE(doubao_transcript(json::parse(
                R"({"result":[{"text":"第一段"},{"text":"第二段"}]})")) == "第一段第二段");
    REQUIRE(doubao_transcript(json::parse(
                R"({"result":[{"text":"a"},7,{"confidence":1},{"text":null},{"text":"b"}]})")) == "ab");
    REQUIRE(doubao_transcript(json::parse(R"({"result":[]})")).empty());
    // The legacy envelope, in both shapes.
    REQUIRE(doubao_transcript(json::parse(
                R"({"payload_msg":{"result":{"text":"旧"}}})")) == "旧");
    REQUIRE(doubao_transcript(json::parse(
                R"({"payload_msg":{"result":[{"text":"旧"},{"text":"版"}]}})")) == "旧版");
    REQUIRE(doubao_transcript(json::parse(
                R"({"result":{"text":"坏\u0000文本"}})"))
                .empty());
    REQUIRE(doubao_transcript(json::parse(
                R"({"result":[{"text":"安全"},{"text":"坏\u0007文本"}]})"))
                .empty());
    REQUIRE(doubao_transcript(json::parse(
                R"({"result":{"text":"坏\u0085文本"}})"))
                .empty());
    // Anything else is no transcript, never an exception.
    REQUIRE(doubao_transcript(json::parse(R"({"result":"text"})")).empty());
    REQUIRE(doubao_transcript(json::parse(R"({"result":{"text":3}})")).empty());
    REQUIRE(doubao_transcript(json::parse(R"([{"text":"x"}])")).empty());
    REQUIRE(doubao_transcript(json::parse(R"({"payload_msg":"x"})")).empty());
  } catch (const std::exception &error) {
    std::cerr << error.what() << '\n';
    return 1;
  }
  return 0;
}
