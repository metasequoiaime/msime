//! Typing effects: each session's combo, and the one integer `msime_client_typing_effect` answers a host with.
//!
//! The combo arithmetic and the answer bits live in `msime_engine_runtime::typing_effect`; this adapts a session's `SoundSettings` to it and queues the tier-up sound, through the same bounded `try_send` the key sounds use.

use super::{tier_up, KeyClass, SessionSound, SoundSettings};
#[cfg(not(any(target_os = "ios", target_os = "android", target_env = "ohos")))]
pub(crate) use msime_engine_runtime::typing_effect::TIER_SEMITONES;
use msime_engine_runtime::typing_effect::{
    advance, EffectSettings, ANSWER_TIER_SOUND, EVENT_KEY_BACKSPACE,
};
pub(crate) use msime_engine_runtime::typing_effect::{
    Combo, EVENT_COMMIT, FLAG_AUTO_REPEAT, FLAG_MUTED,
};
use std::time::Instant;

// The engine-runtime core numbers the backspace key class as host-api does.
const _: () = assert!(KeyClass::Backspace as u32 == EVENT_KEY_BACKSPACE);

/// What the combo core reads of a session's sound settings.
fn effect_settings(settings: &SoundSettings) -> EffectSettings {
    EffectSettings {
        style: settings.effect.style.code(),
        combo_counter: settings.combo_counter,
        tier_sound: settings.tier_sound(),
    }
}

/// Count `event` into the session's combo and pack what the host draws, queueing the tier-up sound when it is due. 0 when the typing effect and the combo counter are both off, and for an event code it does not know.
pub(crate) fn typing_effect(sound: &SessionSound, event: u32, now: Instant) -> u32 {
    let answer = advance(&effect_settings(&sound.settings), &sound.combo, event, now);
    if answer & ANSWER_TIER_SOUND != 0 {
        tier_up(sound, sound.combo.get().tier());
    }
    answer
}

#[cfg(test)]
mod tests {
    use super::*;
    use msime_client_services::plugins::effect_pack::TypingEffect;
    use msime_client_services::plugins::EffectStyle;
    use msime_engine_runtime::typing_effect::{ANSWER_COUNT, ANSWER_STYLE_SHIFT, STYLE_OFF};

    fn count(answer: u32) -> u32 {
        answer & ANSWER_COUNT
    }

    #[test]
    fn the_off_style_is_the_cores_off_style() {
        assert_eq!(EffectStyle::Off.code(), STYLE_OFF);
        let settings = SoundSettings {
            effect: TypingEffect::from_preferences(EffectStyle::Sparks, 50),
            combo_counter: true,
            combo_tier_sound: false,
            ..SoundSettings::default()
        };
        assert_eq!(
            effect_settings(&settings),
            EffectSettings {
                style: 2,
                combo_counter: true,
                tier_sound: false,
            }
        );
    }

    #[test]
    fn a_settings_change_keeps_the_combo() {
        let mut sound = SessionSound::new(SoundSettings {
            effect: TypingEffect::from_preferences(EffectStyle::Flash, 50),
            combo_counter: true,
            ..SoundSettings::default()
        });
        let now = Instant::now();
        typing_effect(&sound, 0, now);
        typing_effect(&sound, 0, now);
        sound.update(SoundSettings {
            effect: TypingEffect::from_preferences(EffectStyle::Sparks, 50),
            combo_counter: true,
            ..SoundSettings::default()
        });
        let answer = typing_effect(&sound, 0, now);
        assert_eq!(count(answer), 3);
        assert_eq!(answer >> ANSWER_STYLE_SHIFT, 2);
    }
}
