package plugins

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"unicode/utf8"

	"msime/core/base/boundedio"
	"msime/core/base/storage"
	"msime/core/base/text"
)

const (
	maxSourceFileBytes    = 16 * 1024 * 1024
	maxSourceBytes        = 66 * 1024 * 1024
	maxSourceFiles        = MaxFiles
	maxArchiveBytes       = 80 * 1024 * 1024
	maxArchiveMembers     = 64
	maxDirectoryReadBytes = 384 * 1024
)

// ErrNeedsNative 表示该类型或路径尚未迁移；调用方必须在安装前回退。
var ErrNeedsNative = errors.New("plugin validation requires native implementation")

type Error struct {
	Code   string
	Detail string
}

func (e *Error) Error() string    { return e.Code + ": " + e.Detail }
func invalid(detail string) error { return &Error{Code: "plugin_invalid", Detail: detail} }
func archiveError() error {
	return &Error{Code: "plugin_archive", Detail: "不是有效的 zip 文件，或用了不支持的压缩方式"}
}

// ReadSource 读取同一份有界快照，校验与安装均使用这些字节；没有脚本校验器的调用方保留原生边界，不创建插件目录。
func ReadSource(source string) (*Package, error) {
	return (Reader{}).ReadSource(source)
}

func (reader Reader) ReadSource(source string) (*Package, error) {
	info, err := os.Lstat(source)
	if err != nil {
		return nil, &Error{Code: "plugin_unsupported_source"}
	}
	var files map[string][]byte
	switch {
	case info.IsDir():
		files, err = readFolder(source)
	case info.Mode().IsRegular() && strings.EqualFold(filepath.Ext(source), ".zip"):
		files, err = readArchive(source)
	default:
		return nil, &Error{Code: "plugin_unsupported_source"}
	}
	if err != nil {
		return nil, err
	}
	return reader.checkPackage(files, false)
}

// ReadDirectory 载入现有包，允许应用自带包的保留 id；调用方还要匹配目录名和类型，与导入共用检查，不执行安装或授权写入。
func ReadDirectory(directory string) (*Package, error) {
	return (Reader{}).ReadDirectory(directory)
}

func (reader Reader) ReadDirectory(directory string) (*Package, error) {
	files, err := readFolder(directory)
	if err != nil {
		return nil, err
	}
	return reader.checkPackage(files, true)
}

