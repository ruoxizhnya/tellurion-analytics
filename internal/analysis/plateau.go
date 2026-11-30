package analysis

// I-V24.P1/P2/P3/P5（E-V24-1 / E-V24-2 / E-V24-4）：参数高原。
//
// 三件事按顺序钉住：
//   - P1 网格必须**预注册**（`NewParameterGrid` 是唯一构造入口；零值网格拒绝评估）；
//   - P2 邻域统计（均值/方差/最差分位/胜率/换手 + 热力图），样本不足标「不可判定」；
//   - P3 选择规则拒绝「孤立尖峰」——峰值点周围不如全域中位数时不算高原；
//   - P5 与 OOS 的相关性：无相关性 ⇒ 复核规则，不给「稳定」结论。
//
// 坐标口径：`GridCell.Index` 是各轴的下标（轴序 = `Axes` 顺序，值严格递增），
// 邻域 = 每个轴下标相差 ≤ 1 的全部点。指标一律按点的 `Sharpe` 比较，换手/胜率
// 只进入邻域统计，不参与排名。

import (
	"sort"
	"strconv"
	"strings"
)

const (
	// MinPlateauSamples 是邻域统计可下结论的最小已评估点数。
	MinPlateauSamples = 5
	// PlateauCaliberID 是参数高原统计的口径标识（ADR-048 D3：进报告头）。
	PlateauCaliberID = "plateau.neighborhood.v1"
	// DefaultPlateauWorstQuantile 是「最差分位」的分位点（下尾 10%）。
	DefaultPlateauWorstQuantile = 0.1
	// DefaultPlateauOOSThreshold 是 IS/OOS 秩相关可接受的最低值。
	DefaultPlateauOOSThreshold = 0.3
)

// GridCell 是网格里的一个点。
type GridCell struct {
	Index  []int              `json:"index"`
	Key    string             `json:"key"`
	Params map[string]float64 `json:"params"`
}

// ParameterGrid 是预注册的参数网格（唯一构造入口 `NewParameterGrid`）。
type ParameterGrid struct {
	GridID string      `json:"grid_id"`
	Axes   []GridParam `json:"axes"`
	cells  []GridCell
}

// NewParameterGrid 校验并展开网格。
//
// 拒绝：空 grid_id、无轴、空值列、重复轴名、值非严格递增（邻域要靠下标相邻）。
func NewParameterGrid(gridID string, axes []GridParam) (ParameterGrid, error) {
	gridID = strings.TrimSpace(gridID)
	if gridID == "" {
		return ParameterGrid{}, invalidf("grid_id is required")
	}
	if len(axes) == 0 {
		return ParameterGrid{}, invalidf("param grid requires at least one axis")
	}
	normalized := make([]GridParam, 0, len(axes))
	seen := make(map[string]bool, len(axes))
	for _, axis := range axes {
		name := strings.TrimSpace(axis.Name)
		if name == "" {
			return ParameterGrid{}, invalidf("param grid axis name is required")
		}
		if seen[name] {
			return ParameterGrid{}, invalidf("duplicate param grid axis %q", name)
		}
		seen[name] = true
		if len(axis.Values) == 0 {
			return ParameterGrid{}, invalidf("param grid axis %q has no values", name)
		}
		values := append([]float64(nil), axis.Values...)
		for i := 1; i < len(values); i++ {
			if !(values[i-1] < values[i]) {
				return ParameterGrid{}, invalidf("param grid axis %q values must be strictly increasing at index %d", name, i)
			}
		}
		normalized = append(normalized, GridParam{Name: name, Values: values})
	}

	grid := ParameterGrid{GridID: gridID, Axes: normalized}
	cells, err := expandGrid(normalized)
	if err != nil {
		return ParameterGrid{}, err
	}
	grid.cells = make([]GridCell, 0, len(cells))
	for _, params := range cells {
		index := make([]int, len(normalized))
		for i, axis := range normalized {
			index[i] = valueIndex(axis.Values, params[axis.Name])
		}
		grid.cells = append(grid.cells, GridCell{
			Index:  index,
			Key:    gridKey(normalized, index),
			Params: params,
		})
	}
	return grid, nil
}

