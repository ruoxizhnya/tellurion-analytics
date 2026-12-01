package analysis

// I-V27.P4（E-V27-2 analytics 腿）：滚动前向测试的逐折记录。
//
// 设计 §1 V-27 要求逐折落「参数 / 指标 / 交易 / 快照身份 / 该折 hash」，失败语义
// 是「缺记录不可复现」。折叠本身不归本仓（core `pkg/backtest/walkforward`，I-V27.P1/P2/P3），
// 本文件只消费折叠计划，把每一折变成可核对的四层：
//
//	plan（折叠计划） ──► request（执行器实际收到的请求）
//	                          │
//	                  receipt（执行器回执，禁止由计划推定）
//	                          │
//	records（逐折记录 = request + receipt + 结果 + 该折 hash）
//	                          │
//	summary（由 records 重算，不接受独立编造）
//
// `VerifyWFARecords` 逐项比对四层：区间、参数、快照 hash、折 hash、汇总数字任一不符
// 即 `ErrWFARecordMismatch`，不产报告、不声称这次运行可复现。回执必须由执行器产出
// （`WFAFoldRunner` 的返回值），记录层不拿计划反推——这是「记录对应真实运行」的判据。

import (
	"context"
	"errors"
	"fmt"
	"math"
	"reflect"
	"sort"
	"strings"
)

// ErrWFARecordMismatch 表示逐折记录与真实运行对不上（区间 / 参数 / 回执 / 折 hash /
// 汇总任一处）。它不是 wire 错误码：记录不成立时整份 WFA 判红，不产报告。
var ErrWFARecordMismatch = errors.New("wfa fold record does not match the run")

// WFAInterval 是折叠窗口的闭区间（`YYYY-MM-DD`，由 core 的 WalkForwardSpec 给出）。
type WFAInterval struct {
	Start string `json:"start"`
	End   string `json:"end"`
}

// WFASnapshot 是一折所用的数据集身份，逐字段来自 data 身份面的登记值。
type WFASnapshot struct {
	DatasetSnapshotHash   string `json:"dataset_snapshot_hash"`
	DataVersion           string `json:"data_version"`
	DataVersionRegistered bool   `json:"data_version_registered"`
	AsOf                  string `json:"as_of"`
}

// WFAFoldPlan 是折叠计划里的一折（analytics 只消费，不重算折叠）。
type WFAFoldPlan struct {
	Index    int                `json:"index"`
	Train    WFAInterval        `json:"train"`
	Test     WFAInterval        `json:"test"`
	Params   map[string]float64 `json:"params"`
	Snapshot WFASnapshot        `json:"snapshot"`
}

// WFARunSpec 是一次 WFA 的记录输入。
type WFARunSpec struct {
	RunID string        `json:"run_id"`
	Folds []WFAFoldPlan `json:"folds"`
}

// WFAFoldRequest 是 analytics 实际下发的一折请求：执行器收到的全部输入。
type WFAFoldRequest struct {
	FoldIndex int                `json:"fold_index"`
	Train     WFAInterval        `json:"train"`
	Test      WFAInterval        `json:"test"`
	Params    map[string]float64 `json:"params"`
	Snapshot  WFASnapshot        `json:"snapshot"`
}

// WFAFoldReceipt 是执行器对自己实际收到的请求的回执。
//
// 它由 `WFAFoldRunner` 在收到请求时产出（通常直接从入参回显），记录层不得用计划
// 重算一份替代：没有回执就没有「这一折真的发生过」的依据。
type WFAFoldReceipt struct {
	FoldIndex           int         `json:"fold_index"`
	Train               WFAInterval `json:"train"`
	Test                WFAInterval `json:"test"`
	ParamsHash          string      `json:"params_hash"`
	DatasetSnapshotHash string      `json:"dataset_snapshot_hash"`
}

// WFAFoldStatus 是一折的结论：完成或不可用（不可用必须写原因）。
type WFAFoldStatus string

