//! G1 和已冻结的 G2 子集入口；动作及生命周期规则全部交给 engine-runtime。
use super::{handles, output, with_input, InputState};
use crate::abi::{check_output, input_str, read_sized, write_owned, Failure, Outcome};
use crate::*;
use msime_engine_runtime::lifecycle::{Call, InputClass};
use msime_engine_runtime::session::{actions, standalone::HOST_JSON_LIMIT};
use msime_engine_runtime::{Action, CandidateId, GlideKeyboard, GlidePoint, Transition};
use output::Stamp;
use serde::Deserialize;
use std::ffi::c_char;

fn failed(error: String) -> Failure {
    Failure::new(MSIME_ENGINE_FAILED, error)
}
fn unsupported(what: &'static str) -> Failure {
    Failure::new(MSIME_ENGINE_UNSUPPORTED, what)
}
fn boolean(value: i64) -> Outcome<bool> {
    match value {
        0 => Ok(false),
        1 => Ok(true),
        _ => Err(Failure::invalid("boolean mode requires 0 or 1")),
    }
}

unsafe fn dispatch(
    state: &mut InputState,
    action: Action,
    class: Option<InputClass>,
    result: *mut msime_engine_input_result,
) -> Outcome {
    // SAFETY: 入口的输出指针约定。
    unsafe { check_output(result, "result") }?;
    let before = Stamp::of(state);
    let call = Call::Dispatch(InputClass::of(&action, class));
    let dispatched = state.session.dispatch(action, class).map_err(failed)?;
    // SAFETY: 已核对输出布局。
    unsafe { output::finish(state, dispatched, call, before, 0, result) }
}

fn unchanged(state: &InputState) -> Transition {
    Transition {
        handled: false,
        commit: None,
        commit_cursor_suffix: None,
        commit_context: None,
        diagnostic: None,
        view: state.session.input().runtime.view(),
    }
}

/// 更新偏好；NULL 且长度为零时重读创建时指定的偏好目录。
///
/// # Safety
/// 句柄有效，非空的 `doc` 至少有 `len` 个可读字节。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_input_reload(
    input: *mut msime_engine_input,
    doc: *const c_char,
    len: usize,
) -> i32 {
    with_input(input, |state| {
        if len > HOST_JSON_LIMIT {
            return Err(Failure::invalid("preferences exceed their byte limit"));
        }
        // SAFETY: 调用方保证缓冲区长度；NULL+非零长度在 helper 拒绝。
        let text = unsafe { input_str(doc, len, "preferences") }?;
        state
            .session
            .reload((!doc.is_null()).then_some(text.as_bytes()))
            .map_err(handles::standalone_failure)?;
        Ok(())
    })
}

