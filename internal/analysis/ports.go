package analysis

import (
	"context"
	"encoding/json"
	"time"
)

// ResultReader 是上游回测结果的只读端口（docs/ARCHITECTURE.md §9.2）。
//
// 提供方是 core 的 R1 持久读面（§9.7 R1，core B6-3 `8537ffd` 已落）：实现方必须把
// K9 三值映射成下面的哨兵，**不得**把 invalid / failed 当 completed 返回，也不得让
// 本仓解析错误串还原状态。
type ResultReader interface {
	// GetResult 返回三值原样透传的结果。
	// 错误：ErrRunNotFound（core 的读面对队列态非 completed 的行返 404，故
	// pending / running 与引擎故障行落这里，见 §9.7 R1 的偏差）/
	// ErrRunIncomplete（缺 status 或输入不足）/ *InvalidReasonsError / *FailedError。
	GetResult(ctx context.Context, runID string) (*BacktestResponse, error)
}

// BenchmarkReader 是基准序列的只读端口。基准行情归数据服务；本仓只读。
//
// 实现方不得回落到「用价格指数冒充全收益」：basis 不匹配就报
// ErrBenchmarkDataUnavailable。
type BenchmarkReader interface {
	GetSeries(ctx context.Context, code, basis string, start, end time.Time) (BenchmarkSeries, error)
}

// HoldingsProvider 提供 Brinson 需要的期末持仓 artifact（§9.7 R2 未落地）。
// 取不到时必须返回 *IncompleteError（点名 holdings），不得用成交明细倒推。
type HoldingsProvider interface {
	GetPortfolioSnapshot(ctx context.Context, runID string) (PortfolioSnapshot, error)
}

// FactorExposureProvider 提供因子归因需要的逐因子暴露与因子收益（§9.7 R2 未落地）。
type FactorExposureProvider interface {
	GetFactorExposures(ctx context.Context, runID string) (FactorExposures, error)
}

// GridParam 是敏感性网格的一维。
type GridParam struct {
	Name   string    `json:"name"`
	Values []float64 `json:"values"`
}

// SensitivityJob 是提交给 X5（QT-44）的作业。
type SensitivityJob struct {
	ReportID string      `json:"report_id"`
	RunID    string      `json:"run_id"`
	Grid     []GridParam `json:"param_grid"`
}

// SensitivityChild 是父作业里一个点的结论（只读投影，顺序 = 计划顺序）。
//
// ResultStatus 是 K9 三值原样透传；空 = 尚未回报。
type SensitivityChild struct {
	RunID        string
	Status       string
	ResultStatus ResultStatus
	Error        string
}

// SensitivityProgress 是父作业的进度快照（GET /api/runs/parents/{id} 的消费端投影）。
//
// Points 的顺序必须等于网格展开顺序（名称字典序，最后一维变化最快）——
// 绑定由调用方用同一展开规则校验，不按 run_id 猜。
type SensitivityProgress struct {
	Status  string
	Total   int
	Settled int
	Points  []SensitivityChild
}

// SensitivityQueue 是 X5 父作业队列的消费端端口（本仓只提交与汇总，不跑回测循环）。
//
// 未接线时服务必须 fail-closed（503 dependency_unavailable）。
// Status 的失败语义：父作业不存在 → ErrSensitivityParentNotFound；
// 网络 / 上游非 2xx → ErrDependencyUnavailable。
type SensitivityQueue interface {
	Submit(ctx context.Context, job SensitivityJob) (parentJobID string, err error)
	Status(ctx context.Context, parentJobID string) (SensitivityProgress, error)
}

// WalkForwardWindow 是编排父作业里一窗的坐标与结论（只读投影）。
//
// Status 是窗口级结论（pending / completed / invalid / failed），由编排按
// 「任一段 failed ⇒ 窗 failed；否则任一段 invalid ⇒ 窗 invalid」合成；
// 本仓只消费，不重判（docs/dataflow.md §2 第 10 步）。
type WalkForwardWindow struct {
	Window      int
	TrainRunID  string
	TestRunID   string
	TrainStatus ResultStatus
	TestStatus  ResultStatus
	Status      string
	Error       string
}

