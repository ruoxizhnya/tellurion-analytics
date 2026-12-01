package stress

// I-V14.P2（E-V14-1）：GARCH(1,1) / GJR-GARCH 条件波动生成。
//
// 模型（ε 为去均值后的收益，σ² 为条件方差）：
//
//	GARCH(1,1): σ²_t = ω + α·ε²_{t-1} + β·σ²_{t-1}
//	GJR-GARCH : σ²_t = ω + α·ε²_{t-1} + γ·ε²_{t-1}·1[ε_{t-1}<0] + β·σ²_{t-1}
//	r_t = μ + ε_t,  ε_t = σ_t·z_t,  z_t ~ N(0,1)
//
// 边界（AGENTS.md §3 + 设计 §V-06 / §V-14）：
//   - **不写第二份 GBM/OU 估计器**：收益构造用 kit `statistics.LogReturns`，均值项用
//     kit `statistics.Mean`，无条件漂移/波动基线直接取 kit `process.FitGBM` 的估计与
//     诊断（`Fit.Baseline`）——两个仓各留一套 GBM 口径必然分叉。
//   - kit 不含通用迭代优化器，GARCH/GJR 的高斯 MLE 是本仓落点（设计 §V-14）；
//     优化器只服务这一个似然，收敛判据与失败语义写死在本文件。
//
// 收敛判据（`GARCHSpec` 可覆盖，零值取缺省）：
//   - 单纯形在**变换空间**的直径 ≤ ToleranceX（缺省 1e-6），且
//   - 最优与最差顶点的目标值之差 ≤ ToleranceF·(1+|f_best|)（缺省 1e-9），
//   - 迭代上限 MaxIterations（缺省 400；跑满即视为不收敛）。
//
// 失败语义（设计 §V-14「不收敛返回错误」）：**不返回参数**。不收敛、落到无效域、
// 持续性越过平稳性闸门（α+γ/2+β ≥ MaxPersistence）或推不出有限无条件方差时，
// 一律返回 `*analysis.IncompleteError`（不可评估）并在 Detail 里点名数字——
// 不给一组「看着合理」的 ω/α/β 蒙混。
//
// 生成只服务压力与风险边界（I-V14.P6）：不进参数选择、调优或晋级。

import (
	"errors"
	"math"
	"sort"
	"strconv"

	"github.com/ruoxizhnya/tellurion-kit/statistics"
	"github.com/ruoxizhnya/tellurion-kit/statistics/process"
)

const (
	// ModelGARCH11 是对称 GARCH(1,1)。
	ModelGARCH11 = "garch11"
	// ModelGJR 是带负冲击杠杆项的 GJR-GARCH。
	ModelGJR = "gjr"
	// GARCHCaliberID 是条件波动生成的口径标识。
	GARCHCaliberID = "stress.garch.v1"
	// MinGARCHSamples 是拟合所需的最小收益期数：再短则 ω/α/β 与持续性
	// 在数值上分不开（GARCH 比 GBM 需要更长的样本才能定住二阶矩）。
	MinGARCHSamples = 100
	// defaultGARCHIterations 是单纯形迭代上限缺省值。
	defaultGARCHIterations = 400
	// defaultGARCHToleranceX 是变换空间单纯形直径的收敛阈值缺省值。
	defaultGARCHToleranceX = 1e-6
	// defaultGARCHToleranceF 是目标值收敛阈值缺省值（相对量）。
	defaultGARCHToleranceF = 1e-9
	// defaultGARCHMaxPersistence 是持续性闸门缺省值：α+γ/2+β 在数值上等于 1
	// 即 IGARCH 型，无条件方差发散、路径无界，估计不足以支撑路径生成。
	// 贴近 1 但有限的估计（真实波动的常态）不做拦截，由 `Persistence` /
	// `UnconditionalVol` 如实出现在报告里，读者自己判。
	defaultGARCHMaxPersistence = 0.9999
	// garchBaselineSource 是基线估计的来源标注（报告原样转述，便于追口径）。
	garchBaselineSource = "tellurion-kit:statistics/process.FitGBM"
	// nmInvalid 是目标函数在无效参数域的返回值（保持有限，避免单纯形算术出现 NaN）。
	nmInvalid = 1e300
)

