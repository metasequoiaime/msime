package update

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"

	"msime/core/prefs"
)

const (
	// ReleaseListURL 是共用仓库的发布列表接口。
	ReleaseListURL = "https://api.github.com/repos/metasequoiaime/msime/releases?per_page=100"
	// NightlyReleaseURL 是滚动 nightly 发布的固定查询地址。
	NightlyReleaseURL = "https://api.github.com/repos/metasequoiaime/msime/releases/tags/nightly"
	// ReleasesPageURL 是允许展示给用户的发布页前缀。
	ReleasesPageURL     = "https://github.com/metasequoiaime/msime/releases"
	maxReleaseListBytes = 16 * 1024 * 1024
)

// ReleaseUpdate 是设置页展示和比较时使用的发布信息。
type ReleaseUpdate struct {
	Version         Version             `json:"version"`
	ReleaseURL      string              `json:"release_url"`
	InstallerName   *string             `json:"installer_name"`
	InstallerSHA256 *string             `json:"installer_sha256"`
	Signed          *bool               `json:"signed"`
	Channel         prefs.UpdateChannel `json:"channel"`
	BuildRun        *uint64             `json:"build_run"`
}

// CheckResult 是 update_check 的响应值。
type CheckResult struct {
	Status string         `json:"status"`
	Update *ReleaseUpdate `json:"update,omitempty"`
}

// CheckRequest 是 update_check 的请求。
type CheckRequest struct {
	Platform       string  `json:"platform"`
	CurrentVersion string  `json:"current_version"`
	Edition        *string `json:"edition,omitempty"`
	Arch           *string `json:"arch,omitempty"`
	Channel        *string `json:"channel,omitempty"`
}

// EffectiveChannel 返回请求实际使用的通道。windows7 永远只看正式发布。
func (r CheckRequest) EffectiveChannel() (prefs.UpdateChannel, bool) {
	channel := prefs.UpdateChannelStable
	if r.Channel != nil {
		var ok bool
		channel, ok = prefs.ParseUpdateChannel(*r.Channel)
		if !ok {
			return 0, false
		}
	}
	if r.Platform == "windows7" {
		return prefs.UpdateChannelStable, true
	}
	return channel, true
}

// ValidateRequest 验证请求并解析当前版本。
func ValidateRequest(r CheckRequest) (Version, prefs.UpdateChannel, bool) {
	if r.Platform == "" || len(r.Platform) > 32 {
		return Version{}, 0, false
	}
	current, ok := ParseVersion(r.CurrentVersion)
	if !ok {
		return Version{}, 0, false
	}
	channel, ok := r.EffectiveChannel()
	return current, channel, ok
}

// EvaluateUpdate 在已取得的发布列表上执行完整的选择和比较规则。
func EvaluateUpdate(releaseList []byte, request CheckRequest, currentRun *uint64) (CheckResult, error) {
	if _, _, ok := ValidateRequest(request); !ok {
		return CheckResult{}, ErrInvalid
	}
	releases, err := parseReleaseList(releaseList)
	if err != nil {
		return CheckResult{}, ErrUnavailable
	}
	return evaluateReleases(releases, request, currentRun), nil
}

// EvaluateObjects 供网络层在已经解码 nightly 后合并列表使用。
func EvaluateObjects(releases []map[string]any, request CheckRequest, currentRun *uint64) (CheckResult, error) {
	if _, _, ok := ValidateRequest(request); !ok {
		return CheckResult{}, ErrInvalid
	}
	return evaluateReleases(releases, request, currentRun), nil
}

// IsNewerBuild 判断发布是否比当前运行构建新。
func IsNewerBuildResult(release ReleaseUpdate, current Version, currentRun *uint64) bool {
	return IsNewerBuild(release.Version, release.BuildRun, current, currentRun)
}

var (
	ErrInvalid     = fmt.Errorf("invalid update check request")
	ErrUnavailable = fmt.Errorf("the release list is unavailable")
)

func parseReleaseList(data []byte) ([]map[string]any, error) {
	var releases []map[string]any
	if err := decodeJSON(data, &releases); err != nil {
		return nil, err
	}
	if releases == nil {
		return nil, fmt.Errorf("release list is not an array")
	}
	return releases, nil
}

func decodeJSON(data []byte, value any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := decoder.Decode(value); err != nil {
		return err
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil {
			return fmt.Errorf("trailing JSON value")
		}
		return err
	}
	return nil
}

