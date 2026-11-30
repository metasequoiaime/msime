# WP0-D：cdylib/staticlib 能否同时转出 engine-capi 的 `msime_engine_*` 和自己的 `msime_client_*`

设计 2.4 节的过渡期规则要求 `libmsime_host_api` 和 `libmsime_settings_host` 依赖 engine-capi 的 rlib、同时导出两套符号，engine-go 和宿主在一个进程里只用这一份库。本测量回答两件事：不在导出方写任何转发代码时，38 个 `msime_engine_*` 能不能从 cdylib 导出、在 staticlib 里有定义；两套符号是否落到同一份引擎上。

## 结论

| 平台 / 目标 | 构建方式 | cdylib 导出 38 个 `msime_engine_*` | staticlib 定义 38 个 `msime_engine_*` | 同一引擎（engine-go 往返 + 交叉调用） |
|---|---|---|---|---|
| macOS，aarch64-apple-darwin，dev | Studio 上 rbuild，拉回本机 | 是，原样可用 | 是 | 通过（本机 dyld） |
| macOS，aarch64-apple-darwin，release | Studio 上 rbuild | 是 | 是 | 往返未跑；C 程序静态链接通过 |
| Linux，aarch64-unknown-linux-gnu，dev | Studio 上 Docker 容器（macOS 上的 Linux VM，OrbStack 内核） | 是，原样可用 | 是 | 通过（glibc 的 dlopen） |
| Windows，x86_64-pc-windows-gnu，dev | Studio 上 mingw-w64 交叉编译 | 是，原样可用（PE 导出表） | 是 | Wine 10 下通过；真实 Windows not checked |
| iOS，aarch64-apple-ios，dev | Studio 上 rbuild | 是 | 是 | not checked |
| Android，aarch64-linux-android，dev | Studio 上 NDK 28.2 clang | 是 | 是 | not checked |

三个桌面平台都**原样可用**：spike crate 只依赖 `msime-engine-capi`（rlib），没有 `-C link-args`、导出列表、`.def`、version script 或转发函数，导出的 `msime_engine_*` 名单与 `crates/engine-capi/include/msime_engine.h` 的 38 个函数逐个相同。所以设计 2.4 节写的退路（脚本生成 `#[no_mangle]` 转发函数）在这些目标上不需要，本次也没有去试。

两套符号落在同一份引擎上：engine-go 通过 `msime_engine_*` 建的会话，可以经 `msime_client_spike_key_char` 继续打字，engine-go 随后读到的状态反映这些键；经 `msime_client_*` 调用留下的线程局部错误，经 `msime_engine_last_error` 在同一线程读回；客户端代码调用的 `msime_engine_key_char` 地址与加载器解析出的导出地址相同。

not checked（没有机器或交叉目标，不推断）：

- x86_64-pc-windows-msvc 和 i686-pc-windows-msvc：Studio 装了这两个 rustup 目标，但没有 `link.exe`/`lld-link`、Windows SDK 和 `cl.exe`，bundled SQLite 也编不了，cdylib 链接不了。
- i686-pc-windows-gnu：Studio 没装这个 rustup 目标。32 位 TIP 只需要 `msime_engine.dll`（设计 10.1 问题 3），不走双导出，影响小。
- x86_64 Linux：容器是 arm64；Studio 上没有 amd64 的 Rust 镜像，没有拉新镜像。
- 真实 Windows 的 PE 加载器：只在 Wine 里跑过往返。PE 导出表本身用 llvm-objdump 读过。
- Linux 和 Windows 的 release 构建、aarch64-unknown-linux-ohos。
- 链接期 LTO（工作区 `profile.release` 没开 LTO，产品构建本来也不用）。

## 被测的 crate

`crates/spike-dual-export`：`crate-type = ["cdylib", "staticlib"]`，唯一依赖是 `msime-engine-capi = { path = "../engine-capi" }`，只加进工作区 `members`，不加进 `default-members`。它自己的 `#[no_mangle]` 函数有三个，都是为了让宿主能从客户端符号那一侧摸到引擎：

- `msime_client_spike_engine_abi_version()`：调 `msime_engine_capi::msime_engine_abi_version()`。
- `msime_client_spike_engine_key_char_address()`：返回客户端代码调用的 `msime_engine_key_char` 的地址。
- `msime_client_spike_key_char(session, character, flags, result)`：转给 `msime_engine_capi::msime_engine_key_char`。

