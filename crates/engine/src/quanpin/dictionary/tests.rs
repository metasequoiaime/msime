//! Dictionary-level ports of the reference tests: the autocorrect switch matrix and marking probes (`test_pinyin.cpp:910-993`, `:1169-1225`), the segmentation contract, longer phrases (`test_longer_phrase_candidates.cpp`), fuzzy rules and the protected alternative slot (`test_fuzzy_pinyin.cpp:97-130`), typo sentences (`test_typo_correction_input_session.cpp:260-330`), online rows, initial expansion and the word writers.

use rusqlite::params;
use std::borrow::Cow;

use super::*;

#[test]
fn active_dictionary_reuses_ngram_tables_after_shared_eviction() {
    for bigram in [false, true] {
        for trigram in [false, true] {
            let fixture = crate::lattice::active_tables_tests::fixture(bigram, trigram);
            let mut dictionary = QuanpinDictionary::new(&fixture.paths);
            let segments = ["ni", "hao", "ma"].map(str::to_owned);
            crate::lattice::active_tables_tests::assert_query_stable(&fixture.paths, || {
                let mut result = Vec::new();
                dictionary.merge_sentences(&mut result, "nihaoma", "ni'hao'ma", &segments);
                result
            });
        }
    }
}
use crate::quanpin::fixture::Fixture;
use crate::types::{fuzzy_rule, FirstPageRows, DEFAULT_FIRST_PAGE_ROWS};

const NONE: u32 = 0;
const TRANSPOSITION: u32 = autocorrect_type::TRANSPOSITION;
const NEIGHBOR: u32 = autocorrect_type::NEIGHBOR;
const BOTH: u32 = TRANSPOSITION | NEIGHBOR;
const WITH_DELETION: u32 = BOTH | autocorrect_type::DELETION;
const ALL_FOUR: u32 = WITH_DELETION | autocorrect_type::INSERTION;
const NO_FUZZY: FuzzyPinyinOptions = FuzzyPinyinOptions { rules: 0 };

fn words(items: &[WordItem]) -> Vec<&str> {
    items.iter().map(|item| item.word.as_str()).collect()
}

#[test]
fn segmentation_cache_lookup_borrows_query_key() {
    let mut cache = FifoCache::new(2);
    cache.insert(
        "ni".to_owned(),
        CachedSegments {
            literal: Some(vec!["ni".to_owned()]),
            correction: Some(vec!["ni".to_owned()]),
            ..CachedSegments::default()
        },
    );
    assert_eq!(
        lookup_cached_segments(&cache, "ni", CutMode::Correction),
        Some(vec!["ni".to_owned()])
    );
    assert_eq!(
        lookup_cached_segments(&cache, "ni", CutMode::Greedy),
        Some(vec!["ni".to_owned()])
    );
}

#[test]
fn segmentation_cache_separates_alias_correction_types() {
    let mut cache = FifoCache::new(2);
    for (types, reading) in [
        (TRANSPOSITION, "hang"),
        (autocorrect_type::INSERTION, "ang"),
        (ALL_FOUR, "hang"),
        (TRANSPOSITION, "hang"),
        (autocorrect_type::INSERTION, "ang"),
    ] {
        assert_eq!(
            resolve_cached_segments(&mut cache, "ahng", "", types),
            [reading]
        );
    }
}

#[test]
fn resolution_cache_key_hash_matches_borrowed_parts() {
    let key = "3\u{1f}nihao\u{1f}ni'hao";
    assert_eq!(
        resolution_cache_hash(3, "nihao", "ni'hao"),
        resolution_cache_hash(3, "nihao", "ni'hao")
    );
    assert!(resolution_cache_key_matches(key, 3, "nihao", "ni'hao"));
    assert!(!resolution_cache_key_matches(key, 3, "niha", "ni'hao"));
}

#[test]
fn primary_segmentation_is_checked_without_owning_a_key_copy() {
    let mut seen: [Option<String>; ALTERNATIVE_SEGMENTATION_SEEN_CAPACITY] =
        std::array::from_fn(|_| None);
    let mut seen_length = 0;
    assert!(!remember_segmentation_key(
        &mut seen,
        &mut seen_length,
        "ni'hao",
        "ni'hao".to_owned()
    ));
    assert!(remember_segmentation_key(
        &mut seen,
        &mut seen_length,
        "ni'hao",
        "ni'he".to_owned()
    ));
}

#[test]
fn explicit_segmentation_without_alternatives_does_not_allocate_a_result_buffer() {
    let resolution = SeriesResolution {
        segmentation: "ni'hao".to_owned(),
        ..SeriesResolution::default()
    };
    let segments = vec!["ni".to_owned(), "hao".to_owned()];
    let (alternatives, allocations) = crate::ime::personal_rerank::allocations::count(|| {
        alternative_segmentations("ni'hao", &segments, &resolution, NONE)
    });
    assert!(alternatives.is_empty());
    assert_eq!(allocations, 0, "无替代切分却分配了结果缓冲: {allocations}");
}

#[test]
fn complete_segmentation_alternatives_do_not_clone_owned_graph_paths() {
    let resolution = SeriesResolution {
        segmentation: "xian".to_owned(),
        ..SeriesResolution::default()
    };
    let segments = vec!["xian".to_owned()];
    let (alternatives, allocations) = crate::ime::personal_rerank::allocations::count(|| {
        alternative_segmentations("xian", &segments, &resolution, NONE)
    });
    assert_eq!(alternatives, vec![vec!["xi".to_owned(), "an".to_owned()]]);
    assert!(
        allocations <= 15,
        "完整音节图替代路径分配次数应不超过 15：{allocations}"
    );
}

#[test]
fn alternative_segmentation_key_state_uses_no_temporary_heap_allocation() {
    let keys = ["ni'hao", "ni'he", "ni'hao", "ni'men"]
        .into_iter()
        .map(str::to_owned)
        .collect::<Vec<_>>();
    let mut seen: [Option<String>; ALTERNATIVE_SEGMENTATION_SEEN_CAPACITY] =
        std::array::from_fn(|_| None);
    let mut seen_length = 0;
    let mut unique = 0;
    let ((), allocations) = crate::ime::personal_rerank::allocations::count(|| {
        for key in keys {
            if remember_segmentation_key(&mut seen, &mut seen_length, "", key) {
                unique += 1;
            }
        }
    });

    assert_eq!(allocations, 0);
    assert_eq!(unique, 3);
    assert_eq!(seen_length, 3);
}

#[test]
fn series_slot_key_encodes_switches_and_context() {
    let options = SentenceAssociationOptions {
        word_lattice: true,
        neural_keyboard: false,
        show_next_on_duplicate: true,
        ..Default::default()
    };
    assert_eq!(
        series_slot_key("T0:A:ni", &options, false, ""),
        "T0:A:ni\u{1f}S101"
    );
    assert_eq!(
        series_slot_key("T0:A:ni", &options, true, "你好"),
        "T0:A:ni\u{1f}S101\u{1f}你好"
    );
    for key in ["", "T0:A:ni", "C:T3:A:gua", "T0:M:ni'hao"] {
        for context in ["", "合成上文😀", "合成较长上文甲乙丙丁"] {
            for has_rerankers in [false, true] {
                let slot = series_slot_key(key, &options, has_rerankers, context);
                assert_eq!(
                    slot.capacity(),
                    slot.clone().capacity(),
                    "原键转移须保持缓存键容量"
                );
            }
        }
    }
}

#[test]
fn fuzzy_segmentation_borrows_explicit_input() {
    let borrowed = fuzzy_segmentation("ni'hao", &[]);
    assert!(matches!(borrowed, Cow::Borrowed("ni'hao")));

    let segments = vec!["ni".to_owned(), "hao".to_owned()];
    let owned = fuzzy_segmentation("", &segments);
    assert!(matches!(owned, Cow::Owned(_)));
    assert_eq!(owned, "ni'hao");
}

#[test]
fn path_cache_key_borrows_the_segmentation_when_present() {
    assert_eq!(path_cache_key("nihao", "ni'hao"), "ni'hao");
    assert_eq!(path_cache_key("nihao", ""), "nihao");
}

#[test]
fn segment_row_cache_hit_borrows_the_segmentation_key() {
    let fixture = Fixture::new();
    fixture.insert("ni'hao", "你好", 10);
    let mut dictionary = QuanpinDictionary::new(&fixture.paths);
    let segments = vec!["ni".to_owned(), "hao".to_owned()];
    let _ = dictionary.query_database(&segments, "ni'hao");
    let (_, allocations) = crate::ime::personal_rerank::allocations::count(|| {
        let _ = dictionary.query_database(&segments, "ni'hao");
    });
    // 一行输出的 `pinyin`、`canonical_pinyin`、`word` 各多一个 `SharedString` 的 `Arc`。
    assert_eq!(
        allocations, 7,
        "热缓存分段查询仍创建了临时行页: {allocations}"
    );
}

#[test]
fn automatic_segmentation_reuses_the_joined_code_for_word_items() {
    let fixture = Fixture::new();
    fixture.insert("ni'hao", "你好", 10);
    let mut dictionary = QuanpinDictionary::new(&fixture.paths);
    let segments = vec!["ni".to_owned(), "hao".to_owned()];
    let _ = dictionary.query_database(&segments, "");
    let (_, allocations) = crate::ime::personal_rerank::allocations::count(|| {
        let _ = dictionary.query_database(&segments, "");
    });
    // 一行输出的 `pinyin`、`canonical_pinyin`、`word` 各多一个 `SharedString` 的 `Arc`。
    assert_eq!(
        allocations, 8,
        "自动分段查询仍创建了临时行页: {allocations}"
    );
}

#[test]
fn truncating_a_joined_prefix_drops_only_the_last_segment() {
    let mut segmentation = "ni'hao'ma".to_owned();
    truncate_last_segment(&mut segmentation);
    assert_eq!(segmentation, "ni'hao");
    truncate_last_segment(&mut segmentation);
    assert_eq!(segmentation, "ni");
}

#[test]
fn fuzzy_cache_key_hash_checks_rules_and_segmentation() {
    let cached = CachedFuzzyCandidates {
        rules: 0x7ff,
        segmentation: "ni'hao".to_owned(),
        candidates: Vec::new(),
    };
    assert!(fuzzy_cache_key_matches(&cached, 0x7ff, "ni'hao"));
    assert!(!fuzzy_cache_key_matches(&cached, 0x3ff, "ni'hao"));
    assert!(!fuzzy_cache_key_matches(&cached, 0x7ff, "niha"));
}

#[test]
fn fuzzy_row_cache_hit_checks_the_full_key_without_allocating() {
    let mut cache = FifoCache::new(2);
    let typed = "zan'hao";
    cache.insert(
        fuzzy_row_cache_hash(fuzzy_rule::Z_ZH, 32, typed),
        CachedFuzzyRows {
            rules: fuzzy_rule::Z_ZH,
            limit: 32,
            typed: typed.into(),
            path_count: 3,
            rows: Vec::new(),
        },
    );

    assert!(fuzzy_row_cache_key_matches(
        cache
            .get_ref(&fuzzy_row_cache_hash(fuzzy_rule::Z_ZH, 32, typed))
            .unwrap(),
        fuzzy_rule::Z_ZH,
        32,
        typed,
    ));
    assert!(!fuzzy_row_cache_key_matches(
        cache
            .get_ref(&fuzzy_row_cache_hash(fuzzy_rule::Z_ZH, 32, typed))
            .unwrap(),
        fuzzy_rule::Z_ZH,
        64,
        typed,
    ));

    let mut rows = Vec::new();
    let (path_count, allocations) = crate::ime::personal_rerank::allocations::count(|| {
        append_cached_fuzzy_rows(&mut cache, fuzzy_rule::Z_ZH, 32, typed, &mut rows).ok()
    });
    assert!(rows.is_empty());
    assert_eq!(allocations, 0, "模糊行缓存热命中仍重建了查询键");
    // 命中时按记下的路径条数扣预算，不再展开路径（#10457）。
    assert_eq!(path_count, Some(3));
    assert_eq!(
        append_cached_fuzzy_rows(&mut cache, fuzzy_rule::Z_ZH, 64, typed, &mut rows).ok(),
        None
    );
}

