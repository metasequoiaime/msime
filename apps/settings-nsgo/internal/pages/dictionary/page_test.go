package dictionary_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/nsgo-dev/nsgo/core"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/dictionary"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/rust/rusttest"
)

func TestTheTableListsTheQuickPhrasesWhenThePageOpens(t *testing.T) {
	f := start(t, setup{})
	f.dict.add(dictionary.Entry{Kind: "quick_phrase", Key: "dz", Value: "地址", Weight: 10, Source: "user"})
	f.dict.add(dictionary.Entry{Kind: "quick_phrase", Key: "yx", Value: "邮箱", Weight: 20, Source: "bundled"})
	f.settle()
	browse := f.waitCalls("browse", 1)
	first := browse[0]
	if first["kind"] != "quick_phrase" || number(first["offset"]) != 0 || number(first["limit"]) != dictionary.PageSize || first["query"] != "" {
		t.Fatalf("browse = %v, want the first page of quick phrases", first)
	}
	f.waitText("lookup-status", "第 1–2 条")
	f.app.Find("text:地址")
	f.app.Find("text:内置")
	// The macOS settings let the bundled quick phrases be re-weighted.
	f.app.Find("entry-1-edit >> text:调权重")
	f.app.Find("entry-0-edit >> text:编辑")
}

func TestBundledEntriesAreReadOnlyOutsideMacOS(t *testing.T) {
	f := start(t, setup{platform: hostenv.PlatformWindows})
	f.dict.add(dictionary.Entry{Kind: "quick_phrase", Key: "yx", Value: "邮箱", Weight: 20, Source: "bundled"})
	f.settle()
	f.waitText("lookup-status", "第 1–1 条")
	if f.app.Exists("entry-0-edit") || f.app.Exists("entry-0-remove") {
		t.Error("a bundled entry offers edits on Windows")
	}
}

func TestAddingAnEntrySendsAnEditAndListsAgain(t *testing.T) {
	f := start(t, setup{})
	f.settle()
	f.waitCalls("browse", 1)
	f.app.Press("add-entry")
	f.app.Type("entry-key", "dz")
	f.app.Type("entry-value", "地址")
	f.app.Find("entry-key-hint")
	f.app.Press("entry-save")
	edits := f.waitCalls("edit", 1)
	edit := edits[0]
	if edit["previous"] != nil {
		t.Errorf("previous = %v, want null for a new entry", edit["previous"])
	}
	replacement, _ := edit["replacement"].(map[string]any)
	if replacement["kind"] != "quick_phrase" || replacement["key"] != "dz" || replacement["value"] != "地址" || number(replacement["weight"]) != 10 {
		t.Errorf("replacement = %v", replacement)
	}
	if id, _ := edit["request_id"].(string); !strings.HasPrefix(id, "ui-add-") {
		t.Errorf("request_id = %q, want ui-add-…", id)
	}
	// Writes run as jobs, so an import or a release of the input sessions may take its time.
	if len(f.core.CallsTo("job.start")) == 0 {
		t.Error("the edit did not run as a job")
	}
	f.app.WaitForGone("entry-form", 5*time.Second)
	f.waitText("lookup-status", "第 1–1 条")
}

func TestAnEmptyEntryIsRefusedOnThePage(t *testing.T) {
	f := start(t, setup{})
	f.settle()
	f.app.Press("add-entry")
	f.app.Type("entry-key", "dz")
	f.app.Press("entry-save")
	f.waitText("dictionary-error", "编码和短语不能为空。")
	if len(f.dict.calls("edit")) != 0 {
		t.Error("an empty entry reached the dictionary")
	}
}

func TestRemovingAnEntryAsksFirst(t *testing.T) {
	f := start(t, setup{})
	f.dict.add(dictionary.Entry{Kind: "quick_phrase", Key: "dz", Value: "地址", Weight: 10, Source: "user"})
	f.settle()
	f.waitText("lookup-status", "第 1–1 条")
	f.app.Press("entry-0-remove")
	f.app.Find(`text:“地址”（dz）将被删除，此操作无法撤销。`)
	f.app.Press("confirm-cancel")
	if len(f.dict.calls("edit")) != 0 {
		t.Fatal("cancelling removed the entry")
	}
	f.app.Press("entry-0-remove")
	f.app.Press("confirm-yes")
	edits := f.waitCalls("edit", 1)
	if edits[0]["replacement"] != nil {
		t.Errorf("replacement = %v, want null", edits[0]["replacement"])
	}
	if id, _ := edits[0]["request_id"].(string); !strings.HasPrefix(id, "ui-remove-") {
		t.Errorf("request_id = %q", id)
	}
	f.waitText("lookup-status", "未找到匹配词条")
}

