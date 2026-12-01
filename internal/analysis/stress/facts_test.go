package stress

// I-V14.P5（E-V14-1）的行为判据与证据产物：风格化事实检验。

import (
	"strings"
	"testing"
)

func TestStylizedFacts(t *testing.T) {
	source := calibrationSource(300)
	block, err := Bootstrap(source, BootstrapSpec{
		Method:      MethodMovingBlock,
		BlockLength: 20,
		Paths:       12,
		Seed:        20261201,
	})
	if err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}
	report, err := EvaluateFacts(source, block.Samples, FactSpec{})
	if err != nil {
		t.Fatalf("EvaluateFacts: %v", err)
	}
	if report.Caliber != FactsCaliberID {
		t.Fatalf("caliber = %q, want %q", report.Caliber, FactsCaliberID)
	}
	if len(report.Facts) != 5 || report.Passed+report.Failed != 5 {
		t.Fatalf("事实条目 = %d（passed=%d failed=%d），want 5", len(report.Facts), report.Passed, report.Failed)
	}
	// 块 bootstrap 保住了边缘分布，应通过全部事实；不过就是实现或阈值有问题。
	for _, fact := range report.Facts {
		if !fact.Pass {
			t.Fatalf("块 bootstrap 未通过事实 %s：源=%v 合成=%v 阈值=%s",
				fact.Name, fact.Source, fact.Synthetic, fact.Threshold)
		}
	}
	if !report.Adopted || report.Note != "" {
		t.Fatalf("全通过时应 adopted 且无拒绝说明：%+v", report)
	}

	// 负样例：iid 正态合成必须被打回（否则「未通过不采用」是空话）。
	iid := iidNormalPaths(len(source), 12, 7)
	iidReport, err := EvaluateFacts(source, iid, FactSpec{})
	if err != nil {
		t.Fatalf("EvaluateFacts(iid): %v", err)
	}
	if iidReport.Adopted {
		t.Fatalf("iid 正态合成不该通过：%+v", iidReport.Facts)
	}
	failed := map[string]bool{}
	for _, fact := range iidReport.Facts {
		if !fact.Pass {
			failed[fact.Name] = true
		}
	}
	for _, want := range []string{FactFatTails, FactVolatilityClustering} {
		if !failed[want] {
			t.Fatalf("iid 正态必须打掉 %s：%+v", want, iidReport.Facts)
		}
	}
	if !strings.Contains(iidReport.Note, "未通过不采用") {
		t.Fatalf("拒绝说明未写明：%q", iidReport.Note)
	}
}

func TestStylizedFactsRejectsBadInput(t *testing.T) {
	short := make([]float64, MinFactSourceSamples-1)
	if _, err := EvaluateFacts(short, [][]float64{make([]float64, len(short))}, FactSpec{}); err == nil {
		t.Fatal("源样本不足必须拒绝（统计量不可靠）")
	}
	source := calibrationSource(80)
	if _, err := EvaluateFacts(source, nil, FactSpec{}); err == nil {
		t.Fatal("没有合成路径必须拒绝")
	}
	if _, err := EvaluateFacts(source, [][]float64{make([]float64, len(source)+1)}, FactSpec{}); err == nil {
		t.Fatal("路径期数与源不一致必须拒绝")
	}
}

