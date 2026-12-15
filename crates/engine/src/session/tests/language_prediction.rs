use super::*;
use crate::user_dictionary::ngram_store::PersonalNgramStore;

#[test]
fn cantonese_personal_prediction_uses_words_committed_during_partial_selection() {
    let fixture = Fixture::new(QUANPIN_FIXTURE);
    let mut session = fixture.session_with(|options| {
        options.scheme = SchemeType::Cantonese;
        options.cantonese_dictionary = cantonese_dictionary(fixture.path());
        options.next_word_prediction = true;
        options.personal_context = true;
    });
    type_text(&mut session, "neihou");
    assert_eq!(
        select_word(&mut session, "你").commit.as_deref(),
        Some("你")
    );
    let remaining = session.snapshot();
    assert_eq!(remaining.editing_text, "hou");
    assert!(!remaining.prediction);
    assert_eq!(
        select_word(&mut session, "好").commit.as_deref(),
        Some("好")
    );
    type_text(&mut session, "nei");
    assert_eq!(
        select_word(&mut session, "你").commit.as_deref(),
        Some("你")
    );
    assert!(session.snapshot().prediction);
    assert_eq!(words(&session), ["好"]);
    assert_eq!(session.select(0).commit.as_deref(), Some("好"));
}

#[test]
fn zhuyin_personal_prediction_waits_for_conversion_commit() {
    for (nine_key, ni, hao) in [(false, "su3", "cl3"), (true, "28c", "39c")] {
        let fixture = Fixture::new(QUANPIN_FIXTURE);
        let mut session = fixture.session_with(|options| {
            options.scheme = SchemeType::Zhuyin;
            options.zhuyin_dictionary = zhuyin_dictionary(fixture.path());
            options.next_word_prediction = true;
            options.personal_context = true;
        });
        session.set_nine_key_enabled(nine_key);
        for round in 0..2 {
            type_text(&mut session, ni);
            assert!(session.command(Command::ConvertHanja).handled);
            assert!(select_word(&mut session, "你").commit.is_none());
            assert!(!session.snapshot().prediction);
            let command = if round == 0 {
                Command::CommitRaw
            } else {
                Command::CommitCandidate
            };
            assert_eq!(session.command(command).commit.as_deref(), Some("你"));
            if round == 0 {
                assert!(!session.snapshot().prediction);
                type_text(&mut session, hao);
                assert_eq!(
                    session.command(Command::CommitRaw).commit.as_deref(),
                    Some("好")
                );
            }
        }
        assert!(session.snapshot().prediction, "nine_key={nine_key}");
        assert_eq!(words(&session), ["好"]);
        assert_eq!(session.select(0).commit.as_deref(), Some("好"));
    }
}

#[test]
fn language_prediction_respects_learning_and_privacy_boundaries() {
    for scheme in [SchemeType::Cantonese, SchemeType::Zhuyin] {
        for (enabled, learning, personal, allowed) in [
            (false, true, true, true),
            (true, false, true, true),
            (true, true, false, true),
            (true, true, true, false),
        ] {
            let fixture = Fixture::new(QUANPIN_FIXTURE);
            let mut session = fixture.session_with(|options| {
                options.scheme = scheme;
                options.cantonese_dictionary = cantonese_dictionary(fixture.path());
                options.zhuyin_dictionary = zhuyin_dictionary(fixture.path());
                options.next_word_prediction = enabled;
                options.learning = learning;
                options.personal_context = personal;
            });
            let store = PersonalNgramStore::for_journal(&fixture.journal());
            session.set_prediction_allowed(allowed);
            let (ni, hao) = if scheme == SchemeType::Cantonese {
                ("nei", "hou")
            } else {
                ("su3", "cl3")
            };
            for (code, word) in [(ni, "你"), (hao, "好"), (ni, "你")] {
                type_text(&mut session, code);
                assert_eq!(
                    session.command(Command::CommitCandidate).commit.as_deref(),
                    Some(word)
                );
                assert!(!session.snapshot().prediction);
            }
            assert!(store.next_words("你", 8).is_empty());
        }
    }
}

#[test]
fn zhuyin_commit_without_learning_breaks_prediction_context() {
    let fixture = Fixture::new(QUANPIN_FIXTURE);
    let mut session = fixture.session_with(|options| {
        options.scheme = SchemeType::Zhuyin;
        options.zhuyin_dictionary = zhuyin_dictionary(fixture.path());
        options.next_word_prediction = true;
        options.personal_context = true;
    });
    type_text(&mut session, "su3");
    assert_eq!(
        session.command(Command::CommitRaw).commit.as_deref(),
        Some("你")
    );
    type_text(&mut session, "cl3");
    assert_eq!(
        session
            .command(Command::CommitRawWithoutLearning)
            .commit
            .as_deref(),
        Some("好")
    );
    type_text(&mut session, "su3");
    assert_eq!(
        session.command(Command::CommitRaw).commit.as_deref(),
        Some("你")
    );
    assert!(!session.snapshot().prediction);
    let store = PersonalNgramStore::for_journal(&fixture.journal());
    assert!(store.next_words("你", 8).is_empty());
    assert!(store.next_words("好", 8).is_empty());
}
