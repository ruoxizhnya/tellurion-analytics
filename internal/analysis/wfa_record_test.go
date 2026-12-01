package analysis

// I-V27.P4（E-V27-2 analytics 腿）的判据用例。
//
// 要证明的不是「有一份逐折表格」，而是「每一折的记录对应真实发生的那一次运行」：
// 执行器回执它实际收到的请求（区间 / 参数 / 快照 hash），记录层把回执、逐折结果、
// 折叠计划与汇总四层逐项对上；任一处对不上即红，不产报告。

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"
)

const (
	wfaFixtureFolds   = 6
	wfaFixtureDays    = 500
	wfaFixtureMinTest = 20
)

// wfaFixtureDates 造 500 个连续自然日（夹具用，非交易日历；区间闭区间）。
func wfaFixtureDates() []string {
	base := time.Date(2022, 1, 3, 0, 0, 0, 0, time.UTC)
	dates := make([]string, wfaFixtureDays)
	for i := range dates {
		dates[i] = base.AddDate(0, 0, i).Format("2006-01-02")
	}
	return dates
}

// wfaFixturePrices 是确定性价格序列（固定公式、无随机数），只用于验证记录链路。
func wfaFixturePrices() []float64 {
	prices := make([]float64, wfaFixtureDays)
	logPrice := math.Log(100)
	for i := range prices {
		logPrice += 0.0004 + 0.010*math.Sin(float64(i)/9.0) + 0.006*math.Cos(float64(i)/4.0)
		prices[i] = math.Exp(logPrice)
	}
	return prices
}

func wfaFixtureSnapshotHash(fold int) string {
	h, err := hashJSON(fmt.Sprintf("wfa-fixture-fold-%d", fold))
	if err != nil {
		panic(err)
	}
	return h
}

// wfaFixtureSpec 造 6 折：4 折可用，fold 4 身份未登记，fold 5 测试窗样本不足。
func wfaFixtureSpec() WFARunSpec {
	dates := wfaFixtureDates()
	spec := WFARunSpec{RunID: "wfa-fixture-2026-12-01"}
	for i := 0; i < wfaFixtureFolds; i++ {
		trainStart := i * 60
		trainEnd := trainStart + 99
		testStart := trainEnd + 1
		testEnd := testStart + 39
		if i == 5 {
			testEnd = testStart + 9
		}
		hash := wfaFixtureSnapshotHash(i)
		spec.Folds = append(spec.Folds, WFAFoldPlan{
			Index:  i,
			Train:  WFAInterval{Start: dates[trainStart], End: dates[trainEnd]},
			Test:   WFAInterval{Start: dates[testStart], End: dates[testEnd]},
			Params: map[string]float64{"lookback": float64(5 + 4*i)},
			Snapshot: WFASnapshot{
				DatasetSnapshotHash:   hash,
				DataVersion:           fmt.Sprintf("1d:2026-11-30+n=%d#c=%s", 240+i, hash[:16]),
				DataVersionRegistered: i != 4,
				AsOf:                  "2026-12-01T00:00:00Z",
			},
		})
	}
	return spec
}

// wfaFixtureRunner 是夹具执行器：回执它实际收到的请求，并在这条序列上真算指标与交易。
type wfaFixtureRunner struct {
	dates    []string
	prices   []float64
	index    map[string]int
	minTest  int
	received []WFAFoldRequest
	receipts []WFAFoldReceipt

	// tamperTest 模拟「执行器实际跑的是另一个测试窗」：回执与收到的请求不一致。
	tamperTest *WFAInterval
	// omitReceipt 模拟执行器不回执。
	omitReceipt bool
}

func newWFAFixtureRunner() *wfaFixtureRunner {
	dates := wfaFixtureDates()
	index := make(map[string]int, len(dates))
	for i, d := range dates {
		index[d] = i
	}
	return &wfaFixtureRunner{
		dates:   dates,
		prices:  wfaFixturePrices(),
		index:   index,
		minTest: wfaFixtureMinTest,
	}
}

