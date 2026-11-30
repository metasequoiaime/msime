package catalog

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"msime/core/base/boundedio"
	"msime/core/base/pathtrust"
	"msime/core/base/storage"
	"msime/core/base/text"
)

// 资源读取使用调用方提供的 PackageCheck 验证皮肤清单，再读取皮肤目录内的只读文件。

// MaxResourceBytes is MAX_RESOURCE_BYTES (catalog.rs:1855): the largest package resource read.
const MaxResourceBytes = 8 * 1024 * 1024

// resourceMaxRelativeBytes is the bound read_resource gives safe_resource for a package-relative path (catalog.rs:1956).
const resourceMaxRelativeBytes = 256

// resourceStylesheetType is the content type of a stylesheet (catalog.rs:1902, :1928).
const resourceStylesheetType = "text/css; charset=utf-8"

// The ResourceError variants (catalog.rs:1857-1865).
var (
	ErrResourceInvalidPath     = errors.New("skin resource path is invalid")
	ErrResourceInvalidPackage  = errors.New("skin package is invalid")
	ErrResourceUnsupportedType = errors.New("skin resource type is not supported")
	ErrResourceUnavailable     = errors.New("skin resource is unavailable")
	ErrResourceTooLarge        = errors.New("skin resource is too large")
	ErrResourceInvalidEncoding = errors.New("skin stylesheet is not UTF-8")
)

// PackageCheck reports whether the folder id under root is a package the catalog lists, catalog::load(root, id).is_ok() (catalog.rs:706); the caller has already checked that id is a safe id and that root/id is a directory, not a symbolic link.
type PackageCheck func(root, id string) bool

// CheckPackage 报告目录扫描是否接受当前皮肤包。
func CheckPackage(root, id string) bool {
	_, err := Load(root, id)
	return err == nil
}

// SkinResource is SkinResource (catalog.rs:1910-1916): untrusted resource data and the content type a host must serve it with.
type SkinResource struct {
	ContentType string
	Bytes       []byte
}

