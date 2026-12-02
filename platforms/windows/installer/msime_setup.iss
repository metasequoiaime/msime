; Metasequoia IME — Inno Setup script
; 源文件根目录：本脚本所在目录
;
; 编译方法：
;   1. 安装 Inno Setup 6.6 或更高版本：https://jrsoftware.org/isinfo.php
;   2. 运行 .\Compile-Installer.ps1（或用 Inno Setup Compiler 打开本文件并按 Ctrl+F9）
;   输出安装包默认在：Output\
;
; 本地测试打包顺序：
;   1. Prepare-PackageFiles.ps1         收集本版本的安装文件
;   2. Sign-PackageBinaries-Local.ps1   用本机自签名测试证书给包内 EXE/DLL 签名
;   3. 本文件用 Inno Setup 编译
;   4. Sign-Installer-Local.ps1         用同一张本机测试证书给安装包签名
;
; 也可以直接运行 .\test.ps1 走完整测试流程。
; 只改 TSF / Server 时用 .\test-light.ps1：ISCC /DLightPackage=1，
; 打出不含词库的轻量包，安装时也不会删本机已有词库（PrepareToInstall 只在完整包里清空 server 目录）。
; 本仓库不包含任何预置代码签名证书。

#include "editions.iss"
#define MyAppName      MyEditionAppName
#ifndef MyAppVersion
#define MyAppVersion   "0.0.1"
#endif
#define MyAppPublisher "Metasequoia"
#define MyAppExeName   "MetasequoiaImeServer.exe"
#ifdef Windows7Architecture
#if (Windows7Architecture != "x64") && (Windows7Architecture != "x86")
#error Windows7Architecture must be x64 or x86
#endif
#define MySettingsExeName "msime-client-settings-win7.exe"
#define MyWindowsSuffix "_win7_" + Windows7Architecture
#if Windows7Architecture == "x86"
#define Windows7X86
#endif
#else
#define MySettingsExeName "msime-client-settings.exe"
#define MyWindowsSuffix ""
#endif
#define MyWatchdogName "MetasequoiaImeWatchdog.exe"
#define MyWatchdogTaskName MyEditionWatchdogTask
; Global::MetasequoiaIMECLSID in platforms/windows/tsf/Global/Globals.cpp.
#define MyTipKey       "SOFTWARE\Microsoft\CTF\TIP\" + MyEditionClsid
#define MyVersionDirBase "msime_v" + MyAppVersion
; 64 位 TIP 的系统目录副本，见 [Files] 的 TSF 一节。
#define MySystemTipDir "{sys}\IME\" + MyEditionInstallDir
; [Code] 里要看到真正 System32 的 Exec（查、删 MySystemTipDir，按路径停 64 位进程）。Inno 6 在 64 位安装模式下，[Code] 的文件函数和 Exec 都绕开 WOW64 重定向；Inno 7 的 Setup 默认是 32 位进程，Exec 不再绕开，只有 ExecWithNativeSysDir 绕开，用 Exec 会启动 SysWOW64 里的 32 位 cmd 和 PowerShell。CI 的 Win10+ 包用 6.7.1、Win7 包用 6.2.2，本机构建优先用 7（Compile-Installer.ps1）。
#if Ver >= EncodeVer(7, 0, 0)
#define ExecNativeSys "ExecWithNativeSysDir"
#else
#define ExecNativeSys "Exec"
#endif
#ifndef MySourceRoot
#define MySourceRoot   "."
#endif
#ifdef LightPackage
#define MyOutputSuffix "_light"
#else
#define MyOutputSuffix ""
#endif
; Prepare-PackageFiles.ps1 暂存了原生 ARM64 的 Server 一侧（Build-Client.ps1 -Arm64Dependencies）时，Windows on Arm 上 Server 目录的 EXE 和 DLL 全部换成 server_exe_arm64 里的，见 [Files] 的 Server 一节。没有它时（本机不带 ARM64 依赖的构建）Windows on Arm 上照旧装 x64 的，在模拟下运行。
#ifndef Windows7Architecture
; 与下面按 FindFirst 枚举资源一样，相对的 MySourceRoot 按本脚本所在目录解析。
#if DirExists(MySourceRoot + "\server_exe_arm64")
#define HasArm64Server
#endif
; 本机安装默认不构建 ARM64（Prepare-PackageFiles.ps1 -SkipArm64），暂存里没有 tsf_dll\arm64：这样的包不带 Arm64X TIP，在 Windows on Arm 上由 InitializeSetup 拒绝安装。发布包总是带它。
#if DirExists(MySourceRoot + "\tsf_dll\arm64")
#define HasArm64Tip
#endif
#endif
; 写在安装条目末尾的条件。条目用行尾的反斜杠续行，中间不能插 #ifdef，所以按有没有 ARM64 Server 定义成不同的文本。
#ifdef HasArm64Server
#define ServerX64Check "; Check: ServerFileForThisMachine"
#define ServerSharedCheck "; Check: not IsArm64"
#else
#define ServerX64Check ""
#define ServerSharedCheck ""
#endif

