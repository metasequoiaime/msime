package plugins

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
)

func manifest(kind, content string) string {
	return fmt.Sprintf("schema_version = 1\nkind = %q\nid = \"synthetic\"\nname = \"合成插件\"\nversion = \"1\"\nlicense = \"MIT\"\n%s", kind, content)
}
func packageFolder(t *testing.T, files map[string][]byte) string {
	t.Helper()
	dir := t.TempDir()
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}
func assertFailure(t *testing.T, err error, code, detail string) {
	t.Helper()
	var failure *Error
	if !errors.As(err, &failure) || failure.Code != code || failure.Detail != detail {
		t.Fatalf("got %v, want %s: %s", err, code, detail)
	}
}

func TestPackageDefaultsAndAudioManifestSemantics(t *testing.T) {
	wav := []byte("RIFF0000WAVE")
	for _, tc := range []struct {
		kind, content string
		files         map[string][]byte
	}{
		{"effect", "[effect]\nstyle = \"sparks\"", nil},
		{"phrase_table", "phrases = [{key=\"a\", text=\"合成😀\"}]", nil},
		{"sound", "[sounds]\ndefault=\"key.wav\"\ncommit=\"key.wav\"", map[string][]byte{"key.wav": wav}},
		{"sound", "mode=\"sequence\"\n[sequence]\nsample=\"key.wav\"\nsemitones=[-24,0,24]", map[string][]byte{"key.wav": wav}},
		{"music", "[music]\ntracks=[\"one.OGG\",\"two.wav\"]", map[string][]byte{"one.OGG": []byte("OggS00000000"), "two.wav": wav}},
	} {
		t.Run(tc.kind+tc.content, func(t *testing.T) {
			files := map[string][]byte{"plugin.toml": []byte(manifest(tc.kind, tc.content)), "NOTICE.md": []byte("合成许可")}
			for name, data := range tc.files {
				files[name] = data
			}
			pack, err := ReadSource(packageFolder(t, files))
			if err != nil {
				t.Fatal(err)
			}
			if pack.Kind != Kind(tc.kind) || pack.ID != "synthetic" || pack.Summary["author"] != nil || pack.Summary["description"] != nil || pack.Summary["builtin"] != false {
				t.Fatalf("wrong summary: %#v", pack.Summary)
			}
			if tc.kind == "effect" && (pack.Summary["intensity"] != int64(50) || pack.Summary["particles"] != nil || pack.Summary["duration_ms"] != nil || len(pack.Summary["colors"].([]string)) != 0) {
				t.Fatalf("effect defaults: %#v", pack.Summary)
			}
			if tc.kind == "sound" && strings.Contains(tc.content, "sequence") {
				if pack.Summary["sequence"].(map[string]any)["advance"] != "key" || pack.Summary["sounds"].(map[string]any)["default"] != nil {
					t.Fatalf("sequence defaults: %#v", pack.Summary)
				}
			}
		})
	}
}

