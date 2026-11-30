# WP0-E：engine-go 的 cgo 变体，iOS 静态 c-archive 与 Android NDK c-shared

设计 2.6 节要 engine-go 加一个 cgo 变体：iOS app 里 Go core 编成 c-archive、和 `libmsime_engine.a` 静态链接，Android `:core` 编成 c-shared、动态链接 `libmsime_engine.so`，两处都不能用 purego 的 dlopen（0.2 第 3 条）。本测量回答四件事：(1) iOS c-archive 能否链接；(2) Android c-shared 能否链接、LOAD 段对齐是多少；(3) `nsgo build -embed -target ios` 出的 archive 是否保留 app 主包里额外的 `//export msime_core_call`、Swift 能否用手写头文件调它，nsgo 构建哪些切片、`libmsime_engine.a` 因此要几个 Rust 目标；(4) 过渡期能否从 `libmsime_host_api.a` 解析 `msime_engine_*`、而不是再链一份 Rust staticlib。

## 结论

| 问题 | 结果 |
|---|---|
| (1) iOS c-archive | 能链接。`GOOS=ios GOARCH=arm64 CGO_ENABLED=1 -buildmode=c-archive -tags msime_engine_static` 的 archive 把 38 个 `msime_engine_*` 留成未定义，在最终链接里由 `libmsime_engine.a`（aarch64-apple-ios）解析：设备、模拟器 arm64、模拟器 x86_64 三个切片都链接成功，0 条警告。同一份代码的 macOS c-archive 链接后在本机跑完一次 `nihao` 往返（上屏「你好」）。iOS 切片只链接、没有运行（没有用 iOS 模拟器或真机，not checked）。 |
| (2) Android c-shared | 能链接，并且在模拟器上跑通。NDK 28.2 clang（API 28）链接出 `libmsime_core.so`，`DT_NEEDED` 有 `libmsime_engine.so`；在本机的 `msime-api35` 模拟器（Android 15，arm64-v8a）上经 C 宿主调 `msime_core_call` 完成 `nihao` 往返。 |
| 16 KB 页对齐 | Go 的 c-shared 和 Rust 的 `libmsime_engine.so` 四个 LOAD 段的 Align 都是 `0x4000`。不加 `-Wl,-z,max-page-size=16384` 时 Go 的库也是 `0x4000`（NDK r28 的 lld 默认值），但产品构建仍应显式带上，和 `platforms/android/build-native.sh` 一致。 |
| (3) nsgo -embed 与额外导出 | 静态 archive 保留了 `_msime_core_call` 和 `_msime_core_string_free`（`T`），cgo 头文件被删（`embed.go:252`），Swift 用手写头文件 `-import-objc-header` 调用，四个 Swift 宿主（设备、模拟器 arm64/x86_64、Mac Catalyst arm64）都链接成功，Catalyst 那个在本机运行返回了 Go 的回复。`-dynamic` 时只导出 `_NSGoStart`（`embed.go:261`），`msime_core_call` 不可见，所以 iOS app 必须用静态 archive。nsgo 不把用户的 build tag 传给 `go build`，`msime_engine_static` 进不了 nsgo 构建的 archive（见下文 NSGo 缺口）；静态变体的选择条件因此改成 `cgo && (msime_engine_static || ios)`，之后 nsgo `-embed -target ios` 的三个切片都有 38 个未定义的 `_msime_engine_*`，见「iOS 不带 tag 也选静态变体」。 |
| (3) 切片与 Rust 目标 | nsgo 固定构建五个切片（`embed.go:181-183`）：iphoneos arm64、iphonesimulator arm64 与 x86_64、Mac Catalyst（macosx，`-target %s-apple-ios15.0-macabi`）arm64 与 x86_64。没有限制切片的参数或 nsgo.yaml 字段。MSIMEApp 只链接 `ios-arm64` 和 `ios-arm64_x86_64-simulator`（`apps/settings-nsgo/packaging/ios/build.sh` 的 xcconfig），所以 `libmsime_engine.a` 需要 aarch64-apple-ios、aarch64-apple-ios-sim、x86_64-apple-ios 三个 Rust 目标；Catalyst 切片只是多编一遍 Go，c-archive 不做最终链接，不需要 aarch64/x86_64-apple-ios-macabi（Studio 也没装这两个目标）。 |
| (4) 过渡期 | 能。archive 未定义的 `msime_engine_*` 可以只由一个同时导出两套符号的 staticlib 解析（WP0-D 的 `libspike_dual_export.a` 代表 2.4 节要求的 `libmsime_host_api.a`），链接后每个 Rust crate 只有一份。**但今天的 `libmsime_host_api.a` 不导出 `msime_engine_*`**（0 个），单链它时 38 个符号未定义；把它和 `libmsime_engine.a` 一起链接时**链接器不报任何错**，结果里有两份 `msime_engine` crate、两份 `rusqlite`，C 的 SQLite 只有一份。这正是 2.4 节要避免的「一个进程两份引擎」，而且不会以 duplicate symbol 的形式暴露，需要构建脚本自己检查。 |

## engine-go 的改动

- `crates/engine-capi/go/load_cgo.go`（最初是 `//go:build cgo && msime_engine_static`，后来改成 `cgo && (msime_engine_static || ios)`，见「iOS 不带 tag 也选静态变体」）：cgo 前言里一张 `{名字, 地址}` 表列出 38 个函数，`lookupSymbol` 按名字查表返回链接器解析出的地址，`loadLibrary` 不加载任何东西、只要求路径存在（`Open` 仍要求绝对路径，路径用来命名函数所在的映像，`os.Executable()` 或 Android 上 c-shared 库自己的路径）。`#cgo CFLAGS: -I${SRCDIR}/../include`，`#cgo LDFLAGS: -lmsime_engine`；库目录由构建方经 `CGO_LDFLAGS=-L<dir>` 给出。地址交给未改动的 `library.go`，仍经 `purego.RegisterFunc` 调用，`purego.NewCallback` 的日志回调也照旧，所以 `Library` 的 API 一字不变。
- `load_unix.go` 的约束改成 `(darwin || linux) && !msime_engine_static`，`load_windows.go` 加 `//go:build !msime_engine_static`：GOOS=ios 满足 `darwin`、GOOS=android 满足 `linux`，不排除的话两个 `loadLibrary` 会重复定义。其余 purego 文件没动。后来两者都改成静态变体条件的精确否定 `!(cgo && (msime_engine_static || ios))`。
- `load_cgo_test.go`：静态变体下 `TestMain` 把 `MSIME_ENGINE_LIB` 设成测试二进制自己，于是整套 engine-go 测试都经链接进来的库跑；另加三个测试：头文件的 38 个函数都能查到且地址互不相同；未知名字和错误句柄被拒；`Open` 拒绝相对路径、`Path()` 是测试二进制、ABI 符合。
- 最初带了 tag 却 `CGO_ENABLED=0` 时两个 loader 都被排除，编译报 `undefined: loadLibrary`。改成精确否定以后，这种组合选 purego 变体：每个目标恰好有一个 loader。

