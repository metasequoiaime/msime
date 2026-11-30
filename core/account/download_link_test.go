package account

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestDownloadLinkUsesAccountEndpoint(t *testing.T) {
	client, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if r.Method != http.MethodPost || r.URL.Path != "/v1/users/me/download-link" || string(body) != `{"platform":"windows"}` {
			t.Fatalf("request = %s %s %s", r.Method, r.URL.Path, body)
		}
		_, _ = io.WriteString(w, `{"sent_to":"s***@example.test"}`)
	})
	link, err := client.DownloadLink(context.Background(), "windows", strings.Repeat("a", 64))
	if err != nil || link.SentTo == nil || *link.SentTo != "s***@example.test" {
		t.Fatalf("link=%+v err=%v", link, err)
	}
}

func TestDownloadLinkRejectsInvalidPlatformAndToken(t *testing.T) {
	client, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("invalid download link request reached server")
	})
	if _, err := client.DownloadLink(context.Background(), "unknown", strings.Repeat("a", 64)); err == nil {
		t.Fatal("invalid platform was accepted")
	}
	if _, err := client.DownloadLink(context.Background(), "windows", "short"); err == nil {
		t.Fatal("invalid token was accepted")
	}
}
