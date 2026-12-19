#include "UpdateInstaller.h"

#include <softpub.h>
#include <wintrust.h>

#include <bcrypt.h>
#include <shellapi.h>

#include <array>
#include <string>
#include <vector>

namespace msime::settings {
namespace {

class File {
public:
  explicit File(HANDLE handle) : handle_(handle) {}
  ~File() {
    if (valid())
      CloseHandle(handle_);
  }
  File(File const &) = delete;
  File &operator=(File const &) = delete;
  bool valid() const { return handle_ != INVALID_HANDLE_VALUE; }
  HANDLE get() const { return handle_; }

private:
  HANDLE handle_;
};

// 整个文件的 SHA256，小写十六进制；读不完或算不出时为空。
std::wstring file_sha256(HANDLE file) {
  BCRYPT_HASH_HANDLE hash = nullptr;
  if (BCryptCreateHash(BCRYPT_SHA256_ALG_HANDLE, &hash, nullptr, 0, nullptr, 0, 0) < 0)
    return {};
  std::vector<BYTE> buffer(1 << 20);
  bool ok = true;
  for (;;) {
    DWORD read = 0;
    if (!ReadFile(file, buffer.data(), static_cast<DWORD>(buffer.size()), &read, nullptr)) {
      ok = false;
      break;
    }
    if (read == 0)
      break;
    if (BCryptHashData(hash, buffer.data(), read, 0) < 0) {
      ok = false;
      break;
    }
  }
  std::array<BYTE, 32> digest{};
  ok = ok && BCryptFinishHash(hash, digest.data(), static_cast<ULONG>(digest.size()), 0) >= 0;
  BCryptDestroyHash(hash);
  if (!ok)
    return {};
  constexpr wchar_t digits[] = L"0123456789abcdef";
  std::wstring text;
  text.reserve(digest.size() * 2);
  for (const BYTE byte : digest) {
    text.push_back(digits[byte >> 4]);
    text.push_back(digits[byte & 15]);
  }
  return text;
}

// Authenticode 签名有效且证书链可信。不联网查吊销：离线或吊销服务器连不上时不该拦住安装，内容已经由 SHA256 固定。
bool signature_valid(HANDLE file, std::filesystem::path const &path) {
  if (!SetFilePointerEx(file, LARGE_INTEGER{}, nullptr, FILE_BEGIN))
    return false;
  WINTRUST_FILE_INFO info{};
  info.cbStruct = sizeof(info);
  info.pcwszFilePath = path.c_str();
  info.hFile = file;
  WINTRUST_DATA data{};
  data.cbStruct = sizeof(data);
  data.dwUIChoice = WTD_UI_NONE;
  data.fdwRevocationChecks = WTD_REVOKE_NONE;
  data.dwUnionChoice = WTD_CHOICE_FILE;
  data.pFile = &info;
  data.dwStateAction = WTD_STATEACTION_VERIFY;
  data.dwProvFlags = WTD_REVOCATION_CHECK_NONE | WTD_CACHE_ONLY_URL_RETRIEVAL;
  GUID policy = WINTRUST_ACTION_GENERIC_VERIFY_V2;
  const auto window = static_cast<HWND>(INVALID_HANDLE_VALUE);
  const LONG status = WinVerifyTrust(window, &policy, &data);
  data.dwStateAction = WTD_STATEACTION_CLOSE;
  WinVerifyTrust(window, &policy, &data);
  return status == ERROR_SUCCESS;
}

} // namespace

InstallerLaunch launch_update_installer(HWND owner, std::filesystem::path const &installer,
                                        std::wstring_view sha256) {
  // 只共享读：从核对到安装程序启动，别的程序不能改写、替换或删除这个文件。
  const File file(CreateFileW(installer.c_str(), GENERIC_READ, FILE_SHARE_READ, nullptr,
                              OPEN_EXISTING,
                              FILE_FLAG_OPEN_REPARSE_POINT | FILE_FLAG_SEQUENTIAL_SCAN, nullptr));
  if (!file.valid())
    return InstallerLaunch::changed;
  BY_HANDLE_FILE_INFORMATION attributes{};
  if (!GetFileInformationByHandle(file.get(), &attributes) ||
      (attributes.dwFileAttributes & (FILE_ATTRIBUTE_DIRECTORY | FILE_ATTRIBUTE_REPARSE_POINT)))
    return InstallerLaunch::changed;
  if (sha256.empty() || file_sha256(file.get()) != sha256)
    return InstallerLaunch::changed;
  if (!signature_valid(file.get(), installer))
    return InstallerLaunch::untrusted;
  SHELLEXECUTEINFOW execute{};
  execute.cbSize = sizeof(execute);
  execute.fMask = SEE_MASK_NOASYNC | SEE_MASK_FLAG_NO_UI;
  execute.hwnd = owner;
  execute.lpFile = installer.c_str();
  execute.nShow = SW_SHOWNORMAL;
  if (ShellExecuteExW(&execute))
    return InstallerLaunch::started;
  return GetLastError() == ERROR_CANCELLED ? InstallerLaunch::declined : InstallerLaunch::failed;
}

} // namespace msime::settings
