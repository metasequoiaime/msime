[CmdletBinding()]
param(
    [string]$TargetVersion = (Get-Content -LiteralPath (Join-Path (Split-Path -Parent $PSScriptRoot) 'version.txt') -TotalCount 1).Trim(),
    # This script lives in platforms/windows/installer; resolve the repository
    # root rather than treating platforms/windows as the repository.
    [string]$RepoRoot = (Split-Path -Parent (Split-Path -Parent (Split-Path -Parent $PSScriptRoot))),
    # Component paths are relative to RepoRoot and default to the consolidated layout.
    # Historical or custom layouts remain available through explicit overrides.
    [string]$TsfDirectory = 'windows',
    [string]$ServerDirectory = 'server',
    # The helpcode tables, one flat directory; only its *.txt tables are staged, and its notices go into THIRD_PARTY_NOTICES.txt through Collect-Notices.ps1.
    [string]$HelpCodeDirectory = 'resources/helpcodes',
    [string]$ServerReleaseDirectory = '',
    # Native WinUI 3 settings binary; relative overrides are resolved against RepoRoot.
    [string]$DesktopExecutable = 'target/windows-full/x64/bin/msime-client-settings.exe',
    # Optional shared Tauri panel shell. The normal consolidated build stages it beside the Server.
    [string]$DesktopPreviewExecutable = '',
    # Exact files from resources/desktop-dictionary.lock.json; full packages only.
    [string]$DesktopResourcesDirectory = 'target/desktop-resources',
    [string]$Tsf32ReleaseDirectory = '',
    [string]$Tsf64ReleaseDirectory = '',
    # Build-Client.ps1 的 Arm64X TIP 和它原生那一半导入的 ARM64 宿主 DLL；安装器只在 Windows on Arm 上用它们代替 64 位 TIP。
    [string]$TsfArm64ReleaseDirectory = '',
    # Build-Client.ps1 -Arm64Dependencies 编出的原生 ARM64 Server 一侧（缺省 target/windows-<edition>/arm64/server-bin），暂存到 server_exe_arm64，安装器在 Windows on Arm 上用它代替 server_exe 里的 x64 程序。目录不存在时不暂存，Windows on Arm 上照旧装 x64 的 Server；设置 MSIME_REQUIRE_ARM64_SERVER=1 时缺了就失败（发布构建）。
    [string]$ServerArm64ReleaseDirectory = '',
    # THIRD_PARTY_NOTICES.txt used to sit next to the tip's sources. In the consolidated repository
    # the notice covers the whole product and lives at the root, one level above windows/, so where
    # to read it is no longer answered by where the tip is.
    [string]$NoticesDirectory = '.',
    # The on-device speech runtime from scripts/fetch_voice_runtime.py --platform windows-x64; relative paths are resolved against RepoRoot. Used when the Server output does not already carry it.
    [string]$VoiceRuntimeDirectory = 'target/voice-runtime/windows-x64',
    # 产品版本（shared/contracts/editions.json 里有 Windows 段的 id）。决定从哪个构建目录取文件（full 是 target/windows-full，其他版本是 target/windows-<id>）、host DLL 的名字、按哪份资源锁校验词库、带哪些语言词库，以及 Server 目录里版本声明写哪个版本。缺省是 full。
    [ValidatePattern('^[a-z][a-z0-9]*$')][string]$Edition = 'full',
    [ValidateSet('', 'x64', 'x86')][string]$Windows7Architecture = '',
    # 独立暂存目录让 Win7 包与现代包可同时保留，不修改另一份已准备的安装文件。
    [string]$PackageDirectory = '',
    [switch]$Light,
    # 本机安装（Invoke-LocalInstall.ps1 不带 -Arm64）配合 Build-Client.ps1 -SkipArm64：不暂存 Arm64X TIP，也不暂存原生 ARM64 Server。msime_setup.iss 看到没有 tsf_dll\arm64 就在 Windows on Arm 上拒绝安装。
    [switch]$SkipArm64
)

$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest

if ($TargetVersion -notmatch '^[0-9][0-9A-Za-z.+-]*$') {
    throw "Invalid installer version: $TargetVersion"
}

if ($PackageDirectory -eq '') {
    $PackageDirectory = if ($Windows7Architecture -ne '') { Join-Path $RepoRoot "target/windows7-package/$Edition/$Windows7Architecture" } else { $PSScriptRoot }
}
if (-not [IO.Path]::IsPathRooted($PackageDirectory)) { throw 'PackageDirectory 必须是绝对目录' }
if ($Windows7Architecture -ne '') {
    $win7Build = "target/windows7-$Edition"
    $ServerReleaseDirectory = "$win7Build/$Windows7Architecture/runtime"
    $DesktopExecutable = "$ServerReleaseDirectory/msime-client-settings-win7.exe"
    $DesktopPreviewExecutable = "$ServerReleaseDirectory/msime-client-panels-win7.exe"
    $Tsf32ReleaseDirectory = "$win7Build/x86/runtime"
    $Tsf64ReleaseDirectory = "$win7Build/x64/runtime"
}

$editionTable = Get-Content -LiteralPath (Join-Path $RepoRoot 'shared/contracts/editions.json') -Raw -Encoding UTF8 | ConvertFrom-Json
$editionEntry = @($editionTable.editions | Where-Object { $_.id -ceq $Edition -and $null -ne $_.platforms.windows })
if ($editionEntry.Count -ne 1) {
    throw "版本 $Edition 在 shared/contracts/editions.json 里没有 Windows 标识"
}
$hostDllName = [string]$editionEntry[0].platforms.windows.host_dll
$tipHostDllName = [IO.Path]::GetFileNameWithoutExtension($hostDllName) + '_tip.dll'
$defaultScheme = [string]$editionEntry[0].default_scheme
# 现代 Windows 包把可选的日文和五笔资源放到共享资源包目录；日文版与五笔版的默认方案必须随包可用，Win7 宿主没有这套资源包入口，继续带完整词库。
$omitOnDemandNames = @()
if ($Windows7Architecture -eq '') {
    if ($defaultScheme -ne 'japanese') {
        $omitOnDemandNames += @('msime-japanese.dat', 'msime-mozc_dictionary_oss_README.txt', 'msime-mozc_LICENSE.txt')
    }
    if ($defaultScheme -ne 'wubi') {
        $omitOnDemandNames += 'msime-wubi.db'
    }
}
# full 的资源锁是原文件本身，其他版本的是 scripts/editions.py gen-locks 生成的子集（与 client-core 的 Edition::resource_lock 一致）。
$resourceLock = if ($Edition -eq 'full') {
    Join-Path $RepoRoot 'resources/desktop-dictionary.lock.json'
} else {
    Join-Path $RepoRoot "resources/editions/$Edition.lock.json"
}
$languageDictionaryNames = @($editionEntry[0].language_dictionaries)
# 现代 Windows 包把语言词库也放到共享资源包目录；设备验收和需要完整内置词库的构建通过 MSIME_REQUIRE_LANGUAGE_DICTIONARIES=1 明确保留它们。Win7 宿主没有资源包入口，继续带齐。
$omitLanguageDictionaries = $Windows7Architecture -eq '' -and $env:MSIME_REQUIRE_LANGUAGE_DICTIONARIES -ne '1'
# 落定重排模型（settled-model）和手写模型（Zinnia handwriting-zh_CN.model）不进安装包：设置应用按 resources/settled-model.lock.json 和 resources/handwriting-model.lock.json 把它们下载到 DataDir\resource-packs（手写模型连同它的 LGPL-2.1 许可证一起下载）。
# 非英文离线释义（offline-glosses/zh-<语言>.db）按中文候选查释义，只给提供中文方案的版本（版本表 features.offline_glosses，scripts/test-editions.py 检查它等于版本是否提供中文方案）。日文、越南文和藏文版不装。
$editionOfflineGlosses = [bool]$editionEntry[0].features.offline_glosses
$editionBuild = "target/windows-$Edition"
if ($Windows7Architecture -eq '' -and -not $PSBoundParameters.ContainsKey('DesktopExecutable')) {
    $DesktopExecutable = "$editionBuild/x64/bin/msime-client-settings.exe"
}

