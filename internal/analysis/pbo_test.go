package analysis

// I-V24.P4（E-V24-3）：PBO / CSCV 的行为判据与证据产物。
//
// 钉住：组合数正确、真有优势的配置 PBO 低且晋级、完全抗相关的配置 PBO=1 且被门禁
// 拒绝、结果可复现、输入校验不留后门。

import (
	"math"
	"strings"
	"testing"
)

// lcg 是测试用的确定性伪随机源（Box-Muller 正态），不引入外部依赖。
type lcg struct{ state uint64 }

func (r *lcg) next() float64 {
	r.state = r.state*6364136223846793005 + 1442695040888963407
	return float64(r.state>>11) / float64(uint64(1)<<53)
}

func (r *lcg) normal() float64 {
	u1 := r.next()
	if u1 < 1e-12 {
		u1 = 1e-12
	}
	return math.Sqrt(-2*math.Log(u1)) * math.Cos(2*math.Pi*r.next())
}

// pboEdgeMatrix 是 8 个配置 × 240 期：只有一个配置有真优势（+0.06/期）。
func pboEdgeMatrix() PBOMatrix {
	rng := &lcg{state: 20260302}
	configs := []string{"edge", "c1", "c2", "c3", "c4", "c5", "c6", "c7"}
	returns := make([][]float64, len(configs))
	for c := range configs {
		row := make([]float64, 240)
		for i := range row {
			row[i] = rng.normal() * 0.4
			if c == 0 {
				row[i] += 0.06
			}
		}
		returns[c] = row
	}
	return PBOMatrix{Configs: configs, Returns: returns}
}

// pboAntiMatrix 是两个完全抗相关的配置：A 在前半段为 +1、后半段为 −1，B = −A。
// 任一对半切分里 IS 最优的那个在 OOS 必然垫底 ⇒ PBO 恒为 1。
func pboAntiMatrix() PBOMatrix {
	a := make([]float64, 40)
	b := make([]float64, 40)
	for i := range a {
		if i < 20 {
			a[i] = 1
		} else {
			a[i] = -1
		}
		b[i] = -a[i]
	}
	return PBOMatrix{Configs: []string{"A", "B"}, Returns: [][]float64{a, b}}
}