c-archive 构建时 Go 也会为 cgo 包做一次 dynimport 链接（`cmd/go/internal/work/exec.go:3289`），找不到 `-lmsime_engine` 时这一步失败只会写一个 `dynimportfail` 标记、改走外部链接，不报错；所以 c-archive 不需要 `-L`，库在宿主的最终链接里解析。c-shared、可执行文件和 `go test` 由 Go 调外部链接器，需要 `CGO_LDFLAGS=-L<dir>`。

## 环境

- 本机：macOS 27.2（26B123），arm64，Xcode 27.2（27B52），Apple clang 21.0.0（clang-2100.4.1.1），Apple Swift 6.4.2，`go version go1.26.0 darwin/arm64`（`GOTOOLCHAIN=go1.26.0`），NDK 28.2.13676358（`aarch64-linux-android28-clang`：Android clang 19.0.1，r530567e；`llvm-readelf` LLVM 19.0.1）。
- 编译机（Studio，经 rbuild）：Xcode 27.1（27A9275），`rustc 1.97.1 (8bab26f4f 2026-07-14)`，NDK 28.2.13676358。已装的 rustup 目标里有 aarch64-apple-ios、aarch64-apple-ios-sim、x86_64-apple-ios、aarch64-linux-android，没有 `*-apple-ios-macabi`。
- NSGo：`github.com/nsgo-dev/nsgo v0.0.0-20261114081444-3f45b10448ad`（只读，模块缓存里的源码），上游 main `ec83a11` 的 `cmd/nsgo/build.go` 在 tag 处理上相同。
- Android 模拟器：`msime-api35`（`system-images/android-35/google_apis/arm64-v8a`），`-port 5584 -no-snapshot-save -read-only -no-window -no-audio -no-boot-anim` 启动，用完 `adb -s emulator-5584 emu kill`；`getprop ro.build.version.release` = 15，`getconf PAGESIZE` = 4096（模拟器是 4 KB 页，16 KB 页设备上的加载 not checked）。
- 本测量没有用 Linux 或 Docker。

## Rust 产物（Studio）

用独立的 `CARGO_TARGET_DIR=target/wp0e`，免得 `IPHONEOS_DEPLOYMENT_TARGET=15.0`（与 nsgo 切片的 `ios15.0` 一致）打乱其他工作包的缓存。命令（`rbuild --bg bash -c "<脚本>"`，run 20261115-210713，`exit 0  6m29s  crates 562`）：

```sh
set -euo pipefail
export CARGO_TARGET_DIR=$PWD/target/wp0e
out=$CARGO_TARGET_DIR/out
export IPHONEOS_DEPLOYMENT_TARGET=15.0
tc=$HOME/Library/Android/sdk/ndk/28.2.13676358/toolchains/llvm/prebuilt/darwin-x86_64/bin
for t in aarch64-apple-ios aarch64-apple-ios-sim x86_64-apple-ios aarch64-apple-darwin; do
  cargo build -p msime-engine-capi --release --lib --target $t
  mkdir -p "$out/$t"; cp "$CARGO_TARGET_DIR/$t/release/libmsime_engine_capi.a" "$out/$t/libmsime_engine.a"
done
env CC_aarch64_linux_android=$tc/aarch64-linux-android28-clang AR_aarch64_linux_android=$tc/llvm-ar \
  CARGO_TARGET_AARCH64_LINUX_ANDROID_LINKER=$tc/aarch64-linux-android28-clang \
  CARGO_TARGET_AARCH64_LINUX_ANDROID_RUSTFLAGS="-C link-arg=-Wl,-z,max-page-size=16384 -C link-arg=-Wl,-soname,libmsime_engine.so" \
  cargo build -p msime-engine-capi --release --lib --target aarch64-linux-android
cp .../aarch64-linux-android/release/libmsime_engine_capi.so "$out/aarch64-linux-android/libmsime_engine.so"
for t in aarch64-apple-ios aarch64-apple-ios-sim; do
  cargo build -p spike-dual-export --release --target $t
done
cargo build -p msime-host-api --release --lib --target aarch64-apple-ios
```

cargo 产出的文件名是 `libmsime_engine_capi.*`，复制成 cargo-c 的名字 `libmsime_engine.*`，这样 `-lmsime_engine` 能找到；Android 的 cdylib 用 `-soname,libmsime_engine.so`，否则 rustc 不写 SONAME，Go 库的 `DT_NEEDED` 会记成链接时的文件名。host-api 按今天 iOS 的命令去掉了 `--features onnx-rerank`（不影响符号结论，免去下载 ONNX Runtime）。产物经 `rsync macmini:<mirror>/target/wp0e/out target/wp0e/` 拉回（另一个会话的 rbuild 正在同一镜像里跑，`rbuild --pull` 拒绝同步）。大小（字节）：

| 文件 | 大小 |
|---|---|
| aarch64-apple-ios/libmsime_engine.a | 43182280 |
| aarch64-apple-ios-sim/libmsime_engine.a | 43182976 |
| x86_64-apple-ios/libmsime_engine.a | 42517960 |
| aarch64-apple-darwin/libmsime_engine.a | 43469616 |
| aarch64-linux-android/libmsime_engine.so | 14437368 |
| aarch64-apple-ios/libspike_dual_export.a | 43183424 |
| aarch64-apple-ios/libmsime_host_api.a（今天的，无 onnx-rerank） | 126044016 |

## 测量

