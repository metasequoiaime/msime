// SPDX-License-Identifier: MPL-2.0

package msimeengine

import (
	"errors"
	"reflect"
	"testing"
	"unsafe"
)

// 所有字段都列出 64 位头文件的偏移；static 变体同时由 load_cgo_input.go 对真实 C 类型做编译期断言。
func TestInputLayoutMatchesTheHeader(t *testing.T) {
	if unsafe.Sizeof(uintptr(0)) != 8 {
		t.Fatal("input ABI binding requires a 64-bit target")
	}
	for _, test := range []struct {
		value   any
		size    uintptr
		offsets []uintptr
	}{
		{cKeyEvent{}, 40, []uintptr{0, 4, 8, 12, 16, 20, 24, 28, 32, 36}},
		{cInputResult{}, 120, []uintptr{0, 4, 8, 16, 20, 24, 28, 32, 36, 40, 44, 48, 52, 56, 72, 88, 104}},
		{cInputView{}, 240, []uintptr{0, 4, 8, 16, 20, 24, 28, 32, 36, 40, 44, 48, 52, 56, 60, 64, 80, 96, 112, 128, 144, 160, 176, 192, 208, 224}},
		{cInputCandidate{}, 112, []uintptr{0, 4, 8, 16, 20, 24, 28, 32, 48, 64, 80, 96}},
		{cField{}, 12, []uintptr{0, 4, 8}},
	} {
		typeOf := reflect.TypeOf(test.value)
		t.Run(typeOf.Name(), func(t *testing.T) {
			if typeOf.Size() != test.size || typeOf.NumField() != len(test.offsets) {
				t.Fatalf("%s size=%d fields=%d, want %d/%d", typeOf, typeOf.Size(), typeOf.NumField(), test.size, len(test.offsets))
			}
			for index, offset := range test.offsets {
				field := typeOf.Field(index)
				if field.Offset != offset {
					t.Errorf("%s.%s = %d, want %d", typeOf, field.Name, field.Offset, offset)
				}
			}
		})
	}
}

func TestInputCallbackGateReturnsBusyWithoutQueueing(t *testing.T) {
	s := &InputSession{worker: newWorker(), functions: &inputFunctions{free: func(uintptr) int32 { return int32(StatusOK) }}}
	defer closeWorker(t, s.worker)
	err := s.worker.do(func() {
		s.callbackDepth.Add(1)
		defer s.callbackDepth.Add(-1)
		for _, err := range []error{s.do("synthetic", func(uintptr) int32 { t.Error("reentry queued"); return 0 }), s.Close()} {
			var detail *Error
			if !errors.Is(err, StatusBusy) || !errors.As(err, &detail) || detail.Function == "" || detail.Message == "" {
				t.Errorf("callback gate = %#v", err)
			}
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if s.callbackDepth.Load() != 0 {
		t.Fatal("callback depth leaked")
	}
}

func TestInputEarlierABIReportsUnsupported(t *testing.T) {
	lib := &Library{abi: 1<<16 | 1}
	if _, err := lib.NewInputSession([]byte(`{}`)); !errors.Is(err, StatusUnsupported) {
		t.Fatalf("new input on ABI 1.1 = %v", err)
	}
	if err := lib.FlushAll(); !errors.Is(err, StatusUnsupported) {
		t.Fatalf("flush on ABI 1.1 = %v", err)
	}
}

func TestInputWrongThreadStatusKeepsTheErrorContract(t *testing.T) {
	err := &Error{Function: "msime_engine_input_view", Status: StatusWrongThread, Message: "synthetic owner-thread failure"}
	if StatusWrongThread.String() != "wrong thread" || !errors.Is(err, StatusWrongThread) {
		t.Fatalf("wrong-thread error = %v", err)
	}
}

func TestInputCopiesEveryBorrowedString(t *testing.T) {
	data := []byte("synthetic")
	borrowed := cStr{ptr: &data[0], len: uintptr(len(data))}
	result := cInputResult{commit: borrowed, commitCursorSuffix: borrowed, preedit: borrowed, diagnostic: borrowed}.goValue()
	view := cInputView{preedit: borrowed, editingText: borrowed, phrasePrefix: borrowed, reading: borrowed, displayReading: borrowed, conversion: borrowed, caretEditPrefix: borrowed, spellingSymbols: borrowed, nineKeyReading: borrowed, nineKeyStrokes: borrowed, gridHelpcodeDisplay: borrowed}.goValue()
	candidate := cInputCandidate{text: borrowed, code: borrowed, annotation: borrowed, translation: borrowed, scriptAnnotation: borrowed}.goValue()
	for index := range data {
		data[index] = 'x'
	}
	for _, value := range []any{result, view, candidate} {
		fields := reflect.ValueOf(value)
		for index := range fields.NumField() {
			field := fields.Field(index)
			if field.Kind() == reflect.String && field.String() != "synthetic" {
				t.Errorf("%s.%s retained borrowed memory: %q", fields.Type(), fields.Type().Field(index).Name, field.String())
			}
		}
	}
}
