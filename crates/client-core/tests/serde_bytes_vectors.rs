//! Byte vectors for `core/base/sjson`, the Go encoder that has to write exactly what serde_json writes (design `.agents/notes/proposed/architecture/2026-11-15-nsgo-go-core.md`, section 4.2). Every file under `shared/contracts/serde-bytes/` is serde_json's own output, as pinned in Cargo.lock, for an input that `cases.json` describes; the Go test in `core/base/sjson` reproduces each of them byte for byte and decodes each `decode` document the way serde_json does.
//!
//! `MSIME_WRITE_VECTORS=1` rewrites the directory. Without it the test fails as soon as a committed file differs from what this build writes, so a serde_json upgrade that changes bytes (the move from ryu to zmij turned `1e21` into `1e+21`) shows up here before it changes a resource generation, a cloud sync digest or a preferences file.

use msime_client_core::preferences::{AccountPreferenceValue, PreferencesStore};
use msime_client_core::resources::{
    ResourceSet, ON_DEMAND_JAPANESE_ARTIFACTS, ON_DEMAND_WUBI_ARTIFACTS,
};
use serde::de::DeserializeOwned;
use serde::{Deserialize, Serialize};
use serde_json::{json, Value};
use sha2::{Digest, Sha256};
use std::collections::{BTreeMap, BTreeSet};
use std::fs;
use std::path::{Path, PathBuf};

const WRITE_ENV: &str = "MSIME_WRITE_VECTORS";
const MANIFEST: &str = "cases.json";

fn vectors_dir() -> PathBuf {
    Path::new(env!("CARGO_MANIFEST_DIR")).join("../../shared/contracts/serde-bytes")
}

fn sha256_hex(bytes: &[u8]) -> String {
    hex::encode(Sha256::digest(bytes))
}

/// One encoded value: `to_vec` goes to `<name>.json`, `to_vec_pretty` to `<name>.pretty.json`.
struct Encoded {
    name: String,
    input: Value,
    compact: Vec<u8>,
    pretty: Vec<u8>,
}

impl Encoded {
    fn new<T: Serialize + ?Sized>(name: impl Into<String>, input: Value, value: &T) -> Self {
        Self {
            name: name.into(),
            input,
            compact: serde_json::to_vec(value).unwrap(),
            pretty: serde_json::to_vec_pretty(value).unwrap(),
        }
    }

    fn compact_file(&self) -> String {
        format!("{}.json", self.name)
    }

    fn pretty_file(&self) -> String {
        format!("{}.pretty.json", self.name)
    }
}

/// One document handed to `serde_json::from_slice` for a target type, and what came out: the decoded value written back with `to_vec`, or serde_json's error.
struct Decoded {
    target: &'static str,
    document: Vec<u8>,
    outcome: Result<Vec<u8>, String>,
}

fn decode<T: DeserializeOwned + Serialize>(target: &'static str, document: &[u8]) -> Decoded {
    Decoded {
        target,
        document: document.to_vec(),
        outcome: serde_json::from_slice::<T>(document)
            .map(|value| serde_json::to_vec(&value).unwrap())
            .map_err(|error| error.to_string()),
    }
}

/// SplitMix64, so that the generated floats are the same on every run and every machine.
struct SplitMix(u64);

impl SplitMix {
    fn next(&mut self) -> u64 {
        self.0 = self.0.wrapping_add(0x9e37_79b9_7f4a_7c15);
        let mut z = self.0;
        z = (z ^ (z >> 30)).wrapping_mul(0xbf58_476d_1ce4_e5b9);
        z = (z ^ (z >> 27)).wrapping_mul(0x94d0_49bb_1331_11eb);
        z ^ (z >> 31)
    }
}

fn f64_bits(values: &[f64]) -> Value {
    json!({ "f64_bits": values.iter().map(|v| format!("{:016x}", v.to_bits())).collect::<Vec<_>>() })
}

fn f32_bits(values: &[f32]) -> Value {
    json!({ "f32_bits": values.iter().map(|v| format!("{:08x}", v.to_bits())).collect::<Vec<_>>() })
}

