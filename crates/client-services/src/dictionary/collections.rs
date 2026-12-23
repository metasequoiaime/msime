//! 命名词库：用户自建、导入或从社区安装的一组词条，可以单独启用和停用。
//!
//! Engine 只有一个用户词库，这里不改它，只在 client-services 里加一层集合的元数据；词条真正写进用户词库仍然走个人词库的跨进程队列（[`PersonalDictionaryStore`]），键盘在下一次同步时应用。
//!
//! 存储在 `<preferences_directory>/DictionaryCollections/` 下：`index.json` 是集合列表，`index.json.lock` 是整个目录的文件锁，每个集合的词条在 `<uuid>.json`（所以停用以后还能重新启用），`outbox.json` 是还没交给个人词库队列的增删。个人词库队列同时最多只接受 128 个未完成的请求，大型集合要分很多批送进去，所以启用和停用先记进待发送队列，再由 [`DictionaryCollectionsStore::flush`] 在队列有空位时一批批送出；每次修改之后也会顺手送一批。不属于任何集合的大批词（Android 本地备份恢复的个人词库）也借这个待发送队列分批送出，见 [`DictionaryCollectionsStore::queue_words`]。
//!
//! 待发送队列按词条身份（[`PersonalWord::identity`]）合并：同一个词先排了「加入」又排「删除」（或反过来）时，两者都还没送出，直接互相抵消。停用或删除一个集合时，只删除不属于任何其他已启用集合的词，Engine 自己学来的词不属于任何集合，不会被删掉。内置主词库不是集合，常开、不能停用。
//!
//! 集合加入的词在用户词库当前视图里本来就有（用户词、已发布词或其他保留行）时，键盘不改它，并在个人词库队列里留下回执（[`PersonalDictionaryState::already_present`](crate::dictionary::personal::PersonalDictionaryState::already_present)）。这里把回执记进 `preexisting.json`，停用、删除集合或从集合里删词时都不删这些词：它们不由集合所有。之后又有一次「加入」真正写进了词库（原词已被移除），这个词就不再算加入前已存在的词。

use crate::community::resource::{validate_resource, CommunityResource, CommunityResourceKind};
use crate::dictionary::import::{self, ImportError, ImportFailure, ImportFormat, ImportKind};
use crate::dictionary::personal::{
    PersonalDictionaryError, PersonalDictionaryStore, PersonalWord, PersonalWordKind,
    PersonalWordRequestStatus,
};
use crate::dictionary::scel::{self, ScelError};
use crate::file_lock;
use serde::{Deserialize, Serialize};
use std::collections::{BTreeMap, HashMap, HashSet};
#[cfg(not(unix))]
use std::io::Write;
use std::path::{Path, PathBuf};
use thiserror::Error;
use uuid::Uuid;

/// 集合目录在偏好目录里的名字。
pub const DIRECTORY_NAME: &str = "DictionaryCollections";
/// 最多的集合个数。
pub const MAX_COLLECTIONS: usize = 32;
/// 集合名最多的字符数。
pub const MAX_NAME_CHARS: usize = 32;
const WORDS_PAGE_SIZE: usize = 100;
/// 导入接受的格式，`load` 原样返回给界面。`txt` 是 `standard` 的别名（列的顺序读不出词条时自动换一种），`hans` 是每行一个汉字词、读音由宿主经 Engine 给出，`scel` 是搜狗细胞词库：它是二进制文件，只能经 `import` 动作的 `bytes_base64`（[`DictionaryCollectionsStore::import_scel`]）送来，按文本送来的 `scel` 一律不支持。
pub const IMPORT_FORMATS: [&str; 6] = ["txt", "standard", "windows", "hans", "rime", SCEL_FORMAT];
/// 搜狗细胞词库在格式清单和集合来源里的名字。
const SCEL_FORMAT: &str = "scel";
/// 内置主词库在请求里的 id 前缀（例如 `builtin:pinyin`）。它不是集合，任何修改都会被拒绝。
pub const BUILTIN_ID_PREFIX: &str = "builtin";
/// 一次导入的文本上限。
pub const MAX_IMPORT_TEXT_BYTES: usize = 16 * 1024 * 1024;
/// 词条正文的字节上限，与导入解析器相同。
const MAX_VALUE_BYTES: usize = 1024;
/// 个人词库队列同时接受的未完成请求数（`personal.rs` 的 `MAX_ACTIVE_REQUESTS`），也是一批最多送出的条数。
const PERSONAL_QUEUE_CAPACITY: usize = 128;
/// 直达 Engine 的单次有界事务上限；个人队列仍保持 128 项。
pub const ENGINE_BATCH_CAPACITY: usize = 4096;
const MAX_INDEX_BYTES: u64 = 1024 * 1024;
const MAX_COLLECTION_BYTES: u64 = 48 * 1024 * 1024;
const MAX_OUTBOX_BYTES: u64 = 96 * 1024 * 1024;
const INDEX_FILE: &str = "index.json";
const OUTBOX_FILE: &str = "outbox.json";
/// 不属于任何集合的词（[`DictionaryCollectionsStore::queue_words`]）在待发送队列里记的来源。它不在 `index.json` 里，所以不会出现在任何集合的待发送条数里。
const UNOWNED_WORDS: Uuid = Uuid::from_u128(0x6d73_696d_652d_6261_636b_7570_0000_0001);
/// 一次 [`DictionaryCollectionsStore::queue_words`] 最多收的词数；更多的词由调用方分几次送。
pub const MAX_QUEUED_WORDS: usize = 20_000;
const PREEXISTING_FILE: &str = "preexisting.json";
/// 一次 [`DictionaryCollectionsStore::third_party_matches`] 最多核对的词数，与社区词库一份最多的词条数相同。
pub const MAX_THIRD_PARTY_CANDIDATES: usize = 128;

/// 集合的来源。
#[derive(Clone, Debug, Deserialize, Eq, PartialEq, Serialize)]
#[serde(tag = "type", rename_all = "snake_case", deny_unknown_fields)]
pub enum CollectionSource {
    User,
    Import { format: String },
    Community { resource_id: Uuid, revision: u32 },
}

/// `index.json` 里的一项。
#[derive(Clone, Debug, Deserialize, Eq, PartialEq, Serialize)]
#[serde(deny_unknown_fields)]
pub struct CollectionMetadata {
    pub id: Uuid,
    pub name: String,
    pub kind: PersonalWordKind,
    pub source: CollectionSource,
    pub enabled: bool,
    pub entry_count: usize,
}

#[derive(Clone, Debug, Default, Deserialize, Eq, PartialEq, Serialize)]
#[serde(deny_unknown_fields)]
struct CollectionIndex {
    version: u32,
    collections: Vec<CollectionMetadata>,
}

#[derive(Clone, Debug, Deserialize, Eq, PartialEq, Serialize)]
#[serde(deny_unknown_fields)]
struct CollectionFile {
    id: Uuid,
    kind: PersonalWordKind,
    entries: Vec<PersonalWord>,
}

#[derive(Clone, Copy, Debug, Deserialize, Eq, PartialEq, Serialize)]
#[serde(rename_all = "snake_case")]
enum OutboxKind {
    Add,
    Remove,
}

#[derive(Clone, Debug, Deserialize, Eq, PartialEq, Serialize)]
#[serde(deny_unknown_fields)]
struct OutboxOperation {
    op: OutboxKind,
    collection: Uuid,
    word: PersonalWord,
    /// 这一次排队的标识，进 [`stable_collection_request_id`]。Engine 的回执永久保留，同一个词停用后再启用是内容相同的新操作，只按内容算请求号会命中上一次的回执而什么都不写。旧版本写下的待发项没有它，沿用当时的请求号，升级前后的重试仍对得上。
    #[serde(default, skip_serializing_if = "Option::is_none")]
    queued: Option<Uuid>,
}

#[derive(Default, Deserialize, Serialize)]
#[serde(deny_unknown_fields)]
struct OutboxFile {
    operations: Vec<OutboxOperation>,
}

#[derive(Serialize)]
struct OutboxFileRef<'a> {
    operations: OutboxOperations<'a>,
}

/// 序列化时只借用未发送的操作，避免每批复制整个大词库的编码和正文。
struct OutboxOperations<'a>(&'a Outbox);

impl Serialize for OutboxOperations<'_> {
    fn serialize<S: serde::Serializer>(
        &self,
        serializer: S,
    ) -> std::result::Result<S::Ok, S::Error> {
        serializer.collect_seq(self.0.operations())
    }
}

/// `preexisting.json`：集合加入之前用户词库当前视图里就有的词的身份，这些词不随集合删掉。
#[derive(Default, Deserialize, Serialize)]
#[serde(deny_unknown_fields)]
struct PreexistingFile {
    identities: Vec<String>,
}

/// 界面上的一个集合：元数据，加上还没交给个人词库队列的增删条数。
#[derive(Clone, Debug, Eq, PartialEq, Serialize)]
pub struct CollectionSummary {
    pub id: Uuid,
    pub name: String,
    pub kind: PersonalWordKind,
    pub source: CollectionSource,
    pub enabled: bool,
    pub entry_count: usize,
    pub pending: usize,
}

/// 一次导入里每一行的去向。行号从整份文本开头数起，失败原因只描述形状，不回显内容。
#[derive(Clone, Debug, Default, Eq, PartialEq, Serialize)]
pub struct CollectionImportReport {
    pub imported: usize,
    /// 与集合里已有的词条（或同一文件里更早的一行）相同而没有再加的行数。
    pub duplicates: usize,
    pub failed: usize,
    pub first_failures: Vec<ImportFailure>,
    /// 集合已满，后面的行没有读。
    pub truncated: bool,
    /// 按要求的列顺序读不出词条，按另一种顺序读了。
    pub swapped: bool,
}

