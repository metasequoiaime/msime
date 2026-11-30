package plugins

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

func TestCommandTimeMatchesLockedRustFormats(t *testing.T) {
	data, err := os.ReadFile("testdata/command-time-rust.json")
	if err != nil {
		t.Fatal(err)
	}
	var rows []struct {
		Format    string  `json:"format"`
		September *string `json:"september"`
		December  *string `json:"december"`
	}
	if err := json.Unmarshal(data, &rows); err != nil || len(rows) != 396 {
		t.Fatalf("invalid Rust fixture: %v", err)
	}
	for _, row := range rows {
		t.Run(row.Format, func(t *testing.T) {
			for i, expected := range []*string{row.September, row.December} {
				month := time.September
				if i == 1 {
					month = time.December
				}
				actual, ok := formatCommandDateTime(row.Format, time.Date(2026, month, 30, 23, 59, 59, 0, time.UTC))
				if (expected != nil) != ok || expected != nil && actual != *expected {
					t.Fatalf("month=%d format=%q: Go=%q/%v Rust=%v", month, row.Format, actual, ok, expected)
				}
			}
		})
	}
}

func commandManifest(t *testing.T, template string) string {
	t.Helper()
	quoted, err := json.Marshal(template)
	if err != nil {
		t.Fatal(err)
	}
	return manifest("command_table", fmt.Sprintf("commands=[{trigger=\"date\",title=\"合成\",template=%s}]", quoted))
}

func TestCommandTemplateValidationAndExpansionBounds(t *testing.T) {
	monthBoundary := strings.Repeat("{date:%c}", 4) + "{date:" + strings.Repeat("%-m", 52) + "}"
	for _, tc := range []struct{ template, detail string }{
		{"{date} {time} {weekday}", ""},
		{"{date:} {time:}", ""},
		{strings.Repeat("😀", 99) + "x", ""},
		{strings.Repeat("x", 175) + "{date:%c}", ""},
		{strings.Repeat("x", 176) + "{date:%c}", "指令 date 的模板展开后太长"},
		{monthBoundary, "指令 date 的模板展开后太长"},
		{"{date:%n}", "指令 date 的模板含有换行、制表符等控制字符"},
		{"{time:%t}", "指令 date 的模板含有换行、制表符等控制字符"},
		{"{date:%n%Q}", "指令 date 的模板有不认识的占位符"},
		{"{date:%s}", "指令 date 的模板有不认识的占位符"},
		{"{time:%z}", "指令 date 的模板有不认识的占位符"},
		{"{date:%Z}", "指令 date 的模板有不认识的占位符"},
		{"{date:%_A %0% %-w}", ""},
		{"{{date}}", "指令 date 的模板有不认识的占位符"},
		{"text}", "指令 date 的模板有不认识的占位符"},
		{"{weekday:x}", "指令 date 的模板有不认识的占位符"},
		{"{clipboard}", "指令 date 的模板有不认识的占位符"},
		{"line\nline", "指令 date 的模板含有换行、制表符等控制字符"},
		{strings.Repeat("😀", 100), "指令 date 的模板为空或太长"},
	} {
		t.Run(tc.template, func(t *testing.T) {
			pack, err := ReadSource(packageFolder(t, map[string][]byte{"plugin.toml": []byte(commandManifest(t, tc.template))}))
			if tc.detail != "" {
				assertFailure(t, err, "plugin_invalid", tc.detail)
				return
			}
			if err != nil || pack.Summary["commands"].([]CommandRow)[0].Template != tc.template {
				t.Fatalf("valid command changed: %#v %v", pack, err)
			}
		})
	}
	if expanded, ok := longestCommandExpansion("{date:%B}{date:%-m}"); !ok || expanded != "September9" {
		t.Fatalf("wrong tie selection: %q %v", expanded, ok)
	}
	if expanded, ok := longestCommandExpansion("{date:" + strings.Repeat("%-m", 10) + "}"); !ok || expanded != strings.Repeat("12", 10) {
		t.Fatalf("missing December width: %q %v", expanded, ok)
	}
}

func TestCommandTableCountsRowsAndKeepsDiagnosticOrder(t *testing.T) {
	for _, tc := range []struct{ content, detail string }{
		{"commands=[]", "指令表的指令条数不在允许范围内"},
		{"commands=1", "指令表缺少 commands"},
		{"commands=[{trigger=\"A\",title=\"合成\",template=\"x\"}]", "指令 A 必须是 1 到 32 个小写字母"},
		{"commands=[{trigger=\"A\",template=\"x\"}]", "每条指令都需要 title"},
		{"commands=[{trigger=\"a\",title=\"\",template=\"x\"},7]", "指令 a 的标题为空或太长"},
		{"commands=[{trigger=\"a\",title=\"合成\",template=\"x\"},{trigger=\"a\",title=\"合成\",template=\"{date:%Q}\"}]", "指令 a 的模板有不认识的占位符"},
		{"commands=[{trigger=\"a\",title=\"合成\",template=\"x\"},{trigger=\"a\",title=\"合成\",template=\"y\"}]", "指令 a 重复了"},
	} {
		_, err := ReadSource(packageFolder(t, map[string][]byte{"plugin.toml": []byte(manifest("command_table", tc.content))}))
		assertFailure(t, err, "plugin_invalid", tc.detail)
	}
	for _, count := range []int{256, 257} {
		var content strings.Builder
		for i := 0; i < count; i++ {
			fmt.Fprintf(&content, "[[commands]]\ntrigger=\"cmd%c%c\"\ntitle=\"合成\"\ntemplate=\"x\"\n", 'a'+i/26, 'a'+i%26)
		}
		pack, err := ReadSource(packageFolder(t, map[string][]byte{"plugin.toml": []byte(manifest("command_table", content.String()))}))
		if count == 257 {
			assertFailure(t, err, "plugin_invalid", "指令表的指令条数不在允许范围内")
			continue
		}
		if err != nil || len(pack.Summary["commands"].([]CommandRow)) != 256 {
			t.Fatalf("256 commands: %v", err)
		}
	}
}
