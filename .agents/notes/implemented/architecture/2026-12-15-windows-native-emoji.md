# Agent Note: 现代 Windows 使用原生表情和本地剪贴板面板

Status: implemented

## Problem

现代 Windows 的表情入口仍加载共享 WebView2。Win7 原生目录已有表情、颜文字、符号和插件，但本地剪贴板入口另起进程会记录表情窗口为编辑器，也缺少共享面板已提供的搜索、开启和清空操作。

## Decision

托盘和悬浮工具栏的 `emoji` 及独立 `clipboard` 请求使用 `msime-client-panels.exe`。表情沿用 [Win7 原生目录与 DirectWrite 排版](../feature/2026-10-24-windows7-emoji-panel.md)，现代窗口重复打开复用进程，双击和回车按本次选择复制或输入。Windows 表情字形使用系统的 Segoe UI Emoji，目录说明沿用正文排版。系统表情入口继续由 Server 提供。面板复用已有本地最近记录，保留和共享面板相同的表情与颜文字共用分组、符号独立分组。

现代原生表情在同一进程打开本地历史窗口，沿用打开表情时捕获的编辑器。历史窗口读取同一份偏好和历史文件，保留搜索、刷新、开启、复制、删除、清空与实际粘贴。清空弹出系统确认。粘贴使用共享的有界文本和剪贴板序号核验，剪贴板关闭后读取最终序号，发送前同时核对所有者和序号。只在原编辑器重新成为前台后发送 Ctrl+V。跨线程激活异步完成，面板等原窗口处理激活后再核对前台。超时或切到第三个窗口时拒绝发送。见 [SetForegroundWindow 的异步语义](https://devblogs.microsoft.com/oldnewthing/20161118-00/?p=94745)。Win7 的历史入口保留已有发送方式。

## Alternatives considered

- 切换启动路径并原样使用 Win7 的独立历史进程。复用代码最多，但进程启动时前台通常是表情窗口，所选记录无法粘贴到用户原来的编辑器。两窗共享目标后可保留原有操作。
- 所有历史都使用 Unicode `SendInput`。不必写剪贴板，但多行及各类编辑器处理输入事件的方式与 Ctrl+V 不同。复用既有 Windows 粘贴机制同时保留原文。

## Consequences

旧 WebView2 的最近记录在独立浏览器配置中，首次打开原生窗口从已有原生记录或空历史开始。共享页面的贴纸、GIF 没有数据来源，原生窗口只列可用目录。真实 Windows 的彩色组合字形仍由系统字体与 DirectWrite 提供。旧宿主的打包与升级清理见 [Windows 原生安装包](2026-12-15-windows-without-webview2.md)。
