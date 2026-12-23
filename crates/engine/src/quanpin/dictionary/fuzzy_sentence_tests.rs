use super::QuanpinDictionary;
use crate::quanpin::fixture::Fixture;
use crate::types::{autocorrect_type, fuzzy_rule, FuzzyPinyinOptions};
use crate::{Session, SessionOptions};

#[test]
fn transposed_syllable_and_fuzzy_initial_can_match_one_word() {
    let fixture = Fixture::new();
    fixture
        .insert("liu'cheng", "流程", 9000)
        .insert("niu'cheng", "牛城", 500)
        .insert("hu'nan", "湖南", 8000)
        .insert("fu'nan", "呋喃", 500);
    let mut dictionary = QuanpinDictionary::new(&fixture.paths);
    for (raw, rule, exact, word, key) in [
        ("niuchneg", fuzzy_rule::N_L, "牛城", "流程", "liu'cheng"),
        ("funna", fuzzy_rule::F_H, "呋喃", "湖南", "hu'nan"),
    ] {
        let typo = autocorrect_type::TRANSPOSITION;
        for (types, rules) in [
            (typo, rule),
            (typo, rule),
            (typo, 0),
            (0, rule),
            (typo, rule),
        ] {
            let rows = dictionary.query(raw, "", types, FuzzyPinyinOptions { rules });
            let hits: Vec<_> = rows.iter().filter(|row| row.word == word).collect();
            if types == 0 || rules == 0 {
                assert!(hits.is_empty(), "{raw}: {hits:?}");
                continue;
            }
            assert_eq!(rows[0].word, exact);
            assert_eq!(hits.len(), 1, "{raw}");
            assert!(hits[0].fuzzy);
            assert_eq!(hits[0].canonical_pinyin, key);
            assert_eq!(hits[0].corrected_from, raw);
        }
        let mut options = SessionOptions::new(fixture.paths.clone());
        options.learning = false;
        options.autocorrect_types = typo;
        options.fuzzy_pinyin.rules = rule;
        let mut session = Session::new(options).unwrap();
        for byte in raw.bytes() {
            session.character(byte, false);
        }
        let view = session.snapshot();
        let seat = view
            .candidates
            .iter()
            .position(|row| row.word == word)
            .unwrap();
        assert!(view.candidate_answers_key[seat]);
        assert_eq!(session.select(seat).commit.as_deref(), Some(word));
        assert!(session.snapshot().editing_text.is_empty());
    }
}

