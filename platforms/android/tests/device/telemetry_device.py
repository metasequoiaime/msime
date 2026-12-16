"""在设备侧遥测验收修改状态前，确认连接的是仓库专用 AVD。"""

TELEMETRY_AVDS = {
    "emulator-5566": ("msime-client-test-api28", "28"),
    "emulator-5580": ("msime-client-test", "35"),
    "emulator-5584": ("msime-client-test-api37", "37"),
}


def require_telemetry_avd(serial, run, *, system_exit=False):
    """同时校验 adb 序列号、AVD 名和 SDK。系统退出验收需要 API 30 或更新。"""
    expected = TELEMETRY_AVDS.get(serial)
    if expected is None or (system_exit and int(expected[1]) < 30):
        raise RuntimeError("requires a dedicated telemetry test AVD for this suite")
    name, sdk = expected
    names = run("emu", "avd", "name").splitlines()
    if names[:1] != [name]:
        raise RuntimeError("requires repository-owned AVD " + name)
    if run("shell", "getprop ro.build.version.sdk") != sdk:
        raise RuntimeError("requires SDK " + sdk + " for " + serial)
