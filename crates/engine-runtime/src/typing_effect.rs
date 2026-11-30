//! Typing effects: the combo of one session, and the one integer `msime_client_typing_effect` answers a host with.
//!
//! The host draws; this only counts. Everything here is integer arithmetic on the session's own `Cell`, so the call costs the key path no lock, no allocation and no disk. Playing the tier-up sound is the caller's business: [`advance`] only reports it due with [`ANSWER_TIER_SOUND`].

use std::cell::Cell;
use std::time::{Duration, Instant};

/// A combo starts over after the keyboard has been quiet this long, as a melody does (client-services asserts that the two stay equal).
pub const COMBO_IDLE_RESET_MILLIS: u64 = 3_000;
/// Combo counts that move it up a tier, lowest first.
pub const COMBO_MILESTONES: [u32; 4] = [10, 25, 50, 100];

/// The event code of a backspace key, as `msime_client_key_sound` numbers its key classes (0 default, 1 space, 2 enter, 3 backspace).
pub const EVENT_KEY_BACKSPACE: u32 = 3;
/// Event codes, in the low byte of the call's `event`. 0-3 are `KeyClass` codes, as `msime_client_key_sound` takes them.
pub const EVENT_COMMIT: u32 = 4;
pub const EVENT_BACKSPACE: u32 = 5;
/// The low byte of `event` that holds the code.
const EVENT_CODE: u32 = 0xFF;
/// Flag: the key is an auto-repeat of a held key. It is drawn but not counted.
pub const FLAG_AUTO_REPEAT: u32 = 1 << 8;
/// Flag: the host's own rules keep sounds quiet right now (a full-screen foreground application on Windows). The tier-up sound is neither queued nor reported due.
pub const FLAG_MUTED: u32 = 1 << 9;

/// Answer bits 0-15: the combo count, saturating at 65535; 0 while the combo counter is off.
pub const ANSWER_COUNT: u32 = 0xFFFF;
/// Answer bit 16: this key moved the combo up a tier.
pub const ANSWER_TIER_UP: u32 = 1 << 16;
/// Answer bits 17-19: `EffectStyle::code` of the resolved effect, the selected effect pack's style when there is one.
pub const ANSWER_STYLE_SHIFT: u32 = 17;
/// Answer bit 20: the tier-up sound is due. The macOS, Windows and Linux player has already queued it; a host that plays packs itself plays the key pack's commit sample raised by `TIER_SEMITONES` per tier.
pub const ANSWER_TIER_SOUND: u32 = 1 << 20;

/// Semitones the tier-up sound rises per tier, so the fourth tier is an octave up.
pub const TIER_SEMITONES: u8 = 3;

/// `EffectStyle::code` of the `Off` style: no effect is drawn.
pub const STYLE_OFF: u32 = 0;

/// What [`advance`] needs of a session's sound settings.
#[derive(Clone, Copy, Debug, Default, PartialEq, Eq)]
pub struct EffectSettings {
    /// `EffectStyle::code` of the resolved typing effect; [`STYLE_OFF`] draws nothing.
    pub style: u32,
    /// Count consecutive keys and report the count.
    pub combo_counter: bool,
    /// A combo reaching a new tier plays the tier-up sound: the combo counter and its tier sound are both on.
    pub tier_sound: bool,
}

/// A run of keys without a pause or a backspace.
#[derive(Clone, Copy, Debug, Default, PartialEq, Eq)]
pub struct Combo {
    count: u32,
    last: Option<Instant>,
    /// How many of `COMBO_MILESTONES` the count has reached.
    tier: u8,
}

impl Combo {
    /// How many of `COMBO_MILESTONES` the count has reached.
    pub fn tier(&self) -> u8 {
        self.tier
    }

    /// Start over when the keyboard has been quiet for `COMBO_IDLE_RESET_MILLIS`.
    fn expire(&mut self, now: Instant) {
        let idle = Duration::from_millis(COMBO_IDLE_RESET_MILLIS);
        if self
            .last
            .is_some_and(|last| now.saturating_duration_since(last) >= idle)
        {
            *self = Self::default();
        }
    }

