package analysis

// I-V38.P3（E-V38-1）：必亏环境识别的 analytics 腿——OOS 识别 + 误报/漏报。
//
// 做法：给一组**已登记阈值**的识别规则（特征 / 比较符 / 阈值）与逐期特征值、实现收益，
// 在 OOS 段把「规则全部成立」当识别结果，与「该期实现收益是否跌破阈值」对表，
// 出 TP/FP/FN/TN 与误报率/漏报率。
//
// 失败语义（设计 §1 V-38「无 OOS 不采用」）：没有可用 OOS 段、或规则一次都没触发
// ⇒ Verdict=refused 并写明原因；特征缺失的期一律计入 undetermined，不硬塞进 FP/FN。
//
// 外仓腿：特征由 core `pkg/risk/regime.go` 产出（I-V38.P1，`TestFailureFeatures`）、
// 规则与阈值登记在 risk `internal/rule/failure_regime.go` + 快照 `parameter_bounds`
// （I-V38.P2，`TestFailureRegimeRule`）、滞后确认与影子记录在 core（I-V38.P4/P5）、
// 审计在 risk `internal/event`（I-V38.P6）。本文件只实现研究侧，不 import 其他仓。

import (
	"sort"
	"strconv"
	"strings"
)

const (
	// FailureStudyCaliberID 是必亏环境研究的口径标识。
	FailureStudyCaliberID = "failure_regime.study.v1"
	// MinFailureSamples 是可下结论的最小 OOS 样本期数。
	MinFailureSamples = MinSliceSamples
	// 误报/漏报的采用上限（口径：超任一即不采用）。
	MaxFailureFalsePositiveRate = 0.25
	MaxFailureFalseNegativeRate = 0.25
	// 两种研究结论。
	FailureVerdictAdopted = "adopted"
	FailureVerdictRefused = "refused"
)

// FailureRule 是一条识别规则：feature operator threshold。
type FailureRule struct {
	Feature   string  `json:"feature"`
	Operator  string  `json:"operator"`
	Threshold float64 `json:"threshold"`
}

// FailureRuleSet 是一组版本化的识别规则（阈值必须来自已登记版本）。
type FailureRuleSet struct {
	ID            string        `json:"id"`
	Version       string        `json:"version"`
	Rules         []FailureRule `json:"rules"`
	LossThreshold float64       `json:"loss_threshold"`
}

// FailureFeature 是一条逐期特征（Known 为空表示「全部可得」）。
type FailureFeature struct {
	Name   string    `json:"name"`
	Values []float64 `json:"values"`
	Known  []bool    `json:"known,omitempty"`
}

// FailureStudyInput 是一次必亏环境研究的输入。
type FailureStudyInput struct {
	RuleSet  FailureRuleSet
	Features []FailureFeature
	Returns  []float64
	OOSSplit float64
}

// FailureConfusion 是 OOS 段的混淆矩阵。
type FailureConfusion struct {
	TP           int `json:"tp"`
	FP           int `json:"fp"`
	FN           int `json:"fn"`
	TN           int `json:"tn"`
	Undetermined int `json:"undetermined"`
}

// FailureEpisode 是 OOS 段里一段「实现收益跌破阈值」的连续期，以及它到底有没有被识别。
//
// 为什么逐期混淆矩阵不够：TP/FP/FN 回答的是「每期判对没有」，回答不了
// 「这段亏损是被哪条特征、在第几期认出来的、没认出来卡在哪个特征」——
// 而「特征 → 是否在 OOS 里被识别」正是 E-V38-1 要判的那一问。
//
// 口径（与逐期混淆矩阵互补，不重复计算）：
//   - 候选窗 = [max(段起点, OOS 起点), 段终点]：样本内的期不算「在 OOS 里识别」；
//   - 识别时点 = 候选窗内第一次「全部规则成立且特征全部可得」的期；
//   - 特征不可得的期**不当作未识别**，而是把该段标成「无法判定」并点名缺哪个特征。
type FailureEpisode struct {
	// Start / End 是段在整条收益序列里的起止下标（含端点）。
	Start int `json:"start"`
	End   int `json:"end"`
	// Periods 是候选窗内被评估的期数（段起点可能早于 OOS 起点）。
	Periods int `json:"periods"`
	// Identified 表示在 OOS 里认出来了。
	Identified bool `json:"identified"`
	// DetectedAt 是识别时点（-1 = 未识别）；DetectionLag 是相对候选窗起点的滞后期数（-1 = 未识别）。
	DetectedAt   int `json:"detected_at"`
	DetectionLag int `json:"detection_lag"`
	// BlockedFeature 在该段因特征不可得而无法判定时点名（空 = 特征齐全）。
	BlockedFeature string `json:"blocked_feature,omitempty"`
	// Reason 是这次判定的可读原因（识别 / 规则不成立 / 特征不可得）。
	Reason string `json:"reason"`
}

