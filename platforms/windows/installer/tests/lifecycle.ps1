$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
# Upgrade and uninstall contracts in msime_setup.iss: which processes are stopped, which data directory the uninstaller removes, and which permissions the data directory is given. These read the script; they do not install anything.

# The tracked .iss files must keep their UTF-8 BOM. Inno Setup before 6.3 reads a BOM-less script in the system ANSI code page, and the Windows 7 pipeline compiles the committed files with 6.2.2 without passing them through Prepare-PackageFiles.ps1's BOM-restoring rewrite, so the Chinese strings (the Start menu uninstall entry, the [Code] messages, the edition display names) would ship garbled (#10638). package-files.ps1 only checks the copy after that rewrite, and Get-Content drops the BOM, so this reads raw bytes.
foreach ($iss in 'msime_setup.iss', 'editions.iss') {
    $issBytes = [IO.File]::ReadAllBytes((Join-Path $PSScriptRoot "../$iss"))
    if ($issBytes.Length -lt 3 -or $issBytes[0] -ne 0xEF -or $issBytes[1] -ne 0xBB -or $issBytes[2] -ne 0xBF) {
        throw "$iss lost its UTF-8 BOM; Inno Setup 6.2.2 on the Windows 7 pipeline would read its Chinese text in the ANSI code page"
    }
}
$script = Get-Content -LiteralPath (Join-Path $PSScriptRoot '../msime_setup.iss') -Raw -Encoding utf8
$script = $script -replace '\\\r?\n\s*', ' '
function Get-Block([string]$Begin, [string]$End) {
    $first = $script.IndexOf($Begin)
    $last = if ($first -ge 0) { $script.IndexOf($End, $first + $Begin.Length) } else { -1 }
    if ($first -lt 0 -or $last -lt 0) { throw "Missing installer block: $Begin" }
    $script.Substring($first, $last - $first)
}

# ---- 不带 ARM64 的本机包 ----
# Prepare-PackageFiles.ps1 -SkipArm64 不暂存 tsf_dll\arm64。两条 Arm64X 安装条目只在它存在时编进包；没有它时 Windows on Arm 上没有能注册的 TIP，InitializeSetup 必须拒绝安装，而不是装出一个打不了字的输入法。
if (-not [regex]::IsMatch($script, '#if DirExists\(MySourceRoot \+ "\\tsf_dll\\arm64"\)\s*#define HasArm64Tip')) {
    throw 'The installer no longer detects whether the Arm64X TIP was staged'
}
$arm64Entries = [regex]::Matches($script, '(?s)#ifdef HasArm64Tip\s*(.*?)#endif')
if ($arm64Entries.Count -ne 1 -or ([regex]::Matches($arm64Entries[0].Groups[1].Value, 'tsf_dll\\arm64\\')).Count -ne 2 -or
    ([regex]::Matches($script.Replace($arm64Entries[0].Value, ''), 'tsf_dll\\arm64\\')).Count -ne 0) {
    throw 'Arm64X install entries must be compiled only when tsf_dll\arm64 was staged'
}
$initialize = Get-Block 'function InitializeSetup: Boolean;' 'WebView2Version := ReadWebView2Version;'
if (-not [regex]::IsMatch($initialize, '(?s)#ifndef HasArm64Tip.*?if IsArm64 then.*?Result := False;\s*exit;.*?#endif')) {
    throw 'A package without the Arm64X TIP does not refuse Windows on Arm'
}
# 只有本机入口传 FastCompression；发布包（不传这个定义）必须仍是 lzma2。
if (-not [regex]::IsMatch($script, '#ifdef FastCompression\s*Compression=lzma2/fast\s*#else\s*Compression=lzma2\s*#endif') -or
    ([regex]::Matches($script, '(?m)^Compression=')).Count -ne 2) {
    throw 'Release packages must keep lzma2; only the local FastCompression define may switch to lzma2/fast'
}

