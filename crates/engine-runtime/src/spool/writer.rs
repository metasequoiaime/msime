//! spool 的写线程：攒行、写段、守总量上限、写遥测行之前读同意。

use super::consent::{self, Consent};
use super::line::{
    DroppedPayload, EfficiencyLine, EfficiencyPayload, Line, LineError, SegmentName,
};
use super::{
    Counters, EfficiencyCommit, Kind, Message, SpoolConfig, FLUSH_DELAY, MAX_LINE_BYTES,
    READY_DIRECTORY, SEGMENT_BYTES, TMP_DIRECTORY, VERSION_DIRECTORY,
};
use crate::session::statistics::spelling_keys;
use std::fs::{self, File, OpenOptions};
use std::io::{self, Write};
use std::path::{Path, PathBuf};
use std::sync::atomic::{AtomicU64, Ordering};
use std::sync::{mpsc, Arc};
use std::time::{Duration, Instant, SystemTime};

/// `tmp/` 里比这更旧的临时文件是写它的进程崩溃时留下的，打开 spool 时删掉。
const STALE_TEMPORARY: Duration = Duration::from_secs(60 * 60);
/// 给 `spool_dropped` 一行留的字节数（三个 u64 加信封，实际不到 160 字节）。
const DROPPED_LINE_RESERVE: u64 = 256;
/// 一行 `typing_efficiency` 最多带这么多条上屏，保证一行不超过 [`MAX_LINE_BYTES`]：每条最长约 110 字节。
const EFFICIENCY_COMMITS_PER_LINE: usize = 128;

/// 进程里所有 spool 共用的段序号，同一毫秒里同一进程写的两段名字也不同。
static NEXT_SEQUENCE: AtomicU64 = AtomicU64::new(0);

/// 测试用的闸：写线程在开始处理消息之前等它放开，好让测试把队列填满。产品构建里它永远是空的。
#[derive(Default)]
pub(super) struct Gate(pub(super) Option<mpsc::Receiver<()>>);

/// 一行还没写出的记录：序列化好的信封（遥测行的 `consent_epoch` 留到写段时填）。
pub(super) struct Pending {
    kind: Kind,
    ts: u64,
    payload: serde_json::Value,
    /// 不带 `consent_epoch` 时的字节数（不含换行）。
    bytes: usize,
}

impl Pending {
    pub(super) fn new(kind: Kind, ts: u64, payload: serde_json::Value) -> Result<Self, LineError> {
        let mut pending = Pending {
            kind,
            ts,
            payload,
            bytes: 0,
        };
        // A telemetry line grows by the epoch member, which `encode` accounts for when it is written; measure with a placeholder of the same length here so a line that fits now still fits then.
        let epoch = kind
            .is_telemetry()
            .then(|| "00000000-0000-4000-8000-000000000000".to_owned());
        pending.bytes = pending.encode(epoch)?.len();
        Ok(pending)
    }

    fn encode(&self, consent_epoch: Option<String>) -> Result<String, LineError> {
        let line = Line {
            kind: self.kind.name().to_owned(),
            ts: self.ts,
            consent_epoch,
            payload: self.payload.clone(),
        };
        let text = serde_json::to_string(&line).map_err(|error| LineError(error.to_string()))?;
        if text.len() >= MAX_LINE_BYTES {
            return Err(LineError(format!(
                "a line holds less than {MAX_LINE_BYTES} bytes"
            )));
        }
        Ok(text)
    }
}

/// spool 目录下的两个子目录。
pub(super) struct Directories {
    tmp: PathBuf,
    ready: PathBuf,
}

impl Directories {
    /// 建出（或核对）`<dir>/v1/tmp` 和 `<dir>/v1/ready`，清掉旧的临时文件。
    pub(super) fn prepare(directory: &Path) -> io::Result<Self> {
        let version = directory.join(VERSION_DIRECTORY);
        let directories = Directories {
            tmp: version.join(TMP_DIRECTORY),
            ready: version.join(READY_DIRECTORY),
        };
        for path in [&directories.tmp, &directories.ready] {
            msime_path_trust::reject_symlinked_components(path)?;
            create_private_directory(path)?;
        }
        directories.remove_stale_temporaries();
        Ok(directories)
    }

    /// Best effort: a temporary file another live process is writing right now is younger than the threshold.
    fn remove_stale_temporaries(&self) {
        let Ok(entries) = fs::read_dir(&self.tmp) else {
            return;
        };
        let now = SystemTime::now();
        for entry in entries.flatten() {
            let stale = entry
                .metadata()
                .and_then(|metadata| metadata.modified())
                .ok()
                .and_then(|modified| now.duration_since(modified).ok())
                .is_some_and(|age| age >= STALE_TEMPORARY);
            if stale {
                let _ = fs::remove_file(entry.path());
            }
        }
    }
}