// FailureStudyReport 是必亏环境研究结论。
type FailureStudyReport struct {
	Caliber           string           `json:"caliber"`
	RuleSetID         string           `json:"rule_set_id"`
	Version           string           `json:"version"`
	OOSAvailable      bool             `json:"oos_available"`
	OOSPeriods        int              `json:"oos_periods"`
	Identified        int              `json:"identified"`
	Confusion         FailureConfusion `json:"confusion"`
	FalsePositiveRate float64          `json:"false_positive_rate"`
	FalseNegativeRate float64          `json:"false_negative_rate"`
	// Episodes 是 OOS 段里的失败段逐段判定（「特征 → 是否识别」的答案在这里）。
	Episodes []FailureEpisode `json:"episodes,omitempty"`
	// EpisodesInOOS / EpisodesIdentified 是段级识别率；MedianDetectionLag 只在已识别段上取中位数。
	EpisodesInOOS      int     `json:"episodes_in_oos"`
	EpisodesIdentified int     `json:"episodes_identified"`
	MedianDetectionLag float64 `json:"median_detection_lag"`
	Adopted            bool    `json:"adopted"`
	Verdict            string  `json:"verdict"`
	Note               string  `json:"note,omitempty"`
}

// StudyFailureRegime 在 OOS 段评估必亏识别规则的误报/漏报。
func StudyFailureRegime(in FailureStudyInput) (FailureStudyReport, error) {
	if in.RuleSet.ID == "" || in.RuleSet.Version == "" {
		return FailureStudyReport{}, invalidf("failure regime rule set requires id and version")
	}
	if len(in.RuleSet.Rules) == 0 {
		return FailureStudyReport{}, invalidf("failure regime rule set %q has no rule", in.RuleSet.ID)
	}
	periods := len(in.Returns)
	if periods == 0 {
		return FailureStudyReport{}, &IncompleteError{Missing: "failure_returns", Detail: "没有实现收益序列"}
	}
	features := make(map[string]FailureFeature, len(in.Features))
	for _, feature := range in.Features {
		if len(feature.Values) != periods {
			return FailureStudyReport{}, invalidf("feature %q has %d periods, want %d",
				feature.Name, len(feature.Values), periods)
		}
		if len(feature.Known) != 0 && len(feature.Known) != periods {
			return FailureStudyReport{}, invalidf("feature %q known flags = %d, want 0 or %d",
				feature.Name, len(feature.Known), periods)
		}
		features[feature.Name] = feature
	}
	for _, rule := range in.RuleSet.Rules {
		if err := validateFailureRule(rule); err != nil {
			return FailureStudyReport{}, err
		}
		if _, ok := features[rule.Feature]; !ok {
			return FailureStudyReport{}, invalidf("rule references unknown feature %q", rule.Feature)
		}
	}
	split := periods / 2
	if in.OOSSplit != 0 {
		if in.OOSSplit <= 0 || in.OOSSplit >= 1 {
			return FailureStudyReport{}, invalidf("oos split %v must be in (0, 1)", in.OOSSplit)
		}
		split = int(float64(periods) * in.OOSSplit)
	}

	report := FailureStudyReport{
		Caliber:   FailureStudyCaliberID,
		RuleSetID: in.RuleSet.ID,
		Version:   in.RuleSet.Version,
	}
	oos := periods - split
	if oos < MinFailureSamples {
		report.Verdict = FailureVerdictRefused
		report.Note = "无可用 OOS（OOS=" + strconv.Itoa(oos) + " < " + strconv.Itoa(MinFailureSamples) +
			"）：不采用识别规则"
		return report, nil
	}
	report.OOSAvailable = true
	report.OOSPeriods = oos

	for t := split; t < periods; t++ {
		identified, determined := identifyFailure(in, t)
		if !determined {
			report.Confusion.Undetermined++
			continue
		}
		loss := in.Returns[t] < in.RuleSet.LossThreshold
		if identified {
			report.Identified++
		}
		switch {
		case identified && loss:
			report.Confusion.TP++
		case identified && !loss:
			report.Confusion.FP++
		case !identified && loss:
			report.Confusion.FN++
		default:
			report.Confusion.TN++
		}
	}

	confusion := report.Confusion
	if negatives := confusion.FP + confusion.TN; negatives > 0 {
		report.FalsePositiveRate = float64(confusion.FP) / float64(negatives)
	}
	if positives := confusion.FN + confusion.TP; positives > 0 {
		report.FalseNegativeRate = float64(confusion.FN) / float64(positives)
	}

	// 段级判定（「特征 → 是否在 OOS 里被识别」）：与逐期混淆矩阵互补，不重算 TP/FP/FN。
	report.Episodes = detectFailureEpisodes(in, split)
	report.EpisodesInOOS = len(report.Episodes)
	for _, episode := range report.Episodes {
		if episode.Identified {
			report.EpisodesIdentified++
		}
	}
	report.MedianDetectionLag = medianDetectionLag(report.Episodes)

	switch {
	case report.Identified == 0:
		report.Verdict = FailureVerdictRefused
		report.Note = "规则在 OOS 段一次都没触发（无识别能力）：不采用"
	case report.FalsePositiveRate > MaxFailureFalsePositiveRate:
		report.Verdict = FailureVerdictRefused
		report.Note = "误报率 " + formatRate(report.FalsePositiveRate) + " 超上限 " +
			formatRate(MaxFailureFalsePositiveRate) + "：不采用"
	case report.FalseNegativeRate > MaxFailureFalseNegativeRate:
		report.Verdict = FailureVerdictRefused
		report.Note = "漏报率 " + formatRate(report.FalseNegativeRate) + " 超上限 " +
			formatRate(MaxFailureFalseNegativeRate) + "：不采用"
	default:
		report.Adopted = true
		report.Verdict = FailureVerdictAdopted
	}
	return report, nil
}

