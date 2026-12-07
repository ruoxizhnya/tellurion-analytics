package httpapi

// V3.0 M2 T6b 的 wire 面：`POST /api/analysis/investment-validation` 与
// `POST /api/analysis/technical-validation` 把双重复核证据链**持久化**成内容寻址报告
// （照 T6a 的 C-6 模式），`GET /api/analysis/reports/{id}` 只读回读。
//
// 判定与派生逻辑在 internal/analysis（见 review_chains_report_test.go）；这里只钉
// 调用方看到什么：坐标（report_ref / report_hash）、派生状态、以及「自报 status」
// 被严格解码拒掉（状态不走自报，走 items 派生）。

import (
	"net/http"
	"strings"
	"testing"

	"tellurion-analytics/internal/analysis"
)

// investmentValidationRequest 是投资链 5 项全 present 的请求体。
func investmentValidationRequest() string {
	return `{
		"chain": "investment",
		"definition_hash": "` + diffReportHash + `",
		"items": [
			{"item": "hypothesis_economic_mechanism", "status": "present", "ref": "analysis://batch-event-diff-reports/abc", "hash": "` + diffReportHash + `"},
			{"item": "universe_label_baseline_fit", "status": "present", "ref": "analysis://batch-event-diff-reports/abc", "hash": "` + diffReportHash + `"},
			{"item": "oos_cost_capacity_exposure", "status": "present", "ref": "analysis://batch-event-diff-reports/abc", "hash": "` + diffReportHash + `"},
			{"item": "multiple_testing", "status": "present", "ref": "analysis://batch-event-diff-reports/abc", "hash": "` + diffReportHash + `"},
			{"item": "return_concentration", "status": "present", "ref": "analysis://batch-event-diff-reports/abc", "hash": "` + diffReportHash + `"}
		]
	}`
}

// technicalValidationRequest 是技术链 5 项全 present 的请求体。
func technicalValidationRequest() string {
	return `{
		"chain": "technical",
		"definition_hash": "` + diffReportHash + `",
		"items": [
			{"item": "definition_fidelity", "status": "present", "ref": "analysis://batch-event-diff-reports/abc", "hash": "` + diffReportHash + `"},
			{"item": "artifact_identity", "status": "present", "ref": "analysis://batch-event-diff-reports/abc", "hash": "` + diffReportHash + `"},
			{"item": "test_and_replay_coverage", "status": "present", "ref": "analysis://batch-event-diff-reports/abc", "hash": "` + diffReportHash + `"},
			{"item": "permission_and_rollback", "status": "present", "ref": "analysis://batch-event-diff-reports/abc", "hash": "` + diffReportHash + `"},
			{"item": "batch_event_diff_explained", "status": "absent", "note": "T6a report pending attribution review"}
		]
	}`
}

