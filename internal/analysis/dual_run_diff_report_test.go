package analysis

// V3.0 M3a T4 的领域层用例：报告身份（内容寻址）、指纹稳定性、四类归因覆盖、
// 「未归因不得宣称一致」与「不可用原样保留」在报告面上的表现。
//
// wire 面（POST → GET 按 report_ref 回读）见 internal/httpapi/dual_run_diff_report_test.go。

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/ruoxizhnya/tellurion-contracts/dualrun"
)

const (
	// dualRunTestID 是 32 位小写 hex 的双跑标识。
	dualRunTestID = "0123456789abcdef0123456789abcdef"
	// dualRunTestCandidateHash / dualRunTestAuthorityHash 是两条链的定义坐标。
	dualRunTestCandidateHash = "1111111111111111111111111111111111111111111111111111111111111111"
	dualRunTestAuthorityHash = "2222222222222222222222222222222222222222222222222222222222222222"
)

// okChain 构造一条「当日正常运行」的链事实。
func okChain(chainID, runID string, equity float64, decisionIDs ...string) dualrun.ChainDay {
	value := equity
	return dualrun.ChainDay{
		ChainID:     chainID,
		RunID:       runID,
		DecisionIDs: decisionIDs,
		Equity:      &value,
		FillCount:   len(decisionIDs),
		Status:      dualrun.ChainStatusOK,
	}
}

// dailyRecord 把两条链与一条结论折成契约日账行（形状合法由契约保证）。
//
// 每条链给两个决策号：一是贴近真实日账，二是让「决策号书写顺序不改变指纹」有可验证
// 的素材（契约把 decision_ids 当集合）。
func dailyRecord(tradingDay string, diff dualrun.DiffConclusion) dualrun.DailyRecord {
	candidate := okChain("candidate", "cand-"+tradingDay, 101.5,
		"d-"+tradingDay+"-a", "d-"+tradingDay+"-b")
	authority := okChain("authority", "auth-"+tradingDay, 101.0,
		"d-"+tradingDay+"-a", "d-"+tradingDay+"-b")
	return dualrun.DailyRecord{
		DualRunID:  dualRunTestID,
		TradingDay: tradingDay,
		Candidate:  candidate,
		Authority:  authority,
		Diff:       diff,
	}
}

// consistentDiff 是「差异在声明容差内」的当日结论。
func consistentDiff() dualrun.DiffConclusion {
	return dualrun.DiffConclusion{Conclusion: dualrun.ConclusionConsistent}
}

// attributedDiff 是「超差且已归因」的当日结论（两条超差、两类归因）。
func attributedDiff() dualrun.DiffConclusion {
	return dualrun.DiffConclusion{
		Conclusion: dualrun.ConclusionInconsistentAttributed,
		ExceedItems: []dualrun.ExceedItem{
			{Dimension: dualrun.DimensionReturns, Metric: "total_return", Actual: 0.031, Expected: 0.020, Delta: 0.011},
			{Dimension: dualrun.DimensionFills, Metric: "fill_count", Actual: 12, Expected: 10, Delta: 2},
		},
		AttributedTo: []dualrun.Attribution{dualrun.AttributionCost, dualrun.AttributionTiming},
	}
}

// inconclusiveDiff 是「超差但没有归因」的当日结论。
func inconclusiveDiff() dualrun.DiffConclusion {
	return dualrun.DiffConclusion{
		Conclusion: dualrun.ConclusionInconclusive,
		ExceedItems: []dualrun.ExceedItem{
			{Dimension: dualrun.DimensionReturns, Metric: "total_return", Actual: 0.031, Expected: 0.020, Delta: 0.011},
		},
		Reason: "candidate 与 authority 的收益差没有可复核的归因证据",
	}
}

// unavailableRecord 是「候选链当日不可用」的日账行（净值必须是 null，不得折 0）。
func unavailableRecord(tradingDay string) dualrun.DailyRecord {
	rec := dailyRecord(tradingDay, dualrun.DiffConclusion{
		Conclusion: dualrun.ConclusionUnavailable,
		Reason:     "candidate chain did not run",
	})
	rec.Candidate = dualrun.ChainDay{
		ChainID: "candidate",
		Status:  dualrun.ChainStatusUnavailable,
		Reason:  "no candidate forward-paper run for the day",
	}
	return rec
}

