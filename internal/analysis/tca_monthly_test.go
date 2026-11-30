package analysis

// I-V37.P6（E-V37-2）：月度 TCA 章节的行为判据与证据产物。
//
// 钉住：月度章节按自然月切片、按日聚合、缺月份必须报错（缺章节的报告不完整）、
// 高滑点标的只从可下结论的分组里取（小样本不登顶）。

import (
	"math"
	"strconv"
	"strings"
	"testing"
	"time"
)

// tcaMonthlyRecords 把主夹具复制到三个交易日（03-02 / 03-09 / 03-16），
// 让月度章节与「按标的」分组都有可下结论的样本。
func tcaMonthlyRecords() []TCARecord {
	base := tcaFixtureRecords()
	out := make([]TCARecord, 0, len(base)*3)
	for day := 0; day < 3; day++ {
		for _, rec := range base {
			clone := rec
			clone.FillID = rec.FillID + "-d" + strconv.Itoa(day+1)
			clone.FilledAt = time.Date(2026, 3, 2+7*day, rec.FilledAt.Hour(), rec.FilledAt.Minute(), 0, 0, tcaLocation)
			out = append(out, clone)
		}
	}
	return out
}

func TestTCAMonthly(t *testing.T) {
	report, err := BuildTCAReport(tcaMonthlyRecords())
	if err != nil {
		t.Fatalf("BuildTCAReport: %v", err)
	}
	if err := report.Aggregate(); err != nil {
		t.Fatalf("Aggregate: %v", err)
	}
	if err := report.AttachMonthly("2026-03"); err != nil {
		t.Fatalf("AttachMonthly: %v", err)
	}
	monthly := report.Monthly
	if monthly == nil {
		t.Fatal("月度章节为空")
	}
	if monthly.Month != "2026-03" {
		t.Fatalf("month = %q, want 2026-03", monthly.Month)
	}
	if monthly.Fills != 42 || monthly.Usable != 39 || monthly.Undetermined != 3 {
		t.Fatalf("monthly fills/usable/undetermined = %d/%d/%d, want 42/39/3",
			monthly.Fills, monthly.Usable, monthly.Undetermined)
	}
	if !monthly.Known {
		t.Fatalf("月度可用 39 ≥ %d，应可下结论：%s", MinTCASamples, monthly.Note)
	}
	if len(monthly.Days) != 3 {
		t.Fatalf("月度天数 = %d, want 3", len(monthly.Days))
	}
	for i := 1; i < len(monthly.Days); i++ {
		if monthly.Days[i-1].Date >= monthly.Days[i].Date {
			t.Fatalf("日聚合未按日期升序：%v", monthly.Days)
		}
	}
	daySum := 0
	for _, d := range monthly.Days {
		daySum += d.Fills
	}
	if daySum != monthly.Fills {
		t.Fatalf("日聚合笔数合计 %d ≠ 月度笔数 %d", daySum, monthly.Fills)
	}

	// 高滑点标的：只列可下结论的标的，按加权总成本降序，最多 3 个。
	if len(monthly.TopSymbols) != 3 {
		t.Fatalf("top symbols = %d, want 3（%v）", len(monthly.TopSymbols), monthly.TopSymbols)
	}
	for i := 1; i < len(monthly.TopSymbols); i++ {
		if monthly.TopSymbols[i-1].TotalBps < monthly.TopSymbols[i].TotalBps {
			t.Fatalf("top symbols 未按成本降序：%v", monthly.TopSymbols)
		}
	}
	// tech 的两只标的成本最高（300750/002594），必须出现在榜上。
	topKeys := []string{monthly.TopSymbols[0].Key, monthly.TopSymbols[1].Key, monthly.TopSymbols[2].Key}
	if !contains(topKeys, "300750.SZ") || !contains(topKeys, "002594.SZ") {
		t.Fatalf("高滑点标的榜 = %v, want 含 300750.SZ 与 002594.SZ", topKeys)
	}

	// 月度加权均值与独立累加一致。
	var want notionalWeighted
	for _, rec := range tcaMonthlyRecords() {
		if strings.HasPrefix(rec.FillID, "F-601888") {
			continue
		}
		want.add(rec.Notional, rec.TotalBps)
	}
	if diff := math.Abs(monthly.TotalBps - want.mean()); diff > 1e-9 {
		t.Fatalf("月度加权 total = %.10f, want %.10f", monthly.TotalBps, want.mean())
	}

	// 缺章节必须拒绝：空月份与无成交月份。
	if err := report.AttachMonthly(""); err == nil {
		t.Fatal("空 month 必须拒绝")
	}
	if err := report.AttachMonthly("2026-04"); err == nil {
		t.Fatal("无成交月份必须拒绝（缺章节的报告不完整）")
	}

	v2WriteOrCompare(t, "E-V37-2", "tca.md", renderTCAMonthlyEvidence(t, report))
	v2WriteOrCompare(t, "E-V37-2", "metrics.json", v2Metrics(t, map[string]any{
		"eid":          "E-V37-2",
		"caliber":      report.Caliber,
		"month":        monthly.Month,
		"fills":        monthly.Fills,
		"usable":       monthly.Usable,
		"decomposed":   monthly.Decomposed,
		"undetermined": monthly.Undetermined,
		"notional":     monthly.Notional,
		"total_bps":    monthly.TotalBps,
		"impact_bps":   monthly.ImpactBps,
		"timing_bps":   monthly.TimingBps,
		"fee_bps":      monthly.FeeBps,
		"residual_bps": monthly.ResidualBps,
		"days":         len(monthly.Days),
		"top_symbols":  len(monthly.TopSymbols),
		"min_samples":  MinTCASamples,
	}))
}

