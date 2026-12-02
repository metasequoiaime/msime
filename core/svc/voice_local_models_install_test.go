package svc

import (
	"context"
	"io"
	"testing"

	"msime/core/base/sjson"
	"msime/core/providers/voice"
	"msime/core/wire"
)

func TestVoiceLocalModelInstallReportsNetworkUnavailableWithoutRust(t *testing.T) {
	params, err := sjson.Marshal(map[string]any{"root": t.TempDir(), "id": "x-asr-zh-en-streaming", "mirror": ""})
	if err != nil {
		t.Fatal(err)
	}
	fallback := &voiceLocalModelInstallRustRecorder{}
	raw := voiceLocalModelInstall(&Request{Ctx: context.Background(), Method: "voice_local_model_install", Params: params}, &Deps{Rust: fallback})
	if string(raw) != `{"error":"local_model_network: network unavailable","ok":false}` || fallback.calls != 0 {
		t.Fatalf("network install = %s, calls=%d", raw, fallback.calls)
	}
}

func TestVoiceLocalModelDownloadUsesValidatedMirrorPrefix(t *testing.T) {
	if got := voiceLocalModelMirroredURL("https://mirror.synthetic/", "https://origin.synthetic/model.tar.bz2"); got != "https://mirror.synthetic/https://origin.synthetic/model.tar.bz2" {
		t.Fatalf("mirrored URL = %q", got)
	}
	if got := voiceLocalModelMirroredURL("", "https://origin.synthetic/model.tar.bz2"); got != "https://origin.synthetic/model.tar.bz2" {
		t.Fatalf("original URL = %q", got)
	}
}

func TestVoiceLocalModelInstallRejectsInvalidMirrorBeforeRustFallback(t *testing.T) {
	params, err := sjson.Marshal(map[string]any{"root": t.TempDir(), "id": "x-asr-zh-en-streaming", "mirror": "http://mirror.synthetic"})
	if err != nil {
		t.Fatal(err)
	}
	raw := voiceLocalModelInstall(&Request{Ctx: context.Background(), Method: "voice_local_model_install", Params: params}, &Deps{Rust: voiceLocalModelInstallTestRust{}})
	if string(raw) != `{"error":"local_model_invalid_mirror","ok":false}` {
		t.Fatalf("invalid mirror = %s", raw)
	}
}

func TestVoiceLocalModelInstallUsesGoForLocalFiles(t *testing.T) {
	params, err := sjson.Marshal(map[string]any{"root": t.TempDir(), "id": "x-asr-zh-en-streaming", "files": []string{t.TempDir() + "/missing"}})
	if err != nil {
		t.Fatal(err)
	}
	raw := voiceLocalModelInstall(&Request{Ctx: context.Background(), Method: "voice_local_model_install", Params: params}, &Deps{})
	envelope, err := wire.ParseEnvelope(raw)
	if err != nil || envelope.OK || envelope.Err == nil || envelope.Err.Code != "local_model_import_missing: sherpa-onnx-x-asr-480ms-streaming-zipformer-transducer-zh-en-punct-int8-2026-06-05.tar.bz2" {
		t.Fatalf("local import = %s, err=%v", raw, err)
	}
}

func TestVoiceLocalModelInstallTreatsEmptyFilesAsLocalImport(t *testing.T) {
	params, err := sjson.Marshal(map[string]any{"root": t.TempDir(), "id": "x-asr-zh-en-streaming", "files": []string{}})
	if err != nil {
		t.Fatal(err)
	}
	raw := voiceLocalModelInstall(&Request{Ctx: context.Background(), Method: "voice_local_model_install", Params: params}, &Deps{})
	envelope, err := wire.ParseEnvelope(raw)
	if err != nil || envelope.OK || envelope.Err == nil || envelope.Err.Code != "local_model_import_missing: sherpa-onnx-x-asr-480ms-streaming-zipformer-transducer-zh-en-punct-int8-2026-06-05.tar.bz2" {
		t.Fatalf("empty local import = %s, err=%v", raw, err)
	}
}

func TestVoiceLocalModelCancelReturnsGoStateWithoutRust(t *testing.T) {
	raw := voiceLocalModelCancel(&Request{Ctx: context.Background(), Method: "voice_local_model_cancel", Params: []byte(`null`)}, nil)
	if string(raw) != `{"ok":true,"value":false}` {
		t.Fatalf("cancel = %s", raw)
	}
}

func TestVoiceLocalModelCancelDoesNotReplayAGoTaskInRust(t *testing.T) {
	started := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		_, err := voice.ImportLocalModelFromNetwork(context.Background(), t.TempDir(), "x-asr-zh-en-streaming", func(ctx context.Context, _ string) (io.ReadCloser, error) {
			close(started)
			<-ctx.Done()
			return nil, ctx.Err()
		}, nil)
		done <- err
	}()
	<-started
	rust := &voiceLocalModelInstallRustRecorder{}
	raw := voiceLocalModelCancel(&Request{Ctx: context.Background(), Method: "voice_local_model_cancel", Params: []byte(`{"id":"x-asr-zh-en-streaming"}`)}, rust)
	if string(raw) != `{"ok":true,"value":true}` || rust.calls != 0 {
		t.Fatalf("cancel = %s, Rust calls = %d", raw, rust.calls)
	}
	if err := <-done; err != voice.ErrLocalModelCancelled {
		t.Fatalf("network task error = %v", err)
	}
}

type voiceLocalModelInstallTestRust struct{}

type voiceLocalModelInstallRustRecorder struct{ calls int }

func (r *voiceLocalModelInstallRustRecorder) Call(context.Context, string, []byte) ([]byte, error) {
	r.calls++
	return []byte(`{"ok":true,"value":{"owner":"rust"}}`), nil
}

func (voiceLocalModelInstallTestRust) Call(context.Context, string, []byte) ([]byte, error) {
	return []byte(`{"ok":true,"value":{"owner":"rust"}}`), nil
}
