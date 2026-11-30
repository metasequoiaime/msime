package svc

import (
	"context"
	"testing"
	"time"

	"msime/core/wire"
)

func TestAliyunTranslationOperationsStayOfflineAndStrict(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	deps := &Deps{Now: func() time.Time { return time.Unix(1704067200, 0).UTC() }}
	aliyunTranslationRegister(c, deps)

	cases := []struct {
		name   string
		params string
		want   string
	}{
		{"catalog", `{"operation":"catalog"}`, `{"ok":true,"value":{"defaults":{"enabled":false,"access_key_id":"","access_key_secret":"","region":"cn-hangzhou","edition":"general","scene":"social"},"editions":[["general","通用版"],["professional","专业版"]],"regions":[["cn-hangzhou","杭州"],["cn-hongkong","香港"]],"scenes":[["title","商品标题"],["description","商品描述"],["communication","商品沟通"],["medical","医疗"],["social","社交"],["finance","金融"]]}}`},
		{"validate", `{"operation":"validate","config":{"access_key_id":"synthetic-id","access_key_secret":"synthetic-secret"}}`, `{"ok":true,"value":{"issue":null,"ready":true}}`},
		{"disabled", `{"operation":"request","config":{"enabled":false},"text":"合成","source_language":"zh","target_language":"en"}`, `{"ok":true,"value":null}`},
		{"parse", `{"operation":"parse","body_base64":"eyJDb2RlIjoyMDAsIkRhdGEiOnsiVHJhbnNsYXRlZCI6InN5bnRoZXRpYyBhbnN3ZXIifX0="}`, `{"ok":true,"value":{"translation":"synthetic answer","valid":true}}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := c.Call(context.Background(), "aliyun_translation", []byte(tc.params))
			if err != nil || string(got) != tc.want {
				t.Fatalf("got %s, err=%v, want %s", got, err, tc.want)
			}
		})
	}
	badBase64, err := c.Call(context.Background(), "aliyun_translation", []byte(`{"operation":"parse","body_base64":"!"}`))
	if err != nil || string(badBase64) != `{"error":"invalid Aliyun response encoding","ok":false}` {
		t.Fatalf("bad base64 = %s, err=%v", badBase64, err)
	}
	unknown, err := c.Call(context.Background(), "aliyun_translation", []byte(`{"operation":"request","config":{"enabled":false},"text":"合成","source_language":"zh","target_language":"en","unknown":true}`))
	if err != nil || string(unknown) != `{"error":"invalid Aliyun translation request","ok":false}` {
		t.Fatalf("unknown field = %s, err=%v", unknown, err)
	}
}
