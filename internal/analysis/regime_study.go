package analysis

// I-V08.P5（E-V08-3）：regime 研究的 analytics 腿——稳定性与 OOS 增量。
//
// 两件事：
//   - 稳定性：每个 regime 的样本量、整体/前后段 Sharpe 与波动，段间差异超阈值即标「不稳定」；
//   - OOS 增量：**只用 IS 段**为每个 regime 选出参数包，在 OOS 段按 regime 路由，
//     与「守规则基线（固定参数包）」比 ΔSharpe 并给 bootstrap 区间。
//
// 失败语义（设计 §1 V-08「无增益记录并保留规则」）：OOS 样本不足、或区间下界未过 0
// ⇒ Verdict=keep_rules 并把实测增量原样写进报告；不把「IS 好看」当结论。
//
// 外仓腿：真实 regime 标签来自 core `pkg/risk/regime_filter.go`（I-V08.P3）、
// 特征由 `pkg/feature` 供给（I-V08.P1）、路由落在 `pkg/risk/{policy,manager}.go`
// （I-V08.P4，`TestRegimeRouting`）——三处均未交付，本文件只实现研究侧，
// 不 import core、不替 core 造路由。

import (
	"sort"
	"strconv"
	"strings"
)

const (
	// RegimeStudyCaliberID 是 regime 研究的口径标识。
	RegimeStudyCaliberID = "regime.study.v1"
	// MinRegimeSamples 是单个 regime 可下结论的最小样本（与切片纪律同值）。
	MinRegimeSamples = MinSliceSamples
	// RegimeStabilityTolerance 是 IS/OOS Sharpe 允许的差异。
	RegimeStabilityTolerance = 0.5
	// 两种研究结论：采用 regime 路由 / 保留规则基线。
	RegimeVerdictAdopted   = "adopted"
	RegimeVerdictKeepRules = "keep_rules"
)

// RegimeLabels 是逐期 regime 标签（与参数包收益序列等长）。
type RegimeLabels struct {
	DefinitionID string   `json:"definition_id"`
	Version      string   `json:"version"`
	Labels       []string `json:"labels"`
}

// RegimeStudyInput 是一次 regime 研究的输入。
//
// PackReturns 是「每个候选参数包的逐期收益」，BaselinePack 是当前规则基线所用的包；
// OOSSplit 是 IS 段占比（缺省 0.5）。
type RegimeStudyInput struct {
	Definition   SliceDefinition
	Labels       RegimeLabels
	PackReturns  map[string][]float64
	BaselinePack string
	OOSSplit     float64
	Rounds       int
}

// RegimeStability 是单个 regime 的稳定性诊断。
type RegimeStability struct {
	Regime     string  `json:"regime"`
	Samples    int     `json:"samples"`
	ISSamples  int     `json:"is_samples"`
	OOSSamples int     `json:"oos_samples"`
	Sharpe     float64 `json:"sharpe"`
	Volatility float64 `json:"volatility"`
	ISSharpe   float64 `json:"is_sharpe"`
	OOSSharpe  float64 `json:"oos_sharpe"`
	Stable     bool    `json:"stable"`
	Note       string  `json:"note,omitempty"`
}

// RegimeOOS 是 OOS 段的增量结论。
type RegimeOOS struct {
	Available      bool     `json:"available"`
	Split          int      `json:"split"`
	RoutedSharpe   float64  `json:"routed_sharpe"`
	BaselineSharpe float64  `json:"baseline_sharpe"`
	DeltaSharpe    float64  `json:"delta_sharpe"`
	CI             Interval `json:"ci"`
	Improved       bool     `json:"improved"`
	Note           string   `json:"note,omitempty"`
}

// RegimeStudyReport 是 regime 研究结论。
type RegimeStudyReport struct {
	Caliber      string            `json:"caliber"`
	DefinitionID string            `json:"definition_id"`
	Version      string            `json:"version"`
	Stability    []RegimeStability `json:"stability"`
	Selected     map[string]string `json:"selected"`
	OOS          RegimeOOS         `json:"oos"`
	Verdict      string            `json:"verdict"`
	Note         string            `json:"note,omitempty"`
}

