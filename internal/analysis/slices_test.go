package analysis

// I-V26.P1/P2/P4（E-V26-1）：切片定义、切片指标与归因分解的行为判据与证据产物。
//
// 钉住：定义版本化且缺失拒绝出报告；每个声明的切片都出现在结果里（含无观测者）；
// 分解不平显式给残差、不摊平。

import (
	"math"
	"strings"
	"testing"
)

func regimeDefinition(t *testing.T) SliceDefinition {
	t.Helper()
	def, err := NewSliceDefinition("regime.cn.v1", "1", SliceKindRegime, []string{"calm", "normal", "stress", "crisis"})
	if err != nil {
		t.Fatalf("NewSliceDefinition: %v", err)
	}
	return def
}

// regimeObservations 给出 calm/normal/stress 三档观测，crisis 故意缺失。
func regimeObservations() []SliceObs {
	rng := &lcg{state: 512018}
	build := func(n int, meanReturn, sd, turnover float64) ([]float64, []float64) {
		returns := make([]float64, n)
		turnovers := make([]float64, n)
		for i := 0; i < n; i++ {
			returns[i] = meanReturn + sd*rng.normal()
			turnovers[i] = turnover + 0.02*math.Abs(rng.normal())
		}
		return returns, turnovers
	}
	calmRet, calmTurn := build(60, 0.0010, 0.006, 0.18)
	normalRet, normalTurn := build(40, 0.0005, 0.007, 0.30)
	stressRet, stressTurn := build(12, -0.0040, 0.010, 0.55)
	return []SliceObs{
		{Slice: "calm", Returns: calmRet, Turnover: calmTurn, Exposure: 0.45},
		{Slice: "normal", Returns: normalRet, Turnover: normalTurn, Exposure: 0.40},
		{Slice: "stress", Returns: stressRet, Turnover: stressTurn, Exposure: 0.15},
	}
}

func TestSliceDefinition(t *testing.T) {
	def := regimeDefinition(t)
	if def.Kind != SliceKindRegime || len(def.Labels) != 4 {
		t.Fatalf("定义 = %+v", def)
	}
	catalog, err := NewSliceCatalog(def)
	if err != nil {
		t.Fatalf("NewSliceCatalog: %v", err)
	}
	if _, err := catalog.Resolve("regime.cn.v1"); err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if _, err := catalog.Resolve("regime.us.v1"); err == nil {
		t.Fatal("未注册的切片定义必须拒绝出报告")
	}

	if _, err := NewSliceDefinition("", "1", SliceKindRegime, []string{"a", "b"}); err == nil {
		t.Fatal("缺 id 必须拒绝")
	}
	if _, err := NewSliceDefinition("x", "", SliceKindRegime, []string{"a", "b"}); err == nil {
		t.Fatal("缺 version 必须拒绝")
	}
	if _, err := NewSliceDefinition("x", "1", "mood", []string{"a", "b"}); err == nil {
		t.Fatal("未支持的切片类型必须拒绝")
	}
	if _, err := NewSliceDefinition("x", "1", SliceKindTrend, []string{"only"}); err == nil {
		t.Fatal("少于 2 个标签必须拒绝")
	}
	if _, err := NewSliceDefinition("x", "1", SliceKindTrend, []string{"a", "a"}); err == nil {
		t.Fatal("重复标签必须拒绝")
	}

	v2WriteOrCompare(t, "E-V26-1", "slices.md", renderSliceEvidence(t, def, mustSlices(t, def)))
	v2WriteOrCompare(t, "E-V26-1", "metrics.json", v2Metrics(t, sliceMetricsJSON(t, def, mustSlices(t, def))))
}

