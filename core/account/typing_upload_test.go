package account

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestTypingStatisticsUploadRequestsUseAccountEndpoints(t *testing.T) {
	var requests []string
	client, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read request body: %v", err)
		}
		requests = append(requests, r.Method+" "+r.URL.Path+" "+r.Header.Get("Authorization")+" "+string(body))
		w.WriteHeader(http.StatusNoContent)
	})
	token := strings.Repeat("a", 64)
	if err := client.PutTypingStatistics(context.Background(), []byte(`{"device":"synthetic","platform":"macos","days":[]}`), token); err != nil {
		t.Fatalf("put typing statistics: %v", err)
	}
	if err := client.DeleteTypingStatistics(context.Background(), token); err != nil {
		t.Fatalf("delete typing statistics: %v", err)
	}
	if len(requests) != 2 || !strings.HasPrefix(requests[0], "PUT /v1/users/me/typing-statistics Bearer "+token+" {") || requests[1] != "DELETE /v1/users/me/typing-statistics Bearer "+token+" "+"" {
		t.Fatalf("requests = %#v", requests)
	}
}

func TestTypingStatisticsUploadRejectsInvalidCredentialsAndBodies(t *testing.T) {
	client, _ := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("invalid typing statistics request reached server")
	})
	if err := client.PutTypingStatistics(context.Background(), nil, strings.Repeat("a", 64)); err != Invalid {
		t.Fatalf("empty body error = %v", err)
	}
	if err := client.PutTypingStatistics(context.Background(), []byte("{}"), "short"); err != Invalid {
		t.Fatalf("invalid token error = %v", err)
	}
	if err := client.DeleteTypingStatistics(context.Background(), "short"); err != Invalid {
		t.Fatalf("invalid delete token error = %v", err)
	}
}
