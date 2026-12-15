use super::*;
use msime_engine::ordering::LATTICE_SOURCE;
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
