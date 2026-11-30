package pathtrust

import (
	"path/filepath"
	"runtime"
	"strings"
)

// The path helpers below follow Rust's std::path so that the walks ported from Rust visit the same levels: components are separated by one or more separators, "." is dropped except as the first component of a relative path, ".." is kept as it is, and nothing is resolved lexically.

// ComponentKind is the kind of one Component, as in Rust's std::path::Component.
type ComponentKind uint8

const (
	// Prefix is a Windows volume or UNC prefix such as "C:".
	Prefix ComponentKind = iota
	// RootDir is the root separator.
	RootDir
	// CurDir is a "." at the start of a relative path.
	CurDir
	// ParentDir is "..".
	ParentDir
	// Normal is a name.
	Normal
)

// Component is one level of a path.
type Component struct {
	Kind ComponentKind
	Name string
}

func isSeparator(c byte) bool {
	return c == '/' || (runtime.GOOS == "windows" && c == '\\')
}

// Components splits path into its levels the way Rust's Path::components does.
func Components(path string) []Component {
	var parts []Component
	rest := path
	if volume := filepath.VolumeName(path); volume != "" {
		parts = append(parts, Component{Prefix, volume})
		rest = path[len(volume):]
	}
	if rest != "" && isSeparator(rest[0]) {
		parts = append(parts, Component{RootDir, string(filepath.Separator)})
	}
	first := len(parts) == 0
	for _, name := range strings.FieldsFunc(rest, func(r rune) bool { return r < 0x80 && isSeparator(byte(r)) }) {
		switch name {
		case ".":
			if first {
				parts = append(parts, Component{CurDir, "."})
			}
		case "..":
			parts = append(parts, Component{ParentDir, ".."})
		default:
			parts = append(parts, Component{Normal, name})
		}
		first = false
	}
	return parts
}

func assemble(parts []Component) string {
	var b strings.Builder
	needSeparator := false
	for _, part := range parts {
		switch part.Kind {
		case Prefix:
			b.WriteString(part.Name)
		case RootDir:
			b.WriteByte(filepath.Separator)
			needSeparator = false
			continue
		default:
			if needSeparator {
				b.WriteByte(filepath.Separator)
			}
			b.WriteString(part.Name)
		}
		needSeparator = part.Kind != Prefix
	}
	return b.String()
}

func pushComponent(current string, part Component) string {
	return assemble(append(Components(current), part))
}

// IsAbs reports whether path is absolute as Rust's Path::is_absolute does: a root on Unix, a prefix and a root on Windows.
func IsAbs(path string) bool {
	return filepath.IsAbs(path)
}

// Same reports whether two paths have the same components, as Rust's Path equality does: "/tmp/" and "/tmp" are the same, "/a/../b" and "/b" are not.
func Same(a, b string) bool {
	left, right := Components(a), Components(b)
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i].Kind != right[i].Kind || (left[i].Kind != RootDir && left[i].Name != right[i].Name) {
			return false
		}
	}
	return true
}

// StripPrefix 按已有 Components 的组件语义匹配前缀，返回 Rust Path::strip_prefix 保留的原始后缀；只去掉后缀首尾被 Components 忽略的分隔符和 .，内部的 //、. 和 .. 字节保持不变。
func StripPrefix(path, prefix string) (string, bool) {
	parts, base := Components(path), Components(prefix)
	if len(parts) < len(base) {
		return "", false
	}
	for i, part := range base {
		if part != parts[i] {
			return "", false
		}
	}
	if len(parts) == len(base) {
		return "", true
	}
	// 组件已经由现有解析器识别；这里只在原字符串中顺序定位其切片，不再重建或清理路径。
	cursor, start, end := 0, 0, 0
	for i, part := range parts {
		position, size := cursor, len(part.Name)
		if part.Kind == RootDir {
			for position < len(path) && !isSeparator(path[position]) {
				position++
			}
			size = 1
		} else {
			position += strings.Index(path[cursor:], part.Name)
		}
		cursor = position + size
		if i == len(base) {
			start = position
		}
		end = cursor
	}
	return path[start:end], true
}

// Parent is Rust's Path::parent: path without its last component, or false when path is empty or only a root or prefix. The parent of a single relative name is "".
func Parent(path string) (string, bool) {
	parts := Components(path)
	if len(parts) == 0 {
		return "", false
	}
	switch parts[len(parts)-1].Kind {
	case Normal, CurDir, ParentDir:
		return assemble(parts[:len(parts)-1]), true
	default:
		return "", false
	}
}

// FileName is Rust's Path::file_name: the last component when it is a name, or false when path ends in "..", is a root or is empty.
func FileName(path string) (string, bool) {
	parts := Components(path)
	if len(parts) == 0 || parts[len(parts)-1].Kind != Normal {
		return "", false
	}
	return parts[len(parts)-1].Name, true
}

// Join is Rust's Path::join: rel itself when it is absolute (or, on Windows, carries a prefix), otherwise base and rel with one separator between them. Nothing is cleaned.
func Join(base, rel string) string {
	if IsAbs(rel) || filepath.VolumeName(rel) != "" {
		return rel
	}
	if rel != "" && isSeparator(rel[0]) {
		return filepath.VolumeName(base) + rel
	}
	if base == "" {
		return rel
	}
	if isSeparator(base[len(base)-1]) || (filepath.VolumeName(base) == base) {
		return base + rel
	}
	return base + string(filepath.Separator) + rel
}
