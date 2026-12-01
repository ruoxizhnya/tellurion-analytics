package stress

// I-V14.P2（E-V14-1）的行为判据：GARCH(1,1) / GJR 条件波动生成。
//
// 判据分四段：
//  1. 参数恢复：已知参数生成的序列必须估回容差内（估不回来就是「给了组看着合理的数」）；
//  2. 口径取自 kit：基线波动/漂移与 kit `process.FitGBM` 逐位一致，均值项与 kit
//     `statistics.Mean` 一致——本仓没有第二份 GBM/OU 估计器；
//  3. 失败语义：不收敛 / 非平稳 / 输入不足一律不可评估（IncompleteError），不给参数；
//  4. 生成：路径期数、同 seed 逐位可复现、GARCH 路径经 `EvaluateFacts` 留痕。

import (
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/ruoxizhnya/tellurion-kit/statistics"
	"github.com/ruoxizhnya/tellurion-kit/statistics/process"

	"tellurion-analytics/internal/analysis"
)

// garchTruth 是生成夹具用的真实参数。
type garchTruth struct {
	Omega float64
	Alpha float64
	Gamma float64
	Beta  float64
}

func (g garchTruth) persistence() float64 { return g.Alpha + g.Gamma/2 + g.Beta }

func (g garchTruth) params() garchParams {
	return garchParams{omega: g.Omega, alpha: g.Alpha, gamma: g.Gamma, beta: g.Beta}
}

// syntheticGARCHPrices 按给定参数生成价格路径（对数收益即模型收益）。
func syntheticGARCHPrices(n int, truth garchTruth, seed uint64) []float64 {
	r := newRNG(seed)
	s2 := truth.Omega / (1 - truth.persistence())
	prev := 0.0
	price := 100.0
	prices := make([]float64, 0, n+1)
	prices = append(prices, price)
	for i := 0; i < n; i++ {
		e2 := prev * prev
		s2 = truth.Omega + truth.Alpha*e2 + truth.Beta*s2
		if prev < 0 {
			s2 += truth.Gamma * e2
		}
		eps := math.Sqrt(s2) * r.normal()
		price *= math.Exp(eps)
		prices = append(prices, price)
		prev = eps
	}
	return prices
}

func TestGARCHRecovery(t *testing.T) {
	truth := garchTruth{Omega: 4e-6, Alpha: 0.09, Beta: 0.88}
	prices := syntheticGARCHPrices(4000, truth, 20261201)

	fit, err := FitGARCH(prices, 1, GARCHSpec{Model: ModelGARCH11})
	if err != nil {
		t.Fatalf("FitGARCH: %v", err)
	}
	if fit.Caliber != GARCHCaliberID || fit.Model != ModelGARCH11 {
		t.Fatalf("口径/模型 = %q/%q，want %q/%q", fit.Caliber, fit.Model, GARCHCaliberID, ModelGARCH11)
	}
	if math.Abs(fit.Alpha-truth.Alpha) > 0.06 {
		t.Fatalf("α 恢复失败：估 %v，真值 %v", fit.Alpha, truth.Alpha)
	}
	if math.Abs(fit.Beta-truth.Beta) > 0.06 {
		t.Fatalf("β 恢复失败：估 %v，真值 %v", fit.Beta, truth.Beta)
	}
	if math.Abs(fit.Persistence-truth.persistence()) > 0.05 {
		t.Fatalf("持续性恢复失败：估 %v，真值 %v", fit.Persistence, truth.persistence())
	}
	if fit.Gamma != 0 {
		t.Fatalf("GARCH(1,1) 不该有杠杆项，得到 γ=%v", fit.Gamma)
	}
	if !fit.Stationary {
		t.Fatal("α+β<1 应判平稳")
	}
	if fit.SampleSize != len(prices)-1 {
		t.Fatalf("样本期数 = %d，want %d", fit.SampleSize, len(prices)-1)
	}

	// 口径取自 kit：本仓不另写 GBM 估计器，也不另写均值估计。
	baseline, err := process.FitGBM(prices, 1)
	if err != nil {
		t.Fatalf("kit FitGBM: %v", err)
	}
	if fit.Baseline.Volatility != baseline.Volatility || fit.Baseline.Drift != baseline.Drift {
		t.Fatalf("基线未取自 kit：%+v vs kit drift=%v vol=%v",
			fit.Baseline, baseline.Drift, baseline.Volatility)
	}
	if fit.Mu != statistics.Mean(statistics.LogReturns(prices)) {
		t.Fatalf("均值项未取自 kit statistics.Mean：%v", fit.Mu)
	}
	if !strings.Contains(fit.Baseline.Source, "tellurion-kit") {
		t.Fatalf("基线来源未点名 kit：%q", fit.Baseline.Source)
	}
}

