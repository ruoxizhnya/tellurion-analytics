package analysis

// I-V37.P1（E-V37-1）：TCA 流水线的行为判据。
//
// 钉住四件事：
//   - 账本分解原样透传，**不重算**（输入形状里没有成交价；改 arrival 不改 bps）；
//   - arrival 未覆盖 ⇒ 该笔「不可判定」且不进均值（ADR-048 D5，不得填 0）；
//   - 分项不平 ⇒ 残差报告点名到笔（不摊进均值）；
//   - 可用样本 < MinTCASamples ⇒ Summary.Known=false 且 note 明说不可判定。

import (
	"math"
	"strings"
	"testing"
	"time"
)

func tcaAt(hour, minute int) time.Time {
	return time.Date(2026, 3, 2, hour, minute, 0, 0, tcaLocation)
}

// tcaFixtureRecords 是 14 笔成交：12 笔完整分解（其中 1 笔不平 1bp）、
// 1 笔缺 impact（可用但不可分解）、1 笔 arrival 未覆盖（整笔不可判定）。
func tcaFixtureRecords() []TCARecord {
	full := func(id, symbol, sector, side, algorithm string, at time.Time, notional, total, timing, impact, residual, fee float64) TCARecord {
		return TCARecord{
			FillID: id, Symbol: symbol, Sector: sector, Side: side,
			Quantity: notional / 10, Notional: notional, Algorithm: algorithm,
			FilledAt: at, ArrivalPrice: 10,
			TotalBps: total, FeeBps: fee, TimingBps: timing, ImpactBps: impact, ResidualBps: residual,
			TimingKnown: true, ImpactKnown: true, ResidualKnown: true,
		}
	}
	return []TCARecord{
		full("F-000001", "000001.SZ", "bank", "buy", "twap", tcaAt(10, 0), 30_000, 12, 3, 6, 3, 2.5),
		full("F-600000", "600000.SH", "bank", "sell", "vwap", tcaAt(10, 30), 120_000, 18, 5, 9, 4, 2.0),
		full("F-600519", "600519.SH", "consumer", "buy", "", tcaAt(14, 0), 900_000, 25, 8, 12, 5, 1.8),
		full("F-000858", "000858.SZ", "consumer", "buy", "twap", tcaAt(9, 40), 60_000, 15, 4, 7, 4, 2.2),
		full("F-300750", "300750.SZ", "tech", "sell", "vwap", tcaAt(13, 30), 450_000, 30, 10, 15, 5, 1.9),
		full("F-002594", "002594.SZ", "tech", "buy", "twap", tcaAt(11, 0), 700_000, 22, 7, 10, 5, 1.7),
		full("F-601318", "601318.SH", "insurance", "buy", "", tcaAt(15, 5), 80_000, 11, 2, 6, 3, 2.4),
		full("F-600036", "600036.SH", "bank", "sell", "twap", tcaAt(14, 30), 55_000, 16, 5, 8, 3, 2.1),
		full("F-000333", "000333.SZ", "consumer", "buy", "vwap", tcaAt(10, 15), 240_000, 13, 3, 7, 3, 1.6),
		// 不平 1bp：28 ≠ 9+14+4。
		full("F-300059", "300059.SZ", "tech", "buy", "twap", tcaAt(13, 45), 150_000, 28, 9, 14, 4, 2.0),
		full("F-600030", "600030.SH", "insurance", "buy", "vwap", tcaAt(9, 35), 95_000, 19, 6, 9, 4, 2.3),
		full("F-002415", "002415.SZ", "tech", "sell", "", tcaAt(14, 10), 520_000, 24, 8, 12, 4, 1.8),
		{
			FillID: "F-000651", Symbol: "000651.SZ", Sector: "consumer", Side: "sell",
			Quantity: 6_500, Notional: 65_000, FilledAt: tcaAt(12, 15), ArrivalPrice: 10,
			TotalBps: 17, FeeBps: 2.0, TimingBps: 6,
			TimingKnown: true, ImpactKnown: false, ResidualKnown: false,
			Undetermined: []string{"impact", "residual"},
		},
		{
			FillID: "F-601888", Symbol: "601888.SH", Sector: "consumer", Side: "buy",
			Quantity: 6_500, Notional: 65_000, FilledAt: tcaAt(10, 45), ArrivalPrice: 0,
			TimingKnown: true, ImpactKnown: true, ResidualKnown: true,
			Undetermined: []string{"arrival_price"},
		},
	}
}

