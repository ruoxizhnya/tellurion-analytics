package analysis

// I-V25.P5（E-V25-2）：影子对照的 ΔSharpe / ΔMaxDD / ΔTurnover / 容量与置信区间。
//
// 边界：本仓只出对照报告（analytics 腿）。影子任务调度与同点回放归
// `tellurion-orchestration`（I-V25.P4），基线身份/口径版本化与晋级门禁归
// strategy/core（I-V25.P1/P2/P6）—— 这些外仓腿在证据文件里显式标未覆盖。
//
// 失败语义（设计 §1 V-25「缺 CI 报告不完整」）：样本不足以做 bootstrap、或指标表
// 未封存/指纹不符时，直接拒绝出报告，不给「看起来完整」的裸差值。

import (
	"math"
	"strconv"
)

const (
	// ShadowCaliberID 是影子增量报告的口径标识。
	ShadowCaliberID = "shadow.delta.v1"
	// MinShadowSamples 是做 bootstrap 区间的最小样本期数。
	MinShadowSamples = 20
	// DefaultBootstrapRounds 是 bootstrap 重采样次数（固定种子，可复现）。
	DefaultBootstrapRounds = 1000
	// DefaultCILevel 是区间置信水平。
	DefaultCILevel = 0.95
	// ShadowVerdict* 是主指标的三值结论。
	ShadowVerdictImproved    = "improved"
	ShadowVerdictNotImproved = "not_improved"
)

// 支持的指标名（与预注册表的 Name 对齐；不认识的名字直接拒绝而不是默默跳过）。
const (
	MetricSharpe      = "sharpe"
	MetricMaxDrawdown = "max_drawdown"
	MetricTurnover    = "turnover"
	MetricCapacity    = "capacity"
)

// ShadowSeries 是影子对照的一侧（逐期序列必须等长）。
type ShadowSeries struct {
	Label     string    `json:"label"`
	Returns   []float64 `json:"returns"`
	Turnovers []float64 `json:"turnovers"`
	Capacity  []float64 `json:"capacity"`
}

// Interval 是置信区间。
type Interval struct {
	Lower  float64 `json:"lower"`
	Upper  float64 `json:"upper"`
	Level  float64 `json:"level"`
	Method string  `json:"method"`
}

// MetricDelta 是一条指标的基线/影子/差值与区间。
type MetricDelta struct {
	Metric    string   `json:"metric"`
	Caliber   string   `json:"metric_caliber_id"`
	Direction string   `json:"direction"`
	Baseline  float64  `json:"baseline"`
	Candidate float64  `json:"candidate"`
	Delta     float64  `json:"delta"`
	CI        Interval `json:"ci"`
}

// ShadowDeltaReport 是影子增量报告。
type ShadowDeltaReport struct {
	Caliber        string        `json:"caliber"`
	RegistrationID string        `json:"registration_id"`
	Fingerprint    string        `json:"fingerprint"`
	BaselineLabel  string        `json:"baseline_label"`
	CandidateLabel string        `json:"candidate_label"`
	Samples        int           `json:"samples"`
	Primary        MetricDelta   `json:"primary"`
	Constraints    []MetricDelta `json:"constraints"`
	ConstraintsOK  bool          `json:"constraints_ok"`
	Verdict        string        `json:"verdict"`
	Complete       bool          `json:"complete"`
	Note           string        `json:"note,omitempty"`
}

// EvaluateShadow 出影子对照报告（注册表必须已封存且指纹一致）。
func EvaluateShadow(reg PreRegisteredMetrics, fingerprint string, baseline, candidate ShadowSeries) (ShadowDeltaReport, error) {
	if err := reg.Verify(fingerprint); err != nil {
		return ShadowDeltaReport{}, err
	}
	if err := validateShadowSeries("baseline", baseline); err != nil {
		return ShadowDeltaReport{}, err
	}
	if err := validateShadowSeries("candidate", candidate); err != nil {
		return ShadowDeltaReport{}, err
	}
	samples := len(baseline.Returns)
	if samples < MinShadowSamples {
		return ShadowDeltaReport{}, &IncompleteError{
			Missing: "shadow_samples",
			Detail:  "需要 ≥ " + strconv.Itoa(MinShadowSamples) + " 期，实际 " + strconv.Itoa(samples),
		}
	}
	if len(candidate.Returns) != samples {
		return ShadowDeltaReport{}, invalidf("shadow series length mismatch: baseline %d, candidate %d",
			samples, len(candidate.Returns))
	}

	primary, err := metricDelta(reg.Primary, baseline, candidate)
	if err != nil {
		return ShadowDeltaReport{}, err
	}
	report := ShadowDeltaReport{
		Caliber:        ShadowCaliberID,
		RegistrationID: reg.RegistrationID,
		Fingerprint:    reg.Fingerprint(),
		BaselineLabel:  baseline.Label,
		CandidateLabel: candidate.Label,
		Samples:        samples,
		Primary:        primary,
		ConstraintsOK:  true,
	}
	for _, spec := range reg.Constraints {
		delta, err := metricDelta(spec, baseline, candidate)
		if err != nil {
			return ShadowDeltaReport{}, err
		}
		report.Constraints = append(report.Constraints, delta)
		if !improves(spec.Direction, delta.Delta) {
			report.ConstraintsOK = false
		}
	}
	if improves(reg.Primary.Direction, primary.Delta) {
		report.Verdict = ShadowVerdictImproved
	} else {
		report.Verdict = ShadowVerdictNotImproved
	}
	report.Complete = primary.CI.Level > 0 && primary.CI.Upper > primary.CI.Lower
	if !report.Complete {
		report.Note = "置信区间缺失：报告不完整，不得据此晋级"
	}
	return report, nil
}

