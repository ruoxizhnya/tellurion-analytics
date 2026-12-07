package httpapi

// WFA 报告出口的 wire 面：显式同步端点、200 + 坐标信封、409 不可覆盖、
// 拒绝时点名折号。业务判据本身在 internal/analysis（见 wfa_report_test.go），
// 这里只钉「调用方看到什么」。

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"tellurion-analytics/internal/analysis"
)

type stubWFAParents struct {
	parent analysis.WalkForwardParent
	getErr error
	setErr error
	sets   int
	last   string
}

func (s *stubWFAParents) Get(_ context.Context, _ string) (analysis.WalkForwardParent, error) {
	if s.getErr != nil {
		return analysis.WalkForwardParent{}, s.getErr
	}
	return s.parent, nil
}

func (s *stubWFAParents) SetReport(_ context.Context, _, ref, hash string) error {
	if s.setErr != nil {
		return s.setErr
	}
	s.sets++
	s.last = ref + "|" + hash
	return nil
}

type stubWFAMetrics struct {
	summary analysis.WalkForwardMetricsSummary
	calls   int
}

func (s *stubWFAMetrics) Aggregate(_ context.Context, _ []analysis.WalkForwardWindowMetrics) (analysis.WalkForwardMetricsSummary, error) {
	s.calls++
	return s.summary, nil
}

// wfaParentFixture 造一个两窗跑完的父记录（run id 与 sampleResult 的键对齐）。
func wfaParentFixture() analysis.WalkForwardParent {
	return analysis.WalkForwardParent{
		ParentJobID: "parent-1",
		Kind:        "walkforward",
		Status:      "completed",
		PlanHash:    "plan-hash-1",
		Total:       2,
		HasSummary:  true,
		Windows: []analysis.WalkForwardWindow{
			{Window: 1, TrainRunID: "t1", TestRunID: "e1", TrainStatus: analysis.ResultCompleted, TestStatus: analysis.ResultCompleted, Status: "completed"},
			{Window: 2, TrainRunID: "t2", TestRunID: "e2", TrainStatus: analysis.ResultCompleted, TestStatus: analysis.ResultCompleted, Status: "completed"},
		},
		TestWindowLock: json.RawMessage(`{"digest":"lock-1"}`),
		OOSStatus:      "locked",
		OOSValid:       true,
	}
}

func wfaSummaryFixture() analysis.WalkForwardMetricsSummary {
	return analysis.WalkForwardMetricsSummary{
		Windows: 2, AvgTestSharpe: 0.9, AvgTestReturn: 0.11, AvgTestMaxDrawdown: -0.07,
		PassRate: 0.5, StdTestSharpe: 0.3, OverallPass: true,
		OverfitScore: 0.35, ProbNoOverfit: 0.65, StabilityScore: 0.7,
		Folds: []analysis.WalkForwardFoldMetrics{{Index: 1}, {Index: 2}},
	}
}

func wfaOptions(parent *stubWFAParents, metrics *stubWFAMetrics) analysis.Options {
	return analysis.Options{
		Results: &stubReader{results: map[string]*analysis.BacktestResponse{
			"t1": sampleResult("t1"), "e1": sampleResult("e1"),
			"t2": sampleResult("t2"), "e2": sampleResult("e2"),
		}},
		WalkForwardParents: parent,
		WalkForwardMetrics: metrics,
	}
}

func decodeObject(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("decode response %s: %v", raw, err)
	}
	return out
}

// TestWalkForwardReportEndpointReturnsCoordinates：200 + 坐标信封，且同值重放
// 的响应体逐字节一致（报告体与坐标都来自同一份已存报告）。
func TestWalkForwardReportEndpointReturnsCoordinates(t *testing.T) {
	parents := &stubWFAParents{parent: wfaParentFixture()}
	metrics := &stubWFAMetrics{summary: wfaSummaryFixture()}
	srv, _ := newTestServer(t, wfaOptions(parents, metrics))

	status, first := post(t, srv, "/api/analysis/walkforward-report", `{"parent_job_id":"parent-1"}`)
	if status != http.StatusOK {
		t.Fatalf("status = %d, body = %s", status, first)
	}
	body := decodeObject(t, first)
	if body["status"] != "completed" || body["analysis_type"] != "walkforward" {
		t.Fatalf("信封 = %v", body)
	}
	if body["parent_job_id"] != "parent-1" || body["run_id"] != "parent-1" {
		t.Fatalf("父坐标 = %v / %v", body["parent_job_id"], body["run_id"])
	}
	ref, _ := body["report_ref"].(string)
	hash, _ := body["report_hash"].(string)
	if !strings.HasPrefix(ref, "analysis://walkforward-reports/") || !strings.HasSuffix(ref, body["report_id"].(string)) {
		t.Fatalf("report_ref = %q", ref)
	}
	if len(hash) != 64 {
		t.Fatalf("report_hash = %q（want 64 位 hex）", hash)
	}
	if parents.sets != 1 || parents.last != ref+"|"+hash {
		t.Fatalf("写回 = %d 次 / %q", parents.sets, parents.last)
	}
	summary, ok := body["summary"].(map[string]any)
	if !ok || summary["overfit_score"] != 0.35 {
		t.Fatalf("summary 不是 core 回执原样：%v", body["summary"])
	}
	if windows, _ := body["windows"].([]any); len(windows) != 2 {
		t.Fatalf("windows = %v", body["windows"])
	}

	status, second := post(t, srv, "/api/analysis/walkforward-report", `{"parent_job_id":"parent-1"}`)
	if status != http.StatusOK {
		t.Fatalf("replay status = %d, body = %s", status, second)
	}
	if string(first) != string(second) {
		t.Fatalf("同值重放响应体不一致：\n%s\n%s", first, second)
	}
	if metrics.calls != 2 {
		// 聚合会被再调一次（口径变了就该是新报告），但报告身份没变 ⇒ 不重复落行。
		t.Fatalf("聚合调用 %d 次，want 2（重放仍会问 core 一次，用来判口径是否变了）", metrics.calls)
	}
}

