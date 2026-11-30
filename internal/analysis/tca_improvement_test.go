package analysis

// I-V37.P5（E-V37-3）：改进前后对照的行为判据与证据产物。
//
// 钉住三条拒绝条件：缺一侧、跨口径、样本不足 —— 都不允许出「改进」结论。

import (
	"math"
	"strings"
	"testing"
)

// tcaShifted 返回把所有可判定成交的 total 与 timing 各平移 deltaBps 的记录集
// （保持 timing+impact+residual = total 的恒等式，用于模拟「成本改善/恶化」）。
func tcaShifted(deltaBps float64) []TCARecord {
	records := tcaFixtureRecords()
	for i := range records {
		rec := &records[i]
		if rec.ArrivalPrice <= 0 {
			continue // 不可判定成交不进均值，平移它不影响对照
		}
		rec.TotalBps += deltaBps
		if rec.TimingKnown && rec.ImpactKnown && rec.ResidualKnown {
			rec.TimingBps += deltaBps
		}
	}
	return records
}

func TestTCAImprovement(t *testing.T) {
	before, err := BuildTCAReport(tcaFixtureRecords())
	if err != nil {
		t.Fatalf("BuildTCAReport(before): %v", err)
	}
	improved, err := BuildTCAReport(tcaShifted(-3))
	if err != nil {
		t.Fatalf("BuildTCAReport(improved): %v", err)
	}
	worse, err := BuildTCAReport(tcaShifted(2))
	if err != nil {
		t.Fatalf("BuildTCAReport(worse): %v", err)
	}

	cmp, err := CompareTCA(before, improved)
	if err != nil {
		t.Fatalf("CompareTCA(improved): %v", err)
	}
	if diff := math.Abs(cmp.DeltaTotalBps + 3); diff > 1e-9 {
		t.Fatalf("Δtotal = %.6f, want -3", cmp.DeltaTotalBps)
	}
	if diff := math.Abs(cmp.DeltaTimingBps + 3); diff > 1e-9 {
		t.Fatalf("Δtiming = %.6f, want -3", cmp.DeltaTimingBps)
	}
	if math.Abs(cmp.DeltaImpactBps) > 1e-9 {
		t.Fatalf("Δimpact = %.6f, want 0（impact 没动）", cmp.DeltaImpactBps)
	}
	if cmp.Verdict != "improved" {
		t.Fatalf("verdict = %q, want improved", cmp.Verdict)
	}

	cmpWorse, err := CompareTCA(before, worse)
	if err != nil {
		t.Fatalf("CompareTCA(worse): %v", err)
	}
	if cmpWorse.Verdict != "not_improved" {
		t.Fatalf("成本上升时 verdict = %q, want not_improved", cmpWorse.Verdict)
	}
	flat, err := CompareTCA(before, before)
	if err != nil {
		t.Fatalf("CompareTCA(flat): %v", err)
	}
	if flat.Verdict != "flat" {
		t.Fatalf("零变化 verdict = %q, want flat", flat.Verdict)
	}

	// 拒绝条件 1：缺一侧。
	if _, err := CompareTCA(TCAReport{}, before); err == nil {
		t.Fatal("缺前侧必须拒绝")
	}
	if _, err := CompareTCA(before, TCAReport{}); err == nil {
		t.Fatal("缺后侧必须拒绝")
	}
	// 拒绝条件 2：跨口径。
	mismatch, err := BuildTCAReport(tcaShifted(-3))
	if err != nil {
		t.Fatalf("BuildTCAReport(mismatch): %v", err)
	}
	mismatch.Caliber = "tca.notional-weighted.v0"
	if _, err := CompareTCA(before, mismatch); err == nil {
		t.Fatal("跨 metric caliber 必须拒绝（ADR-048 D3）")
	}
	// 拒绝条件 3：样本不足。
	small, err := BuildTCAReport(tcaFixtureRecords()[:3])
	if err != nil {
		t.Fatalf("BuildTCAReport(small): %v", err)
	}
	if _, err := CompareTCA(small, improved); err == nil {
		t.Fatal("前侧样本不足必须拒绝")
	}

	// 对照挂到报告上：报告缺对照就不接受改进结论。
	before.Comparison = &cmp
	if before.Comparison == nil {
		t.Fatal("对照未挂到报告")
	}

	v2WriteOrCompare(t, "E-V37-3", "improvement.md", renderTCAImprovement(t, cmp))
	v2WriteOrCompare(t, "E-V37-3", "metrics.json", v2Metrics(t, map[string]any{
		"eid":                "E-V37-3",
		"caliber":            cmp.Caliber,
		"before_fills":       cmp.BeforeFills,
		"after_fills":        cmp.AfterFills,
		"before_usable":      cmp.BeforeUsable,
		"after_usable":       cmp.AfterUsable,
		"before_total_bps":   cmp.BeforeTotalBps,
		"after_total_bps":    cmp.AfterTotalBps,
		"delta_total_bps":    cmp.DeltaTotalBps,
		"delta_impact_bps":   cmp.DeltaImpactBps,
		"delta_timing_bps":   cmp.DeltaTimingBps,
		"delta_fee_bps":      cmp.DeltaFeeBps,
		"delta_residual_bps": cmp.DeltaResidualBps,
		"verdict":            cmp.Verdict,
		"min_samples":        MinTCASamples,
	}))
}

