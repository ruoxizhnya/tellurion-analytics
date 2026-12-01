package analysis

// I-V24.P3（E-V24-2）：选择规则的行为判据与证据产物。
//
// 钉住「孤立尖峰」的可执行定义：该点是全域峰值、但邻域（不含自身）均值低于全域
// 中位数 ⇒ 拒绝；邻域不可判定 ⇒ undetermined（不静默接受）。

import (
	"strings"
	"testing"
)

// spikePoints 是把中心点抬到 2.5、其余点压到 0.2~0.4 的孤立尖峰形态。
func spikePoints() []PlateauPoint {
	base := map[string]float64{
		"lookback=5|threshold=0.1":  0.30,
		"lookback=5|threshold=0.2":  0.40,
		"lookback=5|threshold=0.3":  0.35,
		"lookback=10|threshold=0.1": 0.38,
		"lookback=10|threshold=0.2": 2.50,
		"lookback=10|threshold=0.3": 0.36,
		"lookback=20|threshold=0.1": 0.25,
		"lookback=20|threshold=0.2": 0.28,
		"lookback=20|threshold=0.3": 0.22,
	}
	out := make([]PlateauPoint, 0, len(base))
	for key, sharpe := range base {
		out = append(out, PlateauPoint{Key: key, Sharpe: sharpe, WinRate: 0.5, Turnover: 0.3, Evaluated: true})
	}
	return out
}

func TestPlateauSelect(t *testing.T) {
	grid := plateauGrid(t)

	plateau, err := SelectPlateauPoint(grid, "lookback=10|threshold=0.2", plateauPoints())
	if err != nil {
		t.Fatalf("SelectPlateauPoint(plateau): %v", err)
	}
	if !plateau.Accepted || plateau.Verdict != "accepted_plateau" {
		t.Fatalf("成片高原应接受，got %+v", plateau)
	}
	if plateau.NeighborMean <= plateau.OverallMedian {
		t.Fatalf("夹具应让邻域均值 (%.4f) 高于全域中位数 (%.4f)，否则判据没被真正检验",
			plateau.NeighborMean, plateau.OverallMedian)
	}

	spike, err := SelectPlateauPoint(grid, "lookback=10|threshold=0.2", spikePoints())
	if err != nil {
		t.Fatalf("SelectPlateauPoint(spike): %v", err)
	}
	if spike.Accepted || spike.Verdict != "rejected_isolated_spike" {
		t.Fatalf("孤立尖峰必须拒绝，got %+v", spike)
	}
	if !strings.Contains(spike.Reason, "孤立尖峰") {
		t.Fatalf("拒绝原因未点名孤立尖峰：%q", spike.Reason)
	}

	// 邻域样本不足：undetermined，不得给 accepted。
	sparse := plateauPoints()
	for i := range sparse {
		if i >= 4 {
			sparse[i].Evaluated = false
		}
	}
	undetermined, err := SelectPlateauPoint(grid, "lookback=10|threshold=0.2", sparse)
	if err != nil {
		t.Fatalf("SelectPlateauPoint(sparse): %v", err)
	}
	if undetermined.Accepted || undetermined.Verdict != "undetermined" {
		t.Fatalf("样本不足必须 undetermined，got %+v", undetermined)
	}

	// 中心不是峰值且邻域为负：拒绝（周围参数不可用）。
	// 中心取边中点 lookback=5|threshold=0.2（邻域 6 点），邻域全为负；峰值放在邻域外。
	negative := plateauPoints()
	for i := range negative {
		negative[i].Sharpe = -0.4
		if negative[i].Key == "lookback=5|threshold=0.2" {
			negative[i].Sharpe = 0.5
		}
		if negative[i].Key == "lookback=20|threshold=0.3" {
			negative[i].Sharpe = 1.5
		}
	}
	unstable, err := SelectPlateauPoint(grid, "lookback=5|threshold=0.2", negative)
	if err != nil {
		t.Fatalf("SelectPlateauPoint(negative): %v", err)
	}
	if unstable.Accepted || unstable.Verdict != "rejected_unstable_neighborhood" {
		t.Fatalf("邻域为负必须拒绝，got %+v", unstable)
	}

	// 单点网格没有邻域：不得出结论。
	single, err := NewParameterGrid("grid-single-v1", []GridParam{{Name: "lookback", Values: []float64{10}}})
	if err != nil {
		t.Fatalf("NewParameterGrid(single): %v", err)
	}
	if _, err := SelectPlateauPoint(single, "lookback=10", []PlateauPoint{{Key: "lookback=10", Sharpe: 1, Evaluated: true}}); err == nil {
		t.Fatal("没有邻域时选择规则必须拒绝")
	}
	if _, err := SelectPlateauPoint(grid, "lookback=10|threshold=0.2", nil); err == nil {
		t.Fatal("没有任何已评估点时选择规则必须拒绝")
	}

	v2WriteOrCompare(t, "E-V24-2", "plateau.md", renderPlateauSelection(t, plateau, spike, undetermined))
	v2WriteOrCompare(t, "E-V24-2", "metrics.json", v2Metrics(t, map[string]any{
		"eid":                    "E-V24-2",
		"caliber":                PlateauCaliberID,
		"grid_id":                grid.GridID,
		"plateau_accepted":       plateau.Accepted,
		"plateau_center_sharpe":  plateau.CenterSharpe,
		"plateau_neighbor_mean":  plateau.NeighborMean,
		"plateau_overall_median": plateau.OverallMedian,
		"spike_accepted":         spike.Accepted,
		"spike_center_sharpe":    spike.CenterSharpe,
		"spike_neighbor_mean":    spike.NeighborMean,
		"spike_overall_median":   spike.OverallMedian,
		"undetermined_verdict":   undetermined.Verdict,
		"min_samples":            MinPlateauSamples,
	}))
}

