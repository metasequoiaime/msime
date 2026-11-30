# WP0-F：Android `:core` 绑定服务的内存与存活（模拟器）

设计 1.2 节让 Android 的 Go core 跑在单独的 `:core` 进程里：`:ime` 在 `onCreate` 用 `BIND_AUTO_CREATE` 绑定它，`:core` 继承输入法的优先级；退路是把 Go 的 c-shared 直接加载进 `:ime`（第 10 节问题 7，用户决定「默认 `:core`，以 WP0-F 实测为准」）。本测量回答：`:core` 和 `:ime` 的 PSS（空闲与打字 10 分钟后），键盘收起的一小时里 `:core` 被杀几次，`:core` 死后多久重新应答，`:ime` 的被杀次数相对产品输入法有没有变化，以及同样这些数字在「Go 进 `:ime`」变体上是多少。

**用户没有指定低端真机，所有数字都来自本机的 Android 模拟器（macOS 上的 arm64 虚拟机）：`msime-client-test-api28`（Android 9，2 GB，作低端机的替身）和 `msime-api35`（Android 15，2.5 GB，带 zram）。被杀次数取决于人为施加的内存压力和模拟器的 lmkd 配置，只能比较同一台模拟器上的三种配置，不代表真机的回收频率；在指定真机之前这部分是暂定结果。**

## 结论

| 问题 | API 28 模拟器 | API 35 模拟器 |
|---|---|---|
| `:core` 的 PSS（空闲 / 打字后 / 一小时压力后） | 25.8 / 22.6 / 30.2 MB | 25.1 / 29.1 / 20.4 MB（压力后另有 11.8 MB 在 zram，SwapPss） |
| 同一个 spike 键盘的 `:ime` PSS，Go 在 `:core` 时（空闲 / 打字后） | 51.9 / 103.4 MB | 67.8 / 130.4 MB |
| 同一个 spike 键盘的 `:ime` PSS，Go 在 `:ime` 里（空闲 / 打字后） | 61.6 / 109.8 MB | 74.6 / 139.3 MB |
| Go 进 `:ime` 的增量（与上一行之差） | +9.7 / +6.4 MB | +6.8 / +8.9 MB |
| 产品输入法 0.7.4 的 `:ime` PSS（空闲 / 打字后），基线 | 129.4 / 195.4 MB | 128.5 / 241.4 MB |
| `:core` 方案相对产品 `:ime` 的增量 | 空闲 +20 %，打字后 +12 % | 空闲 +20 %，打字后 +12 % |
| `:core` 与 `:ime` 的 oom_score_adj | 键盘显示时都是 100，收起时都是 200 | 同左 |
| 键盘收起一小时、轮换内存压力下的死亡次数：`:core` / `:ime`（`:core` 变体） | 11 / 11，每次 `:core` 死亡 8.5 s 内 `:ime` 也死了（8 次在 1 s 内） | 17 / 17，16 次 6.2 s 内两者都死（13 次在 1 s 内），1 次 `:ime` 晚 10.6 s |
| 同条件 `:ime` 死亡次数：Go 在 `:ime` 里 / 产品输入法 | 11 / 13 | 16 / 12 |
| `:core` 被 SIGKILL 后到首次重新应答（等系统重启服务） | 1132–1664 ms（5 次） | 1102–3235 ms（5 次） |
| 同上，但 `:ime` 断开时立即 unbind 再 bind | 118–323 ms（5 次） | 913–10142 ms（5 次），没有改善 |

推荐：**保留 `:core`（设计默认方案）**，理由和代价都来自上表：

