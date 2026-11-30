//! 事件 spool v1：没有 Go 的进程（iOS 键盘扩展、Windows TIP、G1 会话所在的宿主）把打字统计和遥测记录写进一个目录，由 Go 收取，由 P1C-27 新写。格式见 `shared/contracts/event-spool/v1/README.md`。
//!
//! - **段文件。** 记录是 JSONL 行 `{kind, ts, payload}`（遥测行另带 `consent_epoch`），攒成一段先写进 `<dir>/v1/tmp/`，fsync 之后改名进 `<dir>/v1/ready/<unix_ms>-<pid>-<seq>.jsonl`，所以每个 TIP 实例这样的多个进程可以共用一个目录，收取方只看得到完整的段。收取方读完一段就删掉它。
//! - **总量上限。** `ready/` 里的段合计不超过 [`SpoolConfig::max_bytes`]（缺省 [`MAX_SPOOL_BYTES`]）：写新段之前从最旧的段删起，删掉的和因队列满丢掉的记录写成新段里的一行 `spool_dropped`。32 位 Windows 上没有收取方（设计 10.1 节问题 3），上限是唯一让目录不再长大的东西。
//! - **写线程。** 每个 [`Spool`] 有一个写线程，进程里经 [`open`] 打开的那一个就是进程唯一的那条（[`process`]）。[`Spool::record`] 不碰磁盘：记录进有界队列，满了就丢并计数。[`Spool::flush`] 等写线程把队列里的全部写成段再返回，给失焦、销毁会话和 `flush_all` 用。
//! - **遥测同意（10.1 节问题 12，10.3 节 G6）。** 遥测行只在配置的偏好目录里 `usage_reporting` 开着并且有合法的 `usage_reporting_consent` 时写，每一行带那次同意的代次（`consent_epoch`），记录时刻早于同意开始时刻的行不写：收取方照 client-services `telemetry::with_consent_epoch` 的规则只收代次与当前同意相同的行。读同意在写线程上，写一段时读一次偏好。打字统计的行跟着会话的统计开关走（[`statistics::SpoolStatistics`]），与遥测同意无关。
//! - **不写上屏文字。** 上屏效率的行只有按键数和两个布尔值：读音在写线程上用会话的 Engine 选项查（[`crate::session::statistics::spelling_keys`]），文字在内存里用完即丢。`personal_wordbook_add` 不是 spool 记录：它的结果决定宿主给用户看的提示（10.3 节 G6）。

mod consent;
mod line;
pub mod statistics;
mod writer;

#[cfg(test)]
mod tests;

pub use consent::consent_epoch;
pub use line::{
    parse_line, parse_segment_name, read_segment, ready_segments, ActivePayload, CrashPayload,
    DroppedPayload, EfficiencyLine, EfficiencyPayload, Line, LineError, SegmentName,
    SelectionsPayload, MAX_MESSAGE_CHARS, MAX_STACK_BYTES, PLATFORMS,
};

use msime_engine::host::EngineOptions;
use std::io;
use std::path::{Path, PathBuf};
use std::sync::atomic::{AtomicU64, Ordering};
use std::sync::mpsc;
use std::sync::{Arc, Mutex};
use std::time::Duration;

/// 本格式版本在 spool 目录下的子目录名。
pub const VERSION_DIRECTORY: &str = "v1";
/// 正在写的段所在的子目录（在 [`VERSION_DIRECTORY`] 下）。
pub const TMP_DIRECTORY: &str = "tmp";
/// 写完的段所在的子目录（在 [`VERSION_DIRECTORY`] 下），收取方只读这里。
pub const READY_DIRECTORY: &str = "ready";
/// 写完的段的扩展名。
pub const SEGMENT_EXTENSION: &str = "jsonl";
/// `ready/` 里的段合计的缺省上限，与设计第 2 节给 Android `files/core-spool/` 定的 1 MiB 相同。
pub const MAX_SPOOL_BYTES: u64 = 1024 * 1024;
/// 一行（含换行）的字节上限，与遥测服务端的请求体上限 `MAX_EVENT_BYTES` 相同。
pub const MAX_LINE_BYTES: usize = 32 * 1024;
/// [`SpoolConfig::max_bytes`] 的下限：一段最多是上限的四分之一再加一行，留得下最旧的段被删之后的新段。
pub const MIN_SPOOL_BYTES: u64 = 4 * MAX_LINE_BYTES as u64;
/// 一段攒到这么多字节就写出，不等 [`FLUSH_DELAY`]；上限小时取上限的四分之一。
pub const SEGMENT_BYTES: usize = 64 * 1024;
/// 第一条没写出的记录最多等这么久就写成段。
pub const FLUSH_DELAY: Duration = Duration::from_secs(2);
/// 记录队列的长度，满了 [`Spool::record`] 丢掉记录并计数。
pub const QUEUE_CAPACITY: usize = 1024;
/// [`Spool::flush`] 最多等写线程这么久。
pub const FLUSH_TIMEOUT: Duration = Duration::from_secs(5);
/// 同一段里的上屏效率最多这么多条，与 host-api 每个会话两次写统计之间最多记下的上屏数（`EFFICIENCY_BATCH_LIMIT`）相同。
pub const MAX_EFFICIENCY_COMMITS: usize = 256;
/// 选词位置分几档：前 `RANKS` 个位置各一档，再往后的合成一档，与 client-services `typing_statistics::RANKS` 相同（spool_replay 测试核对）。
pub const RANKS: usize = 9;

