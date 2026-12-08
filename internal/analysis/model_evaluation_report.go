package analysis

// V3.0 M4 · T5：扣费后增量 / 漂移 / 归因的**内容寻址只读报告**
// （本仓台账 `ANA-V3-M4-INCREMENT-REPORT`；设计
// `tellurion-docs:docs/design/v3-0-m4-implementation-design.md` §2.1 / §5.4 / §7 / §9 /
// §10 T5 / §11 出口 1 与出口 3，裁决 D-3）。
//
// 边界（改这里之前先读）：
//   - **计算分工**（D-3）：扣费后净增量的**计算**归本仓（内容寻址报告）；core 只提供
//     确定性与实际指标（`total_return` + 报告坐标），orchestration 只做预注册 / 计数 /
//     落证据。本文件**不重算** core 的基线 / 实际指标（ADR-048），两侧数值一律原样渲染；
//   - **漂移只渲染**：core 的漂移结论以 `report_ref + report_hash` 坐标传进来，本文件
//     原样落进报告；core 判不了就如实 `unavailable`（+ 它给的理由），**不建第二套指标
//     实现**，也不把「判不了」折成「没有漂移」（设计 §9）；
//   - **评估结论用契约形状**：报告里的 `evaluation` 直接是 `model.ModelEvaluation`
//     （四值裁决 / 扣费后增量 / OOS 指标 / 派生 `content_hash`），逐字段 `Validate()`
//     复核；这样 orchestration T3 的 `run_evidence(kind=model_evaluation)` 与 strategy T2
//     的制品版本引用的是**同一份形状**，不必各写一套；
//   - **TCA / 归因复用既有实现**：给了逐笔分解（`tca_records`）就调 `BuildTCAReport`
//     （`tca.go`），归因走既有四类词表 `dualrun.Attribution` + 既有报告体
//     `AttributionPayload`（`attribution.go`），不新增第五类、不复制成本公式；
//   - **零新增 DDL / 零写回**：落既有 `analysis.reports`（与 M3a/M3b/M3c 同型），
//     只把 `analysis_type` 的 CHECK 白名单扩一个 `model_evaluation`（本单唯一 DDL 变更）；
//   - **不出网**：报告输入就是调用方给的指标 / 证据坐标，本仓不消费上游 HTTP。
//
// 强制规则（fail-closed，全部在 Build / validate 里机械执行）：
//  1. 两侧指标读不到 ⇒ 裁决只能是 `unavailable`，且**不带任何数值**（不折 0、不带 OOS 指标）；
//  2. 成本口径缺失 ⇒ 扣费后增量算不出 ⇒ `inconclusive`（不得 `passed`）；
//  3. **归因缺失 ⇒ `inconclusive`**（增量未归因不得宣称通过）；
//  4. 通过还要求样本外指标非空（与 `model.ModelEvaluation.Validate` 同口径）；
//  5. 增量 ≤ 0 ⇒ `failed`（合法结论，不是缺证据）。
//
// 报告坐标（沿用既有内容寻址族）：
//
//	report_ref  = analysis://model-evaluation-reports/<report_id>
//	report_hash = 报告体的 canonical sha256（`hashJSON`，与 M3a / M3b / M3c / M2 T6a / WFA 同口径）
//
// `report_id` 的 `run_id` 参数取 **`definition_hash`**：被评估的是绑在该策略定义上的
// 制品版本（与 `run_evidence.subject_kind='definition'`、strategy 的
// `lifecycle_transitions` 同一主体）；`artifact_hash` 进 `params_hash`。
//
// 报告体含**两侧指标原文 + 成本 / 增量 / 漂移 / 归因章节 + 契约评估结论**：只存结论不存
// 输入，回读时无法复算，等于把「结论」降级成断言。`report_ref` / `report_hash` 不进报告体
// （`report_hash` 写进体里即自指）。

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/ruoxizhnya/tellurion-contracts/dualrun"
	"github.com/ruoxizhnya/tellurion-contracts/model"
	"github.com/ruoxizhnya/tellurion-contracts/monitor"
)

const (
	// ModelEvaluationCaliber 是报告体形状的口径版本（改报告体形状 ⇒ 升版本 + 改文档）。
	ModelEvaluationCaliber = "model_evaluation.v1"
	// ModelEvaluationIncrementCaliber 是扣费后增量的计算口径
	// （`(model.total_return − baseline.total_return) − cost_bps/10000`；改公式 = 新口径）。
	ModelEvaluationIncrementCaliber = "net_of_cost_increment.model_minus_baseline.v1"
	// modelEvaluationReportRefScheme 与 WFA / dual-run-diff / actual-vs-expected /
	// revalidation 报告出口同一族：`analysis://<类型>-reports/`，后面拼 report_id。
	modelEvaluationReportRefScheme = "analysis://model-evaluation-reports/"

	// ModelEvaluationCostSourceTCA 表示成本来自既有 TCA 聚合（成交额加权总成本）。
	ModelEvaluationCostSourceTCA = "tca"
	// ModelEvaluationCostSourceExplicit 表示成本由调用方以 bps 显式给出。
	ModelEvaluationCostSourceExplicit = "explicit_cost_bps"

	// modelEvaluationDateLayout 是窗口日期形状（`YYYY-MM-DD`）。
	modelEvaluationDateLayout = "2006-01-02"
	// modelEvaluationGeneratedAtLayout 是生成时刻形状（UTC 秒、`Z` 结尾，设计 §5）。
	modelEvaluationGeneratedAtLayout = "2006-01-02T15:04:05Z"
	// modelEvaluationCostDivisor 把成本 bps 折成收益率（1 bp = 0.0001）。
	modelEvaluationCostDivisor = 10000.0
)

