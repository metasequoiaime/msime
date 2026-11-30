package account

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestQqLinkValidationAndParsing(t *testing.T) {
	if !ValidQqLinkCode("01234567") || ValidQqLinkCode("1234-567") || ValidQqLinkCode("１２３４５６７８") {
		t.Fatal("binding code validation mismatch")
	}
	if !ValidQqLinkID("9223372036854775807") || ValidQqLinkID("0") || ValidQqLinkID("01") || ValidQqLinkID("1a") {
		t.Fatal("binding id validation mismatch")
	}
	parsed, err := parseQqLinks([]byte(`{"links":[{"id":"12","created_at":"2026-10-17T08:00:00Z"},{"id":"x","created_at":"2026-10-17T08:00:00Z"},{"id":"13","created_at":"yesterday"}]}`))
	if err != nil || len(parsed.Links) != 1 || parsed.Links[0].ID != "12" {
		t.Fatalf("parsed links = %#v, err=%v", parsed, err)
	}
}

func TestQqLinkHTTPMethodsUseExpectedEndpoints(t *testing.T) {
	var requests []string
	client, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		requests = append(requests, r.Method+" "+r.URL.Path+" "+string(body))
		switch r.Method {
		case http.MethodGet:
			_, _ = io.WriteString(w, `{"links":[{"id":"12","created_at":"2026-10-17T08:00:00Z"}]}`)
		case http.MethodPost:
			_, _ = io.WriteString(w, `{"id":"13","created_at":"2026-10-17T08:01:00Z"}`)
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	})
	token := strings.Repeat("a", 64)
	links, err := client.QQLinks(context.Background(), token)
	if err != nil || len(links.Links) != 1 {
		t.Fatalf("list = %#v, err=%v", links, err)
	}
	if _, err := client.RedeemQqLink(context.Background(), "01234567", token); err != nil {
		t.Fatalf("redeem: %v", err)
	}
	if err := client.DeleteQqLink(context.Background(), "13", token); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if len(requests) != 3 || requests[0] != "GET /v1/users/me/qq-links " || requests[1] != "POST /v1/users/me/qq-links {\"code\":\"01234567\"}" || requests[2] != "DELETE /v1/users/me/qq-links/13 " {
		t.Fatalf("requests = %#v", requests)
	}
}