1. 代价是一个多出来的 ART 进程。`:core` 在两台模拟器上是 20–30 MB PSS，其中 Go 自己只占小部分：API 28 打字后的 App Summary 里 Java Heap 6.2 MB、System 8.0 MB、Code 3.2 MB 是任何 zygote 派生进程都有的，Go 堆和引擎（Private Other + Native Heap）合计 5.1 MB（API 28）和 6.7 MB（API 35）。把 Go 直接放进 `:ime` 只多 6.4–9.7 MB，所以 `:core` 方案比 in-`:ime` 方案总共多花 16–20 MB（API 28 idle 16.1、typed 16.2；API 35 idle 18.3、typed 20.2），约为产品 `:ime` 今天 PSS 的 8–14 %。迁移后 `:ime` 不再加载 `libmsime_host_api.so`（APK 里 37.5 MB；产品 `:ime` 打字后 Code 一项 44–48 MB，构成没有逐映射核对），我推测省下的会大于 `:core` 的开销，但迁移后 `:ime` 的实际 PSS 要到 P4 才能测（not checked）。
2. 存活上没有看到代价。`:core` 的 oom_score_adj 始终与 `:ime` 相同（显示 100、收起 200），lmkd 在同一档里按大小挑进程；两台模拟器 28 次 `:core` 死亡里 21 次与 `:ime` 的死亡相隔不到 1 s，其余 7 次相隔 1.2–10.6 s，都在同一个压力循环里；`:ime` 先死时 `:core` 降为 cached（adj 900/905）随后被杀。按 5 秒采样，「`:ime` 在、`:core` 不在」在 API 35 上 676 个采样里出现 4 个（约 20 s），API 28 上 0 个。`:ime` 的死亡次数在 `:core` 变体和 in-`:ime` 变体之间没有可分辨的差别（11 对 11，17 对 16）；和产品比，API 28 少 2 次、API 35 多 5 次，方向不一致，这一项按暂定处理。
3. in-`:ime` 方案省下的内存换不来设计需要的东西：Go panic 会带走键盘进程；`:ime` 只在 msime 是当前输入法时才被系统绑定，设置 app、主进程的 JobService 拿不到一个总在的 Go 进程（设置要退回 EngineProxy，备选方案已说明其代价）；今天 `:ime` 与设置之间的多进程写入也无法收拢成一个所有者（1.2 节）。
4. 重连：`:core` 被单独杀掉时，`:ime` 等系统重启服务约 1.1–1.7 s 后重新拿到应答，主要是 ActivityManager 的 1 s 重启延迟；同一分钟内连续死亡时延迟按 4 倍递增（试跑测得 1、4、16、64 s，见下文）。API 28 上 `:ime` 在 `onServiceDisconnected` 里 unbind 再 bind 能把它降到 118–323 ms，API 35 上没有可见的收益（913–10142 ms，见「重连」），所以产品 `CoreClient` 可以在断开时重绑，但不能指望它在新系统上缩短等待；断开期间键盘照常可用（按键路径只经 E，不经 `:core`），这段时间的事件按设计写 `files/core-spool/`（spike 没有实现 spool，not checked）。
5. 内存压力下，API 35 给崩溃服务排的重启延迟是 30 s、99.5 s、108.6 s，`:ime` 自己也被排到 30 s 和 134 s；这是系统对所有「为连接而重启」的服务的处理，产品输入法同样受影响，不是 `:core` 带来的。

## 工作包里的 spike

`platforms/android/spikes/core-service/` 是一个独立的 Gradle 工程，`platforms/android/gradle-app/settings.gradle.kts` 不包含它，产品构建不受影响。

- `go/`：`libmsime_core.so`，`GOOS=android GOARCH=arm64 CGO_ENABLED=1 -buildmode=c-shared -tags msime_engine_static`，NDK clang 链接，`DT_NEEDED libmsime_engine.so`，即 WP0-E 的 engine-go cgo 变体（`crates/engine-capi/go/load_cgo.go`）。它直接导出两个 JNI 函数（请求和应答都是 UTF-8 JSON 字节数组，不经 modified UTF-8）：`nativeStart` 打开引擎、`PrepareRuntimeFor(quanpin)`，给了 socket 名时在抽象 Unix socket 上监听，每个连接先用 `SO_PEERCRED` 核对 uid（设计 3.5 节）；`nativeCall` 供进程内调用。一次 ping 做一次引擎调用：`UserDictList(paths, 0, 20)`，会打开代次里的用户库；应答里带 `runtime.MemStats` 的 `Sys`、`HeapInuse`，用来把 PSS 归到 Go 上。
- `native/ime_jni.c`：`libspike_ime.so`，按键路径的 C JNI shim，直接调 `libmsime_engine.so` 的 `msime_engine_*`（相当于设计里的 `msime_engine_jni.c`），两个变体的打字都走它，Go 不在按键路径上。同一个库里还有 `HogActivity` 用的 `nativeFill`。
- `CoreImeService`（`:ime`）在 `onCreate` 里 `bindService(CoreService, BIND_AUTO_CREATE)`，在单独的线程上用 `LocalSocket`（ABSTRACT）连 `:core`，连接时、每次键盘显示时、每次上屏时 ping 一次；`onServiceDisconnected` 记时间，重新应答后记 `disconnect_to_first_reply_ms`。`files/rebind-on-disconnect` 存在时改为断开即 unbind 再 bind。
- `CoreService`（`:core`）在 `onCreate` 的后台线程里 `System.loadLibrary("msime_core")` 和 `nativeStart`，`onBind` 交回一个空 `Binder`。
- `InProcessImeService`（`:ime`）在 `:ime` 里加载同一个 `libmsime_core.so`，ping 是进程内 JNI 调用。两个 IME 共用 `SpikeImeBase`：一个用 `Button` 拼的 QWERTY 键盘，全拼经 `ImeEngine`，空格选首选。
- `EditorActivity`（主进程）是打字目标，产品输入法的测量也用它。`HogActivity`（`:hog`）制造内存压力，见下文。
- `scripts/`：`build-engine.sh`（在 Studio 上经 rbuild 编 `libmsime_engine.so`）、`build-native.sh`（本机编 Go 和 C）、`build-apk.sh`（用产品的 Gradle wrapper，`-p` 指向本工程）、`device.sh`（设备步骤）、`measure.sh`（一台模拟器上的全流程）、`watch.sh`（记录模拟器上有没有别人的活动）、`summarize.py`（从原始文件出表）、`product-keys-1080x2400.json`（产品键盘的键位）。
- `results/api28`、`results/api35`：全部原始输出，`dumpsys meminfo` 原文在 `<配置>/{idle,typed,after-hidden}.txt`。