/// 每次操作返回的整份视图。
#[derive(Clone, Debug, Eq, PartialEq, Serialize)]
pub struct DictionaryCollectionsView {
    pub collections: Vec<CollectionSummary>,
    pub formats: [&'static str; 6],
    /// 集合和不属于集合的词合计还没交给个人词库队列的增删条数。
    pub outbox_pending: usize,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub import: Option<CollectionImportReport>,
    /// 只在 `flush` 时给出：这次送进个人词库队列的条数。
    #[serde(skip_serializing_if = "Option::is_none")]
    pub sent: Option<usize>,
    /// 只在 `queue_words` 时给出：这次排进待发送队列的词数（不合规而跳过的不算）。
    #[serde(skip_serializing_if = "Option::is_none")]
    pub queued: Option<usize>,
    /// 只在 `third_party_matches` 时给出：候选词里出现在第三方词库导入的集合中的那些，按请求里的下标从小到大。
    #[serde(skip_serializing_if = "Option::is_none")]
    pub third_party_matches: Option<Vec<usize>>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub word_page: Option<CollectionWordPage>,
}

#[derive(Clone, Debug, Eq, PartialEq, Serialize)]
pub struct CollectionWordPage {
    pub id: Uuid,
    pub name: String,
    pub page: usize,
    pub page_count: usize,
    pub entries: Vec<PersonalWord>,
}

/// 一次操作，形状与 C ABI 的 `action` 相同（`operation` 区分种类）。集合 id 是字符串，内置词库的 `builtin:<kind>` 也能传进来并得到 `builtin_locked`。
#[derive(Clone, Debug, Deserialize, PartialEq)]
#[serde(tag = "operation", rename_all = "snake_case", deny_unknown_fields)]
pub enum DictionaryCollectionsAction {
    Load,
    ListWords {
        id: String,
        page: usize,
        #[serde(default)]
        query: String,
    },
    Create {
        name: String,
        kind: PersonalWordKind,
    },
    Rename {
        id: String,
        name: String,
    },
    Delete {
        id: String,
    },
    SetEnabled {
        id: String,
        enabled: bool,
    },
    DeleteMany {
        ids: Vec<String>,
    },
    SetEnabledMany {
        ids: Vec<String>,
        enabled: bool,
    },
    AddWords {
        id: String,
        entries: Vec<PersonalWord>,
    },
    RemoveWords {
        id: String,
        entries: Vec<PersonalWord>,
    },
    Import {
        #[serde(default)]
        id: Option<String>,
        #[serde(default)]
        name: Option<String>,
        kind: PersonalWordKind,
        format: String,
        #[serde(default)]
        text: Option<String>,
        #[serde(default)]
        bytes_base64: Option<String>,
    },
    InstallCommunity {
        resource: Box<CommunityResource>,
    },
    /// 不属于任何集合的词，见 [`DictionaryCollectionsStore::queue_words`]。
    QueueWords {
        entries: Vec<PersonalWord>,
    },
    Flush,
    /// 发布社区词库前的核对，见 [`DictionaryCollectionsStore::third_party_matches`]。只读，不改任何文件。
    ThirdPartyMatches {
        entries: Vec<PersonalWord>,
    },
}

/// `hans` 格式的读音来源。client-services 不依赖 Engine，宿主把 Engine 的「汉字转拼音」包成这个接口传进来。
pub trait HanReadings {
    /// `word` 的拼音编码（例如 `ni'hao`），给不出时为 `None`。
    fn pinyin(&self, word: &str) -> Option<String>;
}

#[derive(Debug, Error)]
pub enum DictionaryCollectionsError {
    #[error("dictionary collections storage failed")]
    Io(#[from] std::io::Error),
    #[error("dictionary collections are malformed; the files were left unchanged")]
    Corrupt,
    #[error("dictionary collection request is invalid")]
    Invalid,
    #[error("dictionary collection name is invalid")]
    InvalidName,
    #[error("dictionary collection import source conflicts with its target")]
    SourceConflict,
    #[error("dictionary collection limit reached")]
    Limit,
    #[error("dictionary collection was not found")]
    NotFound,
    #[error("the built-in dictionary is always enabled")]
    BuiltinLocked,
    #[error("dictionary import format is not supported")]
    UnsupportedFormat,
    #[error("dictionary import failed: {0}")]
    Import(ImportError),
    /// 二进制词库文件不完整或已损坏（越界、前后不一致），整份没有导入。
    #[error("dictionary import file is truncated or malformed")]
    Malformed,
    #[error("dictionary collections would exceed their size limit")]
    TooLarge,
    #[error("personal dictionary queue failed: {0}")]
    Personal(#[from] PersonalDictionaryError),
}

impl DictionaryCollectionsError {
    /// 交给宿主的稳定错误码。
    pub fn code(&self) -> &'static str {
        match self {
            Self::Io(_) => "collections_io",
            Self::Corrupt => "collections_corrupt",
            Self::Invalid => "collections_invalid",
            Self::InvalidName => "collections_name_invalid",
            Self::Limit => "collections_limit",
            Self::SourceConflict => "collections_source_conflict",
            Self::NotFound => "collections_not_found",
            Self::BuiltinLocked => "builtin_locked",
            Self::UnsupportedFormat | Self::Import(ImportError::UnsupportedFormat) => {
                "unsupported_format"
            }
            Self::Import(ImportError::Empty) => "import_empty",
            Self::Import(ImportError::TooLarge) | Self::TooLarge => "collections_too_large",
            Self::Import(ImportError::ControlCharacters) => "import_control_characters",
            Self::Import(ImportError::NoUsableRows) => "import_no_usable_rows",
            Self::Malformed => "import_malformed",
            Self::Personal(PersonalDictionaryError::Busy) => "personal_dictionary_busy",
            Self::Personal(_) => "personal_dictionary_failed",
        }
    }
}

type Result<T> = std::result::Result<T, DictionaryCollectionsError>;

/// 集合存储。`directory` 是偏好目录，`personal` 是个人词库队列。
pub struct DictionaryCollectionsStore {
    directory: PathBuf,
    personal: PersonalDictionaryStore,
}

struct CollectionsLock {
    directory: crate::file_lock::PrivateDirectory,
    _lock: crate::file_lock::ScopedFileLock,
}

/// 同一次有界同步中的集合刷新；作用域持有集合锁，各批发送后仍立即持久化。
pub struct CollectionFlush<'a> {
    store: &'a DictionaryCollectionsStore,
    lock: CollectionsLock,
    state: State,
}

/// 交给 Host API 直达 Engine 的集合编辑；请求 id 由集合内容稳定派生。
#[derive(Clone, Debug, Eq, PartialEq)]
pub struct CollectionEdit {
    pub request_id: String,
    pub previous: Option<PersonalWord>,
    pub replacement: Option<PersonalWord>,
}

/// Engine 已提交的集合编辑结果。
#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub enum CollectionEditApplied {
    Written,
    AlreadyPresent,
}

impl CollectionFlush<'_> {
    /// 收回执并发送下一批，不重新读取本作用域已经校验的集合。
    pub fn flush(&mut self) -> Result<DictionaryCollectionsView> {
        self.store
            .flush_state(&self.lock.directory, &mut self.state)
    }

    /// 在集合锁内把待发项交给宿主的 Engine 批量事务；失败项回退到旧个人队列。
    pub fn flush_with_engine<Apply>(
        &mut self,
        mut apply: Apply,
    ) -> Result<DictionaryCollectionsView>
    where
        Apply: FnMut(
            &[CollectionEdit],
        ) -> std::result::Result<
            Vec<std::result::Result<CollectionEditApplied, String>>,
            String,
        >,
    {
        self.store
            .flush_engine_state(&self.lock.directory, &mut self.state, &mut apply)
    }
}

impl DictionaryCollectionsStore {
    pub fn new(preferences_directory: impl AsRef<Path>, personal: PersonalDictionaryStore) -> Self {
        Self {
            directory: preferences_directory.as_ref().join(DIRECTORY_NAME),
            personal,
        }
    }

    /// 执行一个操作。`readings` 只有 `hans` 导入要用，没有时 `hans` 导入返回 `unsupported_format`。
    pub fn perform(
        &self,
        action: DictionaryCollectionsAction,
        readings: Option<&dyn HanReadings>,
    ) -> Result<DictionaryCollectionsView> {
        match action {
            DictionaryCollectionsAction::Load => self.load(),
            DictionaryCollectionsAction::ListWords { id, page, query } => {
                self.list_words(&id, page, &query)
            }
            DictionaryCollectionsAction::Create { name, kind } => self.create(&name, kind),
            DictionaryCollectionsAction::Rename { id, name } => self.rename(&id, &name),
            DictionaryCollectionsAction::Delete { id } => self.delete(&id),
            DictionaryCollectionsAction::SetEnabled { id, enabled } => {
                self.set_enabled(&id, enabled)
            }
            DictionaryCollectionsAction::DeleteMany { ids } => self.delete_many(&ids),
            DictionaryCollectionsAction::SetEnabledMany { ids, enabled } => {
                self.set_enabled_many(&ids, enabled)
            }
            DictionaryCollectionsAction::AddWords { id, entries } => self.add_words(&id, entries),
            DictionaryCollectionsAction::RemoveWords { id, entries } => {
                self.remove_words(&id, &entries)
            }
            DictionaryCollectionsAction::Import {
                id,
                name,
                kind,
                format,
                text,
                bytes_base64,
            } => match (format.as_str(), text, bytes_base64) {
                // 细胞词库只经字节送来；同时带着文本说明请求本身错了。
                (SCEL_FORMAT, text, Some(encoded)) if text.as_deref().is_none_or(str::is_empty) => {
                    let bytes = decode_scel_base64(&encoded)?;
                    self.import_scel(id.as_deref(), name.as_deref(), kind, &bytes)
                }
                (SCEL_FORMAT, _, _) => Err(DictionaryCollectionsError::Invalid),
                // 其余格式都是文本，带字节来的不认识。
                (_, _, Some(_)) => Err(DictionaryCollectionsError::UnsupportedFormat),
                (_, Some(text), None) => self.import(ImportRequest {
                    id: id.as_deref(),
                    name: name.as_deref(),
                    kind,
                    format: &format,
                    text: &text,
                    readings,
                }),
                (_, None, None) => Err(DictionaryCollectionsError::Invalid),
            },
            DictionaryCollectionsAction::InstallCommunity { resource } => {
                self.install_community(&resource)
            }
            DictionaryCollectionsAction::QueueWords { entries } => self.queue_words(entries),
            DictionaryCollectionsAction::Flush => self.flush(),
            DictionaryCollectionsAction::ThirdPartyMatches { entries } => {
                self.third_party_matches(&entries)
            }
        }
    }

