//! Learning on commit (core-session.md §7.3-§7.5, overlays.md §3.3, §9.2, §9.4): frequency adjustment, sentence and online-row phrases, accepted typos, rejected corrections, pick pairs and personal context. Every failure becomes the matching `diagnostics` string on the key result; learning never blocks the commit.
//!
//! A `Session` always configures frequency adjustment (session.cpp:21-23 rejects invalid options instead), so the reference's unconfigured compatibility path, which bumped a picked row to its key's maximum plus one, is unreachable and not ported.

use std::{borrow::Cow, time::Duration};

use crate::time::Instant;

use super::composition::{
    append_canonical_pinyin, fold_autocorrect_letters, normalize_canonical_pinyin_for_word,
};
use super::input::InputSession;
use crate::assets;
use crate::diagnostics;
use crate::ime::queries::{counts_toward_quick_phrase_slot, spells_whole_syllables};
use crate::lattice::offensive::is_offensive_english;
use crate::lattice::personal::PersonalTransition;
use crate::local::jianpin::jianpin_ranking_context;
use crate::pinyin::autocorrect::autocorrect_suppression_key;
use crate::pinyin::segment::split_segments;
use crate::pinyin::syllables::normalize_umlaut_aliases;
use crate::pinyin::typos::syllable_typo_kind;
use crate::shuangpin::typo_edges::{touch_correction_pairs, CorrectionPair, LearnedTypos};
use crate::text::{count_utf8_chars, is_all_han, is_han};
use crate::types::{
    CandidateSource, FrequencyAdjustmentMode, FrequencyAdjustmentOptions, LocalInputMode,
    PersonalDictionaryKind, SchemeType, ShuangpinProfileKind, WordItem,
};
use crate::user_dictionary::journal::is_user_deleted;
use crate::user_dictionary::picks::{clear_pick_transition, record_pick_transition};
use crate::user_dictionary::ranking::{
    adjust_candidate_ranking, adjust_english_candidate_ranking, learn_quick_phrase_bypass,
    learn_quick_phrase_selection, learn_short_mixed_english_ranking,
    promote_default_above_prefix_group, RankingRequest,
};
use crate::user_dictionary::typo_profile::{
    is_storable_autocorrect_suppression, is_storable_shuangpin_suppression, ShuangpinTypoOutcome,
};

/// Match the engine's own maximum stored phrase width. Longer generated sentences are useful for this commit only and would otherwise grow the user dictionary without bound (ISC:51-53).
pub const MAX_LEARNED_SENTENCE_SYLLABLES: usize = 7;
/// Two explicit picks from separate compositions become one word after the same pair has been seen this many times.
pub const PICK_PAIR_WORD_THRESHOLD: i64 = 3;
pub const MAX_PICK_PAIR_WORD_CHARS: usize = 4;
/// Hosts do not report everything between two compositions (their own English mode, modifier shortcuts, caret moves by mouse), so picks further apart than this are not treated as one phrase.
pub const PICK_PAIR_MAX_GAP_SECONDS: u64 = 10;
/// 五笔累积段整段的字数上限，与引擎自己能存的词宽同级，封住 `pick_transitions` 单键尺寸。
pub const MAX_WUBI_RUN_CHARS: usize = 12;
/// 五笔累积段的片段数上限。与字数上限、素材规则叠加兜底：12 字里放不下 8 个多字片段，单字片段又被素材规则限制，8 片段单独触发不到，留着防将来上限改动后段无限变宽。
pub const MAX_WUBI_RUN_PIECES: usize = 8;
/// 五笔累积段在 `pick_transitions` 里的 `previous_key` 与 `previous_value` 哨兵。拼音凑对键全是规范拼音（小写字母和 `'`），含连字符的它不会撞；`previous_value` 也填它而不留空，空串过不了 `habit_is_storable`，本地备份导出时整行会被跳过。
pub const WUBI_RUN_SENTINEL: &str = "wubi-run";

/// An explicit pick among alternatives says more than accepting a decoded sentence, so it counts twice (IS:1181).
pub(super) const DICTIONARY_PICK_TIMES: u32 = 2;

/// Split and umlaut-normalised syllables of a reading.
fn normalized_syllables(pinyin: &str) -> Vec<String> {
    let mut segments = split_segments(pinyin);
    normalize_umlaut_aliases(&mut segments);
    segments
}

/// 只需判断句子长度时统计分隔符，避免为每个音节复制字符串。
fn segment_count(pinyin: &str) -> usize {
    if pinyin.is_empty() {
        0
    } else {
        pinyin.bytes().filter(|&byte| byte == b'\'').count() + 1
    }
}

fn join_words(first: &str, second: &str) -> String {
    let mut word = String::with_capacity(first.len() + second.len());
    word.push_str(first);
    word.push_str(second);
    word
}

fn english_context_key(context: &str) -> String {
    let mut key = String::with_capacity("english:".len() + context.len());
    key.push_str("english:");
    key.extend(
        context
            .chars()
            .map(|character| character.to_ascii_lowercase()),
    );
    key
}

/// 只复制实际参与排名的行，避免先复制完整排序列表再筛选一遍。
fn clone_matching_rows(
    ordered: &[WordItem],
    mut matches: impl FnMut(&WordItem) -> bool,
) -> Vec<WordItem> {
    ordered
        .iter()
        .filter(|item| matches(item))
        .cloned()
        .collect()
}

impl InputSession {
    /// input_session.cpp:1274-1319; `index` is in ranking order.
    pub(super) fn learn_candidate(&mut self, index: usize) -> Option<String> {
        // 五笔的临时拼音反查只是查编码：选中的拼音词不调词频、不记整句，免得一次查询改了拼音的排序。
        if !self.learning_enabled || self.engine.wubi_pinyin_lookup_active() {
            return None;
        }
        let quick_phrase = self.learn_quick_phrase_order(index);
        let shuangpin_typo = self.learn_shuangpin_touch_correction(index);
        let ranked = self.learn_ranked_candidate(index);
        quick_phrase.or(ranked).or(shuangpin_typo)
    }

    /// 快捷短语参与调频（`mixed_input.quick_phrase_frequency`，Windows `utility.quick_phrase_frequency`）：组在普通候选里时，选中组内短语让整组按调频规则前移，越过整组选普通候选让整组后退一格、最多退到首页末位（`learn_quick_phrase_order`，input_session.cpp:1054-1096）。
    fn learn_quick_phrase_order(&mut self, index: usize) -> Option<String> {
        if self.quick_phrase_first
            || !self.quick_phrase_frequency
            || self.frequency.mode == FrequencyAdjustmentMode::Disabled
            || !self.quick_phrase_candidates
            || self.local_mode != LocalInputMode::None
            || self.dedicated_english
            || self.prefix_active
        {
            return None;
        }
        let code = self.engine.request().raw_input.clone();
        if code.is_empty() || !code.bytes().all(|byte| byte.is_ascii_lowercase()) {
            return None;
        }
        let ordered = self.ranking_list();
        let selected = ordered.get(index)?;
        let uses_learned_slot = |item: &WordItem| {
            item.source == CandidateSource::QuickPhrase
                && self
                    .queries
                    .quick_phrase_position(&code, &item.word)
                    .is_none()
        };
        let group_start = ordered.iter().position(uses_learned_slot)?;
        let slot = ordered[..group_start]
            .iter()
            .filter(|item| counts_toward_quick_phrase_slot(item))
            .count();
        let journal = self.journal_path().to_owned();
        if selected.source == CandidateSource::QuickPhrase {
            if !uses_learned_slot(selected) {
                return None;
            }
            let first_in_group = index == group_start;
            // 组在首位、选的又是组内第一条：这就是默认上屏的那一个，没有可学的。
            if slot == 0 && first_in_group {
                return None;
            }
            let main_db = self.paths.dictionary(assets::MAIN_DICTIONARY);
            return learn_quick_phrase_selection(
                &main_db,
                &journal,
                &code,
                &selected.word,
                first_in_group,
                slot,
                &self.frequency,
            )
            .err()
            .map(|_| diagnostics::FREQUENCY_NOT_PERSISTED.to_owned());
        }
        if !counts_toward_quick_phrase_slot(selected) {
            return None;
        }
        let ordinary_rank = ordered[..index]
            .iter()
            .filter(|item| counts_toward_quick_phrase_slot(item))
            .count();
        let max_slot = self.first_page_rows.saturating_sub(1);
        learn_quick_phrase_bypass(
            &journal,
            &code,
            ordinary_rank,
            slot,
            max_slot,
            &self.frequency,
        )
        .err()
        .map(|_| diagnostics::FREQUENCY_NOT_PERSISTED.to_owned())
    }

    fn learn_ranked_candidate(&mut self, index: usize) -> Option<String> {
        let selected_source = self.ranking_list().get(index)?.source;
        let temporary_english = self.local_mode == LocalInputMode::TemporaryEnglish;
        if selected_source == CandidateSource::EnglishDictionary
            && self.frequency.mode != FrequencyAdjustmentMode::Disabled
            && index != 0
        {
            if self.dedicated_english || temporary_english {
                return self.adjust_english_frequency(index, self.frequency, false, false);
            }
            let selected = &self.ranking_list()[index];
            let code = &self.engine.request().raw_input;
            if self.local_mode == LocalInputMode::None
                && !self.prefix_active
                && !self.has_active_helpcode()
                && (2..=4).contains(&code.len())
                && code.len() < self.english_options.minimum_prefix
                && code.as_str() == selected.pinyin.as_str()
                && !is_offensive_english(&selected.word)
                && !spells_whole_syllables(code, self.scheme(), self.shuangpin_profile())
            {
                return self.adjust_english_frequency(index, self.frequency, false, true);
            }
        }
        // Generated/Fallback and injected online sentences are not dictionary rows, so frequency adjustment has nowhere to persist them. Store the selected sentence as a user phrase instead. This applies even at index zero and is independent of the frequency-adjustment mode.
        if selected_source.is_sentence_learning() {
            return self.learn_sentence_candidate(index);
        }
        // 英文、日文或连续混合行占了首位时，紧跟在这些领先行后面的那一行才是拼音给的首选：选它仍是默认的选择，不调词频，也不写日志。
        let leading = self
            .ranking_list()
            .iter()
            .take_while(|item| {
                matches!(
                    item.source,
                    CandidateSource::EnglishDictionary
                        | CandidateSource::MixedJapanese
                        | CandidateSource::Multilingual
                )
            })
            .count();
        let default_behind_leaders = leading > 0 && index == leading;
        if !selected_source.is_dictionary()
            || !self
                .engine
                .current_scheme_type()
                .learns_into_main_dictionary()
        {
            return None;
        }
        if self.frequency.mode == FrequencyAdjustmentMode::Disabled {
            return None;
        }
        // 默认上屏（第 0 条，或混输里紧跟英文、日文行的那条拼音首选）以前什么也不记：它已经是自己完整编码的首位，没有往上挪的座位。同一个词在更短的编码下却要和别的词按权重竞争（#11955：ciku 上屏的词库，打 cik 时排第三），所以这里把它抬到那个短编码的那一组之上。
        if index == 0 || default_behind_leaders {
            return self.promote_default_candidate(index, self.frequency);
        }
        self.adjust_candidate_frequency(index, self.frequency, false)
    }

