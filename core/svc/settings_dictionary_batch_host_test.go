package svc

import (
	"encoding/json"
	"sort"
	"strconv"
	"strings"
	"testing"

	"msime/core/base/serde"
	"msime/core/base/sjson"
	importx "msime/core/dictionary/import"
)

// 这些是 crates/host-api/src/settings_dictionary/tests.rs 的 Go 版本：一个假的宿主按宿主的方式接收请求（64 KiB 上限、共享解析器、每个请求一行到一个回执、整批被拒时整个请求失败），把结果交给 send_dictionary_action。

// settingsDictionaryFakeHost 是分批逻辑能看到的宿主（FakeHost，settings_dictionary/tests.rs:7-105）。
type settingsDictionaryFakeHost struct {
	refuses  func(importx.Entry) bool
	actions  []map[string]any
	sizes    []int
	receipts map[string]bool
	store    map[[2]string]bool
}

func newSettingsDictionaryFakeHost() *settingsDictionaryFakeHost {
	return &settingsDictionaryFakeHost{receipts: map[string]bool{}, store: map[[2]string]bool{}}
}

func newSettingsDictionaryRefusingHost(refuses func(importx.Entry) bool) *settingsDictionaryFakeHost {
	host := newSettingsDictionaryFakeHost()
	host.refuses = refuses
	return host
}

func (host *settingsDictionaryFakeHost) send(request []byte) (json.RawMessage, string) {
	if len(request) > 65536 {
		return nil, settingsDictionaryTooLarge
	}
	document, err := serde.ParseValue(request)
	if err != nil {
		panic("the implementation sent a request the host could not parse: " + err.Error())
	}
	members, _ := document.(map[string]any)
	action, _ := members["action"].(map[string]any)
	host.actions = append(host.actions, action)
	host.sizes = append(host.sizes, len(request))
	if action["operation"] != "import" {
		return json.RawMessage(`{"entries":[]}`), ""
	}
	kind := importx.Kind(action["kind"].(string))
	format, _ := action["format"].(string)
	textValue, _ := action["text"].(string)
	if format == "hans" {
		rows := 0
		for _, line := range strings.Split(textValue, "\n") {
			if strings.TrimSpace(line) != "" {
				rows++
			}
		}
		if !settingsDictionaryHansTextAcceptable(textValue) || rows > importx.MaxEntries {
			return nil, settingsDictionaryInvalidImport
		}
		answer, err := sjson.Marshal(map[string]any{"applied": rows})
		if err != nil {
			panic(err)
		}
		return answer, ""
	}
	report, err := importx.Parse(kind, format, textValue, 1<<20)
	if err != nil {
		return nil, err.Error()
	}
	id := action["request_id"].(string)
	if len(id) > 120 {
		return nil, "invalid dictionary request"
	}
	applied := 0
	rejected := make([]int, 0)
	for index, entry := range report.Entries {
		if host.refuses != nil && host.refuses(entry) {
			rejected = append(rejected, entry.Line)
			continue
		}
		if !host.receipts[id+"-"+strconv.Itoa(index)] {
			host.receipts[id+"-"+strconv.Itoa(index)] = true
			host.store[[2]string{entry.Key, entry.Value}] = true
		}
		applied++
	}
	if applied == 0 && len(rejected) > 0 {
		return nil, settingsDictionaryImportRejected
	}
	failures := append([]importx.Failure{}, report.FirstFailures...)
	for _, line := range rejected {
		failures = append(failures, importx.Failure{Line: line, Issue: importx.IssueRejected})
	}
	sort.SliceStable(failures, func(i, j int) bool { return failures[i].Line < failures[j].Line })
	if len(failures) > importx.ReportedFailures {
		failures = failures[:importx.ReportedFailures]
	}
	answer, err := sjson.Marshal(map[string]any{
		"applied":        applied,
		"failed":         report.Failed + len(rejected),
		"truncated":      report.Truncated,
		"swapped":        report.Swapped,
		"first_failures": failures,
	})
	if err != nil {
		panic(err)
	}
	return answer, ""
}

// importText is FakeHost::import: one settings-page import through the whole batching path.
func (host *settingsDictionaryFakeHost) importText(kind, format, text, id string) (any, string) {
	return settingsDictionarySendAction(settingsDictionaryTestOptions(), map[string]any{
		"operation": "import", "kind": kind, "format": format, "text": text, "request_id": id,
	}, host.send)
}