// GARCHSpec 是拟合与生成规格；零值字段取缺省。
type GARCHSpec struct {
	// Model 取 ModelGARCH11 或 ModelGJR。
	Model string
	// Paths 是生成路径数；FitGARCH 忽略。
	Paths int
	// Horizon 是每期路径长度；0 取源收益期数（len(prices)-1）。FitGARCH 忽略。
	Horizon int
	// Seed 是生成种子；同一 seed 同一路径。FitGARCH 忽略。
	Seed uint64
	// MaxIterations 是单纯形迭代上限，0 取 400。
	MaxIterations int
	// ToleranceX 是变换空间单纯形直径阈值，0 取 1e-6。
	ToleranceX float64
	// ToleranceF 是目标值相对收敛阈值，0 取 1e-9。
	ToleranceF float64
	// MaxPersistence 是持续性闸门，0 取 0.999。
	MaxPersistence float64
}

func (s GARCHSpec) withDefaults() GARCHSpec {
	if s.MaxIterations == 0 {
		s.MaxIterations = defaultGARCHIterations
	}
	if s.ToleranceX == 0 {
		s.ToleranceX = defaultGARCHToleranceX
	}
	if s.ToleranceF == 0 {
		s.ToleranceF = defaultGARCHToleranceF
	}
	if s.MaxPersistence == 0 {
		s.MaxPersistence = defaultGARCHMaxPersistence
	}
	return s
}

// GARCHBaseline 是 kit GBM 给出的无条件基线（本仓不重算，只转述）。
type GARCHBaseline struct {
	Source     string   `json:"source"`
	Drift      float64  `json:"drift"`
	Volatility float64  `json:"volatility"`
	Usable     bool     `json:"usable"`
	Reasons    []string `json:"reasons,omitempty"`
}

// GARCHFit 是一次 GARCH/GJR 极大似然拟合的结果。
type GARCHFit struct {
	Caliber          string        `json:"caliber"`
	Model            string        `json:"model"`
	Mu               float64       `json:"mu"`
	Omega            float64       `json:"omega"`
	Alpha            float64       `json:"alpha"`
	Gamma            float64       `json:"gamma"`
	Beta             float64       `json:"beta"`
	Persistence      float64       `json:"persistence"`
	UnconditionalVol float64       `json:"unconditional_volatility"`
	Stationary       bool          `json:"stationary"`
	LogLikelihood    float64       `json:"log_likelihood"`
	Iterations       int           `json:"iterations"`
	SampleSize       int           `json:"sample_size"`
	Dt               float64       `json:"dt"`
	Baseline         GARCHBaseline `json:"baseline"`
}

// GARCHResult 是一次条件波动路径生成的结果（Samples 逐条可复现）。
type GARCHResult struct {
	Fit      GARCHFit      `json:"fit"`
	Paths    int           `json:"paths"`
	Horizon  int           `json:"horizon"`
	Seed     uint64        `json:"seed"`
	Samples  [][]float64   `json:"-"`
	Terminal TerminalStats `json:"terminal"`
}

// GARCHFactsReport 是「GARCH/GJR 路径 → 风格化事实检验」的接线结果（I-V14.P2 → P5）。
type GARCHFactsReport struct {
	Fit     GARCHFit    `json:"fit"`
	Paths   int         `json:"paths"`
	Horizon int         `json:"horizon"`
	Seed    uint64      `json:"seed"`
	Facts   FactsReport `json:"facts"`
}

// garchParams 是曲线上的参数组（编码前）。
type garchParams struct {
	omega float64
	alpha float64
	gamma float64
	beta  float64
}

// persistence 返回二阶矩持续性：GARCH(1,1) 为 α+β，GJR 为 α+γ/2+β。
func (p garchParams) persistence() float64 { return p.alpha + p.gamma/2 + p.beta }

