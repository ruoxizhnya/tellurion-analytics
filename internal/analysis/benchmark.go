package analysis

import (
	"crypto/sha256"
	"encoding/hex"
	"math"
	"sort"
	"strings"
	"time"
)

// DefaultRollingWindow 是滚动超额对比的默认窗口（交易日）。
const DefaultRollingWindow = 20

// BenchmarkRequest 是 POST /api/analysis/benchmark 的入参。
type BenchmarkRequest struct {
	RunID         string `json:"run_id"`
	BenchmarkCode string `json:"benchmark_code"`
	Window        int    `json:"window,omitempty"`
}

// RollingPoint 是滚动窗口末端点的区间超额。
type RollingPoint struct {
	Date         time.Time `json:"date"`
	ExcessReturn float64   `json:"excess_return"`
}

// RollingExcess 是滚动超额序列。
type RollingExcess struct {
	Window int            `json:"window"`
	Series []RollingPoint `json:"series"`
}

// BenchmarkPayload 是基准对比报告体。
type BenchmarkPayload struct {
	Benchmark        BenchmarkRef  `json:"benchmark"`
	ExcessReturn     float64       `json:"excess_return"`
	TrackingError    float64       `json:"tracking_error"`
	InformationRatio float64       `json:"information_ratio"`
	Beta             float64       `json:"beta"`
	Rolling          RollingExcess `json:"rolling"`
}

// alignedObservation 是组合净值与基准值在同一天的对齐点。
type alignedObservation struct {
	date      time.Time
	portfolio float64
	benchmark float64
}

// alignSeries 按日期取交集（都按时间升序），基准值必须为正。
func alignSeries(pv []PortfolioValue, bench []BenchmarkPoint) []alignedObservation {
	byDate := make(map[time.Time]float64, len(bench))
	for _, p := range bench {
		byDate[p.Date.UTC()] = p.Value
	}
	out := make([]alignedObservation, 0, len(pv))
	for _, p := range pv {
		v, ok := byDate[p.Date.UTC()]
		if !ok || p.TotalValue <= 0 || v <= 0 {
			continue
		}
		out = append(out, alignedObservation{date: p.Date, portfolio: p.TotalValue, benchmark: v})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].date.Before(out[j].date) })
	return out
}

// buildBenchmarkPayload 计算超额 / 跟踪误差 / 信息比率 / Beta / 滚动超额。
func buildBenchmarkPayload(resp *BacktestResponse, series BenchmarkSeries, ref BenchmarkRef, window int) (BenchmarkPayload, error) {
	if series.Ref.AdjustmentBasis != "" && series.Ref.AdjustmentBasis != ref.AdjustmentBasis {
		return BenchmarkPayload{}, &BenchmarkBasisError{
			Registered: ref.AdjustmentBasis,
			Returned:   series.Ref.AdjustmentBasis,
		}
	}
	obs := alignSeries(resp.PortfolioValues, series.Points)
	if len(obs) < 2 {
		return BenchmarkPayload{}, &IncompleteError{Missing: "benchmark_series"}
	}
	if window <= 0 || window > len(obs)-1 {
		return BenchmarkPayload{}, invalidf("window must be in [1, %d]", len(obs)-1)
	}

	portfolioReturns := make([]float64, 0, len(obs)-1)
	benchmarkReturns := make([]float64, 0, len(obs)-1)
	active := make([]float64, 0, len(obs)-1)
	for i := 1; i < len(obs); i++ {
		rp := (obs[i].portfolio - obs[i-1].portfolio) / obs[i-1].portfolio
		rb := (obs[i].benchmark - obs[i-1].benchmark) / obs[i-1].benchmark
		portfolioReturns = append(portfolioReturns, rp)
		benchmarkReturns = append(benchmarkReturns, rb)
		active = append(active, rp-rb)
	}

	excess := cumulativeReturn(portfolioReturns) - cumulativeReturn(benchmarkReturns)
	activeStd := sampleStdDev(active)
	trackingError := activeStd * math.Sqrt(252)
	informationRatio := 0.0
	if activeStd != 0 {
		informationRatio = mean(active) / activeStd * math.Sqrt(252)
	}

	beta := 0.0
	if v := sampleStdDev(benchmarkReturns); v != 0 {
		beta = covariance(portfolioReturns, benchmarkReturns) / (v * v)
	}

	rolling := make([]RollingPoint, 0, len(active)-window+1)
	for i := window - 1; i < len(active); i++ {
		start := i - window + 1
		rolling = append(rolling, RollingPoint{
			Date:         obs[i+1].date,
			ExcessReturn: cumulativeReturn(portfolioReturns[start:i+1]) - cumulativeReturn(benchmarkReturns[start:i+1]),
		})
	}

	return BenchmarkPayload{
		Benchmark:        ref,
		ExcessReturn:     excess,
		TrackingError:    trackingError,
		InformationRatio: informationRatio,
		Beta:             beta,
		Rolling:          RollingExcess{Window: window, Series: rolling},
	}, nil
}

// BenchmarkBasisError 表示数据服务返回的基准口径与登记口径不一致。
type BenchmarkBasisError struct {
	Registered string
	Returned   string
}

func (e *BenchmarkBasisError) Error() string {
	return "benchmark data unavailable: adjustment_basis mismatch (registered " + e.Registered + ", got " + e.Returned + ")"
}

func (e *BenchmarkBasisError) Unwrap() error { return ErrBenchmarkDataUnavailable }

