//! The method table and the exports agree, checked by text the way `the_c_header_and_the_rust_exports_agree` checks the header: every Rust export, plus `call`, is either a row of `table.rs` or on an excluded list, never both. Names are compared rather than compiled rows, so the check covers every target from any one of them, and no count is written down anywhere.

use super::table::{EXCLUDED_LISTS, TABLE};
use std::collections::BTreeSet;
use std::path::Path;

// 这些 dispatcher 行保留 wire 行为，但对应的 C 导出已经由 Go 路由接管或被收窄为 crate 内部函数。
const DISPATCH_ONLY: &[&str] = &[
    "ai_skin_job",
    "community_skin_install",
    "local_translation",
    "resolve_font_families",
    "voice_capture",
];

// Spelled in two halves so that this file does not match the markers it looks for.
const EXPORT_MARKER: &str = concat!("#[no_", "mangle]");
const EXPORT_FN: &str = concat!("fn ", "msime_", "client_");
const ROW_MARKER: &str = concat!("Row { ", "name: \"");
const TABLE_SOURCE: &str = include_str!("table.rs");
const HEADER: &str = include_str!("../../include/msime_client.h");

/// Every `.rs` file under `src`, except the crate's test file and this one, whose literals would match.
fn sources() -> String {
    fn read_all(directory: &Path, into: &mut String) {
        for entry in std::fs::read_dir(directory).expect("source directory") {
            let path = entry.expect("entry").path();
            if path.is_dir() {
                read_all(&path, into);
            } else if path.extension().is_some_and(|extension| extension == "rs")
                && !path.ends_with("src/tests.rs")
                && !path.ends_with("dispatch/parity.rs")
            {
                into.push_str(&std::fs::read_to_string(&path).expect("source"));
            }
        }
    }
    let mut sources = String::new();
    read_all(Path::new("src"), &mut sources);
    sources
}

fn identifier(text: &str) -> &str {
    text.split(|c: char| !c.is_ascii_alphanumeric() && c != '_')
        .next()
        .unwrap_or_default()
}

/// Each export's name without the `msime_client_` prefix, and the text right after its opening parenthesis.
fn exports(sources: &str) -> Vec<(String, String)> {
    sources
        .split(EXPORT_MARKER)
        .skip(1)
        .filter_map(|block| {
            let start = block.find(EXPORT_FN)? + EXPORT_FN.len();
            let name = identifier(&block[start..]).to_owned();
            let parameters = block[start + name.len()..]
                .trim_start()
                .strip_prefix('(')?
                .trim_start()
                .to_owned();
            Some((name, parameters))
        })
        .collect()
}

/// The names of the rows written in the table, whatever target they compile for.
fn table_names() -> Vec<String> {
    let start = TABLE_SOURCE
        .find("// ---- builtin table ----")
        .expect("table start");
    let end = TABLE_SOURCE
        .find("// ---- end builtin table ----")
        .expect("table end");
    TABLE_SOURCE[start..end]
        .match_indices(ROW_MARKER)
        .map(|(at, _)| {
            let rest = &TABLE_SOURCE[start + at + ROW_MARKER.len()..];
            rest[..rest.find('"').expect("closing quote")].to_owned()
        })
        .collect()
}

fn excluded_names() -> Vec<&'static str> {
    EXCLUDED_LISTS
        .iter()
        .flat_map(|list| list.iter().copied())
        .collect()
}

#[test]
fn every_export_is_a_row_or_excluded_and_never_both() {
    let sources = sources();
    let mut exported: BTreeSet<String> = exports(&sources)
        .into_iter()
        .map(|(name, _)| name)
        .collect();
    assert!(exported.contains("call"), "msime_client_call is an export");
    exported.insert("call".into());

    let rows = table_names();
    let row_set: BTreeSet<String> = rows.iter().cloned().collect();
    assert_eq!(row_set.len(), rows.len(), "a row is written twice");
    let excluded = excluded_names();
    let excluded_set: BTreeSet<String> = excluded.iter().map(|name| (*name).to_owned()).collect();
    assert_eq!(
        excluded_set.len(),
        excluded.len(),
        "a name is excluded twice"
    );

    let both: Vec<_> = row_set.intersection(&excluded_set).collect();
    assert!(both.is_empty(), "both a row and excluded: {both:?}");
    let covered: BTreeSet<String> = row_set.union(&excluded_set).cloned().collect();
    let uncovered: Vec<_> = exported.difference(&covered).collect();
    assert!(
        uncovered.is_empty(),
        "exported but neither a row nor excluded: {uncovered:?}"
    );
    let stale: Vec<_> = covered
        .difference(&exported)
        .filter(|name| !DISPATCH_ONLY.contains(&name.as_str()))
        .collect();
    assert!(
        stale.is_empty(),
        "a row or exclusion names no export: {stale:?}"
    );
}

#[test]
fn every_export_taking_a_session_handle_is_excluded() {
    let excluded = excluded_names();
    let handle_first: Vec<String> = exports(&sources())
        .into_iter()
        .filter(|(_, parameters)| {
            parameters.starts_with("handle: u64") || parameters.starts_with("session: u64")
        })
        .map(|(name, _)| name)
        .collect();
    assert!(!handle_first.is_empty());
    let reachable: Vec<_> = handle_first
        .iter()
        .filter(|name| !excluded.contains(&name.as_str()))
        .collect();
    assert!(
        reachable.is_empty(),
        "session exports in the table: {reachable:?}"
    );
}

#[test]
fn compiled_rows_are_written_rows() {
    let written = table_names();
    let mut seen = BTreeSet::new();
    for row in TABLE {
        assert!(written.iter().any(|name| name == row.name), "{}", row.name);
        assert!(seen.insert(row.name), "{} compiled twice", row.name);
    }
}

#[test]
fn row_arguments_are_the_c_parameter_names() {
    for row in TABLE {
        if DISPATCH_ONLY.contains(&row.name) {
            continue;
        }
        // The declaration rather than the first mention: the comments name exports too.
        let (at, declaration) = ["char *", "int32_t ", "void "]
            .iter()
            .find_map(|returns| {
                let declaration = format!("{returns}msime_client_{}(", row.name);
                HEADER.find(&declaration).map(|at| (at, declaration))
            })
            .unwrap_or_else(|| panic!("{} is declared", row.name));
        let start = at + declaration.len();
        let parameters = &HEADER[start..start + HEADER[start..].find(')').expect("closing paren")];
        let names: Vec<&str> = parameters
            .split(',')
            .filter_map(|parameter| parameter.trim().rsplit([' ', '*']).next())
            .collect();
        for (name, _) in row.args {
            assert!(
                names.contains(name),
                "{}: {name} is not a parameter of {parameters:?}",
                row.name
            );
        }
    }
}
