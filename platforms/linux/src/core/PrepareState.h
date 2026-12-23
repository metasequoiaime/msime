#pragma once

#include <filesystem>
#include <sys/stat.h>
#include <system_error>
#include <unistd.h>

#include "SafePath.h"

namespace msime_linux {

// 逐组件检查状态路径，避免 mkdir 沿着中间符号链接在外部创建目录。
inline bool state_directory_path_is_safe(const std::filesystem::path &path) {
  return path.is_absolute() && msime::linux_host::storage_directory_path_is_safe(path);
}

// 安装流程在首次配置前写下的文件：匿名账号的三份，以及同一进程的崩溃采集读上报授权时写下的首份偏好和锁（#12590）。准备时保留已有偏好。
inline bool installer_account_state(const std::filesystem::path &state) {
  struct stat directory {};
  if (lstat(state.c_str(), &directory) != 0 || !S_ISDIR(directory.st_mode) ||
      directory.st_uid != geteuid() || (directory.st_mode & 0077) != 0) {
    return false;
  }
  bool found = false;
  std::error_code error;
  for (const auto &entry : std::filesystem::directory_iterator(state, error)) {
    if (error || entry.is_symlink(error) || error ||
        (entry.path().filename() != "anonymous-account.json" &&
         entry.path().filename() != "anonymous-session.json" &&
         entry.path().filename() != "account-refresh.lock" &&
         entry.path().filename() != "preferences.json" &&
         entry.path().filename() != "preferences.lock") ||
        !entry.is_regular_file(error) || error) {
      return false;
    }
    struct stat file {};
    if (lstat(entry.path().c_str(), &file) != 0 || file.st_uid != geteuid() ||
        (file.st_mode & 0077) != 0) {
      return false;
    }
    found = true;
  }
  return !error && found;
}

} // namespace msime_linux
