use crate::*;
use msime_client_core::chinese_conversion::{
    convert_to_traditional, is_simplified_spelling, preferred_simplified_character,
    traditional_spellings, TraditionalVariant,
};
use msime_engine::{CandidateSource, SchemeType};
use std::collections::HashMap;
use std::sync::Arc;

const CACHE_LIMIT: usize = 16384;

struct WordSpellings {
    spellings: Vec<String>,
    simplified: bool,
    simplified_character: bool,
}

impl WordSpellings {
    fn new(word: &str, variant: TraditionalVariant) -> Self {
        let simplified = is_simplified_spelling(word);
        Self {
            spellings: traditional_spellings(word, variant),
            simplified,
            simplified_character: simplified && is_single_character(word),
        }
    }
}

fn is_single_character(text: &str) -> bool {
    text.chars().count() == 1
}

struct Claim<'a> {
    owner: &'a str,
    first_character: Option<&'a str>,
    shared: bool,
    preferred: Option<&'a str>,
}

impl<'a> Claim<'a> {
    fn new(word: &'a str) -> Self {
        Self {
            owner: word,
            first_character: None,
            shared: false,
            preferred: None,
        }
    }

    fn list(&mut self, word: &'a str, listed: &WordSpellings, spelling: &str) {
        if listed.simplified && word == spelling {
            self.owner = word;
        }
        if !listed.simplified_character || !is_single_character(spelling) {
            return;
        }
        self.shared |= *self.first_character.get_or_insert(word) != word;
        if preferred_simplified_character(spelling) == word {
            self.preferred = Some(word);
        }
    }

    fn owner(&self) -> &'a str {
        self.preferred.filter(|_| self.shared).unwrap_or(self.owner)
    }
}

struct Seat {
    row: usize,
    spelling: Option<(Arc<WordSpellings>, usize)>,
}

impl Seat {
    fn spelled(&self) -> Option<&str> {
        self.spelling
            .as_ref()
            .map(|(word, index)| word.spellings[*index].as_str())
    }
}

struct Listed {
    word: Arc<WordSpellings>,
    lead: usize,
    count: usize,
}

impl Listed {
    fn indices(&self) -> impl Iterator<Item = usize> + '_ {
        std::iter::once(self.lead)
            .chain((0..self.word.spellings.len()).filter(|&index| index != self.lead))
            .take(self.count)
    }
}

struct HeldPiece {
    start: usize,
    word: String,
    spelled: String,
}

struct SelectedSpelling {
    word: String,
    spelled: String,
    altered: bool,
}

#[derive(Default)]
pub(crate) struct SpellingSeats {
    declared: bool,
    cache: HashMap<String, Arc<WordSpellings>>,
    cache_variant: TraditionalVariant,
    seats: Vec<Seat>,
    rows: usize,
    parked: usize,
    held: Vec<HeldPiece>,
    flushed: String,
    selected: Option<SelectedSpelling>,
}

impl SpellingSeats {
    pub(crate) fn parked(&self) -> usize {
        self.parked
    }

    fn layout(&self) -> Vec<(usize, Option<usize>)> {
        self.seats
            .iter()
            .map(|seat| (seat.row, seat.spelling.as_ref().map(|(_, index)| *index)))
            .collect()
    }

    pub(crate) fn forget(&mut self) {
        self.seats.clear();
        self.parked = 0;
    }

    pub(crate) fn begin_action(&mut self) {
        self.selected = None;
        self.flushed.clear();
    }

    fn row_of(&self, seat: usize) -> usize {
        self.seats.get(seat).map_or(seat, |seat| seat.row)
    }

    fn lookup(&mut self, word: &str) -> Arc<WordSpellings> {
        if let Some(found) = self.cache.get(word) {
            return found.clone();
        }
        let found = Arc::new(WordSpellings::new(word, self.cache_variant));
        self.cache.insert(word.to_owned(), found.clone());
        found
    }

    fn altered_prefix(&self, prefix: &str) -> bool {
        self.held.iter().any(|piece| {
            prefix
                .get(piece.start..)
                .is_some_and(|rest| rest.starts_with(&piece.word))
        })
    }

    pub(crate) fn spell_prefix(&self, prefix: &str, variant: TraditionalVariant) -> String {
        let mut spelled = String::new();
        let mut done = 0;
        for piece in &self.held {
            let Some(rest) = prefix.get(piece.start..) else {
                continue;
            };
            if piece.start < done || !rest.starts_with(&piece.word) {
                continue;
            }
            spelled.push_str(&convert_to_traditional(&prefix[done..piece.start], variant));
            spelled.push_str(&piece.spelled);
            done = piece.start + piece.word.len();
        }
        spelled.push_str(&convert_to_traditional(&prefix[done..], variant));
        spelled
    }

