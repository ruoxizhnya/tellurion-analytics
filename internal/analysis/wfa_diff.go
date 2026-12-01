package analysis

// I-V27.P5/P6（E-V27-3）：两次 WFA 的差异比较与 rolling 重算一致性。
//
// 两条判据：
//  1. 差异必须**分开**两类——「折窗口变了」（切分 / 日历 / 隔离带改了，结论不可直接比）
//     与「折结果变了」（同一窗口，参数 / 数据身份 / 指标 / 交易变了）。混在一起，
//     人分不清是口径变了还是结论变了。
//  2. rolling 只追加数据后，复用的旧折必须与全量重算**逐字节一致**；不一致要点名
//     哪一折、差在哪个字段，而不是给一句「大致一致」。

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
)

const (
	// WFADiffCaliber 是差异比较的口径版本。
	WFADiffCaliber = "wfa.diff.v1"
	// DefaultWFADiffSharpeThreshold 是「差异过大标可疑」的默认阈值（|ΔSharpe|）。
	DefaultWFADiffSharpeThreshold = 3.0
	// WFASummaryCaliber 是 OOS 汇总的口径版本。
	WFASummaryCaliber = "wfa.oos.v1"
)

var (
	// ErrWFARollingRecompute 表示 rolling 追加后的旧折与全量重算不一致。
	ErrWFARollingRecompute = errors.New("rolling recompute disagrees with full recompute")
	// ErrWFARollingPrefixChanged 表示追加计划改动了既有折的窗口 / 参数 / 快照身份：
	// 旧折不能复用，必须全量重算（静默复用等于拿旧口径冒充新口径）。
	ErrWFARollingPrefixChanged = errors.New("rolling recompute prefix changed: full recompute required")
)

// WFAFoldChangeKind 是一折在两次运行之间的变化类别。
type WFAFoldChangeKind string

const (
	// WFAFoldUnchanged 表示窗口、参数、身份、结论与指标都没变。
	WFAFoldUnchanged WFAFoldChangeKind = "unchanged"
	// WFAFoldWindowChanged 表示折窗口变了（训练 / 测试区间不同）：退出可比集合。
	WFAFoldWindowChanged WFAFoldChangeKind = "window_changed"
	// WFAFoldResultChanged 表示同一窗口下结果变了（参数 / 快照身份 / 状态 / 指标 / 交易）。
	WFAFoldResultChanged WFAFoldChangeKind = "result_changed"
	// WFAFoldAdded 表示本次新增的折。
	WFAFoldAdded WFAFoldChangeKind = "added"
	// WFAFoldRemoved 表示本次消失的折。
	WFAFoldRemoved WFAFoldChangeKind = "removed"
)

// WFAFieldDelta 是一个字段的前后值（差异可读、可复核）。
type WFAFieldDelta struct {
	Field  string `json:"field"`
	Before string `json:"before"`
	After  string `json:"after"`
}

// WFAFoldDiff 是一折的差异结论。
type WFAFoldDiff struct {
	Fold            int               `json:"fold"`
	Kind            WFAFoldChangeKind `json:"kind"`
	WindowChanged   bool              `json:"window_changed"`
	ParamsChanged   bool              `json:"params_changed"`
	SnapshotChanged bool              `json:"snapshot_changed"`
	StatusChanged   bool              `json:"status_changed"`
	MetricsChanged  bool              `json:"metrics_changed"`
	TradesChanged   bool              `json:"trades_changed"`
	HasSharpeBefore bool              `json:"has_sharpe_before"`
	HasSharpeAfter  bool              `json:"has_sharpe_after"`
	SharpeBefore    float64           `json:"sharpe_before"`
	SharpeAfter     float64           `json:"sharpe_after"`
	SharpeDelta     float64           `json:"sharpe_delta"`
	TradesBefore    int               `json:"trades_before"`
	TradesAfter     int               `json:"trades_after"`
	Suspicious      bool              `json:"suspicious"`
	Fields          []WFAFieldDelta   `json:"fields"`
}

