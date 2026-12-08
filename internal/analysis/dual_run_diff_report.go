package analysis

// V3.0 M3a · T4：双跑差异的**内容寻址报告**（本仓台账 `ANA-V3-M3A-DIFF-REPORT`；
// 设计 `tellurion-docs:docs/design/v3-0-m3-implementation-design.md` §4.1 / §6 / §7 / §9.1 T4）。
//
// 边界（改这里之前先读）：
//   - **形状归 contracts**：`dualrun.DailyRecord` / `DiffConclusion` / `ExceedItem` /
//     `Attribution` / `ChainDay` 一律直接用契约类型，本文件不复制一份 parallel 形状；
//   - **判定归 core T3**：本文件不重算指标、不判容差、不做状态迁移；它只把上游已经
//     判好的逐日结论**汇总 + 统计四类归因覆盖 + 落成内容寻址报告**；
//   - **零 DDL / 零写回**：落既有 `analysis.reports`（与 M2 T6a 的 `report_ref +
//     report_hash` 同型），不建表、不碰上游任何 schema；
//   - **四类归因闭集**沿用 M1 词表（`dualrun.Attribution`：cost / timing / constraint /
//     approximation），不新增第五类，也不另造一套映射。
//
// 强制规则（fail-closed，全部在 Build 里机械执行）：
//  1. 存在超差但没有归因 ⇒ 该日只能落 `inconclusive`，**不得**标 `consistent`
//     （「未归因不得宣称一致」）；窗口级结论也不得因此变成 `consistent`；
//  2. 任一链 `status != ok` ⇒ 该日原样保留 `unavailable`（契约 `DailyRecord.Validate`
//     钉住「链状态 ↔ 结论」的耦合），不折算 0、不补上一日净值；
//  3. `consistent` 日不得带 `exceed_items`（契约已钉；报告面不再复制一份判定）。
//
// 报告坐标：
//
//	report_ref  = analysis://dual-run-diff-reports/<report_id>
//	report_hash = 报告体的 canonical sha256（`hashJSON`，与 M2 T6a / WFA 报告同口径）
//
// 为什么是「结构体再哈希」而不是「哈希落库字节」：`analysis.reports.body` 是 JSONB，
// 读写一轮会重排键序，直接哈希存储字节会让**同一份报告**在回读时算出另一个指纹。

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/ruoxizhnya/tellurion-contracts/dualrun"
)

const (
	// DualRunDiffCaliber 是报告体形状的口径版本（改报告体形状 ⇒ 升版本 + 改文档）。
	DualRunDiffCaliber = "dual_run_diff.v1"
	// dualRunDiffReportRefScheme 与 WFA / batch-event-diff 报告出口同一族：
	// `analysis://<类型>-reports/`，后面拼 report_id。
	dualRunDiffReportRefScheme = "analysis://dual-run-diff-reports/"

	// dualRunDiffDateLayout 是窗口日期与交易日形状（`YYYY-MM-DD`）。
	dualRunDiffDateLayout = "2006-01-02"
	// dualRunDiffGeneratedAtLayout 是生成时刻形状（UTC 秒、`Z` 结尾，设计 §5）。
	dualRunDiffGeneratedAtLayout = "2006-01-02T15:04:05Z"
)

// dualRunDiffAttributionOrder 是四类归因的冻结顺序（汇总覆盖情况按此遍历；
// 归因集合本身仍是契约闭集，不新增取值）。
var dualRunDiffAttributionOrder = []dualrun.Attribution{
	dualrun.AttributionCost,
	dualrun.AttributionTiming,
	dualrun.AttributionConstraint,
	dualrun.AttributionApproximation,
}

// DualRunDiffInput 是双跑差异报告的请求形状。
//
// 逐日记录直接用契约的 `dualrun.DailyRecord`（本仓不另写一份字段相同的镜像）；
// `generated_by` / `generated_at` 是报告生成元数据，属于输入（不同时刻的两份报告
// 是两份报告，不复用同一身份）。
type DualRunDiffInput struct {
	DualRunID               string                `json:"dual_run_id"`
	CandidateDefinitionHash string                `json:"candidate_definition_hash"`
	AuthorityDefinitionHash string                `json:"authority_definition_hash"`
	ToleranceRef            string                `json:"tolerance_ref"`
	WindowStart             string                `json:"window_start"`
	WindowEnd               string                `json:"window_end"`
	GeneratedBy             string                `json:"generated_by"`
	GeneratedAt             string                `json:"generated_at"`
	Days                    []dualrun.DailyRecord `json:"days"`
}