    /// input_session.cpp:1352-1412, with the ranking set filtered to the selected row's producer in mixed wubi.
    pub(super) fn adjust_candidate_frequency(
        &mut self,
        index: usize,
        options: FrequencyAdjustmentOptions,
        force_top: bool,
    ) -> Option<String> {
        // Ranks are read from the order before personal context reordering.
        let ordered = self.ranking_list();
        let selected = ordered.get(index)?;
        let user_db = self.journal_path();
        if selected.source == CandidateSource::EnglishDictionary {
            return self.adjust_english_frequency(index, options, force_top, false);
        }

        let super_jianpin = self.local_mode == LocalInputMode::SuperJianpin;
        // In a mixed wubi list the selected row's producer decides: a quanpin row is ranked, keyed and stored as pinyin, and only a row the wubi table answered is ranked under the code itself (overlays.md §3.3). The pinyin fallback reuses the context the fixed positions are written under, otherwise a pinned candidate would not be recognised here.
        let wubi = Self::is_wubi_native_candidate(selected);
        let pinyin_fallback = self.is_wubi() && !wubi;
        let request = self.engine.request();
        let mut context_key = if super_jianpin {
            jianpin_ranking_context(
                self.local_preedit.get(1..).unwrap_or_default(),
                self.scheme(),
                self.shuangpin_profile(),
            )
        } else if wubi {
            request.raw_input.clone()
        } else if pinyin_fallback {
            self.position_context(false, false).into_owned()
        } else {
            request.normalized_segmentation.clone()
        };
        if !super_jianpin && context_key.is_empty() {
            context_key = self.engine.request().segmentation.clone();
        }
        let wubi_row = wubi && !super_jianpin;
        let entry_key = if wubi_row {
            selected.pinyin.as_str()
        } else if selected.canonical_pinyin.is_empty() {
            context_key.as_str()
        } else {
            selected.canonical_pinyin.as_str()
        };
        let mixed_wubi = self.is_wubi();
        let ranked_storage;
        let ranked = if mixed_wubi {
            ranked_storage = clone_matching_rows(ordered, |item| item.scheme == selected.scheme);
            ranked_storage.as_slice()
        } else {
            ordered
        };
        let main_db = self.paths.dictionary(assets::MAIN_DICTIONARY);
        let adjusted = adjust_candidate_ranking(&RankingRequest {
            main_db: &main_db,
            user_db,
            context_key: &context_key,
            ordered: ranked,
            entry_key,
            value: &selected.word,
            mode: options.mode,
            linear_step: options.linear_step,
            trigger_count: options.trigger_count,
            force_top,
            kind: if wubi_row {
                self.engine.wubi_input_options().profile.dictionary_kind()
            } else {
                PersonalDictionaryKind::Pinyin
            },
        });
        match adjusted {
            Ok(changed) => {
                if changed {
                    self.engine.reset_cache();
                }
                None
            }
            Err(_) => Some(diagnostics::FREQUENCY_NOT_PERSISTED.to_owned()),
        }
    }

    fn adjust_english_frequency(
        &self,
        index: usize,
        options: FrequencyAdjustmentOptions,
        force_top: bool,
        mixed_short_word: bool,
    ) -> Option<String> {
        let ordered = self.ranking_list();
        let selected = ordered.get(index)?;
        let context = if self.dedicated_english {
            self.dedicated_english_preedit.as_str()
        } else if self.local_mode == LocalInputMode::TemporaryEnglish {
            self.local_preedit.get(1..).unwrap_or_default()
        } else {
            self.engine.request().raw_input.as_str()
        };
        let context_key = english_context_key(context);
        let english_db = self.paths.dictionary(assets::ENGLISH_DICTIONARY);
        let request = RankingRequest {
            main_db: &english_db,
            user_db: self.journal_path(),
            context_key: &context_key,
            ordered,
            entry_key: &selected.pinyin,
            value: &selected.word,
            mode: options.mode,
            linear_step: options.linear_step,
            trigger_count: options.trigger_count,
            force_top,
            kind: PersonalDictionaryKind::English,
        };
        let adjusted = if mixed_short_word {
            learn_short_mixed_english_ranking(&request)
        } else {
            adjust_english_candidate_ranking(&request)
        };
        adjusted
            .err()
            .map(|_| diagnostics::ENGLISH_FREQUENCY_NOT_PERSISTED.to_owned())
    }

    /// #11955：默认上屏也记一次使用，抬到它在更短编码里的位置。选中词已经在自己完整编码的首位，座位算术没有目标可挪；这次处理的是末段只按了首字母的那一组（`ci'ku` → `ci'k`）。只认拼音与双拼的普通组字：单音节（首字母表）、五笔、粤语、临时英文和个人上下文模式都不参与。
    fn promote_default_candidate(
        &mut self,
        index: usize,
        options: FrequencyAdjustmentOptions,
    ) -> Option<String> {
        if self.is_wubi() || self.local_mode != LocalInputMode::None || self.dedicated_english {
            return None;
        }
        let selected = self.ranking_list().get(index)?;
        // 单音节不参与：首字母表不成组，抬到那组之上等于让每个单字母查询的首选都跟着最近一次上屏变。
        if segment_count(&selected.canonical_pinyin) < 2 {
            return None;
        }
        let request = self.engine.request();
        let mut context_key = request.normalized_segmentation.clone();
        if context_key.is_empty() {
            context_key = request.segmentation.clone();
        }
        let main_db = self.paths.dictionary(assets::MAIN_DICTIONARY);
        let user_db = self.journal_path();
        let promoted = promote_default_above_prefix_group(&RankingRequest {
            main_db: &main_db,
            user_db,
            context_key: &context_key,
            ordered: self.ranking_list(),
            entry_key: selected.canonical_pinyin.as_str(),
            value: &selected.word,
            mode: options.mode,
            linear_step: options.linear_step,
            trigger_count: options.trigger_count,
            force_top: false,
            kind: PersonalDictionaryKind::Pinyin,
        });
        match promoted {
            Ok(changed) => {
                if changed {
                    self.engine.reset_cache();
                }
                None
            }
            Err(_) => Some(diagnostics::FREQUENCY_NOT_PERSISTED.to_owned()),
        }
    }

    /// input_session_composition.cpp:562-600.
    pub(super) fn learn_sentence_candidate(&mut self, index: usize) -> Option<String> {
        // Local shortcuts and English/Japanese modes also use Generated candidates, but they are not pinyin sentences and must never enter the pinyin user dictionary. A native wubi row is not one either, while a pinyin row beside it in a mixed list is (overlays.md §3.3).
        let (typo_diagnostic, source, canonical, word) = {
            let selected = self.ranking_list().get(index)?;
            if !self.can_learn_sentence_candidate(selected) {
                return None;
            }
            let typo_diagnostic = self.learn_accepted_typos(selected);
            // Both quanpin and shuangpin sentences carry canonical quanpin; require a complete reading with one syllable per Han character before creating the row. Online cloud/AI rows are injected after the local query and carry no canonical reading: for a complete full-pinyin query the session's explicit segmentation is the canonical key, because the committed letters without apostrophes would let correction re-segment a reading such as qi'e'huan before it is stored.
            let online = selected.source.is_online();
            let selected_canonical: Cow<'_, str> = if selected.canonical_pinyin.is_empty()
                && online
                && self.is_all_complete_pure_pinyin()
            {
                self.pinyin_segmentation()
            } else {
                Cow::Borrowed(&selected.canonical_pinyin)
            };
            let canonical =
                normalize_canonical_pinyin_for_word(&selected_canonical, &selected.word);
            let word = selected.word.clone();
            (typo_diagnostic, selected.source, canonical, word)
        };
        if canonical.is_empty() || segment_count(&canonical) > MAX_LEARNED_SENTENCE_SYLLABLES {
            return typo_diagnostic;
        }
        if source.is_online() && !self.online_word_matches_reading(&canonical, &word, source) {
            return typo_diagnostic;
        }
        if self
            .store_user_phrase_from_canonical_pinyin(&canonical, &word)
            .is_err()
        {
            return Some(diagnostics::SENTENCE_NOT_PERSISTED.to_owned());
        }
        typo_diagnostic
    }

    pub(super) fn can_learn_sentence_candidate(&self, selected: &WordItem) -> bool {
        self.local_mode == LocalInputMode::None
            && !self.dedicated_english
            && self
                .engine
                .current_scheme_type()
                .learns_into_main_dictionary()
            && !Self::is_wubi_native_candidate(selected)
    }

    /// 在线行沿用当前切分学习。AI 可以采用另一条合法切分，词库未收录的字不能反过来作为当前读音正确的证据；云词的罕见字兼容规则保持不变。
    fn online_word_matches_reading(
        &mut self,
        canonical: &str,
        word: &str,
        source: CandidateSource,
    ) -> bool {
        let syllables = normalized_syllables(canonical);
        let mut characters = word.chars();
        let engine = self.canonical_phrase_engine();
        for syllable in &syllables {
            let Some(character) = characters.next() else {
                return false;
            };
            if !is_han(character) {
                return false;
            }
            let han = character.to_string();
            if engine.find_candidate(syllable, &han).is_none()
                && (source == CandidateSource::AiSuggestion || engine.knows_han_char(&han))
            {
                return false;
            }
        }
        characters.next().is_none()
    }

    /// input_session_composition.cpp:602-627.
    pub(super) fn learn_accepted_typos(&self, selected: &WordItem) -> Option<String> {
        if selected.source != CandidateSource::Generated
            || !selected.sentence_association
            || selected.corrected_from.is_empty()
            || !self.scheme().supports_autocorrect()
        {
            return None;
        }
        let typed = normalized_syllables(&selected.pinyin.to_ascii_lowercase());
        let intended = normalized_syllables(&selected.canonical_pinyin);
        if typed.is_empty() || typed.len() != intended.len() {
            return None;
        }
        let pairs: Vec<(String, String)> = typed
            .into_iter()
            .zip(intended)
            .filter(|(typed, intended)| {
                typed != intended && syllable_typo_kind(typed, intended).is_some()
            })
            .collect();
        if pairs.is_empty() {
            return None;
        }
        self.typo_profile
            .record_accepted(&pairs)
            .err()
            .map(|_| diagnostics::TYPO_NOT_PERSISTED.to_owned())
    }

