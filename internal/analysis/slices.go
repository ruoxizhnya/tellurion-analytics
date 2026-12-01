package analysis

// I-V26.P1~P6（E-V26-1 / E-V26-2 / E-V26-3）：分行情归因。
//
// 五件事：
//   - P1 切片定义版本化（波动分位/趋势/流动性/regime），缺失定义拒绝出报告；
//   - P2 按切片出收益/回撤/胜率/换手/暴露/样本量与均值区间；
//   - P3 小样本纪律：样本 < MinSliceSamples 一律 known=false 并写明不可判定；
//   - P4 行业/风格/成本分解 + 残差：不平就显式给残差，不摊平；
//   - P5 标准报告必须带切片章节与交易清单（缺清单拒绝）；
//   - P6 切片结果落证据供 V-38 消费：必亏/不可判定的切片也不得被筛掉。
//
// 边界：本仓只出切片证据；必亏环境识别与消费归 core `pkg/risk`（I-V26.P6 的消费腿，
// 未覆盖）。

import (
	"math"
	"sort"
	"strconv"
)

const (
	// SliceCaliberID 是切片指标的口径标识。
	SliceCaliberID = "slices.regime.v1"
	// MinSliceSamples 是单个切片可下结论的最小样本数。
	MinSliceSamples = 20
	// SliceAttributionTolerance 是分解恒等式的容差。
	SliceAttributionTolerance = 1e-9
)

// 允许的切片类型（不认识就拒绝，避免出现「自定义分类」这种潜规则）。
const (
	SliceKindVolatilityQuantile = "volatility_quantile"
	SliceKindTrend              = "trend"
	SliceKindLiquidity          = "liquidity"
	SliceKindRegime             = "regime"
)

// SliceDefinition 是版本化的切片定义。
type SliceDefinition struct {
	ID      string   `json:"id"`
	Version string   `json:"version"`
	Kind    string   `json:"kind"`
	Labels  []string `json:"labels"`
}

// NewSliceDefinition 校验并规范化切片定义。
func NewSliceDefinition(id, version, kind string, labels []string) (SliceDefinition, error) {
	if id == "" || version == "" {
		return SliceDefinition{}, invalidf("slice definition requires id and version")
	}
	switch kind {
	case SliceKindVolatilityQuantile, SliceKindTrend, SliceKindLiquidity, SliceKindRegime:
	default:
		return SliceDefinition{}, invalidf("unsupported slice kind %q", kind)
	}
	if len(labels) < 2 {
		return SliceDefinition{}, invalidf("slice definition %q requires at least 2 labels", id)
	}
	seen := make(map[string]bool, len(labels))
	for _, label := range labels {
		if label == "" {
			return SliceDefinition{}, invalidf("slice definition %q has empty label", id)
		}
		if seen[label] {
			return SliceDefinition{}, invalidf("slice definition %q has duplicate label %q", id, label)
		}
		seen[label] = true
	}
	return SliceDefinition{ID: id, Version: version, Kind: kind, Labels: append([]string(nil), labels...)}, nil
}

// SliceCatalog 是已注册的切片定义集合（报告只能引用已注册的定义）。
type SliceCatalog struct {
	defs map[string]SliceDefinition
}

// NewSliceCatalog 注册切片定义（同 id 不同版本可并存，取最后注册者）。
func NewSliceCatalog(defs ...SliceDefinition) (SliceCatalog, error) {
	catalog := SliceCatalog{defs: make(map[string]SliceDefinition, len(defs))}
	for _, def := range defs {
		if def.ID == "" || def.Version == "" {
			return SliceCatalog{}, invalidf("slice definition requires id and version")
		}
		catalog.defs[def.ID] = def
	}
	return catalog, nil
}

// Resolve 取定义；缺失时报告无法生成（失败语义 P1）。
func (c SliceCatalog) Resolve(id string) (SliceDefinition, error) {
	def, ok := c.defs[id]
	if !ok {
		return SliceDefinition{}, &IncompleteError{Missing: "slice_definition", Detail: id}
	}
	return def, nil
}

