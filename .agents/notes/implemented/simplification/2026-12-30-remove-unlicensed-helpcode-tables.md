# Agent Note: 移除首右 plus 和加加两张内置辅助码表

Status: implemented

## Problem

随包的两张辅助码表没有打包分发的依据：

- 首右 plus（`shouyouplus`）：随包的 8070 字与方案作者仓库 [shoudaoshuangpin/shoudaoshouyouplus](https://github.com/shoudaoshuangpin/shoudaoshouyouplus) 的内容逐字相同，该仓库的 `LICENSE` 写明未经书面许可不得再分发、不得打包发布到其它软件、不得修改。
- 加加（`jiajia`）：原来源说明记着一部分条目直接取自商业软件拼音加加安装包里的数据表。

拼音加加的双拼键位（`ShuangpinProfile::Jiajia`）和首右双拼键位不是码表，不在这次范围里。

## Decision

两张表连同只描述它们的来源声明、打包清单条目、设置选项和测试一起删除。

已经存了这两个名字的用户：

- `HelpcodeSchema` 保留这两个取值，偏好文档照常读写，存的值原样保留（包括 macOS 按下标同步的云端设置，下标位置不变）。
- host-api 在当前方案没有选辅助码表包时把它当作辅助码关闭；选了导入的码表时辅助码照常可用。
- 引擎仍接受这两个名字（`assets::RETIRED_HELPCODE_SCHEMAS`），读到空表，不读资源目录里升级后残留的旧文件。
- 网页引擎的 SDK 收到这两个名字时按没选辅助码处理。

## Alternatives considered

- **像未知方案一样在反序列化时拒绝**：最省代码，也和辅助码方案现有的严格读法一致；但整份偏好会读不出来，用户的其他设置跟着丢。否定。
- **读入时改写成某个现存方案**：用户界面上永远有一个可用的选项；但那是替用户换了一套编码，打出来的结果会变，原来的选择也丢了。否定。
- **引擎自己把辅助码开关关掉**：C ABI 的使用方也能直接得到同样行为；但导入码表、实时换表和换方案都要跟着恢复开关，而产品里判断「是否当作没选」所需的插件选择只在 host-api。否定。

## Consequences

- 选过这两套方案的用户升级后没有辅助码，需要换一套内置方案或导入自己的码表。
- 直接使用 `msime-engine` 或 C ABI 的调用方传这两个名字时拿到空表，与码表文件缺失时的行为相同。
- [加加表同步到大字符集](../feature/2026-11-13-jiajia-full-charset.md) 的决定被本篇取代；[五笔 86 辅助码](../feature/2026-10-09-wubi86-helpcode.md) 和 [辅助码公共偏好](2026-10-16-helpcode-preferences.md) 里「七套方案」的数字现在是五套，决定不变。
