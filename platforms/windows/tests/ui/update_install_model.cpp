#include "../../settings/UpdateInstallModel.h"
#include <cstdio>
#include <stdexcept>
#include <string>

using namespace msime::settings;
void require_at(bool value, int line) {
  if (!value)
    throw std::runtime_error("update install model test failed at line " + std::to_string(line));
}
#define require(...) require_at((__VA_ARGS__), __LINE__)

int main() {
  try {
    const std::wstring name = L"MetasequoiaIME-Full_Setup_v9.9.9.exe";
    const std::wstring sha256(64, L'a');
    // 签名状态不知道时可以下载，装之前会实际核对；明确未签名的构建不代为安装。
    require(update_installable(std::nullopt, name, sha256, 1024));
    require(update_installable(true, name, sha256, 1024));
    require(!update_installable(false, name, sha256, 1024));
    // 缺任何一项就退回手动下载。
    require(!update_installable(std::nullopt, L"", sha256, 1024));
    require(!update_installable(std::nullopt, L"msime-linux_9.9.9_amd64.deb", sha256, 1024));
    require(!update_installable(std::nullopt, L"..\\setup.exe", sha256, 1024));
    require(!update_installable(std::nullopt, L".exe", sha256, 1024));
    require(!update_installable(std::nullopt, name, L"", 1024));
    require(!update_installable(std::nullopt, name, sha256, 0));

    require(update_download_percent(0, 0) == 0);
    require(update_download_percent(0, 1000) == 0);
    require(update_download_percent(999, 1000) == 99);
    require(update_download_percent(1000, 1000) == 100);
    require(update_download_percent(1500, 1000) == 100);

    // 自己取消不算出错；其余每种失败都有说明，认不出的错误码也不把代码露给用户。
    require(update_download_error(L"update_download_cancelled").empty());
    for (const auto code : {L"update_download_busy", L"update_download_network",
                            L"update_download_integrity", L"update_download_storage",
                            L"update_download_invalid", L"something new"}) {
      const auto message = update_download_error(code);
      require(!message.empty() && message.find(L"update_download") == std::wstring::npos);
    }

    // 发布者名单：换证书期间新、旧两个主体都认，其余一律不认；读不出主体时也不认。
    const std::wstring current(64, L'1'), next(64, L'2'), other(64, L'3');
    require(update_publisher_allowed(current, {current}));
    require(!update_publisher_allowed(next, {current}));
    require(update_publisher_allowed(current, {current, next}));
    require(update_publisher_allowed(next, {current, next}));
    require(!update_publisher_allowed(other, {current, next}));
    require(!update_publisher_allowed(current, {}));
    require(!update_publisher_allowed(L"", {L""}));
    require(!update_publisher_allowed(current.substr(1), {current}));
    // 产品里的名单不能是空的，每一项都要合形状：写错一位会让所有人收不到更新。
    require(!update_publishers().empty());
    for (const auto publisher : update_publishers())
      require(installer_sha256_valid(publisher) &&
              update_publisher_allowed(publisher, update_publishers()));
    require(!update_publisher_allowed(other, update_publishers()));

    // 拒绝 UAC 之后可以直接再点一次；文件变了或签名没通过核对要重新下载。
    require(update_launch_error(InstallerLaunch::started).empty());
    require(update_launch_error(InstallerLaunch::declined).empty());
    require(update_phase_after_launch(InstallerLaunch::declined) == UpdateInstallPhase::ready);
    require(update_phase_after_launch(InstallerLaunch::failed) == UpdateInstallPhase::ready);
    for (const auto result : {InstallerLaunch::changed, InstallerLaunch::untrusted,
                              InstallerLaunch::publisher, InstallerLaunch::revoked}) {
      require(!update_launch_error(result).empty());
      require(update_phase_after_launch(result) == UpdateInstallPhase::idle);
    }
    return 0;
  } catch (const std::exception &error) {
    std::fprintf(stderr, "%s\n", error.what());
    return 1;
  }
}