func TestARefusalIsWordedByItsCode(t *testing.T) {
	f := start(t, setup{})
	f.dict.add(dictionary.Entry{Kind: "quick_phrase", Key: "dz", Value: "地址", Weight: 10, Source: "user"})
	f.dict.refuse["edit"] = "dictionary_busy"
	f.settle()
	f.waitText("lookup-status", "第 1–1 条")
	f.app.Press("entry-0-edit")
	f.app.Clear("entry-value")
	f.app.Type("entry-value", "住址")
	f.app.Press("entry-save")
	f.waitText("dictionary-error", "词库正在被输入法占用")
	f.dict.refuse["edit"] = "dictionary_invalid_entry"
	f.app.Press("entry-save")
	f.waitText("dictionary-error", "快捷短语编码只能包含英文字母")
}

func TestPagesTurnAHundredAtATime(t *testing.T) {
	f := start(t, setup{})
	for _, e := range quickPhrases(150) {
		f.dict.add(e)
	}
	f.settle()
	f.waitText("lookup-status", "第 1–100 条，后面还有结果")
	if f.app.Enabled("lookup-previous") {
		t.Error("上一页 is enabled on the first page")
	}
	f.app.Press("lookup-next")
	f.waitText("lookup-status", "第 101–150 条")
	browse := f.dict.calls("browse")
	if last := browse[len(browse)-1]; number(last["offset"]) != 100 {
		t.Errorf("offset = %v, want 100", last["offset"])
	}
	if f.app.Enabled("lookup-next") {
		t.Error("下一页 is enabled on the last page")
	}
}

func TestTypingFiltersOnceTypingPauses(t *testing.T) {
	f := start(t, setup{})
	f.dict.add(dictionary.Entry{Kind: "quick_phrase", Key: "dz", Value: "地址", Weight: 10, Source: "user"})
	f.dict.add(dictionary.Entry{Kind: "quick_phrase", Key: "yx", Value: "邮箱", Weight: 10, Source: "user"})
	f.settle()
	f.waitText("lookup-status", "第 1–2 条")
	before := len(f.dict.calls("browse"))
	f.app.Type("lookup-search-input", "yx")
	f.settle()
	f.waitText("lookup-status", "第 1–1 条")
	browse := f.dict.calls("browse")
	if last := browse[len(browse)-1]; last["query"] != "yx" {
		t.Errorf("query = %v, want yx", last["query"])
	}
	if len(browse)-before > 2 {
		t.Errorf("%d lists for one search, want the keystrokes coalesced", len(browse)-before)
	}
}

func TestCantoneseListsThePersonalDictionaryWithItsPendingRequests(t *testing.T) {
	f := start(t, setup{})
	f.dict.add(dictionary.Entry{Kind: "cantonese", Key: "nei hou", Value: "你好", Weight: 100000, Source: "user"})
	f.dict.pending = 2
	f.dict.failures = []dictionary.Failure{{RequestID: "r1", Label: "你好", Error: "busy"}}
	f.settle()
	f.chooseOption("lookup-kind-select", "中文 · 粤语")
	f.settle()
	lists := f.waitCalls("list", 1)
	if lists[0]["kind"] != "cantonese" {
		t.Errorf("list kind = %v", lists[0]["kind"])
	}
	f.waitText("dictionary-pending", "2 项等待键盘同步")
	f.app.Find("dictionary-failures")
	f.app.Press("failure-r1-retry")
	retries := f.waitCalls("retry", 1)
	if retries[0]["request_id"] != "r1" {
		t.Errorf("retry = %v", retries[0])
	}
	f.app.WaitForGone("dictionary-failures", 5*time.Second)
	// A new Cantonese word starts at the weight the Cantonese scheme ranks a user's word with.
	f.app.Press("add-entry")
	f.app.Find("entry-key-hint")
	if got := f.app.Find("entry-key-hint").Text; !strings.Contains(got, "粤拼") {
		t.Errorf("hint = %q", got)
	}
}

