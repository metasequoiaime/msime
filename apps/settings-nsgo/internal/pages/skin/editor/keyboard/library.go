package keyboard

import (
	"context"
	"errors"
	"strconv"

	"github.com/nsgo-dev/nsgo/core"

	"msime/settings-nsgo/internal/pages/skin/editor/keyboard/locales"
	"msime/settings-nsgo/internal/rust"
)

// LibraryLimit is how many named designs the library keeps (custom_library::MAXIMUM_ITEMS).
const LibraryLimit = 12

// NameLimit is the longest design name, in characters (MAXIMUM_NAME_GRAPHEMES).
const NameLimit = 32

// Saved is one named design of the library (SavedTouchKeyboardSkin): its id is a UUID, the community id for a design taken from the community.
type Saved struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Design Design `json:"design"`
}

// Library operations, custom_skin_library's actions.
const (
	OpCreate = "create"
	OpRename = "rename"
	OpUpdate = "update"
	OpDelete = "delete"
)

// Action is one change of the library. Name goes with create and rename, Design with create and update, ID with every operation but create.
type Action struct {
	Operation string  `json:"operation"`
	ID        string  `json:"id,omitempty"`
	Name      string  `json:"name,omitempty"`
	Design    *Design `json:"design,omitempty"`
}

// LoadLibrary reads the named designs under the state root. It takes the library's file lock: call it off the graph goroutine.
func LoadLibrary(ctx context.Context, c *rust.Client, stateRoot string) ([]Saved, error) {
	var items []Saved
	err := c.Call(ctx, "custom_skin_library", map[string]any{"directory": stateRoot}, &items)
	return items, err
}

// Mutate applies one change and returns the whole library. Call it off the graph goroutine.
func Mutate(ctx context.Context, c *rust.Client, stateRoot string, a Action) ([]Saved, error) {
	var items []Saved
	err := c.Call(ctx, "custom_skin_library", map[string]any{"directory": stateRoot, "action": a}, &items)
	return items, err
}

// Code is err's envelope code, "" for anything else.
func Code(err error) string {
	var e *rust.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

// LibraryMessage says why a library change failed (libraryError). host-api answers with the community_* codes the community pages share; the Tauri commands answered with custom_skin_*, read the same way.
func LibraryMessage(cx *core.Scope, err error) string {
	switch Code(err) {
	case "community_skin_library_full", "custom_skin_full":
		return locales.LibraryFull(cx)
	case "community_skin_invalid_name", "custom_skin_invalid_name":
		return locales.LibraryInvalidName(cx)
	case "community_skin_duplicate_name", "custom_skin_duplicate_name":
		return locales.LibraryDuplicateName(cx)
	case "community_not_found", "custom_skin_not_found":
		return locales.LibraryNotFound(cx)
	case "community_skin_library_format", "custom_skin_format":
		return locales.LibraryFormat(cx)
	}
	return locales.LibraryFailed(cx)
}

// UniqueName is name, or name with " 2", " 3" and so on after its first 26 characters, so it differs from every saved design's name, as saving an AI proposal names it.
func UniqueName(name string, saved []Saved) string {
	taken := func(n string) bool {
		for _, s := range saved {
			if s.Name == n {
				return true
			}
		}
		return false
	}
	candidate := name
	stem := []rune(name)
	if len(stem) > 26 {
		stem = stem[:26]
	}
	for suffix := 2; taken(candidate); suffix++ {
		candidate = string(stem) + " " + strconv.Itoa(suffix)
	}
	return candidate
}

// BoundName cuts a design name to NameLimit characters, as the name fields do while typing.
func BoundName(s string) string {
	r := []rune(s)
	if len(r) > NameLimit {
		return string(r[:NameLimit])
	}
	return s
}