// DualRunDiffDay 是报告体里的一个交易日（输入原样 + 契约派生的行指纹）。
//
// `exceed_items` / `attributed_to` 恒非 nil（空时是 `[]` 而不是 `null`），且按固定
// 顺序输出：报告指纹不得依赖调用方的书写顺序。
type DualRunDiffDay struct {
	TradingDay   string                `json:"trading_day"`
	Candidate    dualrun.ChainDay      `json:"candidate"`
	Authority    dualrun.ChainDay      `json:"authority"`
	Conclusion   dualrun.Conclusion    `json:"conclusion"`
	ExceedItems  []dualrun.ExceedItem  `json:"exceed_items"`
	AttributedTo []dualrun.Attribution `json:"attributed_to"`
	Reason       string                `json:"reason"`
	// DayHash 是契约 `DailyRecord.ComputeHash()` 的行指纹：逐日记录可被单独复核，
	// 不必信任报告里的汇总。
	DayHash string `json:"day_hash"`
}

// DualRunDiffExceedItem 是汇总里的一条超差（带交易日，便于直接定位）。
type DualRunDiffExceedItem struct {
	TradingDay string            `json:"trading_day"`
	Dimension  dualrun.Dimension `json:"dimension"`
	Metric     string            `json:"metric"`
	Actual     float64           `json:"actual"`
	Expected   float64           `json:"expected"`
	Delta      float64           `json:"delta"`
}

// DualRunAttributionCoverage 是四类归因的覆盖情况：每类被多少个交易日引用，
// 以及**未被任何交易日使用**的类别（`unused`）。
//
// 四类字段固定（词表是契约闭集）；`unused` 让「这一轮根本没用到某类归因」是显式
// 事实，而不是要靠读者自己从零计数里推断。
type DualRunAttributionCoverage struct {
	Cost          int                   `json:"cost"`
	Timing        int                   `json:"timing"`
	Constraint    int                   `json:"constraint"`
	Approximation int                   `json:"approximation"`
	Unused        []dualrun.Attribution `json:"unused"`
}

// DualRunDiffSummary 是报告汇总：每日结论计数、逐条超差、四类归因覆盖、窗口结论。
type DualRunDiffSummary struct {
	Days                   int                        `json:"days"`
	Consistent             int                        `json:"consistent"`
	InconsistentAttributed int                        `json:"inconsistent_attributed"`
	Inconclusive           int                        `json:"inconclusive"`
	Unavailable            int                        `json:"unavailable"`
	ExceedCount            int                        `json:"exceed_count"`
	ExceedItems            []DualRunDiffExceedItem    `json:"exceed_items"`
	AttributionCoverage    DualRunAttributionCoverage `json:"attribution_coverage"`
	// Conclusion 是**窗口级**结论：unavailable > inconclusive > inconsistent_attributed >
	// consistent（fail-closed 优先级）——任一天不可用 / 未归因，窗口就不能宣称一致。
	Conclusion dualrun.Conclusion `json:"conclusion"`
}

// DualRunDiffPayload 是报告体：**输入 + 逐日记录 + 汇总**。
//
// 只存结论不存输入，回读时无法复算，等于把「结论」降级成断言。
type DualRunDiffPayload struct {
	DualRunID               string             `json:"dual_run_id"`
	CandidateDefinitionHash string             `json:"candidate_definition_hash"`
	AuthorityDefinitionHash string             `json:"authority_definition_hash"`
	ToleranceRef            string             `json:"tolerance_ref"`
	WindowStart             string             `json:"window_start"`
	WindowEnd               string             `json:"window_end"`
	GeneratedBy             string             `json:"generated_by"`
	GeneratedAt             string             `json:"generated_at"`
	Caliber                 string             `json:"caliber"`
	Days                    []DualRunDiffDay   `json:"days"`
	Summary                 DualRunDiffSummary `json:"summary"`
}

// DualRunDiffSubmission 是持久化回执：已存报告 + 内容坐标。
type DualRunDiffSubmission struct {
	Report     Report
	ReportRef  string
	ReportHash string
}

