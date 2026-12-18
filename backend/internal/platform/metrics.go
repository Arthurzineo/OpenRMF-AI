package platform

// countBand is deliberately coarse. Callers must not expose exact per-tenant
// counts or combine it with arbitrary filters that reveal small populations.
func countBand(count int) string {
	switch {
	case count <= 0:
		return "0"
	case count < 5:
		return "1-4"
	case count < 20:
		return "5-19"
	default:
		return "20+"
	}
}
