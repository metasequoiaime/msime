//! `QuanpinEngine` (`R/quanpin/engine.cpp`): helpcode filtering and reordering on top of the dictionary (quanpin.md §8), and the initial-candidate expansion gate (§11.5).

use std::collections::HashMap;

use crate::dictionary::DictRow;
use crate::error::Result;
use crate::helpcode::{
    filter_candidates_with_single_helpcode, filter_double_helpcode_candidates,
    reorder_single_helpcode_candidates, HelpcodeKeymap,
};
use crate::lattice::decode::PinnedSpan;
use crate::local::chaizi::component_filter;
use crate::paths::RuntimePaths;
use crate::pinyin::active_helpcode::{detect_active_helpcode_length, strip_active_helpcodes};
use crate::pinyin::segment::{cut_pinyin_by_mode, join_segments, split_segments, CutMode};
use crate::types::{request_autocorrect_mask, CandidateSource, QueryRequest, SchemeType, WordItem};

use super::QuanpinDictionary;

pub struct QuanpinEngine {
    dictionary: QuanpinDictionary,
}

#[cfg(test)]
#[path = "engine/initial_helpcode_tests.rs"]
mod initial_helpcode_tests;

impl QuanpinEngine {
    pub fn new(paths: &RuntimePaths) -> Self {
        Self {
            dictionary: QuanpinDictionary::new(paths),
        }
    }

    /// 全拼词库的粗俗词表，见 `QuanpinDictionary::offensive_words`。
    pub(crate) fn offensive_words(&self) -> &crate::lattice::offensive::OffensiveWords {
        self.dictionary.offensive_words()
    }

    /// Double helpcode: query the base and keep matches; single: query the base and reorder; otherwise query the raw input with its segmentation, mask and fuzzy options (QE:39-81). Empty for an invalid request. 带部件辅助段（`QueryRequest::component_filter_parts`）时，再只留末字的部件对得上的行。
    ///
    /// Without a keymap every helpcode matches nothing: a double helpcode leaves no rows and a single one leaves the order alone. The reference fell back to a process-wide default table here, which the port does not keep; the session always passes the keymap it loaded.
    pub fn query(
        &mut self,
        request: &QueryRequest,
        keymap: Option<&HelpcodeKeymap>,
    ) -> Vec<WordItem> {
        if !request.valid {
            return Vec::new();
        }
        // Each setter is a no-op when the value is unchanged, so this costs nothing per keystroke. The association options and the context select the series slot rather than clearing it; only a change of the sentence-alternatives answer clears the cached lists.
        self.dictionary
            .set_sentence_alternatives(request.sentence_alternatives);
        self.dictionary.set_sentence_pool(request.sentence_pool);
        self.dictionary
            .set_sentence_scorer(&request.sentence_scorer);
        self.dictionary
            .set_sentence_association(request.sentence_association.clone());
        self.dictionary.set_first_page_rows(request.first_page_rows);
        self.dictionary
            .set_rescoring_context(&request.rescoring_context);

        let rows = self.query_rows(request, keymap);
        if request.component_filter_parts.is_empty() {
            return rows;
        }
        // 部件辅助段只筛选，不改顺序（#11804）；反引号前的拼音已经由 `query_rows` 查完。
        let mut rows = rows;
        if request.raw_input.len() == 1 {
            // 单字母音节（`a`、`e`）的首屏只有 24 行，筛之前补全，要找的生僻字往往在后面。
            self.dictionary.complete_initial_candidates(
                &request.raw_input,
                &request.segmentation,
                request_autocorrect_mask(
                    request.enable_quanpin_autocorrect_transposition,
                    request.enable_quanpin_autocorrect_neighbor,
                ),
                &mut rows,
            );
        }
        component_filter(rows, &request.component_filter_parts)
    }

