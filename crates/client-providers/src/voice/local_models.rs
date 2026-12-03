//! On-device speech models: the pinned catalog, and installing, listing and removing models under a host-chosen root.
//!
//! A model lives in `<root>/<id>/`. The directory is recognised as an installed model by `msime-model.json`, the catalog entry copied verbatim, which the installer writes last and only after every file the entry names is in place; the recognizer (`shared/voice/LocalAsr.cpp`) reads nothing else to find its files. Everything is assembled in a staging directory beside the target and renamed into place, so a crash, a cancel or a failed checksum never leaves a directory that looks installed. On Windows the directory rename is refused while another process has a file inside it open (the input method maps the grammar model in every host that loaded it), so the installer there swaps the files one by one, renaming the old ones aside and writing the manifest last — see `replace_pack_files_by_path`.

use crate::storage::StagingDirectory as Staging;
use serde::{Deserialize, Serialize};
use serde_json::Value;
use sha2::{Digest, Sha256};
use std::cell::Cell;
use std::collections::BTreeMap;
use std::ffi::OsStr;
#[cfg(unix)]
use std::ffi::OsString;
use std::fs::{self, File};
use std::io::{self, BufReader, BufWriter, Read, Seek, Write};
use std::path::{Component, Path, PathBuf};
use std::rc::Rc;
use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::OnceLock;
use std::time::Duration;

/// The file that marks a directory as an installed model. Kept in step with `local_model_manifest` in `shared/voice/LocalAsr.cpp`.
pub const MANIFEST_FILE: &str = "msime-model.json";
const MODEL_LOCK_FILE: &str = ".models.lock";
/// 下载目录里的锁：同一个下载目录同时只有一次安装在下载、或把下完的文件搬进暂存目录。和模型目录锁分开，下载等网络时不持模型目录锁（#11975）。
const DOWNLOAD_LOCK_FILE: &str = ".downloads.lock";

const CATALOG_JSON: &str = include_str!("../../../../resources/local-asr-models.json");

/// Files the catalog ships inside the repository rather than downloading, by their `resource` name.
const EMBEDDED_RESOURCES: &[(&str, &[u8])] = &[(
    "x-asr-zh-en-bpe.vocab",
    include_bytes!("../../../../resources/voice-models/x-asr-zh-en-bpe.vocab"),
)];

const CHUNK: usize = 64 * 1024;
/// Upper bound on archive members, so a hostile archive of empty entries cannot keep the extractor busy indefinitely.
const MAX_ARCHIVE_ENTRIES: usize = 100_000;

use crate::file_lock::create_private_file;

fn extract_archive_member<R: Read>(
    entry: &mut R,
    output: File,
    file: &crate::resources::Artifact,
    cancel: &AtomicBool,
) -> Result<File, LocalModelError> {
    let mut output = BufWriter::new(output);
    let mut hasher = Sha256::new();
    let mut buffer = vec![0u8; CHUNK];
    let mut written = 0u64;
    loop {
        check_cancel(cancel)?;
        let read = match entry.read(&mut buffer) {
            Ok(0) => break,
            Ok(read) => read,
            Err(error) if error.kind() == io::ErrorKind::Interrupted => continue,
            Err(error) => return Err(unsafe_archive(error)),
        };
        written += read as u64;
        if written > file.size {
            return Err(LocalModelError::SizeMismatch(file.name.clone()));
        }
        hasher.update(&buffer[..read]);
        output.write_all(&buffer[..read])?;
    }
    let output = output.into_inner().map_err(|error| error.into_error())?;
    output.sync_all()?;
    if written != file.size {
        return Err(LocalModelError::SizeMismatch(file.name.clone()));
    }
    if !hex::encode(hasher.finalize()).eq_ignore_ascii_case(&file.sha256) {
        return Err(LocalModelError::ChecksumMismatch(file.name.clone()));
    }
    Ok(output)
}

fn write_private_bytes(path: &Path, bytes: &[u8]) -> io::Result<()> {
    let mut file = create_private_file(path)?;
    file.write_all(bytes)?;
    file.sync_all()
}

#[derive(Clone, Debug, Deserialize, Serialize)]
pub struct Catalog {
    pub version: u32,
    pub runtime: String,
    pub models: Vec<CatalogModel>,
    /// Top-level archive members (below the archive root) never extracted.
    #[serde(default)]
    pub exclude: Vec<String>,
}

#[derive(Clone, Debug, Deserialize, Serialize)]
pub struct CatalogModel {
    pub id: String,
    pub title: String,
    pub description: String,
    pub kind: String,
    #[serde(default)]
    pub default: bool,
    #[serde(default)]
    pub streaming: bool,
    #[serde(default)]
    pub languages: Vec<String>,
    pub archive: CatalogArchive,
    #[serde(default)]
    pub extra: Vec<CatalogExtra>,
    /// Role -> path relative to the model directory. A path may name a directory, whose whole subtree is kept.
    pub files: BTreeMap<String, String>,
    /// `native` when the recognizer takes hotwords itself, `pinyin` when they are applied afterwards by `voice::hotwords::correct`.
    #[serde(default)]
    pub hotwords: String,
    #[serde(default)]
    pub modeling_unit: String,
    #[serde(default)]
    pub installed_size: u64,
    /// Human-readable memory estimate as the catalog writes it (`约 0.5 GB`).
    #[serde(default)]
    pub memory: String,
    #[serde(default)]
    pub desktop_only: bool,
    pub license: CatalogLicense,
    /// The entry exactly as the catalog has it, written out as `msime-model.json`.
    #[serde(skip)]
    pub manifest: Value,
}

#[derive(Clone, Debug, Deserialize, Serialize)]
pub struct CatalogArchive {
    pub name: String,
    pub url: String,
    pub sha256: String,
    pub size: u64,
    /// The single top-level directory every member sits under.
    pub root: String,
}

#[derive(Clone, Debug, Deserialize, Serialize)]
pub struct CatalogExtra {
    /// File name inside the model directory.
    pub name: String,
    /// Download URL; exactly one of `url` and `resource` is set.
    #[serde(default)]
    pub url: Option<String>,
    /// File under `resources/voice-models/`, embedded in this crate.
    #[serde(default)]
    pub resource: Option<String>,
    pub sha256: String,
    pub size: u64,
}

#[derive(Clone, Debug, Deserialize, Serialize)]
pub struct CatalogLicense {
    pub spdx: String,
    pub source: String,
    #[serde(default)]
    pub terms: Option<String>,
    #[serde(default)]
    pub notice: String,
}

/// One catalog model as a settings page shows it.
#[derive(Clone, Debug, PartialEq, Eq, Serialize)]
pub struct LocalModelStatus {
    pub id: String,
    pub title: String,
    pub description: String,
    pub languages: Vec<String>,
    pub streaming: bool,
    pub default: bool,
    pub desktop_only: bool,
    pub installed: bool,
    /// `<root>/<id>`, whether or not it is installed yet; this is what `asr_model_path` is set to.
    pub path: String,
    pub installed_size: u64,
    pub archive_size: u64,
    /// Approximate resident memory while recognising, in bytes, parsed from the catalog's text.
    pub memory: u64,
    pub license_spdx: String,
    pub license_source: String,
    /// Link to the license text when it is not the SPDX identifier's standard one; empty otherwise.
    pub license_terms: String,
    pub license_notice: String,
    pub hotwords: String,
    /// 不联网安装时用户需要自己下载的文件：先是模型压缩包，再是目录里给了下载地址的附加文件。内嵌在本程序里的附加文件不在其中。
    pub import_files: Vec<LocalModelImportFile>,
}

/// 「从本地文件安装」需要的一个文件。导入时按 `size` 和目录里的 SHA-256 认文件，不看文件名，`name` 只是给人看的上游文件名。
#[derive(Clone, Debug, PartialEq, Eq, Serialize)]
pub struct LocalModelImportFile {
    pub name: String,
    /// 上游的下载地址，设置页的「打开下载页」直接打开它。
    pub url: String,
    pub size: u64,
}

/// Install progress. `downloaded`/`total` are archive bytes: received while downloading, consumed while extracting.
#[derive(Clone, Debug, PartialEq, Eq, Serialize)]
pub struct InstallProgress {
    /// 取值为 `download`、`verify`、`extract` 或 `done`；从本地文件安装时，下载阶段报成 `import`。
    pub stage: &'static str,
    pub downloaded: u64,
    pub total: u64,
}

#[derive(Debug, thiserror::Error)]
pub enum LocalModelError {
    #[error("local_model_unknown")]
    UnknownModel,
    #[error("local_model_invalid_root")]
    InvalidRoot,
    #[error("local_model_invalid_mirror")]
    InvalidMirror,
    #[error("local_model_cancelled")]
    Cancelled,
    #[error("local_model_install_running")]
    InstallRunning,
    #[error("local_model_network: {0}")]
    Network(String),
    #[error("local_model_http_status: {0}")]
    HttpStatus(u16),
    #[error("local_model_size_mismatch: {0}")]
    SizeMismatch(String),
    /// 编进二进制的内置模型资源与目录钉的长度/校验值不符：问题在应用包本身（构建机检出污染之类），
    /// 用户的文件和网络都没有责任；`SizeMismatch` 的其他来源（下载中断、所选文件中途被改）不能共用这个码。
    #[error("local_model_embedded_mismatch: {0}")]
    EmbeddedResourceMismatch(String),
    #[error("local_model_checksum_mismatch: {0}")]
    ChecksumMismatch(String),
    #[error("local_model_format_mismatch: {0}")]
    FormatMismatch(String),
    #[error("local_model_unsafe_archive: {0}")]
    UnsafeArchive(String),
    #[error("local_model_missing_file: {0}")]
    MissingFile(String),
    /// 从本地文件安装时，用户选的文件里没有长度对得上的这一个（上游文件名）。
    #[error("local_model_import_missing: {0}")]
    MissingImportFile(String),
    /// 从本地文件安装时，用户选的文件打不开或读到一半出错（权限、已被移走、可移动磁盘拔掉、iCloud 占位文件）。问题在所选文件，不在网络或写入模型目录。
    #[error("local_model_import_unreadable: {0}")]
    UnreadableImportFile(String),
    #[error("local_model_io: {0}")]
    Io(#[from] io::Error),
}

pub fn catalog() -> &'static Catalog {
    static CATALOG: OnceLock<Catalog> = OnceLock::new();
    CATALOG.get_or_init(|| {
        let raw: Value =
            serde_json::from_str(CATALOG_JSON).expect("embedded model catalog is JSON");
        let mut catalog: Catalog =
            serde_json::from_value(raw.clone()).expect("embedded model catalog matches its schema");
        for (model, manifest) in catalog
            .models
            .iter_mut()
            .zip(raw["models"].as_array().expect("catalog models").iter())
        {
            model.manifest = manifest.clone();
        }
        catalog
    })
}

pub fn default_model_id() -> &'static str {
    let catalog = catalog();
    catalog
        .models
        .iter()
        .find(|model| model.default)
        .or_else(|| catalog.models.first())
        .map(|model| model.id.as_str())
        .unwrap_or_default()
}

fn find_model(id: &str) -> Result<&'static CatalogModel, LocalModelError> {
    catalog()
        .models
        .iter()
        .find(|model| model.id == id)
        .ok_or(LocalModelError::UnknownModel)
}

/// Every catalog model with whether it is installed under `root`.
pub fn list(root: &Path) -> Vec<LocalModelStatus> {
    let root_valid = check_root(root).is_ok();
    catalog()
        .models
        .iter()
        .map(|model| {
            let path = root.join(&model.id);
            LocalModelStatus {
                id: model.id.clone(),
                title: model.title.clone(),
                description: model.description.clone(),
                languages: model.languages.clone(),
                streaming: model.streaming,
                default: model.default,
                desktop_only: model.desktop_only,
                installed: root_valid
                    && fs::symlink_metadata(&path)
                        .map(|metadata| metadata.is_dir())
                        .unwrap_or(false)
                    && fs::symlink_metadata(path.join(MANIFEST_FILE))
                        .map(|metadata| metadata.is_file())
                        .unwrap_or(false),
                path: path.to_string_lossy().into_owned(),
                installed_size: model.installed_size,
                archive_size: model.archive.size,
                memory: memory_bytes(&model.memory),
                license_spdx: model.license.spdx.clone(),
                license_source: model.license.source.clone(),
                license_terms: model.license.terms.clone().unwrap_or_default(),
                license_notice: model.license.notice.clone(),
                hotwords: model.hotwords.clone(),
                import_files: import_sources(model)
                    .map(|source| LocalModelImportFile {
                        name: source.name.to_owned(),
                        url: source.url.to_owned(),
                        size: source.size,
                    })
                    .collect(),
            }
        })
        .collect()
}

/// `约 0.5 GB` -> 500000000. The catalog writes the estimate for people; the number is recovered for sorting and formatting.
fn memory_bytes(text: &str) -> u64 {
    let start = match text.find(|ch: char| ch.is_ascii_digit()) {
        Some(start) => start,
        None => return 0,
    };
    let rest = &text[start..];
    let end = rest
        .find(|ch: char| !(ch.is_ascii_digit() || ch == '.'))
        .unwrap_or(rest.len());
    let value: f64 = rest[..end].parse().unwrap_or(0.0);
    let unit = rest[end..].trim_start().to_ascii_uppercase();
    let scale = if unit.starts_with("GB") || unit.starts_with('G') {
        1e9
    } else if unit.starts_with("MB") || unit.starts_with('M') {
        1e6
    } else {
        1.0
    };
    (value * scale).round() as u64
}

/// Download, verify and install one catalog model into `<root>/<id>`, replacing any previous install. Blocking; run it off the UI thread. `cancel` is polled between chunks.
pub fn install(
    root: &Path,
    id: &str,
    mirror: &str,
    progress: &mut dyn FnMut(InstallProgress),
    cancel: &AtomicBool,
) -> Result<PathBuf, LocalModelError> {
    let model = find_model(id)?;
    // 和资源包一样按 `download_prefixes` 换源：先用户的镜像，再本项目的国内镜像，最后原地址。原来只用用户的镜像、填了就不再回 GitHub，没填就直连 GitHub，国内下一个上百 MB 的模型常常要很久。
    let mirrors = crate::resource_packs::download_prefixes(&[mirror]);
    install_model(
        root,
        model,
        &mirrors,
        &HttpFetcher::new()?,
        progress,
        cancel,
    )
}

/// 用用户自己下载好的文件安装一个目录模型到 `<root>/<id>`，替换之前的安装。阻塞调用，不要放在 UI 线程。
///
/// `files` 是宿主的文件选择器给出的绝对路径，顺序和文件名都无所谓：每个需要的文件（见 [`LocalModelStatus::import_files`]）先按长度找，长度相同的不止一个时再按 SHA-256 挑出对的那个；多选的无关文件忽略。找到之后走和下载完全相同的 [`install_model`]：照样按目录里的长度和 SHA-256 校验、在暂存目录里解压、最后发布（Unix 是整体改名，Windows 上目录被占用时逐文件换，见 [`replace_pack_files_by_path`]），所以文件不对或被改过时什么也不会装上。只认内置目录里的 id。
pub fn import(
    root: &Path,
    id: &str,
    files: &[PathBuf],
    progress: &mut dyn FnMut(InstallProgress),
    cancel: &AtomicBool,
) -> Result<PathBuf, LocalModelError> {
    import_model(root, find_model(id)?, files, progress, cancel)
}

pub(crate) fn import_model(
    root: &Path,
    model: &CatalogModel,
    files: &[PathBuf],
    progress: &mut dyn FnMut(InstallProgress),
    cancel: &AtomicBool,
) -> Result<PathBuf, LocalModelError> {
    check_root(root)?;
    let fetcher = LocalFileFetcher::matching(model, files, cancel)?;
    let installed = install_model(
        root,
        model,
        &[],
        &fetcher,
        &mut |event| {
            progress(InstallProgress {
                stage: if event.stage == "download" {
                    "import"
                } else {
                    event.stage
                },
                ..event
            })
        },
        cancel,
    );
    imported(installed)
}

/// 导入不联网：共用的 download() 把读取来源时的错误都报成 Network，导入时只可能是读用户所选的文件出错。资源包的导入（`resource_packs::import`）也用它。
pub(crate) fn imported(
    result: Result<PathBuf, LocalModelError>,
) -> Result<PathBuf, LocalModelError> {
    result.map_err(|error| match error {
        LocalModelError::Network(detail) => LocalModelError::UnreadableImportFile(detail),
        other => other,
    })
}

