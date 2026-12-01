package analysis

// V-27.P3 报告出口（analytics 腿）：把编排父作业的逐窗指标汇成一份**内容寻址**报告。
//
// 分工先说清（这是本文件存在的理由）：
//
//	编排（tellurion-orchestration）  跑 WFA：拆 window → 起 train / test 子 run → 汇总逐窗结论
//	core（tellurion）                `POST /api/walkforward/metrics`：唯一的指标口径
//	本仓                            读父记录 → 读逐腿结果 → 调 core 拿汇总 → 组装报告 → 落库 → 写回坐标
//
// 所以本文件里**没有任何指标算法**：`avg_test_sharpe` / `pass_rate` / `overfit_score`
// 全部是 core 回执的原样镜像（`WalkForwardMetricsSummary`），逐窗四值是 run 结果里
// 上游已算的值。本仓只负责「组装 + 哈希 + 判据」，第二个 `overfit_score` 实现就是
// 两套口径的开端。
//
// 三条纪律（改这里之前先读）：
//  1. **半份结果不出报告**：父作业未终态、有窗 pending / invalid / failed 一律拒绝，
//     并点名折号；不拿「已跑完的那几窗」凑一份样本外报告。
//  2. **同值重放幂等、换一份 409**：报告 `report_id` 由父身份 + 逐窗输入派生；写回
//     编排父记录时同值 200、异值 409 `report_conflict`——那是刻意的不可覆盖语义，
//     不重试、不覆盖、不删掉已按内容寻址落库的新报告。
//  3. **父记录只存坐标**：`report_ref` 指向本仓 `analysis.reports` 里的这份报告，
//     `report_hash` 是报告体的规范化指纹；父记录里不放指标内容。

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

const (
	// WalkForwardCaliber 是报告体形状的口径版本（改报告体形状 ⇒ 升版本 + 改文档）。
	WalkForwardCaliber = "walkforward.oos.v1"
	// WalkForwardMetricsSource 标注汇总数字的来源：core 的聚合端点。
	// 它不是版本号，是「这些数不是本仓算的」的证据。
	WalkForwardMetricsSource = "core:/api/walkforward/metrics"
	// walkForwardReportRefScheme 是父记录里 report_ref 的 scheme；
	// 后面直接拼 report_id（内容寻址，取内容用 GET /api/analysis/reports/{id}）。
	walkForwardReportRefScheme = "analysis://walkforward-reports/"
	// walkForwardParentKind 是父记录里 WFA 作业的 kind（与编排同一词表）。
	walkForwardParentKind = "walkforward"
)

// WalkForwardWindowRecord 是报告体里的一窗：run 坐标 + 递交给 core 的四值原样。
//
// 四值全部来自 run 结果里**上游已算**的指标，本仓只搬运：不重算回撤、不重算
// sharpe，也不为了「看起来完整」把缺值填 0（缺值的窗在更早的判据里已被拒绝）。
type WalkForwardWindowRecord struct {
	Window          int     `json:"window"`
	TrainRunID      string  `json:"train_run_id"`
	TestRunID       string  `json:"test_run_id"`
	TrainSharpe     float64 `json:"train_sharpe"`
	TestSharpe      float64 `json:"test_sharpe"`
	TestReturn      float64 `json:"test_return"`
	TestMaxDrawdown float64 `json:"test_max_drawdown"`
}

// WalkForwardPayload 是 walkforward 报告体（completed 时才落库）。
//
// 字段序固定、无 map（除 `test_window_lock` 的原始字节）：同一份输入必然序列化成
// 同一串字节 —— `report_hash` 就是这串字节的 sha256，内容寻址要的就是这个性质。
type WalkForwardPayload struct {
	ParentJobID string `json:"parent_job_id"`
	PlanHash    string `json:"plan_hash"`
	OOSStatus   string `json:"oos_status"`
	OOSValid    bool   `json:"oos_valid"`
	// TestWindowLock 是 core 签发的测试窗锁**规范化后**的形状（键序固定、数字按
	// json.Number 保真）。不用 `json.RawMessage`：JSONB 会重排对象内的键序，原始字节
	// 一过库就变，指纹会在重放时漂移——那会让父记录把同值重放误判成「换了一份」。
	TestWindowLock any                       `json:"test_window_lock,omitempty"`
	Caliber        string                    `json:"caliber"`
	MetricsSource  string                    `json:"metrics_source"`
	Windows        []WalkForwardWindowRecord `json:"windows"`
	Summary        WalkForwardMetricsSummary `json:"summary"`
}

