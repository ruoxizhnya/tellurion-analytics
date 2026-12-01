package analysis

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

// ---------------------------------- 夹具 ---------------------------------

type fakeWFAParents struct {
	parent   WalkForwardParent
	getErr   error
	setErr   error
	setCalls []walkForwardSetCall
}

type walkForwardSetCall struct {
	parentJobID string
	ref         string
	hash        string
}

func (f *fakeWFAParents) Get(_ context.Context, _ string) (WalkForwardParent, error) {
	if f.getErr != nil {
		return WalkForwardParent{}, f.getErr
	}
	return f.parent, nil
}

func (f *fakeWFAParents) SetReport(_ context.Context, parentJobID, ref, hash string) error {
	if f.setErr != nil {
		return f.setErr
	}
	f.setCalls = append(f.setCalls, walkForwardSetCall{parentJobID: parentJobID, ref: ref, hash: hash})
	return nil
}

type fakeWFAMetrics struct {
	summary WalkForwardMetricsSummary
	err     error
	calls   int
	inputs  []WalkForwardWindowMetrics
}

func (f *fakeWFAMetrics) Aggregate(_ context.Context, windows []WalkForwardWindowMetrics) (WalkForwardMetricsSummary, error) {
	f.calls++
	f.inputs = append([]WalkForwardWindowMetrics(nil), windows...)
	if f.err != nil {
		return WalkForwardMetricsSummary{}, f.err
	}
	return f.summary, nil
}

// countingStore 数 PutReport 次数：幂等重放必须只落一次行。
type countingStore struct {
	*Memory
	puts int
}

func (s *countingStore) PutReport(ctx context.Context, report Report) error {
	s.puts++
	return s.Memory.PutReport(ctx, report)
}

func sampleWFASummary() WalkForwardMetricsSummary {
	avgDegradation := 0.45
	stdDegradation := 0.12
	oos := 0.8
	return WalkForwardMetricsSummary{
		Windows:            2,
		AvgTestSharpe:      0.9,
		AvgTestReturn:      0.11,
		AvgTestMaxDrawdown: -0.07,
		AvgDegradation:     &avgDegradation,
		PassRate:           0.5,
		StdTestSharpe:      0.3,
		StdDegradation:     &stdDegradation,
		OverallPass:        true,
		OverfitScore:       0.35,
		ProbNoOverfit:      0.65,
		StabilityScore:     0.7,
		Folds: []WalkForwardFoldMetrics{
			{Index: 1, OOSvsTrain: &oos},
			{Index: 2, OOSvsTrain: nil},
		},
		UndefinedMetrics: []string{"std_degradation: 没有任何一窗的 oos_vs_train 有定义 ⇒ 离散度无定义"},
	}
}

// wfaParent 构造一个「两窗都跑完」的父记录；调用方按需改某一窗的结论。
func wfaParent(windows ...WalkForwardWindow) WalkForwardParent {
	return WalkForwardParent{
		ParentJobID:    "parent-1",
		Kind:           "walkforward",
		Status:         "completed",
		PlanHash:       "plan-hash-1",
		Total:          len(windows),
		Windows:        windows,
		HasSummary:     true,
		TestWindowLock: json.RawMessage(`{"test_digest":"digest-1","locked":true}`),
		OOSStatus:      "locked",
		OOSValid:       true,
	}
}

func completedWindow(index int) WalkForwardWindow {
	return WalkForwardWindow{
		Window:      index,
		TrainRunID:  "w" + walkForwardTestInt(index) + "-train",
		TestRunID:   "w" + walkForwardTestInt(index) + "-test",
		TrainStatus: ResultCompleted,
		TestStatus:  ResultCompleted,
		Status:      "completed",
	}
}

func walkForwardTestInt(v int) string {
	return strconv.Itoa(v)
}