/// 安装一个模型要从外面取得的文件：压缩包，以及目录里给了下载地址的附加文件。
pub(crate) struct ImportSource<'a> {
    name: &'a str,
    url: &'a str,
    sha256: &'a str,
    size: u64,
}

fn import_sources(model: &CatalogModel) -> impl Iterator<Item = ImportSource<'_>> {
    std::iter::once(ImportSource {
        name: &model.archive.name,
        url: &model.archive.url,
        sha256: &model.archive.sha256,
        size: model.archive.size,
    })
    .chain(model.extra.iter().filter_map(|extra| {
        Some(ImportSource {
            name: &extra.name,
            url: extra.url.as_deref()?,
            sha256: &extra.sha256,
            size: extra.size,
        })
    }))
}

impl<'a> ImportSource<'a> {
    /// 锁文件里钉住的一个文件（资源包的文件或归档）。
    pub(crate) fn artifact(artifact: &'a crate::resources::Artifact) -> Self {
        Self {
            name: &artifact.name,
            url: &artifact.url,
            sha256: &artifact.sha256,
            size: artifact.size,
        }
    }
}

/// 把目录里的下载地址对应到用户选的本地文件，交给 [`install_model`] 或资源包的安装代替网络来源。
pub(crate) struct LocalFileFetcher {
    files: BTreeMap<String, PathBuf>,
}

impl LocalFileFetcher {
    fn matching(
        model: &CatalogModel,
        files: &[PathBuf],
        cancel: &AtomicBool,
    ) -> Result<Self, LocalModelError> {
        Self::matching_sources(import_sources(model), files, cancel)
    }

    /// 为每个需要的文件在 `files` 里找出对应的那个。只有一个长度对得上时直接用它，摘要留给安装时的校验；有几个时逐个算 SHA-256。一个都没有时报 [`LocalModelError::MissingImportFile`]，有长度相同但摘要都不对的报 [`LocalModelError::ChecksumMismatch`]。
    pub(crate) fn matching_sources<'s>(
        sources: impl IntoIterator<Item = ImportSource<'s>>,
        files: &[PathBuf],
        cancel: &AtomicBool,
    ) -> Result<Self, LocalModelError> {
        let mut sized = Vec::with_capacity(files.len());
        for path in files {
            if !path.is_absolute() {
                continue;
            }
            // 用户选的文件允许是指向别处的链接：这里只读它，内容照样按目录校验。
            if let Ok(metadata) = fs::metadata(path) {
                if metadata.is_file() {
                    sized.push((path, metadata.len()));
                }
            }
        }
        let mut matched = BTreeMap::new();
        for source in sources {
            let candidates: Vec<&PathBuf> = sized
                .iter()
                .filter(|(_, size)| *size == source.size)
                .map(|(path, _)| *path)
                .collect();
            let path = match candidates.as_slice() {
                [] => return Err(LocalModelError::MissingImportFile(source.name.to_owned())),
                [only] => (*only).clone(),
                several => {
                    let mut found = None;
                    for candidate in several {
                        if file_sha256(candidate, cancel)?.eq_ignore_ascii_case(source.sha256) {
                            found = Some((*candidate).clone());
                            break;
                        }
                    }
                    found
                        .ok_or_else(|| LocalModelError::ChecksumMismatch(source.name.to_owned()))?
                }
            };
            matched.insert(source.url.to_owned(), path);
        }
        Ok(Self { files: matched })
    }
}

impl Fetcher for LocalFileFetcher {
    fn fetch<'a>(&'a self, url: &str, offset: u64) -> Result<Fetched<'a>, LocalModelError> {
        let path = self
            .files
            .get(url)
            .ok_or_else(|| LocalModelError::MissingImportFile(url_file_name(url)))?;
        let unreadable = |_| LocalModelError::UnreadableImportFile(url_file_name(url));
        let mut file = File::open(path).map_err(unreadable)?;
        if offset > 0 {
            file.seek(io::SeekFrom::Start(offset)).map_err(unreadable)?;
        }
        Ok(Fetched {
            reader: Box::new(BufReader::new(file)),
            offset,
        })
    }
}

/// 一个用户所选文件的小写十六进制 SHA-256，每块之间看一次取消。打不开或读出错报 [`LocalModelError::UnreadableImportFile`]。
pub(crate) fn file_sha256(path: &Path, cancel: &AtomicBool) -> Result<String, LocalModelError> {
    let unreadable = |error: io::Error| LocalModelError::UnreadableImportFile(error.to_string());
    let mut file = File::open(path).map_err(unreadable)?;
    let mut hasher = Sha256::new();
    let mut buffer = vec![0u8; CHUNK];
    loop {
        check_cancel(cancel)?;
        let read = match file.read(&mut buffer) {
            Ok(0) => break,
            Ok(read) => read,
            Err(error) if error.kind() == io::ErrorKind::Interrupted => continue,
            Err(error) => return Err(unreadable(error)),
        };
        hasher.update(&buffer[..read]);
    }
    Ok(hex::encode(hasher.finalize()))
}

/// 删除目录内已安装的语音模型；只接受目录中的模型 id。
pub fn remove(root: &Path, id: &str) -> Result<(), LocalModelError> {
    let model = find_model(id)?;
    remove_installed(root, &model.id, false).map(|_| ())
}

/// 资源包调用前已通过枚举限制 id；卸载与安装使用同一把跨进程锁。
pub(crate) fn remove_installed(
    root: &Path,
    id: &str,
    published_only: bool,
) -> Result<bool, LocalModelError> {
    check_install(root, id, &[])?;
    if matches!(
        fs::symlink_metadata(root),
        Err(error) if error.kind() == io::ErrorKind::NotFound
    ) {
        return Ok(false);
    }
    #[cfg(unix)]
    let root_directory = crate::storage::open_private_directory(root)?;
    #[cfg(unix)]
    let lock = crate::file_lock::open_private_lock_file_at_raw(
        &root_directory,
        OsStr::new(MODEL_LOCK_FILE),
    )?;
    #[cfg(not(unix))]
    let lock = crate::file_lock::open_private_lock_file(root.join(MODEL_LOCK_FILE))?;
    if !crate::file_lock::try_exclusive_with_grace(&lock)? {
        return Err(LocalModelError::InstallRunning);
    }
    let _lock = ModelLock {
        _file: lock,
        #[cfg(unix)]
        root: root_directory,
    };
    let target = root.join(id);
    if published_only
        && (!fs::symlink_metadata(&target).is_ok_and(|m| m.file_type().is_dir())
            || !fs::symlink_metadata(target.join(MANIFEST_FILE))
                .is_ok_and(|m| m.file_type().is_file()))
    {
        return Ok(false);
    }
    #[cfg(unix)]
    remove_leftovers_at(_lock.root(), id);
    #[cfg(not(unix))]
    remove_leftovers(root, id);
    #[cfg(not(unix))]
    let target_is_dir = match fs::symlink_metadata(&target) {
        Ok(metadata) => metadata.is_dir(),
        Err(_) => return Ok(false),
    };
    #[cfg(unix)]
    if fs::symlink_metadata(&target).is_err() {
        return Ok(false);
    }
    // 先整体改名，删除中断时也不留下带有发布清单的残缺目录。目录里有别的进程打开着的文件时改不了名，下面逐文件挪。
    let aside = root.join(format!(".old-{}-{}", id, unique_suffix()));
    #[cfg(unix)]
    {
        rustix::fs::renameat(
            _lock.root(),
            std::ffi::OsStr::new(id),
            _lock.root(),
            aside.file_name().expect("generated aside name"),
        )
        .map_err(io::Error::from)?;
        crate::storage::remove_private_tree_at(
            _lock.root(),
            aside.file_name().expect("generated aside name"),
        )?;
    }
    #[cfg(not(unix))]
    {
        // 目录里有别的进程正映射着的文件（输入法在每个装了它的进程里映射 `.gram`）时，Windows 不允许改名这个目录，也不允许删除被映射的文件，但允许把目录里的文件一个个改名走：映射跟着文件，改名不动它的字节。
        match fs::rename(&target, &aside) {
            Ok(()) => {}
            // 只有目录才逐文件挪：包目录里是平铺的文件，单个文件被占用时没有「逐文件」可言，照旧报原来的错误。
            Err(error) if target_is_dir && pack_files_are_in_use(&error) => {
                // 逐文件退化的前提是旧目录旁边的 aside 目录能建出来；建不出来时报原来那次改名失败的原因，别用 `AlreadyExists` 盖掉它。
                if fs::create_dir(&aside).is_err() {
                    return Err(error.into());
                }
                move_pack_files_aside(&target, &aside)?;
                let _ = fs::remove_dir(&target);
            }
            Err(error) => return Err(error.into()),
        }
        // 仍被映射着的旧文件删不掉，留着给下次卸载或安装的 `remove_leftovers`，等映射松手后清掉；别的删除失败照旧报出来，不让真正的问题静默留在盘上。走到这里时包目录已经不在原位，卸载对读者已经生效。
        if target_is_dir {
            if let Err(error) = fs::remove_dir_all(&aside) {
                if !pack_files_cannot_be_removed(&error) {
                    return Err(error.into());
                }
            }
        } else if let Err(error) = fs::remove_file(&aside) {
            if !pack_files_cannot_be_removed(&error) {
                return Err(error.into());
            }
        }
    }
    Ok(true)
}

/// Windows 拒绝改名目录里正被别的进程打开着的文件时的错误码：`ERROR_ACCESS_DENIED`（目录里有打开的文件句柄时改名目录）、`ERROR_SHARING_VIOLATION`、`ERROR_USER_MAPPED_FILE`（有用户映射区时删除文件）。
#[cfg(not(unix))]
fn pack_files_are_in_use(error: &io::Error) -> bool {
    matches!(error.raw_os_error(), Some(5) | Some(32) | Some(1224))
}

/// Windows 删除改名挪开的旧文件时，表示「还被别的进程占用着」的错误码：`ERROR_ACCESS_DENIED`、`ERROR_SHARING_VIOLATION`（句柄不共享删除）、`ERROR_USER_MAPPED_FILE`。
///
/// 删除有用户映射视图的文件时，NTFS 返回 `STATUS_CANNOT_DELETE`，到 Win32 这一层就是 `ERROR_ACCESS_DENIED`（5），不是 1224（1224 出在截断、覆写被映射的文件时）；`Remove-Item` 删被映射的 `.gram` 报的「拒绝访问」就是它。只在这里把 5 当占用：这些文件刚被本进程改名挪开，改名和删除要的是同一个 `DELETE` 权限，aside 目录也是本进程刚建的，ACL 挡不住删除却放过改名。
#[cfg(not(unix))]
fn pack_files_cannot_be_removed(error: &io::Error) -> bool {
    matches!(error.raw_os_error(), Some(5) | Some(32) | Some(1224))
}

/// 把 `target` 里的文件逐个改名进 `aside`；中途失败时把已改名的改回去，`target` 保持原样。
#[cfg(not(unix))]
fn move_pack_files_aside(target: &Path, aside: &Path) -> io::Result<()> {
    let mut moved: Vec<std::ffi::OsString> = Vec::new();
    for entry in fs::read_dir(target)? {
        let entry = entry?;
        let name = entry.file_name();
        if let Err(error) = fs::rename(entry.path(), aside.join(&name)) {
            for name in moved {
                let _ = fs::rename(aside.join(&name), target.join(&name));
            }
            return Err(error);
        }
        moved.push(name);
    }
    Ok(())
}

pub(crate) fn check_root(root: &Path) -> Result<(), LocalModelError> {
    if !root.is_absolute() || root.to_str().is_none() {
        return Err(LocalModelError::InvalidRoot);
    }
    // `create_dir_all` follows an existing root symlink. Model installation
    // publishes staging directories and downloaded files below this path, so
    // accepting one would let a caller redirect the whole install elsewhere.
    match fs::symlink_metadata(root) {
        Ok(metadata) if metadata.file_type().is_symlink() || !metadata.is_dir() => {
            return Err(LocalModelError::InvalidRoot);
        }
        Ok(_) => {}
        Err(error) if error.kind() == io::ErrorKind::NotFound => {}
        Err(_) => return Err(LocalModelError::InvalidRoot),
    }
    // 逐个检查所有祖先；只看最近的已存在目录会漏掉“符号链接后面中间目录已存在”的路径。
    let mut ancestors = Vec::with_capacity(ancestor_capacity(root));
    let mut current = Some(root);
    while let Some(path) = current {
        ancestors.push(path);
        current = path.parent();
    }
    for path in ancestors.into_iter().rev() {
        // 系统自己的符号链接（macOS 的 /var、Android 的 /data/user/0）由 msime-path-trust 列出。
        if msime_path_trust::is_trusted_system_alias(path) {
            continue;
        }
        match fs::symlink_metadata(path) {
            Ok(metadata) if metadata.file_type().is_symlink() || !metadata.is_dir() => {
                return Err(LocalModelError::InvalidRoot);
            }
            Ok(_) => {}
            Err(error) if error.kind() == io::ErrorKind::NotFound => {}
            Err(_) => return Err(LocalModelError::InvalidRoot),
        }
    }
    Ok(())
}

/// 等模型根目录的锁时多久看一次取消。取消后最多再等这么久才返回，相对一次安装的耗时可以忽略。
const MODEL_LOCK_POLL: Duration = Duration::from_millis(50);

/// 一把目录锁：模型目录锁（[`MODEL_LOCK_FILE`]）或下载目录锁（[`DOWNLOAD_LOCK_FILE`]）。Unix 上同时留着取锁时打开的目录句柄，之后的操作都相对它进行。
struct ModelLock {
    _file: File,
    #[cfg(unix)]
    root: File,
}

#[cfg(unix)]
impl ModelLock {
    fn root(&self) -> &File {
        &self.root
    }
}

#[cfg(unix)]
impl Drop for ModelLock {
    fn drop(&mut self) {
        // 复制或继承的描述符不能把互斥延长到模型操作结束之后。
        let _ = crate::file_lock::unlock(&self._file);
    }
}

/// 串行化模型根目录的所有写操作，包括其他宿主进程的操作。锁文件始终保留，避免前一操作仍持锁时，后续操作创建不同 inode 而绕过互斥。
///
/// 锁被别的操作占着时一直等到它放开，等待期间每隔 [`MODEL_LOCK_POLL`] 看一次 `cancel`，取消后报 [`LocalModelError::Cancelled`]。原来用阻塞的 `exclusive`：另一个进程或同一进程里另一个模型的下载占着锁时，导入停在「导入中 0%」，「取消导入」和关窗都叫不停它（#10633）。
fn acquire_model_lock(root: &Path, cancel: &AtomicBool) -> Result<ModelLock, LocalModelError> {
    acquire_directory_lock(root, MODEL_LOCK_FILE, cancel)
}

/// 资源包下载阶段的锁（[`DOWNLOAD_LOCK_FILE`]），取法与 [`acquire_model_lock`] 相同。iOS 上 `downloads` 是 App 自己容器里的目录，持着它等网络时被挂起不会触发 `0xdead10cc`。
fn acquire_download_lock(
    downloads: &Path,
    cancel: &AtomicBool,
) -> Result<ModelLock, LocalModelError> {
    acquire_directory_lock(downloads, DOWNLOAD_LOCK_FILE, cancel)
}

fn acquire_directory_lock(
    root: &Path,
    name: &str,
    cancel: &AtomicBool,
) -> Result<ModelLock, LocalModelError> {
    // `create_dir_all` 会跟随缺失路径成分中的既有符号链接；先检查最近的已存在祖先。
    crate::storage::create_directory_and_check(root)?;
    check_root(root)?;
    #[cfg(unix)]
    let root_directory = crate::storage::open_private_directory(root)?;
    #[cfg(unix)]
    let lock = crate::file_lock::open_private_lock_file_at_raw(&root_directory, OsStr::new(name))?;
    #[cfg(not(unix))]
    let lock = crate::file_lock::open_private_lock_file(root.join(name))?;
    loop {
        check_cancel(cancel)?;
        if crate::file_lock::try_exclusive(&lock)? {
            break;
        }
        std::thread::sleep(MODEL_LOCK_POLL);
    }
    Ok(ModelLock {
        _file: lock,
        #[cfg(unix)]
        root: root_directory,
    })
}