// WFADiff 是两次 WFA 的完整差异。
type WFADiff struct {
	PreviousRunID    string        `json:"previous_run_id"`
	CurrentRunID     string        `json:"current_run_id"`
	Caliber          string        `json:"caliber"`
	Threshold        float64       `json:"threshold"`
	Folds            []WFAFoldDiff `json:"folds"`
	Unchanged        []int         `json:"unchanged"`
	WindowChanged    []int         `json:"window_changed"`
	ResultChanged    []int         `json:"result_changed"`
	Added            []int         `json:"added"`
	Removed          []int         `json:"removed"`
	Improved         []int         `json:"improved"`
	Regressed        []int         `json:"regressed"`
	Suspicious       []int         `json:"suspicious"`
	ComparableFolds  int           `json:"comparable_folds"`
	MeanSharpeBefore float64       `json:"mean_sharpe_before"`
	MeanSharpeAfter  float64       `json:"mean_sharpe_after"`
	MeanSharpeDelta  float64       `json:"mean_sharpe_delta"`
	TradesBefore     int           `json:"trades_before"`
	TradesAfter      int           `json:"trades_after"`
	TradesDelta      int           `json:"trades_delta"`
	CompletedBefore  int           `json:"completed_before"`
	CompletedAfter   int           `json:"completed_after"`
	UnusableBefore   int           `json:"unusable_before"`
	UnusableAfter    int           `json:"unusable_after"`
}

// DiffWFARuns 比较两次 WFA 的逐折记录。
//
// 两边的运行都必须先通过 `VerifyWFARecords`：拿两份本身不成立的记录做差异，
// 结论会跟着一起假。
func DiffWFARuns(previous, current WFARun, threshold float64) (WFADiff, error) {
	if err := VerifyWFARecords(previous); err != nil {
		return WFADiff{}, fmt.Errorf("上一次运行不成立：%w", err)
	}
	if err := VerifyWFARecords(current); err != nil {
		return WFADiff{}, fmt.Errorf("本次运行不成立：%w", err)
	}
	if threshold <= 0 {
		threshold = DefaultWFADiffSharpeThreshold
	}

	diff := WFADiff{
		PreviousRunID:   previous.RunID,
		CurrentRunID:    current.RunID,
		Caliber:         WFADiffCaliber,
		Threshold:       threshold,
		CompletedBefore: previous.Summary.Completed,
		CompletedAfter:  current.Summary.Completed,
		UnusableBefore:  previous.Summary.Unusable,
		UnusableAfter:   current.Summary.Unusable,
		TradesBefore:    previous.Summary.Trades,
		TradesAfter:     current.Summary.Trades,
		TradesDelta:     current.Summary.Trades - previous.Summary.Trades,
	}

	prevByFold := wfaRecordsByFold(previous.Records)
	curByFold := wfaRecordsByFold(current.Records)
	folds := make([]int, 0, len(prevByFold)+len(curByFold))
	seen := map[int]bool{}
	for fold := range prevByFold {
		seen[fold] = true
		folds = append(folds, fold)
	}
	for fold := range curByFold {
		if !seen[fold] {
			folds = append(folds, fold)
		}
	}
	sort.Ints(folds)

	sharpeBefore, sharpeAfter := 0.0, 0.0
	for _, fold := range folds {
		before, okBefore := prevByFold[fold]
		after, okAfter := curByFold[fold]
		var entry WFAFoldDiff
		switch {
		case okBefore && okAfter:
			entry = diffFoldRecords(before, after)
			entry.Suspicious = entry.Kind != WFAFoldWindowChanged && entry.HasSharpeBefore && entry.HasSharpeAfter &&
				math.Abs(entry.SharpeDelta) > threshold
			if entry.Kind == WFAFoldUnchanged {
				diff.Unchanged = append(diff.Unchanged, fold)
			} else if entry.Kind == WFAFoldWindowChanged {
				diff.WindowChanged = append(diff.WindowChanged, fold)
			} else {
				diff.ResultChanged = append(diff.ResultChanged, fold)
			}
			// 「好在哪 / 差在哪」只在同窗口且两边都有指标时比较；窗口变了不参与。
			if entry.Kind != WFAFoldWindowChanged && entry.HasSharpeBefore && entry.HasSharpeAfter {
				diff.ComparableFolds++
				sharpeBefore += entry.SharpeBefore
				sharpeAfter += entry.SharpeAfter
				if entry.SharpeDelta > 0 {
					diff.Improved = append(diff.Improved, fold)
				} else if entry.SharpeDelta < 0 {
					diff.Regressed = append(diff.Regressed, fold)
				}
			}
		case okAfter:
			entry = WFAFoldDiff{Fold: fold, Kind: WFAFoldAdded, HasSharpeAfter: after.Metrics != nil, SharpeAfter: wfaSharpeOf(after), TradesAfter: len(after.Trades)}
			diff.Added = append(diff.Added, fold)
		default:
			entry = WFAFoldDiff{Fold: fold, Kind: WFAFoldRemoved, HasSharpeBefore: before.Metrics != nil, SharpeBefore: wfaSharpeOf(before), TradesBefore: len(before.Trades)}
			diff.Removed = append(diff.Removed, fold)
		}
		if entry.Suspicious {
			diff.Suspicious = append(diff.Suspicious, fold)
		}
		diff.Folds = append(diff.Folds, entry)
	}
	if diff.ComparableFolds > 0 {
		diff.MeanSharpeBefore = sharpeBefore / float64(diff.ComparableFolds)
		diff.MeanSharpeAfter = sharpeAfter / float64(diff.ComparableFolds)
		diff.MeanSharpeDelta = diff.MeanSharpeAfter - diff.MeanSharpeBefore
	}
	return diff, nil
}