    /// 双拼的触点纠错能学的时候（当前请求带触点、开着纠错、内置方案、普通组字），返回方案。桌面和实体键盘的请求从不带触点，所以双拼学习只发生在触屏上。
    fn shuangpin_touch_learning(&self) -> Option<&'static crate::shuangpin::ShuangpinProfile> {
        let profile = self.shuangpin_profile();
        let request = self.engine.request();
        (self.scheme() == SchemeType::Shuangpin
            && self.local_mode == LocalInputMode::None
            && !self.dedicated_english
            && self.autocorrect_types != 0
            && profile.kind != ShuangpinProfileKind::Custom
            && !request.key_touches.is_empty()
            && request.key_geometry.is_some())
        .then_some(profile)
    }

    /// 双拼的纠错行：带 `corrected_from` 的整句纠错行（Generated，`sentence_association`），或带 `corrected_from` 的词库行（1–2 个音节的短输入纠错）。
    fn is_shuangpin_correction_row(row: &WordItem) -> bool {
        !row.corrected_from.is_empty()
            && ((row.source == CandidateSource::Generated && row.sentence_association)
                || row.source.is_dictionary())
    }

    /// 纠错行改动过的每个音节在本次请求的触点下是哪一对两键码（`touch_correction_pairs`）。行回答的按键要是带触点那串输入的前缀。
    fn shuangpin_correction_pairs(
        &self,
        profile: &'static crate::shuangpin::ShuangpinProfile,
        row: &WordItem,
    ) -> Option<Vec<CorrectionPair>> {
        let request = self.engine.request();
        let geometry = request.key_geometry.as_deref()?;
        let typed = row.pinyin.as_str();
        if !request.raw_input.starts_with(typed) {
            return None;
        }
        touch_correction_pairs(
            profile,
            typed,
            &request.key_touches[..typed.len()],
            geometry,
            &request.touch_tuning,
            LearnedTypos::new(&self.typo_profile, profile.kind),
            &row.canonical_pinyin,
            self.autocorrect_types,
        )
    }

    /// 双拼按两键码学触点纠错（#10018）。选中纠错行是接受：每个改动过的音节记一次 (按到的码 → 本次变体集里解到纠正后音节的码)。首选是纠错行、用户却选了别的行是拒绝：选中的行覆盖到的、读音不是纠正后那个音节的位置各记一次拒绝；没覆盖到的位置用户没表态，不记。`index` 是学习顺序里的位置，首选看的是显示出来的第一行。
    fn learn_shuangpin_touch_correction(&self, index: usize) -> Option<String> {
        let profile = self.shuangpin_touch_learning()?;
        let selected = self.ranking_list().get(index)?;
        let (pairs, outcome) = if Self::is_shuangpin_correction_row(selected) {
            let pairs = self.shuangpin_correction_pairs(profile, selected)?;
            (pairs, ShuangpinTypoOutcome::Accepted)
        } else {
            let first = self.candidates().first()?;
            if !Self::is_shuangpin_correction_row(first)
                || (first.word == selected.word
                    && first.canonical_pinyin == selected.canonical_pinyin)
            {
                return None;
            }
            let chosen = normalized_syllables(&selected.canonical_pinyin);
            let mut pairs = self.shuangpin_correction_pairs(profile, first)?;
            pairs.retain(|pair| {
                chosen
                    .get(pair.position)
                    .is_some_and(|syllable| syllable != pair.syllable)
            });
            (pairs, ShuangpinTypoOutcome::Rejected)
        };
        if pairs.is_empty() {
            return None;
        }
        let codes: Vec<([u8; 2], [u8; 2])> = pairs
            .iter()
            .map(|pair| (pair.typed, pair.intended))
            .collect();
        self.typo_profile
            .record_shuangpin(profile.kind, &codes, outcome)
            .err()
            .map(|_| diagnostics::TYPO_NOT_PERSISTED.to_owned())
    }

    /// 双拼：带触点的输入有落点支持的纠错可选（`touch_supported` 的整句纠错行，或带 `corrected_from` 的词库行），用户却按原样上屏，记一次抑制，之后同一串输入不再纠（`apply_autocorrect_suppression`）。沉到表尾、落点不支持的纠错行用户多半没看到，不算。
    fn learn_rejected_shuangpin_correction(&self) -> Option<String> {
        if !self.learning_enabled || !self.has_composition() {
            return None;
        }
        let profile = self.shuangpin_touch_learning()?;
        let input = self.engine.request().raw_input.as_str();
        if !is_storable_shuangpin_suppression(input) {
            return None;
        }
        let offered = self.candidates().iter().any(|item| {
            Self::is_shuangpin_correction_row(item)
                && (item.touch_supported || item.source.is_dictionary())
        });
        if !offered {
            return None;
        }
        self.typo_profile
            .record_shuangpin_suppression(profile.kind, input)
            .err()
            .map(|_| diagnostics::AUTOCORRECT_PREFERENCE_NOT_PERSISTED.to_owned())
    }

    /// On CommitRaw while a correction is offered (input_session_composition.cpp:629-656).
    pub(super) fn learn_rejected_correction(&mut self) -> Option<String> {
        if self.scheme() == SchemeType::Shuangpin {
            return self.learn_rejected_shuangpin_correction();
        }
        if !self.learning_enabled
            || !self.scheme().supports_autocorrect()
            || self.local_mode != LocalInputMode::None
            || self.dedicated_english
            || self.engine.request().quanpin_autocorrect_mask() == 0
            || !self.has_composition()
        {
            return None;
        }
        let request = self.engine.request();
        let cases = if request.enable_quanpin_helpcode {
            &request.raw_input_with_cases
        } else {
            &request.raw_input
        };
        let key = autocorrect_suppression_key(&request.raw_input, cases);
        // An input the store cannot hold (longer than its limit) is not a write failure to report on every Enter.
        if !is_storable_autocorrect_suppression(&key) {
            return None;
        }
        // A row labelled as corrected whose reading is the typed letters after all (a v/u spelling) offered nothing to reject.
        let typed_letters = fold_autocorrect_letters(&key);
        let correction_offered = self.candidates().iter().any(|item| {
            if item.corrected_from.is_empty() {
                return false;
            }
            let reading = if item.canonical_pinyin.is_empty() {
                &item.pinyin
            } else {
                &item.canonical_pinyin
            };
            fold_autocorrect_letters(reading) != typed_letters
        });
        if !correction_offered {
            return None;
        }
        self.typo_profile
            .record_suppression(&key)
            .err()
            .map(|_| diagnostics::AUTOCORRECT_PREFERENCE_NOT_PERSISTED.to_owned())
    }

    /// input_session_composition.cpp:658-691.
    pub(super) fn learn_pick_pair(
        &mut self,
        previous: &super::chain::Pick,
        current: &super::chain::Pick,
    ) -> Option<String> {
        if current
            .committed_at
            .saturating_duration_since(previous.committed_at)
            > Duration::from_secs(PICK_PAIR_MAX_GAP_SECONDS)
        {
            return None;
        }
        let word = join_words(&previous.word, &current.word);
        if count_utf8_chars(&word) > MAX_PICK_PAIR_WORD_CHARS || !is_all_han(&word) {
            return None;
        }
        let previous_key =
            normalize_canonical_pinyin_for_word(&previous.canonical_pinyin, &previous.word);
        let current_key =
            normalize_canonical_pinyin_for_word(&current.canonical_pinyin, &current.word);
        if previous_key.is_empty() || current_key.is_empty() {
            return None;
        }
        let key = append_canonical_pinyin(&previous_key, &current_key);
        let Ok(count) = record_pick_transition(
            self.journal_path(),
            &previous_key,
            &previous.word,
            &current_key,
            &current.word,
        ) else {
            return Some(diagnostics::PICK_TRANSITION_NOT_PERSISTED.to_owned());
        };
        if count < PICK_PAIR_WORD_THRESHOLD {
            return None;
        }
        // A word the user deleted must not come back from the same habit that created it.
        if !is_user_deleted(
            self.journal_path(),
            PersonalDictionaryKind::Pinyin,
            &key,
            &word,
        ) {
            // The counter stays so that the next occurrence retries the insert.
            if self
                .store_user_phrase_from_canonical_pinyin(&key, &word)
                .is_err()
            {
                return Some(diagnostics::PHRASE_NOT_PERSISTED.to_owned());
            }
            // The phrase engine only resets its own cache; the typing engine must see the new word on its next query.
            self.engine.reset_cache();
        }
        // The reference discards this result (ISC:686): a counter left behind only makes the next occurrence of the pair try the insert again, which finds the word and changes nothing.
        let _ = clear_pick_transition(
            self.journal_path(),
            &previous_key,
            &previous.word,
            &current_key,
            &current.word,
        );
        None
    }

    /// 组字与会话的关闭点（宿主 flush 组字、回车原文、无选中上屏、光标后编辑、上下文重置、会话丢弃）共用的收尾：打开的段是五笔段（`pieces` 非空且 `canonical_pinyin` 为空，与 `is_wubi_run` 的判定一致）就关闭计数，凑满 `PICK_PAIR_WORD_THRESHOLD` 即落库，已作废的段在这里丢弃；拼音 pick 原样放回，让调用方维持既有的丢弃语义。重复调用无副作用（段已空时直接返回）。
    pub(super) fn close_open_wubi_run(&mut self) {
        let Some(open) = self.chain.last_pick.take() else {
            return;
        };
        if open.pieces.is_empty() || !open.canonical_pinyin.is_empty() {
            self.chain.last_pick = Some(open);
            return;
        }
        let _ = self.close_wubi_run(&open);
    }

    /// 把一次五笔原生上屏记成累积段的一个片段（`commit.rs` 的 early-return 分支调用）：与上一片段间隔 ≤10s 时，合并 ≤12 字且片段数 <8 就续段，放不下就把整段作废（`overflowed`），作废的段继续吞掉后面的片段，直到下一个关闭点或 >10s 的间隔才重新开段；间隔 >10s 时先关闭上一段（凑满阈值即落库），再以本片段开新段。不在上限处切开再计前半段，是因为上限落在句子中间，切出来的前半段是在任意位置截断的半句话，同样的套话打三遍就会被学成词。无论哪条路都把新段写回 `chain.last_pick`。返回需要合并进上屏结果的诊断。
    pub(super) fn note_wubi_pick(&mut self, word: &str, now: Instant) -> Option<String> {
        let open = self.chain.last_pick.take();
        let mut diagnostic = None;
        let run = match open.as_ref() {
            Some(previous)
                if Self::is_wubi_run(previous) && Self::within_wubi_gap(previous, now) =>
            {
                if previous.overflowed || !Self::fits_wubi_run(previous, word) {
                    super::chain::Pick {
                        committed_at: now,
                        overflowed: true,
                        ..previous.clone()
                    }
                } else {
                    let mut pieces = previous.pieces.clone();
                    pieces.push(count_utf8_chars(word) as u8);
                    super::chain::Pick {
                        canonical_pinyin: String::new(),
                        word: join_words(&previous.word, word),
                        committed_at: now,
                        pieces,
                        overflowed: false,
                    }
                }
            }
            Some(previous) => {
                diagnostic = self.close_wubi_run(previous);
                Self::new_wubi_run(word, now)
            }
            None => Self::new_wubi_run(word, now),
        };
        self.chain.last_pick = Some(run);
        diagnostic
    }

    /// 打开的 pick 是不是五笔段：`pieces` 非空且 `canonical_pinyin` 为空，拼音 pick 不可能两者同时成立。
    fn is_wubi_run(previous: &super::chain::Pick) -> bool {
        !previous.pieces.is_empty() && previous.canonical_pinyin.is_empty()
    }

    /// 与上一片段的间隔 ≤10s，下一片段仍属于这一段（续进去或让它作废）。
    fn within_wubi_gap(previous: &super::chain::Pick, now: Instant) -> bool {
        now.saturating_duration_since(previous.committed_at)
            <= Duration::from_secs(PICK_PAIR_MAX_GAP_SECONDS)
    }

    /// 下一片段放得进这一段：合并后 ≤12 字且片段数 <8。
    fn fits_wubi_run(previous: &super::chain::Pick, word: &str) -> bool {
        count_utf8_chars(&previous.word) + count_utf8_chars(word) <= MAX_WUBI_RUN_CHARS
            && previous.pieces.len() < MAX_WUBI_RUN_PIECES
    }

    fn new_wubi_run(word: &str, now: Instant) -> super::chain::Pick {
        super::chain::Pick {
            canonical_pinyin: String::new(),
            word: word.to_owned(),
            committed_at: now,
            pieces: vec![count_utf8_chars(word) as u8],
            overflowed: false,
        }
    }

    /// 关闭一个五笔累积段：已作废（`overflowed`）、不足两个片段、超上限、或 >4 字段里混着单字片段的段不计数；否则按整段全文记 `pick_transitions`（哨兵 previous_key），凑满 `PICK_PAIR_WORD_THRESHOLD`（3 次，与拼音凑对同一个阈值）时经 `wubi_learning::learn` 落库并清计数。日志与落库失败用拼音凑对同一组诊断码；计数留着让下一次同段的出现重试。
    pub(super) fn close_wubi_run(&mut self, run: &super::chain::Pick) -> Option<String> {
        if run.overflowed
            || run.pieces.len() < 2
            || run.pieces.len() > MAX_WUBI_RUN_PIECES
            || count_utf8_chars(&run.word) > MAX_WUBI_RUN_CHARS
            || (count_utf8_chars(&run.word) > MAX_PICK_PAIR_WORD_CHARS
                && run.pieces.iter().any(|&piece| piece <= 1))
        {
            return None;
        }
        let Ok(count) = record_pick_transition(
            self.journal_path(),
            WUBI_RUN_SENTINEL,
            WUBI_RUN_SENTINEL,
            &run.word,
            &run.word,
        ) else {
            return Some(diagnostics::PICK_TRANSITION_NOT_PERSISTED.to_owned());
        };
        if count < PICK_PAIR_WORD_THRESHOLD {
            return None;
        }
        let wubi = self.engine.wubi_input_options();
        // 词被用户删过时 `learn` 自己跳过并返回 Ok(false)，计数照常清掉——与拼音凑对的删词不复活同一条路。
        if crate::user_dictionary::wubi_learning::learn(
            &self.paths,
            &run.word,
            wubi.profile,
            wubi.wubi_phrase_placement,
        )
        .is_err()
        {
            return Some(diagnostics::PHRASE_NOT_PERSISTED.to_owned());
        }
        // The phrase engine only resets its own cache; the typing engine must see the new word on its next query.
        self.engine.reset_cache();
        let _ = clear_pick_transition(
            self.journal_path(),
            WUBI_RUN_SENTINEL,
            WUBI_RUN_SENTINEL,
            &run.word,
            &run.word,
        );
        None
    }

    /// input_session.cpp:1158-1200.
    pub(super) fn record_personal_context(
        &mut self,
        selected: Option<&WordItem>,
        learned_sentence_word: bool,
        composition_left: bool,
    ) -> Option<String> {
        let Some(selected) = selected else {
            self.close_open_wubi_run();
            self.chain.reset();
            return None;
        };
        // 五笔与混输的全拼词条共享相邻词序，整句模型仍由原来的门控决定。
        let native_wubi = Self::is_wubi_native_candidate(selected);
        let learns_wubi_sequence = self.non_pinyin_prediction_learning
            && self.is_wubi()
            && selected.source.is_dictionary()
            && is_all_han(&selected.word)
            && self.personal_prediction_applies()
            && (native_wubi
                || (self.engine.wubi_input_options().mixed_pinyin
                    && selected.scheme == SchemeType::Quanpin
                    && !selected.canonical_pinyin.is_empty()));
        if !(self.personal_context_applies() || learns_wubi_sequence) || learned_sentence_word {
            self.close_open_wubi_run();
            self.chain.reset();
            return None;
        }
        if learns_wubi_sequence && !native_wubi {
            // 拼音选词让五笔造词段收尾，但上屏的词还能和上一词相接。
            self.close_open_wubi_run();
        }
        let dictionary = selected.source.is_dictionary();
        // 借用现有词文本：词库行直接借用词面，整句只收集各段的借用。
        let single = [selected.word.as_str()];
        let sentence: Vec<&str>;
        let words: &[&str] = if dictionary {
            &single
        } else if selected.source.is_generated_or_fallback() && !selected.sentence_words.is_empty()
        {
            sentence = selected.sentence_words.iter().map(String::as_str).collect();
            &sentence
        } else {
            self.close_open_wubi_run();
            self.chain.reset();
            return None;
        };
        self.record_personal_words(words, dictionary, composition_left)
    }

    /// 记录粤拼选词或注音确认转换时真正上屏的纯汉字。
    pub(super) fn record_prediction_word(
        &mut self,
        word: &str,
        composition_left: bool,
    ) -> Option<String> {
        if !self.non_pinyin_prediction_learning
            || !self.personal_prediction_applies()
            || !is_all_han(word)
        {
            self.chain.reset();
            return None;
        }
        self.record_personal_words(&[word], true, composition_left)
    }

    fn record_personal_words(
        &mut self,
        words: &[&str],
        dictionary: bool,
        composition_left: bool,
    ) -> Option<String> {
        let now = self.steady_now();
        let continues = self.chain.same_composition && self.chain.previous.is_some();
        let mut transitions = Vec::with_capacity(words.len());
        for (index, word) in words.iter().enumerate() {
            let times = if dictionary {
                DICTIONARY_PICK_TIMES
            } else if index == 0 && continues {
                2
            } else {
                1
            };
            transitions.push(PersonalTransition {
                earlier: self.chain.earlier.clone().unwrap_or_default(),
                previous: self.chain.previous.clone().unwrap_or_default(),
                word: (*word).to_owned(),
                times,
            });
            self.chain.advance(word, composition_left, now);
        }
        self.personal_context
            .record(&transitions)
            .err()
            .map(|_| diagnostics::PERSONAL_CONTEXT_NOT_PERSISTED.to_owned())
    }

    /// 上屏后联想读取个人相邻词时的开关和状态。五笔不参与整句模型重排，但仍可使用这份个人记录。
    pub(super) fn personal_prediction_applies(&self) -> bool {
        self.learning_enabled
            && self.personal_context_enabled
            && self.local_mode == LocalInputMode::None
            && !self.dedicated_english
    }

    /// 学习、个人上下文、引擎视图和全拼或双拼均适用时，才参与整句模型上下文。
    pub(super) fn personal_context_applies(&self) -> bool {
        self.personal_prediction_applies() && self.scheme().reranks_with_sentence_model()
    }
}