// DualRunDiffReportView 是按 `report_ref` 只读回读的结果。
type DualRunDiffReportView struct {
	Report     Report
	ReportRef  string
	ReportHash string
}

// DualRunDiffReportRef 由 report_id 派生报告指针。
func DualRunDiffReportRef(reportID string) string {
	return dualRunDiffReportRefScheme + reportID
}

// DualRunDiffReportIDFromRef 校验并解出 `report_ref` 里的 report_id。
//
// 只认本报告的 scheme：别的报告族的 ref 一律拒——把 `analysis://walkforward-reports/x`
// 当成本报告回读，会让调用方以为拿到了双跑差异。
func DualRunDiffReportIDFromRef(reportRef string) (string, error) {
	ref := strings.TrimSpace(reportRef)
	if !strings.HasPrefix(ref, dualRunDiffReportRefScheme) {
		return "", invalidf("report_ref %q does not start with %q", reportRef, dualRunDiffReportRefScheme)
	}
	id := strings.TrimPrefix(ref, dualRunDiffReportRefScheme)
	if id == "" || strings.Contains(id, "/") {
		return "", invalidf("report_ref %q has no single report_id tail", reportRef)
	}
	return id, nil
}

// BuildDualRunDiffReport 校验输入、规范化顺序并组装报告体（纯函数，确定性）。
//
// 不重判容差（判定归 core T3）：本函数只核对「上游给的逐日结论是否自相矛盾」，
// 以及「链状态 ↔ 结论」的耦合（契约 `DailyRecord.Validate` 已钉）。
func BuildDualRunDiffReport(in DualRunDiffInput) (DualRunDiffPayload, error) {
	if err := validateDualRunDiffInput(in); err != nil {
		return DualRunDiffPayload{}, err
	}

	records := append([]dualrun.DailyRecord(nil), in.Days...)
	sort.Slice(records, func(i, j int) bool { return records[i].TradingDay < records[j].TradingDay })

	days := make([]DualRunDiffDay, 0, len(records))
	summary := DualRunDiffSummary{ExceedItems: []DualRunDiffExceedItem{}}
	coverage := make(map[dualrun.Attribution]int, len(dualRunDiffAttributionOrder))

	for _, rec := range records {
		dayHash, err := rec.ComputeHash()
		if err != nil {
			return DualRunDiffPayload{}, invalidf("days[%s]: day hash: %v", rec.TradingDay, err)
		}
		exceed := append([]dualrun.ExceedItem{}, rec.Diff.ExceedItems...)
		sort.Slice(exceed, func(i, j int) bool {
			if exceed[i].Dimension != exceed[j].Dimension {
				return exceed[i].Dimension < exceed[j].Dimension
			}
			return exceed[i].Metric < exceed[j].Metric
		})
		attributed := append([]dualrun.Attribution{}, rec.Diff.AttributedTo...)
		sort.Slice(attributed, func(i, j int) bool { return attributed[i] < attributed[j] })

		days = append(days, DualRunDiffDay{
			TradingDay:   rec.TradingDay,
			Candidate:    normalizeChainDay(rec.Candidate),
			Authority:    normalizeChainDay(rec.Authority),
			Conclusion:   rec.Diff.Conclusion,
			ExceedItems:  exceed,
			AttributedTo: attributed,
			Reason:       rec.Diff.Reason,
			DayHash:      dayHash,
		})

		summary.Days++
		switch rec.Diff.Conclusion {
		case dualrun.ConclusionConsistent:
			summary.Consistent++
		case dualrun.ConclusionInconsistentAttributed:
			summary.InconsistentAttributed++
		case dualrun.ConclusionInconclusive:
			summary.Inconclusive++
		case dualrun.ConclusionUnavailable:
			summary.Unavailable++
		}
		for _, class := range rec.Diff.AttributedTo {
			coverage[class]++
		}
		for _, item := range exceed {
			summary.ExceedItems = append(summary.ExceedItems, DualRunDiffExceedItem{
				TradingDay: rec.TradingDay,
				Dimension:  item.Dimension,
				Metric:     item.Metric,
				Actual:     item.Actual,
				Expected:   item.Expected,
				Delta:      item.Delta,
			})
		}
	}

	summary.ExceedCount = len(summary.ExceedItems)
	summary.AttributionCoverage = DualRunAttributionCoverage{
		Cost:          coverage[dualrun.AttributionCost],
		Timing:        coverage[dualrun.AttributionTiming],
		Constraint:    coverage[dualrun.AttributionConstraint],
		Approximation: coverage[dualrun.AttributionApproximation],
		Unused:        unusedAttributionClasses(coverage),
	}
	summary.Conclusion = dualRunWindowConclusion(summary)

	return DualRunDiffPayload{
		DualRunID:               in.DualRunID,
		CandidateDefinitionHash: in.CandidateDefinitionHash,
		AuthorityDefinitionHash: in.AuthorityDefinitionHash,
		ToleranceRef:            in.ToleranceRef,
		WindowStart:             in.WindowStart,
		WindowEnd:               in.WindowEnd,
		GeneratedBy:             in.GeneratedBy,
		GeneratedAt:             in.GeneratedAt,
		Caliber:                 DualRunDiffCaliber,
		Days:                    days,
		Summary:                 summary,
	}, nil
}

