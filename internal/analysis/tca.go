package analysis

// I-V37.P1/P2/P3（E-V37-1 / E-V37-2）：交易成本分析（TCA）。
//
// 边界按 ADR-048 D4：
//   - 逐笔分解（arrival / impact / timing / fee）是 core 权威执行账本
//     （`tellurion:pkg/ledger` 的 `DecomposeSlippage`）的产物，本仓**只消费**
//     `SlippageDecomposition` 的 wire 字段，不拿价格重算 bps；
//   - 聚合（按标的/时段/算法/规模）与报告归本仓；
//   - 回灌（建议 → 版本化成本假设包 → 审批 → `run_spec`）是 core `pkg/marketimpact`
//     与 risk 的事（`I-V37.P4`），不在本仓。
//
// 因此输入形状里**没有成交价**：拿不到价格，结构上就重算不出滑点，这是硬约束而不是
// 口头约定。两条失败语义同样照抄账本：`arrival_price` 未覆盖的成交计入「不可判定」
// 且不参与均值（ADR-048 D5：不得填 0）；分解分项不平 ⇒ 出残差报告，不摊进均值。

import (
	"math"
	"sort"
	"strconv"
	"time"
)

const (
	// TCACaliberID 是 TCA 报告的指标口径标识（ADR-048 D3：进报告头，改公式 = 新 id）。
	TCACaliberID = "tca.notional-weighted.v1"
	// TCAWeightBasis 说明聚合权重：按成交额加权，不按笔等权。
	TCAWeightBasis = "notional"
	// MinTCASamples 是一组 TCA 统计可下结论的最小可用成交笔数。
	// 低于它只能标「不可判定」（设计 §1 V-37 的失败语义），不得当 0 或省略。
	MinTCASamples = 5
	// TCABalanceToleranceBps 是分解恒等式 total = timing + impact + residual 的容差。
	TCABalanceToleranceBps = 1e-6
	// cstOffsetSeconds 是 A 股交易时段所在的固定时区（UTC+8，无夏令时）。
	cstOffsetSeconds = 8 * 60 * 60
)

// tcaSession 返回成交所在时段键（报告分桶用，不参与任何成本公式）。
var tcaLocation = time.FixedZone("CST", cstOffsetSeconds)

// TCARecord 是 core 权威账本逐笔分解的**只读镜像**（不 import core）。
//
// 字段名与 `tellurion:pkg/ledger` 的 `SlippageDecomposition` / `FillLedgerEntry`
// 的 JSON 形状一致：json tag 就是跨仓的 wire 契约，改它等于改契约。
type TCARecord struct {
	FillID    string    `json:"fill_id"`
	Symbol    string    `json:"symbol"`
	Sector    string    `json:"sector,omitempty"`
	Side      string    `json:"side"`
	Quantity  float64   `json:"quantity"`
	Notional  float64   `json:"notional"`
	Algorithm string    `json:"algorithm,omitempty"`
	FilledAt  time.Time `json:"filled_at"`

	// 以下五项直接来自账本分解，本仓不重算。
	ArrivalPrice float64 `json:"arrival_price"`
	TotalBps     float64 `json:"total_bps"`
	FeeBps       float64 `json:"fee_bps"`
	TimingBps    float64 `json:"timing_bps"`
	ImpactBps    float64 `json:"impact_bps"`
	ResidualBps  float64 `json:"residual_bps"`

	TimingKnown   bool `json:"timing_known"`
	ImpactKnown   bool `json:"impact_known"`
	ResidualKnown bool `json:"residual_known"`
	// Undetermined 是账本已标出的不可判定分项（原样透传，不重新判断）。
	Undetermined []string `json:"undetermined,omitempty"`
}

