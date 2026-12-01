package analysis

// I-V05.P3（E-V05-2）：边际贡献评估的行为判据与证据产物。
//
// 钉住：IC 与 ΔSharpe/ΔMaxDD/ΔTurnover 都带区间；样本不足标不可判定；因子退化拒绝；
// 只有 ΔSharpe 区间下沿 > 0 才给「有正贡献」。

import (
	"math"
	"strings"
	"testing"
)

// contributionFixture 造 200 期数据：因子对前瞻收益有正预测力，加入后收益更高、换手更低。
func contributionFixture() ContributionRequest {
	rng := &lcg{state: 909001}
	req := ContributionRequest{SourceID: "datasource.orderflow.v2"}
	for i := 0; i < 500; i++ {
		signal := rng.normal()
		fwd := 0.02*signal + 0.01*rng.normal()
		req.FactorValues = append(req.FactorValues, signal)
		req.ForwardReturns = append(req.ForwardReturns, fwd)
		req.BaseReturns = append(req.BaseReturns, 0.0003+0.006*rng.normal())
		req.AugmentedReturns = append(req.AugmentedReturns, 0.0003+0.002*signal*signal+0.006*rng.normal())
		req.BaseTurnovers = append(req.BaseTurnovers, 0.40+0.05*math.Abs(rng.normal()))
		req.AugmentedTurnovers = append(req.AugmentedTurnovers, 0.35+0.05*math.Abs(rng.normal()))
	}
	return req
}

func TestContribution(t *testing.T) {
	req := contributionFixture()
	report, err := EvaluateContribution(req)
	if err != nil {
		t.Fatalf("EvaluateContribution: %v", err)
	}
	if report.Caliber != ContributionCaliberID || report.Samples != 500 {
		t.Fatalf("报告头 = %+v", report)
	}
	if !report.Known || report.Verdict == ContributionVerdictUndetermined {
		t.Fatalf("500 期应可下结论：%+v", report)
	}
	if report.IC < 0.5 {
		t.Fatalf("IC = %.4f，夹具设计为强正相关", report.IC)
	}
	if report.IC < report.ICCI.Lower || report.IC > report.ICCI.Upper {
		t.Fatalf("IC %.4f 不在区间 [%.4f, %.4f]", report.IC, report.ICCI.Lower, report.ICCI.Upper)
	}
	if report.ICCI.Level != DefaultCILevel || report.ICCI.Method != "bootstrap" {
		t.Fatalf("IC 区间口径 = %+v", report.ICCI)
	}

	deltas := []MetricDelta{report.DeltaSharpe, report.DeltaMaxDrawdown, report.DeltaTurnover}
	for _, d := range deltas {
		if d.CI.Level != DefaultCILevel {
			t.Fatalf("%s 缺区间：%+v", d.Metric, d.CI)
		}
		if d.Delta < d.CI.Lower || d.Delta > d.CI.Upper {
			t.Fatalf("%s 点估计 %.6f 不在区间 [%.6f, %.6f]", d.Metric, d.Delta, d.CI.Lower, d.CI.Upper)
		}
		if d.Caliber == "" {
			t.Fatalf("%s 缺 metric_caliber_id（ADR-048 D1/D3）", d.Metric)
		}
	}
	if report.DeltaSharpe.Delta <= 0 || report.DeltaSharpe.CI.Lower <= 0 {
		t.Fatalf("ΔSharpe = %.6f（下沿 %.6f），夹具设计为显著正贡献", report.DeltaSharpe.Delta, report.DeltaSharpe.CI.Lower)
	}
	if report.Verdict != ContributionVerdictPositive {
		t.Fatalf("verdict = %q, want contributes", report.Verdict)
	}
	if report.DeltaTurnover.Delta >= 0 {
		t.Fatalf("ΔTurnover = %.6f，夹具设计为下降", report.DeltaTurnover.Delta)
	}

	// 无可测贡献：增强侧只是换了一批噪声。
	noisy := contributionFixture()
	rng := &lcg{state: 515151}
	for i := range noisy.AugmentedReturns {
		noisy.AugmentedReturns[i] = 0.0003 + 0.006*rng.normal()
	}
	noEvidence, err := EvaluateContribution(noisy)
	if err != nil {
		t.Fatalf("EvaluateContribution(noisy): %v", err)
	}
	if noEvidence.Verdict != ContributionVerdictNoEvidence {
		t.Fatalf("噪声增强 verdict = %q, want no_evidence（ΔSharpe 区间下沿未 > 0，下沿 %.6f）",
			noEvidence.Verdict, noEvidence.DeltaSharpe.CI.Lower)
	}
	if !strings.Contains(noEvidence.Note, "无证据") {
		t.Fatalf("无证据时未写原因：%q", noEvidence.Note)
	}

	// 小样本：不可判定，不给方向。
	short := contributionFixture()
	short.BaseReturns = short.BaseReturns[:10]
	short.AugmentedReturns = short.AugmentedReturns[:10]
	short.BaseTurnovers = short.BaseTurnovers[:10]
	short.AugmentedTurnovers = short.AugmentedTurnovers[:10]
	short.FactorValues = short.FactorValues[:10]
	short.ForwardReturns = short.ForwardReturns[:10]
	small, err := EvaluateContribution(short)
	if err != nil {
		t.Fatalf("EvaluateContribution(short): %v", err)
	}
	if small.Known || small.Verdict != ContributionVerdictUndetermined {
		t.Fatalf("10 期 < %d 必须不可判定：%+v", MinContributionSamples, small)
	}
	if !strings.Contains(small.Note, "不可判定") {
		t.Fatalf("小样本未写原因：%q", small.Note)
	}

	// 退化因子：方差为 0，IC 不可判定，必须拒绝而不是给 0。
	degenerate := contributionFixture()
	for i := range degenerate.FactorValues {
		degenerate.FactorValues[i] = 1
	}
	if _, err := EvaluateContribution(degenerate); err == nil {
		t.Fatal("因子无方差必须拒绝")
	}
	// 长度不一致 / 缺 source_id。
	mismatch := contributionFixture()
	mismatch.ForwardReturns = mismatch.ForwardReturns[:100]
	if _, err := EvaluateContribution(mismatch); err == nil {
		t.Fatal("序列长度不一致必须拒绝")
	}
	noSource := contributionFixture()
	noSource.SourceID = ""
	if _, err := EvaluateContribution(noSource); err == nil {
		t.Fatal("缺 source_id 必须拒绝")
	}

	v2WriteOrCompare(t, "E-V05-2", "contribution.md", renderContribution(t, report, noEvidence))
	v2WriteOrCompare(t, "E-V05-2", "metrics.json", v2Metrics(t, map[string]any{
		"eid":                "E-V05-2",
		"caliber":            report.Caliber,
		"source_id":          report.SourceID,
		"samples":            report.Samples,
		"ic":                 report.IC,
		"ic_lower":           report.ICCI.Lower,
		"ic_upper":           report.ICCI.Upper,
		"delta_sharpe":       report.DeltaSharpe.Delta,
		"delta_sharpe_lower": report.DeltaSharpe.CI.Lower,
		"delta_sharpe_upper": report.DeltaSharpe.CI.Upper,
		"delta_max_drawdown": report.DeltaMaxDrawdown.Delta,
		"delta_turnover":     report.DeltaTurnover.Delta,
		"verdict":            report.Verdict,
		"min_samples":        MinContributionSamples,
		"noise_verdict":      noEvidence.Verdict,
	}))
}

