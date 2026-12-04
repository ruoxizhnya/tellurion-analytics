package analysis

// v2 统计类验收的门禁（设计 §3 对 analytics 多行写的 `go test ./internal/analysis -run TestV2Evidence -v`）。
//
// 与 `internal/repoguard` 的产物流水门禁分工不同：那边管登记、`mutation.log` 四要素与
// 目录/登记一致；这里管「统计类验收是不是真跑数了」——每个 E-ID 的 `metrics.json`
// 必须是可解析的数字集合，报告必须是带该 E-ID 的实测产物，而不是一句「预期」。
//
// 新增 E-ID 时同步 `analyticsEvidenceIDs`，否则本用例会红（不许悄悄多出目录）。

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// analyticsEvidenceIDs 是本仓已完成验收的 E-ID（顺序无关）。
var analyticsEvidenceIDs = []string{
	"E-V37-1",
	"E-V37-2",
	"E-V37-3",
	"E-V24-1",
	"E-V24-2",
	"E-V24-3",
	"E-V24-4",
	"E-V25-2",
	"E-V26-1",
	"E-V26-2",
	"E-V26-3",
	"E-V05-2",
	// 2026-12-01 v2.0 W4：压力/合成数据与研究增强。
	"E-V14-1",
	"E-V14-2",
	"E-V14-3",
	"E-V08-3",
	"E-V38-1",
	// 2026-12-01 v2.0 W4：E-V06-2 真实数据校准报告（GBM / OU，独立 data 实例取数）。
	"E-V06-2",
	// 2026-12-01 v2.0 W3：I-V27.P4 的逐折记录腿（`internal/analysis/wfa_record.go`）。
	// 设计 §1 V-27 写的产物名是 `folds.md`，本条按主任口径落 `wfa.md`（内容等价：
	// 逐折参数 / 指标 / 交易 / 快照身份 / 折 hash + 四层比对判据）。
	"E-V27-2",
	// 2026-12-01 v2.0 W3：I-V27.P5/P6 的汇总与差异腿（`wfa_summary.go` / `wfa_diff.go`）。
	// 报告把「折窗口变了」与「折结果变了」分栏，并记录 rolling 追加与全量重算的逐折比对。
	"E-V27-3",
	// 2026-12-01（W1-00 门禁维护者）：I-V23.P4 的前视静态守卫（`internal/repoguard`
	// 的 `TestNoFutureAccess`）。它不是统计类验收，但目录一旦存在就必须在本表里 ——
	// 度量仍按本门禁的口径给：metrics.json 记扫描面（文件/函数/命中/白名单），
	// 数字取自 `-v` 实跑；破坏验证另见同目录 mutation.log。
	"E-V23-2",
	// 2026-12-01 v2.0 W2：I-V34.P5 的容量-成本曲线（`internal/analysis/capacity.go`）。
	// 判据是「容量 = 净收益过零点」，两种不可判定出口（网格未见顶 / ADT 不可判定）
	// 都进报告；ADT 由 core `pkg/risk` 的取数口给出，本仓不重算。
	"E-V34-3",
	// 2026-12-04 v2.0：I-V40.P4 的技能诊断产物 schema（`internal/analysis/skill_report.go`）。
	// 本仓只做产物契约与门禁；「schema 校验通过」不等于「某次技能已真实执行」。
	"E-V40-2",
}

func TestV2Evidence(t *testing.T) {
	dirs := v2EvidenceDirs(t)
	if len(dirs) == 0 {
		t.Fatal("reports/v2 下没有任何 E-* 证据目录")
	}
	found := make(map[string]bool, len(dirs))
	for _, dir := range dirs {
		found[dir] = true
	}
	declared := make(map[string]bool, len(analyticsEvidenceIDs))
	for _, id := range analyticsEvidenceIDs {
		declared[id] = true
	}
	for _, id := range analyticsEvidenceIDs {
		if !found[id] {
			t.Fatalf("登记了 %s 但没有 reports/v2/%s 目录", id, id)
		}
	}
	for _, dir := range dirs {
		if !declared[dir] {
			t.Fatalf("reports/v2/%s 未登记到 analyticsEvidenceIDs：新增 E-ID 必须同步门禁", dir)
		}
	}

	for _, id := range analyticsEvidenceIDs {
		base := filepath.Join(v2RepoRoot(t), "reports", "v2", id)
		metrics := readMetrics(t, id, filepath.Join(base, "metrics.json"))
		numeric := 0
		for key, value := range metrics {
			switch v := value.(type) {
			case float64:
				numeric++
				if math.IsNaN(v) || math.IsInf(v, 0) {
					t.Fatalf("%s metrics.json 的 %s 非有限数：%v", id, key, v)
				}
			case int:
				numeric++
			}
		}
		if numeric < 3 {
			t.Fatalf("%s metrics.json 只有 %d 个数字字段，不像实测产物", id, numeric)
		}
		if metrics["eid"] != id {
			t.Fatalf("%s metrics.json 的 eid = %v，与目录不一致", id, metrics["eid"])
		}
		if _, ok := metrics["caliber"]; !ok {
			t.Fatalf("%s metrics.json 缺 metric caliber（ADR-048 D3 要求报告头带口径）", id)
		}
		report := readReport(t, id, base)
		if !strings.Contains(report, id) {
			t.Fatalf("%s 的报告正文没有出现该 E-ID", id)
		}
		for _, marker := range []string{"实测", "生成方式"} {
			if !strings.Contains(report, marker) {
				t.Fatalf("%s 的报告缺 %q —— 统计类验收必须是真跑出的数，不是「预期」", id, marker)
			}
		}
	}
}

func v2EvidenceDirs(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(v2RepoRoot(t), "reports", "v2"))
	if err != nil {
		t.Fatalf("读 reports/v2 失败: %v", err)
	}
	out := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), "E-") {
			continue
		}
		out = append(out, entry.Name())
	}
	return out
}

func readMetrics(t *testing.T, eid, path string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%s 缺 metrics.json: %v", eid, err)
	}
	var metrics map[string]any
	if err := json.Unmarshal(raw, &metrics); err != nil {
		t.Fatalf("%s 的 metrics.json 不是合法 JSON: %v", eid, err)
	}
	return metrics
}

func readReport(t *testing.T, eid, base string) string {
	t.Helper()
	entries, err := os.ReadDir(base)
	if err != nil {
		t.Fatalf("读 %s 目录失败: %v", eid, err)
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(base, entry.Name()))
		if err != nil {
			t.Fatalf("读 %s/%s 失败: %v", eid, entry.Name(), err)
		}
		return string(raw)
	}
	t.Fatalf("%s 目录下没有报告 .md", eid)
	return ""
}