    pub fn load(&self) -> Result<DictionaryCollectionsView> {
        let lock = self.lock()?;
        let state = self.read_state(&lock.directory)?;
        Ok(state.view())
    }

    /// 在同一把锁下取得分组名称和页内容。删除导致末页消失时回到当前的最后一页。
    fn list_words(&self, id: &str, page: usize, query: &str) -> Result<DictionaryCollectionsView> {
        let id = parse_id(id)?;
        let lock = self.lock()?;
        let state = self.read_state(&lock.directory)?;
        let metadata = state.metadata(id)?;
        let words = state.entries(id);
        let query = query.trim();
        let code: String = searchable_spelling(query).collect();
        let matches = words.iter().filter(|word| {
            word.value.contains(query)
                || (!code.is_empty() && {
                    let mut key = searchable_spelling(&word.key);
                    code.chars().all(|character| key.next() == Some(character))
                })
        });
        let count = if query.is_empty() {
            words.len()
        } else {
            matches.clone().count()
        };
        let page_count = count.div_ceil(WORDS_PAGE_SIZE);
        let page = page.min(page_count.saturating_sub(1));
        let start = page * WORDS_PAGE_SIZE;
        let entries = if query.is_empty() {
            words[start..(start + WORDS_PAGE_SIZE).min(count)].to_vec()
        } else {
            matches.skip(start).take(WORDS_PAGE_SIZE).cloned().collect()
        };
        let mut view = state.view();
        view.word_page = Some(CollectionWordPage {
            id,
            name: metadata.name.clone(),
            page,
            page_count,
            entries,
        });
        Ok(view)
    }

    pub fn create(&self, name: &str, kind: PersonalWordKind) -> Result<DictionaryCollectionsView> {
        valid_name(name)?;
        self.change(|state| {
            state.insert(name, kind, CollectionSource::User, Vec::new())?;
            Ok(())
        })
    }

    pub fn rename(&self, id: &str, name: &str) -> Result<DictionaryCollectionsView> {
        let id = parse_id(id)?;
        valid_name(name)?;
        self.change(|state| {
            state.metadata_mut(id)?.name = name.to_owned();
            Ok(())
        })
    }

    /// 删除集合；它若是启用的，先像停用一样排好需要删掉的词。
    pub fn delete(&self, id: &str) -> Result<DictionaryCollectionsView> {
        let id = parse_id(id)?;
        self.change(|state| {
            let index = state.position(id)?;
            if state.index.collections[index].enabled {
                state.disable(id)?;
            }
            state.index.collections.remove(index);
            state.entries.remove(&id);
            state.deleted.push(id);
            Ok(())
        })
    }

    pub fn set_enabled(&self, id: &str, enabled: bool) -> Result<DictionaryCollectionsView> {
        let id = parse_id(id)?;
        self.change(|state| {
            let metadata = state.metadata_mut(id)?;
            if metadata.enabled == enabled {
                return Ok(());
            }
            if enabled {
                state.metadata_mut(id)?.enabled = true;
                state.enable(id)
            } else {
                state.disable(id)?;
                state.metadata_mut(id)?.enabled = false;
                Ok(())
            }
        })
    }

    /// 往集合里加词。已有的同一个词（编码和词相同）不再加；集合是启用的时候，新词排进待发送队列。
    pub fn add_words(
        &self,
        id: &str,
        words: Vec<PersonalWord>,
    ) -> Result<DictionaryCollectionsView> {
        let id = parse_id(id)?;
        self.change(|state| {
            let kind = state.metadata(id)?.kind;
            for word in &words {
                valid_new_word(word, kind)?;
            }
            state.append(id, words)?;
            Ok(())
        })
    }

    pub fn remove_words(
        &self,
        id: &str,
        words: &[PersonalWord],
    ) -> Result<DictionaryCollectionsView> {
        let id = parse_id(id)?;
        if words.iter().any(|word| word.validate().is_err()) {
            return Err(DictionaryCollectionsError::Invalid);
        }
        self.change(|state| {
            let identities: HashSet<String> = words.iter().map(PersonalWord::identity).collect();
            state.remove_identities(id, &identities)
        })
    }

    /// 从一个文本文件导入：有 `id` 时加进那个集合，否则新建一个以 `name` 命名、来源为 `import{format}` 的集合（默认启用）。`scel` 不是文本，走 [`Self::import_scel`]。
    pub fn import(&self, request: ImportRequest<'_>) -> Result<DictionaryCollectionsView> {
        if request.format == SCEL_FORMAT {
            return Err(DictionaryCollectionsError::UnsupportedFormat);
        }
        self.import_text(request)
    }

    /// 从一个搜狗细胞词库导入：先转成标准 TSV 文本（坏词条成为必定失败的一行，行号就是词序），再像文本一样导入，集合来源记 `import{format:"scel"}`。只有拼音词库能导入它。
    pub fn import_scel(
        &self,
        id: Option<&str>,
        name: Option<&str>,
        kind: PersonalWordKind,
        bytes: &[u8],
    ) -> Result<DictionaryCollectionsView> {
        if kind != PersonalWordKind::Pinyin {
            return Err(DictionaryCollectionsError::Invalid);
        }
        let converted = scel::decode(bytes).map_err(scel_error)?;
        self.import_text(ImportRequest {
            id,
            name,
            kind,
            format: SCEL_FORMAT,
            text: &converted.text,
            readings: None,
        })
    }

    fn import_text(&self, request: ImportRequest<'_>) -> Result<DictionaryCollectionsView> {
        if !IMPORT_FORMATS.contains(&request.format) {
            return Err(DictionaryCollectionsError::UnsupportedFormat);
        }
        let target = request.id.map(parse_id).transpose()?;
        if target.is_none() {
            valid_name(
                request
                    .name
                    .ok_or(DictionaryCollectionsError::InvalidName)?,
            )?;
        }
        let lock = self.lock()?;
        let mut state = self.read_state(&lock.directory)?;
        let existing: HashSet<String> = match target {
            Some(id) => {
                let metadata = state.metadata(id)?;
                // 社区更新会替换集合；细胞词库的来源用于发布保护，不能在合并时丢掉。
                if matches!(metadata.source, CollectionSource::Community { .. })
                    || (request.format == SCEL_FORMAT
                        && !matches!(&metadata.source, CollectionSource::Import { format } if format == SCEL_FORMAT))
                {
                    return Err(DictionaryCollectionsError::SourceConflict);
                }
                if metadata.kind != request.kind {
                    return Err(DictionaryCollectionsError::Invalid);
                }
                state
                    .entries(id)
                    .iter()
                    .map(PersonalWord::identity)
                    .collect()
            }
            None => {
                if state.index.collections.len() >= MAX_COLLECTIONS {
                    return Err(DictionaryCollectionsError::Limit);
                }
                HashSet::new()
            }
        };
        // 集合条数不设单独上限，导入文本和单集合文件仍由字节边界保护。
        let room = None;
        let (words, mut report) = parse_import(
            request.kind,
            request.format,
            request.text,
            request.readings,
            &existing,
            room,
        )?;
        report.imported = words.len();
        if words.is_empty() && target.is_none() {
            return Err(DictionaryCollectionsError::Import(
                ImportError::NoUsableRows,
            ));
        }
        match target {
            Some(id) => state.append(id, words)?,
            None => {
                let format = if request.format == "txt" {
                    "standard"
                } else {
                    request.format
                };
                state.insert(
                    request.name.unwrap_or_default(),
                    request.kind,
                    CollectionSource::Import {
                        format: format.to_owned(),
                    },
                    words,
                )?;
            }
        }
        self.commit(&lock.directory, &mut state)?;
        let mut view = state.view();
        view.import = Some(report);
        Ok(view)
    }

    /// 安装或更新一个社区词库。同一个资源再装一次时更新已有的集合：去掉新版本里没有的词，加上新增的词。
    pub fn install_community(
        &self,
        resource: &CommunityResource,
    ) -> Result<DictionaryCollectionsView> {
        if resource.kind != CommunityResourceKind::Dictionary
            || validate_resource(resource).is_err()
        {
            return Err(DictionaryCollectionsError::Invalid);
        }
        let mut kind = None;
        let mut words = Vec::with_capacity(resource.content.entries.len());
        for entry in &resource.content.entries {
            let entry_kind = personal_kind(entry.kind);
            // 一个集合只有一种词库；混了几种词库的资源装不进同一个集合。
            if kind.is_some_and(|kind| kind != entry_kind) {
                return Err(DictionaryCollectionsError::Invalid);
            }
            kind = Some(entry_kind);
            let word = PersonalWord {
                kind: entry_kind,
                key: entry.code.to_ascii_lowercase(),
                value: entry.word.clone(),
                weight: entry.weight,
            };
            valid_new_word(&word, entry_kind)?;
            words.push(word);
        }
        let kind = kind.ok_or(DictionaryCollectionsError::Invalid)?;
        let source = CollectionSource::Community {
            resource_id: resource.id,
            revision: resource.revision,
        };
        self.change(|state| {
            let existing = state.index.collections.iter().find(|metadata| {
                matches!(metadata.source, CollectionSource::Community { resource_id, .. } if resource_id == resource.id)
            });
            let Some(existing) = existing.cloned() else {
                state.insert(&resource.name, kind, source, words)?;
                return Ok(());
            };
            if existing.kind != kind {
                return Err(DictionaryCollectionsError::Invalid);
            }
            let incoming: HashSet<String> = words.iter().map(PersonalWord::identity).collect();
            let stale: HashSet<String> = state
                .entries(existing.id)
                .iter()
                .map(PersonalWord::identity)
                .filter(|identity| !incoming.contains(identity))
                .collect();
            state.remove_identities(existing.id, &stale)?;
            state.append(existing.id, words)?;
            state.metadata_mut(existing.id)?.source = source;
            Ok(())
        })
    }