function Test-PackageTestArtifact {
    param([Parameter(Mandatory)][string]$BaseName)
    # Client CMake tests use windows-*; the other patterns cover the remaining test executables.
    # Production entry points use MetasequoiaIme* or msime-client-* names.
    return $BaseName -like '*Tests' -or $BaseName -like 'test_*' -or $BaseName -like 'windows-*' -or $BaseName -like 'windows7-*'
}

function Assert-PathExists {
    param([Parameter(Mandatory)][string]$LiteralPath, [Parameter(Mandatory)][string]$Description)
    if (-not (Test-Path -LiteralPath $LiteralPath)) {
        throw "$Description 不存在：$LiteralPath"
    }
}

function Copy-DirectoryContents {
    param([Parameter(Mandatory)][string]$Source, [Parameter(Mandatory)][string]$Destination)
    Assert-PathExists -LiteralPath $Source -Description '源目录'
    New-Item -ItemType Directory -Path $Destination -Force | Out-Null
    Get-ChildItem -LiteralPath $Source -Force | Copy-Item -Destination $Destination -Recurse -Force
}

function Reset-Directory {
    param([Parameter(Mandatory)][string]$LiteralPath)
    if (Test-Path -LiteralPath $LiteralPath) {
        Remove-Item -LiteralPath $LiteralPath -Recurse -Force
    }
    New-Item -ItemType Directory -Path $LiteralPath -Force | Out-Null
}

$serverRelease = Join-Path $RepoRoot (Join-Path $ServerDirectory 'build-release\bin\Release')
if ($ServerReleaseDirectory) { $serverRelease = Join-Path $RepoRoot $ServerReleaseDirectory }
$clientNativeBin = Join-Path $RepoRoot "$editionBuild\x64\bin"
if (-not $ServerReleaseDirectory -and (Test-Path -LiteralPath $clientNativeBin -PathType Container)) {
    $serverRelease = $clientNativeBin
}
$stagedDesktop = Join-Path $serverRelease 'msime-client-settings.exe'
$desktopSource = if (-not $PSBoundParameters.ContainsKey('DesktopExecutable') -and
    (Test-Path -LiteralPath $stagedDesktop -PathType Leaf)) {
    $stagedDesktop
} elseif ([IO.Path]::IsPathRooted($DesktopExecutable)) {
    $DesktopExecutable
} else {
    Join-Path $RepoRoot $DesktopExecutable
}
$previewSource = $null
if ($DesktopPreviewExecutable) {
    $previewSource = if ([IO.Path]::IsPathRooted($DesktopPreviewExecutable)) {
        $DesktopPreviewExecutable
    } else {
        Join-Path $RepoRoot $DesktopPreviewExecutable
    }
} else {
    $stagedPreview = Join-Path $serverRelease 'MSIME.exe'
    if (Test-Path -LiteralPath $stagedPreview -PathType Leaf) { $previewSource = $stagedPreview }
}
$mcpRelease = Join-Path $serverRelease 'msime-mcp.exe'
if (-not $Tsf32ReleaseDirectory -and (Test-Path -LiteralPath (Join-Path $RepoRoot "$editionBuild/x86/bin") -PathType Container)) {
    $Tsf32ReleaseDirectory = "$editionBuild/x86/bin"
}
if (-not $Tsf64ReleaseDirectory -and (Test-Path -LiteralPath $clientNativeBin -PathType Container)) {
    $Tsf64ReleaseDirectory = "$editionBuild/x64/bin"
}
$tsf32Release = Join-Path $RepoRoot (Join-Path $TsfDirectory 'build32-release\Release\MetasequoiaImeTsf.dll')
$tsf64Release = Join-Path $RepoRoot (Join-Path $TsfDirectory 'build64-release\Release\MetasequoiaImeTsf.dll')
$tsf32Pdb = Join-Path $RepoRoot (Join-Path $TsfDirectory 'build32-release\Release\MetasequoiaImeTsf.pdb')
$tsf64Pdb = Join-Path $RepoRoot (Join-Path $TsfDirectory 'build64-release\Release\MetasequoiaImeTsf.pdb')
if ($Tsf32ReleaseDirectory) {
    $tsf32Release = Join-Path (Join-Path $RepoRoot $Tsf32ReleaseDirectory) 'MetasequoiaImeTsf.dll'
    $tsf32Pdb = Join-Path (Join-Path $RepoRoot $Tsf32ReleaseDirectory) 'MetasequoiaImeTsf.pdb'
}
if ($Tsf64ReleaseDirectory) {
    $tsf64Release = Join-Path (Join-Path $RepoRoot $Tsf64ReleaseDirectory) 'MetasequoiaImeTsf.dll'
    $tsf64Pdb = Join-Path (Join-Path $RepoRoot $Tsf64ReleaseDirectory) 'MetasequoiaImeTsf.pdb'
}
if (-not $TsfArm64ReleaseDirectory) { $TsfArm64ReleaseDirectory = "$editionBuild/arm64/bin" }
$tsfArm64Directory = Join-Path $RepoRoot $TsfArm64ReleaseDirectory
$tsfArm64Release = Join-Path $tsfArm64Directory 'MetasequoiaImeTsf.dll'
$tsfArm64Pdb = Join-Path $tsfArm64Directory 'MetasequoiaImeTsf.pdb'
$arm64HostDllName = [IO.Path]::GetFileNameWithoutExtension($hostDllName) + '_arm64.dll'
$tsfArm64Host = Join-Path $tsfArm64Directory $arm64HostDllName
$werHelperName = 'MetasequoiaImeCrashWer.dll'
$tsf32WerHelper = Join-Path (Split-Path -Parent $tsf32Release) $werHelperName
$tsf64WerHelper = Join-Path (Split-Path -Parent $tsf64Release) $werHelperName
$tsfArm64WerHelper = Join-Path $tsfArm64Directory $werHelperName
$serverArm64Release = $null
if ($SkipArm64 -and ($Windows7Architecture -ne '' -or $ServerArm64ReleaseDirectory -or $TsfArm64ReleaseDirectory -ne "$editionBuild/arm64/bin" -or $env:MSIME_REQUIRE_ARM64_SERVER -eq '1')) {
    throw 'SkipArm64 只用于现代包的本机安装，不能与 ARM64 输出目录、MSIME_REQUIRE_ARM64_SERVER 或 Win7 包同用'
}
if ($Windows7Architecture -eq '' -and -not $SkipArm64) {
    $serverArm64Candidate = Join-Path $RepoRoot $(if ($ServerArm64ReleaseDirectory) { $ServerArm64ReleaseDirectory } else { "$editionBuild/arm64/server-bin" })
    if (Test-Path -LiteralPath $serverArm64Candidate -PathType Container) {
        $serverArm64Release = $serverArm64Candidate
    } elseif ($ServerArm64ReleaseDirectory -or $env:MSIME_REQUIRE_ARM64_SERVER -eq '1') {
        throw "缺少原生 ARM64 的 Server 输出目录，请用 Build-Client.ps1 -Arm64Dependencies 构建：$serverArm64Candidate"
    }
}
$tsf32Host = Join-Path (Split-Path -Parent $tsf32Release) $hostDllName
$tsf64Host = Join-Path (Split-Path -Parent $tsf64Release) $hostDllName
$tsf32TipHost = Join-Path (Split-Path -Parent $tsf32Release) $tipHostDllName
$tsf64TipHost = Join-Path (Split-Path -Parent $tsf64Release) $tipHostDllName
$factoryConfig = Join-Path $PSScriptRoot 'config.default.toml'
$iconSource = Join-Path $PSScriptRoot 'assets\icons'
$audioSource = Join-Path $PSScriptRoot 'assets\audios'
$helpcodeSource = Join-Path $RepoRoot $HelpCodeDirectory
# 品牌标识。这个目录只放 ServerResources.rc 要编译进 Server 的那一个图标。
# 语言栏与工具栏的状态图标不在这里：它们在 tsf/assets 下，由 MetasequoiaIME.rc 编进 TSF DLL，
# 运行时走 MAKEINTRESOURCE。这里曾经有它们的一份逐字节副本，随包装到用户磁盘、且因为
# uninsneveruninstall 连卸载都不清除，而没有任何代码从磁盘读图标。
$appIcon = Join-Path $iconSource 'msime.ico'
# Invoke-LocalInstall.ps1 传来的是已经解析好的绝对路径；不判断就接在 RepoRoot 后面，会拼出 E:\repo\D:\... 这样不存在的路径。
$noticeRoot = if ([IO.Path]::IsPathRooted($NoticesDirectory)) { $NoticesDirectory } else { Join-Path $RepoRoot $NoticesDirectory }
$thirdPartyNotices = Join-Path $noticeRoot 'THIRD_PARTY_NOTICES.txt'
$collectedNotices = Join-Path $RepoRoot 'target/windows-notices/THIRD_PARTY_NOTICES.txt'
if (-not $PSBoundParameters.ContainsKey('NoticesDirectory') -and
    (Test-Path -LiteralPath $collectedNotices -PathType Leaf)) {
    $thirdPartyNotices = $collectedNotices
}
$license = Join-Path $RepoRoot 'LICENSE'
$resourceSource = if ([IO.Path]::IsPathRooted($DesktopResourcesDirectory)) {
    $DesktopResourcesDirectory
} else { Join-Path $RepoRoot $DesktopResourcesDirectory }
$englishDb = Join-Path $resourceSource 'msime-english.db'

