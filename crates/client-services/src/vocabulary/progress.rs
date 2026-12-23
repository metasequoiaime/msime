//! Per-user review progress on disk.
//!
//! One JSON document beside `typing-statistics.json` in the host-supplied directory, with the same
//! shape of guarantees: an exclusive lock around every read-modify-write, an atomic replace, a
//! size ceiling, and a corrupt document reported rather than silently replaced with defaults.
//!
//! This is the only part of 背单词模式 that is written, and it is deliberately not a preference.
//! The shared preference document is capped at 16 KiB by the iOS bridge, and a user who has
//! studied a few thousand cards is well past that.

use super::schedule::{self, CardState, ReviewGrade};
use super::wordbook::{self, Wordbook};
use serde::{Deserialize, Serialize};
use std::collections::{BTreeMap, HashMap};
use std::path::{Path, PathBuf};

/// The largest progress document that will be read or written.
///
/// A studied card serialises to roughly 120 bytes. Four mebibytes is tens of thousands of cards —
/// past any real study history, and small enough that a damaged file cannot exhaust memory on a
/// phone.
const MAX_DOCUMENT_BYTES: u64 = 4 * 1024 * 1024;
/// How many wordbooks may carry progress at once.
const MAX_WORDBOOKS: usize = 32;
/// How many days of review counts are kept, matching the typing statistics' own window.
const MAX_RETAINED_DAYS: usize = 366;
/// The most reviews one day may record. A day has 86 400 seconds; a card cannot take under one.
const MAX_REVIEWS_PER_DAY: u32 = 86_400;

/// How many cards a day's session offers by default.
///
/// Both numbers come from what a session should feel like rather than from a measurement, so they
/// are named here and overridable by the caller rather than buried in the queue builder.
pub const DEFAULT_NEW_CARDS_PER_DAY: usize = 20;
/// The most cards one session will hand out, new and due together.
pub const DEFAULT_SESSION_LIMIT: usize = 200;

const PROGRESS_FILE: &str = "vocabulary-progress.json";
const LOCK_FILE: &str = "vocabulary-progress.lock";

#[derive(Debug, thiserror::Error)]
pub enum VocabularyProgressError {
    #[error("vocabulary progress storage failed: {0}")]
    Io(#[from] std::io::Error),
    #[error("invalid vocabulary progress document: {0}")]
    Json(#[from] serde_json::Error),
    #[error("invalid vocabulary review day")]
    InvalidDay,
    #[error("vocabulary progress document is invalid")]
    InvalidDocument,
    #[error("vocabulary wordbook identifier is invalid")]
    InvalidWordbook,
    #[error("word is not in the wordbook")]
    UnknownWord,
    #[error("vocabulary review count exhausted")]
    CountExhausted,
}

/// What one day's session did.
#[derive(Clone, Copy, Debug, Default, Deserialize, Eq, PartialEq, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct DailyReviewCounts {
    /// Cards answered, counting a card failed and answered again as two.
    ///
    /// This is 已完成 on the progress row. It counts answers rather than distinct cards because
    /// that is what the user did, and because a failed card genuinely comes round again.
    pub answered: u32,
    /// Cards seen for the very first time.
    pub introduced: u32,
}

/// How the user wants their sessions to run.
///
/// These live in the progress document rather than in [`crate::preferences`], and the reason is a
/// rule the macOS host enforces: its `preference-coverage` ctest requires every public
/// `Preferences` field to be read by the IME host, and force-listing one as not applicable
/// produces a switch that saves, reports success and does nothing. No IME host reads which
/// wordbook is selected — only the review session does — so this is not a preference. Keeping it
/// here also keeps it out of the shared preference document, which the iOS bridge caps at 16 KiB,
/// and out of the six-host `deny_unknown_fields` coordination a new preference key would need.
#[derive(Clone, Debug, Deserialize, Eq, PartialEq, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct VocabularyReviewSettings {
    /// The wordbook the session draws from. Empty until the user picks one.
    #[serde(default)]
    pub wordbook: String,
    /// New cards to introduce per day.
    #[serde(default = "default_new_per_day")]
    pub new_per_day: u32,
    /// The most cards one session hands out, new and due together.
    #[serde(default = "default_session_limit")]
    pub session_limit: u32,
}

fn default_new_per_day() -> u32 {
    DEFAULT_NEW_CARDS_PER_DAY as u32
}

fn default_session_limit() -> u32 {
    DEFAULT_SESSION_LIMIT as u32
}

/// Hand-written so it returns exactly what the serde defaults return. A missing file produces
/// `Default`, and a file missing only these keys produces the serde defaults; the two have to
/// agree or the same profile behaves differently depending on which path it took.
impl Default for VocabularyReviewSettings {
    fn default() -> Self {
        Self {
            wordbook: String::new(),
            new_per_day: default_new_per_day(),
            session_limit: default_session_limit(),
        }
    }
}

impl VocabularyReviewSettings {
    /// The daily allowances, clamped to what a session can actually serve.
    ///
    /// Zero new cards a day is a legitimate choice — it means "only review what I already know" —
    /// so it is not corrected upwards. A zero session limit is not, because it would produce a
    /// queue that is always empty and a page that looks broken.
    fn is_valid(&self) -> bool {
        (self.wordbook.is_empty() || wordbook::id_is_well_formed(&self.wordbook))
            && self.new_per_day as usize <= wordbook::MAX_ENTRIES
            && self.session_limit >= 1
            && self.session_limit as usize <= wordbook::MAX_ENTRIES
    }
}

/// The stored document.
#[derive(Clone, Debug, Default, Deserialize, Eq, PartialEq, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct VocabularyProgress {
    /// Wordbook id → headword → schedule. A word appears only once the user has answered it, so a
    /// fresh profile with five bundled books is still an empty document.
    #[serde(default)]
    pub cards: BTreeMap<String, BTreeMap<String, CardState>>,
    /// Local day → what that day's session did.
    #[serde(default)]
    pub daily: BTreeMap<String, DailyReviewCounts>,
    /// How the user wants their sessions to run.
    #[serde(default)]
    pub settings: VocabularyReviewSettings,
    /// 词书 id → 最近一天答错、还没答对的词，按答错的先后排列。[`build_queue`] 据此把它们排到队尾；旧文件没有这一项。
    #[serde(default, skip_serializing_if = "BTreeMap::is_empty")]
    pub relearning: BTreeMap<String, Vec<String>>,
}