/// 按冻结的种类派发一个键；CHAR/TOUCH 的非 ASCII Unicode 标量在 P1 返回 UNSUPPORTED。
///
/// # Safety
/// 句柄有效，`key` 和可选 `result` 满足其 `struct_size` 声明的读写范围。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_input_key(
    input: *mut msime_engine_input,
    key: *const msime_engine_key_event,
    result: *mut msime_engine_input_result,
) -> i32 {
    with_input(input, |state| {
        // SAFETY: 调用方的结构体布局约定。
        let key = unsafe { read_sized(key, "key") }?;
        unsafe { check_output(result, "result") }?;
        if key.modifiers & !MSIME_ENGINE_INPUT_KEY_SHIFT != 0 {
            return Err(unsupported("unknown key modifier"));
        }
        if key.kind == MSIME_ENGINE_INPUT_KEY_PRESS {
            let before = Stamp::of(state);
            state.session.input_mut().set_caps_lock(key.caps_lock != 0);
            let effect = state.session.lifecycle_key(key.press);
            let mut value = output::plain(unchanged(state), Default::default());
            value.typing_effect = Some(effect);
            value.sound_cue = state
                .session
                .input()
                .lifecycle
                .as_deref()
                .and_then(|lifecycle| lifecycle.sound_cue());
            // SAFETY: 输出布局已核对。
            return unsafe { output::finish(state, value, Call::SideChannel, before, 0, result) };
        }
        if !matches!(
            key.kind,
            MSIME_ENGINE_INPUT_KEY_CHAR
                | MSIME_ENGINE_INPUT_KEY_PUNCT
                | MSIME_ENGINE_INPUT_KEY_PUNCT_ASCII
                | MSIME_ENGINE_INPUT_KEY_TOUCH
        ) {
            return Err(unsupported("unknown input key kind"));
        }
        if char::from_u32(key.codepoint).is_none() {
            return Err(Failure::invalid("codepoint is not a Unicode scalar"));
        }
        let ascii = u8::try_from(key.codepoint)
            .ok()
            .filter(u8::is_ascii)
            .ok_or_else(|| unsupported("non-ASCII input actions are not supported in P1"))?;
        // 先拒绝无效参数，再报告这一键的 Caps 状态；上下文标点换算本身也读取 Caps，不能等 action 建好之后才更新。
        let preceding = if key.kind == MSIME_ENGINE_INPUT_KEY_PUNCT {
            actions::punctuation_preceding(ascii, key.context_before).map_err(Failure::invalid)?
        } else {
            None
        };
        if key.kind == MSIME_ENGINE_INPUT_KEY_PUNCT_ASCII && !ascii.is_ascii_punctuation() {
            return Err(Failure::invalid("invalid punctuation"));
        }
        state.session.input_mut().set_caps_lock(key.caps_lock != 0);
        let action = match key.kind {
            MSIME_ENGINE_INPUT_KEY_CHAR | MSIME_ENGINE_INPUT_KEY_TOUCH => {
                actions::character(ascii, key.modifiers & MSIME_ENGINE_INPUT_KEY_SHIFT != 0)
            }
            MSIME_ENGINE_INPUT_KEY_PUNCT => {
                if key.context_before == 0 {
                    actions::punctuation(ascii)
                } else {
                    state
                        .session
                        .input()
                        .punctuation_with_context(ascii, preceding)
                }
            }
            MSIME_ENGINE_INPUT_KEY_PUNCT_ASCII => actions::punctuation_ascii(ascii),
            _ => unreachable!(),
        };
        if key.kind == MSIME_ENGINE_INPUT_KEY_TOUCH {
            state
                .session
                .input_mut()
                .begin_key_touch(ascii, key.geometry_id, key.x, key.y);
        }
        // SAFETY: 输出布局已核对；触点无论派发成功与否都要清掉。
        let outcome = unsafe { dispatch(state, action, None, result) };
        if key.kind == MSIME_ENGINE_INPUT_KEY_TOUCH {
            state.session.input_mut().end_key_touch();
        }
        outcome
    })
}

/// 派发宿主命令编号；它与 v1 核心层命令编号是两套编号。
///
/// # Safety
/// 句柄有效，可选输出满足结构体布局约定。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_input_command(
    input: *mut msime_engine_input,
    command: u32,
    result: *mut msime_engine_input_result,
) -> i32 {
    with_input(input, |state| {
        let (action, class) =
            actions::command(command).ok_or_else(|| unsupported("unknown input command"))?;
        // SAFETY: 调用方的输出约定。
        unsafe { dispatch(state, action, class, result) }
    })
}

/// 在指定候选代次上选择、编辑或固定排位。
///
/// # Safety
/// 句柄有效，可选输出满足结构体布局约定。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_input_select(
    input: *mut msime_engine_input,
    generation: u64,
    index: u32,
    op: u32,
    position: i32,
    result: *mut msime_engine_input_result,
) -> i32 {
    with_input(input, |state| {
        state.revision(generation)?;
        let handle = state.session.handle();
        let index = index as usize;
        let action = match op {
            MSIME_ENGINE_SELECT => actions::select(handle, generation, index),
            MSIME_ENGINE_SELECT_ANY => actions::select_any_candidate(handle, generation, index),
            MSIME_ENGINE_SELECT_PIN => actions::pin_candidate(handle, generation, index),
            MSIME_ENGINE_SELECT_REMOVE => actions::remove_candidate(handle, generation, index),
            MSIME_ENGINE_SELECT_FIX_POSITION => actions::fix_candidate_position(
                handle,
                generation,
                index,
                u8::try_from(position)
                    .map_err(|_| Failure::invalid("invalid candidate position"))?,
            )
            .map_err(Failure::invalid)?,
            MSIME_ENGINE_SELECT_CLEAR_POSITION => {
                actions::clear_candidate_position(handle, generation, index)
            }
            _ => return Err(unsupported("unknown selection operation")),
        };
        // SAFETY: 调用方的输出约定。
        unsafe { dispatch(state, action, None, result) }
    })
}