// dualRunDiffTestInput 是「一天一致 + 一天已归因」的基输入。
func dualRunDiffTestInput() DualRunDiffInput {
	return DualRunDiffInput{
		DualRunID:               dualRunTestID,
		CandidateDefinitionHash: dualRunTestCandidateHash,
		AuthorityDefinitionHash: dualRunTestAuthorityHash,
		ToleranceRef:            "dual_run_tolerance/v1:" + diffTestHash,
		WindowStart:             "2026-12-01",
		WindowEnd:               "2026-12-03",
		GeneratedBy:             "analytics:test",
		GeneratedAt:             "2026-12-08T00:00:00Z",
		Days: []dualrun.DailyRecord{
			dailyRecord("2026-12-01", consistentDiff()),
			dailyRecord("2026-12-02", attributedDiff()),
		},
	}
}

// TestDualRunDiffReportCarriesInputAndSummary：报告体必须同时带输入坐标、逐日记录
// （含契约行指纹）与汇总（计数 / 逐条超差 / 四类归因覆盖 / 窗口结论）。
func TestDualRunDiffReportCarriesInputAndSummary(t *testing.T) {
	svc := newTestService(t, Options{})
	sub, err := svc.DualRunDiff(context.Background(), dualRunDiffTestInput())
	if err != nil {
		t.Fatalf("DualRunDiff: %v", err)
	}
	if sub.Report.AnalysisType != TypeDualRunDiff || sub.Report.Status != ReportCompleted {
		t.Fatalf("report = %+v", sub.Report)
	}
	if sub.Report.RunID != dualRunTestID {
		t.Fatalf("run_id = %q, want dual_run_id", sub.Report.RunID)
	}
	if sub.ReportRef != "analysis://dual-run-diff-reports/"+sub.Report.ReportID {
		t.Fatalf("report_ref = %q", sub.ReportRef)
	}
	if len(sub.ReportHash) != 64 || !isHex(sub.ReportHash) {
		t.Fatalf("report_hash = %q（want 64 位小写 hex）", sub.ReportHash)
	}

	var payload DualRunDiffPayload
	if err := json.Unmarshal(sub.Report.Body, &payload); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if payload.Caliber != DualRunDiffCaliber {
		t.Fatalf("caliber = %q", payload.Caliber)
	}
	if payload.DualRunID != dualRunTestID || payload.ToleranceRef != "dual_run_tolerance/v1:"+diffTestHash {
		t.Fatalf("报告体坐标 = %+v", payload)
	}
	if len(payload.Days) != 2 || payload.Days[0].TradingDay != "2026-12-01" || payload.Days[1].TradingDay != "2026-12-02" {
		t.Fatalf("days = %+v（必须按交易日升序）", payload.Days)
	}
	for _, day := range payload.Days {
		if len(day.DayHash) != 64 {
			t.Fatalf("day_hash = %q（want 契约行指纹）", day.DayHash)
		}
	}

	summary := payload.Summary
	if summary.Days != 2 || summary.Consistent != 1 || summary.InconsistentAttributed != 1 {
		t.Fatalf("summary counts = %+v", summary)
	}
	if summary.ExceedCount != 2 || len(summary.ExceedItems) != 2 {
		t.Fatalf("exceed items = %+v", summary.ExceedItems)
	}
	if summary.ExceedItems[0].TradingDay != "2026-12-02" ||
		summary.ExceedItems[0].Dimension != dualrun.DimensionFills ||
		summary.ExceedItems[0].Metric != "fill_count" {
		t.Fatalf("exceed_items 未按 (trading_day, dimension, metric) 输出：%+v", summary.ExceedItems)
	}
	coverage := summary.AttributionCoverage
	if coverage.Cost != 1 || coverage.Timing != 1 || coverage.Constraint != 0 || coverage.Approximation != 0 {
		t.Fatalf("归因覆盖 = %+v", coverage)
	}
	if len(coverage.Unused) != 2 || coverage.Unused[0] != dualrun.AttributionConstraint ||
		coverage.Unused[1] != dualrun.AttributionApproximation {
		t.Fatalf("unused classes = %v（want constraint / approximation）", coverage.Unused)
	}
	if summary.Conclusion != dualrun.ConclusionInconsistentAttributed {
		t.Fatalf("窗口结论 = %q, want %q", summary.Conclusion, dualrun.ConclusionInconsistentAttributed)
	}

	// 已存报告与回执是同一份：身份派生自 store，不是内存里的另一份拷贝。
	stored, err := svc.GetReport(context.Background(), sub.Report.ReportID)
	if err != nil {
		t.Fatalf("GetReport: %v", err)
	}
	if string(stored.Body) != string(sub.Report.Body) {
		t.Fatalf("回读报告体与回执不一致")
	}
}

