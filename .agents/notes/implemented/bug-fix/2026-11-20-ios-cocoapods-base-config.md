# Agent Note: iOS 真机构建继承 CocoaPods 配置

Status: implemented

## Problem

`MSIMEApp` 使用自定义的 `App/NSGoSettings.xcconfig`。CocoaPods 生成 workspace 后无法把 `Pods-MSIMEApp` 的 Debug/Release 配置设为 target 的 base configuration，真机构建因此把 `${PODS_ROOT}` 解析为空，找不到 `Pods-MSIMEApp-resources-*.xcfilelist`，签名构建在资源复制阶段失败。

## Decision

`MSIMEApp` 的 Debug 和 Release 配置分别使用 `App/NSGoSettings.debug.xcconfig` 与 `App/NSGoSettings.release.xcconfig`。这两份文件可选地包含 CocoaPods 对应配置，再包含原有的 NSGo 配置。CocoaPods 目录不存在时，`#include?` 仍允许没有 NSGo 实验产物的普通构建继续生成工程，运行 `pod install` 后真机构建取得正确的 `PODS_ROOT` 和资源文件列表。

## Alternatives considered

- 直接修改生成的 `MSIMEClient.xcodeproj`，把 CocoaPods 配置写进 target 的 base configuration。工程由 XcodeGen 生成，手改会在下次生成时丢失。
- 在单一 `NSGoSettings.xcconfig` 中同时包含 Debug 和 Release 的 CocoaPods 配置。两套配置有不同的编译选项，混用会让配置依赖构建顺序，无法保证 Debug 与 Release 的一致性。

## Consequences

- 真机构建保留 NSGo 可选配置，同时继承 CocoaPods 的 target 配置。
- XcodeGen 工程仍由 `project.yml` 生成，CocoaPods 的临时工程与 Pods 目录不提交。
- 验证需要在 `pod install --deployment` 后分别执行 Debug 或 Release 构建，未安装 CocoaPods 时只获得工程生成验证。
