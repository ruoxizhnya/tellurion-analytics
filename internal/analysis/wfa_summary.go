package analysis

// I-V27.P5（E-V27-3）：OOS 分布 / CI / 参数漂移 / 失效折的汇总与报告渲染。
//
// 汇总只从逐折记录重算（`SummarizeWFARun` 先跑 `VerifyWFARecords`），不接受外部
// 传入的「总分」。没有完成的折就没有 OOS 分布：直接 `IncompleteError`，不给空汇总。

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// wfaCILabel 说明 CI 的算法，避免把近似区间当精确置信区间用。
const wfaCILabel = "95% 正态近似（mean ± 1.96·s/√n；n<2 时不可判定）"

// WFAOOSSummary 是一次 WFA 的 OOS 汇总。
type WFAOOSSummary struct {
	Caliber           string            `json:"caliber"`
	Folds             int               `json:"folds"`
	Completed         int               `json:"completed"`
	Unusable          int               `json:"unusable"`
	UsableFolds       []int             `json:"usable_folds"`
	UnusableFolds     []WFAUnusableFold `json:"unusable_folds"`
	Trades            int               `json:"trades"`
	MeanSharpe        float64           `json:"mean_sharpe"`
	MedianSharpe      float64           `json:"median_sharpe"`
	StdSharpe         float64           `json:"std_sharpe"`
	MinSharpe         float64           `json:"min_sharpe"`
	MaxSharpe         float64           `json:"max_sharpe"`
	CILow             float64           `json:"ci_low"`
	CIHigh            float64           `json:"ci_high"`
	CIUnavailable     bool              `json:"ci_unavailable"`
	CILabel           string            `json:"ci_label"`
	MeanTotalReturn   float64           `json:"mean_total_return"`
	WorstDrawdown     float64           `json:"worst_drawdown"`
	ParamDriftFolds   []int             `json:"param_drift_folds"`
	DistinctParamSets int               `json:"distinct_param_sets"`
}

// SummarizeWFARun 由逐折记录重算 OOS 分布、区间、参数漂移与失效折。
func SummarizeWFARun(run WFARun) (WFAOOSSummary, error) {
	if err := VerifyWFARecords(run); err != nil {
		return WFAOOSSummary{}, err
	}
	out := WFAOOSSummary{
		Caliber:       WFASummaryCaliber,
		Folds:         len(run.Records),
		Unusable:      run.Summary.Unusable,
		UnusableFolds: run.Summary.UnusableFolds,
		Trades:        run.Summary.Trades,
		CILabel:       wfaCILabel,
	}
	var sharpes []float64
	paramSets := map[string]bool{}
	previousParams := ""
	for _, record := range run.Records {
		if record.Status != WFAFoldCompleted {
			continue
		}
		out.Completed++
		out.UsableFolds = append(out.UsableFolds, record.Request.FoldIndex)
		sharpes = append(sharpes, record.Metrics.SharpeRatio)
		out.MeanTotalReturn += record.Metrics.TotalReturn
		if record.Metrics.MaxDrawdown < out.WorstDrawdown {
			out.WorstDrawdown = record.Metrics.MaxDrawdown
		}
		hash := wfaParamsHash(record.Request.Params)
		paramSets[hash] = true
		if previousParams != "" && hash != previousParams {
			out.ParamDriftFolds = append(out.ParamDriftFolds, record.Request.FoldIndex)
		}
		previousParams = hash
	}
	if out.Completed == 0 {
		return WFAOOSSummary{}, &IncompleteError{
			Missing: "completed_folds",
			Detail:  "没有完成的折就没有 OOS 分布；先修好身份 / 样本再汇总，不给空报告",
		}
	}
	out.MeanTotalReturn /= float64(out.Completed)
	out.DistinctParamSets = len(paramSets)

	sort.Float64s(sharpes)
	out.MinSharpe = sharpes[0]
	out.MaxSharpe = sharpes[len(sharpes)-1]
	out.MedianSharpe = wfaMedian(sharpes)
	out.MeanSharpe = mean(sharpes)
	out.StdSharpe = sampleStdDev(sharpes)
	if len(sharpes) < 2 {
		out.CIUnavailable = true
		return out, nil
	}
	half := 1.96 * out.StdSharpe / math.Sqrt(float64(len(sharpes)))
	out.CILow = out.MeanSharpe - half
	out.CIHigh = out.MeanSharpe + half
	return out, nil
}

