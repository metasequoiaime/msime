// SPDX-License-Identifier: MPL-2.0

//go:build msime_engine_lib

package msimeengine

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestScriptHealthRealLibraryCallbackRetryAndReentry(t *testing.T) {
	f, document := inputFixture(t)
	previous, err := f.lib.EnableScripts(true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = f.lib.EnableScripts(previous) })
	s := openInput(t, f, document)
	if err := s.SetScriptPlan([]byte(`{"packs":[]}`), nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetMode(InputModeLifecycle, 0); err != nil {
		t.Fatal(err)
	}
	if err := s.AdoptScriptHealth(true); err != nil {
		t.Fatal(err)
	}
	for _, panicWrite := range []bool{false, true} {
		err := s.PublishScriptHealth(func(records json.RawMessage) error {
			if string(records) != "[]" {
				t.Error(string(records))
			}
			if err := s.AdoptScriptHealth(false); !errors.Is(err, StatusBusy) {
				t.Errorf("reentry: %v", err)
			}
			if panicWrite {
				panic("synthetic-private-error")
			}
			return errors.New("synthetic-private-error")
		})
		if !errors.Is(err, StatusStorage) || strings.Contains(err.Error(), "synthetic-private") {
			t.Fatal(err)
		}
	}
	var retained json.RawMessage
	if err := s.PublishScriptHealth(func(records json.RawMessage) error { retained = records; return nil }); err != nil {
		t.Fatal(err)
	}
	if string(retained) != "[]" {
		t.Fatal(string(retained))
	}
	if err := s.PublishScriptHealth(func(json.RawMessage) error { t.Error("unchanged health published"); return nil }); err != nil {
		t.Fatal(err)
	}
	healthWriters.RLock()
	count := len(healthWriters.entries)
	healthWriters.RUnlock()
	if count != 0 {
		t.Fatalf("retained foreign contexts: %d", count)
	}
}

func TestScriptHealthRealLibraryCloseRetainsTheWorkerUntilWriteSucceeds(t *testing.T) {
	f, document := inputFixture(t)
	previous, err := f.lib.EnableScripts(true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = f.lib.EnableScripts(previous) })
	s := openInput(t, f, document)
	if err := s.SetScriptPlan([]byte(`{"packs":[]}`), nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetMode(InputModeLifecycle, 0); err != nil {
		t.Fatal(err)
	}
	if err := s.AdoptScriptHealth(true); err != nil {
		t.Fatal(err)
	}
	if err := s.CloseWithScriptHealth(func(json.RawMessage) error { return errors.New("synthetic write") }); !errors.Is(err, StatusStorage) {
		t.Fatal(err)
	}
	if _, err := s.Key(KeyEvent{Kind: InputKeyChar, Codepoint: 'n'}); !errors.Is(err, StatusStorage) {
		t.Fatal("closing owner accepted input", err)
	}
	if err := s.AdoptScriptHealth(true); err != nil {
		t.Fatal("closing owner lost cold publication", err)
	}
	var calls int
	if err := s.CloseWithScriptHealth(func(records json.RawMessage) error {
		calls++
		if string(records) != "[]" {
			t.Error(string(records))
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatal("write was not retried", calls)
	}
	if err := s.CloseWithScriptHealth(func(json.RawMessage) error { t.Error("closed owner called writer"); return nil }); err != nil {
		t.Fatal(err)
	}
}

func TestScriptHealthRealLibraryCompetingOwnerCannotCloseBeforeTheWriterReturns(t *testing.T) {
	f, document := inputFixture(t)
	previous, err := f.lib.EnableScripts(true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = f.lib.EnableScripts(previous) })
	a, b := openInput(t, f, document), openInput(t, f, document)
	for _, session := range []*InputSession{a, b} {
		if err := session.SetScriptPlan([]byte(`{"packs":[]}`), nil); err != nil {
			t.Fatal(err)
		}
		if _, err := session.SetMode(InputModeLifecycle, 0); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.AdoptScriptHealth(true); err != nil {
		t.Fatal(err)
	}
	var competing error
	if err := a.PublishScriptHealth(func(json.RawMessage) error {
		competing = b.CloseWithScriptHealth(func(json.RawMessage) error { t.Error("competing writer overtook the active one"); return nil })
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(competing, StatusStorage) {
		t.Fatal("competing close did not retain its owner", competing)
	}
	if _, err := b.Key(KeyEvent{Kind: InputKeyChar, Codepoint: 'n'}); !errors.Is(err, StatusStorage) {
		t.Fatal("closing owner was freed or resumed input", err)
	}
	if err := b.CloseWithScriptHealth(func(json.RawMessage) error { t.Error("unchanged health was rewritten"); return nil }); err != nil {
		t.Fatal(err)
	}
}