// Declared 表示网格来自 `NewParameterGrid`（零值网格不可评估）。
func (g ParameterGrid) Declared() bool { return g.GridID != "" && len(g.cells) > 0 }

// Cells 返回网格点副本（出库即拷贝，防止调用方改坏已预注册的网格）。
func (g ParameterGrid) Cells() []GridCell {
	out := make([]GridCell, len(g.cells))
	for i, cell := range g.cells {
		out[i] = GridCell{
			Index:  append([]int(nil), cell.Index...),
			Key:    cell.Key,
			Params: cloneParams(cell.Params),
		}
	}
	return out
}

// Neighborhood 返回中心点及其邻域（每轴下标相差 ≤ 1），顺序 = 网格展开顺序。
func (g ParameterGrid) Neighborhood(center []int) ([]GridCell, error) {
	if !g.Declared() {
		return nil, invalidf("param grid is not declared")
	}
	if len(center) != len(g.Axes) {
		return nil, invalidf("center index has %d dims, want %d", len(center), len(g.Axes))
	}
	for i, idx := range center {
		if idx < 0 || idx >= len(g.Axes[i].Values) {
			return nil, invalidf("center index %d out of range on axis %q", idx, g.Axes[i].Name)
		}
	}
	out := make([]GridCell, 0, len(g.cells))
	for _, cell := range g.cells {
		if inNeighborhood(cell.Index, center) {
			out = append(out, cell)
		}
	}
	return out, nil
}

// CellByKey 按网格键取点。
func (g ParameterGrid) CellByKey(key string) (GridCell, bool) {
	for _, cell := range g.cells {
		if cell.Key == key {
			return cell, true
		}
	}
	return GridCell{}, false
}

func inNeighborhood(index, center []int) bool {
	for i := range center {
		if delta := index[i] - center[i]; delta < -1 || delta > 1 {
			return false
		}
	}
	return true
}

func valueIndex(values []float64, v float64) int {
	for i, candidate := range values {
		if candidate == v {
			return i
		}
	}
	return -1
}

// gridKey 生成稳定的点键：轴名按注册顺序、值用最短可逆表示。
func gridKey(axes []GridParam, index []int) string {
	parts := make([]string, 0, len(axes))
	for i, axis := range axes {
		parts = append(parts, axis.Name+"="+strconv.FormatFloat(axis.Values[index[i]], 'g', -1, 64))
	}
	return strings.Join(parts, "|")
}

func cloneParams(params map[string]float64) map[string]float64 {
	out := make(map[string]float64, len(params))
	for k, v := range params {
		out[k] = v
	}
	return out
}

// PlateauPoint 是一个点的实测指标（分数不足或未跑完时 Evaluated=false）。
type PlateauPoint struct {
	Key       string
	Sharpe    float64
	Turnover  float64
	WinRate   float64
	Evaluated bool
}

// NeighborhoodStats 是邻域统计（P2）。
type NeighborhoodStats struct {
	Caliber       string        `json:"caliber"`
	GridID        string        `json:"grid_id"`
	CenterKey     string        `json:"center_key"`
	Points        int           `json:"points"`
	Evaluated     int           `json:"evaluated"`
	Usable        bool          `json:"usable"`
	Note          string        `json:"note,omitempty"`
	Mean          float64       `json:"mean_sharpe"`
	StdDev        float64       `json:"stddev_sharpe"`
	WorstQuantile float64       `json:"worst_quantile_sharpe"`
	WinRate       float64       `json:"win_rate"`
	TurnoverMean  float64       `json:"turnover_mean"`
	Heatmap       []HeatmapCell `json:"heatmap"`
}

// HeatmapCell 是热力图的一格。
type HeatmapCell struct {
	Key       string             `json:"key"`
	Params    map[string]float64 `json:"params"`
	Sharpe    float64            `json:"sharpe"`
	Evaluated bool               `json:"evaluated"`
	Center    bool               `json:"center"`
}

