package analysis

// V3.0 M3b T9 的领域层用例：五维报告的内容寻址身份、指纹稳定性、跨快照汇总、
// 「未归因不得宣称一致」「缺证据如实 unavailable」「伪造快照被契约拒」。
//
// wire 面（POST → GET 按 report_ref 回读）见 internal/httpapi/actual_vs_expected_report_test.go。

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/ruoxizhnya/tellurion-contracts/dualrun"
	"github.com/ruoxizhnya/tellurion-contracts/monitor"
)

const (
	// avsPaperID 是被监控的 ForwardPaper 身份（报告 run_id 列）。
	avsPaperID = "paper-2026w50"
	// avsDefinitionHash 是被监控策略的定义坐标（64 位小写 hex）。
	avsDefinitionHash = "3333333333333333333333333333333333333333333333333333333333333333"
	// avsOtherDefinitionHash 是另一条定义（用于「快照定义与报告不一致」的负例）。
	avsOtherDefinitionHash = "4444444444444444444444444444444444444444444444444444444444444444"
	// avsActualHash / avsExpectedHash 是两侧维度的内容指纹。
	avsActualHash   = "5555555555555555555555555555555555555555555555555555555555555555"
	avsExpectedHash = "6666666666666666666666666666666666666666666666666666666666666666"
)

// avsMetric 构造一个两侧都有值的指标对（delta 由两侧派生，契约要求自洽）。
func avsMetric(name string, actual, expected float64, status monitor.ToleranceStatus) monitor.MetricPair {
	delta := actual - expected
	return monitor.MetricPair{Name: name, Actual: &actual, Expected: &expected, Delta: &delta, ToleranceStatus: status}
}

// avsPresent 构造一条 `present` 维（两侧坐标 + 指纹 + 至少一个指标对）。
func avsPresent(name string, metrics ...monitor.MetricPair) monitor.Dimension {
	return monitor.Dimension{
		Name:         name,
		Status:       monitor.DimensionPresent,
		ActualRef:    "analysis://paper/" + name + "/actual",
		ActualHash:   avsActualHash,
		ExpectedRef:  "analysis://paper/" + name + "/expected",
		ExpectedHash: avsExpectedHash,
		Metrics:      metrics,
	}
}

// avsWithinDimensions 是五维全 `present`、全部 `within` 的基座（按 name 升序书写）。
func avsWithinDimensions() []monitor.Dimension {
	return []monitor.Dimension{
		avsPresent("exposure", avsMetric("net_exposure", 0.52, 0.52, monitor.ToleranceWithin)),
		avsPresent("fills", avsMetric("fill_count", 12, 12, monitor.ToleranceWithin)),
		avsPresent("returns", avsMetric("total_return", 0.021, 0.021, monitor.ToleranceWithin)),
		avsPresent("risk", avsMetric("max_drawdown", -0.031, -0.031, monitor.ToleranceWithin)),
		avsPresent("stability", avsMetric("sharpe", 1.20, 1.20, monitor.ToleranceWithin)),
	}
}

// avsExceededDimensions 是「收益超差」的五维（其余维在容差内）。
func avsExceededDimensions() []monitor.Dimension {
	dimensions := avsWithinDimensions()
	dimensions[2] = avsPresent("returns", avsMetric("total_return", 0.031, 0.020, monitor.ToleranceExceeded))
	return dimensions
}

// avsUnavailableDimensions 是「稳定性维读不到」的五维（该维不得带任何数值）。
func avsUnavailableDimensions() []monitor.Dimension {
	dimensions := avsWithinDimensions()
	dimensions[4] = monitor.Dimension{
		Name:    "stability",
		Status:  monitor.DimensionUnavailable,
		Metrics: []monitor.MetricPair{},
		Reason:  "stability snapshot was not produced for the day",
	}
	return dimensions
}