# ---- processes stopped before files are replaced or removed ----
# 两种构建的安装器与 Server 必须选择相同的设置和面板入口；分别核对编译分支。现代分支另有 MSIME_WINDOWS_PANEL_HOST=native 时的原生面板宿主，它和缺省的 MSIME.exe 都随包安装；Win7 分支只有自己的原生面板。
$shell = Get-Content -LiteralPath (Join-Path $PSScriptRoot '../../src/system/ShellSurfaces.h') -Raw -Encoding UTF8
$branches = [regex]::Match($shell, '(?s)#if defined\(MSIME_WINDOWS7_CLIENT\) && MSIME_WINDOWS7_CLIENT\s*(.*?)#else\s*(.*?)#endif')
if (-not $branches.Success) { throw 'Missing explicit Win7/modern shell branches' }
foreach ($variant in @(@(1, 'msime-client-settings-win7.exe', 'msime-client-panels-win7.exe', ''), @(2, 'msime-client-settings.exe', 'MSIME.exe', 'msime-client-panels.exe'))) {
    $body = $branches.Groups[$variant[0]].Value
    $names = [regex]::Match($body, 'if \(request\.panel\.empty\(\)\)\s*return\s*\{L"([^"]+)"\};\s*(?:if \(panel_host == PanelHost::Native\)\s*return\s*\{L"([^"]+)"\};\s*)?return\s*\{L"([^"]+)"\};')
    if (-not $names.Success -or $names.Groups[1].Value -cne $variant[1] -or $names.Groups[3].Value -cne $variant[2] -or
        $names.Groups[2].Value -cne $variant[3] -or
        -not $script.Contains(('#define MySettingsExeName "' + $variant[1] + '"'))) {
        throw "Installer/Server entry mismatch: $($variant[1])"
    }
}
# Every edition, full included, stops the processes whose executable is inside its own server directory, not by image name: the editions' processes share names, and taskkill /IM would also stop the other editions installed side by side. The Watchdog stops first, or it restarts the Server.
$stop = Get-Block 'procedure StopImeProcesses;' 'procedure DeleteWatchdogLogonTask;'
$watchdogFirst = $stop.IndexOf("StopProcessesUnder(ServerDir, 'MetasequoiaImeWatchdog');")
$rest = $stop.IndexOf("StopProcessesUnder(ServerDir, '');")
if ($watchdogFirst -lt 0 -or $rest -lt 0 -or $watchdogFirst -gt $rest) {
    throw 'StopImeProcesses must stop the Watchdog first and then everything else under the server directory'
}
if (-not $stop.Contains("ServerDir := ExpandConstant('{autopf}\{#MyEditionInstallDir}\server');")) {
    throw 'StopImeProcesses does not stop processes under its own server directory'
}
if ($script.Contains('taskkill.exe') -or $script.Contains('procedure StopProcess(')) {
    throw 'The installer stops processes by image name, which also stops the other installed editions'
}
$prepare = Get-Block 'function PrepareToInstall' 'procedure CurStepChanged'
$uninstall = Get-Block 'procedure CurUninstallStepChanged' 'else if CurUninstallStep = usPostUninstall'
# ---- the 64-bit TIP's copy in System32 ----
# A Setup compiled with Inno Setup 7 is a 32-bit process whose [Code] file functions and Exec are redirected to SysWOW64, so the System32 copy is probed and removed only through tools launched with ExecNativeSys (ExecWithNativeSysDir under 7), never DirExists or DelTree. An upgrade keeps only its own version directory; uninstall removes them all. GetVersionDir avoids a version directory still waiting for its restart-time deletion.
$systemCleanup = Get-Block 'procedure TryDeleteSystemVersionDirs' 'procedure TryDeleteOldVersionDirs'
$nativePowerShell = "\{#ExecNativeSys\}\(\s*ExpandConstant\('\{sys\}\\WindowsPowerShell\\v1\.0\\powershell\.exe'\)"
if ($systemCleanup -notmatch $nativePowerShell -or
    -not $systemCleanup.Contains('[IntPtr]::Size -ne 8') -or
    -not $systemCleanup.Contains('if not IsWin64 then') -or
    $systemCleanup.Contains('-Directory') -or
    $systemCleanup.Contains('DelTree(')) {
    throw 'System32 TIP cleanup does not run in a 64-bit PowerShell'
}
$stopUnder = Get-Block 'procedure StopProcessesUnder' 'procedure StopImeProcesses'
if ($stopUnder -notmatch $nativePowerShell) {
    throw 'StopProcessesUnder starts a 32-bit PowerShell under Inno Setup 7, which cannot read 64-bit process paths'
}
$systemProbe = Get-Block 'function SystemDirExists' 'function GetVersionDir'
if ($systemProbe -notmatch "\{#ExecNativeSys\}\(\s*ExpandConstant\('\{sys\}\\cmd\.exe'\)") {
    throw 'SystemDirExists does not reach the native System32'
}
if (-not $prepare.Contains('TryDeleteSystemVersionDirs(VersionDirName);')) {
    throw 'An upgrade does not remove the older System32 TIP directories'
}
$postUninstallStart = $script.IndexOf('else if CurUninstallStep = usPostUninstall')
if ($postUninstallStart -lt 0 -or -not $script.Substring($postUninstallStart).Contains("TryDeleteSystemVersionDirs('');")) {
    throw 'Uninstall does not remove the System32 TIP directories'
}
$versionDir = Get-Block 'function GetVersionDir' 'function IsUserConfigFile'
if (-not $versionDir.Contains('SystemDirExists(ExpandConstant(') -or -not $versionDir.Contains("'{#MySystemTipDir}\' + Candidate))")) {
    throw 'GetVersionDir does not skip a System32 version directory that still exists'
}
foreach ($block in @($prepare, $uninstall)) {
    if (-not $block.Contains('StopImeProcesses;') -or $block.Contains('StopProcessesUnder(')) {
        throw 'Upgrade or uninstall stops processes outside StopImeProcesses'
    }
}
$flatPrepare = $prepare -replace '\s+', ' '
$serverRemoval = $flatPrepare.IndexOf("TryDeleteTree(ExpandConstant( '{autopf}\{#MyEditionInstallDir}\server'))")
if ($serverRemoval -lt 0 -or $flatPrepare.IndexOf('StopImeProcesses;') -gt $serverRemoval) {
    throw 'Upgrade removes the server directory before stopping its processes'
}
# 轻量包不带 server 目录里的词库和其他数据，删掉整个目录 Server 就起不来；清空 server 目录只能在完整包的分支里。
$fullOnly = [regex]::Match($flatPrepare, '#ifndef LightPackage (.*?)#endif')
if (-not $fullOnly.Success -or -not $fullOnly.Groups[1].Value.Contains("TryDeleteTree(ExpandConstant( '{autopf}\{#MyEditionInstallDir}\server'))") -or
    ($flatPrepare.Replace($fullOnly.Value, '')).Contains("{#MyEditionInstallDir}\server'))")) {
    throw 'A light package deletes the server directory, including the dictionaries it does not carry'
}

