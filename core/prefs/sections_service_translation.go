package prefs

import (
	"strings"

	"msime/core/base/sjson"
	"msime/core/base/text"
	"msime/core/base/weburl"
)

// ---- endpoint and credential checks of crates/client-core/src/translation.rs ----

// UsableCredential is usable_credential (translation.rs:162-167, the same as engine-runtime prefs/migrations.rs:188-193): after trimming spaces, tabs and line breaks the value is not empty, not a <placeholder> and not a FAKESECRET_ test value.
func UsableCredential(value string) bool {
	trimmed := strings.Trim(value, " \t\r\n")
	return trimmed != "" && !(strings.HasPrefix(trimmed, "<") && strings.HasSuffix(trimmed, ">")) && !strings.HasPrefix(trimmed, "FAKESECRET_")
}

// IsValidCredential is is_valid_credential (translation.rs:169-171): a usable credential of at most 4096 bytes without control characters.
func IsValidCredential(value string) bool {
	return UsableCredential(value) && text.IsBoundedText(value, 4096)
}

// IsSecureEndpoint is is_secure_endpoint (translation.rs:224-245): credentials and private input travel only over TLS (an https endpoint of ValidEndpointShape) or to a local service (http to localhost, 127.0.0.1 or [::1] without user information or fragment). At most 2048 bytes without control characters.
func IsSecureEndpoint(endpoint string) bool {
	if !text.IsBoundedText(endpoint, 2048) {
		return false
	}
	url, err := weburl.Parse(endpoint)
	if err != nil {
		return false
	}
	switch url.Scheme() {
	case "https":
		return ValidEndpointShape(endpoint, url, "https")
	case "http":
		_, password := url.Password()
		_, fragment := url.Fragment()
		host, ok := url.Host()
		return url.Username() == "" && !password && !fragment && ok && (host == "localhost" || host == "127.0.0.1" || host == "[::1]" || host == "::1")
	}
	return false
}

// IsSupportedEndpoint is is_supported_endpoint (translation.rs:247-249), the custom translation endpoint rule: IsSecureEndpoint.
func IsSupportedEndpoint(endpoint string) bool {
	return IsSecureEndpoint(endpoint)
}

// EndpointIssue is endpoint_issue (translation.rs:251-282): the problem the settings page shows under the custom translation endpoint, empty when there is none. It copies the shared settings' translationEndpointIssue (packages/ui/src/settings/translation-validation.ts) rule by rule; it decides only the message, whether the endpoint can be saved is IsSupportedEndpoint's answer.
func EndpointIssue(endpoint string) string {
	const malformed = "请填写以 http:// 或 https:// 开头的完整接口地址。"
	if endpoint == "" {
		return "请填写完整的接口地址。"
	}
	if len(endpoint) > 2048 {
		return "接口地址过长。"
	}
	if strings.ContainsFunc(endpoint, func(r rune) bool { return r <= '\u001f' || r == '\u007f' }) {
		return "接口地址不能包含控制字符。"
	}
	url, err := weburl.Parse(endpoint)
	if err != nil {
		return malformed
	}
	// new URL's username, password, hash and hostname count as absent when they are empty strings.
	password, _ := url.Password()
	fragment, _ := url.Fragment()
	host, _ := url.Host()
	if url.Username() != "" || password != "" || fragment != "" || host == "" {
		return "接口地址不能包含凭据或片段。"
	}
	switch url.Scheme() {
	case "https":
		return ""
	case "http":
		if host == "localhost" || host == "127.0.0.1" || host == "[::1]" {
			return ""
		}
		return "远程翻译服务必须使用 HTTPS；HTTP 仅支持本机回环地址。"
	}
	return malformed
}

// ---- CustomTranslationPreferences ----

// CustomTranslationPreferences is custom_translation (preferences.rs:1931-1939): a DeepL or DeepLX compatible endpoint and its key. Every member has a field default and the zero value is the default.
type CustomTranslationPreferences struct {
	Enabled  bool   `json:"enabled"`
	Endpoint string `json:"endpoint"`
	APIKey   string `json:"api_key"`
}

// Validate is the custom_translation check of Preferences::validate (preferences.rs:3930-3936, PreferencesError::InvalidCustomTranslation): a key of at most 4096 bytes without control characters, and an empty or supported endpoint.
func (p CustomTranslationPreferences) Validate() bool {
	return text.IsBoundedText(p.APIKey, 4096) && (p.Endpoint == "" || IsSupportedEndpoint(p.Endpoint))
}

