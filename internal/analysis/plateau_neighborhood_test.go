package analysis

// I-V24.P2（E-V24-1）：邻域统计与热力图的行为判据与证据产物。
//
// 钉住：均值/方差/最差分位/胜率/换手都按邻域实测点算；样本不足标不可判定但仍
// 返回热力图；热力图矩阵可直接看出高原形态。

import (
	"math"
	"strconv"
	"strings"
	"testing"
)

// plateauPoints 是 3×3 网格上的实测指标（中心 1.4 为峰，周围 0.5~1.2 成片）。
// 顺序固定为网格展开顺序：证据产物要逐字节可复现，不能依赖 map 迭代序。
func plateauPoints() []PlateauPoint {
	return []PlateauPoint{
		{Key: "lookback=5|threshold=0.1", Sharpe: 0.8, Turnover: 0.35, WinRate: 0.52, Evaluated: true},
		{Key: "lookback=5|threshold=0.2", Sharpe: 0.9, Turnover: 0.33, WinRate: 0.55, Evaluated: true},
		{Key: "lookback=5|threshold=0.3", Sharpe: 0.7, Turnover: 0.30, WinRate: 0.50, Evaluated: true},
		{Key: "lookback=10|threshold=0.1", Sharpe: 1.2, Turnover: 0.40, WinRate: 0.58, Evaluated: true},
		{Key: "lookback=10|threshold=0.2", Sharpe: 1.4, Turnover: 0.38, WinRate: 0.60, Evaluated: true},
		{Key: "lookback=10|threshold=0.3", Sharpe: 1.1, Turnover: 0.36, WinRate: 0.57, Evaluated: true},
		{Key: "lookback=20|threshold=0.1", Sharpe: 0.6, Turnover: 0.25, WinRate: 0.49, Evaluated: true},
		{Key: "lookback=20|threshold=0.2", Sharpe: 0.7, Turnover: 0.24, WinRate: 0.51, Evaluated: true},
		{Key: "lookback=20|threshold=0.3", Sharpe: 0.5, Turnover: 0.22, WinRate: 0.47, Evaluated: true},
	}
}

func TestPlateauNeighborhood(t *testing.T) {
	grid := plateauGrid(t)
	points := plateauPoints()
	stats, err := EvaluateNeighborhood(grid, "lookback=10|threshold=0.2", points)
	if err != nil {
		t.Fatalf("EvaluateNeighborhood: %v", err)
	}
	if stats.Caliber != PlateauCaliberID {
		t.Fatalf("caliber = %q", stats.Caliber)
	}
	if stats.Points != 9 || stats.Evaluated != 9 {
		t.Fatalf("points/evaluated = %d/%d, want 9/9", stats.Points, stats.Evaluated)
	}
	if !stats.Usable {
		t.Fatalf("9 点已评估应可下结论：%s", stats.Note)
	}

	sharpes := []float64{0.8, 0.9, 0.7, 1.2, 1.4, 1.1, 0.6, 0.7, 0.5}
	if diff := math.Abs(stats.Mean - mean(sharpes)); diff > 1e-12 {
		t.Fatalf("mean = %.10f, want %.10f", stats.Mean, mean(sharpes))
	}
	if diff := math.Abs(stats.StdDev - sampleStdDev(sharpes)); diff > 1e-12 {
		t.Fatalf("stddev = %.10f, want %.10f", stats.StdDev, sampleStdDev(sharpes))
	}
	// 下尾 10% 分位：排序后 [0.5 0.6 ...]，pos = 0.8 ⇒ 0.5 + 0.8×(0.6−0.5) = 0.58。
	if diff := math.Abs(stats.WorstQuantile - 0.58); diff > 1e-12 {
		t.Fatalf("worst quantile = %.10f, want 0.58", stats.WorstQuantile)
	}
	expectedWinRate := (0.52 + 0.55 + 0.50 + 0.58 + 0.60 + 0.57 + 0.49 + 0.51 + 0.47) / 9
	if diff := math.Abs(stats.WinRate - expectedWinRate); diff > 1e-12 {
		t.Fatalf("win rate = %.10f, want %.10f（邻域内各点胜率的算术平均）", stats.WinRate, expectedWinRate)
	}
	expectedTurnover := (0.35 + 0.33 + 0.30 + 0.40 + 0.38 + 0.36 + 0.25 + 0.24 + 0.22) / 9
	if diff := math.Abs(stats.TurnoverMean - expectedTurnover); diff > 1e-12 {
		t.Fatalf("turnover mean = %.10f, want %.10f", stats.TurnoverMean, expectedTurnover)
	}

	centers := 0
	for _, cell := range stats.Heatmap {
		if cell.Center {
			centers++
			if cell.Key != "lookback=10|threshold=0.2" {
				t.Fatalf("中心标记落在 %q", cell.Key)
			}
		}
	}
	if centers != 1 {
		t.Fatalf("中心标记数 = %d, want 1", centers)
	}

	// 样本不足：邻域只评估 4 点 ⇒ 不可判定，但热力图仍要给出（让人看见缺哪些点）。
	sparse := plateauPoints()
	for i := range sparse {
		if i >= 4 {
			sparse[i].Evaluated = false
		}
	}
	sparseStats, err := EvaluateNeighborhood(grid, "lookback=10|threshold=0.2", sparse)
	if err != nil {
		t.Fatalf("EvaluateNeighborhood(sparse): %v", err)
	}
	if sparseStats.Usable {
		t.Fatal("邻域 4 点 < MinPlateauSamples，必须标不可判定")
	}
	if !strings.Contains(sparseStats.Note, "不可判定") {
		t.Fatalf("样本不足未写原因：%q", sparseStats.Note)
	}
	if len(sparseStats.Heatmap) != 9 {
		t.Fatalf("样本不足时热力图仍须完整：%d", len(sparseStats.Heatmap))
	}

	if _, err := EvaluateNeighborhood(grid, "lookback=7|threshold=0.2", points); err == nil {
		t.Fatal("网格外的中心点必须拒绝")
	}

	v2WriteOrCompare(t, "E-V24-1", "plateau-map.md", renderPlateauMap(t, grid, stats))
	v2WriteOrCompare(t, "E-V24-1", "metrics.json", v2Metrics(t, map[string]any{
		"eid":                   "E-V24-1",
		"caliber":               stats.Caliber,
		"grid_id":               stats.GridID,
		"center":                stats.CenterKey,
		"points":                stats.Points,
		"evaluated":             stats.Evaluated,
		"usable":                stats.Usable,
		"mean_sharpe":           stats.Mean,
		"stddev_sharpe":         stats.StdDev,
		"worst_quantile_sharpe": stats.WorstQuantile,
		"win_rate":              stats.WinRate,
		"turnover_mean":         stats.TurnoverMean,
		"min_samples":           MinPlateauSamples,
	}))
}

