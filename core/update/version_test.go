package update

import "testing"

func TestParseVersionAndCompare(t *testing.T) {
	for _, value := range []string{"v1.2.0-beta", "1.2+build", "1.2"} {
		if parsed, ok := ParseVersion(value); !ok || parsed.Display == "" || len(parsed.Parts) == 0 {
			t.Fatalf("value=%s parsed=%+v ok=%v", value, parsed, ok)
		}
	}
	if _, ok := ParseVersion("1.x"); ok {
		t.Fatal("invalid version accepted")
	}
	if _, ok := ParseVersion("18446744073709551616"); ok {
		t.Fatal("overflowing version accepted")
	}
	left, _ := ParseVersion("1.2")
	right, _ := ParseVersion("1.2.1")
	if CompareVersions(left, right) >= 0 || CompareVersions(right, left) <= 0 {
		t.Fatal("version comparison is reversed")
	}
	third, _ := ParseVersion("1.2.0")
	if CompareVersions(left, third) != 0 {
		t.Fatal("missing version segments were not treated as zero")
	}
}

func TestIsNewerBuildUsesRunOnlyForEqualVersions(t *testing.T) {
	current, _ := ParseVersion("1.0.0")
	release, _ := ParseVersion("1.0.0")
	old, newer := uint64(4), uint64(5)
	if IsNewerBuild(release, &old, current, &newer) {
		t.Fatal("older equal-version build accepted")
	}
	if !IsNewerBuild(release, &newer, current, &old) {
		t.Fatal("newer equal-version build rejected")
	}
	if IsNewerBuild(release, &newer, current, nil) {
		t.Fatal("known release run upgraded unknown current run")
	}
}

func TestParseBuildRunIsStrictAndSupportsUint64(t *testing.T) {
	if got := ParseBuildRun("9999999999999999999"); got == nil || *got != 9_999_999_999_999_999_999 {
		t.Fatalf("maximum valid run = %v", got)
	}
	for _, value := range []string{"", "0", "-1", " 1", "1a", "18446744073709551616"} {
		if got := ParseBuildRun(value); got != nil {
			t.Fatalf("accepted %q as %d", value, *got)
		}
	}
}
