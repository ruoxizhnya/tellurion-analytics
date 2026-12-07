package httpapi

// V3.0 M2 T6a 的 wire 面：`POST /api/analysis/batch-event-diff` 把 M1 的差异归因
// 读模型**持久化**成内容寻址报告（裁决 C-6），`GET /api/analysis/reports/{id}` 只读回读。
//
// 判定逻辑本身在 internal/analysis（见 batch_event_diff_test.go）；这里只钉调用方
// 看到什么：坐标（report_ref / report_hash）、三态结论、未归因列表、以及「缺坐标即 400」。

import (
	"math"
	"net/http"
	"strings"
	"testing"

	"tellurion-analytics/internal/analysis"
)

// diffReportHash 是合法的内容坐标（64 位小写 hex）。
const diffReportHash = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

// batchEventDiffRequest 是「四条指标全都有 delta、四类归因各覆盖一条」的请求体。
func batchEventDiffRequest() string {
	return `{
		"definition_hash": "` + diffReportHash + `",
		"batch_run_id": "batch-run-1",
		"event_run_id": "event-run-1",
		"batch": {"total_return": 0.12, "sharpe": 1.40, "max_drawdown": 0.18, "trade_count": 120},
		"event": {"total_return": 0.10, "sharpe": 1.25, "max_drawdown": 0.20, "trade_count": 118},
		"tolerance": 1e-09,
		"attributions": [
			{"metric": "total_return", "class": "cost", "amount": 0.02, "evidence_ref": "` + diffReportHash + `"},
			{"metric": "sharpe", "class": "timing", "amount": 0.15, "evidence_ref": "` + diffReportHash + `"},
			{"metric": "max_drawdown", "class": "constraints", "amount": -0.02, "evidence_ref": "` + diffReportHash + `"},
			{"metric": "trade_count", "class": "approximation", "amount": 2, "evidence_ref": "` + diffReportHash + `"}
		]
	}`
}

// batchEventDiffUnattributedRequest 与上面同形，但**零归因**（未归因不得宣称一致）。
func batchEventDiffUnattributedRequest() string {
	return `{
		"definition_hash": "` + diffReportHash + `",
		"batch_run_id": "batch-run-1",
		"event_run_id": "event-run-1",
		"batch": {"total_return": 0.12, "sharpe": 1.40, "max_drawdown": 0.18, "trade_count": 120},
		"event": {"total_return": 0.10, "sharpe": 1.25, "max_drawdown": 0.20, "trade_count": 118},
		"tolerance": 1e-09
	}`
}