// renderPlateauMap 把热力图渲染成「行 = 第一轴，列 = 第二轴」的矩阵（数字取自真实计算）。
func renderPlateauMap(t *testing.T, grid ParameterGrid, stats NeighborhoodStats) string {
	t.Helper()
	axes := grid.Axes
	var b strings.Builder
	b.WriteString("# E-V24-1 · 参数高原热力图与邻域统计\n\n")
	b.WriteString("- 生成方式：`go test ./internal/analysis -run TestPlateauNeighborhood -count=1 -v` 的真实计算结果\n")
	b.WriteString("  （数字由同一渲染函数从 `EvaluateNeighborhood` 的输出生成，入库版本逐字节比对）。\n")
	b.WriteString("- 网格（预注册，改轴/改值 = 新 `grid_id`）：`" + grid.GridID + "`；轴序 " + axes[0].Name + " × " + axes[1].Name + "。\n")
	b.WriteString("- 失败语义：邻域已评估点数 < " + v2Int(MinPlateauSamples) + " 时 `usable=false`，只给热力图不下结论。\n\n")
	b.WriteString("## 1. 邻域统计（中心 `" + stats.CenterKey + "`）\n\n")
	b.WriteString("| 指标 | 实测 |\n|---|---|\n")
	b.WriteString("| metric_caliber_id | `" + stats.Caliber + "` |\n")
	b.WriteString("| 邻域点数 / 已评估 | " + v2Int(stats.Points) + " / " + v2Int(stats.Evaluated) + " |\n")
	b.WriteString("| 均值 Sharpe | " + v2Bps(stats.Mean) + " |\n")
	b.WriteString("| 标准差 | " + v2Bps(stats.StdDev) + " |\n")
	b.WriteString("| 最差分位（p10） | " + v2Bps(stats.WorstQuantile) + " |\n")
	b.WriteString("| 胜率均值 | " + v2Bps(stats.WinRate) + " |\n")
	b.WriteString("| 换手均值 | " + v2Bps(stats.TurnoverMean) + " |\n\n")
	b.WriteString("## 2. 热力图（Sharpe，`*` = 中心，`-` = 未评估）\n\n")
	b.WriteString("| " + axes[0].Name + " \\ " + axes[1].Name + " |")
	for _, v := range axes[1].Values {
		b.WriteString(" " + formatFloat(v) + " |")
	}
	b.WriteString("\n|---|")
	for range axes[1].Values {
		b.WriteString("---|")
	}
	b.WriteString("\n")
	lookup := make(map[string]HeatmapCell, len(stats.Heatmap))
	for _, cell := range stats.Heatmap {
		lookup[cell.Key] = cell
	}
	for _, rowValue := range axes[0].Values {
		b.WriteString("| " + formatFloat(rowValue) + " |")
		for _, colValue := range axes[1].Values {
			key := axes[0].Name + "=" + gridValue(rowValue) + "|" + axes[1].Name + "=" + gridValue(colValue)
			cell, ok := lookup[key]
			switch {
			case !ok || !cell.Evaluated:
				b.WriteString(" - |")
			case cell.Center:
				b.WriteString(" " + v2Bps(cell.Sharpe) + "* |")
			default:
				b.WriteString(" " + v2Bps(cell.Sharpe) + " |")
			}
		}
		b.WriteString("\n")
	}
	b.WriteString("\n## 3. 结论\n\n")
	if stats.Usable {
		b.WriteString("邻域可下结论：均值 " + v2Bps(stats.Mean) + "、最差分位 " + v2Bps(stats.WorstQuantile) +
			"，形态是成片高原而非单点尖峰（选择规则见 E-V24-2）。\n")
	} else {
		b.WriteString("不可判定：" + stats.Note + "\n")
	}
	return b.String()
}

// gridValue 与 gridKey 的值格式保持一致（最短可逆表示）。
func gridValue(v float64) string { return strconv.FormatFloat(v, 'g', -1, 64) }
