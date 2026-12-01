package analysis

// I-V27.P5/P6（E-V27-3）的判据用例：
//   - 差异必须把「折窗口变了」与「折结果变了」分开；
//   - rolling 复用旧折后必须与全量重算逐折一致，不一致点名折与字段；
//   - 追加计划改动旧折前缀 ⇒ 拒绝复用（不许静默拿旧折冒充新口径）。

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// wfaAppendFoldSpec 是「只追加一段数据」的计划：前 6 折与夹具完全一致，新增 fold 6。
func wfaAppendFoldSpec() WFARunSpec {
	spec := wfaFixtureSpec()
	dates := wfaFixtureDates()
	hash := wfaFixtureSnapshotHash(6)
	spec.Folds = append(spec.Folds, WFAFoldPlan{
		Index:  6,
		Train:  WFAInterval{Start: dates[360], End: dates[459]},
		Test:   WFAInterval{Start: dates[460], End: dates[499]},
		Params: map[string]float64{"lookback": 29},
		Snapshot: WFASnapshot{
			DatasetSnapshotHash:   hash,
			DataVersion:           "1d:2026-11-30+n=246#c=" + hash[:16],
			DataVersionRegistered: true,
			AsOf:                  "2026-12-01T00:00:00Z",
		},
	})
	return spec
}

// wfaChangedSpec 造「有变化」的本次计划：
//   - fold 1：测试窗后移 1 天且参数也变（窗口变化优先分类，但参数变化照记）；
//   - fold 2：同窗口，参数 lookback 13→25（结果变了）；
//   - fold 3：同窗口同参数，数据身份变了（指标不变）；
//   - fold 6：新增。
func wfaChangedSpec(t *testing.T) WFARunSpec {
	t.Helper()
	spec := wfaAppendFoldSpec()
	dates := wfaFixtureDates()
	index := wfaDateIndexMap(dates)
	start := index[spec.Folds[1].Test.Start] + 1
	end := index[spec.Folds[1].Test.End] + 1
	spec.Folds[1].Test = WFAInterval{Start: dates[start], End: dates[end]}
	spec.Folds[1].Params = map[string]float64{"lookback": 7}

	spec.Folds[2].Params = map[string]float64{"lookback": 25}
	// fold 0：同窗口，参数变小（用于验证「好在哪」也能被点名）。
	spec.Folds[0].Params = map[string]float64{"lookback": 3}

	hash := wfaFixtureSnapshotHash(99)
	spec.Folds[3].Snapshot = WFASnapshot{
		DatasetSnapshotHash:   hash,
		DataVersion:           "1d:2026-12-01+n=256#c=" + hash[:16],
		DataVersionRegistered: true,
		AsOf:                  "2026-12-01T00:00:00Z",
	}
	return spec
}

func wfaDateIndexMap(dates []string) map[string]int {
	out := make(map[string]int, len(dates))
	for i, date := range dates {
		out[date] = i
	}
	return out
}

// wfaDriftRunner 包装夹具执行器，对指定折的 Sharpe 加一个固定偏移：
// 模拟「旧折是上一版代码算的」——新旧两次运行各自内部都成立，但结果不一致。
type wfaDriftRunner struct {
	inner *wfaFixtureRunner
	fold  int
	delta float64
}

func (d *wfaDriftRunner) RunFold(ctx context.Context, req WFAFoldRequest) (WFAFoldOutcome, error) {
	outcome, err := d.inner.RunFold(ctx, req)
	if err != nil || req.FoldIndex != d.fold || outcome.Metrics == nil {
		return outcome, err
	}
	metrics := *outcome.Metrics
	metrics.SharpeRatio += d.delta
	outcome.Metrics = &metrics
	return outcome, nil
}

func wfaRun(t *testing.T, spec WFARunSpec, runner WFAFoldRunner) WFARun {
	t.Helper()
	run, err := RunWFARecords(context.Background(), spec, runner)
	if err != nil {
		t.Fatalf("运行失败：%v", err)
	}
	return run
}

