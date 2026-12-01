package analysis

// E-V06-2 校准逻辑的单元判据：只验「取数身份闸 + kit 对拍 + 三问渲染」，
// 真实数据链路由 `internal/upstream` 的夹具用例负责。

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/ruoxizhnya/tellurion-kit/statistics/process"
)

// syntheticCalibrationBars 生成一段平稳（均值回归）的确定性收盘价序列。
// 它只用于单测，不是真实市场数据（真实数据见 testdata/calibration 与 E-V06-2 报告）。
func syntheticCalibrationBars(n int) []CalibrationBar {
	bars := make([]CalibrationBar, 0, n)
	price := 100.0
	day := time.Date(2023, 1, 2, 0, 0, 0, 0, time.UTC)
	for i := 0; i < n; i++ {
		price = 100 + 0.95*(price-100) + 0.8*math.Sin(float64(i)*0.7)
		date := day.AddDate(0, 0, i)
		bars = append(bars, CalibrationBar{Date: date, Close: price, VisibleAt: date.Add(7 * time.Hour)})
	}
	return bars
}

// calibrationDatasetForTest 组一份身份齐全的快照。
func calibrationDatasetForTest(bars map[string][]CalibrationBar, universe []string) CalibrationDataset {
	return CalibrationDataset{
		SnapshotHash:          "test-hash",
		DataVersion:           "1d:2023-12-29+n=100#c=0123456789abcdef",
		DataVersionRegistered: true,
		AsOf:                  time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC),
		ResolvedAt:            time.Date(2024, 1, 3, 8, 0, 0, 0, time.UTC),
		PITEligible:           true,
		Universe:              universe,
		Frequency:             "1d",
		AdjustmentBasis:       "qfq",
		Sampling:              CalibrationSampling{Rows: 120, Symbols: len(universe), Digest: "digest"},
		Source:                "export",
		ExportID:              "export-id",
		ExportSHA256:          strings.Repeat("a", 64),
		Bars:                  bars,
	}
}

// TestCalibrateProcessesMatchesKit 钉住「参数只来自 kit」：同输入必须与直接调用
// kit 的结果逐字段相等；本仓另写估计器会立刻红。
func TestCalibrateProcessesMatchesKit(t *testing.T) {
	bars := syntheticCalibrationBars(200)
	ds := calibrationDatasetForTest(map[string][]CalibrationBar{"600519.SH": bars}, []string{"600519.SH"})

	result, err := CalibrateProcesses(ds)
	if err != nil {
		t.Fatalf("校准不该失败：%v", err)
	}
	if len(result.Symbols) != 1 || result.Symbols[0].GBM == nil || result.Symbols[0].OU == nil {
		t.Fatalf("应产出 GBM 与 OU 两组参数：%+v", result.Symbols)
	}

	prices := make([]float64, 0, len(bars))
	for _, bar := range bars {
		prices = append(prices, bar.Close)
	}
	wantGBM, err := process.FitGBM(prices, calibrationDt)
	if err != nil {
		t.Fatalf("kit FitGBM 失败：%v", err)
	}
	wantOU, err := process.FitOU(prices, calibrationDt)
	if err != nil {
		t.Fatalf("kit FitOU 失败：%v", err)
	}

	gotGBM := result.Symbols[0].GBM.Fit
	if gotGBM.Drift != wantGBM.Drift || gotGBM.Volatility != wantGBM.Volatility || gotGBM.SampleSize != wantGBM.SampleSize {
		t.Fatalf("GBM 参数与 kit 不一致：got %+v want %+v", gotGBM, wantGBM)
	}
	gotOU := result.Symbols[0].OU.Fit
	if gotOU.MeanReversion != wantOU.MeanReversion || gotOU.LongRunMean != wantOU.LongRunMean || gotOU.Volatility != wantOU.Volatility {
		t.Fatalf("OU 参数与 kit 不一致：got %+v want %+v", gotOU, wantOU)
	}
	if result.Symbols[0].Observations != len(prices) {
		t.Fatalf("有效行数 = %d，want %d", result.Symbols[0].Observations, len(prices))
	}
}

