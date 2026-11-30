//go:build (!darwin || ios) && !windows

package netx

// hyper-util 的原生系统来源只存在于 macOS 和 Windows，其余目标使用环境来源。
func readOSProxySettings() systemProxySettings { return systemProxySettings{} }
