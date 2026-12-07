package analysis

// V3.0 M2 · T6a：Batch/Event 差异归因的**报告持久化外壳**（设计 C-6：
// `batch_event_diff` 必须先持久化为内容寻址报告，bundle 只引用、不重算）。
//
// 边界（改这里之前先读）：
//   - **判定逻辑仍在 `batch_event_diff.go`**：本文件不改三态结论、不改四类闭集、
//     不改「未归因不得宣称一致」的判据，只把 `DiffInput` + `BatchEventDiff` +
//     `conclusion` 组装成报告载荷，落**既有** `analysis.reports`；
//   - **不建第二本账、零 DDL**：`report_id` 走既有 `ReportID`（run_id /
//     analysis_type / params_hash / input_hash / seed / metrics_version）派生，
//     `report_ref` / `report_hash` 与 WFA 报告出口同型（`analysis://<类型>-reports/`）；
//   - **不重算指标**：两侧 `Metrics` 是上游已算好的数，本仓只做差（差在 Build 里算）。
//
// 报告坐标：
//
//	report_ref  = analysis://batch-event-diff-reports/<report_id>
//	report_hash = 报告体的 canonical sha256（`hashJSON`，即结构体序列化再哈希）
//
// 为什么是「结构体再哈希」而不是「哈希落库字节」：`analysis.reports.body` 是 JSONB，
// 读写一轮会重排键序，直接哈希存储字节会让**同一份报告**在回读时算出另一个指纹。

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
)

const (
	// BatchEventDiffCaliber 是报告体形状的口径版本（改报告体形状 ⇒ 升版本 + 改文档）。
	BatchEventDiffCaliber = "batch_event_diff.v1"
	// batchEventDiffReportRefScheme 与 WFA 报告出口同一族：`analysis://<类型>-reports/`，
	// 后面直接拼 report_id（内容寻址；取内容用 GET /api/analysis/reports/{id}）。
	batchEventDiffReportRefScheme = "analysis://batch-event-diff-reports/"
)

// BatchEventDiffDelta 是报告体里的一条 delta（方向 batch - event）。
//
// 用 slice 而不是 map：报告体的字段序 / 元素序必须由代码固定，map 的序列化顺序
// 虽然按 key 排序但语义上仍是「无序集合」，报告指纹不该依赖容器实现的巧合。
type BatchEventDiffDelta struct {
	Metric string  `json:"metric"`
	Delta  float64 `json:"delta"`
}

// BatchEventDiffPayload 是 batch_event_diff 报告体：**输入 + 输出 + 结论**。
//
// 输入（definition_hash / batch_run_id / event_run_id / tolerance / batch / event /
// attributions）与输出（deltas / unattributed / conclusion）同体落库：只存结论不存
// 输入，回读时无法复算 delta，等于把「结论」降级成断言。
type BatchEventDiffPayload struct {
	DefinitionHash string                `json:"definition_hash"`
	BatchRunID     string                `json:"batch_run_id"`
	EventRunID     string                `json:"event_run_id"`
	Tolerance      float64               `json:"tolerance"`
	Batch          Metrics               `json:"batch"`
	Event          Metrics               `json:"event"`
	Deltas         []BatchEventDiffDelta `json:"deltas"`
	Attributions   []AttributionItem     `json:"attributions"`
	Unattributed   []string              `json:"unattributed"`
	Conclusion     DiffConclusion        `json:"conclusion"`
	Caliber        string                `json:"caliber"`
}

// BatchEventDiffSubmission 是持久化回执：已存报告 + 内容坐标。
//
// 坐标从**已存报告**派生（report_id 与 report_id 反向拼出的 ref、报告体再哈希的
// 指纹）：重放路径与首次路径共用同一段代码，不可能拼出两种 ref / hash。
type BatchEventDiffSubmission struct {
	Report     Report
	ReportRef  string
	ReportHash string
}

