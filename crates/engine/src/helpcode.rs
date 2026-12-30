//! Helpcode (auxiliary code) tables and matching (schemes-lang.md §2, `R/common/helpcode_utils.*`). A keymap maps one character to its 1-2 lowercase code letters. Quanpin and shuangpin filter or reorder with it, and the session and host facade annotate candidates with it.

use std::collections::HashMap;
use std::fs::File;
use std::io::Read;
use std::path::{Path, PathBuf};
use std::sync::Arc;

use crate::assets::{
    CUSTOM_HELPCODE_DIRECTORY, CUSTOM_HELPCODE_PREFIX, HELPCODES, RETIRED_HELPCODE_SCHEMAS,
};
use crate::diagnostics::UNKNOWN_HELPCODE_SCHEMA;
use crate::error::{EngineError, Result};
use crate::text::{count_han_chars, first_han_char, last_han_char};
use crate::types::WordItem;

/// The shipped tables are below 150 KiB; leave room for larger compatible tables without
/// allowing a user supplied file to make a session allocate without bound.
const MAX_HELPCODE_BYTES: u64 = 1024 * 1024;

/// A helpcode table: the code letters (one or two, lowercase) of each character, which the session uses to filter and order candidates and to annotate them. Read one from a resource directory with [`load_helpcode_keymap`], from a file's bytes with [`HelpcodeKeymap::from_table_bytes`], or build one with [`HelpcodeKeymap::from_codes`]; a session takes it through `SessionOptions::helpcode_table` or `Session::set_helpcode_table`.
#[derive(Debug, Clone, PartialEq, Eq, Default)]
pub struct HelpcodeKeymap {
    codes: HashMap<String, String>,
}

/// Loaded once per session (and per schema change) and shared by every provider.
pub type SharedKeymap = Arc<HelpcodeKeymap>;

impl HelpcodeKeymap {
    /// A table from character to code letters as given; the caller has already applied the file rules of [`load_helpcode_keymap`].
    pub fn from_codes(codes: HashMap<String, String>) -> Self {
        Self { codes }
    }

    /// 从码表文件的字节解析，规则与 [`load_helpcode_keymap`] 读文件时相同；给没有文件系统的宿主（网页引擎）用。超过 1 MiB 的表返回 None，与读文件时的上限一致。
    pub fn from_table_bytes(bytes: &[u8]) -> Option<Self> {
        if bytes.len() as u64 > MAX_HELPCODE_BYTES {
            return None;
        }
        Some(Self::from_codes(parse_helpcode_table(bytes)))
    }

    /// The code letters of one character, lowercase.
    pub fn code(&self, character: &str) -> Option<&str> {
        self.codes.get(character).map(String::as_str)
    }

    /// Table size, only asserted by the loader tests here and in host/tests.rs.
    #[cfg(test)]
    pub(crate) fn len(&self) -> usize {
        self.codes.len()
    }

    /// A built-in table that is missing from the resources loads as an empty map rather than failing.
    pub(crate) fn is_empty(&self) -> bool {
        self.codes.is_empty()
    }
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum SingleHelpcodeMatch {
    None,
    First,
    Last,
    Both,
}

/// The stem of a `custom/<stem>` schema, or `None` when the stem is empty or could name a file outside the custom directory (helpcode_utils.cpp:26-36).
fn custom_schema_stem(schema: &str) -> Option<&str> {
    let stem = schema.strip_prefix(CUSTOM_HELPCODE_PREFIX)?;
    if stem.is_empty()
        || stem.starts_with('.')
        || stem.contains(['/', '\\', ':', '*', '?', '"', '<', '>', '|'])
        || stem.bytes().any(|byte| byte < 0x20)
    {
        return None;
    }
    Some(stem)
}

fn built_in_helpcode_file(schema: &str) -> Option<&'static str> {
    HELPCODES
        .iter()
        .find(|(name, _)| *name == schema)
        .map(|(_, file)| *file)
}

/// A built-in schema name, or `custom/<stem>` with a stem that cannot escape the custom directory (helpcode_utils.cpp:26-41). The file's existence is checked by `load_helpcode_keymap`, not here.
pub fn is_supported_helpcode_schema(schema: &str) -> bool {
    built_in_helpcode_file(schema).is_some()
        || RETIRED_HELPCODE_SCHEMAS.contains(&schema)
        || custom_schema_stem(schema).is_some()
}

/// 查找资源目录里的方案文件，不支持的名称返回 `UNKNOWN_HELPCODE_SCHEMA`。
/// 自定义主干由 `custom_schema_stem` 限定为单个路径成分；优先小写 `.txt`，再按扩展名字典序尝试普通文件。
/// 文件均缺失时仍返回小写路径，交给加载器按原规则处理。
pub fn helpcode_path(resources: &Path, schema: &str) -> Result<PathBuf> {
    if let Some(file) = built_in_helpcode_file(schema) {
        return Ok(resources.join(file));
    }
    match custom_schema_stem(schema) {
        Some(stem) => {
            let mut filename = String::with_capacity(stem.len() + ".txt".len());
            filename.push_str(stem);
            filename.push_str(".txt");
            let mut path = resources.join(CUSTOM_HELPCODE_DIRECTORY).join(filename);
            for extension in ["txt", "TXT", "TXt", "TxT", "Txt", "tXT", "tXt", "txT"] {
                path.set_extension(extension);
                if std::fs::symlink_metadata(&path)
                    .is_ok_and(|metadata| metadata.file_type().is_file())
                {
                    return Ok(path);
                }
            }
            path.set_extension("txt");
            Ok(path)
        }
        None => Err(EngineError::invalid(UNKNOWN_HELPCODE_SCHEMA)),
    }
}

