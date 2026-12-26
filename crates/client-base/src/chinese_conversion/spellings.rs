use super::{
    convert_pass, convert_to_traditional, simplified_tables, tables, Table, TraditionalVariant,
    ST_CHARACTERS,
};
use std::collections::HashMap;
use std::sync::OnceLock;

const HK_VARIANTS: &str = include_str!(concat!(env!("MSIME_OPENCC_DIR"), "/HKVariants.txt"));

pub fn traditional_spellings(word: &str, variant: TraditionalVariant) -> Vec<String> {
    let standard = convert_to_traditional(word, TraditionalVariant::Standard);
    let taiwan = convert_to_traditional(word, TraditionalVariant::Taiwan);
    let hong_kong = hong_kong_variants(&standard);
    let mut spellings = vec![convert_to_traditional(word, variant)];
    let mut add = |spelling: String| {
        if !spelling.is_empty() && !spellings.contains(&spelling) {
            spellings.push(spelling);
        }
    };
    add(taiwan);
    add(hong_kong);
    add(standard);
    let character = convert_pass(word, |rest| tables().normalization.longest_prefix(rest));
    if let Some(values) = character_values().get(&*character) {
        for value in values.split_whitespace() {
            if value == character || !is_independent_simplified_character(value) {
                add(value.to_owned());
            }
        }
    }
    spellings
}

pub fn is_simplified_spelling(text: &str) -> bool {
    let characters = &simplified_tables().characters;
    text.chars().all(|character| {
        let mut buffer = [0_u8; 4];
        let key: &str = character.encode_utf8(&mut buffer);
        characters
            .entries
            .get(key)
            .is_none_or(|value| *value == key)
    })
}

pub fn preferred_simplified_character(spelling: &str) -> &str {
    simplified_tables()
        .characters
        .entries
        .get(spelling)
        .copied()
        .unwrap_or(spelling)
}

fn is_independent_simplified_character(character: &str) -> bool {
    simplified_tables().characters.entries.get(character) == Some(&character)
}

fn hong_kong_variants(standard: &str) -> String {
    static TABLE: OnceLock<Table> = OnceLock::new();
    let table = TABLE.get_or_init(|| Table::parse(&[HK_VARIANTS]));
    convert_pass(standard, |rest| table.longest_prefix(rest)).into_owned()
}

fn character_values() -> &'static HashMap<&'static str, &'static str> {
    static VALUES: OnceLock<HashMap<&'static str, &'static str>> = OnceLock::new();
    VALUES.get_or_init(|| {
        ST_CHARACTERS
            .lines()
            .filter(|line| !line.starts_with('#'))
            .filter_map(|line| line.split_once('\t'))
            .collect()
    })
}