// avsSnapshot 用契约自带的派生方法填好 `snapshot_id` / `content_hash`。
func avsSnapshot(t *testing.T, periodStart, periodEnd string, dimensions []monitor.Dimension, coverage monitor.Coverage, unresolved []string) monitor.ActualVsExpected {
	t.Helper()
	if unresolved == nil {
		unresolved = []string{}
	}
	snapshot := monitor.ActualVsExpected{
		DefinitionHash: avsDefinitionHash,
		PeriodStart:    periodStart,
		PeriodEnd:      periodEnd,
		Dimensions:     dimensions,
		Coverage:       coverage,
		Unresolved:     unresolved,
	}
	id, err := snapshot.ComputeSnapshotID()
	if err != nil {
		t.Fatalf("ComputeSnapshotID: %v", err)
	}
	snapshot.SnapshotID = id
	hash, err := snapshot.ComputeContentHash()
	if err != nil {
		t.Fatalf("ComputeContentHash: %v", err)
	}
	snapshot.ContentHash = hash
	return snapshot
}

// avsTestInput 是「两天都一致」的基输入。
func avsTestInput(t *testing.T) ActualVsExpectedInput {
	t.Helper()
	return ActualVsExpectedInput{
		PaperID:        avsPaperID,
		DefinitionHash: avsDefinitionHash,
		WindowStart:    "2026-12-01",
		WindowEnd:      "2026-12-03",
		GeneratedBy:    "analytics:test",
		GeneratedAt:    "2026-12-08T00:00:00Z",
		Snapshots: []monitor.ActualVsExpected{
			avsSnapshot(t, "2026-12-01", "2026-12-01", avsWithinDimensions(), monitor.CoverageComplete, nil),
			avsSnapshot(t, "2026-12-02", "2026-12-02", avsWithinDimensions(), monitor.CoverageComplete, nil),
		},
	}
}

// avsDecode 把已存报告体反解成报告载荷。
func avsDecode(t *testing.T, body []byte) ActualVsExpectedPayload {
	t.Helper()
	var payload ActualVsExpectedPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	return payload
}