Assert-PathExists -LiteralPath $RepoRoot -Description '源码仓库根目录'
if (-not (Test-Path -LiteralPath $desktopSource -PathType Leaf)) {
    throw "缺少 WinUI 3 设置窗口，请先构建或通过 -DesktopExecutable 指定：$desktopSource"
}
if ($DesktopPreviewExecutable -and -not (Test-Path -LiteralPath $previewSource -PathType Leaf)) {
    throw "缺少 Tauri 面板外壳，请先构建或通过 -DesktopPreviewExecutable 指定：$previewSource"
}
Assert-PathExists -LiteralPath $serverRelease -Description 'Server Release 输出目录'
Assert-PathExists -LiteralPath (Join-Path $serverRelease 'MetasequoiaImeWatchdog.exe') -Description 'Watchdog Release EXE'
Assert-PathExists -LiteralPath $mcpRelease -Description 'MCP 服务程序 Release EXE'
# 现代包的原生面板宿主（Build-Client.ps1 用 panels/win7 的源码编出的 msime-client-panels.exe）随 Server 输出整体复制。缺了它，MSIME_WINDOWS_PANEL_HOST=native 的机器上托盘和设置里的面板入口全都不可用，所以在替换旧暂存之前就拒绝。Win7 包用自己的 msime-client-panels-win7.exe。
if ($Windows7Architecture -eq '') {
    Assert-PathExists -LiteralPath (Join-Path $serverRelease 'msime-client-panels.exe') -Description '原生面板宿主 msime-client-panels.exe'
}
Assert-PathExists -LiteralPath $tsf32Release -Description '32 位 TSF Release DLL'
Assert-PathExists -LiteralPath $tsf32WerHelper -Description '32 位 TSF 的 WER helper'
if ($Windows7Architecture -ne 'x86') {
    Assert-PathExists -LiteralPath $tsf64Release -Description '64 位 TSF Release DLL'
    Assert-PathExists -LiteralPath $tsf64WerHelper -Description '64 位 TSF 的 WER helper'
}
if ($Windows7Architecture -eq '') {
Assert-PathExists -LiteralPath $tsf32Pdb -Description '32 位 TSF Release PDB'
Assert-PathExists -LiteralPath $tsf64Pdb -Description '64 位 TSF Release PDB'
if (-not $SkipArm64) {
Assert-PathExists -LiteralPath $tsfArm64Release -Description 'Arm64X TSF Release DLL'
Assert-PathExists -LiteralPath $tsfArm64Pdb -Description 'Arm64X TSF Release PDB'
Assert-PathExists -LiteralPath $tsfArm64Host -Description "Arm64X TSF 的 $arm64HostDllName"
Assert-PathExists -LiteralPath $tsfArm64WerHelper -Description 'Arm64X TSF 的 WER helper'
}
}
foreach ($hostDll in @($tsf32Host) + @($(if ($Windows7Architecture -ne 'x86') { $tsf64Host }))) {
    if (-not (Test-Path -LiteralPath $hostDll -PathType Leaf)) {
        throw "缺少对应架构 TSF 的 $hostDllName"
    }
}
if ($Windows7Architecture -eq '') {
    foreach ($hostDll in @($tsf32TipHost, $tsf64TipHost)) {
        if (-not (Test-Path -LiteralPath $hostDll -PathType Leaf)) {
            throw "缺少对应架构 TSF 的 $tipHostDllName"
        }
    }
}
# TIP 的运行时 DLL。x86 输出目录里只有 32 位 TIP 的构建产物、它的宿主 DLL 和 Copy-RuntimeDependencies.ps1 放进去的 vcpkg DLL，所以其中其他 DLL 都是 TIP 的依赖。x64 输出目录与 Server、自包含的 WinUI 设置程序和语音运行时共用，整个复制会在 64 位 TIP 旁边多放一份 Windows App SDK 和 onnxruntime/sherpa；两个前缀装的是同一份 vcpkg 清单，所以 64 位 TIP 取 32 位 TIP 旁边那些名字，每一个都必须在它旁边存在。
# 别的版本的宿主 DLL 永远不是本版本 TIP 的依赖。
$editionHostDllNames = @($editionTable.editions | Where-Object { $null -ne $_.platforms.windows } | ForEach-Object {
    $name = [string]$_.platforms.windows.host_dll
    $name
    [IO.Path]::GetFileNameWithoutExtension($name) + '_tip.dll'
})
$tsf32Dependencies = @(); $tsf64Dependencies = @()
if ($Windows7Architecture -eq '') {
$tsf32Dependencies = @(
    Get-ChildItem -LiteralPath (Split-Path -Parent $tsf32Release) -File -Filter '*.dll' |
        Where-Object { $_.Name -notin (@('MetasequoiaImeTsf.dll') + $editionHostDllNames) } |
        ForEach-Object FullName
)
$tsf64Dependencies = @(
    foreach ($dependency in $tsf32Dependencies) {
        $candidate = Join-Path (Split-Path -Parent $tsf64Release) (Split-Path -Leaf $dependency)
        if (-not (Test-Path -LiteralPath $candidate -PathType Leaf)) {
            throw "64 位 TSF 旁缺少运行时依赖 $(Split-Path -Leaf $dependency)（32 位 TSF 旁有它）：$candidate"
        }
        $candidate
    }
)
}
# 安装器从 tsf_dll\64 那一份把 x64 普通宿主、TSF 静态 CRT 宿主和这些依赖装进 Server 目录，包里只存一份；Server 输出里同名却内容不同的文件会被它悄悄替换，所以在替换任何旧的暂存内容之前就在这里拒绝。
foreach ($shared in @($(if ($Windows7Architecture -eq 'x86') { $tsf32Host } else { $tsf64Host })) +
    @($(if ($Windows7Architecture -eq '') { $tsf64TipHost })) + $tsf64Dependencies) {
    $serverCopy = Join-Path $serverRelease (Split-Path -Leaf $shared)
    if ((Test-Path -LiteralPath $serverCopy -PathType Leaf) -and
        (Get-FileHash -LiteralPath $serverCopy).Hash -ne (Get-FileHash -LiteralPath $shared).Hash) {
        throw "Server 输出里的 $(Split-Path -Leaf $shared) 与 64 位 TSF 旁的同名文件不同：$serverCopy"
    }
}
# The self-contained Windows App SDK copies its own runtime executables beside the WinUI settings app, and Microsoft ships them without symbols; they are packaged, but no PDB is expected for them.
$windowsAppSdkExecutables = @('RestartAgent')
$serverExecutables = @(
    Get-ChildItem -LiteralPath $serverRelease -Recurse -File -Filter '*.exe' |
        Where-Object {
            -not (Test-PackageTestArtifact -BaseName $_.BaseName) -and
                $windowsAppSdkExecutables -notcontains $_.BaseName
        }
)
$missingServerPdb = @(
    $serverExecutables |
        Where-Object {
            -not (Test-Path -LiteralPath (Join-Path $_.DirectoryName "$($_.BaseName).pdb"))
        } |
        ForEach-Object { Join-Path $_.DirectoryName "$($_.BaseName).pdb" }
)
if ($Windows7Architecture -eq '' -and $missingServerPdb.Count -gt 0) {
    throw "Server Release 缺少同名 PDB：$($missingServerPdb -join ', ')"
}
# 原生 ARM64 的 Server 一侧要与 x64 那一份对得上：同一组入口程序、各自的同名 PDB、版本表里名字的宿主 DLL，以及完整的本地语音识别运行时。在替换任何旧暂存之前检查。
$voiceRuntimeLibraries = @('sherpa-onnx-c-api.dll', 'onnxruntime.dll', 'onnxruntime_providers_shared.dll')
if ($null -ne $serverArm64Release) {
    foreach ($name in @('MetasequoiaImeServer.exe', 'MetasequoiaImeWatchdog.exe', 'msime-client-prepare.exe', 'msime-mcp.exe',
            'msime-client-settings.exe', 'MSIME.exe', 'msime-client-panels.exe', $hostDllName) + $voiceRuntimeLibraries) {
        Assert-PathExists -LiteralPath (Join-Path $serverArm64Release $name) -Description "ARM64 Server 输出里的 $name"
    }
    $missingArm64Pdb = @(
        Get-ChildItem -LiteralPath $serverArm64Release -Recurse -File -Filter '*.exe' |
            Where-Object { -not (Test-PackageTestArtifact -BaseName $_.BaseName) -and $windowsAppSdkExecutables -notcontains $_.BaseName } |
            Where-Object { -not (Test-Path -LiteralPath (Join-Path $_.DirectoryName "$($_.BaseName).pdb")) } |
            ForEach-Object { Join-Path $_.DirectoryName "$($_.BaseName).pdb" }
    )
    if ($missingArm64Pdb.Count -gt 0) {
        throw "ARM64 Server 输出缺少同名 PDB：$($missingArm64Pdb -join ', ')"
    }
}
Assert-PathExists -LiteralPath $appIcon -Description '应用图标'
Assert-PathExists -LiteralPath $thirdPartyNotices -Description '第三方声明 THIRD_PARTY_NOTICES.txt'
Assert-PathExists -LiteralPath $license -Description '许可证 LICENSE'

