//! 行和段的格式：写的一方（[`super::Spool`]）在收下记录时校验内容，收取方（Go，以及 client-services 的 spool_replay 测试）用 [`parse_line`] 读回同一份格式。格式的权威写法是 `shared/contracts/event-spool/v1/schema.json`，`cases.json` 的每一条在本 crate 的测试里核对。

use super::{Kind, MAX_EFFICIENCY_COMMITS, MAX_LINE_BYTES, RANKS, SEGMENT_EXTENSION};
use serde::{Deserialize, Serialize};
use serde_json::Value;
use std::io;
use std::path::{Path, PathBuf};

/// 一行不合格式的原因。
#[derive(Debug, Clone, PartialEq, Eq, thiserror::Error)]
#[error("{0}")]
pub struct LineError(pub String);

fn invalid(message: impl Into<String>) -> LineError {
    LineError(message.into())
}

/// 段里的一行。
#[derive(Clone, Debug, PartialEq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct Line {
    /// 种类名，见 [`Kind::name`]。
    pub kind: String,
    /// 记下这条时的 Unix 毫秒（记录方的时钟）。
    pub ts: u64,
    /// 遥测行写下时的同意代次（小写连字符写法的 UUID v4）；其余种类没有这个成员。
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub consent_epoch: Option<String>,
    pub payload: Value,
}

/// `typing_selections`：一批计入打字的选词上屏，`ranks[i]` 是从第 `i + 1` 个候选选的次数，最后一档 `ranks[RANKS]` 是第 `RANKS` 个以后的。与 host-api `flush_selections` 交给 `TypingStatisticsStore::queue_selections` 的批次一一对应：第 `i` 档非零就是 `(i + 1, ranks[i])` 一对。
#[derive(Clone, Debug, Default, PartialEq, Eq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct SelectionsPayload {
    pub ranks: [u64; RANKS + 1],
}

impl SelectionsPayload {
    /// 照 `queue_selections` 的写法：`(从 1 数的位置, 次数)`，只列非零的档。
    pub fn batch(&self) -> Vec<(usize, u64)> {
        self.ranks
            .iter()
            .enumerate()
            .filter(|(_, count)| **count > 0)
            .map(|(slot, count)| (slot + 1, *count))
            .collect()
    }
}

/// `typing_efficiency` 的一条上屏，字段与 client-services `CommitEfficiency::count_commit` 的参数相同。没有上屏的文字。
#[derive(Clone, Debug, PartialEq, Eq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct EfficiencyLine {
    pub typed_keys: u64,
    /// 用全拼打出这段文字要按的键数；查不到读音时等于 `typed_keys`（host-api `record_efficiency` 的规则）。
    pub spelled_keys: u64,
    pub sentence: bool,
    pub prediction: bool,
}

/// `typing_efficiency`：一批上屏效率，收取方逐条 `count_commit` 成一份 `CommitEfficiency` 再 `record_efficiency`。
#[derive(Clone, Debug, PartialEq, Eq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct EfficiencyPayload {
    pub commits: Vec<EfficiencyLine>,
}

/// `telemetry_active`：宿主今天活跃过，收取方按行的 `ts` 排一次 `active`（client-services `TelemetryStore::record_active`）。
#[derive(Clone, Debug, PartialEq, Eq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct ActivePayload {
    /// 服务端的规范平台名（client-services `telemetry::PLATFORMS`）。
    pub platform: String,
    pub version: String,
}

/// `telemetry_crash`：宿主自己捕获的一次崩溃（不属于遥测会话），收取方先照 client-services 的 `clean_message`、`clean_stack` 去掉路径，再排成 `crash`。
#[derive(Clone, Debug, PartialEq, Eq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct CrashPayload {
    pub platform: String,
    pub version: String,
    /// 出事的组件，例如 `input`、`tip`。
    pub component: String,
    pub message: String,
    pub stack: String,
}

/// `spool_dropped`：写这一段之前丢掉的东西。
#[derive(Clone, Debug, Default, PartialEq, Eq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct DroppedPayload {
    /// 因队列满没有收下的记录。
    pub records: u64,
    /// 为守住总量上限删掉的最旧的段。
    pub segments: u64,
    /// 删掉的那些段的字节数。
    pub bytes: u64,
}

impl DroppedPayload {
    pub fn is_empty(&self) -> bool {
        *self == Self::default()
    }
}