// wfaMedian 返回已排序序列的中位数（偶数个取中间两值均值）。
func wfaMedian(sorted []float64) float64 {
	n := len(sorted)
	if n == 0 {
		return 0
	}
	if n%2 == 1 {
		return sorted[n/2]
	}
	return (sorted[n/2-1] + sorted[n/2]) / 2
}

// WFASummaryEvidence 是 E-V27-3 报告所需的现场：两次运行、汇总、差异与 rolling 比对结果。
type WFASummaryEvidence struct {
	Previous        WFARun
	Current         WFARun
	Summary         WFAOOSSummary
	Diff            WFADiff
	RollingOverlap  int
	RollingVerified bool
}

// RenderWFASummaryReport 渲染 `reports/v2/E-V27-3/wfa.md`。
//
// 结构按「先回答哪几折变了、为什么变，再给分布与 rolling 一致性」，避免只剩一个总分。
func RenderWFASummaryReport(ev WFASummaryEvidence) string {
	var b strings.Builder
	b.WriteString("# E-V27-3 · 滚动前向测试汇总与差异（OOS 分布 / rolling 重算）\n\n")
	b.WriteString("> 实测产物：由 `go test ./internal/analysis -run TestWFADiff -count=1` 生成；\n")
	b.WriteString("> 生成方式：同一夹具上两次真实 WFA 运行（前次 6 折 / 本次 7 折），逐折记录先过 `VerifyWFARecords`，再比较差异；rolling 复用旧折、只执行新增折，并与全量重算逐折 hash 比对；\n")
	b.WriteString("> 数字来自本次真实运行，不是从汇总报告反推。重录走 `ANALYTICS_UPDATE_V2_REPORTS=1`。\n\n")

	s := ev.Summary
	b.WriteString("## 本批（实测）\n\n")
	b.WriteString(fmt.Sprintf("- 折数：%s（完成 %s / 不可用 %s）；交易：%s 笔\n",
		wfaInt(s.Folds), wfaInt(s.Completed), wfaInt(s.Unusable), wfaInt(s.Trades)))
	b.WriteString(fmt.Sprintf("- OOS Sharpe（完成折 n=%s）：均值 %s、中位 %s、最小 %s、最大 %s、标准差 %s\n",
		wfaInt(s.Completed), wfaFloat(s.MeanSharpe), wfaFloat(s.MedianSharpe),
		wfaFloat(s.MinSharpe), wfaFloat(s.MaxSharpe), wfaFloat(s.StdSharpe)))
	if s.CIUnavailable {
		b.WriteString("- 区间：不可判定（完成折 < 2）\n")
	} else {
		b.WriteString(fmt.Sprintf("- 区间：%s（%s）\n", formatWFAInterval(s.CILow, s.CIHigh), s.CILabel))
	}
	b.WriteString(fmt.Sprintf("- 平均区间收益 %s；最差单折回撤 %s；不同参数集 %s 个\n",
		wfaFloat(s.MeanTotalReturn), wfaFloat(s.WorstDrawdown), wfaInt(s.DistinctParamSets)))
	b.WriteString("- 失效折：" + renderWFAUnusableHeader(s.UnusableFolds) + "\n")

	b.WriteString("\n## 与上次比较（先说哪几折变了、为什么变）\n\n")
	b.WriteString(fmt.Sprintf("- 总览：可比折 %s（同窗口且有指标）；均值 Sharpe %s→%s（Δ %s）；交易 %s→%s（Δ %s）\n",
		wfaInt(ev.Diff.ComparableFolds), wfaFloat(ev.Diff.MeanSharpeBefore), wfaFloat(ev.Diff.MeanSharpeAfter),
		withSign(ev.Diff.MeanSharpeDelta), wfaInt(ev.Diff.TradesBefore), wfaInt(ev.Diff.TradesAfter),
		fmt.Sprintf("%+d", ev.Diff.TradesDelta)))
	b.WriteString(fmt.Sprintf("- 分类：未变 %s / 窗口变了 %s / 结果变了 %s / 新增 %s / 移除 %s\n",
		wfaInt(len(ev.Diff.Unchanged)), wfaInt(len(ev.Diff.WindowChanged)), wfaInt(len(ev.Diff.ResultChanged)),
		wfaInt(len(ev.Diff.Added)), wfaInt(len(ev.Diff.Removed))))
	b.WriteString("- 好在哪：" + renderFoldDeltaList(ev.Diff, ev.Diff.Improved, true) + "\n")
	b.WriteString("- 差在哪：" + renderFoldDeltaList(ev.Diff, ev.Diff.Regressed, false) + "\n")
	b.WriteString(fmt.Sprintf("- 可疑（|ΔSharpe| > %s）：%s\n", wfaFloat(ev.Diff.Threshold), renderFoldList(ev.Diff.Suspicious)))

	b.WriteString("\n### 折窗口变了（切分 / 日历 / 隔离带；不参与结论对比）\n\n")
	if len(ev.Diff.WindowChanged) == 0 {
		b.WriteString("- 无。\n")
	}
	for _, fold := range ev.Diff.WindowChanged {
		if entry, ok := findWFADiff(ev.Diff, fold); ok {
			b.WriteString(fmt.Sprintf("- `fold %d`：%s。窗口变了就不能拿前后指标直接比「好坏」，只能当作新口径重新评估。\n",
				fold, renderWFAFieldDeltas(entry.Fields)))
		}
	}

	b.WriteString("\n### 折结果变了（同一窗口）\n\n")
	if len(ev.Diff.ResultChanged) == 0 {
		b.WriteString("- 无。\n")
	}
	for _, fold := range ev.Diff.ResultChanged {
		entry, ok := findWFADiff(ev.Diff, fold)
		if !ok {
			continue
		}
		reasons := make([]string, 0, 4)
		if entry.ParamsChanged {
			reasons = append(reasons, "参数变了")
		}
		if entry.SnapshotChanged {
			reasons = append(reasons, "数据身份变了")
		}
		if entry.StatusChanged {
			reasons = append(reasons, "折状态变了")
		}
		if entry.MetricsChanged {
			reasons = append(reasons, "指标变了")
		}
		if entry.TradesChanged {
			reasons = append(reasons, "交易变了")
		}
		b.WriteString(fmt.Sprintf("- `fold %d`：%s；%s。\n", fold, strings.Join(reasons, " / "), renderWFAFieldDeltas(entry.Fields)))
	}

	b.WriteString("\n### 新增 / 移除折\n\n")
	if len(ev.Diff.Added) == 0 && len(ev.Diff.Removed) == 0 {
		b.WriteString("- 无。\n")
	}
	for _, fold := range ev.Diff.Added {
		if entry, ok := findWFADiff(ev.Diff, fold); ok {
			b.WriteString(fmt.Sprintf("- `fold %d`：新增（Sharpe %s、交易 %s 笔）。\n", fold, wfaFloat(entry.SharpeAfter), wfaInt(entry.TradesAfter)))
		}
	}
	for _, fold := range ev.Diff.Removed {
		if entry, ok := findWFADiff(ev.Diff, fold); ok {
			b.WriteString(fmt.Sprintf("- `fold %d`：移除（上次 Sharpe %s、交易 %s 笔）。\n", fold, wfaFloat(entry.SharpeBefore), wfaInt(entry.TradesBefore)))
		}
	}

	b.WriteString("\n## 逐折差异（实测）\n\n")
	b.WriteString("| 折 | 分类 | Sharpe 前→后（Δ） | 交易 前→后 | 变化字段 |\n")
	b.WriteString("|---|---|---|---|---|\n")
	for _, entry := range ev.Diff.Folds {
		b.WriteString(renderWFADiffRow(entry))
	}

	b.WriteString("\n## 参数漂移与失效折（实测）\n\n")
	for _, record := range ev.Current.Records {
		params := renderWFAParams(record.Request.Params)
		status := string(record.Status)
		if record.Status == WFAFoldUnusable {
			status = "unusable：" + record.Reason
		}
		b.WriteString(fmt.Sprintf("- `fold %d`：%s；参数 %s\n", record.Request.FoldIndex, status, params))
	}
	b.WriteString(fmt.Sprintf("\n参数漂移折（与上一完成折不同）：%s；不同参数集 %s 个。\n",
		renderFoldList(s.ParamDriftFolds), wfaInt(s.DistinctParamSets)))

	b.WriteString("\n## rolling 重算一致性（实测）\n\n")
	b.WriteString(fmt.Sprintf("- rolling 复用旧折 %s 条、只执行新增折 1 条；与全量重算比对 %s 折。\n",
		wfaInt(ev.RollingOverlap), wfaInt(len(ev.Current.Records))))
	if ev.RollingVerified {
		b.WriteString("- 结果：逐折 hash 全部相同（`VerifyRollingRecompute` 无差异）。追加数据没有悄悄改掉旧折结论。\n")
	} else {
		b.WriteString("- 结果：**不一致**（本报告不应入库；`VerifyRollingRecompute` 会点名折号与字段）。\n")
	}
	b.WriteString("- 不一致时的判据：按字段给出 before→after；若追加计划改动了旧折的窗口 / 参数 / 快照身份，直接 `ErrWFARollingPrefixChanged`，拒绝复用、要求全量重算。\n")

	b.WriteString("\n## 边界\n\n")
	b.WriteString("- 折叠归 core `pkg/backtest/walkforward`（I-V27.P1/P2/P3）；本仓只消费计划、记录、汇总与差异。\n")
	b.WriteString("- 收益序列是确定性合成夹具（固定公式、无随机数），**不是市场数据**；本报告证明汇总与差异链路真实成立，不构成策略 OOS 收益结论。\n")
	b.WriteString("- 汇总 / CI 是研究证据：CI 为正态近似，完成折很少时只作参考；采用与晋级仍由门禁记录裁决。\n")
	return b.String()
}