// normalizeChainDay 复制一条链的当日事实并把决策号排成集合序（契约把它当集合：
// 书写顺序不改变指纹，报告体也不该让它改变报告指纹）。
func normalizeChainDay(day dualrun.ChainDay) dualrun.ChainDay {
	out := day
	if day.Equity != nil {
		equity := *day.Equity
		out.Equity = &equity
	}
	out.DecisionIDs = append([]string{}, day.DecisionIDs...)
	sort.Strings(out.DecisionIDs)
	return out
}

// unusedAttributionClasses 返回四类闭集里没有任何交易日引用的类别（按冻结顺序）。
func unusedAttributionClasses(coverage map[dualrun.Attribution]int) []dualrun.Attribution {
	unused := []dualrun.Attribution{}
	for _, class := range dualRunDiffAttributionOrder {
		if coverage[class] == 0 {
			unused = append(unused, class)
		}
	}
	return unused
}

// dualRunWindowConclusion 派生窗口级结论（fail-closed 优先级）。
//
//   - 任一天 `unavailable`（任一链不可用）⇒ 窗口 `unavailable`：不能把「读不到」
//     平均进「一致」；
//   - 任一天 `inconclusive`（超差但未归因）⇒ 窗口 `inconclusive`：未归因不得宣称一致；
//   - 有已归因超差 ⇒ `inconsistent_attributed`；
//   - 全部一致才 `consistent`。
func dualRunWindowConclusion(summary DualRunDiffSummary) dualrun.Conclusion {
	switch {
	case summary.Unavailable > 0:
		return dualrun.ConclusionUnavailable
	case summary.Inconclusive > 0:
		return dualrun.ConclusionInconclusive
	case summary.InconsistentAttributed > 0:
		return dualrun.ConclusionInconsistentAttributed
	default:
		return dualrun.ConclusionConsistent
	}
}

