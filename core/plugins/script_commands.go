package plugins

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"msime/core/base/text"
)

var builtinScriptCommandTriggers = []string{"rq", "riqi", "date", "sj", "shijian", "time", "xq", "xingqi", "week", "nl", "nongli", "yinli", "jidu", "tianshu", "daojishi", "zhou", "shengxiao", "shu", "translate", "fanyi", "fy"}

type ScriptCommandGroup struct {
	ID       string
	Commands []map[string]any
}

type ResolvedScriptCommand struct {
	ID         string  `json:"id"`
	Trigger    string  `json:"trigger"`
	Title      string  `json:"title"`
	Status     string  `json:"status"`
	ConflictID *string `json:"conflict_id,omitzero"`
	Conflict   *string `json:"conflict,omitzero"`
}

// ResolveScriptCommands 保留引擎的先到先得规则：用户表优先，只有生效指令遮蔽后面的插件。
func ResolveScriptCommands(userTriggers []string, groups []ScriptCommandGroup) []ResolvedScriptCommand {
	user := make([]string, 0, len(userTriggers))
	for _, trigger := range userTriggers {
		if len(trigger) >= 1 && len(trigger) <= 32 && text.IsASCIILowercase(trigger) {
			user = append(user, trigger)
		}
	}
	resolved := make([]ResolvedScriptCommand, 0)
	for _, group := range groups {
		for _, command := range group.Commands {
			trigger, _ := command["trigger"].(string)
			title, _ := command["title"].(string)
			if len(trigger) < 2 || len(trigger) > 16 || !text.IsASCIILowercase(trigger) || utf8.RuneCountInString(title) < 1 || utf8.RuneCountInString(title) > 8 || strings.TrimSpace(title) != title || strings.ContainsFunc(title, unicode.IsControl) {
				continue
			}
			if slices.ContainsFunc(builtinScriptCommandTriggers, func(builtin string) bool { return scriptTriggersOverlap(trigger, builtin) }) {
				continue
			}
			entry := ResolvedScriptCommand{ID: group.ID, Trigger: trigger, Title: title, Status: "active"}
			for _, conflict := range user {
				if scriptTriggersOverlap(trigger, conflict) {
					entry.Status, entry.Conflict = "shadowed_by_user_table", &conflict
					break
				}
			}
			if entry.Status == "active" {
				for _, earlier := range resolved {
					if earlier.Status == "active" && scriptTriggersOverlap(trigger, earlier.Trigger) {
						entry.Status, entry.ConflictID, entry.Conflict = "shadowed_by_plugin", &earlier.ID, &earlier.Trigger
						break
					}
				}
			}
			resolved = append(resolved, entry)
		}
	}
	return resolved
}

func grantedScriptCommands(root, official string, document ScriptGrantsDocument) []ScriptCommandGroup {
	groups := make([]ScriptCommandGroup, 0)
	enabled := 0
	for _, grant := range document.Plugins {
		if !grant.Enabled {
			continue
		}
		if enabled == MaxEnabledScripts {
			break
		}
		enabled++
		if !slices.Contains(grant.Granted, "provide_commands") {
			continue
		}
		selected, err := scriptDeclarationRoot(root, official, grant.ID)
		if err != nil {
			continue
		}
		pack, err := readInstalledForEditor(selected, Script, grant.ID)
		if err != nil || !slices.Contains(pack.Summary["permissions"].([]string), "provide_commands") {
			continue
		}
		commands, _ := pack.Summary["commands"].([]map[string]any)
		if len(commands) > 0 {
			groups = append(groups, ScriptCommandGroup{ID: grant.ID, Commands: commands})
		}
	}
	return groups
}

// EnabledCommandTriggers 按偏好中的包顺序保留每个触发词的第一条，最多 256 条。
func EnabledCommandTriggers(root string, enabled []string) []string {
	triggers := make([]string, 0)
	seen := map[string]bool{}
	for _, id := range enabled {
		if !text.SafeID(id) {
			continue
		}
		pack, err := readInstalledForEditor(root, CommandTable, id)
		if err != nil {
			continue
		}
		for _, row := range pack.Summary["commands"].([]CommandRow) {
			if len(triggers) == maxCommandRows {
				return triggers
			}
			if !seen[row.Trigger] {
				seen[row.Trigger] = true
				triggers = append(triggers, row.Trigger)
			}
		}
	}
	return triggers
}
