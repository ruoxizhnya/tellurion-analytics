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
	if preciseReport.Verdict != FailureVerdictAdopted ||
		looseReport.Verdict != FailureVerdictRefused ||
		noOOSReport.Verdict != FailureVerdictRefused {
		t.Fatalf("三种夹具结论不符：%s / %s / %s",
			preciseReport.Verdict, looseReport.Verdict, noOOSReport.Verdict)
	}

	v2WriteOrCompare(t, "E-V38-1", "failure-regime.md",
		renderFailureStudy(preciseReport, looseReport, noOOSReport))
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
	}))
}

func renderFailureStudy(precise, loose, noOOS FailureStudyReport) string {
	var b strings.Builder
	b.WriteString("# E-V38-1 · 必亏环境识别（OOS 识别 + 误报/漏报）\n\n")
	b.WriteString("- 生成方式：`go test ./internal/analysis -run TestFailureRegimeStudyEvidence -count=1 -v` 的真实计算结果。\n")
	b.WriteString("- 口径 `" + precise.Caliber + "`：规则全部成立即识别；OOS 段误报率 > " +
		pctOf(MaxFailureFalsePositiveRate) + " 或漏报率 > " + pctOf(MaxFailureFalseNegativeRate) +
		" ⇒ 不采用；无 OOS ⇒ 不采用。\n")
	b.WriteString("- 输入为 200 期夹具（calm/stress 交替），规则 `volatility >= 阈值`，OOS 段 100 期。\n\n")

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

	b.WriteString("\n## 2. 拒绝理由\n\n")
	b.WriteString("- 阈值过低：" + loose.Note + "。\n")
	b.WriteString("- 无可用 OOS：" + noOOS.Note + "。\n")
	b.WriteString("- 精准规则：误报/漏报均为 0，采用（TP=" + v2Int(precise.Confusion.TP) + "，TN=" +
		v2Int(precise.Confusion.TN) + "）。\n")

	b.WriteString("\n## 3. 未覆盖的外仓腿\n\n")
	b.WriteString("- `I-V38.P1`（波动/相关性/流动性/趋势/成本门槛特征）归 `tellurion:pkg/risk`，`TestFailureFeatures` 未建 ⇒ " +
		"本报告的 volatility 特征由夹具给出，不声称真实特征可得。\n")
	b.WriteString("- `I-V38.P2`（规则与阈值进快照 `parameter_bounds`、`TestFailureRegimeRule`）归 `tellurion-risk:internal/rule`，" +
		"`failure_regime.go` 未创建 ⇒ 本报告的 `failure.cn.v1` 只是研究侧的规则形状，不是已登记阈值。\n")
	b.WriteString("- `I-V38.P4/P5/P6`（滞后确认、休眠影子记录、审计）分别归 `tellurion:pkg/risk` / `pkg/backtest` / " +
		"`tellurion-risk:internal/event`，均未交付 ⇒ 本文件不评估切换与审计。\n")
	return b.String()
}

// pctOf 把比例渲染成整数百分比（报告头用）。
func pctOf(v float64) string { return strconv.FormatFloat(v*100, 'f', 0, 64) + "%" }
