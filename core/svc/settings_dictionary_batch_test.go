package svc

import (
	"encoding/json"
	"strings"
	"testing"

	"msime/core/base/sjson"
	importx "msime/core/dictionary/import"
)

// 这些是 crates/host-api/src/settings_dictionary/tests.rs 的分批与错误码断言。假宿主在 settings_dictionary_batch_host_test.go 里。

func TestSettingsDictionaryRimeToneMarksSurviveBatches(t *testing.T) {
	for _, test := range []struct{ kind, expected string }{{"pinyin", "ni hao"}, {"quick_phrase", "nihao"}} {
		host := newSettingsDictionaryFakeHost()
		text := "---\nname: synthetic\n...\n"
		for index := 0; index < 2100; index++ {
			text += "合成词条" + itoa(index) + "\tnǐ hǎo\t123\n"
		}
		report, reason := host.importText(test.kind, "rime", text, "tone-import")
		if reason != "" {
			t.Fatalf("reason %q", reason)
		}
		if got := settingsDictionaryTestField(t, report, "applied"); got != 2100 {
			t.Fatalf("applied %d", got)
		}
		if got := settingsDictionaryTestField(t, report, "failed"); got != 0 {
			t.Fatalf("failed %d", got)
		}
		if settingsDictionaryTestBool(t, report, "truncated") {
			t.Fatal("truncated")
		}
		if len(host.store) != 2100 {
			t.Fatalf("store %d", len(host.store))
		}
		for key := range host.store {
			if key[0] != test.expected {
				t.Fatalf("key %q", key[0])
			}
		}
		if len(host.actions) < 3 {
			t.Fatalf("%d requests", len(host.actions))
		}
		for _, action := range host.actions {
			if action["format"] != "rime" {
				t.Fatalf("format %v", action["format"])
			}
		}
	}
}

func TestSettingsDictionaryGboardBatchesKeepTheDetectedFormat(t *testing.T) {
	host := newSettingsDictionaryFakeHost()
	var builder strings.Builder
	builder.WriteString("\ufeff# Gboard Dictionary version:1\n")
	for line := 1; line <= 2500; line++ {
		if line == 1800 {
			builder.WriteString("坏行\n")
			continue
		}
		builder.WriteString(settingsDictionaryTestCode(line) + "\t合成短语" + itoa(line) + "\t\n")
	}
	report, reason := host.importText("quick_phrase", "standard", builder.String(), "gboard-import")
	if reason != "" {
		t.Fatalf("reason %q", reason)
	}
	if got := settingsDictionaryTestField(t, report, "applied"); got != 2499 {
		t.Fatalf("applied %d", got)
	}
	if got := settingsDictionaryTestField(t, report, "failed"); got != 1 {
		t.Fatalf("failed %d", got)
	}
	if settingsDictionaryTestBool(t, report, "swapped") {
		t.Fatal("swapped")
	}
	if failures := settingsDictionaryTestFailures(t, report); len(failures) != 1 || failures[0][0] != uint64(1801) || failures[0][1] != "column_count" {
		t.Fatalf("failures %v", failures)
	}
	if len(host.store) != 2499 {
		t.Fatalf("store %d", len(host.store))
	}
	if len(host.actions) < 3 {
		t.Fatalf("%d requests", len(host.actions))
	}
	for _, action := range host.actions {
		if action["format"] != "gboard" {
			t.Fatalf("format %v", action["format"])
		}
	}
}

