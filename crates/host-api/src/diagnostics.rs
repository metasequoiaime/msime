//! 诊断行的出口在 `msime_engine_runtime::support::diagnostics`，整个进程只有那一个；这里接回 `report` 给本库的调用方，并保留 C 导出 `msime_client_set_diagnostic_sink`。

pub(crate) use msime_engine_runtime::support::diagnostics::report;
pub use msime_engine_runtime::support::diagnostics::DiagnosticSink;

/// Send the library's diagnostic lines to `sink` instead of stderr; null goes back to stderr. A later call replaces the sink. See `include/msime_client.h` for what the sink receives and must not do.
#[no_mangle]
pub extern "C" fn msime_client_set_diagnostic_sink(sink: Option<DiagnosticSink>) {
    msime_engine_runtime::support::diagnostics::set_sink(sink);
}