func evaluateReleases(releases []map[string]any, request CheckRequest, currentRun *uint64) CheckResult {
	current, channel, _ := ValidateRequest(request)
	update, ok := SelectChannelRelease(releases, request.Platform, request.Edition, request.Arch, channel)
	if !ok {
		return CheckResult{Status: "none"}
	}
	status := "current"
	if IsNewerBuildResult(update, current, currentRun) {
		status = "available"
	}
	return CheckResult{Status: status, Update: &update}
}

// SelectPlatformRelease 选择稳定通道的最新发布。
func SelectPlatformRelease(releases []map[string]any, platform string, edition, arch *string) (ReleaseUpdate, bool) {
	return SelectChannelRelease(releases, platform, edition, arch, prefs.UpdateChannelStable)
}

// SelectChannelRelease 选择请求通道中版本号和运行编号最大的发布。
func SelectChannelRelease(releases []map[string]any, platform string, edition, arch *string, channel prefs.UpdateChannel) (ReleaseUpdate, bool) {
	if platform == "windows7" {
		channel = prefs.UpdateChannelStable
	}
	prefix := platform + "-"
	var newest ReleaseUpdate
	found := false
	for _, release := range releases {
		if boolField(release, "draft") {
			continue
		}
		if stringField(release, "tag_name") == "nightly" {
			if channel == prefs.UpdateChannelNightly {
				if update, ok := nightlyRelease(release, platform, edition, arch); ok && (!found || compareBuild(update, newest) > 0) {
					newest, found = update, true
				}
			}
			continue
		}
		tag, ok := stripPrefix(stringField(release, "tag_name"), prefix)
		if !ok {
			continue
		}
		releaseChannel := prefs.UpdateChannelStable
		if boolField(release, "prerelease") {
			if channel == prefs.UpdateChannelStable || !isBetaTag(tag) {
				continue
			}
			releaseChannel = prefs.UpdateChannelBeta
		}
		htmlURL := stringField(release, "html_url")
		version, ok := validateRelease(tag, htmlURL)
		if !ok {
			continue
		}
		version.Channel = releaseChannel
		version.BuildRun = buildMarkerRun(stringFieldPtr(release, "body"))
		assets := releaseAssets(release)
		switch platform {
		case "linux", "windows":
			installer := platformInstaller(platform, assets, edition, arch)
			if installer != nil {
				version.InstallerName = &installer.Name
				version.InstallerSHA256 = installer.SHA256
			}
			signed := false
			version.Signed = &signed
		case "windows7":
			if tag != "v"+version.Version.Display || htmlURL != ReleasesPageURL+"/tag/windows7-"+tag {
				continue
			}
			installer := windows7Installer(assets, edition, arch, version.Version.Display)
			if installer == nil {
				continue
			}
			version.InstallerName = &installer.Name
			version.InstallerSHA256 = installer.SHA256
			signed := false
			version.Signed = &signed
		}
		if !found || compareBuild(version, newest) > 0 {
			newest, found = version, true
		}
	}
	return newest, found
}

type releaseAsset struct {
	Name   string
	SHA256 *string
}

func platformInstaller(platform string, assets []map[string]any, edition, arch *string) *releaseAsset {
	switch platform {
	case "linux":
		return linuxPackage(assets, edition, arch)
	case "windows":
		prefix, ok := editionInstallerPrefix(edition)
		if !ok {
			return nil
		}
		return selectUniqueAsset(assets, func(name string) bool { return windowsInstallerMatches(name, prefix) })
	default:
		return nil
	}
}

func windows7Installer(assets []map[string]any, edition, arch *string, version string) *releaseAsset {
	prefix, ok := editionInstallerPrefix(edition)
	if !ok || arch == nil {
		return nil
	}
	suffix := ""
	switch *arch {
	case "x86_64", "x64":
		suffix = "x64"
	case "x86", "i686":
		suffix = "x86"
	default:
		return nil
	}
	expected := prefix + version + "_win7_" + suffix + ".exe"
	return selectUniqueAsset(assets, func(name string) bool { return strings.EqualFold(name, expected) })
}

