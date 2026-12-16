# Agent Note: 鸿蒙反馈附带软件更新页的版本号

Status: implemented

## Problem

#11997 的系统「软件更新」页面显示 `7.0.0.115 SP11`，水杉反馈预填显示 `7.0.0.109`。两处读取的是不同的系统字段。[华为设备信息文档](https://developer.huawei.com/consumer/cn/doc/HarmonyOS-references/js-apis-device-info/)区分产品版本 `displayVersion` 与系统构建版本 `osFullName`。[华为手机软件版本问答](https://developer.huawei.com/consumer/cn/doc/harmonyOS-faqs/faq-basics-service-kit-62/)给出了产品版本可能附带的机型与渠道标记。设置桥原先只从 `osFullName` 取值。

## Decision

鸿蒙设置桥填 `HostCapabilities.os_version` 时优先提取 `displayVersion` 的四段软件版本号，然后才回退到原有系统构建版本。机型前缀、括号内构建信息和单独的 SP 标记不进入报告。拒绝过长或含控制字符的字段。账号设备身份照用原有的系统构建版本。共享「关于」页的归属见[共享系统信息笔记](../feature/2026-10-10-shared-about-system-info.md)。

## Alternatives considered

- **继续只读系统构建版本。** 对定位底层接口差异有价值，但用户无法在「软件更新」里核对这个字段。反馈页优先使用用户可见的软件版本，旧设备仍有原来的回退读法。
- **原样传递产品版本字符串。** 格式最完整，但会携带机型前缀和渠道标记，还会重复网页已有的平台标签。反馈只需可与系统页面直接比对的四段版本号。

## Consequences

同一设备的产品版本和系统构建版本有差异时，用户在反馈页看到的软件版本可与「软件更新」对照。诊断仍使用原字段与原存储格式。产品版本格式变化或不可用时仍报告系统构建版本。

## Verification

鸿蒙逻辑测试用合成设备字段覆盖两种版本不同时的优先级、含机型和渠道标记的格式、缺失与非法值回退，以及两种字段都缺失时省略值。报告者的设备尚未复验。