func TestSliceMetrics(t *testing.T) {
	def := regimeDefinition(t)
	rows, err := EvaluateSlices(def, regimeObservations())
	if err != nil {
		t.Fatalf("EvaluateSlices: %v", err)
	}
	if len(rows) != 4 {
		t.Fatalf("rows = %d, want 4（定义的每个标签都要出现）", len(rows))
	}
	byLabel := make(map[string]SliceMetrics, len(rows))
	for _, row := range rows {
		byLabel[row.Slice] = row
	}
	if row := byLabel["calm"]; !row.Known || row.Samples != 60 {
		t.Fatalf("calm = %+v", row)
	}
	if row := byLabel["calm"]; row.MeanCI.Level != DefaultCILevel ||
		row.MeanReturn < row.MeanCI.Lower || row.MeanReturn > row.MeanCI.Upper {
		t.Fatalf("calm 均值 %.6f 不在区间 [%.6f, %.6f]", row.MeanReturn, row.MeanCI.Lower, row.MeanCI.Upper)
	}
	if row := byLabel["stress"]; row.Known {
		t.Fatalf("stress 只有 12 期 < %d，必须不可判定：%+v", MinSliceSamples, row)
	}
	if row := byLabel["stress"]; !strings.Contains(row.Note, "不可判定") {
		t.Fatalf("stress 未写不可判定原因：%q", row.Note)
	}
	if row := byLabel["stress"]; row.MeanCI.Level != 0 {
		t.Fatalf("不可判定切片不得给区间：%+v", row.MeanCI)
	}
	if row := byLabel["crisis"]; row.Samples != 0 || row.Known || !strings.Contains(row.Note, "没有观测") {
		t.Fatalf("crisis（无观测）必须显式出现且不可判定：%+v", row)
	}
	// 换手与暴露按切片原样统计。
	if row := byLabel["calm"]; math.Abs(row.Turnover-0.18) > 0.05 || row.Exposure != 0.45 {
		t.Fatalf("calm 换手/暴露 = %.4f/%.2f", row.Turnover, row.Exposure)
	}

	// 非法输入。
	bad := regimeObservations()
	bad[0].Slice = "euphoria"
	if _, err := EvaluateSlices(def, bad); err == nil {
		t.Fatal("未声明的切片标签必须拒绝")
	}
	mismatch := regimeObservations()
	mismatch[0].Turnover = mismatch[0].Turnover[:3]
	if _, err := EvaluateSlices(def, mismatch); err == nil {
		t.Fatal("换手序列长度不一致必须拒绝")
	}
	if _, err := EvaluateSlices(def, nil); err == nil {
		t.Fatal("空观测必须拒绝")
	}
}

func TestSliceAttributionBreakdown(t *testing.T) {
	def := regimeDefinition(t)
	rows, err := EvaluateSlices(def, regimeObservations())
	if err != nil {
		t.Fatalf("EvaluateSlices: %v", err)
	}
	total := map[string]float64{"calm": 0.060, "normal": 0.030, "stress": -0.048}
	parts := []AttributionPart{
		{Slice: "calm", Dimension: "industry", Contribution: 0.050},
		{Slice: "calm", Dimension: "style", Contribution: 0.008},
		{Slice: "normal", Dimension: "industry", Contribution: 0.020},
		{Slice: "normal", Dimension: "style", Contribution: 0.008},
		{Slice: "normal", Dimension: "cost", Contribution: 0.002},
		{Slice: "stress", Dimension: "industry", Contribution: -0.040},
		{Slice: "stress", Dimension: "cost", Contribution: -0.008},
	}
	breakdown, err := BuildSliceBreakdown(def, total, parts)
	if err != nil {
		t.Fatalf("BuildSliceBreakdown: %v", err)
	}
	if len(breakdown.Rows) != 3 {
		t.Fatalf("rows = %d, want 3（只分解有总值的切片）", len(breakdown.Rows))
	}
	var calm SliceBreakdownRow
	for _, row := range breakdown.Rows {
		if row.Slice == "calm" {
			calm = row
		}
	}
	if math.Abs(calm.Residual-0.002) > 1e-12 || calm.Balanced {
		t.Fatalf("calm 残差 = %.6f balanced=%v，want 0.002 且不平", calm.Residual, calm.Balanced)
	}
	if breakdown.Balanced {
		t.Fatal("存在不平的行时整体必须标为不平")
	}
	if math.Abs(breakdown.MaxGap-0.002) > 1e-12 {
		t.Fatalf("max gap = %.6f, want 0.002", breakdown.MaxGap)
	}
	if _, err := BuildSliceBreakdown(def, nil, parts); err == nil {
		t.Fatal("缺总值必须拒绝")
	}
	if _, err := BuildSliceBreakdown(def, total, []AttributionPart{{Slice: "calm", Dimension: "beta", Contribution: 1}}); err == nil {
		t.Fatal("未支持的归因维度必须拒绝")
	}
	if _, err := BuildSliceBreakdown(def, map[string]float64{"euphoria": 1}, nil); err == nil {
		t.Fatal("定义外的切片必须拒绝")
	}

	// 章节：必须带交易清单；清单切片必须已声明。
	trades := sliceTradesFixture()
	if _, err := BuildSliceReportSection(def, rows, nil); err == nil {
		t.Fatal("缺交易清单必须拒绝")
	}
	badTrade := append([]SliceTrade(nil), trades...)
	badTrade[0].Slice = "euphoria"
	if _, err := BuildSliceReportSection(def, rows, badTrade); err == nil {
		t.Fatal("交易清单切片未声明必须拒绝")
	}
}

func mustSlices(t *testing.T, def SliceDefinition) []SliceMetrics {
	t.Helper()
	rows, err := EvaluateSlices(def, regimeObservations())
	if err != nil {
		t.Fatalf("EvaluateSlices: %v", err)
	}
	return rows
}

func sliceTradesFixture() []SliceTrade {
	return []SliceTrade{
		{TradeID: "T-0001", Slice: "calm", PnL: 1200, Notional: 200_000},
		{TradeID: "T-0002", Slice: "normal", PnL: -300, Notional: 150_000},
		{TradeID: "T-0003", Slice: "stress", PnL: -900, Notional: 80_000},
	}
}