fn code_points(text: &str) -> Vec<u32> {
    text.chars().map(u32::from).collect()
}

// ---- encode inputs ----

// 2^53 + 1 and its neighbours are exactly the literals f64 cannot hold; the vectors record how each one rounds.
#[allow(clippy::excessive_precision)]
fn edge_f64() -> Vec<f64> {
    vec![
        0.0,
        -0.0,
        1.0,
        -1.0,
        0.1,
        0.2,
        0.1 + 0.2,
        1.0 / 3.0,
        2.0 / 3.0,
        0.5,
        2.5,
        4.35,
        100.0,
        123.456,
        299_792_458.0,
        1e-7,
        5e-7,
        1e-6,
        1e-5,
        1.5e-5,
        3e-5,
        1e-4,
        1.234e-5,
        1e15,
        1e16,
        1e17,
        123_456_789_012_345.6,
        1_234_567_890_123_456.0,
        12_345_678_901_234_567.0,
        1e20,
        1e21,
        1e22,
        1e23,
        9.999_999_999_999_999e22,
        9_007_199_254_740_992.0,
        9_007_199_254_740_993.0,
        4_503_599_627_370_496.5,
        6.022_140_76e23,
        1.602_176_634e-19,
        1e100,
        1e300,
        1e308,
        1e-300,
        1e-308,
        f64::MAX,
        f64::MIN,
        f64::MIN_POSITIVE,
        f64::EPSILON,
        5e-324,
        -5e-324,
        2.225_073_858_507_201e-308,
        f64::NAN,
        f64::INFINITY,
        f64::NEG_INFINITY,
    ]
}

fn random_f64() -> Vec<f64> {
    let mut rng = SplitMix(0x6d73_696d_6566_3634);
    let mut values = Vec::new();
    // Raw bit patterns reach every exponent, subnormals and the non-finite values included.
    for _ in 0..1000 {
        values.push(f64::from_bits(rng.next()));
    }
    // Decimals of the kind a document really holds: up to nine digits, up to twelve of them after the point.
    for _ in 0..1000 {
        let digits = (rng.next() % 1_000_000_000) as f64;
        let scale = 10f64.powi((rng.next() % 13) as i32);
        let sign = if rng.next().is_multiple_of(2) {
            1.0
        } else {
            -1.0
        };
        values.push(sign * digits / scale);
    }
    // Integers of every width, past 2^53 where f64 stops holding them exactly.
    for _ in 0..300 {
        let shift = rng.next() % 64;
        values.push((rng.next() >> shift) as f64);
    }
    values
}

fn edge_f32() -> Vec<f32> {
    vec![
        0.0,
        -0.0,
        1.0,
        -1.0,
        0.1,
        0.3,
        1.0 / 3.0,
        0.5,
        123_456.79,
        1_234_567.9,
        12_345_678.0,
        16_777_216.0,
        16_777_217.0,
        1e-7,
        1e-6,
        1e-5,
        1e7,
        1e10,
        1e12,
        1e13,
        1e14,
        3.4e38,
        f32::MAX,
        f32::MIN,
        f32::MIN_POSITIVE,
        f32::EPSILON,
        1e-45,
        f32::NAN,
        f32::INFINITY,
        f32::NEG_INFINITY,
    ]
}

fn random_f32() -> Vec<f32> {
    let mut rng = SplitMix(0x6d73_696d_6566_3332);
    let mut values = Vec::new();
    for _ in 0..1000 {
        values.push(f32::from_bits(rng.next() as u32));
    }
    for _ in 0..500 {
        let digits = (rng.next() % 10_000_000) as f32;
        let scale = 10f32.powi((rng.next() % 9) as i32);
        values.push(digits / scale);
    }
    values
}

