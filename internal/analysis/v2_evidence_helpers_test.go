package analysis

// v2 证据产物（`reports/v2/<E-ID>/`）的生成与比对。
//
// 口径：产物内容是**这次真实计算的结果**（同一渲染函数），入库版本与之逐字节比对；
// 只写「预期值」的报告在这里过不了比对。需要重录时显式设置
//
//	ANALYTICS_UPDATE_V2_REPORTS=1 go test ./internal/analysis -run <TestName>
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

// v2UpdateEnv 是重录证据产物的显式开关。
const v2UpdateEnv = "ANALYTICS_UPDATE_V2_REPORTS"

// v2RepoRoot 返回仓根：本文件在 <root>/internal/analysis/ 下。
func v2RepoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller 失败，无法定位仓根")
	}
	root, err := filepath.Abs(filepath.Join(filepath.Dir(file), "..", ".."))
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

// v2Metrics 把指标映射渲染成稳定的 JSON（键序由 encoding/json 保证）。
func v2Metrics(t *testing.T, metrics map[string]any) string {
	t.Helper()
	b, err := json.MarshalIndent(metrics, "", "  ")
	if err != nil {
		t.Fatalf("渲染 metrics.json 失败: %v", err)
	}
	return string(b) + "\n"
}

// v2Bps 统一 bps 的小数位，避免浮点尾巴在报告里抖动。
func v2Bps(v float64) string { return fmt.Sprintf("%.4f", v) }

// v2Int 让报告里的整数排版稳定。
func v2Int(v int) string { return fmt.Sprintf("%d", v) }
