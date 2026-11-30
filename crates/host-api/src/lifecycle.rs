//! 生命周期在宿主一侧：事件推导、每会话的生命周期状态（[`SessionLifecycle`]，挂在 `InputSession.lifecycle` 上）、它在各个调用点的接线和内置反馈的判定在 `msime_engine_runtime::lifecycle`（这里原样 re-export），本模块留下内置消费者（按键音、上屏音、打字特效和背景音乐经 `key_sound` 播放，[`HostFeedback`]）、把它交给 engine-runtime 的 `HostSession` 方法、脚本插件位置的记录（经 `crate::scripts` 的 `ScriptStore`）和 [`replay`]。
//!
//! 只有经 `msime_client_set_lifecycle` 选择加入的会话才有 [`SessionLifecycle`]；没选择加入的会话（移动端全部如此）一个事件都不推导，transition JSON 逐字节不变。
//!
//! 消费者各自包一层 `catch_unwind`，panic 不会落到 `response()` 那一层把整次上屏变成 `"internal runtime failure"`。脚本集合只在会话线程上、一次调用之内被借；runtime 的候选变换正借着它时，生命周期对脚本的调用跳过，不 panic。

// engine-runtime 的生命周期值（`LifecycleState`）在这里叫 `Core`，不以原名 re-export。
pub use msime_engine_runtime::lifecycle::{
    before_commit_event, derive, derive_rest, derive_selection, feedback_decision, typed_char,
    Call, CallTexts, CommitOrigin, CommitSample, Consumers, Context, EndReason, FeedbackConsumer,
    FeedbackCue, FeedbackDecision, InputClass, KeyDown, LifecycleEvent, LocalModeClass, PageSample,
    Pending, RewriteRequest, Sample, SessionLifecycle, COMMAND_CANCEL_AFTER_HOST_COMMIT,
    COMMAND_FINISH_ON_FOCUS_LOSS, COMMIT_OBSERVE_ONLY, EFFECT_EVENT_COMMIT,
    EFFECT_FLAG_AUTO_REPEAT, EFFECT_FLAG_MUTED, FEEDBACK, HOST_HOLDS_PIECES, KEY_CLASSES,
    KEY_CLASS_MASK, KEY_PASSTHROUGH, KEY_POINTER, KEY_REPEAT, SUPPORTED_FLAGS, SUPPORTED_TRAITS,
    TRAIT_ELEVATED, TRAIT_FULLSCREEN, TRAIT_HOST_ENGLISH, TRAIT_KNOWN, TRAIT_NO_SPELLCHECK,
    TRAIT_PRIVATE, TRAIT_SECURE, TRAIT_VOICE_ACTIVE,
};

use crate::key_sound::{self, KeyClass, SessionSound};
use msime_engine_runtime::lifecycle::LifecycleState as Core;
use msime_engine_runtime::session::state::InputSession;
use msime_input_runtime::{DispatchFacts, View};
use std::panic::{catch_unwind, AssertUnwindSafe};
use std::sync::atomic::{AtomicBool, AtomicU64, Ordering};
use std::time::Instant;

// engine-runtime 的反馈判定按 `key_sound` 的事件码和按键类别给出结果，两边的编号必须一致。
const _: () = assert!(
    EFFECT_EVENT_COMMIT == key_sound::EVENT_COMMIT
        && EFFECT_FLAG_AUTO_REPEAT == key_sound::FLAG_AUTO_REPEAT
        && EFFECT_FLAG_MUTED == key_sound::FLAG_MUTED
        && KEY_CLASSES as usize == KeyClass::ALL.len()
        && KeyClass::Default as u32 == 0
        && KeyClass::Backspace as u32 == KEY_CLASSES - 1
);

/// 背景音乐的所有者会话，0 是没有所有者（会话号从 1 开始）。播放器全进程只有一个，音乐开关以后写的为准，所以由这里仲裁：只有所有者能开关音乐。
static MUSIC_OWNER: AtomicU64 = AtomicU64::new(0);
/// 消费者 panic 只报告一次，免得每个键刷一行。
static CONSUMER_PANIC_REPORTED: AtomicBool = AtomicBool::new(false);

/// 测试注入的消费者，挂在 `HostSession.lifecycle_probe` 上：记录事件或故意 panic。
#[cfg(test)]
pub(crate) type Probe = Box<dyn FnMut(&LifecycleEvent)>;

/// 一次调用里交给 engine-runtime 的内置消费者：借着本会话的声音（和测试的探针），不分配内存。
pub(crate) struct HostFeedback<'a> {
    pub(crate) sound: &'a SessionSound,
    #[cfg(test)]
    pub(crate) probe: &'a mut Option<Probe>,
}