被测的 Go 主包放在 `mktemp -d` 的目录里（`/tmp/wp0e-consumer.*`，测完删除），`replace msime/engine-go => <worktree>/crates/engine-capi/go`，依赖只有 engine-go 和它的 purego。它是 `core/cabi` 的替身：`//export msime_core_call(method, len, params, len) char*` 和 `msime_core_string_free`，`msime_core_call` 用 `msimeengine.Open(os.Executable())` 打开静态链接的引擎，调 `UserDictValidate`（一次成功、一次按预期失败，验证 `last_error` 路径），把 params 指定的夹具词库（`python3 crates/engine-capi/tests/fixture/make_fixture.py` 预先生成）复制进新的临时目录，`PrepareRuntime`、`NewSession`（quanpin）、`KeyChar` 打 `nihao`、`Select` 第 0 个候选。C 宿主 `hosts/host.c` 调 `msime_core_call` 并检查回复里有 `committed "你好"`。

### engine-go 测试经静态变体在 macOS 上跑

```
$ cd crates/engine-capi/go
$ TMPDIR=$(mktemp -d) CGO_ENABLED=1 CGO_LDFLAGS="-L<worktree>/target/wp0e/out/aarch64-apple-darwin" go test -count=1 -v -tags msime_engine_static ./...
--- PASS: TestVersionAndABI ... (27 tests, 0 skipped, 0 failed)
PASS
ok  	msime/engine-go	1.449s
$ ... go test -count=1 -race -tags msime_engine_static ./...
ok  	msime/engine-go	2.726s
```

通过的 27 个测试：TestVersionAndABI、TestStructSizeRoundTripsThroughTheLibrary、TestPrepareRuntime、TestPrepareRuntimeForOnlyTheSchemesData、TestTypingPinyinSelectsAndCommits、TestASelectedSentenceIsLearned、TestPunctuation、TestCommands、TestSelectionVariants、TestPerCandidateLearning、TestExpandCandidates、TestStateJSON、TestSessionOptions、TestUserDictionary、TestProcessLevelCalls、TestLastErrorBelongsToTheFailingCall、TestBadArgumentsCarryTheLastError、TestSessionIsSafeAcrossGoroutines、TestCloseIsFinal、TestLogCallback、TestLayoutMatchesTheHeader、TestOptionsMarshalAsVersionOne、TestOptionsSendAnEmptySchemeList、TestUserDictEditSendsTheListedWeight，以及新加的三个 TestStatic*。

第一次跑时 TestVersionAndABI 失败（`engine_test.go:218: a missing library was loaded`）：最初的 `loadLibrary` 完全忽略路径。改成要求路径存在后（提交 d59cd3a）全部通过。

purego 变体对照（同一次 Studio 构建的 release `libmsime_engine_capi.dylib`，本机 dyld 加载成功）：

```
$ TMPDIR=$(mktemp -d) MSIME_ENGINE_LIB=<worktree>/target/wp0e/out/aarch64-apple-darwin/libmsime_engine_capi.dylib CGO_ENABLED=0 go test -count=1 -v ./...
(24 tests PASS)
ok  	msime/engine-go	1.391s
```

### (1) iOS c-archive 与链接

脚本 `build-all.sh` 的输出（路径里的工作树前缀换成了相对路径）：

```
$ GOOS=ios GOARCH=arm64 CGO_ENABLED=1 CC="$(xcrun --sdk iphoneos -f clang) -isysroot $(xcrun --sdk iphoneos --show-sdk-path) -target arm64-apple-ios15.0" CGO_CFLAGS=<same flags> CGO_LDFLAGS=<same flags> go build -buildmode=c-archive -tags msime_engine_static -o out/ios-arm64/libcore.a .
exit=0 libcore.a=6496000 bytes, U _msime_engine_*=38, T _msime_core_call=1, T _main=0
$ GOOS=ios GOARCH=arm64 ... -target arm64-apple-ios15.0-simulator ... -o out/ios-sim-arm64/libcore.a .
exit=0 libcore.a=6496000 bytes, U _msime_engine_*=38, T _msime_core_call=1, T _main=0
$ GOOS=ios GOARCH=amd64 ... -target x86_64-apple-ios15.0-simulator ... -o out/ios-sim-x86_64/libcore.a .
exit=0 libcore.a=6100192 bytes, U _msime_engine_*=38, T _msime_core_call=1, T _main=0
$ GOOS=darwin GOARCH=arm64 ... -target arm64-apple-macos13.0 ... -o out/macos-arm64/libcore.a .
exit=0 libcore.a=6564336 bytes, U _msime_engine_*=38, T _msime_core_call=1, T _main=0
## (1) link with libmsime_engine.a
$ xcrun --sdk iphoneos clang -isysroot $(xcrun --sdk iphoneos --show-sdk-path) -target arm64-apple-ios15.0 -o out/ios-arm64/host hosts/host.c out/ios-arm64/libcore.a -Ltarget/wp0e/out/aarch64-apple-ios -lmsime_engine -framework Foundation -framework CoreFoundation -framework Security -lresolv
exit=0 size=20195968 bytes, warnings=0, T _msime_engine_*=38
$ xcrun --sdk iphonesimulator clang ... -target arm64-apple-ios15.0-simulator -o out/ios-sim-arm64/host hosts/host.c out/ios-sim-arm64/libcore.a -Ltarget/wp0e/out/aarch64-apple-ios-sim -lmsime_engine ...
exit=0 size=20354776 bytes, warnings=0, T _msime_engine_*=38
$ xcrun --sdk iphonesimulator clang ... -target x86_64-apple-ios15.0-simulator -o out/ios-sim-x86_64/host hosts/host.c out/ios-sim-x86_64/libcore.a -Ltarget/wp0e/out/x86_64-apple-ios -lmsime_engine ...
exit=0 size=20952800 bytes, warnings=0, T _msime_engine_*=38
$ xcrun --sdk macosx clang ... -target arm64-apple-macos13.0 -o out/macos-arm64/host hosts/host.c out/macos-arm64/libcore.a -Ltarget/wp0e/out/aarch64-apple-darwin -lmsime_engine ...
exit=0 size=20389400 bytes, warnings=1, T _msime_engine_*=38
```

macOS 那条警告是 `ld: warning: object file (.../libmsime_engine.a[225](8017ddc1302f104c-sqlite3.o)) was built for newer 'macOS' version (27.0) than being linked (13.0)`：Studio 构建 darwin 库时没设 `MACOSX_DEPLOYMENT_TARGET`，与本题无关；iOS 三个切片设了 `IPHONEOS_DEPLOYMENT_TARGET=15.0`，没有警告。`otool -l` 的 `LC_BUILD_VERSION`：设备 `platform 2 minos 15.0`，两个模拟器 `platform 7 minos 15.0`。