// covariance 是样本协方差（n-1）；少于 2 点为 0。
func covariance(x, y []float64) float64 {
	if len(x) != len(y) || len(x) < 2 {
		return 0
	}
	mx, my := mean(x), mean(y)
	sum := 0.0
	for i := range x {
		sum += (x[i] - mx) * (y[i] - my)
	}
	return sum / float64(len(x)-1)
}

// I-V25.P3（E-V25-2 的注册腿）：影子对照的预注册指标表。
//
// ADR-048 D3：每套指标带 `metric_caliber_id`，封存后不许事后改公式；改公式 =
// 新 caliber id + 新注册（而不是悄悄改同一个 id 的口径）。封存用指纹校验，
// 对照时必须带出注册身份与指纹，避免「跑完再挑指标」。

// 指标方向（只允许这两种，避免出现「方向不明」的第三态）。
const (
	DirectionHigherIsBetter = "higher_is_better"
	DirectionLowerIsBetter  = "lower_is_better"
)

// MetricSpec 是一条指标：名字 + 口径 id + 方向。
type MetricSpec struct {
	Name      string `json:"name"`
	CaliberID string `json:"metric_caliber_id"`
	Direction string `json:"direction"`
}

// PreRegisteredMetrics 是影子对照前封存的指标表。
type PreRegisteredMetrics struct {
	RegistrationID string       `json:"registration_id"`
	Primary        MetricSpec   `json:"primary"`
	Constraints    []MetricSpec `json:"constraints,omitempty"`
	sealed         bool
	fingerprint    string
}

// NewPreRegisteredMetrics 校验指标表（尚未封存，可继续追加约束）。
func NewPreRegisteredMetrics(registrationID string, primary MetricSpec, constraints []MetricSpec) (PreRegisteredMetrics, error) {
	registrationID = strings.TrimSpace(registrationID)
	if registrationID == "" {
		return PreRegisteredMetrics{}, invalidf("registration_id is required")
	}
	if err := validateMetricSpec(primary); err != nil {
		return PreRegisteredMetrics{}, err
	}
	seen := map[string]bool{primary.Name: true, primary.CaliberID: true}
	out := PreRegisteredMetrics{RegistrationID: registrationID, Primary: primary}
	for _, spec := range constraints {
		if err := validateMetricSpec(spec); err != nil {
			return PreRegisteredMetrics{}, err
		}
		if seen[spec.Name] || seen[spec.CaliberID] {
			return PreRegisteredMetrics{}, invalidf("duplicate metric %q in registration %q", spec.Name, registrationID)
		}
		seen[spec.Name] = true
		seen[spec.CaliberID] = true
		out.Constraints = append(out.Constraints, spec)
	}
	return out, nil
}

// Seal 封存指标表并返回指纹（重复封存拒绝）。
func (p *PreRegisteredMetrics) Seal() (string, error) {
	if p.sealed {
		return "", invalidf("registration %q is already sealed", p.RegistrationID)
	}
	p.sealed = true
	p.fingerprint = p.canonicalFingerprint()
	return p.fingerprint, nil
}

// Fingerprint 返回封存指纹（未封存为空）。
func (p PreRegisteredMetrics) Fingerprint() string { return p.fingerprint }

// Verify 校验对照时带出的指纹与注册一致（未封存视为契约违约）。
func (p PreRegisteredMetrics) Verify(fingerprint string) error {
	if !p.sealed {
		return invalidf("registration %q is not sealed", p.RegistrationID)
	}
	if fingerprint != p.fingerprint {
		return invalidf("metric registration fingerprint mismatch: registered %s, got %s", p.fingerprint, fingerprint)
	}
	return nil
}

// Amend 在封存后拒绝改指标；改公式只能新开注册（ADR-048 D3）。
func (p *PreRegisteredMetrics) Amend(primary MetricSpec) error {
	if p.sealed {
		return invalidf("registration %q is sealed: 改公式必须新开 metric_caliber_id 与新注册（ADR-048 D3）", p.RegistrationID)
	}
	if err := validateMetricSpec(primary); err != nil {
		return err
	}
	p.Primary = primary
	return nil
}

// Specs 返回主指标与约束指标的合并视图（顺序：主指标在前，约束按注册序）。
func (p PreRegisteredMetrics) Specs() []MetricSpec {
	out := make([]MetricSpec, 0, len(p.Constraints)+1)
	out = append(out, p.Primary)
	return append(out, p.Constraints...)
}

func (p PreRegisteredMetrics) canonicalFingerprint() string {
	parts := []string{p.RegistrationID, p.Primary.Name, p.Primary.CaliberID, p.Primary.Direction}
	constraints := make([]string, 0, len(p.Constraints))
	for _, spec := range p.Constraints {
		constraints = append(constraints, spec.Name+"|"+spec.CaliberID+"|"+spec.Direction)
	}
	sort.Strings(constraints)
	parts = append(parts, constraints...)
	sum := sha256.Sum256([]byte(strings.Join(parts, "\n")))
	return hex.EncodeToString(sum[:])
}

func validateMetricSpec(spec MetricSpec) error {
	if strings.TrimSpace(spec.Name) == "" {
		return invalidf("metric name is required")
	}
	if strings.TrimSpace(spec.CaliberID) == "" {
		return invalidf("metric %q requires metric_caliber_id", spec.Name)
	}
	if spec.Direction != DirectionHigherIsBetter && spec.Direction != DirectionLowerIsBetter {
		return invalidf("metric %q direction must be %q or %q", spec.Name, DirectionHigherIsBetter, DirectionLowerIsBetter)
	}
	return nil
}
