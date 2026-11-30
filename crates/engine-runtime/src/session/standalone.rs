//! 独立的输入会话（G1 句柄背后的会话），由 P1C-29 新写：不经 client-* 就能从 `host_json` 建起一个 [`InputSession`]，engine-capi 的 `msime_engine_input_*` 只是它上面的薄壳。
//!
//! 它照 host-api 的 `HostSession` 在今天的时点做宿主的那几步，但不读 client-* 的状态：
//!
//! - **偏好**经 [`crate::prefs::reader`] 读出打字子集：`preferences.dir` 读目录里的 `preferences.json`，`preferences.doc` 是调用方交来的信封；版本是 `edition`，没写时是 full（同 HostOptions 缺省 `edition` 时）。
//! - **路径**都由调用方解析好交进来（`resolved`）：host-api 今天经 client-providers 的资源包和词库更新找的粤拼、注音、笔画、日文和五笔词库、辅助码回退目录、语法模型、键盘重排模型目录和落定重排模型（`lib.rs` 的 `into_engine_options`、`collocation_model`、`settled_model_file`），这里不再去找；交错了 EngineOptions 就跟着错。
//! - **插件表**在 `tables_set`（P1C-34）之前是空的；偏好重建 Engine 时沿用 `options` 里已有的表。脚本集合同样在 `scripts_set` 之前是空的。
//! - **打字统计**写进 spool（[`SpoolStatistics`]），失焦和销毁时 [`SpoolStatistics::finish`]。
//! - **内置反馈**只判定不出声：按 [`feedback_decision`] 和 [`crate::typing_effect`] 的连击计数算出打字特效，声音由派发事实里的 `sound_cue` 交给调用方；事件攒在会话里等调用方取（[`StandaloneSession::take_events`]）。本地翻译的取消、键音设置和完整偏好的镜像都没有，对应的宿主步骤什么都不做。
//! - **租约**与 host-api 的选择完全相同：词库会话租约（`ffi/session.rs` 的 `session_dictionary_access`）和下载代次租约（`session_generation_lease`，[`crate::support::generation`]），都在 Engine 打开资源之前取，在 Engine 之后放（字段顺序）。
//!
//! 与 host-api 不同、要由调用方（Go）补上的：建会话时不写 `dictionary-updates/loaded.json`（client-providers 的 `record_loaded`），聚焦时不重新查找资源包（`refresh_resource_packs`）也不重读插件表。

use crate::lifecycle::{
    feedback_decision, FeedbackConsumer, InputClass, LifecycleEvent, LifecycleState,
};
use crate::prefs::edition::EditionTyping;
use crate::prefs::reader::{self, PreferencesRead, ReadError};
use crate::prefs::types::{GrammarModel, SentenceAssociationPreferences};
use crate::prefs::typing::TypingPreferences;
use crate::rerank::session::SessionRerankOptions;
use crate::session::dispatch::Dispatched;
use crate::session::focus::NewSession;
use crate::session::host::SessionHost;
use crate::session::initial_tables::InitialTables;
use crate::session::options::{
    self as session_options, EnginePaths, LanguageDictionaries, OptionInputs,
};
use crate::session::state::InputSession;
use crate::session::statistics::StatisticsHost;
use crate::spool::statistics::SpoolStatistics;
use crate::spool::{EfficiencyCommit, SpoolConfig};
use crate::support::generation::{self, GenerationLease};
use crate::typing_effect::{Combo, EffectSettings};
use crate::{Action, Transition, View};
use msime_engine::host::EngineOptions;
use msime_engine::DictionaryAccess;
use serde::Deserialize;
use std::cell::Cell;
use std::path::{Path, PathBuf};
use std::time::Instant;

/// `host_json` 现在的版本。
pub const HOST_JSON_API_VERSION: u32 = 1;
/// `host_json` 的字节上限，与 host-api 的 `HOST_OPTIONS_DOCUMENT_LIMIT`（偏好文档的上限）相同：文档里可能带着整份偏好。
pub const HOST_JSON_LIMIT: usize = reader::MAX_DOCUMENT_BYTES as usize;
/// 词库正在维护（设置进程在同步个人词库、换代次）时建会话的错误文本，与 client-services `dictionary::quiesce::BUSY` 相同，宿主据此稍后再建。
pub const DICTIONARY_MAINTENANCE_BUSY: &str = "dictionary maintenance busy";
/// 会话最多攒这么多生命周期事件等调用方取，再多的丢掉：不取事件的调用方不让会话的内存一直涨。
pub const MAX_BUFFERED_EVENTS: usize = 1024;