macOS 宿主运行（`TMPDIR` 是新的 `mktemp -d`，跑完删除）：

```
$ ./out/macos-arm64/host <fixture>/resources
{"go":"go1.26.0","goarch":"arm64","goos":"darwin","method":"engine.round_trip","ok":"image /tmp/wp0e-consumer.pNhnBy/out/macos-arm64/host abi 0x10001 version 0.1.2; validate normalized key \"ni'hao\", refused nh: msime_engine_user_dict_validate: invalid argument (1): Use complete pinyin syllables separated by apostrophes or spaces; nihao preedit \"ni'hao\" first \"你好\" committed \"你好\""}
exit=0
```

c-archive 自身 6.1–6.6 MB；链接后的 iOS 设备宿主 20.2 MB，其中绝大部分是引擎（`libmsime_engine.a` 是 43 MB 的未裁剪 archive，链接器只取用到的成员）。

模拟器的 xcframework 切片是 arm64 + x86_64 的胖 archive；引擎库可以同样合成一个：`lipo -create -output libmsime_engine-sim-fat.a aarch64-apple-ios-sim/libmsime_engine.a x86_64-apple-ios/libmsime_engine.a` 成功，`lipo -info` 为 `x86_64 arm64`。

### (2) Android c-shared

```
$ GOOS=android GOARCH=arm64 CGO_ENABLED=1 CC=$NDK/toolchains/llvm/prebuilt/darwin-x86_64/bin/aarch64-linux-android28-clang CGO_LDFLAGS="-Ltarget/wp0e/out/aarch64-linux-android -Wl,-z,max-page-size=16384" go build -buildmode=c-shared -tags msime_engine_static -ldflags=-extldflags=-Wl,-soname,libmsime_core.so -o out/android-arm64-16k/libmsime_core.so .
exit=0 size=3707472 bytes
$ (same without -Wl,-z,max-page-size=16384) -o out/android-arm64-default/libmsime_core.so .
exit=0 size=3707416 bytes
$ $NDK/.../aarch64-linux-android28-clang -o out/android-arm64-16k/host hosts/host.c -Lout/android-arm64-16k -lmsime_core -Wl,-z,max-page-size=16384
exit=0
```

```
$ llvm-readelf -lW out/android-arm64-16k/libmsime_core.so | grep LOAD
  LOAD           0x000000 0x0000000000000000 0x0000000000000000 0x1387d4 0x1387d4 R   0x4000
  LOAD           0x1387e0 0x000000000013c7e0 0x000000000013c7e0 0x0f1960 0x0f1960 R E 0x4000
  LOAD           0x22a140 0x0000000000232140 0x0000000000232140 0x03cac0 0x03cec0 RW  0x4000
  LOAD           0x266c00 0x0000000000272c00 0x0000000000272c00 0x00eba0 0x0570a0 RW  0x4000
  (NEEDED) liblog.so, libmsime_engine.so, libdl.so, libc.so; (SONAME) libmsime_core.so
$ llvm-readelf -lW out/android-arm64-default/libmsime_core.so | grep LOAD
  LOAD           0x000000 0x0000000000000000 0x0000000000000000 0x1387b4 0x1387b4 R   0x4000
  LOAD           0x1387c0 0x000000000013c7c0 0x000000000013c7c0 0x0f1960 0x0f1960 R E 0x4000
  LOAD           0x22a120 0x0000000000232120 0x0000000000232120 0x03cac0 0x03cee0 RW  0x4000
  LOAD           0x266be0 0x0000000000272be0 0x0000000000272be0 0x00eb80 0x057080 RW  0x4000
$ llvm-readelf -l target/wp0e/out/aarch64-linux-android/libmsime_engine.so | grep LOAD
  LOAD           0x000000 0x0000000000000000 0x0000000000000000 0x3a7338 0x3a7338 R   0x4000
  LOAD           0x3a7338 0x00000000003ab338 0x00000000003ab338 0x672238 0x672238 R E 0x4000
  LOAD           0xa19570 0x0000000000a21570 0x0000000000a21570 0x059868 0x059a90 RW  0x4000
  LOAD           0xa72e00 0x0000000000a7ee00 0x0000000000a7ee00 0x005198 0x005f18 RW  0x4000
  (NEEDED) libdl.so, libm.so, libc.so; (SONAME) libmsime_engine.so
$ llvm-nm -D --defined-only out/android-arm64-16k/libmsime_core.so | grep msime_
000000000022dba8 T _cgo_136995aad835_Cfunc_msime_engine_go_lookup
000000000022ccf0 T _cgoexp_c69f2b3bca60_msime_core_call
000000000022cd80 T _cgoexp_c69f2b3bca60_msime_core_string_free
000000000022ce5c T msime_core_string_free
000000000022cde4 T msime_core_call
$ llvm-nm -D --undefined-only out/android-arm64-16k/libmsime_core.so | grep -c msime_engine_
38
```

Go 的 c-shared 默认导出所有 cgo 辅助符号（`_cgo_*`、`_cgoexp_*`），JNI shim 只用 `msime_core_*`，产品构建可以再加 version script 收窄，本次没试。

模拟器上运行（推到 `/data/local/tmp/wp0e-run`，跑完删除）：

```
$ adb -s emulator-5584 push libmsime_core.so host libmsime_engine.so resources /data/local/tmp/wp0e-run/
$ adb -s emulator-5584 shell 'cd /data/local/tmp/wp0e-run && TMPDIR=/data/local/tmp/wp0e-run/tmp LD_LIBRARY_PATH=/data/local/tmp/wp0e-run ./host /data/local/tmp/wp0e-run/resources; echo exit=$?'
{"go":"go1.26.0","goarch":"arm64","goos":"android","method":"engine.round_trip","ok":"image /data/local/tmp/wp0e-run/host abi 0x10001 version 0.1.2; validate normalized key \"ni'hao\", refused nh: msime_engine_user_dict_validate: invalid argument (1): Use complete pinyin syllables separated by apostrophes or spaces; nihao preedit \"ni'hao\" first \"你好\" committed \"你好\""}
exit=0
```

这里的宿主是 shell 下的可执行文件，`os.Executable()` 是它自己；在 `:core` 里 `Open` 要传 `libmsime_core.so` 的绝对路径（`os.Executable()` 是 `app_process64`）。经 Java `System.loadLibrary` 加载、在 `:core` 进程里跑 not checked（那是 WP0-F）。