/// Parse a helpcode table (helpcode_utils.cpp:54-88): BOM and `\r` stripped, `#` lines skipped, `left=right` with the first up-to-two `a-z` letters of `right`, later lines overwrite. A missing custom file fails with `UNKNOWN_HELPCODE_SCHEMA`.
pub fn load_helpcode_keymap(resources: &Path, schema: &str) -> Result<HelpcodeKeymap> {
    if RETIRED_HELPCODE_SCHEMAS.contains(&schema) {
        return Ok(HelpcodeKeymap::default());
    }
    let path = helpcode_path(resources, schema)?;
    let built_in = built_in_helpcode_file(schema).is_some();
    if !built_in {
        let Some(directory) = path.parent() else {
            return Err(EngineError::invalid(UNKNOWN_HELPCODE_SCHEMA));
        };
        let directory_is_real = std::fs::symlink_metadata(directory)
            .map(|metadata| metadata.file_type().is_dir())
            .unwrap_or(false);
        let file_is_real = std::fs::symlink_metadata(&path)
            .map(|metadata| metadata.file_type().is_file())
            .unwrap_or(false);
        if !directory_is_real || !file_is_real {
            return Err(EngineError::invalid(UNKNOWN_HELPCODE_SCHEMA));
        }
    } else if let Ok(metadata) = std::fs::symlink_metadata(&path) {
        // Resource files are shipped assets; a link here must not make the
        // engine read outside the verified resource generation.
        if !metadata.file_type().is_file() {
            return Ok(HelpcodeKeymap::default());
        }
    }
    let bytes = match crate::paths::open_file_no_follow(&path) {
        Ok(file) => match read_helpcode_file(file) {
            Some(bytes) => bytes,
            None => return Ok(HelpcodeKeymap::default()),
        },
        // The C++ reads the table through an `ifstream` that is never checked (helpcode_utils.cpp:57-67), so any open or read failure (a resource tree without the built-in file, which fixtures and hosts rely on for the default `ziranma` schema, a directory in its place, no permission, a Windows sharing violation on a custom table being edited, an I/O error) gives an empty table and the session is still created.
        Err(_) => return Ok(HelpcodeKeymap::default()),
    };
    Ok(HelpcodeKeymap::from_codes(parse_helpcode_table(&bytes)))
}

/// 按 `schema` 读表，`custom/<stem>` 先在用户目录 `user_root` 下找：`user_root/helpcodes/custom` 里有这张表（扩展名大小写规则同 `helpcode_path`）就读它，没有时再读资源目录里的那份。宿主把状态根交给 `user_root`：资源目录是安装包或词库代次，升级和在线词库更新都会换掉它，用户自己放的表只有在状态根下才跟得过去。内置方案只读 `resources`，`user_root` 不是绝对路径时当作没有。
pub fn load_helpcode_keymap_in(
    resources: &Path,
    schema: &str,
    user_root: Option<&Path>,
) -> Result<HelpcodeKeymap> {
    if custom_schema_stem(schema).is_some() {
        if let Some(user_root) = user_root.filter(|path| path.is_absolute()) {
            if let Ok(keymap) = load_helpcode_keymap(user_root, schema) {
                return Ok(keymap);
            }
        }
    }
    load_helpcode_keymap(resources, schema)
}

/// 主资源确实缺少内置表时，读取宿主指定的随包副本；已有表和自定义表不回退。自定义表先读用户目录，见 [`load_helpcode_keymap_in`]。
pub(crate) fn load_helpcode_keymap_with_fallback(
    resources: &Path,
    schema: &str,
    fallback_resources: Option<&Path>,
    user_root: Option<&Path>,
) -> Result<HelpcodeKeymap> {
    if built_in_helpcode_file(schema).is_some() {
        let path = helpcode_path(resources, schema)?;
        if std::fs::symlink_metadata(path)
            .is_err_and(|error| error.kind() == std::io::ErrorKind::NotFound)
        {
            if let Some(fallback) = fallback_resources.filter(|path| path.is_absolute()) {
                return load_helpcode_keymap(fallback, schema);
            }
        }
    }
    load_helpcode_keymap_in(resources, schema, user_root)
}

fn read_helpcode_file(file: File) -> Option<Vec<u8>> {
    let size = file.metadata().ok()?.len();
    if size > MAX_HELPCODE_BYTES {
        return None;
    }
    let mut bytes = Vec::with_capacity(usize::try_from(size).ok()?);
    // Bound the read again in case the file grows after the metadata check.
    if file
        .take(MAX_HELPCODE_BYTES + 1)
        .read_to_end(&mut bytes)
        .is_err()
        || bytes.len() as u64 > MAX_HELPCODE_BYTES
    {
        return None;
    }
    Some(bytes)
}