$desktopResources = @()
if (-not $Light) {
    # Check pinned bytes before staging reads them.
    $verifiedDesktopResources = @(& (Join-Path $PSScriptRoot 'Get-VerifiedDesktopResources.ps1') `
        -SourceDirectory $resourceSource `
        -ManifestPath $resourceLock)
    $desktopResources = @($verifiedDesktopResources | Where-Object {
        (Split-Path -Leaf $_) -notin $omitOnDemandNames
    })
    Assert-PathExists -LiteralPath $factoryConfig -Description '出厂配置 default_config\config.default.toml'
    Assert-PathExists -LiteralPath $helpcodeSource -Description '辅助码目录'
    if (-not (Get-ChildItem -LiteralPath $helpcodeSource -File -Filter '*.txt')) {
        throw "辅助码目录中没有码表：$helpcodeSource"
    }
    Assert-PathExists -LiteralPath $englishDb -Description '英文词库数据库 msime-english.db'
    python -c @"
import sqlite3, sys
cols = list(sqlite3.connect(sys.argv[1]).execute('PRAGMA table_info(english_words)'))
names = {row[1] for row in cols}
pk = [row[1] for row in cols if row[5] > 0]
if 'weight' not in names or pk != ['word', 'display']:
    raise SystemExit('msime-english.db schema is stale; rebuild with weight and PRIMARY KEY(word, display)')
"@ $englishDb
    if ($LASTEXITCODE -ne 0) {
        throw "英文词库数据库 schema 检查失败：$englishDb"
    }
    # Validate source content before any existing package staging is removed.
    $defaultConfig = Get-Content -LiteralPath $factoryConfig -Raw -Encoding UTF8
    if ($defaultConfig -notmatch '(?m)^schema\s*=\s*"quanpin"\s*$') {
        throw '出厂配置的 input.schema 必须是 quanpin。'
    }
    if ($defaultConfig -notmatch '(?m)^theme_mode\s*=\s*"system"\s*$') {
        throw '出厂配置的 appearance.theme_mode 必须是 system。'
    }
    if ($defaultConfig -match '(?m)^diagnostic_log\s*=\s*true\s*$') {
        throw '出厂配置不应默认打开 diagnostic_log。'
    }
    $defaultConfig = $defaultConfig.TrimEnd("`r", "`n") + "`r`n"
}

# On-device speech recognition. The Server loads sherpa-onnx-c-api.dll with LoadLibrary from its own directory, and onnxruntime.dll and its provider bridge resolve beside it, so all three ride in server_exe. Build-Client.ps1 stages them into the Server output; a separately fetched runtime directory is the fallback. The set is all or nothing: a partial one would install a recognizer that fails at first use, so it is refused here, before any previous staging is replaced. With none of them the package installs without local recognition, and a dictation set to the local provider says the component cannot be loaded.
$voiceRuntimeSource = if ([IO.Path]::IsPathRooted($VoiceRuntimeDirectory)) {
    $VoiceRuntimeDirectory
} else { Join-Path $RepoRoot $VoiceRuntimeDirectory }
$voiceRuntimeFrom = $null
foreach ($candidate in @($serverRelease, $voiceRuntimeSource)) {
    $present = @($voiceRuntimeLibraries | Where-Object { Test-Path -LiteralPath (Join-Path $candidate $_) -PathType Leaf })
    if ($present.Count -eq 0) { continue }
    if ($present.Count -ne $voiceRuntimeLibraries.Count) {
        $missing = @($voiceRuntimeLibraries | Where-Object { $_ -notin $present })
        throw "本地语音识别运行时不完整（$candidate），缺少：$($missing -join ', ')"
    }
    $voiceRuntimeFrom = $candidate
    break
}
# The runtime ships under Apache-2.0 (sherpa-onnx) and MIT (ONNX Runtime), both of which require their license to travel with the binaries. Collect-Notices.ps1 writes those sections; a notice file without them (an older collection, a hand-supplied one) would ship the DLLs unlicensed, so it is refused here, before any previous staging is replaced.
if ($null -ne $voiceRuntimeFrom -or $null -ne $serverArm64Release) {
    $noticeText = [IO.File]::ReadAllText($thirdPartyNotices)
    $missingVoiceNotices = @(@('sherpa-onnx', 'ONNX Runtime') | Where-Object { -not $noticeText.Contains($_) })
    if ($missingVoiceNotices.Count -gt 0) {
        throw "第三方声明缺少本地语音识别运行时的许可证（$($missingVoiceNotices -join ', ')），请用 Collect-Notices.ps1 重新生成：$thirdPartyNotices"
    }
}

# Win7 的原生候选与表情面板静态链接 HarfBuzz，不能沿用新增依赖前的旧声明集合。
if ($Windows7Architecture -and -not ([IO.File]::ReadAllText($thirdPartyNotices).ToLowerInvariant().Contains('harfbuzz'))) {
    throw 'Win7 第三方声明缺少 HarfBuzz，请按实际依赖前缀重新运行 Collect-Notices.ps1'
}

New-Item -ItemType Directory -Path $PackageDirectory -Force | Out-Null
$targetAppData = Join-Path $PackageDirectory 'app_data'
$targetServer = Join-Path $PackageDirectory 'server_exe'
$targetTsf = Join-Path $PackageDirectory 'tsf_dll'

