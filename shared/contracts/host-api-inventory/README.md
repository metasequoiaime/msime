# host-api export inventory

`exports.json` lists every `msime_client_*` function of `crates/host-api`, once each, with the group and ABI 1.2 target it moves to in the go-core design (`.agents/notes/proposed/architecture/2026-11-15-nsgo-go-core.md`, sections 2.4 and 10.1) and the host processes that call it today. It is the input to P1 of that design.

## Producing and checking it

```
python3 -I scripts/gen-host-api-inventory.py           # regenerate exports.json and print the totals
python3 -I scripts/gen-host-api-inventory.py --check   # fail if exports.json is stale or the classification is incomplete
python3 -I scripts/test-host-api-inventory.py          # fail if the header, the Rust exports and exports.json disagree
```

The generator needs PyYAML (already used by `scripts/test-windows-package-managers.py`) to read `platforms/ios/project.yml`. Nothing else outside the standard library. The totals (header functions, inline helpers, Rust exports, per group, per process, JNI entries) are computed on every run and printed; neither this file nor the scripts hard-code them. `--check` also fails after any change to a caller anywhere in the scanned tree, which is the point: the file describes the tree it was generated from.

## Two inputs

- Facts, parsed on every run:
  - `crates/host-api/include/msime_client.h`: function declarations (statements at file scope with a parameter list), the `static inline` helpers, and type names (typedefs, struct and enum tags). Comments and preprocessor lines are ignored.
  - `#[no_mangle]` items under `crates/host-api/src` (test files excluded), with their file, line and `#[cfg]` attributes.
  - `crates/host-api/src/dispatch/table.rs`: whether the dispatcher (`msime_client_call`) adapts the export as a row, or which excluded list names it.
  - Caller references in `platforms/`, `shared/`, `apps/`, `packages/`, `tools/` and `scripts/` (skipping `target/`, `node_modules/` and other build output directories, and this directory).
- Judgement, kept by hand in `classification.json`: per export the group, a feature area, the target and, where the code alone does not decide it, `why` with `file:line` citations. `gap` says what ABI 1.2 does not cover yet. The generator refuses an export missing from the classification, a classification entry that is not an export, a group that contradicts the mechanical signal without a `why`, and any citation whose file or line does not exist.

## Fields of one export

- `group`: A session and keystroke; B engine-backed, no session (including the sans-IO codecs); C host preparation and resources; D services.
- `signal_group`: what the code says without judgement. It is A when the dispatcher lists the export in `SESSION_EXPORTS` or the first parameter is `uint64_t session`, and null otherwise.
- `ambiguous`: true when the group differs from the signal or the classification needed a `why`. Every ambiguous export has a cited `why`.
- `area`: feature area (`keystroke`, `online`, `account`, `cloud-clipboard`, `clipboard-history`, `vocabulary`, `ai-chat`, `gloss`, `translation`, `voice`, `preferences`, ...). The iOS keyboard sets are grouped by it.
- `target_kind` and `target`:
  - `engine`: a libmsime_engine function, with `abi_group` G1 to G8 from design section 2.4, or `v1` for a function libmsime_engine already has.
  - `codec`: `codec:<PROVIDER>` through `msime_engine_codec_request` and `msime_engine_codec_parse` (G3). `AI_CHAT`, `ACCOUNT_GLOSS`, `CLIPBOARD_E2E` and `CLIPBOARD_RELAY` are not in the provider list of section 2.4; decision 10 (section 10.1) adds them, and their `gap` says so.
  - `go`: `go:<package>` in the Go core layout of section 3.1. `go:core/ipc` marks a provider-socket client that becomes a core-ipc/v1 call.
  - `native`: code that stays or moves into a native host rather than into Go or the library.
- `callers`: per process, every reference as `path:line`, with how it was reached when that is not a direct name (`msime_client_call method`, `msime_host_api Rust API`, the Swift function table, or `Java file -> client_jni.cpp:line`). `caller_processes` lists the keys and `no_caller` is true when there are none. `other_references` holds references in tests, tools and build scripts, which are not processes.

## How a file is assigned to a process

C, C++ and Objective-C are followed through the build definitions and `#include`/`#import`. CMake files are parsed for `add_executable`, `add_library`, `target_sources`, `target_link_libraries`, `target_include_directories`, `include_directories`, `set`, `list(APPEND)` and `file(GLOB)`; conditions are not evaluated, so every configuration is included. A linked static library contributes a source file when the header with the same stem is reached, the way the linker pulls archive members. Two CMake `foreach` loops that add sources to whichever target compiles a given file are written out in the generator (`COMPANION_SOURCES`, from `platforms/macos/CMakeLists.txt:1653-1673`).