func (p *CustomTranslationPreferences) UnmarshalJSON(data []byte) error {
	type plain CustomTranslationPreferences
	var v plain
	if err := sjson.Unmarshal(data, &v); err != nil {
		return err
	}
	*p = CustomTranslationPreferences(v)
	return nil
}

// ---- TencentTmtPreferences ----

// TencentTmtPreferences is tencent_tmt (preferences.rs:1941-1948, Default at :1958-1967), #[serde(default)]: Tencent Cloud machine translation, on by default in the ap-guangzhou region.
type TencentTmtPreferences struct {
	Enabled   bool   `json:"enabled"`
	SecretID  string `json:"secret_id"`
	SecretKey string `json:"secret_key"`
	Region    string `json:"region"`
}

// DefaultTencentTmtPreferences is TencentTmtPreferences::default.
func DefaultTencentTmtPreferences() TencentTmtPreferences {
	return TencentTmtPreferences{Enabled: true, Region: "ap-guangzhou"}
}

// Validate is the tencent_tmt check of Preferences::validate (preferences.rs:3909-3917, PreferencesError::InvalidTencentTmt): an ASCII identifier secret id of at most 4096 bytes, a secret key of at most 4096 bytes without control characters, and a region of at most 64 ASCII letters, digits and dashes.
func (p TencentTmtPreferences) Validate() bool {
	return len(p.SecretID) <= 4096 && text.IsBoundedText(p.SecretKey, 4096) && text.IsASCIIIdentifier(p.SecretID) && len(p.Region) <= 64 && text.IsASCIIAlphanumericDash(p.Region)
}

// UnmarshalJSON starts from the default, as #[serde(default)] does.
func (p *TencentTmtPreferences) UnmarshalJSON(data []byte) error {
	type plain TencentTmtPreferences
	v := plain(DefaultTencentTmtPreferences())
	if err := sjson.Unmarshal(data, &v); err != nil {
		return err
	}
	*p = TencentTmtPreferences(v)
	return nil
}

// ---- NiuTransPreferences ----

// NiuTransPreferences is niutrans (preferences.rs:1950-1956), #[serde(default)]. The zero value is the default.
type NiuTransPreferences struct {
	Enabled bool   `json:"enabled"`
	AppID   string `json:"app_id"`
	APIKey  string `json:"apikey"`
}

// Validate is the niutrans check of Preferences::validate (preferences.rs:3918-3927, PreferencesError::InvalidNiuTrans): an app id and a key of at most 4096 bytes without control characters, each empty or a usable credential.
func (p NiuTransPreferences) Validate() bool {
	return text.IsBoundedText(p.AppID, 4096) && text.IsBoundedText(p.APIKey, 4096) && (p.AppID == "" || UsableCredential(p.AppID)) && (p.APIKey == "" || UsableCredential(p.APIKey))
}

func (p *NiuTransPreferences) UnmarshalJSON(data []byte) error {
	type plain NiuTransPreferences
	var v plain
	if err := sjson.Unmarshal(data, &v); err != nil {
		return err
	}
	*p = NiuTransPreferences(v)
	return nil
}

// ---- AliyunTranslationPreferences ----

// AliyunRegions, AliyunEditions and AliyunScenes are REGIONS, EDITIONS and SCENES (translation/aliyun.rs:9-18): the ids Aliyun machine translation takes, with their display names.
var (
	AliyunRegions  = [2][2]string{{"cn-hangzhou", "杭州"}, {"cn-hongkong", "香港"}}
	AliyunEditions = [2][2]string{{"general", "通用版"}, {"professional", "专业版"}}
	AliyunScenes   = [6][2]string{
		{"title", "商品标题"},
		{"description", "商品描述"},
		{"communication", "商品沟通"},
		{"medical", "医疗"},
		{"social", "社交"},
		{"finance", "金融"},
	}
)

