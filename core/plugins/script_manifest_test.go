package plugins

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"msime/core/base/sjson"
)

func scriptManifest(body string) string {
	return "schema_version=2\nkind='script'\nid='synthetic'\nname='合成'\nversion='1'\nlicense='MIT'\n" + body + "\n[script]\nabi=1\nmodule='main.wasm'\nhooks=['commit']\n"
}

func scriptDeclaration(t *testing.T, manifest string, sizes map[string]int64) (*Package, error) {
	t.Helper()
	if !Script.Supported() {
		t.Skip("此平台没有脚本插件")
	}
	if sizes == nil {
		sizes = map[string]int64{"main.wasm": 1}
	}
	sizes[ManifestName] = int64(len(manifest))
	return checkManifest([]byte(manifest), sizes, func(string) ([]byte, error) {
		t.Fatal("脚本声明校验不应读取音频或模块内容")
		return nil, nil
	})
}

func TestScriptDeclarationDefaultsOrderingAndModuleBoundary(t *testing.T) {
	body := scriptManifest("permissions=['filter_candidates','read_candidates','read_commit']")
	body = strings.Replace(body, "['commit']", "['candidates','focus_in','commit']", 1)
	pack, err := scriptDeclaration(t, body, nil)
	if err != nil {
		t.Fatal(err)
	}
	if pack.Summary["memory_pages"] != uint32(16) || pack.Summary["content_hash"] != "" || CanReadKind(Script) {
		t.Fatalf("incorrect defaults or premature ownership: %#v", pack.Summary)
	}
	if !reflect.DeepEqual(pack.Summary["permissions"], []string{"read_commit", "read_candidates", "filter_candidates"}) || !reflect.DeepEqual(pack.Summary["hooks"], []string{"focus_in", "commit", "candidates"}) {
		t.Fatalf("enum order lost: %#v", pack.Summary)
	}
	for _, key := range []string{"settings", "commands", "data", "data_bytes"} {
		if _, exists := pack.Summary[key]; exists {
			t.Fatalf("empty optional field %s was emitted", key)
		}
	}
	if !errors.Is(readPackageData(pack), ErrNeedsNative) {
		t.Fatal("module validation boundary lost")
	}
}

func TestScriptDeclarationRejectsCapabilityAndCommandConflicts(t *testing.T) {
	for _, tc := range []struct{ permissions, extra, detail string }{
		{"['rewrite_commit']", "", "申请 rewrite_commit 必须同时申请 read_commit"},
		{"['read_commit','read_composition','rewrite_commit']", "", "rewrite_commit 不能和 read_composition 同时申请"},
		{"['read_commit','rewrite_commit','persist_data']", "", "persist_data 不能和 rewrite_commit 同时申请"},
		{"['provide_commands']", "", "申请了 provide_commands 就必须在 script.commands 里声明指令"},
		{"[]", "commands=[{trigger='zz',title='合成'}]", "声明了 script.commands 就必须申请 provide_commands"},
		{"['provide_commands']", "commands=[{trigger='zz',title='合成'}]", "声明了 script.commands 就必须声明 command 钩子"},
	} {
		_, err := scriptDeclaration(t, scriptManifest("permissions="+tc.permissions)+tc.extra, nil)
		assertFailure(t, err, "plugin_invalid", tc.detail)
	}
	base := strings.Replace(scriptManifest("permissions=['provide_commands']"), "['commit']", "['command']", 1)
	for _, tc := range []struct{ commands, detail string }{
		{"[{trigger='datex',title='合成'}]", "指令触发词 datex 和内置指令 /date 相同或互为前缀"},
		{"[{trigger='zz',title='合成'},{trigger='zzq',title='另一项'}]", "指令触发词 zzq 和 zz 互为前缀"},
		{"[{trigger='zz',title='日期'}]", "指令 zz 的标题不能和内置指令的标题「日期」相同"},
	} {
		_, err := scriptDeclaration(t, base+"commands="+tc.commands, nil)
		assertFailure(t, err, "plugin_invalid", tc.detail)
	}
	pack, err := scriptDeclaration(t, base+"commands=[{trigger='zz',title='合成'},{trigger='xx',title='扩展',arguments='extended'}]", nil)
	if err != nil {
		t.Fatal(err)
	}
	commands := pack.Summary["commands"].([]map[string]any)
	if _, exists := commands[0]["arguments"]; exists || commands[1]["arguments"] != "extended" {
		t.Fatalf("argument defaults: %#v", commands)
	}
}

