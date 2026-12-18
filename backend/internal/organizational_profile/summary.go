package organizational_profile

import "math"

type SummaryResult struct {
	CurrentScore       float64            `json:"current_score"`
	TargetScore        float64            `json:"target_score"`
	ProgressPercentage float64            `json:"progress_percentage"`
	ScoresByFunction   map[string]float64 `json:"scores_by_function"`
	Gaps               GapCounts          `json:"gaps"`
}

func ComputeSummary(items []*ProfileItem) SummaryResult {
	result := SummaryResult{
		ScoresByFunction: emptyFunctionScores(),
	}

	var currentTotal, targetTotal float64
	var eligibleCount int
	functionTotals := emptyFunctionScores()
	functionCounts := map[string]int{}

	for _, item := range items {
		if item == nil || isNotApplicable(item) || item.CurrentLevel == nil || item.TargetLevel == nil {
			continue
		}

		current := float64(*item.CurrentLevel)
		target := float64(*item.TargetLevel)
		currentTotal += current
		targetTotal += target
		eligibleCount++

		function := string(item.Function)
		functionTotals[function] += current
		functionCounts[function]++

		incrementGapCounts(&result.Gaps, GapLabel(*item.TargetLevel-*item.CurrentLevel))
	}

	if eligibleCount == 0 {
		return result
	}

	result.CurrentScore = round1(currentTotal / float64(eligibleCount))
	result.TargetScore = round1(targetTotal / float64(eligibleCount))
	if result.TargetScore != 0 {
		result.ProgressPercentage = round1(result.CurrentScore / result.TargetScore * 100)
	}

	for _, function := range profileFunctions() {
		key := string(function)
		if functionCounts[key] > 0 {
			result.ScoresByFunction[key] = round1(functionTotals[key] / float64(functionCounts[key]))
		}
	}

	return result
}

func round1(x float64) float64 {
	return math.Round(x*10) / 10
}

func emptyFunctionScores() map[string]float64 {
	return map[string]float64{
		string(FunctionGovern):  0,
		string(FunctionMap):     0,
		string(FunctionMeasure): 0,
		string(FunctionManage):  0,
	}
}

func isNotApplicable(item *ProfileItem) bool {
	return item.Status != nil && *item.Status == StatusNotApplicable
}