#[cfg(test)]
mod tests {
    use std::path::{Path, PathBuf};
    use std::sync::{Arc, Mutex};
    use std::time::Instant;

    use rusqlite::Connection;

    use super::*;
    use crate::paths::RuntimePaths;
    use crate::session::{Clock, Session, SessionOptions};
    use crate::types::{autocorrect_type, SchemeType, ShuangpinProfileKind};
    use crate::user_dictionary::ngram_store::flush_all;

    #[test]
    fn sentence_segment_count_avoids_temporary_strings() {
        let (count, allocations) = crate::ime::personal_rerank::allocations::count(|| {
            super::segment_count("yi'er'san'si")
        });

        assert_eq!(count, 4);
        assert_eq!(allocations, 0);
        assert_eq!(super::segment_count(""), 0);
        assert_eq!(super::segment_count("yi"), 1);
        for input in ["'", "yi''er'", "'yi"] {
            assert_eq!(
                super::segment_count(input),
                crate::pinyin::segment::split_segments(input).len()
            );
        }
    }

    struct Fixture {
        _root: tempfile::TempDir,
        paths: RuntimePaths,
    }

    impl Fixture {
        /// Pinyin rows `(key, word, weight)` and wubi rows `(code, word, weight)` in the shipped schemas, plus the ziranma helpcode table the default options load.
        fn new(pinyin: &[(&str, &str, i64)], wubi: &[(&str, &str, i64)]) -> Self {
            let root = tempfile::tempdir().unwrap();
            let paths = RuntimePaths {
                resources: root.path().join("resources"),
                user_data: root.path().join("user"),
                cache: root.path().join("cache"),
                dictionaries: root.path().join("dictionaries"),
            };
            for directory in [
                &paths.resources,
                &paths.user_data,
                &paths.cache,
                &paths.dictionaries,
            ] {
                std::fs::create_dir_all(directory).unwrap();
            }
            std::fs::create_dir_all(paths.resources.join("helpcodes")).unwrap();
            std::fs::write(
                paths
                    .resources
                    .join("helpcodes/zrm_helpcode_big_unique.txt"),
                "你=ab\n",
            )
            .unwrap();
            let main = Connection::open(paths.dictionary(assets::MAIN_DICTIONARY)).unwrap();
            for (key, word, weight) in pinyin {
                let table = crate::user_dictionary::journal::pinyin_table(key).unwrap();
                main.execute_batch(&format!(
                    "CREATE TABLE IF NOT EXISTS \"{table}\"(key TEXT, jp TEXT, value TEXT, weight INTEGER);"
                ))
                .unwrap();
                let jp: String = key
                    .split('\'')
                    .filter_map(|syllable| syllable.chars().next())
                    .collect();
                main.execute(
                    &format!("INSERT INTO \"{table}\" VALUES(?1,?2,?3,?4)"),
                    (key, jp, word, weight),
                )
                .unwrap();
            }
            main.execute_batch(
                "CREATE TABLE IF NOT EXISTS wubi86(key TEXT, value TEXT, weight INTEGER);",
            )
            .unwrap();
            for row in wubi {
                main.execute("INSERT INTO wubi86 VALUES(?1,?2,?3)", *row)
                    .unwrap();
            }
            crate::dictionary::english::ensure_english_schema(
                &paths.dictionary(assets::ENGLISH_DICTIONARY),
            )
            .unwrap();
            Self { _root: root, paths }
        }

