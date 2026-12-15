use super::*;
use crate::pinyin::glide::tests::keyboard;
use crate::{GlideKeyboard, GlidePoint};

fn stroke(keyboard: &GlideKeyboard, semicolon: (f32, f32), keys: &str) -> Vec<GlidePoint> {
    keys.bytes()
        .enumerate()
        .map(|(index, key)| {
            let (x, y) = if key == b';' {
                semicolon
            } else {
                keyboard.centers[usize::from(key - b'a')]
            };
            GlidePoint {
                x,
                y,
                time_ms: Some(index as u32 * 80),
            }
        })
        .collect()
}

#[test]
fn cantonese_shuangpin_glide_uses_the_same_candidates_as_discrete_keys() {
    let fixture = Fixture::new(QUANPIN_FIXTURE);
    let dictionary = cantonese_dictionary(fixture.path());
    Connection::open(&dictionary)
        .unwrap()
        .execute_batch(
            "INSERT INTO syllables VALUES ('cung'),('jyu'),('gwo');\
             INSERT INTO entries VALUES ('cung','從',5000),('jyu gwo','如果',9000),\
                ('jyu','如',2000),('gwo','果',3000);",
        )
        .unwrap();
    let session = |shuangpin| {
        fixture.session_with(|options| {
            options.scheme = SchemeType::Cantonese;
            options.cantonese_dictionary = dictionary.clone();
            options.force_cantonese_shuangpin = shuangpin;
        })
    };
    let keyboard = keyboard();
    let (l_x, l_y) = keyboard.centers[usize::from(b'l' - b'a')];
    let semicolon = (l_x + keyboard.key_width, l_y);
    for (keys, answer) in [("cp", "從"), ("yvio", "如果"), ("m;", "名")] {
        let mut typed = session(true);
        type_text(&mut typed, keys);
        assert_eq!(words(&typed).first().map(String::as_str), Some(answer));

        let mut glided = session(true);
        let points = stroke(&keyboard, semicolon, keys);
        let result = glided.glide_with_final_key(&keyboard, semicolon, &points);
        assert!(result.handled, "{keys}");
        assert_eq!(result.commit, None);
        assert_eq!(
            glided.snapshot().preedit,
            typed.snapshot().preedit,
            "{keys}"
        );
        assert_eq!(
            glided.snapshot().candidates,
            typed.snapshot().candidates,
            "{keys}"
        );
        assert_eq!(glided.select(0).commit.as_deref(), Some(answer));

        let mut plain = session(false);
        assert!(
            !plain
                .glide_with_final_key(&keyboard, semicolon, &points)
                .handled
        );
        assert!(plain.snapshot().preedit.is_empty());
    }

    let mut typed = session(true);
    type_text(&mut typed, "cp'yvio");
    let mut glided = session(true);
    for keys in ["cp", "yvio"] {
        assert!(
            glided
                .glide_with_final_key(&keyboard, semicolon, &stroke(&keyboard, semicolon, keys))
                .handled
        );
    }
    assert_eq!(glided.snapshot().preedit, typed.snapshot().preedit);
    assert_eq!(glided.snapshot().candidates, typed.snapshot().candidates);
}