func TestSettingsDictionaryFiveThousandRowsKeepTheirFileLines(t *testing.T) {
	host := newSettingsDictionaryRefusingHost(func(entry importx.Entry) bool { return entry.Key == "refused" })
	text := settingsDictionaryTestPhrases(5003, map[int]string{
		1500: "no tab here",
		3000: "拒绝\trefused\t100",
		4200: "短语\tNOT-LOWER\t1",
	})
	if len(text) <= 65536 {
		t.Fatalf("the fixture is only %d bytes", len(text))
	}
	report, reason := host.importText("quick_phrase", "standard", text, "ui-import-7")
	if reason != "" {
		t.Fatalf("reason %q", reason)
	}
	if got := settingsDictionaryTestField(t, report, "applied"); got != 5000 {
		t.Fatalf("applied %d", got)
	}
	if got := settingsDictionaryTestField(t, report, "failed"); got != 3 {
		t.Fatalf("failed %d", got)
	}
	if settingsDictionaryTestBool(t, report, "truncated") || settingsDictionaryTestBool(t, report, "swapped") {
		t.Fatalf("report %v", report)
	}
	want := [][2]any{{uint64(1500), "column_count"}, {uint64(3000), "rejected"}, {uint64(4200), "key_alphabet"}}
	failures := settingsDictionaryTestFailures(t, report)
	if len(failures) != len(want) {
		t.Fatalf("failures %v", failures)
	}
	for i := range want {
		if failures[i][0] != want[i][0] || failures[i][1] != want[i][1] {
			t.Fatalf("failures %v", failures)
		}
	}
	if len(host.store) != 5000 {
		t.Fatalf("store %d", len(host.store))
	}
	batches := len(host.actions)
	if batches < 5 {
		t.Fatalf("%d requests", batches)
	}
	for _, size := range host.sizes {
		if size > settingsDictionaryBatchRequestBytes {
			t.Fatalf("a request is %d bytes", size)
		}
	}
	for index := 0; index < batches; index++ {
		if host.ids()[index] != "ui-import-7-"+itoa(index) {
			t.Fatalf("ids %v", host.ids())
		}
	}
	if host.sent() != text {
		t.Fatal("the requests are not the file cut at line ends")
	}
}

func TestSettingsDictionaryTwoMebibytesAddUpAcrossBatches(t *testing.T) {
	host := newSettingsDictionaryRefusingHost(func(entry importx.Entry) bool { return entry.Key == "refused" })
	const count = 100000
	text := settingsDictionaryTestPhrases(count, map[int]string{
		7:         "no tab here",
		54321:     "拒绝\trefused\t100",
		count - 1: "短语\tNOT-LOWER\t1",
	})
	if len(text) <= 2*1024*1024 || len(text) >= settingsDictionaryMaxImportTextBytes {
		t.Fatalf("the fixture is %d bytes", len(text))
	}
	report, reason := host.importText("quick_phrase", "standard", text, "ui-import-2m")
	if reason != "" {
		t.Fatalf("reason %q", reason)
	}
	if got := settingsDictionaryTestField(t, report, "applied"); got != count-3 {
		t.Fatalf("applied %d", got)
	}
	if got := settingsDictionaryTestField(t, report, "failed"); got != 3 {
		t.Fatalf("failed %d", got)
	}
	if settingsDictionaryTestBool(t, report, "truncated") {
		t.Fatal("truncated")
	}
	want := [][2]any{{uint64(7), "column_count"}, {uint64(54321), "rejected"}, {uint64(count - 1), "key_alphabet"}}
	failures := settingsDictionaryTestFailures(t, report)
	if len(failures) != len(want) {
		t.Fatalf("failures %v", failures)
	}
	for i := range want {
		if failures[i][0] != want[i][0] || failures[i][1] != want[i][1] {
			t.Fatalf("failures %v", failures)
		}
	}
	if len(host.store) != count-3 {
		t.Fatalf("store %d", len(host.store))
	}
	batches := len(host.actions)
	if batches < count/importx.MaxEntries {
		t.Fatalf("%d requests", batches)
	}
	for _, size := range host.sizes {
		if size > settingsDictionaryBatchRequestBytes {
			t.Fatalf("a request is %d bytes", size)
		}
	}
	for index := 0; index < batches; index++ {
		if host.ids()[index] != "ui-import-2m-"+itoa(index) {
			t.Fatalf("ids %v", host.ids())
		}
	}
	if host.sent() != text {
		t.Fatal("the requests are not the file cut at line ends")
	}
}

func TestSettingsDictionaryReplayingABatchWritesNothingAgain(t *testing.T) {
	host := newSettingsDictionaryFakeHost()
	text := settingsDictionaryTestPhrases(2500, nil)
	first, reason := host.importText("quick_phrase", "standard", text, "ui-import-8")
	if reason != "" || settingsDictionaryTestField(t, first, "applied") != 2500 {
		t.Fatalf("first %v %q", first, reason)
	}
	firstIDs := host.ids()
	deleted := [2]string{settingsDictionaryTestCode(7), "短语7"}
	if !host.store[deleted] {
		t.Fatal("the fixture was not stored")
	}
	delete(host.store, deleted)
	host.actions = nil
	replayed, reason := host.importText("quick_phrase", "standard", text, "ui-import-8")
	if reason != "" || settingsDictionaryTestField(t, replayed, "applied") != 2500 {
		t.Fatalf("replay %v %q", replayed, reason)
	}
	if strings.Join(host.ids(), "\n") != strings.Join(firstIDs, "\n") {
		t.Fatalf("ids %v, first %v", host.ids(), firstIDs)
	}
	if len(host.store) != 2499 || host.store[deleted] {
		t.Fatalf("store %d", len(host.store))
	}
	if _, reason := host.importText("quick_phrase", "standard", text, "ui-import-9"); reason != "" {
		t.Fatalf("reason %q", reason)
	}
	if !host.store[deleted] {
		t.Fatal("a new import did not write it again")
	}
}

