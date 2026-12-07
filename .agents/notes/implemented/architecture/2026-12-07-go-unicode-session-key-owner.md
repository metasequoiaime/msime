# Agent Note: Go 接管 Unicode 模式增量按键

Status: implemented

## Problem

Unicode `U` 模式的解析和候选读取已经进入 Go，但真实输入会话在进入模式后的每个十六进制键仍调用 Rust。这样桌面 Go core 只减少了读取调用，没有减少 `U` 模式的按键派发、退格和选择路径。

## Decision

`unicodeSession` 先由 Go 根据 `local_modes.unicode`、`shift_letter_entry`、当前方案和空闲状态判断首个 `Shift+U`。允许时仍把这一键交给底层建立正式 Unicode 状态，便于保留 Engine 的状态契约；关闭或不支持时 Go 直接返回宿主回退，并维护连续大写屏障。底层会话进入 `LocalModeUnicode` 后，Go 接管后续 ASCII 十六进制键和单个 `+` 的编辑。Go 保存编辑串与会话代次，按同一 `unicodequery.Query` 规则更新视图和候选。退格、取消、原始提交和候选选择在 Go 侧生成结果，选择先清理底层模式，再返回 Unicode 字符提交。非目标键、非法字符、过时代次和无效候选继续经过底层会话，便于保留错误收尾和旧 ABI 行为。

焦点变化、偏好重载和任何委托到底层的操作完成后重新读取视图。底层离开 Unicode 模式时，Go owner 同步失活。活跃 Unicode 会话的候选 JSON 与单行候选共用 Go 查询结果，范围请求仍按会话代次返回空列表或单行；输入状态机的初始大写入口、学习统计和宿主实际提交仍由既有会话边界维护。

## Alternatives considered

继续只接管 `Candidate` 可以避免维护按键结果字段，但 `U` 模式的合法十六进制输入仍每次进入 Rust，不能达到减少 native engine 按键 owner 的目标。

在 Go 重写整个本地模式入口可以同时替换状态建立和被拒绝字符收尾，但需要复制全局方案、双拼、五笔和其它本地模式的优先级规则，因此本次只把 Unicode 的入口门禁移到 Go，正式状态建立仍复用底层会话。

重建所有本地模式的完整候选 JSON 可以同时接管更多读取入口，但会复制底层快照代次和字段契约。本次只为 Unicode 的单行候选建立与既有 `Candidate` 相同的最小快照，其他模式继续复用各自的底层快照。

## Consequences

Go 输入会话在 Unicode 模式的入口门禁、合法编辑、退格、取消、原始提交、单候选选择、候选 JSON 和完整视图投影上不再依赖 Rust 的旧决策。Unicode 正式状态的建立、非法收尾和跨模式状态仍由底层会话提供兼容边界。Unicode 模式的代次、预编辑和候选投影由 Go 增量维护，后续若扩展光标移动或候选页，需要继续补充同一 owner 的行为测试。未运行真实动态库、Linux 编辑器或设备验收。
