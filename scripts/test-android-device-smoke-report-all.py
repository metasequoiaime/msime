#!/usr/bin/env python3
"""Android 设备验收 smoke.sh 的失败收集：一项失败后接着跑互不依赖的检查，最后列出全部失败并以非零退出；只在后面的检查已经没有意义时当场停下。

用假的 adb、辅助脚本和 sleep 在临时目录里跑真实的 smoke.sh，不需要模拟器。缺 bash 或 xmllint（smoke.sh 用它读清单）时跳过。
"""

from pathlib import Path
import os
import re
import shutil
import subprocess
import sys
import tempfile


ROOT = Path(__file__).resolve().parent.parent
DEVICE = ROOT / "platforms/android/tests/device"
SERIAL = "emulator-5580"
IME = "app.msime.android/.MSIMEInputService"

# 假 adb：按 instrumentation 的类名（带第一个 -e 参数时写成 类名:参数）决定通过、失败、崩溃或打印通过后非零退出，并把调用记进 calls。
FAKE_ADB = r"""#!/usr/bin/env bash
state=$FAKE_STATE
echo "adb $*" >> "$state/calls"
if [[ -e "$state/dead" ]]; then echo "error: device '$2' not found" >&2; exit 1; fi
shift 2
has() { [[ " $1 " == *" $2 "* ]]; }
case "$*" in
  "emu avd name") printf 'msime-client-test-api%s\r\nOK\r\n' "$FAKE_SDK"; exit 0 ;;
  "shell getprop sys.boot_completed") echo 1; exit 0 ;;
  "shell wm size") printf 'Physical size: 1080x2400\nOverride size: 1280x2560\n'; exit 0 ;;
  "shell wm density") printf 'Physical density: 440\nOverride density: 420\n'; exit 0 ;;
  "shell settings get system font_scale") echo 1.1; exit 0 ;;
  "shell getprop ro.build.version.sdk") echo "$FAKE_SDK"; exit 0 ;;
  "shell settings get secure default_input_method")
    if [[ -e "$state/ime-stuck" ]]; then echo com.android.inputmethod.latin/.LatinIME; else echo "$FAKE_IME"; fi
    exit 0 ;;
  "shell settings get secure show_ime_with_hard_keyboard") echo "${FAKE_SOFT_KEYBOARD:-null}"; exit 0 ;;
  "shell locksettings verify") echo "Lock credential verified successfully"; exit 0 ;;
  install*) echo Success; exit 0 ;;
  "shell input tap 630 1447")
    touch "$state/model-deferred"; exit 0 ;;
  pull*)
    if [[ -n "${FAKE_MODEL_DIALOG:-}" && ! -e "$state/model-deferred" ]]; then
      title="下载整句增强模型？"
      [[ "$FAKE_MODEL_DIALOG" == unrelated ]] && title="删除个人词库？"
      printf '<hierarchy><node package="app.msime.android" text="%s" resource-id="app.msime.android:id/alertTitle"/><node package="app.msime.android" text="以后再说" resource-id="android:id/button2" bounds="[524,1384][737,1510]"/></hierarchy>\n' "$title" > "$3"
      exit 0
    fi
    printf '%s\n' '<hierarchy><node text="试用键盘" resource-id="" bounds="[0,0][10,10]"/></hierarchy>' > "$3"
    exit 0 ;;
esac
if [[ "$1 $2 $3" == "shell am instrument" ]]; then
  component=${!#}
  key=${component##*.}
  args=("$@")
  for ((i = 0; i < ${#args[@]}; i++)); do
    if [[ "${args[i]}" == -e ]]; then key="$key:${args[i + 1]}"; break; fi
  done
  echo "instrument $key" >> "$state/calls"
  if has "${FAKE_CRASH:-}" "$key"; then
    printf 'INSTRUMENTATION_RESULT: shortMsg=Process crashed.\nINSTRUMENTATION_CODE: 0\n'
  elif has "${FAKE_FAIL:-}" "$key"; then
    printf 'MSIME_DEVICE_SMOKE_FAILED: fake stage of %s (AssertionError) Expected synthetic UI state was not observed\nIME showed [a, b]\n\nINSTRUMENTATION_CODE: 0\n' "$key"
  elif [[ "$key" == AccountStorageDeviceSmoke:skin-download ]]; then
    printf 'MSIME_SKIN_DOWNLOAD_STREAM_PASSED\nINSTRUMENTATION_CODE: -1\n'
  else
    printf 'MSIME_DEVICE_SMOKE_PASSED: %s MSIME_DICTIONARY_IMPORT_PASSED MSIME_DICTIONARY_ENTRY_EDIT_PASSED MSIME_LOCAL_SPEECH_HANDLES_PASSED\nINSTRUMENTATION_CODE: -1\n' "$key"
  fi
  if has "${FAKE_DIE_AFTER:-}" "$key"; then touch "$state/dead"; fi
  if has "${FAKE_IME_STUCK_AFTER:-}" "$key"; then touch "$state/ime-stuck"; fi
  if has "${FAKE_NONZERO:-}" "$key"; then exit 7; fi
  exit 0
fi
exit 0
"""

