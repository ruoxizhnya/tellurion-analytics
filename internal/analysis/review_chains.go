package analysis

// V3.0 M2 · T6b：投资 / 技术双重复核的**证据链报告**领域层
// （设计 tellurion-docs:docs/design/v3-0-m2-implementation-design.md §1 第 1 条、§3.3、§6）。
//
// 边界（改这里之前先读）：
//   - **报告只产「证据链」，不产「批准」**：本报告体只有 complete / incomplete /
//     unavailable 三态（与 T2 bundle 的 coverage 同判据）。结论四态
//     （approved / rejected / challenged）是复核**声明**，归 orchestration 的
//     `/api/promotions/reviews`（设计 C-4 / T3）——本仓报告体里**不出现**这四个词，
//     防「报告自己批准自己」（设计 §5：unavailable 不得降级、缺证据不得晋级）。
//   - **只聚合调用方给的坐标**：本仓不重算指标、不读 core、不写编排侧证据。
//     每一项复核都是调用方给的 present / absent / unavailable 声明 + 证据坐标；
//     「没查」必须显式声明为 absent 条目（带 note），缺项省略一律 400——
//     否则「少查一项」会被静默升格成「查齐了」。
//   - **Status 是派生值，不是自报值**：输入形状里没有 status 字段，状态由
//     items 机械派生（`ReviewChainStatus`），调用方自报不了；报告间不得互借状态。
//   - 复核清单是**闭集**（白皮书 §6.1），两条链各恰好 5 项，不得增删。

import (
	"sort"
	"strings"
)

// 两条复核链的名字（闭集：只有这两条，与 contracts `review.Attestation.chain` 对齐）。
const (
	ReviewChainInvestment = "investment"
	ReviewChainTechnical  = "technical"
)

// 报告体口径版本（改报告体形状 ⇒ 升版本 + 改 docs/api-schema.md）。
const (
	InvestmentValidationCaliber = "investment_validation.v1"
	TechnicalValidationCaliber  = "technical_validation.v1"
)

// 复核项的三态声明（与 `evidence.PackItem` 的三态同词表）。
const (
	ReviewItemPresent     = "present"
	ReviewItemAbsent      = "absent"
	ReviewItemUnavailable = "unavailable"
)

// 报告状态的三态（机械派生，不是声明）。
const (
	ReviewReportComplete    = "complete"
	ReviewReportIncomplete  = "incomplete"
	ReviewReportUnavailable = "unavailable"
)

// reviewChainItems 是两条链的复核清单——**闭集**（白皮书 §6.1），不得增删。
//
// 投资 `investment`：假设 / 经济机制、股票池 / 标签 / 基准 / 持有期、样本外 /
// 成本 / 容量 / 暴露、多重检验、收益集中度。
// 技术 `technical`：实现忠实度、制品 / 特征 / 数据身份、测试 / 重放覆盖、
// 权限 / 回退、Batch/Event 差异被解释。
var reviewChainItems = map[string][]string{
	ReviewChainInvestment: {
		"hypothesis_economic_mechanism",
		"universe_label_baseline_fit",
		"oos_cost_capacity_exposure",
		"multiple_testing",
		"return_concentration",
	},
	ReviewChainTechnical: {
		"definition_fidelity",
		"artifact_identity",
		"test_and_replay_coverage",
		"permission_and_rollback",
		"batch_event_diff_explained",
	},
}

// reviewChainItemNames 返回链的闭集副本（错误信息里点名用，防外部改闭集）。
func reviewChainItemNames(chain string) ([]string, bool) {
	items, ok := reviewChainItems[chain]
	if !ok {
		return nil, false
	}
	return append([]string(nil), items...), true
}

// ReviewChainItem 是复核清单里的一项声明：哪一项、查没查（三态）、证据在哪。
//
// present 必须带 `ref`（`scheme://` 形式的内容坐标）+ `hash`（64 位小写 hex）——
// 没有坐标的「我查过了」只是断言；absent / unavailable 必须不带坐标但必须带
// note（为什么没查 / 为什么拿不到），否则「没查」会被静默当成「查了」。
type ReviewChainItem struct {
	Item   string `json:"item"`
	Status string `json:"status"`
	Ref    string `json:"ref,omitempty"`
	Hash   string `json:"hash,omitempty"`
	Note   string `json:"note,omitempty"`
}

// Validate 校验单项声明。chain 决定 item 的闭集；错误一律点名链、项与传入值。
func (it ReviewChainItem) Validate(chain string) error {
	closed, ok := reviewChainItemNames(chain)
	if !ok {
		return invalidf("review chain %q is not one of investment/technical", chain)
	}
	known := false
	for _, name := range closed {
		if name == it.Item {
			known = true
			break
		}
	}
	if !known {
		return invalidf("review chain %q: item %q is not in the closed set %v", chain, it.Item, closed)
	}
	switch it.Status {
	case ReviewItemPresent:
		if !strings.Contains(it.Ref, "://") {
			return invalidf("review chain %q item %q: present requires a ref with a scheme:// coordinate, got %q",
				chain, it.Item, it.Ref)
		}
		if len(it.Hash) != 64 || !isHex(it.Hash) {
			return invalidf("review chain %q item %q: present requires a 64 lowercase hex hash, got %q",
				chain, it.Item, it.Hash)
		}
	case ReviewItemAbsent, ReviewItemUnavailable:
		if it.Ref != "" || it.Hash != "" {
			return invalidf("review chain %q item %q: status %q must not carry ref/hash",
				chain, it.Item, it.Status)
		}
		if it.Note == "" {
			return invalidf("review chain %q item %q: status %q requires a non-empty note stating why it was not checked or unavailable",
				chain, it.Item, it.Status)
		}
	default:
		return invalidf("review chain %q item %q: status %q is not one of present/absent/unavailable",
			chain, it.Item, it.Status)
	}
	return nil
}