func linuxPackage(assets []map[string]any, edition, arch *string) *releaseAsset {
	filtered := make([]map[string]any, 0, len(assets))
	full := edition == nil || *edition == "full"
	for _, asset := range assets {
		name := stringField(asset, "name")
		if name == "" {
			continue
		}
		if full && isOtherEditionLinuxPackage(name) {
			continue
		}
		if deb, tar, ok := linuxPackageArchitecture(arch); ok && !strings.HasSuffix(name, "_"+deb+".deb") && !strings.HasSuffix(name, "-linux-"+tar+".tar.gz") {
			continue
		}
		filtered = append(filtered, asset)
	}
	if full {
		if installer := selectUniqueAsset(filtered, func(name string) bool { return fullLinuxPackageMatches(name, ".deb") }); installer != nil {
			return installer
		}
		return selectUniqueAsset(filtered, func(name string) bool { return fullLinuxPackageMatches(name, ".tar.gz") })
	}
	if edition == nil || !isEditionID(*edition) {
		return nil
	}
	if installer := selectUniqueAsset(filtered, func(name string) bool { return editionDebMatches(name, *edition) }); installer != nil {
		return installer
	}
	return selectUniqueAsset(filtered, func(name string) bool { return editionTarballMatches(name, *edition) })
}

func selectUniqueAsset(assets []map[string]any, match func(string) bool) *releaseAsset {
	var selected *releaseAsset
	for _, asset := range assets {
		name := stringField(asset, "name")
		if name == "" || !match(name) {
			continue
		}
		if selected != nil {
			return nil
		}
		selected = &releaseAsset{Name: name, SHA256: githubDigest(asset["digest"])}
	}
	return selected
}

func nightlyRelease(release map[string]any, platform string, edition, arch *string) (ReleaseUpdate, bool) {
	if stringField(release, "html_url") != ReleasesPageURL+"/tag/nightly" {
		return ReleaseUpdate{}, false
	}
	state, ok := nightlyState(stringField(release, "body"))
	if !ok || numberField(state, "version") != 1 {
		return ReleaseUpdate{}, false
	}
	platforms, ok := objectField(state, "platforms")
	if !ok {
		return ReleaseUpdate{}, false
	}
	build, ok := objectField(platforms, platform)
	if !ok {
		return ReleaseUpdate{}, false
	}
	versionText := stringField(build, "version")
	version, ok := ParseVersion(versionText)
	if !ok || version.Display != versionText {
		return ReleaseUpdate{}, false
	}
	update := ReleaseUpdate{Version: version, ReleaseURL: ReleasesPageURL + "/tag/nightly", Channel: prefs.UpdateChannelNightly, BuildRun: positiveNumberPtr(build, "run")}
	if platform == "linux" || platform == "windows" {
		published := releaseAssets(release)
		canonical := make([]map[string]any, 0)
		actual := make(map[string]string)
		files, _ := arrayField(build, "files")
		for _, file := range files {
			name, sha := stringField(file, "name"), stringField(file, "sha256")
			if !isLowercaseSHA256(sha) || !allInstallerChars(name) {
				continue
			}
			publishedAsset := findAsset(published, name)
			if publishedAsset == nil {
				continue
			}
			if digest := stringField(publishedAsset, "digest"); digest != "" && digest != "sha256:"+sha {
				continue
			}
			base, ok := stripNightlyInfix(name)
			if !ok {
				base = name
			}
			canonical = append(canonical, map[string]any{"name": base, "digest": "sha256:" + sha})
			actual[base] = name
		}
		installer := platformInstaller(platform, canonical, edition, arch)
		if installer != nil {
			name := actual[installer.Name]
			update.InstallerName = &name
			update.InstallerSHA256 = installer.SHA256
		}
		signed := false
		update.Signed = &signed
	}
	return update, true
}

func nightlyState(body string) (map[string]any, bool) {
	const marker = "<!-- msime-nightly-state\n"
	start := strings.Index(body, marker)
	if start < 0 {
		return nil, false
	}
	start += len(marker)
	rest := body[start:]
	end := strings.Index(rest, "\n-->")
	if end < 0 {
		return nil, false
	}
	var state map[string]any
	if decodeJSON([]byte(rest[:end]), &state) != nil {
		return nil, false
	}
	return state, state != nil
}

func buildMarkerRun(body *string) *uint64 {
	if body == nil {
		return nil
	}
	lines := strings.Split(strings.TrimRight(*body, " \t\r\n"), "\n")
	if len(lines) == 0 {
		return nil
	}
	line := strings.TrimSuffix(lines[len(lines)-1], "\r")
	const marker = "<!-- msime-build "
	if !strings.HasPrefix(line, marker) || !strings.HasSuffix(line, " -->") {
		return nil
	}
	var payload struct {
		Run json.Number `json:"run"`
	}
	if json.Unmarshal([]byte(strings.TrimSuffix(strings.TrimPrefix(line, marker), " -->")), &payload) != nil {
		return nil
	}
	run := updateNumber(payload.Run)
	if run == 0 {
		return nil
	}
	return &run
}