## 构建

```sh
# Studio（本机盘不足 50 GB），run 20261115-214404，exit 0，0m43s
rbuild --bg bash platforms/android/spikes/core-service/scripts/build-engine.sh
# 实际执行：cargo build -p msime-engine-capi --release --lib --locked --target aarch64-linux-android
#   CARGO_TARGET_AARCH64_LINUX_ANDROID_RUSTFLAGS="-C link-arg=-Wl,-z,max-page-size=16384 -C link-arg=-Wl,--build-id=sha1 -C link-arg=-Wl,--pack-dyn-relocs=relr -C link-arg=-Wl,--use-android-relr-tags -C link-arg=-Wl,-soname,libmsime_engine.so"
#   （与 platforms/android/build-native.sh 给 host-api 的链接参数相同，加 soname）
rbuild --pull target/wp0f/out -- true
# 本机
bash platforms/android/spikes/core-service/scripts/build-native.sh target/wp0f/engine
bash platforms/android/spikes/core-service/scripts/build-apk.sh
```

`build-native.sh` 的输出（三个库的 LOAD 段都是 16 KB 对齐）：

```
libmsime_core.so 3935064 bytes
  LOAD 0x000000 ... R   0x4000 / R E 0x4000 / RW 0x4000 / RW 0x4000
  NEEDED libmsime_engine.so, liblog.so, libdl.so, libc.so; SONAME libmsime_core.so
libmsime_engine.so 13999400 bytes
  LOAD ... 0x4000 x4; NEEDED libdl.so, libm.so, libc.so; SONAME libmsime_engine.so
libspike_ime.so 10704 bytes
  LOAD ... 0x4000 x4; NEEDED libmsime_engine.so, libdl.so, libc.so; SONAME libspike_ime.so
```

SHA-256：`libmsime_engine.so` 09fd754e…d8980（engine-capi 0.1.2，ABI 1.1，HEAD b0797328），`libmsime_core.so` 15720e9c…19a685，`libspike_ime.so` 694c16bb…cdf1b。APK 8.0 MB（`useLegacyPackaging = true`，库解压到 `nativeLibraryDir`：engine-go 的静态变体要求 `Open` 的路径是一个存在的文件，传的是 `libmsime_core.so` 自己的路径）。Gradle 9.5.1、AGP 8.13.2（与产品相同），第一次构建从 Google Maven 下载了 AGP 到 `~/.gradle`（111 MB）。

## 环境