// SliceObs 是一个切片的逐期观测。
type SliceObs struct {
	Slice    string    `json:"slice"`
	Returns  []float64 `json:"returns"`
	Turnover []float64 `json:"turnovers"`
	Exposure float64   `json:"exposure"`
}

// SliceMetrics 是一个切片的指标（known=false 时数值只是样本内描述值）。
type SliceMetrics struct {
	DefinitionID string   `json:"definition_id"`
	Version      string   `json:"version"`
	Caliber      string   `json:"caliber"`
	Slice        string   `json:"slice"`
	Samples      int      `json:"samples"`
	Known        bool     `json:"known"`
	Note         string   `json:"note,omitempty"`
	TotalReturn  float64  `json:"total_return"`
	MeanReturn   float64  `json:"mean_return"`
	Sharpe       float64  `json:"sharpe"`
	MaxDrawdown  float64  `json:"max_drawdown"`
	WinRate      float64  `json:"win_rate"`
	Turnover     float64  `json:"turnover"`
	Exposure     float64  `json:"exposure"`
	MeanCI       Interval `json:"mean_ci"`
}

// EvaluateSlices 按定义逐切片出指标（定义的每个标签都必须出现，缺观测标不可判定）。
func EvaluateSlices(def SliceDefinition, obs []SliceObs) ([]SliceMetrics, error) {
	if len(obs) == 0 {
		return nil, &IncompleteError{Missing: "slice_obs"}
	}
	allowed := make(map[string]bool, len(def.Labels))
	for _, label := range def.Labels {
		allowed[label] = true
	}
	bySlice := make(map[string]SliceObs, len(obs))
	for _, o := range obs {
		if !allowed[o.Slice] {
			return nil, invalidf("slice %q is not declared in definition %q", o.Slice, def.ID)
		}
		if len(o.Turnover) != 0 && len(o.Turnover) != len(o.Returns) {
			return nil, invalidf("slice %q turnovers = %d, want %d", o.Slice, len(o.Turnover), len(o.Returns))
		}
		bySlice[o.Slice] = o
	}

	out := make([]SliceMetrics, 0, len(def.Labels))
	for _, label := range def.Labels {
		o := bySlice[label]
		metrics := SliceMetrics{
			DefinitionID: def.ID,
			Version:      def.Version,
			Caliber:      SliceCaliberID,
			Slice:        label,
			Samples:      len(o.Returns),
			Exposure:     o.Exposure,
		}
		if metrics.Samples == 0 {
			metrics.Note = "该切片没有观测：不可判定"
			out = append(out, metrics)
			continue
		}
		metrics.TotalReturn = cumulativeReturn(o.Returns)
		metrics.MeanReturn = mean(o.Returns)
		metrics.Sharpe = sharpeOf(o.Returns)
		metrics.MaxDrawdown = maxDrawdown(o.Returns)
		metrics.WinRate = winRate(o.Returns)
		metrics.Turnover = mean(o.Turnover)
		metrics.Known, metrics.Note = judgeSmallSample(metrics.Samples)
		if metrics.Known {
			ci, err := bootstrapMeanCI(o.Returns, DefaultBootstrapRounds, seedFor("slice:"+label))
			if err != nil {
				return nil, err
			}
			metrics.MeanCI = ci
		}
		out = append(out, metrics)
	}
	return out, nil
}

// judgeSmallSample 是 P3 的小样本纪律：样本不足只标不可判定，不给结论。
func judgeSmallSample(samples int) (bool, string) {
	if samples >= MinSliceSamples {
		return true, ""
	}
	return false, "样本不足：" + strconv.Itoa(samples) + " < " + strconv.Itoa(MinSliceSamples) + "，不可判定"
}

// AttributionPart 是某个切片在某个维度（行业/风格/成本）上的贡献。
type AttributionPart struct {
	Slice        string
	Dimension    string
	Key          string
	Contribution float64
}