// metricDelta 计算一条指标的差值与 bootstrap 区间。
func metricDelta(spec MetricSpec, baseline, candidate ShadowSeries) (MetricDelta, error) {
	stat, baseSeries, candSeries, err := metricStatistic(spec.Name, baseline, candidate)
	if err != nil {
		return MetricDelta{}, err
	}
	base := stat(baseSeries)
	cand := stat(candSeries)
	ci, err := bootstrapDelta(baseSeries, candSeries, stat, DefaultBootstrapRounds, seedFor(spec.Name))
	if err != nil {
		return MetricDelta{}, err
	}
	return MetricDelta{
		Metric:    spec.Name,
		Caliber:   spec.CaliberID,
		Direction: spec.Direction,
		Baseline:  base,
		Candidate: cand,
		Delta:     cand - base,
		CI:        ci,
	}, nil
}

// metricStatistic 按指标名给出统计量与它使用的两条序列。
func metricStatistic(name string, baseline, candidate ShadowSeries) (func([]float64) float64, []float64, []float64, error) {
	switch name {
	case MetricSharpe:
		return sharpeOf, baseline.Returns, candidate.Returns, nil
	case MetricMaxDrawdown:
		return maxDrawdown, baseline.Returns, candidate.Returns, nil
	case MetricTurnover:
		return mean, baseline.Turnovers, candidate.Turnovers, nil
	case MetricCapacity:
		return mean, baseline.Capacity, candidate.Capacity, nil
	default:
		return nil, nil, nil, invalidf("unsupported shadow metric %q", name)
	}
}

// bootstrapDelta 用固定种子的成对重采样给出 Δ 的分位区间（缺样本或退化时拒绝）。
func bootstrapDelta(baseline, candidate []float64, stat func([]float64) float64, rounds int, seed uint64) (Interval, error) {
	if rounds <= 0 {
		rounds = DefaultBootstrapRounds
	}
	if len(baseline) < 2 || len(candidate) < 2 {
		return Interval{}, &IncompleteError{Missing: "shadow_ci", Detail: "样本不足以做 bootstrap"}
	}
	rng := &splitmix{state: seed}
	deltas := make([]float64, 0, rounds)
	for i := 0; i < rounds; i++ {
		baseSample := resample(baseline, rng)
		candSample := resample(candidate, rng)
		deltas = append(deltas, stat(candSample)-stat(baseSample))
	}
	alpha := (1 - DefaultCILevel) / 2
	ci := Interval{
		Lower:  quantile(deltas, alpha),
		Upper:  quantile(deltas, 1-alpha),
		Level:  DefaultCILevel,
		Method: "bootstrap",
	}
	if math.IsNaN(ci.Lower) || math.IsNaN(ci.Upper) {
		return Interval{}, &IncompleteError{Missing: "shadow_ci", Detail: "bootstrap 结果非有限数"}
	}
	return ci, nil
}

// maxDrawdown 返回区间最大回撤（正数，按净值峰谷）。
func maxDrawdown(returns []float64) float64 {
	if len(returns) == 0 {
		return 0
	}
	equity := 1.0
	peak := 1.0
	worst := 0.0
	for _, r := range returns {
		equity *= 1 + r
		if equity > peak {
			peak = equity
		}
		if peak > 0 {
			if dd := (peak - equity) / peak; dd > worst {
				worst = dd
			}
		}
	}
	return worst
}

func resample(values []float64, rng *splitmix) []float64 {
	out := make([]float64, len(values))
	for i := range out {
		out[i] = values[rng.intn(len(values))]
	}
	return out
}

// splitmix 是确定性 PRNG（SplitMix64），保证同一输入同一区间。
type splitmix struct{ state uint64 }

func (s *splitmix) next() uint64 {
	s.state += 0x9e3779b97f4a7c15
	z := s.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (s *splitmix) intn(n int) int {
	if n <= 0 {
		return 0
	}
	return int(s.next() % uint64(n))
}

// seedFor 把指标名映射成固定种子（同一指标每次同一区间）。
func seedFor(name string) uint64 {
	seed := uint64(1469598103934665603)
	for i := 0; i < len(name); i++ {
		seed ^= uint64(name[i])
		seed *= 1099511628211
	}
	return seed
}

func improves(direction string, delta float64) bool {
	if direction == DirectionLowerIsBetter {
		return delta < 0
	}
	return delta > 0
}

func validateShadowSeries(side string, series ShadowSeries) error {
	if series.Label == "" {
		return invalidf("shadow %s series requires a label", side)
	}
	if len(series.Returns) == 0 {
		return invalidf("shadow %s series has no returns", side)
	}
	if len(series.Turnovers) != len(series.Returns) {
		return invalidf("shadow %s turnovers = %d, want %d", side, len(series.Turnovers), len(series.Returns))
	}
	if len(series.Capacity) != len(series.Returns) {
		return invalidf("shadow %s capacity = %d, want %d", side, len(series.Capacity), len(series.Returns))
	}
	for _, v := range series.Returns {
		if !finite(v) {
			return invalidf("shadow %s returns contain non-finite value", side)
		}
	}
	return nil
}