// TCAFillRow 是一笔成交在报告里的行：账本值 + 本仓的分桶键与判定。
type TCAFillRow struct {
	FillID    string    `json:"fill_id"`
	Symbol    string    `json:"symbol"`
	Sector    string    `json:"sector,omitempty"`
	Algorithm string    `json:"algorithm,omitempty"`
	Side      string    `json:"side"`
	Session   string    `json:"session"`
	Size      string    `json:"size"`
	FilledAt  time.Time `json:"filled_at"`
	Notional  float64   `json:"notional"`

	TotalBps    float64 `json:"total_bps"`
	FeeBps      float64 `json:"fee_bps"`
	TimingBps   float64 `json:"timing_bps"`
	ImpactBps   float64 `json:"impact_bps"`
	ResidualBps float64 `json:"residual_bps"`

	// Usable 表示 arrival 与 total/fee 可判定（可进 total/fee 均值）。
	Usable bool `json:"usable"`
	// Decomposed 表示 timing/impact/residual 三项都可判定（可进分项均值）。
	Decomposed bool `json:"decomposed"`
	// Undetermined 是本仓判定的不可判定分项（账本标记 + 本地校验）。
	Undetermined []string `json:"undetermined,omitempty"`
	// BalanceGapBps 是 total − (timing + impact + residual)；仅 Decomposed 时有意义。
	BalanceGapBps float64 `json:"balance_gap_bps"`
}

// TCABuckets 是一组成交的加权统计（内部累加器，导出前换算）。
type TCABuckets struct {
	Fills        int     `json:"fills"`
	Usable       int     `json:"usable"`
	Decomposed   int     `json:"decomposed"`
	Undetermined int     `json:"undetermined"`
	Notional     float64 `json:"notional"`

	NotionalWeightedBps float64 `json:"notional_weighted_bps"`
	TotalBps            float64 `json:"total_bps"`
	FeeBps              float64 `json:"fee_bps"`
	TimingBps           float64 `json:"timing_bps"`
	ImpactBps           float64 `json:"impact_bps"`
	ResidualBps         float64 `json:"residual_bps"`
	// Known 表示可用样本 ≥ MinTCASamples（否则上述 bps 只是样本内的描述值，不可下结论）。
	Known bool   `json:"known"`
	Note  string `json:"note,omitempty"`
}

// TCAResidualRow 是一条分解不平的成交。
type TCAResidualRow struct {
	FillID   string  `json:"fill_id"`
	GapBps   float64 `json:"gap_bps"`
	TotalBps float64 `json:"total_bps"`
	PartsBps float64 `json:"parts_bps"`
}

// TCAResidualCheck 是「分解是否平」的显式回答。
type TCAResidualCheck struct {
	ToleranceBps float64          `json:"tolerance_bps"`
	Checked      int              `json:"checked"`
	Mismatched   int              `json:"mismatched"`
	MaxGapBps    float64          `json:"max_gap_bps"`
	Rows         []TCAResidualRow `json:"rows,omitempty"`
}

// TCAReport 是 TCA 的报告体。
type TCAReport struct {
	Caliber     string             `json:"caliber"`
	Weight      string             `json:"weight_basis"`
	Fills       []TCAFillRow       `json:"fills"`
	Summary     TCABuckets         `json:"summary"`
	Residual    TCAResidualCheck   `json:"residual"`
	Groups      []TCAGroup         `json:"groups,omitempty"`
	Attribution *TCAAttribution    `json:"attribution,omitempty"`
	Monthly     *TCAMonthlySection `json:"monthly,omitempty"`
	Comparison  *TCAComparison     `json:"comparison,omitempty"`
}

// BuildTCAReport 是 P1 的 TCA 流水线：校验输入、透传账本分解、标不可判定与残差。
func BuildTCAReport(records []TCARecord) (TCAReport, error) {
	if len(records) == 0 {
		return TCAReport{}, &IncompleteError{Missing: "tca_records"}
	}
	report := TCAReport{
		Caliber:  TCACaliberID,
		Weight:   TCAWeightBasis,
		Fills:    make([]TCAFillRow, 0, len(records)),
		Residual: TCAResidualCheck{ToleranceBps: TCABalanceToleranceBps},
	}
	acc := newTCAAccumulator()
	for i, rec := range records {
		row, err := rowFromTCARecord(i, rec)
		if err != nil {
			return TCAReport{}, err
		}
		report.Fills = append(report.Fills, row)
		acc.add(row)
		if row.Decomposed {
			report.Residual.Checked++
			gap := math.Abs(row.BalanceGapBps)
			if gap > report.Residual.MaxGapBps {
				report.Residual.MaxGapBps = gap
			}
			if gap > TCABalanceToleranceBps {
				report.Residual.Mismatched++
				report.Residual.Rows = append(report.Residual.Rows, TCAResidualRow{
					FillID:   row.FillID,
					GapBps:   row.BalanceGapBps,
					TotalBps: row.TotalBps,
					PartsBps: row.TimingBps + row.ImpactBps + row.ResidualBps,
				})
			}
		}
	}
	report.Summary = acc.snapshot()
	return report, nil
}

