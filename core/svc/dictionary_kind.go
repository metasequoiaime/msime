package svc

// SerdeVariants 同时保留 serde 单元枚举的字符串和单成员对象形式。
type dictionaryKind string

func (dictionaryKind) SerdeVariants() []string {
	return []string{"pinyin", "wubi", "quick_phrase", "english", "wubi98", "cantonese", "wubixsj"}
}

type dictionaryLookupKind string

func (dictionaryLookupKind) SerdeVariants() []string {
	return []string{"japanese", "cantonese", "zhuyin", "stroke", "korean_hanja", "pinyin", "wubi", "quick_phrase", "english", "wubi98", "wubixsj"}
}
