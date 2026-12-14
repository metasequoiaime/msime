# 为完整 x64 版准备固定版本的 shaderc、SPIR-V 头文件及 Vulkan 导入库。
[CmdletBinding()]
param(
    [Parameter(Mandatory)][string]$WorkDirectory,
    [Parameter(Mandatory)][string]$InstallDirectory
)
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest

$baseline = (Get-Content -LiteralPath (Join-Path $PSScriptRoot 'vcpkg.json') -Raw | ConvertFrom-Json).'builtin-baseline'
$vcpkg = Join-Path $WorkDirectory 'vcpkg'
if (-not (Test-Path -LiteralPath (Join-Path $vcpkg '.git') -PathType Container)) {
    git clone --quiet --filter=blob:none https://github.com/microsoft/vcpkg.git $vcpkg
    if ($LASTEXITCODE -ne 0) { throw '无法检出 Vulkan SDK 的 vcpkg 源码' }
}
git -C $vcpkg checkout --quiet $baseline
if ($LASTEXITCODE -ne 0) { throw '无法切到固定的 Vulkan SDK 依赖基线' }
& (Join-Path $vcpkg 'bootstrap-vcpkg.bat') -disableMetrics
if ($LASTEXITCODE -ne 0) { throw '无法引导 Vulkan SDK 的 vcpkg' }
& (Join-Path $vcpkg 'vcpkg.exe') install --triplet x64-windows-static --disable-metrics "--x-manifest-root=$PSScriptRoot" "--x-install-root=$InstallDirectory"
if ($LASTEXITCODE -ne 0) { throw 'Vulkan SDK 依赖安装失败' }