    /// 核对一批准备发布到社区的词：哪些出现在从第三方词库导入的集合里（来源 `import{format:"scel"}`，即搜狗细胞词库），返回的视图里 `third_party_matches` 是这些词在 `words` 里的下标。第三方词库的整理成果属于原作者，导入是为了用户自己在本机用；社区是唯一会把这些内容「向公众提供」的出口，所以发布前由界面拿这个结果拦下。按词库种类、去掉音节分隔符和大小写之后的编码、原样的词比较：用户把同一个词换个写法的拼音重新敲一遍也认得出，而自己整理的同字不同音的词不受影响。决定与依据见 `.agents/notes/implemented/feature/2026-10-17-scel-community-publish-guard.md`。
    pub fn third_party_matches(&self, words: &[PersonalWord]) -> Result<DictionaryCollectionsView> {
        if words.len() > MAX_THIRD_PARTY_CANDIDATES {
            return Err(DictionaryCollectionsError::Invalid);
        }
        let lock = self.lock()?;
        let state = self.read_state(&lock.directory)?;
        let wanted: HashSet<ThirdPartyIdentity> = words.iter().map(third_party_identity).collect();
        let mut found = HashSet::new();
        for metadata in &state.index.collections {
            if !third_party_source(&metadata.source) {
                continue;
            }
            for word in state.entries(metadata.id) {
                let identity = third_party_identity(word);
                if wanted.contains(&identity) {
                    found.insert(identity);
                }
            }
        }
        let matches = words
            .iter()
            .enumerate()
            .filter(|(_, word)| found.contains(&third_party_identity(word)))
            .map(|(index, _)| index)
            .collect();
        let mut view = state.view();
        view.third_party_matches = Some(matches);
        Ok(view)
    }

    /// 把不属于任何集合的词排进待发送队列，像集合的词一样由 [`Self::flush`] 在个人词库队列有空位时分批送出，返回的视图里 `queued` 是排进去的词数。Android 本地备份恢复个人词库时用：备份里的词可能有几万个，而个人词库队列同时只收 128 个未完成的请求，直接入队的话第 129 个以后的词都会被拒。编码或正文不合规的词跳过并且不计数，不让整批失败；同一个词已经排了「删除」时两者抵消，词留在词库里。
    pub fn queue_words(&self, words: Vec<PersonalWord>) -> Result<DictionaryCollectionsView> {
        if words.len() > MAX_QUEUED_WORDS {
            return Err(DictionaryCollectionsError::Invalid);
        }
        let lock = self.lock()?;
        let mut state = self.read_state(&lock.directory)?;
        let mut queued = 0;
        for word in words {
            if valid_new_word(&word, word.kind).is_err() {
                continue;
            }
            let identity = word.identity();
            let was_absent = state.outbox.get(&identity).is_none();
            state.outbox.queue(OutboxKind::Add, UNOWNED_WORDS, word);
            if was_absent && state.outbox.get(&identity).is_some() {
                queued += 1;
            }
        }
        self.commit(&lock.directory, &mut state)?;
        let mut view = state.view();
        view.queued = Some(queued);
        Ok(view)
    }

    /// 清除学习记录（`reset_learned_data`）以后调用：重置把用户词库换回随包的一份，已启用集合送进去的词跟着没了，集合的元数据却还写着启用。这里把每个已启用集合的词重新排「加入」，由 [`Self::flush`] 照常分批送出，返回的视图里 `queued` 是排进去的词数。重置以后用户词库里不再有用户原有的词，`preexisting.json` 随之清空；和随包词库重复的词送出去会再留下回执，重新记成原有的。同一个词排着「删除」时换成「加入」，不像 [`Self::queue_words`] 那样相互抵消：重置以后那个词已经不在词库里了。从来没有建过集合目录（桌面宿主、iOS）时什么也不做，也不建目录。
    pub fn requeue_enabled_after_reset(&self) -> Result<DictionaryCollectionsView> {
        match std::fs::symlink_metadata(&self.directory) {
            Err(error) if error.kind() == std::io::ErrorKind::NotFound => {
                return Ok(DictionaryCollectionsView {
                    collections: Vec::new(),
                    formats: IMPORT_FORMATS,
                    outbox_pending: 0,
                    import: None,
                    sent: None,
                    queued: Some(0),
                    third_party_matches: None,
                    word_page: None,
                });
            }
            _ => {}
        }
        let lock = self.lock()?;
        let mut state = self.read_state(&lock.directory)?;
        if !state.preexisting.is_empty() {
            state.preexisting.clear();
            state.preexisting_dirty = true;
        }
        let mut queued = 0;
        let enabled: Vec<Uuid> = state
            .index
            .collections
            .iter()
            .filter(|metadata| metadata.enabled)
            .map(|metadata| metadata.id)
            .collect();
        for id in enabled {
            for word in state.entries(id).to_vec() {
                let identity = word.identity();
                match state.outbox.get(&identity).map(|operation| operation.op) {
                    Some(OutboxKind::Add) => continue,
                    Some(OutboxKind::Remove) => {
                        state.outbox.take(&identity);
                    }
                    None => {}
                }
                state.outbox.queue(OutboxKind::Add, id, word);
                queued += 1;
            }
        }
        self.commit(&lock.directory, &mut state)?;
        let mut view = state.view();
        view.queued = Some(queued);
        Ok(view)
    }

    /// 把待发送队列里的增删在个人词库队列有空位时送进去，返回这次送出的条数。个人词库正忙（键盘持有它的锁）或队列已满时什么也不送，等下次再来。
    pub fn flush(&self) -> Result<DictionaryCollectionsView> {
        self.begin_flush()?.flush()
    }