// renderWFADiffRow 渲染逐折差异一行。
func renderWFADiffRow(entry WFAFoldDiff) string {
	sharpe := "—"
	if entry.HasSharpeBefore || entry.HasSharpeAfter {
		before, after := "—", "—"
		if entry.HasSharpeBefore {
			before = wfaFloat(entry.SharpeBefore)
		}
		if entry.HasSharpeAfter {
			after = wfaFloat(entry.SharpeAfter)
		}
		delta := "—"
		if entry.HasSharpeBefore && entry.HasSharpeAfter {
			delta = withSign(entry.SharpeDelta)
		}
		sharpe = fmt.Sprintf("%s→%s（%s）", before, after, delta)
	}
	fields := renderWFAFieldDeltas(entry.Fields)
	if entry.Kind == WFAFoldUnchanged || entry.Kind == WFAFoldAdded || entry.Kind == WFAFoldRemoved {
		fields = "—"
	}
	return fmt.Sprintf("| %d | %s | %s | %d→%d | %s |\n",
		entry.Fold, entry.Kind, sharpe, entry.TradesBefore, entry.TradesAfter, fields)
}

func findWFADiff(diff WFADiff, fold int) (WFAFoldDiff, bool) {
	for _, entry := range diff.Folds {
		if entry.Fold == fold {
			return entry, true
		}
	}
	return WFAFoldDiff{}, false
}

