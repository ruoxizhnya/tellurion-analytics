package analysis

// V3.0 M3b · T9：五维「实际 vs 预期」TCA / 漂移 / 归因的**内容寻址报告**
// （本仓台账 `ANA-V3-M3B-FIVE-DIM-REPORT`；设计
// `tellurion-docs:docs/design/v3-0-m3-implementation-design.md` §4.2 / §5 / §6 / §9.2 T9）。
//
// 边界（改这里之前先读）：
//   - **形状归 contracts**：五维快照直接用 `monitor.ActualVsExpected` / `Dimension` /
//     `MetricPair`，本文件不复制一份 parallel 形状，也不重算 `snapshot_id` /
//     `content_hash`（逐条调契约 `Validate` 复核；伪造 / 形状错一律拒，不纠正）；
//   - **计算归 core T8**：actual = 执行账、expected = ForwardPaper spec / 基线，本文件
//     只汇总 + 归因 + 出报告（ADR-048：analytics 不重算 core 指标）；
//   - **TCA 复用既有实现**：给了逐笔分解（`tca_records`）就调 `BuildTCAReport`
//     （`tca.go`），本文件不复制任何成本公式；没给就如实 `unavailable`（带 reason），
//     不写成「没有成本」；
//   - **归因复用既有词表**：四类闭集 `dualrun.Attribution`（M1 词表，D-3），既有归因
//     报告体 `AttributionPayload`（`attribution.go`）原样透传，不新增第五类；
//   - **漂移不发明口径**：本仓没有漂移检测实现，只接受可寻址证据引用
//     （`report_ref + report_hash`）；没有就 `unavailable`；
//   - **零 DDL / 零写回**：落既有 `analysis.reports`（与 M3a `dual_run_diff_report.go`
//     同型），不建表、不碰上游任何 schema。
//
// 强制规则（fail-closed，全部在 Build 里机械执行）：
//  1. 存在超差（`tolerance_status=exceeded`）且没有任何归因覆盖 ⇒ 顶层结论只能是
//     `inconclusive`，**不得**标 `consistent`（「未归因不得宣称一致」）；
//  2. 任一快照 `coverage=unavailable` ⇒ 顶层结论不得 `consistent`（缺输入不得平均进
//     「一致」）；
//  3. `unavailable` 的章节（TCA / 漂移 / 归因）不带任何数值，理由必填；
//  4. 逐快照 `Validate` 失败 ⇒ 整份报告拒（上游伪造的 hash / 缺维 / `unavailable`
//     带数值都在协议层被点名）。
//
// 报告坐标（沿用既有内容寻址族）：
//
//	report_ref  = analysis://actual-vs-expected-reports/<report_id>
//	report_hash = 报告体的 canonical sha256（`hashJSON`，与 M3a / M2 T6a / WFA 同口径）
//
// 报告体含**五维快照原文 + 汇总**：只存结论不存输入，回读时无法复算，等于把「结论」
// 降级成断言。`report_ref` / `report_hash` 不进报告体（`report_hash` 写进体里即自指）。

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/ruoxizhnya/tellurion-contracts/dualrun"
	"github.com/ruoxizhnya/tellurion-contracts/monitor"
)

const (
	// ActualVsExpectedCaliber 是报告体形状的口径版本（改报告体形状 ⇒ 升版本 + 改文档）。
	ActualVsExpectedCaliber = "actual_vs_expected.v1"
	// actualVsExpectedReportRefScheme 与 WFA / dual-run-diff 报告出口同一族：
	// `analysis://<类型>-reports/`，后面拼 report_id。
	actualVsExpectedReportRefScheme = "analysis://actual-vs-expected-reports/"

	// actualVsExpectedDateLayout 是窗口日期形状（`YYYY-MM-DD`）。
	actualVsExpectedDateLayout = "2006-01-02"
	// actualVsExpectedGeneratedAtLayout 是生成时刻形状（UTC 秒、`Z` 结尾，设计 §5）。
	actualVsExpectedGeneratedAtLayout = "2006-01-02T15:04:05Z"
)

// actualVsExpectedDimensionOrder 是五维的冻结展示顺序（设计 §4.2 的书写顺序：
// returns / exposure / fills / risk / stability）。只影响报告里维度汇总的排列，
// 不改变契约「快照内按 name 升序书写」的判据。
var actualVsExpectedDimensionOrder = []string{"returns", "exposure", "fills", "risk", "stability"}