/// 本平台发布包可以不内置的资源文件组里与方案回退有关的那一组，与 client-core `resources::on_demand_artifacts` 在六个平台上给的五笔一组相同（日文一组只决定资源校验，不进 [`session_options::wubi_dictionary_missing`]）。
#[cfg(any(
    target_os = "macos",
    target_os = "windows",
    target_os = "linux",
    target_os = "android",
    target_os = "ios"
))]
const ON_DEMAND: &[&[&str]] = &[&[msime_engine::assets::WUBI_DICTIONARY]];
#[cfg(not(any(
    target_os = "macos",
    target_os = "windows",
    target_os = "linux",
    target_os = "android",
    target_os = "ios"
)))]
const ON_DEMAND: &[&[&str]] = &[];

// ---- host_json ----

#[path = "standalone_json.rs"]
mod host_json;

/// 建独立会话的文档（`msime_engine_input_new` 的 `host_json`）。不认识的键整份拒绝。
#[derive(Clone, Debug, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct HostJson {
    /// 必须是 [`HOST_JSON_API_VERSION`]。
    pub api_version: u32,
    pub paths: HostPaths,
    pub preferences: PreferencesSource,
    /// 产品版本 id（`shared/contracts/editions.json`），没写时是 full；不在版本表里时整份拒绝。
    #[serde(default)]
    pub edition: Option<String>,
    pub surface: Surface,
    /// HostOptions 里宿主声明的能力，缺省的取值与 HostOptions 缺键时相同。
    #[serde(default)]
    pub host: HostCapabilities,
    /// 调用方解析好的路径，见模块说明。
    #[serde(default)]
    pub resolved: ResolvedPaths,
    /// 打字统计写进的 spool：给了就按它打开进程的 spool（同 `msime_engine_spool_open`），没给时用进程里已经打开的那个。
    #[serde(default)]
    pub spool: Option<SpoolPaths>,
    /// 会话的打字统计开关：关着时选词位置和上屏效率都不记。
    pub statistics: bool,
    /// 内置反馈的打字特效设置，没给时不画特效也不计连击。
    #[serde(default)]
    pub typing_effect: Option<TypingEffect>,
}

/// Engine 的四个目录，加上状态目录。
#[derive(Clone, Debug, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct HostPaths {
    pub resources: String,
    pub user_data: String,
    pub cache: String,
    pub dictionaries: String,
    /// 状态目录（host-api 的 `state_root`，HostOptions 的 `preferences_directory`），只认绝对路径：下载代次租约在它下面找，用户自己的辅助码表根也是它。没有时不取代次租约。
    #[serde(default)]
    pub state: Option<String>,
}

/// 偏好从哪里来。
#[derive(Clone, Debug, Deserialize)]
#[serde(rename_all = "snake_case", deny_unknown_fields)]
pub enum PreferencesSource {
    /// 偏好文档的信封 `{format_version, revision, preferences}`。
    Doc(serde_json::Value),
    /// 放着 `preferences.json` 的目录；`reload` 不带文档时重读它。
    Dir(String),
}

/// 会话所在的键盘形态。
#[derive(Clone, Copy, Debug, PartialEq, Eq, Deserialize)]
#[serde(rename_all = "snake_case")]
pub enum Surface {
    Desktop,
    Touch,
}

/// HostOptions 里的宿主能力，键名与 HostOptions 相同。
#[derive(Clone, Copy, Debug, Default, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct HostCapabilities {
    #[serde(default)]
    pub phrase_preedit: Option<bool>,
    #[serde(default)]
    pub read_only_state: Option<bool>,
    #[serde(default)]
    pub quick_phrase_candidates: Option<bool>,
    #[serde(default)]
    pub korean_romaja: Option<bool>,
    /// `false`：这个会话不记选词位置和上屏效率（选词由另一个会话记）。
    #[serde(default)]
    pub selection_statistics: Option<bool>,
    /// `false`：不挂逐键重排。
    #[serde(default)]
    pub keyboard_reranker: Option<bool>,
    #[serde(default)]
    pub pause_rerank: Option<bool>,
}

/// 调用方解析好的路径。没给的就是没有。
#[derive(Clone, Debug, Default, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct ResolvedPaths {
    /// 粤拼、注音、笔画词库的文件，host-api 的 `LanguageDictionaries::resolve`（下载的优先，再是 HostOptions 的 `language_dictionaries` 目录）。
    #[serde(default)]
    pub language_dictionaries: LanguageDictionaryFiles,
    /// 下载的 `msime-japanese.dat`；没有时 Engine 读资源目录里的那份。
    #[serde(default)]
    pub japanese_dictionary: Option<String>,
    /// 下载的 `msime-wubi.db`，资源目录里有这份时不给。
    #[serde(default)]
    pub wubi_dictionary: Option<String>,
    /// 内置辅助码表的只读回退根目录（`EngineOptions::helpcode_fallback_resources`）。
    #[serde(default)]
    pub helpcode_fallback_resources: Option<String>,
    /// 各个语法模型装好后的文件，按偏好 `sentence_association.grammar_model` 选。
    #[serde(default)]
    pub collocation_models: CollocationModels,
    /// 逐键重排的句子模型文件（HostOptions 的 `sentence_model`）。
    #[serde(default)]
    pub sentence_model: Option<String>,
    /// ONNX 逐键重排模型的目录（HostOptions 的 `rerank_models`，或装好的 `rerank-model-small` 资源包的根）。
    #[serde(default)]
    pub rerank_models: Option<String>,
    /// 落定重排模型文件（随包的或下载的 `settled-model` 资源包里的）。
    #[serde(default)]
    pub settled_model: Option<String>,
}