fn ancestor_capacity(root: &Path) -> usize {
    root.components().count()
}

fn unique_suffix() -> String {
    uuid::Uuid::new_v4().simple().to_string()
}

/// 清理这个模型被中断的安装留下的暂存目录和旧目录；被打断的收编先把文件放回来源（见 [`restore_interrupted_adoption`]），再删。
#[cfg(any(not(unix), test))]
fn remove_leftovers(root: &Path, id: &str) {
    #[cfg(unix)]
    {
        let Ok(root_directory) = crate::storage::open_private_directory(root) else {
            return;
        };
        remove_leftovers_at(&root_directory, id);
    }
    #[cfg(not(unix))]
    remove_leftovers_by_path(root, id);
}

#[cfg(not(unix))]
fn remove_leftovers_by_path(root: &Path, id: &str) {
    let Ok(entries) = fs::read_dir(root) else {
        return;
    };
    let staging = format!(".staging-{id}-");
    let old = format!(".old-{id}-");
    for entry in entries.flatten() {
        let name = entry.file_name();
        let Some(name) = name.to_str() else {
            continue;
        };
        let kind = match entry.file_type() {
            Ok(kind) => kind,
            Err(_) => continue,
        };
        // Only a real staging directory may carry an adoption record. A
        // symlink here could redirect the recovery scan to an unrelated tree
        // and rename its files into the trusted source directory.
        if name.starts_with(&staging) && kind.is_dir() {
            restore_interrupted_adoption(&entry.path());
        }
        if name.starts_with(&staging) || name.starts_with(&old) {
            remove_leftover(&entry.path());
        }
    }
    // 逐文件发布留在已发布目录里的旧文件：发布时它们可能还被别的进程映射着，删不掉，这次再试。
    let published = root.join(id);
    if fs::symlink_metadata(&published)
        .is_ok_and(|metadata| metadata.is_dir() && !metadata.file_type().is_symlink())
    {
        if let Ok(entries) = fs::read_dir(&published) {
            for entry in entries.flatten() {
                if is_aside_file_name(&entry.file_name())
                    && entry.file_type().is_ok_and(|kind| kind.is_file())
                {
                    let _ = fs::remove_file(entry.path());
                }
            }
        }
    }
}

#[cfg(unix)]
fn remove_leftovers_at(root: &File, id: &str) {
    use std::os::unix::ffi::OsStrExt;

    let Ok(entries) = rustix::fs::Dir::read_from(root) else {
        return;
    };
    let staging = format!(".staging-{id}-");
    let old = format!(".old-{id}-");
    for entry in entries.flatten() {
        let bytes = entry.file_name().to_bytes();
        if bytes == b"." || bytes == b".." {
            continue;
        }
        if std::str::from_utf8(bytes).is_err() {
            continue;
        }
        let name = OsStr::from_bytes(bytes);
        if name.to_str().is_some_and(|name| name.starts_with(&staging)) {
            if let Ok(staging_directory) = crate::storage::open_private_directory_at(root, name) {
                restore_interrupted_adoption_at(&staging_directory);
            }
        }
        if name
            .to_str()
            .is_some_and(|name| name.starts_with(&staging) || name.starts_with(&old))
        {
            let _ = crate::storage::remove_private_tree_at(root, name);
        }
    }
}

/// [`adopt_files`] 在改名之前写进暂存目录的来源记录，内容是来源目录的绝对路径（UTF-8）。
const ADOPTION_SOURCE: &str = ".source";
/// 来源记录只是一个路径，限制大小免得被替换的文件占用无界内存。
const MAX_ADOPTION_SOURCE_BYTES: u64 = 4096;

/// 收编在改名之后、发布之前被打断（进程被杀）时，文件留在 `<staging>/model/` 里，来源目录里少了它们。按来源记录把这些普通文件改名放回来源目录；来源里已有同名文件时不覆盖。没有来源记录（下载留下的暂存目录）、记录读不出来、或来源不再是真实目录时什么也不做。失败不报错，调用方随后照常删掉暂存目录。
#[cfg(not(unix))]
fn restore_interrupted_adoption(staging: &Path) {
    let record = staging.join(ADOPTION_SOURCE);
    let Ok(metadata) = fs::symlink_metadata(&record) else {
        return;
    };
    if !metadata.file_type().is_file() || metadata.len() > MAX_ADOPTION_SOURCE_BYTES {
        return;
    }
    let Ok(file) = crate::storage::open_private_file_in(&record) else {
        return;
    };
    let Ok(bytes) =
        crate::bounded_io::read_bounded_file_with(file, MAX_ADOPTION_SOURCE_BYTES, || (), |_| ())
    else {
        return;
    };
    let Ok(source) = String::from_utf8(bytes) else {
        return;
    };
    let source = PathBuf::from(source);
    if !source.is_absolute()
        || check_root(&source).is_err()
        || !fs::symlink_metadata(&source).is_ok_and(|metadata| metadata.file_type().is_dir())
    {
        return;
    }
    let model = staging.join("model");
    if !fs::symlink_metadata(&model).is_ok_and(|metadata| metadata.file_type().is_dir()) {
        return;
    }
    let Ok(entries) = fs::read_dir(model) else {
        return;
    };
    for entry in entries.flatten() {
        let name = entry.file_name();
        if name == MANIFEST_FILE || !entry.file_type().is_ok_and(|kind| kind.is_file()) {
            continue;
        }
        let target = source.join(&name);
        if matches!(fs::symlink_metadata(&target), Err(error) if error.kind() == io::ErrorKind::NotFound)
        {
            let _ = fs::rename(entry.path(), target);
        }
    }
}

#[cfg(all(unix, test))]
fn restore_interrupted_adoption(staging: &Path) {
    let Some(parent) = staging.parent() else {
        return;
    };
    let Some(name) = staging.file_name() else {
        return;
    };
    let Ok(parent) = crate::storage::open_private_directory(parent) else {
        return;
    };
    let Ok(staging) = crate::storage::open_private_directory_at(&parent, name) else {
        return;
    };
    restore_interrupted_adoption_at(&staging);
}

#[cfg(unix)]
fn restore_interrupted_adoption_at(staging: &File) {
    use std::os::unix::ffi::OsStrExt;

    let record = OsStr::new(ADOPTION_SOURCE);
    let Ok(file) = crate::storage::open_private_file_at(staging, record) else {
        return;
    };
    let Ok(bytes) =
        crate::bounded_io::read_bounded_file_with(file, MAX_ADOPTION_SOURCE_BYTES, || (), |_| ())
    else {
        return;
    };
    let Ok(source) = String::from_utf8(bytes) else {
        return;
    };
    let source = PathBuf::from(source);
    if !source.is_absolute() || check_root(&source).is_err() {
        return;
    }
    let Ok(source_directory) = crate::storage::open_private_directory(&source) else {
        return;
    };
    let Ok(model_directory) =
        crate::storage::open_private_directory_at(staging, OsStr::new("model"))
    else {
        return;
    };
    let Ok(entries) = rustix::fs::Dir::read_from(&model_directory) else {
        return;
    };
    for entry in entries.flatten() {
        let bytes = entry.file_name().to_bytes();
        if bytes == b"." || bytes == b".." || bytes == MANIFEST_FILE.as_bytes() {
            continue;
        }
        let name = OsStr::from_bytes(bytes);
        if crate::storage::open_private_file_at(&model_directory, name).is_err() {
            continue;
        }
        let _ = move_file_noclobber_at(&model_directory, name, &source_directory);
    }
}

#[cfg(unix)]
fn move_file_noclobber_at(
    source_directory: &File,
    name: &OsStr,
    destination_directory: &File,
) -> io::Result<bool> {
    #[cfg(any(target_os = "linux", target_os = "android"))]
    {
        match rustix::fs::renameat_with(
            source_directory,
            name,
            destination_directory,
            name,
            rustix::fs::RenameFlags::NOREPLACE,
        ) {
            Ok(()) => Ok(true),
            Err(rustix::io::Errno::EXIST) => Ok(false),
            Err(error) => Err(error.into()),
        }
    }
    #[cfg(not(any(target_os = "linux", target_os = "android")))]
    {
        match rustix::fs::linkat(
            source_directory,
            name,
            destination_directory,
            name,
            rustix::fs::AtFlags::empty(),
        ) {
            Ok(()) => {
                rustix::fs::unlinkat(source_directory, name, rustix::fs::AtFlags::empty())?;
                Ok(true)
            }
            Err(rustix::io::Errno::EXIST) => Ok(false),
            Err(error) => Err(error.into()),
        }
    }
}

#[cfg(all(unix, test))]
fn remove_leftover(path: &Path) {
    let Some(parent) = path.parent() else {
        return;
    };
    let Some(name) = path.file_name() else {
        return;
    };
    let Ok(directory) = crate::storage::open_private_directory(parent) else {
        return;
    };
    let _ = crate::storage::remove_private_tree_at(&directory, name);
}

#[cfg(not(unix))]
fn remove_leftover(path: &Path) {
    let Ok(metadata) = fs::symlink_metadata(path) else {
        return;
    };
    if metadata.is_dir() {
        let _ = fs::remove_dir_all(path);
    } else {
        let _ = fs::remove_file(path);
    }
}

/// `https://mirror/` + original URL, the prefix form ghproxy-style mirrors take.
fn mirrored(mirror: &str, url: &str) -> String {
    if mirror.is_empty() {
        url.to_owned()
    } else {
        format!("{}/{}", mirror.trim_end_matches('/'), url)
    }
}

/// One response body and the byte offset of the resource it starts at.
pub(crate) struct Fetched<'a> {
    pub(crate) reader: Box<dyn Read + 'a>,
    /// 0 for a whole body; the requested offset when the server honoured the range.
    pub(crate) offset: u64,
}

/// Where archive and extra bytes come from. Injected so tests never touch the network.
pub(crate) trait Fetcher {
    /// The bytes of `url` from `offset` on. A nonzero `offset` is a resume request (an HTTP `Range`); a source that cannot serve a range answers with the whole body, which `Fetched::offset` reports as 0.
    fn fetch<'a>(&'a self, url: &str, offset: u64) -> Result<Fetched<'a>, LocalModelError>;
}

pub(crate) struct HttpFetcher {
    client: reqwest::blocking::Client,
}

impl HttpFetcher {
    pub(crate) fn new() -> Result<Self, LocalModelError> {
        Self::build(true)
    }

    /// `https_only` is false only for the loopback test server, which speaks plain HTTP and must not go through a proxy from the environment.
    fn build(https_only: bool) -> Result<Self, LocalModelError> {
        // 模型和资源包从 GitHub release 与镜像下载，都是 https 公网地址，按用户的网络代理设置走；
        // 只有回环测试服务用明文 http，仍然直连。
        let builder = reqwest::blocking::Client::builder();
        let builder = if https_only {
            crate::proxy::configure_blocking(builder)
                .map_err(|error| LocalModelError::Network(error.to_string()))?
        } else {
            builder.no_proxy()
        };
        let client = builder
            .https_only(https_only)
            // GitHub release assets redirect to their CDN; a redirect that leaves HTTPS is refused.
            .redirect(reqwest::redirect::Policy::custom(|attempt| {
                if attempt.previous().len() >= 10 {
                    attempt.error("too many redirects")
                } else if attempt.url().scheme() != "https" {
                    attempt.error("redirect left https")
                } else {
                    attempt.follow()
                }
            }))
            .connect_timeout(Duration::from_secs(30))
            // In the blocking client this bounds each read rather than the whole transfer, so a stalled connection fails without capping a slow but steady download.
            .timeout(Duration::from_secs(60))
            .user_agent(concat!("msime/", env!("CARGO_PKG_VERSION")))
            .build()
            .map_err(|error| LocalModelError::Network(error.to_string()))?;
        Ok(Self { client })
    }
}

impl Fetcher for HttpFetcher {
    fn fetch<'a>(&'a self, url: &str, offset: u64) -> Result<Fetched<'a>, LocalModelError> {
        let mut request = self.client.get(url);
        if offset > 0 {
            request = request.header(reqwest::header::RANGE, format!("bytes={offset}-"));
        }
        let response = request
            .send()
            .map_err(|error| LocalModelError::Network(error.without_url().to_string()))?;
        let status = response.status();
        if status == reqwest::StatusCode::RANGE_NOT_SATISFIABLE && offset > 0 {
            // 已有的部分不比文件短，或者源换了一份更短的字节：整份重新下载，最后照样按锁文件校验。
            return self.fetch(url, 0);
        }
        if status == reqwest::StatusCode::PARTIAL_CONTENT {
            let start = response
                .headers()
                .get(reqwest::header::CONTENT_RANGE)
                .and_then(|value| value.to_str().ok())
                .and_then(content_range_start);
            if offset == 0 || start != Some(offset) {
                return Err(LocalModelError::Network("unexpected content range".into()));
            }
            return Ok(Fetched {
                reader: Box::new(response),
                offset,
            });
        }
        if !status.is_success() {
            return Err(LocalModelError::HttpStatus(status.as_u16()));
        }
        Ok(Fetched {
            reader: Box::new(response),
            offset: 0,
        })
    }
}

/// 可变上游文件下载的结果：先把当前响应完整落到临时文件，取得这一次的长度和摘要，
/// 再交给固定资源安装器发布。它不复用固定摘要的断点文件，避免上游原地重传
/// 时把旧版本的半截文件续到新版本上。
pub(crate) struct DynamicDownload {
    pub(crate) path: tempfile::TempPath,
    pub(crate) artifact: crate::resources::Artifact,
}

/// 下载一个长度和内容会随上游替换、但格式有独立校验器的文件。
///
/// URL 仍然固定在审过的目录里；每次下载只接受 HTTPS、响应声明的完整长度和调用方的
/// 格式校验。镜像失败或拿到坏文件时继续尝试下一个来源，成功后返回本次实际摘要，供
/// `resource_packs` 写入安装清单。
pub(crate) fn download_dynamic_file(
    root: &Path,
    name: &str,
    url: &str,
    mirrors: &[&str],
    validator: fn(&Path) -> bool,
    progress: &mut dyn FnMut(InstallProgress),
    cancel: &AtomicBool,
) -> Result<DynamicDownload, LocalModelError> {
    check_install(root, name, mirrors)?;
    if !url.starts_with("https://") {
        return Err(LocalModelError::Network(
            "only https downloads are allowed".into(),
        ));
    }
    let client = HttpFetcher::new()?;
    download_dynamic_file_with(
        &client, root, name, url, mirrors, validator, progress, cancel,
    )
}

#[allow(clippy::too_many_arguments)]
fn download_dynamic_file_with(
    client: &HttpFetcher,
    root: &Path,
    name: &str,
    url: &str,
    mirrors: &[&str],
    validator: fn(&Path) -> bool,
    progress: &mut dyn FnMut(InstallProgress),
    cancel: &AtomicBool,
) -> Result<DynamicDownload, LocalModelError> {
    let mut sources = Vec::with_capacity(mirrors.len() + 1);
    sources.extend(
        mirrors
            .iter()
            .filter(|mirror| !mirror.is_empty())
            .map(|mirror| mirrored(mirror, url)),
    );
    sources.push(url.to_owned());

    let mut failure = None;
    for source in sources {
        check_cancel(cancel)?;
        let mut response = match client.client.get(&source).send() {
            Ok(response) => response,
            Err(error) => {
                failure = Some(LocalModelError::Network(error.without_url().to_string()));
                continue;
            }
        };
        let status = response.status();
        if status != reqwest::StatusCode::OK {
            failure = Some(LocalModelError::HttpStatus(status.as_u16()));
            continue;
        }
        let Some(expected) = response.content_length() else {
            failure = Some(LocalModelError::SizeMismatch(name.to_owned()));
            continue;
        };
        let mut temporary = tempfile::NamedTempFile::new_in(root)?;
        let mut hasher = Sha256::new();
        let mut received = 0u64;
        let mut buffer = vec![0u8; CHUNK];
        let mut last = 0u64;
        let mut failed = None;
        loop {
            check_cancel(cancel)?;
            let read = match response.read(&mut buffer) {
                Ok(0) => break,
                Ok(read) => read,
                Err(error) if error.kind() == io::ErrorKind::Interrupted => continue,
                Err(error) => {
                    failed = Some(LocalModelError::Network(error.to_string()));
                    break;
                }
            };
            received = received.saturating_add(read as u64);
            if received > expected {
                failed = Some(LocalModelError::SizeMismatch(name.to_owned()));
                break;
            }
            temporary.as_file_mut().write_all(&buffer[..read])?;
            hasher.update(&buffer[..read]);
            if received == expected
                || received.saturating_sub(last) >= (expected / 200).max(CHUNK as u64)
            {
                last = received;
                progress(InstallProgress {
                    stage: "download",
                    downloaded: received,
                    total: expected,
                });
            }
        }
        if let Some(error) = failed {
            failure = Some(error);
            continue;
        }
        if received != expected {
            failure = Some(LocalModelError::SizeMismatch(name.to_owned()));
            continue;
        }
        temporary.as_file().sync_all()?;
        if !validator(temporary.path()) {
            failure = Some(LocalModelError::FormatMismatch(name.to_owned()));
            continue;
        }
        let digest = hex::encode(hasher.finalize());
        return Ok(DynamicDownload {
            path: temporary.into_temp_path(),
            artifact: crate::resources::Artifact {
                name: name.to_owned(),
                url: url.to_owned(),
                sha256: digest,
                size: expected,
            },
        });
    }
    Err(failure.unwrap_or_else(|| LocalModelError::MissingFile(name.to_owned())))
}

