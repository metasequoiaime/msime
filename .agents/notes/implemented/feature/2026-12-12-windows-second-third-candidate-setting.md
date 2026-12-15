# Agent Note: Windows 设置暴露二三候选开关

Status: implemented

## Problem

共享偏好与 Windows Server、TIP 已经支持 `second_third_candidate`，但 Windows 的现代 WinUI 设置页和 Win7 设置页没有入口。用户只能依赖其他平台或外部修改偏好，Windows 0.7.0 因而看起来没有二三候选功能。

## Decision

Windows 两套原生设置都在「输入 → 选词与翻页」提供「二三候选」开关。控件直接读写已有的 `second_third_candidate.enabled`，缺字段按现有共享默认值关闭，开启后沿用共享契约中的 `;` 选第二个候选、`'` 选第三个候选。改动通过现有设置保存链路刷新输入法，不复制按键判断，也不改变 `second_third_candidate.keys` 或任何出厂默认值。

## Alternatives considered

- 只在共享 React 设置页保留入口。它不能解决 Windows 原生设置是 Windows 产品正式入口的问题，也会让现代 Windows 与 Win7 继续缺少能力可达性。
- 在 Windows 设置页重新实现按键路由。共享 Rust、Windows Server 和 TIP 已有完整契约，重复实现会让设置宿主承担输入算法并造成漂移，因此不采用。
- 把开关默认改为开启。issue 只要求能力可达，翻转默认值会改变现有用户的按键手感，没有单独授权，因此不采用。

## Consequences

Windows 用户可以从两套正式原生设置入口启用已有的二三候选能力，设置保存后沿用现有跨进程偏好同步。默认关闭保持不变，`keys` 字段和引擎行为边界不变。验证覆盖设置控件读写和既有 Windows 输入路由回归，真实 Windows 输入框验收仍需在目标系统上完成。
