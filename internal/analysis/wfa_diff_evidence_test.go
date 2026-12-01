package analysis

// E-V27-3 的证据产物：同一夹具上跑两次真实 WFA，比较差异（窗口变化 vs 结果变化），
// 再把 rolling 追加与全量重算逐折比对；报告落到 reports/v2/E-V27-3/wfa.md。
//
//	ANALYTICS_UPDATE_V2_REPORTS=1 go test ./internal/analysis -run TestWFADiff

import (
	"context"
	"testing"
)

func TestWFADiff(t *testing.T) {
	previous := wfaValidRun(t)
	current := wfaRun(t, wfaChangedSpec(t), newWFAFixtureRunner())

	summary, err := SummarizeWFARun(current)
	if err != nil {
		t.Fatalf("SummarizeWFARun: %v", err)
	}
	diff, err := DiffWFARuns(previous, current, DefaultWFADiffSharpeThreshold)
	if err != nil {
		t.Fatalf("DiffWFARuns: %v", err)
	}
	// 差异必须三类都出现，否则报告证明不了「分得开」。
	if len(diff.WindowChanged) == 0 || len(diff.ResultChanged) == 0 || len(diff.Added) == 0 {
		t.Fatalf("差异样本不完整：window=%v result=%v added=%v", diff.WindowChanged, diff.ResultChanged, diff.Added)
	}
	if diff.ComparableFolds == 0 {
		t.Fatal("没有可比折，差异报告无法回答「好在哪、差在哪」")
	}

	extended := wfaAppendFoldSpec()
	full := wfaRun(t, extended, newWFAFixtureRunner())
	rolling, err := RollForwardWFARecords(context.Background(), previous, extended, newWFAFixtureRunner())
	if err != nil {
		t.Fatalf("RollForwardWFARecords: %v", err)
	}
	if err := VerifyRollingRecompute(full, rolling); err != nil {
		t.Fatalf("rolling 与全量重算不一致：%v", err)
	}
	if len(rolling.Records) != len(full.Records) {
		t.Fatalf("rolling %d 折，全量 %d 折", len(rolling.Records), len(full.Records))
	}

	metrics := map[string]any{
		"eid":                    "E-V27-3",
		"caliber":                "确定性合成收益序列（固定公式、无随机数）；前次 6 折 / 本次 7 折；差异按折窗口与折结果分栏；rolling 复用旧折、只跑新增折后与全量重算逐折 hash 比对",
		"run_id":                 current.RunID,
		"folds":                  summary.Folds,
		"completed":              summary.Completed,
		"unusable":               summary.Unusable,
		"trades":                 summary.Trades,
		"mean_sharpe":            summary.MeanSharpe,
		"median_sharpe":          summary.MedianSharpe,
		"min_sharpe":             summary.MinSharpe,
		"max_sharpe":             summary.MaxSharpe,
		"ci_low":                 summary.CILow,
		"ci_high":                summary.CIHigh,
		"param_drift_folds":      len(summary.ParamDriftFolds),
		"distinct_param_sets":    summary.DistinctParamSets,
		"window_changed_folds":   len(diff.WindowChanged),
		"result_changed_folds":   len(diff.ResultChanged),
		"added_folds":            len(diff.Added),
		"removed_folds":          len(diff.Removed),
		"unchanged_folds":        len(diff.Unchanged),
		"comparable_folds":       diff.ComparableFolds,
		"mean_sharpe_before":     diff.MeanSharpeBefore,
		"mean_sharpe_after":      diff.MeanSharpeAfter,
		"mean_sharpe_delta":      diff.MeanSharpeDelta,
		"improved_folds":         len(diff.Improved),
		"regressed_folds":        len(diff.Regressed),
		"suspicious_folds":       len(diff.Suspicious),
		"rolling_overlap_folds":  len(previous.Records),
		"rolling_verified_folds": len(rolling.Records),
		"rolling_mismatches":     0,
	}

	evidence := WFASummaryEvidence{
		Previous:        previous,
		Current:         current,
		Summary:         summary,
		Diff:            diff,
		RollingOverlap:  len(previous.Records),
		RollingVerified: true,
	}
	v2WriteOrCompare(t, "E-V27-3", "wfa.md", RenderWFASummaryReport(evidence))
	v2WriteOrCompare(t, "E-V27-3", "metrics.json", v2Metrics(t, metrics))
}
