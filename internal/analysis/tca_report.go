package analysis

// I-V37.P6（E-V37-2）月度章节与 I-V37.P5（E-V37-3）改进前后对照。
//
// 都挂在报告层（`report.go`）：逐笔分解归 core 账本、聚合归 tca.go，这里只做
// 「报告必须有什么」——缺章节或缺对照就拒绝出结论，而不是给一份看起来完整的空报告。

import (
	"sort"
	"strconv"
	"strings"
)

// TCADailyRow 是月度章节里的一天。
type TCADailyRow struct {
	Date     string  `json:"date"`
	Fills    int     `json:"fills"`
	Usable   int     `json:"usable"`
	Notional float64 `json:"notional"`
	TotalBps float64 `json:"total_bps"`
}

// TCAMonthlySection 是月度 TCA 章节。
type TCAMonthlySection struct {
	Month        string        `json:"month"`
	Fills        int           `json:"fills"`
	Usable       int           `json:"usable"`
	Decomposed   int           `json:"decomposed"`
	Undetermined int           `json:"undetermined"`
	Notional     float64       `json:"notional"`
	TotalBps     float64       `json:"total_bps"`
	FeeBps       float64       `json:"fee_bps"`
	TimingBps    float64       `json:"timing_bps"`
	ImpactBps    float64       `json:"impact_bps"`
	ResidualBps  float64       `json:"residual_bps"`
	Known        bool          `json:"known"`
	Note         string        `json:"note,omitempty"`
	Days         []TCADailyRow `json:"days"`
	TopSymbols   []TCAGroup    `json:"top_symbols"`
}

// AttachMonthly 生成月度章节（month 形如 `2026-03`）。
//
// 该月没有任何成交 ⇒ *IncompleteError（缺章节的报告不完整，不得出一份空月度报告）。
func (r *TCAReport) AttachMonthly(month string) error {
	month = strings.TrimSpace(month)
	if month == "" {
		return invalidf("month is required (YYYY-MM)")
	}
	fills := make([]TCAFillRow, 0, len(r.Fills))
	for _, f := range r.Fills {
		if f.FilledAt.In(tcaLocation).Format("2006-01") == month {
			fills = append(fills, f)
		}
	}
	if len(fills) == 0 {
		return &IncompleteError{Missing: "tca_month", Detail: month + " 无成交"}
	}

	acc := newTCAAccumulator()
	byDay := make(map[string]*tcaAccumulator)
	for _, f := range fills {
		acc.add(f)
		day := f.FilledAt.In(tcaLocation).Format("2006-01-02")
		d, ok := byDay[day]
		if !ok {
			d = newTCAAccumulator()
			byDay[day] = d
		}
		d.add(f)
	}
	summary := acc.snapshot()

	days := make([]TCADailyRow, 0, len(byDay))
	for date, d := range byDay {
		s := d.snapshot()
		days = append(days, TCADailyRow{Date: date, Fills: s.Fills, Usable: s.Usable, Notional: s.Notional, TotalBps: s.TotalBps})
	}
	sort.Slice(days, func(i, j int) bool { return days[i].Date < days[j].Date })

	section := &TCAMonthlySection{
		Month:        month,
		Fills:        summary.Fills,
		Usable:       summary.Usable,
		Decomposed:   summary.Decomposed,
		Undetermined: summary.Undetermined,
		Notional:     summary.Notional,
		TotalBps:     summary.TotalBps,
		FeeBps:       summary.FeeBps,
		TimingBps:    summary.TimingBps,
		ImpactBps:    summary.ImpactBps,
		ResidualBps:  summary.ResidualBps,
		Known:        summary.Known,
		Note:         summary.Note,
		Days:         days,
		TopSymbols:   topSlippageSymbols(fills, 3),
	}
	r.Monthly = section
	return nil
}

// topSlippageSymbols 取加权滑点最高的 n 个标的（只列可下结论的标的，避免小样本噪声登顶）。
func topSlippageSymbols(fills []TCAFillRow, n int) []TCAGroup {
	accs := make(map[string]*tcaAccumulator)
	for _, f := range fills {
		acc, ok := accs[f.Symbol]
		if !ok {
			acc = newTCAAccumulator()
			accs[f.Symbol] = acc
		}
		acc.add(f)
	}
	out := make([]TCAGroup, 0, len(accs))
	for symbol, acc := range accs {
		bucket := acc.snapshot()
		if !bucket.Known {
			continue
		}
		out = append(out, TCAGroup{Dimension: "symbol", Key: symbol, TCABuckets: bucket})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].TotalBps != out[j].TotalBps {
			return out[i].TotalBps > out[j].TotalBps
		}
		return out[i].Key < out[j].Key
	})
	if len(out) > n {
		out = out[:n]
	}
	return out
}

