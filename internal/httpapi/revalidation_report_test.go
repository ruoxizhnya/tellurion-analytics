package httpapi

// V3.0 M3c T14 的 wire 面：`POST /api/analysis/revalidation` 把再验证触发证据落成内容寻址
// 报告，`GET /api/analysis/revalidation-report?report_ref=...` 按 `report_ref` 只读回读。
//
// 判定逻辑本身在 internal/analysis（见 revalidation_report_test.go）；这里只钉调用方看到
// 什么：坐标必须带 `://`、`report_hash` 可从回读报告体复算、`unavailable` 原样回传、
// 严格解码拒未知字段（含触发带 `to`）/ 伪造指纹。

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/ruoxizhnya/tellurion-contracts/lifecycle"

	"tellurion-analytics/internal/analysis"
)

const (
	rvWireDefinitionHash = "aaaa1111aaaa1111aaaa1111aaaa1111aaaa1111aaaa1111aaaa1111aaaa1111"
	rvWireFillerHash     = "cccc3333cccc3333cccc3333cccc3333cccc3333cccc3333cccc3333cccc3333"
)

// rvWireTrigger 构造一条契约触发（指纹由契约方法复算）并编码成 JSON。
func rvWireTrigger(t *testing.T, triggerID string, kind lifecycle.TriggerKind, state lifecycle.TriggerStatus, sourceRef, observedAt, reason string) json.RawMessage {
	t.Helper()
	trigger := lifecycle.Trigger{
		TriggerID:      triggerID,
		DefinitionHash: rvWireDefinitionHash,
		Kind:           kind,
		State:          state,
		SourceRef:      sourceRef,
		ObservedAt:     observedAt,
		Reason:         reason,
	}
	hash, err := trigger.ComputeHash()
	if err != nil {
		t.Fatalf("ComputeHash: %v", err)
	}
	trigger.TriggerHash = hash
	raw, err := json.Marshal(trigger)
	if err != nil {
		t.Fatalf("marshal trigger: %v", err)
	}
	return raw
}

// rvWireRequest 是「三类触发混三态」的请求体。
func rvWireRequest(t *testing.T) string {
	t.Helper()
	return rvWireRequestWith(t,
		rvWireTrigger(t, "11111111111111111111111111111111", lifecycle.TriggerSnapshotChanged,
			lifecycle.TriggerFired, "dataset://market/ohlcv/2026w49", "2026-12-06T00:00:00Z", ""),
		rvWireTrigger(t, "22222222222222222222222222222222", lifecycle.TriggerLabelChanged,
			lifecycle.TriggerNotFired, "report://analytics/label/v3", "2026-12-06T09:00:00Z", ""),
		rvWireTrigger(t, "33333333333333333333333333333333", lifecycle.TriggerCostCapacityInvalid,
			lifecycle.TriggerUnavailable, "report://analytics/capacity/2026w49", "2026-12-07T02:00:00Z",
			"容量读数上游 503，判据跑不了"),
	)
}

// rvWireRequestWith 用给定触发拼出请求体（空列表即「没有触发」）。
func rvWireRequestWith(t *testing.T, triggers ...json.RawMessage) string {
	t.Helper()
	parts := make([]string, len(triggers))
	for i, raw := range triggers {
		parts[i] = string(raw)
	}
	return `{
		"definition_hash": "` + rvWireDefinitionHash + `",
		"generated_by": "agent:analytics-test",
		"generated_at": "2026-12-08T00:00:00Z",
		"triggers": [` + strings.Join(parts, ", ") + `]
	}`
}

// TestRevalidationReportPersistsAndIsRefAddressable：POST 落报告 → 按 `report_ref`
// GET 回读同一份；`report_hash` 从回读报告体复算；`unavailable` 原样保留。
func TestRevalidationReportPersistsAndIsRefAddressable(t *testing.T) {
	srv, _ := newTestServer(t, analysis.Options{})

	status, raw := post(t, srv, "/api/analysis/revalidation", rvWireRequest(t))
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
	if !strings.HasPrefix(ref, "analysis://revalidation-reports/") {
		t.Fatalf("report_ref = %q（必须属于 revalidation 报告族）", ref)
	}
	if body["analysis_type"] != string(analysis.TypeRevalidationTrigger) {
		t.Fatalf("analysis_type = %v", body["analysis_type"])
	}
	if body["run_id"] != rvWireDefinitionHash {
		t.Fatalf("run_id = %v, want definition_hash", body["run_id"])
	}
	if _, ok := body["caliber"].(string); !ok {
		t.Fatalf("报告体未合并进响应：%v", body)
	}
	summary, ok := body["summary"].(map[string]any)
	if !ok {
		t.Fatalf("summary 缺失：%v", body)
	}
	if summary["trigger_count"] != float64(3) || summary["fired"] != float64(1) ||
		summary["not_fired"] != float64(1) || summary["unavailable"] != float64(1) {
		t.Fatalf("summary 计数 = %v", summary)
	}
	kinds, ok := summary["kinds"].([]any)
	if !ok || len(kinds) != 8 {
		t.Fatalf("summary.kinds 必须恒为八类：%v", summary["kinds"])
	}

	// 按 report_ref 回读：同一份报告、同一坐标、同一指纹。
	resp, rawReport := get(t, srv, "/api/analysis/revalidation-report?report_ref="+url.QueryEscape(ref))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET by ref = %d %s", resp.StatusCode, rawReport)
	}
	stored := decode(t, rawReport)
	if stored["report_id"] != reportID || stored["analysis_type"] != string(analysis.TypeRevalidationTrigger) {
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
	if report["caliber"] != analysis.RevalidationReportCaliber || report["definition_hash"] != rvWireDefinitionHash {
		t.Fatalf("回读报告体 = %v", report)
	}
	triggers, ok := report["triggers"].([]any)
	if !ok || len(triggers) != 3 {
		t.Fatalf("回读 triggers = %v", report["triggers"])
	}
	preserved := false
	for _, entry := range triggers {
		trigger, ok := entry.(map[string]any)
		if !ok {
			t.Fatalf("trigger 形状 = %v", entry)
		}
		if trigger["state"] != string(lifecycle.TriggerUnavailable) {
			continue
		}
		preserved = true
		if trigger["reason"] != "容量读数上游 503，判据跑不了" ||
			trigger["source_ref"] != "report://analytics/capacity/2026w49" ||
			trigger["observed_at"] != "2026-12-07T02:00:00Z" {
			t.Fatalf("unavailable 触发被改写：%v", trigger)
		}
	}
	if !preserved {
		t.Fatalf("unavailable 触发在回读里消失了：%v", triggers)
	}

	// 复用既有 GET /reports/{id}：path 与 ref 指向同一份报告。
	resp, rawByID := get(t, srv, "/api/analysis/reports/"+reportID)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET report = %d %s", resp.StatusCode, rawByID)
	}
	if decode(t, rawByID)["analysis_type"] != string(analysis.TypeRevalidationTrigger) {
		t.Fatalf("GET /reports/{id} analysis_type = %v", decode(t, rawByID)["analysis_type"])
	}
}

