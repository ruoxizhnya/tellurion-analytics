package stress

// I-V14.P1（E-V14-1 / E-V14-2）：Block Bootstrap。
//
// 两种块方法：
//   - moving_block：定长块，起点均匀；块不跨边界；
//   - stationary：Politis-Romano 平稳 bootstrap，块长服从几何分布（均值为 BlockLength），
//     起点均匀且按环回取样，否则重抽样序列非平稳。
//
// 失败语义（设计 §1 V-14「块长无效拒绝」）：块长 ≤0 或 > 样本长度、路径数越界、
// 未知方法一律 400，不给「默认块长」蒙混。同一 (source, spec) 逐位可复现（固定 seed）。

import (
	"sort"
)

const (
	// MethodMovingBlock 是定长移动块。
	MethodMovingBlock = "moving_block"
	// MethodStationary 是平稳 bootstrap（几何块长）。
	MethodStationary = "stationary"
	// BootstrapCaliberID 是 bootstrap 生成的口径标识。
	BootstrapCaliberID = "stress.bootstrap.v1"
	// SurvivalCaliberID 是生存率评估的口径标识。
	SurvivalCaliberID = "stress.survival.v1"
	// MaxStressPaths 是单次生成的路径上限（防一次算爆内存：20000 × 500 期 ≈ 80MB）。
	MaxStressPaths = 20000
	// MinBootstrapSamples 是可做块重抽样的最小样本期数。
	MinBootstrapSamples = 2
	// DefaultSurvivalMaxDrawdown 是「生存」允许的最大回撤上限缺省值。
	DefaultSurvivalMaxDrawdown = 0.20
	// DefaultSurvivalRuinReturn 是「生存」要求的期末收益下限缺省值（跌破即视为毁灭路径）。
	DefaultSurvivalRuinReturn = -0.30
)

// BootstrapSpec 是一次块重抽样的规格。
type BootstrapSpec struct {
	Method      string
	BlockLength int
	Paths       int
	Horizon     int
	Seed        uint64
}

// TerminalStats 是各路径期末累计收益的分布摘要。
type TerminalStats struct {
	Mean   float64 `json:"mean"`
	StdDev float64 `json:"std_dev"`
	P05    float64 `json:"p05"`
	P50    float64 `json:"p50"`
	P95    float64 `json:"p95"`
}

// BootstrapResult 是一次块重抽样的结果（Samples 逐条可复现）。
type BootstrapResult struct {
	Caliber       string        `json:"caliber"`
	Method        string        `json:"method"`
	BlockLength   int           `json:"block_length"`
	Paths         int           `json:"paths"`
	Horizon       int           `json:"horizon"`
	Seed          uint64        `json:"seed"`
	SourceSamples int           `json:"source_samples"`
	Samples       [][]float64   `json:"-"`
	Terminal      TerminalStats `json:"terminal"`
}

// Bootstrap 生成 Paths 条重抽样路径；Horizon 缺省（0）时取源序列长度。
func Bootstrap(source []float64, spec BootstrapSpec) (BootstrapResult, error) {
	horizon, err := validateBootstrapSpec(source, spec)
	if err != nil {
		return BootstrapResult{}, err
	}

	r := newRNG(spec.Seed)
	samples := make([][]float64, 0, spec.Paths)
	terminals := make([]float64, 0, spec.Paths)
	for i := 0; i < spec.Paths; i++ {
		var path []float64
		if spec.Method == MethodMovingBlock {
			path = movingBlockPath(source, spec.BlockLength, horizon, r)
		} else {
			path = stationaryPath(source, spec.BlockLength, horizon, r)
		}
		samples = append(samples, path)
		terminals = append(terminals, cumulativeReturn(path))
	}

	sorted := append([]float64(nil), terminals...)
	sort.Float64s(sorted)
	return BootstrapResult{
		Caliber:       BootstrapCaliberID,
		Method:        spec.Method,
		BlockLength:   spec.BlockLength,
		Paths:         spec.Paths,
		Horizon:       horizon,
		Seed:          spec.Seed,
		SourceSamples: len(source),
		Samples:       samples,
		Terminal: TerminalStats{
			Mean:   mean(terminals),
			StdDev: sampleStdDev(terminals),
			P05:    percentile(sorted, 0.05),
			P50:    percentile(sorted, 0.50),
			P95:    percentile(sorted, 0.95),
		},
	}, nil
}

// validateBootstrapSpec 校验规格并给出有效 horizon（缺省取源长度）。
func validateBootstrapSpec(source []float64, spec BootstrapSpec) (int, error) {
	if len(source) < MinBootstrapSamples {
		return 0, incomplete("stress_source_returns", "块重抽样至少需要 2 期")
	}
	if spec.Method != MethodMovingBlock && spec.Method != MethodStationary {
		return 0, invalidf("unsupported bootstrap method %q", spec.Method)
	}
	if spec.BlockLength <= 0 || spec.BlockLength > len(source) {
		return 0, invalidf("block length %d must be in [1, %d]", spec.BlockLength, len(source))
	}
	if spec.Paths <= 0 || spec.Paths > MaxStressPaths {
		return 0, invalidf("paths must be in [1, %d]", MaxStressPaths)
	}
	if spec.Horizon < 0 {
		return 0, invalidf("horizon %d must not be negative", spec.Horizon)
	}
	if spec.Horizon == 0 {
		return len(source), nil
	}
	return spec.Horizon, nil
}