#[test]
fn fuzzy_row_cache_hash_collision_requeries_instead_of_returning_wrong_rows() {
    let fixture = Fixture::new();
    fixture.insert("zhan'hao", "战好", 10);
    let database = PinyinDatabase::open(&fixture.database());
    let typed = "zan'hao";
    let paths = vec![vec!["zhan".to_owned(), "hao".to_owned()]];
    let mut cache = FifoCache::new(2);
    cache.insert(
        fuzzy_row_cache_hash(fuzzy_rule::Z_ZH, 32, typed),
        CachedFuzzyRows {
            rules: fuzzy_rule::Z_ZH,
            limit: 32,
            typed: "zan'he".into(),
            path_count: 1,
            rows: vec![DictRow {
                key: "wrong".to_owned(),
                value: "错误哨兵".to_owned(),
                weight: 999,
            }
            .into()],
        },
    );

    let mut rows = Vec::new();
    assert!(
        append_cached_fuzzy_rows(&mut cache, fuzzy_rule::Z_ZH, 32, typed, &mut rows).is_err(),
        "哈希相同、读音不同的项不算命中"
    );
    append_queried_fuzzy_rows(
        &database,
        &mut cache,
        &paths,
        fuzzy_rule::Z_ZH,
        32,
        typed,
        &mut rows,
    );
    assert_eq!(
        rows.iter().map(|row| row.word.as_str()).collect::<Vec<_>>(),
        ["战好"]
    );
}

fn contains(items: &[WordItem], word: &str) -> bool {
    items.iter().any(|item| item.word == word)
}

fn position(items: &[WordItem], word: &str) -> usize {
    items
        .iter()
        .position(|item| item.word == word)
        .unwrap_or_else(|| panic!("{word} missing from {:?}", words(items)))
}

fn count_marked(items: &[WordItem]) -> usize {
    items
        .iter()
        .filter(|item| !item.corrected_from.is_empty())
        .count()
}

fn query(
    dictionary: &mut QuanpinDictionary,
    raw: &str,
    segmentation: &str,
    types: u32,
) -> Vec<WordItem> {
    dictionary.query(raw, segmentation, types, NO_FUZZY)
}

/// `create_autocorrect_probe_database`: 上 exists only under the corrected key `shang`, so a leading 上 proves the corrected path ran.
fn probe() -> Fixture {
    let fixture = Fixture::new();
    fixture
        .insert("shang", "上", 100)
        .insert("shang'zhi", "上至", 100)
        .insert("jian'du", "监督", 100)
        .insert("sa'huang'na'ge", "撒谎那个", 1000);
    fixture
}

#[test]
fn autocorrect_switch_matrix() {
    let fixture = probe();
    let mut dictionary = QuanpinDictionary::new(&fixture.paths);
    let is_shang = |item: &WordItem| item.word == "上";

    let corrected = query(&mut dictionary, "sahng", "sa'h'n'g", BOTH);
    assert_eq!(
        corrected[0].word, "上",
        "both switches on put the corrected row first"
    );
    assert_eq!(corrected[0].canonical_pinyin, "shang");

    let off = query(&mut dictionary, "sahng", "sa'h'n'g", NONE);
    assert!(
        !off.iter().any(is_shang),
        "both switches off keep the corrected row out"
    );
    assert!(
        contains(&off, "撒谎那个"),
        "the literal rows survive with correction off"
    );

    let transposed = query(&mut dictionary, "sahng", "sa'h'n'g", TRANSPOSITION);
    assert_eq!(transposed[0].word, "上");
    assert_eq!(transposed[0].corrected_from, "sahng");
    // The reference test asserted 上 absent here, but that group never ran and the reference returns it: any non-zero mask adds the correction-mode alias cuts (sahng -> shang, sang) as alternative readings, and quanpin.md §3.5 keeps that quirk for parity. The type gate is on the k-best search, so no row is marked as corrected from sahng and none leads.
    let neighbor_denied = query(&mut dictionary, "sahng", "sa'h'n'g", NEIGHBOR);
    assert_ne!(neighbor_denied[0].word, "上");
    assert!(neighbor_denied
        .iter()
        .all(|item| item.corrected_from.is_empty()));

    let neighbor = query(&mut dictionary, "shabg", "sha'b'g", NEIGHBOR);
    assert_eq!(neighbor[0].word, "上");
    // The prefix query can still reach shang through sha, so the gate is checked on the marks.
    let transposition_denied = query(&mut dictionary, "shabg", "sha'b'g", TRANSPOSITION);
    assert!(!transposition_denied
        .iter()
        .any(|item| item.corrected_from == "shabg"));

    let multi = query(&mut dictionary, "sahngzhi", "sa'h'n'g'zhi", BOTH);
    assert_eq!(
        multi[0].word, "上至",
        "a cross-syllable correction survives the mask wiring"
    );

    // A dropped initial cuts to nothing in correction mode, and must still reach the correction path.
    let dropped_initial = query(&mut dictionary, "iandu", "", WITH_DELETION);
    assert_eq!(dropped_initial[0].word, "监督");
    assert_eq!(dropped_initial[0].corrected_from, "iandu");
    let dropped_initial_off = query(&mut dictionary, "iandu", "", NONE);
    assert!(!contains(&dropped_initial_off, "监督"));

    // The jianpin guard fires before the search.
    query(&mut dictionary, "zheg", "", BOTH);
    assert_ne!(dictionary.pinyin_segmentation, "zu'ge");

    // A correctable head composes with a jianpin tail.
    query(&mut dictionary, "hauzh", "", BOTH);
    assert_eq!(dictionary.pinyin_segmentation, "hua'zh");
    query(&mut dictionary, "hauz", "", BOTH);
    assert_eq!(dictionary.pinyin_segmentation, "hua'z");
    query(&mut dictionary, "huazh", "", BOTH);
    assert_eq!(dictionary.pinyin_segmentation, "hua'zh");
    query(&mut dictionary, "hauzh", "", NONE);
    assert_ne!(dictionary.pinyin_segmentation, "hua'zh");
    // A neighbor head never composes with a tail.
    query(&mut dictionary, "shng", "sh'n'g", BOTH);
    assert_ne!(dictionary.pinyin_segmentation, "sun'g");
}

#[test]
fn correction_aliases_are_disabled_with_all_autocorrect_switches_off() {
    let fixture = Fixture::new();
    fixture
        .insert("si'tong", "斯通", 100)
        .insert("xi'tong", "系统", 100)
        .insert("zhong'guo", "中国", 200)
        .insert("shang", "上", 200);
    let mut dictionary = QuanpinDictionary::new(&fixture.paths);

    // 出厂选项同时启用四类。直接给词典传 BOTH 时只允许乱序和邻键。
    let product = crate::types::request_autocorrect_mask(true, true);
    let enabled = query(&mut dictionary, "siton", "", product);
    assert_eq!(enabled[0].word, "斯通");
    assert_eq!(enabled[0].pinyin, "si'tong");
    assert_eq!(enabled[0].corrected_from, "siton");
    let enabled = query(&mut dictionary, "xiton", "", product);
    assert_eq!(enabled[0].word, "系统");
    assert_eq!(enabled[0].pinyin, "xi'tong");
    assert_eq!(enabled[0].corrected_from, "xiton");
    let enabled = query(&mut dictionary, "zhonguo", "", product);
    assert_eq!(enabled[0].word, "中国");
    assert_eq!(enabled[0].corrected_from, "zhonguo");
    let enabled = query(&mut dictionary, "sahng", "", product);
    assert_eq!(enabled[0].word, "上");
    assert_eq!(enabled[0].corrected_from, "sahng");

    let transposition_and_neighbor = query(&mut dictionary, "siton", "", BOTH);
    assert_eq!(dictionary.pinyin_segmentation, "si'ton");
    assert!(transposition_and_neighbor
        .iter()
        .all(|item| item.corrected_from.is_empty()));
    let transposition_and_neighbor = query(&mut dictionary, "zhonguo", "", BOTH);
    assert!(!contains(&transposition_and_neighbor, "中国"));
    assert_eq!(dictionary.pinyin_segmentation, "zhon'guo");

    // 纠错全关时，自动切分改为字面切分：siton/xiton 仅按字面前缀 si'ton/xi'ton 匹配且不标纠错，zhonguo/sahng 不再命中纠错别名。
    for fuzzy in [
        FuzzyPinyinOptions { rules: 0 },
        FuzzyPinyinOptions {
            rules: crate::types::fuzzy_rule::Z_ZH | crate::types::fuzzy_rule::IN_ING,
        },
    ] {
        let disabled_siton = dictionary.query("siton", "", NONE, fuzzy);
        assert_eq!(dictionary.pinyin_segmentation, "si'ton");
        assert!(disabled_siton
            .iter()
            .all(|item| item.corrected_from.is_empty()));
        assert!(disabled_siton
            .iter()
            .any(|item| item.word == "斯通" && item.pinyin == "si'ton"));

        let disabled_xiton = dictionary.query("xiton", "", NONE, fuzzy);
        assert_eq!(dictionary.pinyin_segmentation, "xi'ton");
        assert!(disabled_xiton
            .iter()
            .all(|item| item.corrected_from.is_empty()));
        assert!(disabled_xiton
            .iter()
            .any(|item| item.word == "系统" && item.pinyin == "xi'ton"));

        let disabled_zhonguo = dictionary.query("zhonguo", "", NONE, fuzzy);
        assert_eq!(dictionary.pinyin_segmentation, "zhon'guo");
        assert!(!contains(&disabled_zhonguo, "中国"));
        assert!(disabled_zhonguo
            .iter()
            .all(|item| item.corrected_from.is_empty()));

        let disabled_sahng = dictionary.query("sahng", "", NONE, fuzzy);
        assert_eq!(dictionary.pinyin_segmentation, "sa'h'n'g");
        assert!(!contains(&disabled_sahng, "上"));
        assert!(disabled_sahng
            .iter()
            .all(|item| item.corrected_from.is_empty()));
    }

    // 先关后开时切分缓存彼此隔离，不互相污染。
    let mut fresh_dictionary = QuanpinDictionary::new(&fixture.paths);
    let disabled_first = query(&mut fresh_dictionary, "zhonguo", "", NONE);
    assert!(!contains(&disabled_first, "中国"));
    assert_eq!(fresh_dictionary.pinyin_segmentation, "zhon'guo");
    let enabled_after = query(&mut fresh_dictionary, "zhonguo", "", product);
    assert_eq!(enabled_after[0].word, "中国");
    assert_eq!(enabled_after[0].corrected_from, "zhonguo");
    assert_eq!(fresh_dictionary.pinyin_segmentation, "zhong'guo");
}

/// `wiaini` 想打 `woaini`：`i` 不能开始音节，整串一个读法都没有，纠错前本地候选为空。两字母键 `wi` 把它读成 wo'ai'ni，同成本的 ai/ei/qi/si/wu 开头的读法按词频和它比。
#[test]
fn a_two_letter_typo_without_a_reading_is_corrected() {
    let fixture = Fixture::new();
    fixture
        .insert("wo", "我", 100_000)
        .insert("wu", "无", 60_000)
        .insert("si", "四", 50_000)
        .insert("qi", "七", 50_000)
        .insert("ai", "爱", 80_000)
        .insert("ni", "你", 90_000)
        .insert("ni", "逆", 20_000)
        .insert("wo'ai'ni", "我爱你", 50_000)
        .insert("ai'ni", "爱你", 40_000);
    let mut dictionary = QuanpinDictionary::new(&fixture.paths);

    let corrected = query(&mut dictionary, "wiaini", "wiaini", BOTH);
    assert!(
        position(&corrected, "我爱你") < 3,
        "{:?}",
        words(&corrected)
    );
    assert_eq!(
        corrected[position(&corrected, "我爱你")].corrected_from,
        "wiaini"
    );

    let off = query(&mut dictionary, "wiaini", "wiaini", NONE);
    assert!(!contains(&off, "我爱你"), "{:?}", words(&off));
    let transposition_only = query(&mut dictionary, "wiaini", "wiaini", TRANSPOSITION);
    assert!(!contains(&transposition_only, "我爱你"));

    // 单独的两字母键没有打对的音节作旁证，不纠。
    let alone = query(&mut dictionary, "wi", "wi", BOTH);
    assert!(!contains(&alone, "我"), "{:?}", words(&alone));
}

