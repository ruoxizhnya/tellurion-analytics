package stress

// I-V14.P1（E-V14-1 / E-V14-2）的行为判据与证据产物。

import (
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func TestBootstrap(t *testing.T) {
	source := calibrationSource(240)
	spec := BootstrapSpec{Method: MethodMovingBlock, BlockLength: 20, Paths: 6, Seed: 42}

	first, err := Bootstrap(source, spec)
	if err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}
	if first.Caliber != BootstrapCaliberID {
		t.Fatalf("caliber = %q, want %q", first.Caliber, BootstrapCaliberID)
	}
	if first.Horizon != len(source) {
		t.Fatalf("horizon = %d, want %d（缺省取源长度）", first.Horizon, len(source))
	}
	if len(first.Samples) != spec.Paths {
		t.Fatalf("paths = %d, want %d", len(first.Samples), spec.Paths)
	}
	for i, path := range first.Samples {
		if len(path) != len(source) {
			t.Fatalf("path %d 长度 = %d, want %d", i, len(path), len(source))
		}
	}
	// 同一 seed 逐位一致（可复现）。
	second, err := Bootstrap(source, spec)
	if err != nil {
		t.Fatalf("Bootstrap(second): %v", err)
	}
	if !reflect.DeepEqual(first.Samples, second.Samples) {
		t.Fatal("同一 seed 两次生成必须逐位一致")
	}
	// 不同 seed 必须不同（否则 seed 是摆设）。
	other, err := Bootstrap(source, BootstrapSpec{Method: spec.Method, BlockLength: spec.BlockLength, Paths: spec.Paths, Seed: 43})
	if err != nil {
		t.Fatalf("Bootstrap(other): %v", err)
	}
	if reflect.DeepEqual(first.Samples, other.Samples) {
		t.Fatal("不同 seed 生成结果不该逐位相同")
	}
	// 平稳法可跑且路径长度正确。
	stationary, err := Bootstrap(source, BootstrapSpec{Method: MethodStationary, BlockLength: 20, Paths: 4, Seed: 7})
	if err != nil {
		t.Fatalf("Bootstrap(stationary): %v", err)
	}
	if len(stationary.Samples) != 4 || len(stationary.Samples[0]) != len(source) {
		t.Fatalf("平稳 bootstrap 路径数/长度不对：%d/%d", len(stationary.Samples), len(stationary.Samples[0]))
	}
	// 显式 horizon 生效。
	short, err := Bootstrap(source, BootstrapSpec{Method: MethodMovingBlock, BlockLength: 20, Paths: 2, Horizon: 30, Seed: 1})
	if err != nil {
		t.Fatalf("Bootstrap(short): %v", err)
	}
	if len(short.Samples[0]) != 30 {
		t.Fatalf("显式 horizon 未生效：%d", len(short.Samples[0]))
	}
	// 期末统计必须落在样本范围内。
	if short.Terminal.P05 > short.Terminal.P50 || short.Terminal.P50 > short.Terminal.P95 {
		t.Fatalf("期末分位不单调：%+v", short.Terminal)
	}
}

// TestBootstrapRejectsInvalidSpec 钉住「块长无效拒绝」等失败语义。
func TestBootstrapRejectsInvalidSpec(t *testing.T) {
	source := calibrationSource(120)
	cases := []struct {
		name string
		src  []float64
		spec BootstrapSpec
	}{
		{"样本不足", []float64{0.01}, BootstrapSpec{Method: MethodMovingBlock, BlockLength: 1, Paths: 1}},
		{"未知方法", source, BootstrapSpec{Method: "wild", BlockLength: 5, Paths: 1}},
		{"块长为零", source, BootstrapSpec{Method: MethodMovingBlock, BlockLength: 0, Paths: 1}},
		{"块长为负", source, BootstrapSpec{Method: MethodMovingBlock, BlockLength: -3, Paths: 1}},
		{"块长超样本", source, BootstrapSpec{Method: MethodMovingBlock, BlockLength: len(source) + 1, Paths: 1}},
		{"路径数为零", source, BootstrapSpec{Method: MethodMovingBlock, BlockLength: 5, Paths: 0}},
		{"路径数超上限", source, BootstrapSpec{Method: MethodMovingBlock, BlockLength: 5, Paths: MaxStressPaths + 1}},
		{"负 horizon", source, BootstrapSpec{Method: MethodMovingBlock, BlockLength: 5, Paths: 1, Horizon: -1}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Bootstrap(tc.src, tc.spec); err == nil {
				t.Fatal("必须拒绝")
			}
		})
	}
}

