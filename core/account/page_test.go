package account

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"os"
	"os/exec"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"msime/core/base/serde"
	"msime/core/base/sjson"
)

type pageGoldenInput struct {
	Op    string          `json:"op"`
	Name  string          `json:"name,omitempty"`
	ID    string          `json:"id,omitempty"`
	Value json.RawMessage `json:"value,omitempty"`
}

type pageGolden struct {
	Format              int                          `json:"format"`
	SHA256              map[string]string            `json:"sha256"`
	NativeConfirmations map[string]map[string]string `json:"native_confirmations"`
	Inputs              []pageGoldenInput            `json:"inputs"`
	Output              []json.RawMessage            `json:"output"`
}

var pageGoldenSources = []string{"crates/client-services/src/account/page.rs", "crates/client-services/src/account/name.rs", "crates/client-services/src/account/avatar.rs", "tools/netx-golden/account_page.rs"}

func pageCases() []pageGoldenInput {
	var rows []pageGoldenInput
	for _, name := range []string{"", " \ufeff\u3000", "  合成昵称  ", "\u0085", "first\nsecond", strings.Repeat("中", 64), strings.Repeat("中", 65), "😀合成", "\ufeff合成昵称\ufeff"} {
		for _, id := range []string{"abcdef123", "äéa中😀bXYZ", ""} {
			rows = append(rows, pageGoldenInput{Op: "name", Name: name, ID: id})
		}
	}
	user := func(name, avatar string) *User {
		value := User{ID: "abc123synthetic", DisplayName: name, CreatedAt: "synthetic-date"}
		if avatar != "" {
			value.AvatarURL = &avatar
		}
		return &value
	}
	add := func(op string, value any) {
		raw, err := sjson.Marshal(value)
		if err != nil {
			panic(err)
		}
		rows = append(rows, pageGoldenInput{Op: op, Value: raw})
	}
	add("status", nil)
	empty := ""
	emptyUser := user("合成昵称", "")
	emptyUser.Email = &empty
	add("user", emptyUser)
	add("status", emptyUser)
	for _, avatar := range []string{"", "https://media.msime.app/a", "https://lh3.googleusercontent.com/a", "https://other.example/a"} {
		value := user("\ufeff ", avatar)
		email := "person@example.test"
		value.Email = &email
		add("user", value)
		add("status", value)
		add("profile", Profile{User: *value, Identities: []ProfileIdentity{{Provider: "email", Subject: "synthetic"}, {Provider: "email", Subject: "duplicate"}, {Provider: "google", Subject: "synthetic"}, {Provider: "future-provider", Subject: "synthetic"}}})
	}
	add("profile", Profile{User: *user("合成昵称", ""), Identities: []ProfileIdentity{}})
	for _, providers := range []map[string]bool{{}, {"email": true, "sms": true}, {"phone": false, "sms": true, "apple": false, "google": true, "huawei": true, "apple_web": true}, {"unknown": true}} {
		add("providers", providers)
		add("providers_without_apple", providers)
	}
	secret := "synthetic-secret"
	add("challenge", Challenge{ChallengeID: "synthetic-challenge", ExpiresIn: math.MaxUint64, Nonce: &secret, AuthorizationURL: &secret})
	return rows
}

func pageResult(t *testing.T, row pageGoldenInput) any {
	t.Helper()
	decode := func(value any) {
		t.Helper()
		if err := serde.Parse(row.Value, value); err != nil {
			t.Fatal(err)
		}
	}
	switch row.Op {
	case "name":
		return PresentName(row.Name, row.ID)
	case "user":
		var v User
		decode(&v)
		return UserForPage(v)
	case "status":
		var v *User
		decode(&v)
		return StatusForPage(v)
	case "profile":
		var v Profile
		decode(&v)
		return ProfileForPage(v)
	case "providers", "providers_without_apple":
		var v map[string]bool
		decode(&v)
		if row.Op == "providers" {
			return ProvidersForPage(v)
		}
		return ProvidersWithoutAppleForPage(v)
	case "challenge":
		var v Challenge
		decode(&v)
		return ChallengeForPage(v)
	default:
		panic("unknown page operation")
	}
}