- 本机：Apple M4 Pro，macOS 27.2（26B123），48 GB；Go 1.26.0（`GOTOOLCHAIN=go1.26.0`）；NDK 28.2.13676358；Android Emulator 37.2.13.0；构建工具 37.0.0。
- 模拟器都以 `-no-snapshot-load -no-snapshot-save -read-only -no-window -no-audio -no-boot-anim` 冷启动，数据分区是临时的，测完 `adb -s <serial> uninstall app.msime.spike.coreservice` 后 `emu kill`。
  - API 28：AVD `msime-client-test-api28`，`Android/sdk_phone_arm64/generic_arm64:9/PSR1.210301.009.B6/9767327:userdebug/test-keys`，MemTotal 1982896 kB，无 swap，`dalvik.vm.heapgrowthlimit` 48m。最终数据来自端口 5596 的实例（见「插曲」）。
  - API 35：AVD `msime-api35`，`google/sdk_gphone64_arm64/emu64a:15/AE3A.240806.043/12960925:userdebug/dev-keys`，MemTotal 2531992 kB，zram 1898988 kB，`sys.lmk.minfree_levels` 18432:0,23040:100,27648:200,32256:250,55296:900,80640:950，端口 5592。
  - 两台都是 1080x2400，`adb root` 后测量（读别的 uid 的 `/proc/<pid>/oom_score_adj`、`kill -9`）。
- 产品输入法：`app.msime.android` 0.7.4（versionCode 7004），APK SHA-256 4c215338b9d00240af5a308c2c82a28dda92f07c06f4108f64e1c847c50f1d6c，取自本机另一个工作树的构建产物（只读复制）。每台模拟器先 uninstall 再全新安装，经首页完成首次准备词库、跳过引导，键盘是默认的「全拼 26 键」。
- spike 的词库：从同一个产品 APK 取出 `msime-pinyin.db`、`msime-english.db`、`msime-bigram.bin`、`msime-trigram.bin`、`msime-scowl_Copyright.txt`，经 `run-as` 写进 spike 的 `files/resources`；代次 `spike-v1`。
- 本机负载：同时有别的会话在编译，测量期间 `sysctl vm.loadavg` 的一分钟值在 3.6 到 233 之间（每一步都记在 `results/*/run.log`）。它让模拟器里的 `input tap` 变慢，所以各配置 10 分钟里打的字数不同（下表），也让 Go 启动和重连的耗时有抖动；PSS 和 adj 不受它直接影响。

## 方法

每台模拟器、每种配置（`core`、`inproc`、`product`）依次（`scripts/measure.sh <serial> results/<api> 600 3600`）：

1. `am force-stop` 两个包，选中该配置的输入法（先切到别的输入法再切回，否则系统不重新绑定），打开 `EditorActivity`，键盘出现；spike 键盘先点一下取得校准后的键位（API 28 上 IME 窗口的 `getLocationOnScreen` 比实际偏下 125 px，`SpikeImeBase.calibrate` 用第一次触摸的 raw 坐标修正）。
2. 按 HOME 收起键盘，等 60 s，记「idle」快照：每个相关进程的 `dumpsys meminfo <pid>` 原文、`/proc/<pid>/oom_score_adj`、`/proc/meminfo` 头五行。
3. 打开编辑器，在设备上用一个 shell 脚本循环 `input tap`：30 个常用词的全拼，每个词后点空格，每 5 个词点一次退格，持续 600 s；随后记「typed」快照（键盘显示中）。
4. 只对 `core`：重连测试两轮，各 5 次 `kill -9 <:core pid>`，间隔 150 s（间隔短于 60 s 时系统的重启延迟会按 4 倍递增，见下文），第一轮等系统重启服务，第二轮让 `:ime` 断开即重绑。
5. 键盘收起的一小时（HOME，桌面在前台）：反复做压力循环，每个循环 `am start HogActivity`，它用 `malloc` 加 xorshift 填充（随机内容，zram 压不下去）4 MB 一步地分配，直到 `ActivityManager.MemoryInfo.availMem` 低于目标值或分配满 1800 MB，保持 20 s 后 `Process.killProcess` 自己，然后桌面在前台安静 120 s。目标值按 400、300、250、200、150 MB 轮换，三种配置用同一个序列。全程每 5 s 记一次被观察进程的 pid（`pids.txt`），`logcat -b all` 过滤后存为 `logcat-filtered.txt`；死亡次数数的是 `am_proc_died`。
6. 一小时后记「after-hidden」快照。

为什么用轮换的压力：校准时目标 100 MB 在两台模拟器上每次都把前台以外的进程全部杀光（包括输入法），各配置没有差别；目标 250 MB 在 API 28 上一个都不杀，在 API 35 上能杀到输入法。轮换让每种配置在一小时里经历同样的从轻到重的压力。

## 结果

以下各表由 `python3 scripts/summarize.py results/api28 results/api35` 生成（在 `platforms/android/spikes/core-service` 下运行），PSS 是 `dumpsys meminfo` 的 TOTAL PSS，换算成 MB（÷1024）。

