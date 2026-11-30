package voice

import "testing"

func TestMobileVoiceStatusRulesMatchRust(t *testing.T) {
	if got := MobileVoiceProviderStatus("doubao", false, true); got == nil || *got != "密钥未填写完整，暂用系统识别" {
		t.Fatalf("doubao status = %v", got)
	}
	if got := MobileVoiceProviderStatus("local", false, true); got != nil {
		t.Fatalf("local provider status = %v", got)
	}
	if got := MobileVoiceLocalStatus(true, false); got == nil || *got != "还需准备本地语音运行库，请在下方「本地识别准备」下载或导入" {
		t.Fatalf("local status = %v", got)
	}
	if got := MobileVoicePolishStatus(true, false, true); got == nil || *got != "配置不完整，识别结果不会润色" {
		t.Fatalf("polish status = %v", got)
	}
}