// TestDualRunDiffReportHashIsDeterministic：同输入两次指纹相等；把日账行、决策号、
// 超差条目的书写顺序打乱后仍是同一份报告（集合语义，不信书写顺序）。
func TestDualRunDiffReportHashIsDeterministic(t *testing.T) {
	first, err := BuildDualRunDiffReport(dualRunDiffTestInput())
	if err != nil {
		t.Fatalf("BuildDualRunDiffReport: %v", err)
	}
	second, err := BuildDualRunDiffReport(dualRunDiffTestInput())
	if err != nil {
		t.Fatalf("BuildDualRunDiffReport: %v", err)
	}
	firstHash, err := DualRunDiffReportHash(first)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	secondHash, err := DualRunDiffReportHash(second)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	if firstHash != secondHash {
		t.Fatalf("同输入两次指纹漂移：%q ≠ %q", firstHash, secondHash)
	}

	// 打乱书写顺序：日序倒置、决策号倒置、超差条目倒置、归因倒置。
	shuffled := dualRunDiffTestInput()
	shuffled.Days[0], shuffled.Days[1] = shuffled.Days[1], shuffled.Days[0]
	for i := range shuffled.Days {
		ids := shuffled.Days[i].Candidate.DecisionIDs
		ids[0], ids[1] = ids[1], ids[0]
		ids = shuffled.Days[i].Authority.DecisionIDs
		ids[0], ids[1] = ids[1], ids[0]
		if len(shuffled.Days[i].Diff.ExceedItems) > 1 {
			items := shuffled.Days[i].Diff.ExceedItems
			items[0], items[1] = items[1], items[0]
		}
		if len(shuffled.Days[i].Diff.AttributedTo) > 1 {
			classes := shuffled.Days[i].Diff.AttributedTo
			classes[0], classes[1] = classes[1], classes[0]
		}
	}
	reordered, err := BuildDualRunDiffReport(shuffled)
	if err != nil {
		t.Fatalf("BuildDualRunDiffReport(shuffled): %v", err)
	}
	reorderedHash, err := DualRunDiffReportHash(reordered)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	if reorderedHash != firstHash {
		t.Fatalf("书写顺序改变了报告指纹：%q ≠ %q", reorderedHash, firstHash)
	}
}

// TestDualRunDiffUnattributedExceedIsInconclusive：有超差但没有归因 ⇒ 该日与整个
// 窗口都只能是 `inconclusive`，**不得**因为其他日一致而宣称 `consistent`。
func TestDualRunDiffUnattributedExceedIsInconclusive(t *testing.T) {
	in := dualRunDiffTestInput()
	in.Days = []dualrun.DailyRecord{
		dailyRecord("2026-12-01", consistentDiff()),
		dailyRecord("2026-12-02", inconclusiveDiff()),
	}
	svc := newTestService(t, Options{})
	sub, err := svc.DualRunDiff(context.Background(), in)
	if err != nil {
		t.Fatalf("DualRunDiff: %v", err)
	}
	var payload DualRunDiffPayload
	if err := json.Unmarshal(sub.Report.Body, &payload); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if payload.Summary.Conclusion != dualrun.ConclusionInconclusive {
		t.Fatalf("窗口结论 = %q, want %q（未归因不得宣称一致）",
			payload.Summary.Conclusion, dualrun.ConclusionInconclusive)
	}
	if payload.Summary.Inconclusive != 1 || payload.Summary.Consistent != 1 {
		t.Fatalf("summary counts = %+v", payload.Summary)
	}
	day := payload.Days[1]
	if day.Conclusion != dualrun.ConclusionInconclusive {
		t.Fatalf("超差日的结论 = %q, want inconclusive", day.Conclusion)
	}
	if len(day.ExceedItems) != 1 || len(day.AttributedTo) != 0 {
		t.Fatalf("超差日 = %+v（必须保留超差条目、归因为空）", day)
	}
}