// validateDualRunDiffInput 是 fail-closed 的输入校验（身份 → 窗口 → 元数据 → 逐日记录）。
func validateDualRunDiffInput(in DualRunDiffInput) error {
	if err := requireLowerHex("dual_run_id", in.DualRunID, 32); err != nil {
		return err
	}
	if err := requireLowerHex("candidate_definition_hash", in.CandidateDefinitionHash, 64); err != nil {
		return err
	}
	if err := requireLowerHex("authority_definition_hash", in.AuthorityDefinitionHash, 64); err != nil {
		return err
	}
	if strings.TrimSpace(in.ToleranceRef) == "" {
		return invalidf("tolerance_ref is required（差异必须引用声明过的容差表）")
	}

	start, err := time.Parse(dualRunDiffDateLayout, in.WindowStart)
	if err != nil {
		return invalidf("window_start %q is not YYYY-MM-DD", in.WindowStart)
	}
	end, err := time.Parse(dualRunDiffDateLayout, in.WindowEnd)
	if err != nil {
		return invalidf("window_end %q is not YYYY-MM-DD", in.WindowEnd)
	}
	if end.Before(start) {
		return invalidf("window_start %s is after window_end %s", in.WindowStart, in.WindowEnd)
	}

	if strings.TrimSpace(in.GeneratedBy) == "" {
		return invalidf("generated_by is required（报告必须点名生成人 / agent 身份）")
	}
	// `time.Parse` 对「秒后带小数」是宽容的（布局没写小数位也接受）；设计 §5 要求
	// UTC 秒、不带到毫秒，因此再核一次「按同一布局规范化后与原串相等」。
	generatedAt, err := time.Parse(dualRunDiffGeneratedAtLayout, in.GeneratedAt)
	if err != nil || in.GeneratedAt != generatedAt.Format(dualRunDiffGeneratedAtLayout) {
		return invalidf("generated_at %q must be UTC seconds ending in Z (2006-01-02T15:04:05Z, no sub-second digits)", in.GeneratedAt)
	}

	if len(in.Days) == 0 {
		return invalidf("days is empty（双跑报告至少要有一条日账记录）")
	}
	seen := make(map[string]bool, len(in.Days))
	for i, rec := range in.Days {
		// 契约校验：形状 + 四值结论 + 「任一链非 ok ⇒ 结论 unavailable」+ 「consistent
		// 不得带 exceed_items」+「inconsistent_attributed 必须带 attributed_to」。
		if err := rec.Validate(); err != nil {
			return invalidf("days[%d]: %v", i, err)
		}
		if rec.DualRunID != in.DualRunID {
			return invalidf("days[%d].dual_run_id %q does not match report dual_run_id %q",
				i, rec.DualRunID, in.DualRunID)
		}
		day, _ := time.Parse(dualRunDiffDateLayout, rec.TradingDay)
		if day.Before(start) || day.After(end) {
			return invalidf("days[%d].trading_day %s is outside window %s..%s",
				i, rec.TradingDay, in.WindowStart, in.WindowEnd)
		}
		if seen[rec.TradingDay] {
			return invalidf("days[%d].trading_day %s appears twice（(dual_run_id, trading_day) 唯一）",
				i, rec.TradingDay)
		}
		seen[rec.TradingDay] = true
		// 报告面的强制规则：有超差却没有归因 ⇒ 只能是 inconclusive。
		// 契约允许 `unavailable` 带超差条目（「读不到」是非比较态），这里原样保留。
		if len(rec.Diff.ExceedItems) > 0 && len(rec.Diff.AttributedTo) == 0 &&
			rec.Diff.Conclusion != dualrun.ConclusionInconclusive &&
			rec.Diff.Conclusion != dualrun.ConclusionUnavailable {
			return invalidf("days[%d] (%s): %d exceed item(s) but no attribution ⇒ conclusion must be %q, got %q",
				i, rec.TradingDay, len(rec.Diff.ExceedItems),
				dualrun.ConclusionInconclusive, rec.Diff.Conclusion)
		}
	}
	return nil
}

// requireLowerHex 要求字段是固定长度的小写 hex（`isHex` 只收 0-9 / a-f）。
func requireLowerHex(name, value string, size int) error {
	if len(value) != size || !isHex(value) {
		return invalidf("%s %q is not %d lowercase hex", name, value, size)
	}
	return nil
}

// DualRunDiffReportHash 计算报告体的规范化指纹（结构体 canonical 再哈希）。
func DualRunDiffReportHash(payload DualRunDiffPayload) (string, error) {
	return hashJSON(payload)
}

// DualRunDiffReportHashFromBody 对**已存报告体**做同一口径的指纹。
//
// 反解回 `DualRunDiffPayload` 再哈希：JSONB 的键序 / 空白差异被结构体重新规范化
// 掉，重放与首次写入必然同值。
func DualRunDiffReportHashFromBody(body json.RawMessage) (string, error) {
	var payload DualRunDiffPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		return "", fmt.Errorf("dual_run_diff report body is not decodable: %w", err)
	}
	return DualRunDiffReportHash(payload)
}

// dualRunDiffParamsHash 派生请求侧幂等键成分：身份 + 窗口 + 容差引用 + 生成元数据 + 口径。
func dualRunDiffParamsHash(payload DualRunDiffPayload) (string, error) {
	return hashJSON(struct {
		DualRunID               string `json:"dual_run_id"`
		CandidateDefinitionHash string `json:"candidate_definition_hash"`
		AuthorityDefinitionHash string `json:"authority_definition_hash"`
		ToleranceRef            string `json:"tolerance_ref"`
		WindowStart             string `json:"window_start"`
		WindowEnd               string `json:"window_end"`
		GeneratedBy             string `json:"generated_by"`
		GeneratedAt             string `json:"generated_at"`
		Caliber                 string `json:"caliber"`
	}{
		DualRunID:               payload.DualRunID,
		CandidateDefinitionHash: payload.CandidateDefinitionHash,
		AuthorityDefinitionHash: payload.AuthorityDefinitionHash,
		ToleranceRef:            payload.ToleranceRef,
		WindowStart:             payload.WindowStart,
		WindowEnd:               payload.WindowEnd,
		GeneratedBy:             payload.GeneratedBy,
		GeneratedAt:             payload.GeneratedAt,
		Caliber:                 payload.Caliber,
	})
}