func (f *wfaFixtureRunner) RunFold(_ context.Context, req WFAFoldRequest) (WFAFoldOutcome, error) {
	f.received = append(f.received, req)
	if f.omitReceipt {
		return WFAFoldOutcome{Status: WFAFoldUnusable, Reason: "执行器没有回执（测试夹具）"}, nil
	}
	paramsHash, err := hashJSON(req.Params)
	if err != nil {
		return WFAFoldOutcome{}, err
	}
	receipt := WFAFoldReceipt{
		FoldIndex:           req.FoldIndex,
		Train:               req.Train,
		Test:                req.Test,
		ParamsHash:          paramsHash,
		DatasetSnapshotHash: req.Snapshot.DatasetSnapshotHash,
	}
	if f.tamperTest != nil {
		receipt.Test = *f.tamperTest
	}
	f.receipts = append(f.receipts, receipt)

	if req.Snapshot.DatasetSnapshotHash == "" {
		return WFAFoldOutcome{Receipt: receipt, Status: WFAFoldUnusable,
			Reason: "缺少 dataset_snapshot_hash：无身份不得声称可重放"}, nil
	}
	if !req.Snapshot.DataVersionRegistered {
		return WFAFoldOutcome{Receipt: receipt, Status: WFAFoldUnusable,
			Reason: "身份面 data_version_registered=false：不复用、不产指标"}, nil
	}
	start, ok := f.index[req.Test.Start]
	if !ok {
		return WFAFoldOutcome{}, fmt.Errorf("测试窗起点未在夹具序列中：%s", req.Test.Start)
	}
	end, ok := f.index[req.Test.End]
	if !ok {
		return WFAFoldOutcome{}, fmt.Errorf("测试窗终点未在夹具序列中：%s", req.Test.End)
	}
	if end-start+1 < f.minTest {
		return WFAFoldOutcome{Receipt: receipt, Status: WFAFoldUnusable,
			Reason: fmt.Sprintf("测试窗口有效样本不足（%d < %d）", end-start+1, f.minTest)}, nil
	}
	metrics, trades := f.compute(req.Params, start, end)
	return WFAFoldOutcome{Receipt: receipt, Status: WFAFoldCompleted, Metrics: &metrics, Trades: trades}, nil
}

// compute 在测试窗上跑 lookback 均线多头策略：指标与交易都来自这条真实序列。
func (f *wfaFixtureRunner) compute(params map[string]float64, testStart, testEnd int) (WFAFoldMetrics, []WFATrade) {
	lookback := int(params["lookback"])
	if lookback < 2 {
		lookback = 2
	}
	var daily []float64
	var trades []WFATrade
	equity, peak, maxDD := 1.0, 1.0, 0.0
	inPosition := false
	entry := 0
	for i := testStart; i <= testEnd; i++ {
		if i < lookback {
			continue
		}
		long := f.prices[i] > mean(f.prices[i-lookback:i])
		switch {
		case long && !inPosition:
			inPosition, entry = true, i
		case !long && inPosition:
			trades = append(trades, WFATrade{
				Symbol: "FIXTURE",
				Entry:  f.dates[entry],
				Exit:   f.dates[i],
				PnL:    f.prices[i]/f.prices[entry] - 1,
			})
			inPosition = false
		}
		dailyReturn := 0.0
		if inPosition && i > testStart {
			dailyReturn = f.prices[i]/f.prices[i-1] - 1
		}
		daily = append(daily, dailyReturn)
		equity *= 1 + dailyReturn
		if equity > peak {
			peak = equity
		}
		if dd := equity/peak - 1; dd < maxDD {
			maxDD = dd
		}
	}
	if inPosition {
		trades = append(trades, WFATrade{
			Symbol: "FIXTURE",
			Entry:  f.dates[entry],
			Exit:   f.dates[testEnd],
			PnL:    f.prices[testEnd]/f.prices[entry] - 1,
		})
	}
	sharpe := 0.0
	if sd := sampleStdDev(daily); sd > 0 {
		sharpe = mean(daily) / sd * math.Sqrt(252)
	}
	return WFAFoldMetrics{SharpeRatio: sharpe, TotalReturn: equity - 1, MaxDrawdown: maxDD}, trades
}