/// `bytes <start>-<end>/<total>` -> start.
fn content_range_start(value: &str) -> Option<u64> {
    let (start, _) = value.trim().strip_prefix("bytes ")?.split_once('-')?;
    start.trim().parse().ok()
}

pub(crate) fn install_model(
    root: &Path,
    model: &CatalogModel,
    mirrors: &[&str],
    fetcher: &dyn Fetcher,
    progress: &mut dyn FnMut(InstallProgress),
    cancel: &AtomicBool,
) -> Result<PathBuf, LocalModelError> {
    check_root(root)?;
    if !mirrors
        .iter()
        .all(|mirror| crate::preferences::valid_model_mirror(mirror))
    {
        return Err(LocalModelError::InvalidMirror);
    }
    let _lock = acquire_model_lock(root, cancel)?;
    #[cfg(unix)]
    remove_leftovers_at(_lock.root(), &model.id);
    #[cfg(not(unix))]
    remove_leftovers(root, &model.id);
    let staging_path = root.join(format!(".staging-{}-{}", model.id, unique_suffix()));
    #[cfg(unix)]
    let staging = Staging::new_at(staging_path, _lock.root())?;
    #[cfg(not(unix))]
    let staging = Staging::new(staging_path)?;
    staging.create()?;
    let model_dir = staging.path.join("model");
    staging.create_child(OsStr::new("model"))?;
    #[cfg(unix)]
    let model_directory = Some(staging.open_child(OsStr::new("model"))?);
    #[cfg(unix)]
    let staging_directory = Some(staging.open_directory()?);
    #[cfg(not(unix))]
    let model_directory = None;

    let total = model.archive.size;
    let archive = staging.path.join("archive.tar.bz2");
    #[cfg(unix)]
    let archive_name = OsStr::new("archive.tar.bz2");
    #[cfg(unix)]
    let (archive_digest, archive_reader) = {
        let staging_directory = staging_directory.as_ref().expect("unix staging handle");
        let mut last = 0u64;
        let (digest, _) = crate::storage::write_private_file_at_with(
            staging_directory,
            archive_name,
            |mut file| {
                let digest = download_from_mirrors(
                    fetcher,
                    mirrors,
                    &model.archive.url,
                    total,
                    &model.archive.sha256,
                    &mut file,
                    cancel,
                    &mut |downloaded| {
                        if downloaded == total
                            || downloaded - last >= (total / 200).max(CHUNK as u64)
                        {
                            last = downloaded;
                            progress(InstallProgress {
                                stage: "download",
                                downloaded,
                                total,
                            });
                        }
                    },
                )?;
                Ok::<(File, String), LocalModelError>((file, digest))
            },
        )?;
        let reader = crate::storage::open_private_file_at(staging_directory, archive_name)?;
        (digest, reader)
    };
    #[cfg(not(unix))]
    let digest = {
        let mut file = create_private_file(&archive)?;
        let mut last = 0u64;
        download_from_mirrors(
            fetcher,
            mirrors,
            &model.archive.url,
            total,
            &model.archive.sha256,
            &mut file,
            cancel,
            &mut |downloaded| {
                // About two hundred updates over the whole download is smooth enough for a bar and cheap to deliver across a C or IPC boundary.
                if downloaded == total || downloaded - last >= (total / 200).max(CHUNK as u64) {
                    last = downloaded;
                    progress(InstallProgress {
                        stage: "download",
                        downloaded,
                        total,
                    });
                }
            },
        )?
    };
    progress(InstallProgress {
        stage: "verify",
        downloaded: total,
        total,
    });
    #[cfg(unix)]
    let digest = archive_digest.as_str();
    if !digest.eq_ignore_ascii_case(&model.archive.sha256) {
        return Err(LocalModelError::ChecksumMismatch(
            model.archive.name.clone(),
        ));
    }

    extract(
        &archive,
        model,
        &catalog().exclude,
        &model_dir,
        model_directory.as_ref(),
        #[cfg(unix)]
        Some(&archive_reader),
        #[cfg(not(unix))]
        None,
        progress,
        cancel,
    )?;
    #[cfg(unix)]
    crate::storage::remove_private_tree_at(
        staging_directory.as_ref().expect("unix staging handle"),
        archive_name,
    )?;
    #[cfg(not(unix))]
    fs::remove_file(&archive)?;

    for extra in &model.extra {
        check_cancel(cancel)?;
        let name = single_component(&extra.name)
            .ok_or_else(|| LocalModelError::UnsafeArchive(extra.name.clone()))?;
        let destination = model_dir.join(&name);
        match (&extra.resource, &extra.url) {
            (Some(resource), _) => {
                let bytes = EMBEDDED_RESOURCES
                    .iter()
                    .find(|(name, _)| name == resource)
                    .map(|(_, bytes)| *bytes)
                    .ok_or_else(|| LocalModelError::MissingFile(resource.clone()))?;
                // 到这里说明用户的压缩包按长度认出、整份校验、解压全过了，长度或摘要对不上的一定是编进二进制的这份资源，不是用户的文件；单独的码让页面能和下载中断、文件被改区分开。
                if bytes.len() as u64 != extra.size
                    || !hex::encode(Sha256::digest(bytes)).eq_ignore_ascii_case(&extra.sha256)
                {
                    return Err(LocalModelError::EmbeddedResourceMismatch(
                        extra.name.clone(),
                    ));
                }
                #[cfg(unix)]
                if let Some(model_directory) = model_directory.as_ref() {
                    crate::storage::write_private_file_at(
                        model_directory,
                        OsStr::new(&name),
                        bytes,
                    )?;
                    continue;
                }
                write_private_bytes(&destination, bytes)?;
            }
            (None, Some(url)) => {
                #[cfg(unix)]
                if let Some(model_directory) = model_directory.as_ref() {
                    crate::storage::write_private_file_at_with(
                        model_directory,
                        OsStr::new(&name),
                        |mut file| {
                            download_from_mirrors(
                                fetcher,
                                mirrors,
                                url,
                                extra.size,
                                &extra.sha256,
                                &mut file,
                                cancel,
                                &mut |_| {},
                            )?;
                            Ok::<(File, ()), LocalModelError>((file, ()))
                        },
                    )?;
                    continue;
                }
                let mut file = create_private_file(&destination)?;
                download_from_mirrors(
                    fetcher,
                    mirrors,
                    url,
                    extra.size,
                    &extra.sha256,
                    &mut file,
                    cancel,
                    &mut |_| {},
                )?;
            }
            (None, None) => return Err(LocalModelError::MissingFile(extra.name.clone())),
        }
    }

    for relative in model.files.values() {
        let components = relative_components(relative)
            .ok_or_else(|| LocalModelError::UnsafeArchive(relative.clone()))?;
        #[cfg(unix)]
        if let Some(model_directory) = model_directory.as_ref() {
            if !model_path_exists_at(model_directory, &components) {
                return Err(LocalModelError::MissingFile(relative.clone()));
            }
            continue;
        }
        let path = components
            .iter()
            .fold(model_dir.clone(), |path, part| path.join(part));
        if !path.exists() {
            return Err(LocalModelError::MissingFile(relative.clone()));
        }
    }
    check_cancel(cancel)?;
    #[cfg(unix)]
    if let Some(model_directory) = model_directory.as_ref() {
        write_manifest_at(model_directory, &model.manifest)?;
    } else {
        write_manifest(&model_dir, &model.manifest)?;
    }
    #[cfg(not(unix))]
    write_manifest(&model_dir, &model.manifest)?;
    #[cfg(unix)]
    let target = publish_at(root, _lock.root(), &model.id, &model_dir)?;
    #[cfg(not(unix))]
    let target = publish(root, &model.id, &model_dir)?;
    progress(InstallProgress {
        stage: "done",
        downloaded: total,
        total,
    });
    Ok(target)
}

/// 把 `msime-model.json` 写进暂存目录；它总是该目录里最后写入的文件，有它才算安装完整。
fn write_manifest(dir: &Path, manifest: &Value) -> Result<(), LocalModelError> {
    let manifest = serde_json::to_vec_pretty(manifest).map_err(io::Error::other)?;
    let mut file = create_private_file(&dir.join(MANIFEST_FILE))?;
    file.write_all(&manifest)?;
    file.sync_all()?;
    Ok(())
}

#[cfg(unix)]
fn write_manifest_at(directory: &File, manifest: &Value) -> Result<(), LocalModelError> {
    let manifest = serde_json::to_vec_pretty(manifest).map_err(io::Error::other)?;
    crate::storage::write_private_file_at(directory, OsStr::new(MANIFEST_FILE), &manifest)?;
    Ok(())
}

/// 把完整的暂存目录移到 `<root>/<id>`：先把旧安装改名挪开，移动失败时再挪回来，成功后删除旧安装。
#[cfg(not(unix))]
fn publish(root: &Path, id: &str, staged: &Path) -> Result<PathBuf, LocalModelError> {
    publish_by_path(root, id, staged)
}

#[cfg(unix)]
fn ensure_root_still_current(root: &Path, opened: &File) -> Result<(), LocalModelError> {
    use std::os::unix::fs::MetadataExt;

    let current = crate::storage::open_private_directory(root)?;
    let opened_metadata = opened.metadata()?;
    let current_metadata = current.metadata()?;
    if opened_metadata.dev() != current_metadata.dev()
        || opened_metadata.ino() != current_metadata.ino()
    {
        return Err(LocalModelError::InvalidRoot);
    }
    Ok(())
}

#[cfg(unix)]
fn publish_at(
    root: &Path,
    root_directory: &File,
    id: &str,
    staged: &Path,
) -> Result<PathBuf, LocalModelError> {
    ensure_root_still_current(root, root_directory)?;
    let aside = root.join(format!(".old-{}-{}", id, unique_suffix()));
    let staging_parent = staged.parent().ok_or(LocalModelError::InvalidRoot)?;
    let staging_directory = crate::storage::open_private_directory_at(
        root_directory,
        staging_parent
            .file_name()
            .ok_or(LocalModelError::InvalidRoot)?,
    )?;
    let staged_name = staged.file_name().ok_or(LocalModelError::InvalidRoot)?;
    let replaced = match rustix::fs::renameat(
        root_directory,
        OsStr::new(id),
        root_directory,
        aside.file_name().expect("generated aside name"),
    ) {
        Ok(()) => true,
        Err(rustix::io::Errno::NOENT) => false,
        Err(error) => return Err(io::Error::from(error).into()),
    };
    let publish_result = rustix::fs::renameat(
        &staging_directory,
        staged_name,
        root_directory,
        OsStr::new(id),
    )
    .map_err(io::Error::from);
    if let Err(error) = publish_result {
        if replaced {
            let _ = rustix::fs::renameat(
                root_directory,
                aside.file_name().expect("generated aside name"),
                root_directory,
                OsStr::new(id),
            );
        }
        return Err(error.into());
    }
    finish_publish(
        root,
        root_directory,
        id,
        replaced.then(|| aside.file_name().expect("generated aside name")),
        &staging_directory,
        staged_name,
    )
}

#[cfg(unix)]
fn finish_publish(
    root: &Path,
    root_directory: &File,
    id: &str,
    aside: Option<&OsStr>,
    staging_directory: &File,
    staged_name: &OsStr,
) -> Result<PathBuf, LocalModelError> {
    if let Err(error) = ensure_root_still_current(root, root_directory) {
        rustix::fs::renameat(
            root_directory,
            OsStr::new(id),
            staging_directory,
            staged_name,
        )
        .map_err(io::Error::from)?;
        if let Some(aside) = aside {
            rustix::fs::renameat(root_directory, aside, root_directory, OsStr::new(id))
                .map_err(io::Error::from)?;
        }
        return Err(error);
    }
    if let Some(aside) = aside {
        let _ = crate::storage::remove_private_tree_at(root_directory, aside);
    }
    Ok(root.join(id))
}

#[cfg(not(unix))]
fn publish_by_path(root: &Path, id: &str, staged: &Path) -> Result<PathBuf, LocalModelError> {
    let target = root.join(id);
    let aside = root.join(format!(".old-{}-{}", id, unique_suffix()));
    let replaced = if fs::symlink_metadata(&target).is_ok() {
        match fs::rename(&target, &aside) {
            Ok(()) => true,
            // 目录里有别的进程正映射着的文件（输入法在每个装了它的进程里映射 `.gram`）时，Windows 不允许改名这个目录；改不成目录就逐文件换，见 [`replace_pack_files_by_path`]。
            Err(error) if pack_files_are_in_use(&error) => {
                replace_pack_files_by_path(&target, staged)?;
                return Ok(target);
            }
            Err(error) => return Err(error.into()),
        }
    } else {
        false
    };
    if let Err(error) = fs::rename(staged, &target) {
        if replaced {
            let _ = fs::rename(&aside, &target);
        }
        return Err(error.into());
    }
    if replaced {
        remove_leftover(&aside);
    }
    Ok(target)
}

/// 发布时目录改不了名（里面有别的进程正映射着的文件）就逐文件换：把暂存目录里的新文件改名到原名，同名旧文件先改名成 `<name>.old-<uuid>` 留着。任何一步失败按相反顺序改回去，模型目录和暂存目录都回到原样。
///
/// 只改名，不打开旧文件写入：已经打开的映射照旧读原来的字节。清单最后换——`installed_file` 和资源包列表都看它判断装没装完。旧文件仍被映射时删不掉，留给下次安装的 [`remove_leftovers`]。
///
/// 旧安装里有、这次没交换的成员改名到 `<name>.old-<uuid>` 再删；删不掉（还被装载着）就留在旁边等下次清理，不算发布失败。
#[cfg(not(unix))]
fn replace_pack_files_by_path(target: &Path, staged: &Path) -> Result<(), LocalModelError> {
    let mut names: Vec<std::ffi::OsString> = fs::read_dir(staged)?
        .collect::<io::Result<Vec<_>>>()?
        .into_iter()
        .map(|entry| entry.file_name())
        .collect();
    names.sort();
    // 清单最后换：换到一半失败时目录里还是上一份完整的安装。
    if let Some(position) = names
        .iter()
        .position(|name| name == OsStr::new(MANIFEST_FILE))
    {
        let manifest = names.remove(position);
        names.push(manifest);
    }
    let mut swapped: Vec<(std::ffi::OsString, Option<std::ffi::OsString>)> = Vec::new();
    for name in &names {
        match swap_pack_file(target, staged, name) {
            Ok(aside) => swapped.push((name.clone(), aside)),
            Err(error) => {
                let mut stuck = Vec::new();
                for (name, aside) in swapped.into_iter().rev() {
                    if fs::rename(target.join(&name), staged.join(&name)).is_err()
                        || aside.is_some_and(|aside| {
                            fs::rename(target.join(aside), target.join(&name)).is_err()
                        })
                    {
                        stuck.push(name.to_string_lossy().into_owned());
                    }
                }
                if stuck.is_empty() {
                    return Err(error.into());
                }
                // 回滚没做完时目录里是新旧混合的一套，报告原来那次失败之外，把停在半路的文件写进错误里，别让用户只看到「无法写入模型文件」。
                return Err(io::Error::new(
                    error.kind(),
                    format!(
                        "{error}；回滚没有做完，这些文件停在新旧之间：{}",
                        stuck.join("、")
                    ),
                )
                .into());
            }
        }
    }
    // 成员集合变小后，旧的成员在新清单下不该再出现（比如按清单装载压缩包的包换了 DLL 名）。挪不动就当盘上多一个旧成员，新的一套仍是完整的。
    if let Ok(entries) = fs::read_dir(target) {
        for entry in entries.flatten() {
            let name = entry.file_name();
            if names.contains(&name) || is_aside_file_name(&name) {
                continue;
            }
            let aside = aside_file_name(&name);
            if fs::rename(entry.path(), target.join(&aside)).is_ok() {
                remove_leftover(&target.join(&aside));
            }
        }
    }
    for (_, aside) in swapped {
        if let Some(aside) = aside {
            remove_leftover(&target.join(aside));
        }
    }
    let _ = fs::remove_dir(staged);
    Ok(())
}

