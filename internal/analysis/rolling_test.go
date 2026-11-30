package analysis

import (
	"encoding/json"
	"errors"
	"math"
	"reflect"
	"testing"
)

// waveReturns 构造周期为 period 的波形收益（振幅 1%）。
// 同相 sin 两个窗口内完全相关；sin 与 cos 在整数个周期上正交（相关 0）。
func waveReturns(n, period int, cosine bool) []float64 {
	out := make([]float64, n)
	for i := range out {
		phase := 2 * math.Pi * float64(i) / float64(period)
		if cosine {
			out[i] = 0.01 * math.Cos(phase)
			continue
		}
		out[i] = 0.01 * math.Sin(phase)
	}
	return out
}

// rollingPayload 跑一次滚动相关性请求并解出报告体。
func rollingPayload(t *testing.T, svc *Service, req CorrelationRequest) CorrelationPayload {
	t.Helper()
	rep, err := svc.Correlation(t.Context(), req)
	if err != nil {
		t.Fatalf("Correlation: %v", err)
	}
	var payload CorrelationPayload
	if err := json.Unmarshal(rep.Body, &payload); err != nil {
		t.Fatalf("decode payload: %v", err)
	}
	return payload
}

func TestRollingCorrelation_HighPairFails(t *testing.T) {
	returns := waveReturns(120, 6, false)
	svc := newTestService(t, Options{Results: &fakeReader{results: map[string]*BacktestResponse{
		"base": curveResult("base", returns),
		"cand": curveResult("cand", returns), // 与基线同序列 ⇒ 滚动相关 1
	}}})

	payload := rollingPayload(t, svc, CorrelationRequest{
		BaselineRunIDs: []string{"base"},
		CandidateRunID: "cand",
	})

	// 120 个收益点 / 窗口 60 / 步长 20 ⇒ 起点 0、20、40、60 共 4 个窗口
	if len(payload.Rolling) != 4 {
		t.Fatalf("rolling windows = %d, want 4", len(payload.Rolling))
	}
	for _, w := range payload.Rolling {
		if w.BaselineRunID != "base" {
			t.Fatalf("baseline_run_id = %q, want base", w.BaselineRunID)
		}
		if w.WindowEnd-w.WindowStart+1 != DefaultCorrelationWindow {
			t.Fatalf("window [%d,%d] width != %d", w.WindowStart, w.WindowEnd, DefaultCorrelationWindow)
		}
		if math.Abs(w.Correlation-1.0) > 1e-9 {
			t.Fatalf("window %d correlation = %v, want 1.0", w.WindowStart, w.Correlation)
		}
	}
	if payload.MaxCorr == nil || math.Abs(*payload.MaxCorr-1.0) > 1e-9 {
		t.Fatalf("max_corr = %v, want 1.0", payload.MaxCorr)
	}
	if payload.Pass == nil {
		t.Fatal("pass is missing")
	}
	if *payload.Pass {
		t.Fatalf("pass = true for |corr| = 1.0, want false")
	}
	if payload.MethodVersion != RollingMethodVersion {
		t.Fatalf("method_version = %q, want %q", payload.MethodVersion, RollingMethodVersion)
	}
}

func TestRollingCorrelation_LowPairPasses(t *testing.T) {
	svc := newTestService(t, Options{Results: &fakeReader{results: map[string]*BacktestResponse{
		"base": curveResult("base", waveReturns(120, 6, false)),
		"cand": curveResult("cand", waveReturns(120, 6, true)),
	}}})

	req := CorrelationRequest{
		RunIDs:         []string{"base", "cand"},
		BaselineRunIDs: []string{"base"},
		CandidateRunID: "cand",
	}
	payload := rollingPayload(t, svc, req)

	if len(payload.Rolling) != 4 {
		t.Fatalf("rolling windows = %d, want 4", len(payload.Rolling))
	}
	for _, w := range payload.Rolling {
		if math.Abs(w.Correlation) > 1e-9 {
			t.Fatalf("window %d correlation = %v, want 0", w.WindowStart, w.Correlation)
		}
	}
	if payload.MaxCorr == nil || *payload.MaxCorr >= DefaultRollingThreshold {
		t.Fatalf("max_corr = %v, want < %v", payload.MaxCorr, DefaultRollingThreshold)
	}
	if payload.Pass == nil || !*payload.Pass {
		t.Fatalf("pass = %v, want true", payload.Pass)
	}

	// 复算一致性：同输入两次调用滚动结果逐元素相等
	again := rollingPayload(t, svc, req)
	if !reflect.DeepEqual(payload.Rolling, again.Rolling) {
		t.Fatalf("rolling not reproducible:\n%v\n%v", payload.Rolling, again.Rolling)
	}
}