func TestTCAPipeline(t *testing.T) {
	records := tcaFixtureRecords()
	report, err := BuildTCAReport(records)
	if err != nil {
		t.Fatalf("BuildTCAReport: %v", err)
	}
	if report.Caliber != TCACaliberID {
		t.Fatalf("caliber = %q, want %q", report.Caliber, TCACaliberID)
	}
	if report.Weight != TCAWeightBasis {
		t.Fatalf("weight = %q, want %q", report.Weight, TCAWeightBasis)
	}
	if len(report.Fills) != len(records) {
		t.Fatalf("fills = %d, want %d", len(report.Fills), len(records))
	}
	// 12 笔完整分解 + 1 笔缺 impact（可用不可分解）+ 1 笔缺 arrival（不可用）。
	if report.Summary.Fills != 14 || report.Summary.Usable != 13 || report.Summary.Decomposed != 12 {
		t.Fatalf("summary fills/usable/decomposed = %d/%d/%d, want 14/13/12",
			report.Summary.Fills, report.Summary.Usable, report.Summary.Decomposed)
	}
	if report.Summary.Undetermined != 1 {
		t.Fatalf("undetermined = %d, want 1（arrival 未覆盖那笔）", report.Summary.Undetermined)
	}
	if !report.Summary.Known {
		t.Fatalf("13 笔可用应可下结论，note=%q", report.Summary.Note)
	}

	// 不可判定那笔不进均值：与「剔除它再算」的结果必须一致。
	var want notionalWeighted
	for _, rec := range records {
		if rec.FillID == "F-601888" {
			continue
		}
		want.add(rec.Notional, rec.TotalBps)
	}
	if diff := math.Abs(report.Summary.TotalBps - want.mean()); diff > 1e-9 {
		t.Fatalf("加权均值 = %.10f, want %.10f（不可判定成交不得计入）", report.Summary.TotalBps, want.mean())
	}

	// 残差报告：点名不平的那一笔，gap = 1bp。
	if report.Residual.Checked != 12 || report.Residual.Mismatched != 1 {
		t.Fatalf("residual checked/mismatched = %d/%d, want 12/1", report.Residual.Checked, report.Residual.Mismatched)
	}
	if len(report.Residual.Rows) != 1 || report.Residual.Rows[0].FillID != "F-300059" {
		t.Fatalf("residual rows = %+v, want 只点名 F-300059", report.Residual.Rows)
	}
	if diff := math.Abs(report.Residual.Rows[0].GapBps - 1); diff > 1e-9 {
		t.Fatalf("gap = %.10f, want 1", report.Residual.Rows[0].GapBps)
	}

	// 不重算：只有 arrival（分母）变化时，账本给的 bps 必须原样保留。
	mutated := tcaFixtureRecords()
	mutated[0].ArrivalPrice = 25.5
	report2, err := BuildTCAReport(mutated)
	if err != nil {
		t.Fatalf("BuildTCAReport(mutated): %v", err)
	}
	if report2.Fills[0].TotalBps != report.Fills[0].TotalBps {
		t.Fatalf("arrival 变化改了 total bps（%.6f → %.6f）—— 说明本仓在重算，违反 ADR-048 D4",
			report.Fills[0].TotalBps, report2.Fills[0].TotalBps)
	}
	if report2.Summary.TotalBps != report.Summary.TotalBps {
		t.Fatalf("arrival 变化改了汇总均值：本仓必须只消费账本分解")
	}

	// 分桶键：时段 / 规模。
	if got := report.Fills[6].Session; got != "after_close" {
		t.Fatalf("15:05 成交 session = %q, want after_close", got)
	}
	if got := report.Fills[12].Session; got != "lunch" {
		t.Fatalf("13:00 成交 session = %q, want lunch", got)
	}
	if got := report.Fills[2].Size; got != "large" {
		t.Fatalf("90 万成交额 size = %q, want large", got)
	}

	// 错误语义：契约违约必须点名缺哪一项。
	if _, err := BuildTCAReport(nil); err == nil || !strings.Contains(err.Error(), "tca_records") {
		t.Fatalf("空输入应报 tca_records，got %v", err)
	}
	bad := tcaFixtureRecords()
	bad[0].Side = "short"
	if _, err := BuildTCAReport(bad); err == nil {
		t.Fatal("未知 side 必须拒绝")
	}
	bad = tcaFixtureRecords()
	bad[0].FillID = ""
	if _, err := BuildTCAReport(bad); err == nil {
		t.Fatal("缺 fill_id 必须拒绝")
	}

	// 小样本：可用 3 笔时不可下结论。
	small := tcaFixtureRecords()[:3]
	smallReport, err := BuildTCAReport(small)
	if err != nil {
		t.Fatalf("BuildTCAReport(small): %v", err)
	}
	if smallReport.Summary.Known {
		t.Fatal("3 笔可用 < MinTCASamples，必须标不可判定")
	}
	if !strings.Contains(smallReport.Summary.Note, "不可判定") {
		t.Fatalf("小样本 note 未说明不可判定：%q", smallReport.Summary.Note)
	}
}

// notionalWeighted 是测试侧的独立加权累加器（刻意不复用生产实现）。
type notionalWeighted struct {
	weight float64
	sum    float64
}

func (n *notionalWeighted) add(notional, bps float64) {
	n.weight += notional
	n.sum += bps * notional
}

func (n *notionalWeighted) mean() float64 {
	if n.weight == 0 {
		return 0
	}
	return n.sum / n.weight
}