源码里没有任何地方提到要导出那 38 个函数。往返程序在 `crates/spike-dual-export/go`（模块 `msime/spike-dual-export`，`replace msime/engine-go => ../../engine-capi/go`，依赖只有 engine-go 已经用的 `github.com/ebitengine/purego v0.11.2`）。

## 环境

- 编译机（Studio）：macOS 27.2.1（26B131），arm64，Xcode 27.1（27A9275），`rustc 1.97.1 (8bab26f4f 2026-07-14)`，`cargo 1.97.1 (c980f4866 2026-06-30)`，`x86_64-w64-mingw32-gcc (GCC) 16.2.0`，Homebrew LLVM 23.1.1 的 `llvm-nm`，Docker Engine - Community 29.8.2（OrbStack）。
- 本机：macOS 27.2（26B123），Xcode 27.2（27B52），Apple clang 21.0.0，`go version go1.26.0 darwin/arm64`，Homebrew LLVM 23.1.3 的 `llvm-objdump`。
- Linux：镜像 `msime-linux-build-gate:10675867e6cf`（仓库 `platforms/linux/tests/tools/Dockerfile.build-gate`，基于 `rust:1.97.1-bookworm`，arm64，Studio 上已有，没有拉新镜像），`uname -srm` 为 `Linux 7.2.12-orbstack-00394-gbecdd6130068 aarch64`，Debian 12，GNU nm 2.40。**这些数字来自 macOS 上的 Linux VM，不是 Linux 实机。**
- Wine：镜像 `msime-wine:local`（`platforms/windows/wine/Dockerfile`，amd64，在 arm64 上模拟），`wine-10.0 (Debian 10.0~repack-6)`。

## 测量

### macOS dev（工作包的 verify 命令）

```
$ rbuild --pull target/debug/libspike_dual_export.dylib -- cargo build -p spike-dual-export
   Compiling spike-dual-export v0.0.0 (/Volumes/Workspace/rbuild/msime-nsgo-gocore-be61ad5b/crates/spike-dual-export)
    Finished `dev` profile [unoptimized] target(s) in 1.91s
rbuild: 20261115-205648  exit 0      0m02s  crates 2
rbuild: pulled target/debug/libspike_dual_export.dylib
$ nm -gU target/debug/libspike_dual_export.dylib | grep -c '_msime_engine_'
38
$ nm -gU target/debug/libspike_dual_export.dylib
00000000000008c0 T _msime_client_spike_engine_abi_version
00000000000008d4 T _msime_client_spike_engine_key_char_address
00000000000008e0 T _msime_client_spike_key_char
000000000005a304 T _msime_engine_abi_version
0000000000039d94 T _msime_engine_candidate_get
0000000000039de8 T _msime_engine_candidate_key
0000000000039e2c T _msime_engine_clear_position
000000000005a30c T _msime_engine_close_databases
0000000000039e68 T _msime_engine_command
0000000000039eac T _msime_engine_expand_candidates
0000000000039ee4 T _msime_engine_finish
0000000000039f20 T _msime_engine_fix_position
000000000005a338 T _msime_engine_flush_learning
0000000000039f68 T _msime_engine_key_char
0000000000039fbc T _msime_engine_key_punct
000000000005a370 T _msime_engine_last_error
000000000003a000 T _msime_engine_pin
000000000005a39c T _msime_engine_preload_model
000000000005a408 T _msime_engine_prepare_runtime
000000000005a468 T _msime_engine_prepare_runtime_for
000000000005a4d4 T _msime_engine_release_caches
000000000003a03c T _msime_engine_remove
000000000003a078 T _msime_engine_reset_context
000000000005a500 T _msime_engine_reset_learning
000000000005a538 T _msime_engine_reset_learning_for
000000000003a0a4 T _msime_engine_select
000000000003a0e0 T _msime_engine_select_edge
000000000003a190 T _msime_engine_session_free
000000000003a1c8 T _msime_engine_session_new
000000000003a21c T _msime_engine_set_caret
000000000003a254 T _msime_engine_set_int
000000000005a578 T _msime_engine_set_log_callback
000000000003a298 T _msime_engine_set_string
000000000003a2ec T _msime_engine_state_get
000000000003a324 T _msime_engine_state_json
000000000005a5bc T _msime_engine_string_free
000000000003a35c T _msime_engine_switch_scheme
000000000005a630 T _msime_engine_user_dict_edit
000000000005a684 T _msime_engine_user_dict_list
000000000005a6f0 T _msime_engine_user_dict_validate
000000000005a744 T _msime_engine_version
```

