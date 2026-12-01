package analysis

// I-V24.P5（E-V24-4）：IS/OOS 相关性的行为判据与证据产物。
//
// 钉住：相关性低于阈值 ⇒ pass=false 且要求复核；样本不足或方差退化 ⇒ known=false；
// 序列必须与预注册网格对齐（顺序 = 网格展开顺序）。

import (
	"math"
	"strings"
	"testing"
)

func TestPlateauOOS(t *testing.T) {
	grid := plateauGrid(t)
	isSharpes := []float64{0.8, 0.9, 0.7, 1.2, 1.4, 1.1, 0.6, 0.7, 0.5}
	// 与 IS 同向（轻微收缩 + 噪声），应通过。
	oosAligned := []float64{0.62, 0.75, 0.58, 1.05, 1.2, 0.95, 0.5, 0.6, 0.42}
	// 与 IS 反向（模拟「IS 优势在 OOS 反向」），应拒绝并要求复核。
	oosReversed := make([]float64, len(isSharpes))
	for i, v := range isSharpes {
		oosReversed[i] = -v
	}

	aligned, err := CorrelatePlateauOOS(grid, isSharpes, oosAligned, 0)
	if err != nil {
		t.Fatalf("CorrelatePlateauOOS(aligned): %v", err)
	}
	if !aligned.Known || !aligned.Pass {
		t.Fatalf("同向序列应通过：known=%v pass=%v corr=%.4f note=%s",
			aligned.Known, aligned.Pass, aligned.Correlation, aligned.Note)
	}
	if aligned.Threshold != DefaultPlateauOOSThreshold {
		t.Fatalf("threshold = %v, want 默认 %v", aligned.Threshold, DefaultPlateauOOSThreshold)
	}
	if aligned.Correlation < 0.9 {
		t.Fatalf("同向序列相关系数 = %.4f，比预期低太多", aligned.Correlation)
	}

	reversed, err := CorrelatePlateauOOS(grid, isSharpes, oosReversed, 0)
	if err != nil {
		t.Fatalf("CorrelatePlateauOOS(reversed): %v", err)
	}
	if !reversed.Known {
		t.Fatalf("9 点应已知：%s", reversed.Note)
	}
	if reversed.Pass {
		t.Fatalf("反向序列必须不通过：corr=%.4f", reversed.Correlation)
	}
	if math.Abs(reversed.Correlation-(-1)) > 1e-9 {
		t.Fatalf("取负序列相关系数 = %.6f, want -1", reversed.Correlation)
	}
	if !strings.Contains(reversed.Note, "复核") {
		t.Fatalf("不通过时必须要求复核：%q", reversed.Note)
	}

	// 样本不足：1 轴 3 点网格（对齐合法但点数 < MinPlateauSamples）。
	smallGrid, err := NewParameterGrid("grid-small-v1", []GridParam{{Name: "lookback", Values: []float64{5, 10, 20}}})
	if err != nil {
		t.Fatalf("NewParameterGrid(small): %v", err)
	}
	short, err := CorrelatePlateauOOS(smallGrid, []float64{0.8, 1.2, 0.6}, []float64{0.7, 1.1, 0.5}, 0)
	if err != nil {
		t.Fatalf("CorrelatePlateauOOS(short): %v", err)
	}
	if short.Known || short.Pass {
		t.Fatalf("3 点 < %d 必须不可判定：%+v", MinPlateauSamples, short)
	}
	if !strings.Contains(short.Note, "不可判定") {
		t.Fatalf("样本不足必须写明不可判定：%q", short.Note)
	}

	// 方差退化：IS 全等。
	flat := []float64{1, 1, 1, 1, 1, 1, 1, 1, 1}
	degenerate, err := CorrelatePlateauOOS(grid, flat, oosAligned, 0)
	if err != nil {
		t.Fatalf("CorrelatePlateauOOS(degenerate): %v", err)
	}
	if degenerate.Known {
		t.Fatal("IS 方差为 0 时必须不可判定")
	}

	// 对齐校验。
	if _, err := CorrelatePlateauOOS(grid, isSharpes[:8], oosAligned[:8], 0); err == nil {
		t.Fatal("序列长度与网格不一致必须拒绝")
	}
	if _, err := CorrelatePlateauOOS(grid, isSharpes, oosAligned, 1.5); err == nil {
		t.Fatal("阈值越界必须拒绝")
	}

	v2WriteOrCompare(t, "E-V24-4", "plateau-oos.md", renderPlateauOOS(t, grid, isSharpes, aligned, reversed))
	v2WriteOrCompare(t, "E-V24-4", "metrics.json", v2Metrics(t, map[string]any{
		"eid":           "E-V24-4",
		"caliber":       aligned.Caliber,
		"grid_id":       grid.GridID,
		"points":        aligned.Points,
		"aligned_corr":  aligned.Correlation,
		"aligned_pass":  aligned.Pass,
		"reversed_corr": reversed.Correlation,
		"reversed_pass": reversed.Pass,
		"threshold":     aligned.Threshold,
		"min_samples":   MinPlateauSamples,
	}))
}

func renderPlateauOOS(t *testing.T, grid ParameterGrid, isSharpes []float64, aligned, reversed PlateauOOS) string {
	t.Helper()
	cells := grid.Cells()
	var b strings.Builder
	b.WriteString("# E-V24-4 · 参数网格 IS/OOS 相关性联动\n\n")
	b.WriteString("- 生成方式：`go test ./internal/analysis -run TestPlateauOOS -count=1 -v` 的真实计算结果\n")
	b.WriteString("  （数字由同一渲染函数从 `CorrelatePlateauOOS` 的输出生成，入库版本逐字节比对）。\n")
	b.WriteString("- 规则：网格点上 IS 与 OOS 的 Pearson 相关 < 阈值 ⇒ pass=false，必须复核选择规则；\n")
	b.WriteString("  样本不足（< " + v2Int(MinPlateauSamples) + " 点）或任一侧方差为 0 ⇒ known=false。\n\n")
	b.WriteString("## 1. 两种序列的实测结论\n\n")
	b.WriteString("| 序列 | 点数 | 相关系数 | 阈值 | known | pass |\n|---|---|---|---|---|---|\n")
	b.WriteString("| 同向 | " + v2Int(aligned.Points) + " | " + v2Bps(aligned.Correlation) + " | " +
		v2Bps(aligned.Threshold) + " | " + v2Bool(aligned.Known) + " | " + v2Bool(aligned.Pass) + " |\n")
	b.WriteString("| 反向 | " + v2Int(reversed.Points) + " | " + v2Bps(reversed.Correlation) + " | " +
		v2Bps(reversed.Threshold) + " | " + v2Bool(reversed.Known) + " | " + v2Bool(reversed.Pass) + " |\n\n")
	b.WriteString("## 2. 网格点对照（顺序 = 预注册网格展开顺序）\n\n")
	b.WriteString("| # | 点 | IS Sharpe |\n|---|---|---|\n")
	for i, cell := range cells {
		b.WriteString("| " + v2Int(i+1) + " | " + cell.Key + " | " + v2Bps(isSharpes[i]) + " |\n")
	}
	b.WriteString("\n## 3. 结论\n\n")
	if reversed.Pass {
		b.WriteString("反向序列通过 —— 与夹具设计矛盾，需排查。\n")
	} else {
		b.WriteString("反向序列未通过（corr " + v2Bps(reversed.Correlation) + "）：" + reversed.Note + "\n")
	}
	return b.String()
}