// TestDualRunDiffUnavailableDayIsPreserved：任一链不可用 ⇒ 该日原样保留
// `unavailable`（净值是 null，不折算 0），窗口结论也不得判一致。
func TestDualRunDiffUnavailableDayIsPreserved(t *testing.T) {
	in := dualRunDiffTestInput()
	in.Days = []dualrun.DailyRecord{
		dailyRecord("2026-12-01", consistentDiff()),
		unavailableRecord("2026-12-02"),
	}
	payload, err := BuildDualRunDiffReport(in)
	if err != nil {
		t.Fatalf("BuildDualRunDiffReport: %v", err)
	}
	if payload.Summary.Unavailable != 1 || payload.Summary.Consistent != 1 {
		t.Fatalf("summary counts = %+v", payload.Summary)
	}
	day := payload.Days[1]
	if day.Conclusion != dualrun.ConclusionUnavailable {
		t.Fatalf("不可用日的结论 = %q, want unavailable", day.Conclusion)
	}
	if day.Candidate.Status != dualrun.ChainStatusUnavailable || day.Candidate.Equity != nil {
		t.Fatalf("不可用链 = %+v（净值必须是 null，不得折算 0）", day.Candidate)
	}
	if payload.Summary.Conclusion != dualrun.ConclusionUnavailable {
		t.Fatalf("窗口结论 = %q, want unavailable", payload.Summary.Conclusion)
	}
}

// TestDualRunDiffRejectsInvalidInput：身份 / 窗口 / 元数据 / 逐日记录的越界与未知
// 枚举一律拒（错误点名缺项），不用默认值补齐。
func TestDualRunDiffRejectsInvalidInput(t *testing.T) {
	cases := map[string]func(*DualRunDiffInput){
		"missing dual_run_id":        func(in *DualRunDiffInput) { in.DualRunID = "" },
		"uppercase dual_run_id":      func(in *DualRunDiffInput) { in.DualRunID = strings.ToUpper(dualRunTestID) },
		"short dual_run_id":          func(in *DualRunDiffInput) { in.DualRunID = dualRunTestID[:16] },
		"missing candidate hash":     func(in *DualRunDiffInput) { in.CandidateDefinitionHash = "" },
		"missing tolerance_ref":      func(in *DualRunDiffInput) { in.ToleranceRef = " " },
		"bad window_start":           func(in *DualRunDiffInput) { in.WindowStart = "2026/12/01" },
		"window_start after end":     func(in *DualRunDiffInput) { in.WindowStart, in.WindowEnd = "2026-12-09", "2026-12-01" },
		"missing generated_by":       func(in *DualRunDiffInput) { in.GeneratedBy = "" },
		"generated_at not Z":         func(in *DualRunDiffInput) { in.GeneratedAt = "2026-12-08T08:00:00+08:00" },
		"generated_at with subsecs":  func(in *DualRunDiffInput) { in.GeneratedAt = "2026-12-08T00:00:00.500Z" },
		"empty days":                 func(in *DualRunDiffInput) { in.Days = nil },
		"day dual_run_id mismatch":   func(in *DualRunDiffInput) { in.Days[0].DualRunID = dualRunTestAuthorityHash[:32] },
		"day outside window":         func(in *DualRunDiffInput) { in.Days[0].TradingDay = "2026-11-30" },
		"duplicate trading_day":      func(in *DualRunDiffInput) { in.Days[1].TradingDay = in.Days[0].TradingDay },
		"unknown conclusion":         func(in *DualRunDiffInput) { in.Days[0].Diff.Conclusion = "roughly_consistent" },
		"consistent with exceed":     func(in *DualRunDiffInput) { in.Days[0].Diff.ExceedItems = attributedDiff().ExceedItems[:1] },
		"chain unavailable as ok":    func(in *DualRunDiffInput) { in.Days[0].Candidate.Status = dualrun.ChainStatusUnavailable },
		"attributed without classes": func(in *DualRunDiffInput) { in.Days[1].Diff.AttributedTo = nil },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			in := dualRunDiffTestInput()
			mutate(&in)
			if _, err := BuildDualRunDiffReport(in); err == nil {
				t.Fatalf("非法输入被接受，want error")
			}
		})
	}
}

