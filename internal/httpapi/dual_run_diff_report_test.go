package httpapi

// V3.0 M3a T4 的 wire 面：`POST /api/analysis/dual-run-diff` 把双跑日账落成内容寻址
// 报告，`GET /api/analysis/dual-run-diff-report?report_ref=...` 按 `report_ref` 只读回读。
//
// 判定逻辑本身在 internal/analysis（见 dual_run_diff_report_test.go）；这里只钉调用方
// 看到什么：坐标必须带 `://`、`report_hash` 可从回读报告体复算、未归因落 inconclusive、
// 严格解码拒未知字段 / 未知枚举。

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"tellurion-analytics/internal/analysis"
)

// dualRunDiffDayJSON 构造一条日账行：两条链都 ok，结论 / 超差条目 / 原因由调用方给。
func dualRunDiffDayJSON(day, conclusion, exceedItems, reason string) string {
	return `{
		"dual_run_id": "0123456789abcdef0123456789abcdef",
		"trading_day": "` + day + `",
		"candidate": {"chain_id":"candidate","run_id":"cand-` + day + `","decision_ids":["d-` + day + `"],
			"equity": 101.5, "fill_count": 1, "status": "ok", "reason": ""},
		"authority": {"chain_id":"authority","run_id":"auth-` + day + `","decision_ids":["d-` + day + `"],
			"equity": 101.0, "fill_count": 1, "status": "ok", "reason": ""},
		"diff": {"conclusion": "` + conclusion + `", "exceed_items": ` + exceedItems + `,
			"attributed_to": [], "reason": "` + reason + `"}
	}`
}

// dualRunDiffRequest 是「一天一致 + 一天超差未归因」的请求体。
func dualRunDiffRequest() string {
	exceed := `[{"dimension":"returns","metric":"total_return","actual":0.03,"expected":0.02,"delta":0.01}]`
	return `{
		"dual_run_id": "0123456789abcdef0123456789abcdef",
		"candidate_definition_hash": "` + diffReportHash + `",
		"authority_definition_hash": "fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210",
		"tolerance_ref": "dual_run_tolerance/v1:` + diffReportHash + `",
		"window_start": "2026-12-01",
		"window_end": "2026-12-02",
		"generated_by": "agent:analytics-test",
		"generated_at": "2026-12-08T00:00:00Z",
		"days": [
			` + dualRunDiffDayJSON("2026-12-01", "consistent", "[]", "") + `,
			` + dualRunDiffDayJSON("2026-12-02", "inconclusive", exceed, "no attribution evidence") + `
		]
	}`
}

// TestDualRunDiffReportPersistsAndIsRefAddressable：POST 落报告 → 按 `report_ref` GET
// 回读同一份；`report_hash` 从回读报告体逐字节复算。
func TestDualRunDiffReportPersistsAndIsRefAddressable(t *testing.T) {
	srv, _ := newTestServer(t, analysis.Options{})

	status, raw := post(t, srv, "/api/analysis/dual-run-diff", dualRunDiffRequest())
	if status != http.StatusOK {
		t.Fatalf("status = %d, body = %s", status, raw)
	}
	body := decode(t, raw)
	reportID, _ := body["report_id"].(string)
	ref, _ := body["report_ref"].(string)
	hash, _ := body["report_hash"].(string)
	if reportID == "" || hash == "" {
		t.Fatalf("report_id / report_hash 缺失：%s", raw)
	}
	if !strings.Contains(ref, "://") || !strings.HasSuffix(ref, reportID) {
		t.Fatalf("report_ref = %q（必须带 scheme:// 且尾段是 report_id）", ref)
	}
	if body["analysis_type"] != string(analysis.TypeDualRunDiff) {
		t.Fatalf("analysis_type = %v", body["analysis_type"])
	}
	summary, ok := body["summary"].(map[string]any)
	if !ok {
		t.Fatalf("summary 缺失：%v", body)
	}
	if summary["conclusion"] != "inconclusive" {
		t.Fatalf("窗口结论 = %v, want inconclusive（超差未归因不得宣称一致）", summary["conclusion"])
	}
	// 响应体是「公共信封 + 报告体」的扁平合并；报告体本身不含坐标字段。
	if _, ok := body["caliber"].(string); !ok {
		t.Fatalf("报告体未合并进响应：%v", body)
	}

	// 按 report_ref 回读：同一份报告、同一坐标、同一指纹。
	resp, rawReport := get(t, srv, "/api/analysis/dual-run-diff-report?report_ref="+url.QueryEscape(ref))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET by ref = %d %s", resp.StatusCode, rawReport)
	}
	stored := decode(t, rawReport)
	if stored["report_id"] != reportID || stored["analysis_type"] != string(analysis.TypeDualRunDiff) {
		t.Fatalf("回读信封 = %v", stored)
	}
	if stored["report_ref"] != ref || stored["report_hash"] != hash {
		t.Fatalf("回读坐标 = %v / %v，POST = %v / %v",
			stored["report_ref"], stored["report_hash"], ref, hash)
	}
	report, ok := stored["report"].(map[string]any)
	if !ok {
		t.Fatalf("report 缺失：%v", stored)
	}
	if report["caliber"] != analysis.DualRunDiffCaliber ||
		report["dual_run_id"] != "0123456789abcdef0123456789abcdef" {
		t.Fatalf("回读报告体 = %v", report)
	}

	// 复用既有 GET /reports/{id}：path 与 ref 指向同一份报告。
	resp, rawByID := get(t, srv, "/api/analysis/reports/"+reportID)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET report = %d %s", resp.StatusCode, rawByID)
	}
	if decode(t, rawByID)["analysis_type"] != string(analysis.TypeDualRunDiff) {
		t.Fatalf("GET /reports/{id} analysis_type = %v", decode(t, rawByID)["analysis_type"])
	}
}