        fn journal(&self) -> PathBuf {
            self.paths.user(assets::USER_JOURNAL)
        }

        fn session(&self, adjust: impl FnOnce(&mut SessionOptions)) -> Session {
            let mut options = SessionOptions::new(self.paths.clone());
            // 按参照实现的默认值打开辅助码（引擎库默认关，见 `SessionOptions::new`）。
            options.helpcode = true;
            options.helpcode_schema = "ziranma".to_owned();
            adjust(&mut options);
            Session::new(options).unwrap()
        }

        fn query(&self, path: &Path, sql: &str) -> i64 {
            flush_all();
            Connection::open(path)
                .unwrap()
                .query_row(sql, [], |row| row.get(0))
                .unwrap_or(0)
        }

        fn journal_count(&self, sql: &str) -> i64 {
            self.query(&self.journal(), sql)
        }

        fn main_count(&self, sql: &str) -> i64 {
            self.query(&self.paths.dictionary(assets::MAIN_DICTIONARY), sql)
        }
    }

    fn type_text(session: &mut Session, text: &str) {
        for byte in text.bytes() {
            session.character(byte, false);
        }
    }

    fn words(session: &Session) -> Vec<String> {
        session
            .snapshot()
            .candidates
            .into_iter()
            .map(|item| item.word.into_string())
            .collect()
    }

    fn select_word(session: &mut Session, word: &str) -> crate::types::KeyResult {
        let index = words(session)
            .iter()
            .position(|candidate| candidate == word)
            .unwrap_or_else(|| panic!("{word} is not offered: {:?}", words(session)));
        session.select(index)
    }

    fn cancel(session: &mut Session) {
        session.command(crate::types::Command::Cancel);
    }

    const FQ: [(&str, &str, i64); 6] = [
        ("ni", "甲", 100),
        ("ni", "乙", 90),
        ("ni", "丙", 80),
        ("ni", "丁", 70),
        ("ni", "戊", 60),
        ("ni", "己", 50),
    ];

    fn frequency(
        mode: FrequencyAdjustmentMode,
        trigger_count: i32,
        linear_step: i32,
    ) -> FrequencyAdjustmentOptions {
        FrequencyAdjustmentOptions {
            mode,
            trigger_count,
            linear_step,
        }
    }

    #[test]
    fn joined_words_allocates_only_result_bytes() {
        let word = join_words("你好", "世界");
        assert_eq!(word, "你好世界");
        assert_eq!(word.capacity(), word.len());
    }

    #[test]
    fn english_context_key_allocates_only_result_bytes() {
        let key = english_context_key("HeLLo");
        assert_eq!(key, "english:hello");
        assert_eq!(key.capacity(), key.len());
    }

    #[test]
    fn copying_rows_for_ranking_clones_only_matching_rows() {
        let rows = [
            WordItem::new("ni", "甲", 3, CandidateSource::Database, "ni"),
            WordItem::new("ni", "乙", 2, CandidateSource::EnglishDictionary, "ni"),
            WordItem::new("ni", "丙", 1, CandidateSource::Database, "ni"),
        ];

        let copied = clone_matching_rows(&rows, |item| item.source == CandidateSource::Database);

        assert_eq!(
            copied
                .iter()
                .map(|item| item.word.as_str())
                .collect::<Vec<_>>(),
            ["甲", "丙"]
        );
    }

    /// F1 (test_input_session.cpp:1091-1119): the pick's place in a new session, per mode.
    #[test]
    fn frequency_modes_reorder_the_next_session() {
        for (mode, step, expected) in [
            (FrequencyAdjustmentMode::Disabled, 1, 5),
            (FrequencyAdjustmentMode::Pin, 1, 0),
            (FrequencyAdjustmentMode::Halve, 1, 2),
            (FrequencyAdjustmentMode::Linear, 2, 3),
            (FrequencyAdjustmentMode::Promote, 1, 4),
        ] {
            let fixture = Fixture::new(&FQ, &[]);
            let options = frequency(mode, 1, step);
            {
                let mut session = fixture.session(|o| o.frequency = options);
                type_text(&mut session, "ni");
                let result = select_word(&mut session, "己");
                assert_eq!(result.commit.as_deref(), Some("己"));
                assert_eq!(result.diagnostic, None, "{mode:?}");
            }
            let mut session = fixture.session(|o| o.frequency = options);
            type_text(&mut session, "ni");
            assert_eq!(
                words(&session).iter().position(|word| word == "己"),
                Some(expected),
                "{mode:?}"
            );
            let state = fixture.journal_count("SELECT count(*) FROM user_dictionary_operations")
                + fixture.journal_count("SELECT count(*) FROM candidate_selection_state");
            assert_eq!(
                state > 0,
                mode != FrequencyAdjustmentMode::Disabled,
                "{mode:?}"
            );
        }
    }

    /// 不重建会话换调频方式：关着时选「己」不留记录，换成固定首位后再选一次就排到首位；越界的次数被拒绝，原来的方式不变。
    #[test]
    fn the_frequency_mode_changes_without_a_new_session() {
        let fixture = Fixture::new(&FQ, &[]);
        let mut session = fixture.session(|_| {});
        assert_eq!(
            session.frequency_adjustment().mode,
            FrequencyAdjustmentMode::Disabled
        );
        type_text(&mut session, "ni");
        select_word(&mut session, "己");
        type_text(&mut session, "ni");
        assert_eq!(words(&session)[5], "己");
        cancel(&mut session);

        let pin = frequency(FrequencyAdjustmentMode::Pin, 1, 1);
        let revision = session.candidate_revision();
        session.set_frequency_adjustment(pin).unwrap();
        assert_ne!(session.candidate_revision(), revision);
        assert_eq!(session.frequency_adjustment(), pin);
        type_text(&mut session, "ni");
        select_word(&mut session, "己");
        type_text(&mut session, "ni");
        assert_eq!(words(&session)[0], "己");
        cancel(&mut session);

        let error = session
            .set_frequency_adjustment(frequency(FrequencyAdjustmentMode::Halve, 0, 1))
            .unwrap_err();
        assert_eq!(error.code(), crate::ErrorCode::InvalidArgument);
        assert_eq!(session.frequency_adjustment(), pin);
    }

    /// F2 and F3 (test_input_session.cpp:1122-1151).
    #[test]
    fn the_trigger_count_and_the_leader() {
        let fixture = Fixture::new(&FQ, &[]);
        let options = frequency(FrequencyAdjustmentMode::Pin, 2, 1);
        let mut session = fixture.session(|o| o.frequency = options);
        type_text(&mut session, "ni");
        select_word(&mut session, "己");
        type_text(&mut session, "ni");
        assert_eq!(words(&session)[5], "己");
        select_word(&mut session, "己");
        type_text(&mut session, "ni");
        assert_eq!(words(&session)[0], "己");
        cancel(&mut session);

        let fixture = Fixture::new(&FQ, &[]);
        let mut session =
            fixture.session(|o| o.frequency = frequency(FrequencyAdjustmentMode::Promote, 1, 1));
        type_text(&mut session, "ni");
        session.select(0);
        assert_eq!(
            fixture.journal_count("SELECT count(*) FROM user_dictionary_operations"),
            0
        );
        assert_eq!(
            fixture.journal_count("SELECT count(*) FROM candidate_selection_state"),
            0
        );
    }

    /// #11955：ciku 空格上屏「词库」后，打 cik 时它排到第一位；它已经是那一组里最重的词时不再重复写记录。双拼把末键读成辅助码，`ci` 的单字行让这条路径跑出候选（与报告者的实际词库一样）。
    #[test]
    fn a_default_pick_is_promoted_above_its_shorter_code() {
        let fixture = Fixture::new(
            &[
                ("ci", "词", 300_000),
                ("ci'ke", "此刻", 500_000),
                ("ci'ku", "词库", 100_000),
                ("ci'kuan", "此款", 80_000),
                ("ci'kong", "磁控", 70_000),
            ],
            &[],
        );
        let options = frequency(FrequencyAdjustmentMode::Promote, 1, 1);
        let create = || {
            fixture.session(|o| {
                o.frequency = options;
                o.scheme = SchemeType::Shuangpin;
                o.shuangpin_profile = ShuangpinProfileKind::Xiaohe;
            })
        };
        let mut session = create();
        type_text(&mut session, "cik");
        assert_eq!(
            words(&session)[0],
            "此刻",
            "前提：ci'k 这一组里此刻比词库重（报告者截图里的第三位是词库）"
        );
        cancel(&mut session);
        type_text(&mut session, "ciku");
        assert_eq!(words(&session)[0], "词库");
        let result = session.select(0);
        assert_eq!(result.commit.as_deref(), Some("词库"));
        assert_eq!(result.diagnostic, None);
        assert_eq!(
            fixture.journal_count(
                "SELECT weight FROM user_dictionary_operations WHERE dictionary='pinyin' AND key='ci''ku' AND value='词库'"
            ),
            501_000,
            "抬到 ci'k 这一组里最高权重之上"
        );
        type_text(&mut session, "cik");
        assert_eq!(words(&session)[0], "词库");
        // 已经在组内最高：再按一次空格上屏，不再写记录。
        cancel(&mut session);
        type_text(&mut session, "ciku");
        session.select(0);
        assert_eq!(
            fixture.journal_count(
                "SELECT weight FROM user_dictionary_operations WHERE dictionary='pinyin' AND key='ci''ku' AND value='词库'"
            ),
            501_000
        );
        // 记录落在词库里，新会话照旧生效。
        let mut session = create();
        type_text(&mut session, "cik");
        assert_eq!(words(&session)[0], "词库");
    }

    /// 调频关闭时默认上屏什么也不记：这次的使用记录也是调频的一部分。
    #[test]
    fn disabled_frequency_does_not_promote_default_picks() {
        let fixture = Fixture::new(
            &[("ci'ke", "此刻", 500_000), ("ci'ku", "词库", 100_000)],
            &[],
        );
        let mut session = fixture.session(|o| {
            o.frequency = frequency(FrequencyAdjustmentMode::Disabled, 1, 1);
            o.scheme = SchemeType::Shuangpin;
            o.shuangpin_profile = ShuangpinProfileKind::Xiaohe;
        });
        type_text(&mut session, "ciku");
        assert_eq!(words(&session)[0], "词库");
        session.select(0);
        assert_eq!(
            fixture.journal_count("SELECT count(*) FROM user_dictionary_operations"),
            0
        );
    }