// ModelEvaluationEvidence 是一条可寻址证据坐标（`report_ref` + 内容指纹）。
//
// 要么整条给（ref 带 `://`、hash 64 位小写 hex），要么整条 nil：只给 ref 不给 hash
// 等于引用一份无法复核的证据。
type ModelEvaluationEvidence struct {
	ReportRef  string `json:"report_ref"`
	ReportHash string `json:"report_hash"`
}

// ModelEvaluationMetrics 是 core 已算好的一侧指标（本仓只渲染，不重算）。
//
// `total_return` 与 `oos_metrics` 都是 core 的产物：本文件不做任何指标计算（ADR-048），
// 只把「哪一侧、哪份报告、什么值」如实落进报告。
type ModelEvaluationMetrics struct {
	ReportRef   string            `json:"report_ref"`
	ReportHash  string            `json:"report_hash"`
	TotalReturn float64           `json:"total_return"`
	OOSMetrics  []model.OOSMetric `json:"oos_metrics,omitempty"`
}

// ModelEvaluationDrift 是漂移章节的输入：要么给 core 的计算坐标，要么如实说 core 判不了。
//
// 两个分支互斥：给了 `unavailable_reason` 就不能同时给坐标（否则「读不到」与「有结论」
// 会同时成立）；只给 `report_ref` 不给 `report_hash` 一律拒（无法复核的证据不算证据）。
type ModelEvaluationDrift struct {
	ReportRef         string `json:"report_ref,omitempty"`
	ReportHash        string `json:"report_hash,omitempty"`
	UnavailableReason string `json:"unavailable_reason,omitempty"`
}

// ModelEvaluationAttribution 是归因章节输入（复用既有词表与报告体，不新增第五类）。
//
// 三部分都可选，但至少给一样才算「有归因覆盖」：`attributed_to`（四类闭集）/
// `payload`（既有 `AttributionPayload`，原样透传、不重算贡献）/ `evidence`（坐标）。
type ModelEvaluationAttribution struct {
	AttributedTo []dualrun.Attribution    `json:"attributed_to"`
	Payload      *AttributionPayload      `json:"payload,omitempty"`
	Evidence     *ModelEvaluationEvidence `json:"evidence,omitempty"`
}

// ModelEvaluationInput 是模型评估报告（增量 / 漂移 / 归因）的请求形状。
//
// `eval_id` / `artifact_hash` / `baseline_ref` / `protocol_ref` 共同构成评估身份：
// 没有预注册协议坐标与基线坐标，评估不得成文（设计 §5.4 规则 1、§8.2 前置）。
type ModelEvaluationInput struct {
	EvalID         string `json:"eval_id"`
	ArtifactHash   string `json:"artifact_hash"`
	DefinitionHash string `json:"definition_hash"`
	BaselineRef    string `json:"baseline_ref"`
	ProtocolRef    string `json:"protocol_ref"`
	WindowStart    string `json:"window_start"`
	WindowEnd      string `json:"window_end"`
	GeneratedBy    string `json:"generated_by"`
	GeneratedAt    string `json:"generated_at"`

	// Baseline / Model 是 core 已算好的两侧指标（可 nil：nil = 读不到 ⇒ unavailable）。
	Baseline *ModelEvaluationMetrics `json:"baseline_metrics"`
	Model    *ModelEvaluationMetrics `json:"model_metrics"`

	// 成本口径二选一：逐笔分解（走既有 TCA）或显式 bps（+ 可选证据）。
	TCARecords   []TCARecord              `json:"tca_records,omitempty"`
	TCAEvidence  *ModelEvaluationEvidence `json:"tca_evidence,omitempty"`
	CostBps      *float64                 `json:"cost_bps,omitempty"`
	CostEvidence *ModelEvaluationEvidence `json:"cost_evidence,omitempty"`

	Drift       *ModelEvaluationDrift       `json:"drift,omitempty"`
	Attribution *ModelEvaluationAttribution `json:"attribution,omitempty"`
}

// ModelEvaluationMetricsSection 是报告里一侧指标的章节：`unavailable` 时 `total_return`
// 必为 nil（形状上就不带数值），`reason` 必填。
type ModelEvaluationMetricsSection struct {
	Status      monitor.DimensionStatus  `json:"status"`
	Reason      string                   `json:"reason,omitempty"`
	TotalReturn *float64                 `json:"total_return,omitempty"`
	OOSMetrics  []model.OOSMetric        `json:"oos_metrics,omitempty"`
	Evidence    *ModelEvaluationEvidence `json:"evidence,omitempty"`
}

