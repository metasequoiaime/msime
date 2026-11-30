#!/usr/bin/env bash
# 只决定签名路线；不读取或输出签名凭据。PUBLISH 和 RELEASE_TAG 是 scripts/release-ref.py 的结果：只有核对过版本号、提交在 origin/main 上的发版运行 PUBLISH 才为 true，RELEASE_TAG 是这次要发的 tag。发版运行有两种：推上来的 windows-v tag（ref 就是这个 tag），以及在 main 上手动触发、用 release 下拉发版（ref 是 main，tag 由发布作业在发布前打）。正式签名只认这两种，并要求要发的 tag 是 windows-v。
set -euo pipefail

require_signpath() {
  local missing=()
  [[ "${TOKEN_SET:-}" == true ]] || missing+=(secrets.SIGNPATH_TOKEN)
  [[ -n "${ORGANIZATION:-}" ]] || missing+=(vars.SIGNPATH_ORGANIZATION_ID)
  [[ -n "${PROJECT:-}" ]] || missing+=(vars.SIGNPATH_PROJECT_SLUG)
  if (( ${#missing[@]} )); then echo "::error::SignPath 签名缺少配置：${missing[*]}"; exit 1; fi
}

# 这次运行是不是一次可信的 windows-v 发版：要发的 tag 是 windows-v，并且 ref 就是这个 tag，或者是 main 上的手动发版。
trusted_release() {
  [[ "${RELEASE_TAG:-}" == windows-v* ]] || return 1
  case "${GITHUB_REF_TYPE:-}" in
    tag) [[ "${GITHUB_REF_NAME:-}" == "$RELEASE_TAG" ]] ;;
    branch) [[ "${GITHUB_REF_NAME:-}" == main ]] ;;
    *) return 1 ;;
  esac
}

signpath=false
simplysign=false
policy=''
if [[ "${TEST:-false}" == true ]]; then
  require_signpath
  signpath=true
  policy=test-signing
elif [[ "${PUBLISH:-false}" == true ]]; then
  case "${PROVIDER:-}" in
    '') echo '::notice::未设置 WINDOWS_SIGNING_PROVIDER，保留未签名发布。' ;;
    signpath)
      require_signpath
      [[ -n "${POLICY:-}" ]] || { echo '::error::缺少 vars.SIGNPATH_SIGNING_POLICY_SLUG'; exit 1; }
      if trusted_release; then
        signpath=true
        policy="$POLICY"
      fi ;;
    simplysign)
      trusted_release || { echo '::error::SimplySign 发布只允许 main 上的 windows-v tag，或在 main 上手动发版'; exit 1; }
      [[ "${GITHUB_REPOSITORY:-}" == metasequoiaime/msime ]] || { echo '::error::SimplySign runner 仅服务本仓库'; exit 1; }
      [[ "${SSIGN_SHA256:-}" =~ ^[[:xdigit:]]{64}$ ]] || { echo '::error::缺少有效的 WINDOWS_SSIGN_SHA256'; exit 1; }
      [[ "${CERTIFICATE_THUMBPRINT:-}" =~ ^[[:xdigit:]]{40}$ ]] || { echo '::error::缺少有效的 WINDOWS_SIGNING_CERTIFICATE_THUMBPRINT'; exit 1; }
      simplysign=true ;;
    *) echo '::error::未知的 WINDOWS_SIGNING_PROVIDER'; exit 1 ;;
  esac
fi
printf 'signpath=%s\nsimplysign=%s\npolicy=%s\n' "$signpath" "$simplysign" "$policy" >> "$GITHUB_OUTPUT"
