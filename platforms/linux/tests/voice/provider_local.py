#!/usr/bin/env python3
"""The real voice service with on-device recognition: no private file, a fake recorder and either the fake helper or the built msime-voice-local without its runtime.

A `local` request must record, forward partials and the final transcript, and hand the model path, language and dictionary hotwords to the helper; an unusable model path fails the request; a helper whose sherpa-onnx runtime is missing answers voice_dependency_missing with detail local_asr and leaves the service running. Linux only: the provider authenticates peers with SO_PEERCRED.

Usage: provider_local.py <built msime-voice-local>
"""
import json
import os
from pathlib import Path
import select
import shutil
import signal
import socket
import subprocess
import sys
import tempfile
import time
import unittest


ROOT = Path(__file__).resolve().parents[2]
PROVIDER = ROOT / "scripts" / "msime-linux-voice-provider"
FAKE_HELPER = Path(__file__).resolve().parent / "local_fake_helper.py"
BUILT_HELPER = None
# Endless silence; the recording limit ends it after two seconds.
# cat 按运行测试时的 PATH 解析，不假定 /bin/cat：Nix 构建沙箱里 /bin 下只有 sh。
FAKE_RECORDER = "#!/bin/sh\n: > \"$FAKE_RECORDER_STARTED\"\nexec %s /dev/zero\n" % shutil.which("cat")


