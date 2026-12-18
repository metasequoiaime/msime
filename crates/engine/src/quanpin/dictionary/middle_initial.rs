use super::{QuanpinDictionary, WordItem};
use crate::pinyin::jianpin::has_single_middle_initial;
use crate::pinyin::syllables::intact_pinyin_list;

impl QuanpinDictionary {
    /// `hu` 既是完整音节，也是 `hui` 的前缀。精确整句照常优先，另保留仍能补全的声母首选。
    pub(super) fn retain_matching_tail_sentence(
        &mut self,
        rows: &mut Vec<WordItem>,
        raw: &str,
        segmentation: &str,
        segments: &[String],
    ) {
        let Some(last) = segments.last() else {
            return;
        };
        if last.len() < 2
            || !has_single_middle_initial(segments.iter().map(String::as_str))
            || !intact_pinyin_list()
                .iter()
                .any(|s| s.len() > last.len() && s.starts_with(last))
        {
            return;
        }
        // 只重用末尾一个声母时的解码，不枚举补全。行按当前按键消费，规范读音仍来自词网格。
        let mut abbreviated = segments.to_vec();
        abbreviated[segments.len() - 1].truncate(1);
        let mut best = Vec::new();
        self.merge_sentences_with_options(
            &mut best,
            raw,
            segmentation,
            &abbreviated,
            false,
            Some(1),
        );
        let Some(row) = best.into_iter().next() else {
            return;
        };
        if row
            .canonical_pinyin
            .rsplit('\'')
            .next()
            .is_some_and(|s| s.len() > last.len() && s.starts_with(last))
            && !rows.iter().any(|existing| existing.word == row.word)
        {
            let at = rows.iter().take_while(|r| r.pinyin == segmentation).count();
            rows.insert(at, row);
        }
    }
}
