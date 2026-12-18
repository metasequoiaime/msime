use std::sync::Arc;

use super::*;
use crate::ordering::{SentenceScorer, SentenceScorerHandle};
use crate::quanpin::fixture::Fixture;
use crate::types::SchemeType;
use crate::{Command, Session, SessionOptions};

#[test]
fn completing_the_tail_keeps_a_sentence_with_one_middle_initial() {
    let fixture = Fixture::new();
    fixture
        .insert("wo'jin'tian", "我今天", 9000)
        .insert("kai'hui", "开会", 8000)
        .insert("kai'hu", "开户", 100)
        .insert("wo'jing", "我竟", 500)
        .insert("wo'xiang'qu", "我想去", 9000)
        .insert("bei'jing", "北京", 8000);
    for types in [0, crate::types::request_autocorrect_mask(true, true)] {
        for (start, end, reading, expected) in [
            ("wojintkaih", "ui", "wo'jin't'kai'hui", "我今天开会"),
            ("woxiangqbeij", "ing", "wo'xiang'q'bei'jing", "我想去北京"),
        ] {
            let mut options = SessionOptions::new(fixture.paths.clone());
            options.learning = false;
            options.personal_context = false;
            options.autocorrect_types = types;
            let mut session = Session::new(options).unwrap();
            for byte in start.bytes() {
                session.character(byte, false);
            }
            assert_eq!(session.snapshot().candidates[0].word, expected);
            for byte in end.bytes() {
                session.character(byte, false);
                let view = session.display_snapshot();
                let seat = view
                    .candidates
                    .iter()
                    .position(|row| row.word == expected)
                    .unwrap();
                assert!(seat < 7 && view.candidate_answers_key[seat]);
                if view.editing_text == "wojintkaihu" {
                    assert_eq!(view.candidates[0].word, "我今天开户");
                    assert_eq!(
                        view.candidates[seat].canonical_pinyin,
                        "wo'jin'tian'kai'hui"
                    );
                }
            }
            for retype in [false, true] {
                if retype {
                    session.command(Command::Backspace);
                    session.character(end.as_bytes()[end.len() - 1], false);
                }
                let view = session.display_snapshot();
                assert_eq!(view.candidates[0].word, expected, "{start}{end}, {types}");
                assert_eq!(view.preedit, reading);
                assert!(view.candidate_answers_key[0]);
            }
            assert_eq!(session.select(0).commit.as_deref(), Some(expected));
            assert!(session.snapshot().editing_text.is_empty());
        }
    }
}

fn long_sentence_fixture() -> Fixture {
    let fixture = Fixture::new();
    for (key, word, weight) in [
        ("gan", "感", 500),
        ("gan", "干", 400),
        ("jue", "觉", 500),
        ("jue", "决", 300),
        ("gan'jue", "感觉", 9000),
        ("gan'jue", "肝厥", 100),
        ("hou", "后", 600),
        ("mian", "面", 600),
        ("hou'mian", "后面", 8000),
        ("hou'mian", "厚棉", 200),
        ("de", "的", 9500),
        ("de", "得", 300),
        ("ci", "词", 700),
        ("hui", "汇", 700),
        ("ci'hui", "词汇", 7500),
        ("yi", "一", 800),
        ("zhi", "直", 800),
        ("yi'zhi", "一直", 8500),
        ("shan", "闪", 600),
        ("shuo", "烁", 600),
        ("shan'shuo", "闪烁", 7000),
        ("ni", "你", 600),
        ("te", "特", 500),
        ("ke'ji", "科技", 7000),
        ("ni'hao", "你好", 9000),
    ] {
        fixture.insert(key, word, weight);
    }
    fixture
}

fn words(rows: &[WordItem]) -> Vec<&str> {
    rows.iter().map(|row| row.word.as_str()).collect()
}

fn decoded_cache_count(dictionary: &mut QuanpinDictionary) -> usize {
    let mut count = 0;
    dictionary.sentence_decode_cache.retain_mut(|_, _| {
        count += 1;
        true
    });
    count
}

