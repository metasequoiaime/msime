# Agent Note: Android 按键布局迁移切到 Go 路由

Status: implemented

## Problem

Android 旧版本保存的底行样式、数字行、九键侧边符号表和九键滑动方向需要在共享偏好锁内按修订号迁入新字段。`core/prefs.PreferencesStore.MigrateAndroidKeyLayout` 已经复刻了 Rust 的原始字段判断和 CAS 写入，但 dispatcher 仍把 `migrate_android_key_layout` 交给 Rust。

## Decision

Android 默认由 Go 处理 `migrate_android_key_layout`。handler 对请求执行 64 KiB 总长度、必需字段、未知字段和绝对目录校验，把不认识的旧滑动值按关闭处理，再调用现有 `PreferencesStore.MigrateAndroidKeyLayout`。响应通过 `prefsValue` 保持 Rust `serde_json::to_value` 的字段顺序。Android 之外继续使用 Rust，`MSIME_CORE_ROUTE=migrate_android_key_layout=rust` 保留逐方法回退。

## Alternatives considered

继续让 Rust dispatcher 处理可以复用现有 C ABI，但会让已经完成 Go 偏好迁移规则的 Android 设置入口保留第二个业务 owner，因此不采用。把迁移规则重新写在 handler 里会复制锁内原始字段判断和未知字段保留逻辑，容易与 `core/prefs` 漂移，因此不采用。

## Consequences

Android 设置应用经 Go router 进入共享偏好 store，修订号冲突、未知旧值和重复迁移继续沿 `core/prefs` 的既有规则处理。测试使用临时合成偏好目录和合成符号，不读取真实用户设置。Android 设备上的完整设置页回归仍需随宿主打包验证，本切片没有改变页面布局绘制代码。

## Verification

svc 测试覆盖真实偏好写入、底行和数字行迁移、九键滑动值、重复迁移、CAS 冲突和非法请求；Android router 入口测试覆盖默认 Go 与显式 Rust 回退。提交前运行 Go race、vet、Android 目标编译、路由生成、`git diff --check` 和 `pnpm run verify-notes`。
