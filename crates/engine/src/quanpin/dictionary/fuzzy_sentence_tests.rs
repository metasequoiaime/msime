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

#[test]
fn fuzzy_sentence_does_not_reuse_literal_beam_prefix_after_whole_word_query() {
    let fixture = Fixture::new();
    fixture
        .insert("xin", "新", 1_000)
        .insert("xing", "星", 10_000)
        .insert("qi", "奇", 1_000)
        .insert("yi", "一", 1_000)
        .insert("si", "四", 10_000)
        .insert("xin'qi", "新奇", 100)
        .insert("xing'qi", "星期", 10_000)
        .insert("xing'qi'yi", "星期一", 10_000);
    let options = FuzzyPinyinOptions {
        rules: fuzzy_rule::IN_ING,
    };

    let mut cold = QuanpinDictionary::new(&fixture.paths);
    let cold_rows = cold.query("xinqisi", "xin'qi'si", 0, options);

    let mut warmed = QuanpinDictionary::new(&fixture.paths);
    // 先查已有模糊整词「星期一」的输入，走字面词格并写入前缀束缓存。
    let whole_word_rows = warmed.query("xinqiyi", "xin'qi'yi", 0, options);
    assert!(whole_word_rows.iter().any(|row| row.word == "星期一"));
    // 再查需要展开模糊跨度的输入，不能复用字面图的前缀束。
    let warmed_rows = warmed.query("xinqisi", "xin'qi'si", 0, options);

    let cold_words: Vec<&str> = cold_rows.iter().map(|row| row.word.as_str()).collect();
    let warmed_words: Vec<&str> = warmed_rows.iter().map(|row| row.word.as_str()).collect();
    assert_eq!(warmed_words, cold_words);
    let sentence = warmed_rows
        .iter()
        .find(|row| row.word == "星期四")
        .expect("先查字面词格输入后，模糊整句仍须命中");
    assert!(sentence.fuzzy);
    assert_eq!(sentence.canonical_pinyin, "xing'qi'si");
}

#[test]
fn literal_sentence_keeps_lead_over_lower_scoring_fuzzy_sentence() {
    let fixture = Fixture::new();
    fixture
        .insert("xin'shi", "新事", 10_000)
        .insert("xing'shi", "形势", 100)
        .insert("jie", "界", 10_000);
    let mut dictionary = QuanpinDictionary::new(&fixture.paths);
    // 开启多条整句备选，使高分字面整句与低分模糊整句同时输出，覆盖替补整句让位逻辑。
    dictionary.set_sentence_alternatives(true);
    let rows = dictionary.query(
        "xinshijie",
        "xin'shi'jie",
        0,
        FuzzyPinyinOptions {
            rules: fuzzy_rule::IN_ING,
        },
    );
    assert_eq!(rows[0].word, "新事界");
    assert!(!rows[0].fuzzy);
    let fuzzy_sentence = rows
        .iter()
        .find(|row| row.word == "形势界")
        .expect("较低权重的模糊整句仍应保留在候选中");
    assert!(fuzzy_sentence.fuzzy);
}
