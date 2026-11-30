<#
.SYNOPSIS
Point the input method's Server at the NSGo settings app, or back at the WinUI settings window.

.DESCRIPTION
The Server opens the settings (tray -> 设置, 主题, 词库, 关于 and the first-run window) with the program MSIME_CLIENT_SETTINGS_COMMAND names when it is an absolute path to an existing file, and with msime-client-settings.exe beside itself otherwise (server_main.cpp, ShellSurfaces.h shell_executable); panels such as emoji and handwriting always open in MSIME.exe or the native panel host. This script sets or removes that variable for the current user, as `setx MSIME_CLIENT_SETTINGS_COMMAND <exe>` does, so removing it is all it takes to go back to WinUI.

Enabling also copies the installed package's edition declaration (edition.json in the server directory) beside the app, or removes a stale one when the package declares none (the full edition): the core reads its edition, and with it the pipe, data directory and feature names, from the file beside the running executable, which is this app's. It copies msime-mcp.exe from the server directory when the staged folder has none, as msime_client_mcp_status looks for it beside the app.

The Server reads the variable once when it starts, and it is started with the environment of whoever starts it (the watchdog, or the application the TSF module runs in), so sign out and back in after changing it.

.PARAMETER Disable
Remove the variable: the Server opens the WinUI settings window again.

.PARAMETER Executable
The NSGo settings app; the msime-settings-nsgo.exe beside this script by default.

.PARAMETER ServerDirectory
The input method's server directory. By default the directory of ServerPath under the one HKLM\SOFTWARE\Metasequoia\MetasequoiaIME-* key that has it; with several editions installed, name the one to use.
#>
[CmdletBinding()]
param(
    [switch]$Disable,
    [string]$Executable = (Join-Path $PSScriptRoot 'msime-settings-nsgo.exe'),
    [string]$ServerDirectory
)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

$variable = 'MSIME_CLIENT_SETTINGS_COMMAND'

if ($Disable) {
    [Environment]::SetEnvironmentVariable($variable, $null, 'User')
    Write-Output "Removed $variable. Sign out and back in: the Server then opens the WinUI settings window again."
    return
}

if (-not [IO.Path]::IsPathRooted($Executable) -or -not (Test-Path -LiteralPath $Executable -PathType Leaf)) {
    throw "$Executable is not the NSGo settings app."
}
$Executable = (Resolve-Path -LiteralPath $Executable).ProviderPath
$appDirectory = Split-Path -Parent $Executable
if (-not (Test-Path -LiteralPath (Join-Path $appDirectory 'msime_host_api.dll') -PathType Leaf)) {
    throw "msime_host_api.dll is not beside $Executable; stage the folder with packaging/windows/stage.sh."
}

if (-not $ServerDirectory) {
    $installed = @()
    $root = 'HKLM:\SOFTWARE\Metasequoia'
    if (Test-Path -LiteralPath $root) {
        foreach ($key in Get-ChildItem -LiteralPath $root) {
            if ($key.PSChildName -notlike 'MetasequoiaIME-*') { continue }
            $serverPath = $key.GetValue('ServerPath')
            if ($serverPath -is [string] -and [IO.Path]::IsPathRooted($serverPath)) {
                $installed += Split-Path -Parent $serverPath
            }
        }
    }
    if ($installed.Count -eq 0) {
        throw 'No installed input method found; pass -ServerDirectory.'
    }
    if ($installed.Count -gt 1) {
        throw "Several editions are installed ($($installed -join ', ')); pass -ServerDirectory."
    }
    $ServerDirectory = $installed[0]
}
if (-not (Test-Path -LiteralPath (Join-Path $ServerDirectory 'msime-client-settings.exe') -PathType Leaf)) {
    throw "$ServerDirectory is not the input method's server directory."
}
if ([string]::Equals($appDirectory.TrimEnd('\'), $ServerDirectory.TrimEnd('\'), [StringComparison]::OrdinalIgnoreCase)) {
    throw 'Keep the app out of the server directory: the installer deletes that directory on every upgrade.'
}

$declaration = Join-Path $ServerDirectory 'edition.json'
$staged = Join-Path $appDirectory 'edition.json'
if (Test-Path -LiteralPath $declaration -PathType Leaf) {
    Copy-Item -LiteralPath $declaration -Destination $staged -Force
} elseif (Test-Path -LiteralPath $staged) {
    Remove-Item -LiteralPath $staged -Force
}
$mcp = Join-Path $appDirectory 'msime-mcp.exe'
$installedMcp = Join-Path $ServerDirectory 'msime-mcp.exe'
if (-not (Test-Path -LiteralPath $mcp -PathType Leaf) -and (Test-Path -LiteralPath $installedMcp -PathType Leaf)) {
    Copy-Item -LiteralPath $installedMcp -Destination $mcp
}

[Environment]::SetEnvironmentVariable($variable, $Executable, 'User')
Write-Output "Set $variable to $Executable for $ServerDirectory. Sign out and back in: the Server then opens the NSGo settings, and panels still open in MSIME.exe."