# 假辅助脚本：名字在 FAKE_FAIL_SCRIPTS 里就像真脚本那样打印套件失败行和说明后退出 1。
FAKE_SCRIPT = r"""#!/usr/bin/env bash
name=$(basename "$0" .sh)
echo "script $name $*" >> "$FAKE_STATE/calls"
if [[ " ${FAKE_FAIL_SCRIPTS:-} " == *" $name "* ]]; then
  echo "MSIME_DEVICE_SMOKE_FAILED: $name phase (AssertionError) fake"
  echo "$name acceptance failed" >&2
  exit 1
fi
echo "$name passed"
"""

SCRIPTS = (
    "build-editor.sh",
    "clipboard-export.sh",
    "clipboard-edit-lifecycle.sh",
    "diagnostics-export-directory.sh",
    "handwriting-smoke.sh",
    "voice-lifecycle.sh",
)


def manifest() -> str:
    """真实的设备测试清单，补上 smoke.sh 引用了而清单里没有的入口。

    run_instrumentation 按清单判定目标包，引用了未声明的入口时它返回 1，那一项照常记为失败。这里只检查失败怎么收集，清单完不完整不归这个测试管，所以补齐，免得「全部通过」的场景被那一项带偏。
    """
    text = (DEVICE / "AndroidManifest.xml").read_text(encoding="utf-8")
    smoke = (DEVICE / "smoke.sh").read_text(encoding="utf-8")
    referenced = set(re.findall(r"app\.msime\.android\.test\.(\w+)", smoke))
    referenced |= set(re.findall(r'^ +"(\w+)\|', smoke, re.M))
    missing = sorted(name for name in referenced if f'android:name="app.msime.android.test.{name}"' not in text)
    extra = "".join(
        f'    <instrumentation android:name="app.msime.android.test.{name}" android:targetPackage="app.msime.android" />\n'
        for name in missing
    )
    return text.replace("</manifest>", extra + "</manifest>")


def write(path: Path, text: str, executable: bool = False) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(text, encoding="utf-8")
    if executable:
        path.chmod(0o755)


