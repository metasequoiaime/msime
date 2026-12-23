# Agent Note: Android 本地备份与恢复

Status: implemented

## Problem

#5659：换手机、双持或者升级出问题要降级时，用户想把设置、词库和输入记录整份带走，而且全部在本机完成，不经过任何云端。Android 宿主已有的导出都不满足：「导出我的数据」要登录、由服务端生成；词库页只能导出单个词库的文本；云同步要账号。

## Decision

- 「我的 → 我的内容 → 备份与恢复」（`BackupPage`，`PageId.BACKUP`）：「导出备份」在未设保存位置时经系统文件选择器（SAF，不申请存储权限）写一个 zip；用户也可选一次文件夹，此后认证成功直接导出到持久授权的目录。目录授权保存在本机设置 `platform.android.backup_export_tree`，不进账号同步或备份，可随时改回每次选择文件。目录撤权、被删除或不可写时提示重新选择，不自动写到别处。文件名预填 `<应用名>-配置备份-<版本名>-<yyyyMMdd-HHmm>.zip`，让文件列表中一眼可见内容类型（#9965）；「从备份恢复」选一个 zip，先读出说明让用户确认，再恢复。
- 帮助页「遇到问题」提供「更新后仍有旧问题」的处理说明（#8994）：先切换输入法重试，仍有问题时可在备份后尝试重装。说明明确卸载会删除本机数据，须先把备份导出到应用外并确认成功；相邻入口直接打开 `PageId.BACKUP`，由备份页说明包含和排除的内容。此入口只导航，不代用户导出、卸载或恢复。
- 包复用云同步的设置和词库导出与应用，另收录本机内容（`LocalBackup`，格式规则在纯 Java 的 `LocalBackupPolicy`）：
  - `manifest.json`：`format = "msime-android-backup"`、`version = 1`、应用名、版本名、产品版本、导出时间和各部分的条数；
  - `settings.json`：`msime_client_account_settings_export` 导出的设置文档（与云同步上传的同一份，凭据和诊断日志永远不在里面），不含皮肤库；它只有账号服务端收的键，其余共享偏好在下一项；
  - `preferences.json`：全部共享偏好的设置文件，见[备份带全部共享偏好](../bug-fix/2026-12-23-android-backup-all-preferences.md)；
  - `android-local.json`：Android 本地设置文件里显式写过的值（含不随云同步的键盘高度、滑行输入、隐私模式等），但不含语音数据贡献（`platform.android.voice_contribute_audio`）和开发者选项（`platform.android.developer.*`），恢复时即使包里有也跳过（`LocalBackupPolicy.backsUpLocalSetting`）：语音数据贡献是在本机看过说明、点了确认才开的上传授权，开发者选项里有输入日志和 MCP 可访问的日志范围，从备份恢复会绕过确认，在另一台设备上悄悄开始上传语音或记录输入日志；
  - `skins.json`：自定义键盘皮肤的设计参数（`CustomSkinLibrary.exportDesigns`，不含照片）；
  - `phrases.json`：自己添加的常用语（本机预置、没被认领的示例除外）；正文仍是 `phrases` 数组，独立备注在可选的 `notes` 对象中按完整正文索引，旧备份缺少时按空备注恢复。本机已有的正文仍跳过，保留本机说明；格式版本不变，旧客户端恢复新备份时忽略备注，见[常用语备注](./2026-10-23-android-common-phrase-notes.md)；
  - `dictionary.ndjson`：`export_snapshot` 写的个人词库快照，格式与云端词库快照相同；本地备份导出时带 `include_learning`，快照里还有输入记录（学习调权、删除记录、固定位置和选词计数，见[输入记录笔记](./2026-10-09-android-backup-learning-state.md)），manifest 的 `contents.learning` 是它的条数。
