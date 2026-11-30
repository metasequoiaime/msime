package ipc

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"strings"
	"testing"
)

type shortWriter struct{ bytes.Buffer }

func (writer *shortWriter) Write(data []byte) (int, error) {
	if len(data) > 3 {
		data = data[:3]
	}
	return writer.Buffer.Write(data)
}

func TestFramesHaveBoundedLittleEndianLengthsAndSurviveShortIO(t *testing.T) {
	data := []byte(`{"synthetic":"合成"}`)
	writer := &shortWriter{}
	if err := writeFrame(writer, data); err != nil {
		t.Fatal(err)
	}
	if binary.LittleEndian.Uint32(writer.Bytes()[:4]) != uint32(len(data)) {
		t.Fatal("not little endian byte length")
	}
	got, err := readFrame(bytes.NewReader(writer.Bytes()))
	if err != nil || !bytes.Equal(got, data) {
		t.Fatal(string(got), err)
	}
	boundary := []byte(strings.Repeat(" ", MaxFrame-1) + "0")
	var full bytes.Buffer
	if err := writeFrame(&full, boundary); err != nil {
		t.Fatal(err)
	}
	if _, err := readFrame(&full); err != nil {
		t.Fatal(err)
	}
	for _, size := range []uint32{0, MaxFrame + 1, 0xffffffff} {
		var header [4]byte
		binary.LittleEndian.PutUint32(header[:], size)
		if _, err := readFrame(bytes.NewReader(header[:])); err == nil {
			t.Fatal("unbounded header accepted", size)
		}
	}
	for _, invalid := range [][]byte{[]byte(`{`), []byte("\xff"), []byte(`{} {}`)} {
		if err := writeFrame(io.Discard, invalid); !errors.Is(err, ErrFrame) {
			t.Fatal(err)
		}
	}
	if err := writeFrame(io.Discard, append(boundary, ' ')); !errors.Is(err, ErrFrameTooLarge) {
		t.Fatal(err)
	}
	if _, err := readFrame(bytes.NewReader([]byte{1, 0})); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatal(err)
	}
}

func TestControlMessagesRejectAmbiguityAndNonU53IDs(t *testing.T) {
	for _, invalid := range []string{`[]`, `[1,"method",null]`, `{"id":1,"id":2,"method":"m","params":null}`, `{"id":0,"method":"m","params":null}`, `{"id":9007199254740992,"method":"m","params":null}`, `{"id":1.0,"method":"m","params":null}`, `{"id":1,"method":"m"}`, `{"id":1,"method":"m","params":null,"extra":1}`} {
		if _, err := parseRequest([]byte(invalid)); err == nil {
			t.Fatal("accepted", invalid)
		}
	}
	if _, err := parseRequest([]byte(`{"id":9007199254740991,"method":"m","params":null}`)); err != nil {
		t.Fatal(err)
	}
}

func FuzzReadFrame(f *testing.F) {
	for _, value := range []string{`{"id":1,"method":"echo","params":null}`, `null`, `"合成"`} {
		var encoded bytes.Buffer
		_ = writeFrame(&encoded, []byte(value))
		f.Add(encoded.Bytes())
	}
	f.Add([]byte{255, 255, 255, 255})
	f.Fuzz(func(t *testing.T, raw []byte) {
		decoded, err := readFrame(bytes.NewReader(raw))
		if err != nil {
			return
		}
		var encoded bytes.Buffer
		if err := writeFrame(&encoded, decoded); err != nil {
			t.Fatal(err)
		}
		again, err := readFrame(&encoded)
		if err != nil || !bytes.Equal(decoded, again) {
			t.Fatal("frame round trip changed bytes", err)
		}
	})
}