# ---- the uninstaller removes the data directory it recorded ----
# DataDir carries uninsdeletevalue, so it is gone by usPostUninstall; reading it there falls back to the default and a custom directory is never removed.
$initialize = Get-Block 'function InitializeUninstall' 'procedure StopProcessesUnder'
if (-not $initialize.Contains('ResolvePreviousDataDir;')) {
    throw 'InitializeUninstall does not capture DataDir before the registry values are removed'
}
$postStart = $script.IndexOf('else if CurUninstallStep = usPostUninstall')
if ($postStart -lt 0) { throw 'Missing installer block: usPostUninstall' }
$post = $script.Substring($postStart)
if (-not $post.Contains('if RemoveUserDataOnUninstall and OwnsDataDir(ResolvePreviousDataDir) then') -or
    -not $post.Contains("DeleteDataDir(ResolvePreviousDataDir, '')") -or $post.Contains('GetDataDir(')) {
    throw 'usPostUninstall does not remove the data directory captured at uninstall start, or removes it without the user choosing to'
}

# 登录会话和匿名账号的密钥在 %LOCALAPPDATA%\<用户目录>\account，设置应用自己的目录在 %LOCALAPPDATA%\<Tauri 标识> 和 %APPDATA%\<Tauri 标识>（后者放下载的本机语音模型），都不在数据目录里。选了删除数据时它们也要删，否则「永久删除」之后刷新令牌还留在磁盘上；没选时一个都不碰。
if (-not ($post -replace '\s+', ' ').Contains('if RemoveUserDataOnUninstall then DeleteUserProfileData;')) {
    throw 'Removing the data on uninstall leaves the account session and the settings app directory behind'
}
$profileData = Get-Block 'procedure DeleteUserProfileData' 'function UninstallSwitchGiven'
foreach ($required in @(
        "UserDataDir := ExpandConstant('{localappdata}\{#MyEditionUserDataDir}');",
        "TryDeleteTree(UserDataDir + '\account');",
        'RemoveDir(UserDataDir);',
        "TryDeleteTree(ExpandConstant('{localappdata}\{#MyEditionTauriIdentifier}'));",
        "TryDeleteTree(ExpandConstant('{userappdata}\{#MyEditionTauriIdentifier}'));")) {
    if (-not $profileData.Contains($required)) {
        throw "DeleteUserProfileData does not remove the per-user account and settings app data: missing '$required'"
    }
}
if ($profileData.Contains("TryDeleteTree(UserDataDir);")) {
    throw 'DeleteUserProfileData deletes the whole user directory, including the usage statistics queue it does not own'
}
$editions = Get-Content -LiteralPath (Join-Path $PSScriptRoot '../editions.iss') -Raw -Encoding utf8
if ($editions -notmatch '#define MyEditionUserDataDir "[^"]+"' -or $editions -notmatch '#define MyEditionTauriIdentifier "[^"]+"') {
    throw 'editions.iss does not define the per-user directories the uninstaller removes'
}