#[derive(Clone, Debug, Default, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct LanguageDictionaryFiles {
    #[serde(default)]
    pub cantonese: Option<String>,
    #[serde(default)]
    pub zhuyin: Option<String>,
    #[serde(default)]
    pub stroke: Option<String>,
}

/// 语法模型的文件，键名是偏好里 `grammar_model` 的取值。
#[derive(Clone, Debug, Default, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct CollocationModels {
    #[serde(default)]
    pub wanxiang: Option<String>,
    #[serde(default)]
    pub baguwen_word: Option<String>,
    #[serde(default)]
    pub baguwen_compact: Option<String>,
    #[serde(default)]
    pub baishuang: Option<String>,
}

impl CollocationModels {
    /// 选中的语法模型装好后的文件，没选或没装时为空（引擎逐字节退回无模型基线）。
    fn path(&self, preferences: &SentenceAssociationPreferences) -> PathBuf {
        let path = match preferences.grammar_model {
            GrammarModel::None => None,
            GrammarModel::Wanxiang => self.wanxiang.as_deref(),
            GrammarModel::BaguwenWord => self.baguwen_word.as_deref(),
            GrammarModel::BaguwenCompact => self.baguwen_compact.as_deref(),
            GrammarModel::Baishuang => self.baishuang.as_deref(),
        };
        path.map(PathBuf::from).unwrap_or_default()
    }
}

/// `msime_engine_spool_open` 的 `{dir, preferences_dir}`。
#[derive(Clone, Debug, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct SpoolPaths {
    pub dir: String,
    #[serde(default)]
    pub preferences_dir: Option<String>,
}

/// 打字特效设置，同 [`EffectSettings`]。
#[derive(Clone, Copy, Debug, Default, PartialEq, Eq, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct TypingEffect {
    /// 效果样式的编号（`EffectStyle::code`），0 不画。
    #[serde(default)]
    pub style: u32,
    #[serde(default)]
    pub combo_counter: bool,
    #[serde(default)]
    pub tier_sound: bool,
}

impl From<TypingEffect> for EffectSettings {
    fn from(effect: TypingEffect) -> Self {
        EffectSettings {
            style: effect.style,
            combo_counter: effect.combo_counter,
            tier_sound: effect.combo_counter && effect.tier_sound,
        }
    }
}

// ---- errors ----

/// 建不了会话或换不了偏好的原因。
#[derive(Debug, thiserror::Error)]
pub enum StandaloneError {
    /// `host_json` 读不了：不是 JSON、有不认识的键、超过 [`HOST_JSON_LIMIT`]、路径不对。
    #[error("invalid host_json: {0}")]
    Invalid(String),
    #[error("unsupported host_json api_version")]
    UnsupportedVersion,
    #[error("unknown edition id {0:?}")]
    UnknownEdition(String),
    /// 偏好读不了。
    #[error(transparent)]
    Preferences(#[from] ReadError),
    /// 偏好的修订号比会话已有的旧，或修订号相同而内容不同。
    #[error("stale or conflicting preferences revision")]
    StaleRevision,
    /// `reload` 没带文档，而会话的偏好不是从目录来的。
    #[error("no preferences directory to reread")]
    NoPreferencesDirectory,
    /// 词库正在维护，见 [`DICTIONARY_MAINTENANCE_BUSY`]。
    #[error("dictionary maintenance busy")]
    DictionaryBusy,
    #[error("dictionary access unavailable")]
    DictionaryUnavailable,
    /// Engine 或 runtime 的错误，原文同 host-api 的错误文本。
    #[error("{0}")]
    Engine(String),
}

impl From<String> for StandaloneError {
    fn from(error: String) -> Self {
        StandaloneError::Engine(error)
    }
}

// ---- the session ----

/// 会话是给谁用的，同 host-api 的 `SessionUse`。
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum SessionUse {
    /// 宿主的输入会话。
    Input,
    /// 只用来看一串按键给出哪些候选：不记打字统计，不报告落定重排模型。
    Preview,
}

/// 一个独立会话：[`InputSession`] 加上宿主一侧的状态（[`StandaloneHost`]）和两把租约。
///
/// 字段顺序就是放手的顺序：Engine（在 `input` 里）先关掉文件，再放词库会话租约，最后放代次租约，同 host-api `HostSession` 的 `input`、`_dictionary_access`、`_generation_lease`。
pub struct StandaloneSession {
    input: InputSession,
    host: StandaloneHost,
    closing: bool,
    /// 只读宿主在只读布局下（词库就是随包资源）不取租约，为 `None`。
    _dictionary_access: Option<DictionaryAccess>,
    /// 资源是状态目录下的下载代次时持着，见 [`crate::support::generation`]。
    generation_lease: Option<GenerationLease>,
}

/// 独立会话在宿主一侧的状态，在今天的时点经 [`SessionHost`]、[`StatisticsHost`] 和 [`FeedbackConsumer`] 交给 [`InputSession`]。
pub struct StandaloneHost {
    preview: bool,
    surface: Surface,
    /// 偏好从哪里来；`reload` 不带文档时按它重读。
    preferences: PreferencesSource,
    edition: &'static EditionTyping,
    state_root: Option<PathBuf>,
    collocation_models: CollocationModels,
    statistics: SpoolStatistics,
    typing_effect: EffectSettings,
    combo: Cell<Combo>,
    events: Vec<LifecycleEvent>,
}

impl StandaloneSession {
    /// 按 `host_json` 建会话，返回会话和它的第一个 view。
    pub fn open(host_json: &[u8], usage: SessionUse) -> Result<(Self, View), StandaloneError> {
        Self::open_with_tables(host_json, usage, InitialTables::default())
    }

