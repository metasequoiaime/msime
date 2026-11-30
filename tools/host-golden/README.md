# host-golden

Records what today's host-api does at its C ABI (`crates/host-api/include/msime_client.h`), scenario by scenario, as JSON under `crates/host-api/tests/golden/`, so the behaviour a native host sees stays pinned after host-api is rebuilt on engine-runtime and finally deleted (design `.agents/notes/proposed/architecture/2026-11-15-nsgo-go-core.md`, section 7 item 2, work package WP0-J). The recorded `expected/` files are the oracle; the recorder is only needed while host-api exists.

- `gen_scenarios.py` writes `crates/host-api/tests/golden/scenarios/*.json` and the coverage table below.
- `recorder.cpp` (built by `CMakeLists.txt`, linked against `libmsime_host_api`) replays one scenario through the C ABI and writes `expected/<name>.json`; it also measures the host-level latency baseline.
- `record.sh` builds the library and the recorder and records every scenario (or the named ones), one process per scenario.
- `latency.sh` writes the latency baseline, `latency-baseline.txt`.
- `crates/host-api/tests/golden_replay_host.rs` replays every scenario in-process and compares with `expected/`.

The recorder and the replay test implement this document. A change to an op, the normalisation or the record shape changes both, and the goldens are recorded again.

## Recording