    /// `query` 在部件辅助段筛选之前的那一步：辅助码筛选或重排，没有辅助码时按原文查。
    fn query_rows(
        &mut self,
        request: &QueryRequest,
        keymap: Option<&HelpcodeKeymap>,
    ) -> Vec<WordItem> {
        let types = request_autocorrect_mask(
            request.enable_quanpin_autocorrect_transposition,
            request.enable_quanpin_autocorrect_neighbor,
        );
        let helpcode_length = if request.enable_quanpin_helpcode {
            detect_active_helpcode_length(&request.raw_input, &request.raw_input_with_cases)
        } else {
            0
        };
        if helpcode_length == 0 {
            return self.dictionary.query(
                &request.raw_input,
                &request.segmentation,
                types,
                request.fuzzy_pinyin,
            );
        }

        let base = strip_active_helpcodes(&request.raw_input, &request.raw_input_with_cases);
        // 有效辅助码跟在完整拼音后，基础段一定有切分；纠错关闭时改用字面切分，不启用纠错别名。
        let base_cut_mode = if types == 0 {
            CutMode::Greedy
        } else {
            CutMode::Correction
        };
        let base_segmentation = cut_pinyin_by_mode(&base, base_cut_mode)
            .first()
            .map(|segments| join_segments(segments))
            .unwrap_or_default();
        let codes = &request.raw_input[request.raw_input.len() - helpcode_length..];
        let mut rows =
            self.dictionary
                .query(&base, &base_segmentation, types, request.fuzzy_pinyin);
        // 有效辅助码已保证基础读音完整；单字母不能沿用首屏的 24 行截断。
        if base.len() == 1 {
            self.dictionary.complete_initial_candidates(
                &base,
                &base_segmentation,
                types,
                &mut rows,
            );
        }
        let empty = HelpcodeKeymap::default();
        let keymap = keymap.unwrap_or(&empty);
        let demote_first = request.helpcode_demote_first;
        if helpcode_length == 2 {
            filter_double_helpcode_candidates(rows, codes, keymap, demote_first)
        } else if request.strict_quanpin_helpcode {
            filter_candidates_with_single_helpcode(rows, codes, keymap)
        } else {
            reorder_single_helpcode_candidates(rows, codes, keymap, demote_first)
        }
    }

    /// Only for a quanpin request with no active helpcode whose first segment is one letter (QE:83-98).
    pub fn expand_initial_candidates(
        &mut self,
        request: &QueryRequest,
        candidates: &mut Vec<WordItem>,
    ) -> bool {
        if request.scheme != SchemeType::Quanpin
            || !request.component_filter_parts.is_empty()
            || (request.enable_quanpin_helpcode
                && detect_active_helpcode_length(&request.raw_input, &request.raw_input_with_cases)
                    > 0)
        {
            return false;
        }
        let segments = split_segments(&request.segmentation);
        match segments.first() {
            Some(first) if first.len() == 1 => self.dictionary.expand_initial_candidates(
                &request.raw_input,
                &request.segmentation,
                request_autocorrect_mask(
                    request.enable_quanpin_autocorrect_transposition,
                    request.enable_quanpin_autocorrect_neighbor,
                ),
                first,
                candidates,
            ),
            _ => false,
        }
    }

    /// Put online rows into the series cache slot the request's query used, so they show on the next refresh.
    pub fn insert_online_words(
        &mut self,
        request: &QueryRequest,
        words: &[String],
        source: CandidateSource,
    ) -> bool {
        self.dictionary.insert_online_words(
            &request.raw_input,
            &request.segmentation,
            request_autocorrect_mask(
                request.enable_quanpin_autocorrect_transposition,
                request.enable_quanpin_autocorrect_neighbor,
            ),
            words,
            source,
        )
    }

    pub fn clear_online_candidates(&mut self, source: CandidateSource) {
        self.dictionary.clear_online_candidates(source);
    }

    pub fn find_candidate(&self, key: &str, value: &str) -> Option<WordItem> {
        self.dictionary.find_candidate(key, value)
    }

    pub fn knows_han_char(&self, han: &str) -> bool {
        self.dictionary.knows_han_char(han)
    }

    pub fn best_weights(&self, keys: &[String]) -> HashMap<String, i64> {
        self.dictionary.best_weights(keys)
    }

    pub fn create_word_from_canonical_pinyin(&mut self, pinyin: &str, word: &str) -> Result<()> {
        self.dictionary
            .create_word_from_canonical_pinyin(pinyin, word)
    }

    pub fn conversion_rows(&mut self, span: &[String], limit: usize) -> Vec<DictRow> {
        self.dictionary.conversion_rows(span, limit)
    }

