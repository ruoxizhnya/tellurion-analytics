package stress

// I-V14.P4（E-V14-1）：压力场景库（版本化）。
//
// 四类场景固定为闭集：流动性枯竭 / 跳空 / 相关性上升 / 波动突变。每个场景必须带
// `version`——缺版本或版本为空一律拒绝（设计 §1 V-14「场景版本缺失拒绝」），因为
// 「哪个场景、哪一版参数」是压力结论可复核的前提。
//
// 场景作用对象是「资产 × 逐期收益」面板（panel[a][t]），不是单条路径：相关性上升
// 只有多资产才成立，因此 apply 时按面板判，单资产面板施加相关性场景会被拒绝。
//
// 边界：本包只施加确定性变换，不重估模型、不改上游数据（入参面板深拷贝后使用）。

import (
	"math"
)

const (
	// ScenarioKindLiquidityDrought 是流动性枯竭（逐期成本拖累）。
	ScenarioKindLiquidityDrought = "liquidity_drought"
	// ScenarioKindGap 是跳空（单期冲击）。
	ScenarioKindGap = "gap"
	// ScenarioKindCorrelationRise 是相关性上升（与首资产的相关性抬到目标值）。
	ScenarioKindCorrelationRise = "correlation_rise"
	// ScenarioKindVolJump 是波动突变（窗口内波动放大）。
	ScenarioKindVolJump = "volatility_jump"
	// ScenarioCaliberID 是场景库施加的口径标识。
	ScenarioCaliberID = "stress.scenarios.v1"
)

// 场景参数名（闭集：多写一个键即拒绝，避免「潜规则参数」）。
const (
	ScenarioParamStart      = "start"
	ScenarioParamWindow     = "window"
	ScenarioParamShock      = "shock"
	ScenarioParamMultiplier = "multiplier"
	ScenarioParamCostBps    = "cost_bps"
	ScenarioParamTargetCorr = "target_corr"
)

// Scenario 是一个版本化压力场景。
type Scenario struct {
	ID      string             `json:"id"`
	Version string             `json:"version"`
	Kind    string             `json:"kind"`
	Params  map[string]float64 `json:"params"`
}

// ScenarioLibrary 是一个版本化的场景集合（报告只能引用已登记的场景）。
type ScenarioLibrary struct {
	ID        string     `json:"id"`
	Version   string     `json:"version"`
	Scenarios []Scenario `json:"scenarios"`
}

// ScenarioApplication 是「某个场景按哪一版施加到了哪一段」的记录。
type ScenarioApplication struct {
	ID      string `json:"id"`
	Version string `json:"version"`
	Kind    string `json:"kind"`
	Start   int    `json:"start"`
	Window  int    `json:"window"`
	Assets  int    `json:"assets"`
}

// ScenarioResult 是施加场景后的面板与施加记录（原面板不被改写）。
type ScenarioResult struct {
	Caliber        string                `json:"caliber"`
	LibraryID      string                `json:"library_id"`
	LibraryVersion string                `json:"library_version"`
	Panel          [][]float64           `json:"-"`
	Applied        []ScenarioApplication `json:"applied"`
}

// NewScenarioLibrary 校验并规范化场景库。
func NewScenarioLibrary(id, version string, scenarios []Scenario) (ScenarioLibrary, error) {
	return validateScenarioLibrary(ScenarioLibrary{ID: id, Version: version, Scenarios: scenarios})
}

// validateScenarioLibrary 是库级校验（版本必填、逐条合法、ID 不重复）。
//
// 构造函数与 ApplyScenarios 共用同一份：结构体字面量建出来的库也躲不过校验，
// 否则「版本缺失拒绝」可以靠绕过构造函数失效。
func validateScenarioLibrary(lib ScenarioLibrary) (ScenarioLibrary, error) {
	if lib.ID == "" || lib.Version == "" {
		return ScenarioLibrary{}, invalidf("scenario library requires id and version")
	}
	if len(lib.Scenarios) == 0 {
		return ScenarioLibrary{}, invalidf("scenario library %q has no scenario", lib.ID)
	}
	seen := make(map[string]bool, len(lib.Scenarios))
	out := make([]Scenario, 0, len(lib.Scenarios))
	for _, sc := range lib.Scenarios {
		normalized, err := validateScenario(sc)
		if err != nil {
			return ScenarioLibrary{}, err
		}
		if seen[normalized.ID] {
			return ScenarioLibrary{}, invalidf("scenario library %q has duplicate scenario %q", lib.ID, normalized.ID)
		}
		seen[normalized.ID] = true
		out = append(out, normalized)
	}
	return ScenarioLibrary{ID: lib.ID, Version: lib.Version, Scenarios: out}, nil
}

