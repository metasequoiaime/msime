//go:build darwin

package macos_test

import (
	"slices"
	"testing"

	"msime/core/edition"
	"msime/core/platform/macos"
)

// TestMacosTranslationReportsOnlyChoosableTargetsOnce is macos_translation.rs's reports_only_choosable_targets_once (macos_translation.rs:127-133).
func TestMacosTranslationReportsOnlyChoosableTargetsOnce(t *testing.T) {
	// defaults read prints a string value followed by a newline.
	for _, c := range []struct {
		value string
		want  []string
	}{
		{"en,ja\n", []string{"en", "ja"}},
		{" en , en ,zh-Hant,,xx,zh\n", []string{"en"}},
		{"", []string{}},
	} {
		if got := macos.ParseDownloadable(c.value); !slices.Equal(got, c.want) || got == nil {
			t.Errorf("%q: %v", c.value, got)
		}
	}
}

// TestMacosTranslationTheLanguagesAreReadWithDefaultsOnPath shows the argv of the defaults read and how each ending reads: a key defaults cannot read is none, defaults that does not start is unavailable.
func TestMacosTranslationTheLanguagesAreReadWithDefaultsOnPath(t *testing.T) {
	identity := edition.Full().Macos()
	for _, c := range []struct {
		output string
		result macos.RunResult
		want   []string
		ok     bool
	}{
		{"ja,ko,fr\n", macos.RunOK, []string{"ja", "ko", "fr"}, true},
		{"", macos.RunFailed, []string{}, true},
		{"", macos.RunNotStarted, nil, false},
	} {
		var argv []string
		got, ok := macos.OnDeviceTranslationLanguages(identity, func(cmd macos.Command) ([]byte, macos.RunResult) {
			argv = append([]string{cmd.Path}, cmd.Args...)
			if !cmd.Output || cmd.Max != 0 || cmd.Stdin != nil {
				t.Errorf("defaults runs as %+v", cmd)
			}
			return []byte(c.output), c.result
		})
		if ok != c.ok || !slices.Equal(got, c.want) {
			t.Errorf("%v: %v %v", c.result, got, ok)
		}
		if want := []string{"defaults", "read", identity.InputMethodBundleID, "MSIMEOnDeviceTranslationDownloadableLanguages"}; !slices.Equal(argv, want) {
			t.Errorf("argv %v", argv)
		}
	}
}