func TestALanguageDictionaryIsLookedUpReadOnly(t *testing.T) {
	f := start(t, setup{})
	f.dict.add(dictionary.Entry{Kind: "japanese", Key: "にほん", Value: "日本", Weight: 1, Source: "bundled"})
	f.settle()
	f.chooseOption("lookup-kind-select", "日语")
	f.settle()
	f.app.WaitUntil(5*time.Second, func() bool {
		f.app.Advance(20 * time.Millisecond)
		for _, b := range f.dict.calls("browse") {
			if b["kind"] == "japanese" {
				return true
			}
		}
		return false
	})
	f.waitText("resource-status", "第 1–1 条")
	if len(f.app.Query("text:读音")) == 0 {
		t.Error("the Japanese table does not call its codes readings")
	}
	f.app.Find("text:基础词库只读，显示假名读音与词条。")
	if f.app.Exists("add-entry") || f.app.Exists("entry-0-edit") {
		t.Error("a language dictionary offers writes")
	}
	f.chooseOption("lookup-kind-select", "中文 · 注音")
	f.settle()
	f.waitText("resource-status", "中文 · 注音词库尚未安装")
}

// pick answers the next file pick with a file at path named name.
func (f *fixture) pick(path, name string) {
	info, err := os.Stat(path)
	if err != nil {
		f.t.Fatal(err)
	}
	f.app.PickFiles = func(core.FilesRequest) []core.File {
		return []core.File{{Name: name, Path: path, Size: info.Size(), MIME: "text/plain"}}
	}
}

func utf16LE(s string) []byte {
	out := []byte{0xff, 0xfe}
	for _, u := range utf16.Encode([]rune(s)) {
		out = append(out, byte(u), byte(u>>8))
	}
	return out
}