class Run:
    def __init__(self, base: Path, name: str, flags: list[str], sdk: str = "35", **fake: str) -> None:
        root = base / name
        device = root / "platforms/android/tests/device"
        device.mkdir(parents=True)
        shutil.copy(DEVICE / "smoke.sh", device / "smoke.sh")
        write(device / "AndroidManifest.xml", manifest())
        for script in SCRIPTS:
            write(device / script, FAKE_SCRIPT, executable=True)
        write(root / "sdk/platform-tools/adb", FAKE_ADB, executable=True)
        shutil.copyfile(DEVICE / "trackpad-layout.sh", device / "trackpad-layout.sh")
        write(root / "bin/sleep", "#!/bin/sh\nexit 0\n", executable=True)
        state = root / "state"
        state.mkdir()
        summary = root / "step-summary.md"
        env = {key: value for key, value in os.environ.items() if not key.startswith(("FAKE_", "MSIME_", "GITHUB_"))}
        env.update({
            "ANDROID_SDK_ROOT": str(root / "sdk"),
            "PATH": f"{root / 'bin'}{os.pathsep}{env.get('PATH', '')}",
            "FAKE_STATE": str(state),
            "FAKE_SDK": sdk,
            "FAKE_IME": IME,
            "GITHUB_STEP_SUMMARY": str(summary),
        })
        env.update({f"FAKE_{key.upper()}": value for key, value in fake.items()})
        completed = subprocess.run(
            ["bash", str(device / "smoke.sh"), SERIAL, *flags],
            env=env, stdin=subprocess.DEVNULL, capture_output=True, text=True, timeout=120,
        )
        self.name = name
        self.code = completed.returncode
        self.stdout = completed.stdout
        self.stderr = completed.stderr
        self.calls = (state / "calls").read_text(encoding="utf-8").splitlines()
        self.summary = summary.read_text(encoding="utf-8") if summary.exists() else ""

    def ran(self, key: str) -> bool:
        return f"instrument {key}" in self.calls

    def ran_script(self, name: str) -> bool:
        return any(line.startswith(f"script {name} ") for line in self.calls)

    def failed_lines(self) -> list[str]:
        return [line for line in self.stderr.splitlines() if line.startswith("FAILED ")]

    def stopped_line(self) -> str:
        lines = [line for line in self.stderr.splitlines() if line.startswith("STOPPED ")]
        return lines[0] if lines else ""

    def expect(self, condition: bool, message: str) -> None:
        if not condition:
            print(f"--- {self.name}: exit {self.code}\n--- stdout tail\n{self.stdout[-3000:]}\n--- stderr\n{self.stderr[-3000:]}", file=sys.stderr)
            raise AssertionError(f"{self.name}: {message}")


