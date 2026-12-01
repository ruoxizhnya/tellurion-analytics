package analysis

// I-V34.P5（E-V34-3）：**容量-成本曲线**——策略在哪一档规模上收益被成本吃掉。
//
// ─── 为什么不能拿参与率截断当容量 ────────────────────────────────
//
// `TestParticipationCap`（core `pkg/risk`，E-V34-2）钉的是「单笔不超过当日量的
// `ParticipationCap`」：那是**事前截断**，回答「这一笔最多能报多少」。它不回答
// 「把组合放到 10 亿时，冲击成本会不会把 alpha 吃光」——截断金额随 ADT 线性变，
// 与策略的毛收益、价差、费用毫无关系，把它当容量结论等于说「容量恒等于 ADT×cap」。
// 两者都留着：截断管单笔可行性，本文件管规模上限。
//
// ─── 判据（可执行，不是报告模板）────────────────────────────────
//
// 规模网格 `AUM` 由调用方**预先声明**（不许按结果反推），逐点算：
//
//	participation = weight·AUM / (ADT·price)        // 委托金额 / 当次可交易金额
//	impact_bps    = k · participation^β            // 平方根冲击（β=0.5）
//	cost_bps      = spread_bps + fee_bps + impact_bps
//	net_bps       = gross_bps − cost_bps
//
// **容量 = net_bps 由正转负的过零点**，且必须存在过零点：网格只负责证明
// 「相邻两点一正一负」，容量在该区间内二分到净收益为 0（不用线性插值：
// 平方根曲线上插值残差可达 0.3 bps，而容量是要拿去和成本预算对账的数）。
//   - 所有网格点净收益仍为正 ⇒ **不可判定**（「未见顶」），不给数字、不给网格上界；
//   - 最小网格点已为负 ⇒ 容量 = 0（判定成立：任何规模都不赚钱）；
//   - ADT 不可判定 ⇒ **不可判定**（不是 0、不是无穷，见 `ADTObservation.Known`）。
//
// 「容量恒真」「缺 ADT 当 0」「把 ADT×cap 当容量」三种坏法都各有判据钉住
// （`capacity_test.go`）。

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

// CapacityCaliberID 是本文件的指标口径标识（进报告头与 metrics.json）。
const CapacityCaliberID = "capacity.cost-curve.v1"

var (
	// ErrCapacityModelUnregistered 表示成本模型不可用（缺版本 / 参数非法）。
	ErrCapacityModelUnregistered = errors.New("capacity: 成本模型未登记或不可用")
	// ErrCapacityGridInvalid 表示规模网格不可用（少于两点 / 非正 / 非递增 / 非有限）。
	ErrCapacityGridInvalid = errors.New("capacity: 规模网格不可用")
)

// ADTObservation 是容量曲线消费的流动性输入（core `pkg/risk` 取数口的输出）。
//
// `Known == false` 时 `Volume` 没有意义：这里**不**用 0 兜底——0 股 ADT 会让
// participation 变成 +Inf、冲击成本变成 +Inf，看起来像「容量为零」，实际是
// 「没有流动性结论」。所以未知必须原样传进来由 `ComputeCapacity` 判成不可判定。
type ADTObservation struct {
	Symbol string
	AsOf   time.Time
	// Volume 是成交量中位（股）。
	Volume float64
	// Price 是换算成交额用的价格（元/股），必须为正。
	Price float64
	// Window / Observations / Caliber 是口径构成（进报告，便于复核）。
	Window       int
	Observations int
	Caliber      string
	// Known 表示上一步是否得到可用 ADT；false 时 Volume 不得被使用。
	Known bool
	// Reason 在 Known 为假时点名缺什么。
	Reason string
}

// CapacityModel 是成本模型参数（全部必须显式登记，缺版本即拒绝）。
type CapacityModel struct {
	// Version 是模型版本（如 `cap-sqrt-v1`）；改参数必须换版本。
	Version string
	// GrossEdgeBps 是策略毛收益（bps，相对成交额）。
	GrossEdgeBps float64
	// SpreadBps 是往返价差成本（bps）。
	SpreadBps float64
	// FeeBps 是费用（佣金+印花税等，bps）。
	FeeBps float64
	// ImpactCoefficientBps 是冲击系数 k（100% 参与率时的冲击，bps）。
	ImpactCoefficientBps float64
	// ImpactExponent 是冲击指数 β（平方根模型取 0.5）。
	ImpactExponent float64
}