// wfaResults 给两窗各造一对 train / test 结果，并把四值做成**逐窗不同**，
// 这样「搬运而不是重算」在断言里是可见的。
func wfaResults() map[string]*BacktestResponse {
	out := map[string]*BacktestResponse{}
	for i := 1; i <= 2; i++ {
		train := testResult("w"+walkForwardTestInt(i)+"-train", 20)
		train.SharpeRatio = 1.0 + float64(i)/10
		test := testResult("w"+walkForwardTestInt(i)+"-test", 20)
		test.SharpeRatio = 0.4 + float64(i)/10
		test.TotalReturn = 0.05 * float64(i)
		test.MaxDrawdown = -0.02 * float64(i)
		out[train.ID] = train
		out[test.ID] = test
	}
	return out
}

func newWalkForwardService(t *testing.T, store Store, parents *fakeWFAParents, metrics *fakeWFAMetrics) *Service {
	t.Helper()
	return newTestService(t, Options{
		Store:              store,
		Results:            &fakeReader{results: wfaResults()},
		WalkForwardParents: parents,
		WalkForwardMetrics: metrics,
	})
}

// --------------------------- 报告体 / 指纹（纯函数） ---------------------------

// TestWalkForwardReportHashSurvivesJSONBRoundTrip 钉住「结构体 canonical 再哈希」：
// 报告落 JSONB 后键序 / 数字格式会被改写，指纹必须仍然相同，否则父记录会把一次
// 合法的同值重放当成「换了一份」而 409。
func TestWalkForwardReportHashSurvivesJSONBRoundTrip(t *testing.T) {
	lock, err := canonicalWalkForwardLock(json.RawMessage(`{"test_digest":"digest-1","locked":true,"folds":[{"index":1,"test":{"start":"2026-01-05","end":"2026-02-05"}}],"train_days":250}`))
	if err != nil {
		t.Fatalf("canonical lock: %v", err)
	}
	payload := WalkForwardPayload{
		ParentJobID:    "parent-1",
		PlanHash:       "plan-hash-1",
		OOSStatus:      "locked",
		OOSValid:       true,
		TestWindowLock: lock,
		Caliber:        WalkForwardCaliber,
		MetricsSource:  WalkForwardMetricsSource,
		Windows: []WalkForwardWindowRecord{{
			Window: 1, TrainRunID: "w1-train", TestRunID: "w1-test",
			TrainSharpe: 1.1, TestSharpe: 0.5, TestReturn: 0.05, TestMaxDrawdown: -0.02,
		}},
		Summary: sampleWFASummary(),
	}
	want, err := WalkForwardReportHash(payload)
	if err != nil {
		t.Fatalf("hash payload: %v", err)
	}
	if len(want) != 64 {
		t.Fatalf("report hash = %q（want 64 位小写 hex）", want)
	}

	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	// 模拟 JSONB 的规范化：解成 map（键按字典序重排）再序列化。
	var generic map[string]any
	if err := json.Unmarshal(body, &generic); err != nil {
		t.Fatalf("unmarshal body: %v", err)
	}
	reordered, err := json.Marshal(generic)
	if err != nil {
		t.Fatalf("re-marshal body: %v", err)
	}
	if string(reordered) == string(body) {
		t.Fatal("模拟的 JSONB 规范化没有改变字节序，用例失去意义")
	}

	got, err := WalkForwardReportHashFromBody(reordered)
	if err != nil {
		t.Fatalf("hash stored body: %v", err)
	}
	if got != want {
		t.Fatalf("回读 body 的指纹 %s ≠ 首次写入 %s：JSONB 键序会让父记录误判为「换了一份」", got, want)
	}
}

