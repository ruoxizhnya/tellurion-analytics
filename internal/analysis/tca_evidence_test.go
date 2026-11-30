package analysis

// I-V37.P3（E-V37-1）：TCA 归因的行为判据与证据产物。
//
// 钉住：冲击/时机/费用/残差来自账本汇总、市场/行业/选股三段分解的恒等式、
// 行业加权偏差合计为 0、残差 gap 显式给出（不摊进分项）。

import (
	"math"
	"strconv"
	"strings"
	"testing"
)

func TestTCAAttribution(t *testing.T) {
	report, err := BuildTCAReport(tcaFixtureRecords())
	if err != nil {
		t.Fatalf("BuildTCAReport: %v", err)
	}
	if err := report.Attribute(); err != nil {
		t.Fatalf("Attribute: %v", err)
	}
	attr := report.Attribution
	if attr == nil {
		t.Fatal("归因载荷为空")
	}

	// 恒等式：total = market + selection（行业偏差加权后合计为 0）。
	if diff := math.Abs(attr.TotalBps - (attr.MarketBps + attr.SelectionBps)); diff > 1e-9 {
		t.Fatalf("total(%.6f) ≠ market+selection(%.6f)，差 %.3e",
			attr.TotalBps, attr.MarketBps+attr.SelectionBps, diff)
	}
	if math.Abs(attr.ResidualGapBps) > 1e-9 {
		t.Fatalf("残差 gap = %.3e，应为 0（不平的逐笔残差走 P1 的 residual 报告，不在这里摊）", attr.ResidualGapBps)
	}

	// 行业偏差按成交额加权后合计为 0。
	industryWeighted := 0.0
	totalNotional := 0.0
	for _, ind := range attr.Industry {
		industryWeighted += ind.IndustryBps * ind.Notional
		totalNotional += ind.Notional
	}
	if totalNotional <= 0 {
		t.Fatal("行业成交额合计为 0")
	}
	if diff := math.Abs(industryWeighted / totalNotional); diff > 1e-9 {
		t.Fatalf("行业偏差加权合计 = %.3e，应为 0", industryWeighted/totalNotional)
	}

	// 分项来自账本：impact/timing/fee/residual 与 P1 汇总一致。
	if attr.ImpactBps != report.Summary.ImpactBps || attr.TimingBps != report.Summary.TimingBps ||
		attr.FeeBps != report.Summary.FeeBps || attr.ResidualBps != report.Summary.ResidualBps {
		t.Fatal("归因分项与流水线汇总不一致：分项必须原样取账本汇总，不另算")
	}
	if attr.Undetermined != 1 {
		t.Fatalf("undetermined = %d, want 1", attr.Undetermined)
	}

	// 行业均值与独立加权一致（consumer 组 4 笔可用）。
	var want notionalWeighted
	for _, rec := range tcaFixtureRecords() {
		if rec.Sector != "consumer" || rec.FillID == "F-601888" {
			continue
		}
		want.add(rec.Notional, rec.TotalBps)
	}
	consumer := findIndustry(t, attr.Industry, "consumer")
	if diff := math.Abs(consumer.SectorMeanBps - want.mean()); diff > 1e-9 {
		t.Fatalf("consumer 行业均值 = %.10f, want %.10f", consumer.SectorMeanBps, want.mean())
	}
	if consumer.Fills != 4 {
		t.Fatalf("consumer fills = %d, want 4", consumer.Fills)
	}

	// 全部不可判定时归因必须拒绝（不能出一份看起来正常的报告）。
	allBad := []TCARecord{{
		FillID: "F-X", Symbol: "000001.SZ", Side: "buy", Quantity: 100, Notional: 1_000,
		FilledAt: tcaAt(10, 0), ArrivalPrice: 0, TotalBps: 10, FeeBps: 1,
		TimingKnown: true, ImpactKnown: true, ResidualKnown: true,
		Undetermined: []string{"arrival_price"},
	}}
	badReport, err := BuildTCAReport(allBad)
	if err != nil {
		t.Fatalf("BuildTCAReport(allBad): %v", err)
	}
	if err := badReport.Attribute(); err == nil {
		t.Fatal("全部不可判定时归因必须拒绝")
	}

	v2WriteOrCompare(t, "E-V37-1", "tca.md", renderTCATraceEvidence(t, report))
	v2WriteOrCompare(t, "E-V37-1", "metrics.json", v2Metrics(t, map[string]any{
		"eid":                 "E-V37-1",
		"caliber":             report.Caliber,
		"fills":               report.Summary.Fills,
		"usable":              report.Summary.Usable,
		"decomposed":          report.Summary.Decomposed,
		"undetermined":        report.Summary.Undetermined,
		"notional":            report.Summary.Notional,
		"total_bps":           report.Summary.TotalBps,
		"fee_bps":             report.Summary.FeeBps,
		"timing_bps":          report.Summary.TimingBps,
		"impact_bps":          report.Summary.ImpactBps,
		"residual_bps":        report.Summary.ResidualBps,
		"market_bps":          attr.MarketBps,
		"selection_bps":       attr.SelectionBps,
		"attribution_gap_bps": attr.ResidualGapBps,
		"balance_checked":     report.Residual.Checked,
		"balance_mismatched":  report.Residual.Mismatched,
		"min_samples":         MinTCASamples,
	}))
}