func TestScriptDeclarationDataBudgetsBeforeModuleValidation(t *testing.T) {
	for _, tc := range []struct {
		extra, detail string
		sizes         map[string]int64
	}{
		{"", "main.wasm 为空或太大", map[string]int64{"main.wasm": 0}},
		{"", "main.wasm 为空或太大", map[string]int64{"main.wasm": MaxScriptModuleBytes + 1}},
		{"data=['a.bin']", "缺少数据文件 a.bin", map[string]int64{"main.wasm": 1}},
		{"data=['a.bin']", "a.bin 为空或太大", map[string]int64{"main.wasm": 1, "a.bin": MaxScriptDataBytes + 1}},
		{"data=['a.bin','b.bin','c.bin']", "script.data 的文件加起来太大", map[string]int64{"main.wasm": 1, "a.bin": MaxScriptDataBytes, "b.bin": MaxScriptDataBytes, "c.bin": 1}},
	} {
		_, err := scriptDeclaration(t, scriptManifest("")+tc.extra, tc.sizes)
		assertFailure(t, err, "plugin_invalid", tc.detail)
	}
	pack, err := scriptDeclaration(t, scriptManifest("")+"data=['b.bin','a.bin']", map[string]int64{"main.wasm": MaxScriptModuleBytes, "a.bin": MaxScriptDataBytes, "b.bin": MaxScriptDataBytes})
	if err != nil || pack.Summary["data_bytes"] != uint64(MaxScriptDataTotal) || !reflect.DeepEqual(pack.Summary["data"], []string{"b.bin", "a.bin"}) {
		t.Fatalf("data limits and declaration order: %#v %v", pack, err)
	}
}

func TestScriptSettingsStoredValuesAndABIText(t *testing.T) {
	manifest := scriptManifest("") + `
[[script.settings]]
key='flag'
title='开关'
type='bool'
default=true
[[script.settings]]
key='choice'
title='选项'
type='choice'
options=[{value='a',title='甲'},{value='b',title='乙'}]
default='a'
[[script.settings]]
key='number'
title='数量'
type='number'
min=-5
max=10
default=3
[[script.settings]]
key='text'
title='文本'
type='text'
max_length=4
default='合成'
`
	pack, err := scriptDeclaration(t, manifest, nil)
	if err != nil {
		t.Fatal(err)
	}
	settings := pack.Summary["settings"].([]ScriptSetting)
	for _, tc := range []struct {
		stored string
		want   []string
	}{
		{`{}`, []string{"1", "a", "3", "合成"}},
		{`{"flag":false,"choice":"b","number":-5,"text":"😀ab","deleted":"ignored"}`, []string{"0", "b", "-5", "😀ab"}},
		{`{"flag":1,"choice":"unknown","number":3.0,"text":"😀abc"}`, []string{"1", "a", "3", "合成"}},
		{`{"flag":null,"choice":true,"number":10,"text":""}`, []string{"1", "a", "10", ""}},
		{`{"number":18446744073709551615,"text":"a\u200b"}`, []string{"1", "a", "3", "合成"}},
		{`{"number":11,"text":"a\ufe0f"}`, []string{"1", "a", "3", "a\ufe0f"}},
	} {
		var stored map[string]any
		if err := sjson.Unmarshal([]byte(tc.stored), &stored); err != nil {
			t.Fatal(err)
		}
		if got := ScriptSettingValues(settings, stored); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: %q want %q", tc.stored, got, tc.want)
		}
	}
	if settings[2].Accepts(float64(3)) || !settings[2].Accepts(int64(-5)) || !settings[2].Accepts(uint64(10)) || settings[2].Value(int64(-6)) != int64(3) {
		t.Fatal("integer type or inclusive bounds lost")
	}
}

func TestScriptUnicodeBoundaries(t *testing.T) {
	for _, value := range []string{"合成", "😀", "a\ufe0e", "a\ufe0f", "a\u202f"} {
		if hasForbiddenScriptText(value) {
			t.Errorf("valid text rejected: %q", value)
		}
	}
	for _, value := range []string{"\x00", "\x7f", "\u034f", "\u200b", "\u2029", "\u2800", "\ufe00", "\ufe0d", "\U000e0100", string([]byte{0xff})} {
		if !hasForbiddenScriptText(value) {
			t.Errorf("invisible text accepted: %q", value)
		}
	}
}

func TestScriptHashSegmentsAndOrder(t *testing.T) {
	manifest, module := []byte("synthetic-manifest"), []byte("\x00asm")
	first := ScriptContentHash(manifest, module, [][]byte{[]byte("a"), []byte("bc")})
	// 此常量由 Python hashlib 按长度小端编码独立生成。
	if first != "1af86f4729dac0835fa26a17fc1983a15f4f50a5c66c18deb28caba9d5961caa" {
		t.Fatalf("content hash encoding changed: %s", first)
	}
	if first == ScriptContentHash(manifest, module, [][]byte{[]byte("ab"), []byte("c")}) || first == ScriptContentHash(manifest, module, [][]byte{[]byte("bc"), []byte("a")}) || first == ScriptContentHash(module, manifest, [][]byte{[]byte("a"), []byte("bc")}) {
		t.Fatal("content hash lost segment lengths or declaration order")
	}
}