[Setup]
AppId={#MyEditionAppId}
AppName={#MyAppName}
AppVersion={#MyAppVersion}
AppPublisher={#MyAppPublisher}
DefaultDirName={autopf}\{#MyEditionInstallDir}
DefaultGroupName={#MyAppName}
DisableDirPage=yes
; DisableDirPage=yes 时就绪页默认不显示目标目录，显式打开以便用户确认装到哪。
AlwaysShowDirOnReadyPage=yes
DisableProgramGroupPage=yes
OutputDir=Output
OutputBaseFilename={#MyEditionInstallerBaseName}_v{#MyAppVersion}{#MyOutputSuffix}{#MyWindowsSuffix}
SetupIconFile={#MySourceRoot}\MetasequoiaIME.ico
; 本机测试包（Compile-Installer.ps1 -FastCompression）换快速档：压缩从 1 分半降到十几秒，安装包大约大四分之一。发布包保持 lzma2。
#ifdef FastCompression
Compression=lzma2/fast
#else
Compression=lzma2
#endif
SolidCompression=yes
; 安装和卸载界面自动跟随 Windows 的浅色/深色模式。dynamic 是 Inno Setup 6.6 加的；Win7 包用 6.2.2 编译（见 release-windows7.yml），只用 modern。
#if Ver >= EncodeVer(6, 6, 0)
WizardStyle=modern dynamic
#else
WizardStyle=modern
#endif
PrivilegesRequired=admin
UsedUserAreasWarning=no
; TSF 的宿主应用会持有只读词库；发生资源更新时，也要让 Restart Manager 检查这些文件。
CloseApplicationsFilter=*.exe,*.dll,*.chm,*.db,*.bin,*.dat
#ifdef Windows7Architecture
MinVersion=6.1sp1
; x86os、x64os 是 Inno 6.3 起的写法，Win7 包用的 6.2.2 只认含义相同的 x86、x64。
#if Ver >= EncodeVer(6, 3, 0)
#define Win7ArchX86 "x86os"
#define Win7ArchX64 "x64os"
#else
#define Win7ArchX86 "x86"
#define Win7ArchX64 "x64"
#endif
#ifdef Windows7X86
ArchitecturesAllowed={#Win7ArchX86}
#else
ArchitecturesAllowed={#Win7ArchX64}
ArchitecturesInstallIn64BitMode={#Win7ArchX64}
#endif
#else
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
#endif
UninstallDisplayName={#MyAppName}
UninstallDisplayIcon={autopf}\{#MyEditionInstallDir}\MetasequoiaIME.ico
VersionInfoVersion={#MyAppVersion}

[Languages]
Name: "chinesesimplified"; MessagesFile: "compiler:Languages\ChineseSimplified.isl"
Name: "english"; MessagesFile: "compiler:Default.isl"

[Dirs]
Name: "{commonpf32}\{#MyEditionInstallDir}\{code:GetVersionDir}"
#ifndef Windows7X86
Name: "{#MySystemTipDir}\{code:GetVersionDir}"
#endif
Name: "{autopf}\{#MyEditionInstallDir}\server"
; Server 与设置窗口是中完整性的用户进程，要写这里的配置、用户词库和 runtime-options.json；安装器以高完整性建的目录它们改不动，数据目录放到其他盘时继承来的 ACL 也未必允许普通用户写。ssPostInstall 里的 EnsureImeUserDataDir 再对已有目录补一遍。
Name: "{code:GetDataDir}"; Permissions: users-modify

[Files]
; 独立安装应用图标，供 Windows“已安装的应用”列表稳定显示。
Source: "{#MySourceRoot}\MetasequoiaIME.ico"; \
    DestDir: "{autopf}\{#MyEditionInstallDir}"; Flags: ignoreversion

; 第三方声明随包安装。词库主体含 rime-ice（GPL-3.0）内容，其许可要求保留署名，
; 因此这份文件必须落到用户磁盘上，而不能只存在于源码仓库里。
Source: "{#MySourceRoot}\THIRD_PARTY_NOTICES.txt"; \
    DestDir: "{autopf}\{#MyEditionInstallDir}"; Flags: ignoreversion

; GPLv3 第 4、6 条要求分发时向接收者提供许可证副本，而 THIRD_PARTY_NOTICES.txt 只是指向
; "the LICENSE file"、本身不含 GPL 正文。macOS 与 Linux 的 CMake 安装规则早已随包装入许可证，
; Windows 是唯一大规模分发却漏掉这一步的平台。
Source: "{#MySourceRoot}\LICENSE.txt"; \
    DestDir: "{autopf}\{#MyEditionInstallDir}"; Flags: ignoreversion

; TSF DLL 使用版本独立目录，避免升级时覆盖仍被进程加载的 DLL。
; 64 位 TIP（Windows on Arm 上是 Arm64X 那一份）连同它从同目录加载的宿主 DLL 和运行时 DLL 装进 System32\IME\<install_dir>\<版本目录>，不装进 Program Files：CS2 的 Trusted Mode 拒绝加载系统目录以外的外来 DLL，只放行系统目录里带有效 Authenticode 签名的模块，装在 Program Files 时水杉在 CS2 里根本进不去（见 .agents/notes/implemented/feature/2026-10-08-windows-cs2-trusted-mode-system32-deployment.md）。用自己的子目录而不是直接放在 System32 下：各版本的 TIP 同名，运行时 DLL 也是 vcpkg 的通用名字，放在一起会互相覆盖，也会和别的软件撞名。CS2 只有 64 位，32 位 TIP 留在 Program Files。被占用的系统副本在卸载时排到重启后删除（uninsrestartdelete），所以 GetVersionDir 也要避开系统目录里已有的版本目录。
; PDB 不随安装包分发：Collect-Symbols.ps1（release-windows.yml 和 Package-SimplySign.ps1 都调用它）把暂存的符号打成单独的 msime-windows-<edition>-<version>-symbols.zip，发布在滚动的 windows-symbols release 上，分析崩溃时让调试器指向解压出的目录。
; Install Host API and ordinary dependencies before registering the TIP.
Source: "{#MySourceRoot}\tsf_dll\32\*.dll"; \
    Excludes: "MetasequoiaImeTsf.dll"; \
    DestDir: "{commonpf32}\{#MyEditionInstallDir}\{code:GetVersionDir}"; \
    Flags: ignoreversion 32bit

#ifndef Windows7X86
Source: "{#MySourceRoot}\tsf_dll\64\*.dll"; \
    Excludes: "MetasequoiaImeTsf.dll"; \
    DestDir: "{#MySystemTipDir}\{code:GetVersionDir}"; \
    Flags: ignoreversion uninsrestartdelete

#endif

Source: "{#MySourceRoot}\tsf_dll\32\MetasequoiaImeTsf.dll"; \
    DestDir: "{commonpf32}\{#MyEditionInstallDir}\{code:GetVersionDir}"; \
    Flags: ignoreversion regserver 32bit

#ifndef Windows7X86
Source: "{#MySourceRoot}\tsf_dll\64\MetasequoiaImeTsf.dll"; \
    DestDir: "{#MySystemTipDir}\{code:GetVersionDir}"; \
    Flags: ignoreversion regserver uninsrestartdelete; Check: not IsArm64

#endif

; Windows on Arm 上 64 位 TIP 换成 Arm64X 的那一份：原生 ARM64 进程（资源管理器、Edge、记事本等）和模拟运行的 x64 进程共用同一个 InprocServer32 路径，x64 TIP 只能被后者加载。它原生的那一半导入同目录的 ARM64 宿主 DLL，ARM64EC 那一半导入上面装进同一目录的 x64 宿主 DLL。Server 和其余程序在包里带着原生 ARM64 的那一份时也换成它，见下面的 Server 一节。
#ifdef HasArm64Tip
Source: "{#MySourceRoot}\tsf_dll\arm64\*.dll"; \
    Excludes: "MetasequoiaImeTsf.dll"; \
    DestDir: "{#MySystemTipDir}\{code:GetVersionDir}"; \
    Flags: ignoreversion uninsrestartdelete; Check: IsArm64

Source: "{#MySourceRoot}\tsf_dll\arm64\MetasequoiaImeTsf.dll"; \
    DestDir: "{#MySystemTipDir}\{code:GetVersionDir}"; \
    Flags: ignoreversion regserver uninsrestartdelete; Check: IsArm64

#endif

; Server、设置窗口和 MCP 服务需要与 64 位 TIP 相同的 x64 宿主 DLL 和运行时 DLL。Prepare-PackageFiles.ps1 只把它们暂存在 tsf_dll\64 下，而 Inno 对同一个源文件无论有几条安装条目都只存一份，所以包里只有一份。Windows on Arm 上装原生 ARM64 的 Server 时，它的宿主和运行时 DLL 在 server_exe_arm64 里，这一份不装。
#ifndef Windows7X86
Source: "{#MySourceRoot}\tsf_dll\64\*.dll"; \
    Excludes: "MetasequoiaImeTsf.dll"; \
    DestDir: "{autopf}\{#MyEditionInstallDir}\server"; \
    Flags: ignoreversion{#ServerSharedCheck}

#endif

; server_exe 含本地语音识别运行时（sherpa-onnx-c-api.dll、onnxruntime.dll、onnxruntime_providers_shared.dll）。Server 从自身目录 LoadLibrary 加载它们，因此必须与 MetasequoiaImeServer.exe 同目录；ignoreversion 保证升级时换成本包锁定的版本。PDB 和链接器的 .ilk 不装，见上面 TSF 一节。
Source: "{#MySourceRoot}\server_exe\*"; \
    Excludes: "*.pdb,*.ilk,resources\*"; \
    DestDir: "{autopf}\{#MyEditionInstallDir}\server"; \
    Flags: ignoreversion recursesubdirs createallsubdirs{#ServerX64Check}

; Windows on Arm 上 Server 一侧换成原生 ARM64：server_exe_arm64 是同一组程序的 ARM64 构建（Server、看门狗、准备程序、设置窗口及其 Windows App SDK、原生面板、Tauri 面板外壳、MCP 服务、宿主 DLL、vcpkg 运行时和语音识别运行时）。上一条在这台机器上跳过 server_exe 里的全部 EXE 和 DLL，资源和数据照样从 server_exe 装；两边都有的非程序文件（设置窗口的资源索引等）由这一条随后覆盖成 ARM64 构建的那一份。
#ifdef HasArm64Server
Source: "{#MySourceRoot}\server_exe_arm64\*"; \
    Excludes: "*.pdb,*.ilk"; \
    DestDir: "{autopf}\{#MyEditionInstallDir}\server"; \
    Flags: ignoreversion recursesubdirs createallsubdirs; Check: IsArm64

#endif

; 资源锁只允许平面目录中的已校验文件。逐项写入编译时摘要，不按时间戳猜测内容相同。Win7 包用的 Inno 6.2.2 的预处理器没有 GetSHA256OfFile，改用 SHA-1，ResourceNeedsReplacement 按同一个版本条件选对应的运行时函数；这里只判断内容是否相同，不作安全校验。
#define ResourceFindHandle
#define ResourceFindResult
#sub InstallResource
  #define ResourceName FindGetFileName(ResourceFindHandle)
  #define ResourceSource MySourceRoot + "\server_exe\resources\" + ResourceName
#if Ver >= EncodeVer(6, 3, 0)
Source: "{#ResourceSource}"; DestDir: "{autopf}\{#MyEditionInstallDir}\server\resources"; Flags: ignoreversion; Check: ResourceNeedsReplacement('{#GetSHA256OfFile(ResourceSource)}')
#else
Source: "{#ResourceSource}"; DestDir: "{autopf}\{#MyEditionInstallDir}\server\resources"; Flags: ignoreversion; Check: ResourceNeedsReplacement('{#GetSHA1OfFile(ResourceSource)}')
#endif
#endsub
#for {ResourceFindHandle = ResourceFindResult = FindFirst(MySourceRoot + "\server_exe\resources\*", faReadOnly | faHidden | faSysFile | faArchive); ResourceFindResult; ResourceFindResult = FindNext(ResourceFindHandle)} InstallResource
#if ResourceFindHandle
  #call FindClose(ResourceFindHandle)
#endif

#ifndef LightPackage
; 包内故意不带 config.toml。通配复制再排除一次，防止以后又把用户配置打进包内。
Source: "{#MySourceRoot}\app_data\*"; DestDir: "{code:GetDataDir}"; \
    Excludes: "\config.toml,\config.default.toml"; \
    Flags: ignoreversion recursesubdirs createallsubdirs uninsneveruninstall

; 用户配置只在首次安装时从出厂模板生成。升级时绝不覆盖已有 config.toml。
Source: "{#MySourceRoot}\app_data\config.default.toml"; \
    DestDir: "{code:GetDataDir}"; DestName: "config.toml"; \
    Flags: onlyifdoesntexist uninsneveruninstall
#endif

[InstallDelete]
; 符号改为单独发布资产之前的包会把所有 PDB、设置程序增量链接的 .ilk 和一份多余的 TSF DLL 装进 Server 目录，而升级沿用这个目录；这里删掉它们，让升级收回空间。那里的 TSF DLL 从未被加载或注册：TIP 从版本目录运行。
Type: files; Name: "{autopf}\{#MyEditionInstallDir}\server\*.pdb"
Type: files; Name: "{autopf}\{#MyEditionInstallDir}\server\*.ilk"
Type: files; Name: "{autopf}\{#MyEditionInstallDir}\server\MetasequoiaImeTsf.dll"
; 手写模型和落定重排模型改为由设置应用按需下载到数据目录的 resource-packs 之前，包把它们装在 Server 目录的 handwriting 和 settled-model 下。升级时删掉这两份旧副本：宿主优先用随包的那份，留着它们会让按锁更新过的下载永远轮不到，还白占约 50 MB。
Type: filesandordirs; Name: "{autopf}\{#MyEditionInstallDir}\server\handwriting"
Type: filesandordirs; Name: "{autopf}\{#MyEditionInstallDir}\server\settled-model"
; 官方插件包（server_exe\plugin-packs）每次整个换掉：新版去掉或改名的包不残留在 Server 目录里，被当作内置包列出。
Type: filesandordirs; Name: "{autopf}\{#MyEditionInstallDir}\server\plugin-packs"

[Icons]
Name: "{group}\{#MyAppName}"; \
    Filename: "{autopf}\{#MyEditionInstallDir}\server\{#MySettingsExeName}"; \
    WorkingDir: "{autopf}\{#MyEditionInstallDir}\server"
Name: "{group}\卸载 {#MyAppName}"; Filename: "{uninstallexe}"

[Registry]
; WER helper 由系统服务按完整路径加载；只登记本安装包自己的架构副本，卸载时删除该值。
Root: HKLM32; Subkey: "Software\Microsoft\Windows\Windows Error Reporting\RuntimeExceptionHelperModules"; ValueType: dword; ValueName: "{commonpf32}\{#MyEditionInstallDir}\{code:GetVersionDir}\MetasequoiaImeCrashWer.dll"; ValueData: "0"; Flags: uninsdeletevalue
#ifndef Windows7X86
Root: HKLM; Subkey: "Software\Microsoft\Windows\Windows Error Reporting\RuntimeExceptionHelperModules"; ValueType: dword; ValueName: "{#MySystemTipDir}\{code:GetVersionDir}\MetasequoiaImeCrashWer.dll"; ValueData: "0"; Flags: uninsdeletevalue
#endif
Root: HKLM; Subkey: "{#MyEditionRegistryKey}"; \
    ValueType: string; ValueName: "VersionDir"; ValueData: "{code:GetVersionDir}"; \
    Flags: uninsdeletevalue
Root: HKLM; Subkey: "{#MyEditionRegistryKey}"; \
    ValueType: string; ValueName: "ServerPath"; \
    ValueData: "{autopf}\{#MyEditionInstallDir}\server\{#MyAppExeName}"; \
    Flags: uninsdeletevalue
Root: HKLM; Subkey: "{#MyEditionRegistryKey}"; \
    ValueType: string; ValueName: "DataDir"; ValueData: "{code:GetDataDir}"; \
    Flags: uninsdeletevalue

[Code]
const
  { 所有权标记的文件名按版本取（editions.iss，DataDirMarkerPrefix 接上版本的名字后缀，例如 full 是 .metasequoiaime-data.full），都以 DataDirMarkerPrefix 开头；不带后缀的 .metasequoiaime-data 是 msime-windows 的标记。几个版本可以和 msime-windows 同时安装：OwnsDataDir 只认本版本的标记，目录里只要有别的版本或 msime-windows 的标记就不归本安装器管，所以本安装器不会接管、清理或删除别人的数据目录。 }
  DataDirMarkerName = '{#MyEditionDataDirMarker}';
  DataDirMarkerPrefix = '{#MyDataDirMarkerPrefix}';
  { 本版本写进所有权标记的内容。标记里带着版本 id，OwnsDataDir 只认它，不认别的版本的标记。 }
  DataDirMarkerText = 'This directory is managed by Metasequoia IME (edition {#Edition}).';

  { WebView2 Evergreen Runtime 在 EdgeUpdate 里的固定客户端 ID。}
  WebView2ClientKey =
    'Software\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}';
  { InitializeSetup 在选语言对话框之前就跑，拿不到用户选的语言，界面本身也是中文，
    所以下载页统一给简体中文版，省得用户落到英文页上再自己切。}
  WebView2DownloadUrl =
    'https://developer.microsoft.com/zh-cn/microsoft-edge/webview2';
  VCRuntimeDownloadUrl =
    'https://learn.microsoft.com/zh-cn/cpp/windows/latest-supported-vc-redist?view=msvc-170';
  VCRuntimeX64DownloadUrl =
    'https://aka.ms/vc14/vc_redist.x64.exe';
  VCRuntimeArm64DownloadUrl =
    'https://aka.ms/vc14/vc_redist.arm64.exe';

var
  VersionDirName: String;
  DataDirPage: TInputDirWizardPage;
  NetworkPage: TInputOptionWizardPage;
  CloudCandidatesIndex: Integer;
  UserConfigExistedBeforeInstall: Boolean;
  DataDirValue: String;
  PreviousDataDir: String;
  { Set once MigrateUserDataDir has copied every user item out of a different previous directory; FinishDataDirMove only removes that directory when it is. }
  DataDirMigrated: Boolean;
  { OtherEditionDataDirs 的缓存：安装和卸载期间别的版本的登记不会变。 }
  OtherEditionDataDirList: TArrayOfString;
  OtherEditionDataDirsLoaded: Boolean;
  { 卸载时是否连数据目录一起删除，由 DecideUserDataRemoval 在 usUninstall 一开始决定。默认保留。 }
  RemoveUserDataOnUninstall: Boolean;

{ WebView2 Runtime 与 VC 运行库都不随包分发：前者有自己的 Evergreen 更新通道，后者是系统级共享组件，安装器不该替用户装。但缺了任何一个，输入法装完就是坏的，而故障现场在安装结束之后——Server 起不来，或者点表情、手写这些面板什么都不出现，用户看不到任何解释。所以在安装开始前查一遍，把原因当场说清楚。

  返回空串表示没装；否则是 pv 里的版本号。}
function ReadWebView2Version: String;
begin
  Result := '';
  { 机器级安装由 32 位的 EdgeUpdate 写入，键落在 WOW6432Node 下。本安装器跑在
    64 位模式，HKLM 默认就是 64 位视图，所以主查 HKLM32；HKLM64 作为后备，
    以防将来的 ARM64 / 原生 64 位布局换了位置。用户级安装写在 HKCU。
    卸载没清干净的机器上 pv 可能残留成 0.0.0.0。}
  if not RegQueryStringValue(HKLM32, WebView2ClientKey, 'pv', Result) then
    if not RegQueryStringValue(HKLM64, WebView2ClientKey, 'pv', Result) then
      if not RegQueryStringValue(HKCU, WebView2ClientKey, 'pv', Result) then
        Result := '';
  Result := Trim(Result);
  if Result = '0.0.0.0' then
    Result := '';
end;

#include "VcRuntimePrerequisite.iss"

{ Server 一侧要的 VC 运行库的架构：Windows on Arm 上装原生 ARM64 的 Server 时是 ARM64，否则是 x64。TIP 静态链接 C 运行库，不需要它。 }
function VCRuntimeArchitecture: String;
begin
  Result := 'x64';
#ifdef HasArm64Server
  if IsArm64 then
    Result := 'ARM64';
#endif
end;

function VCRuntimeDirectDownloadUrl: String;
begin
  if VCRuntimeArchitecture = 'ARM64' then
    Result := VCRuntimeArm64DownloadUrl
  else
    Result := VCRuntimeX64DownloadUrl;
end;

#ifdef HasArm64Server
{ server_exe 的安装条目逐个文件调用它：Windows on Arm 上 x64 的 EXE 和 DLL 由 server_exe_arm64 那一条装原生 ARM64 的，其余文件（资源、词库、插件包、模型、edition.json）照样装。 }
function ServerFileForThisMachine: Boolean;
var
  Extension: String;
begin
  Result := True;
  if not IsArm64 then
    exit;
  Extension := Lowercase(ExtractFileExt(CurrentFileName));
  Result := (Extension <> '.exe') and (Extension <> '.dll');
end;
#endif

procedure OpenDownloadPage(const Url: String);
var
  ErrorCode: Integer;
begin
  { 安装器是提权进程，用它拉起的浏览器会以管理员身份运行；交还给原用户。}
  ShellExecAsOriginalUser(
    'open', Url, '', '', SW_SHOWNORMAL, ewNoWait, ErrorCode);
end;

function InitializeSetup: Boolean;
var
  WebView2Version: String;
  VCRuntimeStatus: String;
  NeedsWebView2: Boolean;
  NeedsVCRuntime: Boolean;
  Prompt: String;
begin
  Result := True;
#ifdef Windows7Architecture
  { Win7 产品由原生窗口与已核验的随应用运行库组成，无需 WebView2 或系统 VC 安装。 }
  exit;
#else
#ifndef HasArm64Tip
  { 不带 ARM64 的本机测试包（见文件头 HasArm64Tip）：Windows on Arm 上没有能注册的 TIP，装上也打不了字。 }
  if IsArm64 then
  begin
    SuppressibleMsgBox('这个安装包是不带 ARM64 组件的本机测试包，不能装在 Windows on Arm 上。请用带 -Arm64 打出的包或正式发布的安装包。',
      mbCriticalError, MB_OK, IDOK);
    Result := False;
    exit;
  end;
#endif
#endif

  WebView2Version := ReadWebView2Version;
  NeedsWebView2 := WebView2Version = '';
  if NeedsWebView2 then
    Log('Prerequisite missing: Microsoft Edge WebView2 Runtime.')
  else
    Log('WebView2 Runtime found: ' + WebView2Version);

  NeedsVCRuntime := not VCRuntimeIsInstalled;
  VCRuntimeStatus := ReadVCRuntimeVersion;
  if NeedsVCRuntime then
    Log('Prerequisite missing, incomplete, or too old: Visual C++ ' +
      VCRuntimeMinimumVersion + '+ Redistributable (' + VCRuntimeArchitecture + '); files: ' + VCRuntimeStatus)
  else
    Log('Visual C++ runtime found: ' + VCRuntimeStatus);

  if not (NeedsWebView2 or NeedsVCRuntime) then
    exit;

  Prompt := '这台电脑缺少输入法运行所需的系统组件：' + #13#10;
  if NeedsVCRuntime then
  begin
    Prompt := Prompt + #13#10 +
      '● Visual C++ ' + VCRuntimeMinimumVersion + ' 或更新的可再发行组件包（' + VCRuntimeArchitecture + '）' + #13#10 +
      '   当前版本过旧时，Windows Server 2022 切换输入法可能导致资源管理器退出。' + #13#10 +
      '   文件检查：' + VCRuntimeStatus + #13#10 +
      '   注册表显示“已安装”不代表这三个 DLL 文件完整；请在“已安装的应用”中对 Visual C++ 项选择“修改”→“修复”。' + #13#10 +
      '   下载：' + VCRuntimeDownloadUrl + #13#10 +
      '   直链：' + VCRuntimeDirectDownloadUrl + #13#10 +
      '   必须先更新运行库，安装程序不会继续。';
  end;
  if NeedsWebView2 then
    Prompt := Prompt + #13#10 +
      '● Microsoft Edge WebView2 Runtime' + #13#10 +
      '   缺少它表情 / 手写 / 屏幕键盘 / 语音 / 云剪贴板 / 云词库 / 背单词面板都打不开；' + #13#10 +
      '   设置窗口、托盘语音输入和候选窗口是原生实现，不受影响。' + #13#10 +
      '   下载：' + WebView2DownloadUrl + #13#10;
  if NeedsVCRuntime then
  begin
    SuppressibleMsgBox(Prompt, mbError, MB_OK, IDOK);
    if not WizardSilent then
      OpenDownloadPage(VCRuntimeDirectDownloadUrl);
    Result := False;
    exit;
  end;

  Prompt := Prompt + #13#10 +
    '点击「是」打开下载页面并结束本次安装，装好组件后重新运行本安装程序；' + #13#10 +
    '点击「否」继续安装（装完仍需自行补齐上述组件，输入法才能正常工作）。';

  { 静默安装（CI、企业批量部署）不该被一个对话框卡住：默认继续，缺什么已经写进日志了。}
  if
    SuppressibleMsgBox(Prompt, mbConfirmation, MB_YESNO, IDNO) = IDYES
  then
  begin
    if NeedsVCRuntime then
      OpenDownloadPage(VCRuntimeDirectDownloadUrl);
    if NeedsWebView2 then
      OpenDownloadPage(WebView2DownloadUrl);
    Result := False;
  end;
end;

function ResolvePreviousDataDir: String;
var
  Recorded: String;
begin
  if PreviousDataDir = '' then
  begin
    Recorded := '';
    if (RegQueryStringValue(
          HKLM,
          '{#MyEditionRegistryKey}',
          'DataDir',
          Recorded)) and (Trim(Recorded) <> '') then
      PreviousDataDir := RemoveBackslashUnlessRoot(Trim(Recorded))
    else
      PreviousDataDir := ExpandConstant('{localappdata}\{#MyEditionInstallDir}');
  end;
  Result := PreviousDataDir;
end;

function GetDataDir(Param: String): String;
var
  Requested: String;
begin
  if DataDirValue = '' then
  begin
#ifdef LightPackage
    { 轻量包不携带词库和静态资源，只能原地更新已有安装。}
    Requested := ResolvePreviousDataDir;
#else
    Requested := Trim(ExpandConstant('{param:DATADIR|}'));
    if Requested = '' then
      Requested := ResolvePreviousDataDir;
#endif
    DataDirValue := RemoveBackslashUnlessRoot(Trim(Requested));
  end;
  Result := DataDirValue;
end;

function UserConfigPath: String;
begin
  Result := AddBackslash(GetDataDir('')) + 'config.toml';
end;

#ifdef LightPackage
function LightPackageDataDirRejectionReason: String;
var
  Requested: String;
begin
  Result := '';
  Requested := Trim(ExpandConstant('{param:DATADIR|}'));
  if (Requested <> '') and
    (CompareText(
       RemoveBackslashUnlessRoot(Requested), ResolvePreviousDataDir) <> 0) then
    Result :=
      '轻量安装包不包含词库和静态资源，不能更换数据目录。' + #13#10 +
      '请使用完整安装包迁移数据目录。';
end;
#endif

function IsPathInside(const Child, Parent: String): Boolean;
begin
  Result :=
    (CompareText(Child, Parent) = 0) or
    (CompareText(
       Copy(AddBackslash(Child), 1, Length(AddBackslash(Parent))),
       AddBackslash(Parent)) = 0);
end;

function DirectoryIsEmpty(const Directory: String): Boolean;
var
  FindRec: TFindRec;
begin
  Result := True;
  if not DirExists(Directory) then
    Exit;
  if FindFirst(AddBackslash(Directory) + '*', FindRec) then
  begin
    try
      repeat
        if (FindRec.Name <> '.') and (FindRec.Name <> '..') then
        begin
          Result := False;
          Exit;
        end;
      until not FindNext(FindRec);
    finally
      FindClose(FindRec);
    end;
  end;
end;

function DataDirMarkerPath(const Directory: String): String;
begin
  Result := AddBackslash(Directory) + DataDirMarkerName;
end;

{ 目录里有没有别的版本的所有权标记：以 DataDirMarkerPrefix 开头、又不是本版本标记文件名的文件。 }
function HasOtherEditionDataDirMarker(const Directory: String): Boolean;
var
  FindRec: TFindRec;
begin
  Result := False;
  if FindFirst(AddBackslash(Directory) + DataDirMarkerPrefix + '*', FindRec) then
  begin
    try
      repeat
        if CompareText(FindRec.Name, DataDirMarkerName) <> 0 then
        begin
          Result := True;
          Exit;
        end;
      until not FindNext(FindRec);
    finally
      FindClose(FindRec);
    end;
  end;
end;

function OwnsDataDir(const Directory: String): Boolean;
var
  Lines: TArrayOfString;
begin
  { 几个版本可以和 msime-windows 同时安装。只认写着本版本 id 的所有权标记：带着另一个版本或 msime-windows 标记的目录不归本安装器管，即使它就是本版本的默认数据目录，升级不能清理它，卸载也不能删它。 }
  Result :=
    (not HasOtherEditionDataDirMarker(Directory)) and
    ((CompareText(Directory, ExpandConstant('{localappdata}\{#MyEditionInstallDir}')) = 0) or
     (LoadStringsFromFile(DataDirMarkerPath(Directory), Lines) and
      (GetArrayLength(Lines) > 0) and
      (Lines[0] = DataDirMarkerText)));
end;

procedure WriteDataDirMarker(const Directory: String);
var
  Lines: TArrayOfString;
begin
  if not ForceDirectories(Directory) then
    Exit;
  if FileExists(DataDirMarkerPath(Directory)) then
    Exit;
  SetArrayLength(Lines, 1);
  Lines[0] := DataDirMarkerText;
  SaveStringsToFile(DataDirMarkerPath(Directory), Lines, False);
end;

{ 从以 | 分隔的列表 List 里取出第一项，并把它从 List 里去掉。 }
function TakeListItem(var List: String): String;
var
  Separator: Integer;
begin
  Separator := Pos('|', List);
  if Separator = 0 then
  begin
    Result := List;
    List := '';
  end
  else
  begin
    Result := Copy(List, 1, Separator - 1);
    List := Copy(List, Separator + 1, Length(List));
  end;
end;

{ 别的版本和 msime-windows 的数据目录：每个版本的默认数据目录（%LOCALAPPDATA% 下与它的安装目录同名的目录，还没装的版本以后会落到这里），以及它在自己的 HKLM 键下登记的 DataDir。名单由 editions.iss 从版本表生成，最后一项是 msime-windows（edition_windows.py 的 MSIME_WINDOWS）。几个版本可以和 msime-windows 同时安装，本版本的数据目录不能和这些目录重叠或互相包含：外层的产品卸载或更换数据目录时递归删除自己的目录，会把里层产品还在用的目录一起删掉；HasOtherEditionDataDirMarker 只看目录顶层，看不到嵌在子目录里的别人。 }
function OtherEditionDataDirs: TArrayOfString;
var
  RegistryKeys: String;
  InstallDirs: String;
  RegistryKey: String;
  Recorded: String;
  Count: Integer;
begin
  if not OtherEditionDataDirsLoaded then
  begin
    RegistryKeys := '{#MyOtherEditionRegistryKeys}';
    InstallDirs := '{#MyOtherEditionInstallDirs}';
    Count := 0;
    SetArrayLength(OtherEditionDataDirList, 0);
    while InstallDirs <> '' do
    begin
      RegistryKey := TakeListItem(RegistryKeys);
      SetArrayLength(OtherEditionDataDirList, Count + 2);
      OtherEditionDataDirList[Count] :=
        AddBackslash(ExpandConstant('{localappdata}')) + TakeListItem(InstallDirs);
      Count := Count + 1;
      Recorded := '';
      if RegQueryStringValue(HKLM, RegistryKey, 'DataDir', Recorded) and
        (Trim(Recorded) <> '') then
      begin
        OtherEditionDataDirList[Count] := RemoveBackslashUnlessRoot(Trim(Recorded));
        Count := Count + 1;
      end;
      SetArrayLength(OtherEditionDataDirList, Count);
    end;
    OtherEditionDataDirsLoaded := True;
  end;
  Result := OtherEditionDataDirList;
end;

{ 落在 Directory 里面（或就是它）的另一个版本的数据目录；没有时返回空串。 }
function OtherEditionDataDirWithin(const Directory: String): String;
var
  Dirs: TArrayOfString;
  Index: Integer;
begin
  Result := '';
  Dirs := OtherEditionDataDirs;
  for Index := 0 to GetArrayLength(Dirs) - 1 do
    if IsPathInside(Dirs[Index], Directory) then
    begin
      Result := Dirs[Index];
      Exit;
    end;
end;

{ 包含 Directory（或就是它）的另一个版本的数据目录；没有时返回空串。 }
function OtherEditionDataDirAround(const Directory: String): String;
var
  Dirs: TArrayOfString;
  Index: Integer;
begin
  Result := '';
  Dirs := OtherEditionDataDirs;
  for Index := 0 to GetArrayLength(Dirs) - 1 do
    if IsPathInside(Directory, Dirs[Index]) then
    begin
      Result := Dirs[Index];
      Exit;
    end;
end;

{ 返回空串表示目录可以安全交给输入法管理；否则返回面向用户的原因。
  卸载会递归删除带所有权标记的数据目录，因此不仅要拒绝系统目录本身，还要拒绝
  包含系统/用户关键目录的父级。未标记的非空目录也不能接管。}
function DataDirRejectionReason(const Directory: String): String;
var
  Critical: array[0..6] of String;
  ProtectedDirs: array[0..3] of String;
  Canonical: String;
  Index: Integer;
  ProbePath: String;
  WithSlash: String;
  Overlap: String;
begin
  Result := '';
  if (Length(Directory) < 4) or (Directory[2] <> ':') or
    (Directory[3] <> '\') then
  begin
    Result := '请填写本机磁盘上的完整路径，例如 D:\MetasequoiaIME。';
    Exit;
  end;
  if not DirExists(Copy(Directory, 1, 3)) then
  begin
    Result := '找不到驱动器 ' + Copy(Directory, 1, 2) + '，请换一个位置。';
    Exit;
  end;
  if CompareText(RemoveBackslashUnlessRoot(Directory), Copy(Directory, 1, 2)) = 0 then
  begin
    Result := '不能直接使用驱动器根目录，请指定一个子目录。';
    Exit;
  end;

  Canonical := RemoveBackslashUnlessRoot(ExpandFileName(Directory));
  if CompareText(Canonical, Directory) <> 0 then
  begin
    Result := '请使用规范路径，不要包含重复分隔符或路径别名。';
    Exit;
  end;

  { 字符串安全检查必须在创建目录之前完成，防止用 .. 绕过下面的边界判断。}
  WithSlash := AddBackslash(Directory);
  if (Pos('\..\', WithSlash) > 0) or (Pos('\.\', WithSlash) > 0) or
    (Pos('/', Directory) > 0) then
  begin
    Result := '数据目录不能包含 .、.. 或正斜杠路径段。';
    Exit;
  end;

  ProtectedDirs[0] := ExpandConstant('{win}');
  ProtectedDirs[1] := ExpandConstant('{autopf}');
  ProtectedDirs[2] := ExpandConstant('{commonpf32}');
  ProtectedDirs[3] := ExpandConstant('{commonappdata}');
  for Index := 0 to 3 do
  begin
    if (ProtectedDirs[Index] <> '') and IsPathInside(Directory, ProtectedDirs[Index]) then
    begin
      Result := '数据目录不能放在系统或程序目录里面（' + ProtectedDirs[Index] + '）。';
      Exit;
    end;
  end;

  Critical[0] := ExpandConstant('{win}');
  Critical[1] := ExpandConstant('{autopf}');
  Critical[2] := ExpandConstant('{commonpf32}');
  Critical[3] := ExpandConstant('{localappdata}');
  Critical[4] := ExpandConstant('{userappdata}');
  Critical[5] := ExpandConstant('{%USERPROFILE|}');
  Critical[6] := ExpandConstant('{commonappdata}');
  for Index := 0 to 6 do
  begin
    if (Critical[Index] <> '') and IsPathInside(Critical[Index], Directory) then
    begin
      Result :=
        '这个目录包含了系统或用户的重要目录（' + Critical[Index] + '），' +
        '卸载时可能连它一起删除。请另选一个专用目录。';
      Exit;
    end;
  end;

  { 空目录也要拒绝：它可能是别的版本以后要用的默认数据目录的上级，或者落在别的版本的数据目录里面。 }
  Overlap := OtherEditionDataDirWithin(Directory);
  if Overlap = '' then
    Overlap := OtherEditionDataDirAround(Directory);
  if Overlap <> '' then
  begin
    Result :=
      '这个目录与水杉输入法另一个版本的数据目录（' + Overlap + '）重叠或互相包含。' +
      '几个版本的数据目录必须彼此独立，否则卸载其中一个版本或更换它的数据目录时，会把另一个版本的数据一起删除。请另选一个目录。';
    Exit;
  end;

  if not ForceDirectories(Directory) then
  begin
    Result := '无法创建目录 ' + Directory + '，请检查权限或换一个位置。';
    Exit;
  end;
  if (not DirectoryIsEmpty(Directory)) and (not OwnsDataDir(Directory)) then
  begin
    Result := '请选择一个空目录；这个目录已有文件且不属于水杉输入法。';
    Exit;
  end;
  { 不覆盖用户恰好已有的同名文件；从空闲名称中选一个写入再删除。}
  ProbePath := '';
  for Index := 0 to 999 do
  begin
    Canonical :=
      AddBackslash(Directory) + 'msime-write-probe-' + IntToStr(Index) + '.tmp';
    if (not FileExists(Canonical)) and (not DirExists(Canonical)) then
    begin
      ProbePath := Canonical;
      Break;
    end;
  end;
  if ProbePath = '' then
  begin
    Result := '无法在目录 ' + Directory + ' 中创建写入探针，请换一个位置。';
    Exit;
  end;
  if not SaveStringToFile(ProbePath, 'probe', False) then
  begin
    Result := '目录 ' + Directory + ' 不可写，请换一个位置。';
    Exit;
  end;
  if not DeleteFile(ProbePath) then
    Result := '无法清理目录 ' + Directory + ' 中的写入探针，请换一个位置。';
end;

procedure DataDirBrowseClick(Sender: TObject);
var
  Chosen: String;
begin
  Chosen := Trim(DataDirPage.Values[0]);
  if BrowseForFolder('请选择输入法数据的存放位置：', Chosen, True) then
    DataDirPage.Values[0] := Chosen;
end;

{ 云候选输入过程中把当前拼写发给 Google 的 input-tools 服务，出厂默认关闭。这一页把它摆到安装过程里，勾选默认不选，用户勾上才写进首次生成的 config.toml。

  升级时跳过：那时 config.toml 已经属于用户，安装器不该替他重新决定。}
procedure InitializeWizard;
begin
#ifndef LightPackage
  { 程序本体保留在 Program Files 以满足 uiAccess；可移动的是词库、配置和皮肤。}
  DataDirPage := CreateInputDirPage(
    wpLicense,
    '选择数据位置',
    '输入法数据存放在哪里',
    '请选择输入法数据（词库、配置、皮肤）的专用空目录。',
    True,
    '{#MyEditionInstallDir}'
  );
  DataDirPage.Add('');
  DataDirPage.Values[0] := GetDataDir('');
  DataDirPage.Buttons[0].OnClick := @DataDirBrowseClick;

  UserConfigExistedBeforeInstall := FileExists(UserConfigPath);
  NetworkPage := CreateInputOptionPage(
    DataDirPage.ID,
    '联网功能',
    '选择安装后哪些功能可以联网',
    '拼音切分、候选排序和词频学习全部在本机完成，不联网。' + #13#10 +
    '下面这一项会把输入内容发出设备，默认不启用，勾选后才开启。AI 联想和语音输入要你自己填入 API token，候选翻译要你在设置里选择翻译服务，之后才会发出请求。' + #13#10 +
    'Server 首次启动时会向 api.msime.app 注册一个本机匿名水杉账号，只发送本机随机生成的标识和口令，不含输入内容，失败时下次启动重试。' + #13#10 +
    '匿名使用统计默认开启，可在「设置 → 关于」里关闭：每天一条活跃记录、每次正常退出一条会话记录，崩溃后下次启动补发一条含异常摘要和调用栈（只有模块文件名和偏移）的崩溃记录；只带随机事件 id、本机随机生成的安装 id、平台名和版本号，不含输入内容、账号或设备信息。' + #13#10#13#10 +
    '安装后随时可以在「设置 → 输入」里改变云候选的选择。',
    False,
    False
  );
  CloudCandidatesIndex := NetworkPage.Add(
    '启用云候选：输入过程中把当前正在输入的拼写通过 HTTPS 发送给 Google 的 input-tools 服务' +
    '（inputtools.google.com），换回一条额外候选。已上屏的文本、词库内容和学习到的词频都不会发送。');
  NetworkPage.Values[CloudCandidatesIndex] := False;
#endif
end;

function ShouldSkipPage(PageID: Integer): Boolean;
begin
  Result := False;
  if (NetworkPage <> nil) and (PageID = NetworkPage.ID) then
    Result := UserConfigExistedBeforeInstall;
end;

{ 只在全新安装（本次安装刚生成 config.toml）时记录。运行中的宿主只读共享偏好，不读 config.toml，所以选择写进数据目录的 installer-choices.json，由 Server 首次准备状态后写进共享偏好并删掉它（platforms/windows/src/system/FirstRun.h 的 take_installer_cloud_choice）。config.toml 里 [general] 的同一个键也跟着改，免得模板与实际选择对不上。写不进去就算了——这一步失败不应该让安装失败，偏好保持默认关闭。}
procedure ApplyNetworkChoiceToUserConfig;
var
  Lines: TArrayOfString;
  Index: Integer;
  Trimmed: String;
  InGeneral: Boolean;
  Choice: String;
begin
  if UserConfigExistedBeforeInstall or (NetworkPage = nil) then
    Exit;
  Choice := 'false';
  if NetworkPage.Values[CloudCandidatesIndex] then
    Choice := 'true';
  SaveStringToFile(AddBackslash(GetDataDir('')) + 'installer-choices.json', '{"cloud_candidates": ' + Choice + '}', False);
  if Choice = 'false' then
    Exit;
  if not LoadStringsFromFile(UserConfigPath, Lines) then
    Exit;

  InGeneral := False;
  for Index := 0 to GetArrayLength(Lines) - 1 do
  begin
    Trimmed := Trim(Lines[Index]);
    if (Length(Trimmed) > 0) and (Trimmed[1] = '[') then
      InGeneral := (Trimmed = '[general]')
    else if InGeneral and (Pos('cloud_candidates', Trimmed) = 1) then
    begin
      Lines[Index] := 'cloud_candidates = true';
      SaveStringsToFile(UserConfigPath, Lines, False);
      Exit;
    end;
  end;
end;

procedure LaunchInstalledComponents;
var
  ErrorCode: Integer;
begin
  { uiAccess=true 的程序不能用 CreateProcess 拉起（会报 740）。
    完成页点击 Finish 后，以原用户身份执行 ShellExecute（等同双击）。}
  ShellExecAsOriginalUser(
    '',
    ExpandConstant('{autopf}\{#MyEditionInstallDir}\server\{#MyAppExeName}'),
    '--production',
    '',
    SW_SHOWNORMAL,
    ewNoWait,
    ErrorCode
  );
  ShellExecAsOriginalUser(
    '',
    ExpandConstant('{autopf}\{#MyEditionInstallDir}\server\{#MyWatchdogName}'),
    '',
    '',
    SW_SHOWNORMAL,
    ewNoWait,
    ErrorCode
  );
end;

function RepairInputMethodForUser: Boolean;
var
  ErrorCode: Integer;
begin
  { 安装器以管理员身份运行；只登记 TSF 不会把已被用户删除的 profile 加回当前用户键盘列表。用原用户身份调用设置宿主，让 input.dll 的 InstallLayoutOrTip 写入正确的用户配置。 }
  Result := ShellExecAsOriginalUser(
    '',
    ExpandConstant('{autopf}\{#MyEditionInstallDir}\server\{#MySettingsExeName}'),
    '--repair-input-method',
    '',
    SW_HIDE,
    ewWaitUntilTerminated,
    ErrorCode
  ) and (ErrorCode = 0);
  if not Result then
    Log('无法恢复当前用户的水杉输入法键盘列表，安装本体仍已完成。');
end;

function NextButtonClick(CurPageID: Integer): Boolean;
var
  Chosen: String;
  Reason: String;
begin
  Result := True;

  if (DataDirPage <> nil) and (CurPageID = DataDirPage.ID) then
  begin
    Chosen := RemoveBackslashUnlessRoot(Trim(DataDirPage.Values[0]));
    Reason := DataDirRejectionReason(Chosen);
    if Reason <> '' then
    begin
      { 静默安装（winget、Chocolatey、以 SYSTEM 运行的托管部署）不能停在一个看不见的对话框上：/SUPPRESSMSGBOXES 只压得住 SuppressibleMsgBox，返回 False 时静默安装直接退出，包管理器拿到失败的退出码，原因写进日志。}
      Log('数据目录被拒绝：' + Chosen + '：' + Reason);
      SuppressibleMsgBox(Reason, mbError, MB_OK, IDOK);
      Result := False;
      Exit;
    end;
    DataDirValue := Chosen;
#ifndef LightPackage
    { 网络选择页只应在所选目录尚无用户配置时出现。}
    UserConfigExistedBeforeInstall := FileExists(UserConfigPath);
#endif
    Exit;
  end;

  if (CurPageID = wpFinished) and (not WizardSilent) then
    LaunchInstalledComponents;
end;

function UpdateReadyMemo(
  Space, NewLine, MemoUserInfoInfo, MemoDirInfo, MemoTypeInfo,
  MemoComponentsInfo, MemoGroupInfo, MemoTasksInfo: String): String;
begin
  Result := MemoDirInfo + NewLine + NewLine +
    '数据目录（词库、用户配置、皮肤）：' + NewLine + Space + GetDataDir('');
  if CompareText(GetDataDir(''), ResolvePreviousDataDir) <> 0 then
    Result := Result + NewLine + NewLine +
      '现有数据将从这里迁移：' + NewLine + Space + ResolvePreviousDataDir;
end;

// 系统目录里的这个目录是否存在。不用 DirExists：用 Inno 7 编的 32 位 Setup 里，[Code] 的文件函数会被 WOW64 重定向到 SysWOW64（Inno 6 在 64 位安装模式下不会，见 ExecNativeSys 的说明）；ExecNativeSys 启动的 cmd.exe 在两个版本下都看得到真正的 System32。
function SystemDirExists(const Path: String): Boolean;
var
  ResultCode: Integer;
begin
  Result :=
    {#ExecNativeSys}(
      ExpandConstant('{sys}\cmd.exe'),
      '/d /c if exist "' + AddBackslash(Path) + '" (exit 0) else (exit 1)',
      '',
      SW_HIDE,
      ewWaitUntilTerminated,
      ResultCode
    ) and
    (ResultCode = 0);
end;

function GetVersionDir(Param: String): String;
var
  Candidate: String;
  Suffix: Integer;
begin
  if VersionDirName = '' then
  begin
    Candidate := '{#MyVersionDirBase}';
    Suffix := 0;
    // 系统目录也要查：卸载时被占用的系统副本排到重启后删除，重启前重装同一版本若复用这个目录名，新装的 TIP 会在重启时被一起删掉。
    while
      DirExists(ExpandConstant(
        '{commonpf32}\{#MyEditionInstallDir}\' + Candidate)) or
      DirExists(ExpandConstant(
        '{autopf}\{#MyEditionInstallDir}\' + Candidate)) or
      SystemDirExists(ExpandConstant(
        '{#MySystemTipDir}\' + Candidate))
    do
    begin
      Suffix := Suffix + 1;
      Candidate := '{#MyVersionDirBase}.' + IntToStr(Suffix);
    end;
    VersionDirName := Candidate;
  end;
  Result := VersionDirName;
end;

function IsUserConfigFile(const FileName: String): Boolean;
begin
  Result := CompareText(FileName, 'config.toml') = 0;
end;

function IsUserSkinDirectory(const FileName: String): Boolean;
begin
  { 外部皮肤在 %LOCALAPPDATA%\{#MyEditionInstallDir}\skins，升级安装不得清掉。}
  Result := CompareText(FileName, 'skins') = 0;
end;

{ DataDir 顶层里属于安装包的条目：Prepare-PackageFiles.ps1 放进 app_data 的每一项，每次完整安装都会重新写入。除此之外的一切都是用户状态：config.toml、skins，以及 Server 以 DataDir 为状态根写下的 preferences.json、user\、cache\、logs\、runtime-options.json、统计与剪贴板历史等。}
function IsPackageAppDataItem(const FileName: String): Boolean;
begin
  Result :=
    (CompareText(FileName, 'helpcodes') = 0) or
    (CompareText(FileName, 'audios') = 0) or
    (CompareText(FileName, 'sound-packs') = 0);
end;

function IsPreservedAppDataItem(const FileName: String): Boolean;
begin
  { 所有权标记也要留下。PrepareToInstall 先写标记再清理旧文件，ssPostInstall 才重写；安装若在两者之间失败，没有标记的非空自定义目录就不再被认作我们建的，重试安装会拒绝它，卸载也会跳过它。}
  { 升级只清安装包自己的条目。Server 的状态根就是 DataDir，只按名单保留会在每次完整升级时删掉 preferences.json、user\ 里的用户词库和其余状态。}
  Result :=
    IsUserConfigFile(FileName) or
    IsUserSkinDirectory(FileName) or
    (CompareText(FileName, DataDirMarkerName) = 0) or
    (not IsPackageAppDataItem(FileName));
end;

{ 已加载 TIP 的应用会保留词库连接。相同摘要的不可变资源无需覆盖；变化或无法读取的文件仍走正常安装与占用检查，不能跳过真实更新。不得缓存：准备阶段之后旧文件可能被清理。 }
function ResourceNeedsReplacement(const ExpectedHash: String): Boolean;
var
  Destination: String;
begin
  Result := True;
  Destination := ExpandConstant(CurrentFilename);
  if not FileExists(Destination) then
    exit;
  try
#if Ver >= EncodeVer(6, 3, 0)
    Result := CompareText(GetSHA256OfFile(Destination), ExpectedHash) <> 0;
#else
    Result := CompareText(GetSHA1OfFile(Destination), ExpectedHash) <> 0;
#endif
  except
    Log('Unable to verify existing resource; normal replacement is required.');
  end;
end;

function InitializeUninstall(): Boolean;
begin
  RegQueryStringValue(
    HKLM,
    '{#MyEditionRegistryKey}',
    'VersionDir',
    VersionDirName
  );
  { DataDir 带 uninsdeletevalue，卸载过程中就被删掉了；到 usPostUninstall 再读只会回落到默认目录，自定义数据目录因此永远删不掉。这里先读出来缓存住。}
  ResolvePreviousDataDir;
  Result := True;
end;

{ 只停可执行文件在本安装的 server 目录里的进程。几个版本的 Server、看门狗、设置窗口、MSIME.exe 和 msime-mcp.exe 同名，按映像名结束（taskkill /IM）会把同时安装的其他版本一起停掉，所以每个版本（包括 full）都按路径停。ProcessName 为空时停目录里的全部进程。 }
// 用 ExecNativeSys 启动 64 位 PowerShell：32 位 PowerShell 读不到 64 位进程的映像路径，$_.Path 为空，Server 和看门狗就停不掉。
procedure StopProcessesUnder(const Directory, ProcessName: String);
var
  ResultCode: Integer;
  Filter: String;
begin
  Filter := '';
  if ProcessName <> '' then
    Filter := ' -and ($_.ProcessName -ieq ''' + ProcessName + ''')';
  {#ExecNativeSys}(
    ExpandConstant('{sys}\WindowsPowerShell\v1.0\powershell.exe'),
    '-NoProfile -NonInteractive -ExecutionPolicy Bypass -Command "' +
    '$root = ''' + AddBackslash(Directory) + '''; ' +
    'Get-Process | Where-Object { $_.Path -and $_.Path.StartsWith($root, [StringComparison]::OrdinalIgnoreCase)' + Filter + ' } | ' +
    'Stop-Process -Force -ErrorAction SilentlyContinue"',
    '',
    SW_HIDE,
    ewWaitUntilTerminated,
    ResultCode
  );
end;

{ 已装的 TIP 加载在每个正用着本输入法的程序里，包括安装向导自己的窗口：它发现 Server 不在，就按注册表里的路径重新拉起 Server（tsf/IME/MetasequoiaIME.cpp 的 LaunchServerIfNeeded），Server 再拉起看门狗。停掉的 Server 于是在 [Files] 替换文件时又被启动，打开 resources 下的词库，删除或覆盖它们以错误 32（文件被另一进程占用）失败。TIP 拉起 Server 前先创建启动互斥量 Local\MetasequoiaImeServer.Launch<后缀>，已存在（ERROR_ALREADY_EXISTS）或打不开（ERROR_ACCESS_DENIED，安装器是高完整性）时都当作别人正在拉起而不再启动。这里在停进程之前建好它，Inno 持有到安装器退出，整个替换文件的过程 TIP 都拉不起 Server。要拦的是已经装着的旧 TIP，所以只能用它已经认的这个名字，不能靠改 TSF。Local\ 只覆盖安装器所在的会话。 }
procedure HoldServerLaunchGate;
begin
  CreateMutex('Local\MetasequoiaImeServer.Launch{#MyEditionNameSuffix}');
end;

procedure StopImeProcesses;
var
  ServerDir: String;
begin
  HoldServerLaunchGate;
  ServerDir := ExpandConstant('{autopf}\{#MyEditionInstallDir}\server');
  { Watchdog 必须先停，否则它可能在升级或卸载期间重新启动 Server。}
  StopProcessesUnder(ServerDir, 'MetasequoiaImeWatchdog');
  { 然后是 Server、WinUI 设置窗口、承载面板的 MSIME.exe 或 msime-client-panels.exe 和 AI 助手拉起的 msime-mcp.exe：它们都在 server 目录里，也都不在 Server 的进程树里。}
  StopProcessesUnder(ServerDir, '');
end;

procedure DeleteWatchdogLogonTask;
var
  ResultCode: Integer;
begin
  { /F makes this idempotent when the task does not exist. }
  Exec(
    ExpandConstant('{sys}\schtasks.exe'),
    '/Delete /F /TN "{#MyWatchdogTaskName}"',
    '',
    SW_HIDE,
    ewWaitUntilTerminated,
    ResultCode
  );
end;

procedure EnsureImeUserDataDir;
var
  AppDataPath: String;
  ResultCode: Integer;
begin
  // [Dirs] 的 Permissions 只作用于目录本身；安装器以高完整性复制进去的资源和配置还带着高完整性标签和父目录继承来的 ACL，中完整性的 Server 与设置窗口改不动它们。给 Users 修改权限并降到中完整性。
  AppDataPath := GetDataDir('');
  ForceDirectories(AppDataPath);
  Exec(
    ExpandConstant('{sys}\icacls.exe'),
    '"' + AppDataPath + '" /grant *S-1-5-32-545:(OI)(CI)M /T /C /Q',
    '',
    SW_HIDE,
    ewWaitUntilTerminated,
    ResultCode
  );
  { 用户数据不能向全部应用包开放；移除旧预览包可能留下的递归授权，桌面用户权限和完整性标签保持原有规则。 }
  Exec(
    ExpandConstant('{sys}\icacls.exe'),
    '"' + AppDataPath + '" /remove:g *S-1-15-2-1 /T /C /Q',
    '',
    SW_HIDE,
    ewWaitUntilTerminated,
    ResultCode
  );
  Exec(
    ExpandConstant('{sys}\icacls.exe'),
    '"' + AppDataPath + '" /remove:g *S-1-15-2-2 /T /C /Q',
    '',
    SW_HIDE,
    ewWaitUntilTerminated,
    ResultCode
  );
  Exec(
    ExpandConstant('{sys}\icacls.exe'),
    '"' + AppDataPath + '" /setintegritylevel (OI)(CI)M /T /C /Q',
    '',
    SW_HIDE,
    ewWaitUntilTerminated,
    ResultCode
  );
end;

function CreateWatchdogLogonTask: Boolean;
var
  WatchdogPath: String;
  Params: String;
  ResultCode: Integer;
begin
  Result := False;
  ResultCode := -1;
  WatchdogPath := ExpandConstant(
    '{autopf}\{#MyEditionInstallDir}\server\{#MyWatchdogName}');
  { /F replaces the same fixed-name task during an upgrade. /IT keeps the
    task in the interactive user's session; LIMITED avoids an elevated token.
    schtasks splits the /TR value at its first space into program and arguments unless the program itself is quoted, so the Program Files path would become the program "C:\Program" with the rest as its arguments. The escaped inner quotes survive schtasks' own argument parsing and keep the path whole. }
  Params :=
    '/Create /F /TN "{#MyWatchdogTaskName}" /SC ONLOGON ' +
    '/RL LIMITED /IT /TR "\"' + WatchdogPath + '\""';
  if
    (not Exec(
      ExpandConstant('{sys}\schtasks.exe'),
      Params,
      '',
      SW_HIDE,
      ewWaitUntilTerminated,
      ResultCode
    )) or
    (ResultCode <> 0)
  then
  begin
    { 看门狗只是让 Server 在登录时就启动；没有这个任务，TSF 在第一次用到输入法时拉起 Server，Server 再带起看门狗。所以建不成任务不该让安装半途中止：后面的数据目录授权和迁移收尾必须照常执行。360、火绒这类安全软件拦截创建计划任务时，Exec 拿到的是“拒绝访问”（5）。 }
    Log('Creating the watchdog logon task failed: ' + IntToStr(ResultCode) + ' ' + SysErrorMessage(ResultCode));
    SuppressibleMsgBox(
      '没能创建开机自动启动任务（错误代码：' + IntToStr(ResultCode) + '）。' + #13#10#13#10 +
      '输入法已经装好，不影响使用：开机后第一次切换到 {#MyAppName} 时会自动启动。' + #13#10 +
      '如果装有安全软件，可能是它拦截了创建计划任务，放行后重新运行安装程序即可恢复开机启动。',
      mbInformation, MB_OK, IDOK);
    exit;
  end;
  Result := True;
end;

{ 登录任务的 Priority 默认是 7（Below normal），看门狗和它拉起的 Server 会一起被降级，任务默认
  还在 72 小时后强制结束。schtasks /Create 没有这两个参数，用 Task Scheduler 的 COM 接口从现有
  任务读出定义、改设置、再注册一次；COM 在 Win7 的 PowerShell 2.0 上就有，不经过任何文本编码。
  电池上是否启动是笔记本上的出厂行为，属于单独的产品决定，这里不动。 }
procedure ConfigureWatchdogLogonTask;
var
  Script: String;
  Params: String;
  ResultCode: Integer;
begin
  ResultCode := -1;
  Script :=
    '$ErrorActionPreference=''Stop''; ' +
    '$n=''{#MyWatchdogTaskName}''; ' +
    '$s=New-Object -ComObject Schedule.Service; ' +
    '$s.Connect(); ' +
    '$f=$s.GetFolder(''\''); ' +
    'function Get-Definition($name) { ' +
    '  try { return $f.GetTask($name).Definition } catch { return $null } }; ' +
    '$d=Get-Definition $n; ' +
    'if ($null -eq $d) { exit 1 }; ' +
    '$d.Settings.Priority=4; ' +
    '$d.Settings.ExecutionTimeLimit=''PT0S''; ' +
    '$registered=$false; ' +
    'try { $f.RegisterTaskDefinition($n,$d,6,$null,$null,3); $registered=$true } catch { }; ' +
    'if (-not $registered) { ' +
    '  if ($null -eq (Get-Definition $n)) { ' +
    '    try { $f.RegisterTaskDefinition($n,$d,6,$null,$null,3); $registered=$true } catch { } } }; ' +
    'if (-not $registered) { exit 1 }; ' +
    '$c=Get-Definition $n; ' +
    'if ($null -eq $c) { exit 1 }; ' +
    'if (($c.Settings.Priority -ne 4) -or ($c.Settings.ExecutionTimeLimit -ne ''PT0S'')) { exit 1 }';
  Params :=
    '-NoProfile -NonInteractive -ExecutionPolicy Bypass -Command "' + Script + '"';
  if
    (not {#ExecNativeSys}(
      ExpandConstant('{sys}\WindowsPowerShell\v1.0\powershell.exe'),
      Params,
      '',
      SW_HIDE,
      ewWaitUntilTerminated,
      ResultCode
    )) or
    (ResultCode <> 0)
  then
  begin
    { 任务已经建好、开机自启照常，只是还带着默认的降级设置；这不是装不装得上的问题，
      不能像创建失败那样打断安装，也不值得让用户做一个他做不了的动作，只记日志。
      这里不记 SysErrorMessage：脚本的退出码是我们自己定的 1，不是 Win32 错误码。 }
    Log('Configuring the watchdog logon task failed: ' + IntToStr(ResultCode));
  end;
end;

procedure TryDeleteTree(const Path: String);
begin
  { 忽略返回值：被占用文件保留，其他能删除的文件仍继续清理。}
  DelTree(Path, True, True, True);
end;

{ DataDir\helpcodes 里除 custom 子目录以外的条目：内置辅助码表是安装包的，每次完整安装重写；custom 放用户自己的辅助码表（Engine 和设置窗口先读状态根下的 helpcodes\custom，见 #10707），升级不得清掉。}
procedure CleanPackageHelpcodes(const HelpcodesPath: String);
var
  FindRec: TFindRec;
  ItemPath: String;
begin
  if FindFirst(AddBackslash(HelpcodesPath) + '*', FindRec) then
  begin
    try
      repeat
        if
          (FindRec.Name <> '.') and
          (FindRec.Name <> '..') and
          (CompareText(FindRec.Name, 'custom') <> 0)
        then
        begin
          ItemPath := AddBackslash(HelpcodesPath) + FindRec.Name;
          if (FindRec.Attributes and FILE_ATTRIBUTE_DIRECTORY) <> 0 then
            TryDeleteTree(ItemPath)
          else
            DeleteFile(ItemPath);
        end;
      until not FindNext(FindRec);
    finally
      FindClose(FindRec);
    end;
  end;
end;

procedure CleanAppDataExceptUserFiles;
var
  AppDataPath: String;
  FindRec: TFindRec;
  ItemPath: String;
begin
  AppDataPath := GetDataDir('');
  if not OwnsDataDir(AppDataPath) then
    exit;
  if not DirExists(AppDataPath) then
    exit;

  if FindFirst(AddBackslash(AppDataPath) + '*', FindRec) then
  begin
    try
      repeat
        if
          (FindRec.Name <> '.') and
          (FindRec.Name <> '..') and
          (not IsPreservedAppDataItem(FindRec.Name))
        then
        begin
          ItemPath := AddBackslash(AppDataPath) + FindRec.Name;
          if ((FindRec.Attributes and FILE_ATTRIBUTE_DIRECTORY) <> 0) and
            (CompareText(FindRec.Name, 'helpcodes') = 0) then
            CleanPackageHelpcodes(ItemPath)
          else if (FindRec.Attributes and FILE_ATTRIBUTE_DIRECTORY) <> 0 then
            TryDeleteTree(ItemPath)
          else
            DeleteFile(ItemPath);
        end;
      until not FindNext(FindRec);
    finally
      FindClose(FindRec);
    end;
  end;
end;

// 删除旧版本前先尝试删入口 DLL；仍被应用映射时整组依赖保留。系统目录交给原生
// PowerShell，避免 Inno 7 的 WOW64 重定向；卸载时占用文件仍按原规则排到重启删除。
procedure TryDeleteSystemVersionDirs(const Keep: String);
var
  ResultCode: Integer;
begin
  if not IsWin64 then
    exit;
  {#ExecNativeSys}(
    ExpandConstant('{sys}\WindowsPowerShell\v1.0\powershell.exe'),
    '-NoProfile -NonInteractive -ExecutionPolicy Bypass -Command "' +
    'if ([IntPtr]::Size -ne 8) { exit 3 }; ' +
    '$root = ''' + ExpandConstant('{#MySystemTipDir}') + '''; ' +
    '$keep = ''' + Keep + '''; ' +
    'if (-not (Test-Path -LiteralPath $root)) { exit 0 }; ' +
    'Get-ChildItem -LiteralPath $root -Filter ''msime_v*'' | Where-Object { $_.PSIsContainer } | ' +
    'Where-Object { $_.Name -ine $keep } | ForEach-Object { ' +
    '$tip = Join-Path $_.FullName ''MetasequoiaImeTsf.dll''; ' +
    'if (Test-Path -LiteralPath $tip) { try { [IO.File]::Delete($tip) } catch { return } }; ' +
    'Remove-Item -LiteralPath $_.FullName -Recurse -Force -ErrorAction SilentlyContinue }; ' +
    'if (($keep -eq '''') -and -not (Get-ChildItem -LiteralPath $root -Force)) { ' +
    'Remove-Item -LiteralPath $root -Force -ErrorAction SilentlyContinue }"',
    '',
    SW_HIDE,
    ewWaitUntilTerminated,
    ResultCode
  );
end;

procedure TryDeleteOldVersionDirs(const RootPath: String);
var
  FindRec: TFindRec;
  Directory, TipPath: String;
begin
  if FindFirst(AddBackslash(RootPath) + 'msime_v*', FindRec) then
  begin
    try
      repeat
        if
          ((FindRec.Attributes and FILE_ATTRIBUTE_DIRECTORY) <> 0) and
          (FindRec.Name <> '.') and
          (FindRec.Name <> '..') and
          (CompareText(FindRec.Name, VersionDirName) <> 0)
        then
        begin
          Directory := AddBackslash(RootPath) + FindRec.Name;
          TipPath := AddBackslash(Directory) + 'MetasequoiaImeTsf.dll';
          { 未加载的旧 TIP 删掉后不再有新调用；被映射的 TIP 保留全部延迟依赖。}
          if (not FileExists(TipPath)) or DeleteFile(TipPath) then
            TryDeleteTree(Directory);
        end;
      until not FindNext(FindRec);
    finally
      FindClose(FindRec);
    end;
  end;
end;

{ 删除本版本不再使用的数据目录 Directory。Keep 是要留下的目录，可以为空（新的数据目录可能就在旧目录里面——来源安装包递归删除整个旧目录，把刚迁过去的数据一起删掉了）。Keep 或另一个版本的数据目录落在 Directory 里面时不能递归删除整个目录，只删顶层里不包含它们的条目；Directory 落在另一个版本的数据目录里面（或就是它）时什么都不删。 }
procedure DeleteDataDir(const Directory, Keep: String);
var
  FindRec: TFindRec;
  ItemPath: String;
begin
  if OtherEditionDataDirAround(Directory) <> '' then
  begin
    Log('Keeping ' + Directory + ': it lies inside another edition''s data directory ' + OtherEditionDataDirAround(Directory) + '.');
    exit;
  end;
  if ((Keep = '') or (not IsPathInside(Keep, Directory))) and
    (OtherEditionDataDirWithin(Directory) = '') then
  begin
    TryDeleteTree(Directory);
    exit;
  end;
  Log('Removing the entries of ' + Directory + ' around the directories inside it that must stay.');
  if FindFirst(AddBackslash(Directory) + '*', FindRec) then
  begin
    try
      repeat
        if (FindRec.Name <> '.') and (FindRec.Name <> '..') then
        begin
          ItemPath := AddBackslash(Directory) + FindRec.Name;
          if ((Keep = '') or (not IsPathInside(Keep, ItemPath))) and
            (OtherEditionDataDirWithin(ItemPath) = '') then
          begin
            if (FindRec.Attributes and FILE_ATTRIBUTE_DIRECTORY) <> 0 then
              TryDeleteTree(ItemPath)
            else
              DeleteFile(ItemPath);
          end
          else
            Log('Keeping ' + ItemPath + '.');
        end;
      until not FindNext(FindRec);
    finally
      FindClose(FindRec);
    end;
  end;
end;

{ 迁移到新目录的条目：安装包条目由本次安装重新写入，所有权标记由 PrepareToInstall 另写，写入探针是 DataDirRejectionReason 的残留；runtime-options.json 记着旧目录的绝对路径，不带过去，Server 首次启动时会在新目录里重新生成（FirstRun.h）。}
function IsMigratedDataItem(const FileName: String): Boolean;
begin
  Result :=
    (not IsPackageAppDataItem(FileName)) and
    (CompareText(FileName, DataDirMarkerName) <> 0) and
    (CompareText(FileName, 'runtime-options.json') <> 0) and
    (CompareText(FileName, '.runtime-options-prepared') <> 0) and
    (CompareText(Copy(FileName, 1, 18), 'msime-write-probe-') <> 0);
end;

function RobocopySucceeded(const Params: String): Boolean;
var
  ResultCode: Integer;
begin
  ResultCode := -1;
  Result := Exec(
    ExpandConstant('{sys}\robocopy.exe'),
    Params + ' /COPY:DAT /R:2 /W:1 /NJH /NJS /NP /NFL /NDL',
    '',
    SW_HIDE,
    ewWaitUntilTerminated,
    ResultCode
  ) and (ResultCode >= 0) and (ResultCode < 8);
end;

{ 把 SourceDir 里的 *.txt 复制进 DataDir\helpcodes\custom，同名文件已在时不覆盖（/XC /XN /XO）。以前的版本只从资源目录 server\resources\helpcodes\custom 读自定义辅助码表，而 server 目录每次安装都整个删掉；数据目录换了位置时，旧 DataDir 的 helpcodes 是安装包条目、不随迁移带走。在删它们之前调用，搬不过来只记日志，不挡安装。}
procedure AdoptCustomHelpcodes(const SourceDir: String);
var
  TargetDir: String;
begin
  TargetDir := AddBackslash(GetDataDir('')) + 'helpcodes\custom';
  if (SourceDir = '') or (not DirExists(SourceDir)) or
    (CompareText(RemoveBackslashUnlessRoot(SourceDir), TargetDir) = 0) then
    exit;
  if not RobocopySucceeded('"' + RemoveBackslashUnlessRoot(SourceDir) + '" "' + TargetDir + '" *.txt /XC /XN /XO') then
    Log('Could not keep the custom helpcode tables in ' + SourceDir + '.');
end;

{ 与来源安装包一样是"移动"数据目录：旧目录里的全部用户状态搬到新目录，安装成功后旧目录被删除。但分两步做：这里只复制，原目录保持不动；删除推迟到 ssPostInstall 的最后（FinishDataDirMove），前面任何一步抛错都会在那之前中止，旧数据因此在任何半途失败后都还在。来源安装包直接使用破坏性的移动参数，主库可能先被移走而 WAL 或配置失败，两边都不剩完整状态。}
function MigrateUserDataDir(const OldDir, NewDir: String): String;
var
  FindRec: TFindRec;
  Source: String;
  Destination: String;
begin
  Result := '';
  DataDirMigrated := False;
  if (OldDir = '') or (CompareText(OldDir, NewDir) = 0) or
    (not DirExists(OldDir)) then
    exit;

  Log('Copying user data; the previous directory is kept until installation succeeds.');
  if not ForceDirectories(NewDir) then
  begin
    Result := '无法创建新的数据目录：' + NewDir;
    exit;
  end;

  if FindFirst(AddBackslash(OldDir) + '*', FindRec) then
  begin
    try
      repeat
        Source := AddBackslash(OldDir) + FindRec.Name;
        Destination := AddBackslash(NewDir) + FindRec.Name;
        { 新目录就在这一项里面（新目录是旧目录的子目录）时跳过：它不是用户数据，不能复制进自己。另一个版本的数据目录在这一项里面时也跳过：那是另一个版本的数据，不归本版本搬。}
        if (FindRec.Name <> '.') and (FindRec.Name <> '..') and
          IsMigratedDataItem(FindRec.Name) and
          (not IsPathInside(NewDir, Source)) and
          (OtherEditionDataDirWithin(Source) = '') then
        begin
          { 目标恰好就是旧目录或它的上级（旧目录是新目录的子目录且同名），复制会写进源头自身。}
          if IsPathInside(OldDir, Destination) then
          begin
            Result := '旧数据目录与新数据目录中的 ' + FindRec.Name + ' 位置冲突，安装已停止；原目录中的数据保持不变。请另选一个数据目录。';
            exit;
          end;
          if (FindRec.Attributes and FILE_ATTRIBUTE_DIRECTORY) <> 0 then
          begin
            if not RobocopySucceeded('"' + Source + '" "' + Destination + '" /E') then
            begin
              Result := '用户数据复制失败（' + FindRec.Name + '），安装已停止；原目录中的数据保持不变。请关闭相关程序并检查目标磁盘后重试。';
              exit;
            end;
          end
          else if not RobocopySucceeded('"' + OldDir + '" "' + NewDir + '" "' + FindRec.Name + '"') then
          begin
            Result := '用户数据复制失败（' + FindRec.Name + '），安装已停止；原目录中的数据保持不变。请关闭相关程序并检查目标磁盘后重试。';
            exit;
          end;
        end;
      until not FindNext(FindRec);
    finally
      FindClose(FindRec);
    end;
  end;
  DataDirMigrated := True;
end;

{ 安装全部成功后才删除旧目录，而且只删带所有权标记（或默认位置）的目录；新目录和另一个版本的数据目录在旧目录里面时由 DeleteDataDir 留下。}
procedure FinishDataDirMove;
var
  OldDir: String;
  NewDir: String;
begin
  if not DataDirMigrated then
    exit;
  OldDir := ResolvePreviousDataDir;
  NewDir := GetDataDir('');
  if (CompareText(OldDir, NewDir) = 0) or (not DirExists(OldDir)) or
    (not OwnsDataDir(OldDir)) then
    exit;
  Log('Removing the previous data directory after a successful move.');
  DeleteDataDir(OldDir, NewDir);
end;

function PrepareToInstall(var NeedsRestart: Boolean): String;
var
  MigrationError: String;
  DataDirError: String;
begin
  { 先锁定本次目录名，再清理能够释放的旧版本 DLL。}
  VersionDirName := GetVersionDir('');
#ifdef LightPackage
  DataDirError := LightPackageDataDirRejectionReason;
  if DataDirError <> '' then
  begin
    Result := DataDirError;
    exit;
  end;
#endif
  DataDirError := DataDirRejectionReason(GetDataDir(''));
  if DataDirError <> '' then
  begin
    Result := DataDirError;
    exit;
  end;
  { 在复制旧数据之前取得这个空目录的所有权。否则复制或后续安装失败会留下一个
    非空、无标记的半成品，下一次重试会按安全规则拒绝继续。}
  WriteDataDirMarker(GetDataDir(''));
  if not OwnsDataDir(GetDataDir('')) then
  begin
    Result := '无法写入数据目录所有权标记，请检查目录权限后重试。';
    exit;
  end;
  StopImeProcesses;
  MigrationError := MigrateUserDataDir(ResolvePreviousDataDir, GetDataDir(''));
  if MigrationError <> '' then
  begin
    Result := MigrationError;
    exit;
  end;
  { 用户自己的辅助码表在删 server 目录、清安装包条目之前搬进 DataDir\helpcodes\custom，轻量包也一样。}
  AdoptCustomHelpcodes(ExpandConstant('{autopf}\{#MyEditionInstallDir}\server\resources\helpcodes\custom'));
  if (ResolvePreviousDataDir <> '') and (CompareText(ResolvePreviousDataDir, RemoveBackslashUnlessRoot(GetDataDir(''))) <> 0) then
    AdoptCustomHelpcodes(AddBackslash(ResolvePreviousDataDir) + 'helpcodes\custom');
#ifndef LightPackage
  { 轻量包不带 app_data，只替换 Server/TSF。完整包先清掉安装包自己的条目，用户配置、皮肤、Server 状态和 helpcodes\custom 里用户自己的辅助码表保留。}
  CleanAppDataExceptUserFiles;
  { 轻量包不暂存 server 目录里的数据（resources 词库、候选释义、词书、粤拼注音笔画词库、重排模型，见 Prepare-PackageFiles.ps1 的 -Light 分支），整个删掉就只剩可执行文件，Server 启动时找不到词库直接退出，TIP 能组字却出不了候选。所以只有完整包先清空 server 目录，轻量包原地覆盖可执行文件和 DLL。}
  TryDeleteTree(ExpandConstant(
    '{autopf}\{#MyEditionInstallDir}\server'));
#endif
  TryDeleteOldVersionDirs(ExpandConstant(
    '{commonpf32}\{#MyEditionInstallDir}'));
  TryDeleteOldVersionDirs(ExpandConstant(
    '{autopf}\{#MyEditionInstallDir}'));
  TryDeleteSystemVersionDirs(VersionDirName);
  { 随后的 [Files] 与 ssPostInstall 会写入新 Server 和登录任务。}
  Result := '';
end;

procedure CurStepChanged(CurStep: TSetupStep);
begin
  if CurStep = ssPostInstall then
  begin
    WriteDataDirMarker(GetDataDir(''));
#ifndef LightPackage
    ApplyNetworkChoiceToUserConfig;
#endif
    if CreateWatchdogLogonTask then
      ConfigureWatchdogLogonTask;
    EnsureImeUserDataDir;
    RepairInputMethodForUser;
    { Last: every step above that can fail raises before this, so a failed install keeps the previous data directory. }
    FinishDataDirMove;
  end;
end;

{ 选了删除数据时，一并删掉不在数据目录里的本用户数据：%LOCALAPPDATA%\<本版本的用户目录>\account 存着设置应用的登录会话（含刷新令牌）和本机匿名账号的密钥，%LOCALAPPDATA%\<Tauri 标识> 和 %APPDATA%\<Tauri 标识> 是设置应用自己的目录：前者是 Tauri 的 app_local_data_dir（旧版本的登录会话、词库快照暂存和 WebView2 数据），后者是 Tauri 的 app_data_dir（语音页下载的本机语音识别模型 voice-models，动辄几百 MB）。用户目录里的其余内容（使用统计的安装 id 与事件队列）不动，用户目录空了才删。与数据目录一样只在本次卸载的 Windows 用户下。 }
procedure DeleteUserProfileData;
var
  UserDataDir: String;
begin
  UserDataDir := ExpandConstant('{localappdata}\{#MyEditionUserDataDir}');
  TryDeleteTree(UserDataDir + '\account');
  RemoveDir(UserDataDir);
  TryDeleteTree(ExpandConstant('{localappdata}\{#MyEditionTauriIdentifier}'));
  TryDeleteTree(ExpandConstant('{userappdata}\{#MyEditionTauriIdentifier}'));
end;

{ 卸载程序的命令行里有没有 Name 这个开关（不分大小写）。 }
function UninstallSwitchGiven(const Name: String): Boolean;
var
  Index: Integer;
begin
  Result := False;
  for Index := 1 to ParamCount do
    if CompareText(ParamStr(Index), Name) = 0 then
      Result := True;
end;

{ 卸载默认保留词库、学习记录和设置，重新安装后接着用，与 macOS 设置里卸载的默认一致（packages/ui/src/settings/uninstall-section.tsx）。/REMOVEDATA 连数据目录一起删，/KEEPDATA 保留，两个都给时保留。静默卸载（winget、Scoop、Chocolatey 都用 /VERYSILENT）不带开关时保留，不能停在看不见的对话框上；交互卸载不带开关时问一次，默认按钮是「否」。数据目录不归本安装器管（OwnsDataDir 为假）时本来就不删，也就不问。服务密钥在数据目录的 preferences.json 里，随数据目录一起留下或删除；本机登录的账号不在数据目录里，选了删除时由 DeleteUserProfileData 一并删掉。 }
procedure DecideUserDataRemoval;
var
  DataDir: String;
  ReinstallHint: String;
begin
  DataDir := ResolvePreviousDataDir;
  { HKLM 的 DataDir 在卸载时删掉，重新安装只会自动接上默认位置；自定义位置要在「选择数据位置」里重新选（带所有权标记的非空目录会被接受），提示里写明，免得用户以为数据丢了。 }
  if CompareText(DataDir, ExpandConstant('{localappdata}\{#MyEditionInstallDir}')) = 0 then
    ReinstallHint := '选择「否」保留数据目录，重新安装后自动接着用：'
  else
    ReinstallHint := '选择「否」保留数据目录。它不在默认位置，重新安装时请在「选择数据位置」一步重新选它（或给安装包加 /DATADIR=），才能接着用：';
  if (not OwnsDataDir(DataDir)) or UninstallSwitchGiven('/KEEPDATA') then
    RemoveUserDataOnUninstall := False
  else if UninstallSwitchGiven('/REMOVEDATA') then
    RemoveUserDataOnUninstall := True
  else if UninstallSilent then
    RemoveUserDataOnUninstall := False
  else
    RemoveUserDataOnUninstall := SuppressibleMsgBox(
      '是否同时删除词库、学习记录和设置？' + #13#10#13#10 +
      ReinstallHint + #13#10 +
      '   ' + DataDir + #13#10#13#10 +
      '选择「是」将永久删除其中自己加的词、学习记录、设置、皮肤、剪贴板历史，以及语音、翻译和 AI 服务的密钥，并退出本机登录的水杉账号。',
      mbConfirmation, MB_YESNO or MB_DEFBUTTON2, IDNO) = IDYES;
  if RemoveUserDataOnUninstall then
    Log('Removing the data directory ' + DataDir + ' on uninstall.')
  else
    Log('Keeping the data directory ' + DataDir + '.');
end;

procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
begin
  if CurUninstallStep = usUninstall then
  begin
    DecideUserDataRemoval;
    DeleteWatchdogLogonTask;
    StopImeProcesses;
  end
  else if CurUninstallStep = usPostUninstall then
  begin
    { Both TSF DLLs have been unregistered by now. DllUnregisterServer removes the language profile but, like the SampleIME code it came from, never calls ITfInputProcessorProfiles::Unregister, so the TIP key and its category entries stay behind; remove them from both registry views. }
    { 只在卸载清掉本版本的兼容名称记录，升级重新注册时保留。 }
    if IsWin64 then
    begin
      RegDeleteValue(HKLM64, '{#MyEditionRegistryKey}', 'GameCompatProfileName');
      RegDeleteKeyIncludingSubkeys(HKLM64, '{#MyTipKey}');
    end
    else
      RegDeleteValue(HKLM32, '{#MyEditionRegistryKey}', 'GameCompatProfileName');
    RegDeleteKeyIncludingSubkeys(HKLM32, '{#MyTipKey}');
    TryDeleteTree(ExpandConstant(
      '{autopf}\{#MyEditionInstallDir}\server'));
    if VersionDirName <> '' then
    begin
      TryDeleteTree(ExpandConstant(
        '{commonpf32}\{#MyEditionInstallDir}\' + VersionDirName));
      TryDeleteTree(ExpandConstant(
        '{autopf}\{#MyEditionInstallDir}\' + VersionDirName));
    end;
    TryDeleteTree(ExpandConstant('{commonpf32}\{#MyEditionInstallDir}'));
    TryDeleteTree(ExpandConstant('{autopf}\{#MyEditionInstallDir}'));
    TryDeleteSystemVersionDirs('');
    { 用 InitializeUninstall 缓存的路径：此时注册表里的 DataDir 已被删除。只有用户选了删除（DecideUserDataRemoval）才删。}
    if RemoveUserDataOnUninstall and OwnsDataDir(ResolvePreviousDataDir) then
      DeleteDataDir(ResolvePreviousDataDir, '');
    if RemoveUserDataOnUninstall then
      DeleteUserProfileData;
  end;
end;
