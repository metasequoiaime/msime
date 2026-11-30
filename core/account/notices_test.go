package account

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestNoticesFetchesCanonicalPlatformWithoutAuthorization(t *testing.T) {
	client, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.String() != "/v1/notices?channel=app&platform=harmony" {
			t.Errorf("request target = %s", r.URL.String())
		}
		if got := r.Header.Get("Authorization"); got != "" {
			t.Errorf("authorization = %q", got)
		}
		_, _ = io.WriteString(w, `{"items":[{"id":"new","title":"新版本","body":"**维护**通知","targets":["harmony"],"channels":["app"],"published_at":"2026-10-01T03:00:00Z"},{"id":"bad","title":"","body":"","published_at":""}]}`)
	})
	items, err := client.Notices(context.Background(), NoticeApp, "ohos")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].ID != "new" {
		t.Fatalf("items = %+v", items)
	}
}

func TestNoticesRejectsUnknownPlatformAndChannel(t *testing.T) {
	client, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) { t.Fatalf("request reached server: %s", r.URL) })
	for _, platform := range []string{"beos", ""} {
		if _, err := client.Notices(context.Background(), NoticeApp, platform); err != Invalid {
			t.Errorf("platform %q error = %v", platform, err)
		}
	}
	if _, err := client.Notices(context.Background(), NoticeChannel(0), strings.TrimSpace("windows")); err != Invalid {
		t.Errorf("channel error = %v", err)
	}
}
