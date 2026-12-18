package config

import (
	"encoding/base64"
	"net"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestLoadHappyPath(t *testing.T) {
	setValidEnv(t)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if cfg.AppEnv != "staging" {
		t.Fatalf("AppEnv = %q, want %q", cfg.AppEnv, "staging")
	}
	if cfg.AppPort != 9090 {
		t.Fatalf("AppPort = %d, want %d", cfg.AppPort, 9090)
	}
	if cfg.DatabaseURL != "postgres://openrmf:openrmf@localhost:5432/openrmf_ai?sslmode=disable" {
		t.Fatalf("DatabaseURL = %q", cfg.DatabaseURL)
	}
	if cfg.JWTSecret != "secret-value" {
		t.Fatalf("JWTSecret = %q, want %q", cfg.JWTSecret, "secret-value")
	}
	if cfg.JWTExpiresIn != 2*time.Hour {
		t.Fatalf("JWTExpiresIn = %s, want %s", cfg.JWTExpiresIn, 2*time.Hour)
	}
	if cfg.BcryptCost != 13 {
		t.Fatalf("BcryptCost = %d, want %d", cfg.BcryptCost, 13)
	}
	if cfg.UploadDir != "./test-uploads" {
		t.Fatalf("UploadDir = %q, want %q", cfg.UploadDir, "./test-uploads")
	}
	if cfg.MaxUploadSizeMB != 25 {
		t.Fatalf("MaxUploadSizeMB = %d, want %d", cfg.MaxUploadSizeMB, 25)
	}
	wantBodyLimit := int64(27 << 20)
	if cfg.MaxRequestBodyBytes != wantBodyLimit {
		t.Fatalf("MaxRequestBodyBytes = %d, want %d", cfg.MaxRequestBodyBytes, wantBodyLimit)
	}

	wantOrigins := []string{"http://localhost:3000", "http://localhost:5173"}
	if !reflect.DeepEqual(cfg.CorsAllowedOrigins, wantOrigins) {
		t.Fatalf("CorsAllowedOrigins = %#v, want %#v", cfg.CorsAllowedOrigins, wantOrigins)
	}
	if len(cfg.TrustedProxies) != 0 {
		t.Fatalf("TrustedProxies = %#v, want empty", cfg.TrustedProxies)
	}
}

func TestLoadParsesTrustedProxies(t *testing.T) {
	setValidEnv(t)
	t.Setenv("TRUSTED_PROXIES", "10.0.0.0/8, 192.0.2.10")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if len(cfg.TrustedProxies) != 2 {
		t.Fatalf("TrustedProxies length = %d, want 2", len(cfg.TrustedProxies))
	}
	if !cfg.TrustedProxies[0].Contains(net.ParseIP("10.1.2.3")) || !cfg.TrustedProxies[1].Contains(net.ParseIP("192.0.2.10")) {
		t.Fatalf("TrustedProxies = %#v, parsed networks do not contain expected peers", cfg.TrustedProxies)
	}
}

func TestPlatformAdminRequiresKeyAndCannotBeEnabledInProductionYet(t *testing.T) {
	setValidEnv(t)
	t.Setenv("PLATFORM_ADMIN_ENABLED", "true")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "PLATFORM_INVITE_KEY") {
		t.Fatalf("missing invitation key error=%v", err)
	}
	t.Setenv("PLATFORM_INVITE_KEY", base64.StdEncoding.EncodeToString(make([]byte, 32)))
	t.Setenv("JWT_SECRET", strings.Repeat("x", 32))
	if cfg, err := Load(); err != nil || !cfg.PlatformAdminEnabled || len(cfg.PlatformInviteKey) != 32 {
		t.Fatalf("invalid staging platform configuration: %v", err)
	}
	t.Setenv("APP_ENV", "production")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "step-up") {
		t.Fatalf("production platform gate error=%v", err)
	}
}