    fn spell_commit(&self, commit: &str, variant: TraditionalVariant) -> String {
        let prefix = self.flushed.as_str();
        if let Some(rest) = commit.strip_prefix(prefix) {
            let altered_prefix = self.altered_prefix(prefix);
            if let Some(selected) = &self.selected {
                if selected.altered || altered_prefix {
                    if let Some(at) = rest.rfind(&selected.word) {
                        let mut spelled = self.spell_prefix(prefix, variant);
                        spelled.push_str(&convert_to_traditional(&rest[..at], variant));
                        spelled.push_str(&selected.spelled);
                        spelled.push_str(&convert_to_traditional(
                            &rest[at + selected.word.len()..],
                            variant,
                        ));
                        return spelled;
                    }
                }
            } else if altered_prefix {
                let mut spelled = self.spell_prefix(prefix, variant);
                spelled.push_str(&convert_to_traditional(rest, variant));
                return spelled;
            }
        }
        convert_to_traditional(commit, variant)
    }
}

fn expands(source: u8) -> Option<bool> {
    use CandidateSource::*;
    match CandidateSource::from_u8(source)? {
        Database | UserDatabase => Some(true),
        CloudSuggestion | AiSuggestion | Generated | Fallback | NeuralKeyboard | Collocation => {
            Some(false)
        }
        _ => None,
    }
}

fn keeps_wubi_form(word: &str, code: &str) -> bool {
    matches!(
        (word, code),
        ("于", "gf" | "gfk") | ("余", "wtu" | "wgs" | "wgsu")
    )
}

fn gather<T: Clone + Default>(column: &mut Vec<T>, rows: usize, order: &[usize], last: &[bool]) {
    if column.len() != rows {
        return;
    }
    let mut old = std::mem::take(column);
    column.extend(order.iter().zip(last).map(|(&from, &last)| {
        if last {
            std::mem::take(&mut old[from])
        } else {
            old[from].clone()
        }
    }));
}

impl<E: InputEngine> Runtime<E> {
    pub fn set_traditional_spellings(&mut self, declared: bool) {
        if self.spellings.declared != declared {
            let kept = self.collapse_spellings();
            self.spellings.declared = declared;
            self.expand_spellings(kept.as_deref());
        }
    }

    fn spelling_variant(&self) -> Option<TraditionalVariant> {
        let (traditional, variant) = self.multilingual_output;
        (self.spellings.declared && traditional).then_some(variant)
    }

    fn lists_spellings(&self) -> Option<TraditionalVariant> {
        let variant = self.spelling_variant()?;
        (crate::runtime::script_conversion(self.cached.scheme, &self.cached.local_mode)
            && self.cached.conversion.is_empty()
            && matches!(self.cached.local_mode.as_str(), "none" | "super_jianpin")
            && !self.has_clipboard_rows())
        .then_some(variant)
    }

    pub(crate) fn row_of(&self, seat: usize) -> usize {
        self.spellings.row_of(seat)
    }

    pub(crate) fn spelling_layout(&self) -> Vec<(usize, Option<usize>)> {
        self.spellings.layout()
    }

    fn reseat_ai_row(&self, seats: &mut Vec<Seat>, visible: usize) {
        let is_ai = |row: usize| {
            matches!(
                self.cached
                    .candidate_sources
                    .get(row)
                    .copied()
                    .and_then(CandidateSource::from_u8),
                Some(CandidateSource::AiSuggestion | CandidateSource::AiPending)
            )
        };
        let Some(ai_row) = (0..visible).find(|&row| is_ai(row)) else {
            return;
        };
        let Some(from) = seats.iter().position(|seat| seat.row == ai_row) else {
            return;
        };
        let contacts = self
            .cached
            .candidate_sources
            .iter()
            .take_while(|&&source| source == CandidateSource::Contact as u8)
            .count();
        let last_of_first_page = self.page_size.saturating_sub(1).max(1).max(contacts);
        let other_rows = (0..visible).filter(|&row| !is_ai(row)).count();
        if ai_row != last_of_first_page.min(other_rows) {
            return;
        }
        let other_seats = seats.iter().filter(|seat| !is_ai(seat.row)).count();
        let seat = seats.remove(from);
        seats.insert(last_of_first_page.min(other_seats), seat);
    }