dylib 一共导出 41 个符号，正好是 38 + 3，没有别的。与头文件比对（`/tmp/wp0d-header.txt` 由 `grep -o 'msime_engine_[a-z_0-9]*(' crates/engine-capi/include/msime_engine.h | tr -d '(' | sort -u` 得到，38 行）：

```
$ nm -gU target/debug/libspike_dual_export.dylib | awk '{print $3}' | grep '^_msime_engine_' | sed 's/^_//' | sort > /tmp/wp0d-dylib.txt
$ diff /tmp/wp0d-header.txt /tmp/wp0d-dylib.txt && echo IDENTICAL
IDENTICAL
$ nm -g target/debug/libspike_dual_export.a | grep ' T _msime_engine_' | wc -l
38
$ nm -g target/debug/libspike_dual_export.a | grep ' T _msime_client'
0000000000000000 T _msime_client_spike_engine_abi_version
0000000000000014 T _msime_client_spike_engine_key_char_address
0000000000000020 T _msime_client_spike_key_char
$ nm -g target/debug/libspike_dual_export.a | grep ' T _msime_engine_' | awk '{print $3}' | sed 's/^_//' | sort | diff /tmp/wp0d-header.txt - && echo STATIC_IDENTICAL
STATIC_IDENTICAL
```

staticlib 里每个 `_msime_*` 只有一处全局定义（41 个名字各出现一次）。

`cargo clippy -p spike-dual-export --all-targets -- -D warnings`（rbuild，run 20261115-204750）退出 0。

### macOS：engine-go 往返

工作区的 dev 配置（`debug = 0`）让 Cargo 剥掉调试信息，本机 dyld 拒绝加载上面 verify 命令产出的 dylib，这与双导出无关，engine-go 的 README 已经写过（`crates/engine-capi/go/README.md`，Build the library 一节）：

```
$ cd crates/spike-dual-export/go
$ GOTOOLCHAIN=go1.26.0 CGO_ENABLED=0 timeout 120 go run . -lib /Users/e-hu/worktrees/msime-nsgo-gocore/target/debug/libspike_dual_export.dylib
FAIL: msimeengine: load /Users/e-hu/worktrees/msime-nsgo-gocore/target/debug/libspike_dual_export.dylib: dlopen(/Users/e-hu/worktrees/msime-nsgo-gocore/target/debug/libspike_dual_export.dylib, 0x0006): tried: '/Users/e-hu/worktrees/msime-nsgo-gocore/target/debug/libspike_dual_export.dylib' (mis-aligned LINKEDIT string pool, fileOffset=0x0127F5CC), '/System/Volumes/Preboot/Cryptexes/OS/Users/e-hu/worktrees/msime-nsgo-gocore/target/debug/libspike_dual_export.dylib' (no such file), '/Users/e-hu/worktrees/msime-nsgo-gocore/target/debug/libspike_dual_export.dylib' (mis-aligned LINKEDIT string pool, fileOffset=0x0127F5CC)
exit status 1
```

按 README 的做法不剥：

```
$ rbuild --pull target/debug/libspike_dual_export.dylib -- env CARGO_PROFILE_DEV_STRIP=none cargo build -p spike-dual-export
    Finished `dev` profile [unoptimized] target(s) in 1.90s
rbuild: 20261115-204639  exit 0      0m02s  crates 2
rbuild: pulled target/debug/libspike_dual_export.dylib
$ nm -gU target/debug/libspike_dual_export.dylib | grep -c '_msime_engine_'
38
$ cd crates/spike-dual-export/go
$ GOTOOLCHAIN=go1.26.0 CGO_ENABLED=0 timeout 120 go run . -lib /Users/e-hu/worktrees/msime-nsgo-gocore/target/debug/libspike_dual_export.dylib
engine-go opened /Users/e-hu/worktrees/msime-nsgo-gocore/target/debug/libspike_dual_export.dylib: abi 0x10001, version 0.1.2
engine-go key_char round trip: typed nihao, preedit "ni'hao", first candidate "你好", select committed "你好"
msime_engine_key_char: exported at 0x14d65df68, called by the client code at 0x14d65df68
msime_client_spike_key_char typed "ma" into the engine-go session; msime_engine_state_get reads editing text "ma"
msime_client_spike_key_char(0x01) returned 1; msime_engine_last_error on the same thread: "key_char takes one printable ASCII character or Tab"
PASS
```

