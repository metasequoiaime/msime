# Agent Note: 本地翻译模型接受上游重传的同名 GGUF

Status: implemented

## Problem

#11909：国内连不上 Hugging Face，报告者从镜像站下了 `plamo-3-translate-0.8b-Q4_K_M.gguf`（资源管理器显示 559,695 KB）导入，窗口只显示「操作失败，请重试」。

锁文件把模型钉在上游提交 `dbeb0856…`，长度 573,123,200 字节。上游此后为改聊天模板又传了三次同名 GGUF（模板写在文件头的元数据里），当前 main（`7de4409f…`，文件自 `e10c327b…` 起未变）是 573,126,848 字节、SHA-256 `70891ec7…`，镜像站给的就是这一版。导入按长度在所选文件里找锁文件钉住的那一个（`LocalFileFetcher::matching_sources`），长度不同就报 `local_model_import_missing`；Windows 窗口只认出 `checksum`、`cancelled` 和偏好冲突，其余一律显示「操作失败，请重试」。

两版文件末尾 570,000,000 字节（全部张量数据所在的部分）的 SHA-256 相同，差别只在文件头。我们的提示词是手写的 PFML3，不用 GGUF 里的聊天模板（`crates/local-translation/src/prompt.rs`），所以两版的翻译行为相同。

## Decision

`resources/local-translation-model.lock.json` 加 `accepted_revisions`：同一文件在上游其他完整提交里的字节，每一版都有自己的提交地址、长度和 SHA-256。顶层那一版照旧是下载用的版本、下载大小和导入提示的依据。`local_translation::accepted_sets` 读出全部版本，要求每一版都是同名的文件；`ResourcePack::accepted_sets` 只对本地翻译模型返回多版，其余资源包仍只有锁文件那一版。

- 导入（`import_source`）按版本顺序找所选文件：长度对不上一版就看下一版，找到后用那一版的文件清单和 `msime-model.json` 走原来的暂存、校验和发布；都对不上时报第一版缺哪个文件；长度对上而摘要不对时直接报错，不再试别的版本。
- 已安装判断（`manifest_matches` 经 `matching_set_in`）接受记录的字节等于任何一版；冷加载校验（`verified_model`）和 `verify_installed` 按装的那一版逐字节校验。
- 现在接受的另一版只有上游当前的 `7de4409f…`。之后上游再重传时，核对张量数据不变再把新版加进来。
- Windows 本地翻译窗口把 `import_missing` 显示为「所选文件不是 PLaMo 0.8B Q4_K_M 模型」，把下载时的网络或 HTTP 错误显示为「连不上下载地址，可从文件导入」。

## Alternatives considered

- **把下载用的版本整个换成上游最新版**：只改一行锁文件，镜像和官方都给同一个文件。但已经下载安装了旧版的用户会被判成过期、翻译停用，要重下 573 MB；上游再改模板时又会重演。
- **只按张量数据的摘要校验，不管文件头**：上游怎么改模板都不用改锁文件。但要在 Rust 里解析 GGUF 头、把元数据排除在校验之外，元数据里的分词器和超参数同样影响推理，放开它等于接受未审计的字节。
- **加 hf-mirror.com 之类的下载镜像**：解决「下载不了」。但现有镜像机制是在原地址前加前缀（`dl.msime.app/gh/` 只放行 GitHub 资产），HF 镜像要换主机名，属于新的信任边界，不在这次缺陷修复里做。

## Consequences

- **收益**：从镜像站或 Hugging Face 当前页面手动下载的文件可以直接导入；已安装旧版的用户不受影响。
- **代价**：锁文件多一种格式要维护；上游以后再重传、或用户下到中间那两版（`e11a613b…`、`0c4af2b0…`）时仍会导入失败，要再补一版。国内用户点「下载模型」仍然连不上，只能从文件导入。
- **验证**：`resource_packs::local_translation` 的单测覆盖锁文件接受当前上游版本、导入时按所选文件选中后一版并据此判断已安装、长度对不上任何一版时报第一版的文件名、长度对上但内容不对时报摘要错误；`every_url_is_immutable` 要求每一版都钉在完整提交上。张量数据一致是用 HTTP Range 取两版末尾 570,000,000 字节算 SHA-256 核对的；没有用报告者的文件在 Windows 上实际导入。

## Existing notes

- [桌面离线翻译改用 PLaMo 小模型](../feature/2026-11-06-plamo-embedded-translation.md)：部分取代其中「只接受锁文件那一版」的部分；模型选型、提示协议、冷加载校验和许可仍成立。
