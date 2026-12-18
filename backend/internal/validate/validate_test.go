package validate

import (
	"strings"
	"testing"
)

func TestEmail(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		wantErr bool
	}{
		{name: "valid", value: "ada@example.com"},
		{name: "empty", value: "", wantErr: true},
		{name: "invalid", value: "not-an-email", wantErr: true},
		{name: "display name rejected", value: "Ada <ada@example.com>", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := Email(tt.value)
			if (err != nil) != tt.wantErr {
				t.Fatalf("Email(%q) error = %v, wantErr %v", tt.value, err, tt.wantErr)
			}
		})
	}
}

func TestPassword(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		wantErr bool
	}{
		{name: "valid", value: "password1"},
		{name: "too short", value: "pass1", wantErr: true},
		{name: "no digit", value: "password", wantErr: true},
		{name: "no letter", value: "12345678", wantErr: true},
		{name: "bcrypt maximum", value: strings.Repeat("a", 71) + "1"},
		{name: "bcrypt maximum exceeded", value: strings.Repeat("a", 72) + "1", wantErr: true},
		{name: "demo password", value: "Demo1234!"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := Password(tt.value)
			if (err != nil) != tt.wantErr {
				t.Fatalf("Password(%q) error = %v, wantErr %v", tt.value, err, tt.wantErr)
			}
		})
	}
}

func TestNumericRanges(t *testing.T) {
	tests := []struct {
		name    string
		fn      func(int) error
		value   int
		wantErr bool
	}{
		{name: "maturity min", fn: MaturityLevel, value: 0},
		{name: "maturity max", fn: MaturityLevel, value: 5},
		{name: "maturity low", fn: MaturityLevel, value: -1, wantErr: true},
		{name: "maturity high", fn: MaturityLevel, value: 6, wantErr: true},
		{name: "impact min", fn: ImpactProbability, value: 1},
		{name: "impact max", fn: ImpactProbability, value: 5},
		{name: "impact low", fn: ImpactProbability, value: 0, wantErr: true},
		{name: "impact high", fn: ImpactProbability, value: 6, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.fn(tt.value)
			if (err != nil) != tt.wantErr {
				t.Fatalf("%s error = %v, wantErr %v", tt.name, err, tt.wantErr)
			}
		})
	}
}

func TestUUID(t *testing.T) {
	if err := UUID("550e8400-e29b-41d4-a716-446655440000"); err != nil {
		t.Fatalf("UUID(valid) error = %v", err)
	}
	if err := UUID("not-a-uuid"); err == nil {
		t.Fatal("UUID(invalid) error = nil")
	}
}

func TestEnum(t *testing.T) {
	allowed := []string{"draft", "active"}
	if err := Enum(" active ", allowed); err != nil {
		t.Fatalf("Enum(valid) error = %v", err)
	}
	if err := Enum("archived", allowed); err == nil {
		t.Fatal("Enum(invalid) error = nil")
	}
}
