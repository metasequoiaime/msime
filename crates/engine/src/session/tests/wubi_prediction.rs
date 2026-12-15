use super::*;

const DICTIONARY: &str = "CREATE TABLE wubi86(key TEXT,value TEXT,weight INTEGER);\
INSERT INTO wubi86 VALUES('aa','式',100),('dd','大',100);";

fn pick(session: &mut Session, grid: bool, code: &str, word: &str) {
    if grid {
        for letter in code.bytes() {
            assert!(session.grid_key(letter).handled);
        }
    } else {
        type_text(session, code);
    }
    assert_eq!(select_word(session, word).commit.as_deref(), Some(word));
}

#[test]
fn next_word_prediction_learns_from_wubi_picks_on_both_layouts() {
    for grid in [false, true] {
        for (learning, personal_context) in [(true, true), (false, true), (true, false)] {
            let fixture = Fixture::new(DICTIONARY);
            let mut session = fixture.session_with(|options| {
                options.scheme = SchemeType::Wubi;
                options.next_word_prediction = true;
                options.learning = learning;
                options.personal_context = personal_context;
            });
            if grid {
                session.set_key_grid(Some(KeyGrid::FourteenKey));
            }
            pick(&mut session, grid, "aa", "式");
            assert!(!session.snapshot().prediction);
            pick(&mut session, grid, "dd", "大");
            pick(&mut session, grid, "aa", "式");
            let view = session.snapshot();
            assert_eq!(view.prediction, learning && personal_context, "grid={grid}");
            if view.prediction {
                assert_eq!(view.candidates[0].word, "大");
                assert_eq!(session.select(0).commit.as_deref(), Some("大"));
            }
        }
    }
}

#[test]
fn wubi_prediction_pause_preserves_the_longer_word_learning_run() {
    for grid in [false, true] {
        let fixture = Fixture::new(DICTIONARY);
        let mut session = fixture.session_with(|options| {
            options.scheme = SchemeType::Wubi;
            options.next_word_prediction = true;
        });
        let clock = TestClock::install(&mut session);
        if grid {
            session.set_key_grid(Some(KeyGrid::FourteenKey));
        }
        pick(&mut session, grid, "aa", "式");
        clock.advance(Duration::from_secs(9));
        pick(&mut session, grid, "dd", "大");
        assert_eq!(session.input.chain.last_pick.as_ref().unwrap().word, "式大");
        pick(&mut session, grid, "aa", "式");
        assert!(!session.snapshot().prediction, "grid={grid}");
    }
}

#[test]
fn wubi_does_not_record_prediction_transitions_without_allowed_prediction() {
    for use_private_session in [false, true] {
        let fixture = Fixture::new(DICTIONARY);
        let mut session = fixture.session_with(|options| {
            options.scheme = SchemeType::Wubi;
            options.next_word_prediction = use_private_session;
        });
        pick(&mut session, false, "aa", "式");
        if use_private_session {
            session.set_prediction_allowed(false);
        }
        pick(&mut session, false, "dd", "大");
        if use_private_session {
            session.set_prediction_allowed(true);
        }
        pick(&mut session, false, "aa", "式");
        let store = crate::user_dictionary::ngram_store::PersonalNgramStore::for_journal(
            &fixture.journal(),
        );
        assert!(store.next_words("式", 8).is_empty());
        assert!(store.next_words("大", 8).is_empty());
    }
}