#[cfg(unix)]
fn create_private_directory(path: &Path) -> io::Result<()> {
    use std::os::unix::fs::DirBuilderExt;
    fs::DirBuilder::new()
        .recursive(true)
        .mode(0o700)
        .create(path)?;
    if !fs::symlink_metadata(path)?.is_dir() {
        return Err(io::Error::new(
            io::ErrorKind::InvalidInput,
            "a spool directory is not a real directory",
        ));
    }
    Ok(())
}

#[cfg(not(unix))]
fn create_private_directory(path: &Path) -> io::Result<()> {
    fs::create_dir_all(path)?;
    if !fs::symlink_metadata(path)?.is_dir() {
        return Err(io::Error::new(
            io::ErrorKind::InvalidInput,
            "a spool directory is not a real directory",
        ));
    }
    Ok(())
}

/// 新建一个只给本用户读写的临时段文件；已经存在就失败，不跟随符号链接。
fn create_segment_file(path: &Path) -> io::Result<File> {
    let mut options = OpenOptions::new();
    options.write(true).create_new(true);
    #[cfg(unix)]
    {
        use std::os::unix::fs::OpenOptionsExt;
        options
            .mode(0o600)
            .custom_flags(libc::O_NOFOLLOW | libc::O_CLOEXEC);
    }
    options.open(path)
}

/// 改名之后把目录项也落盘；不支持的平台和文件系统上什么都不做。
#[cfg(unix)]
fn sync_directory(path: &Path) {
    if let Ok(directory) = File::open(path) {
        let _ = directory.sync_all();
    }
}

#[cfg(not(unix))]
fn sync_directory(_: &Path) {}

/// 写线程的状态。
pub(super) struct Writer {
    config: SpoolConfig,
    directories: Directories,
    counters: Arc<Counters>,
    /// 还没写出的行，按收下的顺序。
    pending: Vec<Pending>,
    /// `pending` 的字节数（含换行）。
    pending_bytes: usize,
    /// `pending` 里第一行收下的时刻，[`FLUSH_DELAY`] 从这里算。
    since: Option<Instant>,
    /// 为守住上限删掉、还没写进 `spool_dropped` 的段和字节。
    deleted: DroppedPayload,
    /// 上一段名字里的毫秒：时钟往回拨时沿用它，同一进程写的段名字按写出的顺序排。
    last_ms: u64,
}

impl Writer {
    pub(super) fn new(
        config: SpoolConfig,
        directories: Directories,
        counters: Arc<Counters>,
    ) -> Self {
        Writer {
            config,
            directories,
            counters,
            pending: Vec::new(),
            pending_bytes: 0,
            since: None,
            deleted: DroppedPayload::default(),
            last_ms: 0,
        }
    }

    /// 一段攒到这么多字节就写出：[`SEGMENT_BYTES`]，上限小时取它的四分之一。
    fn segment_bytes(&self) -> usize {
        let quarter = usize::try_from(self.config.max_bytes / 4).unwrap_or(usize::MAX);
        SEGMENT_BYTES.min(quarter)
    }

    pub(super) fn run(mut self, receiver: mpsc::Receiver<Message>, gate: Gate) {
        if let Some(gate) = gate.0 {
            let _ = gate.recv();
        }
        loop {
            let message = match self.since {
                None => match receiver.recv() {
                    Ok(message) => message,
                    Err(mpsc::RecvError) => break,
                },
                Some(since) => {
                    let wait = FLUSH_DELAY.saturating_sub(since.elapsed());
                    match receiver.recv_timeout(wait) {
                        Ok(message) => message,
                        Err(mpsc::RecvTimeoutError::Timeout) => {
                            let _ = self.write_pending();
                            continue;
                        }
                        Err(mpsc::RecvTimeoutError::Disconnected) => break,
                    }
                }
            };
            match message {
                Message::Line(pending) => self.push(pending),
                Message::Efficiency {
                    ts,
                    options,
                    commits,
                } => self.push_efficiency(ts, &options, commits),
                Message::Flush(acknowledge) => {
                    let _ = acknowledge.send(self.write_pending());
                }
            }
        }
        // Every handle is gone: write what was queued before going.
        let _ = self.write_pending();
    }

    fn push(&mut self, pending: Pending) {
        self.pending_bytes += pending.bytes + 1;
        self.pending.push(pending);
        self.since.get_or_insert_with(Instant::now);
        if self.pending_bytes >= self.segment_bytes() {
            let _ = self.write_pending();
        }
    }

    /// 查读音、算出 `spelled_keys`（查不到时按打了多少算，host-api `record_efficiency` 的规则），写成不带文字的行。
    fn push_efficiency(
        &mut self,
        ts: u64,
        options: &msime_engine::host::EngineOptions,
        commits: Vec<EfficiencyCommit>,
    ) {
        let lines: Vec<EfficiencyLine> = commits
            .into_iter()
            .map(|commit| EfficiencyLine {
                typed_keys: commit.typed_keys,
                spelled_keys: spelling_keys(options, &commit.text).unwrap_or(commit.typed_keys),
                sentence: commit.sentence,
                prediction: commit.prediction,
            })
            .collect();
        for chunk in lines.chunks(EFFICIENCY_COMMITS_PER_LINE) {
            let payload = EfficiencyPayload {
                commits: chunk.to_vec(),
            };
            let payload = serde_json::to_value(payload).expect("an efficiency payload serializes");
            if let Ok(pending) = Pending::new(Kind::TypingEfficiency, ts, payload) {
                self.push(pending);
            }
        }
    }