    /// 先安装已解析的初始表再创建 Runtime；第一张视图仍是 generation 0。
    pub fn open_with_tables(
        host_json: &[u8],
        usage: SessionUse,
        tables: InitialTables,
    ) -> Result<(Self, View), StandaloneError> {
        if host_json.len() > HOST_JSON_LIMIT {
            return Err(StandaloneError::Invalid("document too large".into()));
        }
        let document = host_json::read(host_json)?;
        Self::open_document_with_tables(document, usage, tables)
    }

    /// [`Self::open`]，文档已经解析好。
    pub fn open_document(
        document: HostJson,
        usage: SessionUse,
    ) -> Result<(Self, View), StandaloneError> {
        Self::open_document_with_tables(document, usage, InitialTables::default())
    }

    fn open_document_with_tables(
        document: HostJson,
        usage: SessionUse,
        tables: InitialTables,
    ) -> Result<(Self, View), StandaloneError> {
        if document.api_version != HOST_JSON_API_VERSION {
            return Err(StandaloneError::UnsupportedVersion);
        }
        let edition = match document.edition.as_deref() {
            None => EditionTyping::full(),
            Some(id) => EditionTyping::by_id(id)
                .ok_or_else(|| StandaloneError::UnknownEdition(id.to_owned()))?,
        };
        let read = read_preferences(&document.preferences, edition)?;
        let applied = read.typing;
        let capabilities = document.host;
        let read_only_state = capabilities.read_only_state == Some(true);
        let preview = usage == SessionUse::Preview;
        let recorded_elsewhere =
            preview || capabilities.selection_statistics == Some(false) || read_only_state;
        let state_root = document
            .paths
            .state
            .as_deref()
            .map(PathBuf::from)
            .filter(|path| path.is_absolute());
        let mut resolved = document.resolved;
        let mounted = crate::rerank::mount::current();
        if resolved.rerank_models.is_none() {
            resolved.rerank_models = mounted.rerank_models;
        }
        if resolved.settled_model.is_none() {
            resolved.settled_model = mounted.settled_model;
        }
        let rerank = SessionRerankOptions {
            sentence_model: resolved.sentence_model.clone(),
            keyboard_reranker_allowed: capabilities.keyboard_reranker != Some(false),
            pause_rerank: capabilities.pause_rerank == Some(true),
            rerank_models: resolved.rerank_models.clone(),
            settled_model: resolved.settled_model.clone(),
        };
        let mut options = engine_options(
            &document.paths,
            &resolved,
            state_root.as_deref(),
            &applied,
            edition,
            &capabilities,
        );
        let initial_effect = tables.install(&mut options);
        if read_only_state {
            // 同 host-api：只读宿主不学习，回车也不学英文词（学的词会写进只读布局下的随包资源）。
            options.learning = false;
            options.learn_english_on_enter = false;
        }
        if let Some(spool) = &document.spool {
            let config = SpoolConfig::new(
                &spool.dir,
                spool.preferences_dir.as_ref().map(PathBuf::from),
            );
            if let Err(error) = crate::spool::open(config) {
                crate::support::diagnostics::report("spool not opened", &error.to_string());
            }
        }
        let statistics = SpoolStatistics::new(
            crate::spool::process(),
            document.statistics,
            recorded_elsewhere,
        );
        let dictionary_access = session_dictionary_access(&options, read_only_state)?;
        let generation_lease =
            session_generation_lease(&options, state_root.as_deref(), read_only_state);
        let (mut input, view) = InputSession::new(
            NewSession {
                options,
                applied,
                edition,
                phrase_preedit: capabilities.phrase_preedit.unwrap_or(false),
                read_only_state,
                quick_phrase_candidates: capabilities.quick_phrase_candidates.unwrap_or(false),
                korean_romaja: capabilities.korean_romaja.unwrap_or(false),
                rerank,
                onnx_source: onnx_rerank_source,
                sound_packs: None,
                state_root: state_root.as_deref(),
            },
            |_| {},
            crate::rerank::bundled_settled_model,
        )?;
        // 创建文档也是已接受的快照：第一次 reload 同样不能倒退修订号。
        input.requested = Some(crate::session::state::RequestedTyping {
            revision: read.document.revision,
            preferences: input.applied.clone(),
        });
        input.requested_settled = true;
        let host = StandaloneHost {
            preview,
            surface: document.surface,
            preferences: document.preferences,
            edition,
            state_root,
            collocation_models: resolved.collocation_models,
            statistics,
            typing_effect: initial_effect
                .or(document.typing_effect)
                .map(Into::into)
                .unwrap_or_default(),
            combo: Cell::default(),
            events: Vec::new(),
        };
        // 开关开着的输入会话写一行模型接上没有，同 host-api 的 `create_session`。
        if !preview && input.applied.sentence_association.neural_desktop {
            host.report_settled(&input);
        }
        Ok((
            StandaloneSession {
                input,
                host,
                closing: false,
                _dictionary_access: dictionary_access,
                generation_lease,
            },
            view,
        ))
    }

