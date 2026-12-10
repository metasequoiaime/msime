package smartpunct

import "testing"

func TestRepeatAndSpaceGestures(t *testing.T) {
	settings := Settings{Enabled: true, RepeatEnabled: true, SpaceConvertEnabled: true, CommaBackslash: true}
	repeat, ok := ArmRepeat(',', ",", 100, 7)
	if !ok {
		t.Fatal("repeat did not arm")
	}
	if mark, ok := ShouldReplaceRepeat(&repeat, ',', ',', true, 500, 7, 0, false, settings, true); !ok || mark != '，' {
		t.Fatalf("repeat = %q/%v", mark, ok)
	}
	if _, ok := ShouldReplaceRepeat(&repeat, ',', ',', true, 2_101, 7, 0, false, settings, true); ok {
		t.Fatal("repeat survived its window")
	}
	space, ok := ArmSpace("、", false, 7, '/', settings)
	if !ok || space.ASCII != '\\' {
		t.Fatalf("space = %#v/%v", space, ok)
	}
	if ascii, ok := DecideSpace(&space, ' ', '、', true, false, 7); !ok || ascii != '\\' {
		t.Fatalf("space decision = %q/%v", ascii, ok)
	}
}

func TestSmartPunctuationRefusesStaleContext(t *testing.T) {
	settings := Settings{Enabled: true, RepeatEnabled: true}
	repeat, _ := ArmRepeat('.', ".", 100, 7)
	if _, ok := ShouldReplaceRepeat(&repeat, '.', 'a', true, 200, 7, 0, false, settings, true); ok {
		t.Fatal("repeat ignored the preceding scalar")
	}
	if _, ok := ShouldReplaceRepeat(&repeat, '.', '.', true, 200, 8, 0, false, settings, true); ok {
		t.Fatal("repeat ignored the editor generation")
	}
}