func contains(values []string, want string) bool {
	for _, v := range values {
		if v == want {
			return true
		}
	}
	return false
}

// renderTCAMonthlyEvidence 渲染 E-V37-2 报告：聚合分组 + 月度章节（数字取自真实计算）。
func renderTCAMonthlyEvidence(t *testing.T, report TCAReport) string {
	t.Helper()
	monthly := report.Monthly
	var b strings.Builder
	b.WriteString("# E-V37-2 · TCA 聚合与月度报告\n\n")
	b.WriteString("- 生成方式：`go test ./internal/analysis -run TestTCAMonthly -count=1 -v` 的真实计算结果\n")
	b.WriteString("  （数字由同一渲染函数从 `Aggregate()` / `AttachMonthly()` 的输出生成，入库版本逐字节比对）。\n")
	b.WriteString("- 夹具：主夹具复制到 2026-03-02 / 03-09 / 03-16 三个交易日，共 42 笔。\n")
	b.WriteString("- 失败语义：分组可用样本 < " + v2Int(MinTCASamples) + " 笔标 `known=false`；无成交月份拒绝出章节。\n\n")
	b.WriteString("## 1. 月度汇总（`" + monthly.Month + "`）\n\n")
	b.WriteString("| 指标 | 实测 |\n|---|---|\n")
	b.WriteString("| 成交笔数 | " + v2Int(monthly.Fills) + " |\n")
	b.WriteString("| 可用笔数 | " + v2Int(monthly.Usable) + " |\n")
	b.WriteString("| 可分解笔数 | " + v2Int(monthly.Decomposed) + " |\n")
	b.WriteString("| 不可判定笔数 | " + v2Int(monthly.Undetermined) + " |\n")
	b.WriteString("| 成交额合计 | " + v2Bps(monthly.Notional) + " |\n")
	b.WriteString("| 加权 total | " + v2Bps(monthly.TotalBps) + " bps |\n")
	b.WriteString("| 加权 impact | " + v2Bps(monthly.ImpactBps) + " bps |\n")
	b.WriteString("| 加权 timing | " + v2Bps(monthly.TimingBps) + " bps |\n")
	b.WriteString("| 加权 fee | " + v2Bps(monthly.FeeBps) + " bps |\n")
	b.WriteString("| 加权 residual | " + v2Bps(monthly.ResidualBps) + " bps |\n\n")
	b.WriteString("## 2. 按日聚合\n\n")
	b.WriteString("| 日期 | 笔数 | 可用 | 成交额 | 加权 total (bps) |\n|---|---|---|---|---|\n")
	for _, d := range monthly.Days {
		b.WriteString("| " + d.Date + " | " + v2Int(d.Fills) + " | " + v2Int(d.Usable) + " | " +
			v2Bps(d.Notional) + " | " + v2Bps(d.TotalBps) + " |\n")
	}
	b.WriteString("\n## 3. 高滑点标的（可下结论的分组，按加权总成本降序）\n\n")
	b.WriteString("| 标的 | 笔数 | 可用 | 成交额 | 加权 total (bps) |\n|---|---|---|---|---|\n")
	for _, g := range monthly.TopSymbols {
		b.WriteString("| " + g.Key + " | " + v2Int(g.Fills) + " | " + v2Int(g.Usable) + " | " +
			v2Bps(g.Notional) + " | " + v2Bps(g.TotalBps) + " |\n")
	}
	b.WriteString("\n## 4. 多维聚合（全量月份）\n\n")
	b.WriteString("| 维度 | 分组数 | 可下结论分组数 |\n|---|---|---|\n")
	dimTotal := map[string]int{}
	dimKnown := map[string]int{}
	order := []string{}
	for _, g := range report.Groups {
		if _, ok := dimTotal[g.Dimension]; !ok {
			order = append(order, g.Dimension)
		}
		dimTotal[g.Dimension]++
		if g.Known {
			dimKnown[g.Dimension]++
		}
	}
	for _, dim := range order {
		b.WriteString("| " + dim + " | " + v2Int(dimTotal[dim]) + " | " + v2Int(dimKnown[dim]) + " |\n")
	}
	b.WriteString("\n## 5. 时段与规模分组明细\n\n")
	b.WriteString("| 维度 | 分组 | 笔数 | 可用 | 加权 total (bps) | known |\n|---|---|---|---|---|---|\n")
	for _, g := range report.Groups {
		if g.Dimension != "session" && g.Dimension != "size" && g.Dimension != "algorithm" {
			continue
		}
		b.WriteString("| " + g.Dimension + " | " + g.Key + " | " + v2Int(g.Fills) + " | " + v2Int(g.Usable) +
			" | " + v2Bps(g.TotalBps) + " | " + v2Bool(g.Known) + " |\n")
	}
	b.WriteString("\n")
	return b.String()
}

func v2Bool(v bool) string {
	if v {
		return "true"
	}
	return "false"
}
