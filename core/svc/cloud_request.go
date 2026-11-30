package svc

import (
	"encoding/hex"
	"strings"

	"msime/core/base/text"
	"msime/core/prefs"
	"msime/core/wire"
)

const (
	cloudOnlineQueryLimit = 131072
	cloudQueryInputLimit  = 256
	cloudResponseLimit    = 256 * 1024
)

func init() { addArea("cloud_request", cloudRequestRegister) }

type cloudHTTPQueryRequest struct {
	_                Serde             `serde:"CloudHttpRequest"`
	URL              string            `serde:"url"`
	Method           string            `serde:"method"`
	Headers          map[string]string `serde:"headers"`
	Body             string            `serde:"body_utf8"`
	TimeoutMS        uint64            `serde:"timeout_ms"`
	ConnectTimeoutMS uint64            `serde:"connect_timeout_ms"`
	MaxResponseBytes uint64            `serde:"max_response_bytes"`
	ProviderID       string            `serde:"provider_id"`
	CacheKey         string            `serde:"cache_key"`
	CacheEnabled     bool              `serde:"cache_enabled"`
	ResponseFormat   string            `serde:"response_format"`
	ResponsePath     string            `serde:"response_path"`
	CachedResponse   *string           `serde:"cached_response,default"`
}

type cloudOnlineQuery struct {
	_               Serde                  `serde:"OnlineQuery"`
	Mode            string                 `serde:"mode,default"`
	Scheme          uint8                  `serde:"scheme"`
	Generation      uint64                 `serde:"generation"`
	Identity        string                 `serde:"identity"`
	QueryText       string                 `serde:"query_text"`
	CacheKey        string                 `serde:"cache_key"`
	PinyinSegments  []string               `serde:"pinyin_segments"`
	CloudEligible   bool                   `serde:"cloud_eligible"`
	AIEligible      bool                   `serde:"ai_eligible"`
	CloudCandidates bool                   `serde:"cloud_candidates,default"`
	CloudRequest    *cloudHTTPQueryRequest `serde:"cloud_request,default"`
	SessionID       uint64                 `serde:"session_id"`
}

func cloudRequestRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{Name: "cloud_request_url", Shape: wire.ShapeBuf, Args: []wire.Arg{{Name: "query", Enc: wire.EncJSON}}}, cloudRequestURL)
}

func cloudRequestURL(r *Request) []byte {
	if len(r.Params) == 0 || len(r.Params) > cloudOnlineQueryLimit {
		return Err("invalid cloud query buffer", nil)
	}
	var query cloudOnlineQuery
	if failure := r.Parse(&query); failure != nil {
		return Err("invalid online query document", nil)
	}
	if !cloudQueryAllowed(query) {
		return Err("cloud query is not eligible", nil)
	}
	if query.CloudRequest != nil {
		return OK(query.CloudRequest.URL)
	}
	japanese := query.Scheme == 3
	if !validCloudQueryInput(query.QueryText) {
		return Err("cloud query is not eligible", nil)
	}
	scheme := "zh-t-i0-pinyin"
	if japanese {
		scheme = "ja-t-i0-und"
	}
	return OK("https://inputtools.google.com/request?text=" + cloudURLencode(query.QueryText) + "&itc=" + scheme + "&num=1&ie=utf-8&oe=utf-8")
}

func cloudQueryAllowed(query cloudOnlineQuery) bool {
	if !query.CloudEligible || !query.CloudCandidates {
		return false
	}
	if query.Mode == "english" {
		return query.CloudRequest != nil && cloudHTTPQueryValid(*query.CloudRequest) && query.CloudRequest.Method == "GET"
	}
	return query.Scheme == 0 || query.Scheme == 1 || query.Scheme == 3
}

func validCloudQueryInput(value string) bool {
	return value != "" && len(value) <= cloudQueryInputLimit && text.IsBoundedText(value, cloudQueryInputLimit)
}

func cloudHTTPQueryValid(request cloudHTTPQueryRequest) bool {
	if request.Method != "GET" && request.Method != "POST" {
		return false
	}
	if !prefs.CloudCandidateValidEndpoint(request.URL) || len(request.Body) > 8192 || request.TimeoutMS < 100 || request.TimeoutMS > 10000 || request.ConnectTimeoutMS == 0 || request.ConnectTimeoutMS > request.TimeoutMS || request.MaxResponseBytes != cloudResponseLimit || !cloudResponsePathValid(request.ResponsePath) || !hex64(request.ProviderID) || !hex64(request.CacheKey) {
		return false
	}
	if request.CachedResponse != nil && len(*request.CachedResponse) > cloudResponseLimit {
		return false
	}
	if request.Method != "POST" && request.Body != "" {
		return false
	}
	return cloudHeadersValid(request.Headers)
}

func cloudHeadersValid(headers map[string]string) bool {
	if len(headers) > 18 {
		return false
	}
	total := 0
	for name, value := range headers {
		if name == "" || len(name) > 128 || len(value) > 4096 || !asciiHeaderName(name) || !text.IsBoundedText(value, 4096) {
			return false
		}
		lower := strings.ToLower(name)
		switch lower {
		case "host", "cookie", "cookie2", "content-length", "connection", "transfer-encoding", "proxy-authorization", "proxy-connection", "accept-encoding":
			return false
		}
		for other := range headers {
			if other != name && strings.EqualFold(other, name) {
				return false
			}
		}
		total += len(name) + len(value)
		if total > 4352 || !asciiHeaderValue(value) {
			return false
		}
	}
	return true
}

func asciiHeaderName(value string) bool {
	for i := range len(value) {
		b := value[i]
		if !(b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || strings.ContainsRune("!#$%&'*+-.^_`|~", rune(b))) {
			return false
		}
	}
	return true
}

func asciiHeaderValue(value string) bool {
	for i := range len(value) {
		if value[i] >= 128 {
			return false
		}
	}
	return true
}

func cloudResponsePathValid(path string) bool {
	if path == "" || len(path) > 128 || strings.Count(path, ".") >= 16 {
		return false
	}
	for _, segment := range strings.Split(path, ".") {
		if segment == "" || !text.IsASCIIIdentifier(segment) {
			return false
		}
	}
	return true
}

func hex64(value string) bool {
	if len(value) != 64 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func cloudURLencode(value string) string {
	const digits = "0123456789ABCDEF"
	var out strings.Builder
	for i := range []byte(value) {
		b := value[i]
		if text.IsASCIIURIUnreserved(b) {
			out.WriteByte(b)
		} else {
			out.WriteByte('%')
			out.WriteByte(digits[b>>4])
			out.WriteByte(digits[b&15])
		}
	}
	return out.String()
}