    pub(crate) fn collapse_spellings(&mut self) -> Option<String> {
        if self.spellings.seats.is_empty() {
            return None;
        }
        let seats = std::mem::take(&mut self.spellings.seats);
        let highlighted = seats.get(self.highlighted);
        let kept = highlighted.and_then(Seat::spelled).map(str::to_owned);
        if let Some(seat) = highlighted {
            self.highlighted = seat.row;
        }
        let mut first = vec![None; self.spellings.rows];
        for (position, seat) in seats.iter().enumerate() {
            first[seat.row].get_or_insert(position);
        }
        let order: Vec<usize> = first.into_iter().flatten().collect();
        self.gather_seats(seats.len(), &order);
        self.spellings.parked = 0;
        kept
    }

    fn gather_seats(&mut self, rows: usize, order: &[usize]) {
        if rows == order.len() && order.iter().enumerate().all(|(seat, &from)| seat == from) {
            return;
        }
        msime_engine::ordering::ensure_engine_order(&mut self.engine_order, rows);
        let mut last = vec![false; order.len()];
        let mut seen = vec![false; rows];
        for (position, &from) in order.iter().enumerate().rev() {
            last[position] = !std::mem::replace(&mut seen[from], true);
        }
        let snapshot = &mut self.cached;
        macro_rules! columns {
            ($($column:expr),*) => { $(gather(&mut $column, rows, order, &last);)* };
        }
        columns!(
            snapshot.candidates,
            snapshot.candidate_codes,
            snapshot.candidate_annotations,
            snapshot.candidate_sources,
            snapshot.candidate_positions,
            snapshot.candidate_corrected,
            snapshot.candidate_answers_key,
            snapshot.candidate_static_evidence,
            snapshot.candidate_contest,
            snapshot.candidate_touch_supported,
            snapshot.candidate_confident_correction,
            self.engine_order
        );
        self.remap_plugin_seats(rows, order, &last);
    }

    pub(crate) fn expand_spellings(&mut self, kept: Option<&str>) {
        let Some(variant) = self.lists_spellings() else {
            return;
        };
        if self.spellings.cache_variant != variant || self.spellings.cache.len() > CACHE_LIMIT {
            self.spellings.cache.clear();
            self.spellings.cache_variant = variant;
        }
        let rows = self.cached.candidates.len();
        let visible = self.visible_len();
        if visible == 0 {
            return;
        }
        let wubi = self.cached.scheme == SchemeType::Wubi as u8
            && !self.cached.answered_by_pinyin_fallback
            && !self.cached.dedicated_english;
        let listed: Vec<Option<Listed>> = (0..visible)
            .map(|row| {
                let source = self.cached.candidate_sources.get(row).copied().unwrap_or(0);
                let all = expands(source)?;
                let text = &self.cached.candidates[row];
                let word = self.spellings.lookup(text);
                let keep = wubi
                    && all
                    && self
                        .cached
                        .candidate_codes
                        .get(row)
                        .is_some_and(|code| keeps_wubi_form(text, code));
                let lead = if keep {
                    word.spellings
                        .iter()
                        .position(|spelling| spelling == text)
                        .unwrap_or(0)
                } else {
                    0
                };
                let count = if all { word.spellings.len() } else { 1 };
                Some(Listed { word, lead, count })
            })
            .collect();
        let mut claims: HashMap<&str, Claim> = HashMap::with_capacity(visible);
        for (row, listed) in listed.iter().enumerate() {
            let Some(listed) = listed else { continue };
            let word = self.cached.candidates[row].as_str();
            for index in listed.indices() {
                let spelling = listed.word.spellings[index].as_str();
                claims
                    .entry(spelling)
                    .or_insert_with(|| Claim::new(word))
                    .list(word, &listed.word, spelling);
            }
        }
        let mut seats = Vec::with_capacity(rows);
        let mut parked = Vec::new();
        for (row, listed) in listed.iter().enumerate() {
            let Some(listed) = listed else {
                seats.push(Seat {
                    row,
                    spelling: None,
                });
                continue;
            };
            let before = seats.len();
            seats.extend(
                listed
                    .indices()
                    .filter(|&index| {
                        claims[listed.word.spellings[index].as_str()].owner()
                            == self.cached.candidates[row]
                    })
                    .map(|index| Seat {
                        row,
                        spelling: Some((listed.word.clone(), index)),
                    }),
            );
            if seats.len() == before {
                parked.push(row);
            }
        }
        self.reseat_ai_row(&mut seats, visible);
        let highlighted_row = self.highlighted;
        let highlighted = seats
            .iter()
            .position(|seat| {
                seat.row == highlighted_row && kept.is_some() && seat.spelled() == kept
            })
            .or_else(|| seats.iter().position(|seat| seat.row == highlighted_row))
            .or_else(|| {
                let listed = listed.get(highlighted_row)?.as_ref()?;
                let lead = listed.word.spellings[listed.lead].as_str();
                seats.iter().position(|seat| seat.spelled() == Some(lead))
            })
            .unwrap_or(0);
        self.spellings.parked = parked.len();
        seats.extend((visible..rows).chain(parked).map(|row| Seat {
            row,
            spelling: None,
        }));
        let order: Vec<usize> = seats.iter().map(|seat| seat.row).collect();
        self.gather_seats(rows, &order);
        self.spellings.rows = rows;
        self.spellings.seats = seats;
        self.highlighted = highlighted;
    }