/// #9903：全辅音输入本身就是简拼。`qjn` 的 j 挨着 u、i，`zhr` 的 r 挨着 e，邻键纠错会把它们读成 qun/qin、zhe，以前字面简拼行只接在整张纠错列表后面，「前几年」「正如」排在一长串纠错单字之后。字面简拼读满全部按键的多字词条要排在纠错读法前面，纠错读法留在后面并照旧带标记。
#[test]
fn literal_abbreviation_phrases_lead_corrected_readings() {
    let fixture = Fixture::new();
    fixture
        .insert("qun", "群", 500_000)
        .insert("qin", "亲", 400_000)
        .insert("qi", "其", 900_000)
        .insert("qian'ji'nian", "前几年", 58_030)
        .insert("qi'jian'nei", "期间内", 37_920)
        .insert("qu'jian'nei", "区间内", 8_695)
        .insert("zhe", "这", 900_000)
        .insert("zhe", "着", 800_000)
        .insert("zhuan'rang", "转让", 500_380)
        .insert("zheng'ru", "正如", 310_925)
        .insert("ze'ren", "责任", 500_934);
    let mut dictionary = QuanpinDictionary::new(&fixture.paths);
    // 产品默认的掩码：两个开关都开，另带缺字多字边。
    let product = crate::types::request_autocorrect_mask(true, true);

    let qjn = query(&mut dictionary, "qjn", "", product);
    assert_eq!(
        words(&qjn[..3]),
        ["前几年", "期间内", "区间内"],
        "{:?}",
        words(&qjn)
    );
    assert!(qjn[..3].iter().all(|item| item.corrected_from.is_empty()));
    // 纠错读法仍在，紧跟字面简拼词，并带标记。
    assert_eq!(qjn[3].corrected_from, "qjn", "{:?}", words(&qjn));
    assert!(position(&qjn, "群") >= 3);
    assert_eq!(qjn[position(&qjn, "群")].corrected_from, "qjn");

    let zhr = query(&mut dictionary, "zhr", "", product);
    assert_eq!(words(&zhr[..2]), ["转让", "正如"], "{:?}", words(&zhr));
    assert!(!contains(&zhr, "责任"), "zh 严格匹配翘舌声母");
    let zhe = position(&zhr, "这");
    assert!(zhe >= 2, "{:?}", words(&zhr));
    assert_eq!(zhr[zhe].corrected_from, "zhr");

    // 纠错关掉时字面结果不变，也没有纠错标记。
    let off = query(&mut dictionary, "zhr", "", NONE);
    assert_eq!(words(&off[..2]), ["转让", "正如"], "{:?}", words(&off));
    assert_eq!(count_marked(&off), 0);
}

/// 简拼表很密时（真实词库里 zh'r 的两字词上百条），打头的纠错候选退到首页最后一个座位，不会被挤出首页，也不会抢首位。
#[test]
fn the_leading_correction_keeps_a_first_page_seat_behind_many_phrases() {
    let fixture = Fixture::new();
    fixture
        .insert("zhe", "这", 900_000)
        .insert("zhe", "着", 800_000);
    for (key, word, weight) in [
        ("zhuan'rang", "转让", 500_380),
        ("zhu'ren", "主人", 500_256),
        ("zhong'ren", "众人", 424_210),
        ("zheng'ru", "正如", 310_925),
        ("zheng'rong", "整容", 200_000),
        ("zhao'ren", "招人", 100_000),
        ("zhen'rong", "阵容", 90_000),
    ] {
        fixture.insert(key, word, weight);
    }
    let mut dictionary = QuanpinDictionary::new(&fixture.paths);
    let product = crate::types::request_autocorrect_mask(true, true);

    let zhr = query(&mut dictionary, "zhr", "", product);
    let seat = DEFAULT_FIRST_PAGE_ROWS - 1;
    assert_eq!(zhr[seat].word, "这", "{:?}", words(&zhr));
    assert_eq!(zhr[seat].corrected_from, "zhr");
    assert!(zhr[..seat]
        .iter()
        .all(|item| item.corrected_from.is_empty() && item.word.chars().count() == 2));
}

/// #9903 想要的「请教你」不在随包词库里。用户打一次 qingjiaoni 上屏，`store_user_phrase_from_canonical_pinyin` 经 `create_word_from_canonical_pinyin` 存下的词条带 jp `qjn`，两个纠错开关都开着时 `qjn` 照样查得到它，并排在 qun/qin 的纠错读法前面。
#[test]
fn a_learned_phrase_leads_the_corrections_of_its_abbreviation() {
    let fixture = Fixture::new();
    fixture
        .insert("qun", "群", 500_000)
        .insert("qin", "亲", 400_000);
    fixture.table("qing'jiao'ni");
    let mut dictionary = QuanpinDictionary::new(&fixture.paths);
    let product = crate::types::request_autocorrect_mask(true, true);
    assert!(!contains(
        &query(&mut dictionary, "qjn", "", product),
        "请教你"
    ));

    dictionary
        .create_word_from_canonical_pinyin("qing'jiao'ni", "请教你")
        .unwrap();
    let qjn = query(&mut dictionary, "qjn", "", product);
    assert_eq!(qjn[0].word, "请教你", "{:?}", words(&qjn));
    assert!(qjn[0].corrected_from.is_empty());
    let corrected = position(&qjn, "群");
    assert!(corrected > 0, "{:?}", words(&qjn));
    assert_eq!(qjn[corrected].corrected_from, "qjn");
}

/// 开着模糊音时 `query` 还要按匹配字母数重排一次（`merge_series_by_coverage`），即使模糊音一行也没查到。删字纠错的匹配码比原文多一个字母（`shng` → shang），不能借这一步重新排到字面简拼整词前面，保座也照旧（#9903）。
#[test]
fn literal_abbreviation_phrases_still_lead_after_the_fuzzy_merge() {
    let fixture = Fixture::new();
    fixture
        .insert("shang", "上", 900_000)
        .insert("shang", "商", 800_000);
    for (key, word, weight) in [
        ("shi'na'ge", "是那个", 50_000),
        ("shao'nian'gong", "少年宫", 40_000),
        ("sa'huang'na'ge", "撒谎那个", 1_000),
        ("shi'nian'gong", "十年功", 900),
        ("shen'nong'gu", "神农谷", 800),
        ("shi'neng'gou", "使能够", 700),
    ] {
        fixture.insert(key, word, weight);
    }
    let mut dictionary = QuanpinDictionary::new(&fixture.paths);
    let product = crate::types::request_autocorrect_mask(true, true);
    let fuzzy = FuzzyPinyinOptions {
        rules: fuzzy_rule::AN_ANG,
    };

    let plain = query(&mut dictionary, "shng", "", product);
    let with_fuzzy = dictionary.query("shng", "", product, fuzzy);
    let seat = DEFAULT_FIRST_PAGE_ROWS - 1;
    assert_eq!(
        words(&with_fuzzy[..=seat]),
        words(&plain[..=seat]),
        "{:?}",
        words(&with_fuzzy)
    );
    assert_eq!(with_fuzzy[0].word, "是那个", "{:?}", words(&with_fuzzy));
    assert!(with_fuzzy[0].corrected_from.is_empty());
    assert_eq!(with_fuzzy[seat].word, "上", "{:?}", words(&with_fuzzy));
    assert_eq!(with_fuzzy[seat].corrected_from, "shng");
}

/// 字面简拼一个吃满全部按键的多字词条都没有时，全辅音误触照旧由纠错读法打头（`shng` → 上）；带元音的输入不受这条规则影响，`sahng` 的「上」仍排在字面的「撒谎那个」前面。
#[test]
fn corrections_still_lead_without_a_literal_abbreviation_phrase() {
    let fixture = Fixture::new();
    fixture
        .insert("shang", "上", 100)
        .insert("sa'huang", "撒谎", 1000);
    let mut dictionary = QuanpinDictionary::new(&fixture.paths);
    let shng = query(&mut dictionary, "shng", "", WITH_DELETION);
    assert_eq!(shng[0].word, "上", "{:?}", words(&shng));
    assert_eq!(shng[0].corrected_from, "shng");

    let fixture = Fixture::new();
    fixture
        .insert("shang", "上", 100)
        .insert("sa'huang'na'ge", "撒谎那个", 1000);
    let mut dictionary = QuanpinDictionary::new(&fixture.paths);
    let sahng = query(&mut dictionary, "sahng", "sa'h'n'g", BOTH);
    assert_eq!(sahng[0].word, "上", "{:?}", words(&sahng));
    assert!(contains(&sahng, "撒谎那个"));
}

/// #11772 的报告者设置：乱序、邻键、漏字都开着。`wozaishiyongsougo` 正打到「搜狗」的 `go`，整串是合法全拼（wo'zai'shi'yong'sou'go），以前纠错把它改读成 wo'zai'shi'yong'gao'guo，首页全是带标记的「我在使用高过」，已经读出来的「搜」被改掉、分组被拆开。
fn typing_full_pinyin_fixture() -> Fixture {
    let fixture = Fixture::new();
    fixture
        .insert("wo", "我", 100_000)
        .insert("wo", "窝", 9_000)
        .insert("wo", "握", 8_000)
        .insert("wo", "沃", 7_000)
        .insert("wo", "卧", 6_000)
        .insert("wo", "涡", 5_000)
        .insert("zai", "在", 90_000)
        .insert("zai", "再", 80_000)
        .insert("shi", "是", 100_000)
        .insert("shi", "试", 50_000)
        .insert("yong", "用", 60_000)
        .insert("wo'zai", "我在", 50_000)
        .insert("wo'zai", "我再", 10_000)
        .insert("shi'yong", "使用", 80_000)
        .insert("wo'zai'shi'yong", "我在使用", 2_000)
        .insert("sou", "搜", 5_000)
        .insert("gou", "狗", 8_000)
        .insert("sou'gou", "搜狗", 20_000)
        .insert("gao", "高", 50_000)
        .insert("guo", "过", 60_000)
        .insert("gao'guo", "高过", 3_000)
        .insert("neng", "能", 90_000)
        .insert("neng'gou", "能够", 60_000)
        .insert("neng'gou", "能购", 900)
        .insert("neng", "__neng_1__", 800)
        .insert("neng", "__neng_2__", 700)
        .insert("neng", "__neng_3__", 600)
        .insert("bei", "被", 80_000)
        .insert("bu", "不", 90_000)
        .insert("e", "饿", 9_000)
        .insert("o", "哦", 9_000)
        .insert("neng'gou'bei", "能够被", 3_000);
    fixture
}

#[test]
fn unfinished_full_pinyin_keeps_candidates_for_the_complete_prefix() {
    let fixture = Fixture::new();
    fixture
        .insert("tian", "天", 10_000)
        .insert("tian'an", "天安", 1_000)
        .insert("tian'an'yue", "天安月", 100)
        .insert("tiao'nan'yue'hai", "跳南月海", 10_000);
    let mut dictionary = QuanpinDictionary::new(&fixture.paths);
    for mask in [NONE, WITH_DELETION] {
        let before = query(&mut dictionary, "tiananyue", "", mask);
        assert_eq!(dictionary.pinyin_segmentation, "tian'an'yue");
        assert!(before[0].word.starts_with("天安"));

        let after = query(&mut dictionary, "tiananyueh", "", mask);
        assert_eq!(dictionary.pinyin_segmentation, "tian'an'yue'h");
        assert!(after[0].word.starts_with("天安"), "{:?}", words(&after));
    }
}

