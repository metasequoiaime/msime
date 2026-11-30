package dictionary

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"msime/settings-nsgo/internal/pages/dictionary/locales"
	"msime/settings-nsgo/internal/rust"
)

var zh = locales.In("zh-Hans")

func TestPageStatusTellsAnEmptyFirstPageFromTheEnd(t *testing.T) {
	for _, c := range []struct {
		offset, count int
		more          bool
		want          string
	}{
		{0, 0, false, "未找到匹配词条"},
		{100, 0, false, "没有更多结果"},
		{0, 100, true, "第 1–100 条，后面还有结果"},
		{100, 7, false, "第 101–107 条"},
	} {
		if got := pageStatus(zh, c.offset, c.count, c.more); got != c.want {
			t.Errorf("pageStatus(%d, %d, %v) = %q, want %q", c.offset, c.count, c.more, got, c.want)
		}
	}
}

func TestTheFileNameDecidesRimeAndCellDictionaries(t *testing.T) {
	for name, want := range map[string]Format{"luna.dict.yaml": FormatRime, "USER.YML": FormatRime, "城市.scel": FormatScel, "words.txt": FormatWindows} {
		if got := fileFormat(name, FormatWindows); got != want {
			t.Errorf("fileFormat(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestPinyinAloneOffersTheImportOnlyFormats(t *testing.T) {
	if got := formats(KindPinyin, true); len(got) != 5 || got[3] != FormatHans || got[4] != FormatScel {
		t.Errorf("pinyin formats = %v", got)
	}
	if got := formats(KindPinyin, false); len(got) != 4 {
		t.Errorf("pinyin without scel = %v", got)
	}
	if got := formats(KindEnglish, true); len(got) != 3 {
		t.Errorf("english formats = %v", got)
	}
	if formatForKind(KindWubi, FormatScel) != FormatStandard || formatForKind(KindPinyin, FormatHans) != FormatHans || formatForKind(KindWubi, FormatRime) != FormatRime {
		t.Error("formatForKind keeps an import-only format outside pinyin")
	}
}

func TestEntriesMatchTheirCodeOrTheirWord(t *testing.T) {
	pinyin := Entry{Kind: "pinyin", Key: "ni'hao", Value: "你好"}
	if !entryMatches(pinyin, "NIHAO") || !entryMatches(pinyin, "ni") || entryMatches(pinyin, "hao") {
		t.Error("pinyin codes should match by prefix without separators, ASCII case folded")
	}
	if !entryMatches(pinyin, "你") || entryMatches(pinyin, "他") {
		t.Error("a query with Chinese matches the word")
	}
	quick := Entry{Kind: "quick_phrase", Key: " dz ", Value: "地址"}
	if !entryMatches(quick, "dz") || !entryMatches(quick, "") {
		t.Error("quick phrase codes match trimmed")
	}
}

func TestErrorsAreWordedByCodeAndKind(t *testing.T) {
	fail := func(code string) error { return &rust.Error{Code: code} }
	if got := errorMessage(zh, fail("dictionary_invalid_entry"), "x", KindWubi98); got != "五笔编码须为 1 到 4 个字母。" {
		t.Errorf("wubi invalid entry = %q", got)
	}
	if got := errorMessage(zh, fail("something_new"), "回退", KindPinyin); got != "回退" {
		t.Errorf("unknown code = %q", got)
	}
	if got := importFailure(zh, "拼音", fail("dictionary_too_large")); !strings.HasPrefix(got, "拼音导入失败：词库文件过大") {
		t.Errorf("import failure = %q", got)
	}
	if got := importFailure(zh, "拼音", &pageError{"文件坏了。"}); got != "拼音导入失败：文件坏了。" {
		t.Errorf("page failure = %q", got)
	}
}

func TestTheImportReportSaysWhatWasSkipped(t *testing.T) {
	r := ImportResult{Applied: 3, Failed: 2, Truncated: true, Swapped: true,
		FirstFailures: []ImportFailure{{Line: 4, Issue: "rejected"}, {Line: 9, Issue: "empty"}}}
	got := describeImport(zh, "拼音", r, scelSource(zh, "城市", 5))
	want := "已读取搜狗细胞词库「城市」的 5 个词条。拼音导入完成，共 3 条。跳过 2 行，首先出现在第 4、9 行。其中部分行的编码与词不匹配，例如简拼、或音节数与汉字数不一致。文件过长，仅导入了前一部分。该文件的两列与所选格式相反，已按文件本身的顺序读取。"
	if got != want {
		t.Errorf("report =\n%q\nwant\n%q", got, want)
	}
	if got := describeImport(zh, "英文", ImportResult{Applied: 1}, ""); got != "英文导入完成，共 1 条。" {
		t.Errorf("plain report = %q", got)
	}
}

func TestExportsKeepTheirRowsAndOrder(t *testing.T) {
	body, rows, err := exportPayload(KindPinyin, FormatWindows, "ni'hao\t你好\t1\nhao\t好\t2\n\n")
	if err != nil || rows != 1 || body != "\ufeffni'hao\t你好\t1\n" {
		t.Errorf("pinyin windows export = %q, %d, %v", body, rows, err)
	}
	if _, rows, _ := exportPayload(KindEnglish, FormatStandard, "\n \n"); rows != 0 {
		t.Errorf("blank export has %d rows", rows)
	}
	entries := []Entry{{Kind: "english", Key: "hi", Value: "Hi", Weight: 1}, {Kind: "quick_phrase", Key: "dz", Value: "地址", Weight: 2}, {Kind: "pinyin", Key: "a", Value: "啊", Weight: 3}}
	body, rows, err = personalExportPayload(zh, entries)
	want := personalExportHeader + "拼音\ta\t啊\t3\n快捷短语\tdz\t地址\t2\n英文\thi\tHi\t1\n"
	if err != nil || rows != 3 || body != want {
		t.Errorf("export all = %q, want %q", body, want)
	}
}

func TestACellDictionaryIsKnownByItsHeader(t *testing.T) {
	if !isScel([]byte{0x40, 0x15, 0, 0, 1}) || isScel([]byte("ni\thao")) || isScel([]byte{0x40}) {
		t.Error("isScel")
	}
}

func TestTheWebDavFieldsFollowTheRustRules(t *testing.T) {
	for raw, want := range map[string]string{
		"":                                     "请填写服务器地址。",
		"https://dav.jianguoyun.com/dav/":      "",
		"http://localhost:8080/dav":            "",
		"http://dav.example.com/":              "WebDAV 服务器必须使用 HTTPS；HTTP 只支持本机回环地址（127.0.0.1、localhost）。",
		"https://u:p@dav.example.com/":         "服务器地址不能包含用户名或密码，账号和应用密码请填在下面。",
		"https://dav.example.com/?a":           "服务器地址不能带查询串或片段。",
		"https://dav.example.com/#":            "服务器地址不能带查询串或片段。",
		"dav.example.com":                      "请填写以 https:// 开头的完整服务器地址。",
		"https:///dav":                         "请填写以 https:// 开头的完整服务器地址。",
		"ftp://dav.example.com/":               "请填写以 https:// 开头的完整服务器地址。",
		"https://dav.example.com/\x01":         "服务器地址不能包含控制字符。",
		"https://" + strings.Repeat("a", 2050): "服务器地址过长。",
	} {
		if got := urlIssue(zh, raw); got != want {
			t.Errorf("urlIssue(%q) = %q, want %q", raw, got, want)
		}
	}
	if usernameIssue(zh, "me@example.com") != "" || usernameIssue(zh, "a:b") == "" || usernameIssue(zh, "") == "" || usernameIssue(zh, strings.Repeat("a", 257)) == "" {
		t.Error("usernameIssue")
	}
	if passwordIssue(zh, " spaced ") != "" || passwordIssue(zh, "a\u0085") == "" || passwordIssue(zh, "") == "" {
		t.Error("passwordIssue")
	}
}

func TestTheSyncSchedulesWithinItsBounds(t *testing.T) {
	if syncDelay(0) != time.Second || syncDelay(90_000) != 90*time.Second || syncDelay(1<<40) != 30*time.Minute {
		t.Error("syncDelay")
	}
}

func TestTheBudgetWaitSaysTheLocalTime(t *testing.T) {
	now := time.Date(2026, 11, 15, 9, 0, 0, 0, time.Local)
	if got := budgetWaitMessage(zh, now.Add(90*time.Minute).UnixMilli(), now); got != "额度用完，将于 10:30 继续自动同步；可点「立即同步」。" {
		t.Errorf("same day = %q", got)
	}
	if got := budgetWaitMessage(zh, now.Add(24*time.Hour).UnixMilli(), now); got != "额度用完，将于 11月16日 09:00 继续自动同步；可点「立即同步」。" {
		t.Errorf("next day = %q", got)
	}
	if budgetWaitMessage(zh, now.Add(-time.Minute).UnixMilli(), now) != "" || budgetWaitMessage(zh, 0, now) != "" {
		t.Error("a wait in the past still shows")
	}
}

func TestDevicesAreListedOnceEach(t *testing.T) {
	approved, waiting := deviceGroups([]syncDevice{
		{DeviceID: "a", Name: "旧名", Approved: false},
		{DeviceID: "b", Name: "平板"},
		{DeviceID: "a", Name: "新名", Approved: true},
		{DeviceID: "c", Current: true},
	})
	if len(approved) != 2 || approved[0].DeviceID != "a" || approved[0].Name != "新名" || approved[1].DeviceID != "c" {
		t.Errorf("approved = %+v", approved)
	}
	if len(waiting) != 1 || waiting[0].DeviceID != "b" {
		t.Errorf("waiting = %+v", waiting)
	}
}

func TestARunWithoutAReportCarriesItsError(t *testing.T) {
	status := `{"approved":true,"joined":false,"held_deletions":2,"last_success_ms":null,"device_id":null}`
	r, ok := parseSyncRun(json.RawMessage(`{"network":true,"next_check_ms":5000,"status":` + status + `,"error":"dictionary_sync_rollback"}`))
	if !ok || r.errCode != "dictionary_sync_rollback" || r.nextCheckMs != 5000 || r.status.HeldDeletions != 2 || r.status.DeviceID != "" {
		t.Errorf("run = %+v, %v", r, ok)
	}
	r, ok = parseSyncRun(json.RawMessage(`{"next_check_ms":1,"status":` + status + `,"report":{"applied":3}}`))
	if !ok || r.errCode != "" || r.applied != 3 {
		t.Errorf("run = %+v", r)
	}
	if _, ok := parseSyncRun(json.RawMessage(`{"status":{"joined":true}}`)); ok {
		t.Error("a status without approved was accepted")
	}
	if got := syncErrorMessage(zh, "dictionary_sync_unsupported", true); !strings.HasPrefix(got, "这个网盘不支持") {
		t.Errorf("probe unsupported = %q", got)
	}
	if got := syncErrorMessage(zh, "dictionary_sync_unsupported", false); !strings.HasPrefix(got, "网盘上的词库是更新版本") {
		t.Errorf("sync unsupported = %q", got)
	}
}

func TestRequestIDsKeepTheirPrefix(t *testing.T) {
	a, b := newRequestID("ui-edit"), newRequestID("ui-edit")
	if !strings.HasPrefix(a, "ui-edit-") || len(a) != len("ui-edit-")+36 || a == b {
		t.Errorf("ids %q %q", a, b)
	}
}