// TestCalibrateProcessesSkipsAbsentSymbolWithoutZeroFill 钉住「缺 symbol 不补零」：
// 票池里有、正文里没有的 symbol 只记「窗口内无行」，不得产出 0 收益序列。
func TestCalibrateProcessesSkipsAbsentSymbolWithoutZeroFill(t *testing.T) {
	bars := syntheticCalibrationBars(160)
	ds := calibrationDatasetForTest(
		map[string][]CalibrationBar{"600519.SH": bars},
		[]string{"000001.SZ", "600519.SH"},
	)

	result, err := CalibrateProcesses(ds)
	if err != nil {
		t.Fatalf("校准不该失败：%v", err)
	}
	if len(result.Symbols) != 2 {
		t.Fatalf("票池 2 只，结果应是 2 条：%+v", result.Symbols)
	}
	var missing *SymbolCalibration
	for i := range result.Symbols {
		if result.Symbols[i].Symbol == "000001.SZ" {
			missing = &result.Symbols[i]
		}
	}
	if missing == nil {
		t.Fatal("缺行的 symbol 没出现在结果里")
	}
	if missing.Observations != 0 || missing.GBM != nil || missing.OU != nil {
		t.Fatalf("缺 symbol 不得产出参数或零序列：%+v", *missing)
	}
	if !strings.Contains(missing.SkipReason, "不补零") {
		t.Fatalf("跳过原因必须点名「不补零」：%q", missing.SkipReason)
	}
}