func TestGARCHGJRLeverage(t *testing.T) {
	truth := garchTruth{Omega: 2e-6, Alpha: 0.02, Gamma: 0.10, Beta: 0.86}
	prices := syntheticGARCHPrices(4000, truth, 20261202)

	gjr, err := FitGARCH(prices, 1, GARCHSpec{Model: ModelGJR})
	if err != nil {
		t.Fatalf("FitGARCH(gjr): %v", err)
	}
	if gjr.Gamma <= 0 {
		t.Fatalf("负收益冲击项 γ 应显著为正，得到 %v", gjr.Gamma)
	}
	if math.Abs(gjr.Persistence-truth.persistence()) > 0.06 {
		t.Fatalf("GJR 持续性恢复失败：估 %v，真值 %v", gjr.Persistence, truth.persistence())
	}

	symmetric, err := FitGARCH(prices, 1, GARCHSpec{Model: ModelGARCH11})
	if err != nil {
		t.Fatalf("FitGARCH(garch11): %v", err)
	}
	if !(gjr.LogLikelihood > symmetric.LogLikelihood) {
		t.Fatalf("同一序列上 GJR 似然应高于对称 GARCH：gjr=%v garch11=%v",
			gjr.LogLikelihood, symmetric.LogLikelihood)
	}
}

func TestGARCHNotConverged(t *testing.T) {
	truth := garchTruth{Omega: 4e-6, Alpha: 0.09, Beta: 0.88}
	prices := syntheticGARCHPrices(600, truth, 20261203)

	fit, err := FitGARCH(prices, 1, GARCHSpec{Model: ModelGARCH11, MaxIterations: 1})
	if err == nil {
		t.Fatal("迭代上限内没收敛却返回了参数（不许给「看着合理」的数）")
	}
	if !isIncomplete(err, "garch_convergence") {
		t.Fatalf("不收敛必须是不可评估（garch_convergence），得到 %v", err)
	}
	if fit.Alpha != 0 || fit.Beta != 0 || fit.Omega != 0 {
		t.Fatalf("失败时必须不返回参数：%+v", fit)
	}
}

func TestGARCHStationarityGate(t *testing.T) {
	// α+β→1 的 IGARCH 型序列没有有限无条件方差；拟合只能判「不可评估」。
	truth := garchTruth{Omega: 1e-8, Alpha: 0.12, Beta: 0.879}
	prices := syntheticGARCHPrices(3000, truth, 20261204)
	if _, err := FitGARCH(prices, 1, GARCHSpec{Model: ModelGARCH11, MaxPersistence: 0.5}); err == nil {
		t.Fatal("持续性越过闸门时必须拒绝")
	} else if !isIncomplete(err, "garch_stationarity") {
		t.Fatalf("应按平稳性闸门拒绝，得到 %v", err)
	}
}

func TestGARCHRejectsBadInput(t *testing.T) {
	prices := syntheticGARCHPrices(400, garchTruth{Omega: 4e-6, Alpha: 0.09, Beta: 0.88}, 20261205)

	if _, err := FitGARCH(prices, 1, GARCHSpec{Model: "arch"}); !errors.Is(err, analysis.ErrInvalidParams) {
		t.Fatalf("未知模型必须 400，得到 %v", err)
	}
	if _, err := FitGARCH(prices[:MinGARCHSamples], 1, GARCHSpec{Model: ModelGARCH11}); !isIncomplete(err, "garch_source_returns") {
		t.Fatalf("样本不足必须不可评估，得到 %v", err)
	}
	if _, err := FitGARCH(prices, 0, GARCHSpec{Model: ModelGARCH11}); !errors.Is(err, analysis.ErrInvalidParams) {
		t.Fatalf("dt≤0 必须 400，得到 %v", err)
	}
	flat := make([]float64, 200)
	for i := range flat {
		flat[i] = 10
	}
	if _, err := FitGARCH(flat, 1, GARCHSpec{Model: ModelGARCH11}); !isIncomplete(err, "garch_source_returns") {
		t.Fatalf("零波动序列必须不可评估，得到 %v", err)
	}

	if _, err := GenerateGARCH(prices, 1, GARCHSpec{Model: ModelGARCH11, Paths: 0}); !errors.Is(err, analysis.ErrInvalidParams) {
		t.Fatalf("路径数为 0 必须 400，得到 %v", err)
	}
	if _, err := GenerateGARCH(prices, 1, GARCHSpec{Model: ModelGARCH11, Paths: MaxStressPaths + 1}); !errors.Is(err, analysis.ErrInvalidParams) {
		t.Fatalf("路径数越界必须 400，得到 %v", err)
	}
	if _, err := GenerateGARCH(prices, 1, GARCHSpec{Model: ModelGARCH11, Paths: 2, Horizon: -1}); !errors.Is(err, analysis.ErrInvalidParams) {
		t.Fatalf("负 horizon 必须 400，得到 %v", err)
	}
}