impl VocabularyProgress {
    /// 记下 `word` 刚答过：答错的排到这本书的最后，答对的移出。不是 `today` 答错的旧记录一并清掉。
    fn note_relearning(&mut self, wordbook: &str, word: &str, grade: ReviewGrade, today: &str) {
        let cards = &self.cards;
        self.relearning.retain(|book, words| {
            words.retain(|failed| {
                !(book == wordbook && failed == word)
                    && cards
                        .get(book)
                        .and_then(|cards| cards.get(failed))
                        .is_some_and(|card| card.last_reviewed == today)
            });
            !words.is_empty()
        });
        if grade == ReviewGrade::Unknown {
            self.relearning
                .entry(wordbook.to_owned())
                .or_default()
                .push(word.to_owned());
        }
    }

    /// The schedule for one word, if it has been answered.
    pub fn card(&self, wordbook: &str, word: &str) -> Option<&CardState> {
        self.cards.get(wordbook)?.get(word)
    }

    /// Answers recorded on `day`.
    pub fn answered_on(&self, day: &str) -> u32 {
        self.daily.get(day).map_or(0, |counts| counts.answered)
    }

    /// Whether this document is one this code could have written.
    fn validate(&self) -> Result<(), VocabularyProgressError> {
        if self.cards.len() > MAX_WORDBOOKS
            || self.daily.len() > MAX_RETAINED_DAYS
            || !self.settings.is_valid()
        {
            return Err(VocabularyProgressError::InvalidDocument);
        }
        for (id, words) in &self.cards {
            if !wordbook::id_is_well_formed(id) || words.len() > wordbook::MAX_ENTRIES {
                return Err(VocabularyProgressError::InvalidDocument);
            }
            for (word, state) in words {
                if !wordbook::word_is_valid(word) || !state.is_valid() {
                    return Err(VocabularyProgressError::InvalidDocument);
                }
            }
        }
        for (id, words) in &self.relearning {
            if !wordbook::id_is_well_formed(id)
                || words.len() > wordbook::MAX_ENTRIES
                || !words.iter().all(|word| wordbook::word_is_valid(word))
            {
                return Err(VocabularyProgressError::InvalidDocument);
            }
        }
        for (day, counts) in &self.daily {
            if !crate::calendar::is_valid_day(day)
                || counts.answered > MAX_REVIEWS_PER_DAY
                // A day cannot introduce more cards than it answered: the first answer on a card
                // is what introduces it.
                || counts.introduced > counts.answered
            {
                return Err(VocabularyProgressError::InvalidDocument);
            }
        }
        Ok(())
    }

    /// Drop old counts and keep at most `MAX_RETAINED_DAYS` recorded days, including `today`.
    ///
    /// Card schedules are never pruned. A card the user studied two years ago and has not seen
    /// since is exactly the card the schedule exists to bring back.
    fn prune(&mut self, today: &str) {
        if let Some(boundary) = crate::calendar::shift_day(today, -((MAX_RETAINED_DAYS - 1) as i64))
        {
            self.daily
                .retain(|day, _| day.as_str() >= boundary.as_str());
        }
        // A clock rewind can leave future records in the window. Keep today's answer and the
        // newest other records if their combined count exceeds the document's fixed limit.
        let mut excess = self.daily.len().saturating_sub(MAX_RETAINED_DAYS);
        self.daily.retain(|day, _| {
            if day != today && excess > 0 {
                excess -= 1;
                false
            } else {
                true
            }
        });
    }
}

/// What a session should show next.
#[derive(Clone, Debug, Default, Eq, PartialEq)]
pub struct ReviewQueue {
    /// The words to show: due cards, then new ones, then the cards failed today.
    pub words: Vec<String>,
    /// 已经在等的卡片，不含新卡额度。会话上限把其中一部分挤出 `words` 时，这里仍按全数报告。
    pub due: usize,
    /// New cards this session will introduce.
    pub introducing: usize,
    /// 用户从没见过、今天的会话也不会出的词，即进度行上的「未开始」。排到以后某天的卡已经学过，不算在内。
    pub remaining: usize,
}

/// The queue for `wordbook` on `today`.
///
/// Due cards come first and in due order — the longest-overdue card is the one most at risk of
/// being forgotten, so it is not left behind a batch of new words. New words follow in the book's
/// own order, capped at `new_per_day`, and the whole queue is capped at `session_limit` so a user
/// returning after a month is not handed nine hundred cards.
///
/// 今天刚答错的卡片排在最后，先答错的在前：各宿主只出队首那一张，留在前面的话，点了「不认识」同一张会马上再出一次。
///
/// `None` when `today` is not a day or `wordbook` is not one this code could have stored.
pub fn build_queue(
    progress: &VocabularyProgress,
    book: &Wordbook,
    today: &str,
    new_per_day: usize,
    session_limit: usize,
) -> Option<ReviewQueue> {
    if !crate::calendar::is_valid_day(today) || !wordbook::id_is_well_formed(&book.id) {
        return None;
    }
    let states = progress.cards.get(&book.id);

    let entry_count = book.entries.len();
    let mut due: Vec<(&str, &CardState)> = Vec::with_capacity(entry_count);
    let mut fresh: Vec<&str> = Vec::with_capacity(entry_count);
    for word in book.words() {
        match states.and_then(|words| words.get(word)) {
            Some(state) if state.is_due(today) => due.push((word, state)),
            Some(_) => {}
            None => fresh.push(word),
        }
    }

    let failed_today: HashMap<&str, usize> = progress
        .relearning
        .get(&book.id)
        .into_iter()
        .flatten()
        .enumerate()
        .map(|(index, word)| (word.as_str(), index))
        .collect();
    let failed_order = |word: &str, state: &CardState| {
        (state.last_reviewed == today)
            .then(|| failed_today.get(word).copied())
            .flatten()
    };
    // 今天没答错过的在前（`None` 小于 `Some`），答错的按先后。Longest overdue first, then by word so the order is total and a rebuild is stable.
    due.sort_by(|(left_word, left), (right_word, right)| {
        failed_order(left_word, left)
            .cmp(&failed_order(right_word, right))
            .then_with(|| left.due.cmp(&right.due))
            .then_with(|| left_word.cmp(right_word))
    });

    let introduced_today = progress
        .daily
        .get(today)
        .map_or(0, |counts| counts.introduced) as usize;
    let allowance = new_per_day.saturating_sub(introduced_today);

    let due_count = due.len();
    let due_take = due_count.min(session_limit);
    let room = session_limit - due_take;
    let introducing = fresh.len().min(allowance).min(room);
    let mut words = Vec::with_capacity(due_take + introducing);
    let waiting = due
        .iter()
        .take(due_take)
        .take_while(|(word, state)| failed_order(word, state).is_none())
        .count();
    words.extend(due[..waiting].iter().map(|(word, _)| (*word).to_owned()));
    words.extend(
        fresh
            .iter()
            .take(introducing)
            .map(|word| (*word).to_owned()),
    );
    words.extend(
        due[waiting..due_take]
            .iter()
            .map(|(word, _)| (*word).to_owned()),
    );

    Some(ReviewQueue {
        words,
        due: due_count,
        introducing,
        remaining: fresh.len() - introducing,
    })
}

