package analysis

// V3.0 M3c · T14：再验证触发证据的**内容寻址只读报告**（本仓台账
// `ANA-V3-M3C-REVALIDATION-REPORT`；设计
// `tellurion-docs:docs/design/v3-0-m3-implementation-design.md` §4.3 / §5 / §6 /
// §8.4 / §9.3 T14；裁决 D-5 / D-7）。
//
// 边界（改这里之前先读）：
//   - **形状归 contracts**：一次触发直接用 `lifecycle.Trigger`（八类 kind / 三态
//     state / 观测源 / 指纹），本文件不复制一份 parallel 形状，也不重算
//     `trigger_hash`——逐条调契约 `Validate` 复核（伪造 / 形状错一律拒，不纠正）；
//   - **只陈述观测事实**：报告**不含**「是否退役 / 是否该暂停」的结论字段。触发只产
//     事件，不产生状态迁移（设计 §4.3 规则 6 / D-5）；退役裁决归 strategy T12，
//     触发评估归 orchestration T13；
//   - **`unavailable` 原样保留**：`state` / `reason` / `source_ref` / `observed_at` /
//     `trigger_hash` 一律照抄，**不得**折算成 `not_fired`，也不得裁剪 reason（设计
//     §8.4：「读不到触发源不得当 not_fired」）；
//   - **零 DDL / 零写回**：落既有 `analysis.reports`（与 M3a `dual_run_diff_report.go`、
//     M3b `actual_vs_expected_report.go` 同型），不建表、不碰上游任何 schema、不写
//     `strategy.*`；
//   - **不出网**：报告输入就是调用方给的 triggers，本仓不消费 orchestration 的 HTTP。
//
// 强制规则（fail-closed，全部在 Build 里机械执行）：
//  1. `definition_hash` 64 位小写 hex、`generated_at` 规范 UTC 秒（`Z`，不带小数位）、
//     `triggers` ≥1 条；
//  2. 逐条 `lifecycle.Trigger.Validate()`：八类 kind / 三态 state / `source_ref` 可寻址 /
//     时刻规范 / `unavailable` 必带 reason / `trigger_hash` 复算一致；
//  3. 每条触发的 `definition_hash` 必须等于报告主体（一份报告只讲一条策略定义）；
//  4. 同一个 `trigger_hash` 不得出现两次（同一观测只算一条，重复即拒）。
//
// 报告坐标（沿用既有内容寻址族）：
//
//	report_ref  = analysis://revalidation-reports/<report_id>
//	report_hash = 报告体的 canonical sha256（`hashJSON`，与 M3a / M3b / M2 T6a / WFA 同口径）
//
// `report_id` 的 `run_id` 参数取 **`definition_hash`**：本报告的主体是策略定义（与
// orchestration `run_evidence` 的 `subject_kind='definition'` 同一主体），不是某条回测 run。
//
// 报告体含**触发原文 + 汇总**：只存汇总不存输入，回读时无法复算，等于把「观测事实」
// 降级成断言。`report_ref` / `report_hash` 不进报告体（`report_hash` 写进体里即自指）。

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/ruoxizhnya/tellurion-contracts/lifecycle"
)

const (
	// RevalidationReportCaliber 是报告体形状的口径版本（改报告体形状 ⇒ 升版本 + 改文档）。
	RevalidationReportCaliber = "revalidation_trigger.v1"
	// revalidationReportRefScheme 与 WFA / dual-run-diff / actual-vs-expected 报告出口
	// 同一族：`analysis://<类型>-reports/`，后面拼 report_id。
	revalidationReportRefScheme = "analysis://revalidation-reports/"

	// revalidationGeneratedAtLayout 是生成时刻形状（UTC 秒、`Z` 结尾，设计 §5）。
	revalidationGeneratedAtLayout = "2006-01-02T15:04:05Z"
)

