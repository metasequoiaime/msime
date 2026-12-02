package svc

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

type resourcePackUnknownRustRecorder struct {
	calls int
}

func (r *resourcePackUnknownRustRecorder) Call(context.Context, string, []byte) ([]byte, error) {
	r.calls++
	return []byte(`{"ok":true,"value":{"owner":"rust"}}`), nil
}

func TestResourcePackHandlersRejectUnknownIDsWithoutRust(t *testing.T) {
	for _, test := range []struct {
		name string
		call func(*resourcePackUnknownRustRecorder) []byte
	}{
		{name: "install", call: func(rust *resourcePackUnknownRustRecorder) []byte {
			return resourcePackInstall(&Request{Ctx: context.Background(), Method: "resource_pack_install", Params: []byte(`{"state_root":"/state","pack":"unknown"}`)}, &Deps{Rust: rust})
		}},
		{name: "remove", call: func(rust *resourcePackUnknownRustRecorder) []byte {
			return resourcePackRemove(&Request{Ctx: context.Background(), Method: "resource_pack_remove", Params: []byte(`{"state_root":"/state","pack":"unknown"}`)}, rust)
		}},
		{name: "adopt", call: func(rust *resourcePackUnknownRustRecorder) []byte {
			return resourcePackAdopt(&Request{Ctx: context.Background(), Method: "resource_pack_adopt", Params: []byte(`{"state_root":"/state","pack":"unknown","source":"/source"}`)}, rust)
		}},
		{name: "verify", call: func(rust *resourcePackUnknownRustRecorder) []byte {
			return resourcePackVerify(&Request{Ctx: context.Background(), Method: "resource_pack_verify", Params: []byte(`{"state_root":"/state","pack":"unknown"}`)}, rust)
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			rust := &resourcePackUnknownRustRecorder{}
			if got := string(test.call(rust)); got != `{"error":"resource_pack_unknown","ok":false}` {
				t.Fatalf("response = %s", got)
			}
			if rust.calls != 0 {
				t.Fatalf("Rust calls = %d, want 0", rust.calls)
			}
		})
	}
}

func TestResourcePackVerifyVoiceRuntimeUsesGoVerification(t *testing.T) {
	rust := &resourcePackUnknownRustRecorder{}
	raw := resourcePackVerify(&Request{Ctx: context.Background(), Method: "resource_pack_verify", Params: []byte(`{"state_root":"/synthetic","pack":"voice-runtime"}`)}, rust)
	if string(raw) != `{"error":"local_model_invalid_root","ok":false}` || rust.calls != 0 {
		t.Fatalf("response=%s, Rust calls=%d", raw, rust.calls)
	}
}

func TestResourcePackRemoveVoiceRuntimeUsesGo(t *testing.T) {
	state := t.TempDir()
	rust := &resourcePackUnknownRustRecorder{}
	raw := resourcePackRemove(&Request{Ctx: context.Background(), Method: "resource_pack_remove", Params: []byte(`{"state_root":"` + state + `","pack":"voice-runtime"}`)}, rust)
	if string(raw) != `{"ok":true,"value":{"removed":false}}` || rust.calls != 0 {
		t.Fatalf("response=%s, Rust calls=%d", raw, rust.calls)
	}
}

func TestResourcePackAdoptVoiceRuntimeUsesGo(t *testing.T) {
	state := t.TempDir()
	source := t.TempDir()
	rust := &resourcePackUnknownRustRecorder{}
	raw := resourcePackAdopt(&Request{Ctx: context.Background(), Method: "resource_pack_adopt", Params: []byte(`{"state_root":"` + state + `","pack":"voice-runtime","source":"` + source + `"}`)}, rust)
	if !strings.Contains(string(raw), "local_model_import_missing") || rust.calls != 0 {
		t.Fatalf("response=%s, Rust calls=%d", raw, rust.calls)
	}
}