func validFileName(name string) bool {
	if name == "" || len(name) > 64 || !(text.IsASCIIAlphabetic(name[:1]) || text.IsASCIIDigits(name[:1])) || strings.ContainsAny(name, `/\`) || !text.IsASCIIIdentifierWithDots(name) {
		return false
	}
	stem := strings.ToLower(strings.SplitN(name, ".", 2)[0])
	return stem != "con" && stem != "prn" && stem != "aux" && stem != "nul" && !(len(stem) == 4 && (strings.HasPrefix(stem, "com") || strings.HasPrefix(stem, "lpt")) && stem[3] >= '0' && stem[3] <= '9')
}

type sourceBudget struct {
	files int
	bytes uint64
}

func (b *sourceBudget) take(size uint64) error {
	if b.files >= maxSourceFiles || size > maxSourceFileBytes || size > maxSourceBytes-b.bytes {
		return invalid("插件太大")
	}
	b.files++
	b.bytes += size
	return nil
}

func readMember(files map[string][]byte, name string, reader io.Reader, size uint64) error {
	if !validFileName(name) {
		return invalid(fmt.Sprintf("%s 不是有效的文件名", name))
	}
	if _, exists := files[name]; exists {
		return invalid(fmt.Sprintf("%s 出现了两次", name))
	}
	data, err := boundedio.ReadBounded(reader, size)
	if errors.Is(err, boundedio.ErrExceededLimit) || (err == nil && uint64(len(data)) != size) {
		return invalid(fmt.Sprintf("%s 的大小与记录的不符", name))
	}
	if err != nil {
		return err
	}
	files[name] = data
	return nil
}

func readFolder(source string) (map[string][]byte, error) {
	dir, err := storage.OpenPrivateDirectory(source)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	names, err := dir.ReadNames()
	if err != nil {
		return nil, err
	}
	sort.Strings(names)
	files := make(map[string][]byte)
	var budget sourceBudget
	for _, name := range names {
		if !utf8.ValidString(name) {
			return nil, invalid("有文件名不是 UTF-8 编码")
		}
		if strings.HasPrefix(name, ".") {
			continue
		}
		if !utf8.ValidString(name) {
			return nil, invalid("有文件名不是 UTF-8 编码")
		}
		info, err := os.Lstat(filepath.Join(source, name))
		if err != nil {
			return nil, err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return nil, invalid(fmt.Sprintf("%s 是符号链接", name))
		}
		if info.IsDir() {
			return nil, invalid(fmt.Sprintf("%s 是子文件夹", name))
		}
		if !info.Mode().IsRegular() {
			return nil, invalid(fmt.Sprintf("%s 不是普通文件", name))
		}
		file, err := dir.OpenFile(name)
		if err != nil {
			return nil, err
		}
		info, err = file.Stat()
		if err == nil {
			err = budget.take(uint64(info.Size()))
		}
		if err == nil {
			err = readMember(files, name, file, uint64(info.Size()))
		}
		closeErr := file.Close()
		if err != nil {
			return nil, err
		}
		if closeErr != nil {
			return nil, closeErr
		}
	}
	return files, nil
}

// archivePathParts 与 Rust 的 Path::components 保持平台语义：Unix 把反斜杠当作文件名字符，Windows 把它当作分隔符。
func archivePathParts(name string) []string {
	separators := "/"
	if runtime.GOOS == "windows" {
		separators += `\`
	}
	parts := make([]string, 0, 2)
	for _, part := range strings.FieldsFunc(name, func(r rune) bool { return strings.ContainsRune(separators, r) }) {
		if part != "." {
			parts = append(parts, part)
		}
	}
	return parts
}

// ZIP 中央目录解析有独立读取预算，不能等分配全部条目后才检查数量。
type directoryBudget struct {
	reader  io.ReaderAt
	left    int64
	enabled bool
}

func (b *directoryBudget) ReadAt(p []byte, offset int64) (int, error) {
	if b.enabled && int64(len(p)) > b.left {
		return 0, &Error{Code: "plugin_archive", Detail: "压缩包的目录太大，里面的文件远多于插件允许的数量"}
	}
	n, err := b.reader.ReadAt(p, offset)
	if b.enabled {
		b.left -= int64(n)
	}
	return n, err
}

func readArchive(source string) (map[string][]byte, error) {
	file, err := storage.OpenPrivateFileIn(source)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	return readArchiveAt(file, info.Size())
}

// ReadArchiveBytes 用于复核待发布归档，沿用本地导入的所有预算及内容规则。
func ReadArchiveBytes(data []byte) (*Package, error) {
	return (Reader{}).ReadArchiveBytes(data)
}

func (reader Reader) ReadArchiveBytes(data []byte) (*Package, error) {
	files, err := readArchiveAt(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	return reader.checkPackage(files, false)
}

func readArchiveAt(input io.ReaderAt, size int64) (map[string][]byte, error) {
	if size > maxArchiveBytes {
		return nil, &Error{Code: "plugin_archive", Detail: "压缩包太大"}
	}
	budgetReader := &directoryBudget{reader: input, left: maxDirectoryReadBytes, enabled: true}
	reader, err := zip.NewReader(budgetReader, size)
	if err != nil && !(errors.Is(err, zip.ErrInsecurePath) && reader != nil) {
		var failure *Error
		if errors.As(err, &failure) {
			return nil, failure
		}
		return nil, archiveError()
	}
	budgetReader.enabled = false
	if len(reader.File) > maxArchiveMembers {
		return nil, &Error{Code: "plugin_archive", Detail: "压缩包里的文件太多"}
	}
	type member struct {
		file  *zip.File
		parts []string
	}
	members := make([]member, 0, len(reader.File))
	for _, file := range reader.File {
		name := file.Name
		if name == "" || strings.HasPrefix(name, "/") || strings.HasPrefix(name, `\`) || strings.Contains(name, ":") {
			return nil, &Error{Code: "plugin_archive", Detail: fmt.Sprintf("%s 不是普通的相对文件路径", name)}
		}
		for _, part := range strings.FieldsFunc(name, func(r rune) bool { return r == '/' || r == '\\' }) {
			if part == ".." {
				return nil, &Error{Code: "plugin_archive", Detail: fmt.Sprintf("%s 不是普通的相对文件路径", name)}
			}
		}
		if !utf8.ValidString(name) {
			return nil, archiveError()
		}
		parts := archivePathParts(name)
		if len(parts) == 0 {
			return nil, archiveError()
		}
		ignored := parts[0] == "__MACOSX"
		for _, part := range parts {
			ignored = ignored || strings.HasPrefix(part, ".")
		}
		if ignored {
			continue
		}
		if file.Mode()&os.ModeSymlink != 0 {
			return nil, invalid(fmt.Sprintf("%s 是符号链接", name))
		}
		if strings.HasSuffix(name, "/") {
			if len(parts) > 1 {
				return nil, invalid(fmt.Sprintf("%s 是子文件夹", name))
			}
			continue
		}
		members = append(members, member{file, parts})
	}
	wrapper := ""
	if len(members) > 0 && len(members[0].parts) == 2 {
		wrapper = members[0].parts[0]
	}
	files := make(map[string][]byte)
	var budget sourceBudget
	for _, member := range members {
		parts := member.parts
		if (wrapper == "" && len(parts) != 1) || (wrapper != "" && (len(parts) != 2 || parts[0] != wrapper)) {
			return nil, invalid(fmt.Sprintf("%s 是子文件夹", strings.Join(parts, "/")))
		}
		if err := budget.take(member.file.UncompressedSize64); err != nil {
			return nil, err
		}
		if member.file.Flags&1 != 0 {
			return nil, archiveError()
		}
		input, err := member.file.Open()
		if err != nil {
			return nil, archiveError()
		}
		err = readMember(files, parts[len(parts)-1], input, member.file.UncompressedSize64)
		closeErr := input.Close()
		if err != nil {
			return nil, err
		}
		if closeErr != nil {
			return nil, closeErr
		}
	}
	return files, nil
}