fn parse_helpcode_table(bytes: &[u8]) -> HashMap<String, String> {
    let mut lines: Vec<&[u8]> = bytes.split(|&byte| byte == b'\n').collect();
    // `getline` yields no final empty line after a trailing newline.
    if lines.last().is_some_and(|line| line.is_empty()) {
        lines.pop();
    }
    let mut codes = HashMap::with_capacity(lines.len());
    for (number, mut line) in lines.into_iter().enumerate() {
        if number == 0 {
            line = line.strip_prefix(b"\xEF\xBB\xBF").unwrap_or(line);
        }
        line = line.strip_suffix(b"\r").unwrap_or(line);
        if line.first() == Some(&b'#') {
            continue;
        }
        let Some(position) = line.iter().position(|&byte| byte == b'=') else {
            continue;
        };
        if position == 0 {
            continue;
        }
        // The code is the next one or two bytes, so a longer code is cut to two letters and anything not `a-z` rejects the line.
        let right = &line[position + 1..];
        let code = &right[..right.len().min(2)];
        if code.is_empty() || !code.iter().all(u8::is_ascii_lowercase) {
            continue;
        }
        // A key that is not UTF-8 could never equal a candidate word, so dropping it changes no lookup.
        let Ok(key) = std::str::from_utf8(&line[..position]) else {
            continue;
        };
        codes.insert(key.to_owned(), String::from_utf8_lossy(code).into_owned());
    }
    codes
}

/// The annotation shown beside a candidate: a single character's full code, or the first letters of the first and last Han characters' codes; wrapped in parentheses; uppercase entirely when `uppercase_all`, else only the second letter (helpcode_utils.cpp:189-241). Empty when a code is missing.
pub fn compute_helpcodes(word: &str, uppercase_all: bool, keymap: &HelpcodeKeymap) -> String {
    let single = count_han_chars(word) == 1;
    let (first, last) = if single {
        (keymap.code(word), None)
    } else {
        let (Some(first), Some(last)) = (
            keymap.code(first_han_char(word)),
            keymap.code(last_han_char(word)),
        ) else {
            return String::new();
        };
        (Some(first), Some(last))
    };
    let Some(first) = first else {
        return String::new();
    };
    if first.is_empty() {
        return String::new();
    }
    let capacity = if single { first.len() + 2 } else { 4 };
    let mut result = String::with_capacity(capacity);
    result.push('(');
    if single {
        for (index, character) in first.chars().enumerate() {
            result.push(if uppercase_all || index == 1 {
                character.to_ascii_uppercase()
            } else {
                character
            });
        }
    } else {
        let character = first.chars().next().expect("helpcode is non-empty");
        result.push(if uppercase_all {
            character.to_ascii_uppercase()
        } else {
            character
        });
        let last = last.expect("multi-character helpcode has a last code");
        let character = last.chars().next().expect("helpcode is non-empty");
        result.push(character.to_ascii_uppercase());
    }
    result.push(')');
    result
}

/// Longer than one letter, not double mode, last letter uppercase.
pub fn is_quanpin_single_help_mode(pinyin_with_cases: &str) -> bool {
    pinyin_with_cases.len() > 1
        && !is_quanpin_double_help_mode(pinyin_with_cases)
        && pinyin_with_cases
            .as_bytes()
            .last()
            .is_some_and(u8::is_ascii_uppercase)
}

/// Longer than two letters and the last two uppercase.
pub fn is_quanpin_double_help_mode(pinyin_with_cases: &str) -> bool {
    let bytes = pinyin_with_cases.as_bytes();
    bytes.len() > 2 && bytes[bytes.len() - 2..].iter().all(u8::is_ascii_uppercase)
}

/// 一个词参与辅助码匹配的两个字母：单字是它的码的第一、二位，词语是首字、尾字各自的码的首位。`pair` 说两位都在、能当两码整体比：单字的码正好两位，词语首尾字都有码。一码、两码的匹配都从这里取，按多个候选字母匹配时（网格辅助码的整组）每个词只查一次码表。
#[derive(Clone, Copy, Debug, Default, PartialEq, Eq)]
pub(crate) struct HelpcodeEnds {
    pub(crate) first: Option<u8>,
    pub(crate) last: Option<u8>,
    pub(crate) pair: bool,
}

pub(crate) fn helpcode_ends(word: &str, keymap: &HelpcodeKeymap) -> HelpcodeEnds {
    if word.is_empty() {
        return HelpcodeEnds::default();
    }
    if count_han_chars(word) == 1 {
        let Some(code) = keymap.code(word).map(str::as_bytes) else {
            return HelpcodeEnds::default();
        };
        return HelpcodeEnds {
            first: code.first().copied(),
            last: code.get(1).copied(),
            pair: code.len() == 2,
        };
    }
    let initial = |character: &str| {
        keymap
            .code(character)
            .and_then(|code| code.as_bytes().first().copied())
    };
    let (first, last) = (initial(first_han_char(word)), initial(last_han_char(word)));
    HelpcodeEnds {
        first,
        last,
        pair: first.is_some() && last.is_some(),
    }
}

pub fn match_single_helpcode(
    word: &str,
    help_code: &str,
    keymap: &HelpcodeKeymap,
) -> SingleHelpcodeMatch {
    if help_code.len() != 1 {
        return SingleHelpcodeMatch::None;
    }
    let letter = Some(help_code.as_bytes()[0]);
    let ends = helpcode_ends(word, keymap);
    match (ends.first == letter, ends.last == letter) {
        (true, true) => SingleHelpcodeMatch::Both,
        (true, false) => SingleHelpcodeMatch::First,
        (false, true) => SingleHelpcodeMatch::Last,
        (false, false) => SingleHelpcodeMatch::None,
    }
}

pub fn matches_double_helpcodes(word: &str, help_codes: &str, keymap: &HelpcodeKeymap) -> bool {
    if help_codes.len() != 2 {
        return false;
    }
    let expected = help_codes.as_bytes();
    let ends = helpcode_ends(word, keymap);
    ends.pair && ends.first == Some(expected[0]) && ends.last == Some(expected[1])
}