// ActualVsExpectedEvidence 是一条窗口证据的可寻址坐标（`report_ref` + 内容指纹）。
//
// 要么整条给（ref 带 `://`、hash 64 位小写 hex），要么整条 nil：只给 ref 不给 hash
// 等于引用一份无法复核的证据。
type ActualVsExpectedEvidence struct {
	ReportRef  string `json:"report_ref"`
	ReportHash string `json:"report_hash"`
}

// ActualVsExpectedAttributionInput 是窗口级归因输入。
//
// 三部分都可选，但至少给一样才算「有归因覆盖」：
//   - `attributed_to`：四类闭集（cost / timing / constraint / approximation），
//     与双跑共用 M1 词表，不新增第五类；
//   - `payload`：既有归因报告体（`AttributionPayload`，`attribution.go` 的产出形状），
//     本文件原样透传，不重算贡献；
//   - `evidence`：归因证据的可寻址坐标。
type ActualVsExpectedAttributionInput struct {
	AttributedTo []dualrun.Attribution     `json:"attributed_to"`
	Payload      *AttributionPayload       `json:"payload,omitempty"`
	Evidence     *ActualVsExpectedEvidence `json:"evidence,omitempty"`
}

// ActualVsExpectedInput 是五维「实际 vs 预期」报告的请求形状。
//
// `snapshots` 直接用契约的 `monitor.ActualVsExpected`（本仓不另写一份镜像）；
// `generated_by` / `generated_at` 是报告生成元数据，属于输入（不同时刻的两份报告
// 是两份报告，不复用同一身份）。
type ActualVsExpectedInput struct {
	PaperID        string `json:"paper_id"`
	DefinitionHash string `json:"definition_hash"`
	WindowStart    string `json:"window_start"`
	WindowEnd      string `json:"window_end"`
	GeneratedBy    string `json:"generated_by"`
	GeneratedAt    string `json:"generated_at"`

	// TCARecords 是 core 权威账本逐笔分解的只读镜像；给了就调既有 `BuildTCAReport`
	// 汇总（不复制成本公式）。
	TCARecords []TCARecord `json:"tca_records,omitempty"`
	// TCAEvidence / DriftEvidence 是窗口证据的可寻址坐标（可 nil）。
	TCAEvidence   *ActualVsExpectedEvidence `json:"tca_evidence,omitempty"`
	DriftEvidence *ActualVsExpectedEvidence `json:"drift_evidence,omitempty"`
	// Attribution 是窗口级归因（可 nil）。
	Attribution *ActualVsExpectedAttributionInput `json:"attribution,omitempty"`

	Snapshots []monitor.ActualVsExpected `json:"snapshots"`
}

// ActualVsExpectedTCASummary 是 TCA 章节的数值汇总（只来自 `BuildTCAReport`）。
type ActualVsExpectedTCASummary struct {
	Caliber      string  `json:"caliber"`
	WeightBasis  string  `json:"weight_basis"`
	Fills        int     `json:"fills"`
	Usable       int     `json:"usable"`
	Decomposed   int     `json:"decomposed"`
	Undetermined int     `json:"undetermined"`
	Notional     float64 `json:"notional"`
	TotalBps     float64 `json:"total_bps"`
	FeeBps       float64 `json:"fee_bps"`
	TimingBps    float64 `json:"timing_bps"`
	ImpactBps    float64 `json:"impact_bps"`
	ResidualBps  float64 `json:"residual_bps"`
	Known        bool    `json:"known"`
	Note         string  `json:"note,omitempty"`
}

// ActualVsExpectedTCASection 是 TCA 章节：`status=unavailable` 时 `summary` 必为 nil
// （形状上就不带任何数值），`reason` 必填。
type ActualVsExpectedTCASection struct {
	Status   monitor.DimensionStatus     `json:"status"`
	Reason   string                      `json:"reason,omitempty"`
	Evidence *ActualVsExpectedEvidence   `json:"evidence,omitempty"`
	Summary  *ActualVsExpectedTCASummary `json:"summary,omitempty"`
}

// ActualVsExpectedDriftSection 是漂移章节：只承载可寻址证据（本仓不发明漂移口径）。
type ActualVsExpectedDriftSection struct {
	Status   monitor.DimensionStatus   `json:"status"`
	Reason   string                    `json:"reason,omitempty"`
	Evidence *ActualVsExpectedEvidence `json:"evidence,omitempty"`
}

// ActualVsExpectedAttributionSection 是归因章节：`attributed_to` 恒非 nil（空集写 `[]`）。
type ActualVsExpectedAttributionSection struct {
	Status       monitor.DimensionStatus   `json:"status"`
	Reason       string                    `json:"reason,omitempty"`
	AttributedTo []dualrun.Attribution     `json:"attributed_to"`
	Payload      *AttributionPayload       `json:"payload,omitempty"`
	Evidence     *ActualVsExpectedEvidence `json:"evidence,omitempty"`
}