// Validate 校验模型可用；未登记 / 参数越域返回包裹 ErrCapacityModelUnregistered 的错误。
func (m CapacityModel) Validate() error {
	if strings.TrimSpace(m.Version) == "" {
		return fmt.Errorf("%w: 缺模型版本 —— 改参数必须换版本，否则容量结论无法归因", ErrCapacityModelUnregistered)
	}
	for name, v := range map[string]float64{
		"gross_edge_bps":         m.GrossEdgeBps,
		"spread_bps":             m.SpreadBps,
		"fee_bps":                m.FeeBps,
		"impact_coefficient_bps": m.ImpactCoefficientBps,
		"impact_exponent":        m.ImpactExponent,
	} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return fmt.Errorf("%w: %s 非有限数（%v）", ErrCapacityModelUnregistered, name, v)
		}
	}
	if m.SpreadBps < 0 || m.FeeBps < 0 {
		return fmt.Errorf("%w: spread_bps(%v) / fee_bps(%v) 不得为负", ErrCapacityModelUnregistered, m.SpreadBps, m.FeeBps)
	}
	if m.ImpactCoefficientBps <= 0 {
		return fmt.Errorf("%w: 冲击系数必须为正（0 等于「冲击不存在」，那容量会恒为网格上界）", ErrCapacityModelUnregistered)
	}
	if m.ImpactExponent <= 0 {
		return fmt.Errorf("%w: 冲击指数必须为正，得到 %v", ErrCapacityModelUnregistered, m.ImpactExponent)
	}
	return nil
}

// CapacityGrid 是**预先声明**的规模网格（组合 AUM，元）。
type CapacityGrid struct {
	AUM []float64
}

// Validate 校验网格：至少两点、全为正有限、严格递增。
//
// 不许「按结果反推网格」：网格一旦随结果伸缩，「容量的定义」就变成「网格的上界」，
// 结论恒真。
func (g CapacityGrid) Validate() error {
	if len(g.AUM) < 2 {
		return fmt.Errorf("%w: 至少需要两个规模点才能判断过零点，得到 %d 个", ErrCapacityGridInvalid, len(g.AUM))
	}
	prev := math.Inf(-1)
	for i, aum := range g.AUM {
		if math.IsNaN(aum) || math.IsInf(aum, 0) || aum <= 0 {
			return fmt.Errorf("%w: 第 %d 个规模 %v 非正或非有限", ErrCapacityGridInvalid, i, aum)
		}
		if aum <= prev {
			return fmt.Errorf("%w: 规模必须严格递增（第 %d 个 %v <= 前一个 %v）", ErrCapacityGridInvalid, i, aum, prev)
		}
		prev = aum
	}
	return nil
}

// CapacityPoint 是网格上一点的实测成本构成。
type CapacityPoint struct {
	AUM           float64
	OrderNotional float64
	Participation float64
	SpreadBps     float64
	FeeBps        float64
	ImpactBps     float64
	CostBps       float64
	GrossEdgeBps  float64
	NetEdgeBps    float64
}

// CapacityResult 是一次容量判定的结论。
type CapacityResult struct {
	// Known 表示是否得到确定的容量数。
	Known bool
	// Reason 在 Known 为假时点名「为什么不能给数」（未见顶 / ADT 不可判定）。
	Reason string
	// CapacityAUM / CapacityNotional 是容量的组合规模与对应委托金额（Known 为真时有意义）。
	CapacityAUM      float64
	CapacityNotional float64
	// ParticipationAtCapacity 是容量点的参与率；它**不等于**任何截断阈值，是成本曲线算出来的。
	ParticipationAtCapacity float64
	// NetEdgeBpsAtCapacity 应约等于 0（过零点定义）。
	NetEdgeBpsAtCapacity float64
	// Crossing 表示网格上是否观察到净收益由正转负的过零点。
	Crossing bool
	// Bottleneck 是容量点的主导成本项（impact / spread / fee）。
	Bottleneck string
	// Points 是逐点实测（报告与审计用）。
	Points []CapacityPoint
	// 口径与输入的身份。
	ModelVersion string
	Caliber      string
	ADTSymbol    string
	ADTAsOf      time.Time
	ADTVolume    float64
	Weight       float64
}

