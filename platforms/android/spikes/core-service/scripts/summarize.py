#!/usr/bin/env python3
"""Tables for docs/measurements/2026-11-go-core-p0/android-core.md from the raw files measure.sh writes.

  summarize.py RESULTS_DIR...   (for example results/api28 results/api35)

Prints Markdown. Only the standard library.
"""
from __future__ import annotations

import json
import re
import sys
from collections import defaultdict
from pathlib import Path

CONFIGS = ("core", "inproc", "product")
SNAPSHOTS = ("idle", "typed", "after-hidden")
SUMMARY_ROWS = ("Java Heap", "Native Heap", "Code", "Stack", "Graphics", "Private Other", "System")


def parse_snapshot(path: Path) -> dict[str, dict]:
    """Per process: pid, oom_score_adj, total PSS, swap PSS and the App Summary rows, in KB."""
    processes: dict[str, dict] = {}
    current = None
    for line in path.read_text().splitlines():
        header = re.match(r"^## (\S+) pid=(\d+) oom_score_adj=(-?\d+)", line)
        if header:
            current = {"pid": int(header[2]), "adj": int(header[3])}
            processes[header[1]] = current
            continue
        missing = re.match(r"^## (\S+): not running", line)
        if missing:
            processes[missing[1]] = {"missing": True}
            current = None
            continue
        if current is None:
            continue
        total = re.match(r"^\s+TOTAL(?: PSS)?:\s+(\d+)", line)
        if total:
            current["pss"] = int(total[1])
            swap = re.search(r"TOTAL SWAP(?: PSS)?:\s+(\d+)", line)
            if swap:
                current["swap"] = int(swap[1])
            continue
        for row in SUMMARY_ROWS:
            match = re.match(rf"^\s+{re.escape(row)}:\s+(\d+)", line)
            if match:
                current[row] = int(match[1])
    return processes


def events(path: Path) -> list[dict]:
    found = []
    if not path.exists():
        return found
    for line in path.read_text().splitlines():
        if "CoreSpike" not in line:
            continue
        start = line.find("{")
        if start >= 0:
            found.append(json.loads(line[start:]))
    return found


def mb(kb: int | None) -> str:
    return "-" if kb is None else f"{kb / 1024:.1f}"


def pss_table(root: Path) -> None:
    print(f"#### {root.name}: PSS (MB) and oom_score_adj\n")
    print("| configuration | process | idle PSS | idle adj | typed PSS | typed adj | after hidden hour PSS | after adj | swap PSS idle / typed / after |")
    print("|---|---|---|---|---|---|---|---|---|")
    for config in CONFIGS:
        snapshots = {name: parse_snapshot(root / config / f"{name}.txt") for name in SNAPSHOTS if (root / config / f"{name}.txt").exists()}
        names = []
        for snapshot in snapshots.values():
            for name in snapshot:
                if name not in names:
                    names.append(name)
        for name in names:
            cells = []
            swaps = []
            for snapshot in SNAPSHOTS:
                process = snapshots.get(snapshot, {}).get(name, {})
                if process.get("missing") or "pss" not in process:
                    cells += ["not running", "-"]
                    swaps.append("-")
                else:
                    cells += [mb(process["pss"]), str(process["adj"])]
                    swaps.append(mb(process.get("swap", 0)))
            print(f"| {config} | `{name}` | " + " | ".join(cells) + f" | {' / '.join(swaps)} |")
    print()
    print(f"#### {root.name}: App Summary of the typed snapshot (MB)\n")
    print("| configuration | process | " + " | ".join(SUMMARY_ROWS) + " |")
    print("|---|---|" + "---|" * len(SUMMARY_ROWS))
    for config in CONFIGS:
        path = root / config / "typed.txt"
        if not path.exists():
            continue
        for name, process in parse_snapshot(path).items():
            if process.get("missing"):
                continue
            print(f"| {config} | `{name}` | " + " | ".join(mb(process.get(row)) for row in SUMMARY_ROWS) + " |")
    print()


def kill_table(root: Path) -> None:
    print(f"#### {root.name}: deaths during the hidden hour\n")
    print("| configuration | cycles | process | deaths (am_proc_died) | adj at death | deaths per cycle target (MB) |")
    print("|---|---|---|---|---|---|")
    for config in CONFIGS:
        hidden = root / config / "hidden"
        # A configuration whose hidden hour is still running has no logcat-filtered.txt yet.
        if not (hidden / "logcat-filtered.txt").exists():
            continue
        cycles = []
        for line in (hidden / "cycles.txt").read_text().splitlines():
            parts = line.split()
            cycles.append((float(parts[0]), int(parts[4])))
        watched = sorted({entry.split("=")[0] for line in (hidden / "pids.txt").read_text().splitlines() for entry in line.split()[1:]})
        start = cycles[0][0] - 1
        deaths: dict[str, list[tuple[float, int]]] = defaultdict(list)
        for line in (hidden / "logcat-filtered.txt").read_text().splitlines():
            match = re.match(r"^\s*(\d+\.\d+)\s.*am_proc_died: \[\d+,\d+,([^,]+),(-?\d+),", line)
            if match and float(match[1]) >= start:
                deaths[match[2]].append((float(match[1]), int(match[3])))
        for name in watched:
            per_target: dict[int, int] = defaultdict(int)
            for when, _ in deaths[name]:
                target = [t for (began, t) in cycles if began <= when]
                per_target[target[-1] if target else 0] += 1
            adjs = sorted({adj for _, adj in deaths[name]})
            breakdown = ", ".join(f"{t}: {n}" for t, n in sorted(per_target.items(), reverse=True)) or "-"
            targets = defaultdict(int)
            for _, t in cycles:
                targets[t] += 1
            print(f"| {config} | {len(cycles)} ({', '.join(f'{t}x{n}' for t, n in sorted(targets.items(), reverse=True))}) | `{name}` | {len(deaths[name])} | {', '.join(map(str, adjs)) or '-'} | {breakdown} |")
    print()