#[test]
fn corrections_of_full_pinyin_being_typed_stay_off_the_first_page() {
    let fixture = typing_full_pinyin_fixture();
    let mut dictionary = QuanpinDictionary::new(&fixture.paths);
    dictionary.set_sentence_alternatives(true);
    let product = crate::types::request_autocorrect_mask(true, true);
    let page = DEFAULT_FIRST_PAGE_ROWS;
    let fuzzy = FuzzyPinyinOptions {
        rules: fuzzy_rule::AN_ANG,
    };

    for (raw, literal, corrected) in [
        (
            "wozaishiyongsougo",
            "wo'zai'shi'yong'sou'go",
            "我在使用高过",
        ),
        ("nenggoube", "neng'gou'be", "能哦不饿"),
    ] {
        for fuzzy in [NO_FUZZY, fuzzy] {
            let listed = dictionary.query(raw, "", product, fuzzy);
            assert_eq!(dictionary.pinyin_segmentation, literal, "{raw}");
            assert!(
                listed.len() > page,
                "{raw} 的字面候选不够一页，测不出首页：{:?}",
                words(&listed)
            );
            assert!(
                listed[..page]
                    .iter()
                    .all(|item| item.corrected_from.is_empty()),
                "{raw} 首页出现纠错读法：{:?}",
                words(&listed)
            );
            // 纠错读法没有丢，整组从第二页开头接上并带标记，后面再接其余字面候选。
            let row = position(&listed, corrected);
            assert!(row >= page, "{raw}: {:?}", words(&listed));
            assert_eq!(listed[row].corrected_from, raw);
            assert!(
                !listed[page].corrected_from.is_empty(),
                "{raw} 第二页开头不是纠错读法：{:?}",
                words(&listed)
            );
            let marked = count_marked(&listed);
            assert!(
                listed[page..page + marked]
                    .iter()
                    .all(|item| !item.corrected_from.is_empty()),
                "{raw} 纠错行没有连成一组：{:?}",
                words(&listed)
            );
        }
    }

    // 再打一个字母，整串打完，仍按字面读，没有任何纠错。
    let finished = query(&mut dictionary, "wozaishiyongsougou", "", product);
    assert_eq!(dictionary.pinyin_segmentation, "wo'zai'shi'yong'sou'gou");
    assert_eq!(count_marked(&finished), 0, "{:?}", words(&finished));

    // 纠错关掉时纠错读法不出现。
    let off = query(&mut dictionary, "wozaishiyongsougo", "", NONE);
    assert!(!contains(&off, "我在使用高过"), "{:?}", words(&off));
}

/// 整串读不成合法全拼时纠错照旧当主读法：`sih` 是 `shi` 的乱序，`wozaisihyong` 没有字面切分，「我在使用」带标记坐首位。
#[test]
fn corrections_still_lead_input_that_is_not_full_pinyin() {
    let fixture = typing_full_pinyin_fixture();
    let mut dictionary = QuanpinDictionary::new(&fixture.paths);
    let product = crate::types::request_autocorrect_mask(true, true);
    let listed = query(&mut dictionary, "wozaisihyong", "", product);
    assert_eq!(dictionary.pinyin_segmentation, "wo'zai'shi'yong");
    assert_eq!(listed[0].word, "我在使用", "{:?}", words(&listed));
    assert_eq!(listed[0].corrected_from, "wozaisihyong");
}

#[test]
fn autocorrect_marking() {
    let fixture = Fixture::new();
    fixture
        .insert("shang", "上", 100)
        .insert("nv", "女", 100)
        .insert("shang'hao", "上好", 100)
        .insert("jian'du", "监督", 100)
        .insert("ke'neng", "可能", 100)
        .insert("sa'huang'na'ge", "撒谎那个", 1000);
    let mut dictionary = QuanpinDictionary::new(&fixture.paths);

    let corrected = query(&mut dictionary, "sahng", "sa'h'n'g", BOTH);
    assert_eq!(corrected[0].word, "上");
    assert_eq!(corrected[0].corrected_from, "sahng");
    assert!(corrected[position(&corrected, "撒谎那个")]
        .corrected_from
        .is_empty());
    assert_eq!(
        query(&mut dictionary, "sahng", "sa'h'n'g", BOTH),
        corrected,
        "a cached answer is marked as the first one was"
    );

    assert_eq!(
        count_marked(&query(&mut dictionary, "sahng", "sa'h'n'g", NONE)),
        0
    );

    // An alias-layer segmentation is marked whatever the switches say.
    let alias = query(&mut dictionary, "sahng", "shang", NONE);
    assert_eq!(alias[0].word, "上");
    assert_eq!(alias[0].corrected_from, "sahng");

    // Only the full-length corrected row is marked, never a prefix row.
    let full = query(&mut dictionary, "sahnghao", "sa'h'n'g'hao", BOTH);
    assert_eq!(full[0].word, "上好");
    assert_eq!(full[0].corrected_from, "sahnghao");
    assert!(full[position(&full, "上")].corrected_from.is_empty());
    assert_eq!(count_marked(&full), 1);

    assert_eq!(
        count_marked(&query(&mut dictionary, "keneng", "ke'neng", BOTH)),
        0
    );
    assert_eq!(count_marked(&query(&mut dictionary, "wj", "w'j", BOTH)), 0);
    let nv = query(&mut dictionary, "nv", "nv", BOTH);
    assert_eq!(nv[0].word, "女");
    assert!(
        nv[0].corrected_from.is_empty(),
        "the v spelling stays unmarked"
    );

    // #9903：「撒谎那个」的简拼 s'h'n'g 读满了 shng，字面简拼整词排在纠错读法前面，删字纠错出的「上」紧跟其后并带标记。
    let deletion = query(&mut dictionary, "shng", "sh'n'g", WITH_DELETION);
    assert_eq!(words(&deletion[..2]), ["撒谎那个", "上"]);
    assert!(deletion[0].corrected_from.is_empty());
    assert_eq!(deletion[1].corrected_from, "shng");
    assert_eq!(
        count_marked(&query(&mut dictionary, "shng", "sh'n'g", BOTH)),
        0
    );

    let insertion = query(&mut dictionary, "sshang", "", ALL_FOUR);
    assert_eq!(insertion[0].word, "上");
    assert_eq!(insertion[0].corrected_from, "sshang");
    assert_eq!(
        count_marked(&query(&mut dictionary, "sshang", "", WITH_DELETION)),
        0
    );
}

#[test]
fn umlaut_alias_is_queried_under_the_standard_key_and_marked() {
    let fixture = Fixture::new();
    fixture.insert("nve", "虐", 100).insert("lve", "略", 90);
    let mut dictionary = QuanpinDictionary::new(&fixture.paths);
    let typed_nue = query(&mut dictionary, "nue", "nue", NONE);
    assert_eq!(typed_nue[0].word, "虐");
    assert_eq!(typed_nue[0].corrected_from, "nue");
    let typed_nve = query(&mut dictionary, "nve", "nve", NONE);
    assert_eq!(typed_nve[0].word, "虐");
    assert!(typed_nve[0].corrected_from.is_empty());
}

#[test]
fn short_inputs_compete_with_their_other_segmentations() {
    // test_segmentation_contract.cpp: four syllables re-segment, five and explicit apostrophes do not.
    let fixture = Fixture::new();
    fixture
        .insert("ao'shi'ke", "奥湿克", 1)
        .insert("xian", "__primary_xian_1__", 1000)
        .insert("xian", "__primary_xian_2__", 900)
        .insert("xian", "__primary_xian_3__", 800)
        .insert("xi'an", "__alternative_xi_an__", 1)
        .insert("xi'an'xian'xian", "__three_syllable_alternative__", 100)
        .insert("xi'an'xian'xian'xian", "__four_syllable_alternative__", 100)
        .insert(
            "xi'an'xian'xian'xian'xian",
            "__five_syllable_alternative__",
            100,
        );
    let mut dictionary = QuanpinDictionary::new(&fixture.paths);
    let four = query(
        &mut dictionary,
        "xianxianxianxian",
        "xian'xian'xian'xian",
        NONE,
    );
    let five = query(
        &mut dictionary,
        "xianxianxianxianxian",
        "xian'xian'xian'xian'xian",
        NONE,
    );
    let manual = query(
        &mut dictionary,
        "xian'xian'xian'xian",
        "xian'xian'xian'xian",
        NONE,
    );
    assert!(contains(&four, "__four_syllable_alternative__"));
    assert!(!contains(&five, "__five_syllable_alternative__"));
    assert!(!contains(&manual, "__four_syllable_alternative__"));
}

fn phrase_fixture() -> Fixture {
    let fixture = Fixture::new();
    fixture
        .insert("ni", "你", 8000)
        .insert("ni", "泥", 7000)
        .insert("ni'hao", "你好", 10_000)
        .insert("ni'hao", "拟好", 30)
        .insert("ni'hao'ma", "你好吗", 900)
        .insert("an'quan'bao'wei", "安全保卫", 6000)
        .insert("ni'hao'a'ya", "你好啊呀", 500);
    fixture
}

#[test]
fn longer_phrases_join_the_full_key_group_by_weight() {
    let fixture = phrase_fixture();
    let mut dictionary = QuanpinDictionary::new(&fixture.paths);
    let listed = query(&mut dictionary, "nihao", "ni'hao", NONE);
    assert_eq!(listed[0].word, "你好");
    assert!(position(&listed, "你好吗") < position(&listed, "拟好"));
    assert!(position(&listed, "你好啊呀") < position(&listed, "拟好"));
    assert!(
        position(&listed, "拟好") < position(&listed, "泥"),
        "a first-syllable character outranked a full spelling"
    );
    let longer = &listed[position(&listed, "你好吗")];
    assert_eq!(
        longer.pinyin, "ni'hao",
        "composition advance consumes only what was typed"
    );
    assert_eq!(longer.canonical_pinyin, "ni'hao'ma");

    let exact = query(&mut dictionary, "anquanbaowei", "an'quan'bao'wei", NONE);
    assert_eq!(
        exact[0].word, "安全保卫",
        "a whole sentence displaced the exact entry"
    );
}

#[test]
fn exact_rows_filling_a_page_push_the_longer_phrases_behind_it() {
    // 精确同音词自己够填首页时，补全词不占首页座位，但也不从候选里消失：往后翻还翻得到它们。
    // zhongguo、shide 的精确表本来就够一页，直接丢掉等于让「中国人民」「是的话」再也翻不到。
    let fixture = Fixture::new();
    fixture
        .insert("qi'shi", "其实", 500)
        .insert("qi'shi", "歧视", 400)
        .insert("qi'shi", "岂是", 300)
        .insert("qi'shi", "气势", 200)
        .insert("qi'shi", "启示", 100)
        .insert("qi'shi", "骑士", 90)
        .insert("qi'shi'ye'dan'wei", "企事业单位", 600);
    let mut dictionary = QuanpinDictionary::new(&fixture.paths);
    let listed = query(&mut dictionary, "qishi", "qi'shi", NONE);
    assert_eq!(
        words(&listed[..DEFAULT_FIRST_PAGE_ROWS]),
        ["其实", "歧视", "岂是", "气势", "启示", "骑士"],
        "精确同音词够填首页时补全词挤进了首页: {:?}",
        words(&listed)
    );
    assert!(
        position(&listed, "企事业单位") >= DEFAULT_FIRST_PAGE_ROWS,
        "补全词没有接在整组末尾: {:?}",
        words(&listed)
    );
}

#[test]
fn a_larger_first_page_rows_keeps_the_longer_phrases() {
    // 首页行数来自宿主的每页候选数：设成 8 时 6 条精确同音词不够一页，补全词照旧并入。
    let fixture = Fixture::new();
    fixture
        .insert("qi'shi", "其实", 500)
        .insert("qi'shi", "歧视", 400)
        .insert("qi'shi", "岂是", 300)
        .insert("qi'shi", "气势", 200)
        .insert("qi'shi", "启示", 100)
        .insert("qi'shi", "骑士", 90)
        .insert("qi'shi'ye'dan'wei", "企事业单位", 600);
    let mut dictionary = QuanpinDictionary::new(&fixture.paths);
    dictionary.set_first_page_rows(FirstPageRows::new(8));
    let listed = query(&mut dictionary, "qishi", "qi'shi", NONE);
    assert!(
        contains(&listed, "企事业单位"),
        "首页行数大于精确同音词数时补全词应照旧并入: {:?}",
        words(&listed)
    );
}