/// 以词定字，选择指定候选的首字或尾字。
///
/// # Safety
/// 句柄有效，可选输出满足结构体布局约定。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_input_select_edge(
    input: *mut msime_engine_input,
    generation: u64,
    index: u32,
    edge: u32,
    result: *mut msime_engine_input_result,
) -> i32 {
    with_input(input, |state| {
        state.revision(generation)?;
        let edge = match edge {
            MSIME_ENGINE_EDGE_FIRST_HAN => msime_engine::CandidateEdge::FirstHan,
            MSIME_ENGINE_EDGE_LAST_HAN => msime_engine::CandidateEdge::LastHan,
            _ => return Err(unsupported("unknown candidate edge")),
        };
        let id = CandidateId {
            session: state.session.handle(),
            generation,
            index: index as usize,
        };
        // SAFETY: 调用方的输出约定。
        unsafe { dispatch(state, Action::SelectEdge(id, edge), None, result) }
    })
}

/// 借出当前热路径视图；下一次 owner 调用作废其中的字符串。
///
/// # Safety
/// 句柄有效，输出结构体满足布局约定。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_input_view(
    input: *mut msime_engine_input,
    view: *mut msime_engine_input_view_data,
) -> i32 {
    with_input(input, |state| unsafe { output::view(state, view) })
}

/// 按页内行号借出候选，seat 才是选择函数所需的整代座位。
///
/// # Safety
/// 句柄有效，输出结构体满足布局约定。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_input_candidate(
    input: *mut msime_engine_input,
    generation: u64,
    row: u32,
    candidate: *mut msime_engine_input_candidate_data,
) -> i32 {
    with_input(input, |state| {
        state.revision(generation)?;
        unsafe { output::candidate(state, row, candidate) }
    })
}

/// 序列化 runtime 的 view_value，与 msime_client_view 使用相同的 Value 和 serde_json 序列化器。
///
/// # Safety
/// 句柄有效，`json` 非空时可写一个字符串指针。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_input_view_json(
    input: *mut msime_engine_input,
    json: *mut *mut c_char,
) -> i32 {
    with_input(input, |state| {
        if json.is_null() {
            return Err(Failure::null("json"));
        }
        unsafe { json.write(std::ptr::null_mut()) };
        let value = state.session.input().view_value().map_err(failed)?;
        let text = serde_json::to_string(&value)
            .map_err(|error| Failure::new(MSIME_ENGINE_FAILED, error.to_string()))?;
        unsafe { write_owned(json, text) };
        Ok(())
    })
}

/// count=0 取完整候选，否则取指定范围；范围操作可能释放暂扣尾部并更换代次。
///
/// # Safety
/// 句柄有效，`json` 非空时可写一个字符串指针。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_input_candidates_json(
    input: *mut msime_engine_input,
    start: u32,
    count: u32,
    json: *mut *mut c_char,
) -> i32 {
    with_input(input, |state| {
        if json.is_null() {
            return Err(Failure::null("json"));
        }
        unsafe { json.write(std::ptr::null_mut()) };
        let value = if count == 0 {
            state.session.input_mut().all_candidates_value()
        } else {
            state
                .session
                .input_mut()
                .candidate_range_value(start as usize, count as usize)
        }
        .map_err(failed)?;
        let text = serde_json::to_string(&value)
            .map_err(|error| Failure::new(MSIME_ENGINE_FAILED, error.to_string()))?;
        unsafe { write_owned(json, text) };
        Ok(())
    })
}

