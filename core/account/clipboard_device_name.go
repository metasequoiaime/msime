package account

import (
	"io"
	"os"
	"strings"
	"unicode"
	"unicode/utf8"
)

func CloudClipboardDeviceName() string {
	return clipboardDeviceName(clipboardDevicePlatform, os.LookupEnv, func(path string) (string, bool) {
		file, err := os.Open(path)
		if err != nil {
			return "", false
		}
		defer file.Close()
		data, err := io.ReadAll(io.LimitReader(file, 256))
		return string(data), err == nil && utf8.Valid(data)
	})
}

func clipboardDeviceName(platform string, env func(string) (string, bool), read func(string) (string, bool)) string {
	var name string
	switch platform {
	case "windows":
		name, _ = env("COMPUTERNAME")
	case "linux":
		for _, path := range []string{"/proc/sys/kernel/hostname", "/etc/hostname"} {
			value, ok := read(path)
			if ok {
				name = value
				break
			}
		}
	}
	name = strings.TrimSpace(name)
	if utf8.ValidString(name) && name != "" && utf8.RuneCountInString(name) <= 64 && !strings.ContainsFunc(name, unicode.IsControl) && name != "localhost" && !strings.HasPrefix(name, "localhost.") {
		return name
	}
	switch platform {
	case "darwin":
		return "Mac"
	case "windows":
		return "Windows"
	case "ios":
		return "iOS"
	case "android":
		return "Android"
	case "linux":
		return "Linux"
	default:
		return "水杉输入法"
	}
}