const (
	// WFAFoldCompleted 表示这一折真实跑完并产出指标。
	WFAFoldCompleted WFAFoldStatus = "completed"
	// WFAFoldUnusable 表示这一折不可用（身份未登记 / 缺身份 / 样本不足等），不产指标。
	WFAFoldUnusable WFAFoldStatus = "unusable"
)

// WFAFoldMetrics 是一折的 OOS 指标（本层只记录，汇总与 CI 归 I-V27.P5）。
type WFAFoldMetrics struct {
	SharpeRatio float64 `json:"sharpe_ratio"`
	TotalReturn float64 `json:"total_return"`
	MaxDrawdown float64 `json:"max_drawdown"`
}

// WFATrade 是一折里的一笔交易（用于「逐折落交易」，不重新计价）。
type WFATrade struct {
	Symbol string  `json:"symbol"`
	Entry  string  `json:"entry"`
	Exit   string  `json:"exit"`
	PnL    float64 `json:"pnl"`
}

// WFAFoldOutcome 是执行器对一折的输出。业务失败用 `Status=unusable` + `Reason` 表达；
// 返回 Go error 表示执行器本身没跑完（整次记录作废，不拿半份记录冒充完整运行）。
type WFAFoldOutcome struct {
	Receipt WFAFoldReceipt
	Status  WFAFoldStatus
	Reason  string
	Metrics *WFAFoldMetrics
	Trades  []WFATrade
}

// WFAFoldRecord 是一折的入库记录：请求、回执、结果与该折 hash。
type WFAFoldRecord struct {
	Request WFAFoldRequest  `json:"request"`
	Receipt WFAFoldReceipt  `json:"receipt"`
	Status  WFAFoldStatus   `json:"status"`
	Reason  string          `json:"reason,omitempty"`
	Metrics *WFAFoldMetrics `json:"metrics,omitempty"`
	Trades  []WFATrade      `json:"trades"`
	Hash    string          `json:"hash"`
}

// WFAUnusableFold 是汇总里点名的不可用折。
type WFAUnusableFold struct {
	Fold   int    `json:"fold"`
	Reason string `json:"reason"`
}

// WFASummary 是由逐折记录重算出来的汇总，不接受独立编造。
type WFASummary struct {
	Folds         int               `json:"folds"`
	Completed     int               `json:"completed"`
	Unusable      int               `json:"unusable"`
	Trades        int               `json:"trades"`
	UnusableFolds []WFAUnusableFold `json:"unusable_folds"`
}

// WFARun 是一次 WFA 的完整记录集。
type WFARun struct {
	RunID    string           `json:"run_id"`
	Plan     []WFAFoldPlan    `json:"plan"`
	Records  []WFAFoldRecord  `json:"records"`
	Received []WFAFoldReceipt `json:"received"`
	Summary  WFASummary       `json:"summary"`
}

// WFAFoldRunner 是一折的执行器（core 回测的适配层或夹具实现）。
//
// 契约：必须回执它实际收到的请求（区间 / 参数 hash / 快照 hash），即使业务上判不可用；
// 返回值里缺回执或与请求不一致，`RunWFARecords` 直接失败。
type WFAFoldRunner interface {
	RunFold(ctx context.Context, req WFAFoldRequest) (WFAFoldOutcome, error)
}

