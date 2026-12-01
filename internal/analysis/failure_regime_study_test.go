package analysis

// I-V38.P3（E-V38-1）的行为判据与证据产物。

import (
	"math/rand"
	"strconv"
	"strings"
	"testing"
)

// failureStudyFixture 造 200 期「calm / stress 交替」的特征与实现收益：
// calm 波动低、收益正；stress 波动高、收益负。特征缺失的期由 known 标记。
func failureStudyFixture(t *testing.T, knownFor func(period int) bool) (FailureStudyInput, []string) {
	t.Helper()
	periods := 200
	labels := make([]string, periods)
	vol := make([]float64, periods)
	returns := make([]float64, periods)
	known := make([]bool, periods)
	r := rand.New(rand.NewSource(20261201))
	for i := 0; i < periods; i++ {
		noise := r.NormFloat64() * 0.0002
		if (i/20)%2 == 0 {
			labels[i] = "calm"
			vol[i] = 0.0100
			returns[i] = 0.0015 + noise
		} else {
			labels[i] = "stress"
			vol[i] = 0.0300
			returns[i] = -0.0040 + noise
		}
		known[i] = knownFor(i)
	}
	return FailureStudyInput{
		RuleSet: FailureRuleSet{
			ID:      "failure.cn.v1",
			Version: "1",
			Rules: []FailureRule{
				{Feature: "volatility", Operator: ">=", Threshold: 0.02},
			},
			LossThreshold: 0,
		},
		Features: []FailureFeature{{Name: "volatility", Values: vol, Known: known}},
		Returns:  returns,
	}, labels
}

func TestFailureRegimeStudy(t *testing.T) {
	allKnown := func(int) bool { return true }
	in, labels := failureStudyFixture(t, allKnown)
	report, err := StudyFailureRegime(in)
	if err != nil {
		t.Fatalf("StudyFailureRegime: %v", err)
	}
	if report.Caliber != FailureStudyCaliberID {
		t.Fatalf("caliber = %q, want %q", report.Caliber, FailureStudyCaliberID)
	}
	if !report.OOSAvailable || report.OOSPeriods != 100 {
		t.Fatalf("OOS 结构不对：available=%v periods=%d", report.OOSAvailable, report.OOSPeriods)
	}
	// 精准规则：stress 全部识别、calm 全部不识别。
	wantTP := 0
	wantTN := 0
	for i := 100; i < 200; i++ {
		if labels[i] == "stress" {
			wantTP++
		} else {
			wantTN++
		}
	}
	if report.Confusion.TP != wantTP || report.Confusion.FN != 0 || report.Confusion.FP != 0 || report.Confusion.TN != wantTN {
		t.Fatalf("混淆矩阵 = %+v, want TP=%d FN=0 FP=0 TN=%d", report.Confusion, wantTP, wantTN)
	}
	if !report.Adopted || report.Verdict != FailureVerdictAdopted {
		t.Fatalf("精准规则应被采用：%+v", report)
	}
	if report.FalsePositiveRate != 0 || report.FalseNegativeRate != 0 {
		t.Fatalf("精准规则误报/漏报应为 0：%v/%v", report.FalsePositiveRate, report.FalseNegativeRate)
	}

	// 阈值过低 ⇒ 全识别 ⇒ 误报率 100% ⇒ 不采用。
	loose, _ := failureStudyFixture(t, allKnown)
	loose.RuleSet.Rules[0].Threshold = 0.005
	looseReport, err := StudyFailureRegime(loose)
	if err != nil {
		t.Fatalf("StudyFailureRegime(loose): %v", err)
	}
	if looseReport.Adopted || looseReport.FalsePositiveRate <= MaxFailureFalsePositiveRate {
		t.Fatalf("全识别规则必须因误报被拒：%+v", looseReport)
	}
	if !strings.Contains(looseReport.Note, "误报率") {
		t.Fatalf("拒绝说明未点名误报率：%q", looseReport.Note)
	}

	// 特征缺失：缺失期计入 undetermined，不硬塞 TP/FP/FN/TN。
	missingEvery7th := func(i int) bool { return i%7 != 0 }
	partial, _ := failureStudyFixture(t, missingEvery7th)
	partialReport, err := StudyFailureRegime(partial)
	if err != nil {
		t.Fatalf("StudyFailureRegime(partial): %v", err)
	}
	wantUndetermined := 0
	for i := 100; i < 200; i++ {
		if i%7 == 0 {
			wantUndetermined++
		}
	}
	if partialReport.Confusion.Undetermined != wantUndetermined {
		t.Fatalf("undetermined = %d, want %d", partialReport.Confusion.Undetermined, wantUndetermined)
	}
	if partialReport.Confusion.TP+partialReport.Confusion.FP+partialReport.Confusion.FN+
		partialReport.Confusion.TN+partialReport.Confusion.Undetermined != partialReport.OOSPeriods {
		t.Fatalf("混淆矩阵未覆盖全部 OOS 期：%+v（OOS=%d）", partialReport.Confusion, partialReport.OOSPeriods)
	}
}