// validateScenario 校验单条场景（版本、闭集 kind、参数名与取值范围）。
func validateScenario(sc Scenario) (Scenario, error) {
	if sc.ID == "" {
		return Scenario{}, invalidf("scenario requires id")
	}
	if sc.Version == "" {
		return Scenario{}, invalidf("scenario %q requires version", sc.ID)
	}
	switch sc.Kind {
	case ScenarioKindLiquidityDrought, ScenarioKindGap, ScenarioKindCorrelationRise, ScenarioKindVolJump:
	default:
		return Scenario{}, invalidf("scenario %q has unsupported kind %q", sc.ID, sc.Kind)
	}
	required := scenarioRequiredParams(sc.Kind)
	params := make(map[string]float64, len(required))
	for _, name := range required {
		v, ok := sc.Params[name]
		if !ok {
			return Scenario{}, invalidf("scenario %q missing param %q", sc.ID, name)
		}
		params[name] = v
	}
	for name := range sc.Params {
		if !containsParam(required, name) {
			return Scenario{}, invalidf("scenario %q has unknown param %q", sc.ID, name)
		}
	}
	if err := validateScenarioParams(sc.ID, sc.Kind, params); err != nil {
		return Scenario{}, err
	}
	return Scenario{ID: sc.ID, Version: sc.Version, Kind: sc.Kind, Params: params}, nil
}

func scenarioRequiredParams(kind string) []string {
	base := []string{ScenarioParamStart, ScenarioParamWindow}
	switch kind {
	case ScenarioKindGap:
		return append(base, ScenarioParamShock)
	case ScenarioKindVolJump:
		return append(base, ScenarioParamMultiplier)
	case ScenarioKindLiquidityDrought:
		return append(base, ScenarioParamCostBps)
	default:
		return append(base, ScenarioParamTargetCorr)
	}
}

func containsParam(names []string, want string) bool {
	for _, name := range names {
		if name == want {
			return true
		}
	}
	return false
}

func validateScenarioParams(id, kind string, params map[string]float64) error {
	start, err := intParam(id, params, ScenarioParamStart)
	if err != nil {
		return err
	}
	window, err := intParam(id, params, ScenarioParamWindow)
	if err != nil {
		return err
	}
	if start < 0 {
		return invalidf("scenario %q start %d must not be negative", id, start)
	}
	if window < 1 {
		return invalidf("scenario %q window %d must be at least 1", id, window)
	}
	switch kind {
	case ScenarioKindGap:
		shock := params[ScenarioParamShock]
		if shock >= 0 || shock <= -1 {
			return invalidf("scenario %q shock %v must be in (-1, 0)", id, shock)
		}
	case ScenarioKindVolJump:
		if params[ScenarioParamMultiplier] <= 1 {
			return invalidf("scenario %q multiplier %v must be greater than 1", id, params[ScenarioParamMultiplier])
		}
	case ScenarioKindLiquidityDrought:
		cost := params[ScenarioParamCostBps]
		if cost <= 0 || cost >= 10000 {
			return invalidf("scenario %q cost_bps %v must be in (0, 10000)", id, cost)
		}
	case ScenarioKindCorrelationRise:
		corr := params[ScenarioParamTargetCorr]
		if corr <= -1 || corr >= 1 {
			return invalidf("scenario %q target_corr %v must be in (-1, 1)", id, corr)
		}
	}
	return nil
}

// intParam 取整数参数（浮点尾巴视为非法，不静默取整）。
func intParam(id string, params map[string]float64, name string) (int, error) {
	v := params[name]
	if v != math.Trunc(v) {
		return 0, invalidf("scenario %q param %q must be an integer, got %v", id, name, v)
	}
	return int(v), nil
}