// TestRevalidationReportDeterministic：同输入两次 POST ⇒ 同一 report_id / report_hash，
// 响应体逐字节一致（第二次走重放，不再落行）。
func TestRevalidationReportDeterministic(t *testing.T) {
	srv, _ := newTestServer(t, analysis.Options{})
	body := rvWireRequest(t)

	status, first := post(t, srv, "/api/analysis/revalidation", body)
	if status != http.StatusOK {
		t.Fatalf("first status = %d, body = %s", status, first)
	}
	status, second := post(t, srv, "/api/analysis/revalidation", body)
	if status != http.StatusOK {
		t.Fatalf("second status = %d, body = %s", status, second)
	}
	if string(first) != string(second) {
		t.Fatalf("同输入两次响应体不一致：\n%s\n%s", first, second)
	}
}

// rvWireForgedRequest 是「触发指纹自报」的请求体：`trigger_hash` 格式合法但与内容不符。
func rvWireForgedRequest(t *testing.T) string {
	t.Helper()
	trigger := lifecycle.Trigger{
		TriggerID:      "11111111111111111111111111111111",
		DefinitionHash: rvWireDefinitionHash,
		Kind:           lifecycle.TriggerSnapshotChanged,
		State:          lifecycle.TriggerFired,
		SourceRef:      "dataset://market/ohlcv/2026w49",
		ObservedAt:     "2026-12-06T00:00:00Z",
		TriggerHash:    rvWireFillerHash,
	}
	raw, err := json.Marshal(trigger)
	if err != nil {
		t.Fatalf("marshal trigger: %v", err)
	}
	return `{
		"definition_hash": "` + rvWireDefinitionHash + `",
		"generated_by": "agent:analytics-test",
		"generated_at": "2026-12-08T00:00:00Z",
		"triggers": [` + string(raw) + `]
	}`
}

// TestRevalidationReportRejectsInvalidInput：缺字段 / 未知字段（含触发带 `to`）/
// 伪造指纹一律 400；回读缺 ref 400、别族 ref / 未知 id 404。
func TestRevalidationReportRejectsInvalidInput(t *testing.T) {
	srv, _ := newTestServer(t, analysis.Options{})

	cases := map[string]string{
		"missing definition_hash": strings.Replace(
			rvWireRequest(t), `"definition_hash": "`+rvWireDefinitionHash+`",`, ``, 1),
		"empty triggers": rvWireRequestWith(t),
		"trigger carries to": strings.Replace(rvWireRequest(t),
			`"observed_at":"2026-12-06T00:00:00Z"`, `"to":"active","observed_at":"2026-12-06T00:00:00Z"`, 1),
		"forged trigger_hash": rvWireForgedRequest(t),
	}

	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			status, raw := post(t, srv, "/api/analysis/revalidation", body)
			wantCode(t, status, raw, http.StatusBadRequest, "invalid_params")
		})
	}

	resp, raw := get(t, srv, "/api/analysis/revalidation-report")
	wantCode(t, resp.StatusCode, raw, http.StatusBadRequest, "invalid_params")

	// 别族 ref：在本族地址空间里不存在 ⇒ 404 语义。
	resp, raw = get(t, srv, "/api/analysis/revalidation-report?report_ref="+
		url.QueryEscape("analysis://actual-vs-expected-reports/abc"))
	wantCode(t, resp.StatusCode, raw, http.StatusNotFound, "report_not_found")

	resp, raw = get(t, srv, "/api/analysis/revalidation-report?report_ref="+
		url.QueryEscape("analysis://revalidation-reports/does-not-exist"))
	wantCode(t, resp.StatusCode, raw, http.StatusNotFound, "report_not_found")
}
