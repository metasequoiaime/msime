package engine

import (
	"github.com/go-json-experiment/json/jsontext"
	msimeengine "msime/engine-go"
)

// E2EDrive 复用进程唯一引擎库里的 sans-IO 驱动，返回的私钥状态不得记录或发往远端。
func (engine *Engine) E2EDrive(request []byte) (jsontext.Value, error) {
	value, err := engine.library.E2EDrive(request)
	return jsontext.Value(value), err
}

func (engine *Engine) E2EHasIdentity(domain, value string) (bool, error) {
	return E2EHasIdentity(domain, value)
}

func (engine *Engine) E2EOtherIdentity(domain string, stored *string, value string) (*string, error) {
	return E2EOtherIdentity(domain, stored, value)
}

// E2EHasIdentity 校验不透明 E2E 密钥串，不需要加载 Engine 动态库。
func E2EHasIdentity(domain, value string) (bool, error) {
	return msimeengine.E2EHasIdentity(domain, value)
}

// E2EOtherIdentity 返回不能被 value 覆盖的原存储身份，nil 表示可以保存。
func E2EOtherIdentity(domain string, stored *string, value string) (*string, error) {
	return msimeengine.E2EOtherIdentity(domain, stored, value)
}
