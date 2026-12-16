//! 在发布词库的合成留一集上，对词图能够生成的不同整句词面计数。

use std::collections::HashSet;

use super::{
    clears_ambiguous_word_floor, LanguageDictionary, Result, SentencePosition,
    SENTENCE_AMBIGUOUS_WORD_FLOOR,
};

const POOL_WIDTH: usize = 16;
const ROWS_PER_SPAN: usize = 16;
const CUTOFFS: [usize; 4] = [1, 5, 9, POOL_WIDTH];

#[derive(Default)]
pub(super) struct PoolCoverage {
    multiple_candidates: usize,
    restored: [usize; CUTOFFS.len()],
}

impl PoolCoverage {
    pub(super) fn record(
        &mut self,
        dictionary: &LanguageDictionary,
        positions: &[SentencePosition],
        expected: &str,
    ) -> Result<()> {
        let pool = sentence_pool(dictionary, positions)?;
        if pool.len() >= 2 {
            self.multiple_candidates += 1;
        }
        if let Some(index) = pool.iter().position(|path| path.text == expected) {
            for (restored, cutoff) in self.restored.iter_mut().zip(CUTOFFS) {
                *restored += usize::from(index < cutoff);
            }
        }
        Ok(())
    }

    pub(super) fn report(&self, group: &str) {
        println!(
            "{group}: 实验池宽 {POOL_WIDTH}，每段至多 {ROWS_PER_SPAN} 行，有至少两条整句 {} 组；前 {CUTOFFS:?} 条还原 {:?}",
            self.multiple_candidates, self.restored
        );
    }
}

#[derive(Default)]
struct Path {
    length_score: usize,
    weight: i64,
    text: String,
}

fn sentence_pool(
    dictionary: &LanguageDictionary,
    positions: &[SentencePosition],
) -> Result<Vec<Path>> {
    let readings = positions
        .iter()
        .map(|position| position.readings.as_slice())
        .collect::<Vec<_>>();
    let ambiguous = readings
        .iter()
        .map(|readings| readings.len() > 1)
        .collect::<Vec<_>>();
    let singles = readings
        .iter()
        .map(|reading| dictionary.lookup_readings(&[*reading], ROWS_PER_SPAN))
        .collect::<Result<Vec<_>>>()?;
    let strongest = singles
        .iter()
        .map(|rows| rows.first().map_or(0, |(_, entry)| entry.weight))
        .collect::<Vec<_>>();
    let mut prefixes = vec![vec![Path::default()]];
    for end in 1..=positions.len() {
        let mut arrivals = Vec::new();
        for (start, paths) in prefixes.iter().enumerate() {
            if paths.is_empty() {
                continue;
            }
            let length = end - start;
            let multiple;
            let rows = if length == 1 {
                &singles[start]
            } else {
                multiple = dictionary.lookup_readings(&readings[start..end], ROWS_PER_SPAN)?;
                &multiple
            };
            for (key, entry) in rows {
                if *key == entry.text
                    || !clears_ambiguous_word_floor(
                        &ambiguous[start..end],
                        &strongest[start..end],
                        entry,
                        SENTENCE_AMBIGUOUS_WORD_FLOOR,
                    )
                {
                    continue;
                }
                for path in paths {
                    arrivals.push(Path {
                        length_score: path.length_score + length * length,
                        weight: path.weight.saturating_add(entry.weight),
                        text: path.text.clone() + &entry.text,
                    });
                }
            }
        }
        arrivals.sort_unstable_by(|left, right| {
            right
                .length_score
                .cmp(&left.length_score)
                .then_with(|| right.weight.cmp(&left.weight))
                .then_with(|| left.text.cmp(&right.text))
        });
        // 同一读音序列可能有多个切分或同音词键，保留每个词面的最高分路径。
        let mut seen = HashSet::new();
        prefixes.push(
            arrivals
                .into_iter()
                .filter(|path| seen.insert(path.text.clone()))
                .take(POOL_WIDTH)
                .collect(),
        );
    }
    Ok(prefixes.pop().unwrap_or_default())
}

#[test]
fn pool_keeps_distinct_full_readings_in_rank_order() {
    let dir = tempfile::tempdir().unwrap();
    let dictionary_path = dir.path().join("msime-cantonese.db");
    super::tests::build(&dictionary_path);
    let opened = crate::cantonese::CantoneseDictionary::open(&dictionary_path).unwrap();
    let positions = [
        SentencePosition {
            readings: vec!["nei".into()],
            end: 2,
        },
        SentencePosition {
            readings: vec!["hou".into()],
            end: 4,
        },
    ];
    let pool = sentence_pool(opened.dictionary(), &positions).unwrap();
    assert_eq!(
        pool.iter()
            .map(|path| path.text.as_str())
            .collect::<Vec<_>>(),
        ["你好", "妳好", "你號", "妳號"]
    );

    let missing = SentencePosition {
        readings: vec!["daap".into()],
        end: 6,
    };
    let [first, second] = positions;
    assert!(
        sentence_pool(opened.dictionary(), &[first, second, missing])
            .unwrap()
            .is_empty()
    );
}
