//! 将运行时的值投影到冻结的 C 布局；字符串留在句柄里，到下一次 owner 调用才失效。
use super::InputState;
use crate::abi::{
    msime_engine_input_candidate_data, msime_engine_input_result, msime_engine_input_view_data,
    msime_engine_str, write_sized, Outcome,
};
use crate::*;
use msime_engine_runtime::lifecycle::{
    self, Call, CommitSample, FeedbackCue, LifecycleEvent, Sample,
};
use msime_engine_runtime::session::dispatch::Dispatched;
use msime_engine_runtime::{CharacterWidth, DispatchFacts, Transition, View};
use serde_json::{json, Value};

pub(super) fn narrow(value: usize) -> u32 {
    u32::try_from(value).unwrap_or(u32::MAX)
}
fn text(value: &str) -> msime_engine_str {
    msime_engine_str::borrow(value)
}
pub(super) fn local_mode(name: &str) -> u32 {
    match name {
        "unicode" => MSIME_ENGINE_LOCAL_MODE_UNICODE,
        "date_time" => MSIME_ENGINE_LOCAL_MODE_DATE_TIME,
        "quick_phrase" => MSIME_ENGINE_LOCAL_MODE_QUICK_PHRASE,
        "emoji" => MSIME_ENGINE_LOCAL_MODE_EMOJI,
        "kaomoji" => MSIME_ENGINE_LOCAL_MODE_KAOMOJI,
        "super_jianpin" => MSIME_ENGINE_LOCAL_MODE_SUPER_JIANPIN,
        "temporary_english" => MSIME_ENGINE_LOCAL_MODE_TEMPORARY_ENGLISH,
        "temporary_japanese" => MSIME_ENGINE_LOCAL_MODE_TEMPORARY_JAPANESE,
        "expression" => MSIME_ENGINE_LOCAL_MODE_EXPRESSION,
        "command" => MSIME_ENGINE_LOCAL_MODE_COMMAND,
        "mention" => MSIME_ENGINE_LOCAL_MODE_MENTION,
        "url" => MSIME_ENGINE_LOCAL_MODE_URL,
        "chaizi" => MSIME_ENGINE_LOCAL_MODE_CHAIZI,
        "symbol" => MSIME_ENGINE_LOCAL_MODE_SYMBOL,
        _ => MSIME_ENGINE_LOCAL_MODE_NONE,
    }
}
fn flags(view: &View) -> u32 {
    let values = [
        view.prediction,
        view.requires_candidate_selection,
        view.chinese_text,
        view.script_conversion,
        view.nine_key,
        view.grid_composing,
        view.dedicated_english,
        view.focused,
        view.candidate_list_open,
        view.caret_edit_suffix,
        view.character_width == CharacterWidth::Fullwidth,
        view.microsoft_shuangpin,
        view.answered_by_pinyin_fallback,
        view.grid_helpcode_available,
        view.nine_key_single_character,
    ];
    values
        .into_iter()
        .enumerate()
        .fold(0, |bits, (bit, set)| bits | (u32::from(set) << bit))
}

/// 调用方先校验输出大小，这里仅在结果已经驻留句柄后借出字符串。
pub(super) unsafe fn view(
    state: &mut InputState,
    output: *mut msime_engine_input_view_data,
) -> Outcome {
    let v = state.view();
    let value = msime_engine_input_view_data {
        struct_size: 0,
        flags: flags(v),
        generation: v.generation,
        scheme: u32::from(v.scheme),
        local_mode: local_mode(&v.local_mode),
        key_grid: match v.key_grid {
            "nine_key" => 1,
            "fourteen_key" => 2,
            "nine_key_shuangpin" => 3,
            "eighteen_key" => 4,
            _ => 0,
        },
        caret_byte: narrow(v.caret_position),
        preedit_caret: narrow(v.preedit_caret),
        conversion_focus_start: narrow(v.conversion_focus_start),
        conversion_focus_end: narrow(v.conversion_focus_end),
        page: narrow(v.page),
        page_size: narrow(v.page_size),
        page_count: narrow(v.page_count),
        candidate_count: narrow(v.candidates.len()),
        highlighted: v
            .candidates
            .iter()
            .position(|c| c.highlighted)
            .map_or(MSIME_ENGINE_NO_ROW, narrow),
        preedit: text(&v.preedit),
        editing_text: text(&v.editing_text),
        phrase_prefix: text(&v.phrase_prefix),
        reading: text(&v.reading),
        display_reading: text(&v.display_reading),
        conversion: text(&v.conversion),
        caret_edit_prefix: text(&v.caret_edit_prefix),
        spelling_symbols: text(&v.spelling_symbols),
        nine_key_reading: text(&v.nine_key_reading),
        nine_key_strokes: text(&v.nine_key_strokes),
        grid_helpcode_display: text(&v.grid_helpcode_display),
    };
    // SAFETY: 入口保证输出结构体有效。
    unsafe { write_sized(output, value, "view") }
}

