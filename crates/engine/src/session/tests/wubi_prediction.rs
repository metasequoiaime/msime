use super::*;
use crate::WubiProfileKind;

const MIXED_DICTIONARY: &str = "\
CREATE TABLE wubi86(key TEXT,value TEXT,weight INTEGER);
INSERT INTO wubi86 VALUES ('aa','式',100),('ii','小',100);
CREATE TABLE tbl_1_d(key TEXT,jp TEXT,value TEXT,weight INTEGER);
INSERT INTO tbl_1_d VALUES ('da','d','大',100);";

#[test]
fn mixed_wubi_prediction_learns_transitions_across_candidate_sources() {
    for (learning, personal, is_private) in [
        (true, true, false),
        (false, true, false),
        (true, false, false),
        (true, true, true),
    ] {
        let fixture = Fixture::new(MIXED_DICTIONARY);
        let mut session = fixture.session_with(|options| {
            options.scheme = SchemeType::Wubi;
            options.wubi.mixed_pinyin = true;
            options.next_word_prediction = true;
            options.learning = learning;
            options.personal_context = personal;
        });
        let store = crate::user_dictionary::ngram_store::PersonalNgramStore::for_journal(
            &fixture.journal(),
        );
        pick(&mut session, false, "aa", "式");
        assert!(!session.snapshot().prediction);
        if is_private {
            session.set_prediction_allowed(false);
        }
        type_text(&mut session, "da");
        let index = index_of(&session, "大");
        assert_eq!(
            session.snapshot().candidates[index].scheme,
            SchemeType::Quanpin
        );
        assert_eq!(session.select(index).commit.as_deref(), Some("大"));
        if is_private {
            session.set_prediction_allowed(true);
        }
        pick(&mut session, false, "aa", "式");

        let learns = learning && personal && !is_private;
        assert_eq!(session.snapshot().prediction, learns);
        let after_mixed = store.next_words("大", 8);
        if learns {
            assert_eq!(words(&session), ["大"]);
            assert_eq!(after_mixed[0].0, "式");
            assert_eq!(session.select(0).commit.as_deref(), Some("大"));
        } else {
            assert!(store.next_words("式", 8).is_empty());
            assert!(after_mixed.is_empty());
        }
    }
}

#[test]
fn wubi_reverse_lookup_does_not_record_prediction_transitions() {
    let fixture = Fixture::new(MIXED_DICTIONARY);
    let mut session = fixture.session_with(|options| {
        options.scheme = SchemeType::Wubi;
        options.wubi.mixed_pinyin = false;
        options.wubi.z_wildcard = false;
        options.next_word_prediction = true;
    });
    pick(&mut session, false, "aa", "式");
    type_text(&mut session, "zda");
    assert!(session.input.engine.wubi_pinyin_lookup_active());
    assert_eq!(
        select_word(&mut session, "大").commit.as_deref(),
        Some("大")
    );
    pick(&mut session, false, "aa", "式");
    assert!(!session.snapshot().prediction);
    let store =
        crate::user_dictionary::ngram_store::PersonalNgramStore::for_journal(&fixture.journal());
    assert!(store.next_words("式", 8).is_empty());
    assert!(store.next_words("大", 8).is_empty());
}

#[test]
fn a_mixed_pinyin_pick_closes_and_counts_the_open_wubi_phrase() {
    let fixture = Fixture::new(MIXED_DICTIONARY);
    let mut session = fixture.session_with(|options| {
        options.scheme = SchemeType::Wubi;
        options.wubi.mixed_pinyin = true;
        options.next_word_prediction = true;
    });
    pick(&mut session, false, "aa", "式");
    pick(&mut session, false, "ii", "小");
    assert_eq!(session.input.chain.last_pick.as_ref().unwrap().word, "式小");
    pick(&mut session, false, "da", "大");
    assert!(session.input.chain.last_pick.is_none());
    assert_eq!(
        count(
            &fixture.journal(),
            "SELECT count FROM pick_transitions WHERE previous_key='wubi-run' AND key='式小'"
        ),
        1
    );
}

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

#[test]
fn wubi_dictionary_prediction_continues_the_committed_prefix_on_both_layouts() {
    let fixture = Fixture::new(
        "CREATE TABLE wubi86(key TEXT,value TEXT,weight INTEGER);
         CREATE INDEX idx_wubi86_value ON wubi86(value);
         INSERT INTO wubi86 VALUES
             ('aa','𠮷',100),('bb','𠮷祥',90),('bc','𠮷祥',70),('cc','𠮷祥如意',80),
             ('dd','𠮷兆',60),('ee','𠮸祥',100),('ff','𠮷abc',100);",
    );
    for grid in [false, true] {
        let mut session = fixture.session_with(|options| {
            options.scheme = SchemeType::Wubi;
            options.next_word_prediction = true;
            options.learning = false;
        });
        if grid {
            session.set_key_grid(Some(KeyGrid::FourteenKey));
        }
        pick(&mut session, grid, "aa", "𠮷");
        assert_eq!(words(&session), ["祥", "祥如意", "兆"]);
        assert!(session
            .snapshot()
            .candidates
            .iter()
            .all(|row| row.canonical_pinyin.is_empty()));
        assert_eq!(session.select(0).commit.as_deref(), Some("祥"));
        assert_eq!(words(&session), ["如意"]);
        assert_eq!(session.select(0).commit.as_deref(), Some("如意"));
        assert!(!session.snapshot().prediction);
    }
}

