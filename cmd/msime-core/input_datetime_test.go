package main

import (
	"context"
	"testing"

	"msime/core/wire"
)

func TestInputDateTimeQueryUsesGoPolicy(t *testing.T) {
	core := wire.New(wire.Options{})
	defer core.Close()
	registerDateTimeMethods(core)
	got, err := core.Call(context.Background(), "input_datetime_query", []byte(`{"keyword":"nl","date":{"year":2026,"month":8,"day":9,"weekday":0,"hour":8,"minute":5,"second":0},"limit":2}`))
	if err != nil {
		t.Fatal(err)
	}
	want := `{"ok":true,"value":[{"text":"丙午年六月二十七日","weight":2,"source":8},{"text":"丙午年六月二十七日 星期日","weight":1,"source":8}]}`
	if string(got) != want {
		t.Fatalf("response = %s, want %s", got, want)
	}
	got, err = core.Call(context.Background(), "input_datetime_query", []byte(`{"keyword":"rq","date":{"year":2026,"month":2,"day":31,"weekday":2,"hour":8,"minute":5,"second":0}}`))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != `{"error":"input_invalid","ok":false}` {
		t.Fatalf("invalid response = %s", got)
	}
}
