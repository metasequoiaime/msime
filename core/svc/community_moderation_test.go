package svc

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"msime/core/base/sjson"
	"msime/core/netx"
	"msime/core/wire"
)

func TestCommunityModerationBuildsReportsAndReasons(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	communityModerationRegister(c, nil)

	reasons, err := c.Call(context.Background(), "community_moderation", []byte(`{"operation":"reasons"}`))
	if err != nil || string(reasons) != `{"ok":true,"value":["侵权/抄袭","色情低俗","违法违规","垃圾广告","恶意插件","其他"]}` {
		t.Fatalf("reasons = %s, err=%v", reasons, err)
	}
	report, err := c.Call(context.Background(), "community_moderation", []byte(`{"operation":"report","kind":"candidate-skins","item_id":"10000000-0000-4000-8000-000000000001","reason":"垃圾广告","detail":"  synthetic report  "}`))
	if err != nil || string(report) != `{"ok":true,"value":{"body":{"detail":"synthetic report","item_id":"10000000-0000-4000-8000-000000000001","kind":"candidate-skins","reason":"垃圾广告"},"method":"POST","path":"/v1/community/reports"}}` {
		t.Fatalf("report = %s, err=%v", report, err)
	}
}

func TestCommunityModerationRejectsInvalidReports(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	communityModerationRegister(c, nil)

	for _, params := range []string{
		`{"operation":"report","kind":"skins","item_id":"not-a-uuid","reason":"其他"}`,
		`{"operation":"report","kind":"skins","item_id":"00000000-0000-0000-0000-000000000000","reason":"其他"}`,
		`{"operation":"report","kind":"skins","item_id":"10000000-0000-4000-8000-000000000001","reason":"不喜欢"}`,
		`{"operation":"report","kind":"skins","item_id":"10000000-0000-4000-8000-000000000001","reason":"其他","detail":"` + strings.Repeat("x", 1001) + `"}`,
	} {
		raw, err := c.Call(context.Background(), "community_moderation", []byte(params))
		if err != nil || string(raw) != `{"error":"community_invalid","ok":false}` {
			t.Fatalf("invalid report = %s, err=%v", raw, err)
		}
	}
}

func TestCommunityModerationMapsServerErrors(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	communityModerationRegister(c, nil)

	for _, test := range []struct {
		name string
		body string
		want string
	}{
		{"blocked", `{"error":{"code":"blocked_content"}}`, `{"ok":true,"value":{"code":"account_blocked_content","message":"内容包含不允许发布的词语，请修改后再提交","retry":false}}`},
		{"screening", `{"error":{"code":"screening_unavailable"}}`, `{"ok":true,"value":{"code":"account_screening_unavailable","message":"审核服务暂时不可用，请稍后重试","retry":true}}`},
		{"not found", `{"error":{"code":"not_found"}}`, `{"ok":true,"value":{"code":"account_unavailable","message":null,"retry":false}}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			params := []byte(`{"operation":"error","status":404,"body":` + quoteJSON(test.body) + `}`)
			if test.name == "blocked" {
				params = []byte(`{"operation":"error","status":422,"body":` + quoteJSON(test.body) + `}`)
			} else if test.name == "screening" {
				params = []byte(`{"operation":"error","status":503,"body":` + quoteJSON(test.body) + `}`)
			}
			raw, err := c.Call(context.Background(), "community_moderation", params)
			if err != nil || string(raw) != test.want {
				t.Fatalf("error = %s, err=%v", raw, err)
			}
		})
	}
}

func TestCommunityModerationRemoteUsesGoValidationAndAuthentication(t *testing.T) {
	network := netx.NewService(netx.Options{})
	defer network.Close()
	core := wire.New(wire.Options{})
	defer core.Close()
	rustRouteBoundariesRegister(core, &Deps{Rust: skinResourcesRustMustNotRun{}, Network: network})

	directory := t.TempDir()
	id := "10000000-0000-4000-8000-000000000001"
	for _, tc := range []struct {
		action map[string]any
		code   string
	}{
		{map[string]any{"operation": "report", "kind": "skins", "id": id, "reason": "其他"}, "community_unauthorized"},
		{map[string]any{"operation": "report", "kind": "skins", "id": id, "reason": "无效"}, "community_invalid"},
		{map[string]any{"operation": "report", "kind": "skins", "id": id, "reason": "其他", "detail": false}, "community_invalid"},
		{map[string]any{"operation": "block", "kind": "candidate-skins", "id": id}, "community_unauthorized"},
		{map[string]any{"operation": "block", "kind": "unknown", "id": id}, "community_invalid"},
		{map[string]any{"operation": "block_list"}, "community_unauthorized"},
		{map[string]any{"operation": "block_list", "id": id}, "community_invalid"},
		{map[string]any{"operation": "unblock", "id": id}, "community_unauthorized"},
		{map[string]any{"operation": "unblock", "id": "malformed"}, "community_invalid"},
	} {
		payload, err := sjson.Marshal(map[string]any{"directory": directory, "action": tc.action})
		if err != nil {
			t.Fatal(err)
		}
		value, err := core.Call(context.Background(), "community", payload)
		if err != nil || string(value) != string(Err(tc.code, nil)) {
			t.Fatalf("community %v: %s, err=%v", tc.action, value, err)
		}
	}
}

func quoteJSON(value string) string {
	return strconv.Quote(value)
}
