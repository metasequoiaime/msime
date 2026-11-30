package appicon

import (
	"bytes"
	"testing"
)

func TestEveryIconHasAPreviewPicture(t *testing.T) {
	for _, i := range Icons {
		data, err := previews.ReadFile("previews/" + string(i) + ".png")
		if err != nil || !bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")) {
			t.Errorf("%s: %d bytes, %v", i, len(data), err)
		}
	}
}