if ($Light) {
    Write-Host '轻量模式：跳过词库、辅助码和出厂配置，刷新 TSF、Server 与 Tauri。'
    New-Item -ItemType Directory -Path $targetAppData -Force | Out-Null
}
else {
    Reset-Directory -LiteralPath $targetAppData
    $defaultConfigPath = Join-Path $targetAppData 'config.default.toml'
    # 出厂配置来自本仓库的 default_config，不依赖本机是否已安装输入法。安装脚本用 onlyifdoesntexist 生成用户 config.toml，升级不会覆盖已有方案/主题。不带 BOM，与仓库里存的那一份一致；只有 .iss 需要 BOM（见下文改写 msime_setup.iss 处），这份模板不交给 Inno Setup 解释。
    [IO.File]::WriteAllText($defaultConfigPath, $defaultConfig, [Text.UTF8Encoding]::new($false))

    $targetHelpcodes = Join-Path $targetAppData 'helpcodes'
    Reset-Directory -LiteralPath $targetHelpcodes
    Get-ChildItem -LiteralPath $helpcodeSource -File -Filter '*.txt' |
        Copy-Item -Destination $targetHelpcodes -Force
}

$targetAudios = Join-Path $targetAppData 'audios'
Copy-DirectoryContents -Source $audioSource -Destination $targetAudios
# 内置音效包，由 `scripts/generate_sound_packs.py` 合成。Server 把 `DataDir\sound-packs` 作为内置包根目录告诉 client-services；已安装的包放在 `DataDir\plugins` 下，那是用户状态。
$targetSoundPacks = Join-Path $targetAppData 'sound-packs'
Reset-Directory -LiteralPath $targetSoundPacks
Copy-DirectoryContents -Source (Join-Path $RepoRoot 'resources/sound-packs') -Destination $targetSoundPacks

