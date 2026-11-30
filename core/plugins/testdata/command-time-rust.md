# 命令表时间格式基准

`command-time-rust.json` 来自本仓 `Cargo.lock` 锁定的 `time 0.3.55`，crate SHA-256 为 `cdb87b95ec50ddfa440816d227a17b2ccbdda963a316a727fda0fc4334f7d134`。生成时直接链接已构建的该库，用 `parse_strftime_borrowed(format)` 解析，再对 `PrimitiveDateTime` 调用 `format`；任一步失败都记录 `null`。

两个时刻为 2026-09-30 和 2026-12-30 的 23:59:59，均不带时区，与 Rust 插件校验器相同。输入覆盖 ASCII 32–126 前加 `%`，以及分别加 `_`、`-`、`0` 补齐标记的组合，共 380 项；另有空串、普通 UTF-8 文本、不完整转义、重复标记、宽度、时区修饰和复合格式等 16 项。JSON 保留每一项的完整输入，可逐项重新执行上述两步得到输出。每个时刻有 157 项能够格式化。

`TestCommandTimeMatchesLockedRustFormats` 对照全部 396 项在两个时刻的实际字符串；`TestCommandTableTemplatesMatchRustHostAPI` 则把格式放进插件模板，经真实 Rust Host API 对照成功摘要与拒绝详情。时间格式基准和插件规则分别校验：例如 `%n` 能格式化为换行，但命令表必须拒绝展开出的控制字符。

这份基准只覆盖插件校验器的两个固定时刻，不代表 Engine 的实时日期指令已经迁移，也不包含时区或系统区域设置。
