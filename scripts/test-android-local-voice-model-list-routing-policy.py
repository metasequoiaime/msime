#!/usr/bin/env python3
"""检查 Android 本地语音模型列表的真实入口只走 Go Core。"""
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
SOURCE = ROOT / "platforms/android/java/app/msime/android/core/LocalVoiceModels.java"
source = SOURCE.read_text()
errors = []
if "public static List<Model> list(Context context)" not in source:
    errors.append("本地语音模型列表必须保留带 Context 的入口")
if "CoreClientCalls.voiceLocalModels(context" not in source:
    errors.append("带 Context 的列表入口必须调用 Go Core")
if "list(File files)" in source:
    errors.append("本地语音模型列表不应保留无 Context 文件入口")
if "NativeClient.voiceLocalModels" in source:
    errors.append("本地语音模型列表不应调用 JNI Rust")
if errors:
    raise SystemExit("\n".join(errors))
print("Android 本地语音模型列表路由检查通过")
