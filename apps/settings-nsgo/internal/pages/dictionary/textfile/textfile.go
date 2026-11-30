// Package textfile reads the text files users import into the dictionary and the 背单词 word books: a picked file read whole under a size bound, and its text decoded the way the shipped settings page decoded it (packages/ui/src/dictionary/dictionary-file.ts), since word lists in the wild come from Windows tools as UTF-16 with a BOM or as GB18030.
package textfile

import (
	"bytes"
	"errors"
	"io"
	"os"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/nsgo-dev/nsgo/core"
	"golang.org/x/text/encoding/simplifiedchinese"
)

// ErrTooLarge is a file over the caller's bound, refused before it is read.
var ErrTooLarge = errors.New("textfile: file too large")

// ErrUndecodable is UTF-8 after a UTF-8 byte order mark that is not valid UTF-8.
var ErrUndecodable = errors.New("textfile: undecodable text")

// Read returns the bytes of f, at most limit of them: a larger file is ErrTooLarge, refused from its size before any byte is read when the platform reports one. A phone's copy of the picked file (File.Temporary) is the app's to delete, and Read deletes it.
func Read(f core.File, limit int) ([]byte, error) {
	if f.Temporary && f.Path != "" {
		defer os.Remove(f.Path)
	}
	size := f.Size
	if size <= 0 && f.Path != "" {
		if info, err := os.Stat(f.Path); err == nil {
			size = info.Size()
		}
	}
	if size > int64(limit) {
		return nil, ErrTooLarge
	}
	r, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	data, err := io.ReadAll(io.LimitReader(r, int64(limit)+1))
	if err != nil {
		return nil, err
	}
	if len(data) > limit {
		return nil, ErrTooLarge
	}
	return data, nil
}

// Decode reads text: UTF-8 with or without a byte order mark, UTF-16 with one, else GB18030 (which covers GBK), and as a last resort UTF-8 with replacement characters: a legacy encoding is more likely than a corrupt file.
func Decode(data []byte) (string, error) {
	switch {
	case bytes.HasPrefix(data, []byte{0xef, 0xbb, 0xbf}):
		rest := data[3:]
		if !utf8.Valid(rest) {
			return "", ErrUndecodable
		}
		return string(rest), nil
	case bytes.HasPrefix(data, []byte{0xff, 0xfe}):
		return utf16Text(data[2:], false), nil
	case bytes.HasPrefix(data, []byte{0xfe, 0xff}):
		return utf16Text(data[2:], true), nil
	case utf8.Valid(data):
		return string(data), nil
	}
	if text, err := simplifiedchinese.GB18030.NewDecoder().Bytes(data); err == nil {
		return string(text), nil
	}
	if text, err := simplifiedchinese.GBK.NewDecoder().Bytes(data); err == nil {
		return string(text), nil
	}
	return strings.ToValidUTF8(string(data), "\uFFFD"), nil
}

func utf16Text(data []byte, bigEndian bool) string {
	units := make([]uint16, 0, len(data)/2+1)
	for i := 0; i+1 < len(data); i += 2 {
		if bigEndian {
			units = append(units, uint16(data[i])<<8|uint16(data[i+1]))
		} else {
			units = append(units, uint16(data[i+1])<<8|uint16(data[i]))
		}
	}
	if len(data)%2 == 1 {
		units = append(units, utf8.RuneError)
	}
	return string(utf16.Decode(units))
}

// SizeLabel writes a byte bound as whole mebibytes when it is one, else kilobytes (dictionaryFileSizeLabel).
func SizeLabel(n int) string {
	if n >= 1<<20 && n%(1<<20) == 0 {
		return itoa(n>>20) + " MB"
	}
	return itoa(n>>10) + " KB"
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
