#pragma once

#include "LinuxEdition.h"
#include "../core/SurroundingSelection.h"

#include <cerrno>
#include <filesystem>
#include <optional>
#include <spawn.h>
#include <string>
#include <string_view>
#include <sys/wait.h>
#include <thread>
#include <vector>

extern "C" char **environ;

namespace msime::linux_host {

// 选中的文字经这个环境变量交给窗口：/proc/<pid>/environ 只有本人可读，命令行参数却出现在别的用户的进程列表里。设置了表示输入框报告了一段非空选区（超过上限时设成空值，窗口按没有选中文字打开）；没设置表示输入框没有发布可用的选区（没有 surrounding text，或光标等于锚点），窗口自己去读 PRIMARY。
inline constexpr char kAddWordTextVariable[] = "MSIME_ADD_WORD_TEXT";

// 子进程的环境：去掉继承来的同名变量，有选区时再放上这一次的文字。
inline std::vector<std::string> add_word_environment(char **inherited, const std::optional<std::string> &text) {
  std::vector<std::string> environment;
  const std::string prefix = std::string(kAddWordTextVariable) + "=";
  for (char **item = inherited; item && *item; ++item)
    if (std::string_view(*item).substr(0, prefix.size()) != prefix) environment.emplace_back(*item);
  if (text) environment.push_back(prefix + selection_argument(*text));
  return environment;
}

// 选中文字造词（#11949）：打开原生的添加词条窗口。text 为 nullopt 时窗口读桌面的 PRIMARY 选区（应用主动公开的选中文字）；绝不合成 Ctrl+C。选区文字不进命令行参数，也不写日志。
inline bool launch_add_word(std::string directory, const std::optional<std::string> &text, std::string scheme) {
  if (!std::filesystem::path(directory).is_absolute()) return false;
  std::string program = MSIME_EDITION_PACKAGE "-add-word";
  std::string state_option = "--state-root", scheme_option = "--scheme";
  std::vector<char *> arguments{program.data(), state_option.data(), directory.data()};
  if (!scheme.empty()) { arguments.push_back(scheme_option.data()); arguments.push_back(scheme.data()); }
  arguments.push_back(nullptr);
  auto environment = add_word_environment(::environ, text);
  std::vector<char *> variables;
  for (auto &variable : environment) variables.push_back(variable.data());
  variables.push_back(nullptr);
  pid_t child = 0;
  if (posix_spawnp(&child, program.c_str(), nullptr, nullptr, arguments.data(), variables.data()) != 0) return false;
  // 窗口独立运行；回收子进程，避免输入法宿主留下僵尸进程。
  std::thread([child] { while (waitpid(child, nullptr, 0) < 0 && errno == EINTR) {} }).detach();
  return true;
}

}  // namespace msime::linux_host
