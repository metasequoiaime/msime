package account

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

type protocolInput struct {
	Op       string  `json:"op"`
	Status   uint16  `json:"status"`
	Body     string  `json:"body"`
	Retry    *string `json:"retry,omitempty"`
	Agent    string  `json:"agent,omitempty"`
	Platform string  `json:"platform,omitempty"`
	Version  string  `json:"version,omitempty"`
	Device   *string `json:"device,omitempty"`
	System   *string `json:"system,omitempty"`
	Edition  string  `json:"edition,omitempty"`
}

type protocolGolden struct {
	Format              int                          `json:"format"`
	SHA256              map[string]string            `json:"sha256"`
	NativeConfirmations map[string]map[string]string `json:"native_confirmations"`
	Inputs              []protocolInput              `json:"inputs"`
	Output              []json.RawMessage            `json:"output"`
}

func protocolCases() []protocolInput {
	var cases []protocolInput
	for _, status := range []uint16{0, 99, 100, 200, 302, 400, 401, 403, 404, 409, 413, 422, 429, 500, 503, 999, 1000, 65535} {
		for _, code := range []string{"", "blocked_content", "screening_unavailable", "account_banned", "recent_login_required", "unsupported_email_domain", "identity_changed", "request_busy", "no_verified_email", "qq_link_code_not_found", "qq_link_limit", "feedback_too_large", "screenshot_too_large", "snapshot_too_large", "request_too_large", "server_busy", strings.Repeat("x", 64), strings.Repeat("x", 65)} {
			cases = append(cases, protocolInput{Op: "response", Status: status, Body: `{"error":{"code":"` + code + `"}}`})
		}
	}
	for _, body := range []string{"", "null", "{}", "[]", "true", `{"error":null}`, `{"error":{"code":null}}`, `{"error":{"code":1}}`, `{"error":{"code":"blocked_content","code":"account_banned"}}`, `{"error":{"code":"blocked_content"},"error":{"code":"account_banned"}}`, `{"extra":1,"extra":2,"error":{"code":"blocked_content"}}`, `[["blocked_content"]]`, `[["blocked_content",1]]`, `{"error":{"code":"blocked_content"}}true`, `{"error":{"code":"\ud800"}}`, `{"error":{"code":"\ud83d\ude00"}}`} {
		cases = append(cases, protocolInput{Op: "response", Status: 403, Body: body})
	}
	for _, retry := range []string{"", "0", "+12", "++1", "-0", "1_0", "1.0", "0x10", "１２", "18446744073709551615", "18446744073709551616", "\u0085\t42\u3000", "\ufeff1", "Wed, 21 Oct 2015 07:28:00 GMT", "0008"} {
		cases = append(cases, protocolInput{Op: "response", Status: 429, Body: `{}`, Retry: &retry})
	}
	for _, agent := range []string{DefaultUserAgent, "msime-ios/1", "msime-linux/1 ()", "msime-ios/1 ((a))", "msime-ios/1 (a) (b)", "msime-ios/1 (中文)", "msime-ios/1 (a\n)", "msime-web/1", "msime-ios/1 ", "msime-ios/" + strings.Repeat("1", 32), "msime-ios/" + strings.Repeat("1", 33), "msime-ios/1 (" + strings.Repeat("a", 242) + ")", "msime-ios/1 (" + strings.Repeat("a", 243) + ")"} {
		cases = append(cases, protocolInput{Op: "valid_agent", Agent: agent})
	}
	for _, platform := range []string{"android", "ios", "macos", "windows", "linux", "harmony", "web", "Android", ""} {
		for _, part := range []string{"", " Pixel (8); Pro ", "\u3000Pixel\u00a0Fold", "\x00\t a\nb\x7f ", strings.Repeat("中a", 100), strings.Repeat("x", 63) + " y"} {
			cases = append(cases, protocolInput{Op: "agent", Platform: platform, Version: " 1.0/beta+" + strings.Repeat("9", 40), Device: &part, System: &part, Edition: part})
		}
	}
	const id = "0f8fad5b-d9cb-469f-a165-70867728950e"
	for _, encodedID := range []string{`"` + id + `"`, `"` + strings.ToUpper(id) + `"`, `"{` + id + `}"`, `"urn:uuid:` + id + `"`, `"UrN:UuId:` + id + `"`, `"` + strings.ReplaceAll(id, "-", "") + `"`, `null`, `"bad"`, `" ` + id + `"`, `"urn:uuid:{` + id + `}"`, `0`, `{}`, `[]`, `[15,143,173,91,217,203,70,159,161,101,112,134,119,40,149,14]`, `[0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0]`} {
		cases = append(cases, protocolInput{Op: "native_session", Body: `{"tokens":` + syntheticTokensJSON() + `,"expires_at_unix_ms":1,"session_id":` + encodedID + `}`})
	}
	for _, body := range []string{
		`{"tokens":` + syntheticTokensJSON() + `,"expires_at_unix_ms":18446744073709551615}`,
		`{"tokens":` + syntheticTokensJSON() + `,"expires_at_unix_ms":1.0}`,
		`{"tokens":` + syntheticTokensJSON() + `,"expires_at_unix_ms":-0}`,
		`{"tokens":` + syntheticTokensJSON() + `,"expires_at_unix_ms":1,"expires_at_unix_ms":2}`,
		`{"tokens":` + strings.Replace(syntheticTokensJSON(), `"token_type":"Bearer"`, `"token_type":"bad","token_type":"Bearer"`, 1) + `,"expires_at_unix_ms":1}`,
		`[` + syntheticTokensJSON() + `,1]`,
		`[` + syntheticTokensJSON() + `,1,"` + id + `"]`,
		`[["a","b","Bearer",1,["id","name","date"]],1]`,
		`{"tokens":null,"expires_at_unix_ms":1}`,
		`{}`, `null`,
	} {
		cases = append(cases, protocolInput{Op: "native_session", Body: body})
	}
	return cases
}