    /// 在原集合锁内读取并校验一次状态；调用方必须为整个刷新作用域设置时间预算。
    ///
    /// 手机键盘每次建会话前、每次失焦后都走这里，导入几十万条时集合文件有几十 MB。待发送队列空着时只读索引和队列；有词要送时也先不读集合的词条，到 [`Self::prune_preexisting`] 真要用才读（#12586）。
    pub fn begin_flush(&self) -> Result<CollectionFlush<'_>> {
        let lock = self.lock()?;
        let state = self.read_queue(&lock.directory)?;
        Ok(CollectionFlush {
            store: self,
            lock,
            state,
        })
    }

    fn flush_state(
        &self,
        directory: &crate::file_lock::PrivateDirectory,
        state: &mut State,
    ) -> Result<DictionaryCollectionsView> {
        let (sent, failure) = self.flush_locked(directory, state);
        // 已经送出的部分先落盘，再报告送后面那部分时遇到的错误，免得下次重复送。
        state.outbox_dirty |= sent > 0;
        if state.outbox_dirty {
            self.write_outbox(directory, &state.outbox)?;
            state.outbox_dirty = false;
        }
        if let Some(error) = failure {
            return Err(error);
        }
        let mut view = state.view();
        view.sent = Some(sent);
        Ok(view)
    }

    fn flush_engine_state<Apply>(
        &self,
        directory: &crate::file_lock::PrivateDirectory,
        state: &mut State,
        apply: &mut Apply,
    ) -> Result<DictionaryCollectionsView>
    where
        Apply: FnMut(
            &[CollectionEdit],
        ) -> std::result::Result<
            Vec<std::result::Result<CollectionEditApplied, String>>,
            String,
        >,
    {
        if state.outbox.is_empty() {
            let mut view = state.view();
            view.sent = Some(0);
            return Ok(view);
        }
        let queue = self.personal.read()?;
        let receipts: HashSet<String> = queue.already_present.iter().cloned().collect();
        if !receipts.is_empty() {
            for identity in &receipts {
                if state.preexisting.insert(identity.clone()) {
                    state.preexisting_dirty = true;
                }
            }
            self.write_preexisting(directory, state)?;
            self.personal.acknowledge_already_present(&receipts)?;
        }
        let dropped: Vec<String> = state
            .outbox
            .operations()
            .filter(|operation| {
                operation.op == OutboxKind::Remove
                    && state.preexisting.contains(&operation.word.identity())
            })
            .map(|operation| operation.word.identity())
            .collect();
        for identity in dropped {
            state.outbox.take(&identity);
            state.outbox_dirty = true;
        }
        if state.outbox.is_empty() {
            self.write_outbox(directory, &state.outbox)?;
            let mut view = state.view();
            view.sent = Some(0);
            return Ok(view);
        }
        let mut waiting = HashSet::new();
        let mut failed = HashSet::new();
        for request in &queue.requests {
            let target = match request.status {
                PersonalWordRequestStatus::Pending => &mut waiting,
                PersonalWordRequestStatus::Failed => &mut failed,
                PersonalWordRequestStatus::Applied => continue,
            };
            for word in request.previous.iter().chain(request.replacement.iter()) {
                target.insert(word.identity());
            }
        }
        drop(queue);

        let mut edits = Vec::with_capacity(ENGINE_BATCH_CAPACITY);
        for operation in state.outbox.operations() {
            if operation.collection == UNOWNED_WORDS || edits.len() == ENGINE_BATCH_CAPACITY {
                continue;
            }
            let identity = operation.word.identity();
            if waiting.contains(&identity) || failed.contains(&identity) {
                continue;
            }
            edits.push(CollectionEdit {
                request_id: stable_collection_request_id(operation),
                previous: (operation.op == OutboxKind::Remove).then(|| operation.word.clone()),
                replacement: (operation.op == OutboxKind::Add).then(|| operation.word.clone()),
            });
        }
        if edits.is_empty() {
            let (sent, failure) = self.flush_locked(directory, state);
            state.outbox_dirty |= sent > 0;
            if state.outbox_dirty {
                self.write_outbox(directory, &state.outbox)?;
                state.outbox_dirty = false;
            }
            if let Some(error) = failure {
                return Err(error);
            }
            let mut view = state.view();
            view.sent = Some(sent);
            return Ok(view);
        }
        let outcomes = apply(&edits).map_err(|_| PersonalDictionaryError::BatchFailed)?;
        if outcomes.len() != edits.len() {
            return Err(PersonalDictionaryError::InvalidState.into());
        }
        let mut sent = 0;
        for (edit, outcome) in edits.into_iter().zip(outcomes) {
            let identity = edit
                .replacement
                .as_ref()
                .or(edit.previous.as_ref())
                .map(PersonalWord::identity)
                .ok_or(DictionaryCollectionsError::Invalid)?;
            match outcome {
                Ok(CollectionEditApplied::Written) => {
                    state.outbox.take(&identity);
                    if edit.replacement.is_some() && state.preexisting.remove(&identity) {
                        state.preexisting_dirty = true;
                    }
                    state.outbox_dirty = true;
                    sent += 1;
                }
                Ok(CollectionEditApplied::AlreadyPresent) => {
                    state.outbox.take(&identity);
                    state.preexisting.insert(identity);
                    state.preexisting_dirty = true;
                    state.outbox_dirty = true;
                    sent += 1;
                }
                Err(error) => {
                    match self
                        .personal
                        .enqueue(edit.previous, edit.replacement, edit.request_id)
                    {
                        Ok(()) => {
                            state.outbox.take(&identity);
                            state.outbox_dirty = true;
                            sent += 1;
                        }
                        Err(fallback) if transient(&fallback) => {}
                        Err(fallback) => return Err(fallback.into()),
                    }
                    let _ = error;
                }
            }
        }
        self.prune_preexisting(directory, state)?;
        self.write_preexisting(directory, state)?;
        if state.outbox_dirty {
            self.write_outbox(directory, &state.outbox)?;
            state.outbox_dirty = false;
        }
        let mut view = state.view();
        view.sent = Some(sent);
        Ok(view)
    }

    fn change(
        &self,
        action: impl FnOnce(&mut State) -> Result<()>,
    ) -> Result<DictionaryCollectionsView> {
        let lock = self.lock()?;
        let mut state = self.read_state(&lock.directory)?;
        action(&mut state)?;
        self.commit(&lock.directory, &mut state)?;
        Ok(state.view())
    }

    /// 写回改过的文件，再顺手送一批。送这一批失败不影响已经写好的修改：集合和待发送队列都已落盘，`flush` 操作会如实报告个人词库的错误。
    fn commit(
        &self,
        directory: &crate::file_lock::PrivateDirectory,
        state: &mut State,
    ) -> Result<()> {
        for id in state.dirty.iter().filter(|id| !state.deleted.contains(id)) {
            let entries = state
                .entries
                .get(id)
                .ok_or(DictionaryCollectionsError::NotFound)?;
            let kind = state.metadata(*id)?.kind;
            self.write_json(
                directory,
                std::ffi::OsStr::new(&format!("{}.json", id.hyphenated())),
                &CollectionFile {
                    id: *id,
                    kind,
                    entries: entries.clone(),
                },
                MAX_COLLECTION_BYTES,
            )?;
        }
        self.write_outbox(directory, &state.outbox)?;
        self.write_json(
            directory,
            std::ffi::OsStr::new(INDEX_FILE),
            &state.index,
            MAX_INDEX_BYTES,
        )?;
        for id in &state.deleted {
            match self.remove_collection_file(directory, *id) {
                Ok(()) => {}
                Err(error) if error.kind() == std::io::ErrorKind::NotFound => {}
                Err(error) => return Err(error.into()),
            }
        }
        self.prune_preexisting(directory, state)?;
        self.write_preexisting(directory, state)?;
        let (sent, _) = self.flush_locked(directory, state);
        if sent > 0 || state.outbox_dirty {
            self.write_outbox(directory, &state.outbox)?;
        }
        Ok(())
    }

    fn remove_collection_file(
        &self,
        directory: &crate::file_lock::PrivateDirectory,
        id: Uuid,
    ) -> std::io::Result<()> {
        crate::file_lock::remove_private_file_at(
            directory,
            std::ffi::OsStr::new(&format!("{}.json", id.hyphenated())),
        )
    }

    /// 收回执、送一批，返回送出的条数和送后面那部分时遇到的错误（个人词库正忙或队列已满不算错误）。送出的条目和不再送的「删除」已经从内存里的待发送队列拿掉，调用方负责把它写回；`preexisting.json` 在这里写好。
    fn flush_locked(
        &self,
        directory: &crate::file_lock::PrivateDirectory,
        state: &mut State,
    ) -> (usize, Option<DictionaryCollectionsError>) {
        if state.outbox.is_empty() {
            return (0, None);
        }
        let queue = match self.personal.read() {
            Ok(queue) => queue,
            Err(error) => return (0, Some(error.into())),
        };
        // 先收回执：键盘没写、因为用户词库当前视图里本来就有的词。落盘以后再确认，确认失败也只是下次再收一遍。
        if !queue.already_present.is_empty() {
            let receipts: HashSet<String> = queue.already_present.iter().cloned().collect();
            for identity in &receipts {
                if state.preexisting.insert(identity.clone()) {
                    state.preexisting_dirty = true;
                }
            }
            if let Err(error) = self.write_preexisting(directory, state) {
                return (0, Some(error));
            }
            match self.personal.acknowledge_already_present(&receipts) {
                Ok(()) => {}
                Err(error) if transient(&error) => {}
                Err(error) => return (0, Some(error.into())),
            }
        }
        // 已经排好的「删除」若是加入前已存在的词，不再送出。
        let dropped: Vec<String> = state
            .outbox
            .operations()
            .filter(|operation| {
                operation.op == OutboxKind::Remove
                    && state.preexisting.contains(&operation.word.identity())
            })
            .map(|operation| operation.word.identity())
            .collect();
        for identity in dropped {
            state.outbox.take(&identity);
            state.outbox_dirty = true;
        }
        let failure = self.send_locked(state, &queue);
        match self
            .prune_preexisting(directory, state)
            .and_then(|()| self.write_preexisting(directory, state))
        {
            Ok(()) => failure,
            Err(error) => (failure.0, failure.1.or(Some(error))),
        }
    }

    /// [`Self::flush_locked`] 送出的那部分：先送「加入」，再送「删除」。
    fn send_locked(
        &self,
        state: &mut State,
        queue: &crate::dictionary::personal::PersonalDictionaryState,
    ) -> (usize, Option<DictionaryCollectionsError>) {
        let active = queue
            .requests
            .iter()
            .filter(|request| request.status != PersonalWordRequestStatus::Applied)
            .count();
        let mut capacity = PERSONAL_QUEUE_CAPACITY.saturating_sub(active);
        // 已有等待中或失败的请求的词这次不送：个人词库队列会因为它拒绝整批。失败的请求由用户在个人词库页重试或忽略之后，这些词下次再送。
        let mut waiting = HashSet::new();
        let mut failed = HashSet::new();
        for request in &queue.requests {
            let target = match request.status {
                PersonalWordRequestStatus::Pending => &mut waiting,
                PersonalWordRequestStatus::Failed => &mut failed,
                PersonalWordRequestStatus::Applied => continue,
            };
            for word in request.previous.iter().chain(request.replacement.iter()) {
                target.insert(word.identity());
            }
        }
        let mut sent = 0;
        let additions: Vec<String> = state
            .outbox
            .operations()
            .filter(|operation| operation.op == OutboxKind::Add)
            .map(|operation| operation.word.identity())
            .filter(|identity| !waiting.contains(identity) && !failed.contains(identity))
            .take(capacity)
            .collect();
        if !additions.is_empty() {
            let words: Vec<PersonalWord> = additions
                .iter()
                .filter_map(|identity| {
                    state
                        .outbox
                        .get(identity)
                        .map(|operation| operation.word.clone())
                })
                .collect();
            match self
                .personal
                .enqueue_import(words, format!("collections-{}", Uuid::new_v4().simple()))
            {
                Ok(()) => {
                    for identity in &additions {
                        state.outbox.take(identity);
                        // 键盘应用时会重新判断这个词是不是本来就有：有就再给回执，没有（原词已被移除）就不再算加入前已存在的词。
                        if state.preexisting.remove(identity) {
                            state.preexisting_dirty = true;
                        }
                    }
                    sent += additions.len();
                    capacity -= additions.len();
                }
                Err(error) if transient(&error) => return (sent, None),
                Err(error) => return (sent, Some(error.into())),
            }
        }
        let removals: Vec<String> = state
            .outbox
            .operations()
            .filter(|operation| operation.op == OutboxKind::Remove)
            .map(|operation| operation.word.identity())
            .filter(|identity| !waiting.contains(identity))
            .take(capacity)
            .collect();
        for identity in removals {
            let Some(operation) = state.outbox.get(&identity) else {
                continue;
            };
            match self.personal.enqueue(
                Some(operation.word.clone()),
                None,
                format!("collections-{}", Uuid::new_v4().simple()),
            ) {
                Ok(()) => {
                    state.outbox.take(&identity);
                    sent += 1;
                }
                Err(error) if transient(&error) => break,
                Err(error) => return (sent, Some(error.into())),
            }
        }
        (sent, None)
    }

    fn lock(&self) -> Result<CollectionsLock> {
        if !crate::storage::create_directory_and_check(&self.directory)? {
            return Err(DictionaryCollectionsError::Corrupt);
        }
        let directory = file_lock::open_private_directory(&self.directory)?;
        let lock = file_lock::open_private_lock_file_at(
            &directory,
            std::ffi::OsStr::new("index.json.lock"),
        )?;
        let lock = crate::file_lock::ScopedFileLock::exclusive(lock)?;
        Ok(CollectionsLock {
            directory,
            _lock: lock,
        })
    }

    /// 索引、待发送队列和全部集合的词条。
    fn read_state(&self, directory: &crate::file_lock::PrivateDirectory) -> Result<State> {
        let mut state = self.read_queue(directory)?;
        if state.outbox.is_empty() {
            state.preexisting = self.read_preexisting(directory)?;
        }
        self.load_entries(directory, &mut state)?;
        Ok(state)
    }

    /// 只读索引和待发送队列，集合的词条留着不读。队列空着时也不读 `preexisting.json`：这时没有要送的词，用不到它。
    fn read_queue(&self, directory: &crate::file_lock::PrivateDirectory) -> Result<State> {
        let index: CollectionIndex = self
            .read_json(directory, std::ffi::OsStr::new(INDEX_FILE), MAX_INDEX_BYTES)?
            .unwrap_or(CollectionIndex {
                version: 1,
                collections: Vec::new(),
            });
        validate_index(&index)?;
        let outbox: OutboxFile = self
            .read_json(
                directory,
                std::ffi::OsStr::new(OUTBOX_FILE),
                MAX_OUTBOX_BYTES,
            )?
            .unwrap_or_default();
        let outbox = Outbox::from_file(outbox)?;
        let preexisting = if outbox.is_empty() {
            HashSet::new()
        } else {
            self.read_preexisting(directory)?
        };
        Ok(State {
            index,
            entries: HashMap::new(),
            entries_loaded: false,
            outbox,
            preexisting,
            dirty: HashSet::new(),
            deleted: Vec::new(),
            outbox_dirty: false,
            preexisting_dirty: false,
        })
    }

    fn read_preexisting(
        &self,
        directory: &crate::file_lock::PrivateDirectory,
    ) -> Result<HashSet<String>> {
        let preexisting: PreexistingFile = self
            .read_json(
                directory,
                std::ffi::OsStr::new(PREEXISTING_FILE),
                MAX_OUTBOX_BYTES,
            )?
            .unwrap_or_default();
        if preexisting.identities.iter().any(String::is_empty) {
            return Err(DictionaryCollectionsError::Corrupt);
        }
        Ok(preexisting.identities.into_iter().collect())
    }

    /// 读出并校验每个集合的词条；已经读过时什么也不做。
    fn load_entries(
        &self,
        directory: &crate::file_lock::PrivateDirectory,
        state: &mut State,
    ) -> Result<()> {
        if state.entries_loaded {
            return Ok(());
        }
        let mut entries = HashMap::with_capacity(state.index.collections.len());
        for metadata in &state.index.collections {
            let file: CollectionFile = self
                .read_json(
                    directory,
                    std::ffi::OsStr::new(&format!("{}.json", metadata.id.hyphenated())),
                    MAX_COLLECTION_BYTES,
                )?
                .ok_or(DictionaryCollectionsError::Corrupt)?;
            validate_collection(metadata, &file)?;
            entries.insert(metadata.id, file.entries);
        }
        state.entries = entries;
        state.entries_loaded = true;
        Ok(())
    }

    /// 整理「原有词」记录。没有这种记录时不必知道集合里有哪些词，词条也就不读。
    fn prune_preexisting(
        &self,
        directory: &crate::file_lock::PrivateDirectory,
        state: &mut State,
    ) -> Result<()> {
        if state.preexisting.is_empty() {
            return Ok(());
        }
        self.load_entries(directory, state)?;
        state.prune_preexisting();
        Ok(())
    }

    fn read_json<T: serde::de::DeserializeOwned>(
        &self,
        directory: &crate::file_lock::PrivateDirectory,
        name: &std::ffi::OsStr,
        maximum: u64,
    ) -> Result<Option<T>> {
        let file = match crate::file_lock::open_private_file_at(directory, name) {
            Ok(file) => file,
            Err(error) if error.kind() == std::io::ErrorKind::NotFound => return Ok(None),
            Err(_) => return Err(DictionaryCollectionsError::Corrupt),
        };
        let bytes = crate::bounded_io::read_bounded_file(file, maximum, || {
            DictionaryCollectionsError::Corrupt
        })?;
        serde_json::from_slice(&bytes)
            .map(Some)
            .map_err(|_| DictionaryCollectionsError::Corrupt)
    }

    fn write_preexisting(
        &self,
        directory: &crate::file_lock::PrivateDirectory,
        state: &mut State,
    ) -> Result<()> {
        if !state.preexisting_dirty {
            return Ok(());
        }
        let mut identities: Vec<String> = state.preexisting.iter().cloned().collect();
        identities.sort_unstable();
        self.write_json(
            directory,
            std::ffi::OsStr::new(PREEXISTING_FILE),
            &PreexistingFile { identities },
            MAX_OUTBOX_BYTES,
        )?;
        state.preexisting_dirty = false;
        Ok(())
    }

    fn write_outbox(
        &self,
        directory: &crate::file_lock::PrivateDirectory,
        outbox: &Outbox,
    ) -> Result<()> {
        self.write_json(
            directory,
            std::ffi::OsStr::new(OUTBOX_FILE),
            &OutboxFileRef {
                operations: OutboxOperations(outbox),
            },
            MAX_OUTBOX_BYTES,
        )
    }

    fn write_json<T: Serialize>(
        &self,
        directory: &crate::file_lock::PrivateDirectory,
        name: &std::ffi::OsStr,
        value: &T,
        maximum: u64,
    ) -> Result<()> {
        let bytes = serde_json::to_vec(value).map_err(|_| DictionaryCollectionsError::Invalid)?;
        if bytes.len() as u64 > maximum {
            return Err(DictionaryCollectionsError::TooLarge);
        }
        #[cfg(unix)]
        {
            crate::file_lock::write_private_file_at(directory, name, &bytes)?;
            Ok(())
        }
        #[cfg(not(unix))]
        {
            let _ = directory;
            let mut temporary = tempfile::NamedTempFile::new_in(&self.directory)?;
            temporary.write_all(&bytes)?;
            temporary.as_file().sync_all()?;
            crate::storage::persist_replacing(temporary, self.directory.join(name))
                .map_err(|error| error.error)?;
            Ok(())
        }
    }
}

