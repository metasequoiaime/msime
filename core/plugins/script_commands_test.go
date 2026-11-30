package plugins

import (
	"bytes"
	"reflect"
	"testing"

	"msime/core/base/sjson"
)

func commandGroup(id string, triggers ...string) ScriptCommandGroup {
	group := ScriptCommandGroup{ID: id}
	for _, trigger := range triggers {
		group.Commands = append(group.Commands, map[string]any{"trigger": trigger, "title": "合成"})
	}
	return group
}

func TestScriptCommandsResolveOnlyActiveEarlierCommands(t *testing.T) {
	resolved := ResolveScriptCommands([]string{"zzq", "XX"}, []ScriptCommandGroup{
		commandGroup("first", "zz", "xx"), commandGroup("second", "zzx", "xxx"), commandGroup("third", "zzxa"),
	})
	statuses := []string{}
	for _, command := range resolved {
		statuses = append(statuses, command.Status)
	}
	if !reflect.DeepEqual(statuses, []string{"shadowed_by_user_table", "active", "active", "shadowed_by_plugin", "shadowed_by_plugin"}) || *resolved[0].Conflict != "zzq" || *resolved[3].ConflictID != "first" || *resolved[4].ConflictID != "second" {
		t.Fatalf("incorrect command ownership: %#v", resolved)
	}
}

func TestScriptCommandResolutionMatchesEngineTextAndPrefixLimits(t *testing.T) {
	group := commandGroup("synthetic", "z", "ZZ", "datex", "zz", "xx", "yy", "qq")
	group.Commands[3]["title"] = " 标题"
	group.Commands[4]["title"] = "制\t表"
	// 解析器更严格；冲突状态计算器只按引擎的控制字符与首尾空白规则过滤。
	group.Commands[5]["title"] = "中\u200b间"
	group.Commands[6]["title"] = "日期"
	resolved := ResolveScriptCommands(nil, []ScriptCommandGroup{group})
	if len(resolved) != 2 || resolved[0].Trigger != "yy" || resolved[1].Trigger != "qq" {
		t.Fatalf("engine command limits diverged: %#v", resolved)
	}
	resolved = ResolveScriptCommands(nil, []ScriptCommandGroup{commandGroup("", "zz"), commandGroup("second", "zzx")})
	data, err := sjson.Marshal(resolved)
	if err != nil || !bytes.Contains(data, []byte(`"conflict_id":""`)) || bytes.Contains(data, []byte(`"conflict":null`)) {
		t.Fatalf("flattened command status: %s %v", data, err)
	}
}
