package analysis

// B1（2026-12-01）· 影子对照结论的证据载荷。
//
// 背景：`ShadowDeltaReport` 一直只作为函数返回值存在，没有任何仓能把它落进证据账本；
// orchestration 的 `kind=shadow` 只记「排过影子」，答不出「比完了吗、几条指标、几条没过」。
// 本文件把报告折成 `kind=shadow_comparison` 的载荷，由生产者 POST 到 orchestration 入账。
//
// B2（2026-12-01）起载荷形状与校验归 `tellurion-contracts/evidence`：本仓只负责**算**
// （条数、指纹、口径）与构造，键名与阈值不再在本仓另写一份 —— 此前 analytics 与 orch
// 各有一份「哪个字段必填」，改一边另一边不会红（ADR 0007 否决方案 A 的理由）。
//
// 三条纪律：
//  1. 报告坐标必须是可寻址 URI（`scheme://...`），不接受裸字符串（由契约 `Validate` 判）；
//  2. `report_hash` 是报告 canonical JSON 的 sha256 —— 坐标说「在哪」，hash 说「是哪一份」；
//  3. `complete=false` 的报告**不得**构造成证据：调用方应先修数据再入账，
//     而不是把半成品丢给闸门去猜。

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/ruoxizhnya/tellurion-contracts/evidence"
)

// 影子对照的证据口径。取值与词表本身都在契约里，这里只保留本仓的既有名字
// （调用方按 analytics 的常量编码，不必知道它是契约别名的实现细节）。
const (
	// ShadowEvidenceBasisOutOfSample 是样本外对照（默认用法）。
	ShadowEvidenceBasisOutOfSample = evidence.BasisOutOfSample
	// ShadowEvidenceBasisInSample 是样本内对照：可入账，但闸门不得据此晋级。
	ShadowEvidenceBasisInSample = evidence.BasisInSample
)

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
// 参数：候选 run / 基线 run / 基线 run_spec 指纹 / 口径锁指纹 / 候选与基线的**策略身份**
// 版本 / 报告坐标 / 对照口径。
// 返回值直接 `json.Marshal` 后 POST 到 orchestration 的
// `POST /api/runs/jobs/{id}/shadow-comparison` 即可。
//
// 两个版本哈希是 B4 起的必填项：闸门要拿「对照双方各是哪一版策略」去和登记身份比对，
// run id / run_spec 指纹答不了（同一版策略可以有多条 run）。调用方拿不到就别构造载荷 ——
// 契约会拒，别用空串或 run 指纹顶替。
//
// 返回前跑一遍契约校验：生产者自己能挡住的半成品，不要留给入账口去拒。
func (r ShadowDeltaReport) BuildComparisonEvidence(
	candidateRunID, baselineRunID, baselineRunSpecHash, shadowSpecHash,
	candidateVersionHash, baselineVersionHash, reportRef, basis string,
) (evidence.ShadowComparisonPayload, error) {
	if !r.Complete {
		return evidence.ShadowComparisonPayload{}, fmt.Errorf("shadow: 报告不完整（%s），不得构造成证据入账", strings.TrimSpace(r.Note))
	}
	raw, err := json.Marshal(r)
	if err != nil {
		return evidence.ShadowComparisonPayload{}, fmt.Errorf("shadow: marshal report: %w", err)
	}
	sum := sha256.Sum256(raw)
	payload := evidence.ShadowComparisonPayload{
		CandidateRunID:       strings.TrimSpace(candidateRunID),
		BaselineRunID:        strings.TrimSpace(baselineRunID),
		BaselineRunSpecHash:  strings.TrimSpace(baselineRunSpecHash),
		ShadowSpecHash:       strings.TrimSpace(shadowSpecHash),
		CandidateVersionHash: strings.TrimSpace(candidateVersionHash),
		BaselineVersionHash:  strings.TrimSpace(baselineVersionHash),
		ReportRef:            strings.TrimSpace(reportRef),
		// 小写十六进制：与仓储里其它证据指纹的写法一致（可直接比对）。
		ReportHash:    hex.EncodeToString(sum[:]),
		Basis:         basis,
		Complete:      r.Complete,
		MetricsTotal:  r.MetricsTotal(),
		MetricsFailed: r.MetricsFailed(),
	}
	if err := payload.Validate(payload.CandidateRunID); err != nil {
		return evidence.ShadowComparisonPayload{}, fmt.Errorf("shadow: 证据载荷不合格：%v", err)
	}
	return payload, nil
}
