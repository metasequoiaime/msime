//! 遥测同意的代次。打字子集把 `usage_reporting_consent` 当作不透明的 JSON 值（`shared/contracts/preferences/README.md`），只有 spool 解释它：解释的规则与 client-core `preferences::reporting_consent` 的反序列化和 `valid` 相同，读不出或不合法的同意按没有同意处理。

use crate::prefs::reader;
use serde_json::Value;
use std::path::Path;

/// 一份合法的持续同意：代次（UUID v4，小写连字符写法，与 client-services `with_consent_epoch` 比较的 `Uuid::to_string` 相同）和开始的 Unix 毫秒。
#[derive(Clone, Debug, PartialEq, Eq)]
pub(crate) struct Consent {
    pub epoch: String,
    pub since_unix_ms: u64,
}

/// `since_unix_ms` 的合法范围，与 client-core `UsageReportingConsent::valid` 相同（到 9999 年末）。
const SINCE_RANGE: std::ops::RangeInclusive<u64> = 1..=253_402_300_799_999;

/// `preferences_directory` 里此刻的遥测同意：`usage_reporting` 开着并且 `usage_reporting_consent` 合法时为它的代次，否则（关着、还没有同意、记录不合法、偏好读不出）为 `None`。不建同意：client-core 在开着却还没有代次时会从此刻建一份，spool 不写偏好，等宿主或 Go 建了再说。
pub(crate) fn current(preferences_directory: &Path) -> Option<Consent> {
    let read = reader::read(preferences_directory, None).ok()?;
    if !read.typing.usage_reporting {
        return None;
    }
    parse(&read.typing.usage_reporting_consent)
}

/// 同 [`current`]，只给出代次；给收取方和测试核对用。
pub fn consent_epoch(preferences_directory: &Path) -> Option<String> {
    current(preferences_directory).map(|consent| consent.epoch)
}

/// 照 client-core 的规则解释 `usage_reporting_consent`：恰好有 `epoch` 和 `since_unix_ms` 两个成员（`deny_unknown_fields`），`epoch` 是 uuid crate 认的 UUID 字符串写法（32 位十六进制、连字符、花括号或 `urn:uuid:` 前缀），版本是 4（随机）、变体是 RFC 4122，`since_unix_ms` 是范围内的无符号整数。
pub(crate) fn parse(value: &Value) -> Option<Consent> {
    let object = value.as_object()?;
    if object.len() != 2 {
        return None;
    }
    let bytes = uuid_bytes(object.get("epoch")?)?;
    let since_unix_ms = object.get("since_unix_ms")?.as_u64()?;
    let random = bytes[6] >> 4 == 4;
    let rfc4122 = bytes[8] & 0xc0 == 0x80;
    if !(random && rfc4122 && SINCE_RANGE.contains(&since_unix_ms)) {
        return None;
    }
    Some(Consent {
        epoch: hyphenated(&bytes),
        since_unix_ms,
    })
}

/// uuid 1.x 的可读形式反序列化经 `deserialize_str` 走 `Uuid::from_str`：从 `serde_json::Value` 读时只有字符串能到那里（数组的 `deserialize_str` 直接报类型不对，所以 16 个字节的数组不算，spool_replay 测试对照 client-core 核对）。
fn uuid_bytes(value: &Value) -> Option<[u8; 16]> {
    parse_uuid_text(value.as_str()?.as_bytes())
}

/// `Uuid::try_parse` 的写法：32 位十六进制；36 位连字符写法；花括号包着的连字符写法；`urn:uuid:`（不分大小写）加连字符写法。十六进制不分大小写。
fn parse_uuid_text(text: &[u8]) -> Option<[u8; 16]> {
    match text.len() {
        32 => decode_hex(text),
        36 => parse_hyphenated(text),
        38 if text[0] == b'{' && text[37] == b'}' => parse_hyphenated(&text[1..37]),
        45 if text[..9].eq_ignore_ascii_case(b"urn:uuid:") => parse_hyphenated(&text[9..]),
        _ => None,
    }
}

fn parse_hyphenated(text: &[u8]) -> Option<[u8; 16]> {
    if text.len() != 36 || [8, 13, 18, 23].iter().any(|&index| text[index] != b'-') {
        return None;
    }
    let digits: Vec<u8> = text.iter().copied().filter(|byte| *byte != b'-').collect();
    if digits.len() != 32 {
        return None;
    }
    decode_hex(&digits)
}

fn decode_hex(digits: &[u8]) -> Option<[u8; 16]> {
    let mut bytes = [0u8; 16];
    let decoded = hex::decode(digits).ok()?;
    bytes.copy_from_slice(decoded.get(..16)?);
    (decoded.len() == 16).then_some(bytes)
}

/// 小写连字符写法，与 `Uuid::to_string` 相同。
fn hyphenated(bytes: &[u8; 16]) -> String {
    let digits = hex::encode(bytes);
    format!(
        "{}-{}-{}-{}-{}",
        &digits[0..8],
        &digits[8..12],
        &digits[12..16],
        &digits[16..20],
        &digits[20..32]
    )
}
