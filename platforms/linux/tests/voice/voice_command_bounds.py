#!/usr/bin/env python3
"""Synthetic voice helper process tests; no audio, credentials, or private data."""
import importlib.util
from importlib.machinery import SourceFileLoader
import json
import os
from pathlib import Path
import socket
import subprocess
import sys
import tempfile
import threading
import time
import unittest


ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / "scripts"))
loader = SourceFileLoader("msime_voice_command_provider", str(ROOT / "scripts" / "msime-linux-voice-provider"))
spec = importlib.util.spec_from_loader(loader.name, loader)
provider = importlib.util.module_from_spec(spec)
spec.loader.exec_module(provider)


class VoiceCommandBounds(unittest.TestCase):
    def test_output_is_discarded_when_the_caller_does_not_need_it(self):
        self.assertEqual(provider.command(["/bin/sh", "-c", "printf fixture"], timeout=1), b"")

    def test_captured_output_is_bounded_and_processes_time_out(self):
        self.assertEqual(
            provider.command(["/bin/sh", "-c", "printf abc"], timeout=1, max_output=3), b"abc")
        with self.assertRaises(ValueError):
            provider.command(["/bin/sh", "-c", "printf abcd"], timeout=1, max_output=3)
        with self.assertRaises(subprocess.TimeoutExpired):
            provider.command(["/bin/sh", "-c", "sleep 1"], timeout=0.02, max_output=3)

    def test_capture_and_input_are_not_combined(self):
        with self.assertRaises(ValueError):
            provider.command(["/bin/sh", "-c", "exit 0"], data=b"fixture", max_output=1)

    def test_stop_event_interrupts_command_promptly(self):
        stop = threading.Event()
        timer = threading.Timer(0.08, stop.set)
        timer.start()
        started = time.monotonic()
        try:
            result = provider.command(
                [sys.executable, "-c", "import sys, time; sys.stdin.buffer.read(); time.sleep(5)"],
                data=b"cue",
                timeout=3,
                stop=stop,
            )
        finally:
            timer.cancel()
        self.assertEqual(result, b"")
        self.assertLess(time.monotonic() - started, 1.0)


