$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
$fixture = Join-Path ([IO.Path]::GetTempPath()) ('msime-package-' + [Guid]::NewGuid())
function Write-Fixture([string]$Relative, [string]$Text = 'fixture') {
    $path = Join-Path $fixture $Relative
    New-Item -ItemType Directory -Force -Path (Split-Path $path) | Out-Null
    [IO.File]::WriteAllText($path, $Text)
}
try {
    $installer = Join-Path $fixture 'installer'
    New-Item -ItemType Directory -Force -Path $installer | Out-Null
    Copy-Item (Join-Path $PSScriptRoot '../Prepare-PackageFiles.ps1') $installer
    Copy-Item (Join-Path $PSScriptRoot '../Get-VerifiedDesktopResources.ps1') $installer
    Copy-Item (Join-Path $PSScriptRoot '../msime_setup.iss') $installer
    Copy-Item (Join-Path $PSScriptRoot '../config.default.toml') $installer
    Copy-Item (Join-Path $PSScriptRoot '../assets') $installer -Recurse
    # Prepare-PackageFiles.ps1 从版本表取本次打包的版本，fixture 用仓库里的那一份。
    New-Item -ItemType Directory -Force -Path (Join-Path $fixture 'shared/contracts') | Out-Null
    Copy-Item (Join-Path $PSScriptRoot '../../../../shared/contracts/editions.json') (Join-Path $fixture 'shared/contracts/editions.json')
    # 不传 -TargetVersion 时版本取 platforms/windows/version.txt，也就是脚本所在目录的上一层；fixture 里 installer 的上一层是 fixture 本身。
    Copy-Item (Join-Path $PSScriptRoot '../../version.txt') (Join-Path $fixture 'version.txt')
    # 落定重排模型和手写模型由设置应用按需下载，不进安装包：构建目录里即使有它们（以前的构建取过），也不能被装进去。
    function Assert-NoOnDemandModels([string]$Context) {
        foreach ($absent in @('server_exe/handwriting', 'server_exe/settled-model')) {
            if (Test-Path (Join-Path $installer $absent)) { throw "$Context packaged an on-demand model directory: $absent" }
        }
        $models = @(Get-ChildItem -LiteralPath (Join-Path $installer 'server_exe'), (Join-Path $installer 'app_data') -Recurse -File -Include '*.model', 'sentence-model-desktop.safetensors', 'HandwritingModel-LICENSE.txt' -ErrorAction SilentlyContinue)
        if ($models.Count -ne 0) { throw "$Context packaged on-demand model files: $($models.FullName -join ', ')" }
    }
    foreach ($file in @(
        'server/build-release/bin/Release/MetasequoiaImeServer.exe',
        'server/build-release/bin/Release/MetasequoiaImeServer.pdb',
        'server/build-release/bin/Release/MetasequoiaImeWatchdog.exe',
        'server/build-release/bin/Release/MetasequoiaImeWatchdog.pdb',
        'server/build-release/bin/Release/msime-mcp.exe',
        'server/build-release/bin/Release/msime-mcp.pdb',
        'server/build-release/bin/Release/MetasequoiaImeServerTests.exe',
        'server/build-release/bin/Release/MetasequoiaImeServerTests.pdb',
        'server/build-release/bin/Release/test_webview_contract.exe',
        'server/build-release/bin/Release/test_webview_contract.pdb',
        'server/build-release/bin/Release/windows-first-run.exe',
        'server/build-release/bin/Release/nested/windows-server-launch.exe',
        'server/build-release/bin/Release/nested/windows-server-launch.pdb',
        'server/build-release/bin/Release/msime-client-prepare.exe',
        'server/build-release/bin/Release/msime-client-prepare.pdb',
        'server/build-release/bin/Release/msime-client-settings.exe',
        'server/build-release/bin/Release/msime-client-settings.pdb',
        'server/build-release/bin/Release/MSIME.exe',
        'server/build-release/bin/Release/WebView2Loader.dll',
        'server/build-release/bin/Release/msime-client-panels.exe',
        'server/build-release/bin/Release/msime-client-panels.pdb',
        'server/build-release/bin/Release/RestartAgent.exe',
        'windows/build32-release/Release/MetasequoiaImeTsf.dll',
        'windows/build32-release/Release/MetasequoiaImeTsf.pdb',
        'windows/build32-release/Release/MetasequoiaImeCrashWer.dll',
        'windows/build32-release/Release/MetasequoiaImeCrashWer.pdb',
        'windows/build64-release/Release/MetasequoiaImeTsf.dll',
        'windows/build64-release/Release/MetasequoiaImeTsf.pdb',
        'windows/build64-release/Release/MetasequoiaImeCrashWer.dll',
        'windows/build64-release/Release/MetasequoiaImeCrashWer.pdb',
        'THIRD_PARTY_NOTICES.txt',
        'LICENSE',
        'target/release/msime-desktop.exe',
        'target/handwriting-model/handwriting-zh_CN.model',
        'target/handwriting-model/HandwritingModel-LICENSE.txt',
        'target/settled-model/sentence-model-desktop.safetensors',
        'target/neural-model/sentence-model-desktop.safetensors',
        'target/language-dictionaries/msime-zhuyin.db',
        'target/language-dictionaries/msime-libchewing_data_LICENSE.txt',
        'target/language-dictionaries/msime-stroke.db',
        'target/language-dictionaries/msime-rime_stroke_LICENSE.txt',
        'resources/helpcodes/zrm_helpcode_big_unique.txt',
        'resources/helpcodes/NOTICE-wubi86.md',
        'resources/sound-packs/default/plugin.toml',
        'resources/sound-packs/default/key.wav',
        'target/plugin-packs/script/uuid/plugin.toml',
        'target/plugin-packs/script/uuid/uuid.wasm',
        'target/plugin-packs/phrase_table/latex-symbols/plugin.toml',
        'target/offline-glosses/zh-fr.db',
        'target/offline-glosses/offline-glosses-NOTICE.txt',
        'target/pronunciations/en-phonetic.db',
        'target/pronunciations/pronunciations-NOTICE.txt',
        'target/target-pronunciations/fr-phonetic.db',
        'target/target-pronunciations/ko-phonetic.db',
        'target/target-pronunciations/target-pronunciations-NOTICE.txt',
        'target/character-glosses/zh-en.db',
        'target/character-glosses/character-glosses-NOTICE.txt',
        'target/word-glosses/zh-en.db',
        'target/wordbooks/cet4.json',
        'target/wordbooks/wordbooks-NOTICE.txt'
    )) { Write-Fixture $file }
    Write-Fixture 'windows/build32-release/Release/msime_host_api.dll' 'synthetic x86 host'
    Write-Fixture 'windows/build64-release/Release/msime_host_api.dll' 'synthetic x64 host'
    Write-Fixture 'windows/build32-release/Release/msime_host_api_tip.dll' 'synthetic x86 TSF host'
    Write-Fixture 'windows/build64-release/Release/msime_host_api_tip.dll' 'synthetic x64 TSF host'
    Write-Fixture 'windows/build32-release/Release/synthetic-runtime.dll' 'synthetic x86 dependency'
    Write-Fixture 'windows/build64-release/Release/synthetic-runtime.dll' 'synthetic x64 dependency'
    # Build-Client.ps1 的 Arm64X TIP、它的 PDB 和 ARM64 宿主 DLL；宿主 DLL 的 PDB 也留在这里，从不暂存。
    foreach ($edition in @('full', 'wubi', 'vietnamese')) {
        $suffix = if ($edition -eq 'full') { '' } else { "_$edition" }
        Write-Fixture "target/windows-$edition/arm64/bin/MetasequoiaImeTsf.dll" "synthetic $edition Arm64X TIP"
        Write-Fixture "target/windows-$edition/arm64/bin/MetasequoiaImeTsf.pdb" "synthetic $edition Arm64X TIP symbols"
        Write-Fixture "target/windows-$edition/arm64/bin/MetasequoiaImeCrashWer.dll" "synthetic $edition Arm64X WER helper"
        Write-Fixture "target/windows-$edition/arm64/bin/MetasequoiaImeCrashWer.pdb" "synthetic $edition Arm64X WER symbols"
        Write-Fixture "target/windows-$edition/arm64/bin/msime_host_api$($suffix)_arm64.dll" "synthetic $edition ARM64 host"
        Write-Fixture "target/windows-$edition/arm64/bin/msime_host_api.pdb" "synthetic $edition ARM64 host symbols"
    }
    # The GPL text differs from every dictionary licence, so a staging that ships the wrong file as LICENSE.txt is visible below.
    Write-Fixture 'LICENSE' 'GNU GENERAL PUBLIC LICENSE fixture'
    $english = Join-Path $fixture 'target/desktop-resources/msime-english.db'
    New-Item -ItemType Directory -Force (Split-Path -Parent $english) | Out-Null
    python -c "import sqlite3,sys; sqlite3.connect(sys.argv[1]).execute('CREATE TABLE english_words(word TEXT,display TEXT,weight INTEGER,PRIMARY KEY(word,display))')" $english
    if ($LASTEXITCODE -ne 0) { throw 'Failed to create packaging fixture' }
    $artifacts = @(
        foreach ($name in @('msime-pinyin.db', 'msime-wubi.db', 'msime-english.db', 'msime-scowl_Copyright.txt', 'msime-others.db',
                            'msime-japanese.dat', 'msime-mozc_dictionary_oss_README.txt', 'msime-mozc_LICENSE.txt',
                            'msime-dictionary-manifest.json')) {
            if ($name -ne 'msime-english.db') { Write-Fixture "target/desktop-resources/$name" "synthetic pinned $name" }
            $path = Join-Path $fixture "target/desktop-resources/$name"
            @{ name = $name; size = (Get-Item $path).Length; sha256 = (Get-FileHash $path).Hash.ToLowerInvariant() }
        }
    )
    Write-Fixture 'resources/desktop-dictionary.lock.json' (@{
        source_commit = ('a' * 40); artifacts = $artifacts
    } | ConvertTo-Json -Depth 5)
    Write-Fixture 'target/desktop-resources/unlisted-private-file.txt' 'synthetic excluded data'
    # 两档逐键重排模型（scripts/fetch_rerank_model.py 下载到 target/rerank-model），按合成的锁核对后装进 Server 目录旁边。
    $rerankModels = @(foreach ($directory in @('rerank-model', 'rerank-model-small')) {
        @{ directory = $directory; artifacts = @(foreach ($name in @('lm_step.ort', 'model.json', 'vocab.json')) {
            Write-Fixture "target/rerank-model/$directory/$name" "synthetic $directory $name"
            $path = Join-Path $fixture "target/rerank-model/$directory/$name"
            @{ name = "$directory-$name"; file = $name; size = (Get-Item $path).Length; sha256 = (Get-FileHash $path).Hash.ToLowerInvariant() }
        }) }
    })
    Write-Fixture 'resources/rerank-model.lock.json' (@{ release_tag = 'rerank-v2'; models = $rerankModels } | ConvertTo-Json -Depth 6)
    Write-Fixture 'target/rerank-model/rerank-model/stray.bin' 'synthetic file the lock does not name'
    Write-Fixture 'server/build-release/bin/Release/resources/stale.txt' 'synthetic stale bundle'
    & (Join-Path $installer 'Prepare-PackageFiles.ps1') -RepoRoot $fixture -TargetVersion '2026.9.1'
    # 改写版本号之后安装脚本还是带 BOM 的 UTF-8：Inno Setup 6.3 之前读没有 BOM 的脚本按
    # 打包机器的 ANSI 代码页解释，脚本里的开始菜单项名和 [Code] 的提示都是中文，Windows 7
    # 那条流水线用的 6.2.2 正在这个范围里（editions.iss 上发生过，见 #10638）。
    $issBytes = [IO.File]::ReadAllBytes((Join-Path $installer 'msime_setup.iss'))
    if ($issBytes.Length -lt 3 -or $issBytes[0] -ne 0xEF -or $issBytes[1] -ne 0xBB -or $issBytes[2] -ne 0xBF) {
        throw 'Rewriting the installer version dropped the UTF-8 BOM from msime_setup.iss'
    }
    if ([IO.File]::ReadAllText((Join-Path $installer 'msime_setup.iss')) -notmatch '(?m)^#define\s+MyAppVersion\s+"2026\.9\.1"\s*$') {
        throw 'Installer version was not written into msime_setup.iss'
    }
    # 只有 .iss 要 BOM。Server 目录的版本声明交给 serde_json 解析，带 BOM 时 MSIME.exe 启动检查不过直接退出（#10816）；出厂配置模板与仓库里那一份一样不带 BOM。Get-Content -Encoding UTF8 会吞掉 BOM，所以这里按字节查。
    foreach ($relative in @('server_exe/edition.json', 'app_data/config.default.toml')) {
        $stagedBytes = [IO.File]::ReadAllBytes((Join-Path $installer $relative))
        if ($stagedBytes.Length -ge 3 -and $stagedBytes[0] -eq 0xEF -and $stagedBytes[1] -eq 0xBB -and $stagedBytes[2] -eq 0xBF) {
            throw "$relative was staged with a UTF-8 BOM"
        }
    }
    # tsf_dll\arm64 包含 Arm64X TIP、它的 PDB、WER helper 和 ARM64 宿主 DLL：TIP 的 ARM64EC 那一半用的 x64 宿主由 tsf_dll\64 装进同一个版本目录。
    $arm64Staged = @(Get-ChildItem -LiteralPath (Join-Path $installer 'tsf_dll/arm64') -File | ForEach-Object Name | Sort-Object)
    if (($arm64Staged -join ',') -ne 'MetasequoiaImeCrashWer.dll,MetasequoiaImeTsf.dll,MetasequoiaImeTsf.pdb,msime_host_api_arm64.dll' -or
        [IO.File]::ReadAllText((Join-Path $installer 'tsf_dll/arm64/MetasequoiaImeTsf.dll')) -ne 'synthetic full Arm64X TIP' -or
        [IO.File]::ReadAllText((Join-Path $installer 'tsf_dll/arm64/msime_host_api_arm64.dll')) -ne 'synthetic full ARM64 host') {
        throw "tsf_dll/arm64 is not the Arm64X TIP and its ARM64 host: $($arm64Staged -join ', ')"
    }
    $arm64Tip = Join-Path $fixture 'target/windows-full/arm64/bin/MetasequoiaImeTsf.dll'
    Move-Item -LiteralPath $arm64Tip -Destination "$arm64Tip.moved"
    $rejected = $false
    try { & (Join-Path $installer 'Prepare-PackageFiles.ps1') -RepoRoot $fixture } catch { $rejected = $_.Exception.Message -match 'Arm64X TSF' }
    if (-not $rejected) { throw 'Package without the Arm64X TIP was accepted' }
    # 本机安装的 -SkipArm64：没有 Arm64X TIP 也能暂存，tsf_dll\arm64 和 server_exe_arm64 都不出现，安装脚本据此在 Windows on Arm 上拒绝安装；它不和发布构建要求 ARM64 Server 的开关同用。
    & (Join-Path $installer 'Prepare-PackageFiles.ps1') -RepoRoot $fixture -SkipArm64
    if ((Test-Path -LiteralPath (Join-Path $installer 'tsf_dll/arm64')) -or (Test-Path -LiteralPath (Join-Path $installer 'server_exe_arm64')) -or
        -not (Test-Path -LiteralPath (Join-Path $installer 'tsf_dll/64/MetasequoiaImeTsf.dll') -PathType Leaf)) {
        throw 'SkipArm64 staging still carries ARM64 files or lost the x64 TIP'
    }
    $savedRequire = $env:MSIME_REQUIRE_ARM64_SERVER
    try {
        $env:MSIME_REQUIRE_ARM64_SERVER = '1'
        $rejected = $false
        try { & (Join-Path $installer 'Prepare-PackageFiles.ps1') -RepoRoot $fixture -SkipArm64 } catch { $rejected = $_.Exception.Message -match 'SkipArm64' }
        if (-not $rejected) { throw 'SkipArm64 was accepted for a build that requires the ARM64 Server' }
    } finally { $env:MSIME_REQUIRE_ARM64_SERVER = $savedRequire }
    Move-Item -LiteralPath "$arm64Tip.moved" -Destination $arm64Tip
    & (Join-Path $installer 'Prepare-PackageFiles.ps1') -RepoRoot $fixture
    # 每个架构的 helper 缺失时，预检必须拒绝且完整保留上一次暂存内容。
    function Get-StagingSnapshot([string]$Root) {
        return (@(Get-ChildItem -LiteralPath $Root -Recurse -File | Sort-Object FullName | ForEach-Object {
            "$($_.FullName.Substring($Root.Length + 1))=$((Get-FileHash -LiteralPath $_.FullName).Hash)"
        }) -join "`n")
    }
    foreach ($helper in @('windows/build32-release/Release/MetasequoiaImeCrashWer.dll',
                         'windows/build64-release/Release/MetasequoiaImeCrashWer.dll',
                         'target/windows-full/arm64/bin/MetasequoiaImeCrashWer.dll')) {
        $path = Join-Path $fixture $helper
        $before = Get-StagingSnapshot $installer
        Move-Item -LiteralPath $path -Destination "$path.moved"
        try {
            $rejected = $false
            try { & (Join-Path $installer 'Prepare-PackageFiles.ps1') -RepoRoot $fixture }
            catch { $rejected = $_.Exception.Message -like '*WER helper*' }
            if (-not $rejected) { throw "Missing WER helper was accepted: $helper" }
            if ((Get-StagingSnapshot $installer) -cne $before) { throw "WER helper preflight damaged staging: $helper" }
        } finally {
            Move-Item -LiteralPath "$path.moved" -Destination $path
        }
    }
    $omittedFull = @('msime-japanese.dat', 'msime-mozc_dictionary_oss_README.txt', 'msime-mozc_LICENSE.txt', 'msime-wubi.db')
    foreach ($artifact in $artifacts | Where-Object { $_.name -notin $omittedFull }) {
        $path = Join-Path $installer "server_exe/resources/$($artifact.name)"
        if ((Get-FileHash $path).Hash -ne $artifact.sha256) { throw 'Packaged resource hash mismatch' }
    }
    foreach ($name in $omittedFull) {
        if (Test-Path (Join-Path $installer "server_exe/resources/$name")) {
            throw "Full package unexpectedly included optional resource: $name"
        }
    }
    if (Test-Path (Join-Path $installer 'server_exe/resources/unlisted-private-file.txt')) {
        throw 'Packaged an unlisted resource'
    }
    if (Test-Path (Join-Path $installer 'server_exe/resources/stale.txt')) {
        throw 'Packaged unverified native build resources'
    }
    $pinned = Join-Path $fixture 'target/desktop-resources/msime-pinyin.db'
    $originalPinned = [IO.File]::ReadAllText($pinned)
    foreach ($bad in @('short', ('x' * $originalPinned.Length))) {
        [IO.File]::WriteAllText($pinned, $bad)
        $rejected = $false
        try { & (Join-Path $installer 'Prepare-PackageFiles.ps1') -RepoRoot $fixture } catch { $rejected = $true }
        if (-not $rejected) { throw 'Invalid pinned resource accepted' }
        if ([IO.File]::ReadAllText((Join-Path $installer 'server_exe/resources/msime-pinyin.db')) -ne $originalPinned) {
            throw 'Failed resource preflight damaged previous staging'
        }
    }
    [IO.File]::WriteAllText($pinned, $originalPinned)
    foreach ($file in @('tsf_dll/32/MetasequoiaImeTsf.dll', 'tsf_dll/32/MetasequoiaImeTsf.pdb',
                         'tsf_dll/64/MetasequoiaImeTsf.dll', 'tsf_dll/64/MetasequoiaImeTsf.pdb',
                         'tsf_dll/32/MetasequoiaImeCrashWer.dll', 'tsf_dll/64/MetasequoiaImeCrashWer.dll',
                         'tsf_dll/32/msime_host_api_tip.dll', 'tsf_dll/64/msime_host_api_tip.dll',
                         'tsf_dll/arm64/MetasequoiaImeCrashWer.dll',
                         'server_exe/MetasequoiaImeServer.pdb',
                         'server_exe/MetasequoiaImeWatchdog.exe',
                         'server_exe/MetasequoiaImeWatchdog.pdb',
                         'server_exe/msime-mcp.exe',
                         'server_exe/msime-mcp.pdb',
                         'server_exe/msime-client-settings.exe',
                         'server_exe/msime-client-settings.pdb',
                         'server_exe/msime-client-panels.exe',
                         'server_exe/msime-client-panels.pdb',
                         'server_exe/msime-client-prepare.exe',
                         'server_exe/msime-client-prepare.pdb',
                         'server_exe/RestartAgent.exe',
                         'server_exe/offline-glosses/zh-fr.db',
                         'server_exe/offline-glosses/offline-glosses-NOTICE.txt',
                         'server_exe/pronunciations/en-phonetic.db',
                         'server_exe/pronunciations/pronunciations-NOTICE.txt',
                         'server_exe/target-pronunciations/fr-phonetic.db',
                         'server_exe/target-pronunciations/ko-phonetic.db',
                         'server_exe/target-pronunciations/target-pronunciations-NOTICE.txt',
                         'server_exe/character-glosses/zh-en.db',
                         'server_exe/character-glosses/character-glosses-NOTICE.txt',
                         'server_exe/wordbooks/cet4.json',
                         'server_exe/wordbooks/wordbooks-NOTICE.txt',
                         'server_exe/rerank-model/lm_step.ort', 'server_exe/rerank-model/model.json', 'server_exe/rerank-model/vocab.json',
                         'server_exe/rerank-model-small/lm_step.ort', 'server_exe/rerank-model-small/model.json', 'server_exe/rerank-model-small/vocab.json',
                         'app_data/helpcodes/zrm_helpcode_big_unique.txt',
                         'app_data/sound-packs/default/plugin.toml', 'app_data/sound-packs/default/key.wav',
                         'server_exe/plugin-packs/script/uuid/plugin.toml',
                         'server_exe/plugin-packs/script/uuid/uuid.wasm',
                         'server_exe/plugin-packs/phrase_table/latex-symbols/plugin.toml',
                         'THIRD_PARTY_NOTICES.txt', 'LICENSE.txt')) {
        if (-not (Test-Path (Join-Path $installer $file))) { throw "Missing packaged file: $file" }
    }
    # 官方插件包只进 Program Files 下的 Server 目录，不进普通用户可写的 DataDir。
    if (Test-Path (Join-Path $installer 'app_data/plugin-packs')) { throw 'Staged the official plugin packs into the user-writable data directory' }
    Assert-NoOnDemandModels 'Full package'
    # 只装锁里列出的模型文件；模型文件与锁不符时拒绝，并且不动上一次暂存的模型。
    if (Test-Path (Join-Path $installer 'server_exe/rerank-model/stray.bin')) { throw 'Packaged a rerank model file the lock does not name' }
    if ([IO.File]::ReadAllText((Join-Path $installer 'server_exe/rerank-model-small/lm_step.ort')) -ne 'synthetic rerank-model-small lm_step.ort') { throw 'Rerank model staged from the wrong file' }
    $rerankSource = Join-Path $fixture 'target/rerank-model/rerank-model/lm_step.ort'
    [IO.File]::WriteAllText($rerankSource, 'x' * (Get-Item $rerankSource).Length)
    $rejected = $false
    try { & (Join-Path $installer 'Prepare-PackageFiles.ps1') -RepoRoot $fixture } catch { $rejected = $_.Exception.Message -match 'rerank-model\.lock\.json' }
    if (-not $rejected) { throw 'A rerank model that does not match its lock was accepted' }
    [IO.File]::WriteAllText($rerankSource, 'synthetic rerank-model lm_step.ort')
    # 读音和英文释义表只随授权声明一起装：夹具里 word-glosses 没有声明，就不装。
    if (Test-Path (Join-Path $installer 'server_exe/word-glosses')) { throw 'Packaged word glosses without their notice' }
    if (Test-Path (Join-Path $installer 'app_data/helpcodes/NOTICE-wubi86.md')) { throw 'Staged a helpcode notice as a table' }
    # 现代 Windows 包把语言词库放进按需资源包；完整词库构建通过环境变量明确要求暂存。即使暂存了词库自带的授权文本，LICENSE.txt 仍是仓库的 GPL 文本。
    if ([IO.File]::ReadAllText((Join-Path $installer 'LICENSE.txt')) -ne 'GNU GENERAL PUBLIC LICENSE fixture') { throw 'LICENSE.txt is not the repository LICENSE' }
    if (Test-Path (Join-Path $installer 'server_exe/language-dictionaries')) { throw 'Modern package staged language dictionaries without an explicit requirement' }
    $languageDictionaryNames = @('msime-zhuyin.db', 'msime-libchewing_data_LICENSE.txt', 'msime-stroke.db', 'msime-rime_stroke_LICENSE.txt')
    Write-Fixture 'target/language-dictionaries/msime-cantonese.db'
    Write-Fixture 'target/language-dictionaries/msime-rime_cantonese_LICENSE.txt'
    $languageArtifacts = @(foreach ($name in @('msime-cantonese.db', 'msime-zhuyin.db', 'msime-stroke.db')) {
        $path = Join-Path $fixture "target/language-dictionaries/$name"
        @{ name = $name; size = (Get-Item $path).Length; sha256 = (Get-FileHash $path).Hash.ToLowerInvariant() }
    })
    Write-Fixture 'resources/language-dictionaries.lock.json' (@{ artifacts = $languageArtifacts } | ConvertTo-Json -Depth 5)
    $languageDictionaryRequirement = $false
    try {
        $env:MSIME_REQUIRE_LANGUAGE_DICTIONARIES = '1'
        & (Join-Path $installer 'Prepare-PackageFiles.ps1') -RepoRoot $fixture
        $languageDictionaryRequirement = $true
        foreach ($name in $languageDictionaryNames) {
            if (-not (Test-Path (Join-Path $installer "server_exe/language-dictionaries/$name"))) { throw "Missing language dictionary file: $name" }
        }
        if (-not (Test-Path (Join-Path $installer 'server_exe/language-dictionaries/msime-cantonese.db'))) { throw 'Explicit language dictionary staging omitted Cantonese' }
    Remove-Item (Join-Path $fixture 'target/language-dictionaries/msime-rime_cantonese_LICENSE.txt') -Force
    $rejected = $false
    try { & (Join-Path $installer 'Prepare-PackageFiles.ps1') -RepoRoot $fixture } catch { $rejected = $_.Exception.Message -match 'rime_cantonese_LICENSE' }
    if (-not $rejected) { throw 'A language dictionary without its licence was accepted' }
    Write-Fixture 'target/language-dictionaries/msime-rime_cantonese_LICENSE.txt'
    Remove-Item (Join-Path $fixture 'target/language-dictionaries/msime-cantonese.db') -Force
    } finally {
        Remove-Item Env:MSIME_REQUIRE_LANGUAGE_DICTIONARIES -ErrorAction SilentlyContinue
    }
    if (-not $languageDictionaryRequirement) { throw 'The explicit language dictionary requirement was not exercised' }
    & (Join-Path $installer 'Prepare-PackageFiles.ps1') -RepoRoot $fixture
    foreach ($testFile in @(
        'server_exe/MetasequoiaImeServerTests.exe',
        'server_exe/MetasequoiaImeServerTests.pdb',
        'server_exe/test_webview_contract.exe',
        'server_exe/test_webview_contract.pdb',
        'server_exe/windows-first-run.exe',
        'server_exe/nested/windows-server-launch.exe',
        'server_exe/nested/windows-server-launch.pdb'
    )) {
        if (Test-Path (Join-Path $installer $testFile)) { throw "Packaged a test file: $testFile" }
    }
    $serverPdbFixture = Join-Path $fixture 'server/build-release/bin/Release/MetasequoiaImeServer.pdb'
    Remove-Item $serverPdbFixture -Force
    $rejected = $false
    try { & (Join-Path $installer 'Prepare-PackageFiles.ps1') -RepoRoot $fixture } catch { $rejected = $_.Exception.Message -match 'PDB' }
    if (-not $rejected) { throw 'Missing production PDB was accepted' }
    [IO.File]::WriteAllText($serverPdbFixture, 'fixture')
    # 发布时 Server 输出目录同时作为 x64 TIP 目录传入，所以自包含的 Windows App SDK 和语音运行时就在 64 位 TIP 旁边。tsf_dll\64 只取 TIP、它的宿主 DLL 和 32 位 TIP 也有的那些依赖；Server 暂存目录去掉 TIP 以及 msime_setup.iss 从 tsf_dll\64 装进 Server 目录的那些文件。
    $sharedOutput = 'server/build-release/bin/Release'
    $sharedTipFiles = @('MetasequoiaImeTsf.dll', 'MetasequoiaImeTsf.pdb', 'MetasequoiaImeCrashWer.dll', 'msime_host_api.dll', 'msime_host_api_tip.dll', 'synthetic-runtime.dll')
    foreach ($name in $sharedTipFiles) {
        Copy-Item (Join-Path $fixture "windows/build64-release/Release/$name") (Join-Path $fixture $sharedOutput)
    }
    $serverOnlyFiles = @('Microsoft.UI.Xaml.dll', 'Microsoft.WindowsAppRuntime.dll', 'sherpa-onnx-c-api.dll', 'onnxruntime.dll', 'onnxruntime_providers_shared.dll')
    foreach ($name in $serverOnlyFiles) { Write-Fixture "$sharedOutput/$name" "server-only $name" }
    # Build-Client.ps1 把宿主 DLL 的 PDB 留在这个目录里供发布的符号包使用；它从不暂存。
    Write-Fixture "$sharedOutput/msime_host_api.pdb" 'synthetic x64 host symbols'
    Write-Fixture "$sharedOutput/msime_host_api_tip.pdb" 'synthetic x64 TSF host symbols'
    Write-Fixture "$sharedOutput/MetasequoiaImeCrashWer.pdb" 'synthetic x64 WER symbols'
    $rootNotices = Join-Path $fixture 'THIRD_PARTY_NOTICES.txt'
    [IO.File]::WriteAllText($rootNotices, 'fixture sherpa-onnx ONNX Runtime')
    & (Join-Path $installer 'Prepare-PackageFiles.ps1') -RepoRoot $fixture -Tsf64ReleaseDirectory $sharedOutput
    $tsf64Staged = @(Get-ChildItem -LiteralPath (Join-Path $installer 'tsf_dll/64') -File | ForEach-Object Name | Sort-Object)
    if (($tsf64Staged -join ',') -ne (($sharedTipFiles | Sort-Object) -join ',')) {
        throw "tsf_dll/64 is not limited to the TIP, its host DLL and its dependencies: $($tsf64Staged -join ', ')"
    }
    foreach ($pattern in @('Microsoft.*', 'onnxruntime*', 'sherpa*')) {
        if (@(Get-ChildItem -LiteralPath (Join-Path $installer 'tsf_dll/64') -File -Filter $pattern).Count -ne 0) {
            throw "tsf_dll/64 carries Server-only files: $pattern"
        }
    }
    foreach ($name in $sharedTipFiles) {
        if (Test-Path (Join-Path $installer "server_exe/$name")) { throw "server_exe duplicates tsf_dll/64: $name" }
    }
    if (Test-Path (Join-Path $installer 'server_exe/msime_host_api.pdb')) { throw 'server_exe stages the host DLL PDB' }
    if (Test-Path (Join-Path $installer 'server_exe/MetasequoiaImeCrashWer.pdb')) { throw 'server_exe stages the WER helper PDB' }
    foreach ($name in $serverOnlyFiles) {
        if (-not (Test-Path (Join-Path $installer "server_exe/$name"))) { throw "server_exe lost a Server file: $name" }
    }
    # Server 输出里某个共用文件与 64 位 TIP 旁边的那份不同时，安装会用后者替换它，所以在暂存内容改动之前就拒绝。
    [IO.File]::WriteAllText((Join-Path $fixture "$sharedOutput/synthetic-runtime.dll"), 'different x64 dependency')
    $rejected = $false
    try { & (Join-Path $installer 'Prepare-PackageFiles.ps1') -RepoRoot $fixture } catch { $rejected = $_.Exception.Message -match 'synthetic-runtime\.dll' }
    if (-not $rejected) { throw 'Conflicting Server and TSF copies of a shared DLL were accepted' }
    if (-not (Test-Path (Join-Path $installer 'server_exe/Microsoft.UI.Xaml.dll'))) { throw 'Shared DLL conflict damaged previous staging' }
    foreach ($name in $sharedTipFiles + $serverOnlyFiles + @('msime_host_api.pdb', 'MetasequoiaImeCrashWer.pdb')) { Remove-Item -LiteralPath (Join-Path $fixture "$sharedOutput/$name") }
    [IO.File]::WriteAllText($rootNotices, 'fixture')
    # 32 位 TIP 旁边的每个 DLL 都必须在 64 位 TIP 旁边有对应的 x64 版本。
    $x64Dependency = Join-Path $fixture 'windows/build64-release/Release/synthetic-runtime.dll'
    Remove-Item -LiteralPath $x64Dependency
    $rejected = $false
    try { & (Join-Path $installer 'Prepare-PackageFiles.ps1') -RepoRoot $fixture } catch { $rejected = $_.Exception.Message -match 'synthetic-runtime\.dll' }
    if (-not $rejected) { throw 'Missing x64 TIP dependency was accepted' }
    [IO.File]::WriteAllText($x64Dependency, 'synthetic x64 dependency')
    & (Join-Path $installer 'Prepare-PackageFiles.ps1') -RepoRoot $fixture
    $database = Join-Path $installer 'app_data/previous-staging.txt'
    [IO.File]::WriteAllText($database, 'preserved user data')
    foreach ($arch in @('32', '64')) {
    $expected = if ($arch -eq '32') { 'synthetic x86 host' } else { 'synthetic x64 host' }
        $expectedTip = if ($arch -eq '32') { 'synthetic x86 TSF host' } else { 'synthetic x64 TSF host' }
        $packagedHost = Join-Path $installer "tsf_dll/$arch/msime_host_api.dll"
        $packagedTipHost = Join-Path $installer "tsf_dll/$arch/msime_host_api_tip.dll"
        $expectedDependency = if ($arch -eq '32') { 'synthetic x86 dependency' } else { 'synthetic x64 dependency' }
        if ([IO.File]::ReadAllText((Join-Path $installer "tsf_dll/$arch/synthetic-runtime.dll")) -ne $expectedDependency) {
            throw 'Full package lost matching runtime dependency'
        }
        if ([IO.File]::ReadAllText($packagedHost) -ne $expected) { throw 'TSF Host DLL architecture mapping mismatch' }
        if ([IO.File]::ReadAllText($packagedTipHost) -ne $expectedTip) { throw 'Static CRT TSF Host DLL architecture mapping mismatch' }
        $sourceHost = Join-Path $fixture "windows/build$arch-release/Release/msime_host_api.dll"
        Remove-Item -LiteralPath $sourceHost
        foreach ($lightMode in @($false, $true)) {
            $rejected = $false
            try { & (Join-Path $installer 'Prepare-PackageFiles.ps1') -RepoRoot $fixture -Light:$lightMode }
            catch { $rejected = $_.Exception.Message -match 'msime_host_api.dll' }
            if (-not $rejected) { throw 'Missing TSF Host DLL accepted' }
            if ([IO.File]::ReadAllText($database) -ne 'preserved user data' -or
                [IO.File]::ReadAllText($packagedHost) -ne $expected) { throw 'Missing Host DLL damaged previous staging' }
        }
        [IO.File]::WriteAllText($sourceHost, $expected)
        $sourceTipHost = Join-Path $fixture "windows/build$arch-release/Release/msime_host_api_tip.dll"
        Remove-Item -LiteralPath $sourceTipHost
        try {
            $rejected = $false
            try { & (Join-Path $installer 'Prepare-PackageFiles.ps1') -RepoRoot $fixture -Light:$false }
            catch { $rejected = $_.Exception.Message -match 'msime_host_api_tip.dll' }
            if (-not $rejected) { throw 'Missing static CRT TSF Host DLL accepted' }
        } finally { [IO.File]::WriteAllText($sourceTipHost, $expectedTip) }
    }
    $watchdog = Join-Path $fixture 'server/build-release/bin/Release/MetasequoiaImeWatchdog.exe'
    Remove-Item -LiteralPath $watchdog
    $rejected = $false
    try { & (Join-Path $installer 'Prepare-PackageFiles.ps1') -RepoRoot $fixture -Light } catch { $rejected = $_.Exception.Message -match 'Watchdog' }
    if (-not $rejected) { throw 'Missing watchdog was accepted' }
    if ([IO.File]::ReadAllText($database) -ne 'preserved user data') { throw 'Missing watchdog damaged previous staging' }
    [IO.File]::WriteAllText($watchdog, 'fixture')
    $desktop = Join-Path $fixture 'target/release/msime-desktop.exe'
    $nativeDesktop = Join-Path $fixture 'server/build-release/bin/Release/msime-client-settings.exe'
    Remove-Item -LiteralPath $nativeDesktop
    $rejected = $false
    try { & (Join-Path $installer 'Prepare-PackageFiles.ps1') -RepoRoot $fixture -Light } catch { $rejected = $_.Exception.Message -match 'WinUI' }
    if (-not $rejected) { throw 'Missing WinUI settings shell was accepted' }
    if ([IO.File]::ReadAllText($database) -ne 'preserved user data') { throw 'Missing shell damaged previous staging' }
    [IO.File]::WriteAllText($nativeDesktop, 'fixture')
    # 现代包缺原生面板宿主同样在动旧暂存之前拒绝。
    $nativePanels = Join-Path $fixture 'server/build-release/bin/Release/msime-client-panels.exe'
    Remove-Item -LiteralPath $nativePanels
    $rejected = $false
    try { & (Join-Path $installer 'Prepare-PackageFiles.ps1') -RepoRoot $fixture -Light } catch { $rejected = $_.Exception.Message -match 'msime-client-panels' }
    if (-not $rejected) { throw 'Missing native panel host was accepted' }
    if ([IO.File]::ReadAllText($database) -ne 'preserved user data') { throw 'Missing native panel host damaged previous staging' }
    [IO.File]::WriteAllText($nativePanels, 'fixture')
    # 声明目录给绝对路径时照用，不再接到 RepoRoot 后面（Invoke-LocalInstall.ps1 传的就是绝对路径）。
    & (Join-Path $installer 'Prepare-PackageFiles.ps1') -RepoRoot $fixture -TsfDirectory windows -ServerDirectory server -NoticesDirectory ([IO.Path]::GetFullPath($fixture)) -Light
    if ([IO.File]::ReadAllText($database) -ne 'preserved user data') { throw 'Light package replaced dictionary data' }
    if (-not (Test-Path (Join-Path $installer 'server_exe/msime-client-settings.exe'))) { throw 'Light package lost WinUI settings shell' }
    foreach ($retired in 'MSIME.exe', 'MSIME.pdb', 'WebView2Loader.dll') {
        if (Test-Path -LiteralPath (Join-Path $installer "server_exe/$retired")) {
            throw "暂存包保留了旧共享宿主：$retired"
        }
    }
    foreach ($arch in @('32', '64')) {
        $expected = if ($arch -eq '32') { 'synthetic x86 host' } else { 'synthetic x64 host' }
        if ([IO.File]::ReadAllText((Join-Path $installer "tsf_dll/$arch/msime_host_api.dll")) -ne $expected) {
            throw 'Light package lost matching TSF Host DLL'
        }
        $expectedTip = if ($arch -eq '32') { 'synthetic x86 TSF host' } else { 'synthetic x64 TSF host' }
        if ([IO.File]::ReadAllText((Join-Path $installer "tsf_dll/$arch/msime_host_api_tip.dll")) -ne $expectedTip) {
            throw 'Light package lost static CRT TSF Host DLL'
        }
        $expectedDependency = if ($arch -eq '32') { 'synthetic x86 dependency' } else { 'synthetic x64 dependency' }
        if ([IO.File]::ReadAllText((Join-Path $installer "tsf_dll/$arch/synthetic-runtime.dll")) -ne $expectedDependency) {
            throw 'Light package lost matching runtime dependency'
        }
    }
    if (-not (Test-Path (Join-Path $installer 'server_exe/msime-client-prepare.exe'))) { throw 'Light package lost preparation tool' }
    foreach ($testFile in @('windows-first-run.exe', 'nested/windows-server-launch.exe', 'nested/windows-server-launch.pdb')) {
        if (Test-Path (Join-Path $installer "server_exe/$testFile")) { throw 'Light package contains a Client test artifact' }
    }
    if (Test-Path (Join-Path $installer 'server_exe/resources')) { throw 'Light package unexpectedly carries dictionaries' }
    if (Test-Path (Join-Path $installer 'server_exe/rerank-model')) { throw 'Light package unexpectedly carries the keystroke rerank models' }
    Write-Fixture 'custom build/shell.exe' 'synthetic alternate shell'
    Write-Fixture 'server/build-release/bin/Release/msime-client-settings.exe' 'synthetic native shell'
    Write-Fixture 'server/build-release/bin/Release/msime-client-settings.pdb' 'synthetic native symbols'
    & (Join-Path $installer 'Prepare-PackageFiles.ps1') -RepoRoot $fixture -Light
    if ([IO.File]::ReadAllText((Join-Path $installer 'server_exe/msime-client-settings.exe')) -ne 'synthetic native shell') {
        throw 'Native WinUI output did not take precedence over old Cargo output'
    }
    Remove-Item -LiteralPath $desktop
    & (Join-Path $installer 'Prepare-PackageFiles.ps1') -RepoRoot $fixture -Light
    if ([IO.File]::ReadAllText((Join-Path $installer 'server_exe/msime-client-settings.pdb')) -ne 'synthetic native symbols') {
        throw 'Native WinUI shell symbols were not packaged'
    }
    $rejected = $false
    try { & (Join-Path $installer 'Prepare-PackageFiles.ps1') -RepoRoot $fixture -Light -DesktopExecutable 'target/release/msime-desktop.exe' }
    catch { $rejected = $_.Exception.Message -match 'WinUI' }
    if (-not $rejected) { throw 'Missing explicit shell silently fell back to native output' }
    [IO.File]::WriteAllText($desktop, 'fixture')
    foreach ($shellPath in @('custom build/shell.exe', (Join-Path $fixture 'custom build/shell.exe'))) {
        & (Join-Path $installer 'Prepare-PackageFiles.ps1') -RepoRoot $fixture -Light -DesktopExecutable $shellPath
        if ([IO.File]::ReadAllText((Join-Path $installer 'server_exe/msime-client-settings.exe')) -ne 'synthetic alternate shell') {
            throw 'Explicit settings shell path was not packaged'
        }
        if ([IO.File]::ReadAllText($database) -ne 'preserved user data') { throw 'Shell override replaced dictionary data' }
        if (Test-Path (Join-Path $installer 'server_exe/msime-client-settings.pdb')) {
            throw 'Explicit shell inherited unrelated native symbols'
        }
    }
    Assert-NoOnDemandModels 'Light package'
    $factory = Join-Path $installer 'config.default.toml'
    $originalFactory = [IO.File]::ReadAllText($factory)
    foreach ($invalid in @(
        ('schema = "invalid"' + "`n" + 'theme_mode = "system"'),
        ('schema = "quanpin"' + "`n" + 'theme_mode = "invalid"'),
        ('schema = "quanpin"' + "`n" + 'theme_mode = "system"' + "`n" + 'diagnostic_log = true')
    )) {
        [IO.File]::WriteAllText($factory, $invalid)
        $rejected = $false
        try { & (Join-Path $installer 'Prepare-PackageFiles.ps1') -RepoRoot $fixture } catch { $rejected = $true }
        if (-not $rejected) { throw 'Invalid factory configuration was accepted' }
        if (-not (Test-Path $database) -or [IO.File]::ReadAllText($database) -ne 'preserved user data') { throw 'Invalid factory configuration damaged previous staging' }
    }
    [IO.File]::WriteAllText($factory, $originalFactory)
    foreach ($mapping in @(@('32', 'x86'), @('64', 'x64'))) {
        $native = Join-Path $fixture "target/windows-full/$($mapping[1])/bin"
        New-Item -ItemType Directory -Force $native | Out-Null
        foreach ($name in @('MetasequoiaImeTsf.dll', 'MetasequoiaImeTsf.pdb', 'MetasequoiaImeCrashWer.dll', 'MetasequoiaImeCrashWer.pdb', 'msime_host_api_tip.dll')) {
            Copy-Item (Join-Path $fixture "windows/build$($mapping[0])-release/Release/$name") $native
        }
        [IO.File]::WriteAllText((Join-Path $native 'msime_host_api.dll'), "native $($mapping[1]) host")
    }
    & (Join-Path $installer 'Prepare-PackageFiles.ps1') -RepoRoot $fixture -Light -ServerReleaseDirectory 'server/build-release/bin/Release'
    foreach ($mapping in @(@('32', 'x86'), @('64', 'x64'))) {
        if ([IO.File]::ReadAllText((Join-Path $installer "tsf_dll/$($mapping[0])/msime_host_api.dll")) -ne "native $($mapping[1]) host") {
            throw 'Native build directory default was not selected'
        }
        $expectedTip = if ($mapping[1] -eq 'x86') { 'synthetic x86 TSF host' } else { 'synthetic x64 TSF host' }
        if ([IO.File]::ReadAllText((Join-Path $installer "tsf_dll/$($mapping[0])/msime_host_api_tip.dll")) -ne $expectedTip) {
            throw 'Native build directory default lost the static CRT TSF host'
        }
    }
    & (Join-Path $installer 'Prepare-PackageFiles.ps1') -RepoRoot $fixture -Light `
        -ServerReleaseDirectory 'server/build-release/bin/Release' `
        -Tsf32ReleaseDirectory 'windows/build32-release/Release' -Tsf64ReleaseDirectory 'windows/build64-release/Release'
    foreach ($mapping in @(@('32', 'x86'), @('64', 'x64'))) {
        if ([IO.File]::ReadAllText((Join-Path $installer "tsf_dll/$($mapping[0])/msime_host_api.dll")) -ne "synthetic $($mapping[1]) host") {
            throw 'Explicit TSF directory override was ignored'
        }
    }
    Write-Fixture 'target/windows-notices/THIRD_PARTY_NOTICES.txt' 'synthetic collected notices'
    & (Join-Path $installer 'Prepare-PackageFiles.ps1') -RepoRoot $fixture -Light -ServerReleaseDirectory 'server/build-release/bin/Release'
    if ([IO.File]::ReadAllText((Join-Path $installer 'THIRD_PARTY_NOTICES.txt')) -ne 'synthetic collected notices') {
        throw 'Collected notice default not selected'
    }
    & (Join-Path $installer 'Prepare-PackageFiles.ps1') -RepoRoot $fixture -Light -ServerReleaseDirectory 'server/build-release/bin/Release' -NoticesDirectory .
    if ([IO.File]::ReadAllText((Join-Path $installer 'THIRD_PARTY_NOTICES.txt')) -ne 'fixture') {
        throw 'Explicit notice directory override ignored'
    }
    # The on-device speech runtime rides beside the Server: all three libraries, or none.
    $voiceRuntimeLibraries = @('sherpa-onnx-c-api.dll', 'onnxruntime.dll', 'onnxruntime_providers_shared.dll')
    $serverOutput = 'server/build-release/bin/Release'
    & (Join-Path $installer 'Prepare-PackageFiles.ps1') -RepoRoot $fixture -Light -ServerReleaseDirectory $serverOutput
    foreach ($library in $voiceRuntimeLibraries) {
        if (Test-Path (Join-Path $installer "server_exe/$library")) { throw "Packaged a voice runtime that was never built: $library" }
    }
    foreach ($library in $voiceRuntimeLibraries) {
        Write-Fixture "target/voice-runtime/windows-x64/$library" "fetched $library"
    }
    Write-Fixture 'target/voice-runtime/windows-x64/.archive/runtime.tar.bz2' 'synthetic cached archive'
    # The runtime's licenses must be in the notices it ships with: the collection above predates them and is refused, leaving the previous staging alone.
    $rejected = $false
    try { & (Join-Path $installer 'Prepare-PackageFiles.ps1') -RepoRoot $fixture -Light -ServerReleaseDirectory $serverOutput }
    catch { $rejected = $_.Exception.Message -match 'sherpa-onnx, ONNX Runtime' }
    if (-not $rejected) { throw 'Voice runtime packaged without its license notices' }
    if (Test-Path (Join-Path $installer 'server_exe/sherpa-onnx-c-api.dll')) { throw 'Refused notices still staged the voice runtime' }
    if ([IO.File]::ReadAllText((Join-Path $installer 'THIRD_PARTY_NOTICES.txt')) -ne 'synthetic collected notices') {
        throw 'Refused notices replaced the staged notices'
    }
    Write-Fixture 'target/windows-notices/THIRD_PARTY_NOTICES.txt' 'synthetic ONNX Runtime notice only'
    $rejected = $false
    try { & (Join-Path $installer 'Prepare-PackageFiles.ps1') -RepoRoot $fixture -Light -ServerReleaseDirectory $serverOutput }
    catch { $rejected = $_.Exception.Message -match 'sherpa-onnx' -and $_.Exception.Message -notmatch 'ONNX Runtime）' }
    if (-not $rejected) { throw 'Voice runtime packaged without the sherpa-onnx license' }
    $voiceNotices = "synthetic collected notices`n===== sherpa-onnx 1.13.8 (sherpa-onnx-c-api.dll), Apache License 2.0 =====`n===== ONNX Runtime (onnxruntime.dll, onnxruntime_providers_shared.dll), MIT License ====="
    Write-Fixture 'target/windows-notices/THIRD_PARTY_NOTICES.txt' $voiceNotices
    & (Join-Path $installer 'Prepare-PackageFiles.ps1') -RepoRoot $fixture -Light -ServerReleaseDirectory $serverOutput
    if ([IO.File]::ReadAllText((Join-Path $installer 'THIRD_PARTY_NOTICES.txt')) -ne $voiceNotices) {
        throw 'Voice runtime notices not staged'
    }
    foreach ($library in $voiceRuntimeLibraries) {
        if ([IO.File]::ReadAllText((Join-Path $installer "server_exe/$library")) -ne "fetched $library") {
            throw "Fetched voice runtime not packaged beside the Server: $library"
        }
    }
    if (Test-Path (Join-Path $installer 'server_exe/.archive')) { throw 'Packaged the voice runtime download cache' }
    foreach ($library in $voiceRuntimeLibraries) {
        Write-Fixture "custom runtime/$library" "custom $library"
    }
    & (Join-Path $installer 'Prepare-PackageFiles.ps1') -RepoRoot $fixture -Light -ServerReleaseDirectory $serverOutput `
        -VoiceRuntimeDirectory (Join-Path $fixture 'custom runtime')
    foreach ($library in $voiceRuntimeLibraries) {
        if ([IO.File]::ReadAllText((Join-Path $installer "server_exe/$library")) -ne "custom $library") {
            throw "Explicit voice runtime directory ignored: $library"
        }
    }
    # Build-Client.ps1 stages the runtime into the Server output, which then wins over the fetch directory.
    foreach ($library in $voiceRuntimeLibraries) {
        Write-Fixture "$serverOutput/$library" "built $library"
    }
    & (Join-Path $installer 'Prepare-PackageFiles.ps1') -RepoRoot $fixture -Light -ServerReleaseDirectory $serverOutput
    foreach ($library in $voiceRuntimeLibraries) {
        if ([IO.File]::ReadAllText((Join-Path $installer "server_exe/$library")) -ne "built $library") {
            throw "Server output voice runtime not packaged: $library"
        }
    }
    foreach ($partial in @($serverOutput, 'target/voice-runtime/windows-x64')) {
        if ($partial -eq 'target/voice-runtime/windows-x64') {
            # What the first pass left of the Server output copy, so the fetch directory is consulted.
            Remove-Item -LiteralPath (Join-Path $fixture "$serverOutput/sherpa-onnx-c-api.dll"), (Join-Path $fixture "$serverOutput/onnxruntime_providers_shared.dll")
        }
        Remove-Item -LiteralPath (Join-Path $fixture "$partial/onnxruntime.dll")
        $before = [IO.File]::ReadAllText((Join-Path $installer 'server_exe/sherpa-onnx-c-api.dll'))
        $rejected = $false
        try { & (Join-Path $installer 'Prepare-PackageFiles.ps1') -RepoRoot $fixture -Light -ServerReleaseDirectory $serverOutput }
        catch { $rejected = $_.Exception.Message -match 'onnxruntime\.dll' -and $_.Exception.Message -notmatch 'sherpa-onnx-c-api' }
        if (-not $rejected) { throw "Partial voice runtime accepted: $partial" }
        if ([IO.File]::ReadAllText((Join-Path $installer 'server_exe/sherpa-onnx-c-api.dll')) -ne $before -or
            [IO.File]::ReadAllText($database) -ne 'preserved user data') {
            throw 'Partial voice runtime damaged previous staging'
        }
    }
    # 版本：五笔版按自己的资源锁只带它的词库、不带语言词库，host DLL 用版本表里的名字，Server 目录里放版本声明；再打一次 full，声明换成 full 的。
    foreach ($partial in @($serverOutput, 'target/voice-runtime/windows-x64')) {
        foreach ($library in $voiceRuntimeLibraries) {
            Remove-Item -LiteralPath (Join-Path $fixture "$partial/$library") -ErrorAction SilentlyContinue
        }
    }
    Write-Fixture 'windows/build32-release/Release/msime_host_api_wubi.dll' 'synthetic x86 wubi host'
    Write-Fixture 'windows/build64-release/Release/msime_host_api_wubi.dll' 'synthetic x64 wubi host'
    Write-Fixture 'windows/build32-release/Release/msime_host_api_wubi_tip.dll' 'synthetic x86 wubi TSF host'
    Write-Fixture 'windows/build64-release/Release/msime_host_api_wubi_tip.dll' 'synthetic x64 wubi TSF host'
    $wubiArtifacts = @($artifacts | Where-Object { $_.name -in @('msime-pinyin.db', 'msime-wubi.db', 'msime-english.db', 'msime-scowl_Copyright.txt', 'msime-others.db', 'msime-dictionary-manifest.json') })
    Write-Fixture 'resources/editions/wubi.lock.json' (@{
        source_commit = ('a' * 40); artifacts = $wubiArtifacts
    } | ConvertTo-Json -Depth 5)
    & (Join-Path $installer 'Prepare-PackageFiles.ps1') -RepoRoot $fixture -Edition wubi
    $declared = Get-Content -LiteralPath (Join-Path $installer 'server_exe/edition.json') -Raw -Encoding UTF8 | ConvertFrom-Json
    if ($declared.edition -ne 'wubi') { throw 'Edition package declaration missing or wrong' }
    $staged = @(Get-ChildItem -LiteralPath (Join-Path $installer 'server_exe/resources') -File | ForEach-Object Name | Sort-Object)
    if (($staged -join ',') -ne ((@($wubiArtifacts | ForEach-Object { $_.name }) | Sort-Object) -join ',')) {
        throw "Edition resources do not follow its lock: $($staged -join ', ')"
    }
    if (Test-Path (Join-Path $installer 'server_exe/language-dictionaries')) { throw 'Edition without Zhuyin packaged the Zhuyin dictionary' }
    foreach ($arch in @('32', '64')) {
        if (-not (Test-Path (Join-Path $installer "tsf_dll/$arch/msime_host_api_wubi.dll")) -or
            (Test-Path (Join-Path $installer "tsf_dll/$arch/msime_host_api.dll")) -or
            -not (Test-Path (Join-Path $installer "tsf_dll/$arch/msime_host_api_wubi_tip.dll"))) {
            throw "Edition host DLL not packaged under its own name ($arch)"
        }
    }
    if (-not (Test-Path (Join-Path $installer 'tsf_dll/arm64/msime_host_api_wubi_arm64.dll')) -or
        (Test-Path (Join-Path $installer 'tsf_dll/arm64/msime_host_api_arm64.dll')) -or
        [IO.File]::ReadAllText((Join-Path $installer 'tsf_dll/arm64/MetasequoiaImeTsf.dll')) -ne 'synthetic wubi Arm64X TIP') {
        throw 'Edition Arm64X TIP or ARM64 host not packaged from the edition build'
    }
    # 五笔版提供中文方案，非英文离线释义照常装；手写模型和落定重排模型和其他版本一样不进安装包。
    if (-not (Test-Path (Join-Path $installer 'server_exe/offline-glosses/zh-fr.db'))) { throw 'Chinese edition lost server_exe/offline-glosses/zh-fr.db' }
    Assert-NoOnDemandModels 'Chinese edition package'
    # 五笔版不带键盘神经模型（版本表 features.neural_keyboard 为 false），逐键重排模型不装。
    if ((Test-Path (Join-Path $installer 'server_exe/rerank-model')) -or (Test-Path (Join-Path $installer 'server_exe/rerank-model-small'))) { throw 'Edition without the keyboard model packaged the keystroke rerank models' }
    # 越南文版没有中文方案（版本表 features.offline_glosses 为 false）：非英文离线释义不装，即使构建目录里有它们。
    Write-Fixture 'windows/build32-release/Release/msime_host_api_vietnamese.dll' 'synthetic x86 vietnamese host'
    Write-Fixture 'windows/build64-release/Release/msime_host_api_vietnamese.dll' 'synthetic x64 vietnamese host'
    Write-Fixture 'windows/build32-release/Release/msime_host_api_vietnamese_tip.dll' 'synthetic x86 vietnamese TSF host'
    Write-Fixture 'windows/build64-release/Release/msime_host_api_vietnamese_tip.dll' 'synthetic x64 vietnamese TSF host'
    $vietnameseArtifacts = @($artifacts | Where-Object { $_.name -in @('msime-english.db', 'msime-scowl_Copyright.txt', 'msime-others.db', 'msime-dictionary-manifest.json') })
    Write-Fixture 'resources/editions/vietnamese.lock.json' (@{
        source_commit = ('a' * 40); artifacts = $vietnameseArtifacts
    } | ConvertTo-Json -Depth 5)
    & (Join-Path $installer 'Prepare-PackageFiles.ps1') -RepoRoot $fixture -Edition vietnamese
    foreach ($arch in @('32', '64')) {
        if (-not (Test-Path (Join-Path $installer "tsf_dll/$arch/msime_host_api_vietnamese_tip.dll"))) {
            throw "Vietnamese edition missing static CRT TSF host ($arch)"
        }
    }
    foreach ($absent in @('server_exe/handwriting', 'server_exe/offline-glosses', 'server_exe/language-dictionaries', 'server_exe/character-glosses', 'server_exe/word-glosses')) {
        if (Test-Path (Join-Path $installer $absent)) { throw "Edition without a Chinese scheme packaged $absent" }
    }
    # 读音表不分版本：英文候选和各种语言的释义在每个版本里都可能出现。
    if (-not (Test-Path (Join-Path $installer 'server_exe/pronunciations/en-phonetic.db'))) { throw 'Edition without a Chinese scheme lost server_exe/pronunciations' }
    if (-not (Test-Path (Join-Path $installer 'server_exe/target-pronunciations/fr-phonetic.db'))) { throw 'Edition without a Chinese scheme lost server_exe/target-pronunciations' }
    # 背单词的内置词书同样不分版本。
    if (-not (Test-Path (Join-Path $installer 'server_exe/wordbooks/cet4.json'))) { throw 'Edition without a Chinese scheme lost server_exe/wordbooks' }
    # MSIME_REQUIRE_WORDBOOKS=1 时锁文件列出的每一本都要装入：夹具只有 cet4，锁里再列一本 gre 就必须失败，只列 cet4 时照常打包。
    Write-Fixture 'resources/wordbook.lock.json' (@{ books = @(@{ id = 'cet4' }, @{ id = 'gre' }) } | ConvertTo-Json -Depth 5)
    $env:MSIME_REQUIRE_WORDBOOKS = '1'
    try {
        $rejected = $false
        try { & (Join-Path $installer 'Prepare-PackageFiles.ps1') -RepoRoot $fixture -ServerReleaseDirectory $serverOutput }
        catch { $rejected = $_.Exception.Message -match '词书 gre 没有' }
        if (-not $rejected) { throw 'MSIME_REQUIRE_WORDBOOKS accepted a package missing a locked wordbook' }
        Write-Fixture 'resources/wordbook.lock.json' (@{ books = @(@{ id = 'cet4' }) } | ConvertTo-Json -Depth 5)
        & (Join-Path $installer 'Prepare-PackageFiles.ps1') -RepoRoot $fixture -ServerReleaseDirectory $serverOutput
        if (-not (Test-Path (Join-Path $installer 'server_exe/wordbooks/wordbooks-NOTICE.txt'))) { throw 'MSIME_REQUIRE_WORDBOOKS package lost the wordbook notice' }
    } finally {
        Remove-Item Env:MSIME_REQUIRE_WORDBOOKS -ErrorAction SilentlyContinue
    }
    $rejected = $false
    try { & (Join-Path $installer 'Prepare-PackageFiles.ps1') -RepoRoot $fixture -Edition klingon }
    catch { $rejected = $_.Exception.Message -match 'klingon' }
    if (-not $rejected) { throw 'Unknown edition accepted' }
    & (Join-Path $installer 'Prepare-PackageFiles.ps1') -RepoRoot $fixture -ServerReleaseDirectory $serverOutput
    $declared = Get-Content -LiteralPath (Join-Path $installer 'server_exe/edition.json') -Raw -Encoding UTF8 | ConvertFrom-Json
    if ($declared.edition -ne 'full') { throw 'Full package declaration missing or wrong' }
    # 原生 ARM64 的 Server 一侧：Build-Client.ps1 -Arm64Dependencies 的 arm64/server-bin 不存在时不暂存 server_exe_arm64（安装器在 Windows on Arm 上照旧装 x64 的），MSIME_REQUIRE_ARM64_SERVER=1 时拒绝。
    if (Test-Path (Join-Path $installer 'server_exe_arm64')) { throw 'Staged an ARM64 Server side that was never built' }
    $env:MSIME_REQUIRE_ARM64_SERVER = '1'
    try {
        $rejected = $false
        try { & (Join-Path $installer 'Prepare-PackageFiles.ps1') -RepoRoot $fixture -ServerReleaseDirectory $serverOutput }
        catch { $rejected = $_.Exception.Message -match 'ARM64 的 Server' }
        if (-not $rejected) { throw 'MSIME_REQUIRE_ARM64_SERVER accepted a package without the ARM64 Server side' }
    } finally {
        Remove-Item Env:MSIME_REQUIRE_ARM64_SERVER -ErrorAction SilentlyContinue
    }
    $arm64Server = 'target/windows-full/arm64/server-bin'
    foreach ($name in @('MetasequoiaImeServer', 'MetasequoiaImeWatchdog', 'msime-client-prepare', 'msime-mcp', 'msime-client-settings', 'MSIME', 'msime-client-panels', 'windows-server-smoke')) {
        Write-Fixture "$arm64Server/$name.exe" "synthetic ARM64 $name"
        Write-Fixture "$arm64Server/$name.pdb" "synthetic ARM64 $name symbols"
    }
    foreach ($name in @('msime_host_api.dll', 'msime_host_api.pdb', 'libcurl.dll', 'RestartAgent.exe', 'Microsoft.UI.Xaml/Assets/NoiseAsset_256x256_PNG.png', 'msime-client-settings.pri') + $voiceRuntimeLibraries) {
        Write-Fixture "$arm64Server/$name" "synthetic ARM64 $name"
    }
    $beforeArm64 = Get-StagingSnapshot $installer
    Remove-Item -LiteralPath (Join-Path $fixture "$arm64Server/msime-client-panels.pdb")
    $rejected = $false
    try { & (Join-Path $installer 'Prepare-PackageFiles.ps1') -RepoRoot $fixture -ServerReleaseDirectory $serverOutput }
    catch { $rejected = $_.Exception.Message -match 'ARM64 Server 输出缺少同名 PDB' }
    if (-not $rejected) { throw 'ARM64 Server program without its PDB accepted' }
    if ((Get-StagingSnapshot $installer) -cne $beforeArm64) { throw 'ARM64 PDB preflight damaged staging' }
    Write-Fixture "$arm64Server/msime-client-panels.pdb" 'synthetic ARM64 msime-client-panels symbols'
    Remove-Item -LiteralPath (Join-Path $fixture "$arm64Server/onnxruntime.dll")
    $rejected = $false
    try { & (Join-Path $installer 'Prepare-PackageFiles.ps1') -RepoRoot $fixture -ServerReleaseDirectory $serverOutput }
    catch { $rejected = $_.Exception.Message -match 'onnxruntime\.dll' }
    if (-not $rejected) { throw 'ARM64 Server side without its voice runtime accepted' }
    if ((Get-StagingSnapshot $installer) -cne $beforeArm64) { throw 'ARM64 voice runtime preflight damaged staging' }
    Write-Fixture "$arm64Server/onnxruntime.dll" 'synthetic ARM64 onnxruntime.dll'
    & (Join-Path $installer 'Prepare-PackageFiles.ps1') -RepoRoot $fixture -ServerReleaseDirectory $serverOutput
    $stagedArm64 = @(Get-ChildItem -LiteralPath (Join-Path $installer 'server_exe_arm64') -Recurse -File | ForEach-Object { $_.FullName.Substring((Join-Path $installer 'server_exe_arm64').Length + 1) -replace '\\', '/' } | Sort-Object)
    $expectedArm64 = @(
        foreach ($name in @('MetasequoiaImeServer', 'MetasequoiaImeWatchdog', 'msime-client-prepare', 'msime-mcp', 'msime-client-settings', 'msime-client-panels')) { "$name.exe"; "$name.pdb" }
        'msime_host_api.dll', 'libcurl.dll', 'RestartAgent.exe', 'Microsoft.UI.Xaml/Assets/NoiseAsset_256x256_PNG.png', 'msime-client-settings.pri'
        $voiceRuntimeLibraries
    ) | Sort-Object
    if (($stagedArm64 -join ',') -cne ($expectedArm64 -join ',')) {
        throw "server_exe_arm64 is not the ARM64 programs without tests and host symbols:`n$($stagedArm64 -join ', ')"
    }
    # 资源、数据和版本声明只在 server_exe 里，ARM64 那一份不重复带。
    if (-not (Test-Path (Join-Path $installer 'server_exe/edition.json')) -or (Test-Path (Join-Path $installer 'server_exe_arm64/edition.json')) -or
        [IO.File]::ReadAllText((Join-Path $installer 'server_exe/MetasequoiaImeServer.exe')) -eq 'synthetic ARM64 MetasequoiaImeServer') {
        throw 'ARM64 staging mixed into server_exe'
    }
    # 构建输出不在了时，下一次暂存不留旧的 ARM64 那一份。
    Rename-Item -LiteralPath (Join-Path $fixture $arm64Server) -NewName 'server-bin.moved'
    try {
        & (Join-Path $installer 'Prepare-PackageFiles.ps1') -RepoRoot $fixture -ServerReleaseDirectory $serverOutput
        if (Test-Path (Join-Path $installer 'server_exe_arm64')) { throw 'A stale ARM64 Server side survived restaging without one' }
        $rejected = $false
        try { & (Join-Path $installer 'Prepare-PackageFiles.ps1') -RepoRoot $fixture -ServerReleaseDirectory $serverOutput -ServerArm64ReleaseDirectory $arm64Server }
        catch { $rejected = $_.Exception.Message -match 'ARM64 的 Server' }
        if (-not $rejected) { throw 'An explicit missing ARM64 Server directory was accepted' }
    } finally {
        Rename-Item -LiteralPath (Join-Path $fixture 'target/windows-full/arm64/server-bin.moved') -NewName 'server-bin'
    }
    # Win7 的两个包使用自己的原生入口与运行库，不能要求 WinUI、Arm64 或 PDB，也不能覆盖普通暂存。
    $modernServer = [IO.File]::ReadAllBytes((Join-Path $installer 'server_exe/msime-client-settings.exe'))
    foreach ($arch in @('x64', 'x86')) {
        $runtime = "target/windows7-full/$arch/runtime"
        foreach ($name in @('MetasequoiaImeServer.exe', 'MetasequoiaImeWatchdog.exe', 'msime-client-prepare.exe',
                'msime-mcp.exe', 'msime-client-settings-win7.exe', 'msime-client-panels-win7.exe', 'MetasequoiaImeTsf.dll',
                'MetasequoiaImeCrashWer.dll',
                'msime_host_api.dll', 'synthetic-runtime.dll', 'sherpa-onnx-c-api.dll', 'onnxruntime.dll', 'onnxruntime_providers_shared.dll',
                'windows7-product.json', 'windows7-imports.txt', 'windows7-runtime-closure.json', 'files.txt', 'windows7-websocket-runtime.exe')) {
            Write-Fixture "$runtime/$name" "synthetic $arch $name"
        }
    }
    # 闭包工具已有独立 PE 与实机装载测试；这里用窄夹具核对打包器传参和产物归属。
    Write-Fixture 'Copy-Windows7RuntimeClosure.ps1' @'