// TestActualVsExpectedReportCarriesSnapshotsAndSummary：报告体必须带快照原文（可复算）、
// 逐快照汇总、五维覆盖计数、容差分布与窗口结论；缺 TCA / 漂移 / 归因时三节如实
// `unavailable`（带 reason），不得省略成「没有问题」。
func TestActualVsExpectedReportCarriesSnapshotsAndSummary(t *testing.T) {
	svc := newTestService(t, Options{})
	sub, err := svc.ActualVsExpectedReport(context.Background(), avsTestInput(t))
	if err != nil {
		t.Fatalf("ActualVsExpectedReport: %v", err)
	}
	if sub.Report.AnalysisType != TypeActualVsExpected || sub.Report.Status != ReportCompleted {
		t.Fatalf("report = %+v", sub.Report)
	}
	if sub.Report.RunID != avsPaperID {
		t.Fatalf("run_id = %q, want paper_id", sub.Report.RunID)
	}
	if sub.ReportRef != "analysis://actual-vs-expected-reports/"+sub.Report.ReportID {
		t.Fatalf("report_ref = %q", sub.ReportRef)
	}
	if len(sub.ReportHash) != 64 || !isHex(sub.ReportHash) {
		t.Fatalf("report_hash = %q（want 64 位小写 hex）", sub.ReportHash)
	}

	payload := avsDecode(t, sub.Report.Body)
	if payload.Caliber != ActualVsExpectedCaliber {
		t.Fatalf("caliber = %q", payload.Caliber)
	}
	if payload.PaperID != avsPaperID || payload.DefinitionHash != avsDefinitionHash {
		t.Fatalf("报告体坐标 = %+v", payload)
	}
	if len(payload.Snapshots) != 2 || payload.Snapshots[0].PeriodStart != "2026-12-01" ||
		payload.Snapshots[1].PeriodStart != "2026-12-02" {
		t.Fatalf("snapshots = %+v（必须按周期升序）", payload.Snapshots)
	}
	// 快照原文进报告体 ⇒ 回读方可逐条复核（契约派生字段与内容一致）。
	for _, snapshot := range payload.Snapshots {
		if err := snapshot.Validate(); err != nil {
			t.Fatalf("报告体里的快照过不了契约校验：%v", err)
		}
	}

	summary := payload.Summary
	if summary.SnapshotCount != 2 || len(summary.Snapshots) != 2 {
		t.Fatalf("snapshot 计数 = %+v", summary)
	}
	if summary.Coverage != monitor.CoverageComplete {
		t.Fatalf("coverage = %q, want complete", summary.Coverage)
	}
	if summary.Conclusion != dualrun.ConclusionConsistent {
		t.Fatalf("窗口结论 = %q, want consistent", summary.Conclusion)
	}
	if summary.Tolerance.Within != 10 || summary.Tolerance.Exceeded != 0 || summary.Tolerance.Unavailable != 0 {
		t.Fatalf("容差分布 = %+v（两天 × 五维各一条指标对）", summary.Tolerance)
	}
	if len(summary.Dimensions) != 5 {
		t.Fatalf("五维汇总 = %+v", summary.Dimensions)
	}
	for _, dimension := range summary.Dimensions {
		if dimension.Present != 2 || dimension.Metrics != 2 || dimension.Within != 2 {
			t.Fatalf("维度汇总 %s = %+v（want present=2 / metrics=2 / within=2）", dimension.Name, dimension)
		}
	}
	if summary.Dimensions[0].Name != "returns" {
		t.Fatalf("五维汇总顺序 = %+v（want 按设计 §4.2 的 returns / exposure / fills / risk / stability）", summary.Dimensions)
	}
	if len(summary.Unresolved) != 0 {
		t.Fatalf("unresolved = %v，want 空集", summary.Unresolved)
	}

	for name, section := range map[string]struct {
		status monitor.DimensionStatus
		reason string
	}{
		"tca":         {summary.TCA.Status, summary.TCA.Reason},
		"drift":       {summary.Drift.Status, summary.Drift.Reason},
		"attribution": {summary.Attribution.Status, summary.Attribution.Reason},
	} {
		if section.status != monitor.DimensionUnavailable {
			t.Fatalf("%s.status = %q, want unavailable", name, section.status)
		}
		if strings.TrimSpace(section.reason) == "" {
			t.Fatalf("%s.reason 必填（缺证据必须说明为什么，不得省略成「没有问题」）", name)
		}
	}
	if summary.TCA.Summary != nil {
		t.Fatalf("tca 不可用时不得带数值：%+v", summary.TCA.Summary)
	}
	if summary.Attribution.AttributedTo == nil {
		t.Fatalf("attribution.attributed_to 必须写成空数组 []（nil 在 wire 上是 null）")
	}

	// 报告指纹必须等于「报告体 canonical 再哈希」（与 M3a 同一口径），回读可复算。
	want, err := hashJSON(payload)
	if err != nil {
		t.Fatalf("hashJSON: %v", err)
	}
	if sub.ReportHash != want {
		t.Fatalf("report_hash = %q，报告体复算 = %q（指纹必须是报告体的 sha256）", sub.ReportHash, want)
	}

	stored, err := svc.GetReport(context.Background(), sub.Report.ReportID)
	if err != nil {
		t.Fatalf("GetReport: %v", err)
	}
	if string(stored.Body) != string(sub.Report.Body) {
		t.Fatalf("回读报告体与回执不一致")
	}
}

