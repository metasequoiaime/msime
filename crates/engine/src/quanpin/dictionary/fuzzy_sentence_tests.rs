use super::QuanpinDictionary;
use crate::quanpin::fixture::Fixture;
use crate::types::{fuzzy_rule, FuzzyPinyinOptions};

#[test]
fn fuzzy_phrase_in_a_longer_sentence_survives_cold_queries_and_rule_changes() {
    let fixture = Fixture::new();
    fixture
        .insert("xin'qi", "新奇", 1)
        .insert("xing'qi", "星期", 10_000)
        .insert("si", "四", 10_000);
    let mut dictionary = QuanpinDictionary::new(&fixture.paths);
    for rules in [
        fuzzy_rule::IN_ING,
        fuzzy_rule::IN_ING,
        0,
        fuzzy_rule::IN_ING,
    ] {
        let rows = dictionary.query("xinqisi", "xin'qi'si", 0, FuzzyPinyinOptions { rules });
        let sentence = rows.iter().find(|row| row.word == "星期四");
        if rules == 0 {
            assert!(sentence.is_none());
        } else {
            let row = sentence.expect("开启模糊音时，完整词和单字须能组成整句");
            assert!(row.fuzzy);
            assert_eq!(row.canonical_pinyin, "xing'qi'si");
        }
    }
}
