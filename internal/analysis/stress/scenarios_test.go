package stress

// I-V14.P4（E-V14-1）的行为判据：场景版本化、施加效果与拒绝语义。

import (
	"math"
	"strings"
	"testing"
)

func TestScenarios(t *testing.T) {
	// 全世界零收益面板：施加后的差异只可能来自场景本身。
	panel := [][]float64{make([]float64, 60), make([]float64, 60)}
	library, err := NewScenarioLibrary("stress.cn.v1", "2026-12-01", []Scenario{
		{
			ID:      "gap-2020",
			Version: "1",
			Kind:    ScenarioKindGap,
			Params: map[string]float64{
				ScenarioParamStart:  10,
				ScenarioParamWindow: 1,
				ScenarioParamShock:  -0.08,
			},
		},
	})
	if err != nil {
		t.Fatalf("NewScenarioLibrary: %v", err)
	}
	result, err := ApplyScenarios(panel, library)
	if err != nil {
		t.Fatalf("ApplyScenarios: %v", err)
	}
	if result.Caliber != ScenarioCaliberID {
		t.Fatalf("caliber = %q, want %q", result.Caliber, ScenarioCaliberID)
	}
	if len(result.Panel) != 2 || len(result.Panel[0]) != 60 {
		t.Fatalf("面板形状变了：%d×%d", len(result.Panel), len(result.Panel[0]))
	}
	for a := range result.Panel {
		if math.Abs(result.Panel[a][10]+0.08) > 1e-12 {
			t.Fatalf("资产 %d 的跳空未生效：%v", a, result.Panel[a][10])
		}
		if math.Abs(result.Panel[a][9]) > 1e-12 {
			t.Fatalf("资产 %d 的窗口外被改动：%v", a, result.Panel[a][9])
		}
	}
	if panel[0][10] != 0 {
		t.Fatal("入参面板必须不被改写（深拷贝后施加）")
	}
	if len(result.Applied) != 1 || result.Applied[0].Version != "1" || result.Applied[0].Window != 1 {
		t.Fatalf("施加记录不完整：%+v", result.Applied)
	}

	// 波动突变：窗口内 sd 放大到倍数。
	flat := [][]float64{make([]float64, 40)}
	for i := range flat[0] {
		flat[0][i] = 0.01
	}
	volLib, err := NewScenarioLibrary("stress.vol.v1", "1", []Scenario{{
		ID: "vol-x2", Version: "1", Kind: ScenarioKindVolJump,
		Params: map[string]float64{ScenarioParamStart: 5, ScenarioParamWindow: 10, ScenarioParamMultiplier: 2},
	}})
	if err != nil {
		t.Fatalf("NewScenarioLibrary(vol): %v", err)
	}
	volResult, err := ApplyScenarios(flat, volLib)
	if err != nil {
		t.Fatalf("ApplyScenarios(vol): %v", err)
	}
	if math.Abs(volResult.Panel[0][5]-0.02) > 1e-12 || math.Abs(volResult.Panel[0][15]-0.01) > 1e-12 {
		t.Fatalf("波动放大未按窗口生效：%v / %v", volResult.Panel[0][5], volResult.Panel[0][15])
	}

	// 流动性枯竭：窗口内逐期扣成本。
	liqLib, err := NewScenarioLibrary("stress.liq.v1", "1", []Scenario{{
		ID: "liq-30bps", Version: "1", Kind: ScenarioKindLiquidityDrought,
		Params: map[string]float64{ScenarioParamStart: 0, ScenarioParamWindow: 5, ScenarioParamCostBps: 30},
	}})
	if err != nil {
		t.Fatalf("NewScenarioLibrary(liq): %v", err)
	}
	liqResult, err := ApplyScenarios(flat, liqLib)
	if err != nil {
		t.Fatalf("ApplyScenarios(liq): %v", err)
	}
	if math.Abs(liqResult.Panel[0][0]-(0.01-0.003)) > 1e-12 || math.Abs(liqResult.Panel[0][10]-0.01) > 1e-12 {
		t.Fatalf("流动性拖累未按窗口生效：%v / %v", liqResult.Panel[0][0], liqResult.Panel[0][10])
	}

	// 相关性上升：两资产窗口内相关系数抬到目标值。
	lead := make([]float64, 80)
	trail := make([]float64, 80)
	r := newRNG(99)
	for i := range lead {
		lead[i] = r.normal() * 0.01
		trail[i] = r.normal() * 0.012
	}
	corrLib, err := NewScenarioLibrary("stress.corr.v1", "1", []Scenario{{
		ID: "corr-085", Version: "1", Kind: ScenarioKindCorrelationRise,
		Params: map[string]float64{ScenarioParamStart: 10, ScenarioParamWindow: 40, ScenarioParamTargetCorr: 0.85},
	}})
	if err != nil {
		t.Fatalf("NewScenarioLibrary(corr): %v", err)
	}
	before := pearsonOf(lead[10:50], trail[10:50])
	corrResult, err := ApplyScenarios([][]float64{lead, trail}, corrLib)
	if err != nil {
		t.Fatalf("ApplyScenarios(corr): %v", err)
	}
	after := pearsonOf(corrResult.Panel[0][10:50], corrResult.Panel[1][10:50])
	if math.Abs(after-0.85) > 0.02 {
		t.Fatalf("相关性场景未达目标：before=%v after=%v, want 0.85", before, after)
	}
	// 窗口外逐点不变。
	for i := 0; i < 10; i++ {
		if corrResult.Panel[0][i] != lead[i] || corrResult.Panel[1][i] != trail[i] {
			t.Fatalf("窗口外被改动：t=%d", i)
		}
	}
}