// ActualVsExpectedToleranceDistribution 是全部指标对的 `tolerance_status` 分布。
type ActualVsExpectedToleranceDistribution struct {
	Within      int `json:"within"`
	Exceeded    int `json:"exceeded"`
	Unavailable int `json:"unavailable"`
}

// ActualVsExpectedSnapshotRow 是报告里一条快照的汇总行（快照原文另存在报告体）。
type ActualVsExpectedSnapshotRow struct {
	SnapshotID  string                                `json:"snapshot_id"`
	ContentHash string                                `json:"content_hash"`
	PeriodStart string                                `json:"period_start"`
	PeriodEnd   string                                `json:"period_end"`
	Coverage    monitor.Coverage                      `json:"coverage"`
	Present     int                                   `json:"present"`
	Absent      int                                   `json:"absent"`
	Unavailable int                                   `json:"unavailable"`
	Tolerance   ActualVsExpectedToleranceDistribution `json:"tolerance"`
	Unresolved  []string                              `json:"unresolved"`
}

// ActualVsExpectedDimensionSummary 是跨快照的逐维覆盖计数（按五维冻结顺序输出）。
type ActualVsExpectedDimensionSummary struct {
	Name                 string `json:"name"`
	Present              int    `json:"present"`
	Absent               int    `json:"absent"`
	Unavailable          int    `json:"unavailable"`
	Metrics              int    `json:"metrics"`
	Within               int    `json:"within"`
	Exceeded             int    `json:"exceeded"`
	ToleranceUnavailable int    `json:"tolerance_unavailable"`
}

// ActualVsExpectedSummary 是报告汇总：快照 / 五维覆盖 / 未决项 / 容差分布 /
// 三个证据章节 / 顶层结论。
type ActualVsExpectedSummary struct {
	SnapshotCount int                                   `json:"snapshot_count"`
	Snapshots     []ActualVsExpectedSnapshotRow         `json:"snapshots"`
	Dimensions    []ActualVsExpectedDimensionSummary    `json:"dimensions"`
	Unresolved    []string                              `json:"unresolved"`
	Tolerance     ActualVsExpectedToleranceDistribution `json:"tolerance"`
	Coverage      monitor.Coverage                      `json:"coverage"`
	TCA           ActualVsExpectedTCASection            `json:"tca"`
	Drift         ActualVsExpectedDriftSection          `json:"drift"`
	Attribution   ActualVsExpectedAttributionSection    `json:"attribution"`
	// Conclusion 是**窗口级**结论，复用双跑四值词表（不新造第三套）：
	// unavailable > inconclusive > inconsistent_attributed > consistent（fail-closed）。
	Conclusion dualrun.Conclusion `json:"conclusion"`
}

// ActualVsExpectedPayload 是报告体：**输入坐标 + 五维快照原文 + 汇总**。
type ActualVsExpectedPayload struct {
	PaperID        string                     `json:"paper_id"`
	DefinitionHash string                     `json:"definition_hash"`
	WindowStart    string                     `json:"window_start"`
	WindowEnd      string                     `json:"window_end"`
	GeneratedBy    string                     `json:"generated_by"`
	GeneratedAt    string                     `json:"generated_at"`
	Caliber        string                     `json:"caliber"`
	Snapshots      []monitor.ActualVsExpected `json:"snapshots"`
	Summary        ActualVsExpectedSummary    `json:"summary"`
}

// ActualVsExpectedSubmission 是持久化回执：已存报告 + 内容坐标。
type ActualVsExpectedSubmission struct {
	Report     Report
	ReportRef  string
	ReportHash string
}

// ActualVsExpectedReportView 是按 `report_ref` 只读回读的结果。
type ActualVsExpectedReportView struct {
	Report     Report
	ReportRef  string
	ReportHash string
}

// ActualVsExpectedReportRef 由 report_id 派生报告指针。
func ActualVsExpectedReportRef(reportID string) string {
	return actualVsExpectedReportRefScheme + reportID
}