// FitGARCH 用高斯极大似然拟合 GARCH(1,1) 或 GJR-GARCH。
//
// prices 是严格正的采样价格序列，dt 是采样步长（口径与 kit `process.FitGBM` 一致，
// 由调用方显式给出）。收益为对数收益，均值项 μ 取 kit `statistics.Mean`。
//
// 失败语义见文件头：不收敛 / 无效域 / 非平稳 / 样本不足都返回错误，不返回参数。
func FitGARCH(prices []float64, dt float64, spec GARCHSpec) (GARCHFit, error) {
	model, err := normalizeGARCHModel(spec.Model)
	if err != nil {
		return GARCHFit{}, err
	}
	returns, baseline, err := garchReturns(prices, dt)
	if err != nil {
		return GARCHFit{}, err
	}
	if len(returns) < MinGARCHSamples {
		return GARCHFit{}, incomplete("garch_source_returns",
			"GARCH 拟合至少需要 "+strconv.Itoa(MinGARCHSamples)+" 期收益，实际 "+strconv.Itoa(len(returns)))
	}

	cfg := spec.withDefaults()
	mu := statistics.Mean(returns)
	eps := make([]float64, len(returns))
	for i, v := range returns {
		eps[i] = v - mu
	}

	objective := func(x []float64) float64 {
		return garchNegLogLikelihood(decodeGARCH(model, x), eps)
	}
	best, bestF, iterations, converged := nelderMead(objective, garchStart(model, eps),
		0.5, cfg.MaxIterations, cfg.ToleranceX, cfg.ToleranceF)
	if !converged {
		return GARCHFit{}, incomplete("garch_convergence",
			"迭代 "+strconv.Itoa(iterations)+" 次仍未收敛（阈值 |Δx|≤"+
				formatFloat(cfg.ToleranceX)+"、|Δf|≤"+formatFloat(cfg.ToleranceF)+"）")
	}
	if !finite(bestF) || bestF >= nmInvalid/10 {
		return GARCHFit{}, incomplete("garch_convergence", "单纯形收敛到无效参数域（目标值 "+formatFloat(bestF)+"）")
	}

	params := decodeGARCH(model, best)
	if !(params.omega > 0) || !finite(params.omega) {
		return GARCHFit{}, incomplete("garch_convergence", "ω 未落到 (0,+∞) 内："+formatFloat(params.omega))
	}
	persistence := params.persistence()
	if persistence >= cfg.MaxPersistence {
		return GARCHFit{}, incomplete("garch_stationarity",
			"持续性 α+γ/2+β = "+formatFloat(persistence)+" ≥ 闸门 "+formatFloat(cfg.MaxPersistence)+
				"：无条件方差发散，条件波动路径不可评估")
	}
	unconditional := params.omega / (1 - persistence)
	if !(unconditional > 0) || !finite(unconditional) {
		return GARCHFit{}, incomplete("garch_stationarity",
			"无条件方差 ω/(1-持续性) = "+formatFloat(unconditional)+" 非正或非有限")
	}

	diagnostics := baseline
	return GARCHFit{
		Caliber:          GARCHCaliberID,
		Model:            model,
		Mu:               mu,
		Omega:            params.omega,
		Alpha:            params.alpha,
		Gamma:            params.gamma,
		Beta:             params.beta,
		Persistence:      persistence,
		UnconditionalVol: math.Sqrt(unconditional),
		Stationary:       true,
		LogLikelihood:    -bestF,
		Iterations:       iterations,
		SampleSize:       len(returns),
		Dt:               dt,
		Baseline:         diagnostics,
	}, nil
}

// GenerateGARCH 拟合条件波动模型并生成 Paths 条路径（同一 seed 逐位可复现）。
//
// Horizon 缺省取源收益期数，与 `EvaluateFacts` 的要求（合成路径期数 = 源期数）一致。
func GenerateGARCH(prices []float64, dt float64, spec GARCHSpec) (GARCHResult, error) {
	if _, err := normalizeGARCHModel(spec.Model); err != nil {
		return GARCHResult{}, err
	}
	if spec.Paths <= 0 || spec.Paths > MaxStressPaths {
		return GARCHResult{}, invalidf("paths must be in [1, %d]", MaxStressPaths)
	}
	if spec.Horizon < 0 {
		return GARCHResult{}, invalidf("horizon %d must not be negative", spec.Horizon)
	}

	fit, err := FitGARCH(prices, dt, spec)
	if err != nil {
		return GARCHResult{}, err
	}
	horizon := spec.Horizon
	if horizon == 0 {
		horizon = fit.SampleSize
	}

	params := garchParams{omega: fit.Omega, alpha: fit.Alpha, gamma: fit.Gamma, beta: fit.Beta}
	samples := simulateGARCH(params, fit.Mu, horizon, spec.Paths, spec.Seed)
	terminals := make([]float64, 0, len(samples))
	for _, path := range samples {
		terminals = append(terminals, cumulativeReturn(path))
	}
	sorted := append([]float64(nil), terminals...)
	sort.Float64s(sorted)

	return GARCHResult{
		Fit:     fit,
		Paths:   spec.Paths,
		Horizon: horizon,
		Seed:    spec.Seed,
		Samples: samples,
		Terminal: TerminalStats{
			Mean:   mean(terminals),
			StdDev: sampleStdDev(terminals),
			P05:    percentile(sorted, 0.05),
			P50:    percentile(sorted, 0.50),
			P95:    percentile(sorted, 0.95),
		},
	}, nil
}