    /// Count one key. True when the key reached a milestone.
    fn key(&mut self, now: Instant) -> bool {
        self.count = self.count.saturating_add(1);
        self.last = Some(now);
        let tier = COMBO_MILESTONES
            .iter()
            .filter(|milestone| self.count >= **milestone)
            .count() as u8;
        let reached = tier > self.tier;
        self.tier = tier;
        reached
    }
}

/// Count `event` into `combo` under `settings` and pack what the host draws. 0 when the typing effect and the combo counter are both off, and for an event code it does not know.
pub fn advance(settings: &EffectSettings, combo: &Cell<Combo>, event: u32, now: Instant) -> u32 {
    let code = event & EVENT_CODE;
    if code > EVENT_BACKSPACE {
        return 0;
    }
    if settings.style == STYLE_OFF && !settings.combo_counter {
        combo.set(Combo::default());
        return 0;
    }
    let mut current = combo.get();
    current.expire(now);
    let mut reached = false;
    if !settings.combo_counter || code == EVENT_KEY_BACKSPACE || code == EVENT_BACKSPACE {
        current = Combo::default();
    } else if code != EVENT_COMMIT && event & FLAG_AUTO_REPEAT == 0 {
        reached = current.key(now);
    }
    combo.set(current);
    let mut answer = current.count.min(ANSWER_COUNT) | settings.style << ANSWER_STYLE_SHIFT;
    if reached {
        answer |= ANSWER_TIER_UP;
        if settings.tier_sound && event & FLAG_MUTED == 0 {
            answer |= ANSWER_TIER_SOUND;
        }
    }
    answer
}

#[cfg(test)]
mod tests {
    use super::*;

    /// `EffectStyle::code` of the other styles.
    const FLASH: u32 = 1;
    const SPARKS: u32 = 2;
    const POWER_MODE: u32 = 3;

    /// Settings and a combo, standing in for a session.
    struct Session {
        settings: EffectSettings,
        combo: Cell<Combo>,
    }

    fn session(style: u32, counter: bool, tier_sound: bool) -> Session {
        Session {
            settings: EffectSettings {
                style,
                combo_counter: counter,
                tier_sound: counter && tier_sound,
            },
            combo: Cell::default(),
        }
    }

    fn typing_effect(session: &Session, event: u32, now: Instant) -> u32 {
        advance(&session.settings, &session.combo, event, now)
    }

    fn count(answer: u32) -> u32 {
        answer & ANSWER_COUNT
    }

    #[test]
    fn effects_off_answer_nothing_and_keep_no_combo() {
        let sound = session(STYLE_OFF, false, true);
        let now = Instant::now();
        for code in 0..=EVENT_BACKSPACE {
            assert_eq!(typing_effect(&sound, code, now), 0, "{code}");
        }
        assert_eq!(sound.combo.get(), Combo::default());
        let flash = session(FLASH, true, false);
        assert_eq!(typing_effect(&flash, 6, now), 0, "unknown event");
        assert_eq!(typing_effect(&flash, 0xFF, now), 0, "unknown event");
    }

    #[test]
    fn the_style_is_drawn_without_a_count_while_the_counter_is_off() {
        let sound = session(POWER_MODE, false, true);
        let now = Instant::now();
        for _ in 0..20 {
            let answer = typing_effect(&sound, 0, now);
            assert_eq!(answer, 3 << ANSWER_STYLE_SHIFT);
        }
        assert_eq!(
            typing_effect(&sound, EVENT_COMMIT, now),
            3 << ANSWER_STYLE_SHIFT
        );
    }