func TestSurvival(t *testing.T) {
	// 全正路径：生存率 100%。
	up := BootstrapResult{Samples: [][]float64{{0.01, 0.01, 0.01}, {0.02, 0.01}}}
	survived, err := EvaluateSurvival(up, SurvivalSpec{})
	if err != nil {
		t.Fatalf("EvaluateSurvival(up): %v", err)
	}
	if survived.Rate != 1 || survived.Survived != 2 {
		t.Fatalf("全正路径生存率 = %v (%d/2), want 1", survived.Rate, survived.Survived)
	}
	if survived.Caliber != SurvivalCaliberID {
		t.Fatalf("caliber = %q, want %q", survived.Caliber, SurvivalCaliberID)
	}
	// 深跌路径：回撤越界 + 期末跌破下限 ⇒ 0。
	down := BootstrapResult{Samples: [][]float64{{-0.2, -0.2, -0.2}}}
	ruined, err := EvaluateSurvival(down, SurvivalSpec{})
	if err != nil {
		t.Fatalf("EvaluateSurvival(down): %v", err)
	}
	if ruined.Rate != 0 || ruined.Survived != 0 {
		t.Fatalf("深跌路径生存率 = %v, want 0", ruined.Rate)
	}
	if ruined.MedianDrawdown <= 0.2 {
		t.Fatalf("深跌路径最大回撤 = %v, want > 0.2", ruined.MedianDrawdown)
	}
	// 混合：恰好一条越界。
	mixed := BootstrapResult{Samples: [][]float64{{0.01, 0.01}, {-0.5, 0.01}}}
	half, err := EvaluateSurvival(mixed, SurvivalSpec{})
	if err != nil {
		t.Fatalf("EvaluateSurvival(mixed): %v", err)
	}
	if half.Survived != 1 || half.Rate != 0.5 {
		t.Fatalf("混合生存 = %d/%v, want 1/0.5", half.Survived, half.Rate)
	}
	// 失败语义。
	if _, err := EvaluateSurvival(BootstrapResult{}, SurvivalSpec{}); err == nil {
		t.Fatal("空路径必须拒绝")
	}
	if _, err := EvaluateSurvival(up, SurvivalSpec{MaxDrawdown: 1.5}); err == nil {
		t.Fatal("回撤上限越界必须拒绝")
	}
	if _, err := EvaluateSurvival(up, SurvivalSpec{RuinReturn: 0.1}); err == nil {
		t.Fatal("期末下限为正必须拒绝")
	}
	// 显式阈值生效：同一路径集在不同阈值下生存率可不同。
	strict := BootstrapResult{Samples: [][]float64{{-0.10, 0.02}}}
	loose, err := EvaluateSurvival(strict, SurvivalSpec{MaxDrawdown: 0.50, RuinReturn: -0.50})
	if err != nil {
		t.Fatalf("EvaluateSurvival(loose): %v", err)
	}
	tight, err := EvaluateSurvival(strict, SurvivalSpec{MaxDrawdown: 0.05, RuinReturn: -0.50})
	if err != nil {
		t.Fatalf("EvaluateSurvival(tight): %v", err)
	}
	if loose.Rate != 1 || tight.Rate != 0 {
		t.Fatalf("阈值未生效：loose=%v tight=%v", loose.Rate, tight.Rate)
	}
}

