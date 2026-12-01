//! 内置剪贴板 `/` 指令（`/jtb`、`/clip`）在输入运行时一侧的行为：
//! - 只在派发类调用、无缓存时询问 [`ClipboardCommandProvider`] 一次，旁路调用和移动高亮不重复问；
//! - 候选中展示单行截断预览（`source = 14`，`annotation = "剪贴板"`，`script_annotation = None`），
//!   两条前缀相同但尾部不同的长条目均保留并各自上屏对应完整原文；
//! - 上屏置 `plugin_row = true`、`typing_statistics = false`、`script_conversion = false`（视图亦然），
//!   记下 `facts.selection`（来源 14），不污染 `ai_context`；
//! - 失焦上屏（`Action::FinishOnFocusLoss`）原样提交用户输入（`/jtb`），不上屏剪贴板内容；
//! - 当前页不请求在线翻译与释义（`page_requests_translations() == false`）。

use super::super::*;
use super::{character, generated_mode_runtime};
use std::cell::RefCell;
use std::rc::Rc;

#[derive(Default)]
struct ClipboardMock {
    calls: Vec<String>,
    rows: Vec<ClipboardCommandRow>,
}

struct FakeClipboardProvider(Rc<RefCell<ClipboardMock>>);

impl ClipboardCommandProvider for FakeClipboardProvider {
    fn provide(&mut self, argument: &str, out: &mut Vec<ClipboardCommandRow>) {
        let mut mock = self.0.borrow_mut();
        mock.calls.push(argument.to_owned());
        out.extend(mock.rows.iter().cloned());
    }
}

fn clipboard_runtime(
    directory: &std::path::Path,
    rows: Vec<ClipboardCommandRow>,
) -> (Runtime, Rc<RefCell<ClipboardMock>>) {
    let mut runtime = generated_mode_runtime(directory);
    let mock = Rc::new(RefCell::new(ClipboardMock {
        calls: Vec::new(),
        rows,
    }));
    runtime.set_clipboard_command_provider(Some(Box::new(FakeClipboardProvider(Rc::clone(&mock)))));
    (runtime, mock)
}

fn type_text(runtime: &mut Runtime, text: &str) -> Transition {
    let mut last = None;
    for byte in text.bytes() {
        last = Some(character(runtime, byte));
    }
    last.expect("some text")
}

fn texts(view: &View) -> Vec<&str> {
    view.candidates
        .iter()
        .map(|candidate| candidate.text.as_str())
        .collect()
}

#[test]
fn clipboard_provider_panic_resets_dispatch_and_does_not_leak_into_side_calls() {
    struct PanickingProvider;
    impl ClipboardCommandProvider for PanickingProvider {
        fn provide(&mut self, _argument: &str, _out: &mut Vec<ClipboardCommandRow>) {
            panic!("synthetic clipboard provider panic");
        }
    }

    let directory = tempfile::tempdir().unwrap();
    let mut runtime = generated_mode_runtime(directory.path());
    runtime.set_clipboard_command_provider(Some(Box::new(PanickingProvider)));
    type_text(&mut runtime, "/jt");
    let outcome = std::panic::catch_unwind(std::panic::AssertUnwindSafe(|| {
        character(&mut runtime, b'b');
    }));
    assert!(outcome.is_err());
    assert!(!runtime.dispatch_live);

    let mock = Rc::new(RefCell::new(ClipboardMock::default()));
    runtime.set_clipboard_command_provider(Some(Box::new(FakeClipboardProvider(Rc::clone(&mock)))));
    runtime.all_candidates();
    assert!(mock.borrow().calls.is_empty());
    character(&mut runtime, b'f');
    assert_eq!(mock.borrow().calls, ["f"]);
    assert!(!runtime.dispatch_live);
}

