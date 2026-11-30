package account

import (
	"bytes"
	"context"
	"encoding/base64"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"msime/core/base/boundedio"
	"msime/core/base/storage"
	"msime/core/base/text"
	"msime/core/base/weburl"
	"msime/core/netx"
)

const MaxAvatarUploadBytes = 1024 * 1024
const maxAvatarFetchBytes = 2 * 1024 * 1024

type AvatarImage struct {
	ContentType string
	Bytes       []byte
}

func (image AvatarImage) DataURL() string {
	return "data:" + image.ContentType + ";base64," + base64.StdEncoding.EncodeToString(image.Bytes)
}

func AvatarURLAllowed(value string) bool {
	parsed, err := weburl.Parse(value)
	if err != nil {
		return false
	}
	_, password := parsed.Password()
	_, port := parsed.Port()
	host, _ := parsed.Host()
	return parsed.Scheme() == "https" && parsed.Username() == "" && !password && !port && (host == "media.msime.app" || host == "googleusercontent.com" || strings.HasSuffix(host, ".googleusercontent.com"))
}

func AvatarIsUploaded(value string) bool {
	if !AvatarURLAllowed(value) {
		return false
	}
	parsed, _ := weburl.Parse(value)
	host, _ := parsed.Host()
	return host == "media.msime.app"
}

func avatarContentType(data []byte) string {
	switch {
	case bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")):
		return "image/png"
	case bytes.HasPrefix(data, []byte{0xff, 0xd8, 0xff}):
		return "image/jpeg"
	case len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP":
		return "image/webp"
	default:
		return ""
	}
}

func ReadAvatarUpload(path string) (AvatarImage, error) {
	if !filepath.IsAbs(path) || storage.RejectSymlink(path) != nil {
		return AvatarImage{}, Invalid
	}
	metadata, err := os.Lstat(path)
	if err != nil || !metadata.Mode().IsRegular() || metadata.Size() == 0 || metadata.Size() > MaxAvatarUploadBytes {
		return AvatarImage{}, Invalid
	}
	file, err := storage.OpenPrivateFileIn(path)
	if err != nil {
		return AvatarImage{}, Invalid
	}
	defer file.Close()
	data, err := boundedio.ReadBounded(file, MaxAvatarUploadBytes)
	if err != nil {
		return AvatarImage{}, Invalid
	}
	kind := avatarContentType(data)
	if kind != "image/png" && kind != "image/jpeg" {
		return AvatarImage{}, Invalid
	}
	return AvatarImage{ContentType: kind, Bytes: data}, nil
}

func FetchAvatar(ctx context.Context, network *netx.Service, value string) (AvatarImage, error) {
	if !AvatarURLAllowed(value) {
		return AvatarImage{}, Invalid
	}
	parsed, _ := weburl.Parse(value)
	parsed.SetFragment("", false)
	client, err := network.Client(netx.Profile{TotalTimeout: 15 * time.Second})
	if err != nil {
		return AvatarImage{}, Unavailable
	}
	defer client.Close()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+parsedHost(parsed), nil)
	if err != nil {
		return AvatarImage{}, Unavailable
	}
	target, err := url.Parse(parsed.String())
	if err != nil || target.String() != parsed.String() {
		// 与账号请求相同，WHATWG 保留的目标交给标准 Transport 的 Opaque 表示。
		target = &url.URL{Scheme: parsed.Scheme(), Host: parsedHost(parsed), Opaque: strings.TrimPrefix(parsed.String(), parsed.Scheme()+":")}
	}
	request.URL = target
	request.Header.Set("Accept", "image/png, image/jpeg, image/webp")
	response, err := client.Do(request)
	if err != nil {
		return AvatarImage{}, Unavailable
	}
	data, err := readDetailedResponse(response, maxAvatarFetchBytes)
	if failure, ok := err.(Failure); ok {
		return AvatarImage{}, failure.Err
	}
	if err != nil {
		return AvatarImage{}, err
	}
	kind := avatarContentType(data)
	if kind == "" {
		return AvatarImage{}, Unavailable
	}
	return AvatarImage{ContentType: kind, Bytes: data}, nil
}

func (c *BackendClient) UploadAvatar(ctx context.Context, image AvatarImage, token string) error {
	if !text.IsLowerHex(token, 64) || image.ContentType != "image/png" && image.ContentType != "image/jpeg" || len(image.Bytes) == 0 || len(image.Bytes) > MaxAvatarUploadBytes {
		return Invalid
	}
	policy := jsonPolicy()
	policy.timeout = 60 * time.Second
	request, err := c.prepare(ctx, http.MethodPut, "/v1/users/me/avatar", &token, image.Bytes, policy)
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", image.ContentType)
	response, err := c.send(request, policy.timeout)
	if err != nil {
		return Unavailable
	}
	_, err = readDetailedResponse(response, maxJSONBytes)
	if failure, ok := err.(Failure); ok {
		return failure.Err
	}
	return err
}

func (c *BackendClient) DeleteAvatar(ctx context.Context, token string) error {
	return c.empty(ctx, http.MethodDelete, "/v1/users/me/avatar", &token, nil)
}

func (s *Session) UploadAvatar(ctx context.Context, path string) (Profile, error) {
	image, err := ReadAvatarUpload(path)
	if err != nil {
		return Profile{}, err
	}
	user, _, generation, err := authenticatedWithUserAt(ctx, s, nil, false, func(api *BackendClient, token string) (struct{}, error) {
		return struct{}{}, api.UploadAvatar(ctx, image, token)
	})
	if err != nil {
		return Profile{}, err
	}
	return s.profileForLogin(ctx, &loginGeneration{user, generation})
}

func (s *Session) RemoveAvatar(ctx context.Context) (Profile, error) {
	user, _, generation, err := authenticatedWithUserAt(ctx, s, nil, false, func(api *BackendClient, token string) (struct{}, error) {
		return struct{}{}, api.DeleteAvatar(ctx, token)
	})
	if err != nil {
		return Profile{}, err
	}
	return s.profileForLogin(ctx, &loginGeneration{user, generation})
}

func (s *Session) Avatar(ctx context.Context) (*AvatarImage, error) {
	user, err := s.Status()
	if err != nil || user == nil || user.AvatarURL == nil {
		return nil, err
	}
	image, err := FetchAvatar(ctx, s.api.network, *user.AvatarURL)
	if err != nil {
		return nil, err
	}
	return &image, nil
}