# ---- 卸载默认保留数据目录 ----
# 只有 /REMOVEDATA 或交互卸载里用户点了「是」才删；/KEEPDATA 和静默卸载（winget、Scoop、Chocolatey）保留，交互卸载的默认按钮是「否」。决定要在 usUninstall 一开始做，在删除任何东西之前。
if (-not $uninstall.Contains('DecideUserDataRemoval;')) {
    throw 'usUninstall does not decide whether to keep the data directory before removing anything'
}
$decide = Get-Block 'procedure DecideUserDataRemoval' 'procedure CurUninstallStepChanged'
$flatDecide = ($decide -replace '\s+', ' ')
foreach ($required in @(
        "(not OwnsDataDir(DataDir)) or UninstallSwitchGiven('/KEEPDATA') then RemoveUserDataOnUninstall := False",
        "else if UninstallSwitchGiven('/REMOVEDATA') then RemoveUserDataOnUninstall := True",
        'else if UninstallSilent then RemoveUserDataOnUninstall := False',
        'mbConfirmation, MB_YESNO or MB_DEFBUTTON2, IDNO) = IDYES')) {
    if (-not $flatDecide.Contains($required)) {
        throw "DecideUserDataRemoval no longer keeps the data directory by default: missing '$required'"
    }
}
# 卸载删掉 HKLM 的 DataDir，重新安装只自动接上默认位置。对话框对自定义位置不能再说「重新安装后接着用」，要告诉用户重新选它或用 /DATADIR=。
if (-not $flatDecide.Contains("if CompareText(DataDir, ExpandConstant('{localappdata}\{#MyEditionInstallDir}')) = 0 then") -or
    -not $decide.Contains('/DATADIR=') -or -not $flatDecide.Contains("ReinstallHint + #13#10 +")) {
    throw 'The keep-data prompt promises that a custom data directory is picked up again on reinstall'
}
if ($script -notmatch 'ValueName: "DataDir";[^\r\n]*Flags: uninsdeletevalue') {
    throw 'DataDir registry value is no longer removed on uninstall'
}
# 几个版本可以和 msime-windows 同时安装。每个版本（包括 full）走同一个 OwnsDataDir，不认带着别的版本或 msime-windows 标记的目录，即使那是它自己的默认数据目录，所以不会接管、清理或删除别人的数据。
$owns = Get-Block 'function OwnsDataDir' 'procedure WriteDataDirMarker'
if ($script -notmatch "DataDirMarkerPrefix = '\{#MyDataDirMarkerPrefix\}';" -or
    -not $script.Contains("FindFirst(AddBackslash(Directory) + DataDirMarkerPrefix + '*', FindRec)") -or
    ([regex]::Matches($owns, [regex]::Escape('(not HasOtherEditionDataDirMarker(Directory)) and'))).Count -ne 1 -or
    $owns.Contains('#if')) {
    throw 'An edition may own a data directory that carries another edition''s marker'
}
# The marker check only looks at a directory's top level. One edition's data directory can still sit inside another's, so the installer refuses a data directory that overlaps another edition's (registered or default), and removing a data directory leaves another edition's directory inside it alone.
$validation = Get-Block 'function DataDirRejectionReason' 'procedure DataDirBrowseClick'
$remove = Get-Block 'procedure DeleteDataDir' 'function IsMigratedDataItem'
if (-not $validation.Contains('Overlap := OtherEditionDataDirWithin(Directory);') -or
    -not $validation.Contains('Overlap := OtherEditionDataDirAround(Directory);') -or
    -not $remove.Contains("if OtherEditionDataDirAround(Directory) <> '' then") -or
    -not $remove.Contains("(OtherEditionDataDirWithin(ItemPath) = '')") -or
    -not $script.Contains("RegistryKeys := '{#MyOtherEditionRegistryKeys}';") -or
    -not $script.Contains("InstallDirs := '{#MyOtherEditionInstallDirs}';")) {
    throw 'A data directory may overlap another edition''s, and removing it may delete the other edition''s data'
}
# A failed upgrade must not strip the marker that lets a retry or the uninstaller recognise the directory.
$preserved = Get-Block 'function IsPreservedAppDataItem' 'function InitializeUninstall'
if (-not $preserved.Contains('(CompareText(FileName, DataDirMarkerName) = 0)')) {
    throw 'Upgrade cleanup deletes the data-directory ownership marker'
}

