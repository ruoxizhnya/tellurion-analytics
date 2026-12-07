package analysis

// V3.0 M1 · T7：Batch / Event 双引擎差异归因读模型（**只读**，纯内存，不落库）。
//
// 设计：tellurion-docs:docs/design/v3-0-m1-implementation-design.md §7（四类归因表 +
// 硬判据）与 §8.1 的 T7 行。边界见本仓 AGENTS.md §3 与 ADR-048：本文件**只对照两侧
// 引擎各自已经算好的指标做差**，不重算任何指标、不写回、不建表——因此没有 DDL，
// 也不碰 `analysis.*` 的任何一张结果表。
//
// 本节实现的判据（「未归因不得宣称一致」的机械版，01 §5.3 第 3 条）：
//
//	delta != 0（超出容差）且该指标无归因 ⇒ 结论必须是 inconclusive，
//	**不得**降级成 consistent，也不得以「大致一致」代替归因。
//
// 归因必须落在四类**闭集**（cost / timing / constraints / approximation）里，且每条
// 归因都要带证据坐标 `content_hash`（64 位小写 hex）——没有证据的「归因」只是断言，
// 不算归因，因此这里对空 / 非 hex 的证据坐标 fail-closed。
//
// 确定性：同输入两次 Build 的序列化逐字节一致。`Attribution` 与 `Unattributed` 显式
// 排序；`Deltas` 是 map，但对外一律经 `SortedDeltaKeys()` 按键升序输出（不信 map
// 迭代序）。
//
// 不变量（与既有 `attribution.go` 的因子 / Brinson 归因**无关**，互不引用）：
//  1. 一条归因只属于一类，不许跨类混用（Class 闭集校验）。
//  2. 同一指标可有多类（例如 cost 60% + timing 40%）；其 `Σamount` 与 delta 的一致性
//     只在 Tolerance 内成立，超出即 `ErrAttributionOverExplains`（不静默接受）。
//  3. 归因项本身不改变 delta：本模型只做归类与覆盖判定，不改数。

import (
	"errors"
	"fmt"
	"math"
	"sort"
)

// DiffClass 是差异归因的类别——**闭集**，不许自造第五类（设计 §7 表）。
type DiffClass string

const (
	// DiffCost 是费用 / 滑点 / 冲击模型版本或参数不同造成的 delta。
	DiffCost DiffClass = "cost"
	// DiffTiming 是执行时点（fill_timing、as_of 对齐）不同造成的 delta。
	DiffTiming DiffClass = "timing"
	// DiffConstraints 是涨跌停 / 停牌 / 流动性 / 最小手数 / 集中度裁剪造成的 delta。
	DiffConstraints DiffClass = "constraints"
	// DiffApproximation 是浮点归一、权重离散化、线性缩放等近似造成的 delta。
	DiffApproximation DiffClass = "approximation"
)

// Valid 报告类别是否属于四类闭集。
func (c DiffClass) Valid() bool {
	switch c {
	case DiffCost, DiffTiming, DiffConstraints, DiffApproximation:
		return true
	default:
		return false
	}
}

// DiffConclusion 是差异比较的**三态**结论。
type DiffConclusion string

const (
	// DiffConsistent 表示全部 delta 都在容差内（没有任何非零 delta）。
	DiffConsistent DiffConclusion = "consistent"
	// DiffAttributed 表示有非零 delta，且每一条都被归因覆盖。
	DiffAttributed DiffConclusion = "inconsistent_attributed"
	// DiffInconclusive 表示有非零 delta，且至少一条没有归因——
	// 这是「未归因不得宣称一致」的机械判据，也是唯一的「我不确定」出口。
	DiffInconclusive DiffConclusion = "inconclusive"
)

// 指标名词表：`Metrics` 的字段集合，也是 `Deltas` / `AttributionItem.Metric` /
// `Unattributed` 的键空间（设计 §7 的 delta 载体）。
//
// 词表是**本包唯一一套**：`sharpe` / `max_drawdown` 复用 shadow.go 的同名字面量常量
// （两处是同一预注册指标名，不另写一份字符串），这里只补差异模型需要的另外两个。
const (
	MetricTotalReturn = "total_return"
	MetricTradeCount  = "trade_count"
)

// diffMetricNames 是词表的**固定顺序**（delta 的计算顺序；输出前仍会再排序）。
var diffMetricNames = []string{MetricTotalReturn, MetricSharpe, MetricMaxDrawdown, MetricTradeCount}

