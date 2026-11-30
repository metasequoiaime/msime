package account

import "msime/core/prefs"

func selectIOSTouchScheme(p *prefs.Preferences, native string) bool {
	id := native
	switch native {
	case "nineKey":
		id = "nine_key"
	case "shuangpin":
		id = "xiaohe"
	case "japaneseNineKey":
		id = "japanese_nine_key"
	case "cantoneseShuangpin":
		id = "cantonese_shuangpin"
	case "fourteenKey":
		id = "fourteen_key"
	case "nineKeyShuangpin":
		id = "nine_key_shuangpin"
	case "eighteenKey":
		id = "eighteen_key"
	}
	selected, ok := prefs.ParseTouchKeyboardScheme(id)
	if !ok {
		return false
	}
	if !p.TouchKeyboardSchemes.Enabled.Contains(selected) {
		selected = p.TouchKeyboardSchemes.FirstEnabled()
	}
	p.TouchKeyboardSchemes.Selected = &selected
	rememberChinese := func() {
		if chinese, ok := prefs.ChineseSchemeOf(p.Scheme); ok {
			p.LastChineseScheme = &chinese
		}
	}
	setChinese := func(scheme prefs.InputScheme, chinese prefs.ChineseScheme) {
		p.Scheme = scheme
		p.LastChineseScheme = &chinese
	}
	p.TouchKeyboardLayout = prefs.TouchLayoutTwentySixKey
	switch selected {
	case prefs.TouchSchemeXiaohe, prefs.TouchSchemeZiranma, prefs.TouchSchemeMicrosoft, prefs.TouchSchemeShoudao:
		setChinese(prefs.InputSchemeShuangpin, prefs.ChineseSchemeShuangpin)
		switch selected {
		case prefs.TouchSchemeXiaohe:
			p.ShuangpinProfile = prefs.ShuangpinXiaohe
		case prefs.TouchSchemeZiranma:
			p.ShuangpinProfile = prefs.ShuangpinZiranma
		case prefs.TouchSchemeMicrosoft:
			p.ShuangpinProfile = prefs.ShuangpinMicrosoft
		case prefs.TouchSchemeShoudao:
			p.ShuangpinProfile = prefs.ShuangpinShoudao
		}
	case prefs.TouchSchemeJapanese, prefs.TouchSchemeJapaneseNineKey:
		rememberChinese()
		p.Scheme = prefs.InputSchemeJapanese
		if selected == prefs.TouchSchemeJapaneseNineKey {
			p.TouchKeyboardLayout = prefs.TouchLayoutNineKey
		}
	case prefs.TouchSchemeKorean:
		rememberChinese()
		p.Scheme = prefs.InputSchemeKorean
	case prefs.TouchSchemeVietnamese:
		rememberChinese()
		p.Scheme = prefs.InputSchemeVietnamese
	case prefs.TouchSchemeTibetan:
		rememberChinese()
		p.Scheme = prefs.InputSchemeTibetan
	case prefs.TouchSchemeCantonese, prefs.TouchSchemeCantoneseShuangpin:
		setChinese(prefs.InputSchemeCantonese, prefs.ChineseSchemeCantonese)
	case prefs.TouchSchemeZhuyin, prefs.TouchSchemeZhuyinNineKey:
		setChinese(prefs.InputSchemeZhuyin, prefs.ChineseSchemeZhuyin)
		if selected == prefs.TouchSchemeZhuyinNineKey {
			p.TouchKeyboardLayout = prefs.TouchLayoutNineKey
		}
	case prefs.TouchSchemeStroke:
		setChinese(prefs.InputSchemeStroke, prefs.ChineseSchemeStroke)
	case prefs.TouchSchemeWubi:
		setChinese(prefs.InputSchemeWubi, prefs.ChineseSchemeWubi)
	default:
		setChinese(prefs.InputSchemeQuanpin, prefs.ChineseSchemeQuanpin)
		switch selected {
		case prefs.TouchSchemeNineKey:
			p.TouchKeyboardLayout = prefs.TouchLayoutNineKey
		case prefs.TouchSchemeFourteenKey:
			p.TouchKeyboardLayout = prefs.TouchLayoutFourteenKey
		case prefs.TouchSchemeEighteenKey:
			p.TouchKeyboardLayout = prefs.TouchLayoutEighteenKey
		case prefs.TouchSchemeNineKeyShuangpin:
			p.TouchKeyboardLayout = prefs.TouchLayoutNineKeyShuangpin
		case prefs.TouchSchemeHandwriting:
			p.TouchKeyboardLayout = prefs.TouchLayoutHandwriting
		}
	}
	return true
}
