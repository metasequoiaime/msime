# Exercise real entry scripts with synthetic stages: never build/sign/install.
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
$root = Join-Path ([IO.Path]::GetTempPath()) ('msime-local-entry-' + [Guid]::NewGuid())
$original = (Get-Location).Path
try {
    $installer = Join-Path $root 'platforms/windows/installer'
    # 桌面资源目录存在时入口不去下载它；这里只给一个空目录，暂存阶段是合成的。
    New-Item -ItemType Directory -Force $installer, (Join-Path $root 'notices'), (Join-Path $root 'target/desktop-resources') | Out-Null
    [IO.File]::WriteAllText((Join-Path $root 'notices/THIRD_PARTY_NOTICES.txt'), 'synthetic notices')
    foreach ($entry in @('test.ps1', 'test-light.ps1', 'Invoke-LocalInstall.ps1')) {
        Copy-Item (Join-Path $PSScriptRoot "../$entry") $installer
    }
    # 不传 -RustOutputs 时入口自己按架构调 Build-RustOutputs.ps1（默认 x64、x86），再交给 Build-Client.ps1；这个临时目录不是 git 工作区，算不出指纹，所以每次都编。
    $packageStages = @('Build-Client.ps1', 'Prepare-PackageFiles.ps1', 'Sign-PackageBinaries-Local.ps1',
        'Compile-Installer.ps1', 'Sign-Installer-Local.ps1', 'Install.ps1')
    $stages = @('Build-RustOutputs.ps1', 'Build-RustOutputs.ps1') + $packageStages
    foreach ($stage in @('Build-RustOutputs.ps1') + $packageStages) {
        $path = if ($stage -in 'Build-Client.ps1', 'Build-RustOutputs.ps1') { Join-Path $root "platforms/windows/$stage" } else { Join-Path $installer $stage }
        $body = @'
param($RepoRoot,$X64Dependencies,$X86Dependencies,$Generator,$TargetVersion,$NoticesDirectory,
      $DesktopResourcesDirectory,$ServerReleaseDirectory,$Tsf32ReleaseDirectory,$Tsf64ReleaseDirectory,$DesktopExecutable,$RustOutputs,
      $Architecture,$OutputDirectory,$Parallel,[switch]$LocalDevelopment,[switch]$SkipArm64,[switch]$Light,[switch]$ServerUiAccess,[switch]$FastCompression)
$global:InstallerProbeCalls.Add(@{ Stage = '@STAGE@'; Parameters = $PSBoundParameters })
if ($global:InstallerProbeCalls.Count -eq $global:InstallerProbeFailAt) {
    if ($global:InstallerProbeExit) { exit 23 }
    throw 'synthetic stage failure'
}
'@
        [IO.File]::WriteAllText($path, $body.Replace('@STAGE@', $stage))
    }
    $global:InstallerProbeCalls = [Collections.Generic.List[object]]::new()
    foreach ($entry in @('test.ps1', 'test-light.ps1')) {
        $global:InstallerProbeFailAt = 0
        $global:InstallerProbeExit = $false
        $global:InstallerProbeCalls.Clear()
        $parameters = @{ X64Dependencies = 'synthetic x64'; X86Dependencies = 'synthetic x86'; NoticesDirectory = 'notices'; TargetVersion = '2026.9.1' }
        & (Join-Path $installer $entry) @parameters
        if (($global:InstallerProbeCalls.Stage -join ',') -ne ($stages -join ',')) { throw 'Installer stage ordering mismatch' }
        $rustRoot = Join-Path $root 'target/windows-rust'
        foreach ($index in 0, 1) {
            $rust = $global:InstallerProbeCalls[$index].Parameters
            if ($rust.Architecture -ne @('x64', 'x86')[$index] -or $rust.OutputDirectory -ne $rustRoot -or $rust.RepoRoot -ne $root -or
                $rust.TargetVersion -ne '2026.9.1' -or -not $rust.LocalDevelopment) {
                throw 'Local Rust build arguments mismatch'
            }
        }
        $client = $global:InstallerProbeCalls[2].Parameters
        $prepare = $global:InstallerProbeCalls[3].Parameters
        if ($client.TargetVersion -ne '2026.9.1') {
            throw 'Release version did not reach Client build'
        }
        if (-not $client.ServerUiAccess) { throw 'Trusted local signing build lost UIAccess' }
        # 本机构建默认不编 ARM64，Rust 一半取刚编好的目录，CMake 并行度是本机逻辑处理器数。
        if ($client.RustOutputs -ne $rustRoot -or -not $client.SkipArm64 -or -not $prepare.SkipArm64 -or
            $client.Parallel -ne [Environment]::ProcessorCount) {
            throw 'Local Client build defaults mismatch'
        }
        # 本机测试包用快速压缩，发布构建不经过这个入口。
        if (-not $global:InstallerProbeCalls[5].Parameters.FastCompression) { throw 'Local package lost fast compression' }
        if ($prepare.RepoRoot -ne $root -or $prepare.ServerReleaseDirectory -ne 'target/windows-full/x64/bin' -or
            $prepare.Tsf32ReleaseDirectory -ne 'target/windows-full/x86/bin' -or $prepare.TargetVersion -ne '2026.9.1') {
            throw 'Client build/staging arguments mismatch'
        }
        foreach ($index in @(3, 5, 6, 7)) {
            if ([bool]$global:InstallerProbeCalls[$index].Parameters.Light -ne ($entry -eq 'test-light.ps1')) { throw 'Light mode not propagated' }
        }
        # -Arm64 时三个架构的 Rust 都编，Build-Client 和暂存都不跳过 ARM64。
        $global:InstallerProbeCalls.Clear()
        & (Join-Path $installer $entry) @parameters -Arm64
        $rustCalls = @($global:InstallerProbeCalls | Where-Object { $_.Stage -eq 'Build-RustOutputs.ps1' })
        if ((($rustCalls | ForEach-Object { $_.Parameters.Architecture }) -join ',') -ne 'x64,x86,arm64' -or
            $global:InstallerProbeCalls[3].Parameters.SkipArm64 -or $global:InstallerProbeCalls[4].Parameters.SkipArm64) {
            throw 'Arm64 local build mismatch'
        }
        foreach ($exitFailure in @($false, $true)) {
            for ($failure = 1; $failure -le $stages.Count; $failure++) {
                $global:InstallerProbeCalls.Clear()
                $global:InstallerProbeFailAt = $failure
                $global:InstallerProbeExit = $exitFailure
                $rejected = $false
                try { & (Join-Path $installer $entry) @parameters } catch { $rejected = $true }
                if (-not $rejected -or $global:InstallerProbeCalls.Count -ne $failure) { throw 'Installer continued after failure' }
                if ((Get-Location).Path -ne $original) { throw 'Installer leaked working directory' }
            }
        }
    }
    $global:InstallerProbeFailAt = 0
    $global:InstallerProbeExit = $false

    # 不传依赖前缀时取环境变量；-NoInstall 停在签安装包；-RustOutputs 以绝对路径交给 Build-Client；生成器总有值。
    $savedX64 = $env:MSIME_WINDOWS_X64_DEPS
    $savedX86 = $env:MSIME_WINDOWS_X86_DEPS
    try {
        $env:MSIME_WINDOWS_X64_DEPS = 'env x64'
        $env:MSIME_WINDOWS_X86_DEPS = 'env x86'
        foreach ($entry in @('test.ps1', 'test-light.ps1')) {
            $global:InstallerProbeCalls.Clear()
            & (Join-Path $installer $entry) -NoticesDirectory notices -TargetVersion 2026.9.1 -NoInstall -RustOutputs 'target/windows-rust'
            # 给了 -RustOutputs 就不再编 Rust。
            if (($global:InstallerProbeCalls.Stage -join ',') -ne (($packageStages | Select-Object -First 5) -join ',')) { throw 'NoInstall still launched the installer' }
            $build = $global:InstallerProbeCalls[0].Parameters
            if ($build.X64Dependencies -ne 'env x64' -or $build.X86Dependencies -ne 'env x86') { throw 'Dependency prefixes did not default from the environment' }
            if ($build.RustOutputs -ne (Join-Path $root 'target/windows-rust')) { throw 'RustOutputs did not reach Client build' }
            if (-not $build.Generator) { throw 'No CMake generator was resolved' }
        }
        # 入口在进程环境为空时还会读用户和系统环境变量；开发机上设过这两个变量时，缺依赖这一条测不了，只在干净的机器（CI）上核对。
        $env:MSIME_WINDOWS_X86_DEPS = $null
        $persisted = [Environment]::GetEnvironmentVariable('MSIME_WINDOWS_X86_DEPS', 'User') -or
            [Environment]::GetEnvironmentVariable('MSIME_WINDOWS_X86_DEPS', 'Machine')
        if ($persisted) {
            Write-Output 'Skipped the missing-prefix check: MSIME_WINDOWS_X86_DEPS is persisted on this machine'
        } else {
            $global:InstallerProbeCalls.Clear()
            $rejected = $false
            try { & (Join-Path $installer 'test.ps1') -NoticesDirectory notices -TargetVersion 2026.9.1 } catch { $rejected = $true }
            if (-not $rejected -or $global:InstallerProbeCalls.Count -ne 0) { throw 'Missing dependency prefix reached build/sign/install' }
        }
        # 进程环境为空、只有持久化的值时也能取到（setx 之后没重开的终端就是这种情况）。
        if ($persisted) {
            $global:InstallerProbeCalls.Clear()
            & (Join-Path $installer 'test-light.ps1') -NoticesDirectory notices -TargetVersion 2026.9.1 -NoInstall
            $clientCall = @($global:InstallerProbeCalls | Where-Object { $_.Stage -eq 'Build-Client.ps1' })[0]
            if ($clientCall.Parameters.X86Dependencies -ne [Environment]::GetEnvironmentVariable('MSIME_WINDOWS_X86_DEPS', 'User')) {
                throw 'Persisted dependency prefix was not read'
            }
        }
    } finally {
        $env:MSIME_WINDOWS_X64_DEPS = $savedX64
        $env:MSIME_WINDOWS_X86_DEPS = $savedX86
    }

    # Rust 产物按输入指纹复用：把临时目录变成 git 工作区（target/ 被忽略，和仓库一样），合成的产物齐全时，第二次运行跳过 Rust；改 crates/ 下的文件、改了目标版本或加 -RebuildRust 时重编；只改 platforms/windows 下的原生代码时照样复用。
    function global:rustc { 'rustc 0.0.0 (synthetic)' }
    function global:cargo { 'cargo 0.0.0 (synthetic)' }
    try {
        foreach ($arch in 'x64', 'x86') {
            foreach ($name in @('msime_host_api.dll', 'msime_host_api.dll.lib', 'msime_host_api_tip.dll') + @($(if ($arch -eq 'x64') { 'msime-mcp.exe', 'MSIME.exe' }))) {
                $path = Join-Path $root "target/windows-rust/$arch/$name"
                New-Item -ItemType Directory -Force (Split-Path -Parent $path) | Out-Null
                [IO.File]::WriteAllText($path, 'synthetic')
            }
        }
        New-Item -ItemType Directory -Force (Join-Path $root 'crates/engine'), (Join-Path $root 'platforms/windows/tsf') | Out-Null
        [IO.File]::WriteAllText((Join-Path $root 'crates/engine/lib.rs'), 'fn a() {}')
        [IO.File]::WriteAllText((Join-Path $root 'platforms/windows/tsf/tip.cpp'), 'int a;')
        [IO.File]::WriteAllText((Join-Path $root '.gitignore'), "target/`n")
        $gitParameters = @('-C', $root, '-c', 'user.name=synthetic', '-c', 'user.email=synthetic@example.invalid', '-c', 'commit.gpgsign=false')
        git @gitParameters init -q
        git @gitParameters add -A
        git @gitParameters commit -q -m synthetic
        if ($LASTEXITCODE -ne 0) { throw 'Could not create the synthetic git work tree' }
        $parameters = @{ X64Dependencies = 'synthetic x64'; X86Dependencies = 'synthetic x86'; NoticesDirectory = 'notices'; TargetVersion = '2026.9.1'; NoInstall = $true }
        function Get-RustBuildCount { @($global:InstallerProbeCalls | Where-Object { $_.Stage -eq 'Build-RustOutputs.ps1' }).Count }
        $cases = @(
            @('first run builds', { }, @{}, 2),
            @('unchanged inputs reuse', { }, @{}, 0),
            @('native-only change reuses', { [IO.File]::WriteAllText((Join-Path $root 'platforms/windows/tsf/tip.cpp'), 'int b;') }, @{}, 0),
            @('uncommitted Rust change rebuilds', { [IO.File]::WriteAllText((Join-Path $root 'crates/engine/lib.rs'), 'fn b() {}') }, @{}, 2),
            @('rebuilt outputs reuse', { }, @{}, 0),
            @('new untracked Rust file rebuilds', { [IO.File]::WriteAllText((Join-Path $root 'crates/engine/new.rs'), 'fn c() {}') }, @{}, 2),
            # 内容没变、只是把上面的改动提交掉，不该重编。
            @('committing unchanged content reuses', { git @gitParameters add -A; git @gitParameters commit -q -m change }, @{}, 0),
            @('uncommitted deletion rebuilds', { Remove-Item -LiteralPath (Join-Path $root 'crates/engine/new.rs') }, @{}, 2),
            @('committing the deletion reuses', { git @gitParameters add -A; git @gitParameters commit -q -m delete }, @{}, 0),
            @('version change rebuilds', { }, @{ TargetVersion = '2026.9.2' }, 2),
            @('forced rebuild', { }, @{ TargetVersion = '2026.9.2'; RebuildRust = $true }, 2),
            @('missing output rebuilds', { Remove-Item -LiteralPath (Join-Path $root 'target/windows-rust/x86/msime_host_api_tip.dll') }, @{ TargetVersion = '2026.9.2' }, 2))
        foreach ($case in $cases) {
            $name, $change, $extra, $expected = $case
            $arguments = $parameters.Clone()
            foreach ($key in $extra.Keys) { $arguments[$key] = $extra[$key] }
            & $change
            if ($name -eq 'missing output rebuilds') {
                # 合成的阶段不产出文件；重编之后补回来，后面的用例才有完整产物。
                $global:InstallerProbeCalls.Clear()
                & (Join-Path $installer 'test-light.ps1') @arguments
                [IO.File]::WriteAllText((Join-Path $root 'target/windows-rust/x86/msime_host_api_tip.dll'), 'synthetic')
            } else {
                $global:InstallerProbeCalls.Clear()
                & (Join-Path $installer 'test-light.ps1') @arguments
            }
            if ((Get-RustBuildCount) -ne $expected) { throw "Rust output reuse mismatch: $name" }
            $client = @($global:InstallerProbeCalls | Where-Object { $_.Stage -eq 'Build-Client.ps1' })[0].Parameters
            if ($client.RustOutputs -ne (Join-Path $root 'target/windows-rust')) { throw "Client build did not take the local Rust outputs: $name" }
        }
        # 某个架构的 Rust 构建失败时不留指纹，下一次照样重编。
        [IO.File]::WriteAllText((Join-Path $root 'crates/engine/lib.rs'), 'fn d() {}')
        $global:InstallerProbeCalls.Clear()
        $global:InstallerProbeFailAt = 2
        $rejected = $false
        try { & (Join-Path $installer 'test-light.ps1') @parameters } catch { $rejected = $true }
        $global:InstallerProbeFailAt = 0
        if (-not $rejected) { throw 'A failed Rust build did not stop the installation' }
        $global:InstallerProbeCalls.Clear()
        & (Join-Path $installer 'test-light.ps1') @parameters
        if ((Get-RustBuildCount) -ne 2) { throw 'A failed Rust build left a reusable fingerprint' }
    } finally {
        Remove-Item Function:/rustc, Function:/cargo -ErrorAction SilentlyContinue
    }

    Remove-Item -LiteralPath (Join-Path $root 'notices/THIRD_PARTY_NOTICES.txt')
    $global:InstallerProbeCalls.Clear()
    $rejected = $false
    try { & (Join-Path $installer 'test.ps1') @parameters } catch { $rejected = $true }
    if (-not $rejected -or $global:InstallerProbeCalls.Count -ne 0) { throw 'Missing notices reached build/sign/install' }
    Write-Output 'Full/light installer entry ordering, arguments and all exception/exit failures passed'
} finally {
    Remove-Variable InstallerProbeCalls, InstallerProbeFailAt, InstallerProbeExit -Scope Global -ErrorAction SilentlyContinue
    if (Test-Path $root) { Remove-Item -LiteralPath $root -Recurse -Force }
}
