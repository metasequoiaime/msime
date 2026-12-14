//! 14／18 键双拼的逐音节直接辅助码。保留原组码和普通候选，只为带辅码的完整解释补查候选。

use std::cmp::Reverse;
use std::collections::HashMap;

use super::{KeyGrid, NineKeySession, SpellingTable, QUERY_PATH_LIMIT};
use crate::helpcode::SharedKeymap;
use crate::quanpin::dictionary::RowCacheBatch;
use crate::shared_string::SharedString;
use crate::types::{FuzzyPinyinOptions, WordItem};

pub(super) struct GridDirect {
    table: SharedKeymap,
    uppercase: bool,
}

impl NineKeySession {
    pub(crate) fn set_grid_direct(&mut self, table: Option<SharedKeymap>, uppercase: bool) {
        self.direct = table.map(|table| GridDirect { table, uppercase });
    }
}

struct Search<'a, 'db> {
    dictionary: &'a mut RowCacheBatch<'db>,
    direct: &'a GridDirect,
    spellings: &'static SpellingTable,
    keyboard: KeyGrid,
    digits: &'a str,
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
        digits: &str,
    ) -> Vec<WordItem> {
        let keyboard = match grid {
            KeyGrid::FourteenKeyShuangpin(_) => KeyGrid::FourteenKey,
            KeyGrid::EighteenKeyShuangpin(_) => KeyGrid::EighteenKey,
            _ => return Vec::new(),
        };
        if digits.len() < 3 {
            return Vec::new();
        }
        let sentences = dictionary.grid_sentence_enabled();
        let mut search = Search {
            dictionary,
            direct: self,
            spellings: grid.spelling_table(),
            keyboard,
            digits,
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
        let covered = SharedString::from(digits);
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
        if offset == self.digits.len() {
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
        let digits = self.digits;
        let Some(pair) = digits.get(offset..offset + 2) else {
            return;
        };
        let Some(syllables) = self.spellings.by_code.get(pair) else {
            return;
        };
        let start = offset + 2;
        let old = reading.len();
        for width in [1, 2, 0] {
            let Some(code) = digits.get(start..start + width) else {
                continue;
            };
            if digits.len() == start + width + 1 {
                continue;
            }
            if width == 2
                && digits.len() != 4
                && !(self.direct.uppercase && code.as_bytes()[1].is_ascii_uppercase())
            {
                continue;
            }
            for (syllable, intact) in syllables {
                if self.budget == 0 || self.queries == 0 {
                    return;
                }
                if !intact {
                    continue;
                }
                if old != 0 {
                    reading.push('\'');
                }
                reading.push_str(syllable);
                codes.push(code);
                self.visit(start + width, reading, codes);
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