- 恢复是合并，不是覆盖。设置、皮肤和常用语写入失败时整次撤销、恢复前先整份校验，见[输入习惯与恢复校验](./2026-10-10-android-backup-habits-and-verified-restore.md)；词库部分仍是失败的部分在结果里点名：设置文档交给 `msime_client_account_settings_apply`，字段表按备份里每个值自己的类型声明（备份是 client-core 自己导出的，所以应用的映射与云同步完全一致），偏好按修订号比较并交换写回，被键盘抢先写了就重来一次；本地设置逐项按 `AndroidLocalSettings.Spec` 校验后写回，不认识的键跳过；皮肤按 id 和更新时间合并；常用语逐条添加，本机已有的跳过；个人词库在本机用户词库还是空的、也没有任何输入记录（新手机、重装）时把整份快照交给词库快照激活队列（`CloudSync.enqueueDictionarySnapshot`，请求来源记为 `local-backup`），原样恢复，与云同步第一次同步而本机没有词时的做法相同；本机已经有词或学过东西，或键盘还没打开过、队列里已有一份快照时合并（输入记录的合并见[输入记录笔记](./2026-10-09-android-backup-learning-state.md)）：词先全部记进命名词库的待发送队列（client-core `DictionaryCollectionsStore::queue_words`，Java 侧 `DictionaryCollectionsStore.queueUnownedWords`，不属于任何集合），再由键盘空闲时的同步和词库页一批批送进个人词库队列。不能直接走个人词库导入队列（`import_personal`）：它同时只收 128 个未完成的请求（`personal.rs` 的 `MAX_ACTIVE_REQUESTS`，是请求数而不是批数），几千个词的备份第 129 个以后全会被拒，而且再恢复一次还是同样的前 128 个。快照激活会整份替换本机的用户数据目录，连同 Engine 的学习状态，所以本机已有内容时不能用它来合并。不合规的词跳过并计数；排到一半失败时已排的词照样写入，再恢复一次不会重复。恢复后标记设置、皮肤和词库待同步，开着云同步时会照常上传。导出失败时保留选择器给的文档：写入前确认目标为空，非空目标拒绝写入；空目标写入中断时可能留下不完整文件，由用户手动删除。具体取舍见[备份目标保护笔记](../bug-fix/2026-10-09-android-backup-destination-safety.md)。
- 格式版本比本应用新时拒绝恢复并提示升级；`format` 不对或没有 manifest 时说明不是备份文件。选中的文件先复制进应用缓存（最多 600 MiB，词库快照最多 512 MiB），只按固定的条目名读，每个条目有自己的大小上限，不按条目名解压到磁盘。
- 为了复用，`CloudSync` 里的设置应用（`applySettings`）、按键反馈（`hostFeedback`）、用户词数（`userWordCount`）、词库快照导出与入队（`exportDictionarySnapshot`、`enqueueDictionarySnapshot`）和导入队列（`queueWords`）从同步会话里提成静态方法，云同步本身的行为不变。
- 快照里快捷短语的种类写作 `quick`，`DictionarySnapshotWords.personalKind`（原来在 `SyncMergePolicy` 里）以前只认 `quick_phrase`/`quickPhrase`，合并时会悄悄丢掉全部快捷短语；现在一并认 `quick`（云同步的「合并」也受益）。
- 恢复常用语时，本机已有的同一段正文若是还没被认领的预置示例，认领成用户的常用语（`CommonPhrasesStore.adoptStarters`），否则云同步会一直跳过它。

## Alternatives considered

- **把上一次文件 URI 当作路径重复写入** — 无需目录授权，但重复导出会覆盖上一份备份，且 SAF 文件授权不代表创建后续文件的权限；因此复用已有的持久文档树授权与空目标保护。Android 11 起不能通过目录选择器授权 Download 根目录，需要用户选可授权的其他目录；未设置时保留逐份文件选择器。