def main() -> None:
    if shutil.which("bash") is None or shutil.which("xmllint") is None:
        print("Android device smoke failure collection: skipped (needs bash and xmllint)")
        return
    with tempfile.TemporaryDirectory(prefix="msime-smoke-report-") as temp:
        base = Path(temp)

        for sdk in ("28", "35"):
            run = Run(base, f"model-dialog-{sdk}", ["--core"], sdk=sdk, model_dialog="model")
            run.expect(run.code == 0, "整句增强模型询问应选择以后再说，不能阻塞初始化")
            run.expect(f"adb -s {SERIAL} shell input tap 630 1447" in run.calls, "必须点当前弹窗的以后再说按钮")
            run.expect(run.ran("DeviceSmoke"), "关闭可选下载后仍须执行真实输入验收")

        run = Run(base, "unrelated-dialog", ["--core"], model_dialog="unrelated")
        run.expect(run.code == 1 and "Device bootstrap timed out" in run.stopped_line(), "未知弹窗仍须阻止验收")
        run.expect(not any("shell input tap" in c for c in run.calls), "不能盲点其他确认弹窗")

        for setting, restore in (("null", "delete"), ("0", "put")):
            run = Run(base, f"api37-touch-{setting}", ["--clipboard-large-history"], sdk="37", soft_keyboard=setting)
            prefix = f"adb -s {SERIAL} shell settings"
            enable = f"{prefix} put secure show_ime_with_hard_keyboard 1"
            reset = f"{prefix} {restore} secure show_ime_with_hard_keyboard"
            if setting == "0":
                reset += " 0"
            run.expect(run.code == 0, "触屏剪贴板专项应继续执行")
            install = next(index for index, call in enumerate(run.calls) if call.startswith(f"adb -s {SERIAL} install "))
            run.expect(run.calls.index(enable) < install < run.calls.index("instrument DeviceSmoke") < run.calls.index(reset), "装包前打开键区，结束后恢复系统值")

        run = Run(base, "api37-failed-touch", ["--clipboard-large-history"], sdk="37", fail="DeviceSmoke")
        run.expect(run.code == 1, "触屏输入失败仍使专项失败")
        run.expect(run.calls[-1] == f"adb -s {SERIAL} shell settings delete secure show_ime_with_hard_keyboard", "失败后恢复原先未设置的系统值")

        run = Run(base, "full-pass", [])
        run.expect(run.code == 0, "全部通过时应以 0 退出")
        run.expect(run.stdout.rstrip().endswith("Dedicated Android AVD: install, resource setup, system input and live preferences acceptance passed"), "通过时最后一行仍是原来的通过说明")
        run.expect("====" not in run.stderr and run.summary == "", "全部通过时不打印失败汇总，也不写 step summary")
        run.expect(run.ran("LetterHintPunctuationDeviceSmoke:english-swipe") and run.ran_script("clipboard-edit-lifecycle"), "全部通过时应跑到最后一项")
        run.expect(f"script voice-lifecycle {SERIAL} hold" in run.calls, "完整验收应调用长按语音锁定专项")
        run.expect(run.ran("AccountStorageDeviceSmoke:skin-download"), "完整验收必须执行跨进程大照片回归")
        run = Run(base, "skin-stream-fail", [], fail="AccountStorageDeviceSmoke:skin-download")
        run.expect(run.code == 1 and len(run.failed_lines()) == 1, "照片传输失败必须阻止通过")
        run.expect(run.ran("CandidateCanvasDeviceSmoke"), "照片传输失败后应继续收集无关套件结果")

        for sdk in ("28", "35"):
            run = Run(base, f"release-pass-{sdk}", ["--release"], sdk=sdk)
            run.expect(run.code == 0, "发布冒烟应正常结束")
            for suite in ("DeviceSmoke", "HelpcodeImportDeviceSmoke", "DictionaryImportDeviceSmoke",
                          "SessionStoreDeviceSmoke", "CopyDeviceInfoDeviceSmoke", "CompositionRestartDeviceSmoke",
                          "CandidateSkinDeviceSmoke", "CandidateCanvasDeviceSmoke", "SettingsDeviceSmoke:screen-capture"):
                run.expect(run.ran(suite), f"发布必须保留 {suite}")
            run.expect(run.ran_script("clipboard-export") and run.ran_script("clipboard-edit-lifecycle"), "发布必须保留存储链路")
            run.expect(run.ran("ThemeModeDeviceSmoke") == (sdk == "35"), "主题系统切换保留在高版本设备")
            run.expect(not run.ran("NumberPadDeviceSmoke") and not run.ran("NumberPadDeviceSmoke:random-digits"), "穷举组合不混进发布冒烟")

        for sdk in ("28", "35"):
            for fail in ("", "TextEditRecentClipboardDeviceSmoke:layout-only"):
                run = Run(base, f"trackpad-layout-{sdk}-{'fail' if fail else 'pass'}",
                          ["--trackpad-layout"], sdk=sdk, fail=fail)
                run.expect(run.code == (1 if fail else 0), "布局专项的失败必须传回门禁")
                run.expect(run.ran("DeviceSmoke") and run.ran("TextEditRecentClipboardDeviceSmoke:layout-only"),
                           "报告配置专项必须执行真实主输入与既有布局套件")
                run.expect(not run.ran("CandidateCanvasDeviceSmoke"), "定向验证不额外运行无关套件")
                for command in ("wm size 1080x2376", "wm density 480", "settings put system font_scale 1.25",
                                "wm size 1280x2560", "wm density 420", "settings put system font_scale 1.1"):
                    run.expect(f"adb -s {SERIAL} shell {command}" in run.calls,
                               f"成功或失败都必须设置并恢复屏幕配置：{command}")

        run = Run(base, "release-failures", ["--release"], fail="CopyDeviceInfoDeviceSmoke ThemeModeDeviceSmoke")
        run.expect(run.code == 1 and len(run.failed_lines()) == 2, "发布中的已知失败必须阻止通过并全部汇总")
        run.expect(run.ran("ThemeModeDeviceSmoke"), "设备信息失败不能掩盖主题失败")

        for sdk in ("28", "35"):
            run = Run(base, f"voice-empty-{sdk}", ["--voice-empty"], sdk=sdk)
            run.expect(run.code == 0 and run.ran("DeviceSmoke"), "空语音专项保留真实主输入")
            run.expect(f"script voice-lifecycle {SERIAL} empty" in run.calls, "空语音专项必须调用独立回调场景")
            run.expect(not run.ran("CandidateCanvasDeviceSmoke"), "空语音专项不重复无关绘制套件")
        run = Run(base, "voice-empty-failure", ["--voice-empty"], fail_scripts="voice-lifecycle")
        run.expect(run.code == 1 and len(run.failed_lines()) == 1, "空语音专项失败必须阻止通过")

        run = Run(base, "voice-hold-failure", [], fail_scripts="voice-lifecycle")
        run.expect(run.code == 1 and run.stopped_line() == "", "长按语音专项失败应汇总并继续独立检查")
        run.expect(run.failed_lines() == ["FAILED 长按语音锁定验收失败: MSIME_DEVICE_SMOKE_FAILED: voice-lifecycle phase (AssertionError) fake"], "长按语音专项失败应保留原始失败行")
        run.expect(run.ran_script("clipboard-edit-lifecycle"), "长按语音专项失败不能吞掉后续验收")

        run = Run(base, "gate-nonzero-with-marker", ["--core"], sdk="28", nonzero="DeviceSmoke")
        run.expect(run.code == 1 and "system input path failed" in run.stopped_line(), "主路径即使打印通过标记，命令非零退出也应停下")
        run.expect(not run.ran("FourteenKeyDeviceSmoke:eighteen_key"), "主路径命令失败后不应继续跑")
        run.expect(run.failed_lines() == ["FAILED System input acceptance failed: error: command exited with status 7"], "主路径失败汇总应保留命令退出码")

        nonzero = ["CandidateCanvasDeviceSmoke", "ClipboardSegmentDragDeviceSmoke", "SessionStoreDeviceSmoke", "WubiLookupDeviceSmoke"]
        run = Run(base, "nonzero-with-marker", [], nonzero=" ".join(nonzero))
        run.expect(run.code == 1 and run.stopped_line() == "", "普通检查的命令非零退出应记为失败并继续后续独立检查")
        run.expect("acceptance passed" not in run.stdout, "命令失败时不应打印整套通过说明")
        run.expect(run.ran_script("clipboard-edit-lifecycle"), "命令失败后应跑到最后一项")
        expected_nonzero = [
            f"FAILED {label}: error: command exited with status 7"
            for label in ["Candidate canvas acceptance failed", "Clipboard segment drag acceptance failed", "Session store JNI acceptance failed", "Wubi lookup acceptance failed"]
        ]
        run.expect(run.failed_lines() == expected_nonzero, "包装调用、直接 adb 和先清理再裁决的路径都必须保留退出码")
        for line in expected_nonzero:
            run.expect(f"- `{line[len('FAILED '):]}`" in run.summary, "命令失败应进入 step summary")

        failing = ["CandidateCanvasDeviceSmoke", "EmojiPickerDeviceSmoke", "LetterHintPunctuationDeviceSmoke:english-hold"]
        run = Run(base, "collect", [], fail=" ".join(failing), fail_scripts="clipboard-export")
        run.expect(run.code == 1, "有失败时应以 1 退出")
        run.expect("acceptance passed" not in run.stdout, "有失败时不应打印通过说明")
        run.expect(run.ran("LetterHintPunctuationDeviceSmoke:english-swipe") and run.ran_script("clipboard-edit-lifecycle"), "失败之后互不依赖的检查应继续跑完")
        failed = run.failed_lines()
        expected = [
            "FAILED Candidate canvas acceptance failed: MSIME_DEVICE_SMOKE_FAILED: fake stage of CandidateCanvasDeviceSmoke (AssertionError) Expected synthetic UI state was not observed",
            "FAILED Clipboard export acceptance failed: MSIME_DEVICE_SMOKE_FAILED: clipboard-export phase (AssertionError) fake",
            "FAILED Emoji picker acceptance failed: MSIME_DEVICE_SMOKE_FAILED: fake stage of EmojiPickerDeviceSmoke (AssertionError) Expected synthetic UI state was not observed",
            "FAILED English letter hold acceptance failed: MSIME_DEVICE_SMOKE_FAILED: fake stage of LetterHintPunctuationDeviceSmoke:english-hold (AssertionError) Expected synthetic UI state was not observed",
        ]
        run.expect(failed == expected, f"汇总应按发生顺序列出每项失败及其第一行信息，实际为 {failed}")
        run.expect(run.stopped_line() == "", "独立失败不应让整套停下")
        for line in expected:
            run.expect(f"- `{line[len('FAILED '):]}`" in run.summary, f"step summary 缺少 {line}")
        after = run.calls[run.calls.index("instrument CandidateCanvasDeviceSmoke") + 1:]
        run.expect(f"adb -s {SERIAL} shell am force-stop app.msime.android.test" in after and f"adb -s {SERIAL} shell ime set {IME}" in after, "失败后应收起合成编辑器并重新选中输入法")

        run = Run(base, "spelling-editor-pass", ["--spelling-editor"])
        run.expect(run.code == 0 and run.ran("DeviceSmoke") and run.ran("CompositionRestartDeviceSmoke:spelling-editor-switch"), "拼写编辑专项必须经过主输入和真实开关验收")
        run.expect(not run.ran("CandidateCanvasDeviceSmoke"), "拼写编辑专项不重复无关套件")
        run = Run(base, "spelling-editor-fail", ["--spelling-editor"], fail="CompositionRestartDeviceSmoke:spelling-editor-switch")
        run.expect(run.code == 1 and len(run.failed_lines()) == 1, "拼写编辑失败必须阻止通过")

        run = Run(base, "space-copy-pass", ["--space-copy"])
        run.expect(run.code == 0 and run.ran("DeviceSmoke") and run.ran("TextEditRecentClipboardDeviceSmoke:space-copy-only"), "空格复制专项必须经过主输入并执行复制回归")
        run.expect(not run.ran("CandidateCanvasDeviceSmoke"), "空格复制专项不重复无关套件")
        run = Run(base, "space-copy-fail", ["--space-copy"], fail="TextEditRecentClipboardDeviceSmoke:space-copy-only")
        run.expect(run.code == 1 and len(run.failed_lines()) == 1, "复制专项失败必须阻止通过")

        run = Run(base, "theme-pass", ["--theme"])
        run.expect(run.code == 0 and run.ran("DeviceSmoke") and run.ran("ThemeModeDeviceSmoke"), "主题专项必须包含真实主输入与主题断言")
        run.expect(not run.ran("CandidateCanvasDeviceSmoke") and not run.ran_script("clipboard-export"), "主题专项不重复运行无关长套件")
        run = Run(base, "theme-fail", ["--theme"], fail="ThemeModeDeviceSmoke")
        run.expect(run.code == 1 and len(run.failed_lines()) == 1, "主题专项失败不能被定向入口吞掉")

        run = Run(base, "key-faces-pass", ["--key-faces"])
        run.expect(run.code == 0 and run.ran("DeviceSmoke") and run.ran("NineKeyShuangpinDeviceSmoke:faces_only"), "键面专项必须经过主输入并执行像素回归")
        run.expect(not run.ran("CandidateCanvasDeviceSmoke"), "键面专项不重复执行无关套件")
        run = Run(base, "key-faces-fail", ["--key-faces"], fail="NineKeyShuangpinDeviceSmoke:faces_only")
        run.expect(run.code == 1 and len(run.failed_lines()) == 1, "键面失败必须阻止通过")

        run = Run(base, "clipboard-selection-pass", ["--clipboard-selection"])
        run.expect(run.code == 0 and run.ran("DeviceSmoke") and run.ran("ClipboardSegmentDragDeviceSmoke:selection-only"), "剪贴板多选专项必须包含主输入与真实选择回归")
        run.expect(not run.ran("CandidateCanvasDeviceSmoke") and not run.ran_script("clipboard-export"), "剪贴板多选专项不重复执行无关长套件")
        run = Run(base, "clipboard-selection-fail", ["--clipboard-selection"], fail="ClipboardSegmentDragDeviceSmoke:selection-only")
        run.expect(run.code == 1 and len(run.failed_lines()) == 1, "多选闪烁断言失败必须阻止通过")

        run = Run(base, "gate", [], fail="DeviceSmoke")
        run.expect(run.code == 1 and "system input path failed" in run.stopped_line(), "系统输入主路径失败应当场停下并说明原因")
        run.expect(not run.ran("FourteenKeyDeviceSmoke:eighteen_key"), "主路径失败后不应再跑后面的检查")

        run = Run(base, "crash", [], crash="NumberLayerRestartDeviceSmoke")
        run.expect(run.code == 1 and "crashed" in run.stopped_line(), "instrumentation 崩溃应停下并说明原因")
        run.expect(run.failed_lines() == ["FAILED Number layer restart acceptance failed: INSTRUMENTATION_RESULT: shortMsg=Process crashed."], "崩溃那一项应带着崩溃行进汇总")
        run.expect(not run.ran("CompositionRestartDeviceSmoke"), "崩溃后不应再跑后面的检查")
        run.expect("Stopped: the instrumentation process crashed" in run.summary, "停下的原因也要写进 step summary")

        run = Run(base, "emulator-gone", [], fail="BatchCompositionDeviceSmoke", die_after="BatchCompositionDeviceSmoke")
        run.expect(run.code == 1 and "emulator is gone" in run.stopped_line(), "模拟器不在了应停下并说明原因")
        run.expect(not run.ran("NumberLayerRestartDeviceSmoke"), "模拟器不在后不应再跑后面的检查")

        run = Run(base, "ime-lost", [], fail="BatchCompositionDeviceSmoke", ime_stuck_after="BatchCompositionDeviceSmoke")
        run.expect(run.code == 1 and "could not be selected again" in run.stopped_line(), "失败后选不回输入法应停下并说明原因")
        run.expect(not run.ran("NumberLayerRestartDeviceSmoke"), "选不回输入法后不应再跑后面的检查")

        streak = ["BatchCompositionDeviceSmoke", "NumberLayerRestartDeviceSmoke", "CompositionRestartDeviceSmoke", "ChineseShiftReturnDeviceSmoke", "ClipboardSegmentActionsDeviceSmoke"]
        run = Run(base, "streak", ["--core"], sdk="28", fail=" ".join(streak))
        run.expect(run.code == 1 and "five checks in a row" in run.stopped_line(), "连续五项失败应停下并说明原因")
        run.expect(len(run.failed_lines()) == 5 and not run.ran("ClipboardSegmentActionsDeviceSmoke:phrase-notice"), "第五项失败后不应再跑后面的检查")

        run = Run(base, "core-separated", ["--core"], sdk="28", fail="BatchCompositionDeviceSmoke CompositionRestartDeviceSmoke ClipboardSegmentActionsDeviceSmoke CandidateCanvasDeviceSmoke TextEditRecentClipboardDeviceSmoke:trackpad")
        run.expect(run.code == 1 and run.stopped_line() == "" and len(run.failed_lines()) == 5, "不连续的失败不触发连续失败上限")
        run.expect(run.ran_script("clipboard-edit-lifecycle"), "核心套件失败后仍应跑到剪贴板保存生命周期")

        run = Run(base, "core-pass", ["--core"], sdk="28")
        run.expect(run.code == 0 and run.stdout.rstrip().endswith("Dedicated Android AVD: install, resource setup, core typing and clipboard save lifecycle acceptance passed"), "核心套件全部通过时保持原来的通过说明")
        run.expect(not run.ran("EmojiPickerDeviceSmoke"), "核心套件不跑完整套件的检查")
        run.expect(f"script voice-lifecycle {SERIAL} hold" in run.calls, "最低 API 的核心验收也应调用长按语音锁定专项")

    print("Android device smoke failure collection: passed")


if __name__ == "__main__":
    main()
