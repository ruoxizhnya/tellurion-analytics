package analysis

// I-V08.P5（E-V08-3）的行为判据与证据产物。

import (
	"math/rand"
	"strings"
	"testing"
)

// regimeStudyFixture 造 240 期「calm / crisis 交替」的标签与三个参数包收益。
//
// flip=true 时把 OOS 段的优势翻转（calm 里 risk_on 反而亏），用来证明研究会在
// 无 OOS 增益时保留规则基线，而不是拿 IS 的漂亮数字下结论。
func regimeStudyFixture(t *testing.T, flip bool) RegimeStudyInput {
	t.Helper()
	def, err := NewSliceDefinition("regime.cn.study.v1", "1", SliceKindRegime, []string{"calm", "crisis"})
	if err != nil {
		t.Fatalf("NewSliceDefinition: %v", err)
	}
	periods := 240
	split := periods / 2
	labels := make([]string, periods)
	for i := 0; i < periods; i++ {
		if (i/20)%2 == 0 {
			labels[i] = "calm"
		} else {
			labels[i] = "crisis"
		}
	}
	noise := make([]float64, periods)
	r := rand.New(rand.NewSource(20261201))
	for i := range noise {
		noise[i] = r.NormFloat64() * 0.0002
	}
	riskOn := make([]float64, periods)
	riskOff := make([]float64, periods)
	fixed := make([]float64, periods)
	for i, label := range labels {
		isOOS := i >= split
		switch label {
		case "calm":
			switch {
			case flip && isOOS:
				riskOn[i] = -0.0030 + noise[i]
			default:
				riskOn[i] = 0.0015 + noise[i]
			}
			riskOff[i] = 0.0002 + noise[i]
			fixed[i] = 0.0004 + noise[i]
		default:
			riskOn[i] = -0.0040 + noise[i]
			riskOff[i] = 0.0010 + noise[i]
			fixed[i] = 0.0002 + noise[i]
		}
	}
	return RegimeStudyInput{
		Definition: def,
		Labels: RegimeLabels{
			DefinitionID: def.ID,
			Version:      "1",
			Labels:       labels,
		},
		PackReturns: map[string][]float64{
			"risk_on":     riskOn,
			"risk_off":    riskOff,
			"rules_fixed": fixed,
		},
		BaselinePack: "rules_fixed",
	}
}

func TestRegimeStudy(t *testing.T) {
	in := regimeStudyFixture(t, false)
	report, err := StudyRegimes(in)
	if err != nil {
		t.Fatalf("StudyRegimes: %v", err)
	}
	if report.Caliber != RegimeStudyCaliberID {
		t.Fatalf("caliber = %q, want %q", report.Caliber, RegimeStudyCaliberID)
	}
	if len(report.Stability) != 2 {
		t.Fatalf("稳定性行数 = %d, want 2", len(report.Stability))
	}
	for _, row := range report.Stability {
		if row.Samples != 120 || !row.Stable {
			t.Fatalf("稳定性行不对：%+v（夹具各 regime 样本应相等且段间稳定）", row)
		}
	}
	// 选包只看 IS：calm → risk_on，crisis → risk_off。
	if report.Selected["calm"] != "risk_on" || report.Selected["crisis"] != "risk_off" {
		t.Fatalf("IS 选包 = %v, want calm→risk_on crisis→risk_off", report.Selected)
	}
	if !report.OOS.Available || report.OOS.Split != 120 {
		t.Fatalf("OOS 结构不对：%+v", report.OOS)
	}
	if !report.OOS.Improved || report.Verdict != RegimeVerdictAdopted {
		t.Fatalf("稳定优势应被采用：Δ=%v CI=%+v verdict=%s", report.OOS.DeltaSharpe, report.OOS.CI, report.Verdict)
	}
	if report.OOS.CI.Lower <= 0 || report.OOS.CI.Level != DefaultCILevel {
		t.Fatalf("OOS 区间不合格：%+v", report.OOS.CI)
	}

	// 优势翻转：OOS 无增益 ⇒ 保留规则基线，且把负增量如实写出来。
	flipped, err := StudyRegimes(regimeStudyFixture(t, true))
	if err != nil {
		t.Fatalf("StudyRegimes(flip): %v", err)
	}
	if flipped.Verdict != RegimeVerdictKeepRules {
		t.Fatalf("OOS 优势翻转时 verdict = %q, want %q", flipped.Verdict, RegimeVerdictKeepRules)
	}
	if flipped.OOS.Improved || flipped.OOS.DeltaSharpe >= 0 {
		t.Fatalf("翻转夹具的 OOS 增量应为负且不 improved：%+v", flipped.OOS)
	}
	if !strings.Contains(flipped.Note, "保留规则基线") {
		t.Fatalf("拒绝说明未写明保留规则：%q", flipped.Note)
	}
}