// ReviewChainStatus 由 items 机械派生报告状态（与 T2 bundle 的 coverage 同判据）：
// 任一 unavailable ⇒ unavailable（优先级最高）；否则任一 absent ⇒ incomplete；
// 否则 complete。它只吃 items——调用方自报不进这条路径。
func ReviewChainStatus(items []ReviewChainItem) string {
	unavailable, absent := false, false
	for _, it := range items {
		switch it.Status {
		case ReviewItemUnavailable:
			unavailable = true
		case ReviewItemAbsent:
			absent = true
		}
	}
	switch {
	case unavailable:
		return ReviewReportUnavailable
	case absent:
		return ReviewReportIncomplete
	default:
		return ReviewReportComplete
	}
}

// ReviewChainInput 是双链报告的请求形状（wire 严格解码；没有 status 字段——
// 状态必须由 items 派生，调用方自报不了）。
type ReviewChainInput struct {
	Chain          string            `json:"chain"`
	DefinitionHash string            `json:"definition_hash"`
	Items          []ReviewChainItem `json:"items"`
}

// ReviewChainReport 是复核证据链报告体：输入坐标 + 逐项声明 + 派生状态。
//
// wire 键名用 `review_status` 而不是 `status`：POST 的扁平信封里 `status` 已经是
// 报告**作业态**（pending / completed / failed，公共前缀字段），复核三态若也叫
// status 会被信封覆盖——两个「状态」必须名字分开，各自的语义都不可丢。
type ReviewChainReport struct {
	Chain          string            `json:"chain"`
	DefinitionHash string            `json:"definition_hash"`
	Items          []ReviewChainItem `json:"items"`
	Status         string            `json:"review_status"`
	Caliber        string            `json:"caliber"`
}

// buildReviewChainItems 校验「恰好覆盖链的 5 项闭集」：未知项、重复项、缺项都拒；
// 缺项必须以显式 absent / unavailable 条目补齐，不得省略。返回按项名升序的副本
// （同输入不同顺序 ⇒ 同一份报告体，指纹稳定）。
func buildReviewChainItems(chain string, in []ReviewChainItem) ([]ReviewChainItem, error) {
	closed, ok := reviewChainItemNames(chain)
	if !ok {
		return nil, invalidf("review chain %q is not one of investment/technical", chain)
	}
	seen := make(map[string]int, len(in))
	for i, it := range in {
		if err := it.Validate(chain); err != nil {
			return nil, err
		}
		if prev, dup := seen[it.Item]; dup {
			return nil, invalidf("review chain %q: item %q declared twice (positions %d and %d)",
				chain, it.Item, prev, i)
		}
		seen[it.Item] = i
	}
	var missing []string
	for _, name := range closed {
		if _, ok := seen[name]; !ok {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		return nil, invalidf("review chain %q: items %v are missing — an unchecked item must be declared explicitly as an absent entry, not omitted",
			chain, missing)
	}
	out := append([]ReviewChainItem(nil), in...)
	sort.Slice(out, func(i, j int) bool { return out[i].Item < out[j].Item })
	return out, nil
}

// buildReviewChainReport 是两个构造函数共用的装配：校验 chain / definition_hash /
// items 闭集覆盖，Status 机械派生。
func buildReviewChainReport(chain, caliber string, in ReviewChainInput) (ReviewChainReport, error) {
	if in.Chain != chain {
		return ReviewChainReport{}, invalidf("review chain report: input chain %q does not match %q", in.Chain, chain)
	}
	if len(in.DefinitionHash) != 64 || !isHex(in.DefinitionHash) {
		return ReviewChainReport{}, invalidf("review chain %q: definition_hash %q is not 64 lowercase hex",
			chain, in.DefinitionHash)
	}
	items, err := buildReviewChainItems(chain, in.Items)
	if err != nil {
		return ReviewChainReport{}, err
	}
	return ReviewChainReport{
		Chain:          chain,
		DefinitionHash: in.DefinitionHash,
		Items:          items,
		Status:         ReviewChainStatus(items),
		Caliber:        caliber,
	}, nil
}

// BuildInvestmentValidationReport 装配投资链报告（闭集 = investment 5 项）。
func BuildInvestmentValidationReport(in ReviewChainInput) (ReviewChainReport, error) {
	return buildReviewChainReport(ReviewChainInvestment, InvestmentValidationCaliber, in)
}

// BuildTechnicalValidationReport 装配技术链报告（闭集 = technical 5 项）。
func BuildTechnicalValidationReport(in ReviewChainInput) (ReviewChainReport, error) {
	return buildReviewChainReport(ReviewChainTechnical, TechnicalValidationCaliber, in)
}
