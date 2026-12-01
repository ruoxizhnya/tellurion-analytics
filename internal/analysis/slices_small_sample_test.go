package analysis

// I-V26.P3（E-V26-2）：小样本纪律的行为判据与证据产物。
//
// 钉住：样本 < MinSliceSamples 只标「不可判定」并写明 n；刚好达到阈值才允许出区间；
// 不可判定的切片在证据里不得被筛掉。

import (
	"strings"
	"testing"
)

func TestSmallSample(t *testing.T) {
	cases := []struct {
		samples int
		known   bool
	}{
		{0, false},
		{1, false},
		{MinSliceSamples - 1, false},
		{MinSliceSamples, true},
		{MinSliceSamples + 1, true},
	}
	for _, c := range cases {
		known, note := judgeSmallSample(c.samples)
		if known != c.known {
			t.Fatalf("judgeSmallSample(%d).known = %v, want %v", c.samples, known, c.known)
		}
		if !known && !strings.Contains(note, "不可判定") {
			t.Fatalf("judgeSmallSample(%d) 的 note 未写不可判定：%q", c.samples, note)
		}
	}

	def := regimeDefinition(t)
	rows, err := EvaluateSlices(def, regimeObservations())
	if err != nil {
		t.Fatalf("EvaluateSlices: %v", err)
	}
	for _, row := range rows {
		if row.Samples >= MinSliceSamples && !row.Known {
			t.Fatalf("切片 %s 样本 %d 达阈值却标不可判定", row.Slice, row.Samples)
		}
		if row.Samples < MinSliceSamples && row.Known {
			t.Fatalf("切片 %s 样本 %d 未达阈值却可下结论", row.Slice, row.Samples)
		}
	}

	// 证据：不可判定切片必须保留并带原因。
	evidence, err := ExportSliceEvidence(def, rows)
	if err != nil {
		t.Fatalf("ExportSliceEvidence: %v", err)
	}
	if len(evidence.Candidates) != len(def.Labels) {
		t.Fatalf("证据保留 %d 个切片, want %d（不可判定也不得被筛掉）",
			len(evidence.Candidates), len(def.Labels))
	}
	if evidence.Undetermined != 2 {
		t.Fatalf("undetermined = %d, want 2（stress 小样本 + crisis 无观测）", evidence.Undetermined)
	}
	for _, candidate := range evidence.Candidates {
		if !candidate.Known && candidate.Note == "" {
			t.Fatalf("不可判定切片 %s 没有原因", candidate.Slice)
		}
	}
	if !strings.Contains(evidence.Note, "不得因必亏被筛掉") {
		t.Fatalf("证据说明缺失：%q", evidence.Note)
	}

	v2WriteOrCompare(t, "E-V26-2", "small-sample.md", renderSmallSample(t, rows, evidence))
	v2WriteOrCompare(t, "E-V26-2", "metrics.json", v2Metrics(t, map[string]any{
		"eid":               "E-V26-2",
		"caliber":           SliceCaliberID,
		"definition_id":     def.ID,
		"min_samples":       MinSliceSamples,
		"slices":            len(rows),
		"known":             evidence.Known,
		"undetermined":      evidence.Undetermined,
		"stress_samples":    12,
		"stress_known":      false,
		"threshold_known":   true,
		"threshold_samples": MinSliceSamples,
	}))
}

func renderSmallSample(t *testing.T, rows []SliceMetrics, evidence SliceEvidence) string {
	t.Helper()
	var b strings.Builder
	b.WriteString("# E-V26-2 · 切片小样本纪律\n\n")
	b.WriteString("- 生成方式：`go test ./internal/analysis -run TestSmallSample -count=1 -v` 的真实计算结果\n")
	b.WriteString("  （数字由同一渲染函数从 `EvaluateSlices` / `ExportSliceEvidence` 的输出生成，入库版本逐字节比对）。\n")
	b.WriteString("- 规则：单切片样本 < " + v2Int(MinSliceSamples) + " 期 ⇒ `known=false` + 原因；达到阈值才给均值区间。\n")
	b.WriteString("- 证据纪律：不可判定/必亏切片原样上报，不得因结论不好被筛掉。\n\n")
	b.WriteString("## 1. 阈值实测\n\n")
	b.WriteString("| 样本数 | 结论 |\n|---|---|\n")
	for _, n := range []int{0, 1, MinSliceSamples - 1, MinSliceSamples, MinSliceSamples + 1} {
		known, _ := judgeSmallSample(n)
		b.WriteString("| " + v2Int(n) + " | " + map[bool]string{true: "可下结论", false: "不可判定"}[known] + " |\n")
	}
	b.WriteString("\n## 2. 夹具各切片的判定\n\n")
	b.WriteString("| 切片 | 样本 | known | 原因 |\n|---|---|---|---|\n")
	for _, row := range rows {
		b.WriteString("| " + row.Slice + " | " + v2Int(row.Samples) + " | " + v2Bool(row.Known) + " | " + row.Note + " |\n")
	}
	b.WriteString("\n## 3. 落证结果\n\n")
	b.WriteString("| 项 | 实测 |\n|---|---|\n")
	b.WriteString("| 保留切片数 | " + v2Int(len(evidence.Candidates)) + " |\n")
	b.WriteString("| 可下结论 | " + v2Int(evidence.Known) + " |\n")
	b.WriteString("| 不可判定 | " + v2Int(evidence.Undetermined) + " |\n")
	b.WriteString("| 说明 | " + evidence.Note + " |\n")
	return b.String()
}
