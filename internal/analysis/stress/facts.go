package stress

// I-V14.P5（E-V14-1）：风格化事实检验。
//
// 合成数据能不能用，不看「看起来像」，看五条可量化的风格化事实是否与源序列一致：
//
//	1. mean_shift        均值漂移（重抽样不得平移收益水平）
//	2. volatility_level  波动水平（整体 sd 不漂移）
//	3. fat_tails         尖峰厚尾（超额峰度不得被抹平）
//	4. tail_left_q05     左尾 5% 分位（极端损失不得被削平）
//	5. volatility_clustering  波动聚集（|r| 的一阶自相关不得被抹掉）
//
// 失败语义（设计 §1 V-14「未通过不采用」）：任一条不通过 ⇒ Adopted=false，
// 并在 Note 里点名是哪几条，不允许「平均下来算过」。
//
// 边界：本包只做检验，不选生成器、不写结论进上游；检验阈值属口径，改动须升 caliber。

import (
	"math"
	"strconv"
	"strings"
)

const (
	// FactsCaliberID 是风格化事实检验的口径标识。
	FactsCaliberID = "stress.facts.v1"
	// MinFactSourceSamples 是做事实检验的最小源样本期数（低于它统计量不可靠）。
	MinFactSourceSamples = 60
)

// 事实名（闭集，报告按固定顺序输出）。
const (
	FactMeanShift            = "mean_shift"
	FactVolatilityLevel      = "volatility_level"
	FactFatTails             = "fat_tails"
	FactTailLeftQ05          = "tail_left_q05"
	FactVolatilityClustering = "volatility_clustering"
)

// FactSpec 是各项事实的容差；零值字段取缺省。
type FactSpec struct {
	MeanTolerance          float64
	StdRelTolerance        float64
	KurtosisRelTolerance   float64
	TailQuantileTolerance  float64
	ClusteringRelTolerance float64
}

// DefaultFactSpec 返回缺省容差（口径随 caliber 版本固定）。
func DefaultFactSpec() FactSpec {
	return FactSpec{
		MeanTolerance:          0.001,
		StdRelTolerance:        0.30,
		KurtosisRelTolerance:   0.50,
		TailQuantileTolerance:  0.50,
		ClusteringRelTolerance: 0.60,
	}
}

func (s FactSpec) withDefaults() FactSpec {
	d := DefaultFactSpec()
	if s.MeanTolerance == 0 {
		s.MeanTolerance = d.MeanTolerance
	}
	if s.StdRelTolerance == 0 {
		s.StdRelTolerance = d.StdRelTolerance
	}
	if s.KurtosisRelTolerance == 0 {
		s.KurtosisRelTolerance = d.KurtosisRelTolerance
	}
	if s.TailQuantileTolerance == 0 {
		s.TailQuantileTolerance = d.TailQuantileTolerance
	}
	if s.ClusteringRelTolerance == 0 {
		s.ClusteringRelTolerance = d.ClusteringRelTolerance
	}
	return s
}

// FactResult 是一条事实的实测值与判定。
type FactResult struct {
	Name      string  `json:"name"`
	Source    float64 `json:"source"`
	Synthetic float64 `json:"synthetic"`
	Threshold string  `json:"threshold"`
	Pass      bool    `json:"pass"`
}

// FactsReport 是一次风格化事实检验的结果。
type FactsReport struct {
	Caliber        string       `json:"caliber"`
	SourceSamples  int          `json:"source_samples"`
	SyntheticPaths int          `json:"synthetic_paths"`
	Facts          []FactResult `json:"facts"`
	Passed         int          `json:"passed"`
	Failed         int          `json:"failed"`
	Adopted        bool         `json:"adopted"`
	Note           string       `json:"note,omitempty"`
}

