# P1 base: platform package manifests

P1's exit condition 「各平台出包不变」 (design `.agents/notes/proposed/architecture/2026-11-15-nsgo-go-core.md`, section 8) is checked against these manifests. Each `*.json` here describes one product as built at the P1 base commit **4384f7f2430444d88c0321a66067feae8e772770**, in a detached worktree of that commit with nothing changed except one untracked file, a copy of `scripts/check-platform-packages-unchanged.py` (the commit does not have it yet; no build reads `scripts/`). The manifest format and the comparison rules are in that script's docstring; in short, `--compare BASE CANDIDATE` requires the same file list, formats, needed libraries, install names, zip entries, msime_client_* and msime_settings_host_* exports, and every base msime_engine_* export, and reports msime_engine_* additions and sizes without failing.

Every product was built on the Mac Studio through `rbuild`, run from the base worktree, on 2026-11-16 (work package P1C-04). The Studio: macOS 27.2.1 (26B131) arm64, Xcode 27.1 (27A9275), rustc 1.97.1 (8bab26f4f 2026-07-14) from `rust-toolchain.toml`, Homebrew LLVM 23.1.1 for the manifest tools. Each manifest's `recorded` block repeats the command, the commit, the machine and the tool versions. The manifest was written on the Studio in the same `rbuild` command as the build, and only the JSON was pulled back.

## Rebuilding at the exit

Build each product with the command in its row from the root of the worktree being checked, then write its manifest to `target/p1-exit-packages/<same file name>` with the `--make` line shown, pull it, and compare:

```
for f in docs/measurements/2026-11-go-core-p1/packages-baseline/*.json; do
  timeout 60 python3 -I scripts/check-platform-packages-unchanged.py --compare "$f" "target/p1-exit-packages/$(basename "$f")" || exit 1
done
```

The commands are pinned on purpose: a product built with other features, another profile or another environment differs for reasons that have nothing to do with P1. Do not add `--features`, switch debug and release, or change the environment variables below. The exit tree's `Cargo.lock` is the one regenerated at the layer end, so `--locked` inside the platform scripts holds there too.

In every row, `M` stands for `python3 -I scripts/check-platform-packages-unchanged.py --make`, and `<out>` for `target/p1-base-packages` (base) or `target/p1-exit-packages` (exit).

## Products

| Manifest | Build command (rbuild on the Studio, from the worktree root) | Files recorded | msime_client_* exports | Size (bytes) |
|---|---|---|---|---|
| `macos-release.json` | `cargo build --locked --release -p msime-host-api` (default features, no ONNX) | `target/release/libmsime_host_api.dylib`, `target/release/libmsime_host_api.a` | 297, 297 | 50,652,624; 140,366,400 |
| `ios-device.json` | `bash platforms/ios/build-native.sh device` (its lines 24-40: `--features onnx-rerank`, `aarch64-apple-ios`, release, `IPHONEOS_DEPLOYMENT_TARGET` 16.0, `ORT_LIB_LOCATION` from `scripts/fetch_onnxruntime.py`) | `target/ios/device/libmsime_host_api.a` (copied from `target/ios-cargo/device/aarch64-apple-ios/release/`) | 297 | 161,153,016 |
| `ios-simulator.json` | `bash platforms/ios/build-native.sh simulator` (`aarch64-apple-ios-sim`, otherwise as above) | `target/ios/simulator/libmsime_host_api.a` (from `target/ios-cargo/simulator/aarch64-apple-ios-sim/release/`) | 297 | 160,958,568 |
| `android-arm64-v8a.json` | `bash platforms/windows/bootstrap-vcpkg.sh` once (pinned vcpkg ef7dbf94b9198bc58f45951adcf1f041fcbc5ea0 into `target/tooling/vcpkg`), then `env ANDROID_SDK_ROOT=$HOME/Library/Android/sdk bash platforms/android/build-native.sh arm64-v8a` | the whole `target/android/jniLibs/arm64-v8a/`: `libmsime_host_api.so`, `libmsime_android.so`, `libc++_shared.so`, `libsherpa-onnx-c-api.so`, `libonnxruntime.so` | 296 (host-api) | 234,154,096 (host-api); 4,303,688 (libmsime_android.so) |
| `linux-container.json` | `bash platforms/linux/build-container.sh` (the whole gate; the library is its line 45, `cargo build -p msime-host-api --locked` with `CARGO_TARGET_DIR=/build/cargo`, debug) | `target/linux-build-gate/cargo/debug/libmsime_host_api.so` | 297 | 146,033,160 |
| `windows-gnu-x64.json` | `env MSIME_VCPKG_ROOT=$PWD/target/tooling/vcpkg bash platforms/windows/build-cross.sh x64` (the DLL is its lines 51-52, `cargo build --locked -p msime-host-api --target x86_64-pc-windows-gnu`, debug) | `target/x86_64-pc-windows-gnu/debug/msime_host_api.dll` | 287 | 181,934,809 |
| `android-apk.json` | `env ANDROID_SDK_ROOT=$HOME/Library/Android/sdk bash platforms/android/build-apk.sh /Volumes/Workspace/cache/msime-eval-res-dict-v2.1.2` (edition full, github distribution, arm64-v8a only, nothing omitted; it runs build-native.sh again first) | `target/android/msime-android.apk`: 1,451 entries | (entry list only) | 245,454,296 |