// RunWFARecords 按折叠计划逐折执行并记录，最后做一次四层比对。
func RunWFARecords(ctx context.Context, spec WFARunSpec, runner WFAFoldRunner) (WFARun, error) {
	if runner == nil {
		return WFARun{}, invalidf("wfa fold runner is required")
	}
	if strings.TrimSpace(spec.RunID) == "" {
		return WFARun{}, &IncompleteError{Missing: "run_id", Detail: "没有 run_id 的逐折记录无法归属"}
	}
	if len(spec.Folds) == 0 {
		return WFARun{}, &IncompleteError{Missing: "folds", Detail: "没有折就没有逐折记录，不给空 WFA"}
	}
	plan := cloneWFAFoldPlans(spec.Folds)
	for i, fold := range plan {
		if fold.Index != i {
			return WFARun{}, invalidf("fold index %d at position %d: 折叠计划必须从 0 连续编号", fold.Index, i)
		}
		if err := validateWFAFoldPlan(fold); err != nil {
			return WFARun{}, err
		}
	}

	run := WFARun{RunID: spec.RunID, Plan: plan}
	for _, fold := range plan {
		record, receipt, err := executeWFAFold(ctx, fold, runner)
		if err != nil {
			return WFARun{}, err
		}
		run.Records = append(run.Records, record)
		run.Received = append(run.Received, receipt)
	}
	run.Summary = summarizeWFARecords(run.Records)
	if err := VerifyWFARecords(run); err != nil {
		return WFARun{}, err
	}
	return run, nil
}

// executeWFAFold 把一折下发、校验回执、组装记录并算出该折 hash。
//
// 记录层与回滚（rolling）复用同一条路径：两处一旦各写一份，rolling 复用的旧折
// 与全量重算的新折就可能悄悄用不同规则判「同一折」。
func executeWFAFold(ctx context.Context, fold WFAFoldPlan, runner WFAFoldRunner) (WFAFoldRecord, WFAFoldReceipt, error) {
	request := WFAFoldRequest{
		FoldIndex: fold.Index,
		Train:     fold.Train,
		Test:      fold.Test,
		Params:    cloneWFAParams(fold.Params),
		Snapshot:  fold.Snapshot,
	}
	outcome, err := runner.RunFold(ctx, request)
	if err != nil {
		return WFAFoldRecord{}, WFAFoldReceipt{}, fmt.Errorf("%w: fold %d 的执行器失败：%v", ErrWFARecordMismatch, fold.Index, err)
	}
	if err := validateWFAReceipt(request, outcome.Receipt); err != nil {
		return WFAFoldRecord{}, WFAFoldReceipt{}, err
	}
	record := WFAFoldRecord{
		Request: request,
		Receipt: outcome.Receipt,
		Status:  outcome.Status,
		Reason:  outcome.Reason,
		Metrics: outcome.Metrics,
		Trades:  append([]WFATrade(nil), outcome.Trades...),
	}
	if err := validateWFAFoldRecord(record); err != nil {
		return WFAFoldRecord{}, WFAFoldReceipt{}, err
	}
	hash, err := hashFoldRecord(record)
	if err != nil {
		return WFAFoldRecord{}, WFAFoldReceipt{}, err
	}
	record.Hash = hash
	return record, outcome.Receipt, nil
}