// wfaValidRun 返回一份已通过四层比对的有效运行（供篡改用例做基线）。
func wfaValidRun(t *testing.T) WFARun {
	t.Helper()
	run, err := RunWFARecords(context.Background(), wfaFixtureSpec(), newWFAFixtureRunner())
	if err != nil {
		t.Fatalf("夹具运行失败：%v", err)
	}
	if err := VerifyWFARecords(run); err != nil {
		t.Fatalf("夹具运行未通过验证：%v", err)
	}
	return run
}

func cloneWFARun(t *testing.T, run WFARun) WFARun {
	t.Helper()
	raw, err := json.Marshal(run)
	if err != nil {
		t.Fatalf("序列化运行失败：%v", err)
	}
	var out WFARun
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("反序列化运行失败：%v", err)
	}
	return out
}

// TestWFARecordBindsEveryFoldToTheRealRun 是正控：记录必须来自执行器实际收到的请求，
// 且同一计划重跑逐折 hash 全同（可重放）；同时锁定本批真实数字。
func TestWFARecordBindsEveryFoldToTheRealRun(t *testing.T) {
	spec := wfaFixtureSpec()
	runner := newWFAFixtureRunner()
	run, err := RunWFARecords(context.Background(), spec, runner)
	if err != nil {
		t.Fatalf("RunWFARecords: %v", err)
	}
	if len(run.Records) != len(spec.Folds) {
		t.Fatalf("逐折记录 %d 条，计划 %d 折", len(run.Records), len(spec.Folds))
	}
	if len(run.Received) != len(runner.receipts) {
		t.Fatalf("回执日志 %d 条，执行器实际产生 %d 条", len(run.Received), len(runner.receipts))
	}
	for i := range runner.received {
		// 1) 逐折记录里的请求 = 执行器实际收到的请求（不是从计划反推）
		wantRequest, _ := json.Marshal(runner.received[i])
		gotRequest, _ := json.Marshal(run.Records[i].Request)
		if string(wantRequest) != string(gotRequest) {
			t.Fatalf("fold %d 记录请求与执行器实际收到的不一致", i)
		}
		// 2) 回执日志 = 执行器自己产生的回执
		if runner.receipts[i] != run.Received[i] {
			t.Fatalf("fold %d 回执日志与执行器回执不一致", i)
		}
	}
	if run.Summary.Folds != wfaFixtureFolds || run.Summary.Completed != 4 || run.Summary.Unusable != 2 {
		t.Fatalf("汇总折数不符：%+v", run.Summary)
	}
	trades := 0
	for _, rec := range run.Records {
		trades += len(rec.Trades)
	}
	if trades == 0 {
		t.Fatal("夹具没有一个完成的折产出交易，判别力不足")
	}
	if run.Summary.Trades != trades {
		t.Fatalf("汇总交易 %d 笔，逐折合计 %d 笔", run.Summary.Trades, trades)
	}

	// 3) 同计划重跑：逐折 hash 全同（记录指向可重放的真实运行）
	run2, err := RunWFARecords(context.Background(), spec, newWFAFixtureRunner())
	if err != nil {
		t.Fatalf("重跑失败：%v", err)
	}
	for i := range run.Records {
		if run.Records[i].Hash != run2.Records[i].Hash {
			t.Fatalf("fold %d 重跑 hash 漂移：%s != %s", i, run.Records[i].Hash, run2.Records[i].Hash)
		}
	}
	// 4) 折 hash 必须逐折不同（防止「所有折一个常数 hash」的假绑定）
	seen := map[string]bool{}
	for _, rec := range run.Records {
		if seen[rec.Hash] {
			t.Fatalf("折 hash 重复：%s", rec.Hash)
		}
		seen[rec.Hash] = true
	}
}

