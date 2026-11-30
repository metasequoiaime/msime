// Package crosslang holds only tests: the exit gate "cross-language lock tests pass" for the preferences (design .agents/notes/proposed/architecture/2026-11-15-nsgo-go-core.md section 7.7). core/base/filelock's lockpeer tests proved the locks themselves across processes; these tests prove the preferences store built on them, core/prefs against the Rust PreferencesStore (crates/client-core/src/preferences.rs) on one state directory:
//
//   - with the bridge build tag, against msime-host-bridge (crates/host-bridge) in another process (MSIME_HOST_BRIDGE);
//   - with the hostlib build tag, against libmsime_host_api loaded into the test process with purego and called through msime_client_call (MSIME_HOST_LIBRARY), as the settings process holds a Go and a Rust writer of preferences.json side by side. flock belongs to the open file description, so the Go and the Rust lock of one process exclude each other like those of two processes; the tests prove it.
//
// Each build checks three things: interleaved compare-and-swap saves of both languages lose no update, every revision is strictly greater than the last and every intermediate document loads in both languages (MSIME_PREFS_CROSSLANG_SAVES successful saves, 1000 by default); a save in one language waits while the other holds the preferences lock; and clipboard captures of both languages (preferences lock, then the history's lock) neither deadlock within a bounded time nor lose an entry. See the comments at the top of bridge_test.go and hostlib_test.go for how to build the Rust side and run them.
//
// 测试场景默认等待 4 分钟；慢机可设 MSIME_PREFS_CROSSLANG_TIMEOUT=10m。该值必须是正的 Go duration，且不得超过 30 分钟；它只延长观察窗口，不减少默认 1000 次成功保存或竞争、一致性断言。
package crosslang