    pub fn convert_pinned(&mut self, syllables: &[String], pins: &[PinnedSpan]) -> Vec<PinnedSpan> {
        self.dictionary.convert_pinned(syllables, pins)
    }

    /// 带神经重排的钉住转换，供中英混输里的中文段复用整句的键盘句子模型。
    pub fn convert_pinned_reranked(
        &mut self,
        syllables: &[String],
        pins: &[PinnedSpan],
    ) -> Vec<PinnedSpan> {
        self.dictionary.convert_pinned_reranked(syllables, pins)
    }

    /// 打开键盘句子模型重排（`SentenceAssociationOptions::neural_keyboard`）时加载模型。
    /// 给的是引用：选项没变时不再复制一份。混输每次候选查询都会同步一次，这条路径按分配次数计预算。
    pub fn set_sentence_association_ref(
        &mut self,
        options: &crate::types::SentenceAssociationOptions,
    ) {
        self.dictionary.set_sentence_association_ref(options);
    }

    /// 神经重排依赖的上文语境。
    pub fn set_rescoring_context(&mut self, context: &str) {
        self.dictionary.set_rescoring_context(context);
    }

    /// 拼整句时给前缀打分的模型，混输中文段与 26 键全拼共用。
    pub fn set_sentence_scorer(&mut self, scorer: &crate::ordering::SentenceScorerHandle) {
        self.dictionary.set_sentence_scorer(scorer);
    }

    pub fn reset_cache(&mut self) {
        self.dictionary.reset_cache()
    }
}

#[cfg(test)]
mod tests {
    use std::collections::HashMap;

    use super::*;
    use crate::quanpin::fixture::Fixture;
    use crate::quanpin::QuanpinScheme;
    use crate::types::SchemeKey;

    fn request_with_helpcode(text: &str, enabled: bool) -> QueryRequest {
        let mut scheme = QuanpinScheme::new();
        for byte in text.bytes() {
            scheme.handle_key(if byte == b'\'' {
                SchemeKey::Apostrophe
            } else {
                SchemeKey::Letter(byte)
            });
        }
        let mut request = QueryRequest {
            enable_quanpin_helpcode: enabled,
            ..QueryRequest::default()
        };
        scheme.build_request_into(&mut request);
        request.sentence_alternatives = true;
        request
    }

    fn request(text: &str) -> QueryRequest {
        request_with_helpcode(text, true)
    }

    fn words(items: &[WordItem]) -> Vec<&str> {
        items.iter().map(|item| item.word.as_str()).collect()
    }

    fn keymap() -> HelpcodeKeymap {
        HelpcodeKeymap::from_codes(HashMap::from([
            ("你".to_string(), "rx".to_string()),
            ("拟".to_string(), "sy".to_string()),
            ("好".to_string(), "nz".to_string()),
        ]))
    }

    fn fixture() -> Fixture {
        let fixture = Fixture::new();
        fixture
            .insert("ni", "你", 8000)
            .insert("ni", "拟", 7000)
            .insert("ni'hao", "你好", 10_000)
            .insert("ni'hao", "拟好", 30);
        fixture
    }

