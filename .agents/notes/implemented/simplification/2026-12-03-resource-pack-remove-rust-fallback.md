# Agent Note: 删除资源包动作的 Rust 回退

Status: implemented

## Problem

资源包的归档收编、删除、校验、普通网络安装和语音/OCR 导入已经由 Go 复用编译期锁与固定成员清单处理，但四个动作仍保留「没有 `ResourcePackVerificationSet` 就调用 Rust」的分支。当前 Go 资源包规格中的每个已知包都已有固定验证集，这条分支不会提供额外能力，却让已知资源包的 owner 仍看起来是双份。

## Decision

资源包服务把 `ResourcePackStatuses` 返回的每个已知包都视为 Go-owned，并由测试保证它有 `ResourcePackVerificationSet`。`resource_pack_adopt`、`resource_pack_verify` 和 `resource_pack_remove` 在已知包上直接使用 Go 实现，未知包在进入存储前返回 `resource_pack_unknown`。`resource_pack_install` 的非 direct 分支只保留当前 Go 已实现的 `voice-runtime` 和 `ocr-module-android`，其余情况返回未知包错误。取消入口仍可把未由 Go 登记的动态任务交给 Rust，显式路由覆盖也继续可用。

## Alternatives considered

- **继续保留动作内部的 Rust 回退。** 可以为未来新增但尚未接入 Go 的规格提供临时路径，但当前编译期清单没有这类已知包，分支会掩盖规格遗漏，因此没有采用。
- **把资源包 ID 的判断复制到每个服务入口。** 这样会让安装、收编、校验和删除各自维护一份包清单，新增锁时容易出现入口间分歧，因此没有采用。
- **删除 Rust 回退但不增加规格不变量测试。** 代码可以更短，但未来加入空验证集时会静默破坏入口，无法证明删除回退仍然安全，因此没有采用。

## Consequences

当前编译期资源包清单的安装、收编、校验和删除不再隐式调用 Rust，未知或尚未表达为 Go 规格的 ID 在 Go 边界稳定返回 `resource_pack_unknown`。以后新增资源包必须同时加入 `resourcePackSpecs`、验证集和对应测试，不能只扩展 Rust 清单。`resource_pack_cancel` 对仍有 Rust 任务登记表的动态资源保持原有取消兼容性。