func TestGARCHPaths(t *testing.T) {
	truth := garchTruth{Omega: 4e-6, Alpha: 0.09, Beta: 0.88}
	prices := syntheticGARCHPrices(600, truth, 20261206)
	spec := GARCHSpec{Model: ModelGARCH11, Paths: 6, Seed: 20261201}

	first, err := GenerateGARCH(prices, 1, spec)
	if err != nil {
		t.Fatalf("GenerateGARCH: %v", err)
	}
	if len(first.Samples) != spec.Paths || first.Horizon != len(prices)-1 {
		t.Fatalf("路径数/期数 = %d/%d，want %d/%d", len(first.Samples), first.Horizon, spec.Paths, len(prices)-1)
	}
	for i, path := range first.Samples {
		if len(path) != first.Horizon {
			t.Fatalf("路径 %d 期数 = %d，want %d", i, len(path), first.Horizon)
		}
	}

	second, err := GenerateGARCH(prices, 1, spec)
	if err != nil {
		t.Fatalf("GenerateGARCH(again): %v", err)
	}
	for i := range first.Samples {
		for j := range first.Samples[i] {
			if first.Samples[i][j] != second.Samples[i][j] {
				t.Fatalf("同 seed 不同结果：path=%d t=%d %v != %v", i, j, first.Samples[i][j], second.Samples[i][j])
			}
		}
	}

	other, err := GenerateGARCH(prices, 1, GARCHSpec{Model: ModelGARCH11, Paths: 6, Seed: 20261202})
	if err != nil {
		t.Fatalf("GenerateGARCH(other seed): %v", err)
	}
	if first.Samples[0][0] == other.Samples[0][0] {
		t.Fatal("换 seed 应换路径")
	}
}

func TestGARCHFacts(t *testing.T) {
	truth := garchTruth{Omega: 4e-6, Alpha: 0.09, Beta: 0.88}
	prices := syntheticGARCHPrices(400, truth, 20261207)

	report, err := EvaluateGARCHFacts(prices, 1, GARCHSpec{Model: ModelGARCH11, Paths: 8, Seed: 7}, FactSpec{})
	if err != nil {
		t.Fatalf("EvaluateGARCHFacts: %v", err)
	}
	if len(report.Facts.Facts) != 5 {
		t.Fatalf("事实条目 = %d，want 5", len(report.Facts.Facts))
	}
	if report.Facts.SourceSamples != len(prices)-1 || report.Facts.SyntheticPaths != 8 {
		t.Fatalf("源期数/路径数 = %d/%d，want %d/8",
			report.Facts.SourceSamples, report.Facts.SyntheticPaths, len(prices)-1)
	}
	// GARCH 的看家本事是波动聚集：这条不过说明生成器没把条件波动带出来。
	for _, fact := range report.Facts.Facts {
		if fact.Name == FactVolatilityClustering && !fact.Pass {
			t.Fatalf("GARCH 路径未通过波动聚集：源=%v 合成=%v", fact.Source, fact.Synthetic)
		}
	}
	if report.Fit.Model != ModelGARCH11 || report.Fit.Persistence <= 0 {
		t.Fatalf("报告未带可用的拟合：%+v", report.Fit)
	}

	// 接线点必须把生成侧的错误原样传出去：不可评估时不能返回半份报告。
	if _, err := EvaluateGARCHFacts(prices, 1, GARCHSpec{Model: "arch", Paths: 2}, FactSpec{}); !errors.Is(err, analysis.ErrInvalidParams) {
		t.Fatalf("未知模型必须 400，得到 %v", err)
	}
	if _, err := EvaluateGARCHFacts(prices[:MinGARCHSamples], 1, GARCHSpec{Model: ModelGARCH11, Paths: 2}, FactSpec{}); !isIncomplete(err, "garch_source_returns") {
		t.Fatalf("样本不足必须不可评估，得到 %v", err)
	}
}

// isIncomplete 判定 err 是否为点名某缺件 / 不可评估项的 IncompleteError。
func isIncomplete(err error, missing string) bool {
	var target *analysis.IncompleteError
	if !errors.As(err, &target) {
		return false
	}
	return target.Missing == missing
}
