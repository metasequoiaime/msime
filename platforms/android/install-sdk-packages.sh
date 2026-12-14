#!/usr/bin/env bash
# 安装设备验收所需的固定 SDK 包；下载或解压损坏时有限重试并清掉残片。
set -euo pipefail

android_sdk=${ANDROID_SDK_ROOT:-${ANDROID_HOME:?Set ANDROID_SDK_ROOT or ANDROID_HOME}}
api=${1:?Usage: install-sdk-packages.sh <api-level>}
case "$api" in
  28|30|35|37) ;;
  *) echo "Unsupported Android API level: $api" >&2; exit 2 ;;
esac
# Android 17 的正式系统镜像使用带小版本的 SDK 包名。
image_api=$api
[[ "$api" != 37 ]] || image_api=37.0

manager="$android_sdk/cmdline-tools/latest/bin/sdkmanager"
packages=(
  'build-tools;35.0.0'
  'platforms;android-35'
  'platforms;android-36'
  emulator
  platform-tools
  "system-images;android-${image_api};default;x86_64"
)

# 旧 runner 工具会把带小版本的 API 37 系统镜像写成 target=android-0。
if [[ "$api" == 37 ]]; then
  packages+=('cmdline-tools;22.0')
fi

ready() {
  if [[ "$api" == 37 ]]; then
    [[ -x "$android_sdk/cmdline-tools/22.0/bin/avdmanager" ]] \
      && [[ -f "$android_sdk/cmdline-tools/22.0/package.xml" ]] || return 1
  fi
  [[ -x "$android_sdk/emulator/emulator" ]] \
    && [[ -x "$android_sdk/platform-tools/adb" ]] \
    && [[ -f "$android_sdk/build-tools/35.0.0/package.xml" ]] \
    && [[ -f "$android_sdk/platforms/android-35/package.xml" ]] \
    && [[ -f "$android_sdk/platforms/android-36/package.xml" ]] \
    && [[ -f "$android_sdk/system-images/android-${image_api}/default/x86_64/package.xml" ]]
}

if ready; then exit 0; fi

for attempt in 1 2 3; do
  if [[ "$attempt" != 1 ]]; then
    # sdkmanager 可能留下损坏归档、完成标记和半截目标目录；不清掉这些状态时，
    # 下一次会复用坏文件并再次报 Error on ZipFile unknown archive。
    if [[ "$api" == 37 ]] \
      && { [[ ! -x "$android_sdk/cmdline-tools/22.0/bin/avdmanager" ]] \
        || [[ ! -f "$android_sdk/cmdline-tools/22.0/package.xml" ]]; }; then
      rm -rf "$android_sdk/cmdline-tools/22.0"
    fi
    rm -rf \
      "$android_sdk/.temp" \
      "$android_sdk/.downloadIntermediates" \
      "$android_sdk/emulator" \
      "$android_sdk/platform-tools" \
      "$android_sdk/build-tools/35.0.0" \
      "$android_sdk/platforms/android-35" \
      "$android_sdk/platforms/android-36" \
      "$android_sdk/system-images/android-${image_api}/default/x86_64"
  fi
  echo "Install Android SDK packages for API $api (attempt $attempt/3)"
  # sdkmanager 退出时 yes 会收到 SIGPIPE；只忽略 yes 的退出码，保留 sdkmanager 的结果。
  if { yes || true; } | "$manager" --install "${packages[@]}" >/dev/null; then
    if ready; then exit 0; fi
  fi
  if [[ "$attempt" != 3 ]]; then sleep 5; fi
done

echo "Android SDK packages for API $api are incomplete after three attempts" >&2
exit 1
