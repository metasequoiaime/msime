# Windows 原生界面安装布局

现代 Windows 安装 `msime-client-settings.exe` 和 `msime-client-panels.exe`，分别承载 WinUI 3 设置和独立面板。Win7 安装对应的 `-win7.exe`。候选、悬浮工具栏和托盘由 Server 绘制。`ShellSurfaces.h` 使用同一套路由选择两个产品各自的可执行文件。

完整包和轻量包均更新原生程序。暂存跳过旧构建目录中的 WebView2 加载器与 `MSIME.exe`，升级只清理当前产品 Server 目录里的旧文件。用户目录中的旧账户和模型路径继续用于迁移与可选卸载清理。

`tests/package-files.ps1` 核对现代、ARM64 和 Win7 暂存内容，`tests/tauri-layout.ps1` 核对 Inno 文件规则。原生窗口由平台测试覆盖。