// TestFailureRegimeStudyEpisodes 是 E-V38-1 的「特征 → 是否在 OOS 里被识别」判据。
//
// 与 TestFailureRegimeStudy 的分工：那边判逐期混淆矩阵（判对没有），这边判**失败段**
// 有没有在 OOS 里被认出来、滞后几期、没认出来卡在哪个特征——不重算 TP/FP/FN。
func TestFailureRegimeStudyEpisodes(t *testing.T) {
	allKnown := func(int) bool { return true }
	precise, _ := failureStudyFixture(t, allKnown)
	report, err := StudyFailureRegime(precise)
	if err != nil {
		t.Fatalf("StudyFailureRegime(precise): %v", err)
	}

	// 夹具每 20 期一段 stress，OOS 从第 100 期起 ⇒ 3 段失败环境。
	wantSpans := [][2]int{{100, 119}, {140, 159}, {180, 199}}
	if report.EpisodesInOOS != len(wantSpans) {
		t.Fatalf("OOS 内失败段 = %d, want %d（%+v）", report.EpisodesInOOS, len(wantSpans), report.Episodes)
	}
	for i, span := range wantSpans {
		episode := report.Episodes[i]
		if episode.Start != span[0] || episode.End != span[1] {
			t.Fatalf("第 %d 段 = [%d,%d], want [%d,%d]", i, episode.Start, episode.End, span[0], span[1])
		}
		if !episode.Identified || episode.DetectionLag != 0 || episode.DetectedAt != span[0] {
			t.Fatalf("第 %d 段应在首期识别：%+v", i, episode)
		}
		if !strings.Contains(episode.Reason, "OOS 内第") {
			t.Fatalf("识别原因未点名识别时点：%q", episode.Reason)
		}
	}
	if report.EpisodesIdentified != len(wantSpans) || report.MedianDetectionLag != 0 {
		t.Fatalf("段级识别率不对：identified=%d median_lag=%v",
			report.EpisodesIdentified, report.MedianDetectionLag)
	}

	// 阈值高于全部期的特征值 ⇒ 三段都没被识别，原因必须点名「哪条特征多少不满足多少」。
	strict, _ := failureStudyFixture(t, allKnown)
	strict.RuleSet.Rules[0].Threshold = 0.05
	strictReport, err := StudyFailureRegime(strict)
	if err != nil {
		t.Fatalf("StudyFailureRegime(strict): %v", err)
	}
	if strictReport.EpisodesIdentified != 0 {
		t.Fatalf("阈值 0.05 不该识别任何段：%+v", strictReport.Episodes)
	}
	for _, episode := range strictReport.Episodes {
		if episode.Identified || episode.DetectedAt != -1 || episode.DetectionLag != -1 {
			t.Fatalf("未识别段的时点/滞后必须为 -1：%+v", episode)
		}
		if !strings.Contains(episode.Reason, "volatility=0.0300") ||
			!strings.Contains(episode.Reason, "0.0500") {
			t.Fatalf("未识别原因未点名特征值与阈值：%q", episode.Reason)
		}
	}

	// 特征不可得：该段标「无法判定」并点名特征，其他段照常识别（不因缺一段而整段作废）。
	missingOneBlock := func(i int) bool { return !(i >= 140 && i < 160) }
	partial, _ := failureStudyFixture(t, missingOneBlock)
	partialReport, err := StudyFailureRegime(partial)
	if err != nil {
		t.Fatalf("StudyFailureRegime(partial): %v", err)
	}
	if len(partialReport.Episodes) != len(wantSpans) {
		t.Fatalf("缺失特征不该改变分段：%+v", partialReport.Episodes)
	}
	blocked := partialReport.Episodes[1]
	if blocked.Identified || blocked.BlockedFeature != "volatility" {
		t.Fatalf("该段应因 volatility 不可得而无法判定：%+v", blocked)
	}
	if !strings.Contains(blocked.Reason, "不可得") {
		t.Fatalf("无法判定的原因未点名特征不可得：%q", blocked.Reason)
	}
	if !partialReport.Episodes[0].Identified || !partialReport.Episodes[2].Identified {
		t.Fatalf("其余两段必须仍被识别：%+v", partialReport.Episodes)
	}
	if partialReport.EpisodesIdentified != 2 {
		t.Fatalf("段级识别数 = %d, want 2", partialReport.EpisodesIdentified)
	}
}

