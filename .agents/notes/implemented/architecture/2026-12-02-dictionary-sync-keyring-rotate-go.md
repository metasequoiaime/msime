# Agent Note: 词库同步密钥环换钥原语迁到 Go

Status: implemented

## Problem

`remove` 和 `reset` 都需要生成新密钥、只给本机写入封装，并通过远端事件让其他设备失去旧密钥。Go 已经拥有设备事件读取和批准封装，但还没有换钥事件的协议实现。

## Decision

Go 生成 32 字节新密钥，按既有 `msime-clipboard-v1-key-id` 规则计算编号，用本机 X25519 公钥生成唯一封装，并追加带 `previous_key_id`、`wraps` 和 `revoke` 的 `rotate` 事件。事件使用当前序号和哈希链，独占创建失败时重新读取 ledger，成功后返回新的密钥串与缓存。

本切片只提供并验证换钥原语，设备操作路由仍等待词库网络轮次能用新密钥重写检查点后再接入，避免换钥成功而词库状态仍引用旧密钥。

## Alternatives considered

- **先接 `remove/reset` 路由，换钥后继续调用旧网络轮次。** 旧轮次从状态文件读取旧 `DataKey`，无法解开新 epoch 的检查点，会造成换钥后同步失败，因此没有采用。
- **只改本机密钥串，不写远端 rotate 事件。** 其他设备仍能使用旧密钥，移除设备的安全语义不成立，因此没有采用。

## Consequences

Go 已具备可复用的换钥事件和密码学实现，后续路由只需在同一锁内更新密钥串和缓存，再调用支持新密钥的同步轮次。当前 `remove/reset` 仍由 Rust 完整处理。