// WalkForwardParent 是编排父记录（`GET /api/runs/parents/{id}`）的只读投影。
//
// HasSummary 区分「父作业还没汇总」与「汇总了但一窗都没有」：前者是未终态，
// 后者是记录违约，两种都拒绝出报告，但拒绝的原因不同。
type WalkForwardParent struct {
	ParentJobID    string
	Kind           string
	Status         string
	PlanHash       string
	Total          int
	Windows        []WalkForwardWindow
	HasSummary     bool
	TestWindowLock json.RawMessage
	OOSStatus      string
	OOSValid       bool
	ReportRef      string
	ReportHash     string
}

// WalkForwardParentReader 读编排父记录并把报告坐标写回（V-27.P3 读面）。
//
// 失败语义：父作业不存在 → ErrWalkForwardParentNotFound；网络 / 上游非 2xx →
// ErrDependencyUnavailable；写回时父记录已指向另一份报告 → ErrReportConflict
// （不可覆盖，不重试）。
type WalkForwardParentReader interface {
	Get(ctx context.Context, parentJobID string) (WalkForwardParent, error)
	SetReport(ctx context.Context, parentJobID, reportRef, reportHash string) error
}

// WalkForwardWindowMetrics 是 core 聚合端点的单窗输入（四值必填）。
//
// 四项都来自逐腿 run 结果里**上游已算**的指标（原样搬运，不重算）：
// train_sharpe ← train run 的 sharpe_ratio；test_sharpe / test_return /
// test_max_drawdown ← test run 的 sharpe_ratio / total_return / max_drawdown。
type WalkForwardWindowMetrics struct {
	TrainSharpe     float64
	TestSharpe      float64
	TestReturn      float64
	TestMaxDrawdown float64
}

// WalkForwardFoldMetrics 是 core 回执的逐窗派生值（只有 oos_vs_train 是派生的）。
type WalkForwardFoldMetrics struct {
	Index      int      `json:"index"`
	OOSvsTrain *float64 `json:"oos_vs_train"`
}

// WalkForwardMetricsSummary 是 `POST /api/walkforward/metrics` 回执的只读镜像。
//
// 字段名与 core 报告一致（core `e0f968e` 的 `windowMetricsResponse`）。本仓**不重算**
// 任何一项，只做搬运与落库：口径的唯一真相在 core `pkg/backtest/walkforward`。
// `null` 是「无定义」而不是 0，故可无定义的项用指针。
type WalkForwardMetricsSummary struct {
	Windows            int                      `json:"windows"`
	AvgTestSharpe      float64                  `json:"avg_test_sharpe"`
	AvgTestReturn      float64                  `json:"avg_test_return"`
	AvgTestMaxDrawdown float64                  `json:"avg_test_max_drawdown"`
	AvgDegradation     *float64                 `json:"avg_degradation"`
	PassRate           float64                  `json:"pass_rate"`
	StdTestSharpe      float64                  `json:"std_test_sharpe"`
	StdDegradation     *float64                 `json:"std_degradation"`
	OverallPass        bool                     `json:"overall_pass"`
	OverfitScore       float64                  `json:"overfit_score"`
	ProbNoOverfit      float64                  `json:"prob_no_overfit"`
	StabilityScore     float64                  `json:"stability_score"`
	Folds              []WalkForwardFoldMetrics `json:"folds"`
	UndefinedMetrics   []string                 `json:"undefined_metrics,omitempty"`
}

// WalkForwardMetricsAggregator 是把逐窗指标交给 core 聚合的端口。
//
// 未接线 ⇒ 503 dependency_unavailable；上游非 2xx ⇒ 503（不猜语义、不本地兜底
// 算一份「差不多的」汇总——那正是两套口径的开端）。
type WalkForwardMetricsAggregator interface {
	Aggregate(ctx context.Context, windows []WalkForwardWindowMetrics) (WalkForwardMetricsSummary, error)
}

// Executor 执行本仓内部的异步重计算（蒙特卡洛）。
// 测试用 InlineExecutor（同步、确定性），生产用 AsyncExecutor。
type Executor interface {
	Submit(fn func())
}

// InlineExecutor 同步执行（测试专用：让异步路径可观察、可复现）。
type InlineExecutor struct{}

// Submit 立即执行。
func (InlineExecutor) Submit(fn func()) { fn() }

// AsyncExecutor 用独立 goroutine 执行（生产装配）。
type AsyncExecutor struct{}

// Submit 异步执行。
func (AsyncExecutor) Submit(fn func()) { go fn() }