// TestCalibrateProcessesMarksUnidentifiable 钉住 kit 的不可识别判定不被吞掉：
// 常数序列不产参数，原因里点名模型与 kit 错误。
func TestCalibrateProcessesMarksUnidentifiable(t *testing.T) {
	flat := make([]CalibrationBar, 0, 120)
	day := time.Date(2023, 1, 2, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 120; i++ {
		date := day.AddDate(0, 0, i)
		flat = append(flat, CalibrationBar{Date: date, Close: 100, VisibleAt: date.Add(7 * time.Hour)})
	}
	ds := calibrationDatasetForTest(map[string][]CalibrationBar{
		"FLAT":   flat,
		"NORMAL": syntheticCalibrationBars(160),
	}, []string{"FLAT", "NORMAL"})

	result, err := CalibrateProcesses(ds)
	if err != nil {
		t.Fatalf("有一只可校准就应出结果：%v", err)
	}
	for _, entry := range result.Symbols {
		if entry.Symbol != "FLAT" {
			continue
		}
		if entry.GBM != nil || entry.OU != nil {
			t.Fatalf("常数序列不得产出参数：%+v", entry)
		}
		if !strings.Contains(entry.SkipReason, "不可识别") {
			t.Fatalf("跳过原因必须点名不可识别：%q", entry.SkipReason)
		}
	}
}

// TestCalibrateProcessesRejectsUnregisteredDataVersion 钉住身份闸：未登记版本
// 不得复用、不得进校准。
func TestCalibrateProcessesRejectsUnregisteredDataVersion(t *testing.T) {
	ds := calibrationDatasetForTest(map[string][]CalibrationBar{"600519.SH": syntheticCalibrationBars(160)}, []string{"600519.SH"})
	ds.DataVersionRegistered = false
	if _, err := CalibrateProcesses(ds); !errors.Is(err, ErrDatasetIdentityUnregistered) {
		t.Fatalf("未登记 data_version 必须拒绝：%v", err)
	}
}

// TestCalibrateProcessesRejectsMissingIdentity 钉住「无身份不得声称校准过」。
func TestCalibrateProcessesRejectsMissingIdentity(t *testing.T) {
	ds := calibrationDatasetForTest(map[string][]CalibrationBar{"600519.SH": syntheticCalibrationBars(160)}, []string{"600519.SH"})
	ds.SnapshotHash = ""
	_, err := CalibrateProcesses(ds)
	var incomplete *IncompleteError
	if !errors.As(err, &incomplete) || incomplete.Missing != "dataset_snapshot_hash" {
		t.Fatalf("缺身份必须点名 dataset_snapshot_hash：%v", err)
	}
}

// TestCalibrationReportAnswersThreeQuestions 钉住报告的三问都可判定。
func TestCalibrationReportAnswersThreeQuestions(t *testing.T) {
	ds := calibrationDatasetForTest(map[string][]CalibrationBar{"600519.SH": syntheticCalibrationBars(200)}, []string{"600519.SH"})
	result, err := CalibrateProcesses(ds)
	if err != nil {
		t.Fatalf("校准不该失败：%v", err)
	}
	report := RenderCalibrationReport(result, CalibrationProvenance{Stack: "独立 data 实例", Database: "test-db"})
	for _, want := range []string{"哪一版", "何时可见", "能否重放", "test-hash", ds.DataVersion, "可重放", "export-id"} {
		if !strings.Contains(report, want) {
			t.Fatalf("报告缺 %q：\n%s", want, report)
		}
	}
	for _, want := range []string{"实测", "生成方式"} {
		if !strings.Contains(report, want) {
			t.Fatalf("统计类证据报告必须含 %q", want)
		}
	}
}

// TestCalibrationReportUnanswerableWithoutResolvedAt 钉住「回答不了就写不可回答」。
func TestCalibrationReportUnanswerableWithoutResolvedAt(t *testing.T) {
	ds := calibrationDatasetForTest(map[string][]CalibrationBar{"600519.SH": syntheticCalibrationBars(200)}, []string{"600519.SH"})
	ds.ResolvedAt = time.Time{}
	result, err := CalibrateProcesses(ds)
	if err != nil {
		t.Fatalf("校准不该失败：%v", err)
	}
	report := RenderCalibrationReport(result, CalibrationProvenance{})
	if !strings.Contains(report, "不可回答") || !strings.Contains(report, "resolved_at") {
		t.Fatalf("缺 resolved_at 时必须写「不可回答」并点名缺什么：\n%s", report)
	}
}

// TestCalibrationReportNeverClaimsReplayForUnregisteredVersion 钉住重放口径：
// 未登记版本只能写「不可重放」。
func TestCalibrationReportNeverClaimsReplayForUnregisteredVersion(t *testing.T) {
	ds := calibrationDatasetForTest(map[string][]CalibrationBar{"600519.SH": syntheticCalibrationBars(200)}, []string{"600519.SH"})
	ds.DataVersionRegistered = false
	report := RenderCalibrationReport(ProcessCalibration{Dataset: ds}, CalibrationProvenance{})
	if !strings.Contains(report, "不可重放") || strings.Contains(report, "可重放：") {
		t.Fatalf("未登记版本不得声称可重放：\n%s", report)
	}
}

// TestCalibrationReportDeclaresBenchmarkBoundary 钉住 benchmark 语义不冒充收益序列。
func TestCalibrationReportDeclaresBenchmarkBoundary(t *testing.T) {
	ds := calibrationDatasetForTest(map[string][]CalibrationBar{"600519.SH": syntheticCalibrationBars(200)}, []string{"600519.SH"})
	result, err := CalibrateProcesses(ds)
	if err != nil {
		t.Fatalf("校准不该失败：%v", err)
	}
	report := RenderCalibrationReport(result, CalibrationProvenance{})
	if !strings.Contains(report, "BenchmarkReader") || !strings.Contains(report, "benchmark 语义") {
		t.Fatalf("报告必须声明 BenchmarkReader 的语义边界：\n%s", report)
	}
}

// TestCalibrationReportMarksUncoveredProcesses 钉住 Hawkes / HMM 的「未覆盖」。
func TestCalibrationReportMarksUncoveredProcesses(t *testing.T) {
	ds := calibrationDatasetForTest(map[string][]CalibrationBar{"600519.SH": syntheticCalibrationBars(200)}, []string{"600519.SH"})
	result, err := CalibrateProcesses(ds)
	if err != nil {
		t.Fatalf("校准不该失败：%v", err)
	}
	report := RenderCalibrationReport(result, CalibrationProvenance{})
	for _, want := range []string{"Hawkes", "HMM", "未覆盖"} {
		if !strings.Contains(report, want) {
			t.Fatalf("报告缺 %q", want)
		}
	}
}

// TestCalibrationValidationRejectsIncompleteIdentity 覆盖身份闸的每个缺失分支。
func TestCalibrationValidationRejectsIncompleteIdentity(t *testing.T) {
	base := calibrationDatasetForTest(map[string][]CalibrationBar{"600519.SH": syntheticCalibrationBars(60)}, []string{"600519.SH"})

	cases := []struct {
		name     string
		mutate   func(*CalibrationDataset)
		missing  string
		sentinel error
	}{
		{name: "缺 data_version", mutate: func(ds *CalibrationDataset) { ds.DataVersion = "" }, missing: "data_version"},
		{name: "缺 as_of", mutate: func(ds *CalibrationDataset) { ds.AsOf = time.Time{} }, missing: "as_of"},
		{name: "非 PIT", mutate: func(ds *CalibrationDataset) { ds.PITEligible = false }, sentinel: ErrDatasetNotPITEligible},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ds := base
			tc.mutate(&ds)
			_, err := CalibrateProcesses(ds)
			if tc.sentinel != nil {
				if !errors.Is(err, tc.sentinel) {
					t.Fatalf("want %v, got %v", tc.sentinel, err)
				}
				return
			}
			var incomplete *IncompleteError
			if !errors.As(err, &incomplete) || incomplete.Missing != tc.missing {
				t.Fatalf("want IncompleteError(%s), got %v", tc.missing, err)
			}
		})
	}
}