// revalidationKindOrder 是八类触发的冻结顺序（设计 §4.3 的书写顺序：snapshot_changed /
// label_changed / definition_changed / execution_semantics_changed / drift_detected /
// cost_capacity_invalid / dependency_upgraded / dormant_restart）。
//
// 它同时是①报告规范化排序的第二关键字（同一 `observed_at` 内按此序）、②汇总 `kinds[]`
// 的输出顺序、③`fired_kinds[]` 的顺序。**不改变契约闭集**：八类就是契约那八类。
var revalidationKindOrder = []lifecycle.TriggerKind{
	lifecycle.TriggerSnapshotChanged,
	lifecycle.TriggerLabelChanged,
	lifecycle.TriggerDefinitionChanged,
	lifecycle.TriggerExecutionSemanticsChanged,
	lifecycle.TriggerDriftDetected,
	lifecycle.TriggerCostCapacityInvalid,
	lifecycle.TriggerDependencyUpgraded,
	lifecycle.TriggerDormantRestart,
}

// RevalidationReportInput 是再验证触发证据报告的请求形状。
//
// `triggers` 直接用契约的 `lifecycle.Trigger`（本仓不另写一份镜像）；`generated_by` /
// `generated_at` 是报告生成元数据，属于输入（不同时刻的两份报告是两份报告，不复用同一身份）。
// 触发形状没有 `to` 字段（设计 §4.3 规则 6），所以请求里带 `to` 会被严格解码拒掉。
type RevalidationReportInput struct {
	DefinitionHash string              `json:"definition_hash"`
	GeneratedBy    string              `json:"generated_by"`
	GeneratedAt    string              `json:"generated_at"`
	Triggers       []lifecycle.Trigger `json:"triggers"`
}

// RevalidationKindCount 是某一类触发的三态计数（按八类冻结顺序输出）。
type RevalidationKindCount struct {
	Kind        lifecycle.TriggerKind `json:"kind"`
	Fired       int                   `json:"fired"`
	NotFired    int                   `json:"not_fired"`
	Unavailable int                   `json:"unavailable"`
}

// RevalidationSummary 是报告汇总：总计数 / 逐类计数 / 命中的类别。
//
// `fired_kinds` 只回答「哪几类判据命中了」，**不是**退役建议：命中也只是观测事实
// （设计 §8.4 第一行）。
type RevalidationSummary struct {
	TriggerCount int                     `json:"trigger_count"`
	Fired        int                     `json:"fired"`
	NotFired     int                     `json:"not_fired"`
	Unavailable  int                     `json:"unavailable"`
	Kinds        []RevalidationKindCount `json:"kinds"`
	FiredKinds   []lifecycle.TriggerKind `json:"fired_kinds"`
}

// RevalidationPayload 是报告体：**输入坐标 + 触发原文 + 汇总**。
type RevalidationPayload struct {
	DefinitionHash string              `json:"definition_hash"`
	GeneratedBy    string              `json:"generated_by"`
	GeneratedAt    string              `json:"generated_at"`
	Caliber        string              `json:"caliber"`
	Triggers       []lifecycle.Trigger `json:"triggers"`
	Summary        RevalidationSummary `json:"summary"`
}

// RevalidationSubmission 是持久化回执：已存报告 + 内容坐标。
type RevalidationSubmission struct {
	Report     Report
	ReportRef  string
	ReportHash string
}

// RevalidationReportView 是按 `report_ref` 只读回读的结果。
type RevalidationReportView struct {
	Report     Report
	ReportRef  string
	ReportHash string
}

// RevalidationReportRef 由 report_id 派生报告指针。
func RevalidationReportRef(reportID string) string {
	return revalidationReportRefScheme + reportID
}