// TestWFARecordMismatchIsRed 逐项篡改：任何一层对不上都必须报错，而不是照样出报告。
func TestWFARecordMismatchIsRed(t *testing.T) {
	base := wfaValidRun(t)
	cases := []struct {
		name   string
		mutate func(*WFARun)
	}{
		{"逐折记录改测试区间", func(r *WFARun) { r.Records[0].Request.Test.End = "2030-01-01" }},
		{"逐折记录改参数", func(r *WFARun) { r.Records[1].Request.Params["lookback"] = 999 }},
		{"折叠计划改测试区间", func(r *WFARun) { r.Plan[0].Test.End = "2030-01-01" }},
		{"折 hash 被改", func(r *WFARun) { r.Records[2].Hash = strings.Repeat("0", 64) }},
		{"回执日志少一条", func(r *WFARun) { r.Received = r.Received[:len(r.Received)-1] }},
		{"逐折记录少一条", func(r *WFARun) { r.Records = r.Records[:len(r.Records)-1] }},
		{"回执日志被改", func(r *WFARun) { r.Received[3].DatasetSnapshotHash = "deadbeef" }},
		{"汇总交易数被改", func(r *WFARun) { r.Summary.Trades++ }},
		{"汇总不可用折被删", func(r *WFARun) { r.Summary.UnusableFolds = nil }},
		{"完成折无指标", func(r *WFARun) { r.Records[0].Metrics = nil }},
		{"不可用折无原因", func(r *WFARun) { r.Records[4].Reason = "" }},
		{"逐折顺序被换", func(r *WFARun) { r.Records[0], r.Records[1] = r.Records[1], r.Records[0] }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			broken := cloneWFARun(t, base)
			tc.mutate(&broken)
			err := VerifyWFARecords(broken)
			if err == nil {
				t.Fatal("篡改后的记录仍通过验证：记录与真实运行的绑定是假的")
			}
			if !errors.Is(err, ErrWFARecordMismatch) {
				t.Fatalf("错误类型不是 ErrWFARecordMismatch：%v", err)
			}
		})
	}
}

// TestWFARecordRunnerReceiptIsMandatory：执行器不回执、或回执与请求不一致 ⇒ 整次运行失败。
func TestWFARecordRunnerReceiptIsMandatory(t *testing.T) {
	cases := []struct {
		name    string
		prepare func(*wfaFixtureRunner)
	}{
		{"执行器不回执", func(r *wfaFixtureRunner) { r.omitReceipt = true }},
		{"回执的测试窗与收到的请求不一致", func(r *wfaFixtureRunner) {
			r.tamperTest = &WFAInterval{Start: "2022-06-01", End: "2022-07-01"}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			runner := newWFAFixtureRunner()
			tc.prepare(runner)
			run, err := RunWFARecords(context.Background(), wfaFixtureSpec(), runner)
			if err == nil {
				t.Fatalf("没有回执依据仍产出了运行记录：%d 折", len(run.Records))
			}
			if !errors.Is(err, ErrWFARecordMismatch) {
				t.Fatalf("错误类型不是 ErrWFARecordMismatch：%v", err)
			}
		})
	}
}

// TestWFARecordIdentityRulesCannotBeBypassed：身份未登记 / 缺身份的快照不得被写成 completed。
func TestWFARecordIdentityRulesCannotBeBypassed(t *testing.T) {
	base := wfaValidRun(t)

	t.Run("未登记身份不得完成", func(t *testing.T) {
		broken := cloneWFARun(t, base)
		rec := &broken.Records[4]
		rec.Status = WFAFoldCompleted
		rec.Reason = ""
		rec.Metrics = &WFAFoldMetrics{SharpeRatio: 1.5}
		hash, err := hashFoldRecord(*rec)
		if err != nil {
			t.Fatalf("重算折 hash 失败：%v", err)
		}
		rec.Hash = hash
		broken.Summary = summarizeWFARecords(broken.Records)
		err = VerifyWFARecords(broken)
		if err == nil {
			t.Fatal("data_version_registered=false 的折被当成 completed 仍通过验证")
		}
		if !strings.Contains(err.Error(), "data_version_registered") {
			t.Fatalf("错误未点名身份字段：%v", err)
		}
	})

	t.Run("缺快照 hash 不得完成", func(t *testing.T) {
		broken := cloneWFARun(t, base)
		broken.Plan[0].Snapshot = WFASnapshot{DataVersionRegistered: true, AsOf: "2026-12-01T00:00:00Z"}
		rec := &broken.Records[0]
		rec.Request.Snapshot = broken.Plan[0].Snapshot
		rec.Receipt.DatasetSnapshotHash = ""
		broken.Received[0] = rec.Receipt
		hash, err := hashFoldRecord(*rec)
		if err != nil {
			t.Fatalf("重算折 hash 失败：%v", err)
		}
		rec.Hash = hash
		broken.Summary = summarizeWFARecords(broken.Records)
		err = VerifyWFARecords(broken)
		if err == nil || !strings.Contains(err.Error(), "dataset_snapshot_hash") {
			t.Fatalf("缺身份的快照没有被判红：%v", err)
		}
	})
}