/// [`DictionaryCollectionsStore::import`] 的参数。
pub struct ImportRequest<'a> {
    pub id: Option<&'a str>,
    pub name: Option<&'a str>,
    pub kind: PersonalWordKind,
    pub format: &'a str,
    pub text: &'a str,
    pub readings: Option<&'a dyn HanReadings>,
}

/// 个人词库正忙、队列已满或某个词已有等待中的请求：下次再送，不算失败。
fn transient(error: &PersonalDictionaryError) -> bool {
    matches!(
        error,
        PersonalDictionaryError::Busy
            | PersonalDictionaryError::TooManyRequests
            | PersonalDictionaryError::Conflict
    )
}

fn parse_id(id: &str) -> Result<Uuid> {
    if id == BUILTIN_ID_PREFIX || id.starts_with(&format!("{BUILTIN_ID_PREFIX}:")) {
        return Err(DictionaryCollectionsError::BuiltinLocked);
    }
    match Uuid::parse_str(id) {
        Ok(id) if !id.is_nil() => Ok(id),
        _ => Err(DictionaryCollectionsError::Invalid),
    }
}

fn valid_name(name: &str) -> Result<()> {
    if crate::community::valid_name(name) && name.chars().count() <= MAX_NAME_CHARS {
        Ok(())
    } else {
        Err(DictionaryCollectionsError::InvalidName)
    }
}

fn valid_stored_word(word: &PersonalWord, kind: PersonalWordKind) -> bool {
    word.kind == kind && word.validate().is_ok() && word.value.len() <= MAX_VALUE_BYTES
}

/// 搜索读音时把空格和撇号都当作可省略的音节分隔。
fn searchable_spelling(value: &str) -> impl Iterator<Item = char> + '_ {
    value
        .chars()
        .filter(|character| !character.is_whitespace() && !matches!(character, '\'' | '‘' | '’'))
        .map(|character| character.to_ascii_lowercase())
}

fn valid_new_word(word: &PersonalWord, kind: PersonalWordKind) -> Result<()> {
    if valid_stored_word(word, kind) && word.validate_new().is_ok() {
        Ok(())
    } else {
        Err(DictionaryCollectionsError::Invalid)
    }
}

fn personal_kind(kind: crate::cloud::dictionary::DictionaryKind) -> PersonalWordKind {
    use crate::cloud::dictionary::DictionaryKind;
    match kind {
        DictionaryKind::Pinyin => PersonalWordKind::Pinyin,
        DictionaryKind::Wubi => PersonalWordKind::Wubi,
        DictionaryKind::Wubi98 => PersonalWordKind::Wubi98,
        DictionaryKind::Wubixsj => PersonalWordKind::WubiXsj,
        DictionaryKind::Quick => PersonalWordKind::QuickPhrase,
        DictionaryKind::English => PersonalWordKind::English,
    }
}

fn import_kind(kind: PersonalWordKind) -> ImportKind {
    match kind {
        PersonalWordKind::Pinyin => ImportKind::Pinyin,
        PersonalWordKind::Wubi => ImportKind::Wubi,
        PersonalWordKind::Wubi98 => ImportKind::Wubi98,
        PersonalWordKind::WubiXsj => ImportKind::Wubixsj,
        PersonalWordKind::QuickPhrase => ImportKind::QuickPhrase,
        PersonalWordKind::English => ImportKind::English,
        PersonalWordKind::Cantonese => ImportKind::Cantonese,
    }
}

fn validate_index(index: &CollectionIndex) -> Result<()> {
    if index.version != 1 || index.collections.len() > MAX_COLLECTIONS {
        return Err(DictionaryCollectionsError::Corrupt);
    }
    let mut ids = HashSet::with_capacity(index.collections.len());
    for metadata in &index.collections {
        let source_valid = match &metadata.source {
            CollectionSource::User => true,
            CollectionSource::Import { format } => IMPORT_FORMATS.contains(&format.as_str()),
            CollectionSource::Community {
                resource_id,
                revision,
            } => !resource_id.is_nil() && *revision != 0,
        };
        if metadata.id.is_nil()
            || !ids.insert(metadata.id)
            || valid_name(&metadata.name).is_err()
            || !source_valid
        {
            return Err(DictionaryCollectionsError::Corrupt);
        }
    }
    Ok(())
}

