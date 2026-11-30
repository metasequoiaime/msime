package svc

import (
	"msime/core/providers/voice"
	"msime/core/wire"
)

func init() { addArea("voice_status", voiceStatusRegister) }

// voiceStatusRegister 注册移动语音设置页的纯状态方法。
func voiceStatusRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{Name: "mobile_voice_status", Shape: wire.ShapeMulti, Args: []wire.Arg{{Name: "provider", Enc: wire.EncText}, {Name: "resolved", Enc: wire.EncBool}, {Name: "platform_available", Enc: wire.EncBool}, {Name: "model_ready", Enc: wire.EncBool}, {Name: "runtime_ready", Enc: wire.EncBool}}}, mobileVoiceStatus)
	Handle(c, Spec{Name: "mobile_voice_polish_status", Shape: wire.ShapeMulti, Args: []wire.Arg{{Name: "enabled", Enc: wire.EncBool}, {Name: "configured", Enc: wire.EncBool}, {Name: "has_token", Enc: wire.EncBool}}}, mobileVoicePolishStatus)
	Handle(c, Spec{Name: "mobile_voice_policy", Shape: wire.ShapeMulti, Args: []wire.Arg{{Name: "provider", Enc: wire.EncText}, {Name: "auth_mode", Enc: wire.EncText}}}, mobileVoicePolicy)
}

func mobileVoiceStatus(r *Request) []byte {
	var params struct {
		_                 Serde  `serde:"MobileVoiceStatusRequest,deny_unknown_fields"`
		Provider          string `serde:"provider"`
		Resolved          bool   `serde:"resolved"`
		PlatformAvailable bool   `serde:"platform_available"`
		ModelReady        bool   `serde:"model_ready"`
		RuntimeReady      bool   `serde:"runtime_ready"`
	}
	if failure := r.Parse(&params); failure != nil {
		return failure
	}
	status := voice.MobileVoiceProviderStatus(params.Provider, params.Resolved, params.PlatformAvailable)
	if params.Provider == "local" {
		status = voice.MobileVoiceLocalStatus(params.ModelReady, params.RuntimeReady)
	}
	return OK(struct {
		Status *string `json:"status"`
	}{status})
}

func mobileVoicePolishStatus(r *Request) []byte {
	var params struct {
		_          Serde `serde:"MobileVoicePolishStatusRequest,deny_unknown_fields"`
		Enabled    bool  `serde:"enabled"`
		Configured bool  `serde:"configured"`
		HasToken   bool  `serde:"has_token"`
	}
	if failure := r.Parse(&params); failure != nil {
		return failure
	}
	return OK(struct {
		Status *string `json:"status"`
	}{voice.MobileVoicePolishStatus(params.Enabled, params.Configured, params.HasToken)})
}

func mobileVoicePolicy(r *Request) []byte {
	var params struct {
		_        Serde  `serde:"MobileVoicePolicyRequest,deny_unknown_fields"`
		Provider string `serde:"provider"`
		AuthMode string `serde:"auth_mode"`
	}
	if failure := r.Parse(&params); failure != nil {
		return failure
	}
	return OK(voice.MobileVoiceProviderPolicyFor(params.Provider, params.AuthMode))
}
