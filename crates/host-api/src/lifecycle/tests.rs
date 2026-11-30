//! 生命周期状态经内置消费者的单元测试：按键音、上屏音、打字特效和背景音乐。纯推导的测试在 `msime_engine_runtime::lifecycle` 里，经 C ABI 的黄金轨迹在 crate 的 `tests.rs` 里。

use super::*;
use crate::key_sound::SoundSettings;
use msime_client_services::plugins::effect_pack::TypingEffect;
use msime_client_services::plugins::EffectStyle;
use msime_input_runtime::{SelectionFact, SelectionHow, SelectionOutcome};

/// engine-runtime 的 [`SessionLifecycle`] 加上本库的内置消费者，接法同 `HostSession` 的接线（`HostFeedback`），只是探针挂在这里而不是会话上：下面的测试照旧对着一个会话的生命周期状态调用，传入本会话的声音。
struct LifecycleState {
    inner: SessionLifecycle,
    probe: Option<Probe>,
}

impl LifecycleState {
    fn new(handle: u64, flags: u32) -> Self {
        Self {
            inner: SessionLifecycle::new(handle, flags),
            probe: None,
        }
    }

    /// 本次调用的生命周期状态和交给它的内置消费者，分开借。
    fn split<'a>(
        &'a mut self,
        sound: &'a SessionSound,
    ) -> (&'a mut SessionLifecycle, HostFeedback<'a>) {
        (
            &mut self.inner,
            HostFeedback {
                sound,
                probe: &mut self.probe,
            },
        )
    }

    fn flags(&self) -> u32 {
        self.inner.flags()
    }

    fn feedback(&self) -> bool {
        self.inner.feedback()
    }

    fn set_flags(&mut self, sound: &SessionSound, flags: u32) -> u32 {
        let (state, mut feedback) = self.split(sound);
        state.set_flags(&mut feedback, flags)
    }

    fn set_traits(&mut self, sound: &SessionSound, traits: u32) -> u32 {
        let (state, mut feedback) = self.split(sound);
        state.set_traits(&mut feedback, traits)
    }

    fn set_active(&mut self, sound: &SessionSound, active: bool) {
        let (state, mut feedback) = self.split(sound);
        state.set_active(&mut feedback, active);
    }

    fn key(&mut self, sound: &SessionSound, key: u32) -> u32 {
        let (state, mut feedback) = self.split(sound);
        state.key(&mut feedback, key)
    }

    fn before_dispatch(
        &mut self,
        sound: &SessionSound,
        class: InputClass,
        local_mode: &str,
        input_char: Option<char>,
    ) {
        let (state, mut feedback) = self.split(sound);
        state.before_dispatch(&mut feedback, class, local_mode, input_char);
    }

    #[allow(clippy::too_many_arguments)]
    fn after(
        &mut self,
        sound: &SessionSound,
        call: Call,
        pre: Sample,
        post: Sample,
        facts: DispatchFacts,
        commit: Option<CommitSample>,
        page: PageSample,
    ) -> u32 {
        let (state, mut feedback) = self.split(sound);
        state.after(&mut feedback, call, pre, post, facts, commit, page)
    }

    /// 这个会话要下发的音乐状态；不是所有者时为 `None`。
    fn music_wanted(&self) -> Option<bool> {
        session_music_wanted(&self.inner)
    }
}

fn idle() -> Sample {
    Sample::default()
}

fn composing(composition_epoch: u64, candidates_epoch: u64, visible: bool) -> Sample {
    Sample {
        composing: true,
        composition_epoch,
        candidates_epoch,
        candidates_visible: visible,
    }
}

fn typed(chars: u32) -> CommitSample {
    CommitSample {
        chars,
        plain: true,
        typed: true,
    }
}

fn picked(how: SelectionHow, outcome: SelectionOutcome) -> DispatchFacts {
    DispatchFacts {
        selection: Some(SelectionFact {
            seat: 0,
            source: 0,
            how,
            outcome,
        }),
        ..DispatchFacts::default()
    }
}

fn dispatch(class: InputClass) -> Call {
    Call::Dispatch(class)
}

fn effect_sound() -> SessionSound {
    SessionSound::new(SoundSettings {
        effect: TypingEffect::from_preferences(EffectStyle::Flash, 50),
        combo_counter: true,
        ..SoundSettings::default()
    })
}

const FLASH: u32 = 1 << 17;

/// 取走本线程上内置消费者要过的声音。
fn cues() -> Vec<Cue> {
    CUES.with(|cues| std::mem::take(&mut *cues.borrow_mut()))
}

/// 一次选词上屏（选中第 0 个、两个字）交给 `state`，返回本次的打字特效。
fn commit_once(state: &mut LifecycleState, sound: &SessionSound) -> u32 {
    state.after(
        sound,
        dispatch(InputClass::Selection),
        composing(1, 1, true),
        idle(),
        picked(SelectionHow::Select, SelectionOutcome::Committed),
        Some(typed(2)),
        PageSample::default(),
    )
}

