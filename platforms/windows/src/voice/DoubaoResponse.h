#pragma once
#include "DoubaoTranscript.h"

#include <atomic>
#include <string>
#include <utility>

namespace msime::windows {
struct DoubaoResponse {
  std::string text;
  std::string error;
};

// 共享解码器返回帧头与原始 JSON。中间文字只用于预览，收到了对结束包的确认才能上屏。
template <class Receive, class Preview>
DoubaoResponse receive_doubao_result(Receive receive, const std::atomic_bool &final_dispatched,
                                     Preview preview) {
  std::string current;
  try {
    for (;;) {
      const nlohmann::json reply = receive();
      const bool sent = final_dispatched.load();
      if (reply.is_null())
        return {{}, "豆包语音识别连接中断，未收到完整结果。"};
      if (!reply.is_object() || !reply.value("ok", false))
        break;
      const auto &value = reply.at("value");
      if (value.contains("error_code"))
        return {{}, "豆包语音识别失败（code " +
                        std::to_string(value.at("error_code").get<int>()) + "）。"};
      const bool last = value.at("last").get<bool>();
      if (last && !sent)
        break;
      const auto body = nlohmann::json::parse(value.at("payload").get_ref<const std::string &>());
      if (!valid_doubao_reply(body))
        break;
      auto text = doubao_transcript(body);
      if (!text.empty() && text != current) {
        current = std::move(text);
        preview(current);
      }
      if (last)
        return {std::move(current), {}};
    }
  } catch (const nlohmann::json::exception &) {
    return {{}, "豆包语音识别返回了无效的结果。"};
  } catch (...) {
    // 解码和预览回调均在接收线程上；异常不能逸出线程，也不向界面传递响应正文。
    return {{}, "豆包语音识别结果处理失败。"};
  }
  return {{}, "豆包语音识别返回了无效的结果。"};
}
} // namespace msime::windows
