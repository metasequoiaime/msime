package plugins

import (
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestKindsDeclarationMatchesSupportedPluginTypes(t *testing.T) {
	declaration := strings.Split(strings.TrimPrefix(CommunityKindsDeclaration(), "kinds="), ",")
	for _, kind := range (Kind("")).SerdeVariants() {
		legacy := slices.Contains([]string{"sound", "music", "command_table", "effect"}, kind)
		if slices.Contains(declaration, kind) == legacy {
			t.Fatalf("type %s did not match the declaration", kind)
		}
	}
	for _, kind := range declaration {
		if !Kind(kind).Supported() {
			t.Fatalf("declaration includes unsupported type %s", kind)
		}
	}
	desktop := runtime.GOOS == "darwin" || runtime.GOOS == "linux" || runtime.GOOS == "windows"
	if Script.Supported() != desktop || Kind("future").Supported() {
		t.Fatal("plugin types do not match the platform")
	}
}

func TestPluginExternalIDsExcludeBuiltins(t *testing.T) {
	for _, tc := range []struct {
		kind Kind
		id   string
	}{
		{Sound, "default"}, {Sound, "msime-ode-to-joy"},
		{Music, "msime-music-ambient"}, {PhraseTable, "latex-symbols"}, {Script, "uuid"},
	} {
		if !IsBuiltin(tc.kind, tc.id) || tc.kind.ValidExternalID(tc.id) {
			t.Fatalf("builtin could be used as a community pack: %s/%s", tc.kind, tc.id)
		}
	}
	for _, id := range []string{"../outside", "Uppercase", ".hidden", "a/b", strings.Repeat("a", 65)} {
		if Effect.ValidExternalID(id) {
			t.Fatalf("unsafe plugin identity: %q", id)
		}
	}
	if !Effect.ValidExternalID("synthetic") || IsBuiltin(Effect, "default") {
		t.Fatal("reserved plugin names crossed type boundaries")
	}
}
