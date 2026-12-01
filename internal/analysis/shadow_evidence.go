package analysis

// B1（2026-12-01）· 影子对照结论的证据载荷。
//
// 背景：`ShadowDeltaReport` 一直只作为函数返回值存在，没有任何仓能把它落进证据账本；
// orchestration 的 `kind=shadow` 只记「排过影子」，答不出「比完了吗、几条指标、几条没过」。
// 本文件把报告折成 `kind=shadow_comparison` 的载荷（键与 orchestration 的校验一一对应），
// 由生产者 POST 到 orchestration 入账。
//
// 三条纪律：
//  1. 报告坐标必须是可寻址 URI（`scheme://...`），不接受裸字符串；
//  2. `report_hash` 是报告 canonical JSON 的 sha256 —— 坐标说「在哪」，hash 说「是哪一份」；
//  3. `complete=false` 的报告**不得**构造成证据：调用方应先修数据再入账，
//     而不是把半成品丢给闸门去猜。

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
)

// 影子对照的证据口径。与 strategy / core 的 `basis` 词表一致。
const (
	// ShadowEvidenceBasisOutOfSample 是样本外对照（默认用法）。
	ShadowEvidenceBasisOutOfSample = "out_of_sample"
	// ShadowEvidenceBasisInSample 是样本内对照：可入账，但闸门不得据此晋级。
	ShadowEvidenceBasisInSample = "in_sample"
)

// ShadowComparisonEvidence 是 `kind=shadow_comparison` 的载荷。
type ShadowComparisonEvidence struct {
	CandidateRunID      string `json:"candidate_run_id"`
	BaselineRunID       string `json:"baseline_run_id"`
	BaselineRunSpecHash string `json:"baseline_run_spec_hash"`
	ShadowSpecHash      string `json:"shadow_spec_hash"`
	ReportRef           string `json:"report_ref"`
	ReportHash          string `json:"report_hash"`
	Basis               string `json:"basis"`
	Complete            bool   `json:"complete"`
	MetricsTotal        int    `json:"metrics_total"`
	MetricsFailed       int    `json:"metrics_failed"`
}

// MetricsTotal 返回参与判定的指标条数：主指标 1 条 + 全部约束。
func (r ShadowDeltaReport) MetricsTotal() int { return 1 + len(r.Constraints) }

// MetricsFailed 返回未达标的指标条数（主指标按 direction 判，约束逐条判）。
//
// 它不来自 `ConstraintsOK` 这个聚合布尔：闸门要的是「几条没过」，
// 聚合布尔只能回答「有没有没过」，无法区分 1 条与全部。
func (r ShadowDeltaReport) MetricsFailed() int {
	failed := 0
	if !improves(r.Primary.Direction, r.Primary.Delta) {
		failed++
	}
	for _, constraint := range r.Constraints {
		if !improves(constraint.Direction, constraint.Delta) {
			failed++
		}
	}
	return failed
}

// BuildComparisonEvidence 把报告折成可入账的载荷。
//
// 参数：候选 run / 基线 run / 基线 run_spec 指纹 / 口径锁指纹 / 报告坐标 / 对照口径。
// 返回值直接 `json.Marshal` 后 POST 到 orchestration 的
// `POST /api/runs/jobs/{id}/shadow-comparison` 即可。
func (r ShadowDeltaReport) BuildComparisonEvidence(
	candidateRunID, baselineRunID, baselineRunSpecHash, shadowSpecHash, reportRef, basis string,
) (ShadowComparisonEvidence, error) {
	if !r.Complete {
		return ShadowComparisonEvidence{}, fmt.Errorf("shadow: 报告不完整（%s），不得构造成证据入账", strings.TrimSpace(r.Note))
	}
	if strings.TrimSpace(reportRef) == "" || !strings.Contains(reportRef, "://") {
		return ShadowComparisonEvidence{}, fmt.Errorf("shadow: report_ref 必须是可寻址坐标（scheme://...），实际 %q", reportRef)
	}
	if basis != ShadowEvidenceBasisOutOfSample && basis != ShadowEvidenceBasisInSample {
		return ShadowComparisonEvidence{}, fmt.Errorf("shadow: basis 只能是 %s 或 %s，实际 %q",
			ShadowEvidenceBasisOutOfSample, ShadowEvidenceBasisInSample, basis)
	}
	raw, err := json.Marshal(r)
	if err != nil {
		return ShadowComparisonEvidence{}, fmt.Errorf("shadow: marshal report: %w", err)
	}
	sum := sha256.Sum256(raw)
	return ShadowComparisonEvidence{
		CandidateRunID:      strings.TrimSpace(candidateRunID),
		BaselineRunID:       strings.TrimSpace(baselineRunID),
		BaselineRunSpecHash: strings.TrimSpace(baselineRunSpecHash),
		ShadowSpecHash:      strings.TrimSpace(shadowSpecHash),
		ReportRef:           strings.TrimSpace(reportRef),
		// 小写十六进制：与仓储里其它证据指纹的写法一致（可直接比对）。
		ReportHash:    hex.EncodeToString(sum[:]),
		Basis:         basis,
		Complete:      r.Complete,
		MetricsTotal:  r.MetricsTotal(),
		MetricsFailed: r.MetricsFailed(),
	}, nil
}
