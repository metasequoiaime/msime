# Agent Note: RPM 安装后刷新 GNOME 图标缓存

Status: implemented

## Problem

Fedora GNOME 安装官网提供的 Linux RPM 后，桌面入口 `msime-linux.desktop` 的 `Icon=msime-linux` 可能在 GNOME 概览中显示为空白占位图。RPM 通过 `DESTDIR` 暂存目录执行 CMake 安装，安装阶段的 `icon-cache.cmake` 因此不会刷新目标系统的 hicolor 缓存；原有 RPM 维护脚本也没有补做这一步。

## Decision

RPM 安装完成和卸载完成后都尝试调用系统提供的 `gtk-update-icon-cache`，没有该命令时再尝试 `gtk4-update-icon-cache`。命令失败或不可用不会让事务失败。CPack 生成的 RPM 维护脚本和发行版 `packaging/rpm/msime.spec` 使用同一行为。直接 `cmake --install` 的现有缓存脚本保持不变，因为它面对的是目标系统而不是 RPM 的暂存目录。

## Alternatives considered

- 只依赖 Fedora 或 GNOME 的发行版触发器。官网发布的 CPack RPM 和发行版规格构建的触发行为并不相同，无法保证用户安装后刷新缓存。
- 把图标改成桌面入口中的绝对路径。这样会绕开主题解析，破坏不同前缀、不同版本包和桌面主题的图标查找契约。
- 让 RPM 维护脚本在找不到刷新工具时失败。最小安装或非 GTK 桌面可能没有该工具，图标缓存不应阻断输入法安装。

## Consequences

安装和卸载 RPM 后，GNOME Shell 能在缓存刷新后重新解析按名字引用的 hicolor 图标，官网 CPack RPM 与 COPR/OBS 规格保持一致。刷新是尽力而为，工具缺失时仍可能需要发行版触发器或用户手动刷新。真实 Fedora 45/GNOME 51.2 安装验收和改前改后截图需要报告者或带 Fedora 环境的维护者补做。
