// This Source Code Form is subject to the terms of the Mozilla Public License, v. 2.0. If a copy of the MPL was not distributed with this file, You can obtain one at https://mozilla.org/MPL/2.0/.

package msimeengine

import (
	"encoding/json"
	"strings"
	"testing"
	"unsafe"
)

// The sizes and offsets below are worked out by hand from include/msime_engine.h for LP64 and LLP64 (the 64-bit desktop targets): uint32_t is 4 bytes, uint64_t, size_t and pointers are 8 and aligned to 8, so msime_engine_str is 16 bytes and every struct is padded to a multiple of 8.
func TestLayoutMatchesTheHeader(t *testing.T) {
	if unsafe.Sizeof(uintptr(0)) != 8 {
		t.Skip("the expected layout is the 64-bit one")
	}
	type field struct {
		name   string
		got    uintptr
		offset uintptr
	}
	check := func(t *testing.T, name string, size, want uintptr, fields []field) {
		t.Helper()
		if size != want {
			t.Errorf("sizeof(%s) = %d, header says %d", name, size, want)
		}
		for _, f := range fields {
			if f.got != f.offset {
				t.Errorf("offsetof(%s, %s) = %d, header says %d", name, f.name, f.got, f.offset)
			}
		}
	}
	var s cStr
	check(t, "msime_engine_str", unsafe.Sizeof(s), 16, []field{
		{"ptr", unsafe.Offsetof(s.ptr), 0},
		{"len", unsafe.Offsetof(s.len), 8},
	})
	var p cPaths
	check(t, "msime_engine_paths", unsafe.Sizeof(p), 72, []field{
		{"struct_size", unsafe.Offsetof(p.structSize), 0},
		{"resources", unsafe.Offsetof(p.resources), 8},
		{"user_data", unsafe.Offsetof(p.userData), 24},
		{"cache", unsafe.Offsetof(p.cache), 40},
		{"dictionaries", unsafe.Offsetof(p.dictionaries), 56},
	})
	var r cResult
	check(t, "msime_engine_result", unsafe.Sizeof(r), 56, []field{
		{"struct_size", unsafe.Offsetof(r.structSize), 0},
		{"handled", unsafe.Offsetof(r.handled), 4},
		{"has_commit", unsafe.Offsetof(r.hasCommit), 8},
		{"diagnostic_code", unsafe.Offsetof(r.diagnosticCode), 12},
		{"revision", unsafe.Offsetof(r.revision), 16},
		{"commit", unsafe.Offsetof(r.commit), 24},
		{"diagnostic", unsafe.Offsetof(r.diagnostic), 40},
	})
	var st cState
	check(t, "msime_engine_state", unsafe.Sizeof(st), 104, []field{
		{"struct_size", unsafe.Offsetof(st.structSize), 0},
		{"scheme", unsafe.Offsetof(st.scheme), 4},
		{"revision", unsafe.Offsetof(st.revision), 8},
		{"candidate_count", unsafe.Offsetof(st.candidateCount), 16},
		{"flags", unsafe.Offsetof(st.flags), 20},
		{"local_mode", unsafe.Offsetof(st.localMode), 24},
		{"caret_byte", unsafe.Offsetof(st.caretByte), 28},
		{"conversion_focus_start_scalar", unsafe.Offsetof(st.conversionFocusStartScalar), 32},
		{"conversion_focus_end_scalar", unsafe.Offsetof(st.conversionFocusEndScalar), 36},
		{"preedit", unsafe.Offsetof(st.preedit), 40},
		{"editing_text", unsafe.Offsetof(st.editingText), 56},
		{"conversion", unsafe.Offsetof(st.conversion), 72},
		{"spelling_symbols", unsafe.Offsetof(st.spellingSymbols), 88},
	})
	var c cCandidate
	check(t, "msime_engine_candidate", unsafe.Sizeof(c), 88, []field{
		{"struct_size", unsafe.Offsetof(c.structSize), 0},
		{"index", unsafe.Offsetof(c.index), 4},
		{"source", unsafe.Offsetof(c.source), 8},
		{"scheme", unsafe.Offsetof(c.scheme), 12},
		{"flags", unsafe.Offsetof(c.flags), 16},
		{"fixed_position", unsafe.Offsetof(c.fixedPosition), 20},
		{"word", unsafe.Offsetof(c.word), 24},
		{"code", unsafe.Offsetof(c.code), 40},
		{"annotation", unsafe.Offsetof(c.annotation), 56},
		{"corrected_from", unsafe.Offsetof(c.correctedFrom), 72},
	})
}

func TestOptionsMarshalAsVersionOne(t *testing.T) {
	text, err := json.Marshal(optionsV1{Version: 1, Options: Options{
		Paths:      Paths{Resources: "/r", UserData: "/u", Cache: "/c", Dictionaries: "/u/dictionaries/x"},
		Scheme:     "quanpin",
		Frequency:  &FrequencyOptions{Mode: "pin", TriggerCount: new(uint32(2))},
		LocalModes: &LocalModesOptions{Expression: new(true)},
	}})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"version":1,"paths":{"resources":"/r","user_data":"/u","cache":"/c","dictionaries":"/u/dictionaries/x"},"scheme":"quanpin","enabled_schemes":null,"frequency":{"mode":"pin","trigger_count":2},"local_modes":{"expression":true}}`
	if string(text) != want {
		t.Errorf("options JSON\n got %s\nwant %s", text, want)
	}
}

func TestOptionsSendAnEmptySchemeList(t *testing.T) {
	// nil leaves every scheme enabled (null reads as no value); an empty list goes out as one, which the library refuses.
	for _, c := range []struct {
		schemes []string
		want    string
	}{
		{nil, `"enabled_schemes":null`},
		{[]string{}, `"enabled_schemes":[]`},
		{[]string{"quanpin"}, `"enabled_schemes":["quanpin"]`},
	} {
		text, err := json.Marshal(Options{EnabledSchemes: c.schemes})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(text), c.want) {
			t.Errorf("enabled schemes %#v marshal as %s, want %s in it", c.schemes, text, c.want)
		}
	}
}

func TestUserDictEditSendsTheListedWeight(t *testing.T) {
	// A listed row may have weight 0 (a wubi word learned from pinyin), and Previous must match it exactly; a new entry leaves weight 0 out for the default.
	edit := UserDictEdit{Previous: &Entry{Kind: "wubi", Key: "abcd", Value: "x"}, Replacement: &Entry{Kind: "wubi", Key: "abcd", Value: "y"}, RequestID: "r"}
	text, err := json.Marshal(edit)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"previous":{"kind":"wubi","key":"abcd","value":"x","weight":0},"replacement":{"kind":"wubi","key":"abcd","value":"y"},"request_id":"r"}`
	if string(text) != want {
		t.Errorf("edit JSON\n got %s\nwant %s", text, want)
	}
	text, err = json.Marshal(UserDictEdit{Replacement: &Entry{Kind: "pinyin", Key: "ni", Value: "你", Weight: 5}})
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"previous":null,"replacement":{"kind":"pinyin","key":"ni","value":"你","weight":5}}`; string(text) != want {
		t.Errorf("edit JSON\n got %s\nwant %s", text, want)
	}
}