func validateRelease(tag, htmlURL string) (ReleaseUpdate, bool) {
	if !validHTTPSReleaseURL(htmlURL) || !strings.HasPrefix(htmlURL, ReleasesPageURL+"/tag/") {
		return ReleaseUpdate{}, false
	}
	version, ok := ParseVersion(tag)
	if !ok {
		return ReleaseUpdate{}, false
	}
	return ReleaseUpdate{Version: version, ReleaseURL: htmlURL, Channel: prefs.UpdateChannelStable}, true
}

func validHTTPSReleaseURL(value string) bool {
	return strings.HasPrefix(value, "https://") && !strings.ContainsAny(value, " \t\r\n\"'`<>\\|&")
}

func isBetaTag(tag string) bool {
	base, ok := strings.CutSuffix(tag, "-beta")
	if !ok {
		return false
	}
	base, ok = strings.CutPrefix(base, "v")
	if !ok {
		return false
	}
	version, ok := ParseVersion(base)
	return ok && version.Display == base
}

func stripNightlyInfix(name string) (string, bool) {
	index := strings.LastIndex(name, "-nightly.")
	if index <= 0 {
		return "", false
	}
	stem, rest := name[:index], name[index+len("-nightly."):]
	run, rest, ok := strings.Cut(rest, ".")
	if !ok || !digits(run) {
		return "", false
	}
	attempt, extension, ok := strings.Cut(rest, ".")
	if !ok || !digits(attempt) || extension == "" || !allASCIIAlnum(extension) {
		return "", false
	}
	return stem + "." + extension, true
}

func editionInstallerPrefix(edition *string) (string, bool) {
	id := "full"
	if edition != nil {
		id = *edition
	}
	if !isEditionID(id) {
		return "", false
	}
	return "MetasequoiaIME-" + strings.ToUpper(id[:1]) + id[1:] + "_Setup_v", true
}

func isEditionID(id string) bool {
	if id == "" || id[0] < 'a' || id[0] > 'z' {
		return false
	}
	for i := range len(id) {
		if (id[i] < 'a' || id[i] > 'z') && (id[i] < '0' || id[i] > '9') {
			return false
		}
	}
	return true
}

func windowsInstallerMatches(name, prefix string) bool {
	rest, ok := cutPrefixFold(name, prefix)
	if !ok {
		return false
	}
	middle, ok := cutSuffixFold(rest, ".exe")
	return ok && middle != "" && allInstallerChars(middle)
}

func fullLinuxPackageMatches(name, suffix string) bool {
	stem, ok := cutSuffixFold(name, suffix)
	if !ok || stem == "" || !isASCIIAlnum(stem[0]) {
		return false
	}
	return allPackageChars(stem[1:])
}

func editionDebMatches(name, id string) bool {
	rest, ok := cutPrefixFold(name, "msime-linux-"+id+"_")
	if !ok {
		return false
	}
	middle, ok := cutSuffixFold(rest, ".deb")
	return ok && middle != "" && allPackageChars(middle)
}

func editionTarballMatches(name, id string) bool {
	rest, ok := cutPrefixFold(name, "msime-linux-"+id+"-")
	if !ok || rest == "" || rest[0] < '0' || rest[0] > '9' {
		return false
	}
	middle, ok := cutSuffixFold(rest, ".tar.gz")
	return ok && middle != "" && allPackageChars(middle[1:])
}

func isOtherEditionLinuxPackage(name string) bool {
	rest, ok := cutPrefixFold(name, "msime-linux-")
	return ok && rest != "" && ((rest[0] >= 'a' && rest[0] <= 'z') || (rest[0] >= 'A' && rest[0] <= 'Z'))
}

func linuxPackageArchitecture(arch *string) (string, string, bool) {
	if arch == nil {
		return "", "", false
	}
	switch *arch {
	case "x86_64":
		return "amd64", "x86_64", true
	case "aarch64":
		return "arm64", "aarch64", true
	default:
		return "", "", false
	}
}

func isLowercaseSHA256(value string) bool {
	return len(value) == 64 && allHexLower(value)
}

