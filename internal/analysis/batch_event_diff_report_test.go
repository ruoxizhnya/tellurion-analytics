package analysis

// V3.0 M2 T6a 的领域层用例：报告身份（内容寻址）、指纹（canonical 再哈希）、
// 幂等重放（不重复落行）与「未归因不得宣称一致」在**持久化面**上的表现。
//
// wire 面（POST → GET 回读）见 internal/httpapi/batch_event_diff_report_test.go。

import (
	"context"
	"encoding/json"
	"testing"
)

// diffReportInput 是「四条指标全有 delta、四类归因各覆盖一条」的合法输入。
func diffReportInput() DiffInput {
	in := diffTestInput()
	in.Attribution = diffTestAttributionAllFour()
	return in
}

// TestBatchEventDiffReportBodyCarriesInputAndOutput：报告体必须同时带输入坐标、
// 两侧指标、delta、未归因列表与结论（只存结论 = 把结论降级成断言）。
func TestBatchEventDiffReportBodyCarriesInputAndOutput(t *testing.T) {
	svc := newTestService(t, Options{})
	sub, err := svc.BatchEventDiff(context.Background(), diffReportInput())
	if err != nil {
		t.Fatalf("BatchEventDiff: %v", err)
	}
	if sub.Report.AnalysisType != TypeBatchEventDiff || sub.Report.Status != ReportCompleted {
		t.Fatalf("report = %+v", sub.Report)
	}
	if sub.Report.RunID != "batch-run-1" {
		t.Fatalf("run_id = %q, want batch_run_id", sub.Report.RunID)
	}
	if sub.ReportRef != "analysis://batch-event-diff-reports/"+sub.Report.ReportID {
		t.Fatalf("report_ref = %q", sub.ReportRef)
	}
	if len(sub.ReportHash) != 64 {
		t.Fatalf("report_hash = %q（want 64 位 hex）", sub.ReportHash)
	}

	var payload BatchEventDiffPayload
	if err := json.Unmarshal(sub.Report.Body, &payload); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if payload.DefinitionHash != diffTestHash || payload.BatchRunID != "batch-run-1" || payload.EventRunID != "event-run-1" {
		t.Fatalf("报告体坐标 = %+v", payload)
	}
	if payload.Caliber != BatchEventDiffCaliber || payload.Conclusion != DiffAttributed {
		t.Fatalf("caliber / conclusion = %q / %q", payload.Caliber, payload.Conclusion)
	}
	if len(payload.Deltas) != 4 || len(payload.Attributions) != 4 {
		t.Fatalf("deltas / attributions = %d / %d, want 4 / 4", len(payload.Deltas), len(payload.Attributions))
	}
	for i := 1; i < len(payload.Deltas); i++ {
		if payload.Deltas[i-1].Metric >= payload.Deltas[i].Metric {
			t.Fatalf("deltas 未按指标升序：%v", payload.Deltas)
		}
	}
	if payload.Unattributed == nil {
		t.Fatalf("unattributed 必须是 [] 而不是 null")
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

// TestBatchEventDiffReportHashIgnoresKeyOrder：`analysis.reports.body` 是 JSONB，
// 读写会重排键序 / 空白。指纹必须对这种重排不敏感（否则重放会把同一份报告判成「换了」）。
func TestBatchEventDiffReportHashIgnoresKeyOrder(t *testing.T) {
	svc := newTestService(t, Options{})
	sub, err := svc.BatchEventDiff(context.Background(), diffReportInput())
	if err != nil {
		t.Fatalf("BatchEventDiff: %v", err)
	}
	stored, err := svc.GetReport(context.Background(), sub.Report.ReportID)
	if err != nil {
		t.Fatalf("GetReport: %v", err)
	}
	// 模拟 JSONB 的一轮读写：解成 any 再序列化 ⇒ 键按字典序、空白不同，字节变了。
	var generic any
	if err := json.Unmarshal(stored.Body, &generic); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	reordered, err := json.Marshal(generic)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if string(reordered) == string(stored.Body) {
		t.Fatalf("用例前提不成立：重排后字节没变")
	}
	hash, err := BatchEventDiffReportHashFromBody(reordered)
	if err != nil {
		t.Fatalf("hash from reordered body: %v", err)
	}
	if hash != sub.ReportHash {
		t.Fatalf("键序重排后指纹漂移：%q ≠ %q", hash, sub.ReportHash)
	}
}

// TestBatchEventDiffReplayDoesNotReland：同输入第二次调用走重放，不重复落行，
// 且回执坐标与首次逐字节一致。
func TestBatchEventDiffReplayDoesNotReland(t *testing.T) {
	store := &countingStore{Memory: NewMemory()}
	svc := newTestService(t, Options{Store: store})

	first, err := svc.BatchEventDiff(context.Background(), diffReportInput())
	if err != nil {
		t.Fatalf("first: %v", err)
	}
	second, err := svc.BatchEventDiff(context.Background(), diffReportInput())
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
	if string(first.Report.Body) != string(second.Report.Body) {
		t.Fatalf("重放报告体不一致")
	}
}

// TestBatchEventDiffAttributionChangesIdentity：归因是报告身份的一部分——同一对
// run 换了归因（不同证据）就是新报告，不能复用旧结论。
func TestBatchEventDiffAttributionChangesIdentity(t *testing.T) {
	svc := newTestService(t, Options{})
	base, err := svc.BatchEventDiff(context.Background(), diffReportInput())
	if err != nil {
		t.Fatalf("base: %v", err)
	}
	in := diffReportInput()
	in.Attribution = nil // 零归因 ⇒ inconclusive，另一份报告
	unattributed, err := svc.BatchEventDiff(context.Background(), in)
	if err != nil {
		t.Fatalf("unattributed: %v", err)
	}
	if base.Report.ReportID == unattributed.Report.ReportID {
		t.Fatalf("归因不同的两份报告撞了同一个 report_id")
	}
	if base.ReportHash == unattributed.ReportHash {
		t.Fatalf("归因不同的两份报告撞了同一个 report_hash")
	}
}
