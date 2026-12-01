package analysis

// I-V05.P3（E-V05-2）：数据源/因子的边际贡献评估。
//
// 口径：给「不含该数据源」与「含该数据源」两条策略收益曲线 + 该因子的信号值与
// 前瞻收益，出 IC 与 ΔSharpe / ΔMaxDD / ΔTurnover 及其 bootstrap 区间。
//
// 失败语义（设计 §1 V-05）：样本不足标「不可判定」，不给方向；IC 退化（因子无方差）
// 直接拒绝，而不是给 0 假装「无贡献」。
//
// 口径边界（ADR-048 D1）：净值/回撤/Sharpe 的权威定义在 core `pkg/backtest/metrics`，
// 本文件是 analytics 侧参考实现，报告头必须带 `metric_caliber_id`。

import "strconv"

const (
	// ContributionCaliberID 是边际贡献评估的口径标识。
	ContributionCaliberID = "contribution.marginal.v1"
	// MinContributionSamples 是可下结论的最小样本期数。
	MinContributionSamples = 20
	// 结论三值：有显著正贡献 / 无证据 / 不可判定。
	ContributionVerdictPositive     = "contributes"
	ContributionVerdictNoEvidence   = "no_evidence"
	ContributionVerdictUndetermined = "undetermined"
)

// ContributionRequest 是边际贡献评估的入参。
type ContributionRequest struct {
	SourceID string `json:"source_id"`
	// BaseReturns / AugmentedReturns：不含/含该数据源的逐期策略收益（等长）。
	BaseReturns      []float64 `json:"base_returns"`
	AugmentedReturns []float64 `json:"augmented_returns"`
	// BaseTurnovers / AugmentedTurnovers：两侧逐期换手（等长）。
	BaseTurnovers      []float64 `json:"base_turnovers"`
	AugmentedTurnovers []float64 `json:"augmented_turnovers"`
	// FactorValues / ForwardReturns：因子信号与前瞻收益（等长，用于 IC）。
	FactorValues   []float64 `json:"factor_values"`
	ForwardReturns []float64 `json:"forward_returns"`
}

// ContributionReport 是边际贡献报告。
type ContributionReport struct {
	Caliber  string `json:"caliber"`
	SourceID string `json:"source_id"`
	Samples  int    `json:"samples"`
	Known    bool   `json:"known"`
	Note     string `json:"note,omitempty"`

	IC   float64  `json:"ic"`
	ICCI Interval `json:"ic_ci"`

	DeltaSharpe      MetricDelta `json:"delta_sharpe"`
	DeltaMaxDrawdown MetricDelta `json:"delta_max_drawdown"`
	DeltaTurnover    MetricDelta `json:"delta_turnover"`

	Verdict string `json:"verdict"`
}

// EvaluateContribution 出边际贡献报告。
func EvaluateContribution(req ContributionRequest) (ContributionReport, error) {
	if req.SourceID == "" {
		return ContributionReport{}, invalidf("contribution source_id is required")
	}
	samples, err := validateContribution(req)
	if err != nil {
		return ContributionReport{}, err
	}
	report := ContributionReport{
		Caliber:  ContributionCaliberID,
		SourceID: req.SourceID,
		Samples:  samples,
	}
	report.Known, report.Note = judgeContributionSamples(samples)
	if !report.Known {
		report.Verdict = ContributionVerdictUndetermined
		return report, nil
	}

	ic := pearson(req.FactorValues, req.ForwardReturns)
	if ic != ic {
		return ContributionReport{}, &IncompleteError{Missing: "contribution_ic", Detail: "因子或前瞻收益方差为 0，IC 不可判定"}
	}
	report.IC = ic
	icCI, err := bootstrapIC(req.FactorValues, req.ForwardReturns, DefaultBootstrapRounds, seedFor("contribution:ic"))
	if err != nil {
		return ContributionReport{}, err
	}
	report.ICCI = icCI

	sharpe, err := contributionDelta("sharpe", "metrics.sharpe.daily.v1", req.BaseReturns, req.AugmentedReturns, sharpeOf)
	if err != nil {
		return ContributionReport{}, err
	}
	report.DeltaSharpe = sharpe
	maxDD, err := contributionDelta("max_drawdown", "metrics.max_drawdown.daily.v1", req.BaseReturns, req.AugmentedReturns, maxDrawdown)
	if err != nil {
		return ContributionReport{}, err
	}
	report.DeltaMaxDrawdown = maxDD
	turnover, err := contributionDelta("turnover", "metrics.turnover.daily.v1", req.BaseTurnovers, req.AugmentedTurnovers, mean)
	if err != nil {
		return ContributionReport{}, err
	}
	report.DeltaTurnover = turnover

	if sharpe.CI.Lower > 0 {
		report.Verdict = ContributionVerdictPositive
	} else {
		report.Verdict = ContributionVerdictNoEvidence
		report.Note = "ΔSharpe 的区间下沿未大于 0：无证据表明有正贡献"
	}
	return report, nil
}