// TestWFADiffClassifiesWindowFromResult 是核心判据：窗口变化与结果变化不许混为一类。
func TestWFADiffClassifiesWindowFromResult(t *testing.T) {
	previous := wfaValidRun(t)
	current := wfaRun(t, wfaChangedSpec(t), newWFAFixtureRunner())

	diff, err := DiffWFARuns(previous, current, DefaultWFADiffSharpeThreshold)
	if err != nil {
		t.Fatalf("DiffWFARuns: %v", err)
	}
	byFold := map[int]WFAFoldDiff{}
	for _, entry := range diff.Folds {
		byFold[entry.Fold] = entry
	}

	window := byFold[1]
	if window.Kind != WFAFoldWindowChanged {
		t.Fatalf("fold 1 应判 window_changed，实际 %s", window.Kind)
	}
	if !window.ParamsChanged {
		t.Fatal("fold 1 同时改了参数：窗口分类之下也必须记录参数变化")
	}
	if !containsInt(diff.WindowChanged, 1) || containsInt(diff.ResultChanged, 1) {
		t.Fatalf("fold 1 只能出现在 window_changed 里：%+v", diff)
	}

	params := byFold[2]
	if params.Kind != WFAFoldResultChanged || !params.ParamsChanged || !params.MetricsChanged {
		t.Fatalf("fold 2 应判 result_changed（参数+指标），实际 %+v", params)
	}
	if containsInt(diff.WindowChanged, 2) {
		t.Fatal("fold 2 窗口没变，不应进 window_changed")
	}

	snapshot := byFold[3]
	if snapshot.Kind != WFAFoldResultChanged || !snapshot.SnapshotChanged {
		t.Fatalf("fold 3 应判 result_changed（数据身份），实际 %+v", snapshot)
	}
	if snapshot.MetricsChanged {
		t.Fatal("fold 3 指标没变：身份变了不等于指标变了，两者要分开报")
	}

	if byFold[0].Kind != WFAFoldResultChanged || !byFold[0].ParamsChanged {
		t.Fatalf("fold 0 应判 result_changed（参数改了），实际 %+v", byFold[0])
	}
	if byFold[4].Kind != WFAFoldUnchanged || byFold[5].Kind != WFAFoldUnchanged {
		t.Fatalf("未变折被误判：%+v / %+v", byFold[4], byFold[5])
	}
	if !containsInt(diff.Added, 6) || byFold[6].Kind != WFAFoldAdded {
		t.Fatal("fold 6 应按 added 记录")
	}
	if !containsInt(diff.Improved, 0) {
		t.Fatalf("fold 0 的 Sharpe 提升应进「好在哪」：%+v", diff.Improved)
	}
	if !containsInt(diff.Regressed, 2) {
		t.Fatalf("fold 2 的 Sharpe 下降应进「差在哪」：%+v", diff.Regressed)
	}

	// 窗口变了不进可比集合：fold 1 即使指标不同也不能算「好/差」。
	if diff.ComparableFolds != 3 {
		t.Fatalf("可比折应为 3（fold 0/2/3），实际 %d", diff.ComparableFolds)
	}
	if containsInt(diff.Improved, 1) || containsInt(diff.Regressed, 1) {
		t.Fatal("窗口变了的折不得进入「好在哪 / 差在哪」")
	}
	// 可疑阈值必须与逐折 |ΔSharpe| 自洽。
	for _, entry := range diff.Folds {
		want := entry.Kind != WFAFoldWindowChanged && entry.HasSharpeBefore && entry.HasSharpeAfter &&
			wfaAbsFloat(entry.SharpeDelta) > diff.Threshold
		if entry.Suspicious != want {
			t.Fatalf("fold %d 可疑标记不一致：%t vs %t", entry.Fold, entry.Suspicious, want)
		}
	}
}

