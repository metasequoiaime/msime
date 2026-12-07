package svc

import (
	"msime/core/dictionary"
)

// validateDictionaryEntryGo 是设置页和导入预览共用的无状态 Go 校验器。
func validateDictionaryEntryGo(entry DictionaryValidationEntry) (DictionaryValidationEntry, error) {
	validated, err := dictionary.Validate(dictionary.Entry{Kind: entry.Kind, Key: entry.Key, Value: entry.Value, Weight: entry.Weight})
	if err != nil {
		return DictionaryValidationEntry{}, err
	}
	return DictionaryValidationEntry{Kind: validated.Kind, Key: validated.Key, Value: validated.Value, Weight: validated.Weight}, nil
}

func dictionaryValidation(entry DictionaryValidationEntry) (DictionaryValidationEntry, error) {
	return validateDictionaryEntryGo(entry)
}
