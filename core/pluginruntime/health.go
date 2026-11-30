package pluginruntime

import (
	"encoding/json"
	"errors"
	"os"

	"msime/core/base/pathtrust"
	"msime/core/plugins"
	msimeengine "msime/engine-go"
)

// HealthPublisher 在显式安全点发布停用记录，目录探测和写盘均在 Go；构造时不读文件。
type HealthPublisher struct{ userData string }

func NewHealthPublisher(userData string) (*HealthPublisher, error) {
	if !pathtrust.IsAbs(userData) {
		return nil, errors.New("script health directory must be absolute")
	}
	return &HealthPublisher{userData: userData}, nil
}

// Adopt 在实际启用脚本的聚焦安全点报告旧文件；关闭开关或没有生命周期时 Engine 不接管，且此调用不写盘。
func (publisher *HealthPublisher) Adopt(session *msimeengine.InputSession) error {
	_, err := os.Stat(pathtrust.Join(publisher.userData, plugins.ScriptHealthFile))
	return session.AdoptScriptHealth(err == nil)
}

// Flush 在失焦、显式重载或 Close 之前调用；补做首次接管后同步写盘，失败保留待发布状态，不能在逐键路径调用。
func (publisher *HealthPublisher) Flush(session *msimeengine.InputSession) error {
	if err := publisher.Adopt(session); err != nil {
		return err
	}
	return session.PublishScriptHealth(func(records json.RawMessage) error {
		return plugins.PublishScriptHealth(publisher.userData, records)
	})
}

// Close 先接管旧文件，再让 Engine 执行一次 destroy 并写回存储及诊断；失败后调用本方法重试，不能直接释放句柄。
func (publisher *HealthPublisher) Close(session *msimeengine.InputSession) error {
	if err := publisher.Adopt(session); err != nil {
		if errors.Is(err, msimeengine.ErrClosed) {
			return nil
		}
		return err
	}
	return session.CloseWithScriptHealth(func(records json.RawMessage) error {
		return plugins.PublishScriptHealth(publisher.userData, records)
	})
}
