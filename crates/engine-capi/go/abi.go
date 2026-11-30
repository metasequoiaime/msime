// This Source Code Form is subject to the terms of the Mozilla Public License, v. 2.0. If a copy of the MPL was not distributed with this file, You can obtain one at https://mozilla.org/MPL/2.0/.

package msimeengine

import (
	"runtime"
	"unsafe"
)

// The c* types mirror the structs of include/msime_engine.h field for field. Go lays out uint32, uint64, uintptr and pointers with the same sizes and alignment as C on the 64-bit desktop targets, so no explicit padding is needed; layout_test.go checks every size and offset against the header.

// cStr mirrors msime_engine_str: len bytes of UTF-8, not NUL-terminated.
type cStr struct {
	ptr *byte
	len uintptr
}

// cPaths mirrors msime_engine_paths (input).
type cPaths struct {
	structSize   uint32
	resources    cStr
	userData     cStr
	cache        cStr
	dictionaries cStr
}

// cResult mirrors msime_engine_result (output).
type cResult struct {
	structSize     uint32
	handled        uint32
	hasCommit      uint32
	diagnosticCode uint32
	revision       uint64
	commit         cStr
	diagnostic     cStr
}

// cState mirrors msime_engine_state (output).
type cState struct {
	structSize                 uint32
	scheme                     uint32
	revision                   uint64
	candidateCount             uint32
	flags                      uint32
	localMode                  uint32
	caretByte                  uint32
	conversionFocusStartScalar uint32
	conversionFocusEndScalar   uint32
	preedit                    cStr
	editingText                cStr
	conversion                 cStr
	spellingSymbols            cStr
}

// cCandidate mirrors msime_engine_candidate (output).
type cCandidate struct {
	structSize    uint32
	index         uint32
	source        uint32
	scheme        uint32
	flags         uint32
	fixedPosition int32
	word          cStr
	code          cStr
	annotation    cStr
	correctedFrom cStr
}

// goString copies a string the library lent; the copy outlives the next state-changing call that invalidates the original.
func (s cStr) goString() string {
	if s.len == 0 {
		return ""
	}
	return string(unsafe.Slice(s.ptr, s.len))
}

// borrow lends a Go string to the library inside an input struct. The pointer is stored in memory handed to C, so the cgo pointer rules require it to be pinned until the call returns.
func borrow(pinner *runtime.Pinner, text string) cStr {
	if text == "" {
		return cStr{}
	}
	data := unsafe.StringData(text)
	pinner.Pin(data)
	return cStr{ptr: data, len: uintptr(len(text))}
}

// stringData is the (ptr, len) pointer of a Go string passed directly as an argument; NULL for the empty string, which the library reads as empty.
func stringData(text string) *byte {
	if text == "" {
		return nil
	}
	return unsafe.StringData(text)
}

// cString copies a NUL-terminated string the library allocated or owns.
func cString(text *byte) string {
	if text == nil {
		return ""
	}
	n := 0
	for *(*byte)(unsafe.Add(unsafe.Pointer(text), n)) != 0 {
		n++
	}
	return string(unsafe.Slice(text, n))
}

func newResult() cResult {
	return cResult{structSize: uint32(unsafe.Sizeof(cResult{}))}
}

func newState() cState {
	return cState{structSize: uint32(unsafe.Sizeof(cState{}))}
}

func newCandidate() cCandidate {
	return cCandidate{structSize: uint32(unsafe.Sizeof(cCandidate{}))}
}

// Result is msime_engine_result with its borrowed strings copied.
type Result struct {
	// Handled reports that the engine took the key; when false the host handles it itself.
	Handled bool
	// HasCommit reports committed text in Commit, which may be empty.
	HasCommit bool
	// DiagnosticCode is the engine's stable diagnostic number: 0 none, 0xFFFF text outside the table. A diagnostic is not a failure.
	DiagnosticCode uint32
	// Revision is the candidate revision after the call.
	Revision   uint64
	Commit     string
	Diagnostic string
}

func (r *cResult) goValue() Result {
	return Result{
		Handled:        r.handled != 0,
		HasCommit:      r.hasCommit != 0,
		DiagnosticCode: r.diagnosticCode,
		Revision:       r.revision,
		Commit:         r.commit.goString(),
		Diagnostic:     r.diagnostic.goString(),
	}
}

// State is msime_engine_state with its borrowed strings copied.
type State struct {
	Scheme         Scheme
	Revision       uint64
	CandidateCount uint32
	Flags          StateFlags
	LocalMode      LocalMode
	// CaretByte is the composition caret as a byte offset into EditingText.
	CaretByte uint32
	// ConversionFocusStartScalar and ConversionFocusEndScalar count Unicode scalars of Conversion; both are 0 outside sentence editing.
	ConversionFocusStartScalar uint32
	ConversionFocusEndScalar   uint32
	Preedit                    string
	EditingText                string
	Conversion                 string
	SpellingSymbols            string
}

func (s *cState) goValue() State {
	return State{
		Scheme:                     Scheme(s.scheme),
		Revision:                   s.revision,
		CandidateCount:             s.candidateCount,
		Flags:                      StateFlags(s.flags),
		LocalMode:                  LocalMode(s.localMode),
		CaretByte:                  s.caretByte,
		ConversionFocusStartScalar: s.conversionFocusStartScalar,
		ConversionFocusEndScalar:   s.conversionFocusEndScalar,
		Preedit:                    s.preedit.goString(),
		EditingText:                s.editingText.goString(),
		Conversion:                 s.conversion.goString(),
		SpellingSymbols:            s.spellingSymbols.goString(),
	}
}

// Candidate is msime_engine_candidate with its borrowed strings copied.
type Candidate struct {
	Index  uint32
	Source Source
	Scheme Scheme
	Flags  CandidateFlags
	// FixedPosition is the user's fixed slot 1..5, 0 when not fixed.
	FixedPosition int32
	Word          string
	Code          string
	Annotation    string
	CorrectedFrom string
}

func (c *cCandidate) goValue() Candidate {
	return Candidate{
		Index:         c.index,
		Source:        Source(c.source),
		Scheme:        Scheme(c.scheme),
		Flags:         CandidateFlags(c.flags),
		FixedPosition: c.fixedPosition,
		Word:          c.word.goString(),
		Code:          c.code.goString(),
		Annotation:    c.annotation.goString(),
		CorrectedFrom: c.correctedFrom.goString(),
	}
}

// Paths are the four runtime roots, absolute UTF-8 paths. Dictionaries is the generation directory PrepareRuntime returns; PrepareRuntime itself does not read it.
type Paths struct {
	Resources    string `json:"resources"`
	UserData     string `json:"user_data"`
	Cache        string `json:"cache"`
	Dictionaries string `json:"dictionaries"`
}

func (p Paths) c(pinner *runtime.Pinner) cPaths {
	return cPaths{
		structSize:   uint32(unsafe.Sizeof(cPaths{})),
		resources:    borrow(pinner, p.Resources),
		userData:     borrow(pinner, p.UserData),
		cache:        borrow(pinner, p.Cache),
		dictionaries: borrow(pinner, p.Dictionaries),
	}
}