// VerifyRollingRecompute 检查 rolling（复用旧折 + 只跑新折）与全量重算是否逐折一致。
//
// 一致的标准是逐折 hash 相同；不一致时按字段给出 before / after 并点名折号。
func VerifyRollingRecompute(full, rolling WFARun) error {
	if err := VerifyWFARecords(full); err != nil {
		return fmt.Errorf("全量重算不成立：%w", err)
	}
	if err := VerifyWFARecords(rolling); err != nil {
		return fmt.Errorf("rolling 运行不成立：%w", err)
	}
	if len(rolling.Plan) > len(full.Plan) {
		return fmt.Errorf("%w: rolling 有 %d 折，全量重算只有 %d 折", ErrWFARollingRecompute, len(rolling.Plan), len(full.Plan))
	}
	var mismatches []string
	for i := range rolling.Records {
		fullRecord := full.Records[i]
		rollingRecord := rolling.Records[i]
		if fullRecord.Hash == rollingRecord.Hash {
			continue
		}
		delta := diffFoldRecords(fullRecord, rollingRecord)
		mismatches = append(mismatches, fmt.Sprintf("fold %d 差在 %s", rollingRecord.Request.FoldIndex, renderWFAFieldDeltas(delta.Fields)))
	}
	if len(mismatches) > 0 {
		return fmt.Errorf("%w: %s", ErrWFARollingRecompute, strings.Join(mismatches, " | "))
	}
	return nil
}