// SliceBreakdownRow 是一个切片的分解结果。
type SliceBreakdownRow struct {
	Slice    string  `json:"slice"`
	Total    float64 `json:"total"`
	Industry float64 `json:"industry"`
	Style    float64 `json:"style"`
	Cost     float64 `json:"cost"`
	Residual float64 `json:"residual"`
	Balanced bool    `json:"balanced"`
}

// SliceBreakdown 是 P4 的分解表（不平的行保留残差，不摊平）。
type SliceBreakdown struct {
	DefinitionID string              `json:"definition_id"`
	Version      string              `json:"version"`
	Rows         []SliceBreakdownRow `json:"rows"`
	Balanced     bool                `json:"balanced"`
	MaxGap       float64             `json:"max_gap"`
}

// BuildSliceBreakdown 用总贡献与分维度贡献对齐出残差。
func BuildSliceBreakdown(def SliceDefinition, total map[string]float64, parts []AttributionPart) (SliceBreakdown, error) {
	if len(total) == 0 {
		return SliceBreakdown{}, &IncompleteError{Missing: "slice_totals"}
	}
	out := SliceBreakdown{DefinitionID: def.ID, Version: def.Version, Balanced: true}
	slices := make([]string, 0, len(def.Labels))
	for _, label := range def.Labels {
		if _, ok := total[label]; ok {
			slices = append(slices, label)
		}
	}
	sort.Strings(slices)
	for _, label := range slices {
		row := SliceBreakdownRow{Slice: label, Total: total[label]}
		for _, part := range parts {
			if part.Slice != label {
				continue
			}
			switch part.Dimension {
			case "industry":
				row.Industry += part.Contribution
			case "style":
				row.Style += part.Contribution
			case "cost":
				row.Cost += part.Contribution
			default:
				return SliceBreakdown{}, invalidf("unsupported attribution dimension %q", part.Dimension)
			}
		}
		row.Residual = row.Total - (row.Industry + row.Style + row.Cost)
		row.Balanced = math.Abs(row.Residual) <= SliceAttributionTolerance
		if !row.Balanced {
			out.Balanced = false
		}
		if gap := math.Abs(row.Residual); gap > out.MaxGap {
			out.MaxGap = gap
		}
		out.Rows = append(out.Rows, row)
	}
	if len(out.Rows) == 0 {
		return SliceBreakdown{}, invalidf("no slice in totals matches definition %q", def.ID)
	}
	return out, nil
}

// SliceTrade 是交易清单的一行（标准报告必须带清单）。
type SliceTrade struct {
	TradeID  string  `json:"trade_id"`
	Slice    string  `json:"slice"`
	PnL      float64 `json:"pnl"`
	Notional float64 `json:"notional"`
}

// SliceReportSection 是标准报告的切片章节（P5）。
type SliceReportSection struct {
	DefinitionID string          `json:"definition_id"`
	Version      string          `json:"version"`
	Caliber      string          `json:"caliber"`
	Rows         []SliceMetrics  `json:"rows"`
	Trades       []SliceTrade    `json:"trades"`
	Breakdown    *SliceBreakdown `json:"breakdown,omitempty"`
	Complete     bool            `json:"complete"`
	Note         string          `json:"note,omitempty"`
}

