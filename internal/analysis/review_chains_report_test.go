package analysis

// V3.0 M2 T6b 的领域层用例：复核清单闭集覆盖（缺项不得省略）、三态声明与坐标
// 互斥（present 必带 ref/hash、absent/unavailable 必带 note）、报告状态**机械派生**
// （三态互斥、unavailable 优先）、报告身份（内容寻址）与幂等重放。
//
// wire 面（POST → GET 回读）见 internal/httpapi/review_chains_report_test.go。

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// reviewTestRef 是一个合法的 `scheme://` 证据坐标（形状即可，不解析指向）。
const reviewTestRef = "analysis://batch-event-diff-reports/0123456789abcdef"

// investmentItemsAllPresent：投资链 5 项全部 present，各带证据坐标。
func investmentItemsAllPresent() []ReviewChainItem {
	items := make([]ReviewChainItem, 0, 5)
	for _, name := range reviewChainItems[ReviewChainInvestment] {
		items = append(items, ReviewChainItem{
			Item: name, Status: ReviewItemPresent, Ref: reviewTestRef, Hash: diffTestHash,
		})
	}
	return items
}

// technicalItemsAllPresent：技术链 5 项全部 present（内容与投资链不同 ⇒ 不同报告）。
func technicalItemsAllPresent() []ReviewChainItem {
	items := make([]ReviewChainItem, 0, 5)
	for _, name := range reviewChainItems[ReviewChainTechnical] {
		items = append(items, ReviewChainItem{
			Item: name, Status: ReviewItemPresent, Ref: reviewTestRef, Hash: diffTestHash,
		})
	}
	return items
}

func investmentInput() ReviewChainInput {
	return ReviewChainInput{
		Chain:          ReviewChainInvestment,
		DefinitionHash: diffTestHash,
		Items:          investmentItemsAllPresent(),
	}
}

// TestReviewChainReportStatusDerivedFromItems：状态互斥且机械派生——
// 全 present ⇒ complete；任一 absent ⇒ incomplete；任一 unavailable ⇒ unavailable
// （unavailable 优先于 absent，与 T2 bundle 的 coverage 同判据）。
// 输入形状里没有 status 字段：调用方自报不进这条路径。
func TestReviewChainReportStatusDerivedFromItems(t *testing.T) {
	cases := []struct {
		name  string
		mutat func(items []ReviewChainItem) []ReviewChainItem
		want  string
	}{
		{
			name:  "all present → complete",
			mutat: func(items []ReviewChainItem) []ReviewChainItem { return items },
			want:  ReviewReportComplete,
		},
		{
			name: "one absent → incomplete",
			mutat: func(items []ReviewChainItem) []ReviewChainItem {
				items[0] = ReviewChainItem{Item: items[0].Item, Status: ReviewItemAbsent, Note: "not checked this round"}
				return items
			},
			want: ReviewReportIncomplete,
		},
		{
			name: "one unavailable → unavailable (highest priority)",
			mutat: func(items []ReviewChainItem) []ReviewChainItem {
				items[0] = ReviewChainItem{Item: items[0].Item, Status: ReviewItemUnavailable, Note: "evidence store unreachable"}
				return items
			},
			want: ReviewReportUnavailable,
		},
		{
			name: "unavailable wins over absent",
			mutat: func(items []ReviewChainItem) []ReviewChainItem {
				items[0] = ReviewChainItem{Item: items[0].Item, Status: ReviewItemAbsent, Note: "not checked"}
				items[1] = ReviewChainItem{Item: items[1].Item, Status: ReviewItemUnavailable, Note: "evidence store unreachable"}
				return items
			},
			want: ReviewReportUnavailable,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := investmentInput()
			in.Items = tc.mutat(investmentItemsAllPresent())
			report, err := BuildInvestmentValidationReport(in)
			if err != nil {
				t.Fatalf("BuildInvestmentValidationReport: %v", err)
			}
			if report.Status != tc.want {
				t.Fatalf("status = %q, want %q（三态互斥、unavailable 优先）", report.Status, tc.want)
			}
			if report.Status != ReviewChainStatus(report.Items) {
				t.Fatalf("status %q 不是 items 的派生值 %q", report.Status, ReviewChainStatus(report.Items))
			}
		})
	}

	// 同一判据在技术链上成立（两条链共用同一段派生，不是各自维护一份）。
	in := ReviewChainInput{
		Chain:          ReviewChainTechnical,
		DefinitionHash: diffTestHash,
		Items:          technicalItemsAllPresent(),
	}
	in.Items[2] = ReviewChainItem{Item: in.Items[2].Item, Status: ReviewItemAbsent, Note: "replay coverage deferred"}
	report, err := BuildTechnicalValidationReport(in)
	if err != nil {
		t.Fatalf("BuildTechnicalValidationReport: %v", err)
	}
	if report.Status != ReviewReportIncomplete {
		t.Fatalf("technical status = %q, want %q", report.Status, ReviewReportIncomplete)
	}
}

