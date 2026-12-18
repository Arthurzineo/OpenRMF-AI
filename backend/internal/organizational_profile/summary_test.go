package organizational_profile

import "testing"

func TestComputeSummaryEmpty(t *testing.T) {
	got := ComputeSummary(nil)

	assertFloat(t, got.CurrentScore, 0)
	assertFloat(t, got.TargetScore, 0)
	assertFloat(t, got.ProgressPercentage, 0)
	assertFunctionScores(t, got.ScoresByFunction, map[string]float64{
		"govern":  0,
		"map":     0,
		"measure": 0,
		"manage":  0,
	})
	if got.Gaps != (GapCounts{}) {
		t.Fatalf("gaps = %#v, want all zero", got.Gaps)
	}
}

func TestComputeSummaryCanonicalScenario(t *testing.T) {
	items := []*ProfileItem{}
	addSummaryItems(&items, FunctionGovern, 4, 3, 3, 2, 2, 2)
	addSummaryItems(&items, FunctionMap, 4, 4, 3, 3, 3, 3, 3, 3)
	addSummaryItems(&items, FunctionMeasure, 4,
		2, 2, 2, 2, 2, 2, 2, 2, 2, 2,
		2, 2, 2, 2, 2, 1, 1, 1, 1, 1,
	)
	addSummaryItems(&items, FunctionManage, 4, 2, 2)

	got := ComputeSummary(items)

	assertFloat(t, got.CurrentScore, 2.1)
	assertFloat(t, got.TargetScore, 4.0)
	assertFloat(t, got.ProgressPercentage, 52.5)
	assertFunctionScores(t, got.ScoresByFunction, map[string]float64{
		"govern":  2.4,
		"map":     3.1,
		"measure": 1.8,
		"manage":  2.0,
	})
	if got.Gaps != (GapCounts{None: 1, Low: 8, Medium: 20, High: 5}) {
		t.Fatalf("gaps = %#v, want canonical synthetic counts", got.Gaps)
	}
}

func TestComputeSummaryAllCurrentEqualsTarget(t *testing.T) {
	items := []*ProfileItem{
		summaryItem(FunctionGovern, 3, 3),
		summaryItem(FunctionMap, 3, 3),
		summaryItem(FunctionMeasure, 3, 3),
		summaryItem(FunctionManage, 3, 3),
	}

	got := ComputeSummary(items)

	assertFloat(t, got.CurrentScore, 3.0)
	assertFloat(t, got.TargetScore, 3.0)
	assertFloat(t, got.ProgressPercentage, 100.0)
	assertFunctionScores(t, got.ScoresByFunction, map[string]float64{
		"govern":  3.0,
		"map":     3.0,
		"measure": 3.0,
		"manage":  3.0,
	})
	if got.Gaps != (GapCounts{None: 4}) {
		t.Fatalf("gaps = %#v, want all none", got.Gaps)
	}
}

func TestComputeSummarySkipsNotApplicable(t *testing.T) {
	items := []*ProfileItem{
		summaryItem(FunctionGovern, 2, 4),
		summaryItem(FunctionMap, 4, 4),
		summaryItemWithStatus(FunctionMeasure, 5, 5, StatusNotApplicable),
	}

	got := ComputeSummary(items)

	assertFloat(t, got.CurrentScore, 3.0)
	assertFloat(t, got.TargetScore, 4.0)
	assertFloat(t, got.ProgressPercentage, 75.0)
	assertFunctionScores(t, got.ScoresByFunction, map[string]float64{
		"govern":  2.0,
		"map":     4.0,
		"measure": 0,
		"manage":  0,
	})
	if got.Gaps != (GapCounts{None: 1, Medium: 1}) {
		t.Fatalf("gaps = %#v, want not_applicable excluded", got.Gaps)
	}
}

func addSummaryItems(items *[]*ProfileItem, function Function, target int, currents ...int) {
	for _, current := range currents {
		*items = append(*items, summaryItem(function, current, target))
	}
}

func summaryItem(function Function, currentLevel, targetLevel int) *ProfileItem {
	return &ProfileItem{
		Function:     function,
		CurrentLevel: &currentLevel,
		TargetLevel:  &targetLevel,
	}
}

func summaryItemWithStatus(function Function, currentLevel, targetLevel int, status Status) *ProfileItem {
	item := summaryItem(function, currentLevel, targetLevel)
	item.Status = &status
	return item
}

func assertFunctionScores(t *testing.T, got, want map[string]float64) {
	t.Helper()

	if len(got) != len(want) {
		t.Fatalf("scores_by_function has %d keys, want %d: %#v", len(got), len(want), got)
	}
	for key, wantValue := range want {
		gotValue, ok := got[key]
		if !ok {
			t.Fatalf("scores_by_function[%q] missing", key)
		}
		assertFloat(t, gotValue, wantValue)
	}
}

func assertFloat(t *testing.T, got, want float64) {
	t.Helper()

	if got != want {
		t.Fatalf("got %.1f, want %.1f", got, want)
	}
}
