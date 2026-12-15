#pragma once

#include "LinuxEdition.h"
#include <chrono>
#include <cstdlib>
#include <filesystem>
#include <fstream>
#include <iterator>
#include <stdexcept>
#include <string>
#include <thread>

struct QuanpinSettingsLauncherFixture {
  std::filesystem::path root;
  std::string original_path;

  QuanpinSettingsLauncherFixture() {
    char directory[] = "/tmp/msime-quanpin-launcher-XXXXXX";
    if (!mkdtemp(directory)) throw std::runtime_error("无法创建纠错入口测试目录");
    root = directory;
    const auto launcher = root / (MSIME_EDITION_PACKAGE "-quanpin-autocorrect");
    std::ofstream(launcher) << "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$0.result\"\n";
    std::filesystem::permissions(launcher, std::filesystem::perms::owner_all);
    if (const auto *path = std::getenv("PATH")) original_path = path;
    const auto test_path = root.string() + ":" + original_path;
    setenv("PATH", test_path.c_str(), 1);
  }

  ~QuanpinSettingsLauncherFixture() {
    setenv("PATH", original_path.c_str(), 1);
    std::error_code error;
    std::filesystem::remove_all(root, error);
  }

  std::string read_arguments() const {
    std::ifstream file(root / (MSIME_EDITION_PACKAGE "-quanpin-autocorrect.result"));
    return {std::istreambuf_iterator<char>(file), std::istreambuf_iterator<char>()};
  }

  bool reached_expected_directory() const {
    const auto expected = "--state-root\n" + (root / "偏好 目录").string() + "\n";
    const auto deadline = std::chrono::steady_clock::now() + std::chrono::seconds(2);
    do {
      if (read_arguments() == expected) return true;
      std::this_thread::sleep_for(std::chrono::milliseconds(10));
    } while (std::chrono::steady_clock::now() < deadline);
    return false;
  }
};