// TestDualRunDiffReportRefAddressable：`report_ref` 必须带 `://` 且能被本服务按 ref
// 取回同一份报告；别的报告族的 ref / 别的报告类型的 ref 一律当不存在。
func TestDualRunDiffReportRefAddressable(t *testing.T) {
	svc := newTestService(t, Options{})
	sub, err := svc.DualRunDiff(context.Background(), dualRunDiffTestInput())
	if err != nil {
		t.Fatalf("DualRunDiff: %v", err)
	}
	if !strings.Contains(sub.ReportRef, "://") {
		t.Fatalf("report_ref = %q 必须含 ://", sub.ReportRef)
	}

	view, err := svc.GetDualRunDiffReport(context.Background(), sub.ReportRef)
	if err != nil {
		t.Fatalf("GetDualRunDiffReport: %v", err)
	}
	if view.Report.ReportID != sub.Report.ReportID || view.ReportHash != sub.ReportHash {
		t.Fatalf("按 ref 回读的坐标 = %+v，want %+v", view, sub)
	}
	if string(view.Report.Body) != string(sub.Report.Body) {
		t.Fatalf("按 ref 回读的报告体与首次不一致")
	}

	// 别的报告族的 ref：不解析成「某个报告的 id」。
	if _, err := svc.GetDualRunDiffReport(context.Background(),
		"analysis://walkforward-reports/"+sub.Report.ReportID); err == nil {
		t.Fatalf("别的报告族 ref 被接受，want error")
	}
	// ref 指向既有但类型不同的报告：视作不存在（不得按本报告形状解释）。
	if err := svc.store.PutReport(context.Background(), Report{
		ReportID:       "not-a-dual-run-report",
		RunID:          "r1",
		AnalysisType:   TypeMetrics,
		Status:         ReportCompleted,
		MetricsVersion: MetricsVersion,
		Body:           json.RawMessage(`{}`),
	}); err != nil {
		t.Fatalf("PutReport: %v", err)
	}
	if _, err := svc.GetDualRunDiffReport(context.Background(),
		DualRunDiffReportRef("not-a-dual-run-report")); !errors.Is(err, ErrReportNotFound) {
		t.Fatalf("类型不符的 ref 错误 = %v, want ErrReportNotFound", err)
	}
}

// TestDualRunDiffReplayDoesNotReland：同输入第二次调用走重放，不重复落行，
// 回执坐标与首次逐字节一致；换一天的事实 ⇒ 新报告。
func TestDualRunDiffReplayDoesNotReland(t *testing.T) {
	store := &countingStore{Memory: NewMemory()}
	svc := newTestService(t, Options{Store: store})

	first, err := svc.DualRunDiff(context.Background(), dualRunDiffTestInput())
	if err != nil {
		t.Fatalf("first: %v", err)
	}
	second, err := svc.DualRunDiff(context.Background(), dualRunDiffTestInput())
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

	changed := dualRunDiffTestInput()
	changed.Days[1].Candidate = okChain("candidate", "cand-2026-12-02", 104.5, "d-2026-12-02")
	third, err := svc.DualRunDiff(context.Background(), changed)
	if err != nil {
		t.Fatalf("third: %v", err)
	}
	if third.ReportHash == first.ReportHash {
		t.Fatalf("逐日事实变了但报告指纹没变（改了内容却没换 hash）")
	}
	if third.Report.ReportID == first.Report.ReportID {
		t.Fatalf("逐日事实变了但复用了同一 report_id")
	}
}