#[test]
fn longer_phrases_are_capped_when_the_exact_table_is_short() {
    // 精确同音词不足一页时补全词进场，但最多 LONGER_PHRASE_LIMIT 条。
    let fixture = Fixture::new();
    fixture
        .insert("fa'ban", "法办", 4000)
        .insert("fa'ban", "发版", 3000)
        .insert("fa'ban'hao", "发版号", 300)
        .insert("fa'ban'zhi'chi", "发版支持", 250)
        .insert("fa'ban'yao'qiu", "发版要求", 200)
        .insert("fa'ban'xia", "法半夏", 100)
        .insert("fa'ban'xia'pi'pa", "法半夏枇杷", 50);
    let mut dictionary = QuanpinDictionary::new(&fixture.paths);
    let listed = query(&mut dictionary, "faban", "fa'ban", NONE);
    let continuations = listed
        .iter()
        .filter(|item| item.canonical_pinyin.starts_with("fa'ban'"))
        .count();
    assert_eq!(
        continuations,
        LONGER_PHRASE_LIMIT,
        "补全词条数应被 LONGER_PHRASE_LIMIT 截住: {:?}",
        words(&listed)
    );
    assert_eq!(
        words(&listed[..5]),
        ["法办", "发版", "发版号", "发版支持", "发版要求"]
    );
}

#[test]
fn longer_phrase_cache_hit_does_not_rebuild_the_full_key() {
    let fixture = phrase_fixture();
    let mut dictionary = QuanpinDictionary::new(&fixture.paths);
    let segments = vec!["ni".to_owned(), "hao".to_owned()];
    let _ = dictionary.longer_phrase_candidates("ni'hao", &segments);
    let (_, allocations) = crate::ime::personal_rerank::allocations::count(|| {
        let _ = dictionary.longer_phrase_candidates("ni'hao", &segments);
    });
    // 两行输出的 `pinyin`、`canonical_pinyin`、`word` 各多一个 `SharedString` 的 `Arc`。
    assert_eq!(
        allocations, 13,
        "热缓存长词补全仍创建了临时行页: {allocations}"
    );
}

#[test]
fn sentence_rows_follow_the_exact_hits_and_precede_longer_phrases() {
    // quanpin.md §11.1: ping'guo lists 苹果, the sentence block, then 苹果电脑 苹果公司 评过 平果 平锅.
    let fixture = Fixture::new();
    fixture
        .insert("ping'guo", "苹果", 1_143_881)
        .insert("ping'guo", "评过", 1180)
        .insert("ping'guo", "平果", 169)
        .insert("ping'guo", "平锅", 1)
        .insert("ping'guo'dian'nao", "苹果电脑", 21_495)
        .insert("ping'guo'gong'si", "苹果公司", 19_725)
        .insert("ping", "平", 1000)
        .insert("guo", "国", 1000);
    let mut dictionary = QuanpinDictionary::new(&fixture.paths);
    dictionary.set_sentence_alternatives(true);
    let listed = query(&mut dictionary, "pingguo", "ping'guo", NONE);
    assert_eq!(listed[0].word, "苹果");
    let longer = position(&listed, "苹果电脑");
    assert!(
        longer > 1,
        "the lattice block sits between the exact hit and the continuations"
    );
    assert!(listed[1..longer]
        .iter()
        .all(|item| item.source == CandidateSource::Generated && item.sentence_association));
    assert_eq!(
        words(&listed[longer..longer + 5]),
        ["苹果电脑", "苹果公司", "评过", "平果", "平锅"]
    );
}

#[test]
fn heavier_longer_phrase_does_not_take_the_first_seat_from_the_exact_reading() {
    // #7345：打错字了 比 打错字 重，但选它会多上屏一个用户没打的 了，首位必须是读音完全一致的词。
    let fixture = Fixture::new();
    fixture
        .insert("da'cuo'zi", "打错字", 565)
        .insert("da'cuo'zi", "大错字", 1)
        .insert("da'cuo'zi'le", "打错字了", 1010);
    let mut dictionary = QuanpinDictionary::new(&fixture.paths);
    let listed = query(&mut dictionary, "dacuozi", "da'cuo'zi", NONE);
    assert_eq!(listed[0].word, "打错字");
    assert!(
        position(&listed, "打错字了") < position(&listed, "大错字"),
        "补全词仍应排在冷僻同音词之前"
    );
}

#[test]
fn light_exact_reading_still_leads_heavier_continuations() {
    // #7345：都没人 只有 3，后面的 都没人买 都没人管 都没人管理 都在 100 以上。
    let fixture = Fixture::new();
    fixture
        .insert("dou'mei'ren", "都没人", 3)
        .insert("dou'mei'ren'mai", "都没人买", 129)
        .insert("dou'mei'ren'guan", "都没人管", 100)
        .insert("dou'mei'ren'guan'li", "都没人管理", 100);
    let mut dictionary = QuanpinDictionary::new(&fixture.paths);
    let listed = query(&mut dictionary, "doumeiren", "dou'mei'ren", NONE);
    assert_eq!(
        words(&listed[..4]),
        ["都没人", "都没人买", "都没人管", "都没人管理"]
    );
}

#[test]
fn sentence_rows_follow_a_light_exact_hit_and_precede_heavier_longer_phrases() {
    let fixture = Fixture::new();
    fixture
        .insert("da'cuo'zi", "打错字", 565)
        .insert("da'cuo'zi'le", "打错字了", 1010)
        .insert("da", "大", 1000)
        .insert("cuo", "错", 1000)
        .insert("zi", "子", 1000);
    let mut dictionary = QuanpinDictionary::new(&fixture.paths);
    dictionary.set_sentence_alternatives(true);
    let listed = query(&mut dictionary, "dacuozi", "da'cuo'zi", NONE);
    assert_eq!(listed[0].word, "打错字");
    let longer = position(&listed, "打错字了");
    assert!(longer > 1, "整句块应夹在完整读音词和补全词之间");
    assert!(listed[1..longer]
        .iter()
        .all(|item| item.source == CandidateSource::Generated && item.sentence_association));
}

#[test]
fn sentence_leads_longer_phrases_when_no_exact_reading_exists() {
    let fixture = Fixture::new();
    fixture
        .insert("da'cuo'zi'le", "打错字了", 1010)
        .insert("da", "大", 1000)
        .insert("cuo", "错", 1000)
        .insert("zi", "子", 1000);
    let mut dictionary = QuanpinDictionary::new(&fixture.paths);
    let listed = query(&mut dictionary, "dacuozi", "da'cuo'zi", NONE);
    assert!(
        listed[0].source == CandidateSource::Generated && listed[0].sentence_association,
        "没有完整读音词时整句应排在补全词之前: {:?}",
        words(&listed)
    );
    assert!(position(&listed, "打错字了") > 0);
}

#[test]
fn prefix_only_row_does_not_pin_the_first_seat_over_a_heavier_continuation() {
    // 没有 zhi'liang'jian 这一行时，同长度查询退到前缀区间，返回的 质量奖 读音是 jiang 而不是键入的 jian，不能被钉在首位压过更重的 质量检验。
    let fixture = Fixture::new();
    fixture
        .insert("zhi'liang'jiang", "质量奖", 10)
        .insert("zhi'liang'jian'yan", "质量检验", 500);
    let mut dictionary = QuanpinDictionary::new(&fixture.paths);
    let listed = query(&mut dictionary, "zhiliangjian", "zhi'liang'jian", NONE);
    assert!(
        position(&listed, "质量检验") < position(&listed, "质量奖"),
        "前缀读音的同长度行应和补全词一起按权重排: {:?}",
        words(&listed)
    );
}

#[test]
fn sparse_first_syllables_borrow_their_split_readings() {
    let fixture = Fixture::new();
    fixture
        .insert("dia", "嗲", 50)
        .insert("di'a", "低啊", 10)
        .insert("di", "地", 100);
    let mut dictionary = QuanpinDictionary::new(&fixture.paths);
    let listed = query(&mut dictionary, "dia", "dia", NONE);
    assert_eq!(words(&listed), ["嗲", "低啊", "地"]);
}

#[test]
fn fuzzy_rules_expand_both_ways_without_polluting_the_exact_cache() {
    let pairs = [
        ("zan", "zhan"),
        ("can", "chan"),
        ("san", "shan"),
        ("na", "la"),
        ("fa", "ha"),
        ("ran", "lan"),
        ("ban", "bang"),
        ("ben", "beng"),
        ("bin", "bing"),
        ("lian", "liang"),
        ("guan", "guang"),
    ];
    let fixture = Fixture::new();
    for (i, (plain, partner)) in pairs.iter().enumerate() {
        fixture
            .insert(plain, &format!("原{i}"), 100)
            .insert(partner, &format!("糊{i}"), 100);
    }
    fixture
        .insert("xian", "先", 1_662_684)
        .insert("xi'an", "西安", 55_003)
        .insert("xie", "些", 3_752_167)
        .insert("xie", "写", 605_147)
        .insert("xi'e", "西鄂", 6)
        .insert("jiang", "将", 2_629_219)
        .insert("jiang", "僵", 94_955)
        .insert("ji'ang", "激昂", 23_740)
        .insert("you'dian", "邮电", 999)
        .insert("you'di'an", "尤迪安", 7);
    let mut dictionary = QuanpinDictionary::new(&fixture.paths);
    for (i, (plain, partner)) in pairs.iter().enumerate() {
        let rule = FuzzyPinyinOptions { rules: 1 << i };
        let forward = dictionary.query(plain, plain, NONE, rule);
        assert!(contains(&forward, &format!("糊{i}")), "forward rule {i}");
        let fuzzy_row = &forward[position(&forward, &format!("糊{i}"))];
        assert!(fuzzy_row.fuzzy);
        assert_eq!(fuzzy_row.canonical_pinyin, *partner);
        let reverse = dictionary.query(partner, partner, NONE, rule);
        assert!(contains(&reverse, &format!("原{i}")), "reverse rule {i}");
        let exact = query(&mut dictionary, plain, plain, NONE);
        assert!(exact.iter().all(|row| !row.fuzzy));
        assert!(
            !exact
                .iter()
                .any(|row| row.word == format!("糊{i}")
                    && matched_letters(&row.pinyin) >= plain.len()),
            "fuzzy polluted exact cache {i}"
        );
        let other_rule = FuzzyPinyinOptions {
            rules: 1 << ((i + 1) % pairs.len()),
        };
        let other = dictionary.query(plain, plain, NONE, other_rule);
        assert!(
            !other
                .iter()
                .any(|row| row.word == format!("糊{i}")
                    && matched_letters(&row.pinyin) >= plain.len()),
            "unselected rule expanded {i}"
        );
    }

    let fuzzy_on = FuzzyPinyinOptions {
        rules: fuzzy_rule::Z_ZH,
    };
    let xian = dictionary.query("xian", "xian", NONE, fuzzy_on);
    assert_eq!(
        words(&xian[..2]),
        ["先", "西安"],
        "real ambiguity lost its protected slot"
    );
    let xie = dictionary.query("xie", "xie", NONE, fuzzy_on);
    assert_eq!(words(&xie[..2]), ["些", "写"]);
    assert!(
        position(&xie, "西鄂") > 1,
        "a rare re-segmentation outranked the exact reading"
    );
    let jiang = dictionary.query("jiang", "jiang", NONE, fuzzy_on);
    assert_eq!(words(&jiang[..2]), ["将", "僵"]);
    assert!(position(&jiang, "激昂") > 1);
    let youdian = dictionary.query("youdian", "you'dian", NONE, fuzzy_on);
    assert_eq!(youdian[0].word, "邮电");
    assert!(
        position(&youdian, "尤迪安") > 0,
        "a longer alternative key outranked the exact reading"
    );
}

fn typo_fixture(strong_literal_phrase: bool) -> Fixture {
    let fixture = Fixture::new();
    fixture
        .insert("mei", "没", 1000)
        .insert("mei", "美", 900)
        .insert("gan", "干", 1000)
        .insert("guan", "关", 500)
        .insert("xi", "系", 1000)
        .insert("guan'xi", "关系", 100_000)
        .insert("shang", "上", 1000)
        .insert("sang", "桑", 900)
        .insert("shang'zhi", "上知", 100)
        .insert("zhi", "知", 100);
    if strong_literal_phrase {
        fixture.insert("gan'xi", "干系", 200_000);
    }
    fixture.table("mei'guan'xi");
    fixture
}

