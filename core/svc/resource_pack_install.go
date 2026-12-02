package svc

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"

	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/netx"
	"msime/core/prefs"
	"msime/core/resources"
	"msime/core/router"
	"msime/core/wire"
)

const resourcePackInstallRequestLimit = 16 * 1024

func init() { addArea("resource_pack_install", resourcePackInstallRegister) }

type resourcePackInstallRequest struct {
	_         sjson.DenyUnknownFields
	StateRoot string   `json:"state_root"`
	Pack      string   `json:"pack"`
	Channel   string   `json:"channel"`
	Sources   []string `json:"sources"`
	Files     []string `json:"files"`
}

func resourcePackInstallRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{
		Name:  "resource_pack_install",
		Flags: FlagJobRequired | FlagCancellable,
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, func(r *Request) []byte { return resourcePackInstall(r, d) })
}

func resourcePackInstall(r *Request, d *Deps) []byte {
	if len(r.Params) == 0 || len(r.Params) > resourcePackInstallRequestLimit {
		return Err("invalid resource pack request", nil)
	}
	var request resourcePackInstallRequest
	if sjson.Unmarshal(r.Params, &request) != nil {
		return Err("invalid resource pack request", nil)
	}
	if len(request.StateRoot) > 4096 || !pathtrust.IsAbs(request.StateRoot) {
		return Err("invalid state root", nil)
	}
	if !resources.KnownResourcePack(request.Pack) {
		return Err("resource_pack_unknown", nil)
	}
	if len(request.Sources) > 8 || len(request.Files) > 16 {
		return Err("invalid resource pack request", nil)
	}
	channel := prefs.UpdateChannelStable
	if request.Channel != "" {
		parsed, ok := prefs.ParseUpdateChannel(request.Channel)
		if !ok {
			return Err("invalid resource pack request", nil)
		}
		channel = parsed
	}
	for _, source := range request.Sources {
		if !prefs.ValidModelMirror(source) {
			return Err("local_model_invalid_mirror", nil)
		}
	}
	for _, file := range request.Files {
		if len(file) > 4096 || !pathtrust.IsAbs(file) {
			return Err("invalid resource pack request", nil)
		}
	}
	_ = channel
	_, direct := resources.ResourcePackSet(request.Pack)
	if !direct {
		if request.Pack == "voice-runtime" && len(request.Files) == 0 {
			if d.Network == nil {
				return Err("local_model_network: network unavailable", nil)
			}
			client, err := d.Network.Client(netx.Profile{UserAgent: "msime/nsgo", HTTPSOnly: true, RedirectLimit: 0})
			if err != nil {
				return resourcePackInstallError(err)
			}
			defer client.Close()
			progress := func(stage string, downloaded, total uint64) {
				if r.Job != nil {
					r.Job.Progress(map[string]any{"phase": stage, "done": downloaded, "total": total})
				}
			}
			path, err := resources.ImportResourcePackArchiveFromNetwork(r.Ctx, request.StateRoot, request.Pack, func(ctx context.Context, url string) (io.ReadCloser, error) {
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
					return nil, fmt.Errorf("resource pack download returned HTTP %d", response.StatusCode)
				}
				return response.Body, nil
			}, progress)
			if err != nil {
				return resourcePackInstallError(err)
			}
			return OK(map[string]string{"path": path})
		}
		if request.Pack == "ocr-module-android" && len(request.Files) > 0 {
			progress := func(stage string, downloaded, total uint64) {
				if r.Job != nil {
					r.Job.Progress(map[string]any{"phase": stage, "done": downloaded, "total": total})
				}
			}
			path, err := resources.ImportResourcePack(r.Ctx, request.StateRoot, request.Pack, request.Files, progress)
			if err != nil {
				return resourcePackInstallError(err)
			}
			return OK(map[string]string{"path": path})
		}
		if request.Pack == "voice-runtime" && len(request.Files) > 0 {
			progress := func(stage string, downloaded, total uint64) {
				if r.Job != nil {
					r.Job.Progress(map[string]any{"phase": stage, "done": downloaded, "total": total})
				}
			}
			path, err := resources.ImportResourcePackArchive(r.Ctx, request.StateRoot, request.Pack, request.Files, progress)
			if err != nil {
				return resourcePackInstallError(err)
			}
			return OK(map[string]string{"path": path})
		}
		return resourcePackInstallRust(r, d.Rust)
	}
	if len(request.Files) == 0 {
		if d.Network == nil {
			return Err("local_model_network: network unavailable", nil)
		}
		client, err := d.Network.Client(netx.Profile{UserAgent: "msime/nsgo", HTTPSOnly: true, RedirectLimit: 0})
		if err != nil {
			return resourcePackInstallError(err)
		}
		defer client.Close()
		progress := func(stage string, downloaded, total uint64) {
			if r.Job != nil {
				r.Job.Progress(map[string]any{"phase": stage, "done": downloaded, "total": total})
			}
		}
		path, err := resources.ImportResourcePackFromNetwork(r.Ctx, request.StateRoot, request.Pack, func(ctx context.Context, url string) (io.ReadCloser, error) {
			var last error
			for _, target := range resourcePackDownloadURLs(request.Sources, url) {
				req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
				if err != nil {
					last = err
					continue
				}
				response, err := client.Do(req)
				if err != nil {
					last = err
					continue
				}
				if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
					response.Body.Close()
					last = fmt.Errorf("resource pack download returned HTTP %d", response.StatusCode)
					continue
				}
				return response.Body, nil
			}
			return nil, last
		}, progress)
		if err != nil {
			return resourcePackInstallError(err)
		}
		return OK(map[string]string{"path": path})
	}
	progress := func(stage string, downloaded, total uint64) {
		if r.Job != nil {
			r.Job.Progress(map[string]any{"phase": stage, "done": downloaded, "total": total})
		}
	}
	path, err := resources.ImportResourcePack(r.Ctx, request.StateRoot, request.Pack, request.Files, progress)
	if err != nil {
		return resourcePackInstallError(err)
	}
	return OK(map[string]string{"path": path})
}

func resourcePackDownloadURLs(sources []string, original string) []string {
	urls := make([]string, 0, len(sources)+1)
	for _, source := range sources {
		urls = append(urls, strings.TrimRight(source, "/")+"/"+original)
	}
	return append(urls, original)
}

func resourcePackInstallRust(r *Request, rust router.Caller) []byte {
	if rust == nil {
		return Err(wire.CodeHostUnavailable, nil)
	}
	raw, err := rust.Call(r.Ctx, r.Method, r.Params)
	if err != nil {
		return Err(err.Error(), nil)
	}
	return raw
}

func resourcePackInstallError(err error) []byte {
	if err == nil {
		return Err("local_model_io", nil)
	}
	for _, code := range []string{"local_model_import_missing", "local_model_import_unreadable", "local_model_checksum_mismatch", "local_model_cancelled", "local_model_invalid_root", "resource_pack_busy", "resource_pack_unknown"} {
		if len(err.Error()) >= len(code) && err.Error()[:len(code)] == code {
			return Err(err.Error(), nil)
		}
	}
	return Err(fmt.Sprintf("local_model_io: %v", err), nil)
}
