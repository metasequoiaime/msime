#include "../src/core/PreparePaths.h"
#include "../src/core/PrepareState.h"

#include <cassert>
#include <filesystem>
#include <fstream>

int main() {
  const auto root = std::filesystem::temp_directory_path() / "msime-prepare-paths-test";
  std::error_code error;
  std::filesystem::remove_all(root, error);
  std::filesystem::create_directories(root / "share/msime-client/resources");

  const auto executable = root / "bin/msime-linux-prepare";
  const auto expected = std::filesystem::canonical(root / "share/msime-client/resources");
  assert(msime_linux::installed_resource_directory(executable) == expected.string());
  std::filesystem::create_directories(root / "libdata/msime-client/resources");
  const auto custom_expected =
      std::filesystem::canonical(root / "libdata/msime-client/resources");
  assert(msime_linux::installed_resource_directory(
             executable, "../libdata/msime-client/resources") ==
         custom_expected.string());
  assert(msime_linux::installed_resource_directory(executable, "/etc/passwd").empty());
  assert(msime_linux::installed_resource_directory("bin/msime-linux-prepare").empty());
  // The built-in sound packs sit beside the resource bundle and resolve the same way, only once installed.
  assert(msime_linux::installed_sound_pack_directory(executable).empty());
  std::filesystem::create_directories(root / "share/msime-client/sound-packs");
  assert(msime_linux::installed_sound_pack_directory(executable) ==
         std::filesystem::canonical(root / "share/msime-client/sound-packs").string());
  assert(msime_linux::installed_sound_pack_directory("bin/msime-linux-ibus").empty());

  const auto outside = root / "outside";
  std::filesystem::create_directories(outside);
  const auto linked = root / "linked";
  std::filesystem::create_directory_symlink(outside, linked);
  // 以 root 身份运行时（Linux 容器里就是这样），root 自己不对外开放的目录里的链接会被当成受信任的系统链接（见 `src/core/SafePath.h`）；把目录改成其他人可写，这条链接就成了任何人都可能放进去的链接。
  std::filesystem::permissions(root, std::filesystem::perms::others_write, std::filesystem::perm_options::add);
  assert(!msime_linux::state_directory_path_is_safe(linked / "new-state"));
  assert(msime_linux::state_directory_path_is_safe(root / "fresh-state"));

  // 首次配置前，注册匿名账号的进程会留下账号文件，它的崩溃采集还会写下首份偏好和锁（#12590）；这样的目录可以继续准备，混进别的文件或对他人开放就不行。
  const auto state = root / "first-run";
  const auto owner_only = [](const std::filesystem::path &path, std::filesystem::perms mode) {
    std::filesystem::permissions(path, mode, std::filesystem::perm_options::replace);
  };
  const auto file_mode = std::filesystem::perms::owner_read | std::filesystem::perms::owner_write;
  std::filesystem::create_directory(state);
  owner_only(state, std::filesystem::perms::owner_all);
  assert(!msime_linux::installer_account_state(state));
  for (const auto *name : {"anonymous-account.json", "anonymous-session.json", "account-refresh.lock",
                           "preferences.json", "preferences.lock"}) {
    std::ofstream(state / name) << "{}";
    owner_only(state / name, file_mode);
    assert(msime_linux::installer_account_state(state));
  }
  owner_only(state / "preferences.json", file_mode | std::filesystem::perms::group_read);
  assert(!msime_linux::installer_account_state(state));
  owner_only(state / "preferences.json", file_mode);
  std::ofstream(state / "clipboard-history.json") << "{}";
  owner_only(state / "clipboard-history.json", file_mode);
  assert(!msime_linux::installer_account_state(state));

  std::filesystem::remove_all(root, error);
  return 0;
}