fn typo_row(items: &[WordItem]) -> Option<usize> {
    items
        .iter()
        .position(|item| item.sentence_association && !item.corrected_from.is_empty())
}

#[test]
fn typo_sentence_follows_the_literal_sentence() {
    let fixture = typo_fixture(false);
    let mut dictionary = QuanpinDictionary::new(&fixture.paths);
    dictionary.set_sentence_alternatives(true);

    let off = query(&mut dictionary, "meiganxi", "mei'gan'xi", NONE);
    assert_eq!(
        typo_row(&off),
        None,
        "a typo sentence appeared with correction off"
    );

    // Either legacy switch carries the missing-letter edges (`request_autocorrect_mask`).
    let legacy = crate::types::request_autocorrect_mask(true, true);
    let table_only = query(&mut dictionary, "meiganxi", "mei'gan'xi", legacy);
    let row = typo_row(&table_only).expect("the typo sentence appears");
    let item = &table_only[row];
    assert_eq!(item.word, "没关系");
    assert_eq!(item.corrected_from, "meiganxi");
    assert_eq!(item.canonical_pinyin, "mei'guan'xi");
    assert_eq!(item.source, CandidateSource::Generated);
    assert!(
        position(&table_only, "没干系") < row,
        "the literal sentence leads"
    );

    let correct = query(&mut dictionary, "meiguanxi", "mei'guan'xi", legacy);
    assert_eq!(typo_row(&correct), None);
    assert_eq!(
        count_marked(&correct),
        0,
        "a correctly typed input was corrected"
    );
    assert_eq!(correct[0].word, "没关系");
}

/// `xianzia` 是 `xianzai` 的乱序，整串读得成 xian'zi'a，没有一个音节能单独换掉，只有把 zi'a 合回一个音节才读得通。
fn resegmented_typo_fixture() -> Fixture {
    let fixture = Fixture::new();
    fixture
        .insert("xian", "先", 1000)
        .insert("xian'zi", "仙子", 800)
        .insert("zi", "子", 1000)
        .insert("a", "啊", 1000)
        .insert("wo", "我", 1000)
        .insert("zai", "在", 1000)
        .insert("xian'zai", "现在", 100_000)
        .insert("zai'wo", "在我", 100);
    fixture.table("xian'zai'wo");
    fixture
}

#[test]
fn a_typo_that_splits_one_syllable_into_legal_ones_gets_a_typo_sentence() {
    let fixture = resegmented_typo_fixture();
    let mut dictionary = QuanpinDictionary::new(&fixture.paths);
    dictionary.set_sentence_alternatives(true);

    let off = query(&mut dictionary, "xianziawo", "xian'zi'a'wo", NONE);
    assert_eq!(typo_row(&off), None);

    let listed = query(&mut dictionary, "xianziawo", "xian'zi'a'wo", BOTH);
    let row = typo_row(&listed).expect("the re-segmented typo sentence appears");
    let item = &listed[row];
    assert_eq!(item.word, "现在我");
    assert_eq!(item.corrected_from, "xianziawo");
    assert_eq!(item.canonical_pinyin, "xian'zai'wo");
    // 纠错句远胜字面整句（现在 100000 对 仙子 800），坐第一条整句后面，不排到整句块之后。
    assert_eq!(
        row,
        position(&listed, "仙子啊我") + 1,
        "{:?}",
        words(&listed)
    );

    let correct = query(&mut dictionary, "xianzaiwo", "xian'zai'wo", BOTH);
    assert_eq!(typo_row(&correct), None);
    assert_eq!(correct[0].word, "现在我");
}

#[test]
fn typo_sentence_never_leads_a_strong_literal_phrase() {
    let fixture = typo_fixture(true);
    let mut dictionary = QuanpinDictionary::new(&fixture.paths);
    dictionary.set_sentence_alternatives(true);
    let listed = query(&mut dictionary, "meiganxi", "mei'gan'xi", ALL_FOUR);
    assert_eq!(listed[0].word, "没干系");
    assert_ne!(typo_row(&listed), Some(0));
}

/// 错键后整串仍是合法拼音、字面最优路径又全是多字词时（`juntiantianqi` 读成「均田」「天气」），纠错整句也要生成：非弱位置照样规划一换一替换（u/i 邻键给出 jin'tian）。最后一个多字母音节单独成字时（`juntianxi` 读成「均田」「系」），前面那个词同样要规划。
#[test]
fn legal_pinyin_typo_gets_a_typo_sentence_when_the_literal_path_is_all_phrases() {
    let fixture = Fixture::new();
    fixture
        .insert("jun", "均", 1000)
        .insert("jin", "今", 1000)
        .insert("tian", "田", 1000)
        .insert("xi", "系", 1000)
        .insert("qi", "气", 1000)
        .insert("jun'tian", "均田", 100)
        .insert("jin'tian", "今天", 100_000)
        .insert("tian'qi", "天气", 100_000);
    fixture.table("jin'tian'xi");
    fixture.table("jin'tian'tian'qi");
    let mut dictionary = QuanpinDictionary::new(&fixture.paths);
    dictionary.set_sentence_alternatives(true);

    let off = query(&mut dictionary, "juntiantianqi", "jun'tian'tian'qi", NONE);
    assert_eq!(typo_row(&off), None, "{:?}", words(&off));

    for (raw, segmentation, expected) in [
        ("juntiantianqi", "jun'tian'tian'qi", "今天天气"),
        ("juntianxi", "jun'tian'xi", "今天系"),
    ] {
        let listed = query(&mut dictionary, raw, segmentation, ALL_FOUR);
        let row =
            typo_row(&listed).unwrap_or_else(|| panic!("{raw} 缺纠错整句：{:?}", words(&listed)));
        assert_eq!(listed[row].word, expected, "{:?}", words(&listed));
        assert_eq!(listed[row].corrected_from, raw);
    }
}

/// 拼写纠错后的输入里，4 个音节以上的更贵读法也要按完整系列查询：它自己的前缀词（`gau` 换成 `gai` 那一档的「该你」）要留在候选里，不能只剩整串恰好是一行词条的结果。
#[test]
fn costlier_corrected_cut_of_four_syllables_keeps_its_prefix_rows() {
    let fixture = Fixture::new();
    fixture
        .insert("gua", "瓜", 1000)
        .insert("gai", "该", 1000)
        .insert("gai'ni", "该你", 5000)
        .insert("ni", "你", 1000)
        .insert("hao", "好", 1000)
        .insert("ma", "吗", 1000)
        .insert("ni'hao", "你好", 100_000);
    fixture.table("gai'ni'hao'ma");
    let raw = "gaunihaoma";
    let resolution = crate::quanpin::series::resolve_series_query(raw, &[], BOTH);
    assert!(resolution.corrected_input, "{resolution:?}");
    assert_eq!(resolution.corrected, ["gua", "ni", "hao", "ma"]);
    assert!(
        resolution
            .costlier_corrected_cuts
            .iter()
            .any(|cut| cut == &["gai", "ni", "hao", "ma"]),
        "{resolution:?}"
    );

    let mut dictionary = QuanpinDictionary::new(&fixture.paths);
    let listed = dictionary.query(raw, "", BOTH, NO_FUZZY);
    assert!(contains(&listed, "该你"), "{:?}", words(&listed));
}

#[test]
fn online_rows_land_in_the_series_slot_the_query_used() {
    let fixture = phrase_fixture();
    let mut dictionary = QuanpinDictionary::new(&fixture.paths);
    let before = query(&mut dictionary, "nihao", "ni'hao", NONE);
    assert!(!contains(&before, "倪好"));

    let one = |word: &str| vec![word.to_string()];
    assert!(dictionary.insert_online_words(
        "nihao",
        "ni'hao",
        NONE,
        &one("倪好"),
        CandidateSource::CloudSuggestion
    ));
    let cloud = query(&mut dictionary, "nihao", "ni'hao", NONE);
    assert_eq!(cloud[1].word, "倪好");
    assert_eq!(cloud[1].source, CandidateSource::CloudSuggestion);
    assert_eq!(cloud[1].weight, 1);
    assert_eq!(cloud[1].pinyin, "nihao");

    let ai = vec![
        "智能甲".to_string(),
        "智能乙".to_string(),
        "智能甲".to_string(),
    ];
    assert!(dictionary.insert_online_words(
        "nihao",
        "ni'hao",
        NONE,
        &ai,
        CandidateSource::AiSuggestion
    ));
    // 第二次云回答替换掉第一次，仍在下标 1；AI 候选按回答的顺序排在最后（#6888）。
    assert!(dictionary.insert_online_words(
        "nihao",
        "ni'hao",
        NONE,
        &one("妮好"),
        CandidateSource::CloudSuggestion
    ));
    let listed = query(&mut dictionary, "nihao", "ni'hao", NONE);
    assert_eq!(words(&listed[..2]), ["你好", "妮好"]);
    assert_eq!(words(&listed[listed.len() - 2..]), ["智能甲", "智能乙"]);
    assert!(!contains(&listed, "倪好"));

    let two = vec!["一".to_string(), "二".to_string()];
    assert!(!dictionary.insert_online_words(
        "nihao",
        "ni'hao",
        NONE,
        &two,
        CandidateSource::CloudSuggestion
    ));
    assert!(!dictionary.insert_online_words(
        "nihao",
        "ni'hao",
        NONE,
        &one("坏\u{7}"),
        CandidateSource::AiSuggestion
    ));
    assert!(!dictionary.insert_online_words(
        "",
        "",
        NONE,
        &one("空"),
        CandidateSource::AiSuggestion
    ));

    // Another mask is another slot.
    let masked = query(&mut dictionary, "nihao", "ni'hao", BOTH);
    assert!(!contains(&masked, "妮好"));
}

#[test]
fn single_letters_are_capped_until_expanded() {
    let fixture = Fixture::new();
    for i in 0..30 {
        fixture.insert("ni", &format!("n{i:02}"), 1_000 - i);
    }
    fixture.insert("ma", "吗", 5);
    let mut dictionary = QuanpinDictionary::new(&fixture.paths);
    let capped = query(&mut dictionary, "n", "n", NONE);
    assert_eq!(capped.len(), INITIAL_CANDIDATE_LIMIT);
    assert!(capped
        .iter()
        .all(|item| item.pinyin == "n" && item.canonical_pinyin == "ni"));

    let mut shown = capped.clone();
    assert!(!dictionary.expand_initial_candidates("n", "n", NONE, "ni", &mut shown));
    assert!(dictionary.expand_initial_candidates("n", "n", NONE, "n", &mut shown));
    assert_eq!(shown.len(), 30);
    assert_eq!(shown[29].word, "n29");
    assert_eq!(
        query(&mut dictionary, "n", "n", NONE),
        shown,
        "the series slot holds the expansion"
    );
    assert!(
        !dictionary.expand_initial_candidates("n", "n", NONE, "n", &mut shown),
        "an expanded list is not capped any more"
    );

    let mut short = query(&mut dictionary, "m", "m", NONE);
    assert_eq!(short.len(), 1);
    assert!(!dictionary.expand_initial_candidates("m", "m", NONE, "m", &mut short));
}

#[test]
fn external_writes_invalidate_cached_lists() {
    let fixture = phrase_fixture();
    let mut dictionary = QuanpinDictionary::new(&fixture.paths);
    assert!(!contains(&query(&mut dictionary, "ni", "ni", NONE), "妮"));
    fixture
        .connection()
        .execute(
            "INSERT INTO tbl_1_n(key, jp, value, weight) VALUES ('ni', 'n', ?1, 9000)",
            params!["妮"],
        )
        .unwrap();
    let listed = query(&mut dictionary, "ni", "ni", NONE);
    assert_eq!(listed[0].word, "妮");
}

fn journal_row(fixture: &Fixture, key: &str, value: &str) -> Option<(String, i64, i64)> {
    let connection = rusqlite::Connection::open(fixture.journal()).ok()?;
    connection
        .query_row(
            "SELECT operation, weight, user_inserted FROM user_dictionary_operations WHERE dictionary = 'pinyin' AND key = ?1 AND value = ?2",
            params![key, value],
            |row| Ok((row.get(0)?, row.get(1)?, row.get(2)?)),
        )
        .ok()
}