程序做的事（`crates/spike-dual-export/go/main.go`）：

1. 在新的临时目录里用 `python3 crates/engine-capi/tests/fixture/make_fixture.py` 建夹具词库（退出时删掉），`msimeengine.Open` 加载 spike 库，`PrepareRuntime`、`NewSession`（quanpin），`KeyChar` 打 `nihao`，读 `State` 和 `Candidates`，`Select` 第 0 行，要求上屏 `你好`。这是工作包 done 的第二条。
2. 用 `purego.Dlopen`（Windows 上用 `syscall.LoadLibrary`）再开一次同一个文件，查出三个 `msime_client_spike_*` 和 `msime_engine_last_error`、`msime_engine_key_char`。客户端代码调用的 `msime_engine_key_char` 地址等于导出地址。
3. 读出 engine-go 会话的句柄（engine-go 不导出它，程序用 `reflect` 读私有字段），经 `msime_client_spike_key_char` 打 `ma`，再用 engine-go 的 `State` 读到 `ma`。
4. 锁住 OS 线程，经 `msime_client_spike_key_char` 送一个非法字符 0x01，返回 1（`MSIME_ENGINE_INVALID_ARGUMENT`），再经导出的 `msime_engine_last_error` 读到这次失败的说明。

第 3、4 步各自要求只有一份引擎：会话句柄指向的 `msime_engine_session` 被两侧的代码当成同一个类型、同一把锁来用；`last_error` 是 engine-capi 的线程局部变量，两份拷贝的话第 4 步读到的是空串。

### macOS release、iOS、Android

```
$ rbuild --pull target/release/libspike_dual_export.a -- bash crates/spike-dual-export/scripts/apple-and-android.sh
llvm-nm, compatible with GNU nm
Homebrew LLVM version 23.1.1
    Finished `release` profile [optimized] target(s) in 43.32s
== aarch64-apple-darwin release: shared exports msime_engine_ 38, msime_client_ 3; static defines msime_engine_ 38, msime_client_ 3
   shared library exports match the header
   static library defines match the header
    Finished `dev` profile [unoptimized] target(s) in 12.98s
== aarch64-apple-ios debug: shared exports msime_engine_ 38, msime_client_ 3; static defines msime_engine_ 38, msime_client_ 3
   shared library exports match the header
   static library defines match the header
    Finished `dev` profile [unoptimized] target(s) in 13.13s
== aarch64-linux-android debug: shared exports msime_engine_ 38, msime_client_ 3; static defines msime_engine_ 38, msime_client_ 3
   shared library exports match the header
   static library defines match the header
rbuild: 20261115-205343  exit 0      1m12s  crates 238
rbuild: pulled target/release/libspike_dual_export.a
```

（输出里去掉了 `Compiling` 行。）Android 用 `~/Library/Android/sdk/ndk/28.2.13676358` 的 `aarch64-linux-android26-clang` 链接。

### macOS：C 程序静态链接 staticlib

`crates/spike-dual-export/scripts/static-link-check.c` 同时引用 `msime_engine_abi_version`、`msime_engine_key_char` 和两个 `msime_client_spike_*`，相当于 iOS app 链接 `libmsime_host_api.a`、engine-go 的 cgo 静态变体引用 `msime_engine_*` 的情形。在本机用 release 的 `.a` 链接（Apple clang 21.0.0，clang-2100.4.1.1；`$D` 是 `mktemp -d`，测完删掉）。`msime_engine_key_char` 在 engine-capi 的 `cgu.11` 目标文件里，`msime_client_spike_key_char` 在 spike 自己的 `cgu.0` 里：

