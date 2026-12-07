// SPDX-License-Identifier: GPL-3.0-only

package url

import (
	"reflect"
	"testing"
)

func TestEntryKeysAndOpeningRules(t *testing.T) {
	for raw, want := range map[string]string{"www": ".@", "http": ":@", "https": ":@", "ftp": ".:@", "ww": "@", "ni": "@", "w'ww": "", "": ""} {
		if got := EntryKeys(raw); got != want {
			t.Errorf("EntryKeys(%q) = %q, want %q", raw, got, want)
		}
	}
	if !Opens("ftp", ':') || !Opens("www", '.') || Opens("www", ':') || Opens("ni", '.') {
		t.Fatal("opening rules diverged")
	}
	if !WubiContinues("http", 's') || WubiContinues("http", 't') || WubiContinues("htt", 's') {
		t.Fatal("Wubi continuation rules diverged")
	}
}

func TestAcceptsURLSymbols(t *testing.T) {
	for index := 0; index < len(SpellingSymbols); index++ {
		if !Accepts(SpellingSymbols[index]) {
			t.Fatalf("symbol %q was rejected", SpellingSymbols[index])
		}
	}
	for _, value := range []byte{'"', '<', '>', '\\', '{', '}', '|', '`', ' '} {
		if Accepts(value) {
			t.Fatalf("URL ending key %q was accepted", value)
		}
	}
}

func TestSchemeCompletions(t *testing.T) {
	for _, raw := range []string{"ht", "htt", "http"} {
		if got := SchemeCompletions(raw); !reflect.DeepEqual(got, []string{"https://", "http://"}) {
			t.Errorf("SchemeCompletions(%q) = %#v", raw, got)
		}
	}
	if got := SchemeCompletions("https"); !reflect.DeepEqual(got, []string{"https://"}) {
		t.Errorf("https completions = %#v", got)
	}
	if got := SchemeCompletions("ww"); !reflect.DeepEqual(got, []string{"www."}) {
		t.Errorf("ww completions = %#v", got)
	}
	for _, raw := range []string{"h", "w", "", "httpss", "wwww", "Ht", "ni"} {
		if got := SchemeCompletions(raw); len(got) != 0 {
			t.Errorf("SchemeCompletions(%q) = %#v", raw, got)
		}
	}
}

func TestEmailCompletions(t *testing.T) {
	if got := EmailCompletions("zhangsan@"); len(got) != len(EmailSuffixes) || got[0] != "zhangsan@qq.com" || got[16] != "zhangsan@yahoo.co.jp" {
		t.Fatalf("all suffixes = %#v", got)
	}
	if got := EmailCompletions("abc@1"); !reflect.DeepEqual(got, []string{"abc@163.com", "abc@126.com", "abc@139.com", "abc@189.cn"}) {
		t.Errorf("digit suffixes = %#v", got)
	}
	if got := EmailCompletions("Zhang.San@GMa"); !reflect.DeepEqual(got, []string{"Zhang.San@gmail.com"}) {
		t.Errorf("case suffixes = %#v", got)
	}
	if got := EmailCompletions("abc@yahoo.c"); !reflect.DeepEqual(got, []string{"abc@yahoo.com", "abc@yahoo.co.jp"}) {
		t.Errorf("Yahoo suffixes = %#v", got)
	}
	for _, raw := range []string{"abc@qq.com", "abc@QQ.COM", "abc@yahoo.com", "abc@example", "abc", "@qq", "a@b@", "https://a@", "abc@q q"} {
		if got := EmailCompletions(raw); len(got) != 0 {
			t.Errorf("EmailCompletions(%q) = %#v", raw, got)
		}
	}
}

func TestTLDCompletions(t *testing.T) {
	want := []string{"www.baidu.com", "www.baidu.cn", "www.baidu.net", "www.baidu.org", "www.baidu.com.cn"}
	if got := TLDCompletions("www.baidu"); !reflect.DeepEqual(got, want) {
		t.Errorf("www TLDs = %#v", got)
	}
	if got := TLDCompletions("https://github"); got[0] != "https://github.com" {
		t.Errorf("https TLDs = %#v", got)
	}
	if got := TLDCompletions("https://www.my-site"); got[4] != "https://www.my-site.com.cn" {
		t.Errorf("nested TLDs = %#v", got)
	}
	for _, raw := range []string{"www.", "https://", "www.baidu.com", "https://github.com/a", "https://localhost:8080", "ftp.example", "abc@qq", "github"} {
		if got := TLDCompletions(raw); len(got) != 0 {
			t.Errorf("TLDCompletions(%q) = %#v", raw, got)
		}
	}
}
