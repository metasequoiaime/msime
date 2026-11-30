package svc

import (
	"msime/core/base/serde"
	"msime/core/edition"
	"msime/core/prefs"
)

// dictionaryHostOptions 对应 HostOptions 的完整反序列化契约；词库请求不走运行时偏好救援路径。
type dictionaryHostOptions struct {
	_                             serde.Serde       `serde:"HostOptions,deny_unknown_fields"`
	APIVersion                    uint32            `serde:"api_version"`
	Resources                     string            `serde:"resources"`
	HelpcodeFallbackResources     *string           `serde:"helpcode_fallback_resources"`
	UserData                      string            `serde:"user_data"`
	Cache                         string            `serde:"cache"`
	Dictionaries                  string            `serde:"dictionaries"`
	Preferences                   prefs.Preferences `serde:"preferences"`
	PreferencesDirectory          *string           `serde:"preferences_directory"`
	PhrasePreedit                 *bool             `serde:"phrase_preedit"`
	SelectionStatistics           *bool             `serde:"selection_statistics"`
	KeyboardReranker              *bool             `serde:"keyboard_reranker"`
	RerankModels                  *string           `serde:"rerank_models"`
	PauseRerank                   *bool             `serde:"pause_rerank"`
	QuickPhraseCandidates         *bool             `serde:"quick_phrase_candidates"`
	KoreanRomaja                  *bool             `serde:"korean_romaja"`
	ClipboardHistoryPath          *string           `serde:"clipboard_history_path"`
	OnlineProviderSocket          *string           `serde:"online_provider_socket"`
	TranslationProviderSocket     *string           `serde:"translation_provider_socket"`
	CloudDictionaryProviderSocket *string           `serde:"cloud_dictionary_provider_socket"`
	CloudClipboardProviderSocket  *string           `serde:"cloud_clipboard_provider_socket"`
	VoiceProviderSocket           *string           `serde:"voice_provider_socket"`
	SentenceModel                 *string           `serde:"sentence_model"`
	SettledModel                  *string           `serde:"settled_model"`
	SoundPacks                    *string           `serde:"sound_packs"`
	PluginPacks                   *string           `serde:"plugin_packs"`
	LanguageDictionaries          *string           `serde:"language_dictionaries"`
	Edition                       *string           `serde:"edition"`
	ReadOnlyState                 *bool             `serde:"read_only_state"`
}

func (options dictionaryHostOptions) edition() *edition.Edition {
	if options.Edition == nil {
		return edition.Full()
	}
	return edition.ByID(*options.Edition)
}