// TestWFADiffDetectsRemovedFold：本次少一折必须按 removed 点名，不能静默消失。
func TestWFADiffDetectsRemovedFold(t *testing.T) {
	previous := wfaValidRun(t)
	short := wfaFixtureSpec()
	short.Folds = short.Folds[:5]
	current := wfaRun(t, short, newWFAFixtureRunner())

	diff, err := DiffWFARuns(previous, current, DefaultWFADiffSharpeThreshold)
	if err != nil {
		t.Fatalf("DiffWFARuns: %v", err)
	}
	if !containsInt(diff.Removed, 5) {
		t.Fatalf("fold 5 应记为 removed：%+v", diff.Removed)
	}
	if diff.Removed[0] != 5 {
		t.Fatalf("removed 折号不符：%v", diff.Removed)
	}
}

// TestWFARollingRecomputeMatchesFull 正控：追加折后，rolling 复用旧折 + 只跑新折，
// 与全量重算逐折 hash 完全一致。
func TestWFARollingRecomputeMatchesFull(t *testing.T) {
	previous := wfaValidRun(t)
	extended := wfaAppendFoldSpec()
	full := wfaRun(t, extended, newWFAFixtureRunner())
	rolling, err := RollForwardWFARecords(context.Background(), previous, extended, newWFAFixtureRunner())
	if err != nil {
		t.Fatalf("RollForwardWFARecords: %v", err)
	}
	if err := VerifyRollingRecompute(full, rolling); err != nil {
		t.Fatalf("rolling 与全量重算不一致：%v", err)
	}
	if len(rolling.Records) != 7 || rolling.Summary.Folds != 7 {
		t.Fatalf("追加后应有 7 折，实际 %d / %d", len(rolling.Records), rolling.Summary.Folds)
	}
	// 旧折必须原样复用（逐折 hash 与上一次相同），不是重跑后「碰巧一样」。
	for i := range previous.Records {
		if rolling.Records[i].Hash != previous.Records[i].Hash {
			t.Fatalf("fold %d 没有复用旧记录：%s != %s", i, rolling.Records[i].Hash, previous.Records[i].Hash)
		}
	}
	if rolling.Records[6].Hash != full.Records[6].Hash {
		t.Fatal("新增折与全量重算不一致")
	}
}

// TestWFARollingRecomputeMismatchNamesFoldAndField：旧折是旧版本算的 ⇒ 必须点名折与字段。
func TestWFARollingRecomputeMismatchNamesFoldAndField(t *testing.T) {
	stale := wfaRun(t, wfaFixtureSpec(), &wfaDriftRunner{inner: newWFAFixtureRunner(), fold: 2, delta: 0.5})
	extended := wfaAppendFoldSpec()
	rolling, err := RollForwardWFARecords(context.Background(), stale, extended, newWFAFixtureRunner())
	if err != nil {
		t.Fatalf("RollForwardWFARecords: %v", err)
	}
	full := wfaRun(t, extended, newWFAFixtureRunner())

	err = VerifyRollingRecompute(full, rolling)
	if err == nil {
		t.Fatal("旧折 Sharpe 偏移 0.5 仍判一致：rolling 一致性判据是空的")
	}
	if !errors.Is(err, ErrWFARollingRecompute) {
		t.Fatalf("错误类型不符：%v", err)
	}
	for _, want := range []string{"fold 2", "metrics.sharpe_ratio"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("错误没有点名 %q：%v", want, err)
		}
	}
}

