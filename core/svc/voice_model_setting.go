package svc

import (
	"msime/core/prefs"
	"msime/core/wire"
)

const voiceModelSettingRequestLimit = 64 * 1024

func init() { addArea("voice_model_setting", voiceModelSettingRegister) }

func voiceModelSettingRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{Name: "voice_model_setting_check", Shape: wire.ShapeBuf, Args: []wire.Arg{{Name: "request", Enc: wire.EncJSON}}}, voiceModelSettingCheck)
}

func voiceModelSettingCheck(r *Request) []byte {
	if len(r.Params) > voiceModelSettingRequestLimit {
		return Err("invalid voice request buffer", nil)
	}
	var request struct {
		_              Serde   `serde:"CheckRequest,deny_unknown_fields"`
		ASRModelMirror *string `serde:"asr_model_mirror,default"`
		ASRModelPath   *string `serde:"asr_model_path,default"`
	}
	if failure := r.Parse(&request); failure != nil {
		return Err("invalid voice request", nil)
	}
	value := map[string]any{}
	if request.ASRModelMirror != nil {
		value["asr_model_mirror"] = prefs.ValidModelMirror(*request.ASRModelMirror)
	}
	if request.ASRModelPath != nil {
		value["asr_model_path"] = prefs.ValidModelPath(*request.ASRModelPath)
	}
	return OK(value)
}