func protocolResult(input protocolInput) any {
	switch input.Op {
	case "response":
		err := ErrorFromHTTPResponse(input.Status, []byte(input.Body))
		failure := FailureFromHTTPResponse(input.Status, []byte(input.Body), input.Retry)
		return map[string]any{"error": err.Error(), "code": err.Code(), "community": err.CommunityCode(), "message": err.ModerationMessage(), "failure": failure.Code(), "status": failure.Status, "server": failure.ServerCode, "retry": failure.RetryAfterSeconds, "network": failure.NetworkFailure, "unauthorized": failure.IsUnauthorized()}
	case "agent":
		value := func(p *string) string {
			if p == nil {
				return ""
			}
			return *p
		}
		agent, err := ClientAgent(input.Platform, input.Version, value(input.Device), value(input.System), input.Edition)
		if err != nil {
			return map[string]any{"error": err.(Error).Code()}
		}
		return map[string]any{"agent": agent}
	case "valid_agent":
		return map[string]any{"valid": ValidClientAgent(input.Agent)}
	case "native_session":
		session, err := decodeSessionAt([]byte(input.Body), 0)
		if err != nil {
			return map[string]any{"error": Storage.Code()}
		}
		data, err := encodeSession(NativeLayout, session)
		if err != nil {
			panic(err)
		}
		return map[string]any{"session": string(data)}
	}
	panic("unknown protocol operation")
}

func TestAccountProtocolMatchesRecordedRust(t *testing.T) {
	data, err := os.ReadFile("testdata/protocol.json")
	if err != nil {
		t.Fatal(err)
	}
	var golden protocolGolden
	if err := json.Unmarshal(data, &golden); err != nil {
		t.Fatal(err)
	}
	if golden.Format != 1 || !reflect.DeepEqual(golden.Inputs, protocolCases()) || len(golden.Output) != len(golden.Inputs) {
		t.Fatal("Rust account protocol corpus is incomplete or changed")
	}
	for _, platform := range []string{"linux", "darwin"} {
		for _, artifact := range []string{"oracle", "services_rlib"} {
			if digest, err := hex.DecodeString(golden.NativeConfirmations[platform][artifact]); err != nil || len(digest) != sha256.Size {
				t.Fatalf("missing native Rust provenance: %s %s", platform, artifact)
			}
		}
	}
	for _, source := range []string{"crates/client-services/src/account.rs", "crates/client-services/src/account/client.rs", "tools/netx-golden/account_protocol.rs"} {
		data, err := os.ReadFile("../../" + source)
		if err != nil {
			t.Fatal(err)
		}
		digest := sha256.Sum256(data)
		if golden.SHA256[source] != hex.EncodeToString(digest[:]) {
			t.Fatalf("original source changed: %s", source)
		}
	}
	for i, input := range golden.Inputs {
		t.Run(fmt.Sprintf("%03d-%s", i, input.Op), func(t *testing.T) {
			actual, err := json.Marshal(protocolResult(input))
			if err != nil {
				t.Fatal(err)
			}
			got, want := goldenJSONValue(t, actual), goldenJSONValue(t, golden.Output[i])
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("input: %+v\nGo: %s\nRust: %s", input, actual, golden.Output[i])
			}
		})
	}
}

func goldenJSONValue(t *testing.T, data []byte) any {
	t.Helper()
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		t.Fatal(err)
	}
	return value
}

func TestRecordLegacyAccountProtocol(t *testing.T) {
	oracle := os.Getenv("MSIME_ACCOUNT_PROTOCOL_ORACLE")
	output := os.Getenv("MSIME_ACCOUNT_PROTOCOL_OUTPUT")
	library := os.Getenv("MSIME_ACCOUNT_PROTOCOL_LIBRARY")
	if oracle == "" || output == "" || library == "" {
		t.Skip("explicit frozen Rust oracle, library and output required")
	}
	inputs := protocolCases()
	encoded, err := json.Marshal(inputs)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, oracle)
	command.Stdin = bytes.NewReader(encoded)
	var stderr bytes.Buffer
	command.Stderr = &stderr
	data, err := command.Output()
	if err != nil {
		t.Fatalf("Rust oracle: %v: %s", err, stderr.Bytes())
	}
	golden := protocolGolden{Format: 1, Inputs: inputs, SHA256: make(map[string]string)}
	if err := json.Unmarshal(data, &golden.Output); err != nil {
		t.Fatal(err)
	}
	for _, source := range []string{"crates/client-services/src/account.rs", "crates/client-services/src/account/client.rs", "tools/netx-golden/account_protocol.rs"} {
		data, err := os.ReadFile("../../" + source)
		if err != nil {
			t.Fatal(err)
		}
		digest := sha256.Sum256(data)
		golden.SHA256[source] = hex.EncodeToString(digest[:])
	}
	binary, err := os.ReadFile(oracle)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(binary)
	golden.SHA256["oracle"] = hex.EncodeToString(digest[:])
	file, err := os.Open(library)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		t.Fatal(err)
	}
	golden.NativeConfirmations = map[string]map[string]string{runtime.GOOS: {"oracle": golden.SHA256["oracle"], "services_rlib": hex.EncodeToString(hash.Sum(nil))}}
	data, err = json.MarshalIndent(golden, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(output, append(data, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Logf("recorded %d original Rust account cases", len(inputs))
}