    /// 会话号，就是 view 的 `session`。
    pub fn handle(&self) -> u64 {
        self.input.runtime.session
    }

    pub fn input(&self) -> &InputSession {
        &self.input
    }

    /// 直接读写每键状态的 setter（分页、繁简、大写锁定、组码网格、在线行……）。要宿主步骤的调用走本类型的同名方法。
    pub fn input_mut(&mut self) -> &mut InputSession {
        &mut self.input
    }

    /// 脚本健康状态所属的真实配置域；没有状态目录时沿用用户数据目录。
    pub fn script_domain(&self) -> &Path {
        self.host
            .state_root
            .as_deref()
            .unwrap_or_else(|| Path::new(&self.input.options.user_data))
    }

    pub fn surface(&self) -> Surface {
        self.host.surface
    }

    /// 这个会话是否持着下载代次的租约。
    pub fn holds_generation_lease(&self) -> bool {
        self.generation_lease.is_some()
    }

    /// 派发一个动作，见 [`InputSession::dispatch`]。
    pub fn dispatch(
        &mut self,
        action: Action,
        class: Option<InputClass>,
    ) -> Result<Dispatched, String> {
        self.input.dispatch(action, class, &mut self.host)
    }

    /// 聚焦或失焦，同 host-api 的 `focus_session`：失焦先把攒着的打字统计交给 spool 并等它写完、写下个人学习，聚焦先丢掉上一个字段的脚本实例、让插件指令跟上脚本授权。
    pub fn focus(&mut self, focused: bool) -> Result<Transition, String> {
        let pending = self.input.focus_begin(focused);
        if focused {
            self.input.lifecycle_focus_in();
            self.input.refresh_plugin_commands();
        } else {
            self.host.statistics.finish(&self.input.options);
            msime_engine::flush_personal_learning();
        }
        self.input.focus_finish(pending, focused, &mut self.host)
    }

    /// 换偏好：`document` 是新的信封，`None` 时重读 `preferences.dir`。与上一份相同（修订号和打字子集都相同）时只做 [`InputSession::update_unchanged`]；否则修订号不能比上一份旧、相同时内容不能不同，`preferences_pending` 按打字子集与已应用的那份比（`usage_reporting_consent` 不算，同 host-api 的 `session_preferences_differ`）。`Ok` 的值是没用偏好里那个方案时的原因。
    pub fn reload(&mut self, document: Option<&[u8]>) -> Result<Option<String>, StandaloneError> {
        let read = match document {
            Some(bytes) => reader::decode(bytes)?,
            None => match &self.host.preferences {
                PreferencesSource::Dir(directory) => {
                    reader::read(Path::new(directory), Some(&self.host.edition.id))?
                }
                PreferencesSource::Doc(_) => return Err(StandaloneError::NoPreferencesDirectory),
            },
        };
        let revision = read.document.revision;
        let typing = read.typing;
        if let Some(previous) = &self.input.requested {
            if self.input.requested_settled
                && previous.revision == revision
                && previous.preferences == typing
            {
                return Ok(self.input.update_unchanged(&mut self.host)?);
            }
            if revision < previous.revision
                || (revision == previous.revision && previous.preferences != typing)
            {
                return Err(StandaloneError::StaleRevision);
            }
        }
        let preferences_pending = typing_differs(&typing, &self.input.applied);
        Ok(self
            .input
            .update(&mut self.host, revision, typing, preferences_pending)?)
    }

