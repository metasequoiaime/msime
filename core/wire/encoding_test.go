package wire

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
)

func TestWirePreservesUnicodeSeparators(t *testing.T) {
	text := "before\u2028middle\u2029after<&>"
	for name, tc := range map[string]struct {
		got  []byte
		want string
	}{
		"value":     {EncodeOK(text), `{"ok":true,"value":"` + text + `"}`},
		"raw value": {EncodeOK(json.RawMessage(`"` + text + `"`)), `{"ok":true,"value":"` + text + `"}`},
		"error":     {EncodeErr(errors.New(text)), `{"error":"` + text + `","ok":false}`},
		"detail":    {EncodeErr(Fail("failure", map[string]any{"detail": text})), `{"detail":"` + text + `","error":"failure","ok":false}`},
	} {
		t.Run(name, func(t *testing.T) {
			if string(tc.got) != tc.want {
				t.Fatalf("got %s, want %s", tc.got, tc.want)
			}
		})
	}
	core := New(Options{Platform: "test"})
	defer core.Close()
	core.Handle(Method{Name: "unicode"}, func(context.Context, json.RawMessage) (any, error) { return text, nil })
	got, err := core.Call(context.Background(), "unicode", nil)
	if err != nil || string(got) != `{"ok":true,"value":"`+text+`"}` {
		t.Fatalf("dispatch = %s, %v", got, err)
	}
}

func TestWireSerdeNumbersAndOptionalMembers(t *testing.T) {
	if got := string(EncodeOK(map[string]any{"float": float64(1), "integer": uint64(1)})); got != `{"ok":true,"value":{"float":1.0,"integer":1}}` {
		t.Fatalf("number encoding = %s", got)
	}
	var event map[string]json.RawMessage
	if err := json.Unmarshal(EncodeOK(Event{Seq: 1, Type: "sample", Data: json.RawMessage("null")}), &event); err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(event["value"], &fields); err != nil {
		t.Fatal(err)
	}
	if _, present := fields["job"]; present {
		t.Fatal("an event without a job must omit the job member")
	}
}