// EvaluateNeighborhood 计算中心点邻域的统计与热力图（P2）。
func EvaluateNeighborhood(grid ParameterGrid, centerKey string, points []PlateauPoint) (NeighborhoodStats, error) {
	if !grid.Declared() {
		return NeighborhoodStats{}, invalidf("param grid is not declared")
	}
	center, ok := grid.CellByKey(centerKey)
	if !ok {
		return NeighborhoodStats{}, invalidf("center key %q is not in grid %q", centerKey, grid.GridID)
	}
	neighbors, err := grid.Neighborhood(center.Index)
	if err != nil {
		return NeighborhoodStats{}, err
	}
	byKey := indexPoints(points)

	stats := NeighborhoodStats{
		Caliber:   PlateauCaliberID,
		GridID:    grid.GridID,
		CenterKey: centerKey,
		Points:    len(neighbors),
	}
	sharpes := make([]float64, 0, len(neighbors))
	turnovers := make([]float64, 0, len(neighbors))
	winRateSum := 0.0
	for _, cell := range neighbors {
		point, evaluated := byKey[cell.Key]
		cellEvaluated := evaluated && point.Evaluated
		stats.Heatmap = append(stats.Heatmap, HeatmapCell{
			Key:       cell.Key,
			Params:    cloneParams(cell.Params),
			Sharpe:    point.Sharpe,
			Evaluated: cellEvaluated,
			Center:    cell.Key == centerKey,
		})
		if !cellEvaluated {
			continue
		}
		stats.Evaluated++
		sharpes = append(sharpes, point.Sharpe)
		turnovers = append(turnovers, point.Turnover)
		winRateSum += point.WinRate
	}
	stats.Usable = stats.Evaluated >= MinPlateauSamples
	if !stats.Usable {
		stats.Note = "样本不足：邻域已评估 " + strconv.Itoa(stats.Evaluated) +
			" < " + strconv.Itoa(MinPlateauSamples) + "，不可判定"
		return stats, nil
	}
	stats.Mean = mean(sharpes)
	stats.StdDev = sampleStdDev(sharpes)
	stats.WorstQuantile = quantile(sharpes, DefaultPlateauWorstQuantile)
	stats.WinRate = winRateSum / float64(len(sharpes))
	stats.TurnoverMean = mean(turnovers)
	return stats, nil
}

// indexPoints 把点按网格键索引（后出现的重复键覆盖前者，调用方不应重复）。
func indexPoints(points []PlateauPoint) map[string]PlateauPoint {
	out := make(map[string]PlateauPoint, len(points))
	for _, p := range points {
		out[p.Key] = p
	}
	return out
}

// quantile 是线性插值分位数（q ∈ [0,1]），输入会就地排序副本。
func quantile(values []float64, q float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sorted := append([]float64(nil), values...)
	sort.Float64s(sorted)
	if q <= 0 {
		return sorted[0]
	}
	if q >= 1 {
		return sorted[len(sorted)-1]
	}
	pos := q * float64(len(sorted)-1)
	lower := int(pos)
	upper := lower + 1
	if upper >= len(sorted) {
		return sorted[lower]
	}
	frac := pos - float64(lower)
	return sorted[lower] + frac*(sorted[upper]-sorted[lower])
}

// PlateauSelection 是选择规则（P3）的结论。
type PlateauSelection struct {
	GridID             string  `json:"grid_id"`
	CenterKey          string  `json:"center_key"`
	Accepted           bool    `json:"accepted"`
	Verdict            string  `json:"verdict"`
	Reason             string  `json:"reason,omitempty"`
	CenterSharpe       float64 `json:"center_sharpe"`
	NeighborMean       float64 `json:"neighbor_mean_sharpe"`
	OverallMedian      float64 `json:"overall_median_sharpe"`
	NeighborhoodUsable bool    `json:"neighborhood_usable"`
}