// ids is FakeHost::ids: each request's request_id, in the order sent.
func (host *settingsDictionaryFakeHost) ids() []string {
	ids := make([]string, len(host.actions))
	for i, action := range host.actions {
		ids[i], _ = action["request_id"].(string)
	}
	return ids
}

// sent is the text of every request, joined, which for an import cut only at line ends is the file again.
func (host *settingsDictionaryFakeHost) sent() string {
	var builder strings.Builder
	for _, action := range host.actions {
		value, _ := action["text"].(string)
		builder.WriteString(value)
	}
	return builder.String()
}

// settingsDictionaryTestOptions is the options() the Rust tests use.
func settingsDictionaryTestOptions() map[string]any {
	return map[string]any{
		"api_version":  1,
		"resources":    "/data/resources",
		"user_data":    "/data/user",
		"cache":        "/data/cache",
		"dictionaries": "/data/dictionaries",
		"preferences":  map[string]any{},
	}
}

// settingsDictionaryTestFailures is failures(report): the line and issue of each first failure.
func settingsDictionaryTestFailures(t *testing.T, report any) [][2]any {
	t.Helper()
	report = settingsDictionaryTestDecode(t, report)
	members, _ := report.(map[string]any)
	list, _ := members["first_failures"].([]any)
	failures := make([][2]any, 0, len(list))
	for _, item := range list {
		failure, _ := item.(map[string]any)
		failures = append(failures, [2]any{settingsDictionaryTestNumber(failure["line"]), failure["issue"]})
	}
	return failures
}

// settingsDictionaryTestDecode turns a report or a JSON value back into the value tree the assertions read.
func settingsDictionaryTestDecode(t *testing.T, value any) any {
	t.Helper()
	raw, ok := value.(json.RawMessage)
	if !ok {
		encoded, err := sjson.Marshal(value)
		if err != nil {
			t.Fatalf("%v: %v", value, err)
		}
		raw = encoded
	}
	decoded, err := serde.ParseValue(raw)
	if err != nil {
		t.Fatalf("%s: %v", raw, err)
	}
	return decoded
}

// settingsDictionaryTestNumber is the JSON number in value as a uint64.
func settingsDictionaryTestNumber(value any) uint64 {
	switch number := value.(type) {
	case uint64:
		return number
	case int:
		return uint64(number)
	}
	return 0
}

// settingsDictionaryTestField is members[name] as the JSON number it holds.
func settingsDictionaryTestField(t *testing.T, report any, name string) uint64 {
	t.Helper()
	report = settingsDictionaryTestDecode(t, report)
	members, _ := report.(map[string]any)
	return settingsDictionaryTestNumber(members[name])
}

// settingsDictionaryTestBool is members[name] as the JSON boolean it holds.
func settingsDictionaryTestBool(t *testing.T, report any, name string) bool {
	t.Helper()
	report = settingsDictionaryTestDecode(t, report)
	members, _ := report.(map[string]any)
	value, _ := members[name].(bool)
	return value
}

// letters spells n with one letter per decimal digit, a for 0 through j for 9: a quick phrase code unique to its line.
func settingsDictionaryTestLetters(n int) string {
	digits := strconv.Itoa(n)
	var builder strings.Builder
	for _, digit := range digits {
		builder.WriteByte(byte('a' + (digit - '0')))
	}
	return builder.String()
}

// settingsDictionaryTestCode is the quick phrase code the fixtures give line n.
func settingsDictionaryTestCode(n int) string {
	return "q" + settingsDictionaryTestLetters(n)
}

// settingsDictionaryTestPhrases is phrases(count, special): one quick phrase per line, word first, with special put in place of the lines it names (1-based).
func settingsDictionaryTestPhrases(count int, special map[int]string) string {
	var builder strings.Builder
	for line := 1; line <= count; line++ {
		if text, ok := special[line]; ok {
			builder.WriteString(text + "\n")
			continue
		}
		builder.WriteString("短语" + strconv.Itoa(line) + "\t" + settingsDictionaryTestCode(line) + "\t100\n")
	}
	return builder.String()
}