// TestActualVsExpectedReportHashIsDeterministic：同输入两次指纹相等；把快照序与
// 维度内指标序打乱后仍是同一份报告（集合语义，不信书写顺序）。
func TestActualVsExpectedReportHashIsDeterministic(t *testing.T) {
	first, err := BuildActualVsExpectedReport(avsTestInput(t))
	if err != nil {
		t.Fatalf("BuildActualVsExpectedReport: %v", err)
	}
	second, err := BuildActualVsExpectedReport(avsTestInput(t))
	if err != nil {
		t.Fatalf("BuildActualVsExpectedReport: %v", err)
	}
	firstHash, err := ActualVsExpectedReportHash(first)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	secondHash, err := ActualVsExpectedReportHash(second)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	if firstHash != secondHash {
		t.Fatalf("同输入两次指纹漂移：%q ≠ %q", firstHash, secondHash)
	}

	// 打乱书写顺序：快照倒置、维度内指标倒置。
	shuffled := avsTestInput(t)
	shuffled.Snapshots[0], shuffled.Snapshots[1] = shuffled.Snapshots[1], shuffled.Snapshots[0]
	for i := range shuffled.Snapshots {
		for d := range shuffled.Snapshots[i].Dimensions {
			metrics := shuffled.Snapshots[i].Dimensions[d].Metrics
			if len(metrics) > 1 {
				metrics[0], metrics[1] = metrics[1], metrics[0]
			}
		}
	}
	reordered, err := BuildActualVsExpectedReport(shuffled)
	if err != nil {
		t.Fatalf("BuildActualVsExpectedReport(shuffled): %v", err)
	}
	reorderedHash, err := ActualVsExpectedReportHash(reordered)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	if reorderedHash != firstHash {
		t.Fatalf("书写顺序改变了报告指纹：%q ≠ %q", reorderedHash, firstHash)
	}

	// 服务层同键：同一份内容（书写顺序不同）复用同一 report_id。
	svc := newTestService(t, Options{})
	subA, err := svc.ActualVsExpectedReport(context.Background(), avsTestInput(t))
	if err != nil {
		t.Fatalf("first: %v", err)
	}
	subB, err := svc.ActualVsExpectedReport(context.Background(), shuffled)
	if err != nil {
		t.Fatalf("second: %v", err)
	}
	if subA.Report.ReportID != subB.Report.ReportID || subA.ReportHash != subB.ReportHash {
		t.Fatalf("书写顺序改变了报告身份：%q/%q vs %q/%q",
			subA.Report.ReportID, subA.ReportHash, subB.Report.ReportID, subB.ReportHash)
	}
}

// TestActualVsExpectedUnattributedExceedIsInconclusive：存在超差且没有任何归因覆盖 ⇒
// 顶层结论只能是 `inconclusive`；给了四类归因后才是 `inconsistent_attributed`。
// 任一快照不可用 ⇒ 顶层 `unavailable`（缺输入不得宣称一致）。
func TestActualVsExpectedUnattributedExceedIsInconclusive(t *testing.T) {
	in := avsTestInput(t)
	in.Snapshots = []monitor.ActualVsExpected{
		avsSnapshot(t, "2026-12-01", "2026-12-01", avsWithinDimensions(), monitor.CoverageComplete, nil),
		avsSnapshot(t, "2026-12-02", "2026-12-02", avsExceededDimensions(), monitor.CoverageComplete, nil),
	}
	payload, err := BuildActualVsExpectedReport(in)
	if err != nil {
		t.Fatalf("BuildActualVsExpectedReport: %v", err)
	}
	if payload.Summary.Tolerance.Exceeded != 1 {
		t.Fatalf("容差分布 = %+v，want 1 条超差", payload.Summary.Tolerance)
	}
	if payload.Summary.Conclusion != dualrun.ConclusionInconclusive {
		t.Fatalf("窗口结论 = %q, want %q（未归因不得宣称一致）",
			payload.Summary.Conclusion, dualrun.ConclusionInconclusive)
	}
	if payload.Summary.Attribution.Status != monitor.DimensionUnavailable {
		t.Fatalf("归因章节 = %+v，want unavailable", payload.Summary.Attribution)
	}

	// 给了归因（四类闭集）⇒ 超差已归因。
	attributed := in
	attributed.Attribution = &ActualVsExpectedAttributionInput{
		AttributedTo: []dualrun.Attribution{dualrun.AttributionTiming, dualrun.AttributionCost},
	}
	payload, err = BuildActualVsExpectedReport(attributed)
	if err != nil {
		t.Fatalf("BuildActualVsExpectedReport(attributed): %v", err)
	}
	if payload.Summary.Conclusion != dualrun.ConclusionInconsistentAttributed {
		t.Fatalf("窗口结论 = %q, want inconsistent_attributed", payload.Summary.Conclusion)
	}
	if got := payload.Summary.Attribution.AttributedTo; len(got) != 2 ||
		got[0] != dualrun.AttributionCost || got[1] != dualrun.AttributionTiming {
		t.Fatalf("归因类别 = %v（want 去重升序 cost / timing）", got)
	}

	// 任一快照不可用 ⇒ 窗口不可用（即使没有超差）。
	unavailable := avsTestInput(t)
	unavailable.Snapshots = []monitor.ActualVsExpected{
		avsSnapshot(t, "2026-12-01", "2026-12-01", avsWithinDimensions(), monitor.CoverageComplete, nil),
		avsSnapshot(t, "2026-12-02", "2026-12-02", avsUnavailableDimensions(), monitor.CoverageUnavailable, nil),
	}
	payload, err = BuildActualVsExpectedReport(unavailable)
	if err != nil {
		t.Fatalf("BuildActualVsExpectedReport(unavailable): %v", err)
	}
	if payload.Summary.Coverage != monitor.CoverageUnavailable {
		t.Fatalf("窗口 coverage = %q, want unavailable", payload.Summary.Coverage)
	}
	if payload.Summary.Conclusion != dualrun.ConclusionUnavailable {
		t.Fatalf("窗口结论 = %q, want unavailable", payload.Summary.Conclusion)
	}
	if payload.Summary.Dimensions[4].Unavailable != 1 || payload.Summary.Dimensions[4].Present != 1 {
		t.Fatalf("stability 维度汇总 = %+v（want present=1 / unavailable=1）", payload.Summary.Dimensions[4])
	}
}

