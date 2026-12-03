//! 按需下载的资源包：macOS 和 Android 发布包不再内置的日文词典、粤拼/注音/笔画词库，桌面发布包不再内置的手写模型和桌面落定重排模型，Android 发布包不再内置的离线释义词典、英文音标表、本地语音运行库和「增强」逐键重排的 ONNX 模型，以及 macOS 发布包不再内置的五笔码表和本地语音运行库。
//!
//! 每个资源包安装在 `<state_root>/resource-packs/<id>/`，文件平铺，最后写入的 `msime-model.json` 标记安装完整。固定资源的文件名、URL、长度和 SHA-256 来自仓库内审过的锁文件，下载、校验、暂存和整体发布复用 [`crate::voice::local_models::install_files`]；会原地替换的万象 LTS 使用响应长度和 `.gram` 格式校验，语音运行库从固定的归档里取出文件，见 [`ResourcePack::archive`]。
//!
//! 锁文件还没有固定内容的资源包（[`ResourcePack::pinned`] 为假，包括 macOS 语音运行库和 Android OCR 模块在第一次发布之前）不存在：[`ResourcePack::from_id`] 认不出它，[`list`] 不列出它，安装、导入和收编都报 `local_model_unknown`。

mod local_translation;
pub use local_translation::verified_model as verified_translation_model;

use crate::resources::{ResourceSet, ON_DEMAND_JAPANESE_ARTIFACTS, ON_DEMAND_WUBI_ARTIFACTS};
use crate::voice::local_models::{self, InstallProgress, LocalModelError, MANIFEST_FILE};
use serde::{Deserialize, Serialize};
use serde_json::Value;
use sha2::{Digest, Sha256};
use std::collections::HashSet;
use std::fs;
use std::io::Read;
use std::path::{Path, PathBuf};
use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::OnceLock;
use std::time::Duration;

/// 资源包根目录相对 state_root 的名字。
pub const DIRECTORY: &str = "resource-packs";

const DESKTOP_LOCK: &str = include_str!("../../../resources/desktop-dictionary.lock.json");
const LANGUAGE_LOCK: &str = include_str!("../../../resources/language-dictionaries.lock.json");
const HANDWRITING_LOCK: &str = include_str!("../../../resources/handwriting-model.lock.json");
const SETTLED_MODEL_LOCK: &str = include_str!("../../../resources/settled-model.lock.json");
const GRAMMAR_MODELS_LOCK: &str = include_str!("../../../resources/grammar-models.lock.json");
const WANXIANG_GRAMMAR_FILE: &str = "wanxiang-lts-zh-hans.gram";
const GRAMMAR_HEADER_BYTES: usize = 44;
const GRAMMAR_MAX_UNITS: usize = 400_000_000;
const GRAMMAR_MAGIC: &[u8] = b"Rime::Grammar/";
const GRAMMAR_CATALOG_URL: &str =
    "https://raw.githubusercontent.com/metasequoiaime/msime/main/resources/grammar-models.catalog.json";
const GRAMMAR_CATALOG_LIMIT: u64 = 1024 * 1024;
#[cfg(test)]
const EMBEDDED_GRAMMAR_CATALOG: &str =
    include_str!("../../../resources/grammar-models.catalog.json");

#[derive(Clone, Debug, Deserialize, Serialize)]
#[serde(deny_unknown_fields)]
struct GrammarCatalog {
    version: u32,
    models: Vec<GrammarCatalogModel>,
}

#[derive(Clone, Debug, Deserialize, Serialize)]
#[serde(deny_unknown_fields)]
struct GrammarCatalogModel {
    id: String,
    channel: String,
    source_commit: String,
    artifact: crate::resources::Artifact,
    format: String,
}

/// 一次主动检查得到的可选更新。网络结果只供设置宿主展示，输入宿主不调用此函数。
#[derive(Clone, Debug, PartialEq, Eq, Serialize)]
pub struct GrammarModelUpdate {
    pub pack: &'static str,
    pub source_commit: String,
    pub size: u64,
}

/// 每个语法模型只接受来自编译期固定的上游 Release 的下载地址。在线目录取自 `main` 分支，摘要和地址出自同一份文件，所以目录本身证明不了来源；这里把来源钉死在上游仓库，目录被改坏时最多只能指向同一仓库的另一个 Release 附件，不能指向任意主机。
fn grammar_release_prefix(id: &str) -> Option<&'static str> {
    match id {
        "wanxiang" => Some("https://github.com/amzxyz/rime-wanxiang-data/releases/download/"),
        "baguwen" | "baguwen-compact" => {
            Some("https://github.com/lotem/rime-octagram-data/releases/download/")
        }
        _ => None,
    }
}

/// 地址必须正好是 `<前缀><tag>/<文件名>`。`tag` 只允许普通字符，排除 `..`、查询串和片段，因为 URL 解析会把 `..` 段折叠掉，单靠前缀匹配挡不住跳出仓库路径。
fn grammar_url_from_upstream(model: &GrammarCatalogModel) -> bool {
    let Some(prefix) = grammar_release_prefix(&model.id) else {
        return false;
    };
    let Some(rest) = model.artifact.url.strip_prefix(prefix) else {
        return false;
    };
    let Some((tag, name)) = rest.split_once('/') else {
        return false;
    };
    !tag.is_empty()
        && tag != "."
        && tag != ".."
        && tag
            .bytes()
            .all(|byte| byte.is_ascii_alphanumeric() || matches!(byte, b'-' | b'_' | b'.'))
        && name == model.artifact.name
}

fn validate_grammar_catalog(catalog: &GrammarCatalog) -> Result<(), LocalModelError> {
    if catalog.version != 1 || catalog.models.is_empty() || catalog.models.len() > 9 {
        return Err(LocalModelError::Network("invalid grammar catalog".into()));
    }
    let mut ids = HashSet::new();
    for model in &catalog.models {
        let Some(pack) = ResourcePack::from_id(&format!("grammar-model-{}", model.id)) else {
            return Err(LocalModelError::Network("invalid grammar catalog".into()));
        };
        if !matches!(
            pack,
            ResourcePack::GrammarWanxiang
                | ResourcePack::GrammarBaguwen
                | ResourcePack::GrammarBaguwenCompact
        ) {
            return Err(LocalModelError::Network("invalid grammar catalog".into()));
        }
        if !ids.insert((model.id.as_str(), model.channel.as_str()))
            || !matches!(model.channel.as_str(), "stable" | "beta" | "nightly")
            || model.format != "gram-v1"
            || !crate::is_lower_hex(&model.source_commit, 40)
            || !grammar_url_from_upstream(model)
            || !crate::is_lower_hex(&model.artifact.sha256, 64)
            || model.artifact.size < GRAMMAR_HEADER_BYTES as u64
            || model.artifact.size > 2 * 1024 * 1024 * 1024
            || model.artifact.name != pack.set().artifacts[0].name
        {
            return Err(LocalModelError::Network("invalid grammar catalog".into()));
        }
    }
    Ok(())
}

fn grammar_channel_rank(
    requested: msime_client_core::preferences::UpdateChannel,
    channel: &str,
) -> Option<u8> {
    match (requested, channel) {
        (_, "stable") => Some(1),
        (
            msime_client_core::preferences::UpdateChannel::Beta
            | msime_client_core::preferences::UpdateChannel::Nightly,
            "beta",
        ) => Some(2),
        (msime_client_core::preferences::UpdateChannel::Nightly, "nightly") => Some(3),
        _ => None,
    }
}

fn select_grammar_models(
    catalog: &GrammarCatalog,
    channel: msime_client_core::preferences::UpdateChannel,
) -> Vec<&GrammarCatalogModel> {
    let mut selected: Vec<&GrammarCatalogModel> = Vec::new();
    for model in &catalog.models {
        let Some(rank) = grammar_channel_rank(channel, &model.channel) else {
            continue;
        };
        if let Some(slot) = selected.iter_mut().find(|entry| entry.id == model.id) {
            if grammar_channel_rank(channel, &slot.channel).unwrap_or(0) < rank {
                *slot = model;
            }
        } else {
            selected.push(model);
        }
    }
    selected
}

fn fetch_grammar_catalog() -> Result<GrammarCatalog, LocalModelError> {
    let client = crate::proxy::configure_blocking(reqwest::blocking::Client::builder())
        .map_err(|error| LocalModelError::Network(error.to_string()))?
        .https_only(true)
        .redirect(reqwest::redirect::Policy::limited(5))
        .connect_timeout(Duration::from_secs(15))
        .timeout(Duration::from_secs(30))
        .user_agent(concat!("msime/", env!("CARGO_PKG_VERSION")))
        .build()
        .map_err(|error| LocalModelError::Network(error.to_string()))?;
    let response = client
        .get(GRAMMAR_CATALOG_URL)
        .send()
        .map_err(|error| LocalModelError::Network(error.without_url().to_string()))?
        .error_for_status()
        .map_err(|error| LocalModelError::Network(error.to_string()))?;
    if response
        .content_length()
        .is_some_and(|size| size > GRAMMAR_CATALOG_LIMIT)
    {
        return Err(LocalModelError::Network("grammar catalog too large".into()));
    }
    let mut bytes = Vec::new();
    response
        .take(GRAMMAR_CATALOG_LIMIT + 1)
        .read_to_end(&mut bytes)
        .map_err(|error| LocalModelError::Network(error.to_string()))?;
    if bytes.len() as u64 > GRAMMAR_CATALOG_LIMIT {
        return Err(LocalModelError::Network("grammar catalog too large".into()));
    }
    let catalog: GrammarCatalog = serde_json::from_slice(&bytes)
        .map_err(|_| LocalModelError::Network("invalid grammar catalog".into()))?;
    validate_grammar_catalog(&catalog)?;
    Ok(catalog)
}

/// 编译进来的 `grammar-models.lock.json` 改写成一份只有稳定通道的目录。锁文件随程序一起审过，比在线目录更可信，所以不需要再钉来源。
fn locked_grammar_catalog() -> GrammarCatalog {
    let models = [
        ResourcePack::GrammarWanxiang,
        ResourcePack::GrammarBaguwen,
        ResourcePack::GrammarBaguwenCompact,
    ]
    .into_iter()
    .map(|pack| {
        let set = pack.set();
        GrammarCatalogModel {
            id: pack
                .id()
                .strip_prefix("grammar-model-")
                .expect("grammar pack id has the grammar-model- prefix")
                .to_owned(),
            channel: "stable".into(),
            source_commit: set.source_commit.clone(),
            artifact: set.artifacts[0].clone(),
            format: "gram-v1".into(),
        }
    })
    .collect();
    GrammarCatalog { version: 1, models }
}

/// 已安装语法模型 `msime-model.json` 里记录的文件摘要；没装或标记文件读不出来时为 `None`。
fn installed_grammar_sha256(state_root: &Path, pack: ResourcePack) -> Option<String> {
    local_models::installed_manifest(&root(state_root), pack.id()).and_then(|manifest| {
        manifest
            .get("artifacts")?
            .as_array()?
            .first()?
            .get("sha256")?
            .as_str()
            .map(str::to_owned)
    })
}

/// 安装用的模型目录。在线目录直连 raw.githubusercontent.com，国内网络常常读不到，而模型文件本身可以走用户镜像和项目镜像；目录读不到或被整份作废时，改用编译进来的锁文件，不让目录这一步挡住整次安装（#10761）。只用于用户发起的安装，主动检查更新仍要求读到在线目录，否则会把锁文件里的旧版本当成更新。
///
/// 只有这个模型还没装（`installed_sha256` 为 `None`），或者装着的正是锁文件里那份字节时才退回；装着别的版本时照旧返回目录错误。「下载更新」和首次下载走的是同一个安装入口，在线目录会随 main 前进，而锁文件随版本固定，装着的可能比锁文件新，摘要又看不出先后，退回会悄悄把它换成锁文件里的旧版本还报成功。
///
/// 锁文件里万象 LTS 的摘要可能已经落后于上游原地替换的文件，这时下载完会按摘要不符失败，和没有目录时一样不会装上未审过的字节。
fn grammar_catalog_for_install(
    fetched: Result<GrammarCatalog, LocalModelError>,
    pack: ResourcePack,
    installed_sha256: Option<&str>,
) -> Result<GrammarCatalog, LocalModelError> {
    fetched.or_else(|error| {
        let locked = &pack.set().artifacts[0].sha256;
        if installed_sha256.is_some_and(|sha| !sha.eq_ignore_ascii_case(locked)) {
            return Err(error);
        }
        Ok(locked_grammar_catalog())
    })
}

/// 联网获取当前模型目录并比较已安装模型的本地快照；不下载、不替换任何文件。
pub fn check_grammar_updates(
    state_root: &Path,
    channel: msime_client_core::preferences::UpdateChannel,
) -> Result<Vec<GrammarModelUpdate>, LocalModelError> {
    let catalog = fetch_grammar_catalog()?;
    let mut updates = Vec::new();
    for model in select_grammar_models(&catalog, channel) {
        let pack_id = format!("grammar-model-{}", model.id);
        let Some(pack) = ResourcePack::from_id(&pack_id) else {
            continue;
        };
        let current = installed_grammar_sha256(state_root, pack);
        if current.as_deref() != Some(model.artifact.sha256.as_str()) {
            updates.push(GrammarModelUpdate {
                pack: pack.id(),
                source_commit: model.source_commit.clone(),
                size: model.artifact.size,
            });
        }
    }
    Ok(updates)
}

/// `grammar-models.lock.json` 的形态：每个语法模型一条，各自带自己的上游提交和文件。
/// 四个模型来自三个仓库（万象、八股文、白霜/墨奇），所以不能共用一条 `source_commit`。
#[derive(Deserialize)]
struct GrammarModelsLock {
    models: Vec<GrammarModelLock>,
}

#[derive(Deserialize)]
struct GrammarModelLock {
    id: String,
    source_commit: String,
    artifacts: Vec<crate::resources::Artifact>,
}

/// 万象 LTS 会在同一个 release 地址原地重传，不能用锁文件里的摘要判断它是否可用。
/// 这里复用引擎读取端的头部边界规则，在完整下载后确认文件仍是可读的 `.gram` 镜像。
fn valid_gram_file(path: &Path) -> bool {
    let Ok(mut file) = crate::storage::open_private_file_in(path) else {
        return false;
    };
    let Ok(metadata) = file.metadata() else {
        return false;
    };
    if !metadata.is_file() || metadata.len() < GRAMMAR_HEADER_BYTES as u64 {
        return false;
    }
    let mut header = [0u8; GRAMMAR_HEADER_BYTES];
    if file.read_exact(&mut header).is_err() || &header[..GRAMMAR_MAGIC.len()] != GRAMMAR_MAGIC {
        return false;
    }
    let units = u32::from_le_bytes(
        header[36..40]
            .try_into()
            .expect("grammar unit count is four bytes"),
    ) as usize;
    let offset = i32::from_le_bytes(
        header[40..44]
            .try_into()
            .expect("grammar offset is four bytes"),
    );
    if offset < 0 || units > GRAMMAR_MAX_UNITS {
        return false;
    }
    let array_at = 40usize.saturating_add(offset as usize);
    array_at <= metadata.len() as usize
        && units <= (metadata.len() as usize - array_at) / std::mem::size_of::<u32>()
}

fn dynamic_grammar_manifest(pack: ResourcePack, artifact: &crate::resources::Artifact) -> Value {
    serde_json::json!({
        "pack": pack.id(),
        "source_commit": pack.set().source_commit,
        "integrity": "gram-format-v1",
        "artifacts": [artifact],
    })
}

/// 万象 LTS 会在固定 Release 地址原地替换文件，目录中的摘要只用于描述当时的版本；下载器已经核对响应长度并确认 `.gram` 格式，因此这里接受本次响应的实际摘要。其他语法模型仍必须与目录摘要和长度完全一致。
fn dynamic_artifact_matches_catalog(
    pack: ResourcePack,
    actual: &crate::resources::Artifact,
    catalog: &crate::resources::Artifact,
) -> bool {
    pack == ResourcePack::GrammarWanxiang
        || (actual.name == catalog.name
            && actual.sha256.eq_ignore_ascii_case(&catalog.sha256)
            && actual.size == catalog.size)
}
const OFFLINE_GLOSSES_LOCK: &str = include_str!("../../../resources/offline-glosses.lock.json");
const PRONUNCIATIONS_LOCK: &str = include_str!("../../../resources/pronunciations.lock.json");
const TARGET_PRONUNCIATIONS_LOCK: &str =
    include_str!("../../../resources/target-pronunciations.lock.json");
/// 各平台的 sherpa-onnx 运行库归档，`fetch_voice_runtime.py` 和打包脚本用的同一份锁。
const VOICE_RUNTIME_LOCK: &str = include_str!("../../../resources/voice-runtime.lock.json");
const RERANK_MODEL_LOCK: &str = include_str!("../../../resources/rerank-model.lock.json");
/// 从 Android 归档里取出的两个库各自的长度和 SHA-256。
const VOICE_RUNTIME_ANDROID_LOCK: &str =
    include_str!("../../../resources/voice-runtime-android.lock.json");
/// macOS 的 sherpa-onnx 运行库：上游 universal dylib 用本项目的 Developer ID 重签后打成 ZIP，作为本仓库 `release_tag` 那个 Release 的资产发布（`.github/workflows/publish-macos-voice-runtime.yml`）。输入法和它的识别辅助进程开着 hardened runtime，库验证只放行同一 Team ID 签名的库，上游原样的 dylib 下载下来也加载不了，所以不能像 Android 那样直接取上游归档。
const VOICE_RUNTIME_MACOS_LOCK: &str =
    include_str!("../../../resources/voice-runtime-macos.lock.json");
