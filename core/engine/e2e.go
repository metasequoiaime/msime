package engine

import "github.com/go-json-experiment/json/jsontext"

// E2EDrive 复用进程唯一引擎库里的 sans-IO 驱动，返回的私钥状态不得记录或发往远端。
func (engine *Engine) E2EDrive(request []byte) (jsontext.Value, error) {
	value, err := engine.library.E2EDrive(request)
	return jsontext.Value(value), err
}

func (engine *Engine) E2EHasIdentity(domain, value string) (bool, error) {
	return engine.library.E2EHasIdentity(domain, value)
}

func (engine *Engine) E2EOtherIdentity(domain string, stored *string, value string) (*string, error) {
	return engine.library.E2EOtherIdentity(domain, stored, value)
}
