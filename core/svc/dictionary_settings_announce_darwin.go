//go:build darwin

package svc

// dictionarySettingsAnnounce 是 dictionary_settings_announcing 的 announce（dictionary.rs:117-131）：租约第一次挂上之后立刻向输入法发一次维护通知，它于是立刻放开自己的会话，不必等偏好定时器。不在应用包里的进程不发（macos_typing_statistics.rs:38-58）。
func dictionarySettingsAnnounce(d *Deps) func() {
	host := macosHooksNewHost(d)
	if host.postWake == nil {
		return nil
	}
	return host.wake
}
