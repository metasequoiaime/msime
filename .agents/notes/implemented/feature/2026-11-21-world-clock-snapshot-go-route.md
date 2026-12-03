# Agent Note: 世界时钟快照迁到 Go

Status: implemented

## Problem

`world_clock` 的目录和城市存储已经由 Go 处理，但 `snapshot` 操作仍把请求交给 Rust。这样设置应用在展示时钟卡片时仍需要 Rust dispatcher，Go 核心无法独立完成这条离线路径。

## Decision

Go 端解析并校验 `snapshot` 的完整请求字段，使用内嵌的时区数据库生成系统和已选城市的时钟卡片。日出日落计算按现有 `sunrise` crate 的太阳位置公式移植，并在日期变更线两侧尝试前后一天，只接受转换后落在目标当地日期的事件。卡片字段、中文格式、UTC 偏移、太阳事件和错误码保持现有 wire 形状。该入口不再调用 Rust fallback。

## Alternatives considered

- 继续让快照操作调用 Rust。改动最小，但 `world_clock` 仍无法在没有 Rust 的 Go 核心中工作，因此没有采用。
- 只使用宿主系统的时区数据库和现成天文库。系统时区数据可能随环境变化，且新增库会改变依赖集合，因此采用 Go 的内嵌时区数据和现有公式移植。

## Consequences

`world_clock` 的目录、存储和快照操作都能由 Go 完成，缺少 Rust fallback 时仍可生成城市卡片。Go 使用内嵌 IANA 时区数据，未来更新 Rust 的时区数据库版本时需要同步检查快照的夏令时结果。资源包、输入引擎和其他仍在 Rust fallback 的业务不受本次改动影响。


## 移动端路由扩展

本切片把 `world_clock` 默认 Go 路由扩展到 iOS 与 HarmonyOS，继续复用内嵌时区表、快照算法、目录锁和私有存储边界，显式 Rust 回退保持不变。移动交叉目标和真机验收未在本机启动。