func TestSettingsDictionaryAnOverflowingReportIsRejected(t *testing.T) {
	action := map[string]any{"operation": "import", "kind": "quick_phrase", "format": "standard", "text": settingsDictionaryTestPhrases(5000, nil), "request_id": "ui-overflow"}
	_, reason := settingsDictionarySendAction(settingsDictionaryTestOptions(), action, func([]byte) (json.RawMessage, string) {
		return json.RawMessage(`{"applied":18446744073709551615,"failed":0,"truncated":false,"swapped":false,"first_failures":[]}`), ""
	})
	if reason != settingsDictionaryInvalidReport {
		t.Fatalf("reason %q", reason)
	}
}

func TestSettingsDictionaryARimeHeaderLongerThanOneBatchIsNeverRows(t *testing.T) {
	host := newSettingsDictionaryFakeHost()
	text := "\ufeff# Rime dictionary\n---\nname: user\nversion: \"1\"\nimport_tables:\n"
	for index := 0; index < 4000; index++ {
		text += "  - extra_dictionary_" + itoa(index) + "\n"
	}
	text += "...\n"
	headerLines := strings.Count(text, "\n")
	for index := 1; index <= 1500; index++ {
		text += "短语" + itoa(index) + "\t" + settingsDictionaryTestCode(index) + "\t100\n"
	}
	text += "短语\tNOT-LOWER\n"
	if len(text) <= 2*settingsDictionaryBatchRequestBytes {
		t.Fatalf("the fixture is only %d bytes", len(text))
	}
	report, reason := host.importText("quick_phrase", "rime", text, "ui-rime")
	if reason != "" {
		t.Fatalf("reason %q", reason)
	}
	if got := settingsDictionaryTestField(t, report, "applied"); got != 1500 {
		t.Fatalf("applied %d", got)
	}
	if got := settingsDictionaryTestField(t, report, "failed"); got != 1 {
		t.Fatalf("failed %d", got)
	}
	failures := settingsDictionaryTestFailures(t, report)
	if len(failures) != 1 || failures[0][0] != uint64(headerLines+1501) || failures[0][1] != "key_alphabet" {
		t.Fatalf("failures %v", failures)
	}
	for _, action := range host.actions {
		value, _ := action["text"].(string)
		if strings.Contains(value, "extra_dictionary") {
			t.Fatal("the header reached the host as rows")
		}
	}
	if got := host.ids(); len(got) < 2 || got[0] != "ui-rime-0" || got[1] != "ui-rime-1" {
		t.Fatalf("ids %v", got)
	}
	naive, ok := settingsDictionarySplitImport(text, false, 60000)
	if !ok || len(naive) < 2 || !strings.HasPrefix(naive[1].text, "  - extra_dictionary_") {
		t.Fatal("the header was not cut across a batch boundary")
	}
}

func TestSettingsDictionaryAFileInTheOtherColumnOrderIsReadThroughout(t *testing.T) {
	host := newSettingsDictionaryFakeHost()
	var builder strings.Builder
	for index := 1; index <= 2500; index++ {
		builder.WriteString(settingsDictionaryTestCode(index) + "\t短语" + itoa(index) + "\t100\n")
	}
	report, reason := host.importText("quick_phrase", "standard", builder.String(), "ui-swap")
	if reason != "" {
		t.Fatalf("reason %q", reason)
	}
	if got := settingsDictionaryTestField(t, report, "applied"); got != 2500 {
		t.Fatalf("applied %d", got)
	}
	if !settingsDictionaryTestBool(t, report, "swapped") {
		t.Fatal("not swapped")
	}
	for _, action := range host.actions {
		if action["format"] != "windows" {
			t.Fatalf("format %v", action["format"])
		}
	}
	if !host.store[[2]string{settingsDictionaryTestCode(2500), "短语2500"}] {
		t.Fatal("the last row was not stored")
	}
}

