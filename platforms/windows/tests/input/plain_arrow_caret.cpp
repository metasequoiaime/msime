// 不带修饰键的左右键在全拼里按字母移拼音光标（#11909）：Server 的会话经 ReplyComposer 收到真实按键，TIP 的宿主会话发 _HandleCompositionArrowKey 发的同一条命令，两边的光标、原文都要动，并且不进整句改字。以前两边都把左右键换成整句改字命令，字母光标停在末尾，打错的字母改不了。
#include "ipc/ReplyComposer.h"
#include "../../tsf/EngineSessionAdapter.h"
#include <chrono>
#include <cstdio>
#include <cstdlib>
#include <filesystem>

using namespace msime::windows;
using nlohmann::json;
namespace {
std::filesystem::path fixture;
void require(bool value, const char *message) {
  if (!value) { std::fprintf(stderr, "FAIL: %s\n", message); std::exit(EXIT_FAILURE); }
}

json session_options(const std::filesystem::path &root) {
  char *defaults = msime_client_default_preferences();
  require(defaults != nullptr, "shared preference defaults available");
  auto preferences = json::parse(defaults).at("value");
  msime_client_string_free(defaults);
  // 出厂偏好，只固定方案和中文状态、关掉学习，按键行为与用户装好后的一样。
  preferences["scheme"] = "quanpin";
  preferences["default_ime_mode"] = "chinese";
  preferences["learning"] = false;
  json options{{"api_version", 1}, {"preferences", preferences}};
  for (const char *name : {"resources", "user_data", "cache", "dictionaries"}) {
    std::filesystem::create_directories(root / name);
    options[name] = (root / name).u8string();
  }
  for (const char *name : {"resources", "dictionaries"})
    std::filesystem::copy_file(fixture, root / name / "msime-pinyin.db");
  return options;
}

json tip_view(const msime::tsf::EngineSessionAdapter &tip) {
  std::string raw, error;
  require(tip.view(&raw, &error), "TIP view available");
  return json::parse(raw).at("value");
}
} // namespace

int main(int argc, char **argv) {
  require(argc == 2, "synthetic dictionary fixture is required");
  fixture = std::filesystem::path(argv[1]);
  const auto root = std::filesystem::temp_directory_path() /
      ("msime-plain-arrow-caret-" + std::to_string(std::chrono::steady_clock::now().time_since_epoch().count()));
  std::filesystem::create_directories(root);
  struct Cleanup { std::filesystem::path root;
    ~Cleanup() { std::error_code error; std::filesystem::remove_all(root, error); }
  } cleanup{root};
  const auto options = session_options(root).dump();

  ServerSession server(42, options);
  server.activate(1);
  msime::tsf::EngineSessionAdapter tip, sentence;
  std::string raw, error;
  require(tip.create(options, &error) && tip.focus(true, &raw, &error), "TIP session created");
  require(sentence.create(options, &error) && sentence.focus(true, &raw, &error), "reference session created");
  ReplyComposer composer(42, 1);
  uint64_t request = 0;
  const auto key = [&](uint32_t code, wchar_t text) {
    FanyImeNamedpipeData packet{};
    packet.client_id = 42;
    packet.request_id = ++request;
    packet.keycode = code;
    packet.wch = text;
    const auto reply = composer.basic_key(server, packet, 1, TsfPreeditStyle::Local);
    require(reply.has_value() && (!reply->encoded || static_cast<bool>(*reply->encoded)), "Server key produces a valid reply");
    composer.confirm_delivery(42, 1, request);
  };
  const auto same = [&](const char *spelling, unsigned caret) {
    const auto server_view = server.view();
    const auto host_view = tip_view(tip);
    for (const auto *view : {&server_view, &host_view}) {
      require(view->at("editing_text") == spelling, "spelling edited at the caret");
      require(view->at("caret_position") == caret, "letter caret moved");
      require(view->value("conversion", std::string{}).empty(), "plain arrows never enter sentence editing");
    }
  };

  for (unsigned char letter : std::string("woshi")) {
    key(letter - 'a' + 'A', letter);
    require(tip.character(letter, false, &raw, &error), "TIP types");
    require(sentence.character(letter, false, &raw, &error), "reference session types");
  }
  same("woshi", 5);
  // 前提：这一串能进整句改字。改字命令只换汉字焦点，字母光标停在末尾，这正是旧的左右键让光标挪不动的原因。
  require(sentence.command(MSIME_CONVERSION_LEFT, &raw, &error), "reference session takes the sentence command");
  const auto converted = json::parse(raw).at("value").at("view");
  require(!converted.value("conversion", std::string{}).empty() && converted.at("caret_position") == 5u,
          "the fixture's first row enters sentence editing and keeps the letter caret at the end");

  key(0x25, 0);
  require(tip.command(MSIME_MOVE_LEFT, &raw, &error), "TIP moves left");
  same("woshi", 4);
  key(0x25, 0);
  require(tip.command(MSIME_MOVE_LEFT, &raw, &error), "TIP moves left again");
  same("woshi", 3);
  // 光标停在 h 前，退格删掉的是它前面的 s，不是末尾的 i。
  key(0x08, 0);
  require(tip.command(MSIME_BACKSPACE, &raw, &error), "TIP backspace");
  same("wohi", 2);
  key('S', 's');
  require(tip.character('s', false, &raw, &error), "TIP types at the caret");
  same("woshi", 3);
  key(0x27, 0);
  require(tip.command(MSIME_MOVE_RIGHT, &raw, &error), "TIP moves right");
  same("woshi", 4);
  // 只移光标也换一代候选，光标停在中间时候选还换成光标前那段的：高亮下标仍是 0，拿它判断候选没变就会留着旧身份（#12664）。
  key(0x27, 0);
  require(tip.command(MSIME_MOVE_RIGHT, &raw, &error), "TIP moves right to the end");
  same("woshi", 5);
  const auto whole = tip_view(tip);
  key(0x25, 0);
  require(tip.command(MSIME_MOVE_LEFT, &raw, &error), "TIP moves left into the last syllable");
  same("woshi", 4);
  const auto prefix = tip_view(tip);
  const auto &old_id = whole.at("candidates").at(0).at("id");
  const auto &row = prefix.at("candidates").at(0);
  require(whole.at("candidates").at(0).at("highlighted") == true && row.at("highlighted") == true,
          "the first row stays highlighted across the caret move");
  require(prefix.at("generation") != whole.at("generation") &&
              row.at("text") != whole.at("candidates").at(0).at("text"),
          "a caret move replaces the candidates and their generation");
  require(!tip.select(old_id.at("generation").get<uint64_t>(), old_id.at("index").get<size_t>(), &raw, &error),
          "the identities from before the caret move are refused");
  require(tip.select(row.at("id").at("generation").get<uint64_t>(), row.at("id").at("index").get<size_t>(), &raw, &error),
          "the refreshed identity selects");
  const auto partial = json::parse(raw).at("value").at("view");
  require(partial.at("editing_text") == "shi" && partial.at("phrase_prefix") == row.at("text"),
          "a selection before the caret keeps the rest composing");
  std::puts("plain arrow caret: passed");
}