// RevalidationReportIDFromRef 校验并解出 `report_ref` 里的 report_id。
//
// 只认本报告的 scheme：别的报告族的 ref 一律拒——把
// `analysis://actual-vs-expected-reports/x` 当成本报告回读，会让调用方以为拿到了
// 再验证证据。
func RevalidationReportIDFromRef(reportRef string) (string, error) {
	ref := strings.TrimSpace(reportRef)
	if !strings.HasPrefix(ref, revalidationReportRefScheme) {
		return "", invalidf("report_ref %q does not start with %q", reportRef, revalidationReportRefScheme)
	}
	id := strings.TrimPrefix(ref, revalidationReportRefScheme)
	if id == "" || strings.Contains(id, "/") {
		return "", invalidf("report_ref %q has no single report_id tail", reportRef)
	}
	return id, nil
}

// BuildRevalidationReport 校验输入、规范化顺序并组装报告体（纯函数，确定性）。
//
// 不判判据算得对不对（八类可观测源与阈值归 orchestration T13）：本函数只复核每条触发
// 的自洽性（契约 `Validate`）并按八类冻结顺序汇总。**不派生退役结论**。
func BuildRevalidationReport(in RevalidationReportInput) (RevalidationPayload, error) {
	if err := validateRevalidationInput(in); err != nil {
		return RevalidationPayload{}, err
	}

	// 复制后排序：不改调用方切片，同一份内容换书写顺序不产生第二个 `report_hash`。
	triggers := make([]lifecycle.Trigger, len(in.Triggers))
	copy(triggers, in.Triggers)
	rank := revalidationKindRank()
	sort.Slice(triggers, func(i, j int) bool {
		// `observed_at` 是规范 RFC3339 UTC 秒（`Z` 结尾）⇒ 字典序即时刻序。
		if triggers[i].ObservedAt != triggers[j].ObservedAt {
			return triggers[i].ObservedAt < triggers[j].ObservedAt
		}
		if rank[triggers[i].Kind] != rank[triggers[j].Kind] {
			return rank[triggers[i].Kind] < rank[triggers[j].Kind]
		}
		return triggers[i].TriggerID < triggers[j].TriggerID
	})

	return RevalidationPayload{
		DefinitionHash: in.DefinitionHash,
		GeneratedBy:    in.GeneratedBy,
		GeneratedAt:    in.GeneratedAt,
		Caliber:        RevalidationReportCaliber,
		Triggers:       triggers,
		Summary:        summarizeRevalidation(triggers),
	}, nil
}

// revalidationKindRank 把八类冻结顺序渲染成排序权重（不在闭集内的 kind 落到 len，
// 但那样的输入在 `Validate` 阶段已经被拒）。
func revalidationKindRank() map[lifecycle.TriggerKind]int {
	rank := make(map[lifecycle.TriggerKind]int, len(revalidationKindOrder))
	for i, kind := range revalidationKindOrder {
		rank[kind] = i
	}
	return rank
}

// summarizeRevalidation 按八类冻结顺序统计三态计数，并给出命中的类别。
//
// `unavailable` 单独计数、**不**并入 `not_fired`：读不到与确实没命中是两件事。
func summarizeRevalidation(triggers []lifecycle.Trigger) RevalidationSummary {
	counters := make(map[lifecycle.TriggerKind]*RevalidationKindCount, len(revalidationKindOrder))
	for _, kind := range revalidationKindOrder {
		counters[kind] = &RevalidationKindCount{Kind: kind}
	}

	summary := RevalidationSummary{
		TriggerCount: len(triggers),
		Kinds:        make([]RevalidationKindCount, 0, len(revalidationKindOrder)),
		FiredKinds:   []lifecycle.TriggerKind{},
	}
	for _, trigger := range triggers {
		counter := counters[trigger.Kind]
		switch trigger.State {
		case lifecycle.TriggerFired:
			summary.Fired++
			if counter != nil {
				counter.Fired++
			}
		case lifecycle.TriggerNotFired:
			summary.NotFired++
			if counter != nil {
				counter.NotFired++
			}
		case lifecycle.TriggerUnavailable:
			summary.Unavailable++
			if counter != nil {
				counter.Unavailable++
			}
		}
	}

	for _, kind := range revalidationKindOrder {
		counter := *counters[kind]
		summary.Kinds = append(summary.Kinds, counter)
		if counter.Fired > 0 {
			summary.FiredKinds = append(summary.FiredKinds, kind)
		}
	}
	return summary
}