// TestCalibrationReportRendersUnanswerableVersion 覆盖「缺版本事实」的三问分支。
func TestCalibrationReportRendersUnanswerableVersion(t *testing.T) {
	ds := calibrationDatasetForTest(map[string][]CalibrationBar{"600519.SH": syntheticCalibrationBars(60)}, []string{"600519.SH"})
	ds.SnapshotHash = ""
	report := RenderCalibrationReport(ProcessCalibration{Dataset: ds}, CalibrationProvenance{})
	if !strings.Contains(report, "不可回答") || !strings.Contains(report, "dataset_snapshot_hash") {
		t.Fatalf("缺 hash 时必须写不可回答并点名缺什么：\n%s", report)
	}

	ds = calibrationDatasetForTest(map[string][]CalibrationBar{"600519.SH": syntheticCalibrationBars(60)}, []string{"600519.SH"})
	ds.DataVersion = ""
	report = RenderCalibrationReport(ProcessCalibration{Dataset: ds}, CalibrationProvenance{})
	if !strings.Contains(report, "不可回答") || !strings.Contains(report, "data_version") {
		t.Fatalf("缺 data_version 时必须写不可回答：\n%s", report)
	}
}

// TestCalibrationHelpersEdgeCases 覆盖诊断/原因的边界分支（不丢信息、不 panic）。
func TestCalibrationHelpersEdgeCases(t *testing.T) {
	if got := diagnoseLabel(process.Diagnostics{Usable: false}, "不可用"); got != "不可用" {
		t.Fatalf("无原因时应返回占位文本，got %q", got)
	}
	if got := diagnoseLabel(process.Diagnostics{Usable: false, Reasons: []string{"x"}}, "不可用"); !strings.Contains(got, "x") {
		t.Fatalf("原因应保留，got %q", got)
	}
	if got := fallback("", "缺"); got != "缺" {
		t.Fatalf("空值应回落占位文本，got %q", got)
	}
	if got := fallback("1d", "缺"); got != "1d" {
		t.Fatalf("非空值应原样返回，got %q", got)
	}
	if got := appendReason("", "GBM", fmt.Errorf("%w: x", process.ErrInvalidInput)); !strings.Contains(got, "入参无效") {
		t.Fatalf("入参错误应被点名，got %q", got)
	}
	if got := appendReason("", "GBM", fmt.Errorf("%w: x", process.ErrInsufficientData)); !strings.Contains(got, "样本不足") {
		t.Fatalf("样本不足应被点名，got %q", got)
	}
	if got := appendReason("已有一条", "OU", errors.New("boom")); !strings.Contains(got, "已有一条；OU 拟合失败") {
		t.Fatalf("既有原因应保留并追加，got %q", got)
	}
	if got := diagnoseLabel(process.Diagnostics{Usable: true}, "不可用"); got != "可用" {
		t.Fatalf("可用时应返回可用，got %q", got)
	}
}