func TestRollingCorrelation_InsufficientSample(t *testing.T) {
	// 59 个收益点不足一问窗口（默认 60），不得返回默认通过
	svc := newTestService(t, Options{Results: &fakeReader{results: map[string]*BacktestResponse{
		"base": curveResult("base", waveReturns(59, 6, false)),
		"cand": curveResult("cand", waveReturns(59, 6, true)),
	}}})

	_, err := svc.Correlation(t.Context(), CorrelationRequest{
		BaselineRunIDs: []string{"base"},
		CandidateRunID: "cand",
	})
	if !errors.Is(err, ErrInsufficientSample) {
		t.Fatalf("short curve: want ErrInsufficientSample, got %v", err)
	}

	// 窗口低于最小有效样本 40，同属 insufficient_sample（不静默取默认值）
	_, err = svc.Correlation(t.Context(), CorrelationRequest{
		BaselineRunIDs: []string{"base"},
		CandidateRunID: "cand",
		Window:         MinRollingSamples - 1,
	})
	if !errors.Is(err, ErrInsufficientSample) {
		t.Fatalf("window below minimum: want ErrInsufficientSample, got %v", err)
	}
}

func TestRollingCorrelation_MultipleBaselines(t *testing.T) {
	// b1 与候选同相（相关 1），b2 与候选正交（相关 0）且短于候选（截断到 70 点）
	svc := newTestService(t, Options{Results: &fakeReader{results: map[string]*BacktestResponse{
		"b1":   curveResult("b1", waveReturns(120, 6, false)),
		"b2":   curveResult("b2", waveReturns(70, 6, true)),
		"cand": curveResult("cand", waveReturns(120, 6, false)),
	}}})

	payload := rollingPayload(t, svc, CorrelationRequest{
		BaselineRunIDs: []string{"b2", "b1"},
		CandidateRunID: "cand",
	})

	// 基线按名字排序：b1 有 4 个窗口（120 点），b2 截断到 70 点只有 1 个窗口
	wantWindows := map[string]int{"b1": 4, "b2": 1}
	gotWindows := map[string]int{}
	for _, w := range payload.Rolling {
		gotWindows[w.BaselineRunID]++
	}
	if !reflect.DeepEqual(gotWindows, wantWindows) {
		t.Fatalf("windows per baseline = %v, want %v", gotWindows, wantWindows)
	}
	if payload.Pass == nil || *payload.Pass {
		t.Fatalf("pass = %v, want false（b1 完全相关）", payload.Pass)
	}
	if payload.MaxCorr == nil || math.Abs(*payload.MaxCorr-1.0) > 1e-9 {
		t.Fatalf("max_corr = %v, want 1.0", payload.MaxCorr)
	}
}

func TestRollingCorrelation_DegenerateWindow(t *testing.T) {
	// 候选收益恒为 0（净值不变）⇒ 窗口内方差为 0，Pearson 未定义
	constant := make([]float64, 120)
	svc := newTestService(t, Options{Results: &fakeReader{results: map[string]*BacktestResponse{
		"flat": curveResult("flat", constant),
		"b":    curveResult("b", waveReturns(120, 6, false)),
		"c":    curveResult("c", waveReturns(120, 6, true)),
	}}})

	_, err := svc.Correlation(t.Context(), CorrelationRequest{
		RunIDs:         []string{"b", "c"},
		BaselineRunIDs: []string{"b"},
		CandidateRunID: "flat",
	})
	mustIncompleteMissing(t, err, "non-degenerate returns of flat / b")
}

func TestRollingCorrelation_RollingRunTooShort(t *testing.T) {
	// 矩阵内的 run 正常，但滚动基线点数不足 MinEquityPoints ⇒ 整体拒算
	svc := newTestService(t, Options{Results: &fakeReader{results: map[string]*BacktestResponse{
		"b":     curveResult("b", waveReturns(120, 6, false)),
		"c":     curveResult("c", waveReturns(120, 6, true)),
		"short": curveResult("short", waveReturns(19, 6, false)),
	}}})

	_, err := svc.Correlation(t.Context(), CorrelationRequest{
		RunIDs:         []string{"b", "c"},
		BaselineRunIDs: []string{"short"},
		CandidateRunID: "c",
	})
	mustIncompleteMissing(t, err, "equity_curve")
}

func TestRollingCorrelation_MidPairThresholdDecides(t *testing.T) {
	// 候选 = 0.6·sin + 0.8·cos ⇒ 与基线的窗口相关恒为 0.6：
	// 默认阈值 0.5 ⇒ pass=false；显式放宽到 0.7 ⇒ pass=true。
	const sinWeight, cosWeight = 0.6, 0.8
	mixed := make([]float64, 120)
	for i := range mixed {
		phase := 2 * math.Pi * float64(i) / 6
		mixed[i] = 0.01 * (sinWeight*math.Sin(phase) + cosWeight*math.Cos(phase))
	}
	svc := newTestService(t, Options{Results: &fakeReader{results: map[string]*BacktestResponse{
		"base": curveResult("base", waveReturns(120, 6, false)),
		"cand": curveResult("cand", mixed),
	}}})

	relaxed := CorrelationRequest{BaselineRunIDs: []string{"base"}, CandidateRunID: "cand"}
	strict := rollingPayload(t, svc, relaxed)
	if strict.MaxCorr == nil || math.Abs(*strict.MaxCorr-0.6) > 1e-9 {
		t.Fatalf("max_corr = %v, want 0.6", strict.MaxCorr)
	}
	if strict.Pass == nil || *strict.Pass {
		t.Fatalf("默认阈值下 pass = %v, want false（0.6 >= 0.5）", strict.Pass)
	}

	relaxed.Threshold = 0.7
	loose := rollingPayload(t, svc, relaxed)
	if loose.Pass == nil || !*loose.Pass {
		t.Fatalf("阈值 0.7 下 pass = %v, want true（0.6 < 0.7）", loose.Pass)
	}
}

