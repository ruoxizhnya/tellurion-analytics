package analysis

// I-V37.P2（E-V37-2）：TCA 聚合的行为判据。
//
// 钉住：四个维度都在、分组键稳定排序、每组独立判样本量（小组不得静默并进总计）、
// 加权口径与 P1 汇总一致。

import (
	"math"
	"testing"
)

func TestTCAAggregation(t *testing.T) {
	report, err := BuildTCAReport(tcaFixtureRecords())
	if err != nil {
		t.Fatalf("BuildTCAReport: %v", err)
	}
	if err := report.Aggregate(); err != nil {
		t.Fatalf("Aggregate: %v", err)
	}
	if len(report.Groups) == 0 {
		t.Fatal("聚合结果为空")
	}

	byDim := map[string][]TCAGroup{}
	for _, g := range report.Groups {
		byDim[g.Dimension] = append(byDim[g.Dimension], g)
	}
	for _, dim := range []string{"symbol", "session", "algorithm", "size"} {
		if len(byDim[dim]) == 0 {
			t.Fatalf("维度 %s 没有分组", dim)
		}
		keys := make([]string, 0, len(byDim[dim]))
		for _, g := range byDim[dim] {
			keys = append(keys, g.Key)
		}
		for i := 1; i < len(keys); i++ {
			if keys[i-1] > keys[i] {
				t.Fatalf("维度 %s 的分组键未按字典序：%v", dim, keys)
			}
		}
	}

	// 分组统计与独立累加一致：取 morning（可用 6 笔 ≥ 5，应可下结论）。
	morning := findGroup(t, byDim["session"], "morning")
	if morning.Fills != 7 || morning.Usable != 6 {
		t.Fatalf("morning fills/usable = %d/%d, want 7/6", morning.Fills, morning.Usable)
	}
	if !morning.Known {
		t.Fatalf("morning 可用 6 ≥ %d，应可下结论：%s", MinTCASamples, morning.Note)
	}
	var want notionalWeighted
	for _, rec := range tcaFixtureRecords() {
		if rec.FillID == "F-601888" {
			continue
		}
		if tcaSession(rec.FilledAt) != "morning" {
			continue
		}
		want.add(rec.Notional, rec.TotalBps)
	}
	if diff := math.Abs(morning.TotalBps - want.mean()); diff > 1e-9 {
		t.Fatalf("morning 加权 total = %.10f, want %.10f", morning.TotalBps, want.mean())
	}

	// 小组不得静默变绿：lunch 只 1 笔。
	lunch := findGroup(t, byDim["session"], "lunch")
	if lunch.Known {
		t.Fatal("lunch 只有 1 笔，必须标不可判定")
	}
	if lunch.Note == "" {
		t.Fatal("不可判定分组必须写明原因")
	}

	// 不可判定成交单独计数，不进任何组的可用样本。
	sym := findGroup(t, byDim["symbol"], "000001.SZ")
	if sym.Fills != 2 || sym.Usable != 1 || sym.Undetermined != 1 {
		t.Fatalf("000001.SZ fills/usable/undetermined = %d/%d/%d, want 2/1/1",
			sym.Fills, sym.Usable, sym.Undetermined)
	}

	// 空报告拒绝聚合。
	empty := TCAReport{}
	if err := empty.Aggregate(); err == nil {
		t.Fatal("无成交时聚合必须拒绝")
	}
}

func findGroup(t *testing.T, groups []TCAGroup, key string) TCAGroup {
	t.Helper()
	for _, g := range groups {
		if g.Key == key {
			return g
		}
	}
	t.Fatalf("找不到分组 %q", key)
	return TCAGroup{}
}