// ComputeCapacity 按预声明网格算容量-成本曲线并给出容量结论。
//
// 返回约定：
//   - 模型 / 网格 / 权重不可用 ⇒ error（装配错误，必须先修）；
//   - ADT 不可判定 ⇒ 结果 `Known == false` + `Reason`，`CapacityAUM == 0`（占位，不是容量 0）；
//   - 网格未见顶 ⇒ 结果 `Known == false` + `Reason`，`CapacityAUM == 0`；
//   - 得到结论（含「最小规模已为负 ⇒ 容量 0」）⇒ `Known == true`。
//
// 任何路径都不会在「没有过零点支撑」时返回一个正的容量数。
func ComputeCapacity(adt ADTObservation, model CapacityModel, grid CapacityGrid, weight float64) (CapacityResult, error) {
	if err := model.Validate(); err != nil {
		return CapacityResult{}, err
	}
	if err := grid.Validate(); err != nil {
		return CapacityResult{}, err
	}
	if math.IsNaN(weight) || math.IsInf(weight, 0) || weight <= 0 || weight > 1 {
		return CapacityResult{ModelVersion: model.Version, Caliber: CapacityCaliberID},
			fmt.Errorf("capacity: 目标权重必须落在 (0,1]，得到 %v", weight)
	}

	base := CapacityResult{
		ModelVersion: model.Version,
		Caliber:      CapacityCaliberID,
		ADTSymbol:    adt.Symbol,
		ADTAsOf:      adt.AsOf,
		ADTVolume:    adt.Volume,
		Weight:       weight,
	}

	// ① 流动性输入：未知即不可判定（不得用 0 兜底：0 股 ADT 会让参与率发散）。
	if !adt.Known {
		base.Reason = fmt.Sprintf("ADT 不可判定（%s）：%s", adt.Symbol, adt.Reason)
		return base, nil
	}
	if !positiveFinite(adt.Volume) || !positiveFinite(adt.Price) {
		base.Reason = fmt.Sprintf("ADT/价格不可用（volume=%v price=%v）—— 不得当作零容量", adt.Volume, adt.Price)
		return base, nil
	}

	dailyNotional := adt.Volume * adt.Price
	// pointAt 是成本曲线的单点求值：网格与过零点细化共用同一份公式，
	// 避免「网格一套、插值一套」两个口径。
	pointAt := func(aum float64) CapacityPoint {
		orderNotional := aum * weight
		participation := orderNotional / dailyNotional
		impact := model.ImpactCoefficientBps * math.Pow(participation, model.ImpactExponent)
		cost := model.SpreadBps + model.FeeBps + impact
		return CapacityPoint{
			AUM:           aum,
			OrderNotional: orderNotional,
			Participation: participation,
			SpreadBps:     model.SpreadBps,
			FeeBps:        model.FeeBps,
			ImpactBps:     impact,
			CostBps:       cost,
			GrossEdgeBps:  model.GrossEdgeBps,
			NetEdgeBps:    model.GrossEdgeBps - cost,
		}
	}

	points := make([]CapacityPoint, 0, len(grid.AUM))
	for _, aum := range grid.AUM {
		points = append(points, pointAt(aum))
	}
	base.Points = points

	// ② 最小规模已为负 ⇒ 容量 0 是**确定**结论（任何规模都不赚钱）。
	if points[0].NetEdgeBps <= 0 {
		base.Known = true
		base.CapacityAUM = 0
		base.CapacityNotional = 0
		base.ParticipationAtCapacity = 0
		base.NetEdgeBpsAtCapacity = points[0].NetEdgeBps
		base.Bottleneck = dominantCost(points[0])
		return base, nil
	}

	// ③ 找第一个非正点：找不到 = 网格太小，「未见顶」必须如实报不可判定。
	last := -1
	for i := range points {
		if points[i].NetEdgeBps > 0 {
			last = i
			continue
		}
		break
	}
	if last == len(points)-1 {
		base.Reason = fmt.Sprintf("网格未见顶：到 %.0f 元规模净收益仍为正（%.4f bps），必须扩大网格后才能给容量结论",
			points[last].AUM, points[last].NetEdgeBps)
		return base, nil
	}

	// ④ 过零点细化：容量 = 净收益恰好为 0 的规模。
	//
	// 网格只负责**证明过零点存在**（相邻两点一正一负），真正的容量在该区间内
	// 二分到净收益为 0：直接用线性插值会带着曲线的离散化误差（平方根曲线上
	// 插值残差可达 0.3 bps），而容量是一个会被拿去和成本预算对账的数。
	loA, hiA := points[last].AUM, points[last+1].AUM
	for i := 0; i < 200; i++ {
		mid := (loA + hiA) / 2
		if pointAt(mid).NetEdgeBps > 0 {
			loA = mid
		} else {
			hiA = mid
		}
		if hiA-loA <= 1e-12*hiA {
			break
		}
	}
	capacityAUM := (loA + hiA) / 2
	atCap := pointAt(capacityAUM)

	base.Known = true
	base.Crossing = true
	base.CapacityAUM = capacityAUM
	base.CapacityNotional = atCap.OrderNotional
	base.ParticipationAtCapacity = atCap.Participation
	base.NetEdgeBpsAtCapacity = atCap.NetEdgeBps
	base.Bottleneck = dominantCost(atCap)
	return base, nil
}

