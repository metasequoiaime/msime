//! 14／18 键双拼的逐音节直接辅助码。保留原组码和普通候选，只为带辅码的完整解释补查候选。

use std::cmp::Reverse;
use std::collections::HashMap;

use super::{KeyGrid, NineKeySession, SpellingTable, DIGIT_LIMIT, QUERY_PATH_LIMIT};
use crate::helpcode::SharedKeymap;
use crate::quanpin::dictionary::RowCacheBatch;
use crate::shared_string::SharedString;
use crate::types::{FuzzyPinyinOptions, WordItem};

pub(super) struct GridDirect {
    table: SharedKeymap,
    uppercase: bool,
    slash: bool,
}

impl NineKeySession {
    pub(crate) fn set_grid_direct(
        &mut self,
        table: Option<SharedKeymap>,
        uppercase: bool,
        slash: bool,
    ) {
        self.direct = table.map(|table| GridDirect {
            table,
            uppercase,
            slash,
        });
    }

    pub(crate) fn grid_direct_slash_available(&self) -> bool {
        let Some(direct) = self.direct.as_ref().filter(|direct| direct.slash) else {
            return false;
        };
        if self.helpcode.is_some() || self.caret.is_some() || self.digits.len() >= DIGIT_LIMIT {
            return false;
        }
        if self.digits.len() < 3 || self.digits.ends_with('/') {
            return false;
        }
        let input = GridDirectInput::new(
            self.grid.spelling_table(),
            &self.digits,
            &self.locked,
            &self.splits,
            self.initial.map(|initial| initial.letter),
        );
        input.can_accept_slash(direct)
    }

    pub(crate) fn append_grid_direct_slash(&mut self) -> bool {
        if !self.grid_direct_slash_available() {
            return false;
        }
        self.digits.push('/');
        self.refresh();
        true
    }

    pub(super) fn has_direct_marker(&self) -> bool {
        self.direct.is_some() && self.digits.contains('/')
    }
}

#[derive(Clone, Copy)]
pub(super) struct GridDirectInput<'a> {
    spellings: &'static SpellingTable,
    digits: &'a str,
    locked: &'a [String],
    splits: &'a [usize],
    initial: Option<u8>,
}

impl<'a> GridDirectInput<'a> {
    pub(super) fn new(
        spellings: &'static SpellingTable,
        digits: &'a str,
        locked: &'a [String],
        splits: &'a [usize],
        initial: Option<u8>,
    ) -> Self {
        Self {
            spellings,
            digits,
            locked,
            splits,
            initial,
        }
    }

    fn syllables(self, offset: usize, index: usize) -> impl Iterator<Item = &'static str> + 'a {
        self.digits
            .get(offset..offset + 2)
            .and_then(|pair| self.spellings.by_code.get(pair))
            .into_iter()
            .flatten()
            .filter(move |(syllable, intact)| {
                *intact
                    && self
                        .locked
                        .get(index)
                        .is_none_or(|locked| syllable == locked)
                    && (index != self.locked.len()
                        || self
                            .initial
                            .is_none_or(|letter| syllable.as_bytes().first() == Some(&letter)))
            })
            .map(|(syllable, _)| syllable.as_str())
    }

    fn part(self, direct: &GridDirect, offset: usize, width: usize) -> Option<(&'a str, usize)> {
        let start = offset + 2;
        let code = self.digits.get(start..start + width)?;
        if !code.bytes().all(|key| key.is_ascii_alphabetic()) {
            return None;
        }
        let close = self.closes_at(direct, start + width, width);
        let end = start + width + usize::from(close);
        if self.digits.len() - end == 1 {
            return None;
        }
        if (width > 0 && start < self.locked.len() * 2)
            || self
                .splits
                .iter()
                .any(|&split| offset < split && split < end)
        {
            return None;
        }
        if width == 2
            && !close
            && self.digits.len() != 4
            && !(direct.uppercase && code.as_bytes()[1].is_ascii_uppercase())
        {
            return None;
        }
        Some((code, end))
    }

    fn closes_at(self, direct: &GridDirect, end: usize, width: usize) -> bool {
        width > 0 && direct.slash && self.digits.as_bytes().get(end) == Some(&b'/')
    }

    fn can_accept_slash(self, direct: &GridDirect) -> bool {
        let mut reachable = [false; DIGIT_LIMIT + 1];
        reachable[0] = true;
        // 锁定范围内始终每音节两键。之后只有首个未锁定音节受到首字母限制。
        let locked_end = self.locked.len() * 2;
        for offset in 0..self.digits.len() {
            if !reachable[offset] {
                continue;
            }
            let index = if offset <= locked_end {
                offset / 2
            } else {
                self.locked.len() + 1
            };
            if self.syllables(offset, index).next().is_none() {
                continue;
            }
            let start = offset + 2;
            if (1..=2).contains(&self.digits.len().saturating_sub(start))
                && start >= locked_end
                && self.digits.as_bytes()[start..]
                    .iter()
                    .all(u8::is_ascii_alphabetic)
                && !self
                    .splits
                    .iter()
                    .any(|&split| offset < split && split < self.digits.len())
            {
                return true;
            }
            for width in [1, 2, 0] {
                if let Some((_, end)) = self.part(direct, offset, width) {
                    reachable[end] = true;
                }
            }
        }
        false
    }
}

