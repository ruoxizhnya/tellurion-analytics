package upstream

// WFA 报告出口的两个适配器：只钉「wire ↔ 领域」的映射，不测任何指标语义
// （汇总口径在 core，本仓不复制）。

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"tellurion-analytics/internal/analysis"
)

// parentWireFixture 是编排 `GET /api/runs/parents/{id}` 的真实形状：
// summary 的键是**大写** `Windows`（plan.WalkForwardSummary 无 json tag），
// 而窗内字段是小写 tag——两种大小写混在同一份载荷里。
const parentWireFixture = `{
  "parent_job_id": "parent-1",
  "kind": "walkforward",
  "status": "completed",
  "plan_hash": "plan-hash-1",
  "total": 2,
  "counts": {"completed": 2, "invalid": 0, "failed": 0, "pending": 0, "settled": 2},
  "children": [],
  "summary": {
    "Counts": {"Total": 2, "Completed": 2, "Invalid": 0, "Failed": 0, "Pending": 0},
    "Status": "completed",
    "Windows": [
      {"window": 1, "train_run_id": "r1-train", "test_run_id": "r1-test",
       "train_status": "completed", "test_status": "completed", "status": "completed"},
      {"window": 2, "train_run_id": "r2-train", "test_run_id": "r2-test",
       "train_status": "completed", "test_status": "completed", "status": "completed"}
    ]
  },
  "test_window_lock": {"digest": "lock-1", "folds": [{"index": 1}], "purge_embargo": {"purge_days": 5, "embargo_days": 0}},
  "oos_status": "locked",
  "oos_valid": true
}`

func TestWalkForwardParentsGetDecodesParentAndWindows(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/runs/parents/parent-1" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer svc-token" {
			t.Errorf("Authorization = %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, parentWireFixture)
	}))
	defer srv.Close()

	reader := NewWalkForwardParentsWithToken(srv.URL, nil, "svc-token")
	parent, err := reader.Get(context.Background(), "parent-1")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if parent.Kind != "walkforward" || parent.Status != "completed" || parent.PlanHash != "plan-hash-1" {
		t.Fatalf("parent = %+v", parent)
	}
	if parent.Total != 2 || !parent.HasSummary || len(parent.Windows) != 2 {
		t.Fatalf("windows = %d (summary=%t, total=%d)", len(parent.Windows), parent.HasSummary, parent.Total)
	}
	want := analysis.WalkForwardWindow{
		Window: 2, TrainRunID: "r2-train", TestRunID: "r2-test",
		TrainStatus: analysis.ResultCompleted, TestStatus: analysis.ResultCompleted,
		Status: "completed",
	}
	if parent.Windows[1] != want {
		t.Fatalf("window 2 = %+v, want %+v", parent.Windows[1], want)
	}
	if !strings.Contains(string(parent.TestWindowLock), "lock-1") {
		t.Fatalf("test_window_lock 没被带过来：%s", parent.TestWindowLock)
	}
	if parent.OOSStatus != "locked" || !parent.OOSValid {
		t.Fatalf("oos 判据 = %q / %t", parent.OOSStatus, parent.OOSValid)
	}
}

func TestWalkForwardParentsGetMapsNotFoundAndFailures(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/runs/parents/missing":
			http.NotFound(w, r)
		default:
			http.Error(w, "boom", http.StatusInternalServerError)
		}
	}))
	defer srv.Close()

	reader := NewWalkForwardParentsWithToken(srv.URL, nil, "")
	if _, err := reader.Get(context.Background(), "missing"); !errors.Is(err, analysis.ErrWalkForwardParentNotFound) {
		t.Fatalf("404 want ErrWalkForwardParentNotFound, got %v", err)
	}
	if _, err := reader.Get(context.Background(), "broken"); !errors.Is(err, analysis.ErrDependencyUnavailable) {
		t.Fatalf("500 want ErrDependencyUnavailable, got %v", err)
	}
}

