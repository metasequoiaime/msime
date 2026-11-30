# G5 RustHost 表录制

`plugin_tables.json` 由 `crates/host-api/tests/record_tables_fixture.rs` 经真实 `msime_client_*` 接口生成，不能手工改写预期。会话先创建再安装合成指令表、名单、短语表和辅助码包，focus 经 RustHost 原有刷新路径替换四张表。录制包含完整偏好，Linux 重放也使用录制的同一份偏好；只把进程内 `session`/`session_id` 归一化为零，代次和所有业务字段逐字段比较。

每个完整触发词 `/sig`、`@hc`、`Kdh` 和 `nihao` 都逐键实际调用并核对成功，再记录批末完整视图；裸 `/` 会显示内建日期和时间，不能把随墙钟变化的候选写成静态 G5 预期。对照不清除或替换时间字段，也不放宽候选或业务字段比较。

合成测试显式启用辅助码注释，以断言码表里的 `你=ab`、`好=cd` 分别产生 `(AB)` 和 `(AC)`；这是该测试的可见性前置条件，不改变产品默认。指令表、名单和短语表也各自断言合成候选存在。

在自己的 Studio 镜像中用真实工具链执行以下命令，再取回小型 JSON 文件；正常运行不设置输出变量，会严格比较提交的录制：

```sh
MSIME_TABLES_FIXTURE_OUT="$PWD/target/p34-tables-fixtures" cargo test -p msime-host-api --test record_tables_fixture
cargo test -p msime-host-api --test record_tables_fixture
cargo test -p msime-engine-capi --test tables_abi
```

符号集不属于 `refresh_plugin_tables` 的四张 Engine 表；它来自 host-api 的 `plugin_symbol_groups` 与宿主 `local_symbol_catalog`，由目录查询把插件组追加到内置 emoji/symbol 目录。因此 G5 不发明 `symbol_sets` 设置键。
