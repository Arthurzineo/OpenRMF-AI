package evidences

import (
	"errors"
	"testing"
)

func TestValidateEvidenceURL(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		wantErr error
	}{
		{name: "http accepted", value: "http://example.com/evidence.pdf"},
		{name: "https accepted", value: "https://example.com/evidence.pdf"},
		{name: "file scheme rejected", value: "file:///etc/passwd", wantErr: ErrInvalidURLScheme},
		{name: "ftp scheme rejected", value: "ftp://example.com/evidence.pdf", wantErr: ErrInvalidURLScheme},
		{name: "missing scheme rejected", value: "example.com/evidence.pdf", wantErr: ErrInvalidURL},
		{name: "missing host rejected", value: "https:///evidence.pdf", wantErr: ErrInvalidURL},
		{name: "malformed rejected", value: "http://[::1", wantErr: ErrInvalidURL},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, _, err := validateEvidenceURL(&tt.value)
			if tt.wantErr == nil {
				if err != nil {
					t.Fatalf("validateEvidenceURL() error = %v", err)
				}
				if got == nil || *got != tt.value {
					t.Fatalf("validateEvidenceURL() = %v, want %q", got, tt.value)
				}
				return
			}
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("validateEvidenceURL() error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}
