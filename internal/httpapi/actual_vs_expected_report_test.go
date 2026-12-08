package httpapi

// V3.0 M3b T9 的 wire 面：`POST /api/analysis/actual-vs-expected` 把五维「实际 vs 预期」
// 快照落成内容寻址报告，`GET /api/analysis/actual-vs-expected-report?report_ref=...`
// 按 `report_ref` 只读回读。
//
// 判定逻辑本身在 internal/analysis（见 actual_vs_expected_report_test.go）；这里只钉
// 调用方看到什么：坐标必须带 `://`、`report_hash` 可从回读报告体复算、未归因落
// inconclusive、严格解码拒未知字段 / 伪造快照。

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/ruoxizhnya/tellurion-contracts/monitor"

	"tellurion-analytics/internal/analysis"
)

const (
	avsWirePaperID        = "paper-2026w50"
	avsWireDefinitionHash = "3333333333333333333333333333333333333333333333333333333333333333"
	avsWireActualHash     = "5555555555555555555555555555555555555555555555555555555555555555"
	avsWireExpectedHash   = "6666666666666666666666666666666666666666666666666666666666666666"
)

// avsWireMetric 构造一个两侧都有值的指标对。
func avsWireMetric(name string, actual, expected float64, status monitor.ToleranceStatus) monitor.MetricPair {
	delta := actual - expected
	return monitor.MetricPair{Name: name, Actual: &actual, Expected: &expected, Delta: &delta, ToleranceStatus: status}
}

// avsWireDim 构造一条 `present` 维。
func avsWireDim(name string, metrics ...monitor.MetricPair) monitor.Dimension {
	return monitor.Dimension{
		Name:         name,
		Status:       monitor.DimensionPresent,
		ActualRef:    "analysis://paper/" + name + "/actual",
		ActualHash:   avsWireActualHash,
		ExpectedRef:  "analysis://paper/" + name + "/expected",
		ExpectedHash: avsWireExpectedHash,
		Metrics:      metrics,
	}
}

// avsWireSnapshot 构造一条契约快照（派生字段由契约方法复算）并编码成 JSON。
func avsWireSnapshot(t *testing.T, period string, dimensions []monitor.Dimension) json.RawMessage {
	t.Helper()
	snapshot := monitor.ActualVsExpected{
		DefinitionHash: avsWireDefinitionHash,
		PeriodStart:    period,
		PeriodEnd:      period,
		Dimensions:     dimensions,
		Coverage:       monitor.CoverageComplete,
		Unresolved:     []string{},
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
	raw, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatalf("marshal snapshot: %v", err)
	}
	return raw
}

// avsWireRequest 是「一天一致 + 一天收益超差且未归因」的请求体。
func avsWireRequest(t *testing.T) string {
	t.Helper()
	within := avsWireSnapshot(t, "2026-12-01", []monitor.Dimension{
		avsWireDim("exposure", avsWireMetric("net_exposure", 0.52, 0.52, monitor.ToleranceWithin)),
		avsWireDim("fills", avsWireMetric("fill_count", 12, 12, monitor.ToleranceWithin)),
		avsWireDim("returns", avsWireMetric("total_return", 0.021, 0.021, monitor.ToleranceWithin)),
		avsWireDim("risk", avsWireMetric("max_drawdown", -0.031, -0.031, monitor.ToleranceWithin)),
		avsWireDim("stability", avsWireMetric("sharpe", 1.20, 1.20, monitor.ToleranceWithin)),
	})
	exceeded := avsWireSnapshot(t, "2026-12-02", []monitor.Dimension{
		avsWireDim("exposure", avsWireMetric("net_exposure", 0.52, 0.52, monitor.ToleranceWithin)),
		avsWireDim("fills", avsWireMetric("fill_count", 12, 12, monitor.ToleranceWithin)),
		avsWireDim("returns", avsWireMetric("total_return", 0.031, 0.020, monitor.ToleranceExceeded)),
		avsWireDim("risk", avsWireMetric("max_drawdown", -0.031, -0.031, monitor.ToleranceWithin)),
		avsWireDim("stability", avsWireMetric("sharpe", 1.20, 1.20, monitor.ToleranceWithin)),
	})
	return `{
		"paper_id": "` + avsWirePaperID + `",
		"definition_hash": "` + avsWireDefinitionHash + `",
		"window_start": "2026-12-01",
		"window_end": "2026-12-03",
		"generated_by": "agent:analytics-test",
		"generated_at": "2026-12-08T00:00:00Z",
		"snapshots": [` + string(within) + `, ` + string(exceeded) + `]
	}`
}

