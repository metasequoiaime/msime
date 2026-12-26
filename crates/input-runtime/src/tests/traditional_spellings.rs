use super::super::runtime::empty_result;
use super::super::*;
use msime_client_core::chinese_conversion::TraditionalVariant;
use msime_engine::host::session::MultilingualComposition;
use msime_engine::multilingual::{Conversion, Language, Segment};
use std::cell::RefCell;
use std::rc::Rc;

type Calls = Rc<RefCell<Vec<(&'static str, usize)>>>;

#[derive(Default)]
struct SpellEngine {
    scheme: u8,
    local_mode: String,
    words: Vec<String>,
    codes: Vec<String>,
    sources: Vec<u8>,
    positions: Vec<u8>,
    text: String,
    fixed_segment: String,
    conversion: String,
    multilingual: Option<Conversion>,
    consumes: Vec<usize>,
    withheld: Vec<String>,
    calls: Calls,
}

impl SpellEngine {
    fn new(words: &[&str]) -> Self {
        Self {
            words: words.iter().map(|word| (*word).to_owned()).collect(),
            local_mode: "none".into(),
            ..Self::default()
        }
    }

    fn take(
        &mut self,
        operation: &'static str,
        index: usize,
    ) -> Result<EngineResult, RuntimeError> {
        self.calls.borrow_mut().push((operation, index));
        let commit = format!("{}{}", self.fixed_segment, self.words[index]);
        if self.consumes.is_empty() {
            self.text.clear();
        } else {
            let consumed = self.consumes.remove(0).min(self.text.len());
            self.text = self.text.split_off(consumed);
        }
        Ok(EngineResult {
            handled: true,
            has_commit: true,
            commit,
            diagnostic: String::new(),
        })
    }

    fn record(
        &mut self,
        operation: &'static str,
        index: usize,
    ) -> Result<EngineResult, RuntimeError> {
        self.calls.borrow_mut().push((operation, index));
        Ok(empty_result(true))
    }
}

impl InputEngine for SpellEngine {
    fn snapshot(&self) -> Result<EngineSnapshot, RuntimeError> {
        let count = if self.text.is_empty() {
            0
        } else {
            self.words.len()
        };
        let column = |values: &[u8]| -> Vec<u8> {
            (0..count)
                .map(|index| values.get(index).copied().unwrap_or(0))
                .collect()
        };
        Ok(EngineSnapshot {
            scheme: self.scheme,
            local_mode: self.local_mode.clone(),
            candidates: self.words[..count].to_vec(),
            candidate_codes: (0..count)
                .map(|index| self.codes.get(index).cloned().unwrap_or_default())
                .collect(),
            candidate_annotations: (0..count).map(|index| format!("e{index}")).collect(),
            candidate_sources: column(&self.sources),
            candidate_positions: column(&self.positions),
            candidate_corrected: vec![false; count],
            candidate_answers_key: vec![true; count],
            preedit: self.text.clone(),
            caret_edit_prefix: self.fixed_segment.clone(),
            conversion: self.conversion.clone(),
            multilingual_conversion: self.multilingual.clone().map(|conversion| {
                MultilingualComposition {
                    raw_input: self.text.clone(),
                    conversion,
                }
            }),
            editing_text: self.text.clone(),
            caret_position: self.text.len(),
            ..EngineSnapshot::default()
        })
    }
    fn character(&mut self, value: u8, _shift: bool) -> Result<EngineResult, RuntimeError> {
        if value.is_ascii_lowercase() {
            self.text.push(char::from(value));
            return Ok(empty_result(true));
        }
        Ok(empty_result(false))
    }
    fn command(&mut self, _command: Command) -> Result<EngineResult, RuntimeError> {
        let composing = !self.text.is_empty();
        self.text.clear();
        Ok(empty_result(composing))
    }
    fn select(&mut self, index: usize) -> Result<EngineResult, RuntimeError> {
        self.take("select", index)
    }
    fn finish(&mut self, index: usize) -> Result<EngineResult, RuntimeError> {
        if self.text.is_empty() {
            return Ok(empty_result(false));
        }
        self.take("finish", index)
    }
    fn punctuation(&mut self, value: u8) -> Result<EngineResult, RuntimeError> {
        Ok(EngineResult {
            handled: true,
            has_commit: true,
            commit: if value == b',' {
                "，".into()
            } else {
                char::from(value).into()
            },
            diagnostic: String::new(),
        })
    }
    fn select_edge(
        &mut self,
        index: usize,
        edge: CandidateEdge,
    ) -> Result<EngineResult, RuntimeError> {
        let mut result = self.take("edge", index)?;
        result.commit = edge.character(&result.commit).to_owned();
        Ok(result)
    }
    fn pin_candidate(&mut self, index: usize) -> Result<EngineResult, RuntimeError> {
        self.record("pin", index)
    }
    fn remove_candidate(&mut self, index: usize) -> Result<EngineResult, RuntimeError> {
        self.record("remove", index)
    }
    fn fix_candidate_position(
        &mut self,
        index: usize,
        _position: u8,
    ) -> Result<EngineResult, RuntimeError> {
        self.record("fix", index)
    }
    fn expand_initial_candidates(&mut self) -> Result<bool, RuntimeError> {
        if self.withheld.is_empty() {
            return Ok(false);
        }
        self.words.append(&mut self.withheld);
        Ok(true)
    }
}

fn composing(
    engine: SpellEngine,
    declared: bool,
    variant: TraditionalVariant,
) -> Runtime<SpellEngine> {
    let mut runtime = Runtime::new(engine, 9).unwrap();
    runtime.set_traditional_spellings(declared);
    runtime.set_multilingual_output(true, variant);
    runtime.focus(true).unwrap();
    type_keys(&mut runtime, "abcd");
    runtime
}

fn standard(words: &[&str]) -> Runtime<SpellEngine> {
    composing(SpellEngine::new(words), true, TraditionalVariant::Standard)
}

fn type_keys(runtime: &mut Runtime<SpellEngine>, keys: &str) {
    for value in keys.bytes() {
        runtime
            .dispatch(Action::Character {
                value,
                shift: false,
            })
            .unwrap();
    }
}

fn texts(runtime: &Runtime<SpellEngine>) -> Vec<String> {
    runtime
        .view()
        .candidates
        .into_iter()
        .map(|candidate| candidate.text)
        .collect()
}

fn bases(runtime: &Runtime<SpellEngine>) -> Vec<Option<String>> {
    runtime
        .view()
        .candidates
        .into_iter()
        .map(|candidate| candidate.base_text)
        .collect()
}

fn select(runtime: &mut Runtime<SpellEngine>, text: &str) -> Transition {
    let id = runtime
        .view()
        .candidates
        .into_iter()
        .find(|candidate| candidate.text == text)
        .unwrap_or_else(|| panic!("no candidate {text}"))
        .id;
    runtime.dispatch(Action::Select(id)).unwrap()
}

fn assert_unconverted_commit(transition: &Transition, expected: &str) {
    assert_eq!(transition.commit.as_deref(), Some(expected));
    assert!(
        !transition
            .commit_context
            .as_ref()
            .unwrap()
            .script_conversion
    );
}

#[test]
fn every_spelling_takes_a_seat_next_to_its_base_word() {
    let runtime = standard(&["丑", "因为", "人"]);
    assert_eq!(texts(&runtime), ["醜", "丑", "因爲", "因為", "人"]);
    assert_eq!(
        bases(&runtime),
        ["丑", "丑", "因为", "因为", "人"].map(|word| Some(word.to_owned()))
    );
    let view = runtime.view();
    assert!(view.script_conversion);
    assert_eq!(view.page_count, 1);
    assert_eq!(
        view.candidates
            .iter()
            .map(|candidate| candidate.annotation.as_str())
            .collect::<Vec<_>>(),
        ["e0", "e0", "e1", "e1", "e2"]
    );
    assert_eq!(
        view.candidates
            .iter()
            .map(|c| c.id.index)
            .collect::<Vec<_>>(),
        [0, 1, 2, 3, 4]
    );
}

#[test]
fn the_selected_variant_leads_each_group() {
    let runtime = composing(SpellEngine::new(&["为"]), true, TraditionalVariant::Taiwan);
    assert_eq!(texts(&runtime), ["為", "爲"]);
}

#[test]
fn pages_and_digits_count_spellings() {
    let mut runtime = Runtime::new(SpellEngine::new(&["丑", "才"]), 3).unwrap();
    runtime.set_traditional_spellings(true);
    runtime.set_multilingual_output(true, TraditionalVariant::Standard);
    runtime.focus(true).unwrap();
    type_keys(&mut runtime, "a");
    assert_eq!(texts(&runtime), ["醜", "丑", "才"]);
    assert_eq!(runtime.view().page_count, 2);
    runtime.dispatch(Action::NextPage).unwrap();
    assert_eq!(texts(&runtime), ["纔"]);
    runtime.dispatch(Action::PreviousPage).unwrap();
    let picked = runtime
        .dispatch(Action::Character {
            value: b'2',
            shift: false,
        })
        .unwrap();
    assert_unconverted_commit(&picked, "丑");
}

fn listed(words: &[&str]) -> Vec<(String, String)> {
    let runtime = standard(words);
    texts(&runtime)
        .into_iter()
        .zip(bases(&runtime).into_iter().map(Option::unwrap))
        .collect()
}

fn rows(expected: &[(&str, &str)]) -> Vec<(String, String)> {
    expected
        .iter()
        .map(|(text, base)| ((*text).to_owned(), (*base).to_owned()))
        .collect()
}

#[test]
fn a_spelling_appears_once_and_switching_to_simplified_brings_the_rows_back() {
    let mut runtime = standard(&["醜", "丑"]);
    assert_eq!(texts(&runtime), ["醜", "丑"]);
    runtime.set_multilingual_output(false, TraditionalVariant::Standard);
    assert_eq!(texts(&runtime), ["醜", "丑"]);
    assert_eq!(bases(&runtime), [None, None]);
}

#[test]
fn a_traditional_base_word_has_no_claim_beyond_coming_first() {
    assert_eq!(listed(&["丑", "醜"]), rows(&[("醜", "丑"), ("丑", "丑")]));
    assert_eq!(listed(&["醜", "丑"]), rows(&[("醜", "醜"), ("丑", "丑")]));
    assert_eq!(
        listed(&["干燥", "人", "乾燥"]),
        rows(&[("乾燥", "干燥"), ("人", "人")])
    );
    assert_eq!(
        listed(&["乾燥", "人", "干燥"]),
        rows(&[("乾燥", "乾燥"), ("人", "人")])
    );
    assert_eq!(listed(&["餘", "余"]), rows(&[("餘", "餘"), ("余", "余")]));
}

#[test]
fn a_simplified_word_equal_to_the_spelling_takes_it_from_an_earlier_word() {
    assert_eq!(listed(&["呆", "待"]), rows(&[("呆", "呆"), ("待", "待")]));
}

#[test]
fn one_simplified_character_does_not_take_a_spelling_an_earlier_word_listed() {
    assert_eq!(
        listed(&["乾", "干"]),
        rows(&[("乾", "乾"), ("幹", "干"), ("干", "干"), ("榦", "干")])
    );
}

#[test]
fn a_character_two_simplified_characters_share_goes_to_the_one_it_simplifies_to() {
    for words in [&["馀", "余"][..], &["餘", "馀", "余"], &["余", "馀"]] {
        assert_eq!(
            listed(words),
            rows(&[("餘", "余"), ("余", "余")]),
            "{words:?}"
        );
    }
}

#[test]
fn the_same_word_listed_twice_keeps_both_rows() {
    let runtime = standard(&["干燥", "干燥"]);
    assert_eq!(texts(&runtime), ["乾燥", "乾燥"]);
}

#[test]
fn choosing_a_spelling_commits_what_is_on_screen_and_picks_the_base_row() {
    let engine = SpellEngine::new(&["人", "丑"]);
    let calls = engine.calls.clone();
    let mut runtime = composing(engine, true, TraditionalVariant::Standard);
    let transition = select(&mut runtime, "丑");
    assert_unconverted_commit(&transition, "丑");
    assert_eq!(*calls.borrow(), [("select", 1)]);
    assert_eq!(runtime.ai_context, "丑");

    type_keys(&mut runtime, "a");
    assert_unconverted_commit(&select(&mut runtime, "醜"), "醜");
    assert_eq!(runtime.ai_context, "丑丑");
}

#[test]
fn space_punctuation_and_finish_commit_the_highlighted_spelling() {
    let mut runtime = standard(&["丑"]);
    runtime.dispatch(Action::NextCandidate).unwrap();
    let transition = runtime.dispatch(Action::Punctuation(b',')).unwrap();
    assert_unconverted_commit(&transition, "丑，");

    type_keys(&mut runtime, "a");
    runtime.dispatch(Action::NextCandidate).unwrap();
    assert_unconverted_commit(&runtime.dispatch(Action::Finish).unwrap(), "丑");

    type_keys(&mut runtime, "a");
    assert_unconverted_commit(&runtime.dispatch(Action::SelectHighlighted).unwrap(), "醜");

    type_keys(&mut runtime, "a");
    runtime.dispatch(Action::NextCandidate).unwrap();
    let blurred = runtime.focus(false).unwrap();
    assert!(blurred.commit.is_none());
}

#[test]
fn an_edge_character_is_taken_from_the_spelling_on_screen() {
    let mut runtime = standard(&["干燥"]);
    let id = runtime.view().candidates[0].id;
    let transition = runtime
        .dispatch(Action::SelectEdge(id, CandidateEdge::FirstHan))
        .unwrap();
    assert_unconverted_commit(&transition, "乾");
}

fn phrase(first: &[&str], second: &[&str]) -> (Runtime<SpellEngine>, Vec<String>) {
    let mut engine = SpellEngine::new(first);
    engine.consumes = vec![2, 2];
    let mut runtime = Runtime::new(engine, 9).unwrap();
    runtime.set_traditional_spellings(true);
    runtime.set_multilingual_output(true, TraditionalVariant::Standard);
    runtime.set_phrase_preedit(true);
    runtime.focus(true).unwrap();
    type_keys(&mut runtime, "abcd");
    (
        runtime,
        second.iter().map(|word| (*word).to_owned()).collect(),
    )
}

#[test]
fn first_spellings_of_every_segment_convert_as_one_word() {
    let (mut runtime, second) = phrase(&["干"], &["燥"]);
    let held = select(&mut runtime, "幹");
    assert!(held.commit.is_none());
    assert_eq!(held.view.phrase_prefix, "幹");
    runtime.engine.words = second;
    runtime.refresh().unwrap();
    assert_unconverted_commit(&select(&mut runtime, "燥"), "乾燥");
    assert_eq!(runtime.ai_context, "干燥");
}

#[test]
fn any_other_spelling_makes_the_phrase_read_as_shown() {
    let (mut runtime, second) = phrase(&["干"], &["燥"]);
    let held = select(&mut runtime, "干");
    assert_eq!(held.view.phrase_prefix, "干");
    runtime.engine.words = second;
    runtime.refresh().unwrap();
    assert_unconverted_commit(&select(&mut runtime, "燥"), "干燥");

    let (mut runtime, second) = phrase(&["干"], &["丑"]);
    select(&mut runtime, "幹");
    runtime.engine.words = second;
    runtime.refresh().unwrap();
    assert_unconverted_commit(&select(&mut runtime, "丑"), "幹丑");
}

#[test]
fn a_retracted_segment_takes_its_spelling_with_it() {
    let (mut runtime, _) = phrase(&["干"], &[]);
    runtime.engine.consumes = vec![3, 2];
    runtime.set_backspace_reverts_selection(true);
    select(&mut runtime, "干");
    let retreated = runtime
        .dispatch(Action::Command(Command::Backspace))
        .unwrap();
    assert_eq!(retreated.view.phrase_prefix, "");
    let held = select(&mut runtime, "乾");
    assert_eq!(held.view.phrase_prefix, "乾");
}

fn wubi(code: &str, words: &[&str], scheme: u8) -> Runtime<SpellEngine> {
    let mut engine = SpellEngine::new(words);
    engine.scheme = scheme;
    engine.codes = vec![code.to_owned(); words.len()];
    composing(engine, true, TraditionalVariant::Standard)
}

#[test]
fn wubi_codes_that_spell_the_plain_form_keep_it_first() {
    let scheme = msime_engine::SchemeType::Wubi as u8;
    for (code, word, expected) in [
        ("gf", "于", ["于", "於"]),
        ("gfk", "于", ["于", "於"]),
        ("wtu", "余", ["余", "餘"]),
        ("wgs", "余", ["余", "餘"]),
        ("wgsu", "余", ["余", "餘"]),
    ] {
        let mut runtime = wubi(code, &[word], scheme);
        assert_eq!(texts(&runtime), expected, "{code}");
        let transition = runtime.dispatch(Action::SelectHighlighted).unwrap();
        assert_unconverted_commit(&transition, word);
    }
    assert_eq!(texts(&wubi("ywu", &["于"], scheme)), ["於", "于"]);
    assert_eq!(texts(&wubi("gf", &["于"], 0)), ["於", "于"]);
}

#[test]
fn switching_the_character_set_keeps_the_highlight_on_the_same_base_word() {
    let mut runtime = standard(&["丑", "因为", "人"]);
    for _ in 0..3 {
        runtime.dispatch(Action::NextCandidate).unwrap();
    }
    let highlighted = |runtime: &Runtime<SpellEngine>| {
        runtime
            .view()
            .candidates
            .into_iter()
            .find(|candidate| candidate.highlighted)
            .unwrap()
    };
    assert_eq!(highlighted(&runtime).text, "因為");
    let before = runtime.view();
    runtime.set_multilingual_output(false, TraditionalVariant::Standard);
    assert_eq!(highlighted(&runtime).text, "因为");
    assert!(runtime.view().generation > before.generation);
    assert!(matches!(
        runtime.dispatch(Action::Select(before.candidates[0].id)),
        Err(RuntimeError::StaleCandidate)
    ));
    runtime.set_multilingual_output(true, TraditionalVariant::Standard);
    assert_eq!(highlighted(&runtime).text, "因爲");
    runtime.set_multilingual_output(true, TraditionalVariant::Taiwan);
    assert_eq!(highlighted(&runtime).text, "因為");
}

#[test]
fn a_host_that_did_not_declare_sees_exactly_the_old_view_and_commit() {
    let run = |declared: bool, traditional: bool| {
        let mut runtime = Runtime::new(SpellEngine::new(&["丑", "干燥", "乾燥"]), 9).unwrap();
        runtime.set_traditional_spellings(declared);
        runtime.set_multilingual_output(traditional, TraditionalVariant::Standard);
        runtime.focus(true).unwrap();
        type_keys(&mut runtime, "ab");
        let mut view = serde_json::to_value(runtime.view()).unwrap();
        view["session"] = 0.into();
        for candidate in view["candidates"].as_array_mut().unwrap() {
            candidate["id"]["session"] = 0.into();
        }
        let transition = runtime.dispatch(Action::SelectHighlighted).unwrap();
        (
            view,
            transition.commit,
            transition.commit_context.unwrap().script_conversion,
        )
    };
    let old = run(false, false);
    assert_eq!(run(false, true), old);
    assert_eq!(run(true, false), old);
    assert_eq!(old.1.as_deref(), Some("丑"));
    assert!(old.2);
    assert!(old.0["candidates"][0].get("base_text").is_none());
}

#[test]
fn guessed_and_online_rows_list_only_the_first_spelling_and_other_rows_stay_as_they_were() {
    let mut engine = SpellEngine::new(&["丑", "才", "台", "因为", "干"]);
    engine.sources = vec![8, 6, 4, 2, 0];
    let runtime = composing(engine, true, TraditionalVariant::Standard);
    let rows: Vec<_> = runtime
        .view()
        .candidates
        .into_iter()
        .map(|candidate| (candidate.text, candidate.base_text.is_some()))
        .collect();
    let expected = [
        ("醜", true),
        ("才", false),
        ("台", false),
        ("因爲", true),
        ("幹", true),
        ("乾", true),
        ("干", true),
        ("榦", true),
    ];
    for (text, converted) in expected {
        assert!(
            rows.contains(&(text.to_owned(), converted)),
            "{text} {rows:?}"
        );
    }
    assert_eq!(rows.len(), expected.len());
}

#[test]
fn radical_lookup_rows_are_left_to_the_host() {
    let mut engine = SpellEngine::new(&["丑"]);
    engine.local_mode = "chaizi".into();
    let runtime = composing(engine, true, TraditionalVariant::Standard);
    assert_eq!(texts(&runtime), ["丑"]);
    assert_eq!(bases(&runtime), [None]);
}

#[test]
fn maintenance_on_any_spelling_names_the_base_row_and_a_fixed_row_keeps_its_group() {
    let mut engine = SpellEngine::new(&["人", "丑"]);
    engine.positions = vec![0, 2];
    let calls = engine.calls.clone();
    let mut runtime = composing(engine, true, TraditionalVariant::Standard);
    let view = runtime.view();
    assert_eq!(
        view.candidates
            .iter()
            .map(|c| c.fixed_position)
            .collect::<Vec<_>>(),
        [0, 2, 2]
    );
    let id = view.candidates[2].id;
    runtime.dispatch(Action::PinCandidate(id)).unwrap();
    let id = runtime.view().candidates[2].id;
    runtime.dispatch(Action::RemoveCandidate(id)).unwrap();
    let id = runtime.view().candidates[2].id;
    runtime
        .dispatch(Action::FixCandidatePosition(id, 1))
        .unwrap();
    assert_eq!(*calls.borrow(), [("pin", 1), ("remove", 1), ("fix", 1)]);
}

#[test]
fn translations_are_asked_and_answered_by_the_base_word() {
    let mut runtime = standard(&["丑", "人"]);
    runtime.dispatch(Action::NextCandidate).unwrap();
    let query = runtime.translation_candidates().unwrap();
    assert_eq!(
        query
            .candidates
            .iter()
            .map(|c| c.text.as_str())
            .collect::<Vec<_>>(),
        ["丑", "人"]
    );
    assert_eq!(query.highlighted, Some(0));
    assert!(runtime.apply_translation_answers(
        query.generation,
        [("丑".to_owned(), "ugly".to_owned(), true)]
    ));
    assert_eq!(
        runtime
            .view()
            .candidates
            .iter()
            .map(|c| c.translation.as_deref())
            .collect::<Vec<_>>(),
        [Some("ugly"), Some("ugly"), None]
    );
}

#[test]
fn expanding_the_held_back_tail_lists_it_with_its_spellings() {
    let mut engine = SpellEngine::new(&["丑"]);
    engine.withheld = vec!["才".into()];
    let mut runtime = composing(engine, true, TraditionalVariant::Standard);
    let all = runtime.all_candidates();
    assert_eq!(
        all.candidates
            .iter()
            .map(|c| c.text.as_str())
            .collect::<Vec<_>>(),
        ["醜", "丑", "才", "纔"]
    );
    let range = runtime.candidate_range(1, 2);
    assert_eq!(range.total, 4);
    assert_eq!(
        range
            .candidates
            .iter()
            .map(|c| c.text.as_str())
            .collect::<Vec<_>>(),
        ["丑", "才"]
    );
    let id = all.candidates[3].id;
    let id = CandidateId {
        generation: runtime.generation(),
        ..id
    };
    let transition = runtime.dispatch(Action::SelectAnyCandidate(id)).unwrap();
    assert_unconverted_commit(&transition, "纔");
}

#[cfg(any(
    target_os = "macos",
    target_os = "windows",
    all(target_os = "linux", not(target_env = "ohos"))
))]
#[test]
fn plugin_reorders_and_inserted_rows_keep_their_seats_through_expansion() {
    struct Reverse;
    impl CandidateTransform for Reverse {
        fn transform(
            &mut self,
            window: &[TransformRow<'_>],
            _local_mode: &str,
            out: &mut Vec<CandidateOps>,
        ) {
            out.push(CandidateOps {
                order: (0..window.len() as u32).rev().collect(),
                annotations: vec![(0, "first".into())],
                inserts: vec![InsertedRow {
                    position: 1,
                    text: "插件".into(),
                    note: String::new(),
                }],
                ..CandidateOps::default()
            });
        }
    }
    let engine = SpellEngine::new(&["人", "丑"]);
    let calls = engine.calls.clone();
    let mut runtime = Runtime::new(engine, 9).unwrap();
    runtime.set_traditional_spellings(true);
    runtime.set_multilingual_output(true, TraditionalVariant::Standard);
    runtime.set_candidate_transform(Some(Box::new(Reverse)));
    runtime.focus(true).unwrap();
    type_keys(&mut runtime, "ab");
    assert_eq!(texts(&runtime), ["醜", "丑", "插件", "人"]);
    let notes: Vec<_> = runtime
        .view()
        .candidates
        .into_iter()
        .map(|c| c.script_annotation)
        .collect();
    assert_eq!(notes[2], None);
    assert_eq!(notes[3].as_deref(), Some("first"));
    runtime.set_multilingual_output(false, TraditionalVariant::Standard);
    runtime.set_multilingual_output(true, TraditionalVariant::Standard);
    assert_eq!(texts(&runtime), ["醜", "丑", "插件", "人"]);
    assert_unconverted_commit(&select(&mut runtime, "丑"), "丑");
    assert_eq!(*calls.borrow(), [("select", 1)]);
}

#[test]
fn a_refresh_that_changes_nothing_keeps_the_view_identity() {
    let mut runtime = standard(&["丑", "人"]);
    let shown = runtime.view();
    let epoch = runtime.candidates_epoch();
    runtime.refresh().unwrap();
    assert_eq!(runtime.candidates_epoch(), epoch);
    assert_eq!(texts(&runtime), ["醜", "丑", "人"]);
    assert_eq!(runtime.generation(), shown.generation);
}

#[test]
fn a_cloud_row_arriving_keeps_the_highlight_on_the_second_spelling() {
    let mut runtime = standard(&["丑", "人"]);
    runtime.dispatch(Action::NextCandidate).unwrap();
    runtime.engine.words.push("才".into());
    runtime.engine.sources = vec![0, 0, 2];
    runtime.refresh().unwrap();
    let transition = runtime.dispatch(Action::SelectHighlighted).unwrap();
    assert_unconverted_commit(&transition, "丑");
}

#[test]
fn leaving_the_field_commits_the_held_segment_as_it_was_shown() {
    let (mut runtime, _) = phrase(&["干"], &[]);
    select(&mut runtime, "干");
    let blurred = runtime.focus(false).unwrap();
    assert_unconverted_commit(&blurred, "干");
}

#[test]
fn an_edge_character_of_a_row_without_spellings_comes_from_the_whole_word() {
    let mut engine = SpellEngine::new(&["头发"]);
    engine.sources = vec![5];
    let mut runtime = composing(engine, true, TraditionalVariant::Standard);
    assert_eq!(bases(&runtime), [None]);
    let id = runtime.view().candidates[0].id;
    let transition = runtime
        .dispatch(Action::SelectEdge(id, CandidateEdge::LastHan))
        .unwrap();
    assert_unconverted_commit(&transition, "髮");
}

#[test]
fn the_chosen_spelling_lands_after_an_identical_fixed_segment() {
    let mut engine = SpellEngine::new(&["才"]);
    engine.fixed_segment = "才".into();
    let mut runtime = composing(engine, true, TraditionalVariant::Standard);
    assert_unconverted_commit(&select(&mut runtime, "才纔"), "才纔");
}

#[test]
fn whole_sentence_conversion_lists_no_extra_spellings() {
    let mut engine = SpellEngine::new(&["丑"]);
    engine.conversion = "丑".into();
    let runtime = composing(engine, true, TraditionalVariant::Standard);
    assert_eq!(bases(&runtime), [None]);
    assert_eq!(runtime.view().candidates.len(), 1);
}

#[test]
fn a_mixed_language_row_keeps_the_spelling_of_the_held_segment() {
    let (mut runtime, _) = phrase(&["才"], &[]);
    select(&mut runtime, "纔");
    runtime.engine.words = vec!["中d".into()];
    runtime.engine.codes = vec!["cd".into()];
    runtime.engine.sources = vec![18];
    runtime.engine.multilingual = Some(Conversion {
        segments: vec![
            Segment {
                input: 0..1,
                text: "中".into(),
                language: Language::Chinese,
            },
            Segment {
                input: 1..2,
                text: "d".into(),
                language: Language::English,
            },
        ],
        chinese_complete: false,
        advantage: -1,
    });
    runtime.refresh().unwrap();
    assert_unconverted_commit(&select(&mut runtime, "中d"), "纔中d");
}

#[test]
fn the_ai_row_keeps_the_last_seat_of_the_first_page() {
    let mut engine = SpellEngine::new(&["丑", "人", "好"]);
    engine.sources = vec![0, 0, 3];
    let mut runtime = Runtime::new(engine, 3).unwrap();
    runtime.set_traditional_spellings(true);
    runtime.set_multilingual_output(true, TraditionalVariant::Standard);
    runtime.focus(true).unwrap();
    type_keys(&mut runtime, "ab");
    assert_eq!(texts(&runtime), ["醜", "丑", "好"]);
    runtime.dispatch(Action::NextPage).unwrap();
    assert_eq!(texts(&runtime), ["人"]);
}