/// macOS 语音运行库包里唯一的文件，也是 `shared/voice/LocalAsr.cpp` 在 macOS 上加载的库名。
pub const MACOS_VOICE_RUNTIME_LIBRARY: &str = "libsherpa-onnx-c-api.dylib";
/// 重签的 macOS 语音运行库发布在本仓库的 Release 下，锁文件的 `release_tag` 接在后面。
const MACOS_VOICE_RUNTIME_RELEASES: &str =
    "https://github.com/metasequoiaime/msime/releases/download/";

/// 读语言词库包里 `msime-<方案>.db` 的输入方案，即偏好里的方案名。
const LANGUAGE_DICTIONARY_SCHEMES: [&str; 3] = ["cantonese", "zhuyin", "stroke"];

#[derive(Clone, Copy, Debug, PartialEq, Eq, Hash, Serialize, Deserialize)]
#[serde(rename_all = "kebab-case")]
pub enum ResourcePack {
    Japanese,
    LanguageDictionaries,
    Handwriting,
    /// 桌面神经联想在输入停顿后使用的落定重排模型（`sentence-model-desktop.safetensors`）。
    SettledModel,
    /// octagram 语法模型万象 LTS（CC-BY-4.0）：`wanxiang-lts-zh-hans.gram`。
    #[serde(rename = "grammar-model-wanxiang")]
    GrammarWanxiang,
    /// octagram 语法模型八股文·词级（LGPL-3.0）：`zh-hans-t-essay-bgw.gram`。
    #[serde(rename = "grammar-model-baguwen")]
    GrammarBaguwen,
    /// octagram 语法模型八股文·词级紧凑（LGPL-3.0）：`zh-hans-t-essay-bgw-compact.gram`。
    #[serde(rename = "grammar-model-baguwen-compact")]
    GrammarBaguwenCompact,
    /// octagram 语法模型白霜/墨奇（实验，GPL-3.0 且构建链许可未声明）：`zh-moqi.gram`。
    #[serde(rename = "grammar-model-baishuang")]
    GrammarBaishuang,
    /// 候选的非英文离线释义：`zh-<语言>.db` 六份加上随它们一起分发的 `offline-glosses-NOTICE.txt`（改编自 CC BY-SA 4.0 的维基词典）。
    OfflineGlosses,
    /// Android 候选用的 ECDICT 英文音标表及 MIT 许可声明；桌面包仍可随包携带同一份表。
    Pronunciations,
    /// 法、日、西、俄、德、韩释义行的读音：`<语言>-phonetic.db` 六份加上随它们一起分发的 `target-pronunciations-NOTICE.txt`（改编自 CC BY-SA 4.0 的维基词典）。macOS、Windows 与鸿蒙随包带着，Linux、Android 与 iOS 在设置里下载。
    TargetPronunciations,
    /// Android arm64 上本地语音识别加载的 `libonnxruntime.so` 和 `libsherpa-onnx-c-api.so`，取自 `resources/voice-runtime.lock.json` 固定的 sherpa-onnx `.aar`。
    VoiceRuntime,
    /// macOS 发布包和 Android 的 full、拼音版瘦包不再内置的五笔码表 `msime-wubi.db`，即 `desktop-dictionary.lock.json` 里的那一项。
    Wubi,
    /// macOS 上本地语音识别加载的 `libsherpa-onnx-c-api.dylib`（universal），取自 `resources/voice-runtime-macos.lock.json` 固定的、用本项目 Developer ID 重签过的归档。锁文件还没固定归档时不存在，见 [`ResourcePack::pinned`]。
    MacosVoiceRuntime,
    /// 用户手动导入的 Android 离线 OCR 模块；尚未固定正式产物时不可用。
    #[serde(rename = "ocr-module-android")]
    AndroidOcrModule,
    /// 整句联想「增强」逐键重排的手机档 ONNX 模型（chinese-ime-lm `rerank-v2` 的 6x256）：`lm_step.ort`、`model.json`、`vocab.json`，即 `resources/rerank-model.lock.json` 里 `rerank-model-small` 那一项。Android 发布包不带它，用户选「增强」时下载；id 与 host-api 找的目录名相同，装好后会话在 `resource-packs/` 下找到它，没装时退回随包的句子模型。
    RerankModelSmall,
    /// 桌面嵌入式翻译使用的固定 PLaMo GGUF 权重。
    LocalTranslation,
}

/// 模块清单和接口版本都编译进宿主，文件选择器不能提供自己的信任清单。
#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct AndroidOcrModuleLock {
    source_commit: String,
    interface_version: u32,
    abis: Vec<String>,
    artifact: Option<crate::resources::Artifact>,
}

/// 已审计的模块在安装目录中的固定文件名，宿主不能加载任意 APK。
pub const ANDROID_OCR_MODULE_FILE: &str = "msime-ocr-v1.apk";

fn android_ocr_module_set() -> &'static ResourceSet {
    static SET: OnceLock<ResourceSet> = OnceLock::new();
    SET.get_or_init(|| {
        let lock: AndroidOcrModuleLock = serde_json::from_str(include_str!(
            "../../../resources/ocr-module-android.lock.json"
        ))
        .expect("Android OCR module lock is valid");
        assert_eq!(lock.interface_version, 1);
        assert_eq!(lock.abis, ["arm64-v8a", "x86_64"]);
        if let Some(artifact) = &lock.artifact {
            assert_eq!(artifact.name, ANDROID_OCR_MODULE_FILE);
            assert!(artifact.size <= 128 * 1024 * 1024);
        }
        let set = ResourceSet {
            source_commit: lock.source_commit,
            artifacts: lock.artifact.into_iter().collect(),
        };
        if !set.artifacts.is_empty() {
            set.validate()
                .expect("Android OCR module artifact is valid");
        }
        set
    })
}

/// 使用资源包前重新校验完整字节；语法模型按安装快照和 `.gram` 格式校验，其他资源按当前锁文件校验。
/// 只读、不补文件、不修权限，必须在工作线程调用。
pub fn verify_installed(state_root: &Path, pack: ResourcePack) -> Result<PathBuf, LocalModelError> {
    if !pack.pinned() {
        return Err(LocalModelError::UnknownModel);
    }
    let directory = published_directory(state_root, pack).ok_or(LocalModelError::InvalidRoot)?;
    if pack.is_grammar_model() {
        let manifest = local_models::installed_manifest(&root(state_root), pack.id())
            .ok_or(LocalModelError::InvalidRoot)?;
        if !pack.grammar_snapshot_matches(&directory, &manifest)
            || !pack
                .set()
                .artifacts
                .iter()
                .all(|artifact| valid_gram_file(&directory.join(&artifact.name)))
        {
            return Err(LocalModelError::InvalidRoot);
        }
    } else {
        // 按装的那一版校验；记录对不上任何一版时仍按下载用的那一版校验，报出具体哪个文件不对。
        verify_artifacts(
            &directory,
            installed_set(state_root, pack).unwrap_or(pack.set()),
        )?;
    }
    Ok(directory)
}

fn verify_artifacts(directory: &Path, set: &ResourceSet) -> Result<(), LocalModelError> {
    verify_artifacts_with_cancel(directory, set, &|| false)
}

fn verify_artifacts_with_cancel(
    directory: &Path,
    set: &ResourceSet,
    cancelled: &dyn Fn() -> bool,
) -> Result<(), LocalModelError> {
    set.validate().map_err(|_| LocalModelError::InvalidRoot)?;
    for artifact in &set.artifacts {
        let mut input = crate::storage::open_private_file_in(&directory.join(&artifact.name))
            .map_err(|_| LocalModelError::InvalidRoot)?;
        if input
            .metadata()
            .map_err(|_| LocalModelError::InvalidRoot)?
            .len()
            != artifact.size
        {
            return Err(LocalModelError::InvalidRoot);
        }
        let mut hash = Sha256::new();
        let mut remaining = artifact.size;
        let mut buffer = [0; 8192];
        while remaining > 0 {
            if cancelled() {
                return Err(LocalModelError::Cancelled);
            }
            let limit = remaining.min(buffer.len() as u64) as usize;
            let n = input
                .read(&mut buffer[..limit])
                .map_err(|_| LocalModelError::InvalidRoot)?;
            if n == 0 {
                return Err(LocalModelError::InvalidRoot);
            }
            hash.update(&buffer[..n]);
            remaining -= n as u64;
        }
        if input
            .read(&mut buffer[..1])
            .map_err(|_| LocalModelError::InvalidRoot)?
            != 0
            || !hex::encode(hash.finalize()).eq_ignore_ascii_case(&artifact.sha256)
        {
            return Err(LocalModelError::InvalidRoot);
        }
    }
    Ok(())
}

/// 手写模型锁文件多一个说明来源的 `source` 字段，所以这里不拒绝未知字段，只取安装需要的两项。
#[derive(Deserialize)]
struct PackLock {
    source_commit: String,
    artifacts: Vec<crate::resources::Artifact>,
}

/// 离线释义锁文件记录了构建它们的输入（`input`）和许可；资源包只取文件清单，来源版本用输入数据的 `source_revision`。
#[derive(Deserialize)]
struct OfflineGlossesLock {
    input: OfflineGlossesInput,
    artifacts: Vec<crate::resources::Artifact>,
}

#[derive(Deserialize)]
struct OfflineGlossesInput {
    source_revision: String,
}

#[derive(Deserialize)]
struct PronunciationsLock {
    source_commit: String,
    built: Vec<crate::resources::Artifact>,
}

/// `target-pronunciations.lock.json`；只取下载需要的两项，输入与过滤后的 dump 只给构建复现用。
#[derive(Deserialize)]
struct TargetPronunciationsLock {
    source_revision: String,
    built: Vec<crate::resources::Artifact>,
}

/// `rerank-model.lock.json`：chinese-ime-lm `rerank-v2` 的两档逐键重排模型，每档一个目录、三个文件。`name` 是 Release 附件名，`file` 是装好后的文件名（host-api 读 `lm_step.ort`、`model.json`、`vocab.json`）；资源包按 `file` 平铺，附件名只在 URL 里。
#[derive(Deserialize)]
struct RerankModelLock {
    /// 导出这批模型的 chinese-ime-lm 提交，即 `rerank-v2` 标签指向的那一个。
    source_commit: String,
    models: Vec<RerankModelEntry>,
}

#[derive(Deserialize)]
struct RerankModelEntry {
    directory: String,
    artifacts: Vec<RerankModelArtifact>,
}

#[derive(Deserialize)]
struct RerankModelArtifact {
    file: String,
    url: String,
    sha256: String,
    size: u64,
}

impl RerankModelLock {
    /// 锁里目录名为 `directory` 的那一档，变成资源包的文件清单。锁里没有它是编码错误，`every_pack_set_validates` 会在测试里先撞上。
    fn model(&self, directory: &str) -> ResourceSet {
        let model = self
            .models
            .iter()
            .find(|model| model.directory == directory)
            .unwrap_or_else(|| panic!("rerank model lock has no {directory}"));
        ResourceSet {
            source_commit: self.source_commit.clone(),
            artifacts: model
                .artifacts
                .iter()
                .map(|artifact| crate::resources::Artifact {
                    name: artifact.file.clone(),
                    url: artifact.url.clone(),
                    sha256: artifact.sha256.clone(),
                    size: artifact.size,
                })
                .collect(),
        }
    }
}

#[derive(Deserialize)]
struct VoiceRuntimeLock {
    source_commit: String,
    platforms: std::collections::BTreeMap<String, VoiceRuntimeArchive>,
}

/// `voice-runtime.lock.json` 里一个平台的归档；只取下载需要的几项。
#[derive(Deserialize)]
struct VoiceRuntimeArchive {
    name: String,
    url: String,
    sha256: String,
    size: u64,
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct VoiceRuntimeAndroidLock {
    source_commit: String,
    archive_platform: String,
    artifacts: Vec<ArchiveMemberLock>,
}

/// `voice-runtime-macos.lock.json`。`archive` 为 `null`、`artifacts` 为空表示重签的运行库还没发布：这时 macOS 发布包照旧内置运行库，资源包不存在。
#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct VoiceRuntimeMacosLock {
    /// sherpa-onnx 的来源提交，必须与 `voice-runtime.lock.json` 相同。
    source_commit: String,
    /// 重签的是 `voice-runtime.lock.json` 里哪个平台的上游归档。
    upstream_platform: String,
    /// 发布归档的 Release 标签，归档的 URL 必须在它下面。
    release_tag: String,
    /// 签名用的 Developer ID 所属的 Team ID。发布包只有用同一个 Team ID 签名时才省略内置的运行库（`platforms/macos/package-release.sh`），否则输入法加载不了下载的库。
    team_id: String,
    archive: Option<crate::resources::Artifact>,
    artifacts: Vec<ArchiveMemberLock>,
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct ArchiveMemberLock {
    name: String,
    member: String,
    sha256: String,
    size: u64,
}

/// 从一个固定的上游归档里取出的文件：先按锁文件下载并校验整个归档，再取出 `members` 列出的成员，逐个按各自的长度和 SHA-256 校验。
#[derive(Clone, Debug)]
pub struct PackArchive {
    /// 归档本身，名字、URL、长度和 SHA-256 取自锁文件。
    pub archive: crate::resources::Artifact,
    /// (归档里的成员路径, 安装后的文件名)，与资源包清单里的文件一一对应。
    pub members: Vec<(String, String)>,
}

impl ResourcePack {
    /// 每一种资源包，包括锁文件还没固定内容的；只要存在的那些用 [`ResourcePack::available`]。
    pub const ALL: [ResourcePack; 17] = [
        ResourcePack::Japanese,
        ResourcePack::LanguageDictionaries,
        ResourcePack::Handwriting,
        ResourcePack::SettledModel,
        ResourcePack::GrammarWanxiang,
        ResourcePack::GrammarBaguwen,
        ResourcePack::GrammarBaguwenCompact,
        ResourcePack::GrammarBaishuang,
        ResourcePack::OfflineGlosses,
        ResourcePack::Pronunciations,
        ResourcePack::TargetPronunciations,
        ResourcePack::VoiceRuntime,
        ResourcePack::Wubi,
        ResourcePack::MacosVoiceRuntime,
        ResourcePack::AndroidOcrModule,
        ResourcePack::RerankModelSmall,
        ResourcePack::LocalTranslation,
    ];

    /// 锁文件固定了内容、可以下载的资源包，顺序同 [`ResourcePack::ALL`]。
    pub fn available() -> impl Iterator<Item = ResourcePack> {
        ResourcePack::ALL.into_iter().filter(|pack| pack.pinned())
    }

    /// 是否有已固定且允许提供的资源包内容。macOS 语音运行库在重签归档固定前不可用，白霜语法模型因许可限制保持不可用。
    pub fn pinned(self) -> bool {
        match self {
            ResourcePack::MacosVoiceRuntime => macos_voice_runtime().is_some(),
            ResourcePack::AndroidOcrModule => android_ocr_module_set().artifacts.len() == 1,
            ResourcePack::GrammarBaishuang => false,
            _ => true,
        }
    }

    pub fn id(self) -> &'static str {
        match self {
            ResourcePack::Japanese => "japanese",
            ResourcePack::LanguageDictionaries => "language-dictionaries",
            ResourcePack::Handwriting => "handwriting",
            ResourcePack::SettledModel => "settled-model",
            ResourcePack::GrammarWanxiang => "grammar-model-wanxiang",
            ResourcePack::GrammarBaguwen => "grammar-model-baguwen",
            ResourcePack::GrammarBaguwenCompact => "grammar-model-baguwen-compact",
            ResourcePack::GrammarBaishuang => "grammar-model-baishuang",
            ResourcePack::OfflineGlosses => "offline-glosses",
            ResourcePack::Pronunciations => "pronunciations",
            ResourcePack::TargetPronunciations => "target-pronunciations",
            ResourcePack::VoiceRuntime => "voice-runtime",
            ResourcePack::Wubi => "wubi",
            ResourcePack::MacosVoiceRuntime => "voice-runtime-macos",
            ResourcePack::AndroidOcrModule => "ocr-module-android",
            ResourcePack::RerankModelSmall => "rerank-model-small",
            ResourcePack::LocalTranslation => "local-translation",
        }
    }

    /// 按 id 查找允许提供的已固定资源包（[`ResourcePack::pinned`]）。
    pub fn from_id(id: &str) -> Option<ResourcePack> {
        ResourcePack::available().find(|pack| pack.id() == id)
    }

