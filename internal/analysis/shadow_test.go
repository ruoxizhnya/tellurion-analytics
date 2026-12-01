package analysis

// I-V25.P5（E-V25-2）：影子增量报告的行为判据与证据产物。
//
// 钉住：ΔSharpe/ΔMaxDD/ΔTurnover/容量四条都带 bootstrap 区间、主指标 verdict 按
// 预注册方向判、样本不足/指纹不符/未封存一律拒绝（缺 CI 报告不完整）。

import (
	"math"
	"strings"
	"testing"
)

// shadowFixture 生成 250 期影子对照：候选侧收益更高、换手更低、容量更大。
func shadowFixture() (ShadowSeries, ShadowSeries) {
	rng := &lcg{state: 774103}
	baseline := ShadowSeries{Label: "baseline.live.v1"}
	candidate := ShadowSeries{Label: "candidate.datapack.v3"}
	for i := 0; i < 250; i++ {
		baseline.Returns = append(baseline.Returns, 0.0004+0.008*rng.normal())
		candidate.Returns = append(candidate.Returns, 0.0025+0.008*rng.normal())
		baseline.Turnovers = append(baseline.Turnovers, 0.50+0.05*math.Abs(rng.normal()))
		candidate.Turnovers = append(candidate.Turnovers, 0.30+0.05*math.Abs(rng.normal()))
		baseline.Capacity = append(baseline.Capacity, 5_000_000*(1+0.05*rng.normal()))
		candidate.Capacity = append(candidate.Capacity, 8_000_000*(1+0.05*rng.normal()))
	}
	return baseline, candidate
}

func TestShadowDelta(t *testing.T) {
	reg := preRegisteredFixture(t)
	fingerprint, err := reg.Seal()
	if err != nil {
		t.Fatalf("Seal: %v", err)
	}
	baseline, candidate := shadowFixture()
	report, err := EvaluateShadow(*reg, fingerprint, baseline, candidate)
	if err != nil {
		t.Fatalf("EvaluateShadow: %v", err)
	}
	if report.Caliber != ShadowCaliberID || report.RegistrationID != reg.RegistrationID {
		t.Fatalf("报告头 = %+v", report)
	}
	if report.Samples != 250 {
		t.Fatalf("samples = %d, want 250", report.Samples)
	}
	if report.Primary.Metric != MetricSharpe || report.Primary.Caliber != "metrics.sharpe.daily.v1" {
		t.Fatalf("主指标 = %+v", report.Primary)
	}
	if report.Primary.Delta <= 0 {
		t.Fatalf("ΔSharpe = %.6f，夹具设计为提升", report.Primary.Delta)
	}
	if report.Verdict != ShadowVerdictImproved {
		t.Fatalf("verdict = %q, want improved", report.Verdict)
	}
	if !report.Complete {
		t.Fatalf("报告应完整（四条区间都在）：%s", report.Note)
	}

	// 每条指标的区间都必须包住点估计且水平正确。
	checkDelta := func(d MetricDelta) {
		t.Helper()
		if d.CI.Level != DefaultCILevel || d.CI.Method != "bootstrap" {
			t.Fatalf("%s 的区间口径 = %+v", d.Metric, d.CI)
		}
		if d.CI.Upper < d.CI.Lower {
			t.Fatalf("%s 的区间倒挂：%+v", d.Metric, d.CI)
		}
		if d.Delta < d.CI.Lower || d.Delta > d.CI.Upper {
			t.Fatalf("%s 的点估计 %.6f 不在区间 [%.6f, %.6f]", d.Metric, d.Delta, d.CI.Lower, d.CI.Upper)
		}
	}
	checkDelta(report.Primary)
	if len(report.Constraints) != 3 {
		t.Fatalf("约束指标 = %d, want 3", len(report.Constraints))
	}
	turnover := MetricDelta{}
	for _, d := range report.Constraints {
		checkDelta(d)
		if d.Metric == MetricTurnover {
			turnover = d
		}
	}
	if turnover.Metric == "" {
		t.Fatal("缺 turnover 约束")
	}
	if turnover.Delta >= 0 {
		t.Fatalf("ΔTurnover = %.6f，夹具设计为下降", turnover.Delta)
	}

	// 可复现：同输入两次同区间。
	again, err := EvaluateShadow(*reg, fingerprint, baseline, candidate)
	if err != nil {
		t.Fatalf("EvaluateShadow(again): %v", err)
	}
	if again.Primary.Delta != report.Primary.Delta || again.Primary.CI != report.Primary.CI {
		t.Fatalf("bootstrap 不可复现：%+v vs %+v", again.Primary, report.Primary)
	}

	// 拒绝条件 1：未封存。
	unsealed, err := NewPreRegisteredMetrics("shadow-unsealed", MetricSpec{
		Name: "sharpe", CaliberID: "metrics.sharpe.daily.v1", Direction: DirectionHigherIsBetter,
	}, nil)
	if err != nil {
		t.Fatalf("NewPreRegisteredMetrics(unsealed): %v", err)
	}
	if _, err := EvaluateShadow(unsealed, "", baseline, candidate); err == nil {
		t.Fatal("未封存注册必须拒绝")
	}
	// 拒绝条件 2：指纹不符。
	if _, err := EvaluateShadow(*reg, strings.Repeat("0", 64), baseline, candidate); err == nil {
		t.Fatal("指纹不符必须拒绝")
	}
	// 拒绝条件 3：样本不足以做区间。
	short := baseline
	short.Returns = baseline.Returns[:10]
	short.Turnovers = baseline.Turnovers[:10]
	short.Capacity = baseline.Capacity[:10]
	if _, err := EvaluateShadow(*reg, fingerprint, short, candidate); err == nil {
		t.Fatal("样本不足必须拒绝（缺 CI 的报告不完整）")
	}
	// 拒绝条件 4：未支持的指标名。
	unsupported, err := NewPreRegisteredMetrics("shadow-unsupported", MetricSpec{
		Name: "calmar", CaliberID: "metrics.calmar.v1", Direction: DirectionHigherIsBetter,
	}, nil)
	if err != nil {
		t.Fatalf("NewPreRegisteredMetrics(unsupported): %v", err)
	}
	unsupportedFP, err := unsupported.Seal()
	if err != nil {
		t.Fatalf("Seal(unsupported): %v", err)
	}
	if _, err := EvaluateShadow(unsupported, unsupportedFP, baseline, candidate); err == nil {
		t.Fatal("未支持指标必须拒绝")
	}
	// 拒绝条件 5：两侧长度不一致 / 缺标签。
	mismatch := candidate
	mismatch.Returns = candidate.Returns[:100]
	if _, err := EvaluateShadow(*reg, fingerprint, baseline, mismatch); err == nil {
		t.Fatal("两侧长度不一致必须拒绝")
	}
	noLabel := baseline
	noLabel.Label = ""
	if _, err := EvaluateShadow(*reg, fingerprint, noLabel, candidate); err == nil {
		t.Fatal("缺标签必须拒绝")
	}

	v2WriteOrCompare(t, "E-V25-2", "delta.md", renderShadowDelta(t, report))
	v2WriteOrCompare(t, "E-V25-2", "metrics.json", v2Metrics(t, map[string]any{
		"eid":                "E-V25-2",
		"caliber":            report.Caliber,
		"registration_id":    report.RegistrationID,
		"fingerprint":        report.Fingerprint,
		"samples":            report.Samples,
		"delta_sharpe":       report.Primary.Delta,
		"delta_sharpe_lower": report.Primary.CI.Lower,
		"delta_sharpe_upper": report.Primary.CI.Upper,
		"verdict":            report.Verdict,
		"constraints_ok":     report.ConstraintsOK,
		"complete":           report.Complete,
		"ci_level":           report.Primary.CI.Level,
		"min_samples":        MinShadowSamples,
	}))
}