// TestActualVsExpectedMissingEvidenceIsUnavailable：TCA / 漂移 / 归因缺输入必须
// 如实 `unavailable`；给了逐笔分解时**复用** `BuildTCAReport`（口径与数值都来自既有实现）。
func TestActualVsExpectedMissingEvidenceIsUnavailable(t *testing.T) {
	in := avsTestInput(t)
	payload, err := BuildActualVsExpectedReport(in)
	if err != nil {
		t.Fatalf("BuildActualVsExpectedReport: %v", err)
	}
	if payload.Summary.TCA.Status != monitor.DimensionUnavailable || payload.Summary.TCA.Summary != nil {
		t.Fatalf("TCA 章节 = %+v（缺输入不得带数值）", payload.Summary.TCA)
	}
	if payload.Summary.Drift.Status != monitor.DimensionUnavailable {
		t.Fatalf("漂移章节 = %+v", payload.Summary.Drift)
	}

	withTCA := avsTestInput(t)
	withTCA.TCARecords = tcaFixtureRecords()
	payload, err = BuildActualVsExpectedReport(withTCA)
	if err != nil {
		t.Fatalf("BuildActualVsExpectedReport(tca): %v", err)
	}
	want, err := BuildTCAReport(withTCA.TCARecords)
	if err != nil {
		t.Fatalf("BuildTCAReport: %v", err)
	}
	section := payload.Summary.TCA
	if section.Status != monitor.DimensionPresent || section.Summary == nil {
		t.Fatalf("TCA 章节 = %+v（给了逐笔分解必须 present）", section)
	}
	if section.Summary.Caliber != TCACaliberID || section.Summary.Fills != want.Summary.Fills ||
		section.Summary.Usable != want.Summary.Usable ||
		section.Summary.TotalBps != want.Summary.TotalBps ||
		section.Summary.Known != want.Summary.Known {
		t.Fatalf("TCA 汇总 = %+v，want 既有 BuildTCAReport 的 %+v", section.Summary, want.Summary)
	}

	// 只有证据引用、没有逐笔分解：section present，但没有本报告复算的数字。
	evidenceOnly := avsTestInput(t)
	evidenceOnly.TCAEvidence = &ActualVsExpectedEvidence{
		ReportRef:  "analysis://reports/tca-2026w50",
		ReportHash: "7777777777777777777777777777777777777777777777777777777777777777",
	}
	payload, err = BuildActualVsExpectedReport(evidenceOnly)
	if err != nil {
		t.Fatalf("BuildActualVsExpectedReport(evidence): %v", err)
	}
	if payload.Summary.TCA.Status != monitor.DimensionPresent || payload.Summary.TCA.Summary != nil {
		t.Fatalf("TCA 章节 = %+v（只有证据引用时不得复算数字）", payload.Summary.TCA)
	}
	if payload.Summary.TCA.Evidence == nil || payload.Summary.TCA.Evidence.ReportRef != "analysis://reports/tca-2026w50" {
		t.Fatalf("TCA 证据引用 = %+v", payload.Summary.TCA.Evidence)
	}
}