// TCAComparison 是改进前后对照（I-V37.P5）。
type TCAComparison struct {
	Caliber string `json:"caliber"`

	BeforeFills  int `json:"before_fills"`
	AfterFills   int `json:"after_fills"`
	BeforeUsable int `json:"before_usable"`
	AfterUsable  int `json:"after_usable"`

	BeforeTotalBps float64 `json:"before_total_bps"`
	AfterTotalBps  float64 `json:"after_total_bps"`
	DeltaTotalBps  float64 `json:"delta_total_bps"`

	BeforeImpactBps float64 `json:"before_impact_bps"`
	AfterImpactBps  float64 `json:"after_impact_bps"`
	DeltaImpactBps  float64 `json:"delta_impact_bps"`

	BeforeTimingBps float64 `json:"before_timing_bps"`
	AfterTimingBps  float64 `json:"after_timing_bps"`
	DeltaTimingBps  float64 `json:"delta_timing_bps"`

	BeforeFeeBps float64 `json:"before_fee_bps"`
	AfterFeeBps  float64 `json:"after_fee_bps"`
	DeltaFeeBps  float64 `json:"delta_fee_bps"`

	BeforeResidualBps float64 `json:"before_residual_bps"`
	AfterResidualBps  float64 `json:"after_residual_bps"`
	DeltaResidualBps  float64 `json:"delta_residual_bps"`

	// Verdict 只有三值：improved（总成本下降）/ not_improved / undetermined。
	Verdict string `json:"verdict"`
	Note    string `json:"note,omitempty"`
}

// CompareTCA 出改进前后对照。
//
// 三条拒绝条件（设计 §1 V-37「无对照不接受改进结论」）：
//   - 任一侧没有数据（缺对照）；
//   - 口径不同（ADR-048 D3：跨口径不可直接比较）；
//   - 任一侧可用样本 < MinTCASamples（样本不足不给方向）。
func CompareTCA(before, after TCAReport) (TCAComparison, error) {
	if len(before.Fills) == 0 || len(after.Fills) == 0 {
		return TCAComparison{}, &IncompleteError{Missing: "tca_comparison", Detail: "改进对照必须同时给出前后两侧"}
	}
	if before.Caliber != after.Caliber {
		return TCAComparison{}, invalidf("metric caliber mismatch: before %q, after %q（跨口径不可直接比较）",
			before.Caliber, after.Caliber)
	}
	if before.Summary.Usable < MinTCASamples || after.Summary.Usable < MinTCASamples {
		return TCAComparison{}, &IncompleteError{
			Missing: "tca_comparison_samples",
			Detail:  "前后两侧可用样本均需 ≥ " + strconv.Itoa(MinTCASamples) + " 笔",
		}
	}

	out := TCAComparison{
		Caliber:           before.Caliber,
		BeforeFills:       before.Summary.Fills,
		AfterFills:        after.Summary.Fills,
		BeforeUsable:      before.Summary.Usable,
		AfterUsable:       after.Summary.Usable,
		BeforeTotalBps:    before.Summary.TotalBps,
		AfterTotalBps:     after.Summary.TotalBps,
		BeforeImpactBps:   before.Summary.ImpactBps,
		AfterImpactBps:    after.Summary.ImpactBps,
		BeforeTimingBps:   before.Summary.TimingBps,
		AfterTimingBps:    after.Summary.TimingBps,
		BeforeFeeBps:      before.Summary.FeeBps,
		AfterFeeBps:       after.Summary.FeeBps,
		BeforeResidualBps: before.Summary.ResidualBps,
		AfterResidualBps:  after.Summary.ResidualBps,
	}
	out.DeltaTotalBps = out.AfterTotalBps - out.BeforeTotalBps
	out.DeltaImpactBps = out.AfterImpactBps - out.BeforeImpactBps
	out.DeltaTimingBps = out.AfterTimingBps - out.BeforeTimingBps
	out.DeltaFeeBps = out.AfterFeeBps - out.BeforeFeeBps
	out.DeltaResidualBps = out.AfterResidualBps - out.BeforeResidualBps

	switch {
	case out.DeltaTotalBps < 0:
		out.Verdict = "improved"
	case out.DeltaTotalBps > 0:
		out.Verdict = "not_improved"
	default:
		out.Verdict = "flat"
	}
	return out, nil
}