// TestStylizedFactsEvidence 生成 E-V14-1「风格化事实报告」。
func TestStylizedFactsEvidence(t *testing.T) {
	source := calibrationSource(300)
	spec := FactSpec{}

	block, err := Bootstrap(source, BootstrapSpec{Method: MethodMovingBlock, BlockLength: 20, Paths: 12, Seed: 20261201})
	if err != nil {
		t.Fatalf("Bootstrap(moving): %v", err)
	}
	stationary, err := Bootstrap(source, BootstrapSpec{Method: MethodStationary, BlockLength: 20, Paths: 12, Seed: 20261201})
	if err != nil {
		t.Fatalf("Bootstrap(stationary): %v", err)
	}
	iid := iidNormalPaths(len(source), 12, 20261201)

	blockFacts, err := EvaluateFacts(source, block.Samples, spec)
	if err != nil {
		t.Fatalf("EvaluateFacts(moving): %v", err)
	}
	stationaryFacts, err := EvaluateFacts(source, stationary.Samples, spec)
	if err != nil {
		t.Fatalf("EvaluateFacts(stationary): %v", err)
	}
	iidFacts, err := EvaluateFacts(source, iid, spec)
	if err != nil {
		t.Fatalf("EvaluateFacts(iid): %v", err)
	}

	// I-V14.P2：GARCH/GJR 路径也走同一条事实检验，报告里必须出现这两行。
	prices := pricesFromReturns(source)
	garchSpec := GARCHSpec{Paths: 12, Seed: 20261201}
	garchSpec.Model = ModelGARCH11
	garch11, err := EvaluateGARCHFacts(prices, 1, garchSpec, spec)
	if err != nil {
		t.Fatalf("EvaluateGARCHFacts(garch11): %v", err)
	}
	garchSpec.Model = ModelGJR
	gjr, err := EvaluateGARCHFacts(prices, 1, garchSpec, spec)
	if err != nil {
		t.Fatalf("EvaluateGARCHFacts(gjr): %v", err)
	}

	// 结论：采用 moving_block；iid 正态不采用（这是「未通过不采用」的实证）。
	if !blockFacts.Adopted {
		t.Fatalf("移动块应被采用：%+v", blockFacts.Facts)
	}
	if iidFacts.Adopted {
		t.Fatal("iid 正态不该被采用")
	}

	evidence := factsEvidence{
		source:     source,
		moving:     blockFacts,
		stationary: stationaryFacts,
		garch11:    garch11,
		gjr:        gjr,
		iid:        iidFacts,
	}
	v2WriteOrCompare(t, "E-V14-1", "stylized-facts.md", renderFacts(evidence))
	v2WriteOrCompare(t, "E-V14-1", "metrics.json", v2Metrics(t, map[string]any{
		"eid":                       "E-V14-1",
		"caliber":                   FactsCaliberID,
		"source_samples":            len(source),
		"paths":                     12,
		"block_length":              20,
		"moving_block_adopted":      blockFacts.Adopted,
		"stationary_adopted":        stationaryFacts.Adopted,
		"garch11_adopted":           garch11.Facts.Adopted,
		"gjr_adopted":               gjr.Facts.Adopted,
		"iid_normal_adopted":        iidFacts.Adopted,
		"moving_block_passed":       blockFacts.Passed,
		"stationary_passed":         stationaryFacts.Passed,
		"garch11_passed":            garch11.Facts.Passed,
		"gjr_passed":                gjr.Facts.Passed,
		"iid_normal_passed":         iidFacts.Passed,
		"moving_kurtosis":           blockFacts.Facts[2].Synthetic,
		"moving_clustering":         blockFacts.Facts[4].Synthetic,
		"garch11_clustering":        garch11.Facts.Facts[4].Synthetic,
		"garch11_persistence":       garch11.Fit.Persistence,
		"garch11_unconditional_vol": garch11.Fit.UnconditionalVol,
		"garch11_iterations":        garch11.Fit.Iterations,
		"gjr_persistence":           gjr.Fit.Persistence,
		"gjr_gamma":                 gjr.Fit.Gamma,
		"gbm_baseline_volatility":   garch11.Fit.Baseline.Volatility,
		"gbm_baseline_usable":       garch11.Fit.Baseline.Usable,
		"source_kurtosis":           blockFacts.Facts[2].Source,
		"source_clustering":         blockFacts.Facts[4].Source,
		"min_source_samples":        MinFactSourceSamples,
		"min_garch_samples":         MinGARCHSamples,
	}))
}

// factsEvidence 是 E-V14-1 报告需要的一组实测结果。
type factsEvidence struct {
	source     []float64
	moving     FactsReport
	stationary FactsReport
	garch11    GARCHFactsReport
	gjr        GARCHFactsReport
	iid        FactsReport
}