    /// 宿主临时切换中英文标点，见 [`InputSession::set_chinese_punctuation`]。
    pub fn set_chinese_punctuation(&mut self, enabled: bool) -> Result<(), String> {
        self.input.set_chinese_punctuation(enabled, &mut self.host)
    }

    /// 见 [`InputSession::set_punctuation_lock`]。
    pub fn set_punctuation_lock(&mut self, lock: u8) -> Result<(), String> {
        self.input.set_punctuation_lock(lock, &mut self.host)
    }

    /// 见 [`InputSession::set_english_mode`]。
    pub fn set_english_mode(&mut self, enabled: bool) -> Result<(), String> {
        self.input.set_english_mode(enabled, &mut self.host)
    }

    /// 选择加入生命周期核心，返回实际启用的位，见 [`InputSession::set_lifecycle`]。脚本插件的位置不在这里记：脚本由 `scripts_set`（P1C-34）交进来。
    pub fn set_lifecycle(&mut self, flags: u32) -> u32 {
        let handle = self.handle();
        self.input
            .set_lifecycle(handle, flags, &mut self.host, |_, _| {})
    }

    /// 一次物理按下，见 [`InputSession::lifecycle_key`]。
    pub fn lifecycle_key(&mut self, key: u32) -> u32 {
        self.input.lifecycle_key(&mut self.host, key)
    }

    /// 报告字段属性，见 [`InputSession::lifecycle_set_traits`]。
    pub fn lifecycle_set_traits(&mut self, traits: u32) -> u32 {
        self.input.lifecycle_set_traits(&mut self.host, traits)
    }

    /// 输入法在这个会话里激活或停用，见 [`InputSession::lifecycle_set_active`]。
    pub fn lifecycle_set_active(&mut self, active: bool) -> bool {
        self.input.lifecycle_set_active(&mut self.host, active)
    }

    /// 旁路调用之前采样，之后用 [`Self::lifecycle_settle`] 推导视图类事件，同 host-api 的旁路调用。
    pub fn lifecycle_begin_side_channel(&self) -> Option<crate::lifecycle::Pending> {
        self.input
            .lifecycle_begin(crate::lifecycle::Call::SideChannel)
    }

    /// 见 [`InputSession::lifecycle_settle`]。
    pub fn lifecycle_settle(&mut self, pending: Option<crate::lifecycle::Pending>) {
        self.input.lifecycle_settle(pending, &mut self.host);
    }

    /// 自上次以来攒下的生命周期事件（最多 [`MAX_BUFFERED_EVENTS`] 个），取走后清空。
    pub fn take_events(&mut self) -> Vec<LifecycleEvent> {
        std::mem::take(&mut self.host.events)
    }

    /// 打字特效的一次事件（`msime_engine_input_typing_effect`）：按会话的设置推进连击计数，见 [`crate::typing_effect::advance`]。
    pub fn typing_effect(&self, event: u32) -> u32 {
        self.host.typing_effect(event)
    }

    /// 换打字特效设置（`tables_set` 的 `typing_effect`）。
    pub fn set_typing_effect(&mut self, effect: TypingEffect) {
        self.host.typing_effect = effect.into();
    }

    /// 把攒着的打字统计交给 spool 并等它写完（`flush_all`）。
    pub fn flush_statistics(&mut self) {
        self.host.statistics.finish(&self.input.options);
    }

    /// 只执行一次的关闭准备：仍由 owner 持有会话时撤销落定任务、发送 destroy 生命周期并结清统计。存储写回失败后会话已关闭，只能显式刷新或重试释放，不能重新输入。
    pub fn prepare_close(&mut self) {
        if self.closing {
            return;
        }
        self.closing = true;
        crate::settled::abandon_settled_job(self.handle());
        self.input.lifecycle_destroy(&mut self.host);
        self.host.statistics.finish(&self.input.options);
        #[cfg(not(target_os = "android"))]
        msime_engine::flush_personal_learning();
    }
}

impl Drop for StandaloneSession {
    /// 销毁会话，同 host-api 的 `destroy_session`：先撤销本会话未收取的落定重排任务；还在组字时先发 `composition_end{Destroyed}`、最后发 `session_end`，再把攒着的统计交给 spool 并等它写完；Android 以外还写下个人学习。之后按字段顺序放手。
    fn drop(&mut self) {
        self.prepare_close();
    }
}

impl StandaloneHost {
    fn typing_effect(&self, event: u32) -> u32 {
        crate::typing_effect::advance(&self.typing_effect, &self.combo, event, Instant::now())
    }

