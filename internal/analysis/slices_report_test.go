package analysis

// I-V26.P5/P6（E-V26-3）：标准报告切片章节与切片证据输出的行为判据与证据产物。
//
// 钉住：报告必须带交易清单（缺清单拒绝）；不可判定切片让章节 complete=false 但不
// 丢行；落证时必亏/不可判定切片同样保留（供 V-38 消费时）不得被筛掉。

import (
	"strings"
	"testing"
)

func TestSliceReport(t *testing.T) {
	def := regimeDefinition(t)
	rows := mustSlices(t, def)
	trades := sliceTradesFixture()

	section, err := BuildSliceReportSection(def, rows, trades)
	if err != nil {
		t.Fatalf("BuildSliceReportSection: %v", err)
	}
	if len(section.Trades) != len(trades) {
		t.Fatalf("交易清单 = %d 行, want %d", len(section.Trades), len(trades))
	}
	if section.Complete {
		t.Fatal("含不可判定切片的章节必须标 complete=false")
	}
	if !strings.Contains(section.Note, "2 个切片不可判定") {
		t.Fatalf("章节未点名不可判定切片数：%q", section.Note)
	}
	if len(section.Rows) != len(def.Labels) {
		t.Fatalf("章节保留切片 %d, want %d", len(section.Rows), len(def.Labels))
	}

	// 全可下结论：只剩 calm/normal 时章节应完整。
	twoLabels, err := NewSliceDefinition("regime.cn.two.v1", "1", SliceKindRegime, []string{"calm", "normal"})
	if err != nil {
		t.Fatalf("NewSliceDefinition(two): %v", err)
	}
	twoObs := make([]SliceObs, 0, 2)
	for _, obs := range regimeObservations() {
		if obs.Slice == "calm" || obs.Slice == "normal" {
			twoObs = append(twoObs, obs)
		}
	}
	twoRows, err := EvaluateSlices(twoLabels, twoObs)
	if err != nil {
		t.Fatalf("EvaluateSlices(two): %v", err)
	}
	full, err := BuildSliceReportSection(twoLabels, twoRows, trades[:2])
	if err != nil {
		t.Fatalf("BuildSliceReportSection(full): %v", err)
	}
	if !full.Complete || full.Note != "" {
		t.Fatalf("两切片都可下结论时章节应完整：%+v", full)
	}

	// 缺交易清单 / 空行必须拒绝。
	if _, err := BuildSliceReportSection(def, rows, nil); err == nil {
		t.Fatal("缺交易清单必须拒绝（标准报告必须可复核到逐笔）")
	}
	if _, err := BuildSliceReportSection(def, nil, trades); err == nil {
		t.Fatal("缺切片行必须拒绝")
	}
	badTrade := append([]SliceTrade(nil), trades...)
	badTrade[0].TradeID = ""
	if _, err := BuildSliceReportSection(def, rows, badTrade); err == nil {
		t.Fatal("交易缺 trade_id 必须拒绝")
	}

	// 落证：四个切片原样上报，不可判定的不被筛掉。
	evidence, err := ExportSliceEvidence(def, rows)
	if err != nil {
		t.Fatalf("ExportSliceEvidence: %v", err)
	}
	if len(evidence.Candidates) != 4 || evidence.Known != 2 || evidence.Undetermined != 2 {
		t.Fatalf("落证 candidates/known/undetermined = %d/%d/%d, want 4/2/2",
			len(evidence.Candidates), evidence.Known, evidence.Undetermined)
	}
	var stress RegimeCandidate
	for _, candidate := range evidence.Candidates {
		if candidate.Slice == "stress" {
			stress = candidate
		}
	}
	if stress.Known || stress.Note == "" || stress.Sharpe >= 0 {
		t.Fatalf("stress 落证 = %+v（应不可判定、带原因、Sharpe 为负）", stress)
	}
	if _, err := ExportSliceEvidence(def, nil); err == nil {
		t.Fatal("空切片行落证必须拒绝")
	}

	v2WriteOrCompare(t, "E-V26-3", "reviewable.md", renderReviewable(t, def, section, evidence))
	v2WriteOrCompare(t, "E-V26-3", "metrics.json", v2Metrics(t, map[string]any{
		"eid":                   "E-V26-3",
		"caliber":               SliceCaliberID,
		"definition_id":         def.ID,
		"rows":                  len(section.Rows),
		"trades":                len(section.Trades),
		"complete":              section.Complete,
		"evidence_known":        evidence.Known,
		"evidence_undetermined": evidence.Undetermined,
		"stress_sharpe":         stress.Sharpe,
		"min_samples":           MinSliceSamples,
	}))
}

func renderReviewable(t *testing.T, def SliceDefinition, section SliceReportSection, evidence SliceEvidence) string {
	t.Helper()
	var b strings.Builder
	b.WriteString("# E-V26-3 · 可复核的切片标准报告与落证\n\n")
	b.WriteString("- 生成方式：`go test ./internal/analysis -run TestSliceReport -count=1 -v` 的真实计算结果\n")
	b.WriteString("  （数字由同一渲染函数从 `BuildSliceReportSection` / `ExportSliceEvidence` 的输出生成，入库版本逐字节比对）。\n")
	b.WriteString("- 复核要求：报告必须带交易清单（缺清单拒绝出报告）；不可判定切片保留并写明原因。\n\n")
	b.WriteString("## 1. 章节总览\n\n")
	b.WriteString("| 项 | 实测 |\n|---|---|\n")
	b.WriteString("| 切片定义 | `" + def.ID + "` v" + def.Version + " |\n")
	b.WriteString("| 切片行数 | " + v2Int(len(section.Rows)) + " |\n")
	b.WriteString("| 交易清单行数 | " + v2Int(len(section.Trades)) + " |\n")
	b.WriteString("| complete | " + v2Bool(section.Complete) + " |\n")
	b.WriteString("| 说明 | " + section.Note + " |\n\n")
	b.WriteString("## 2. 交易清单（可复核到逐笔）\n\n")
	b.WriteString("| trade_id | 切片 | 盈亏 | 成交额 |\n|---|---|---|---|\n")
	for _, trade := range section.Trades {
		b.WriteString("| " + trade.TradeID + " | " + trade.Slice + " | " + v2Bps(trade.PnL) + " | " + v2Bps(trade.Notional) + " |\n")
	}
	b.WriteString("\n## 3. 落证候选（供 V-38 消费）\n\n")
	b.WriteString("| 切片 | 样本 | Sharpe | 最大回撤 | known | 原因 |\n|---|---|---|---|---|---|\n")
	for _, candidate := range evidence.Candidates {
		b.WriteString("| " + candidate.Slice + " | " + v2Int(candidate.Samples) + " | " + v2Bps(candidate.Sharpe) + " | " +
			v2Bps(candidate.MaxDrawdown) + " | " + v2Bool(candidate.Known) + " | " + candidate.Note + " |\n")
	}
	b.WriteString("\n## 4. 未覆盖的外仓腿\n\n")
	b.WriteString("- `I-V26.P6` 的消费腿（必亏环境识别与 `pkg/risk` 侧使用）归 `tellurion:pkg/risk`，本仓只出切片证据；\n")
	b.WriteString("- 本文件不代替 V-38 的必亏判定，也不把不可判定切片包装成「已识别」。\n")
	return b.String()
}