class VoiceCaptureFeedback(unittest.TestCase):
    def setUp(self):
        self.directory = tempfile.TemporaryDirectory()
        self.root = Path(self.directory.name)
        self.bin = self.root / "bin"
        self.bin.mkdir()
        self.old_path = os.environ.get("PATH", "")
        os.environ["PATH"] = str(self.bin) + os.pathsep + self.old_path

    def tearDown(self):
        os.environ["PATH"] = self.old_path
        self.directory.cleanup()

    def write_exec(self, name, content):
        path = self.bin / name
        path.write_text(content, encoding="utf-8")
        path.chmod(0o755)
        return path

    def install_fake_pactl(self, state_file, log_file, cue_active_file):
        self.write_exec("pactl", f"""#!{sys.executable}
import json
from pathlib import Path
import sys
import time

state_path = Path({str(state_file)!r})
log_path = Path({str(log_file)!r})
cue_active = Path({str(cue_active_file)!r})
state = json.loads(state_path.read_text(encoding="utf-8"))
args = sys.argv[1:]
with log_path.open("a", encoding="utf-8") as log:
    log.write(json.dumps({{"t": time.monotonic(), "args": args, "cue_active": cue_active.exists()}}) + "\\n")

if args[:3] == ["--format=json", "list", "sink-inputs"]:
    streams = [{{"index": 7, "mute": state["music_muted"],
                 "properties": {{"object.serial": 107, "application.name": "music"}}}}]
    if cue_active.exists():
        streams.append({{"index": 99, "mute": state["cue_muted"],
                         "properties": {{"object.serial": 199, "application.name": "paplay"}}}})
    print(json.dumps(streams))
elif len(args) == 3 and args[0] == "set-sink-input-mute":
    idx = int(args[1])
    muted = args[2] == "1"
    if idx == 7:
        state["music_muted"] = muted
    elif idx == 99:
        state["cue_muted"] = muted
    state_path.write_text(json.dumps(state), encoding="utf-8")
""")

    def test_start_cue_runs_before_mute_watch_and_is_never_muted(self):
        # AudioMuteWatch 每 0.5s 轮询一次；模拟提示音播放 0.65s，验证轮询在提示音结束后才启动，不会静音提示音。
        state_file = self.root / "pactl-state.json"
        log_file = self.root / "pactl.log"
        cue_active = self.root / "cue.active"
        cue_done = self.root / "cue.done"
        state_file.write_text(json.dumps({"music_muted": False, "cue_muted": False}), encoding="utf-8")
        self.install_fake_pactl(state_file, log_file, cue_active)
        self.write_exec("paplay", f"""#!{sys.executable}
from pathlib import Path
import sys
import time

sys.stdin.buffer.read()
active = Path({str(cue_active)!r})
active.touch()
try:
    time.sleep(0.65)
finally:
    try:
        active.unlink()
    except FileNotFoundError:
        pass
Path({str(cue_done)!r}).touch()
""")
        recorder = self.write_exec("fake-recorder", f"""#!{sys.executable}
import os, time
while True:
    os.write(1, b"\\x01\\x00" * 800)
    time.sleep(0.05)
""")
        session = provider.Session()
        started_events = []
        left, right = socket.socketpair()
        try:
            def stop_after_watch():
                deadline = time.monotonic() + 5
                while not cue_done.exists() and time.monotonic() < deadline:
                    time.sleep(0.02)
                # 提示音结束后等待 AudioMuteWatch 至少再跑一次轮询，确认仍能正常监听新流。
                time.sleep(0.65)
                session.control(False)

            stopper = threading.Thread(target=stop_after_watch, daemon=True)
            stopper.start()
            pcm, recorded = provider.capture(
                session, left, [str(recorder)], 5,
                {"sound_enabled": True, "start_sound": True, "end_sound": False, "mute_system_audio": True},
                on_started=lambda: started_events.append(time.monotonic()),
            )
            stopper.join(timeout=2)
        finally:
            left.close()
            right.close()

        self.assertEqual(len(started_events), 1)
        self.assertGreater(recorded, 0)
        self.assertEqual(len(pcm), recorded)
        final_state = json.loads(state_file.read_text(encoding="utf-8"))
        self.assertFalse(final_state["cue_muted"], "AudioMuteWatch 不得静音正在播放的提示音")
        self.assertFalse(final_state["music_muted"], "录音结束后必须恢复被静音的系统音频")
        entries = [json.loads(line) for line in log_file.read_text(encoding="utf-8").splitlines()]
        self.assertFalse(any(e["cue_active"] for e in entries), "提示音播放期间不得调用 pactl 轮询静音")
        list_calls = [e for e in entries if e["args"] == ["--format=json", "list", "sink-inputs"]]
        self.assertGreaterEqual(len(list_calls), 3, "提示音结束后应继续启动 AudioMuteWatch 轮询")
        self.assertIn(["set-sink-input-mute", "7", "1"], [e["args"] for e in entries])
        self.assertIn(["set-sink-input-mute", "7", "0"], [e["args"] for e in entries])

    def test_short_recording_interrupts_blocked_start_cue_without_dropping_audio(self):
        # 提示音播放器故意阻塞不退出时，短录音正常停止必须立刻中断提示音并保留全部已录 PCM。
        state_file = self.root / "pactl-state.json"
        log_file = self.root / "pactl.log"
        cue_active = self.root / "cue.active"
        state_file.write_text(json.dumps({"music_muted": False, "cue_muted": False}), encoding="utf-8")
        self.install_fake_pactl(state_file, log_file, cue_active)
        self.write_exec("paplay", f"""#!{sys.executable}
from pathlib import Path
import sys
import time

sys.stdin.buffer.read()
Path({str(cue_active)!r}).touch()
time.sleep(10)
""")
        recorder = self.write_exec("fake-recorder", f"""#!{sys.executable}
import os, time
for _ in range(20):
    os.write(1, b"\\x02\\x00" * 800)
    time.sleep(0.02)
time.sleep(10)
""")
        session = provider.Session()
        received = bytearray()
        left, right = socket.socketpair()
        try:
            def on_audio(chunk):
                received.extend(chunk)
                if len(received) >= 16000 and cue_active.exists():
                    session.control(False)

            def fallback_stop():
                deadline = time.monotonic() + 3
                while not (len(received) >= 16000 and cue_active.exists()) and time.monotonic() < deadline:
                    time.sleep(0.02)
                session.control(False)

            stopper = threading.Thread(target=fallback_stop, daemon=True)
            stopper.start()
            started = time.monotonic()
            _, recorded = provider.capture(
                session, left, [str(recorder)], 5,
                {"sound_enabled": True, "start_sound": True, "end_sound": False, "mute_system_audio": True},
                on_audio=on_audio,
            )
            elapsed = time.monotonic() - started
            stopper.join(timeout=2)
        finally:
            left.close()
            right.close()

        self.assertGreaterEqual(recorded, 16000, "短录音期间已采集的 PCM 被静默丢弃")
        self.assertEqual(len(received), recorded)
        self.assertLess(elapsed, 1.5, "停止短录音时被阻塞的提示音拖住了清理流程")
        final_state = json.loads(state_file.read_text(encoding="utf-8"))
        self.assertFalse(final_state["music_muted"], "短录音结束后必须恢复系统音频")

    def test_stop_before_first_pcm_sample_skips_status_and_cues(self):
        cue_marker = self.root / "cue.ran"
        self.write_exec("paplay", f"""#!{sys.executable}
from pathlib import Path
import sys
sys.stdin.buffer.read()
Path({str(cue_marker)!r}).touch()
""")
        recorder = self.write_exec("fake-recorder", f"""#!{sys.executable}
import time
time.sleep(10)
""")
        session = provider.Session()
        started = []
        left, right = socket.socketpair()
        try:
            timer = threading.Timer(0.08, lambda: session.control(False))
            timer.start()
            try:
                pcm, recorded = provider.capture(
                    session, left, [str(recorder)], 5,
                    {"sound_enabled": True, "start_sound": True, "end_sound": True},
                    on_started=lambda: started.append(True),
                )
            finally:
                timer.cancel()
        finally:
            left.close()
            right.close()

        self.assertEqual(pcm, b"")
        self.assertEqual(recorded, 0)
        self.assertEqual(started, [])
        self.assertFalse(cue_marker.exists(), "首个样本到达前停止录音不得播放起止提示音")


if __name__ == "__main__":
    unittest.main()