/// 把 `staged/<name>` 换到 `target/<name>`，同名旧文件先让位；返回旧文件的新名字（没有旧文件、或旧文件被一步替换掉时是 `None`）。
#[cfg(not(unix))]
fn swap_pack_file(
    target: &Path,
    staged: &Path,
    name: &OsStr,
) -> io::Result<Option<std::ffi::OsString>> {
    if fs::symlink_metadata(target.join(name)).is_err() {
        fs::rename(staged.join(name), target.join(name))?;
        return Ok(None);
    }
    // 清单是最后一步，之后没有要回滚的东西；而且 `installed_file` 靠它在不在判装没装完。一步替换（Windows 的 `MoveFileEx` 带 `MOVEFILE_REPLACE_EXISTING`）胜过「先改名让位再改名进来」：后者两次改名之间目录里没有清单，那一刻查到的应用会当成没装。清单没人映射，替换不会被挡住；真被挡住（别的进程用不共享删除的句柄开着它）就落到下面。
    if name == OsStr::new(MANIFEST_FILE) && fs::rename(staged.join(name), target.join(name)).is_ok()
    {
        return Ok(None);
    }
    let mut aside = None;
    if fs::symlink_metadata(target.join(name)).is_ok() {
        let aside_name = aside_file_name(name);
        fs::rename(target.join(name), target.join(&aside_name))?;
        aside = Some(aside_name);
    }
    if let Err(error) = fs::rename(staged.join(name), target.join(name)) {
        if let Some(aside) = &aside {
            let _ = fs::rename(target.join(aside), target.join(name));
        }
        return Err(error);
    }
    Ok(aside)
}

/// 逐文件发布时旧文件改成的名字：`<name>.old-<16 位小写十六进制>`，与根目录下的 `.old-<id>-<uuid>` 区分开。
///
/// 后缀只需在同一个目录里唯一；Windows 的路径总长有上限，成员名已经很长时 32 位会把整个路径顶过 260 个字符。
#[cfg(not(unix))]
fn aside_file_name(name: &OsStr) -> std::ffi::OsString {
    let mut aside = name.to_os_string();
    aside.push(format!(".old-{}", &unique_suffix()[..16]));
    aside
}

/// 是不是 [`aside_file_name`] 改出来的名字。只认整整 16 位小写十六进制，别的名字不当自己的残留删。
#[cfg(not(unix))]
fn is_aside_file_name(name: &OsStr) -> bool {
    name.to_str().is_some_and(|name| {
        name.rsplit_once(".old-").is_some_and(|(_, suffix)| {
            suffix.len() == 16
                && suffix
                    .bytes()
                    .all(|byte| byte.is_ascii_digit() || matches!(byte, b'a'..=b'f'))
        })
    })
}

/// 下载一组固定的文件（名称、URL、长度、SHA-256 都来自仓库里审过的锁文件）到 `<root>/<id>`，写入 `manifest` 作为 `msime-model.json` 并整体发布，替换之前的安装。阻塞调用，不要放在 UI 线程。
///
/// `mirrors` 是按顺序尝试的镜像前缀（`https://mirror/` 加原地址的形式，空串跳过），都失败后才用锁文件里的原地址。没下完的文件留在 `<downloads>/.partial-<id>/` 里，下次安装用 HTTP Range 接着下载；不论从哪个源下载，字节都按锁文件的长度和 SHA-256 校验。`downloads` 通常就是 `root`；iOS 上 `root` 在 App Group 里，宿主另给一个 App 自己容器里的目录（见 [`install_files_with`]）。
#[allow(clippy::too_many_arguments)]
pub fn install_files(
    root: &Path,
    downloads: &Path,
    id: &str,
    files: &[crate::resources::Artifact],
    manifest: &Value,
    mirrors: &[&str],
    progress: &mut dyn FnMut(InstallProgress),
    cancel: &AtomicBool,
) -> Result<PathBuf, LocalModelError> {
    install_files_with(
        root,
        downloads,
        id,
        files,
        manifest,
        mirrors,
        &HttpFetcher::new()?,
        progress,
        cancel,
    )
}

/// 安装 `id` 前的共同检查：根目录可信、镜像都是合法前缀、id 是单个可见的路径成分。
fn check_install(root: &Path, id: &str, mirrors: &[&str]) -> Result<(), LocalModelError> {
    check_root(root)?;
    if !mirrors
        .iter()
        .all(|mirror| crate::preferences::valid_model_mirror(mirror))
    {
        return Err(LocalModelError::InvalidMirror);
    }
    if single_component(id).is_none_or(|single| single != id) || id.starts_with('.') {
        return Err(LocalModelError::UnknownModel);
    }
    Ok(())
}

/// 下载阶段：取 `downloads` 的下载锁，打开 `<downloads>/.partial-<id>`。这时不碰模型目录，也不持它的锁。
fn open_downloads(
    downloads: &Path,
    id: &str,
    cancel: &AtomicBool,
) -> Result<(ModelLock, PartialDirectory), LocalModelError> {
    let lock = acquire_download_lock(downloads, cancel)?;
    #[cfg(unix)]
    let partials = partial_directory_at(downloads, lock.root(), id)?;
    #[cfg(not(unix))]
    let partials = partial_directory(downloads, id)?;
    Ok((lock, partials))
}

/// 发布阶段：取模型目录锁，清掉这个 id 被中断的安装留下的暂存目录和旧目录，建好 `<root>/.staging-<id>-*/model`。下载目录不是 `root` 时，顺带删掉旧版本留在 `<root>/.partial-<id>` 里、再也不会被续上的部分。
///
/// 字段按丢弃顺序排列：暂存目录先删，模型目录锁最后放。
struct Publishing {
    _staging: Staging,
    pack_directory: Option<File>,
    pack_dir: PathBuf,
    // 非 Unix 上发布按路径进行，不读锁里的目录句柄，只靠它持锁到结束。
    #[cfg_attr(not(unix), allow(dead_code))]
    lock: ModelLock,
}

fn begin_publishing(
    root: &Path,
    id: &str,
    partials: &PartialDirectory,
    cancel: &AtomicBool,
) -> Result<Publishing, LocalModelError> {
    let lock = acquire_model_lock(root, cancel)?;
    #[cfg(unix)]
    remove_leftovers_at(lock.root(), id);
    #[cfg(not(unix))]
    remove_leftovers(root, id);
    remove_stale_root_partials(root, &lock, id, partials);
    let staging_path = root.join(format!(".staging-{}-{}", id, unique_suffix()));
    #[cfg(unix)]
    let staging = Staging::new_at(staging_path, lock.root())?;
    #[cfg(not(unix))]
    let staging = Staging::new(staging_path)?;
    staging.create()?;
    let pack_dir = staging.path.join("model");
    staging.create_child(OsStr::new("model"))?;
    #[cfg(unix)]
    let pack_directory = Some(staging.open_child(OsStr::new("model"))?);
    #[cfg(not(unix))]
    let pack_directory = None;
    Ok(Publishing {
        _staging: staging,
        pack_directory,
        pack_dir,
        lock,
    })
}

/// 续传目录在别处时，`<root>/.partial-<id>` 是改动前的版本留下的（#11975 之前续传目录总在 `root` 下），删掉。按打开的目录判断是不是同一个，不按路径字符串：同一个目录可能写成 `/var/...` 和 `/private/var/...`。
fn remove_stale_root_partials(
    root: &Path,
    lock: &ModelLock,
    id: &str,
    partials: &PartialDirectory,
) {
    let name = format!(".partial-{id}");
    #[cfg(unix)]
    {
        use std::os::unix::fs::MetadataExt;
        let Ok(stale) = crate::storage::open_private_directory_at(lock.root(), OsStr::new(&name))
        else {
            return;
        };
        let (Ok(stale), Ok(current)) = (stale.metadata(), partials.directory.metadata()) else {
            return;
        };
        if (stale.dev(), stale.ino()) != (current.dev(), current.ino()) {
            let _ = crate::storage::remove_private_tree_at(lock.root(), OsStr::new(&name));
        }
        let _ = root;
    }
    #[cfg(not(unix))]
    {
        let _ = lock;
        let stale = root.join(&name);
        if stale != partials.path() && fs::symlink_metadata(&stale).is_ok() {
            remove_leftover(&stale);
        }
    }
}

/// 不变量：已经发布的文件永远不会被重新打开写入。输入法会内存映射 msime-japanese.dat，原地改写会让正在使用的映射读到半新半旧的内容甚至触发 SIGBUS；所以新文件一律写进暂存目录再发布（Unix 上整体改名替换旧目录，Windows 上目录被占用时逐文件改名），旧文件只被改名和删除，已打开的句柄仍能读到原来的字节。
///
/// 分两段（#11975）：先只持 `downloads` 的下载锁，把每个文件下载、续传并校验到 `<downloads>/.partial-<id>`；全部下完才取 `root` 的模型目录锁，在锁内建暂存目录、移入文件、写清单并发布。iOS 上 `root` 在 App Group 共享容器里，持着那里的文件锁等网络时 App 一被挂起就会被系统以 `0xdead10cc` 结束，所以宿主把 `downloads` 放在 App 自己的容器里；其他平台 `downloads` 就是 `root`。下载锁始终在模型目录锁之前取，两段之间不放下载锁，搬运时续传文件不会被另一次安装改动。
#[allow(clippy::too_many_arguments)]
pub(crate) fn install_files_with(
    root: &Path,
    downloads: &Path,
    id: &str,
    files: &[crate::resources::Artifact],
    manifest: &Value,
    mirrors: &[&str],
    fetcher: &dyn Fetcher,
    progress: &mut dyn FnMut(InstallProgress),
    cancel: &AtomicBool,
) -> Result<PathBuf, LocalModelError> {
    check_install(root, id, mirrors)?;
    let (_download_lock, partials) = open_downloads(downloads, id, cancel)?;
    let result = download_and_publish(
        root, id, files, manifest, mirrors, fetcher, progress, cancel, &partials,
    );
    if result.is_err() {
        // 只删空目录：还有没下完的文件时留着它给下次续传。
        partials.remove_if_empty();
    }
    result
}

#[allow(clippy::too_many_arguments)]
fn download_and_publish(
    root: &Path,
    id: &str,
    files: &[crate::resources::Artifact],
    manifest: &Value,
    mirrors: &[&str],
    fetcher: &dyn Fetcher,
    progress: &mut dyn FnMut(InstallProgress),
    cancel: &AtomicBool,
    partials: &PartialDirectory,
) -> Result<PathBuf, LocalModelError> {
    let total = files
        .iter()
        .fold(0u64, |sum, file| sum.saturating_add(file.size));
    let mut offset = 0u64;
    let mut last = 0u64;
    let mut downloaded_files = Vec::with_capacity(files.len());
    for file in files {
        check_cancel(cancel)?;
        let name = single_component(&file.name)
            .filter(|single| *single == file.name)
            .ok_or_else(|| LocalModelError::UnsafeArchive(file.name.clone()))?;
        let partial = partial_path(partials.path(), file)?;
        let partial_name = partial.file_name().ok_or(LocalModelError::InvalidRoot)?;
        download_from_sources(
            fetcher,
            mirrors,
            file,
            partials,
            partial_name,
            cancel,
            &mut |n| {
                let downloaded = offset + n;
                if downloaded == total
                    || downloaded.abs_diff(last) >= (total / 200).max(CHUNK as u64)
                {
                    last = downloaded;
                    progress(InstallProgress {
                        stage: "download",
                        downloaded,
                        total,
                    });
                }
            },
        )?;
        downloaded_files.push((partial, name));
        offset += file.size;
    }
    // 下载全部结束才取模型目录锁。
    let publishing = begin_publishing(root, id, partials, cancel)?;
    let pack_dir = &publishing.pack_dir;
    let pack_directory = publishing.pack_directory.as_ref();
    progress(InstallProgress {
        stage: "verify",
        downloaded: total,
        total,
    });
    #[cfg(unix)]
    if let Some(pack_directory) = pack_directory {
        write_manifest_at(pack_directory, manifest)?;
    } else {
        write_manifest(pack_dir, manifest)?;
    }
    #[cfg(not(unix))]
    write_manifest(pack_dir, manifest)?;
    check_cancel(cancel)?;
    // 确认没有取消之后才把下完的文件移进暂存目录：暂存目录在失败时会被整个删掉，所以之后移动或发布失败时要把改名移过去的文件放回 `.partial-<id>`，留给下次用。复制过去的（续传目录在另一个文件系统上）原件还在，不用放回。
    let mut renamed = Vec::with_capacity(downloaded_files.len());
    let published = downloaded_files
        .iter()
        .try_for_each(|(partial, name)| {
            let partial_name = partial.file_name().ok_or(LocalModelError::InvalidRoot)?;
            if move_partial_into_pack(partials, partial_name, pack_dir, name, pack_directory)? {
                renamed.push((partial_name, name));
            }
            Ok::<(), LocalModelError>(())
        })
        .and_then(|()| {
            #[cfg(unix)]
            {
                publish_at(root, publishing.lock.root(), id, pack_dir)
            }
            #[cfg(not(unix))]
            {
                publish(root, id, pack_dir)
            }
        });
    let target = match published {
        Ok(target) => target,
        Err(error) => {
            for (partial_name, name) in &renamed {
                let _ = move_pack_file_back(partials, name, pack_dir, partial_name, pack_directory);
            }
            return Err(error);
        }
    };
    drop(publishing);
    partials.remove_tree();
    progress(InstallProgress {
        stage: "done",
        downloaded: total,
        total,
    });
    Ok(target)
}

/// 把下完的文件放进暂存目录。同一个文件系统上改名、不复制，返回 `true`；改名失败（续传目录和模型目录不在同一个文件系统上，或系统不允许跨容器改名）时复制一份并落盘，原件留在 `.partial-<id>` 里，返回 `false`。
fn move_partial_into_pack(
    partials: &PartialDirectory,
    partial_name: &OsStr,
    pack_dir: &Path,
    name: &str,
    pack_directory: Option<&File>,
) -> io::Result<bool> {
    #[cfg(unix)]
    if let Some(pack_directory) = pack_directory {
        if rustix::fs::renameat(
            &partials.directory,
            partial_name,
            pack_directory,
            OsStr::new(name),
        )
        .is_ok()
        {
            return Ok(true);
        }
        let mut input = partials.open_read(partial_name)?;
        crate::storage::write_private_file_at_with(
            pack_directory,
            OsStr::new(name),
            |mut output| {
                io::copy(&mut input, &mut output)?;
                Ok::<(File, ()), io::Error>((output, ()))
            },
        )?;
        return Ok(false);
    }
    #[cfg(not(unix))]
    let _ = pack_directory;
    if fs::rename(partials.path().join(partial_name), pack_dir.join(name)).is_ok() {
        return Ok(true);
    }
    let mut input = partials.open_read(partial_name)?;
    let mut output = create_private_file(&pack_dir.join(name))?;
    io::copy(&mut input, &mut output)?;
    output.sync_all()?;
    Ok(false)
}

fn move_pack_file_back(
    partials: &PartialDirectory,
    name: &str,
    pack_dir: &Path,
    partial_name: &OsStr,
    pack_directory: Option<&File>,
) -> io::Result<()> {
    #[cfg(unix)]
    if let Some(pack_directory) = pack_directory {
        return rustix::fs::renameat(
            pack_directory,
            OsStr::new(name),
            &partials.directory,
            partial_name,
        )
        .map_err(io::Error::from);
    }
    #[cfg(not(unix))]
    let _ = pack_directory;
    fs::rename(pack_dir.join(name), partials.path().join(partial_name))
}

