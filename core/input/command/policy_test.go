// SPDX-License-Identifier: GPL-3.0-only

package command

import (
	"reflect"
	"testing"
)

func TestTranslationSource(t *testing.T) {
	trigger, text, ok := TranslationSource("fyhello'world", nil)
	if !ok || trigger != "fy" || text != "hello world" {
		t.Fatalf("translation = %q %q %v", trigger, text, ok)
	}
	if _, _, ok := TranslationSource("fy", nil); ok {
		t.Fatal("empty translation was accepted")
	}
	if _, _, ok := TranslationSource("fyhello", []CommandTableEntry{{Trigger: "fyhello", Title: "table"}}); ok {
		t.Fatal("table prefix did not win")
	}
	if !TakesWordSeparator("fyhello") || TakesWordSeparator("fyhello'") {
		t.Fatal("word separator rules diverged")
	}
}

func TestPluginPolicies(t *testing.T) {
	if !ValidPluginArgument("abc", false) || ValidPluginArgument("abc1", false) || !ValidPluginArgument("abc1+2", true) || ValidPluginArgument("abc_", true) {
		t.Fatal("plugin argument rules diverged")
	}
	plugins := []PluginCommand{{Trigger: "weather", Title: "天气", Extended: true}, {Trigger: "x", Title: "短"}, {Trigger: "date", Title: "冲突"}, {Trigger: "weather", Title: "重复"}}
	usable := UsablePluginCommands(nil, plugins)
	if !reflect.DeepEqual(usable, []PluginCommand{{Trigger: "weather", Title: "天气", Extended: true}}) {
		t.Fatalf("usable plugins = %#v", usable)
	}
	trigger, argument, ok := PluginCommandSource("weather12+", usable)
	if !ok || trigger != "weather" || argument != "12+" {
		t.Fatalf("plugin source = %q %q %v", trigger, argument, ok)
	}
	if !ExtendedTriggerTyped("weather12", usable) || ExtendedTriggerTyped("other", usable) {
		t.Fatal("extended trigger rules diverged")
	}
}