/// The review progress file in a host-supplied directory.
#[derive(Clone, Debug)]
pub struct VocabularyProgressStore {
    directory: PathBuf,
}

struct ProgressLock {
    directory: crate::file_lock::PrivateDirectory,
    _lock: crate::file_lock::ScopedFileLock,
}

impl VocabularyProgressStore {
    pub fn new(directory: impl Into<PathBuf>) -> Self {
        Self {
            directory: directory.into(),
        }
    }

    /// Where the progress file lives, for hosts that offer to reveal it in a file manager.
    pub fn directory(&self) -> &Path {
        &self.directory
    }

    fn lock(&self) -> Result<ProgressLock, VocabularyProgressError> {
        if let Some(parent) = self.directory.parent() {
            crate::storage::reject_symlink(parent)?;
        }
        if !crate::storage::create_directory_and_check(&self.directory)? {
            return Err(VocabularyProgressError::Io(std::io::Error::new(
                std::io::ErrorKind::InvalidInput,
                "vocabulary progress directory is not a real directory",
            )));
        }
        let directory = crate::file_lock::open_private_directory(&self.directory)?;
        let lock = crate::file_lock::open_private_lock_file_at(
            &directory,
            std::ffi::OsStr::new(LOCK_FILE),
        )?;
        let lock = crate::file_lock::ScopedFileLock::exclusive(lock)?;
        Ok(ProgressLock {
            directory,
            _lock: lock,
        })
    }

    fn read_locked(
        &self,
        lock: &ProgressLock,
    ) -> Result<VocabularyProgress, VocabularyProgressError> {
        let file = match crate::file_lock::open_private_file_at(
            &lock.directory,
            std::ffi::OsStr::new(PROGRESS_FILE),
        ) {
            Ok(file) => file,
            // A missing file is a fresh profile. A damaged one is not, and is never overwritten
            // below — the two cases are deliberately different.
            Err(error) if error.kind() == std::io::ErrorKind::NotFound => {
                return Ok(VocabularyProgress::default());
            }
            Err(_) => return Err(VocabularyProgressError::InvalidDocument),
        };
        let bytes = crate::bounded_io::read_bounded_file(file, MAX_DOCUMENT_BYTES, || {
            VocabularyProgressError::InvalidDocument
        })?;
        let value: VocabularyProgress = serde_json::from_slice(&bytes)?;
        value.validate()?;
        Ok(value)
    }

    fn write_locked(
        &self,
        lock: &ProgressLock,
        value: &VocabularyProgress,
    ) -> Result<(), VocabularyProgressError> {
        value.validate()?;
        let bytes = serde_json::to_vec(value)?;
        if bytes.len() > MAX_DOCUMENT_BYTES as usize {
            return Err(VocabularyProgressError::InvalidDocument);
        }
        crate::file_lock::write_private_file_at(
            &lock.directory,
            std::ffi::OsStr::new(PROGRESS_FILE),
            &bytes,
        )?;
        Ok(())
    }

    pub fn load(&self) -> Result<VocabularyProgress, VocabularyProgressError> {
        let lock = self.lock()?;
        self.read_locked(&lock)
    }

    /// 只读：进度文件还不存在时返回 `Ok(None)`，不建目录、不建锁文件。
    ///
    /// 给菜单、托盘这类每次打开都来问一次的地方用。没开过背单词的用户不该因为点开了输入法菜单就多出一个目录；文件存在时照 [`Self::load`] 在锁内读，和写入方互斥，损坏的文档同样报错。检查和加锁之间文件才出现时，这一次报「没有进度」，下一次再问就对了。
    pub fn load_existing(&self) -> Result<Option<VocabularyProgress>, VocabularyProgressError> {
        match std::fs::symlink_metadata(self.directory.join(PROGRESS_FILE)) {
            Ok(_) => self.load().map(Some),
            Err(error) if error.kind() == std::io::ErrorKind::NotFound => Ok(None),
            Err(error) => Err(error.into()),
        }
    }

    /// Record that the user answered `word` from `book` with `grade` on `today`.
    ///
    /// Returns the card's new schedule. The word must be in the book: a card keyed on a word the
    /// book does not have could never come up again, so storing one would silently lose the
    /// answer.
    pub fn answer(
        &self,
        book: &Wordbook,
        word: &str,
        grade: ReviewGrade,
        today: &str,
    ) -> Result<CardState, VocabularyProgressError> {
        if !crate::calendar::is_valid_day(today) {
            return Err(VocabularyProgressError::InvalidDay);
        }
        if !wordbook::id_is_well_formed(&book.id) {
            return Err(VocabularyProgressError::InvalidWordbook);
        }
        if book.entry(word).is_none() {
            return Err(VocabularyProgressError::UnknownWord);
        }

        let lock = self.lock()?;
        let mut document = self.read_locked(&lock)?;
        let words = document.cards.entry(book.id.clone()).or_default();
        if words.len() >= wordbook::MAX_ENTRIES && !words.contains_key(word) {
            return Err(VocabularyProgressError::InvalidDocument);
        }
        let existing = words
            .get(word)
            .cloned()
            .unwrap_or_else(|| CardState::new(today));
        let first_answer = existing.is_new();
        let next = schedule::schedule(&existing, grade, today)
            .ok_or(VocabularyProgressError::InvalidDay)?;
        words.insert(word.to_owned(), next.clone());

        document.note_relearning(&book.id, word, grade, today);

        if document.cards.len() > MAX_WORDBOOKS {
            return Err(VocabularyProgressError::InvalidDocument);
        }

        let counts = document.daily.entry(today.to_owned()).or_default();
        counts.answered = counts
            .answered
            .checked_add(1)
            .ok_or(VocabularyProgressError::CountExhausted)?;
        if first_answer {
            counts.introduced = counts
                .introduced
                .checked_add(1)
                .ok_or(VocabularyProgressError::CountExhausted)?;
        }
        if counts.answered > MAX_REVIEWS_PER_DAY {
            return Err(VocabularyProgressError::CountExhausted);
        }

        document.prune(today);

        self.write_locked(&lock, &document)?;
        Ok(next)
    }

