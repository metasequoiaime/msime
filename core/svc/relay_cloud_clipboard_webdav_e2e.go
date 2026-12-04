package svc

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"

	"msime/core/account"
	"msime/core/base/sjson"
	"msime/core/base/storage"
	"msime/core/clipboard/webdav"
	"msime/core/prefs"
)

const relayClipboardKeystoreLimit = 8192

type relayClipboardStep struct {
	Request  *account.ClipboardHTTPRequest `json:"request"`
	State    json.RawMessage               `json:"state"`
	Keystore string                        `json:"keystore"`
	Done     json.RawMessage               `json:"done"`
	Error    *account.ClipboardDriverError `json:"error"`
}

func relayCloudClipboardWebDAVE2E(r *Request, d *Deps, request relayCloudClipboardRequest, action relayCloudClipboardAction, config prefs.CloudClipboardWebDavPreferences) []byte {
	if d.E2ECodec == nil {
		return Err("engine_unavailable", nil)
	}
	operation, ok := relayCloudClipboardE2EOperation(action)
	if !ok {
		return Err("invalid_cloud_clipboard", nil)
	}
	store, err := webdav.NewDictionaryStore(d.Network, config.URL, config.Username, config.Password)
	if err != nil {
		return Err(webdavRelayErrorCode(err), nil)
	}
	defer store.Close()
	var result json.RawMessage
	err = webdav.WithRelayLock(request.Directory, func() error {
		value, runErr := runRelayCloudClipboardE2E(r.Ctx, request.Directory, store, d.E2ECodec, operation, request.DeviceName, request.CreateIdentity)
		result = value
		return runErr
	})
	if err != nil {
		return Err(relayClipboardE2EErrorCode(err), nil)
	}
	return OK(result)
}

func relayCloudClipboardHTTPE2E(r *Request, d *Deps, request relayCloudClipboardRequest, action relayCloudClipboardAction, config prefs.CloudClipboardRelayPreferences) []byte {
	if d.E2ECodec == nil {
		return Err("engine_unavailable", nil)
	}
	if d.Network == nil {
		return Err("relay_unavailable", nil)
	}
	operation, ok := relayCloudClipboardE2EOperation(action)
	if !ok {
		return Err("invalid_cloud_clipboard", nil)
	}
	var result json.RawMessage
	err := webdav.WithRelayLock(request.Directory, func() error {
		var runErr error
		result, runErr = runRelayCloudClipboardE2EWithExchange(r.Ctx, request.Directory, d.E2ECodec, operation, request.DeviceName, request.CreateIdentity, func(ctx context.Context, method, path string, body *string) (account.ClipboardHTTPResponse, error) {
			response, err := sendRelayCloudClipboardExchange(ctx, d.Network, config.URL, config.Token, method, path, body)
			if err == errRelayCloudClipboardUnauthorized {
				return account.ClipboardHTTPResponse{}, errors.New("relay_unauthorized")
			}
			if err != nil {
				return account.ClipboardHTTPResponse{}, errors.New("relay_unavailable")
			}
			return response, nil
		})
		return runErr
	})
	if err != nil {
		return Err(relayClipboardE2EErrorCode(err), nil)
	}
	return OK(result)
}

func relayCloudClipboardE2EOperation(action relayCloudClipboardAction) (map[string]any, bool) {
	switch action.Operation {
	case "list":
		search := ""
		if action.Search != nil {
			search = *action.Search
		}
		return map[string]any{"op": "list", "search": search}, true
	case "add":
		return map[string]any{"op": "add", "text": *action.Text}, true
	case "devices":
		return map[string]any{"op": "status"}, true
	case "approve", "reject", "remove":
		return map[string]any{"op": action.Operation, "device_id": *action.DeviceID}, true
	case "reset":
		return map[string]any{"op": "reset"}, true
	default:
		return nil, false
	}
}