fn strings() -> Vec<String> {
    let controls: String = (0u32..0x20)
        .chain([0x7f])
        .map(|c| char::from_u32(c).unwrap())
        .collect();
    vec![
        String::new(),
        controls,
        "\"quoted\" back\\slash /slash/ 'apostrophe'".to_owned(),
        "<script>alert(1)</script> & &amp; >=<".to_owned(),
        "line\u{2028}separator\u{2029}paragraph \u{85}next \u{a0}nbsp \u{200b}zwsp".to_owned(),
        "\u{1f600} \u{1f468}\u{200d}\u{1f469}\u{200d}\u{1f467} \u{10ffff} \u{20000} \u{1d11e}"
            .to_owned(),
        "\u{e000} \u{feff} \u{fffd} \u{ffff} \u{d7ff}".to_owned(),
        "水杉输入法 e\u{301} — ½".to_owned(),
    ]
}

fn map_keys() -> Vec<&'static str> {
    vec![
        "",
        "a",
        "B",
        "b",
        "aa",
        "a\u{0}",
        "a b",
        "Z",
        "_",
        "10",
        "9",
        "é",
        "\u{e000}",
        "\u{ff01}",
        "\u{1f600}",
        "水",
        "\"q\"",
        "line\nbreak",
        "\u{2028}",
        "<tag>",
    ]
}

#[derive(Serialize)]
struct Integers {
    u64_max: u64,
    above_2_53: u64,
    i64_min: i64,
    i64_max: i64,
    negative: i32,
    byte: u8,
    short: i16,
    zero: u16,
    size: usize,
}

#[derive(Serialize)]
struct IntegerKeys {
    unsigned: BTreeMap<u32, bool>,
    signed: BTreeMap<i64, String>,
    wide: BTreeMap<u64, u8>,
}

#[derive(Serialize)]
#[serde(rename_all = "snake_case")]
enum Mode {
    DarkMode,
    Light,
}

#[derive(Serialize)]
struct Inner {
    b: f64,
    a: Vec<i32>,
}

#[derive(Serialize)]
struct Empty {}

/// Field order is declaration order, not alphabetical: Go has to keep it.
#[derive(Serialize)]
struct Ordered {
    zeta: u32,
    alpha: String,
    #[serde(rename = "Mixed-Case")]
    mixed_case: bool,
    nested: Inner,
    absent: Option<u32>,
    present: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    skipped: Option<u32>,
    mode: Mode,
    modes: Vec<Mode>,
    bytes: Vec<u8>,
    fixed: [u8; 4],
    empty_list: Vec<u32>,
    empty_map: BTreeMap<String, u32>,
    empty_struct: Empty,
    inners: Vec<Inner>,
    one: f64,
    small: f32,
    values: Vec<AccountPreferenceValue>,
    text: String,
}

fn ordered() -> Ordered {
    Ordered {
        zeta: 26,
        alpha: "first <in> the alphabet & last".to_owned(),
        mixed_case: true,
        nested: Inner {
            b: 1e21,
            a: vec![3, -1, 2],
        },
        absent: None,
        present: Some("\u{2028}".to_owned()),
        skipped: None,
        mode: Mode::DarkMode,
        modes: vec![Mode::Light, Mode::DarkMode],
        bytes: vec![0, 1, 127, 128, 255],
        fixed: [222, 173, 190, 239],
        empty_list: Vec::new(),
        empty_map: BTreeMap::new(),
        empty_struct: Empty {},
        inners: vec![
            Inner {
                b: 0.1,
                a: Vec::new(),
            },
            Inner {
                b: -0.0,
                a: vec![i32::MIN, i32::MAX],
            },
        ],
        one: 1.0,
        small: 0.1,
        values: vec![
            AccountPreferenceValue::Boolean(true),
            AccountPreferenceValue::Integer(-3),
            AccountPreferenceValue::Number(1.0),
            AccountPreferenceValue::String("x".to_owned()),
        ],
        text: "tab\there".to_owned(),
    }
}

fn nested_value() -> Value {
    json!({
        "z": [1, -2, u64::MAX, i64::MIN, 0.5, 1.0, -0.0, 1e300, 1e21, 1e-7, null, true, false],
        "a": {
            "y": {},
            "x": [],
            "w": [{}],
            "v": [[]],
            "u": {"t": {"s": [1, [2, [3, {}]]]}}
        },
        "m": "multi\nline\t\"quoted\" <b>&</b> \u{2028}",
        "": "empty key",
        "nums": {"10": 10, "9": 9, "-1": -1}
    })
}

