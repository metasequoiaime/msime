# Persisted state inventory

`inventory.json` lists every file and directory that the Rust crates (client-base, client-core, client-services, client-providers, host-api, input-runtime, settings-host, host-macos, host-windows, apps/desktop/src-tauri) or the native hosts (`platforms/*` and the host code under `shared/`, including the Linux Python services and the Windows `runtime-options.json` writer) read or write on a user's device today. It records facts with `path:line` evidence and makes no compatibility judgement. It is the file-layer contract that design section 4.1 of `.agents/notes/proposed/architecture/2026-11-15-nsgo-go-core.md` points to: when a writer moves to Go, its entry is where the owner changes.

`call-sites.json` is generated: the persistence call sites a grep can find, one per line of code. It is not edited by hand.

## Files

- `inventory.json`: curated entries, the processes table, state roots per platform, lock kinds, the shared host sources and the processes they run in, and the call sites excluded from the inventory with a reason.
- `call-sites.json`: output of `scripts/gen-persisted-state-inventory.py`.
- `scripts/gen-persisted-state-inventory.py`: scans the code and writes `call-sites.json`; `--check` fails when it or the inventory's call-site references are stale; `--write` (the default) rewrites it and moves inventory references whose line moved to the line that now holds the same text; `--list` prints the scan.
- `scripts/test-persisted-state-inventory.py`: fails when a call site found by the scan is not covered by exactly one entry or exclusion, when an entry lacks a required field or evidence, when `encoder.kind`, `size_bounds.note`, `atomic_write.helper`, a `paths` template, a writer's or reader's `crate` or `note`, or an entry's `note` says "not traced", "not checked" or "not enumerated" instead of a fact, when evidence points outside a file, when an entry's no-Go flag does not match its writers, when a build or `#include` line naming a shared host source is not cited in `shared_host_sources`, or when a writer or reader citing such a source leaves out a process it runs in.

## What the scan finds

Rust, production code only (items under a test-only `#[cfg(test)]` or `#[cfg(all(test, ...))]`, test-only modules declared with `mod name;`, and `tests/`, `benches/`, `examples/` are skipped): `file_lock::`, `ScopedFileLock::`, the `storage::` write and replace helpers, calls of `write_private_file*`, `replace_private_file*`, `persist_replacing`, `PrivateStagedFile::new`, `to_vec_pretty`/`to_string_pretty`/`to_writer_pretty`, and `fs::write`. `use`, `mod` and `macro_rules!` lines are not matched, and a `fn` line is matched only after the `{` that opens its body, so a helper's own signature is not reported while a call in a single-line function body is (the test checks both).

Hosts: per-language write and lock patterns, for example `flock(`, `LockFileEx(`, `CreateFileW(`, `MoveFileExW(`, `std::ofstream`, `.write(to:`, `UserDefaults(suiteName`, `getSharedPreferences(`, `FileChannel.lock()`, `Files.write(`, `json.dump(`, `write_text(`, `fs.writeSync(`, `fs.renameSync(`. Extensionless scripts with a python shebang (the Linux services) are scanned as Python. The full pattern list is at the top of `call-sites.json`.

Persistence that goes through other APIs (for example `File::create`, `OpenOptions`, a host's own helper with another name) is not found by the scan; such files are still listed when they were found by reading the code, but nothing enforces that list.

## Entry fields

- `paths`: path template per platform (`all` when the same relative path is used everywhere; `<state_root>` and the other placeholders are defined in `state_roots`).
- `format`: `json`, `jsonl`, `binary`, `dir`, `text`, `xml` (Android SharedPreferences), `plist` (Apple UserDefaults), `preferences` (HarmonyOS preferences).
- `encoder`: how the bytes are produced, citing the serialization call (`serde_json::to_vec` is compact, `to_vec_pretty` is pretty; host encoders such as `nlohmann::json::dump(2)`, `JSONEncoder`, `org.json toString()`, Python `json.dump` are named as they appear).
- `size_bounds`: `max_read_bytes` is the largest read the code allows, with evidence at the constant and the check. `null` means the code has no read limit, and the note says so and cites the unbounded read, the write-only code (a lock file, a debug export, a file handed to another app) or the write-side cap; only framework-managed stores (SharedPreferences, UserDefaults, HarmonyOS preferences) go without evidence.
- `lock`: lock file, kind (see `lock_kinds`) and mode.
- `atomic_write`: how a writer publishes the file (temp file plus rename, no-replace rename, framework).
- `writers` and `readers`: the code (crate or host module) and the processes it runs in, with evidence. Process lists produced from host references of a host-api export say so in their `note`: they are static references, not runtime traces. A party whose evidence cites a source in `shared_host_sources` lists every process that source runs in.
- `byte_sensitive`: whether anything depends on the exact encoded bytes (a digest, a size budget, a byte comparison), with the reason.
- `legacy_formats`: older layouts that are still decoded.
- `writer_without_go_after_migration`: flagged when a writer runs in a process with `go_after_migration: none` (the iOS keyboard extension, the Windows TIP, the Linux clipboard tool, and both HarmonyOS processes, which stay on `release/harmony-host-api` per design 10.1 question 2).
- `call_sites`: the scanned sites this entry covers. A shared helper's sites are listed once, under the entry named in the entry's `note`.

`shared_host_sources` lists host sources that several binaries compile (`scan: build`: `platforms/common/Telemetry.cpp`, `platforms/common/CrashRecorder.cpp`) or include (`scan: include`: shared headers whose every includer runs them), each with `runs_in` (the processes, citing the build or include line and the call that runs it) and `other_references` (test targets and other non-shipping lines, with a reason). The test finds every non-comment line in CMake, shell, Nix, PowerShell, vcxproj, YAML, Gradle, json5 files and `build.rs` that names a `scan: build` source, and every `#include` that resolves to a `scan: include` source, and fails on one that is not cited. A new binary that links one of these sources therefore fails the test until it is added to the table, and then every entry citing the source fails until it lists the new process. Headers whose includers use different parts (a reader that includes a header that also holds the writer, such as `platforms/common/DictionaryQuiesceLease.h`) are not in the table; their parties are traced by hand.

## Updating

After code changes run `python3 -I scripts/gen-persisted-state-inventory.py`; moved lines are re-anchored automatically. Then run `python3 -I scripts/test-persisted-state-inventory.py`; a new call site has to be added to an entry's `call_sites` (or to an exclusion with a reason), and a removed one taken out. When a writer moves to Go, change its `writers` entry and the process it runs in.

## Limits of this inventory

- Which syscall Android's `FileChannel.lock()` uses was not checked, so whether Java locks exclude against the Rust `flock` on the same file is recorded as not checked.
- Entries owned by one host (Android SharedPreferences, iOS UserDefaults, HarmonyOS ArkTS files, Windows Server state files) are recorded with less detail than the shared Rust-owned files.
- Process lists that come from static references (see `writers` and `readers`) name the processes whose sources reference an export; they do not prove that every such process reaches the call at run time.
- `go_after_migration: unlisted` marks shipped processes that the design's process table does not list (the macOS voice helper, the Windows watchdog and prepare tool, the Linux X11 clipboard watcher and local translation window).
- The engine's own user dictionary files (journal, generations, cache) are outside this inventory except for the access lock and the snapshot activation files host-api writes around them.