    /// 单音节上屏不动首字母表：否则每选一个字，下次打首字母的首选都会跟着变。
    #[test]
    fn a_single_syllable_pick_is_not_promoted() {
        let fixture = Fixture::new(&[("ci", "词", 300_000), ("ci'ku", "词库", 100_000)], &[]);
        let mut session = fixture.session(|o| {
            o.frequency = frequency(FrequencyAdjustmentMode::Promote, 1, 1);
            o.scheme = SchemeType::Shuangpin;
            o.shuangpin_profile = ShuangpinProfileKind::Xiaohe;
        });
        type_text(&mut session, "ci");
        assert_eq!(words(&session)[0], "词");
        session.select(0);
        assert_eq!(
            fixture.journal_count("SELECT count(*) FROM user_dictionary_operations"),
            0
        );
    }

    /// F5 and F6 (test_input_session.cpp:1174-1202): shuangpin learns under the canonical quanpin key, wubi under its code.
    #[test]
    fn shuangpin_and_wubi_persist_their_picks() {
        let fixture = Fixture::new(
            &[("ni'hao", "你好", 200), ("ni'hao", "拟好", 100)],
            &[("aaaa", "工", 200), ("aaaa", "或", 100)],
        );
        let options = frequency(FrequencyAdjustmentMode::Pin, 1, 1);
        {
            let mut session = fixture.session(|o| {
                o.frequency = options;
                o.scheme = SchemeType::Shuangpin;
                o.shuangpin_profile = ShuangpinProfileKind::Xiaohe;
            });
            type_text(&mut session, "nihc");
            select_word(&mut session, "拟好");
            session.switch_scheme(SchemeType::Wubi).unwrap();
            type_text(&mut session, "aaaa");
            select_word(&mut session, "或");
        }
        assert_eq!(
            fixture.journal_count("SELECT count(*) FROM user_dictionary_operations WHERE dictionary='pinyin' AND key='ni''hao' AND value='拟好'"),
            1
        );
        assert_eq!(
            fixture.journal_count("SELECT count(*) FROM user_dictionary_operations WHERE dictionary='wubi' AND key='aaaa' AND value='或'"),
            1
        );
        let mut session = fixture.session(|o| {
            o.frequency = options;
            o.scheme = SchemeType::Shuangpin;
        });
        type_text(&mut session, "nihc");
        assert_eq!(words(&session)[0], "拟好");
        session.switch_scheme(SchemeType::Wubi).unwrap();
        type_text(&mut session, "aaaa");
        assert_eq!(words(&session)[0], "或");
    }

    #[test]
    fn shuangpin_fuzzy_selection_survives_a_new_session() {
        for input in ["nihc", "lihc"] {
            let fixture = Fixture::new(
                &[
                    ("ni'hao", "你好", 100),
                    ("ni'hao", "拟好", 90),
                    ("li'hao", "利好", 200),
                ],
                &[],
            );
            let create = || {
                fixture.session(|options| {
                    options.scheme = SchemeType::Shuangpin;
                    options.helpcode = false;
                    options.fuzzy_pinyin.rules = crate::types::fuzzy_rule::N_L;
                    options.frequency = frequency(FrequencyAdjustmentMode::Promote, 1, 1);
                })
            };
            {
                let mut session = create();
                for round in 0..3 {
                    type_text(&mut session, input);
                    if round == 0 {
                        assert_ne!(words(&session)[0], "拟好", "夹具必须从非首选学习");
                    }
                    let result = select_word(&mut session, "拟好");
                    assert_eq!(result.commit.as_deref(), Some("拟好"));
                    assert_eq!(result.diagnostic, None);
                }
            }
            assert!(fixture.journal_count("SELECT count(*) FROM user_dictionary_operations WHERE key='ni''hao' AND value='拟好'") > 0);
            for spelling in [input.to_owned(), format!("{}'{}", &input[..2], &input[2..])] {
                let mut session = create();
                type_text(&mut session, &spelling);
                assert_eq!(
                    words(&session)[0],
                    "拟好",
                    "重建会话后 {spelling} 的选择退回"
                );
            }
        }
    }

    /// 发布布局：`msime-pinyin.db` 没有五笔表，码表单独在只读的 `msime-wubi.db` 里。准备出的代次把码表并回工作主词库，五笔选词学到的权重写得进去、下一次会话读得到，换一个代次（升级）时日志里的五笔行也能回放。
    #[test]
    fn wubi_learning_survives_the_split_dictionary_layout() {
        let root = tempfile::tempdir().unwrap();
        let resources = root.path().join("resources");
        std::fs::create_dir_all(resources.join("helpcodes")).unwrap();
        std::fs::write(
            resources.join("helpcodes/zrm_helpcode_big_unique.txt"),
            "你=ab\n",
        )
        .unwrap();
        Connection::open(resources.join(assets::MAIN_DICTIONARY))
            .unwrap()
            .execute_batch(
                "CREATE TABLE tbl_1_n(key TEXT, jp TEXT, value TEXT, weight INTEGER);
                 INSERT INTO tbl_1_n VALUES('ni','n','你',100);",
            )
            .unwrap();
        Connection::open(resources.join(assets::WUBI_DICTIONARY))
            .unwrap()
            .execute_batch(
                "CREATE TABLE wubi86(key TEXT NOT NULL, value TEXT NOT NULL, weight INTEGER NOT NULL DEFAULT 0, UNIQUE(key, value));
                 CREATE TABLE wubi98(key TEXT NOT NULL, value TEXT NOT NULL, weight INTEGER NOT NULL DEFAULT 0, UNIQUE(key, value));
                 INSERT INTO wubi86 VALUES('aaaa','工',200),('aaaa','或',100);",
            )
            .unwrap();
        crate::dictionary::english::ensure_english_schema(
            &resources.join(assets::ENGLISH_DICTIONARY),
        )
        .unwrap();
        let user = root.path().join("user");
        let cache = root.path().join("cache");
        let open = |content_id: &str| {
            let paths = crate::user_dictionary::generation::prepare_runtime_paths(
                &resources, &user, &cache, content_id,
            )
            .unwrap();
            let mut options = SessionOptions::new(paths);
            options.helpcode = true;
            options.helpcode_schema = "ziranma".to_owned();
            options.frequency = frequency(FrequencyAdjustmentMode::Pin, 1, 1);
            options.scheme = SchemeType::Wubi;
            Session::new(options).unwrap()
        };
        {
            let mut session = open("v1");
            type_text(&mut session, "aaaa");
            assert_eq!(words(&session)[..2], ["工", "或"]);
            assert_eq!(select_word(&mut session, "或").diagnostic, None);
        }
        flush_all();
        for content_id in ["v1", "v2"] {
            let mut session = open(content_id);
            type_text(&mut session, "aaaa");
            assert_eq!(words(&session)[0], "或", "{content_id}");
        }
    }

    /// F7 (test_input_session.cpp:1204-1217): the commit survives, and the diagnostic carries no input text.
    #[test]
    fn a_failed_write_keeps_the_commit_with_a_diagnostic() {
        let fixture = Fixture::new(&FQ, &[]);
        std::fs::create_dir(fixture.journal()).unwrap();
        let mut session =
            fixture.session(|o| o.frequency = frequency(FrequencyAdjustmentMode::Promote, 1, 1));
        type_text(&mut session, "ni");
        let result = select_word(&mut session, "己");
        assert_eq!(result.commit.as_deref(), Some("己"));
        assert_eq!(
            result.diagnostic.as_deref(),
            Some(diagnostics::FREQUENCY_NOT_PERSISTED)
        );
        assert_eq!(
            fixture.main_count("SELECT weight FROM tbl_1_n WHERE value='己'"),
            50
        );
    }

    /// test_input_session.cpp:790-803.
    #[test]
    fn learning_off_writes_nothing() {
        let fixture = Fixture::new(&[("bu'hao", "不好", 200), ("bu'hao", "补好", 100)], &[]);
        let mut session = fixture.session(|o| {
            o.learning = false;
            o.frequency = frequency(FrequencyAdjustmentMode::Pin, 1, 1);
        });
        type_text(&mut session, "buhao");
        select_word(&mut session, "补好");
        assert_eq!(
            fixture.journal_count("SELECT count(*) FROM user_dictionary_operations"),
            0
        );
        assert_eq!(
            fixture.journal_count("SELECT count(*) FROM personal_bigram"),
            0
        );
        let mut session = fixture.session(|_| {});
        type_text(&mut session, "buhao");
        assert_eq!(words(&session)[0], "不好");
    }

    const PC: [(&str, &str, i64); 6] = [
        ("ni", "甲", 300),
        ("ni", "乙", 200),
        ("ni", "丙", 100),
        ("hao", "子", 300),
        ("hao", "丑", 200),
        ("hao", "寅", 100),
    ];

    /// test_personal_context_input_session.cpp:545-589, 681-762: each pick is counted twice after the word before it, a pause or a break starts a new chain, and the switch or learning off records nothing.
    #[test]
    fn picks_record_their_context_and_breaks_reset_it() {
        let fixture = Fixture::new(&PC, &[]);
        let now = Arc::new(Mutex::new(Instant::now()));
        let clock_now = Arc::clone(&now);
        let mut session = fixture.session(|_| {});
        session.set_clock(Clock {
            steady: Box::new(move || *clock_now.lock().unwrap()),
            ..Clock::default()
        });
        type_text(&mut session, "ni");
        select_word(&mut session, "丙");
        type_text(&mut session, "hao");
        select_word(&mut session, "寅");
        assert_eq!(
            fixture.journal_count(
                "SELECT count FROM personal_bigram WHERE previous=char(1) AND word='丙'"
            ),
            2
        );
        assert_eq!(
            fixture.journal_count(
                "SELECT count FROM personal_bigram WHERE previous='丙' AND word='寅'"
            ),
            2
        );
        assert_eq!(fixture.journal_count("SELECT count FROM personal_trigram WHERE earlier=char(1) AND previous='丙' AND word='寅'"), 2);

        // Punctuation ends the run: the next pick starts a chain.
        session.punctuation(b',');
        type_text(&mut session, "hao");
        select_word(&mut session, "丑");
        assert_eq!(
            fixture.journal_count(
                "SELECT count FROM personal_bigram WHERE previous=char(1) AND word='丑'"
            ),
            2
        );

        // A pause longer than the chain window starts one too.
        *now.lock().unwrap() += Duration::from_secs(30);
        type_text(&mut session, "ni");
        select_word(&mut session, "乙");
        assert_eq!(
            fixture.journal_count("SELECT count(*) FROM personal_bigram WHERE previous='丑'"),
            0
        );

        // Personal context off: nothing further is recorded.
        let before = fixture.journal_count("SELECT sum(count) FROM personal_bigram");
        session.set_personal_context_enabled(false);
        type_text(&mut session, "ni");
        select_word(&mut session, "甲");
        assert_eq!(
            fixture.journal_count("SELECT sum(count) FROM personal_bigram"),
            before
        );
    }

