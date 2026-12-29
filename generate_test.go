package volleyreport

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
)

type failedInput struct{}

func (failedInput) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

type failedOutput struct{}

func (failedOutput) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestGeneratePDFIOFailures(t *testing.T) {
	t.Parallel()
	var output bytes.Buffer
	if _, err := GeneratePDF(nil, &output, Options{}); err == nil {
		t.Fatal("nil input accepted")
	}
	if _, err := GeneratePDF(strings.NewReader(""), nil, Options{}); err == nil {
		t.Fatal("nil output accepted")
	}
	output.WriteString("untouched")
	if _, err := GeneratePDF(failedInput{}, &output, Options{}); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("read error lost: %v", err)
	}
	if output.String() != "untouched" {
		t.Fatal("input failure changed output")
	}
	data, err := analysisFixture(t).Marshal()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := GeneratePDF(bytes.NewReader(data), failedOutput{}, Options{}); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("write error lost: %v", err)
	}
}

func TestDecodeLegacyEncodings(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		encoding InputEncoding
		raw      []byte
		want     string
	}{
		{EncodingWindows1250, []byte{0x8a}, "Š"},
		{EncodingWindows1252, []byte{0x80}, "€"},
		{EncodingISO88591, []byte{0xe9}, "é"},
	} {
		t.Run(string(tc.encoding), func(t *testing.T) {
			decoded, err := decodeInput(tc.raw, tc.encoding)
			if err != nil {
				t.Fatal(err)
			}
			if string(decoded) != tc.want {
				t.Fatalf("got %q, want %q", decoded, tc.want)
			}
		})
	}
	if _, err := decodeInput([]byte{0xff}, EncodingUTF8); err == nil {
		t.Fatal("invalid UTF-8 accepted")
	}
	if _, err := decodeInput(nil, InputEncoding("unsupported")); err == nil {
		t.Fatal("unsupported encoding accepted")
	}
}