The manifest lines, run in the same `rbuild` command right after the build:

```
M macos-release --out <out>/macos-release.json --command "cargo build --locked --release -p msime-host-api" target/release/libmsime_host_api.dylib target/release/libmsime_host_api.a
M ios-device --out <out>/ios-device.json --command "bash platforms/ios/build-native.sh device" target/ios/device/libmsime_host_api.a
M ios-simulator --out <out>/ios-simulator.json --command "bash platforms/ios/build-native.sh simulator" target/ios/simulator/libmsime_host_api.a
M android-arm64-v8a --out <out>/android-arm64-v8a.json --command "env ANDROID_SDK_ROOT=\$HOME/Library/Android/sdk bash platforms/android/build-native.sh arm64-v8a" target/android/jniLibs/arm64-v8a
M linux-container --out <out>/linux-container.json --command "bash platforms/linux/build-container.sh ..." target/linux-build-gate/cargo/debug/libmsime_host_api.so
M android-apk --out <out>/android-apk.json --command "env ANDROID_SDK_ROOT=\$HOME/Library/Android/sdk bash platforms/android/build-apk.sh /Volumes/Workspace/cache/msime-eval-res-dict-v2.1.2" target/android/msime-android.apk
M windows-gnu-x64 --out <out>/windows-gnu-x64.json --command "bash platforms/windows/build-cross.sh x64 ..." target/x86_64-pc-windows-gnu/debug/msime_host_api.dll
```

followed by `rbuild --pull <out>/<name>.json -- <the same command>` (the base runs combined build, manifest and pull in one `rbuild --pull ... -- sh -c '...'`).

The msime_client_* counts differ between platforms because some exports are compiled for some targets only; the comparison is per product, so that does not matter. No product exports msime_engine_* or msime_settings_host_* at the base; P1's dual export (design 2.4) is expected to add the msime_engine_* set, which the comparison reports and allows.

### Environment per product

