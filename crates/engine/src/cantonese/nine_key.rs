//! 粤拼九键复用电话键分组，在粤拼音节库存中解码。

use std::collections::BTreeMap;

use super::*;
use crate::KeyGrid;

const MAX_PATHS_PER_END: usize = syllable::MAX_SEGMENTATIONS;
const MAX_QUERY_BYTES: usize = 32;
const MAX_CACHED_PREFIXES: usize = MAX_QUERY_BYTES * 2;

#[derive(Default)]
pub(super) struct CandidateCache {
    words: HashMap<String, Vec<CantoneseCandidate>>,
    generation: u64,
}

impl CandidateCache {
    fn prepare(&mut self, generation: u64) {
        if self.generation != generation || self.words.len() >= MAX_CACHED_PREFIXES {
            self.words.clear();
            self.generation = generation;
        }
    }

    fn append(
        &mut self,
        code: &str,
        dictionary: CantoneseLexicon<'_>,
        paths: &[Vec<Group<'_>>],
        candidates: &mut Vec<CantoneseCandidate>,
    ) -> Result<()> {
        if let Some(rows) = self.words.get(code) {
            candidates.extend_from_slice(rows);
            return Ok(());
        }
        if paths.is_empty() {
            return Ok(());
        }
        let rows = Keypad::rows(dictionary, paths, SPAN_LIMIT)?;
        candidates.extend_from_slice(&rows);
        self.words.insert(code.to_owned(), rows);
        Ok(())
    }
}

#[derive(Debug, Clone)]
pub(super) struct Keypad {
    exact: BTreeMap<String, Vec<String>>,
    prefixes: BTreeMap<String, Vec<String>>,
    max_width: usize,
}

impl Keypad {
    pub(super) fn new(inventory: &Inventory) -> Self {
        let mut exact = BTreeMap::<_, Vec<_>>::new();
        let mut prefixes = BTreeMap::<_, Vec<_>>::new();
        let mut max_width = 0;
        for reading in inventory.syllables() {
            let Some(code) = reading
                .bytes()
                .map(|letter| KeyGrid::NineKey.code_of(letter).map(char::from))
                .collect::<Option<String>>()
            else {
                continue;
            };
            max_width = max_width.max(code.len());
            for width in 1..code.len() {
                prefixes
                    .entry(code[..width].to_owned())
                    .or_default()
                    .push(reading.to_owned());
            }
            exact.entry(code).or_default().push(reading.to_owned());
        }
        for group in exact.values_mut().chain(prefixes.values_mut()) {
            group.sort_unstable();
        }
        Self {
            exact,
            prefixes,
            max_width,
        }
    }

    /// 每条路径只记录音节边界，同一分组下的读音作为一组传给词库查询。
    pub(super) fn candidates(
        &self,
        input: &str,
        dictionary: CantoneseLexicon<'_>,
        buffer: &mut CantoneseQueryBuffer,
        candidates: &mut Vec<CantoneseCandidate>,
    ) -> Result<()> {
        candidates.clear();
        // 输入可继续保留在组字，超出一轮查询上限的数字等选走前缀后再解码。
        let code = input[..input.len().min(MAX_QUERY_BYTES)].trim_end_matches('\'');
        let mut paths = vec![Vec::<Vec<Group<'_>>>::new(); code.len() + 1];
        paths[0].push(Vec::new());
        let mut completions = Vec::new();
        for end in 1..=code.len() {
            if code.as_bytes()[end - 1] == b'\'' {
                paths[end] = paths[end - 1].clone();
                continue;
            }
            let mut at_end = Vec::new();
            for start in end.saturating_sub(self.max_width)..end {
                let typed = &code[start..end];
                if let Some(readings) = self.exact.get(typed) {
                    append_paths(&mut at_end, &paths[start], readings, end);
                }
                if end == input.len() {
                    if let Some(readings) = self.prefixes.get(typed) {
                        append_paths(&mut completions, &paths[start], readings, end);
                    }
                }
            }
            retain_best_paths(&mut at_end);
            paths[end] = at_end;
        }
        retain_best_paths(&mut completions);

        // 完整词优先；只有末尾半个音节可以补全。短词可以分段提交并继续打余下组码。
        let end = code.len();
        let full = &paths[end];
        buffer.keypad.prepare(dictionary.user_generation());
        buffer.keypad.append(code, dictionary, full, candidates)?;
        if candidates.is_empty() {
            for path in full
                .iter()
                .filter(|path| (2..=SENTENCE_MAX_SYLLABLES).contains(&path.len()))
            {
                let positions = path
                    .iter()
                    .map(|group| SentencePosition {
                        readings: group.readings.to_vec(),
                        end: group.end,
                    })
                    .collect::<Vec<_>>();
                if let Some(candidate) = compose_sentence(
                    dictionary,
                    buffer,
                    &positions,
                    SENTENCE_AMBIGUOUS_WORD_FLOOR,
                )? {
                    candidates.push(candidate);
                    break;
                }
            }
        }
        candidates.extend(Self::rows(dictionary, &completions, COMPLETION_LIMIT)?);
        for (end, paths) in paths[..end].iter().enumerate().rev() {
            if end > 0 && code.as_bytes()[end - 1] != b'\'' {
                buffer
                    .keypad
                    .append(&code[..end], dictionary, paths, candidates)?;
            }
        }
        deduplicate_candidates(candidates, true);
        Ok(())
    }

    fn rows(
        dictionary: CantoneseLexicon<'_>,
        paths: &[Vec<Group<'_>>],
        limit: usize,
    ) -> Result<Vec<CantoneseCandidate>> {
        let mut candidates = Vec::new();
        for path in paths {
            let Some(last) = path.last() else { continue };
            let readings = path.iter().map(|group| group.readings).collect::<Vec<_>>();
            for (key, entry) in dictionary.lookup_readings(&readings, limit)? {
                candidates.push(CantoneseCandidate {
                    text: entry.text,
                    weight: entry.weight,
                    key,
                    syllables: readings.len(),
                    end: last.end,
                    composed: false,
                });
            }
        }
        candidates.sort_unstable_by(|a, b| {
            b.weight
                .cmp(&a.weight)
                .then_with(|| a.text.cmp(&b.text))
                .then_with(|| a.key.cmp(&b.key))
        });
        deduplicate_candidates(&mut candidates, true);
        candidates.truncate(limit);
        Ok(candidates)
    }
}

#[derive(Clone, Copy)]
struct Group<'a> {
    readings: &'a [String],
    end: usize,
}

fn append_paths<'a>(
    paths: &mut Vec<Vec<Group<'a>>>,
    leading: &[Vec<Group<'a>>],
    readings: &'a [String],
    end: usize,
) {
    for leading in leading {
        let mut path = leading.clone();
        path.push(Group { readings, end });
        paths.push(path);
    }
}

fn retain_best_paths(paths: &mut Vec<Vec<Group<'_>>>) {
    paths.sort_unstable_by(|a, b| {
        a.len().cmp(&b.len()).then_with(|| {
            b.iter()
                .map(|group| group.end)
                .cmp(a.iter().map(|group| group.end))
        })
    });
    paths.truncate(MAX_PATHS_PER_END);
}