fn validate_collection(metadata: &CollectionMetadata, file: &CollectionFile) -> Result<()> {
    if file.id != metadata.id
        || file.kind != metadata.kind
        || file.entries.len() != metadata.entry_count
    {
        return Err(DictionaryCollectionsError::Corrupt);
    }
    let mut identities = HashSet::with_capacity(file.entries.len());
    if file.entries.iter().any(|word| {
        !valid_stored_word(word, metadata.kind)
            || !identities.insert((word.key.as_str(), word.value.as_str()))
    }) {
        return Err(DictionaryCollectionsError::Corrupt);
    }
    Ok(())
}

/// 待发送队列：按词条身份唯一，保持排队顺序。
#[derive(Default)]
struct Outbox {
    operations: Vec<Option<OutboxOperation>>,
    positions: HashMap<String, usize>,
}

impl Outbox {
    fn from_file(file: OutboxFile) -> Result<Self> {
        let mut outbox = Self {
            operations: Vec::with_capacity(file.operations.len()),
            positions: HashMap::with_capacity(file.operations.len()),
        };
        for operation in file.operations {
            if operation.word.validate().is_err() || operation.collection.is_nil() {
                return Err(DictionaryCollectionsError::Corrupt);
            }
            let identity = operation.word.identity();
            if outbox.positions.contains_key(&identity) {
                return Err(DictionaryCollectionsError::Corrupt);
            }
            outbox.positions.insert(identity, outbox.operations.len());
            outbox.operations.push(Some(operation));
        }
        Ok(outbox)
    }

    fn is_empty(&self) -> bool {
        self.positions.is_empty()
    }

    fn operations(&self) -> impl Iterator<Item = &OutboxOperation> {
        self.operations.iter().flatten()
    }

    fn get(&self, identity: &str) -> Option<&OutboxOperation> {
        self.positions
            .get(identity)
            .and_then(|index| self.operations[*index].as_ref())
    }

    fn take(&mut self, identity: &str) -> Option<OutboxOperation> {
        let index = self.positions.remove(identity)?;
        self.operations[index].take()
    }

    /// 排一个操作。同一个词已经排了相反的操作时，两者都还没送出，直接抵消；排了相同的操作时用新的替换（例如换了权重）。
    fn queue(&mut self, op: OutboxKind, collection: Uuid, word: PersonalWord) {
        let identity = word.identity();
        if let Some(index) = self.positions.get(&identity).copied() {
            let cancels = self.operations[index]
                .as_ref()
                .is_some_and(|existing| existing.op != op);
            if cancels {
                self.take(&identity);
            } else {
                // 内容没变就还是同一次操作：它可能已经写进 Engine、只差从队列里拿掉，换了请求号会把自己写的词当成用户原有的词。
                let queued = self.operations[index]
                    .as_ref()
                    .filter(|existing| existing.collection == collection && existing.word == word)
                    .map_or_else(|| Some(Uuid::new_v4()), |existing| existing.queued);
                self.operations[index] = Some(OutboxOperation {
                    op,
                    collection,
                    word,
                    queued,
                });
            }
            return;
        }
        self.positions.insert(identity, self.operations.len());
        self.operations.push(Some(OutboxOperation {
            op,
            collection,
            word,
            queued: Some(Uuid::new_v4()),
        }));
    }

    /// 撤回一个还没送出的「加入」。用户原有的词不排「删除」，但同一个词之前排下的「加入」也不该再送。
    fn withdraw_addition(&mut self, identity: &str) {
        if self
            .get(identity)
            .is_some_and(|operation| operation.op == OutboxKind::Add)
        {
            self.take(identity);
        }
    }

    fn pending(&self) -> BTreeMap<Uuid, usize> {
        let mut counts = BTreeMap::new();
        for operation in self.operations() {
            *counts.entry(operation.collection).or_default() += 1;
        }
        counts
    }
}

fn stable_collection_request_id(operation: &OutboxOperation) -> String {
    use sha2::{Digest, Sha256};

    let mut digest = Sha256::new();
    digest.update(b"collections-v2\0");
    digest.update(operation.collection.as_bytes());
    digest.update([match operation.op {
        OutboxKind::Add => 0,
        OutboxKind::Remove => 1,
    }]);
    digest.update([operation.word.kind as u8]);
    for text in [&operation.word.key, &operation.word.value] {
        digest.update((text.len() as u64).to_le_bytes());
        digest.update(text.as_bytes());
    }
    digest.update(operation.word.weight.to_le_bytes());
    if let Some(queued) = operation.queued {
        digest.update(queued.as_bytes());
    }
    format!("collections-v2-{}", hex::encode(digest.finalize()))
}

/// 锁内读到的全部状态，以及这次改了哪些集合文件。
struct State {
    index: CollectionIndex,
    entries: HashMap<Uuid, Vec<PersonalWord>>,
    /// `entries` 读过没有。只有刷新待发送队列的路径会见到没读的（[`DictionaryCollectionsStore::read_queue`]），要看词条得先 `load_entries`。
    entries_loaded: bool,
    outbox: Outbox,
    /// 用户词库里本来就有的词，停用和删除都不删它们。
    preexisting: HashSet<String>,
    dirty: HashSet<Uuid>,
    deleted: Vec<Uuid>,
    /// 待发送队列有了不是「送出」造成的变化（丢掉了用户原有词的「删除」），需要写回。
    outbox_dirty: bool,
    preexisting_dirty: bool,
}

impl State {
    fn view(&self) -> DictionaryCollectionsView {
        let pending = self.outbox.pending();
        DictionaryCollectionsView {
            collections: self
                .index
                .collections
                .iter()
                .map(|metadata| CollectionSummary {
                    id: metadata.id,
                    name: metadata.name.clone(),
                    kind: metadata.kind,
                    source: metadata.source.clone(),
                    enabled: metadata.enabled,
                    entry_count: metadata.entry_count,
                    pending: pending.get(&metadata.id).copied().unwrap_or(0),
                })
                .collect(),
            formats: IMPORT_FORMATS,
            outbox_pending: self.outbox.operations().count(),
            import: None,
            sent: None,
            queued: None,
            third_party_matches: None,
            word_page: None,
        }
    }

    fn position(&self, id: Uuid) -> Result<usize> {
        self.index
            .collections
            .iter()
            .position(|metadata| metadata.id == id)
            .ok_or(DictionaryCollectionsError::NotFound)
    }

    fn metadata(&self, id: Uuid) -> Result<&CollectionMetadata> {
        let index = self.position(id)?;
        Ok(&self.index.collections[index])
    }

    fn metadata_mut(&mut self, id: Uuid) -> Result<&mut CollectionMetadata> {
        let index = self.position(id)?;
        Ok(&mut self.index.collections[index])
    }

    fn entries(&self, id: Uuid) -> &[PersonalWord] {
        self.entries.get(&id).map(Vec::as_slice).unwrap_or_default()
    }

    /// 只留下还在某个集合里的词：哪个集合都没有的词不会再被删，不用记着。
    fn prune_preexisting(&mut self) {
        if self.preexisting.is_empty() {
            return;
        }
        let held: HashSet<String> = self
            .entries
            .values()
            .flatten()
            .map(PersonalWord::identity)
            .collect();
        let before = self.preexisting.len();
        self.preexisting.retain(|identity| held.contains(identity));
        if self.preexisting.len() != before {
            self.preexisting_dirty = true;
        }
    }

    /// 除 `id` 以外所有已启用集合里的词条身份。
    fn identities_elsewhere(&self, id: Uuid) -> HashSet<String> {
        self.index
            .collections
            .iter()
            .filter(|metadata| metadata.enabled && metadata.id != id)
            .flat_map(|metadata| self.entries(metadata.id))
            .map(PersonalWord::identity)
            .collect()
    }

    /// 新建一个启用的集合。
    fn insert(
        &mut self,
        name: &str,
        kind: PersonalWordKind,
        source: CollectionSource,
        words: Vec<PersonalWord>,
    ) -> Result<()> {
        if self.index.collections.len() >= MAX_COLLECTIONS {
            return Err(DictionaryCollectionsError::Limit);
        }
        let id = Uuid::new_v4();
        self.index.collections.push(CollectionMetadata {
            id,
            name: name.to_owned(),
            kind,
            source,
            enabled: true,
            entry_count: 0,
        });
        self.entries.insert(id, Vec::new());
        self.dirty.insert(id);
        self.append(id, words)
    }

    /// 把还没有的词加进集合（已有的同一个词跳过）；集合启用时把不在其他已启用集合里的新词排进待发送队列。
    fn append(&mut self, id: Uuid, words: Vec<PersonalWord>) -> Result<()> {
        let enabled = self.metadata(id)?.enabled;
        let elsewhere = if enabled {
            self.identities_elsewhere(id)
        } else {
            HashSet::new()
        };
        let entries = self.entries.entry(id).or_default();
        let mut identities: HashSet<String> = entries.iter().map(PersonalWord::identity).collect();
        for word in words {
            if !identities.insert(word.identity()) {
                continue;
            }
            if enabled && !elsewhere.contains(&word.identity()) {
                self.outbox.queue(OutboxKind::Add, id, word.clone());
            }
            entries.push(word);
        }
        let count = entries.len();
        self.metadata_mut(id)?.entry_count = count;
        self.dirty.insert(id);
        Ok(())
    }

    fn remove_identities(&mut self, id: Uuid, identities: &HashSet<String>) -> Result<()> {
        let enabled = self.metadata(id)?.enabled;
        let elsewhere = if enabled {
            self.identities_elsewhere(id)
        } else {
            HashSet::new()
        };
        let entries = self.entries.entry(id).or_default();
        let mut removed = Vec::new();
        entries.retain(|word| {
            if identities.contains(&word.identity()) {
                removed.push(word.clone());
                false
            } else {
                true
            }
        });
        let count = entries.len();
        if enabled {
            for word in removed {
                let identity = word.identity();
                if elsewhere.contains(&identity) {
                    continue;
                }
                if self.preexisting.contains(&identity) {
                    self.outbox.withdraw_addition(&identity);
                } else {
                    self.outbox.queue(OutboxKind::Remove, id, word);
                }
            }
        }
        self.metadata_mut(id)?.entry_count = count;
        self.dirty.insert(id);
        Ok(())
    }