// VerifyWFARecords 是「记录 = 真实运行」的判据：四层逐项对上，任一处不符即错误。
func VerifyWFARecords(run WFARun) error {
	if strings.TrimSpace(run.RunID) == "" {
		return wfaMismatch("run_id 为空：逐折记录无法归属")
	}
	if len(run.Plan) == 0 {
		return wfaMismatch("折叠计划为空：没有计划就没有可核对的运行")
	}
	if len(run.Records) != len(run.Plan) {
		return wfaMismatch("逐折记录 %d 条 ≠ 折叠计划 %d 折", len(run.Records), len(run.Plan))
	}
	if len(run.Received) != len(run.Plan) {
		return wfaMismatch("执行器回执 %d 条 ≠ 折叠计划 %d 折", len(run.Received), len(run.Plan))
	}
	for i, fold := range run.Plan {
		if fold.Index != i {
			return wfaMismatch("折叠计划第 %d 条折号为 %d（断档或乱序）", i, fold.Index)
		}
		if err := validateWFAFoldPlan(fold); err != nil {
			return wfaMismatch("折叠计划第 %d 条非法：%v", i, err)
		}
		record := run.Records[i]
		if record.Request.FoldIndex != fold.Index {
			return wfaMismatch("第 %d 条记录的折号 %d 与计划 %d 不一致", i, record.Request.FoldIndex, fold.Index)
		}
		if record.Request.Train != fold.Train || record.Request.Test != fold.Test {
			return wfaMismatch("fold %d 的逐折请求区间与折叠计划不一致", fold.Index)
		}
		planParams, err := hashJSON(fold.Params)
		if err != nil {
			return err
		}
		recordParams, err := hashJSON(record.Request.Params)
		if err != nil {
			return err
		}
		if planParams != recordParams {
			return wfaMismatch("fold %d 的逐折请求参数与折叠计划不一致", fold.Index)
		}
		if record.Request.Snapshot != fold.Snapshot {
			return wfaMismatch("fold %d 的逐折请求快照身份与折叠计划不一致", fold.Index)
		}
		if err := validateWFAReceipt(record.Request, record.Receipt); err != nil {
			return err
		}
		if run.Received[i] != record.Receipt {
			return wfaMismatch("fold %d 的回执日志与逐折记录不一致", fold.Index)
		}
		if err := validateWFAFoldRecord(record); err != nil {
			return err
		}
		wantHash, err := hashFoldRecord(record)
		if err != nil {
			return err
		}
		if wantHash != record.Hash {
			return wfaMismatch("fold %d 的折 hash 与记录内容不一致（记录被改过）", fold.Index)
		}
	}
	want := summarizeWFARecords(run.Records)
	if !reflect.DeepEqual(want, run.Summary) {
		return wfaMismatch("汇总与逐折记录重算不一致：记录 %+v，重算 %+v", run.Summary, want)
	}
	return nil
}

// validateWFAFoldPlan 检查一折计划的形状：窗口端点齐全且不倒序。
func validateWFAFoldPlan(fold WFAFoldPlan) error {
	if fold.Index < 0 {
		return invalidf("fold index must not be negative: %d", fold.Index)
	}
	if strings.TrimSpace(fold.Train.Start) == "" || strings.TrimSpace(fold.Train.End) == "" ||
		strings.TrimSpace(fold.Test.Start) == "" || strings.TrimSpace(fold.Test.End) == "" {
		return &IncompleteError{Missing: "fold_windows", Detail: fmt.Sprintf("fold %d 的训练 / 测试区间缺端点", fold.Index)}
	}
	if fold.Train.Start > fold.Train.End {
		return invalidf("fold %d train interval is reversed: %s..%s", fold.Index, fold.Train.Start, fold.Train.End)
	}
	if fold.Test.Start > fold.Test.End {
		return invalidf("fold %d test interval is reversed: %s..%s", fold.Index, fold.Test.Start, fold.Test.End)
	}
	return nil
}

// validateWFAReceipt 要求回执与「实际下发的请求」逐字段一致。
func validateWFAReceipt(request WFAFoldRequest, receipt WFAFoldReceipt) error {
	if receipt == (WFAFoldReceipt{}) {
		return wfaMismatch("fold %d 的执行器没有回执：无法证明这一折真的收到过该请求", request.FoldIndex)
	}
	if receipt.FoldIndex != request.FoldIndex {
		return wfaMismatch("fold %d 的回执折号是 %d", request.FoldIndex, receipt.FoldIndex)
	}
	if receipt.Train != request.Train || receipt.Test != request.Test {
		return wfaMismatch("fold %d 的回执区间与收到的请求不一致", request.FoldIndex)
	}
	wantParams, err := hashJSON(request.Params)
	if err != nil {
		return err
	}
	if receipt.ParamsHash != wantParams {
		return wfaMismatch("fold %d 的回执参数 hash 与收到的请求不一致", request.FoldIndex)
	}
	if receipt.DatasetSnapshotHash != request.Snapshot.DatasetSnapshotHash {
		return wfaMismatch("fold %d 的回执快照 hash 与收到的请求不一致", request.FoldIndex)
	}
	return nil
}