- **直接打包 `files/bootstrap/state` 整个目录，恢复时整份换回去** — 最完整，连学习到的候选位置调整、输入统计都能带走；但键盘进程随时开着词库和偏好文件，整目录替换要和键盘的会话协调（现有的词库快照激活为此专门有一条只在没有会话时执行的队列），还会把账号会话、凭据和诊断日志一并带出本机，跨版本恢复时文件格式也没有任何兼容层。
- **在 client-core 里新写一套备份格式和 FFI** — 格式归共享代码，以后其他平台可以直接用；但需要新的 C ABI、JNI 和各平台的接线，而 Android 已有的同步导出/应用正好覆盖同样的数据，并且已经处理了版本过滤、取值校验和并发写入。其他平台要做本地备份时，再把格式下沉到 client-core。
- **恢复时整份覆盖（删掉本机多出来的常用语和词）** — 恢复后与备份一模一样；但用户在新手机上已经打过的字、加过的词会被悄悄删掉，而合并不会丢任何东西。

## Consequences

- **收益**：不登录也能把设置、皮肤、常用语和个人词库带到另一台设备或降级后的版本；文件名带版本号，降级时容易找到对应的包；所有内容在用户自己选的位置，不经过云端。
- **目录导出**：选过文件夹后每次仍先做系统认证，随后在目录中创建新文档；同名文档由提供方决定命名，已有非空文档不会被覆盖。选择目录和撤销授权不改变备份包格式。目录失效时需用户重新选择，不能在另一台设备复用授权。
- **代价与已知上限**：学习到的候选位置调整和选词计数现在随备份带走（[输入记录笔记](./2026-10-09-android-backup-learning-state.md)），但仍不进云同步；整句联想的上下文、拼写纠错习惯、置顶的候选、输入统计、剪贴板历史、自定义皮肤的照片和社区短语包也不在里面；命名词库和社区词库的词条在用户词库里，随个人词库一起恢复成普通的个人词，但集合本身（名字、启用状态、`DictionaryCollections/`）不恢复：恢复后这些词不能再按词库整组停用，之后重新安装同一个社区词库时它们会被记成用户原有的词，停用词库也不会删掉。这篇落地时 #5659 只算部分解决；输入记录和输入习惯后来分别由[输入记录](./2026-10-09-android-backup-learning-state.md)和[输入习惯与恢复校验](./2026-10-10-android-backup-habits-and-verified-restore.md)补上。整份快照激活在键盘下次没有会话时进行；合并的词先全部写入 `DictionaryCollections/` 的不属于集合待发送队列，再由键盘空闲时分批写进个人词库，几千个词要过一阵才写完。云同步的「合并」也使用这条持久队列，不会因个人词库 128 条未完成请求上限而静默丢掉后续词；上传快照前同时检查个人词库队列和集合待发送队列，两个队列都清空后才导出，避免把尚未应用的词覆盖到云端。导出和恢复跑在设置页共享存储的串行线程上，词库很大时这期间其他设置页的读写会排队。真机上的端到端流程仍需设备验收，本次已通过 Android host 的 JVM 套件和 Rust 集合队列单测。

## Verification

`cargo test -p msime-client-services --lib dictionary::collections::tests --locked`（23 项通过，包含集合与不属于集合的待发送队列计数）；`platforms/android/tests/settings/LocalBackupPolicySmoke.java` 和 `platforms/android/tests/core/SyncMergePolicySmoke.java`（`bash platforms/android/check-host.sh`，240 项 JVM 冒烟及 148 项设备套件编译通过）；API 28 与 API 35 专用模拟器上的 client-core 套件各 826 项通过，安装构建的 APK 后 `DictionaryImportDeviceSmoke` 在两台设备上均通过，验证 74 条导入、忙碌队列保留和重试。`build-apk.sh` 的 Gradle Release 构建及 `pnpm run verify-notes` 通过。完整 `smoke.sh --core` 的前序输入法用例后会留下活动会话，导致词库导入用例的“立即应用”断言失败；强停输入法后该用例独立通过，这是设备测试脚本的既有生命周期缺口，本次未把它混入产品修复。