# Server Release 输出整体复制，但测试程序及其 PDB 绝不能进入安装包。其他 PDB 照常暂存在对应 EXE 旁边，供发布流程打成单独的符号包；msime_setup.iss 不把 PDB 和 .ilk 装到用户机器上。
Reset-Directory -LiteralPath $targetServer
Copy-DirectoryContents -Source $serverRelease -Destination $targetServer
# 使用与 ShellSurfaces.h 一致的产品入口名，不依赖 Cargo 或 Tauri 的产物名。
$desktopFileName = if ($Windows7Architecture -ne '') { 'msime-client-settings-win7.exe' } else { 'msime-client-settings.exe' }
$panelFileName = if ($Windows7Architecture -ne '') { 'msime-client-panels-win7.exe' } else { 'MSIME.exe' }
Copy-Item -LiteralPath $desktopSource -Destination (Join-Path $targetServer $desktopFileName) -Force
# An explicit shell override must not inherit a PDB from the native shell that
# was copied with Server output. Only stage symbols beside the chosen source.
$targetDesktopPdb = Join-Path $targetServer ([IO.Path]::ChangeExtension($desktopFileName,'.pdb'))
if (Test-Path -LiteralPath $targetDesktopPdb) { Remove-Item -LiteralPath $targetDesktopPdb -Force }
$desktopPdbSource = [IO.Path]::ChangeExtension($desktopSource, '.pdb')
if (Test-Path -LiteralPath $desktopPdbSource -PathType Leaf) {
    Copy-Item -LiteralPath $desktopPdbSource -Destination $targetDesktopPdb
}
if ($previewSource) {
    Copy-Item -LiteralPath $previewSource -Destination (Join-Path $targetServer $panelFileName) -Force
    $previewPdbSource = [IO.Path]::ChangeExtension($previewSource, '.pdb')
    if (Test-Path -LiteralPath $previewPdbSource -PathType Leaf) {
        Copy-Item -LiteralPath $previewPdbSource -Destination (Join-Path $targetServer ([IO.Path]::ChangeExtension($panelFileName,'.pdb'))) -Force
    }
}
# 随桌面安装包分发的官方插件包（scripts/build-official-plugins.sh 构建到 target/plugin-packs/<kind>/<id>/）。放进 server_exe\plugin-packs，由 Inno 随 Server 装到 Program Files：那里只有管理员能写，Server 和设置应用都从自己所在的目录找它（src/system/PluginPackRoot.h）。不放 app_data：DataDir 普通用户可写，放在那里的「内置」包谁都能换。没有构建它时照旧打包、只是不带官方包；发版设 MSIME_REQUIRE_OFFICIAL_PLUGINS=1，那时缺了就失败。
$pluginPacksSource = Join-Path $RepoRoot 'target/plugin-packs'
$pluginPacksTarget = Join-Path $targetServer 'plugin-packs'
if (Test-Path -LiteralPath $pluginPacksTarget) {
    Remove-Item -LiteralPath $pluginPacksTarget -Recurse -Force
}
if ((Test-Path -LiteralPath (Join-Path $pluginPacksSource 'script') -PathType Container) -and
    (Test-Path -LiteralPath (Join-Path $pluginPacksSource 'phrase_table') -PathType Container)) {
    Copy-DirectoryContents -Source $pluginPacksSource -Destination $pluginPacksTarget
} elseif ($env:MSIME_REQUIRE_OFFICIAL_PLUGINS -eq '1') {
    throw "MSIME_REQUIRE_OFFICIAL_PLUGINS=1，但 $pluginPacksSource 里没有官方插件包，先运行 scripts/build-official-plugins.sh"
}
# Inno recursively installs server_exe under Program Files. Keep these verified read-only sources separate from app_data and per-user writable state.
$targetResources = Join-Path $targetServer 'resources'
if ($Light -and (Test-Path -LiteralPath $targetResources)) {
    # Do not inherit a stale bundle from a reused native build directory.
    Remove-Item -LiteralPath $targetResources -Recurse -Force
}
if (-not $Light) {
    Reset-Directory -LiteralPath $targetResources
    foreach ($resource in $desktopResources) {
        Copy-Item -LiteralPath $resource -Destination $targetResources
    }
    # Recheck the staged bytes too: a changing source must not produce a package
    # that only passed its preflight hash check.
    $null = & (Join-Path $PSScriptRoot 'Get-VerifiedDesktopResources.ps1') `
        -SourceDirectory $targetResources `
        -ManifestPath $resourceLock `
        -OmitNames $omitOnDemandNames
}
# 非英文的候选释义（scripts/build_offline_glosses.py），每种目标语言一个 zh-<lang>.db，装在 resources 旁边而不是里面：校验过的资源目录必须与词库锁完全一致，Engine 也到这个同级目录找它们。可选；没有时候选释义只有英文。
$glossesSource = Join-Path $RepoRoot 'target/offline-glosses'
$glossesTarget = Join-Path $targetServer 'offline-glosses'
if (Test-Path -LiteralPath $glossesTarget) {
    Remove-Item -LiteralPath $glossesTarget -Recurse -Force
}
if (-not $editionOfflineGlosses) {
    Write-Host "版本 $Edition 不提供中文方案，不装非英文离线释义"
} elseif (-not $Light) {
    $glossFiles = @()
    $glossNotice = Join-Path $glossesSource 'offline-glosses-NOTICE.txt'
    if (Test-Path -LiteralPath $glossNotice -PathType Leaf) {
        $glossFiles = @(Get-ChildItem -LiteralPath $glossesSource -Filter 'zh-*.db' -File)
    }
    if ($glossFiles.Count -gt 0) {
        New-Item -ItemType Directory -Path $glossesTarget -Force | Out-Null
        foreach ($file in $glossFiles) { Copy-Item -LiteralPath $file.FullName -Destination $glossesTarget -Force }
        Copy-Item -LiteralPath $glossNotice -Destination $glossesTarget -Force
        Write-Host "Offline glosses staged: $($glossFiles.Count) languages in $glossesTarget"
    } else {
        Write-Host "No offline glosses with their notice in $glossesSource; candidate glosses stay English only"
    }
}
# 候选释义的英文读音表（scripts/build_pronunciations.py）、法日西俄德韩释义行的读音表（scripts/build_target_pronunciations.py，六种语言各一个 *-phonetic.db）、单字英文释义（scripts/build_character_glosses.py）和 english.db 没收的词的英文释义（scripts/build_word_glosses.py），和 macOS 的 stage-resources.sh 一样装在 resources 旁边：host-api 的 msime_client_pronunciation_request、msime_client_candidate_gloss_request 和 msime_client_gloss_breakdown_request 到那里找。都是可选的，只随各自的授权声明一起装；没有时英文释义不标音标、其他语言的释义不标读音、单字和长尾词没有英文释义、整句候选没有逐词拆解。单字和词的释义按中文候选查，只给提供中文方案的版本；两张读音表读的是释义行本身，和英文读音表一样不分版本。
foreach ($table in @(
        @{ Name = 'pronunciations'; Database = 'en-phonetic.db'; Notice = 'pronunciations-NOTICE.txt'; Chinese = $false },
        @{ Name = 'target-pronunciations'; Database = '*-phonetic.db'; Notice = 'target-pronunciations-NOTICE.txt'; Chinese = $false },
        @{ Name = 'character-glosses'; Database = 'zh-en.db'; Notice = 'character-glosses-NOTICE.txt'; Chinese = $true },
        @{ Name = 'word-glosses'; Database = 'zh-en.db'; Notice = 'word-glosses-NOTICE.txt'; Chinese = $true })) {
    $tableSource = Join-Path $RepoRoot (Join-Path 'target' $table.Name)
    $tableTarget = Join-Path $targetServer $table.Name
    if (Test-Path -LiteralPath $tableTarget) {
        Remove-Item -LiteralPath $tableTarget -Recurse -Force
    }
    if ($Light -or ($table.Chinese -and -not $editionOfflineGlosses)) { continue }
    # Database 可以是通配符（外语读音表每种语言一个文件），按它找到的文件都装上。
    $tableDatabases = @()
    if (Test-Path -LiteralPath $tableSource -PathType Container) {
        $tableDatabases = @(Get-ChildItem -LiteralPath $tableSource -Filter $table.Database -File)
    }
    $tableNotice = Join-Path $tableSource $table.Notice
    if (($tableDatabases.Count -gt 0) -and (Test-Path -LiteralPath $tableNotice -PathType Leaf)) {
        New-Item -ItemType Directory -Path $tableTarget -Force | Out-Null
        foreach ($tableDatabase in $tableDatabases) { Copy-Item -LiteralPath $tableDatabase.FullName -Destination $tableTarget -Force }
        Copy-Item -LiteralPath $tableNotice -Destination $tableTarget -Force
        Write-Host "$($table.Name) staged in $tableTarget"
    } else {
        Write-Host "No $($table.Database) with $($table.Notice) in $tableSource; $($table.Name) not packaged"
    }
}
# 背单词的内置词书（scripts/fetch_wordbooks.py 从 ECDICT 生成到 target/wordbooks），装在 resources 旁边的 wordbooks：设置应用 msime-client-settings.exe 和共享面板 MSIME.exe 都把自己所在的 Server 目录当作资源根，在那里找 wordbooks。只随许可声明 wordbooks-NOTICE.txt 一起装；没有时背单词只列用户导入的词表。词书不分版本，背英文单词和有没有中文方案无关。设置 MSIME_REQUIRE_WORDBOOKS=1 时，resources/wordbook.lock.json 列出的每一本都必须装入。
$wordbooksSource = Join-Path $RepoRoot 'target/wordbooks'
$wordbooksTarget = Join-Path $targetServer 'wordbooks'
if (Test-Path -LiteralPath $wordbooksTarget) {
    Remove-Item -LiteralPath $wordbooksTarget -Recurse -Force
}
if (-not $Light) {
    $wordbookNotice = Join-Path $wordbooksSource 'wordbooks-NOTICE.txt'
    $wordbookFiles = @()
    if (Test-Path -LiteralPath $wordbookNotice -PathType Leaf) {
        $wordbookFiles = @(Get-ChildItem -LiteralPath $wordbooksSource -Filter '*.json' -File)
    }
    if ($wordbookFiles.Count -gt 0) {
        New-Item -ItemType Directory -Path $wordbooksTarget -Force | Out-Null
        foreach ($file in $wordbookFiles) { Copy-Item -LiteralPath $file.FullName -Destination $wordbooksTarget -Force }
        Copy-Item -LiteralPath $wordbookNotice -Destination $wordbooksTarget -Force
        Write-Host "背单词内置词书已装入（$($wordbookFiles.Count) 本）：$wordbooksTarget"
    } else {
        Write-Host "未找到带许可声明的内置词书（$wordbooksSource），背单词只列用户导入的词表"
    }
    if ($env:MSIME_REQUIRE_WORDBOOKS -eq '1') {
        $wordbookLock = Join-Path $RepoRoot 'resources/wordbook.lock.json'
        if (-not (Test-Path -LiteralPath $wordbookLock -PathType Leaf)) {
            throw "MSIME_REQUIRE_WORDBOOKS=1，但 $wordbookLock 不存在"
        }
        $pinnedBooks = @((Get-Content -LiteralPath $wordbookLock -Raw -Encoding UTF8 | ConvertFrom-Json).books | ForEach-Object { $_.id })
        if ($pinnedBooks.Count -eq 0) {
            throw "MSIME_REQUIRE_WORDBOOKS=1，但 $wordbookLock 没有列出任何词书"
        }
        foreach ($id in $pinnedBooks) {
            if (-not (Test-Path -LiteralPath (Join-Path $wordbooksTarget "$id.json") -PathType Leaf)) {
                throw "MSIME_REQUIRE_WORDBOOKS=1，但锁文件列出的词书 $id 没有从 $wordbooksSource 装入，先运行 python scripts/fetch_wordbooks.py"
            }
        }
    }
}
# 粤拼、注音和笔画词库（scripts/fetch_language_dictionaries.py 下载到 target/language-dictionaries，版本由 resources/language-dictionaries.lock.json 固定），和译文一样装在 resources 旁边：host-api 在那里找到 language-dictionaries 并写进运行时配置。现代 Windows 发布包默认不暂存它们，设置应用按需下载；Win7 和显式设置 MSIME_REQUIRE_LANGUAGE_DICTIONARIES=1 的构建照旧随包暂存。缺少词库时对应方案由资源包服务保持可选，越南文和藏文不需要数据。每个词库只随它的授权文本一起分发，授权文本必须跟着数据走。
$languagesSource = Join-Path $RepoRoot 'target/language-dictionaries'
$languagesTarget = Join-Path $targetServer 'language-dictionaries'
if (Test-Path -LiteralPath $languagesTarget) {
    Remove-Item -LiteralPath $languagesTarget -Recurse -Force
}
if (-not $Light) {
    $stagedLanguages = @()
    foreach ($pair in @(@('msime-cantonese.db', 'msime-rime_cantonese_LICENSE.txt'), @('msime-zhuyin.db', 'msime-libchewing_data_LICENSE.txt'), @('msime-stroke.db', 'msime-rime_stroke_LICENSE.txt'))) {
        # 只带本版本的方案用得到的语言词库（版本表 language_dictionaries）。
        if ($omitLanguageDictionaries -or $languageDictionaryNames -notcontains $pair[0]) { continue }
        $database = Join-Path $languagesSource $pair[0]
        # 不能叫 $license：那是仓库的 GPL LICENSE，下面要复制成安装包的 LICENSE.txt。以前循环复用这个名字，LICENSE.txt 被换成最后一份语言词库的授权文本（full 是 rime-stroke 的），词库不在时打包则因找不到那份文件而失败。
        $languageLicense = Join-Path $languagesSource $pair[1]
        if (-not (Test-Path -LiteralPath $database -PathType Leaf)) { continue }
        if (-not (Test-Path -LiteralPath $languageLicense -PathType Leaf)) {
            throw "$database 旁边没有 $($pair[1])，不能在缺少授权声明的情况下打包这份数据"
        }
        New-Item -ItemType Directory -Path $languagesTarget -Force | Out-Null
        Copy-Item -LiteralPath $database -Destination $languagesTarget -Force
        Copy-Item -LiteralPath $languageLicense -Destination $languagesTarget -Force
        $stagedLanguages += $pair[0]
    }
    if ($stagedLanguages.Count -gt 0) {
        Write-Host "语言词库已装入（$($stagedLanguages -join ', ')）：$languagesTarget"
    } else {
        Write-Host "未找到语言词库（$languagesSource），粤拼、注音和笔画保持不可用"
    }
    # 发版要求的是本版本要带的（版本表 language_dictionaries）、resources/language-dictionaries.lock.json 又固定了的每一份词库，而不是写死的清单：还没发布的词库存在时照常装入，但不会让发版失败；发布它的那次锁更新会让它变成必需。
    if ($env:MSIME_REQUIRE_LANGUAGE_DICTIONARIES -eq '1') {
        $languagesLock = Join-Path $RepoRoot 'resources/language-dictionaries.lock.json'
        if (-not (Test-Path -LiteralPath $languagesLock -PathType Leaf)) {
            throw "MSIME_REQUIRE_LANGUAGE_DICTIONARIES=1，但 $languagesLock 不存在"
        }
        $pinnedLanguages = @((Get-Content -LiteralPath $languagesLock -Raw -Encoding UTF8 | ConvertFrom-Json).artifacts | ForEach-Object { $_.name } | Where-Object { $_ -like '*.db' })
        if ($pinnedLanguages.Count -eq 0) {
            throw "MSIME_REQUIRE_LANGUAGE_DICTIONARIES=1，但 $languagesLock 没有固定任何词库"
        }
        foreach ($pinned in $pinnedLanguages) {
            if ($languageDictionaryNames -notcontains $pinned) { continue }
            if ($stagedLanguages -notcontains $pinned) {
                throw "MSIME_REQUIRE_LANGUAGE_DICTIONARIES=1，但锁文件固定的 $pinned 没有从 $languagesSource 装入"
            }
        }
    }
}
# 整句联想「增强」逐键重排的两档 ONNX 模型（chinese-ime-lm 的 rerank-v2：8x448 与 6x256），scripts/fetch_rerank_model.py 按 resources/rerank-model.lock.json 下载核对到 target/rerank-model。装在 Server 目录旁边的 rerank-model 和 rerank-model-small：Server 把自己所在的目录作为模型目录告诉它的会话（src/system/RerankModelRoot.h），x64 宿主 DLL 开着 onnx-rerank（Build-RustOutputs.ps1），加载时先自测大的、打一页超过 10 ms 换小的；没有模型时退回 resources 里随包的 sentence-model.safetensors。只给带键盘神经模型的版本（版本表 features.neural_keyboard）；轻量包不带，Win7 包也不带（Win7 的宿主不链接 ONNX Runtime，见 Build-Windows7Core.ps1）。暂存前按锁核对长度和 SHA-256；设置 MSIME_REQUIRE_RERANK_MODELS=1 时缺了就失败。
$rerankSource = Join-Path $RepoRoot 'target/rerank-model'
$rerankLock = Get-Content -LiteralPath (Join-Path $RepoRoot 'resources/rerank-model.lock.json') -Raw -Encoding UTF8 | ConvertFrom-Json
$editionNeuralKeyboard = [bool]$editionEntry[0].features.neural_keyboard
$rerankWanted = -not $Light -and $Windows7Architecture -eq '' -and $editionNeuralKeyboard
$rerankComplete = $rerankWanted
if ($rerankWanted) {
    # 先核对再动暂存目录：不符时拒绝，上一次暂存的模型原样留着。
    foreach ($model in $rerankLock.models) {
        foreach ($artifact in $model.artifacts) {
            $rerankFile = Join-Path (Join-Path $rerankSource $model.directory) $artifact.file
            if (-not (Test-Path -LiteralPath $rerankFile -PathType Leaf)) {
                $rerankComplete = $false
                continue
            }
            if ((Get-Item -LiteralPath $rerankFile).Length -ne [long]$artifact.size -or
                (Get-FileHash -LiteralPath $rerankFile -Algorithm SHA256).Hash.ToLowerInvariant() -ne $artifact.sha256) {
                throw "$rerankFile 与 resources/rerank-model.lock.json 不符，重新运行 python scripts/fetch_rerank_model.py"
            }
        }
    }
    if (-not $rerankComplete -and $env:MSIME_REQUIRE_RERANK_MODELS -eq '1') {
        throw "MSIME_REQUIRE_RERANK_MODELS=1，但 $rerankSource 里没有 resources/rerank-model.lock.json 列出的全部模型文件，先运行 python scripts/fetch_rerank_model.py"
    }
}
foreach ($model in $rerankLock.models) {
    $rerankTarget = Join-Path $targetServer $model.directory
    if (Test-Path -LiteralPath $rerankTarget) {
        Remove-Item -LiteralPath $rerankTarget -Recurse -Force
    }
}
if ($rerankComplete) {
    foreach ($model in $rerankLock.models) {
        $rerankTarget = Join-Path $targetServer $model.directory
        New-Item -ItemType Directory -Path $rerankTarget -Force | Out-Null
        foreach ($artifact in $model.artifacts) {
            Copy-Item -LiteralPath (Join-Path (Join-Path $rerankSource $model.directory) $artifact.file) -Destination $rerankTarget -Force
        }
    }
    Write-Host "逐键重排模型已装入：$(@($rerankLock.models | ForEach-Object { Join-Path $targetServer $_.directory }) -join ', ')"
} elseif ($rerankWanted) {
    Write-Host "未找到逐键重排模型（$rerankSource），整句联想「增强」退回随包的句子模型"
}
if ($null -eq $voiceRuntimeFrom) {
    Write-Host "未找到本地语音识别运行时（$voiceRuntimeSource），安装包不含本地语音识别"
} elseif ($voiceRuntimeFrom -ne $serverRelease) {
    # A runtime inside the Server output was already copied with it above.
    foreach ($library in $voiceRuntimeLibraries) {
        Copy-Item -LiteralPath (Join-Path $voiceRuntimeFrom $library) -Destination $targetServer -Force
    }
}
Get-ChildItem -LiteralPath $targetServer -Recurse -File |
    Where-Object {
        $_.Extension -in @('.exe', '.pdb') -and
        (Test-PackageTestArtifact -BaseName $_.BaseName)
    } |
    Remove-Item -Force
# CI 里 Server 输出目录同时也是 x64 TIP 的构建目录。TIP 和它的符号暂存在 tsf_dll\64 下，只从版本目录加载；宿主 DLL 和 TIP 的运行时 DLL 也从同一份 tsf_dll\64 进入 Server 目录（msime_setup.iss），所以它们都不重复暂存。Build-Client.ps1 也把宿主 DLL 的 PDB 留在这里；Collect-Symbols.ps1 直接从构建输出取它打进符号包，所以它完全不暂存。
$sharedRemoval = if ($Windows7Architecture -eq '') {
    @($hostDllName, $tipHostDllName, 'msime_host_api.pdb', 'msime_host_api_tip.pdb') + @($tsf64Dependencies | ForEach-Object { Split-Path -Leaf $_ })
} else { @('windows7-runtime-closure.json','windows7-imports.txt','files.txt') }
foreach ($name in @('MetasequoiaImeTsf.dll', 'MetasequoiaImeTsf.pdb', $werHelperName, 'MetasequoiaImeCrashWer.pdb') + $sharedRemoval) {
    $staged = Join-Path $targetServer $name
    if (Test-Path -LiteralPath $staged -PathType Leaf) { Remove-Item -LiteralPath $staged -Force }
}

# 版本声明（Edition::PACKAGE_MARKER_FILE）：MSIME.exe 和 msime-mcp.exe 从自己所在的 Server 目录读它，决定连哪个版本的 Server、用哪个状态目录。只有管理员能写 Program Files，普通进程改不了它。每个版本（包括 full）都写：full 在 Windows 上也有自己的一组名字（版本表 platforms.windows），不再是引入版本之前的那组。必须不带 BOM：JSON 不允许 BOM，serde_json 读到开头的 U+FEFF 就报错，MSIME.exe 启动检查不过直接退出，托盘的「云剪贴板…」「云词库…」点了没反应（#10816）。
$editionMarker = Join-Path $targetServer 'edition.json'
[IO.File]::WriteAllText($editionMarker, "{`"edition`": `"$Edition`"}`n", [Text.UTF8Encoding]::new($false))