#[test]
fn inserted_phrase_is_journaled_and_listed() {
    let fixture = phrase_fixture();
    fixture.table("ce'shi");
    let mut dictionary = QuanpinDictionary::new(&fixture.paths);
    assert!(!contains(
        &query(&mut dictionary, "ceshi", "ce'shi", NONE),
        "测试"
    ));

    dictionary
        .create_word_from_canonical_pinyin("ce'shi", "测试")
        .unwrap();
    assert_eq!(fixture.weight("ce'shi", "测试"), Some(INSERTED_WEIGHT));
    assert_eq!(
        journal_row(&fixture, "ce'shi", "测试"),
        Some(("upsert".to_string(), INSERTED_WEIGHT, 1))
    );
    assert!(
        contains(&query(&mut dictionary, "ceshi", "ce'shi", NONE), "测试"),
        "the insert resets the cached lists"
    );
    assert!(
        dictionary
            .create_word_from_canonical_pinyin("ce'shi", "测")
            .is_err(),
        "one syllable per character"
    );
    assert!(dictionary
        .create_word_from_canonical_pinyin("", "测试")
        .is_err());
    let found = dictionary.find_candidate("ce'shi", "测试").unwrap();
    assert_eq!(found.weight, INSERTED_WEIGHT);
    assert_eq!(found.canonical_pinyin, "ce'shi");
    assert!(dictionary.find_candidate("ce'shi", "侧室").is_none());
}

#[test]
fn canonical_writer_keeps_the_given_boundaries() {
    let fixture = Fixture::new();
    fixture.table("qi'e'huan");
    fixture.table("lve'duo");
    let mut dictionary = QuanpinDictionary::new(&fixture.paths);
    // A re-cut would read qie'huan and reject the three-character phrase.
    dictionary
        .create_word_from_canonical_pinyin("qi'e'huan", "企鹅换")
        .unwrap();
    assert_eq!(fixture.weight("qi'e'huan", "企鹅换"), Some(INSERTED_WEIGHT));
    // Online rows arrive with the typed spelling; they are stored under the standard key.
    dictionary
        .create_word_from_canonical_pinyin("lue'duo", "掠夺")
        .unwrap();
    assert_eq!(fixture.weight("lve'duo", "掠夺"), Some(INSERTED_WEIGHT));
    assert!(dictionary
        .create_word_from_canonical_pinyin("qie'huan", "企鹅换")
        .is_err());
    assert!(dictionary
        .create_word_from_canonical_pinyin("qi'x'huan", "企鹅换")
        .is_err());
    // An existing row is success without a journal write.
    fixture.insert("guan'xi", "关系", 5);
    dictionary
        .create_word_from_canonical_pinyin("guan'xi", "关系")
        .unwrap();
    assert_eq!(fixture.weight("guan'xi", "关系"), Some(5));
    assert_eq!(journal_row(&fixture, "guan'xi", "关系"), None);
}

#[test]
fn missing_dictionary_answers_nothing() {
    let fixture = Fixture::new();
    std::fs::remove_file(fixture.database()).unwrap();
    let mut dictionary = QuanpinDictionary::new(&fixture.paths);
    assert!(query(&mut dictionary, "nihao", "ni'hao", BOTH).is_empty());
    assert!(dictionary
        .fuzzy_candidates("ni'hao", FuzzyPinyinOptions { rules: 0x7ff })
        .is_empty());
    assert!(!dictionary.knows_han_char("你"));
    assert!(dictionary
        .create_word_from_canonical_pinyin("ni'hao", "你好")
        .is_err());
    assert!(
        !fixture.database().exists(),
        "a missing dictionary stays missing"
    );
}

#[test]
fn sentence_alternatives_toggle_rebuilds_the_lists() {
    let fixture = Fixture::new();
    fixture
        .insert("ping", "平", 1000)
        .insert("ping", "瓶", 900)
        .insert("guo", "国", 1000)
        .insert("guo", "果", 900);
    let mut dictionary = QuanpinDictionary::new(&fixture.paths);
    let generated = |items: &[WordItem]| {
        items
            .iter()
            .filter(|item| item.source == CandidateSource::Generated)
            .count()
    };
    let one = generated(&query(&mut dictionary, "pingguo", "ping'guo", NONE));
    dictionary.set_sentence_alternatives(true);
    let all = generated(&query(&mut dictionary, "pingguo", "ping'guo", NONE));
    assert_eq!(
        one, 1,
        "without alternatives only the best reading is emitted"
    );
    assert!(all > one);
}

/// neural-association.patch:2667-2682: an association change resets the caches, so an online row cached before a lattice off/on round trip is gone after it, as in shuangpin.
#[test]
fn association_switch_resets_the_series_cache() {
    let fixture = Fixture::new();
    fixture
        .insert("ping", "平", 1000)
        .insert("ping", "瓶", 900)
        .insert("guo", "国", 1000)
        .insert("guo", "果", 900);
    let mut dictionary = QuanpinDictionary::new(&fixture.paths);
    let lattice_on = SentenceAssociationOptions::default();
    let lattice_off = SentenceAssociationOptions {
        word_lattice: false,
        ..lattice_on.clone()
    };
    let has_sentence = |items: &[WordItem]| items.iter().any(|item| item.sentence_association);
    let cloud = |dictionary: &mut QuanpinDictionary| {
        assert!(dictionary.insert_online_words(
            "pingguo",
            "ping'guo",
            NONE,
            &["苹果".to_string()],
            CandidateSource::CloudSuggestion
        ));
    };

    assert!(has_sentence(&query(
        &mut dictionary,
        "pingguo",
        "ping'guo",
        NONE
    )));
    cloud(&mut dictionary);
    assert!(contains(
        &query(&mut dictionary, "pingguo", "ping'guo", NONE),
        "苹果"
    ));

    dictionary.set_sentence_association(lattice_off);
    let off = query(&mut dictionary, "pingguo", "ping'guo", NONE);
    assert!(
        !has_sentence(&off),
        "the lattice switch reaches a fresh list"
    );
    assert!(!contains(&off, "苹果"));

    dictionary.set_sentence_association(lattice_on);
    let back = query(&mut dictionary, "pingguo", "ping'guo", NONE);
    assert!(has_sentence(&back));
    assert!(
        !contains(&back, "苹果"),
        "the round trip dropped the cached online row"
    );

    // Without a model the context is not part of the slot, so a commit keeps every list.
    cloud(&mut dictionary);
    dictionary.set_rescoring_context("我想吃");
    assert!(contains(
        &query(&mut dictionary, "pingguo", "ping'guo", NONE),
        "苹果"
    ));
}

/// The engine emits the keyboard model's row only. A desktop host installs the desktop model in the resource bundle's `settled-model` sibling and the input runtime runs it as its settled reranker; even a copy inside the bundle itself never reaches a query here, since no engine switch names it.
#[test]
fn only_the_keyboard_model_answers_a_query() {
    const DESKTOP_MODEL: &str = "sentence-model-desktop.safetensors";
    let keyboard = match crate::lattice::neural::test_model_path(NEURAL_MODEL_KEYBOARD) {
        Ok(path) => path,
        Err(reason) => {
            eprintln!("skipping only_the_keyboard_model_answers_a_query: {reason}");
            return;
        }
    };
    let fixture = Fixture::new();
    fixture
        .insert("shu'ru", "输入", 20000)
        .insert("fa", "法", 800000)
        .insert("fa", "发", 900000)
        .insert("fa", "罚", 100000);
    std::fs::copy(&keyboard, fixture.paths.resource(NEURAL_MODEL_KEYBOARD)).unwrap();
    // Any readable model file stands in for the desktop one: nothing may load it.
    std::fs::copy(&keyboard, fixture.paths.resource(DESKTOP_MODEL)).unwrap();
    let mut dictionary = QuanpinDictionary::new(&fixture.paths);
    dictionary.set_sentence_association(SentenceAssociationOptions {
        word_lattice: true,
        neural_keyboard: true,
        show_next_on_duplicate: true,
        ..Default::default()
    });
    dictionary.set_rescoring_context("我在用一个新的");
    assert_eq!(dictionary.rerankers.len(), 1);
    let rows = query(&mut dictionary, "shurufa", "", NONE);
    let count = |source| rows.iter().filter(|item| item.source == source).count();
    assert_eq!(
        count(CandidateSource::NeuralKeyboard),
        1,
        "{:?}",
        words(&rows)
    );
}

fn fuzzy_fixture() -> Fixture {
    let fixture = Fixture::new();
    fixture
        .insert("zhong'guo", "中国", 1_000_000)
        .insert("zong'guo", "宗国", 10);
    fixture
}

/// A warm fuzzy query reads its cached hash slot instead of expanding the fuzzy paths again: a marker row planted there comes back.
#[test]
fn warm_fuzzy_queries_reuse_the_fuzzy_slot() {
    let fixture = fuzzy_fixture();
    let mut dictionary = QuanpinDictionary::new(&fixture.paths);
    let all = FuzzyPinyinOptions {
        rules: fuzzy_rule::ALL,
    };
    let cold = dictionary.query("zongguo", "zong'guo", NONE, all);
    assert!(contains(&cold, "中国"), "{:?}", words(&cold));
    let slot = fuzzy_cache_hash(fuzzy_rule::ALL, "zong'guo");
    let mut cached = dictionary.fuzzy_cache.get(&slot).expect("fuzzy slot");
    let mut marker = cached.candidates[0].clone();
    marker.word = "哨兵".into();
    cached.candidates.push(marker);
    dictionary.fuzzy_cache.insert(slot, cached);
    let warm = dictionary.query("zongguo", "zong'guo", NONE, all);
    assert!(contains(&warm, "哨兵"), "{:?}", words(&warm));
}

/// 原拼音 zong'guo 没有覆盖整个输入的词库行，整句「总国」只是替补；开了 z=zh 以后「中国」按模糊读法覆盖了整个输入，替补要让给它。不开模糊音时整句照旧排第一，原拼音自己有整词时也照旧精确在前。
#[test]
fn whole_key_fuzzy_rows_lead_a_sentence_that_stood_in_for_a_missing_word() {
    let fixture = Fixture::new();
    fixture
        .insert("zong", "总", 3_000)
        .insert("zhong", "中", 2_000)
        .insert("guo", "国", 2_000)
        .insert("zhong'guo", "中国", 1_000_000)
        .insert("zhong'guo", "种过", 50);
    let mut dictionary = QuanpinDictionary::new(&fixture.paths);
    let z_zh = FuzzyPinyinOptions {
        rules: fuzzy_rule::Z_ZH,
    };

    let plain = dictionary.query("zongguo", "zong'guo", NONE, NO_FUZZY);
    assert_eq!(plain[0].word, "总国", "{:?}", words(&plain));
    assert_eq!(plain[0].source, CandidateSource::Generated);
    assert!(!contains(&plain, "中国"), "{:?}", words(&plain));

    let fuzzy = dictionary.query("zongguo", "zong'guo", NONE, z_zh);
    assert_eq!(
        words(&fuzzy[..3]),
        ["中国", "种过", "总国"],
        "{:?}",
        words(&fuzzy)
    );
    assert!(fuzzy[0].fuzzy && fuzzy[1].fuzzy);
    assert_eq!(fuzzy[0].canonical_pinyin, "zhong'guo");
    assert_eq!(fuzzy[2].source, CandidateSource::Generated);

    let exact = dictionary.query("zhongguo", "zhong'guo", NONE, z_zh);
    assert_eq!(exact[0].word, "中国", "{:?}", words(&exact));
    assert!(!exact[0].fuzzy);

    // 原拼音自己有整词时，哪怕权重低得多也仍是精确先于模糊。
    fixture.insert("zong'guo", "宗国", 10);
    let mut dictionary = QuanpinDictionary::new(&fixture.paths);
    let typed_word = dictionary.query("zongguo", "zong'guo", NONE, z_zh);
    assert_eq!(
        words(&typed_word[..2]),
        ["宗国", "中国"],
        "{:?}",
        words(&typed_word)
    );
    assert!(!typed_word[0].fuzzy && typed_word[1].fuzzy);
}

