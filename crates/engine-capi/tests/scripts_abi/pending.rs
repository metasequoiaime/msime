use super::*;

#[test]
fn waiting_plan_reuses_approved_cache_and_rejects_hidden_payload_atomically() {
    let mut input = Input::new();
    let hash = format!("{:064x}", NEXT_HASH.fetch_add(1, Ordering::Relaxed));
    let module = compile_text(
        r#"(module
          (import "msime" "log" (func $log (param i32 i32 i32)))
          (memory (export "memory") 1)
          (data (i32.const 0) "cached")
          (func (export "msime_abi") (result i32) i32.const 1)
          (func (export "msime_on_event") (param $kind i32) (result i32)
            (call $log (local.get $kind) (i32.const 0) (i32.const 6)) i32.const 0))"#,
        Declaration {
            capabilities: CapabilitySet::EMPTY,
            hooks: [Hook::Input].into_iter().collect(),
            memory_pages: 1,
        },
    )
    .unwrap();
    insert_ready(input.fixture.root.path(), &hash, module);
    let pending = json!({"id":"waiting","hash":hash,"module":[],"pending":true,"declaration":{"permissions":[],"hooks":["input"],"memory_pages":1},"granted":[]});
    assert_eq!(input.bind(&pending, None), MSIME_ENGINE_OK);
    input.opt_in();
    assert_eq!(input.key(b'n'), MSIME_ENGINE_OK);
    assert_eq!(take_log(), [(Hook::Input.code(), "cached".into())]);
    for field in ["module", "data"] {
        let mut invalid = pending.clone();
        invalid[field] = if field == "data" {
            json!([[1]])
        } else {
            json!([1])
        };
        assert_eq!(input.bind(&invalid, None), MSIME_ENGINE_INVALID_ARGUMENT);
        assert_eq!(input.key(b'i'), MSIME_ENGINE_OK);
        assert_eq!(take_log(), [(Hook::Input.code(), "cached".into())]);
    }
    for revision in [
        json!({"epoch":1u64<<53,"value":0}),
        json!({"epoch":0,"value":1u64<<53}),
        json!(false),
        json!({}),
    ] {
        let text = json!({"packs":[pending],"grants_revision":revision}).to_string();
        assert_eq!(input.bind_text(&text, None), MSIME_ENGINE_INVALID_ARGUMENT);
        assert_eq!(input.key(b'i'), MSIME_ENGINE_OK);
        assert_eq!(take_log(), [(Hook::Input.code(), "cached".into())]);
    }
    assert_eq!(input.close(), MSIME_ENGINE_OK);
}