### PSS 与 oom_score_adj

API 28：

| 配置 | 进程 | idle PSS | idle adj | typed PSS | typed adj | 一小时后 PSS | 一小时后 adj | SwapPss idle / typed / 后 |
|---|---|---|---|---|---|---|---|---|
| core | `app.msime.spike.coreservice:ime` | 51.9 | 200 | 103.4 | 100 | 45.0 | 200 | 0.0 / 0.0 / 0.0 |
| core | `app.msime.spike.coreservice:core` | 25.8 | 200 | 22.6 | 100 | 30.2 | 200 | 0.0 / 0.0 / 0.0 |
| core | `app.msime.spike.coreservice`（编辑器） | 27.9 | 700 | 34.9 | 0 | 不在 | - | 0.0 / 0.0 / - |
| inproc | `app.msime.spike.coreservice:ime` | 61.6 | 200 | 109.8 | 100 | 52.4 | 200 | 0.0 / 0.0 / 0.0 |
| inproc | `app.msime.spike.coreservice`（编辑器） | 33.3 | 700 | 38.7 | 0 | 不在 | - | 0.0 / 0.0 / - |
| product | `app.msime.android:ime` | 129.4 | 200 | 195.4 | 100 | 51.7 | 200 | 0.0 / 0.0 / 0.0 |
| product | `app.msime.android` | 不在 | - | 不在 | - | 不在 | - | - |
| product | `app.msime.spike.coreservice`（编辑器） | 31.9 | 700 | 41.9 | 0 | 不在 | - | 0.0 / 0.0 / - |

API 35：

| 配置 | 进程 | idle PSS | idle adj | typed PSS | typed adj | 一小时后 PSS | 一小时后 adj | SwapPss idle / typed / 后 |
|---|---|---|---|---|---|---|---|---|
| core | `app.msime.spike.coreservice:ime` | 67.8 | 200 | 130.4 | 100 | 22.8 | 200 | 0.6 / 0.4 / 10.2 |
| core | `app.msime.spike.coreservice:core` | 25.1 | 200 | 29.1 | 100 | 20.4 | 200 | 0.8 / 0.5 / 11.8 |
| core | `app.msime.spike.coreservice`（编辑器） | 36.8 | 700 | 43.7 | 0 | 不在 | - | 0.7 / 0.4 / - |
| inproc | `app.msime.spike.coreservice:ime` | 74.6 | 200 | 139.3 | 100 | 60.8 | 200 | 0.9 / 0.4 / 0.8 |
| inproc | `app.msime.spike.coreservice`（编辑器） | 39.8 | 700 | 46.7 | 0 | 不在 | - | 0.9 / 0.4 / - |
| product | `app.msime.android:ime` | 128.5 | 200 | 241.4 | 100 | 33.4 | 200 | 0.9 / 0.6 / 7.5 |
| product | `app.msime.android` | 不在 | - | 不在 | - | 不在 | - | - |
| product | `app.msime.spike.coreservice`（编辑器） | 36.3 | 700 | 45.5 | 0 | 不在 | - | 0.7 / 0.4 / - |

「一小时后」的数字是压力循环后刚被重新拉起或被压进 zram 的进程，只说明它们还活着，不用于比较。

10 分钟里打的字（`run.log` 的 `words=`，每个词约 6.6 次点击）：

| 配置 | API 28 | API 35 |
|---|---|---|
| core | 165 词（spike 记 1200 次按键、161 次上屏） | 196 词（1400 次按键、188 次上屏） |
| inproc | 436 词（3200 次按键、430 次上屏） | 1047 词（7600 次按键、1023 次上屏） |
| product | 826 词 | 1346 词 |

打字量相差 5–8 倍，原因是本机负载（core 配置跑在负载 70–200 的时段）。所以「typed」一列在配置之间只能粗比，「idle」一列是可比的：同样「键盘显示过一次、收起 60 s」，Go 进 `:ime` 的增量取 idle 是 +9.7 MB（API 28）和 +6.8 MB（API 35）。

typed 快照的 App Summary（MB）：