// identifyFailure 判断某期是否被识别；任一规则的特征在该期不可得则判不可判定。
func identifyFailure(in FailureStudyInput, t int) (identified, determined bool) {
	for _, rule := range in.RuleSet.Rules {
		var feature FailureFeature
		for _, f := range in.Features {
			if f.Name == rule.Feature {
				feature = f
				break
			}
		}
		if len(feature.Known) != 0 && !feature.Known[t] {
			return false, false
		}
		if !ruleHolds(rule, feature.Values[t]) {
			return false, true
		}
	}
	return true, true
}

func validateFailureRule(rule FailureRule) error {
	switch rule.Operator {
	case ">=", ">", "<=", "<":
	default:
		return invalidf("failure rule on %q has unsupported operator %q", rule.Feature, rule.Operator)
	}
	if rule.Feature == "" {
		return invalidf("failure rule requires feature")
	}
	return nil
}

func ruleHolds(rule FailureRule, value float64) bool {
	switch rule.Operator {
	case ">=":
		return value >= rule.Threshold
	case ">":
		return value > rule.Threshold
	case "<=":
		return value <= rule.Threshold
	default:
		return value < rule.Threshold
	}
}

func formatRate(v float64) string {
	return strconv.FormatFloat(v*100, 'f', 2, 64) + "%"
}

