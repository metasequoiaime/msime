# Test real orchestration with command probes; no compiler, signer or installer runs.
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
$fixture = Join-Path ([IO.Path]::GetTempPath()) ('msime-client-build-' + [Guid]::NewGuid())
$originalLocation = (Get-Location).Path
$originalPrefix = $env:CMAKE_PREFIX_PATH
$originalTarget = $env:CARGO_TARGET_DIR
$originalDebug = $env:CARGO_PROFILE_RELEASE_DEBUG
$originalX64Flags = $env:CARGO_TARGET_X86_64_PC_WINDOWS_MSVC_RUSTFLAGS
$originalX86Flags = $env:CARGO_TARGET_I686_PC_WINDOWS_MSVC_RUSTFLAGS
$originalArm64Flags = $env:CARGO_TARGET_AARCH64_PC_WINDOWS_MSVC_RUSTFLAGS
$originalVersion = $env:MSIME_VERSION
$originalPlatformBuild = $env:MSIME_PLATFORM_BUILD
$originalOrtLocation = $env:ORT_LIB_LOCATION
$originalArm64CMakeToolchain = $env:CMAKE_TOOLCHAIN_FILE_aarch64_pc_windows_msvc
$originalX64CMakeToolchain = $env:CMAKE_TOOLCHAIN_FILE_x86_64_pc_windows_msvc
$originalArm64CxxFlags = $env:CXXFLAGS_aarch64_pc_windows_msvc
$originalLlamaStaticCrt = $env:LLAMA_STATIC_CRT
. (Join-Path $PSScriptRoot 'pe_fixture.ps1')
try {
    $desktopSymbols = Join-Path $fixture 'target/x86_64-pc-windows-msvc/release/msime_desktop.pdb'
    New-Item -ItemType Directory -Force (Split-Path -Parent $desktopSymbols) | Out-Null
    [IO.File]::WriteAllText($desktopSymbols, 'synthetic symbols')
    $mcpSymbols = Join-Path $fixture 'target/x86_64-pc-windows-msvc/release/msime_mcp.pdb'
    [IO.File]::WriteAllText($mcpSymbols, 'synthetic symbols')
    # The ARM64 Rust half builds the same MCP server and panel shell for the native ARM64 Server side.
    foreach ($pdb in @('msime_desktop.pdb', 'msime_mcp.pdb')) {
        $path = Join-Path $fixture "target/aarch64-pc-windows-msvc/release/$pdb"
        New-Item -ItemType Directory -Force (Split-Path -Parent $path) | Out-Null
        [IO.File]::WriteAllText($path, 'synthetic ARM64 symbols')
    }
    $settingsSymbols = Join-Path $fixture 'target/windows-full/x64/bin/msime-client-settings.pdb'
    New-Item -ItemType Directory -Force (Split-Path -Parent $settingsSymbols) | Out-Null
    [IO.File]::WriteAllText($settingsSymbols, 'synthetic WinUI symbols')
    foreach ($arch in @('x86', 'x64')) {
        foreach ($dll in @('MetasequoiaImeTsf.dll', 'MetasequoiaImeCrashWer.dll', 'msime_host_api.dll', 'msime_host_api_tip.dll')) {
            Write-PEFixture (Join-Path $fixture "target/windows-full/$arch/bin/$dll") $arch dll
        }
    }
    Write-PEFixture (Join-Path $fixture 'target/windows-full/arm64/bin/MetasequoiaImeTsf.dll') arm64x dll
    Write-PEFixture (Join-Path $fixture 'target/windows-full/arm64/bin/MetasequoiaImeCrashWer.dll') arm64x dll
    Write-PEFixture (Join-Path $fixture 'target/windows-full/arm64/bin/msime_host_api_arm64.dll') arm64 dll
    foreach ($exe in @('MetasequoiaImeServer.exe', 'MetasequoiaImeWatchdog.exe', 'msime-client-prepare.exe',
        'msime-mcp.exe', 'msime-client-settings.exe', 'MSIME.exe', 'msime-client-panels.exe')) {
        Write-PEFixture (Join-Path $fixture "target/windows-full/x64/bin/$exe") x64 exe
    }
    $voiceRuntimeLibraries = @('sherpa-onnx-c-api.dll', 'onnxruntime.dll', 'onnxruntime_providers_shared.dll')
    foreach ($dll in $voiceRuntimeLibraries) {
        Write-PEFixture (Join-Path $fixture "target/windows-full/x64/bin/$dll") x64 dll
    }
    foreach ($relative in @('Cargo.toml', 'crates/engine/Cargo.toml',
        'platforms/windows/CMakeLists.txt', 'platforms/windows/tsf/CMakeLists.txt',
        'platforms/windows/settings/MSIME.Settings.vcxproj', 'apps/desktop/package.json',
        'scripts/fetch_voice_runtime.py')) {
        $path = Join-Path $fixture $relative
        New-Item -ItemType Directory -Force (Split-Path $path) | Out-Null
        [IO.File]::WriteAllText($path, 'synthetic')
    }
    # Build-RustOutputs.ps1 reads the locked digest of the x64 and ARM64 ONNX Runtime libraries and stamps it beside each release directory; with the stamps already at the locked digests, ort-sys is not cleaned and the call sequence is the same on every run.
    $ortLock = Join-Path $fixture 'resources/onnxruntime-minimal.lock.json'
    New-Item -ItemType Directory -Force (Split-Path $ortLock) | Out-Null
    Copy-Item -LiteralPath (Join-Path $PSScriptRoot '../../../../resources/onnxruntime-minimal.lock.json') -Destination $ortLock
    $ortDigest = [string](Get-Content -LiteralPath $ortLock -Raw -Encoding UTF8 | ConvertFrom-Json).targets.'x86_64-pc-windows-msvc'.library_sha256
    $ortStamp = Join-Path $fixture 'target/x86_64-pc-windows-msvc/onnxruntime-library.sha256'
    [IO.File]::WriteAllText($ortStamp, "$ortDigest`n")
    $arm64OrtDigest = [string](Get-Content -LiteralPath $ortLock -Raw -Encoding UTF8 | ConvertFrom-Json).targets.'aarch64-pc-windows-msvc'.library_sha256
    [IO.File]::WriteAllText((Join-Path $fixture 'target/aarch64-pc-windows-msvc/onnxruntime-library.sha256'), "$arm64OrtDigest`n")
    $global:ClientBuildOrtLocation = Join-Path $fixture 'target/onnxruntime/x86_64-pc-windows-msvc'
    # Build-Client.ps1 按版本表找本次构建的版本，fixture 用仓库里的那一份。
    $editionTable = Join-Path $fixture 'shared/contracts/editions.json'
    New-Item -ItemType Directory -Force (Split-Path $editionTable) | Out-Null
    Copy-Item -LiteralPath (Join-Path $PSScriptRoot '../../../../shared/contracts/editions.json') -Destination $editionTable
    $x64 = Join-Path $fixture 'deps x64'
    $x86 = Join-Path $fixture 'deps x86'
    $arm64Deps = Join-Path $fixture 'deps arm64'
    New-Item -ItemType Directory $x64, $x86, $arm64Deps | Out-Null
    Write-PEFixture (Join-Path $x64 'bin/synthetic-runtime.dll') x64 dll
    Write-PEFixture (Join-Path $x86 'bin/synthetic-runtime.dll') x86 dll
    Write-PEFixture (Join-Path $arm64Deps 'bin/synthetic-runtime.dll') arm64 dll
    # What the native ARM64 Server build leaves in arm64/server-bin: the programs, the WinUI settings PDB, the ordinary host and the voice runtime.
    foreach ($exe in @('MetasequoiaImeServer.exe', 'MetasequoiaImeWatchdog.exe', 'msime-client-prepare.exe',
        'msime-mcp.exe', 'msime-client-settings.exe', 'MSIME.exe', 'msime-client-panels.exe')) {
        Write-PEFixture (Join-Path $fixture "target/windows-full/arm64/server-bin/$exe") arm64 exe
    }
    foreach ($dll in @('msime_host_api.dll', 'sherpa-onnx-c-api.dll', 'onnxruntime.dll', 'onnxruntime_providers_shared.dll')) {
        Write-PEFixture (Join-Path $fixture "target/windows-full/arm64/server-bin/$dll") arm64 dll
    }
    [IO.File]::WriteAllText((Join-Path $fixture 'target/windows-full/arm64/server-bin/msime-client-settings.pdb'), 'synthetic ARM64 WinUI symbols')
    function global:Invoke-ClientCommandProbe {
        param([string]$Name, [object[]]$Values)
        $global:ClientBuildCalls.Add(@{ Name = $Name; Values = $Values; Prefix = $env:CMAKE_PREFIX_PATH; PlatformBuild = $env:MSIME_PLATFORM_BUILD; OrtLocation = $env:ORT_LIB_LOCATION; Arm64CMakeToolchain = $env:CMAKE_TOOLCHAIN_FILE_aarch64_pc_windows_msvc; X64CMakeToolchain = $env:CMAKE_TOOLCHAIN_FILE_x86_64_pc_windows_msvc; Arm64CxxFlags = $env:CXXFLAGS_aarch64_pc_windows_msvc; LlamaStaticCrt = $env:LLAMA_STATIC_CRT; X64Flags = $env:CARGO_TARGET_X86_64_PC_WINDOWS_MSVC_RUSTFLAGS; X86Flags = $env:CARGO_TARGET_I686_PC_WINDOWS_MSVC_RUSTFLAGS; Arm64Flags = $env:CARGO_TARGET_AARCH64_PC_WINDOWS_MSVC_RUSTFLAGS })
        $global:LASTEXITCODE = if ($global:ClientBuildCalls.Count -eq $global:ClientBuildFailAt) { 19 } else { 0 }
    }
    function global:cargo { Invoke-ClientCommandProbe cargo $args }
    function global:cmake { Invoke-ClientCommandProbe cmake $args }
    function global:pnpm { Invoke-ClientCommandProbe pnpm $args }
    # fetch_onnxruntime.py prints the directory ORT_LIB_LOCATION names, which Build-RustOutputs.ps1 reads from its output.
    function global:python {
        Invoke-ClientCommandProbe python $args
        if ($global:LASTEXITCODE -eq 0 -and "$($args[0])" -like '*fetch_onnxruntime.py') { $global:ClientBuildOrtLocation }
    }
    function global:msbuild { Invoke-ClientCommandProbe msbuild $args }
    function global:lib { Invoke-ClientCommandProbe lib $args }
    $entry = Join-Path $PSScriptRoot '../../Build-Client.ps1'
    $global:ClientBuildCalls = [Collections.Generic.List[object]]::new()
    $global:ClientBuildFailAt = 0
    & $entry -RepoRoot $fixture -X64Dependencies $x64 -X86Dependencies $x86 -TargetVersion '2026.9.1'
    $count = $global:ClientBuildCalls.Count
    $desktopCall = @($global:ClientBuildCalls | Where-Object { $_.Name -eq 'pnpm' -and $_.Values -contains 'tauri' })[0]
    # The Tauri gate (apps/desktop/scripts/require-platform-build.mjs) lets only this call through.
    if ($desktopCall.PlatformBuild -ne '1') { throw 'Tauri build ran without MSIME_PLATFORM_BUILD' }
    $desktopArgs = $desktopCall.Values
    $configIndex = [Array]::IndexOf($desktopArgs, '--config')
    if ($configIndex -lt 0 -or (Get-Content -LiteralPath $desktopArgs[$configIndex + 1] -Raw -Encoding UTF8 | ConvertFrom-Json).version -ne '2026.9.1') {
        throw 'Tauri version override missing or incorrect'
    }
    foreach ($arch in @('x86', 'x64')) {
        & (Join-Path $PSScriptRoot '../../Test-PortableExecutable.ps1') `
            -LiteralPath (Join-Path $fixture "target/windows-full/$arch/bin/synthetic-runtime.dll") -Architecture $arch -Kind dll
    }
    # Build-RustOutputs.ps1 先构建 Server 宿主，再构建只给 TSF 使用的静态 CRT 宿主；x64 和 ARM64 之间还收集 MCP 和 Tauri，x86 只有两份宿主。Build-Client.ps1 再构建 x64、x86 原生目标、语音运行时和 Arm64X TIP；没给 -Arm64Dependencies 时不构建原生 ARM64 的 Server 一侧。
    if ($count -ne 65) { throw "Unexpected build stage count: $count" }
    $calls = $global:ClientBuildCalls
    $rust = Join-Path $fixture 'target/windows-rust'
    # x64 和 ARM64 的 Server 宿主都链接逐键重排和本地翻译，TSF 另用静态 CRT 且不编入 ONNX Runtime；x86 同样收集静态 CRT 的 TSF 宿主。
    $ortFetch = $calls[0]
    if ($ortFetch.Name -ne 'python' -or $ortFetch.Values[0] -ne (Join-Path $fixture 'scripts/fetch_onnxruntime.py') -or
        [Array]::IndexOf($ortFetch.Values, 'x86_64-pc-windows-msvc') -ne ([Array]::IndexOf($ortFetch.Values, '--target') + 1)) {
        throw 'ONNX Runtime fetch mismatch'
    }
    $arm64OrtFetch = $calls[21]
    if ($arm64OrtFetch.Name -ne 'python' -or [Array]::IndexOf($arm64OrtFetch.Values, 'aarch64-pc-windows-msvc') -ne ([Array]::IndexOf($arm64OrtFetch.Values, '--target') + 1)) {
        throw 'ARM64 ONNX Runtime fetch mismatch'
    }
    if ([Array]::IndexOf($calls[1].Values, 'onnx-rerank,local-translation') -ne ([Array]::IndexOf($calls[1].Values, '--features') + 1) -or
        $calls[1].OrtLocation -ne $global:ClientBuildOrtLocation -or
        [Array]::IndexOf($calls[22].Values, 'onnx-rerank,local-translation') -ne ([Array]::IndexOf($calls[22].Values, '--features') + 1) -or
        $calls[22].OrtLocation -ne $global:ClientBuildOrtLocation -or
        @($calls[11].Values + $calls[15].Values + $calls[17].Values + $calls[31].Values) -contains '--features') {
        throw 'Only the x64 and ARM64 Server hosts are built with the ONNX rerank backend and local translation'
    }
    # llama.cpp 的 ARM64 CPU 后端只能用 clang-cl 编：ARM64 的 Rust 构建经工具链文件把 llama-cpp-sys-2 交给 ClangCL 工具集，x64 和 x86 不受影响。
    $arm64Toolchain = (Join-Path $PSScriptRoot '../../cmake/aarch64-windows-clangcl.cmake')
    if (-not (Test-Path -LiteralPath $arm64Toolchain -PathType Leaf) -or
        (Get-Content -LiteralPath $arm64Toolchain -Raw) -notmatch '(?m)^set\(CMAKE_GENERATOR_TOOLSET ClangCL\)\r?$' -or
        (Get-Content -LiteralPath $arm64Toolchain -Raw) -notmatch '(?m)^set\(CMAKE_MSVC_RUNTIME_LIBRARY MultiThreaded\)\r?$' -or
        $calls[22].Arm64CMakeToolchain -ne (Resolve-Path -LiteralPath $arm64Toolchain).Path.Replace('\', '/') -or
        $calls[22].Arm64CxxFlags -ne '/EHsc' -or
        @($calls[0..20] | Where-Object { $_.Arm64CMakeToolchain -ne $originalArm64CMakeToolchain -or $_.Arm64CxxFlags -ne $originalArm64CxxFlags }).Count -ne 0) {
        throw 'The ARM64 llama.cpp build is not routed to the ClangCL toolchain file'
    }
    # 安装包不再要求 Visual C++ 运行库：三种架构的每一次 Rust 构建（普通宿主、TSF 宿主、MCP、Tauri）都静态链接 CRT，llama.cpp 也按 /MT 编译；x64 经工具链文件让 CMake 选静态运行库。
    $x64Toolchain = (Join-Path $PSScriptRoot '../../cmake/x86_64-windows-static-crt.cmake')
    if (-not (Test-Path -LiteralPath $x64Toolchain -PathType Leaf) -or
        (Get-Content -LiteralPath $x64Toolchain -Raw) -notmatch '(?m)^set\(CMAKE_MSVC_RUNTIME_LIBRARY MultiThreaded\)\r?$' -or
        @($calls[0..34] | Where-Object { $_.LlamaStaticCrt -ne '1' }).Count -ne 0 -or
        @($calls[0..14] | Where-Object { $_.X64Flags -ne '-C target-feature=+crt-static' -or $_.X64CMakeToolchain -ne (Resolve-Path -LiteralPath $x64Toolchain).Path.Replace('\', '/') }).Count -ne 0 -or
        @($calls[15..20] | Where-Object { $_.X86Flags -ne '-C target-feature=+crt-static' }).Count -ne 0 -or
        @($calls[21..34] | Where-Object { $_.Arm64Flags -ne '-C target-feature=+crt-static' -or $_.X64CMakeToolchain -ne $originalX64CMakeToolchain }).Count -ne 0 -or
        @($calls[35..($calls.Count - 1)] | Where-Object { $_.LlamaStaticCrt -ne $originalLlamaStaticCrt -or $_.X64CMakeToolchain -ne $originalX64CMakeToolchain }).Count -ne 0) {
        throw 'A Windows Rust build does not link the static C runtime'
    }
    if (@($calls | Where-Object { $_.Name -eq 'cargo' -and $_.Values -contains 'clean' }).Count -ne 0) { throw 'ort-sys was cleaned although the stamped library is the locked one' }
    foreach ($rustStep in @(@(1, 'x86_64-pc-windows-msvc', 'x64'), @(15, 'i686-pc-windows-msvc', 'x86'), @(22, 'aarch64-pc-windows-msvc', 'arm64'))) {
        $index, $triple, $arch = $rustStep
        if ($calls[$index].Name -ne 'cargo' -or $calls[$index].Values -notcontains $triple -or $calls[$index].Values -notcontains 'msime-host-api' -or
            $calls[$index + 1].Name -ne 'cmake' -or $calls[$index + 1].Values[-1] -ne (Join-Path $rust $arch) -or
            $calls[$index + 1].Values -notcontains (Join-Path $fixture "target/$triple/release/msime_host_api.pdb")) {
            throw "Rust host build or collection mismatch for $arch"
        }
        # The host and its PDB are taken right after the host build: the MCP and desktop builds share the target directory and can rebuild host-api, rewriting its PDB.
        if ($calls[$index + 1].Values -notcontains (Join-Path $fixture "target/$triple/release/msime_host_api.dll.lib")) {
            throw "Host import library collection mismatch for $arch"
        }
    }
    foreach ($tipStep in @(@(11, 'x64'), @(17, 'x86'), @(31, 'arm64'))) {
        $index, $arch = $tipStep
        $triple = switch ($arch) { 'x64' { 'x86_64-pc-windows-msvc' } 'x86' { 'i686-pc-windows-msvc' } 'arm64' { 'aarch64-pc-windows-msvc' } }
        if ($calls[$index].Name -ne 'cargo' -or $calls[$index].Values -notcontains $triple -or
            $calls[$index + 1].Name -ne 'cmake' -or
            $calls[$index + 1].Values -notcontains (Join-Path $rust "$arch/msime_host_api_tip.dll")) {
            throw "静态 CRT TSF 宿主构建或收集错误：$arch"
        }
    }
    if ($calls[3].Values -notcontains 'msime-mcp' -or $calls[5].Values[-1] -ne (Join-Path $rust 'x64/msime-mcp.pdb') -or
        $calls[5].Values -notcontains (Join-Path $fixture 'target/x86_64-pc-windows-msvc/release/msime_mcp.pdb') -or
        $calls[8].Values -notcontains '--no-bundle' -or $calls[9].Values[-1] -ne (Join-Path $rust 'x64/MSIME.exe') -or
        $calls[10].Values[-1] -ne (Join-Path $rust 'x64/MSIME.pdb')) {
        throw 'Rust MCP or desktop build mismatch'
    }
    # The ARM64 Rust half builds the same MCP server and panel shell; the frontend type check runs once, in the x64 build.
    if ($calls[24].Values -notcontains 'msime-mcp' -or $calls[24].Values -notcontains 'aarch64-pc-windows-msvc' -or
        $calls[26].Values[-1] -ne (Join-Path $rust 'arm64/msime-mcp.pdb') -or
        $calls[28].Values -notcontains '--no-bundle' -or $calls[28].Values -notcontains 'aarch64-pc-windows-msvc' -or
        $calls[28].PlatformBuild -ne '1' -or
        $calls[29].Values[-1] -ne (Join-Path $rust 'arm64/MSIME.exe') -or $calls[30].Values[-1] -ne (Join-Path $rust 'arm64/MSIME.pdb') -or
        @($calls | Where-Object { $_.Name -eq 'pnpm' -and $_.Values -contains 'typecheck' }).Count -ne 1) {
        throw 'ARM64 Rust MCP or desktop build mismatch'
    }
    foreach ($arch in @('x64', 'x86')) {
        $first = if ($arch -eq 'x64') { 37 } else { 49 }
        $tipLibrary = Join-Path $fixture "target/windows-full/$arch/msime_host_api_tip.dll.lib"
        if ($calls[$first + 2].Values[-2] -ne (Join-Path $rust "$arch/msime_host_api.dll") -or
            $calls[$first + 2].Values[-1] -ne (Join-Path $fixture "target/windows-full/$arch/bin/msime_host_api.dll") -or
            $calls[$first + 3].Values[-1] -ne (Join-Path $fixture "target/windows-full/$arch/bin/msime_host_api.pdb") -or
            $calls[$first + 4].Values[-1] -ne (Join-Path $fixture "target/windows-full/$arch/bin/msime_host_api_tip.dll") -or
            $calls[$first + 5].Values[-1] -ne (Join-Path $fixture "target/windows-full/$arch/bin/msime_host_api_tip.pdb") -or
            $calls[$first].Values -notcontains ('-DMSIME_HOST_LIBRARY=' + (Join-Path $rust "$arch/msime_host_api.dll.lib")) -or
            $calls[$first].Values -notcontains ('-DMSIME_TSF_HOST_LIBRARY=' + $tipLibrary)) {
            throw "Host staging mismatch for $arch"
        }
    }
    if ($calls[35].Name -ne 'python' -or $calls[35].Values -notcontains 'host-def' -or
        $calls[35].Values -notcontains '--module-name' -or $calls[35].Values -notcontains 'msime_host_api_tip.dll' -or
        $calls[36].Name -ne 'lib' -or $calls[36].Values -notcontains '/MACHINE:X64' -or
        $calls[47].Name -ne 'python' -or $calls[47].Values -notcontains 'host-def' -or
        $calls[47].Values -notcontains '--module-name' -or $calls[47].Values -notcontains 'msime_host_api_tip.dll' -or
        $calls[48].Name -ne 'lib' -or $calls[48].Values -notcontains '/MACHINE:X86') {
        throw 'Full edition TIP import libraries were not rebuilt with the TIP module name'
    }
    $rustStage = $calls[43].Values
    foreach ($name in @('msime-mcp.exe', 'msime-mcp.pdb', 'MSIME.exe', 'MSIME.pdb')) {
        if ($rustStage -notcontains (Join-Path $rust "x64/$name")) { throw "Rust output not staged: $name" }
    }
    if ($rustStage[-1] -ne (Join-Path $fixture 'target/windows-full/x64/bin')) { throw 'Rust outputs staged outside the x64 bin directory' }
    # The on-device speech runtime is fetched for x64 only and staged beside the Server.
    $voiceRuntime = Join-Path $fixture 'target/voice-runtime/windows-x64'
    $fetch = $calls[55]
    if ($fetch.Name -ne 'python' -or $fetch.Values[0] -ne (Join-Path $fixture 'scripts/fetch_voice_runtime.py') -or
        [Array]::IndexOf($fetch.Values, 'windows-x64') -ne ([Array]::IndexOf($fetch.Values, '--platform') + 1) -or
        [Array]::IndexOf($fetch.Values, $voiceRuntime) -ne ([Array]::IndexOf($fetch.Values, '--out') + 1)) {
        throw 'Voice runtime fetch mismatch'
    }
    $stage = $calls[56].Values
    if ($calls[56].Name -ne 'cmake' -or $stage[0] -ne '-E' -or $stage[1] -ne 'copy_if_different' -or
        $stage[-1] -ne (Join-Path $fixture 'target/windows-full/x64/bin') -or $stage.Count -ne 6) {
        throw 'Voice runtime staging mismatch'
    }
    foreach ($dll in $voiceRuntimeLibraries) {
        if ($stage -notcontains (Join-Path $voiceRuntime $dll)) { throw "Voice runtime library not staged: $dll" }
    }
    # 安装包不带手写模型和落定重排模型（设置应用按需下载），所以构建不再下载它们。
    if (@($calls | Where-Object { $_.Name -eq 'python' -and ($_.Values -match 'fetch_(handwriting|settled)_model') }).Count -ne 0) {
        throw 'Build fetched a model the installer no longer carries'
    }
    # The Arm64X TIP: the TSF-only ARM64 host's import library under the ARM64 name, the ARM64 then the ARM64EC pass over the TIP sources, and that host staged beside the Arm64X DLL.
    $arm64 = Join-Path $fixture 'target/windows-full/arm64'
    $arm64Library = Join-Path $arm64 'msime_host_api_arm64.dll.lib'
    $x64Library = Join-Path $fixture 'target/windows-full/x64/msime_host_api_tip.dll.lib'
    $response = "-DMSIME_TSF_ARM64X_RESPONSE=$(Join-Path $arm64 'msime-tsf-arm64.rsp')"
    if ($calls[57].Name -ne 'python' -or $calls[57].Values -notcontains 'host-def' -or $calls[57].Values -notcontains '--arm64' -or
        $calls[57].Values -notcontains (Join-Path $rust 'arm64/msime_host_api_tip.dll') -or
        $calls[58].Name -ne 'lib' -or $calls[58].Values -notcontains "/OUT:$arm64Library" -or $calls[58].Values -notcontains '/MACHINE:ARM64' -or
        $calls[59].Values -notcontains 'ARM64' -or $calls[59].Values -notcontains '-DMSIME_TSF_ARM64X=ARM64' -or
        $calls[59].Values -notcontains "-DMSIME_HOST_LIBRARY=$arm64Library" -or $calls[59].Values -notcontains $response -or
        $calls[60].Values -notcontains (Join-Path $arm64 'arm64') -or $calls[60].Values -notcontains 'msime-tsf' -or
        $calls[61].Values -notcontains 'ARM64EC' -or $calls[61].Values -notcontains '-DMSIME_TSF_ARM64X=ARM64EC' -or
        $calls[61].Values -notcontains "-DMSIME_HOST_LIBRARY=$x64Library" -or $calls[61].Values -notcontains "-DMSIME_TSF_HOST_LIBRARY=$x64Library" -or $calls[61].Values -notcontains $response -or
        $calls[61].Values -notcontains "-DCMAKE_RUNTIME_OUTPUT_DIRECTORY_RELWITHDEBINFO=$(Join-Path $arm64 'bin')" -or
        $calls[61].Values -notcontains '-DMSIME_WINDOWS_VERSION=2026.9.1' -or
        $calls[62].Values -notcontains (Join-Path $arm64 'arm64ec') -or
        $calls[63].Values[-1] -ne (Join-Path $arm64 'bin/msime_host_api_arm64.dll') -or
        $calls[63].Values -notcontains (Join-Path $rust 'arm64/msime_host_api_tip.dll') -or
        $calls[64].Values[-1] -ne (Join-Path $arm64 'bin/msime_host_api.pdb')) {
        throw 'Arm64X TIP build mismatch'
    }
    foreach ($index in 0..34) {
        if ($calls[$index].Prefix -ne $originalPrefix) { throw 'Rust build ran with a native dependency prefix' }
    }
    foreach ($index in @(37..46) + (55..64)) {
        if ($calls[$index].Prefix -ne $x64) { throw 'Incorrect x64 dependency scope' }
    }
    foreach ($index in 47..54) {
        if ($calls[$index].Prefix -ne $x86) { throw 'Incorrect x86 dependency scope' }
    }
    if ($calls[37].Values -notcontains 'x64' -or
        $calls[37].Values -notcontains '-DMSIME_SERVER_UIACCESS=OFF' -or
        $calls[49].Values -contains '-DMSIME_SERVER_UIACCESS=ON' -or
        $calls[49].Values -notcontains 'Win32' -or
        $calls[50].Values -notcontains 'msime-tsf' -or
        $calls[44].Name -ne 'msbuild' -or
        $calls[44].Values -notcontains '-restore' -or
        $calls[44].Values -notcontains '/p:TargetName=msime-client-settings' -or
        $calls[38].Values -notcontains 'RelWithDebInfo') { throw 'Build target mismatch' }
    # 设置窗口显示这个版本号，并以它为准检查更新。
    if ($calls[44].Values -notcontains '/p:MsimeVersion=2026.9.1') { throw 'Settings window built without the target version' }
    if ($calls[44].Values -notcontains "/p:NativeDependenciesInclude=$(Join-Path $x64 'include')") {
        throw 'Settings window built without the shared native dependency prefix'
    }
    # 原生面板宿主：panels/win7 的源码以现代 Windows 变体编成 msime-client-panels.exe，进 x64 bin，链接与设置窗口相同的宿主导入库，带上目标版本，不编测试。
    $panelConfigure = $calls[45].Values
    if ($calls[45].Name -ne 'cmake' -or
        [Array]::IndexOf($panelConfigure, (Join-Path $fixture 'platforms/windows/panels/win7')) -ne ([Array]::IndexOf($panelConfigure, '-S') + 1) -or
        [Array]::IndexOf($panelConfigure, (Join-Path $fixture 'target/windows-full/x64/panels')) -ne ([Array]::IndexOf($panelConfigure, '-B') + 1) -or
        $panelConfigure -notcontains '-DMSIME_PANELS_MODERN_WINDOWS=ON' -or $panelConfigure -notcontains '-DBUILD_TESTING=OFF' -or
        $panelConfigure -notcontains ('-DMSIME_HOST_LIBRARY=' + (Join-Path $rust 'x64/msime_host_api.dll.lib')) -or
        $panelConfigure -notcontains '-DMSIME_EDITION=full' -or $panelConfigure -notcontains 'x64' -or
        $panelConfigure -notcontains "-DCMAKE_RUNTIME_OUTPUT_DIRECTORY_RELWITHDEBINFO=$(Join-Path $fixture 'target/windows-full/x64/bin')" -or
        $panelConfigure -notcontains '-DMSIME_WINDOWS_VERSION=2026.9.1' -or
        @($panelConfigure | Where-Object { $_ -match 'MSIME_SERVER_UIACCESS' }).Count -ne 0) {
        throw 'Native panel host configuration mismatch'
    }
    if ($calls[46].Name -ne 'cmake' -or $calls[46].Values -notcontains (Join-Path $fixture 'target/windows-full/x64/panels') -or
        $calls[46].Values[-1] -ne 'msime-client-panels' -or $calls[46].Values -notcontains 'RelWithDebInfo') {
        throw 'Native panel host build mismatch'
    }
    # -Arm64Dependencies 加构建原生 ARM64 的 Server 一侧：Server、看门狗和准备程序在 arm64/server 树里编，设置窗口、原生面板、MCP、Tauri 外壳、普通宿主、语音运行时和 vcpkg 运行时 DLL 都进 arm64/server-bin，全部用 arm64 前缀，Arm64X TIP 那一边不变。
    $global:ClientBuildCalls.Clear()
    & $entry -RepoRoot $fixture -X64Dependencies $x64 -X86Dependencies $x86 -Arm64Dependencies $arm64Deps -TargetVersion '2026.9.1'
    $calls = @($global:ClientBuildCalls)
    if ($calls.Count -ne 75) { throw "Unexpected ARM64 Server build stage count: $($calls.Count)" }
    $arm64Root = Join-Path $fixture 'target/windows-full/arm64'
    $arm64ServerBin = Join-Path $arm64Root 'server-bin'
    $arm64ServerLibrary = Join-Path $rust 'arm64/msime_host_api.dll.lib'
    $serverConfigure = $calls[65].Values
    if ($calls[65].Name -ne 'cmake' -or
        [Array]::IndexOf($serverConfigure, (Join-Path $fixture 'platforms/windows')) -ne ([Array]::IndexOf($serverConfigure, '-S') + 1) -or
        [Array]::IndexOf($serverConfigure, (Join-Path $arm64Root 'server')) -ne ([Array]::IndexOf($serverConfigure, '-B') + 1) -or
        [Array]::IndexOf($serverConfigure, 'ARM64') -ne ([Array]::IndexOf($serverConfigure, '-A') + 1) -or
        $serverConfigure -notcontains "-DCMAKE_PREFIX_PATH=$arm64Deps" -or
        $serverConfigure -notcontains "-DMSIME_HOST_LIBRARY=$arm64ServerLibrary" -or
        $serverConfigure -notcontains "-DMSIME_TSF_HOST_LIBRARY=$(Join-Path $arm64Root 'msime_host_api_arm64.dll.lib')" -or
        $serverConfigure -notcontains "-DCMAKE_RUNTIME_OUTPUT_DIRECTORY_RELWITHDEBINFO=$arm64ServerBin" -or
        $serverConfigure -notcontains '-DMSIME_SERVER_UIACCESS=OFF' -or $serverConfigure -notcontains '-DMSIME_WINDOWS_VERSION=2026.9.1') {
        throw 'ARM64 Server configuration mismatch'
    }
    if ($calls[66].Values -notcontains 'msime-client-server' -or $calls[66].Values -notcontains 'msime-client-watchdog' -or
        $calls[66].Values -notcontains 'msime-client-prepare' -or $calls[66].Values -contains 'msime-tsf' -or
        $calls[67].Values -notcontains (Join-Path $rust 'arm64/msime_host_api.dll') -or $calls[67].Values[-1] -ne (Join-Path $arm64ServerBin 'msime_host_api.dll') -or
        $calls[68].Values[-1] -ne (Join-Path $arm64ServerBin 'msime_host_api.pdb')) {
        throw 'ARM64 Server build or host staging mismatch'
    }
    foreach ($name in @('msime-mcp.exe', 'msime-mcp.pdb', 'MSIME.exe', 'MSIME.pdb')) {
        if ($calls[69].Values -notcontains (Join-Path $rust "arm64/$name")) { throw "ARM64 Rust output not staged: $name" }
    }
    $arm64Settings = $calls[70].Values
    if ($calls[70].Name -ne 'msbuild' -or $arm64Settings -notcontains '/p:Platform=ARM64' -or
        $arm64Settings -notcontains "/p:HostApiLibrary=$arm64ServerLibrary" -or
        $arm64Settings -notcontains "/p:NativeDependenciesInclude=$(Join-Path $arm64Deps 'include')" -or
        $arm64Settings -notcontains "/p:OutDir=$arm64ServerBin\" -or $arm64Settings -notcontains '/p:MsimeVersion=2026.9.1') {
        throw 'ARM64 settings window build mismatch'
    }
    if ($calls[71].Values -notcontains 'ARM64' -or $calls[71].Values -notcontains '-DMSIME_PANELS_MODERN_WINDOWS=ON' -or
        $calls[71].Values -notcontains "-DMSIME_HOST_LIBRARY=$arm64ServerLibrary" -or
        $calls[71].Values -notcontains "-DCMAKE_RUNTIME_OUTPUT_DIRECTORY_RELWITHDEBINFO=$arm64ServerBin" -or
        $calls[72].Values[-1] -ne 'msime-client-panels') {
        throw 'ARM64 native panel host build mismatch'
    }
    $arm64Voice = Join-Path $fixture 'target/voice-runtime/windows-arm64'
    if ([Array]::IndexOf($calls[73].Values, 'windows-arm64') -ne ([Array]::IndexOf($calls[73].Values, '--platform') + 1) -or
        [Array]::IndexOf($calls[73].Values, $arm64Voice) -ne ([Array]::IndexOf($calls[73].Values, '--out') + 1) -or
        $calls[74].Values[-1] -ne $arm64ServerBin -or $calls[74].Values -notcontains (Join-Path $arm64Voice 'onnxruntime.dll')) {
        throw 'ARM64 voice runtime fetch or staging mismatch'
    }
    foreach ($index in 65..74) {
        if ($calls[$index].Prefix -ne $arm64Deps) { throw 'Incorrect ARM64 dependency scope' }
    }
    & (Join-Path $PSScriptRoot '../../Test-PortableExecutable.ps1') -LiteralPath (Join-Path $arm64ServerBin 'synthetic-runtime.dll') -Architecture arm64 -Kind dll
    # UIAccess 跟着 x64 Server 一起交给 ARM64 Server。
    $global:ClientBuildCalls.Clear()
    & $entry -RepoRoot $fixture -X64Dependencies $x64 -X86Dependencies $x86 -Arm64Dependencies $arm64Deps -RustOutputs (Join-Path $fixture 'target/windows-rust') -ServerUiAccess
    if (@($global:ClientBuildCalls | Where-Object { $_.Name -eq 'cmake' -and $_.Values -contains '-DMSIME_SERVER_UIACCESS=ON' }).Count -ne 2) {
        throw 'ARM64 Server did not take the UIAccess mode of the x64 Server'
    }
    foreach ($invalid in @('relative arm64', (Join-Path $fixture 'missing arm64'))) {
        $global:ClientBuildCalls.Clear()
        $rejected = $false
        try { & $entry -RepoRoot $fixture -X64Dependencies $x64 -X86Dependencies $x86 -Arm64Dependencies $invalid }
        catch { $rejected = $_.Exception.Message -eq 'Arm64Dependencies must be an absolute, existing native dependency prefix' }
        if (-not $rejected -or $global:ClientBuildCalls.Count -ne 0) { throw "Invalid Arm64Dependencies accepted: $invalid" }
    }
    # An x64 program in the ARM64 Server output would run emulated again; the PE gate refuses it.
    Write-PEFixture (Join-Path $arm64ServerBin 'MetasequoiaImeServer.exe') x64 exe
    $rejected = $false
    try { & $entry -RepoRoot $fixture -X64Dependencies $x64 -X86Dependencies $x86 -Arm64Dependencies $arm64Deps -RustOutputs (Join-Path $fixture 'target/windows-rust') }
    catch { $rejected = $_.Exception.Message -eq 'PE architecture mismatch' }
    if (-not $rejected) { throw 'Build accepted an x64 Server in the ARM64 Server output' }
    Write-PEFixture (Join-Path $arm64ServerBin 'MetasequoiaImeServer.exe') arm64 exe
    # With -RustOutputs, as each release edition runs, nothing is compiled by cargo or pnpm and every Rust input comes from that directory.
    $prebuilt = Join-Path $fixture 'prebuilt rust'
    New-Item -ItemType Directory -Force -Path $prebuilt | Out-Null
    $global:ClientBuildCalls.Clear()
    & $entry -RepoRoot $fixture -X64Dependencies $x64 -X86Dependencies $x86 -TargetVersion '2026.9.1' -RustOutputs $prebuilt
    $calls = @($global:ClientBuildCalls)
    if ($calls.Count -ne 30 -or @($calls | Where-Object { $_.Name -in 'cargo', 'pnpm' }).Count -ne 0) { throw 'Build compiled Rust although -RustOutputs was given' }
    if ($calls[2].Values -notcontains '-DMSIME_SERVER_UIACCESS=OFF' -or
        $calls[2].Values -notcontains ('-DMSIME_HOST_LIBRARY=' + (Join-Path $prebuilt 'x64/msime_host_api.dll.lib')) -or
        $calls[2].Values -notcontains ('-DMSIME_TSF_HOST_LIBRARY=' + (Join-Path $fixture 'target/windows-full/x64/msime_host_api_tip.dll.lib')) -or
        $calls[4].Values -notcontains (Join-Path $prebuilt 'x64/msime_host_api.dll') -or
        $calls[6].Values -notcontains (Join-Path $prebuilt 'x64/msime_host_api_tip.dll') -or
        $calls[8].Values -notcontains (Join-Path $prebuilt 'x64/MSIME.exe') -or
        $calls[14].Values -notcontains ('-DMSIME_HOST_LIBRARY=' + (Join-Path $prebuilt 'x86/msime_host_api.dll.lib')) -or
        $calls[14].Values -notcontains ('-DMSIME_TSF_HOST_LIBRARY=' + (Join-Path $fixture 'target/windows-full/x86/msime_host_api_tip.dll.lib')) -or
        $calls[16].Values -notcontains (Join-Path $prebuilt 'x86/msime_host_api.dll') -or
        $calls[18].Values -notcontains (Join-Path $prebuilt 'x86/msime_host_api_tip.dll') -or
        $calls[22].Values -notcontains (Join-Path $prebuilt 'arm64/msime_host_api_tip.dll') -or
        $calls[10].Values -notcontains ('-DMSIME_HOST_LIBRARY=' + (Join-Path $prebuilt 'x64/msime_host_api.dll.lib'))) {
        throw 'Build did not take its Rust inputs from -RustOutputs'
    }
    # 同一输出目录从可信签名构建切回普通构建时，OFF 必须显式覆盖旧缓存。
    foreach ($enabled in @($true, $false)) {
        $global:ClientBuildCalls.Clear()
        & $entry -RepoRoot $fixture -X64Dependencies $x64 -X86Dependencies $x86 -RustOutputs $prebuilt -ServerUiAccess:$enabled
        $expected = if ($enabled) { 'ON' } else { 'OFF' }
        $configures = @($global:ClientBuildCalls | Where-Object { $_.Name -eq 'cmake' -and $_.Values -contains '-S' })
        if ($configures[0].Values -notcontains "-DMSIME_SERVER_UIACCESS=$expected" -or
            @($configures | Select-Object -Skip 1 | Where-Object { $_.Values -match 'MSIME_SERVER_UIACCESS' }).Count -ne 0) {
            throw 'Server UIAccess mode was not isolated to the x64 Server configuration'
        }
    }
    foreach ($invalid in @('relative rust', (Join-Path $fixture 'missing rust'))) {
        $global:ClientBuildCalls.Clear()
        $rejected = $false
        try { & $entry -RepoRoot $fixture -X64Dependencies $x64 -X86Dependencies $x86 -RustOutputs $invalid }
        catch { $rejected = $_.Exception.Message -eq 'RustOutputs must be an absolute, existing directory' }
        if (-not $rejected -or $global:ClientBuildCalls.Count -ne 0) { throw "Invalid RustOutputs accepted: $invalid" }
    }
    for ($failure = 1; $failure -le $count; $failure++) {
        $global:ClientBuildCalls.Clear()
        $global:ClientBuildFailAt = $failure
        $rejected = $false
        try { & $entry -RepoRoot $fixture -X64Dependencies $x64 -X86Dependencies $x86 }
        catch { $rejected = $_.Exception.Message -match 'Client build command failed: .* \(19\)' }
        if (-not $rejected -or $global:ClientBuildCalls.Count -ne $failure) { throw 'Build continued after failure' }
        if ((Get-Location).Path -ne $originalLocation -or $env:CMAKE_PREFIX_PATH -ne $originalPrefix -or
            $env:CARGO_TARGET_DIR -ne $originalTarget -or
            $env:CARGO_PROFILE_RELEASE_DEBUG -ne $originalDebug -or
            $env:CARGO_TARGET_X86_64_PC_WINDOWS_MSVC_RUSTFLAGS -ne $originalX64Flags -or
            $env:CARGO_TARGET_I686_PC_WINDOWS_MSVC_RUSTFLAGS -ne $originalX86Flags -or
            $env:CARGO_TARGET_AARCH64_PC_WINDOWS_MSVC_RUSTFLAGS -ne $originalArm64Flags -or $env:MSIME_VERSION -ne $originalVersion -or
            $env:MSIME_PLATFORM_BUILD -ne $originalPlatformBuild -or $env:ORT_LIB_LOCATION -ne $originalOrtLocation -or
            $env:CMAKE_TOOLCHAIN_FILE_aarch64_pc_windows_msvc -ne $originalArm64CMakeToolchain -or
            $env:CMAKE_TOOLCHAIN_FILE_x86_64_pc_windows_msvc -ne $originalX64CMakeToolchain -or
            $env:CXXFLAGS_aarch64_pc_windows_msvc -ne $originalArm64CxxFlags -or $env:LLAMA_STATIC_CRT -ne $originalLlamaStaticCrt) { throw 'Build leaked caller environment' }
    }
    $global:ClientBuildCalls.Clear()
    $global:ClientBuildFailAt = 0
    foreach ($invalid in @('1.2', '01.2.3', '65536.0.0', '1.2.3.4', '1.2.3-beta', 'not-a-version')) {
        $rejected = $false
        try { & $entry -RepoRoot $fixture -X64Dependencies $x64 -X86Dependencies $x86 -TargetVersion $invalid }
        catch { $rejected = $_.Exception.Message -like 'TargetVersion must*' }
        if (-not $rejected -or $global:ClientBuildCalls.Count -ne 0) { throw 'Invalid version reached build tools' }
    }
    & $entry -RepoRoot $fixture -X64Dependencies $x64 -X86Dependencies $x86
    # 不传 TargetVersion 时，两个架构的桌面构建（第 8 和第 28 条，pnpm tauri build）都不带版本覆盖。
    foreach ($index in 8, 28) {
        if ($global:ClientBuildCalls[$index].Values -notcontains 'tauri' -or $global:ClientBuildCalls[$index].Values -contains '--config') { throw 'Development version was overridden' }
    }
    # 设置窗口同样不带版本覆盖，由工程读取 version.txt；原生面板宿主的 CMake 也读 version.txt。
    if (@($global:ClientBuildCalls | Where-Object { $_.Name -eq 'msbuild' -and @($_.Values | Where-Object { $_ -like '/p:MsimeVersion=*' }).Count -ne 0 }).Count -ne 0) { throw 'Development settings version was overridden' }
    if (@($global:ClientBuildCalls | Where-Object { $_.Name -eq 'cmake' -and $_.Values -contains '-DMSIME_PANELS_MODERN_WINDOWS=ON' -and @($_.Values | Where-Object { $_ -like '-DMSIME_WINDOWS_VERSION=*' }).Count -ne 0 }).Count -ne 0) { throw 'Development panel host version was overridden' }
    $global:ClientBuildCalls.Clear()
    Remove-Item -LiteralPath $desktopSymbols
    $rejected = $false
    try { & $entry -RepoRoot $fixture -X64Dependencies $x64 -X86Dependencies $x86 }
    catch { $rejected = $_.Exception.Message -eq 'Expected one Tauri desktop PDB output' }
    if (-not $rejected) { throw 'Missing desktop symbols accepted' }
    [IO.File]::WriteAllText($desktopSymbols, 'synthetic symbols')
    $alternateSymbols = Join-Path (Split-Path -Parent $desktopSymbols) 'msime-desktop.pdb'
    [IO.File]::WriteAllText($alternateSymbols, 'synthetic alternate symbols')
    $rejected = $false
    try { & $entry -RepoRoot $fixture -X64Dependencies $x64 -X86Dependencies $x86 }
    catch { $rejected = $_.Exception.Message -eq 'Expected one Tauri desktop PDB output' }
    if (-not $rejected) { throw 'Ambiguous desktop symbols accepted' }
    Remove-Item -LiteralPath $alternateSymbols
    # 不是 full 的版本：输出在 target/windows-<id>，host DLL 按版本表改名，并用 lib /DEF 生成同名导入库给原生目标链接；CMake 和设置窗口工程拿到同一个版本。
    foreach ($arch in @('x86', 'x64')) {
        foreach ($dll in @('MetasequoiaImeTsf.dll', 'MetasequoiaImeCrashWer.dll', 'msime_host_api_wubi.dll', 'msime_host_api_wubi_tip.dll')) {
            Write-PEFixture (Join-Path $fixture "target/windows-wubi/$arch/bin/$dll") $arch dll
        }
    }
    Write-PEFixture (Join-Path $fixture 'target/windows-wubi/arm64/bin/MetasequoiaImeTsf.dll') arm64x dll
    Write-PEFixture (Join-Path $fixture 'target/windows-wubi/arm64/bin/MetasequoiaImeCrashWer.dll') arm64x dll
    Write-PEFixture (Join-Path $fixture 'target/windows-wubi/arm64/bin/msime_host_api_wubi_arm64.dll') arm64 dll
    foreach ($exe in @('MetasequoiaImeServer.exe', 'MetasequoiaImeWatchdog.exe', 'msime-client-prepare.exe',
        'msime-mcp.exe', 'msime-client-settings.exe', 'MSIME.exe', 'msime-client-panels.exe')) {
        Write-PEFixture (Join-Path $fixture "target/windows-wubi/x64/bin/$exe") x64 exe
    }
    foreach ($dll in $voiceRuntimeLibraries) {
        Write-PEFixture (Join-Path $fixture "target/windows-wubi/x64/bin/$dll") x64 dll
    }
    [IO.File]::WriteAllText((Join-Path $fixture 'target/windows-wubi/x64/bin/msime-client-settings.pdb'), 'synthetic WinUI symbols')
    $global:ClientBuildCalls.Clear()
    & $entry -RepoRoot $fixture -X64Dependencies $x64 -X86Dependencies $x86 -Edition wubi
    $calls = @($global:ClientBuildCalls)
    $definitions = @($calls | Where-Object { $_.Name -eq 'python' -and $_.Values -contains 'host-def' })
    $libraries = @($calls | Where-Object { $_.Name -eq 'lib' })
    if ($definitions.Count -ne 5 -or $libraries.Count -ne 5) { throw 'Edition host DLL import libraries were not generated for every architecture and TSF variant' }
    # The Arm64X TIP's two halves link the edition's ARM64 and x64 hosts.
    $wubiArm64Library = Join-Path $fixture 'target/windows-wubi/arm64/msime_host_api_wubi_arm64.dll.lib'
    if (@($libraries | Where-Object { $_.Values -contains "/OUT:$wubiArm64Library" -and $_.Values -contains '/MACHINE:ARM64' }).Count -ne 1 -or
        @($calls | Where-Object { $_.Name -eq 'cmake' -and $_.Values -contains '-DMSIME_TSF_ARM64X=ARM64' -and $_.Values -contains "-DMSIME_HOST_LIBRARY=$wubiArm64Library" -and $_.Values -contains '-DMSIME_EDITION=wubi' }).Count -ne 1 -or
        @($calls | Where-Object { $_.Name -eq 'cmake' -and $_.Values -contains '-DMSIME_TSF_ARM64X=ARM64EC' -and $_.Values -contains ('-DMSIME_HOST_LIBRARY=' + (Join-Path $fixture 'target/windows-wubi/x64/msime_host_api_wubi_tip.dll.lib')) -and $_.Values -contains ('-DMSIME_TSF_HOST_LIBRARY=' + (Join-Path $fixture 'target/windows-wubi/x64/msime_host_api_wubi_tip.dll.lib')) }).Count -ne 1 -or
        @($calls | Where-Object { $_.Name -eq 'cmake' -and $_.Values[-1] -eq (Join-Path $fixture 'target/windows-wubi/arm64/bin/msime_host_api_wubi_arm64.dll') }).Count -ne 1) {
        throw 'Edition Arm64X TIP build mismatch'
    }
    foreach ($arch in @('x64', 'x86')) {
        $library = Join-Path $fixture "target/windows-wubi/$arch/msime_host_api_wubi.dll.lib"
        if (@($libraries | Where-Object { $_.Values -contains "/OUT:$library" }).Count -ne 1) { throw "Edition import library missing for $arch" }
        $configure = @($calls | Where-Object { $_.Name -eq 'cmake' -and $_.Values -contains (Join-Path $fixture "target/windows-wubi/$arch") -and $_.Values -contains '-B' })
        if ($configure.Count -ne 1 -or $configure[0].Values -notcontains '-DMSIME_EDITION=wubi' -or
            $configure[0].Values -notcontains "-DMSIME_HOST_LIBRARY=$library") { throw "Edition CMake configuration mismatch for $arch" }
        $copy = @($calls | Where-Object { $_.Name -eq 'cmake' -and $_.Values[-1] -eq (Join-Path $fixture "target/windows-wubi/$arch/bin/msime_host_api_wubi.dll") })
        if ($copy.Count -ne 1) { throw "Edition host DLL was not staged under its own name for $arch" }
    }
    $settings = @($calls | Where-Object { $_.Name -eq 'msbuild' })
    if ($settings.Count -ne 1 -or $settings[0].Values -notcontains '/p:MsimeEdition=wubi' -or
        $settings[0].Values -notcontains ('/p:HostApiLibrary=' + (Join-Path $fixture 'target/windows-wubi/x64/msime_host_api_wubi.dll.lib'))) {
        throw 'Edition settings build mismatch'
    }
    # 原生面板宿主和设置窗口一样链接按版本改名的导入库，否则它会去找 full 的 msime_host_api.dll。
    $panels = @($calls | Where-Object { $_.Name -eq 'cmake' -and $_.Values -contains '-DMSIME_PANELS_MODERN_WINDOWS=ON' })
    if ($panels.Count -ne 1 -or $panels[0].Values -notcontains '-DMSIME_EDITION=wubi' -or
        $panels[0].Values -notcontains ('-DMSIME_HOST_LIBRARY=' + (Join-Path $fixture 'target/windows-wubi/x64/msime_host_api_wubi.dll.lib')) -or
        $panels[0].Values -notcontains "-DCMAKE_RUNTIME_OUTPUT_DIRECTORY_RELWITHDEBINFO=$(Join-Path $fixture 'target/windows-wubi/x64/bin')") {
        throw 'Edition native panel host build mismatch'
    }
    if (@($calls | Where-Object { $_.Name -eq 'cmake' -and $_.Values[-1] -eq (Join-Path $fixture 'target/windows-wubi/x64/bin') -and $_.Values -contains (Join-Path $fixture 'target/windows-rust/x64/MSIME.exe') }).Count -ne 1) {
        throw 'Edition desktop shell was not staged in the edition output'
    }
    # 不是 full 的版本的 ARM64 Server 一侧同样按版本表改名宿主，用 lib /MACHINE:ARM64 生成同名导入库给 Server、设置窗口和面板链接。
    foreach ($exe in @('MetasequoiaImeServer.exe', 'MetasequoiaImeWatchdog.exe', 'msime-client-prepare.exe',
        'msime-mcp.exe', 'msime-client-settings.exe', 'MSIME.exe', 'msime-client-panels.exe')) {
        Write-PEFixture (Join-Path $fixture "target/windows-wubi/arm64/server-bin/$exe") arm64 exe
    }
    foreach ($dll in @('msime_host_api_wubi.dll') + $voiceRuntimeLibraries) {
        Write-PEFixture (Join-Path $fixture "target/windows-wubi/arm64/server-bin/$dll") arm64 dll
    }
    [IO.File]::WriteAllText((Join-Path $fixture 'target/windows-wubi/arm64/server-bin/msime-client-settings.pdb'), 'synthetic ARM64 WinUI symbols')
    $global:ClientBuildCalls.Clear()
    & $entry -RepoRoot $fixture -X64Dependencies $x64 -X86Dependencies $x86 -Arm64Dependencies $arm64Deps -Edition wubi
    $calls = @($global:ClientBuildCalls)
    $wubiArm64ServerLibrary = Join-Path $fixture 'target/windows-wubi/arm64/server/msime_host_api_wubi.dll.lib'
    if (@($calls | Where-Object { $_.Name -eq 'python' -and $_.Values -contains 'host-def' -and $_.Values -notcontains '--arm64' -and $_.Values -contains (Join-Path $fixture 'target/windows-rust/arm64/msime_host_api.dll') }).Count -ne 1 -or
        @($calls | Where-Object { $_.Name -eq 'lib' -and $_.Values -contains "/OUT:$wubiArm64ServerLibrary" -and $_.Values -contains '/MACHINE:ARM64' }).Count -ne 1 -or
        @($calls | Where-Object { $_.Name -eq 'msbuild' -and $_.Values -contains '/p:Platform=ARM64' -and $_.Values -contains "/p:HostApiLibrary=$wubiArm64ServerLibrary" -and $_.Values -contains '/p:MsimeEdition=wubi' }).Count -ne 1 -or
        @($calls | Where-Object { $_.Name -eq 'cmake' -and $_.Values[-1] -eq (Join-Path $fixture 'target/windows-wubi/arm64/server-bin/msime_host_api_wubi.dll') }).Count -ne 1) {
        throw 'Edition ARM64 Server host mismatch'
    }
    $global:ClientBuildCalls.Clear()
    $rejected = $false
    try { & $entry -RepoRoot $fixture -X64Dependencies $x64 -X86Dependencies $x86 -Edition klingon }
    catch { $rejected = $_.Exception.Message -like 'Edition klingon has no Windows identifiers*' }
    if (-not $rejected -or $global:ClientBuildCalls.Count -ne 0) { throw 'Unknown edition reached build tools' }
    # A plain ARM64 TIP would load in native processes only; emulated x64 ones need the ARM64EC half.
    Write-PEFixture (Join-Path $fixture 'target/windows-full/arm64/bin/MetasequoiaImeTsf.dll') arm64 dll
    $rejected = $false
    try { & $entry -RepoRoot $fixture -X64Dependencies $x64 -X86Dependencies $x86 }
    catch { $rejected = $_.Exception.Message -eq 'PE Arm64X hybrid metadata mismatch' }
    if (-not $rejected) { throw 'Build accepted an ARM64 TIP without its ARM64EC half' }
    Write-PEFixture (Join-Path $fixture 'target/windows-full/arm64/bin/MetasequoiaImeTsf.dll') arm64x dll
    # 三个架构都必须提供对应的 WER helper，不能只检查 TIP 本体。
    foreach ($arch in @('x86', 'x64', 'arm64')) {
        $helper = Join-Path $fixture "target/windows-full/$arch/bin/MetasequoiaImeCrashWer.dll"
        $expectedArch = if ($arch -eq 'arm64') { 'arm64x' } else { $arch }
        $wrongArch = if ($arch -eq 'x86') { 'x64' } else { 'x86' }
        Write-PEFixture $helper $wrongArch dll
        $rejected = $false
        try { & $entry -RepoRoot $fixture -X64Dependencies $x64 -X86Dependencies $x86 }
        catch { $rejected = $_.Exception.Message -eq 'PE architecture mismatch' }
        if (-not $rejected) { throw "Build accepted a wrong-architecture WER helper: $arch" }
        Remove-Item -LiteralPath $helper
        $rejected = $false
        try { & $entry -RepoRoot $fixture -X64Dependencies $x64 -X86Dependencies $x86 }
        catch { $rejected = $_.Exception.Message -like '*MetasequoiaImeCrashWer.dll*' }
        if (-not $rejected) { throw "Build accepted a missing WER helper: $arch" }
        Write-PEFixture $helper $expectedArch dll
    }
    Write-PEFixture (Join-Path $fixture 'target/windows-full/x64/bin/onnxruntime.dll') x86 dll
    $rejected = $false
    try { & $entry -RepoRoot $fixture -X64Dependencies $x64 -X86Dependencies $x86 }
    catch { $rejected = $_.Exception.Message -eq 'PE architecture mismatch' }
    if (-not $rejected) { throw 'Build accepted a 32-bit voice runtime beside the 64-bit Server' }
    Write-PEFixture (Join-Path $fixture 'target/windows-full/x64/bin/onnxruntime.dll') x64 dll
    Write-PEFixture (Join-Path $fixture 'target/windows-full/x86/bin/msime_host_api.dll') x64 dll
    $rejected = $false
    try { & $entry -RepoRoot $fixture -X64Dependencies $x64 -X86Dependencies $x86 }
    catch { $rejected = $_.Exception.Message -eq 'PE architecture mismatch' }
    if (-not $rejected) { throw 'Build accepted mixed-architecture output' }
    if ((Get-Location).Path -ne $originalLocation -or $env:CMAKE_PREFIX_PATH -ne $originalPrefix -or
        $env:CARGO_TARGET_DIR -ne $originalTarget -or $env:CARGO_PROFILE_RELEASE_DEBUG -ne $originalDebug -or
        $env:CARGO_TARGET_X86_64_PC_WINDOWS_MSVC_RUSTFLAGS -ne $originalX64Flags -or
        $env:CARGO_TARGET_I686_PC_WINDOWS_MSVC_RUSTFLAGS -ne $originalX86Flags -or
        $env:CARGO_TARGET_AARCH64_PC_WINDOWS_MSVC_RUSTFLAGS -ne $originalArm64Flags -or $env:MSIME_VERSION -ne $originalVersion) {
        throw 'PE verification failure leaked caller environment'
    }
    # ort-sys copies the ONNX Runtime library into its own build directory once; when the stamped digest is not the locked one, the x64 build cleans ort-sys before building the host and stamps the locked digest afterwards.
    [IO.File]::WriteAllText($ortStamp, "stale`n")
    $global:ClientBuildCalls.Clear()
    & (Join-Path $PSScriptRoot '../../Build-RustOutputs.ps1') -Architecture x64 -OutputDirectory (Join-Path $fixture 'target/windows-rust') -RepoRoot $fixture
    $calls = @($global:ClientBuildCalls)
    if ($calls[1].Name -ne 'cargo' -or $calls[1].Values -notcontains 'clean' -or $calls[1].Values -notcontains 'ort-sys' -or
        $calls[1].Values -notcontains 'x86_64-pc-windows-msvc' -or $calls[2].Values -notcontains 'build' -or
        (Get-Content -LiteralPath $ortStamp -Raw).Trim() -ne $ortDigest) {
        throw 'A stale ONNX Runtime stamp did not clean ort-sys before the host build'
    }
    if ($env:ORT_LIB_LOCATION -ne $originalOrtLocation) { throw 'Build-RustOutputs.ps1 leaked ORT_LIB_LOCATION' }
    # -LocalDevelopment（本机安装）让 release 增量编译、codegen-units 256、调试信息只留行号表；发布构建保持完整调试信息，两种都不把这些变量漏给调用方。
    $originalIncremental = $env:CARGO_PROFILE_RELEASE_INCREMENTAL
    $originalCodegenUnits = $env:CARGO_PROFILE_RELEASE_CODEGEN_UNITS
    function global:cargo { $global:ClientBuildCalls.Add(@{ Name = 'cargo'; Values = $args; Debug = $env:CARGO_PROFILE_RELEASE_DEBUG; Incremental = $env:CARGO_PROFILE_RELEASE_INCREMENTAL; CodegenUnits = $env:CARGO_PROFILE_RELEASE_CODEGEN_UNITS; X86Flags = $env:CARGO_TARGET_I686_PC_WINDOWS_MSVC_RUSTFLAGS }); $global:LASTEXITCODE = 0 }
    foreach ($local in $true, $false) {
        $global:ClientBuildCalls.Clear()
        & (Join-Path $PSScriptRoot '../../Build-RustOutputs.ps1') -Architecture x86 -OutputDirectory (Join-Path $fixture 'target/windows-rust') -RepoRoot $fixture -LocalDevelopment:$local
        $cargoCalls = @($global:ClientBuildCalls | Where-Object { $_.Name -eq 'cargo' })
        $expectedDebug, $expectedIncremental, $expectedUnits = if ($local) { 'line-tables-only', 'true', '256' } else { '2', $originalIncremental, $originalCodegenUnits }
        if ($cargoCalls.Count -ne 2 -or @($cargoCalls | Where-Object { $_.Debug -ne $expectedDebug -or $_.Incremental -ne $expectedIncremental -or $_.CodegenUnits -ne $expectedUnits }).Count -ne 0) {
            throw "Rust profile settings mismatch (LocalDevelopment=$local)"
        }
        # x86 的 TSF 宿主在本机构建时多带一份 -C metadata，增量目录才不和普通宿主共用；发布构建的 RUSTFLAGS 不变。
        $expectedTipFlags = if ($local) { '-C target-feature=+crt-static -C metadata=msime-tsf-host' } else { '-C target-feature=+crt-static' }
        if ($cargoCalls[0].X86Flags -ne $originalX86Flags -or $cargoCalls[1].X86Flags -ne $expectedTipFlags) { throw "x86 TSF host flags mismatch (LocalDevelopment=$local)" }
        if ($env:CARGO_PROFILE_RELEASE_INCREMENTAL -ne $originalIncremental -or $env:CARGO_PROFILE_RELEASE_CODEGEN_UNITS -ne $originalCodegenUnits -or
            $env:CARGO_PROFILE_RELEASE_DEBUG -ne $originalDebug) {
            throw 'Build-RustOutputs.ps1 leaked the local profile settings'
        }
    }
    function global:cargo { Invoke-ClientCommandProbe cargo $args }
    # -SkipArm64（本机安装）：Rust 只编 x64 和 x86，不编 Arm64X TIP、不检查 arm64/bin；-Parallel 交给每个 CMake 构建。
    Remove-Item -LiteralPath (Join-Path $fixture 'target/windows-full/arm64/bin') -Recurse -Force
    # 上面混架构的用例把 x86 宿主换成了 x64 的，换回来。
    Write-PEFixture (Join-Path $fixture 'target/windows-full/x86/bin/msime_host_api.dll') x86 dll
    $global:ClientBuildCalls.Clear()
    & $entry -RepoRoot $fixture -X64Dependencies $x64 -X86Dependencies $x86 -TargetVersion '2026.9.1' -SkipArm64 -Parallel 13
    $calls = @($global:ClientBuildCalls)
    if (@($calls | Where-Object { $_.Values -contains 'aarch64-pc-windows-msvc' -or $_.Values -match 'ARM64' -or $_.Values -contains '--arm64' }).Count -ne 0) {
        throw 'SkipArm64 still built ARM64'
    }
    $builds = @($calls | Where-Object { $_.Name -eq 'cmake' -and $_.Values -contains '--build' })
    if ($builds.Count -ne 3 -or @($builds | Where-Object { [Array]::IndexOf($_.Values, '13') -ne ([Array]::IndexOf($_.Values, '--parallel') + 1) }).Count -ne 0) {
        throw 'Parallel was not passed to every CMake build'
    }
    $rejected = $false
    try { & $entry -RepoRoot $fixture -X64Dependencies $x64 -X86Dependencies $x86 -SkipArm64 -Arm64Dependencies $arm64Deps }
    catch { $rejected = $_.Exception.Message -eq 'SkipArm64 cannot be combined with Arm64Dependencies' }
    if (-not $rejected) { throw 'SkipArm64 accepted an ARM64 dependency prefix' }
    Write-Output 'Client build orchestration: targets, dependency scopes, failure stages and PE gate passed'
} finally {
    Remove-Item Function:/cargo, Function:/cmake, Function:/pnpm, Function:/msbuild, Function:/python, Function:/lib, Function:/Invoke-ClientCommandProbe -ErrorAction SilentlyContinue
    Remove-Variable ClientBuildCalls, ClientBuildFailAt, ClientBuildOrtLocation -Scope Global -ErrorAction SilentlyContinue
    if (Test-Path $fixture) { Remove-Item -LiteralPath $fixture -Recurse -Force }
}
