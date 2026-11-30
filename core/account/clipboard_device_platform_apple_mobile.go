//go:build ios

package account

// Mac Catalyst 的 Go 目标可能是 darwin；与静态引擎绑定一样，按 ios 标签保留移动端身份。
const clipboardDevicePlatform = "ios"
