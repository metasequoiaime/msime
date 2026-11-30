// Integration tests are their own crates, so the exemption the library root carries does not reach them. The sink is a C callback, which is unsafe to declare and to read from.
#![allow(unsafe_code)]
//! The process has one diagnostic sink, in msime-engine-runtime: a sink the host registers through host-api's `msime_client_set_diagnostic_sink` receives the lines code in engine-runtime reports, and clearing it stops them.

use std::ffi::{c_char, CStr};
use std::sync::Mutex;

use msime_engine_runtime::support::diagnostics::report;
use msime_host_api::msime_client_set_diagnostic_sink;

static LINES: Mutex<Vec<String>> = Mutex::new(Vec::new());

unsafe extern "C" fn capture(line: *const c_char) {
    // SAFETY: the library passes a NUL-terminated line that is valid for the call.
    let line = unsafe { CStr::from_ptr(line) };
    LINES
        .lock()
        .unwrap_or_else(std::sync::PoisonError::into_inner)
        .push(line.to_string_lossy().into_owned());
}

fn captured(needle: &str) -> Vec<String> {
    LINES
        .lock()
        .unwrap_or_else(std::sync::PoisonError::into_inner)
        .iter()
        .filter(|line| line.contains(needle))
        .cloned()
        .collect()
}

#[test]
fn engine_runtime_reports_reach_the_sink_registered_through_host_api() {
    msime_client_set_diagnostic_sink(Some(capture));
    report("diagnostic sink probe", "engine-runtime-sink-probe first");
    assert_eq!(
        captured("engine-runtime-sink-probe"),
        ["diagnostic sink probe: engine-runtime-sink-probe first"]
    );

    msime_client_set_diagnostic_sink(None);
    report(
        "diagnostic sink probe",
        "engine-runtime-sink-probe after clearing",
    );
    assert_eq!(
        captured("engine-runtime-sink-probe"),
        ["diagnostic sink probe: engine-runtime-sink-probe first"]
    );
}
