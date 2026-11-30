<#
.SYNOPSIS
    Build, stage, sign and compile a release Windows installer.

.DESCRIPTION
    This is the release orchestration counterpart to Invoke-LocalInstall.ps1.
    It performs no installation and never enables CI; the caller explicitly
    supplies native dependencies, notices and the SimplySign certificate.
#>
[CmdletBinding()]
param(
    [Parameter(Mandatory)][string]$X64Dependencies,
    [Parameter(Mandatory)][string]$X86Dependencies,
    # vcpkg 的 arm64-windows 前缀：发布安装包在 Windows on Arm 上装原生 ARM64 的 Server 一侧（Build-Client.ps1 -Arm64Dependencies），与 release-windows.yml 打的包相同。
    [Parameter(Mandatory)][string]$Arm64Dependencies,
    [Parameter(Mandatory)][ValidatePattern('^(0|[1-9][0-9]{0,4})\.(0|[1-9][0-9]{0,4})\.(0|[1-9][0-9]{0,4})$')][string]$TargetVersion,
    [Parameter(Mandatory)][string]$NoticesDirectory,
    [string]$DesktopResourcesDirectory = 'target/desktop-resources',
    [string]$CertificateThumbprint,
    [string]$TimestampUrl = 'http://time.certum.pl',
    [string]$SignToolPath,
    [string]$IsccPath,
    [string]$RepoRoot = (Split-Path -Parent (Split-Path -Parent (Split-Path -Parent $PSScriptRoot))),
    [string]$Generator = 'Visual Studio 17 2022',
    # 产品版本（shared/contracts/editions.json 里有 Windows 段的 id），缺省是 full。
    [ValidatePattern('^[a-z][a-z0-9]*$')][string]$Edition = 'full',
    [switch]$Light,
    [switch]$Reconfigure
)
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest

function Invoke-Stage {
    param([string]$Path, [hashtable]$Arguments)
    & $Path @Arguments
    if ($LASTEXITCODE -ne 0) { throw "发布阶段失败：$Path ($LASTEXITCODE)" }
}

$RepoRoot = (Resolve-Path -LiteralPath $RepoRoot).Path
$noticeRoot = if ([IO.Path]::IsPathRooted($NoticesDirectory)) { $NoticesDirectory } else { Join-Path $RepoRoot $NoticesDirectory }
if (-not (Test-Path -LiteralPath (Join-Path $noticeRoot 'THIRD_PARTY_NOTICES.txt') -PathType Leaf)) {
    throw 'NoticesDirectory 必须包含 THIRD_PARTY_NOTICES.txt'
}
$build = Join-Path $RepoRoot 'platforms/windows/Build-Client.ps1'
$prepare = Join-Path $PSScriptRoot 'Prepare-PackageFiles.ps1'
$payload = Join-Path $PSScriptRoot 'Sign-PackageBinaries-SimplySign.ps1'
$compile = Join-Path $PSScriptRoot 'Compile-Installer.ps1'
$installer = Join-Path $PSScriptRoot 'Sign-Installer-SimplySign.ps1'
$symbols = Join-Path $PSScriptRoot 'Collect-Symbols.ps1'
foreach ($path in @($build, $prepare, $payload, $compile, $installer, $symbols)) {
    if (-not (Test-Path -LiteralPath $path -PathType Leaf)) { throw "发布入口缺失：$path" }
}
$editionTable = Get-Content -LiteralPath (Join-Path $RepoRoot 'shared/contracts/editions.json') -Raw -Encoding UTF8 | ConvertFrom-Json
$editionEntry = @($editionTable.editions | Where-Object { $_.id -ceq $Edition -and $null -ne $_.platforms.windows })
if ($editionEntry.Count -ne 1) { throw "版本 $Edition 在 shared/contracts/editions.json 里没有 Windows 标识" }
$editionBuild = "target/windows-$Edition"
$stageArgs = @{
    RepoRoot=$RepoRoot; X64Dependencies=$X64Dependencies; X86Dependencies=$X86Dependencies; Arm64Dependencies=$Arm64Dependencies
    Generator=$Generator; TargetVersion=$TargetVersion; Edition=$Edition; ServerUiAccess=$true
}
$prepareArgs = @{
    RepoRoot=$RepoRoot; TargetVersion=$TargetVersion; NoticesDirectory=$noticeRoot
    DesktopResourcesDirectory=$DesktopResourcesDirectory; Light=$Light; Edition=$Edition
    ServerReleaseDirectory="$editionBuild/x64/bin"
    Tsf32ReleaseDirectory="$editionBuild/x86/bin"
    Tsf64ReleaseDirectory="$editionBuild/x64/bin"
    TsfArm64ReleaseDirectory="$editionBuild/arm64/bin"
    ServerArm64ReleaseDirectory="$editionBuild/arm64/server-bin"
    DesktopExecutable="$editionBuild/x64/bin/msime-client-settings.exe"
}
$signArgs = @{ PackageRoot=$PSScriptRoot; CertificateThumbprint=$CertificateThumbprint; TimestampUrl=$TimestampUrl; SignToolPath=$SignToolPath }
$outerName = "$($editionEntry[0].platforms.windows.installer_base_name)_v$TargetVersion"
if ($Light) { $outerName += '_light' }
$outerPath = Join-Path $PSScriptRoot "Output\$outerName.exe"
Push-Location $RepoRoot
try {
    Invoke-Stage $build $stageArgs
    Invoke-Stage $prepare $prepareArgs
    Invoke-Stage $payload $signArgs
    Invoke-Stage $compile @{ IsccPath=$IsccPath; Light=$Light; Edition=$Edition }
    if (-not (Test-Path -LiteralPath $outerPath -PathType Leaf)) { throw "未生成安装包：$outerPath" }
    Invoke-Stage $installer @{ InstallerPath=$outerPath; CertificateThumbprint=$CertificateThumbprint; TimestampUrl=$TimestampUrl; SignToolPath=$SignToolPath }
    Write-Host "发布安装包已生成并签名：$outerPath"
    # 发布上 CI 打的未签名安装包要换成这一份，CI 的符号包对不上这次构建的二进制，所以同时写出这次构建的符号包，两者一起替换。
    Invoke-Stage $symbols @{ RepoRoot=$RepoRoot; Edition=$Edition; Version=$TargetVersion; OutputDirectory=(Split-Path -Parent $outerPath) }
} finally { Pop-Location }
