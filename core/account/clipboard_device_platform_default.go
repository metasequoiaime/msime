//go:build !ios

package account

import "runtime"

const clipboardDevicePlatform = runtime.GOOS