func TestPackageRejectsInvalidContentBeforeInstallation(t *testing.T) {
	for _, tc := range []struct{ kind, content, detail string }{
		{"effect", "[effect]\nstyle=\"off\"", "effect.style 只能是 flash、sparks 或 power_mode"},
		{"effect", "[effect]\nstyle=\"flash\"\nintensity=101", "effect.intensity 必须是 0 到 100 之间的整数"},
		{"effect", "[effect]\nstyle=\"flash\"\nparticles=1.0", "effect.particles 必须是 0 到 64 之间的整数"},
		{"effect", "[effect]\nstyle=\"flash\"\nduration_ms=59", "effect.duration_ms 必须是 60 到 1500 之间的整数"},
		{"effect", "[effect]\nstyle=\"flash\"\ncolors=[]", "effect.colors 必须有 1 到 4 个颜色"},
		{"effect", "[effect]\nstyle=\"flash\"\ncolors=[\"#fff\"]", "effect.colors 里的颜色必须写成 #RRGGBB"},
		{"phrase_table", "phrases=[{key=\"a\",text=\"x\"},{key=\"a\",text=\"x\"}]", "短语 a 的「x」重复了"},
		{"phrase_table", "phrases=[{key=\"a\",text=\"x\\ny\"}]", "短语 a 的文本含有换行、制表符等控制字符"},
		{"phrase_table", "phrases=[{key=\"a\",text=\"" + strings.Repeat("😀", 100) + "\"}]", "短语 a 的文本为空或太长"},
		{"sound", "[sounds]\ndefault=\"x.ogg\"", "x.ogg 不是 .wav 文件名，音效包只接受 WAV 音频"},
		{"sound", "[sounds]\nspace=\"key.wav\"", "keys 模式需要 sounds.default"},
		{"sound", "mode=\"sequence\"\n[sequence]\nsample=\"key.wav\"\nsemitones=[25]", "semitones 必须是 -24 到 24 之间的整数"},
		{"music", "[music]\ntracks=[\"one.wav\",\"one.wav\"]", "one.wav 重复了"},
		{"music", "[music]\ntracks=[\"one.wav\"]", "缺少音频文件 one.wav"},
		{"effect", "permissions=[\"network\"]\n[effect]\nstyle=\"flash\"", "插件不能申请权限，permissions 必须为空"},
		{"effect", "z=0\na=0\n[effect]\nstyle=\"flash\"", "plugin.toml 里有未知的键 a"},
	} {
		t.Run(tc.detail, func(t *testing.T) {
			source := packageFolder(t, map[string][]byte{"plugin.toml": []byte(manifest(tc.kind, tc.content))})
			_, err := ReadSource(source)
			assertFailure(t, err, "plugin_invalid", tc.detail)
		})
	}
}

func TestPackageReusesRustDataFixtures(t *testing.T) {
	for _, kind := range []string{"phrase_table", "helpcode", "wordbook", "symbol_set"} {
		for _, validity := range []string{"valid", "invalid"} {
			paths, err := filepath.Glob(filepath.Join("..", "..", "crates", "client-services", "tests", "fixtures", "plugin-packs", validity, kind+"-*"))
			if err != nil || len(paths) == 0 {
				t.Fatalf("missing shared fixtures: %v", err)
			}
			for _, path := range paths {
				t.Run(validity+"/"+filepath.Base(path), func(t *testing.T) {
					_, err := ReadSource(path)
					if (err == nil) != (validity == "valid") || errors.Is(err, ErrNeedsNative) {
						t.Fatalf("fixture verdict: %v", err)
					}
				})
			}
		}
	}
}