### (3) `nsgo build -embed -target ios` 与额外的 `//export`

测试 app 在 `mktemp -d` 的目录里（`/tmp/wp0e-nsgo.*`，测完删除）：`nsgo.yaml`（name CoreEmbed），`main.go` 一个 `nsgo.Run` 的最小 app，`core.go` 带 `import "C"` 和 `//export msime_core_call`、`//export msime_core_string_free`；`engine_static.go`（`//go:build msime_engine_static`）在 tag 生效时用 engine-go 报 ABI，`engine_none.go` 在 tag 不生效时回 `built without msime_engine_static`。

```
$ GOTOOLCHAIN=go1.26.0 go tool nsgo build -embed -target ios
  NSGo v0.0.0-20261114081444-3f45b10448ad · CoreEmbed 0.1.0 · ios
  ✓ built ios (23.8s, 49.4 MB)
    → out/CoreEmbed-0.1.0-ios
```

产出三个 xcframework 切片（大小为 `libCoreEmbed.a` 字节数）：

```
ios-arm64                       10579312  arm64          Headers: NSGo.h module.modulemap
ios-arm64_x86_64-simulator      20618120  x86_64 arm64   Headers: NSGo.h module.modulemap
ios-arm64_x86_64-maccatalyst    20620152  x86_64 arm64   Headers: NSGo.h module.modulemap
$ nm -g <slice>/libCoreEmbed.a | grep -E ' (T|U) _(msime_|NSGoStart)'   (三个切片相同)
0000000000000000 T _msime_core_call
000000000000008c T _msime_core_string_free
00000000000000e4 T _NSGoStart
```

cgo 生成的 `libCoreEmbed.h` 被删掉了（`embed.go:252`），Headers 里只有 nsgo 的 `NSGo.h`。手写的 `core.h`：

```c
#include <stddef.h>
#include <stdint.h>
char *_Nullable msime_core_call(const uint8_t *_Nonnull method, size_t method_length, const uint8_t *_Nonnull params, size_t params_length);
void msime_core_string_free(char *_Nullable text);
```

Swift（`main.swift` 调 `msime_core_call("core.ping", "{\"from\":\"swift\"}")`，打印回复后用 `msime_core_string_free` 释放）按切片链接，框架列表取自切片的 `module.modulemap`：

```
$ xcrun --sdk iphoneos swiftc -target arm64-apple-ios15.0 -import-objc-header core.h main.swift -L $X/ios-arm64 -lCoreEmbed -framework UIKit -framework Foundation -framework CoreFoundation -framework Security -lresolv -o host-ios-arm64
$ xcrun --sdk iphonesimulator swiftc -target arm64-apple-ios15.0-simulator ... -L $X/ios-arm64_x86_64-simulator ... -o host-sim-arm64
$ xcrun --sdk iphonesimulator swiftc -target x86_64-apple-ios15.0-simulator ... -o host-sim-x86_64
$ xcrun --sdk macosx swiftc -target arm64-apple-ios15.0-macabi -Fsystem $(xcrun --sdk macosx --show-sdk-path)/System/iOSSupport/System/Library/Frameworks ... -L $X/ios-arm64_x86_64-maccatalyst ... -o host-catalyst-arm64
(四条都退出 0，没有输出)
host-catalyst-arm64: Mach-O 64-bit executable arm64 8791808;  platform 6
host-ios-arm64:      Mach-O 64-bit executable arm64 8741808;  platform 2
host-sim-arm64:      Mach-O 64-bit executable arm64 8793744;  platform 7
host-sim-x86_64:     Mach-O 64-bit executable x86_64 9382336; platform 7
$ nm host-ios-arm64 | grep -E ' T _(msime_core|NSGoStart)'
00000001003491d8 T _NSGoStart
00000001003490f4 T _msime_core_call
0000000100349180 T _msime_core_string_free
$ HOME=$(mktemp -d) TMPDIR=<same> ./host-catalyst-arm64
{"engine":"built without msime_engine_static","go":"go1.26.0","goarch":"arm64","goos":"ios","method":"core.ping","params":"{\"from\":\"swift\"}"}
exit=0
```

Catalyst 切片是 GOOS=darwin 加 `ios` tag（`embed.go:244`），`internal/goos` 的 `zgoos_ios.go` 因此生效，`runtime.GOOS` 报 `ios`。`msime_core_call` 不需要先调 `NSGoStart`：c-archive 的 Go 运行时在映像加载时初始化。iOS 设备和模拟器的 Swift 宿主只链接没有运行（not checked）。

`-dynamic`：

```
$ go tool nsgo build -embed -dynamic -target ios
  ✓ built ios (3.2s, 42.9 MB)
$ nm -gU out/.../ios-arm64/CoreEmbed.framework/CoreEmbed | grep -E '_msime_core|_NSGoStart'
0000000000346754 T _NSGoStart
$ nm out/.../ios-arm64/CoreEmbed.framework/CoreEmbed | grep -c msime_core
4
```

动态框架只导出 `_NSGoStart`（`-Wl,-exported_symbol,_NSGoStart`，`embed.go:261`），`msime_core_call` 成了局部符号，宿主链接不到。

**build tag 进不了 nsgo 的构建**：`goBuildWith` 只把 nsgo 自己的 tag（`nsgoembed`，Catalyst 加 `ios`，TSX app 加 `nsgo_bundled`，`nsgo dev` 加 `nsgodev`）拼成 `-tags` 传给 `go build`（`build.go:451-498`），没有给 app 加 tag 的参数或 nsgo.yaml 字段；`go build` 命令行的 `-tags` 覆盖 `GOFLAGS` 里的 `-tags`。实测：

```
$ GOFLAGS=-tags=msime_engine_static go tool nsgo build -embed -target ios
  ✓ built ios (2.5s, 49.4 MB)
$ nm -g out/.../ios-arm64/libCoreEmbed.a | grep -c '_msime_engine_'
0
$ (直接用 go，与 nsgo 同样的 CC/CGO_* 与 GOOS=ios GOARCH=arm64)
$ GOFLAGS=-tags=msime_engine_static go build -buildmode=c-archive -tags nsgoembed -o probe/goflags.a .
GOFLAGS=-tags=msime_engine_static + -tags nsgoembed: U _msime_engine_* = 0
$ go build -buildmode=c-archive -tags nsgoembed,msime_engine_static -o probe/tags.a .
-tags nsgoembed,msime_engine_static: U _msime_engine_* = 38
```