/// spool 的一种记录。`code` 是 `msime_engine_spool_record` 的 `kind` 参数，`name` 是行里的 `kind`。
#[derive(Clone, Copy, Debug, PartialEq, Eq, Hash)]
pub enum Kind {
    /// 一批选词位置：`{ranks: [10 个计数]}`，见 [`SelectionsPayload`]。
    TypingSelections,
    /// 一批上屏效率：`{commits: [{typed_keys, spelled_keys, sentence, prediction}]}`，见 [`EfficiencyPayload`]。
    TypingEfficiency,
    /// 宿主今天活跃过：`{platform, version}`，见 [`ActivePayload`]。
    TelemetryActive,
    /// 宿主捕获的一次崩溃：`{platform, version, component, message, stack}`，见 [`CrashPayload`]。
    TelemetryCrash,
    /// spool 自己写的：之前丢掉了多少，见 [`DroppedPayload`]。不能经 [`Spool::record`] 写。
    SpoolDropped,
}

impl Kind {
    /// 所有种类，按 `code` 的顺序（`SpoolDropped` 最后）。
    pub const ALL: [Kind; 5] = [
        Kind::TypingSelections,
        Kind::TypingEfficiency,
        Kind::TelemetryActive,
        Kind::TelemetryCrash,
        Kind::SpoolDropped,
    ];

    /// 行里的 `kind`。
    pub fn name(self) -> &'static str {
        match self {
            Kind::TypingSelections => "typing_selections",
            Kind::TypingEfficiency => "typing_efficiency",
            Kind::TelemetryActive => "telemetry_active",
            Kind::TelemetryCrash => "telemetry_crash",
            Kind::SpoolDropped => "spool_dropped",
        }
    }

    pub fn from_name(name: &str) -> Option<Kind> {
        Kind::ALL.into_iter().find(|kind| kind.name() == name)
    }

    /// `msime_engine_spool_record` 的种类号；`SpoolDropped` 只由 spool 自己写，没有号。
    pub fn code(self) -> Option<u32> {
        match self {
            Kind::TypingSelections => Some(1),
            Kind::TypingEfficiency => Some(2),
            Kind::TelemetryActive => Some(3),
            Kind::TelemetryCrash => Some(4),
            Kind::SpoolDropped => None,
        }
    }

    pub fn from_code(code: u32) -> Option<Kind> {
        Kind::ALL.into_iter().find(|kind| kind.code() == Some(code))
    }

    /// 遥测种类：只在有遥测同意时写，行带同意代次。
    pub fn is_telemetry(self) -> bool {
        matches!(self, Kind::TelemetryActive | Kind::TelemetryCrash)
    }
}

/// 打开 spool 的参数（`msime_engine_spool_open` 的 `{dir, preferences_dir}`）。
#[derive(Clone, Debug, PartialEq, Eq)]
pub struct SpoolConfig {
    /// spool 目录；段在它下面的 `v1/` 里。必须是绝对路径。
    pub directory: PathBuf,
    /// 读遥测同意的偏好目录（里面的 `preferences.json`）。没有时一行遥测都不写。
    pub preferences_directory: Option<PathBuf>,
    /// `ready/` 里的段合计的上限，小于 [`MIN_SPOOL_BYTES`] 时按它算。
    pub max_bytes: u64,
}

impl SpoolConfig {
    /// 缺省上限 [`MAX_SPOOL_BYTES`] 的配置。
    pub fn new(directory: impl Into<PathBuf>, preferences_directory: Option<PathBuf>) -> Self {
        Self {
            directory: directory.into(),
            preferences_directory,
            max_bytes: MAX_SPOOL_BYTES,
        }
    }
}

