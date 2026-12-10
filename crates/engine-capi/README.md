# msime-engine-capi

C ABI of the 水杉输入法 (Metasequoia IME) input engine: a C library (shared and static), a generated header and a pkg-config file.

Overview, integration examples and FAQ: <https://msime.app/engine/> (in Chinese).

水杉输入法输入引擎的 C 接口，符号一律以 `msime_engine_` 开头。v1 的 38 个函数包装核心层 `msime_engine::Session`，覆盖词格整句、拼写纠错、学习、个人词典和 10 个方案（全拼、双拼、五笔、日文、韩文、粤语、注音、越南文、藏文、笔画）。ABI 1.2 追加 44 个运行时函数，共 82 个导出，提供线程绑定的输入句柄、九键与网格键、触点、在线结果接缝、重排、宿主表、桌面脚本、事件 spool 和偏好读写。v1 的结构、编号和调用约定保持不变。原 v1 设计见 `.agents/notes/implemented/architecture/2026-10-29-engine-capi.md`；1.2 的内部迁移范围见下文。

头文件 [`include/msime_engine.h`](include/msime_engine.h) 由 cbindgen 从 `src/` 生成并提交，每个函数、结构体和常量的说明都在里面；这份 README 讲它们之间的约定。

## 快速上手

本分支的 ABI 1.2 仍是内部实验，尚未发布；下面的下载示例和输出来自已有的 ABI 1.1 归档，只演示兼容保留的 v1 接口。验收 1.2 时从本分支源码构建，并遵守末尾的临时 GPL 许可证范围，不把旧发布包当成已包含 82 个导出的库。