#[cfg(unix)]
fn move_adopted_file_at(source: &File, destination: &File, name: &OsStr) -> io::Result<()> {
    rustix::fs::renameat(source, name, destination, name).map_err(io::Error::from)
}

/// 下载一个固定的上游归档（ZIP，名称、URL、长度、SHA-256 来自锁文件），取出 `members` 列出的成员，作为 `files` 里同名的文件安装到 `<root>/<id>`。每个取出的文件按 `files` 里它自己的长度和 SHA-256 校验，归档本身也先按锁文件校验；归档的下载和 [`install_files`] 一样按 `mirrors` 换源、用 HTTP Range 续传到 `<downloads>/.partial-<id>`，下载时不持模型目录锁。进度的 `download` 阶段按归档字节计，取出成员时报 `verify`。
#[allow(clippy::too_many_arguments)]
pub fn install_archive_members(
    root: &Path,
    downloads: &Path,
    id: &str,
    archive: &crate::resources::Artifact,
    members: &[(String, String)],
    files: &[crate::resources::Artifact],
    manifest: &Value,
    mirrors: &[&str],
    progress: &mut dyn FnMut(InstallProgress),
    cancel: &AtomicBool,
) -> Result<PathBuf, LocalModelError> {
    install_archive_members_with(
        root,
        downloads,
        id,
        archive,
        members,
        files,
        manifest,
        mirrors,
        &HttpFetcher::new()?,
        progress,
        cancel,
    )
}

/// 两段的分法与 [`install_files_with`] 相同：归档在下载锁下下载到 `<downloads>/.partial-<id>`，取到模型目录锁之后才建暂存目录、从归档里取出成员并发布。
#[allow(clippy::too_many_arguments)]
pub(crate) fn install_archive_members_with(
    root: &Path,
    downloads: &Path,
    id: &str,
    archive: &crate::resources::Artifact,
    members: &[(String, String)],
    files: &[crate::resources::Artifact],
    manifest: &Value,
    mirrors: &[&str],
    fetcher: &dyn Fetcher,
    progress: &mut dyn FnMut(InstallProgress),
    cancel: &AtomicBool,
) -> Result<PathBuf, LocalModelError> {
    check_install(root, id, mirrors)?;
    let (_download_lock, partials) = open_downloads(downloads, id, cancel)?;
    let result = download_and_extract(
        root, id, archive, members, files, manifest, mirrors, fetcher, progress, cancel, &partials,
    );
    if result.is_err() {
        partials.remove_if_empty();
    }
    result
}

#[allow(clippy::too_many_arguments)]
fn download_and_extract(
    root: &Path,
    id: &str,
    archive: &crate::resources::Artifact,
    members: &[(String, String)],
    files: &[crate::resources::Artifact],
    manifest: &Value,
    mirrors: &[&str],
    fetcher: &dyn Fetcher,
    progress: &mut dyn FnMut(InstallProgress),
    cancel: &AtomicBool,
    partials: &PartialDirectory,
) -> Result<PathBuf, LocalModelError> {
    let total = archive.size;
    let partial = partial_path(partials.path(), archive)?;
    let partial_name = partial.file_name().ok_or(LocalModelError::InvalidRoot)?;
    let mut last = 0u64;
    download_from_sources(
        fetcher,
        mirrors,
        archive,
        partials,
        partial_name,
        cancel,
        &mut |downloaded| {
            if downloaded == total || downloaded.abs_diff(last) >= (total / 200).max(CHUNK as u64) {
                last = downloaded;
                progress(InstallProgress {
                    stage: "download",
                    downloaded,
                    total,
                });
            }
        },
    )?;
    // 下载全部结束才取模型目录锁。
    let publishing = begin_publishing(root, id, partials, cancel)?;
    let pack_dir = &publishing.pack_dir;
    let pack_directory = publishing.pack_directory.as_ref();
    #[cfg(not(unix))]
    let _ = pack_directory;
    progress(InstallProgress {
        stage: "verify",
        downloaded: total,
        total,
    });
    let mut zip = zip::ZipArchive::new(BufReader::new(partials.open_read(partial_name)?))
        .map_err(|error| LocalModelError::UnsafeArchive(error.to_string()))?;
    for file in files {
        check_cancel(cancel)?;
        let name = single_component(&file.name)
            .filter(|single| *single == file.name)
            .ok_or_else(|| LocalModelError::UnsafeArchive(file.name.clone()))?;
        let member = members
            .iter()
            .find(|(_, installed)| *installed == file.name)
            .map(|(member, _)| member.as_str())
            .ok_or_else(|| LocalModelError::MissingFile(file.name.clone()))?;
        let mut entry = zip
            .by_name(member)
            .map_err(|_| LocalModelError::MissingFile(member.to_owned()))?;
        if !entry.is_file() {
            return Err(LocalModelError::UnsafeArchive(member.to_owned()));
        }
        #[cfg(unix)]
        if let Some(pack_directory) = pack_directory {
            crate::storage::write_private_file_at_with(
                pack_directory,
                OsStr::new(&name),
                |output| {
                    Ok::<(File, ()), LocalModelError>((
                        extract_archive_member(&mut entry, output, file, cancel)?,
                        (),
                    ))
                },
            )?;
        } else {
            extract_archive_member(
                &mut entry,
                create_private_file(&pack_dir.join(&name))?,
                file,
                cancel,
            )?;
        }
        #[cfg(not(unix))]
        extract_archive_member(
            &mut entry,
            create_private_file(&pack_dir.join(&name))?,
            file,
            cancel,
        )?;
        // 取出的是原生库：Android 14 起动态加载的代码文件必须只读，发布前去掉写权限。替换和删除只改目录项，不受影响。
        #[cfg(unix)]
        {
            let output = if let Some(pack_directory) = pack_directory {
                crate::storage::open_private_file_at(pack_directory, OsStr::new(&name))?
            } else {
                crate::storage::open_private_file_in(&pack_dir.join(&name))?
            };
            rustix::fs::fchmod(&output, rustix::fs::Mode::from_raw_mode(0o444))
                .map_err(io::Error::from)?;
        }
    }
    drop(zip);
    #[cfg(unix)]
    if let Some(pack_directory) = pack_directory {
        write_manifest_at(pack_directory, manifest)?;
    } else {
        write_manifest(pack_dir, manifest)?;
    }
    #[cfg(not(unix))]
    write_manifest(pack_dir, manifest)?;
    check_cancel(cancel)?;
    #[cfg(unix)]
    let target = publish_at(root, publishing.lock.root(), id, pack_dir)?;
    #[cfg(not(unix))]
    let target = publish(root, id, pack_dir)?;
    drop(publishing);
    // 归档只是来源，取完就删。
    partials.remove_tree();
    progress(InstallProgress {
        stage: "done",
        downloaded: total,
        total,
    });
    Ok(target)
}

/// 把 `source` 里已有的 `files` 收编为 `<root>/<id>` 的安装：同文件系统内改名移进暂存目录，在那里按 `files` 的长度和 SHA-256 校验，写入 `manifest` 后整体发布。在暂存目录里校验，校验过的字节就是发布出去的字节，来源目录之后再怎么变也影响不到。任何一步失败，已移走的文件都改名放回 `source`，不发布任何东西；进程在中途被杀时，暂存目录里的来源记录让下一次收编或安装这个包时先把文件放回 `source`。`source` 必须是 UTF-8 的绝对路径。
pub(crate) fn adopt_files(
    root: &Path,
    id: &str,
    files: &[crate::resources::Artifact],
    manifest: &Value,
    source: &Path,
) -> Result<PathBuf, LocalModelError> {
    check_install(root, id, &[])?;
    if !source.is_absolute() {
        return Err(LocalModelError::InvalidRoot);
    }
    check_root(source)?;
    let record = source.to_str().ok_or(LocalModelError::InvalidRoot)?;
    // 收编只移动本机已有的文件，调用方没有取消入口，照旧等到锁放开。
    let _lock = acquire_model_lock(root, &AtomicBool::new(false))?;
    // 先放回上一次被打断的收编移走的文件，再检查来源里有没有这组文件。
    #[cfg(unix)]
    remove_leftovers_at(_lock.root(), id);
    #[cfg(not(unix))]
    remove_leftovers(root, id);
    #[cfg(unix)]
    let source_directory = crate::storage::open_private_directory(source)?;
    let mut names = Vec::with_capacity(files.len());
    for file in files {
        let name = single_component(&file.name)
            .filter(|single| *single == file.name)
            .ok_or_else(|| LocalModelError::UnsafeArchive(file.name.clone()))?;
        // 只收编普通文件：符号链接可能把外面的文件带进资源包。
        #[cfg(unix)]
        match crate::storage::open_private_file_at(&source_directory, OsStr::new(&name)) {
            Ok(file) if file.metadata()?.is_file() => {}
            Ok(_) => return Err(LocalModelError::UnsafeArchive(file.name.clone())),
            Err(error) if error.kind() == io::ErrorKind::NotFound => {
                return Err(LocalModelError::MissingFile(file.name.clone()))
            }
            Err(error)
                if error.kind() == io::ErrorKind::InvalidInput
                    || error.raw_os_error() == Some(libc::ELOOP) =>
            {
                return Err(LocalModelError::UnsafeArchive(file.name.clone()))
            }
            Err(error) => return Err(error.into()),
        }
        #[cfg(not(unix))]
        match fs::symlink_metadata(source.join(&name)) {
            Ok(metadata) if metadata.file_type().is_file() => {}
            Ok(_) => return Err(LocalModelError::UnsafeArchive(file.name.clone())),
            Err(error) if error.kind() == io::ErrorKind::NotFound => {
                return Err(LocalModelError::MissingFile(file.name.clone()))
            }
            Err(error) => return Err(error.into()),
        }
        names.push(name);
    }
    let staging_path = root.join(format!(".staging-{}-{}", id, unique_suffix()));
    #[cfg(unix)]
    let staging = Staging::new_at(staging_path, _lock.root())?;
    #[cfg(not(unix))]
    let staging = Staging::new(staging_path)?;
    staging.create()?;
    let pack_dir = staging.path.join("model");
    staging.create_child(OsStr::new("model"))?;
    #[cfg(unix)]
    let staging_directory = staging.open_directory()?;
    #[cfg(unix)]
    let pack_directory = staging.open_child(OsStr::new("model"))?;
    // 改名之前先落盘来源记录：进程在发布前被杀时，下次收编或安装这个包时按它把文件放回来源（[`restore_interrupted_adoption`]）。
    #[cfg(unix)]
    crate::storage::write_private_file_at(
        &staging_directory,
        OsStr::new(ADOPTION_SOURCE),
        record.as_bytes(),
    )?;
    #[cfg(not(unix))]
    let mut source_record = create_private_file(&staging.path.join(ADOPTION_SOURCE))?;
    #[cfg(not(unix))]
    source_record.write_all(record.as_bytes())?;
    #[cfg(not(unix))]
    source_record.sync_all()?;
    #[cfg(not(unix))]
    drop(source_record);

    #[cfg(unix)]
    let mut moved: Vec<OsString> = Vec::with_capacity(files.len());
    #[cfg(not(unix))]
    let mut moved: Vec<(PathBuf, PathBuf)> = Vec::with_capacity(files.len());
    let result = (|| {
        for name in &names {
            #[cfg(unix)]
            move_adopted_file_at(&source_directory, &pack_directory, OsStr::new(name))?;
            #[cfg(unix)]
            moved.push(OsString::from(name));
            #[cfg(not(unix))]
            let from = source.join(name);
            #[cfg(not(unix))]
            let to = pack_dir.join(name);
            #[cfg(not(unix))]
            fs::rename(&from, &to)?;
            #[cfg(not(unix))]
            moved.push((from, to));
        }
        for file in files {
            #[cfg(unix)]
            let mut input =
                crate::storage::open_private_file_at(&pack_directory, OsStr::new(&file.name))?;
            #[cfg(not(unix))]
            let path = pack_dir.join(&file.name);
            #[cfg(not(unix))]
            let mut input = crate::storage::open_private_file_in(&path)?;
            if input.metadata()?.len() != file.size {
                return Err(LocalModelError::SizeMismatch(file.name.clone()));
            }
            let mut hasher = Sha256::new();
            let mut buffer = vec![0u8; CHUNK];
            loop {
                let read = match input.read(&mut buffer) {
                    Ok(0) => break,
                    Ok(read) => read,
                    Err(error) if error.kind() == io::ErrorKind::Interrupted => continue,
                    Err(error) => return Err(error.into()),
                };
                hasher.update(&buffer[..read]);
            }
            if !hex::encode(hasher.finalize()).eq_ignore_ascii_case(&file.sha256) {
                return Err(LocalModelError::ChecksumMismatch(file.name.clone()));
            }
        }
        #[cfg(unix)]
        write_manifest_at(&pack_directory, manifest)?;
        #[cfg(not(unix))]
        write_manifest(&pack_dir, manifest)?;
        #[cfg(unix)]
        {
            publish_at(root, _lock.root(), id, &pack_dir)
        }
        #[cfg(not(unix))]
        {
            publish(root, id, &pack_dir)
        }
    })();
    if result.is_err() {
        #[cfg(unix)]
        for name in moved.iter().rev() {
            let _ = move_adopted_file_at(&pack_directory, &source_directory, name);
        }
        #[cfg(not(unix))]
        for (from, to) in moved.iter().rev() {
            let _ = fs::rename(to, from);
        }
    }
    result
}

struct PartialDirectory {
    path: PathBuf,
    #[cfg(unix)]
    directory: File,
    #[cfg(unix)]
    parent: File,
    #[cfg(unix)]
    name: std::ffi::OsString,
}

impl PartialDirectory {
    fn path(&self) -> &Path {
        &self.path
    }

    #[cfg(unix)]
    fn open_read_write(&self, name: &OsStr) -> io::Result<File> {
        let descriptor = rustix::fs::openat(
            &self.directory,
            name,
            rustix::fs::OFlags::RDWR
                | rustix::fs::OFlags::CREATE
                | rustix::fs::OFlags::NOFOLLOW
                | rustix::fs::OFlags::CLOEXEC
                | rustix::fs::OFlags::NONBLOCK,
            rustix::fs::Mode::from_raw_mode(0o600),
        )?;
        Ok(descriptor.into())
    }

    #[cfg(unix)]
    fn open_read(&self, name: &OsStr) -> io::Result<File> {
        crate::storage::open_private_file_at(&self.directory, name)
    }

    #[cfg(not(unix))]
    fn open_read(&self, name: &OsStr) -> io::Result<File> {
        crate::storage::open_private_file_in(&self.path.join(name))
    }

    #[cfg(not(unix))]
    fn open_read_write(&self, name: &OsStr) -> io::Result<File> {
        crate::storage::open_private_read_write_file(&self.path.join(name))
    }

    fn remove(&self, name: &OsStr) {
        #[cfg(unix)]
        let _ = crate::storage::remove_private_tree_at(&self.directory, name);
        #[cfg(not(unix))]
        remove_leftover(&self.path.join(name));
    }

    fn remove_tree(&self) {
        #[cfg(unix)]
        let _ = crate::storage::remove_private_tree_at(&self.parent, &self.name);
        #[cfg(not(unix))]
        let _ = fs::remove_dir_all(&self.path);
    }

    fn remove_if_empty(&self) {
        #[cfg(unix)]
        let _ = rustix::fs::unlinkat(&self.parent, &self.name, rustix::fs::AtFlags::REMOVEDIR);
        #[cfg(not(unix))]
        let _ = fs::remove_dir(&self.path);
    }

    fn contains_file(&self, name: &OsStr) -> bool {
        #[cfg(unix)]
        {
            crate::storage::open_private_file_at(&self.directory, name).is_ok()
        }
        #[cfg(not(unix))]
        {
            fs::symlink_metadata(self.path.join(name)).is_ok()
        }
    }
}

