#pragma once
#include "UpdateInstallModel.h"
#include <windows.h>
#include <filesystem>
#include <string_view>

namespace msime::settings {
// 再次核对安装包的 SHA256 和 Authenticode 签名，通过后启动它，由系统弹出 UAC 提示。阻塞到用户回应提示，只能在工作线程上调用。
//
// 安装包放在本用户可写的目录里，下载时核对过不代表现在还是同一个文件，所以核对和启动之间一直占着不许写、不许删的句柄。
InstallerLaunch launch_update_installer(HWND owner, std::filesystem::path const &installer,
                                        std::wstring_view sha256);
} // namespace msime::settings