func TestFailureRuleOperators(t *testing.T) {
	cases := []struct {
		operator  string
		threshold float64
		value     float64
		want      bool
	}{
		{">=", 0.02, 0.02, true},
		{">=", 0.02, 0.019, false},
		{">", 0.02, 0.02, false},
		{">", 0.02, 0.021, true},
		{"<=", 0.02, 0.02, true},
		{"<=", 0.02, 0.021, false},
		{"<", 0.02, 0.02, false},
		{"<", 0.02, 0.019, true},
	}
	for _, tc := range cases {
		rule := FailureRule{Feature: "volatility", Operator: tc.operator, Threshold: tc.threshold}
		if got := ruleHolds(rule, tc.value); got != tc.want {
			t.Fatalf("ruleHolds(%s %v, %v) = %v, want %v", tc.operator, tc.threshold, tc.value, got, tc.want)
		}
	}
	// 缺特征的规则必须被拒（不是「默认成立」）。
	if err := validateFailureRule(FailureRule{Operator: ">="}); err == nil {
		t.Fatal("缺 feature 的规则必须拒绝")
	}
}

func TestFailureRegimeStudyRefusesWithoutOOS(t *testing.T) {
	allKnown := func(int) bool { return true }
	in, _ := failureStudyFixture(t, allKnown)
	in.OOSSplit = 0.99
	report, err := StudyFailureRegime(in)
	if err != nil {
		t.Fatalf("无 OOS 应给结论而不是报错：%v", err)
	}
	if report.OOSAvailable || report.Adopted || report.Verdict != FailureVerdictRefused {
		t.Fatalf("无 OOS 必须不采用：%+v", report)
	}
	if !strings.Contains(report.Note, "无可用 OOS") {
		t.Fatalf("无 OOS 未点名：%q", report.Note)
	}

	// 规则一次都没触发 ⇒ 无识别能力 ⇒ 不采用。
	never, _ := failureStudyFixture(t, allKnown)
	never.RuleSet.Rules[0].Threshold = 99
	neverReport, err := StudyFailureRegime(never)
	if err != nil {
		t.Fatalf("StudyFailureRegime(never): %v", err)
	}
	if neverReport.Identified != 0 || neverReport.Adopted {
		t.Fatalf("零触发规则必须不采用：%+v", neverReport)
	}
}