// validateRevalidationInput 是 fail-closed 的输入校验（主体 → 元数据 → 逐条触发）。
func validateRevalidationInput(in RevalidationReportInput) error {
	if err := requireLowerHex("definition_hash", in.DefinitionHash, 64); err != nil {
		return err
	}
	if strings.TrimSpace(in.GeneratedBy) == "" {
		return invalidf("generated_by is required（报告必须点名生成人 / agent 身份）")
	}
	// `time.Parse` 对「秒后带小数」是宽容的（布局没写小数位也接受）；设计 §5 要求
	// UTC 秒、不带到毫秒，因此再核一次「按同一布局规范化后与原串相等」。
	generatedAt, err := time.Parse(revalidationGeneratedAtLayout, in.GeneratedAt)
	if err != nil || in.GeneratedAt != generatedAt.Format(revalidationGeneratedAtLayout) {
		return invalidf("generated_at %q must be UTC seconds ending in Z (2006-01-02T15:04:05Z, no sub-second digits)", in.GeneratedAt)
	}

	if len(in.Triggers) == 0 {
		return invalidf("triggers is empty（再验证报告至少要有一条触发观测）")
	}
	seen := make(map[string]bool, len(in.Triggers))
	for i, trigger := range in.Triggers {
		// 契约校验：八类 kind / 三态 state / `source_ref` 可寻址 / 时刻规范 /
		// `unavailable` 必带 reason / `trigger_hash` 复算。上游伪造或形状错都在这里被拒。
		if err := trigger.Validate(); err != nil {
			return invalidf("triggers[%d]: %v", i, err)
		}
		if trigger.DefinitionHash != in.DefinitionHash {
			return invalidf("triggers[%d].definition_hash %q does not match report definition_hash %q",
				i, trigger.DefinitionHash, in.DefinitionHash)
		}
		if seen[trigger.TriggerHash] {
			return invalidf("triggers[%d].trigger_hash %s appears twice（同一观测只算一条）",
				i, trigger.TriggerHash)
		}
		seen[trigger.TriggerHash] = true
	}
	return nil
}

// RevalidationReportHash 计算报告体的规范化指纹（结构体 canonical 再哈希）。
func RevalidationReportHash(payload RevalidationPayload) (string, error) {
	return hashJSON(payload)
}

// RevalidationReportHashFromBody 对**已存报告体**做同一口径的指纹。
//
// 反解回 `RevalidationPayload` 再哈希：JSONB 的键序 / 空白差异被结构体重新规范化
// 掉，重放与首次写入必然同值。
func RevalidationReportHashFromBody(body json.RawMessage) (string, error) {
	var payload RevalidationPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		return "", fmt.Errorf("revalidation report body is not decodable: %w", err)
	}
	return RevalidationReportHash(payload)
}

// revalidationParamsHash 派生请求侧幂等键成分：主体 + 生成元数据 + 口径。
func revalidationParamsHash(payload RevalidationPayload) (string, error) {
	return hashJSON(struct {
		DefinitionHash string `json:"definition_hash"`
		GeneratedBy    string `json:"generated_by"`
		GeneratedAt    string `json:"generated_at"`
		Caliber        string `json:"caliber"`
	}{
		DefinitionHash: payload.DefinitionHash,
		GeneratedBy:    payload.GeneratedBy,
		GeneratedAt:    payload.GeneratedAt,
		Caliber:        payload.Caliber,
	})
}