def availability_table(root: Path) -> None:
    """From the 5 s pid samples of the hidden hour: how often each watched process was absent, and for the :core variant how often the IME was up without :core. A :core death counts as alone when no :ime death is logged within 10 s of it."""
    print(f"#### {root.name}: hidden hour, pid samples every 5 s\n")
    print("| configuration | samples | process | absent samples | share absent | :core deaths alone / together with :ime | samples with :ime up and :core absent |")
    print("|---|---|---|---|---|---|---|")
    for config in CONFIGS:
        hidden = root / config / "hidden"
        # A configuration whose hidden hour is still running has no logcat-filtered.txt yet.
        if not (hidden / "logcat-filtered.txt").exists():
            continue
        samples = []
        for line in (hidden / "pids.txt").read_text().splitlines():
            entries = dict(entry.split("=", 1) for entry in line.split()[1:])
            samples.append(entries)
        deaths: dict[str, list[float]] = defaultdict(list)
        for line in (hidden / "logcat-filtered.txt").read_text().splitlines():
            match = re.match(r"^\s*(\d+\.\d+)\s.*am_proc_died: \[\d+,\d+,([^,]+),", line)
            if match:
                deaths[match[2]].append(float(match[1]))
        names = list(samples[0].keys()) if samples else []
        for name in names:
            absent = sum(1 for sample in samples if not sample.get(name))
            alone = together = "-"
            orphan = "-"
            if name.endswith(":core"):
                ime = name[: -len(":core")] + ":ime"
                together_count = sum(1 for when in deaths[name] if any(abs(when - other) <= 10 for other in deaths[ime]))
                alone = str(len(deaths[name]) - together_count)
                together = str(together_count)
                orphan = str(sum(1 for sample in samples if sample.get(ime) and not sample.get(name)))
            print(f"| {config} | {len(samples)} | `{name}` | {absent} | {absent / len(samples):.0%} | {alone} / {together} | {orphan} |")
    print()


def reconnect_table(root: Path) -> None:
    print(f"#### {root.name}: :core reconnects (disconnect to first socket reply, ms)\n")
    print("| source | reconnects | values | restart delays ActivityManager scheduled |")
    print("|---|---|---|---|")
    core = root / "core"
    sources = [("SIGKILL, wait for the system restart", core / "reconnect-wait" / "reconnect-log.txt"), ("SIGKILL, unbind and bind again", core / "reconnect-rebind" / "reconnect-log.txt"), ("hidden hour (memory pressure)", core / "hidden" / "logcat-filtered.txt")]
    for label, path in sources:
        if not path.exists():
            continue
        values = [event["disconnect_to_first_reply_ms"] for event in events(path) if event.get("event") == "core_reconnected"]
        delays = re.findall(r"Scheduling restart of crashed service app\.msime\.spike\.coreservice/\.CoreService in (\d+)ms", path.read_text())
        print(f"| {label} | {len(values)} | {', '.join(map(str, values)) or '-'} | {', '.join(delays) or '-'} |")
    print()


def typing_table(root: Path) -> None:
    print(f"#### {root.name}: typing and pings\n")
    print("| configuration | keys | commits | mean key handling (us, main thread, includes the engine call) | ping replies logged | ping rtt us (median of logged) | engine_us (median of logged) | go_sys MB (last) |")
    print("|---|---|---|---|---|---|---|---|")
    for config in ("core", "inproc"):
        log = events(root / config / "typing-log.txt")
        typing = [event for event in log if event.get("event") == "ime_typing"]
        pings = [event["reply"] for event in log if event.get("event") in ("core_ping", "inproc_ping", "core_ready")]
        rtts = sorted(reply["rtt_us"] for reply in pings if "rtt_us" in reply)
        engine = sorted(reply["engine_us"] for reply in pings if "engine_us" in reply)
        last = typing[-1] if typing else {}
        go_sys = pings[-1]["go_sys"] / 1048576 if pings and "go_sys" in pings[-1] else None
        print(f"| {config} | {last.get('keys', '-')} | {last.get('commits', '-')} | {last.get('mean_key_us', '-')} | {len(pings)} | {rtts[len(rtts) // 2] if rtts else '-'} | {engine[len(engine) // 2] if engine else '-'} | {f'{go_sys:.1f}' if go_sys is not None else '-'} |")
    print()


def main() -> None:
    if len(sys.argv) < 2:
        sys.exit(__doc__)
    for argument in sys.argv[1:]:
        root = Path(argument)
        pss_table(root)
        typing_table(root)
        kill_table(root)
        availability_table(root)
        reconnect_table(root)


if __name__ == "__main__":
    main()