func githubDigest(value any) *string {
	text, ok := value.(string)
	if !ok || !strings.HasPrefix(text, "sha256:") || !isLowercaseSHA256(text[7:]) {
		return nil
	}
	digest := text[7:]
	return &digest
}

func compareBuild(left, right ReleaseUpdate) int {
	if result := CompareVersions(left.Version, right.Version); result != 0 {
		return result
	}
	var leftRun, rightRun uint64
	if left.BuildRun != nil {
		leftRun = *left.BuildRun
	}
	if right.BuildRun != nil {
		rightRun = *right.BuildRun
	}
	if leftRun < rightRun {
		return -1
	}
	if leftRun > rightRun {
		return 1
	}
	return 0
}

func releaseAssets(release map[string]any) []map[string]any {
	assets, _ := arrayField(release, "assets")
	return assets
}

func findAsset(assets []map[string]any, name string) map[string]any {
	for _, asset := range assets {
		if stringField(asset, "name") == name {
			return asset
		}
	}
	return nil
}

func stringField(object map[string]any, key string) string {
	value, _ := object[key].(string)
	return value
}

func stringFieldPtr(object map[string]any, key string) *string {
	value, ok := object[key].(string)
	if !ok {
		return nil
	}
	return &value
}

func boolField(object map[string]any, key string) bool {
	value, _ := object[key].(bool)
	return value
}

func numberField(object map[string]any, key string) uint64 {
	value, _ := object[key].(json.Number)
	return updateNumber(value)
}

func positiveNumberPtr(object map[string]any, key string) *uint64 {
	value := numberField(object, key)
	if value == 0 {
		return nil
	}
	return &value
}

func updateNumber(value json.Number) uint64 {
	parsed, err := strconv.ParseUint(string(value), 10, 64)
	if err != nil || parsed == 0 {
		return 0
	}
	return parsed
}

func objectField(object map[string]any, key string) (map[string]any, bool) {
	value, ok := object[key].(map[string]any)
	return value, ok
}

func arrayField(object map[string]any, key string) ([]map[string]any, bool) {
	switch values := object[key].(type) {
	case []map[string]any:
		return values, true
	case []any:
		result := make([]map[string]any, 0, len(values))
		for _, value := range values {
			if object, ok := value.(map[string]any); ok {
				result = append(result, object)
			}
		}
		return result, true
	default:
		return nil, false
	}
}

func stripPrefix(value, prefix string) (string, bool) {
	if !strings.HasPrefix(value, prefix) {
		return "", false
	}
	return value[len(prefix):], true
}

func cutPrefixFold(value, prefix string) (string, bool) {
	if len(value) < len(prefix) || !strings.EqualFold(value[:len(prefix)], prefix) {
		return "", false
	}
	return value[len(prefix):], true
}

func cutSuffixFold(value, suffix string) (string, bool) {
	if len(value) < len(suffix) || !strings.EqualFold(value[len(value)-len(suffix):], suffix) {
		return "", false
	}
	return value[:len(value)-len(suffix)], true
}

func allInstallerChars(value string) bool {
	for _, char := range value {
		if !(char >= 'A' && char <= 'Z' || char >= 'a' && char <= 'z' || char >= '0' && char <= '9' || strings.ContainsRune("_.-", char)) {
			return false
		}
	}
	return true
}

func allPackageChars(value string) bool {
	for _, char := range value {
		if !(char >= 'A' && char <= 'Z' || char >= 'a' && char <= 'z' || char >= '0' && char <= '9' || strings.ContainsRune("_.+~-", char)) {
			return false
		}
	}
	return true
}

func allASCIIAlnum(value string) bool {
	for _, char := range value {
		if !(char >= 'A' && char <= 'Z' || char >= 'a' && char <= 'z' || char >= '0' && char <= '9') {
			return false
		}
	}
	return true
}

func isASCIIAlnum(value byte) bool {
	return value >= 'A' && value <= 'Z' || value >= 'a' && value <= 'z' || value >= '0' && value <= '9'
}

func allHexLower(value string) bool {
	for i := range len(value) {
		if !(value[i] >= '0' && value[i] <= '9' || value[i] >= 'a' && value[i] <= 'f') {
			return false
		}
	}
	return true
}

func digits(value string) bool {
	if value == "" {
		return false
	}
	for i := range len(value) {
		if value[i] < '0' || value[i] > '9' {
			return false
		}
	}
	return true
}
