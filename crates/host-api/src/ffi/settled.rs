//! 停顿重排的宿主入口：任务表、后台评分线程和分片在 `msime_engine_runtime::settled`，这里按会话句柄调用它们，写出宿主收到的 JSON，并在视图变了时推导生命周期的视图类事件。

use crate::*;
use msime_engine_runtime::settled::{self, SettledOutcome, SettledStatus};

/// 会话销毁时放弃在途评分，任务表在 engine-runtime 里，按会话句柄记。
pub(crate) use settled::abandon_settled_job;
#[cfg(test)]
pub(crate) use settled::{test_hold_settled_job, test_settled_job_count};

/// 生命周期在旁路调用开始时的采样。engine-runtime 在今天采样的位置调用 `side_channel(&Runtime)`，但 `HostSession::lifecycle_begin` 要借整个会话，那时运行时已被可变借走，所以在调用前采样、由闭包交回：采样只读组字、候选代次和当前页长度（`lifecycle::Sample::of`），调用开始到采样点之间运行时只做了不改这几项的事（`has_deferred_scorer`、返回 `None` 的 `begin_settled_rerank`，或只记下座位和取走模型的 `begin_settled_rerank` 加后台评分），采到的值相同。
pub(crate) fn sample_side_channel(
    session: &HostSession,
) -> impl FnOnce(&Runtime) -> Option<lifecycle::Pending> {
    let pending = session.lifecycle_begin(lifecycle::Call::SideChannel);
    move |_| pending
}

/// 把 engine-runtime 的结论写成今天的 JSON；视图变了才序列化视图、推导视图类事件。
fn answer(session: &mut HostSession, outcome: SettledOutcome<Option<lifecycle::Pending>>) -> Value {
    let status = match outcome.status {
        SettledStatus::Pending { token } => return json!({"status": "pending", "token": token}),
        SettledStatus::Done => "done",
        SettledStatus::Continue => "continue",
    };
    if outcome.view_changed {
        let view = session.runtime.view();
        session.lifecycle_view(outcome.side_channel.flatten(), &view);
        json!({"status": status, "moved": outcome.moved, "current": outcome.current, "view": view})
    } else {
        json!({"status": status, "moved": outcome.moved, "current": outcome.current})
    }
}

/// 在后台启动停顿重排。挂着延后到停顿的逐键模型时，当场带着它重解当前组字的一片，没解完回 `status: continue`（见 `msime_engine_runtime::settled::deferred_slice`），宿主让排队的输入先走（鸿蒙用 `setTimeout(0)`），没有新按键就再调本函数；代次前进时附带新 `view`。无需模型或只做呈现整理时返回 `status: done` 和 `current: true`，顺序变化时附带 `moved: true` 与 `view`；后台评分返回 `status: pending` 和 `token`。每会话只允许一个任务，重复启动返回相同的令牌。
#[no_mangle]
pub extern "C" fn msime_client_start_settled_rerank(handle: u64) -> *mut c_char {
    response(|| {
        with_session(handle, |session| {
            let side_channel = sample_side_channel(session);
            let outcome = settled::start_settled_rerank(&mut session.runtime, handle, side_channel)
                .map_err(|error| error.to_string())?;
            Ok(answer(session, outcome))
        })
    })
}

/// 收集后台评分，未完成时返回 `pending`。宿主已离开原组字时传 `accept: false`，只归还仍适用的模型，不重排候选。必须在会话线程调用。
#[no_mangle]
pub extern "C" fn msime_client_poll_settled_rerank(
    handle: u64,
    token: u64,
    accept: bool,
) -> *mut c_char {
    response(|| {
        if token == 0 {
            return Ok(json!({"status": "done", "moved": false, "current": false}));
        }
        with_session(handle, |session| {
            let side_channel = sample_side_channel(session);
            let outcome = settled::poll_settled_rerank(
                &mut session.runtime,
                handle,
                token,
                accept,
                side_channel,
            );
            Ok(answer(session, outcome))
        })
    })
}

/// 当场跑一次停顿重排，等它评完再返回，结果与 `msime_client_start_settled_rerank` 加上随后的 `msime_client_poll_settled_rerank(accept = true)` 相同。宿主在停顿 150 ms 后才这样做，`candidate_preview` 代表的是「打完这串键停下来」，所以直接在会话线程上评分，不起工作线程。
pub(crate) fn settle_now(session: &mut HostSession) -> Result<Value, String> {
    // 每一片都至少跑一次模型、记下它的分，所以一片片做下去一定会解完。
    loop {
        let side_channel = sample_side_channel(session);
        let Some(slice) = settled::deferred_slice(&mut session.runtime, side_channel) else {
            break;
        };
        let outcome = slice.map_err(|error| error.to_string())?;
        let continuing = outcome.status == SettledStatus::Continue;
        let value = answer(session, outcome);
        if !continuing {
            return Ok(value);
        }
    }
    let side_channel = sample_side_channel(session);
    let outcome = settled::settle_settled_rerank(&mut session.runtime, side_channel);
    Ok(answer(session, outcome))
}