/// 设置临时会话模式；applied 可为 NULL，否则接收实际启用的位或数值。
///
/// # Safety
/// 句柄有效，非空的 applied 可写一个 i64。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_input_set_mode(
    input: *mut msime_engine_input,
    mode: u32,
    value: i64,
    applied: *mut i64,
) -> i32 {
    with_input(input, |state| {
        let answer = match mode {
            MSIME_ENGINE_INPUT_MODE_CHINESE_PUNCT => {
                state
                    .session
                    .set_chinese_punctuation(boolean(value)?)
                    .map_err(failed)?;
                value
            }
            MSIME_ENGINE_INPUT_MODE_PAIRED_PUNCT => {
                state
                    .session
                    .input_mut()
                    .set_paired_punctuation(boolean(value)?)
                    .map_err(failed)?;
                value
            }
            MSIME_ENGINE_INPUT_MODE_PUNCT_LOCK => {
                let lock = u8::try_from(value)
                    .ok()
                    .filter(|v| *v <= 2)
                    .ok_or_else(|| Failure::invalid("invalid punctuation lock"))?;
                state.session.set_punctuation_lock(lock).map_err(failed)?;
                value
            }
            MSIME_ENGINE_INPUT_MODE_ENGLISH => {
                state
                    .session
                    .set_english_mode(boolean(value)?)
                    .map_err(failed)?;
                value
            }
            MSIME_ENGINE_INPUT_MODE_WIDTH => {
                state
                    .session
                    .input_mut()
                    .set_character_width(boolean(value)?);
                value
            }
            MSIME_ENGINE_INPUT_MODE_MULTILINGUAL => {
                state
                    .session
                    .input_mut()
                    .set_multilingual_output(boolean(value)?);
                value
            }
            MSIME_ENGINE_INPUT_MODE_NINE_KEY => {
                state
                    .session
                    .input_mut()
                    .set_nine_key_mode(boolean(value)?)
                    .map_err(failed)?;
                value
            }
            MSIME_ENGINE_INPUT_MODE_KEY_GRID => {
                let grid = u8::try_from(value)
                    .ok()
                    .filter(|v| *v <= 5)
                    .ok_or_else(|| Failure::invalid("invalid key grid"))?;
                state
                    .session
                    .input_mut()
                    .set_key_grid(grid)
                    .map_err(failed)?;
                value
            }
            MSIME_ENGINE_INPUT_MODE_CAPS_LOCK => {
                state.session.input_mut().set_caps_lock(boolean(value)?);
                value
            }
            MSIME_ENGINE_INPUT_MODE_PAGE_SIZE => {
                let size = u8::try_from(value)
                    .ok()
                    .filter(|v| (1..=10).contains(v))
                    .ok_or_else(|| Failure::invalid("invalid candidate page size"))?;
                state
                    .session
                    .input_mut()
                    .set_candidate_page_size(size)
                    .map_err(failed)?;
                i64::from(msime_engine_runtime::session::options::host_page_size(size))
            }
            MSIME_ENGINE_INPUT_MODE_PRIVATE_SESSION => {
                state
                    .session
                    .input_mut()
                    .set_private_session(boolean(value)?)
                    .map_err(failed)?;
                value
            }
            MSIME_ENGINE_INPUT_MODE_LIFECYCLE => {
                let flags = u32::try_from(value)
                    .map_err(|_| Failure::invalid("invalid lifecycle flags"))?;
                i64::from(state.session.set_lifecycle(flags))
            }
            _ => return Err(unsupported("unknown input mode")),
        };
        if !applied.is_null() {
            unsafe { applied.write(answer) };
        }
        Ok(())
    })
}

/// 聚焦、激活或更新字段属性；不派发虚构的按键。
///
/// # Safety
/// 句柄有效，输入及可选输出满足结构体布局约定。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_input_focus(
    input: *mut msime_engine_input,
    field: *const msime_engine_field,
    result: *mut msime_engine_input_result,
) -> i32 {
    with_input(input, |state| {
        let field = unsafe { read_sized(field, "field") }?;
        unsafe { check_output(result, "result") }?;
        let before = Stamp::of(state);
        let (transition, call, answer, facts) = match field.op {
            MSIME_ENGINE_FOCUS | MSIME_ENGINE_BLUR => {
                let focus = field.op == MSIME_ENGINE_FOCUS;
                let transition = state.session.focus(focus).map_err(failed)?;
                if !focus {
                    // 生命周期已经失焦；写回失败后由显式 flush 重试，不重复投递 focus_out。
                    state.flush_scripts()?;
                }
                (
                    transition,
                    Call::Focus(focus),
                    0,
                    state.session.input().runtime.facts(),
                )
            }
            MSIME_ENGINE_ACTIVATE | MSIME_ENGINE_DEACTIVATE => {
                let active = state
                    .session
                    .lifecycle_set_active(field.op == MSIME_ENGINE_ACTIVATE);
                (
                    unchanged(state),
                    Call::SideChannel,
                    u32::from(active),
                    Default::default(),
                )
            }
            MSIME_ENGINE_TRAITS => {
                let traits = state.session.lifecycle_set_traits(field.traits);
                (
                    unchanged(state),
                    Call::SideChannel,
                    traits,
                    Default::default(),
                )
            }
            _ => return Err(unsupported("unknown focus operation")),
        };
        unsafe {
            output::finish(
                state,
                output::plain(transition, facts),
                call,
                before,
                answer,
                result,
            )
        }
    })
}

