use super::{type_text, CandidateSource, Fixture, Session};
use crate::QuickPhraseEntry;

fn visible_phrase_position(session: &Session) -> Option<usize> {
    session
        .snapshot()
        .candidates
        .iter()
        .filter(|row| !row.source.is_placeholder_seat())
        .position(|row| row.word == "合成符号○")
        .map(|index| index + 1)
}

#[test]
fn quick_phrase_position_counts_visible_rows_before_and_after_cloud_answer() {
    let fixture = Fixture::new(
        "CREATE TABLE tbl_1_n(key TEXT,jp TEXT,value TEXT,weight INTEGER);
         INSERT INTO tbl_1_n VALUES('ni','n','你',100),('ni','n','拟',90),
         ('ni','n','妮',80),('ni','n','逆',70),('ni','n','腻',60);",
    );
    for cloud in [false, true] {
        let mut session = fixture.session_with(|options| {
            options.quick_phrase_candidates = true;
            options.quick_phrase_table = vec![QuickPhraseEntry {
                key: "ni".into(),
                text: "合成符号○".into(),
                position: Some(4),
            }];
        });
        session.set_cloud_candidates_enabled(cloud);
        type_text(&mut session, "ni");
        assert_eq!(
            session.snapshot().candidates[1].source == CandidateSource::CloudPending,
            cloud
        );
        assert_eq!(visible_phrase_position(&session), Some(4));
        if cloud {
            let query = session.online_query().expect("合成云候选请求");
            assert!(session.apply_online_candidate(
                &query,
                "合成云候选",
                CandidateSource::CloudSuggestion,
            ));
            assert_eq!(
                session.snapshot().candidates[1].source,
                CandidateSource::CloudSuggestion
            );
            assert_eq!(visible_phrase_position(&session), Some(4));
        }
    }
}