// TCAGroup 是 P2 聚合的一行。
type TCAGroup struct {
	Dimension string `json:"dimension"`
	Key       string `json:"key"`
	TCABuckets
}

// TCASectorAttribution 是 P3 归因里一个行业的分项。
type TCASectorAttribution struct {
	Sector        string  `json:"sector"`
	Fills         int     `json:"fills"`
	Notional      float64 `json:"notional"`
	SectorMeanBps float64 `json:"sector_mean_bps"`
	IndustryBps   float64 `json:"industry_bps"`
}

// TCAAttribution 是 P3 的归因载荷。
//
// 恒等式（按成交额加权）：total = market + Σ(industry × 权重) + selection，
// 其中 Σ(industry × 权重) = 0（行业均值相对全池均值的加权偏差），故
// total = market + selection；差额由 ResidualGapBps 显式给出而不是摊进分项。
type TCAAttribution struct {
	MarketBps      float64                `json:"market_bps"`
	SelectionBps   float64                `json:"selection_bps"`
	Industry       []TCASectorAttribution `json:"industry"`
	ImpactBps      float64                `json:"impact_bps"`
	TimingBps      float64                `json:"timing_bps"`
	FeeBps         float64                `json:"fee_bps"`
	ResidualBps    float64                `json:"residual_bps"`
	TotalBps       float64                `json:"total_bps"`
	ResidualGapBps float64                `json:"residual_gap_bps"`
	Undetermined   int                    `json:"undetermined"`
}

// Attribute 是 P3：拆冲击 / 时机 / 费用，并按市场 / 行业 / 选股分解滑点。
//
// 市场 = 全池加权均值；行业 = 行业加权均值 − 市场；选股 = 逐笔相对本行业的偏差
// 加权和。累加序 = 成交行序（ADR-044 D3 的浮点累加序固定）。
func (r *TCAReport) Attribute() error {
	if len(r.Fills) == 0 {
		return &IncompleteError{Missing: "tca_fills"}
	}
	acc := newTCAAccumulator()
	for _, f := range r.Fills {
		acc.add(f)
	}
	summary := acc.snapshot()
	if summary.Usable == 0 {
		return &IncompleteError{Missing: "tca_usable_fills", Detail: "全部成交不可判定，无法做归因"}
	}

	type sectorAgg struct {
		notional float64
		weighted float64
		fills    int
	}
	bySector := make(map[string]*sectorAgg)
	totalNotional := 0.0
	for _, f := range r.Fills {
		if !f.Usable {
			continue
		}
		s, ok := bySector[f.Sector]
		if !ok {
			s = &sectorAgg{}
			bySector[f.Sector] = s
		}
		s.notional += f.Notional
		s.weighted += f.TotalBps * f.Notional
		s.fills++
		totalNotional += f.Notional
	}
	if totalNotional <= 0 {
		return &IncompleteError{Missing: "tca_usable_notional"}
	}

	out := &TCAAttribution{
		MarketBps:    summary.TotalBps,
		ImpactBps:    summary.ImpactBps,
		TimingBps:    summary.TimingBps,
		FeeBps:       summary.FeeBps,
		ResidualBps:  summary.ResidualBps,
		TotalBps:     summary.TotalBps,
		Undetermined: summary.Undetermined,
	}
	sectors := make([]string, 0, len(bySector))
	for s := range bySector {
		sectors = append(sectors, s)
	}
	sort.Strings(sectors)
	for _, name := range sectors {
		s := bySector[name]
		mean := s.weighted / s.notional
		out.Industry = append(out.Industry, TCASectorAttribution{
			Sector:        name,
			Fills:         s.fills,
			Notional:      s.notional,
			SectorMeanBps: mean,
			IndustryBps:   mean - out.MarketBps,
		})
	}

	selection := 0.0
	for _, f := range r.Fills {
		if !f.Usable {
			continue
		}
		selection += (f.TotalBps - sectorMeanBps(out.Industry, f.Sector)) * f.Notional
	}
	selection /= totalNotional
	out.SelectionBps = selection
	out.ResidualGapBps = out.TotalBps - (out.MarketBps + selection)
	r.Attribution = out
	return nil
}

