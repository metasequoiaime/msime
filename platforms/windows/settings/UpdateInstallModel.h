#pragma once
#include "AboutPageModel.h"
#include <cstdint>
#include <optional>
#include <string>
#include <string_view>
#include <vector>

// 「关于」页在软件里下载并安装更新的判断和文字。下载由共享层的 `msime_client_update_download` 做，核对签名和启动安装程序在 UpdateInstaller.cpp；这里不依赖 Windows 和 WinRT 头文件，方便在主机上单独测试。
namespace msime::settings {

enum class UpdateInstallPhase {
  idle,
  downloading,
  // 安装包已经下好并按 SHA256 核对过，等用户点「立即安装」。
  ready,
  // 正在核对签名、等用户回应 UAC。
  launching,
};

// 能不能在软件里下载这个更新：要有合形状的 .exe 安装包名、SHA256 和字节数；明确没有签名的构建（每日构建）不代为安装，仍由用户自己从发布页下载核对。
inline bool update_installable(std::optional<bool> is_signed, std::wstring_view installer_name,
                               std::wstring_view sha256, std::uint64_t size) {
  constexpr std::wstring_view extension = L".exe";
  const bool executable =
      installer_name.size() > extension.size() &&
      installer_name.substr(installer_name.size() - extension.size()) == extension;
  return is_signed.value_or(true) && size > 0 && executable &&
         installer_name_valid(installer_name) && installer_sha256_valid(sha256);
}

// 允许的安装包发布者：签名证书主体（DER 编码的完整 Subject，不只是 CN）的 SHA256，小写十六进制。存摘要是因为主体里有维护者的个人信息，不必写进源码。
//
// 换证书分两步：先发一版同时列出新、旧主体的程序，等用户更新到这一版，再用新证书签名；旧主体等不再有用它签的发布以后才删。续期后主体一字不差时不用改。取摘要的命令见 settings/README.md。
inline std::vector<std::wstring_view> const &update_publishers() {
  static const std::vector<std::wstring_view> publishers{
      // 仓库变量 WINDOWS_SIGNING_CERTIFICATE_THUMBPRINT 对应的 Certum 证书，0.5.0、0.6.0、0.7.0、0.8.0 用它签名。
      L"324bd2edac7e2b5127863e1eb648e9344d01e387dbd1eb20d9fa326415b118aa",
  };
  return publishers;
}

// 签名证书主体的摘要在不在允许的名单里；读不出主体（空）或不合形状时一律不在。
inline bool update_publisher_allowed(std::wstring_view subject_sha256,
                                     std::vector<std::wstring_view> const &allowed) {
  if (!installer_sha256_valid(subject_sha256))
    return false;
  for (const auto publisher : allowed)
    if (publisher == subject_sha256)
      return true;
  return false;
}

// 已下载的整数百分比；总数未知时为 0，没下完之前不显示 100。
inline int update_download_percent(std::uint64_t done, std::uint64_t total) {
  if (total == 0)
    return 0;
  if (done >= total)
    return 100;
  return static_cast<int>(static_cast<double>(done) / static_cast<double>(total) * 100.0);
}

// 共享层下载失败的错误码对应的说明；用户自己取消时没有说明。
inline std::wstring update_download_error(std::wstring_view code) {
  if (code == L"update_download_cancelled")
    return {};
  if (code == L"update_download_busy")
    return L"另一个下载还没有结束，请稍后重试。";
  if (code == L"update_download_network")
    return L"下载中断，请检查网络后重试。已下载的部分会接着下。";
  if (code == L"update_download_integrity")
    return L"下载的安装包与发布的校验值不符，已丢弃，请重试。";
  if (code == L"update_download_storage")
    return L"无法保存安装包，请确认磁盘空间足够。";
  return L"无法在软件内下载这个版本，请用下面的按钮手动下载。";
}

enum class InstallerLaunch {
  started,
  // 用户在 UAC 提示里选了「否」。
  declined,
  // 文件不见了，或者内容与下载时核对过的不同。
  changed,
  // 没有有效的 Authenticode 签名。
  untrusted,
  // 签名有效，但签名的不是我们。
  publisher,
  // 签名证书或它的上级证书已被吊销。
  revoked,
  failed,
};

// 启动安装程序的结果对应的说明；已经启动或用户自己拒绝时没有说明。
inline std::wstring update_launch_error(InstallerLaunch result) {
  switch (result) {
  case InstallerLaunch::changed:
    return L"安装包已被移走或改动，请重新下载。";
  case InstallerLaunch::untrusted:
    return L"安装包没有有效的代码签名，没有启动。请用下面的按钮手动下载并核对。";
  case InstallerLaunch::publisher:
    return L"安装包不是由水杉输入法的发布者签名的，没有启动。请用下面的按钮手动下载并核对。";
  case InstallerLaunch::revoked:
    return L"安装包的签名证书已被吊销，没有启动。请等待新版本。";
  case InstallerLaunch::failed:
    return L"无法启动安装程序，请重试或手动下载。";
  case InstallerLaunch::started:
  case InstallerLaunch::declined:
    break;
  }
  return {};
}

// 启动失败以后还能不能直接再点「立即安装」：文件变了或签名没通过核对时要重新下载。
inline UpdateInstallPhase update_phase_after_launch(InstallerLaunch result) {
  switch (result) {
  case InstallerLaunch::changed:
  case InstallerLaunch::untrusted:
  case InstallerLaunch::publisher:
  case InstallerLaunch::revoked:
    return UpdateInstallPhase::idle;
  case InstallerLaunch::started:
  case InstallerLaunch::declined:
  case InstallerLaunch::failed:
    break;
  }
  return UpdateInstallPhase::ready;
}

} // namespace msime::settings