/// 同一派发返回截断预览，不重复问提供者；注释写在内置格 `"剪贴板"`，脚本插件注释格为空，
/// 且 `script_annotation` 在繁简切换与否时都不带多余注释，同页不请求翻译。
#[test]
fn clipboard_rows_arrive_in_dispatch_with_builtin_annotation_and_no_translation() {
    let directory = tempfile::tempdir().unwrap();
    let shared_prefix = "x".repeat(47);
    let preview = format!("{shared_prefix}…");
    let first_full = format!("{shared_prefix} ALPHA\nSECOND");
    let second_full = format!("{shared_prefix} BETA\nTHIRD");

    let (mut runtime, mock) = clipboard_runtime(
        directory.path(),
        vec![
            ClipboardCommandRow {
                preview: preview.clone(),
                commit: first_full.clone(),
            },
            ClipboardCommandRow {
                preview: preview.clone(),
                commit: second_full.clone(),
            },
        ],
    );
    runtime.set_multilingual_output(
        true,
        msime_client_core::preferences::TraditionalVariant::Standard,
    );

    type_text(&mut runtime, "/jt");
    assert!(mock.borrow().calls.is_empty());

    let before = runtime.generation();
    let typed = character(&mut runtime, b'b');
    assert_eq!(runtime.generation(), before + 1);
    assert_eq!(mock.borrow().calls, [""]);

    let view = typed.view;
    assert_eq!(texts(&view), [preview.as_str(), preview.as_str()]);
    let plugin_source = msime_engine::CandidateSource::Plugin as u8;
    for candidate in &view.candidates {
        assert_eq!(candidate.source, plugin_source);
        assert_eq!(candidate.annotation, "剪贴板");
        assert_eq!(candidate.script_annotation, None);
    }
    assert!(!view.script_conversion);
    assert!(!runtime.page_requests_translations());

    // 导航、移动光标和旁路调用都不再问提供者。
    for action in [
        Action::NextCandidate,
        Action::PreviousCandidate,
        Action::NextPage,
        Action::Command(Command::MoveLeft),
        Action::Command(Command::MoveRight),
    ] {
        let next = runtime.dispatch(action).unwrap().view;
        assert_eq!(texts(&next), [preview.as_str(), preview.as_str()]);
    }
    runtime.all_candidates();
    let generation = runtime.generation();
    let _ = runtime.apply_translations(generation, [(preview.clone(), "translated".to_owned())]);
    assert_eq!(mock.borrow().calls.len(), 1);
    assert_eq!(texts(&runtime.view()), [preview.as_str(), preview.as_str()]);

    // 两条预览相同的长文本，选第二条必须提交第二条的完整原文。
    let candidate_id = runtime.view().candidates[1].id;
    let picked = runtime.dispatch(Action::Select(candidate_id)).unwrap();
    assert_eq!(picked.commit.as_deref(), Some(second_full.as_str()));
    let ctx = picked.commit_context.expect("commit context");
    assert!(ctx.plugin_row);
    assert!(!ctx.typing_statistics);
    assert!(!ctx.script_conversion);
    let selection = runtime.facts().selection.expect("selection fact");
    assert_eq!(selection.source, plugin_source);
    assert_eq!(selection.outcome, SelectionOutcome::Committed);

    // 换指令表清缓存后的旁路刷新也不直接问提供者，直到下一次派发。
    type_text(&mut runtime, "/jtb");
    assert_eq!(mock.borrow().calls.len(), 2);
    runtime.set_command_table(&[]).unwrap();
    assert_eq!(mock.borrow().calls.len(), 2);
    assert_eq!(texts(&runtime.view()), ["/jtb"]);
    runtime
        .dispatch(Action::Command(Command::MoveLeft))
        .unwrap();
    assert_eq!(mock.borrow().calls.len(), 3);
    assert_eq!(texts(&runtime.view()), [preview.as_str(), preview.as_str()]);
}