func runRelayCloudClipboardE2E(ctx context.Context, directory string, store *webdav.DictionaryStore, codec account.E2ECodec, operation map[string]any, deviceName *string, createIdentity *bool) (json.RawMessage, error) {
	return runRelayCloudClipboardE2EWithExchange(ctx, directory, codec, operation, deviceName, createIdentity, func(ctx context.Context, method, path string, body *string) (account.ClipboardHTTPResponse, error) {
		response, err := store.Exchange(ctx, method, path, body)
		if err != nil {
			return account.ClipboardHTTPResponse{}, errors.New(webdavRelayErrorCode(err))
		}
		return account.ClipboardHTTPResponse{Status: uint16(response.Status), Body: response.Body}, nil
	})
}

func runRelayCloudClipboardE2EWithExchange(ctx context.Context, directory string, codec account.E2ECodec, operation map[string]any, deviceName *string, createIdentity *bool, exchange func(context.Context, string, string, *string) (account.ClipboardHTTPResponse, error)) (json.RawMessage, error) {
	private, err := storage.OpenPrivateDirectory(directory)
	if err != nil {
		return nil, errors.New("relay_storage")
	}
	defer private.Close()
	saved, err := relayClipboardLoadKeystore(private)
	if err != nil {
		return nil, err
	}
	if createIdentity != nil && !*createIdentity && saved == nil {
		return nil, errors.New("clipboard_identity_missing")
	}
	if saved != nil {
		valid, err := codec.E2EHasIdentity("clipboard", *saved)
		if err != nil {
			return nil, errors.New("relay_unavailable")
		}
		if !valid {
			if createIdentity != nil && !*createIdentity {
				return nil, errors.New("clipboard_identity_missing")
			}
			saved = nil
		}
	}
	name := account.CloudClipboardDeviceName()
	if deviceName != nil {
		name = *deviceName
	}
	start := func(keystore *string) (relayClipboardStep, error) {
		input, err := sjson.Marshal(map[string]any{"start": operation, "keystore": keystore, "device_name": name})
		if err != nil {
			return relayClipboardStep{}, errors.New("relay_unavailable")
		}
		return relayClipboardDrive(codec, input)
	}
	step, err := start(saved)
	if err != nil {
		return nil, err
	}
	for {
		if saved == nil || *saved != step.Keystore {
			if err := private.WriteFile("cloud-clipboard-relay-keystore", []byte(step.Keystore)); err != nil {
				return nil, errors.New("relay_storage")
			}
			value := step.Keystore
			saved = &value
		}
		if step.Request == nil {
			if step.Error != nil {
				return nil, account.ClipboardError{Driver: *step.Error}
			}
			return step.Done, nil
		}
		response, err := exchange(ctx, step.Request.Method, step.Request.Path, step.Request.Body)
		if err != nil {
			return nil, err
		}
		input, err := sjson.Marshal(map[string]any{"resume": step.State, "response": response})
		if err != nil {
			return nil, errors.New("relay_unavailable")
		}
		step, err = relayClipboardDrive(codec, input)
		if err != nil {
			return nil, err
		}
	}
}

func relayClipboardDrive(codec account.E2ECodec, input []byte) (relayClipboardStep, error) {
	output, err := codec.E2EDrive(input)
	if err != nil {
		return relayClipboardStep{}, errors.New("relay_unavailable")
	}
	var step relayClipboardStep
	if sjson.Unmarshal([]byte(output), &step) != nil {
		return relayClipboardStep{}, errors.New("relay_unavailable")
	}
	return step, nil
}

func relayClipboardLoadKeystore(private *storage.Directory) (*string, error) {
	file, err := private.OpenFile("cloud-clipboard-relay-keystore")
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, errors.New("relay_storage")
	}
	data, readErr := io.ReadAll(io.LimitReader(file, relayClipboardKeystoreLimit+1))
	_ = file.Close()
	if readErr != nil || len(data) > relayClipboardKeystoreLimit {
		return nil, errors.New("relay_storage")
	}
	value := string(data)
	return &value, nil
}

func relayClipboardE2EErrorCode(err error) string {
	if code, ok := err.(account.ClipboardError); ok {
		return code.Code()
	}
	if code, ok := err.(*account.ClipboardError); ok {
		return code.Code()
	}
	return err.Error()
}
