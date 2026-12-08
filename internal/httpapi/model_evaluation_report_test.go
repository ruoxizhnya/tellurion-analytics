package httpapi

// V3.0 M4 T5 的 wire 面：`POST /api/analysis/model-evaluation` 把扣费后增量 / 漂移 / 归因
// 落成内容寻址报告，`GET /api/analysis/model-evaluation-report?report_ref=...` 按
// `report_ref` 只读回读。
//
// 判定逻辑本身在 internal/analysis（见 model_evaluation_report_test.go）；这里只钉调用方
// 看到什么：坐标必须带 `://` 且属于本报告族、`report_hash` 可从回读报告体复算、
// 四值裁决与增量在响应里可读、严格解码拒未知字段。

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"tellurion-analytics/internal/analysis"
)

// meWireRequest 是「基线 10% / 模型 15% / 成本 15bps / 有归因 / 有漂移」的请求体。
func meWireRequest(t *testing.T) string {
	t.Helper()
	return `{
		"eval_id": "0123456789abcdef0123456789abcdef",
		"artifact_hash": "1111111111111111111111111111111111111111111111111111111111111111",
		"definition_hash": "aaaa1111aaaa1111aaaa1111aaaa1111aaaa1111aaaa1111aaaa1111aaaa1111",
		"baseline_ref": "report://core/baseline/deterministic/v1",
		"protocol_ref": "protocol://research/trials/t-42",
		"window_start": "2026-11-01",
		"window_end": "2026-11-30",
		"generated_by": "agent:analytics-test",
		"generated_at": "2026-12-08T00:00:00Z",
		"baseline_metrics": {
			"report_ref": "report://core/baseline/deterministic/v1",
			"report_hash": "2222222222222222222222222222222222222222222222222222222222222222",
			"total_return": 0.10
		},
		"model_metrics": {
			"report_ref": "report://core/model/run-7",
			"report_hash": "3333333333333333333333333333333333333333333333333333333333333333",
			"total_return": 0.15,
			"oos_metrics": [{"name": "sharpe", "value": 1.4}]
		},
		"cost_bps": 15,
		"drift": {
			"report_ref": "report://analytics/drift/w49",
			"report_hash": "4444444444444444444444444444444444444444444444444444444444444444"
		},
		"attribution": {
			"attributed_to": ["cost", "timing"],
			"evidence": {
				"report_ref": "analysis://actual-vs-expected-reports/attr-1",
				"report_hash": "5555555555555555555555555555555555555555555555555555555555555555"
			}
		}
	}`
}

// TestModelEvaluationReportPersistsAndIsRefAddressable：POST 落报告 → 按 `report_ref`
// GET 回读同一份；`report_hash` 从回读报告体复算；裁决与增量在响应里可读。
func TestModelEvaluationReportPersistsAndIsRefAddressable(t *testing.T) {
	srv, _ := newTestServer(t, analysis.Options{})

	status, raw := post(t, srv, "/api/analysis/model-evaluation", meWireRequest(t))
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
	if !strings.HasPrefix(ref, "analysis://model-evaluation-reports/") {
		t.Fatalf("report_ref = %q（必须属于 model-evaluation 报告族）", ref)
	}
	if body["analysis_type"] != string(analysis.TypeModelEvaluation) {
		t.Fatalf("analysis_type = %v", body["analysis_type"])
	}
	if body["run_id"] != "aaaa1111aaaa1111aaaa1111aaaa1111aaaa1111aaaa1111aaaa1111aaaa1111" {
		t.Fatalf("run_id = %v, want definition_hash", body["run_id"])
	}
	evaluation, ok := body["evaluation"].(map[string]any)
	if !ok {
		t.Fatalf("evaluation 缺失：%v", body)
	}
	if evaluation["verdict"] != "passed" {
		t.Fatalf("verdict = %v, want passed", evaluation["verdict"])
	}
	if evaluation["net_of_cost_increment"] != 0.0485 {
		t.Fatalf("net_of_cost_increment = %v, want 0.0485", evaluation["net_of_cost_increment"])
	}

	resp, rawReport := get(t, srv, "/api/analysis/model-evaluation-report?report_ref="+url.QueryEscape(ref))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET status = %d, body = %s", resp.StatusCode, rawReport)
	}
	got := decode(t, rawReport)
	if got["report_hash"] != hash {
		t.Fatalf("回读 report_hash = %v, want %v（必须从报告体复算）", got["report_hash"], hash)
	}
	if got["report_ref"] != ref {
		t.Fatalf("回读 report_ref = %v, want %v", got["report_ref"], ref)
	}
}

// TestModelEvaluationReportIsIdempotentOnWire：同一请求两次 ⇒ 同一份报告。
func TestModelEvaluationReportIsIdempotentOnWire(t *testing.T) {
	srv, _ := newTestServer(t, analysis.Options{})
	status, first := post(t, srv, "/api/analysis/model-evaluation", meWireRequest(t))
	if status != http.StatusOK {
		t.Fatalf("status = %d, body = %s", status, first)
	}
	status, second := post(t, srv, "/api/analysis/model-evaluation", meWireRequest(t))
	if status != http.StatusOK {
		t.Fatalf("status = %d, body = %s", status, second)
	}
	a := decode(t, first)
	b := decode(t, second)
	if a["report_hash"] != b["report_hash"] || a["report_id"] != b["report_id"] {
		t.Fatalf("同输入两次报告不同：%v vs %v", a["report_hash"], b["report_hash"])
	}
}

// TestModelEvaluationReportWireRejections：缺参 / 未知字段 / 跨族 ref / 不存在坐标都 fail-closed。
func TestModelEvaluationReportWireRejections(t *testing.T) {
	srv, _ := newTestServer(t, analysis.Options{})

	t.Run("missing eval_id", func(t *testing.T) {
		body := strings.Replace(meWireRequest(t), `"eval_id": "0123456789abcdef0123456789abcdef"`, `"eval_id": ""`, 1)
		status, raw := post(t, srv, "/api/analysis/model-evaluation", body)
		if status != http.StatusBadRequest {
			t.Fatalf("status = %d, body = %s", status, raw)
		}
	})

	t.Run("unknown field", func(t *testing.T) {
		body := strings.Replace(meWireRequest(t), `"cost_bps": 15`, `"cost_bps": 15, "verdict": "passed"`, 1)
		status, raw := post(t, srv, "/api/analysis/model-evaluation", body)
		if status != http.StatusBadRequest {
			t.Fatalf("status = %d, body = %s（裁决由本仓派生，不接受调用方直给）", status, raw)
		}
	})

	t.Run("report_ref missing", func(t *testing.T) {
		resp, raw := get(t, srv, "/api/analysis/model-evaluation-report")
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("status = %d, body = %s", resp.StatusCode, raw)
		}
	})

	t.Run("foreign family ref", func(t *testing.T) {
		resp, raw := get(t, srv, "/api/analysis/model-evaluation-report?report_ref="+
			url.QueryEscape("analysis://actual-vs-expected-reports/abc"))
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("status = %d, body = %s（跨族 ref 必须当不存在）", resp.StatusCode, raw)
		}
	})

	t.Run("not found", func(t *testing.T) {
		resp, raw := get(t, srv, "/api/analysis/model-evaluation-report?report_ref="+
			url.QueryEscape("analysis://model-evaluation-reports/does-not-exist"))
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("status = %d, body = %s", resp.StatusCode, raw)
		}
	})
}