// EvaluateGARCHFacts 生成 GARCH/GJR 路径并交给 `EvaluateFacts` 逐条判事实。
//
// 这是 I-V14.P2 与 I-V14.P5 的接线点：源序列与合成路径的期数在这里对齐，
// 调用方不需要各自去凑，也就不会因为期数错位而拿到一份假的比较。
func EvaluateGARCHFacts(prices []float64, dt float64, spec GARCHSpec, factSpec FactSpec) (GARCHFactsReport, error) {
	result, err := GenerateGARCH(prices, dt, spec)
	if err != nil {
		return GARCHFactsReport{}, err
	}
	source := statistics.LogReturns(prices)
	facts, err := EvaluateFacts(source, result.Samples, factSpec)
	if err != nil {
		return GARCHFactsReport{}, err
	}
	return GARCHFactsReport{
		Fit:     result.Fit,
		Paths:   result.Paths,
		Horizon: result.Horizon,
		Seed:    result.Seed,
		Facts:   facts,
	}, nil
}

// normalizeGARCHModel 校验模型名（闭集，未知即 400）。
func normalizeGARCHModel(model string) (string, error) {
	switch model {
	case ModelGARCH11, ModelGJR:
		return model, nil
	default:
		return "", invalidf("unsupported garch model %q (want %q or %q)", model, ModelGARCH11, ModelGJR)
	}
}

// garchReturns 用 kit 构造收益与基线：GBM 估计与诊断全部取自 kit，本仓不重算。
func garchReturns(prices []float64, dt float64) ([]float64, GARCHBaseline, error) {
	fit, err := process.FitGBM(prices, dt)
	if err != nil {
		switch {
		case errors.Is(err, process.ErrInvalidInput):
			return nil, GARCHBaseline{}, invalidf("garch input: %v", err)
		default:
			return nil, GARCHBaseline{}, incomplete("garch_source_returns", err.Error())
		}
	}
	diagnostics := fit.Diagnose()
	return statistics.LogReturns(prices), GARCHBaseline{
		Source:     garchBaselineSource,
		Drift:      fit.Drift,
		Volatility: fit.Volatility,
		Usable:     diagnostics.Usable,
		Reasons:    diagnostics.Reasons,
	}, nil
}

// simulateGARCH 按 σ²_t 递推生成条件波动路径；预样本取无条件方差。
func simulateGARCH(params garchParams, mu float64, horizon, paths int, seed uint64) [][]float64 {
	r := newRNG(seed)
	unconditional := params.omega / (1 - params.persistence())
	samples := make([][]float64, 0, paths)
	for p := 0; p < paths; p++ {
		path := make([]float64, 0, horizon)
		variance := unconditional
		previous := 0.0
		for t := 0; t < horizon; t++ {
			squared := previous * previous
			variance = params.omega + params.alpha*squared + params.beta*variance
			if previous < 0 {
				variance += params.gamma * squared
			}
			previous = math.Sqrt(variance) * r.normal()
			path = append(path, mu+previous)
		}
		samples = append(samples, path)
	}
	return samples
}

// garchNegLogLikelihood 返回高斯负对数似然（常数项保留，同一样本上可跨模型比较）。
func garchNegLogLikelihood(params garchParams, eps []float64) float64 {
	variance := populationVariance(eps)
	if !(variance > 0) || !finite(variance) {
		return nmInvalid
	}
	var total float64
	for _, e := range eps {
		if !(variance > 0) || !finite(variance) {
			return nmInvalid
		}
		total += math.Log(variance) + e*e/variance
		squared := e * e
		next := params.omega + params.alpha*squared + params.beta*variance
		if e < 0 {
			next += params.gamma * squared
		}
		variance = next
	}
	if !finite(total) {
		return nmInvalid
	}
	return 0.5 * (total + float64(len(eps))*math.Log(2*math.Pi))
}

// decodeGARCH 把无约束向量映射到参数组：ω=exp(w) 恒正；持续性 p=logistic(z)∈(0,1)，
// 再按份额切给 (α,γ/2,β)，因此 α,γ,β ≥ 0 且 α+γ/2+β<1 恒成立。
func decodeGARCH(model string, x []float64) garchParams {
	omega := math.Exp(x[0])
	persistence := logistic(x[1])
	if model == ModelGJR {
		negative := math.Exp(x[2])
		leverage := math.Exp(x[3])
		share := 1 + negative + leverage
		return garchParams{
			omega: omega,
			alpha: persistence * negative / share,
			gamma: 2 * persistence * leverage / share,
			beta:  persistence / share,
		}
	}
	alphaShare := logistic(x[2])
	return garchParams{
		omega: omega,
		alpha: persistence * alphaShare,
		beta:  persistence * (1 - alphaShare),
	}
}

