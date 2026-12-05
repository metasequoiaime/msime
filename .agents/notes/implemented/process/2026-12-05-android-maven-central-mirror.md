# Agent Note: CI 的 Gradle 依赖改从 Maven Central 镜像下载，出错时换源

Status: implemented

## Problem

[Gradle 依赖下载重试](2026-11-18-android-gradle-download-retry.md)加上 11-19、11-20 的两次补充之后，`resolve-gradle-classpath.sh` 对下载类错误最多重来六次，中间等 60、120、240、480、600 秒。它没有解决问题：Maven Central 按出口 IP 限流时，被限的那台 runner 在整个作业期间都恢复不了。

11-20 到 12-04，Native Platform CI 和 nightly 里共有 324 次「Resolve the Gradle build classpath」（按 jobs API 的步骤起止时间统计）：

| 结果 | 次数 |
|---|---|
| 第一次就成功 | 298 |
| 短重试后成功（126 秒，run `45533220594`） | 1 |
| 靠长等待救回（超过 10 分钟后成功） | 0 |
| 失败 | 22，19 次约 40 分钟、3 次约 25 分钟 |
| 取消 | 3 |

失败的 22 次里，`android-device` 10 次、`android-device-pr` 5 次、nightly 的发版版本 7 次（16 次 nightly 里 7 次因此变红，见 #12000）。读过的五份日志（nightly #59、#61、#62、#63 和 main 的 run `47461538754`）一模一样：六轮全是 `repo.maven.apache.org` 回 `429`，每轮 Gradle 都停用仓库，同一次运行里其他作业的 classpath 都正常下载。

两件事让「在原地多等」不可能奏效：

- 限流落在 runner 上，等待期间不会解除；长等待每次空耗约 40 分钟。
- Gradle 只在依赖不存在（404）时改查下一个仓库。遇到 429、5xx 或超时，它在退避用完后停用这个仓库，整次构建失败，不会自己换源。

## Decision

只改 CI，本地构建不变，见 #12154。

**镜像排在 Maven Central 前面。** `release-android.yml` 的 `release` 作业和 `android-device.yml` 的 `device` 作业在作业级 `env` 里设

```
MSIME_MAVEN_CENTRAL_MIRROR: https://maven-central.storage-download.googleapis.com/maven2/
```

即 Google 运营的 Maven Central 镜像。`platforms/android/maven-central-mirror.init.gradle.kts` 是一个 Gradle init 脚本：变量非空时，它在 `settingsEvaluated` 里把 `pluginManagement` 和 `dependencyResolutionManagement` 两处的仓库排成 `google()`、镜像、`mavenCentral()`。镜像上没有的版本（404，比如刚发布还没同步）照常退回 Maven Central。变量为空时这个脚本什么都不做。

**换源由预取脚本负责。** 设了变量时，`resolve-gradle-classpath.sh` 每轮开始前把 init 脚本装进 Gradle 用户目录的 `init.d/msime-maven-central-mirror.init.gradle.kts`，或者拿掉它：

- 第一轮用镜像。
- 某轮失败、且日志里失败请求的地址（`Could not GET '…'` 这类带引号的 URL）指向镜像，下一轮拿掉 init 脚本，只走 Maven Central。不论是什么错误：镜像是额外加的源，域名不存在、403 这类对 Maven Central 不重试的错误，出在镜像上也换源再试。镜像 404 时 Gradle 自己退回 Central，日志里列出的搜索地址不带引号，不算镜像出错。
- 某轮没用镜像也失败，下一轮换回镜像。Central 对一台 runner 的限流会持续整个作业，在它上面重试没用；镜像出的错是否持续不知道，隔一分钟值得再试一次。两个源之间，每一轮都不重用刚出错的那个。
- 用镜像时失败的请求落在 Maven Central（镜像 404 后退回 Central 时被限流），镜像本身没出错，下一轮继续用镜像。

最后一轮的设置留在 Gradle 用户目录里，同一作业之后的 `build-apk.sh` 照着用。预取成功说明当时那个源可用，构建步骤也就走它。

**重试缩短为三轮。** 两次等待改为 30、60 秒。最坏情况下每轮还有 Gradle 自己的退避（`GRADLE_OPTS` 不变，每个文件约 155 秒），整步约 9 分钟就失败，不再是 40 分钟。接不住的限流交给重跑：重跑会换一台 runner，比原地等有用。

判定哪些错误算下载类、批量缺依赖的规则（#11680）、403 和单个 404 立即失败，都不变。

## Alternatives considered