// TestReviewChainReportPersistsAndReplays：同输入两次调用走重放——同 report_id /
// 同 report_ref / 同 report_hash、不重复落行；报告体必须带着全部 5 项 items
// （持久化丢 items = 把证据链降级成一条断言）。
func TestReviewChainReportPersistsAndReplays(t *testing.T) {
	store := &countingStore{Memory: NewMemory()}
	svc := newTestService(t, Options{Store: store})

	first, err := svc.InvestmentValidationReport(context.Background(), investmentInput())
	if err != nil {
		t.Fatalf("first: %v", err)
	}
	if first.Report.AnalysisType != TypeInvestmentValidation || first.Report.Status != ReportCompleted {
		t.Fatalf("report = %+v", first.Report)
	}
	if first.Report.RunID != diffTestHash {
		t.Fatalf("run_id = %q, want definition_hash", first.Report.RunID)
	}
	if first.ReportRef != "analysis://investment-validation-reports/"+first.Report.ReportID {
		t.Fatalf("report_ref = %q", first.ReportRef)
	}
	if len(first.ReportHash) != 64 {
		t.Fatalf("report_hash = %q（want 64 位 hex）", first.ReportHash)
	}

	// 报告体：链 / 派生状态 / 5 项 items / 口径齐全。
	var payload ReviewChainReport
	if err := json.Unmarshal(first.Report.Body, &payload); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if payload.Chain != ReviewChainInvestment || payload.Caliber != InvestmentValidationCaliber {
		t.Fatalf("chain / caliber = %q / %q", payload.Chain, payload.Caliber)
	}
	if payload.Status != ReviewReportComplete {
		t.Fatalf("status = %q, want complete", payload.Status)
	}
	if len(payload.Items) != 5 {
		t.Fatalf("items = %d, want 5（持久化丢 items ⇒ 本用例红）", len(payload.Items))
	}

	// 同输入第二次：重放，坐标逐字节一致，不重复落行。
	second, err := svc.InvestmentValidationReport(context.Background(), investmentInput())
	if err != nil {
		t.Fatalf("second: %v", err)
	}
	if store.puts != 1 {
		t.Fatalf("PutReport 调了 %d 次, want 1（同键重放不再落行）", store.puts)
	}
	if first.Report.ReportID != second.Report.ReportID ||
		first.ReportRef != second.ReportRef || first.ReportHash != second.ReportHash {
		t.Fatalf("重放坐标漂移：%+v / %+v", first, second)
	}
	if string(first.Report.Body) != string(second.Report.Body) {
		t.Fatalf("重放报告体不一致")
	}

	// 技术链是另一条报告：不同 analysis_type / ref 族 / 内容 ⇒ 不同身份。
	techIn := ReviewChainInput{Chain: ReviewChainTechnical, DefinitionHash: diffTestHash, Items: technicalItemsAllPresent()}
	tech, err := svc.TechnicalValidationReport(context.Background(), techIn)
	if err != nil {
		t.Fatalf("technical: %v", err)
	}
	if tech.Report.ReportID == first.Report.ReportID || tech.ReportHash == first.ReportHash {
		t.Fatalf("两条链撞了同一个报告身份：%+v / %+v", first, tech)
	}
	if !strings.HasPrefix(tech.ReportRef, "analysis://technical-validation-reports/") {
		t.Fatalf("technical report_ref = %q", tech.ReportRef)
	}
}

