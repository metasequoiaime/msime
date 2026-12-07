package engine

import (
	"encoding/json"
	"testing"

	"msime/core/prefs"
)

func TestShuangpinHostHelpersDoNotNeedNativeLibrary(t *testing.T) {
	var selected Engine
	value, err := selected.BuiltinShuangpinTable("xiaohe")
	if err != nil {
		t.Fatal(err)
	}
	if string(value) == "null" {
		t.Fatal("missing Go shuangpin table")
	}
	var profile EngineShuangpinCustom
	if err := json.Unmarshal(value, &profile); err != nil {
		t.Fatal(err)
	}
	if len(profile.Finals) != 33 {
		t.Fatalf("finals = %d", len(profile.Finals))
	}
	problem, err := selected.CheckShuangpinCustomProfile(profile)
	if err != nil || string(problem) != "null" {
		t.Fatalf("problem=%s err=%v", problem, err)
	}
	if _, err := selected.BuiltinShuangpinTable("unknown"); err == nil {
		t.Fatal("unknown profile accepted")
	}
	if prefs.ShuangpinCustom.String() == "" {
		t.Fatal("custom profile name missing")
	}
}