# 原生 ARM64 的 Server 一侧只放与架构有关的程序文件：资源、词库、插件包、模型和 edition.json 都在 server_exe 里，安装器在 Windows on Arm 上照样从那里装，只把 server_exe 里的 EXE 和 DLL 换成这里的（msime_setup.iss）。同 x64 一样去掉测试程序，宿主 DLL 的 PDB 不暂存（Collect-Symbols.ps1 从构建输出取它）；它的宿主 DLL 就叫版本表里的名字，留在这里，因为 tsf_dll\64 那一份是 x64 的。
$targetServerArm64 = Join-Path $PackageDirectory 'server_exe_arm64'
if (Test-Path -LiteralPath $targetServerArm64) { Remove-Item -LiteralPath $targetServerArm64 -Recurse -Force }
if ($null -ne $serverArm64Release) {
    Copy-DirectoryContents -Source $serverArm64Release -Destination $targetServerArm64
    Get-ChildItem -LiteralPath $targetServerArm64 -Recurse -File |
        Where-Object {
            ($_.Extension -in @('.exe', '.pdb') -and (Test-PackageTestArtifact -BaseName $_.BaseName)) -or
            $_.Name -in @('MetasequoiaImeTsf.dll', 'MetasequoiaImeTsf.pdb', $werHelperName, 'MetasequoiaImeCrashWer.pdb', 'msime_host_api.pdb')
        } |
        Remove-Item -Force
}

