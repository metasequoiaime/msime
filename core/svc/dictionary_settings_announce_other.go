//go:build !darwin

package svc

// dictionarySettingsAnnounce 在别的平台上没有可以直接告知的宿主：Windows 由 Server 的辅助管道放开，Linux 宿主在偏好定时器上看到租约，都不需要通知（settings_dictionary.rs:365-386 的非 macOS 分支）。
func dictionarySettingsAnnounce(*Deps) func() { return nil }