// AliyunTranslationPreferences is aliyun_translation, translation::aliyun::Preferences (translation/aliyun.rs:20-77), #[serde(default)]: Aliyun machine translation, off by default in cn-hangzhou, general edition, social scene. Left out of the document while it equals the default (IsZero).
type AliyunTranslationPreferences struct {
	Enabled         bool   `json:"enabled"`
	AccessKeyID     string `json:"access_key_id"`
	AccessKeySecret string `json:"access_key_secret"`
	Region          string `json:"region"`
	Edition         string `json:"edition"`
	Scene           string `json:"scene"`
}

// DefaultAliyunTranslationPreferences is aliyun::Preferences::default.
func DefaultAliyunTranslationPreferences() AliyunTranslationPreferences {
	return AliyunTranslationPreferences{Region: "cn-hangzhou", Edition: "general", Scene: "social"}
}

// IsZero is aliyun::Preferences::is_default.
func (p AliyunTranslationPreferences) IsZero() bool {
	return p == DefaultAliyunTranslationPreferences()
}

func sectionsServiceAliyunHas(table [][2]string, id string) bool {
	for _, entry := range table {
		if entry[0] == id {
			return true
		}
	}
	return false
}

func sectionsServiceAllAsterisks(value string) bool {
	return strings.Trim(value, "*") == ""
}

// Issue is aliyun::Preferences::issue (aliyun.rs:43-66): the first problem of the section as the settings page words it, ok false when there is none. An access key id must be an ASCII identifier, a valid credential and not all asterisks; a secret a valid credential and not all asterisks; region, edition and scene one of the tables.
func (p AliyunTranslationPreferences) Issue() (string, bool) {
	if p.AccessKeyID != "" && (!text.IsBoundedASCIIIdentifier(p.AccessKeyID, 4096) || !IsValidCredential(p.AccessKeyID) || sectionsServiceAllAsterisks(p.AccessKeyID)) {
		return "AccessKey ID 只能包含英文字母、数字、- 和 _，不能使用示例占位符", true
	}
	if p.AccessKeySecret != "" && (!IsValidCredential(p.AccessKeySecret) || sectionsServiceAllAsterisks(p.AccessKeySecret)) {
		return "AccessKey Secret 无效，不能使用控制字符或示例占位符", true
	}
	if !sectionsServiceAliyunHas(AliyunRegions[:], p.Region) {
		return "请选择杭州或香港地域", true
	}
	if !sectionsServiceAliyunHas(AliyunEditions[:], p.Edition) {
		return "请选择通用版或专业版", true
	}
	if !sectionsServiceAliyunHas(AliyunScenes[:], p.Scene) {
		return "请选择有效的专业版场景", true
	}
	return "", false
}

// Ready is aliyun::Preferences::ready: no issue and both credentials filled in.
func (p AliyunTranslationPreferences) Ready() bool {
	_, issue := p.Issue()
	return !issue && p.AccessKeyID != "" && p.AccessKeySecret != ""
}

// UnmarshalJSON starts from the default, as #[serde(default)] does.
func (p *AliyunTranslationPreferences) UnmarshalJSON(data []byte) error {
	type plain AliyunTranslationPreferences
	v := plain(DefaultAliyunTranslationPreferences())
	if err := sjson.Unmarshal(data, &v); err != nil {
		return err
	}
	*p = AliyunTranslationPreferences(v)
	return nil
}

// ---- LocalTranslationPreferences ----

