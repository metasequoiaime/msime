#!/usr/bin/env python3
"""Android 快照队列状态事务只经带 Context 的 Go Core。"""

from pathlib import Path
import sys


ROOT = Path(__file__).resolve().parents[1]
SOURCE = ROOT / "platforms/android/java/app/msime/android/dictionary/DictionarySnapshotQueue.java"


def main() -> int:
    source = SOURCE.read_text(encoding="utf-8")
    for signature in (
        "read(Path directory)",
        "importAndroidV1(Path directory)",
        "enqueue(Path directory",
        "cancel(Path directory",
        "process(Path directory",
    ):
        if signature in source:
            print(f"{SOURCE}: 不应保留无上下文入口 {signature}", file=sys.stderr)
            return 1
    if "CoreClientCalls.snapshotQueue(context" not in source:
        print(f"{SOURCE}: 快照队列应经 Go Core", file=sys.stderr)
        return 1
    if "NativeClient.snapshotQueue" not in source:
        print(f"{SOURCE}: process 的 Engine 兼容边界应保留", file=sys.stderr)
        return 1
    if 'if ("process".equals(request.optString("operation"))) return callEngine(request);' not in source:
        print(f"{SOURCE}: process 的 Engine 回退边界应保留", file=sys.stderr)
        return 1
    print("Android snapshot queue state operations use Context-bound Go Core")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