@unittest.skipUnless(sys.platform == "linux", "requires SO_PEERCRED peer authentication")
class LocalProvider(unittest.TestCase):
    def setUp(self):
        self.directory = tempfile.TemporaryDirectory()
        self.root = Path(self.directory.name)
        self.root.chmod(0o700)
        self.socket = self.root / "voice.sock"
        self.cue_started = self.root / "cue.started"
        self.bin = self.root / "bin"
        self.bin.mkdir()
        self.recorder = self.bin / "parec"
        self.recorder.write_text(FAKE_RECORDER)
        self.recorder.chmod(0o755)
        self.log = self.root / "helper.log"
        self.recorder_started = self.root / "recorder.started"
        self.fake = self.root / "msime-voice-local"
        self.fake.write_text('#!/bin/sh\nexec "%s" "%s" "$@"\n' % (sys.executable, FAKE_HELPER))
        self.fake.chmod(0o755)
        self.model = self.root / "x-asr-zh-en-streaming"
        self.model.mkdir()
        (self.model / "msime-model.json").write_text(json.dumps({"id": "x-asr-zh-en-streaming", "hotwords": "native"}))
        self.process = None

    def tearDown(self):
        if self.process and self.process.poll() is None:
            self.process.send_signal(signal.SIGTERM)
            try:
                self.process.wait(timeout=10)
            except subprocess.TimeoutExpired:
                self.process.kill()
                self.process.wait()
        if self.process:
            self.process.stderr.close()
        self.directory.cleanup()

    def start(self, helper, max_recording_seconds=2):
        # No --config file exists: on-device recognition must not need one. PATH holds only the fake recorder; cue players are optional.
        environment = {"PATH": str(self.bin), "LC_ALL": "C.UTF-8", "MSIME_VOICE_LOCAL_HELPER": str(helper),
                       "FAKE_HELPER_LOG": str(self.log), "FAKE_RECORDER_STARTED": str(self.recorder_started)}
        self.process = subprocess.Popen(
            [sys.executable, "-S", str(PROVIDER), str(self.socket), "--config", str(self.root / "voice-provider.json"),
             "--capture", "pulse", "--max-recording-seconds", str(max_recording_seconds)],
            env=environment, stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, stderr=subprocess.PIPE)
        for _ in range(200):
            if self.process.poll() is not None:
                self.fail("provider exited: " + self.process.stderr.read().decode())
            if self.socket.exists():
                return
            self.process_wait(0.05)
        self.fail("provider socket did not appear")

    def process_wait(self, seconds):
        try:
            self.process.wait(timeout=seconds)
        except subprocess.TimeoutExpired:
            pass

    def connect(self):
        client = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
        client.settimeout(30)
        client.connect(str(self.socket))
        return client

    def voice(self, generation, options):
        client = self.connect()
        request = {"version": 1, "kind": "voice",
                   "query": {"language": "zh-cn", "generation": generation, "stream": True,
                             "events": ["status"], "options": {"sound_enabled": False, **options}}}
        client.sendall(json.dumps(request).encode() + b"\n")
        return client, client.makefile("rb")

    def read(self, lines):
        line = lines.readline()
        self.assertTrue(line.endswith(b"\n"), "provider closed without a reply")
        return json.loads(line)

    def options(self, **extra):
        return dict({"asr_provider": "local", "asr_model_path": str(self.model),
                     "voice_hotwords": "水杉\tshui shan\n输入法\tshu ru fa"}, **extra)

    def requests(self):
        return [json.loads(line) for line in self.log.read_text(encoding="utf-8").splitlines()]

    def test_local_recording_streams_partials_and_the_final_transcript(self):
        self.start(self.fake)
        client, lines = self.voice(1, self.options())
        with client, lines:
            self.assertEqual(self.read(lines), {"generation": 1, "type": "status", "phase": "recording", "ok": True})
            replies = []
            while True:
                reply = self.read(lines)
                replies.append(reply)
                if reply["type"] == "final":
                    break
            self.assertEqual(replies[-1], {"generation": 1, "text": "水杉输入法", "type": "final", "ok": True})
            for reply in replies[:-1]:
                if reply["type"] == "partial":
                    self.assertRegex(reply["text"], r"^听到\d秒$")
                else:
                    self.assertEqual(reply, {"generation": 1, "type": "status", "phase": "recognizing", "ok": True})
            self.assertEqual(lines.readline(), b"")
        start = self.requests()[0]
        self.assertEqual((start["op"], start["model"], start["language"], start["hotwords"]),
                         ("start", str(self.model), "zh-cn", ["水杉", "输入法"]))
        self.assertEqual(self.requests()[-1]["op"], "finish")
        self.assertGreater(sum(request.get("bytes", 0) for request in self.requests()), 32000)

        # The next recording reuses the warm helper.
        client, lines = self.voice(2, self.options())
        with client, lines:
            while True:
                reply = self.read(lines)
                if reply["type"] == "final":
                    break
            self.assertEqual(reply["text"], "水杉输入法")
        self.assertEqual(len({request["pid"] for request in self.requests()}), 1)
        self.assertIsNone(self.process.poll(), "voice service stays up")

    def wait_for_file(self, path):
        deadline = time.monotonic() + 5
        while not path.exists() and time.monotonic() < deadline:
            time.sleep(0.01)
        self.assertTrue(path.exists(), path.name)

    def test_recording_and_start_cue_wait_for_a_complete_pcm_sample(self):
        first_byte = self.root / "first-byte"
        first_byte_written = self.root / "first-byte-written"
        second_byte = self.root / "second-byte"
        cue_release = self.root / "cue-release"
        self.recorder.write_text(f"""#!{sys.executable}
import os
from pathlib import Path
import time

def wait(path):
    while not Path(path).exists():
        time.sleep(0.01)

Path({str(self.recorder_started)!r}).touch()
wait({str(first_byte)!r})
os.write(1, bytes(1))
Path({str(first_byte_written)!r}).touch()
wait({str(second_byte)!r})
# 提示音释放前按实时速率持续输出 PCM，避免立刻打满录音上限提前结束会话。
os.write(1, bytes(4096))
while not Path({str(cue_release)!r}).exists():
    time.sleep(0.02)
    try:
        os.write(1, bytes(640))
    except BrokenPipeError:
        raise SystemExit(0)
os.execl({shutil.which("cat")!r}, "cat", "/dev/zero")
""")
        player = self.bin / "paplay"
        player.write_text(f"""#!{sys.executable}
from pathlib import Path
import sys
import time

sys.stdin.buffer.read()
Path({str(self.cue_started)!r}).touch()
while not Path({str(cue_release)!r}).exists():
    time.sleep(0.01)
""")
        player.chmod(0o755)
        self.start(self.fake, max_recording_seconds=5)
        client, replies = self.voice(5, self.options(sound_enabled=True, end_sound=False))
        with client, replies:
            self.wait_for_file(self.recorder_started)
            self.assertFalse(select.select([client], [], [], 0.15)[0], "进程刚启动就发送了录音状态")
            self.assertFalse(self.cue_started.exists(), "首个样本前播放了提示音")
            first_byte.touch()
            self.wait_for_file(first_byte_written)
            self.assertFalse(select.select([client], [], [], 0.15)[0], "半个样本触发了录音状态")
            self.assertFalse(self.cue_started.exists(), "半个样本触发了提示音")
            second_byte.touch()
            self.assertEqual(self.read(replies), {"generation": 5, "type": "status", "phase": "recording", "ok": True})
            self.wait_for_file(self.cue_started)
            # 播放器故意不退出，识别器仍必须收到已经读取的 PCM。
            deadline = time.monotonic() + 1
            while '"op": "audio"' not in self.log.read_text() and time.monotonic() < deadline:
                time.sleep(0.01)
            self.assertIn('"op": "audio"', self.log.read_text())
            cue_release.touch()
            while True:
                reply = self.read(replies)
                if reply["type"] == "final":
                    break
                self.assertNotEqual(reply.get("phase"), "recording")
            self.assertEqual(reply, {"generation": 5, "text": "水杉输入法", "type": "final", "ok": True})

    def send_control(self, kind, generation):
        with self.connect() as client:
            request = {"version": 1, "kind": kind, "query": {"generation": generation}}
            client.sendall(json.dumps(request).encode() + b"\n")

    def test_short_stop_while_start_cue_blocks_keeps_audio_and_restores_mute(self):
        state_file = self.root / "pactl-state.json"
        cue_active = self.root / "cue.active"
        state_file.write_text(json.dumps({"music_muted": False, "cue_muted": False}), encoding="utf-8")
        # 按 16kHz 单声道 16 位 PCM 实时速率输出，避免 /dev/zero 在提示音启动前打满录音上限。
        self.recorder.write_text(f"""#!{sys.executable}
import os
import time

chunk = bytes(640)
while True:
    try:
        os.write(1, chunk)
    except BrokenPipeError:
        break
    time.sleep(0.02)
""")
        self.recorder.chmod(0o755)
        owner_pid = os.getpid()
        pactl = self.bin / "pactl"
        pactl.write_text(f"""#!{sys.executable}
import json
from pathlib import Path
import sys

state_path = Path({str(state_file)!r})
cue_active = Path({str(cue_active)!r})
state = json.loads(state_path.read_text(encoding="utf-8"))
args = sys.argv[1:]
if args[:3] == ["--format=json", "list", "sink-inputs"]:
    streams = [{{"index": 7, "mute": state["music_muted"],
                 "properties": {{"object.serial": 107, "application.name": "music",
                                 "application.process.id": {str(owner_pid)!r}}}}}]
    if cue_active.exists():
        streams.append({{"index": 99, "mute": state["cue_muted"],
                         "properties": {{"object.serial": 199, "application.name": "paplay",
                                         "application.process.id": {str(owner_pid)!r}}}}})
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
        pactl.chmod(0o755)
        player = self.bin / "paplay"
        player.write_text(f"""#!{sys.executable}
from pathlib import Path
import sys
import time

sys.stdin.buffer.read()
Path({str(cue_active)!r}).touch()
time.sleep(10)
""")
        player.chmod(0o755)
        self.start(self.fake, max_recording_seconds=10)
        client, replies = self.voice(
            6, self.options(sound_enabled=True, end_sound=False, mute_system_audio=True))
        with client, replies:
            self.assertEqual(self.read(replies), {"generation": 6, "type": "status", "phase": "recording", "ok": True})
            self.wait_for_file(cue_active)
            mid_state = json.loads(state_file.read_text(encoding="utf-8"))
            self.assertTrue(mid_state["music_muted"], "开始录音时应先静音已有播放流")
            self.assertFalse(mid_state["cue_muted"], "开始提示音不得被静音")
            # 等待至少 0.3 秒 PCM 到达本地识别器，同时让提示音保持阻塞。
            deadline = time.monotonic() + 2
            while sum(r.get("bytes", 0) for r in self.requests()) < 9600 and time.monotonic() < deadline:
                time.sleep(0.02)
            self.assertGreaterEqual(sum(r.get("bytes", 0) for r in self.requests()), 9600)
            stopped_at = time.monotonic()
            self.send_control("voice_stop", 6)
            while True:
                reply = self.read(replies)
                if reply["type"] == "final":
                    break
            self.assertLess(time.monotonic() - stopped_at, 1.5, "短录音停止被阻塞的开始提示音拖住")
            self.assertEqual(reply, {"generation": 6, "text": "水杉输入法", "type": "final", "ok": True})
        final_state = json.loads(state_file.read_text(encoding="utf-8"))
        self.assertFalse(final_state["cue_muted"], "开始提示音不得被静音")
        self.assertFalse(final_state["music_muted"], "短录音结束后必须恢复系统音频")

    def test_an_unusable_model_path_fails_the_request(self):
        self.start(self.fake)
        for path in ("relative/model", str(self.root / "absent"), str(self.bin / "parec")):
            with self.subTest(path=path):
                client, lines = self.voice(3, self.options(asr_model_path=path))
                with client, lines:
                    self.assertEqual(self.read(lines), {"generation": 3, "text": "", "type": "final", "ok": False})
                    self.assertEqual(lines.readline(), b"")
        self.assertFalse(self.log.exists(), "no helper starts for an unusable model")

    def test_the_built_helper_without_its_runtime_is_a_missing_dependency(self):
        if BUILT_HELPER is None:
            self.skipTest("no built msime-voice-local given")
        self.start(BUILT_HELPER)
        client, lines = self.voice(4, self.options())
        with client, lines:
            self.assertEqual(self.read(lines), {"generation": 4, "text": "", "type": "final", "ok": False,
                                                "error": "voice_dependency_missing", "detail": "local_asr"})
            self.assertEqual(lines.readline(), b"")
        self.assertIsNone(self.process.poll(), "voice service stays up")
        self.process.send_signal(signal.SIGTERM)
        self.process.wait(timeout=10)
        self.assertIn("local_asr unavailable: ", self.process.stderr.read().decode())


if __name__ == "__main__":
    if len(sys.argv) > 1 and not sys.argv[1].startswith("-"):
        BUILT_HELPER = Path(sys.argv.pop(1)).resolve()
        if not os.access(BUILT_HELPER, os.X_OK):
            sys.exit("not an executable helper: %s" % BUILT_HELPER)
    unittest.main()