// ErrAttributionOverExplains 表示某指标的归因总量与 delta 不一致（超出 Tolerance）。
//
// 校验是**双向**的一致性校验（Σamount 必须落在 delta±Tolerance 内）：多解释与少解释
// 都不被静默接受。哨兵名沿用设计里的措辞（over-explains），语义是「归因账对不上」。
// 这是本地校验哨兵，不进 wire：它替换的是「静默接受一本对不上的账」。
var ErrAttributionOverExplains = errors.New("attribution over-explains metric delta")

// Metrics 是两侧**共用**的指标集合：两侧由各自引擎算好，本模型只做差。
//
// TradeCount 用 float64 是为了与其他指标统一做 delta（计数在容差比较里当普通数值）。
//
// JSON 标签只服务 wire 与报告体（V3.0 M2 T6a）：键名 = 指标名词表，**不改任何判定**。
type Metrics struct {
	TotalReturn float64 `json:"total_return"`
	Sharpe      float64 `json:"sharpe"`
	MaxDrawdown float64 `json:"max_drawdown"`
	TradeCount  float64 `json:"trade_count"`
}

// value 返回指标名对应的数值；未知指标名返回 ok=false（词表只认 diffMetricNames）。
func (m Metrics) value(name string) (float64, bool) {
	switch name {
	case MetricTotalReturn:
		return m.TotalReturn, true
	case MetricSharpe:
		return m.Sharpe, true
	case MetricMaxDrawdown:
		return m.MaxDrawdown, true
	case MetricTradeCount:
		return m.TradeCount, true
	default:
		return 0, false
	}
}

// AttributionItem 是一条归因：哪个指标的 delta、属于哪一类、解释多少、证据在哪。
//
// EvidenceRef 是归因依据的**内容坐标**（64 位小写 hex 的 content_hash）：没有证据坐标
// 的归因一律拒绝（fail-closed），否则「归因」会退化成「我说是成本就是成本」。
//
// JSON 标签（V3.0 M2 T6a）只服务 wire 与报告体；校验判据一个字没动。
type AttributionItem struct {
	Metric      string    `json:"metric"`       // 指标名，必须在 Metrics 的字段集合里
	Class       DiffClass `json:"class"`        // 四类闭集之一，一条只属于一类
	Amount      float64   `json:"amount"`       // 该类解释的 delta 量（batch - event 方向）
	EvidenceRef string    `json:"evidence_ref"` // 64 位小写 hex：归因依据的内容坐标
}

// DiffInput 是差异归因的输入。Attribution 由调用方（人或工具）给出，
// 本模型只校验与归类，不生成归因（生成归因需要读证据，那是调用方的事）。
//
// JSON 标签（V3.0 M2 T6a）是 wire 请求形状：`POST /api/analysis/batch-event-diff`
// 直接严格解码成这个结构。判定判据（`validateDiffInput`）一个字没动。
type DiffInput struct {
	DefinitionHash string            `json:"definition_hash"`
	BatchRunID     string            `json:"batch_run_id"`
	EventRunID     string            `json:"event_run_id"`
	Batch          Metrics           `json:"batch"`
	Event          Metrics           `json:"event"`
	Tolerance      float64           `json:"tolerance"`    // 每指标统一的判等容差（>=0）；0 = 严格相等
	Attribution    []AttributionItem `json:"attributions"` // 由调用方给出，本模型只校验与归类
}

// BatchEventDiff 是差异归因的读模型（内存，不落库）。
type BatchEventDiff struct {
	DefinitionHash string
	BatchRunID     string
	EventRunID     string
	Batch          Metrics
	Event          Metrics
	Deltas         map[string]float64 // 仅非零（|delta| > Tolerance）项；键 = 指标名，方向 = batch - event
	Attribution    []AttributionItem  // 按 metric 升序、再 class 升序
	Unattributed   []string           // 有 delta 但无归因的指标名，升序
	Conclusion     DiffConclusion
}

