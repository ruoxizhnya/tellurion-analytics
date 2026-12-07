package analysis

// V3.0 M2 · T6b：双重复核证据链报告的**持久化外壳**（照 T6a 的 C-6 模式：
// 内容寻址报告 + 只读回读，bundle 只引用 `report_ref` / `report_hash`）。
//
// 边界（改这里之前先读）：
//   - **不建第二本账、零 DDL**：落**既有** `analysis.reports`；`report_id` 走既有
//     `ReportID` 派生。`run_id` 列放 **definition_hash**（报告归属的策略坐标；
//     本报告没有 run 概念，不造 run id）；`params_hash` = chain + caliber，
//     `input_hash` = items（按项名升序的内容）——幂等键 = chain + definition_hash +
//     items（内容），与 T6a 的 params/input 分工同风格。
//   - **不重算、不读上游**：本文件不改 `review_chains.go` 的任何判据，只把装配好的
//     `ReviewChainReport` 落库并派生回执坐标。
//
// 报告坐标：
//
//	report_ref  = analysis://investment-validation-reports/<report_id>
//	            | analysis://technical-validation-reports/<report_id>
//	report_hash = 报告体的 canonical sha256（`hashJSON`，键序不敏感）
//
// 为什么是「结构体再哈希」而不是「哈希落库字节」：`analysis.reports.body` 是 JSONB，
// 读写一轮会重排键序，直接哈希存储字节会让同一份报告在回读时算出另一个指纹
// （T6a 已论证，同因同解）。

import (
	"context"
	"encoding/json"
	"fmt"
)

const (
	// 两条链的报告指针族与 WFA / T6a 同型：`analysis://<类型>-reports/`，
	// 后面直接拼 report_id（取内容用 GET /api/analysis/reports/{id}）。
	investmentValidationReportRefScheme = "analysis://investment-validation-reports/"
	technicalValidationReportRefScheme  = "analysis://technical-validation-reports/"
)

// ReviewChainSubmission 是持久化回执：已存报告 + 内容坐标。
//
// 坐标从**已存报告**派生：重放路径与首次路径共用同一段代码，不可能拼出两种 ref / hash。
type ReviewChainSubmission struct {
	Report     Report
	ReportRef  string
	ReportHash string
}

// InvestmentValidationReportRef 由 report_id 派生投资链报告指针。
func InvestmentValidationReportRef(reportID string) string {
	return investmentValidationReportRefScheme + reportID
}

// TechnicalValidationReportRef 由 report_id 派生技术链报告指针。
func TechnicalValidationReportRef(reportID string) string {
	return technicalValidationReportRefScheme + reportID
}

// reviewChainParamsHash 派生请求侧的幂等键成分：链 + 口径。
// `definition_hash` 不重复进 params（它已经是 reports.run_id 列，重复进哈希只会让
// 同一次输入产生两条身份路径）。
func reviewChainParamsHash(report ReviewChainReport) (string, error) {
	return hashJSON(struct {
		Chain   string `json:"chain"`
		Caliber string `json:"caliber"`
	}{Chain: report.Chain, Caliber: report.Caliber})
}

// reviewChainInputHash 派生「被复核的内容」的指纹：逐项声明（含证据坐标）。
// 同一个 definition_hash 但复核清单内容变了 ⇒ 新报告，而不是复用旧结论。
func reviewChainInputHash(report ReviewChainReport) (string, error) {
	return hashJSON(struct {
		Items []ReviewChainItem `json:"items"`
	}{Items: report.Items})
}

// ReviewChainReportHash 计算报告体的规范化指纹（结构体 canonical 再哈希）。
func ReviewChainReportHash(report ReviewChainReport) (string, error) {
	return hashJSON(report)
}

// ReviewChainReportHashFromBody 对**已存报告体**做同一口径的指纹。
//
// 反解回 `ReviewChainReport` 再哈希：JSONB 的键序 / 空白差异被结构体重新规范化掉，
// 重放与首次写入必然同值。
func ReviewChainReportHashFromBody(body json.RawMessage) (string, error) {
	var report ReviewChainReport
	if err := json.Unmarshal(body, &report); err != nil {
		return "", fmt.Errorf("review chain report body is not decodable: %w", err)
	}
	return ReviewChainReportHash(report)
}

// InvestmentValidationReport 把投资复核证据链持久化成内容寻址报告（V3.0 M2 T6b）。
//
// 同步、确定性、幂等：同输入第二次调用返回**已存的**同一份报告（同 report_id、
// 同 report_ref、同 report_hash），不再落行。
func (s *Service) InvestmentValidationReport(ctx context.Context, in ReviewChainInput) (ReviewChainSubmission, error) {
	return s.reviewChainReport(ctx, TypeInvestmentValidation, in)
}

// TechnicalValidationReport 把技术复核证据链持久化成内容寻址报告（V3.0 M2 T6b）。
func (s *Service) TechnicalValidationReport(ctx context.Context, in ReviewChainInput) (ReviewChainSubmission, error) {
	return s.reviewChainReport(ctx, TypeTechnicalValidation, in)
}

// reviewChainReport 是两条链共用的持久化路径：装配 → 幂等键 → 重放 / 落库 → 回执。
func (s *Service) reviewChainReport(ctx context.Context, typ AnalysisType, in ReviewChainInput) (ReviewChainSubmission, error) {
	var report ReviewChainReport
	var err error
	switch typ {
	case TypeInvestmentValidation:
		report, err = BuildInvestmentValidationReport(in)
	case TypeTechnicalValidation:
		report, err = BuildTechnicalValidationReport(in)
	default:
		err = fmt.Errorf("review chain report: unknown analysis type %q", typ)
	}
	if err != nil {
		return ReviewChainSubmission{}, err
	}
	paramsHash, err := reviewChainParamsHash(report)
	if err != nil {
		return ReviewChainSubmission{}, err
	}
	inputHash, err := reviewChainInputHash(report)
	if err != nil {
		return ReviewChainSubmission{}, err
	}
	// run_id 列 = definition_hash：报告归属的策略坐标（没有 run 概念，不造 run id）。
	if rep, ok, err := s.replay(ctx, report.DefinitionHash, typ, paramsHash, inputHash, nil); err != nil {
		return ReviewChainSubmission{}, err
	} else if ok {
		return reviewChainSubmission(rep, typ)
	}
	rep, err := s.finishSync(ctx, report.DefinitionHash, typ, paramsHash, inputHash, nil, report)
	if err != nil {
		return ReviewChainSubmission{}, err
	}
	return reviewChainSubmission(rep, typ)
}

// reviewChainSubmission 从已存报告派生回执坐标。
func reviewChainSubmission(rep Report, typ AnalysisType) (ReviewChainSubmission, error) {
	hash, err := ReviewChainReportHashFromBody(rep.Body)
	if err != nil {
		return ReviewChainSubmission{}, err
	}
	var ref string
	switch typ {
	case TypeInvestmentValidation:
		ref = InvestmentValidationReportRef(rep.ReportID)
	case TypeTechnicalValidation:
		ref = TechnicalValidationReportRef(rep.ReportID)
	default:
		return ReviewChainSubmission{}, fmt.Errorf("review chain report: unknown analysis type %q", typ)
	}
	return ReviewChainSubmission{Report: rep, ReportRef: ref, ReportHash: hash}, nil
}
