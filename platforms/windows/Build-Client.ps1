# Run from a Windows MSVC build environment with the MSVC ARM64 and ARM64EC build tools and prebuilt native dependency prefixes. Unless -RustOutputs names the Rust half already built by Build-RustOutputs.ps1, it builds that first, which also needs the x64, x86 and ARM64 Rust MSVC targets, pnpm and clang on PATH (ring builds its ARM64 assembly with it). With -Arm64Dependencies it also builds the native ARM64 Server, watchdog, prepare tool, WinUI settings window and panel host that the installer puts on Windows on Arm instead of the x64 ones. This script never signs or installs.
[CmdletBinding()]
param(
    [Parameter(Mandatory)][string]$X64Dependencies,
    [Parameter(Mandatory)][string]$X86Dependencies,
    # vcpkg 按 platforms/windows/vcpkg.json 装出的 arm64-windows 前缀。给了它才构建原生 ARM64 的 Server、看门狗、准备程序、WinUI 设置窗口和原生面板，输出在 target/windows-<edition>/arm64/server-bin；不给时只有 Arm64X TIP 是原生的，安装包在 Windows on Arm 上照旧装 x64 的 Server 在模拟下运行。发布构建总是给它（release-windows.yml）。
    [string]$Arm64Dependencies = '',
    [string]$RepoRoot = (Split-Path -Parent (Split-Path -Parent $PSScriptRoot)),
    [string]$Generator = 'Visual Studio 17 2022',
    [string]$TargetVersion = '',
    # 产品版本（shared/contracts/editions.json 里有 Windows 段的 id）。TSF DLL、Server、看门狗、prepare 工具和 WinUI 设置窗口在编译期绑定到这个版本；full 的输出在 target/windows-full，其他版本在 target/windows-<id>，可以一个接一个地构建而不互相覆盖。
    [ValidatePattern('^[a-z][a-z0-9]*$')][string]$Edition = 'full',
    # Build-RustOutputs.ps1's output directory with its x64, x86 and arm64 subdirectories. None of it depends on the edition, so a release builds it once for every edition; without it this script builds it under target/windows-rust.
    [string]$RustOutputs = '',
    # 仅供随后使用受信任证书签名的安装包；未签名或测试证书包开启后会被 Windows 拒绝启动。
    [switch]$ServerUiAccess,
    # 本机安装用：不构建 ARM64 的 Rust 一半和 Arm64X TIP，输出里没有 arm64/bin。Prepare-PackageFiles.ps1 要同样带 -SkipArm64，这样打出的包在 Windows on Arm 上拒绝安装（msime_setup.iss 的 HasArm64Tip）。发布构建从不带它。
    [switch]$SkipArm64,
    # 每个 CMake 构建交给 MSBuild 的并行度。
    [ValidateRange(1, 1024)][int]$Parallel = 4
)
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest

# Keep direct development builds on the checked-in Tauri version. Installation
# builds supply one numeric release version for packaging and desktop metadata.
if ($TargetVersion -ne '' -and
    ($TargetVersion -notmatch '^(0|[1-9][0-9]{0,4})\.(0|[1-9][0-9]{0,4})\.(0|[1-9][0-9]{0,4})$' -or
     @($TargetVersion.Split('.') | Where-Object { [int]$_ -gt 65535 }).Count -ne 0)) {
    throw 'TargetVersion must have three numeric components between 0 and 65535 without leading zeros'
}

function Invoke-ClientBuild {
    param([string]$Command, [string[]]$Arguments)
    & $Command @Arguments
    if ($LASTEXITCODE -ne 0) { throw "Client build command failed: $Command ($LASTEXITCODE)" }
}