param($ProgramDirectory,$EntryPoints,$DependencyDirectories,$Destination,$Architecture)
if ($EntryPoints.Count -ne 2 -or $EntryPoints[0] -cne 'MetasequoiaImeTsf.dll' -or $EntryPoints[1] -cne 'MetasequoiaImeCrashWer.dll' -or
    $DependencyDirectories.Count -ne 1 -or $DependencyDirectories[0] -cne $ProgramDirectory -or
    -not $ProgramDirectory.EndsWith((Join-Path $Architecture 'runtime'))) { throw 'Wrong Win7 TIP closure arguments' }
New-Item -ItemType Directory -Path $Destination -Force | Out-Null
foreach($name in @('MetasequoiaImeTsf.dll','MetasequoiaImeCrashWer.dll','msime_host_api.dll','synthetic-runtime.dll')) {
    Copy-Item -LiteralPath (Join-Path $ProgramDirectory $name) -Destination $Destination
}
'@
    Write-Fixture 'target/windows-notices/THIRD_PARTY_NOTICES.txt' $voiceNotices
    $rejected = $false
    try { & (Join-Path $installer 'Prepare-PackageFiles.ps1') -RepoRoot $fixture -Windows7Architecture x64 }
    catch { $rejected = $_.Exception.Message -match 'HarfBuzz' }
    if (-not $rejected) { throw 'Win7 package accepted notices missing HarfBuzz' }
    Write-Fixture 'target/windows-notices/THIRD_PARTY_NOTICES.txt' ($voiceNotices + "`nHarfBuzz synthetic license")
    foreach ($arch in @('x64', 'x86')) {
        if ($arch -eq 'x86') { Remove-Item -LiteralPath (Join-Path $fixture 'target/windows7-full/x64') -Recurse -Force }
        & (Join-Path $installer 'Prepare-PackageFiles.ps1') -RepoRoot $fixture -Windows7Architecture $arch
        $package = Join-Path $fixture "target/windows7-package/full/$arch"
        foreach ($name in @('msime-client-settings-win7.exe','msime-client-panels-win7.exe','msime_host_api.dll')) {
            if ([IO.File]::ReadAllText((Join-Path $package "server_exe/$name")) -cne "synthetic $arch $name") { throw "Win7 wrong architecture or entry: $arch $name" }
        }
        foreach ($name in @('msime-client-settings.exe','MSIME.exe','msime-client-panels.exe','MetasequoiaImeTsf.dll','MetasequoiaImeCrashWer.dll','windows7-websocket-runtime.exe','files.txt','windows7-imports.txt','windows7-runtime-closure.json')) {
            if (Test-Path (Join-Path $package "server_exe/$name")) { throw "Win7 packaged extraneous file: $name" }
        }
        foreach ($tip in @('32') + @($(if ($arch -eq 'x64') { '64' }))) {
            $files = @(Get-ChildItem (Join-Path $package "tsf_dll/$tip") -File | ForEach-Object Name | Sort-Object)
            if (($files -join ',') -cne 'MetasequoiaImeCrashWer.dll,MetasequoiaImeTsf.dll,msime_host_api.dll,synthetic-runtime.dll') { throw "Win7 TIP includes unrelated dependencies: $tip" }
            $helperArch = if ($tip -eq '32') { 'x86' } else { 'x64' }
            $helper = Join-Path $fixture "target/windows7-full/$helperArch/runtime/MetasequoiaImeCrashWer.dll"
            $before = Get-StagingSnapshot $package
            Move-Item -LiteralPath $helper -Destination "$helper.moved"
            try {
                $rejected = $false
                try { & (Join-Path $installer 'Prepare-PackageFiles.ps1') -RepoRoot $fixture -Windows7Architecture $arch }
                catch { $rejected = $_.Exception.Message -like '*WER helper*' }
                if (-not $rejected) { throw "Win7 accepted missing $helperArch WER helper" }
                if ((Get-StagingSnapshot $package) -cne $before) { throw 'Win7 helper preflight damaged staging' }
            } finally { Move-Item -LiteralPath "$helper.moved" -Destination $helper }
        }
        if ((Test-Path (Join-Path $package 'tsf_dll/arm64')) -or ($arch -eq 'x86' -and (Test-Path (Join-Path $package 'tsf_dll/64')))) { throw 'Win7 includes unsupported TIP architecture' }
        if ([Convert]::ToBase64String([IO.File]::ReadAllBytes((Join-Path $installer 'server_exe/msime-client-settings.exe'))) -cne [Convert]::ToBase64String($modernServer)) { throw 'Win7 staging overwrote modern product' }
    }
    Write-Host 'Full/light package contracts, provenance, exclusions and failure staging and the per-edition packages passed'
} finally {
    if (Test-Path $fixture) { Remove-Item $fixture -Recurse -Force }
}