func findIndustry(t *testing.T, industries []TCASectorAttribution, sector string) TCASectorAttribution {
	t.Helper()
	for _, ind := range industries {
		if ind.Sector == sector {
			return ind
		}
	}
	t.Fatalf("找不到行业 %q", sector)
	return TCASectorAttribution{}
}

// renderTCATraceEvidence 渲染 E-V37-1 报告（全部数字取自本次真实计算）。
func renderTCATraceEvidence(t *testing.T, report TCAReport) string {
	t.Helper()
	var b strings.Builder
	b.WriteString("# E-V37-1 · TCA 逐笔流水线与分解归因\n\n")
	b.WriteString("- 生成方式：`go test ./internal/analysis -run \"TestTCAPipeline|TestTCAAttribution\" -count=1 -v` 的真实计算结果\n")
	b.WriteString("  （数字由同一渲染函数从 `BuildTCAReport` / `Attribute` 的输出生成，入库版本逐字节比对；不是手写期望值）。\n")
	b.WriteString("- 边界（ADR-048 D4/D5）：逐笔分解归 core `pkg/ledger`；本仓只消费账本 bps，**不重算**；\n")
	b.WriteString("  `arrival_price` 未覆盖的成交计「不可判定」且不进均值。\n")
	b.WriteString("- 夹具：14 笔合成成交（12 笔完整分解、其中 1 笔故意不平 1bp；1 笔缺 impact；1 笔缺 arrival）。\n\n")
	b.WriteString("## 1. 账本消费口径\n\n")
	b.WriteString("| 项 | 取值 |\n|---|---|\n")
	b.WriteString("| metric_caliber_id | `" + report.Caliber + "` |\n")
	b.WriteString("| 聚合权重 | `" + report.Weight + "`（按成交额加权） |\n")
	b.WriteString("| 最小可用样本 | " + v2Int(MinTCASamples) + " 笔 |\n")
	b.WriteString("| 分解恒等式容差 | " + strconv.FormatFloat(TCABalanceToleranceBps, 'g', -1, 64) + " bps |\n\n")
	b.WriteString("## 2. 实测汇总\n\n")
	b.WriteString("| 指标 | 实测 |\n|---|---|\n")
	b.WriteString("| 成交笔数 | " + v2Int(report.Summary.Fills) + " |\n")
	b.WriteString("| 可用笔数（arrival 与 total/fee 可判定） | " + v2Int(report.Summary.Usable) + " |\n")
	b.WriteString("| 可分解笔数（timing/impact/residual 全可判定） | " + v2Int(report.Summary.Decomposed) + " |\n")
	b.WriteString("| 不可判定笔数 | " + v2Int(report.Summary.Undetermined) + " |\n")
	b.WriteString("| 成交额合计 | " + v2Bps(report.Summary.Notional) + " |\n")
	b.WriteString("| 加权 total | " + v2Bps(report.Summary.TotalBps) + " bps |\n")
	b.WriteString("| 加权 fee | " + v2Bps(report.Summary.FeeBps) + " bps |\n")
	b.WriteString("| 加权 timing | " + v2Bps(report.Summary.TimingBps) + " bps |\n")
	b.WriteString("| 加权 impact | " + v2Bps(report.Summary.ImpactBps) + " bps |\n")
	b.WriteString("| 加权 residual | " + v2Bps(report.Summary.ResidualBps) + " bps |\n\n")
	b.WriteString("## 3. 分解残差（不平的笔）\n\n")
	b.WriteString("| 检查笔数 | 不平笔数 | 最大 gap (bps) |\n|---|---|---|\n")
	b.WriteString("| " + v2Int(report.Residual.Checked) + " | " + v2Int(report.Residual.Mismatched) + " | " +
		v2Bps(report.Residual.MaxGapBps) + " |\n\n")
	if len(report.Residual.Rows) == 0 {
		b.WriteString("无不平成交。\n\n")
	} else {
		b.WriteString("| fill_id | total | timing+impact+residual | gap |\n|---|---|---|---|\n")
		for _, row := range report.Residual.Rows {
			b.WriteString("| " + row.FillID + " | " + v2Bps(row.TotalBps) + " | " + v2Bps(row.PartsBps) +
				" | " + v2Bps(row.GapBps) + " |\n")
		}
		b.WriteString("\n")
	}
	if attr := report.Attribution; attr != nil {
		b.WriteString("## 4. 归因分解（冲击 / 时机 / 费用 + 市场 / 行业 / 选股）\n\n")
		b.WriteString("| 分项 | 实测 (bps) |\n|---|---|\n")
		b.WriteString("| total | " + v2Bps(attr.TotalBps) + " |\n")
		b.WriteString("| market | " + v2Bps(attr.MarketBps) + " |\n")
		b.WriteString("| selection | " + v2Bps(attr.SelectionBps) + " |\n")
		b.WriteString("| impact | " + v2Bps(attr.ImpactBps) + " |\n")
		b.WriteString("| timing | " + v2Bps(attr.TimingBps) + " |\n")
		b.WriteString("| fee | " + v2Bps(attr.FeeBps) + " |\n")
		b.WriteString("| residual（账本残差） | " + v2Bps(attr.ResidualBps) + " |\n")
		b.WriteString("| 恒等式差额 | " + v2Bps(attr.ResidualGapBps) + " |\n\n")
		b.WriteString("| 行业 | 笔数 | 成交额 | 行业均值 (bps) | 行业偏差 (bps) |\n|---|---|---|---|---|\n")
		for _, ind := range attr.Industry {
			b.WriteString("| " + ind.Sector + " | " + v2Int(ind.Fills) + " | " + v2Bps(ind.Notional) +
				" | " + v2Bps(ind.SectorMeanBps) + " | " + v2Bps(ind.IndustryBps) + " |\n")
		}
		b.WriteString("\n")
	}
	b.WriteString("## 5. 逐笔明细\n\n")
	b.WriteString("| fill_id | symbol | sector | side | session | size | total | fee | timing | impact | residual | 可判定 |\n")
	b.WriteString("|---|---|---|---|---|---|---|---|---|---|---|---|\n")
	for _, f := range report.Fills {
		status := "是"
		if !f.Usable {
			status = "否（" + strings.Join(f.Undetermined, "/") + "）"
		} else if !f.Decomposed {
			status = "部分（" + strings.Join(f.Undetermined, "/") + "）"
		}
		b.WriteString("| " + f.FillID + " | " + f.Symbol + " | " + f.Sector + " | " + f.Side + " | " + f.Session +
			" | " + f.Size + " | " + v2Bps(f.TotalBps) + " | " + v2Bps(f.FeeBps) + " | " + v2Bps(f.TimingBps) +
			" | " + v2Bps(f.ImpactBps) + " | " + v2Bps(f.ResidualBps) + " | " + status + " |\n")
	}
	b.WriteString("\n")
	return b.String()
}
