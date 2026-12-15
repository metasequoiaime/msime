use super::*;
use msime_engine::ordering::{StaticEvidence, LATTICE_SOURCE};
use msime_engine::CandidateSource;

struct SentenceEngine(Fixture);

impl InputEngine for SentenceEngine {
    fn snapshot(&self) -> Result<EngineSnapshot, RuntimeError> {
        let mut snapshot = self.0.snapshot()?;
        if !snapshot.candidates.is_empty() {
            for (answers_key, &source) in snapshot
                .candidate_answers_key
                .iter_mut()
                .zip(&snapshot.candidate_sources)
            {
                *answers_key = source != CandidateSource::Database as u8;
            }
        }
        Ok(snapshot)
    }

    fn character(&mut self, value: u8, shift: bool) -> Result<EngineResult, RuntimeError> {
        if value == b'\'' {
            self.0.text.push('\'');
            return Ok(empty_result(true));
        }
        self.0.character(value, shift)
    }

    fn command(&mut self, command: Command) -> Result<EngineResult, RuntimeError> {
        self.0.command(command)
    }

    fn select(&mut self, index: usize) -> Result<EngineResult, RuntimeError> {
        self.0.select(index)
    }

    fn select_edge(
        &mut self,
        index: usize,
        edge: CandidateEdge,
    ) -> Result<EngineResult, RuntimeError> {
        self.0.select_edge(index, edge)
    }

    fn finish(&mut self, index: usize) -> Result<EngineResult, RuntimeError> {
        self.0.finish(index)
    }

    fn punctuation(&mut self, value: u8) -> Result<EngineResult, RuntimeError> {
        self.0.punctuation(value)
    }
}

fn sentence_runtime(raw: &str, compact: bool, settled: bool) -> Runtime<SentenceEngine> {
    let rows = [
        ("摆好妙计", LATTICE_SOURCE),
        ("摆好哈哦计", LATTICE_SOURCE),
        ("百号哈哦计", LATTICE_SOURCE),
        ("摆号米澳籍", LATTICE_SOURCE),
        ("败号米澳级", LATTICE_SOURCE),
        ("白号米哦计", LATTICE_SOURCE),
        ("摆好", CandidateSource::Database as u8),
        ("百毫秒级", LATTICE_SOURCE),
        ("测试在线候选", CandidateSource::CloudSuggestion as u8),
    ];
    let mut runtime = Runtime::new(
        SentenceEngine(Fixture {
            local_mode: "none".into(),
            words: rows.iter().map(|(text, _)| (*text).into()).collect(),
            sources: rows.iter().map(|(_, source)| *source).collect(),
            codes: (0..rows.len())
                .map(|index| format!("code-{index}"))
                .collect(),
            ..Fixture::default()
        }),
        4,
    )
    .unwrap();
    runtime.set_settled_rerank_enabled(settled);
    if compact {
        runtime.enable_compact_sentence_readings();
    }
    runtime.focus(true).unwrap();
    for value in raw.bytes() {
        let transition = runtime
            .dispatch(Action::Character {
                value,
                shift: false,
            })
            .unwrap();
        assert!(transition.handled);
    }
    runtime
}

#[test]
fn compact_sentence_readings_preserve_visible_seats_and_select_by_engine_index() {
    let mut full = sentence_runtime("baihaomiaoji", false, false);
    let mut runtime = sentence_runtime("baihaomiaoji", true, false);
    let candidates = runtime.all_candidates();
    let texts: Vec<&str> = candidates
        .candidates
        .iter()
        .map(|row| row.text.as_str())
        .collect();
    assert_eq!(full.all_candidates().candidates.len(), 9);
    assert_eq!(texts.len(), 5);
    assert_eq!(texts[0], "摆好妙计");
    for text in ["摆好哈哦计", "摆好", "百毫秒级", "测试在线候选"] {
        assert!(texts.contains(&text));
    }
    let first_page = runtime.candidate_range(0, 4);
    let last_page = runtime.candidate_range(4, 4);
    assert_eq!(first_page.total, 5);
    assert_eq!(last_page.total, 5);
    assert_eq!(first_page.generation, candidates.generation);
    assert_eq!(last_page.candidates.len(), 1);
    assert!(runtime.candidate_range(5, 4).candidates.is_empty());
    let last = &last_page.candidates[0];
    let invalid = CandidateId {
        index: 5,
        ..last.id
    };
    assert!(matches!(
        runtime.dispatch(Action::SelectAnyCandidate(invalid)),
        Err(RuntimeError::StaleCandidate)
    ));
    let highlighted = runtime.dispatch(Action::LastCandidate).unwrap().view;
    let fresh_last = highlighted.candidates.last().unwrap();
    assert_eq!(fresh_last.text, last.text);
    assert!(matches!(
        runtime.dispatch(Action::SelectAnyCandidate(last.id)),
        Err(RuntimeError::StaleCandidate)
    ));
    let result = runtime
        .dispatch(Action::SelectAnyCandidate(fresh_last.id))
        .unwrap();
    assert_eq!(result.commit.as_deref(), Some(last.text.as_str()));
}

