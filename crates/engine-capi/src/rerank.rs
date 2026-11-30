//! ABI 1.2 G4：登记模型位置，按输入句柄自己的会话键运行既有落定重排任务。

use crate::abi::{
    guard, input_str, msime_engine_input, msime_engine_settled_result, write_sized, Failure,
    Outcome,
};
use crate::input::{with_input, InputState};
use crate::*;
use msime_engine_runtime::rerank::mount::{self, ModelMount, MountError};
use msime_engine_runtime::settled::{self, SettledOutcome, SettledStatus};
use std::ffi::c_char;

const MOUNT_DOCUMENT_LIMIT: usize = 1024 * 1024;

/// 为随后创建、且没有显式模型路径的独立会话登记 `{rerank_models?, settled_model?}`。ONNX 目录由宿主核验，120 MiB 门槛仍在模型加载时读取本进程实际内存；JSON 不接受内存预算参数。
///
/// # Safety
/// `spec_json` 指向 `len` 个可读字节。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_rerank_mount(spec_json: *const c_char, len: usize) -> i32 {
    guard(|| {
        if spec_json.is_null() {
            return Err(Failure::null("spec_json"));
        }
        if len > MOUNT_DOCUMENT_LIMIT {
            return Err(Failure::invalid("model mount document is too large"));
        }
        // SAFETY: 调用方保证长度可读，入口已检查非空和上限。
        let text = unsafe { input_str(spec_json, len, "spec_json") }?;
        let value: serde_json::Value =
            serde_json::from_str(text).map_err(|error| Failure::invalid(error.to_string()))?;
        if !value.is_object() {
            return Err(Failure::invalid("model mount must be a JSON object"));
        }
        // 从原文解码，结构字段的重复键不能被 Value 的对象覆盖语义吞掉。
        let spec: ModelMount =
            serde_json::from_str(text).map_err(|error| Failure::invalid(error.to_string()))?;
        mount::mount(spec).map_err(|error| match error {
            MountError::Unsupported => Failure::new(MSIME_ENGINE_UNSUPPORTED, error.to_string()),
            MountError::InvalidPath => Failure::invalid(error.to_string()),
        })
    })
}

/// 清空模型缺省位置并释放全部 ONNX 进程缓存，包括显式路径加载的模型；现存会话持有的模型仍可使用。重复调用成功。
#[no_mangle]
pub extern "C" fn msime_engine_rerank_unmount() -> i32 {
    guard(|| {
        mount::unmount();
        Ok(())
    })
}

unsafe fn output_ready(result: *mut msime_engine_settled_result) -> Outcome {
    if result.is_null() {
        return Err(Failure::null("result"));
    }
    // SAFETY: 调用方保证输出布局及 struct_size 的可读范围。
    unsafe { crate::abi::check_output(result, "result") }
}

unsafe fn answer(
    state: &mut InputState,
    outcome: SettledOutcome<Option<msime_engine_runtime::lifecycle::Pending>>,
    result: *mut msime_engine_settled_result,
) -> Outcome {
    if outcome.view_changed {
        state
            .session
            .lifecycle_settle(outcome.side_channel.flatten());
    }
    let (status, token) = match outcome.status {
        SettledStatus::Done => (MSIME_ENGINE_SETTLED_DONE, 0),
        SettledStatus::Pending { token } => (MSIME_ENGINE_SETTLED_PENDING, token),
        SettledStatus::Continue => (MSIME_ENGINE_SETTLED_CONTINUE, 0),
    };
    let value = msime_engine_settled_result {
        struct_size: 0,
        status,
        token,
        moved: u32::from(outcome.moved),
        current: u32::from(outcome.current),
        view_changed: u32::from(outcome.view_changed),
        padding: 0,
    };
    // SAFETY: 每个入口在改变会话之前已核对输出布局。
    unsafe { write_sized(result, value, "result") }
}

/// 启动当前会话的落定重排；同一会话的重复启动沿用原令牌。
///
/// # Safety
/// 句柄有效，`result` 非空且满足其 `struct_size` 声明的可写范围。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_input_settled_start(
    input: *mut msime_engine_input,
    result: *mut msime_engine_settled_result,
) -> i32 {
    with_input(input, |state| {
        unsafe { output_ready(result) }?;
        let pending = state.session.lifecycle_begin_side_channel();
        let key = state.session.handle();
        let outcome =
            settled::start_settled_rerank(&mut state.session.input_mut().runtime, key, |_| pending)
                .map_err(|error| Failure::new(MSIME_ENGINE_FAILED, error.to_string()))?;
        unsafe { answer(state, outcome, result) }
    })
}

/// 收取本会话令牌；`accept` 只接受 0/1，拒绝时归还模型且不改候选，未知或旧令牌返回 DONE/current=0。
///
/// # Safety
/// 句柄有效，`result` 非空且满足其 `struct_size` 声明的可写范围。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_input_settled_poll(
    input: *mut msime_engine_input,
    token: u64,
    accept: i32,
    result: *mut msime_engine_settled_result,
) -> i32 {
    with_input(input, |state| {
        unsafe { output_ready(result) }?;
        let accept = match accept {
            0 => false,
            1 => true,
            _ => return Err(Failure::invalid("accept must be 0 or 1")),
        };
        let pending = state.session.lifecycle_begin_side_channel();
        let key = state.session.handle();
        let outcome = settled::poll_settled_rerank(
            &mut state.session.input_mut().runtime,
            key,
            token,
            accept,
            |_| pending,
        );
        unsafe { answer(state, outcome, result) }
    })
}

/// 在调用线程按与 `msime_client_rerank_settled` 相同的路径重排，返回 DONE 及候选是否移动。
///
/// # Safety
/// 句柄有效，`result` 非空且满足其 `struct_size` 声明的可写范围。
#[no_mangle]
pub unsafe extern "C" fn msime_engine_input_settled_rerank(
    input: *mut msime_engine_input,
    result: *mut msime_engine_settled_result,
) -> i32 {
    with_input(input, |state| {
        unsafe { output_ready(result) }?;
        let pending = state.session.lifecycle_begin_side_channel();
        let outcome = settled::rerank_settled(&mut state.session.input_mut().runtime, |_| pending);
        unsafe { answer(state, outcome, result) }
    })
}
