//! 真实 C 入口的线程归属和跨线程刷新；内部重入及 panic 注入由 input/handles.rs 的单测覆盖。
#![allow(unsafe_code)]
#[path = "../src/input/test_support.rs"]
mod support;
use msime_engine_capi::*;
use msime_engine_runtime::spool::{read_segment, ready_directory, ready_segments, Kind};
use serde_json::json;
use std::mem::size_of;
use std::ptr::{null, null_mut};

#[test]
fn every_foreign_call_including_free_rejects_without_touching_the_session() {
    let fixture = support::Fixture::new();
    let text = fixture.document.to_string();
    let mut input = null_mut();
    assert_eq!(
        unsafe { msime_engine_input_new(text.as_ptr().cast(), text.len(), &mut input) },
        MSIME_ENGINE_OK
    );
    let address = input as usize;
    std::thread::spawn(move || {
        let input = address as *mut msime_engine_input;
        let results = unsafe {
            [
                msime_engine_input_reload(input, null(), 0),
                msime_engine_input_key(input, null(), null_mut()),
                msime_engine_input_command(input, 0, null_mut()),
                msime_engine_input_select(input, 0, 0, 0, 0, null_mut()),
                msime_engine_input_select_edge(input, 0, 0, 0, null_mut()),
                msime_engine_input_view(input, null_mut()),
                msime_engine_input_candidate(input, 0, 0, null_mut()),
                msime_engine_input_candidates_json(input, 0, 0, null_mut()),
                msime_engine_input_view_json(input, null_mut()),
                msime_engine_input_set_mode(input, 1, 0, null_mut()),
                msime_engine_input_focus(input, null(), null_mut()),
                msime_engine_input_reset_cache(input),
                msime_engine_input_take_events(input, null_mut()),
                msime_engine_input_typing_effect(input, 0, null_mut()),
                msime_engine_input_set_key_geometry(input, null(), 0),
                msime_engine_input_grid_key(input, 0, 0, null_mut()),
                msime_engine_input_nine_key(input, 0, 0, 0, null(), 0, null_mut()),
                msime_engine_input_balance_paired(input, null(), 0, null_mut()),
                msime_engine_input_free(input),
            ]
        };
        assert!(
            results
                .into_iter()
                .all(|code| code == MSIME_ENGINE_WRONG_THREAD),
            "{results:?}"
        );
    })
    .join()
    .unwrap();
    let mut view: msime_engine_input_view_data = unsafe { std::mem::zeroed() };
    view.struct_size = size_of::<msime_engine_input_view_data>() as u32;
    assert_eq!(
        unsafe { msime_engine_input_view(input, &mut view) },
        MSIME_ENGINE_OK
    );
    assert_eq!(view.preedit.len, 0);
    assert_eq!(unsafe { msime_engine_input_free(input) }, MSIME_ENGINE_OK);
}

#[test]
fn foreign_flush_waits_for_the_owner_entry_and_publishes_its_statistics() {
    let mut fixture = support::Fixture::new();
    let directory = fixture.root.path().join("spool");
    let ready = ready_directory(&directory);
    fixture.document["statistics"] = json!(true);
    fixture.document["spool"] = json!({"dir":directory});
    let text = fixture.document.to_string();
    let mut input = null_mut();
    assert_eq!(
        unsafe { msime_engine_input_new(text.as_ptr().cast(), text.len(), &mut input) },
        MSIME_ENGINE_OK
    );
    // 建会话并不意味着获得焦点；真实输入宿主先报告 focus，再派发字符。
    let field = msime_engine_field {
        struct_size: size_of::<msime_engine_field>() as u32,
        op: MSIME_ENGINE_FOCUS,
        traits: 0,
    };
    assert_eq!(
        unsafe { msime_engine_input_focus(input, &field, null_mut()) },
        MSIME_ENGINE_OK
    );
    for c in b"nihao" {
        let key = msime_engine_key_event {
            struct_size: size_of::<msime_engine_key_event>() as u32,
            kind: MSIME_ENGINE_INPUT_KEY_CHAR,
            codepoint: u32::from(*c),
            modifiers: 0,
            press: 0,
            caps_lock: 0,
            context_before: 0,
            geometry_id: 0,
            x: 0.0,
            y: 0.0,
        };
        assert_eq!(
            unsafe { msime_engine_input_key(input, &key, null_mut()) },
            MSIME_ENGINE_OK
        );
    }
    let mut view: msime_engine_input_view_data = unsafe { std::mem::zeroed() };
    view.struct_size = size_of::<msime_engine_input_view_data>() as u32;
    assert_eq!(
        unsafe { msime_engine_input_view(input, &mut view) },
        MSIME_ENGINE_OK
    );
    assert!(view.candidate_count > 0);
    assert_eq!(
        unsafe {
            msime_engine_input_select(
                input,
                view.generation,
                0,
                MSIME_ENGINE_SELECT,
                0,
                null_mut(),
            )
        },
        MSIME_ENGINE_OK
    );
    assert!(ready_segments(&ready).unwrap().is_empty());
    assert_eq!(
        std::thread::spawn(|| msime_engine_flush_all())
            .join()
            .unwrap(),
        MSIME_ENGINE_OK
    );
    assert!(
        ready_segments(&ready).unwrap().is_empty(),
        "foreign thread must not touch the pending per-session statistics"
    );
    assert_eq!(
        unsafe { msime_engine_input_view(input, &mut view) },
        MSIME_ENGINE_OK
    );
    let segments = ready_segments(&ready).unwrap();
    assert!(!segments.is_empty());
    let mut kinds = Vec::new();
    for (_, path) in segments {
        kinds.extend(
            read_segment(&path, 1024 * 1024)
                .unwrap()
                .into_iter()
                .map(|line| line.unwrap().0),
        );
    }
    assert!(kinds.contains(&Kind::TypingSelections), "{kinds:?}");
    assert_eq!(
        kinds.contains(&Kind::TypingEfficiency),
        msime_engine_runtime::session::statistics::COUNTS_COMMIT_EFFICIENCY,
        "{kinds:?}"
    );
    assert_eq!(unsafe { msime_engine_input_free(input) }, MSIME_ENGINE_OK);
}
