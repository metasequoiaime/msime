use super::{
    chinese_preferences, install_phrase_table, plugin_host, quick_phrase_candidates, read,
};
use crate::{msime_client_destroy, msime_client_focus};

const ROWS_PER_PACK: usize = 2_000;

fn synthetic_row(mut number: usize) -> (String, String) {
    let text = format!("合成短语{number}");
    let mut code = [b'a'; 4];
    for letter in code.iter_mut().rev() {
        *letter += (number % 26) as u8;
        number /= 26;
    }
    (String::from_utf8(code.to_vec()).unwrap(), text)
}

fn available_rows(pack_count: usize, rows: &[usize]) -> Vec<usize> {
    let dir = tempfile::tempdir().unwrap();
    let mut preferences = chinese_preferences();
    for pack in 0..pack_count {
        let id = format!("synthetic-{pack}");
        let first = pack * ROWS_PER_PACK + 1;
        let owned: Vec<_> = (first..first + ROWS_PER_PACK).map(synthetic_row).collect();
        let phrases: Vec<_> = owned
            .iter()
            .map(|(code, text)| (code.as_str(), text.as_str()))
            .collect();
        install_phrase_table(dir.path(), &id, &phrases);
        preferences.plugins.phrase_tables.push(id);
    }
    let handle = plugin_host(dir.path(), preferences);
    assert_eq!(read(msime_client_focus(handle, true))["ok"], true);
    let found = rows
        .iter()
        .copied()
        .filter(|&number| {
            let (code, text) = synthetic_row(number);
            quick_phrase_candidates(handle, code.as_bytes()) == [text]
        })
        .collect();
    assert_eq!(read(msime_client_destroy(handle))["ok"], true);
    found
}

#[test]
fn quick_phrase_capacity_keeps_the_reported_tail() {
    let expected = [8_192, 8_193, 10_000, 10_001, 12_000];
    assert_eq!(available_rows(6, &expected), expected);
}

#[test]
fn quick_phrase_capacity_covers_all_enabled_packs() {
    let expected = [30_000, 30_001, 32_000];
    assert_eq!(available_rows(16, &expected), expected);
}
