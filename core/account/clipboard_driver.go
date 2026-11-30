package account

import (
	"context"
	"encoding/json"

	"github.com/go-json-experiment/json/jsontext"
	"msime/core/base/sjson"
)

// E2ECodec 只接收纯数据调用，账号层不依赖原生加载器；宿主注入进程唯一引擎，默认移动设置仍通过既有宿主通道运行。
type E2ECodec interface {
	E2EDrive([]byte) (jsontext.Value, error)
	E2EHasIdentity(string, string) (bool, error)
	E2EOtherIdentity(string, *string, string) (*string, error)
}

// NewSessionWithEngine 为需要 E2E 的账号会话显式提供进程唯一引擎，其余认证操作仍可使用 NewSession。
func NewSessionWithEngine(api *BackendClient, storage SessionStorage, codec E2ECodec) *Session {
	session := NewSession(api, storage)
	session.engine = codec
	return session
}

type clipboardStep struct {
	Request  *ClipboardHTTPRequest `json:"request"`
	State    json.RawMessage       `json:"state"`
	Keystore string                `json:"keystore"`
	Done     json.RawMessage       `json:"done"`
	Error    *ClipboardDriverError `json:"error"`
}

func (s *Session) clipboardDrive(request any) (clipboardStep, error) {
	var step clipboardStep
	input, err := sjson.Marshal(request)
	if err != nil {
		return step, Unavailable
	}
	output, err := s.engine.E2EDrive(input)
	if err != nil || sjson.Unmarshal(output, &step) != nil {
		return step, Unavailable
	}
	return step, nil
}

func (s *Session) HasClipboardIdentity() (bool, error) {
	value, err := s.storage.LoadClipboardKeystore()
	if err != nil || value == nil {
		return false, err
	}
	if s.engine == nil {
		return false, Unavailable
	}
	valid, err := s.engine.E2EHasIdentity("clipboard", *value)
	if err != nil {
		return false, Unavailable
	}
	return valid, nil
}

func (s *Session) persistClipboardKeystore(ctx context.Context, generation uint64, userID, value string) (*string, error) {
	var conflict *string
	err := s.storage.WithRefreshLock(ctx, func() error {
		return s.WithGeneration(generation, &userID, func() error {
			stored, err := s.storage.LoadClipboardKeystore()
			if err != nil {
				return err
			}
			conflict, err = s.engine.E2EOtherIdentity("clipboard", stored, value)
			if err != nil {
				return Unavailable
			}
			if conflict != nil {
				return nil
			}
			return s.storage.SaveClipboardKeystore(value)
		})
	})
	return conflict, err
}

func (s *Session) clipboardE2E(ctx context.Context, operation any, deviceName *string) (json.RawMessage, error) {
	userID, token, generation, err := s.CredentialsWithGeneration(ctx, nil, nil)
	if err != nil {
		return nil, err
	}
	var saved *string
	err = s.WithGeneration(generation, &userID, func() error {
		var err error
		saved, err = s.storage.LoadClipboardKeystore()
		return err
	})
	if err != nil {
		return nil, err
	}
	if s.engine == nil {
		return nil, Unavailable
	}
	name := ""
	if deviceName == nil {
		name = CloudClipboardDeviceName()
	} else {
		name = *deviceName
	}
	start := func(keystore *string) (clipboardStep, error) {
		return s.clipboardDrive(struct {
			Start      any     `json:"start"`
			Keystore   *string `json:"keystore"`
			DeviceName string  `json:"device_name"`
		}{operation, keystore, name})
	}
	step, err := start(saved)
	if err != nil {
		return nil, err
	}
	sent, restarted := false, false
	var result json.RawMessage
	var driverError *ClipboardDriverError
	for {
		if saved == nil || *saved != step.Keystore {
			conflict, err := s.persistClipboardKeystore(ctx, generation, userID, step.Keystore)
			if err != nil {
				return nil, err
			}
			if conflict != nil {
				if sent || restarted {
					driverError = &ClipboardDriverError{Code: "clipboard_keystore_conflict"}
					break
				}
				valid, err := s.engine.E2EHasIdentity("clipboard", *conflict)
				if err != nil {
					return nil, Unavailable
				}
				if !valid {
					driverError = &ClipboardDriverError{Code: "clipboard_keystore_conflict"}
					break
				}
				restarted = true
				step, err = start(conflict)
				if err != nil {
					return nil, err
				}
				saved = conflict
				continue
			}
			value := step.Keystore
			saved = &value
		}
		if step.Request == nil {
			result, driverError = step.Done, step.Error
			break
		}
		sent = true
		response, err := s.api.ClipboardE2E(ctx, *step.Request, token)
		if err != nil {
			return nil, err
		}
		if response.Status == 401 {
			_, replacement, replacementGeneration, err := s.CredentialsWithGeneration(ctx, &token, &userID)
			if err != nil {
				return nil, err
			}
			if replacementGeneration != generation {
				return nil, Cancelled
			}
			token = replacement
			response, err = s.api.ClipboardE2E(ctx, *step.Request, token)
			if err != nil {
				return nil, err
			}
		}
		step, err = s.clipboardDrive(struct {
			Resume   json.RawMessage       `json:"resume"`
			Response ClipboardHTTPResponse `json:"response"`
		}{step.State, response})
		if err != nil {
			return nil, err
		}
	}
	if err := s.WithGeneration(generation, &userID, func() error { return nil }); err != nil {
		return nil, err
	}
	if driverError != nil {
		return nil, ClipboardError{Driver: *driverError}
	}
	return result, nil
}
