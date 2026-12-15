//! 上屏后的空闲候选；没有预编辑，不参与普通组字的自动提交。

use std::path::PathBuf;

use crate::dictionary::pinyin::PinyinDatabase;
use crate::lattice::offensive::OffensiveWords;
use crate::ordering::{apply_order, prediction_order, CandidateScorer};
use crate::text::is_all_han;
use crate::types::{CandidateSource, SharedString, WordItem};
use crate::user_dictionary::ngram_store::PersonalNgramStore;

const LIMIT: usize = 8;

/// 打开候选池（[`Prediction::set_pool`]）时词库续写多取到几条，模型排过之后仍只给 [`LIMIT`] 条。与 `PinyinDatabase::query_next_words` 每张表的上限相同。
pub(super) const POOL: usize = 32;

#[derive(Clone)]
pub(super) enum Reading {
    None,
    Pinyin(SharedString),
    /// 语言词库使用自己的音节键与未转换的词面。
    Language {
        key: SharedString,
        word: SharedString,
    },
}

pub(super) struct Prediction {
    pub enabled: bool,
    /// 仅联想一次时，选中联想行就结束，下一次普通上屏仍会产生联想。
    pub once: bool,
    allowed: bool,
    /// 宿主挂了候选打分器：词库续写多取到 [`POOL`] 条，等 [`Self::order`] 按模型排过再截到 [`LIMIT`]。
    pool: bool,
    pub rows: Vec<WordItem>,
    seeds: Vec<(String, Reading)>,
    /// `rows` 开头有几行是个人习惯（`PersonalNgramStore::next_words`），其余是词库续写。
    personal: usize,
    /// 候选池里排在 `rows` 之外的词库续写，连同各自的种子；只在打开候选池时有。
    spare: Vec<(WordItem, (String, Reading))>,
    /// 这次上屏的文字，等 [`Self::order`] 拿它接在上文后面打分；排过一次、或者没有可排的就是 `None`，所以每次上屏只打一次分。
    pending: Option<String>,
    path: PathBuf,
    database: Option<PinyinDatabase>,
    /// 联想不给的粗俗词：词库打开时从它的 `sentence_excluded` 表读，没有就是内嵌表，见 `lattice::offensive`。
    offensive: OffensiveWords,
}

impl Prediction {
    pub fn new(enabled: bool, path: PathBuf) -> Self {
        Self {
            enabled,
            allowed: true,
            once: false,
            pool: false,
            rows: Vec::new(),
            seeds: Vec::new(),
            personal: 0,
            spare: Vec::new(),
            pending: None,
            path,
            database: None,
            offensive: OffensiveWords::default(),
        }
    }

    pub fn clear(&mut self) {
        self.rows.clear();
        self.seeds.clear();
        self.personal = 0;
        self.spare.clear();
        self.pending = None;
    }

    pub fn set_allowed(&mut self, allowed: bool) {
        self.allowed = allowed;
        if !allowed {
            self.clear();
        }
    }

    /// 只影响之后的联想；关掉时正在显示的行留着（它们已经是按词频的前 [`LIMIT`] 条），只是不再等模型排序。
    pub fn set_pool(&mut self, enabled: bool) {
        self.pool = enabled;
        if !enabled {
            self.spare.clear();
            self.pending = None;
        }
    }

    pub fn selected(&self, index: usize) -> Option<(WordItem, String, Reading)> {
        let row = self.rows.get(index)?.clone();
        let (word, reading) = self.seeds.get(index)?.clone();
        Some((row, word, reading))
    }