# 用户自己的辅助码表放在 DataDir\helpcodes\custom（#10707）：升级清掉安装包的内置码表时留下它；删 server 目录、清安装包条目之前，先把以前放在 server\resources\helpcodes\custom 的表搬过来。
$helpcodes = Get-Block 'procedure CleanPackageHelpcodes' 'procedure CleanAppDataExceptUserFiles;'
if (-not $helpcodes.Contains("(CompareText(FindRec.Name, 'custom') <> 0)")) {
    throw 'Upgrade cleanup deletes the user helpcode tables in DataDir\helpcodes\custom'
}
$clean = Get-Block 'procedure CleanAppDataExceptUserFiles;' 'procedure TryDeleteSystemVersionDirs'
if (-not $clean.Contains('CleanPackageHelpcodes(ItemPath)')) {
    throw 'Upgrade cleanup removes DataDir\helpcodes as a whole'
}
$adopt = $prepare.IndexOf("AdoptCustomHelpcodes(ExpandConstant('{autopf}\{#MyEditionInstallDir}\server\resources\helpcodes\custom'));")
$serverMatch = [regex]::Match($prepare, "TryDeleteTree\(ExpandConstant\(\s*'\{autopf\}\\\{#MyEditionInstallDir\}\\server'\)\);")
$serverGone = if ($serverMatch.Success) { $serverMatch.Index } else { -1 }
$packageGone = $prepare.IndexOf('CleanAppDataExceptUserFiles;')
if ($adopt -lt 0 -or $serverGone -lt 0 -or $packageGone -lt 0 -or $adopt -gt $serverGone -or $adopt -gt $packageGone) {
    throw 'The custom helpcode tables under server\resources are not kept before the server directory is deleted'
}

# ---- the medium-integrity Server and settings window can write the data directory ----
if ($script -notmatch '(?m)^Name: "\{code:GetDataDir\}"; Permissions: users-modify') {
    throw 'The data directory is not created with Users modify permission'
}
$ensure = Get-Block 'procedure EnsureImeUserDataDir;' 'function CreateWatchdogLogonTask: Boolean;'
foreach ($needle in @("AppDataPath := GetDataDir('')", '/grant *S-1-5-32-545:(OI)(CI)M /T /C /Q', '/remove:g *S-1-15-2-1 /T /C /Q', '/remove:g *S-1-15-2-2 /T /C /Q', '/setintegritylevel (OI)(CI)M /T /C /Q')) {
    if (-not $ensure.Contains($needle)) { throw "EnsureImeUserDataDir is missing $needle" }
}
$postInstall = Get-Block 'if CurStep = ssPostInstall then' 'procedure CurUninstallStepChanged'
$networkChoice = $postInstall.IndexOf('ApplyNetworkChoiceToUserConfig;')
$permissions = $postInstall.IndexOf('EnsureImeUserDataDir;')
if ($permissions -lt 0 -or $networkChoice -lt 0 -or $permissions -lt $networkChoice) {
    throw 'Data-directory permissions are not applied after everything the installer writes there'
}

& (Join-Path $PSScriptRoot 'version-directory-cleanup.ps1')
Write-Output 'Installer stops every IME process, removes the recorded DataDir, and opens it to the user'