// TestInvestmentValidationReportEndpoint：POST 落内容寻址报告 → GET 回读同一份；
// report_ref / report_hash / 派生状态三处一致；自报 status 被严格解码拒掉。
func TestInvestmentValidationReportEndpoint(t *testing.T) {
	srv, svc := newTestServer(t, analysis.Options{})

	status, raw := post(t, srv, "/api/analysis/investment-validation", investmentValidationRequest())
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
	if !strings.HasPrefix(ref, "analysis://investment-validation-reports/") || !strings.HasSuffix(ref, reportID) {
		t.Fatalf("report_ref = %q, want analysis://investment-validation-reports/<report_id>", ref)
	}
	if len(hash) != 64 {
		t.Fatalf("report_hash = %q（want 64 位 hex）", hash)
	}
	if body["chain"] != string(analysis.ReviewChainInvestment) {
		t.Fatalf("chain = %v", body["chain"])
	}
	// 扁平信封里 `status` 是作业态（completed）；复核三态在 `review_status`（派生值）。
	if body["status"] != "completed" {
		t.Fatalf("作业态 status = %v, want completed", body["status"])
	}
	if body["review_status"] != string(analysis.ReviewReportComplete) {
		t.Fatalf("review_status = %v, want complete（items 全 present 的派生值）", body["review_status"])
	}
	if body["analysis_type"] != string(analysis.TypeInvestmentValidation) {
		t.Fatalf("analysis_type = %v", body["analysis_type"])
	}
	if body["run_id"] != diffReportHash {
		t.Fatalf("run_id = %v, want definition_hash", body["run_id"])
	}
	// 坐标属于响应信封，不进报告体（report_hash 若进体就是自指）。
	if _, ok := body["report"]; ok {
		t.Fatalf("响应不该嵌一份 report 字段：%v", body)
	}

	// GET 回读：items 完整落库（5 项），状态与派生值一致。
	resp, rawReport := get(t, srv, "/api/analysis/reports/"+reportID)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET report = %d %s", resp.StatusCode, rawReport)
	}
	stored := decode(t, rawReport)
	if stored["status"] != "completed" || stored["analysis_type"] != string(analysis.TypeInvestmentValidation) {
		t.Fatalf("GET 信封 = %v", stored)
	}
	report, _ := stored["report"].(map[string]any)
	if report == nil {
		t.Fatalf("GET 缺 report 体：%v", stored)
	}
	if report["review_status"] != string(analysis.ReviewReportComplete) || report["caliber"] != analysis.InvestmentValidationCaliber {
		t.Fatalf("回读状态 / 口径 = %v / %v", report["review_status"], report["caliber"])
	}
	items, _ := report["items"].([]any)
	if len(items) != 5 {
		t.Fatalf("回读 items = %d, want 5", len(items))
	}

	// report_hash 可从**已存报告体**原样复算：坐标不是另存一份算出来的。
	storedRep, err := svc.GetReport(t.Context(), reportID)
	if err != nil {
		t.Fatalf("GetReport: %v", err)
	}
	recomputed, err := analysis.ReviewChainReportHashFromBody(storedRep.Body)
	if err != nil {
		t.Fatalf("recompute hash: %v", err)
	}
	if recomputed != hash {
		t.Fatalf("回读复算 hash = %q, POST = %q", recomputed, hash)
	}

	// 自报 status 必须拒（严格解码拒未知字段）：报告状态只能由 items 派生。
	selfReport := strings.Replace(investmentValidationRequest(),
		`"chain": "investment",`, `"chain": "investment", "status": "unavailable",`, 1)
	status, raw = post(t, srv, "/api/analysis/investment-validation", selfReport)
	wantCode(t, status, raw, http.StatusBadRequest, "invalid_params")
}

// TestTechnicalValidationReportEndpoint：技术链 happy path——absent 条目（带 note、
// 不带坐标）把派生状态写成 incomplete，响应体原样透出。
func TestTechnicalValidationReportEndpoint(t *testing.T) {
	srv, _ := newTestServer(t, analysis.Options{})

	status, raw := post(t, srv, "/api/analysis/technical-validation", technicalValidationRequest())
	if status != http.StatusOK {
		t.Fatalf("status = %d, body = %s", status, raw)
	}
	body := decode(t, raw)
	if body["chain"] != string(analysis.ReviewChainTechnical) {
		t.Fatalf("chain = %v", body["chain"])
	}
	if body["review_status"] != string(analysis.ReviewReportIncomplete) {
		t.Fatalf("review_status = %v, want incomplete（有 absent ⇒ 派生 incomplete）", body["review_status"])
	}
	if body["analysis_type"] != string(analysis.TypeTechnicalValidation) {
		t.Fatalf("analysis_type = %v", body["analysis_type"])
	}
	reportID, _ := body["report_id"].(string)
	ref, _ := body["report_ref"].(string)
	if !strings.HasPrefix(ref, "analysis://technical-validation-reports/") || !strings.HasSuffix(ref, reportID) {
		t.Fatalf("report_ref = %q, want analysis://technical-validation-reports/<report_id>", ref)
	}
}