    #[test]
    fn quanpin_retroflex_abbreviations_keep_both_initial_readings() {
        let fixture = Fixture::new();
        fixture
            .insert("zhong'hua'ren'min'gong'he'guo", "中华人民共和国", 10_000)
            .insert("shang'hai'da'xue", "上海大学", 9_000)
            .insert("shang'hao", "上好", 8_500)
            .insert("zhi'shi", "知识", 8_000)
            .insert("zhong'hua'shi", "中华市", 7_500)
            .insert("zhi'shi'hai", "知识海", 7_500)
            .insert("cheng'shi", "城市", 7_000)
            .insert("zhong'guo", "中国", 6_000)
            .insert("ni'hao", "你好", 5_000)
            .insert("wei'shen'me", "为什么", 4_000)
            .insert("zhi", "知", 3_000)
            .insert("chi", "吃", 3_000)
            .insert("shi", "是", 3_000);
        let mut engine = QuanpinEngine::new(&fixture.paths);
        for (input, expected) in [
            ("zhrmghg", "中华人民共和国"),
            ("z'hrmghg", "中华人民共和国"),
            ("shdx", "上海大学"),
            ("s'hdx", "上海大学"),
            ("zhsh", "知识"),
            ("chsh", "城市"),
            ("zhg", "中国"),
            ("zh'g", "中国"),
            ("nh", "你好"),
            ("wsm", "为什么"),
            ("zhongguo", "中国"),
            ("zhi", "知"),
            ("chi", "吃"),
            ("shi", "是"),
        ] {
            let mut request = request_with_helpcode(input, false);
            request.enable_quanpin_autocorrect_transposition = false;
            request.enable_quanpin_autocorrect_neighbor = false;
            let candidates = engine.query(&request, None);
            let candidate = candidates
                .iter()
                .find(|candidate| candidate.word == expected);
            assert!(
                candidate.is_some(),
                "{input} 缺少 {expected}: {candidates:?}"
            );
            let candidate = candidate.unwrap();
            assert_eq!(candidate.pinyin.replace('\'', ""), input.replace('\'', ""));
            assert!(candidate.corrected_from.is_empty());
            if matches!(input, "zhongguo" | "zhi" | "chi" | "shi") {
                assert_eq!(candidates[0].word, expected, "完整全拼必须优先");
            }
        }
        let mixed = engine.query(&request_with_helpcode("zhsh", false), None);
        assert!(words(&mixed).contains(&"中华市"));
        assert!(words(&mixed).contains(&"知识海"));
        let manual = engine.query(&request_with_helpcode("zh'sh", false), None);
        assert!(words(&manual).contains(&"知识"));
        assert!(!words(&manual).contains(&"中华市"));
        assert!(!words(&manual).contains(&"知识海"));
        for input in ["shnaghao", "sahnghao"] {
            let mut request = request_with_helpcode(input, false);
            request.enable_quanpin_autocorrect_transposition = false;
            request.enable_quanpin_autocorrect_neighbor = false;
            QuanpinScheme::apply_literal_segmentation(&mut request);
            let candidates = engine.query(&request, None);
            assert!(
                !words(&candidates).contains(&"上好"),
                "{input}: {candidates:?}"
            );
        }
    }

    #[test]
    fn invalid_request_answers_nothing() {
        let fixture = fixture();
        let mut engine = QuanpinEngine::new(&fixture.paths);
        assert!(engine.query(&QueryRequest::default(), None).is_empty());
    }

    #[test]
    fn double_helpcode_filters_the_base_query() {
        let fixture = fixture();
        let mut engine = QuanpinEngine::new(&fixture.paths);
        let keymap = keymap();
        // 你好: first code r, last code n.
        let rows = engine.query(&request("nihaoRN"), Some(&keymap));
        assert_eq!(words(&rows), ["你好"]);
        assert!(engine.query(&request("nihaoRN"), None).is_empty());
    }

    #[test]
    fn single_helpcode_reorders_the_base_query() {
        let fixture = fixture();
        let mut engine = QuanpinEngine::new(&fixture.paths);
        let keymap = keymap();
        let rows = engine.query(&request("niS"), Some(&keymap));
        assert_eq!(words(&rows)[0], "拟");
        let plain = engine.query(&request("niS"), None);
        assert_eq!(words(&plain)[0], "你");
    }

    #[test]
    fn helpcode_switch_off_queries_the_letters_as_typed() {
        let fixture = fixture();
        let mut engine = QuanpinEngine::new(&fixture.paths);
        let keymap = keymap();
        let disabled = request_with_helpcode("nihaoRN", false);
        let rows = engine.query(&disabled, Some(&keymap));
        assert_eq!(disabled.segmentation, "ni'hao'r'n");
        assert!(words(&rows).contains(&"你好"));
        assert!(words(&rows).contains(&"拟好"));
    }

    #[test]
    fn expansion_gate_needs_a_quanpin_single_letter_without_helpcode() {
        let fixture = Fixture::new();
        for i in 0..30 {
            fixture.insert("ni", &format!("n{i}"), 1_000 - i);
        }
        let mut engine = QuanpinEngine::new(&fixture.paths);
        let single = request("n");
        let mut rows = engine.query(&single, None);
        assert_eq!(rows.len(), 24);

        let mut shuangpin = single.clone();
        shuangpin.scheme = SchemeType::Shuangpin;
        assert!(!engine.expand_initial_candidates(&shuangpin, &mut rows));
        assert!(!engine.expand_initial_candidates(&request("ni"), &mut rows));
        assert!(engine.expand_initial_candidates(&single, &mut rows));
        assert_eq!(rows.len(), 30);
    }