// StudyRegimes 做稳定性诊断与 OOS 增量评估（无增益则保留规则基线）。
func StudyRegimes(in RegimeStudyInput) (RegimeStudyReport, error) {
	if in.Definition.Kind != SliceKindRegime {
		return RegimeStudyReport{}, invalidf("regime study requires a %q slice definition, got %q",
			SliceKindRegime, in.Definition.Kind)
	}
	if in.Definition.ID == "" || in.Definition.Version == "" {
		return RegimeStudyReport{}, invalidf("regime study requires a versioned slice definition")
	}
	if len(in.Labels.Labels) == 0 {
		return RegimeStudyReport{}, &IncompleteError{Missing: "regime_labels", Detail: "没有逐期 regime 标签"}
	}
	if in.Labels.DefinitionID != in.Definition.ID {
		return RegimeStudyReport{}, invalidf("regime labels definition %q does not match %q",
			in.Labels.DefinitionID, in.Definition.ID)
	}
	if in.Labels.Version == "" {
		return RegimeStudyReport{}, invalidf("regime labels require version")
	}
	if len(in.PackReturns) < 2 {
		return RegimeStudyReport{}, invalidf("regime study requires at least 2 parameter packs, got %d", len(in.PackReturns))
	}
	if _, ok := in.PackReturns[in.BaselinePack]; !ok {
		return RegimeStudyReport{}, invalidf("baseline pack %q not in pack returns", in.BaselinePack)
	}
	periods := len(in.Labels.Labels)
	allowed := make(map[string]bool, len(in.Definition.Labels))
	for _, label := range in.Definition.Labels {
		allowed[label] = true
	}
	for _, label := range in.Labels.Labels {
		if !allowed[label] {
			return RegimeStudyReport{}, invalidf("regime label %q is not declared in definition %q (declared labels: %s)",
				label, in.Definition.ID, declaredLabelSet(in.Definition.Labels))
		}
	}
	for name, returns := range in.PackReturns {
		if len(returns) != periods {
			return RegimeStudyReport{}, invalidf("pack %q has %d periods, want %d", name, len(returns), periods)
		}
	}
	split := periods / 2
	if in.OOSSplit != 0 {
		if in.OOSSplit <= 0 || in.OOSSplit >= 1 {
			return RegimeStudyReport{}, invalidf("oos split %v must be in (0, 1)", in.OOSSplit)
		}
		split = int(float64(periods) * in.OOSSplit)
	}

	selected, oos, err := regimeOOS(in, split)
	if err != nil {
		return RegimeStudyReport{}, err
	}
	report := RegimeStudyReport{
		Caliber:      RegimeStudyCaliberID,
		DefinitionID: in.Definition.ID,
		Version:      in.Definition.Version,
		Stability:    regimeStability(in, split),
		Selected:     selected,
		OOS:          oos,
	}
	if oos.Available && oos.Improved {
		report.Verdict = RegimeVerdictAdopted
		return report, nil
	}
	report.Verdict = RegimeVerdictKeepRules
	if !oos.Available {
		report.Note = oos.Note
		return report, nil
	}
	report.Note = "无 OOS 增益（ΔSharpe=" + strconv.FormatFloat(oos.DeltaSharpe, 'f', 4, 64) +
		"，区间下界未过 0）：保留规则基线并记录本次增量"
	return report, nil
}

// regimeStability 逐 regime 出样本量与前后段诊断（基线包的收益为观察对象）。
func regimeStability(in RegimeStudyInput, split int) []RegimeStability {
	base := in.PackReturns[in.BaselinePack]
	out := make([]RegimeStability, 0, len(in.Definition.Labels))
	for _, label := range in.Definition.Labels {
		var all, is, oos []float64
		for t, l := range in.Labels.Labels {
			if l != label {
				continue
			}
			all = append(all, base[t])
			if t < split {
				is = append(is, base[t])
			} else {
				oos = append(oos, base[t])
			}
		}
		row := RegimeStability{
			Regime:     label,
			Samples:    len(all),
			ISSamples:  len(is),
			OOSSamples: len(oos),
			Sharpe:     sharpeOf(all),
			Volatility: sampleStdDev(all),
			ISSharpe:   sharpeOf(is),
			OOSSharpe:  sharpeOf(oos),
		}
		switch {
		case len(all) < MinRegimeSamples:
			row.Note = "样本不足：不可判定稳定性"
		case len(is) == 0 || len(oos) == 0:
			row.Note = "缺 IS 或 OOS 观测：不可判定稳定性"
		default:
			row.Stable = absFloat(row.ISSharpe-row.OOSSharpe) <= RegimeStabilityTolerance
			if !row.Stable {
				row.Note = "段间 Sharpe 差异超阈值：不稳定"
			}
		}
		out = append(out, row)
	}
	return out
}