/// `crates/client-services/src/account/cloud_sync/policy.rs` `value_digest`: SHA-256 of `serde_json::to_vec` of one value. That crate depends on this one, so the digest is spelled out here rather than called.
fn value_digest_inputs() -> Vec<(AccountPreferenceValue, Value)> {
    let number = |value: f64| {
        (
            AccountPreferenceValue::Number(value),
            json!({"number_bits": format!("{:016x}", value.to_bits())}),
        )
    };
    let integer = |value: i64| {
        (
            AccountPreferenceValue::Integer(value),
            json!({"integer": value.to_string()}),
        )
    };
    let text = |value: &str| {
        (
            AccountPreferenceValue::String(value.to_owned()),
            json!({"string_code_points": code_points(value)}),
        )
    };
    vec![
        (
            AccountPreferenceValue::Boolean(true),
            json!({"boolean": true}),
        ),
        (
            AccountPreferenceValue::Boolean(false),
            json!({"boolean": false}),
        ),
        integer(0),
        integer(-3),
        integer(18),
        integer(i64::MAX),
        integer(i64::MIN),
        number(0.1),
        number(1.0),
        number(-0.0),
        number(1e21),
        number(1e-7),
        number(123.456),
        number(f64::MAX),
        text(""),
        text("<>&\u{2028}\u{2029}\u{1f600}\n\"\\"),
        text("水杉"),
    ]
}

const RESOURCE_LOCKS: [(&str, &str, &str); 6] = [
    (
        "desktop-dictionary",
        "resources/desktop-dictionary.lock.json",
        include_str!("../../../resources/desktop-dictionary.lock.json"),
    ),
    (
        "pinyin",
        "resources/editions/pinyin.lock.json",
        include_str!("../../../resources/editions/pinyin.lock.json"),
    ),
    (
        "wubi",
        "resources/editions/wubi.lock.json",
        include_str!("../../../resources/editions/wubi.lock.json"),
    ),
    (
        "japanese",
        "resources/editions/japanese.lock.json",
        include_str!("../../../resources/editions/japanese.lock.json"),
    ),
    (
        "vietnamese",
        "resources/editions/vietnamese.lock.json",
        include_str!("../../../resources/editions/vietnamese.lock.json"),
    ),
    (
        "tibetan",
        "resources/editions/tibetan.lock.json",
        include_str!("../../../resources/editions/tibetan.lock.json"),
    ),
];

const RELEASED_PREFERENCES: [(&str, &str); 6] = [
    (
        "android-v0.6.0",
        include_str!("fixtures/released-preferences/android-v0.6.0.json"),
    ),
    (
        "harmony-v0.3.0-beta",
        include_str!("fixtures/released-preferences/harmony-v0.3.0-beta.json"),
    ),
    (
        "ios-v0.52.0",
        include_str!("fixtures/released-preferences/ios-v0.52.0.json"),
    ),
    (
        "linux-v0.14.0",
        include_str!("fixtures/released-preferences/linux-v0.14.0.json"),
    ),
    (
        "macos-v0.55.0",
        include_str!("fixtures/released-preferences/macos-v0.55.0.json"),
    ),
    (
        "windows7-v0.3.0",
        include_str!("fixtures/released-preferences/windows7-v0.3.0.json"),
    ),
];