/// `<root>/.partial-<id>`：没下完的文件跨安装保留在这里，供下次续传。不以 `.staging-` 或 `.old-` 开头，所以 [`remove_leftovers`] 不会清掉它；不是真实目录（比如被换成符号链接）时先删掉再建。
fn partial_directory(root: &Path, id: &str) -> Result<PartialDirectory, LocalModelError> {
    #[cfg(unix)]
    {
        let root_directory = crate::storage::open_private_directory(root)?;
        partial_directory_at(root, &root_directory, id)
    }
    #[cfg(not(unix))]
    {
        let directory = root.join(format!(".partial-{id}"));
        match fs::symlink_metadata(&directory) {
            Ok(metadata) if metadata.file_type().is_dir() => {}
            Ok(_) => {
                remove_leftover(&directory);
                fs::create_dir(&directory)?;
            }
            Err(error) if error.kind() == io::ErrorKind::NotFound => fs::create_dir(&directory)?,
            Err(error) => return Err(error.into()),
        }
        Ok(PartialDirectory { path: directory })
    }
}

#[cfg(unix)]
fn partial_directory_at(
    root: &Path,
    root_directory: &File,
    id: &str,
) -> Result<PartialDirectory, LocalModelError> {
    let name = format!(".partial-{id}");
    let name = OsStr::new(&name);
    match crate::storage::open_private_directory_at(root_directory, name) {
        Ok(directory) => {
            return Ok(PartialDirectory {
                path: root.join(name),
                directory,
                parent: root_directory.try_clone()?,
                name: name.to_owned(),
            })
        }
        Err(error) if error.kind() == io::ErrorKind::NotFound => {}
        Err(_) => crate::storage::remove_private_tree_at(root_directory, name)?,
    }
    rustix::fs::mkdirat(root_directory, name, rustix::fs::Mode::from_raw_mode(0o700))
        .map_err(io::Error::from)?;
    let directory = crate::storage::open_private_directory_at(root_directory, name)?;
    Ok(PartialDirectory {
        path: root.join(name),
        directory,
        parent: root_directory.try_clone()?,
        name: name.to_owned(),
    })
}

/// 没下完的文件按锁文件里的 SHA-256 加文件名命名：锁文件换了一份字节时，旧的部分不会被拿来续传。调用方已确认 `file.name` 是单个路径成分。
fn partial_path(
    partials: &Path,
    file: &crate::resources::Artifact,
) -> Result<PathBuf, LocalModelError> {
    let digest = file.sha256.to_ascii_lowercase();
    if !crate::is_lower_hex(&digest, 64) {
        return Err(LocalModelError::ChecksumMismatch(file.name.clone()));
    }
    Ok(partials.join(format!("{digest}-{}", file.name)))
}

/// 按顺序从每个源下载 `file` 到 `partial`：先是 `mirrors` 里每个非空前缀加原地址，最后是原地址本身。一个源失败（网络、HTTP 状态、长度或摘要不符）就换下一个，取消和本地读写错误直接返回。
///
/// 已有部分时，不支持 Range、整份返回的源（不是最后一个）先跳过，不清空已有的字节：用户镜像排在最前面，它若不支持续传、又在半路停滞，每次检查都会把别的源已经下好的部分清掉，续传永远没有进展。所有源都失败后，再按原来的顺序让跳过的源从头下载一次，只有这一个源能连通时照样下得完。
fn download_from_sources(
    fetcher: &dyn Fetcher,
    mirrors: &[&str],
    file: &crate::resources::Artifact,
    partials: &PartialDirectory,
    partial_name: &OsStr,
    cancel: &AtomicBool,
    progress: &mut dyn FnMut(u64),
) -> Result<(), LocalModelError> {
    let mut sources = Vec::with_capacity(mirrors.len() + 1);
    sources.extend(
        mirrors
            .iter()
            .filter(|mirror| !mirror.is_empty())
            .map(|mirror| mirrored(mirror, &file.url)),
    );
    sources.push(file.url.clone());
    let last = sources.len() - 1;
    let mut failure = None;
    let mut skipped = Vec::new();
    for (index, url) in sources.iter().enumerate() {
        match download_resumable(
            fetcher,
            url,
            file,
            partials,
            partial_name,
            index == last,
            cancel,
            progress,
        ) {
            Ok(Attempt::Complete) => return Ok(()),
            Ok(Attempt::RangeIgnored) => skipped.push(url),
            Err(error @ (LocalModelError::Cancelled | LocalModelError::Io(_))) => {
                return Err(error)
            }
            Err(error) => failure = Some(error),
        }
    }
    for url in skipped {
        match download_resumable(
            fetcher,
            url,
            file,
            partials,
            partial_name,
            true,
            cancel,
            progress,
        ) {
            Ok(_) => return Ok(()),
            Err(error @ (LocalModelError::Cancelled | LocalModelError::Io(_))) => {
                return Err(error)
            }
            Err(error) => failure = Some(error),
        }
    }
    Err(failure.unwrap_or_else(|| LocalModelError::MissingFile(file.name.clone())))
}

/// [`download_resumable`] 一次尝试的结果。
enum Attempt {
    /// 文件已完整，长度和摘要都对。
    Complete,
    /// 已有部分时源不支持 Range、整份返回，而调用方不让这次从头下：没有读正文，已有的字节原样留着。
    RangeIgnored,
}

/// 把 `url` 下载到 `partial`，已有的部分用 HTTP Range 接着下。已有部分的字节从盘上重新哈希，所以中断时内存里的状态不必保存；源不支持 Range 时，`restart` 为真就从头下载，为假就不动已有的部分、报 [`Attempt::RangeIgnored`]。完整之后按锁文件的长度和 SHA-256 校验，摘要不符就删掉这份文件；长度不足（连接提前断开）时保留已收到的部分，下次接着下。已有部分不一定来自这个源（可能是别的源返回的错误页，或上次安装留下的），所以接着下的文件摘要不符时，删掉后从这个源从头再下一次，免得一个坏前缀让后面所有源都失败。`progress` 收到的是这个文件已有的字节数，包括续传前就在的部分。
#[allow(clippy::too_many_arguments)]
fn download_resumable(
    fetcher: &dyn Fetcher,
    url: &str,
    file: &crate::resources::Artifact,
    partials: &PartialDirectory,
    partial_name: &OsStr,
    restart: bool,
    cancel: &AtomicBool,
    progress: &mut dyn FnMut(u64),
) -> Result<Attempt, LocalModelError> {
    if !url.starts_with("https://") {
        return Err(LocalModelError::Network(
            "only https downloads are allowed".into(),
        ));
    }
    check_cancel(cancel)?;
    let expected = file.size;
    let mut output = match partials.open_read_write(partial_name) {
        Ok(output) => output,
        Err(error) if error.kind() == io::ErrorKind::InvalidInput => {
            partials.remove(partial_name);
            partials.open_read_write(partial_name)?
        }
        Err(error) => return Err(error.into()),
    };
    let metadata = output.metadata()?;
    let existing = if metadata.is_file() && metadata.len() <= expected {
        metadata.len()
    } else {
        drop(output);
        partials.remove(partial_name);
        output = partials.open_read_write(partial_name)?;
        0
    };
    let mut hasher = Sha256::new();
    let mut buffer = vec![0u8; CHUNK];
    let mut downloaded = 0u64;
    while downloaded < existing {
        check_cancel(cancel)?;
        let read = match output.read(&mut buffer) {
            Ok(0) => break,
            Ok(read) => read,
            Err(error) if error.kind() == io::ErrorKind::Interrupted => continue,
            Err(error) => return Err(error.into()),
        };
        hasher.update(&buffer[..read]);
        downloaded += read as u64;
    }
    if downloaded > 0 {
        progress(downloaded);
    }
    let mut resumed = downloaded > 0;
    if downloaded < expected {
        let fetched = fetcher.fetch(url, downloaded)?;
        if fetched.offset != downloaded {
            if fetched.offset != 0 {
                return Err(LocalModelError::Network("unexpected content range".into()));
            }
            if !restart {
                return Ok(Attempt::RangeIgnored);
            }
            // 源不支持续传，从头再来。
            output.set_len(0)?;
            output.seek(io::SeekFrom::Start(0))?;
            hasher = Sha256::new();
            downloaded = 0;
            resumed = false;
            progress(0);
        }
        let mut reader = fetched.reader;
        let mut writer = BufWriter::new(&mut output);
        loop {
            check_cancel(cancel)?;
            let read = match reader.read(&mut buffer) {
                Ok(0) => break,
                Ok(read) => read,
                Err(error) if error.kind() == io::ErrorKind::Interrupted => continue,
                Err(error) => return Err(LocalModelError::Network(error.to_string())),
            };
            downloaded += read as u64;
            if downloaded > expected {
                drop(writer);
                drop(output);
                partials.remove(partial_name);
                return Err(LocalModelError::SizeMismatch(url_file_name(url)));
            }
            hasher.update(&buffer[..read]);
            writer.write_all(&buffer[..read])?;
            progress(downloaded);
        }
        writer.flush()?;
    }
    output.sync_all()?;
    if downloaded != expected {
        return Err(LocalModelError::SizeMismatch(url_file_name(url)));
    }
    if !hex::encode(hasher.finalize()).eq_ignore_ascii_case(&file.sha256) {
        drop(output);
        partials.remove(partial_name);
        // 删不掉时不重试，否则会对着同一份坏前缀反复续传。
        if resumed && !partials.contains_file(partial_name) {
            // 文件已删掉，这次从零开始，不会再走到这里。
            progress(0);
            return download_resumable(
                fetcher,
                url,
                file,
                partials,
                partial_name,
                restart,
                cancel,
                progress,
            );
        }
        return Err(LocalModelError::ChecksumMismatch(file.name.clone()));
    }
    Ok(Attempt::Complete)
}

/// [`download_partial`] 交出的已校验文件。读完丢掉时删掉 `.partial-<id>` 里的这份文件（目录空了也一并删掉）：字节已经被调用方复制走，留着只占盘。
pub(crate) struct PartialFile {
    file: Option<File>,
    partials: PartialDirectory,
    name: std::ffi::OsString,
}

impl Read for PartialFile {
    fn read(&mut self, buffer: &mut [u8]) -> io::Result<usize> {
        match &mut self.file {
            Some(file) => file.read(buffer),
            None => Ok(0),
        }
    }
}

impl Drop for PartialFile {
    fn drop(&mut self) {
        // 先关句柄再删：Windows 不允许删除仍打开着的文件。
        drop(self.file.take());
        self.partials.remove(&self.name);
        self.partials.remove_if_empty();
    }
}

/// 把一个固定文件（名称、URL、长度、SHA-256 来自调用方已校验的清单）下载进 `<root>/.partial-<id>/`，按 `mirrors` 的顺序换源，已有的部分用 HTTP Range 接着下，规则与 [`install_files`] 逐文件下载相同。成功时交出这份已按长度和摘要校验过的文件，由调用方复制到自己的位置；失败（含取消）时没下完的部分留在原处，下次调用同一个文件时续传。
///
/// 给不经过模型目录发布的下载用（词库在线更新），所以不取模型目录锁，调用方自己保证同一个 `<root>/.partial-<id>` 同时只有一个下载。
pub(crate) fn download_partial(
    root: &Path,
    id: &str,
    file: &crate::resources::Artifact,
    mirrors: &[&str],
    fetcher: &dyn Fetcher,
    cancel: &AtomicBool,
    progress: &mut dyn FnMut(u64),
) -> Result<PartialFile, LocalModelError> {
    check_install(root, id, mirrors)?;
    if single_component(&file.name).is_none_or(|single| single != file.name) {
        return Err(LocalModelError::UnsafeArchive(file.name.clone()));
    }
    let partials = partial_directory(root, id)?;
    let partial = partial_path(partials.path(), file)?;
    let name = partial
        .file_name()
        .ok_or(LocalModelError::InvalidRoot)?
        .to_owned();
    if let Err(error) =
        download_from_sources(fetcher, mirrors, file, &partials, &name, cancel, progress)
    {
        partials.remove_if_empty();
        return Err(error);
    }
    let opened = partials.open_read(&name)?;
    Ok(PartialFile {
        file: Some(opened),
        partials,
        name,
    })
}

/// 删掉 `<root>/.partial-<id>/` 里不属于 `keep` 的没下完的文件，目录空了就删掉目录；目录不存在时什么也不做。`keep` 为空时清空整个目录。用来清理清单换了版本之后再也续不上的旧部分。
pub(crate) fn retain_partials(
    root: &Path,
    id: &str,
    keep: &[crate::resources::Artifact],
) -> Result<(), LocalModelError> {
    check_install(root, id, &[])?;
    let directory = root.join(format!(".partial-{id}"));
    if fs::symlink_metadata(&directory).is_err() {
        return Ok(());
    }
    let partials = partial_directory(root, id)?;
    let mut kept = Vec::with_capacity(keep.len());
    for file in keep {
        if let Some(name) = partial_path(partials.path(), file)?.file_name() {
            kept.push(name.to_owned());
        }
    }
    for entry in fs::read_dir(partials.path())? {
        let name = entry?.file_name();
        if !kept.contains(&name) {
            partials.remove(&name);
        }
    }
    partials.remove_if_empty();
    Ok(())
}

/// 读取 `<root>/<id>/msime-model.json`。只接受不超过 64 KiB 的普通文件，符号链接、目录或无法解析的内容都视为没有。
pub fn installed_manifest(root: &Path, id: &str) -> Option<Value> {
    if check_root(root).is_err() {
        return None;
    }
    if single_component(id).is_none_or(|single| single != id) || id.starts_with('.') {
        return None;
    }
    let directory = root.join(id);
    if !fs::symlink_metadata(&directory).ok()?.file_type().is_dir() {
        return None;
    }
    let path = directory.join(MANIFEST_FILE);
    let metadata = fs::symlink_metadata(&path).ok()?;
    if !metadata.file_type().is_file() || metadata.len() > MAX_MANIFEST_BYTES {
        return None;
    }
    let bytes = crate::bounded_io::read_bounded_file_with(
        crate::storage::open_private_file_in(&path).ok()?,
        MAX_MANIFEST_BYTES,
        || (),
        |_| (),
    )
    .ok()?;
    serde_json::from_slice(&bytes).ok()
}

/// `msime-model.json` 由安装器在本机写出，正常只有几 KB；限制大小，免得被替换的文件占用无界内存。
const MAX_MANIFEST_BYTES: u64 = 64 * 1024;

fn check_cancel(cancel: &AtomicBool) -> Result<(), LocalModelError> {
    if cancel.load(Ordering::Relaxed) {
        Err(LocalModelError::Cancelled)
    } else {
        Ok(())
    }
}

/// Stream `url` into `output`, hashing as it goes. Fails as soon as more than `expected` bytes arrive, and at the end on any shortfall. Returns the lowercase hex SHA-256.
fn download(
    fetcher: &dyn Fetcher,
    url: &str,
    expected: u64,
    output: &mut dyn Write,
    cancel: &AtomicBool,
    progress: &mut dyn FnMut(u64),
) -> Result<String, LocalModelError> {
    if !url.starts_with("https://") {
        return Err(LocalModelError::Network(
            "only https downloads are allowed".into(),
        ));
    }
    check_cancel(cancel)?;
    let mut reader = fetcher.fetch(url, 0)?.reader;
    let mut hasher = Sha256::new();
    let mut buffer = vec![0u8; CHUNK];
    let mut downloaded = 0u64;
    loop {
        check_cancel(cancel)?;
        let read = match reader.read(&mut buffer) {
            Ok(0) => break,
            Ok(read) => read,
            Err(error) if error.kind() == io::ErrorKind::Interrupted => continue,
            Err(error) => return Err(LocalModelError::Network(error.to_string())),
        };
        downloaded += read as u64;
        if downloaded > expected {
            return Err(LocalModelError::SizeMismatch(url_file_name(url)));
        }
        hasher.update(&buffer[..read]);
        output.write_all(&buffer[..read])?;
        progress(downloaded);
    }
    if downloaded != expected {
        return Err(LocalModelError::SizeMismatch(url_file_name(url)));
    }
    Ok(hex::encode(hasher.finalize()))
}