// ActualVsExpectedReportIDFromRef 校验并解出 `report_ref` 里的 report_id。
//
// 只认本报告的 scheme：别的报告族的 ref 一律拒——把
// `analysis://dual-run-diff-reports/x` 当成本报告回读，会让调用方以为拿到了五维报告。
func ActualVsExpectedReportIDFromRef(reportRef string) (string, error) {
	ref := strings.TrimSpace(reportRef)
	if !strings.HasPrefix(ref, actualVsExpectedReportRefScheme) {
		return "", invalidf("report_ref %q does not start with %q", reportRef, actualVsExpectedReportRefScheme)
	}
	id := strings.TrimPrefix(ref, actualVsExpectedReportRefScheme)
	if id == "" || strings.Contains(id, "/") {
		return "", invalidf("report_ref %q has no single report_id tail", reportRef)
	}
	return id, nil
}

// BuildActualVsExpectedReport 校验输入、规范化顺序并组装报告体（纯函数，确定性）。
//
// 不重算 core 指标、不判容差（归 core T8）：本函数只核对快照自洽性（契约 `Validate`）
// 并按覆盖 / 容差分布汇总。
func BuildActualVsExpectedReport(in ActualVsExpectedInput) (ActualVsExpectedPayload, error) {
	if err := validateActualVsExpectedInput(in); err != nil {
		return ActualVsExpectedPayload{}, err
	}

	snapshots := make([]monitor.ActualVsExpected, 0, len(in.Snapshots))
	for _, snapshot := range in.Snapshots {
		snapshots = append(snapshots, normalizeActualVsExpected(snapshot))
	}
	sort.Slice(snapshots, func(i, j int) bool {
		if snapshots[i].PeriodStart != snapshots[j].PeriodStart {
			return snapshots[i].PeriodStart < snapshots[j].PeriodStart
		}
		if snapshots[i].PeriodEnd != snapshots[j].PeriodEnd {
			return snapshots[i].PeriodEnd < snapshots[j].PeriodEnd
		}
		return snapshots[i].SnapshotID < snapshots[j].SnapshotID
	})

	summary, err := summarizeActualVsExpected(snapshots, in)
	if err != nil {
		return ActualVsExpectedPayload{}, err
	}
	return ActualVsExpectedPayload{
		PaperID:        in.PaperID,
		DefinitionHash: in.DefinitionHash,
		WindowStart:    in.WindowStart,
		WindowEnd:      in.WindowEnd,
		GeneratedBy:    in.GeneratedBy,
		GeneratedAt:    in.GeneratedAt,
		Caliber:        ActualVsExpectedCaliber,
		Snapshots:      snapshots,
		Summary:        summary,
	}, nil
}

// normalizeActualVsExpected 复制一份快照并把 `metrics` 排成 name 升序。
//
// 契约编码时本来就对 `metrics` 排副本 ⇒ 书写顺序不改变 `content_hash`；报告体也
// 不该让同一份内容产生第二个 `report_hash`。复制是为了不改调用方切片。
func normalizeActualVsExpected(snapshot monitor.ActualVsExpected) monitor.ActualVsExpected {
	out := snapshot
	out.Unresolved = append([]string{}, snapshot.Unresolved...)
	out.Dimensions = make([]monitor.Dimension, len(snapshot.Dimensions))
	for i, dimension := range snapshot.Dimensions {
		copied := dimension
		copied.Metrics = make([]monitor.MetricPair, len(dimension.Metrics))
		copy(copied.Metrics, dimension.Metrics)
		sort.Slice(copied.Metrics, func(a, b int) bool {
			return copied.Metrics[a].Name < copied.Metrics[b].Name
		})
		out.Dimensions[i] = copied
	}
	return out
}