// detectFailureEpisodes 把「实现收益跌破阈值」的连续期切成段，逐段判定 OOS 内是否被识别。
//
// 只返回与 OOS 有交集的段（段终点 >= OOS 起点）：整段落在样本内的亏损不属于
// 「在 OOS 里被识别」的统计口径，混进来会把识别率算漂亮。
func detectFailureEpisodes(in FailureStudyInput, split int) []FailureEpisode {
	periods := len(in.Returns)
	episodes := make([]FailureEpisode, 0, 4)
	for t := 0; t < periods; {
		if in.Returns[t] >= in.RuleSet.LossThreshold {
			t++
			continue
		}
		start := t
		for t < periods && in.Returns[t] < in.RuleSet.LossThreshold {
			t++
		}
		end := t - 1
		if end < split {
			continue
		}
		from := start
		if from < split {
			from = split
		}
		episode := FailureEpisode{
			Start:        start,
			End:          end,
			Periods:      end - from + 1,
			DetectedAt:   -1,
			DetectionLag: -1,
		}
		blocked := ""
		for i := from; i <= end; i++ {
			identified, determined := identifyFailure(in, i)
			if !determined {
				if blocked == "" {
					blocked = unavailableFeatureAt(in, i)
				}
				continue
			}
			if identified {
				episode.Identified = true
				episode.DetectedAt = i
				episode.DetectionLag = i - from
				break
			}
		}
		switch {
		case episode.Identified:
			episode.Reason = "OOS 内第 " + strconv.Itoa(episode.DetectedAt) + " 期识别（滞后 " +
				strconv.Itoa(episode.DetectionLag) + " 期）"
		case blocked != "":
			episode.BlockedFeature = blocked
			episode.Reason = "特征 " + blocked + " 在该段不可得：无法判定（不当作未识别，也不当作识别）"
		default:
			episode.Reason = failureMissReason(in, from)
		}
		episodes = append(episodes, episode)
	}
	return episodes
}

// medianDetectionLag 取已识别段滞后的中位数；没有已识别段时返回 0。
func medianDetectionLag(episodes []FailureEpisode) float64 {
	lags := make([]float64, 0, len(episodes))
	for _, episode := range episodes {
		if episode.Identified {
			lags = append(lags, float64(episode.DetectionLag))
		}
	}
	if len(lags) == 0 {
		return 0
	}
	sort.Float64s(lags)
	mid := len(lags) / 2
	if len(lags)%2 == 1 {
		return lags[mid]
	}
	return (lags[mid-1] + lags[mid]) / 2
}

// unavailableFeatureAt 返回该期第一个不可得的特征名（空 = 特征齐全）。
func unavailableFeatureAt(in FailureStudyInput, t int) string {
	for _, rule := range in.RuleSet.Rules {
		for _, feature := range in.Features {
			if feature.Name != rule.Feature {
				continue
			}
			if len(feature.Known) != 0 && !feature.Known[t] {
				return feature.Name
			}
			break
		}
	}
	return ""
}

// failureMissReason 说明某段为什么没被识别：点名首期不满足的规则项，而不是只说「未识别」。
//
// 只描述首期是有意的：规则是逐期判定、各期独立，首期不成立而后续成立的情形
// 会在扫描里被记成「已识别」，走不到这里。
func failureMissReason(in FailureStudyInput, from int) string {
	if from >= len(in.Returns) {
		return "该段为空"
	}
	parts := make([]string, 0, len(in.RuleSet.Rules))
	for _, rule := range in.RuleSet.Rules {
		value, known := 0.0, false
		for _, feature := range in.Features {
			if feature.Name != rule.Feature {
				continue
			}
			value, known = feature.Values[from], true
			break
		}
		if !known {
			parts = append(parts, "特征 "+rule.Feature+" 不可得")
			continue
		}
		if ruleHolds(rule, value) {
			continue
		}
		parts = append(parts, rule.Feature+"="+formatFeatureValue(value)+" 不满足 "+
			rule.Operator+" "+formatFeatureValue(rule.Threshold))
	}
	if len(parts) == 0 {
		return "该段所有期规则均不成立"
	}
	return "该段首期（第 " + strconv.Itoa(from) + " 期）起规则不成立：" + strings.Join(parts, "；")
}

// formatFeatureValue 固定 4 位小数，保证报告文本可逐字节对拍。
func formatFeatureValue(v float64) string { return strconv.FormatFloat(v, 'f', 4, 64) }