func TestLoadDefaultsDevelopmentCorsOrigins(t *testing.T) {
	t.Setenv("APP_ENV", "development")
	t.Setenv("DATABASE_URL", "postgres://openrmf:openrmf@localhost:5432/openrmf_ai?sslmode=disable")
	t.Setenv("JWT_SECRET", "secret-value")
	t.Setenv("CORS_ALLOWED_ORIGINS", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	wantOrigins := []string{"http://localhost:3000", "http://localhost:5173", "http://127.0.0.1:5173"}
	if !reflect.DeepEqual(cfg.CorsAllowedOrigins, wantOrigins) {
		t.Fatalf("CorsAllowedOrigins = %#v, want %#v", cfg.CorsAllowedOrigins, wantOrigins)
	}
}

func TestLoadDoesNotDefaultCorsOriginsOutsideDevelopment(t *testing.T) {
	t.Setenv("APP_ENV", "staging")
	t.Setenv("DATABASE_URL", "postgres://openrmf:openrmf@localhost:5432/openrmf_ai?sslmode=disable")
	t.Setenv("JWT_SECRET", "secret-value")
	t.Setenv("CORS_ALLOWED_ORIGINS", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if len(cfg.CorsAllowedOrigins) != 0 {
		t.Fatalf("CorsAllowedOrigins = %#v, want empty", cfg.CorsAllowedOrigins)
	}
}

func TestLoadFailures(t *testing.T) {
	tests := []struct {
		name    string
		key     string
		value   string
		wantErr string
	}{
		{
			name:    "JWT_SECRET empty",
			key:     "JWT_SECRET",
			value:   "",
			wantErr: "JWT_SECRET is required",
		},
		{
			name: "short production secret", key: "APP_ENV", value: "production", wantErr: "JWT_SECRET must contain at least 32 bytes in production",
		},
		{
			name:    "production JWT_SECRET change-me",
			key:     "APP_ENV",
			value:   "production",
			wantErr: "JWT_SECRET must not be change-me in production",
		},
		{
			name:    "BCRYPT_COST too low",
			key:     "BCRYPT_COST",
			value:   "9",
			wantErr: "BCRYPT_COST must be between 10 and 15",
		},
		{
			name:    "BCRYPT_COST too high",
			key:     "BCRYPT_COST",
			value:   "16",
			wantErr: "BCRYPT_COST must be between 10 and 15",
		},
		{
			name:    "MAX_UPLOAD_SIZE_MB zero",
			key:     "MAX_UPLOAD_SIZE_MB",
			value:   "0",
			wantErr: "MAX_UPLOAD_SIZE_MB must be greater than 0",
		},
		{
			name:    "wildcard CORS",
			key:     "CORS_ALLOWED_ORIGINS",
			value:   "*",
			wantErr: "CORS_ALLOWED_ORIGINS must not contain *",
		},
		{
			name:    "invalid trusted proxy",
			key:     "TRUSTED_PROXIES",
			value:   "not-a-cidr",
			wantErr: "TRUSTED_PROXIES entry",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setValidEnv(t)
			if tt.name == "production JWT_SECRET change-me" {
				t.Setenv("JWT_SECRET", "change-me")
			}
			t.Setenv(tt.key, tt.value)

			_, err := Load()
			if err == nil {
				t.Fatal("Load() error = nil, want error")
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("Load() error = %q, want to contain %q", err.Error(), tt.wantErr)
			}
		})
	}
}

func setValidEnv(t *testing.T) {
	t.Helper()

	t.Setenv("APP_ENV", "staging")
	t.Setenv("APP_PORT", "9090")
	t.Setenv("DATABASE_URL", "postgres://openrmf:openrmf@localhost:5432/openrmf_ai?sslmode=disable")
	t.Setenv("JWT_SECRET", "secret-value")
	t.Setenv("JWT_EXPIRES_IN", "7200")
	t.Setenv("BCRYPT_COST", "13")
	t.Setenv("UPLOAD_DIR", "./test-uploads")
	t.Setenv("MAX_UPLOAD_SIZE_MB", "25")
	t.Setenv("CORS_ALLOWED_ORIGINS", " http://localhost:3000, ,http://localhost:5173 ")
	t.Setenv("TRUSTED_PROXIES", "")
}
