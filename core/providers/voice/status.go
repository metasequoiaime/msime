package voice

// MobileVoiceProviderPolicy 是移动语音设置页需要的服务分类。
type MobileVoiceProviderPolicy struct {
	Network    bool `json:"network"`
	LegacyAuth bool `json:"legacy_auth"`
}

// MobileVoiceProviderPolicyFor 计算服务是否联网以及是否使用旧鉴权。
func MobileVoiceProviderPolicyFor(provider, authMode string) MobileVoiceProviderPolicy {
	return MobileVoiceProviderPolicy{Network: provider != "" && provider != "system" && provider != "local", LegacyAuth: trimSpace(authMode) == "legacy"}
}

// MobileVoiceProviderStatus 返回云端或系统识别的设置状态文案。
func MobileVoiceProviderStatus(provider string, resolved, platformAvailable bool) *string {
	if provider == "local" {
		return nil
	}
	network := MobileVoiceProviderPolicyFor(provider, "").Network
	if !network {
		if provider == "" || provider == "system" {
			if platformAvailable {
				return stringPtr("使用设备自带的语音识别服务")
			}
			return stringPtr("没有可用的系统识别服务，可改用本地模型或豆包")
		}
		return nil
	}
	if resolved {
		return nil
	}
	if provider == "doubao" {
		if platformAvailable {
			return stringPtr("密钥未填写完整，暂用系统识别")
		}
		return stringPtr("密钥未填写完整，系统识别不可用")
	}
	if platformAvailable {
		return stringPtr("未填写 API Key，暂用系统识别")
	}
	return stringPtr("未填写 API Key，系统识别不可用")
}

// MobileVoiceLocalStatus 返回本地模型和运行库准备状态。
func MobileVoiceLocalStatus(modelReady, runtimeReady bool) *string {
	if !modelReady {
		return stringPtr("还没有选用可用模型，请在下方「本地模型」选用、下载或导入")
	}
	if !runtimeReady {
		return stringPtr("还需准备本地语音运行库，请在下方「本地识别准备」下载或导入")
	}
	return nil
}

// MobileVoicePolishStatus 返回润色服务状态。
func MobileVoicePolishStatus(enabled, configured, hasToken bool) *string {
	if !enabled || configured {
		return nil
	}
	if hasToken {
		return stringPtr("配置不完整，识别结果不会润色")
	}
	return stringPtr("未填写 API Key，识别结果不会润色")
}

func stringPtr(value string) *string { return &value }

func trimSpace(value string) string {
	start, end := 0, len(value)
	for start < end && value[start] <= ' ' {
		start++
	}
	for end > start && value[end-1] <= ' ' {
		end--
	}
	return value[start:end]
}