// ModelEvaluationCostSection 是成本章节：`total_bps` 是扣掉的成本口径（成交额加权），
// `fee_bps` 只在走 TCA 时单列（「扣费」与「扣总成本」两件事分开可查）。
type ModelEvaluationCostSection struct {
	Status   monitor.DimensionStatus  `json:"status"`
	Reason   string                   `json:"reason,omitempty"`
	Source   string                   `json:"source,omitempty"`
	TotalBps *float64                 `json:"total_bps,omitempty"`
	FeeBps   *float64                 `json:"fee_bps,omitempty"`
	Usable   int                      `json:"usable,omitempty"`
	Evidence *ModelEvaluationEvidence `json:"evidence,omitempty"`
}

// ModelEvaluationIncrementSection 是增量章节：三个数值都可为 nil（缺输入时不给数）。
type ModelEvaluationIncrementSection struct {
	Caliber            string   `json:"caliber"`
	GrossIncrement     *float64 `json:"gross_increment,omitempty"`
	CostRate           *float64 `json:"cost_rate,omitempty"`
	NetOfCostIncrement *float64 `json:"net_of_cost_increment,omitempty"`
	Reason             string   `json:"reason,omitempty"`
}

// ModelEvaluationDriftSection 是漂移章节：只承载 core 的坐标或它的「判不了」。
type ModelEvaluationDriftSection struct {
	Status   monitor.DimensionStatus  `json:"status"`
	Reason   string                   `json:"reason,omitempty"`
	Evidence *ModelEvaluationEvidence `json:"evidence,omitempty"`
}

// ModelEvaluationAttributionSection 是归因章节：`attributed_to` 恒非 nil（空集写 `[]`）。
type ModelEvaluationAttributionSection struct {
	Status       monitor.DimensionStatus  `json:"status"`
	Reason       string                   `json:"reason,omitempty"`
	AttributedTo []dualrun.Attribution    `json:"attributed_to"`
	Payload      *AttributionPayload      `json:"payload,omitempty"`
	Evidence     *ModelEvaluationEvidence `json:"evidence,omitempty"`
}

// ModelEvaluationSummary 是报告汇总：两侧指标 / 成本 / 增量 / 漂移 / 归因五个章节。
type ModelEvaluationSummary struct {
	Baseline    ModelEvaluationMetricsSection     `json:"baseline"`
	Model       ModelEvaluationMetricsSection     `json:"model"`
	Cost        ModelEvaluationCostSection        `json:"cost"`
	Increment   ModelEvaluationIncrementSection   `json:"increment"`
	Drift       ModelEvaluationDriftSection       `json:"drift"`
	Attribution ModelEvaluationAttributionSection `json:"attribution"`
}

// ModelEvaluationPayload 是报告体：**输入坐标 + 契约评估结论 + 五个章节**。
type ModelEvaluationPayload struct {
	EvalID         string                 `json:"eval_id"`
	ArtifactHash   string                 `json:"artifact_hash"`
	DefinitionHash string                 `json:"definition_hash"`
	BaselineRef    string                 `json:"baseline_ref"`
	ProtocolRef    string                 `json:"protocol_ref"`
	WindowStart    string                 `json:"window_start"`
	WindowEnd      string                 `json:"window_end"`
	GeneratedBy    string                 `json:"generated_by"`
	GeneratedAt    string                 `json:"generated_at"`
	Caliber        string                 `json:"caliber"`
	Evaluation     model.ModelEvaluation  `json:"evaluation"`
	Summary        ModelEvaluationSummary `json:"summary"`
}

// ModelEvaluationSubmission 是持久化回执：已存报告 + 内容坐标。
type ModelEvaluationSubmission struct {
	Report     Report
	ReportRef  string
	ReportHash string
}

// ModelEvaluationReportView 是按 `report_ref` 只读回读的结果。
type ModelEvaluationReportView struct {
	Report     Report
	ReportRef  string
	ReportHash string
}

// ModelEvaluationReportRef 由 report_id 派生报告指针。
func ModelEvaluationReportRef(reportID string) string {
	return modelEvaluationReportRefScheme + reportID
}

// ModelEvaluationReportIDFromRef 校验并解出 `report_ref` 里的 report_id。
//
// 只认本报告的 scheme：别的报告族的 ref 一律拒——把
// `analysis://actual-vs-expected-reports/x` 当成本报告回读，会让调用方以为拿到了模型评估证据。
func ModelEvaluationReportIDFromRef(reportRef string) (string, error) {
	ref := strings.TrimSpace(reportRef)
	if !strings.HasPrefix(ref, modelEvaluationReportRefScheme) {
		return "", invalidf("report_ref %q does not start with %q", reportRef, modelEvaluationReportRefScheme)
	}
	id := strings.TrimPrefix(ref, modelEvaluationReportRefScheme)
	if id == "" || strings.Contains(id, "/") {
		return "", invalidf("report_ref %q has no single report_id tail", reportRef)
	}
	return id, nil
}

