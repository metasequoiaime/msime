use super::{scheme_type, EngineSnapshot, InputEngine, Runtime, SchemeType};
use msime_engine::ordering::{DICTIONARY_SOURCES, LATTICE_SOURCE};

impl<E: InputEngine> Runtime<E> {
    /// 由宿主在新建会话时调用，下一次取引擎快照后才生效。
    pub fn enable_compact_sentence_readings(&mut self) {
        self.compact_sentence_readings = true;
    }

    /// 展示时折叠 26 键全拼里明显拥挤的超长备选切分。
    pub(super) fn compact_sentence_readings(&mut self) -> bool {
        let snapshot = &self.cached;
        let count = snapshot.candidates.len();
        if !self.compact_sentence_readings
            || self.settled_rerank_enabled
            || scheme_type(snapshot.scheme) != Some(SchemeType::Quanpin)
            || snapshot.grid_composing
            || !snapshot.conversion.is_empty()
            || snapshot.caret_edit_suffix
            || snapshot.local_mode != "none"
            || snapshot.editing_text.contains('\'')
            || snapshot.candidate_sources.len() != count
            || snapshot.candidate_answers_key.len() != count
            || snapshot.candidate_corrected.len() != count
            || snapshot.candidate_positions.len() != count
            || snapshot.candidate_codes.len() != count
            || snapshot.candidate_annotations.len() != count
        {
            return false;
        }

        // 用引擎最早给出的字面整句认正常字数。模型可以选中另一种切分，但不改变参照的字数。
        let literal_sentence = |seat: usize| {
            snapshot.candidate_sources[seat] == LATTICE_SOURCE
                && snapshot.candidate_answers_key[seat]
                && !snapshot.candidate_corrected[seat]
        };
        let Some(primary) = (0..count)
            .filter(|&seat| literal_sentence(seat))
            .min_by_key(|&seat| self.engine_index(seat))
        else {
            return false;
        };
        let width = snapshot.candidates[primary].chars().count();
        if width < 3
            || !(0..count).any(|seat| {
                !snapshot.candidate_answers_key[seat]
                    && !snapshot.candidate_corrected[seat]
                    && DICTIONARY_SOURCES.contains(&snapshot.candidate_sources[seat])
            })
        {
            return false;
        }

        let overlong = |seat: usize| {
            literal_sentence(seat)
                && snapshot.candidate_positions[seat] == 0
                && !snapshot
                    .candidate_touch_supported
                    .get(seat)
                    .copied()
                    .unwrap_or(false)
                && snapshot.candidates[seat].chars().count() > width
        };
        // 沿用整句首屏的三个名额判断拥挤。保留排序最靠前的超长读法和两个首选座位。
        let mut backups = (0..count).filter(|&seat| overlong(seat));
        let Some(first_backup) = backups.next() else {
            return false;
        };
        if backups.nth(2).is_none() {
            return false;
        }
        let hidden = |seat: usize| {
            seat > 0 && self.engine_index(seat) != 0 && seat != first_backup && overlong(seat)
        };
        let mut order: Vec<usize> = (0..count).filter(|&seat| !hidden(seat)).collect();
        let visible = order.len();
        promote_long_word_readings(
            snapshot,
            primary,
            self.page_size,
            &literal_sentence,
            &mut order,
        );
        order.extend((0..count).filter(|&seat| hidden(seat)));
        self.hidden_sentence_readings = count - visible;
        if self.hidden_sentence_readings == 0 {
            return false;
        }
        self.apply_candidate_order(&order);
        true
    }
}

fn promote_long_word_readings(
    snapshot: &EngineSnapshot,
    primary: usize,
    page_size: usize,
    literal_sentence: &impl Fn(usize) -> bool,
    visible: &mut [usize],
) {
    let evidence = |seat| {
        snapshot
            .candidate_static_evidence
            .get(seat)
            .copied()
            .flatten()
    };
    let Some(primary_evidence) = evidence(primary) else {
        return;
    };
    let minimum_word = primary_evidence.longest_word_characters.max(2);
    // 给已经折叠长切分的展开表补两个有长词支持的备选。保留首屏和最多五格的固定词位置。
    let first_page = page_size.max(5);
    let primary_code = &snapshot.candidate_codes[primary];
    for insertion in first_page..visible.len().min(first_page + 2) {
        let best = visible[insertion..]
            .iter()
            .enumerate()
            .take_while(|&(_, &seat)| snapshot.candidate_positions[seat] == 0)
            .filter_map(|(offset, &seat)| {
                let candidate = evidence(seat)?;
                (literal_sentence(seat)
                    && &snapshot.candidate_codes[seat] == primary_code
                    && candidate.characters == primary_evidence.characters
                    && candidate.longest_word_characters > minimum_word)
                    .then_some((offset, candidate.log_prob_milli_nats))
            })
            .max_by_key(|&(offset, score)| (score, std::cmp::Reverse(offset)));
        let Some((offset, _)) = best else {
            break;
        };
        visible[insertion..=insertion + offset].rotate_right(1);
    }
}