    /// 选用这些输入方案时需要该资源包。手写和落定重排模型不对应输入方案。语言词库包只列出锁文件确实固定了 `msime-<方案>.db` 的方案：词库还没发布的方案下载了也装不上，不能当作由这个包提供。
    pub fn schemes(self) -> &'static [&'static str] {
        static LANGUAGE_SCHEMES: OnceLock<Vec<&'static str>> = OnceLock::new();
        match self {
            ResourcePack::Japanese => &["japanese"],
            ResourcePack::Wubi => &["wubi"],
            ResourcePack::LanguageDictionaries => LANGUAGE_SCHEMES.get_or_init(|| {
                let pinned = &self.set().artifacts;
                let pinned_names: HashSet<&str> = pinned
                    .iter()
                    .map(|artifact| artifact.name.as_str())
                    .collect();
                LANGUAGE_DICTIONARY_SCHEMES
                    .into_iter()
                    .filter(|scheme| pinned_names.contains(format!("msime-{scheme}.db").as_str()))
                    .collect()
            }),
            ResourcePack::Handwriting
            | ResourcePack::SettledModel
            | ResourcePack::GrammarWanxiang
            | ResourcePack::GrammarBaguwen
            | ResourcePack::GrammarBaguwenCompact
            | ResourcePack::GrammarBaishuang
            | ResourcePack::OfflineGlosses
            | ResourcePack::Pronunciations
            | ResourcePack::TargetPronunciations
            | ResourcePack::VoiceRuntime
            | ResourcePack::MacosVoiceRuntime
            | ResourcePack::AndroidOcrModule
            | ResourcePack::RerankModelSmall
            | ResourcePack::LocalTranslation => &[],
        }
    }

    /// 文件不单独下载、而是从一个归档里取出的资源包：两个语音运行库。Android 的归档是 sherpa-onnx 的上游 `.aar`（各 ABI 的库都在里面，只取 arm64-v8a 的两个）；macOS 的是本项目重签后发布的 ZIP，锁文件还没固定它时为 `None`。其余资源包为 `None`。
    pub fn archive(self) -> Option<&'static PackArchive> {
        static VOICE_RUNTIME: OnceLock<PackArchive> = OnceLock::new();
        match self {
            ResourcePack::VoiceRuntime => Some(VOICE_RUNTIME.get_or_init(|| {
                let (_, archive, members) = voice_runtime_locks();
                PackArchive {
                    archive,
                    members: members
                        .into_iter()
                        .map(|member| (member.member, member.name))
                        .collect(),
                }
            })),
            ResourcePack::MacosVoiceRuntime => macos_voice_runtime().map(|pinned| &pinned.archive),
            _ => None,
        }
    }

    /// 从语法模型锁里取一个模型，变成它自己的 `ResourceSet`。锁里没有这个 id 是编码错误，
    /// 直接 panic：`every_pack_set_validates` 会在测试里先撞上。
    fn grammar_model(lock: &GrammarModelsLock, id: &str) -> ResourceSet {
        let model = lock
            .models
            .iter()
            .find(|model| model.id == id)
            .unwrap_or_else(|| panic!("grammar models lock has no {id}"));
        ResourceSet {
            source_commit: model.source_commit.clone(),
            artifacts: model.artifacts.clone(),
        }
    }

    /// 该资源包固定的文件清单，取自仓库内的锁文件。从归档取出的文件（[`ResourcePack::archive`]），URL 记的是归档的地址，长度和 SHA-256 是取出后文件本身的。
    pub fn set(self) -> &'static ResourceSet {
        if self == ResourcePack::AndroidOcrModule {
            return android_ocr_module_set();
        }
        static SETS: OnceLock<[ResourceSet; 14]> = OnceLock::new();
        static UNPINNED: OnceLock<ResourceSet> = OnceLock::new();
        if self == ResourcePack::MacosVoiceRuntime {
            // 还没固定时是没有文件的空清单，它不能通过 `ResourceSet::validate`，也不会被列出或安装。
            return match macos_voice_runtime() {
                Some(pinned) => &pinned.set,
                None => UNPINNED.get_or_init(|| ResourceSet {
                    source_commit: macos_voice_runtime_lock().source_commit,
                    artifacts: Vec::new(),
                }),
            };
        }
        let sets = SETS.get_or_init(|| {
            let desktop: ResourceSet =
                serde_json::from_str(DESKTOP_LOCK).expect("desktop dictionary lock is valid");
            let language: ResourceSet =
                serde_json::from_str(LANGUAGE_LOCK).expect("language dictionaries lock is valid");
            let handwriting: PackLock =
                serde_json::from_str(HANDWRITING_LOCK).expect("handwriting model lock is valid");
            let settled: ResourceSet =
                serde_json::from_str(SETTLED_MODEL_LOCK).expect("settled model lock is valid");
            let grammar: GrammarModelsLock =
                serde_json::from_str(GRAMMAR_MODELS_LOCK).expect("grammar models lock is valid");
            let glosses: OfflineGlossesLock =
                serde_json::from_str(OFFLINE_GLOSSES_LOCK).expect("offline glosses lock is valid");
            let pronunciations: PronunciationsLock =
                serde_json::from_str(PRONUNCIATIONS_LOCK).expect("pronunciations lock is valid");
            let target_pronunciations: TargetPronunciationsLock =
                serde_json::from_str(TARGET_PRONUNCIATIONS_LOCK)
                    .expect("target pronunciations lock is valid");
            let rerank: RerankModelLock =
                serde_json::from_str(RERANK_MODEL_LOCK).expect("rerank model lock is valid");
            let (runtime_commit, archive, members) = voice_runtime_locks();
            [
                desktop.only(&ON_DEMAND_JAPANESE_ARTIFACTS),
                language,
                ResourceSet {
                    source_commit: handwriting.source_commit,
                    artifacts: handwriting.artifacts,
                },
                settled,
                Self::grammar_model(&grammar, "wanxiang"),
                Self::grammar_model(&grammar, "baguwen"),
                Self::grammar_model(&grammar, "baguwen-compact"),
                Self::grammar_model(&grammar, "baishuang"),
                ResourceSet {
                    source_commit: glosses.input.source_revision,
                    artifacts: glosses.artifacts,
                },
                ResourceSet {
                    source_commit: runtime_commit,
                    artifacts: members
                        .into_iter()
                        .map(|member| crate::resources::Artifact {
                            name: member.name,
                            url: archive.url.clone(),
                            sha256: member.sha256,
                            size: member.size,
                        })
                        .collect(),
                },
                desktop.only(&ON_DEMAND_WUBI_ARTIFACTS),
                ResourceSet {
                    source_commit: pronunciations.source_commit,
                    artifacts: pronunciations.built,
                },
                ResourceSet {
                    source_commit: target_pronunciations.source_revision,
                    artifacts: target_pronunciations.built,
                },
                rerank.model(ResourcePack::RerankModelSmall.id()),
            ]
        });
        match self {
            ResourcePack::Japanese => &sets[0],
            ResourcePack::LanguageDictionaries => &sets[1],
            ResourcePack::Handwriting => &sets[2],
            ResourcePack::SettledModel => &sets[3],
            ResourcePack::GrammarWanxiang => &sets[4],
            ResourcePack::GrammarBaguwen => &sets[5],
            ResourcePack::GrammarBaguwenCompact => &sets[6],
            ResourcePack::GrammarBaishuang => &sets[7],
            ResourcePack::OfflineGlosses => &sets[8],
            ResourcePack::Pronunciations => &sets[11],
            ResourcePack::TargetPronunciations => &sets[12],
            ResourcePack::VoiceRuntime => &sets[9],
            ResourcePack::Wubi => &sets[10],
            ResourcePack::RerankModelSmall => &sets[13],
            ResourcePack::LocalTranslation => local_translation::set(),
            ResourcePack::MacosVoiceRuntime | ResourcePack::AndroidOcrModule => {
                unreachable!("handled above")
            }
        }
    }

    /// 安装时写入的 `msime-model.json` 内容。固定资源判断已安装的版本只看其中每个文件的名字、SHA-256 和长度；万象 LTS 记录本次响应的摘要和长度，摘要用于识别实际字节而不是信任上游固定值。
    pub fn manifest(self) -> Value {
        self.manifest_for(self.set())
    }

    /// 安装 `set` 这一版时写进 `msime-model.json` 的内容；`set` 是 [`Self::accepted_sets`] 里的一版。
    fn manifest_for(self, set: &ResourceSet) -> Value {
        serde_json::json!({
            "pack": self.id(),
            "source_commit": set.source_commit,
            "artifacts": set.artifacts,
        })
    }

    /// 已安装的 `msime-model.json` 是否对应当前锁文件固定的同一组字节：资源包 id 相同，且文件的 (名字, SHA-256, 长度) 集合与锁文件接受的某一版（[`Self::accepted_sets`]）一致。
    ///
    /// 不比较 URL 和 `source_commit`：词库每发一次新的 dict-v，没变的文件也会换一个带版本号的下载地址和来源提交，只按它们判断会把字节完全相同的已装文件当成过期，日文随之降级到没有词典。
    fn manifest_matches(self, manifest: &Value) -> bool {
        if manifest.get("pack").and_then(Value::as_str) != Some(self.id()) {
            return false;
        }
        if self == ResourcePack::GrammarWanxiang {
            let Some(artifacts) = manifest.get("artifacts").and_then(Value::as_array) else {
                return false;
            };
            return artifacts.len() == 1
                && artifacts[0].get("name").and_then(Value::as_str) == Some(WANXIANG_GRAMMAR_FILE)
                && artifacts[0]
                    .get("sha256")
                    .and_then(Value::as_str)
                    .is_some_and(|sha| crate::is_lower_hex(sha, 64))
                && artifacts[0]
                    .get("size")
                    .and_then(Value::as_u64)
                    .is_some_and(|size| size >= GRAMMAR_HEADER_BYTES as u64);
        }
        self.matching_set(manifest).is_some()
    }

    /// `msime-model.json` 记录的字节是接受的哪一版（[`Self::accepted_sets`]）：文件的 (名字, SHA-256, 长度) 集合相同的那一版。资源包 id 不对或哪一版都不是时为 `None`。万象 LTS 不按锁文件固定字节，这里总是 `None`。
    fn matching_set(self, manifest: &Value) -> Option<&'static ResourceSet> {
        if manifest.get("pack").and_then(Value::as_str) != Some(self.id())
            || self == ResourcePack::GrammarWanxiang
        {
            return None;
        }
        matching_set_in(self.accepted_sets(), manifest)
    }

    /// 接受的每一版字节：第一版就是 [`Self::set`]，下载用它。只有本地翻译模型还接受上游其他提交里的同名文件（见 `local_translation` 的锁文件说明），其余资源包只有这一版。
    fn accepted_sets(self) -> &'static [ResourceSet] {
        if self == ResourcePack::LocalTranslation {
            return local_translation::accepted_sets();
        }
        std::slice::from_ref(self.set())
    }

    /// 语法模型保留安装时的快照：锁文件更新后，只要快照自洽且文件仍是完整字节，就继续离线使用。
    /// 其他资源包仍必须严格匹配当前锁文件，避免把未审计的词库或运行库当成可执行资源。
    fn is_grammar_model(self) -> bool {
        matches!(
            self,
            Self::GrammarWanxiang
                | Self::GrammarBaguwen
                | Self::GrammarBaguwenCompact
                | Self::GrammarBaishuang
        )
    }

    fn grammar_snapshot_matches(self, directory: &Path, manifest: &Value) -> bool {
        if !self.is_grammar_model()
            || manifest.get("pack").and_then(Value::as_str) != Some(self.id())
        {
            return false;
        }
        let Some(source_commit) = manifest.get("source_commit").and_then(Value::as_str) else {
            return false;
        };
        let Ok(artifacts) = serde_json::from_value::<Vec<crate::resources::Artifact>>(
            manifest.get("artifacts").cloned().unwrap_or(Value::Null),
        ) else {
            return false;
        };
        let mut names = artifacts
            .iter()
            .map(|artifact| artifact.name.as_str())
            .collect::<Vec<_>>();
        let mut expected = self
            .set()
            .artifacts
            .iter()
            .map(|artifact| artifact.name.as_str())
            .collect::<Vec<_>>();
        names.sort_unstable();
        expected.sort_unstable();
        names == expected
            && verify_artifacts(
                directory,
                &ResourceSet {
                    source_commit: source_commit.to_owned(),
                    artifacts,
                },
            )
            .is_ok()
    }

    /// 下载总字节数。从归档取出的资源包下载的是整个归档；万象 LTS 的长度仅为估算，实际以本次响应为准。
    pub fn size(self) -> u64 {
        self.import_artifacts()
            .iter()
            .map(|artifact| artifact.size)
            .sum()
    }

    /// 安装时要从外面取得的文件：有归档的资源包只有那个归档，其余是锁文件里的全部文件。下载大小和不联网导入要的文件都按它算。
    pub fn import_artifacts(self) -> Vec<crate::resources::Artifact> {
        match self.archive() {
            Some(archive) => vec![archive.archive.clone()],
            None => self.set().artifacts.clone(),
        }
    }
}

/// Android 语音运行库：来源提交、`voice-runtime.lock.json` 里 `archive_platform` 那一项归档，和要从中取出的成员。两份锁的 `source_commit` 必须相同，否则成员的摘要对应的不是这份归档。
fn voice_runtime_locks() -> (String, crate::resources::Artifact, Vec<ArchiveMemberLock>) {
    let runtime: VoiceRuntimeLock =
        serde_json::from_str(VOICE_RUNTIME_LOCK).expect("voice runtime lock is valid");
    let android: VoiceRuntimeAndroidLock = serde_json::from_str(VOICE_RUNTIME_ANDROID_LOCK)
        .expect("Android voice runtime lock is valid");
    assert_eq!(
        runtime.source_commit, android.source_commit,
        "the Android voice runtime lock describes another sherpa-onnx release"
    );
    let archive = runtime
        .platforms
        .get(&android.archive_platform)
        .expect("the voice runtime lock pins the Android archive");
    (
        android.source_commit,
        crate::resources::Artifact {
            name: archive.name.clone(),
            url: archive.url.clone(),
            sha256: archive.sha256.clone(),
            size: archive.size,
        },
        android.artifacts,
    )
}

/// 锁文件固定好的 macOS 语音运行库：归档和从中取出的文件清单。
struct PinnedMacosVoiceRuntime {
    archive: PackArchive,
    set: ResourceSet,
}

fn macos_voice_runtime_lock() -> VoiceRuntimeMacosLock {
    serde_json::from_str(VOICE_RUNTIME_MACOS_LOCK).expect("macOS voice runtime lock is valid")
}

/// macOS 语音运行库锁文件里固定的内容；还没发布（`archive` 为 `null`）时为 `None`。
fn macos_voice_runtime() -> Option<&'static PinnedMacosVoiceRuntime> {
    static PINNED: OnceLock<Option<PinnedMacosVoiceRuntime>> = OnceLock::new();
    PINNED
        .get_or_init(|| pinned_macos_voice_runtime(macos_voice_runtime_lock()))
        .as_ref()
}

/// 把 macOS 语音运行库锁文件变成归档和文件清单。来源提交必须与 `voice-runtime.lock.json` 相同，否则锁的是另一个 sherpa-onnx 版本；`archive` 与 `artifacts` 必须同时为空或同时有内容，固定了归档就必须恰好取出 [`MACOS_VOICE_RUNTIME_LIBRARY`] 一个文件。
fn pinned_macos_voice_runtime(lock: VoiceRuntimeMacosLock) -> Option<PinnedMacosVoiceRuntime> {
    let runtime: VoiceRuntimeLock =
        serde_json::from_str(VOICE_RUNTIME_LOCK).expect("voice runtime lock is valid");
    assert_eq!(
        runtime.source_commit, lock.source_commit,
        "the macOS voice runtime lock describes another sherpa-onnx release"
    );
    assert!(
        runtime.platforms.contains_key(&lock.upstream_platform),
        "the macOS voice runtime lock names an upstream archive the voice runtime lock does not pin"
    );
    assert!(
        lock.team_id.len() == 10
            && lock
                .team_id
                .bytes()
                .all(|byte| byte.is_ascii_uppercase() || byte.is_ascii_digit()),
        "the macOS voice runtime lock names no Team ID"
    );
    let Some(archive) = lock.archive else {
        assert!(
            lock.artifacts.is_empty(),
            "the macOS voice runtime lock lists files without an archive"
        );
        return None;
    };
    assert!(
        lock.artifacts.len() == 1 && lock.artifacts[0].name == MACOS_VOICE_RUNTIME_LIBRARY,
        "the macOS voice runtime pack holds exactly {MACOS_VOICE_RUNTIME_LIBRARY}"
    );
    // 归档只能来自本仓库那个固定标签的 Release：标签下的资产一经发布就不再替换，锁文件钉的字节才一直下得到。
    assert!(
        archive.url
            == format!(
                "{MACOS_VOICE_RUNTIME_RELEASES}{}/{}",
                lock.release_tag, archive.name
            ),
        "the macOS voice runtime archive is not the asset of its release tag"
    );
    let members = lock
        .artifacts
        .iter()
        .map(|member| (member.member.clone(), member.name.clone()))
        .collect();
    let artifacts = lock
        .artifacts
        .into_iter()
        .map(|member| crate::resources::Artifact {
            name: member.name,
            url: archive.url.clone(),
            sha256: member.sha256,
            size: member.size,
        })
        .collect();
    Some(PinnedMacosVoiceRuntime {
        archive: PackArchive { archive, members },
        set: ResourceSet {
            source_commit: lock.source_commit,
            artifacts,
        },
    })
}

/// `<state_root>/resource-packs`。
pub fn root(state_root: &Path) -> PathBuf {
    state_root.join(DIRECTORY)
}

/// 资源包的每一层父目录都必须是真实目录。只检查最后一层会让 `resource-packs` 自身的符号链接把读取导向 state_root 外部；系统自己的符号链接（macOS 的 `/var`、`/tmp`，Android 的 `/data/user/0`）由 `msime-path-trust` 列出。
fn resource_root_is_safe(state_root: &Path) -> bool {
    let mut current = Some(root(state_root));
    while let Some(path) = current {
        if msime_path_trust::is_trusted_system_alias(&path) {
            break;
        }
        match fs::symlink_metadata(&path) {
            Ok(metadata) if metadata.file_type().is_symlink() || !metadata.is_dir() => {
                return false;
            }
            Ok(_) => {}
            Err(error) if error.kind() == std::io::ErrorKind::NotFound => {}
            Err(_) => return false,
        }
        current = path.parent().map(Path::to_path_buf);
    }
    true
}

/// 已发布的资源包目录：真实目录（不是符号链接），且带有普通文件形式的 `msime-model.json`。
fn published_directory(state_root: &Path, pack: ResourcePack) -> Option<PathBuf> {
    if !resource_root_is_safe(state_root) {
        return None;
    }
    let directory = root(state_root).join(pack.id());
    if !fs::symlink_metadata(&directory).ok()?.file_type().is_dir() {
        return None;
    }
    if !fs::symlink_metadata(directory.join(MANIFEST_FILE))
        .ok()?
        .file_type()
        .is_file()
    {
        return None;
    }
    Some(directory)
}