所以今天用 nsgo 构建 iOS app 的 archive 时，engine-go 编成的是 purego 变体（运行时 dlopen，iOS app 里没有可 dlopen 的引擎库）。`nsgo build -target ios`（非 embed，`ios.go:125`）的 Go app 不带 bundled/dev tag 时不传 `-tags`，`GOFLAGS` 能生效，但 msime 走的是 `-embed`。绕行办法见下面的 NSGo 缺口；engine-go 后来采用了其中第一种，见下一节。

### (4) 过渡期：从 `libmsime_host_api.a` 解析 `msime_engine_*`

各 iOS staticlib 的全局定义（`nm -g`）：

```
== libmsime_host_api.a    T_msime_engine=0  T_msime_client=297 T_sqlite3=284 members=1127
== libspike_dual_export.a T_msime_engine=38 T_msime_client=3   T_sqlite3=284 members=618
== libmsime_engine.a      T_msime_engine=38 T_msime_client=0   T_sqlite3=284 members=617
```

`hosts/host_transition.c` 同时调 `msime_core_call`（Go archive）和 `msime_client_call`（host-api），相当于过渡期的 MSIMEApp。iOS 设备链接（输出同上，取自 `build-all.sh`）：

```
A  $ ... -o out/tA hosts/host.c out/ios-arm64/libcore.a target/wp0e/out/aarch64-apple-ios/libspike_dual_export.a -framework Foundation -framework CoreFoundation -framework Security -lresolv
   exit=0 size=20196056 bytes, warnings=0, T _msime_engine_*=38
B  $ ... -o out/tB hosts/host_transition.c out/ios-arm64/libcore.a target/wp0e/out/aarch64-apple-ios/libmsime_host_api.a target/wp0e/out/aarch64-apple-ios/libmsime_engine.a ... -framework SystemConfiguration -lc++
   exit=0 size=81315864 bytes, warnings=0, T _msime_engine_*=38
C  $ ... -o out/tC hosts/host_transition.c out/ios-arm64/libcore.a target/wp0e/out/aarch64-apple-ios/libmsime_host_api.a ... -framework SystemConfiguration -lc++
   Undefined symbols for architecture arm64:
     "_msime_engine_last_error", referenced from: ...   (38 个 _msime_engine_* 全部未定义)
   clang: error: linker command failed with exit code 1 (use -v to see invocation)
   exit=1
D  $ ... -o out/tD hosts/host.c out/ios-arm64/libcore.a target/wp0e/out/aarch64-apple-ios/libspike_dual_export.a target/wp0e/out/aarch64-apple-ios/libmsime_engine.a ...
   exit=0 size=20196056 bytes, warnings=0, T _msime_engine_*=38
A-sim $ xcrun --sdk iphonesimulator clang ... -target arm64-apple-ios15.0-simulator -o out/tA-sim hosts/host.c out/ios-sim-arm64/libcore.a target/wp0e/out/aarch64-apple-ios-sim/libspike_dual_export.a ...
   exit=0 size=20354872 bytes, warnings=0, T _msime_engine_*=38
```

链接器在 B 里没有报 duplicate symbol，所以要数链接结果里每个 crate 有几份。Rust 用 v0 符号修饰，每个 crate 的实例带一个 `Cs<disambiguator>_` 前缀，数链接后可执行文件里文本符号（`nm` 的 T/t）中不同的 disambiguator：

```
$ nm out/tX | awk '$2 ~ /[Tt]/ {print $3}' > out/tX.syms
$ grep -oE "Cs[0-9A-Za-z]+_[0-9]+<crate>([^_a-z]|$)" out/tX.syms | sed -E 's/_[0-9]+<crate>.*//' | sort -u
tA msime_engine: Csd4ozAVINPtd
tA rusqlite:     Csau2o3kIZdkY
tB msime_engine: Csd4ozAVINPtd Csh4xIgDw9LMO
tB rusqlite:     Csau2o3kIZdkY Csbe0mWVSn3PR
tD msime_engine: 1, rusqlite: 1
```

| 链接 | msime_engine | msime_engine_capi | rusqlite | libsqlite3_sys | std / core / alloc | `_sqlite3_open_v2` 定义 |
|---|---|---|---|---|---|---|
| A：Go archive + 双导出 staticlib | 1 | 1 | 1 | 1 | 1 / 1 / 1 | 1 |
| B：+ 今天的 host-api + libmsime_engine.a | **2** | 1 | **2** | 1 | 1 / 1 / 1 | 1 |
| D：+ 双导出 staticlib + libmsime_engine.a | 1 | not counted | 1 | not counted | not counted | not counted |

解读：

- A 说明 2.4 节的做法成立：engine-go 的静态变体不需要知道符号来自哪个库，只要 app 链接的那个 staticlib 导出 38 个 `msime_engine_*`，archive 就解析到它，进程里只有一份引擎。
- B 是「过渡期再加一份 `libmsime_engine.a`」的情形：ld64 按需从 archive 取成员，同名的 C 符号（`sqlite3_*`、`msime_engine_*`）取先遇到的那份，所以既不报重复定义，C 的 SQLite 也只有一份；但 host-api 依赖的 `msime-engine`、`rusqlite` 与 engine-capi 依赖的是不同的 crate 实例（disambiguator 不同，即特性组合不同），两份 Rust 代码都被链进来，各自有一套静态缓存、学习写线程和锁。B 的可执行文件 81.3 MB，A 是 20.2 MB，差值里既有 host-api 自己的代码，也有这第二份引擎。这比 duplicate symbol 更糟：构建通过，运行时两个引擎各写各的。需要在构建脚本里检查（例如数 `msime_engine` 的 disambiguator 必须是 1），而不是指望链接器。
- D：双导出库在前时，`libmsime_engine.a` 的成员一个都没被取用，crate 实例相同（同一工作区、同一特性组合），没有第二份。
- C：今天的 `libmsime_host_api.a` 还没有依赖 engine-capi，所以 P1 之前 iOS 的静态变体只能链一份 `libmsime_engine.a`，等 host-api 按 2.4 节转出 `msime_engine_*` 后再换。

### iOS 不带 tag 也选静态变体

