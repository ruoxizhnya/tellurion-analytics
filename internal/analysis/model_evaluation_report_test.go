package analysis

// V3.0 M4 T5 的领域层用例（`ANA-V3-M4-INCREMENT-REPORT`）：扣费后增量 / 漂移 / 归因
// 的内容寻址报告。
//
// 钉住四件事：
//  1. **扣费后净增量由本仓算**（core 只给基线 / 模型两侧的 `total_return` 与证据坐标）；
//  2. **同输入两次报告 hash 相等**（跨进程 / 跨 Store 都不掺时钟）；
//  3. **无归因 ⇒ `inconclusive`**，不得标 `passed`；
//  4. **漂移只渲染 core 的 `ref/hash`**（core 判不了就如实 `unavailable`，不折成「没有漂移」）。
//
// wire 面（POST → GET 按 report_ref 回读）见 internal/httpapi/model_evaluation_report_test.go。

import (
	"context"
	"encoding/json"
	"math"
	"testing"

	"github.com/ruoxizhnya/tellurion-contracts/dualrun"
	"github.com/ruoxizhnya/tellurion-contracts/model"
	"github.com/ruoxizhnya/tellurion-contracts/monitor"
)

const (
	meEvalID          = "0123456789abcdef0123456789abcdef"
	meArtifactHash    = "1111111111111111111111111111111111111111111111111111111111111111"
	meDefinitionHash  = "aaaa1111aaaa1111aaaa1111aaaa1111aaaa1111aaaa1111aaaa1111aaaa1111"
	meBaselineRef     = "report://core/baseline/deterministic/v1"
	meProtocolRef     = "protocol://research/trials/t-42"
	meBaselineHash    = "2222222222222222222222222222222222222222222222222222222222222222"
	meModelHash       = "3333333333333333333333333333333333333333333333333333333333333333"
	meDriftHash       = "4444444444444444444444444444444444444444444444444444444444444444"
	meAttributionHash = "5555555555555555555555555555555555555555555555555555555555555555"
)

// meEvidence 构造一条可寻址证据坐标。
func meEvidence(ref, hash string) *ModelEvaluationEvidence {
	return &ModelEvaluationEvidence{ReportRef: ref, ReportHash: hash}
}

// meMetrics 构造 core 已算好的一侧指标（本仓只渲染，不重算）。
func meMetrics(ref, hash string, totalReturn float64, oos ...model.OOSMetric) *ModelEvaluationMetrics {
	return &ModelEvaluationMetrics{ReportRef: ref, ReportHash: hash, TotalReturn: totalReturn, OOSMetrics: oos}
}

// meTCARecords 造 n 笔「可用且分项可判定」的账本记录：total 15bps = timing 10 + impact 3 + residual 2。
func meTCARecords(n int) []TCARecord {
	records := make([]TCARecord, 0, n)
	for i := 0; i < n; i++ {
		records = append(records, TCARecord{
			FillID:        "fill-" + string(rune('a'+i)),
			Symbol:        "600000",
			Sector:        "bank",
			Side:          "buy",
			Quantity:      100,
			Notional:      100000,
			FilledAt:      baseDate.AddDate(0, 0, i),
			ArrivalPrice:  10,
			TotalBps:      15,
			FeeBps:        5,
			TimingBps:     10,
			ImpactBps:     3,
			ResidualBps:   2,
			TimingKnown:   true,
			ImpactKnown:   true,
			ResidualKnown: true,
		})
	}
	return records
}

// meAttribution 构造一条有覆盖的归因输入（复用既有归因词表与报告体）。
func meAttribution() *ModelEvaluationAttribution {
	benchmarkReturn := 0.10
	return &ModelEvaluationAttribution{
		AttributedTo: []dualrun.Attribution{dualrun.AttributionCost, dualrun.AttributionTiming},
		Payload: &AttributionPayload{
			Method:          "brinson",
			Contributions:   []Contribution{{Name: "bank", Contribution: 0.05}},
			Residual:        0,
			TotalReturn:     0.15,
			BenchmarkReturn: &benchmarkReturn,
		},
		Evidence: meEvidence("analysis://actual-vs-expected-reports/attr-1", meAttributionHash),
	}
}

