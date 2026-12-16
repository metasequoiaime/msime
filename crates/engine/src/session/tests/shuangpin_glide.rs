use super::*;

#[test]
fn xiaohe_glide_uses_the_same_candidates_as_discrete_keys() {
    let fixture = Fixture::new(QUANPIN_FIXTURE);
    let session = || {
        fixture.session_with(|options| {
            options.scheme = SchemeType::Shuangpin;
            options.shuangpin_profile = ShuangpinProfileKind::Xiaohe;
        })
    };
    for keys in ["ni", "nihc"] {
        let mut typed = session();
        type_text(&mut typed, keys);
        assert!(!words(&typed).is_empty(), "{keys}");

        let mut glided = session();
        let result = glide(&mut glided, keys);
        assert!(result.handled, "{keys}");
        assert_eq!(result.commit, None);
        assert_eq!(
            glided.snapshot().editing_text,
            typed.snapshot().editing_text
        );
        assert_eq!(glided.snapshot().candidates, typed.snapshot().candidates);
        assert_eq!(glided.select(0).commit, typed.select(0).commit);
    }
}

#[test]
fn microsoft_glide_uses_the_semicolon_final() {
    use crate::pinyin::glide::tests::keyboard;
    use crate::GlidePoint;

    let fixture = Fixture::new(
        "CREATE TABLE tbl_1_m(key TEXT, jp TEXT, value TEXT, weight INTEGER);\
         INSERT INTO tbl_1_m VALUES('ming','m','明',1000);",
    );
    let session = |profile| {
        fixture.session_with(|options| {
            options.scheme = SchemeType::Shuangpin;
            options.shuangpin_profile = profile;
        })
    };
    let keyboard = keyboard();
    let (l_x, l_y) = keyboard.centers[usize::from(b'l' - b'a')];
    let semicolon = (l_x + keyboard.key_width, l_y);
    let (m_x, m_y) = keyboard.centers[usize::from(b'm' - b'a')];
    let points = [
        GlidePoint {
            x: m_x,
            y: m_y,
            time_ms: Some(0),
        },
        GlidePoint {
            x: semicolon.0,
            y: semicolon.1,
            time_ms: Some(80),
        },
    ];

    let mut glided = session(ShuangpinProfileKind::Microsoft);
    let mut typed = session(ShuangpinProfileKind::Microsoft);
    type_text(&mut typed, "m;");
    assert_eq!(words(&typed).first().map(String::as_str), Some("明"));
    assert!(
        glided
            .glide_with_final_key(&keyboard, semicolon, &points)
            .handled
    );
    assert_eq!(
        glided.snapshot().editing_text,
        typed.snapshot().editing_text
    );
    assert_eq!(glided.snapshot().candidates, typed.snapshot().candidates);
    assert_eq!(glided.select(0).commit.as_deref(), Some("明"));

    let mut xiaohe = session(ShuangpinProfileKind::Xiaohe);
    assert!(
        !xiaohe
            .glide_with_final_key(&keyboard, semicolon, &points)
            .handled
    );
    assert!(xiaohe.snapshot().editing_text.is_empty());
}