struct Search<'a, 'db> {
    dictionary: &'a mut RowCacheBatch<'db>,
    direct: &'a GridDirect,
    keyboard: KeyGrid,
    input: GridDirectInput<'a>,
    budget: usize,
    queries: usize,
    sentences: bool,
    sentence_paths: Vec<(String, Vec<&'a str>)>,
    rows: Vec<WordItem>,
}

impl GridDirect {
    pub(super) fn candidates(
        &self,
        dictionary: &mut RowCacheBatch<'_>,
        grid: KeyGrid,
        input: GridDirectInput<'_>,
    ) -> Vec<WordItem> {
        let keyboard = match grid {
            KeyGrid::FourteenKeyShuangpin(_) => KeyGrid::FourteenKey,
            KeyGrid::EighteenKeyShuangpin(_) => KeyGrid::EighteenKey,
            _ => return Vec::new(),
        };
        if input.digits.len() < 3 {
            return Vec::new();
        }
        let sentences = dictionary.grid_sentence_enabled();
        let mut search = Search {
            dictionary,
            direct: self,
            keyboard,
            input,
            budget: 512,
            queries: QUERY_PATH_LIMIT,
            sentences,
            sentence_paths: Vec::new(),
            rows: Vec::new(),
        };
        search.visit(0, &mut String::new(), &mut Vec::new());
        if search.rows.is_empty() {
            search.try_sentences();
        }
        if search.rows.is_empty() {
            return search.rows;
        }
        let covered = SharedString::from(input.digits);
        for row in &mut search.rows {
            if row.canonical_pinyin.is_empty() {
                row.canonical_pinyin = row.pinyin.clone();
            }
            row.pinyin = covered.clone();
        }
        search.rows
    }
}

impl<'a> Search<'a, '_> {
    fn try_sentences(&mut self) {
        // 同一组码常有多条完整读音。先按各音节是否有符合辅码的字排整句切分，
        // 避免把整句预算先用在查得早却一个词边都拼不出的读音上。
        let mut weights = HashMap::new();
        let mut paths: Vec<_> = self
            .sentence_paths
            .iter()
            .map(|(reading, codes)| {
                let syllables: Vec<_> = reading.split('\'').map(str::to_owned).collect();
                let mut hits = 0;
                let mut score = 0i64;
                for (syllable, &code) in syllables.iter().zip(codes) {
                    if let Some(weight) =
                        *weights.entry((syllable.clone(), code)).or_insert_with(|| {
                            self.dictionary
                                .conversion_rows(std::slice::from_ref(syllable), i32::MAX as usize)
                                .iter()
                                .find(|row| {
                                    matches_codes(
                                        &row.value,
                                        &[code],
                                        self.keyboard,
                                        &self.direct.table,
                                    )
                                })
                                .map(|row| row.weight)
                        })
                    {
                        hits += 1;
                        score = score.saturating_add(weight);
                    }
                }
                (Reverse((hits, score)), reading, codes, syllables)
            })
            .collect();
        paths.sort_by_key(|(score, ..)| *score);
        for (_, reading, codes, syllables) in paths.into_iter().take(4) {
            self.rows.extend(self.dictionary.constrained_grid_sentences(
                &syllables,
                reading,
                |start, word| {
                    codes
                        .get(start..start + word.chars().count())
                        .is_some_and(|span| {
                            matches_codes(word, span, self.keyboard, &self.direct.table)
                        })
                },
            ));
        }
    }

    // 每个音节两键，后面可有一个辅助键。四键单字还允许两码，句中第二码只在明确开启大写结束且横滑确定时解释。
    fn visit(&mut self, offset: usize, reading: &mut String, codes: &mut Vec<&'a str>) {
        if self.budget == 0 || self.queries == 0 {
            return;
        }
        self.budget -= 1;
        if offset == self.input.digits.len() {
            if codes.iter().all(|code| code.is_empty()) {
                return;
            }
            self.queries -= 1;
            let rows = self.dictionary.query_filtered_rows(
                reading,
                reading,
                FuzzyPinyinOptions::default(),
                |row, _| {
                    let canonical = if row.canonical_pinyin.is_empty() {
                        &row.pinyin
                    } else {
                        &row.canonical_pinyin
                    };
                    canonical.as_str() == reading.as_str()
                        && matches_codes(&row.word, codes, self.keyboard, &self.direct.table)
                },
            );
            if self.sentences && self.rows.is_empty() && rows.is_empty() && codes.len() >= 2 {
                self.sentence_paths.push((reading.clone(), codes.clone()));
            }
            self.rows.extend(rows);
            return;
        }
        let old = reading.len();
        let index = codes.len();
        for width in [1, 2, 0] {
            let Some((code, end)) = self.input.part(self.direct, offset, width) else {
                continue;
            };
            for syllable in self.input.syllables(offset, index) {
                if self.budget == 0 || self.queries == 0 {
                    return;
                }
                if old != 0 {
                    reading.push('\'');
                }
                reading.push_str(syllable);
                codes.push(code);
                self.visit(end, reading, codes);
                codes.pop();
                reading.truncate(old);
            }
        }
    }
}

fn matches_codes(word: &str, codes: &[&str], keyboard: KeyGrid, table: &SharedKeymap) -> bool {
    let mut chars = word.chars();
    for code in codes {
        let Some(ch) = chars.next() else { return false };
        if code.is_empty() {
            continue;
        }
        let mut encoded = [0; 4];
        let Some(expected) = table.code(ch.encode_utf8(&mut encoded)) else {
            return false;
        };
        if !code.bytes().enumerate().all(|(index, key)| {
            expected
                .as_bytes()
                .get(index)
                .is_some_and(|letter| keyboard.letters(key).as_bytes().contains(letter))
        }) {
            return false;
        }
    }
    chars.next().is_none()
}