// dominantCost 返回该点最大的成本分项（impact / spread / fee）。
//
// 它回答「容量被什么卡住」，是诊断而非判据：容量本身来自过零点，不来自瓶颈。
func dominantCost(p CapacityPoint) string {
	best := "impact"
	value := p.ImpactBps
	if p.SpreadBps > value {
		best, value = "spread", p.SpreadBps
	}
	if p.FeeBps > value {
		best = "fee"
	}
	return best
}

// CapacityScenario 是报告里的一组「名称 + 结论」（主情形与不可判定样例）。
type CapacityScenario struct {
	Name   string
	Note   string
	Result CapacityResult
}

// SortCapacityScenarios 保证报告章节顺序稳定（按名称）。
func SortCapacityScenarios(in []CapacityScenario) []CapacityScenario {
	out := append([]CapacityScenario(nil), in...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// RenderCapacityReport 把实测结论渲染成 `reports/v2/E-V34-3/capacity.md`。
//
// 报告必须自带判据（过零点 + 不可判定的两种出口），否则半年后没人能复核这个
// 容量数是「算出来的」还是「抄来的」。
func RenderCapacityReport(scenarios []CapacityScenario, adt ADTObservation) string {
	var b strings.Builder
	b.WriteString("# E-V34-3 · 流动性门的 ADT 取数 + 容量-成本曲线（I-V34.P5）\n\n")
	b.WriteString("- 生成方式：`go test ./internal/analysis -run \"TestCapacityCurve|TestCapacityEvidence\" -count=1 -v` 的真实计算结果\n")
	b.WriteString("  （表格与结论由同一渲染函数从 `ComputeCapacity` 的输出生成，入库版本逐字节比对；不是手写期望值）。\n")
	b.WriteString("- 口径：`" + CapacityCaliberID + "`；成本模型 `net(AUM) = gross − spread − fee − k·(weight·AUM/(ADT·price))^β`。\n")
	b.WriteString("- 边界：ADT 由 core `pkg/risk` 的取数口给出（20 日中位、股数基），本仓**不重算** ADT；\n")
	b.WriteString("  参与率截断（ADT×cap）只说明单笔上限，不是容量结论——两者分别由 `TestParticipationCap` 与本节钉住。\n\n")

	b.WriteString("## 1. ADT 取数口输入\n\n")
	b.WriteString("| 项 | 取值 |\n|---|---|\n")
	b.WriteString(fmt.Sprintf("| 标的 | %s |\n", adt.Symbol))
	b.WriteString(fmt.Sprintf("| 基准日 as-of | %s |\n", adt.AsOf.Format("2006-01-02")))
	b.WriteString(fmt.Sprintf("| 口径 | %s（窗口 %d 交易日、有效观测 %d） |\n", adt.Caliber, adt.Window, adt.Observations))
	b.WriteString(fmt.Sprintf("| ADT（股） | %.0f |\n", adt.Volume))
	b.WriteString(fmt.Sprintf("| 价格（元/股） | %.4f |\n", adt.Price))
	b.WriteString(fmt.Sprintf("| 当日可交易金额（元） | %.0f |\n\n", adt.Volume*adt.Price))

	b.WriteString("## 2. 容量判据（可执行）\n\n")
	b.WriteString("1. 规模网格**预先声明**（见各情形表格），不按结果反推；\n")
	b.WriteString("2. 逐点算 `net = gross − spread − fee − k·participation^β`；\n")
	b.WriteString("3. **容量 = 净收益由正转负的过零点**：网格证明过零点存在，区间内二分到净收益为 0；\n")
	b.WriteString("4. 所有点净收益仍为正 ⇒ 「未见顶」，`Known=false`；最小点已为负 ⇒ 容量 0（成立的结论）；\n")
	b.WriteString("5. ADT 不可判定 ⇒ 「不可判定」，`Known=false`——不用 0 股兜底，也不退回网格上界。\n\n")

	for i, sc := range SortCapacityScenarios(scenarios) {
		b.WriteString(fmt.Sprintf("## %d. %s\n\n", i+3, sc.Name))
		if sc.Note != "" {
			b.WriteString(sc.Note + "\n\n")
		}
		res := sc.Result
		if len(res.Points) == 0 {
			b.WriteString("（无逐点数据：流动性输入不可判定，成本曲线不生成 —— 这正是「缺数据不补 0」的落点。）\n\n")
		} else {
			b.WriteString("| 规模 AUM（元） | 委托金额（元） | 参与率 | 冲击 (bps) | 成本 (bps) | 净收益 (bps) |\n")
			b.WriteString("|---|---|---|---|---|---|\n")
			for _, p := range res.Points {
				b.WriteString(fmt.Sprintf("| %.0f | %.0f | %.6f | %.4f | %.4f | %.4f |\n",
					p.AUM, p.OrderNotional, p.Participation, p.ImpactBps, p.CostBps, p.NetEdgeBps))
			}
			b.WriteString("\n")
		}
		if !res.Known {
			b.WriteString(fmt.Sprintf("**判定：不可判定** —— %s\n\n", res.Reason))
			continue
		}
		b.WriteString("| 结论项 | 实测 |\n|---|---|\n")
		b.WriteString(fmt.Sprintf("| 容量 AUM（元） | %.0f |\n", res.CapacityAUM))
		b.WriteString(fmt.Sprintf("| 容量委托金额（元） | %.0f |\n", res.CapacityNotional))
		b.WriteString(fmt.Sprintf("| 容量点参与率 | %.6f |\n", res.ParticipationAtCapacity))
		b.WriteString(fmt.Sprintf("| 容量点净收益 (bps) | %.6f |\n", res.NetEdgeBpsAtCapacity))
		b.WriteString(fmt.Sprintf("| 过零点 | %v |\n", res.Crossing))
		b.WriteString(fmt.Sprintf("| 瓶颈 | %s |\n", res.Bottleneck))
		b.WriteString(fmt.Sprintf("| 模型版本 | %s |\n\n", res.ModelVersion))
	}

	b.WriteString("## 截断 vs 容量（不可互相代替）\n\n")
	main, ok := firstKnown(scenarios)
	if ok {
		b.WriteString(fmt.Sprintf("- ADT×10%% 的截断金额 = %.0f 元（单笔上限，与 alpha/价差/费用无关）；\n",
			main.ADTVolume*adt.Price*0.10))
		b.WriteString(fmt.Sprintf("- 同一条款下的容量金额 = %.0f 元（成本曲线过零点，参与率 %.6f）。\n",
			main.CapacityNotional, main.ParticipationAtCapacity))
	}
	b.WriteString("- 两者的量纲相同、含义不同：截断回答「这一笔最多报多少」，容量回答「规模放到多大收益被成本吃光」。\n")
	return b.String()
}

// firstKnown 返回第一个得到确定结论的情形（报告末节的对照用它，不看排序）。
func firstKnown(scenarios []CapacityScenario) (CapacityResult, bool) {
	for _, sc := range scenarios {
		if sc.Result.Known && sc.Result.CapacityNotional > 0 {
			return sc.Result, true
		}
	}
	return CapacityResult{}, false
}
