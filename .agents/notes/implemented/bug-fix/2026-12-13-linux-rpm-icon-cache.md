# Agent Note: 修复 GNOME 下 Linux 应用图标识别并刷新 RPM 图标缓存

Status: implemented

## Problem

Fedora 45 / GNOME Shell 51.2 安装官网提供的 Linux RPM 后，应用网格里的 `MSIME` 图标完全空白，而 Dock（Dash）里的运行图标却正常显示，重启系统后问题依旧（#12343）。排查确认存在两层原因：

1. **可缩放 SVG 被内容嗅探误判为 `text/html`（主要根因）**：`platforms/linux/data/icons/hicolor/scalable/apps/msime-linux.svg` 文件开头是一段 487 字节的中文 XML 注释 `<!-- ... -->`，把 `<svg` 推到了 487 字节处，超出了 `shared-mime-info` 为 `image/svg+xml` 设定的 `0:256` 魔数窗口；同时开头的 `<!--` 命中了 `text/html` 的魔数规则。在 Linux 的 `libgio` + `shared-mime-info` 下调用 `g_content_type_guess(None, data)` 会返回 `text/html`（`unsure = 0`）。Fedora 43+ / GNOME Shell 使用的 `glycin` 图像加载器在 `guess_mime_type` 中先做无文件名的内容嗅探，且仅在 `unsure` 或类型为 `application/xml` / `image/tiff` / `application/gzip` 时回退文件名扩展名，因此拒绝把 `msime-linux.svg` 交给 `glycin-svg` 解码。Dock 请求 48px/64px 尺寸时命中精确的 `48x48`/`64x64` PNG，所以正常显示；应用网格请求 96px 尺寸时 `hicolor` 中没有 `96x96` PNG，图标主题回落到 `scalable/apps/msime-linux.svg`，解码失败导致应用网格空白。
2. **RPM 安装脚本未主动刷新图标缓存**：RPM 通过 `DESTDIR` 暂存目录执行 CMake 安装，安装阶段的 `icon-cache.cmake` 不会刷新目标系统的 hicolor 缓存；原有 RPM 维护脚本没有兜底刷新，在未启用发行版 filetrigger 的 RPM 环境里会留存过期缓存。

## Decision

1. 把 `platforms/linux/data/icons/hicolor/scalable/apps/msime-linux.svg` 中的注释移到 `<svg ...>` 根标签内部，使文件从字节偏移 0 即以 `<svg` 开头；保持图形几何和外观不变，使无文件名内容嗅探直接返回 `image/svg+xml`。
2. RPM 安装完成和卸载完成后都尝试调用系统提供的 `gtk-update-icon-cache`，没有该命令时再尝试 `gtk4-update-icon-cache`。命令失败或不可用不会让事务失败。CPack 生成的 RPM 安装脚本在复用 Debian 维护逻辑前刷新，因为后者在 `systemctl` 或 `loginctl` 不可用时提前退出，正常结束也调用 `exit`。发行版 `packaging/rpm/msime.spec` 通过子进程运行 Debian 维护脚本，子进程返回后再刷新。直接 `cmake --install` 的现有缓存脚本面对目标系统，保留原有路径。

## Alternatives considered

- 只添加 `96x96` PNG 来绕开可缩放 SVG。高分屏（192px）或小数缩放（144px）下 GNOME 仍会选中 `scalable/apps/msime-linux.svg`，无法从根本上修复 MIME 嗅探失败。
- 只刷新 RPM 的 `gtk-update-icon-cache` 而不改 SVG。Fedora 的 `hicolor-icon-theme` 已有 `%transfiletriggerin`，且用户重启后问题依旧，说明单靠刷新缓存无法解决 Fedora 45 / GNOME Shell 51.2 上 `glycin` 拒绝加载 `msime-linux.svg` 的问题。
- 把图标改成桌面入口中的绝对路径。这样会绕开主题解析，破坏不同前缀、不同版本包和桌面主题的图标查找契约。
- 让 RPM 维护脚本在找不到刷新工具时失败。最小安装或非 GTK 桌面可能没有该工具，图标缓存不应阻断输入法安装。

## Consequences

`msime-linux.svg` 在 `shared-mime-info` 和 `glycin` 下都能按内容识别为 `image/svg+xml`，GNOME 应用网格和任意缩放比例下的桌面图标都能正常渲染；同时 RPM 安装与卸载在缺少发行版 filetrigger 的环境里也会尽力刷新 hicolor 缓存，官网 CPack RPM 与 COPR/OBS 规格保持一致。真实 Fedora 45 / GNOME Shell 51.2 桌面确认待合并后由报告者复验。

## Verification

`scripts/test-linux-rpm-icon-cache.py` 同时覆盖两项回归：
- 校验 `platforms/linux/data/icons/hicolor/scalable/apps/*.svg` 为合法 XML、不以 `<!--` 开头且 `<svg` 位于前 256 字节内；在 Linux 上进一步调用真实 `libgio-2.0.so.0` 的 `g_content_type_guess(None, data)` 断言结果为 `image/svg+xml`（修改前复现返回 `text/html`、`unsure=0`，修改后返回 `image/svg+xml`、`unsure=0`）。
- 通过真实 CMake 打包配置生成 RPM 维护脚本，用替身工具执行全新安装、升级和卸载，覆盖非完整版本的系统图标目录、GTK 4 回退、工具缺失与工具失败。