// BuildModelEvaluationReport 校验输入、组装五个章节与契约评估结论（纯函数，确定性）。
//
// 不重算 core 指标、不发明漂移口径：本函数只算「相对基线的扣费后增量」并按 fail-closed
// 规则派生四值裁决。
func BuildModelEvaluationReport(in ModelEvaluationInput) (ModelEvaluationPayload, error) {
	if err := validateModelEvaluationInput(in); err != nil {
		return ModelEvaluationPayload{}, err
	}

	oos := normalizeOOSMetrics(in.Model)
	summary, err := summarizeModelEvaluation(in, oos)
	if err != nil {
		return ModelEvaluationPayload{}, err
	}

	evaluation := model.ModelEvaluation{
		EvalID:             in.EvalID,
		ArtifactHash:       in.ArtifactHash,
		BaselineRef:        in.BaselineRef,
		ProtocolRef:        in.ProtocolRef,
		OOSMetrics:         oos,
		NetOfCostIncrement: summary.Increment.NetOfCostIncrement,
	}
	evaluation.Verdict, evaluation.Reason = modelEvaluationVerdict(summary, oos)
	if evaluation.Verdict == model.VerdictUnavailable {
		// 契约硬约束：`unavailable` 不带任何数值，OOS 指标写成空数组（不折 0）。
		evaluation.OOSMetrics = []model.OOSMetric{}
		evaluation.NetOfCostIncrement = nil
	}
	hash, err := evaluation.ComputeContentHash()
	if err != nil {
		return ModelEvaluationPayload{}, fmt.Errorf("model evaluation content hash: %w", err)
	}
	evaluation.ContentHash = hash
	// 契约自查：裁决与数值的耦合、OOS 排序、指纹复算全部由契约判定（本文件不自造规则）。
	if err := evaluation.Validate(); err != nil {
		return ModelEvaluationPayload{}, invalidf("evaluation: %v", err)
	}

	return ModelEvaluationPayload{
		EvalID:         in.EvalID,
		ArtifactHash:   in.ArtifactHash,
		DefinitionHash: in.DefinitionHash,
		BaselineRef:    in.BaselineRef,
		ProtocolRef:    in.ProtocolRef,
		WindowStart:    in.WindowStart,
		WindowEnd:      in.WindowEnd,
		GeneratedBy:    in.GeneratedBy,
		GeneratedAt:    in.GeneratedAt,
		Caliber:        ModelEvaluationCaliber,
		Evaluation:     evaluation,
		Summary:        summary,
	}, nil
}

