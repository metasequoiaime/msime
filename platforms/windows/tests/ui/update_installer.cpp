#include "../../settings/UpdateInstaller.h"
#include <cstdio>
#include <fstream>
#include <iterator>
#include <stdexcept>
#include <string>

// 在真的 Windows 上核对 UpdateInstaller.cpp：用系统自带、带内嵌签名的 explorer.exe 当「签名有效但不是我们」的安装包。每条用例都应当在启动之前被拒绝。
using namespace msime::settings;
namespace {
void require_at(bool value, int line) {
  if (!value)
    throw std::runtime_error("update installer test failed at line " + std::to_string(line));
}
#define require(...) require_at((__VA_ARGS__), __LINE__)

// `CN=Microsoft Windows, O=Microsoft Corporation, L=Redmond, S=Washington, C=US` 的 DER 摘要，不经 Windows 接口单独算出，用来核对名单里的摘要算的是同一段字节。
constexpr std::wstring_view microsoft_windows =
    L"bd68f19a09e1bdede787648ed1d0fde5b77d7bece7b1f9430bcfba4d10ec058e";

struct Handle {
  explicit Handle(std::filesystem::path const &path)
      : value(CreateFileW(path.c_str(), GENERIC_READ, FILE_SHARE_READ, nullptr, OPEN_EXISTING, 0,
                          nullptr)) {
    require(value != INVALID_HANDLE_VALUE);
  }
  ~Handle() { CloseHandle(value); }
  Handle(Handle const &) = delete;
  Handle &operator=(Handle const &) = delete;
  HANDLE value;
};

SignatureCheck check(std::filesystem::path const &path,
                     std::vector<std::wstring_view> const &allowed) {
  const Handle file(path);
  return check_signature(file.value, path, allowed);
}

struct TemporaryFile {
  std::filesystem::path path =
      std::filesystem::temp_directory_path() /
      (L"msime-update-installer-" + std::to_wstring(GetCurrentProcessId()) + L".exe");
  ~TemporaryFile() {
    std::error_code ignored;
    std::filesystem::remove(path, ignored);
  }
};
} // namespace

int main() {
  try {
    wchar_t windows[MAX_PATH]{};
    require(GetWindowsDirectoryW(windows, MAX_PATH) > 0);
    const auto signed_program = std::filesystem::path(windows) / L"explorer.exe";

    // 名单里有它的主体时通过；同时列着别的主体（换证书期间）也通过。
    const std::wstring other(64, L'3');
    const auto accepted = check(signed_program, {other, microsoft_windows});
    std::printf("subject %ls, revocation %s\n", accepted.subject_sha256.c_str(),
                accepted.revocation_known ? "known" : "unknown");
    require(accepted.subject_sha256 == microsoft_windows);
    require(!accepted.rejected);

    // 签名有效但不是我们：产品的名单不认它。
    require(check(signed_program, update_publishers()).rejected == InstallerLaunch::publisher);
    require(check(signed_program, {}).rejected == InstallerLaunch::publisher);

    // 签名之后改过一个字节：主体在名单里也不行，而且不报出主体。
    TemporaryFile changed;
    {
      std::ifstream input(signed_program, std::ios::binary);
      std::string bytes{std::istreambuf_iterator<char>(input), std::istreambuf_iterator<char>()};
      require(bytes.size() > 4096);
      bytes[bytes.size() / 2] = static_cast<char>(bytes[bytes.size() / 2] ^ 1);
      std::ofstream(changed.path, std::ios::binary) << bytes;
    }
    const auto tampered = check(changed.path, {microsoft_windows});
    require(tampered.rejected == InstallerLaunch::untrusted && tampered.subject_sha256.empty());

    // 完全没有签名的程序：就是这个测试自己。
    wchar_t self[MAX_PATH]{};
    require(GetModuleFileNameW(nullptr, self, MAX_PATH) > 0);
    require(check(self, {microsoft_windows}).rejected == InstallerLaunch::untrusted);

    // 摘要不符或没给摘要、文件不存在时，轮不到核对签名。
    require(launch_update_installer(nullptr, changed.path, other) == InstallerLaunch::changed);
    require(launch_update_installer(nullptr, changed.path, L"") == InstallerLaunch::changed);
    require(launch_update_installer(nullptr, changed.path.wstring() + L".missing", other) ==
            InstallerLaunch::changed);
    return 0;
  } catch (const std::exception &error) {
    std::fprintf(stderr, "%s\n", error.what());
    return 1;
  }
}