/// 已下载资源包里的某个文件。只有 `name` 属于该资源包、资源包已完整发布、且该文件是普通文件时才返回路径；暂存目录、符号链接和缺少 `msime-model.json` 的目录都不算。
pub fn installed_file(state_root: &Path, pack: ResourcePack, name: &str) -> Option<PathBuf> {
    if !pack
        .set()
        .artifacts
        .iter()
        .any(|artifact| artifact.name == name)
    {
        return None;
    }
    let directory = published_directory(state_root, pack)?;
    let manifest = local_models::installed_manifest(&root(state_root), pack.id())?;
    if !pack.manifest_matches(&manifest) && !pack.grammar_snapshot_matches(&directory, &manifest) {
        return None;
    }
    let path = directory.join(name);
    if !fs::symlink_metadata(&path).ok()?.file_type().is_file() {
        return None;
    }
    if pack == ResourcePack::GrammarWanxiang && !valid_gram_file(&path) {
        return None;
    }
    Some(path)
}

/// 已发布的资源包装的是接受的哪一版（[`ResourcePack::accepted_sets`]），按 `msime-model.json` 记录的字节找；没发布或哪一版都不是时为 `None`。
fn installed_set(state_root: &Path, pack: ResourcePack) -> Option<&'static ResourceSet> {
    published_directory(state_root, pack)?;
    pack.matching_set(&local_models::installed_manifest(
        &root(state_root),
        pack.id(),
    )?)
}

/// 资源包锁钉住的每个文件在已发布目录里都是普通文件，不是符号链接。
fn artifacts_are_regular_files(directory: &Path, pack: ResourcePack) -> bool {
    if pack == ResourcePack::GrammarWanxiang {
        let path = directory.join(WANXIANG_GRAMMAR_FILE);
        return valid_gram_file(&path);
    }
    pack.set().artifacts.iter().all(|artifact| {
        fs::symlink_metadata(directory.join(&artifact.name))
            .is_ok_and(|metadata| metadata.file_type().is_file())
    })
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, Serialize)]
#[serde(rename_all = "snake_case")]
pub enum PackState {
    Missing,
    Installed,
    /// 已安装，但 `msime-model.json` 记录的文件字节（名字、SHA-256、长度）与当前锁文件不一致，需要重新下载。
    Outdated,
}

/// 设置页展示用的资源包状态。
#[derive(Clone, Debug, PartialEq, Eq, Serialize)]
pub struct ResourcePackStatus {
    pub id: &'static str,
    pub state: PackState,
    pub size: u64,
    pub schemes: &'static [&'static str],
    /// 不联网安装（[`import`]）时用户要自己下载的文件：有归档的资源包是那个归档，其余是锁文件里的每个文件。
    pub import_files: Vec<local_models::LocalModelImportFile>,
}

/// 卸载一个已发布的资源包：删除 `<state_root>/resource-packs/<id>` 整层目录，
/// 返回是否有目录被删。只认安全 state_root 下的目录本身；符号链接不删（
/// `published_directory` 把它按未安装算），也不处理暂存残留。
pub fn remove(state_root: &Path, pack: ResourcePack) -> std::io::Result<bool> {
    if !resource_root_is_safe(state_root) {
        return Ok(false);
    }
    local_models::remove_installed(&root(state_root), pack.id(), true)
        .map_err(std::io::Error::other)
}

/// 每个资源包在 `state_root` 下的安装状态。
pub fn list(state_root: &Path) -> Vec<ResourcePackStatus> {
    let packs_root = root(state_root);
    ResourcePack::available()
        .map(|pack| {
            let state = match published_directory(state_root, pack) {
                Some(directory) => match local_models::installed_manifest(&packs_root, pack.id()) {
                    // 与 `installed_file` 同一个标准：钉住的每个文件都得是普通文件（不是符号链接），少了或被换掉的按过期处理，补齐时会重新下载修复。
                    Some(manifest)
                        if pack.manifest_matches(&manifest)
                            && artifacts_are_regular_files(&directory, pack) =>
                    {
                        PackState::Installed
                    }
                    Some(_) => PackState::Outdated,
                    // 标记文件在但读不出来（损坏或过大）也按过期处理，重新下载即可修复。
                    None => PackState::Outdated,
                },
                None => PackState::Missing,
            };
            ResourcePackStatus {
                id: pack.id(),
                state,
                size: pack.size(),
                schemes: pack.schemes(),
                import_files: pack
                    .import_artifacts()
                    .iter()
                    .map(|artifact| local_models::LocalModelImportFile {
                        name: artifact.name.clone(),
                        url: artifact.url.clone(),
                        size: artifact.size,
                    })
                    .collect(),
            }
        })
        .collect()
}

/// 本项目自己的下载镜像前缀，按顺序排在用户镜像之后、锁文件原地址之前。形式与用户镜像相同（`https://mirror/` 加原地址）。镜像只提供字节，完整性始终按编译进来的锁文件校验。
///
/// `dl.msime.app` 是 Cloudflare R2 前面的一个 Worker（msime-web 的 README「国内镜像」）：国内连 GitHub Release 常常只有几十 KB/s。`gh/` 下按原地址存放放行名单里的文件（msime-dictionary、chinese-ime-lm 和 sherpa-onnx 的 release 资产，以及钉在提交上的 msime-engine raw 文件），没缓存过的由 Worker 从 GitHub 取一次后留存。名单之外的地址镜像答 403，按换源规则落到原地址。
pub const PROJECT_MIRRORS: &[&str] = &["https://dl.msime.app/gh/"];

/// 一个文件依次尝试的镜像前缀：先是用户填的 `mirrors`（空串跳过），再是 [`PROJECT_MIRRORS`]；都失败后用锁文件里的原地址。
pub fn download_prefixes<'a>(mirrors: &[&'a str]) -> Vec<&'a str> {
    let mut prefixes = Vec::with_capacity(mirrors.len() + PROJECT_MIRRORS.len());
    prefixes.extend(mirrors.iter().copied().filter(|mirror| !mirror.is_empty()));
    prefixes.extend(PROJECT_MIRRORS.iter().copied());
    prefixes
}

/// 下载、校验并发布一个资源包到 `<state_root>/resource-packs/<id>`，替换旧安装。阻塞调用，不要放在 UI 线程；`cancel` 在每个数据块之间轮询。
///
/// 每个固定文件按 [`download_prefixes`] 的顺序换源下载，没下完的部分下次用 HTTP Range 接着下（见 [`local_models::install_files`]）。万象 LTS 每次下载整份当前响应，不复用旧摘要的断点文件。日文词典和五笔码表先在词库更新下载过的代次里找同样的字节，都找到时不联网（[`install_from_dictionary_updates`]）。
pub fn install(
    state_root: &Path,
    pack: ResourcePack,
    mirrors: &[&str],
    progress: &mut dyn FnMut(InstallProgress),
    cancel: &AtomicBool,
) -> Result<PathBuf, LocalModelError> {
    install_for_channel(
        state_root,
        None,
        pack,
        msime_client_core::preferences::UpdateChannel::Stable,
        mirrors,
        progress,
        cancel,
    )
}

/// 按设置宿主选择的发布通道安装语法模型；其他资源包不受通道影响。
///
/// `downloads` 是放没下完的文件和下载锁的目录（见 [`local_models::install_files`]），`None` 时就是 `<state_root>/resource-packs`。iOS 的 state_root 在 App Group 共享容器里，宿主必须给一个 App 自己容器里的目录：下载等网络时持着的下载锁不能在共享容器里，否则 App 一被挂起就被系统以 `0xdead10cc` 结束（#11975）。
pub fn install_for_channel(
    state_root: &Path,
    downloads: Option<&Path>,
    pack: ResourcePack,
    channel: msime_client_core::preferences::UpdateChannel,
    mirrors: &[&str],
    progress: &mut dyn FnMut(InstallProgress),
    cancel: &AtomicBool,
) -> Result<PathBuf, LocalModelError> {
    let downloads = downloads.map_or_else(|| root(state_root), Path::to_path_buf);
    // OCR 是用户手动导入的可执行模块，不提供自动下载入口。
    if !pack.pinned() || pack == ResourcePack::AndroidOcrModule {
        return Err(LocalModelError::UnknownModel);
    }
    if pack.is_grammar_model() {
        if !mirrors
            .iter()
            .all(|mirror| crate::preferences::valid_model_mirror(mirror))
        {
            return Err(LocalModelError::InvalidMirror);
        }
        if !resource_root_is_safe(state_root) {
            return Err(LocalModelError::InvalidRoot);
        }
        local_models::check_root(&root(state_root))?;
        crate::storage::create_directory_and_check(&root(state_root))
            .map_err(LocalModelError::from)?;
        let catalog = grammar_catalog_for_install(
            fetch_grammar_catalog(),
            pack,
            installed_grammar_sha256(state_root, pack).as_deref(),
        )?;
        let model_id = match pack {
            ResourcePack::GrammarWanxiang => "wanxiang",
            ResourcePack::GrammarBaguwen => "baguwen",
            ResourcePack::GrammarBaguwenCompact => "baguwen-compact",
            _ => unreachable!(),
        };
        let model = select_grammar_models(&catalog, channel)
            .into_iter()
            .find(|model| model.id == model_id)
            .ok_or_else(|| LocalModelError::Network("grammar model unavailable".into()))?;
        let dynamic = local_models::download_dynamic_file(
            &root(state_root),
            &model.artifact.name,
            &model.artifact.url,
            &download_prefixes(mirrors),
            valid_gram_file,
            progress,
            cancel,
        )?;
        if !dynamic_artifact_matches_catalog(pack, &dynamic.artifact, &model.artifact) {
            return Err(LocalModelError::ChecksumMismatch(
                model.artifact.name.clone(),
            ));
        }
        let artifact = dynamic.artifact.clone();
        let mut manifest = dynamic_grammar_manifest(pack, &artifact);
        manifest["source_commit"] = model.source_commit.clone().into();
        let fetcher = local_models::LocalFileFetcher::matching_sources(
            [local_models::ImportSource::artifact(&artifact)],
            &[dynamic.path.to_path_buf()],
            cancel,
        )?;
        progress(InstallProgress {
            stage: "verify",
            downloaded: artifact.size,
            total: artifact.size,
        });
        let result = local_models::install_files_with(
            &root(state_root),
            &downloads,
            pack.id(),
            std::slice::from_ref(&artifact),
            &manifest,
            &[],
            &fetcher,
            &mut |_| {},
            cancel,
        );
        return result.inspect(|_| {
            progress(InstallProgress {
                stage: "done",
                downloaded: artifact.size,
                total: artifact.size,
            });
        });
    }
    if let Some(result) =
        install_from_dictionary_updates(state_root, &downloads, pack, progress, cancel)
    {
        return result;
    }
    if let Some(archive) = pack.archive() {
        return local_models::install_archive_members(
            &root(state_root),
            &downloads,
            pack.id(),
            &archive.archive,
            &archive.members,
            &pack.set().artifacts,
            &pack.manifest(),
            &download_prefixes(mirrors),
            progress,
            cancel,
        );
    }
    local_models::install_files(
        &root(state_root),
        &downloads,
        pack.id(),
        &pack.set().artifacts,
        &pack.manifest(),
        &download_prefixes(mirrors),
        progress,
        cancel,
    )
}

/// 发布包不带的日文词典和五笔码表（[`ResourcePack::Japanese`]、[`ResourcePack::Wubi`]）在词库更新下载过的代次里已有同样的字节时，从那里复制安装，不联网（见 [`crate::dictionary_updates::generation_copy`]）。安装包换了词库锁之后，已装的资源包过期、上一次自动更新的代次也失效，而那个代次里往往正是新锁要的码表，这样五笔用户不必再下载一遍近百 MB。
///
/// 这一组的每个文件都找到才这样装，返回安装的结果；缺任何一个、查找时读不了文件或复制没成功，返回 `None`，照常联网下载。取消照常报 [`LocalModelError::Cancelled`]。
fn install_from_dictionary_updates(
    state_root: &Path,
    downloads: &Path,
    pack: ResourcePack,
    progress: &mut dyn FnMut(InstallProgress),
    cancel: &AtomicBool,
) -> Option<Result<PathBuf, LocalModelError>> {
    if !matches!(pack, ResourcePack::Japanese | ResourcePack::Wubi) {
        return None;
    }
    install_from_generation_copies(
        state_root,
        downloads,
        pack.id(),
        &pack.set().artifacts,
        &pack.manifest(),
        progress,
        cancel,
    )
}

/// [`install_from_dictionary_updates`] 的查找和复制，不限定资源包。复制时找到的文件读不了也返回 `None`：词库更新检查会回收用不上的旧版本（见 [`crate::dictionary_updates`] 的 `remove_old_versions`），找到的那个代次可能在查找之后、复制之前被删掉，这时照常联网下载，不让安装失败。
fn install_from_generation_copies(
    state_root: &Path,
    downloads: &Path,
    id: &str,
    artifacts: &[crate::resources::Artifact],
    manifest: &Value,
    progress: &mut dyn FnMut(InstallProgress),
    cancel: &AtomicBool,
) -> Option<Result<PathBuf, LocalModelError>> {
    let mut files = Vec::with_capacity(artifacts.len());
    for artifact in artifacts {
        match crate::dictionary_updates::generation_copy(state_root, artifact, cancel) {
            Ok(Some(path)) => files.push(path),
            Ok(None) => return None,
            Err(LocalModelError::Cancelled) => return Some(Err(LocalModelError::Cancelled)),
            Err(_) => return None,
        }
    }
    let fetcher = match local_models::LocalFileFetcher::matching_sources(
        artifacts.iter().map(local_models::ImportSource::artifact),
        &files,
        cancel,
    ) {
        Ok(fetcher) => fetcher,
        Err(LocalModelError::Cancelled) => return Some(Err(LocalModelError::Cancelled)),
        Err(_) => return None,
    };
    match local_models::install_files_with(
        &root(state_root),
        downloads,
        id,
        artifacts,
        manifest,
        &[],
        &fetcher,
        progress,
        cancel,
    ) {
        Err(LocalModelError::Cancelled) => Some(Err(LocalModelError::Cancelled)),
        // 词库更新检查可能在扫描后回收匹配的代次；这时让调用方改走联网下载。
        Err(_) => None,
        result => Some(result),
    }
}

/// 用用户自己下载好的文件安装一个资源包，不联网，替换旧安装。阻塞调用，不要放在 UI 线程。
///
/// 与模型的 [`local_models::import`] 相同：固定资源按锁文件长度和 SHA-256 选择；万象 LTS 按 `.gram` 格式选择并在安装时记录实际摘要。找到后走与下载完全相同的暂存和整体发布，所以文件不对时什么也不会装上。进度里的下载阶段报成 `import`；缺文件报 [`LocalModelError::MissingImportFile`]，读不出来报 [`LocalModelError::UnreadableImportFile`]。
pub fn import(
    state_root: &Path,
    pack: ResourcePack,
    files: &[PathBuf],
    progress: &mut dyn FnMut(InstallProgress),
    cancel: &AtomicBool,
) -> Result<PathBuf, LocalModelError> {
    if !pack.pinned() {
        return Err(LocalModelError::UnknownModel);
    }
    if pack == ResourcePack::GrammarWanxiang {
        let source = files
            .iter()
            .find(|path| valid_gram_file(path))
            .ok_or_else(|| LocalModelError::MissingImportFile(WANXIANG_GRAMMAR_FILE.to_owned()))?;
        let mut input = crate::storage::open_private_file_in(source)?;
        let mut hash = Sha256::new();
        let mut buffer = [0u8; 8192];
        let mut size = 0u64;
        loop {
            if cancel.load(Ordering::Relaxed) {
                return Err(LocalModelError::Cancelled);
            }
            let read = input.read(&mut buffer)?;
            if read == 0 {
                break;
            }
            size += read as u64;
            hash.update(&buffer[..read]);
        }
        let artifact = crate::resources::Artifact {
            name: WANXIANG_GRAMMAR_FILE.to_owned(),
            url: pack.set().artifacts[0].url.clone(),
            sha256: hex::encode(hash.finalize()),
            size,
        };
        let manifest = dynamic_grammar_manifest(pack, &artifact);
        let fetcher = local_models::LocalFileFetcher::matching_sources(
            [local_models::ImportSource::artifact(&artifact)],
            std::slice::from_ref(source),
            cancel,
        )?;
        let mut report = |event: InstallProgress| {
            progress(InstallProgress {
                stage: if event.stage == "download" {
                    "import"
                } else {
                    event.stage
                },
                ..event
            })
        };
        let result = local_models::install_files_with(
            &root(state_root),
            &root(state_root),
            pack.id(),
            std::slice::from_ref(&artifact),
            &manifest,
            &[],
            &fetcher,
            &mut report,
            cancel,
        );
        return local_models::imported(result);
    }
    // 有归档的资源包只认那个归档；其余的按接受的每一版依次找所选文件，第一版就是下载用的那一版（本地翻译模型还接受上游其他提交里的同名文件，见 `accepted_sets`）。
    let (set, fetcher) = match pack.archive() {
        Some(archive) => (
            pack.set(),
            local_models::LocalFileFetcher::matching_sources(
                [local_models::ImportSource::artifact(&archive.archive)],
                files,
                cancel,
            )?,
        ),
        None => import_source(pack.accepted_sets(), files, cancel)?,
    };
    let mut report = |event: InstallProgress| {
        progress(InstallProgress {
            stage: if event.stage == "download" {
                "import"
            } else {
                event.stage
            },
            ..event
        })
    };
    let result = match pack.archive() {
        Some(archive) => local_models::install_archive_members_with(
            &root(state_root),
            &root(state_root),
            pack.id(),
            &archive.archive,
            &archive.members,
            &pack.set().artifacts,
            &pack.manifest(),
            &[],
            &fetcher,
            &mut report,
            cancel,
        ),
        None => local_models::install_files_with(
            &root(state_root),
            &root(state_root),
            pack.id(),
            &set.artifacts,
            &pack.manifest_for(set),
            &[],
            &fetcher,
            &mut report,
            cancel,
        ),
    };
    local_models::imported(result)
}