func TestWalkForwardParentsSetReportSendsPairAndMapsConflicts(t *testing.T) {
	var gotMethod, gotPath, gotBody string
	status := http.StatusOK
	body := `{"parent_job_id":"parent-1","report_ref":"ref","report_hash":"hash"}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath = r.Method, r.URL.Path
		raw, _ := io.ReadAll(r.Body)
		gotBody = string(raw)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	defer srv.Close()

	reader := NewWalkForwardParentsWithToken(srv.URL, nil, "")
	if err := reader.SetReport(context.Background(), "parent-1", "analysis://walkforward-reports/r1", "abc"); err != nil {
		t.Fatalf("SetReport: %v", err)
	}
	if gotMethod != http.MethodPatch || gotPath != "/api/runs/parents/parent-1/report" {
		t.Fatalf("request = %s %s", gotMethod, gotPath)
	}
	var sent map[string]string
	if err := json.Unmarshal([]byte(gotBody), &sent); err != nil {
		t.Fatalf("decode sent body: %v", err)
	}
	if sent["report_ref"] != "analysis://walkforward-reports/r1" || sent["report_hash"] != "abc" || len(sent) != 2 {
		t.Fatalf("写回载荷 = %v（必须恰好一对 ref / hash）", sent)
	}

	status = http.StatusConflict
	body = `{"error":"parent already points at another report","code":"report_conflict"}`
	if err := reader.SetReport(context.Background(), "parent-1", "other", "def"); !errors.Is(err, analysis.ErrReportConflict) {
		t.Fatalf("409 report_conflict want ErrReportConflict, got %v", err)
	}

	body = `{"error":"weird","code":"something_else"}`
	if err := reader.SetReport(context.Background(), "parent-1", "other", "def"); !errors.Is(err, analysis.ErrDependencyUnavailable) {
		t.Fatalf("未知 409 必须 fail-closed 成 ErrDependencyUnavailable, got %v", err)
	}

	status = http.StatusNotFound
	if err := reader.SetReport(context.Background(), "parent-1", "other", "def"); !errors.Is(err, analysis.ErrWalkForwardParentNotFound) {
		t.Fatalf("404 want ErrWalkForwardParentNotFound, got %v", err)
	}
}

func TestWalkForwardMetricsPostsFourValuesAndMirrorsNulls(t *testing.T) {
	var sent struct {
		Windows []map[string]float64 `json:"windows"`
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/walkforward/metrics" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&sent); err != nil {
			t.Errorf("decode request: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{
  "windows": 2,
  "avg_test_sharpe": 0.9,
  "avg_test_return": 0.11,
  "avg_test_max_drawdown": -0.07,
  "avg_degradation": null,
  "pass_rate": 0.5,
  "std_test_sharpe": 0.3,
  "std_degradation": null,
  "overall_pass": true,
  "overfit_score": 0.35,
  "prob_no_overfit": 0.65,
  "stability_score": 0.7,
  "folds": [{"index": 1, "oos_vs_train": 0.8}, {"index": 2, "oos_vs_train": null}],
  "undefined_metrics": ["avg_degradation: 每一窗的训练段 sharpe 都落在 0 附近 ⇒ 比值无定义"]
}`)
	}))
	defer srv.Close()

	agg := NewWalkForwardMetricsWithToken(srv.URL, nil, "")
	summary, err := agg.Aggregate(context.Background(), []analysis.WalkForwardWindowMetrics{
		{TrainSharpe: 1.1, TestSharpe: 0.5, TestReturn: 0.05, TestMaxDrawdown: -0.02},
		{TrainSharpe: 1.2, TestSharpe: 0.6, TestReturn: 0.1, TestMaxDrawdown: -0.04},
	})
	if err != nil {
		t.Fatalf("Aggregate: %v", err)
	}
	if len(sent.Windows) != 2 || len(sent.Windows[0]) != 4 {
		t.Fatalf("请求体 = %v（四个值都必须给：core 缺字段即 400）", sent.Windows)
	}
	if sent.Windows[1]["train_sharpe"] != 1.2 || sent.Windows[1]["test_max_drawdown"] != -0.04 {
		t.Fatalf("window 2 请求值 = %v", sent.Windows[1])
	}
	if summary.Windows != 2 || summary.PassRate != 0.5 || !summary.OverallPass {
		t.Fatalf("summary = %+v", summary)
	}
	if summary.AvgDegradation != nil || summary.StdDegradation != nil {
		t.Fatalf("null 必须保真成 nil（不回落 0）：%+v", summary)
	}
	if len(summary.Folds) != 2 || summary.Folds[0].OOSvsTrain == nil || summary.Folds[1].OOSvsTrain != nil {
		t.Fatalf("folds = %+v", summary.Folds)
	}
	if len(summary.UndefinedMetrics) != 1 {
		t.Fatalf("undefined_metrics 丢了：%+v", summary.UndefinedMetrics)
	}
}

func TestWalkForwardMetricsNon2xxIsDependencyUnavailable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "windows 不能为空", http.StatusBadRequest)
	}))
	defer srv.Close()

	agg := NewWalkForwardMetricsWithToken(srv.URL, nil, "")
	_, err := agg.Aggregate(context.Background(), []analysis.WalkForwardWindowMetrics{{}})
	if !errors.Is(err, analysis.ErrDependencyUnavailable) {
		t.Fatalf("上游 400 必须 fail-closed 成 ErrDependencyUnavailable（调用方改不了本仓已按契约给齐的请求），got %v", err)
	}
}