// BatchEventDiffReportRef 由 report_id 派生报告指针。
func BatchEventDiffReportRef(reportID string) string {
	return batchEventDiffReportRefScheme + reportID
}

// buildBatchEventDiffPayload 把「输入 + 读模型输出」折成报告体。
//
// `Deltas` 按键升序输出（`SortedDeltaKeys()`，不信 map 迭代序）；`Attributions` 用
// Build 已排序的副本（输入序不同但内容相同的请求 ⇒ 同一份报告体）。`Unattributed`
// 与 `Deltas` 恒非 nil：报告体里是 `[]` 而不是 `null`，既稳定又好读。
func buildBatchEventDiffPayload(in DiffInput, diff BatchEventDiff) BatchEventDiffPayload {
	deltas := make([]BatchEventDiffDelta, 0, len(diff.Deltas))
	for _, key := range diff.SortedDeltaKeys() {
		deltas = append(deltas, BatchEventDiffDelta{Metric: key, Delta: diff.Deltas[key]})
	}
	return BatchEventDiffPayload{
		DefinitionHash: diff.DefinitionHash,
		BatchRunID:     diff.BatchRunID,
		EventRunID:     diff.EventRunID,
		Tolerance:      in.Tolerance,
		Batch:          diff.Batch,
		Event:          diff.Event,
		Deltas:         deltas,
		Attributions:   append([]AttributionItem(nil), diff.Attribution...),
		Unattributed:   append([]string{}, diff.Unattributed...),
		Conclusion:     diff.Conclusion,
		Caliber:        BatchEventDiffCaliber,
	}
}

// validateBatchEventDiffPayload 是落库前的最后一道 fail-closed 校验。
//
// 它**不重判**结论（判定在 Build 里），只拒绝三种「结论与载荷自相矛盾」的形状：
// 结论越界、inconclusive 却没有未归因列表、有未归因却宣称一致。这三条正是
// 「未归因不得宣称一致」（01 §5.3 第 3 条）在持久化面上的机械版。
func validateBatchEventDiffPayload(payload BatchEventDiffPayload) error {
	switch payload.Conclusion {
	case DiffConsistent, DiffAttributed, DiffInconclusive:
	default:
		return invalidf("diff report: conclusion %q is not one of consistent/inconsistent_attributed/inconclusive",
			payload.Conclusion)
	}
	if payload.Conclusion == DiffInconclusive && len(payload.Unattributed) == 0 {
		return invalidf("diff report: inconclusive requires a non-empty unattributed list")
	}
	if payload.Conclusion != DiffInconclusive && len(payload.Unattributed) > 0 {
		return invalidf("diff report: conclusion %q contradicts unattributed %v",
			payload.Conclusion, payload.Unattributed)
	}
	return nil
}

// validateDiffMetricValues 拒非有限值（NaN / ±Inf）。
//
// 判定逻辑本身对 NaN 不做特殊处理（容差比较里 NaN 恒为假），但报告体要序列化成
// JSON —— `encoding/json` 直接拒 NaN，落库会变成 500。在这里拦成 400 才是「调用方
// 的输入有问题」，不是「服务坏了」。
func validateDiffMetricValues(in DiffInput) error {
	for _, side := range []struct {
		name  string
		value Metrics
	}{{"batch", in.Batch}, {"event", in.Event}} {
		for _, v := range []float64{
			side.value.TotalReturn, side.value.Sharpe, side.value.MaxDrawdown, side.value.TradeCount,
		} {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return invalidf("diff: %s metric value %v is not finite", side.name, v)
			}
		}
	}
	return nil
}