    /// 写一行落定重排模型接上没有，类别与 host-api 的 `report_settled_model` 相同。
    fn report_settled(&self, session: &InputSession) {
        let report = crate::support::diagnostics::report;
        match (session.rerank.settled_model.as_deref(), &self.state_root) {
            (Some(model), _) if session.rerank.settled_model_attached => {
                report("settled model attached", &model.display().to_string())
            }
            (Some(model), _) => report("settled model not loaded", &model.display().to_string()),
            (None, Some(state_root)) => report(
                "settled model missing",
                &format!(
                    "no settled-model pack under {}",
                    state_root.join("resource-packs").display()
                ),
            ),
            (None, None) => report(
                "settled model missing without state directory",
                &format!(
                    "no absolute preferences_directory; resources {}",
                    session.options.resources
                ),
            ),
        }
    }
}

impl SessionHost for StandaloneHost {
    fn dictionaries(&self, options: &EngineOptions) -> LanguageDictionaries {
        LanguageDictionaries::of_engine_options(options, ON_DEMAND)
    }

    fn collocation_model(&self, preferences: &SentenceAssociationPreferences) -> PathBuf {
        self.collocation_models.path(preferences)
    }

    /// 插件表由 `tables_set` 交进来，偏好重建时沿用 `options` 里已有的表。
    fn stamp_plugin_tables(&mut self, _options: &mut EngineOptions) {}

    fn commit_plugin_tables(&mut self) {}

    /// 没有完整偏好的镜像。
    fn preferences_applied(&mut self) {}

    fn sound_packs(&self) -> Option<&Path> {
        None
    }

    fn state_root(&self) -> Option<&Path> {
        self.state_root.as_deref()
    }

    fn report_settled_model(&self, session: &InputSession) {
        if self.preview || !session.runtime.settled_rerank_enabled() {
            return;
        }
        self.report_settled(session);
    }

    /// 本地翻译不在这个进程里。
    fn cancel_local_translation(&mut self) {}

    fn requested_replaced(&mut self) {}

    /// 键音由调用方自己放，设置也由它自己拿着。
    fn update_key_sound(&mut self) {}

    fn restamp_key_sound(&mut self) {}
}

impl StatisticsHost for StandaloneHost {
    type Efficiency = EfficiencyCommit;

    fn efficiency_candidate(
        &mut self,
        session: &InputSession,
        action: &Action,
    ) -> Option<EfficiencyCommit> {
        self.statistics.efficiency_candidate(session, action)
    }

    fn count_efficiency(&mut self, candidate: EfficiencyCommit) {
        self.statistics.count_efficiency(candidate);
    }

    fn count_selection(&mut self, session: &InputSession, position: usize) {
        self.statistics.count_selection(session, position);
    }
}

impl FeedbackConsumer for StandaloneHost {
    /// 记下事件；FEEDBACK 下按内置反馈的判定算打字特效，同 host-api `HostFeedback::feedback` 的判定，只是不出声（声音在派发事实的 `sound_cue` 里）。
    fn emit(&mut self, state: &LifecycleState, event: LifecycleEvent) -> Option<u32> {
        if self.events.len() < MAX_BUFFERED_EVENTS {
            self.events.push(event);
        }
        if !state.feedback() {
            return None;
        }
        let decision = feedback_decision(event, state.traits(), state.held_piece())?;
        Some(self.typing_effect(decision.effect_event))
    }

