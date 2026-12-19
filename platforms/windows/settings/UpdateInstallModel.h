#pragma once
#include "AboutPageModel.h"
#include <cstdint>
#include <optional>
#include <string>
#include <string_view>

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
  return is_signed.value_or(true) && size > 0 && installer_name.ends_with(L".exe") &&
         installer_name_valid(installer_name) && installer_sha256_valid(sha256);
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
  failed,
};

// 启动安装程序的结果对应的说明；已经启动或用户自己拒绝时没有说明。
inline std::wstring update_launch_error(InstallerLaunch result) {
  switch (result) {
  case InstallerLaunch::changed:
    return L"安装包已被移走或改动，请重新下载。";
  case InstallerLaunch::untrusted:
    return L"安装包没有有效的代码签名，没有启动。请用下面的按钮手动下载并核对。";
  case InstallerLaunch::failed:
    return L"无法启动安装程序，请重试或手动下载。";
  case InstallerLaunch::started:
  case InstallerLaunch::declined:
    break;
  }
  return {};
}

// 启动失败以后还能不能直接再点「立即安装」：文件变了或签名无效时要重新下载。
inline UpdateInstallPhase update_phase_after_launch(InstallerLaunch result) {
  return result == InstallerLaunch::changed || result == InstallerLaunch::untrusted
             ? UpdateInstallPhase::idle
             : UpdateInstallPhase::ready;
}

} // namespace msime::settings
