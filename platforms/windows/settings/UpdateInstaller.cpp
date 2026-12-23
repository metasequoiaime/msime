#include "UpdateInstaller.h"

#include <wincrypt.h>
#include <wintrust.h>

#include <softpub.h>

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

std::wstring hex(std::array<BYTE, 32> const &digest) {
  constexpr wchar_t digits[] = L"0123456789abcdef";
  std::wstring text;
  text.reserve(digest.size() * 2);
  for (const BYTE byte : digest) {
    text.push_back(digits[byte >> 4]);
    text.push_back(digits[byte & 15]);
  }
  return text;
}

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
  return ok ? hex(digest) : std::wstring{};
}

// 一段内存的 SHA256，小写十六进制；算不出时为空。
std::wstring bytes_sha256(BYTE const *data, DWORD size) {
  std::array<BYTE, 32> digest{};
  if (BCryptHash(BCRYPT_SHA256_ALG_HANDLE, nullptr, 0, const_cast<BYTE *>(data), size,
                 digest.data(), static_cast<ULONG>(digest.size())) < 0)
    return {};
  return hex(digest);
}

// `WinVerifyTrust` 的一次核对。状态数据里有它验过的证书链，读完才能释放，所以由析构函数释放。
class TrustCheck {
public:
  TrustCheck(HANDLE file, std::filesystem::path const &path, DWORD flags) {
    info_.cbStruct = sizeof(info_);
    info_.pcwszFilePath = path.c_str();
    info_.hFile = file;
    data_.cbStruct = sizeof(data_);
    data_.dwUIChoice = WTD_UI_NONE;
    data_.fdwRevocationChecks = WTD_REVOKE_NONE;
    data_.dwUnionChoice = WTD_CHOICE_FILE;
    data_.pFile = &info_;
    data_.dwStateAction = WTD_STATEACTION_VERIFY;
    data_.dwProvFlags = flags;
    status_ = SetFilePointerEx(file, LARGE_INTEGER{}, nullptr, FILE_BEGIN)
                  ? WinVerifyTrust(no_window(), &policy_, &data_)
                  : TRUST_E_FAIL;
  }
  ~TrustCheck() {
    data_.dwStateAction = WTD_STATEACTION_CLOSE;
    WinVerifyTrust(no_window(), &policy_, &data_);
  }
  TrustCheck(TrustCheck const &) = delete;
  TrustCheck &operator=(TrustCheck const &) = delete;

  LONG status() const { return status_; }

  // 被验过的那个签名的证书（链上第一张）；没有时为空。
  CRYPT_PROVIDER_CERT const *signer() const {
    auto *provider = WTHelperProvDataFromStateData(data_.hWVTStateData);
    auto *signer = provider ? WTHelperGetProvSignerFromChain(provider, 0, FALSE, 0) : nullptr;
    auto *certificate = signer ? WTHelperGetProvCertFromChain(signer, 0) : nullptr;
    return certificate && certificate->pCert ? certificate : nullptr;
  }

private:
  static HWND no_window() { return static_cast<HWND>(INVALID_HANDLE_VALUE); }

  GUID policy_ = WINTRUST_ACTION_GENERIC_VERIFY_V2;
  WINTRUST_FILE_INFO info_{};
  WINTRUST_DATA data_{};
  LONG status_ = TRUST_E_FAIL;
};

// 证书主体只从 `WinVerifyTrust` 验过的状态里取，不另外解析文件：文件可以带好几个签名，另外解析可能读到没有验过的那一个。
SignatureCheck check_publisher(TrustCheck const &trust,
                               std::vector<std::wstring_view> const &allowed) {
  SignatureCheck result;
  const auto *signer = trust.signer();
  if (trust.status() != ERROR_SUCCESS || !signer) {
    result.rejected = InstallerLaunch::untrusted;
    return result;
  }
  const auto &subject = signer->pCert->pCertInfo->Subject;
  result.subject_sha256 = bytes_sha256(subject.pbData, subject.cbData);
  if (!update_publisher_allowed(result.subject_sha256, allowed))
    result.rejected = InstallerLaunch::publisher;
  const auto *element = signer->pChainElement;
  result.revocation_known = element && element->pRevocationInfo &&
                            element->pRevocationInfo->dwRevocationResult == ERROR_SUCCESS;
  return result;
}

} // namespace

SignatureCheck check_signature(HANDLE file, std::filesystem::path const &path,
                               std::vector<std::wstring_view> const &allowed) {
  {
    const TrustCheck online(file, path, WTD_REVOCATION_CHECK_CHAIN_EXCLUDE_ROOT);
    switch (online.status()) {
    case CERT_E_REVOKED:
    case CRYPT_E_REVOKED: {
      SignatureCheck result;
      result.rejected = InstallerLaunch::revoked;
      return result;
    }
    case CERT_E_REVOCATION_FAILURE:
    case CRYPT_E_REVOCATION_OFFLINE:
    case CRYPT_E_NO_REVOCATION_CHECK:
      break;
    default:
      return check_publisher(online, allowed);
    }
  }
  // 只是查不到吊销状态：离线或吊销服务器连不上时不拦住安装，但其余核对要在不查吊销的条件下完整地再过一遍。
  const TrustCheck offline(file, path, WTD_REVOCATION_CHECK_NONE | WTD_CACHE_ONLY_URL_RETRIEVAL);
  return check_publisher(offline, allowed);
}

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
  if (const auto check = check_signature(file.get(), installer, update_publishers()); check.rejected)
    return *check.rejected;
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