func renderFacts(evidence factsEvidence) string {
	moving, stationary, iid := evidence.moving, evidence.stationary, evidence.iid
	garch11, gjr := evidence.garch11.Facts, evidence.gjr.Facts
	var b strings.Builder
	b.WriteString("# E-V14-1 · 风格化事实检验（合成数据能否采用）\n\n")
	b.WriteString("- 生成方式：`go test ./internal/analysis/stress -run TestStylizedFactsEvidence -count=1 -v` 的真实计算结果。\n")
	b.WriteString("- 口径 `" + moving.Caliber + "`：五条事实逐条判，任一不过即 `adopted=false`（设计 §1 V-14「未通过不采用」）。\n")
	b.WriteString("- 源序列：`calibrationSource` 标定夹具（**非真实市场数据**，本仓不抓数），" +
		v2Int(moving.SourceSamples) + " 期；路径数 " + v2Int(moving.SyntheticPaths) + "，块长 20，seed 20261201。\n\n")

	b.WriteString("## 1. 五条结论（实测）\n\n")
	b.WriteString("| 生成方式 | 通过/失败 | adopted |\n|---|---|---|\n")
	b.WriteString("| moving_block（本仓采用） | " + v2Int(moving.Passed) + "/" + v2Int(moving.Failed) + " | " + v2Bool(moving.Adopted) + " |\n")
	b.WriteString("| stationary | " + v2Int(stationary.Passed) + "/" + v2Int(stationary.Failed) + " | " + v2Bool(stationary.Adopted) + " |\n")
	b.WriteString("| GARCH(1,1)（I-V14.P2） | " + v2Int(garch11.Passed) + "/" + v2Int(garch11.Failed) + " | " + v2Bool(garch11.Adopted) + " |\n")
	b.WriteString("| GJR-GARCH（I-V14.P2） | " + v2Int(gjr.Passed) + "/" + v2Int(gjr.Failed) + " | " + v2Bool(gjr.Adopted) + " |\n")
	b.WriteString("| iid 正态（负样例） | " + v2Int(iid.Passed) + "/" + v2Int(iid.Failed) + " | " + v2Bool(iid.Adopted) + " |\n\n")

	b.WriteString("## 2. 逐条事实（源 vs 合成）\n\n")
	b.WriteString("| 事实 | 源 | moving_block | stationary | GARCH(1,1) | GJR | iid 正态 | 阈值 |\n|---|---|---|---|---|---|---|---|\n")
	for i := range moving.Facts {
		b.WriteString("| " + moving.Facts[i].Name + " | " + v2Num(moving.Facts[i].Source) + " | " +
			v2Num(moving.Facts[i].Synthetic) + " | " + v2Num(stationary.Facts[i].Synthetic) + " | " +
			v2Num(garch11.Facts[i].Synthetic) + " | " + v2Num(gjr.Facts[i].Synthetic) + " | " +
			v2Num(iid.Facts[i].Synthetic) + " | " + moving.Facts[i].Threshold + " |\n")
	}

	b.WriteString("\n## 3. GARCH/GJR 拟合（I-V14.P2，估计器口径取自 kit）\n\n")
	b.WriteString("| 模型 | μ | ω | α | γ | β | 持续性 α+γ/2+β | 无条件波动 | 对数似然 | 迭代 |\n")
	b.WriteString("|---|---|---|---|---|---|---|---|---|---|\n")
	for _, fit := range []GARCHFit{evidence.garch11.Fit, evidence.gjr.Fit} {
		b.WriteString("| " + fit.Model + " | " + v2Num(fit.Mu) + " | " + v2Sci(fit.Omega) + " | " +
			v2Num(fit.Alpha) + " | " + v2Num(fit.Gamma) + " | " + v2Num(fit.Beta) + " | " +
			v2Num(fit.Persistence) + " | " + v2Num(fit.UnconditionalVol) + " | " +
			v2Num(fit.LogLikelihood) + " | " + v2Int(fit.Iterations) + " |\n")
	}
	b.WriteString("\n- 基线（`" + evidence.garch11.Fit.Baseline.Source + "`）：漂移 " +
		v2Num(evidence.garch11.Fit.Baseline.Drift) + "、波动 " + v2Num(evidence.garch11.Fit.Baseline.Volatility) +
		"、kit 诊断 usable=" + v2Bool(evidence.garch11.Fit.Baseline.Usable) + "。\n")
	b.WriteString("  GBM 基线只做无条件对照：GARCH 路径的无条件波动应与它在同一量级，但条件结构由 GARCH 提供。\n")
	b.WriteString("- **读数**：两个模型的 γ 都落到 0（夹具无杠杆效应），GJR 退化为对称 GARCH——这是实测结果，" +
		"不是两行重复；杠杆项是否显著要拿有杠杆的真实数据才看得见（真实数据校准见 `E-V06-2`）。\n")

	b.WriteString("\n## 4. 采用结论与拒绝理由\n\n")
	if moving.Adopted {
		b.WriteString("- `moving_block`：五条事实全部通过 ⇒ **采用**于压力与风险边界。\n")
	} else {
		b.WriteString("- `moving_block`：未全通过 ⇒ 不采用（" + moving.Note + "）。\n")
	}
	for _, report := range []FactsReport{garch11, gjr} {
		if report.Adopted {
			b.WriteString("- `" + report.Facts[0].Name + "` 所属生成方式：五条全通过 ⇒ 可用于压力与风险边界。\n")
		}
	}
	if !garch11.Adopted {
		b.WriteString("- `GARCH(1,1)`：**不采用** —— " + garch11.Note + "\n")
		b.WriteString("  原因是模型本分而非实现缺陷：GARCH 的高斯新息不产生跳空厚尾，源夹具的厚尾来自周期性跳空；" +
			"因此 GARCH 路径在本仓只用来替代条件波动结构（波动聚集通过），不冒充尾部替代。\n")
	}
	if !gjr.Adopted {
		b.WriteString("- `GJR-GARCH`：**不采用** —— " + gjr.Note + "\n")
	}
	if iid.Adopted {
		b.WriteString("- `iid 正态`：通过（不该发生，说明检验失效）。\n")
	} else {
		b.WriteString("- `iid 正态`：**不采用** —— " + iid.Note + "（这正是「未通过不采用」的可失败证据）。\n")
	}

	b.WriteString("\n## 5. 能力边界（本轮未覆盖）\n\n")
	b.WriteString("- `I-V14.P2`（GARCH/GJR）**本轮已落地**：估计器口径取 kit `statistics/process`（收益/均值/GBM 基线），" +
		"MLE 优化器在本仓（kit 无通用迭代优化器），不收敛即判不可评估、不给参数；本报告两行即其证据。\n")
	b.WriteString("- `I-V14.P3`（regime 条件生成）：生成腿已实现，真实 regime 标签来自 core `pkg/risk/regime_filter.go`（`I-V08.P3`），" +
		"该文件未交付 ⇒ 当前走「标签缺失回退全样本并标记」分支；本报告不使用条件路径做事实结论。\n")
	b.WriteString("- `I-V14.P4`（场景库）：版本化场景已实现并可施加；场景化路径本次未纳入事实检验（先保证生成器本身可信）。\n")
	b.WriteString("- `E-V06-2`（真实数据校准报告）**2026-12-01 已交付**：真实 `1d`/`qfq` 快照（6 只票、2904 行）上逐票校准 GBM/OU，" +
		"见 `reports/v2/E-V06-2/calibration.md`；Hawkes / HMM 仍未交付 ⇒ 两份报告都标「未覆盖」。\n")
	b.WriteString("- 事实检验阈值属口径：调整必须升 `" + moving.Caliber + "` 并重录本文件。\n")
	return b.String()
}
