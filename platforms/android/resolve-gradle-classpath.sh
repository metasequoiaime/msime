#!/usr/bin/env bash
# 在真正构建之前先让 Gradle 解析一遍构建脚本的 classpath（AGP 8.13.2 及其传递依赖，大多只在 Maven Central 上），只在下载出错时整轮重来。
# 2026-11-17 起 GitHub 托管 runner 上的 Maven Central 时常回 429 Too Many Requests：同一分钟起跑的兄弟作业都能下载，只有个别 runner 被限流。Gradle 遇到 429 只重试两次（等 1、2 秒），随后在这次构建里停用整个仓库，于是 Release Android 0.8.3 的五笔版（run 44252182195）和三次 CI 设备作业都在配置阶段失败。发版作业里这一步排在解出签名密钥之前，重来不会延长密钥落盘的时间。
# 只认下载类错误（408、429、5xx、超时、连接被重置、域名解析失败）才重试；脚本写错、依赖不存在（404）或被拒（403）原样立即退出。
# 设了 MSIME_MAVEN_CENTRAL_MIRROR（只有 CI 设）时，先经 maven-central-mirror.init.gradle.kts 从这个镜像下载。每一轮都不重用刚出错的那个源：镜像出错就换 Maven Central；Central 也失败就换回镜像，因为 Central 对一台 runner 的限流会持续整个作业，在它上面重试没用，而镜像出的错是否持续不知道，隔一分钟值得再试一次。最后成功的那种设置留在 Gradle 用户目录里，之后的构建步骤照着用。见 #12154。
# 用法：bash platforms/android/resolve-gradle-classpath.sh
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/../.."
android_sdk=${ANDROID_SDK_ROOT:-${ANDROID_HOME:?Set ANDROID_SDK_ROOT or ANDROID_HOME}}
project=${MSIME_GRADLE_PROJECT_DIR:-platforms/android/gradle-app}
# 每次重来前等待的秒数，一共三次尝试。被限流的 runner 往往整个作业都恢复不了，原地久等没用（#12154）：两次短等待只接住短暂的故障，接不住就失败，让重跑换一台 runner；换下载源由下面的镜像切换负责。
delays=(30 60)
attempts=$((${#delays[@]} + 1))
# 依赖解析的失败写成「Received status code 429 from server」；wrapper 下载 Gradle 发行包失败时是 Java 的「Server returned HTTP response code: 503」或套接字异常。
transient='Received status code (408|429|5[0-9][0-9]) from server|Server returned HTTP response code: (408|429|5[0-9][0-9])|(Read|[Cc]onnect(ion)?) timed out|SocketTimeoutException|Connection reset|UnknownHostException|Temporary failure in name resolution'
repository_misses='Could not (find|resolve) [^[:space:]]+:[^[:space:]]+:[^[:space:]]+'
mirror=${MSIME_MAVEN_CENTRAL_MIRROR:-}
mirror_init="${GRADLE_USER_HOME:-$HOME/.gradle}/init.d/msime-maven-central-mirror.init.gradle.kts"
use_mirror=false
if [[ -n "$mirror" ]]; then use_mirror=true; fi
log=$(mktemp)
trap 'rm -f "$log"' EXIT
for ((attempt = 1; attempt <= attempts; attempt++)); do
  echo "Resolve the Gradle build classpath (attempt $attempt/$attempts)"
  if [[ -n "$mirror" ]]; then
    if $use_mirror; then
      mkdir -p "$(dirname "$mirror_init")"
      cp platforms/android/maven-central-mirror.init.gradle.kts "$mirror_init"
      echo "Using the Maven Central mirror $mirror"
    else
      rm -f "$mirror_init"
      echo "Using Maven Central directly"
    fi
  fi
  status=0
  # help 不产出什么，但要先配置根工程，也就要下载并加载构建脚本 classpath 上的全部插件依赖。
  ANDROID_HOME="$android_sdk" "$project/gradlew" --project-dir "$project" --console=plain help 2>&1 | tee "$log" || status=$?
  if ((status == 0)); then exit 0; fi
  transient_match=$(grep -Eom1 "$transient" "$log" || true)
  missing_count=$(grep -Eoc "$repository_misses" "$log" || true)
  # 失败的请求（Gradle 日志里带引号的地址，如 Could not GET '…'）落在镜像上。镜像只是额外加的下载源，它出的任何错（包括域名不存在、403 这类本不重试的）都换回 Maven Central 再试。镜像上没有的版本（404）Gradle 自己会退回 Central，日志里那些地址不带引号，不算在内。
  mirror_failed=false
  if $use_mirror && grep -Fq "'$mirror" "$log"; then mirror_failed=true; fi
  retry_reason=$transient_match
  if [[ -z "$retry_reason" ]] && (( missing_count >= 5 )) &&
     grep -Eq 'https://(repo\.maven\.apache\.org|dl\.google\.com)/' "$log"; then
    retry_reason="$missing_count Maven dependencies were unavailable"
  fi
  if [[ -z "$retry_reason" ]] && $mirror_failed; then
    retry_reason="requests to the Maven Central mirror failed"
  fi
  if [[ -z "$retry_reason" ]]; then
    echo "Gradle failed with status $status, and not on a download; not retrying" >&2
    exit "$status"
  fi
  if ((attempt == attempts)); then break; fi
  # Gradle 只在依赖不存在（404）时改查下一个仓库，镜像回 429、5xx 或超时会让整次构建失败，所以由这里换源：镜像出错，下一轮就不用镜像；没用镜像时失败，下一轮换回镜像；用镜像时失败的是退回 Central 的请求，下一轮仍用镜像。
  if [[ -n "$mirror" ]]; then
    if $mirror_failed; then
      use_mirror=false
    elif ! $use_mirror; then
      use_mirror=true
    fi
  fi
  delay=${delays[attempt - 1]}
  echo "Gradle could not download its build classpath: $retry_reason; retrying in ${delay}s" >&2
  sleep "$delay"
done
echo "Gradle could not download its build classpath after $attempts attempts" >&2
exit 1
