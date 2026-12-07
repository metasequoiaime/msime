// SPDX-License-Identifier: MPL-2.0

package msimeengine

import (
	"errors"
	"testing"
)

func TestEmojiCatalogBoundaryRejectsPluginGroupsInGo(t *testing.T) {
	query := []byte(`{"list_plugin_symbol_groups":true}`)
	_, handled, err := emojiCatalogBoundary(query, []byte("/synthetic/resources"))
	if !handled || !errors.Is(err, StatusUnsupported) {
		t.Fatalf("handled=%v err=%v", handled, err)
	}
}

func TestEmojiCatalogBoundaryDefersDatabaseQueries(t *testing.T) {
	query := []byte(`{"category":"symbols","limit":4,"cursor":true}`)
	result, handled, err := emojiCatalogBoundary(query, []byte("/synthetic/resources"))
	if handled || err != nil || result != nil {
		t.Fatalf("result=%s handled=%v err=%v", result, handled, err)
	}
}