```
$ clang -Wall -Werror -o $D/static-link-check crates/spike-dual-export/scripts/static-link-check.c target/release/libspike_dual_export.a && $D/static-link-check
abi: engine 0x10001, client 0x10001
msime_engine_key_char: linked at 0x1045ecc64, called by the client code at 0x1045ecc64
$ nm $D/static-link-check | grep -c ' T _msime_engine_'
38
$ clang -Wall -Werror -Wl,-dead_strip -o $D/static-link-check-dead crates/spike-dual-export/scripts/static-link-check.c target/release/libspike_dual_export.a && $D/static-link-check-dead
abi: engine 0x10001, client 0x10001
msime_engine_key_char: linked at 0x104429f0c, called by the client code at 0x104429f0c
$ nm $D/static-link-check-dead | grep ' T _msime_'
0000000100000898 T _msime_client_spike_engine_abi_version
000000010000089c T _msime_client_spike_engine_key_char_address
00000001000015b4 T _msime_engine_abi_version
0000000100001f0c T _msime_engine_key_char
$ nm -A target/release/libspike_dual_export.a | grep ' T _msime_engine_key_char$\| T _msime_client_spike_key_char$'
target/release/libspike_dual_export.a:spike_dual_export.spike_dual_export.3d8955b8b6c9dce9-cgu.0.rcgu.o: 0000000000000010 T _msime_client_spike_key_char
target/release/libspike_dual_export.a:msime_engine_capi.msime_engine_capi.b1a10c75f97fe213-cgu.11.rcgu.o: 0000000000001a84 T _msime_engine_key_char
```

两次都退出 0，没有要额外加的系统库。staticlib 里 38 个函数在 engine-capi 自己的目标文件里，按普通静态链接的规则：最终程序只保留被引用到的目标文件，`-dead_strip` 之后只剩被引用的函数。对 iOS 这意味着 app 要经 engine-go 的 cgo 变体（或别的代码）引用到 `msime_engine_*`，它们才会留在 Mach-O 里；iOS 上不靠 `dlsym` 找它们，所以这不是限制。两个 Rust staticlib 同进一个 Mach-O 的问题由 WP0-E 测。

### Linux（Docker，macOS 上的 Linux VM）

Go 往返程序在本机交叉编译（`GOTOOLCHAIN=go1.26.0 CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o $D/roundtrip-linux-arm64 .`，`GOOS=windows GOARCH=amd64` 同理），用 `scp` 放到 Studio 镜像目录的 `target/wp0d/`。

```
$ rbuild bash crates/spike-dual-export/scripts/linux-in-docker.sh msime-linux-build-gate:10675867e6cf
== environment
Linux 7.2.12-orbstack-00394-gbecdd6130068 aarch64
PRETTY_NAME="Debian GNU/Linux 12 (bookworm)"
rustc 1.97.1 (8bab26f4f 2026-07-14)
GNU nm (GNU Binutils for Debian) 2.40
    Updating crates.io index
    Updating git repository `https://github.com/utilityai/llama-cpp-rs.git`
    Updating git submodule `https://github.com/ggml-org/llama.cpp`
    Updating git repository `https://github.com/ahkohd/tauri-nspanel`
    Finished `dev` profile [unoptimized] target(s) in 58.12s
