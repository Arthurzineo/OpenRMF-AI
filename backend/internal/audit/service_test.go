package audit

import "testing"

func TestReportEntityIsFilterable(t *testing.T) {
	if !knownEntityType(EntityReport) || knownEntityType("unknown") {
		t.Fatal("audit must accept reports and reject unknown entities")
	}
}