fn encoded_cases() -> Vec<Encoded> {
    let mut cases = Vec::new();

    let texts = strings();
    cases.push(Encoded::new(
        "strings",
        json!({"code_points": texts.iter().map(|text| code_points(text)).collect::<Vec<_>>()}),
        &texts,
    ));

    let edges = edge_f64();
    cases.push(Encoded::new("f64-edges", f64_bits(&edges), &edges));
    let random = random_f64();
    cases.push(Encoded::new("f64-random", f64_bits(&random), &random));
    let edges = edge_f32();
    cases.push(Encoded::new("f32-edges", f32_bits(&edges), &edges));
    let random = random_f32();
    cases.push(Encoded::new("f32-random", f32_bits(&random), &random));

    cases.push(Encoded::new(
        "integers",
        Value::Null,
        &Integers {
            u64_max: u64::MAX,
            above_2_53: (1 << 53) + 1,
            i64_min: i64::MIN,
            i64_max: i64::MAX,
            negative: -42,
            byte: 255,
            short: -32768,
            zero: 0,
            size: 1 << 40,
        },
    ));

    let keys = map_keys();
    let map: BTreeMap<String, u32> = keys
        .iter()
        .enumerate()
        .map(|(index, key)| ((*key).to_owned(), index as u32))
        .collect();
    cases.push(Encoded::new(
        "map-keys",
        json!({"keys": keys.iter().map(|key| code_points(key)).collect::<Vec<_>>()}),
        &map,
    ));

    cases.push(Encoded::new(
        "map-integer-keys",
        Value::Null,
        &IntegerKeys {
            unsigned: [
                (1, true),
                (2, false),
                (9, true),
                (10, false),
                (100, true),
                (0, false),
                (u32::MAX, true),
            ]
            .into_iter()
            .collect(),
            signed: [
                (-10, "minus ten"),
                (-2, "minus two"),
                (3, "three"),
                (0, "zero"),
                (i64::MIN, "min"),
                (i64::MAX, "max"),
            ]
            .into_iter()
            .map(|(key, value)| (key, value.to_owned()))
            .collect(),
            wide: [(u64::MAX, 1), (7, 2)].into_iter().collect(),
        },
    ));

    cases.push(Encoded::new("struct-order", Value::Null, &ordered()));
    cases.push(Encoded::new("nested-value", Value::Null, &nested_value()));

    for (index, (value, input)) in value_digest_inputs().into_iter().enumerate() {
        cases.push(Encoded::new(
            format!("value-digest-{index:02}"),
            input,
            &value,
        ));
    }

    for (id, path, lock) in RESOURCE_LOCKS {
        let set: ResourceSet = serde_json::from_str(lock).unwrap();
        let mut variants = vec![(format!("resource-set-{id}"), Vec::new())];
        if id == "desktop-dictionary" {
            // The subsets a release package without the on-demand files actually ships (`ResourceSet::as_shipped_in_groups`); their generations name the installed directories too.
            let japanese: Vec<&str> = ON_DEMAND_JAPANESE_ARTIFACTS.to_vec();
            let wubi: Vec<&str> = ON_DEMAND_WUBI_ARTIFACTS.to_vec();
            let both: Vec<&str> = japanese.iter().chain(&wubi).copied().collect();
            variants.push((format!("resource-set-{id}-without-japanese"), japanese));
            variants.push((format!("resource-set-{id}-without-wubi"), wubi));
            variants.push((format!("resource-set-{id}-without-japanese-and-wubi"), both));
        }
        for (name, without) in variants {
            let subset = set.without(&without);
            let case = Encoded::new(name, json!({"lock": path, "without": without}), &subset);
            assert_eq!(
                subset.generation().unwrap(),
                sha256_hex(&case.compact),
                "{}: ResourceSet::generation is the SHA-256 of to_vec",
                case.name
            );
            cases.push(case);
        }
    }

    for (release, document) in RELEASED_PREFERENCES {
        let value: Value = serde_json::from_str(document).unwrap();
        cases.push(Encoded::new(
            format!("preferences-{release}"),
            json!({"fixture": format!("crates/client-core/tests/fixtures/released-preferences/{release}.json")}),
            &value,
        ));

        // What today's writer puts on disk after loading that document and changing one setting: `document_for_disk` goes through `serde_json::Value`, so the file is the pretty form of a key-sorted value, and decoding it generically and writing it pretty again gives the same bytes.
        let directory = tempfile::tempdir().unwrap();
        let store = PreferencesStore::new(directory.path());
        let file = directory.path().join("preferences.json");
        fs::write(&file, document).unwrap();
        let loaded = store.load().unwrap();
        let mut changed = loaded.preferences.clone();
        changed.candidate_page_size = 7;
        store.save(loaded.revision, changed).unwrap();
        let saved = fs::read(&file).unwrap();
        let reparsed: Value = serde_json::from_slice(&saved).unwrap();
        assert_eq!(
            serde_json::to_vec_pretty(&reparsed).unwrap(),
            saved,
            "{release}: the saved preferences file is the pretty form of its own value"
        );
        let mut case = Encoded::new(
            format!("preferences-{release}-saved"),
            Value::Null,
            &reparsed,
        );
        case.input = json!({"document": case.pretty_file()});
        cases.push(case);
    }

    let names: BTreeSet<&str> = cases.iter().map(|case| case.name.as_str()).collect();
    assert_eq!(names.len(), cases.len(), "case names are unique");
    cases
}