func TestResourcePackHandlersUseGoForGrammarResourceSets(t *testing.T) {
	state := t.TempDir()
	source := t.TempDir()
	for _, test := range []struct {
		name string
		call func(*resourcePackUnknownRustRecorder) []byte
	}{
		{name: "install", call: func(rust *resourcePackUnknownRustRecorder) []byte {
			return resourcePackInstall(&Request{Ctx: context.Background(), Method: "resource_pack_install", Params: []byte(`{"state_root":"` + state + `","pack":"grammar-model-wanxiang","files":["` + filepath.Join(source, "missing") + `"]}`)}, &Deps{Rust: rust})
		}},
		{name: "remove", call: func(rust *resourcePackUnknownRustRecorder) []byte {
			return resourcePackRemove(&Request{Ctx: context.Background(), Method: "resource_pack_remove", Params: []byte(`{"state_root":"` + state + `","pack":"grammar-model-wanxiang"}`)}, rust)
		}},
		{name: "adopt", call: func(rust *resourcePackUnknownRustRecorder) []byte {
			return resourcePackAdopt(&Request{Ctx: context.Background(), Method: "resource_pack_adopt", Params: []byte(`{"state_root":"` + state + `","pack":"grammar-model-wanxiang","source":"` + source + `"}`)}, rust)
		}},
		{name: "verify", call: func(rust *resourcePackUnknownRustRecorder) []byte {
			return resourcePackVerify(&Request{Ctx: context.Background(), Method: "resource_pack_verify", Params: []byte(`{"state_root":"` + state + `","pack":"grammar-model-wanxiang"}`)}, rust)
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			rust := &resourcePackUnknownRustRecorder{}
			got := string(test.call(rust))
			if rust.calls != 0 {
				t.Fatalf("Rust calls = %d, response = %s", rust.calls, got)
			}
			want := map[string]string{
				"install": `{"error":"local_model_import_missing: wanxiang-lts-zh-hans.gram","ok":false}`,
				"remove":  `{"ok":true,"value":{"removed":false}}`,
				"adopt":   `{"error":"local_model_io: local_model_import_missing: wanxiang-lts-zh-hans.gram","ok":false}`,
				"verify":  `{"error":"local_model_invalid_root","ok":false}`,
			}[test.name]
			if got != want {
				t.Fatalf("response = %s, want %s", got, want)
			}
		})
	}
}

func TestResourcePackInstallVoiceArchiveUsesGoForLocalFileImport(t *testing.T) {
	runtime := &resourcePackUnknownRustRecorder{}
	raw := resourcePackInstall(&Request{Ctx: context.Background(), Method: "resource_pack_install", Params: []byte(`{"state_root":"/synthetic","pack":"voice-runtime","files":["/synthetic/runtime.aar"]}`)}, &Deps{Rust: runtime})
	if !strings.Contains(string(raw), "local_model_import_missing") || runtime.calls != 0 {
		t.Fatalf("response=%s, Rust calls=%d", raw, runtime.calls)
	}
}

func TestResourcePackInstallOCRUsesGoForLocalFileImport(t *testing.T) {
	rust := &resourcePackUnknownRustRecorder{}
	state := t.TempDir()
	raw := resourcePackInstall(&Request{Ctx: context.Background(), Method: "resource_pack_install", Params: []byte(`{"state_root":"` + state + `","pack":"ocr-module-android","files":["` + filepath.Join(state, "ocr.apk") + `"]}`)}, &Deps{Rust: rust})
	if !strings.Contains(string(raw), "local_model_import_missing") || rust.calls != 0 {
		t.Fatalf("response=%s, Rust calls=%d", raw, rust.calls)
	}
}

func TestResourcePackInstallOCRUsesGoForNetworkDependency(t *testing.T) {
	rust := &resourcePackUnknownRustRecorder{}
	state := t.TempDir()
	raw := resourcePackInstall(&Request{Ctx: context.Background(), Method: "resource_pack_install", Params: []byte(`{"state_root":"` + state + `","pack":"ocr-module-android"}`)}, &Deps{Rust: rust})
	if string(raw) != `{"error":"local_model_network: network unavailable","ok":false}` || rust.calls != 0 {
		t.Fatalf("response=%s, Rust calls=%d", raw, rust.calls)
	}
}