// WalkForwardSubmission 是报告出口的回执：已存报告 + 写回父记录的坐标。
//
// ReportRef / ReportHash 是**写回成功后**的值，调用方不必自己去拼。
type WalkForwardSubmission struct {
	Report      Report
	ParentJobID string
	ReportRef   string
	ReportHash  string
}

// WalkForwardReportRef 由 report_id 派生父记录里的报告指针。
func WalkForwardReportRef(reportID string) string {
	return walkForwardReportRefScheme + reportID
}

// WalkForwardReportHash 计算报告体的规范化指纹。
//
// 口径是「结构体 canonical 再哈希」而不是「直接哈希落库字节」：`analysis.reports.body`
// 是 JSONB，读写一轮会重排键序、重写数字格式，直接哈希存储字节会让**同一份报告**在
// 重放时算出另一个指纹 —— 父记录那边就会把一次合法的同值重放当成「换了一份」而 409。
func WalkForwardReportHash(payload WalkForwardPayload) (string, error) {
	return hashJSON(payload)
}

// WalkForwardReportHashFromBody 对**已存报告体**做同一口径的指纹。
//
// 反解回 `WalkForwardPayload` 再哈希：JSONB 的键序 / 数字格式差异在这一步被结构体
// 与 `UseNumber` 重新规范化掉，重放与首次写入必然同值。
func WalkForwardReportHashFromBody(body json.RawMessage) (string, error) {
	var payload WalkForwardPayload
	if err := decodeWalkForwardPayload(body, &payload); err != nil {
		return "", fmt.Errorf("walkforward report body is not decodable: %w", err)
	}
	return WalkForwardReportHash(payload)
}

// decodeWalkForwardPayload 用 `UseNumber` 解码：锁里的整数按字面保留，避免
// float64 往返把它改写成 `1e+03` 之类的形式（那会让指纹在重放时漂移）。
func decodeWalkForwardPayload(raw []byte, dst *WalkForwardPayload) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	return dec.Decode(dst)
}

// canonicalWalkForwardLock 把 core 的锁原字节折成规范化形状：对象键序由
// `encoding/json` 按字典序重排、数字保留字面。空锁返回 nil（`omitempty` 会省略）。
func canonicalWalkForwardLock(raw json.RawMessage) (any, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var lock any
	if err := dec.Decode(&lock); err != nil {
		return nil, fmt.Errorf("%w: 父记录的 test_window_lock 解不开: %v", ErrDependencyUnavailable, err)
	}
	return lock, nil
}

// ValidateWalkForwardParent 判定父作业能不能出这份报告。
//
// 判据顺序是刻意的：先「是不是 WFA 父作业」→ 再「是否终态」→ 再「汇总是否落定」→
// 最后逐窗。逐窗里 pending 与 invalid / failed **分开报**：前者是「还没跑完」，
// 后者是「跑完了但这一窗不能用」——对调用方的处置完全不同，合并成一个错误会让人
// 以为再等等就好了。
func ValidateWalkForwardParent(parent WalkForwardParent) error {
	if strings.TrimSpace(parent.ParentJobID) == "" {
		return &IncompleteError{Missing: "walkforward_windows", Detail: "父记录没有 parent_job_id，无法归属报告"}
	}
	if parent.Kind != walkForwardParentKind {
		return invalidf("parent %s kind is %q, want %q (batch 父作业没有逐窗指标)",
			parent.ParentJobID, parent.Kind, walkForwardParentKind)
	}
	switch parent.Status {
	case "completed", "invalid", "failed":
	default:
		return &IncompleteError{
			Missing: "walkforward_windows",
			Detail:  fmt.Sprintf("父作业 %s 还在 %s：未到终态不出报告（不拿跑完的那几窗凑样本外报告）", parent.ParentJobID, parent.Status),
		}
	}
	if !parent.HasSummary || len(parent.Windows) == 0 {
		return &IncompleteError{
			Missing: "walkforward_windows",
			Detail:  fmt.Sprintf("父作业 %s 没有逐窗汇总（summary.Windows 为空）", parent.ParentJobID),
		}
	}
	if parent.Total != len(parent.Windows) {
		return &IncompleteError{
			Missing: "walkforward_windows",
			Detail:  fmt.Sprintf("父作业 %s 计划 %d 窗，汇总只有 %d 窗", parent.ParentJobID, parent.Total, len(parent.Windows)),
		}
	}

	var pending, failed, invalid []int
	for _, window := range parent.Windows {
		if window.Window < 1 {
			return invalidf("parent %s has a window numbered %d (窗号从 1 起)", parent.ParentJobID, window.Window)
		}
		if strings.TrimSpace(window.TrainRunID) == "" || strings.TrimSpace(window.TestRunID) == "" {
			pending = append(pending, window.Window)
			continue
		}
		if window.Status == "completed" &&
			window.TrainStatus == ResultCompleted && window.TestStatus == ResultCompleted {
			continue
		}
		switch window.Status {
		case "failed":
			failed = append(failed, window.Window)
		case "invalid":
			invalid = append(invalid, window.Window)
		default:
			pending = append(pending, window.Window)
		}
	}

	if len(pending) > 0 {
		return &IncompleteError{
			Missing: "walkforward_windows",
			Detail:  "还没跑完的窗：" + walkForwardFoldList(pending),
		}
	}
	if len(failed) > 0 {
		return &FailedError{Message: "父作业有 failed 窗，半份结果不出报告：" + walkForwardFoldList(failed)}
	}
	if len(invalid) > 0 {
		return &InvalidReasonsError{Reasons: walkForwardInvalidReasons(parent.Windows, invalid)}
	}
	return nil
}