func renderFoldList(folds []int) string {
	if len(folds) == 0 {
		return "无"
	}
	parts := make([]string, 0, len(folds))
	for _, fold := range folds {
		parts = append(parts, fmt.Sprintf("`fold %d`", fold))
	}
	return strings.Join(parts, "、")
}

// renderFoldDeltaList 渲染「好在哪 / 差在哪」：带每折 ΔSharpe。
func renderFoldDeltaList(diff WFADiff, folds []int, improved bool) string {
	if len(folds) == 0 {
		if improved {
			return "无（可比折里没有 Sharpe 提升的折）"
		}
		return "无（可比折里没有 Sharpe 下降的折）"
	}
	parts := make([]string, 0, len(folds))
	for _, fold := range folds {
		entry, ok := findWFADiff(diff, fold)
		if !ok {
			continue
		}
		parts = append(parts, fmt.Sprintf("`fold %d` %s→%s（Δ %s）", fold,
			wfaFloat(entry.SharpeBefore), wfaFloat(entry.SharpeAfter), withSign(entry.SharpeDelta)))
	}
	return strings.Join(parts, "；")
}

// formatWFAInterval 渲染 CI。
func formatWFAInterval(low, high float64) string {
	return "[" + wfaFloat(low) + ", " + wfaFloat(high) + "]"
}

// withSign 给差值补正负号（报告里「差在哪」要看得出来）。
func withSign(value float64) string {
	if value > 0 {
		return "+" + wfaFloat(value)
	}
	return wfaFloat(value)
}
