#pragma once

#include <optional>
#include <string>

namespace msime::windows {
// 用 SAPI 5 的本机声音朗读候选或背单词面板上的英文。调用线程初始化 COM，并在读完后返回，因此调用方在后台线程执行并限制同时播放的次数。`text` 是 `msime_client_read_aloud_text` 答的那段 UTF-8 英文。读出来时返回空；没有可用的声音、文字不是有效的 UTF-8 或 SAPI 出错时返回给用户看的那句话。SAPI 的声音都装在本机，不联网，见 .agents/notes/implemented/feature/2026-11-01-system-tts-read-aloud.md。
std::optional<std::wstring> speak_english(const std::string &text);
} // namespace msime::windows
