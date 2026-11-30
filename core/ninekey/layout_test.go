package ninekey

import (
	"testing"

	"msime/core/prefs"
)

func TestResolveMigala3MatchesHostLayoutContract(t *testing.T) {
	layout := Resolve(prefs.NineKeyShuangpinMigala3, prefs.ShuangpinCustomProfile{})
	if layout.Effective != prefs.NineKeyShuangpinMigala3 || layout.Problem != nil {
		t.Fatalf("layout=%+v", layout)
	}
	if layout.Table.Initials["zh"] != "8" || layout.Table.ZeroInitials["an"] != "25" {
		t.Fatalf("table=%+v", layout.Table)
	}
	if len(layout.Keys) != 10 || layout.Keys[1].Key != "2" || layout.Keys[1].Initials[0] != "b" || layout.Keys[1].Finals[0] != "a" || !layout.Keys[1].ZeroInitial {
		t.Fatalf("keys=%+v", layout.Keys)
	}
	if got := layout.Keys[9].Finals; len(got) != 3 || got[0] != "u" || got[1] != "ü" || got[2] != "ei" {
		t.Fatalf("zero key finals=%v", got)
	}
}

func TestResolveCustomFallsBackToMigala3AndReportsProblem(t *testing.T) {
	table, _ := builtinTable(prefs.NineKeyShuangpinMigala2)
	table.Finals["ang"] = "x"
	layout := Resolve(prefs.NineKeyShuangpinCustom, table)
	if layout.Effective != prefs.NineKeyShuangpinMigala3 || layout.Problem == nil || layout.Problem.Kind != "invalid_key" || *layout.Problem.Part != "finals" || *layout.Problem.Unit != "ang" || *layout.Problem.Key != "x" {
		t.Fatalf("layout=%+v", layout)
	}
}

func TestResolveCustomKeepsValidTableAndUsedKeys(t *testing.T) {
	table, _ := builtinTable(prefs.NineKeyShuangpinMigala2)
	layout := Resolve(prefs.NineKeyShuangpinCustom, table)
	if layout.Effective != prefs.NineKeyShuangpinCustom || layout.Problem != nil || len(layout.Keys) != 9 {
		t.Fatalf("layout=%+v", layout)
	}
}

func TestValidateReportsMissingBeforeLaterParts(t *testing.T) {
	problem := validate(prefs.ShuangpinCustomProfile{})
	if problem == nil || problem.Kind != "missing_unit" || *problem.Part != "initials" || *problem.Unit != "b" {
		t.Fatalf("problem=%+v", problem)
	}
}