    /// 背景音乐由调用方放。
    fn release_music(&mut self, _state: &LifecycleState) {}
}

// ---- creation steps ----

/// 按偏好来源读出偏好。
fn read_preferences(
    source: &PreferencesSource,
    edition: &EditionTyping,
) -> Result<PreferencesRead, StandaloneError> {
    Ok(match source {
        PreferencesSource::Doc(document) => {
            let bytes = serde_json::to_vec(document)
                .map_err(|error| StandaloneError::Invalid(error.to_string()))?;
            reader::decode(&bytes)?
        }
        PreferencesSource::Dir(directory) => reader::read(Path::new(directory), Some(&edition.id))?,
    })
}

/// 请求的打字子集与已应用的是否不同到要重建 Engine：`usage_reporting_consent` 不算，同 host-api 的 `session_preferences_differ`。
fn typing_differs(requested: &TypingPreferences, applied: &TypingPreferences) -> bool {
    if requested.usage_reporting_consent == applied.usage_reporting_consent {
        return requested != applied;
    }
    let mut requested = requested.clone();
    requested.usage_reporting_consent = applied.usage_reporting_consent.clone();
    requested != *applied
}

/// 建会话时的 EngineOptions，同 host-api 的 `HostOptions::into_engine_options`，只是路径由调用方解析好。
fn engine_options(
    paths: &HostPaths,
    resolved: &ResolvedPaths,
    state_root: Option<&Path>,
    preferences: &TypingPreferences,
    edition: &EditionTyping,
    capabilities: &HostCapabilities,
) -> EngineOptions {
    let resources = Path::new(&paths.resources);
    let wubi = resolved.wubi_dictionary.clone().unwrap_or_default();
    let languages = &resolved.language_dictionaries;
    let dictionaries = LanguageDictionaries {
        cantonese: languages.cantonese.as_deref().map(PathBuf::from),
        zhuyin: languages.zhuyin.as_deref().map(PathBuf::from),
        stroke: languages.stroke.as_deref().map(PathBuf::from),
        wubi_missing: session_options::wubi_dictionary_missing(resources, &wubi, ON_DEMAND),
    };
    let japanese = resolved.japanese_dictionary.clone().unwrap_or_default();
    let has_japanese_model = (!japanese.is_empty() && Path::new(&japanese).is_file())
        || resources
            .join(msime_engine::assets::JAPANESE_MODEL)
            .is_file();
    let inputs = OptionInputs {
        preferences,
        edition,
        dictionaries: &dictionaries,
        collocation_model: resolved
            .collocation_models
            .path(&preferences.sentence_association),
        quick_phrase_candidates: capabilities.quick_phrase_candidates.unwrap_or(false),
        korean_romaja: capabilities.korean_romaja.unwrap_or(false),
    };
    let text = |path: &Option<String>| path.clone().unwrap_or_default();
    let paths = EnginePaths {
        resources: paths.resources.clone(),
        user_data: paths.user_data.clone(),
        cache: paths.cache.clone(),
        dictionaries: paths.dictionaries.clone(),
        helpcode_fallback_resources: resolved.helpcode_fallback_resources.clone(),
        // 用户自己的辅助码表放在状态根下，同 host-api。
        custom_helpcode_root: state_root.and_then(Path::to_str).map(str::to_owned),
        cantonese_dictionary: text(&languages.cantonese),
        zhuyin_dictionary: text(&languages.zhuyin),
        stroke_dictionary: text(&languages.stroke),
        japanese_dictionary: japanese,
        wubi_dictionary: wubi,
        has_japanese_model,
    };
    session_options::engine_options(paths, &inputs)
}

/// 建会话持着的词库会话租约，与 host-api `ffi/session.rs` 的 `session_dictionary_access` 的选择相同：只读宿主的只读布局（词库就是随包资源）不取；其余只读宿主只读打开已有的锁文件；词库正在维护时是 [`StandaloneError::DictionaryBusy`]。
fn session_dictionary_access(
    options: &EngineOptions,
    read_only_state: bool,
) -> Result<Option<DictionaryAccess>, StandaloneError> {
    if read_only_state && options.dictionaries == options.resources {
        return Ok(None);
    }
    let lease = if read_only_state {
        DictionaryAccess::try_session_read_only
    } else {
        DictionaryAccess::try_session
    };
    lease(
        Path::new(&options.user_data),
        Path::new(&options.dictionaries),
    )
    .map_err(|_| StandaloneError::DictionaryUnavailable)?
    .ok_or(StandaloneError::DictionaryBusy)
    .map(Some)
}

/// 在 Engine 打开资源文件之前占用下载的词库代次，与 host-api 的 `session_generation_lease` 相同：没有状态目录、随包资源或者锁文件建不了时没有凭证，不影响输入；只读宿主只读打开装代次时建好的锁文件。
fn session_generation_lease(
    options: &EngineOptions,
    state_root: Option<&Path>,
    read_only_state: bool,
) -> Option<GenerationLease> {
    let resources = Path::new(&options.resources);
    state_root.and_then(|state| {
        if read_only_state {
            generation::lease_read_only(state, resources)
        } else {
            generation::lease(state, resources)
        }
    })
}

/// 会话的 ONNX 重排模型来源：调用方在 `resolved.rerank_models` 里给了目录就是那里，否则在随包资源旁边找；状态目录下的 `rerank-model-small` 资源包由调用方解析进 `rerank_models`，这里不按锁核对。
fn onnx_rerank_source(
    resources: &str,
    bundle: Option<&str>,
    models: Option<&str>,
    sound_packs: Option<&Path>,
    _state_root: Option<&Path>,
) -> Option<PathBuf> {
    crate::rerank::onnx_rerank_source(resources, bundle, models, sound_packs, || None)
}

#[path = "standalone_online.rs"]
pub mod online;