// dualRunDiffInputHash 派生「被比较的事实」的指纹：规范化后的逐日记录。
func dualRunDiffInputHash(payload DualRunDiffPayload) (string, error) {
	return hashJSON(struct {
		Days []DualRunDiffDay `json:"days"`
	}{Days: payload.Days})
}

// DualRunDiff 把双跑差异持久化成内容寻址报告（V3.0 M3a T4）。
//
// 同步、确定性、幂等：同输入第二次调用返回**已存的**同一份报告（同 report_id、
// 同 report_ref、同 report_hash），不重算、不再落行。
func (s *Service) DualRunDiff(ctx context.Context, in DualRunDiffInput) (DualRunDiffSubmission, error) {
	payload, err := BuildDualRunDiffReport(in)
	if err != nil {
		return DualRunDiffSubmission{}, err
	}
	paramsHash, err := dualRunDiffParamsHash(payload)
	if err != nil {
		return DualRunDiffSubmission{}, err
	}
	inputHash, err := dualRunDiffInputHash(payload)
	if err != nil {
		return DualRunDiffSubmission{}, err
	}
	if rep, ok, err := s.replay(ctx, payload.DualRunID, TypeDualRunDiff, paramsHash, inputHash, nil); err != nil {
		return DualRunDiffSubmission{}, err
	} else if ok {
		return dualRunDiffSubmission(rep)
	}
	rep, err := s.finishSync(ctx, payload.DualRunID, TypeDualRunDiff, paramsHash, inputHash, nil, payload)
	if err != nil {
		return DualRunDiffSubmission{}, err
	}
	return dualRunDiffSubmission(rep)
}

// dualRunDiffSubmission 从已存报告派生回执坐标（重放与首次共用同一段代码）。
func dualRunDiffSubmission(rep Report) (DualRunDiffSubmission, error) {
	hash, err := DualRunDiffReportHashFromBody(rep.Body)
	if err != nil {
		return DualRunDiffSubmission{}, err
	}
	return DualRunDiffSubmission{
		Report:     rep,
		ReportRef:  DualRunDiffReportRef(rep.ReportID),
		ReportHash: hash,
	}, nil
}

// GetDualRunDiffReport 是只读回读：按 `report_ref` 取回报告，并复算 `report_hash`。
//
// `report_hash` 从**已存报告体**派生（不是另存的一份），所以回读路径与写入路径
// 不可能给出两种指纹。ref 指向别的报告族 / 别的报告类型 ⇒ 视作不存在。
func (s *Service) GetDualRunDiffReport(ctx context.Context, reportRef string) (DualRunDiffReportView, error) {
	id, err := DualRunDiffReportIDFromRef(reportRef)
	if err != nil {
		return DualRunDiffReportView{}, err
	}
	rep, err := s.store.GetReport(ctx, id)
	if err != nil {
		if errors.Is(err, ErrReportNotFound) {
			return DualRunDiffReportView{}, fmt.Errorf("%w: %s", ErrReportNotFound, reportRef)
		}
		return DualRunDiffReportView{}, err
	}
	if rep.AnalysisType != TypeDualRunDiff {
		return DualRunDiffReportView{}, fmt.Errorf("%w: %s is a %s report, not %s",
			ErrReportNotFound, id, rep.AnalysisType, TypeDualRunDiff)
	}
	if rep.Status != ReportCompleted || len(rep.Body) == 0 {
		return DualRunDiffReportView{}, fmt.Errorf("%w: %s is %s", ErrReportNotReady, id, rep.Status)
	}
	hash, err := DualRunDiffReportHashFromBody(rep.Body)
	if err != nil {
		return DualRunDiffReportView{}, err
	}
	return DualRunDiffReportView{
		Report:     rep,
		ReportRef:  DualRunDiffReportRef(id),
		ReportHash: hash,
	}, nil
}