func TestSettingsDictionaryABadBatchIsNotReadTheOtherWay(t *testing.T) {
	host := newSettingsDictionaryFakeHost()
	var builder strings.Builder
	for index := 1; index <= 3000; index++ {
		if index >= 1001 && index <= 2000 {
			builder.WriteString(settingsDictionaryTestCode(index) + "\t短语" + itoa(index) + "\t100\n")
			continue
		}
		builder.WriteString("短语" + itoa(index) + "\t" + settingsDictionaryTestCode(index) + "\t100\n")
	}
	report, reason := host.importText("quick_phrase", "standard", builder.String(), "ui-mixed")
	if reason != "" {
		t.Fatalf("reason %q", reason)
	}
	if got := settingsDictionaryTestField(t, report, "applied"); got != 2000 {
		t.Fatalf("applied %d", got)
	}
	if got := settingsDictionaryTestField(t, report, "failed"); got != 1000 {
		t.Fatalf("failed %d", got)
	}
	if settingsDictionaryTestBool(t, report, "swapped") {
		t.Fatal("swapped")
	}
	failures := settingsDictionaryTestFailures(t, report)
	if len(failures) == 0 || failures[0][0] != uint64(1001) || failures[0][1] != "key_alphabet" {
		t.Fatalf("failures %v", failures)
	}
	for _, action := range host.actions {
		if action["format"] != "standard" {
			t.Fatalf("format %v", action["format"])
		}
	}
	if host.store[[2]string{settingsDictionaryTestCode(1500), "短语1500"}] {
		t.Fatal("a row read the other way was stored")
	}
}

func TestSettingsDictionaryABatchTheEngineRefusesIsCountedRowByRow(t *testing.T) {
	host := newSettingsDictionaryRefusingHost(func(entry importx.Entry) bool { return strings.HasPrefix(entry.Key, "x") })
	var builder strings.Builder
	for index := 1; index <= 2500; index++ {
		key := "q"
		if index >= 1001 && index <= 2000 {
			key = "x"
		}
		builder.WriteString("短语" + itoa(index) + "\t" + key + settingsDictionaryTestLetters(index) + "\t100\n")
	}
	report, reason := host.importText("quick_phrase", "standard", builder.String(), "ui-refused")
	if reason != "" {
		t.Fatalf("reason %q", reason)
	}
	if got := settingsDictionaryTestField(t, report, "applied"); got != 1500 {
		t.Fatalf("applied %d", got)
	}
	if got := settingsDictionaryTestField(t, report, "failed"); got != 1000 {
		t.Fatalf("failed %d", got)
	}
	failures := settingsDictionaryTestFailures(t, report)
	if len(failures) != importx.ReportedFailures || failures[0][0] != uint64(1001) || failures[0][1] != "rejected" {
		t.Fatalf("failures %v", failures)
	}
	// Refused everywhere is a failed import, as one request would have said.
	refusing := newSettingsDictionaryRefusingHost(func(importx.Entry) bool { return true })
	if reason := func() string {
		_, reason := refusing.importText("quick_phrase", "standard", builder.String(), "ui-refused")
		return reason
	}(); reason != settingsDictionaryImportRejected {
		t.Fatalf("reason %q", reason)
	}
}

func TestSettingsDictionaryAFileTheHostRefusesWholeIsRefusedBeforeWriting(t *testing.T) {
	host := newSettingsDictionaryFakeHost()
	control := settingsDictionaryTestPhrases(3000, map[int]string{2800: "短语\tq\a"})
	if _, reason := host.importText("quick_phrase", "standard", control, "ui-bad"); reason != importx.ErrControlCharacters.Error() {
		t.Fatalf("control reason %q", reason)
	}
	var nothing strings.Builder
	for index := 1; index <= 3000; index++ {
		nothing.WriteString("no columns " + itoa(index) + "\n")
	}
	if _, reason := host.importText("quick_phrase", "standard", nothing.String(), "ui-bad"); reason != importx.ErrNoUsableRows.Error() {
		t.Fatalf("no rows reason %q", reason)
	}
	var hans strings.Builder
	for index := 1; index <= 3000; index++ {
		if index == 2900 {
			hans.WriteString("latin\n")
			continue
		}
		hans.WriteString("你好\n")
	}
	if _, reason := host.importText("pinyin", "hans", hans.String(), "ui-bad"); reason != settingsDictionaryInvalidImport {
		t.Fatalf("hans reason %q", reason)
	}
	if len(host.actions) != 0 || len(host.store) != 0 {
		t.Fatalf("sent %d, stored %d", len(host.actions), len(host.store))
	}
}