// TestActualVsExpectedRejectsInvalidInput：身份 / 窗口 / 元数据 / 伪造快照 / 证据引用 /
// 归因枚举的越界一律拒（错误点名缺项），不用默认值补齐。
func TestActualVsExpectedRejectsInvalidInput(t *testing.T) {
	cases := map[string]func(*ActualVsExpectedInput){
		"missing paper_id":    func(in *ActualVsExpectedInput) { in.PaperID = "" },
		"bad definition hash": func(in *ActualVsExpectedInput) { in.DefinitionHash = "not-hex" },
		"bad window_start":    func(in *ActualVsExpectedInput) { in.WindowStart = "2026/12/01" },
		"window_start after end": func(in *ActualVsExpectedInput) {
			in.WindowStart, in.WindowEnd = "2026-12-09", "2026-12-01"
		},
		"missing generated_by": func(in *ActualVsExpectedInput) { in.GeneratedBy = " " },
		"generated_at not Z":   func(in *ActualVsExpectedInput) { in.GeneratedAt = "2026-12-08T08:00:00+08:00" },
		"generated_at subsecs": func(in *ActualVsExpectedInput) { in.GeneratedAt = "2026-12-08T00:00:00.500Z" },
		"empty snapshots":      func(in *ActualVsExpectedInput) { in.Snapshots = nil },
		"definition mismatch": func(in *ActualVsExpectedInput) {
			in.DefinitionHash = avsOtherDefinitionHash
		},
		"snapshot outside window": func(in *ActualVsExpectedInput) {
			in.Snapshots[0].PeriodStart, in.Snapshots[0].PeriodEnd = "2026-11-30", "2026-11-30"
		},
		"duplicate snapshot": func(in *ActualVsExpectedInput) {
			in.Snapshots[1] = in.Snapshots[0]
		},
		"forged content hash": func(in *ActualVsExpectedInput) {
			in.Snapshots[0].ContentHash = avsActualHash
		},
		"forged snapshot id": func(in *ActualVsExpectedInput) {
			in.Snapshots[0].SnapshotID = avsExpectedHash[:32]
		},
		"missing dimension": func(in *ActualVsExpectedInput) {
			in.Snapshots[0].Dimensions = in.Snapshots[0].Dimensions[:4]
		},
		"unavailable with metrics": func(in *ActualVsExpectedInput) {
			in.Snapshots[1].Dimensions[4] = monitor.Dimension{
				Name:    "stability",
				Status:  monitor.DimensionUnavailable,
				Metrics: []monitor.MetricPair{avsMetric("sharpe", 1.2, 1.2, monitor.ToleranceWithin)},
				Reason:  "unreachable",
			}
		},
		"tca evidence without hash": func(in *ActualVsExpectedInput) {
			in.TCAEvidence = &ActualVsExpectedEvidence{ReportRef: "analysis://reports/x"}
		},
		"tca evidence not addressable": func(in *ActualVsExpectedInput) {
			in.TCAEvidence = &ActualVsExpectedEvidence{
				ReportRef:  "reports/x",
				ReportHash: avsActualHash,
			}
		},
		"unknown attribution class": func(in *ActualVsExpectedInput) {
			in.Attribution = &ActualVsExpectedAttributionInput{
				AttributedTo: []dualrun.Attribution{"regime"},
			}
		},
		"bad tca record": func(in *ActualVsExpectedInput) {
			in.TCARecords = []TCARecord{{FillID: "F-1", Symbol: "", Side: "buy"}}
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			in := avsTestInput(t)
			mutate(&in)
			if _, err := BuildActualVsExpectedReport(in); err == nil {
				t.Fatalf("非法输入被接受，want error")
			}
		})
	}
}