因为上面那个缺口，静态变体的选择条件改成 `cgo && (msime_engine_static || ios)`（`load_cgo.go`、`load_cgo_test.go`），两个 purego 文件用它的精确否定：`load_unix.go` 是 `(darwin || linux) && !(cgo && (msime_engine_static || ios))`，`load_windows.go` 是 `!(cgo && (msime_engine_static || ios))`。`ios` tag 在 GOOS=ios 时由 Go 设上，nsgo 的 Mac Catalyst 切片（GOOS=darwin）由 nsgo 自己加（`embed.go:244`），所以 nsgo 的五个切片都选静态变体；GOOS=ios 不能不带 cgo 构建（`go vet` 报 `ios/arm64 requires external (cgo) linking, but cgo is not enabled`），所以 iOS 上的构建总是静态变体。Android `:core` 照旧由自己的构建脚本传 `-tags msime_engine_static`。代价是 iOS 上再也选不到 purego 变体，而它在 iOS app 里本来就没有可 dlopen 的库。

`go list -f 'go={{.GoFiles}} cgo={{.CgoFiles}} test={{.TestGoFiles}}' .`（`GOTOOLCHAIN=go1.26.0`，在 `crates/engine-capi/go` 里；`abi.go constants.go library.go options.go session.go` 每行都有，下面省略，测试里 `engine_test.go layout_test.go` 也每行都有）：

| 环境 | loader | 测试额外的文件 |
|---|---|---|
| `GOOS=ios GOARCH=arm64 CGO_ENABLED=1` | cgo=`load_cgo.go` | `load_cgo_test.go` |
| 同上加 `GOFLAGS=-tags=msime_engine_static` | cgo=`load_cgo.go` | `load_cgo_test.go` |
| `GOOS=ios GOARCH=arm64 CGO_ENABLED=1 GOFLAGS=-tags=nsgoembed`（nsgo 设备切片的 tag） | cgo=`load_cgo.go` | `load_cgo_test.go` |
| `GOOS=ios GOARCH=amd64 CGO_ENABLED=1` | cgo=`load_cgo.go` | `load_cgo_test.go` |
| `GOOS=darwin GOARCH=arm64 CGO_ENABLED=1 GOFLAGS=-tags=ios,nsgoembed`（nsgo Catalyst 切片的 tag） | cgo=`load_cgo.go` | `load_cgo_test.go` |
| `GOOS=android GOARCH=arm64 CGO_ENABLED=1 GOFLAGS=-tags=msime_engine_static` | cgo=`load_cgo.go` | `load_cgo_test.go` |
| `GOOS=darwin GOARCH=arm64 CGO_ENABLED=1 GOFLAGS=-tags=msime_engine_static` | cgo=`load_cgo.go` | `load_cgo_test.go` |
| `GOOS=darwin GOARCH=arm64` 与 `amd64`，`CGO_ENABLED=0` | go=`load_unix.go` | 无 |
| `GOOS=darwin GOARCH=arm64 CGO_ENABLED=1`（不带 tag） | go=`load_unix.go` | 无 |
| `GOOS=linux GOARCH=amd64` 与 `arm64`，`CGO_ENABLED=0` | go=`load_unix.go` | 无 |
| `GOOS=windows GOARCH=amd64` 与 `arm64`，`CGO_ENABLED=0` | go=`load_windows.go` | 无 |
| `GOOS=android GOARCH=arm64 CGO_ENABLED=1`（不带 tag） | go=`load_unix.go` | 无 |

`CGO_ENABLED=0 go vet .` 在 darwin、linux、windows 的 amd64 和 arm64 上带不带 `-tags msime_engine_static` 都通过（带 tag 时选 purego，见上文「engine-go 的改动」最后一条）。`GOOS=ios GOARCH=arm64 CGO_ENABLED=1 CC="<iphoneos clang> -isysroot <iPhoneOS27.2.sdk> -target arm64-apple-ios15.0" go vet .` 带不带 tag 都通过；同样环境的 `go test -c` 两种都在最终链接报 `ld: library 'msime_engine' not found`，链接命令里有 `-lmsime_engine`，即不带 tag 也编成了静态变体（没给 `-L`，这一步本来就该失败）。

purego 变体的测试，库是 Studio 上 `rbuild --pull target/debug/libmsime_engine_capi.dylib -- env CARGO_PROFILE_DEV_STRIP=none cargo build -p msime-engine-capi`（run 20261116-032229，exit 0）拉回的未裁剪 dylib：

```
$ export MSIME_ENGINE_LIB=<worktree>/target/debug/libmsime_engine_capi.dylib
$ TMPDIR=$(mktemp -d) CGO_ENABLED=0 go test -count=1 -v ./...
(24 tests PASS, 0 FAIL, 0 SKIP)
ok  	msime/engine-go	1.626s
$ TMPDIR=<same> CGO_ENABLED=0 go test -count=1 -race -v ./...
(24 tests PASS, 0 FAIL, 0 SKIP)
ok  	msime/engine-go	2.069s
$ TMPDIR=<same> CGO_ENABLED=1 go test -count=1 -race ./...   (darwin 带 cgo 不带 tag，仍是 purego)
ok  	msime/engine-go	2.078s
```

静态变体在 macOS 上的对照，库是 Studio 镜像里 `target/aarch64-apple-darwin/release/libmsime_engine_capi.a`（43469616 字节，与上文 Rust 产物表里的 darwin 库同大小）复制成临时目录里的 `libmsime_engine.a`：

```
$ TMPDIR=$(mktemp -d) CGO_ENABLED=1 CGO_LDFLAGS=-L<dir> go test -count=1 -v -tags msime_engine_static ./...
(27 tests PASS, 0 FAIL, 0 SKIP)
ok  	msime/engine-go	1.104s
$ ... go test -count=1 -race -tags msime_engine_static ./...
ok  	msime/engine-go	2.151s
```

nsgo 构建：测试 app 在 `mktemp -d` 的目录里（测完删除），`nsgo.yaml`（name CoreEmbed），`main.go` 是 `nsgo.Run` 的一个 `core.Text`，`core.go` 带 `import "C"`、`//export msime_core_call`（`msimeengine.Open(os.Executable())` 后回 ABI）和 `//export msime_core_string_free`，不带任何 build tag 文件；`replace msime/engine-go` 一次指向改动后的工作树，一次指向 `git archive HEAD`（648895b，改动前）解出的副本，命令都是不设 `GOFLAGS` 的 `GOTOOLCHAIN=go1.26.0 go tool nsgo build -embed -target ios`：