// TestValidateWalkForwardParentRejectsHalfResults 钉住「半份结果不出报告」：
// 每一类拒绝都必须**点名折号**，且 pending 与 invalid / failed 分开报。
func TestValidateWalkForwardParentRejectsHalfResults(t *testing.T) {
	cases := []struct {
		name      string
		parent    WalkForwardParent
		wantKind  string
		wantInMsg string
	}{
		{
			name: "父作业未终态",
			parent: func() WalkForwardParent {
				p := wfaParent(completedWindow(1), completedWindow(2))
				p.Status = "running"
				return p
			}(),
			wantKind:  "incomplete",
			wantInMsg: "running",
		},
		{
			name: "有窗 pending",
			parent: func() WalkForwardParent {
				p := wfaParent(completedWindow(1), completedWindow(2))
				p.Windows[1].Status = "pending"
				p.Windows[1].TestStatus = ""
				return p
			}(),
			wantKind:  "incomplete",
			wantInMsg: "window 2",
		},
		{
			name: "有窗 failed",
			parent: func() WalkForwardParent {
				p := wfaParent(completedWindow(1), completedWindow(2), completedWindow(3))
				p.Windows[2].Status = "failed"
				p.Windows[2].TestStatus = ResultFailed
				return p
			}(),
			wantKind:  "failed",
			wantInMsg: "window 3",
		},
		{
			name: "有窗 invalid",
			parent: func() WalkForwardParent {
				p := wfaParent(completedWindow(1), completedWindow(2))
				p.Windows[1].Status = "invalid"
				p.Windows[1].TestStatus = ResultInvalid
				return p
			}(),
			wantKind:  "invalid",
			wantInMsg: "window 2",
		},
		{
			name: "汇总缺窗",
			parent: func() WalkForwardParent {
				p := wfaParent(completedWindow(1))
				p.Total = 2
				return p
			}(),
			wantKind:  "incomplete",
			wantInMsg: "计划 2 窗",
		},
		{
			name: "batch 父作业",
			parent: func() WalkForwardParent {
				p := wfaParent(completedWindow(1))
				p.Kind = "batch"
				return p
			}(),
			wantKind:  "invalid_params",
			wantInMsg: "batch",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateWalkForwardParent(tc.parent)
			if err == nil {
				t.Fatal("want rejection, got nil")
			}
			switch tc.wantKind {
			case "incomplete":
				mustIncompleteMissing(t, err, "walkforward_windows")
			case "invalid":
				if !errors.Is(err, ErrRunInvalid) {
					t.Fatalf("want ErrRunInvalid, got %v", err)
				}
			case "failed":
				if !errors.Is(err, ErrRunFailed) {
					t.Fatalf("want ErrRunFailed, got %v", err)
				}
			case "invalid_params":
				if !errors.Is(err, ErrInvalidParams) {
					t.Fatalf("want ErrInvalidParams, got %v", err)
				}
			}
			if !strings.Contains(err.Error(), tc.wantInMsg) {
				t.Fatalf("拒绝原因 %q 没有点名 %q", err.Error(), tc.wantInMsg)
			}
		})
	}
}

// ------------------------------- Service 行为 -------------------------------