pub(super) unsafe fn candidate(
    state: &mut InputState,
    row: u32,
    output: *mut msime_engine_input_candidate_data,
) -> Outcome {
    let c = state
        .view()
        .candidates
        .get(row as usize)
        .ok_or_else(|| crate::abi::Failure::invalid("candidate row is out of range"))?;
    #[cfg(any(
        target_os = "macos",
        target_os = "windows",
        all(target_os = "linux", not(target_env = "ohos"))
    ))]
    let script_annotation = c.script_annotation.as_deref().unwrap_or_default();
    #[cfg(not(any(
        target_os = "macos",
        target_os = "windows",
        all(target_os = "linux", not(target_env = "ohos"))
    )))]
    let script_annotation = "";
    let value = msime_engine_input_candidate_data {
        struct_size: 0,
        flags: u32::from(c.highlighted)
            | (u32::from(c.corrected) << 1)
            | (u32::from(c.confident_correction) << 2)
            | (u32::from(c.translation_reserved) << 3),
        generation: c.id.generation,
        row,
        seat: narrow(c.id.index),
        source: u32::from(c.source),
        fixed_position: u32::from(c.fixed_position),
        text: text(&c.text),
        code: text(&c.code),
        annotation: text(&c.annotation),
        translation: text(c.translation.as_deref().unwrap_or_default()),
        script_annotation: text(script_annotation),
    };
    // SAFETY: 入口保证输出结构体有效。
    unsafe { write_sized(output, value, "candidate") }
}

#[derive(Clone, Copy, PartialEq, Eq)]
pub(crate) struct Stamp {
    generation: u64,
    sample: Sample,
}
impl Stamp {
    pub(crate) fn of(state: &InputState) -> Self {
        let runtime = &state.session.input().runtime;
        Self {
            generation: runtime.generation(),
            sample: Sample::of(runtime),
        }
    }
}

pub(crate) fn plain(transition: Transition, facts: DispatchFacts) -> Dispatched {
    Dispatched {
        transition,
        facts,
        selected_position: None,
        counts_as_typing: false,
        efficiency_rank: None,
        typing_effect: None,
        sound_cue: None,
    }
}

/// 上屏来源仍由生命周期核心推导；不能在 ABI 层另写一套 selection/raw/held 优先级。
fn origin(call: Call, result: &Dispatched) -> u32 {
    let mut answer = 0;
    lifecycle::derive_rest(
        call,
        Sample::default(),
        Sample::default(),
        result.facts,
        CommitSample::of(&result.transition),
        false,
        lifecycle::PageSample::default(),
        |event| {
            if let LifecycleEvent::Commit { origin, .. } = event {
                answer = origin as u32;
            }
        },
    );
    answer
}