func TestFailureRegimeStudyRejectsBadInput(t *testing.T) {
	allKnown := func(int) bool { return true }
	base, _ := failureStudyFixture(t, allKnown)

	noVersion := base
	noVersion.RuleSet.Version = ""
	if _, err := StudyFailureRegime(noVersion); err == nil {
		t.Fatal("阈值版本缺失必须拒绝（阈值未登记不允许参与研究）")
	}

	noRules := base
	noRules.RuleSet.Rules = nil
	if _, err := StudyFailureRegime(noRules); err == nil {
		t.Fatal("没有规则必须拒绝")
	}

	badOperator := base
	badOperator.RuleSet.Rules = []FailureRule{{Feature: "volatility", Operator: "==", Threshold: 0.02}}
	if _, err := StudyFailureRegime(badOperator); err == nil {
		t.Fatal("未知比较符必须拒绝")
	}

	unknownFeature := base
	unknownFeature.RuleSet.Rules = []FailureRule{{Feature: "liquidity", Operator: ">=", Threshold: 1}}
	if _, err := StudyFailureRegime(unknownFeature); err == nil {
		t.Fatal("规则引用未提供特征必须拒绝")
	}

	shortFeature := base
	shortFeature.Features = []FailureFeature{{Name: "volatility", Values: []float64{0.01}}}
	if _, err := StudyFailureRegime(shortFeature); err == nil {
		t.Fatal("特征期数与收益不一致必须拒绝")
	}

	emptyReturns := base
	emptyReturns.Returns = nil
	if _, err := StudyFailureRegime(emptyReturns); err == nil {
		t.Fatal("没有收益序列必须拒绝")
	}

	badSplit := base
	badSplit.OOSSplit = -0.1
	if _, err := StudyFailureRegime(badSplit); err == nil {
		t.Fatal("OOS 比例越界必须拒绝")
	}
}

// TestFailureRegimeStudyEvidence 生成 E-V38-1「必亏环境 OOS 识别报告」。
func TestFailureRegimeStudyEvidence(t *testing.T) {
	allKnown := func(int) bool { return true }
	precise, _ := failureStudyFixture(t, allKnown)
	preciseReport, err := StudyFailureRegime(precise)
	if err != nil {
		t.Fatalf("StudyFailureRegime(precise): %v", err)
	}
	loose, _ := failureStudyFixture(t, allKnown)
	loose.RuleSet.Rules[0].Threshold = 0.005
	looseReport, err := StudyFailureRegime(loose)
	if err != nil {
		t.Fatalf("StudyFailureRegime(loose): %v", err)
	}
	noOOS, _ := failureStudyFixture(t, allKnown)
	noOOS.OOSSplit = 0.99
	noOOSReport, err := StudyFailureRegime(noOOS)
	if err != nil {
		t.Fatalf("StudyFailureRegime(noOOS): %v", err)
	}
	strict, _ := failureStudyFixture(t, allKnown)
	strict.RuleSet.Rules[0].Threshold = 0.05
	strictReport, err := StudyFailureRegime(strict)
	if err != nil {
		t.Fatalf("StudyFailureRegime(strict): %v", err)
	}
	missingOneBlock := func(i int) bool { return !(i >= 140 && i < 160) }
	missing, _ := failureStudyFixture(t, missingOneBlock)
	missingReport, err := StudyFailureRegime(missing)
	if err != nil {
		t.Fatalf("StudyFailureRegime(missing): %v", err)
	}
	if preciseReport.Verdict != FailureVerdictAdopted ||
		looseReport.Verdict != FailureVerdictRefused ||
		noOOSReport.Verdict != FailureVerdictRefused {
		t.Fatalf("三种夹具结论不符：%s / %s / %s",
			preciseReport.Verdict, looseReport.Verdict, noOOSReport.Verdict)
	}
	if preciseReport.EpisodesIdentified != 3 || strictReport.EpisodesIdentified != 0 ||
		missingReport.EpisodesIdentified != 2 {
		t.Fatalf("段级识别数不符：%d / %d / %d",
			preciseReport.EpisodesIdentified, strictReport.EpisodesIdentified, missingReport.EpisodesIdentified)
	}

	v2WriteOrCompare(t, "E-V38-1", "failure-regime.md",
		renderFailureStudy(preciseReport, looseReport, strictReport, missingReport, noOOSReport))
	v2WriteOrCompare(t, "E-V38-1", "metrics.json", v2Metrics(t, map[string]any{
		"eid":                  "E-V38-1",
		"caliber":              FailureStudyCaliberID,
		"rule_set_id":          preciseReport.RuleSetID,
		"version":              preciseReport.Version,
		"oos_periods":          preciseReport.OOSPeriods,
		"min_oos_samples":      MinFailureSamples,
		"max_false_positive":   MaxFailureFalsePositiveRate,
		"max_false_negative":   MaxFailureFalseNegativeRate,
		"precise_tp":           preciseReport.Confusion.TP,
		"precise_fp":           preciseReport.Confusion.FP,
		"precise_fn":           preciseReport.Confusion.FN,
		"precise_tn":           preciseReport.Confusion.TN,
		"precise_verdict":      preciseReport.Verdict,
		"loose_false_positive": looseReport.FalsePositiveRate,
		"loose_verdict":        looseReport.Verdict,
		"no_oos_available":     noOOSReport.OOSAvailable,
		"no_oos_verdict":       noOOSReport.Verdict,
		// 段级（「特征 → 是否在 OOS 里被识别」）的实测数字。
		"precise_episodes_in_oos":     preciseReport.EpisodesInOOS,
		"precise_episodes_identified": preciseReport.EpisodesIdentified,
		"precise_median_lag":          preciseReport.MedianDetectionLag,
		"strict_episodes_identified":  strictReport.EpisodesIdentified,
		"missing_blocked_feature":     missingReport.Episodes[1].BlockedFeature,
		"missing_episodes_identified": missingReport.EpisodesIdentified,
	}))
}