// TestWalkForwardReportWritesBackCoordinates：正常路径 = 落一份 completed 报告 +
// 写回坐标；汇总**逐字段**等于 core 回执（本仓不算任何一个数）。
func TestWalkForwardReportWritesBackCoordinates(t *testing.T) {
	store := &countingStore{Memory: NewMemory()}
	parents := &fakeWFAParents{parent: wfaParent(completedWindow(1), completedWindow(2))}
	metrics := &fakeWFAMetrics{summary: sampleWFASummary()}
	svc := newWalkForwardService(t, store, parents, metrics)

	sub, err := svc.WalkForwardReport(context.Background(), "parent-1")
	if err != nil {
		t.Fatalf("WalkForwardReport: %v", err)
	}
	if sub.Report.AnalysisType != TypeWalkForward || sub.Report.Status != ReportCompleted {
		t.Fatalf("report = %+v, want walkforward/completed", sub.Report)
	}
	if sub.Report.RunID != "parent-1" || sub.ParentJobID != "parent-1" {
		t.Fatalf("父坐标落到了 %q / %q", sub.Report.RunID, sub.ParentJobID)
	}
	if want := WalkForwardReportRef(sub.Report.ReportID); sub.ReportRef != want {
		t.Fatalf("report_ref = %q, want %q", sub.ReportRef, want)
	}
	if store.puts != 1 {
		t.Fatalf("PutReport 调用 %d 次，want 1", store.puts)
	}
	if len(parents.setCalls) != 1 {
		t.Fatalf("写回 %d 次，want 1", len(parents.setCalls))
	}
	call := parents.setCalls[0]
	if call.parentJobID != "parent-1" || call.ref != sub.ReportRef || call.hash != sub.ReportHash {
		t.Fatalf("写回值 %+v 与回执不一致", call)
	}
	if len(sub.ReportHash) != 64 {
		t.Fatalf("report_hash = %q（want 64 位 hex）", sub.ReportHash)
	}

	// 报告体：summary 是 core 回执原样，四值来自 run 结果。
	var payload WalkForwardPayload
	if err := json.Unmarshal(sub.Report.Body, &payload); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if payload.Caliber != WalkForwardCaliber || payload.MetricsSource != WalkForwardMetricsSource {
		t.Fatalf("body 口径标注缺失：caliber=%q source=%q", payload.Caliber, payload.MetricsSource)
	}
	if !reflect.DeepEqual(payload.Summary, metrics.summary) {
		t.Fatalf("summary 被改写了：\n got %+v\nwant %+v", payload.Summary, metrics.summary)
	}
	if len(payload.Windows) != 2 {
		t.Fatalf("windows = %d, want 2", len(payload.Windows))
	}
	first := payload.Windows[0]
	if first.TrainSharpe != 1.1 || first.TestSharpe != 0.5 || first.TestReturn != 0.05 || first.TestMaxDrawdown != -0.02 {
		t.Fatalf("window 1 的四值不是 run 结果里的原值：%+v", first)
	}
	if metrics.calls != 1 || len(metrics.inputs) != 2 {
		t.Fatalf("聚合调用 %d 次 / 输入 %d 窗，want 1 / 2", metrics.calls, len(metrics.inputs))
	}
	// 第二窗的期望值按同一算式算（避免常量精确折叠与浮点运算的差异）。
	wantTrainSharpe := 1.0 + float64(2)/10
	wantTestSharpe := 0.4 + float64(2)/10
	if metrics.inputs[1] != (WalkForwardWindowMetrics{TrainSharpe: wantTrainSharpe, TestSharpe: wantTestSharpe, TestReturn: 0.1, TestMaxDrawdown: -0.04}) {
		t.Fatalf("递给 core 的逐窗输入不对：%+v", metrics.inputs[1])
	}
}

// TestWalkForwardReportReplayIsIdempotent：同值重放 = 同一份报告、只落一次行，
// 坐标再写回一次（上游同值 200）。
func TestWalkForwardReportReplayIsIdempotent(t *testing.T) {
	store := &countingStore{Memory: NewMemory()}
	parents := &fakeWFAParents{parent: wfaParent(completedWindow(1), completedWindow(2))}
	metrics := &fakeWFAMetrics{summary: sampleWFASummary()}
	svc := newWalkForwardService(t, store, parents, metrics)

	first, err := svc.WalkForwardReport(context.Background(), "parent-1")
	if err != nil {
		t.Fatalf("first: %v", err)
	}
	second, err := svc.WalkForwardReport(context.Background(), "parent-1")
	if err != nil {
		t.Fatalf("replay: %v", err)
	}
	if first.Report.ReportID != second.Report.ReportID {
		t.Fatalf("同值重放换了 report_id：%s ≠ %s", first.Report.ReportID, second.Report.ReportID)
	}
	if first.ReportRef != second.ReportRef || first.ReportHash != second.ReportHash {
		t.Fatalf("重放坐标漂移：%+v ≠ %+v", first, second)
	}
	if store.puts != 1 {
		t.Fatalf("PutReport 调用 %d 次，want 1（重放不重复落行）", store.puts)
	}
	if len(parents.setCalls) != 2 {
		t.Fatalf("写回 %d 次，want 2（重放也要确认坐标仍指向同一份）", len(parents.setCalls))
	}
	if parents.setCalls[0] != parents.setCalls[1] {
		t.Fatalf("重放写回值不一致：%+v ≠ %+v", parents.setCalls[0], parents.setCalls[1])
	}
}