// TestWalkForwardReportEndpointConflictIs409：父记录已指向另一份 ⇒ 409
// `report_conflict`，不重试、不改写。
func TestWalkForwardReportEndpointConflictIs409(t *testing.T) {
	parents := &stubWFAParents{parent: wfaParentFixture(), setErr: analysis.ErrReportConflict}
	metrics := &stubWFAMetrics{summary: wfaSummaryFixture()}
	srv, _ := newTestServer(t, wfaOptions(parents, metrics))

	status, body := post(t, srv, "/api/analysis/walkforward-report", `{"parent_job_id":"parent-1"}`)
	wantCode(t, status, body, http.StatusConflict, "report_conflict")
}

// TestWalkForwardReportEndpointParentNotFound：父作业不存在是 404 终态。
func TestWalkForwardReportEndpointParentNotFound(t *testing.T) {
	parents := &stubWFAParents{getErr: analysis.ErrWalkForwardParentNotFound}
	srv, _ := newTestServer(t, wfaOptions(parents, &stubWFAMetrics{}))

	status, body := post(t, srv, "/api/analysis/walkforward-report", `{"parent_job_id":"parent-x"}`)
	wantCode(t, status, body, http.StatusNotFound, "walkforward_parent_not_found")
}

// TestWalkForwardReportEndpointRejectsInvalidFold：半份结果不出报告，wire 上要
// 看得到折号（`invalid_reasons`）。
func TestWalkForwardReportEndpointRejectsInvalidFold(t *testing.T) {
	parent := wfaParentFixture()
	parent.Windows[1].Status = "invalid"
	parent.Windows[1].TestStatus = analysis.ResultInvalid
	parents := &stubWFAParents{parent: parent}
	metrics := &stubWFAMetrics{summary: wfaSummaryFixture()}
	srv, _ := newTestServer(t, wfaOptions(parents, metrics))

	status, raw := post(t, srv, "/api/analysis/walkforward-report", `{"parent_job_id":"parent-1"}`)
	if status != http.StatusConflict {
		t.Fatalf("status = %d, body = %s", status, raw)
	}
	body := decodeObject(t, raw)
	if body["code"] != "run_result_invalid" {
		t.Fatalf("code = %v", body["code"])
	}
	reasons, _ := json.Marshal(body["invalid_reasons"])
	if !strings.Contains(string(reasons), "window 2") {
		t.Fatalf("invalid_reasons 没点名折号：%s", reasons)
	}
	if metrics.calls != 0 {
		t.Fatalf("窗无效却调了 core %d 次", metrics.calls)
	}
}

// TestWalkForwardReportEndpointRequiresParentJobID：缺字段即 400，不会去读父记录。
func TestWalkForwardReportEndpointRequiresParentJobID(t *testing.T) {
	parents := &stubWFAParents{parent: wfaParentFixture()}
	srv, _ := newTestServer(t, wfaOptions(parents, &stubWFAMetrics{}))

	status, raw := post(t, srv, "/api/analysis/walkforward-report", `{}`)
	if status != http.StatusBadRequest {
		t.Fatalf("status = %d, body = %s", status, raw)
	}
	if body := decodeObject(t, raw); body["code"] != "invalid_params" {
		t.Fatalf("code = %v", body["code"])
	}

	status, raw = post(t, srv, "/api/analysis/walkforward-report", `{"parent_job_id":"parent-1","run_ids":[]}`)
	if status != http.StatusBadRequest {
		t.Fatalf("未知字段必须拒：status = %d, body = %s", status, raw)
	}
}
