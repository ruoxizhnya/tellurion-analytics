package analysis

// E-V34-3 的 analytics 侧判据（I-V34.P5 容量-成本曲线）。
//
// 与 core `TestParticipationCap`（E-V34-2）的分工写在 `capacity.go` 头部：
// 那条钉单笔截断，本条钉规模上限。本文件用「同一条 ADT/网格下改 alpha/价差/冲击系数，
// 容量必须随之变化」把「截断当容量」这种恒真实现钉死：截断值是 ADT×cap×price，
// 对 alpha 与价差完全不敏感，一旦有人拿它冒充容量，这里必红。

import (
	"errors"
	"math"
	"strings"
	"testing"
	"time"
)

const capacitySymbol = "600000.SH"

var capacityAsOf = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

// capacityADT 是一份口径齐全的 ADT 读数（1e7 股、10 元 ⇒ 当日可交易 1 亿元）。
func capacityADT(volume float64, known bool, reason string) ADTObservation {
	return ADTObservation{
		Symbol:       capacitySymbol,
		AsOf:         capacityAsOf,
		Volume:       volume,
		Price:        10,
		Window:       20,
		Observations: 20,
		Caliber:      "adt-20d-median-v1",
		Known:        known,
		Reason:       reason,
	}
}

// capacityModel 造一个成本模型：毛收益 30bps、价差 5bps、费用 2bps、k=60bps、β=0.5。
func capacityModel(gross, spread, fee, k float64) CapacityModel {
	return CapacityModel{
		Version:              "cap-sqrt-v1",
		GrossEdgeBps:         gross,
		SpreadBps:            spread,
		FeeBps:               fee,
		ImpactCoefficientBps: k,
		ImpactExponent:       0.5,
	}
}

// capacityGrid 是预声明网格：1e7 / 5e7 / 1e8 / 2e8 / 5e8 元。
func capacityGrid() CapacityGrid {
	return CapacityGrid{AUM: []float64{1e7, 5e7, 1e8, 2e8, 5e8}}
}

