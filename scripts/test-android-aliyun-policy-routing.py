#!/usr/bin/env python3
"""检查 Android 阿里云策略的真实 Context 路径不回退 JNI Rust。"""
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
SOURCE = ROOT / "platforms/android/java/app/msime/android/candidate/AliyunTranslationPolicy.java"
source = SOURCE.read_text()
errors = []
if "CoreClientCalls.aliyunTranslation(context" not in source:
    errors.append("带 Context 的阿里云策略必须调用 Go Core")
if "Core 不可用时返回空结果" not in source:
    errors.append("必须记录 Core 不可用时的空结果语义")
context_start = source.index("public static JSONObject call(Context context")
context_end = source.index("    public static JSONObject catalog()", context_start)
context_body = source[context_start:context_end]
if context_body.split("if (context == null) return call(request);", 1)[-1].count("return call(request);"):
    errors.append("带 Context 的阿里云策略不应回退到无 Context JNI 入口")
if "NativeClient.aliyunTranslation" not in source:
    errors.append("无 Context 兼容入口仍需保留底层合同")
if errors:
    raise SystemExit("\n".join(errors))
print("Android 阿里云策略路由检查通过")
