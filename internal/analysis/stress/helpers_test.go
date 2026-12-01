package stress

// v2 证据产物（`reports/v2/<E-ID>/`）的生成与比对 + 标定夹具。
//
// 口径与 `internal/analysis/v2_evidence_helpers_test.go` 一致：产物是**这次真实计算**
// 的结果，入库版本与之逐字节比对；需要重录时显式设置
//
//	ANALYTICS_UPDATE_V2_REPORTS=1 go test ./internal/analysis/stress -run <TestName>
//
// 再提交。这样「改实现但不重录产物」会红，而不是静默漂移。

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

const v2UpdateEnv = "ANALYTICS_UPDATE_V2_REPORTS"

// v2RepoRoot 返回仓根：本文件在 <root>/internal/analysis/stress/ 下。
func v2RepoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller 失败，无法定位仓根")
	}
	root, err := filepath.Abs(filepath.Join(filepath.Dir(file), "..", "..", ".."))
	if err != nil {
		t.Fatalf("解析仓根失败: %v", err)
	}
	return root
}

// v2WriteOrCompare 把渲染结果写进 reports/v2/<E-ID>/<name> 并与入库版本比对。
func v2WriteOrCompare(t *testing.T, eid, name, rendered string) {
	t.Helper()
	rel := filepath.Join("reports", "v2", eid, name)
	path := filepath.Join(v2RepoRoot(t), rel)
	if os.Getenv(v2UpdateEnv) == "1" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("建目录失败 %s: %v", filepath.Dir(path), err)
		}
		if err := os.WriteFile(path, []byte(rendered), 0o644); err != nil {
			t.Fatalf("写证据产物失败 %s: %v", rel, err)
		}
		return
	}
	committed, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("缺少证据产物 %s（先跑 %s=1 go test -run %s 重录）: %v", rel, v2UpdateEnv, t.Name(), err)
	}
	if string(committed) != rendered {
		t.Fatalf("证据产物 %s 与本次真实计算结果漂移：实现改了就必须重录并提交（%s=1）", rel, v2UpdateEnv)
	}
}

// v2Metrics 把指标映射渲染成稳定的 JSON。
func v2Metrics(t *testing.T, metrics map[string]any) string {
	t.Helper()
	b, err := json.MarshalIndent(metrics, "", "  ")
	if err != nil {
		t.Fatalf("渲染 metrics.json 失败: %v", err)
	}
	return string(b) + "\n"
}

func v2Num(v float64) string { return fmt.Sprintf("%.4f", v) }
func v2Sci(v float64) string { return fmt.Sprintf("%.4e", v) }
func v2Int(v int) string     { return fmt.Sprintf("%d", v) }
func v2Bool(v bool) string {
	if v {
		return "true"
	}
	return "false"
}

// calibrationSource 返回 n 期「标定源」收益：两状态波动 + 周期跳空的确定性序列，
// 最后整体去均值（零漂移），避免生存率被夹具自带的方向性掩盖。
//
// **它不是真实市场数据**（本仓不抓数，见 AGENTS.md §3）。它的用途是让风格化事实检验
// 可复现且可失败：源序列同时具备波动聚集与厚尾，iid 正态合成会同时打掉这两条事实。
func calibrationSource(n int) []float64 {
	r := newRNG(0x5EED5EED)
	out := make([]float64, 0, n)
	stress := false
	for i := 0; i < n; i++ {
		if r.float() < 0.02 {
			stress = !stress
		}
		sigma := 0.006
		if stress {
			sigma = 0.018
		}
		ret := r.normal() * sigma
		if i%53 == 31 {
			ret -= 0.035
		}
		out = append(out, ret)
	}
	// 零漂移：夹具只用来检验生成与判定链路，不该自带方向性结论。
	offset := mean(out)
	for i := range out {
		out[i] -= offset
	}
	return out
}

// pricesFromReturns 把收益序列折成价格（首期 100），供 kit 的 GBM/GARCH 口径使用。
//
// GARCH 的输入是价格（与 `process.FitGBM` 同口径），事实检验的输入是收益；
// 这一步只做两者的转换，不引入任何估计。
func pricesFromReturns(returns []float64) []float64 {
	prices := make([]float64, 0, len(returns)+1)
	price := 100.0
	prices = append(prices, price)
	for _, r := range returns {
		price *= 1 + r
		prices = append(prices, price)
	}
	return prices
}

// iidNormalPaths 生成 iid 正态路径：负样例，用来证明事实检验真的会失败。
func iidNormalPaths(n, paths int, seed uint64) [][]float64 {
	r := newRNG(seed)
	out := make([][]float64, 0, paths)
	for p := 0; p < paths; p++ {
		path := make([]float64, 0, n)
		for i := 0; i < n; i++ {
			path = append(path, r.normal()*0.01)
		}
		out = append(out, path)
	}
	return out
}
