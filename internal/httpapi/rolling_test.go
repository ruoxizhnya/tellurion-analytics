package httpapi

import (
	"encoding/json"
	"math"
	"net/http"
	"testing"

	"tellurion-analytics/internal/analysis"
)

// waveResult 构造周期为 period 的波形收益结果（振幅 1%）。
func waveResult(id string, n, period int, cosine bool) *analysis.BacktestResponse {
	returns := make([]float64, n)
	values := make([]analysis.PortfolioValue, 0, n+1)
	value := 100.0
	values = append(values, analysis.PortfolioValue{Date: testDate, TotalValue: value})
	for i := 0; i < n; i++ {
		phase := 2 * math.Pi * float64(i) / float64(period)
		if cosine {
			returns[i] = 0.01 * math.Cos(phase)
		} else {
			returns[i] = 0.01 * math.Sin(phase)
		}
		value *= 1 + returns[i]
		values = append(values, analysis.PortfolioValue{Date: testDate.AddDate(0, 0, i+1), TotalValue: value})
	}
	return &analysis.BacktestResponse{ID: id, Status: analysis.ResultCompleted, PortfolioValues: values}
}

func TestCorrelation_RollingPayload(t *testing.T) {
	srv, _ := newTestServer(t, analysis.Options{Results: &stubReader{results: map[string]*analysis.BacktestResponse{
		"base":  waveResult("base", 120, 6, false),
		"cand":  waveResult("cand", 120, 6, true),
		"short": waveResult("short", 50, 6, false),
	}}})

	const rollingReq = `{"run_ids":["base","cand"],"baseline_run_ids":["base"],"candidate_run_id":"cand"}`
	status, body := post(t, srv, "/api/analysis/correlation", rollingReq)
	if status != http.StatusOK {
		t.Fatalf("rolling correlation: got %d %s", status, body)
	}
	m := decode(t, body)
	rolling, ok := m["rolling"].([]any)
	if !ok || len(rolling) != 4 {
		t.Fatalf("rolling = %v, want 4 windows", m["rolling"])
	}
	if _, ok := m["max_corr"].(float64); !ok {
		t.Fatalf("max_corr missing or not a number: %v", m["max_corr"])
	}
	pass, ok := m["pass"].(bool)
	if !ok {
		t.Fatalf("pass missing or not a bool: %v", m["pass"])
	}
	if !pass {
		t.Fatalf("pass = false for orthogonal pair, want true")
	}
	if m["method_version"] != analysis.RollingMethodVersion {
		t.Fatalf("method_version = %v, want %q", m["method_version"], analysis.RollingMethodVersion)
	}

	// 复算一致：同输入重复提交复用同一报告，rolling[] 逐元素相等
	status, again := post(t, srv, "/api/analysis/correlation", rollingReq)
	if status != http.StatusOK {
		t.Fatalf("replay: got %d %s", status, again)
	}
	replay := decode(t, again)
	if !jsonEqual(t, replay["rolling"], m["rolling"]) {
		t.Fatalf("rolling not reproducible:\n%v\n%v", m["rolling"], replay["rolling"])
	}

	// baseline_run_ids 缺省 ⇒ 400（滚动判定没有「已有策略集」不成立）
	status, body = post(t, srv, "/api/analysis/correlation", `{"candidate_run_id":"cand"}`)
	wantCode(t, status, body, http.StatusBadRequest, "invalid_params")

	// 有效样本不足 ⇒ 409 insufficient_sample（不返回默认通过）
	status, body = post(t, srv, "/api/analysis/correlation", `{"baseline_run_ids":["base"],"candidate_run_id":"short"}`)
	wantCode(t, status, body, http.StatusConflict, "insufficient_sample")
}

// jsonEqual 比较两段 JSON 数值形态（decode 后的 any）是否逐结构相等。
func jsonEqual(t *testing.T, a, b any) bool {
	t.Helper()
	left, err := json.Marshal(a)
	if err != nil {
		t.Fatalf("marshal left: %v", err)
	}
	right, err := json.Marshal(b)
	if err != nil {
		t.Fatalf("marshal right: %v", err)
	}
	return string(left) == string(right)
}