Reset-Directory -LiteralPath $targetTsf
$targetTsf32 = Join-Path $targetTsf '32'
$targetTsf64 = Join-Path $targetTsf '64'
$targetTsfArm64 = Join-Path $targetTsf 'arm64'
if ($Windows7Architecture -ne '') {
    foreach ($target in @(@('x86',$tsf32Release,$targetTsf32),@('x64',$tsf64Release,$targetTsf64))) {
        if ($Windows7Architecture -eq 'x86' -and $target[0] -eq 'x64') { continue }
        $sourceDirectory = Split-Path -Parent $target[1]
        & (Join-Path (Split-Path -Parent $PSScriptRoot) 'Copy-Windows7RuntimeClosure.ps1') -ProgramDirectory $sourceDirectory `
            -EntryPoints @('MetasequoiaImeTsf.dll','MetasequoiaImeCrashWer.dll') -DependencyDirectories @($sourceDirectory) -Destination $target[2] -Architecture $target[0]
    }
} else {
New-Item -ItemType Directory -Path $targetTsf32, $targetTsf64 -Force | Out-Null
Copy-Item -LiteralPath $tsf32Release -Destination $targetTsf32 -Force
Copy-Item -LiteralPath $tsf32Pdb -Destination $targetTsf32 -Force
Copy-Item -LiteralPath $tsf64Release -Destination $targetTsf64 -Force
Copy-Item -LiteralPath $tsf64Pdb -Destination $targetTsf64 -Force
Copy-Item -LiteralPath $tsf32Host -Destination $targetTsf32 -Force
Copy-Item -LiteralPath $tsf64Host -Destination $targetTsf64 -Force
Copy-Item -LiteralPath $tsf32TipHost -Destination $targetTsf32 -Force
Copy-Item -LiteralPath $tsf64TipHost -Destination $targetTsf64 -Force
# Arm64X TIP 的 ARM64EC 那一半导入 x64 宿主，它由 tsf_dll\64 那一份装进同一个版本目录；这里放 TIP、WER helper 和 ARM64 宿主，均静态链接 C 运行时。-SkipArm64 时不建 tsf_dll\arm64，安装脚本据此不带 ARM64 条目。
if (-not $SkipArm64) {
    New-Item -ItemType Directory -Path $targetTsfArm64 -Force | Out-Null
    Copy-Item -LiteralPath $tsfArm64Release, $tsfArm64Pdb, $tsfArm64Host, $tsfArm64WerHelper -Destination $targetTsfArm64 -Force
}
# Build-Client 把检查过架构的发布依赖收集到 TIP 旁边；只复制上面列出的那些，绝不复制共用 x64 目录里的其余文件。
foreach ($dependency in $tsf32Dependencies) { Copy-Item -LiteralPath $dependency -Destination $targetTsf32 -Force }
foreach ($dependency in $tsf64Dependencies) { Copy-Item -LiteralPath $dependency -Destination $targetTsf64 -Force }
}
Copy-Item -LiteralPath $appIcon -Destination (Join-Path $PackageDirectory 'MetasequoiaIME.ico') -Force
# rime-ice is GPL-3.0 and requires attribution, and its content forms the bulk of msime-pinyin.db, so the
# notice has to reach the user's disk rather than only exist in the source repository.
Copy-Item -LiteralPath $thirdPartyNotices -Destination (Join-Path $PackageDirectory 'THIRD_PARTY_NOTICES.txt') -Force
# GPLv3 sections 4 and 6 require a copy of the licence to reach whoever receives the program, and the
# packaged product includes third-party GPL-3.0 dictionary data. macOS and Linux already install the
# licence text (CMakeLists.txt in MSIME-Apple and MSIME-Linux); Windows is the platform that actually
# ships at volume and was the only one omitting it. THIRD_PARTY_NOTICES.txt does not cover this: it
# points at "the LICENSE file" without carrying the GPL text itself.
Copy-Item -LiteralPath $license -Destination (Join-Path $PackageDirectory 'LICENSE.txt') -Force

if ($Windows7Architecture -eq '') {
$targetIss = Join-Path $PSScriptRoot 'msime_setup.iss'
Assert-PathExists -LiteralPath $targetIss -Description '安装脚本'
$issContent = Get-Content -LiteralPath $targetIss -Raw -Encoding UTF8
if ($issContent -notmatch '(?m)^#define\s+MyAppVersion\s+"[^"]+"\s*$') {
    throw '未能在安装脚本中找到 MyAppVersion。'
}
$updatedIss = [regex]::Replace(
    $issContent,
    '(?m)^#define\s+MyAppVersion\s+"[^"]+"\s*$',
    "#define MyAppVersion   `"$TargetVersion`""
)
$updatedIss = $updatedIss.TrimEnd("`r", "`n") + "`r`n"
# 带 BOM 写回，和仓库里存的那一份一致：Inno Setup 6.3 之前读没有 BOM 的脚本会按系统
# ANSI 代码页解释，而这个脚本里有中文的用户可见文字——开始菜单的「卸载 …」项，以及
# [Code] 里缺 WebView2 / VC 运行库时的提示。同一件事在 editions.iss 上已经发生过：生成器
# 当时不写 BOM，用 Inno Setup 6.2.2 编出来的 Windows 7 安装包里中文显示名就是乱码
# （#10638 改成了 utf-8-sig）。改写版本号是编译前的最后一次落盘，不该顺带改掉一个被跟踪
# 文件的编码：Windows 7 那条流水线编译时用的正是 6.2.2，而本机 ACP 是 65001 的机器丢了
# BOM 也看不出问题，于是出不出乱码取决于在哪台机器上打包。
[IO.File]::WriteAllText($targetIss, $updatedIss, [Text.UTF8Encoding]::new($true))

}

$serverBinaryCount = @(Get-ChildItem -LiteralPath $targetServer -Recurse -File -Include '*.exe', '*.dll').Count
$tsfBinaryCount = @(Get-ChildItem -LiteralPath $targetTsf -Recurse -File -Include '*.exe', '*.dll').Count
$stagedRoots = @($targetServer, $targetTsf) + @($(if (Test-Path -LiteralPath $targetServerArm64) { $targetServerArm64 }))
$symbolCount = @(
    Get-ChildItem -LiteralPath $stagedRoots -Recurse -File -Filter '*.pdb'
).Count
$serverArm64Label = if (Test-Path -LiteralPath $targetServerArm64) { "ARM64 Server EXE/DLL：$(@(Get-ChildItem -LiteralPath $targetServerArm64 -Recurse -File -Include '*.exe', '*.dll').Count) 个" } else { '没有原生 ARM64 Server，Windows on Arm 上装 x64 的' }
$modeLabel = if ($Light) { '轻量' } else { '完整' }
Write-Host "安装文件准备完成（$modeLabel）：$PackageDirectory"
Write-Host "版本：$TargetVersion；Server EXE/DLL：$serverBinaryCount 个；$serverArm64Label；TSF EXE/DLL：$tsfBinaryCount 个；PDB：$symbolCount 个。"