    /// Replace the session settings, leaving cards and day counts alone.
    ///
    /// Returns the whole document, not nothing, so the page has the new state without a second
    /// read — the same contract the typing-statistics mutators follow, and what lets a caller keep
    /// one in-flight request rather than hand-rolling a refetch after every change.
    pub fn set_settings(
        &self,
        settings: VocabularyReviewSettings,
    ) -> Result<VocabularyProgress, VocabularyProgressError> {
        if !settings.is_valid() {
            return Err(VocabularyProgressError::InvalidDocument);
        }
        let lock = self.lock()?;
        let mut document = self.read_locked(&lock)?;
        document.settings = settings;
        self.write_locked(&lock, &document)?;
        Ok(document)
    }

    /// 只切换词书；在同一把锁内保留最新限额、卡片和每日计数。
    pub fn select_wordbook(
        &self,
        wordbook: &str,
    ) -> Result<VocabularyProgress, VocabularyProgressError> {
        if !wordbook::id_is_well_formed(wordbook) {
            return Err(VocabularyProgressError::InvalidWordbook);
        }
        let lock = self.lock()?;
        let mut document = self.read_locked(&lock)?;
        document.settings.wordbook = wordbook.to_owned();
        self.write_locked(&lock, &document)?;
        Ok(document)
    }

    /// Forget every card in one wordbook, leaving the day counts alone.
    ///
    /// The counts record what the user did, which resetting a book does not undo.
    pub fn reset_wordbook(
        &self,
        wordbook: &str,
    ) -> Result<VocabularyProgress, VocabularyProgressError> {
        if !wordbook::id_is_well_formed(wordbook) {
            return Err(VocabularyProgressError::InvalidWordbook);
        }
        let lock = self.lock()?;
        let mut document = self.read_locked(&lock)?;
        document.cards.remove(wordbook);
        document.relearning.remove(wordbook);
        self.write_locked(&lock, &document)?;
        Ok(document)
    }

    /// Forget a removed book's schedule and clear its selection if it is still selected. Read
    /// the current settings under the same lock as the replacement so a newer selection from
    /// another host is neither cleared nor overwritten by a stale snapshot.
    pub fn remove_wordbook_progress(
        &self,
        wordbook: &str,
    ) -> Result<VocabularyProgress, VocabularyProgressError> {
        if !wordbook::id_is_well_formed(wordbook) {
            return Err(VocabularyProgressError::InvalidWordbook);
        }
        let lock = self.lock()?;
        let mut document = self.read_locked(&lock)?;
        document.cards.remove(wordbook);
        document.relearning.remove(wordbook);
        if document.settings.wordbook == wordbook {
            document.settings.wordbook.clear();
        }
        self.write_locked(&lock, &document)?;
        Ok(document)
    }

    /// Clear review history while preserving the latest settings. The read and replacement share
    /// one lock, so another host cannot update settings between them, and a crash cannot leave an
    /// intermediate document with default settings.
    pub fn clear_review_progress(&self) -> Result<VocabularyProgress, VocabularyProgressError> {
        let lock = self.lock()?;
        let settings = self.read_locked(&lock)?.settings;
        let document = VocabularyProgress {
            settings,
            ..VocabularyProgress::default()
        };
        self.write_locked(&lock, &document)?;
        Ok(document)
    }

