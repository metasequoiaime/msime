use super::*;

/// `demote` 为假是出厂默认：辅助码只筛选和重排，原首选在命中组里保持原位；为真时原首选退到其他命中行之后。
#[test]
fn xiaohe_helpcode_demotes_the_previous_first_only_when_enabled() {
    let fixture = Fixture::new(
        "CREATE TABLE tbl_1_h(key TEXT,jp TEXT,value TEXT,weight INTEGER);\
         INSERT INTO tbl_1_h VALUES('he','h','合',200),('he','h','何',100);\
         CREATE TABLE tbl_1_s(key TEXT,jp TEXT,value TEXT,weight INTEGER);\
         INSERT INTO tbl_1_s VALUES('shi','s','是',200),('shi','s','时',100);",
    );
    std::fs::write(
        fixture.path().join("helpcodes/zrm_helpcode_big_unique.txt"),
        "合=rk\n何=rk\n是=or\n时=oc\n",
    )
    .unwrap();
    for (demote, mid) in [(false, false), (false, true), (true, false), (true, true)] {
        for (raw, typed, first, demoted) in [
            ("he", "R", "合", "何"),
            ("he", "RK", "合", "何"),
            ("he", "rK", "合", "何"),
            ("ui", "O", "是", "时"),
        ] {
            // 末尾直接协议的两码顺序是 rK；句中大写段的两码顺序是 RK。
            if !mid && typed == "RK" {
                continue;
            }
            let expected = if demote { demoted } else { first };
            let mut session = fixture.session_with(|options| {
                options.scheme = SchemeType::Shuangpin;
                options.shuangpin_profile = ShuangpinProfileKind::Xiaohe;
                options.shuangpin_helpcode_modes.mid_sentence = mid;
                options.shuangpin_helpcode_modes.mid_sentence_uppercase = mid;
                if demote {
                    options.helpcode_demote_first = true;
                }
            });
            for _ in 0..2 {
                type_text(&mut session, raw);
                assert_eq!(words(&session)[0], first);
                for byte in typed.bytes() {
                    assert!(session.character(byte, byte.is_ascii_uppercase()).handled);
                }
                assert_eq!(
                    words(&session)[0],
                    expected,
                    "{raw}{typed}, mid={mid}, demote={demote}"
                );
                for _ in typed.bytes() {
                    session.command(Command::Backspace);
                }
                assert_eq!(session.snapshot().editing_text, raw);
                assert_eq!(words(&session)[0], first);
                session.command(Command::Cancel);
            }
            type_text(&mut session, raw);
            for byte in typed.bytes() {
                session.character(byte, byte.is_ascii_uppercase());
            }
            assert_eq!(session.select(0).commit.as_deref(), Some(expected));
        }
    }
}

#[test]
fn mid_sentence_helpcode_can_demote_a_lone_whole_phrase() {
    let fixture = Fixture::new(
        "CREATE TABLE tbl_1_n(key TEXT,jp TEXT,value TEXT,weight INTEGER);
         INSERT INTO tbl_1_n VALUES('ni','n','你',200),('ni','n','拟',10000);
         CREATE TABLE tbl_1_h(key TEXT,jp TEXT,value TEXT,weight INTEGER);
         INSERT INTO tbl_1_h VALUES('he','h','合',1000),('he','h','何',500),('he','h','和',2000);
         CREATE TABLE tbl_2_n(key TEXT,jp TEXT,value TEXT,weight INTEGER);
         INSERT INTO tbl_2_n VALUES('ni''he','nh','你合',100000);",
    );
    std::fs::write(
        fixture.path().join("helpcodes/zrm_helpcode_big_unique.txt"),
        "合=rk\n何=rk\n和=hk\n",
    )
    .unwrap();

    for (demote, lattice, expected) in [
        (false, true, "你合"),
        (true, false, "你合"),
        (true, true, "你何"),
    ] {
        let mut session = fixture.session_with(|options| {
            options.scheme = SchemeType::Shuangpin;
            options.shuangpin_profile = ShuangpinProfileKind::Xiaohe;
            options.shuangpin_helpcode_modes.mid_sentence = true;
            options.shuangpin_helpcode_modes.mid_sentence_uppercase = true;
            options.helpcode_demote_first = demote;
            options.sentence_association.word_lattice = lattice;
        });
        type_text(&mut session, "nihe");
        assert_eq!(words(&session)[0], "你合");

        for _ in 0..2 {
            assert!(session.character(b'R', true).handled);
            assert!(session.character(b'K', true).handled);
            let rows = words(&session);
            assert_eq!(
                rows[0], expected,
                "demote={demote}, lattice={lattice}, rows={rows:?}"
            );
            assert!(rows.iter().any(|word| word == "你合"));
            assert!(!rows.iter().any(|word| word == "你和"));
            session.command(Command::Backspace);
            session.command(Command::Backspace);
            assert_eq!(words(&session)[0], "你合");
        }

        assert!(session.character(b'R', true).handled);
        assert!(session.character(b'K', true).handled);
        assert_eq!(session.select(0).commit.as_deref(), Some(expected));
    }
}
