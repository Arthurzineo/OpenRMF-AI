package evidences

import (
	"bytes"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

const detectContentTypeBytes = 512

type AllowedMedia struct {
	Extension string
	MimeType  string
	Matches   func([]byte, string) bool
}

var allowedMediaByExtension = map[string]AllowedMedia{
	".pdf": {
		Extension: ".pdf",
		MimeType:  "application/pdf",
		Matches: func(head []byte, detected string) bool {
			return detected == "application/pdf" && bytes.HasPrefix(head, []byte("%PDF-"))
		},
	},
	".png": {
		Extension: ".png",
		MimeType:  "image/png",
		Matches: func(head []byte, detected string) bool {
			return detected == "image/png" && bytes.HasPrefix(head, []byte{0x89, 'P', 'N', 'G'})
		},
	},
	".jpg": {
		Extension: ".jpg",
		MimeType:  "image/jpeg",
		Matches:   jpegMagicMatches,
	},
	".jpeg": {
		Extension: ".jpeg",
		MimeType:  "image/jpeg",
		Matches:   jpegMagicMatches,
	},
	".webp": {
		Extension: ".webp",
		MimeType:  "image/webp",
		Matches: func(head []byte, detected string) bool {
			return detected == "image/webp" && len(head) >= 12 &&
				bytes.Equal(head[:4], []byte("RIFF")) &&
				bytes.Equal(head[8:12], []byte("WEBP"))
		},
	},
	".docx": {
		Extension: ".docx",
		MimeType:  "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
		Matches:   zipMagicMatches,
	},
	".xlsx": {
		Extension: ".xlsx",
		MimeType:  "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
		Matches:   zipMagicMatches,
	},
	".txt": {
		Extension: ".txt",
		MimeType:  "text/plain",
		Matches:   textMagicMatches,
	},
	".md": {
		Extension: ".md",
		MimeType:  "text/markdown",
		Matches:   textMagicMatches,
	},
}

func DetectAllowedMedia(filename string, file io.ReadSeeker) (AllowedMedia, error) {
	ext := strings.ToLower(filepath.Ext(filename))
	allowed, ok := allowedMediaByExtension[ext]
	if !ok {
		return AllowedMedia{}, ErrUnsupportedMediaType
	}

	head := make([]byte, detectContentTypeBytes)
	n, err := file.Read(head)
	if err != nil && err != io.EOF {
		return AllowedMedia{}, err
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return AllowedMedia{}, err
	}

	detected := http.DetectContentType(head[:n])
	if allowed.Matches == nil || !allowed.Matches(head[:n], detected) {
		return AllowedMedia{}, ErrUnsupportedMediaType
	}

	return allowed, nil
}

func jpegMagicMatches(head []byte, detected string) bool {
	return detected == "image/jpeg" && bytes.HasPrefix(head, []byte{0xff, 0xd8, 0xff})
}

func zipMagicMatches(head []byte, detected string) bool {
	return (detected == "application/zip" || detected == "application/x-zip-compressed") &&
		bytes.HasPrefix(head, []byte{'P', 'K', 0x03, 0x04})
}

func textMagicMatches(head []byte, detected string) bool {
	return strings.HasPrefix(detected, "text/plain; charset=") && isTextPayload(head)
}

func isTextPayload(head []byte) bool {
	if len(head) == 0 {
		return true
	}
	if !utf8.Valid(head) {
		return false
	}
	for _, b := range head {
		if b == 0 {
			return false
		}
	}
	return true
}
