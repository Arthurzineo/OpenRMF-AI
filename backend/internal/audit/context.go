package audit

import "context"

type ctxKey struct {
	name string
}

var ipAddressKey = ctxKey{"ip_address"}
var userAgentKey = ctxKey{"user_agent"}

func WithIPAddress(ctx context.Context, ipAddress string) context.Context {
	return context.WithValue(ctx, ipAddressKey, ipAddress)
}

func IPAddressFrom(ctx context.Context) (string, bool) {
	value, ok := ctx.Value(ipAddressKey).(string)
	return value, ok
}

func WithUserAgent(ctx context.Context, userAgent string) context.Context {
	return context.WithValue(ctx, userAgentKey, userAgent)
}

func UserAgentFrom(ctx context.Context) (string, bool) {
	value, ok := ctx.Value(userAgentKey).(string)
	return value, ok
}