// normalizeOOSMetrics 复制并按 name 升序排 OOS 指标（书写顺序不改变报告身份）。
//
// `model` 为 nil（读不到）时返回空切片：报告形状上不留 null。
func normalizeOOSMetrics(metrics *ModelEvaluationMetrics) []model.OOSMetric {
	if metrics == nil || len(metrics.OOSMetrics) == 0 {
		return []model.OOSMetric{}
	}
	out := make([]model.OOSMetric, len(metrics.OOSMetrics))
	copy(out, metrics.OOSMetrics)
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// summarizeModelEvaluation 组装五个章节（成本 / 增量由本仓算，其余只渲染）。
func summarizeModelEvaluation(in ModelEvaluationInput, oos []model.OOSMetric) (ModelEvaluationSummary, error) {
	cost, err := buildModelEvaluationCostSection(in)
	if err != nil {
		return ModelEvaluationSummary{}, err
	}
	summary := ModelEvaluationSummary{
		Baseline:    buildModelEvaluationMetricsSection("baseline_metrics", "基线侧", in.Baseline, nil),
		Model:       buildModelEvaluationMetricsSection("model_metrics", "模型侧", in.Model, oos),
		Cost:        cost,
		Drift:       buildModelEvaluationDriftSection(in.Drift),
		Attribution: buildModelEvaluationAttributionSection(in.Attribution),
	}
	summary.Increment = buildModelEvaluationIncrementSection(summary)
	return summary, nil
}

// buildModelEvaluationMetricsSection 渲染一侧指标：nil（读不到）⇒ unavailable + reason。
func buildModelEvaluationMetricsSection(field, side string, metrics *ModelEvaluationMetrics, oos []model.OOSMetric) ModelEvaluationMetricsSection {
	if metrics == nil {
		return ModelEvaluationMetricsSection{
			Status: monitor.DimensionUnavailable,
			Reason: field + " 未提供（" + side + "指标读不到）：不得用 0 / 上次值顶替",
		}
	}
	section := ModelEvaluationMetricsSection{
		Status:      monitor.DimensionPresent,
		TotalReturn: floatPtr(metrics.TotalReturn),
		Evidence: &ModelEvaluationEvidence{
			ReportRef:  metrics.ReportRef,
			ReportHash: metrics.ReportHash,
		},
	}
	if oos != nil {
		section.OOSMetrics = oos
	}
	return section
}

// buildModelEvaluationCostSection 复用既有 TCA 聚合，或如实标「缺成本口径」。
func buildModelEvaluationCostSection(in ModelEvaluationInput) (ModelEvaluationCostSection, error) {
	if len(in.TCARecords) > 0 {
		report, err := BuildTCAReport(in.TCARecords)
		if err != nil {
			return ModelEvaluationCostSection{}, invalidf("tca_records: %v", err)
		}
		summary := report.Summary
		if !summary.Known {
			// 样本不足是「不可判定」而不是「成本为 0」：照抄既有 TCA 的结论与说明。
			reason := "TCA 可用成交不足，成本口径不可判定"
			if summary.Note != "" {
				reason += "：" + summary.Note
			}
			return ModelEvaluationCostSection{
				Status:   monitor.DimensionUnavailable,
				Reason:   reason,
				Source:   ModelEvaluationCostSourceTCA,
				Usable:   summary.Usable,
				Evidence: in.TCAEvidence,
			}, nil
		}
		return ModelEvaluationCostSection{
			Status:   monitor.DimensionPresent,
			Source:   ModelEvaluationCostSourceTCA,
			TotalBps: floatPtr(summary.TotalBps),
			FeeBps:   floatPtr(summary.FeeBps),
			Usable:   summary.Usable,
			Evidence: in.TCAEvidence,
		}, nil
	}
	if in.CostBps != nil {
		return ModelEvaluationCostSection{
			Status:   monitor.DimensionPresent,
			Source:   ModelEvaluationCostSourceExplicit,
			TotalBps: floatPtr(*in.CostBps),
			Evidence: in.CostEvidence,
		}, nil
	}
	return ModelEvaluationCostSection{
		Status: monitor.DimensionUnavailable,
		Reason: "窗口没有成本输入（tca_records / cost_bps 都未提供）：扣费后增量算不出，不得读成「没有成本」",
	}, nil
}

// buildModelEvaluationDriftSection 只承载 core 的漂移坐标（或它的「判不了」）。
func buildModelEvaluationDriftSection(drift *ModelEvaluationDrift) ModelEvaluationDriftSection {
	if drift == nil {
		return ModelEvaluationDriftSection{
			Status: monitor.DimensionUnavailable,
			Reason: "窗口没有漂移证据（drift 未提供）：不得读成「没有漂移」",
		}
	}
	if drift.UnavailableReason != "" {
		return ModelEvaluationDriftSection{
			Status: monitor.DimensionUnavailable,
			Reason: drift.UnavailableReason,
		}
	}
	return ModelEvaluationDriftSection{
		Status:   monitor.DimensionPresent,
		Evidence: &ModelEvaluationEvidence{ReportRef: drift.ReportRef, ReportHash: drift.ReportHash},
	}
}

// buildModelEvaluationAttributionSection 汇总归因覆盖（空章节 ⇒ 不得当作已归因）。
func buildModelEvaluationAttributionSection(attribution *ModelEvaluationAttribution) ModelEvaluationAttributionSection {
	section := ModelEvaluationAttributionSection{AttributedTo: []dualrun.Attribution{}}
	if attribution == nil {
		section.Status = monitor.DimensionUnavailable
		section.Reason = "窗口没有归因输入（attribution 未提供）：增量未归因，不得宣称通过"
		return section
	}
	section.AttributedTo = sortedAttributions(attribution.AttributedTo)
	section.Payload = attribution.Payload
	section.Evidence = attribution.Evidence
	if len(section.AttributedTo) == 0 && section.Payload == nil && section.Evidence == nil {
		section.Status = monitor.DimensionUnavailable
		section.Reason = "归因章节为空（attributed_to / payload / evidence 都没有）：不得当作已归因"
		return section
	}
	section.Status = monitor.DimensionPresent
	return section
}

// buildModelEvaluationIncrementSection 算增量：未扣费差额与扣费后净增量。
//
// 口径：`gross = model.total_return − baseline.total_return`；
// `net = gross − cost_bps/10000`。任一侧缺失 ⇒ 都不给数（缺输入不得给 0）。
func buildModelEvaluationIncrementSection(summary ModelEvaluationSummary) ModelEvaluationIncrementSection {
	section := ModelEvaluationIncrementSection{Caliber: ModelEvaluationIncrementCaliber}
	if summary.Baseline.TotalReturn == nil || summary.Model.TotalReturn == nil {
		section.Reason = "基线 / 模型一侧的总收益缺失：增量不可计算"
		return section
	}
	gross := quantizeIncrement(*summary.Model.TotalReturn - *summary.Baseline.TotalReturn)
	section.GrossIncrement = floatPtr(gross)
	if summary.Cost.TotalBps == nil {
		section.Reason = "成本口径不可判定：扣费后增量算不出（只给出未扣费差额）"
		return section
	}
	costRate := quantizeIncrement(*summary.Cost.TotalBps / modelEvaluationCostDivisor)
	section.CostRate = floatPtr(costRate)
	section.NetOfCostIncrement = floatPtr(quantizeIncrement(gross - costRate))
	return section
}

// quantizeIncrement 把增量量化到 6 位小数。
//
// 依据是契约的 canonical 口径（设计 §6：数字 ≤6 位小数、**不四舍五入**、
// 超额即拒）：`net_of_cost_increment` 要进 `model.ModelEvaluation.content_hash`，
// 浮点减法（如 `0.15-0.10-0.0015`）会给出 `0.04879999999999999` 这种既不可编码、
// 也不可复算的串。**先量化再裁决**：裁决看到的数字与报告 / 指纹里的数字必须是同一个。
func quantizeIncrement(v float64) float64 {
	scaled := math.Round(v * 1e6)
	return scaled / 1e6
}

// modelEvaluationVerdict 派生四值裁决（fail-closed 优先级，见文件头强制规则 1–5）。
func modelEvaluationVerdict(summary ModelEvaluationSummary, oos []model.OOSMetric) (model.Verdict, string) {
	switch {
	case summary.Baseline.Status != monitor.DimensionPresent:
		return model.VerdictUnavailable, "基线指标读不到：" + summary.Baseline.Reason
	case summary.Model.Status != monitor.DimensionPresent:
		return model.VerdictUnavailable, "模型指标读不到：" + summary.Model.Reason
	case summary.Cost.Status != monitor.DimensionPresent:
		return model.VerdictInconclusive, "缺成本口径（" + summary.Cost.Reason + "）：扣费后增量算不出，不得宣称通过"
	case summary.Attribution.Status != monitor.DimensionPresent:
		return model.VerdictInconclusive, "缺归因覆盖（" + summary.Attribution.Reason + "）：增量未归因，不得标 passed"
	case len(oos) == 0:
		return model.VerdictInconclusive, "缺样本外指标（oos_metrics 为空）：通过没有样本外支撑"
	}
	net := summary.Increment.NetOfCostIncrement
	if net == nil {
		return model.VerdictInconclusive, summary.Increment.Reason
	}
	if *net > 0 {
		return model.VerdictPassed, fmt.Sprintf(
			"扣费后增量 %.6f > 0（相对基线 %s，成本口径 %s）", *net, summary.Cost.Source, summary.Cost.Status)
	}
	return model.VerdictFailed, fmt.Sprintf("扣费后增量 %.6f ≤ 0：相对基线无净增益", *net)
}

// validateModelEvaluationInput 是 fail-closed 的输入校验（身份 → 窗口 → 元数据 →
// 两侧指标 → 成本 → 漂移 → 归因）。
func validateModelEvaluationInput(in ModelEvaluationInput) error {
	if err := requireLowerHex("eval_id", in.EvalID, 32); err != nil {
		return err
	}
	if err := requireLowerHex("artifact_hash", in.ArtifactHash, 64); err != nil {
		return err
	}
	if err := requireLowerHex("definition_hash", in.DefinitionHash, 64); err != nil {
		return err
	}
	if err := requireAddressableRef("baseline_ref", in.BaselineRef); err != nil {
		return err
	}
	if err := requireAddressableRef("protocol_ref", in.ProtocolRef); err != nil {
		return err
	}

	start, err := time.Parse(modelEvaluationDateLayout, in.WindowStart)
	if err != nil {
		return invalidf("window_start %q is not YYYY-MM-DD", in.WindowStart)
	}
	end, err := time.Parse(modelEvaluationDateLayout, in.WindowEnd)
	if err != nil {
		return invalidf("window_end %q is not YYYY-MM-DD", in.WindowEnd)
	}
	if end.Before(start) {
		return invalidf("window_start %s is after window_end %s", in.WindowStart, in.WindowEnd)
	}

	if strings.TrimSpace(in.GeneratedBy) == "" {
		return invalidf("generated_by is required（报告必须点名生成人 / agent 身份）")
	}
	// `time.Parse` 对「秒后带小数」是宽容的（布局没写小数位也接受）；设计 §5 要求
	// UTC 秒、不带到毫秒，因此再核一次「按同一布局规范化后与原串相等」。
	generatedAt, err := time.Parse(modelEvaluationGeneratedAtLayout, in.GeneratedAt)
	if err != nil || in.GeneratedAt != generatedAt.Format(modelEvaluationGeneratedAtLayout) {
		return invalidf("generated_at %q must be UTC seconds ending in Z (2006-01-02T15:04:05Z, no sub-second digits)", in.GeneratedAt)
	}

	if err := validateModelEvaluationMetrics("baseline_metrics", in.Baseline); err != nil {
		return err
	}
	if err := validateModelEvaluationMetrics("model_metrics", in.Model); err != nil {
		return err
	}
	// 基线侧没有「样本外」这个概念：给了就说明调用方把模型侧指标塞错了位置。
	if in.Baseline != nil && len(in.Baseline.OOSMetrics) > 0 {
		return invalidf("baseline_metrics.oos_metrics 必须为空（样本外指标只属于被评估的模型侧）")
	}
	if in.Model != nil {
		seen := make(map[string]bool, len(in.Model.OOSMetrics))
		for i, metric := range in.Model.OOSMetrics {
			if seen[metric.Name] {
				return invalidf("model_metrics.oos_metrics[%d].name %q appears twice（同一指标只能有一条）", i, metric.Name)
			}
			seen[metric.Name] = true
		}
	}

	if len(in.TCARecords) > 0 && in.CostBps != nil {
		return invalidf("tca_records 与 cost_bps 只能给一个（两套成本口径并存会让「扣掉多少」说不清）")
	}
	if in.CostBps != nil && !finite(*in.CostBps) {
		return invalidf("cost_bps %v is not a finite number", *in.CostBps)
	}
	if err := validateModelEvaluationEvidence("tca_evidence", in.TCAEvidence); err != nil {
		return err
	}
	if err := validateModelEvaluationEvidence("cost_evidence", in.CostEvidence); err != nil {
		return err
	}

	if err := validateModelEvaluationDrift(in.Drift); err != nil {
		return err
	}

	if in.Attribution != nil {
		for i, class := range in.Attribution.AttributedTo {
			if !class.Valid() {
				return invalidf("attribution.attributed_to[%d] %q is not one of cost / timing / constraint / approximation",
					i, class)
			}
		}
		if payload := in.Attribution.Payload; payload != nil {
			if payload.Method != "brinson" && payload.Method != "factor" {
				return invalidf("attribution.payload.method %q is not brinson / factor", payload.Method)
			}
		}
		if err := validateModelEvaluationEvidence("attribution.evidence", in.Attribution.Evidence); err != nil {
			return err
		}
	}
	return nil
}

// validateModelEvaluationMetrics 校验一侧指标的证据坐标（nil 合法：nil = 读不到）。
func validateModelEvaluationMetrics(field string, metrics *ModelEvaluationMetrics) error {
	if metrics == nil {
		return nil
	}
	return validateModelEvaluationEvidence(field, &ModelEvaluationEvidence{
		ReportRef:  metrics.ReportRef,
		ReportHash: metrics.ReportHash,
	})
}

// validateModelEvaluationDrift 校验漂移章节：坐标与「判不了」互斥。
func validateModelEvaluationDrift(drift *ModelEvaluationDrift) error {
	if drift == nil {
		return nil
	}
	hasEvidence := drift.ReportRef != "" || drift.ReportHash != ""
	hasReason := strings.TrimSpace(drift.UnavailableReason) != ""
	switch {
	case hasEvidence && hasReason:
		return invalidf("drift 只能二选一：给 core 的计算坐标，或如实写 unavailable_reason")
	case hasReason:
		return nil
	case drift.ReportRef == "" || drift.ReportHash == "":
		return invalidf("drift 缺少可寻址坐标（report_ref + report_hash 必须成对）")
	default:
		return validateModelEvaluationEvidence("drift", &ModelEvaluationEvidence{
			ReportRef:  drift.ReportRef,
			ReportHash: drift.ReportHash,
		})
	}
}

// validateModelEvaluationEvidence 校验证据引用（nil 合法；给了就必须可寻址 + 带指纹）。
func validateModelEvaluationEvidence(field string, evidence *ModelEvaluationEvidence) error {
	if evidence == nil {
		return nil
	}
	if err := requireAddressableRef(field+".report_ref", evidence.ReportRef); err != nil {
		return err
	}
	return requireLowerHex(field+".report_hash", evidence.ReportHash, 64)
}

// requireAddressableRef 要求坐标可寻址（`scheme://...`）。
func requireAddressableRef(name, value string) error {
	ref := strings.TrimSpace(value)
	if ref == "" || !strings.Contains(ref, "://") {
		return invalidf("%s %q must be an addressable coordinate (scheme://...)", name, value)
	}
	return nil
}

// floatPtr 取指针（可空数值字段用；nil 在 wire 上是 null，不是 0）。
func floatPtr(v float64) *float64 { return &v }

// ModelEvaluationReportHash 计算报告体的规范化指纹（结构体 canonical 再哈希）。
func ModelEvaluationReportHash(payload ModelEvaluationPayload) (string, error) {
	return hashJSON(payload)
}

// ModelEvaluationReportHashFromBody 对**已存报告体**做同一口径的指纹。
//
// 反解回 `ModelEvaluationPayload` 再哈希：JSONB 的键序 / 空白差异被结构体重新规范化
// 掉，重放与首次写入必然同值。
func ModelEvaluationReportHashFromBody(body json.RawMessage) (string, error) {
	var payload ModelEvaluationPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		return "", fmt.Errorf("model_evaluation report body is not decodable: %w", err)
	}
	return ModelEvaluationReportHash(payload)
}