- macOS and iOS: Xcode 27.1 (27A9275); iOS links with `xcrun --sdk iphoneos|iphonesimulator --find clang`; the minimal ONNX Runtime static library is downloaded and hash-checked by `scripts/fetch_onnxruntime.py` against `resources/onnxruntime-minimal.lock.json`.
- Android: `ANDROID_SDK_ROOT=$HOME/Library/Android/sdk` (rbuild does not forward environment variables, so the command sets it), which gives the pinned NDK `$ANDROID_SDK_ROOT/ndk/28.2.13676358` (Pkg.Revision 28.2.13676358, prebuilt `darwin-x86_64`), compiler `aarch64-linux-android28-clang`, `llvm-ar` and `llvm-readelf` from that toolchain; vcpkg at ef7dbf94b9198bc58f45951adcf1f041fcbc5ea0 bootstrapped by `platforms/windows/bootstrap-vcpkg.sh` into the mirror's `target/tooling/vcpkg` (it provides nlohmann-json only); no `--omit-voice-runtime`, so the two speech runtime libraries from `scripts/fetch_voice_runtime.py` are in the directory; `RUSTFLAGS` and `CARGO_PROFILE_RELEASE_*` exactly as the script sets them (its lines 55-61).
- Linux: Docker 29.8.2 under OrbStack (kernel 7.2.12-orbstack, aarch64), image built by the script from `platforms/linux/tests/tools/Dockerfile.build-gate` (based on `rust:1.97.1-bookworm`), tagged per checkout path. The whole gate passed (128 of 128 native tests). This is a Linux VM on macOS, aarch64, not a Linux machine and not x86_64. The first attempt failed inside the container fetching the `llama-cpp-2` git dependency with "Temporary failure in name resolution"; DNS in the container worked a minute later and the second run is the one recorded.
- Windows GNU: Homebrew mingw-w64 14.0.0 (`x86_64-w64-mingw32-gcc (GCC) 16.2.0`); `MSIME_VCPKG_ROOT` points at the vcpkg the Android step bootstrapped, so the script does not bootstrap its own; the script also builds the native tree with CMake and stages the MinGW runtime, which do not touch the DLL recorded. No Windows execution.

## Windows MSVC: needs the user's Windows machine

`x86_64-pc-windows-msvc` (and the other MSVC targets) are built by `platforms/windows/Build-RustOutputs.ps1` (its lines 36-38 choose the triple), which needs `link.exe`, the Windows SDK and `cl.exe`; the Studio has none of them (as `docs/measurements/2026-11-go-core-p0/dual-export.md` already found), so there is **no MSVC baseline here**. To make one, on the user's Windows machine at 4384f7f2 and again at the exit, with LLVM installed (`winget install LLVM.LLVM`, which puts `llvm-readobj` in `C:/Program Files/LLVM/bin`, where the script also looks) and Python 3:

```
powershell -File platforms/windows/Build-RustOutputs.ps1 -Architecture x64 -OutputDirectory C:\msime-rust-outputs
python -I scripts/check-platform-packages-unchanged.py --make windows-msvc-x64 --out windows-msvc-x64.json --command "Build-RustOutputs.ps1 -Architecture x64" C:\msime-rust-outputs\x64\msime_host_api.dll
```

and the same with `-Architecture x86` and `-Architecture arm64` (product names `windows-msvc-x86`, `windows-msvc-arm64`) for the TIP's DLLs. The x64 host is built with `onnx-rerank` and the others without (the script's header comment), so keep the script's own feature choice. Record the base manifests here as `windows-msvc-<arch>.json` once they exist, and compare the exit ones with `--compare`.

The script reads PE files the same way on any host, so the comparison can run anywhere once both manifests exist.

## Android APK

`build-apk.sh` ran on the Studio (Gradle wrapper 9.5.1 from the repository, build-tools 35.0.0, platform android-36, Temurin JDK 21.0.12.1) with the resource directory `/Volumes/Workspace/cache/msime-eval-res-dict-v2.1.2`, which holds the dictionary release `resources/desktop-dictionary.lock.json` pins and which the script's `verify_resources` step accepted. Only the entry list is compared, so the dictionaries' contents do not matter, but their names do. The optional inputs were all absent and must stay absent at the exit: no `target/offline-glosses`, no `target/language-dictionaries`, no `target/wordbooks` and no `MSIME_OFFLINE_GLOSSES`, `MSIME_LANGUAGE_DICTIONARIES`, `MSIME_WORDBOOKS`, `MSIME_EDITION`, `MSIME_ANDROID_OMIT_ON_DEMAND` or `MSIME_ANDROID_DISTRIBUTION`. The Studio has no `~/.android/msime-release.p12`, so the APK is signed with the development key (`META-INF/ANDROIDD.*`); an exit build signed with the release key would change those entry names. The APK was not installed on a device or emulator here.