// meInput 是「基线 10% / 模型 15% / 成本 15bps / 有归因 / 有漂移」的基输入。
func meInput() ModelEvaluationInput {
	return ModelEvaluationInput{
		EvalID:         meEvalID,
		ArtifactHash:   meArtifactHash,
		DefinitionHash: meDefinitionHash,
		BaselineRef:    meBaselineRef,
		ProtocolRef:    meProtocolRef,
		WindowStart:    "2026-11-01",
		WindowEnd:      "2026-11-30",
		GeneratedBy:    "agent:analytics-test",
		GeneratedAt:    "2026-12-08T00:00:00Z",
		Baseline:       meMetrics(meBaselineRef, meBaselineHash, 0.10),
		Model: meMetrics("report://core/model/run-7", meModelHash, 0.15,
			model.OOSMetric{Name: "max_drawdown", Value: 0.08},
			model.OOSMetric{Name: "sharpe", Value: 1.4}),
		TCARecords:  meTCARecords(6),
		TCAEvidence: meEvidence("report://core/tca/w49", meDriftHash),
		Drift: &ModelEvaluationDrift{
			ReportRef:  "report://analytics/drift/w49",
			ReportHash: meDriftHash,
		},
		Attribution: meAttribution(),
	}
}

// meFloatPtr 取一个 float64 的指针（可空字段用）。
func meFloatPtr(v float64) *float64 { return &v }

// meDecode 把已存报告体反解成报告载荷。
func meDecode(t *testing.T, body []byte) ModelEvaluationPayload {
	t.Helper()
	var payload ModelEvaluationPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	return payload
}

// meNear 比较浮点（报告里的增量是十进制输入算出来的，用 1e-9 容差）。
func meNear(got, want float64) bool { return math.Abs(got-want) < 1e-9 }

