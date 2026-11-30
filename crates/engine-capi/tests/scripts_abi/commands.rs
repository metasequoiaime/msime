//! 已解析 owner 模式的真实 command：系统随机数、分钟级本地时间和命令行均经正式 G1/G5 入口。

use super::*;
use msime_engine_runtime::scripts::host::TEST_LOCAL_TIME;
use msime_engine_runtime::scripts::{abi::event_field, LocalTime};
use std::ffi::CStr;

struct ClockReset;
impl Drop for ClockReset {
    fn drop(&mut self) {
        TEST_LOCAL_TIME.with(|time| time.set(None));
    }
}

#[derive(Clone, Copy)]
enum Clock {
    Fixed(Option<LocalTime>),
    System,
}

fn command_pack(input: &Input, clock: Clock) -> Value {
    let fields = [
        event_field::LOCAL_DATE,
        event_field::LOCAL_MINUTE,
        event_field::WEEKDAY,
        event_field::UTC_OFFSET_MINUTES,
    ];
    let expected_time = match clock {
        Clock::Fixed(time) => time,
        Clock::System => None,
    };
    let expected = expected_time.map_or([-2; 4], |time| {
        [
            i64::from(time.date),
            i64::from(time.minute),
            i64::from(time.weekday),
            i64::from(time.utc_offset_minutes),
        ]
    });
    let fixed_checks = fields.into_iter().zip(expected).map(|(field, value)| format!("(if (i64.ne (call $scalar (i32.const {field})) (i64.const {value})) (then unreachable))")).collect::<Vec<_>>().join("\n");
    let checks = if matches!(clock, Clock::System) {
        let ranges = [(event_field::LOCAL_DATE, 10101, 99991231), (event_field::LOCAL_MINUTE, 0, 1439), (event_field::WEEKDAY, 1, 7), (event_field::UTC_OFFSET_MINUTES, -1080, 1080)].into_iter().map(|(field,min,max)| format!("(if (i64.lt_s (call $scalar (i32.const {field})) (i64.const {min})) (then unreachable)) (if (i64.gt_s (call $scalar (i32.const {field})) (i64.const {max})) (then unreachable))")).collect::<Vec<_>>().join("\n");
        format!("(if (i64.eq (call $scalar (i32.const {})) (i64.const -2)) (then {fixed_checks}) (else {ranges}))",event_field::LOCAL_DATE)
    } else {
        fixed_checks
    };
    let wat = format!(
        r#"(module
      (import "msime" "event_scalar" (func $scalar (param i32) (result i64)))
      (import "msime" "random_fill" (func $random (param i32 i32) (result i32)))
      (import "msime" "command_row" (func $row (param i32 i32 i32 i32) (result i32)))
      (memory (export "memory") 1)
      (data (i32.const 256) "0123456789abcdef")
      (func (export "msime_abi") (result i32) i32.const 1)
      (func (export "msime_on_event") (param i32) (result i32) (local $i i32) (local $b i32)
        {checks}
        (if (i32.ne (call $random (i32.const 0) (i32.const 64)) (i32.const 64)) (then unreachable))
        (if (i32.ne (call $random (i32.const 64) (i32.const 1)) (i32.const -4)) (then unreachable))
        (loop $hex
          (local.set $b (i32.load8_u (local.get $i)))
          (i32.store8 (i32.add (i32.const 128) (i32.mul (local.get $i) (i32.const 2))) (i32.load8_u (i32.add (i32.const 256) (i32.shr_u (local.get $b) (i32.const 4)))))
          (i32.store8 (i32.add (i32.const 129) (i32.mul (local.get $i) (i32.const 2))) (i32.load8_u (i32.add (i32.const 256) (i32.and (local.get $b) (i32.const 15)))))
          (local.set $i (i32.add (local.get $i) (i32.const 1)))
          (br_if $hex (i32.lt_u (local.get $i) (i32.const 32))))
        (call $row (i32.const 128) (i32.const 64) (i32.const 0) (i32.const 0))))"#
    );
    let hash = format!("{:064x}", NEXT_HASH.fetch_add(1, Ordering::Relaxed));
    let declaration = Declaration {
        capabilities: CapabilitySet::EMPTY.with(Capability::ProvideCommands),
        hooks: [Hook::Command].into_iter().collect(),
        memory_pages: 1,
    };
    insert_ready(
        input.fixture.root.path(),
        &hash,
        compile_text(&wat, declaration).unwrap(),
    );
    json!({"id":"proof","hash":hash,"module":[0,97,115,109,1,0,0,0],"declaration":{"permissions":["provide_commands"],"hooks":["command"],"memory_pages":1},"granted":["provide_commands"],"commands":[{"trigger":"proof","title":"合成命令"}]})
}

fn row(input: &Input) -> String {
    for byte in b"/proof" {
        assert_eq!(input.key(*byte), MSIME_ENGINE_OK);
    }
    let mut output = null_mut();
    assert_eq!(
        unsafe { msime_engine_input_view_json(input.raw, &mut output) },
        MSIME_ENGINE_OK
    );
    let text = unsafe { CStr::from_ptr(output) }
        .to_str()
        .unwrap()
        .to_owned();
    unsafe { msime_engine_string_free(output) };
    let view: Value = serde_json::from_str(&text).unwrap();
    let rows = view["candidates"].as_array().unwrap();
    assert_eq!(rows.len(), 1, "{view}");
    let word = rows[0]["text"].as_str().unwrap().to_owned();
    assert_eq!(word.len(), 64, "{view}");
    assert!(word.bytes().all(|byte| byte.is_ascii_hexdigit()));
    word
}

fn exercise(clock: Clock) {
    let _clock = ClockReset;
    TEST_LOCAL_TIME.with(|time| {
        time.set(match clock {
            Clock::Fixed(value) => Some(value),
            Clock::System => None,
        })
    });
    let input = Input::document(|document| {
        document["preferences"]["doc"]["preferences"]["local_modes"]["command"] = json!(true)
    });
    let pack = command_pack(&input, clock);
    assert_eq!(input.bind(&pack, None), MSIME_ENGINE_OK);
    input.opt_in();
    let first = row(&input);
    assert_eq!(
        unsafe { msime_engine_input_command(input.raw, 3, null_mut()) },
        MSIME_ENGINE_OK
    );
    let second = row(&input);
    // 与旧 ScriptStore 的回归相同：这里比较前 32 字节，两次全同的概率是 2^-256。
    assert_ne!(first, second);
}

#[test]
fn resolved_command_uses_os_randomness_and_local_time() {
    exercise(Clock::Fixed(Some(LocalTime {
        date: 20261117,
        minute: 548,
        weekday: 2,
        utc_offset_minutes: 540,
    })));
}

#[test]
fn resolved_command_keeps_unavailable_local_time_absent() {
    exercise(Clock::Fixed(None));
}

#[test]
fn resolved_command_reads_system_clock_or_reports_all_fields_absent() {
    exercise(Clock::System);
}