    #[test]
    fn keys_count_and_backspace_or_a_pause_start_over() {
        let sound = session(SPARKS, true, false);
        let start = Instant::now();
        let at = |millis| start + Duration::from_millis(millis);
        for index in 1..=4u32 {
            let answer = typing_effect(&sound, index % 3, at(u64::from(index) * 100));
            assert_eq!(count(answer), index);
            assert_eq!(answer >> ANSWER_STYLE_SHIFT & 0b111, 2);
        }
        // A commit and an auto-repeated key are drawn but not counted.
        assert_eq!(count(typing_effect(&sound, EVENT_COMMIT, at(500))), 4);
        assert_eq!(count(typing_effect(&sound, FLAG_AUTO_REPEAT, at(600))), 4);
        // Backspace, by its key class or its own event, starts over.
        assert_eq!(count(typing_effect(&sound, 3, at(700))), 0);
        assert_eq!(count(typing_effect(&sound, 0, at(800))), 1);
        assert_eq!(count(typing_effect(&sound, EVENT_BACKSPACE, at(900))), 0);
        assert_eq!(count(typing_effect(&sound, 0, at(1_000))), 1);
        // Just under the idle reset carries on; a pause of the full length starts again.
        assert_eq!(count(typing_effect(&sound, 0, at(1_000 + 2_999))), 2);
        assert_eq!(count(typing_effect(&sound, 0, at(3_999 + 3_000))), 1);
        // A commit after a pause reports the combo already over.
        assert_eq!(count(typing_effect(&sound, EVENT_COMMIT, at(20_000))), 0);
    }

    #[test]
    fn milestones_move_the_combo_up_a_tier_once_each() {
        let sound = session(FLASH, true, false);
        let start = Instant::now();
        let mut tier_ups = Vec::new();
        for index in 1..=120u32 {
            let answer = typing_effect(&sound, 0, start + Duration::from_millis(u64::from(index)));
            assert_eq!(count(answer), index);
            assert_eq!(answer & ANSWER_TIER_SOUND, 0, "the tier sound is off");
            if answer & ANSWER_TIER_UP != 0 {
                tier_ups.push(index);
            }
        }
        assert_eq!(tier_ups, COMBO_MILESTONES);
        assert_eq!(sound.combo.get().tier, 4);
        // Starting over earns every tier again.
        typing_effect(&sound, EVENT_BACKSPACE, start + Duration::from_millis(200));
        let tier_ups = (1..=10u64)
            .filter(|index| {
                typing_effect(&sound, 0, start + Duration::from_millis(200 + index))
                    & ANSWER_TIER_UP
                    != 0
            })
            .count();
        assert_eq!(tier_ups, 1);
    }

    #[test]
    fn the_tier_sound_is_due_only_when_switched_on_and_not_muted() {
        let start = Instant::now();
        let tenth = |sound: &Session, flags: u32| {
            for index in 1..10u64 {
                typing_effect(sound, 0, start + Duration::from_millis(index));
            }
            typing_effect(sound, flags, start + Duration::from_millis(10))
        };
        let on = session(FLASH, true, true);
        let answer = tenth(&on, 0);
        assert_eq!(count(answer), 10);
        assert_ne!(answer & ANSWER_TIER_UP, 0);
        assert_ne!(answer & ANSWER_TIER_SOUND, 0);
        let muted = session(FLASH, true, true);
        let answer = tenth(&muted, FLAG_MUTED);
        assert_ne!(answer & ANSWER_TIER_UP, 0, "still drawn");
        assert_eq!(answer & ANSWER_TIER_SOUND, 0, "but not heard");
        // The counter alone still counts and reports tiers with the style off.
        let counter_only = session(STYLE_OFF, true, false);
        let answer = tenth(&counter_only, 0);
        assert_eq!(answer, 10 | ANSWER_TIER_UP);
    }

    #[test]
    fn a_count_beyond_sixteen_bits_saturates_without_touching_the_flags() {
        let sound = session(FLASH, true, false);
        let now = Instant::now();
        sound.combo.set(Combo {
            count: 70_000,
            last: Some(now),
            tier: 4,
        });
        assert_eq!(
            typing_effect(&sound, 0, now),
            ANSWER_COUNT | 1 << ANSWER_STYLE_SHIFT
        );
    }
}