// ---- decode inputs ----

#[derive(Serialize, Deserialize)]
struct Lenient {
    a: u32,
}

#[derive(Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
struct Strict {
    a: u32,
}

fn decode_all<T: DeserializeOwned + Serialize>(
    cases: &mut Vec<Decoded>,
    target: &'static str,
    documents: &[&[u8]],
) {
    for document in documents {
        cases.push(decode::<T>(target, document));
    }
}

fn nested(open: &str, close: &str, depth: usize) -> Vec<u8> {
    let mut document = open.repeat(depth);
    document.push_str(&close.repeat(depth));
    document.into_bytes()
}

fn nested_objects(depth: usize) -> Vec<u8> {
    let mut document = "{\"a\":".repeat(depth);
    document.push('1');
    document.push_str(&"}".repeat(depth));
    document.into_bytes()
}

fn decoded_cases() -> Vec<Decoded> {
    let mut cases = Vec::new();

    let value_literals: &[&[u8]] = &[
        b"null",
        b"true",
        b" \t\n\r1 \t\n\r",
        b"[1,]",
        b"{\"a\":1,}",
        b"[1 2]",
        b"{1:2}",
        b"{'a':1}",
        b"01",
        b"-01",
        b"1.",
        b".5",
        b"-",
        b"1e",
        b"1e+",
        b"+1",
        b"NaN",
        b"Infinity",
        b"-Infinity",
        b"\xef\xbb\xbf1",
        b"[1] x",
        b"",
        b" ",
        b"nul",
        b"\"\\/\"",
        b"\"\\u00e9\\u00E9\"",
        b"\"\\ud83d\\ude00\"",
        b"\"\\ud800\"",
        b"\"\\udc00\"",
        b"\"\\ud800\\u0041\"",
        b"\"\\ud800\\ud800\"",
        b"\"\x01\"",
        b"\"\t\"",
        b"\"\x7f\"",
        b"\"\xff\"",
        b"\"\xed\xa0\x80\"",
        b"\"\xc0\xaf\"",
        b"\"\\x\"",
        b"\"\\'\"",
        b"\"\\U0041\"",
        "\"\u{2028}<&>\"".as_bytes(),
        b"1e400",
        b"-1e400",
        b"1e-400",
        b"1e99999999999",
        b"0e99999999999",
        b"1e-99999999999",
        b"-0",
        b"-0.0",
        b"0e0",
        b"1E2",
        b"1e2",
        b"1.5e-7",
        b"0.1e1",
        b"18446744073709551615",
        b"18446744073709551616",
        b"-9223372036854775808",
        b"-9223372036854775809",
        b"123456789012345678901234567890",
        b"1234567890.12345678901234567890",
        b"{\"a\":1,\"a\":2}",
        b"{\"b\":{\"x\":1,\"x\":1}}",
        b"[{\"a\":1},{\"a\":2}]",
        b"{\"\":0}",
        b"{\"a\":1,\"A\":2}",
    ];
    let value_documents: Vec<Vec<u8>> = value_literals
        .iter()
        .map(|document| document.to_vec())
        .chain([126, 127, 128, 129].map(|depth| nested("[", "]", depth)))
        .chain([127, 128].map(nested_objects))
        .collect();
    for document in &value_documents {
        cases.push(decode::<Value>("value", document));
    }

    let mut rng = SplitMix(0x6d73_696d_6465_6331);
    let f64_literals: &[&[u8]] = &[
        b"1",
        b"-0",
        b"1.0",
        b"1e21",
        b"1e+21",
        b"0.1",
        b"5e-324",
        b"2e-324",
        b"3e-324",
        b"1.7976931348623157e308",
        b"1.7976931348623158e308",
        b"1.7976931348623159e308",
        b"4.9406564584124654e-324",
        b"2.2250738585072011e-308",
        b"2.2250738585072012e-308",
        b"9007199254740993",
        b"18446744073709551616",
        b"1e23",
        b"8.98846567431158e307",
        b"0.30000000000000004",
        b"123456789012345678901234567890",
        b"0.000000000000000000000000000001",
        b"null",
        b"\"1\"",
    ];
    let mut f64_documents: Vec<Vec<u8>> = f64_literals
        .iter()
        .map(|document| document.to_vec())
        .collect();
    // Shortest forms serde_json writes, read back: with serde_json's default number parser some of them do not come back as the same double.
    for _ in 0..400 {
        let value = f64::from_bits(rng.next());
        if value.is_finite() {
            f64_documents.push(serde_json::to_vec(&value).unwrap());
        }
    }
    // Seventeen significant digits and an exponent: the inputs where a parser that is not correctly rounded is most often off by one unit in the last place.
    for _ in 0..400 {
        let digits = rng.next() % 100_000_000_000_000_000;
        let exponent = (rng.next() % 600) as i64 - 300;
        f64_documents.push(format!("{digits}e{exponent}").into_bytes());
    }
    for document in &f64_documents {
        cases.push(decode::<f64>("f64", document));
    }

    let f32_literals: &[&[u8]] = &[
        b"0.1",
        b"16777217",
        b"3.4028235e38",
        b"3.4028236e38",
        b"1e39",
        b"1e-46",
        b"1.0000001",
        b"-0",
    ];
    let mut f32_documents: Vec<Vec<u8>> = f32_literals
        .iter()
        .map(|document| document.to_vec())
        .collect();
    for _ in 0..200 {
        let value = f32::from_bits(rng.next() as u32);
        if value.is_finite() {
            f32_documents.push(serde_json::to_vec(&value).unwrap());
        }
    }
    for document in &f32_documents {
        cases.push(decode::<f32>("f32", document));
    }

    decode_all::<u64>(
        &mut cases,
        "u64",
        &[
            b"0",
            b"18446744073709551615",
            b"18446744073709551616",
            b"-1",
            b"1.0",
            b"1e2",
            b"-0",
            b"007",
            b"null",
            b"\"1\"",
        ],
    );
    decode_all::<i64>(
        &mut cases,
        "i64",
        &[
            b"-9223372036854775808",
            b"9223372036854775807",
            b"9223372036854775808",
            b"-9223372036854775809",
            b"-0",
            b"1.5",
            b"-12",
        ],
    );
    decode_all::<u8>(&mut cases, "u8", &[b"255", b"256", b"-1", b"0"]);
    decode_all::<String>(
        &mut cases,
        "string",
        &[
            b"\"a\"",
            b"\"\\u0000\"",
            b"\"\\ud83d\\ude00\"",
            b"1",
            b"null",
        ],
    );
    decode_all::<Lenient>(
        &mut cases,
        "struct",
        &[
            b"{\"a\":1}",
            b"{\"a\":1,\"a\":2}",
            b"{\"a\":1,\"b\":2}",
            b"{\"a\":1,\"A\":2}",
            b"{\"b\":[1,2],\"a\":1,\"b\":3}",
        ],
    );
    decode_all::<Strict>(
        &mut cases,
        "strict_struct",
        &[
            b"{\"a\":1}",
            b"{\"a\":1,\"a\":2}",
            b"{\"a\":1,\"b\":2}",
            b"{\"a\":1,\"A\":2}",
        ],
    );
    decode_all::<BTreeMap<String, u32>>(
        &mut cases,
        "map",
        &[b"{}", b"{\"b\":1,\"a\":2}", b"{\"a\":1,\"a\":2}"],
    );
    cases
}

