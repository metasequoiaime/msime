package svc

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/netx"
	"msime/core/prefs"
	"msime/core/providers/voice"
	"msime/core/router"
	"msime/core/wire"
	"net/http"
	"strings"
)

const voiceLocalModelsRequestLimit = 16 * 1024

func init() { addArea("voice_local_models", voiceLocalModelsRegister) }

type voiceLocalModelsRequest struct {
	Root string `json:"root"`
}

func voiceLocalModelsRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{
		Name:  "voice_local_models",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, voiceLocalModels)
	Handle(c, Spec{
		Name:  "voice_local_model_remove",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, voiceLocalModelRemove)
}

func voiceLocalModelInstallRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{
		Name:         "voice_local_model_install",
		Flags:        FlagJobRequired | FlagCancellable,
		Shape:        wire.ShapeBuf,
		Args:         []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
		CancelTarget: "voice_local_model_cancel",
	}, func(r *Request) []byte { return voiceLocalModelInstall(r, d) })
}

func voiceLocalModelCancelRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{
		Name:  "voice_local_model_cancel",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, func(r *Request) []byte { return voiceLocalModelCancel(r, d.Rust) })
}

func init() {
	addArea("voice_local_model_install", voiceLocalModelInstallRegister)
	addArea("voice_local_model_cancel", voiceLocalModelCancelRegister)
}

type voiceLocalModelInstallRequest struct {
	_      sjson.DenyUnknownFields
	Root   string    `json:"root"`
	ID     string    `json:"id"`
	Mirror string    `json:"mirror"`
	Files  *[]string `json:"files"`
}

func voiceLocalModelInstall(r *Request, d *Deps) []byte {
	if len(r.Params) == 0 || len(r.Params) > voiceLocalModelsRequestLimit {
		return Err("invalid voice request buffer", nil)
	}
	var request voiceLocalModelInstallRequest
	if err := sjson.Unmarshal(r.Params, &request); err != nil {
		return Err("invalid voice request", nil)
	}
	if len(request.Root) > 4096 || !pathtrust.IsAbs(request.Root) {
		return Err("invalid local model import", nil)
	}
	if request.Files != nil {
		if len(*request.Files) > 16 {
			return Err("invalid local model import", nil)
		}
		for _, file := range *request.Files {
			if len(file) > 4096 || !pathtrust.IsAbs(file) {
				return Err("invalid local model import", nil)
			}
		}
	}
	if request.Files == nil {
		if !prefs.ValidModelMirror(request.Mirror) {
			return Err("local_model_invalid_mirror", nil)
		}
		if d.Network == nil {
			return Err("local_model_network: network unavailable", nil)
		}
		client, err := d.Network.Client(netx.Profile{UserAgent: "msime/nsgo", HTTPSOnly: true, RedirectLimit: 0})
		if err != nil {
			return Err(err.Error(), nil)
		}
		defer client.Close()
		progress := func(stage string, downloaded, total uint64) {
			if r.Job != nil {
				r.Job.Progress(map[string]any{"id": request.ID, "stage": stage, "downloaded": downloaded, "total": total})
			}
		}
		path, err := voice.ImportLocalModelFromNetwork(r.Ctx, request.Root, request.ID, func(ctx context.Context, url string) (io.ReadCloser, error) {
			url = voiceLocalModelMirroredURL(request.Mirror, url)
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
			if err != nil {
				return nil, err
			}
			response, err := client.Do(req)
			if err != nil {
				return nil, err
			}
			if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
				response.Body.Close()
				return nil, fmt.Errorf("local model download returned HTTP %d", response.StatusCode)
			}
			return response.Body, nil
		}, progress)
		if err != nil {
			return Err(err.Error(), nil)
		}
		return OK(map[string]string{"path": path})
	}
	progress := func(stage string, downloaded, total uint64) {
		if r.Job != nil {
			r.Job.Progress(map[string]any{"id": request.ID, "stage": stage, "downloaded": downloaded, "total": total})
		}
	}
	path, err := voice.ImportLocalModel(r.Ctx, request.Root, request.ID, *request.Files, progress)
	if err != nil {
		return Err(err.Error(), nil)
	}
	return OK(map[string]string{"path": path})
}

func voiceLocalModelMirroredURL(mirror, original string) string {
	if mirror == "" {
		return original
	}
	return strings.TrimRight(mirror, "/") + "/" + original
}

func voiceLocalModelInstallRust(r *Request, rust router.Caller) []byte {
	if rust == nil {
		return Err(wire.CodeHostUnavailable, nil)
	}
	raw, err := rust.Call(r.Ctx, r.Method, r.Params)
	if err != nil {
		return Err(err.Error(), nil)
	}
	return raw
}

func voiceLocalModelCancel(r *Request, rust router.Caller) []byte {
	var id string
	trimmed := bytes.TrimSpace(r.Params)
	if !bytes.Equal(trimmed, []byte("null")) {
		var request struct {
			_  sjson.DenyUnknownFields
			ID *string `json:"id"`
		}
		if err := sjson.Unmarshal(r.Params, &request); err != nil {
			return Err("invalid voice request", nil)
		}
		if request.ID != nil {
			if len(*request.ID) > 256 {
				return Err("invalid voice request", nil)
			}
			id = *request.ID
		}
	}
	cancelled := voice.CancelLocalModel(id)
	if bytes.Equal(trimmed, []byte("null")) {
		return OK(cancelled)
	}
	if cancelled || rust == nil {
		return OK(cancelled)
	}
	raw, err := rust.Call(r.Ctx, r.Method, r.Params)
	if err != nil {
		return Err(err.Error(), nil)
	}
	return raw
}

func voiceLocalModels(r *Request) []byte {
	if len(r.Params) == 0 || len(r.Params) > voiceLocalModelsRequestLimit {
		return Err("invalid voice request buffer", nil)
	}
	var request voiceLocalModelsRequest
	if err := sjson.Unmarshal(r.Params, &request); err != nil {
		return Err("invalid voice request", nil)
	}
	if len(request.Root) > 4096 || !pathtrust.IsAbs(request.Root) {
		return Err("invalid local model root", nil)
	}
	models, _ := voice.ListLocalModels(request.Root)
	return OK(struct {
		Models  []voice.LocalModelStatus `json:"models"`
		Default string                   `json:"default"`
	}{Models: models, Default: voice.LocalModelDefaultID()})
}

func voiceLocalModelRemove(r *Request) []byte {
	if len(r.Params) == 0 || len(r.Params) > voiceLocalModelsRequestLimit {
		return Err("invalid voice request buffer", nil)
	}
	var request struct {
		Root string `json:"root"`
		ID   string `json:"id"`
	}
	if err := sjson.Unmarshal(r.Params, &request); err != nil {
		return Err("invalid voice request", nil)
	}
	if len(request.Root) > 4096 || !pathtrust.IsAbs(request.Root) {
		return Err("invalid local model root", nil)
	}
	if err := voice.RemoveLocalModel(request.Root, request.ID); err != nil {
		return Err(err.Error(), nil)
	}
	return OK(nil)
}