    const PP: [(&str, &str, i64); 5] = [
        ("shan", "闪", 200),
        ("shan", "山", 100),
        ("shui", "睡", 200),
        ("shui", "水", 100),
        // Gives the two-syllable table the learned word goes into.
        ("shan'shan", "闪闪", 10),
    ];

    /// test_pick_pair_input_session.cpp:168-197, 300-330: a pair picked three times becomes a word; a removed word does not come back; picks too far apart do not count.
    #[test]
    fn a_pair_picked_three_times_becomes_a_word() {
        let fixture = Fixture::new(&PP, &[]);
        let mut session = fixture.session(|_| {});
        for round in 1..=3 {
            type_text(&mut session, "shan");
            assert_eq!(select_word(&mut session, "山").diagnostic, None);
            type_text(&mut session, "shui");
            assert_eq!(select_word(&mut session, "水").diagnostic, None);
            // A space the host inserts breaks the run, so every round starts afresh.
            session.character(b' ', false);
            let stored = fixture
                .main_count("SELECT count(*) FROM tbl_2_s WHERE key='shan''shui' AND value='山水'");
            assert_eq!(stored, i64::from(round == 3), "round {round}");
        }
        assert_eq!(
            fixture.journal_count(
                "SELECT count(*) FROM pick_transitions WHERE previous_value='山' AND value='水'"
            ),
            0,
            "the counter outlived the word it created"
        );
        assert_eq!(
            fixture.journal_count("SELECT user_inserted FROM user_dictionary_operations WHERE key='shan''shui' AND value='山水'"),
            1
        );

        // Deleted, the habit does not bring it back.
        type_text(&mut session, "shanshui");
        let index = words(&session)
            .iter()
            .position(|word| word == "山水")
            .unwrap();
        assert_eq!(session.remove(index).diagnostic, None);
        cancel(&mut session);
        for _ in 0..3 {
            type_text(&mut session, "shan");
            select_word(&mut session, "山");
            type_text(&mut session, "shui");
            select_word(&mut session, "水");
            session.character(b' ', false);
        }
        assert_eq!(
            fixture.main_count("SELECT count(*) FROM tbl_2_s WHERE value='山水'"),
            0
        );
    }

    /// test_pick_pair_input_session.cpp:236-250: picks with a long pause between them are not one phrase.
    #[test]
    fn picks_after_a_long_pause_are_not_a_pair() {
        let fixture = Fixture::new(&PP, &[]);
        let now = Arc::new(Mutex::new(Instant::now()));
        let clock_now = Arc::clone(&now);
        let mut session = fixture.session(|_| {});
        session.set_clock(Clock {
            steady: Box::new(move || *clock_now.lock().unwrap()),
            ..Clock::default()
        });
        type_text(&mut session, "shan");
        select_word(&mut session, "山");
        *now.lock().unwrap() += Duration::from_secs(PICK_PAIR_MAX_GAP_SECONDS + 1);
        type_text(&mut session, "shui");
        select_word(&mut session, "水");
        assert_eq!(
            fixture.journal_count("SELECT count(*) FROM pick_transitions"),
            0
        );
    }

    /// test_typo_correction_input_session.cpp:400-440: committing the raw letters while a correction is offered records the input once, and then that input is answered as typed.
    #[test]
    fn committing_raw_letters_suppresses_the_correction() {
        let fixture = Fixture::new(&[("shang", "上", 100), ("sha", "沙", 50)], &[]);
        let types = autocorrect_type::TRANSPOSITION | autocorrect_type::NEIGHBOR;
        let mut session = fixture.session(|o| o.autocorrect_types = types);
        type_text(&mut session, "shabg");
        let corrected = session
            .snapshot()
            .candidates
            .iter()
            .any(|item| !item.corrected_from.is_empty());
        assert!(
            corrected,
            "the neighbor correction was not offered: {:?}",
            words(&session)
        );
        let raw = session.command(crate::types::Command::CommitRaw);
        assert_eq!(raw.commit.as_deref(), Some("shabg"));
        assert_eq!(raw.diagnostic, None);
        assert_eq!(
            fixture.journal_count(
                "SELECT commits FROM pinyin_autocorrect_suppressions WHERE input='shabg'"
            ),
            1
        );
        type_text(&mut session, "shabg");
        assert!(session
            .snapshot()
            .candidates
            .iter()
            .all(|item| item.corrected_from.is_empty()));
        cancel(&mut session);

        // With learning off nothing is recorded.
        let quiet = Fixture::new(&[("shang", "上", 100)], &[]);
        let mut session = quiet.session(|o| {
            o.autocorrect_types = types;
            o.learning = false;
        });
        type_text(&mut session, "shabg");
        session.command(crate::types::Command::CommitRaw);
        assert_eq!(
            quiet.journal_count("SELECT count(*) FROM pinyin_autocorrect_suppressions"),
            0
        );
    }

    #[test]
    fn refusing_a_boundary_correction_keeps_the_literal_whole_word() {
        let fixture = Fixture::new(&[("gong'gan", "公干", 300), ("gong'an", "公安", 200)], &[]);
        let types = autocorrect_type::TRANSPOSITION | autocorrect_type::NEIGHBOR;
        let mut session = fixture.session(|options| options.autocorrect_types = types);
        type_text(&mut session, "gongan");
        assert!(session
            .snapshot()
            .candidates
            .iter()
            .any(|row| { row.word == "公干" && row.corrected_from.as_str() == "gongan" }));
        assert!(words(&session).iter().any(|word| word == "公安"));

        let raw = session.command(crate::types::Command::CommitRaw);
        assert_eq!(raw.commit.as_deref(), Some("gongan"));
        assert_eq!(
            fixture.journal_count(
                "SELECT commits FROM pinyin_autocorrect_suppressions WHERE input='gongan'"
            ),
            1
        );

        type_text(&mut session, "gongan");
        let snapshot = session.snapshot();
        assert!(snapshot.candidates.iter().all(|row| row.word != "公干"));
        let literal = snapshot
            .candidates
            .iter()
            .find(|row| row.word == "公安")
            .expect("拒绝改字后仍能选择字面整词");
        assert_eq!(literal.canonical_pinyin, "gong'an");
        assert!(literal.corrected_from.is_empty());
        assert_eq!(
            select_word(&mut session, "公安").commit.as_deref(),
            Some("公安")
        );
        assert!(session.snapshot().editing_text.is_empty());
    }

    /// 904bd0976 / 8d046e269: mixed Wubi asks quanpin for the same letters, and that request honours the refusal too, so a correction the user turned down by committing raw does not come back through the Wubi pinyin fallback.
    #[test]
    fn a_refused_correction_stays_refused_in_mixed_wubi() {
        let fixture = Fixture::new(&[("shang", "上", 100), ("sha", "沙", 50)], &[]);
        let types = autocorrect_type::TRANSPOSITION | autocorrect_type::NEIGHBOR;
        let mixed_wubi = |o: &mut SessionOptions| {
            o.scheme = SchemeType::Wubi;
            o.wubi.mixed_pinyin = true;
            o.autocorrect_types = types;
        };
        let offers_correction = |session: &Session| {
            session
                .snapshot()
                .candidates
                .iter()
                .any(|item| !item.corrected_from.is_empty())
        };

        // Without a refusal the fallback offers the neighbor correction, otherwise the check below proves nothing.
        let mut wubi = fixture.session(mixed_wubi);
        type_text(&mut wubi, "shabg");
        assert_eq!(wubi.snapshot().editing_text, "shabg");
        assert!(
            offers_correction(&wubi),
            "mixed wubi did not offer the correction: {:?}",
            words(&wubi)
        );
        cancel(&mut wubi);
        drop(wubi);

        // The refusal is learned where it can be: in quanpin, by committing the raw letters.
        let mut quanpin = fixture.session(|o| o.autocorrect_types = types);
        type_text(&mut quanpin, "shabg");
        let raw = quanpin.command(crate::types::Command::CommitRaw);
        assert_eq!(raw.commit.as_deref(), Some("shabg"));
        assert_eq!(
            fixture.journal_count(
                "SELECT commits FROM pinyin_autocorrect_suppressions WHERE input='shabg'"
            ),
            1
        );
        drop(quanpin);

        let mut wubi = fixture.session(mixed_wubi);
        type_text(&mut wubi, "shabg");
        assert_eq!(wubi.snapshot().editing_text, "shabg");
        assert!(
            !offers_correction(&wubi),
            "the refused correction came back through mixed wubi: {:?}",
            words(&wubi)
        );
    }

    /// 904bd0976: a sentence a neural model picked has no dictionary row to re-rank, so selecting it stores the sentence as a user phrase like a lattice sentence. Needs the keyboard model from `MSIME_EVAL_RESOURCES`.
    #[test]
    fn a_neural_sentence_is_learned_as_a_sentence() {
        let model = match crate::lattice::neural::test_model_path(assets::NEURAL_MODEL_KEYBOARD) {
            Ok(model) => model,
            Err(reason) => {
                eprintln!("skipping a_neural_sentence_is_learned_as_a_sentence: {reason}");
                return;
            }
        };
        let fixture = Fixture::new(
            &[
                ("shu'ru", "输入", 20000),
                ("fa", "法", 800000),
                ("fa", "发", 900000),
                ("fa", "罚", 100000),
            ],
            &[],
        );
        std::fs::copy(
            &model,
            fixture.paths.resource(assets::NEURAL_MODEL_KEYBOARD),
        )
        .unwrap();
        Connection::open(fixture.paths.dictionary(assets::MAIN_DICTIONARY))
            .unwrap()
            .execute_batch("CREATE TABLE IF NOT EXISTS tbl_3_s(key TEXT, jp TEXT, value TEXT, weight INTEGER);")
            .unwrap();
        let mut session = fixture.session(|o| {
            o.sentence_association.neural_keyboard = true;
            o.sentence_association.show_next_on_duplicate = true;
        });
        type_text(&mut session, "shurufa");
        let neural = session
            .snapshot()
            .candidates
            .into_iter()
            .find(|item| item.source == CandidateSource::NeuralKeyboard)
            .unwrap_or_else(|| panic!("no neural row: {:?}", words(&session)));
        let result = select_word(&mut session, &neural.word);
        assert_eq!(result.commit.as_deref(), Some(neural.word.as_str()));
        assert_eq!(result.diagnostic, None);
        assert_eq!(
            fixture.main_count(&format!(
                "SELECT count(*) FROM tbl_3_s WHERE key='shu''ru''fa' AND value='{}'",
                neural.word
            )),
            1
        );
        assert_eq!(
            fixture.journal_count(&format!(
                "SELECT user_inserted FROM user_dictionary_operations WHERE key='shu''ru''fa' AND value='{}'",
                neural.word
            )),
            1
        );
    }