// TestCapacityCurve 是容量结论的判据。
func TestCapacityCurve(t *testing.T) {
	t.Parallel()

	adt := capacityADT(1e7, true, "")
	model := capacityModel(30, 5, 2, 60)
	grid := capacityGrid()
	const weight = 0.10

	t.Run("主情形：容量落在净收益由正转负的过零点上", func(t *testing.T) {
		t.Parallel()

		res, err := ComputeCapacity(adt, model, grid, weight)
		if err != nil {
			t.Fatalf("ComputeCapacity: %v", err)
		}
		if !res.Known || !res.Crossing {
			t.Fatalf("应得到过零点结论：Known=%v Crossing=%v reason=%q", res.Known, res.Crossing, res.Reason)
		}
		// 闭式解：net(p) = 30 − 5 − 2 − 60√p = 23 − 60√p，过零点 p* = (23/60)² = 0.146944；
		// 容量金额 = p* × ADT×price = 1.46944e7 元，AUM = 1.46944e8 元（权重 10%）。
		want := math.Pow(23.0/60.0, 2) * 1e8 / weight
		if math.Abs(res.CapacityAUM-want)/want > 1e-6 {
			t.Fatalf("容量 AUM = %.0f，闭式解 %.0f（p*=(23/60)²）", res.CapacityAUM, want)
		}
		if res.CapacityAUM <= 1e8 || res.CapacityAUM >= 2e8 {
			t.Fatalf("容量必须落在网格的过零区间 (1e8, 2e8) 内，得到 %.0f", res.CapacityAUM)
		}
		if math.Abs(res.NetEdgeBpsAtCapacity) > 1e-6 {
			t.Fatalf("容量点净收益 = %.3e bps，应为 0（过零点的定义）", res.NetEdgeBpsAtCapacity)
		}
		if res.Bottleneck != "impact" {
			t.Fatalf("该情形瓶颈应是冲击（23 bps > 价差 5、费用 2），得到 %q", res.Bottleneck)
		}
		// 容量点的参与率不是任何截断阈值：把它当成「参与率上限」就是用错了判据。
		if math.Abs(res.ParticipationAtCapacity-0.10) < 0.01 {
			t.Fatalf("容量点参与率 %.6f 与 10%% 截断阈值太近 —— 该夹具必须能把两者区分开", res.ParticipationAtCapacity)
		}
		if math.Abs(res.CapacityNotional-adt.Volume*adt.Price*0.10) < 1 {
			t.Fatalf("容量金额 %.0f 与 ADT×cap×price 相同 —— 这正是「把截断当容量」的坏形态", res.CapacityNotional)
		}
	})

	t.Run("不是截断：同 ADT 下改 alpha/价差/冲击系数，容量必须变", func(t *testing.T) {
		t.Parallel()

		base, err := ComputeCapacity(adt, model, grid, weight)
		if err != nil {
			t.Fatalf("ComputeCapacity: %v", err)
		}
		// 价差 5→15：净收益 13 − 60√p，过零点 p*=(13/60)² ⇒ AUM = 4.6944e7。
		wider, err := ComputeCapacity(adt, capacityModel(30, 15, 2, 60), grid, weight)
		if err != nil {
			t.Fatalf("ComputeCapacity(价差 15): %v", err)
		}
		if !wider.Known || wider.CapacityAUM >= base.CapacityAUM*0.9 {
			t.Fatalf("价差变宽后容量应显著下降：base=%.0f wider=%.0f", base.CapacityAUM, wider.CapacityAUM)
		}
		wantWider := math.Pow(13.0/60.0, 2) * 1e8 / weight
		if math.Abs(wider.CapacityAUM-wantWider)/wantWider > 1e-6 {
			t.Fatalf("价差 15 的容量 = %.0f，闭式解 %.0f", wider.CapacityAUM, wantWider)
		}
		// 冲击系数 60→120：过零点 p*=(23/120)² ⇒ AUM = 3.6736e7。
		steeper, err := ComputeCapacity(adt, capacityModel(30, 5, 2, 120), grid, weight)
		if err != nil {
			t.Fatalf("ComputeCapacity(k=120): %v", err)
		}
		if !steeper.Known || steeper.CapacityAUM >= base.CapacityAUM {
			t.Fatalf("冲击系数加倍后容量必须下降：base=%.0f steeper=%.0f", base.CapacityAUM, steeper.CapacityAUM)
		}
		wantSteeper := math.Pow(23.0/120.0, 2) * 1e8 / weight
		if math.Abs(steeper.CapacityAUM-wantSteeper)/wantSteeper > 1e-6 {
			t.Fatalf("k=120 的容量 = %.0f，闭式解 %.0f", steeper.CapacityAUM, wantSteeper)
		}
	})

	t.Run("ADT 翻倍 ⇒ 容量金额翻倍（股数基口径一致）", func(t *testing.T) {
		t.Parallel()

		base, err := ComputeCapacity(capacityADT(1e7, true, ""), model, grid, weight)
		if err != nil {
			t.Fatalf("ComputeCapacity: %v", err)
		}
		double, err := ComputeCapacity(capacityADT(2e7, true, ""), model, grid, weight)
		if err != nil {
			t.Fatalf("ComputeCapacity(ADT×2): %v", err)
		}
		// 同一网格、同一成本曲线：ADT 翻倍 ⇒ 同一参与率对应两倍金额，
		// 容量点参与率不变、容量金额精确翻倍。
		ratio := double.CapacityAUM / base.CapacityAUM
		if math.Abs(ratio-2) > 1e-6 {
			t.Fatalf("ADT 翻倍后容量比 = %.8f，应精确为 2（若按成交额基或固定金额实现，会偏离）", ratio)
		}
		if math.Abs(double.ParticipationAtCapacity-base.ParticipationAtCapacity) > 1e-9 {
			t.Fatalf("ADT 翻倍后容量点参与率应不变：%.9f vs %.9f",
				base.ParticipationAtCapacity, double.ParticipationAtCapacity)
		}
	})

	t.Run("网格未见顶 ⇒ 不可判定，不给数字也不退回网格上界", func(t *testing.T) {
		t.Parallel()

		res, err := ComputeCapacity(adt, capacityModel(200, 5, 2, 60), grid, weight)
		if err != nil {
			t.Fatalf("ComputeCapacity: %v", err)
		}
		if res.Known {
			t.Fatalf("所有网格点净收益为正时不得给出容量：AUM=%.0f", res.CapacityAUM)
		}
		if res.CapacityAUM != 0 || res.CapacityNotional != 0 {
			t.Fatalf("不可判定时容量必须归零占位，得到 AUM=%.0f notional=%.0f", res.CapacityAUM, res.CapacityNotional)
		}
		if !strings.Contains(res.Reason, "未见顶") {
			t.Fatalf("不可判定必须点名「未见顶」：%q", res.Reason)
		}
	})

	t.Run("最小规模已为负 ⇒ 容量 0 是成立的结论（Known=true）", func(t *testing.T) {
		t.Parallel()

		res, err := ComputeCapacity(adt, capacityModel(5, 5, 2, 60), grid, weight)
		if err != nil {
			t.Fatalf("ComputeCapacity: %v", err)
		}
		if !res.Known || res.Crossing {
			t.Fatalf("最小点已为负是确定结论：Known=%v Crossing=%v", res.Known, res.Crossing)
		}
		if res.CapacityAUM != 0 || res.CapacityNotional != 0 {
			t.Fatalf("任何规模都不赚钱时容量应为 0，得到 %.0f", res.CapacityAUM)
		}
		if res.Bottleneck == "" {
			t.Fatal("结论必须点名瓶颈（诊断项）")
		}
	})

	t.Run("ADT 不可判定 ⇒ 不可判定（不得当 0 股也算一遍）", func(t *testing.T) {
		t.Parallel()

		res, err := ComputeCapacity(capacityADT(0, false, "有效观测 4 < 10"), model, grid, weight)
		if err != nil {
			t.Fatalf("ADT 不可判定不是装配错误：%v", err)
		}
		if res.Known {
			t.Fatalf("缺 ADT 时不得给出容量：AUM=%.0f", res.CapacityAUM)
		}
		if res.CapacityAUM != 0 || res.CapacityNotional != 0 {
			t.Fatalf("不可判定时容量必须归零占位，得到 %.0f", res.CapacityAUM)
		}
		if !strings.Contains(res.Reason, "ADT 不可判定") {
			t.Fatalf("必须点名 ADT 不可判定：%q", res.Reason)
		}
	})

	t.Run("模型未登记 / 网格非法 / 权重越界 ⇒ 显式失败", func(t *testing.T) {
		t.Parallel()

		badModel := capacityModel(30, 5, 2, 60)
		badModel.Version = ""
		if _, err := ComputeCapacity(adt, badModel, grid, weight); !errors.Is(err, ErrCapacityModelUnregistered) {
			t.Fatalf("缺模型版本必须拒绝：%v", err)
		}
		badModel = capacityModel(30, 5, 2, 60)
		badModel.ImpactCoefficientBps = 0
		if _, err := ComputeCapacity(adt, badModel, grid, weight); !errors.Is(err, ErrCapacityModelUnregistered) {
			t.Fatalf("冲击系数为 0（容量恒为网格上界）必须拒绝：%v", err)
		}

		for name, g := range map[string]CapacityGrid{
			"单点":    {AUM: []float64{1e8}},
			"非递增":   {AUM: []float64{2e8, 1e8}},
			"含非正":   {AUM: []float64{0, 1e8}},
			"含 NaN": {AUM: []float64{1e8, math.NaN()}},
			"重复点":   {AUM: []float64{1e8, 1e8}},
		} {
			g := g
			t.Run("网格/"+name, func(t *testing.T) {
				t.Parallel()

				if _, err := ComputeCapacity(adt, model, g, weight); !errors.Is(err, ErrCapacityGridInvalid) {
					t.Fatalf("非法网格必须拒绝：%v", err)
				}
			})
		}

		for _, w := range []float64{0, -0.1, 1.5, math.NaN()} {
			if _, err := ComputeCapacity(adt, model, grid, w); err == nil {
				t.Fatalf("权重 %v 越界必须拒绝", w)
			}
		}
	})

	t.Run("确定性：同输入两次逐位一致", func(t *testing.T) {
		t.Parallel()

		first, err := ComputeCapacity(adt, model, grid, weight)
		if err != nil {
			t.Fatalf("ComputeCapacity: %v", err)
		}
		second, err := ComputeCapacity(adt, model, grid, weight)
		if err != nil {
			t.Fatalf("ComputeCapacity: %v", err)
		}
		if first.CapacityAUM != second.CapacityAUM || len(first.Points) != len(second.Points) {
			t.Fatal("同一输入两次算容量必须逐位一致")
		}
	})
}