/// 让位只在整句是替补时发生：首行不是整句、或原拼音有覆盖整个输入的精确词库行（另一种切分的整词也算）时一行不动；补全出的更长词条不算覆盖。
#[test]
fn stand_in_sentence_yields_only_to_whole_input_fuzzy_rows() {
    let sentence = |word: &str| {
        let mut item = WordItem::new(
            "zong'guo",
            word,
            -9000,
            CandidateSource::Generated,
            "zong'guo",
        );
        item.sentence_association = true;
        item
    };
    let row = |pinyin: &str, word: &str, canonical: &str, fuzzy: bool| {
        let mut item = WordItem::new(pinyin, word, 100, CandidateSource::Database, canonical);
        item.fuzzy = fuzzy;
        item
    };

    let mut rows = vec![
        sentence("总国"),
        row("zong'guo", "总国务", "zong'guo'wu", false),
        row("zong'guo", "中国", "zhong'guo", true),
        row("zong'guo", "种过", "zhong'guo", true),
        row("zong", "总", "zong", false),
        row("zong", "中", "zhong", true),
    ];
    yield_stand_in_sentence_to_fuzzy_rows(&mut rows);
    assert_eq!(words(&rows), ["中国", "种过", "总国", "总国务", "总", "中"]);

    let mut answered = vec![
        sentence("总国"),
        row("zong'gu'o", "总古哦", "zong'gu'o", false),
        row("zong'guo", "中国", "zhong'guo", true),
    ];
    yield_stand_in_sentence_to_fuzzy_rows(&mut answered);
    assert_eq!(words(&answered), ["总国", "总古哦", "中国"]);

    let mut dictionary_first = vec![
        row("zong'guo", "宗国", "zong'guo", false),
        sentence("总国"),
        row("zong'guo", "中国", "zhong'guo", true),
    ];
    yield_stand_in_sentence_to_fuzzy_rows(&mut dictionary_first);
    assert_eq!(words(&dictionary_first), ["宗国", "总国", "中国"]);

    yield_stand_in_sentence_to_fuzzy_rows(&mut []);
}

#[test]
fn fuzzy_candidates_do_not_allocate_the_full_path_budget_up_front() {
    let fixture = fuzzy_fixture();
    let mut dictionary = QuanpinDictionary::new(&fixture.paths);
    let candidates = dictionary.fuzzy_candidates(
        "zong'guo",
        FuzzyPinyinOptions {
            rules: fuzzy_rule::ALL,
        },
    );

    assert_eq!(candidates.len(), 1);
    assert!(candidates.capacity() < FUZZY_PATH_BUDGET * FUZZY_ROW_LIMIT);
}

#[test]
fn fuzzy_candidate_rows_reuse_the_first_typed_reading_string() {
    let fixture = fuzzy_fixture();
    let mut dictionary = QuanpinDictionary::new(&fixture.paths);
    let options = FuzzyPinyinOptions {
        rules: fuzzy_rule::ALL,
    };
    let _ = dictionary.fuzzy_candidates("zong'guo", options);
    dictionary.fuzzy_cache.clear();
    // 两个前缀页都在行缓存里，命中时不再展开路径，投影的行与缓存页共用读音、完整拼音和词面（#10457），剩下的申请都不随行数增加。
    let skipped = super::fuzzy_row_projection_tests::skipped_path_allocations(
        &dictionary,
        "zong'guo",
        options,
    );
    let (_, allocations) = crate::ime::personal_rerank::allocations::count(|| {
        let _ = dictionary.fuzzy_candidates("zong'guo", options);
    });
    // un-ong 让 zong 多出 zun 一条展开路径，路径数随之翻倍。
    assert_eq!(skipped, 24, "两个前缀展开路径要申请的次数");
    assert_eq!(
        allocations, 7,
        "模糊候选重复复制了读音、文字字段或查询键: {allocations}"
    );
}

#[test]
fn query_rows_reserve_the_incoming_batch() {
    let mut result = Vec::with_capacity(1);
    result.push(WordItem::new("a", "啊", 1, CandidateSource::Database, "a"));
    let rows: Vec<WordItem> = (0..10)
        .map(|index| {
            WordItem::new(
                "a",
                format!("词{index}"),
                index,
                CandidateSource::Database,
                "a",
            )
        })
        .collect();

    QuanpinDictionary::append_query_rows(&mut result, rows);

    assert_eq!(result.len(), 11);
    assert_eq!(result.capacity(), 11);
}

#[test]
fn query_rows_move_into_an_empty_result_buffer() {
    let rows: Vec<WordItem> = (0..10)
        .map(|index| {
            WordItem::new(
                "a",
                format!("词{index}"),
                index,
                CandidateSource::Database,
                "a",
            )
        })
        .collect();
    let pointer = rows.as_ptr();
    let capacity = rows.capacity();
    let mut result = Vec::new();

    QuanpinDictionary::append_query_rows(&mut result, rows);

    assert_eq!(result.as_ptr(), pointer);
    assert_eq!(result.capacity(), capacity);
}

/// test_fuzzy_pinyin.cpp:265-270: two hundred warm fuzzy queries stay well inside the reference's five-second budget.
#[test]
fn two_hundred_warm_fuzzy_queries_stay_under_budget() {
    let fixture = fuzzy_fixture();
    let mut dictionary = QuanpinDictionary::new(&fixture.paths);
    let all = FuzzyPinyinOptions {
        rules: fuzzy_rule::ALL,
    };
    assert!(contains(
        &dictionary.query("zongguo", "zong'guo", NONE, all),
        "中国"
    ));
    let started = std::time::Instant::now();
    for _ in 0..200 {
        assert!(contains(
            &dictionary.query("zongguo", "zong'guo", NONE, all),
            "中国"
        ));
    }
    assert!(
        started.elapsed() < std::time::Duration::from_secs(5),
        "{:?}",
        started.elapsed()
    );
}

/// QD:89-99, the quanpin side of `a_changed_personal_model_drops_the_scored_series`: once the tables change under the personal model, reading it reloads, the version moves, and the series scored with the old model is dropped.
#[test]
fn a_changed_personal_model_drops_the_scored_series() {
    use crate::user_dictionary::ngram_store::PersonalNgramStore;
    let fixture = Fixture::new();
    fixture
        .insert("ni", "你", 10000)
        .insert("ni", "拟", 9000)
        .insert("hao", "好", 10000)
        .insert("hao", "号", 9000);
    let mut dictionary = QuanpinDictionary::new(&fixture.paths);
    let before = query(&mut dictionary, "nihao", "", NONE);
    let store = PersonalNgramStore::for_journal(&fixture.journal());
    let version = store.version();
    let journal = rusqlite::Connection::open(fixture.journal()).unwrap();
    crate::user_dictionary::journal::ensure_schema(&journal).unwrap();
    journal
        .execute_batch("INSERT INTO personal_bigram VALUES(char(1),'拟',400),('拟','号',400);INSERT INTO personal_trigram VALUES(char(1),'拟','号',400);")
        .unwrap();
    store.invalidate_for_tests();
    let after = query(&mut dictionary, "nihao", "", NONE);
    assert!(
        store.version() > version,
        "the query did not reload the model"
    );
    assert!(
        contains(&after, "拟号") && !contains(&before, "拟号"),
        "the answer scored with the old model was kept: {:?} then {:?}",
        words(&before),
        words(&after)
    );
}

/// 行缓存（词网格跨度、切分、长词）命中时必须和此刻直接查库一样：别的连接写过词典之后，下一次真正计算的查询要用上新行，哪怕它要的跨度上一次查询刚缓存过。
#[test]
fn row_caches_see_rows_another_connection_wrote() {
    let fixture = Fixture::new();
    fixture
        .insert("wo", "我", 1000)
        .insert("ni", "你", 1000)
        .insert("hao", "好", 1000)
        .insert("ni'hao", "你好", 1000);
    let sentence = |items: &[WordItem]| {
        items
            .iter()
            .find(|item| item.source == CandidateSource::Generated)
            .map(|item| item.word.to_string())
    };
    let mut dictionary = QuanpinDictionary::new(&fixture.paths);
    // 缓存 `ni'hao` 等跨度的行。
    let warm = query(&mut dictionary, "nihaowo", "ni'hao'wo", NONE);
    assert_eq!(sentence(&warm).as_deref(), Some("你好我"));

    fixture.insert("ni'hao", "拟好", 1_000_000);
    let after = query(&mut dictionary, "wonihao", "wo'ni'hao", NONE);
    assert_eq!(sentence(&after).as_deref(), Some("我拟好"));
    // 一个从没缓存过任何东西的词典给出同样的答案。
    let mut fresh = QuanpinDictionary::new(&fixture.paths);
    assert_eq!(query(&mut fresh, "wonihao", "wo'ni'hao", NONE), after);

    // 批开始时同样要对版本：`wo'ni` 这个跨度上一次查询刚缓存过（当时没有行）。
    fixture.insert("wo'ni", "沃尼", 1_000_000);
    let mut batch = dictionary.row_cache_batch();
    let batched = query(&mut batch, "haowoni", "hao'wo'ni", NONE);
    drop(batch);
    assert_eq!(sentence(&batched).as_deref(), Some("好沃尼"));
    let mut fresh = QuanpinDictionary::new(&fixture.paths);
    assert_eq!(query(&mut fresh, "haowoni", "hao'wo'ni", NONE), batched);
}

/// 别的连接能否立刻提交一次写入（不忙等），用来探测词典上有没有留着读锁。
fn writer_gets_in(fixture: &Fixture, table: &str) -> bool {
    let writer = fixture.connection();
    writer.busy_timeout(Duration::ZERO).unwrap();
    writer
        .execute_batch(&format!("CREATE TABLE {table} (x)"))
        .is_ok()
}

/// 批里的查询 panic、宿主在 FFI 边界接住后继续运行时，读事务和共享锁不能留在连接上，否则别的连接一直写不进词典。
#[test]
fn row_cache_batch_releases_the_read_lock_when_a_query_panics() {
    let fixture = Fixture::new();
    fixture.insert("ni", "你", 1000);
    let mut dictionary = QuanpinDictionary::new(&fixture.paths);

    let batch = dictionary.row_cache_batch();
    // 批存活期间确实拿着共享锁，下面的断言才有意义。
    assert!(!writer_gets_in(&fixture, "while_batched"));
    drop(batch);

    let unwound = std::panic::catch_unwind(std::panic::AssertUnwindSafe(|| {
        let mut batch = dictionary.row_cache_batch();
        query(&mut batch, "ni", "ni", NONE);
        panic!("query failed mid-refresh");
    }));
    assert!(unwound.is_err());
    assert!(writer_gets_in(&fixture, "after_panic"));
    assert!(dictionary.row_cache_batch.is_none());
}

/// 回滚日志模式下读事务挡住别的连接提交；一次很长的批要分段提交，让等着写的连接在它的忙等待时间内写进去，而不是等整个批结束。
#[test]
fn long_row_cache_batch_lets_a_waiting_writer_commit() {
    let fixture = Fixture::new();
    fixture.insert("ni", "你", 1000);
    let mut dictionary = QuanpinDictionary::new(&fixture.paths);
    let mut batch = dictionary.row_cache_batch();

    let database = fixture.database();
    let writer = std::thread::spawn(move || {
        let connection = rusqlite::Connection::open(database).unwrap();
        // 和词典连接一样的忙等待上限。
        connection
            .busy_timeout(crate::dictionary::pinyin::BUSY_TIMEOUT)
            .unwrap();
        connection.execute_batch("CREATE TABLE waiting_writer (x)")
    });
    let deadline = Instant::now() + Duration::from_secs(2);
    while !writer.is_finished() && Instant::now() < deadline {
        std::thread::sleep(ROW_CACHE_BATCH_SPAN / 2);
        // 每次真正计算查询前都会走这里。
        batch.validate_row_caches();
    }
    assert!(writer.is_finished(), "the batch held the read lock for 2 s");
    assert!(writer.join().unwrap().is_ok());
    drop(batch);
}

#[path = "path_page_compaction_tests.rs"]
mod path_page_compaction_tests;