impl HostFeedback<'_> {
    /// 内置消费者：按 engine-runtime 的判定出按键音、上屏音并算打字特效，激活、停用和属性变化时同步背景音乐。返回新的打字特效。
    fn feedback(&self, state: &Core, event: LifecycleEvent) -> Option<u32> {
        if let Some(decision) = feedback_decision(event, state.traits(), state.held_piece()) {
            if let Some(cue) = decision.cue {
                let cue = match cue {
                    FeedbackCue::Key(class) => Cue::Key(KeyClass::from_code(u32::from(class))?),
                    FeedbackCue::Commit => Cue::Commit,
                };
                play(self.sound, cue);
            }
            return Some(key_sound::typing_effect(
                self.sound,
                decision.effect_event,
                Instant::now(),
            ));
        }
        match event {
            LifecycleEvent::Activated => {
                MUSIC_OWNER.store(state.handle(), Ordering::Release);
                sync_music(self.sound, state);
            }
            LifecycleEvent::Deactivated | LifecycleEvent::TraitsChanged { .. } => {
                sync_music(self.sound, state);
            }
            _ => {}
        }
        None
    }
}

impl FeedbackConsumer for HostFeedback<'_> {
    /// 把一个事件交给每个内置消费者（和测试的探针），各自隔离 panic。
    fn emit(&mut self, state: &Core, event: LifecycleEvent) -> Option<u32> {
        #[cfg(test)]
        if let Some(probe) = self.probe.as_mut() {
            isolate(|| probe(&event));
        }
        let mut effect = None;
        if state.feedback() {
            isolate(|| effect = self.feedback(state, event));
        }
        effect
    }

    fn release_music(&mut self, state: &Core) {
        release_music(self.sound, state.handle());
    }
}

/// 会话选择加入时记下脚本插件的位置：`root` 是 `<state root>/plugins`（宿主没给状态根目录时为 `None`，脚本不运行），健康文件写在 `user_data` 下。授权和包经本库在 client-services 之上的 `ScriptStore` 读，所以这一步留在宿主。
pub(crate) fn bind_scripts(
    state: &SessionLifecycle,
    root: Option<std::path::PathBuf>,
    builtin_packs: Option<std::path::PathBuf>,
    user_data: &str,
) {
    state.with_scripts(|scripts| crate::scripts::bind(scripts, root, builtin_packs, user_data));
}

/// 这个会话要下发的音乐状态；不是所有者时为 `None`。
#[cfg(test)]
pub(crate) fn session_music_wanted(state: &SessionLifecycle) -> Option<bool> {
    music_wanted(state.core())
}

/// 所有者会话把音乐状态下发给播放器：是所有者、处于激活、字段既不是 SECURE 也不在全屏前台。不是所有者时什么都不做，别的会话关不掉所有者的音乐。
fn sync_music(sound: &SessionSound, state: &Core) {
    if let Some(playing) = music_wanted(state) {
        key_sound::music_active(sound, playing);
    }
}

/// 这个会话要下发的音乐状态；不是所有者时为 `None`。
fn music_wanted(state: &Core) -> Option<bool> {
    (MUSIC_OWNER.load(Ordering::Acquire) == state.handle())
        .then_some(state.active() && state.traits() & (TRAIT_SECURE | TRAIT_FULLSCREEN) == 0)
}

/// 是所有者时关掉音乐并让出所有权（destroy、去掉 FEEDBACK）。
fn release_music(sound: &SessionSound, handle: u64) {
    if MUSIC_OWNER
        .compare_exchange(handle, 0, Ordering::AcqRel, Ordering::Acquire)
        .is_ok()
    {
        isolate(|| {
            key_sound::music_active(sound, false);
        });
    }
}

/// `HostSession` 一侧的接线：engine-runtime 的 `InputSession` 方法加上本会话的内置消费者。每个方法在会话没选择加入时都立即返回，不采样、不推导。只采样、不发事件的 `lifecycle_begin`，以及 `lifecycle_focus_in`、`refresh_plugin_commands` 用不到消费者，调用方经 `Deref` 直接调 `InputSession` 的同名方法；派发前的 `lifecycle_input`、focus 的 `focus_finish`、生命周期的选择加入（`InputSession::set_lifecycle`）和 `key`、`set_field_traits`、`set_active` 由 `InputSession` 自己的方法调用，消费者是 `SessionSteps`。
impl crate::HostSession {
    /// 本会话的按键音、上屏音、特效和音乐由核心驱动：旧的 `key_sound`、`commit_sound`、`typing_effect`（0-4）和 `music_set_active` 对它是空操作。
    pub(crate) fn feedback_driven(&self) -> bool {
        self.input
            .lifecycle
            .as_deref()
            .is_some_and(SessionLifecycle::feedback)
    }