// validateWFAFoldRecord 检查一折记录的结论语义（身份、指标、原因）。
func validateWFAFoldRecord(record WFAFoldRecord) error {
	switch record.Status {
	case WFAFoldCompleted:
		if !record.Request.Snapshot.DataVersionRegistered {
			return wfaMismatch("fold %d 标 completed 但 data_version_registered=false：未登记身份不得声称跑过", record.Request.FoldIndex)
		}
		if strings.TrimSpace(record.Request.Snapshot.DatasetSnapshotHash) == "" {
			return wfaMismatch("fold %d 标 completed 但缺 dataset_snapshot_hash：无身份不得声称可重放", record.Request.FoldIndex)
		}
		if record.Metrics == nil {
			return wfaMismatch("fold %d 标 completed 却没有指标", record.Request.FoldIndex)
		}
		for _, item := range []struct {
			name  string
			value float64
		}{
			{"sharpe_ratio", record.Metrics.SharpeRatio},
			{"total_return", record.Metrics.TotalReturn},
			{"max_drawdown", record.Metrics.MaxDrawdown},
		} {
			if math.IsNaN(item.value) || math.IsInf(item.value, 0) {
				return wfaMismatch("fold %d 的 %s 非有限数", record.Request.FoldIndex, item.name)
			}
		}
	case WFAFoldUnusable:
		if strings.TrimSpace(record.Reason) == "" {
			return wfaMismatch("fold %d 标不可用但没写原因", record.Request.FoldIndex)
		}
		if record.Metrics != nil {
			return wfaMismatch("fold %d 标不可用却带指标：不可用折不产数", record.Request.FoldIndex)
		}
		if len(record.Trades) != 0 {
			return wfaMismatch("fold %d 标不可用却带交易", record.Request.FoldIndex)
		}
	default:
		return wfaMismatch("fold %d 的状态 %q 未定义", record.Request.FoldIndex, record.Status)
	}
	return nil
}

// hashFoldRecord 计算该折的 hash：覆盖请求、回执、结论、指标与交易。
func hashFoldRecord(record WFAFoldRecord) (string, error) {
	return hashJSON(struct {
		Request WFAFoldRequest  `json:"request"`
		Receipt WFAFoldReceipt  `json:"receipt"`
		Status  WFAFoldStatus   `json:"status"`
		Reason  string          `json:"reason"`
		Metrics *WFAFoldMetrics `json:"metrics"`
		Trades  []WFATrade      `json:"trades"`
	}{
		Request: record.Request,
		Receipt: record.Receipt,
		Status:  record.Status,
		Reason:  record.Reason,
		Metrics: record.Metrics,
		Trades:  record.Trades,
	})
}

// summarizeWFARecords 由逐折记录重算汇总。
func summarizeWFARecords(records []WFAFoldRecord) WFASummary {
	summary := WFASummary{Folds: len(records), UnusableFolds: []WFAUnusableFold{}}
	for _, record := range records {
		switch record.Status {
		case WFAFoldCompleted:
			summary.Completed++
			summary.Trades += len(record.Trades)
		case WFAFoldUnusable:
			summary.Unusable++
			summary.UnusableFolds = append(summary.UnusableFolds, WFAUnusableFold{
				Fold:   record.Request.FoldIndex,
				Reason: record.Reason,
			})
		}
	}
	return summary
}

// cloneWFAFoldPlans 深拷贝计划，避免调用方事后修改把记录悄悄改掉。
func cloneWFAFoldPlans(folds []WFAFoldPlan) []WFAFoldPlan {
	out := make([]WFAFoldPlan, len(folds))
	for i, fold := range folds {
		out[i] = fold
		out[i].Params = cloneWFAParams(fold.Params)
	}
	return out
}

func cloneWFAParams(params map[string]float64) map[string]float64 {
	if params == nil {
		return nil
	}
	out := make(map[string]float64, len(params))
	for key, value := range params {
		out[key] = value
	}
	return out
}

