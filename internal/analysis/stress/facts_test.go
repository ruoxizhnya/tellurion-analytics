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

	// 结论：采用 moving_block；iid 正态不采用（这是「未通过不采用」的实证）。
	if !blockFacts.Adopted {
		t.Fatalf("移动块应被采用：%+v", blockFacts.Facts)
	}
	if iidFacts.Adopted {
		t.Fatal("iid 正态不该被采用")
	}

	v2WriteOrCompare(t, "E-V14-1", "stylized-facts.md", renderFacts(source, blockFacts, stationaryFacts, iidFacts))
	v2WriteOrCompare(t, "E-V14-1", "metrics.json", v2Metrics(t, map[string]any{
		"eid":                  "E-V14-1",
		"caliber":              FactsCaliberID,
		"source_samples":       len(source),
		"paths":                12,
		"block_length":         20,
		"moving_block_adopted": blockFacts.Adopted,
		"stationary_adopted":   stationaryFacts.Adopted,
		"iid_normal_adopted":   iidFacts.Adopted,
		"moving_block_passed":  blockFacts.Passed,
		"stationary_passed":    stationaryFacts.Passed,
		"iid_normal_passed":    iidFacts.Passed,
		"moving_kurtosis":      blockFacts.Facts[2].Synthetic,
		"moving_clustering":    blockFacts.Facts[4].Synthetic,
		"source_kurtosis":      blockFacts.Facts[2].Source,
		"source_clustering":    blockFacts.Facts[4].Source,
		"min_source_samples":   MinFactSourceSamples,
	}))
}

func renderFacts(source []float64, moving, stationary, iid FactsReport) string {
	var b strings.Builder
	b.WriteString("# E-V14-1 · 风格化事实检验（合成数据能否采用）\n\n")
	b.WriteString("- 生成方式：`go test ./internal/analysis/stress -run TestStylizedFactsEvidence -count=1 -v` 的真实计算结果。\n")
	b.WriteString("- 口径 `" + moving.Caliber + "`：五条事实逐条判，任一不过即 `adopted=false`（设计 §1 V-14「未通过不采用」）。\n")
	b.WriteString("- 源序列：`calibrationSource` 标定夹具（**非真实市场数据**，本仓不抓数），" +
		v2Int(moving.SourceSamples) + " 期；路径数 " + v2Int(moving.SyntheticPaths) + "，块长 20，seed 20261201。\n\n")

	b.WriteString("## 1. 三条结论（实测）\n\n")
	b.WriteString("| 生成方式 | 通过/失败 | adopted |\n|---|---|---|\n")
	b.WriteString("| moving_block（本仓采用） | " + v2Int(moving.Passed) + "/" + v2Int(moving.Failed) + " | " + v2Bool(moving.Adopted) + " |\n")
	b.WriteString("| stationary | " + v2Int(stationary.Passed) + "/" + v2Int(stationary.Failed) + " | " + v2Bool(stationary.Adopted) + " |\n")
	b.WriteString("| iid 正态（负样例） | " + v2Int(iid.Passed) + "/" + v2Int(iid.Failed) + " | " + v2Bool(iid.Adopted) + " |\n\n")

	b.WriteString("## 2. 逐条事实（源 vs 合成）\n\n")
	b.WriteString("| 事实 | 源 | moving_block | stationary | iid 正态 | 阈值 |\n|---|---|---|---|---|---|\n")
	for i := range moving.Facts {
		b.WriteString("| " + moving.Facts[i].Name + " | " + v2Num(moving.Facts[i].Source) + " | " +
			v2Num(moving.Facts[i].Synthetic) + " | " + v2Num(stationary.Facts[i].Synthetic) + " | " +
			v2Num(iid.Facts[i].Synthetic) + " | " + moving.Facts[i].Threshold + " |\n")
	}
	b.WriteString("\n## 3. 采用结论与拒绝理由\n\n")
	if moving.Adopted {
		b.WriteString("- `moving_block`：五条事实全部通过 ⇒ **采用**于压力与风险边界。\n")
	} else {
		b.WriteString("- `moving_block`：未全通过 ⇒ 不采用（" + moving.Note + "）。\n")
	}
	if iid.Adopted {
		b.WriteString("- `iid 正态`：通过（不该发生，说明检验失效）。\n")
	} else {
		b.WriteString("- `iid 正态`：**不采用** —— " + iid.Note + "（这正是「未通过不采用」的可失败证据）。\n")
	}

	b.WriteString("\n## 4. 能力边界（本轮未覆盖）\n\n")
	b.WriteString("- `I-V14.P2`（GARCH/GJR）**挂起**：设计 §2.1 DAG 上它依赖 kit `statistics/process`（`I-V06.P1` 估计器库），" +
		"该包未交付；本仓不另写一份估计器替代（AGENTS.md §3）。⇒ 无 GARCH 路径参与本报告，风格化事实未覆盖 GARCH。\n")
	b.WriteString("- `I-V14.P3`（regime 条件生成）：生成腿已实现，真实 regime 标签来自 core `pkg/risk/regime_filter.go`（`I-V08.P3`），" +
		"该文件未交付 ⇒ 当前走「标签缺失回退全样本并标记」分支；本报告不使用条件路径做事实结论。\n")
	b.WriteString("- `I-V14.P4`（场景库）：版本化场景已实现并可施加；场景化路径本次未纳入事实检验（先保证生成器本身可信）。\n")
	b.WriteString("- 事实检验阈值属口径：调整必须升 `" + moving.Caliber + "` 并重录本文件。\n")
	return b.String()
}
