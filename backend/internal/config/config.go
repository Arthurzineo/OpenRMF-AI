package config

import (
	"encoding/base64"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	AppEnv               string
	AppPort              int
	DatabaseURL          string
	JWTSecret            string
	JWTExpiresIn         time.Duration
	BcryptCost           int
	UploadDir            string
	MaxUploadSizeMB      int
	MaxRequestBodyBytes  int64
	CorsAllowedOrigins   []string
	TrustedProxies       []*net.IPNet
	PlatformAdminEnabled bool
	PlatformInviteKey    []byte
}

const (
	MultipartUploadSlackBytes = int64(1 << 20)
	RequestBodyMarginBytes    = int64(1 << 20)
)

func Load() (*Config, error) {
	appEnv := strings.TrimSpace(getenvDefault("APP_ENV", "development"))
	if !isAllowedAppEnv(appEnv) {
		return nil, fmt.Errorf("APP_ENV must be one of: development, staging, production")
	}

	appPort, err := parseIntWithDefault("APP_PORT", 8080)
	if err != nil {
		return nil, err
	}
	if appPort < 1 || appPort > 65535 {
		return nil, fmt.Errorf("APP_PORT must be between 1 and 65535")
	}

	databaseURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if databaseURL == "" {
		return nil, fmt.Errorf("DATABASE_URL is required")
	}
	if !strings.HasPrefix(databaseURL, "postgres://") && !strings.HasPrefix(databaseURL, "postgresql://") {
		return nil, fmt.Errorf("DATABASE_URL must start with postgres:// or postgresql://")
	}

	jwtSecret := strings.TrimSpace(os.Getenv("JWT_SECRET"))
	if jwtSecret == "" {
		return nil, fmt.Errorf("JWT_SECRET is required")
	}
	if appEnv == "production" && jwtSecret == "change-me" {
		return nil, fmt.Errorf("JWT_SECRET must not be change-me in production")
	}

	if appEnv == "production" && len(jwtSecret) < 32 {
		return nil, fmt.Errorf("JWT_SECRET must contain at least 32 bytes in production")
	}
	jwtExpiresIn, err := parseDurationSecondsWithDefault("JWT_EXPIRES_IN", 3600)
	if err != nil {
		return nil, err
	}

	bcryptCost, err := parseIntWithDefault("BCRYPT_COST", 12)
	if err != nil {
		return nil, err
	}
	if bcryptCost < 10 || bcryptCost > 15 {
		return nil, fmt.Errorf("BCRYPT_COST must be between 10 and 15")
	}

	maxUploadSizeMB, err := parseIntWithDefault("MAX_UPLOAD_SIZE_MB", 10)
	if err != nil {
		return nil, err
	}
	if maxUploadSizeMB <= 0 {
		return nil, fmt.Errorf("MAX_UPLOAD_SIZE_MB must be greater than 0")
	}

	corsAllowedOrigins := parseCSV(os.Getenv("CORS_ALLOWED_ORIGINS"))
	if len(corsAllowedOrigins) == 0 && appEnv == "development" {
		corsAllowedOrigins = defaultDevelopmentCorsOrigins()
	}
	if containsWildcardOrigin(corsAllowedOrigins) {
		return nil, fmt.Errorf("CORS_ALLOWED_ORIGINS must not contain *")
	}

	trustedProxies, err := parseTrustedProxies(os.Getenv("TRUSTED_PROXIES"))
	if err != nil {
		return nil, err
	}
	platformEnabled := false
	if raw := strings.TrimSpace(os.Getenv("PLATFORM_ADMIN_ENABLED")); raw != "" {
		platformEnabled, err = strconv.ParseBool(raw)
		if err != nil {
			return nil, fmt.Errorf("PLATFORM_ADMIN_ENABLED must be a boolean")
		}
	}
	if appEnv == "production" && platformEnabled {
		return nil, fmt.Errorf("platform admin cannot be enabled in production before step-up authentication is implemented")
	}
	var inviteKey []byte
	if platformEnabled {
		inviteKey, err = base64.StdEncoding.DecodeString(strings.TrimSpace(os.Getenv("PLATFORM_INVITE_KEY")))
		if err != nil || len(inviteKey) != 32 {
			return nil, fmt.Errorf("PLATFORM_INVITE_KEY must be a base64-encoded 32-byte key when platform admin is enabled")
		}
	}

	return &Config{
		AppEnv:               appEnv,
		AppPort:              appPort,
		DatabaseURL:          databaseURL,
		JWTSecret:            jwtSecret,
		JWTExpiresIn:         jwtExpiresIn,
		BcryptCost:           bcryptCost,
		UploadDir:            strings.TrimSpace(getenvDefault("UPLOAD_DIR", "./uploads")),
		MaxUploadSizeMB:      maxUploadSizeMB,
		MaxRequestBodyBytes:  int64(maxUploadSizeMB)<<20 + MultipartUploadSlackBytes + RequestBodyMarginBytes,
		CorsAllowedOrigins:   corsAllowedOrigins,
		TrustedProxies:       trustedProxies,
		PlatformAdminEnabled: platformEnabled,
		PlatformInviteKey:    inviteKey,
	}, nil
}

func parseTrustedProxies(value string) ([]*net.IPNet, error) {
	entries := parseCSV(value)
	trusted := make([]*net.IPNet, 0, len(entries))
	for _, entry := range entries {
		if ip := net.ParseIP(entry); ip != nil {
			bits := 128
			if ip.To4() != nil {
				bits = 32
			}
			trusted = append(trusted, &net.IPNet{IP: ip, Mask: net.CIDRMask(bits, bits)})
			continue
		}
		_, network, err := net.ParseCIDR(entry)
		if err != nil {
			return nil, fmt.Errorf("TRUSTED_PROXIES entry %q must be a valid IP or CIDR", entry)
		}
		trusted = append(trusted, network)
	}
	return trusted, nil
}

func getenvDefault(key string, defaultValue string) string {
	value := os.Getenv(key)
	if value == "" {
		return defaultValue
	}
	return value
}

func parseIntWithDefault(key string, defaultValue int) (int, error) {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return defaultValue, nil
	}

	parsed, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("%s must be an integer", key)
	}
	return parsed, nil
}

func parseDurationSecondsWithDefault(key string, defaultSeconds int) (time.Duration, error) {
	seconds, err := parseIntWithDefault(key, defaultSeconds)
	if err != nil {
		return 0, err
	}
	return time.Duration(seconds) * time.Second, nil
}

func parseCSV(value string) []string {
	if strings.TrimSpace(value) == "" {
		return []string{}
	}

	parts := strings.Split(value, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed != "" {
			result = append(result, trimmed)
		}
	}
	return result
}

func isAllowedAppEnv(value string) bool {
	switch value {
	case "development", "staging", "production":
		return true
	default:
		return false
	}
}

func defaultDevelopmentCorsOrigins() []string {
	return []string{
		"http://localhost:3000",
		"http://localhost:5173",
		"http://127.0.0.1:5173",
	}
}

func containsWildcardOrigin(origins []string) bool {
	for _, origin := range origins {
		if origin == "*" {
			return true
		}
	}
	return false
}