// revalidationInputHash 派生「被汇总的事实」的指纹：规范化后的触发原文。
//
// 用**规范化后**的载荷（不是原始输入）：同一份内容换书写顺序不应产生第二份报告。
func revalidationInputHash(payload RevalidationPayload) (string, error) {
	return hashJSON(struct {
		Triggers []lifecycle.Trigger `json:"triggers"`
	}{Triggers: payload.Triggers})
}

// RevalidationReport 把再验证触发证据持久化成内容寻址报告（V3.0 M3c T14）。
//
// 同步、确定性、幂等：同输入第二次调用返回**已存的**同一份报告（同 report_id、
// 同 report_ref、同 report_hash），不重算、不再落行。
func (s *Service) RevalidationReport(ctx context.Context, in RevalidationReportInput) (RevalidationSubmission, error) {
	payload, err := BuildRevalidationReport(in)
	if err != nil {
		return RevalidationSubmission{}, err
	}
	paramsHash, err := revalidationParamsHash(payload)
	if err != nil {
		return RevalidationSubmission{}, err
	}
	inputHash, err := revalidationInputHash(payload)
	if err != nil {
		return RevalidationSubmission{}, err
	}
	if rep, ok, err := s.replay(ctx, payload.DefinitionHash, TypeRevalidationTrigger, paramsHash, inputHash, nil); err != nil {
		return RevalidationSubmission{}, err
	} else if ok {
		return revalidationSubmission(rep)
	}
	rep, err := s.finishSync(ctx, payload.DefinitionHash, TypeRevalidationTrigger, paramsHash, inputHash, nil, payload)
	if err != nil {
		return RevalidationSubmission{}, err
	}
	return revalidationSubmission(rep)
}

// revalidationSubmission 从已存报告派生回执坐标（重放与首次共用同一段代码）。
func revalidationSubmission(rep Report) (RevalidationSubmission, error) {
	hash, err := RevalidationReportHashFromBody(rep.Body)
	if err != nil {
		return RevalidationSubmission{}, err
	}
	return RevalidationSubmission{
		Report:     rep,
		ReportRef:  RevalidationReportRef(rep.ReportID),
		ReportHash: hash,
	}, nil
}

// GetRevalidationReport 是只读回读：按 `report_ref` 取回报告，并复算 `report_hash`。
//
// `report_hash` 从**已存报告体**派生（不是另存的一份），所以回读路径与写入路径
// 不可能给出两种指纹。ref 指向别的报告族 / 别的不存在坐标 ⇒ 一律 `ErrReportNotFound`：
// 「你递来的 ref 在本族地址空间里没有对应报告」，不把拿错族当成一次成功解析。
func (s *Service) GetRevalidationReport(ctx context.Context, reportRef string) (RevalidationReportView, error) {
	id, err := RevalidationReportIDFromRef(reportRef)
	if err != nil {
		return RevalidationReportView{}, fmt.Errorf("%w: %s", ErrReportNotFound, reportRef)
	}
	rep, err := s.store.GetReport(ctx, id)
	if err != nil {
		if errors.Is(err, ErrReportNotFound) {
			return RevalidationReportView{}, fmt.Errorf("%w: %s", ErrReportNotFound, reportRef)
		}
		return RevalidationReportView{}, err
	}
	if rep.AnalysisType != TypeRevalidationTrigger {
		return RevalidationReportView{}, fmt.Errorf("%w: %s is a %s report, not %s",
			ErrReportNotFound, id, rep.AnalysisType, TypeRevalidationTrigger)
	}
	if rep.Status != ReportCompleted || len(rep.Body) == 0 {
		return RevalidationReportView{}, fmt.Errorf("%w: %s is %s", ErrReportNotReady, id, rep.Status)
	}
	hash, err := RevalidationReportHashFromBody(rep.Body)
	if err != nil {
		return RevalidationReportView{}, err
	}
	return RevalidationReportView{
		Report:     rep,
		ReportRef:  RevalidationReportRef(id),
		ReportHash: hash,
	}, nil
}
