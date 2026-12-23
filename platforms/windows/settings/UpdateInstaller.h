#pragma once
#include "UpdateInstallModel.h"
#include <windows.h>
#include <filesystem>
#include <optional>
#include <string>
#include <string_view>
#include <vector>

namespace msime::settings {
// 一次 Authenticode 核对的结果。
struct SignatureCheck {
  // 没通过时的原因（untrusted、publisher 或 revoked），通过时为空。
  std::optional<InstallerLaunch> rejected;
  // 签名证书主体的 SHA256，与 `update_publishers` 里的写法相同；签名无效时为空。
  std::wstring subject_sha256;
  // 签名证书的吊销状态真的查到了。离线或吊销服务器连不上时为 false，这时不因此拒绝。
  bool revocation_known = false;
};

// 核对已打开的 `file`（`path` 是它的路径）的签名：证书链可信、没有被吊销，而且签名的主体在 `allowed` 里。会联网查吊销，只能在工作线程上调用。
SignatureCheck check_signature(HANDLE file, std::filesystem::path const &path,
                               std::vector<std::wstring_view> const &allowed);

// 再次核对安装包的 SHA256、Authenticode 签名和发布者（`update_publishers`），通过后启动它，由系统弹出 UAC 提示。阻塞到用户回应提示，只能在工作线程上调用。
//
// 安装包放在本用户可写的目录里，下载时核对过不代表现在还是同一个文件，所以核对和启动之间一直占着不许写、不许删的句柄。
InstallerLaunch launch_update_installer(HWND owner, std::filesystem::path const &installer,
                                        std::wstring_view sha256);
} // namespace msime::settings
