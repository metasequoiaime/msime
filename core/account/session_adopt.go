package account

import (
	"os"
	"path/filepath"

	"msime/core/base/pathtrust"
)

// AdoptLegacyAccountSession 只在新位置还没有会话时接管旧文件；失败时保持未登录，不覆盖新位置已有的登录。
func AdoptLegacyAccountSession(legacy, directory string) {
	if pathtrust.Same(legacy, directory) {
		return
	}
	source := filepath.Join(legacy, AccountSessionFile)
	destination := filepath.Join(directory, AccountSessionFile)
	if _, err := os.Lstat(destination); err == nil {
		return
	}
	info, err := os.Lstat(source)
	if err != nil || !info.Mode().IsRegular() {
		return
	}
	if NewFileSessionStorage(directory, NativeLayout).createDirectory() != nil {
		return
	}
	_ = moveSessionIfAbsent(source, destination)
}