// TestBatchEventDiffReportPersists：POST 落内容寻址报告 → GET 回读同一份，
// report_ref / report_hash / conclusion 三处一致。
func TestBatchEventDiffReportPersists(t *testing.T) {
	srv, svc := newTestServer(t, analysis.Options{})

	status, raw := post(t, srv, "/api/analysis/batch-event-diff", batchEventDiffRequest())
	if status != http.StatusOK {
		t.Fatalf("status = %d, body = %s", status, raw)
	}
	body := decode(t, raw)
	reportID, _ := body["report_id"].(string)
	ref, _ := body["report_ref"].(string)
	hash, _ := body["report_hash"].(string)
	if reportID == "" {
		t.Fatalf("report_id missing: %s", raw)
	}
	if !strings.HasPrefix(ref, "analysis://batch-event-diff-reports/") || !strings.HasSuffix(ref, reportID) {
		t.Fatalf("report_ref = %q, want analysis://batch-event-diff-reports/<report_id>", ref)
	}
	if len(hash) != 64 {
		t.Fatalf("report_hash = %q（want 64 位 hex）", hash)
	}
	if body["conclusion"] != string(analysis.DiffAttributed) {
		t.Fatalf("conclusion = %v, want %v", body["conclusion"], analysis.DiffAttributed)
	}
	if body["analysis_type"] != string(analysis.TypeBatchEventDiff) {
		t.Fatalf("analysis_type = %v", body["analysis_type"])
	}
	// 坐标属于响应信封，不进报告体（report_hash 若进体就是自指）。
	if _, ok := body["report"]; ok {
		t.Fatalf("响应不该嵌一份 report 字段：%v", body)
	}

	// GET 回读：同一份已存报告，conclusion 与输入坐标逐字一致。
	resp, rawReport := get(t, srv, "/api/analysis/reports/"+reportID)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET report = %d %s", resp.StatusCode, rawReport)
	}
	stored := decode(t, rawReport)
	if stored["report_id"] != reportID || stored["analysis_type"] != string(analysis.TypeBatchEventDiff) {
		t.Fatalf("GET 信封 = %v", stored)
	}
	if stored["status"] != "completed" {
		t.Fatalf("status = %v, want completed", stored["status"])
	}
	if stored["run_id"] != "batch-run-1" {
		t.Fatalf("run_id = %v, want batch_run_id（报告归属坐标）", stored["run_id"])
	}
	report, ok := stored["report"].(map[string]any)
	if !ok {
		t.Fatalf("report 缺失：%v", stored)
	}
	if report["conclusion"] != body["conclusion"] {
		t.Fatalf("回读 conclusion = %v, POST = %v", report["conclusion"], body["conclusion"])
	}
	if report["definition_hash"] != diffReportHash {
		t.Fatalf("definition_hash = %v", report["definition_hash"])
	}
	if report["batch_run_id"] != "batch-run-1" || report["event_run_id"] != "event-run-1" {
		t.Fatalf("回读坐标 = %v / %v", report["batch_run_id"], report["event_run_id"])
	}
	if report["caliber"] != analysis.BatchEventDiffCaliber {
		t.Fatalf("caliber = %v", report["caliber"])
	}

	// report_hash 可从**已存报告体**原样复算：坐标不是另存一份算出来的。
	storedRep, err := svc.GetReport(t.Context(), reportID)
	if err != nil {
		t.Fatalf("GetReport: %v", err)
	}
	recomputed, err := analysis.BatchEventDiffReportHashFromBody(storedRep.Body)
	if err != nil {
		t.Fatalf("recompute hash: %v", err)
	}
	if recomputed != hash {
		t.Fatalf("回读复算 hash = %q, POST = %q", recomputed, hash)
	}
}

// TestBatchEventDiffReportDeterministic：同输入两次 POST ⇒ 同一 report_id、同一
// report_hash，响应体逐字节一致（第二次走重放，不再落行）。
func TestBatchEventDiffReportDeterministic(t *testing.T) {
	srv, _ := newTestServer(t, analysis.Options{})

	status, first := post(t, srv, "/api/analysis/batch-event-diff", batchEventDiffRequest())
	if status != http.StatusOK {
		t.Fatalf("first status = %d, body = %s", status, first)
	}
	status, second := post(t, srv, "/api/analysis/batch-event-diff", batchEventDiffRequest())
	if status != http.StatusOK {
		t.Fatalf("second status = %d, body = %s", status, second)
	}
	if string(first) != string(second) {
		t.Fatalf("同输入两次响应体不一致：\n%s\n%s", first, second)
	}
	hash := decode(t, first)["report_hash"]
	if hash == nil || hash != decode(t, second)["report_hash"] {
		t.Fatalf("report_hash 漂移：%v ≠ %v", hash, decode(t, second)["report_hash"])
	}
}