```
$ go tool nsgo build -embed -target ios        (改动后)
  ✓ built ios (17.1s, 49.6 MB)
$ go tool nsgo build -embed -target ios        (改动前的 engine-go)
  ✓ built ios (3.1s, 49.6 MB)
```

| 切片（`libCoreEmbed.a`） | 架构 | 改动前 `U _msime_engine_*` | 改动后 `U _msime_engine_*` | 改动后大小（字节） |
|---|---|---|---|---|
| ios-arm64 | arm64 | 0 | 38 | 10624312 |
| ios-arm64_x86_64-simulator | arm64、x86_64 | 0 | 38、38 | 20693184 |
| ios-arm64_x86_64-maccatalyst | arm64、x86_64 | 0 | 38、38 | 20679016 |

改动后三个切片都还有 `T _msime_core_call` 和 `T _NSGoStart`。数法：`nm -g <slice> | grep -c ' U _msime_engine_'`，胖 archive 按 `nm -g -arch <arch>` 每个架构数去重后的名字。改动后的 archive 每个架构大约大 6–7 KB（设备 7200 字节，两个胖切片 12784、12968 字节），即 `load_cgo.go` 的 cgo 对象（符号表和查找函数）换下了 `load_unix.go`。两次构建的耗时不可比：改动后那次先跑，cgo 的构建缓存是冷的。

最终链接（设备切片），引擎库是 Studio 镜像里的 `target/aarch64-apple-ios/release/libmsime_engine_capi.a`（43181008 字节，`LC_BUILD_VERSION` `platform 2 minos 27.1`：这份不是上文 `IPHONEOS_DEPLOYMENT_TARGET=15.0` 的 `target/wp0e` 产物，那个目录已不在了）复制成 `libmsime_engine.a`；Swift 宿主调 `msime_core_call`，手写头文件声明它：

```
$ xcrun --sdk iphoneos swiftc -target arm64-apple-ios15.0 -import-objc-header core.h main.swift -L $X/ios-arm64 -lCoreEmbed -L <dir> -lmsime_engine -framework UIKit -framework Foundation -framework CoreFoundation -framework Security -lresolv -o host-ios-arm64
exit=0 size=26261936 bytes, T _msime_engine_*=38, U _msime_engine_*=0, warnings=1
$ (同上，不带 -L <dir> -lmsime_engine)
ld: symbol(s) not found for architecture arm64   (38 个 "_msime_engine_*" 列为 undefined)
exit=1
```

那一条警告是 `object file (libmsime_engine.a[225](...-sqlite3.o)) was built for newer 'iOS' version (27.1) than being linked (15.0)`：这份库构建时没设 `IPHONEOS_DEPLOYMENT_TARGET=15.0`，与选择条件无关。宿主只链接，没有在设备或模拟器上运行（not checked）。

## NSGo 缺口（给主会话查重后统一提交）

1. **`nsgo build` 不能给 app 加 build tag**。现象：`-embed` 时 nsgo 总是传 `-tags nsgoembed`（Catalyst 为 `ios,nsgoembed`），覆盖 `GOFLAGS` 里的 `-tags`，app 的依赖按 tag 选实现（这里是 engine-go 的 `msime_engine_static`）在 nsgo 构建里无法打开。位置：`cmd/nsgo/build.go:451`（`tags := extra.tags`）到 `:498`（`args = append(args, "-tags", ...)`），`cmd/nsgo/embed.go:239,244`；上游 main `ec83a11` 的 `build.go:451-501` 相同。复现：上面「build tag 进不了 nsgo 的构建」一节。建议：nsgo.yaml 加 `build.tags`（或命令行 `-tags`），与 nsgo 自己的 tag 合并；`smallJSON` 的 `go list`（`build.go:542`）也要带上。绕行：engine-go 的选择条件在 iOS 上可以改成 `cgo && (msime_engine_static || ios)`（GOOS=ios 和 Catalyst 切片都满足 `ios`），代价是 iOS 上再也不能用 purego 变体；或者 msime 不经 nsgo、自己照 `embed.go:204-300` 调 `go build -buildmode=c-archive`。engine-go 已采用第一种绕行（见「iOS 不带 tag 也选静态变体」），nsgo 支持 app 的 tag 以后仍可保留：iOS 上 purego 变体本来就不能用。
2. **`-embed -dynamic` 只导出 `NSGoStart`**，app 主包里额外的 `//export` 被隐藏（`embed.go:261` 的 `-Wl,-exported_symbol,_NSGoStart` 加 `-dead_strip`）。静态 archive 保留它们，所以 msime 用静态的就不受影响；只在需要动态框架时才是缺口。建议：导出主包所有 `//export` 符号，或给一个导出列表。
3. **`-embed` 的切片固定为五个**（`embed.go:181-183`），没有参数可以去掉 Mac Catalyst；cgo 头文件被删（`embed.go:252`），app 的额外导出要手写头文件。这两点设计已知（0.2 第 3 条、「风险」第 6 条），对 msime 只是多花构建时间（五个切片一次冷构建共 23.8 秒，Catalyst 单独的耗时没有测），不阻断。
4. **`-embed` 覆盖 `CGO_LDFLAGS`/`CGO_CFLAGS`**（`embed.go:238` 把它们设成 SDK 和 target 标志），用户传的 `-L` 进不去。对 c-archive 没有影响（dynimport 失败会被 go 命令容忍，库在宿主最终链接时解析），记录在此是因为它会让依赖库路径的 cgo 包以为自己链接过了。

## not checked

- iOS 设备、iOS 模拟器上的运行：只链接，没有启动模拟器或真机。
- Mac Catalyst 上带引擎的运行：Studio 没有 `aarch64-apple-ios-macabi` 目标；改用 `ios` 选择后 Catalyst 切片的 archive 也引用 38 个 `msime_engine_*`，但没有可链接的 macabi 引擎库。
- 16 KB 页的 Android 设备或 `_ps16k` 模拟器镜像：模拟器是 4 KB 页，只核对了 ELF 对齐。
- Android 上经 JNI、在 `:core` 服务进程里加载（WP0-F）。
- 带 `onnx-rerank` 的 host-api、release 以外的配置、链接期 LTO。
- Linux 和 Windows：工作包不涉及。