// wfaMismatch 构造统一的记录不符错误。
func wfaMismatch(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrWFARecordMismatch, fmt.Sprintf(format, args...))
}

// WFAVerification 是证据用例另行做过的两项检查（渲染用，不参与计算）。
type WFAVerification struct {
	VerifiedFolds   int
	ReplayedFolds   int
	ReplayIdentical bool
}

// RenderWFAReport 渲染 `reports/v2/E-V27-2/wfa.md`。
//
// 报告头必须是这一批的真实数字（几只折、多少笔、哪些折不可用及原因），
// 不能只给汇总 Sharpe。
func RenderWFAReport(run WFARun, verification WFAVerification) string {
	var b strings.Builder
	b.WriteString("# E-V27-2 · 滚动前向测试逐折记录（analytics 腿）\n\n")
	b.WriteString("> 实测产物：由 `go test ./internal/analysis -run TestWFARecord -count=1` 生成；\n")
	b.WriteString("> 生成方式：在确定性合成收益序列（固定公式、无随机数）上按折叠计划逐折下发请求，记录执行器回执与逐折结果，再由 `VerifyWFARecords` 四层逐项回验；\n")
	b.WriteString("> 数字来自本次真实运行，不是从汇总报告反推。重录走 `ANALYTICS_UPDATE_V2_REPORTS=1`。\n\n")

	b.WriteString("## 本批数字（实测）\n\n")
	b.WriteString(fmt.Sprintf("- 折数：%s（完成 %s / 不可用 %s）\n",
		wfaInt(run.Summary.Folds), wfaInt(run.Summary.Completed), wfaInt(run.Summary.Unusable)))
	b.WriteString(fmt.Sprintf("- 交易：%s 笔（只落在 completed 折；unusable 折不产交易）\n", wfaInt(run.Summary.Trades)))
	b.WriteString("- 不可用折：" + renderWFAUnusableHeader(run.Summary.UnusableFolds) + "\n")

	b.WriteString("\n## 判据：每一折记录都对应真实的那一次运行\n\n")
	b.WriteString("四层逐项比对（`VerifyWFARecords`），任一处不符即 `ErrWFARecordMismatch`、不产报告：\n\n")
	b.WriteString("| 层 | 来源 | 本次 |\n|---|---|---|\n")
	b.WriteString(fmt.Sprintf("| 折叠计划 plan | core 的 `WalkForwardSpec`（本仓只消费） | %s 折 |\n", wfaInt(len(run.Plan))))
	b.WriteString(fmt.Sprintf("| 执行器回执 received | runner 收到请求时产出，不由计划推定 | %s 条 |\n", wfaInt(len(run.Received))))
	b.WriteString(fmt.Sprintf("| 逐折记录 records | request（= 实际下发）+ receipt（= 回执日志）+ 结果 + 折 hash | %s 条 |\n", wfaInt(len(run.Records))))
	b.WriteString(fmt.Sprintf("| 汇总 summary | 由 records 重算后与记录内汇总比对 | %s 折 / %s 笔 |\n",
		wfaInt(run.Summary.Folds), wfaInt(run.Summary.Trades)))
	b.WriteString(fmt.Sprintf("\n- `verified_folds`：%s/%s；`replayed_folds`：%s/%s（同计划重跑，逐折 hash 全部相同：`%t`）。\n",
		wfaInt(verification.VerifiedFolds), wfaInt(len(run.Records)),
		wfaInt(verification.ReplayedFolds), wfaInt(len(run.Records)), verification.ReplayIdentical))
	b.WriteString("- 折 hash 覆盖 request + receipt + 状态 + 指标 + 交易：改任何一个字段都会让该折判红，不能靠改汇总掩盖。\n")

	b.WriteString("\n## 逐折记录（实测）\n\n")
	b.WriteString("| 折 | 训练区间 | 测试区间 | 参数 | 快照 hash | 身份 | Sharpe | 总收益 | 最大回撤 | 交易 | 折 hash | 状态 |\n")
	b.WriteString("|---|---|---|---|---|---|---|---|---|---|---|---|\n")
	for _, record := range run.Records {
		b.WriteString(renderWFAFoldRow(record))
	}

	b.WriteString("\n## 不可用折（如实记录，不删行）\n\n")
	if len(run.Summary.UnusableFolds) == 0 {
		b.WriteString("- 无：本批每一折都完成并产出指标。\n")
	} else {
		for _, item := range run.Summary.UnusableFolds {
			b.WriteString(fmt.Sprintf("- `fold %d`：%s\n", item.Fold, item.Reason))
		}
	}

	b.WriteString("\n## 边界\n\n")
	b.WriteString("- 折叠归 core `pkg/backtest/walkforward`（I-V27.P1/P2/P3）；本仓只消费计划，不重算窗口、purge / embargo 与锁。\n")
	b.WriteString("- 收益序列是确定性合成夹具（固定公式、无随机数），**不是市场数据**；本报告证明记录链路与真实运行一致，不构成策略 OOS 收益结论（后者归 I-V27.P5 / E-V27-3）。\n")
	b.WriteString("- 身份未登记 / 缺 `dataset_snapshot_hash` 的折记 `unusable`：不产指标、不参与汇总交易，也不声称可重放。\n")
	return b.String()
}

