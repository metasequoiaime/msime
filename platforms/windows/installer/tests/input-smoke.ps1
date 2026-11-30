param(
    [Parameter(Mandatory)][string]$Installer,
    # 安装包所属的版本（shared/contracts/editions.json 里有 Windows 段的 id）。安装目录、管道名和 TIP 都按它取。
    [ValidatePattern('^[a-z][a-z0-9]*$')][string]$Edition = 'full',
    # 同一版本、同一架构编出的 windows7-tsf-desktop.exe（tests/ui/windows7_tsf_desktop.cpp），它在自己起的编辑器进程里激活本版本的 TIP，用真实虚拟键输入拼音，等装好的 Server 弹出候选窗，再按空格核对上屏的中文。
    [Parameter(Mandatory)][string]$Probe,
    [ValidateRange(30, 600)][int]$TimeoutSeconds = 180
)
# Installs the package on a disposable interactive Windows machine, starts the installed Server the way the logon task does, and types through the installed TIP into an editor the probe owns: the keys go through TSF to the Server, which shows its candidate window and commits the selected text. On Windows on Arm everything here runs natively: the probe and its editor load the ARM64 half of the Arm64X TIP, and the Server is the ARM64 one. install-smoke.ps1 checks what the package leaves on disk and in the registry and that it uninstalls cleanly; this script only checks that typing works, so a TIP still loaded somewhere after it does not matter, and the uninstall at the end is best effort. Requires an elevated session; the release runner is one.
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
$Installer = (Resolve-Path -LiteralPath $Installer).Path
$Probe = (Resolve-Path -LiteralPath $Probe).Path

$editions = Get-Content -LiteralPath (Join-Path $PSScriptRoot '../../../../shared/contracts/editions.json') -Raw -Encoding UTF8 | ConvertFrom-Json
$identity = @($editions.editions | Where-Object { $_.id -ceq $Edition -and $null -ne $_.platforms.windows })
if ($identity.Count -ne 1) { throw "Edition $Edition has no Windows identifiers" }
$identity = $identity[0].platforms.windows
$serverDirectory = Join-Path (Join-Path $env:ProgramFiles $identity.install_dir) 'server'
$server = Join-Path $serverDirectory 'MetasequoiaImeServer.exe'
# shared/contracts/windows_ipc.h 的 FANY_IME_NAMED_PIPE 加版本的名字后缀。
$pipe = "\\.\pipe\FanyImeNamedPipe$($identity.name_suffix)"
$logs = Join-Path $env:RUNNER_TEMP "msime-input-smoke-$Edition"
New-Item -ItemType Directory -Force -Path $logs | Out-Null
$dataDir = Join-Path $env:RUNNER_TEMP "msime-input-smoke-data-$Edition"
if (Test-Path -LiteralPath $dataDir) { Remove-Item -LiteralPath $dataDir -Recurse -Force }

