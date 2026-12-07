// SPDX-License-Identifier: MPL-2.0

//go:build msime_engine_lib

package msimeengine

import (
	"errors"
	"testing"
)

func TestDictionaryHansGoValidatesBeforeEngineLookup(t *testing.T) {
	lib := testLibrary(t)
	_, err := lib.DictionaryHansEntries([]byte("hello"), "/synthetic/resources")
	if !errors.Is(err, StatusInvalidArgument) {
		t.Fatalf("invalid import error = %v", err)
	}
}