// renderWFAUnusableHeader 把不可用折压成报告头的一行。
func renderWFAUnusableHeader(folds []WFAUnusableFold) string {
	if len(folds) == 0 {
		return "无"
	}
	parts := make([]string, 0, len(folds))
	for _, item := range folds {
		parts = append(parts, fmt.Sprintf("`fold %d`（%s）", item.Fold, item.Reason))
	}
	return strings.Join(parts, "；")
}

// renderWFAFoldRow 渲染逐折一行；不可用折的指标留「—」，不拿 0 顶替。
func renderWFAFoldRow(record WFAFoldRecord) string {
	sharpe, totalReturn, maxDD, trades := "—", "—", "—", "—"
	if record.Metrics != nil {
		sharpe = wfaFloat(record.Metrics.SharpeRatio)
		totalReturn = wfaFloat(record.Metrics.TotalReturn)
		maxDD = wfaFloat(record.Metrics.MaxDrawdown)
		trades = wfaInt(len(record.Trades))
	} else {
		trades = wfaInt(0)
	}
	registered := "未登记"
	if record.Request.Snapshot.DataVersionRegistered {
		registered = "已登记"
	}
	return fmt.Sprintf("| %d | %s..%s | %s..%s | %s | `%s` | %s | %s | %s | %s | %s | `%s` | %s |\n",
		record.Request.FoldIndex,
		record.Request.Train.Start, record.Request.Train.End,
		record.Request.Test.Start, record.Request.Test.End,
		renderWFAParams(record.Request.Params),
		shortWFAHash(record.Request.Snapshot.DatasetSnapshotHash),
		registered, sharpe, totalReturn, maxDD, trades,
		shortWFAHash(record.Hash), record.Status)
}

// renderWFAParams 按参数名排序渲染（不依赖 map 遍历顺序）。
func renderWFAParams(params map[string]float64) string {
	if len(params) == 0 {
		return "—"
	}
	keys := make([]string, 0, len(params))
	for key := range params {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, fmt.Sprintf("%s=%g", key, params[key]))
	}
	return strings.Join(parts, ", ")
}

// shortWFAHash 在表格里截断 hash；全长值见 metrics.json 的 fold_hashes。
func shortWFAHash(hash string) string {
	if hash == "" {
		return "—"
	}
	if len(hash) <= 12 {
		return hash
	}
	return hash[:12] + "…"
}

// wfaInt 让报告里的整数排版稳定。
func wfaInt(v int) string { return fmt.Sprintf("%d", v) }

// wfaFloat 统一小数位，避免浮点尾巴在报告里抖动。
func wfaFloat(v float64) string { return fmt.Sprintf("%.4f", v) }