# Test-Path does not reliably see named pipes; list the pipe namespace instead.
function Test-Pipe { @([IO.Directory]::GetFiles('\\.\pipe\') | Where-Object { $_ -ieq $pipe }).Count -gt 0 }
function Stop-Installed {
    # Server、它拉起的看门狗和面板都从安装目录运行；按路径停，不碰别的进程。
    Get-Process | Where-Object { $_.Path -and $_.Path.StartsWith($serverDirectory, [StringComparison]::OrdinalIgnoreCase) } |
        ForEach-Object { Write-Output "stopping $($_.ProcessName) ($($_.Id))"; Stop-Process -Id $_.Id -Force -ErrorAction SilentlyContinue }
}

$install = Start-Process -FilePath $Installer -ArgumentList '/VERYSILENT', '/SUPPRESSMSGBOXES', '/NORESTART', "/DATADIR=`"$dataDir`"", "/LOG=`"$logs\install.log`"" -Wait -PassThru
if ($install.ExitCode -ne 0) { Get-Content -LiteralPath "$logs\install.log" -Tail 60; throw "installer exited with $($install.ExitCode)" }

$failure = $null
$serverProcess = $null
try {
    # The Server runs natively: ARM64 on Windows on Arm, x64 elsewhere.
    $onArm = [Runtime.InteropServices.RuntimeInformation]::OSArchitecture -eq [Runtime.InteropServices.Architecture]::Arm64
    & (Join-Path $PSScriptRoot '../../Test-PortableExecutable.ps1') -LiteralPath $server -Architecture $(if ($onArm) { 'arm64' } else { 'x64' }) -Kind exe
    # --production is how the Watchdog starts it after logon; it starts the Watchdog in turn.
    $serverProcess = Start-Process -FilePath $server -ArgumentList '--production' -PassThru
    $deadline = (Get-Date).AddSeconds(60)
    while (-not (Test-Pipe) -and (Get-Date) -lt $deadline) {
        if ($serverProcess.HasExited) { throw "installed Server exited with $($serverProcess.ExitCode) before it listened" }
        Start-Sleep -Milliseconds 500
    }
    if (-not (Test-Pipe)) { throw "installed Server did not listen on $pipe within 60 seconds" }
    Write-Output "ok: installed Server listens on $pipe"

    # windows-11-arm 的镜像开机后停在 Windows 11 首次登录的隐私设置页（「Choose privacy settings for your device」），这个全屏的 Windows.UI.Core.CoreWindow 一直占着前台，探针的编辑器激活不了；关掉它之后，前台还会依次落到搜索（SearchHost）和开始菜单（StartMenuExperienceHost）的 CoreWindow 上。只在一次性的 GitHub Actions runner 上，把占着前台的 CoreWindow 所在的进程逐个关掉（最多五次），开发机上不碰。
    if ($env:GITHUB_ACTIONS -eq 'true') {
        Add-Type -Namespace MsimeInputSmoke -Name Foreground -MemberDefinition @'
[DllImport("user32.dll")] public static extern IntPtr GetForegroundWindow();
[DllImport("user32.dll")] public static extern uint GetWindowThreadProcessId(IntPtr window, out uint process);
[DllImport("user32.dll", CharSet = CharSet.Unicode)] public static extern int GetClassName(IntPtr window, System.Text.StringBuilder name, int size);
'@
        for ($attempt = 0; $attempt -lt 5; $attempt++) {
            $holder = [MsimeInputSmoke.Foreground]::GetForegroundWindow()
            if ($holder -eq [IntPtr]::Zero) { break }
            $type = [Text.StringBuilder]::new(256)
            [void][MsimeInputSmoke.Foreground]::GetClassName($holder, $type, $type.Capacity)
            if ($type.ToString() -ne 'Windows.UI.Core.CoreWindow') { break }
            $owner = 0
            [void][MsimeInputSmoke.Foreground]::GetWindowThreadProcessId($holder, [ref]$owner)
            $process = Get-Process -Id $owner -ErrorAction SilentlyContinue
            Write-Output "closing the full-screen $($type) of $($process.ProcessName) ($owner) that holds the foreground"
            Stop-Process -Id $owner -Force -ErrorAction SilentlyContinue
            Start-Sleep -Seconds 2
        }
    }
    $stdout = Join-Path $logs 'probe.out'
    $stderr = Join-Path $logs 'probe.err'
    $probeProcess = Start-Process -FilePath $Probe -ArgumentList '--desktop', '--own-editor' -RedirectStandardOutput $stdout -RedirectStandardError $stderr -PassThru
    if (-not $probeProcess.WaitForExit($TimeoutSeconds * 1000)) {
        $probeProcess.Kill($true)
        $failure = "the TSF input probe did not finish within $TimeoutSeconds seconds"
    } elseif ($probeProcess.ExitCode -ne 0) {
        $failure = "the TSF input probe failed with $($probeProcess.ExitCode)"
    }
    foreach ($output in $stdout, $stderr) {
        if (Test-Path -LiteralPath $output) { Get-Content -LiteralPath $output | ForEach-Object { Write-Output "probe: $_" } }
    }
    if ($null -eq $failure) { Write-Output 'ok: real keys through the installed TIP reached the installed Server and committed Chinese text' }
} catch {
    $failure = $_.Exception.Message
} finally {
    # 失败时留一张桌面截图：前台被谁占着、候选窗有没有出现，日志里看不出来。arm64 作业把这个目录作为产物上传。
    if ($null -ne $failure) {
        try {
            Add-Type -AssemblyName System.Drawing, System.Windows.Forms
            $screen = [System.Windows.Forms.SystemInformation]::VirtualScreen
            $bitmap = [System.Drawing.Bitmap]::new($screen.Width, $screen.Height)
            $graphics = [System.Drawing.Graphics]::FromImage($bitmap)
            $graphics.CopyFromScreen($screen.Left, $screen.Top, 0, 0, $bitmap.Size)
            $bitmap.Save((Join-Path $logs 'desktop.png'), [System.Drawing.Imaging.ImageFormat]::Png)
            $graphics.Dispose(); $bitmap.Dispose()
        } catch {
            Write-Output "desktop screenshot failed: $($_.Exception.Message)"
        }
    }
    Stop-Installed
    $diagnostic = Join-Path $dataDir 'logs\server.log'
    if ($null -ne $failure -and (Test-Path -LiteralPath $diagnostic)) { Write-Output '---- server.log (tail) ----'; Get-Content -LiteralPath $diagnostic -Tail 40 }
    $uninstaller = Join-Path (Split-Path -Parent $serverDirectory) 'unins000.exe'
    if (Test-Path -LiteralPath $uninstaller) {
        Start-Process -FilePath $uninstaller -ArgumentList '/VERYSILENT', '/SUPPRESSMSGBOXES', '/NORESTART', '/REMOVEDATA', "/LOG=`"$logs\uninstall.log`"" -Wait
    }
}
if ($null -ne $failure) { throw $failure }
Write-Output 'Installed package accepts typing through TSF'