/// First and Both matches, then Last, then the rest, each stable; unchanged unless `help_code` is one letter.
pub fn reorder_candidates_with_single_helpcode(
    mut candidates: Vec<WordItem>,
    help_code: &str,
    keymap: &HelpcodeKeymap,
) -> Vec<WordItem> {
    if help_code.len() != 1 {
        return candidates;
    }

    let is_match = |candidate: &WordItem| {
        !matches!(
            match_single_helpcode(&candidate.word, help_code, keymap),
            SingleHelpcodeMatch::None
        )
    };
    let demote_first =
        candidates.first().is_some_and(is_match) && candidates.iter().skip(1).any(is_match);
    if demote_first {
        let first = candidates.remove(0);
        let matched_count = candidates
            .iter()
            .filter(|candidate| is_match(candidate))
            .count();
        let mut reordered =
            reorder_candidates_with_single_helpcode_impl(candidates, help_code, keymap);
        debug_assert!(matched_count <= reordered.len());
        reordered.insert(matched_count, first);
        return reordered;
    }

    reorder_candidates_with_single_helpcode_impl(candidates, help_code, keymap)
}

/// 全拼的一码辅助码只按命中关系重排，保留原首选在同组命中项中的位置。
/// 双拼的首选退避规则由 `reorder_candidates_with_single_helpcode` 提供。
pub fn reorder_candidates_with_single_helpcode_preserving_first(
    candidates: Vec<WordItem>,
    help_code: &str,
    keymap: &HelpcodeKeymap,
) -> Vec<WordItem> {
    reorder_candidates_with_single_helpcode_impl(candidates, help_code, keymap)
}

fn reorder_candidates_with_single_helpcode_impl(
    mut candidates: Vec<WordItem>,
    help_code: &str,
    keymap: &HelpcodeKeymap,
) -> Vec<WordItem> {
    let mut boundary = 0;
    let mut index = 0;
    while index < candidates.len() {
        let is_first = matches!(
            match_single_helpcode(&candidates[index].word, help_code, keymap),
            SingleHelpcodeMatch::First | SingleHelpcodeMatch::Both
        );
        if is_first {
            candidates[boundary..=index].rotate_right(1);
            boundary += 1;
        }
        index += 1;
    }

    index = boundary;
    while index < candidates.len() {
        let is_last = matches!(
            match_single_helpcode(&candidates[index].word, help_code, keymap),
            SingleHelpcodeMatch::Last
        );
        if is_last {
            candidates[boundary..=index].rotate_right(1);
            boundary += 1;
        }
        index += 1;
    }

    candidates
}

/// 一码严格筛选：只保留至少一个汉字命中该码的候选；未命中的候选被排除。
pub fn filter_candidates_with_single_helpcode(
    candidates: Vec<WordItem>,
    help_code: &str,
    keymap: &HelpcodeKeymap,
) -> Vec<WordItem> {
    if help_code.len() != 1 {
        return Vec::new();
    }
    candidates
        .into_iter()
        .filter(|candidate| {
            !matches!(
                match_single_helpcode(&candidate.word, help_code, keymap),
                SingleHelpcodeMatch::None
            )
        })
        .collect()
}

/// Only the double-helpcode matches; empty unless `help_codes` is two letters.
pub fn filter_candidates_with_double_helpcodes(
    mut candidates: Vec<WordItem>,
    help_codes: &str,
    keymap: &HelpcodeKeymap,
) -> Vec<WordItem> {
    if help_codes.len() != 2 {
        return Vec::new();
    }
    let demote_first = candidates
        .first()
        .is_some_and(|candidate| matches_double_helpcodes(&candidate.word, help_codes, keymap));
    candidates.retain(|candidate| matches_double_helpcodes(&candidate.word, help_codes, keymap));
    if demote_first && candidates.len() > 1 {
        candidates.rotate_left(1);
    }
    candidates
}

/// 一码不严格筛选时的重排：`demote_first`（偏好 `<族>_helpcode.demote_first`，默认关）开着时原首选退避，关着时保留原有相对顺序。
pub fn reorder_single_helpcode_candidates(
    candidates: Vec<WordItem>,
    help_code: &str,
    keymap: &HelpcodeKeymap,
    demote_first: bool,
) -> Vec<WordItem> {
    if demote_first {
        reorder_candidates_with_single_helpcode(candidates, help_code, keymap)
    } else {
        reorder_candidates_with_single_helpcode_preserving_first(candidates, help_code, keymap)
    }
}

/// 两码筛选：`demote_first` 开着时原首选退到命中组末尾，关着时保持词库原有顺序。
pub fn filter_double_helpcode_candidates(
    candidates: Vec<WordItem>,
    help_codes: &str,
    keymap: &HelpcodeKeymap,
    demote_first: bool,
) -> Vec<WordItem> {
    if demote_first {
        filter_candidates_with_double_helpcodes(candidates, help_codes, keymap)
    } else {
        filter_candidates_with_double_helpcodes_preserving_order(candidates, help_codes, keymap)
    }
}