func renderContribution(t *testing.T, report, noEvidence ContributionReport) string {
	t.Helper()
	var b strings.Builder
	b.WriteString("# E-V05-2 · 数据源边际贡献评估\n\n")
	b.WriteString("- 生成方式：`go test ./internal/analysis -run TestContribution -count=1 -v` 的真实计算结果\n")
	b.WriteString("  （数字由同一渲染函数从 `EvaluateContribution` 的输出生成，入库版本逐字节比对）。\n")
	b.WriteString("- 口径：`" + report.Caliber + "`；IC = 因子值与前瞻收益的 Pearson 相关；\n")
	b.WriteString("  ΔSharpe/ΔMaxDD/ΔTurnover 均为「含数据源 − 不含」的 bootstrap " + v2Int(DefaultBootstrapRounds) + " 次，" +
		v2Bps(DefaultCILevel) + " 区间。\n")
	b.WriteString("- 失败语义：样本 < " + v2Int(MinContributionSamples) + " 期 ⇒ 不可判定；因子无方差 ⇒ 拒绝出 IC。\n")
	b.WriteString("- **权威口径提示**：净值/回撤/Sharpe 的唯一定义在 core `pkg/backtest/metrics`（ADR-048 D1），此处是参考实现。\n\n")
	b.WriteString("## 1. 实测结果（数据源 `" + report.SourceID + "`，样本 " + v2Int(report.Samples) + " 期）\n\n")
	b.WriteString("| 指标 | 基线 | 含数据源 | Δ | 区间下限 | 区间上限 |\n|---|---|---|---|---|---|\n")
	for _, d := range []MetricDelta{report.DeltaSharpe, report.DeltaMaxDrawdown, report.DeltaTurnover} {
		b.WriteString("| " + d.Metric + " | " + v2Bps(d.Baseline) + " | " + v2Bps(d.Candidate) + " | " +
			v2Bps(d.Delta) + " | " + v2Bps(d.CI.Lower) + " | " + v2Bps(d.CI.Upper) + " |\n")
	}
	b.WriteString("\n| IC | 区间 |\n|---|---|\n")
	b.WriteString("| " + v2Bps(report.IC) + " | [" + v2Bps(report.ICCI.Lower) + ", " + v2Bps(report.ICCI.Upper) + "] |\n\n")
	b.WriteString("## 2. 结论\n\n")
	b.WriteString("- verdict：`" + report.Verdict + "`（判据：ΔSharpe 区间下沿 > 0 才算有正贡献）；\n")
	b.WriteString("- 对照：把增强侧换成纯噪声后的 verdict = `" + noEvidence.Verdict + "`（" + noEvidence.Note + "）。\n")
	return b.String()
}