    /// test_online_input_session.cpp (personal-learning overlay): a selected cloud word is stored under the typed reading when every character can have it; a character known under other readings only is refused, one no table knows is accepted.
    #[test]
    fn online_words_are_learned_only_under_a_reading_they_can_have() {
        let fixture = Fixture::new(
            &[
                ("ni", "你", 100),
                ("hao", "好", 100),
                ("ma", "马", 100),
                // Gives the two-syllable table the learned word goes into.
                ("ni'ni", "妮妮", 1),
            ],
            &[],
        );
        let mut session = fixture.session(|_| {});
        for (word, stored) in [("拟好", true), ("你马", false)] {
            type_text(&mut session, "nihao");
            let query = session
                .online_query()
                .expect("a complete pinyin input asks online");
            assert!(session.apply_online_candidates(
                &query,
                &[word.to_owned()],
                CandidateSource::CloudSuggestion
            ));
            let result = select_word(&mut session, word);
            assert_eq!(result.commit.as_deref(), Some(word));
            assert_eq!(result.diagnostic, None);
            let rows = fixture.main_count(&format!(
                "SELECT count(*) FROM tbl_2_n WHERE key='ni''hao' AND value='{word}'"
            ));
            assert_eq!(rows, i64::from(stored), "{word}");
        }
        assert_eq!(
            fixture.journal_count("SELECT user_inserted FROM user_dictionary_operations WHERE key='ni''hao' AND value='拟好'"),
            1
        );
    }

    #[test]
    fn ai_alternative_readings_do_not_learn_unverified_local_syllables() {
        let fixture = Fixture::new(
            &[("ni", "你", 100), ("hao", "好", 100), ("ni'ni", "妮妮", 1)],
            &[],
        );
        let mut session = fixture.session(|_| {});
        type_text(&mut session, "nihao");
        let query = session.online_query().unwrap();
        assert!(session.apply_online_candidates(
            &query,
            &["拟好".into()],
            CandidateSource::AiSuggestion
        ));
        let result = select_word(&mut session, "拟好");
        assert_eq!(result.commit.as_deref(), Some("拟好"));
        assert_eq!(result.diagnostic, None);
        assert_eq!(
            fixture.main_count("SELECT count(*) FROM tbl_2_n WHERE key='ni''hao' AND value='拟好'"),
            0
        );
        assert_eq!(fixture.journal_count("SELECT count(*) FROM user_dictionary_operations WHERE key='ni''hao' AND value='拟好'"), 0);
    }

    /// Fixture F_TC (test_typo_correction_input_session.cpp:120-142).
    fn typo_fixture() -> Fixture {
        let fixture = Fixture::new(
            &[
                ("mei", "没", 1000),
                ("mei", "美", 900),
                ("gan", "干", 1000),
                ("guan", "关", 500),
                ("xi", "系", 1000),
                ("guan'xi", "关系", 100_000),
            ],
            &[],
        );
        Connection::open(fixture.paths.dictionary(assets::MAIN_DICTIONARY))
            .unwrap()
            .execute_batch("CREATE TABLE IF NOT EXISTS tbl_3_m(key TEXT, jp TEXT, value TEXT, weight INTEGER);")
            .unwrap();
        fixture
    }

    /// test_typo_correction_input_session.cpp:314-335: selecting the typo sentence counts the accepted syllable typo and stores the sentence under its corrected reading; with learning off nothing is counted.
    #[test]
    fn an_accepted_typo_sentence_is_counted_and_stored() {
        let all_types = autocorrect_type::TRANSPOSITION
            | autocorrect_type::NEIGHBOR
            | autocorrect_type::MISSING_OR_EXTRA;
        for learning in [true, false] {
            let fixture = typo_fixture();
            let mut session = fixture.session(|o| {
                o.autocorrect_types = all_types;
                o.learning = learning;
            });
            type_text(&mut session, "meiganxi");
            let result = select_word(&mut session, "没关系");
            assert_eq!(result.commit.as_deref(), Some("没关系"));
            assert_eq!(result.diagnostic, None);
            let typos = fixture.journal_count(
                "SELECT accepted FROM pinyin_typo_counts WHERE typed='gan' AND intended='guan'",
            );
            assert_eq!(typos, i64::from(learning));
            let stored = fixture.main_count(
                "SELECT count(*) FROM tbl_3_m WHERE key='mei''guan''xi' AND value='没关系'",
            );
            assert_eq!(stored, i64::from(learning));
            if learning {
                assert_eq!(
                    crate::user_dictionary::typo_profile::PersonalTypoProfile::shared(
                        &fixture.journal()
                    )
                    .accepted("gan", "guan"),
                    1
                );
            }
        }
    }

    /// The first row the session would store as a sentence, if any.
    fn sentence_row(session: &Session) -> Option<(usize, String)> {
        session
            .snapshot()
            .candidates
            .iter()
            .position(|item| item.source.is_sentence_learning())
            .map(|index| (index, session.snapshot().candidates[index].word.to_string()))
    }

    /// ISC:51-53: a generated sentence longer than `MAX_LEARNED_SENTENCE_SYLLABLES` is committed but never stored; one at the cap is.
    #[test]
    fn a_sentence_longer_than_the_cap_is_committed_but_not_stored() {
        let fixture = Fixture::new(&[("yi", "一", 100), ("er", "二", 100)], &[]);
        // Both tables exist, so only the cap can keep the longer sentence out.
        Connection::open(fixture.paths.dictionary(assets::MAIN_DICTIONARY))
            .unwrap()
            .execute_batch(
                "CREATE TABLE tbl_7_y(key TEXT, jp TEXT, value TEXT, weight INTEGER);\
                 CREATE TABLE tbl_others_y(key TEXT, jp TEXT, value TEXT, weight INTEGER);",
            )
            .unwrap();
        for syllables in [
            MAX_LEARNED_SENTENCE_SYLLABLES + 1,
            MAX_LEARNED_SENTENCE_SYLLABLES,
        ] {
            let mut session = fixture.session(|_| {});
            type_text(&mut session, &"yi".repeat(syllables));
            let (index, word) = sentence_row(&session).unwrap_or_else(|| {
                panic!(
                    "no generated sentence for {syllables} syllables: {:?}",
                    words(&session)
                )
            });
            assert_eq!(word.chars().count(), syllables);
            let result = session.select(index);
            assert_eq!(result.commit.as_deref(), Some(word.as_str()));
            assert_eq!(result.diagnostic, None);
            // The SQL literal of yi'yi'...: each apostrophe doubled.
            let key = vec!["yi"; syllables].join("''");
            let stored = fixture.journal_count(&format!(
                "SELECT count(*) FROM user_dictionary_operations WHERE key='{key}' AND value='{word}' AND user_inserted=1"
            ));
            let table = crate::format::quanpin_table(syllables, b'y').unwrap();
            let in_main = fixture.main_count(&format!(
                "SELECT count(*) FROM {table} WHERE value='{word}'"
            ));
            if syllables > MAX_LEARNED_SENTENCE_SYLLABLES {
                assert_eq!(
                    fixture.journal_count("SELECT count(*) FROM user_dictionary_operations"),
                    0
                );
                assert_eq!(in_main, 0);
            } else {
                assert_eq!(stored, 1);
                assert_eq!(in_main, 1);
            }
        }
    }

    /// input_session_composition.cpp:562-600: the English and Japanese modes offer Generated and online rows too, but none of them is a pinyin sentence, so selecting one stores nothing. Today these rows also carry no canonical pinyin, so the empty-reading check rejects them as well; the test pins the outcome, whichever check makes it.
    #[test]
    fn generated_rows_outside_pinyin_composition_are_not_stored() {
        let fixture = Fixture::new(&[("ni", "你", 100), ("hao", "好", 100)], &[]);
        for mode in [
            "temporary English",
            "dedicated English",
            "temporary Japanese",
        ] {
            let mut session = fixture.session(|_| {});
            match mode {
                "temporary English" => {
                    assert!(session.character(b'Y', true).handled);
                    type_text(&mut session, "zzq");
                }
                "dedicated English" => {
                    session.set_dedicated_english(true);
                    type_text(&mut session, "zzq");
                }
                _ => {
                    assert!(session.character(b'R', true).handled);
                    type_text(&mut session, "ka");
                }
            }
            let (index, word) = sentence_row(&session)
                .unwrap_or_else(|| panic!("{mode} offers no generated row: {:?}", words(&session)));
            let result = session.select(index);
            assert_eq!(result.commit.as_deref(), Some(word.as_str()), "{mode}");
            assert_eq!(
                fixture.journal_count("SELECT count(*) FROM user_dictionary_operations"),
                0,
                "{mode} stored {word}"
            );
        }
        assert_eq!(fixture.main_count("SELECT count(*) FROM tbl_1_n"), 1);

        // A cloud answer to Japanese `ka` is an online row, which the session otherwise stores under the typed reading.
        let mut session = fixture.session(|o| o.scheme = SchemeType::JapaneseRomaji);
        type_text(&mut session, "ka");
        let query = session.online_query().expect("a Japanese cloud query");
        assert!(session.apply_online_candidates(
            &query,
            &["蚊".to_owned()],
            CandidateSource::CloudSuggestion
        ));
        let result = select_word(&mut session, "蚊");
        assert_eq!(result.commit.as_deref(), Some("蚊"));
        assert_eq!(
            fixture.journal_count("SELECT count(*) FROM user_dictionary_operations"),
            0
        );
    }

    /// test_runtime_isolation.cpp:618-642: a pin the journal refuses is reported, and the list keeps its order.
    #[test]
    fn a_failed_pin_reports_and_keeps_the_order() {
        let fixture = Fixture::new(&FQ, &[]);
        std::fs::create_dir(fixture.journal()).unwrap();
        let mut session = fixture.session(|o| o.learning = false);
        type_text(&mut session, "ni");
        let before = session.snapshot();
        let index = words(&session)
            .iter()
            .position(|word| word == "己")
            .unwrap();
        let result = session.pin(index);
        assert!(result.handled);
        assert_eq!(result.commit, None);
        assert_eq!(
            result.diagnostic.as_deref(),
            Some(diagnostics::FREQUENCY_NOT_PERSISTED)
        );
        let after = session.snapshot();
        assert_eq!(after.preedit, before.preedit);
        assert_eq!(after.candidates[0].word, before.candidates[0].word);
        assert_eq!(
            fixture.main_count("SELECT weight FROM tbl_1_n WHERE value='己'"),
            50
        );
    }
}