| API | 配置 | 进程 | Java Heap | Native Heap | Code | Stack | Private Other | System |
|---|---|---|---|---|---|---|---|---|
| 28 | core | `:ime` | 8.2 | 29.2 | 2.7 | 0.1 | 46.9 | 16.3 |
| 28 | core | `:core` | 6.2 | 2.0 | 3.2 | 0.1 | 3.1 | 8.0 |
| 28 | inproc | `:ime` | 8.0 | 27.2 | 8.4 | 0.1 | 47.7 | 18.4 |
| 28 | product | `app.msime.android:ime` | 6.3 | 65.0 | 44.2 | 0.3 | 57.3 | 22.4 |
| 35 | core | `:ime` | 10.3 | 44.2 | 3.5 | 0.7 | 46.4 | 25.4 |
| 35 | core | `:core` | 7.9 | 2.2 | 3.3 | 0.4 | 4.5 | 10.9 |
| 35 | inproc | `:ime` | 9.7 | 46.0 | 8.8 | 0.8 | 49.4 | 24.7 |
| 35 | product | `app.msime.android:ime` | 6.9 | 91.2 | 47.7 | 1.9 | 71.4 | 22.3 |

`:core` 打字后的 `dumpsys meminfo` 原文（API 28，`results/api28/core/typed.txt`）：

```
## app.msime.spike.coreservice:core pid=3090 oom_score_adj=100
** MEMINFO in pid 3090 [app.msime.spike.coreservice:core] **
                   Pss  Private  Private  SwapPss     Heap     Heap     Heap
                 Total    Dirty    Clean    Dirty     Size    Alloc     Free
                ------   ------   ------   ------   ------   ------   ------
  Native Heap     2118     2000        0        0    12288     4298     7989
  Dalvik Heap      510      440        0        0     2555     1019     1536
 Dalvik Other      128      128        0        0
        Stack       52       52        0        0
    Other dev        4        0        4        0
     .so mmap     5543      768     2532        0
    .apk mmap     3795        0        0        0
    .dex mmap     1342        0        0        0
    .oat mmap       62        0        0        0
    .art mmap     6459     5944        0        0
   Other mmap       28       20        0        0
      Unknown     3075     3068        0        0
        TOTAL    23116    12420     2536        0    14843     5317     9525
 App Summary
           Java Heap:     6384
         Native Heap:     2000
                Code:     3300
               Stack:       52
            Graphics:        0
       Private Other:     3220
              System:     8160
               TOTAL:    23116       TOTAL SWAP PSS:        0
```

Go 运行时的 `runtime.MemStats`（取自 ping 应答）：`Sys` 6.6–11.2 MB（Go 向系统要的地址空间，不等于驻留），`HeapInuse` 0.56–0.89 MB，`StackInuse` 约 0.4 MB，打字期间 `NumGC` 为 0。`:core` 的 `Unknown` 一行 3.1 MB 私有脏页，spike `:ime`（没有 Go）同一行是 0.7 MB（试跑），我推测差额是 Go 的堆和栈，没有逐映射核对。`.so mmap` 的 5.5 MB 是 `libmsime_core.so`、`libmsime_engine.so` 和系统库按 PSS 分摊的部分。产品 `:ime` 加载了 `libmsime_host_api.so`（APK 里 37.5 MB）和 `libonnxruntime.so`（22.2 MB），它的 Code 一项 44–48 MB 由哪些映射构成没有逐个核对。

### 键盘收起一小时的死亡次数

| API | 配置 | 循环（目标 MB × 次数） | 进程 | 死亡次数 | 死亡时 adj | 按循环目标分（MB: 次数） |
|---|---|---|---|---|---|---|
| 28 | core | 25（400×5, 300×5, 250×5, 200×5, 150×5） | `:core` | 11 | 200, 900 | 200: 1, 150: 10 |
| 28 | core | 同上 | `:ime` | 11 | 200 | 200: 1, 150: 10 |
| 28 | inproc | 25（同上） | `:ime` | 11 | 200 | 150: 11 |
| 28 | product | 25（同上） | `app.msime.android:ime` | 13 | 200 | 200: 2, 150: 11 |
| 35 | core | 24（400×5, 300×5, 250×5, 200×5, 150×4） | `:core` | 17 | 0, 200, 905 | 400: 2, 300: 2, 250: 6, 200: 3, 150: 4 |
| 35 | core | 同上 | `:ime` | 17 | 200 | 400: 2, 300: 2, 250: 6, 200: 3, 150: 4 |
| 35 | inproc | 25（400×5, 300×5, 250×5, 200×5, 150×5） | `:ime` | 16 | 200 | 300: 2, 250: 4, 200: 5, 150: 5 |
| 35 | product | 26（400×6, 300×5, 250×5, 200×5, 150×5） | `app.msime.android:ime` | 12 | 200 | 300: 2, 250: 2, 200: 3, 150: 5 |