/// 全拼的两码辅助码只筛选候选，保持词库原有顺序。
pub fn filter_candidates_with_double_helpcodes_preserving_order(
    mut candidates: Vec<WordItem>,
    help_codes: &str,
    keymap: &HelpcodeKeymap,
) -> Vec<WordItem> {
    if help_codes.len() != 2 {
        return Vec::new();
    }
    candidates.retain(|candidate| matches_double_helpcodes(&candidate.word, help_codes, keymap));
    candidates
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::types::CandidateSource;

    fn keymap(entries: &[(&str, &str)]) -> HelpcodeKeymap {
        HelpcodeKeymap::from_codes(
            entries
                .iter()
                .map(|(character, code)| ((*character).to_owned(), (*code).to_owned()))
                .collect(),
        )
    }

    fn items(words: &[&str]) -> Vec<WordItem> {
        words
            .iter()
            .map(|word| WordItem::new("", *word, 1, CandidateSource::Database, ""))
            .collect()
    }

    fn words(items: &[WordItem]) -> Vec<&str> {
        items.iter().map(|item| item.word.as_str()).collect()
    }

    #[test]
    fn retired_schemas_stay_accepted_and_read_no_table_even_when_the_file_is_left_behind() {
        let resources = tempfile::tempdir().unwrap();
        let state = tempfile::tempdir().unwrap();
        std::fs::create_dir_all(resources.path().join("helpcodes")).unwrap();
        for (schema, file) in [
            ("lantian", "helpcodes/helpcode.txt"),
            ("shouyouplus", "helpcodes/shouyouplus_helpcode.txt"),
            ("jiajia", "helpcodes/jiajia_helpcode.txt"),
        ] {
            std::fs::write(resources.path().join(file), "你=ab\n").unwrap();
            assert!(is_supported_helpcode_schema(schema), "{schema}");
            assert!(
                !HELPCODES.iter().any(|(name, _)| *name == schema),
                "{schema}"
            );
            let loaded = load_helpcode_keymap(resources.path(), schema).unwrap();
            assert!(loaded.is_empty(), "{schema}");
            let loaded = load_helpcode_keymap_with_fallback(
                resources.path(),
                schema,
                Some(resources.path()),
                Some(state.path()),
            )
            .unwrap();
            assert!(loaded.is_empty(), "{schema}");
        }
    }

    #[test]
    fn schema_names() {
        for schema in [
            "lantian",
            "ziranma",
            "shouyou2_0",
            "shouyouplus",
            "xiaohe",
            "jiajia",
            "wubi86",
            "custom/mine",
        ] {
            assert!(is_supported_helpcode_schema(schema), "{schema}");
        }
        for schema in [
            "unknown",
            "custom/",
            "custom/.hidden",
            "custom/..",
            "custom/../x",
            "custom/a/b",
            "custom/a\\b",
            "custom/a:b",
            "custom/a\u{1}",
            "Custom/x",
        ] {
            assert!(!is_supported_helpcode_schema(schema), "{schema:?}");
            assert!(
                helpcode_path(Path::new("/res"), schema).is_err(),
                "{schema:?}"
            );
        }
        let root = Path::new("/res");
        assert_eq!(
            helpcode_path(root, "xiaohe").unwrap(),
            root.join("helpcodes/xiaohe_helpcode.txt")
        );
        assert_eq!(
            helpcode_path(root, "custom/mine").unwrap(),
            root.join("helpcodes/custom").join("mine.txt")
        );
        assert_eq!(
            helpcode_path(root, "unknown").unwrap_err().to_string(),
            UNKNOWN_HELPCODE_SCHEMA
        );
    }

    #[test]
    fn tables_parse_the_way_the_engine_reads_them() {
        let parsed = parse_helpcode_table(
            "\u{feff}你=ab\r\n# comment=zz\n好=c\n=de\nno code\n长=xyz\n坏=a1\n坏=q\n私=s\u{e643}\n多字=mn\n末=gh".as_bytes(),
        );
        let expected: HashMap<String, String> = [
            ("你", "ab"),
            ("好", "c"),
            ("长", "xy"),
            ("坏", "q"),
            ("多字", "mn"),
            ("末", "gh"),
        ]
        .into_iter()
        .map(|(key, code)| (key.to_owned(), code.to_owned()))
        .collect();
        assert_eq!(parsed, expected);
    }

    /// helpcode_utils.cpp:57-67 reads through an `ifstream` it never checks, so a table that exists but cannot be read (a directory, no permission, a sharing violation) is an empty table and the session is still created.
    #[test]
    fn an_unreadable_table_is_an_empty_table() {
        let resources = tempfile::tempdir().unwrap();
        let built_in = helpcode_path(resources.path(), "ziranma").unwrap();
        std::fs::create_dir_all(&built_in).unwrap();
        assert_eq!(
            load_helpcode_keymap(resources.path(), "ziranma")
                .unwrap()
                .len(),
            0
        );
        #[cfg(unix)]
        {
            use std::os::unix::fs::PermissionsExt;
            let custom = resources.path().join("helpcodes/custom");
            std::fs::create_dir_all(&custom).unwrap();
            let file = custom.join("locked.txt");
            std::fs::write(&file, "你=aa\n").unwrap();
            std::fs::set_permissions(&file, std::fs::Permissions::from_mode(0o000)).unwrap();
            // A process that can read the file anyway (root) has nothing to prove here.
            if std::fs::read(&file).is_err() {
                assert_eq!(
                    load_helpcode_keymap(resources.path(), "custom/locked")
                        .unwrap()
                        .len(),
                    0
                );
            }
            std::fs::set_permissions(&file, std::fs::Permissions::from_mode(0o644)).unwrap();
        }
    }

    #[test]
    fn builtin_fallback_only_handles_missing_builtin_files() {
        let resources = tempfile::tempdir().unwrap();
        let bundle = tempfile::tempdir().unwrap();
        std::fs::create_dir_all(bundle.path().join("helpcodes/custom")).unwrap();
        std::fs::write(
            bundle.path().join("helpcodes/xiaohe_helpcode.txt"),
            "合=ab\n",
        )
        .unwrap();
        std::fs::write(
            bundle.path().join("helpcodes/custom/synthetic.txt"),
            "合=cd\n",
        )
        .unwrap();
        let load = |schema| {
            load_helpcode_keymap_with_fallback(resources.path(), schema, Some(bundle.path()), None)
        };
        assert_eq!(load("xiaohe").unwrap().code("合"), Some("ab"));
        assert!(load("custom/synthetic").is_err());
        assert!(load("unknown").is_err());
        assert!(load_helpcode_keymap_with_fallback(
            resources.path(),
            "xiaohe",
            Some(Path::new("relative")),
            None
        )
        .unwrap()
        .is_empty());
        let primary = resources.path().join("helpcodes/xiaohe_helpcode.txt");
        std::fs::create_dir_all(primary.parent().unwrap()).unwrap();
        std::fs::write(&primary, "合=ef\n").unwrap();
        assert_eq!(load("xiaohe").unwrap().code("合"), Some("ef"));
        std::fs::write(&primary, "").unwrap();
        assert!(load("xiaohe").unwrap().is_empty());
        std::fs::remove_file(&primary).unwrap();
        std::fs::create_dir(&primary).unwrap();
        assert!(load("xiaohe").unwrap().is_empty());
        #[cfg(unix)]
        {
            std::fs::remove_dir(&primary).unwrap();
            std::os::unix::fs::symlink(
                bundle.path().join("helpcodes/xiaohe_helpcode.txt"),
                &primary,
            )
            .unwrap();
            assert!(load("xiaohe").unwrap().is_empty());
        }
    }

    /// 自定义表先读状态根下的那份：资源目录换成新安装包或新词库代次、里面没有这张表时，用户的表照样读得到；两边都有时用户目录优先；内置方案不读用户目录；相对路径的用户目录不算数。
    #[test]
    fn custom_tables_are_read_from_the_user_root_first() {
        let resources = tempfile::tempdir().unwrap();
        let state = tempfile::tempdir().unwrap();
        let user = state.path().join("helpcodes/custom");
        std::fs::create_dir_all(&user).unwrap();
        std::fs::write(user.join("synthetic.TXT"), "你=ab\n").unwrap();
        std::fs::write(
            state.path().join("helpcodes/xiaohe_helpcode.txt"),
            "你=zz\n",
        )
        .unwrap();
        let load = |schema| load_helpcode_keymap_in(resources.path(), schema, Some(state.path()));
        assert_eq!(load("custom/synthetic").unwrap().code("你"), Some("ab"));
        assert!(load("xiaohe").unwrap().is_empty());
        assert_eq!(
            load("custom/missing").unwrap_err().to_string(),
            UNKNOWN_HELPCODE_SCHEMA
        );
        let legacy = resources.path().join("helpcodes/custom");
        std::fs::create_dir_all(&legacy).unwrap();
        std::fs::write(legacy.join("synthetic.txt"), "你=cd\n").unwrap();
        std::fs::write(legacy.join("legacy.txt"), "你=ef\n").unwrap();
        assert_eq!(load("custom/synthetic").unwrap().code("你"), Some("ab"));
        assert_eq!(load("custom/legacy").unwrap().code("你"), Some("ef"));
        assert_eq!(
            load_helpcode_keymap_with_fallback(
                resources.path(),
                "custom/synthetic",
                None,
                Some(state.path())
            )
            .unwrap()
            .code("你"),
            Some("ab")
        );
        assert_eq!(
            load_helpcode_keymap_in(resources.path(), "custom/synthetic", Some(Path::new("rel")))
                .unwrap()
                .code("你"),
            Some("cd")
        );
    }

    #[test]
    fn loading_resolves_built_in_and_custom_files() {
        let resources = tempfile::tempdir().unwrap();
        // A missing built-in table is an empty table, as the unchecked C++ stream gives.
        assert_eq!(
            load_helpcode_keymap(resources.path(), "ziranma")
                .unwrap()
                .len(),
            0
        );
        assert_eq!(
            load_helpcode_keymap(resources.path(), "custom/synthetic")
                .unwrap_err()
                .to_string(),
            UNKNOWN_HELPCODE_SCHEMA
        );
        assert_eq!(
            load_helpcode_keymap(resources.path(), "unknown")
                .unwrap_err()
                .to_string(),
            UNKNOWN_HELPCODE_SCHEMA
        );
        let custom = resources.path().join("helpcodes/custom");
        std::fs::create_dir_all(&custom).unwrap();
        std::fs::write(custom.join("synthetic.txt"), "\u{feff}你=aa\r\n#你=zz\r\n").unwrap();
        let loaded = load_helpcode_keymap(resources.path(), "custom/synthetic").unwrap();
        assert_eq!(loaded.code("你"), Some("aa"));
        assert_eq!(loaded.len(), 1);
        std::fs::write(
            resources
                .path()
                .join("helpcodes/zrm_helpcode_big_unique.txt"),
            "你=ab\n",
        )
        .unwrap();
        assert_eq!(
            load_helpcode_keymap(resources.path(), "ziranma")
                .unwrap()
                .code("你"),
            Some("ab")
        );
    }

    #[test]
    fn loading_custom_tables_accepts_extension_case_variants() {
        let resources = tempfile::tempdir().unwrap();
        let custom = resources.path().join("helpcodes/custom");
        std::fs::create_dir_all(&custom).unwrap();
        for (index, extension) in ["txt", "txT", "tXt", "tXT", "Txt", "TxT", "TXt", "TXT"]
            .into_iter()
            .enumerate()
        {
            let stem = format!("synthetic{index}");
            std::fs::write(custom.join(format!("{stem}.{extension}")), "你=ab\n").unwrap();
            let loaded = load_helpcode_keymap(resources.path(), &format!("custom/{stem}"))
                .unwrap_or_else(|error| panic!("{extension}: {error}"));
            assert_eq!(loaded.code("你"), Some("ab"));
        }
    }

    #[test]
    fn extension_variants_load_the_same_winner_as_the_catalog() {
        let resources = tempfile::tempdir().unwrap();
        let custom = resources.path().join("helpcodes/custom");
        std::fs::create_dir_all(&custom).unwrap();
        let canonical = custom.join("synthetic.txt");
        let upper = custom.join("synthetic.TXT");
        std::fs::write(&canonical, "你=ab\n").unwrap();
        std::fs::write(&upper, "你=cd\n").unwrap();
        if std::fs::read(&canonical).unwrap() == std::fs::read(&upper).unwrap() {
            return;
        }
        let code = || {
            load_helpcode_keymap(resources.path(), "custom/synthetic")
                .unwrap()
                .code("你")
                .unwrap()
                .to_owned()
        };
        assert_eq!(code(), "ab");
        std::fs::remove_file(canonical).unwrap();
        std::fs::write(custom.join("synthetic.TxT"), "你=ef\n").unwrap();
        assert_eq!(code(), "cd");
    }

    #[test]
    fn oversized_custom_table_is_not_loaded() {
        let resources = tempfile::tempdir().unwrap();
        let custom = resources.path().join("helpcodes/custom");
        std::fs::create_dir_all(&custom).unwrap();
        std::fs::write(
            custom.join("oversized.txt"),
            vec![b'x'; MAX_HELPCODE_BYTES as usize + 1],
        )
        .unwrap();

        assert_eq!(
            load_helpcode_keymap(resources.path(), "custom/oversized")
                .unwrap()
                .len(),
            0
        );
    }

    /// 字节解析和读文件是同一套规则，上限也相同。
    #[test]
    fn table_bytes_parse_like_the_file_and_share_its_bound() {
        let resources = tempfile::tempdir().unwrap();
        let table = "\u{feff}你=ab\r\n# 好=zz\n好=cdx\n";
        std::fs::create_dir_all(resources.path().join("helpcodes")).unwrap();
        std::fs::write(
            resources.path().join("helpcodes/xiaohe_helpcode.txt"),
            table,
        )
        .unwrap();
        let loaded = load_helpcode_keymap(resources.path(), "xiaohe").unwrap();
        let parsed = HelpcodeKeymap::from_table_bytes(table.as_bytes()).unwrap();
        assert_eq!(parsed, loaded);
        assert_eq!(parsed.code("好"), Some("cd"));
        assert!(
            HelpcodeKeymap::from_table_bytes(&vec![b'x'; MAX_HELPCODE_BYTES as usize + 1])
                .is_none()
        );
    }

    #[test]
    fn bounded_helpcode_read_reserves_file_size() {
        let resources = tempfile::tempdir().unwrap();
        let path = resources.path().join("table.txt");
        let contents = b"\xE4\xBD\xA0=aa\n\xE5\xA5\xBD=bb\n";
        std::fs::write(&path, contents).unwrap();

        let bytes = read_helpcode_file(File::open(path).unwrap()).unwrap();
        assert_eq!(bytes, contents);
        assert_eq!(bytes.capacity(), contents.len());
    }

    #[cfg(unix)]
    #[test]
    fn custom_tables_reject_symlinked_files_and_directories() {
        use std::os::unix::fs::symlink;

        let resources = tempfile::tempdir().unwrap();
        let outside = tempfile::tempdir().unwrap();
        let custom = resources.path().join("helpcodes/custom");
        std::fs::create_dir_all(&custom).unwrap();
        let external = outside.path().join("mine.txt");
        std::fs::write(&external, "你=aa\n").unwrap();
        for extension in ["txt", "TXT", "tXt"] {
            let path = custom.join(format!("mine.{extension}"));
            symlink(&external, &path).unwrap();
            assert_eq!(
                load_helpcode_keymap(resources.path(), "custom/mine")
                    .unwrap_err()
                    .to_string(),
                UNKNOWN_HELPCODE_SCHEMA
            );
            std::fs::remove_file(path).unwrap();
        }

        std::fs::remove_dir(&custom).unwrap();
        symlink(outside.path(), &custom).unwrap();
        assert_eq!(
            load_helpcode_keymap(resources.path(), "custom/mine")
                .unwrap_err()
                .to_string(),
            UNKNOWN_HELPCODE_SCHEMA
        );
    }

    // 仓库里的五笔 86 码表（由 dict-builder 的 wubi86-helpcode 生成）整表载入，表头的 `#` 行不算数，码是全码的前两码。
    #[test]
    fn the_generated_wubi86_table_loads_whole() {
        let resources = Path::new(env!("CARGO_MANIFEST_DIR")).join("../../resources");
        let loaded = load_helpcode_keymap(&resources, "wubi86").unwrap();
        assert_eq!(loaded.len(), 20614);
        for (character, code) in [("码", "dc"), ("一", "gg"), ("我", "tr"), ("工", "aa")] {
            assert_eq!(loaded.code(character), Some(code));
        }
        assert_eq!(loaded.code("#"), None);
    }

    #[test]
    fn annotations() {
        let map = keymap(&[("阿", "ek"), ("姨", "nr"), ("一", "y")]);
        let single = compute_helpcodes("阿", false, &map);
        assert_eq!(single, "(eK)");
        assert_eq!(single.capacity(), single.len());
        let uppercase = compute_helpcodes("阿", true, &map);
        assert_eq!(uppercase, "(EK)");
        assert_eq!(uppercase.capacity(), uppercase.len());
        assert_eq!(compute_helpcodes("一", false, &map), "(y)");
        let pair = compute_helpcodes("阿姨", false, &map);
        assert_eq!(pair, "(eN)");
        assert_eq!(pair.capacity(), pair.len());
        assert_eq!(compute_helpcodes("A阿姨B", true, &map), "(EN)");
        assert_eq!(compute_helpcodes("阿好", false, &map), "");
        assert_eq!(compute_helpcodes("好", false, &map), "");
        assert_eq!(compute_helpcodes("", false, &map), "");
    }

    #[test]
    fn help_modes() {
        assert!(is_quanpin_single_help_mode("niH"));
        assert!(!is_quanpin_single_help_mode("H"));
        assert!(!is_quanpin_single_help_mode("niHA"));
        assert!(!is_quanpin_single_help_mode("nih"));
        assert!(is_quanpin_double_help_mode("niHA"));
        assert!(!is_quanpin_double_help_mode("HA"));
        assert!(!is_quanpin_double_help_mode("nihA"));
    }

    // shuangpin_dictionary.cpp:307-316, 377-386: 阿 (ek) and 阿姨 (ek, nr).
    #[test]
    fn matching() {
        let map = keymap(&[("阿", "ek"), ("姨", "nr"), ("一", "y"), ("嗯", "ee")]);
        assert_eq!(
            match_single_helpcode("阿", "e", &map),
            SingleHelpcodeMatch::First
        );
        assert_eq!(
            match_single_helpcode("阿", "k", &map),
            SingleHelpcodeMatch::Last
        );
        assert_eq!(
            match_single_helpcode("嗯", "e", &map),
            SingleHelpcodeMatch::Both
        );
        assert_eq!(
            match_single_helpcode("一", "y", &map),
            SingleHelpcodeMatch::First
        );
        assert_eq!(
            match_single_helpcode("阿姨", "e", &map),
            SingleHelpcodeMatch::First
        );
        assert_eq!(
            match_single_helpcode("阿姨", "n", &map),
            SingleHelpcodeMatch::Last
        );
        assert_eq!(
            match_single_helpcode("阿阿", "e", &map),
            SingleHelpcodeMatch::Both
        );
        assert_eq!(
            match_single_helpcode("阿姨", "k", &map),
            SingleHelpcodeMatch::None
        );
        assert_eq!(
            match_single_helpcode("好", "e", &map),
            SingleHelpcodeMatch::None
        );
        assert_eq!(
            match_single_helpcode("阿", "ek", &map),
            SingleHelpcodeMatch::None
        );
        assert!(matches_double_helpcodes("阿", "ek", &map));
        assert!(!matches_double_helpcodes("一", "yy", &map));
        assert!(matches_double_helpcodes("阿姨", "en", &map));
        assert!(!matches_double_helpcodes("阿姨", "ek", &map));
        assert!(!matches_double_helpcodes("阿好", "eh", &map));
        assert!(!matches_double_helpcodes("阿", "e", &map));
    }

    #[test]
    fn single_helpcode_reorder_reuses_the_input_buffer() {
        let map = keymap(&[("你", "ab"), ("拟", "ba"), ("泥", "cc"), ("妮", "bb")]);
        let candidates = items(&["泥", "你", "拟", "妮", "好"]);
        let (reordered, allocations) = crate::ime::personal_rerank::allocations::count(|| {
            reorder_candidates_with_single_helpcode(candidates, "b", &map)
        });
        assert_eq!(words(&reordered), ["拟", "妮", "你", "泥", "好"]);
        assert_eq!(allocations, 0);
    }

    #[test]
    fn single_helpcode_demotes_the_original_first_match() {
        let map = keymap(&[("拟", "bc"), ("妮", "db"), ("你", "ab")]);
        let reordered =
            reorder_candidates_with_single_helpcode(items(&["拟", "妮", "你"]), "b", &map);
        assert_eq!(words(&reordered), ["妮", "你", "拟"]);
    }

    #[test]
    fn double_helpcode_demotes_the_original_first_match() {
        let map = keymap(&[("拟", "bc"), ("妮", "db"), ("你", "bc")]);
        let filtered =
            filter_candidates_with_double_helpcodes(items(&["拟", "妮", "你"]), "bc", &map);
        assert_eq!(words(&filtered), ["你", "拟"]);
    }

    #[test]
    fn reorder_and_filter() {
        let map = keymap(&[("你", "ab"), ("拟", "ba"), ("泥", "cc"), ("妮", "bb")]);
        let reordered = reorder_candidates_with_single_helpcode(
            items(&["泥", "你", "拟", "妮", "好"]),
            "b",
            &map,
        );
        assert_eq!(words(&reordered), ["拟", "妮", "你", "泥", "好"]);
        let unchanged = reorder_candidates_with_single_helpcode(items(&["泥", "你"]), "ab", &map);
        assert_eq!(words(&unchanged), ["泥", "你"]);
        let filtered =
            filter_candidates_with_double_helpcodes(items(&["泥", "你", "拟"]), "ab", &map);
        assert_eq!(words(&filtered), ["你"]);
        assert!(filter_candidates_with_double_helpcodes(items(&["你"]), "a", &map).is_empty());
        let strict = filter_candidates_with_single_helpcode(items(&["泥", "你", "拟"]), "a", &map);
        assert_eq!(words(&strict), ["你", "拟"]);
    }
}