// walkForwardInvalidReasons 逐窗点名「哪一段 invalid」，进 wire 的 invalid_reasons。
func walkForwardInvalidReasons(windows []WalkForwardWindow, folds []int) []string {
	reasons := make([]string, 0, len(folds))
	for _, fold := range folds {
		for _, window := range windows {
			if window.Window != fold {
				continue
			}
			reasons = append(reasons, fmt.Sprintf("window %d: train %s / test %s",
				fold, walkForwardLegLabel(window.TrainStatus), walkForwardLegLabel(window.TestStatus)))
			break
		}
	}
	return reasons
}

// walkForwardLegLabel 把 K9 三值渲染成报告里的词；空值写「未回报」而不是空白。
func walkForwardLegLabel(status ResultStatus) string {
	if status == "" {
		return "未回报"
	}
	return string(status)
}

// walkForwardFoldList 把窗号压成「window 2、window 5」。
func walkForwardFoldList(folds []int) string {
	parts := make([]string, 0, len(folds))
	for _, fold := range folds {
		parts = append(parts, fmt.Sprintf("window %d", fold))
	}
	return strings.Join(parts, "、")
}

// wrapWalkForwardLeg 把逐腿读取失败折算成「点名窗 + 腿 + run」的拒绝原因。
//
// 语义保持 K9 原样（invalid / failed / incomplete 三者不合并），只在错误里补上坐标：
// 只说「run xyz 无效」，读的人还得自己回去查它是第几窗的哪一段。
func wrapWalkForwardLeg(window int, leg, runID string, err error) error {
	var incomplete *IncompleteError
	if errors.As(err, &incomplete) {
		return &IncompleteError{
			Missing: incomplete.Missing,
			Detail:  fmt.Sprintf("window %d %s run %s: %s", window, leg, runID, incomplete.Detail),
		}
	}
	var invalid *InvalidReasonsError
	if errors.As(err, &invalid) {
		reasons := make([]string, 0, len(invalid.Reasons))
		for _, reason := range invalid.Reasons {
			reasons = append(reasons, fmt.Sprintf("window %d %s run %s: %s", window, leg, runID, reason))
		}
		return &InvalidReasonsError{Reasons: reasons}
	}
	if errors.Is(err, ErrRunInvalid) {
		return &InvalidReasonsError{Reasons: []string{
			fmt.Sprintf("window %d %s run %s: invalid", window, leg, runID),
		}}
	}
	if errors.Is(err, ErrRunFailed) {
		return &FailedError{Message: fmt.Sprintf("window %d %s run %s: %s", window, leg, runID, err.Error())}
	}
	if errors.Is(err, ErrRunNotFound) {
		return &IncompleteError{
			Missing: "walkforward_windows",
			Detail:  fmt.Sprintf("window %d %s run %s 不存在", window, leg, runID),
		}
	}
	return err
}
