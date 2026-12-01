package stress

// 包内原语的边界判据：GARCH 似然的无效域、编码约束与单纯形收敛判定。
//
// 这些函数不对外暴露，但它们的失效方式直接决定「不收敛即不可评估」这条语义
// 是否成立：似然在无效域必须返回有限哨兵值（NaN 会污染单纯形比较），
// 编码必须恒落在 feasible 集合内。

import (
	"math"
	"testing"
)

func TestGARCHNumerics(t *testing.T) {
	// 零离散度样本：σ²=0 会让 log(0) 变 -Inf，必须以哨兵值拒掉。
	if got := garchNegLogLikelihood(garchParams{omega: 1e-6, alpha: 0.05, beta: 0.9}, []float64{0, 0, 0}); got != nmInvalid {
		t.Fatalf("零离散度似然 = %v, want 哨兵 %v", got, nmInvalid)
	}

	// ω 溢出：方差非有限时同样以哨兵值拒掉，不能把 +Inf 喂给单纯形。
	overflow := garchParams{omega: math.MaxFloat64, alpha: 0.05, beta: 0.9}
	if got := garchNegLogLikelihood(overflow, []float64{0.01, -0.02, 0.03, -0.01}); got != nmInvalid {
		t.Fatalf("溢出似然 = %v, want 哨兵 %v", got, nmInvalid)
	}

	// 正常参数下似然必须是有限数（密度可 >1，所以负对数似然允许为负）。
	finiteCase := garchNegLogLikelihood(garchParams{omega: 1e-6, alpha: 0.08, beta: 0.9},
		[]float64{0.01, -0.02, 0.03, -0.01, 0.005})
	if !finite(finiteCase) {
		t.Fatalf("正常参数下负对数似然应有限：%v", finiteCase)
	}

	// 编码：任意无约束向量都映射到 ω≥0、α,γ,β≥0、持续性<1 的可行域。
	// ω 在极端负坐标下会下溢到 0——那正是 FitGARCH 里 ω>0 闸门存在的理由。
	cases := map[string][][]float64{
		ModelGARCH11: {{0, 0, 0}, {-40, 3, 3}, {40, 8, 8}, {-1e3, -1e3, 1e3}},
		ModelGJR:     {{0, 0, 0, 0}, {-40, 3, 3, 3}, {40, 8, 8, 8}, {-1e3, -1e3, 1e3, 1e3}},
	}
	for _, model := range []string{ModelGARCH11, ModelGJR} {
		for _, x := range cases[model] {
			params := decodeGARCH(model, x)
			if params.omega < 0 || !finite(params.omega) {
				t.Fatalf("%s ω = %v（必须有限且非负）", model, params.omega)
			}
			if params.alpha < 0 || params.gamma < 0 || params.beta < 0 {
				t.Fatalf("%s 出现负系数：%+v", model, params)
			}
			if params.persistence() >= 1 {
				t.Fatalf("%s 持续性 = %v（必须 <1，否则无条件方差发散）", model, params.persistence())
			}
			if model == ModelGARCH11 && params.gamma != 0 {
				t.Fatalf("GARCH(1,1) 不该带 γ：%+v", params)
			}
		}
	}

	// 收敛判定：直径超阈值不算收敛；直径与目标值都到位才算。
	cluster := []simplexPoint{
		{x: []float64{0, 0}, f: 1},
		{x: []float64{1e-3, 0}, f: 1},
		{x: []float64{0, 1e-3}, f: 1},
	}
	if simplexConverged(cluster, 1e-6, 1e-9) {
		t.Fatal("直径 1e-3 超过阈值 1e-6，不该判收敛")
	}
	tight := []simplexPoint{
		{x: []float64{0, 0}, f: 1},
		{x: []float64{1e-9, 0}, f: 1 + 1e-12},
		{x: []float64{0, 1e-9}, f: 1},
	}
	if !simplexConverged(tight, 1e-6, 1e-9) {
		t.Fatal("直径与目标值都在阈值内，应判收敛")
	}
	if simplexConverged([]simplexPoint{
		{x: []float64{0}, f: 1},
		{x: []float64{0}, f: 1 + 1e-3},
	}, 1e-6, 1e-9) {
		t.Fatal("目标值差 1e-3 超过相对阈值，不该判收敛")
	}
}