    /// Forget everything.
    pub fn reset(&self) -> Result<VocabularyProgress, VocabularyProgressError> {
        let lock = self.lock()?;
        let document = VocabularyProgress::default();
        self.write_locked(&lock, &document)?;
        Ok(document)
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[cfg(unix)]
    #[test]
    fn finished_scope_releases_inherited_lock() {
        let root = tempfile::tempdir().unwrap();
        let store = VocabularyProgressStore::new(root.path());
        let held = store.lock().unwrap();
        let inherited = crate::file_lock::testing::duplicate(&held._lock);
        crate::file_lock::testing::assert_finished_scope_releases_lock(
            held,
            inherited,
            &root.path().join(LOCK_FILE),
        );
    }

    use crate::vocabulary::wordbook::WordbookEntry;
    use std::fs;

    const TODAY: &str = "2026-09-23";

    fn book_of(words: &[&str]) -> Wordbook {
        Wordbook {
            id: "cet-4".to_owned(),
            name: "CET-4".to_owned(),
            entries: words
                .iter()
                .map(|word| WordbookEntry {
                    word: (*word).to_owned(),
                    phonetic: String::new(),
                    meaning: "adj. 合成释义".to_owned(),
                })
                .collect(),
        }
    }

    fn store() -> (tempfile::TempDir, VocabularyProgressStore) {
        let directory = tempfile::tempdir().unwrap();
        let store = VocabularyProgressStore::new(directory.path());
        (directory, store)
    }

    #[test]
    fn a_missing_file_is_a_fresh_profile() {
        let (_directory, store) = store();
        assert_eq!(store.load().unwrap(), VocabularyProgress::default());
    }

    #[cfg(unix)]
    #[test]
    fn progress_writes_stay_bound_to_the_locked_directory_after_replacement() {
        let root = tempfile::tempdir().unwrap();
        let directory = root.path().join("progress");
        fs::create_dir(&directory).unwrap();
        let store = VocabularyProgressStore::new(&directory);
        let lock = store.lock().unwrap();

        let moved = root.path().join("progress-moved");
        fs::rename(&directory, &moved).unwrap();
        fs::create_dir(&directory).unwrap();

        store
            .write_locked(&lock, &VocabularyProgress::default())
            .unwrap();

        assert!(moved.join("vocabulary-progress.json").exists());
        assert!(!directory.join("vocabulary-progress.json").exists());
        fs::remove_dir_all(moved).unwrap();
    }

    #[test]
    fn an_answer_round_trips_and_counts_the_day() {
        let (_directory, store) = store();
        let book = book_of(&["ubiquitous", "ephemeral"]);

        let card = store
            .answer(&book, "ubiquitous", ReviewGrade::Known, TODAY)
            .unwrap();
        assert_eq!(card.interval_days, 1);
        assert_eq!(card.due, "2026-09-24");

        let document = store.load().unwrap();
        assert_eq!(document.card("cet-4", "ubiquitous"), Some(&card));
        assert_eq!(document.answered_on(TODAY), 1);
        assert_eq!(document.daily[TODAY].introduced, 1);

        // A second answer on the same card is a second answer, not a second introduction.
        store
            .answer(&book, "ubiquitous", ReviewGrade::Unknown, TODAY)
            .unwrap();
        let document = store.load().unwrap();
        assert_eq!(document.answered_on(TODAY), 2);
        assert_eq!(document.daily[TODAY].introduced, 1);
    }

    #[test]
    fn a_word_outside_the_book_is_refused_rather_than_stored() {
        let (_directory, store) = store();
        let book = book_of(&["ubiquitous"]);
        assert!(matches!(
            store.answer(&book, "absent", ReviewGrade::Known, TODAY),
            Err(VocabularyProgressError::UnknownWord)
        ));
        assert_eq!(store.load().unwrap(), VocabularyProgress::default());
    }

    #[test]
    fn an_unparseable_day_is_refused_before_anything_is_written() {
        let (_directory, store) = store();
        let book = book_of(&["ubiquitous"]);
        assert!(matches!(
            store.answer(&book, "ubiquitous", ReviewGrade::Known, "2026-13-01"),
            Err(VocabularyProgressError::InvalidDay)
        ));
        assert_eq!(store.load().unwrap(), VocabularyProgress::default());
    }

    #[test]
    fn a_damaged_document_is_reported_and_left_on_disk() {
        let (directory, store) = store();
        let path = directory.path().join("vocabulary-progress.json");
        fs::write(&path, br#"{"cards":{"cet-4":{"x":{"dueDate":1}}}}"#).unwrap();

        assert!(store.load().is_err());
        assert_eq!(
            fs::read(&path).unwrap(),
            br#"{"cards":{"cet-4":{"x":{"dueDate":1}}}}"#,
            "a damaged document is never replaced with defaults"
        );
    }

    #[test]
    fn an_oversized_document_is_rejected_before_loading() {
        let (directory, store) = store();
        std::fs::File::create(directory.path().join("vocabulary-progress.json"))
            .unwrap()
            .set_len(MAX_DOCUMENT_BYTES + 1)
            .unwrap();
        assert!(matches!(
            store.load(),
            Err(VocabularyProgressError::InvalidDocument)
        ));
    }

    #[test]
    fn writing_an_oversized_document_does_not_make_progress_unreadable() {
        let (_directory, store) = store();
        let state = CardState {
            interval_days: 1,
            reviews: 1,
            last_reviewed: TODAY.to_owned(),
            ..CardState::new(TODAY)
        };
        let words = (0..wordbook::MAX_ENTRIES)
            .map(|index| (format!("word{index:05}"), state.clone()))
            .collect::<BTreeMap<_, _>>();
        let document = VocabularyProgress {
            cards: BTreeMap::from([
                ("book-one".to_owned(), words.clone()),
                ("book-two".to_owned(), words),
            ]),
            ..VocabularyProgress::default()
        };
        assert!(serde_json::to_vec(&document).unwrap().len() as u64 > MAX_DOCUMENT_BYTES);

        let lock = store.lock().unwrap();
        assert!(matches!(
            store.write_locked(&lock, &document),
            Err(VocabularyProgressError::InvalidDocument)
        ));
        drop(lock);
        assert_eq!(store.load().unwrap(), VocabularyProgress::default());
    }

    #[test]
    fn a_document_with_an_out_of_range_card_is_rejected() {
        let (directory, store) = store();
        let path = directory.path().join("vocabulary-progress.json");
        let document = VocabularyProgress {
            cards: BTreeMap::from([(
                "cet-4".to_owned(),
                BTreeMap::from([(
                    "ubiquitous".to_owned(),
                    CardState {
                        ease_permille: 100,
                        ..CardState::new(TODAY)
                    },
                )]),
            )]),
            daily: BTreeMap::new(),
            settings: VocabularyReviewSettings::default(),
            relearning: BTreeMap::new(),
        };
        fs::write(&path, serde_json::to_vec(&document).unwrap()).unwrap();
        assert!(matches!(
            store.load(),
            Err(VocabularyProgressError::InvalidDocument)
        ));
    }

    #[test]
    fn day_counts_are_pruned_but_card_schedules_are_kept() {
        let (_directory, store) = store();
        let book = book_of(&["ubiquitous"]);
        store
            .answer(&book, "ubiquitous", ReviewGrade::Known, "2024-01-01")
            .unwrap();
        assert_eq!(store.load().unwrap().answered_on("2024-01-01"), 1);

        store
            .answer(&book, "ubiquitous", ReviewGrade::Known, TODAY)
            .unwrap();
        let document = store.load().unwrap();
        assert_eq!(
            document.answered_on("2024-01-01"),
            0,
            "a day past the retention window is dropped"
        );
        assert!(
            document.card("cet-4", "ubiquitous").is_some(),
            "a card studied long ago is exactly the card the schedule exists to bring back"
        );
    }

    #[test]
    fn a_new_answer_after_366_recorded_days_remains_writable() {
        let (_directory, store) = store();
        let start = "2025-01-01";
        let mut document = VocabularyProgress::default();
        for offset in 0..MAX_RETAINED_DAYS {
            let day = crate::calendar::shift_day(start, offset as i64).unwrap();
            document.daily.insert(
                day,
                DailyReviewCounts {
                    answered: 1,
                    introduced: 0,
                },
            );
        }
        fs::write(
            store.directory().join(PROGRESS_FILE),
            serde_json::to_vec(&document).unwrap(),
        )
        .unwrap();

        let next_day = crate::calendar::shift_day(start, MAX_RETAINED_DAYS as i64).unwrap();
        store
            .answer(
                &book_of(&["synthetic"]),
                "synthetic",
                ReviewGrade::Unknown,
                &next_day,
            )
            .unwrap();
        let saved = store.load().unwrap();
        assert_eq!(saved.daily.len(), MAX_RETAINED_DAYS);
        assert_eq!(saved.answered_on(start), 0);
        assert_eq!(saved.answered_on(&next_day), 1);
    }

    #[test]
    fn a_clock_rewind_keeps_new_answers_writable_with_a_future_day() {
        let (_directory, store) = store();
        let boundary =
            crate::calendar::shift_day(TODAY, -((MAX_RETAINED_DAYS - 1) as i64)).unwrap();
        let tomorrow = crate::calendar::shift_day(TODAY, 1).unwrap();
        let mut document = VocabularyProgress::default();
        for offset in 0..MAX_RETAINED_DAYS - 1 {
            let day = crate::calendar::shift_day(&boundary, offset as i64).unwrap();
            document.daily.insert(
                day,
                DailyReviewCounts {
                    answered: 1,
                    introduced: 0,
                },
            );
        }
        document.daily.insert(
            tomorrow.clone(),
            DailyReviewCounts {
                answered: 1,
                introduced: 0,
            },
        );
        fs::write(
            store.directory().join(PROGRESS_FILE),
            serde_json::to_vec(&document).unwrap(),
        )
        .unwrap();

        store
            .answer(
                &book_of(&["synthetic"]),
                "synthetic",
                ReviewGrade::Unknown,
                TODAY,
            )
            .unwrap();
        let saved = store.load().unwrap();
        assert_eq!(saved.daily.len(), MAX_RETAINED_DAYS);
        assert_eq!(saved.answered_on(TODAY), 1);
        assert_eq!(saved.answered_on(&tomorrow), 1);
        assert_eq!(saved.answered_on(&boundary), 0);
    }

    #[test]
    fn retention_keeps_the_exact_boundary_day() {
        let (_directory, store) = store();
        let book = book_of(&["ubiquitous", "ephemeral"]);
        let boundary =
            crate::calendar::shift_day(TODAY, -((MAX_RETAINED_DAYS - 1) as i64)).unwrap();

        store
            .answer(&book, "ubiquitous", ReviewGrade::Known, &boundary)
            .unwrap();
        store
            .answer(&book, "ephemeral", ReviewGrade::Known, TODAY)
            .unwrap();

        assert_eq!(store.load().unwrap().answered_on(&boundary), 1);
    }

    #[test]
    fn resetting_one_book_leaves_the_other_and_the_day_counts_alone() {
        let (_directory, store) = store();
        let cet = book_of(&["ubiquitous"]);
        let mut kaoyan = book_of(&["ephemeral"]);
        kaoyan.id = "kaoyan".to_owned();

        store
            .answer(&cet, "ubiquitous", ReviewGrade::Known, TODAY)
            .unwrap();
        store
            .answer(&kaoyan, "ephemeral", ReviewGrade::Known, TODAY)
            .unwrap();

        store.reset_wordbook("cet-4").unwrap();
        let document = store.load().unwrap();
        assert!(document.card("cet-4", "ubiquitous").is_none());
        assert!(document.card("kaoyan", "ephemeral").is_some());
        assert_eq!(
            document.answered_on(TODAY),
            2,
            "the counts record what the user did, which a reset does not undo"
        );

        store.reset().unwrap();
        assert_eq!(store.load().unwrap(), VocabularyProgress::default());
    }

    #[test]
    fn clearing_review_progress_keeps_the_latest_settings() {
        let (_directory, store) = store();
        let book = book_of(&["ubiquitous"]);
        store
            .answer(&book, "ubiquitous", ReviewGrade::Known, TODAY)
            .unwrap();
        store
            .set_settings(VocabularyReviewSettings {
                wordbook: book.id.clone(),
                new_per_day: 12,
                session_limit: 80,
            })
            .unwrap();
        let stale = store.load().unwrap();
        store
            .set_settings(VocabularyReviewSettings {
                wordbook: "kaoyan".to_owned(),
                new_per_day: 7,
                session_limit: 40,
            })
            .unwrap();

        let reset = store.clear_review_progress().unwrap();
        assert_eq!(reset.settings.new_per_day, 7);
        assert_eq!(reset.settings.session_limit, 40);
        assert_ne!(reset.settings.wordbook, stale.settings.wordbook);
        assert_eq!(reset.settings.wordbook, "kaoyan");
        assert!(reset.cards.is_empty());
        assert!(reset.daily.is_empty());
        assert_eq!(store.load().unwrap(), reset);
    }

    #[test]
    fn removing_a_book_preserves_a_newer_selection_and_the_day_counts() {
        let (_directory, store) = store();
        let book = book_of(&["ubiquitous"]);
        store
            .answer(&book, "ubiquitous", ReviewGrade::Known, TODAY)
            .unwrap();
        store
            .set_settings(VocabularyReviewSettings {
                wordbook: book.id.clone(),
                ..VocabularyReviewSettings::default()
            })
            .unwrap();
        let stale = store.load().unwrap();
        store
            .set_settings(VocabularyReviewSettings {
                wordbook: "kaoyan".to_owned(),
                new_per_day: 8,
                session_limit: 50,
            })
            .unwrap();

        let removed = store.remove_wordbook_progress(&book.id).unwrap();
        assert_ne!(removed.settings.wordbook, stale.settings.wordbook);
        assert_eq!(removed.settings.wordbook, "kaoyan");
        assert_eq!(removed.settings.new_per_day, 8);
        assert_eq!(removed.settings.session_limit, 50);
        assert!(removed.card(&book.id, "ubiquitous").is_none());
        assert_eq!(removed.answered_on(TODAY), 1);
        assert_eq!(store.load().unwrap(), removed);
    }

    #[test]
    fn a_fresh_book_offers_only_the_new_card_allowance() {
        let words: Vec<String> = (0..50).map(|index| format!("word{index:02}")).collect();
        let book = book_of(&words.iter().map(String::as_str).collect::<Vec<_>>());
        let progress = VocabularyProgress::default();

        let queue = build_queue(&progress, &book, TODAY, 20, DEFAULT_SESSION_LIMIT).unwrap();
        assert_eq!(queue.due, 0);
        assert_eq!(queue.introducing, 20);
        assert_eq!(queue.words.len(), 20);
        assert_eq!(queue.remaining, 30);
        assert_eq!(
            queue.words[0], "word00",
            "new words follow the book's own order"
        );
    }

    #[test]
    fn due_cards_come_first_and_longest_overdue_leads() {
        let book = book_of(&["alpha", "beta", "gamma"]);
        let progress = VocabularyProgress {
            cards: BTreeMap::from([(
                "cet-4".to_owned(),
                BTreeMap::from([
                    (
                        "beta".to_owned(),
                        CardState {
                            due: "2026-09-01".to_owned(),
                            reviews: 1,
                            ..CardState::new(TODAY)
                        },
                    ),
                    (
                        "gamma".to_owned(),
                        CardState {
                            due: "2026-08-01".to_owned(),
                            reviews: 1,
                            ..CardState::new(TODAY)
                        },
                    ),
                ]),
            )]),
            daily: BTreeMap::new(),
            settings: VocabularyReviewSettings::default(),
            relearning: BTreeMap::new(),
        };

        let queue = build_queue(&progress, &book, TODAY, 20, DEFAULT_SESSION_LIMIT).unwrap();
        assert_eq!(queue.due, 2);
        assert_eq!(queue.introducing, 1);
        assert_eq!(
            queue.words,
            vec!["gamma", "beta", "alpha"],
            "the longest-overdue card is the one most at risk, so it is not queued behind new words"
        );
    }

    #[test]
    fn cards_not_yet_due_stay_out_of_the_queue() {
        let book = book_of(&["alpha", "beta"]);
        let progress = VocabularyProgress {
            cards: BTreeMap::from([(
                "cet-4".to_owned(),
                BTreeMap::from([(
                    "alpha".to_owned(),
                    CardState {
                        due: "2026-12-31".to_owned(),
                        reviews: 3,
                        ..CardState::new(TODAY)
                    },
                )]),
            )]),
            daily: BTreeMap::new(),
            settings: VocabularyReviewSettings::default(),
            relearning: BTreeMap::new(),
        };
        let queue = build_queue(&progress, &book, TODAY, 20, DEFAULT_SESSION_LIMIT).unwrap();
        assert_eq!(queue.due, 0);
        assert_eq!(queue.words, vec!["beta"]);
        assert_eq!(
            queue.remaining, 0,
            "a card waiting for a later day has been started, so it is not 未开始"
        );
    }

    #[test]
    fn answering_cards_does_not_grow_the_words_not_started() {
        // 今天新出了两张：一张答「认识」排到以后，一张答「不认识」今天还要再出。当天额度还能再出一个新词，之后只剩一个从没出过。
        let book = book_of(&["alpha", "beta", "gamma", "delta"]);
        let progress = VocabularyProgress {
            cards: BTreeMap::from([(
                "cet-4".to_owned(),
                BTreeMap::from([
                    (
                        "alpha".to_owned(),
                        CardState {
                            due: "2026-12-31".to_owned(),
                            reviews: 1,
                            ..CardState::new(TODAY)
                        },
                    ),
                    ("beta".to_owned(), CardState::new(TODAY)),
                ]),
            )]),
            daily: BTreeMap::from([(
                TODAY.to_owned(),
                DailyReviewCounts {
                    answered: 2,
                    introduced: 2,
                },
            )]),
            settings: VocabularyReviewSettings::default(),
            relearning: BTreeMap::new(),
        };

        let queue = build_queue(&progress, &book, TODAY, 3, DEFAULT_SESSION_LIMIT).unwrap();
        assert_eq!(queue.due, 1);
        assert_eq!(queue.introducing, 1);
        assert_eq!(queue.words, vec!["beta", "gamma"]);
        assert_eq!(queue.remaining, 1, "only delta has never been shown");
    }

    #[test]
    fn the_new_card_allowance_is_spent_by_what_the_day_already_introduced() {
        let words: Vec<String> = (0..50).map(|index| format!("word{index:02}")).collect();
        let book = book_of(&words.iter().map(String::as_str).collect::<Vec<_>>());
        let progress = VocabularyProgress {
            cards: BTreeMap::new(),
            daily: BTreeMap::from([(
                TODAY.to_owned(),
                DailyReviewCounts {
                    answered: 18,
                    introduced: 18,
                },
            )]),
            settings: VocabularyReviewSettings::default(),
            relearning: BTreeMap::new(),
        };
        let queue = build_queue(&progress, &book, TODAY, 20, DEFAULT_SESSION_LIMIT).unwrap();
        assert_eq!(queue.introducing, 2);
    }

    #[test]
    fn the_session_limit_caps_a_backlog_instead_of_handing_over_everything() {
        let words: Vec<String> = (0..500).map(|index| format!("word{index:03}")).collect();
        let book = book_of(&words.iter().map(String::as_str).collect::<Vec<_>>());
        let cards = words
            .iter()
            .map(|word| {
                (
                    word.clone(),
                    CardState {
                        due: "2026-01-01".to_owned(),
                        reviews: 1,
                        ..CardState::new(TODAY)
                    },
                )
            })
            .collect();
        let progress = VocabularyProgress {
            cards: BTreeMap::from([("cet-4".to_owned(), cards)]),
            daily: BTreeMap::new(),
            settings: VocabularyReviewSettings::default(),
            relearning: BTreeMap::new(),
        };

        let queue = build_queue(&progress, &book, TODAY, 20, DEFAULT_SESSION_LIMIT).unwrap();
        assert_eq!(queue.due, 500, "the backlog is reported in full");
        assert_eq!(
            queue.words.len(),
            DEFAULT_SESSION_LIMIT,
            "but a month away must not hand over nine hundred cards"
        );
        assert_eq!(
            queue.introducing, 0,
            "a backlog leaves no room for new words"
        );
    }

    #[test]
    fn a_fresh_profile_gets_the_same_settings_whether_the_keys_were_missing_or_the_file_was() {
        let (directory, store) = store();
        assert_eq!(
            store.load().unwrap().settings,
            VocabularyReviewSettings::default(),
            "a missing file is the Default impl"
        );

        // A document written before these keys existed must read as the same thing, or the same
        // profile behaves differently depending on which path it took.
        fs::write(directory.path().join("vocabulary-progress.json"), b"{}").unwrap();
        assert_eq!(
            store.load().unwrap().settings,
            VocabularyReviewSettings::default(),
            "the serde defaults have to agree with the Default impl"
        );
    }

    #[test]
    fn settings_round_trip_and_leave_the_cards_and_counts_alone() {
        let (_directory, store) = store();
        let book = book_of(&["ubiquitous"]);
        store
            .answer(&book, "ubiquitous", ReviewGrade::Known, TODAY)
            .unwrap();

        let document = store
            .set_settings(VocabularyReviewSettings {
                wordbook: "kaoyan".to_owned(),
                new_per_day: 40,
                session_limit: 100,
            })
            .unwrap();
        assert_eq!(document.settings.wordbook, "kaoyan");
        assert_eq!(document.settings.new_per_day, 40);

        let reloaded = store.load().unwrap();
        assert_eq!(reloaded.settings, document.settings);
        assert!(reloaded.card("cet-4", "ubiquitous").is_some());
        assert_eq!(reloaded.answered_on(TODAY), 1);
    }

    #[test]
    fn selecting_a_book_preserves_the_latest_limits_and_review_history() {
        let (directory, store) = store();
        let book = book_of(&["alpha"]);
        store
            .answer(&book, "alpha", ReviewGrade::Known, TODAY)
            .unwrap();
        let other_window = VocabularyProgressStore::new(directory.path());
        other_window
            .set_settings(VocabularyReviewSettings {
                wordbook: book.id,
                new_per_day: 7,
                session_limit: 11,
            })
            .unwrap();
        let before = other_window.load().unwrap();

        let selected = store.select_wordbook("user-synthetic").unwrap();
        assert_eq!(selected.settings.wordbook, "user-synthetic");
        assert_eq!(selected.settings.new_per_day, 7);
        assert_eq!(selected.settings.session_limit, 11);
        assert_eq!(selected.cards, before.cards);
        assert_eq!(selected.daily, before.daily);
        assert_eq!(other_window.load().unwrap(), selected);
    }

    #[test]
    fn selecting_an_invalid_book_never_replaces_progress() {
        let (directory, store) = store();
        store
            .set_settings(VocabularyReviewSettings::default())
            .unwrap();
        let path = directory.path().join(PROGRESS_FILE);
        let before = fs::read(&path).unwrap();
        for id in ["", "../user-other", "user/other", "CET 4"] {
            assert!(matches!(
                store.select_wordbook(id),
                Err(VocabularyProgressError::InvalidWordbook)
            ));
            assert_eq!(fs::read(&path).unwrap(), before);
        }
        fs::write(&path, b"synthetic corrupt progress").unwrap();
        assert!(store.select_wordbook("user-synthetic").is_err());
        assert_eq!(fs::read(&path).unwrap(), b"synthetic corrupt progress");
    }

    #[test]
    fn settings_outside_the_stored_range_are_refused() {
        let (_directory, store) = store();
        let valid = VocabularyReviewSettings::default();

        // Zero new cards a day means "only review what I already know", which is a real choice.
        assert!(store
            .set_settings(VocabularyReviewSettings {
                new_per_day: 0,
                ..valid.clone()
            })
            .is_ok());

        // A zero session limit would leave the queue permanently empty and the page looking broken.
        assert!(store
            .set_settings(VocabularyReviewSettings {
                session_limit: 0,
                ..valid.clone()
            })
            .is_err());
        assert!(store
            .set_settings(VocabularyReviewSettings {
                wordbook: "CET 4".to_owned(),
                ..valid
            })
            .is_err());
    }

    #[test]
    fn a_queue_is_refused_for_a_day_or_a_book_it_cannot_key() {
        let book = book_of(&["alpha"]);
        let progress = VocabularyProgress::default();
        assert!(build_queue(&progress, &book, "not-a-day", 20, 200).is_none());

        let mut bad = book;
        bad.id = "CET 4".to_owned();
        assert!(build_queue(&progress, &bad, TODAY, 20, 200).is_none());
    }

    #[cfg(unix)]
    #[test]
    fn rejects_symlinked_progress_storage_and_record() {
        use std::os::unix::fs::symlink;

        let target = tempfile::tempdir().unwrap();
        let parent = tempfile::tempdir().unwrap();
        let linked_root = parent.path().join("user-data");
        symlink(target.path(), &linked_root).unwrap();
        let linked_store = VocabularyProgressStore::new(&linked_root);
        assert!(matches!(
            linked_store.load(),
            Err(VocabularyProgressError::Io(_))
        ));
        assert!(!target.path().join("vocabulary-progress.lock").exists());

        let root = tempfile::tempdir().unwrap();
        let store = VocabularyProgressStore::new(root.path());
        fs::write(root.path().join("vocabulary-progress.json"), b"{}").unwrap();
        let outside = tempfile::tempdir().unwrap();
        let outside_record = outside.path().join("progress.json");
        fs::write(&outside_record, b"{}").unwrap();
        fs::remove_file(root.path().join("vocabulary-progress.json")).unwrap();
        symlink(
            &outside_record,
            root.path().join("vocabulary-progress.json"),
        )
        .unwrap();
        assert!(matches!(
            store.load(),
            Err(VocabularyProgressError::InvalidDocument)
        ));
    }

    #[cfg(unix)]
    #[test]
    fn rejects_a_hard_linked_progress_record_outside_the_store() {
        let root = tempfile::tempdir().unwrap();
        let store = VocabularyProgressStore::new(root.path());
        fs::create_dir_all(store.directory()).unwrap();
        let outside = tempfile::tempdir().unwrap();
        let outside_record = outside.path().join("progress.json");
        fs::write(&outside_record, b"{}").unwrap();
        fs::hard_link(
            &outside_record,
            store.directory().join("vocabulary-progress.json"),
        )
        .unwrap();
        msime_path_trust::open_to_other_users(store.directory()).unwrap();

        assert!(matches!(
            store.load(),
            Err(VocabularyProgressError::InvalidDocument)
        ));
    }
}