// sectorMeanBps 取行业加权均值；调用方已保证该行业在列表里。
func sectorMeanBps(industries []TCASectorAttribution, sector string) float64 {
	for _, ind := range industries {
		if ind.Sector == sector {
			return ind.SectorMeanBps
		}
	}
	return 0
}

// Aggregate 是 P2：按标的 / 时段 / 算法 / 规模分组聚合。
//
// 每个分组独立算「可用笔数」，低于 MinTCASamples 的分组标 Known=false 并写明
// 不可判定 —— 不是把小组静默并进总计。
func (r *TCAReport) Aggregate() error {
	if len(r.Fills) == 0 {
		return &IncompleteError{Missing: "tca_fills"}
	}
	dimensions := []struct {
		name string
		key  func(TCAFillRow) string
	}{
		{"symbol", func(f TCAFillRow) string { return f.Symbol }},
		{"session", func(f TCAFillRow) string { return f.Session }},
		{"algorithm", func(f TCAFillRow) string { return f.Algorithm }},
		{"size", func(f TCAFillRow) string { return f.Size }},
	}
	groups := make([]TCAGroup, 0, len(r.Fills))
	for _, dim := range dimensions {
		accs := make(map[string]*tcaAccumulator)
		for _, fill := range r.Fills {
			key := dim.key(fill)
			acc, ok := accs[key]
			if !ok {
				acc = newTCAAccumulator()
				accs[key] = acc
			}
			acc.add(fill)
		}
		keys := make([]string, 0, len(accs))
		for k := range accs {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, key := range keys {
			groups = append(groups, TCAGroup{Dimension: dim.name, Key: key, TCABuckets: accs[key].snapshot()})
		}
	}
	r.Groups = groups
	return nil
}

// rowFromTCARecord 校验一条账本记录并换算报告行。
//
// 硬性错误（upstream 契约违约）直接返回 *IncompleteError；可判定的缺失只把该笔
// 标成不可判定 —— 一笔缺 arrival 不该让整份报告消失（ADR-048 D5）。
func rowFromTCARecord(index int, rec TCARecord) (TCAFillRow, error) {
	if rec.FillID == "" {
		return TCAFillRow{}, &IncompleteError{Missing: "tca_fill_id", Detail: "第 " + strconv.Itoa(index+1) + " 条记录"}
	}
	if rec.Symbol == "" {
		return TCAFillRow{}, &IncompleteError{Missing: "tca_symbol", Detail: rec.FillID}
	}
	if rec.Side != "buy" && rec.Side != "sell" {
		return TCAFillRow{}, &IncompleteError{Missing: "tca_side", Detail: rec.FillID + " side=" + rec.Side}
	}
	if !positiveFinite(rec.Quantity) {
		return TCAFillRow{}, &IncompleteError{Missing: "tca_quantity", Detail: rec.FillID}
	}
	if !positiveFinite(rec.Notional) {
		return TCAFillRow{}, &IncompleteError{Missing: "tca_notional", Detail: rec.FillID}
	}
	if rec.FilledAt.IsZero() {
		return TCAFillRow{}, &IncompleteError{Missing: "tca_filled_at", Detail: rec.FillID}
	}

	row := TCAFillRow{
		FillID:       rec.FillID,
		Symbol:       rec.Symbol,
		Sector:       normalizeSector(rec.Sector),
		Algorithm:    rec.Algorithm,
		Side:         rec.Side,
		Session:      tcaSession(rec.FilledAt),
		Size:         tcaSizeBucket(rec.Notional),
		FilledAt:     rec.FilledAt,
		Notional:     rec.Notional,
		TotalBps:     rec.TotalBps,
		FeeBps:       rec.FeeBps,
		TimingBps:    rec.TimingBps,
		ImpactBps:    rec.ImpactBps,
		ResidualBps:  rec.ResidualBps,
		Undetermined: append([]string(nil), rec.Undetermined...),
	}
	if !positiveFinite(rec.ArrivalPrice) {
		row.Undetermined = appendUnique(row.Undetermined, "arrival_price")
	}
	if !finite(rec.TotalBps) || !finite(rec.FeeBps) {
		row.Undetermined = appendUnique(row.Undetermined, "total")
	}
	// Usable 只看 arrival 与 total/fee：impact/timing 缺失只让「分解分项」不可判定，
	// 不能把 total/fee 也一起丢掉（账本语义：一项缺失不等于整笔作废）。
	row.Usable = positiveFinite(rec.ArrivalPrice) && finite(rec.TotalBps) && finite(rec.FeeBps)
	row.Decomposed = row.Usable && rec.TimingKnown && rec.ImpactKnown && rec.ResidualKnown
	if row.Decomposed {
		row.BalanceGapBps = rec.TotalBps - (rec.TimingBps + rec.ImpactBps + rec.ResidualBps)
	}
	return row, nil
}

// tcaAccumulator 按成交额累加，保证同一批输入得到同一组数（浮点累加序 = 输入序）。
type tcaAccumulator struct {
	fills        int
	usable       int
	decomposed   int
	notional     float64
	usableWeight float64
	decompWeight float64
	total        float64
	fee          float64
	timing       float64
	impact       float64
	residual     float64
}

func newTCAAccumulator() *tcaAccumulator { return &tcaAccumulator{} }

func (a *tcaAccumulator) add(f TCAFillRow) {
	a.fills++
	a.notional += f.Notional
	if !f.Usable {
		return
	}
	a.usable++
	a.usableWeight += f.Notional
	a.total += f.TotalBps * f.Notional
	a.fee += f.FeeBps * f.Notional
	if !f.Decomposed {
		return
	}
	a.decomposed++
	a.decompWeight += f.Notional
	a.timing += f.TimingBps * f.Notional
	a.impact += f.ImpactBps * f.Notional
	a.residual += f.ResidualBps * f.Notional
}

func (a *tcaAccumulator) snapshot() TCABuckets {
	b := TCABuckets{
		Fills:        a.fills,
		Usable:       a.usable,
		Decomposed:   a.decomposed,
		Undetermined: a.fills - a.usable,
		Notional:     a.notional,
	}
	if a.usableWeight > 0 {
		b.TotalBps = a.total / a.usableWeight
		b.FeeBps = a.fee / a.usableWeight
	}
	if a.decompWeight > 0 {
		b.TimingBps = a.timing / a.decompWeight
		b.ImpactBps = a.impact / a.decompWeight
		b.ResidualBps = a.residual / a.decompWeight
	}
	b.Known = a.usable >= MinTCASamples
	switch {
	case a.fills == 0:
		b.Note = "无可判定成交"
	case !b.Known:
		b.Note = "样本不足：可用 " + strconv.Itoa(a.usable) + " < " + strconv.Itoa(MinTCASamples) + "，不可判定"
	}
	return b
}

// tcaSession 把成交时间映射成交易时段键（UTC+8 固定时区）。
func tcaSession(at time.Time) string {
	local := at.In(tcaLocation)
	minutes := local.Hour()*60 + local.Minute()
	switch {
	case minutes < 9*60+30:
		return "pre_open"
	case minutes < 11*60+30:
		return "morning"
	case minutes < 13*60:
		return "lunch"
	case minutes < 15*60:
		return "afternoon"
	default:
		return "after_close"
	}
}

// tcaSizeBucket 按成交额分档（与 core 账本查询的默认分档同名同阈值，仅用于报告分桶）。
func tcaSizeBucket(notional float64) string {
	switch {
	case notional < 50_000:
		return "small"
	case notional < 500_000:
		return "mid"
	default:
		return "large"
	}
}

// normalizeSector 把空行业归到显式占位，避免「空键看起来像没有这一组」。
func normalizeSector(sector string) string {
	if sector == "" {
		return "(unclassified)"
	}
	return sector
}

func appendUnique(list []string, value string) []string {
	for _, item := range list {
		if item == value {
			return list
		}
	}
	return append(list, value)
}

func positiveFinite(v float64) bool { return v > 0 && finite(v) }

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