// TestDualRunDiffReportDeterministic：同输入两次 POST ⇒ 同一 report_id / report_hash，
// 响应体逐字节一致（第二次走重放，不再落行）。
func TestDualRunDiffReportDeterministic(t *testing.T) {
	srv, _ := newTestServer(t, analysis.Options{})

	status, first := post(t, srv, "/api/analysis/dual-run-diff", dualRunDiffRequest())
	if status != http.StatusOK {
		t.Fatalf("first status = %d, body = %s", status, first)
	}
	status, second := post(t, srv, "/api/analysis/dual-run-diff", dualRunDiffRequest())
	if status != http.StatusOK {
		t.Fatalf("second status = %d, body = %s", status, second)
	}
	if string(first) != string(second) {
		t.Fatalf("同输入两次响应体不一致：\n%s\n%s", first, second)
	}
}

// TestDualRunDiffReportRejectsInvalidInput：缺字段 / 未知枚举 / 未知字段一律 400，
// 不用默认值补齐；回读端点缺 ref / 坏 scheme 400、未知 id 404。
func TestDualRunDiffReportRejectsInvalidInput(t *testing.T) {
	srv, _ := newTestServer(t, analysis.Options{})

	cases := map[string]string{
		"missing dual_run_id": `{
			"candidate_definition_hash": "` + diffReportHash + `",
			"authority_definition_hash": "` + diffReportHash + `",
			"tolerance_ref": "t", "window_start": "2026-12-01", "window_end": "2026-12-02",
			"generated_by": "agent:test", "generated_at": "2026-12-08T00:00:00Z",
			"days": []
		}`,
		"unknown conclusion": strings.Replace(
			dualRunDiffRequest(), `"conclusion": "consistent"`, `"conclusion": "roughly_consistent"`, 1),
		"unknown field": strings.Replace(
			dualRunDiffRequest(), `"generated_by"`, `"verdict": "ok", "generated_by"`, 1),
		"day outside window": strings.Replace(
			dualRunDiffRequest(), `"trading_day": "2026-12-02"`, `"trading_day": "2026-12-09"`, 1),
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			status, raw := post(t, srv, "/api/analysis/dual-run-diff", body)
			wantCode(t, status, raw, http.StatusBadRequest, "invalid_params")
		})
	}

	resp, raw := get(t, srv, "/api/analysis/dual-run-diff-report")
	wantCode(t, resp.StatusCode, raw, http.StatusBadRequest, "invalid_params")

	resp, raw = get(t, srv, "/api/analysis/dual-run-diff-report?report_ref="+
		url.QueryEscape("analysis://walkforward-reports/abc"))
	wantCode(t, resp.StatusCode, raw, http.StatusBadRequest, "invalid_params")

	resp, raw = get(t, srv, "/api/analysis/dual-run-diff-report?report_ref="+
		url.QueryEscape("analysis://dual-run-diff-reports/does-not-exist"))
	wantCode(t, resp.StatusCode, raw, http.StatusNotFound, "report_not_found")
}