fn manifest(encoded: &[Encoded], decoded: &[Decoded]) -> Vec<u8> {
    let encode: Vec<Value> = encoded
        .iter()
        .map(|case| {
            json!({
                "name": case.name,
                "input": case.input,
                "compact": case.compact_file(),
                "pretty": case.pretty_file(),
                "compact_sha256": sha256_hex(&case.compact),
            })
        })
        .collect();
    let decode: Vec<Value> = decoded
        .iter()
        .enumerate()
        .map(|(index, case)| {
            let mut entry = json!({
                "name": format!("{}-{index:04}", case.target),
                "target": case.target,
            });
            match std::str::from_utf8(&case.document) {
                Ok(text) => entry["document"] = json!(text),
                Err(_) => entry["document_hex"] = json!(hex::encode(&case.document)),
            }
            match &case.outcome {
                Ok(result) => {
                    entry["ok"] = json!(true);
                    entry["result"] = json!(std::str::from_utf8(result).unwrap());
                }
                Err(error) => {
                    entry["ok"] = json!(false);
                    entry["error"] = json!(error);
                }
            }
            entry
        })
        .collect();
    let mut bytes = serde_json::to_vec_pretty(&json!({
        "description": "Written by crates/client-core/tests/serde_bytes_vectors.rs (MSIME_WRITE_VECTORS=1 rewrites it). encode: each case's compact file is serde_json::to_vec and its pretty file serde_json::to_vec_pretty of the value that input describes (null input: the value is spelled out in that test and in core/base/sjson's vector test); compact_sha256 is the SHA-256 of the compact file, which for resource-set-* is ResourceSet::generation and for value-digest-* is cloud_sync value_digest. decode: serde_json::from_slice of document (or document_hex) for target; ok cases carry serde_json::to_vec of the decoded value as result, failures carry serde_json's error text.",
        "encode": encode,
        "decode": decode,
    }))
    .unwrap();
    bytes.push(b'\n');
    bytes
}

