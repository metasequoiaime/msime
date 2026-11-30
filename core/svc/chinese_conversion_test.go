package svc

import (
	"context"
	"testing"

	"msime/core/wire"
)

func TestChineseConversionSvcReturnsTextReplies(t *testing.T) {
	core := wire.New(wire.Options{})
	defer core.Close()
	Register(core, &Deps{})
	for _, test := range []struct{ method, params, want string }{
		{"simplified_to_traditional", `"汉语输入法"`, `{"ok":true,"value":"漢語輸入法"}`},
		{"convert_to_traditional", `{"text":"软件鼠标","variant":2}`, `{"ok":true,"value":"軟體滑鼠"}`},
	} {
		got, err := core.Call(context.Background(), test.method, []byte(test.params))
		if err != nil || string(got) != test.want {
			t.Fatalf("%s = %s, err=%v", test.method, got, err)
		}
	}
}
