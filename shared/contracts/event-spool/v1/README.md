# Event spool v1

Processes without Go (the iOS keyboard extension, the Windows TIP, the G1 sessions of `libmsime_engine`) hand typing statistics and telemetry to Go through a directory. The writer is `crates/engine-runtime/src/spool/` (`msime_engine_spool_open`, `_record`, `_flush`); the consumer is Go (P3 B6). `schema.json` is the authoritative shape of a line; every case in `cases.json` is checked by the engine-runtime tests (`spool::tests`), and `crates/client-services/tests/spool_replay.rs` proves that ingesting the statistics kinds with the `TypingStatisticsStore` APIs writes the same `typing-statistics.json`, byte for byte, as today's direct path in host-api.

## Layout

```
<spool>/v1/tmp/<name>.tmp       segment being written
<spool>/v1/ready/<name>          finished segments; consumers read only here
<name> = <unix_ms>-<pid>-<seq>.jsonl
```

- `unix_ms` is the writer's clock when the segment was named, never smaller than the previous segment of the same writer; `pid` is the writing process; `seq` is a counter shared by every spool in that process. All three are decimal without leading zeros. Consumers process segments ordered by `(unix_ms, pid, seq)` and ignore any other file name.
- A writer creates both directories (mode 0700 on Unix), writes a segment into `tmp/` (mode 0600, `O_EXCL`, no symlink following), fsyncs it, renames it into `ready/` and fsyncs `ready/`. So many processes (every TIP instance) share one directory and a consumer only ever sees whole segments. Temporary files older than an hour are left by a writer that crashed and are deleted when a spool is opened.
- A consumer deletes a segment after ingesting it. A segment it cannot read whole (not UTF-8, larger than the cap) is deleted too; a line it cannot parse is skipped and the rest of the segment is ingested.

## Size cap

The finished segments together stay under the cap (1 MiB by default, never below 128 KiB): before renaming a new segment, the writer deletes the oldest segments until the total plus the new one fits. 32-bit Windows has no consumer (design 10.1, question 3), so the cap is what keeps that directory from growing. The check is per writer, so with several processes writing at once the total can exceed the cap by about one segment until the next write. On Windows a segment a consumer holds open cannot be deleted and is skipped.

Whatever was lost is reported in the next segment, as its first line, `spool_dropped {records, segments, bytes}`: `records` that were not queued because the writer's bounded queue was full, and `segments` (with their `bytes`) deleted to keep the cap.

## Lines

One JSON object per line, `\n` terminated, at most 32 KiB (32768 bytes) including the newline:

```
{"kind": "<kind>", "ts": <unix ms when recorded>, "payload": {...}}
{"kind": "telemetry_<...>", "ts": ..., "consent_epoch": "<uuid v4>", "payload": {...}}
```

| kind | code | payload | consumer |
|---|---|---|---|
| `typing_selections` | 1 | `{ranks: [10 counts]}`: `ranks[i]` selections from position `i + 1`, `ranks[9]` every position past 9 | `TypingStatisticsStore::queue_selections` with the pairs `(i + 1, ranks[i])` of the non-zero slots, the batch host-api `flush_selections` hands over |
| `typing_efficiency` | 2 | `{commits: [{typed_keys, spelled_keys, sentence, prediction}]}`, 1 to 256 commits | `CommitEfficiency::count_commit` per commit, then `TypingStatisticsStore::record_efficiency` |
| `telemetry_active` | 3 | `{platform, version}` | `TelemetryStore::record_active` at `ts` |
| `telemetry_crash` | 4 | `{platform, version, component, message, stack}` | a `crash` event outside any telemetry session, after `clean_message` / `clean_stack` |
| `spool_dropped` | none | `{records, segments, bytes}`, written by the spool only | diagnostics |

- `typing_efficiency` never carries the committed text. The writer looks up the full-pinyin reading on its own thread (`engine_runtime::session::statistics::spelling_keys`, as host-api `record_efficiency` does) and keeps only the counts; when there is no reading `spelled_keys` equals `typed_keys`.
- The statistics kinds follow the session's statistics flag (the G1 `session_open` option `statistics`); whether the statistics file is enabled is decided by the store when the consumer writes, as for host-api.
- `platform` is a canonical server id (`windows`, `macos`, `linux`, `android`, `ios`, `harmony`); `version` and `component` follow the telemetry rules in `crates/client-services/src/telemetry.rs`.
- `personal_wordbook_add` is not a spool kind: its result decides the notice the user sees (design 10.3, G6), so it stays a synchronous call.

## Telemetry consent

Telemetry lines are written only while the preferences directory given to `spool_open` has `usage_reporting` on and a valid `usage_reporting_consent` (the rules of client-core's `UsageReportingConsent`: exactly `epoch`, a UUID v4, and `since_unix_ms`). The writer reads it with `prefs_reader` when it writes a segment that holds telemetry, never creates consent, and drops telemetry recorded before `since_unix_ms`. Each telemetry line carries `consent_epoch`, the lowercase hyphenated epoch it was written under; the consumer ingests a telemetry line only when that epoch equals the current consent's epoch, the binding of `with_consent_epoch` in `crates/client-services/src/telemetry/consent.rs`. A spool opened without a preferences directory writes no telemetry at all.

Sandboxed receivers that read `ReportingAuthority`'s `authority.json` instead of preferences are not handled.
