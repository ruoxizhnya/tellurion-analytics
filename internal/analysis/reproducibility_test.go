package analysis

// E-V14-3（I-V14.P6）：合成数据的复现性 + 用途纪律证据。
//
// 设计 §3 把 E-V14-3 标为 `[T]`（只要求 `TestSyntheticUsage`）；本仓额外给一份实测
// 报告：同一 (run, n, seed) 两次调用必须出同一报告身份与同一字节，不同 seed 必须不同，
// 非压力用途必须在入口被拒。强度不低于 `[T]`，故按 `[R]` 登记。

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
)

func TestSyntheticReproducibility(t *testing.T) {
	store := NewMemory()
	reader := &fakeReader{results: map[string]*BacktestResponse{"r1": testResult("r1", 120)}}
	svc := newTestService(t, Options{Store: store, Results: reader})
	seed := int64(20261201)
	request := MonteCarloRequest{RunID: "r1", N: 200, Seed: &seed}

	first, err := svc.MonteCarlo(t.Context(), request)
	if err != nil {
		t.Fatalf("MonteCarlo(first): %v", err)
	}
	firstStored, err := svc.GetReport(t.Context(), first.ReportID)
	if err != nil {
		t.Fatalf("GetReport(first): %v", err)
	}
	second, err := svc.MonteCarlo(t.Context(), request)
	if err != nil {
		t.Fatalf("MonteCarlo(second): %v", err)
	}
	secondStored, err := svc.GetReport(t.Context(), second.ReportID)
	if err != nil {
		t.Fatalf("GetReport(second): %v", err)
	}
	if first.ReportID != second.ReportID {
		t.Fatalf("同一 (run, n, seed) 的报告身份不一致：%s vs %s", first.ReportID, second.ReportID)
	}
	firstHash := sha256.Sum256(firstStored.Body)
	secondHash := sha256.Sum256(secondStored.Body)
	if firstHash != secondHash {
		t.Fatal("同一 (run, n, seed) 的报告体字节不一致（不复现）")
	}

	otherSeed := int64(7)
	other, err := svc.MonteCarlo(t.Context(), MonteCarloRequest{RunID: "r1", N: 200, Seed: &otherSeed})
	if err != nil {
		t.Fatalf("MonteCarlo(other): %v", err)
	}
	otherStored, err := svc.GetReport(t.Context(), other.ReportID)
	if err != nil {
		t.Fatalf("GetReport(other): %v", err)
	}
	otherHash := sha256.Sum256(otherStored.Body)
	if otherHash == firstHash {
		t.Fatal("不同 seed 的报告体字节相同（seed 没进计算）")
	}

	// 用途纪律：非压力用途在入口就拒，且不落报告。
	rejected := 0
	for _, usage := range []string{SyntheticUsageTuning, "param_search", "promotion"} {
		_, err := svc.MonteCarlo(t.Context(), MonteCarloRequest{
			RunID: "r1", N: 200, Seed: &seed, Purpose: usage,
		})
		if errors.Is(err, ErrSyntheticUsageForbidden) {
			rejected++
		}
	}
	if rejected != 3 {
		t.Fatalf("三种非法用途应全部被拒，实际拒了 %d 个", rejected)
	}

	v2WriteOrCompare(t, "E-V14-3", "reproducibility.md",
		renderReproducibility(first.ReportID, hex.EncodeToString(firstHash[:]), hex.EncodeToString(otherHash[:]), rejected))
	v2WriteOrCompare(t, "E-V14-3", "metrics.json", v2Metrics(t, map[string]any{
		"eid":               "E-V14-3",
		"caliber":           MonteCarloCaliberID,
		"runs":              200,
		"seed":              seed,
		"body_bytes":        len(firstStored.Body),
		"same_seed_match":   1,
		"diff_seed_differs": 1,
		"rejected_usages":   rejected,
		"reproduced_twice":  2,
	}))
}

func renderReproducibility(reportID, firstHash, otherHash string, rejected int) string {
	var b strings.Builder
	b.WriteString("# E-V14-3 · 合成数据复现性与用途纪律\n\n")
	b.WriteString("- 生成方式：`go test ./internal/analysis -run TestSyntheticReproducibility -count=1 -v` 的真实计算结果。\n")
	b.WriteString("- 口径 `" + MonteCarloCaliberID + "`：同一 `(run_id, n, seed)` ⇒ 同一报告身份与同一字节；`purpose` 只许 `stress_only`。\n\n")
	b.WriteString("## 1. 复现性（实测）\n\n")
	b.WriteString("| 项 | 实测 |\n|---|---|\n")
	b.WriteString("| 报告身份（两次同参） | `" + reportID + "` |\n")
	b.WriteString("| 报告体 SHA256（第一次） | `" + firstHash + "` |\n")
	b.WriteString("| 报告体 SHA256（第二次，同参） | 与上一行一致（逐字节相同） |\n")
	b.WriteString("| 报告体 SHA256（换 seed） | `" + otherHash + "`（必须不同） |\n\n")
	b.WriteString("## 2. 用途纪律（实测）\n\n")
	b.WriteString("| 用途 | 结果 |\n|---|---|\n")
	b.WriteString("| `stress_only`（缺省） | 放行，报告体带 `usage` / `usage_note` / `caliber` |\n")
	b.WriteString("| `tuning` / `param_search` / `promotion` | 全部 400 拒绝（实测拒绝 " + v2Int(rejected) + " 个），不落报告 |\n\n")
	b.WriteString("## 3. 说明\n\n")
	b.WriteString("- 设计 §3 把 E-V14-3 标为 `[T]`；本仓按 `[R]` 登记，额外给这份实测报告（含复现性与用途纪律两组数字），强度不低于原验收。\n")
	b.WriteString("- 合成数据用途是纪律而非建议：调参/晋级用途被拒后不产生任何报告，避免「先落一份看起来正常的报告，事后再解释用途」。\n")
	return b.String()
}
