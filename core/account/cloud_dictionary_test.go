package account

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestCloudDictionaryBuildsAccountRequests(t *testing.T) {
	type want struct {
		method string
		path   string
		body   any
		accept string
	}
	cases := []struct {
		name   string
		action string
		want   want
	}{
		{"list", `{"operation":"list","kind":"pinyin","offset":2,"search":"ni hao"}`, want{"GET", "/v1/users/me/dictionaries/pinyin?q=ni%20hao&offset=2&limit=100", nil, "application/json"}},
		{"catalog", `{"operation":"catalog","kind":"pinyin","code":"n i","offset":3,"scheme":"shuangpin","profile":"xiaohe"}`, want{"GET", "/v1/users/me/dictionaries/pinyin/catalog?q=n%20i&offset=3&limit=100&scheme=shuangpin&profile=xiaohe", nil, "application/json"}},
		{"changes", `{"operation":"changes","after":4,"limit":10}`, want{"GET", "/v1/users/me/dictionary/changes?after=4&limit=10", nil, "application/json"}},
		{"add", `{"operation":"add","kind":"pinyin","code":"ni","word":"你","weight":10}`, want{"POST", "/v1/users/me/dictionaries/pinyin", map[string]any{"code": "ni", "word": "你", "weight": float64(10)}, "application/json"}},
		{"update", `{"operation":"update","kind":"pinyin","id":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","code":"ni","word":"你","weight":10,"revision":2}`, want{"PUT", "/v1/users/me/dictionaries/pinyin/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", map[string]any{"code": "ni", "word": "你", "weight": float64(10), "revision": float64(2)}, "application/json"}},
		{"delete", `{"operation":"delete","kind":"pinyin","id":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","revision":2}`, want{"DELETE", "/v1/users/me/dictionaries/pinyin/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", map[string]any{"revision": float64(2)}, "application/json"}},
		{"rank", `{"operation":"rank","text":"nih","kind":"pinyin","scheme":"shuangpin","profile":"xiaohe","limit":10,"code":"ni","word":"你","revision":2,"mode":"pin","linear_step":1,"trigger_count":1,"force_top":true}`, want{"POST", "/v1/users/me/dictionary/ranking", map[string]any{"revision": float64(2), "query": map[string]any{"text": "nih", "kind": "pinyin", "scheme": "shuangpin", "profile": "xiaohe", "limit": float64(10)}, "action": map[string]any{"code": "ni", "word": "你", "mode": "pin", "linear_step": float64(1), "trigger_count": float64(1), "force_top": true}}, "application/json"}},
		{"remove", `{"operation":"remove_candidate","text":"nih","kind":"pinyin","scheme":"shuangpin","profile":"xiaohe","limit":10,"code":"ni","word":"你","revision":2}`, want{"DELETE", "/v1/users/me/dictionary/candidates", map[string]any{"revision": float64(2), "query": map[string]any{"text": "nih", "kind": "pinyin", "scheme": "shuangpin", "profile": "xiaohe", "limit": float64(10)}, "code": "ni", "word": "你"}, "application/json"}},
		{"edit", `{"operation":"edit_catalog","kind":"pinyin","code":"ni","word":"你","revision":2}`, want{"POST", "/v1/users/me/dictionaries/pinyin/edit", map[string]any{"revision": float64(2), "previous": map[string]any{"code": "ni", "word": "你"}, "replacement": nil}, "application/json"}},
		{"import-hans", `{"operation":"import","kind":"pinyin","format":"hans","text":"你"}`, want{"POST", "/v1/users/me/dictionaries/pinyin/import-hans", map[string]any{"text": "你", "weight": float64(100000)}, "application/json"}},
		{"import", `{"operation":"import","kind":"pinyin","format":"standard","text":"ni\t你"}`, want{"POST", "/v1/users/me/dictionaries/pinyin/import", map[string]any{"text": "ni\t你", "format": "standard"}, "application/json"}},
		{"fixed-delete", `{"operation":"set_fixed_position","context":"ctx","code":"ni","word":"你","revision":2}`, want{"DELETE", "/v1/users/me/dictionary/positions", map[string]any{"context": "ctx", "code": "ni", "word": "你", "position": nil, "revision": float64(2)}, "application/json"}},
		{"fixed-delete-null", `{"operation":"set_fixed_position","context":"ctx","code":"ni","word":"你","position":null,"revision":2}`, want{"DELETE", "/v1/users/me/dictionary/positions", map[string]any{"context": "ctx", "code": "ni", "word": "你", "position": nil, "revision": float64(2)}, "application/json"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			client, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method != tc.want.method || r.URL.RequestURI() != tc.want.path || r.Header.Get("Accept") != tc.want.accept || r.Header.Get("Authorization") != "Bearer synthetic-token" {
					t.Errorf("request = %s %s, accept=%q auth=%q", r.Method, r.URL.RequestURI(), r.Header.Get("Accept"), r.Header.Get("Authorization"))
				}
				data, _ := io.ReadAll(r.Body)
				if tc.want.body == nil {
					if len(data) != 0 {
						t.Errorf("unexpected body %q", data)
					}
				} else {
					var got any
					if err := json.Unmarshal(data, &got); err != nil {
						t.Errorf("body is not JSON: %v", err)
					} else if !jsonValueEqual(got, tc.want.body) {
						t.Errorf("body = %#v, want %#v", got, tc.want.body)
					}
				}
				_, _ = io.WriteString(w, `{}`)
			})
			if _, err := client.CloudDictionary(context.Background(), []byte(tc.action), "synthetic-token"); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestCloudDictionaryExportUsesTextPolicy(t *testing.T) {
	client, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.RequestURI() != "/v1/users/me/dictionaries/pinyin/export?format=windows" || r.Header.Get("Accept") != "text/plain" {
			t.Errorf("request = %s %s accept=%q", r.Method, r.URL.RequestURI(), r.Header.Get("Accept"))
		}
		if body, _ := io.ReadAll(r.Body); len(body) != 0 {
			t.Errorf("unexpected body %q", body)
		}
		_, _ = io.WriteString(w, "ni\t你\n")
	})
	got, err := client.CloudDictionary(context.Background(), []byte(`{"operation":"export","kind":"pinyin","format":"windows"}`), "synthetic-token")
	if err != nil || string(got) != "ni\t你\n" {
		t.Fatalf("export = %q, %v", got, err)
	}
}

func TestCloudDictionaryRejectsInvalidTokenBeforeNetwork(t *testing.T) {
	client, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) { t.Error("invalid request reached server") })
	_, err := client.CloudDictionary(context.Background(), []byte(`{"operation":"list","kind":"pinyin","offset":0,"search":""}`), strings.Repeat(" ", 3))
	var failure Failure
	if !errors.As(err, &failure) || failure.Err != Invalid {
		t.Fatalf("invalid token = %v", err)
	}
}

func jsonValueEqual(a, b any) bool {
	left, _ := json.Marshal(a)
	right, _ := json.Marshal(b)
	return string(left) == string(right)
}
