use super::*;
use crate::user_dictionary::ngram_store::PersonalNgramStore;

#[test]
fn zhuyin_dictionary_prediction_uses_the_readings_of_confirmed_spans() {
    let fixture = Fixture::new(QUANPIN_FIXTURE);
    let zhuyin = zhuyin_dictionary(fixture.path());
    Connection::open(&zhuyin)
        .unwrap()
        .execute_batch(
            "INSERT INTO entries VALUES
                ('ㄋㄧˇ ㄏㄠˇ ㄇㄚ','你好嗎',1000),
                ('ㄋㄧˇ ㄏㄠˇ ㄇㄚ ㄚ','你好嗎啊',500),
                ('ㄌㄧˇ ㄏㄠˇ ㄇㄚ','你好嘛',1200);",
        )
        .unwrap();
    for (nine_key, keys) in [(false, "su3cl3c"), (true, "28c39c9")] {
        let mut session = fixture.session_with(|options| {
            options.scheme = SchemeType::Zhuyin;
            options.zhuyin_dictionary = zhuyin.clone();
            options.next_word_prediction = true;
            options.learning = false;
        });
        session.set_nine_key_enabled(nine_key);
        type_text(&mut session, keys);
        assert!(!session.snapshot().prediction);
        assert_eq!(
            session.command(Command::CommitRaw).commit.as_deref(),
            Some("你好")
        );
        assert_eq!(words(&session), ["嗎", "嗎啊"]);
        assert_eq!(session.select(0).commit.as_deref(), Some("嗎"));
        assert_eq!(words(&session), ["啊"]);
    }
}

#[test]
fn cantonese_dictionary_prediction_extends_the_selected_reading_and_word() {
    let fixture = Fixture::new(QUANPIN_FIXTURE);
    let cantonese = cantonese_dictionary(fixture.path());
    Connection::open(&cantonese)
        .unwrap()
        .execute_batch(
            "INSERT INTO entries VALUES ('nei hou aa','你好呀',800),
                 ('nei hoeng','你向',700),('lei hou','你號',9000);",
        )
        .unwrap();
    let mut session = fixture.session_with(|options| {
        options.scheme = SchemeType::Cantonese;
        options.cantonese_dictionary = cantonese;
        options.next_word_prediction = true;
        options.learning = false;
    });
    type_text(&mut session, "nei");
    assert_eq!(
        session.command(Command::CommitCandidate).commit.as_deref(),
        Some("你")
    );
    assert_eq!(words(&session), ["好", "好呀", "向"]);
    assert!(session
        .snapshot()
        .candidates
        .iter()
        .all(|row| row.canonical_pinyin.is_empty()));
    assert_eq!(session.select(0).commit.as_deref(), Some("好"));
    assert_eq!(words(&session), ["呀"]);
}

#[test]
fn cantonese_dictionary_prediction_continues_the_original_before_output_conversion() {
    let fixture = Fixture::new(QUANPIN_FIXTURE);
    let cantonese = cantonese_dictionary(fixture.path());
    Connection::open(&cantonese)
        .unwrap()
        .execute_batch(
            "UPDATE entries SET weight = 6000 WHERE key='nei' AND text='妳';
             INSERT INTO entries VALUES ('nei hou','妳號',5000),('nei hou maa','妳號碼',100);",
        )
        .unwrap();
    let mut session = fixture.session_with(|options| {
        options.scheme = SchemeType::Cantonese;
        options.cantonese_dictionary = cantonese;
        options.cantonese_output_conversion =
            Some(crate::TextConversion(synthetic_cantonese_simplification));
        options.next_word_prediction = true;
        options.learning = false;
    });
    type_text(&mut session, "nei");
    assert_eq!(
        select_word(&mut session, "你").commit.as_deref(),
        Some("你")
    );
    assert_eq!(words(&session), ["号", "号碼", "好"]);
    assert_eq!(session.select(0).commit.as_deref(), Some("号"));
    assert_eq!(words(&session), ["碼"]);
}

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
    let store = PersonalNgramStore::for_journal(&fixture.journal());
    assert!(store
        .next_words("你", 8)
        .iter()
        .any(|(word, _)| word == "好"));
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
        let store = PersonalNgramStore::for_journal(&fixture.journal());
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
                assert!(store.next_words("你", 8).is_empty());
                type_text(&mut session, hao);
                assert_eq!(
                    session.command(Command::CommitRaw).commit.as_deref(),
                    Some("好")
                );
                assert!(store
                    .next_words("你", 8)
                    .iter()
                    .any(|(word, _)| word == "好"));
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
            let (first_key, next_key, next_word) = if scheme == SchemeType::Cantonese {
                ("nei", "ngo", "我")
            } else {
                ("su3", "xu3", "李")
            };
            for (code, word) in [(first_key, "你"), (next_key, next_word), (first_key, "你")] {
                type_text(&mut session, code);
                assert_eq!(
                    session.command(Command::CommitCandidate).commit.as_deref(),
                    Some(word)
                );
                if !enabled || !allowed {
                    assert!(!session.snapshot().prediction);
                }
            }
            assert!(!words(&session).iter().any(|word| word == next_word));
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
    assert!(!session.snapshot().prediction);
    type_text(&mut session, "su3");
    assert_eq!(
        session.command(Command::CommitRaw).commit.as_deref(),
        Some("你")
    );
    assert_eq!(words(&session), ["好"]);
    let store = PersonalNgramStore::for_journal(&fixture.journal());
    assert!(store.next_words("你", 8).is_empty());
    assert!(store.next_words("好", 8).is_empty());
}