func renderFailureStudy(precise, loose, strict, missing, noOOS FailureStudyReport) string {
	var b strings.Builder
	b.WriteString("# E-V38-1 · 必亏环境识别（OOS 识别 + 误报/漏报）\n\n")
	b.WriteString("- 生成方式：`go test ./internal/analysis -run TestFailureRegimeStudyEvidence -count=1 -v` 的真实计算结果。\n")
	b.WriteString("- 口径 `" + precise.Caliber + "`：规则全部成立即识别；OOS 段误报率 > " +
		pctOf(MaxFailureFalsePositiveRate) + " 或漏报率 > " + pctOf(MaxFailureFalseNegativeRate) +
		" ⇒ 不采用；无 OOS ⇒ 不采用。\n")
	b.WriteString("- **输入是合成夹具，不是市场数据**：200 期 `calm/stress` 交替（20 期一段，calm 波动 1%、收益 +0.15%，" +
		"stress 波动 3%、收益 -0.40%，叠 2e-4 高斯噪声），OOS 段 100 期。本报告不声称任何真实标的发生过这些条件。\n")

	b.WriteString("- 本次真实数字：OOS 内失败段 " + v2Int(precise.EpisodesInOOS) + " 段，识别 " +
		v2Int(precise.EpisodesIdentified) + " 段（中位滞后 " + v2Int(int(precise.MedianDetectionLag)) +
		" 期）；阈值收紧到 0.05 时识别 " + v2Int(strict.EpisodesIdentified) + " 段；" +
		"某段特征缺失时识别 " + v2Int(missing.EpisodesIdentified) + " 段（缺失段点名 `" +
		missing.Episodes[1].BlockedFeature + "`）。\n\n")

	b.WriteString("## 1. 三种夹具的判定（实测）\n\n")
	b.WriteString("| 夹具 | 规则阈值 | identified | TP | FP | FN | TN | undetermined | 误报率 | 漏报率 | verdict |\n")
	b.WriteString("|---|---|---|---|---|---|---|---|---|---|---|\n")
	rows := []struct {
		name     string
		report   FailureStudyReport
		subtitle string
	}{
		{"精准规则", precise, "0.02"},
		{"阈值过低", loose, "0.005"},
		{"无可用 OOS", noOOS, "0.02"},
	}
	for _, row := range rows {
		b.WriteString("| " + row.name + " | " + row.subtitle + " | " + v2Int(row.report.Identified) + " | " +
			v2Int(row.report.Confusion.TP) + " | " + v2Int(row.report.Confusion.FP) + " | " +
			v2Int(row.report.Confusion.FN) + " | " + v2Int(row.report.Confusion.TN) + " | " +
			v2Int(row.report.Confusion.Undetermined) + " | " + v2Bps(row.report.FalsePositiveRate) + " | " +
			v2Bps(row.report.FalseNegativeRate) + " | " + row.report.Verdict + " |\n")
	}

	b.WriteString("\n## 2. 特征 → 是否在 OOS 里被识别（逐段，实测）\n\n")
	b.WriteString("判据口径：以「实现收益跌破阈值」连续期为一段；候选窗 = [max(段起点, OOS 起点), 段终点]；" +
		"识别时点 = 候选窗内第一次「全部规则成立且特征全部可得」。特征不可得的段标「无法判定」，" +
		"既不算识别也不算未识别。\n\n")
	b.WriteString("| 夹具 | 段区间 | 评估期数 | 是否识别 | 识别时点 | 滞后 | 原因 |\n")
	b.WriteString("|---|---|---|---|---|---|---|\n")
	episodeRows := []struct {
		name   string
		report FailureStudyReport
	}{
		{"精准规则", precise},
		{"阈值 0.05", strict},
		{"阈值 0.02 · 一段特征缺失", missing},
	}
	for _, row := range episodeRows {
		for _, episode := range row.report.Episodes {
			b.WriteString("| " + row.name + " | [" + v2Int(episode.Start) + "," + v2Int(episode.End) + "] | " +
				v2Int(episode.Periods) + " | " + boolText(episode.Identified) + " | " +
				intOrDash(episode.DetectedAt) + " | " + intOrDash(episode.DetectionLag) + " | " +
				episode.Reason + " |\n")
		}
	}

	b.WriteString("\n## 3. 拒绝理由\n\n")
	b.WriteString("- 阈值过低：" + loose.Note + "。\n")
	b.WriteString("- 无可用 OOS：" + noOOS.Note + "。\n")
	b.WriteString("- 精准规则：误报/漏报均为 0，采用（TP=" + v2Int(precise.Confusion.TP) + "，TN=" +
		v2Int(precise.Confusion.TN) + "）。\n")

	b.WriteString("\n## 4. 外仓腿的当前状态\n\n")
	b.WriteString("- `I-V38.P1`（波动/相关性/流动性/趋势/成本门槛特征）归 `tellurion:pkg/risk`：`TestFailureFeatures` " +
		"判「五种特征齐备且缺失标不可用」；本报告的 volatility 仍是夹具给定，不声称取自真实行情。\n")
	b.WriteString("- `I-V38.P2`（阈值登记、`TestFailureRegimeRule`）归 `tellurion-risk:internal/rule`：阈值集必须已登记，" +
		"未登记直接拒；本报告的 `failure.cn.v1` 是研究侧规则形状，不是已登记阈值。\n")
	b.WriteString("- `I-V38.P4/P5/P6`（滞后确认、休眠影子记录、审计）分别归 `tellurion:pkg/risk` / `pkg/backtest` / " +
		"`tellurion-risk:internal/event`；本报告不评估切换与审计。\n")
	return b.String()
}

// boolText / intOrDash 让报告里的「是否识别 / 时点」排版稳定（-1 表示未识别）。
func boolText(v bool) string {
	if v {
		return "是"
	}
	return "否"
}

func intOrDash(v int) string {
	if v < 0 {
		return "—"
	}
	return v2Int(v)
}

// pctOf 把比例渲染成整数百分比（报告头用）。
func pctOf(v float64) string { return strconv.FormatFloat(v*100, 'f', 0, 64) + "%" }
