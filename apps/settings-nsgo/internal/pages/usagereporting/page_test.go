package usagereporting_test

import (
	"testing"

	"github.com/nsgo-dev/nsgo/nsgotest"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/about/supporttest"
	"msime/settings-nsgo/internal/pages/usagereporting"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

func TestThePageListsWhatIsSentAndWhereTo(t *testing.T) {
	f := supporttest.Start(t, supporttest.Options{Platform: hostenv.PlatformLinux}, nil, usagereporting.New)
	for _, text := range []string{"发送什么", "每天最多一条活跃记录", "每条包含", "本机随机生成的安装 id", "不包含", "输入内容、候选和剪贴板", "其他"} {
		f.App.Find("text:" + text)
	}
	f.App.Find("endpoint >> text:" + usagereporting.Endpoint)
	// The explanations sit behind the "?", not under the titles.
	if f.App.Exists("text:模块路径只保留文件名。") {
		t.Error("an explanation shows under its title")
	}
	f.App.Press("label:崩溃时另带错误摘要和调用栈的说明")
	f.App.Find("text:模块路径只保留文件名。")
}