// EvaluateFacts 逐条比对源序列与合成路径的风格化事实。
func EvaluateFacts(source []float64, synthetic [][]float64, spec FactSpec) (FactsReport, error) {
	if len(source) < MinFactSourceSamples {
		return FactsReport{}, incomplete("stress_source_returns",
			"事实检验至少需要 "+strconv.Itoa(MinFactSourceSamples)+" 期，实际 "+strconv.Itoa(len(source)))
	}
	if len(synthetic) == 0 {
		return FactsReport{}, incomplete("stress_paths", "没有合成路径可检验")
	}
	for i, path := range synthetic {
		if len(path) != len(source) {
			return FactsReport{}, invalidf("synthetic path %d has %d periods, want %d", i, len(path), len(source))
		}
	}
	spec = spec.withDefaults()

	srcMean := mean(source)
	srcStd := sampleStdDev(source)
	srcKurt := excessKurtosis(source)
	srcQ05 := quantileOf(source, 0.05)
	srcClustering := absAutocorr1(source)

	synMean, synStd, synKurt, synQ05, synClustering := 0.0, 0.0, 0.0, 0.0, 0.0
	for _, path := range synthetic {
		synMean += mean(path)
		synStd += sampleStdDev(path)
		synKurt += excessKurtosis(path)
		synQ05 += quantileOf(path, 0.05)
		synClustering += absAutocorr1(path)
	}
	n := float64(len(synthetic))
	synMean, synStd, synKurt, synQ05, synClustering = synMean/n, synStd/n, synKurt/n, synQ05/n, synClustering/n

	facts := []FactResult{
		{
			Name:      FactMeanShift,
			Source:    srcMean,
			Synthetic: synMean,
			Threshold: "均值偏移绝对值 ≤ " + formatFloat(spec.MeanTolerance),
			Pass:      math.Abs(synMean-srcMean) <= spec.MeanTolerance,
		},
		{
			Name:      FactVolatilityLevel,
			Source:    srcStd,
			Synthetic: synStd,
			Threshold: "sd 比值偏离 1 不超过 " + formatPct(spec.StdRelTolerance),
			Pass:      relativeGapOK(synStd, srcStd, spec.StdRelTolerance),
		},
		{
			Name:      FactFatTails,
			Source:    srcKurt,
			Synthetic: synKurt,
			Threshold: "超额峰度 ≥ " + formatPct(1-spec.KurtosisRelTolerance) + " × 源",
			Pass:      synKurt >= srcKurt*(1-spec.KurtosisRelTolerance),
		},
		{
			Name:      FactTailLeftQ05,
			Source:    srcQ05,
			Synthetic: synQ05,
			Threshold: "q05 偏移 ≤ " + formatPct(spec.TailQuantileTolerance) + " × 源 sd",
			Pass:      math.Abs(synQ05-srcQ05) <= spec.TailQuantileTolerance*srcStd,
		},
		{
			Name:      FactVolatilityClustering,
			Source:    srcClustering,
			Synthetic: synClustering,
			Threshold: "绝对收益一阶自相关 ≥ " + formatPct(1-spec.ClusteringRelTolerance) + " × 源",
			Pass:      synClustering >= srcClustering*(1-spec.ClusteringRelTolerance),
		},
	}

	report := FactsReport{
		Caliber:        FactsCaliberID,
		SourceSamples:  len(source),
		SyntheticPaths: len(synthetic),
		Facts:          facts,
	}
	failed := make([]string, 0, len(facts))
	for _, fact := range facts {
		if fact.Pass {
			report.Passed++
			continue
		}
		report.Failed++
		failed = append(failed, fact.Name)
	}
	report.Adopted = report.Failed == 0
	if !report.Adopted {
		report.Note = "未通过不采用：" + strings.Join(failed, "、")
	}
	return report, nil
}

// relativeGapOK 判断合成值相对源值的偏差是否在容差内（源为 0 时退化为绝对比较）。
func relativeGapOK(synthetic, source, tolerance float64) bool {
	if source == 0 {
		return math.Abs(synthetic) <= tolerance
	}
	return math.Abs(synthetic/source-1) <= tolerance
}

// excessKurtosis 返回超额峰度（正态为 0）；样本少于 4 个为 0。
func excessKurtosis(values []float64) float64 {
	n := len(values)
	if n < 4 {
		return 0
	}
	m := mean(values)
	sd := sampleStdDev(values)
	if sd == 0 {
		return 0
	}
	sum := 0.0
	for _, v := range values {
		z := (v - m) / sd
		sum += z * z * z * z
	}
	// 与 core 同口径：用样本 sd 的矩估计，不减 3 的有限样本修正。
	return sum/float64(n) - 3
}

// absAutocorr1 返回 |r| 的一阶自相关（波动聚集的经验代理）。
func absAutocorr1(values []float64) float64 {
	if len(values) < 3 {
		return 0
	}
	abs := make([]float64, len(values))
	for i, v := range values {
		abs[i] = math.Abs(v)
	}
	m := mean(abs)
	num, den := 0.0, 0.0
	for i := range abs {
		d := abs[i] - m
		den += d * d
		if i > 0 {
			num += d * (abs[i-1] - m)
		}
	}
	if den == 0 {
		return 0
	}
	return num / den
}

func formatFloat(v float64) string { return strconv.FormatFloat(v, 'f', 4, 64) }

func formatPct(v float64) string {
	return strconv.FormatFloat(v*100, 'f', 0, 64) + "%"
}