func TestImportReadsTheFileThroughThePickerAndReports(t *testing.T) {
	f := start(t, setup{})
	f.settle()
	f.app.Press("tab-manage")
	dir := t.TempDir()
	path := filepath.Join(dir, "words.txt")
	if err := os.WriteFile(path, utf16LE("地址\tdz\t10\n邮箱\tyx\t10\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	f.pick(path, "words.txt")
	f.app.Press("import")
	imports := f.waitCalls("import", 1)
	got := imports[0]
	if got["kind"] != "quick_phrase" || got["format"] != "standard" || got["text"] != "地址\tdz\t10\n邮箱\tyx\t10\n" {
		t.Errorf("import = %v, want the decoded UTF-16 text as standard quick phrases", got)
	}
	if id, _ := got["request_id"].(string); !strings.HasPrefix(id, "ui-import-") {
		t.Errorf("request_id = %q", id)
	}
	if len(f.app.FilePicks) != 1 || !strings.Contains(strings.Join(f.app.FilePicks[0].Types, ","), ".scel") {
		t.Errorf("picker offered %v", f.app.FilePicks)
	}
	f.waitText("dictionary-notice", "快捷短语导入完成，共 2 条。")
}

func TestARimeFileIsImportedAsRime(t *testing.T) {
	f := start(t, setup{})
	f.settle()
	f.app.Press("tab-manage")
	path := filepath.Join(t.TempDir(), "luna.dict.yaml")
	if err := os.WriteFile(path, []byte("---\nname: luna\n...\n地址\tdi zhi\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	f.pick(path, "luna.dict.yaml")
	f.app.Press("import")
	imports := f.waitCalls("import", 1)
	if imports[0]["format"] != "rime" {
		t.Errorf("format = %v, want rime from the extension", imports[0]["format"])
	}
}

// scelCore adds dictionary_scel_text, converting any cell dictionary into two pinyin rows.
func scelCore(c *rusttest.Core) {
	c.Handle(rust.Method{Name: "dictionary_scel_text", Shape: "buf", Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}},
		func(params json.RawMessage) (any, error) {
			var req struct {
				Bytes string `json:"bytes_base64"`
			}
			if json.Unmarshal(params, &req) != nil || req.Bytes == "" {
				return nil, rusttest.Failf("dictionary_scel_invalid", nil)
			}
			return map[string]any{"name": "城市", "category": "地名", "entries": 2, "text": "北京\tbei'jing\n上海\tshang'hai\n"}, nil
		})
}

func TestACellDictionaryIsConvertedForPinyinOnly(t *testing.T) {
	f := start(t, setup{core: scelCore})
	f.settle()
	f.app.Press("tab-manage")
	path := filepath.Join(t.TempDir(), "cities.bin")
	if err := os.WriteFile(path, append([]byte{0x40, 0x15, 0x00, 0x00}, make([]byte, 32)...), 0o600); err != nil {
		t.Fatal(err)
	}
	// Recognised by its header although named otherwise: the quick phrases cannot take it.
	f.pick(path, "cities.bin")
	f.app.Press("import")
	f.waitText("dictionary-error", "搜狗细胞词库只能导入拼音词库")
	if len(f.dict.calls("import")) != 0 {
		t.Fatal("a cell dictionary reached the quick phrases")
	}
	f.chooseOption("transfer-kind-select", "中文 · 拼音")
	f.pick(path, "cities.bin")
	f.app.Press("import")
	imports := f.waitCalls("import", 1)
	if imports[0]["kind"] != "pinyin" || imports[0]["format"] != "standard" || imports[0]["text"] != "北京\tbei'jing\n上海\tshang'hai\n" {
		t.Errorf("import = %v", imports[0])
	}
	f.waitText("dictionary-notice", "已读取搜狗细胞词库「城市」的 2 个词条。拼音导入完成，共 2 条。")
	f.waitText("dictionary-notice", "不能发布到社区")
}

func TestAFileOverTheBoundIsRefusedBeforeItIsRead(t *testing.T) {
	f := start(t, setup{core: scelCore})
	f.settle()
	f.app.Press("tab-manage")
	path := filepath.Join(t.TempDir(), "huge.scel")
	if err := os.WriteFile(path, make([]byte, dictionary.MaxScelBytes+1), 0o600); err != nil {
		t.Fatal(err)
	}
	f.pick(path, "huge.scel")
	f.app.Press("import")
	f.waitText("dictionary-error", "快捷短语导入失败：细胞词库不能超过 8 MB。")
	if len(f.core.CallsTo("dictionary_scel_text")) != 0 || len(f.dict.calls("import")) != 0 {
		t.Error("a file over the bound was sent on")
	}
}

func TestExportSavesTheKindThroughTheSaveDialog(t *testing.T) {
	f := start(t, setup{})
	f.dict.exported["pinyin"] = "你好\tni'hao\t10\n好\thao\t5\n"
	f.settle()
	f.app.Press("tab-manage")
	f.chooseOption("transfer-kind-select", "中文 · 拼音")
	dir := t.TempDir()
	f.app.SaveFile = func(r core.SaveRequest) string { return filepath.Join(dir, r.Name) }
	f.app.Press("export")
	f.waitText("dictionary-notice", "已导出 1 条用户词条到 ")
	saved, err := os.ReadFile(filepath.Join(dir, "水杉IME-拼音用户词库.txt"))
	if err != nil {
		t.Fatal(err)
	}
	// A byte order mark, and pinyin without its single characters.
	if string(saved) != "\ufeff你好\tni'hao\t10\n" {
		t.Errorf("export = %q", saved)
	}
	f.app.SaveFile = func(core.SaveRequest) string { return "" }
	f.app.Press("export")
	f.waitText("dictionary-notice", "已取消导出。")
}

func TestExportOnlyFormatsCannotExport(t *testing.T) {
	f := start(t, setup{})
	f.settle()
	f.app.Press("tab-manage")
	f.chooseOption("transfer-kind-select", "中文 · 拼音")
	f.chooseOption("transfer-format-select", "汉字自动注音（仅导入）")
	if f.app.Enabled("export") {
		t.Error("导出当前类型 is enabled for an import-only format")
	}
	// Leaving pinyin takes the pinyin-only format back to standard.
	f.chooseOption("transfer-kind-select", "英文")
	f.app.WaitUntil(5*time.Second, func() bool { return f.app.Enabled("export") })
}

func TestExportAllWritesEveryUserEntryByKind(t *testing.T) {
	f := start(t, setup{})
	f.dict.add(dictionary.Entry{Kind: "english", Key: "hello", Value: "Hello", Weight: 3, Source: "user"})
	f.dict.add(dictionary.Entry{Kind: "pinyin", Key: "ni'hao", Value: "你好", Weight: 7, Source: "user"})
	f.dict.add(dictionary.Entry{Kind: "pinyin", Key: "hao", Value: "好", Weight: 7, Source: "bundled"})
	f.settle()
	f.app.Press("tab-manage")
	dir := t.TempDir()
	f.app.SaveFile = func(r core.SaveRequest) string { return filepath.Join(dir, r.Name) }
	f.app.Press("export-all")
	f.waitText("dictionary-notice", "已导出全部 2 条用户词条到 ")
	saved, err := os.ReadFile(filepath.Join(dir, "水杉用户词库.txt"))
	if err != nil {
		t.Fatal(err)
	}
	want := "# 类别\t编码\t词条\t权重\n拼音\tni'hao\t你好\t7\n英文\thello\tHello\t3\n"
	if string(saved) != want {
		t.Errorf("export = %q, want %q", saved, want)
	}
}

func TestClearingTheLearnedDataAsksAndShowsItsOutcomeThere(t *testing.T) {
	f := start(t, setup{})
	f.settle()
	f.app.Press("tab-manage")
	f.app.Press("reset-learned-button")
	f.app.Find("text:清除学习数据")
	f.app.Press("confirm-yes")
	f.waitCalls("reset", 1)
	f.waitText("learned-notice", "已清除所有学习数据；输入方案和设置保持不变。")
	f.dict.refuse["reset"] = "dictionary_reset_rejected"
	f.app.Press("reset-learned-button")
	f.app.Press("confirm-yes")
	f.waitText("learned-error", "清除学习数据失败")
}

func TestPhonesCannotClearTheLearnedDataAndShowEveryGroupAtOnce(t *testing.T) {
	f := start(t, setup{platform: hostenv.PlatformAndroid, mobile: true})
	f.settle()
	if f.app.Exists("dictionary-tabs") {
		t.Error("phones show tabs")
	}
	f.app.Find("lookup")
	f.app.Find("transfer")
	if f.app.Exists("learned") {
		t.Error("a phone offers to clear the learned data")
	}
}

func TestTheUpdatesGroupFollowsTheHost(t *testing.T) {
	f := start(t, setup{})
	f.settle()
	f.app.Press("tab-manage")
	f.waitText("dictionary-version-status", "2026.11.1")
	f.waitText("updates-note", "词库已是最新版本")
	automatic := false
	for _, u := range f.dict.calls("updates") {
		if u["command"] == "automatic" {
			automatic = true
		}
	}
	if !automatic {
		t.Error("the settings did not ask for the automatic check")
	}
	f.app.Press("auto-update-switch")
	f.app.WaitUntil(5*time.Second, func() bool {
		for _, u := range f.dict.calls("updates") {
			if u["command"] == "configure" && u["enabled"] == false {
				return true
			}
		}
		return false
	})
}

func TestTheCloudDictionaryAndContributionOpenOutside(t *testing.T) {
	f := start(t, setup{can: []platform.Capability{platform.CanOpenPanel, platform.CanOpenURL}})
	f.settle()
	f.app.Press("contribute-button")
	f.app.Press("tab-manage")
	f.app.Press("cloud-open-button")
	f.app.WaitUntil(5*time.Second, func() bool { return len(f.shell.seen()) == 2 })
	got := strings.Join(f.shell.seen(), " ")
	if !strings.Contains(got, "url:https://msime.app/words/") || !strings.Contains(got, "panel:cloud-dictionary") {
		t.Errorf("opened %v", f.shell.seen())
	}
}

func TestWithoutCapabilitiesTheOutsideLinksAreHidden(t *testing.T) {
	f := start(t, setup{})
	f.settle()
	if f.app.Exists("contribution") {
		t.Error("a shell that cannot open web pages offers the contribution link")
	}
	f.app.Press("tab-manage")
	if f.app.Exists("cloud") {
		t.Error("a shell that cannot open panels offers the cloud dictionary")
	}
}

func TestWithoutHostOptionsThePageStaysInTheLegacySettings(t *testing.T) {
	f := start(t, setup{noHostOptions: true})
	f.app.Find("legacy-dictionary")
}