// modelEvaluationParamsHash 派生请求侧幂等键成分：评估身份 + 窗口 + 生成元数据 + 口径。
func modelEvaluationParamsHash(payload ModelEvaluationPayload) (string, error) {
	return hashJSON(struct {
		EvalID         string `json:"eval_id"`
		ArtifactHash   string `json:"artifact_hash"`
		DefinitionHash string `json:"definition_hash"`
		BaselineRef    string `json:"baseline_ref"`
		ProtocolRef    string `json:"protocol_ref"`
		WindowStart    string `json:"window_start"`
		WindowEnd      string `json:"window_end"`
		GeneratedBy    string `json:"generated_by"`
		GeneratedAt    string `json:"generated_at"`
		Caliber        string `json:"caliber"`
	}{
		EvalID:         payload.EvalID,
		ArtifactHash:   payload.ArtifactHash,
		DefinitionHash: payload.DefinitionHash,
		BaselineRef:    payload.BaselineRef,
		ProtocolRef:    payload.ProtocolRef,
		WindowStart:    payload.WindowStart,
		WindowEnd:      payload.WindowEnd,
		GeneratedBy:    payload.GeneratedBy,
		GeneratedAt:    payload.GeneratedAt,
		Caliber:        payload.Caliber,
	})
}

// modelEvaluationInputHash 派生「被汇总的事实」的指纹：五个章节 + 规范化 OOS 指标。
//
// 用**规范化后**的载荷（不是原始输入）：同一份内容换书写顺序不应产生第二份报告。
func modelEvaluationInputHash(payload ModelEvaluationPayload) (string, error) {
	return hashJSON(struct {
		OOSMetrics []model.OOSMetric      `json:"oos_metrics"`
		Summary    ModelEvaluationSummary `json:"summary"`
	}{
		OOSMetrics: payload.Evaluation.OOSMetrics,
		Summary:    payload.Summary,
	})
}