// regimeOOS 用 IS 段选包、在 OOS 段按 regime 路由，给出与规则基线的 ΔSharpe 与区间。
//
// 路由处的取键一律带检查：`selected` 只按 `Definition.Labels` 建键，一旦某期实际标签
// 不在定义里（例如上游 regime 判定新增了 bull/bear 而定义没登记），必须**显式失败**
// 并点名缺哪个标签、可选项是哪些——不能落成 `nil[t]` 越界 panic，也不能悄悄回退到
// 默认包（那会把「参数包缺失」伪装成「用了别的口径」，比崩溃更难发现）。
func regimeOOS(in RegimeStudyInput, split int) (map[string]string, RegimeOOS, error) {
	selected := map[string]string{}
	result := RegimeOOS{}
	periods := len(in.Labels.Labels)
	if split < MinRegimeSamples || periods-split < MinRegimeSamples {
		result.Note = "OOS 样本不足（IS=" + strconv.Itoa(split) + "，OOS=" + strconv.Itoa(periods-split) +
			"，各需 ≥ " + strconv.Itoa(MinRegimeSamples) + "）：不采用，保留规则基线"
		return selected, result, nil
	}
	result.Available = true
	result.Split = split

	// 1) 只用 IS 段选包：每个 regime 取 IS Sharpe 最高的包；IS 样本不足的 regime 用基线包。
	for _, label := range in.Definition.Labels {
		best := ""
		bestSharpe := 0.0
		for name, returns := range in.PackReturns {
			is := collectByLabel(returns, in.Labels.Labels, label, split, true)
			if len(is) < MinRegimeSamples {
				continue
			}
			if s := sharpeOf(is); best == "" || s > bestSharpe {
				best, bestSharpe = name, s
			}
		}
		if best == "" {
			best = in.BaselinePack
		}
		selected[label] = best
	}

	// 2) OOS 段按 regime 路由。
	base := in.PackReturns[in.BaselinePack]
	routed := make([]float64, 0, periods-split)
	baseline := make([]float64, 0, periods-split)
	for t := split; t < periods; t++ {
		label := in.Labels.Labels[t]
		pack, ok := selected[label]
		if !ok {
			return nil, RegimeOOS{}, invalidf("regime label %q has no parameter pack routed (declared labels: %s)",
				label, declaredLabelSet(in.Definition.Labels))
		}
		returns, ok := in.PackReturns[pack]
		if !ok {
			return nil, RegimeOOS{}, invalidf("regime %q routed to pack %q which is not in pack returns", label, pack)
		}
		routed = append(routed, returns[t])
		baseline = append(baseline, base[t])
	}
	ci, err := bootstrapDelta(baseline, routed, sharpeOf, in.Rounds, seedFor("regime:oos"))
	if err != nil {
		result.Available = false
		result.Note = "OOS 区间不可计算（" + err.Error() + "）：不采用，保留规则基线"
		return selected, result, nil
	}
	result.RoutedSharpe = sharpeOf(routed)
	result.BaselineSharpe = sharpeOf(baseline)
	result.DeltaSharpe = result.RoutedSharpe - result.BaselineSharpe
	result.CI = ci
	result.Improved = ci.Lower > 0
	return selected, result, nil
}

// declaredLabelSet 给出定义登记的可选标签集合（排序后拼接），用于错误信息里点名可选项。
func declaredLabelSet(labels []string) string {
	sorted := append([]string(nil), labels...)
	sort.Strings(sorted)
	return strings.Join(sorted, ", ")
}

// collectByLabel 取某个 regime 在 IS（[0, split)）或 OOS（[split, n)）段上的收益。
func collectByLabel(returns []float64, labels []string, want string, split int, inSample bool) []float64 {
	out := make([]float64, 0, len(returns)/2)
	for t, label := range labels {
		if label != want {
			continue
		}
		if (t < split) != inSample {
			continue
		}
		out = append(out, returns[t])
	}
	return out
}

func absFloat(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}