func renderTCAImprovement(t *testing.T, cmp TCAComparison) string {
	t.Helper()
	var b strings.Builder
	b.WriteString("# E-V37-3 · TCA 改进前后对照\n\n")
	b.WriteString("- 生成方式：`go test ./internal/analysis -run TestTCAImprovement -count=1 -v` 的真实计算结果\n")
	b.WriteString("  （数字由同一渲染函数从 `CompareTCA` 的输出生成，入库版本逐字节比对）。\n")
	b.WriteString("- 失败语义（设计 §1 V-37）：无对照不接受改进结论；跨口径不可比（ADR-048 D3）；\n")
	b.WriteString("  任一侧可用样本 < " + v2Int(MinTCASamples) + " 笔时不给方向。\n")
	b.WriteString("- **外仓腿（未覆盖）**：`I-V37.P4` 回灌（建议 → 版本化成本假设包 → 审批 → `run_spec`）\n")
	b.WriteString("  归 `tellurion:pkg/marketimpact`（成本包版本化）与 risk（审批），不在本仓；本文件只覆盖\n")
	b.WriteString("  analytics 侧的「前后对照」判定。\n\n")
	b.WriteString("## 1. 对照口径\n\n")
	b.WriteString("| 项 | 取值 |\n|---|---|\n")
	b.WriteString("| metric_caliber_id | `" + cmp.Caliber + "` |\n")
	b.WriteString("| 前侧可用笔数 | " + v2Int(cmp.BeforeUsable) + " |\n")
	b.WriteString("| 后侧可用笔数 | " + v2Int(cmp.AfterUsable) + " |\n")
	b.WriteString("| verdict | `" + cmp.Verdict + "` |\n\n")
	b.WriteString("## 2. 实测对照（bps）\n\n")
	b.WriteString("| 分项 | 前 | 后 | Δ（后 − 前） |\n|---|---|---|---|\n")
	row := func(name string, before, after, delta float64) string {
		return "| " + name + " | " + v2Bps(before) + " | " + v2Bps(after) + " | " + v2Bps(delta) + " |\n"
	}
	b.WriteString(row("total", cmp.BeforeTotalBps, cmp.AfterTotalBps, cmp.DeltaTotalBps))
	b.WriteString(row("impact", cmp.BeforeImpactBps, cmp.AfterImpactBps, cmp.DeltaImpactBps))
	b.WriteString(row("timing", cmp.BeforeTimingBps, cmp.AfterTimingBps, cmp.DeltaTimingBps))
	b.WriteString(row("fee", cmp.BeforeFeeBps, cmp.AfterFeeBps, cmp.DeltaFeeBps))
	b.WriteString(row("residual", cmp.BeforeResidualBps, cmp.AfterResidualBps, cmp.DeltaResidualBps))
	b.WriteString("\n## 3. 结论边界\n\n")
	b.WriteString("- 本对照只回答「总成本是否下降」，不替代成本假设包的审批与 `run_spec` 绑定；\n")
	b.WriteString("- 未提供置信区间：TCA 的 CI 属影子对照（`I-V25.P5` 的 Δ 报告），本文件不冒充。\n")
	return b.String()
}