func TestSettingsDictionaryAHansFileIsSentInBatchesTheHostReads(t *testing.T) {
	host := newSettingsDictionaryFakeHost()
	report, reason := host.importText("pinyin", "hans", strings.Repeat("你好\n\n", 2500), "ui-hans")
	if reason != "" {
		t.Fatalf("reason %q", reason)
	}
	if got := settingsDictionaryTestField(t, report, "applied"); got != 2500 {
		t.Fatalf("applied %d", got)
	}
	want := []string{"ui-hans-0", "ui-hans-1", "ui-hans-2"}
	if strings.Join(host.ids(), "\n") != strings.Join(want, "\n") {
		t.Fatalf("ids %v", host.ids())
	}
}

func TestSettingsDictionaryASmallImportAndEveryOtherActionGoAsTheyAre(t *testing.T) {
	host := newSettingsDictionaryFakeHost()
	action := map[string]any{"operation": "import", "kind": "quick_phrase", "format": "standard", "text": "短语\tq\t1\n", "request_id": "ui-small"}
	whole, err := sjson.Marshal(map[string]any{"options": settingsDictionaryTestOptions(), "action": action})
	if err != nil {
		t.Fatal(err)
	}
	var sent [][]byte
	if _, reason := settingsDictionarySendAction(settingsDictionaryTestOptions(), action, func(request []byte) (json.RawMessage, string) {
		sent = append(sent, append([]byte(nil), request...))
		return host.send(request)
	}); reason != "" {
		t.Fatalf("reason %q", reason)
	}
	if len(sent) != 1 || string(sent[0]) != string(whole) || strings.Join(host.ids(), "\n") != "ui-small" {
		t.Fatalf("sent %d %s, ids %v", len(sent), sent, host.ids())
	}
	list := map[string]any{"operation": "list", "kind": "pinyin", "offset": 0, "limit": 10}
	listWhole, err := sjson.Marshal(map[string]any{"options": settingsDictionaryTestOptions(), "action": list})
	if err != nil {
		t.Fatal(err)
	}
	var listSent [][]byte
	if _, reason := settingsDictionarySendAction(settingsDictionaryTestOptions(), list, func(request []byte) (json.RawMessage, string) {
		listSent = append(listSent, append([]byte(nil), request...))
		return json.RawMessage("null"), ""
	}); reason != "" {
		t.Fatalf("reason %q", reason)
	}
	if len(listSent) != 1 || string(listSent[0]) != string(listWhole) {
		t.Fatalf("sent %s", listSent)
	}
}

func TestSettingsDictionaryAFileTooLargeToSendIsTooLarge(t *testing.T) {
	host := newSettingsDictionaryFakeHost()
	longLine := settingsDictionaryTestPhrases(100, map[int]string{50: "短语\tq\t" + strings.Repeat("1", 70000)})
	if _, reason := host.importText("quick_phrase", "standard", longLine, "ui-big"); reason != settingsDictionaryTooLarge {
		t.Fatalf("reason %q", reason)
	}
	if len(host.actions) != 0 {
		t.Fatalf("sent %d", len(host.actions))
	}
	if settingsDictionaryErrorCode(settingsDictionaryTooLarge) != "dictionary_too_large" {
		t.Fatal("the page code changed")
	}
	// The shared parser's own size refusal only reaches Android's unbatched path.
	if settingsDictionaryErrorCode(importx.ErrTooLarge.Error()) == "dictionary_too_large" {
		t.Fatal("the parser's own size refusal became the page's 32 MB code")
	}
}