/// 偏好指定整句的测试打分器，用来确认未完成尾音节复用束搜索模型的整句选择。
struct PreferSentence(&'static str);

impl SentenceScorer for PreferSentence {
    fn log_probabilities(&self, _context: &str, candidates: &[&str]) -> Vec<f32> {
        candidates
            .iter()
            .map(|text| {
                if self.0.starts_with(text) {
                    -0.1
                } else {
                    -10.0
                }
            })
            .collect()
    }
}

#[test]
fn typing_long_sentence_keeps_complete_prefix_sentence_on_unfinished_tail() {
    let fixture = long_sentence_fixture();
    let product = crate::types::request_autocorrect_mask(true, true);

    for cold in [false, true] {
        let mut dictionary = QuanpinDictionary::new(&fixture.paths);
        dictionary.set_sentence_alternatives(true);
        for (raw, expected_word, expected_pinyin) in [
            ("ganjuehoumiande", "感觉后面的", "gan'jue'hou'mian'de"),
            ("ganjuehoumiandec", "感觉后面的", "gan'jue'hou'mian'de"),
            ("gan'jue'hou'mian'de'c", "感觉后面的", "gan'jue'hou'mian'de"),
            (
                "ganjuehoumiandeci",
                "感觉后面的词",
                "gan'jue'hou'mian'de'ci",
            ),
            (
                "ganjuehoumiandecih",
                "感觉后面的词",
                "gan'jue'hou'mian'de'ci",
            ),
            (
                "ganjuehoumiandecihuiyizhish",
                "感觉后面的词汇一直",
                "gan'jue'hou'mian'de'ci'hui'yi'zhi",
            ),
            ("ganjuehoumiandego", "感觉后面的", "gan'jue'hou'mian'de"),
            ("ganjuehoube", "感觉后", "gan'jue'hou"),
        ] {
            if cold {
                dictionary.reset_cache();
            }
            let rows = dictionary.query(raw, "", product, FuzzyPinyinOptions::default());
            assert_eq!(
                rows[0].word,
                expected_word,
                "cold={cold}, raw={raw}, got={:?}",
                words(&rows)
            );
            assert_eq!(rows[0].source, CandidateSource::Generated, "raw={raw}");
            assert!(rows[0].sentence_association, "raw={raw}");
            assert_eq!(rows[0].pinyin, expected_pinyin, "raw={raw}");
            assert!(rows[0].corrected_from.is_empty(), "raw={raw}");
        }
    }

    // 关闭整句词网格时不再生成完整前缀整句，保持原短词前缀行为。
    let mut disabled = QuanpinDictionary::new(&fixture.paths);
    disabled.set_sentence_association(SentenceAssociationOptions {
        word_lattice: false,
        ..SentenceAssociationOptions::default()
    });
    let rows = disabled.query("ganjuehoumiandec", "", 0, FuzzyPinyinOptions::default());
    assert_eq!(rows[0].word, "感觉", "{:?}", words(&rows));
    assert!(!rows
        .iter()
        .any(|row| row.source == CandidateSource::Generated));
}

#[test]
fn full_span_dictionary_hit_still_leads_retained_prefix_sentence() {
    let fixture = long_sentence_fixture();
    fixture.insert("ni'hao'ke'ji'qing", "你好科技清", 500);
    let mut dictionary = QuanpinDictionary::new(&fixture.paths);
    dictionary.set_sentence_alternatives(true);

    let rows = dictionary.query("nihaokejiq", "", 0, FuzzyPinyinOptions::default());
    assert_eq!(rows[0].word, "你好科技清", "{:?}", words(&rows));
    assert_eq!(rows[0].source, CandidateSource::Database);
    let prefix = rows
        .iter()
        .find(|row| row.word == "你好科技")
        .expect("完整前缀整句应保留在整段词条之后");
    assert_eq!(prefix.source, CandidateSource::Generated);
    assert_eq!(prefix.pinyin, "ni'hao'ke'ji");
    assert_eq!(rows.iter().filter(|row| row.word == "你好科技").count(), 1);
}

#[test]
fn pooled_prefix_sentences_stay_bounded_and_reuse_beam_model_decode() {
    let fixture = long_sentence_fixture();
    // 准备足够的同音读法，确保整句池大于 3 时确实会产生多条长句读法。
    for (key, word, weight) in [
        ("gan", "甘", 350),
        ("jue", "爵", 250),
        ("hou", "候", 500),
        ("mian", "免", 500),
    ] {
        fixture.insert(key, word, weight);
    }
    let mut dictionary = QuanpinDictionary::new(&fixture.paths);
    dictionary.set_sentence_alternatives(true);
    dictionary.set_sentence_pool(32);
    dictionary.set_sentence_scorer(&SentenceScorerHandle(Some(Arc::new(PreferSentence(
        "感觉厚棉",
    )))));

    let product = crate::types::request_autocorrect_mask(true, true);
    let complete = dictionary.query("ganjuehoumian", "", product, FuzzyPinyinOptions::default());
    assert_eq!(complete[0].word, "感觉厚棉", "{:?}", words(&complete));
    let cache_entries_before = decoded_cache_count(&mut dictionary);
    assert!(cache_entries_before > 0);

    let unfinished = dictionary.query("ganjuehoumiand", "", product, FuzzyPinyinOptions::default());
    assert_eq!(unfinished[0].word, "感觉厚棉", "{:?}", words(&unfinished));
    assert_eq!(unfinished[0].pinyin, "gan'jue'hou'mian");
    let generated_count = unfinished
        .iter()
        .filter(|row| row.source == CandidateSource::Generated && row.pinyin == "gan'jue'hou'mian")
        .count();
    assert!(
        (1..=3).contains(&generated_count),
        "完整前缀整句应受首页名额约束，不应把整句池铺满候选表：{generated_count}"
    );
    // 复用了上一步 `typo_eligible = true` 的解码缓存，不应额外新增缓存项。
    assert_eq!(decoded_cache_count(&mut dictionary), cache_entries_before);
}

#[test]
fn two_syllable_prefix_keeps_one_sentence_without_flooding_exact_hits() {
    let fixture = long_sentence_fixture();
    let mut dictionary = QuanpinDictionary::new(&fixture.paths);
    dictionary.set_sentence_alternatives(true);

    // `gan'jue` 已有精确词典命中「感觉」，两音节前缀至多留 1 条（即「感觉」本身，已去重），不插杂音同音整句。
    let exact = dictionary.query("ganjueh", "", 0, FuzzyPinyinOptions::default());
    assert_eq!(exact[0].word, "感觉", "{:?}", words(&exact));
    assert!(
        !exact
            .iter()
            .any(|row| row.source == CandidateSource::Generated),
        "已有精确两字词时不应插入额外两字整句：{:?}",
        words(&exact)
    );

    // `ni'te` 没有精确词典命中，保留 1 条两字整句「你特」，不退回单字「你」。
    let composed = dictionary.query("niteq", "", 0, FuzzyPinyinOptions::default());
    assert_eq!(composed[0].word, "你特", "{:?}", words(&composed));
    assert_eq!(composed[0].source, CandidateSource::Generated);
    assert_eq!(composed[0].pinyin, "ni'te");
}

#[test]
fn selecting_retained_prefix_sentence_in_session_preserves_unfinished_tail() {
    let fixture = long_sentence_fixture();
    for typed in ["ganjuehoumiandec", "gan'jue'hou'mian'de'c"] {
        let mut options = SessionOptions::new(fixture.paths.clone());
        options.scheme = SchemeType::Quanpin;
        options.learning = false;
        options.personal_context = false;
        let mut session = Session::new(options).unwrap();
        for byte in typed.bytes() {
            session.character(byte, false);
        }
        let snapshot = session.snapshot();
        assert_eq!(snapshot.candidates[0].word, "感觉后面的", "typed={typed}");
        assert_eq!(
            snapshot.candidates[0].source,
            CandidateSource::Generated,
            "typed={typed}"
        );
        assert!(
            !snapshot.candidate_answers_key[0],
            "前缀整句未覆盖尾部未完成字母，answers_key 应为 false"
        );
        let selected = session.select(0);
        assert_eq!(selected.diagnostic, None);
        assert_eq!(selected.commit.as_deref(), Some("感觉后面的"));
        assert_eq!(
            session.snapshot().editing_text,
            "c",
            "选中前缀整句后应保留未完成的尾字母：typed={typed}"
        );
    }
}
