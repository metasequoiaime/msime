//go:build engine && (darwin || (linux && !android) || windows)

package svc

import (
	"bytes"
	"os"
	"testing"

	"msime/core/engine"
	"msime/core/prefs"
	"msime/core/shuangpin"
)

// 真实原生库对照测试只在明确启用 engine 标签时访问动态库。
func TestGoShuangpinMatchesNativeTablesAndProblems(t *testing.T) {
	path := os.Getenv("MSIME_ENGINE_LIB")
	if path == "" {
		t.Fatal("MSIME_ENGINE_LIB must name the real engine library")
	}
	native, err := engine.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, profile := range []prefs.ShuangpinProfile{
		prefs.ShuangpinXiaohe, prefs.ShuangpinZiranma, prefs.ShuangpinShoudao,
		prefs.ShuangpinMicrosoft, prefs.ShuangpinSmartAbc, prefs.ShuangpinCustom,
	} {
		in := shuangpinTestJSON(t, map[string]any{"name": profile})
		got := shuangpinTestCall("settings.builtin_shuangpin_table", in)
		want, err := native.BuiltinShuangpinTable(profile.String())
		if err != nil || !bytes.Equal(got, OK(want)) {
			t.Fatalf("%s: Go=%s native=%s err=%v", profile, got, want, err)
		}
		table := shuangpin.Builtin(profile)
		if table == nil {
			continue
		}
		for _, code := range []string{table.ZeroInitials["a"], "AA", ";A", "ua", ""} {
			table.ZeroInitials["a"] = code
			nativeProblem, err := native.CheckShuangpinCustomProfile(engine.EngineShuangpinCustom{
				Initials: table.Initials, Finals: table.Finals, ZeroInitials: table.ZeroInitials,
			})
			got := shuangpinTestCall("settings.validate_shuangpin_custom_profile", shuangpinTestJSON(t, map[string]any{"profile": table}))
			if err != nil || !bytes.Equal(got, OK(nativeProblem)) {
				t.Fatalf("%s %q: Go=%s native=%s err=%v", profile, code, got, nativeProblem, err)
			}
		}
	}
}