// TestSurvivalEvidence 生成 E-V14-2「数千路径生存率」证据。
func TestSurvivalEvidence(t *testing.T) {
	source := calibrationSource(250)
	paths := 5000
	res, err := Bootstrap(source, BootstrapSpec{
		Method:      MethodMovingBlock,
		BlockLength: 20,
		Paths:       paths,
		Seed:        20261201,
	})
	if err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}
	surv, err := EvaluateSurvival(res, SurvivalSpec{})
	if err != nil {
		t.Fatalf("EvaluateSurvival: %v", err)
	}
	// 设计 §3 E-V14-2 的失败条件是「路径数不足」，所以这里把下限写成断言。
	if surv.Paths < 1000 {
		t.Fatalf("路径数 %d 不满足「数千路径」", surv.Paths)
	}
	if surv.Survived < 0 || surv.Survived > surv.Paths {
		t.Fatalf("生存计数越界：%d/%d", surv.Survived, surv.Paths)
	}

	// 手工复核：按同一判定式重算，必须与评估器一致。
	manual := 0
	for _, path := range res.Samples {
		if maxDrawdownOf(path) <= surv.MaxDrawdownLimit && cumulativeReturn(path) >= surv.RuinReturn {
			manual++
		}
	}
	if manual != surv.Survived {
		t.Fatalf("生存数手算 = %d, 评估器 = %d（判定式不一致）", manual, surv.Survived)
	}

	v2WriteOrCompare(t, "E-V14-2", "survival.md", renderSurvival(res, surv))
	v2WriteOrCompare(t, "E-V14-2", "metrics.json", v2Metrics(t, map[string]any{
		"eid":                "E-V14-2",
		"caliber":            surv.Caliber,
		"bootstrap_caliber":  res.Caliber,
		"method":             res.Method,
		"block_length":       res.BlockLength,
		"source_samples":     res.SourceSamples,
		"paths":              surv.Paths,
		"survived":           surv.Survived,
		"rate":               surv.Rate,
		"max_drawdown_limit": surv.MaxDrawdownLimit,
		"ruin_return":        surv.RuinReturn,
		"median_drawdown":    surv.MedianDrawdown,
		"p95_drawdown":       surv.P95Drawdown,
		"median_terminal":    surv.MedianTerminal,
	}))
}

func renderSurvival(res BootstrapResult, surv SurvivalResult) string {
	var b strings.Builder
	b.WriteString("# E-V14-2 · 数千路径生存率（Block Bootstrap）\n\n")
	b.WriteString("- 生成方式：`go test ./internal/analysis/stress -run TestSurvivalEvidence -count=1 -v` 的真实计算结果。\n")
	b.WriteString("- 判定式（口径 `" + surv.Caliber + "`）：生存 ⇔ 路径最大回撤 ≤ " + v2Num(surv.MaxDrawdownLimit*100) +
		"% 且期末累计收益 ≥ " + v2Num(surv.RuinReturn*100) + "%。\n")
	b.WriteString("- 源序列：`calibrationSource` 标定夹具（**非真实市场数据**，本仓不抓数），" +
		v2Int(res.SourceSamples) + " 期；方法 `" + res.Method + "`，块长 " + v2Int(res.BlockLength) + "，seed " +
		strconv.FormatUint(res.Seed, 10) + "。\n\n")
	b.WriteString("## 1. 生存率\n\n")
	b.WriteString("| 项 | 实测 |\n|---|---|\n")
	b.WriteString("| 路径数 | " + v2Int(surv.Paths) + " |\n")
	b.WriteString("| 生存路径数 | " + v2Int(surv.Survived) + " |\n")
	b.WriteString("| 生存率 | " + v2Num(surv.Rate) + " |\n")
	b.WriteString("| 不可评估路径 | " + v2Int(surv.UnavailablePaths) + " |\n\n")
	b.WriteString("## 2. 路径分布摘要\n\n")
	b.WriteString("| 项 | 实测 |\n|---|---|\n")
	b.WriteString("| 回撤中位 | " + v2Num(surv.MedianDrawdown) + " |\n")
	b.WriteString("| 回撤 P95 | " + v2Num(surv.P95Drawdown) + " |\n")
	b.WriteString("| 期末收益中位 | " + v2Num(surv.MedianTerminal) + " |\n")
	b.WriteString("| 期末收益均值 | " + v2Num(res.Terminal.Mean) + " |\n")
	b.WriteString("| 期末收益 P05 | " + v2Num(res.Terminal.P05) + " |\n")
	b.WriteString("| 期末收益 P95 | " + v2Num(res.Terminal.P95) + " |\n\n")
	b.WriteString("## 3. 复核方式\n\n")
	b.WriteString("- 用例内按同一判定式对 5000 条路径**手工重算**生存数，与评估器结果逐条比对（不一致即红）。\n")
	b.WriteString("- 源序列为标定夹具：本文件只证明生成与判定链路可跑、可复现，**不**对真实标的的生存率下结论；" +
		"真实数据复验需 data 服务供数（本仓不抓数，见 AGENTS.md §3）。\n")
	return b.String()
}