/// 按顺序从每个源把 `url` 下载进 `file`：先是 `mirrors` 里每个非空前缀加原地址，最后是原地址本身。每换一个源都把文件截断重写；长度或摘要不符、网络和 HTTP 错误都换下一个源，取消和本地读写错误直接返回。返回核对通过的小写十六进制 SHA-256。
#[allow(clippy::too_many_arguments)]
pub(crate) fn download_from_mirrors(
    fetcher: &dyn Fetcher,
    mirrors: &[&str],
    url: &str,
    expected_size: u64,
    expected_sha256: &str,
    file: &mut File,
    cancel: &AtomicBool,
    progress: &mut dyn FnMut(u64),
) -> Result<String, LocalModelError> {
    let mut sources: Vec<String> = mirrors
        .iter()
        .filter(|mirror| !mirror.is_empty())
        .map(|mirror| mirrored(mirror, url))
        .collect();
    sources.push(url.to_owned());
    let mut failure = None;
    for source in &sources {
        file.set_len(0)?;
        file.rewind()?;
        let mut output = BufWriter::new(&mut *file);
        let result = download(
            fetcher,
            source,
            expected_size,
            &mut output,
            cancel,
            progress,
        );
        output.flush()?;
        drop(output);
        match result {
            Ok(digest) if digest.eq_ignore_ascii_case(expected_sha256) => return Ok(digest),
            Ok(_) => failure = Some(LocalModelError::ChecksumMismatch(url_file_name(url))),
            Err(error @ (LocalModelError::Cancelled | LocalModelError::Io(_))) => {
                return Err(error)
            }
            Err(error) => failure = Some(error),
        }
    }
    Err(failure.unwrap_or_else(|| LocalModelError::MissingFile(url_file_name(url))))
}

fn url_file_name(url: &str) -> String {
    url.rsplit('/').next().unwrap_or_default().to_owned()
}

/// A path as plain, relative components: no root, prefix, `..`, empty or separator-bearing parts. `None` for anything else.
fn relative_components(path: &str) -> Option<Vec<String>> {
    let mut parts = Vec::with_capacity(relative_component_capacity(path));
    for component in Path::new(path).components() {
        match component {
            Component::CurDir => {}
            Component::Normal(part) => {
                let part = part.to_str()?;
                // A backslash or colon is an ordinary character on Unix and a separator or drive on Windows; refuse it on both so an archive extracts the same everywhere.
                if part.is_empty() || part.contains(['\\', ':']) {
                    return None;
                }
                parts.push(part.to_owned());
            }
            _ => return None,
        }
    }
    Some(parts)
}

fn relative_component_capacity(path: &str) -> usize {
    if path.is_empty() {
        return 0;
    }
    path.bytes()
        .filter(|byte| matches!(*byte, b'/' | b'\\'))
        .count()
        .saturating_add(1)
}

fn single_component(name: &str) -> Option<String> {
    let parts = relative_components(name)?;
    match parts.as_slice() {
        [single] => Some(single.clone()),
        _ => None,
    }
}

/// Counts bytes read from the compressed archive, for extraction progress.
struct Counting<R> {
    inner: R,
    count: Rc<Cell<u64>>,
}

fn copy_link_with_budget(
    source: &Path,
    destination: &Path,
    written: &mut u64,
    budget: u64,
) -> Result<(), LocalModelError> {
    // Keep the archive link target tied to the bytes we copy. The extracted
    // tree is user-visible while installation runs; a replacement symlink
    // between `metadata` and `fs::copy` must not redirect bytes outside it.
    let mut input = crate::storage::open_private_file_in(source)?;
    let size = input.metadata()?.len();
    let next = written
        .checked_add(size)
        .ok_or_else(|| LocalModelError::UnsafeArchive("archive expands too far".into()))?;
    if next > budget {
        return Err(LocalModelError::UnsafeArchive(
            "archive expands too far".into(),
        ));
    }
    let mut output = fs::OpenOptions::new()
        .write(true)
        .create_new(true)
        .open(destination)?;
    io::copy(&mut input, &mut output)?;
    *written = next;
    Ok(())
}

#[cfg(unix)]
fn open_or_create_directory_at(parent: &File, components: &[String]) -> io::Result<File> {
    let mut directory = parent.try_clone()?;
    for component in components {
        let name = OsStr::new(component);
        match crate::storage::open_private_directory_at(&directory, name) {
            Ok(next) => directory = next,
            Err(error) if error.kind() == io::ErrorKind::NotFound => {
                rustix::fs::mkdirat(&directory, name, rustix::fs::Mode::from_raw_mode(0o700))
                    .map_err(io::Error::from)?;
                directory = crate::storage::open_private_directory_at(&directory, name)?;
            }
            Err(error) => return Err(error),
        }
    }
    Ok(directory)
}

#[cfg(unix)]
fn open_model_parent_at(
    model_directory: &File,
    relative: &[String],
) -> io::Result<(File, OsString)> {
    let (name, parent) = relative
        .split_last()
        .ok_or_else(|| io::Error::new(io::ErrorKind::InvalidInput, "empty model path"))?;
    Ok((
        open_or_create_directory_at(model_directory, parent)?,
        OsString::from(name),
    ))
}

#[cfg(unix)]
fn copy_link_at_with_budget(
    model_directory: &File,
    source: &[String],
    destination: &[String],
    written: &mut u64,
    budget: u64,
) -> Result<(), LocalModelError> {
    let (source_parent, source_name) = open_model_parent_at(model_directory, source)?;
    let mut input = crate::storage::open_private_file_at(&source_parent, &source_name)?;
    let size = input.metadata()?.len();
    let next = written
        .checked_add(size)
        .ok_or_else(|| LocalModelError::UnsafeArchive("archive expands too far".into()))?;
    if next > budget {
        return Err(LocalModelError::UnsafeArchive(
            "archive expands too far".into(),
        ));
    }
    let (destination_parent, destination_name) =
        open_model_parent_at(model_directory, destination)?;
    crate::storage::write_private_file_at_with(
        &destination_parent,
        &destination_name,
        |mut output| {
            io::copy(&mut input, &mut output)?;
            Ok::<(File, ()), LocalModelError>((output, ()))
        },
    )?;
    *written = next;
    Ok(())
}

#[cfg(unix)]
fn model_path_exists_at(model_directory: &File, relative: &[String]) -> bool {
    let Some((name, parents)) = relative.split_last() else {
        return false;
    };
    let Ok(mut parent) = model_directory.try_clone() else {
        return false;
    };
    for component in relative.iter().take(parents.len()) {
        let Ok(next) = crate::storage::open_private_directory_at(&parent, OsStr::new(component))
        else {
            return false;
        };
        parent = next;
    }
    crate::storage::open_private_file_at(&parent, OsStr::new(name)).is_ok()
        || crate::storage::open_private_directory_at(&parent, OsStr::new(name)).is_ok()
}

impl<R: Read> Read for Counting<R> {
    fn read(&mut self, buffer: &mut [u8]) -> io::Result<usize> {
        let read = self.inner.read(buffer)?;
        self.count.set(self.count.get() + read as u64);
        Ok(read)
    }
}

/// Unpack the members the model needs from `archive` into `model_dir`. Members outside `archive.root`, or with absolute or `..` paths, or links that resolve outside the model, fail the install; members the model does not name are skipped. Links inside the model are materialised as copies so the result needs no symlink support on Windows.
#[allow(clippy::too_many_arguments)]
fn extract(
    archive: &Path,
    model: &CatalogModel,
    exclude: &[String],
    model_dir: &Path,
    model_directory: Option<&File>,
    archive_file: Option<&File>,
    progress: &mut dyn FnMut(InstallProgress),
    cancel: &AtomicBool,
) -> Result<(), LocalModelError> {
    #[cfg(not(unix))]
    let _ = (model_directory, archive_file);
    let total = model.archive.size;
    let consumed = Rc::new(Cell::new(0u64));
    #[cfg(unix)]
    let archive_input = if let Some(archive_file) = archive_file {
        archive_file.try_clone()?
    } else {
        crate::storage::open_private_file_in(archive)?
    };
    #[cfg(not(unix))]
    let archive_input = crate::storage::open_private_file_in(archive)?;
    let reader = Counting {
        inner: archive_input,
        count: consumed.clone(),
    };
    let decoder = bzip2::read::MultiBzDecoder::new(BufReader::with_capacity(CHUNK, reader));
    let mut tar = tar::Archive::new(decoder);
    let mut needed = Vec::with_capacity(model.files.len());
    needed.extend(
        model
            .files
            .values()
            .filter_map(|path| relative_components(path)),
    );
    let is_needed = |relative: &[String]| {
        needed
            .iter()
            .any(|wanted| relative.len() >= wanted.len() && relative[..wanted.len()] == wanted[..])
    };
    // Generous against the catalog's estimate, only there to stop a decompression bomb filling the disk.
    let budget = model
        .installed_size
        .saturating_mul(2)
        .saturating_add(256 * 1024 * 1024);
    let mut written = 0u64;
    // (destination, source), both model-relative: links are copied once every regular file is out.
    let mut pending: Vec<(Vec<String>, Vec<String>)> = Vec::new();
    let mut last_report = 0u64;
    let mut buffer = vec![0u8; CHUNK];
    progress(InstallProgress {
        stage: "extract",
        downloaded: 0,
        total,
    });
    let entries = tar.entries().map_err(unsafe_archive)?;
    for (index, entry) in entries.enumerate() {
        check_cancel(cancel)?;
        if index >= MAX_ARCHIVE_ENTRIES {
            return Err(LocalModelError::UnsafeArchive("too many members".into()));
        }
        let mut entry = entry.map_err(unsafe_archive)?;
        let raw_path = entry.path().map_err(unsafe_archive)?.into_owned();
        let display = raw_path.to_string_lossy().into_owned();
        let parts = raw_path
            .to_str()
            .and_then(relative_components)
            .ok_or_else(|| LocalModelError::UnsafeArchive(display.clone()))?;
        let relative = match parts.split_first() {
            Some((first, rest)) if *first == model.archive.root => rest.to_vec(),
            _ => return Err(LocalModelError::UnsafeArchive(display)),
        };
        if relative.is_empty()
            || exclude.iter().any(|excluded| *excluded == relative[0])
            || !is_needed(&relative)
        {
            continue;
        }
        let destination = relative
            .iter()
            .fold(model_dir.to_path_buf(), |path, part| path.join(part));
        let kind = entry.header().entry_type();
        if kind.is_dir() {
            #[cfg(unix)]
            if let Some(model_directory) = model_directory {
                open_or_create_directory_at(model_directory, &relative)?;
            } else {
                fs::create_dir_all(&destination)?;
            }
            #[cfg(not(unix))]
            fs::create_dir_all(&destination)?;
        } else if kind.is_file() || kind.is_contiguous() {
            #[cfg(unix)]
            if let Some(model_directory) = model_directory {
                let (parent, name) = open_model_parent_at(model_directory, &relative)?;
                crate::storage::write_private_file_at_with(&parent, &name, |output| {
                    let mut output = BufWriter::new(output);
                    loop {
                        check_cancel(cancel)?;
                        let read = match entry.read(&mut buffer) {
                            Ok(0) => break,
                            Ok(read) => read,
                            Err(error) if error.kind() == io::ErrorKind::Interrupted => continue,
                            Err(error) => return Err(unsafe_archive(error)),
                        };
                        written += read as u64;
                        if written > budget {
                            return Err(LocalModelError::UnsafeArchive(
                                "archive expands too far".into(),
                            ));
                        }
                        output.write_all(&buffer[..read])?;
                        let now = consumed.get().min(total);
                        if now - last_report >= (total / 200).max(CHUNK as u64) {
                            last_report = now;
                            progress(InstallProgress {
                                stage: "extract",
                                downloaded: now,
                                total,
                            });
                        }
                    }
                    let output = output.into_inner().map_err(|error| error.into_error())?;
                    Ok::<(File, ()), LocalModelError>((output, ()))
                })?;
            } else {
                if let Some(parent) = destination.parent() {
                    fs::create_dir_all(parent)?;
                }
                let mut output = BufWriter::new(create_private_file(&destination)?);
                loop {
                    check_cancel(cancel)?;
                    let read = match entry.read(&mut buffer) {
                        Ok(0) => break,
                        Ok(read) => read,
                        Err(error) if error.kind() == io::ErrorKind::Interrupted => continue,
                        Err(error) => return Err(unsafe_archive(error)),
                    };
                    written += read as u64;
                    if written > budget {
                        return Err(LocalModelError::UnsafeArchive(
                            "archive expands too far".into(),
                        ));
                    }
                    output.write_all(&buffer[..read])?;
                    let now = consumed.get().min(total);
                    if now - last_report >= (total / 200).max(CHUNK as u64) {
                        last_report = now;
                        progress(InstallProgress {
                            stage: "extract",
                            downloaded: now,
                            total,
                        });
                    }
                }
                output.flush()?;
            }
            #[cfg(not(unix))]
            {
                if let Some(parent) = destination.parent() {
                    fs::create_dir_all(parent)?;
                }
                let mut output = BufWriter::new(create_private_file(&destination)?);
                loop {
                    check_cancel(cancel)?;
                    let read = match entry.read(&mut buffer) {
                        Ok(0) => break,
                        Ok(read) => read,
                        Err(error) if error.kind() == io::ErrorKind::Interrupted => continue,
                        Err(error) => return Err(unsafe_archive(error)),
                    };
                    written += read as u64;
                    if written > budget {
                        return Err(LocalModelError::UnsafeArchive(
                            "archive expands too far".into(),
                        ));
                    }
                    output.write_all(&buffer[..read])?;
                    let now = consumed.get().min(total);
                    if now - last_report >= (total / 200).max(CHUNK as u64) {
                        last_report = now;
                        progress(InstallProgress {
                            stage: "extract",
                            downloaded: now,
                            total,
                        });
                    }
                }
                output.flush()?;
            }
        } else if kind.is_symlink() || kind.is_hard_link() {
            let target = entry
                .link_name()
                .map_err(unsafe_archive)?
                .and_then(|target| target.to_str().map(str::to_owned))
                .ok_or_else(|| LocalModelError::UnsafeArchive(display.clone()))?;
            let source = if kind.is_symlink() {
                // Relative to the link's own directory.
                resolve_inside(&relative[..relative.len() - 1], &target)
            } else {
                // A hard link names another member by its archive path.
                resolve_inside(&[], &target).and_then(|parts| match parts.split_first() {
                    Some((first, rest)) if *first == model.archive.root => Some(rest.to_vec()),
                    _ => None,
                })
            }
            .ok_or_else(|| LocalModelError::UnsafeArchive(format!("{display} -> {target}")))?;
            pending.push((relative, source));
        }
        // Device nodes, FIFOs and the like are never part of a model and are skipped.
    }
    for (destination, source) in pending {
        #[cfg(unix)]
        if let Some(model_directory) = model_directory {
            if !model_path_exists_at(model_directory, &source) {
                return Err(LocalModelError::UnsafeArchive(format!(
                    "{} -> {}",
                    destination.join("/"),
                    source.join("/")
                )));
            }
            copy_link_at_with_budget(model_directory, &source, &destination, &mut written, budget)?;
            continue;
        }
        let join = |parts: &[String]| {
            parts
                .iter()
                .fold(model_dir.to_path_buf(), |path, part| path.join(part))
        };
        let (from, to) = (join(&source), join(&destination));
        if !from.is_file() {
            return Err(LocalModelError::UnsafeArchive(format!(
                "{} -> {}",
                destination.join("/"),
                source.join("/")
            )));
        }
        if let Some(parent) = to.parent() {
            fs::create_dir_all(parent)?;
        }
        copy_link_with_budget(&from, &to, &mut written, budget)?;
    }
    progress(InstallProgress {
        stage: "extract",
        downloaded: total,
        total,
    });
    Ok(())
}

/// `target` resolved against `base` (both model-relative), or `None` if it is absolute or climbs above the model directory.
fn resolve_inside(base: &[String], target: &str) -> Option<Vec<String>> {
    let mut parts = base.to_vec();
    for component in Path::new(target).components() {
        match component {
            Component::CurDir => {}
            Component::ParentDir => {
                parts.pop()?;
            }
            Component::Normal(part) => {
                let part = part.to_str()?;
                if part.is_empty() || part.contains(['\\', ':']) {
                    return None;
                }
                parts.push(part.to_owned());
            }
            Component::RootDir | Component::Prefix(_) => return None,
        }
    }
    (!parts.is_empty()).then_some(parts)
}

fn unsafe_archive(error: io::Error) -> LocalModelError {
    LocalModelError::UnsafeArchive(error.to_string())
}

#[cfg(test)]
mod tests;