func TestRollingCorrelation_RequestValidation(t *testing.T) {
	svc := newTestService(t, Options{Results: &fakeReader{results: map[string]*BacktestResponse{
		"a": curveResult("a", waveReturns(120, 6, false)),
		"b": curveResult("b", waveReturns(120, 6, true)),
		"c": curveResult("c", waveReturns(120, 6, false)),
	}}})

	cases := []struct {
		name string
		req  CorrelationRequest
	}{
		{"missing baseline", CorrelationRequest{CandidateRunID: "b"}},
		{"missing candidate", CorrelationRequest{BaselineRunIDs: []string{"a"}}},
		{"candidate in baseline", CorrelationRequest{BaselineRunIDs: []string{"a", "b"}, CandidateRunID: "b"}},
		{"empty baseline id", CorrelationRequest{BaselineRunIDs: []string{" "}, CandidateRunID: "b"}},
		{"negative window", CorrelationRequest{BaselineRunIDs: []string{"a"}, CandidateRunID: "b", Window: -1}},
		{"threshold above 1", CorrelationRequest{BaselineRunIDs: []string{"a"}, CandidateRunID: "b", Threshold: 1.5}},
		{"threshold negative", CorrelationRequest{BaselineRunIDs: []string{"a"}, CandidateRunID: "b", Threshold: -0.5}},
		{"empty run id", CorrelationRequest{RunIDs: []string{"a", " "}}},
		{"too many distinct runs", CorrelationRequest{
			RunIDs:         []string{"r0", "r1", "r2", "r3", "r4", "r5", "r6", "r7"},
			BaselineRunIDs: []string{"a"},
			CandidateRunID: "b",
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := svc.Correlation(t.Context(), tc.req); !errors.Is(err, ErrInvalidParams) {
				t.Fatalf("want ErrInvalidParams, got %v", err)
			}
		})
	}

	// 基线 run 不可用 ⇒ 点名 404（不返回空滚动结果）
	if _, err := svc.Correlation(t.Context(), CorrelationRequest{
		BaselineRunIDs: []string{"missing"},
		CandidateRunID: "b",
	}); !errors.Is(err, ErrRunNotFound) {
		t.Fatalf("missing baseline: want ErrRunNotFound, got %v", err)
	}
}

func TestRollingCorrelation_ParamsChangeReport(t *testing.T) {
	svc := newTestService(t, Options{Results: &fakeReader{results: map[string]*BacktestResponse{
		"base": curveResult("base", waveReturns(120, 6, false)),
		"cand": curveResult("cand", waveReturns(120, 6, true)),
	}}})

	base := CorrelationRequest{BaselineRunIDs: []string{"base"}, CandidateRunID: "cand"}
	first, err := svc.Correlation(t.Context(), base)
	if err != nil {
		t.Fatalf("Correlation: %v", err)
	}
	changedWindow := base
	changedWindow.Window = 40
	second, err := svc.Correlation(t.Context(), changedWindow)
	if err != nil {
		t.Fatalf("Correlation: %v", err)
	}
	if first.ReportID == second.ReportID {
		t.Fatal("window 调整未改变 report_id：参数未进入 params_hash")
	}

	changedThreshold := base
	changedThreshold.Threshold = 0.2
	third, err := svc.Correlation(t.Context(), changedThreshold)
	if err != nil {
		t.Fatalf("Correlation: %v", err)
	}
	if first.ReportID == third.ReportID {
		t.Fatal("threshold 调整未改变 report_id：参数未进入 params_hash")
	}
}

func TestCorrelationLegacyPayloadOmitsRollingFields(t *testing.T) {
	svc := newTestService(t, Options{Results: &fakeReader{results: map[string]*BacktestResponse{
		"a": curveResult("a", alternatingReturns(35)),
		"b": curveResult("b", alternatingReturns(35)),
	}}})

	rep, err := svc.Correlation(t.Context(), CorrelationRequest{RunIDs: []string{"a", "b"}})
	if err != nil {
		t.Fatalf("Correlation: %v", err)
	}
	var fields map[string]any
	if err := json.Unmarshal(rep.Body, &fields); err != nil {
		t.Fatalf("decode payload: %v", err)
	}
	for _, key := range []string{"rolling", "max_corr", "pass", "method_version"} {
		if _, ok := fields[key]; ok {
			t.Fatalf("legacy payload 不应带 %q 字段（加字段须 omitempty）", key)
		}
	}
}