/// 经相同派发链清掉会话缓存。
///
/// # Safety
/// 句柄有效。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_input_reset_cache(input: *mut msime_engine_input) -> i32 {
    with_input(input, |state| unsafe {
        dispatch(state, Action::ResetCache, None, std::ptr::null_mut())
    })
}

/// 取走自上次以来 runtime 已推导的生命周期事件。
///
/// # Safety
/// 句柄有效，非空 json 可写一个字符串指针。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_input_take_events(
    input: *mut msime_engine_input,
    json: *mut *mut c_char,
) -> i32 {
    with_input(input, |state| {
        if json.is_null() {
            return Err(Failure::null("json"));
        }
        unsafe { json.write(std::ptr::null_mut()) };
        let events: Vec<_> = state
            .session
            .take_events()
            .into_iter()
            .map(output::event)
            .collect();
        let text = serde_json::to_string(&events)
            .map_err(|error| Failure::new(MSIME_ENGINE_FAILED, error.to_string()))?;
        unsafe { write_owned(json, text) };
        Ok(())
    })
}

/// 按本会话特效设置推进连击，包含不走 PRESS 的 COMMIT 和 DELETE 事件。
///
/// # Safety
/// 句柄有效，非空 answer 可写一个 u32。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_input_typing_effect(
    input: *mut msime_engine_input,
    event: u32,
    answer: *mut u32,
) -> i32 {
    with_input(input, |state| {
        if answer.is_null() {
            return Err(Failure::null("answer"));
        }
        if event & 0xff > 5 || event & !0x3ff != 0 {
            return Err(unsupported("unknown typing effect event"));
        }
        unsafe { answer.write(state.session.typing_effect(event)) };
        Ok(())
    })
}

/// 注册或清掉触点几何。
///
/// # Safety
/// 句柄有效，非空 json 指向 len 个可读字节。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_input_set_key_geometry(
    input: *mut msime_engine_input,
    json: *const c_char,
    len: usize,
) -> i32 {
    with_input(input, |state| {
        if len > actions::KEY_GEOMETRY_LIMIT {
            return Err(Failure::invalid("key geometry exceeds its byte limit"));
        }
        let text = unsafe { input_str(json, len, "key geometry") }?;
        let geometry = actions::key_geometry(text.as_bytes()).map_err(Failure::invalid)?;
        state.session.input_mut().set_key_geometry(geometry);
        Ok(())
    })
}

/// 派发网格键或网格辅助码操作。
///
/// # Safety
/// 句柄有效，可选输出满足结构体布局约定。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_input_grid_key(
    input: *mut msime_engine_input,
    key: u32,
    op: u32,
    result: *mut msime_engine_input_result,
) -> i32 {
    with_input(input, |state| {
        let letter = u8::try_from(key)
            .ok()
            .filter(u8::is_ascii)
            .ok_or_else(|| Failure::invalid("invalid grid key"))?;
        let action = match op {
            MSIME_ENGINE_GRID_KEY => actions::grid_key(letter),
            1..=4 => actions::grid_helpcode((op - 1) as u8, letter)
                .ok_or_else(|| unsupported("unknown grid helpcode operation"))?,
            _ => return Err(unsupported("unknown grid operation")),
        };
        unsafe { dispatch(state, action, None, result) }
    })
}

/// 选择九键拼写或更新九键候选筛选。
///
/// # Safety
/// 句柄有效，arg 非空时有 len 个可读字节，可选输出满足布局约定。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_input_nine_key(
    input: *mut msime_engine_input,
    op: u32,
    generation: u64,
    index: u32,
    arg: *const c_char,
    len: usize,
    result: *mut msime_engine_input_result,
) -> i32 {
    with_input(input, |state| {
        if op == MSIME_ENGINE_NINE_KEY_SET_FILTER {
            #[derive(Deserialize)]
            #[serde(deny_unknown_fields)]
            struct Filter {
                single_character: bool,
                strokes: String,
            }
            if len == 0 || len > 4096 {
                return Err(Failure::invalid("invalid nine-key filter"));
            }
            let text = unsafe { input_str(arg, len, "nine-key filter") }?;
            let filter: Filter = serde_json::from_str(text)
                .map_err(|_| Failure::invalid("invalid nine-key filter"))?;
            if filter.strokes.len() > 64
                || !filter
                    .strokes
                    .bytes()
                    .all(|byte| matches!(byte, b'h' | b's' | b'p' | b'n' | b'z'))
            {
                return Err(Failure::invalid("invalid nine-key strokes"));
            }
            let action = Action::SetNineKeyFilter {
                single_character: filter.single_character,
                strokes: filter.strokes,
            };
            return unsafe { dispatch(state, action, None, result) };
        }
        if op != MSIME_ENGINE_NINE_KEY_CHOOSE_SPELLING {
            return Err(unsupported("unknown nine-key operation"));
        }
        state.revision(generation)?;
        let action =
            actions::choose_nine_key_spelling(state.session.handle(), generation, index as usize);
        unsafe { dispatch(state, action, None, result) }
    })
}

