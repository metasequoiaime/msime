package account

import (
	"context"
	"net/http"
	"strings"
	"time"
	"unicode"

	"msime/core/base/sjson"
	"msime/core/base/text"
)

const (
	qqLinksPath   = "/v1/users/me/qq-links"
	maxQQLinks    = 10
	maxQQLinkID   = 19
	qqLinkCodeLen = 8
)

// AccountQqLink 是账号绑定的一个 QQ 群助手成员。
type AccountQqLink struct {
	ID        string `json:"id"`
	CreatedAt string `json:"created_at"`
}

// AccountQqLinks 是账号绑定的 QQ 群助手成员列表。
type AccountQqLinks struct {
	Links []AccountQqLink `json:"links"`
}

// ValidQqLinkCode 检查机器人发出的八位数字绑定码。
func ValidQqLinkCode(code string) bool {
	if len(code) != qqLinkCodeLen {
		return false
	}
	for i := range code {
		if code[i] < '0' || code[i] > '9' {
			return false
		}
	}
	return true
}

// ValidQqLinkID 检查服务端返回的绑定编号。
func ValidQqLinkID(id string) bool {
	if len(id) == 0 || len(id) > maxQQLinkID || id[0] == '0' {
		return false
	}
	for i := range id {
		if id[i] < '0' || id[i] > '9' {
			return false
		}
	}
	return true
}

func parseQqLink(value map[string]any) (AccountQqLink, bool) {
	id, ok := value["id"].(string)
	if !ok || !ValidQqLinkID(id) {
		return AccountQqLink{}, false
	}
	createdAt, ok := value["created_at"].(string)
	if !ok || !qqLinkTimestampValid(createdAt) {
		return AccountQqLink{}, false
	}
	return AccountQqLink{ID: id, CreatedAt: createdAt}, true
}

func qqLinkTimestampValid(value string) bool {
	_, err := time.Parse(time.RFC3339, value)
	return err == nil
}

func (c *BackendClient) QQLinks(ctx context.Context, accessToken string) (AccountQqLinks, error) {
	if !text.IsLowerHex(accessToken, 64) {
		return AccountQqLinks{}, Invalid
	}
	body, err := c.requestDetailed(ctx, http.MethodGet, qqLinksPath, &accessToken, nil, jsonPolicy())
	if err != nil {
		return AccountQqLinks{}, err
	}
	return parseQqLinks(body)
}

func parseQqLinks(body []byte) (AccountQqLinks, error) {
	var document struct {
		Links []map[string]any `json:"links"`
	}
	if sjson.Unmarshal(body, &document) != nil {
		return AccountQqLinks{}, Unavailable
	}
	if document.Links == nil {
		return AccountQqLinks{}, Unavailable
	}
	links := make([]AccountQqLink, 0, min(len(document.Links), maxQQLinks))
	for _, value := range document.Links {
		if link, ok := parseQqLink(value); ok {
			links = append(links, link)
			if len(links) == maxQQLinks {
				break
			}
		}
	}
	return AccountQqLinks{Links: links}, nil
}

func (c *BackendClient) RedeemQqLink(ctx context.Context, code, accessToken string) (AccountQqLink, error) {
	if !ValidQqLinkCode(code) || !text.IsLowerHex(accessToken, 64) {
		return AccountQqLink{}, Invalid
	}
	body, err := sjson.Marshal(struct {
		Code string `json:"code"`
	}{Code: code})
	if err != nil {
		return AccountQqLink{}, Invalid
	}
	data, err := c.requestDetailed(ctx, http.MethodPost, qqLinksPath, &accessToken, body, jsonPolicy())
	if err != nil {
		return AccountQqLink{}, err
	}
	var value map[string]any
	if sjson.Unmarshal(data, &value) != nil {
		return AccountQqLink{}, Unavailable
	}
	link, ok := parseQqLink(value)
	if !ok {
		return AccountQqLink{}, Unavailable
	}
	return link, nil
}

func (c *BackendClient) DeleteQqLink(ctx context.Context, id, accessToken string) error {
	if !ValidQqLinkID(id) || !text.IsLowerHex(accessToken, 64) {
		return Invalid
	}
	_, err := c.requestDetailed(ctx, http.MethodDelete, qqLinksPath+"/"+id, &accessToken, nil, jsonPolicy())
	return err
}

func (s *Session) QQLinks(ctx context.Context) (AccountQqLinks, error) {
	_, value, _, err := authenticatedWithUserAt(ctx, s, nil, false, func(api *BackendClient, token string) (AccountQqLinks, error) {
		return api.QQLinks(ctx, token)
	})
	return value, err
}

func (s *Session) RedeemQqLink(ctx context.Context, code string) (AccountQqLink, error) {
	code = NormalizeQqLinkCode(code)
	_, value, _, err := authenticatedWithUserAt(ctx, s, nil, false, func(api *BackendClient, token string) (AccountQqLink, error) {
		return api.RedeemQqLink(ctx, code, token)
	})
	return value, err
}

// NormalizeQqLinkCode 删除绑定码前后的空白、中间空格和连字符。
func NormalizeQqLinkCode(code string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || r == '-' {
			return -1
		}
		return r
	}, code)
}

func (s *Session) DeleteQqLink(ctx context.Context, id string) error {
	_, _, _, err := authenticatedWithUserAt(ctx, s, nil, false, func(api *BackendClient, token string) (struct{}, error) {
		return struct{}{}, api.DeleteQqLink(ctx, id, token)
	})
	return err
}
