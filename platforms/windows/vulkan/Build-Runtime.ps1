# 由 x64 Windows Rust 构建在已配置静态 CRT 的环境里调用。Vulkan SDK 只用于编译，安装包使用系统的 Vulkan Loader。
[CmdletBinding()]
param(
    [Parameter(Mandatory)][string]$VulkanSdk,
    [Parameter(Mandatory)][string]$ReleaseDirectory,
    [Parameter(Mandatory)][string]$OutputDirectory
)
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
. (Join-Path $PSScriptRoot 'Runtime-Files.ps1')

$VulkanSdk = (Resolve-Path -LiteralPath $VulkanSdk).Path.Replace('\', '/')
foreach ($file in @('include/vulkan/vulkan.hpp', 'lib/vulkan-1.lib', 'tools/shaderc/glslc.exe')) {
    if (-not (Test-Path -LiteralPath (Join-Path $VulkanSdk $file) -PathType Leaf)) {
        throw "Vulkan SDK 缺少 $file"
    }
}

# llama.cpp 的 Vulkan 着色器由嵌套 CMake 工程生成。Ninja 和显式的 MSVC x64 环境能让该工程继承正确的编译器。
$vswhere = Join-Path ${env:ProgramFiles(x86)} 'Microsoft Visual Studio/Installer/vswhere.exe'
$vsInstall = & $vswhere -latest -products '*' -requires Microsoft.VisualStudio.Component.VC.Tools.x86.x64 -property installationPath
if (-not $vsInstall) { throw '找不到 Windows x64 MSVC 工具链' }
Import-Module (Join-Path $vsInstall 'Common7/Tools/Microsoft.VisualStudio.DevShell.dll')
Enter-VsDevShell -VsInstallPath $vsInstall -SkipAutomaticLocation -DevCmdArguments '-arch=x64 -host_arch=x64' | Out-Null
if (-not (Get-Command ninja -CommandType Application -ErrorAction SilentlyContinue)) {
    $ninjaDirectory = Join-Path $vsInstall 'Common7/IDE/CommonExtensions/Microsoft/CMake/Ninja'
    if (-not (Test-Path -LiteralPath (Join-Path $ninjaDirectory 'ninja.exe') -PathType Leaf)) {
        throw '找不到用于生成 Vulkan 着色器的 Ninja'
    }
    $env:PATH = "$ninjaDirectory;$env:PATH"
}
$env:CMAKE_GENERATOR_x86_64_pc_windows_msvc = 'Ninja'

$oldSdk = $env:VULKAN_SDK
$oldPrefix = $env:MSIME_TRANSLATION_VULKAN_SDK
$oldShared = $env:LLAMA_BUILD_SHARED_LIBS
$oldTargetDirectory = $env:CARGO_TARGET_DIR
$shortDrive = $null
try {
    # 着色器子工程的编译器探针会越过 MSVC 的路径长度上限。盘符只给现有 target 一个短别名，产物仍在原处。
    foreach ($letter in @('Z', 'Y', 'X', 'W', 'V')) {
        $volume = "${letter}:"
        if (Get-PSDrive -Name $letter -ErrorAction SilentlyContinue) { continue }
        & subst.exe $volume (Resolve-Path -LiteralPath $oldTargetDirectory).Path
        if ($LASTEXITCODE -eq 0) { $shortDrive = $volume; break }
    }
    if (-not $shortDrive) { throw '无法给 Vulkan 着色器构建分配临时的 target 盘符别名' }
    $env:CARGO_TARGET_DIR = "$shortDrive/"
    $env:VULKAN_SDK = $VulkanSdk
    $env:MSIME_TRANSLATION_VULKAN_SDK = $VulkanSdk
    $env:LLAMA_BUILD_SHARED_LIBS = '0'
    & cargo build --locked --release --target x86_64-pc-windows-msvc -p msime-host-api --features onnx-rerank,local-translation-vulkan
    if ($LASTEXITCODE -ne 0) { throw 'Windows Vulkan 宿主编译失败' }

    New-Item -Type Directory -Force -Path $OutputDirectory | Out-Null
    foreach ($file in $translationVulkanHostFiles) {
        Copy-Item -LiteralPath (Join-Path $ReleaseDirectory $file) -Destination $OutputDirectory -Force
    }
    foreach ($headers in @('vulkan-headers', 'spirv-headers')) {
        Copy-Item -LiteralPath (Join-Path $VulkanSdk "share/$headers/copyright") -Destination (Join-Path $OutputDirectory "$headers-LICENSE.txt") -Force
    }
    & (Join-Path $PSScriptRoot '../Test-StaticRuntime.ps1') -Path $OutputDirectory -AdditionalForbiddenImports 'vulkan-1.dll'
    # 只在本次编译的整套文件暂存完毕后，允许客户端构建读取此产物。
    [IO.File]::WriteAllText((Join-Path $OutputDirectory 'complete'), "")
} finally {
    $env:VULKAN_SDK = $oldSdk
    $env:MSIME_TRANSLATION_VULKAN_SDK = $oldPrefix
    $env:LLAMA_BUILD_SHARED_LIBS = $oldShared
    $env:CARGO_TARGET_DIR = $oldTargetDirectory
    if ($shortDrive) { & subst.exe $shortDrive /D }
}
