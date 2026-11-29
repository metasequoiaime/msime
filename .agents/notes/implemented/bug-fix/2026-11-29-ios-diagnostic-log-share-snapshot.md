# Agent Note: iOS 诊断日志分享改为快照加 sheet 承载的分享面板

Status: implemented

## Problem

#11852 报告 iPadOS 17.0（iPad Air 5）上，「开发者选项 › 查看日志」（`DiagnosticLogSettingsView`）里的「分享日志」点了没有反应，页面像卡住一样。这个按钮原来是 `Form` 行里的 `ShareLink(item: file)`，`file` 是 App Group 里的 `MSIME/diagnostic.log` 本身，有两处与同一应用里能用的「导出诊断包」不同：

- 分享面板拿到的是活文件。键盘进程在开着日志时每个事件都往它末尾追加，超过 1 MiB 时 `DiagnosticLog.write` 会把它改名成 `.1` 再新建一份；分享目标异步读取时，读到的内容会变，路径也可能已经指向另一份文件。
- 弹出方式交给 SwiftUI：iPad 上 `ShareLink` 以 popover 呈现，锚点是 `Form` 里的那一行，App 没法控制。

同一个 App 的「导出诊断包」（`DeveloperOptionsView`）先把文件写进私有临时目录，再在 `.sheet` 里放 `UIActivityViewController`，没有收到同类报告。

## Decision

- `DiagnosticLog.snapshot(from:into:)` 在点按时把日志复制成 `<临时目录>/diagnostic-log-<UUID>/diagnostic.log`，目录 0700、文件 0600，返回这份副本。读取走 `readTail`，符号链接和硬链接一样拒绝；最多取末尾 `snapshotLimit`（2 MiB，`write` 超过 1 MiB 就轮换，活文件到不了这个量）。日志为空或读取失败时抛错，`root` 下不留目录。
- 「分享日志」是普通 `Button`，外观与原来的 `ShareLink` 相同（同一个 `Label`）。点按后取快照，成功就把它放进 `sharing`，由 `.sheet(item:)` 弹出 `DiagnosticShareSheet`；失败时重读页面并提示「读取日志失败，请重试」。sheet 关闭时删掉快照所在目录，与诊断包相同；sheet 设 `[.medium, .large]`，与 [iOS 弹窗贴合内容](../feature/2026-10-21-ios-sheets-fit-content.md)里两个系统分享面板的做法一致。
- 原来 `DeveloperOptionsView.swift` 里私有的 `DiagnosticBundleFile` / `DiagnosticBundleShareView` 改名为 `DiagnosticShareFile` / `DiagnosticShareSheet` 并放开为模块内可见，两页共用。分享面板是 sheet 的内容、不是另行 present 的控制器，iPad 上不走 popover，不需要锚点。

## Alternatives considered

- **保留 `ShareLink`，只把 `item` 换成快照 URL** — 改动最小，iPhone 上的呈现也不变。但 `ShareLink` 要在页面渲染时就拿到 URL，快照只能在每次 `reload` 时预先生成，键盘之后追加的事件就分享不到，还要管理一份随页面刷新反复重建的临时文件；而且 iPad 上的 popover 锚点仍由 `Form` 行决定，报告里卡住的那条路径原样保留。
- **`ShareLink` 用 `DataRepresentation` 传字节** — 快照不落盘，免去清理。但 [统计 CSV 分享快照](2026-10-29-ios-statistics-export-snapshot.md)已经记过：部分分享目标只接受文件表示，只给数据会少掉目标；呈现方式的问题也没有解决。
- **在 `.sheet` 之外用 `UIActivityViewController` 自行 present 并设 `popoverPresentationController.sourceView`** — 保留 iPad 上贴着按钮的 popover 外观。但要从 SwiftUI 里拿到那一行对应的 `UIView` 才能当锚点，`Form` 行没有现成的入口，得另写一层桥接；诊断包已经在 sheet 里用了同一个面板，两页一致更好维护。

## Consequences

- **收益**：分享目标读到的是点按那一刻的日志，键盘继续写或轮换都不影响；两页走同一条已在用的分享路径，iPad 上不依赖 `Form` 行作锚点。
- **代价与已知上限**：iPad 上分享面板从 popover 变成居中的 sheet。每次分享多一份最多 2 MiB 的临时副本，sheet 关闭时删除；分享扩展若在 sheet 关闭后仍要读文件会读不到，这与诊断包现在的行为相同，出现这类报告时两处一起改。报告者的 iPadOS 17.0 环境没有复现手段（编译机上最老的模拟器运行时是 iOS 26.5），`ShareLink` 在 17.0 上卡住的具体机制没有确认；修复后仍卡住，就要在 17.x 真机上抓主线程堆栈，不能再归到这两处。

## Verification

`platforms/ios/KeyboardTests/settings/DiagnosticLogTests.swift` 的 `testSnapshotIsAPrivateCopyTheKeyboardCannotChange` 先写两条事件取两份快照，再追加事件、把活文件撑过 1 MiB 触发轮换，断言两份快照仍逐字节等于取快照时的内容、各在独立目录、权限 0700/0600；`testSnapshotRefusesWhatThePageWouldNotShow` 断言日志缺失、为空或是硬链接时抛错，且临时根下不留目录。

在 iPad Air（第 5 代）的 iOS 26.5 模拟器上，用一条临时 UI 探针（没有提交，往 App Group 写入合成日志后点「分享日志」）对比过修复前后：修复前的 `ShareLink` 以 popover 弹出分享面板，修复后以 sheet 弹出，面板里都有「拷贝」，文件都是 12 KB 的 `diagnostic`。也就是说报告的卡住在 26.5 上不复现，这两次只证明新路径在 iPad 上能用、没有退化，不证明 17.0 上的问题已经消失。探针没有提交成回归测试：UI 测试进程写不进 App 的 App Group，日志为空时按钮不显示，只能靠测试外的 `simctl` 预先写入。