#[test]
fn serde_bytes_vectors() {
    let directory = vectors_dir();
    let encoded = encoded_cases();
    let decoded = decoded_cases();
    let mut files: BTreeMap<String, Vec<u8>> = BTreeMap::new();
    for case in &encoded {
        files.insert(case.compact_file(), case.compact.clone());
        files.insert(case.pretty_file(), case.pretty.clone());
    }
    files.insert(MANIFEST.to_owned(), manifest(&encoded, &decoded));

    if std::env::var(WRITE_ENV).as_deref() == Ok("1") {
        fs::create_dir_all(&directory).unwrap();
        for entry in fs::read_dir(&directory).unwrap() {
            let path = entry.unwrap().path();
            if path
                .extension()
                .is_some_and(|extension| extension == "json")
            {
                fs::remove_file(path).unwrap();
            }
        }
        for (name, bytes) in &files {
            fs::write(directory.join(name), bytes).unwrap();
        }
        return;
    }

    let on_disk: BTreeSet<String> = fs::read_dir(&directory)
        .unwrap_or_else(|error| panic!("{}: {error}; run with {WRITE_ENV}=1", directory.display()))
        .map(|entry| entry.unwrap().file_name().into_string().unwrap())
        .collect();
    let expected: BTreeSet<String> = files.keys().cloned().collect();
    assert_eq!(
        on_disk,
        expected,
        "the files in {} are not the ones this test writes; run with {WRITE_ENV}=1",
        directory.display()
    );
    for (name, bytes) in &files {
        let committed = fs::read(directory.join(name)).unwrap();
        assert!(
            committed == *bytes,
            "{name} differs from what this serde_json writes; run with {WRITE_ENV}=1 and review the diff"
        );
    }
}