    /// 借出 `input` 和交给它的内置消费者。
    fn with_feedback(&mut self) -> (&mut InputSession, HostFeedback<'_>) {
        (
            &mut self.input,
            HostFeedback {
                sound: &self.sound,
                #[cfg(test)]
                probe: &mut self.lifecycle_probe,
            },
        )
    }

    pub(crate) fn set_ai_credential(&mut self, token: Option<String>) -> Result<(), String> {
        let (input, mut feedback) = self.with_feedback();
        input.set_ai_credential(token, &mut feedback)
    }

    /// 旁路调用之后，见 `InputSession::lifecycle_view`。
    pub(crate) fn lifecycle_view(&mut self, pending: Option<Pending>, view: &View) {
        let (input, mut feedback) = self.with_feedback();
        input.lifecycle_view(pending, view, &mut feedback);
    }

    /// 旁路调用之后、手上没有现成视图时，见 `InputSession::lifecycle_settle`。
    pub(crate) fn lifecycle_settle(&mut self, pending: Option<Pending>) {
        let (input, mut feedback) = self.with_feedback();
        input.lifecycle_settle(pending, &mut feedback);
    }

    /// 调用报错时也要收尾，见 `InputSession::lifecycle_on_error`。原样交回 `result`。
    pub(crate) fn lifecycle_on_error<T, E>(
        &mut self,
        pending: Option<Pending>,
        result: Result<T, E>,
    ) -> Result<T, E> {
        let (input, mut feedback) = self.with_feedback();
        input.lifecycle_on_error(pending, result, &mut feedback)
    }

    /// 会话被销毁，见 `InputSession::lifecycle_destroy`。
    pub(crate) fn lifecycle_destroy(&mut self) {
        let (input, mut feedback) = self.with_feedback();
        input.lifecycle_destroy(&mut feedback);
    }
}

/// 只给集成测试 `tests/lifecycle_alloc.rs` 用：对本线程上一个选择加入的会话，拿给定的采样和事实走一遍真实的 [`SessionLifecycle::after`]（推导加全部消费者），不经过 runtime，也不构造视图和 JSON。内置消费者的上屏分支只有经过真实的会话状态才走得到，零分配断言要量到它。返回本次的打字特效；会话不存在、重入调用或没选择加入时为 `None`。
#[doc(hidden)]
#[allow(clippy::too_many_arguments)]
pub fn replay(
    handle: u64,
    call: Call,
    pre: Sample,
    post: Sample,
    facts: DispatchFacts,
    commit: Option<CommitSample>,
    page: PageSample,
) -> Option<u32> {
    crate::SESSIONS.with(|sessions| {
        let mut sessions = sessions.try_borrow_mut().ok()?;
        let session = sessions.get_mut(&handle)?;
        let (input, mut feedback) = session.with_feedback();
        let state = input.lifecycle.as_deref_mut()?;
        Some(state.after(&mut feedback, call, pre, post, facts, commit, page))
    })
}

/// 内置消费者要出的一个声音。
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub(crate) enum Cue {
    Key(KeyClass),
    Commit,
}

/// 把声音交给播放器。测试里先记进本线程的 [`CUES`]：设置里关着声音时播放器什么都不收，只看播放器的回答分不出消费者有没有守住 SECURE、全屏和失焦。
fn play(sound: &SessionSound, cue: Cue) {
    #[cfg(test)]
    CUES.with(|cues| cues.borrow_mut().push(cue));
    match cue {
        Cue::Key(class) => key_sound::key(sound, class),
        Cue::Commit => key_sound::commit(sound),
    };
}

#[cfg(test)]
thread_local! {
    /// 本线程上内置消费者要过的声音，测试读完自己清空。
    pub(crate) static CUES: std::cell::RefCell<Vec<Cue>> = const { std::cell::RefCell::new(Vec::new()) };
}

/// 运行一个消费者，吞掉它的 panic 并报告一次。
fn isolate(consumer: impl FnOnce()) {
    if catch_unwind(AssertUnwindSafe(consumer)).is_err()
        && !CONSUMER_PANIC_REPORTED.swap(true, Ordering::AcqRel)
    {
        crate::diagnostics::report(
            "lifecycle consumer panicked",
            "the event was dropped and input continued",
        );
    }
}

#[cfg(test)]
mod tests;