// TestNetOfCostIncrementReport：扣费后净增量 = (model_return − baseline_return) − cost_bps/10000，
// 由本仓计算；报告坐标固定、可回读、可复算。
func TestNetOfCostIncrementReport(t *testing.T) {
	svc := newTestService(t, Options{})
	first, err := svc.ModelEvaluationReport(context.Background(), meInput())
	if err != nil {
		t.Fatalf("ModelEvaluationReport: %v", err)
	}
	if first.Report.AnalysisType != TypeModelEvaluation || first.Report.Status != ReportCompleted {
		t.Fatalf("report = %+v", first.Report)
	}
	// 报告主体是策略定义上的模型评估（与 lifecycle / run_evidence 的 definition 主体同源）。
	if first.Report.RunID != meDefinitionHash {
		t.Fatalf("run_id = %q, want definition_hash", first.Report.RunID)
	}
	if first.ReportRef != "analysis://model-evaluation-reports/"+first.Report.ReportID {
		t.Fatalf("report_ref = %q", first.ReportRef)
	}
	if len(first.ReportHash) != 64 || !isHex(first.ReportHash) {
		t.Fatalf("report_hash = %q（want 64 位小写 hex）", first.ReportHash)
	}

	payload := meDecode(t, first.Report.Body)
	if payload.Caliber != ModelEvaluationCaliber {
		t.Fatalf("caliber = %q", payload.Caliber)
	}
	// 两侧指标原样渲染（core 是唯一指标口径，本仓不重算）。
	if payload.Summary.Baseline.Status != monitor.DimensionPresent ||
		payload.Summary.Model.Status != monitor.DimensionPresent {
		t.Fatalf("baseline/model 章节 = %+v / %+v", payload.Summary.Baseline, payload.Summary.Model)
	}
	if payload.Summary.Baseline.TotalReturn == nil || !meNear(*payload.Summary.Baseline.TotalReturn, 0.10) {
		t.Fatalf("baseline.total_return = %v, want 0.10（只渲染 core 的值）", payload.Summary.Baseline.TotalReturn)
	}
	if payload.Summary.Model.TotalReturn == nil || !meNear(*payload.Summary.Model.TotalReturn, 0.15) {
		t.Fatalf("model.total_return = %v, want 0.15", payload.Summary.Model.TotalReturn)
	}

	// 成本：来自既有 TCA 实现（成交额加权总成本 15bps），不是本文件另写一套。
	cost := payload.Summary.Cost
	if cost.Status != monitor.DimensionPresent || cost.TotalBps == nil || !meNear(*cost.TotalBps, 15) {
		t.Fatalf("cost 章节 = %+v", cost)
	}
	if cost.FeeBps == nil || !meNear(*cost.FeeBps, 5) {
		t.Fatalf("cost.fee_bps = %v, want 5（TCA 费用单列）", cost.FeeBps)
	}

	// 扣费后净增量：(0.15 − 0.10) − 15/10000 = 0.0485。
	increment := payload.Summary.Increment
	if increment.GrossIncrement == nil || !meNear(*increment.GrossIncrement, 0.05) {
		t.Fatalf("gross_increment = %v, want 0.05", increment.GrossIncrement)
	}
	if increment.NetOfCostIncrement == nil || !meNear(*increment.NetOfCostIncrement, 0.0485) {
		t.Fatalf("net_of_cost_increment = %v, want 0.0485", increment.NetOfCostIncrement)
	}

	// 契约形状的评估结论必须自洽（含 `content_hash` 复算）。
	eval := payload.Evaluation
	if err := eval.Validate(); err != nil {
		t.Fatalf("报告内 evaluation 过不了契约校验：%v", err)
	}
	if eval.Verdict != model.VerdictPassed {
		t.Fatalf("verdict = %q, want passed（有成本、有归因、有 OOS 指标、增量 > 0）", eval.Verdict)
	}
	if eval.NetOfCostIncrement == nil || !meNear(*eval.NetOfCostIncrement, 0.0485) {
		t.Fatalf("evaluation.net_of_cost_increment = %v", eval.NetOfCostIncrement)
	}

	// 同输入第二次：同一份报告（不重算、不再落行）。
	second, err := svc.ModelEvaluationReport(context.Background(), meInput())
	if err != nil {
		t.Fatalf("second ModelEvaluationReport: %v", err)
	}
	if second.Report.ReportID != first.Report.ReportID || second.ReportHash != first.ReportHash {
		t.Fatalf("同输入两次报告不同：%s/%s vs %s/%s",
			first.Report.ReportID, first.ReportHash, second.Report.ReportID, second.ReportHash)
	}

	// 换一个进程 / Store（时钟不同）也必须是同一份：报告身份不掺生成时刻。
	other := newTestService(t, Options{})
	third, err := other.ModelEvaluationReport(context.Background(), meInput())
	if err != nil {
		t.Fatalf("third ModelEvaluationReport: %v", err)
	}
	if third.Report.ReportID != first.Report.ReportID || third.ReportHash != first.ReportHash {
		t.Fatalf("换 Store 后报告身份漂移：%s vs %s", first.ReportHash, third.ReportHash)
	}

	// 报告可被 T3/T2 引用：按 report_ref 回读，hash 从已存报告体复算且相等。
	view, err := svc.GetModelEvaluationReport(context.Background(), first.ReportRef)
	if err != nil {
		t.Fatalf("GetModelEvaluationReport: %v", err)
	}
	if view.ReportHash != first.ReportHash || view.ReportRef != first.ReportRef {
		t.Fatalf("回读坐标漂移：%s/%s", view.ReportRef, view.ReportHash)
	}
	if _, err := ModelEvaluationReportIDFromRef(first.ReportRef); err != nil {
		t.Fatalf("ReportIDFromRef: %v", err)
	}
}