#[test]
fn keys_drive_the_typing_effect_only_with_feedback() {
    let sound = effect_sound();
    let mut observing = LifecycleState::new(1, 0);
    assert_eq!(observing.key(&sound, 0), 0, "no FEEDBACK, no effect");
    let mut state = LifecycleState::new(2, FEEDBACK);
    assert_eq!(state.key(&sound, 0), FLASH | 1);
    assert_eq!(state.key(&sound, 1 | KEY_PASSTHROUGH), FLASH | 2);
    // 自动重复照画不计数；指针调用不出声也不画；不认识的类别什么都不做。
    assert_eq!(state.key(&sound, KEY_REPEAT), FLASH | 2);
    assert_eq!(state.key(&sound, KEY_POINTER), 0);
    assert_eq!(state.key(&sound, 4), 0);
    assert_eq!(state.key(&sound, 0x7F), 0);
    // 退格结束连击。
    assert_eq!(state.key(&sound, 3), FLASH);
}

#[test]
fn an_ordinary_field_sounds_every_key_and_commit() {
    let sound = effect_sound();
    let mut state = LifecycleState::new(7, FEEDBACK);
    state.set_traits(&sound, TRAIT_KNOWN);
    cues();
    state.key(&sound, 1);
    state.key(&sound, KEY_REPEAT);
    commit_once(&mut state, &sound);
    assert_eq!(
        cues(),
        [
            Cue::Key(KeyClass::Space),
            Cue::Key(KeyClass::Default),
            Cue::Commit
        ]
    );
    // 指针调用不出声；没开 FEEDBACK 的会话什么声音都不要。
    state.key(&sound, KEY_POINTER);
    let mut observing = LifecycleState::new(8, 0);
    observing.key(&sound, 0);
    commit_once(&mut observing, &sound);
    assert_eq!(cues(), []);
}

#[test]
fn a_secure_field_gets_no_effect_and_fullscreen_draws_without_sound() {
    let sound = effect_sound();
    let mut state = LifecycleState::new(3, FEEDBACK);
    assert_eq!(
        state.set_traits(&sound, TRAIT_KNOWN | TRAIT_SECURE | 0x100),
        TRAIT_KNOWN | TRAIT_SECURE,
        "unknown trait bits are dropped"
    );
    cues();
    assert_eq!(state.key(&sound, 0), 0);
    assert_eq!(commit_once(&mut state, &sound), 0);
    assert_eq!(cues(), [], "a secure field makes no sound");
    // 没有 KNOWN 位的 SECURE 同样不出声。
    state.set_traits(&sound, TRAIT_SECURE);
    assert_eq!(state.key(&sound, 0), 0);
    assert_eq!(commit_once(&mut state, &sound), 0);
    assert_eq!(cues(), []);
    state.set_traits(&sound, TRAIT_KNOWN | TRAIT_FULLSCREEN);
    assert_eq!(state.key(&sound, 0), FLASH | 1);
    assert_ne!(commit_once(&mut state, &sound), 0, "the effect still draws");
    assert_eq!(cues(), [], "a full-screen foreground mutes the sounds");
}

#[test]
fn a_commit_draws_the_commit_effect_but_a_focus_loss_commit_does_not() {
    let sound = effect_sound();
    let mut state = LifecycleState::new(4, FEEDBACK);
    state.key(&sound, 0);
    let commit = state.after(
        &sound,
        dispatch(InputClass::Selection),
        composing(1, 1, true),
        idle(),
        picked(SelectionHow::Select, SelectionOutcome::Committed),
        Some(typed(2)),
        PageSample::default(),
    );
    assert_eq!(
        commit,
        FLASH | 1,
        "a commit reports the combo without counting"
    );
    cues();
    let blur = state.after(
        &sound,
        Call::Focus(false),
        composing(1, 1, false),
        idle(),
        DispatchFacts::default(),
        Some(typed(1)),
        PageSample::default(),
    );
    assert_eq!(blur, 0);
    assert_eq!(cues(), [], "a focus-loss commit is silent");
}