// summarizeActualVsExpected 汇总五维覆盖 / 未决项 / 容差分布 / 三个章节 / 顶层结论。
func summarizeActualVsExpected(snapshots []monitor.ActualVsExpected, in ActualVsExpectedInput) (ActualVsExpectedSummary, error) {
	tca, err := buildActualVsExpectedTCASection(in)
	if err != nil {
		return ActualVsExpectedSummary{}, err
	}
	summary := ActualVsExpectedSummary{
		SnapshotCount: len(snapshots),
		Snapshots:     make([]ActualVsExpectedSnapshotRow, 0, len(snapshots)),
		TCA:           tca,
		Drift:         buildActualVsExpectedDriftSection(in),
		Attribution:   buildActualVsExpectedAttributionSection(in),
	}

	dimensionCounters := make(map[string]*ActualVsExpectedDimensionSummary, len(actualVsExpectedDimensionOrder))
	for _, name := range actualVsExpectedDimensionOrder {
		dimensionCounters[name] = &ActualVsExpectedDimensionSummary{Name: name}
	}
	unresolved := make(map[string]bool, len(snapshots))

	for _, snapshot := range snapshots {
		row := ActualVsExpectedSnapshotRow{
			SnapshotID:  snapshot.SnapshotID,
			ContentHash: snapshot.ContentHash,
			PeriodStart: snapshot.PeriodStart,
			PeriodEnd:   snapshot.PeriodEnd,
			Coverage:    snapshot.Coverage,
			Unresolved:  append([]string{}, snapshot.Unresolved...),
		}
		for _, dimension := range snapshot.Dimensions {
			counters := dimensionCounters[dimension.Name]
			switch dimension.Status {
			case monitor.DimensionPresent:
				row.Present++
				if counters != nil {
					counters.Present++
				}
			case monitor.DimensionAbsent:
				row.Absent++
				if counters != nil {
					counters.Absent++
				}
			case monitor.DimensionUnavailable:
				row.Unavailable++
				if counters != nil {
					counters.Unavailable++
				}
			}
			for _, metric := range dimension.Metrics {
				switch metric.ToleranceStatus {
				case monitor.ToleranceWithin:
					row.Tolerance.Within++
					summary.Tolerance.Within++
					if counters != nil {
						counters.Within++
					}
				case monitor.ToleranceExceeded:
					row.Tolerance.Exceeded++
					summary.Tolerance.Exceeded++
					if counters != nil {
						counters.Exceeded++
					}
				case monitor.ToleranceUnavailable:
					row.Tolerance.Unavailable++
					summary.Tolerance.Unavailable++
					if counters != nil {
						counters.ToleranceUnavailable++
					}
				}
				if counters != nil {
					counters.Metrics++
				}
			}
		}
		for _, entry := range snapshot.Unresolved {
			unresolved[entry] = true
		}
		summary.Snapshots = append(summary.Snapshots, row)
	}

	summary.Dimensions = make([]ActualVsExpectedDimensionSummary, 0, len(actualVsExpectedDimensionOrder))
	for _, name := range actualVsExpectedDimensionOrder {
		summary.Dimensions = append(summary.Dimensions, *dimensionCounters[name])
	}
	summary.Unresolved = sortedKeys(unresolved)
	summary.Coverage = combineActualVsExpectedCoverage(snapshots)
	summary.Conclusion = actualVsExpectedConclusion(summary)
	return summary, nil
}

// buildActualVsExpectedTCASection 复用既有 TCA 实现，或如实标不可用。
func buildActualVsExpectedTCASection(in ActualVsExpectedInput) (ActualVsExpectedTCASection, error) {
	section := ActualVsExpectedTCASection{Evidence: in.TCAEvidence}
	if len(in.TCARecords) == 0 {
		if in.TCAEvidence != nil {
			// 只有证据引用、没有逐笔分解：仍算「有 TCA 证据」，但本报告不复算数字。
			section.Status = monitor.DimensionPresent
			section.Reason = "只给出 TCA 证据引用（无逐笔分解），数值以引用的报告为准"
			return section, nil
		}
		section.Status = monitor.DimensionUnavailable
		section.Reason = "窗口没有 TCA 输入（tca_records 与 tca_evidence 都未提供）：不得读成「没有交易成本」"
		return section, nil
	}
	report, err := BuildTCAReport(in.TCARecords)
	if err != nil {
		return ActualVsExpectedTCASection{}, invalidf("tca_records: %v", err)
	}
	section.Status = monitor.DimensionPresent
	section.Summary = &ActualVsExpectedTCASummary{
		Caliber:      report.Caliber,
		WeightBasis:  report.Weight,
		Fills:        report.Summary.Fills,
		Usable:       report.Summary.Usable,
		Decomposed:   report.Summary.Decomposed,
		Undetermined: report.Summary.Undetermined,
		Notional:     report.Summary.Notional,
		TotalBps:     report.Summary.TotalBps,
		FeeBps:       report.Summary.FeeBps,
		TimingBps:    report.Summary.TimingBps,
		ImpactBps:    report.Summary.ImpactBps,
		ResidualBps:  report.Summary.ResidualBps,
		Known:        report.Summary.Known,
		Note:         report.Summary.Note,
	}
	return section, nil
}

// buildActualVsExpectedDriftSection 只承载可寻址证据：本仓没有漂移检测实现，
// 不得用别的口径冒充。
func buildActualVsExpectedDriftSection(in ActualVsExpectedInput) ActualVsExpectedDriftSection {
	if in.DriftEvidence == nil {
		return ActualVsExpectedDriftSection{
			Status: monitor.DimensionUnavailable,
			Reason: "窗口没有漂移证据引用（drift_evidence 未提供）：不得读成「没有漂移」",
		}
	}
	return ActualVsExpectedDriftSection{Status: monitor.DimensionPresent, Evidence: in.DriftEvidence}
}