func zipSource(t *testing.T, names []string, data [][]byte) string {
	t.Helper()
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for i, name := range names {
		member, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasSuffix(name, "/") {
			continue
		}
		if _, err := member.Write(data[i]); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "source.ZIP")
	if err := os.WriteFile(path, buffer.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func zipSourceWithRawName(t *testing.T, name, data []byte) string {
	t.Helper()
	if len(name) != len("plugin.toml") {
		t.Fatalf("raw ZIP name must preserve the fixture header length")
	}
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	member, err := writer.Create("plugin.toml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := member.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	encoded := bytes.ReplaceAll(buffer.Bytes(), []byte("plugin.toml"), name)
	path := filepath.Join(t.TempDir(), "source.zip")
	if err := os.WriteFile(path, encoded, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestPackageArchiveLayoutAndIgnoredMembers(t *testing.T) {
	content := []byte(manifest("effect", "[effect]\nstyle=\"flash\""))
	source := zipSource(t, []string{"wrapper/", "__MACOSX/._plugin.toml", "wrapper/.hidden/ignored", "wrapper/plugin.toml", "wrapper/NOTICE.md"}, [][]byte{nil, nil, nil, content, []byte("synthetic")})
	pack, err := ReadSource(source)
	if err != nil || len(pack.Files) != 2 {
		t.Fatalf("wrapped archive: %#v, %v", pack, err)
	}
	for _, names := range [][]string{{"../plugin.toml"}, {"/plugin.toml"}, {`a\..\plugin.toml`}, {"C:plugin.toml"}, {"plugin.toml", "wrapper/NOTICE.md"}, {"wrapper/plugin.toml", "other/NOTICE.md"}, {"plugin.toml", "plugin.toml"}, {"deep/nested/"}} {
		t.Run(strings.Join(names, "|"), func(t *testing.T) {
			data := make([][]byte, len(names))
			for i := range data {
				data[i] = content
			}
			source := zipSource(t, names, data)
			_, err := ReadSource(source)
			if err == nil || errors.Is(err, ErrNeedsNative) {
				t.Fatalf("unsafe archive accepted: %v", err)
			}
		})
	}
}

func TestPackageArchivePathUsesHostSeparatorsWithoutNativeFallback(t *testing.T) {
	content := []byte(manifest("effect", "[effect]\nstyle=\"flash\""))
	source := zipSource(t, []string{`wrapper\plugin.toml`}, [][]byte{content})
	pack, err := ReadSource(source)
	if errors.Is(err, ErrNeedsNative) {
		t.Fatalf("archive path still requires native validation: %v", err)
	}
	if runtime.GOOS == "windows" {
		if err != nil || len(pack.Files) != 1 {
			t.Fatalf("Windows archive path: %#v, %v", pack, err)
		}
		return
	}
	assertFailure(t, err, "plugin_invalid", `wrapper\plugin.toml 不是有效的文件名`)
}

func TestPackageArchiveRejectsNonUTF8NamesWithoutNativeFallback(t *testing.T) {
	content := []byte(manifest("effect", "[effect]\nstyle=\"flash\""))
	name := []byte{0xff, 'l', 'u', 'g', 'i', 'n', '.', 't', 'o', 'm', 'l'}
	source := zipSourceWithRawName(t, name, content)
	_, err := ReadSource(source)
	if errors.Is(err, ErrNeedsNative) {
		t.Fatalf("non-UTF-8 archive name still requires native validation: %v", err)
	}
	assertFailure(t, err, "plugin_archive", "不是有效的 zip 文件，或用了不支持的压缩方式")
}

func TestPackageSourceLimitsAndNotices(t *testing.T) {
	content := []byte(manifest("effect", "[effect]\nstyle=\"flash\""))
	for _, tc := range []struct {
		name   string
		size   int
		detail string
	}{{"unused.bin", 1, "unused.bin 没有在 plugin.toml 里用到"}, {"notice.md", 64*1024 + 1, "notice.md 太大"}, {"CON.txt", 0, "CON.txt 不是有效的文件名"}} {
		_, err := ReadSource(packageFolder(t, map[string][]byte{"plugin.toml": content, tc.name: make([]byte, tc.size)}))
		assertFailure(t, err, "plugin_invalid", tc.detail)
	}
	files := map[string][]byte{"plugin.toml": content}
	for i := 0; i < 16; i++ {
		files[fmt.Sprintf("notice%d.txt", i)] = nil
	}
	_, err := ReadSource(packageFolder(t, files))
	assertFailure(t, err, "plugin_invalid", "插件太大")
	files = map[string][]byte{"plugin.toml": content, ".ignored": nil}
	if pack, err := ReadSource(packageFolder(t, files)); err != nil || len(pack.Files) != 1 {
		t.Fatalf("hidden file: %#v, %v", pack, err)
	}
}

func TestPackageRefusesDamagedAudioAndReservedIDs(t *testing.T) {
	files := map[string][]byte{"plugin.toml": []byte(manifest("sound", "[sounds]\ndefault=\"key.wav\"")), "key.wav": []byte("not a WAV header")}
	_, err := ReadSource(packageFolder(t, files))
	assertFailure(t, err, "plugin_invalid", "key.wav 不是 WAV 或 Ogg 音频")
	files["key.wav"] = []byte("RIFF0000WAVE")
	files["plugin.toml"] = []byte(strings.Replace(string(files["plugin.toml"]), `id = "synthetic"`, `id = "default"`, 1))
	_, err = ReadSource(packageFolder(t, files))
	assertFailure(t, err, "plugin_reserved", "")
}

func TestPackageRetainsNativeValidationForOtherTypesAndNonRegularFiles(t *testing.T) {
	source := packageFolder(t, map[string][]byte{"plugin.toml": []byte(manifest("script", ""))})
	_, err := ReadSource(source)
	if Script.Supported() {
		assertFailure(t, err, "plugin_invalid", "不支持这个 schema_version，script 插件必须写 schema_version = 2")
		if err := os.WriteFile(filepath.Join(source, "plugin.toml"), []byte("schema_version=2\nkind=\"script\"\n"), 0600); err != nil {
			t.Fatal(err)
		}
		_, err = ReadSource(source)
		assertFailure(t, err, "plugin_invalid", "id 必须是字符串")
		source = packageFolder(t, map[string][]byte{"plugin.toml": []byte(scriptManifest("")), "main.wasm": {1}})
		if _, err := ReadSource(source); !errors.Is(err, ErrNeedsNative) {
			t.Fatal(err)
		}
	} else {
		assertFailure(t, err, "plugin_invalid", "kind 不是已知的插件类型")
	}

	if runtime.GOOS == "windows" {
		return
	}
	dir := packageFolder(t, map[string][]byte{"plugin.toml": []byte(manifest("effect", "[effect]\nstyle=\"flash\""))})
	if err := os.Symlink(filepath.Join(dir, "plugin.toml"), filepath.Join(dir, "link.txt")); err != nil {
		t.Fatal(err)
	}
	_, err = ReadSource(dir)
	assertFailure(t, err, "plugin_invalid", "link.txt 是符号链接")

	dir = packageFolder(t, map[string][]byte{"plugin.toml": []byte(manifest("effect", "[effect]\nstyle=\"flash\""))})
	if err := os.Mkdir(filepath.Join(dir, "nested"), 0700); err != nil {
		t.Fatal(err)
	}
	_, err = ReadSource(dir)
	assertFailure(t, err, "plugin_invalid", "nested 是子文件夹")
}

func TestArchiveCentralDirectoryBudgetAndMemberLimit(t *testing.T) {
	for _, count := range []int{65, 600} {
		names := make([]string, count)
		for i := range names {
			names[i] = fmt.Sprintf("%04d-%s", i, strings.Repeat("x", 1024))
		}
		sort.Strings(names)
		_, err := ReadSource(zipSource(t, names, make([][]byte, count)))
		var failure *Error
		if !errors.As(err, &failure) || failure.Code != "plugin_archive" {
			t.Fatalf("unbounded directory: %v", err)
		}
	}
}

func TestPackageRejectsZIPChecksumAndDeclaredLengthMismatch(t *testing.T) {
	source := zipSource(t, []string{"plugin.toml"}, [][]byte{[]byte(manifest("effect", "[effect]\nstyle=\"flash\""))})
	data, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	central := bytes.Index(data, []byte{'P', 'K', 1, 2})
	if central < 0 {
		t.Fatal("missing central directory")
	}
	for _, offset := range []int{16, 24} {
		broken := bytes.Clone(data)
		if offset == 16 {
			broken[central+offset] ^= 1
		} else {
			binary.LittleEndian.PutUint32(broken[central+offset:], 1)
		}
		if err := os.WriteFile(source, broken, 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := ReadSource(source); err == nil {
			t.Fatal("corrupt ZIP was accepted")
		}
	}
	files := map[string][]byte{}
	for _, tc := range []struct {
		content string
		size    uint64
	}{{"abc", 2}, {"abc", 4}} {
		err := readMember(files, "notice.txt", strings.NewReader(tc.content), tc.size)
		assertFailure(t, err, "plugin_invalid", "notice.txt 的大小与记录的不符")
	}
}