== header functions: 38
== nm -D --defined-only libspike_dual_export.so (T symbols named msime_*)
msime_client_spike_engine_abi_version
msime_client_spike_engine_key_char_address
msime_client_spike_key_char
msime_engine_abi_version
msime_engine_candidate_get
msime_engine_candidate_key
msime_engine_clear_position
msime_engine_close_databases
msime_engine_command
msime_engine_expand_candidates
msime_engine_finish
msime_engine_fix_position
msime_engine_flush_learning
msime_engine_key_char
msime_engine_key_punct
msime_engine_last_error
msime_engine_pin
msime_engine_preload_model
msime_engine_prepare_runtime
msime_engine_prepare_runtime_for
msime_engine_release_caches
msime_engine_remove
msime_engine_reset_context
msime_engine_reset_learning
msime_engine_reset_learning_for
msime_engine_select
msime_engine_select_edge
msime_engine_session_free
msime_engine_session_new
msime_engine_set_caret
msime_engine_set_int
msime_engine_set_log_callback
msime_engine_set_string
msime_engine_state_get
msime_engine_state_json
msime_engine_string_free
msime_engine_switch_scheme
msime_engine_user_dict_edit
msime_engine_user_dict_list
msime_engine_user_dict_validate
msime_engine_version
msime_engine_ exported: 38
so exports match the header
== nm --defined-only libspike_dual_export.a (global T symbols named msime_*)
msime_engine_ defined: 38, msime_client_ defined: 3
a defines match the header
== Go round trip
engine-go opened /source/target/wp0d/linux/debug/libspike_dual_export.so: abi 0x10001, version 0.1.2
engine-go key_char round trip: typed nihao, preedit "ni'hao", first candidate "你好", select committed "你好"
msime_engine_key_char: exported at 0xffff709cc9ac, called by the client code at 0xffff709cc9ac
msime_client_spike_key_char typed "ma" into the engine-go session; msime_engine_state_get reads editing text "ma"
msime_client_spike_key_char(0x01) returned 1; msime_engine_last_error on the same thread: "key_char takes one printable ASCII character or Tab"
PASS
rbuild: 20261115-205051  exit 0      1m01s  crates 91
```

（去掉了 `Compiling` 和 `Downloaded` 行。）容器用 `--rm`，`CARGO_HOME` 和 `CARGO_TARGET_DIR` 都在 Studio 镜像目录的 `target/wp0d/` 下。

### Windows：x86_64-pc-windows-gnu

```
$ rbuild --pull target/x86_64-pc-windows-gnu/debug/spike_dual_export.dll --pull target/x86_64-pc-windows-gnu/debug/libspike_dual_export.a --pull target/x86_64-pc-windows-gnu/debug/libspike_dual_export.dll.a -- env CARGO_TARGET_X86_64_PC_WINDOWS_GNU_LINKER=x86_64-w64-mingw32-gcc cargo build -p spike-dual-export --target x86_64-pc-windows-gnu
    Finished `dev` profile [unoptimized] target(s) in 23.14s
rbuild: 20261115-204813  exit 0      0m24s  crates 75
rbuild: pulled target/x86_64-pc-windows-gnu/debug/spike_dual_export.dll
rbuild: pulled target/x86_64-pc-windows-gnu/debug/libspike_dual_export.a
rbuild: pulled target/x86_64-pc-windows-gnu/debug/libspike_dual_export.dll.a
$ /opt/homebrew/opt/llvm/bin/llvm-objdump -p target/x86_64-pc-windows-gnu/debug/spike_dual_export.dll | sed -n '/Export Table/,/^$/p'
Export Table:
 DLL name: spike_dual_export.dll
 Ordinal base: 1
 Ordinal      RVA  Name
       1   0x1330  msime_client_spike_engine_abi_version
       2   0x1340  msime_client_spike_engine_key_char_address
       3   0x1350  msime_client_spike_key_char
       4  0x3ddf0  msime_engine_abi_version
       5  0x11e20  msime_engine_candidate_get
       6  0x11e80  msime_engine_candidate_key
       7  0x11ec0  msime_engine_clear_position
       8  0x3de00  msime_engine_close_databases
       9  0x11f00  msime_engine_command
      10  0x11f40  msime_engine_expand_candidates
      11  0x11f70  msime_engine_finish
      12  0x11fb0  msime_engine_fix_position
      13  0x3de20  msime_engine_flush_learning
      14  0x12000  msime_engine_key_char
      15  0x12050  msime_engine_key_punct
      16  0x3de50  msime_engine_last_error
      17  0x12090  msime_engine_pin
      18  0x3de80  msime_engine_preload_model
      19  0x3df00  msime_engine_prepare_runtime
      20  0x3df60  msime_engine_prepare_runtime_for
      21  0x3dfe0  msime_engine_release_caches
      22  0x120d0  msime_engine_remove
      23  0x12110  msime_engine_reset_context
      24  0x3e000  msime_engine_reset_learning
      25  0x3e030  msime_engine_reset_learning_for
      26  0x12130  msime_engine_select
      27  0x12170  msime_engine_select_edge
      28  0x12220  msime_engine_session_free
      29  0x12250  msime_engine_session_new
      30  0x122b0  msime_engine_set_caret
      31  0x122e0  msime_engine_set_int
      32  0x3e070  msime_engine_set_log_callback
      33  0x12320  msime_engine_set_string
      34  0x12370  msime_engine_state_get
      35  0x123a0  msime_engine_state_json
      36  0x3e0b0  msime_engine_string_free
      37  0x123d0  msime_engine_switch_scheme
      38  0x3e120  msime_engine_user_dict_edit
      39  0x3e180  msime_engine_user_dict_list
      40  0x3e200  msime_engine_user_dict_validate
      41  0x3e260  msime_engine_version