5 秒采样（`pids.txt`）：

| API | 配置 | 采样数 | 进程 | 不在的采样 | 占比 | `:core` 单独死 / 与 `:ime` 一起（10 s 内） | `:ime` 在而 `:core` 不在的采样 |
|---|---|---|---|---|---|---|---|
| 28 | core | 703 | `:ime` | 12 | 2 % | - | - |
| 28 | core | 703 | `:core` | 9 | 1 % | 0 / 11 | 0 |
| 28 | inproc | 711 | `:ime` | 20 | 3 % | - | - |
| 28 | product | 712 | `app.msime.android:ime` | 16 | 2 % | - | - |
| 35 | core | 676 | `:ime` | 43 | 6 % | - | - |
| 35 | core | 676 | `:core` | 46 | 7 % | 1 / 16 | 4 |
| 35 | inproc | 702 | `:ime` | 44 | 6 % | - | - |
| 35 | product | 713 | `app.msime.android:ime` | 40 | 6 % | - | - |

唯一一次「单独」的 `:core` 死亡（API 35，`results/api35/core/hidden/logcat-filtered.txt`）：

```
1794754734.132 am_proc_died: [0,30754,app.msime.spike.coreservice:core,200,7]
1794754734.149 CoreSpike: {"event":"core_disconnected",...}
1794754734.149 ActivityManager: Scheduling restart of crashed service app.msime.spike.coreservice/.CoreService in ...
1794754744.784 am_proc_died: [0,30732,app.msime.spike.coreservice:ime,200,7]
```

`:core` 先死，10.6 s 后 `:ime` 也被杀，中间没有来得及重启。其余 27 次中，`:core` 死亡与最近一次 `:ime` 死亡相隔：API 28 为 0.00–1.32 s 共 10 次和 8.46 s 1 次，API 35 为 0.03–0.99 s 共 13 次、1.63、5.22、6.15 s 各 1 次。`:ime` 先死的那些，`:core` 死时 adj 已是 900/905（cached），即失去唯一的客户端后掉到最低档。API 35 有 1 次 `:core` 死时 adj 为 0（procstate 10），原因没有查明。

### 重连

| API | 方式 | 次数 | `disconnect_to_first_reply_ms` | ActivityManager 排的重启延迟（ms） |
|---|---|---|---|---|
| 28 | SIGKILL，等系统重启 | 5 | 1132, 1664, 1271, 1143, 1163 | 1000 ×5 |
| 28 | SIGKILL，断开即重绑 | 5 | 118, 239, 156, 323, 169 | 1000 ×5（重绑先把服务拉起） |
| 28 | 一小时压力中 | 1 | 1136 | 1000 ×4 |
| 35 | SIGKILL，等系统重启 | 5 | 1102, 1313, 1203, 1142, 3235 | 1000 ×5 |
| 35 | SIGKILL，断开即重绑 | 5 | 4311, 913, 10142, 1901, 2335 | 1000, 4000, 1000, 1000, 1000, 1000 |
| 35 | 一小时压力中 | 0 | - | 30000, 1000, 30000, 99548, 108578 |

`disconnect_to_first_reply_ms` 从 `:ime` 收到 `onServiceDisconnected` 算到第一次 socket ping 返回，包括系统的重启延迟、进程启动、`loadLibrary`、Go 的 `Open` 和 `PrepareRuntimeFor`（同一代次已准备时只补回放，`prepare_us` 10–14 ms）。API 35 重绑那一轮的抖动来自 Go 起来的时间：`core_go_ready` 的 `since_create_ms` 从 84 ms 到 4517 ms，与本机负载同步。API 35 上重绑后系统仍记「Scheduling restart ... for connection」，重绑这一轮从断开到 `onServiceConnected` 是 677–6690 ms，与等系统重启没有可见差别。

重启延迟的递增（试跑，API 28 第一台实例，`kill -9` 间隔 60 s；这台实例后来被别的会话占用，正式数据没有用它，这里只引用它的 `Scheduling restart` 行）：

```
Scheduling restart of crashed service app.msime.spike.coreservice/.CoreService in 1000ms   -> disconnect_to_first_reply_ms 1129
Scheduling restart of crashed service app.msime.spike.coreservice/.CoreService in 4000ms   -> 4082
Scheduling restart of crashed service app.msime.spike.coreservice/.CoreService in 16000ms  -> 16086
Scheduling restart of crashed service app.msime.spike.coreservice/.CoreService in 64000ms  -> 64111
```