pub(crate) unsafe fn finish(
    state: &mut InputState,
    result: Dispatched,
    call: Call,
    before: Stamp,
    answer: u32,
    output: *mut msime_engine_input_result,
) -> Outcome {
    let changed = before != Stamp::of(state);
    state.result = Some(result);
    if output.is_null() {
        return Ok(());
    }
    let result = state.result.as_ref().expect("result was stored");
    let t = &result.transition;
    let context = t.commit_context.as_ref();
    let has_commit = t.commit.is_some();
    let mut status = u32::from(t.handled)
        | (u32::from(!t.handled && !changed && !has_commit) << 1)
        | (u32::from(changed) << 2)
        | (u32::from(has_commit) << 3)
        | (u32::from(t.commit_cursor_suffix.is_some()) << 4)
        | (u32::from(has_commit && context.is_none_or(|c| c.typing_statistics)) << 5)
        | (u32::from(has_commit && context.is_some_and(|c| c.script_conversion)) << 6);
    status |= u32::from(t.diagnostic.is_some()) << 7;
    let value = msime_engine_input_result {
        struct_size: 0,
        status,
        generation: t.view.generation,
        caret: narrow(t.view.preedit_caret),
        selected_position: result.selected_position.map_or(0, narrow),
        efficiency_rank: result.efficiency_rank.map_or(0, narrow),
        tail_chars: result.facts.tail_chars,
        sound_cue: match result.sound_cue {
            Some(FeedbackCue::Key(class)) => MSIME_ENGINE_SOUND_CUE_KEY | (u32::from(class) << 8),
            Some(FeedbackCue::Commit) => MSIME_ENGINE_SOUND_CUE_COMMIT,
            None => 0,
        },
        typing_effect: result.typing_effect.unwrap_or_default(),
        commit_source: origin(call, result),
        commit_scheme: context.map_or(0, |c| u32::from(c.scheme)),
        commit_local_mode: context.map_or(0, |c| local_mode(&c.local_mode)),
        answer,
        commit: text(t.commit.as_deref().unwrap_or_default()),
        commit_cursor_suffix: text(t.commit_cursor_suffix.as_deref().unwrap_or_default()),
        preedit: text(&t.view.preedit),
        diagnostic: text(t.diagnostic.as_deref().unwrap_or_default()),
    };
    // SAFETY: 入口先检查了输出布局，字符串由 state.result 拥有。
    unsafe { write_sized(output, value, "result") }
}

/// 新的事件 JSON 只投影已由 runtime 推导的元数据，不含用户文本，也不重做事件推导。
pub(super) fn event(event: LifecycleEvent) -> Value {
    use LifecycleEvent::*;
    match event {
        FocusIn => json!({"type":"focus_in"}),
        FocusOut => json!({"type":"focus_out"}),
        TraitsChanged { traits } => json!({"type":"traits_changed","traits":traits}),
        Activated => json!({"type":"activated"}),
        Deactivated => json!({"type":"deactivated"}),
        KeyDown(key) => {
            json!({"type":"key_down","class":key.class,"pointer":key.pointer,"repeat":key.repeat,"passthrough":key.passthrough})
        }
        Input { class, local_mode } => {
            json!({"type":"input","class":class as u8,"local_mode":local_mode as u8})
        }
        SelectionRetracted(how) => json!({"type":"selection_retracted","how":how as u8}),
        CandidateSelected(fact) => {
            json!({"type":"candidate_selected","seat":fact.seat,"source":fact.source,"how":fact.how as u8,"outcome":fact.outcome as u8})
        }
        BeforeCommit {
            origin,
            body_chars,
            tail_chars,
            rewritable,
        } => {
            json!({"type":"before_commit","origin":origin as u8,"body_chars":body_chars,"tail_chars":tail_chars,"rewritable":rewritable})
        }
        Commit {
            origin,
            chars,
            rewritten,
            continues,
            generated,
        } => {
            json!({"type":"commit","origin":origin as u8,"chars":chars,"rewritten":rewritten,"continues":continues,"generated":generated})
        }
        CompositionEnd(reason) => json!({"type":"composition_end","reason":reason as u8}),
        CompositionStart => json!({"type":"composition_start"}),
        CompositionUpdate => json!({"type":"composition_update"}),
        CandidatesShown {
            count,
            page,
            highlighted,
        } => json!({"type":"candidates_shown","count":count,"page":page,"highlighted":highlighted}),
        CandidatesHidden(reason) => json!({"type":"candidates_hidden","reason":reason as u8}),
        SessionEnd => json!({"type":"session_end"}),
    }
}