func renderPlateauSelection(t *testing.T, plateau, spike, undetermined PlateauSelection) string {
	t.Helper()
	var b strings.Builder
	b.WriteString("# E-V24-2 · 参数高原选择规则（拒绝孤立尖峰）\n\n")
	b.WriteString("- 生成方式：`go test ./internal/analysis -run TestPlateauSelect -count=1 -v` 的真实计算结果\n")
	b.WriteString("  （数字由同一渲染函数从 `SelectPlateauPoint` 的输出生成，入库版本逐字节比对）。\n")
	b.WriteString("- 规则：该点为全域峰值、且邻域（不含自身）均值 < 全域中位数 ⇒ `rejected_isolated_spike`；\n")
	b.WriteString("  邻域已评估 < " + v2Int(MinPlateauSamples) + " 点 ⇒ `undetermined`（不给 accepted）。\n\n")
	b.WriteString("## 1. 三种形态的实测对照\n\n")
	b.WriteString("| 形态 | 中心 Sharpe | 邻域均值 | 全域中位数 | verdict | accepted |\n|---|---|---|---|---|---|\n")
	for _, row := range []struct {
		name string
		sel  PlateauSelection
	}{{"成片高原", plateau}, {"孤立尖峰", spike}, {"样本不足", undetermined}} {
		b.WriteString("| " + row.name + " | " + v2Bps(row.sel.CenterSharpe) + " | " + v2Bps(row.sel.NeighborMean) +
			" | " + v2Bps(row.sel.OverallMedian) + " | `" + row.sel.Verdict + "` | " + v2Bool(row.sel.Accepted) + " |\n")
	}
	b.WriteString("\n## 拒绝理由（原文）\n\n")
	if spike.Reason == "" {
		b.WriteString("- 孤立尖峰：无\n")
	} else {
		b.WriteString("- 孤立尖峰：" + spike.Reason + "\n")
	}
	if undetermined.Reason == "" {
		b.WriteString("- 样本不足：无\n")
	} else {
		b.WriteString("- 样本不足：" + undetermined.Reason + "\n")
	}
	return b.String()
}
