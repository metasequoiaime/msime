package svc

import (
	"context"
	"os"
	"slices"
	"testing"

	"msime/core/base/sjson"
)

func TestResourcePackInstallFallsBackWhenNetworkOwnerIsMissing(t *testing.T) {
	request := []byte(`{"state_root":"/state","pack":"wubi"}`)
	raw := resourcePackInstall(&Request{Ctx: context.Background(), Method: "resource_pack_install", Params: request}, &Deps{Rust: resourcePackInstallTestRust{}})
	if string(raw) != `{"ok":true,"value":{"owner":"rust"}}` {
		t.Fatalf("fallback = %s", raw)
	}
}

func TestResourcePackDownloadURLsTryMirrorsBeforeOriginal(t *testing.T) {
	got := resourcePackDownloadURLs([]string{"https://one.synthetic/", "https://two.synthetic"}, "https://origin.synthetic/model")
	want := []string{"https://one.synthetic/https://origin.synthetic/model", "https://two.synthetic/https://origin.synthetic/model", "https://origin.synthetic/model"}
	if !slices.Equal(got, want) {
		t.Fatalf("URLs = %#v, want %#v", got, want)
	}
}

func TestResourcePackInstallLocalImportReportsMissingFile(t *testing.T) {
	state := t.TempDir()
	missing := filepathJoinForTest(t)
	request := resourcePackInstallRequest{StateRoot: state, Pack: "wubi", Files: []string{missing}}
	params, err := sjson.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	raw := resourcePackInstall(&Request{Ctx: context.Background(), Method: "resource_pack_install", Params: params}, &Deps{})
	if string(raw) != `{"error":"local_model_import_missing: msime-wubi.db","ok":false}` {
		t.Fatalf("missing import = %s", raw)
	}
}

type resourcePackInstallTestRust struct{}

func (resourcePackInstallTestRust) Call(context.Context, string, []byte) ([]byte, error) {
	return []byte(`{"ok":true,"value":{"owner":"rust"}}`), nil
}

func filepathJoinForTest(t *testing.T) string {
	t.Helper()
	path := t.TempDir() + "/not-downloaded"
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("fixture unexpectedly exists")
	}
	return path
}