/// 空格（`SelectHighlighted`）、数字键与标点选词都能把完整原文（而非截断预览）送去上屏，
/// 且上屏内容绝不进入 `ai_context`。
#[test]
fn space_digit_punctuation_select_full_commit_and_stay_out_of_ai_context() {
    let directory = tempfile::tempdir().unwrap();
    let first_full = "ALPHA FULL TEXT\nline 2";
    let second_full = "BETA FULL TEXT\nline 2";
    let (mut runtime, mock) = clipboard_runtime(
        directory.path(),
        vec![
            ClipboardCommandRow {
                preview: "ALPHA FULL TEXT line 2".to_owned(),
                commit: first_full.to_owned(),
            },
            ClipboardCommandRow {
                preview: "BETA FULL TEXT line 2".to_owned(),
                commit: second_full.to_owned(),
            },
        ],
    );

    // 先打一个内置 `/rq` 作为 `ai_context` 对照基准。
    type_text(&mut runtime, "/rq");
    let date = runtime.dispatch(Action::SelectHighlighted).unwrap();
    let date_commit = date.commit.expect("date");
    assert!(runtime.ai_context.ends_with(&date_commit));
    let ai_before = runtime.ai_context.clone();

    // 1. 空格 / SelectHighlighted 选首项。
    type_text(&mut runtime, "/clip");
    assert_eq!(mock.borrow().calls, [""]);
    let picked_space = runtime.dispatch(Action::SelectHighlighted).unwrap();
    assert_eq!(picked_space.commit.as_deref(), Some(first_full));
    assert_eq!(runtime.ai_context, ai_before);

    // 2. 下移高亮后用 Finish（或 Select(id)）选次项，并用过滤参数（每打一个字母询问一次提供者）。
    type_text(&mut runtime, "/jtbfoo");
    assert_eq!(mock.borrow().calls, ["", "", "f", "fo", "foo"]);
    runtime.dispatch(Action::NextCandidate).unwrap();
    let picked_second = runtime.dispatch(Action::SelectHighlighted).unwrap();
    assert_eq!(picked_second.commit.as_deref(), Some(second_full));
    assert!(picked_second.commit_context.expect("ctx").plugin_row);
    assert_eq!(runtime.ai_context, ai_before);

    // 3. 标点结束上屏首项原文加标点。
    type_text(&mut runtime, "/jtb");
    let picked_punct = runtime.dispatch(Action::Punctuation(b',')).unwrap();
    assert!(
        picked_punct
            .commit
            .as_deref()
            .is_some_and(|commit| commit.starts_with(first_full) && commit != first_full),
        "{picked_punct:?}"
    );
    assert!(picked_punct.commit_context.expect("ctx").plugin_row);
    assert_eq!(runtime.ai_context, ai_before);
}

/// 失焦自动上屏（`Action::FinishOnFocusLoss`）原样提交用户键入的 `/jtb`，不误提交剪贴板内容。
#[test]
fn focus_loss_commits_typed_command_instead_of_clipboard_row() {
    let directory = tempfile::tempdir().unwrap();
    let (mut runtime, _mock) = clipboard_runtime(
        directory.path(),
        vec![ClipboardCommandRow {
            preview: "SECRET".to_owned(),
            commit: "SECRET\nLINE2".to_owned(),
        }],
    );
    type_text(&mut runtime, "/jtb");
    let lost = runtime.dispatch(Action::FinishOnFocusLoss).unwrap();
    assert_eq!(lost.commit.as_deref(), Some("/jtb"));
    assert!(!lost.commit_context.expect("ctx").plugin_row);
    assert_eq!(lost.view.local_mode, "none");

    // 显式 Finish（如回车/完成提交）仍按选择高亮行提交完整剪贴板原文。
    type_text(&mut runtime, "/jtb");
    let finished = runtime.dispatch(Action::Finish).unwrap();
    assert_eq!(finished.commit.as_deref(), Some("SECRET\nLINE2"));
    assert!(finished.commit_context.expect("ctx").plugin_row);
}
