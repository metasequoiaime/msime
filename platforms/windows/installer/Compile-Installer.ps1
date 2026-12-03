[CmdletBinding()]
param(
    [string]$IsccPath,
    [string]$IssPath = (Join-Path $PSScriptRoot 'msime_setup.iss'),
    # 产品版本，交给 ISCC 的 /DEdition（editions.iss 按它选出 AppId、安装目录、注册表键和安装包名）。full 不传这个定义，编译命令与引入版本之前相同。
    [ValidatePattern('^[a-z][a-z0-9]*$')][string]$Edition = 'full',
    [ValidateSet('', 'x64', 'x86')][string]$Windows7Architecture = '',
    [string]$SourceDirectory = '',
    [string]$OutputDirectory = '',
    [ValidatePattern('^$|^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$')][string]$TargetVersion = '',
    [switch]$Light,
    # 本机测试包用 lzma2/fast 压缩：轻量包实测 ISCC 从 1 分半降到 16 秒，安装包大约大四分之一。发布构建不传。
    [switch]$FastCompression
)

$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest

function Resolve-IsccPath {
    param([string]$ExplicitPath)

    if ($ExplicitPath) {
        if (-not (Test-Path -LiteralPath $ExplicitPath -PathType Leaf)) {
            throw "指定的 Inno Setup 编译器不存在：$ExplicitPath"
        }
        return (Resolve-Path -LiteralPath $ExplicitPath).Path
    }

    $pathCommand = Get-Command 'ISCC.exe' -CommandType Application -ErrorAction SilentlyContinue |
        Select-Object -First 1
    if ($pathCommand) {
        return $pathCommand.Source
    }

    $uninstallPaths = @(
        'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\*',
        'HKLM:\SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall\*',
        'HKCU:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\*'
    )
    $candidates = @(
        Get-ItemProperty -Path $uninstallPaths -ErrorAction SilentlyContinue |
            Where-Object {
                $displayName = $_.PSObject.Properties['DisplayName']
                $installLocation = $_.PSObject.Properties['InstallLocation']
                $displayName -and $displayName.Value -like 'Inno Setup*' -and
                    $installLocation -and $installLocation.Value
            } |
            Sort-Object {
                $displayVersion = $_.PSObject.Properties['DisplayVersion']
                try { [version]$displayVersion.Value } catch { [version]'0.0' }
            } -Descending |
            ForEach-Object {
                Join-Path $_.PSObject.Properties['InstallLocation'].Value 'ISCC.exe'
            }
    )

    $programRoots = @(
        ${env:ProgramFiles(x86)},
        $env:ProgramFiles,
        (Join-Path $env:LOCALAPPDATA 'Programs')
    ) | Where-Object { $_ }
    foreach ($version in @(7, 6)) {
        foreach ($root in $programRoots) {
            $candidates += Join-Path $root "Inno Setup $version\ISCC.exe"
        }
    }

    $candidate = $candidates |
        Where-Object { Test-Path -LiteralPath $_ -PathType Leaf } |
        Select-Object -First 1
    if ($candidate) {
        return $candidate
    }

    throw @'
找不到 Inno Setup 命令行编译器 ISCC.exe。请安装 Inno Setup 6.6 或更高版本，或通过
-IsccPath 参数传入 ISCC.exe 的完整路径。
'@
}

if (-not (Test-Path -LiteralPath $IssPath -PathType Leaf)) {
    throw "Inno Setup 脚本不存在：$IssPath"
}

$resolvedIssPath = (Resolve-Path -LiteralPath $IssPath).Path
$resolvedIsccPath = Resolve-IsccPath -ExplicitPath $IsccPath

Write-Host "Inno Setup 编译器：$resolvedIsccPath"
Write-Host "安装脚本：$resolvedIssPath"

$isccArgs = @()
if ($Windows7Architecture -ne '') { $isccArgs += "/DWindows7Architecture=$Windows7Architecture" }
if ($SourceDirectory -ne '') {
    if (-not [IO.Path]::IsPathRooted($SourceDirectory) -or -not (Test-Path -LiteralPath $SourceDirectory -PathType Container)) { throw 'SourceDirectory 必须是已存在的绝对目录' }
    $isccArgs += "/DMySourceRoot=$SourceDirectory"
}
if ($OutputDirectory -ne '') {
    if (-not [IO.Path]::IsPathRooted($OutputDirectory)) { throw 'OutputDirectory 必须是绝对目录' }
    $isccArgs += "/O$OutputDirectory"
}
if ($TargetVersion -ne '') { $isccArgs += "/DMyAppVersion=$TargetVersion" }
if ($Edition -ne 'full') {
    $isccArgs += "/DEdition=$Edition"
    Write-Host "版本：$Edition"
}
if ($Light) {
    $isccArgs += '/DLightPackage=1'
    Write-Host '轻量模式：安装包不含词库，输出文件名带 _light。'
}
if ($FastCompression) {
    $isccArgs += '/DFastCompression=1'
    Write-Host '快速压缩：lzma2/fast，只用于本机测试包。'
}
$isccArgs += $resolvedIssPath

Push-Location $PSScriptRoot
try {
    & $resolvedIsccPath @isccArgs
    if ($LASTEXITCODE -ne 0) {
        throw "Inno Setup 编译失败，退出码：$LASTEXITCODE"
    }
}
finally {
    Pop-Location
}

$resolvedOutput = if ($OutputDirectory -ne '') { $OutputDirectory } else { Join-Path $PSScriptRoot 'Output' }
Write-Host "安装包编译完成，输出目录：$resolvedOutput"