// TestScenariosRejectsInvalidLibrary 钉住「场景版本缺失拒绝」等失败语义。
func TestScenariosRejectsInvalidLibrary(t *testing.T) {
	panel := [][]float64{make([]float64, 20)}
	base := Scenario{
		ID: "gap", Version: "1", Kind: ScenarioKindGap,
		Params: map[string]float64{ScenarioParamStart: 0, ScenarioParamWindow: 1, ScenarioParamShock: -0.05},
	}

	cases := []struct {
		name    string
		library ScenarioLibrary
		panel   [][]float64
		wantMsg string
	}{
		{
			name:    "库缺版本",
			library: ScenarioLibrary{ID: "lib", Scenarios: []Scenario{base}},
			panel:   panel,
			wantMsg: "version",
		},
		{
			name:    "场景缺版本",
			library: ScenarioLibrary{ID: "lib", Version: "1", Scenarios: []Scenario{{ID: "gap", Kind: ScenarioKindGap, Params: base.Params}}},
			panel:   panel,
			wantMsg: "version",
		},
		{
			name: "未知场景类型",
			library: ScenarioLibrary{ID: "lib", Version: "1", Scenarios: []Scenario{{
				ID: "x", Version: "1", Kind: "meteor", Params: base.Params,
			}}},
			panel:   panel,
			wantMsg: "kind",
		},
		{
			name: "缺参数",
			library: ScenarioLibrary{ID: "lib", Version: "1", Scenarios: []Scenario{{
				ID: "gap", Version: "1", Kind: ScenarioKindGap,
				Params: map[string]float64{ScenarioParamStart: 0, ScenarioParamWindow: 1},
			}}},
			panel:   panel,
			wantMsg: "missing param",
		},
		{
			name: "多写参数",
			library: ScenarioLibrary{ID: "lib", Version: "1", Scenarios: []Scenario{{
				ID: "gap", Version: "1", Kind: ScenarioKindGap,
				Params: map[string]float64{ScenarioParamStart: 0, ScenarioParamWindow: 1, ScenarioParamShock: -0.05, "leverage": 3},
			}}},
			panel:   panel,
			wantMsg: "unknown param",
		},
		{
			name: "窗口越界",
			library: ScenarioLibrary{ID: "lib", Version: "1", Scenarios: []Scenario{{
				ID: "gap", Version: "1", Kind: ScenarioKindGap,
				Params: map[string]float64{ScenarioParamStart: 15, ScenarioParamWindow: 10, ScenarioParamShock: -0.05},
			}}},
			panel:   panel,
			wantMsg: "exceeds panel length",
		},
		{
			name: "非整数起点",
			library: ScenarioLibrary{ID: "lib", Version: "1", Scenarios: []Scenario{{
				ID: "gap", Version: "1", Kind: ScenarioKindGap,
				Params: map[string]float64{ScenarioParamStart: 1.5, ScenarioParamWindow: 1, ScenarioParamShock: -0.05},
			}}},
			panel:   panel,
			wantMsg: "integer",
		},
		{
			name: "冲击方向错",
			library: ScenarioLibrary{ID: "lib", Version: "1", Scenarios: []Scenario{{
				ID: "gap", Version: "1", Kind: ScenarioKindGap,
				Params: map[string]float64{ScenarioParamStart: 0, ScenarioParamWindow: 1, ScenarioParamShock: 0.05},
			}}},
			panel:   panel,
			wantMsg: "shock",
		},
		{
			name: "相关性场景单资产",
			library: ScenarioLibrary{ID: "lib", Version: "1", Scenarios: []Scenario{{
				ID: "corr", Version: "1", Kind: ScenarioKindCorrelationRise,
				Params: map[string]float64{ScenarioParamStart: 0, ScenarioParamWindow: 5, ScenarioParamTargetCorr: 0.8},
			}}},
			panel:   panel,
			wantMsg: "2 assets",
		},
		{
			name: "波动倍数不超过 1",
			library: ScenarioLibrary{ID: "lib", Version: "1", Scenarios: []Scenario{{
				ID: "vol", Version: "1", Kind: ScenarioKindVolJump,
				Params: map[string]float64{ScenarioParamStart: 0, ScenarioParamWindow: 5, ScenarioParamMultiplier: 1},
			}}},
			panel:   panel,
			wantMsg: "multiplier",
		},
		{
			name: "成本 bps 越界",
			library: ScenarioLibrary{ID: "lib", Version: "1", Scenarios: []Scenario{{
				ID: "liq", Version: "1", Kind: ScenarioKindLiquidityDrought,
				Params: map[string]float64{ScenarioParamStart: 0, ScenarioParamWindow: 5, ScenarioParamCostBps: 20000},
			}}},
			panel:   panel,
			wantMsg: "cost_bps",
		},
		{
			name: "目标相关性越界",
			library: ScenarioLibrary{ID: "lib", Version: "1", Scenarios: []Scenario{{
				ID: "corr", Version: "1", Kind: ScenarioKindCorrelationRise,
				Params: map[string]float64{ScenarioParamStart: 0, ScenarioParamWindow: 5, ScenarioParamTargetCorr: 1},
			}}},
			panel:   panel,
			wantMsg: "target_corr",
		},
		{
			name: "起点为负",
			library: ScenarioLibrary{ID: "lib", Version: "1", Scenarios: []Scenario{{
				ID: "gap", Version: "1", Kind: ScenarioKindGap,
				Params: map[string]float64{ScenarioParamStart: -1, ScenarioParamWindow: 1, ScenarioParamShock: -0.05},
			}}},
			panel:   panel,
			wantMsg: "must not be negative",
		},
		{
			name: "窗口为零",
			library: ScenarioLibrary{ID: "lib", Version: "1", Scenarios: []Scenario{{
				ID: "gap", Version: "1", Kind: ScenarioKindGap,
				Params: map[string]float64{ScenarioParamStart: 0, ScenarioParamWindow: 0, ScenarioParamShock: -0.05},
			}}},
			panel:   panel,
			wantMsg: "at least 1",
		},
		{
			name:    "重复场景 ID",
			library: ScenarioLibrary{ID: "lib", Version: "1", Scenarios: []Scenario{base, base}},
			panel:   panel,
			wantMsg: "duplicate",
		},
		{
			name:    "空面板",
			library: ScenarioLibrary{ID: "lib", Version: "1", Scenarios: []Scenario{base}},
			panel:   nil,
			wantMsg: "面板",
		},
		{
			name:    "面板参差",
			library: ScenarioLibrary{ID: "lib", Version: "1", Scenarios: []Scenario{base}},
			panel:   [][]float64{make([]float64, 20), make([]float64, 19)},
			wantMsg: "periods",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ApplyScenarios(tc.panel, tc.library)
			if err == nil {
				t.Fatal("必须拒绝")
			}
			if !strings.Contains(err.Error(), tc.wantMsg) {
				t.Fatalf("错误信息未点名原因：%v（want 含 %q）", err, tc.wantMsg)
			}
		})
	}

	// 构造函数同口径拒绝。
	if _, err := NewScenarioLibrary("", "1", []Scenario{base}); err == nil {
		t.Fatal("库缺 id 必须拒绝")
	}
	if _, err := NewScenarioLibrary("lib", "", []Scenario{base}); err == nil {
		t.Fatal("库缺版本必须拒绝")
	}
	if _, err := NewScenarioLibrary("lib", "1", nil); err == nil {
		t.Fatal("空场景库必须拒绝")
	}
}

// pearsonOf 是测试内的 Pearson 相关系数（与 analysis 包同式）。
func pearsonOf(x, y []float64) float64 {
	if len(x) != len(y) || len(x) < 2 {
		return math.NaN()
	}
	n := float64(len(x))
	var sumX, sumY, sumXY, sumX2, sumY2 float64
	for i := range x {
		sumX += x[i]
		sumY += y[i]
		sumXY += x[i] * y[i]
		sumX2 += x[i] * x[i]
		sumY2 += y[i] * y[i]
	}
	num := n*sumXY - sumX*sumY
	den := math.Sqrt((n*sumX2 - sumX*sumX) * (n*sumY2 - sumY*sumY))
	if den == 0 {
		return math.NaN()
	}
	return num / den
}