// TestWalkForwardReportConflictIsPropagated：输入变了 ⇒ 新报告（不同 report_id），
// 写回被父记录 409 拒掉 ⇒ 服务原样上抛 `ErrReportConflict`，且**不删**新报告。
func TestWalkForwardReportConflictIsPropagated(t *testing.T) {
	store := &countingStore{Memory: NewMemory()}
	parents := &fakeWFAParents{parent: wfaParent(completedWindow(1), completedWindow(2))}
	metrics := &fakeWFAMetrics{summary: sampleWFASummary()}
	results := wfaResults()
	results["w1-test"].TotalReturn = 0.9
	svc := newTestService(t, Options{
		Store:              store,
		Results:            &fakeReader{results: results},
		WalkForwardParents: parents,
		WalkForwardMetrics: metrics,
	})

	first, err := svc.WalkForwardReport(context.Background(), "parent-1")
	if err != nil {
		t.Fatalf("first: %v", err)
	}
	// 父记录已指向第一份，第二次写回必然 409（模拟编排的不可覆盖语义）。
	parents.setErr = ErrReportConflict
	results["w1-test"].TotalReturn = 0.95

	_, err = svc.WalkForwardReport(context.Background(), "parent-1")
	if !errors.Is(err, ErrReportConflict) {
		t.Fatalf("want ErrReportConflict, got %v", err)
	}
	if store.puts != 2 {
		t.Fatalf("PutReport 调用 %d 次，want 2（新报告按内容寻址落库，不因 409 被删）", store.puts)
	}
	if len(parents.setCalls) != 1 {
		t.Fatalf("写回 %d 次，want 1：409 之后不得重试", len(parents.setCalls))
	}
	still, err := store.GetReport(context.Background(), first.Report.ReportID)
	if err != nil || still.ReportID != first.Report.ReportID {
		t.Fatalf("原报告被动了：%v / %+v", err, still)
	}
}

// TestWalkForwardReportRejectsBeforeReadingLegs：父记录不合格时不该去读逐腿结果、
// 也不该调 core（省掉 N 次无用上游请求），并且拒绝原因必须点名折号。
func TestWalkForwardReportRejectsBeforeReadingLegs(t *testing.T) {
	store := &countingStore{Memory: NewMemory()}
	parent := wfaParent(completedWindow(1), completedWindow(2))
	parent.Status = "failed"
	parent.Windows[1].Status = "failed"
	parent.Windows[1].TestStatus = ResultFailed
	parents := &fakeWFAParents{parent: parent}
	metrics := &fakeWFAMetrics{summary: sampleWFASummary()}
	svc := newWalkForwardService(t, store, parents, metrics)

	_, err := svc.WalkForwardReport(context.Background(), "parent-1")
	if !errors.Is(err, ErrRunFailed) {
		t.Fatalf("want ErrRunFailed, got %v", err)
	}
	if !strings.Contains(err.Error(), "window 2") {
		t.Fatalf("拒绝原因没点名折号：%v", err)
	}
	if metrics.calls != 0 {
		t.Fatalf("父记录不合格却调了 core %d 次", metrics.calls)
	}
	if store.puts != 0 {
		t.Fatalf("父记录不合格却落了 %d 份报告", store.puts)
	}
	if len(parents.setCalls) != 0 {
		t.Fatalf("父记录不合格却写了坐标")
	}
}

// TestWalkForwardReportParentNotFound 与「端口未接线 ⇒ 503」两条 fail-closed。
func TestWalkForwardReportDependencyAndNotFound(t *testing.T) {
	store := &countingStore{Memory: NewMemory()}
	notFound := &fakeWFAParents{getErr: ErrWalkForwardParentNotFound}
	svc := newWalkForwardService(t, store, notFound, &fakeWFAMetrics{})
	if _, err := svc.WalkForwardReport(context.Background(), "parent-x"); !errors.Is(err, ErrWalkForwardParentNotFound) {
		t.Fatalf("want ErrWalkForwardParentNotFound, got %v", err)
	}

	unwired := newTestService(t, Options{Store: NewMemory(), Results: &fakeReader{results: wfaResults()}})
	_, err := unwired.WalkForwardReport(context.Background(), "parent-1")
	if !errors.Is(err, ErrDependencyUnavailable) {
		t.Fatalf("未接线端口 want ErrDependencyUnavailable, got %v", err)
	}
	if _, err := unwired.WalkForwardReport(context.Background(), "  "); !errors.Is(err, ErrInvalidParams) {
		t.Fatalf("空 parent_job_id want ErrInvalidParams, got %v", err)
	}
}
