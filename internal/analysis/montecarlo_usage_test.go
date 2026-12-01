package analysis

// I-V14.P6（E-V14-3）：合成数据的使用纪律。
//
// 钉住三件事：
//   - 用途是闭集：只放行压力用途，调参/晋级用途在入口 400 拒绝并点名传入值；
//   - 拒绝发生在**落报告之前**（调参用途不得留下一份看起来正常的报告）；
//   - 正常报告体自证用途（usage / usage_note / caliber 三件套）。

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestSyntheticUsage(t *testing.T) {
	// 1. 用途闭集。
	for _, usage := range []string{"", SyntheticUsageStressOnly} {
		if err := ValidateSyntheticUsage(usage); err != nil {
			t.Fatalf("压力用途 %q 不该被拒：%v", usage, err)
		}
	}
	for _, usage := range []string{SyntheticUsageTuning, "param_search", "promotion"} {
		err := ValidateSyntheticUsage(usage)
		if err == nil {
			t.Fatalf("用途 %q 必须被拒（合成数据不得进调参/晋级链）", usage)
		}
		if !errors.Is(err, ErrSyntheticUsageForbidden) {
			t.Fatalf("用途 %q 的拒绝原因不是 ErrSyntheticUsageForbidden：%v", usage, err)
		}
		if !errors.Is(err, ErrInvalidParams) {
			t.Fatalf("用途 %q 必须映射成 400 invalid_params：%v", usage, err)
		}
		if !strings.Contains(err.Error(), usage) {
			t.Fatalf("拒绝错误没点名传入值：%v", err)
		}
	}

	// 2. 服务入口拒绝调参用途，且不落报告。
	store := NewMemory()
	reader := &fakeReader{results: map[string]*BacktestResponse{"r1": testResult("r1", 40)}}
	svc := newTestService(t, Options{Store: store, Results: reader})
	seed := int64(7)
	if _, err := svc.MonteCarlo(t.Context(), MonteCarloRequest{
		RunID: "r1", N: 10, Seed: &seed, Purpose: SyntheticUsageTuning,
	}); !errors.Is(err, ErrSyntheticUsageForbidden) {
		t.Fatalf("调参用途必须被入口拒绝，实际：%v", err)
	}
	if len(store.reports) != 0 {
		t.Fatalf("调参用途不得落报告，实际落了 %d 份", len(store.reports))
	}

	// 3. 正常报告体自证用途。
	rep, err := svc.MonteCarlo(t.Context(), MonteCarloRequest{RunID: "r1", N: 10, Seed: &seed})
	if err != nil {
		t.Fatalf("MonteCarlo: %v", err)
	}
	stored, err := svc.GetReport(t.Context(), rep.ReportID)
	if err != nil {
		t.Fatalf("GetReport: %v", err)
	}
	var payload MonteCarloPayload
	if err := json.Unmarshal(stored.Body, &payload); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if payload.Usage != SyntheticUsageStressOnly {
		t.Fatalf("报告体 usage = %q, want %q", payload.Usage, SyntheticUsageStressOnly)
	}
	if payload.UsageNote == "" {
		t.Fatal("报告体必须带用途说明（usage_note）")
	}
	if payload.Caliber != MonteCarloCaliberID {
		t.Fatalf("报告体 caliber = %q, want %q", payload.Caliber, MonteCarloCaliberID)
	}

	// 4. 显式 stress_only 与缺省是同一身份（用途是纪律标记，不是计算输入）。
	explicit, err := svc.MonteCarlo(t.Context(), MonteCarloRequest{
		RunID: "r1", N: 10, Seed: &seed, Purpose: SyntheticUsageStressOnly,
	})
	if err != nil {
		t.Fatalf("显式 stress_only: %v", err)
	}
	if explicit.ReportID != rep.ReportID {
		t.Fatalf("用途不该改变报告身份：%s vs %s", explicit.ReportID, rep.ReportID)
	}
}