// TestWFARecordUnusableFoldIsRecorded：不可用折照样逐折落记录（原因、身份、hash），不删行。
func TestWFARecordUnusableFoldIsRecorded(t *testing.T) {
	run := wfaValidRun(t)
	if run.Records[4].Status != WFAFoldUnusable || run.Records[4].Reason == "" {
		t.Fatalf("未登记身份的折没有如实记录：%+v", run.Records[4])
	}
	if run.Records[4].Metrics != nil || len(run.Records[4].Trades) != 0 {
		t.Fatal("不可用折不得产出指标或交易")
	}
	if run.Records[4].Hash == "" || run.Records[4].Request.Snapshot.DatasetSnapshotHash == "" {
		t.Fatal("不可用折也要落身份与折 hash")
	}
	if len(run.Summary.UnusableFolds) != 2 {
		t.Fatalf("汇总应点名 2 个不可用折，实际 %d", len(run.Summary.UnusableFolds))
	}
	for _, item := range run.Summary.UnusableFolds {
		if item.Reason == "" {
			t.Fatalf("不可用折 %d 没写原因", item.Fold)
		}
	}

	// 空快照身份：照样落记录、判不可用，且验证通过（如实记录不等于放行）。
	spec := wfaFixtureSpec()
	spec.Folds = spec.Folds[:1]
	spec.Folds[0].Snapshot = WFASnapshot{}
	single, err := RunWFARecords(context.Background(), spec, newWFAFixtureRunner())
	if err != nil {
		t.Fatalf("缺身份的单折运行不应失败（应如实记录不可用）：%v", err)
	}
	if single.Summary.Completed != 0 || single.Summary.Unusable != 1 {
		t.Fatalf("缺身份折的汇总不符：%+v", single.Summary)
	}
	if !strings.Contains(single.Records[0].Reason, "dataset_snapshot_hash") {
		t.Fatalf("缺身份原因未点名字段：%q", single.Records[0].Reason)
	}
}

// TestWFARecordRejectsIncompletePlan：没有 run_id / 没有折 / 折号断档一律拒绝，不产记录。
func TestWFARecordRejectsIncompletePlan(t *testing.T) {
	ctx := context.Background()
	if _, err := RunWFARecords(ctx, WFARunSpec{RunID: "x"}, newWFAFixtureRunner()); err == nil {
		t.Fatal("没有折仍产出了记录")
	}
	if _, err := RunWFARecords(ctx, wfaFixtureSpec(), nil); err == nil {
		t.Fatal("没有执行器仍产出了记录")
	}
	noRunID := wfaFixtureSpec()
	noRunID.RunID = " "
	if _, err := RunWFARecords(ctx, noRunID, newWFAFixtureRunner()); err == nil {
		t.Fatal("没有 run_id 仍产出了记录")
	}
	broken := wfaFixtureSpec()
	broken.Folds[2].Index = 7
	if _, err := RunWFARecords(ctx, broken, newWFAFixtureRunner()); err == nil {
		t.Fatal("折号断档仍产出了记录")
	}
}