/// [`Spool::record`] 没有收下记录的原因。
#[derive(Debug, thiserror::Error, PartialEq, Eq)]
pub enum RecordError {
    /// 种类号不认识，或是只由 spool 自己写的 `spool_dropped`。
    #[error("unknown or reserved spool kind")]
    Kind,
    /// 内容不符合这个种类的格式（见 `shared/contracts/event-spool/v1/schema.json`），或一行超过 [`MAX_LINE_BYTES`]。
    #[error("invalid spool payload: {0}")]
    Payload(String),
    /// 队列满了，这条丢掉，计进下一行 `spool_dropped`。
    #[error("the spool queue is full")]
    QueueFull,
    /// 写线程已经不在（开不了线程，或它 panic 了）。
    #[error("the spool writer is not running")]
    Closed,
    /// 进程还没有经 [`open`] 打开 spool。
    #[error("the process has no open spool")]
    NotOpen,
}

/// 上屏效率的一条，文字只在内存里，写线程查完读音就丢掉。
#[derive(Clone, Debug, PartialEq, Eq)]
pub struct EfficiencyCommit {
    /// 上屏的文字，查全拼读音用，不写进 spool。
    pub text: String,
    /// 候选输入码里的字母和数字个数。
    pub typed_keys: u64,
    /// 来自整句。
    pub sentence: bool,
    /// 没有组合串、直接从联想候选上屏。
    pub prediction: bool,
}

/// 交给写线程的东西。
enum Message {
    /// 已经序列化好的一行（不带换行），遥测行的 `consent_epoch` 在写段时由写线程填上。
    Line(writer::Pending),
    /// 一批上屏效率：写线程查读音、算 `spelled_keys`，写成一行不带文字的 `typing_efficiency`。
    Efficiency {
        ts: u64,
        options: Box<EngineOptions>,
        commits: Vec<EfficiencyCommit>,
    },
    /// 把攒着的都写成段，写完（或失败）时回话。
    Flush(mpsc::SyncSender<io::Result<()>>),
}

/// 与写线程共享的计数。
#[derive(Default)]
struct Counters {
    /// 因队列满丢掉的记录，写进下一行 `spool_dropped` 后清零。
    queue_full: AtomicU64,
}

struct Inner {
    config: SpoolConfig,
    sender: mpsc::SyncSender<Message>,
    counters: Arc<Counters>,
}

/// 一个打开的 spool：写线程的句柄，可以克隆，最后一个克隆放手时写线程把队列写完再退出。
#[derive(Clone)]
pub struct Spool {
    inner: Arc<Inner>,
}

impl std::fmt::Debug for Spool {
    fn fmt(&self, formatter: &mut std::fmt::Formatter<'_>) -> std::fmt::Result {
        formatter
            .debug_struct("Spool")
            .field("config", &self.inner.config)
            .finish_non_exhaustive()
    }
}

impl Spool {
    /// 建出 `<dir>/v1/tmp` 和 `<dir>/v1/ready`（权限只给本用户），清掉 `tmp/` 里别的进程崩溃时留下的旧临时文件，开写线程。路径上任何一级是符号链接（受信任的系统别名除外）都拒绝。
    pub fn open(config: SpoolConfig) -> io::Result<Spool> {
        Self::open_with(config, writer::Gate::default())
    }

    fn open_with(mut config: SpoolConfig, gate: writer::Gate) -> io::Result<Spool> {
        if !config.directory.is_absolute() {
            return Err(io::Error::new(
                io::ErrorKind::InvalidInput,
                "the spool directory must be absolute",
            ));
        }
        config.max_bytes = config.max_bytes.max(MIN_SPOOL_BYTES);
        let directories = writer::Directories::prepare(&config.directory)?;
        let counters = Arc::new(Counters::default());
        let (sender, receiver) = mpsc::sync_channel(QUEUE_CAPACITY);
        let state = writer::Writer::new(config.clone(), directories, Arc::clone(&counters));
        std::thread::Builder::new()
            .name("msime-event-spool".into())
            .spawn(move || state.run(receiver, gate))?;
        Ok(Spool {
            inner: Arc::new(Inner {
                config,
                sender,
                counters,
            }),
        })
    }

    pub fn config(&self) -> &SpoolConfig {
        &self.inner.config
    }

    /// 记下一条：`payload` 照 `kind` 的格式校验后排进队列，不碰磁盘、不等写线程。队列满时丢掉并计数（[`RecordError::QueueFull`]），计数写进下一段的 `spool_dropped`。
    pub fn record(&self, kind: Kind, payload: serde_json::Value) -> Result<(), RecordError> {
        if kind.code().is_none() {
            return Err(RecordError::Kind);
        }
        line::validate_payload(kind, &payload).map_err(|error| RecordError::Payload(error.0))?;
        let pending = writer::Pending::new(kind, now_ms(), payload)
            .map_err(|error| RecordError::Payload(error.0))?;
        self.send(Message::Line(pending))
    }