// movingBlockPath 用定长块拼接一条路径：起点均匀落在 [0, n-blockLen]，块不跨边界。
func movingBlockPath(source []float64, blockLen, horizon int, r *rng) []float64 {
	out := make([]float64, 0, horizon)
	starts := len(source) - blockLen + 1
	for len(out) < horizon {
		start := r.intn(starts)
		for i := 0; i < blockLen && len(out) < horizon; i++ {
			out = append(out, source[start+i])
		}
	}
	return out
}

// stationaryPath 用 Politis-Romano 平稳 bootstrap 拼接一条路径：
// 起点均匀，块长服从 P(L=k) = p(1-p)^(k-1)（p = 1/blockLen），按环回推进。
func stationaryPath(source []float64, blockLen, horizon int, r *rng) []float64 {
	p := 1 / float64(blockLen)
	n := len(source)
	out := make([]float64, 0, horizon)
	for len(out) < horizon {
		start := r.intn(n)
		for i := 0; ; i++ {
			out = append(out, source[(start+i)%n])
			if len(out) >= horizon {
				break
			}
			if r.float() < p {
				break
			}
		}
	}
	return out
}

// SurvivalSpec 是生存判定阈值；零值取缺省（20% 回撤 / -30% 期末收益）。
type SurvivalSpec struct {
	MaxDrawdown float64
	RuinReturn  float64
}

// SurvivalResult 是数千路径的生存率。
type SurvivalResult struct {
	Caliber          string  `json:"caliber"`
	Paths            int     `json:"paths"`
	Survived         int     `json:"survived"`
	Rate             float64 `json:"rate"`
	MaxDrawdownLimit float64 `json:"max_drawdown_limit"`
	RuinReturn       float64 `json:"ruin_return"`
	MedianDrawdown   float64 `json:"median_drawdown"`
	P95Drawdown      float64 `json:"p95_drawdown"`
	MedianTerminal   float64 `json:"median_terminal"`
	UnavailablePaths int     `json:"unavailable_paths"`
}

// EvaluateSurvival 统计「最大回撤不越界且期末收益不跌破」的路径占比。
//
// 判定式固定（改口径 = 新 caliber）：生存 ⇔ 路径最大回撤 ≤ MaxDrawdown 且期末累计收益 ≥ RuinReturn。
func EvaluateSurvival(res BootstrapResult, spec SurvivalSpec) (SurvivalResult, error) {
	if len(res.Samples) == 0 {
		return SurvivalResult{}, incomplete("stress_paths", "没有可评估的路径")
	}
	if spec.MaxDrawdown == 0 {
		spec.MaxDrawdown = DefaultSurvivalMaxDrawdown
	}
	if spec.RuinReturn == 0 {
		spec.RuinReturn = DefaultSurvivalRuinReturn
	}
	if spec.MaxDrawdown < 0 || spec.MaxDrawdown > 1 {
		return SurvivalResult{}, invalidf("max drawdown limit %v must be in [0, 1]", spec.MaxDrawdown)
	}
	if spec.RuinReturn > 0 {
		return SurvivalResult{}, invalidf("ruin return %v must not be positive", spec.RuinReturn)
	}

	drawdowns := make([]float64, 0, len(res.Samples))
	terminals := make([]float64, 0, len(res.Samples))
	survived := 0
	unavailable := 0
	for _, path := range res.Samples {
		if len(path) == 0 {
			unavailable++
			continue
		}
		drawdown := maxDrawdownOf(path)
		terminal := cumulativeReturn(path)
		drawdowns = append(drawdowns, drawdown)
		terminals = append(terminals, terminal)
		if drawdown <= spec.MaxDrawdown && terminal >= spec.RuinReturn {
			survived++
		}
	}
	if len(drawdowns) == 0 {
		return SurvivalResult{}, incomplete("stress_paths", "全部路径为空")
	}
	sortedDD := append([]float64(nil), drawdowns...)
	sort.Float64s(sortedDD)
	sortedTerminal := append([]float64(nil), terminals...)
	sort.Float64s(sortedTerminal)
	return SurvivalResult{
		Caliber:          SurvivalCaliberID,
		Paths:            len(drawdowns),
		Survived:         survived,
		Rate:             float64(survived) / float64(len(drawdowns)),
		MaxDrawdownLimit: spec.MaxDrawdown,
		RuinReturn:       spec.RuinReturn,
		MedianDrawdown:   percentile(sortedDD, 0.50),
		P95Drawdown:      percentile(sortedDD, 0.95),
		MedianTerminal:   percentile(sortedTerminal, 0.50),
		UnavailablePaths: unavailable,
	}, nil
}

// maxDrawdownOf 返回路径最大回撤（正数，按净值峰谷）。
func maxDrawdownOf(returns []float64) float64 {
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
