package update

import (
	"context"
	"net/http"

	"msime/core/netx"
	"msime/core/prefs"
)

const userAgent = "msime-client"

// Check 从 GitHub 读取发布列表并执行更新选择。调用方负责把网络请求放在工作线程，并在 Profile 中设置十秒总超时。
func Check(ctx context.Context, client *netx.Client, request CheckRequest, currentRun *uint64) (CheckResult, error) {
	_, channel, ok := ValidateRequest(request)
	if !ok {
		return CheckResult{}, ErrInvalid
	}
	if client == nil {
		return CheckResult{}, ErrUnavailable
	}
	releaseList, found, err := fetch(ctx, client, ReleaseListURL)
	if err != nil || !found {
		return CheckResult{}, ErrUnavailable
	}
	releases, err := parseReleaseList(releaseList)
	if err != nil {
		return CheckResult{}, ErrUnavailable
	}
	if channel == prefs.UpdateChannelNightly {
		nightly, found, err := fetch(ctx, client, NightlyReleaseURL)
		if err != nil {
			return CheckResult{}, ErrUnavailable
		}
		if found {
			var release map[string]any
			if decodeJSON(nightly, &release) != nil || release == nil {
				return CheckResult{}, ErrUnavailable
			}
			if !containsNightly(releases) {
				releases = append(releases, release)
			}
		}
	}
	return EvaluateObjects(releases, request, currentRun)
}

func fetch(ctx context.Context, client *netx.Client, target string) ([]byte, bool, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, false, err
	}
	request.Header.Set("Accept", "application/vnd.github+json")
	request.Header.Set("Cache-Control", "no-cache")
	request.Header.Set("User-Agent", userAgent)
	response, err := client.Do(request)
	if err != nil {
		return nil, false, err
	}
	if response.StatusCode == http.StatusNotFound {
		_ = response.Body.Close()
		return nil, false, nil
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		_ = response.Body.Close()
		return nil, false, ErrUnavailable
	}
	if response.ContentLength > maxReleaseListBytes {
		_ = response.Body.Close()
		return nil, false, ErrUnavailable
	}
	body, err := netx.ReadBounded(response, maxReleaseListBytes)
	if err != nil {
		return nil, false, err
	}
	return body, true, nil
}

func containsNightly(releases []map[string]any) bool {
	for _, release := range releases {
		if stringField(release, "tag_name") == "nightly" {
			return true
		}
	}
	return false
}