// RollForwardWFARecords 在既有运行上追加新折：复用旧折记录，只执行新增折。
//
// 前缀（既有折的窗口 / 参数 / 快照身份）必须与上次完全一致；任何改动都返回
// `ErrWFARollingPrefixChanged`，要求全量重算——静默复用等于拿旧折冒充新口径。
func RollForwardWFARecords(ctx context.Context, previous WFARun, extended WFARunSpec, runner WFAFoldRunner) (WFARun, error) {
	if err := VerifyWFARecords(previous); err != nil {
		return WFARun{}, fmt.Errorf("上一次运行不成立：%w", err)
	}
	if runner == nil {
		return WFARun{}, invalidf("wfa fold runner is required")
	}
	if strings.TrimSpace(extended.RunID) == "" {
		return WFARun{}, &IncompleteError{Missing: "run_id", Detail: "rolling 追加必须沿用同一 run_id"}
	}
	if extended.RunID != previous.RunID {
		return WFARun{}, invalidf("rolling 追加的 run_id %q 与上一次 %q 不同：不同研究不能复用旧折", extended.RunID, previous.RunID)
	}
	if len(extended.Folds) <= len(previous.Plan) {
		return WFARun{}, invalidf("追加计划 %d 折，既有 %d 折：没有新折就不是 rolling", len(extended.Folds), len(previous.Plan))
	}

	plan := cloneWFAFoldPlans(extended.Folds)
	for i, fold := range plan {
		if fold.Index != i {
			return WFARun{}, invalidf("fold index %d at position %d: 折叠计划必须从 0 连续编号", fold.Index, i)
		}
		if err := validateWFAFoldPlan(fold); err != nil {
			return WFARun{}, err
		}
	}
	for i := range previous.Plan {
		if delta := wfaPlanDeltas(previous.Plan[i], plan[i]); len(delta) > 0 {
			return WFARun{}, fmt.Errorf("%w: fold %d 的折叠计划变了（%s）", ErrWFARollingPrefixChanged, i, renderWFAFieldDeltas(delta))
		}
	}

	run := WFARun{RunID: extended.RunID, Plan: plan}
	run.Records = append(run.Records, previous.Records...)
	run.Received = append(run.Received, previous.Received...)
	for _, fold := range plan[len(previous.Plan):] {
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

// diffFoldRecords 比较同一折号的两次记录，给出类别与逐字段差异。
func diffFoldRecords(before, after WFAFoldRecord) WFAFoldDiff {
	entry := WFAFoldDiff{
		Fold:         before.Request.FoldIndex,
		TradesBefore: len(before.Trades),
		TradesAfter:  len(after.Trades),
	}
	add := func(field, b, a string) {
		entry.Fields = append(entry.Fields, WFAFieldDelta{Field: field, Before: b, After: a})
	}

	if before.Request.Train != after.Request.Train {
		entry.WindowChanged = true
		add("train.start", before.Request.Train.Start, after.Request.Train.Start)
		add("train.end", before.Request.Train.End, after.Request.Train.End)
	}
	if before.Request.Test != after.Request.Test {
		entry.WindowChanged = true
		add("test.start", before.Request.Test.Start, after.Request.Test.Start)
		add("test.end", before.Request.Test.End, after.Request.Test.End)
	}

	if wfaParamsHash(before.Request.Params) != wfaParamsHash(after.Request.Params) {
		entry.ParamsChanged = true
		beforeFields := len(entry.Fields)
		for _, key := range wfaParamKeys(before.Request.Params, after.Request.Params) {
			b, a := before.Request.Params[key], after.Request.Params[key]
			if b != a {
				add("params."+key, wfaFormatFloat(b), wfaFormatFloat(a))
			}
		}
		if len(entry.Fields) == beforeFields {
			// 键集相同但 hash 不同（nil 与空 map 等）：仍标记参数变了，避免漏报。
			add("params", shortWFAHash(wfaParamsHash(before.Request.Params)), shortWFAHash(wfaParamsHash(after.Request.Params)))
		}
	}

	if before.Request.Snapshot != after.Request.Snapshot {
		entry.SnapshotChanged = true
		add("snapshot.dataset_snapshot_hash", shortWFAHash(before.Request.Snapshot.DatasetSnapshotHash), shortWFAHash(after.Request.Snapshot.DatasetSnapshotHash))
		if before.Request.Snapshot.DataVersion != after.Request.Snapshot.DataVersion {
			add("snapshot.data_version", before.Request.Snapshot.DataVersion, after.Request.Snapshot.DataVersion)
		}
		if before.Request.Snapshot.DataVersionRegistered != after.Request.Snapshot.DataVersionRegistered {
			add("snapshot.data_version_registered", fmt.Sprintf("%t", before.Request.Snapshot.DataVersionRegistered), fmt.Sprintf("%t", after.Request.Snapshot.DataVersionRegistered))
		}
		if before.Request.Snapshot.AsOf != after.Request.Snapshot.AsOf {
			add("snapshot.as_of", before.Request.Snapshot.AsOf, after.Request.Snapshot.AsOf)
		}
	}

	if before.Status != after.Status {
		entry.StatusChanged = true
		add("status", string(before.Status), string(after.Status))
	}
	if before.Reason != after.Reason {
		add("reason", before.Reason, after.Reason)
	}
	if !wfaMetricsEqual(before.Metrics, after.Metrics) {
		entry.MetricsChanged = true
		switch {
		case before.Metrics == nil:
			add("metrics", "—", "有指标")
		case after.Metrics == nil:
			add("metrics", "有指标", "—")
		default:
			add("metrics.sharpe_ratio", wfaFormatFloat(before.Metrics.SharpeRatio), wfaFormatFloat(after.Metrics.SharpeRatio))
			add("metrics.total_return", wfaFormatFloat(before.Metrics.TotalReturn), wfaFormatFloat(after.Metrics.TotalReturn))
			add("metrics.max_drawdown", wfaFormatFloat(before.Metrics.MaxDrawdown), wfaFormatFloat(after.Metrics.MaxDrawdown))
		}
	}
	if !wfaTradesEqual(before.Trades, after.Trades) {
		entry.TradesChanged = true
		add("trades.count", fmt.Sprintf("%d", len(before.Trades)), fmt.Sprintf("%d", len(after.Trades)))
		if len(before.Trades) == len(after.Trades) {
			add("trades.content", wfaTradesJSON(before.Trades), wfaTradesJSON(after.Trades))
		}
	}
	if before.Hash != after.Hash && len(entry.Fields) == 0 {
		add("fold_hash", shortWFAHash(before.Hash), shortWFAHash(after.Hash))
	}

	entry.HasSharpeBefore = before.Metrics != nil
	entry.HasSharpeAfter = after.Metrics != nil
	if entry.HasSharpeBefore {
		entry.SharpeBefore = before.Metrics.SharpeRatio
	}
	if entry.HasSharpeAfter {
		entry.SharpeAfter = after.Metrics.SharpeRatio
	}
	if entry.HasSharpeBefore && entry.HasSharpeAfter {
		entry.SharpeDelta = entry.SharpeAfter - entry.SharpeBefore
	}

	switch {
	case entry.WindowChanged:
		entry.Kind = WFAFoldWindowChanged
	case len(entry.Fields) > 0:
		entry.Kind = WFAFoldResultChanged
	default:
		entry.Kind = WFAFoldUnchanged
	}
	return entry
}

// wfaPlanDeltas 比较两折计划（predecessor → successor），返回变化的字段。
func wfaPlanDeltas(before, after WFAFoldPlan) []WFAFieldDelta {
	var fields []WFAFieldDelta
	add := func(field, b, a string) {
		fields = append(fields, WFAFieldDelta{Field: field, Before: b, After: a})
	}
	if before.Index != after.Index {
		add("fold_index", fmt.Sprintf("%d", before.Index), fmt.Sprintf("%d", after.Index))
	}
	if before.Train != after.Train {
		add("train.start", before.Train.Start, after.Train.Start)
		add("train.end", before.Train.End, after.Train.End)
	}
	if before.Test != after.Test {
		add("test.start", before.Test.Start, after.Test.Start)
		add("test.end", before.Test.End, after.Test.End)
	}
	if wfaParamsHash(before.Params) != wfaParamsHash(after.Params) {
		for _, key := range wfaParamKeys(before.Params, after.Params) {
			b, a := before.Params[key], after.Params[key]
			if b != a {
				add("params."+key, wfaFormatFloat(b), wfaFormatFloat(a))
			}
		}
	}
	if before.Snapshot != after.Snapshot {
		add("snapshot.dataset_snapshot_hash", shortWFAHash(before.Snapshot.DatasetSnapshotHash), shortWFAHash(after.Snapshot.DatasetSnapshotHash))
		if before.Snapshot.DataVersion != after.Snapshot.DataVersion {
			add("snapshot.data_version", before.Snapshot.DataVersion, after.Snapshot.DataVersion)
		}
		if before.Snapshot.DataVersionRegistered != after.Snapshot.DataVersionRegistered {
			add("snapshot.data_version_registered", fmt.Sprintf("%t", before.Snapshot.DataVersionRegistered), fmt.Sprintf("%t", after.Snapshot.DataVersionRegistered))
		}
		if before.Snapshot.AsOf != after.Snapshot.AsOf {
			add("snapshot.as_of", before.Snapshot.AsOf, after.Snapshot.AsOf)
		}
	}
	return fields
}

// renderWFAFieldDeltas 把字段差异压成一段可读文本。
func renderWFAFieldDeltas(fields []WFAFieldDelta) string {
	if len(fields) == 0 {
		return "无字段差异"
	}
	parts := make([]string, 0, len(fields))
	for _, field := range fields {
		parts = append(parts, fmt.Sprintf("%s %s→%s", field.Field, field.Before, field.After))
	}
	return strings.Join(parts, "；")
}

func wfaRecordsByFold(records []WFAFoldRecord) map[int]WFAFoldRecord {
	out := make(map[int]WFAFoldRecord, len(records))
	for _, record := range records {
		out[record.Request.FoldIndex] = record
	}
	return out
}

func wfaParamsHash(params map[string]float64) string {
	hash, err := hashJSON(params)
	if err != nil {
		return "hash_error:" + err.Error()
	}
	return hash
}

func wfaParamKeys(first, second map[string]float64) []string {
	seen := map[string]bool{}
	keys := make([]string, 0, len(first)+len(second))
	for key := range first {
		if !seen[key] {
			seen[key] = true
			keys = append(keys, key)
		}
	}
	for key := range second {
		if !seen[key] {
			seen[key] = true
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	return keys
}

func wfaMetricsEqual(first, second *WFAFoldMetrics) bool {
	if (first == nil) != (second == nil) {
		return false
	}
	if first == nil {
		return true
	}
	return *first == *second
}

func wfaTradesEqual(first, second []WFATrade) bool {
	return wfaTradesJSON(first) == wfaTradesJSON(second)
}

func wfaTradesJSON(trades []WFATrade) string {
	raw, err := json.Marshal(trades)
	if err != nil {
		return "trade_marshal_error:" + err.Error()
	}
	return string(raw)
}

func wfaFormatFloat(value float64) string {
	return fmt.Sprintf("%.6f", value)
}

func wfaSharpeOf(record WFAFoldRecord) float64 {
	if record.Metrics == nil {
		return 0
	}
	return record.Metrics.SharpeRatio
}