    pub(crate) fn respell(&mut self, output: (bool, TraditionalVariant)) {
        let listed = !self.spellings.seats.is_empty();
        self.collapse_spellings();
        self.multilingual_output = output;
        self.expand_spellings(None);
        if listed || !self.spellings.seats.is_empty() {
            let _ = self.advance();
        }
    }

    pub(crate) fn spelled_candidate(&self, seat: usize, plain: &str) -> Option<String> {
        let variant = self.spelling_variant()?;
        let entry = self.spellings.seats.get(seat)?;
        let (word, index) = entry.spelling.as_ref()?;
        let spelling = &word.spellings[*index];
        let prefix = &self.cached.caret_edit_prefix;
        Some(if entry.row != 0 || prefix.is_empty() {
            spelling.clone()
        } else if *index == 0 {
            convert_to_traditional(plain, variant)
        } else {
            convert_to_traditional(prefix, variant) + spelling
        })
    }

    pub(crate) fn capture_spelling(&mut self, seat: usize, edge: Option<CandidateEdge>) {
        let Some(word) = self.cached.candidates.get(seat) else {
            return;
        };
        let listed = self
            .spellings
            .seats
            .get(seat)
            .and_then(|seat| seat.spelling.as_ref());
        let selected = match (listed, edge) {
            (Some((spellings, index)), None) => SelectedSpelling {
                word: word.clone(),
                spelled: spellings.spellings[*index].clone(),
                altered: *index != 0,
            },
            (Some((spellings, index)), Some(edge)) => SelectedSpelling {
                word: edge.character(word).to_owned(),
                spelled: edge.character(&spellings.spellings[*index]).to_owned(),
                altered: true,
            },
            (None, Some(edge)) => {
                let Some(variant) = self.spelling_variant() else {
                    return;
                };
                SelectedSpelling {
                    word: edge.character(word).to_owned(),
                    spelled: edge
                        .character(&convert_to_traditional(word, variant))
                        .to_owned(),
                    altered: true,
                }
            }
            (None, None) => return,
        };
        self.spellings.selected = Some(selected);
    }

    pub(crate) fn hold_spelling(&mut self, piece: &str) {
        let start = self.phrase_prefix.len() - piece.len();
        self.spellings.held.retain(|held| held.start < start);
        let Some(selected) = self.spellings.selected.take() else {
            return;
        };
        let Some(at) = piece.rfind(&selected.word).filter(|_| selected.altered) else {
            return;
        };
        self.spellings.held.push(HeldPiece {
            start: start + at,
            word: selected.word,
            spelled: selected.spelled,
        });
    }

    pub(crate) fn flush_spelling(&mut self, held: &str) {
        if self.spellings.declared {
            self.spellings.flushed.clear();
            self.spellings.flushed.push_str(held);
        }
    }

    pub(crate) fn shown_phrase_prefix(&self) -> String {
        match self.spelling_variant() {
            Some(variant)
                if !self.phrase_prefix.is_empty()
                    && crate::runtime::script_conversion(
                        self.cached.scheme,
                        &self.cached.local_mode,
                    ) =>
            {
                self.spellings.spell_prefix(&self.phrase_prefix, variant)
            }
            _ => self.phrase_prefix.clone(),
        }
    }

    pub(crate) fn spell_transition(&mut self, transition: &mut Transition) {
        let Some(variant) = self.spelling_variant() else {
            return;
        };
        let Some(context) = transition
            .commit_context
            .as_mut()
            .filter(|context| context.script_conversion)
        else {
            return;
        };
        let Some(commit) = transition.commit.as_mut() else {
            return;
        };
        let spelled = self.spellings.spell_commit(commit, variant);
        transition.unconverted = Some(std::mem::replace(commit, spelled));
        if let Some(suffix) = transition.commit_cursor_suffix.as_mut() {
            *suffix = convert_to_traditional(suffix, variant);
        }
        context.script_conversion = false;
    }
}
