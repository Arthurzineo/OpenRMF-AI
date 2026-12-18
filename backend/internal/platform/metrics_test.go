package platform

import "testing"

func TestCountBandDoesNotExposeSmallExactCounts(t *testing.T) {
	tests := []struct {
		count int
		want  string
	}{
		{0, "0"}, {1, "1-4"}, {4, "1-4"}, {5, "5-19"}, {19, "5-19"}, {20, "20+"},
	}
	for _, test := range tests {
		if got := countBand(test.count); got != test.want {
			t.Errorf("countBand(%d)=%q, want %q", test.count, got, test.want)
		}
	}
}

func TestPlatformPermissionsAreIndependentOfTenantRoles(t *testing.T) {
	tests := []struct {
		role   string
		action Action
		want   bool
	}{
		{"owner", ActionAudit, true}, {"operator", ActionCreate, true},
		{"operator", ActionAudit, false}, {"auditor", ActionRead, true},
		{"auditor", ActionMetrics, true}, {"auditor", ActionManage, false},
		{"admin", ActionRead, false}, {"", ActionRead, false},
	}
	for _, test := range tests {
		if got := roleAllows(test.role, test.action); got != test.want {
			t.Errorf("roleAllows(%q,%q)=%t, want %t", test.role, test.action, got, test.want)
		}
	}
}