// TestCalibrateProcessesDerivesUniverseAndRejectsAllUnusable 覆盖票池缺省与全员不可用。
func TestCalibrateProcessesDerivesUniverseAndRejectsAllUnusable(t *testing.T) {
	flat := make([]CalibrationBar, 0, 120)
	day := time.Date(2023, 1, 2, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 120; i++ {
		date := day.AddDate(0, 0, i)
		flat = append(flat, CalibrationBar{Date: date, Close: 100, VisibleAt: date.Add(7 * time.Hour)})
	}
	ds := calibrationDatasetForTest(map[string][]CalibrationBar{"FLAT": flat}, nil)
	_, err := CalibrateProcesses(ds)
	var incomplete *IncompleteError
	if !errors.As(err, &incomplete) || incomplete.Missing != "calibratable_series" {
		t.Fatalf("全员不可用必须点名 calibratable_series：%v", err)
	}
}

// TestCalibrateProcessesCountsInvalidRows 覆盖零价 / 非有限值的剔除与计数。
func TestCalibrateProcessesCountsInvalidRows(t *testing.T) {
	bars := syntheticCalibrationBars(60)
	bars[3].Close = 0
	bars[5].Close = math.NaN()
	ds := calibrationDatasetForTest(map[string][]CalibrationBar{"600519.SH": bars}, []string{"600519.SH"})
	result, err := CalibrateProcesses(ds)
	if err != nil {
		t.Fatalf("校准不该失败：%v", err)
	}
	entry := result.Symbols[0]
	if entry.InvalidRows != 2 || entry.Observations != 58 {
		t.Fatalf("无效行应剔除并计数：%+v", entry)
	}
}

// TestCalibrateReportHandlesSnapshotSourceAndMissingAsOf 覆盖「进程内快照」重放分支
// 与缺 as_of 的「不可回答」分支。
func TestCalibrateReportHandlesSnapshotSourceAndMissingAsOf(t *testing.T) {
	ds := calibrationDatasetForTest(map[string][]CalibrationBar{"600519.SH": syntheticCalibrationBars(60)}, []string{"600519.SH"})
	ds.Source = "snapshot"
	report := RenderCalibrationReport(ProcessCalibration{Dataset: ds}, CalibrationProvenance{})
	if !strings.Contains(report, "进程内快照") {
		t.Fatalf("快照来源应写明跨重启走 export：\n%s", report)
	}

	ds.AsOf = time.Time{}
	report = RenderCalibrationReport(ProcessCalibration{Dataset: ds}, CalibrationProvenance{})
	if !strings.Contains(report, "不可回答") || !strings.Contains(report, "as_of") {
		t.Fatalf("缺 as_of 时必须写「不可回答」：\n%s", report)
	}
}
