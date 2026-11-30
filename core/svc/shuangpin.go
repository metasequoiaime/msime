package svc

import (
	"msime/core/prefs"
	"msime/core/shuangpin"
	"msime/core/wire"
)

func init() { addArea("shuangpin", shuangpinRegister) }

// Serde 的枚举适配器按真实偏好枚举的声明顺序列出名称；不把 uint8 的内部表示当成请求协议。
type shuangpinProfileName string

func (shuangpinProfileName) SerdeVariants() []string {
	profiles := [...]prefs.ShuangpinProfile{prefs.ShuangpinXiaohe, prefs.ShuangpinZiranma, prefs.ShuangpinShoudao, prefs.ShuangpinMicrosoft, prefs.ShuangpinSmartAbc, prefs.ShuangpinCustom}
	names := make([]string, len(profiles))
	for i, profile := range profiles {
		names[i] = profile.String()
	}
	return names
}

// 与 Rust ShuangpinCustomProfile 一样，三个 map 缺省为空，忽略未知字段；重复结构字段仍由现有 Serde 拒绝。
type shuangpinProfileParamsValue struct {
	_            Serde             `serde:"ShuangpinCustomProfile"`
	Initials     map[string]string `serde:"initials,default"`
	Finals       map[string]string `serde:"finals,default"`
	ZeroInitials map[string]string `serde:"zero_initials,default"`
}

type shuangpinProfileParams struct {
	_       Serde                       `serde:"ProfileParams,deny_unknown_fields"`
	Profile shuangpinProfileParamsValue `serde:"profile"`
}

type shuangpinTableParams struct {
	_    Serde                `serde:"TableParams,deny_unknown_fields"`
	Name shuangpinProfileName `serde:"name"`
}

func shuangpinRegister(core *wire.Core, _ *Deps) {
	if _, ok := compiledPlatform(); !ok {
		return
	}
	Handle(core, Spec{Name: "settings.validate_shuangpin_custom_profile", Shape: wire.ShapeMulti, Args: []wire.Arg{{Name: "profile", Enc: wire.EncJSON}}}, shuangpinValidate)
	Handle(core, Spec{Name: "settings.builtin_shuangpin_table", Shape: wire.ShapeMulti, Args: []wire.Arg{{Name: "name", Enc: wire.EncText}}}, shuangpinBuiltin)
}

func shuangpinValidate(request *Request) []byte {
	var params shuangpinProfileParams
	if envelope := request.Parse(&params); envelope != nil {
		return envelope
	}
	profile := prefs.ShuangpinCustomProfile{Initials: params.Profile.Initials, Finals: params.Profile.Finals, ZeroInitials: params.Profile.ZeroInitials}
	return OK(shuangpin.Check(profile))
}

func shuangpinBuiltin(request *Request) []byte {
	var params shuangpinTableParams
	if envelope := request.Parse(&params); envelope != nil {
		return envelope
	}
	profile, _ := prefs.ParseShuangpinProfile(string(params.Name))
	table := shuangpin.Builtin(profile)
	if table == nil {
		return OK(nil)
	}
	return OK(map[string]map[string]string{
		"initials": table.Initials, "finals": table.Finals, "zero_initials": table.ZeroInitials,
	})
}
