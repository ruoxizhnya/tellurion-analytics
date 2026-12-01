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

import "strconv"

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
	Adopted           bool             `json:"adopted"`
	Verdict           string           `json:"verdict"`
	Note              string           `json:"note,omitempty"`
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