    /// 同 [`Self::record`]，种类按 `msime_engine_spool_record` 的号给。
    pub fn record_code(&self, code: u32, payload: serde_json::Value) -> Result<(), RecordError> {
        self.record(Kind::from_code(code).ok_or(RecordError::Kind)?, payload)
    }

    /// 记下一批上屏效率。读音在写线程上用 `options` 查，写出的行不带文字；批次超过 [`MAX_EFFICIENCY_COMMITS`] 的部分不计。
    pub fn record_efficiency(
        &self,
        options: &EngineOptions,
        mut commits: Vec<EfficiencyCommit>,
    ) -> Result<(), RecordError> {
        if commits.is_empty() {
            return Ok(());
        }
        commits.truncate(MAX_EFFICIENCY_COMMITS);
        self.send(Message::Efficiency {
            ts: now_ms(),
            options: Box::new(options.clone()),
            commits,
        })
    }

    fn send(&self, message: Message) -> Result<(), RecordError> {
        match self.inner.sender.try_send(message) {
            Ok(()) => Ok(()),
            Err(mpsc::TrySendError::Full(_)) => {
                self.inner
                    .counters
                    .queue_full
                    .fetch_add(1, Ordering::Relaxed);
                Err(RecordError::QueueFull)
            }
            Err(mpsc::TrySendError::Disconnected(_)) => Err(RecordError::Closed),
        }
    }

    /// 等写线程把此刻之前收下的记录都写成段（fsync 并改名进 `ready/`）。队列满时等它腾出位置；最多等 [`FLUSH_TIMEOUT`]。
    pub fn flush(&self) -> io::Result<()> {
        let (acknowledge, done) = mpsc::sync_channel(1);
        self.inner
            .sender
            .send(Message::Flush(acknowledge))
            .map_err(|_| closed())?;
        match done.recv_timeout(FLUSH_TIMEOUT) {
            Ok(result) => result,
            Err(mpsc::RecvTimeoutError::Timeout) => Err(io::Error::new(
                io::ErrorKind::TimedOut,
                "the spool writer did not finish in time",
            )),
            Err(mpsc::RecvTimeoutError::Disconnected) => Err(closed()),
        }
    }

    /// `ready/` 目录，收取方从这里读段。
    pub fn ready_directory(&self) -> PathBuf {
        ready_directory(&self.inner.config.directory)
    }
}

fn closed() -> io::Error {
    io::Error::new(io::ErrorKind::BrokenPipe, "the spool writer is not running")
}

/// `directory` 这个 spool 目录里写完的段所在的目录。
pub fn ready_directory(directory: &Path) -> PathBuf {
    directory.join(VERSION_DIRECTORY).join(READY_DIRECTORY)
}

/// 现在的 Unix 毫秒；时钟在 1970 年之前时为 0。
fn now_ms() -> u64 {
    std::time::SystemTime::now()
        .duration_since(std::time::UNIX_EPOCH)
        .map_or(0, |since| {
            u64::try_from(since.as_millis()).unwrap_or(u64::MAX)
        })
}

/// 进程里打开的那个 spool。
static PROCESS: Mutex<Option<Spool>> = Mutex::new(None);

fn process_slot() -> std::sync::MutexGuard<'static, Option<Spool>> {
    PROCESS
        .lock()
        .unwrap_or_else(std::sync::PoisonError::into_inner)
}

/// 打开进程唯一的 spool（`msime_engine_spool_open`）。已经按同一份配置打开时不变；配置不同时先把旧的写完，再换成新的。
pub fn open(config: SpoolConfig) -> io::Result<Spool> {
    let previous = process_slot().clone();
    if let Some(previous) = previous {
        if *previous.config() == config {
            return Ok(previous);
        }
        // Best effort: whatever the old writer could not write before the switch is lost either way.
        let _ = previous.flush();
    }
    let spool = Spool::open(config)?;
    *process_slot() = Some(spool.clone());
    Ok(spool)
}

/// 进程里打开的 spool；还没打开时为 `None`。
pub fn process() -> Option<Spool> {
    process_slot().clone()
}

/// 经进程的 spool 记下一条（`msime_engine_spool_record`），见 [`Spool::record_code`]。
pub fn record(code: u32, payload: serde_json::Value) -> Result<(), RecordError> {
    process()
        .ok_or(RecordError::NotOpen)?
        .record_code(code, payload)
}

/// 等进程的 spool 写完（`msime_engine_spool_flush`，以及 `flush_all`）；没打开时什么都不做。
pub fn flush() -> io::Result<()> {
    match process() {
        Some(spool) => spool.flush(),
        None => Ok(()),
    }
}