// ModelEvaluationReport 把模型评估（增量 / 漂移 / 归因）持久化成内容寻址报告（V3.0 M4 T5）。
//
// 同步、确定性、幂等：同输入第二次调用返回**已存的**同一份报告（同 report_id、
// 同 report_ref、同 report_hash），不重算、不再落行。
func (s *Service) ModelEvaluationReport(ctx context.Context, in ModelEvaluationInput) (ModelEvaluationSubmission, error) {
	payload, err := BuildModelEvaluationReport(in)
	if err != nil {
		return ModelEvaluationSubmission{}, err
	}
	paramsHash, err := modelEvaluationParamsHash(payload)
	if err != nil {
		return ModelEvaluationSubmission{}, err
	}
	inputHash, err := modelEvaluationInputHash(payload)
	if err != nil {
		return ModelEvaluationSubmission{}, err
	}
	if rep, ok, err := s.replay(ctx, payload.DefinitionHash, TypeModelEvaluation, paramsHash, inputHash, nil); err != nil {
		return ModelEvaluationSubmission{}, err
	} else if ok {
		return modelEvaluationSubmission(rep)
	}
	rep, err := s.finishSync(ctx, payload.DefinitionHash, TypeModelEvaluation, paramsHash, inputHash, nil, payload)
	if err != nil {
		return ModelEvaluationSubmission{}, err
	}
	return modelEvaluationSubmission(rep)
}

