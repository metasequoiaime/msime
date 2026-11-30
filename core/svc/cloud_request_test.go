package svc

import (
	"context"
	"strings"
	"testing"

	"msime/core/wire"
)

func TestCloudRequestURLBuildsGoogleAndJapaneseURLs(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	cloudRequestRegister(c, &Deps{})
	base := `{"scheme":0,"generation":1,"identity":"synthetic","query_text":"ni hao","cache_key":"synthetic","pinyin_segments":[],"cloud_eligible":true,"ai_eligible":false,"cloud_candidates":true,"session_id":1}`
	raw, err := c.Call(context.Background(), "cloud_request_url", []byte(base))
	if err != nil || string(raw) != `{"ok":true,"value":"https://inputtools.google.com/request?text=ni%20hao&itc=zh-t-i0-pinyin&num=1&ie=utf-8&oe=utf-8"}` {
		t.Fatalf("google = %s, err=%v", raw, err)
	}
	japanese := strings.Replace(base, `"scheme":0`, `"scheme":3`, 1)
	raw, err = c.Call(context.Background(), "cloud_request_url", []byte(japanese))
	if err != nil || !strings.Contains(string(raw), "itc=ja-t-i0-und") {
		t.Fatalf("japanese = %s, err=%v", raw, err)
	}
}

func TestCloudRequestURLRejectsIneligibleQueries(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	cloudRequestRegister(c, &Deps{})
	params := []byte(`{"scheme":2,"generation":1,"identity":"synthetic","query_text":"nihao","cache_key":"synthetic","pinyin_segments":[],"cloud_eligible":true,"ai_eligible":false,"cloud_candidates":true,"session_id":1}`)
	raw, err := c.Call(context.Background(), "cloud_request_url", params)
	if err != nil || string(raw) != `{"error":"cloud query is not eligible","ok":false}` {
		t.Fatalf("ineligible = %s, err=%v", raw, err)
	}
}