压力下 IME 被系统重启后 `:core` 重新应答的时间（`core_ready` 的 `bind_to_first_reply_ms`，从新 `:ime` 的 `bindService` 算起；只有 `:ime` 被重新拉起并完成绑定的才有这条记录）：API 28 为 430、374、243、151、650 ms；API 35 为 704、1875、4534、2375、351、13014、1272、282、2703、280、265、2873、462、259、801、554 ms。

### 打字与 ping

| API | 配置 | 平均每键（µs，主线程，含引擎调用） | 记下的 ping 应答 | ping 往返中位数（µs） | 引擎调用中位数（µs） | Go `Sys`（MB，最后一次） |
|---|---|---|---|---|---|---|
| 28 | core | 11168 | 3 | 11818 | 332 | 10.6 |
| 28 | inproc | 3417 | 8 | 458 | 308 | 11.0 |
| 35 | core | 18370 | 3 | 762 | 480 | 6.6 |
| 35 | inproc | 3702 | 20 | 851 | 411 | 11.2 |

ping 每 50 次只记一次，样本很少，只说明数量级：socket 往返在负载低时是亚毫秒（API 35 762 µs），负载高时 API 28 上到了 12 ms；进程内调用 0.46–0.85 ms，其中引擎的 `UserDictList` 0.3–0.5 ms。每键耗时同样受本机负载影响，core 配置恰好跑在负载最高的时段，两种变体的按键路径完全相同（都是 `libspike_ime.so` 直接调 E），所以这一列不比较变体。IPC 延迟的系统测量见 WP0-H 的 `ipc-latency.md`。

## 插曲：第一台 API 28 实例被另一个会话占用

第一次正式运行用的是端口 5590 的 API 28 实例。22:57 起另一个会话在这台实例上跑了产品的 `tests/device/smoke.sh emulator-5590`（AVD 名 `msime-client-test-api28` 满足它的检查），装了 `app.msime.android.test`、启动产品首页，并把默认输入法换成了产品的，spike 的 `:ime` 和 `:core` 因此被解绑（`core_destroy`）。这次运行的数据全部作废、没有提交；我停掉了自己的 measure 进程（没有碰对方的进程），在端口 5596 另起一台同 AVD 的只读实例重跑，并用 `scripts/watch.sh` 每 30 s 记录默认输入法、外来的 `app.msime*` 进程和第三方包。5596 和 5592 上 477 和 422 个记录里，默认输入法只出现过三种配置各自的输入法；唯一的外来进程是 AVD 数据镜像里预装的 `app.msime.android.test`（开机时由系统起来的进程，不是插桩），它在 5596 上 core 配置的前 42 分钟（83 个记录）一直在后台，随后在压力循环里被杀，之后再没出现。API 35 的数据没有受影响（5592 上 22:32 以后没有外来进程启动）。

## not checked

- 真机：用户没有指定低端设备，没有用任何真机。模拟器的 lmkd 阈值、zram 和本机负载都与真机不同，被杀次数只在同一台模拟器的配置之间可比。
- 不加压力的一小时：每个配置只有 60 s 的无压力空闲（idle 快照前），这期间没有死亡；不加压力的一小时回收频率没有测。
- 迁移后的产品 `:ime`（原生键盘 + 只链接 E）的 PSS：要到 P4 才有这个进程；本测量的 spike 键盘远比产品简单，`:ime` 的绝对值不代表产品。
- 打字量相同条件下的 typed PSS：各配置 10 分钟里的打字量相差 5–8 倍（见上）。
- 16 KB 页设备：两台模拟器都是 4 KB 页，只核对了三个库的 ELF 对齐是 0x4000。
- 主进程或设置进程绑定 `:core`、JobScheduler 里绑定 `:core`：spike 只有 `:ime` 一个客户端。
- `:core` 的 Go panic 对 `:ime` 的影响、`files/core-spool/`：spike 没有实现。
- API 29–34：重绑在哪个版本起失效没有测，只测了 28 和 35。
- 本测量没有用 Linux 或 Docker。

## NSGo 缺口

无新的。`libmsime_core.so` 按设计 1 节 Android `:core` 一行「不经 nsgo」直接用 `go build -buildmode=c-shared` 构建，原因是 nsgo 在 android/arm64 上强制 `CGO_ENABLED=0`（设计 0.2 第 3 条，`$N/cmd/nsgo/android.go:40-41`，已知）。