// batchEventDiffParamsHash 派生请求侧的幂等键成分：口径 + 两侧 run 之一的坐标 +
// 归因。`batch_run_id` 不进 params（它已经是 reports.run_id 列，重复进哈希只会让
// 同一次输入产生两条身份路径）。
func batchEventDiffParamsHash(payload BatchEventDiffPayload) (string, error) {
	return hashJSON(struct {
		DefinitionHash string            `json:"definition_hash"`
		EventRunID     string            `json:"event_run_id"`
		Tolerance      float64           `json:"tolerance"`
		Attributions   []AttributionItem `json:"attributions"`
		Caliber        string            `json:"caliber"`
	}{
		DefinitionHash: payload.DefinitionHash,
		EventRunID:     payload.EventRunID,
		Tolerance:      payload.Tolerance,
		Attributions:   payload.Attributions,
		Caliber:        payload.Caliber,
	})
}

// batchEventDiffInputHash 派生「被比较的数」的指纹：两侧指标值。
//
// 指标值是本报告真正比较的输入：同一个 (batch_run_id, event_run_id) 但上游改了口径
// （数变了）⇒ 新报告，而不是复用旧结论。
func batchEventDiffInputHash(payload BatchEventDiffPayload) (string, error) {
	return hashJSON(struct {
		Batch Metrics `json:"batch"`
		Event Metrics `json:"event"`
	}{Batch: payload.Batch, Event: payload.Event})
}

// BatchEventDiffReportHash 计算报告体的规范化指纹（结构体 canonical 再哈希）。
func BatchEventDiffReportHash(payload BatchEventDiffPayload) (string, error) {
	return hashJSON(payload)
}

// BatchEventDiffReportHashFromBody 对**已存报告体**做同一口径的指纹。
//
// 反解回 `BatchEventDiffPayload` 再哈希：JSONB 的键序 / 空白差异被结构体重新
// 规范化掉，重放与首次写入必然同值。
func BatchEventDiffReportHashFromBody(body json.RawMessage) (string, error) {
	var payload BatchEventDiffPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		return "", fmt.Errorf("batch_event_diff report body is not decodable: %w", err)
	}
	return BatchEventDiffReportHash(payload)
}

// BatchEventDiff 把 Batch/Event 差异归因持久化成内容寻址报告（V3.0 M2 C-6）。
//
// 同步、确定性、幂等：同输入第二次调用返回**已存的**同一份报告（同 report_id、
// 同 report_ref、同 report_hash），不重算判定、不再落行。
func (s *Service) BatchEventDiff(ctx context.Context, in DiffInput) (BatchEventDiffSubmission, error) {
	diff, err := BuildBatchEventDiff(in)
	if err != nil {
		return BatchEventDiffSubmission{}, err
	}
	if err := validateDiffMetricValues(in); err != nil {
		return BatchEventDiffSubmission{}, err
	}
	payload := buildBatchEventDiffPayload(in, diff)
	if err := validateBatchEventDiffPayload(payload); err != nil {
		return BatchEventDiffSubmission{}, err
	}
	paramsHash, err := batchEventDiffParamsHash(payload)
	if err != nil {
		return BatchEventDiffSubmission{}, err
	}
	inputHash, err := batchEventDiffInputHash(payload)
	if err != nil {
		return BatchEventDiffSubmission{}, err
	}
	if rep, ok, err := s.replay(ctx, payload.BatchRunID, TypeBatchEventDiff, paramsHash, inputHash, nil); err != nil {
		return BatchEventDiffSubmission{}, err
	} else if ok {
		return batchEventDiffSubmission(rep)
	}
	rep, err := s.finishSync(ctx, payload.BatchRunID, TypeBatchEventDiff, paramsHash, inputHash, nil, payload)
	if err != nil {
		return BatchEventDiffSubmission{}, err
	}
	return batchEventDiffSubmission(rep)
}

// batchEventDiffSubmission 从已存报告派生回执坐标。
func batchEventDiffSubmission(rep Report) (BatchEventDiffSubmission, error) {
	hash, err := BatchEventDiffReportHashFromBody(rep.Body)
	if err != nil {
		return BatchEventDiffSubmission{}, err
	}
	return BatchEventDiffSubmission{
		Report:     rep,
		ReportRef:  BatchEventDiffReportRef(rep.ReportID),
		ReportHash: hash,
	}, nil
}
