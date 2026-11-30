package account

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

type googleGoldenInput struct {
	Op      string `json:"op"`
	URL     string `json:"url,omitempty"`
	Target  string `json:"target,omitempty"`
	Expires uint64 `json:"expires"`
	Method  string `json:"method,omitempty"`
	URI     string `json:"uri,omitempty"`
	State   string `json:"state,omitempty"`
}

type googleGolden struct {
	Format              int                          `json:"format"`
	SHA256              map[string]string            `json:"sha256"`
	NativeConfirmations map[string]map[string]string `json:"native_confirmations"`
	Inputs              []googleGoldenInput          `json:"inputs"`
	Output              []json.RawMessage            `json:"output"`
}

var googleGoldenSources = []string{"crates/client-services/src/account/google.rs", "crates/client-services/src/account/google_callback.html", "tools/netx-golden/account_google.rs"}

func googleGoldenCases() []googleGoldenInput {
	var rows []googleGoldenInput
	const target = "http://127.0.0.1:54321/callback"
	authorization := func(target, state string) string {
		return "https://accounts.google.com/o/oauth2/v2/auth?" + url.Values{"redirect_uri": {target}, "state": {state}}.Encode()
	}
	for _, expires := range []uint64{0, 1, 29, 30, 31, 300, 330, 331, 3600, math.MaxUint64} {
		rows = append(rows, googleGoldenInput{Op: "plan", URL: authorization(target, "synthetic-state"), Target: target, Expires: expires})
	}
	for _, other := range []string{target, "http://[::1]:54321/callback", "http://127.0.0.1:1024/callback", "http://127.0.0.1:65535/callback", "http://127.0.0.1:1023/callback", "http://127.0.0.1:65536/callback", "http://127.0.0.1:054321/callback", "http://localhost:54321/callback", target + "/", target + "?", "https://127.0.0.1:54321/callback"} {
		rows = append(rows, googleGoldenInput{Op: "plan", URL: authorization(other, "synthetic-state"), Target: other, Expires: 600})
	}
	for _, state := range []string{"", "synthetic-state", strings.Repeat("a", 512), strings.Repeat("a", 513), "a b", "a+b", "a/b", "\x00", "中文"} {
		rows = append(rows, googleGoldenInput{Op: "plan", URL: authorization(target, state), Target: target, Expires: 600})
	}
	base := authorization(target, "synthetic-state")
	for _, value := range []string{base + "#", base + "#fragment", base + "&state=other", base + "&redirect_uri=" + url.QueryEscape(target), strings.Replace(base, "accounts.google.com", "other.example", 1), strings.Replace(base, "accounts.google.com", "accounts.google.com:443", 1), strings.Replace(base, "accounts.google.com", "accounts.google.com:444", 1), strings.Replace(base, "https://", "HTTPS://", 1), strings.Replace(base, "/o/oauth2/v2/auth", "/other", 1), strings.Replace(base, "/o/oauth2/v2/auth", "/x/../o/oauth2/v2/auth", 1), base + "&padding=" + strings.Repeat("x", 4096), strings.Replace(base, "synthetic-state", "a%FFb", 1), strings.Replace(base, "synthetic-state", "a%2Bb", 1), strings.Replace(base, "synthetic-state", "a+b", 1), strings.Replace(base, "synthetic-state", "a%ZZb", 1), strings.Replace(base, "synthetic-state", "a;b", 1)} {
		rows = append(rows, googleGoldenInput{Op: "plan", URL: value, Target: target, Expires: 600})
	}
	for _, uri := range []string{"/favicon.ico", "/callback", "/callback?state=other&code=discarded", "/callback?state=synthetic-state&code=4%2F0Asynthetic", "/x/../callback?state=synthetic-state&code=code", "/callback?state=synthetic-state&error=access_denied", "/callback?state=synthetic-state&error=&code=code", "/callback?state=synthetic-state&error=a&error=b", "/callback?state=synthetic-state&code=", "/callback?state=synthetic-state&code=a&code=b", "/callback?state=synthetic-state&state=synthetic-state&code=code", "/callback?state=synthetic-state&code=a+b", "/callback?state=synthetic-state&code=a%2Bb", "/callback?state=synthetic-state&code=a%FFb", "/callback?state=synthetic-state&code=a%00b", "/callback?state=synthetic-state&code=a%ZZb", "/callback?state=synthetic-state&code=a;b", "/callback?state=synthetic-state&code=" + strings.Repeat("a", 2048), "/callback?state=synthetic-state&code=" + strings.Repeat("a", 2049), "//callback?state=synthetic-state&code=code"} {
		rows = append(rows, googleGoldenInput{Op: "reply", Method: "GET", URI: uri, State: "synthetic-state"})
	}
	rows = append(rows, googleGoldenInput{Op: "reply", Method: "POST", URI: "/callback?state=synthetic-state&code=code", State: "synthetic-state"})
	return rows
}