#[test]
fn compact_sentence_readings_keep_explicit_boundaries_and_settled_comparisons() {
    for (raw, settled) in [("bai'hao'miao'ji", false), ("baihaomiaoji", true)] {
        let mut full = sentence_runtime(raw, false, settled);
        let mut compact = sentence_runtime(raw, true, settled);
        let texts = |runtime: &mut Runtime<SentenceEngine>| {
            runtime
                .all_candidates()
                .candidates
                .into_iter()
                .map(|row| row.text)
                .collect::<Vec<_>>()
        };
        assert_eq!(
            texts(&mut compact),
            texts(&mut full),
            "{raw}, settled={settled}"
        );
    }
}

#[test]
fn compact_sentence_readings_offer_longer_words_after_the_first_page() {
    let reading = "bai'hao'miao'ji";
    let alternative = "bai'hao'mi'ao'ji";
    let dictionary = CandidateSource::Database as u8;
    let rows = [
        ("摆好妙计", reading, LATTICE_SOURCE, 2, 58_000),
        ("百号妙计", reading, LATTICE_SOURCE, 2, 57_000),
        ("摆好妙极", reading, LATTICE_SOURCE, 2, 56_000),
        ("摆好", "bai'hao", dictionary, 0, 0),
        ("白毫米澳籍", alternative, LATTICE_SOURCE, 2, 55_000),
        ("百号", "bai'hao", dictionary, 0, 0),
        ("白海", "bai'hai", dictionary, 0, 0),
        ("白", "bai", dictionary, 0, 0),
        ("败号米澳籍", alternative, LATTICE_SOURCE, 2, 54_000),
        ("白号米澳级", alternative, LATTICE_SOURCE, 2, 53_000),
        ("摆号米澳级", alternative, LATTICE_SOURCE, 2, 52_000),
        ("百号妙极", reading, LATTICE_SOURCE, 2, 51_000),
        ("白毫秒级", reading, LATTICE_SOURCE, 3, 48_000),
        ("百毫秒级", reading, LATTICE_SOURCE, 3, 47_000),
        ("包毫秒级", "bao'hao'miao'ji", LATTICE_SOURCE, 3, 55_000),
    ];
    let run = |with_lexical_evidence, fixed_after_first_page| {
        let mut positions = vec![0; rows.len()];
        if fixed_after_first_page {
            positions[6] = 5;
        }
        let mut runtime = Runtime::new(
            SentenceEngine(Fixture {
                local_mode: "none".into(),
                words: rows.iter().map(|(text, ..)| (*text).into()).collect(),
                codes: rows.iter().map(|(_, code, ..)| (*code).into()).collect(),
                sources: rows.iter().map(|(_, _, source, ..)| *source).collect(),
                positions,
                static_evidence: rows
                    .iter()
                    .map(|(text, _, _, longest, score)| {
                        Some(StaticEvidence {
                            log_prob_milli_nats: *score,
                            characters: text.chars().count(),
                            longest_word_characters: if with_lexical_evidence {
                                *longest
                            } else {
                                0
                            },
                        })
                    })
                    .collect(),
                ..Fixture::default()
            }),
            6,
        )
        .unwrap();
        runtime.set_settled_rerank_enabled(false);
        runtime.enable_compact_sentence_readings();
        runtime.focus(true).unwrap();
        for value in b"baihaomiaoji".iter().copied() {
            runtime
                .dispatch(Action::Character {
                    value,
                    shift: false,
                })
                .unwrap();
        }
        let snapshot = runtime.all_candidates();
        (runtime, snapshot)
    };
    let (_, original) = run(false, false);
    let (mut runtime, changed) = run(true, false);
    let original_text: Vec<_> = original.candidates.iter().map(|row| &row.text).collect();
    let changed_text: Vec<_> = changed.candidates.iter().map(|row| &row.text).collect();
    assert_eq!(original_text[..6], changed_text[..6]);
    assert_eq!(changed_text[6], "白毫秒级");
    assert_eq!(changed_text[7], "百毫秒级");
    assert_eq!(original_text.len(), changed_text.len());
    assert!(original_text.iter().all(|text| changed_text.contains(text)));
    let moved = &changed.candidates[7];
    let second_page = runtime.candidate_range(6, 6);
    assert_eq!(second_page.candidates[1].id, moved.id);
    let result = runtime
        .dispatch(Action::SelectAnyCandidate(moved.id))
        .unwrap();
    assert_eq!(result.commit.as_deref(), Some("百毫秒级"));

    let (_, original) = run(false, true);
    let (_, changed) = run(true, true);
    assert!(original
        .candidates
        .iter()
        .map(|row| &row.text)
        .eq(changed.candidates.iter().map(|row| &row.text)));
}
