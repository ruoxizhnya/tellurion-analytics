package stress

// I-V14.P3（E-V14-1）：regime 条件生成。
//
// 语义：给定「源收益 + 逐期 regime 标签」，每条合成路径按**源序列的 regime 时间轴**
// 推进——第 t 期从「标签为 labels[t] 的源收益」里按移动块抽取，块内同 regime。
// 这样既保 regime 切换节奏，又保留块内局部结构。
//
// 失败语义（设计 §1 V-14「regime 缺失回退全样本并标记」）：标签缺失（无 version、
// 与收益不等长、出现空标签）时**不猜**，整样本 bootstrap 且在结果里 `Fallback=true`
// + Note 点名，报告必须原样转述这个标记，不得当成「已条件化」。
//
// 外仓腿：真实 regime 标签由 core `pkg/risk/regime_filter.go`（I-V08.P3）产出，该文件
// 尚未交付 ⇒ 本包只实现消费侧；没有标签时走上面的回退分支（本波次的真实状态）。

import (
	"sort"
	"strconv"
	"strings"
)

// RegimeCaliberID 是 regime 条件生成的口径标识。
const RegimeCaliberID = "stress.regime.v1"

// RegimeSeries 是逐期 regime 标签（长度必须与收益序列一致）。
type RegimeSeries struct {
	DefinitionID string   `json:"definition_id"`
	Version      string   `json:"version"`
	Labels       []string `json:"labels"`
}

// RegimeConditionalSpec 是条件生成规格。
type RegimeConditionalSpec struct {
	Bootstrap BootstrapSpec
	Regimes   RegimeSeries
}

// RegimeConditionalResult 是条件生成结果（Fallback 时是整样本重抽样的结果）。
type RegimeConditionalResult struct {
	Caliber      string         `json:"caliber"`
	DefinitionID string         `json:"definition_id,omitempty"`
	Version      string         `json:"version,omitempty"`
	Fallback     bool           `json:"fallback"`
	Note         string         `json:"note,omitempty"`
	Counts       map[string]int `json:"counts,omitempty"`
	Samples      [][]float64    `json:"-"`
	Terminal     TerminalStats  `json:"terminal"`
}

// GenerateRegimeConditional 生成 regime 条件路径；标签不可用时整样本回退并标记。
func GenerateRegimeConditional(source []float64, spec RegimeConditionalSpec) (RegimeConditionalResult, error) {
	labels, usable, why := usableRegimeLabels(source, spec.Regimes)
	if !usable {
		fallback, err := Bootstrap(source, spec.Bootstrap)
		if err != nil {
			return RegimeConditionalResult{}, err
		}
		return RegimeConditionalResult{
			Caliber:  RegimeCaliberID,
			Fallback: true,
			Note:     "regime 标签不可用（" + why + "）：回退全样本重抽样并标记",
			Samples:  fallback.Samples,
			Terminal: fallback.Terminal,
		}, nil
	}
	if spec.Bootstrap.Horizon != 0 && spec.Bootstrap.Horizon != len(source) {
		return RegimeConditionalResult{}, invalidf(
			"regime conditional horizon %d must equal source length %d to keep the regime timeline",
			spec.Bootstrap.Horizon, len(source))
	}
	if _, err := validateBootstrapSpec(source, spec.Bootstrap); err != nil {
		return RegimeConditionalResult{}, err
	}

	indices := make(map[string][]int)
	for t, label := range labels {
		indices[label] = append(indices[label], t)
	}
	counts := make(map[string]int, len(indices))
	ordered := make([]string, 0, len(indices))
	for label, idx := range indices {
		counts[label] = len(idx)
		ordered = append(ordered, label)
	}
	sort.Strings(ordered)

	r := newRNG(spec.Bootstrap.Seed)
	horizon := len(source)
	samples := make([][]float64, 0, spec.Bootstrap.Paths)
	for p := 0; p < spec.Bootstrap.Paths; p++ {
		path := make([]float64, 0, horizon)
		for t := 0; t < horizon; {
			label := labels[t]
			pool := indices[label]
			startAt := r.intn(len(pool))
			for i := 0; i < spec.Bootstrap.BlockLength && t < horizon; i++ {
				path = append(path, source[pool[(startAt+i)%len(pool)]])
				t++
			}
		}
		samples = append(samples, path)
	}

	terminals := make([]float64, 0, len(samples))
	for _, path := range samples {
		terminals = append(terminals, cumulativeReturn(path))
	}
	sorted := append([]float64(nil), terminals...)
	sort.Float64s(sorted)
	return RegimeConditionalResult{
		Caliber:      RegimeCaliberID,
		DefinitionID: spec.Regimes.DefinitionID,
		Version:      spec.Regimes.Version,
		Counts:       counts,
		Samples:      samples,
		Terminal: TerminalStats{
			Mean:   mean(terminals),
			StdDev: sampleStdDev(terminals),
			P05:    percentile(sorted, 0.05),
			P50:    percentile(sorted, 0.50),
			P95:    percentile(sorted, 0.95),
		},
	}, nil
}

// usableRegimeLabels 判定标签能否用于条件生成，不能时给出原因（进 Note，必须可读）。
func usableRegimeLabels(source []float64, reg RegimeSeries) ([]string, bool, string) {
	if reg.Version == "" {
		return nil, false, "缺 regime 版本"
	}
	if len(reg.Labels) == 0 {
		return nil, false, "缺 regime 标签"
	}
	if len(reg.Labels) != len(source) {
		return nil, false, "标签期数 " + strconv.Itoa(len(reg.Labels)) + " ≠ 收益期数 " + strconv.Itoa(len(source))
	}
	for _, label := range reg.Labels {
		if strings.TrimSpace(label) == "" {
			return nil, false, "出现空 regime 标签"
		}
	}
	return reg.Labels, true, ""
}
