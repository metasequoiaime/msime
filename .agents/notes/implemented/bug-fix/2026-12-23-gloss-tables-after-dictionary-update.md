# Agent Note: 词库在线更新后仍从安装包旁边找音标和释义表

Status: implemented

## Problem

#12552：Windows 0.8.0 上打开「显示读音」后英文释义没有音标，只用词典释义时也没有；很多字词没有释义。

英文音标、外语读音、单字释义和单词释义四种表不属于词库发布，安装包把它们放在 `resources` 的兄弟目录里，查询时按「资源目录的上一级」去找。词库在线更新后，会话的资源目录换成状态目录下的 `dictionary-updates/generations/<代次>/`，那里只有词库文件，四种表全都找不到。缺表是正常情况，不报错，所以界面上只是没有读音，单字和长尾词没有英文释义，整句没有逐词拆解。

自动更新词库默认打开。0.8.0 随包的是 `dict-v2.1.2`，发布时线上已有更新的版本，联网的安装几乎都会走到这一步。非英文离线释义（`offline_glosses_file`）、音效、插件和辅助码表早已处理过同样的情况，这四种表漏掉了。

## Decision

新增 `bundle_companions::find`，四种表都经它查找：先找活动资源旁的；活动资源在 `dictionary-updates/` 下时，再找更新记录 `installed.json` 里安装包资源旁的；最后才是宿主给的补充目录。

- 状态目录从资源路径推出，不改 C ABI，各宿主不用改。
- 用 `recorded_bundled_directories` 取位置，不按词库锁校验：这里只要知道安装在哪里，换锁后还开着的旧会话也能找到。

## Alternatives considered

- **宿主把安装目录作为 `supplementary_resources` 传进来**：每个桌面宿主都要改，逐词拆解的入口还没有这个参数。
- **下载代次时把表复制过去**：每一代多占几十 MB，已经更新过的用户也要等下一次更新才恢复。

## Consequences

- 活动资源旁没有表、又在下载代次里时，每次查找多读一次 `installed.json`。
- 安装目录换了位置、记录失效时仍找不到，和辅助码表的情况相同；iOS 与 Android 用的是补充目录，不受影响。

## Verification

- `bundle_companions` 的单测覆盖有无更新记录、补充目录的先后和安装目录消失。
- `pronunciation_request_reads_the_installed_tables_after_a_dictionary_update` 从 C 入口查英文和法文读音。
- 没有在 Windows 实机上验收。