// TestActualVsExpectedReportPersistsAndIsRefAddressable：POST 落报告 → 按 `report_ref`
// GET 回读同一份；`report_hash` 从回读报告体复算；未归因超差落 inconclusive。
func TestActualVsExpectedReportPersistsAndIsRefAddressable(t *testing.T) {
	srv, _ := newTestServer(t, analysis.Options{})

	status, raw := post(t, srv, "/api/analysis/actual-vs-expected", avsWireRequest(t))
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
	if !strings.HasPrefix(ref, "analysis://actual-vs-expected-reports/") {
		t.Fatalf("report_ref = %q（必须属于 actual-vs-expected 报告族）", ref)
	}
	if body["analysis_type"] != string(analysis.TypeActualVsExpected) {
		t.Fatalf("analysis_type = %v", body["analysis_type"])
	}
	if body["run_id"] != avsWirePaperID {
		t.Fatalf("run_id = %v, want paper_id", body["run_id"])
	}
	summary, ok := body["summary"].(map[string]any)
	if !ok {
		t.Fatalf("summary 缺失：%v", body)
	}
	if summary["conclusion"] != "inconclusive" {
		t.Fatalf("窗口结论 = %v, want inconclusive（超差未归因不得宣称一致）", summary["conclusion"])
	}
	if _, ok := body["caliber"].(string); !ok {
		t.Fatalf("报告体未合并进响应：%v", body)
	}

	// 按 report_ref 回读：同一份报告、同一坐标、同一指纹。
	resp, rawReport := get(t, srv, "/api/analysis/actual-vs-expected-report?report_ref="+url.QueryEscape(ref))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET by ref = %d %s", resp.StatusCode, rawReport)
	}
	stored := decode(t, rawReport)
	if stored["report_id"] != reportID || stored["analysis_type"] != string(analysis.TypeActualVsExpected) {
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
	if report["caliber"] != analysis.ActualVsExpectedCaliber || report["paper_id"] != avsWirePaperID {
		t.Fatalf("回读报告体 = %v", report)
	}

	// 复用既有 GET /reports/{id}：path 与 ref 指向同一份报告。
	resp, rawByID := get(t, srv, "/api/analysis/reports/"+reportID)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET report = %d %s", resp.StatusCode, rawByID)
	}
	if decode(t, rawByID)["analysis_type"] != string(analysis.TypeActualVsExpected) {
		t.Fatalf("GET /reports/{id} analysis_type = %v", decode(t, rawByID)["analysis_type"])
	}
}

// TestActualVsExpectedReportDeterministic：同输入两次 POST ⇒ 同一 report_id /
// report_hash，响应体逐字节一致（第二次走重放，不再落行）。
func TestActualVsExpectedReportDeterministic(t *testing.T) {
	srv, _ := newTestServer(t, analysis.Options{})
	body := avsWireRequest(t)

	status, first := post(t, srv, "/api/analysis/actual-vs-expected", body)
	if status != http.StatusOK {
		t.Fatalf("first status = %d, body = %s", status, first)
	}
	status, second := post(t, srv, "/api/analysis/actual-vs-expected", body)
	if status != http.StatusOK {
		t.Fatalf("second status = %d, body = %s", status, second)
	}
	if string(first) != string(second) {
		t.Fatalf("同输入两次响应体不一致：\n%s\n%s", first, second)
	}
}

// TestActualVsExpectedReportRejectsInvalidInput：缺字段 / 未知字段 / 伪造快照一律 400；
// 回读端点缺 ref / 坏 scheme 400、未知 id 404、别的报告族 ref 404。
func TestActualVsExpectedReportRejectsInvalidInput(t *testing.T) {
	srv, _ := newTestServer(t, analysis.Options{})

	cases := map[string]string{
		"missing paper_id": strings.Replace(
			avsWireRequest(t), `"paper_id": "`+avsWirePaperID+`",`, ``, 1),
		"unknown field": strings.Replace(
			avsWireRequest(t), `"generated_by"`, `"verdict": "ok", "generated_by"`, 1),
		"forged content hash": strings.Replace(
			avsWireRequest(t), `"content_hash":"`, `"content_hash":"`+diffReportHash[:8], 1),
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			status, raw := post(t, srv, "/api/analysis/actual-vs-expected", body)
			wantCode(t, status, raw, http.StatusBadRequest, "invalid_params")
		})
	}

	resp, raw := get(t, srv, "/api/analysis/actual-vs-expected-report")
	wantCode(t, resp.StatusCode, raw, http.StatusBadRequest, "invalid_params")

	resp, raw = get(t, srv, "/api/analysis/actual-vs-expected-report?report_ref="+
		url.QueryEscape("analysis://dual-run-diff-reports/abc"))
	wantCode(t, resp.StatusCode, raw, http.StatusBadRequest, "invalid_params")

	resp, raw = get(t, srv, "/api/analysis/actual-vs-expected-report?report_ref="+
		url.QueryEscape("analysis://actual-vs-expected-reports/does-not-exist"))
	wantCode(t, resp.StatusCode, raw, http.StatusNotFound, "report_not_found")
}