| process | binaries and roots |
|---|---|
| `macos-imk` | CMake target `MSIMEClientInputMethod` (`platforms/macos/CMakeLists.txt:180`) |
| `macos-imk-swift-backend` | the `MSIME_BACKEND_SWIFT` globs (`platforms/macos/CMakeLists.txt:189-197`); it calls host-api only through the `msime_rust_client` table of `shared/backend/rust/MSIMERustClient.h`, so an entry counts when a Swift file of the process names it in `BackendRustClient.call`, `callBlocking`, `cancel` or a wrapper such as `chatStream` |
| `windows-tip` | CMake target `msime-tsf` (`platforms/windows/tsf/CMakeLists.txt:382`) |
| `windows-server` | `msime-client-server`, `msime-client-prepare` and `msime-client-watchdog` (`platforms/windows/CMakeLists.txt:2202-2244`) |
| `windows-panels` | `msime-client-panels` or `msime-client-panels-win7` (`platforms/windows/panels/win7/CMakeLists.txt:49`) |
| `windows-settings` | `platforms/windows/settings/MSIME.Settings.vcxproj` and CMake target `msime-client-settings-win7` |
| `linux-ibus` | `msime-linux-ibus` (`platforms/linux/CMakeLists.txt:233`) |
| `linux-fcitx5` | `msime-fcitx5` (`platforms/linux/fcitx5/CMakeLists.txt:89`) |
| `linux-helpers` | the helper executables of `platforms/linux/CMakeLists.txt:119-310` |
| `linux-python-services` | Python under `platforms/linux/scripts` (ctypes on the host library) and `msime-python-crash` |
| `ios-app`, `ios-keyboard` | the sources of the XcodeGen targets `MSIMEApp` and `MSIMEKeyboardExtension` in `platforms/ios/project.yml`, with their `includes` and `excludes`, plus the keyboard's bridging header. The iOS app also fills the Swift function table, handled as for the macOS backend |
| `android-ime`, `android-main`, `android-app` | Java under `platforms/android/java`, by reachability from the components of `platforms/android/AndroidManifest.xml`. `android-ime` starts from the `:ime` components, `android-app` from `NsgoSettingsActivity` (the Java that hosts the NSGo settings in the main process), and `android-main` from every other main-process component. A class is reached through the identifiers and imports it names, and through class names in string literals (reflective registration); the literals of `PageId` count only for `SettingsNavigator`, which instantiates them. Reachability never enters another manifest component, which runs in its own process. Java calls `NativeClient` methods; the generator follows each public method to the `native` methods it reaches and from there to the `JNIEXPORT` entry in `platforms/android/native/client_jni.cpp` and the exports that entry (and the file's helpers) calls. Headers of `libmsime_android.so` (`platforms/android/build-native.sh:76-80`) count for every Android process that loads it |
| `harmony` | `client_napi.cpp` and the other sources of `platforms/harmony/build-native.sh:68-75`, through includes, and every other non-test file under `platforms/harmony` and `apps/harmony` |
| `nsgo-settings` | Go under `apps/settings-nsgo` outside tests and test helper packages: direct names, and dispatcher method names it hands to `msime_client_call` (a literal passed straight to `Call`/`Start`/`Has`, a constant named for a method or cancel target, or the `Name` of a method spec) |
| `tauri` | `apps/desktop`; it links `msime-host-api` as a Rust crate and never calls the C symbols, so an export counts when its Rust body calls a function Tauri also calls through `msime_host_api::`. The evidence names that function; some are the export's whole implementation (`dictionary_request_json`), some only a helper it shares (`bundled_resource_root`), so read these as "Tauri runs the same Rust code", not as calls of the export |

## Sets

- `sets.windows-tip` and `sets.windows-tip-targets`: what the TIP calls today, with targets. The three telemetry exports have no libmsime_engine target; the rest map to G1, G3, G4, G7 or v1 functions.
- `sets.ios-keyboard`: what the keyboard extension target compiles, by area. `sets.ios-keyboard-reachable` keeps only calls in files reachable from the principal class `KeyboardViewController` through the top-level and nested names they use (an identifier-level over-approximation). `sets.ios-keyboard-without-engine-target` lists the keyboard's exports whose target is Go or native, which need resolved output, the spool or a decision.
- `sets.per_process`: every process's exports.
- `android_jni`: one row per `JNIEXPORT` in `client_jni.cpp`: the Java method, the exports it reaches, their targets, the Java callers per process, and `maps_to`. `engine-jni-shim` means every export it reaches targets a G1 to G5 function of libmsime_engine or a v1 primitive that acts on the calling process's engine (flush, cache release), which `:ime` calls in process through `crates/engine-capi/jni/msime_engine_jni.c`; `core:<methods>` means a `:core` method named after the wire v1 method; `native-only` means the entry calls no host-api export (crash capture, local speech).

## Limits

- Caller detection is textual on comment-free code. A name in a string literal counts (Python `ctypes` attribute access, Go method strings, Swift selectors); a name in a comment does not.
- Build conditions are not evaluated, so a process lists what any of its configurations may call.
- Java and Swift reachability are identifier-based: a class counts as reached when reached code names it, whether or not that code runs. A class only ever reached through reflection other than the string literals described above would be missed, so the generator fails when a Java file that calls `NativeClient` is reached from no manifest component.
- Whether a compiled call runs at run time is not checked.