    #[test]
    fn single_helpcode_keeps_the_original_first_match_for_quanpin() {
        let fixture = Fixture::new();
        fixture.insert("ni", "你", 8000).insert("ni", "拟", 7000);
        let keymap = HelpcodeKeymap::from_codes(HashMap::from([
            ("你".to_string(), "sr".to_string()),
            ("拟".to_string(), "sx".to_string()),
        ]));
        let mut engine = QuanpinEngine::new(&fixture.paths);
        let rows = engine.query(&request("niS"), Some(&keymap));
        assert_eq!(words(&rows), ["你", "拟"]);
        // 打开原首选退避后，命中的原首选退到其他命中行之后。
        let mut demoting = request("niS");
        demoting.helpcode_demote_first = true;
        let rows = engine.query(&demoting, Some(&keymap));
        assert_eq!(words(&rows), ["拟", "你"]);
    }

    #[test]
    fn double_helpcode_keeps_the_base_order_for_quanpin() {
        let fixture = Fixture::new();
        fixture
            .insert("ni'hao", "你好", 10_000)
            .insert("ni'hao", "拟好", 30);
        let keymap = HelpcodeKeymap::from_codes(HashMap::from([
            ("你".to_string(), "rx".to_string()),
            ("拟".to_string(), "ry".to_string()),
            ("好".to_string(), "nz".to_string()),
        ]));
        let mut engine = QuanpinEngine::new(&fixture.paths);
        let rows = engine.query(&request("nihaoRN"), Some(&keymap));
        assert_eq!(words(&rows), ["你好", "拟好"]);
        let mut demoting = request("nihaoRN");
        demoting.helpcode_demote_first = true;
        let rows = engine.query(&demoting, Some(&keymap));
        assert_eq!(words(&rows), ["拟好", "你好"]);
    }

    /// With the keyboard model loaded the trimmed context is part of the series slot: an online row is read back only under the context it was stored with, and a store lands in the slot of the last query's context. Fails if `query` stops passing the request's context to the dictionary. Needs the keyboard model in `MSIME_EVAL_RESOURCES`.
    #[test]
    fn online_rows_follow_the_reranker_context_slot() {
        let model =
            match crate::lattice::neural::test_model_path(crate::assets::NEURAL_MODEL_KEYBOARD) {
                Ok(model) => model,
                Err(reason) => {
                    eprintln!("skipped: {reason}");
                    return;
                }
            };
        let fixture = fixture();
        std::fs::copy(
            &model,
            fixture.paths.resource(crate::assets::NEURAL_MODEL_KEYBOARD),
        )
        .expect("model copy");
        let mut engine = QuanpinEngine::new(&fixture.paths);
        let mut typed = request("nihao");
        typed.sentence_association = crate::types::SentenceAssociationOptions {
            neural_keyboard: true,
            ..crate::types::SentenceAssociationOptions::default()
        };
        let mut query = |engine: &mut QuanpinEngine, context: &str| {
            typed.rescoring_context = context.into();
            let rows = engine.query(&typed, None);
            (typed.clone(), rows)
        };

        let (asked, _) = query(&mut engine, "上文");
        assert!(engine.insert_online_words(
            &asked,
            &["甲".to_string()],
            CandidateSource::AiSuggestion
        ));
        assert!(words(&query(&mut engine, "上文").1).contains(&"甲"));
        assert!(!words(&query(&mut engine, "另一段上文").1).contains(&"甲"));
        assert!(words(&query(&mut engine, "上文").1).contains(&"甲"));

        let (asked, _) = query(&mut engine, "别处");
        assert!(engine.insert_online_words(
            &asked,
            &["乙".to_string()],
            CandidateSource::AiSuggestion
        ));
        assert!(words(&query(&mut engine, "别处").1).contains(&"乙"));
        assert!(!words(&query(&mut engine, "上文").1).contains(&"乙"));
    }
}