// buildActualVsExpectedAttributionSection 汇总窗口归因覆盖。
func buildActualVsExpectedAttributionSection(in ActualVsExpectedInput) ActualVsExpectedAttributionSection {
	section := ActualVsExpectedAttributionSection{AttributedTo: []dualrun.Attribution{}}
	if in.Attribution == nil {
		section.Status = monitor.DimensionUnavailable
		section.Reason = "窗口没有归因输入（attribution 未提供）：超差不得宣称一致"
		return section
	}
	section.AttributedTo = sortedAttributions(in.Attribution.AttributedTo)
	section.Payload = in.Attribution.Payload
	section.Evidence = in.Attribution.Evidence
	if len(section.AttributedTo) == 0 && section.Payload == nil && section.Evidence == nil {
		section.Status = monitor.DimensionUnavailable
		section.Reason = "归因章节为空（attributed_to / payload / evidence 都没有）：不得当作已归因"
		return section
	}
	section.Status = monitor.DimensionPresent
	return section
}

// combineActualVsExpectedCoverage 把逐快照覆盖状态合并成窗口级三态（fail-closed：
// 任一 `unavailable` ⇒ `unavailable`；任一 `incomplete` ⇒ `incomplete`）。
func combineActualVsExpectedCoverage(snapshots []monitor.ActualVsExpected) monitor.Coverage {
	coverage := monitor.CoverageComplete
	for _, snapshot := range snapshots {
		switch snapshot.Coverage {
		case monitor.CoverageUnavailable:
			return monitor.CoverageUnavailable
		case monitor.CoverageIncomplete:
			coverage = monitor.CoverageIncomplete
		}
	}
	return coverage
}

// actualVsExpectedConclusion 派生窗口级结论（fail-closed 优先级）。
//
//   - 任一快照 `coverage=unavailable` ⇒ `unavailable`：不能把「读不到」平均进「一致」；
//   - 存在超差且没有任何归因覆盖 ⇒ `inconclusive`：未归因不得宣称一致；
//   - 存在已归因超差 ⇒ `inconsistent_attributed`；
//   - 其余 ⇒ `consistent`。
func actualVsExpectedConclusion(summary ActualVsExpectedSummary) dualrun.Conclusion {
	switch {
	case summary.Coverage == monitor.CoverageUnavailable:
		return dualrun.ConclusionUnavailable
	case summary.Tolerance.Exceeded > 0 && summary.Attribution.Status != monitor.DimensionPresent:
		return dualrun.ConclusionInconclusive
	case summary.Tolerance.Exceeded > 0:
		return dualrun.ConclusionInconsistentAttributed
	default:
		return dualrun.ConclusionConsistent
	}
}

// validateActualVsExpectedInput 是 fail-closed 的输入校验（身份 → 窗口 → 元数据 →
// 逐快照 → 证据引用 → 归因词表）。
func validateActualVsExpectedInput(in ActualVsExpectedInput) error {
	if strings.TrimSpace(in.PaperID) == "" {
		return invalidf("paper_id is required（报告必须点名被监控的 ForwardPaper）")
	}
	if err := requireLowerHex("definition_hash", in.DefinitionHash, 64); err != nil {
		return err
	}

	start, err := time.Parse(actualVsExpectedDateLayout, in.WindowStart)
	if err != nil {
		return invalidf("window_start %q is not YYYY-MM-DD", in.WindowStart)
	}
	end, err := time.Parse(actualVsExpectedDateLayout, in.WindowEnd)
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
	generatedAt, err := time.Parse(actualVsExpectedGeneratedAtLayout, in.GeneratedAt)
	if err != nil || in.GeneratedAt != generatedAt.Format(actualVsExpectedGeneratedAtLayout) {
		return invalidf("generated_at %q must be UTC seconds ending in Z (2006-01-02T15:04:05Z, no sub-second digits)", in.GeneratedAt)
	}

	if len(in.Snapshots) == 0 {
		return invalidf("snapshots is empty（五维报告至少要有一条 core 快照）")
	}
	seen := make(map[string]bool, len(in.Snapshots))
	for i, snapshot := range in.Snapshots {
		// 契约校验：五维恰好且升序 / 三态耦合 / `unavailable` 不带数值 / 未决项互证 /
		// `snapshot_id` 与 `content_hash` 复算。上游伪造或形状错都在这里被拒。
		if err := snapshot.Validate(); err != nil {
			return invalidf("snapshots[%d]: %v", i, err)
		}
		if snapshot.DefinitionHash != in.DefinitionHash {
			return invalidf("snapshots[%d].definition_hash %q does not match report definition_hash %q",
				i, snapshot.DefinitionHash, in.DefinitionHash)
		}
		// 契约已把周期规范化成 `YYYY-MM-DD`，字典序即日期序。
		if snapshot.PeriodStart < in.WindowStart || snapshot.PeriodEnd > in.WindowEnd {
			return invalidf("snapshots[%d] period %s..%s is outside window %s..%s",
				i, snapshot.PeriodStart, snapshot.PeriodEnd, in.WindowStart, in.WindowEnd)
		}
		if seen[snapshot.SnapshotID] {
			return invalidf("snapshots[%d].snapshot_id %s appears twice（同一快照只能出现一次）", i, snapshot.SnapshotID)
		}
		seen[snapshot.SnapshotID] = true
	}

	if err := validateActualVsExpectedEvidence("tca_evidence", in.TCAEvidence); err != nil {
		return err
	}
	if err := validateActualVsExpectedEvidence("drift_evidence", in.DriftEvidence); err != nil {
		return err
	}

	if in.Attribution != nil {
		for i, class := range in.Attribution.AttributedTo {
			if !class.Valid() {
				return invalidf("attribution.attributed_to[%d] %q is not one of cost / timing / constraint / approximation",
					i, class)
			}
		}
		if err := validateActualVsExpectedEvidence("attribution.evidence", in.Attribution.Evidence); err != nil {
			return err
		}
	}
	return nil
}

