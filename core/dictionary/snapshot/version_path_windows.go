package snapshot

import (
	"strings"

	"golang.org/x/sys/windows"
)

// canonicalVersionPath 与 Rust 的 std::fs::canonicalize 一样使用句柄获取带扩展前缀的规范路径。
func canonicalVersionPath(path string) (string, error) {
	if len(path) >= 248 {
		normalized := strings.ReplaceAll(path, "/", `\`)
		if !strings.HasPrefix(normalized, `\\?\`) && !strings.HasPrefix(normalized, `\\.\`) {
			full, err := windows.FullPath(path)
			if err != nil {
				return "", err
			}
			if server, unc := strings.CutPrefix(full, `\\`); unc {
				path = `\\?\UNC\` + server
			} else {
				path = `\\?\` + full
			}
		}
	}
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return "", err
	}
	handle, err := windows.CreateFile(name, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return "", err
	}
	defer windows.CloseHandle(handle)
	buffer := make([]uint16, windows.MAX_PATH)
	for {
		n, err := windows.GetFinalPathNameByHandle(handle, &buffer[0], uint32(len(buffer)), 0)
		if err != nil {
			return "", err
		}
		if n < uint32(len(buffer)) {
			return windows.UTF16ToString(buffer[:n]), nil
		}
		buffer = make([]uint16, n+1)
	}
}
