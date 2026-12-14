# 皮肤包作者指南

本文说明当前仓库里的两种皮肤格式和已有入口。它记录的是现有客户端与服务端契约，不承诺未来版本继续增加字段，也不代表某个平台已经绘制了所有字段。

## 先分清两种皮肤

`skin.toml` 是**候选窗口皮肤**：它描述桌面候选窗口（颜色、几何、装饰图以及可选的工具栏）。它不是触屏键盘皮肤。

Android、iOS 和 HarmonyOS 的触屏键盘皮肤使用 `TouchKeyboardSkinDesign`（颜色、键形、圆角、图案和可选背景照片）。Android「我的皮肤」页可以把这种设计导出为 JSON，也可以从 JSON 导入；Android 社区页提供的是这种触屏键盘皮肤的浏览、获取和使用。触屏键盘 JSON 不能当作 `skin.toml` 使用，AI 生成的触屏键盘设计也不会自动转换为候选窗口皮肤包。

## 候选窗口皮肤包

一个包是一个目录，目录名就是包 ID，目录中必须有 `skin.toml`。清单引用的图片、预览图和其他资源都放在该目录中，并使用包内相对路径；不能通过路径跳出包目录。最小结构如下：

```text
my-skin/
├── skin.toml
└── preview.png
```

一个可直接用于本地加载与公开发布的最小清单如下（本地扫描时 `preview`、`[candidate.*]` 和 `[license]` 可省略；公开社区发布必须提供 `preview` 与 `[license]` 的 `assets`）：

```toml
schema_version = 1 # 或 2
id = "my-skin"     # 必须与目录名相同
name = "我的皮肤"
version = "1.0"
base = "system"
preview = "preview.png"

[supports]
layouts = ["horizontal", "vertical"]
themes = ["light", "dark"]

[candidate_window]
min_width_dip = 0

[candidate.light]
surface = "#FFFFFF"
text = "#202124"
number = "#5F6368"
accent = "#1A73E8"

[candidate.dark]
surface = "#202124"
text = "#FFFFFF"
number = "#BDC1C6"
accent = "#8AB4F8"

[license]
assets = "CC-BY-4.0"
```

`schema_version = 1` 是静态格式。版本 2 另外允许受限的 `[animation]`、装饰图待机动效和 APNG；`base = "canvas"` 以及九宫格面板、自由挂件和 insets 也必须使用版本 2。动画只接受仓库解析器列出的固定预设，不接受任意 CSS 或脚本。

`base` 可以是 `system`、内置主题（`shuishan`、`light`、`paper`、`night`、`ink`）、Windows 内置外观（`fluent`、`wechat`、`wechat_scroll`、`graphite`、`willow_green`、`autumn_osmanthus`、`microsoft`），或版本 2 的 `canvas`。清单里的颜色、尺寸、布局和资源路径都由共享解析器校验；不能读取或越界的包不会被列出。完整字段及各宿主的绘制差异以 [`crates/client-services/src/skin/catalog.rs`](../crates/client-services/src/skin/catalog.rs) 和 [`docs/windows-parity.md`](windows-parity.md) 为准。

作者应使用 PNG 或 JPEG 作为 `preview`。候选窗口的图片资源还可以是 APNG、GIF 或 WebP，但并非每个宿主都会播放动画或绘制 canvas 专属贴图；清单被接受不等于每个平台都画出每个扩展字段。

## 本地导入与发布

Windows、macOS 和 Linux 桌面设置页的「主题 → 外部皮肤」提供**「打开目录」**和**「刷新皮肤」**，将包含 `skin.toml` 的皮肤文件夹复制到设置页显示的皮肤目录后刷新（或回到窗口自动重扫）即可加载。皮肤目录位于应用沙箱内的宿主（iOS 与 HarmonyOS 2in1）在「外部皮肤」中提供**「导入皮肤」**按钮，支持选择包含 `skin.toml` 的**皮肤文件夹**导入；目录扫描和导入共用同一套校验，重名目录会整包替换已有包。全平台当前都没有把 ZIP 直接作为 `skin.toml` 候选窗口皮肤导入的入口，需要先解压成目录。

桌面设置页的候选窗口皮肤社区可以浏览、获取、评分、举报和发布。发布对话框会在上传前再次检查包：预览图必须是 PNG/JPEG 且不超过 256 KiB；最多 37 个图片文件，每张不超过 1 MiB，图片合计不超过 2 MiB，每边不超过 2048 像素，解码后的像素总量不超过 8,000,000，动画最多 120 帧；公开包必须在 `[license]` 中声明素材授权 `assets`。扩展资源（例如 canvas、动画或图片工具栏）需要服务端明确声明支持；遇到未声明对应能力的服务端时，客户端会在上传前拒绝，避免旧服务端静默忽略字段。

MCP 的 `create_candidate_skin` 使用同一套本地校验，可以从 `skin.toml` 和图片文件安装候选窗口皮肤；`publish_candidate_skin` 使用设置应用当前登录的账号发布到候选窗口皮肤社区。发布前须确认公开范围和图片再分发权。MCP 生成的候选窗口皮肤本身就是 `skin.toml` 包，作者可以从已安装目录取回清单和图片后手工复用；这条路径不适用于 Android 的触屏键盘 JSON。

## Android 的当前边界

Android 输入法运行时可以读取已存在的候选皮肤目录，但 Android 0.9.0 的原生设置页没有 `skin.toml` 候选窗口皮肤的文件夹/ZIP 导入入口，也没有候选窗口皮肤社区的发布入口。Android 社区页的「皮肤」指触屏键盘皮肤，下载后保存为本机键盘皮肤设计；不能把它当作候选窗口 `skin.toml` 包。

Android 候选窗口 `skin.toml` 的导入方式、社区入口、AI 设计与 `skin.toml` 之间的转换，以及“手机版何时脱离测试版”的发布时间表，均未在本仓库形成已批准的产品契约。需要这些能力或时间表时，请单独提出产品决策；本指南不作承诺。