// BuildBatchEventDiff 校验输入、计算 delta、判定归因覆盖与三态结论。
//
// 方向（写死）：`delta = batch - event`。正数 = batch 比 event 高；因此归因的 Amount
// 也用同一方向（cost 解释「batch 比 event 多花的钱 ⇒ 正」，反之取负）。
//
// 输入不合规（缺 hash、类别越界、证据非 hex、amount 与 delta 不符）一律返回 error，
// 不返回一个「看着像结论」的值。
func BuildBatchEventDiff(in DiffInput) (BatchEventDiff, error) {
	if err := validateDiffInput(in); err != nil {
		return BatchEventDiff{}, err
	}

	attribution := sortedAttribution(in.Attribution)

	// 每指标的归因总量（同一指标可有多类，允许负数分项）。
	explained := make(map[string]float64, len(attribution))
	for _, item := range attribution {
		explained[item.Metric] += item.Amount
	}

	deltas := make(map[string]float64, len(diffMetricNames))
	for _, name := range diffMetricNames {
		batch, _ := in.Batch.value(name)
		event, _ := in.Event.value(name)
		delta := batch - event
		if math.Abs(delta) > in.Tolerance {
			deltas[name] = delta
		}
	}

	// 归因总量必须能对上 delta（容差内）；否则是「多解释」，不能静默接受。
	for _, name := range diffMetricNames {
		sum, ok := explained[name]
		if !ok {
			continue
		}
		batch, _ := in.Batch.value(name)
		event, _ := in.Event.value(name)
		delta := batch - event
		if math.Abs(sum-delta) > in.Tolerance {
			return BatchEventDiff{}, fmt.Errorf("%w: metric %q delta %v explained by %v (tolerance %v)",
				ErrAttributionOverExplains, name, delta, sum, in.Tolerance)
		}
	}

	var unattributed []string
	for _, name := range diffMetricNames {
		if _, hasDelta := deltas[name]; !hasDelta {
			continue
		}
		if _, hasAttribution := explained[name]; !hasAttribution {
			unattributed = append(unattributed, name)
		}
	}
	sort.Strings(unattributed)

	out := BatchEventDiff{
		DefinitionHash: in.DefinitionHash,
		BatchRunID:     in.BatchRunID,
		EventRunID:     in.EventRunID,
		Batch:          in.Batch,
		Event:          in.Event,
		Deltas:         deltas,
		Attribution:    attribution,
		Unattributed:   unattributed,
	}

	switch {
	case len(deltas) == 0:
		// 没有任何超出容差的 delta：两侧一致。
		out.Conclusion = DiffConsistent
	case len(unattributed) == 0:
		// 每一条 delta 都被证据-backed 的归因覆盖。
		out.Conclusion = DiffAttributed
	default:
		// 有 delta 却没有归因：**只能**是 inconclusive（「未归因不得宣称一致」）。
		out.Conclusion = DiffInconclusive
	}
	return out, nil
}

// SortedDeltaKeys 返回 Deltas 的键按升序排列（稳定输出，不信 map 迭代序）。
func (d BatchEventDiff) SortedDeltaKeys() []string {
	keys := make([]string, 0, len(d.Deltas))
	for name := range d.Deltas {
		keys = append(keys, name)
	}
	sort.Strings(keys)
	return keys
}

// validateDiffInput 是 fail-closed 的输入校验。
func validateDiffInput(in DiffInput) error {
	if len(in.DefinitionHash) != 64 || !isHex(in.DefinitionHash) {
		return invalidf("diff: definition_hash %q is not 64 lowercase hex", in.DefinitionHash)
	}
	if in.BatchRunID == "" {
		return invalidf("diff: batch_run_id is required")
	}
	if in.EventRunID == "" {
		return invalidf("diff: event_run_id is required")
	}
	// NaN 也会在这里被拒：`!(NaN >= 0)` 为真。
	if !(in.Tolerance >= 0) {
		return invalidf("diff: tolerance %v must be >= 0", in.Tolerance)
	}
	for i, item := range in.Attribution {
		if !item.Class.Valid() {
			return invalidf("diff: attribution[%d] class %q is not one of cost/timing/constraints/approximation",
				i, item.Class)
		}
		if len(item.EvidenceRef) != 64 || !isHex(item.EvidenceRef) {
			return invalidf("diff: attribution[%d] evidence_ref %q is not 64 lowercase hex", i, item.EvidenceRef)
		}
		if _, ok := (Metrics{}).value(item.Metric); !ok {
			return invalidf("diff: attribution[%d] metric %q is not one of %v", i, item.Metric, diffMetricNames)
		}
	}
	return nil
}

// sortedAttribution 返回按 (metric, class, amount, evidence_ref) 升序的副本。
//
// 前两个键是输出契约（metric 升序、class 升序）；后两个是**全序补全**——同一指标同一
// 类别的多条（不同证据）若只按前两键排，等价元素顺序就不稳定，序列化会漂。
func sortedAttribution(in []AttributionItem) []AttributionItem {
	out := append([]AttributionItem(nil), in...)
	sort.Slice(out, func(i, j int) bool {
		if out[i].Metric != out[j].Metric {
			return out[i].Metric < out[j].Metric
		}
		if out[i].Class != out[j].Class {
			return out[i].Class < out[j].Class
		}
		if out[i].Amount != out[j].Amount {
			return out[i].Amount < out[j].Amount
		}
		return out[i].EvidenceRef < out[j].EvidenceRef
	})
	return out
}
