# Explicit local test-install workflow. Unlike Build-Client, this signs and
# launches an installer; automated tests must substitute every side-effect stage.
#
# 本机一键编译安装：test.ps1（完整包）和 test-light.ps1（轻量包）都是它的薄包装。
# 依赖前缀不传时取环境变量 MSIME_WINDOWS_X64_DEPS / MSIME_WINDOWS_X86_DEPS（用 setx 设一次即可），
# 第三方声明目录默认 target/windows-notices，CMake 生成器默认沿用已有构建缓存，没有缓存时按本机 Visual Studio 版本选。
# -NoInstall 只打包不启动安装程序；-RustOutputs 指向已编好的 Rust 产物时不再跑 cargo（只在 Rust 侧没改动时用）。
#
# 为了本机迭代快，默认和发布构建有三处不同：
# - 不构建 ARM64（Rust 一半和 Arm64X TIP），打出的包在 Windows on Arm 上拒绝安装；要给 ARM 机器装时加 -Arm64。
# - Rust 一半由这里按架构调 Build-RustOutputs.ps1 -LocalDevelopment（增量编译），产物在 target/windows-rust。
#   它旁边记一份 Rust 输入的指纹（Get-RustInputFingerprint），下次指纹没变就整段跳过；-RebuildRust 强制重编。
# - CMake 构建的并行度取本机逻辑处理器数。
[CmdletBinding()]
param(
    [string]$X64Dependencies = $env:MSIME_WINDOWS_X64_DEPS,
    [string]$X86Dependencies = $env:MSIME_WINDOWS_X86_DEPS,
    [string]$NoticesDirectory = 'target/windows-notices',
    [string]$DesktopResourcesDirectory = 'target/desktop-resources',
    [string]$TargetVersion = (Get-Content -LiteralPath (Join-Path (Split-Path -Parent $PSScriptRoot) 'version.txt') -TotalCount 1).Trim(),
    [string]$RepoRoot = (Split-Path -Parent (Split-Path -Parent (Split-Path -Parent $PSScriptRoot))),
    [string]$Generator = '',
    [string]$RustOutputs = '',
    [switch]$Light,
    [switch]$NoInstall,
    [switch]$Arm64,
    [switch]$RebuildRust
)
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
$stageTimes = [Collections.Generic.List[string]]::new()
function Invoke-InstallerStage {
    param([string]$Path, [hashtable]$Parameters, [string]$Label = [IO.Path]::GetFileNameWithoutExtension($Path))
    $clock = [Diagnostics.Stopwatch]::StartNew()
    $global:LASTEXITCODE = 0
    & $Path @Parameters
    if ($global:LASTEXITCODE -ne 0) { throw "Installer stage failed ($global:LASTEXITCODE): $([IO.Path]::GetFileName($Path))" }
    $stageTimes.Add(('{0,-32} {1:hh\:mm\:ss}' -f $Label, $clock.Elapsed))
}
# Rust 一半（宿主 DLL、MCP 服务、Tauri 面板外壳）读到的全部输入的指纹：仓库里除 platforms/、文档和笔记以外的已跟踪文件（取暂存区的 blob，工作区里改过、删掉和未跟踪的文件另按内容算），加上 platforms/ 下它确实会读的几处、目标版本、架构和工具链版本。不是 git 工作区时返回空串，调用方就每次都编。
function Get-RustInputFingerprint {
    param([string]$Root, [string[]]$Context)
    $inside = git -C $Root rev-parse --is-inside-work-tree 2>$null
    if ($LASTEXITCODE -ne 0 -or "$inside" -ne 'true') { return '' }
    $lines = [Collections.Generic.List[string]]::new()
    foreach ($item in $Context) { $lines.Add($item) }
    foreach ($tool in 'rustc', 'cargo') {
        $lines.Add("$(& $tool -V)")
        if ($LASTEXITCODE -ne 0) { return '' }
    }
    $broad = @('.', ':(exclude)platforms', ':(exclude).agents', ':(exclude)docs', ':(exclude).github', ':(exclude)*.md')
    # crates/client-services/build.rs 读 platforms/linux/build-revision.txt；Build-RustOutputs.ps1 和 ARM64 工具链文件决定怎么编。
    $narrow = @('platforms/windows/Build-RustOutputs.ps1', 'platforms/windows/cmake', 'platforms/linux/build-revision.txt')
    # 每个路径只记一份内容：工作区改过或未跟踪的按工作区内容算，删掉的不记，其余取暂存区 blob。
    # 这样把改动提交掉（内容不变）指纹也不变，不会白白重编一次 Rust。
    $contents = [Collections.Generic.SortedDictionary[string, string]]::new([StringComparer]::Ordinal)
    foreach ($spec in @(, $broad) + @(, $narrow)) {
        $tracked = @(git -C $Root -c core.quotepath=false ls-files -s -- @spec)
        if ($LASTEXITCODE -ne 0) { return '' }
        foreach ($entry in $tracked) {
            $meta, $path = $entry -split "`t", 2
            $contents[$path] = ($meta -split ' ')[1]
        }
        $changed = @(git -C $Root -c core.quotepath=false ls-files -m -o --exclude-standard -- @spec | Sort-Object -Unique)
        if ($LASTEXITCODE -ne 0) { return '' }
        foreach ($path in $changed) {
            $full = Join-Path $Root $path
            if (Test-Path -LiteralPath $full -PathType Leaf) { $contents[$path] = "$(git -C $Root hash-object -- $path)" } else { [void]$contents.Remove($path) }
        }
    }
    foreach ($pair in $contents.GetEnumerator()) { $lines.Add("$($pair.Value) $($pair.Key)") }
    $bytes = [Text.Encoding]::UTF8.GetBytes(($lines -join "`n"))
    [Convert]::ToHexString([Security.Cryptography.SHA256]::HashData($bytes))
}
# 生成器必须与已有的 CMake 缓存一致，否则 configure 直接报错；没有缓存时取本机最新 Visual Studio 的主版本。
function Resolve-CMakeGenerator {
    param([string]$Root)
    $cache = Join-Path $Root 'target/windows-full/x64/CMakeCache.txt'
    if (Test-Path -LiteralPath $cache -PathType Leaf) {
        $line = Select-String -LiteralPath $cache -Pattern '^CMAKE_GENERATOR:INTERNAL=(.+)$' | Select-Object -First 1
        if ($line) { return $line.Matches[0].Groups[1].Value.Trim() }
    }
    $vswhere = Join-Path ${env:ProgramFiles(x86)} 'Microsoft Visual Studio\Installer\vswhere.exe'
    if (Test-Path -LiteralPath $vswhere -PathType Leaf) {
        $version = & $vswhere -latest -products * -requires Microsoft.VisualStudio.Component.VC.Tools.x86.x64 -property installationVersion
        switch -Regex ("$version") {
            '^18\.' { return 'Visual Studio 18 2026' }
            '^17\.' { return 'Visual Studio 17 2022' }
        }
    }
    'Visual Studio 17 2022'
}
$RepoRoot = (Resolve-Path -LiteralPath $RepoRoot).Path
# setx 只写注册表，已经开着的终端（包括 Windows Terminal 新开的标签页，它们继承终端主进程启动时的环境）看不到；进程环境里没有时再读用户和系统环境变量。
function Get-PersistedVariable {
    param([string]$Name)
    foreach ($scope in 'User', 'Machine') {
        $value = [Environment]::GetEnvironmentVariable($Name, $scope)
        if ($value) { return $value }
    }
    ''
}
if (-not $X64Dependencies) { $X64Dependencies = Get-PersistedVariable 'MSIME_WINDOWS_X64_DEPS' }
if (-not $X86Dependencies) { $X86Dependencies = Get-PersistedVariable 'MSIME_WINDOWS_X86_DEPS' }
foreach ($dependency in @(@('X64Dependencies', $X64Dependencies, 'MSIME_WINDOWS_X64_DEPS'), @('X86Dependencies', $X86Dependencies, 'MSIME_WINDOWS_X86_DEPS'))) {
    if (-not $dependency[1]) {
        throw "缺少 -$($dependency[0])：传入 vcpkg 依赖前缀，或设置环境变量 $($dependency[2])（例如 setx $($dependency[2]) C:\deps\x64-windows-static）"
    }
}
# Build-Client.ps1 要用 MSVC 的 lib.exe 生成宿主 DLL 的导入库，它只在 VS 开发者环境的 PATH 上。普通终端里找不到时，用 vswhere 找到的 Visual Studio 进入 x64 开发者环境（只改本次 PowerShell 会话的环境变量，不切目录）；找不到 VS 就照旧交给 Build-Client 报错。
function Enter-MsvcEnvironment {
    if (Get-Command lib -CommandType Application -ErrorAction SilentlyContinue) { return }
    $vswhere = Join-Path ${env:ProgramFiles(x86)} 'Microsoft Visual Studio\Installer\vswhere.exe'
    $installation = if (Test-Path -LiteralPath $vswhere -PathType Leaf) {
        & $vswhere -latest -products * -requires Microsoft.VisualStudio.Component.VC.Tools.x86.x64 -property installationPath
    }
    $devShell = if ($installation) { Join-Path $installation 'Common7\Tools\Microsoft.VisualStudio.DevShell.dll' }
    if (-not $devShell -or -not (Test-Path -LiteralPath $devShell -PathType Leaf)) {
        Write-Warning '没有找到带 C++ 工具的 Visual Studio，无法自动进入 MSVC 开发者环境'
        return
    }
    Write-Host "进入 MSVC 开发者环境：$installation"
    # VsDevCmd 自己按 PATH 找 vswhere，找不到会打印一条无害的报错。
    $env:PATH = "$(Split-Path -Parent $vswhere);$env:PATH"
    Import-Module $devShell
    Enter-VsDevShell -VsInstallPath $installation -SkipAutomaticLocation -DevCmdArguments '-arch=x64 -host_arch=x64' | Out-Null
}
Enter-MsvcEnvironment
$noticeRoot = if ([IO.Path]::IsPathRooted($NoticesDirectory)) { $NoticesDirectory } else { Join-Path $RepoRoot $NoticesDirectory }
if (-not (Test-Path -LiteralPath (Join-Path $noticeRoot 'THIRD_PARTY_NOTICES.txt') -PathType Leaf)) {
    throw 'Supply the prepared third-party notice directory before local installation'
}
if (-not $Generator) { $Generator = Resolve-CMakeGenerator $RepoRoot }
# 完整包要锁定的桌面资源；本机还没有时照发布工作流的做法下载一次（Prepare-PackageFiles.ps1 仍按锁文件逐个校验长度和 SHA-256）。
$resourceRoot = if ([IO.Path]::IsPathRooted($DesktopResourcesDirectory)) { $DesktopResourcesDirectory } else { Join-Path $RepoRoot $DesktopResourcesDirectory }
if (-not $Light -and -not (Test-Path -LiteralPath $resourceRoot -PathType Container)) {
    Write-Host "本机没有桌面资源，下载到 $resourceRoot"
    $download = Join-Path $RepoRoot 'target/desktop-resources-download'
    Push-Location $RepoRoot
    try {
        $reported = cargo run --quiet --locked -p msime-client-core --example install_resources -- $download
        if ($LASTEXITCODE -ne 0) { throw '桌面资源下载失败' }
    } finally { Pop-Location }
    $generation = @($reported)[-1].Trim()
    if (-not (Test-Path -LiteralPath $generation -PathType Container) -or @(Get-ChildItem -LiteralPath $generation -File).Count -eq 0) {
        throw "桌面资源代次目录无效：$generation"
    }
    New-Item -ItemType Directory -Force -Path $resourceRoot | Out-Null
    Copy-Item -Path (Join-Path $generation '*') -Destination $resourceRoot -Recurse -Force
}
$parallel = [Environment]::ProcessorCount
Write-Host "安装包版本：$TargetVersion；CMake 生成器：$Generator；并行度：$parallel$(if ($Light) { '；轻量包' })$(if (-not $Arm64) { '；不含 ARM64' })"
$build = Join-Path $RepoRoot 'platforms/windows/Build-Client.ps1'
$rustBuild = Join-Path $RepoRoot 'platforms/windows/Build-RustOutputs.ps1'
foreach ($stage in @($build, $rustBuild, (Join-Path $PSScriptRoot 'Prepare-PackageFiles.ps1'),
    (Join-Path $PSScriptRoot 'Sign-PackageBinaries-Local.ps1'), (Join-Path $PSScriptRoot 'Compile-Installer.ps1'),
    (Join-Path $PSScriptRoot 'Sign-Installer-Local.ps1'), (Join-Path $PSScriptRoot 'Install.ps1'))) {
    if (-not (Test-Path -LiteralPath $stage -PathType Leaf)) { throw 'Missing Client installation stage' }
}
Push-Location $PSScriptRoot
try {
    if ($RustOutputs) {
        $rustRoot = if ([IO.Path]::IsPathRooted($RustOutputs)) { $RustOutputs } else { Join-Path $RepoRoot $RustOutputs }
    } else {
        $rustRoot = Join-Path $RepoRoot 'target/windows-rust'
        $rustArchitectures = @('x64', 'x86') + @($(if ($Arm64) { 'arm64' }))
        # 指纹记在产物旁边：输入、版本、架构、工具链都没变，且各架构的产物都在，就直接用这一份。编译前先删掉旧指纹，中途失败的半成品不会被当成完整的复用。
        $stamp = Join-Path $rustRoot 'local-install-inputs.sha256'
        $fingerprint = Get-RustInputFingerprint $RepoRoot @('msime local rust outputs v1', "version $TargetVersion", "architectures $($rustArchitectures -join ',')")
        $expected = @(foreach ($arch in $rustArchitectures) {
            foreach ($name in @('msime_host_api.dll', 'msime_host_api.dll.lib', 'msime_host_api_tip.dll')) { Join-Path $rustRoot "$arch/$name" }
            if ($arch -ne 'x86') { foreach ($name in @('msime-mcp.exe', 'MSIME.exe')) { Join-Path $rustRoot "$arch/$name" } }
        })
        $reusable = -not $RebuildRust -and $fingerprint -and (Test-Path -LiteralPath $stamp -PathType Leaf) -and
            (Get-Content -LiteralPath $stamp -Raw).Trim() -eq $fingerprint -and
            @($expected | Where-Object { -not (Test-Path -LiteralPath $_ -PathType Leaf) }).Count -eq 0
        if ($reusable) {
            Write-Host "Rust 输入没有变化，复用 $rustRoot（-RebuildRust 可强制重编）"
        } else {
            if (Test-Path -LiteralPath $stamp) { Remove-Item -LiteralPath $stamp -Force }
            foreach ($arch in $rustArchitectures) {
                Invoke-InstallerStage $rustBuild @{ Architecture = $arch; OutputDirectory = $rustRoot; RepoRoot = $RepoRoot; TargetVersion = $TargetVersion; LocalDevelopment = $true } "Build-RustOutputs ($arch)"
            }
            if ($fingerprint) { [IO.File]::WriteAllText($stamp, "$fingerprint`n") }
        }
    }
    $buildParameters = @{ RepoRoot = $RepoRoot; X64Dependencies = $X64Dependencies; X86Dependencies = $X86Dependencies; Generator = $Generator; TargetVersion = $TargetVersion; ServerUiAccess = $true
        RustOutputs = $rustRoot; SkipArm64 = -not $Arm64; Parallel = $parallel }
    Invoke-InstallerStage $build $buildParameters
    Invoke-InstallerStage (Join-Path $PSScriptRoot 'Prepare-PackageFiles.ps1') @{
        RepoRoot = $RepoRoot; TargetVersion = $TargetVersion; NoticesDirectory = $noticeRoot
        DesktopResourcesDirectory = $DesktopResourcesDirectory; Light = $Light; SkipArm64 = -not $Arm64
        ServerReleaseDirectory = 'target/windows-full/x64/bin'
        Tsf32ReleaseDirectory = 'target/windows-full/x86/bin'; Tsf64ReleaseDirectory = 'target/windows-full/x64/bin'
        DesktopExecutable = 'target/windows-full/x64/bin/msime-client-settings.exe'
    }
    Invoke-InstallerStage (Join-Path $PSScriptRoot 'Sign-PackageBinaries-Local.ps1') @{}
    Invoke-InstallerStage (Join-Path $PSScriptRoot 'Compile-Installer.ps1') @{ Light = $Light; FastCompression = $true }
    Invoke-InstallerStage (Join-Path $PSScriptRoot 'Sign-Installer-Local.ps1') @{ Light = $Light }
    if ($NoInstall) {
        Write-Host '已按 -NoInstall 跳过安装，安装包在 platforms/windows/installer/Output'
    } else {
        Invoke-InstallerStage (Join-Path $PSScriptRoot 'Install.ps1') @{ Light = $Light }
    }
    Write-Host "各阶段耗时：`n  $($stageTimes -join "`n  ")"
} finally { Pop-Location }
