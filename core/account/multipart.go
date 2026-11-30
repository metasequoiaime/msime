package account

import (
	"context"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"time"

	"msime/core/base/serde"
	"msime/core/base/text"
)

type accountMultipart struct {
	body        []byte
	contentType string
}

func writeAccountMultipartPart(form *multipart.Writer, name, filename, contentType string, data []byte) error {
	fields := map[string]string{"name": name}
	if filename != "" {
		fields["filename"] = filename
	}
	header := make(textproto.MIMEHeader)
	header.Set("Content-Disposition", mime.FormatMediaType("form-data", fields))
	header.Set("Content-Type", contentType)
	part, err := form.CreatePart(header)
	if err != nil {
		return err
	}
	_, err = part.Write(data)
	return err
}

func sendAccountMultipart[T any](ctx context.Context, c *BackendClient, path, token string, form accountMultipart) (T, error) {
	var value T
	if !text.IsLowerHex(token, 64) || form.contentType == "" {
		return value, Invalid
	}
	policy := jsonPolicy()
	policy.requestLimit = 4 * 1024 * 1024
	policy.timeout = 60 * time.Second
	request, err := c.prepare(ctx, http.MethodPost, path, &token, form.body, policy)
	if err != nil {
		return value, err
	}
	request.Header.Set("Content-Type", form.contentType)
	response, err := c.send(request, policy.timeout)
	if err != nil {
		return value, err
	}
	body, err := readDetailedResponse(response, policy.responseLimit)
	if err != nil {
		return value, err
	}
	if serde.Parse(body, &value) != nil {
		return value, Unavailable
	}
	return value, nil
}
