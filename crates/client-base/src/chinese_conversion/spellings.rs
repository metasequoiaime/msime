use super::{
    convert_pass, convert_to_traditional, simplified_tables, tables, Table, TraditionalVariant,
    ST_CHARACTERS, TW_VARIANTS,
};
use std::collections::HashMap;
use std::sync::OnceLock;

const HK_VARIANTS: &str = include_str!(concat!(env!("MSIME_OPENCC_DIR"), "/HKVariants.txt"));

pub fn traditional_spellings(word: &str, variant: TraditionalVariant) -> Vec<String> {
    let standard = convert_to_traditional(word, TraditionalVariant::Standard);
    let taiwan = convert_to_traditional(word, TraditionalVariant::Taiwan);
    let hong_kong = hong_kong_variants(&standard);
    let mut spellings = vec![convert_to_traditional(word, variant)];
    for spelling in [taiwan, hong_kong, standard] {
        add(&mut spellings, spelling);
    }
    let character = convert_pass(word, |rest| tables().normalization.longest_prefix(rest));
    if let Some(values) = character_values().get(&*character) {
        add_characters(&mut spellings, &character, values);
    }
    if character.chars().count() == 1 {
        for index in 0..spellings.len() {
            for table in regional_values() {
                if let Some(values) = table.get(spellings[index].as_str()) {
                    add_characters(&mut spellings, &character, values);
                }
            }
        }
    }
    spellings
}

fn add(spellings: &mut Vec<String>, spelling: String) {
    if !spelling.is_empty() && !spellings.contains(&spelling) {
        spellings.push(spelling);
    }
}

fn add_characters(spellings: &mut Vec<String>, character: &str, values: &str) {
    for value in values.split_whitespace() {
        if value == character || !is_independent_simplified_character(value) {
            add(spellings, value.to_owned());
        }
    }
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
    VALUES.get_or_init(|| value_lists(ST_CHARACTERS))
}

fn regional_values() -> &'static [HashMap<&'static str, &'static str>; 2] {
    static VALUES: OnceLock<[HashMap<&'static str, &'static str>; 2]> = OnceLock::new();
    VALUES.get_or_init(|| [value_lists(TW_VARIANTS), value_lists(HK_VARIANTS)])
}

fn value_lists(source: &'static str) -> HashMap<&'static str, &'static str> {
    source
        .lines()
        .filter(|line| !line.starts_with('#'))
        .filter_map(|line| line.split_once('\t'))
        .collect()
}
