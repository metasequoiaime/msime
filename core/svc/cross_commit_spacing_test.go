package svc

import (
	"context"
	"strconv"
	"testing"

	"msime/core/wire"
)

func TestCrossCommitSpacingKeepsConfigurationAndPrivacyRules(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	crossCommitSpacingRegister(c, &Deps{})
	base := `{"config":{"enabled":true,"excluded_apps":[]},"application":"com.example.Writer","context":{"scheme":0,"local_mode":"none"},"text":"写","preceding":116}`
	raw, err := c.Call(context.Background(), "cross_commit_spacing", []byte(base))
	if err != nil || string(raw) != `{"ok":true,"value":{"enabled":true,"text":" 写"}}` {
		t.Fatalf("base = %s, err=%v", raw, err)
	}
	for _, params := range []string{
		base[:len(base)-1] + `,"secure":true}`,
		base[:len(base)-1] + `,"full_width":true}`,
		`{"config":{"enabled":true,"excluded_apps":[]},"application":"com.example.Writer","context":{"scheme":3,"local_mode":"none"},"text":"写","preceding":116}`,
		`{"config":{"enabled":true,"excluded_apps":["COM.EXAMPLE.WRITER"]},"application":"com.example.Writer","context":{"scheme":0,"local_mode":"none"},"text":"写","preceding":116}`,
	} {
		raw, err := c.Call(context.Background(), "cross_commit_spacing", []byte(params))
		if err != nil || string(raw) != `{"ok":true,"value":{"enabled":false,"text":"写"}}` {
			t.Fatalf("extra %s = %s, err=%v", params, raw, err)
		}
	}
}

func TestCrossCommitSpacingPreservesUnicodeBoundaryAndRejectsInvalidConfiguration(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	crossCommitSpacingRegister(c, &Deps{})
	for _, row := range []struct {
		text      string
		preceding int
		want      string
	}{
		{"Rust", 29992, " Rust"},
		{"写", 't', " 写"},
		{"Ｒ", '用', "Ｒ"},
		{" Rust", '用', " Rust"},
	} {
		params := `{"config":{"enabled":true,"excluded_apps":[]},"application":"com.example.Writer","context":{"scheme":0,"local_mode":"none"},"text":"` + row.text + `","preceding":` + strconv.Itoa(row.preceding) + `}`
		raw, err := c.Call(context.Background(), "cross_commit_spacing", []byte(params))
		if err != nil || string(raw) != `{"ok":true,"value":{"enabled":true,"text":"`+row.want+`"}}` {
			t.Fatalf("row %+v = %s, err=%v", row, raw, err)
		}
	}
	raw, err := c.Call(context.Background(), "cross_commit_spacing", []byte(`{"config":{"enabled":true,"excluded_apps":["a","a"]},"application":"com.example.Writer","context":null}`))
	if err != nil || string(raw) != `{"error":"invalid spacing configuration","ok":false}` {
		t.Fatalf("invalid = %s, err=%v", raw, err)
	}
}