// BuildSliceReportSection 组装章节：缺交易清单 / 清单切片非法都拒绝。
func BuildSliceReportSection(def SliceDefinition, rows []SliceMetrics, trades []SliceTrade) (SliceReportSection, error) {
	if len(rows) == 0 {
		return SliceReportSection{}, &IncompleteError{Missing: "slice_rows"}
	}
	if len(trades) == 0 {
		return SliceReportSection{}, &IncompleteError{Missing: "slice_trades", Detail: "标准报告必须带交易清单"}
	}
	allowed := make(map[string]bool, len(def.Labels))
	for _, label := range def.Labels {
		allowed[label] = true
	}
	for _, trade := range trades {
		if trade.TradeID == "" {
			return SliceReportSection{}, invalidf("slice trade requires trade_id")
		}
		if !allowed[trade.Slice] {
			return SliceReportSection{}, invalidf("trade %q slice %q is not declared", trade.TradeID, trade.Slice)
		}
	}
	section := SliceReportSection{
		DefinitionID: def.ID,
		Version:      def.Version,
		Caliber:      SliceCaliberID,
		Rows:         rows,
		Trades:       trades,
	}
	section.Complete = true
	undetermined := 0
	for _, row := range rows {
		if !row.Known {
			undetermined++
			section.Complete = false
		}
	}
	if undetermined > 0 {
		section.Note = "有 " + strconv.Itoa(undetermined) + " 个切片不可判定（小样本/无观测），已显式标注"
	}
	return section, nil
}

// RegimeCandidate 是给 V-38（core pkg/risk）的切片证据一行。
type RegimeCandidate struct {
	Slice       string  `json:"slice"`
	Samples     int     `json:"samples"`
	Sharpe      float64 `json:"sharpe"`
	MaxDrawdown float64 `json:"max_drawdown"`
	Known       bool    `json:"known"`
	Note        string  `json:"note,omitempty"`
}

// SliceEvidence 是切片结果的证据载荷。
type SliceEvidence struct {
	DefinitionID string            `json:"definition_id"`
	Version      string            `json:"version"`
	Caliber      string            `json:"caliber"`
	Candidates   []RegimeCandidate `json:"candidates"`
	Known        int               `json:"known"`
	Undetermined int               `json:"undetermined"`
	Note         string            `json:"note,omitempty"`
}

// ExportSliceEvidence 把切片指标落成证据（必亏/不可判定的切片也不得被筛掉）。
func ExportSliceEvidence(def SliceDefinition, rows []SliceMetrics) (SliceEvidence, error) {
	if len(rows) == 0 {
		return SliceEvidence{}, &IncompleteError{Missing: "slice_rows"}
	}
	out := SliceEvidence{DefinitionID: def.ID, Version: def.Version, Caliber: SliceCaliberID}
	for _, row := range rows {
		candidate := RegimeCandidate{
			Slice:       row.Slice,
			Samples:     row.Samples,
			Sharpe:      row.Sharpe,
			MaxDrawdown: row.MaxDrawdown,
			Known:       row.Known,
			Note:        row.Note,
		}
		if !row.Known && candidate.Note == "" {
			candidate.Note = "不可判定"
		}
		if row.Known {
			out.Known++
		} else {
			out.Undetermined++
		}
		out.Candidates = append(out.Candidates, candidate)
	}
	if out.Undetermined > 0 {
		out.Note = "含 " + strconv.Itoa(out.Undetermined) + " 个不可判定切片，已原样上报（不得因必亏被筛掉）"
	}
	return out, nil
}

// winRate 是收益为正的期数占比。
func winRate(returns []float64) float64 {
	if len(returns) == 0 {
		return 0
	}
	wins := 0
	for _, r := range returns {
		if r > 0 {
			wins++
		}
	}
	return float64(wins) / float64(len(returns))
}

// bootstrapMeanCI 用固定种子给出均值区间（P2 的均值 CI；样本不足时拒绝）。
func bootstrapMeanCI(values []float64, rounds int, seed uint64) (Interval, error) {
	if len(values) < 2 {
		return Interval{}, &IncompleteError{Missing: "slice_ci", Detail: "样本不足以做 bootstrap"}
	}
	if rounds <= 0 {
		rounds = DefaultBootstrapRounds
	}
	rng := &splitmix{state: seed}
	means := make([]float64, 0, rounds)
	for i := 0; i < rounds; i++ {
		means = append(means, mean(resample(values, rng)))
	}
	alpha := (1 - DefaultCILevel) / 2
	return Interval{
		Lower:  quantile(means, alpha),
		Upper:  quantile(means, 1-alpha),
		Level:  DefaultCILevel,
		Method: "bootstrap",
	}, nil
}