The local disk is too small for Rust builds, so recording runs on the Mac Studio through `rbuild`, and `--pull` brings back only the recorded files (rbuild runs `rsync -a` on the path, so the trailing slash copies the directory's contents in place). The records are written under `target/` on the Studio rather than straight into `expected/`: `target/` is excluded from rbuild's mirror, while any other session that syncs the same work tree in the meantime rewrites the mirror's `crates/` from this Mac's copy, which happened while this recipe was being written.

```sh
timeout 60 python3 tools/host-golden/gen_scenarios.py
rbuild --pull target/host-golden/ -- sh -c 'rm -rf target/host-golden && HOST_GOLDEN_OUT=target/host-golden/expected tools/host-golden/record.sh && HOST_GOLDEN_OUT=target/host-golden/second tools/host-golden/record.sh && diff -r target/host-golden/expected target/host-golden/second'
rsync -a --delete target/host-golden/expected/ crates/host-api/tests/golden/expected/
rbuild cargo test -p msime-host-api --test golden_replay_host
```

The two recordings must be identical. The replay test itself runs every scenario twice in one process and fails when the two runs differ; `MSIME_HOST_GOLDEN_ACTUAL=<dir>` (relative to `crates/host-api`, cargo's working directory for the test) makes it write what it replayed, so two test runs can be compared with `diff -r`.

The recorder needs a C++17 compiler, CMake 3.25, the header-only `nlohmann_json` 3 (Homebrew `nlohmann-json`, the same one `tools/engine-golden` uses) and SQLite. `libmsime_host_api` is the release build with default features (`cargo build --release --locked -p msime-host-api`), linked as the static library with the frameworks `platforms/macos/CMakeLists.txt` uses: the Studio's Xcode 27.1 linker refuses the release cdylib ("mis-aligned LINKEDIT string pool").

## Scenario

```json
{"name": "qp_nihao_select_second",
 "source": "crates/host-api/src/tests.rs:cloud_response_boundary_guards_identity_permission_and_buffers",
 "surface": "desktop",
 "fixture": {"databases": {"msime-pinyin.db": "SQL"}, "files": {"resources/msime-wubi.db": ""}},
 "options": {"preferences": {"default_ime_mode": "chinese"}, "host": {"phrase_preedit": true}},
 "steps": [{"op": "focus", "arg": true}, {"op": "type", "arg": "nihao"}, {"op": "select", "arg": {"index": 1}}]}
```

- `name` equals the file name. `source` names the test (`<file>:<fn>`) whose key sequence the scenario follows; `gen_scenarios.py` checks that the function exists. The values recorded are today's behaviour, not that test's assertions.
- `surface` is `desktop` or `touch`: which kind of host the key sequence belongs to (touch scenarios use touch points, glides, the nine-key, 14-key and 18-key grids or touch layouts). Both run on the build's own target; the library has no runtime switch between them.

### Fixture

A fresh temporary root per scenario holds `resources/`, `dictionaries/`, `user/` and `cache/`. Every `databases` entry is created by executing its SQL in both `resources/<name>` and `dictionaries/<name>`, the way the host-api tests stage fixtures. Every `files` entry is written at `<root>/<path>`; most scenarios carry an empty `resources/msime-wubi.db`, which is how the tests make Wubi count as installed.

### Session options

The HostOptions document is `{"api_version": 1, "resources": <root>/resources, "user_data": <root>/user, "cache": <root>/cache, "dictionaries": <root>/dictionaries, "preferences": P}` plus every key of `options.host`, with `$ROOT` in its strings replaced by the root. `P` is `msime_client_default_preferences()` deep-merged with `options.preferences` (objects merge key by key; every other value replaces). The session is created with `msime_client_create` and destroyed with `msime_client_destroy` after the last step.

### Ops

`h` is the session handle. Every op calls exactly the functions listed, in order.

| op | arg | calls |
| --- | --- | --- |
| `type` | string | `msime_client_character(h, byte, byte is A-Z)` per byte |
| `char` | one-character string (shift when A-Z) or `{char, shift}` | `msime_client_character` |
| `grid_key` | string | `msime_client_grid_key` per byte |
| `touch` | `{char, shift, geometry, x, y}`; `x`, `y` may be `"nan"`, `"inf"`, `"-inf"` | `msime_client_touch_character` (floats as `f32`) |
| `set_key_geometry` | geometry object, or null for length 0 | `msime_client_set_key_geometry` with the compact JSON |
| `glide` | request object | `msime_client_glide` with the compact JSON |
| `punctuation`, `punctuation_ascii` | one-character string | `msime_client_punctuation`, `msime_client_punctuation_ascii` |
| `punctuation_with_context` | `{char, preceding}` | `msime_client_punctuation_with_context` |
| `balance_paired_punctuation` | one-character string | `msime_client_balance_paired_punctuation_after_auto_close` |
| `command` | `MsimeCommand` name in lower case without `MSIME_` (`commit_candidate`, `next_page`, ...) or its number | `msime_client_command` |
| `select`, `pin`, `remove`, `clear_position` | candidate argument | `msime_client_select`, `_pin_candidate`, `_remove_candidate`, `_clear_candidate_position` |
| `fix_position` | candidate argument plus `position` | `msime_client_fix_candidate_position` |
| `select_edge` | candidate argument plus `edge`: `first`, `last` or a number | `msime_client_select_edge` |
| `select_any` | candidate argument resolved against `msime_client_all_candidates` | `msime_client_select_any_candidate` |
| `choose_nine_key_spelling` | `{index}` or `{spelling}` into the view's `nine_key_spellings`, optional `stale` | `msime_client_choose_nine_key_spelling` |
| `set_nine_key_filter` | `{single_character, strokes}` | `msime_client_set_nine_key_filter` |
| `grid_helpcode` | `{op, letter?}` (no letter sends 0) | `msime_client_grid_helpcode` |
| `online_query` | optional name (default `current`) | `msime_client_online_query`; an `ok` non-null value is kept, as compact JSON, under the name |
| `apply_online_candidates` | `{source, candidates, query?}` | `msime_client_apply_online_candidates` with the kept query and the compact candidate array |
| `apply_online_candidate` | `{source, candidate, query?}` | `msime_client_apply_online_candidates` with a one-item array |
| `apply_cloud_response` | `{body, query?}` | `msime_client_apply_cloud_response` |
| `clear_online_candidates` | `{source}` | `msime_client_clear_online_candidates` |
| `resolve_online_candidates` | `{source, query?}` | `msime_client_resolve_online_candidates` |
| `set_ai_credential` | string | `msime_client_set_ai_credential` |
| `update_preferences` | `{revision, patch?}` | `P` is deep-merged with `patch` and kept; `msime_client_update_preferences` with `{"format_version": 1, "revision": revision, "preferences": P}` |
| `focus` | bool | `msime_client_focus` |
| `set_chinese_punctuation`, `set_multilingual_output`, `set_character_width`, `set_english_mode`, `set_nine_key_mode`, `set_private_session`, `set_caps_lock`, `set_paired_punctuation` | bool | the function of the same name |
| `set_key_grid`, `set_punctuation_lock`, `set_candidate_page_size` | number | the function of the same name |
| `set_lifecycle`, `key`, `set_field_traits` | number | the function of the same name; the response is `{"return": n}` |
| `set_active` | bool | `msime_client_set_active`; the response is `{"return": b}` |
| `view`, `all_candidates`, `reset_cache` | none | the function of the same name |
| `candidate_range` | `{start, count}` | `msime_client_candidate_range` |
| `set_display_page` | `{indices, stale?}` | `msime_client_set_display_page` with the view's generation |
| `english_completions` | `{prefix, limit}` | `msime_client_english_completions` |

Sources are `cloud` (0), `ai` (1) or a number. A `query` that names nothing kept is sent as that literal text (how invalid queries are tested).

### Candidate arguments

`{index: n}` is the n-th candidate of the current view page: its `id.index` and the view's `generation` are sent (an `n` past the page is sent as the global index itself). `{text: s}` is the first candidate on the page whose `text` is `s`. `{global: n}` sends `n` with the view's generation. For `select_any` the list is `msime_client_all_candidates` and `index` is global. `stale: true` sends the generation minus one (plus one when it is 0). The generation and indices are read through `msime_client_view` before the call.

### Records

`expected/<name>.json` is `{"name", "steps": [...]}`. Step 0 is `create` (the `msime_client_create` response), then one record per scenario step, then `destroy` (the `msime_client_destroy` response, `view` null). Each record is `{"op", "response", "view"}`:

- `view` is `msime_client_view` after the step: its `value` when `ok`, the whole response otherwise.
- `response` is the step's response envelope. When its `value` equals `view` it is replaced by `"$VIEW"`; when `value.view` equals `view` that key is removed. Multi-call ops (`type`, `grid_key`) record an array of responses: every one but the last loses its `value.view`, the last follows the rule above.
- Commit text, `commit_context`, `handled`, diagnostics and the lifecycle core's `feedback` key are in the responses; the lifecycle calls' return values are in their `{"return": ...}` responses.

The C ABI does not expose the lifecycle event stream itself (it reaches only script plugins and the crate-internal test probe), so it is not recorded; what a host can observe of the lifecycle core is.

### Normalisation

Applied to every response and view before comparison, in this order:

- Every occurrence of the root's canonical path, then of the root path as created, in any string becomes `$ROOT`.
- The integer value of every key named `session` or `session_id` becomes 0: session handles and the Engine's online session ids come from process-wide counters.

Nothing else is normalised. No scenario reads the wall clock: date and time modes, elapsed-time learning windows and typing effects that expire are not recorded. Candidate weights are not part of the view.

The cloud provider keeps a process-wide response cache (`crates/client-core/src/cloud/candidates/provider.rs`, `CACHE`, 600 s for an answer and 60 s for a failure) that no C function clears, and later queries carry a hit as `cloud_request.cached_response`. A scenario that feeds `apply_cloud_response` a valid body would therefore change the scenarios replayed after it in the same process, so `online_cloud_response_body` runs with `cloud_candidate_provider.cache_enabled` off and the cache itself is not recorded.

## Coverage

<!-- coverage:start -->
| op | desktop scenarios | touch scenarios |
| --- | --- | --- |
| `all_candidates` | 2 | 0 |
| `apply_cloud_response` | 1 | 0 |
| `apply_online_candidate` | 1 | 0 |
| `apply_online_candidates` | 15 | 0 |
| `balance_paired_punctuation` | 1 | 0 |
| `candidate_range` | 2 | 0 |
| `char` | 47 | 12 |
| `choose_nine_key_spelling` | 0 | 7 |
| `clear_online_candidates` | 1 | 0 |
| `clear_position` | 1 | 0 |
| `command` | 126 | 36 |
| `english_completions` | 1 | 0 |
| `fix_position` | 4 | 0 |
| `focus` | 185 | 47 |
| `glide` | 0 | 9 |
| `grid_helpcode` | 0 | 1 |
| `grid_key` | 0 | 15 |
| `key` | 5 | 0 |
| `online_query` | 18 | 0 |
| `pin` | 2 | 0 |
| `punctuation` | 10 | 1 |
| `punctuation_ascii` | 2 | 0 |
| `punctuation_with_context` | 1 | 0 |
| `remove` | 1 | 0 |
| `reset_cache` | 1 | 0 |
| `resolve_online_candidates` | 1 | 0 |
| `select` | 36 | 7 |
| `select_any` | 1 | 0 |
| `select_edge` | 2 | 0 |
| `set_active` | 2 | 0 |
| `set_ai_credential` | 1 | 0 |
| `set_candidate_page_size` | 1 | 0 |
| `set_caps_lock` | 2 | 0 |
| `set_character_width` | 6 | 0 |
| `set_chinese_punctuation` | 3 | 0 |
| `set_display_page` | 1 | 0 |
| `set_english_mode` | 6 | 1 |
| `set_field_traits` | 2 | 0 |
| `set_key_geometry` | 0 | 5 |
| `set_key_grid` | 0 | 17 |
| `set_lifecycle` | 4 | 0 |
| `set_multilingual_output` | 1 | 0 |
| `set_nine_key_filter` | 0 | 2 |
| `set_nine_key_mode` | 0 | 6 |
| `set_paired_punctuation` | 1 | 0 |
| `set_private_session` | 1 | 0 |
| `set_punctuation_lock` | 2 | 0 |
| `touch` | 0 | 5 |
| `type` | 170 | 16 |
| `update_preferences` | 18 | 3 |
| `view` | 1 | 4 |

233 scenarios: 186 desktop, 47 touch. Every scenario also records `create` (step 0) and `destroy` (last step).
<!-- coverage:end -->

## Latency baseline

`latency-baseline.txt` is the host-level "before" number for design section 7 item 10, recorded before P1 through today's `msime_client_*`: the latency-3 corpus (`resources/eval/sentences-nine-key-v1.tsv`, 81 cases, 1791 keystrokes) typed digit by digit with `msime_client_character` on the nine-key grid, each keystroke timed from the call to `msime_client_string_free` of its response, so it includes building and serialising the View. The session comes from `msime_client_prepare_host` on a copy of the verified desktop resources (`resources/desktop-dictionary.lock.json`), with learning off; two sessions type every case, one with `sentence_association.neural_keyboard` off and one with it on, alternating which goes first, after five warm-up cases. latency-3 itself (`docs/measurements/2026-10-19-runtime-embedding-direct-write/latency-3-new.txt`) drove `Runtime` in-process without the host boundary, so the two files are not the same quantity; after P1 the same command over the new library gives the comparable "after".

```sh
rbuild --pull target/host-golden-latency/ -- sh -c 'mkdir -p target/host-golden-latency && tools/host-golden/latency.sh /Volumes/Workspace/cache/msime-eval-res-dict-v2.1.2 > target/host-golden-latency/latency-baseline.txt'
cp target/host-golden-latency/latency-baseline.txt tools/host-golden/latency-baseline.txt
```

`/Volumes/Workspace/cache/msime-eval-res-dict-v2.1.2` is a staged copy of the `dict-v2.1.2` artifacts on the Studio; the script only reads it. The recorded run had the Studio's load average around 17 on 10 cores (it is also a CI machine and other sessions were building), as the file's `load before` / `load after` lines say: compare an "after" taken under similar conditions, or record both again back to back.