// TestWFARollingRecomputeRejectsChangedPrefix：追加计划改动旧折（窗口 / 参数）⇒ 拒绝复用。
func TestWFARollingRecomputeRejectsChangedPrefix(t *testing.T) {
	previous := wfaValidRun(t)

	t.Run("窗口变了", func(t *testing.T) {
		spec := wfaAppendFoldSpec()
		dates := wfaFixtureDates()
		index := wfaDateIndexMap(dates)
		start := index[spec.Folds[0].Test.Start] + 1
		spec.Folds[0].Test = WFAInterval{Start: dates[start], End: spec.Folds[0].Test.End}
		_, err := RollForwardWFARecords(context.Background(), previous, spec, newWFAFixtureRunner())
		if err == nil || !errors.Is(err, ErrWFARollingPrefixChanged) {
			t.Fatalf("窗口变了却允许复用旧折：%v", err)
		}
		if !strings.Contains(err.Error(), "test.start") {
			t.Fatalf("错误未点名窗口字段：%v", err)
		}
	})

	t.Run("参数变了", func(t *testing.T) {
		spec := wfaAppendFoldSpec()
		spec.Folds[3].Params = map[string]float64{"lookback": 11}
		_, err := RollForwardWFARecords(context.Background(), previous, spec, newWFAFixtureRunner())
		if err == nil || !errors.Is(err, ErrWFARollingPrefixChanged) {
			t.Fatalf("参数变了却允许复用旧折：%v", err)
		}
		if !strings.Contains(err.Error(), "params.lookback") {
			t.Fatalf("错误未点名参数字段：%v", err)
		}
	})

	t.Run("没有新折", func(t *testing.T) {
		if _, err := RollForwardWFARecords(context.Background(), previous, wfaFixtureSpec(), newWFAFixtureRunner()); err == nil {
			t.Fatal("没有新折仍产出 rolling 运行")
		}
	})
}

// TestWFASummaryOOSDistribution：汇总只从逐折记录重算，区间与分布自洽。
func TestWFASummaryOOSDistribution(t *testing.T) {
	run := wfaValidRun(t)
	summary, err := SummarizeWFARun(run)
	if err != nil {
		t.Fatalf("SummarizeWFARun: %v", err)
	}
	if summary.Completed != 4 || summary.Unusable != 2 || summary.Folds != 6 {
		t.Fatalf("折数不符：%+v", summary)
	}
	if summary.Trades != run.Summary.Trades || summary.Trades == 0 {
		t.Fatalf("交易数不符：%d vs %d", summary.Trades, run.Summary.Trades)
	}
	if summary.MinSharpe > summary.MeanSharpe || summary.MeanSharpe > summary.MaxSharpe {
		t.Fatalf("分布不自洽：min=%f mean=%f max=%f", summary.MinSharpe, summary.MeanSharpe, summary.MaxSharpe)
	}
	if summary.MedianSharpe < summary.MinSharpe || summary.MedianSharpe > summary.MaxSharpe {
		t.Fatalf("中位数不在 [min,max] 内：%+v", summary)
	}
	if summary.CIUnavailable || summary.CILow > summary.MeanSharpe || summary.MeanSharpe > summary.CIHigh {
		t.Fatalf("CI 不含均值：%+v", summary)
	}
	if len(summary.UnusableFolds) != 2 {
		t.Fatalf("失效折应点名 2 个：%+v", summary.UnusableFolds)
	}
	// 夹具每折 lookback 不同 ⇒ 从第二折起都应算参数漂移。
	if len(summary.ParamDriftFolds) != 3 || summary.DistinctParamSets != 4 {
		t.Fatalf("参数漂移不符：drift=%v distinct=%d", summary.ParamDriftFolds, summary.DistinctParamSets)
	}
}

// TestWFASummaryNeedsCompletedFold：全不可用的运行没有 OOS 分布，汇总必须失败。
func TestWFASummaryNeedsCompletedFold(t *testing.T) {
	spec := wfaFixtureSpec()
	spec.Folds = spec.Folds[:1]
	spec.Folds[0].Snapshot.DataVersionRegistered = false
	run := wfaRun(t, spec, newWFAFixtureRunner())
	_, err := SummarizeWFARun(run)
	if err == nil {
		t.Fatal("没有完成折仍产出了 OOS 汇总")
	}
	var incomplete *IncompleteError
	if !errors.As(err, &incomplete) || incomplete.Missing != "completed_folds" {
		t.Fatalf("错误类型不符：%v", err)
	}
}

func containsInt(values []int, want int) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func wfaAbsFloat(value float64) float64 {
	if value < 0 {
		return -value
	}
	return value
}