/// 派发一笔滑行输入。请求 JSON 与旧 `msime_client_glide` 相同。
///
/// # Safety
/// 句柄有效，非空 `request` 指向 `len` 个可读字节，可选输出满足结构体布局约定。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_input_glide(
    input: *mut msime_engine_input,
    request: *const c_char,
    len: usize,
    result: *mut msime_engine_input_result,
) -> i32 {
    with_input(input, |state| {
        if len == 0 || len > 65_536 {
            return Err(Failure::invalid("invalid glide request"));
        }
        let text = unsafe { input_str(request, len, "glide request") }?;
        #[derive(Deserialize)]
        #[serde(deny_unknown_fields)]
        struct GlideRequest {
            keys: Vec<[f32; 2]>,
            key_width: f32,
            key_height: f32,
            points: Vec<Vec<f32>>,
            #[serde(default)]
            bilingual: bool,
        }
        let request: GlideRequest =
            serde_json::from_str(text).map_err(|_| Failure::invalid("invalid glide request"))?;
        let centers: [[f32; 2]; 26] = request
            .keys
            .try_into()
            .map_err(|_| Failure::invalid("glide request needs 26 letter keys"))?;
        let keyboard = GlideKeyboard {
            centers: centers.map(|[x, y]| (x, y)),
            key_width: request.key_width,
            key_height: request.key_height,
        };
        if !keyboard.is_valid() {
            return Err(Failure::invalid("invalid glide keyboard"));
        }
        if request.points.len() < 2 || request.points.len() > 1_024 {
            return Err(Failure::invalid("invalid glide stroke"));
        }
        let points = request
            .points
            .iter()
            .map(|point| match point.as_slice() {
                [x, y] if x.is_finite() && y.is_finite() => Ok(GlidePoint {
                    x: *x,
                    y: *y,
                    time_ms: None,
                }),
                [x, y, ms] if x.is_finite() && y.is_finite() && ms.is_finite() && *ms >= 0.0 => {
                    Ok(GlidePoint {
                        x: *x,
                        y: *y,
                        time_ms: Some(ms.min(u32::MAX as f32) as u32),
                    })
                }
                _ => Err(Failure::invalid("invalid glide stroke")),
            })
            .collect::<Result<Vec<_>, _>>()?;
        unsafe {
            dispatch(
                state,
                Action::Glide {
                    keyboard: Box::new(keyboard),
                    points,
                    bilingual: request.bilingual,
                },
                None,
                result,
            )
        }
    })
}

/// 宿主自动补全了闭标点后，通知引擎平衡对应的 ASCII 开标点。
///
/// # Safety
/// 句柄有效，opening 有 len 个可读字节，可选输出满足布局约定。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_input_balance_paired(
    input: *mut msime_engine_input,
    opening: *const c_char,
    len: usize,
    result: *mut msime_engine_input_result,
) -> i32 {
    with_input(input, |state| {
        unsafe { check_output(result, "result") }?;
        let text = unsafe { input_str(opening, len, "opening") }?;
        if text.len() != 1 || !text.as_bytes()[0].is_ascii_punctuation() {
            return Err(Failure::invalid(
                "opening must be one ASCII punctuation mark",
            ));
        }
        let before = Stamp::of(state);
        state
            .session
            .input_mut()
            .balance_paired_punctuation_after_auto_close(text.as_bytes()[0])
            .map_err(failed)?;
        let value = output::plain(unchanged(state), Default::default());
        unsafe { output::finish(state, value, Call::SideChannel, before, 0, result) }
    })
}
