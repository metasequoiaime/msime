package runtimeopts

import (
	"errors"
	"fmt"
	"reflect"
	"slices"

	"msime/core/base/sjson"
	"msime/core/skin/catalog"
)

// The document rules of crates/client-services/src/skin/linux_runtime_options.rs: what the bytes of runtime-options.json are, how large they may be, and how the skin catalog is trimmed into them. File access is in file.go.

// Limit is LINUX_RUNTIME_OPTIONS_LIMIT (skin/linux_runtime_options.rs:9-10): the IBus launcher, the Fcitx5 plugin and msime_host_api::refresh_host_options read only 16 KiB; with a longer document IBus keeps its old configuration and Fcitx5 and the upgrade refresh fail.
const Limit = 16384

// CatalogBudget is LINUX_RUNTIME_OPTIONS_CATALOG_BUDGET (:12-13): how far the skin catalog may grow the document. The last KiB of Limit is left to the upgrade refresh, which rewrites the resource and dictionary paths and appends a newline without knowing about the catalog.
const CatalogBudget = Limit - 1024

// ErrTooLarge is TooLarge (:15-17), RuntimeOptionsError::TooLarge in the file layer: the document is longer than the hosts read and was not written, since replacing a working file would stop both hosts.
var ErrTooLarge = errors.New("runtime options are larger than the Linux hosts read")

// catalogKey is the member the installed skin catalog is published under.
const catalogKey = "candidate_skin_catalog"

// Bytes is runtime_options_bytes (:19-26): document serialized as the hosts read it, ErrTooLarge above Limit.
func Bytes(document map[string]any) ([]byte, error) {
	bytes, err := serialize(document)
	if err != nil {
		return nil, err
	}
	if len(bytes) > Limit {
		return nil, ErrTooLarge
	}
	return bytes, nil
}

// WithSkinCatalog is runtime_options_with_skin_catalog (:28-89): document with catalog, scanned from root, under candidate_skin_catalog (catalog.HostCandidateCatalog), serialized. When that does not fit CatalogBudget, the drawn extras (catalog.HostCatalogDrawnExtras) of unselected packages go first, one package at a time from the end, then whole unselected packages from the end, the custom theme's selected skins (the candidate_skin and candidate_skin_dark slots) last, because the screen draws their colours. When not even an empty catalog fits, the member is left out so a document the hosts could read stays readable; a document that is still above Limit without it is refused with ErrTooLarge. document is updated in place to what the bytes hold.
//
// document is a JSON object as core/base/sjson decodes one (map[string]any, []any, float64, uint64, int64, string, bool, nil).
func WithSkinCatalog(document map[string]any, root string, skins *catalog.SkinCatalog) ([]byte, error) {
	var selected []string
	customTheme := member(member(document, "preferences"), "custom_theme")
	for _, slot := range [...]string{"candidate_skin", "candidate_skin_dark"} {
		if id, ok := member(customTheme, slot).(string); ok && id != "" {
			selected = append(selected, id)
		}
	}
	published, err := catalog.HostCandidateCatalog(skins, root, selected)
	if err != nil {
		return nil, err
	}
	isSelected := func(entry any) bool {
		id, ok := member(entry, "id").(string)
		return ok && slices.Contains(selected, id)
	}
	for {
		document[catalogKey] = published
		bytes, err := serialize(document)
		if err != nil {
			return nil, err
		}
		if len(bytes) <= CatalogBudget {
			return bytes, nil
		}
		packages, ok := published["packages"].([]any)
		if !ok || len(packages) == 0 {
			break
		}
		if styled := lastStyled(packages, isSelected); styled != nil {
			for _, key := range catalog.HostCatalogDrawnExtras {
				delete(styled, key)
			}
			continue
		}
		dropped := len(packages) - 1
		for index := len(packages) - 1; index >= 0; index-- {
			if !isSelected(packages[index]) {
				dropped = index
				break
			}
		}
		published["packages"] = slices.Delete(packages, dropped, dropped+1)
	}
	delete(document, catalogKey)
	return Bytes(document)
}

// lastStyled is the last unselected package entry that still carries one of the drawn extras, nil when none does.
func lastStyled(packages []any, isSelected func(any) bool) map[string]any {
	for index := len(packages) - 1; index >= 0; index-- {
		if isSelected(packages[index]) {
			continue
		}
		entry, ok := packages[index].(map[string]any)
		if !ok {
			continue
		}
		for _, key := range catalog.HostCatalogDrawnExtras {
			if _, has := entry[key]; has {
				return entry
			}
		}
	}
	return nil
}

// RepublishSkinCatalog is republish_skin_catalog (:91-103): only the skin catalog of document is replaced, every other member kept. It returns the bytes to write, and false when the new catalog equals the one document already had (serde_json::Value equality), so the caller does not write and the hosts watching the file do not reload for nothing. The entry is everything a non-canvas package draws on Linux (colours, decoration size and image path, card and row radius, background image and fit, toolbar colours), so a replaced package with changed looks changes the file.
func RepublishSkinCatalog(document map[string]any, root string, skins *catalog.SkinCatalog) ([]byte, bool, error) {
	unchanged, had := document[catalogKey]
	bytes, err := WithSkinCatalog(document, root, skins)
	if err != nil {
		return nil, false, err
	}
	now, has := document[catalogKey]
	if had == has && reflect.DeepEqual(unchanged, now) {
		return bytes, false, nil
	}
	return bytes, true, nil
}

// serialize is serde_json::to_vec_pretty of the document as a Value (:105-108).
func serialize(document map[string]any) ([]byte, error) {
	bytes, err := sjson.MarshalPretty(document)
	if err != nil {
		return nil, fmt.Errorf("runtime options: %w", err)
	}
	return bytes, nil
}

// member is Value indexing by a string: the member of an object, nil for anything else or a missing member.
func member(value any, key string) any {
	object, ok := value.(map[string]any)
	if !ok {
		return nil
	}
	return object[key]
}