// validateActualVsExpectedEvidence 校验证据引用（nil 合法；给了就必须可寻址 + 带指纹）。
func validateActualVsExpectedEvidence(field string, evidence *ActualVsExpectedEvidence) error {
	if evidence == nil {
		return nil
	}
	ref := strings.TrimSpace(evidence.ReportRef)
	if ref == "" || !strings.Contains(ref, "://") {
		return invalidf("%s.report_ref %q must be an addressable coordinate (scheme://...)", field, evidence.ReportRef)
	}
	if err := requireLowerHex(field+".report_hash", evidence.ReportHash, 64); err != nil {
		return err
	}
	return nil
}

// sortedAttributions 去重并按名字升序输出（不改变调用方切片）。
func sortedAttributions(classes []dualrun.Attribution) []dualrun.Attribution {
	seen := make(map[dualrun.Attribution]bool, len(classes))
	out := make([]dualrun.Attribution, 0, len(classes))
	for _, class := range classes {
		if seen[class] {
			continue
		}
		seen[class] = true
		out = append(out, class)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// sortedKeys 把集合渲染成升序切片。
func sortedKeys(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for key := range set {
		out = append(out, key)
	}
	sort.Strings(out)
	return out
}

// ActualVsExpectedReportHash 计算报告体的规范化指纹（结构体 canonical 再哈希）。
func ActualVsExpectedReportHash(payload ActualVsExpectedPayload) (string, error) {
	return hashJSON(payload)
}

// ActualVsExpectedReportHashFromBody 对**已存报告体**做同一口径的指纹。
//
// 反解回 `ActualVsExpectedPayload` 再哈希：JSONB 的键序 / 空白差异被结构体重新规范化
// 掉，重放与首次写入必然同值。
func ActualVsExpectedReportHashFromBody(body json.RawMessage) (string, error) {
	var payload ActualVsExpectedPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		return "", fmt.Errorf("actual_vs_expected report body is not decodable: %w", err)
	}
	return ActualVsExpectedReportHash(payload)
}

// actualVsExpectedParamsHash 派生请求侧幂等键成分：身份 + 窗口 + 生成元数据 + 口径。
func actualVsExpectedParamsHash(payload ActualVsExpectedPayload) (string, error) {
	return hashJSON(struct {
		PaperID        string `json:"paper_id"`
		DefinitionHash string `json:"definition_hash"`
		WindowStart    string `json:"window_start"`
		WindowEnd      string `json:"window_end"`
		GeneratedBy    string `json:"generated_by"`
		GeneratedAt    string `json:"generated_at"`
		Caliber        string `json:"caliber"`
	}{
		PaperID:        payload.PaperID,
		DefinitionHash: payload.DefinitionHash,
		WindowStart:    payload.WindowStart,
		WindowEnd:      payload.WindowEnd,
		GeneratedBy:    payload.GeneratedBy,
		GeneratedAt:    payload.GeneratedAt,
		Caliber:        payload.Caliber,
	})
}

// actualVsExpectedInputHash 派生「被汇总的事实」的指纹：规范化快照 + 三个证据章节。
//
// 用**规范化后**的载荷（不是原始输入）：同一份内容换书写顺序不应产生第二份报告。
func actualVsExpectedInputHash(payload ActualVsExpectedPayload) (string, error) {
	return hashJSON(struct {
		Snapshots   []monitor.ActualVsExpected         `json:"snapshots"`
		TCA         ActualVsExpectedTCASection         `json:"tca"`
		Drift       ActualVsExpectedDriftSection       `json:"drift"`
		Attribution ActualVsExpectedAttributionSection `json:"attribution"`
	}{
		Snapshots:   payload.Snapshots,
		TCA:         payload.Summary.TCA,
		Drift:       payload.Summary.Drift,
		Attribution: payload.Summary.Attribution,
	})
}

// ActualVsExpectedReport 把五维快照持久化成内容寻址报告（V3.0 M3b T9）。
//
// 同步、确定性、幂等：同输入第二次调用返回**已存的**同一份报告（同 report_id、
// 同 report_ref、同 report_hash），不重算、不再落行。
func (s *Service) ActualVsExpectedReport(ctx context.Context, in ActualVsExpectedInput) (ActualVsExpectedSubmission, error) {
	payload, err := BuildActualVsExpectedReport(in)
	if err != nil {
		return ActualVsExpectedSubmission{}, err
	}
	paramsHash, err := actualVsExpectedParamsHash(payload)
	if err != nil {
		return ActualVsExpectedSubmission{}, err
	}
	inputHash, err := actualVsExpectedInputHash(payload)
	if err != nil {
		return ActualVsExpectedSubmission{}, err
	}
	if rep, ok, err := s.replay(ctx, payload.PaperID, TypeActualVsExpected, paramsHash, inputHash, nil); err != nil {
		return ActualVsExpectedSubmission{}, err
	} else if ok {
		return actualVsExpectedSubmission(rep)
	}
	rep, err := s.finishSync(ctx, payload.PaperID, TypeActualVsExpected, paramsHash, inputHash, nil, payload)
	if err != nil {
		return ActualVsExpectedSubmission{}, err
	}
	return actualVsExpectedSubmission(rep)
}

// actualVsExpectedSubmission 从已存报告派生回执坐标（重放与首次共用同一段代码）。
func actualVsExpectedSubmission(rep Report) (ActualVsExpectedSubmission, error) {
	hash, err := ActualVsExpectedReportHashFromBody(rep.Body)
	if err != nil {
		return ActualVsExpectedSubmission{}, err
	}
	return ActualVsExpectedSubmission{
		Report:     rep,
		ReportRef:  ActualVsExpectedReportRef(rep.ReportID),
		ReportHash: hash,
	}, nil
}

// GetActualVsExpectedReport 是只读回读：按 `report_ref` 取回报告，并复算 `report_hash`。
//
// `report_hash` 从**已存报告体**派生（不是另存的一份），所以回读路径与写入路径
// 不可能给出两种指纹。ref 指向别的报告族 / 别的报告类型 ⇒ 视作不存在。
func (s *Service) GetActualVsExpectedReport(ctx context.Context, reportRef string) (ActualVsExpectedReportView, error) {
	id, err := ActualVsExpectedReportIDFromRef(reportRef)
	if err != nil {
		return ActualVsExpectedReportView{}, err
	}
	rep, err := s.store.GetReport(ctx, id)
	if err != nil {
		if errors.Is(err, ErrReportNotFound) {
			return ActualVsExpectedReportView{}, fmt.Errorf("%w: %s", ErrReportNotFound, reportRef)
		}
		return ActualVsExpectedReportView{}, err
	}
	if rep.AnalysisType != TypeActualVsExpected {
		return ActualVsExpectedReportView{}, fmt.Errorf("%w: %s is a %s report, not %s",
			ErrReportNotFound, id, rep.AnalysisType, TypeActualVsExpected)
	}
	if rep.Status != ReportCompleted || len(rep.Body) == 0 {
		return ActualVsExpectedReportView{}, fmt.Errorf("%w: %s is %s", ErrReportNotReady, id, rep.Status)
	}
	hash, err := ActualVsExpectedReportHashFromBody(rep.Body)
	if err != nil {
		return ActualVsExpectedReportView{}, err
	}
	return ActualVsExpectedReportView{
		Report:     rep,
		ReportRef:  ActualVsExpectedReportRef(id),
		ReportHash: hash,
	}, nil
}