不用装 Rust，也不用克隆仓库：从 [msime-engine-capi 的发布](https://github.com/metasequoiaime/msime/releases?q=msime-engine-capi&expanded=true) 下载自己平台的归档和数据包，校验值在同一个发布的 `SHA256SUMS` 里。

| 文件 | 内容 |
| --- | --- |
| `msime-engine-capi-<版本>-linux-x86_64.tar.gz` | Linux x86_64，在 Ubuntu 22.04 上构建，需要 glibc 2.35 或更新 |
| `msime-engine-capi-<版本>-macos-universal.tar.gz` | macOS 11 起，arm64 与 x86_64 合在同一个库里。库只有 ad-hoc 签名：用浏览器下载的先 `xattr -dr com.apple.quarantine <解开的目录>` |
| `msime-engine-capi-<版本>-windows-x86_64-msvc.zip` | Windows x86_64，MSVC 工具链，链接动态 CRT：运行要有 Visual C++ 运行库，静态链接时自己的代码也用 `/MD` 编译 |
| `msime-engine-data-quanpin-<词库版本>.tar.gz`、`.zip` | 全拼、双拼的最小数据包：`msime-pinyin.db`、`msime-english.db`、`msime-bigram.bin`、`msime-trigram.bin` 和 `msime-scowl_Copyright.txt`，逐字节取自 [msime-dictionary](https://github.com/metasequoiaime/msime-dictionary) 的 `dict-v*` 发布，解开的目录就是 `resources`。**这份数据不是 MPL-2.0**：主体是 GPL-3.0，n-gram 表是 CC-BY-SA-4.0，逐项见包里的 `README.md` |

库的归档解开后是一个装好的前缀：`include/msime_engine.h`；`lib/` 里的共享库和静态库（Windows 的 DLL 在 `bin/msime_engine.dll`，导入库是 `lib/msime_engine.dll.lib`，静态库是 `lib/msime_engine.lib`）；`lib/pkgconfig/msime-engine.pc`，它的 prefix 写的是相对 `.pc` 所在目录的 `${pcfiledir}/../..`，归档解到哪里都能直接用；macOS 的共享库 install name 是 `@rpath/libmsime_engine.1.dylib`。另外有 [C 示例](examples/c/example.c) 和它的 CMakeLists.txt，以及 `LICENSE`、`licenses/`、`THIRD_PARTY_NOTICES.txt`、`SOURCE.txt`（见[二进制归档与第三方声明](#二进制归档与第三方声明)）。

下面把归档里的 C 示例编出来，在数据包上打一句全拼 `nihaoshijie`、选第一个候选上屏、冲刷学习、再读个人词典。示例的三个参数是 `resources`、`user_data`、`cache`，都要是绝对路径；后两个由库建出来。

Linux、macOS 上用 pkg-config（macOS 把归档名换成 `macos-universal` 那个）：

```sh
tar -xzf msime-engine-capi-0.1.2-linux-x86_64.tar.gz
tar -xzf msime-engine-data-quanpin-2.1.2.tar.gz
capi=$PWD/msime-engine-capi-0.1.2-linux-x86_64
export PKG_CONFIG_PATH=$capi/lib/pkgconfig
cc -o example "$capi/examples/c/example.c" $(pkg-config --cflags --libs msime-engine) -Wl,-rpath,"$capi/lib"
./example "$PWD/msime-engine-data-quanpin-2.1.2" "$PWD/user" "$PWD/cache"
```

没有 pkg-config 时直接写：`cc -o example "$capi/examples/c/example.c" -I"$capi/include" -L"$capi/lib" -lmsime_engine -Wl,-rpath,"$capi/lib"`。静态链接把 `-lmsime_engine` 换成 `"$capi/lib/libmsime_engine.a"`，再接上 `.pc` 的 `Libs.private` 列的系统库（`pkg-config --static --libs msime-engine` 打印的除 `-lmsime_engine` 以外的部分，见[构建](#构建)）。

Windows 上在 x64 的 Developer Command Prompt 里：

```bat
tar -xf msime-engine-capi-0.1.2-windows-x86_64-msvc.zip
tar -xf msime-engine-data-quanpin-2.1.2.zip
set CAPI=%CD%\msime-engine-capi-0.1.2-windows-x86_64-msvc
cl /nologo /MD /I "%CAPI%\include" "%CAPI%\examples\c\example.c" /link "%CAPI%\lib\msime_engine.dll.lib"
copy "%CAPI%\bin\msime_engine.dll" .
example.exe "%CD%\msime-engine-data-quanpin-2.1.2" "%CD%\user" "%CD%\cache"
```

每个平台也都可以用 CMake，动态和静态链接一样写，静态库要的系统库它从 `.pc` 里读：

```sh
cmake -S "$capi/examples/c" -B build -DMSIME_ENGINE_PREFIX="$capi" -DMSIME_ENGINE_LINK=static
cmake --build build --config Release
```

在 dict-v2.1.2 的数据包上，示例打出（库的版本号随发布）。「你好世界」本来就是词库里的词，学习只调它的词频，不往个人词典里加一条；在 `tests/fixture` 的最小词库上它是整句联想解出的句子，那里会读回一条个人词条：

```text
msime-engine 0.1.2, ABI 1.1
preedit: ni'hao'shi'jie (revision 11, 192 candidates)
  1. 你好世界 [ni'hao'shi'jie] source 0
  2. 你好是饥饿 [ni'hao'shi'ji'e] source 8
  3. 你哈哦世界 [ni'ha'o'shi'jie] source 8
  4. 你哈哦是饥饿 [ni'ha'o'shi'ji'e] source 8
  5. 你好 [ni'hao] source 0
commit: 你好世界
personal dictionary: {"entries":[],"has_more":false}
the dictionary already has this word: learning adjusted its frequency instead of adding a personal entry
ok
```

Rust 程序不需要这个库，直接 `cargo add msime-engine`，见 [msime-engine 的快速上手](https://github.com/metasequoiaime/msime/blob/develop/crates/engine/README.md#快速上手)。

## 构建

用 [cargo-c](https://github.com/lu-zero/cargo-c)（`cargo install cargo-c --locked`，要 0.10.26 或更新）：

```sh
cargo cinstall --locked --release -p msime-engine-capi --prefix /usr/local --libdir lib
```

C 示例构建在有 C++ 编译器时也编译一次完整头文件，核对 C++17 可用性。

装出来的是：

| 文件 | 说明 |
| --- | --- |
| `include/msime_engine.h` | 头文件，`#include <msime_engine.h>` |
| `lib/libmsime_engine.so.1.24.0`、`libmsime_engine.so.1`（Linux） | 共享库，SONAME 是 `libmsime_engine.so.1`，主版本就是 ABI 主版本 |
| `lib/libmsime_engine.1.24.0.dylib`（macOS） | install name 是 `<libdir>/libmsime_engine.1.dylib`，compatibility version 是 ABI 主版本 |
| `bin/msime_engine.dll`、`lib/msime_engine.dll.lib`（Windows MSVC） | DLL 和导入库 |
| `lib/libmsime_engine.a`、`lib/msime_engine.lib`（MSVC） | 静态库 |
| `lib/pkgconfig/msime-engine.pc` | `pkg-config --cflags --libs msime-engine`；静态链接用 `--static`，`Libs.private` 列出静态库要的系统库。`Version` 是 ABI 版本（1.24.0），不是 crate 版本，可以写 `msime-engine >= 1.14` 按 ABI 做编译期开关。没有默认数据目录变量：cargo-c 生成的 `.pc` 不能加自定义变量，库也没有默认数据目录，四个根目录总由前端传入 |

静态库要的系统库因平台而异，以 `.pc` 的 `Libs.private` 为准：macOS 是 `-liconv -lSystem -lc -lm`，Linux 是 `-lgcc_s -lutil -lrt -lpthread -lm -ldl -lc` 一类，Windows 是 `kernel32`、`advapi32`、`ntdll`、`userenv`、`ws2_32` 等。

两条链接上的限制：

- 静态库里带着整份 Rust 标准库和 bundled SQLite 的全局 `sqlite3_*` 符号。和系统的 libsqlite3 一起链接能链上（C 示例的 `static-system-sqlite` 变体就是这样），但 C 代码里调用的 `sqlite3_*` 解析到的是库里自带的那份。一个进程只能链接一个 Rust 静态库：两个都带 Rust 标准库和 SQLite 的静态库放在一起会有重复符号，要用其中一个的共享库形式。
- 苹果平台上库不剥调试信息（`Cargo.toml` 的 `package.metadata.capi.library.target`）：Xcode 27 的 `strip` 剥过的 dylib，链接器报 `mis-aligned LINKEDIT string pool` 拒绝链接。

改了 `src/` 里公开的类型、常量或函数之后重新生成头文件：

```sh
bash crates/engine-capi/tests/c-example.sh --update-header
```

这个脚本也是 CI 的 `engine-capi` 作业（加 `--prefix <目录>` 时不构建，对一个已经装好的前缀做同样的检查和示例，发布流程用它验收解开的归档）：用 cargo-c 装进 `target/engine-capi/stage`，核对提交的头文件没有漂移，再用 CMake 把 [C 示例](examples/c/example.c) 按动态库、静态库（Linux、macOS 上再加一个同时链接系统 SQLite 的静态版本）各编一遍，在 `tests/fixture` 生成的最小词库上打一句全拼、选词上屏、冲刷学习，再从个人词典读回学到的这句。

## 生命周期

```c
msime_engine_prepare_runtime(&paths, "dict-v2_1_2", 12, &dictionaries); // 准备代次，交回代次目录
msime_engine_session_new(options_json, len, &session);                 // 选项 JSON 见下文
msime_engine_key_char(session, 'n', 0, &result);                       // 按键……
msime_engine_state_get(session, &state);                               // 读状态和修订号
msime_engine_candidate_get(session, state.revision, i, &candidate);    // 按下标取候选
msime_engine_select(session, state.revision, i, &result);              // 选择，修订号不对就是 STALE
msime_engine_session_free(session);                                    // 写下学习，交还连接和租约
msime_engine_flush_learning(MSIME_ENGINE_FLUSH_STOP_THREAD);           // 退出或卸载前
msime_engine_string_free(dictionaries);
```

- **准备运行时**：`msime_engine_prepare_runtime` 在 `user_data/dictionaries/<content_id>` 原子地准备一个代次：从 `resources` 复制工作词库，回放学习日志。`content_id` 是 1 到 128 个 `[0-9A-Za-z_-]`，随包数据一变就换一个（例如数据发布的版本号，点要换掉：`dict-v2.1.2` 写成 `dict-v2_1_2`）；同一个 id 再调只补回放。`paths.dictionaries` 这时还没有，不读也不用填。`msime_engine_prepare_runtime` 按全部方案准备，`resources` 里必须有 `msime-pinyin.db` 和 `msime-english.db`；只用几个方案时用 `msime_engine_prepare_runtime_for`（ABI 1.1 起），多传一个方案位集合（第 n 位是序号为 n 的方案，与选项的 `enabled_schemes` 相同），`resources` 只要有这些方案读的文件（见[要带的数据文件](#要带的数据文件)）。它交回的代次目录就是建会话时的 `paths.dictionaries`。三个根目录都要是绝对路径、互不重叠：`resources` 只读，`user_data` 是用户数据（学习日志 `msime_user.db` 和代次），`cache` 随时可以清空。
- **会话**：`msime_engine_session_new` 建会话时取这两个目录（`user_data` 和代次）上的共享词库租约，`msime_engine_session_free` 时交还。会话结束时写下最近约 2 秒排着的上下文学习、关掉自己的日志连接。
- **维护**：`msime_engine_user_dict_edit` 和 `msime_engine_reset_learning`（用 `_for` 准备的代次用 `msime_engine_reset_learning_for`，传同一个方案集合）要独占租约，同一份数据上还有会话开着（本进程、别的进程，包括 msime 自己的输入法）时返回 `MSIME_ENGINE_BUSY`、什么也不改：先释放会话。`msime_engine_user_dict_list` 只读，随时可以调。进行中的维护也让 `msime_engine_session_new` 返回 `MSIME_ENGINE_BUSY`。
- **退出与卸载**：会话都释放之后调 `msime_engine_flush_learning(MSIME_ENGINE_FLUSH_STOP_THREAD)` 写完并停掉后台写线程。删除或替换数据目录之前调 `msime_engine_close_databases`。引擎还有进程级的缓存和单位换算的后台线程，没有办法全部收回，所以不要 `dlclose` 这个库后再重新加载，把它当作每个进程一份。

## 按键路由

引擎收的是语义按键，键位映射是前端的事：字母、数字、标点按 ASCII 交来，编辑键是命令。哪个键走哪个入口由前端决定，规则和 msime 自己的宿主（`crates/input-runtime`）一样：

1. 字母一律 `msime_engine_key_char`。单独按下的 Shift 加字母（大写字母开本地模式）带 `MSIME_ENGINE_KEY_SHIFT_ONLY`。
2. 数字、标点和空格先看 `state.spelling_symbols`：列在里面的此刻是拼写的一部分（表达式模式的运算符、`/` 和 `@` 的入口、注音的声调和空格、拆字的分隔符等），交给 `msime_engine_key_char`。`'` 在 `state.flags` 带 `MSIME_ENGINE_STATE_TAKES_SEPARATOR` 时也交给 `msime_engine_key_char`。
3. 其余标点交给 `msime_engine_key_punct`：有组字时它以首选结束组字再接上中文标点。前端高亮的不是首选时，先 `msime_engine_finish(revision, 高亮行)`，再 `msime_engine_key_punct`。`handled` 为 0（中文标点关着、锁成 ASCII、这个键没有中文标点）时前端自己把字符交给应用，有 `commit` 就先交 `commit`。
4. 数字 1–9 先交 `msime_engine_key_char`（Unicode 模式、日期模式等会自己用数字）。它没处理（`handled` 为 0、没有 `commit`）、按键之前有候选且不是联想（`MSIME_ENGINE_STATE_PREDICTION`）时，前端把它当作本页的选择键：`msime_engine_select(result.revision, 本页起点 + 数字 - 1)`。修订号要用这次 `msime_engine_key_char` 交回的 `result.revision`：交给引擎的每个字符都让修订号变，没处理的也一样，按键之前读到的 `state.revision` 这时已经过期（`MSIME_ENGINE_STALE`）；候选行没有变，前端手里的下标照旧有效。还在第一页的前端（或不分页的前端）可以改用引擎自己的数字选词入口 `msime_engine_candidate_key(数字)`（ABI 1.1 起）：它选第 `数字 - 1` 行，不用修订号，没有组字时不处理并忘掉上屏的上下文。它不先试拼写，所以仍要先交 `msime_engine_key_char`。
5. 空格：不在 `spelling_symbols` 里时，有候选就 `msime_engine_select(revision, 高亮行)`；联想的候选只在用户明确选择时上屏，空格和回车不上屏它们。
6. 编辑键是命令：回车 `COMMIT_RAW`（只上屏、不学英文词的回车用 `COMMIT_RAW_WITHOUT_LEARNING`，例如 Shift+回车），Esc `CANCEL`（越南文、藏文和开着的韩文汉字列表第一次只退一步，再发一次才丢弃），退格 `BACKSPACE`，Delete `DELETE_FORWARD`，←/→ `MOVE_LEFT`/`MOVE_RIGHT`（全拼、双拼整句改字用 `CONVERSION_LEFT`/`CONVERSION_RIGHT`），Home/End `MOVE_HOME`/`MOVE_END`。
7. 没有组字（`state.editing_text` 为空、没有候选）时引擎不处理的键，前端照常交给应用。

**分页归前端。** 引擎给出整张候选表，`state.candidate_count` 是行数，前端按自己的每页行数用 `msime_engine_candidate_get` 按下标取，并把每页行数经 `MSIME_ENGINE_OPTION_FIRST_PAGE_ROWS` 告诉引擎（它决定首页并入多少补全词）。单字母全拼一开始只给出一部分候选，前端翻过第一页时调 `msime_engine_expand_candidates` 要回其余的。

**下标和修订号。** 候选下标是引擎顺序里的行号。每次可能改变候选的调用都让修订号（`state.revision`、`result.revision`）变；`msime_engine_candidate_get` 和选择类函数都要交回修订号，不是当前的就返回 `MSIME_ENGINE_STALE`、什么也不做，这时重新读状态。光标、字节与字的单位写在字段名里：`caret_byte` 按 `editing_text` 的字节计，`conversion_focus_*_scalar` 按 `conversion` 的 Unicode 标量计。

## 线程

- 会话可以在任何线程上用，也可以在两次调用之间换线程，但同一个会话的调用不能并发。库里只做 `try_lock`：另一个线程正在调同一个会话时返回 `MSIME_ENGINE_BUSY`，不等待。`msime_engine_session_free` 同样如此，释放之后句柄不能再用，释放与别的线程的调用之间的先后由前端保证。
- 不同的会话可以在不同线程上同时用。
- 进程级函数（版本、`prepare_runtime` 与 `prepare_runtime_for`、`flush_learning`、`release_caches`、`close_databases`、`preload_model`、`set_log_callback`、个人词典的列表、检查、编辑与两个重置）可以在任何线程上同时调用。
- 日志回调可能在任何线程上被调用，包括库自己的后台线程，也可能在几个线程上同时被调用，见[日志](#日志)。
- 库里任何 panic 都挡在边界内。会话里的 panic 让会话作废：这一次和之后的调用都返回 `MSIME_ENGINE_PANIC`，只能释放它；别的会话不受影响。
- `msime_engine_last_error` 是线程局部的：它说明的是本线程上一次调用，有效到本线程下一次调用这个库。
- 上面说的是 v1 的会话。ABI 1.2 的输入句柄（`msime_engine_input`）不一样：它绑定创建它的线程，别的线程调用返回 `MSIME_ENGINE_WRONG_THREAD`，见「ABI 1.2」一节的「线程」。

## 内存与字符串

- **输入**一律是借用的 `(ptr, len)` UTF-8，不要求 NUL 结尾，调用返回后库不再读它。`ptr` 为 NULL 时 `len` 必须是 0（当作空串）。
- **热路径输出**（`msime_engine_result`、`msime_engine_state`、`msime_engine_candidate` 里的 `msime_engine_str`）借自会话：`len` 个字节，不以 NUL 结尾，空串时 `ptr` 也不是 NULL。它们有效到同一会话下一次改变状态的调用：按键、命令、选择与逐候选学习、`set_*`、`switch_scheme`、`set_caret`、`reset_context`、`expand_candidates`。`state_get`、`candidate_get`、`state_json` 这类只读调用不让它们失效，所以可以先取状态再逐个取一页候选，上屏文字在这期间也一直有效。
- **库分配的字符串**（`state_json`、`user_dict_list` 与 `user_dict_validate` 的 JSON、`prepare_runtime` 交回的路径）用 `msime_engine_string_free` 释放，不要用 `free()`。`msime_engine_version` 和 `msime_engine_last_error` 不要释放。
- 只有冷路径用 JSON：建会话的选项、调试快照、个人词典。按键路径上没有 JSON，库也不为交回的结果另外分配（引擎内部的分配不在这个承诺里）。

## 版本与结构体

- `msime_engine_abi_version()` 返回 `(major << 16) | minor`。主版本与头文件的 `MSIME_ENGINE_ABI_MAJOR` 不同就不要用这份库；次版本小于头文件的 `MSIME_ENGINE_ABI_MINOR` 时，后加的函数不可用。同一个主版本内只追加函数、常量、标志位和结构体尾部的字段，已有的编号与含义冻结；1.1 追加了函数 `msime_engine_prepare_runtime_for`、`msime_engine_reset_learning_for`、`msime_engine_candidate_key`、`msime_engine_user_dict_validate`、`msime_engine_set_log_callback`，命令 `COMMIT_RAW_WITHOUT_LEARNING`，会话选项编号 `MSIME_ENGINE_OPTION_FREQUENCY_MODE`、`_FREQUENCY_TRIGGER_COUNT`、`_FREQUENCY_LINEAR_STEP`、`_WUBI_MIXED_PINYIN` 与调频方式 `MSIME_ENGINE_FREQUENCY_*`，以及选项 JSON 的 `english.learn_on_enter`、`english.learn_typed_spellings_on_enter`、`frequency`、`expressive`、`local_modes`（1.0 的库不认识这些键，建会话会返回 `INVALID_ARGUMENT`，不认识这些选项编号会返回 `UNSUPPORTED`）；方案、命令和候选来源沿用核心层的序号（命令与 host-api 的编号不同）。
- 每个进出的结构体都以 `uint32_t struct_size` 开头，调用前设为 `sizeof`。输出时库写 min(调用方大小, 库内大小) 个字节，把 `struct_size` 改成写入的大小，调用方多出的部分清零；输入时库只读这么多，读不到的字段按零。比 1.0 的布局还小是 `MSIME_ENGINE_INVALID_ARGUMENT`。
- 返回码：`OK` 0、`INVALID_ARGUMENT` 1、`FAILED` 2、`STORAGE` 3、`UNSUPPORTED` 4、`STALE` 5、`BUSY` 6、`PANIC` 7、`NULL` 8。1、2、3、6 与引擎的 `ErrorCode` 共用编号。`msime_engine_result.diagnostic_code` 是引擎的诊断码（学习没能存下之类，键照样处理了），0 是没有，0xFFFF 是表外的文字。

## 会话选项

`msime_engine_session_new` 的选项是一个 JSON 对象，版本 1。只有 `version` 和 `paths` 必填，其余缺省取引擎库的默认值（`SessionOptions::new`：全拼、小鹤双拼、学习和个人上下文开、中文标点和成对标点开、辅助码关、不调频、不混排 emoji 与颜文字，本地模式见下表）。不认识的键、取值不对都是 `MSIME_ENGINE_INVALID_ARGUMENT`。

```json
{
  "version": 1,
  "paths": {"resources": "/abs/res", "user_data": "/abs/user", "cache": "/abs/cache", "dictionaries": "/abs/user/dictionaries/dict-v2_1_2"},
  "scheme": "quanpin",
  "enabled_schemes": ["quanpin", "shuangpin", "wubi"],
  "shuangpin": {"profile": "xiaohe", "preedit_shows_keys": true},
  "fuzzy_pinyin": ["z_zh", "in_ing"],
  "autocorrect": ["transposition", "neighbor"],
  "frequency": {"mode": "promote"},
  "local_modes": {"expression": true, "chaizi": true}
}
```

| 键 | 取值 |
| --- | --- |
| `version` | 1 |
| `paths` | `resources`、`user_data`、`cache`、`dictionaries` 四个绝对路径，`dictionaries` 是 `msime_engine_prepare_runtime` 交回的代次目录 |
| `scheme` | 起始方案：`quanpin`、`shuangpin`、`wubi`、`japanese`、`korean`、`cantonese`、`zhuyin`、`vietnamese`、`tibetan`、`stroke` |
| `enabled_schemes` | 会话允许的方案，缺省全部；`scheme` 和之后的 `msime_engine_switch_scheme` 都要在里面，只为其中的方案读词库 |
| `shuangpin.profile` | `xiaohe`、`ziranma`、`shoudao`、`microsoft`、`smart_abc`、`custom` |
| `shuangpin.custom` | `profile` 为 `custom` 时的键位表：`{"initials": {"zh": "v", …}, "finals": {"iang": "l", …}, "zero_initials": {"a": "aa", …}}`；键是小写字母或 `;`，`ü` 写作 `v`，表不合法时建会话失败 |
| `shuangpin.preedit_shows_keys` | 预编辑显示按键原文（缺省 true）还是还原出的全拼 |
| `wubi` | `profile`（`wubi86`、`wubi98`、`wubixsj`，最后一个是新世纪五笔，要 `msime-wubi.db` 里有 `wubixsj` 表才有候选）、`mixed_pinyin`（码表没有时按全拼出字）、`z_wildcard`（`z` 匹配任一码位） |
| `vietnamese` | `input_method`（`telex`、`vni`）、`tone_style`（`modern` 声调在第二个元音上、`classic`） |
| `korean.layout` | `dubeolsik`、`romaja` |
| `helpcode` | `enabled`、`schema`（`resources/helpcodes/` 下的表名，例如 `wubi86`） |
| `punctuation` | `chinese`、`paired`、`lock`（`follow`、`chinese`、`ascii`） |
| `learning`、`personal_context` | 学习词频与用户词、学习词序与搭配 |
| `next_word_prediction` | 上屏后联想，缺省关；`MSIME_ENGINE_OPTION_PREDICTION_ALLOWED` 是它的即时门禁 |
| `fuzzy_pinyin` | 模糊音规则：`z_zh`、`c_ch`、`s_sh`、`n_l`、`f_h`、`r_l`、`an_ang`、`en_eng`、`in_ing`、`ian_iang`、`uan_uang` |
| `autocorrect` | 全拼纠错：`transposition`、`neighbor`、`deletion`、`insertion` |
| `english` | `mixed_candidates`（中文里混入英文单词）、`minimum_prefix`（1–8）、`first_page_count`（1–3）、1.1 起还有 `learn_on_enter`（回车学英文词的总开关，缺省 true：只学专用英文里打的词）、`learn_typed_spellings_on_enter`（缺省 false；打开后回车也把临时英文的字母和拼不成完整音节的拼音学成英文词，九宫格组字、整句改字、计算等生成文本的模式和网址不学，这是 msime 自己的策略） |
| `first_page_rows` | 每页候选数，1–255 |
| `language_dictionaries` | `cantonese`、`zhuyin`、`stroke`、`japanese` 各自数据库的路径；没有时对应方案激活失败（日文只出假名） |
| `frequency` | 1.1 起。调频：`mode` 是 `disabled`（缺省，选词不改变以后的排序）、`pin`（选中的直接排首位）、`halve`（下标 n 挪到 n/2）、`linear`（前移 `linear_step` 位）、`promote`（前移一位，下标大于 4 的直接到下标 4）；`trigger_count`（1–10，缺省 1）是同一个词选中几次才挪位，`linear_step`（1–10，缺省 1）。学下的排序记在学习日志里，`msime_engine_reset_learning` 清掉它；`learning` 关着时不学 |
| `expressive` | 1.1 起。全拼、双拼组字里混入的行（输入至少两个字母、不在本地模式和专用英文里）：`emoji_candidates`、`kaomoji_candidates`（都要 `msime-others.db`），`symbol_candidates`（打拼音出符号，表编进了引擎）。缺省全关 |
| `local_modes` | 1.1 起。各个本地模式能不能进入，没有组字时 Shift 加字母进入：`unicode`（U）、`date_time`（T）、`quick_phrase`（K）、`emoji`（E）、`kaomoji`（M）、`super_jianpin`（J）、`temporary_english`（Y）、`temporary_japanese`（R，`enabled_schemes` 里要有日文）、`expression`（V，计算与单位换算）、`chaizi`（C，拆字反查）、`symbol`（S）；`shift_letter_entry` 是总开关，关掉后 Shift 加字母一律照常交出大写字母；`date_time_inline`（全拼打 `riqi`、`sj`、`xq`、`nongli` 时把当前日期、时间、星期、农历接在对应的词后）与 `date_time_menu`（混进日期时间时在第三位放「📅日期」入口，选中后换成全部格式）不是模式而是混排。缺省 `expression`、`chaizi` 关，其余开。E、M、J、V、R 只在全拼、双拼下进入，K、C、U、T、Y、S 在五笔下也能进入。每个模式要的数据见[要带的数据文件](#要带的数据文件)。`/` 指令和 `@` 名单不在这里，固定关着（见[不在这个 ABI 里](#不在这个-abi-里)）。msime-engine-capi 0.1.2 之后的版本里，`super_jianpin` 开着时双拼组字末尾有 3 个以上小写字母时按 `/`，会把这段原文转成超级简拼（`key_char` 和 `punctuation` 都是这样，`spelling_symbols` 这时含 `/`）；简拼码没改过时退格回到原组字，再按一次 `/` 上屏首选加 `/`。辅助码的 `/` 结束键、`/` 前导键和 `/` 顿号开着时 `/` 照旧归它们。ABI 1.1 没有单独关掉它的键，只能关掉 `super_jianpin` |

建好之后能改的选项经 `msime_engine_set_int`、`msime_engine_set_string`，编号是头文件里的 `MSIME_ENGINE_OPTION_*`；调频（`MSIME_ENGINE_OPTION_FREQUENCY_*`，取值 `MSIME_ENGINE_FREQUENCY_*`）和五笔拼音混输（`MSIME_ENGINE_OPTION_WUBI_MIXED_PINYIN`）是 1.1 加的。`expressive` 和 `local_modes` 只在建会话时设，要改就重建会话。

## 个人词典

不需要会话。`msime_engine_user_dict_list` 交回 `{"entries":[{"kind":"pinyin","key":"ni'hao","value":"你好","weight":100000}],"has_more":false}`，`kind` 是 `pinyin`、`wubi`、`wubi98`、`wubixsj`（新世纪五笔）、`quick_phrase`、`english`。`msime_engine_user_dict_edit` 收 `{"previous": 条目或 null, "replacement": 条目或 null, "request_id": "add-1"}`：只有 `replacement` 是新增，只有 `previous` 是删除（它要和列表里的那条完全一致），两个都有是替换；`weight` 可以省略。`request_id` 让同一次编辑重试时不重复生效。`msime_engine_user_dict_validate`（ABI 1.1 起）按新增时的同一套规则检查一条词条、交回规范化后的样子（`{"kind":"pinyin","key":"NI HAO","value":"你好"}` 交回 `key` 为 `ni'hao`、带上缺省 `weight` 的那条），不合法时返回 `MSIME_ENGINE_INVALID_ARGUMENT`，`msime_engine_last_error` 是能直接显示给用户的英文原因；它不读写文件，不需要路径，会话开着时也能调，给编辑框即时提示用。代次里没有 `msime-pinyin.db`（用 `msime_engine_prepare_runtime_for` 为没有全拼、双拼、五笔的方案准备的）时只能编辑英文词，列表也只列英文词；连 `msime-english.db` 也没有时什么词都存不下。

## 要带的数据文件

库本身不带词库。运行时文件放在 `resources` 里，可以从 [msime-dictionary](https://github.com/metasequoiaime/msime-dictionary) 的 `dict-v*` 发布取，也可以自己按同样的格式生成（[docs/data-formats.md](https://github.com/metasequoiaime/msime/blob/develop/docs/data-formats.md)）。全拼、双拼要的那几个文件连同它们要求随附的许可证，在本库的发布里打成了一个数据包（见[快速上手](#快速上手)）。数据许可证跟着数据走，不随引擎：采用方按自己的发布方式挑选数据。

`msime_engine_prepare_runtime` 和 `msime_engine_reset_learning` 按全部方案准备，所以要 `msime-pinyin.db` 和 `msime-english.db`。只用其中几个方案时用 `msime_engine_prepare_runtime_for` 和 `msime_engine_reset_learning_for`，`resources` 只要有下表里这些方案的文件：没有全拼、双拼、五笔时两个库都不要求。

| 方案 | 至少要有 | 数据许可证 |
| --- | --- | --- |
| 全拼、双拼、五笔 | `msime-pinyin.db`、`msime-english.db`，以及 `msime-english.db` 的 SCOWL 版权文件 `msime-scowl_Copyright.txt`（分发 `msime-english.db` 时必须一同携带） | `msime-pinyin.db` 是 GPL-3.0（rime-ice 加补充），与万象共有词条的权重改编自 rime-wanxiang（CC BY 4.0，署名与改动说明在 `resources/licenses/rime-wanxiang-CC-BY-4.0.txt`）；`msime-english.db` 是 GPL-3.0（rime-ice-en 加补充），英文词表含 SCOWL 的词 |
| 全拼、双拼 | 排序与 msime 一样还要 `msime-bigram.bin`、`msime-trigram.bin` | n-gram 的计数来自 zhwiki（CC-BY-SA-4.0），词表来自 GPL-3.0 的 `msime-pinyin.db` |
| 五笔 | 再加 `msime-wubi.db` | 混有 Apache-2.0（86 极点码表）、GPL-3.0（rime-ice 词条与人工词条补入的词）、GPL-3.0-or-later（Fcitx 的 98 表）、Unlicense（98 五笔小组的表）和 WTFPL（区划名称）的来源，逐项见 `resources/licenses/msime-engine-dictionary-NOTICE.md` |
| 日文 | `msime-japanese.dat`（没有时只出假名） | Mozc 开源词库（BSD-3-Clause 加词典附加条款），带它的 README 与 LICENSE（`msime-mozc_dictionary_oss_README.txt`、`msime-mozc_LICENSE.txt`） |
| 韩文、越南文、藏文 | 什么也不用带 | 无 |
| 粤语、注音、笔画 | `msime-cantonese.db`、`msime-zhuyin.db`、`msime-stroke.db`（经 `language_dictionaries`） | 粤语 CC BY 4.0；注音 LGPL-2.1-or-later 加 MIT；笔画 LGPL-3.0-only 加 GPL-3.0-only（笔顺码来自 rime-stroke，排序权重来自 rime-ice 的字频，其中与万象共有的读音改编自 rime-wanxiang，CC BY 4.0），带 `resources/licenses/` 下对应的许可证文件 |
| 专用英文（上一行那些方案里可选） | `msime-english.db` 与 `msime-scowl_Copyright.txt` | 同第一行的 `msime-english.db`。不带时专用英文只出键入的字母、回车不学词，个人词典也存不下英文词（`msime_engine_user_dict_edit` 返回 `MSIME_ENGINE_FAILED`） |
| 辅助码 | `resources/helpcodes/` 下的表 | 只有 `wubi86` 有来源与许可说明；仓库里其余几张没有再分发授权，不要随产品分发 |
| emoji 与颜文字（混排的 `expressive.emoji_candidates`、`kaomoji_candidates`，本地模式 E、M） | `msime-others.db`（只读，放在 `resources`，不进代次；格式见 [docs/data-formats.md §12](https://github.com/metasequoiaime/msime/blob/develop/docs/data-formats.md#12-msime-othersdb)）。没有时混排不出这些行，模式里只有「不可用」的诊断 | msime-dictionary 发布的这份里，emoji 数据与颜文字的来源没有记录，符号来源没有声明许可，**再分发前要另行确认**；也可以按上面的格式用自己有权分发的数据生成 |
| 快捷短语（K）、超级简拼（J）、临时英文（Y） | 分别读代次里的 `msime-pinyin.db`（快捷短语读它的 `quick_parases` 表，个人词典的 `quick_phrase` 词条也写在那里）、`msime-pinyin.db`、`msime-english.db`，也就是全拼那一行的文件 | 同第一行 |
| 临时日文（R） | 会话的 `enabled_schemes` 里要有日文；`msime-japanese.dat` 同日文那一行，没有时只出假名 | 同日文那一行 |
| Unicode（U）、日期时间（T 与混排）、计算（V）、拆字（C）、符号（S 与 `expressive.symbol_candidates`） | 什么也不用带：表与换算规则编进了引擎 | 拆字表、符号分组表等编进引擎的数据各有许可证，逐个文件见 [`crates/engine/README.md`](https://github.com/metasequoiaime/msime/blob/develop/crates/engine/README.md) 的「许可证」一节，二进制归档已经带着（见[二进制归档与第三方声明](#二进制归档与第三方声明)） |

数据格式的规格文档还没有写完（引擎库方案的 P5），在那之前以 `crates/engine` 的读端为准。

## 二进制归档与第三方声明

C 库的二进制静态链接了整张 Rust 依赖图和 bundled SQLite，每个二进制归档都要带上这些依赖的声明。本库发布的预编译归档已经带齐下面这些（由 [`packaging/package.sh`](packaging/package.sh) 组装，`.github/workflows/release-engine-capi.yml` 在三个平台上调用，`SOURCE.txt` 写明对应源码的提交和 rink-core 的源码位置）；自己构建、自己分发二进制时照同样的清单准备。用 Linux 打包同一个收集脚本，只走 `msime-engine-capi` 的依赖图：

```sh
python3 -X utf8 platforms/linux/collect-notices.py cargo dist/THIRD_PARTY_NOTICES.txt msime-engine-capi
```

在要打包的那个平台上运行，Cargo 按该平台解析依赖图；`-X utf8` 是给 Windows 的，那里 Python 默认按 cp1252 读 cargo 的输出。它逐字复制每个 crate 自带的许可证、NOTICE 和版权文件（包括带 SQLite 的 `libsqlite3-sys`），本仓库自己的 crate 不列；自己不带许可证文件的 crate（现在是 `ewts`、`exmex`、`rink-core`）只列出声明的许可证表达式。归档里另外要放：

- 引擎的许可证：`crates/engine/LICENSE`（MPL-2.0 全文与 Exhibit A 声明，引擎、`msime-path-trust` 和 rink-core 用），以及这个目录的 `LICENSE`（同一份 MPL-2.0 全文，这个 crate 用）。
- rink-core 的源码位置（MPL-2.0 §3.2）：crates.io 上的 `rink-core` 0.9，上游是 codeberg.org/tiffany/rink。
- `ewts` 的许可证：`resources/licenses/ewts-MIT.txt`。crate 自己不带许可证文件，这份 MIT 全文末尾还附着它转换表来源 ewts-js 的 Apache-2.0 署名。
- 编进引擎的数据表和改编代码的许可证与署名：逐个文件见 [`crates/engine/README.md`](https://github.com/metasequoiaime/msime/blob/develop/crates/engine/README.md) 的「许可证」一节，表里「全文」一列的文件都在 `resources/licenses/` 下，原样放进归档。

CI 的 `engine-capi` 作业每次都跑一遍上面的命令，核对它能为这张依赖图生成声明，并且不带许可证文件的 crate 仍只有上面列出的三个：依赖图里多出一个时作业失败，先在这里补上它的许可证文本。

## 日志

引擎只在自己兜住了的异常上记一行警告（学习日志不是数据库被挪开、反查索引建不了之类），调用照样成功。缺省写到标准错误，前缀 `msime: `。`msime_engine_set_log_callback(callback, user_data)`（ABI 1.1 起）把它们交给前端的回调，传 NULL 回到标准错误：

```c
static void on_log(void *user_data, const char *message, size_t len) {
    my_logger_warn((struct my_logger *)user_data, message, len); // 线程安全，尽快返回
}
msime_engine_set_log_callback(on_log, logger);
// ……
msime_engine_set_log_callback(NULL, NULL); // 返回之后 on_log 不再被调用，logger 可以释放
```

- 回调是进程级的，所有会话和库的后台线程记的日志都交给它；再注册一次就换掉上一个。
- `message` 是一行 UTF-8，不带 `msime: ` 前缀和换行，以 NUL 结尾，`len` 是不含 NUL 的字节数，只在这次调用期间有效。
- 回调可能在任何线程上、也可能在几个线程上同时被调用，要自己处理并发；尽快返回；不能抛出 C++ 异常或 `longjmp` 出去。
- 回调里不要调这个库的任何函数：在回调里调 `msime_engine_set_log_callback` 返回 `MSIME_ENGINE_BUSY`，回调期间同一线程上再记的日志被丢掉。
- 生命周期：注册之后，回调要一直可调、`user_data` 一直有效，直到被换掉；`msime_engine_set_log_callback` 换掉它（换成别的回调或 NULL）返回时，旧回调没有正在执行的调用，以后也不会再被调用。进程退出前不必换回缺省。

## ABI 1.2

ABI 1.2 给没有 Go 的进程（TIP、Fcitx5、iOS 键盘扩展）和 Go core 一套共同的按键与会话接口。逐键编排、生命周期、重排、脚本插件、spool 和偏好读写由 `msime-engine-runtime` 实现，经这里的 44 个追加函数提供（设计 `.agents/notes/proposed/architecture/2026-11-15-nsgo-go-core.md` 的 2.4 节，以 10.3 节的更正为准）。除原规划的 42 个函数，还包含永久的初始表构造入口 `input_new_with_tables` 和会话内存凭据入口 `input_set_ai_credential`。1.2 只追加，v1 的 38 个函数、编号与 SONAME 主版本都不变。

以下函数均已实现，完整 C 声明以提交的 [`include/msime_engine.h`](include/msime_engine.h) 为准；常量和布局在 `src/lib.rs` 与 `src/abi.rs`。未启用桌面 `scripts` 或 ONNX 特性时仍保留相关导出，受限操作返回 `UNSUPPORTED`。签名后面括号里是它接手的宿主层契约，行号指 `crates/host-api/include/msime_client.h`。

### 函数

G1 输入句柄（`src/input.rs`）：

```c
int32_t msime_engine_input_new(const char *host_json, size_t host_json_len, struct msime_engine_input **input); /* msime_client_create :267 */
int32_t msime_engine_input_new_with_tables(const char *host_json, size_t host_json_len, const char *tables_json, size_t tables_len, struct msime_engine_input **input);
int32_t msime_engine_input_free(struct msime_engine_input *input);                                           /* msime_client_destroy :1419 */
int32_t msime_engine_input_reload(struct msime_engine_input *input, const char *preferences_doc, size_t len); /* msime_client_update_preferences :614；NULL 时重读 preferences_dir */
int32_t msime_engine_input_key(struct msime_engine_input *input, const struct msime_engine_key_event *key, struct msime_engine_input_result *result);
  /* CHAR msime_client_character :927；PUNCT msime_client_punctuation :935 与 _with_context :939；PUNCT_ASCII :951；PRESS msime_client_key :1340；TOUCH msime_client_touch_character :931 */
int32_t msime_engine_input_command(struct msime_engine_input *input, uint32_t command, struct msime_engine_input_result *result); /* msime_client_command :984 */
int32_t msime_engine_input_select(struct msime_engine_input *input, uint64_t generation, uint32_t index, uint32_t op, int32_t position, struct msime_engine_input_result *result);
  /* SELECT :1001，SELECT_ANY :1004，PIN :1005，REMOVE :1006，FIX_POSITION :1008（只有它读 position），CLEAR_POSITION :1011 */
int32_t msime_engine_input_select_edge(struct msime_engine_input *input, uint64_t generation, uint32_t index, uint32_t edge, struct msime_engine_input_result *result); /* :1030 */
int32_t msime_engine_input_view(struct msime_engine_input *input, struct msime_engine_input_view_data *view);             /* msime_client_view :1048 的热路径字段 */
int32_t msime_engine_input_candidate(struct msime_engine_input *input, uint64_t generation, uint32_t row, struct msime_engine_input_candidate_data *candidate);
int32_t msime_engine_input_candidates_json(struct msime_engine_input *input, uint32_t start, uint32_t count, char **json);
  /* count 为 0：msime_client_all_candidates :1033 的整代；否则 msime_client_candidate_range :1035 */
int32_t msime_engine_input_view_json(struct msime_engine_input *input, char **json);                         /* 与 msime_client_view :1048 逐字节相同 */
int32_t msime_engine_input_set_mode(struct msime_engine_input *input, uint32_t mode, int64_t value, int64_t *applied); /* msime_client_set_* :892-926，:1339 */
int32_t msime_engine_input_focus(struct msime_engine_input *input, const struct msime_engine_field *field, struct msime_engine_input_result *result);
  /* FOCUS/BLUR msime_client_focus :616，ACTIVATE/DEACTIVATE msime_client_set_active :1342，TRAITS msime_client_set_field_traits :1341 */
int32_t msime_engine_input_reset_cache(struct msime_engine_input *input);                                     /* msime_client_reset_cache :618 */
int32_t msime_engine_input_take_events(struct msime_engine_input *input, char **events_json);                 /* 新增：上次调用以来的生命周期事件 */
int32_t msime_engine_input_typing_effect(struct msime_engine_input *input, uint32_t event, uint32_t *answer);  /* msime_client_typing_effect :1351 */
int32_t msime_engine_flush_all(void);                                                                  /* msime_client_flush_all :1421 */
```

G2 子集，触屏键和 golden 回放要用的（`src/input.rs`）：

```c
int32_t msime_engine_input_set_key_geometry(struct msime_engine_input *input, const char *json, size_t len); /* :929 */
int32_t msime_engine_input_grid_key(struct msime_engine_input *input, uint32_t key, uint32_t op, struct msime_engine_input_result *result);
  /* KEY msime_client_grid_key :908；HELPCODE_* msime_client_grid_helpcode :911 */
int32_t msime_engine_input_nine_key(struct msime_engine_input *input, uint32_t op, uint64_t generation, uint32_t index, const char *arg, size_t len, struct msime_engine_input_result *result);
  /* CHOOSE_SPELLING msime_client_choose_nine_key_spelling :1013；SET_FILTER（:1017）保留 */
int32_t msime_engine_input_balance_paired(struct msime_engine_input *input, const char *opening, size_t len, struct msime_engine_input_result *result); /* :946 */
```

G3 在线接缝（`src/online.rs`），代次和是否还适用的检查都在库里：

```c
int32_t msime_engine_input_pending_query(struct msime_engine_input *input, uint32_t kind, char **query_json); /* :1054，:1071；不含地址和密钥 */
int32_t msime_engine_input_set_ai_credential(struct msime_engine_input *input, const char *token, size_t len); /* 仅会话内存，绑定当前 endpoint；空文本清除，变化使旧 AI 查询失效 */
int32_t msime_engine_input_apply_online(struct msime_engine_input *input, uint64_t generation, uint32_t kind, const char *json, size_t len, struct msime_engine_input_result *result);
  /* apply_online_candidate(s) :1244,:1252，apply_cloud_response :1079，resolve_online_candidates :1261，apply_translations :858，voice_apply :688 */
int32_t msime_engine_input_clear_online(struct msime_engine_input *input, uint32_t kind, struct msime_engine_input_result *result); /* :1259，voice_cancel :663 */
```

G4 重排（`src/rerank.rs`）：

```c
int32_t msime_engine_rerank_mount(const char *spec_json, size_t len); /* 进程级：调用方解析好的模型位置 */
int32_t msime_engine_rerank_unmount(void);
int32_t msime_engine_input_settled_start(struct msime_engine_input *input, struct msime_engine_settled_result *result);                      /* :993 */
int32_t msime_engine_input_settled_poll(struct msime_engine_input *input, uint64_t token, int32_t accept, struct msime_engine_settled_result *result); /* :999 */
int32_t msime_engine_input_settled_rerank(struct msime_engine_input *input, struct msime_engine_settled_result *result);                     /* :991 */
```

构造时已有解析表的调用方使用 `input_new_with_tables`，两份 UTF-8 JSON 缓冲独立校验：`host_json` 保留原有 1 MiB 上限，`tables_json` 复用下述 G5 live 解码器，不套用偏好文档总字节上限，必须是对象（`{}` 不覆盖，NULL+0、空串和 JSON null 均拒绝）。表在 `Runtime` 创建前填入选项，所以首帧仍是 generation 0；此后 `tables_set` 仍按原规则刷新并递增代次。初始表的 `typing_effect` 最后安装，覆盖 `host_json.typing_effect`，空对象会重置为默认特效；省略则保留宿主文档值。解析或构造失败时输出清空且不发布句柄，成功句柄仍归调用线程。无表继续使用原 `input_new`，两者对 `{}` 的初始行为相同（各实例 session 身份不同）。

G5 宿主喂入的表与脚本（`src/tables.rs`、`src/scripts.rs`）：

```c
int32_t msime_engine_input_tables_set(struct msime_engine_input *input, const char *json, size_t len);
int32_t msime_engine_scripts_enable(uint32_t enabled, uint32_t *previous); /* msime_client_scripts_enable :1346 */
int32_t msime_engine_input_scripts_set(struct msime_engine_input *input, const char *packs_json, size_t len, const struct msime_engine_script_storage *storage);
```

G6 事件 spool（`src/spool.rs`）：

```c
int32_t msime_engine_spool_open(const char *config_json, size_t len); /* {dir, preferences_dir?, statistics?} */
int32_t msime_engine_spool_record(uint32_t kind, const char *json, size_t len);
int32_t msime_engine_spool_flush(void);
```

G7 给没有 Go 的进程（`src/support.rs`）：

```c
int32_t msime_engine_preferences_read(const char *dir, size_t dir_len, char **doc_json); /* 取代 msime_client_load_preferences :411、try_load_preferences :600 */
int32_t msime_engine_preferences_patch(const char *dir, size_t dir_len, const char *patch, size_t patch_len, uint64_t expected_revision, uint64_t *new_revision);
int32_t msime_engine_quiesce_state(const char *dir, size_t dir_len, int32_t *quiesced);
int32_t msime_engine_typing_fields(char **fields_json);
```

G8 子集，Go 设置接手要用的（`src/host_support.rs`）：

```c
int32_t msime_engine_shuangpin_tables(const char *request, size_t len, char **json); /* op builtin_table、custom_check；其余 op 返回 MSIME_ENGINE_UNSUPPORTED */
int32_t msime_engine_lease_acquire(const char *paths_json, size_t len, uint32_t mode, uint32_t timeout_ms, struct msime_engine_lease **lease); /* paths {user_data, dictionaries} */
int32_t msime_engine_lease_release(struct msime_engine_lease *lease);
```

共 46 个：G1 18、G2 子集 4、G3 4、G4 5、G5 3、G6 3、G7 4、G8 子集 5。约定同 v1：返回 `int32_t` 状态码；输入是借用的 `(ptr, len)`；热路径输出借用的结构体，冷路径交回库分配的 JSON，用 `msime_engine_string_free` 释放；结构体以 `struct_size` 打头。

相对设计 2.4 节的签名，为了不丢 `msime_client_*` 交回的东西，1.2 做了这些扩展：

- `msime_engine_input_set_mode` 多一个可为 NULL 的 `int64_t *applied`：`LIFECYCLE` 写实际启用的位（`msime_client_set_lifecycle` 的返回值），`PAGE_SIZE` 写按平台截断后的每页行数，其余写设下的值。
- `msime_engine_input_nine_key` 多 `generation` 和 `index`：`msime_client_choose_nine_key_spelling` 要它们拒绝过期的界面；`arg` 留给 `SET_FILTER` 的笔顺。
- `msime_engine_input_result` 多 `answer`（`msime_client_set_field_traits` 的生效属性、`msime_client_set_active` 的是否已选择加入），以及 transition JSON 里的 `diagnostic`、`commit_context`（`commit_scheme`、`commit_local_mode`、`COUNTS_AS_TYPING`、`COMMIT_SCRIPT_CONVERSION` 位）和 `commit` 是否为 null（`HAS_COMMIT` 位）、`commit_cursor_suffix` 是否出现（`HAS_CURSOR_SUFFIX` 位）。
- `msime_engine_key_event` 多 `press`：`PRESS` 种类的按键字（`msime_client_key` 的 `key`），不借用 `codepoint`。
- `msime_engine_input_candidate` 按页内行号 `row` 取，结构体里的 `seat` 是交给选择函数的整代座位（`Candidate.id.index`）。
- `msime_engine_settled_result` 多一个 `padding` 字段把大小补齐到 8 的倍数，库写 0：输出结构体按字节整块复制，不能有未初始化的填充。
- 下标和行数用 `uint32_t`（`msime_client_*` 是 `size_t`），与 v1 的 `msime_engine_candidate_get` 一致。

### 宿主文档与句柄生命周期

`input_new` 和 `input_new_with_tables` 接受不超过 1 MiB 的 UTF-8 `host_json`。它必须是对象，结构字段拒绝未知键、重复键和数组冒充对象；`api_version` 必须为 1。下面只用合成路径，实际目录由宿主准备：

```json
{
  "api_version": 1,
  "paths": {
    "resources": "/synthetic/resources",
    "user_data": "/synthetic/user",
    "cache": "/synthetic/cache",
    "dictionaries": "/synthetic/user/dictionaries/generation"
  },
  "preferences": {"doc": {"format_version": 1, "revision": 0, "preferences": {}}},
  "surface": "desktop",
  "statistics": false
}
```

| 字段 | 契约 |
| --- | --- |
| `paths` | `resources`、`user_data`、`cache`、`dictionaries` 均必填，交入已经解析好的目录；可选 `state` 是状态根，用于下载代次租约和用户辅助码表。由宿主完成资源安装与目录选择，不在此查询下载服务 |
| `preferences` | 恰好一种来源：`{"doc": {"format_version", "revision", "preferences"}}`，或 `{"dir": "/absolute/preferences"}`。后者读取该目录的 `preferences.json` |
| `edition` | 可选产品版本 id，省略为 `full`，未知版本拒绝 |
| `surface` | 必填 `desktop` 或 `touch` |
| `statistics` | 必填布尔值；控制该会话的选词位置与上屏效率记录 |
| `host` | 可选能力对象：`phrase_preedit`、`read_only_state`、`quick_phrase_candidates`、`korean_romaja`、`selection_statistics`、`keyboard_reranker`、`pause_rerank`，各项为可选布尔值。只读会话禁止学习，`selection_statistics: false` 用于避免另一会话重复记账 |
| `resolved` | 可选已安装资源路径：`language_dictionaries`（`cantonese`、`zhuyin`、`stroke`）、`japanese_dictionary`、`wubi_dictionary`、`helpcode_fallback_resources`、`collocation_models`（`wanxiang`、`baguwen_word`、`baguwen_compact`、`baishuang`）、`sentence_model`、`rerank_models`、`settled_model`。缺少的模型保持原有无模型回退 |
| `spool` | 可选 `{dir, preferences_dir?}`，为会话打开进程 spool；不传则使用已经打开的 spool |
| `typing_effect` | 可选 `{style?, combo_counter?, tier_sound?}`，默认不画特效、不计连击；只有开启连击时 `tier_sound` 才生效 |

构造成功后句柄属于创建线程，初始 generation 为 0。创建不隐式发送聚焦事件；宿主按真实生命周期调用 `input_focus`，需要脚本生命周期时显式通过 `input_set_mode(LIFECYCLE, ...)` 选择加入。`input_reload` 接受完整偏好信封；NULL+0 仅对目录来源重读，内存文档来源不能这样重读。较旧 revision、或同 revision 不同打字内容返回 `STALE`；重建引擎的时机由运行时按既有组字规则决定。

所有输入/输出结构先填 `struct_size = sizeof(结构体)`。`input_result`、`input_view_data`、`input_candidate_data` 中字符串只借用到同一句柄的下一次调用，连只读的 `input_view`、`input_candidate`、`input_view_json` 也会让上一份借用失效；需要保留就先复制。这与上文 v1 的只读调用规则不同。`view_json`、`candidates_json`、`take_events` 等交回独立分配的 JSON，必须 `msime_engine_string_free`。generation 表示候选代次，不等于偏好 revision；按页取候选用 `row`，选择用返回的整代 `seat` 和 generation，过期返回 `STALE`。

`input_free(NULL)` 成功且不做事；非空句柄成功释放后不得再次使用。脚本写回失败返回 `STORAGE`，句柄进入 closing，普通入口也返回 `STORAGE`：保留 owner 线程与旧存储上下文，在同一线程显式 `flush_all` 或重试 `input_free`，直到返回 `OK` 再销毁上下文。重试不会重复 destroy 事件或统计结算。`BUSY`、`WRONG_THREAD` 不转移句柄所有权；panic 使句柄作废，仍由 owner 释放。

### 在线结果、重排与表

G3 不发 HTTP，也不交出 provider 地址或凭据。`input_pending_query(CLOUD/AI)` 返回当前查询 JSON 或 `null`，带 generation、session 身份、query/cache key 和不透明配置摘要。原样保存查询，按 `kind` 把解析后的结果交回 `input_apply_online`；库核对会话、代次和配置，旧查询不能借新 generation 重新应用。`input_set_ai_credential` 只安装当前 endpoint 绑定的会话内存凭据，空串清除，变化会使旧 AI 查询和候选失效，不写偏好。

云/AI 的回复对象使用 `op: candidate|candidates|resolve|cloud_response`，必须包含原 `query`；分别交 `candidate`、`candidates` 或原始 `body`，可选 `source` 必须与 kind 相同。`cloud_response` 仅用于 CLOUD，还必须带请求时的 `provider_json` 快照供已有云解析器核对；这不是通用的 provider 请求/解析 ABI。翻译/释义回复为 `[{text, translation, gloss?}]`；语音待发查询启动识别轮次并返回 `{generation}`，回复为 `{text}`，取消用 `input_clear_online(VOICE)`。回复文档上限 1 MiB。provider codec 和 HTTP 描述符的对外接口属于后续 P1D-02。

`rerank_mount` 接受 `{rerank_models?, settled_model?}`，只为随后创建且未显式指定路径的会话登记默认模型位置；模型真实性与安装由宿主负责，实际内存门槛仍由库检查。`rerank_unmount` 清除默认位置并释放进程模型缓存，已持有模型的会话继续使用。`settled_start` 返回 DONE、PENDING 或 CONTINUE，PENDING 的 token 只属于该会话；`settled_poll` 的 accept 只能为 0/1，拒绝不改候选，旧 token 返回 DONE/current=0。`view_changed` 为真时重新读取 View；`settled_rerank` 是同步入口。

G5 表对象只替换出现的键，省略保持、空数组清空：`command_table: [{trigger,title,template}]`、`mention_entries: [{text,key,phone}]`、`quick_phrase_table: [{key,text}]`、`helpcode_table: {文字:编码}`（null 恢复方案表）、`typing_effect: {style?,combo_counter?,tier_sound?}`。未知/重复结构键、错误类型在任何替换前拒绝。live `tables_set` 会刷新并推进代次，刷新诊断沿用原宿主成功契约；首帧需要表时使用 `input_new_with_tables`，不能热更新后重置计数冒充初始表。

### 桌面脚本与存储

启用 `scripts` 特性且目标为 macOS、Windows 或非 ohos 的 Linux 时，`input_scripts_set` 安装 `{packs:[{id,hash,module,declaration:{permissions,hooks,memory_pages?},granted,commands?,settings?,data?}]}`。`module` 为 WASM 二进制字节数组，`data` 为字节数组的数组，不接受 WAT；`hash` 为 64 个小写十六进制字符，插件 id 不为空且不可重复。`commands` 为 `{trigger,title,extended?}` 数组，`settings` 为字符串数组。默认 16 页内存，上限 64 页；单模块不超过 256 KiB，最多 8 个插件。解释器的 fuel、权限交集和进程总账继续生效，绑定不会隐式选择加入生命周期。

授权和存储 epoch 由宿主管理。有 `persist_data` 权限时必须提供有效的 `msime_engine_script_storage`，回调只在 owner 线程调用；结构体由库复制，函数指针与 context 仍由宿主保活。read 回调写入给定缓冲的长度和 epoch，成功返回 `STORAGE_SAVED`；失败、越界长度按空存储及 epoch 0 处理。write 收到插件 id、原 epoch 和完整新字节，宿主在自己的锁内核对授权和 epoch：`STORAGE_SAVED` 接受，`STORAGE_REFUSED` 丢弃插件缓冲，`STORAGE_FAILED` 保留脏缓冲等待重试。

写回只在显式 owner flush、失焦、替换和释放的安全点发生，不在按键路径或后台线程发生。替换或释放返回 `STORAGE` 时旧回调/context 仍有效且必须保留，只有 `OK` 后才可销毁。回调内重入返回 `BUSY`；不得让 panic 或异常跨 C 边界展开。`scripts_enable` 是进程开关并交回旧值；特性关闭或移动端无解释器时保留导出并返回 `UNSUPPORTED`。

### spool、偏好与租约

`spool_open` 接受 `{dir, preferences_dir?, statistics?}`，dir 与 preferences_dir 为绝对目录，拒绝未知键；statistics 默认开启。段写入 `<dir>/v1/tmp`，fsync 后改名进 `ready`；ready 合计上限 1 MiB，丢弃最旧段并记录 `spool_dropped`。`spool_record` 的 kind 1/2 为打字统计，3/4 为活跃/崩溃遥测，payload 按 [`shared/contracts/event-spool/v1`](../../shared/contracts/event-spool/v1) 校验，单行上限 32 KiB。入队有界且不等磁盘；队列满返回 `FAILED`，不重试该条。遥测在写出时检查有效同意与 epoch，没有同意不落盘。`spool_flush` 等此前已接收记录写完，最多 5 秒；未打开时成功且不做事。

`preferences_read` 交回 `{format_version, revision, preferences, typing}`：preferences 保留盘上对象，typing 为读时迁移后的打字子集。缺文件时 revision 为 0，typing 按版本及平台取默认；不交回完整规范化 schema。`preferences_patch` 在共享的 `preferences.lock` 独占锁内比较 expected_revision，递归合并对象、null 删除、其他值整体替换；禁止改信封键和 `usage_reporting_consent`，非打字字段只能保持原形。无变化不写、不增加 revision；失配返回 `STALE`，错误不写文件、不改输出 revision。`quiesce_state` 只读有效的短期维护租约，无法读取、过期或无效均交回 0；`typing_fields` 交回编译期的版本化字段表。

`shuangpin_tables` 支持 `builtin_table {name}` 与 `custom_check {profile}`，返回原设置宿主的 JSON，其他 op 为 `UNSUPPORTED`。`lease_acquire` 的 `{user_data,dictionaries}` 必须为绝对目录；SESSION/SESSION_READ_ONLY 取共享租约，MAINTENANCE 取独占租约。timeout_ms 为 0 时只试一次，超时返回 `BUSY`；只读模式不创建目录或锁文件。句柄不绑定线程，成功后任意线程释放一次，不删除锁文件。

### 常量

返回码追加 `MSIME_ENGINE_WRONG_THREAD` 9。下面各组的编号跟着宿主层的同名概念走（`abi_1_2_numbers_follow_the_host_contract` 逐个对照 `msime_client.h`），与 v1 核心层会话的编号是两套：`MSIME_ENGINE_INPUT_COMMAND_*` 不是 `MSIME_ENGINE_COMMAND_*`。

| 组 | 常量与取值 |
|---|---|
| 按键种类 `msime_engine_key_event::kind` | `MSIME_ENGINE_INPUT_KEY_CHAR` 0、`_PUNCT` 1、`_PUNCT_ASCII` 2、`_PRESS` 3、`_TOUCH` 4；修饰键 `MSIME_ENGINE_INPUT_KEY_SHIFT` 1 |
| 按键字 `press` | 类别 `MSIME_ENGINE_KEY_CLASS_OTHER` 0、`_SPACE` 1、`_ENTER` 2、`_BACKSPACE` 3，`MSIME_ENGINE_PRESS_CLASS_MASK` 0x7F；`MSIME_ENGINE_PRESS_POINTER` 0x80、`_REPEAT` 0x100、`_PASSTHROUGH` 0x400（:1328-1330） |
| 输入命令 | `MSIME_ENGINE_INPUT_COMMAND_BACKSPACE` 0、`COMMIT_CANDIDATE` 1、`COMMIT_RAW` 2、`CANCEL` 3、`MOVE_LEFT` 4、`MOVE_RIGHT` 5、`MOVE_HOME` 6、`MOVE_END` 7、`DELETE_FORWARD` 8、`FINISH_COMPOSITION` 9、`CYCLE_KANA_VARIANT` 10、`COMMIT_READING` 11、`BACKSPACE_SEGMENT` 12、`MOVE_LEFT_SEGMENT` 13、`MOVE_RIGHT_SEGMENT` 14、`COMMIT_RAW_WITHOUT_LEARNING` 15、`OPEN_CANDIDATE_LIST` 16、`CONVERSION_LEFT` 17、`CONVERSION_RIGHT` 18、`CANCEL_AFTER_HOST_COMMIT` 19、`FINISH_ON_FOCUS_LOSS` 20、`NEXT_PAGE` 100、`PREVIOUS_PAGE` 101、`NEXT_CANDIDATE` 102、`PREVIOUS_CANDIDATE` 103、`FIRST_CANDIDATE` 104、`LAST_CANDIDATE` 105、`FIRST_CANDIDATE_OR_HOME` 106（:961-982） |
| 选择 `op` | `MSIME_ENGINE_SELECT` 0、`_SELECT_ANY` 1、`_SELECT_PIN` 2、`_SELECT_REMOVE` 3、`_SELECT_FIX_POSITION` 4、`_SELECT_CLEAR_POSITION` 5；`select_edge` 沿用 v1 的 `MSIME_ENGINE_EDGE_FIRST_HAN` 0、`_LAST_HAN` 1 |
| 会话模式 `mode` | `MSIME_ENGINE_INPUT_MODE_CHINESE_PUNCT` 1、`PAIRED_PUNCT` 2、`PUNCT_LOCK` 3（0 跟随、1 中文、2 英文）、`ENGLISH` 4、`WIDTH` 5（1 全角）、`MULTILINGUAL` 6（1 繁体）、`NINE_KEY` 7、`KEY_GRID` 8、`CAPS_LOCK` 9、`PAGE_SIZE` 10（1..=10）、`PRIVATE_SESSION` 11、`LIFECYCLE` 12；`DISPLAY_PAGE` 属于 G2，延后 |
| 组码网格 | `MSIME_ENGINE_KEY_GRID_NONE` 0、`_NINE_KEY` 1、`_FOURTEEN_KEY` 2、`_NINE_KEY_SHUANGPIN` 3、`_EIGHTEEN_KEY` 4、`_EIGHTEEN_KEY_SHUANGPIN` 5（只作取值，视图里报 4），同 `msime_client_set_key_grid`（:902） |
| 生命周期 | `MSIME_ENGINE_LIFECYCLE_FEEDBACK` 0x1、`_COMMIT_OBSERVE_ONLY` 0x4、`_HOST_HOLDS_PIECES` 0x8（:1325-1327） |
| 字段属性 | `MSIME_ENGINE_TRAIT_SECURE` 0x01、`_PRIVATE` 0x02、`_NO_SPELLCHECK` 0x04、`_FULLSCREEN` 0x08、`_VOICE_ACTIVE` 0x10、`_HOST_ENGLISH` 0x20、`_ELEVATED` 0x40、`_KNOWN` 0x80000000（:1331-1338） |
| 焦点 `msime_engine_field::op` | `MSIME_ENGINE_FOCUS` 0、`_BLUR` 1、`_ACTIVATE` 2、`_DEACTIVATE` 3、`_TRAITS` 4 |
| 结果 `status` | `MSIME_ENGINE_INPUT_HANDLED` 1<<0、`_ALLOWS_FALLBACK` 1<<1、`_VIEW_CHANGED` 1<<2、`_HAS_COMMIT` 1<<3、`_HAS_CURSOR_SUFFIX` 1<<4、`_COUNTS_AS_TYPING` 1<<5、`_COMMIT_SCRIPT_CONVERSION` 1<<6、`_HAS_DIAGNOSTIC` 1<<7 |
| 声音 `sound_cue` | `MSIME_ENGINE_SOUND_CUE_NONE` 0、`_KEY` 1（位 8-15 是按键类别）、`_COMMIT` 2 |
| 上屏来源 `commit_source` | `MSIME_ENGINE_COMMIT_SOURCE_SELECTION` 0、`_RAW` 1、`_HELD_FLUSH` 2、`_SCHEME_TEXT` 3、`_FOCUS_LOSS` 4（host-api `lifecycle.rs` 的 `CommitOrigin`） |
| 视图 `flags` | `MSIME_ENGINE_VIEW_PREDICTION` 1<<0、`_REQUIRES_CANDIDATE_SELECTION` 1<<1、`_CHINESE_TEXT` 1<<2、`_SCRIPT_CONVERSION` 1<<3、`_NINE_KEY` 1<<4、`_GRID_COMPOSING` 1<<5、`_DEDICATED_ENGLISH` 1<<6、`_FOCUSED` 1<<7、`_CANDIDATE_LIST_OPEN` 1<<8、`_CARET_EDIT_SUFFIX` 1<<9、`_FULLWIDTH` 1<<10、`_MICROSOFT_SHUANGPIN` 1<<11、`_ANSWERED_BY_PINYIN_FALLBACK` 1<<12、`_GRID_HELPCODE_AVAILABLE` 1<<13、`_NINE_KEY_SINGLE_CHARACTER` 1<<14；`MSIME_ENGINE_NO_ROW` 0xFFFFFFFF |
| 候选 `flags` | `MSIME_ENGINE_INPUT_CANDIDATE_HIGHLIGHTED` 1<<0、`_CORRECTED` 1<<1、`_CONFIDENT_CORRECTION` 1<<2、`_TRANSLATION_RESERVED` 1<<3 |
| 打字特效事件 | `MSIME_ENGINE_TYPING_EVENT_OTHER` 0、`_SPACE` 1、`_ENTER` 2、`_BACKSPACE` 3、`_COMMIT` 4、`_DELETE` 5、`_REPEAT` 0x100、`_QUIET` 0x200（:1348-1349） |
| 打字特效回答 | `MSIME_ENGINE_TYPING_COMBO_MASK` 0xFFFF、`_TIER_UP` 1<<16、`_STYLE_MASK` 0x7<<17 与 `_STYLE_SHIFT` 17（`_STYLE_OFF` 0、`_FLASH` 1、`_SPARKS` 2、`_POWER_MODE` 3）、`_TIER_SOUND_DUE` 1<<20（:1350） |
| 网格 `op` | `MSIME_ENGINE_GRID_KEY` 0、`_GRID_HELPCODE_BEGIN` 1、`_EXACT` 2、`_CLEAR` 3、`_GROUP` 4（host-api `ffi/input.rs:375-385` 的 op 0、1、2、3） |
| 九键 `op` | `MSIME_ENGINE_NINE_KEY_CHOOSE_SPELLING` 0、`_SET_FILTER` 1（保留，1.2 返回 `UNSUPPORTED`） |
| 在线 `kind` | `MSIME_ENGINE_ONLINE_CLOUD` 0、`_AI` 1、`_TRANSLATION` 2、`_GLOSS` 3、`_VOICE` 4 |
| 停顿重排 `status` | `MSIME_ENGINE_SETTLED_DONE` 0、`_PENDING` 1、`_CONTINUE` 2 |
| 脚本存储回调的返回值 | `MSIME_ENGINE_STORAGE_SAVED` 0、`_REFUSED` 1、`_FAILED` 2 |
| spool `kind` | `MSIME_ENGINE_SPOOL_TYPING_SELECTIONS` 1、`_TYPING_EFFICIENCY` 2；遥测只在偏好同意使用情况上报时写：`_TELEMETRY_ACTIVE` 3、`_TELEMETRY_CRASH` 4（与 `shared/contracts/event-spool/v1/README.md` 一致） |
| 租约 `mode` | `MSIME_ENGINE_LEASE_SESSION` 0、`_SESSION_READ_ONLY` 1、`_MAINTENANCE` 2（`msime_engine::DictionaryAccess` 的 `try_session`、`try_session_read_only`、`try_maintenance`） |

方案、本地模式和候选来源沿用 v1 的 `MSIME_ENGINE_SCHEME_*`、`MSIME_ENGINE_LOCAL_MODE_*`、`MSIME_ENGINE_SOURCE_*`，它们与宿主层的编号本来就相同。

### 结构体

- `msime_engine_input`、`msime_engine_lease`：不透明句柄。
- `msime_engine_key_event`（入）：`kind`、`codepoint`（UTF-32，解除 v1 只收 ASCII 的限制；P1 的 runtime 还没有非 ASCII 的按键动作，大于 0x7F 的字符返回 `UNSUPPORTED`）、`modifiers`、`press`、`caps_lock`、`context_before`、`geometry_id`、`x`、`y`。
- `msime_engine_input_result`（出）：`status`、`generation`、`caret`、`selected_position`、`efficiency_rank`、`tail_chars`、`sound_cue`、`typing_effect`、`commit_source`、`commit_scheme`、`commit_local_mode`、`answer`，字符串 `commit`、`commit_cursor_suffix`、`preedit`、`diagnostic`。
- `msime_engine_input_view_data`（出）：组字区和候选窗的热路径字段；其余 View 字段（`nine_key_spellings`、标点样式、译文的字节范围等）只在 `msime_engine_input_view_json` 里。
- `msime_engine_input_candidate_data`（出）：当前页的一行。
- `msime_engine_field`（入）：`op` 与 `traits`。
- `msime_engine_settled_result`（出）：`status`、`token`、`moved`、`current`、`view_changed`、`padding`。
- `msime_engine_script_storage`（入）：`context` 与 `read`、`write` 两个回调（`msime_engine_storage_read`、`msime_engine_storage_write`）。授权和存储代次归宿主（Go），库不读授权文件；回调只在句柄的线程上被调用。

### 线程

- **输入句柄绑定线程。** `msime_engine_input` 记下创建它的线程，从别的线程调用它的任何函数（包括 `msime_engine_input_free`）返回 `MSIME_ENGINE_WRONG_THREAD`，句柄原样不动；同一线程上的重入调用返回 `MSIME_ENGINE_BUSY`；库里的 panic 返回 `MSIME_ENGINE_PANIC` 并让句柄作废。原因是会话里有不能跨线程的状态（候选变换和指令提供者没有 `Send` 约束，脚本集在生命周期和变换之间以 `Rc` 共享），今天 host-api 的会话表本来就是 `thread_local`。这与 v1 的 `msime_engine_session` 不同，后者可以在线程之间换。engine-go 给每个句柄开一条 `runtime.LockOSThread` 钉住的 worker，正好满足它。
- 进程级函数（`msime_engine_flush_all`、`rerank_mount`/`unmount`、`scripts_enable`、`spool_*`、`preferences_*`、`quiesce_state`、`typing_fields`、`shuangpin_tables`、`lease_*`）可以在任何线程上调用。租约也不绑定线程：它只持有打开的锁文件。
- `msime_engine_flush_all` 立即刷新调用线程的空闲句柄与脚本存储；异线程和正忙的句柄只登记统计刷新，下一次 owner 调用处理统计，不在后续按键调用里执行 C 存储回调。最后刷新 spool 和调用线程的个人学习。closing 句柄可在 owner 显式 flush 中重试存储，存储回调内再次 flush 返回 `BUSY`。
- 引擎有按线程缓存的数据（释义、学习日志、词格解码），所以同一个句柄固定在一条线程上也让缓存命中。

### ABI 1.3：有状态 E2E codec

可选 `clipboard-codec` 特性提供云剪贴板与输入习惯同步的共享 sans-IO 驱动。`msime_engine_e2e_drive` 沿用 `{start,keystore?,device_name?,domain?}` 或 `{resume,response,domain?}`，返回下一步请求、不透明状态、结果或错误；`msime_engine_e2e_keystore` 执行密钥串有效性与保存身份冲突检查。宿主持有凭据、执行 HTTP，并在跨进程锁和登录代次检查内保存密钥串；引擎不做 I/O。drive 输入最多 16 MiB，覆盖 2 MiB HTTP 正文的最坏 JSON 转义膨胀和状态；HTTP 原始正文仍单独受宿主上限约束，keystore 检查最多 64 KiB。输出可能含私钥状态，不得记录或传往远端，用 `msime_engine_string_free` 释放。未启用特性时两个符号仍存在，返回 `UNSUPPORTED`。完整 JSON 形状见[云剪贴板协议](../../docs/cloud-clipboard-e2e.md)。

这两个函数属于 ABI 1.3，原 1.2 函数、常量和布局保持不变。Go 绑定保留最低 ABI 1.1，只在库的次版本达到 3 时装载 E2E group；旧 1.2 库仍可使用既有 group，调用 E2E 返回 `StatusUnsupported`。

### ABI 1.4：词库状态修订号

`msime_engine_dictionary_state_revision` 复用引擎的只读词库状态扫描和 SHA-256 framing，交回 Go 冷路径使用的十六进制修订号。旧 ABI 1.3 库继续可加载，调用该函数时返回 `StatusUnsupported`。

### ABI 1.5：Engine 词库状态暂存

`msime_engine_snapshot_stage` 从 Go 回调流接收已校验的状态记录，在独占新目录中创建词库代次。记录回调返回正的 JSON 字节数，返回 0 表示 EOF，负数表示传输失败。成功返回四个新代次根目录 JSON。目录交换和激活仍由后续 ABI 负责。

### ABI 1.6：Engine 表情目录

`msime_engine_emoji_catalog` 读取 Engine 资源目录中的表情、颜文字和符号目录，支持分类列表、符号父分类、普通分页和带游标分页。查询请求沿用 `emoji_catalog_request` 的 JSON 形状，插件符号组不属于资源数据库，返回 `UNSUPPORTED` 交给宿主处理。

### ABI 1.7：Engine 英文补全

`msime_engine_english_completions` 读取 Engine 的英文词库，支持英文前缀补全、纠错和手机候选栏合并展示，查询请求沿用 `english_completions_request` 的 JSON 形状。

### ABI 1.8：Engine 读音查询

`msime_engine_pronunciation` 读取资源目录旁的英文与多语言读音表，保留 `pronunciation_request` 的代次和请求顺序。

ABI 1.27 新增 `msime_engine_pronunciation_lookup`。Engine 只返回 Go 读音编排器请求的片段，Go 负责英文释义拆词、目标语言首项清洗、大小写回查和最终响应。ABI 1.26 及更早库继续提供完整的 `msime_engine_pronunciation` 兼容函数。

`msime_engine_handwriting_local` 使用随包模型识别一个笔画单元。多字手写的分格与候选组合仍由桌面宿主负责。

`msime_engine_gloss_breakdown` 读取资源旁的中英文拆词表，返回候选的逐词英文释义。

ABI 1.27 新增 `msime_engine_gloss_lookup`。它只返回 Go 拆词器请求的释义片段，资源数据库仍由 Engine 独占读取，Go 负责学习者短语、最长匹配与结果 JSON。ABI 1.26 及更早库继续提供完整的 `msime_engine_gloss_breakdown` 兼容函数。

`msime_engine_learned_translation` 查询或写入 Engine 所有的私有已学习释义。

`msime_engine_dictionary_hans_entries` 使用 Engine 的只读主词库把纯汉字文本转换为可导入的拼音词条。

ABI 1.27 新增 `msime_engine_dictionary_hans_lookup`。Engine 只返回词条对应的拼音数组，Go 完成文本过滤、结果限制和导入条目编排。ABI 1.26 及更早库继续提供完整的 `msime_engine_dictionary_hans_entries` 兼容函数。

ABI 1.28 新增 `msime_engine_candidate_gloss`。Engine 持有英文和非英文离线释义数据库，Go service 通过窄接口请求候选释义，返回带代次的位置安全结果。移动宿主在查询失败时保留原生回退。

ABI 1.29 新增 `msime_engine_input_glide`。它接收旧 `msime_client_glide` 的轨迹 JSON，在独立输入会话的 owner 线程上执行滑行动作并返回同一份结果结构。旧 ABI 没有此函数时，移动宿主保留原生回退。

### ABI 1.13：Engine 五笔查码

`msime_engine_wubi_codes` 使用 Engine 当前资源和代次中的五笔码表，返回与 `settings_dictionary` 的 `wubi_codes` 操作相同的 JSON。查询只读码表，不取得词库维护租约，Go 设置服务因此可以接管查码而把编辑、导入、快照和同步继续交给 Rust。

### ABI 1.14：Engine 只读词库列表

`msime_engine_dictionary_request` 接收四个运行时根目录、启用方案和 `{"operation":"list"}` 请求，在 Engine 内取得共享词库租约并保留代次的主词库可用性。旧接口支持无查询、无 `user_only`、可选词库种类的个人分页，返回 `{entries,has_more}`；其它操作和筛选明确返回 `UNSUPPORTED`。此接口保持兼容，不扩展语义；现行 Go 业务使用 ABI 1.19 读取原语。

### ABI 1.15：脚本模块独立校验

`msime_engine_script_validate` 接收 Wasm 字节和 `{permissions,hooks,memory_pages?}` 声明对象，复用运行时的模块校验，不建立输入会话、不实例化、不执行、不访问文件。声明限 16 KiB，模块沿用 256 KiB 上限；默认内存 16 页，未改变任何现有预算。声明拒绝重复字段、未知字段、非对象、未知或重复的能力和钩子。

返回 `OK` 时分配结果 JSON：校验通过为 `null`，模块不合规为 `{reason,detail}`。`reason` 是运行时的封闭诊断码，`detail` 给插件作者展示，可能包含模块里的名称，不应写进日志。Go 授权页将详情放进既有的插件错误；不把模块问题写入线程局部 ABI 错误。错误参数、panic 或未编入桌面脚本返回非零状态且保持输出指针原值。结果用 `msime_engine_string_free` 释放，所有输入借用只持续到函数返回。空模块允许 `NULL` 配零长度，返回 `not_binary` 模块问题。

此函数可在任意线程并发调用，不依赖进程脚本启停开关。管理端必须先核对同一份包快照的哈希，再调用校验；本接口不授予权限，也不读写授权或存储文档。

### ABI 1.16：构建信息

`msime_engine_build_info` 返回 `{debug_assertions:bool,scripts:bool}`。`scripts` 表示目标编入桌面解释器，不表示运行时开启；`debug_assertions` 来自此 Rust 库的编译条件。查询无需会话，不执行脚本或访问文件，可在任意线程调用；成功结果用 `msime_engine_string_free` 释放，NULL 输出返回 `NULL` 状态，失败保持输出原值。迁移中的 Go 管理端用它保留缺少授权页时的开发构建例外，模块校验成功但旧库缺少此接口时，在持久化之前回退。

### ABI 1.17：等待脚本与授权代次

`msime_engine_input_scripts_set` 的包对象可追加 `pending:true`，同时 `module` 与 `data` 必须为空。等待项保留授权位置、声明、指令与设置，只能复用同哈希已经校验并编译的缓存；没有缓存就等待，不能把空模块提交编译并永久记作无效。补回同哈希的已批准字节后，以非等待包重新绑定即可登记后台编译。等待项照常占用八个启用位置，不把后面的授权提前补入。

顶层可追加 `grants_revision:{epoch,value}`，两字段均为小于 2^53 的非负整数。只有整份计划成功后才观察代次，严格更大的二元代次恢复该配置域的熔断；相同、较小代次和失败替换均不复位。省略此字段时沿用原 owner 模式的行为。没有增加 C 符号或改变结构体布局；旧输入仍可使用，新字段只发给 ABI 1.17 及以上的库。

### ABI 1.18：owner 停用记录

`msime_engine_input_scripts_health_adopt(input, existing)` 接收旧诊断文件是否存在（0 或 1），只在 owner 计划已经挂接、选择了生命周期且进程脚本开关开启时接管一次；不查文件，不立即发布。文件存在时下一次安全点会清理上一进程的旧停用记录。

`msime_engine_input_scripts_health_flush(input, write, context)` 在失焦或显式重载等安全点同步交出排序的记录数组，每项只有 `id`、`hash`、`disabled`（`invalid`、`init`、`failed`、`slow`）。没有变化不回调，绝不输出失败次数、具体原因或输入文本。回调只在本次调用内有效，返回 OK 才完成发布；失败返回 STORAGE 并保留重试。回调期间不持健康注册表锁，同一配置域不能有第二次发布越过它；期间产生的新变化留给下一次。已接管的待发布变化在关闭开关后仍可写回，没有运行脚本的设置进程不能接管别人留下的文件。

关闭使用 `msime_engine_input_free_with_script_health`：先执行一次 destroy，再写回存储并发布 destroy 的组字结束事件可能产生的停用，全部成功后释放句柄。失败保留已关闭的 owner，只可重试此函数或显式安全点写回；不能继续输入或改用旧 free 跳过诊断。回调内同会话重入返回 BUSY。未编入解释器时三个新函数都保留导出并返回 UNSUPPORTED。原 `input_free` 不变，没有修改 C 结构体布局。

### ABI 1.19：词库读取原语

`msime_engine_dictionary_read(paths_json, request_json, output)` 只提供 `personal`、`table`、`export`、`resource` 四种读取原语，不接收 HostOptions 或设置业务动作。四个根目录和 `enabled_schemes` 必填，可选词库路径由 Go 在请求范围内按下载／资源包／记录目录规则解析。路径与请求各至多 64 KiB。

选项组装不创建目录或准备代次，路径由各原语按实际用途校验；资源浏览不因未使用的缓存路径是符号链接或相对路径而拒绝。用户数据与代次仍经共享租约校验。

每种请求都带 `offset`、`limit`；`personal` 可选 `kind`，其余要求 `kind`，`table` 和 `resource` 还要求 `query`。返回 `{entries,has_more,available}`，每行含 `kind,key,value,weight`；能判定来源的原语另含 `user_inserted`。个人页只含个人行；码表页保留内置与个人来源；导出页使用 Engine 现有的已学习行口径，不伪造或输出来源；资源页给出真实可用性。

Go 持有跨页共享租约，原语内部也取得共享租约。列表分流、500 条分块／20,000 条扫描预算、来源标签和文本导出由 Go 持有。原 ABI 1.14 的 `msime_engine_dictionary_request` 不变，新 binding 独立要求 minor 19，旧库明确 Unsupported，不把新请求退化为旧个人页。

### ABI 1.20：全库导出分页

`msime_engine_dictionary_read` 追加 `export_all`，必填 `include_learned_pinyin`、`offset`、`limit`，返回相同的页形状，不输出来源。它只包装 Engine 既有的全库导出顺序；不按种类过滤，不计数。Go 持有计数的全库扫描预算、种类筛选和 `complete` 标记；不能通过逐种类导出替换全库扫描。Go 的 `DictionaryExportRead` 独立要求 minor 20，旧库明确 Unsupported；既有 1.19 请求及静态符号表保持。

### ABI 1.22：学习记录计数

`Library.DictionaryLearningCount(paths)` 读取 Engine 的学习日志，返回不含用户自建词条的调频、删除、固定位置和选词计数条数，以及输入习惯条数。输入习惯日志不可读时第二个返回值为 `nil`；学习日志本身不可读时返回错误。该函数只读并独立要求 ABI 1.22，旧库通过 `StatusUnsupported` 明确报告缺少能力。

### ABI 1.23：输入习惯导出

`msime_engine_dictionary_learning_habits` 只读扫描 Engine 的输入习惯表，通过回调交付严格 JSON 行，并返回不适合备份格式的跳过行数。Go 负责 NDJSON header、footer、SHA-256 和原子文件替换，旧库通过 `StatusUnsupported` 明确报告缺少该函数。

### ABI 1.24：词库状态导出

`msime_engine_dictionary_state_stream` 只读扫描 Engine 的学习状态，交付 Go 生成快照中的 overlay、position 和 selection 记录。Go 持有快照排序、校验和、文件替换和错误封装，旧库通过 `StatusUnsupported` 明确报告缺少该函数。

### ABI 1.25：词库状态合并

`msime_engine_dictionary_state_merge` 在独占维护窗口内合并 Go 交付的学习记录，返回写入、保留和跳过统计。Go 负责待合并文件的认领和重试，旧库通过 `StatusUnsupported` 明确报告缺少该函数。

### ABI 1.26：输入习惯合并

`msime_engine_dictionary_learning_habits_merge` 在独占维护窗口内合并 Go 交付的六类输入习惯，返回写入、保留和修剪统计。Go 负责待合并文件的认领和重试，旧库通过 `StatusUnsupported` 明确报告缺少该函数。

### 以后的追加（1.27 起）

设计 2.4 节其余的函数不在 1.20 里，各自以 1.23 起的追加版本发布，这些名字保留：

- G1：`msime_engine_input_reload_resolved`。
- G2：`msime_engine_input_smart_punctuation`、`msime_engine_input_english_completions`、`msime_engine_cross_commit_spacing`、`msime_engine_language_cycle`，以及 `MSIME_ENGINE_NINE_KEY_SET_FILTER` 与会话模式 `DISPLAY_PAGE`（`msime_client_set_display_page`，:1040）。
- G3：`msime_engine_codec_request`、`msime_engine_codec_parse`（在线编解码器，含设计 10.1 问题 10 的账号类协议）。
- G5：`msime_engine_script_run`（`msime-pack run`）。
- G8：`msime_engine_dictionary_request`、`msime_engine_dictionary_state_export`、`msime_engine_dictionary_state_merge`、`msime_engine_learning_export`、`msime_engine_learning_merge`、`msime_engine_snapshot_stage`、`msime_engine_snapshot_discard`、`msime_engine_prepare_host`、`msime_engine_gloss_request`、`msime_engine_handwriting`、`msime_engine_convert_chinese`、`msime_engine_hanzi_to_pinyin`、`msime_engine_validate`、`msime_engine_backend_execute`、`msime_engine_release_gloss_caches`，以及 `msime_engine_shuangpin_tables` 的其余 op（按键提示、零声母、九键双拼布局、辅助码表）。
- Android 的 JNI 桥（`jni/msime_engine_jni.c`）。

这些预留名字不是可调用导出，阶段分配如下；实现时按新的 ABI 次版本追加，不把缺少能力包装成成功。

| 工作包 | 范围与接入阶段 |
| --- | --- |
| P1D-01 | G8 冷路径，在 P3 B2 前；`dictionary_request` 的联网 Updates 操作由 Go 负责 |
| P1D-02 | G3 provider codec 与描述符，覆盖 P3 B5 和 P5 的宿主在线链路 |
| P1D-03 | G2 其余触屏/上下文入口及 Android JNI，在 P5 前 |
| P1D-04 | `script_run` 与包运行核心，在 P6 前 |
| P1D-05 | engine-wasm 的 runtime 配置，P1 后独立推进，不改变当前 wasm 接口 |
| P1D-06 | WebDAV 中继的 sans-IO 驱动，在 P5 前 |
| P1D-07 | runtime 的许可证重写核验与翻转，首次对外发布前 |
| P1D-08 | 测量示例搬迁，沿后续独立工作包推进 |
| P1D-09 | `input_reload_resolved`、`input_typing_effect_settings`、进程缓存释放，在后续宿主切换所需窗口追加 |

### 过渡期：一个进程只有一份引擎

P1 到 P4 之间，`libmsime_host_api`（P2-51 删掉设置宿主之前还有 `libmsime_settings_host`）依赖这个 crate 的 rlib，同一份库里同时导出 `msime_client_*` 和 `msime_engine_*`。engine-go 的 `MSIME_ENGINE_LIB` 指向那同一个文件，宿主在迁移中途也只链接这一个库；iOS 上 engine-go 的静态变体解析 app 已经链接的 `libmsime_host_api.a` 里的 `msime_engine_*`，不再另链一份 `libmsime_engine.a`。两份 Rust staticlib 进同一个 Mach-O 会带两份引擎、两份 SQLite。

## 不在这个 ABI 里

这一节说的是 v1 的会话接口；其中在线候选、宿主喂入的表、九键与 14 键、触点和停顿重排从 1.2 起经输入句柄提供，见上面的 [ABI 1.2](#abi-12)。

- 在线、云与 AI 候选；插件指令；翻译与释义；宿主喂入的表（指令表、联系人、快捷短语表）。依赖这些表的 `/` 指令和 `@` 名单两个本地模式因此固定关着，`local_modes` 里没有它们。
- 同步与备份；只为 msime 自己的基准测试公开的接口；排序内部与重排模型；实验性能力（多语言、日文混输、触点与滑行、九键与 14 键、手写、emoji 目录、英文补全与音标）。
- 整句只给引擎认为最好的那一种读法（`sentence_alternatives` 固定为假），候选是引擎原始的顺序：其余读法要前端自己重排和裁剪，这个 ABI 不替前端做这件事。
- 宿主自己补全成对标点后的配对修正（`balance_paired_punctuation_after_auto_close`）和单个会话的清缓存（`reset_cache`）：前者只有替应用自动补右括号的宿主用得上，后者的内存回收由进程级的 `msime_engine_release_caches` 承担。

## 许可证

这个目录里的代码（`src/`、`include/`、`examples/`、`tests/`）以 Mozilla Public License 2.0 发布，全文在 [`LICENSE`](LICENSE)，不附 Exhibit B（与 GPL 兼容）：

> This Source Code Form is subject to the terms of the Mozilla Public License, v. 2.0. If a copy of the MPL was not distributed with this file, You can obtain one at https://mozilla.org/MPL/2.0/.

向这个目录提交的贡献同样以 MPL-2.0 授权。

它链接的 `msime-engine` 和 `msime-path-trust` 同样是 MPL-2.0，所以从这里构建出的二进制整体按 MPL-2.0 分发；链接进去的第三方 crate 和编进引擎的数据表保留各自的许可证。仓库其余部分仍是 GPL-3.0-only。

Go 核心迁移的 P1 期间（内部实验，不发布），这个 crate 还链接 `msime-engine-runtime`，它在外部作者的存活行重写完、核验之前仍是 GPL-3.0-only（设计 10.1 节问题 1），所以这期间构建出的二进制不能按 MPL-2.0 分发，crate 也不打包发布：CI 的打包和文档步骤暂时不含它（设计 10.3 节「engine-capi 的发布」）。`msime-engine-runtime` 改为 MPL-2.0 之后再决定两者是否一起发布。