    /// `word` 与 `reading` 是查词库续写用的种子（连续选联想时是上一次的种子接上选中的行），`committed` 是这一次真正上屏的文字，打分时接在上文后面。
    pub fn show(
        &mut self,
        word: &str,
        reading: &Reading,
        committed: &str,
        previous: &str,
        personal: Option<&PersonalNgramStore>,
        word_continuations: impl FnOnce(usize) -> Vec<(String, i64, Reading)>,
    ) {
        self.clear();
        if !self.enabled || !self.allowed || !is_all_han(word) {
            return;
        }
        // 词库在第一次联想时才打开，个人习惯行也要按词库的粗俗词表过滤，所以先打开它。
        if self.database.is_none() {
            let database = PinyinDatabase::open(&self.path);
            self.offensive = database.offensive_words();
            self.database = Some(database);
        }
        if let Some(personal) = personal {
            for (next, count) in personal.next_words(previous, LIMIT) {
                if !is_all_han(&next) {
                    continue;
                }
                self.push(
                    &next,
                    "",
                    count.min(i64::MAX as u64) as i64,
                    next.clone(),
                    Reading::None,
                );
            }
        }
        self.personal = self.rows.len();
        let limit = if self.pool { POOL } else { LIMIT };
        if let (Reading::Pinyin(pinyin), Some(database)) = (reading, &self.database) {
            let rows = database.query_next_words(word, pinyin, limit);
            for row in rows {
                let seed_word = format!("{word}{}", row.value);
                let seed_reading = Reading::Pinyin(format!("{pinyin}'{}", row.key).into());
                self.push(&row.value, &row.key, row.weight, seed_word, seed_reading);
            }
        } else {
            for (suffix, weight, seed_reading) in word_continuations(limit) {
                if is_all_han(&suffix) {
                    self.push(&suffix, "", weight, format!("{word}{suffix}"), seed_reading);
                }
            }
        }
        if self.pool
            && self.personal < LIMIT
            && self.rows.len() - self.personal + self.spare.len() >= 2
        {
            self.pending = Some(committed.to_owned());
        }
    }

    /// 按模型给这次上屏后的词库续写排序（规则见 [`prediction_order`]），个人习惯行原样留在前面；`before` 是这次上屏之前的文字。排过一次就不再排。返回显示的行变了没有。
    pub fn order(&mut self, scorer: &mut dyn CandidateScorer, before: &str) -> bool {
        let Some(committed) = self.pending.take() else {
            return false;
        };
        let mut dictionary: Vec<_> = self
            .rows
            .drain(self.personal..)
            .zip(self.seeds.drain(self.personal..))
            .chain(self.spare.drain(..))
            .collect();
        let shown_before: Vec<_> = dictionary
            .iter()
            .take(LIMIT - self.personal)
            .map(|(row, _)| row.word.clone())
            .collect();
        let texts: Vec<&str> = dictionary
            .iter()
            .map(|(row, _)| row.word.as_str())
            .collect();
        let context = format!("{before}{committed}");
        let order = prediction_order(scorer, &context, &texts);
        if let Some(order) = &order {
            apply_order(&mut dictionary, order);
        }
        dictionary.truncate(LIMIT - self.personal);
        let changed = dictionary
            .iter()
            .map(|(row, _)| row.word.as_str())
            .ne(shown_before.iter().map(|word| word.as_str()));
        for (row, seed) in dictionary {
            self.rows.push(row);
            self.seeds.push(seed);
        }
        changed
    }

    fn push(
        &mut self,
        word: &str,
        pinyin: &str,
        weight: i64,
        seed_word: String,
        seed_reading: Reading,
    ) {
        let full = self.rows.len() == LIMIT;
        // 个人习惯行在前、最多 `LIMIT` 条，所以放不下的只会是词库续写；打开候选池时留给模型排序。
        if (full && !self.pool)
            || self.rows.iter().any(|row| row.word == word)
            || self.spare.iter().any(|(row, _)| row.word == word)
        {
            return;
        }
        // 联想是用户什么都没打时给的词，粗俗词不给，见 `lattice::offensive`。词库联想给的是词的后半截（上屏 巨 联想 乳），所以连同上屏的部分（`seed_word`）一起查。
        if self.offensive.is_offensive(word) || self.offensive.is_offensive(&seed_word) {
            return;
        }
        let mut row = WordItem::new("", word, weight, CandidateSource::Generated, pinyin);
        row.sentence_words.push(word.to_owned());
        if full {
            self.spare.push((row, (seed_word, seed_reading)));
            return;
        }
        self.rows.push(row);
        self.seeds.push((seed_word, seed_reading));
    }
}
