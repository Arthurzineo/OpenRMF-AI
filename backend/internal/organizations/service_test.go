package organizations

import "testing"

func TestGenerateSlug(t *testing.T) {
	service := &Service{}

	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "spaces", in: "Acme AI", want: "acme-ai"},
		{name: "accents best effort", in: "São Paulo AI", want: "s-o-paulo-ai"},
		{name: "punctuation", in: "Acme, Inc.!!!", want: "acme-inc"},
		{name: "all symbols", in: "!!!", want: "org"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := service.GenerateSlug(tt.in); got != tt.want {
				t.Fatalf("GenerateSlug(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}
