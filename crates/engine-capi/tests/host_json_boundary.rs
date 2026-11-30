//! host_json 的对象边界不能接受 serde 结构体的位置序列；偏好原文仍由既有读取器解释。
#![allow(unsafe_code)]

#[path = "../src/input/test_support.rs"]
mod support;

use msime_engine_capi::*;
use serde_json::{json, Value};
use std::ptr::null_mut;

fn open(document: &Value) -> i32 {
    let text = document.to_string();
    open_text(&text)
}

fn open_text(text: &str) -> i32 {
    let mut input = null_mut();
    let status = unsafe { msime_engine_input_new(text.as_ptr().cast(), text.len(), &mut input) };
    if status == MSIME_ENGINE_OK {
        assert!(!input.is_null());
        assert_eq!(unsafe { msime_engine_input_free(input) }, MSIME_ENGINE_OK);
    } else {
        assert!(input.is_null());
    }
    status
}

#[test]
fn host_json_and_its_object_fields_reject_positional_sequences() {
    let fixture = support::Fixture::new();
    let doc = &fixture.document;
    let paths = &doc["paths"];
    let mut cases = vec![(
        "host_json",
        json!([
            1,
            paths,
            doc["preferences"],
            null,
            "desktop",
            doc["host"],
            {},
            null,
            false,
            null
        ]),
    )];
    for (field, sequence) in [
        (
            "paths",
            json!([
                paths["resources"],
                paths["user_data"],
                paths["cache"],
                paths["dictionaries"],
                paths["state"]
            ]),
        ),
        ("host", json!([null, null, null, null, null, false, null])),
        ("resolved", json!([])),
        ("spool", json!([fixture.root.path().join("spool"), null])),
        ("typing_effect", json!([])),
    ] {
        let mut changed = doc.clone();
        changed[field] = sequence;
        cases.push((field, changed));
    }
    for field in ["language_dictionaries", "collocation_models"] {
        let mut changed = doc.clone();
        changed["resolved"] = json!({field: []});
        cases.push((field, changed));
    }
    let results: Vec<_> = cases.iter().map(|(name, doc)| (*name, open(doc))).collect();
    assert!(
        results
            .iter()
            .all(|(_, status)| *status == MSIME_ENGINE_INVALID_ARGUMENT),
        "{results:?}"
    );
}

#[test]
fn omitted_optional_objects_and_explicit_nullable_objects_still_open() {
    let fixture = support::Fixture::new();
    let mut doc = fixture.document.clone();
    for field in ["host", "resolved", "spool", "typing_effect"] {
        doc.as_object_mut().unwrap().remove(field);
    }
    assert_eq!(open(&doc), MSIME_ENGINE_OK);
    doc["spool"] = Value::Null;
    doc["typing_effect"] = Value::Null;
    assert_eq!(open(&doc), MSIME_ENGINE_OK);
    doc["preferences"]["doc"]["preferences"]["future_opaque"] = json!([1, {"value": null}]);
    assert_eq!(open(&doc), MSIME_ENGINE_OK);
}

#[test]
fn duplicate_struct_fields_are_not_erased_by_the_shape_check() {
    let fixture = support::Fixture::new();
    let text = fixture.document.to_string();
    let duplicate_version = format!("{{\"api_version\":1,{}", &text[1..]);
    let duplicate_host = text.replace(
        "\"keyboard_reranker\":false",
        "\"keyboard_reranker\":false,\"keyboard_reranker\":false",
    );
    assert_ne!(duplicate_host, text);
    for text in [duplicate_version, duplicate_host] {
        assert_eq!(open_text(&text), MSIME_ENGINE_INVALID_ARGUMENT);
    }
}