// LocalTranslationLanguages is local_translation::LANGUAGES (local_translation.rs:3-57), the PLaMo model card's language catalogue; a free-text prompt cannot stand in for a language code.
var LocalTranslationLanguages = [53][2]string{
	{"zh", "简体中文"},
	{"en", "英语"},
	{"fr", "法语"},
	{"es", "西班牙语"},
	{"ja", "日语"},
	{"ru", "俄语"},
	{"ar", "阿拉伯语"},
	{"ko", "韩语"},
	{"th", "泰语"},
	{"it", "意大利语"},
	{"de", "德语"},
	{"vi", "越南语"},
	{"ms", "马来语"},
	{"id", "印尼语"},
	{"tl", "菲律宾语"},
	{"hi", "印地语"},
	{"zh-Hant", "繁体中文"},
	{"pl", "波兰语"},
	{"nl", "荷兰语"},
	{"km", "高棉语"},
	{"my", "缅甸语"},
	{"fa", "波斯语"},
	{"gu", "古吉拉特语"},
	{"ur", "乌尔都语"},
	{"te", "泰卢固语"},
	{"mr", "马拉地语"},
	{"he", "希伯来语"},
	{"bn", "孟加拉语"},
	{"ta", "泰米尔语"},
	{"kk", "哈萨克语"},
	{"az", "阿塞拜疆语"},
	{"be", "白俄罗斯语"},
	{"bg", "保加利亚语"},
	{"ca", "加泰罗尼亚语"},
	{"ceb", "宿务语"},
	{"et", "爱沙尼亚语"},
	{"eu", "巴斯克语"},
	{"hr", "克罗地亚语"},
	{"hu", "匈牙利语"},
	{"hy", "亚美尼亚语"},
	{"jv", "爪哇语"},
	{"ka", "格鲁吉亚语"},
	{"lt", "立陶宛语"},
	{"lv", "拉脱维亚语"},
	{"ml", "马拉雅拉姆语"},
	{"ne", "尼泊尔语"},
	{"pa", "旁遮普语"},
	{"si", "僧伽罗语"},
	{"sk", "斯洛伐克语"},
	{"sl", "斯洛文尼亚语"},
	{"sr", "塞尔维亚语"},
	{"sw", "斯瓦希里语"},
	{"uz", "乌兹别克语"},
}

// LocalTranslationLanguageName is local_translation::language_name (local_translation.rs:59-64): the display name of a catalogue language, ok false for any other code.
func LocalTranslationLanguageName(code string) (string, bool) {
	for _, entry := range LocalTranslationLanguages {
		if entry[0] == code {
			return entry[1], true
		}
	}
	return "", false
}

// sectionsServiceRetiredLocalTargets are the targets of the earlier draft model (local_translation.rs:89-95): still readable so a model change does not make the whole document invalid, but they cannot be enabled again.
var sectionsServiceRetiredLocalTargets = []string{"pt", "tr", "cs", "uk", "bo", "mn", "ug", "yue"}

// LocalTranslationPreferences is local_translation (local_translation.rs:66-96), #[serde(default)]: the explicit offline translation choice the three desktop hosts share; a missing section stays off and leaves the cloud services alone. Left out of the document while it equals the default (IsZero).
type LocalTranslationPreferences struct {
	Enabled        bool   `json:"enabled"`
	TargetLanguage string `json:"target_language"`
}

// DefaultLocalTranslationPreferences is LocalTranslationPreferences::default: off, English.
func DefaultLocalTranslationPreferences() LocalTranslationPreferences {
	return LocalTranslationPreferences{TargetLanguage: "en"}
}

// IsZero is LocalTranslationPreferences::is_default.
func (p LocalTranslationPreferences) IsZero() bool {
	return p == DefaultLocalTranslationPreferences()
}

// Validate is LocalTranslationPreferences::validate: the target is a catalogue language or one of the retired draft targets. Enabling needs a catalogue language, which apply_selection checks.
func (p LocalTranslationPreferences) Validate() bool {
	_, ok := LocalTranslationLanguageName(p.TargetLanguage)
	return ok || sectionsInputContains(sectionsServiceRetiredLocalTargets, p.TargetLanguage)
}

// ApplyLocalTranslationSelection is local_translation::apply_selection: when local translation is enabled, it makes it the exclusive candidate translation provider while preserving all provider credentials.
func ApplyLocalTranslationSelection(preferences *Preferences, selection LocalTranslationPreferences) error {
	_, languageKnown := LocalTranslationLanguageName(selection.TargetLanguage)
	if !selection.Validate() || (selection.Enabled && !languageKnown) {
		return preferencesFail(PreferencesInvalidLocalTranslation)
	}
	if selection.Enabled {
		preferences.CandidateTranslations = true
		preferences.TranslationAccount = false
		preferences.TencentTmt.Enabled = false
		preferences.Niutrans.Enabled = false
		preferences.CustomTranslation.Enabled = false
		preferences.TranslationAI = false
	}
	preferences.LocalTranslation = selection
	return nil
}

// UnmarshalJSON starts from the default, as #[serde(default)] does.
func (p *LocalTranslationPreferences) UnmarshalJSON(data []byte) error {
	type plain LocalTranslationPreferences
	v := plain(DefaultLocalTranslationPreferences())
	if err := sjson.Unmarshal(data, &v); err != nil {
		return err
	}
	*p = LocalTranslationPreferences(v)
	return nil
}