- **把镜像写进 `settings.gradle.kts`**：本地和 CI 一样，改动最小，本地开发者也躲开 Maven Central 的限流。但本地网络未必连得上 `storage.googleapis.com` 这组地址（三个镜像主机和它解析到同一组 Google 前端地址）；连不上时 Gradle 报连接超时，而超时不会退回下一个仓库，本地构建就从「能用」变成「卡住再失败」。本地没有出过这种限流，所以只在 CI 上设。
- **只排镜像、不在脚本里换源**：一个环境变量加一个 init 脚本就够了。但这样镜像成了新的单点：镜像本身回 5xx、429 或超时时，Gradle 不会退回 Maven Central，作业照样失败，还多了一个出错来源。换源让两个源互为后备。
- **欧洲或亚洲的区域镜像**（`maven-central-eu`、`maven-central-asia`）：区域只决定存储桶在哪，影响的是边缘缓存未命中时回源的距离；三个主机都解析到同一组 Google 前端，GitHub 托管 runner 多在美国的 Azure 区域。用缺省主机。
- **保留六轮长等待、只加镜像**：多一层保险。但上表里长等待一次都没救回，而它让每次失败多占用 runner 约 30 分钟，作业红得也更晚。
- **同一次运行里先由一个不碰密钥的作业解析一次依赖，再把 Gradle 用户目录作为 artifact 交给各版本和设备作业**：不多信任任何来源；但六到八台 runner 只是变成一台，被限流的仍可能正是那一台，还多一个作业和关键路径上几分钟的等待。镜像加换源之后若仍有失败，再考虑。
- **跨运行的 Gradle 缓存**：设备作业不持有密钥，可以用；发版作业要先有依赖校验才行，理由见[旧笔记](2026-11-18-android-gradle-download-retry.md)。有了镜像，它主要带来提速，不在这次改动里。

## Consequences

- **收益**：被 Maven Central 限流的 runner 改从镜像下载，同一作业里镜像出错还能换回 Central。失败时约 9 分钟就结束，重跑能更早开始。本地在空的 Gradle 用户目录下验证过：开着镜像跑 `help`，构建脚本 classpath 的 224 个文件全部来自镜像、0 个来自 Maven Central（另有 101 个来自 `dl.google.com`）；接着跑 `compileFullReleaseJavaWithJavac`，app 的 42 个 Maven Central 依赖也全部来自镜像。
- **代价**：持有发版签名密钥的作业多信任一个构建输入的来源。它和 `google()` 用的 `dl.google.com` 同属 Google，但本仓库没有依赖校验，Gradle 接受它返回的任何内容，信任模型与通过 TLS 直连 Maven Central 相同。12-04 抽查，失败日志里的依赖（kotlin-stdlib 2.3.20、guava 33.3.1-jre、grpc-core 1.69.1、asm 9.8、tensorflow-lite-metadata 0.2.0）镜像与 Central 的 SHA-1 一致，`maven-metadata.xml` 同步。
- **已知上限**：镜像自己的限流和可用性没有公开说明。构建步骤（`build-apk.sh`）里在预取之后才下载的依赖没有换源，只有 Gradle 自己的退避；它们大多来自 `google()`，Maven Central 上的部分走镜像。换源靠日志里的 URL 判断，Gradle 改了错误输出的写法就会认不出失败的是镜像，表现为下一轮仍用镜像。
- **相关**：[Gradle 依赖下载重试](2026-11-18-android-gradle-download-retry.md)的 `GRADLE_OPTS`、预取步骤和错误分类照旧；其中 2026-11-20 的六轮等待由本篇取代。

## Verification

- `scripts/test-android-resolve-gradle-classpath.py` 用合成的 `gradlew` 和 `sleep` 覆盖：没设镜像时从不装 init 脚本；镜像先用、成功后保留；镜像回 429、403 或域名不存在时下一轮换回 Maven Central；换回后遇到非下载错误照常立即失败；Central 也失败时第三轮换回镜像；失败的是镜像之后的 Central 时继续用镜像；一直失败时三轮后放弃（等 30、60 秒）。
- init 脚本的效果：在空的 Gradle 用户目录里装上它，设好变量，跑 `gradlew --info help`，看打印的仓库顺序和 `Downloading https://<主机>/` 的计数。
- 换源的端到端效果：把变量设成不存在的 `https://mirror.invalid/maven2/`，用空的 Gradle 用户目录跑 `resolve-gradle-classpath.sh`。第一轮 Gradle 只打印 `> mirror.invalid: Name or service not known` 并失败，脚本等 30 秒后拿掉 init 脚本，第二轮直接从 Maven Central 下载成功，约 50 秒。