if ($RustOutputs -ne '' -and (-not [IO.Path]::IsPathRooted($RustOutputs) -or -not (Test-Path -LiteralPath $RustOutputs -PathType Container))) {
    throw 'RustOutputs must be an absolute, existing directory'
}
foreach ($prefix in @($X64Dependencies, $X86Dependencies)) {
    if (-not [IO.Path]::IsPathRooted($prefix) -or -not (Test-Path -LiteralPath $prefix -PathType Container)) {
        throw 'Provide absolute, existing x64 and x86 native dependency prefixes'
    }
}
if ($Arm64Dependencies -ne '' -and (-not [IO.Path]::IsPathRooted($Arm64Dependencies) -or -not (Test-Path -LiteralPath $Arm64Dependencies -PathType Container))) {
    throw 'Arm64Dependencies must be an absolute, existing native dependency prefix'
}
if ($SkipArm64 -and $Arm64Dependencies -ne '') {
    throw 'SkipArm64 cannot be combined with Arm64Dependencies'
}
$rustArchitectures = if ($SkipArm64) { @('x64', 'x86') } else { @('x64', 'x86', 'arm64') }
$RepoRoot = (Resolve-Path -LiteralPath $RepoRoot).Path
$editionTable = Get-Content -LiteralPath (Join-Path $RepoRoot 'shared/contracts/editions.json') -Raw -Encoding UTF8 | ConvertFrom-Json
$editionEntry = @($editionTable.editions | Where-Object { $_.id -ceq $Edition -and $null -ne $_.platforms.windows })
if ($editionEntry.Count -ne 1) { throw "Edition $Edition has no Windows identifiers in shared/contracts/editions.json" }
# 两个版本的 TIP 被同一个应用加载时，按导入表找宿主 DLL 会拿到先加载的那一个，所以不是 full 的版本把普通宿主改成自己的名字（版本表 host_dll），并为 TSF 再生成带 `_tip` 后缀的静态 CRT 宿主导入库；Server、设置窗口和原生面板继续链接普通宿主。
$hostDll = [string]$editionEntry[0].platforms.windows.host_dll
$tipHostDll = [IO.Path]::GetFileNameWithoutExtension($hostDll) + '_tip.dll'
$buildRoot = Join-Path $RepoRoot "target/windows-$Edition"
foreach ($relative in @('Cargo.toml', 'crates/engine/Cargo.toml',
                         'platforms/windows/CMakeLists.txt', 'platforms/windows/tsf/CMakeLists.txt',
                         'platforms/windows/settings/MSIME.Settings.vcxproj',
                         'apps/desktop/package.json', 'scripts/fetch_voice_runtime.py')) {
    if (-not (Test-Path -LiteralPath (Join-Path $RepoRoot $relative) -PathType Leaf)) {
        throw "Missing Client build source: $relative"
    }
}
# The on-device speech runtime staged beside the Server; Prepare-PackageFiles.ps1 and install-smoke.ps1 name the same three files.
$voiceRuntimeLibraries = @('sherpa-onnx-c-api.dll', 'onnxruntime.dll', 'onnxruntime_providers_shared.dll')
# 所有 CMake 目标都静态链接 C 运行库，安装包不要求 Visual C++ 可再发行组件包（.agents/notes/implemented/architecture/2026-12-02-windows-static-crt.md）。依赖前缀来自静态 CRT 的 vcpkg triplet，Rust 一侧由 Build-RustOutputs.ps1 同样静态链接；release-windows.yml 用 Test-StaticRuntime.ps1 核对暂存安装包里每个文件的导入表。
$staticRuntime = '-DCMAKE_MSVC_RUNTIME_LIBRARY=MultiThreaded$<$<CONFIG:Debug>:Debug>'
$previousPrefix = $env:CMAKE_PREFIX_PATH
# The ARM64 host DLL that the native half of the Arm64X TIP imports (edition_windows.py arm64_host_dll): it sits beside the x64 host in the same version directory.
$arm64HostDll = [IO.Path]::GetFileNameWithoutExtension($hostDll) + '_arm64.dll'
. (Join-Path $PSScriptRoot 'vulkan/Runtime-Files.ps1')
Push-Location $RepoRoot
try {
    $rust = $RustOutputs
    if ($rust -eq '') {
        $rust = Join-Path $RepoRoot 'target/windows-rust'
        foreach ($arch in $rustArchitectures) {
            & (Join-Path $PSScriptRoot 'Build-RustOutputs.ps1') -Architecture $arch -OutputDirectory $rust -RepoRoot $RepoRoot -TargetVersion $TargetVersion
        }
    }
    foreach ($arch in @('x64', 'x86')) {
        $platform = if ($arch -eq 'x64') { 'x64' } else { 'Win32' }
        $env:CMAKE_PREFIX_PATH = if ($arch -eq 'x64') { $X64Dependencies } else { $X86Dependencies }
        $release = Join-Path $rust $arch
        $output = Join-Path $buildRoot $arch
        $bin = Join-Path $output 'bin'
        $serverHostRelease = $release
        $vulkanRelease = Join-Path $release 'vulkan'
        if ($arch -eq 'x64' -and $Edition -eq 'full' -and
            (Test-Path -LiteralPath (Join-Path $vulkanRelease 'complete') -PathType Leaf)) {
            foreach ($file in $translationVulkanHostFiles + $translationVulkanFiles) {
                if (-not (Test-Path -LiteralPath (Join-Path $vulkanRelease $file) -PathType Leaf)) {
                    throw "本地翻译 Vulkan 构建产物缺少 $file"
                }
            }
            $serverHostRelease = $vulkanRelease
        }
        $hostLibrary = Join-Path $serverHostRelease 'msime_host_api.dll.lib'
        $tipHostLibrary = Join-Path $release 'msime_host_api_tip.dll.lib'
        New-Item -ItemType Directory -Force -Path $output | Out-Null
        if ($Edition -ne 'full') {
            $hostDefinition = Join-Path $output ([IO.Path]::ChangeExtension($hostDll, '.def'))
            Invoke-ClientBuild python @((Join-Path $RepoRoot 'platforms/windows/scripts/edition_windows.py'), 'host-def',
                '--edition', $Edition, '--dll', (Join-Path $release 'msime_host_api.dll'), '--output', $hostDefinition)
            $hostLibrary = Join-Path $output "$hostDll.lib"
            $machine = if ($arch -eq 'x64') { 'X64' } else { 'X86' }
            Invoke-ClientBuild lib @('/NOLOGO', "/DEF:$hostDefinition", "/OUT:$hostLibrary", "/MACHINE:$machine")
        }
        # TSF 始终以自己的模块名导入隔离 CRT 的宿主。Rust 产出的导入库从普通宿主复制而来，内部仍记录 `msime_host_api.dll`；所有 edition（包括 full）都要从真实的 TIP DLL 重建它。
        $tipHostDefinition = Join-Path $output ([IO.Path]::ChangeExtension($tipHostDll, '.def'))
        Invoke-ClientBuild python @((Join-Path $RepoRoot 'platforms/windows/scripts/edition_windows.py'), 'host-def',
            '--edition', $Edition, '--dll', (Join-Path $release 'msime_host_api_tip.dll'), '--output', $tipHostDefinition,
            '--module-name', $tipHostDll)
        $tipHostLibrary = Join-Path $output "$tipHostDll.lib"
        $machine = if ($arch -eq 'x64') { 'X64' } else { 'X86' }
        Invoke-ClientBuild lib @('/NOLOGO', "/DEF:$tipHostDefinition", "/OUT:$tipHostLibrary", "/MACHINE:$machine")
        $source = if ($arch -eq 'x64') { 'platforms/windows' } else { 'platforms/windows/tsf' }
        $configure = @('-S', (Join-Path $RepoRoot $source), '-B', $output,
            '-G', $Generator, '-A', $platform,
            "-DCMAKE_PREFIX_PATH=$($env:CMAKE_PREFIX_PATH)",
            "-DMSIME_HOST_LIBRARY=$hostLibrary", "-DMSIME_EDITION=$Edition",
            "-DMSIME_TSF_HOST_LIBRARY=$tipHostLibrary",
            "-DCMAKE_RUNTIME_OUTPUT_DIRECTORY_RELWITHDEBINFO=$bin",
            $staticRuntime,
            '-DMSIMEUI_BUILD_HANDWRITING_DEMO=OFF')
        if ($arch -eq 'x64') {
            # 每次都传 OFF/ON，避免复用签名构建的 CMake 缓存时保留 UIAccess。
            $configure += "-DMSIME_SERVER_UIACCESS=$(if ($ServerUiAccess) { 'ON' } else { 'OFF' })"
        }
        if ($TargetVersion -ne '') { $configure += "-DMSIME_WINDOWS_VERSION=$TargetVersion" }
        Invoke-ClientBuild cmake $configure
        $targets = if ($arch -eq 'x64') {
            @('msime-client-server', 'msime-client-watchdog', 'msime-client-prepare', 'msime-tsf')
        } else { @('msime-tsf') }
        Invoke-ClientBuild cmake (@('--build', $output, '--config', 'RelWithDebInfo', '--parallel', "$Parallel", '--target') + $targets)
        # 宿主 DLL 的 PDB 保留 DLL 内嵌的文件名；Collect-Symbols.ps1 把它打进符号包。
        Invoke-ClientBuild cmake @('-E', 'copy_if_different', (Join-Path $serverHostRelease 'msime_host_api.dll'), (Join-Path $bin $hostDll))
        Invoke-ClientBuild cmake @('-E', 'copy_if_different', (Join-Path $serverHostRelease 'msime_host_api.pdb'), (Join-Path $bin 'msime_host_api.pdb'))
        Invoke-ClientBuild cmake @('-E', 'copy_if_different', (Join-Path $release 'msime_host_api_tip.dll'), (Join-Path $bin $tipHostDll))
        Invoke-ClientBuild cmake @('-E', 'copy_if_different', (Join-Path $release 'msime_host_api_tip.pdb'), (Join-Path $bin ([IO.Path]::ChangeExtension($tipHostDll, '.pdb'))))
        if ($arch -eq 'x64') {
            $x64HostLibrary = $hostLibrary
            $x64TsfHostLibrary = $tipHostLibrary
            foreach ($file in $translationVulkanFiles) {
                $destination = Join-Path $bin $file
                if ($serverHostRelease -eq $vulkanRelease) {
                    Copy-Item -LiteralPath (Join-Path $vulkanRelease $file) -Destination $destination -Force
                } elseif (Test-Path -LiteralPath $destination -PathType Leaf) {
                    Remove-Item -LiteralPath $destination -Force
                }
            }
            # The Rust outputs: the MCP server and the shared Tauri panel shell, each with its PDB under the name the package wants.
            Invoke-ClientBuild cmake (@('-E', 'copy_if_different') +
                @('msime-mcp.exe', 'msime-mcp.pdb', 'MSIME.exe', 'MSIME.pdb' | ForEach-Object { Join-Path $release $_ }) + @($bin))

            # Windows settings are a native WinUI 3 app. Keep the shared Tauri
            # shell below for the emoji/handwriting/keyboard panels, but do not
            # use it as the settings product anymore.
            $settingsProject = Join-Path $RepoRoot 'platforms/windows/settings/MSIME.Settings.vcxproj'
            $settingsIntermediate = Join-Path $output 'settings-obj'
            # -restore rather than /t:Restore,Build: restore writes obj\*.nuget.g.targets, where the CppWinRT and Windows App SDK build logic lives, and only a separate evaluation after it imports them. In one evaluation the build skips header generation, which only a previously restored obj directory hides.
            # Built under the name the Server launcher, PE checks and packaging expect. Renaming the output afterwards would leave its resource index behind as MSIME.Settings.pri, which MRT Core looks up by the executable's name.
            # 「关于」页显示这个版本号，并以它为准检查更新；不传 `TargetVersion` 时工程读取 `version.txt`，与 CMake 给 Server 的做法相同。
            $settingsVersion = if ($TargetVersion -ne '') { @("/p:MsimeVersion=$TargetVersion") } else { @() }
            Invoke-ClientBuild msbuild (@($settingsProject, '-restore', '/t:Build',
                '/p:Configuration=RelWithDebInfo', '/p:Platform=x64',
                '/p:TargetName=msime-client-settings',
                "/p:HostApiLibrary=$hostLibrary", "/p:MsimeEdition=$Edition",
                "/p:NativeDependenciesInclude=$(Join-Path $X64Dependencies 'include')",
                "/p:OutDir=$bin\", "/p:IntDir=$settingsIntermediate\") + $settingsVersion)
            $settingsPdb = Join-Path $bin 'msime-client-settings.pdb'
            if (-not (Test-Path -LiteralPath $settingsPdb -PathType Leaf)) {
                throw "Expected one WinUI settings PDB output: $settingsPdb"
            }
            # 原生面板宿主：与 Win7 包的 msime-client-panels-win7.exe 同一份 panels/win7 源码，这里以 MSIME_PANELS_MODERN_WINDOWS 编成 msime-client-panels.exe，连同 PDB 放在 Server 旁边。MSIME_WINDOWS_PANEL_HOST=native 时托盘、悬浮工具栏和设置窗口改由它打开面板，缺省仍是上面的 MSIME.exe。它和设置窗口链接同一个宿主导入库，不是 full 的版本是上面按版本改名生成的那份；不编它的测试。
            $panels = Join-Path $output 'panels'
            $panelConfigure = @('-S', (Join-Path $RepoRoot 'platforms/windows/panels/win7'), '-B', $panels,
                '-G', $Generator, '-A', $platform,
                "-DCMAKE_PREFIX_PATH=$($env:CMAKE_PREFIX_PATH)",
                "-DMSIME_HOST_LIBRARY=$hostLibrary", "-DMSIME_EDITION=$Edition",
                "-DCMAKE_RUNTIME_OUTPUT_DIRECTORY_RELWITHDEBINFO=$bin",
                $staticRuntime,
                '-DMSIME_PANELS_MODERN_WINDOWS=ON', '-DBUILD_TESTING=OFF')
            if ($TargetVersion -ne '') { $panelConfigure += "-DMSIME_WINDOWS_VERSION=$TargetVersion" }
            Invoke-ClientBuild cmake $panelConfigure
            Invoke-ClientBuild cmake @('--build', $panels, '--config', 'RelWithDebInfo', '--parallel', "$Parallel", '--target', 'msime-client-panels')
        }
    }
    $env:CMAKE_PREFIX_PATH = $X64Dependencies
    # The Server recognizes speech on-device through the pinned sherpa-onnx runtime (resources/voice-runtime.lock.json), which it loads with LoadLibrary from its own directory; onnxruntime.dll resolves beside sherpa-onnx-c-api.dll. The fetch verifies the archive's SHA-256 before extracting and reuses a verified copy on later runs. These are the upstream static-CRT (MT) builds, so they import no Visual C++ runtime DLL.
    $voiceRuntime = Join-Path $RepoRoot 'target/voice-runtime/windows-x64'
    Invoke-ClientBuild python @((Join-Path $RepoRoot 'scripts/fetch_voice_runtime.py'),
        '--platform', 'windows-x64', '--out', $voiceRuntime)
    Invoke-ClientBuild cmake (@('-E', 'copy_if_different') +
        @($voiceRuntimeLibraries | ForEach-Object { Join-Path $voiceRuntime $_ }) +
        @((Join-Path $buildRoot 'x64/bin')))
    $arm64Release = Join-Path $rust 'arm64'
    $arm64Output = Join-Path $buildRoot 'arm64'
    $arm64Bin = Join-Path $arm64Output 'bin'
    # -SkipArm64（本机安装）时跳过这一段：输出里没有新的 arm64/bin，Prepare-PackageFiles.ps1 -SkipArm64 也不暂存它。
    if (-not $SkipArm64) {
        # Windows on Arm: the 64-bit TIP there is Arm64X (tsf/CMakeLists.txt, MSIME_TSF_ARM64X), linked from an ARM64 and an ARM64EC build of the same sources. Its ARM64 half imports the TSF-only ARM64 host (Build-RustOutputs.ps1's msime_host_api_tip.dll, with a static C runtime like the TIP's, so it needs no ARM64 Visual C++ runtime) under its own name; its ARM64EC half runs in emulated x64 processes and imports the x64 TSF host. The TIP takes only header-only libraries from its prefix, so both passes use the x64 one.
        New-Item -ItemType Directory -Force -Path $arm64Output | Out-Null
        $arm64HostDefinition = Join-Path $arm64Output ([IO.Path]::ChangeExtension($arm64HostDll, '.def'))
        Invoke-ClientBuild python @((Join-Path $RepoRoot 'platforms/windows/scripts/edition_windows.py'), 'host-def',
            '--edition', $Edition, '--arm64', '--dll', (Join-Path $arm64Release 'msime_host_api_tip.dll'), '--output', $arm64HostDefinition)
        $arm64HostLibrary = Join-Path $arm64Output "$arm64HostDll.lib"
        Invoke-ClientBuild lib @('/NOLOGO', "/DEF:$arm64HostDefinition", "/OUT:$arm64HostLibrary", '/MACHINE:ARM64')
        $arm64Response = Join-Path $arm64Output 'msime-tsf-arm64.rsp'
        foreach ($pass in @('ARM64', 'ARM64EC')) {
            $passOutput = Join-Path $arm64Output $pass.ToLowerInvariant()
            # The ARM64 pass's own DLL is only an input to the Arm64X link, so it stays in its build tree.
            $passBin = if ($pass -eq 'ARM64EC') { $arm64Bin } else { Join-Path $passOutput 'bin' }
            $passHost = if ($pass -eq 'ARM64EC') { $x64TsfHostLibrary } else { $arm64HostLibrary }
            $configure = @('-S', (Join-Path $RepoRoot 'platforms/windows/tsf'), '-B', $passOutput,
                '-G', $Generator, '-A', $pass,
                "-DCMAKE_PREFIX_PATH=$X64Dependencies",
                "-DMSIME_HOST_LIBRARY=$passHost", "-DMSIME_TSF_HOST_LIBRARY=$passHost", "-DMSIME_EDITION=$Edition",
                "-DMSIME_TSF_ARM64X=$pass", "-DMSIME_TSF_ARM64X_RESPONSE=$arm64Response",
                "-DCMAKE_RUNTIME_OUTPUT_DIRECTORY_RELWITHDEBINFO=$passBin")
            if ($TargetVersion -ne '') { $configure += "-DMSIME_WINDOWS_VERSION=$TargetVersion" }
            Invoke-ClientBuild cmake $configure
            Invoke-ClientBuild cmake @('--build', $passOutput, '--config', 'RelWithDebInfo', '--parallel', "$Parallel", '--target', 'msime-tsf')
        }
        Invoke-ClientBuild cmake @('-E', 'copy_if_different', (Join-Path $arm64Release 'msime_host_api_tip.dll'), (Join-Path $arm64Bin $arm64HostDll))
        # The PDB keeps the name the DLL records; Collect-Symbols.ps1 packs it as host/arm64.
        Invoke-ClientBuild cmake @('-E', 'copy_if_different', (Join-Path $arm64Release 'msime_host_api_tip.pdb'), (Join-Path $arm64Bin 'msime_host_api.pdb'))
    }
    $arm64ServerBin = Join-Path $arm64Output 'server-bin'
    if ($Arm64Dependencies -ne '') {
        # 原生 ARM64 的 Server 一侧：Server、看门狗、准备程序、WinUI 设置窗口和原生面板，加上 Rust 一侧的 MCP 服务和 Tauri 面板外壳、普通宿主 DLL 和本地语音识别运行时（vcpkg 依赖静态链接，没有运行时 DLL），与 x64 的 bin 目录是同一组文件。它们放在 server-bin，不和上面 Arm64X TIP 的 bin 混在一起：TIP 那一边的宿主是不带逐键重排的 TSF 宿主，换了名字装进系统目录，这里的普通宿主保留版本表里的名字，与 x64 的 Server 目录一致。
        $env:CMAKE_PREFIX_PATH = $Arm64Dependencies
        $arm64ServerTree = Join-Path $arm64Output 'server'
        New-Item -ItemType Directory -Force -Path $arm64ServerTree | Out-Null
        $arm64ServerHostLibrary = Join-Path $arm64Release 'msime_host_api.dll.lib'
        if ($Edition -ne 'full') {
            $arm64ServerDefinition = Join-Path $arm64ServerTree ([IO.Path]::ChangeExtension($hostDll, '.def'))
            Invoke-ClientBuild python @((Join-Path $RepoRoot 'platforms/windows/scripts/edition_windows.py'), 'host-def',
                '--edition', $Edition, '--dll', (Join-Path $arm64Release 'msime_host_api.dll'), '--output', $arm64ServerDefinition)
            $arm64ServerHostLibrary = Join-Path $arm64ServerTree "$hostDll.lib"
            Invoke-ClientBuild lib @('/NOLOGO', "/DEF:$arm64ServerDefinition", "/OUT:$arm64ServerHostLibrary", '/MACHINE:ARM64')
        }
        # MSIME_TSF_HOST_LIBRARY 只给这棵树里不构建的 msime-tsf 目标，传 Arm64X TIP 原生那一半用的导入库，配置才完整。
        $configure = @('-S', (Join-Path $RepoRoot 'platforms/windows'), '-B', $arm64ServerTree,
            '-G', $Generator, '-A', 'ARM64',
            "-DCMAKE_PREFIX_PATH=$Arm64Dependencies",
            "-DMSIME_HOST_LIBRARY=$arm64ServerHostLibrary", "-DMSIME_EDITION=$Edition",
            "-DMSIME_TSF_HOST_LIBRARY=$arm64HostLibrary",
            "-DCMAKE_RUNTIME_OUTPUT_DIRECTORY_RELWITHDEBINFO=$arm64ServerBin",
            $staticRuntime,
            '-DMSIMEUI_BUILD_HANDWRITING_DEMO=OFF',
            "-DMSIME_SERVER_UIACCESS=$(if ($ServerUiAccess) { 'ON' } else { 'OFF' })")
        if ($TargetVersion -ne '') { $configure += "-DMSIME_WINDOWS_VERSION=$TargetVersion" }
        Invoke-ClientBuild cmake $configure
        Invoke-ClientBuild cmake @('--build', $arm64ServerTree, '--config', 'RelWithDebInfo', '--parallel', "$Parallel", '--target',
            'msime-client-server', 'msime-client-watchdog', 'msime-client-prepare')
        Invoke-ClientBuild cmake @('-E', 'copy_if_different', (Join-Path $arm64Release 'msime_host_api.dll'), (Join-Path $arm64ServerBin $hostDll))
        Invoke-ClientBuild cmake @('-E', 'copy_if_different', (Join-Path $arm64Release 'msime_host_api.pdb'), (Join-Path $arm64ServerBin 'msime_host_api.pdb'))
        Invoke-ClientBuild cmake (@('-E', 'copy_if_different') +
            @('msime-mcp.exe', 'msime-mcp.pdb', 'MSIME.exe', 'MSIME.pdb' | ForEach-Object { Join-Path $arm64Release $_ }) + @($arm64ServerBin))
        $settingsVersion = if ($TargetVersion -ne '') { @("/p:MsimeVersion=$TargetVersion") } else { @() }
        Invoke-ClientBuild msbuild (@((Join-Path $RepoRoot 'platforms/windows/settings/MSIME.Settings.vcxproj'), '-restore', '/t:Build',
            '/p:Configuration=RelWithDebInfo', '/p:Platform=ARM64',
            '/p:TargetName=msime-client-settings',
            "/p:HostApiLibrary=$arm64ServerHostLibrary", "/p:MsimeEdition=$Edition",
            "/p:NativeDependenciesInclude=$(Join-Path $Arm64Dependencies 'include')",
            "/p:OutDir=$arm64ServerBin\", "/p:IntDir=$(Join-Path $arm64Output 'settings-obj')\") + $settingsVersion)
        if (-not (Test-Path -LiteralPath (Join-Path $arm64ServerBin 'msime-client-settings.pdb') -PathType Leaf)) {
            throw "Expected one WinUI settings PDB output: $(Join-Path $arm64ServerBin 'msime-client-settings.pdb')"
        }
        $arm64Panels = Join-Path $arm64Output 'panels'
        $panelConfigure = @('-S', (Join-Path $RepoRoot 'platforms/windows/panels/win7'), '-B', $arm64Panels,
            '-G', $Generator, '-A', 'ARM64',
            "-DCMAKE_PREFIX_PATH=$Arm64Dependencies",
            "-DMSIME_HOST_LIBRARY=$arm64ServerHostLibrary", "-DMSIME_EDITION=$Edition",
            "-DCMAKE_RUNTIME_OUTPUT_DIRECTORY_RELWITHDEBINFO=$arm64ServerBin",
            $staticRuntime,
            '-DMSIME_PANELS_MODERN_WINDOWS=ON', '-DBUILD_TESTING=OFF')
        if ($TargetVersion -ne '') { $panelConfigure += "-DMSIME_WINDOWS_VERSION=$TargetVersion" }
        Invoke-ClientBuild cmake $panelConfigure
        Invoke-ClientBuild cmake @('--build', $arm64Panels, '--config', 'RelWithDebInfo', '--parallel', "$Parallel", '--target', 'msime-client-panels')
        # 同一个 sherpa-onnx 版本的 ARM64 构建（resources/voice-runtime.lock.json 的 windows-arm64），与 x64 一样是上游的静态 CRT（MT）构建。
        $arm64VoiceRuntime = Join-Path $RepoRoot 'target/voice-runtime/windows-arm64'
        Invoke-ClientBuild python @((Join-Path $RepoRoot 'scripts/fetch_voice_runtime.py'),
            '--platform', 'windows-arm64', '--out', $arm64VoiceRuntime)
        Invoke-ClientBuild cmake (@('-E', 'copy_if_different') +
            @($voiceRuntimeLibraries | ForEach-Object { Join-Path $arm64VoiceRuntime $_ }) + @($arm64ServerBin))
    }
    foreach ($arch in @('x64', 'x86')) {
        $bin = Join-Path $buildRoot "$arch/bin"
        $prefix = if ($arch -eq 'x64') { $X64Dependencies } else { $X86Dependencies }
        & (Join-Path $PSScriptRoot 'Copy-RuntimeDependencies.ps1') `
            -DependencyPrefix $prefix -Destination $bin -Architecture $arch
        foreach ($dll in @('MetasequoiaImeTsf.dll', 'MetasequoiaImeCrashWer.dll', $hostDll, $tipHostDll)) {
            & (Join-Path $PSScriptRoot 'Test-PortableExecutable.ps1') -LiteralPath (Join-Path $bin $dll) -Architecture $arch -Kind dll
        }
        if ($arch -eq 'x64') {
            foreach ($dll in $voiceRuntimeLibraries) {
                & (Join-Path $PSScriptRoot 'Test-PortableExecutable.ps1') -LiteralPath (Join-Path $bin $dll) -Architecture x64 -Kind dll
            }
            foreach ($exe in @('MetasequoiaImeServer.exe', 'MetasequoiaImeWatchdog.exe',
                'msime-client-prepare.exe', 'msime-mcp.exe',
                'msime-client-settings.exe', 'MSIME.exe', 'msime-client-panels.exe')) {
                & (Join-Path $PSScriptRoot 'Test-PortableExecutable.ps1') -LiteralPath (Join-Path $bin $exe) -Architecture x64 -Kind exe
            }
        }
    }
    if (-not $SkipArm64) {
        & (Join-Path $PSScriptRoot 'Test-PortableExecutable.ps1') -LiteralPath (Join-Path $arm64Bin 'MetasequoiaImeTsf.dll') -Architecture arm64x -Kind dll
        & (Join-Path $PSScriptRoot 'Test-PortableExecutable.ps1') -LiteralPath (Join-Path $arm64Bin 'MetasequoiaImeCrashWer.dll') -Architecture arm64x -Kind dll
        & (Join-Path $PSScriptRoot 'Test-PortableExecutable.ps1') -LiteralPath (Join-Path $arm64Bin $arm64HostDll) -Architecture arm64 -Kind dll
    }
    if ($Arm64Dependencies -ne '') {
        & (Join-Path $PSScriptRoot 'Copy-RuntimeDependencies.ps1') `
            -DependencyPrefix $Arm64Dependencies -Destination $arm64ServerBin -Architecture arm64
        foreach ($dll in @($hostDll) + $voiceRuntimeLibraries) {
            & (Join-Path $PSScriptRoot 'Test-PortableExecutable.ps1') -LiteralPath (Join-Path $arm64ServerBin $dll) -Architecture arm64 -Kind dll
        }
        foreach ($exe in @('MetasequoiaImeServer.exe', 'MetasequoiaImeWatchdog.exe',
            'msime-client-prepare.exe', 'msime-mcp.exe',
            'msime-client-settings.exe', 'MSIME.exe', 'msime-client-panels.exe')) {
            & (Join-Path $PSScriptRoot 'Test-PortableExecutable.ps1') -LiteralPath (Join-Path $arm64ServerBin $exe) -Architecture arm64 -Kind exe
        }
    }
    Write-Output 'Client build commands and PE architecture checks completed; no signing, packaging or installation performed.'
} finally {
    $env:CMAKE_PREFIX_PATH = $previousPrefix
    Pop-Location
}