/// 服务端的规范平台名，与 client-services `telemetry::PLATFORMS` 相同。
pub const PLATFORMS: [&str; 6] = ["windows", "macos", "linux", "android", "ios", "harmony"];
/// 崩溃消息的上限（Unicode 标量个数），与 client-services `MAX_MESSAGE_CHARS` 相同。
pub const MAX_MESSAGE_CHARS: usize = 1000;
/// 崩溃调用栈的 UTF-8 字节上限，与 client-services `MAX_STACK_BYTES` 相同。
pub const MAX_STACK_BYTES: usize = 12 * 1024;

/// 单行文本：1 到 `maximum` 个字符，没有控制字符，首尾不是空白。
fn single_line(field: &str, value: &str, maximum: usize) -> Result<(), LineError> {
    let count = value.chars().count();
    if count == 0 || count > maximum || value.chars().any(char::is_control) || value.trim() != value
    {
        return Err(invalid(format!("`{field}` is not a short single line")));
    }
    Ok(())
}

fn platform(value: &str) -> Result<(), LineError> {
    if PLATFORMS.contains(&value) {
        Ok(())
    } else {
        Err(invalid("`platform` is not a canonical platform id"))
    }
}

/// 组件名：1 到 32 个 `[a-z0-9_-]`，以字母或数字开头。
fn component(value: &str) -> Result<(), LineError> {
    let bytes = value.as_bytes();
    let valid = (1..=32).contains(&bytes.len())
        && (bytes[0].is_ascii_lowercase() || bytes[0].is_ascii_digit())
        && bytes.iter().all(|byte| {
            byte.is_ascii_lowercase() || byte.is_ascii_digit() || *byte == b'_' || *byte == b'-'
        });
    if valid {
        Ok(())
    } else {
        Err(invalid("`component` is not 1-32 characters of [a-z0-9_-]"))
    }
}

fn decode<T: for<'de> Deserialize<'de>>(payload: &Value) -> Result<T, LineError> {
    T::deserialize(payload).map_err(|error| invalid(error.to_string()))
}

/// 照 `kind` 的格式校验 `payload`。
pub(crate) fn validate_payload(kind: Kind, payload: &Value) -> Result<(), LineError> {
    match kind {
        Kind::TypingSelections => {
            let selections: SelectionsPayload = decode(payload)?;
            if selections.ranks.iter().all(|count| *count == 0) {
                return Err(invalid("`ranks` counts nothing"));
            }
        }
        Kind::TypingEfficiency => {
            let efficiency: EfficiencyPayload = decode(payload)?;
            if efficiency.commits.is_empty() || efficiency.commits.len() > MAX_EFFICIENCY_COMMITS {
                return Err(invalid(format!(
                    "`commits` holds 1 to {MAX_EFFICIENCY_COMMITS} commits"
                )));
            }
        }
        Kind::TelemetryActive => {
            let active: ActivePayload = decode(payload)?;
            platform(&active.platform)?;
            single_line("version", &active.version, 64)?;
        }
        Kind::TelemetryCrash => {
            let crash: CrashPayload = decode(payload)?;
            platform(&crash.platform)?;
            single_line("version", &crash.version, 64)?;
            component(&crash.component)?;
            let message = crash.message.chars().count();
            if crash.message.trim().is_empty() || message > MAX_MESSAGE_CHARS {
                return Err(invalid(format!(
                    "`message` holds 1 to {MAX_MESSAGE_CHARS} characters"
                )));
            }
            if crash.stack.len() > MAX_STACK_BYTES {
                return Err(invalid(format!(
                    "`stack` holds at most {MAX_STACK_BYTES} bytes"
                )));
            }
        }
        Kind::SpoolDropped => {
            let dropped: DroppedPayload = decode(payload)?;
            if dropped.is_empty() {
                return Err(invalid("`spool_dropped` drops nothing"));
            }
        }
    }
    Ok(())
}

/// 小写连字符写法的 UUID v4（变体 RFC 4122），即 `consent_epoch` 的写法。
fn is_consent_epoch(value: &str) -> bool {
    let bytes = value.as_bytes();
    bytes.len() == 36
        && bytes.iter().enumerate().all(|(index, byte)| match index {
            8 | 13 | 18 | 23 => *byte == b'-',
            _ => byte.is_ascii_digit() || (b'a'..=b'f').contains(byte),
        })
        && bytes[14] == b'4'
        && matches!(bytes[19], b'8' | b'9' | b'a' | b'b')
}

