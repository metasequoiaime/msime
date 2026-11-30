package account

import (
	"msime/core/edition"
	"msime/core/prefs"
)

// 只原地过滤调用方拥有的账号设置；未知版本不冒充 full，不改变本地偏好或版本表。
func FilterUploadedSettings(product *edition.Edition, settings map[string]prefs.AccountPreferenceValue) {
	dropUnsyncedScheme(product, settings)
	if product == nil || !product.Offers("shuangpin") {
		delete(settings, "input.shuangpin_schema")
	}
	if product == nil || !product.Offers("wubi") {
		delete(settings, "input.wubi_schema")
	}
}

func FilterDownloadedSettings(product *edition.Edition, settings map[string]prefs.AccountPreferenceValue) {
	dropUnsyncedScheme(product, settings)
}

func dropUnsyncedScheme(product *edition.Edition, settings map[string]prefs.AccountPreferenceValue) {
	keep := product != nil && len(product.InputSchemes) > 1
	if keep {
		if value, ok := settings["input.schema"].Text(); ok {
			if scheme, recognized := prefs.ParseInputScheme(value); recognized {
				keep = product.Offers(scheme.String())
			}
		}
	}
	if !keep {
		for _, key := range []string{"input.schema", "platform.ios.nine_key", "platform.ios.keyboard_layout", "platform.android.keyboard_layout", "platform.harmony.keyboard_layout"} {
			delete(settings, key)
		}
	}
}
