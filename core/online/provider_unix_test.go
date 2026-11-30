//go:build unix

package online

import (
	"strconv"
	"testing"
)

func TestParseResponseAddsValidatedCloudCandidate(t *testing.T) {
	cloud := "{" + `"data":["合成云候选"]` + "}"
	request := query{
		CloudEligible:   true,
		CloudCandidates: true,
		CloudRequest: &cloudHTTPRequest{
			URL:              "https://cloud.example.invalid/candidates?q=nihao",
			Method:           "GET",
			Headers:          map[string]string{},
			TimeoutMS:        2000,
			ConnectTimeoutMS: 2000,
			MaxResponseBytes: 256 * 1024,
			ProviderID:       "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
			CacheKey:         "abcdef0123456789abcdef0123456789abcdef0123456789abcdef0123456789",
			ResponseFormat:   "json_path",
			ResponsePath:     "data.0",
		},
	}
	got := parseResponse([]byte(`{"candidates":[],"cloud_response":`+quote(cloud)+`}`), request)
	if len(got) != 1 || got[0].Text != "合成云候选" || got[0].Source != 0 {
		t.Fatalf("candidates = %+v", got)
	}
}

func quote(value string) string {
	return strconv.Quote(value)
}