// ApplyScenarios 按库中顺序把场景施加到面板副本上。
func ApplyScenarios(panel [][]float64, lib ScenarioLibrary) (ScenarioResult, error) {
	validated, err := validateScenarioLibrary(lib)
	if err != nil {
		return ScenarioResult{}, err
	}
	if len(panel) == 0 {
		return ScenarioResult{}, incomplete("stress_panel", "面板为空")
	}
	rows := len(panel[0])
	if rows == 0 {
		return ScenarioResult{}, incomplete("stress_panel", "面板没有可施加的期数")
	}
	for a, series := range panel {
		if len(series) != rows {
			return ScenarioResult{}, invalidf("panel asset %d has %d periods, want %d", a, len(series), rows)
		}
	}

	out := make([][]float64, len(panel))
	for a := range panel {
		out[a] = append([]float64(nil), panel[a]...)
	}

	applied := make([]ScenarioApplication, 0, len(validated.Scenarios))
	for _, normalized := range validated.Scenarios {
		start, err := intParam(normalized.ID, normalized.Params, ScenarioParamStart)
		if err != nil {
			return ScenarioResult{}, err
		}
		window, err := intParam(normalized.ID, normalized.Params, ScenarioParamWindow)
		if err != nil {
			return ScenarioResult{}, err
		}
		if start+window > rows {
			return ScenarioResult{}, invalidf("scenario %q window [%d, %d) exceeds panel length %d",
				normalized.ID, start, start+window, rows)
		}
		if normalized.Kind == ScenarioKindCorrelationRise && len(out) < 2 {
			return ScenarioResult{}, invalidf("scenario %q needs at least 2 assets, panel has %d", normalized.ID, len(out))
		}
		if err := applyOne(out, normalized, start, window); err != nil {
			return ScenarioResult{}, err
		}
		applied = append(applied, ScenarioApplication{
			ID:      normalized.ID,
			Version: normalized.Version,
			Kind:    normalized.Kind,
			Start:   start,
			Window:  window,
			Assets:  len(out),
		})
	}
	return ScenarioResult{
		Caliber:        ScenarioCaliberID,
		LibraryID:      lib.ID,
		LibraryVersion: lib.Version,
		Panel:          out,
		Applied:        applied,
	}, nil
}

// applyOne 施加单个场景（out 已是副本，可就地改）。
func applyOne(out [][]float64, sc Scenario, start, window int) error {
	switch sc.Kind {
	case ScenarioKindGap:
		shock := sc.Params[ScenarioParamShock]
		for a := range out {
			out[a][start] += shock
		}
	case ScenarioKindVolJump:
		multiplier := sc.Params[ScenarioParamMultiplier]
		for a := range out {
			for i := start; i < start+window; i++ {
				out[a][i] *= multiplier
			}
		}
	case ScenarioKindLiquidityDrought:
		cost := sc.Params[ScenarioParamCostBps] / 10000
		for a := range out {
			for i := start; i < start+window; i++ {
				out[a][i] -= cost
			}
		}
	case ScenarioKindCorrelationRise:
		target := sc.Params[ScenarioParamTargetCorr]
		for a := 1; a < len(out); a++ {
			if err := raiseCorrelation(out[0], out[a], start, window, target); err != nil {
				return err
			}
		}
	}
	return nil
}

// raiseCorrelation 把 y 在窗口内与 x 的相关系数抬到 target：保留 y 的残差项，
// 只重标定它在 x 上的斜率（y' = βx + (y − β₀x)），因此不改变 y 的残差波动。
func raiseCorrelation(x, y []float64, start, window int, target float64) error {
	xw := x[start : start+window]
	yw := y[start : start+window]
	sdX := sampleStdDev(xw)
	if sdX == 0 {
		return invalidf("correlation scenario needs a non-degenerate lead asset")
	}
	meanY := mean(yw)
	// 残差 = y 去掉在 x 上的投影，保留其自身波动。
	slope := covariance(xw, yw) / variance(xw)
	resid := make([]float64, window)
	for i := range yw {
		resid[i] = yw[i] - meanY - slope*(xw[i]-mean(xw))
	}
	sdResid := sampleStdDev(resid)
	if sdResid == 0 {
		return invalidf("correlation scenario needs a non-degenerate follower asset")
	}
	beta := target * sdResid / (sdX * math.Sqrt(1-target*target))
	for i := range yw {
		yw[i] = beta*(xw[i]-mean(xw)) + resid[i] + meanY
	}
	return nil
}

func variance(values []float64) float64 {
	sd := sampleStdDev(values)
	return sd * sd
}

func covariance(x, y []float64) float64 {
	if len(x) != len(y) || len(x) < 2 {
		return 0
	}
	mx, my := mean(x), mean(y)
	sum := 0.0
	for i := range x {
		sum += (x[i] - mx) * (y[i] - my)
	}
	return sum / float64(len(x)-1)
}