// garchStart 返回单纯形起点：经验上的「高持续性 + 小冲击项」，ω 由无条件方差的差额给。
func garchStart(model string, eps []float64) []float64 {
	variance := populationVariance(eps)
	if model == ModelGJR {
		persistence := 0.92
		alpha, gamma := 0.05, 0.04
		beta := persistence - alpha - gamma/2
		return []float64{
			math.Log(variance * (1 - persistence)),
			logit(persistence),
			math.Log(alpha / beta),
			math.Log((gamma / 2) / beta),
		}
	}
	persistence := 0.9
	return []float64{
		math.Log(variance * (1 - persistence)),
		logit(persistence),
		logit(0.1),
	}
}

// simplexPoint 是单纯形的一个顶点。
type simplexPoint struct {
	x []float64
	f float64
}

// nelderMead 在无约束空间最小化 objective，返回最优点、目标值、迭代次数与是否收敛。
func nelderMead(objective func([]float64) float64, start []float64, step float64,
	maxIterations int, toleranceX, toleranceF float64) ([]float64, float64, int, bool) {
	dimension := len(start)
	points := make([]simplexPoint, 0, dimension+1)
	points = append(points, simplexPoint{x: append([]float64(nil), start...), f: objective(start)})
	for i := 0; i < dimension; i++ {
		vertex := append([]float64(nil), start...)
		vertex[i] += step
		points = append(points, simplexPoint{x: vertex, f: objective(vertex)})
	}

	for iteration := 1; iteration <= maxIterations; iteration++ {
		sort.SliceStable(points, func(i, j int) bool { return points[i].f < points[j].f })
		if simplexConverged(points, toleranceX, toleranceF) {
			return points[0].x, points[0].f, iteration - 1, true
		}

		centroid := centroidOf(points[:dimension])
		worst := points[dimension]
		reflected := blend(centroid, worst.x, -1)
		reflectedF := objective(reflected)
		switch {
		case reflectedF < points[0].f:
			expanded := blend(centroid, worst.x, -2)
			if expandedF := objective(expanded); expandedF < reflectedF {
				points[dimension] = simplexPoint{x: expanded, f: expandedF}
			} else {
				points[dimension] = simplexPoint{x: reflected, f: reflectedF}
			}
		case reflectedF < points[dimension-1].f:
			points[dimension] = simplexPoint{x: reflected, f: reflectedF}
		default:
			contracted := blend(centroid, worst.x, 0.5)
			contractedF := objective(contracted)
			if contractedF < worst.f {
				points[dimension] = simplexPoint{x: contracted, f: contractedF}
				break
			}
			best := points[0]
			for i := 1; i <= dimension; i++ {
				shrunk := blend(best.x, points[i].x, 0.5)
				points[i] = simplexPoint{x: shrunk, f: objective(shrunk)}
			}
		}
	}

	sort.SliceStable(points, func(i, j int) bool { return points[i].f < points[j].f })
	return points[0].x, points[0].f, maxIterations, false
}

// simplexConverged 判定单纯形是否已收缩到位（直径与目标值差同时满足）。
func simplexConverged(points []simplexPoint, toleranceX, toleranceF float64) bool {
	best := points[0]
	spread := 0.0
	for _, point := range points[1:] {
		for k := range best.x {
			if gap := math.Abs(point.x[k] - best.x[k]); gap > spread {
				spread = gap
			}
		}
	}
	if spread > toleranceX {
		return false
	}
	return math.Abs(points[len(points)-1].f-best.f) <= toleranceF*(1+math.Abs(best.f))
}

// centroidOf 返回去掉最差顶点后的质心。
func centroidOf(points []simplexPoint) []float64 {
	out := make([]float64, len(points[0].x))
	for _, point := range points {
		for k, v := range point.x {
			out[k] += v
		}
	}
	for k := range out {
		out[k] /= float64(len(points))
	}
	return out
}

// blend 返回 from + t·(to−from)：t=−1 是反射、−2 是扩张、0.5 是收缩。
func blend(from, to []float64, t float64) []float64 {
	out := make([]float64, len(from))
	for k := range from {
		out[k] = from[k] + t*(to[k]-from[k])
	}
	return out
}

// logistic 返回 1/(1+e^{-x})；极值两侧分别饱和到 0 / 1。
func logistic(x float64) float64 { return 1 / (1 + math.Exp(-x)) }

// logit 返回 logistic 的反函数（仅用于构造起点，入参在 (0,1) 内）。
func logit(p float64) float64 { return math.Log(p / (1 - p)) }

// populationVariance 返回总体方差（除 n），与似然的 σ² 口径一致。
func populationVariance(values []float64) float64 {
	m := mean(values)
	var sum float64
	for _, v := range values {
		d := v - m
		sum += d * d
	}
	return sum / float64(len(values))
}

// finite 判定既非 NaN 也非无穷。
func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
