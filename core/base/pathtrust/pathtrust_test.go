package pathtrust

import (
	"runtime"
	"testing"
)

func TestAliasesRequireTheExactSystemTarget(t *testing.T) {
	apple := runtime.GOOS == "darwin" || runtime.GOOS == "ios"
	android := runtime.GOOS == "android"
	cases := []struct {
		path, target string
		want         bool
	}{
		{"/tmp", "private/tmp", apple},
		{"/var", "/private/var", apple},
		{"/tmp/", "/private/tmp", apple},
		{"/tmp", "/Users/synthetic/outside", false},
		{"/tmp/work", "/private/tmp/work", false},
		{"/data/user/0", "/data/data", android},
		{"/data/user/0", "/data/local/tmp", false},
		{"/data/user/10", "/data/data", false},
	}
	for _, c := range cases {
		if got := TrustedSystemAliasTarget(c.path, c.target); got != c.want {
			t.Errorf("TrustedSystemAliasTarget(%q, %q) = %v, want %v", c.path, c.target, got, c.want)
		}
	}
}

func TestPathsFollowRustComponents(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Run("windows", func(t *testing.T) {
			parent, ok := Parent(`C:\Users\a`)
			if !ok || parent != `C:\Users` {
				t.Errorf(`Parent(C:\Users\a) = %q, %v`, parent, ok)
			}
			if _, ok := Parent(`C:\`); ok {
				t.Error(`C:\ has no parent`)
			}
		})
		return
	}
	parents := []struct {
		path, parent string
		ok           bool
	}{
		{"/a/b", "/a", true},
		{"/a", "/", true},
		{"/", "", false},
		{"", "", false},
		{"a", "", true},
		{"./a", ".", true},
		{"a//b/", "a", true},
		{"a/./b", "a", true},
		{"/a/..", "/a", true},
	}
	for _, c := range parents {
		if parent, ok := Parent(c.path); parent != c.parent || ok != c.ok {
			t.Errorf("Parent(%q) = %q, %v, want %q, %v", c.path, parent, ok, c.parent, c.ok)
		}
	}
	names := []struct {
		path, name string
		ok         bool
	}{
		{"/a/b", "b", true},
		{"/a/b/", "b", true},
		{"/a/b/.", "b", true},
		{"/a/..", "", false},
		{"/", "", false},
		{"", "", false},
	}
	for _, c := range names {
		if name, ok := FileName(c.path); name != c.name || ok != c.ok {
			t.Errorf("FileName(%q) = %q, %v, want %q, %v", c.path, name, ok, c.name, c.ok)
		}
	}
	if !Same("/tmp/", "/tmp") || !Same("//tmp", "/tmp") || Same("/a/../b", "/b") || Same("a", "/a") {
		t.Error("Same must compare components without resolving ..")
	}
	joins := []struct{ base, rel, want string }{
		{"/", "tmp", "/tmp"},
		{"/a", "b", "/a/b"},
		{"/a", "/b", "/b"},
		{"", "b", "b"},
		{"/a/", "b", "/a/b"},
	}
	for _, c := range joins {
		if got := Join(c.base, c.rel); got != c.want {
			t.Errorf("Join(%q, %q) = %q, want %q", c.base, c.rel, got, c.want)
		}
	}
	if got := normalizeLexical("/../a/./b/../c"); got != "/a/c" {
		t.Errorf("normalizeLexical = %q", got)
	}
}

// 仓库固定 Rust 1.97.1 的 Path::strip_prefix 在真实 Ubuntu 上产生的 38 个 Unix 向量；保留首尾裁剪、原始内部字节、空前缀及组件边界。
func TestDataDirStripPrefixMatchesRustUnixVectors(t *testing.T) {
	if runtime.GOOS == "windows" {
		return
	}
	cases := []struct {
		path, prefix, rest string
		ok                 bool
	}{
		{"/source/nested//./file", "/source", "nested//./file", true},
		{"/source///./a", "/source", "a", true},
		{"/source/a//.", "/source", "a", true},
		{"/source/a//b/", "/source", "a//b", true},
		{"/source/a/../b", "/source", "a/../b", true},
		{"/source-other/a", "/source", "", false},
		{"/source", "/source", "", true},
		{"/source/./", "/source", "", true},
		{"/source/a", "/source/./", "a", true},
		{"/source/a", "/source//", "a", true},
		{"/source", "/source/a", "", false},
		{"/source/a", "source", "", false},
		{"a//./b///", "a", "b", true},
		{"./a//b/.", ".", "a//b", true},
		{"a", "./", "", false},
		{"./a", "a", "", false},
		{"a/../b", "a", "../b", true},
		{"../a//./b", "..", "a//./b", true},
		{"/a//./b///", "", "/a//./b", true},
		{"a//./b///", "", "a//./b", true},
		{"./", "", ".", true},
		{"", "", "", true},
		{"", ".", "", false},
		{".", "", ".", true},
		{".", ".", "", true},
		{"///", "", "/", true},
		{"//a///b//.", "", "//a///b", true},
		{"//a///b//.", "/", "a///b", true},
		{"/a", "/", "a", true},
		{"/", "/", "", true},
		{"/a", "//a", "", true},
		{"a///b//./c/.", "a/b", "c", true},
		{"/source/.../a", "/source", ".../a", true},
		{"/source/中文//./文件", "/source", "中文//./文件", true},
		{"/source/..//a", "/source/..", "a", true},
		{"/source/./../a", "/source/..", "a", true},
		{"//./source//./nested///file/.", "/source", "nested///file", true},
		{"./a/./b", "./a", "b", true},
	}
	for _, test := range cases {
		got, ok := StripPrefix(test.path, test.prefix)
		if got != test.rest || ok != test.ok {
			t.Errorf("StripPrefix(%q, %q) = %q, %v; Rust = %q, %v", test.path, test.prefix, got, ok, test.rest, test.ok)
		}
	}
	t.Logf("%d real Rust Unix vectors", len(cases))
}