    /// 把攒着的行写成一段：遥测行先过同意，再加上 `spool_dropped`，删掉超量的最旧的段，写临时文件、fsync、改名进 `ready/`。没有要写的就不写。
    fn write_pending(&mut self) -> io::Result<()> {
        let pending = std::mem::take(&mut self.pending);
        self.pending_bytes = 0;
        self.since = None;
        let consent = if pending.iter().any(|line| line.kind.is_telemetry()) {
            self.config
                .preferences_directory
                .as_deref()
                .and_then(consent::current)
        } else {
            None
        };
        let mut body = String::new();
        for line in &pending {
            let epoch = match (line.kind.is_telemetry(), &consent) {
                (false, _) => None,
                // A record from before the consent began is not covered by it: client-core never back-dates consent to diagnostics recorded earlier.
                (
                    true,
                    Some(Consent {
                        epoch,
                        since_unix_ms,
                    }),
                ) if line.ts >= *since_unix_ms => Some(epoch.clone()),
                (true, _) => continue,
            };
            if let Ok(text) = line.encode(epoch) {
                body.push_str(&text);
                body.push('\n');
            }
        }
        let queue_full = self.counters.queue_full.load(Ordering::Relaxed);
        if body.is_empty() && queue_full == 0 && self.deleted.is_empty() {
            return Ok(());
        }
        self.enforce_cap(body.len() as u64 + DROPPED_LINE_RESERVE);
        // Taken only now, so drops counted while the oldest segments were being deleted are reported in this segment too.
        let queue_full = self.counters.queue_full.swap(0, Ordering::Relaxed);
        let dropped = DroppedPayload {
            records: queue_full,
            ..std::mem::take(&mut self.deleted)
        };
        if !dropped.is_empty() {
            let payload = serde_json::to_value(&dropped).expect("a dropped payload serializes");
            let line = Pending::new(Kind::SpoolDropped, super::now_ms(), payload)
                .and_then(|line| line.encode(None))
                .expect("a dropped line fits in a line");
            body.insert(0, '\n');
            body.insert_str(0, &line);
        }
        let result = self.write_segment(body.as_bytes());
        if result.is_err() {
            // The segment is lost; report what it reported again with the next one rather than lose the count as well.
            self.counters
                .queue_full
                .fetch_add(dropped.records, Ordering::Relaxed);
            self.deleted.segments += dropped.segments;
            self.deleted.bytes += dropped.bytes;
        }
        result
    }

    /// 删最旧的段，直到 `ready/` 里的合计加上将要写的 `incoming` 字节不超过上限。别的进程或收取方同时删掉的段不算错。
    fn enforce_cap(&mut self, incoming: u64) {
        let Ok(segments) = super::line::ready_segments(&self.directories.ready) else {
            return;
        };
        let mut sizes: Vec<(PathBuf, u64)> = segments
            .into_iter()
            .filter_map(|(_, path)| {
                let size = fs::symlink_metadata(&path).ok()?.len();
                Some((path, size))
            })
            .collect();
        let mut total: u64 = sizes.iter().map(|(_, size)| size).sum::<u64>() + incoming;
        sizes.reverse();
        while total > self.config.max_bytes {
            let Some((path, size)) = sizes.pop() else {
                break;
            };
            match fs::remove_file(&path) {
                Ok(()) => {
                    self.deleted.segments += 1;
                    self.deleted.bytes += size;
                }
                Err(error) if error.kind() == io::ErrorKind::NotFound => {}
                // Windows refuses while a consumer has it open; count it as still there and try the next one.
                Err(_) => continue,
            }
            total = total.saturating_sub(size);
        }
    }

    fn next_name(&mut self) -> SegmentName {
        let unix_ms = super::now_ms().max(self.last_ms);
        self.last_ms = unix_ms;
        SegmentName {
            unix_ms,
            pid: std::process::id(),
            seq: NEXT_SEQUENCE.fetch_add(1, Ordering::Relaxed),
        }
    }

    fn write_segment(&mut self, bytes: &[u8]) -> io::Result<()> {
        let name = self.next_name().to_string();
        let temporary = self.directories.tmp.join(format!("{name}.tmp"));
        let written = create_segment_file(&temporary).and_then(|mut file| {
            file.write_all(bytes)?;
            file.sync_all()
        });
        let renamed =
            written.and_then(|()| fs::rename(&temporary, self.directories.ready.join(&name)));
        if let Err(error) = renamed {
            let _ = fs::remove_file(&temporary);
            return Err(error);
        }
        sync_directory(&self.directories.ready);
        Ok(())
    }
}
