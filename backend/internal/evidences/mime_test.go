package evidences

import (
	"errors"
	"strings"
	"testing"
)

func TestDetectAllowedMediaRejectsExeRenamedPDF(t *testing.T) {
	file := strings.NewReader("MZ\x90\x00\x03\x00\x00\x00")

	_, err := DetectAllowedMedia("payload.pdf", file)
	if !errors.Is(err, ErrUnsupportedMediaType) {
		t.Fatalf("DetectAllowedMedia() error = %v, want %v", err, ErrUnsupportedMediaType)
	}
}

func TestDetectAllowedMediaAcceptsWhitelistedMagic(t *testing.T) {
	tests := []struct {
		name     string
		filename string
		body     string
		wantMime string
	}{
		{
			name:     "pdf",
			filename: "evidence.pdf",
			body:     "%PDF-1.7\n",
			wantMime: "application/pdf",
		},
		{
			name:     "png",
			filename: "image.png",
			body:     "\x89PNG\r\n\x1a\n",
			wantMime: "image/png",
		},
		{
			name:     "docx",
			filename: "document.docx",
			body:     "PK\x03\x04\x14\x00\x06\x00",
			wantMime: "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
		},
		{
			name:     "xlsx",
			filename: "sheet.xlsx",
			body:     "PK\x03\x04\x14\x00\x06\x00",
			wantMime: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
		},
		{
			name:     "jpg",
			filename: "image.jpg",
			body:     "\xff\xd8\xff\xe0\x00\x10JFIF",
			wantMime: "image/jpeg",
		},
		{
			name:     "jpeg",
			filename: "image.jpeg",
			body:     "\xff\xd8\xff\xe0\x00\x10JFIF",
			wantMime: "image/jpeg",
		},
		{
			name:     "webp",
			filename: "image.webp",
			body:     "RIFF\x10\x00\x00\x00WEBPVP8 \x00\x00\x00\x00",
			wantMime: "image/webp",
		},
		{
			name:     "txt",
			filename: "notes.txt",
			body:     "plain text evidence\n",
			wantMime: "text/plain",
		},
		{
			name:     "md",
			filename: "notes.md",
			body:     "# Evidence\n\nplain text markdown\n",
			wantMime: "text/markdown",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := DetectAllowedMedia(tt.filename, strings.NewReader(tt.body))
			if err != nil {
				t.Fatalf("DetectAllowedMedia() error = %v", err)
			}
			if got.MimeType != tt.wantMime {
				t.Fatalf("DetectAllowedMedia() MimeType = %q, want %q", got.MimeType, tt.wantMime)
			}
		})
	}
}
