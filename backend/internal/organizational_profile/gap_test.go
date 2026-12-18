package organizational_profile

import "testing"

func TestGapLabel(t *testing.T) {
	tests := []struct {
		name string
		gap  int
		want string
	}{
		{name: "negative", gap: -1, want: GapLabelNone},
		{name: "zero", gap: 0, want: GapLabelNone},
		{name: "one", gap: 1, want: GapLabelLow},
		{name: "two", gap: 2, want: GapLabelMedium},
		{name: "three", gap: 3, want: GapLabelHigh},
		{name: "five", gap: 5, want: GapLabelHigh},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := GapLabel(tt.gap); got != tt.want {
				t.Fatalf("GapLabel(%d) = %q, want %q", tt.gap, got, tt.want)
			}
		})
	}
}