func TestSettingsDictionarySplitImportCutsAtLineEndsWithinBothBounds(t *testing.T) {
	text := strings.Repeat("a\"\\\t\n", 30000) + strings.Repeat("\n#\n", 3000)
	batches, ok := settingsDictionarySplitImport(text, false, 60000)
	if !ok || len(batches) == 0 {
		t.Fatal("not split")
	}
	var joined strings.Builder
	lines := 0
	rows := 0
	for _, batch := range batches {
		joined.WriteString(batch.text)
		if batch.linesBefore != lines {
			t.Fatalf("batch starts at %d, expected %d", batch.linesBefore, lines)
		}
		if batch.rows > importx.MaxEntries {
			t.Fatalf("a batch has %d rows", batch.rows)
		}
		if settingsDictionaryJSONEscapedLen(batch.text) > 60000 {
			t.Fatalf("a batch is %d escaped bytes", settingsDictionaryJSONEscapedLen(batch.text))
		}
		if !strings.HasSuffix(batch.text, "\n") {
			t.Fatal("a batch does not end at a line end")
		}
		lines += strings.Count(batch.text, "\n")
		rows += batch.rows
	}
	if joined.String() != text {
		t.Fatal("the batches are not the text")
	}
	if rows != 30000 {
		t.Fatalf("rows %d", rows)
	}
	encoded, err := json.Marshal("\"\\\u0001\bé你")
	if err != nil {
		t.Fatal(err)
	}
	if got := settingsDictionaryJSONEscapedLen("\"\\\u0001\bé你"); got != len(encoded)-2 {
		t.Fatalf("escaped length %d, encoding/json says %d", got, len(encoded)-2)
	}
}

func TestSettingsDictionaryAZeroBudgetIsRejectedBeforeReservingBatches(t *testing.T) {
	if _, ok := settingsDictionarySplitImport("", false, 0); ok {
		t.Fatal("a zero budget produced batches")
	}
}

func TestSettingsDictionaryTheLongestRequestID(t *testing.T) {
	host := newSettingsDictionaryFakeHost()
	text := settingsDictionaryTestPhrases(4000, nil)
	id := strings.Repeat("i", 118)
	report, reason := host.importText("quick_phrase", "standard", text, id)
	if reason != "" || settingsDictionaryTestField(t, report, "applied") != 4000 {
		t.Fatalf("%v %q", report, reason)
	}
	for _, size := range host.sizes {
		if size > settingsDictionaryBatchRequestBytes {
			t.Fatalf("a request is %d bytes", size)
		}
	}
	for _, got := range host.ids() {
		if !strings.HasPrefix(got, id) || len(got) > settingsDictionaryMaxRequestID {
			t.Fatalf("id %q", got)
		}
	}
	host.actions = nil
	id = strings.Repeat("i", 119)
	if _, reason := host.importText("quick_phrase", "standard", text, id); reason != settingsDictionaryInvalidRequestID {
		t.Fatalf("reason %q", reason)
	}
	if len(host.actions) != 0 {
		t.Fatalf("sent %d", len(host.actions))
	}
}

func TestSettingsDictionaryErrorCodesKeepTheHostsReason(t *testing.T) {
	for reason, want := range map[string]string{
		"dictionary maintenance busy":                                                  "dictionary_busy",
		"invalid dictionary buffer":                                                    "dictionary_too_large",
		"dictionary import rejected":                                                   "dictionary_import_rejected",
		"dictionary read rejected":                                                     "dictionary_read_rejected",
		"dictionary pinyin unavailable":                                                "dictionary_pinyin_unavailable",
		"dictionary access unavailable":                                                "dictionary_unavailable",
		"learned-data reset rejected":                                                  "dictionary_reset_rejected",
		"bundled dictionary entry is read-only":                                        "dictionary_bundled_readonly",
		"invalid dictionary entry":                                                     "dictionary_invalid_entry",
		"invalid dictionary entry: code is empty or too long":                          "dictionary_invalid_entry",
		"invalid dictionary entry: Wubi codes contain one to four letters":             "dictionary_invalid_entry",
		"invalid dictionary entry: word is empty or too long":                          "dictionary_invalid_word",
		"invalid dictionary entry: Weight must be between 1 and 100000000":             "dictionary_invalid_word",
		"invalid dictionary entry: The word contains an unsupported control character": "dictionary_invalid_word",
		"invalid dictionary entryway":                                                  "storage",
		"dictionary edit rejected":                                                     "storage",
	} {
		if got := settingsDictionaryErrorCode(reason); got != want {
			t.Fatalf("%q -> %q, want %q", reason, got, want)
		}
	}
}

func TestSettingsDictionaryOnlyWritesQuiesce(t *testing.T) {
	for operation, want := range map[string]bool{
		"edit": true, "import": true, "reset": true,
		"list": false, "export": false, "wubi_codes": false,
	} {
		if got := settingsDictionaryActionRequiresQuiesce(map[string]any{"operation": operation}); got != want {
			t.Fatalf("%s -> %v", operation, got)
		}
	}
}