/// #12303：漏字纠错也能把 `xinqisan` 拼成「星期三」，不能用这条纠错整句顶掉模糊音读到的词库整词。
#[test]
fn a_fuzzy_word_is_not_replaced_by_the_same_corrected_sentence() {
    let fixture = Fixture::new();
    fixture
        .insert("xing'qi'san", "星期三", 9000)
        .insert("xing'qi", "星期", 10_000)
        .insert("xin'qi", "新奇", 500)
        .insert("san", "三", 10_000);
    let mut dictionary = QuanpinDictionary::new(&fixture.paths);
    let rules = fuzzy_rule::IN_ING;
    for types in [
        0,
        autocorrect_type::DELETION,
        autocorrect_type::TRANSPOSITION | autocorrect_type::MISSING_OR_EXTRA,
        autocorrect_type::NEIGHBOR | autocorrect_type::MISSING_OR_EXTRA,
    ] {
        let rows = dictionary.query("xinqisan", "", types, FuzzyPinyinOptions { rules });
        let hits: Vec<_> = rows.iter().filter(|row| row.word == "星期三").collect();
        assert_eq!(hits.len(), 1, "{types}");
        assert!(hits[0].fuzzy && hits[0].source.is_dictionary(), "{types}");
        assert_eq!(hits[0].corrected_from, "", "{types}");
        assert_eq!(rows[0].word, "星期三", "{types}");
    }
    // 没开模糊音时纠错整句照旧给出，带着纠错标记。
    let rows = dictionary.query(
        "xinqisan",
        "",
        autocorrect_type::DELETION,
        FuzzyPinyinOptions { rules: 0 },
    );
    let row = rows.iter().find(|row| row.word == "星期三").unwrap();
    assert_eq!(row.corrected_from, "xinqisan");
}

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
    // 清空系列缓存，验证命中整句解码缓存时仍保留模糊标记。
    dictionary.series_cache.clear();
    let cached_rows = dictionary.query(
        "xinqisi",
        "xin'qi'si",
        0,
        FuzzyPinyinOptions {
            rules: fuzzy_rule::IN_ING,
        },
    );
    let cached_sentence = cached_rows
        .iter()
        .find(|row| row.word == "星期四")
        .expect("命中整句解码缓存时，模糊整句仍须出现");
    assert!(cached_sentence.fuzzy);
    assert_eq!(cached_sentence.canonical_pinyin, "xing'qi'si");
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
fn fuzzy_sentences_reuse_their_own_beam_prefix() {
    let fixture = Fixture::new();
    fixture
        .insert("xin", "新", 100)
        .insert("xing", "星", 10_000)
        .insert("qi", "奇", 100)
        .insert("xin'qi", "新奇", 100)
        .insert("xing'qi", "星期", 10_000)
        .insert("si", "四", 10_000)
        .insert("wu", "五", 10_000);
    let options = FuzzyPinyinOptions {
        rules: fuzzy_rule::IN_ING,
    };

    let mut warmed = QuanpinDictionary::new(&fixture.paths);
    let first = warmed.query("xin'qi'si", "xin'qi'si", 0, options);
    assert!(first.iter().any(|row| row.word == "星期四" && row.fuzzy));
    let reused_before = warmed.beam_prefixes.resumed;
    let second = warmed.query("xin'qi'wu", "xin'qi'wu", 0, options);
    assert!(second.iter().any(|row| row.word == "星期五" && row.fuzzy));
    assert!(warmed.beam_prefixes.resumed > reused_before);

    let mut fresh = QuanpinDictionary::new(&fixture.paths);
    assert_eq!(second, fresh.query("xin'qi'wu", "xin'qi'wu", 0, options));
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

#[test]
fn incomplete_segment_literal_sentences_are_not_marked_fuzzy() {
    let fixture = Fixture::new();
    fixture
        .insert("ni", "你", 10_000)
        .insert("hao'ma", "好吗", 10_000)
        .insert("xin", "新", 10_000)
        .insert("xing", "星", 10_000)
        .insert("qi'si", "奇思", 10_000);
    let mut dictionary = QuanpinDictionary::new(&fixture.paths);
    let options = FuzzyPinyinOptions {
        rules: fuzzy_rule::IN_ING,
    };

    for (raw, segmentation, expected_word, expected_canonical) in [
        ("nihm", "ni'h'm", "你好吗", "ni'hao'ma"),
        ("xinqs", "xin'q's", "新奇思", "xin'qi'si"),
    ] {
        for _ in 0..2 {
            let rows = dictionary.query(raw, segmentation, 0, options);
            let sentence = rows
                .iter()
                .find(|row| row.word == expected_word)
                .expect("不完整音节的字面整句须命中");
            assert!(sentence.sentence_association);
            assert!(!sentence.fuzzy, "{expected_word} 是字面整句，不应标为模糊");
            assert_eq!(sentence.canonical_pinyin, expected_canonical);
            assert!(!rows.iter().any(|row| row.word == "星奇思"));
            // 清空系列缓存，验证命中整句解码缓存时同样不会误标 `fuzzy`。
            dictionary.series_cache.clear();
        }
    }
}

/// #12277：`dhis` 按字面读不通，邻键纠成 `shi'shi` 的简拼，选中后吃掉全部按键。
#[test]
fn a_neighbor_typo_before_a_jianpin_tail_still_has_candidates() {
    let fixture = Fixture::new();
    fixture
        .insert("shi'shi", "事实", 9000)
        .insert("chi'shang", "吃上", 3000)
        .insert("chi'fan", "吃饭", 9000)
        .insert("cun'zai", "存在", 9000);
    // `dhis` 的 `d` 挨着 `s` 也挨着 `c`，两种读法按词频合并，不能只出先找到的那一种。
    for (raw, word) in [
        ("dhis", "事实"),
        ("sgis", "事实"),
        ("xhif", "吃饭"),
        ("vunz", "存在"),
    ] {
        let mut options = SessionOptions::new(fixture.paths.clone());
        options.learning = false;
        options.autocorrect_types = autocorrect_type::TRANSPOSITION | autocorrect_type::NEIGHBOR;
        let mut session = Session::new(options).unwrap();
        for byte in raw.bytes() {
            session.character(byte, false);
        }
        let view = session.snapshot();
        let seat = view
            .candidates
            .iter()
            .position(|row| row.word == word)
            .unwrap_or_else(|| panic!("{raw}: {:?}", view.candidates));
        assert_eq!(seat, 0, "{raw}: {:?}", view.candidates);
        assert_eq!(view.candidates[seat].corrected_from, raw);
        assert_eq!(session.select(seat).commit.as_deref(), Some(word));
        assert!(session.snapshot().editing_text.is_empty());
    }
}