/// `manifest` 记录的文件 (名字, SHA-256, 长度) 集合与 `sets` 里哪一版相同；不看资源包 id、URL 和 `source_commit`。
fn matching_set_in<'s>(sets: &'s [ResourceSet], manifest: &Value) -> Option<&'s ResourceSet> {
    let mut installed = manifest
        .get("artifacts")?
        .as_array()?
        .iter()
        .map(|artifact| {
            Some((
                artifact.get("name")?.as_str()?,
                artifact.get("sha256")?.as_str()?.to_ascii_lowercase(),
                artifact.get("size")?.as_u64()?,
            ))
        })
        .collect::<Option<Vec<_>>>()?;
    installed.sort_unstable();
    sets.iter().find(|set| {
        let mut pinned = set
            .artifacts
            .iter()
            .map(|artifact| {
                (
                    artifact.name.as_str(),
                    artifact.sha256.to_ascii_lowercase(),
                    artifact.size,
                )
            })
            .collect::<Vec<_>>();
        pinned.sort_unstable();
        installed == pinned
    })
}

/// 在接受的几版（第一版是下载用的那一版）里依次找所选文件对得上的那一版，返回这一版和取文件的方式。长度对不上一版时看下一版；都对不上时报第一版缺哪个文件，长度对上了而摘要不对、读不出来或取消时直接报错。
fn import_source<'s>(
    sets: &'s [ResourceSet],
    files: &[PathBuf],
    cancel: &AtomicBool,
) -> Result<(&'s ResourceSet, local_models::LocalFileFetcher), LocalModelError> {
    let mut missing = None;
    for set in sets {
        match local_models::LocalFileFetcher::matching_sources(
            set.artifacts
                .iter()
                .map(local_models::ImportSource::artifact),
            files,
            cancel,
        ) {
            Ok(fetcher) => return Ok((set, fetcher)),
            Err(error @ LocalModelError::MissingImportFile(_)) => {
                missing.get_or_insert(error);
            }
            Err(error) => return Err(error),
        }
    }
    Err(missing.unwrap_or(LocalModelError::UnknownModel))
}