// TestBatchEventDiffInconclusiveKeepsUnattributed：零归因 ⇒ inconclusive + 非空
// 未归因列表；回读的报告体也必须带着这份列表（不得降级成 consistent）。
func TestBatchEventDiffInconclusiveKeepsUnattributed(t *testing.T) {
	srv, _ := newTestServer(t, analysis.Options{})

	status, raw := post(t, srv, "/api/analysis/batch-event-diff", batchEventDiffUnattributedRequest())
	if status != http.StatusOK {
		t.Fatalf("status = %d, body = %s", status, raw)
	}
	body := decode(t, raw)
	if body["conclusion"] != string(analysis.DiffInconclusive) {
		t.Fatalf("conclusion = %v, want %v（未归因不得宣称一致）", body["conclusion"], analysis.DiffInconclusive)
	}
	unattributed, ok := body["unattributed"].([]any)
	if !ok || len(unattributed) == 0 {
		t.Fatalf("unattributed = %v, want 非空列表", body["unattributed"])
	}
	reportID, _ := body["report_id"].(string)

	resp, rawReport := get(t, srv, "/api/analysis/reports/"+reportID)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET report = %d %s", resp.StatusCode, rawReport)
	}
	report, _ := decode(t, rawReport)["report"].(map[string]any)
	if report["conclusion"] != string(analysis.DiffInconclusive) {
		t.Fatalf("回读 conclusion = %v", report["conclusion"])
	}
	stored, _ := report["unattributed"].([]any)
	if len(stored) != len(unattributed) {
		t.Fatalf("回读 unattributed = %v, POST = %v", report["unattributed"], unattributed)
	}
}

// TestBatchEventDiffRejectsMissingDefinitionHash：缺坐标即 400（不用空串补）。
func TestBatchEventDiffRejectsMissingDefinitionHash(t *testing.T) {
	srv, _ := newTestServer(t, analysis.Options{})

	cases := map[string]string{
		"missing definition_hash": `{
			"batch_run_id": "b", "event_run_id": "e",
			"batch": {"total_return": 0.1}, "event": {"total_return": 0.2}
		}`,
		"short definition_hash": `{
			"definition_hash": "abc123",
			"batch_run_id": "b", "event_run_id": "e",
			"batch": {"total_return": 0.1}, "event": {"total_return": 0.2}
		}`,
		"uppercase definition_hash": `{
			"definition_hash": "ABCDEF0123456789ABCDEF0123456789ABCDEF0123456789ABCDEF0123456789",
			"batch_run_id": "b", "event_run_id": "e",
			"batch": {"total_return": 0.1}, "event": {"total_return": 0.2}
		}`,
		"missing batch_run_id": `{
			"definition_hash": "` + diffReportHash + `",
			"event_run_id": "e",
			"batch": {"total_return": 0.1}, "event": {"total_return": 0.2}
		}`,
		"missing event_run_id": `{
			"definition_hash": "` + diffReportHash + `",
			"batch_run_id": "b",
			"batch": {"total_return": 0.1}, "event": {"total_return": 0.2}
		}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			status, raw := post(t, srv, "/api/analysis/batch-event-diff", body)
			wantCode(t, status, raw, http.StatusBadRequest, "invalid_params")
		})
	}

	// 未知字段必须拒（严格解码）：拼错的字段不能悄悄变成「用了默认值」。
	status, raw := post(t, srv, "/api/analysis/batch-event-diff",
		`{"definition_hash":"`+diffReportHash+`","batch_run_id":"b","event_run_id":"e",`+
			`"batch":{},"event":{},"unresolved":["sharpe"]}`)
	wantCode(t, status, raw, http.StatusBadRequest, "invalid_params")
}

// TestBatchEventDiffRejectsNonFiniteMetrics：NaN / Inf 落不进 JSONB，入口就 400
// （而不是让 encoding/json 把它变成 500）。wire 上没有字面 NaN（JSON 不允许），
// 所以这条走 Service 直调。
func TestBatchEventDiffRejectsNonFiniteMetrics(t *testing.T) {
	svc, err := analysis.New(analysis.Options{Store: analysis.NewMemory()})
	if err != nil {
		t.Fatalf("analysis.New: %v", err)
	}
	for _, value := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		in := analysis.DiffInput{
			DefinitionHash: diffReportHash,
			BatchRunID:     "b",
			EventRunID:     "e",
		}
		in.Batch.Sharpe = value
		if _, err := svc.BatchEventDiff(t.Context(), in); err == nil {
			t.Fatalf("非有限值 %v 被接受，want error", value)
		}
	}
}