// resourceSafeRelative is safe_resource (catalog.rs:672-684): a non-empty package-relative path of at most max bytes, '/'-separated, without a leading separator or any backslash, whose every part is a non-empty name other than . and .. made of ASCII letters, digits, dots, dashes and underscores.
func resourceSafeRelative(value string, max int) bool {
	if value == "" || len(value) > max || value[0] == '/' || strings.Contains(value, `\`) {
		return false
	}
	for part := range strings.SplitSeq(value, "/") {
		if part == "" || part == "." || part == ".." || !text.IsASCIIIdentifierWithDots(part) {
			return false
		}
	}
	return true
}

// SafeResourcePath 校验交换包可使用的包内相对路径。
func SafeResourcePath(value string) bool {
	return resourceSafeRelative(value, resourceMaxRelativeBytes)
}

// ResourceContentType is resource_content_type (catalog.rs:1918-1945): the content type a package resource is served with, from the text after its last dot (the whole path when it has none), compared without ASCII case; false for a type packages may not ship.
func ResourceContentType(relative string) (string, bool) {
	extension := relative
	if i := strings.LastIndexByte(relative, '.'); i >= 0 {
		extension = relative[i+1:]
	}
	switch resourceASCIILower(extension) {
	case "css":
		return resourceStylesheetType, true
	case "png", "apng":
		return "image/png", true
	case "jpg", "jpeg":
		return "image/jpeg", true
	case "gif":
		return "image/gif", true
	case "webp":
		return "image/webp", true
	case "svg":
		return "image/svg+xml", true
	case "ico":
		return "image/x-icon", true
	case "bmp":
		return "image/bmp", true
	case "avif":
		return "image/avif", true
	case "woff":
		return "font/woff", true
	case "woff2":
		return "font/woff2", true
	case "ttf":
		return "font/ttf", true
	case "otf":
		return "font/otf", true
	}
	return "", false
}

// resourceASCIILower is str::to_ascii_lowercase.
func resourceASCIILower(value string) string {
	out := []byte(value)
	for i, c := range out {
		if 'A' <= c && c <= 'Z' {
			out[i] = c + ('a' - 'A')
		}
	}
	return string(out)
}

// resourceCanonicalize is std::fs::canonicalize: the absolute path with every symbolic link resolved, failing when a level does not exist.
func resourceCanonicalize(path string) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(absolute)
}

// resourceStartsWith is Path::starts_with: base's components are a prefix of path's.
func resourceStartsWith(path, base string) bool {
	parts, prefix := pathtrust.Components(path), pathtrust.Components(base)
	if len(prefix) > len(parts) {
		return false
	}
	for i := range prefix {
		if parts[i].Kind != prefix[i].Kind || (prefix[i].Kind != pathtrust.RootDir && parts[i].Name != prefix[i].Name) {
			return false
		}
	}
	return true
}

// ReadResource is read_resource (catalog.rs:1947-1998): an asset of the valid package id under root. relative is a decoded package-relative name, never a URL. The order of the checks is Rust's: a safe id and relative path (ErrResourceInvalidPath), a type packages may ship (ErrResourceUnsupportedType), root/id a real directory that check accepts (ErrResourceInvalidPackage), the path canonicalized inside the canonical package directory (ErrResourceUnavailable when either does not resolve, ErrResourceInvalidPath when it escapes), a regular file opened through its private parent directory (ErrResourceUnavailable), at most MaxResourceBytes (ErrResourceTooLarge). Canonical containment rejects symbolic link escapes; it is not a sandbox against concurrent hostile changes to the tree.
func ReadResource(root, id, relative string, check PackageCheck) (SkinResource, error) {
	if !text.SafeID(id) || !resourceSafeRelative(relative, resourceMaxRelativeBytes) {
		return SkinResource{}, ErrResourceInvalidPath
	}
	contentType, ok := ResourceContentType(relative)
	if !ok {
		return SkinResource{}, ErrResourceUnsupportedType
	}
	directory := pathtrust.Join(root, id)
	// Match scan(): symlinked package directories are not catalog entries.
	if info, err := os.Lstat(directory); err != nil || !info.IsDir() || !check(root, id) {
		return SkinResource{}, ErrResourceInvalidPackage
	}
	canonical, err := resourceCanonicalize(directory)
	if err != nil {
		return SkinResource{}, ErrResourceUnavailable
	}
	target, err := resourceCanonicalize(pathtrust.Join(canonical, relative))
	if err != nil {
		return SkinResource{}, ErrResourceUnavailable
	}
	if !resourceStartsWith(target, canonical) {
		return SkinResource{}, ErrResourceInvalidPath
	}
	if info, err := os.Stat(target); err != nil || !info.Mode().IsRegular() {
		return SkinResource{}, ErrResourceUnavailable
	}
	input, err := storage.OpenPrivateFileIn(target)
	if err != nil {
		return SkinResource{}, ErrResourceUnavailable
	}
	defer input.Close()
	if info, err := input.Stat(); err != nil || !info.Mode().IsRegular() {
		return SkinResource{}, ErrResourceUnavailable
	}
	data, err := boundedio.ReadBoundedFileWith(input, MaxResourceBytes, func() error { return ErrResourceTooLarge }, func(error) error { return ErrResourceUnavailable })
	if err != nil {
		return SkinResource{}, err
	}
	return SkinResource{ContentType: contentType, Bytes: data}, nil
}

// ReadStylesheet is read_stylesheet (catalog.rs:1893-1908): a package-local CSS resource as text, the boundary relative @import rules also go through, so every imported sheet is checked against the current manifest and package again. A resource of another type is ErrResourceUnsupportedType and one that is not UTF-8 ErrResourceInvalidEncoding; a leading UTF-8 byte order mark is an encoding marker, not part of the first selector, and is dropped.
func ReadStylesheet(root, id, relative string, check PackageCheck) (string, error) {
	resource, err := ReadResource(root, id, relative, check)
	if err != nil {
		return "", err
	}
	if resource.ContentType != resourceStylesheetType {
		return "", ErrResourceUnsupportedType
	}
	if !utf8.Valid(resource.Bytes) {
		return "", ErrResourceInvalidEncoding
	}
	return strings.TrimPrefix(string(resource.Bytes), "\ufeff"), nil
}