func renderShadowDelta(t *testing.T, report ShadowDeltaReport) string {
	t.Helper()
	var b strings.Builder
	b.WriteString("# E-V25-2 · 影子对照增量报告（ΔSharpe / ΔMaxDD / ΔTurnover / 容量）\n\n")
	b.WriteString("- 生成方式：`go test ./internal/analysis -run TestShadowDelta -count=1 -v` 的真实计算结果\n")
	b.WriteString("  （数字由同一渲染函数从 `EvaluateShadow` 的输出生成，入库版本逐字节比对）。\n")
	b.WriteString("- 口径：`" + report.Caliber + "`；指标注册 `" + report.RegistrationID +
		"`，指纹 `" + report.Fingerprint + "`（封存后不可改，ADR-048 D3）。\n")
	b.WriteString("- 失败语义：样本 < " + v2Int(MinShadowSamples) + " 期或未封存/指纹不符一律拒绝出报告（缺 CI 即不完整）。\n\n")
	b.WriteString("## 1. 实测增量（候选 − 基线，bootstrap " + v2Int(DefaultBootstrapRounds) + " 次，" +
		v2Bps(DefaultCILevel) + " 区间）\n\n")
	b.WriteString("| 指标 | metric_caliber_id | 基线 | 候选 | Δ | 区间下限 | 区间上限 |\n|---|---|---|---|---|---|---|\n")
	rows := append([]MetricDelta{report.Primary}, report.Constraints...)
	for _, d := range rows {
		b.WriteString("| " + d.Metric + " | `" + d.Caliber + "` | " + v2Bps(d.Baseline) + " | " + v2Bps(d.Candidate) +
			" | " + v2Bps(d.Delta) + " | " + v2Bps(d.CI.Lower) + " | " + v2Bps(d.CI.Upper) + " |\n")
	}
	b.WriteString("\n## 2. 结论\n\n")
	b.WriteString("- 主指标 verdict：`" + report.Verdict + "`（方向按预注册 `" + report.Primary.Direction + "`）；\n")
	b.WriteString("- 约束指标全部满足：`" + v2Bool(report.ConstraintsOK) + "`；\n")
	b.WriteString("- 报告完整（四条区间齐备）：`" + v2Bool(report.Complete) + "`。\n\n")
	b.WriteString("## 3. 未覆盖的外仓腿\n\n")
	b.WriteString("- `I-V25.P1/P2`（基线身份与口径版本化 / 影子撮合与账本同模式）归 `tellurion:pkg/backtest` 与 strategy；\n")
	b.WriteString("- `I-V25.P4`（影子任务调度与同点回放）归 `tellurion-orchestration`；\n")
	b.WriteString("- `I-V25.P6`（晋级门禁）归 `tellurion-strategy`。本文件只覆盖 analytics 侧的增量报告腿。\n")
	return b.String()
}