    /// 启用：集合里不在其他已启用集合中的词排「加入」，已排的「删除」随之抵消。
    fn enable(&mut self, id: Uuid) -> Result<()> {
        let elsewhere = self.identities_elsewhere(id);
        let words: Vec<PersonalWord> = self.entries(id).to_vec();
        for word in words {
            if !elsewhere.contains(&word.identity()) {
                self.outbox.queue(OutboxKind::Add, id, word);
            }
        }
        Ok(())
    }

    /// 停用：只删不属于其他已启用集合、也不是用户原有的词，还没送出的「加入」随之抵消。
    fn disable(&mut self, id: Uuid) -> Result<()> {
        let elsewhere = self.identities_elsewhere(id);
        let words: Vec<PersonalWord> = self.entries(id).to_vec();
        for word in words {
            let identity = word.identity();
            if elsewhere.contains(&identity) {
                continue;
            }
            if self.preexisting.contains(&identity) {
                self.outbox.withdraw_addition(&identity);
            } else {
                self.outbox.queue(OutboxKind::Remove, id, word);
            }
        }
        Ok(())
    }
}

/// 解析一份导入文本，按可选的 `room` 上限收词，跳过 `existing` 里已有的和文件里重复的词。
fn parse_import(
    kind: PersonalWordKind,
    format: &str,
    text: &str,
    readings: Option<&dyn HanReadings>,
    existing: &HashSet<String>,
    room: Option<usize>,
) -> Result<(Vec<PersonalWord>, CollectionImportReport)> {
    let text = text.strip_prefix('\u{feff}').unwrap_or(text);
    if text.is_empty() {
        return Err(DictionaryCollectionsError::Import(ImportError::Empty));
    }
    if text.len() > MAX_IMPORT_TEXT_BYTES {
        return Err(DictionaryCollectionsError::Import(ImportError::TooLarge));
    }
    if crate::text::has_disallowed_control(text) {
        return Err(DictionaryCollectionsError::Import(
            ImportError::ControlCharacters,
        ));
    }
    if format == "hans" {
        if kind != PersonalWordKind::Pinyin {
            return Err(DictionaryCollectionsError::Invalid);
        }
        let readings = readings.ok_or(DictionaryCollectionsError::UnsupportedFormat)?;
        return Ok(parse_hans(text, readings, existing, room));
    }
    let requested = match format {
        // 细胞词库转出的就是标准 TSV。
        "txt" | "standard" | SCEL_FORMAT => ImportFormat::Standard,
        "windows" => ImportFormat::Windows,
        "rime" => ImportFormat::Rime,
        _ => return Err(DictionaryCollectionsError::UnsupportedFormat),
    };
    let requested = if format == SCEL_FORMAT {
        requested
    } else {
        requested.for_text(text)
    };
    // 读出了词条、全是已有的词或者集合已满，都说明列的顺序是对的。
    let usable = |parsed: &(Vec<PersonalWord>, CollectionImportReport)| {
        !parsed.0.is_empty() || parsed.1.duplicates > 0 || parsed.1.truncated
    };
    let parsed = parse_rows(kind, requested, text, existing, room);
    if usable(&parsed) {
        return Ok(parsed);
    }
    // 按要求的列顺序一条也读不出时换另一种顺序再读一次，见 `import::ImportReport::swapped`。细胞词库转出的文本列序是确定的，不换。
    let flipped = match requested {
        _ if format == SCEL_FORMAT => None,
        ImportFormat::Standard => Some(ImportFormat::Windows),
        ImportFormat::Windows => Some(ImportFormat::Standard),
        ImportFormat::Rime | ImportFormat::Gboard => None,
    };
    if let Some(other) = flipped {
        let mut retry = parse_rows(kind, other, text, existing, room);
        if usable(&retry) {
            retry.1.swapped = true;
            return Ok(retry);
        }
    }
    if parsed.1.failed == 0 {
        return Err(DictionaryCollectionsError::Import(
            ImportError::NoUsableRows,
        ));
    }
    Ok(parsed)
}

/// `bytes_base64` 的细胞词库：先按编码长度拒绝放不下的，再解码。
/// 来源是不是第三方词库。现在只有搜狗细胞词库；以后接入别家的二进制词库时加在这里。
fn third_party_source(source: &CollectionSource) -> bool {
    matches!(source, CollectionSource::Import { format } if format == SCEL_FORMAT)
}

/// 核对第三方词库时比较的身份：种类（五笔 86、98 和新世纪不分）、去掉音节分隔符和空白并转小写的编码、原样的词。
type ThirdPartyIdentity = (PersonalWordKind, String, String);

fn third_party_identity(word: &PersonalWord) -> ThirdPartyIdentity {
    let kind = match word.kind {
        PersonalWordKind::Wubi98 | PersonalWordKind::WubiXsj => PersonalWordKind::Wubi,
        kind => kind,
    };
    let key = word
        .key
        .chars()
        .filter(|c| *c != '\'' && *c != '-' && !c.is_whitespace())
        .flat_map(char::to_lowercase)
        .collect();
    (kind, key, word.value.clone())
}

fn decode_scel_base64(encoded: &str) -> Result<Vec<u8>> {
    use base64::Engine as _;
    if encoded.len() > scel::MAX_SCEL_BYTES.div_ceil(3) * 4 {
        return Err(DictionaryCollectionsError::TooLarge);
    }
    base64::engine::general_purpose::STANDARD
        .decode(encoded)
        .map_err(|_| DictionaryCollectionsError::Invalid)
}

fn scel_error(error: ScelError) -> DictionaryCollectionsError {
    match error {
        ScelError::NotScel | ScelError::Unsupported => {
            DictionaryCollectionsError::UnsupportedFormat
        }
        ScelError::TooLarge => DictionaryCollectionsError::TooLarge,
        ScelError::Empty => DictionaryCollectionsError::Import(ImportError::Empty),
        ScelError::Malformed => DictionaryCollectionsError::Malformed,
    }
}

fn record_failure(report: &mut CollectionImportReport, failure: ImportFailure) {
    report.failed += 1;
    if report.first_failures.len() < import::REPORTED_FAILURES {
        report.first_failures.push(failure);
    }
}

/// 逐行交给导入解析器，这样一份文件不受它每次 1000 行的上限限制，行号也从整份文本开头数起。
fn parse_rows(
    kind: PersonalWordKind,
    format: ImportFormat,
    text: &str,
    existing: &HashSet<String>,
    room: Option<usize>,
) -> (Vec<PersonalWord>, CollectionImportReport) {
    let mut words = Vec::new();
    let mut report = CollectionImportReport::default();
    let mut seen = HashSet::new();
    let mut in_yaml_header = false;
    for (index, line) in text.lines().enumerate() {
        let trimmed = line.trim();
        if format == ImportFormat::Rime {
            // Rime 的 `dict.yaml` 以 `---` 开始、`...` 结束的头部不是词条，和导入解析器的规则相同。
            if trimmed == "---" {
                in_yaml_header = true;
                continue;
            }
            if trimmed == "..." {
                in_yaml_header = false;
                continue;
            }
            if in_yaml_header {
                continue;
            }
        }
        if trimmed.is_empty() || trimmed.starts_with('#') {
            continue;
        }
        let parsed = import::parse_rows(import_kind(kind), format, line);
        for failure in parsed.first_failures {
            record_failure(
                &mut report,
                ImportFailure {
                    line: index + 1,
                    issue: failure.issue,
                },
            );
        }
        for entry in parsed.entries {
            let word = PersonalWord {
                kind,
                key: entry.key,
                value: entry.value,
                weight: entry.weight,
            };
            if word.validate_new().is_err() || word.value.len() > MAX_VALUE_BYTES {
                record_failure(
                    &mut report,
                    ImportFailure {
                        line: index + 1,
                        issue: import::ImportIssue::Rejected,
                    },
                );
                continue;
            }
            let identity = word.identity();
            if existing.contains(&identity) || !seen.insert(identity) {
                report.duplicates += 1;
                continue;
            }
            if room.is_some_and(|limit| words.len() >= limit) {
                report.truncated = true;
                return (words, report);
            }
            words.push(word);
        }
    }
    (words, report)
}

fn parse_hans(
    text: &str,
    readings: &dyn HanReadings,
    existing: &HashSet<String>,
    room: Option<usize>,
) -> (Vec<PersonalWord>, CollectionImportReport) {
    let mut words = Vec::new();
    let mut report = CollectionImportReport::default();
    let mut seen = HashSet::new();
    for (index, line) in text.lines().enumerate() {
        let value = line.trim();
        if value.is_empty() || value.starts_with('#') {
            continue;
        }
        let failure = |issue| ImportFailure {
            line: index + 1,
            issue,
        };
        if value.len() > MAX_VALUE_BYTES || !value.chars().all(super::is_han_character) {
            record_failure(&mut report, failure(import::ImportIssue::ValueTooLong));
            continue;
        }
        let Some(key) = readings.pinyin(value) else {
            record_failure(&mut report, failure(import::ImportIssue::Pinyin));
            continue;
        };
        let word = PersonalWord {
            kind: PersonalWordKind::Pinyin,
            key,
            value: value.to_owned(),
            weight: 10_000,
        };
        if word.validate_new().is_err() {
            record_failure(&mut report, failure(import::ImportIssue::Rejected));
            continue;
        }
        let identity = word.identity();
        if existing.contains(&identity) || !seen.insert(identity) {
            report.duplicates += 1;
            continue;
        }
        if room.is_some_and(|limit| words.len() >= limit) {
            report.truncated = true;
            break;
        }
        words.push(word);
    }
    (words, report)
}

mod batch;

#[cfg(test)]
mod tests;