// TestCapacityEvidence 生成 E-V34-3 的证据产物（报告 + metrics）。
//
// 报告同时收录两种**不可判定**出口（网格未见顶 / ADT 不可判定）：只贴一个漂亮的
// 容量数，看不出「这套判据在什么时候拒绝给数」。
func TestCapacityEvidence(t *testing.T) {
	adt := capacityADT(1e7, true, "")
	model := capacityModel(30, 5, 2, 60)
	const weight = 0.10

	main, err := ComputeCapacity(adt, model, capacityGrid(), weight)
	if err != nil {
		t.Fatalf("ComputeCapacity(main): %v", err)
	}
	noPeak, err := ComputeCapacity(adt, capacityModel(200, 5, 2, 60), capacityGrid(), weight)
	if err != nil {
		t.Fatalf("ComputeCapacity(未见顶): %v", err)
	}
	unknownADT, err := ComputeCapacity(capacityADT(0, false, "有效观测 4 < 10"), model, capacityGrid(), weight)
	if err != nil {
		t.Fatalf("ComputeCapacity(ADT 不可判定): %v", err)
	}
	if !main.Known || noPeak.Known || unknownADT.Known {
		t.Fatalf("三种情形的可判定性不对：main=%v noPeak=%v unknown=%v",
			main.Known, noPeak.Known, unknownADT.Known)
	}

	report := RenderCapacityReport([]CapacityScenario{
		{Name: "主情形：sqrt 冲击下的容量", Note: "毛收益 30 bps、价差 5 bps、费用 2 bps、k=60 bps、β=0.5；ADT 1e7 股 × 10 元。", Result: main},
		{Name: "不可判定样例 A：网格未见顶", Note: "毛收益 200 bps，网格到 5e8 元仍全为正 —— 必须判不可判定，不得把网格上界当容量。", Result: noPeak},
		{Name: "不可判定样例 B：ADT 不可判定", Note: "core 取数口给出 Known=false（有效观测不足）—— 不得用 0 股兜底，也不得退回网格上界。", Result: unknownADT},
	}, adt)

	for _, want := range []string{"E-V34-3", "实测", "生成方式", "过零点", "不可判定", "截断"} {
		if !strings.Contains(report, want) {
			t.Fatalf("报告缺 %q：\n%s", want, report)
		}
	}

	v2WriteOrCompare(t, "E-V34-3", "capacity.md", report)
	v2WriteOrCompare(t, "E-V34-3", "metrics.json", v2Metrics(t, map[string]any{
		"eid":                       "E-V34-3",
		"caliber":                   CapacityCaliberID,
		"model_version":             main.ModelVersion,
		"adt_caliber":               adt.Caliber,
		"adt_symbol":                adt.Symbol,
		"adt_volume":                adt.Volume,
		"adt_price":                 adt.Price,
		"adt_window":                adt.Window,
		"adt_observations":          adt.Observations,
		"grid_points":               len(main.Points),
		"weight":                    weight,
		"gross_edge_bps":            model.GrossEdgeBps,
		"spread_bps":                model.SpreadBps,
		"fee_bps":                   model.FeeBps,
		"impact_coefficient_bps":    model.ImpactCoefficientBps,
		"impact_exponent":           model.ImpactExponent,
		"capacity_aum":              main.CapacityAUM,
		"capacity_notional":         main.CapacityNotional,
		"participation_at_capacity": main.ParticipationAtCapacity,
		"net_edge_bps_at_capacity":  main.NetEdgeBpsAtCapacity,
		"bottleneck":                main.Bottleneck,
		"no_peak_points":            len(noPeak.Points),
	}))
}