// TestIncrementReportWithoutAttributionIsInconclusive：增量未归因 ⇒ 只能 `inconclusive`，
// **不得**标 `passed`（设计 §8.2：`inconclusive` 不得进入晋级）。
func TestIncrementReportWithoutAttributionIsInconclusive(t *testing.T) {
	svc := newTestService(t, Options{})
	input := meInput()
	input.Attribution = nil

	sub, err := svc.ModelEvaluationReport(context.Background(), input)
	if err != nil {
		t.Fatalf("ModelEvaluationReport: %v", err)
	}
	payload := meDecode(t, sub.Report.Body)
	if payload.Evaluation.Verdict == model.VerdictPassed {
		t.Fatalf("无归因却标 passed：%+v", payload.Evaluation)
	}
	if payload.Evaluation.Verdict != model.VerdictInconclusive {
		t.Fatalf("verdict = %q, want inconclusive", payload.Evaluation.Verdict)
	}
	if payload.Evaluation.Reason == "" {
		t.Fatal("inconclusive 必须写 reason")
	}
	if payload.Summary.Attribution.Status != monitor.DimensionUnavailable ||
		payload.Summary.Attribution.Reason == "" {
		t.Fatalf("归因章节 = %+v（缺输入必须 unavailable + reason）", payload.Summary.Attribution)
	}
	// 增量本身仍如实给出（不可判定 ≠ 没有数字）。
	if payload.Summary.Increment.NetOfCostIncrement == nil {
		t.Fatal("增量可算时必须给出数值，不得因为没有归因就抹掉")
	}
	if err := payload.Evaluation.Validate(); err != nil {
		t.Fatalf("inconclusive 报告过不了契约校验：%v", err)
	}
}

// TestIncrementReportWithoutCostIsInconclusive：扣费口径缺失 ⇒ 扣费后增量算不出 ⇒ `inconclusive`。
func TestIncrementReportWithoutCostIsInconclusive(t *testing.T) {
	svc := newTestService(t, Options{})
	input := meInput()
	input.TCARecords = nil
	input.TCAEvidence = nil

	sub, err := svc.ModelEvaluationReport(context.Background(), input)
	if err != nil {
		t.Fatalf("ModelEvaluationReport: %v", err)
	}
	payload := meDecode(t, sub.Report.Body)
	if payload.Evaluation.Verdict != model.VerdictInconclusive {
		t.Fatalf("verdict = %q, want inconclusive（缺成本输入不得 passed）", payload.Evaluation.Verdict)
	}
	if payload.Summary.Cost.Status != monitor.DimensionUnavailable {
		t.Fatalf("cost 章节 = %+v，want unavailable", payload.Summary.Cost)
	}
	if payload.Summary.Increment.NetOfCostIncrement != nil {
		t.Fatalf("缺成本时不得给出扣费后增量：%v", *payload.Summary.Increment.NetOfCostIncrement)
	}
	// 显式成本口径（bps）是另一条合法输入。
	input.CostBps = meFloatPtr(12)
	sub, err = svc.ModelEvaluationReport(context.Background(), input)
	if err != nil {
		t.Fatalf("explicit cost ModelEvaluationReport: %v", err)
	}
	payload = meDecode(t, sub.Report.Body)
	if payload.Summary.Cost.Status != monitor.DimensionPresent ||
		payload.Summary.Increment.NetOfCostIncrement == nil ||
		!meNear(*payload.Summary.Increment.NetOfCostIncrement, 0.05-12.0/10000.0) {
		t.Fatalf("显式成本口径未生效：%+v / %+v", payload.Summary.Cost, payload.Summary.Increment)
	}
}