#[test]
fn a_piece_the_host_holds_sounds_only_when_the_whole_phrase_goes_out() {
    let sound = effect_sound();
    // 部分选词：上屏了一段，读音还剩下一截。像真的派发一样先发 input，它清掉按键留下的特效。
    let piece = |state: &mut LifecycleState| {
        state.before_dispatch(&sound, InputClass::Selection, "none", None);
        state.after(
            &sound,
            dispatch(InputClass::Selection),
            composing(1, 1, true),
            composing(2, 2, true),
            picked(SelectionHow::Select, SelectionOutcome::Partial),
            Some(typed(2)),
            PageSample::default(),
        )
    };
    // Windows 把这一段留在自己的前缀里：不出上屏音、不画，整段送出的那次上屏才出一次。
    let mut held = LifecycleState::new(11, FEEDBACK | HOST_HOLDS_PIECES);
    held.set_traits(&sound, TRAIT_KNOWN);
    cues();
    held.key(&sound, 1);
    assert_eq!(piece(&mut held), 0, "a held piece draws nothing");
    held.key(&sound, 1);
    assert_ne!(commit_once(&mut held, &sound), 0);
    assert_eq!(
        cues(),
        [
            Cue::Key(KeyClass::Space),
            Cue::Key(KeyClass::Space),
            Cue::Commit
        ]
    );
    // 事件照常发：将来的脚本照样看得到这一段的 candidate_selected 和 commit。
    let seen = std::rc::Rc::new(std::cell::RefCell::new(Vec::new()));
    let record = seen.clone();
    held.probe = Some(Box::new(move |event| record.borrow_mut().push(*event)));
    piece(&mut held);
    assert!(seen
        .borrow()
        .iter()
        .any(|event| matches!(event, LifecycleEvent::CandidateSelected(_))));
    assert!(seen
        .borrow()
        .iter()
        .any(|event| matches!(event, LifecycleEvent::Commit { .. })));
    assert_eq!(cues(), []);
    // 没有暂存的宿主：这一段已经进了文档，照常出声。
    let mut direct = LifecycleState::new(12, FEEDBACK);
    direct.set_traits(&sound, TRAIT_KNOWN);
    cues();
    assert_ne!(piece(&mut direct), 0);
    assert_eq!(cues(), [Cue::Commit]);
}

#[test]
fn the_flags_keep_only_what_is_supported() {
    let sound = effect_sound();
    let mut state = LifecycleState::new(5, 0xFFFF_FFFF);
    assert_eq!(state.flags(), SUPPORTED_FLAGS);
    assert_eq!(
        state.set_flags(&sound, COMMIT_OBSERVE_ONLY | 0x2),
        COMMIT_OBSERVE_ONLY
    );
    assert!(!state.feedback());
}

#[test]
fn a_traits_change_is_reported_once() {
    let sound = effect_sound();
    let mut state = LifecycleState::new(6, 0);
    let seen = std::rc::Rc::new(std::cell::RefCell::new(Vec::new()));
    let record = seen.clone();
    state.probe = Some(Box::new(move |event| record.borrow_mut().push(*event)));
    state.set_traits(&sound, TRAIT_KNOWN);
    state.set_traits(&sound, TRAIT_KNOWN);
    state.set_traits(&sound, TRAIT_KNOWN | TRAIT_PRIVATE);
    assert_eq!(
        *seen.borrow(),
        [
            LifecycleEvent::TraitsChanged {
                traits: TRAIT_KNOWN
            },
            LifecycleEvent::TraitsChanged {
                traits: TRAIT_KNOWN | TRAIT_PRIVATE
            },
        ]
    );
}

/// 音乐只归所有者：后激活的会话接管，别的会话停用关不掉它，SECURE 和全屏让它停下，所有者被销毁时让出。会话号取得很大，不和其他测试的会话撞上；只有这个测试在 FEEDBACK 下激活会话。
#[test]
fn music_belongs_to_the_last_activated_session_until_it_goes() {
    let sound = effect_sound();
    let mut first = LifecycleState::new(u64::MAX - 1, FEEDBACK);
    let mut second = LifecycleState::new(u64::MAX - 2, FEEDBACK);
    let mut observing = LifecycleState::new(u64::MAX - 3, 0);
    first.set_active(&sound, true);
    assert_eq!(first.music_wanted(), Some(true));
    second.set_active(&sound, true);
    assert_eq!(first.music_wanted(), None, "the later activation took over");
    assert_eq!(second.music_wanted(), Some(true));
    first.set_active(&sound, false);
    assert_eq!(
        second.music_wanted(),
        Some(true),
        "only the owner turns it off"
    );
    // 不开 FEEDBACK 的会话不参与仲裁。
    observing.set_active(&sound, true);
    assert_eq!(second.music_wanted(), Some(true));
    second.set_traits(&sound, TRAIT_KNOWN | TRAIT_SECURE);
    assert_eq!(second.music_wanted(), Some(false));
    second.set_traits(&sound, TRAIT_KNOWN | TRAIT_FULLSCREEN);
    assert_eq!(second.music_wanted(), Some(false));
    second.set_traits(&sound, TRAIT_KNOWN);
    assert_eq!(second.music_wanted(), Some(true));
    second.set_active(&sound, false);
    assert_eq!(second.music_wanted(), Some(false));
    second.after(
        &sound,
        Call::Destroy,
        idle(),
        idle(),
        DispatchFacts::default(),
        None,
        PageSample::default(),
    );
    assert_eq!(second.music_wanted(), None, "a destroyed owner lets go");
    assert_eq!(MUSIC_OWNER.load(Ordering::Acquire), 0);
}
