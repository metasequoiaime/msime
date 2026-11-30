# Android baseline of the host-api guards

What `crates/host-api/src/tests/engine_options.rs` records and what `crates/host-api/tests/golden_replay_host.rs` replays on Android, where the `cfg!` branches macOS never takes are live (touch-host defaults such as `TOUCH_KEYBOARD_HOST` and `CARET_EDIT_SUFFIX_HOST`, `PRIVATE_SESSIONS_SKIP_STATISTICS`, the platform's page-size, key-grid and minimum-prefix rules). Later packages (P1C-18, P1C-23, P1C-24, P1C-29) compare their tree's output against `out/` as the guard of the preference mapping on Android. It is a baseline, not a test of the macOS expected files: it need not equal them.

- Tree: the P1 base `4384f7f2` plus tests only, branch `gocore-wp/P1C-02` (work package P1C-02); the output was produced from commit `03afefad` with the trap fix of the commit that adds this file (the script change does not touch what the tests do).
- Emulator: AVD `msime-api35`, system image `system-images;android-35;google_apis;arm64-v8a` revision 9, fingerprint `google/sdk_gphone64_arm64/emu64a:15/AE3A.240806.043/12960925:userdebug/dev-keys`, booted headless on an Apple silicon Mac.
- Executables: debug test builds for `aarch64-linux-android` with NDK 28.2.13676358 and default features (no `onnx-rerank`).

## Commands

```sh
rbuild --pull target/android-host-tests/ -- bash platforms/android/tests/device/host-api-goldens.sh build
rm -rf target/android-host-goldens && bash platforms/android/tests/device/host-api-goldens.sh run target/android-host-goldens
rm -rf target/android-host-goldens-2 && bash platforms/android/tests/device/host-api-goldens.sh run target/android-host-goldens-2
diff -r target/android-host-goldens target/android-host-goldens-2
diff -r docs/measurements/2026-11-go-core-p1/android-host-goldens/out target/android-host-goldens
```

`build` runs on the Mac Studio and writes `target/android-host-tests/host_api_lib` and `target/android-host-tests/golden_replay_host`; `run` needs the msime-api35 emulator booted and refuses any other device.

## Contents of `out/`

- `engine-options/*.txt`: the 44 engine_options snapshots recorded on the device (`MSIME_ENGINE_OPTIONS_RECORD=1`), same names and format as `crates/host-api/tests/golden/engine-options/`.
- `golden-actual/*.json`: what each of the 233 host scenarios replayed on the device (`MSIME_HOST_GOLDEN_ACTUAL`).
- `host_api_lib.status`: 0. Both engine_options tests passed, including the two-runs-identical check and the check that every `apply_pending` assignment changes in some rebuild (on Android `caret_edit_suffix` is exempt, `CARET_EDIT_SUFFIX_HOST` being false).
- `golden_replay_host.status`: 101. 20 of 233 scenarios differ from the macOS expected records, none between its two in-process replays: `caret_edit_suffix_deferred`, `caret_edit_suffix_on`, `online_ai_disabled_ignores_ai`, `online_cloud_and_ai_then_clear`, `online_cloud_disable_removes_row`, `online_cloud_disabled_mid_composition`, `online_cloud_duplicate_of_local`, `online_cloud_empty_and_oversized_batch`, `online_cloud_merge`, `online_cloud_response_body`, `online_cloud_seat_survives_rebuild`, `online_cloud_stale_after_typing`, `online_cloud_stale_generation_after_backspace`, `online_english_first_page_with_cloud`, `online_no_query_when_idle`, `online_single_candidate`, `rt_cloud_mixing_reserves_first_page`, `rt_fixed_english_keeps_seat`, `rt_left_right_edits_only_on_first_candidate`, `rt_promoted_english_keeps_first_seat`.

Two runs on 2026-11-16 produced identical output.
