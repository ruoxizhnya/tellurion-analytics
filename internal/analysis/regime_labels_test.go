package analysis

// DD-10 连带：core 修好 regime 趋势斜率反序后 `bull`/`bear` 首次可达，OOS 参数包路由
// 不能再假设「标签恒为定义里那单值 sideways」。判据分三段：
//   - 未登记标签必须在入口显式失败（点名缺哪个标签 + 可选集合），不产出报告；
//   - 即使绕过入口校验，**路由处**的取键也必须显式失败，不能 `nil[t]` 越界 panic；
//   - 正控：三档标签齐全时必须正常出结果——修坏不能靠把整条路堵死。

import (
	"errors"
	"math/rand"
	"strings"
	"testing"
)

// threeRegimeFixture 造 600 期 bull / bear / sideways 轮转的标签与三个参数包收益。
func threeRegimeFixture(t *testing.T) RegimeStudyInput {
	t.Helper()
	def, err := NewSliceDefinition("regime.cn.study.v1", "1", SliceKindRegime,
		[]string{"bull", "bear", "sideways"})
	if err != nil {
		t.Fatalf("NewSliceDefinition: %v", err)
	}
	periods := 600
	labels := make([]string, periods)
	packs := map[string][]float64{
		"risk_on":     make([]float64, periods),
		"risk_off":    make([]float64, periods),
		"rules_fixed": make([]float64, periods),
	}
	r := rand.New(rand.NewSource(20261202))
	for i := 0; i < periods; i++ {
		switch i % 3 {
		case 0:
			labels[i] = "bull"
			packs["risk_on"][i] = 0.0016 + r.NormFloat64()*0.0002
			packs["risk_off"][i] = 0.0001 + r.NormFloat64()*0.0002
			packs["rules_fixed"][i] = 0.0004 + r.NormFloat64()*0.0002
		case 1:
			labels[i] = "bear"
			packs["risk_on"][i] = -0.0040 + r.NormFloat64()*0.0002
			packs["risk_off"][i] = 0.0012 + r.NormFloat64()*0.0002
			packs["rules_fixed"][i] = 0.0002 + r.NormFloat64()*0.0002
		default:
			labels[i] = "sideways"
			packs["risk_on"][i] = 0.0003 + r.NormFloat64()*0.0002
			packs["risk_off"][i] = 0.0001 + r.NormFloat64()*0.0002
			packs["rules_fixed"][i] = 0.0003 + r.NormFloat64()*0.0002
		}
	}
	return RegimeStudyInput{
		Definition:   def,
		Labels:       RegimeLabels{DefinitionID: def.ID, Version: "1", Labels: labels},
		PackReturns:  packs,
		BaselinePack: "rules_fixed",
	}
}

// TestRegimeStudyUnknownLabelFails：未登记标签必须显式失败，且不产出报告。
func TestRegimeStudyUnknownLabelFails(t *testing.T) {
	in := regimeStudyFixture(t, false) // 定义只登记 calm / crisis
	in.Labels.Labels[10] = "bull"      // DD-10 之后 core 会送来的新标签

	report, err := StudyRegimes(in)
	if err == nil {
		t.Fatal("未登记标签必须失败，实际出了报告")
	}
	if !errors.Is(err, ErrInvalidParams) {
		t.Fatalf("应为参数错误，得到 %v", err)
	}
	for _, want := range []string{`"bull"`, "calm", "crisis"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("错误信息未点名 %s：%v", want, err)
		}
	}
	if report.Verdict != "" || report.Selected != nil || len(report.Stability) != 0 {
		t.Fatalf("失败时不得产出半份报告：%+v", report)
	}
}

// TestRegimeOOSRoutingGuard：即使绕过入口校验，路由处取键也必须显式失败而不是 panic。
func TestRegimeOOSRoutingGuard(t *testing.T) {
	in := regimeStudyFixture(t, false)
	split := len(in.Labels.Labels) / 2
	in.Labels.Labels[split+3] = "bull" // 落在 OOS 段，必然经过路由

	selected, oos, err := regimeOOS(in, split)
	if err == nil {
		t.Fatalf("路由到未登记标签必须失败，实际 selected=%v oos=%+v", selected, oos)
	}
	if !errors.Is(err, ErrInvalidParams) {
		t.Fatalf("应为参数错误，得到 %v", err)
	}
	for _, want := range []string{`"bull"`, "calm, crisis"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("路由错误未点名 %s：%v", want, err)
		}
	}
	if selected != nil {
		t.Fatalf("失败时不得返回选中包：%v", selected)
	}
}

// TestRegimeStudyThreeRegimes：正控——bull/bear/sideways 齐全时必须正常出结果。
func TestRegimeStudyThreeRegimes(t *testing.T) {
	in := threeRegimeFixture(t)

	report, err := StudyRegimes(in)
	if err != nil {
		t.Fatalf("三档标签齐全却失败：%v", err)
	}
	if report.Verdict == "" {
		t.Fatal("verdict 不应为空")
	}
	if len(report.Stability) != 3 {
		t.Fatalf("稳定性行数 = %d，want 3", len(report.Stability))
	}
	for _, label := range []string{"bull", "bear", "sideways"} {
		if _, ok := report.Selected[label]; !ok {
			t.Fatalf("缺少 %q 的选包结果：%v", label, report.Selected)
		}
	}
	if !report.OOS.Available {
		t.Fatalf("OOS 应可用（600 期、三档各 100 期 IS）：%+v", report.OOS)
	}
	if report.OOS.RoutedSharpe == 0 || report.OOS.BaselineSharpe == 0 {
		t.Fatalf("OOS 实测值不应为零：%+v", report.OOS)
	}
}

// TestRegimeStudyDeclaredLabelOrder：可选集合按字典序稳定输出，便于比对与排障。
func TestRegimeStudyDeclaredLabelOrder(t *testing.T) {
	if got := declaredLabelSet([]string{"sideways", "bear", "bull"}); got != "bear, bull, sideways" {
		t.Fatalf("可选集合 = %q", got)
	}
}