// TestDriftReportRecomputable：漂移章节只渲染 core 的 `ref/hash`，core 判不了就如实
// `unavailable`（不得折成「没有漂移」），`report_hash` 可从已存报告体复算。
func TestDriftReportRecomputable(t *testing.T) {
	svc := newTestService(t, Options{})
	sub, err := svc.ModelEvaluationReport(context.Background(), meInput())
	if err != nil {
		t.Fatalf("ModelEvaluationReport: %v", err)
	}
	payload := meDecode(t, sub.Report.Body)
	drift := payload.Summary.Drift
	if drift.Status != monitor.DimensionPresent || drift.Evidence == nil {
		t.Fatalf("drift 章节 = %+v", drift)
	}
	if drift.Evidence.ReportRef != "report://analytics/drift/w49" || drift.Evidence.ReportHash != meDriftHash {
		t.Fatalf("drift 证据被改写：%+v（只许原样渲染 core 的 ref/hash）", drift.Evidence)
	}

	fromBody, err := ModelEvaluationReportHashFromBody(sub.Report.Body)
	if err != nil {
		t.Fatalf("ModelEvaluationReportHashFromBody: %v", err)
	}
	if fromBody != sub.ReportHash {
		t.Fatalf("回读复算漂移：%s != %s", fromBody, sub.ReportHash)
	}

	// core 判不了：`unavailable_reason` 原样保留，不带证据坐标。
	input := meInput()
	input.Drift = &ModelEvaluationDrift{UnavailableReason: "core 漂移读数上游 503"}
	sub2, err := svc.ModelEvaluationReport(context.Background(), input)
	if err != nil {
		t.Fatalf("unavailable drift ModelEvaluationReport: %v", err)
	}
	payload = meDecode(t, sub2.Report.Body)
	if payload.Summary.Drift.Status != monitor.DimensionUnavailable || payload.Summary.Drift.Evidence != nil {
		t.Fatalf("drift 章节 = %+v（判不了必须 unavailable 且无坐标）", payload.Summary.Drift)
	}
	if payload.Summary.Drift.Reason != "core 漂移读数上游 503" {
		t.Fatalf("drift.reason = %q（core 的说法必须原样保留）", payload.Summary.Drift.Reason)
	}

	// 给了 ref 却不给 hash = 引用一份无法复核的证据 ⇒ 拒。
	broken := meInput()
	broken.Drift = &ModelEvaluationDrift{ReportRef: "report://analytics/drift/w49"}
	if _, err := svc.ModelEvaluationReport(context.Background(), broken); err == nil {
		t.Fatal("只给 drift.report_ref 不给 report_hash 必须被拒")
	}
}

// TestIncrementReportUnavailableCarriesNoNumbers：两侧指标读不到 ⇒ `unavailable`，
// 且**不带任何数值**（契约形状的硬约束，不折 0）。
func TestIncrementReportUnavailableCarriesNoNumbers(t *testing.T) {
	svc := newTestService(t, Options{})
	input := meInput()
	input.Model = nil

	sub, err := svc.ModelEvaluationReport(context.Background(), input)
	if err != nil {
		t.Fatalf("ModelEvaluationReport: %v", err)
	}
	payload := meDecode(t, sub.Report.Body)
	eval := payload.Evaluation
	if eval.Verdict != model.VerdictUnavailable {
		t.Fatalf("verdict = %q, want unavailable", eval.Verdict)
	}
	if eval.NetOfCostIncrement != nil || len(eval.OOSMetrics) != 0 || eval.OOSMetrics == nil {
		t.Fatalf("unavailable 不得带数值 / 指标必须写成空数组：%+v", eval)
	}
	if eval.Reason == "" {
		t.Fatal("unavailable 必须写 reason")
	}
	if payload.Summary.Increment.GrossIncrement != nil || payload.Summary.Increment.NetOfCostIncrement != nil {
		t.Fatalf("增量章节 = %+v（读不到不得给数）", payload.Summary.Increment)
	}
	if err := eval.Validate(); err != nil {
		t.Fatalf("unavailable 报告过不了契约校验：%v", err)
	}
}

