package analysis

// B1（2026-12-01）· 影子对照证据载荷的判据。
//
// 钉住四件事：
//  1. 完整报告能折成载荷，且指标条数/未达标条数**数与实一致**（不是聚合布尔的投影）；
//  2. 不完整报告（缺 CI）拒绝构造证据 —— 半成品不得入账；
//  3. 裸 ref（不带 scheme）拒绝；
//  4. basis 词表之外拒绝。

import (
	"encoding/json"
	"strings"
	"testing"
)

func completeShadowReport(t *testing.T) ShadowDeltaReport {
	t.Helper()
	reg := preRegisteredFixture(t)
	fingerprint, err := reg.Seal()
	if err != nil {
		t.Fatalf("Seal: %v", err)
	}
	baseline, candidate := shadowFixture()
	report, err := EvaluateShadow(*reg, fingerprint, baseline, candidate)
	if err != nil {
		t.Fatalf("EvaluateShadow: %v", err)
	}
	if !report.Complete {
		t.Fatalf("fixture 应产出完整报告：%+v", report)
	}
	return report
}

func TestBuildComparisonEvidence_CountsAndHash(t *testing.T) {
	report := completeShadowReport(t)

	evidence, err := report.BuildComparisonEvidence(
		"run-candidate-1", "run-baseline-1", "sha256:base", "sha256:spec",
		"sha256:candidate-version", "sha256:baseline-version",
		"analytics://shadow-reports/reg-1", ShadowEvidenceBasisOutOfSample)
	if err != nil {
		t.Fatalf("BuildComparisonEvidence: %v", err)
	}

	if evidence.MetricsTotal != 1+len(report.Constraints) {
		t.Fatalf("metrics_total = %d, want %d", evidence.MetricsTotal, 1+len(report.Constraints))
	}
	if evidence.MetricsFailed != report.MetricsFailed() {
		t.Fatalf("metrics_failed = %d, want %d", evidence.MetricsFailed, report.MetricsFailed())
	}
	if evidence.MetricsFailed < 0 || evidence.MetricsFailed > evidence.MetricsTotal {
		t.Fatalf("metrics_failed 越界：%d/%d", evidence.MetricsFailed, evidence.MetricsTotal)
	}
	if !evidence.Complete || evidence.Basis != ShadowEvidenceBasisOutOfSample {
		t.Fatalf("完成标志/口径 = %+v", evidence)
	}
	if evidence.CandidateRunID != "run-candidate-1" || evidence.BaselineRunID != "run-baseline-1" {
		t.Fatalf("run 身份 = %+v", evidence)
	}
	if len(evidence.ReportHash) != 64 || strings.ToLower(evidence.ReportHash) != evidence.ReportHash {
		t.Fatalf("report_hash 应为 64 位小写十六进制，实际 %q", evidence.ReportHash)
	}

	// 同一份报告、同一坐标 ⇒ 同一 hash（内容寻址，不是随机数）。
	again, err := report.BuildComparisonEvidence(
		"run-candidate-1", "run-baseline-1", "sha256:base", "sha256:spec",
		"sha256:candidate-version", "sha256:baseline-version",
		"analytics://shadow-reports/reg-1", ShadowEvidenceBasisOutOfSample)
	if err != nil {
		t.Fatalf("BuildComparisonEvidence(again): %v", err)
	}
	if again.ReportHash != evidence.ReportHash {
		t.Fatalf("同报告 hash 漂移：%q vs %q", again.ReportHash, evidence.ReportHash)
	}

	// 载荷键必须是 orchestration `kind=shadow_comparison` 校验认的那一组。
	raw, err := json.Marshal(evidence)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	for _, key := range []string{
		"candidate_run_id", "baseline_run_id", "baseline_run_spec_hash", "shadow_spec_hash",
		"candidate_version_hash", "baseline_version_hash",
		"report_ref", "report_hash", "basis", "complete", "metrics_total", "metrics_failed",
	} {
		if !strings.Contains(string(raw), `"`+key+`"`) {
			t.Fatalf("载荷缺键 %q：%s", key, raw)
		}
	}
}

func TestBuildComparisonEvidence_RejectsIncompleteReport(t *testing.T) {
	report := completeShadowReport(t)
	// 模拟缺 CI：Complete=false 的报告就是半成品。
	report.Complete = false
	report.Note = "置信区间缺失：报告不完整，不得据此晋级"

	_, err := report.BuildComparisonEvidence(
		"run-candidate-1", "run-baseline-1", "sha256:base", "sha256:spec",
		"sha256:candidate-version", "sha256:baseline-version",
		"analytics://shadow-reports/reg-1", ShadowEvidenceBasisOutOfSample)
	if err == nil {
		t.Fatal("不完整报告不得构造成证据（半成品不能冒充结论）")
	}
	if !strings.Contains(err.Error(), "不完整") {
		t.Fatalf("错误应点名「不完整」，实际 %v", err)
	}
}

func TestBuildComparisonEvidence_RejectsBareRefAndUnknownBasis(t *testing.T) {
	report := completeShadowReport(t)

	if _, err := report.BuildComparisonEvidence(
		"run-candidate-1", "run-baseline-1", "sha256:base", "sha256:spec",
		"sha256:candidate-version", "sha256:baseline-version",
		"shadow-reports/reg-1", ShadowEvidenceBasisOutOfSample); err == nil {
		t.Fatal("裸 ref（无 scheme）不得作为证据坐标")
	} else if !strings.Contains(err.Error(), "report_ref") {
		t.Fatalf("错误应点名 report_ref，实际 %v", err)
	}

	if _, err := report.BuildComparisonEvidence(
		"run-candidate-1", "run-baseline-1", "sha256:base", "sha256:spec",
		"sha256:candidate-version", "sha256:baseline-version",
		"analytics://shadow-reports/reg-1", "whatever"); err == nil {
		t.Fatal("basis 词表外必须拒绝")
	}

	// B4：版本绑定缺一不可 —— 拿不到策略身份版本就别构造载荷，别用 run 指纹顶替。
	if _, err := report.BuildComparisonEvidence(
		"run-candidate-1", "run-baseline-1", "sha256:base", "sha256:spec",
		"", "sha256:baseline-version",
		"analytics://shadow-reports/reg-1", ShadowEvidenceBasisOutOfSample); err == nil {
		t.Fatal("缺候选版本哈希必须拒绝")
	} else if !strings.Contains(err.Error(), "candidate_version_hash") {
		t.Fatalf("错误应点名 candidate_version_hash，实际 %v", err)
	}
}