// SelectPlateauPoint 判断某个峰值点是不是真高原（P3）。
//
// 拒绝条件：邻域不可判定；或该点是全域峰值但邻域（不含自身）均值低于全域中位数
// —— 后者就是「孤立尖峰」的可执行定义。结果里必须写 verdict，不接受静默通过。
func SelectPlateauPoint(grid ParameterGrid, centerKey string, points []PlateauPoint) (PlateauSelection, error) {
	stats, err := EvaluateNeighborhood(grid, centerKey, points)
	if err != nil {
		return PlateauSelection{}, err
	}
	byKey := indexPoints(points)
	center := byKey[centerKey]

	all := make([]float64, 0, len(points))
	for _, p := range points {
		if p.Evaluated {
			all = append(all, p.Sharpe)
		}
	}
	out := PlateauSelection{
		GridID:             grid.GridID,
		CenterKey:          centerKey,
		CenterSharpe:       center.Sharpe,
		NeighborhoodUsable: stats.Usable,
	}
	if len(all) == 0 {
		return PlateauSelection{}, invalidf("no evaluated points in grid %q", grid.GridID)
	}
	out.OverallMedian = quantile(all, 0.5)

	neighborSharpes := make([]float64, 0, stats.Points)
	for _, cell := range stats.Heatmap {
		if cell.Center || !cell.Evaluated {
			continue
		}
		neighborSharpes = append(neighborSharpes, cell.Sharpe)
	}
	if len(neighborSharpes) == 0 {
		return PlateauSelection{}, &IncompleteError{Missing: "plateau_neighbors", Detail: centerKey}
	}
	out.NeighborMean = mean(neighborSharpes)

	if !stats.Usable {
		out.Verdict = "undetermined"
		out.Reason = stats.Note
		return out, nil
	}

	best := all[0]
	for _, v := range all[1:] {
		if v > best {
			best = v
		}
	}
	switch {
	case center.Sharpe >= best && out.NeighborMean < out.OverallMedian:
		out.Accepted = false
		out.Verdict = "rejected_isolated_spike"
		out.Reason = "该点是全域峰值，但邻域均值 (" + formatFloat(out.NeighborMean) +
			") 低于全域中位数 (" + formatFloat(out.OverallMedian) + ")：孤立尖峰不算高原"
	case out.NeighborMean < 0:
		out.Accepted = false
		out.Verdict = "rejected_unstable_neighborhood"
		out.Reason = "邻域均值为负：周围参数不可用"
	default:
		out.Accepted = true
		out.Verdict = "accepted_plateau"
	}
	return out, nil
}

// PlateauOOS 是 IS/OOS 相关性（P5）。
type PlateauOOS struct {
	Caliber     string  `json:"caliber"`
	GridID      string  `json:"grid_id"`
	Points      int     `json:"points"`
	Correlation float64 `json:"correlation"`
	Threshold   float64 `json:"threshold"`
	Known       bool    `json:"known"`
	Pass        bool    `json:"pass"`
	Note        string  `json:"note,omitempty"`
}

// CorrelatePlateauOOS 计算网格点上 IS 与 OOS 的 Pearson 相关（P5）。
//
// 无相关性（corr < threshold）⇒ Pass=false，调用方必须复核规则而不是宣称稳定；
// 样本不足或任一侧退化（方差为 0）⇒ Known=false，不给数值结论。
func CorrelatePlateauOOS(grid ParameterGrid, isSharpe, oosSharpe []float64, threshold float64) (PlateauOOS, error) {
	if !grid.Declared() {
		return PlateauOOS{}, invalidf("param grid is not declared")
	}
	if len(isSharpe) != len(grid.Cells()) || len(oosSharpe) != len(isSharpe) {
		return PlateauOOS{}, invalidf("is/oos series must align with grid: grid %d, is %d, oos %d",
			len(grid.Cells()), len(isSharpe), len(oosSharpe))
	}
	if threshold == 0 {
		threshold = DefaultPlateauOOSThreshold
	}
	if threshold < 0 || threshold > 1 {
		return PlateauOOS{}, invalidf("threshold must be within (0, 1]")
	}
	out := PlateauOOS{Caliber: PlateauCaliberID, GridID: grid.GridID, Points: len(isSharpe), Threshold: threshold}
	if len(isSharpe) < MinPlateauSamples {
		out.Note = "样本不足：" + strconv.Itoa(len(isSharpe)) + " 点 < " + strconv.Itoa(MinPlateauSamples) + "，不可判定"
		return out, nil
	}
	corr := pearson(isSharpe, oosSharpe)
	if corr != corr {
		out.Note = "相关系数不可判定：任一侧方差为 0"
		return out, nil
	}
	out.Known = true
	out.Correlation = corr
	out.Pass = corr >= threshold
	if !out.Pass {
		out.Note = "IS/OOS 相关性低于阈值，需复核选择规则"
	}
	return out, nil
}

func formatFloat(v float64) string { return strconv.FormatFloat(v, 'f', 4, 64) }