func TestPBO(t *testing.T) {
	edge, err := ComputePBO(pboEdgeMatrix(), DefaultPBOSplits, 0)
	if err != nil {
		t.Fatalf("ComputePBO(edge): %v", err)
	}
	if edge.Caliber != PBOCaliberID {
		t.Fatalf("caliber = %q", edge.Caliber)
	}
	if edge.Combinations != 252 {
		t.Fatalf("combinations = %d, want C(10,5)=252", edge.Combinations)
	}
	if !edge.Pass {
		t.Fatalf("有真优势的配置应晋级，PBO=%.4f：%s", edge.PBOScore, edge.Note)
	}
	if edge.PBOScore > 0.5 {
		t.Fatalf("PBO = %.4f，期望低（有真优势）", edge.PBOScore)
	}
	if edge.BestConfig != "edge" {
		t.Fatalf("best config = %q, want edge", edge.BestConfig)
	}

	anti, err := ComputePBO(pboAntiMatrix(), 4, 0)
	if err != nil {
		t.Fatalf("ComputePBO(anti): %v", err)
	}
	if math.Abs(anti.PBOScore-1.0) > 1e-12 {
		t.Fatalf("抗相关配置的 PBO = %.6f, want 1.0", anti.PBOScore)
	}
	if anti.Pass {
		t.Fatal("PBO=1 必须不晋级")
	}
	if !strings.Contains(anti.Note, "不晋级") {
		t.Fatalf("不晋级未写原因：%q", anti.Note)
	}
	if err := PBOGate(anti); err == nil {
		t.Fatal("PBOGate 必须拒绝超阈值结果")
	}
	if err := PBOGate(edge); err != nil {
		t.Fatalf("PBOGate(edge) = %v, want nil", err)
	}

	// 可复现：同一输入两次同分。
	again, err := ComputePBO(pboEdgeMatrix(), DefaultPBOSplits, 0)
	if err != nil {
		t.Fatalf("ComputePBO(again): %v", err)
	}
	if again.PBOScore != edge.PBOScore {
		t.Fatalf("PBO 不可复现：%.10f vs %.10f", edge.PBOScore, again.PBOScore)
	}

	// 输入校验。
	if _, err := ComputePBO(PBOMatrix{Configs: []string{"only"}, Returns: [][]float64{{1, 2, 3}}}, 0, 0); err == nil {
		t.Fatal("单配置必须拒绝")
	}
	if _, err := ComputePBO(pboEdgeMatrix(), 5, 0); err == nil {
		t.Fatal("奇数 splits 必须拒绝")
	}
	if _, err := ComputePBO(pboEdgeMatrix(), 7, 0); err == nil {
		t.Fatal("periods 不能被 splits 整除时必须拒绝")
	}
	if _, err := ComputePBO(pboEdgeMatrix(), 10, 1); err == nil {
		t.Fatal("threshold=1 必须拒绝")
	}
	bad := pboEdgeMatrix()
	bad.Returns[1] = bad.Returns[1][:100]
	if _, err := ComputePBO(bad, 10, 0); err == nil {
		t.Fatal("行长度不一致必须拒绝")
	}
	dup := pboEdgeMatrix()
	dup.Configs[1] = dup.Configs[0]
	if _, err := ComputePBO(dup, 10, 0); err == nil {
		t.Fatal("重复配置名必须拒绝")
	}

	v2WriteOrCompare(t, "E-V24-3", "pbo.md", renderPBO(t, edge, anti))
	v2WriteOrCompare(t, "E-V24-3", "metrics.json", v2Metrics(t, map[string]any{
		"eid":               "E-V24-3",
		"caliber":           edge.Caliber,
		"edge_configs":      edge.Configs,
		"edge_periods":      edge.Periods,
		"edge_splits":       edge.Splits,
		"edge_combinations": edge.Combinations,
		"edge_pbo":          edge.PBOScore,
		"edge_pass":         edge.Pass,
		"anti_pbo":          anti.PBOScore,
		"anti_pass":         anti.Pass,
		"threshold":         edge.Threshold,
	}))
}

func renderPBO(t *testing.T, edge, anti PBOResult) string {
	t.Helper()
	var b strings.Builder
	b.WriteString("# E-V24-3 · PBO / CSCV 过拟合概率\n\n")
	b.WriteString("- 生成方式：`go test ./internal/analysis -run TestPBO -count=1 -v` 的真实计算结果\n")
	b.WriteString("  （数字由同一渲染函数从 `ComputePBO` 的输出生成，入库版本逐字节比对）。\n")
	b.WriteString("- 口径：S 块对半枚举，PBO = IS 最优配置在 OOS 落到后半区的比例；超阈值由 `PBOGate` 拒绝晋级。\n\n")
	b.WriteString("## 1. 两种夹具的实测结论\n\n")
	b.WriteString("| 夹具 | 配置数 | 期数 | 块数 | 组合数 | PBO | 阈值 | 晋级 |\n|---|---|---|---|---|---|---|---|\n")
	for _, row := range []struct {
		name string
		res  PBOResult
	}{{"真有优势", edge}, {"完全抗相关", anti}} {
		b.WriteString("| " + row.name + " | " + v2Int(row.res.Configs) + " | " + v2Int(row.res.Periods) +
			" | " + v2Int(row.res.Splits) + " | " + v2Int(row.res.Combinations) + " | " +
			v2Bps(row.res.PBOScore) + " | " + v2Bps(row.res.Threshold) + " | " + v2Bool(row.res.Pass) + " |\n")
	}
	b.WriteString("\n## 结论\n\n")
	b.WriteString("- 真有优势夹具：PBO " + v2Bps(edge.PBOScore) + "，晋级；\n")
	b.WriteString("- 完全抗相关夹具：PBO " + v2Bps(anti.PBOScore) + "，`" + anti.Note + "`。\n")
	b.WriteString("- 本仓只出 PBO 与晋级门；网格回测的执行预算与缓存归 `tellurion-orchestration`（`I-V24.P6`，未覆盖）。\n")
	return b.String()
}