$ /opt/homebrew/opt/llvm/bin/llvm-objdump -p target/x86_64-pc-windows-gnu/debug/spike_dual_export.dll | sed -n '/Export Table/,/^$/p' | awk '$3 ~ /^msime_engine_/ {print $3}' | sort | diff /tmp/wp0d-header.txt - && echo DLL_IDENTICAL
DLL_IDENTICAL
$ /opt/homebrew/opt/llvm/bin/llvm-nm --defined-only target/x86_64-pc-windows-gnu/debug/libspike_dual_export.a | awk '$2=="T" && $3 ~ /^msime_engine_/ {print $3}' | sort | diff /tmp/wp0d-header.txt - && echo STATIC_IDENTICAL
STATIC_IDENTICAL
$ /opt/homebrew/opt/llvm/bin/llvm-nm --defined-only target/x86_64-pc-windows-gnu/debug/libspike_dual_export.a | awk '$2=="T" && $3 ~ /^msime_client_/'
00000000 T msime_client_spike_engine_abi_version
00000010 T msime_client_spike_engine_key_char_address
00000020 T msime_client_spike_key_char
$ /opt/homebrew/opt/llvm/bin/llvm-nm target/x86_64-pc-windows-gnu/debug/libspike_dual_export.dll.a | grep -c ' T msime_engine_'
38
```

导入库 `libspike_dual_export.dll.a` 也带全部 38 个 `msime_engine_*`，宿主按导入库链接时两套符号都能解析到这个 DLL。DLL 只导入系统 DLL（`KERNEL32`、`api-ms-win-crt-*`、`ntdll`、`USERENV`、`WS2_32`、`api-ms-win-core-synch-l1-2-0`、`bcryptprimitives`）。

Wine 下的往返（夹具由 Linux 那一步留在 `target/wp0d/fixture`，Windows 程序用 `-prebuilt` 拷进自己的临时目录）：

```
$ rbuild bash crates/spike-dual-export/scripts/windows-in-wine.sh msime-wine:local
== environment
Linux 7.2.12-orbstack-00394-gbecdd6130068 x86_64
wine-10.0 (Debian 10.0~repack-6)
error: XDG_RUNTIME_DIR is invalid or not set in the environment.
engine-go opened Z:\source\target\x86_64-pc-windows-gnu\debug\spike_dual_export.dll: abi 0x10001, version 0.1.2
engine-go key_char round trip: typed nihao, preedit "ni'hao", first candidate "你好", select committed "你好"
msime_engine_key_char: exported at 0x6ffff9a52000, called by the client code at 0x6ffff9a52000
msime_client_spike_key_char typed "ma" into the engine-go session; msime_engine_state_get reads editing text "ma"
msime_client_spike_key_char(0x01) returned 1; msime_engine_last_error on the same thread: "key_char takes one printable ASCII character or Tab"
PASS
rbuild: 20261115-205301  exit 0      0m04s
```

`XDG_RUNTIME_DIR` 那行是 Wine 在没有桌面会话的容器里打的，与被测内容无关。导出地址 `0x6ffff9a52000` 是映像基址加上导出表里 `msime_engine_key_char` 的 RVA `0x12000`。

## 对后续工作包的含义

- host-api（`crates/host-api/Cargo.toml:11`，`cdylib + staticlib + rlib`）和 settings-host（`crates/settings-host/Cargo.toml:12`，`cdylib + rlib`）加上对 `msime-engine-capi` 的依赖，就会在 macOS、Linux、Windows GNU、iOS、Android 上导出全部 38 个 `msime_engine_*`，不用写转发函数。仓库里没有给这两个库限制导出的地方（没有 `-exported_symbols_list`、version script；Windows 的 `edition_windows.py host-def` 按 DLL 的导出表原样生成 `.def`，会带上新增的 38 个）。
- MSVC 目标没测。如果 Windows 产品改用 MSVC 构建，要先在有 MSVC 工具链的机器上复测这一项。
- 在苹果平台上用 Cargo 默认 dev 配置构建的 dylib，在本机 Xcode 27.2 的 dyld 上加载失败（`mis-aligned LINKEDIT string pool`），与双导出无关；加载用的 dylib 要按 engine-go README 用 `CARGO_PROFILE_DEV_STRIP=none` 构建。