// TestReviewChainReportRejectsMissingItem：4 项 ⇒ 400，错误点名缺哪一项——
// 没查必须显式 absent 条目，缺项省略不得静默升格成「查齐了」。
func TestReviewChainReportRejectsMissingItem(t *testing.T) {
	cases := []struct {
		chain   string
		items   []ReviewChainItem
		missing string
	}{
		{ReviewChainInvestment, investmentItemsAllPresent()[:4], "return_concentration"},
		{ReviewChainTechnical, technicalItemsAllPresent()[:4], "batch_event_diff_explained"},
	}
	for _, tc := range cases {
		t.Run(tc.chain, func(t *testing.T) {
			in := ReviewChainInput{Chain: tc.chain, DefinitionHash: diffTestHash, Items: tc.items}
			_, err := buildChainReport(tc.chain, in)
			if err == nil {
				t.Fatalf("缺项的输入被接受（缺 %q）", tc.missing)
			}
			if !strings.Contains(err.Error(), tc.missing) {
				t.Fatalf("错误没有点名缺项 %q：%v", tc.missing, err)
			}
		})
	}

	// 未知项也拒：闭集不得增删（白皮书 §6.1）。
	in := investmentInput()
	in.Items = append(in.Items, ReviewChainItem{
		Item: "extra_item", Status: ReviewItemPresent, Ref: reviewTestRef, Hash: diffTestHash,
	})
	if _, err := buildChainReport(ReviewChainInvestment, in); err == nil {
		t.Fatalf("闭集外的 item 被接受")
	}
}

// TestReviewChainReportRejectsPresentWithoutRef：present 无 ref / hash ⇒ 400——
// 没有坐标的「我查过了」只是断言。
func TestReviewChainReportRejectsPresentWithoutRef(t *testing.T) {
	cases := map[string]ReviewChainItem{
		"no ref":     {Item: "multiple_testing", Status: ReviewItemPresent, Hash: diffTestHash},
		"no hash":    {Item: "multiple_testing", Status: ReviewItemPresent, Ref: reviewTestRef},
		"bad hash":   {Item: "multiple_testing", Status: ReviewItemPresent, Ref: reviewTestRef, Hash: strings.Repeat("z", 64)},
		"short hash": {Item: "multiple_testing", Status: ReviewItemPresent, Ref: reviewTestRef, Hash: "abc123"},
	}
	for name, item := range cases {
		t.Run(name, func(t *testing.T) {
			in := investmentInput()
			replaced := false
			for i := range in.Items {
				if in.Items[i].Item == item.Item {
					in.Items[i] = item
					replaced = true
				}
			}
			if !replaced {
				t.Fatalf("fixture 里没有 %q", item.Item)
			}
			if _, err := buildChainReport(ReviewChainInvestment, in); err == nil {
				t.Fatalf("%s：present 缺坐标被接受", name)
			}
		})
	}

	// 反向：absent / unavailable 不得携带坐标，且必须带 note。
	for _, status := range []string{ReviewItemAbsent, ReviewItemUnavailable} {
		in := investmentInput()
		in.Items[0] = ReviewChainItem{Item: in.Items[0].Item, Status: status, Note: "why"}
		if _, err := buildChainReport(ReviewChainInvestment, in); err != nil {
			t.Fatalf("%s with note rejected: %v", status, err)
		}
		in.Items[0] = ReviewChainItem{Item: in.Items[0].Item, Status: status, Ref: reviewTestRef, Hash: diffTestHash, Note: "why"}
		if _, err := buildChainReport(ReviewChainInvestment, in); err == nil {
			t.Fatalf("%s with ref/hash accepted", status)
		}
	}
}

// TestReviewChainReportRejectsBadDefinitionHash：缺 / 非 64 hex 的 definition_hash ⇒ 400。
// 链与端点不匹配也 400（投资端点不收技术链输入，fail-closed）。
func TestReviewChainReportRejectsBadDefinitionHash(t *testing.T) {
	cases := map[string]string{
		"empty":    "",
		"too long": strings.Repeat("a", 65),
		"short":    diffTestHash[:63],
		"non hex":  strings.Repeat("z", 64),
		"upper":    strings.ToUpper(diffTestHash),
	}
	for name, hash := range cases {
		t.Run(name, func(t *testing.T) {
			in := investmentInput()
			in.DefinitionHash = hash
			if _, err := buildChainReport(ReviewChainInvestment, in); err == nil {
				t.Fatalf("definition_hash %q 被接受", hash)
			}
		})
	}

	mismatch := investmentInput()
	mismatch.Chain = ReviewChainTechnical
	if _, err := buildChainReport(ReviewChainInvestment, mismatch); err == nil {
		t.Fatalf("技术链输入被投资构造函数接受")
	}
}

// buildChainReport 按链名路由到对应构造函数（测试辅助，避免 switch 泄漏进用例）。
func buildChainReport(chain string, in ReviewChainInput) (ReviewChainReport, error) {
	switch chain {
	case ReviewChainInvestment:
		return BuildInvestmentValidationReport(in)
	case ReviewChainTechnical:
		return BuildTechnicalValidationReport(in)
	default:
		return ReviewChainReport{}, invalidf("unknown chain %q", chain)
	}
}
