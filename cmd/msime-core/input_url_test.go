package main

import (
	"context"
	"testing"

	"msime/core/wire"
)

func TestInputURLMethodsExposeGoPolicy(t *testing.T) {
	core := wire.New(wire.Options{})
	defer core.Close()
	registerURLMethods(core)
	cases := []struct {
		method string
		params string
		want   string
	}{
		{"input_url_entry_keys", `{"raw":"www"}`, `".@"`},
		{"input_url_opens", `{"raw":"http","key":58}`, `true`},
		{"input_url_wubi_continues", `{"raw":"http","key":115}`, `true`},
		{"input_url_accepts", `{"key":64}`, `true`},
		{"input_url_scheme_completions", `{"raw":"ht"}`, `["https://","http://"]`},
		{"input_url_email_completions", `{"text":"abc@1"}`, `["abc@163.com","abc@126.com","abc@139.com","abc@189.cn"]`},
		{"input_url_tld_completions", `{"text":"www.baidu"}`, `["www.baidu.com","www.baidu.cn","www.baidu.net","www.baidu.org","www.baidu.com.cn"]`},
	}
	for _, test := range cases {
		t.Run(test.method, func(t *testing.T) {
			got, err := core.Call(context.Background(), test.method, []byte(test.params))
			if err != nil {
				t.Fatal(err)
			}
			want := `{"ok":true,"value":` + test.want + `}`
			if string(got) != want {
				t.Fatalf("response = %s, want %s", got, want)
			}
		})
	}
}