func sliceMetricsJSON(t *testing.T, def SliceDefinition, rows []SliceMetrics) map[string]any {
	t.Helper()
	known, undetermined := 0, 0
	for _, row := range rows {
		if row.Known {
			known++
		} else {
			undetermined++
		}
	}
	calm := SliceMetrics{}
	for _, row := range rows {
		if row.Slice == "calm" {
			calm = row
		}
	}
	return map[string]any{
		"eid":              "E-V26-1",
		"caliber":          SliceCaliberID,
		"definition_id":    def.ID,
		"version":          def.Version,
		"slices":           len(rows),
		"known":            known,
		"undetermined":     undetermined,
		"calm_samples":     calm.Samples,
		"calm_sharpe":      calm.Sharpe,
		"calm_mean_return": calm.MeanReturn,
		"calm_ci_lower":    calm.MeanCI.Lower,
		"calm_ci_upper":    calm.MeanCI.Upper,
		"min_samples":      MinSliceSamples,
	}
}

func renderSliceEvidence(t *testing.T, def SliceDefinition, rows []SliceMetrics) string {
	t.Helper()
	breakdown, err := BuildSliceBreakdown(def,
		map[string]float64{"calm": 0.060, "normal": 0.030, "stress": -0.048},
		[]AttributionPart{
			{Slice: "calm", Dimension: "industry", Contribution: 0.050},
			{Slice: "calm", Dimension: "style", Contribution: 0.008},
			{Slice: "normal", Dimension: "industry", Contribution: 0.020},
			{Slice: "normal", Dimension: "style", Contribution: 0.008},
			{Slice: "normal", Dimension: "cost", Contribution: 0.002},
			{Slice: "stress", Dimension: "industry", Contribution: -0.040},
			{Slice: "stress", Dimension: "cost", Contribution: -0.008},
		})
	if err != nil {
		t.Fatalf("BuildSliceBreakdown: %v", err)
	}
	var b strings.Builder
	b.WriteString("# E-V26-1 · 分行情切片指标与归因分解\n\n")
	b.WriteString("- 生成方式：`go test ./internal/analysis -run \"TestSliceDefinition|TestSliceMetrics|TestSliceAttributionBreakdown\" -count=1 -v` 的真实计算结果\n")
	b.WriteString("  （数字由同一渲染函数从 `EvaluateSlices` / `BuildSliceBreakdown` 的输出生成，入库版本逐字节比对）。\n")
	b.WriteString("- 切片定义：`" + def.ID + "` v" + def.Version + "（`" + def.Kind + "`），标签 " + strings.Join(def.Labels, " / ") + "。\n")
	b.WriteString("- 失败语义：样本 < " + v2Int(MinSliceSamples) + " 期或无观测 ⇒ `known=false` 并写明不可判定；分解不平 ⇒ 显式给残差。\n\n")
	b.WriteString("## 1. 各切片实测指标\n\n")
	b.WriteString("| 切片 | 样本 | 累计收益 | 均值 | Sharpe | 最大回撤 | 胜率 | 换手 | 暴露 | 均值区间 | known |\n")
	b.WriteString("|---|---|---|---|---|---|---|---|---|---|---|\n")
	for _, row := range rows {
		ci := "—"
		if row.MeanCI.Level > 0 {
			ci = "[" + v2Bps(row.MeanCI.Lower) + ", " + v2Bps(row.MeanCI.Upper) + "]"
		}
		b.WriteString("| " + row.Slice + " | " + v2Int(row.Samples) + " | " + v2Bps(row.TotalReturn) + " | " +
			v2Bps(row.MeanReturn) + " | " + v2Bps(row.Sharpe) + " | " + v2Bps(row.MaxDrawdown) + " | " +
			v2Bps(row.WinRate) + " | " + v2Bps(row.Turnover) + " | " + v2Bps(row.Exposure) + " | " + ci +
			" | " + v2Bool(row.Known) + " |\n")
	}
	b.WriteString("\n## 2. 归因分解（行业 / 风格 / 成本 + 残差）\n\n")
	b.WriteString("| 切片 | 总贡献 | 行业 | 风格 | 成本 | 残差 | 平 |\n|---|---|---|---|---|---|---|\n")
	for _, row := range breakdown.Rows {
		b.WriteString("| " + row.Slice + " | " + v2Bps(row.Total) + " | " + v2Bps(row.Industry) + " | " +
			v2Bps(row.Style) + " | " + v2Bps(row.Cost) + " | " + v2Bps(row.Residual) + " | " + v2Bool(row.Balanced) + " |\n")
	}
	b.WriteString("\n整体分解" + map[bool]string{true: "平衡", false: "不平衡"}[breakdown.Balanced] +
		"，最大残差 " + v2Bps(breakdown.MaxGap) + "（容差 " + v2Bps(SliceAttributionTolerance) + "）。\n")
	return b.String()
}
