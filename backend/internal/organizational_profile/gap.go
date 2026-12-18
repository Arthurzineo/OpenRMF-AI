package organizational_profile

const (
	GapLabelNone   = "none"
	GapLabelLow    = "low"
	GapLabelMedium = "medium"
	GapLabelHigh   = "high"
)

func GapLabel(gap int) string {
	switch {
	case gap <= 0:
		return GapLabelNone
	case gap == 1:
		return GapLabelLow
	case gap == 2:
		return GapLabelMedium
	default:
		return GapLabelHigh
	}
}

func validGapLabel(label string) bool {
	switch label {
	case GapLabelNone, GapLabelLow, GapLabelMedium, GapLabelHigh:
		return true
	default:
		return false
	}
}