// TestActualVsExpectedReportRefAddressable：`report_ref` 必须带 `://` 且能被本服务按
// ref 取回同一份报告；别的报告族 / 别的报告类型的 ref 一律当不存在。
func TestActualVsExpectedReportRefAddressable(t *testing.T) {
	svc := newTestService(t, Options{})
	sub, err := svc.ActualVsExpectedReport(context.Background(), avsTestInput(t))
	if err != nil {
		t.Fatalf("ActualVsExpectedReport: %v", err)
	}
	if !strings.Contains(sub.ReportRef, "://") {
		t.Fatalf("report_ref = %q 必须含 ://", sub.ReportRef)
	}

	view, err := svc.GetActualVsExpectedReport(context.Background(), sub.ReportRef)
	if err != nil {
		t.Fatalf("GetActualVsExpectedReport: %v", err)
	}
	if view.Report.ReportID != sub.Report.ReportID || view.ReportHash != sub.ReportHash {
		t.Fatalf("按 ref 回读的坐标 = %+v，want %+v", view, sub)
	}
	if string(view.Report.Body) != string(sub.Report.Body) {
		t.Fatalf("按 ref 回读的报告体与首次不一致")
	}

	// 别的报告族的 ref：不解析成「某个报告的 id」。
	if _, err := svc.GetActualVsExpectedReport(context.Background(),
		"analysis://dual-run-diff-reports/"+sub.Report.ReportID); err == nil {
		t.Fatalf("别的报告族 ref 被接受，want error")
	}
	// ref 指向既有但类型不同的报告：视作不存在。
	if err := svc.store.PutReport(context.Background(), Report{
		ReportID:       "not-an-avs-report",
		RunID:          "r1",
		AnalysisType:   TypeMetrics,
		Status:         ReportCompleted,
		MetricsVersion: MetricsVersion,
		Body:           json.RawMessage(`{}`),
	}); err != nil {
		t.Fatalf("PutReport: %v", err)
	}
	if _, err := svc.GetActualVsExpectedReport(context.Background(),
		ActualVsExpectedReportRef("not-an-avs-report")); !errors.Is(err, ErrReportNotFound) {
		t.Fatalf("类型不符的 ref 错误 = %v, want ErrReportNotFound", err)
	}
}

// TestActualVsExpectedReplayDoesNotReland：同输入第二次调用走重放，不重复落行，
// 回执坐标与首次逐字节一致；换一天的事实 ⇒ 新报告。
func TestActualVsExpectedReplayDoesNotReland(t *testing.T) {
	store := &countingStore{Memory: NewMemory()}
	svc := newTestService(t, Options{Store: store})

	first, err := svc.ActualVsExpectedReport(context.Background(), avsTestInput(t))
	if err != nil {
		t.Fatalf("first: %v", err)
	}
	second, err := svc.ActualVsExpectedReport(context.Background(), avsTestInput(t))
	if err != nil {
		t.Fatalf("second: %v", err)
	}
	if store.puts != 1 {
		t.Fatalf("PutReport 调了 %d 次，want 1（同键重放不再落行）", store.puts)
	}
	if first.Report.ReportID != second.Report.ReportID ||
		first.ReportRef != second.ReportRef || first.ReportHash != second.ReportHash {
		t.Fatalf("重放坐标漂移：%+v / %+v", first, second)
	}

	changed := avsTestInput(t)
	changed.Snapshots[1] = avsSnapshot(t, "2026-12-02", "2026-12-02", avsExceededDimensions(), monitor.CoverageComplete, nil)
	third, err := svc.ActualVsExpectedReport(context.Background(), changed)
	if err != nil {
		t.Fatalf("third: %v", err)
	}
	if third.ReportHash == first.ReportHash {
		t.Fatalf("快照事实变了但报告指纹没变（改了内容却没换 hash）")
	}
	if third.Report.ReportID == first.Report.ReportID {
		t.Fatalf("快照事实变了但复用了同一 report_id")
	}
}