/// 把本机已有的一组文件收编为已安装的资源包，不重新下载：升级前的发布包解压在 `source_dir`（比如 Android 的 `files/bootstrap/resources`）里的日文词典或语言词库，新版本不再随包带它们时用这一步保住。
///
/// 只取 `source_dir` 里属于该资源包的文件，同文件系统内改名移进暂存目录（不复制），在暂存目录里按编译进来的锁文件核对长度和 SHA-256，写入 `msime-model.json` 后整体发布到 `<state_root>/resource-packs/<id>`。任何一步失败都把已移走的文件改名放回 `source_dir`，什么也不发布，调用方照常改走下载。`source_dir` 和 `state_root` 不在同一个文件系统时改名失败，同样放回并报错。进程在改名之后、发布之前被杀时，文件留在暂存目录里；下一次收编或安装这个包时先按暂存目录里的来源记录把它们放回 `source_dir`，再照常进行。
///
/// 同一组字节已经安装好时（判断标准同 [`ResourcePack::manifest_matches`]）不碰 `source_dir`，直接返回已安装的目录。阻塞调用，要哈希整组文件（日文词典约 66 MB），不要放在 UI 线程。
pub fn adopt(
    state_root: &Path,
    pack: ResourcePack,
    source_dir: &Path,
) -> Result<PathBuf, LocalModelError> {
    if !pack.pinned() {
        return Err(LocalModelError::UnknownModel);
    }
    if !resource_root_is_safe(state_root) {
        return Err(LocalModelError::InvalidRoot);
    }
    if let Some(directory) = published_directory(state_root, pack) {
        let installed = local_models::installed_manifest(&root(state_root), pack.id())
            .is_some_and(|manifest| pack.manifest_matches(&manifest));
        if installed && artifacts_are_regular_files(&directory, pack) {
            return Ok(directory);
        }
    }
    if pack == ResourcePack::GrammarWanxiang {
        local_models::check_root(source_dir)?;
        let source = source_dir.join(WANXIANG_GRAMMAR_FILE);
        if !valid_gram_file(&source) {
            return Err(LocalModelError::MissingFile(
                WANXIANG_GRAMMAR_FILE.to_owned(),
            ));
        }
        let mut input = crate::storage::open_private_file_in(&source)?;
        let mut hash = Sha256::new();
        let mut buffer = [0u8; 8192];
        let mut size = 0u64;
        loop {
            let read = input.read(&mut buffer)?;
            if read == 0 {
                break;
            }
            size += read as u64;
            hash.update(&buffer[..read]);
        }
        let artifact = crate::resources::Artifact {
            name: WANXIANG_GRAMMAR_FILE.to_owned(),
            url: pack.set().artifacts[0].url.clone(),
            sha256: hex::encode(hash.finalize()),
            size,
        };
        let manifest = dynamic_grammar_manifest(pack, &artifact);
        return local_models::adopt_files(
            &root(state_root),
            pack.id(),
            std::slice::from_ref(&artifact),
            &manifest,
            source_dir,
        );
    }
    let manifest = pack.manifest();
    debug_assert!(pack.manifest_matches(&manifest));
    local_models::adopt_files(
        &root(state_root),
        pack.id(),
        &pack.set().artifacts,
        &manifest,
        source_dir,
    )
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn embedded_grammar_catalog_is_strict_and_matches_pinned_models() {
        let catalog: GrammarCatalog = serde_json::from_str(EMBEDDED_GRAMMAR_CATALOG).unwrap();
        validate_grammar_catalog(&catalog).unwrap();
        assert_eq!(catalog.models.len(), 3);
        assert_eq!(
            select_grammar_models(
                &catalog,
                msime_client_core::preferences::UpdateChannel::Beta
            )
            .len(),
            3
        );
        let mut channels = catalog;
        let mut beta = channels.models[0].clone();
        beta.channel = "beta".into();
        beta.source_commit = "b".repeat(40);
        channels.models.push(beta);
        validate_grammar_catalog(&channels).unwrap();
        let selected = select_grammar_models(
            &channels,
            msime_client_core::preferences::UpdateChannel::Beta,
        );
        assert_eq!(selected.len(), 3);
        assert_eq!(selected[0].source_commit, "b".repeat(40));

        let mut invalid = channels.clone();
        invalid.models[0].artifact.name = "../other.gram".into();
        assert!(validate_grammar_catalog(&invalid).is_err());
        let mut invalid = channels.clone();
        invalid.models[0].artifact.url = "http://example.invalid/model.gram".into();
        assert!(validate_grammar_catalog(&invalid).is_err());
        // 目录被改坏时不能把下载指向上游 Release 以外的地方，包括别的主机、同主机的别的仓库、借 `..` 折叠跳出路径和换掉文件名。
        let wanxiang = channels.models[0].artifact.url.clone();
        let name = channels.models[0].artifact.name.clone();
        for url in [
            format!("https://example.invalid/LTS/{name}"),
            format!("https://github.com/someone/rime-wanxiang-data/releases/download/LTS/{name}"),
            format!("https://github.com/lotem/rime-octagram-data/releases/download/20260712/{name}"),
            format!("https://github.com/amzxyz/rime-wanxiang-data/releases/download/../../../../evil/x/releases/download/LTS/{name}"),
            format!("https://github.com/amzxyz/rime-wanxiang-data/releases/download/../{name}"),
            format!("https://github.com/amzxyz/rime-wanxiang-data/releases/download/LTS/{name}?x=1"),
            format!("https://github.com/amzxyz/rime-wanxiang-data/releases/download/LTS/x/{name}"),
            "https://github.com/amzxyz/rime-wanxiang-data/releases/download/LTS/other.gram".into(),
        ] {
            let mut invalid = channels.clone();
            invalid.models[0].artifact.url = url.clone();
            assert!(validate_grammar_catalog(&invalid).is_err(), "{url}");
        }
        let mut retagged = channels.clone();
        retagged.models[0].artifact.url = wanxiang.replace("/LTS/", "/v2026.11.01/");
        validate_grammar_catalog(&retagged).unwrap();
        let mut invalid = channels;
        invalid.models.push(invalid.models[0].clone());
        assert!(validate_grammar_catalog(&invalid).is_err());
    }

    #[test]
    fn wanxiang_accepts_a_replaced_release_asset_but_other_models_do_not() {
        let catalog: GrammarCatalog = serde_json::from_str(EMBEDDED_GRAMMAR_CATALOG).unwrap();
        let wanxiang = &catalog.models[0].artifact;
        let mut replaced = wanxiang.clone();
        replaced.sha256 = "a".repeat(64);
        replaced.size += 1;
        assert!(dynamic_artifact_matches_catalog(
            ResourcePack::GrammarWanxiang,
            &replaced,
            wanxiang,
        ));

        let baguwen = &catalog.models[1].artifact;
        let mut changed = baguwen.clone();
        changed.sha256 = "b".repeat(64);
        assert!(!dynamic_artifact_matches_catalog(
            ResourcePack::GrammarBaguwen,
            &changed,
            baguwen,
        ));
        assert!(dynamic_artifact_matches_catalog(
            ResourcePack::GrammarBaguwen,
            baguwen,
            baguwen,
        ));
    }

    /// 国内网络常常连不上 raw.githubusercontent.com。读不到在线目录时，没装过的模型改用编译进来的锁文件安装，三个可下载的语法模型都要能从中找到，地址、长度、摘要和上游提交与锁文件一致；读得到时照用在线目录。
    #[test]
    fn grammar_install_falls_back_to_lock_when_catalog_unavailable() {
        use msime_client_core::preferences::UpdateChannel;
        let packs = [
            ResourcePack::GrammarWanxiang,
            ResourcePack::GrammarBaguwen,
            ResourcePack::GrammarBaguwenCompact,
        ];
        for channel in [
            UpdateChannel::Stable,
            UpdateChannel::Beta,
            UpdateChannel::Nightly,
        ] {
            let catalog = grammar_catalog_for_install(
                Err(LocalModelError::Network("connection refused".into())),
                ResourcePack::GrammarWanxiang,
                None,
            )
            .unwrap();
            validate_grammar_catalog(&catalog).unwrap();
            let selected = select_grammar_models(&catalog, channel);
            assert_eq!(selected.len(), 3);
            for pack in packs {
                let model = selected
                    .iter()
                    .find(|model| format!("grammar-model-{}", model.id) == pack.id())
                    .unwrap_or_else(|| panic!("{} missing from fallback", pack.id()));
                let locked = &pack.set().artifacts[0];
                assert_eq!(model.source_commit, pack.set().source_commit);
                assert_eq!(model.artifact.name, locked.name);
                assert_eq!(model.artifact.url, locked.url);
                assert_eq!(model.artifact.sha256, locked.sha256);
                assert_eq!(model.artifact.size, locked.size);
            }
        }

        let mut fetched: GrammarCatalog = serde_json::from_str(EMBEDDED_GRAMMAR_CATALOG).unwrap();
        fetched.models[0].source_commit = "b".repeat(40);
        let catalog = grammar_catalog_for_install(
            Ok(fetched),
            ResourcePack::GrammarWanxiang,
            Some(&"c".repeat(64)),
        )
        .unwrap();
        assert_eq!(catalog.models[0].source_commit, "b".repeat(40));
    }

    /// 「下载更新」和首次下载走同一个安装入口。已经装着和锁文件不同的版本（例如从更新过的在线目录装的）时，读不到目录不能退回锁文件，否则会悄悄换回锁文件里的旧版本还报成功；装着的正是锁文件那份字节时退回只是原样重装，可以放行。
    #[test]
    fn grammar_install_lock_fallback_never_replaces_a_different_installed_version() {
        for pack in [
            ResourcePack::GrammarWanxiang,
            ResourcePack::GrammarBaguwen,
            ResourcePack::GrammarBaguwenCompact,
        ] {
            let locked = pack.set().artifacts[0].sha256.clone();
            let error = grammar_catalog_for_install(
                Err(LocalModelError::Network("connection refused".into())),
                pack,
                Some(&"c".repeat(64)),
            )
            .unwrap_err();
            assert!(matches!(error, LocalModelError::Network(_)), "{error:?}");
            grammar_catalog_for_install(
                Err(LocalModelError::Network("connection refused".into())),
                pack,
                Some(&locked.to_ascii_uppercase()),
            )
            .unwrap();
        }
    }

    /// 伪造一个已发布的资源包目录：所有文件加上当前的 `msime-model.json`。
    fn publish_fake(state_root: &Path, pack: ResourcePack) -> PathBuf {
        let directory = root(state_root).join(pack.id());
        fs::create_dir_all(&directory).unwrap();
        for artifact in &pack.set().artifacts {
            fs::write(directory.join(&artifact.name), b"bytes").unwrap();
        }
        fs::write(
            directory.join(MANIFEST_FILE),
            serde_json::to_vec(&pack.manifest()).unwrap(),
        )
        .unwrap();
        directory
    }

    #[test]
    fn remove_only_published_packs_and_keep_unpublished_files() {
        let dir = tempfile::tempdir().unwrap();
        let pack = ResourcePack::GrammarBaguwenCompact;
        assert!(!remove(dir.path(), pack).unwrap());
        let published = publish_fake(dir.path(), pack);
        assert!(remove(dir.path(), pack).unwrap());
        assert!(!published.exists());
        fs::create_dir_all(&published).unwrap();
        fs::write(published.join("synthetic.txt"), b"keep").unwrap();
        assert!(!remove(dir.path(), pack).unwrap());
        assert!(published.join("synthetic.txt").exists());
    }

    #[cfg(unix)]
    #[test]
    fn remove_does_not_follow_pack_or_root_symlinks() {
        use msime_path_trust::untrusted_symlink as symlink;
        let dir = tempfile::tempdir().unwrap();
        let outside = tempfile::tempdir().unwrap();
        let pack = ResourcePack::GrammarBaguwenCompact;
        let published = publish_fake(outside.path(), pack);
        fs::create_dir_all(root(dir.path())).unwrap();
        symlink(&published, root(dir.path()).join(pack.id())).unwrap();
        assert!(!remove(dir.path(), pack).unwrap());
        assert!(published.exists());
        // 删除流程会保留安装锁；根目录链接用独立目录验证，不能把锁当作泄漏清除。
        let linked_root = tempfile::tempdir().unwrap();
        symlink(root(outside.path()), root(linked_root.path())).unwrap();
        assert!(!remove(linked_root.path(), pack).unwrap());
        assert!(published.exists());
    }

    /// 锁文件没有固定产物的资源包（白霜语法模型永远如此，OCR 模块发布前也是）不列出、不导入、不校验，也不创建资源包目录。
    #[test]
    fn an_unpinned_pack_cannot_be_listed_imported_or_verified() {
        let pack = ResourcePack::GrammarBaishuang;
        assert!(!pack.pinned());
        let dir = tempfile::tempdir().unwrap();
        assert!(ResourcePack::from_id(pack.id()).is_none());
        assert!(!list(dir.path()).iter().any(|entry| entry.id == pack.id()));
        assert!(matches!(
            verify_installed(dir.path(), pack),
            Err(LocalModelError::UnknownModel)
        ));
        assert!(matches!(
            import(dir.path(), pack, &[], &mut |_| {}, &AtomicBool::new(false)),
            Err(LocalModelError::UnknownModel)
        ));
        assert!(!root(dir.path()).exists());
    }

    /// 已发布的 OCR 模块固定在本仓库 `ocr-module-android-v1` 标签下的唯一一个 APK：列出供手动导入，但不提供自动下载；导入只接受锁文件里的完整字节，长度对而摘要不对的文件什么也不发布。
    #[test]
    fn the_published_ocr_module_is_offered_for_manual_import_only() {
        let pack = ResourcePack::AndroidOcrModule;
        assert!(pack.pinned());
        assert_eq!(ResourcePack::from_id(pack.id()), Some(pack));
        let artifacts = pack.import_artifacts();
        assert_eq!(artifacts.len(), 1);
        let module = &artifacts[0];
        assert_eq!(module.name, ANDROID_OCR_MODULE_FILE);
        assert_eq!(
            module.url,
            format!(
                "https://github.com/metasequoiaime/msime/releases/download/ocr-module-android-v1/{ANDROID_OCR_MODULE_FILE}"
            )
        );
        assert!(crate::is_lower_hex(&module.sha256, 64));
        assert!(module.size > 0 && module.size <= 128 * 1024 * 1024);
        assert!(crate::is_lower_hex(&pack.set().source_commit, 40));
        assert_eq!(pack.size(), module.size);
        assert!(pack.archive().is_none() && pack.schemes().is_empty());

        let state = tempfile::tempdir().unwrap();
        let listed = list(state.path())
            .into_iter()
            .find(|status| status.id == pack.id())
            .unwrap();
        assert_eq!(listed.state, PackState::Missing);
        assert_eq!(listed.import_files.len(), 1);
        assert_eq!(listed.import_files[0].name, module.name);
        assert_eq!(listed.import_files[0].url, module.url);
        assert_eq!(listed.import_files[0].size, module.size);

        let cancel = AtomicBool::new(false);
        assert!(matches!(
            install(state.path(), pack, &[], &mut |_| {}, &cancel),
            Err(LocalModelError::UnknownModel)
        ));
        assert!(matches!(
            verify_installed(state.path(), pack),
            Err(LocalModelError::InvalidRoot)
        ));
        assert!(matches!(
            import(state.path(), pack, &[], &mut |_| {}, &cancel),
            Err(LocalModelError::MissingImportFile(name)) if name == ANDROID_OCR_MODULE_FILE
        ));
        let picked = tempfile::tempdir().unwrap();
        let forged = picked.path().join("download.apk");
        fs::File::create(&forged)
            .unwrap()
            .set_len(module.size)
            .unwrap();
        let error = import(state.path(), pack, &[forged], &mut |_| {}, &cancel).unwrap_err();
        assert!(
            matches!(error, LocalModelError::ChecksumMismatch(_)),
            "{error:?}"
        );
        assert!(published_directory(state.path(), pack).is_none());
        assert!(matches!(
            verify_installed(state.path(), pack),
            Err(LocalModelError::InvalidRoot)
        ));
    }

    fn synthetic_executable_set() -> ResourceSet {
        ResourceSet {
            source_commit: "a".repeat(40),
            artifacts: vec![crate::resources::Artifact {
                name: ANDROID_OCR_MODULE_FILE.to_owned(),
                url: "https://example.test/synthetic.apk".to_owned(),
                size: 9,
                sha256: hex::encode(Sha256::digest(b"synthetic")),
            }],
        }
    }

    #[test]
    fn executable_verification_reads_bytes_instead_of_trusting_manifest() {
        let dir = tempfile::tempdir().unwrap();
        let set = synthetic_executable_set();
        let path = dir.path().join(ANDROID_OCR_MODULE_FILE);
        fs::write(&path, b"synthetic").unwrap();
        verify_artifacts(dir.path(), &set).unwrap();
        // 长度相同的篡改也必须失败，不能只看长度或安装清单。
        fs::write(&path, b"tampered!").unwrap();
        assert!(verify_artifacts(dir.path(), &set).is_err());
        fs::write(&path, b"synthetic-extra").unwrap();
        assert!(verify_artifacts(dir.path(), &set).is_err());
        fs::write(&path, b"short").unwrap();
        assert!(verify_artifacts(dir.path(), &set).is_err());
    }

    #[test]
    fn wanxiang_format_validation_accepts_a_bounded_gram_and_rejects_bad_headers() {
        let dir = tempfile::tempdir().unwrap();
        let path = dir.path().join(WANXIANG_GRAMMAR_FILE);
        let mut bytes = vec![0u8; GRAMMAR_HEADER_BYTES + 4];
        bytes[..GRAMMAR_MAGIC.len()].copy_from_slice(GRAMMAR_MAGIC);
        bytes[36..40].copy_from_slice(&1u32.to_le_bytes());
        bytes[40..44].copy_from_slice(&0i32.to_le_bytes());
        fs::write(&path, &bytes).unwrap();
        assert!(valid_gram_file(&path));

        bytes[0] = b'X';
        fs::write(&path, &bytes).unwrap();
        assert!(!valid_gram_file(&path));

        bytes[..GRAMMAR_MAGIC.len()].copy_from_slice(GRAMMAR_MAGIC);
        bytes[36..40].copy_from_slice(&(GRAMMAR_MAX_UNITS as u32 + 1).to_le_bytes());
        fs::write(&path, &bytes).unwrap();
        assert!(!valid_gram_file(&path));
    }

    #[test]
    fn wanxiang_status_uses_format_instead_of_the_old_lock_digest() {
        let state = tempfile::tempdir().unwrap();
        let pack = ResourcePack::GrammarWanxiang;
        let directory = root(state.path()).join(pack.id());
        fs::create_dir_all(&directory).unwrap();
        let mut bytes = vec![0u8; GRAMMAR_HEADER_BYTES + 4];
        bytes[..GRAMMAR_MAGIC.len()].copy_from_slice(GRAMMAR_MAGIC);
        bytes[36..40].copy_from_slice(&1u32.to_le_bytes());
        bytes[40..44].copy_from_slice(&0i32.to_le_bytes());
        let file = directory.join(WANXIANG_GRAMMAR_FILE);
        fs::write(&file, &bytes).unwrap();
        let artifact = crate::resources::Artifact {
            name: WANXIANG_GRAMMAR_FILE.to_owned(),
            url: pack.set().artifacts[0].url.clone(),
            sha256: hex::encode(Sha256::digest(&bytes)),
            size: bytes.len() as u64,
        };
        fs::write(
            directory.join(MANIFEST_FILE),
            serde_json::to_vec(&dynamic_grammar_manifest(pack, &artifact)).unwrap(),
        )
        .unwrap();
        assert_eq!(
            list(state.path())
                .into_iter()
                .find(|status| status.id == pack.id())
                .unwrap()
                .state,
            PackState::Installed
        );
        bytes[0] = b'X';
        fs::write(&file, bytes).unwrap();
        assert_eq!(
            list(state.path())
                .into_iter()
                .find(|status| status.id == pack.id())
                .unwrap()
                .state,
            PackState::Outdated
        );
        assert_eq!(
            installed_file(state.path(), pack, WANXIANG_GRAMMAR_FILE),
            None
        );
    }

    #[test]
    fn wanxiang_import_updates_changed_bytes_and_preserves_install_on_failure() {
        let state = tempfile::tempdir().unwrap();
        let picked = tempfile::tempdir().unwrap();
        let source = picked.path().join("synthetic.gram");
        let pack = ResourcePack::GrammarWanxiang;
        let cancel = AtomicBool::new(false);
        let mut bytes = vec![0u8; GRAMMAR_HEADER_BYTES + 4];
        bytes[..GRAMMAR_MAGIC.len()].copy_from_slice(GRAMMAR_MAGIC);
        bytes[36..40].copy_from_slice(&1u32.to_le_bytes());
        bytes[40..44].copy_from_slice(&0i32.to_le_bytes());
        for revision in [1, 2] {
            bytes[20] = revision;
            fs::write(&source, &bytes).unwrap();
            let installed = import(
                state.path(),
                pack,
                std::slice::from_ref(&source),
                &mut |_| {},
                &cancel,
            )
            .unwrap();
            assert_eq!(
                fs::read(installed.join(WANXIANG_GRAMMAR_FILE)).unwrap(),
                bytes
            );
            let manifest =
                local_models::installed_manifest(&root(state.path()), pack.id()).unwrap();
            assert_eq!(manifest["artifacts"][0]["size"], bytes.len());
            assert_eq!(
                manifest["artifacts"][0]["sha256"],
                hex::encode(Sha256::digest(&bytes))
            );
        }
        fs::write(&source, b"synthetic invalid response").unwrap();
        assert!(import(state.path(), pack, &[source], &mut |_| {}, &cancel,).is_err());
        let installed = verify_installed(state.path(), pack).unwrap();
        assert_eq!(
            fs::read(installed.join(WANXIANG_GRAMMAR_FILE)).unwrap(),
            bytes
        );
        assert_eq!(
            adopt(state.path(), pack, &picked.path().join("missing")).unwrap(),
            installed
        );
    }

    #[cfg(unix)]
    #[test]
    fn executable_verification_rejects_file_and_parent_symlinks() {
        use msime_path_trust::untrusted_symlink as symlink;
        let dir = tempfile::tempdir().unwrap();
        let outside = tempfile::tempdir().unwrap();
        let set = synthetic_executable_set();
        fs::write(outside.path().join(ANDROID_OCR_MODULE_FILE), b"synthetic").unwrap();
        symlink(
            outside.path().join(ANDROID_OCR_MODULE_FILE),
            dir.path().join(ANDROID_OCR_MODULE_FILE),
        )
        .unwrap();
        assert!(verify_artifacts(dir.path(), &set).is_err());
        let parent = dir.path().join("linked");
        symlink(outside.path(), &parent).unwrap();
        assert!(verify_artifacts(&parent, &set).is_err());
    }

    #[test]
    fn every_pack_set_validates() {
        for pack in ResourcePack::available() {
            pack.set().validate().unwrap();
            assert!(pack.size() > 0, "{}", pack.id());
        }
    }

    #[test]
    fn the_language_pack_offers_exactly_the_schemes_whose_dictionary_is_pinned() {
        let pinned: Vec<&str> = ResourcePack::LanguageDictionaries
            .set()
            .artifacts
            .iter()
            .filter_map(|artifact| artifact.name.strip_prefix("msime-")?.strip_suffix(".db"))
            .collect();
        assert_eq!(ResourcePack::LanguageDictionaries.schemes(), pinned);
        assert!(pinned.contains(&"cantonese") && pinned.contains(&"zhuyin"));
    }

    #[test]
    fn the_rerank_model_pack_is_the_small_model_of_the_rerank_lock() {
        let lock: Value = serde_json::from_str(RERANK_MODEL_LOCK).unwrap();
        let small = lock["models"]
            .as_array()
            .unwrap()
            .iter()
            .find(|model| model["directory"] == "rerank-model-small")
            .unwrap();
        let pack = ResourcePack::RerankModelSmall;
        assert_eq!(pack.id(), "rerank-model-small");
        assert_eq!(ResourcePack::from_id("rerank-model-small"), Some(pack));
        assert!(pack.schemes().is_empty());
        let set = pack.set();
        assert_eq!(set.source_commit, lock["source_commit"].as_str().unwrap());
        // 装好后的文件名是 host-api 读的三个原名，下载地址、摘要和长度逐项取自锁。
        let names: Vec<&str> = set
            .artifacts
            .iter()
            .map(|artifact| artifact.name.as_str())
            .collect();
        assert_eq!(names, ["lm_step.ort", "model.json", "vocab.json"]);
        for (artifact, locked) in set
            .artifacts
            .iter()
            .zip(small["artifacts"].as_array().unwrap())
        {
            assert_eq!(artifact.name, locked["file"].as_str().unwrap());
            assert_eq!(artifact.url, locked["url"].as_str().unwrap());
            assert_eq!(artifact.sha256, locked["sha256"].as_str().unwrap());
            assert_eq!(artifact.size, locked["size"].as_u64().unwrap());
        }
        assert_eq!(
            pack.size(),
            set.artifacts
                .iter()
                .map(|artifact| artifact.size)
                .sum::<u64>()
        );
    }

    #[test]
    fn the_japanese_pack_is_exactly_the_desktop_lock_subset() {
        let desktop: ResourceSet = serde_json::from_str(DESKTOP_LOCK).unwrap();
        let japanese = ResourcePack::Japanese.set();
        assert_eq!(japanese.source_commit, desktop.source_commit);
        assert_eq!(japanese.artifacts.len(), ON_DEMAND_JAPANESE_ARTIFACTS.len());
        for artifact in &japanese.artifacts {
            assert!(ON_DEMAND_JAPANESE_ARTIFACTS.contains(&artifact.name.as_str()));
            let locked = desktop
                .artifacts
                .iter()
                .find(|locked| locked.name == artifact.name)
                .unwrap();
            assert_eq!(
                (&artifact.url, &artifact.sha256, artifact.size),
                (&locked.url, &locked.sha256, locked.size)
            );
        }
        let wubi = ResourcePack::Wubi.set();
        assert_eq!(wubi.source_commit, desktop.source_commit);
        assert_eq!(wubi.artifacts.len(), 1);
        let locked = desktop
            .artifacts
            .iter()
            .find(|locked| locked.name == ON_DEMAND_WUBI_ARTIFACTS[0])
            .unwrap();
        assert_eq!(
            (
                &wubi.artifacts[0].name,
                &wubi.artifacts[0].sha256,
                wubi.artifacts[0].size
            ),
            (&locked.name, &locked.sha256, locked.size)
        );
        assert_eq!(ResourcePack::Wubi.schemes(), ["wubi"]);
        assert!(ResourcePack::Wubi.archive().is_none());
        assert_eq!(ResourcePack::LanguageDictionaries.set().artifacts.len(), 6);
        assert_eq!(ResourcePack::Handwriting.set().artifacts.len(), 2);
        assert_eq!(ResourcePack::SettledModel.set().artifacts.len(), 1);
        assert_eq!(
            ResourcePack::SettledModel.set().artifacts[0].name,
            "sentence-model-desktop.safetensors"
        );
        assert!(ResourcePack::SettledModel.schemes().is_empty());
    }

    /// 离线释义包就是 `offline-glosses.lock.json` 固定的那七个文件：六种语言的词典加上必须随它们分发的 NOTICE。
    #[test]
    fn the_offline_glosses_pack_is_the_pinned_lock() {
        let lock: Value = serde_json::from_str(OFFLINE_GLOSSES_LOCK).unwrap();
        let pack = ResourcePack::OfflineGlosses;
        let names: Vec<&str> = pack
            .set()
            .artifacts
            .iter()
            .map(|artifact| artifact.name.as_str())
            .collect();
        assert_eq!(
            names,
            [
                "zh-fr.db",
                "zh-ja.db",
                "zh-es.db",
                "zh-ru.db",
                "zh-de.db",
                "zh-ko.db",
                "offline-glosses-NOTICE.txt"
            ]
        );
        for (artifact, locked) in pack
            .set()
            .artifacts
            .iter()
            .zip(lock["artifacts"].as_array().unwrap())
        {
            assert_eq!(artifact.url, locked["url"].as_str().unwrap());
            assert_eq!(artifact.sha256, locked["sha256"].as_str().unwrap());
            assert_eq!(artifact.size, locked["size"].as_u64().unwrap());
        }
        assert_eq!(
            pack.set().source_commit,
            lock["input"]["source_revision"].as_str().unwrap()
        );
        assert!(pack.archive().is_none());
        assert!(pack.schemes().is_empty());
    }

    /// Android 音标包只能安装 ECDICT 锁定的数据库和许可声明，不能由调用者替换下载清单。
    #[test]
    fn the_pronunciations_pack_is_the_pinned_lock() {
        let lock: Value = serde_json::from_str(PRONUNCIATIONS_LOCK).unwrap();
        let pack = ResourcePack::Pronunciations;
        assert_eq!(pack.id(), "pronunciations");
        assert_eq!(ResourcePack::from_id(pack.id()), Some(pack));
        assert_eq!(
            pack.set().source_commit,
            lock["source_commit"].as_str().unwrap()
        );
        let names: Vec<&str> = pack
            .set()
            .artifacts
            .iter()
            .map(|artifact| artifact.name.as_str())
            .collect();
        assert_eq!(names, ["en-phonetic.db", "pronunciations-NOTICE.txt"]);
        for (artifact, locked) in pack
            .set()
            .artifacts
            .iter()
            .zip(lock["built"].as_array().unwrap())
        {
            assert_eq!(artifact.url, locked["url"].as_str().unwrap());
            assert_eq!(artifact.sha256, locked["sha256"].as_str().unwrap());
            assert_eq!(artifact.size, locked["size"].as_u64().unwrap());
        }
        assert!(pack.archive().is_none());
        assert!(pack.schemes().is_empty());
    }

    /// 外语读音包就是 `target-pronunciations.lock.json` 的 `built`：六种语言的读音表加上必须随它们分发的 NOTICE；过滤后的 dump 只给构建复现，不下载。
    #[test]
    fn the_target_pronunciations_pack_is_the_pinned_lock() {
        let lock: Value = serde_json::from_str(TARGET_PRONUNCIATIONS_LOCK).unwrap();
        let pack = ResourcePack::TargetPronunciations;
        assert_eq!(pack.id(), "target-pronunciations");
        assert_eq!(ResourcePack::from_id(pack.id()), Some(pack));
        assert_eq!(
            pack.set().source_commit,
            lock["source_revision"].as_str().unwrap()
        );
        let names: Vec<&str> = pack
            .set()
            .artifacts
            .iter()
            .map(|artifact| artifact.name.as_str())
            .collect();
        assert_eq!(
            names,
            [
                "fr-phonetic.db",
                "ja-phonetic.db",
                "es-phonetic.db",
                "ru-phonetic.db",
                "de-phonetic.db",
                "ko-phonetic.db",
                "target-pronunciations-NOTICE.txt"
            ]
        );
        for (artifact, locked) in pack
            .set()
            .artifacts
            .iter()
            .zip(lock["built"].as_array().unwrap())
        {
            assert_eq!(artifact.url, locked["url"].as_str().unwrap());
            assert_eq!(artifact.sha256, locked["sha256"].as_str().unwrap());
            assert_eq!(artifact.size, locked["size"].as_u64().unwrap());
        }
        assert!(pack.archive().is_none());
        assert!(pack.schemes().is_empty());
    }

    /// 语音运行库包从 `voice-runtime.lock.json` 固定的 Android `.aar` 里取 arm64-v8a 的两个库；下载大小是整个归档。
    #[test]
    fn the_voice_runtime_pack_comes_out_of_the_pinned_android_archive() {
        let runtime: Value = serde_json::from_str(VOICE_RUNTIME_LOCK).unwrap();
        let android = &runtime["platforms"]["android"];
        let pack = ResourcePack::VoiceRuntime;
        let archive = pack.archive().unwrap();
        assert_eq!(archive.archive.name, android["name"].as_str().unwrap());
        assert_eq!(archive.archive.url, android["url"].as_str().unwrap());
        assert_eq!(archive.archive.sha256, android["sha256"].as_str().unwrap());
        assert_eq!(archive.archive.size, android["size"].as_u64().unwrap());
        assert_eq!(pack.size(), archive.archive.size);
        assert_eq!(
            pack.set().source_commit,
            runtime["source_commit"].as_str().unwrap()
        );
        assert_eq!(
            archive.members,
            [
                (
                    "jni/arm64-v8a/libonnxruntime.so".to_owned(),
                    "libonnxruntime.so".to_owned()
                ),
                (
                    "jni/arm64-v8a/libsherpa-onnx-c-api.so".to_owned(),
                    "libsherpa-onnx-c-api.so".to_owned()
                ),
            ]
        );
        let names: Vec<&str> = pack
            .set()
            .artifacts
            .iter()
            .map(|artifact| artifact.name.as_str())
            .collect();
        assert_eq!(names, ["libonnxruntime.so", "libsherpa-onnx-c-api.so"]);
        assert!(pack
            .set()
            .artifacts
            .iter()
            .all(|artifact| artifact.url == archive.archive.url && artifact.size > 0));
        assert!(pack.schemes().is_empty());
        for other in ResourcePack::ALL {
            let archived =
                other == pack || (other == ResourcePack::MacosVoiceRuntime && other.pinned());
            assert_eq!(other.archive().is_some(), archived, "{}", other.id());
        }
    }

    /// 合成的 macOS 语音运行库锁：`archive` 为假时是还没发布的样子，否则固定 `zip` 这份归档和其中的 dylib。
    fn macos_lock(archive: Option<(&[u8], &[u8])>) -> VoiceRuntimeMacosLock {
        use sha2::{Digest, Sha256};
        let runtime: Value = serde_json::from_str(VOICE_RUNTIME_LOCK).unwrap();
        let mut lock = serde_json::json!({
            "source_commit": runtime["source_commit"],
            "upstream_platform": "macos",
            "release_tag": "voice-runtime-macos-v0.0.0",
            "team_id": "ABCDE12345",
            "archive": null,
            "artifacts": [],
        });
        if let Some((zip, library)) = archive {
            lock["archive"] = serde_json::json!({
                "name": "runtime.zip",
                "url": format!("{MACOS_VOICE_RUNTIME_RELEASES}voice-runtime-macos-v0.0.0/runtime.zip"),
                "sha256": hex::encode(Sha256::digest(zip)),
                "size": zip.len(),
            });
            lock["artifacts"] = serde_json::json!([{
                "name": MACOS_VOICE_RUNTIME_LIBRARY,
                "member": MACOS_VOICE_RUNTIME_LIBRARY,
                "sha256": hex::encode(Sha256::digest(library)),
                "size": library.len(),
            }]);
        }
        serde_json::from_value(lock).unwrap()
    }

    fn zip_of(members: &[(&str, &[u8])]) -> Vec<u8> {
        use std::io::Write;
        let mut writer = zip::ZipWriter::new(std::io::Cursor::new(Vec::new()));
        let options = zip::write::SimpleFileOptions::default()
            .compression_method(zip::CompressionMethod::Deflated);
        for (name, bytes) in members {
            writer.start_file(*name, options).unwrap();
            writer.write_all(bytes).unwrap();
        }
        writer.finish().unwrap().into_inner()
    }

    /// 仓库里的 macOS 语音运行库锁能读，来源提交与上游运行库锁一致；还没发布时这个资源包不存在：认不出 id、不列出、装不上。
    #[test]
    fn the_macos_voice_runtime_pack_exists_only_once_its_archive_is_pinned() {
        let lock = macos_voice_runtime_lock();
        let runtime: Value = serde_json::from_str(VOICE_RUNTIME_LOCK).unwrap();
        assert_eq!(
            lock.source_commit,
            runtime["source_commit"].as_str().unwrap()
        );
        assert!(lock.release_tag.starts_with("voice-runtime-macos-v"));
        // 标签不能以 `macos-v` 开头：发布说明和更新检查按这个前缀找 macOS 的应用发布。
        assert!(!lock.release_tag.starts_with("macos-v"));
        let pack = ResourcePack::MacosVoiceRuntime;
        assert_eq!(pack.pinned(), lock.archive.is_some());
        assert!(pack.schemes().is_empty());
        let state = tempfile::tempdir().unwrap();
        let listed = list(state.path())
            .iter()
            .any(|status| status.id == pack.id());
        assert_eq!(listed, pack.pinned());
        assert_eq!(ResourcePack::from_id(pack.id()).is_some(), pack.pinned());
        if !pack.pinned() {
            assert!(pack.archive().is_none() && pack.set().artifacts.is_empty());
            let cancel = AtomicBool::new(false);
            assert!(matches!(
                install(state.path(), pack, &[], &mut |_| {}, &cancel),
                Err(LocalModelError::UnknownModel)
            ));
            assert!(matches!(
                import(state.path(), pack, &[], &mut |_| {}, &cancel),
                Err(LocalModelError::UnknownModel)
            ));
            assert!(matches!(
                adopt(state.path(), pack, state.path()),
                Err(LocalModelError::UnknownModel)
            ));
            assert!(!root(state.path()).exists());
        }
        assert!(pinned_macos_voice_runtime(macos_lock(None)).is_none());
    }

    /// 固定了归档的 macOS 锁：归档地址在本仓库的标签下，取出的只有 dylib 一个文件，URL 记归档的地址、长度和摘要是 dylib 本身的。
    #[test]
    fn a_pinned_macos_voice_runtime_lock_names_one_library_in_its_release_archive() {
        let library = b"signed universal dylib";
        let zip = zip_of(&[(MACOS_VOICE_RUNTIME_LIBRARY, library)]);
        let pinned = pinned_macos_voice_runtime(macos_lock(Some((&zip, library)))).unwrap();
        assert_eq!(
            pinned.archive.members,
            [(
                MACOS_VOICE_RUNTIME_LIBRARY.to_owned(),
                MACOS_VOICE_RUNTIME_LIBRARY.to_owned()
            )]
        );
        assert_eq!(pinned.set.artifacts.len(), 1);
        assert_eq!(pinned.set.artifacts[0].url, pinned.archive.archive.url);
        assert_eq!(pinned.set.artifacts[0].size, library.len() as u64);
        pinned.set.validate().unwrap();

        // 归档不在锁文件自己的标签下：拒绝。
        let mut elsewhere = macos_lock(Some((&zip, library)));
        elsewhere.archive.as_mut().unwrap().url =
            "https://github.com/k2-fsa/sherpa-onnx/releases/download/v1.13.8/runtime.zip".into();
        assert!(std::panic::catch_unwind(|| pinned_macos_voice_runtime(elsewhere)).is_err());
        // 有归档却没列文件、或列了别的文件：拒绝。
        let mut empty = macos_lock(Some((&zip, library)));
        empty.artifacts.clear();
        assert!(std::panic::catch_unwind(|| pinned_macos_voice_runtime(empty)).is_err());
        let mut other = macos_lock(Some((&zip, library)));
        other.artifacts[0].name = "libonnxruntime.dylib".into();
        assert!(std::panic::catch_unwind(|| pinned_macos_voice_runtime(other)).is_err());
    }

    /// 下载器按锁文件校验 macOS 语音运行库：归档的摘要、取出的 dylib 的摘要有一处对不上就什么也不发布；对得上时只发布那一个 dylib 和 `msime-model.json`。
    #[test]
    fn the_macos_voice_runtime_installs_only_the_pinned_bytes() {
        let library = b"signed universal dylib";
        let zip = zip_of(&[
            (MACOS_VOICE_RUNTIME_LIBRARY, library.as_slice()),
            ("README.txt", b"not installed"),
        ]);
        let run = |lock: VoiceRuntimeMacosLock, served: &[u8]| {
            let pinned = pinned_macos_voice_runtime(lock).unwrap();
            let picked = tempfile::tempdir().unwrap();
            let file = picked.path().join("downloaded.zip");
            fs::write(&file, served).unwrap();
            let state = tempfile::tempdir().unwrap();
            let cancel = AtomicBool::new(false);
            let fetcher = local_models::LocalFileFetcher::matching_sources(
                [local_models::ImportSource::artifact(
                    &pinned.archive.archive,
                )],
                &[file],
                &cancel,
            );
            let result = fetcher.and_then(|fetcher| {
                local_models::install_archive_members_with(
                    &root(state.path()),
                    &root(state.path()),
                    "voice-runtime-macos",
                    &pinned.archive.archive,
                    &pinned.archive.members,
                    &pinned.set.artifacts,
                    &serde_json::json!({"pack": "voice-runtime-macos"}),
                    &[],
                    &fetcher,
                    &mut |_| {},
                    &cancel,
                )
            });
            let published = root(state.path()).join("voice-runtime-macos");
            (
                result,
                published.is_dir().then(|| {
                    let mut names: Vec<String> = fs::read_dir(&published)
                        .unwrap()
                        .map(|entry| entry.unwrap().file_name().into_string().unwrap())
                        .collect();
                    names.sort();
                    (
                        names,
                        fs::read(published.join(MACOS_VOICE_RUNTIME_LIBRARY)).unwrap(),
                    )
                }),
            )
        };

        let (result, published) = run(macos_lock(Some((&zip, library))), &zip);
        result.unwrap();
        assert_eq!(
            published,
            Some((
                vec![
                    MACOS_VOICE_RUNTIME_LIBRARY.to_owned(),
                    MANIFEST_FILE.to_owned()
                ],
                library.to_vec()
            ))
        );

        // 下到的归档和锁文件的摘要不符（长度相同、内容被改过）。
        let mut tampered = zip.clone();
        let last = tampered.len() - 1;
        tampered[last] ^= 0xff;
        let (result, published) = run(macos_lock(Some((&zip, library))), &tampered);
        assert!(
            matches!(result, Err(LocalModelError::ChecksumMismatch(_))),
            "{result:?}"
        );
        assert_eq!(published, None);

        // 归档本身对得上，但锁文件固定的 dylib 摘要不是归档里那一份（例如没重签的上游库）。
        let mut lock = macos_lock(Some((&zip, library)));
        lock.artifacts[0].sha256 = "0".repeat(64);
        let (result, published) = run(lock, &zip);
        assert!(
            matches!(&result, Err(LocalModelError::ChecksumMismatch(name)) if name == MACOS_VOICE_RUNTIME_LIBRARY),
            "{result:?}"
        );
        assert_eq!(published, None);
    }

    /// 已经装好同一组字节时，收编不碰来源目录，直接返回已安装的目录。
    #[test]
    fn adopting_an_installed_pack_leaves_the_source_alone() {
        let state = tempfile::tempdir().unwrap();
        let source = tempfile::tempdir().unwrap();
        let pack = ResourcePack::Japanese;
        let directory = publish_fake(state.path(), pack);
        fs::write(source.path().join("msime-japanese.dat"), b"old copy").unwrap();
        assert_eq!(adopt(state.path(), pack, source.path()).unwrap(), directory);
        assert_eq!(
            fs::read(source.path().join("msime-japanese.dat")).unwrap(),
            b"old copy"
        );
    }

    /// 来源目录里的字节和锁文件对不上：不发布，文件原样放回，调用方改走下载。
    #[test]
    fn adopting_bytes_that_do_not_match_the_lock_publishes_nothing() {
        let state = tempfile::tempdir().unwrap();
        let source = tempfile::tempdir().unwrap();
        let pack = ResourcePack::LanguageDictionaries;
        for artifact in &pack.set().artifacts {
            fs::write(source.path().join(&artifact.name), b"not the pinned bytes").unwrap();
        }
        let error = adopt(state.path(), pack, source.path()).unwrap_err();
        assert!(
            matches!(error, LocalModelError::SizeMismatch(_)),
            "{error:?}"
        );
        for artifact in &pack.set().artifacts {
            assert!(
                source.path().join(&artifact.name).is_file(),
                "{}",
                artifact.name
            );
        }
        assert!(list(state.path())
            .iter()
            .all(|status| status.state == PackState::Missing));
        // 缺一个文件同样失败。
        fs::remove_file(source.path().join("msime-stroke.db")).unwrap();
        assert!(matches!(
            adopt(state.path(), pack, source.path()),
            Err(LocalModelError::MissingFile(name)) if name == "msime-stroke.db"
        ));
    }

    /// Android 升级到不带五笔码表的瘦包时，Bootstrap 把资源目录里上一个安装包解出的 `msime-wubi.db` 收编为 `wubi` 资源包。词库锁同时换了版本时那份是旧字节：不发布，文件原样留在资源目录里，由宿主删掉后改走下载；资源目录里本来就没有它时报缺文件。
    #[test]
    fn adopting_a_wubi_table_from_an_older_dictionary_publishes_nothing() {
        let state = tempfile::tempdir().unwrap();
        let resources = tempfile::tempdir().unwrap();
        let pack = ResourcePack::Wubi;
        assert!(matches!(
            adopt(state.path(), pack, resources.path()),
            Err(LocalModelError::MissingFile(name)) if name == ON_DEMAND_WUBI_ARTIFACTS[0]
        ));
        let table = resources.path().join(ON_DEMAND_WUBI_ARTIFACTS[0]);
        fs::write(&table, b"an older dictionary's wubi table").unwrap();
        fs::write(resources.path().join("msime-pinyin.db"), b"core").unwrap();
        let error = adopt(state.path(), pack, resources.path()).unwrap_err();
        assert!(
            matches!(error, LocalModelError::SizeMismatch(_)),
            "{error:?}"
        );
        assert_eq!(
            fs::read(&table).unwrap(),
            b"an older dictionary's wubi table"
        );
        assert!(resources.path().join("msime-pinyin.db").is_file());
        assert!(list(state.path())
            .iter()
            .any(|status| status.id == "wubi" && status.state == PackState::Missing));
    }

    /// 从词库更新的代次复制安装时，找到的代次可能在查找之后被另一处的词库更新检查当作旧版本删掉：这时不报错，返回 `None` 让调用方联网下载。都还在时照常装上，取消照常报取消。
    #[test]
    fn a_generation_removed_after_the_scan_falls_back_to_the_network() {
        let state = tempfile::tempdir().unwrap();
        let generations = state.path().join("dictionary-updates").join("generations");
        let first = vec![1u8; 64 * 1024];
        let second = b"second synthetic table".to_vec();
        let artifact = |name: &str, bytes: &[u8]| crate::resources::Artifact {
            name: name.into(),
            url: format!("https://example.invalid/{name}"),
            sha256: hex::encode(Sha256::digest(bytes)),
            size: bytes.len() as u64,
        };
        let artifacts = vec![artifact("first.db", &first), artifact("second.db", &second)];
        let old = generations.join("a".repeat(64));
        let current = generations.join("b".repeat(64));
        fs::create_dir_all(&old).unwrap();
        fs::create_dir_all(&current).unwrap();
        fs::write(current.join("first.db"), &first).unwrap();
        fs::write(old.join("second.db"), &second).unwrap();
        let manifest = serde_json::json!({ "pack": "synthetic" });
        let cancel = AtomicBool::new(false);
        // The old version that holds the second file is removed while the first file is being copied.
        let mut removed = false;
        let result = install_from_generation_copies(
            state.path(),
            &root(state.path()),
            "synthetic",
            &artifacts,
            &manifest,
            &mut |_| {
                if !removed {
                    fs::remove_dir_all(&old).unwrap();
                    removed = true;
                }
            },
            &cancel,
        );
        assert!(removed);
        assert!(result.is_none(), "{result:?}");
        assert!(!root(state.path()).join("synthetic").exists());

        fs::create_dir_all(&old).unwrap();
        fs::write(old.join("second.db"), &second).unwrap();
        let installed = install_from_generation_copies(
            state.path(),
            &root(state.path()),
            "synthetic",
            &artifacts,
            &manifest,
            &mut |_| {},
            &cancel,
        )
        .unwrap()
        .unwrap();
        assert_eq!(fs::read(installed.join("first.db")).unwrap(), first);
        assert_eq!(fs::read(installed.join("second.db")).unwrap(), second);

        cancel.store(true, Ordering::Relaxed);
        assert!(matches!(
            install_from_generation_copies(
                state.path(),
                &root(state.path()),
                "synthetic",
                &artifacts,
                &manifest,
                &mut |_| {},
                &cancel,
            ),
            Some(Err(LocalModelError::Cancelled))
        ));
    }

    #[test]
    fn import_files_are_the_archive_or_every_pinned_file() {
        let runtime = ResourcePack::VoiceRuntime.import_artifacts();
        assert_eq!(runtime.len(), 1);
        assert_eq!(
            runtime[0].name,
            ResourcePack::VoiceRuntime.archive().unwrap().archive.name
        );
        let dictionaries = ResourcePack::LanguageDictionaries.import_artifacts();
        assert_eq!(
            dictionaries.len(),
            ResourcePack::LanguageDictionaries.set().artifacts.len()
        );
        for pack in ResourcePack::available() {
            let listed = list(Path::new("/nonexistent"))
                .into_iter()
                .find(|status| status.id == pack.id())
                .unwrap();
            assert_eq!(
                listed
                    .import_files
                    .iter()
                    .map(|file| file.size)
                    .sum::<u64>(),
                pack.size()
            );
        }
    }

    #[test]
    fn importing_matches_by_size_and_publishes_nothing_on_wrong_bytes() {
        let state = tempfile::tempdir().unwrap();
        let picked = tempfile::tempdir().unwrap();
        let cancel = AtomicBool::new(false);
        let pack = ResourcePack::LanguageDictionaries;
        let first = pack.import_artifacts()[0].name.clone();
        assert!(matches!(
            import(state.path(), pack, &[], &mut |_| {}, &cancel),
            Err(LocalModelError::MissingImportFile(name)) if name == first
        ));
        // Every file has the pinned length under a different name, but not the pinned bytes.
        let files: Vec<PathBuf> = pack
            .import_artifacts()
            .iter()
            .map(|artifact| {
                let path = picked.path().join(format!("download-{}", artifact.name));
                fs::File::create(&path)
                    .unwrap()
                    .set_len(artifact.size)
                    .unwrap();
                path
            })
            .collect();
        let mut stages = Vec::new();
        let error = import(
            state.path(),
            pack,
            &files,
            &mut |event| stages.push(event.stage),
            &cancel,
        )
        .unwrap_err();
        assert!(
            matches!(error, LocalModelError::ChecksumMismatch(_)),
            "{error:?}"
        );
        assert!(
            stages.contains(&"import") && !stages.contains(&"download"),
            "{stages:?}"
        );
        assert!(list(state.path())
            .iter()
            .all(|status| status.state == PackState::Missing));
        // The archive pack names its archive when nothing matches.
        let archive = ResourcePack::VoiceRuntime
            .archive()
            .unwrap()
            .archive
            .name
            .clone();
        assert!(matches!(
            import(state.path(), ResourcePack::VoiceRuntime, &files, &mut |_| {}, &cancel),
            Err(LocalModelError::MissingImportFile(name)) if name == archive
        ));
    }

    #[cfg(unix)]
    #[test]
    fn adoption_rejects_a_source_below_a_symlinked_ancestor() {
        use msime_path_trust::untrusted_symlink as symlink;
        use sha2::{Digest, Sha256};

        let root = tempfile::tempdir().unwrap();
        let outside = tempfile::tempdir().unwrap();
        let source_real = outside.path().join("source");
        fs::create_dir(&source_real).unwrap();
        let bytes = b"synthetic model";
        fs::write(source_real.join("fixture.bin"), bytes).unwrap();
        let linked = root.path().join("linked");
        symlink(outside.path(), &linked).unwrap();
        let source = linked.join("source");
        let file = crate::resources::Artifact {
            name: "fixture.bin".into(),
            url: "https://example.invalid/fixture.bin".into(),
            sha256: hex::encode(Sha256::digest(bytes)),
            size: bytes.len() as u64,
        };

        let result = crate::voice::local_models::adopt_files(
            &root.path().join("models"),
            "fixture",
            &[file],
            &serde_json::json!({}),
            &source,
        );

        assert!(matches!(
            result,
            Err(crate::voice::local_models::LocalModelError::InvalidRoot)
        ));
        assert_eq!(fs::read(source_real.join("fixture.bin")).unwrap(), bytes);
    }

    #[test]
    fn ids_round_trip() {
        for pack in ResourcePack::available() {
            assert_eq!(ResourcePack::from_id(pack.id()), Some(pack));
            assert_eq!(
                serde_json::to_value(pack).unwrap(),
                Value::String(pack.id().into())
            );
        }
        assert_eq!(ResourcePack::from_id("unknown"), None);
        assert_eq!(ResourcePack::from_id(""), None);
    }

    #[test]
    fn installed_file_only_finds_published_pack_files() {
        let state = tempfile::tempdir().unwrap();
        let pack = ResourcePack::Japanese;
        assert_eq!(
            installed_file(state.path(), pack, "msime-japanese.dat"),
            None
        );
        let directory = publish_fake(state.path(), pack);
        assert_eq!(
            installed_file(state.path(), pack, "msime-japanese.dat"),
            Some(directory.join("msime-japanese.dat"))
        );
        // 不属于该资源包的名字，即便文件存在也不认。
        fs::write(directory.join("msime-pinyin.db"), b"bytes").unwrap();
        assert_eq!(installed_file(state.path(), pack, "msime-pinyin.db"), None);
        assert_eq!(installed_file(state.path(), pack, MANIFEST_FILE), None);
        assert_eq!(
            installed_file(
                state.path(),
                ResourcePack::Handwriting,
                "msime-japanese.dat"
            ),
            None
        );
        // 没有 msime-model.json 的目录不算安装完整。
        fs::remove_file(directory.join(MANIFEST_FILE)).unwrap();
        assert_eq!(
            installed_file(state.path(), pack, "msime-japanese.dat"),
            None
        );
    }

    #[test]
    fn installed_file_ignores_an_outdated_published_pack() {
        let state = tempfile::tempdir().unwrap();
        let pack = ResourcePack::Japanese;
        let directory = publish_fake(state.path(), pack);
        fs::write(
            directory.join(MANIFEST_FILE),
            serde_json::to_vec(&serde_json::json!({
                "pack": pack.id(),
                "source_commit": "old"
            }))
            .unwrap(),
        )
        .unwrap();

        assert_eq!(
            installed_file(state.path(), pack, "msime-japanese.dat"),
            None
        );
    }

    #[test]
    fn installed_file_ignores_staging_directories() {
        let state = tempfile::tempdir().unwrap();
        let staging = root(state.path())
            .join(".staging-japanese-abc")
            .join("model");
        fs::create_dir_all(&staging).unwrap();
        fs::write(staging.join("msime-japanese.dat"), b"bytes").unwrap();
        fs::write(staging.join(MANIFEST_FILE), b"{}").unwrap();
        assert_eq!(
            installed_file(state.path(), ResourcePack::Japanese, "msime-japanese.dat"),
            None
        );
    }

    #[cfg(unix)]
    #[test]
    fn installed_file_rejects_symlinks() {
        use msime_path_trust::untrusted_symlink as symlink;
        let state = tempfile::tempdir().unwrap();
        let outside = tempfile::tempdir().unwrap();
        let pack = ResourcePack::LanguageDictionaries;

        // 资源包目录本身是符号链接。
        let external = publish_fake(outside.path(), pack);
        fs::create_dir_all(root(state.path())).unwrap();
        symlink(&external, root(state.path()).join(pack.id())).unwrap();
        assert_eq!(
            installed_file(state.path(), pack, "msime-cantonese.db"),
            None
        );
        fs::remove_file(root(state.path()).join(pack.id())).unwrap();

        // 资源包里的文件是符号链接。
        let directory = publish_fake(state.path(), pack);
        fs::remove_file(directory.join("msime-cantonese.db")).unwrap();
        symlink(
            external.join("msime-cantonese.db"),
            directory.join("msime-cantonese.db"),
        )
        .unwrap();
        assert_eq!(
            installed_file(state.path(), pack, "msime-cantonese.db"),
            None
        );
        assert_eq!(
            installed_file(state.path(), pack, "msime-zhuyin.db"),
            Some(directory.join("msime-zhuyin.db"))
        );

        // 资源包父目录是符号链接时，也不能把外部文件当作已安装资源。
        let linked_state = tempfile::tempdir().unwrap();
        let linked_root = root(linked_state.path());
        symlink(root(outside.path()), &linked_root).unwrap();
        assert_eq!(
            installed_file(linked_state.path(), pack, "msime-cantonese.db"),
            None
        );
        assert!(list(linked_state.path())
            .iter()
            .all(|status| status.state == PackState::Missing));
    }

    #[test]
    fn list_reports_missing_installed_and_outdated() {
        let state = tempfile::tempdir().unwrap();
        let statuses = list(state.path());
        assert_eq!(statuses.len(), ResourcePack::available().count());
        assert!(statuses
            .iter()
            .all(|status| status.state == PackState::Missing));
        assert_eq!(
            statuses[1].schemes,
            ResourcePack::LanguageDictionaries.schemes()
        );
        assert_eq!(statuses[2].size, ResourcePack::Handwriting.size());

        let directory = publish_fake(state.path(), ResourcePack::Handwriting);
        let state_of = |id: &str| {
            list(state.path())
                .into_iter()
                .find(|status| status.id == id)
                .unwrap()
                .state
        };
        assert_eq!(state_of("handwriting"), PackState::Installed);
        fs::write(
            directory.join(MANIFEST_FILE),
            serde_json::to_vec(&serde_json::json!({"pack": "handwriting", "source_commit": "old"}))
                .unwrap(),
        )
        .unwrap();
        assert_eq!(state_of("handwriting"), PackState::Outdated);
        fs::write(directory.join(MANIFEST_FILE), b"{ not json").unwrap();
        assert_eq!(state_of("handwriting"), PackState::Outdated);
        assert_eq!(
            serde_json::to_value(PackState::Outdated).unwrap(),
            Value::String("outdated".into())
        );
    }

    /// 清单对得上但钉住的文件少了、是目录或是符号链接时，`installed_file` 找不到它，列表也不能报已安装，否则补齐会跳过它。
    #[test]
    fn list_reports_a_pack_with_a_missing_or_irregular_file_as_outdated() {
        let state = tempfile::tempdir().unwrap();
        let pack = ResourcePack::LanguageDictionaries;
        let state_of = || {
            list(state.path())
                .into_iter()
                .find(|status| status.id == pack.id())
                .unwrap()
                .state
        };
        let directory = publish_fake(state.path(), pack);
        assert_eq!(state_of(), PackState::Installed);

        let file = directory.join("msime-cantonese.db");
        fs::remove_file(&file).unwrap();
        assert_eq!(state_of(), PackState::Outdated);

        fs::create_dir(&file).unwrap();
        assert_eq!(state_of(), PackState::Outdated);
        fs::remove_dir(&file).unwrap();

        #[cfg(unix)]
        {
            let outside = tempfile::tempdir().unwrap();
            let target = outside.path().join("msime-cantonese.db");
            fs::write(&target, b"bytes").unwrap();
            msime_path_trust::untrusted_symlink(&target, &file).unwrap();
            assert_eq!(state_of(), PackState::Outdated);
            fs::remove_file(&file).unwrap();
        }

        fs::write(&file, b"bytes").unwrap();
        assert_eq!(state_of(), PackState::Installed);
    }

    /// 语法模型保存的本地快照即使不再等于当前锁文件，也应能继续离线读取；状态仍提示有更新。
    #[test]
    fn grammar_model_snapshot_remains_usable_after_lock_update() {
        let state = tempfile::tempdir().unwrap();
        let pack = ResourcePack::GrammarBaguwenCompact;
        let directory = root(state.path()).join(pack.id());
        fs::create_dir_all(&directory).unwrap();
        let mut bytes = vec![0u8; GRAMMAR_HEADER_BYTES + 4];
        bytes[..GRAMMAR_MAGIC.len()].copy_from_slice(GRAMMAR_MAGIC);
        bytes[36..40].copy_from_slice(&1u32.to_le_bytes());
        let name = pack.set().artifacts[0].name.clone();
        fs::write(directory.join(&name), &bytes).unwrap();
        let manifest = serde_json::json!({
            "pack": pack.id(),
            "source_commit": "a".repeat(40),
            "artifacts": [{
                "name": name,
                "url": "https://example.invalid/model.gram",
                "sha256": hex::encode(Sha256::digest(&bytes)),
                "size": bytes.len()
            }]
        });
        fs::write(
            directory.join(MANIFEST_FILE),
            serde_json::to_vec(&manifest).unwrap(),
        )
        .unwrap();

        assert_eq!(
            installed_file(state.path(), pack, &pack.set().artifacts[0].name),
            Some(directory.join(&pack.set().artifacts[0].name))
        );
        assert_eq!(verify_installed(state.path(), pack).unwrap(), directory);
        assert_eq!(
            list(state.path())
                .into_iter()
                .find(|status| status.id == pack.id())
                .unwrap()
                .state,
            PackState::Outdated
        );
        bytes[20] = 1;
        fs::write(directory.join(&pack.set().artifacts[0].name), &bytes).unwrap();
        assert!(matches!(
            verify_installed(state.path(), pack),
            Err(LocalModelError::InvalidRoot)
        ));
        bytes[0] = b'X';
        fs::write(directory.join(&pack.set().artifacts[0].name), &bytes).unwrap();
        let mut manifest = manifest;
        manifest["artifacts"][0]["sha256"] = hex::encode(Sha256::digest(&bytes)).into();
        fs::write(
            directory.join(MANIFEST_FILE),
            serde_json::to_vec(&manifest).unwrap(),
        )
        .unwrap();
        assert!(matches!(
            verify_installed(state.path(), pack),
            Err(LocalModelError::InvalidRoot)
        ));
    }

    /// 同一组字节换了下载地址和来源提交（词库发布新的 dict-v 时没变的文件就是这样）仍算已安装；任何一个文件的字节变了才算过期。
    #[test]
    fn only_changed_bytes_make_an_installed_pack_outdated() {
        let state = tempfile::tempdir().unwrap();
        let pack = ResourcePack::Japanese;
        let directory = publish_fake(state.path(), pack);
        let state_of = || {
            list(state.path())
                .into_iter()
                .find(|status| status.id == pack.id())
                .unwrap()
                .state
        };
        let rewrite = |edit: &dyn Fn(&mut Value)| {
            let mut manifest = pack.manifest();
            edit(&mut manifest);
            fs::write(
                directory.join(MANIFEST_FILE),
                serde_json::to_vec(&manifest).unwrap(),
            )
            .unwrap();
        };

        rewrite(&|manifest| {
            manifest["source_commit"] = Value::String("0".repeat(40));
            for artifact in manifest["artifacts"].as_array_mut().unwrap() {
                let url = artifact["url"]
                    .as_str()
                    .unwrap()
                    .replace("dict-v", "dict-v0-old-");
                artifact["url"] = Value::String(url);
                // 摘要大小写不同不算字节不同。
                let digest = artifact["sha256"].as_str().unwrap().to_ascii_uppercase();
                artifact["sha256"] = Value::String(digest);
            }
            manifest["artifacts"].as_array_mut().unwrap().reverse();
        });
        assert_eq!(state_of(), PackState::Installed);
        assert_eq!(
            installed_file(state.path(), pack, "msime-japanese.dat"),
            Some(directory.join("msime-japanese.dat"))
        );

        rewrite(&|manifest| {
            let artifact = &mut manifest["artifacts"][0];
            artifact["size"] = Value::from(artifact["size"].as_u64().unwrap() + 1);
        });
        assert_eq!(state_of(), PackState::Outdated);
        assert_eq!(
            installed_file(state.path(), pack, "msime-japanese.dat"),
            None
        );

        rewrite(&|manifest| {
            manifest["artifacts"][0]["sha256"] = Value::String("0".repeat(64));
        });
        assert_eq!(state_of(), PackState::Outdated);

        // 少一个文件、或者是别的资源包的清单，都不算同一组字节。
        rewrite(&|manifest| {
            manifest["artifacts"].as_array_mut().unwrap().pop();
        });
        assert_eq!(state_of(), PackState::Outdated);
        rewrite(&|manifest| {
            manifest["pack"] = Value::String("handwriting".into());
        });
        assert_eq!(state_of(), PackState::Outdated);
    }

    /// 用户镜像排在最前（空串跳过），然后是项目镜像；锁文件原地址由下载器最后补上。项目镜像必须是和用户镜像一样合法的 https 前缀。
    #[test]
    fn user_mirrors_come_before_project_mirrors() {
        let mut expected = vec!["https://first.example.test/", "https://second.example.test"];
        expected.extend(PROJECT_MIRRORS.iter().copied());
        assert_eq!(
            download_prefixes(&[
                "",
                "https://first.example.test/",
                "https://second.example.test"
            ]),
            expected
        );
        assert_eq!(download_prefixes(&[]), PROJECT_MIRRORS);
        assert!(PROJECT_MIRRORS
            .iter()
            .all(|mirror| !mirror.is_empty() && crate::preferences::valid_model_mirror(mirror)));
    }

    /// 资源包只从固定的发布地址下载：本项目 msime-dictionary 和 chinese-ime-lm 的 GitHub Release 资产、钉在 40 位提交上的 msime-engine 原始文件，或上游 sherpa-onnx 带版本号的发布资产。
    #[test]
    fn every_url_is_immutable() {
        const RELEASE: &str =
            "https://github.com/metasequoiaime/msime-dictionary/releases/download/";
        const MODEL_RELEASE: &str =
            "https://github.com/metasequoiaime/chinese-ime-lm/releases/download/";
        const ENGINE: &str = "https://raw.githubusercontent.com/metasequoiaime/msime-engine/";
        // 语音运行库来自上游 sherpa-onnx 带版本号的发布资产，字节由锁文件的 SHA-256 固定。
        const SHERPA_RELEASE: &str = "https://github.com/k2-fsa/sherpa-onnx/releases/download/v";
        // macOS 的语音运行库是重签后发布在本仓库固定标签下的资产，标签下的资产发布后不再替换。
        const MACOS_RUNTIME_RELEASE: &str =
            "https://github.com/metasequoiaime/msime/releases/download/voice-runtime-macos-v";
        // Android OCR 模块发布在本仓库按接口版本命名的标签下，发布 workflow 拒绝替换已有资产。
        const OCR_MODULE_RELEASE: &str =
            "https://github.com/metasequoiaime/msime/releases/download/ocr-module-android-v";
        // 语法模型的上游发布：万象（amzxyz）、八股文（lotem）。字节由锁文件的 SHA-256 固定。
        const GRAMMAR_UPSTREAM_RELEASES: [&str; 2] = [
            "https://github.com/amzxyz/rime-wanxiang-data/releases/download/",
            "https://github.com/lotem/rime-octagram-data/releases/download/",
        ];
        for pack in ResourcePack::ALL {
            // 本地翻译模型接受的其他版本同样必须钉在上游的完整提交上。
            for (set, artifact) in pack
                .accepted_sets()
                .iter()
                .flat_map(|set| set.artifacts.iter().map(move |artifact| (set, artifact)))
            {
                let url = artifact.url.as_str();
                let pinned_engine = url.strip_prefix(ENGINE).is_some_and(|rest| {
                    rest.split_once('/')
                        .is_some_and(|(commit, _)| crate::is_lower_hex(commit, 40))
                });
                // 语法模型来自三个上游仓库，都不由本项目发版：八股文与万象是上游带标签的
                // Release 资产，白霜/墨奇是钉在 40 位提交上的原始文件。上游可以替换自己
                // 标签下的资产，所以这里的真正不变量是锁文件里的 SHA-256，不是地址。
                let upstream_release = GRAMMAR_UPSTREAM_RELEASES
                    .iter()
                    .any(|prefix| url.starts_with(prefix));
                // raw.githubusercontent.com/<owner>/<repo>/<40 位提交>/<文件>：第三段必须是提交。
                let pinned_raw = url
                    .strip_prefix("https://raw.githubusercontent.com/")
                    .is_some_and(|rest| {
                        rest.split('/')
                            .nth(2)
                            .is_some_and(|commit| crate::is_lower_hex(commit, 40))
                    });
                // Hugging Face 的模型地址同样必须固定到完整提交，不能使用 main。
                let pinned_translation = pack == ResourcePack::LocalTranslation
                    && url
                        == format!(
                        "https://huggingface.co/pfnet/plamo-3-translate-0.8b-GGUF/resolve/{}/{}",
                        set.source_commit,
                        artifact.name
                    )
                    && crate::is_lower_hex(&set.source_commit, 40);
                assert!(
                    url.starts_with(RELEASE)
                        || url.starts_with(MODEL_RELEASE)
                        || url.starts_with(SHERPA_RELEASE)
                        || url.starts_with(MACOS_RUNTIME_RELEASE)
                        || url.starts_with(OCR_MODULE_RELEASE)
                        || pinned_engine
                        || upstream_release
                        || pinned_raw
                        || pinned_translation,
                    "{url}"
                );
            }
        }
    }
}