func TestGoogleFlowMatchesRecordedRust(t *testing.T) {
	data, err := os.ReadFile("testdata/google-flow.json")
	if err != nil {
		t.Fatal(err)
	}
	var golden googleGolden
	if err := json.Unmarshal(data, &golden); err != nil {
		t.Fatal(err)
	}
	if golden.Format != 1 || !reflect.DeepEqual(golden.Inputs, googleGoldenCases()) || len(golden.Output) != len(golden.Inputs) {
		t.Fatal("original Google corpus changed or incomplete")
	}
	for _, source := range googleGoldenSources {
		if accountFileHash(t, "../../"+source) != golden.SHA256[source] {
			t.Fatalf("original Google source changed: %s", source)
		}
	}
	for _, platform := range []string{"darwin", "linux"} {
		for _, artifact := range []string{"oracle", "services_rlib"} {
			if digest, err := hex.DecodeString(golden.NativeConfirmations[platform][artifact]); err != nil || len(digest) != sha256.Size {
				t.Fatal("missing Google native provenance")
			}
		}
	}
	for i, row := range golden.Inputs {
		t.Run(strconv.Itoa(i)+"-"+row.Op, func(t *testing.T) {
			if row.Op == "plan" {
				state, err := googleAuthorizationState(row.URL, row.Target)
				if !validGoogleLoopbackTarget(row.Target) {
					err = Unavailable
				}
				wait, windowErr := googleCallbackWindow(row.Expires, GoogleSignInTimeout)
				if err == nil {
					err = windowErr
				}
				var actual any = map[string]any{"state": state, "wait": uint64(wait / time.Second)}
				if err != nil {
					actual = map[string]any{"error": err.(Error).Code()}
				}
				encoded, _ := json.Marshal(actual)
				if !reflect.DeepEqual(goldenJSONValue(t, encoded), goldenJSONValue(t, golden.Output[i])) {
					t.Fatalf("Go: %s\nRust: %s", encoded, golden.Output[i])
				}
				return
			}
			var recorded struct {
				Outcome  json.RawMessage `json:"outcome"`
				Response string          `json:"response"`
			}
			if err := json.Unmarshal(golden.Output[i], &recorded); err != nil {
				t.Fatal(err)
			}
			request, err := http.ReadRequest(bufio.NewReader(strings.NewReader(row.Method + " " + row.URI + " HTTP/1.1\r\nHost: 127.0.0.1\r\n\r\n")))
			if err != nil {
				t.Fatal(err)
			}
			defer request.Body.Close()
			outcome := googleCallbackRequest(request, row.State)
			actual := map[string]any{"ignored": true}
			if outcome.code != "" {
				actual = map[string]any{"code": outcome.code}
			} else if outcome.err != nil {
				actual = map[string]any{"error": outcome.err.(Error).Code()}
			}
			encoded, _ := json.Marshal(actual)
			if !reflect.DeepEqual(goldenJSONValue(t, encoded), goldenJSONValue(t, recorded.Outcome)) {
				t.Fatalf("Go: %s\nRust: %s", encoded, recorded.Outcome)
			}
			response, err := http.ReadResponse(bufio.NewReader(strings.NewReader(recorded.Response)), request)
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			body, err := io.ReadAll(response.Body)
			if err != nil {
				t.Fatal(err)
			}
			status, html := googleCallbackPage(outcome)
			if status != response.StatusCode || html != string(body) || response.ContentLength != int64(len(html)) {
				t.Fatal("Google callback page differs from original bytes")
			}
			want := http.Header{"Content-Type": {"text/html; charset=utf-8"}, "Content-Length": {strconv.Itoa(len(html))}, "Cache-Control": {"no-store"}, "Referrer-Policy": {"no-referrer"}, "Content-Security-Policy": {"default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"}, "X-Content-Type-Options": {"nosniff"}}
			// ReadResponse 将 Connection: close 从 Header 移到 Close 字段。
			if !response.Close || !reflect.DeepEqual(response.Header, want) {
				t.Fatalf("Google callback headers differ: %v", response.Header)
			}
		})
	}
}

func TestRecordOriginalGoogleFlow(t *testing.T) {
	oracle, output, library := os.Getenv("MSIME_GOOGLE_ORACLE"), os.Getenv("MSIME_GOOGLE_OUTPUT"), os.Getenv("MSIME_GOOGLE_LIBRARY")
	if oracle == "" || output == "" || library == "" {
		t.Skip("explicit original Google oracle, library and output required")
	}
	golden := googleGolden{Format: 1, Inputs: googleGoldenCases(), SHA256: make(map[string]string)}
	input, err := json.Marshal(golden.Inputs)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, oracle)
	command.Stdin = bytes.NewReader(input)
	data, err := command.Output()
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &golden.Output); err != nil {
		t.Fatal(err)
	}
	if len(golden.Output) != len(golden.Inputs) {
		t.Fatal("incomplete Google recording")
	}
	for _, source := range googleGoldenSources {
		golden.SHA256[source] = accountFileHash(t, "../../"+source)
	}
	golden.NativeConfirmations = map[string]map[string]string{runtime.GOOS: {"oracle": accountFileHash(t, oracle), "services_rlib": accountFileHash(t, library)}}
	data, err = json.MarshalIndent(golden, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(output, append(data, '\n'), 0600); err != nil {
		t.Fatal(err)
	}
	t.Logf("recorded %d original Google cases", len(golden.Inputs))
}