// contributionDelta 计算一条指标在「基线 → 增强」上的差值与区间。
func contributionDelta(name, caliber string, base, augmented []float64, stat func([]float64) float64) (MetricDelta, error) {
	ci, err := bootstrapDelta(base, augmented, stat, DefaultBootstrapRounds, seedFor("contribution:"+name))
	if err != nil {
		return MetricDelta{}, err
	}
	baseValue := stat(base)
	augValue := stat(augmented)
	return MetricDelta{
		Metric:    name,
		Caliber:   caliber,
		Direction: DirectionHigherIsBetter,
		Baseline:  baseValue,
		Candidate: augValue,
		Delta:     augValue - baseValue,
		CI:        ci,
	}, nil
}

// judgeContributionSamples 是边际贡献的小样本纪律。
func judgeContributionSamples(samples int) (bool, string) {
	if samples >= MinContributionSamples {
		return true, ""
	}
	return false, "样本不足：" + strconv.Itoa(samples) + " < " + strconv.Itoa(MinContributionSamples) + "，不可判定"
}

// validateContribution 校验入参长度一致，并返回共同样本期数。
func validateContribution(req ContributionRequest) (int, error) {
	samples := len(req.BaseReturns)
	if samples == 0 {
		return 0, &IncompleteError{Missing: "contribution_returns"}
	}
	pairs := []struct {
		name string
		got  int
	}{
		{"augmented_returns", len(req.AugmentedReturns)},
		{"base_turnovers", len(req.BaseTurnovers)},
		{"augmented_turnovers", len(req.AugmentedTurnovers)},
		{"factor_values", len(req.FactorValues)},
		{"forward_returns", len(req.ForwardReturns)},
	}
	for _, pair := range pairs {
		if pair.got != samples {
			return 0, invalidf("contribution %s = %d, want %d", pair.name, pair.got, samples)
		}
	}
	return samples, nil
}

// bootstrapIC 是成对重采样的 IC 区间（因子与前瞻收益必须同索引重采样）。
func bootstrapIC(factor, forward []float64, rounds int, seed uint64) (Interval, error) {
	if len(factor) != len(forward) || len(factor) < 2 {
		return Interval{}, &IncompleteError{Missing: "contribution_ic"}
	}
	if rounds <= 0 {
		rounds = DefaultBootstrapRounds
	}
	rng := &splitmix{state: seed}
	ics := make([]float64, 0, rounds)
	for i := 0; i < rounds; i++ {
		f := make([]float64, len(factor))
		r := make([]float64, len(forward))
		for j := range f {
			idx := rng.intn(len(factor))
			f[j] = factor[idx]
			r[j] = forward[idx]
		}
		value := pearson(f, r)
		if value != value {
			continue
		}
		ics = append(ics, value)
	}
	if len(ics) == 0 {
		return Interval{}, &IncompleteError{Missing: "contribution_ic", Detail: "bootstrap 全部退化"}
	}
	alpha := (1 - DefaultCILevel) / 2
	return Interval{
		Lower:  quantile(ics, alpha),
		Upper:  quantile(ics, 1-alpha),
		Level:  DefaultCILevel,
		Method: "bootstrap",
	}, nil
}