func TestRegimeStudyRejectsBadInput(t *testing.T) {
	base := regimeStudyFixture(t, false)

	badKind := base
	badKind.Definition.Kind = SliceKindTrend
	if _, err := StudyRegimes(badKind); err == nil {
		t.Fatal("非 regime 切片定义必须拒绝")
	}

	noLabels := base
	noLabels.Labels.Labels = nil
	if _, err := StudyRegimes(noLabels); err == nil {
		t.Fatal("缺标签必须拒绝（研究不能凭空造 regime）")
	}

	mismatch := base
	mismatch.Labels.DefinitionID = "regime.cn.other.v1"
	if _, err := StudyRegimes(mismatch); err == nil {
		t.Fatal("标签定义与切片定义不一致必须拒绝")
	}

	undeclared := base
	undeclared.Labels.Labels = append([]string(nil), base.Labels.Labels...)
	undeclared.Labels.Labels[0] = "euphoria"
	if _, err := StudyRegimes(undeclared); err == nil {
		t.Fatal("未声明的 regime 标签必须拒绝")
	}

	onePack := base
	onePack.PackReturns = map[string][]float64{"rules_fixed": base.PackReturns["rules_fixed"]}
	if _, err := StudyRegimes(onePack); err == nil {
		t.Fatal("少于两个参数包必须拒绝（没有可比较的路由）")
	}

	noBaseline := base
	noBaseline.BaselinePack = "ghost"
	if _, err := StudyRegimes(noBaseline); err == nil {
		t.Fatal("基线包不存在必须拒绝")
	}

	shortPack := base
	shortPack.PackReturns = map[string][]float64{
		"rules_fixed": base.PackReturns["rules_fixed"],
		"risk_on":     base.PackReturns["risk_on"][:100],
	}
	if _, err := StudyRegimes(shortPack); err == nil {
		t.Fatal("参数包期数与标签不一致必须拒绝")
	}

	badSplit := base
	badSplit.OOSSplit = 1.2
	if _, err := StudyRegimes(badSplit); err == nil {
		t.Fatal("OOS 比例越界必须拒绝")
	}

	// OOS 样本不足：保留规则基线并点明原因（不是报错，也不是硬算）。
	shortOOS := base
	shortOOS.OOSSplit = 0.95
	shortReport, err := StudyRegimes(shortOOS)
	if err != nil {
		t.Fatalf("OOS 样本不足应给出结论而不是报错：%v", err)
	}
	if shortReport.OOS.Available || shortReport.Verdict != RegimeVerdictKeepRules {
		t.Fatalf("OOS 样本不足时必须不采用：%+v", shortReport)
	}
	if !strings.Contains(shortReport.Note, "OOS 样本不足") {
		t.Fatalf("OOS 样本不足未点名：%q", shortReport.Note)
	}
}

// TestRegimeStudyEvidence 生成 E-V08-3「regime 研究」证据。
func TestRegimeStudyEvidence(t *testing.T) {
	adopted, err := StudyRegimes(regimeStudyFixture(t, false))
	if err != nil {
		t.Fatalf("StudyRegimes(stable): %v", err)
	}
	refused, err := StudyRegimes(regimeStudyFixture(t, true))
	if err != nil {
		t.Fatalf("StudyRegimes(flip): %v", err)
	}
	if adopted.Verdict != RegimeVerdictAdopted || refused.Verdict != RegimeVerdictKeepRules {
		t.Fatalf("两份夹具的结论不符合预期：%s / %s", adopted.Verdict, refused.Verdict)
	}

	v2WriteOrCompare(t, "E-V08-3", "regime-study.md", renderRegimeStudy(adopted, refused))
	v2WriteOrCompare(t, "E-V08-3", "metrics.json", v2Metrics(t, map[string]any{
		"eid":                  "E-V08-3",
		"caliber":              adopted.Caliber,
		"definition_id":        adopted.DefinitionID,
		"version":              adopted.Version,
		"min_regime_samples":   MinRegimeSamples,
		"stability_tolerance":  RegimeStabilityTolerance,
		"adopted_verdict":      adopted.Verdict,
		"adopted_delta_sharpe": adopted.OOS.DeltaSharpe,
		"adopted_ci_lower":     adopted.OOS.CI.Lower,
		"adopted_ci_upper":     adopted.OOS.CI.Upper,
		"refused_verdict":      refused.Verdict,
		"refused_delta_sharpe": refused.OOS.DeltaSharpe,
		"baseline_pack":        "rules_fixed",
		"selected_calm":        adopted.Selected["calm"],
		"selected_crisis":      adopted.Selected["crisis"],
	}))
}