#[test]
fn wubi_dictionary_prediction_reads_only_the_active_indexed_profile() {
    let fixture = Fixture::new(
        "CREATE TABLE wubi86(key TEXT,value TEXT,weight INTEGER);
         CREATE INDEX idx_wubi86_value ON wubi86(value);
         INSERT INTO wubi86 VALUES ('aa','式',100),('bb','式样',100);
         CREATE TABLE wubi98(key TEXT,value TEXT,weight INTEGER);
         CREATE INDEX idx_wubi98_value ON wubi98(value);
         INSERT INTO wubi98 VALUES ('aa','式',100),('bb','式微',100);
         CREATE TABLE wubixsj(key TEXT,value TEXT,weight INTEGER);
         CREATE INDEX idx_wubixsj_value ON wubixsj(value);
         INSERT INTO wubixsj VALUES ('aa','式',100),('bb','式子',100);",
    );
    for (profile, expected) in [
        (WubiProfileKind::Wubi86, &["样"][..]),
        (WubiProfileKind::Wubi98, &["微"][..]),
        (WubiProfileKind::WubiXsj, &["子"][..]),
    ] {
        let mut session = fixture.session_with(|options| {
            options.scheme = SchemeType::Wubi;
            options.wubi.profile = profile;
            options.next_word_prediction = true;
            options.learning = false;
        });
        pick(&mut session, false, "aa", "式");
        assert_eq!(words(&session), expected);
    }
}

#[test]
fn unindexed_wubi_dictionary_leaves_personal_prediction_available() {
    let fixture = Fixture::new(
        "CREATE TABLE wubi86(key TEXT,value TEXT,weight INTEGER);
         INSERT INTO wubi86 VALUES ('aa','式',100),('bb','式微',100);",
    );
    let store =
        crate::user_dictionary::ngram_store::PersonalNgramStore::for_journal(&fixture.journal());
    store
        .record(&[crate::lattice::personal::PersonalTransition {
            earlier: String::new(),
            previous: "式".into(),
            word: "合成词".into(),
            times: 3,
        }])
        .unwrap();
    let mut session = fixture.session_with(|options| {
        options.scheme = SchemeType::Wubi;
        options.next_word_prediction = true;
    });
    pick(&mut session, false, "aa", "式");
    assert_eq!(words(&session), ["合成词"]);
}

#[test]
fn mixed_wubi_prediction_uses_the_selected_words_own_dictionary() {
    let fixture = Fixture::new(
        "CREATE TABLE wubi86(key TEXT,value TEXT,weight INTEGER);
         CREATE INDEX idx_wubi86_value ON wubi86(value);
         INSERT INTO wubi86 VALUES ('chi','丙',100),('aa','丙甲',100),('bb','吃菜',100);
         CREATE TABLE tbl_1_c(key TEXT,jp TEXT,value TEXT,weight INTEGER);
         INSERT INTO tbl_1_c VALUES ('chi','c','吃',100);
         CREATE TABLE tbl_2_c(key TEXT,jp TEXT,value TEXT,weight INTEGER);
         INSERT INTO tbl_2_c VALUES ('chi''fan','cf','吃饭',100);",
    );
    let mut session = fixture.session_with(|options| {
        options.scheme = SchemeType::Wubi;
        options.wubi.mixed_pinyin = true;
        options.next_word_prediction = true;
        options.learning = false;
    });
    pick(&mut session, false, "chi", "吃");
    assert_eq!(words(&session), ["饭"]);
    pick(&mut session, false, "chi", "丙");
    assert_eq!(words(&session), ["甲"]);
}

#[test]
fn wubi_dictionary_prediction_respects_host_permission_and_the_switch() {
    let fixture = Fixture::new(
        "CREATE TABLE wubi86(key TEXT,value TEXT,weight INTEGER);
         CREATE INDEX idx_wubi86_value ON wubi86(value);
         INSERT INTO wubi86 VALUES ('aa','式',100),('bb','式微',100);",
    );
    for (enabled, allowed) in [(false, true), (true, false), (true, true)] {
        let mut session = fixture.session_with(|options| {
            options.scheme = SchemeType::Wubi;
            options.next_word_prediction = enabled;
            options.learning = false;
        });
        session.set_prediction_allowed(allowed);
        pick(&mut session, false, "aa", "式");
        assert_eq!(session.snapshot().prediction, enabled && allowed);
    }
}