/// 读一行（不带换行）：信封恰好是 `kind`、`ts`、`payload`，遥测行另有且必须有 `consent_epoch`；`kind` 认识；`payload` 符合这个种类的格式；整行不超过 [`MAX_LINE_BYTES`]（含换行）。
pub fn parse_line(text: &str) -> Result<(Kind, Line), LineError> {
    if text.len() >= MAX_LINE_BYTES {
        return Err(invalid(format!(
            "a line holds less than {MAX_LINE_BYTES} bytes"
        )));
    }
    let line: Line = serde_json::from_str(text).map_err(|error| invalid(error.to_string()))?;
    let kind = Kind::from_name(&line.kind).ok_or_else(|| invalid("unknown `kind`"))?;
    match (&line.consent_epoch, kind.is_telemetry()) {
        (Some(epoch), true) if is_consent_epoch(epoch) => {}
        (Some(_), true) => return Err(invalid("`consent_epoch` is not a lowercase UUID v4")),
        (None, true) => return Err(invalid("a telemetry line carries `consent_epoch`")),
        (Some(_), false) => return Err(invalid("only telemetry lines carry `consent_epoch`")),
        (None, false) => {}
    }
    validate_payload(kind, &line.payload)?;
    Ok((kind, line))
}

/// 段文件名的三部分：写下时的 Unix 毫秒、写它的进程号、进程里的序号。收取方按这三项从小到大处理，删超量的段时从最小的删起。
#[derive(Clone, Copy, Debug, PartialEq, Eq, PartialOrd, Ord, Hash)]
pub struct SegmentName {
    pub unix_ms: u64,
    pub pid: u32,
    pub seq: u64,
}

impl std::fmt::Display for SegmentName {
    fn fmt(&self, formatter: &mut std::fmt::Formatter<'_>) -> std::fmt::Result {
        write!(
            formatter,
            "{}-{}-{}.{SEGMENT_EXTENSION}",
            self.unix_ms, self.pid, self.seq
        )
    }
}

/// 读 `<unix_ms>-<pid>-<seq>.jsonl`：三段十进制数字，没有前导零（单个 `0` 除外），不认的名字（别的文件、临时文件）为 `None`。
pub fn parse_segment_name(name: &str) -> Option<SegmentName> {
    let stem = name.strip_suffix(SEGMENT_EXTENSION)?.strip_suffix('.')?;
    let mut parts = stem.split('-');
    let number = |part: Option<&str>| -> Option<u64> {
        let part = part?;
        let canonical = !part.is_empty()
            && part.bytes().all(|byte| byte.is_ascii_digit())
            && (part == "0" || !part.starts_with('0'));
        canonical.then(|| part.parse().ok()).flatten()
    };
    let unix_ms = number(parts.next())?;
    let pid = u32::try_from(number(parts.next())?).ok()?;
    let seq = number(parts.next())?;
    if parts.next().is_some() {
        return None;
    }
    Some(SegmentName { unix_ms, pid, seq })
}

/// `ready` 目录里写完的段，按 [`SegmentName`] 从旧到新；目录不在时为空。名字不认识的文件不列出。
pub fn ready_segments(ready: &Path) -> io::Result<Vec<(SegmentName, PathBuf)>> {
    let entries = match std::fs::read_dir(ready) {
        Ok(entries) => entries,
        Err(error) if error.kind() == io::ErrorKind::NotFound => return Ok(Vec::new()),
        Err(error) => return Err(error),
    };
    let mut segments = Vec::new();
    for entry in entries {
        let entry = entry?;
        let Some(name) = entry.file_name().to_str().and_then(parse_segment_name) else {
            continue;
        };
        segments.push((name, entry.path()));
    }
    segments.sort();
    Ok(segments)
}

/// 读一段：不跟随符号链接、只认普通文件，最多读 `maximum` 字节；每一行照 [`parse_line`] 读，不合格式的行作为错误交回，不影响其余的行。
pub fn read_segment(path: &Path, maximum: u64) -> io::Result<Vec<Result<(Kind, Line), LineError>>> {
    let file = crate::support::bounded_file::open_private(path)?;
    let bytes = crate::support::bounded_file::read(file, maximum)?;
    let text = String::from_utf8(bytes)
        .map_err(|_| io::Error::new(io::ErrorKind::InvalidData, "a segment is not UTF-8"))?;
    Ok(text.split_terminator('\n').map(parse_line).collect())
}