func TestAccountPageMatchesRecordedRust(t *testing.T) {
	data, err := os.ReadFile("testdata/page.json")
	if err != nil {
		t.Fatal(err)
	}
	var golden pageGolden
	if err := json.Unmarshal(data, &golden); err != nil {
		t.Fatal(err)
	}
	inputs, _ := json.Marshal(golden.Inputs)
	expectedInputs, _ := json.Marshal(pageCases())
	if golden.Format != 1 || !reflect.DeepEqual(goldenJSONValue(t, inputs), goldenJSONValue(t, expectedInputs)) || len(golden.Output) != len(golden.Inputs) {
		t.Fatal("original account page corpus changed or incomplete")
	}
	for _, source := range pageGoldenSources {
		if accountFileHash(t, "../../"+source) != golden.SHA256[source] {
			t.Fatal("original page source changed", source)
		}
	}
	for _, platform := range []string{"darwin", "linux"} {
		for _, artifact := range []string{"oracle", "services_rlib"} {
			if digest, err := hex.DecodeString(golden.NativeConfirmations[platform][artifact]); err != nil || len(digest) != sha256.Size {
				t.Fatal("missing native account page provenance")
			}
		}
	}
	for i, row := range golden.Inputs {
		encoded, err := sjson.Marshal(pageResult(t, row))
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(goldenJSONValue(t, encoded), goldenJSONValue(t, golden.Output[i])) {
			t.Fatalf("page case %d (%s)\nGo: %s\nRust: %s", i, row.Op, encoded, golden.Output[i])
		}
	}
}

func TestRecordOriginalAccountPage(t *testing.T) {
	oracle, output, library := os.Getenv("MSIME_PAGE_ORACLE"), os.Getenv("MSIME_PAGE_OUTPUT"), os.Getenv("MSIME_PAGE_LIBRARY")
	if oracle == "" || output == "" || library == "" {
		t.Skip("explicit original page oracle, library and output required")
	}
	golden := pageGolden{Format: 1, SHA256: make(map[string]string), Inputs: pageCases()}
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
		t.Fatal("incomplete original account page recording")
	}
	for i, row := range golden.Inputs {
		actual, err := sjson.Marshal(pageResult(t, row))
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(goldenJSONValue(t, actual), goldenJSONValue(t, golden.Output[i])) {
			t.Fatalf("page case %d (%s)\nGo: %s\nRust: %s", i, row.Op, actual, golden.Output[i])
		}
	}
	for _, source := range pageGoldenSources {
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
	t.Logf("recorded %d original account page cases", len(golden.Inputs))
}

func TestAccountPageUserDoesNotAliasInputOrExposeCredentials(t *testing.T) {
	email, avatar := "person@example.test", "https://media.msime.app/synthetic"
	user := User{ID: "synthetic", Email: &email, AvatarURL: &avatar}
	page := UserForPage(user)
	email = "changed@example.test"
	avatar = "https://other.example/a"
	if *page.Email != "person@example.test" || *page.AvatarURL != "https://media.msime.app/synthetic" || !page.AvatarUploaded {
		t.Fatal("page user aliases caller-owned fields")
	}
	secret := "synthetic-sensitive-field"
	encoded, err := sjson.Marshal(ChallengeForPage(Challenge{ChallengeID: "synthetic", ExpiresIn: 1, Nonce: &secret, AuthorizationURL: &secret}))
	if err != nil || strings.Contains(string(encoded), secret) || string(encoded) != `{"challengeId":"synthetic","expiresIn":1}` {
		t.Fatal("page challenge leaked authentication metadata", err)
	}
}