func renderRegimeStudy(adopted, refused RegimeStudyReport) string {
	var b strings.Builder
	b.WriteString("# E-V08-3 · regime 研究（稳定性 + OOS 增量）\n\n")
	b.WriteString("- 生成方式：`go test ./internal/analysis -run TestRegimeStudyEvidence -count=1 -v` 的真实计算结果。\n")
	b.WriteString("- 口径 `" + adopted.Caliber + "`：选包只看 IS，结论只看 OOS；OOS 区间下界不过 0 ⇒ `keep_rules`。\n")
	b.WriteString("- 输入为 240 期夹具（calm/crisis 交替），三包 `risk_on` / `risk_off` / `rules_fixed`（基线）。\n\n")

	b.WriteString("## 1. 稳定性（基线包，IS/OOS 各半）\n\n")
	b.WriteString("| regime | 样本 | IS | OOS | Sharpe | 波动 | IS Sharpe | OOS Sharpe | stable | 说明 |\n|---|---|---|---|---|---|---|---|---|---|\n")
	for _, row := range adopted.Stability {
		b.WriteString("| " + row.Regime + " | " + v2Int(row.Samples) + " | " + v2Int(row.ISSamples) + " | " +
			v2Int(row.OOSSamples) + " | " + v2Bps(row.Sharpe) + " | " + v2Bps(row.Volatility) + " | " +
			v2Bps(row.ISSharpe) + " | " + v2Bps(row.OOSSharpe) + " | " + v2Bool(row.Stable) + " | " + row.Note + " |\n")
	}

	b.WriteString("\n## 2. OOS 增量（实测，只用 IS 选包）\n\n")
	b.WriteString("| 夹具 | 选包 | routed Sharpe | 基线 Sharpe | ΔSharpe | 区间 | improved | verdict |\n|---|---|---|---|---|---|---|---|\n")
	for _, r := range []RegimeStudyReport{adopted, refused} {
		name := "结构性优势稳定"
		if r.Verdict == RegimeVerdictKeepRules {
			name = "OOS 优势翻转"
		}
		b.WriteString("| " + name + " | calm→" + r.Selected["calm"] + "；crisis→" + r.Selected["crisis"] + " | " +
			v2Bps(r.OOS.RoutedSharpe) + " | " + v2Bps(r.OOS.BaselineSharpe) + " | " +
			v2Bps(r.OOS.DeltaSharpe) + " | [" + v2Bps(r.OOS.CI.Lower) + ", " + v2Bps(r.OOS.CI.Upper) + "] | " +
			v2Bool(r.OOS.Improved) + " | " + r.Verdict + " |\n")
	}
	b.WriteString("\n## 3. 结论\n\n")
	b.WriteString("- 稳定夹具：" + adopted.Verdict + "（ΔSharpe=" + v2Bps(adopted.OOS.DeltaSharpe) + "）。\n")
	b.WriteString("- 翻转夹具：" + refused.Verdict + " —— " + refused.Note + "。\n")
	b.WriteString("- 两份夹具共用同一实现：同一套代码既能采用、也会拒绝，说明结论不是写死的。\n")

	b.WriteString("\n## 4. 未覆盖的外仓腿\n\n")
	b.WriteString("- `I-V08.P1`（特征与因果标准化）与 `I-V08.P3`（在线滤波）归 `tellurion:pkg/risk`，两份文件均未交付 ⇒ " +
		"本报告用夹具标签，**不**声称真实 regime 序列可得。\n")
	b.WriteString("- `I-V08.P4`（regime→参数包路由，`TestRegimeRouting`）归 `tellurion:pkg/risk`，未交付 ⇒ 本报告只给研究结论，" +
		"不改 core 的路由实现。\n")
	b.WriteString("- `I-V08.P2/P6`（HMM 拟合与滚动重估稳定性）归 `tellurion-kit:statistics/process`，该包不存在 ⇒ 挂起。\n")
	return b.String()
}