// modelEvaluationSubmission 从已存报告派生回执坐标（重放与首次共用同一段代码）。
func modelEvaluationSubmission(rep Report) (ModelEvaluationSubmission, error) {
	hash, err := ModelEvaluationReportHashFromBody(rep.Body)
	if err != nil {
		return ModelEvaluationSubmission{}, err
	}
	return ModelEvaluationSubmission{
		Report:     rep,
		ReportRef:  ModelEvaluationReportRef(rep.ReportID),
		ReportHash: hash,
	}, nil
}

// GetModelEvaluationReport 是只读回读：按 `report_ref` 取回报告，并复算 `report_hash`。
//
// `report_hash` 从**已存报告体**派生（不是另存的一份），所以回读路径与写入路径
// 不可能给出两种指纹。ref 指向别的报告族 / 别的不存在坐标 ⇒ 一律 `ErrReportNotFound`。
func (s *Service) GetModelEvaluationReport(ctx context.Context, reportRef string) (ModelEvaluationReportView, error) {
	id, err := ModelEvaluationReportIDFromRef(reportRef)
	if err != nil {
		return ModelEvaluationReportView{}, fmt.Errorf("%w: %s", ErrReportNotFound, reportRef)
	}
	rep, err := s.store.GetReport(ctx, id)
	if err != nil {
		if errors.Is(err, ErrReportNotFound) {
			return ModelEvaluationReportView{}, fmt.Errorf("%w: %s", ErrReportNotFound, reportRef)
		}
		return ModelEvaluationReportView{}, err
	}
	if rep.AnalysisType != TypeModelEvaluation {
		return ModelEvaluationReportView{}, fmt.Errorf("%w: %s is a %s report, not %s",
			ErrReportNotFound, id, rep.AnalysisType, TypeModelEvaluation)
	}
	if rep.Status != ReportCompleted || len(rep.Body) == 0 {
		return ModelEvaluationReportView{}, fmt.Errorf("%w: %s is %s", ErrReportNotReady, id, rep.Status)
	}
	hash, err := ModelEvaluationReportHashFromBody(rep.Body)
	if err != nil {
		return ModelEvaluationReportView{}, err
	}
	return ModelEvaluationReportView{
		Report:     rep,
		ReportRef:  ModelEvaluationReportRef(id),
		ReportHash: hash,
	}, nil
}