// TestIncrementReportOOSMetricsNormalized：OOS 指标书写顺序不改变报告身份（规范化排序），
// 重名指标一律拒（同一指标只能有一条）。
func TestIncrementReportOOSMetricsNormalized(t *testing.T) {
	svc := newTestService(t, Options{})
	first, err := svc.ModelEvaluationReport(context.Background(), meInput())
	if err != nil {
		t.Fatalf("ModelEvaluationReport: %v", err)
	}

	input := meInput()
	input.Model.OOSMetrics = []model.OOSMetric{
		{Name: "sharpe", Value: 1.4},
		{Name: "max_drawdown", Value: 0.08},
	}
	reordered, err := svc.ModelEvaluationReport(context.Background(), input)
	if err != nil {
		t.Fatalf("reordered ModelEvaluationReport: %v", err)
	}
	if reordered.ReportHash != first.ReportHash {
		t.Fatalf("书写顺序改变了报告身份：%s != %s", reordered.ReportHash, first.ReportHash)
	}
	payload := meDecode(t, reordered.Report.Body)
	if len(payload.Evaluation.OOSMetrics) != 2 || payload.Evaluation.OOSMetrics[0].Name != "max_drawdown" {
		t.Fatalf("oos_metrics 未按 name 升序规范化：%+v", payload.Evaluation.OOSMetrics)
	}

	dup := meInput()
	dup.Model.OOSMetrics = []model.OOSMetric{{Name: "sharpe", Value: 1}, {Name: "sharpe", Value: 2}}
	if _, err := svc.ModelEvaluationReport(context.Background(), dup); err == nil {
		t.Fatal("重名 oos_metrics 必须被拒")
	}
}

// TestIncrementReportRejectsMalformedInput：身份 / 坐标 / 时刻 / 归因词表都是 fail-closed。
func TestIncrementReportRejectsMalformedInput(t *testing.T) {
	svc := newTestService(t, Options{})
	cases := map[string]func(in *ModelEvaluationInput){
		"eval_id":            func(in *ModelEvaluationInput) { in.EvalID = "not-hex" },
		"artifact_hash":      func(in *ModelEvaluationInput) { in.ArtifactHash = "zz" },
		"definition_hash":    func(in *ModelEvaluationInput) { in.DefinitionHash = "" },
		"baseline_ref":       func(in *ModelEvaluationInput) { in.BaselineRef = "no-scheme" },
		"protocol_ref":       func(in *ModelEvaluationInput) { in.ProtocolRef = "" },
		"window":             func(in *ModelEvaluationInput) { in.WindowEnd = "2026-10-01" },
		"generated_by":       func(in *ModelEvaluationInput) { in.GeneratedBy = " " },
		"generated_at":       func(in *ModelEvaluationInput) { in.GeneratedAt = "2026-12-08T00:00:00.123Z" },
		"baseline evidence":  func(in *ModelEvaluationInput) { in.Baseline.ReportHash = "short" },
		"baseline oos":       func(in *ModelEvaluationInput) { in.Baseline.OOSMetrics = []model.OOSMetric{{Name: "sharpe", Value: 1}} },
		"attribution class":  func(in *ModelEvaluationInput) { in.Attribution.AttributedTo = []dualrun.Attribution{"alpha"} },
		"attribution method": func(in *ModelEvaluationInput) { in.Attribution.Payload = &AttributionPayload{Method: "magic"} },
		"cost both sources": func(in *ModelEvaluationInput) {
			in.CostBps = meFloatPtr(1)
		},
	}
	for name, mutate := range cases {
		input := meInput()
		mutate(&input)
		if _, err := svc.ModelEvaluationReport(context.Background(), input); err == nil {
			t.Errorf("%s: 畸形输入必须被拒", name)
		}
	}
}
