package analysis

// V3.0 M3c T14 的领域层用例：再验证触发报告的内容寻址身份、指纹稳定性、八类三态汇总、
// 「`unavailable` 原样保留（不折算 not_fired）」、伪造 / 重复触发被拒。
//
// wire 面（POST → GET 按 report_ref 回读）见 internal/httpapi/revalidation_report_test.go。

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/ruoxizhnya/tellurion-contracts/lifecycle"
)

const (
	// rvDefinitionHash 是报告主体的策略定义坐标（64 位小写 hex）。
	rvDefinitionHash = "aaaa1111aaaa1111aaaa1111aaaa1111aaaa1111aaaa1111aaaa1111aaaa1111"
	// rvOtherDefinitionHash 是另一条定义（用于「触发定义与报告不一致」的负例）。
	rvOtherDefinitionHash = "bbbb2222bbbb2222bbbb2222bbbb2222bbbb2222bbbb2222bbbb2222bbbb2222"
	// rvFillerHash 是一枚格式合法但内容不对的指纹（伪造 `trigger_hash` 用）。
	rvFillerHash = "cccc3333cccc3333cccc3333cccc3333cccc3333cccc3333cccc3333cccc3333"
)

// rvTrigger 构造一条契约触发并填好 `trigger_hash`（指纹由契约方法复算）。
func rvTrigger(t *testing.T, triggerID string, kind lifecycle.TriggerKind, state lifecycle.TriggerStatus, sourceRef, observedAt, reason string) lifecycle.Trigger {
	t.Helper()
	return rvTriggerFor(t, rvDefinitionHash, triggerID, kind, state, sourceRef, observedAt, reason)
}

// rvTriggerFor 同上，但可指定定义坐标（负例用）。
func rvTriggerFor(t *testing.T, definitionHash, triggerID string, kind lifecycle.TriggerKind, state lifecycle.TriggerStatus, sourceRef, observedAt, reason string) lifecycle.Trigger {
	t.Helper()
	trigger := lifecycle.Trigger{
		TriggerID:      triggerID,
		DefinitionHash: definitionHash,
		Kind:           kind,
		State:          state,
		SourceRef:      sourceRef,
		ObservedAt:     observedAt,
		Reason:         reason,
	}
	hash, err := trigger.ComputeHash()
	if err != nil {
		t.Fatalf("ComputeHash: %v", err)
	}
	trigger.TriggerHash = hash
	return trigger
}

// rvTestInput 是「四类触发混合三态」的基输入（书写顺序故意不按规范化顺序）。
func rvTestInput(t *testing.T) RevalidationReportInput {
	t.Helper()
	return RevalidationReportInput{
		DefinitionHash: rvDefinitionHash,
		GeneratedBy:    "agent:analytics-test",
		GeneratedAt:    "2026-12-08T00:00:00Z",
		Triggers: []lifecycle.Trigger{
			rvTrigger(t, "11111111111111111111111111111111", lifecycle.TriggerDriftDetected,
				lifecycle.TriggerFired, "report://analytics/drift/2026w49", "2026-12-07T01:00:00Z", ""),
			rvTrigger(t, "22222222222222222222222222222222", lifecycle.TriggerSnapshotChanged,
				lifecycle.TriggerFired, "dataset://market/ohlcv/2026w49", "2026-12-06T00:00:00Z", ""),
			rvTrigger(t, "33333333333333333333333333333333", lifecycle.TriggerLabelChanged,
				lifecycle.TriggerNotFired, "report://analytics/label/v3", "2026-12-06T09:00:00Z", ""),
			rvTrigger(t, "44444444444444444444444444444444", lifecycle.TriggerCostCapacityInvalid,
				lifecycle.TriggerUnavailable, "report://analytics/capacity/2026w49", "2026-12-07T02:00:00Z",
				"容量读数上游 503，判据跑不了"),
		},
	}
}

// rvDecode 把已存报告体反解成报告载荷。
func rvDecode(t *testing.T, body []byte) RevalidationPayload {
	t.Helper()
	var payload RevalidationPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	return payload
}

// TestRevalidationReportCarriesTriggersAndSummary：报告体必须带**触发原文**（可逐条复算）、
// 八类三态计数（冻结顺序）与命中类别；`run_id` 用 `definition_hash`，坐标不进报告体。
func TestRevalidationReportCarriesTriggersAndSummary(t *testing.T) {
	svc := newTestService(t, Options{})
	sub, err := svc.RevalidationReport(context.Background(), rvTestInput(t))
	if err != nil {
		t.Fatalf("RevalidationReport: %v", err)
	}
	if sub.Report.AnalysisType != TypeRevalidationTrigger || sub.Report.Status != ReportCompleted {
		t.Fatalf("report = %+v", sub.Report)
	}
	// 主体是策略定义，不是某条 run（与 orchestration `subject_kind='definition'` 同主体）。
	if sub.Report.RunID != rvDefinitionHash {
		t.Fatalf("run_id = %q, want definition_hash", sub.Report.RunID)
	}
	if sub.ReportRef != "analysis://revalidation-reports/"+sub.Report.ReportID {
		t.Fatalf("report_ref = %q", sub.ReportRef)
	}
	if len(sub.ReportHash) != 64 || !isHex(sub.ReportHash) {
		t.Fatalf("report_hash = %q（want 64 位小写 hex）", sub.ReportHash)
	}

	payload := rvDecode(t, sub.Report.Body)
	if payload.Caliber != RevalidationReportCaliber {
		t.Fatalf("caliber = %q", payload.Caliber)
	}
	if payload.DefinitionHash != rvDefinitionHash || payload.GeneratedBy != "agent:analytics-test" ||
		payload.GeneratedAt != "2026-12-08T00:00:00Z" {
		t.Fatalf("报告体坐标 = %+v", payload)
	}

	// 触发原文进报告体 ⇒ 回读方可逐条复核（契约派生指纹与内容一致）。
	if len(payload.Triggers) != 4 {
		t.Fatalf("triggers = %+v", payload.Triggers)
	}
	for _, trigger := range payload.Triggers {
		if err := trigger.Validate(); err != nil {
			t.Fatalf("报告体里的触发过不了契约校验：%v", err)
		}
	}
	// 规范化顺序：observed_at 升序（同一时刻再按八类冻结顺序、trigger_id 升序）。
	wantOrder := []string{
		"22222222222222222222222222222222", // 2026-12-06T00:00:00Z snapshot_changed
		"33333333333333333333333333333333", // 2026-12-06T09:00:00Z label_changed
		"11111111111111111111111111111111", // 2026-12-07T01:00:00Z drift_detected
		"44444444444444444444444444444444", // 2026-12-07T02:00:00Z cost_capacity_invalid
	}
	for i, want := range wantOrder {
		if payload.Triggers[i].TriggerID != want {
			t.Fatalf("triggers[%d] = %s, want %s（必须按 observed_at 升序规范化）",
				i, payload.Triggers[i].TriggerID, want)
		}
	}

	summary := payload.Summary
	if summary.TriggerCount != 4 || summary.Fired != 2 || summary.NotFired != 1 || summary.Unavailable != 1 {
		t.Fatalf("汇总 = %+v", summary)
	}
	if len(summary.Kinds) != len(revalidationKindOrder) {
		t.Fatalf("kinds 必须恒为八类：%+v", summary.Kinds)
	}
	for i, kind := range revalidationKindOrder {
		if summary.Kinds[i].Kind != kind {
			t.Fatalf("kinds[%d] = %s, want %s（按设计 §4.3 的冻结顺序）", i, summary.Kinds[i].Kind, kind)
		}
	}
	byKind := make(map[lifecycle.TriggerKind]RevalidationKindCount, len(summary.Kinds))
	for _, counter := range summary.Kinds {
		byKind[counter.Kind] = counter
	}
	if got := byKind[lifecycle.TriggerSnapshotChanged]; got.Fired != 1 || got.NotFired != 0 || got.Unavailable != 0 {
		t.Fatalf("snapshot_changed 计数 = %+v", got)
	}
	if got := byKind[lifecycle.TriggerDriftDetected]; got.Fired != 1 {
		t.Fatalf("drift_detected 计数 = %+v", got)
	}
	if got := byKind[lifecycle.TriggerCostCapacityInvalid]; got.Unavailable != 1 || got.Fired != 0 || got.NotFired != 0 {
		t.Fatalf("cost_capacity_invalid 计数 = %+v（unavailable 不得折进 not_fired）", got)
	}
	if got := byKind[lifecycle.TriggerLabelChanged]; got.NotFired != 1 || got.Fired != 0 {
		t.Fatalf("label_changed 计数 = %+v", got)
	}
	if len(summary.FiredKinds) != 2 || summary.FiredKinds[0] != lifecycle.TriggerSnapshotChanged ||
		summary.FiredKinds[1] != lifecycle.TriggerDriftDetected {
		t.Fatalf("fired_kinds = %v（want 按八类冻结顺序 snapshot_changed / drift_detected）", summary.FiredKinds)
	}

	// 报告指纹必须等于「报告体 canonical 再哈希」（与 M3a / M3b 同一口径），回读可复算。
	want, err := hashJSON(payload)
	if err != nil {
		t.Fatalf("hashJSON: %v", err)
	}
	if sub.ReportHash != want {
		t.Fatalf("report_hash = %q，报告体复算 = %q（指纹必须是报告体的 sha256）", sub.ReportHash, want)
	}

	stored, err := svc.GetReport(context.Background(), sub.Report.ReportID)
	if err != nil {
		t.Fatalf("GetReport: %v", err)
	}
	if string(stored.Body) != string(sub.Report.Body) {
		t.Fatalf("回读报告体与回执不一致")
	}
}

// TestRevalidationUnavailableIsPreservedVerbatim：`state=unavailable` 的触发在报告里必须
// **逐字段原样**保留（state / reason / source_ref / observed_at / trigger_hash 都不被改写），
// 且汇总里仍计为 `unavailable`（不折算成 `not_fired`）。
//
// 这是破坏验证 M1 的靶子：把 unavailable 折成 not_fired（或裁剪 reason）⇒ 本用例必须红。
func TestRevalidationUnavailableIsPreservedVerbatim(t *testing.T) {
	in := rvTestInput(t)
	original := in.Triggers[3]
	if original.State != lifecycle.TriggerUnavailable {
		t.Fatalf("夹具前提不成立：%s", original.State)
	}

	payload, err := BuildRevalidationReport(in)
	if err != nil {
		t.Fatalf("BuildRevalidationReport: %v", err)
	}

	var found *lifecycle.Trigger
	for i := range payload.Triggers {
		if payload.Triggers[i].TriggerID == original.TriggerID {
			found = &payload.Triggers[i]
			break
		}
	}
	if found == nil {
		t.Fatalf("unavailable 触发在报告里消失了：%+v", payload.Triggers)
	}
	if found.State != lifecycle.TriggerUnavailable {
		t.Fatalf("state = %q, want unavailable（读不到不得当未触发）", found.State)
	}
	if found.Reason != original.Reason || strings.TrimSpace(found.Reason) == "" {
		t.Fatalf("reason = %q, want %q（不得裁剪 / 清空）", found.Reason, original.Reason)
	}
	if found.SourceRef != original.SourceRef {
		t.Fatalf("source_ref = %q, want %q", found.SourceRef, original.SourceRef)
	}
	if found.ObservedAt != original.ObservedAt {
		t.Fatalf("observed_at = %q, want %q", found.ObservedAt, original.ObservedAt)
	}
	if found.TriggerHash != original.TriggerHash {
		t.Fatalf("trigger_hash = %q, want %q（不得重算改写）", found.TriggerHash, original.TriggerHash)
	}
	if found.Kind != original.Kind || found.DefinitionHash != original.DefinitionHash ||
		found.TriggerID != original.TriggerID {
		t.Fatalf("触发身份被改写：%+v", *found)
	}

	if payload.Summary.Unavailable != 1 {
		t.Fatalf("汇总 unavailable = %d, want 1（不得折进 not_fired）", payload.Summary.Unavailable)
	}
	for _, counter := range payload.Summary.Kinds {
		if counter.Kind == lifecycle.TriggerCostCapacityInvalid && counter.NotFired != 0 {
			t.Fatalf("cost_capacity_invalid 被计成 not_fired：%+v", counter)
		}
	}
}

// TestRevalidationReportHashIsDeterministic：同输入两次指纹相等；把触发序打乱后仍是同一份
// 报告（集合语义，不信书写顺序）；服务层同键复用同一 report_id。
func TestRevalidationReportHashIsDeterministic(t *testing.T) {
	first, err := BuildRevalidationReport(rvTestInput(t))
	if err != nil {
		t.Fatalf("BuildRevalidationReport: %v", err)
	}
	second, err := BuildRevalidationReport(rvTestInput(t))
	if err != nil {
		t.Fatalf("BuildRevalidationReport: %v", err)
	}
	firstHash, err := RevalidationReportHash(first)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	secondHash, err := RevalidationReportHash(second)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	if firstHash != secondHash {
		t.Fatalf("同输入两次指纹漂移：%q ≠ %q", firstHash, secondHash)
	}

	shuffled := rvTestInput(t)
	shuffled.Triggers[0], shuffled.Triggers[3] = shuffled.Triggers[3], shuffled.Triggers[0]
	shuffled.Triggers[1], shuffled.Triggers[2] = shuffled.Triggers[2], shuffled.Triggers[1]
	reordered, err := BuildRevalidationReport(shuffled)
	if err != nil {
		t.Fatalf("BuildRevalidationReport(shuffled): %v", err)
	}
	reorderedHash, err := RevalidationReportHash(reordered)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	if reorderedHash != firstHash {
		t.Fatalf("书写顺序改变了报告指纹：%q ≠ %q", reorderedHash, firstHash)
	}

	// 服务层同键：同一份内容（书写顺序不同）复用同一 report_id。
	svc := newTestService(t, Options{})
	subA, err := svc.RevalidationReport(context.Background(), rvTestInput(t))
	if err != nil {
		t.Fatalf("first: %v", err)
	}
	subB, err := svc.RevalidationReport(context.Background(), shuffled)
	if err != nil {
		t.Fatalf("second: %v", err)
	}
	if subA.Report.ReportID != subB.Report.ReportID || subA.ReportHash != subB.ReportHash {
		t.Fatalf("书写顺序改变了报告身份：%q/%q vs %q/%q",
			subA.Report.ReportID, subA.ReportHash, subB.Report.ReportID, subB.ReportHash)
	}
}

// TestRevalidationRejectsInvalidInput：主体 / 元数据 / 触发的越界一律拒（错误点名缺项），
// 不用默认值补齐、不纠正上游伪造。
func TestRevalidationRejectsInvalidInput(t *testing.T) {
	cases := map[string]func(*RevalidationReportInput){
		"bad definition hash":  func(in *RevalidationReportInput) { in.DefinitionHash = "not-hex" },
		"missing generated_by": func(in *RevalidationReportInput) { in.GeneratedBy = " " },
		"generated_at not Z": func(in *RevalidationReportInput) {
			in.GeneratedAt = "2026-12-08T08:00:00+08:00"
		},
		"generated_at subsecs": func(in *RevalidationReportInput) {
			in.GeneratedAt = "2026-12-08T00:00:00.500Z"
		},
		"empty triggers": func(in *RevalidationReportInput) { in.Triggers = nil },
		"definition mismatch": func(in *RevalidationReportInput) {
			in.Triggers[0] = rvTriggerFor(t, rvOtherDefinitionHash, "55555555555555555555555555555555",
				lifecycle.TriggerDriftDetected, lifecycle.TriggerFired,
				"report://analytics/drift/x", "2026-12-07T01:00:00Z", "")
		},
		"unknown kind": func(in *RevalidationReportInput) {
			in.Triggers[0].Kind = "regime_changed"
		},
		"state out of range": func(in *RevalidationReportInput) {
			in.Triggers[0].State = "maybe"
		},
		"unavailable without reason": func(in *RevalidationReportInput) {
			in.Triggers[3].Reason = "  "
		},
		"forged trigger hash": func(in *RevalidationReportInput) {
			in.Triggers[0].TriggerHash = rvFillerHash
		},
		"duplicate trigger hash": func(in *RevalidationReportInput) {
			in.Triggers[3] = in.Triggers[0]
		},
		"bad trigger id": func(in *RevalidationReportInput) {
			in.Triggers[0].TriggerID = "abc"
		},
		"source_ref not addressable": func(in *RevalidationReportInput) {
			in.Triggers[0].SourceRef = "drift/2026w49"
		},
		"observed_at not canonical": func(in *RevalidationReportInput) {
			in.Triggers[0].ObservedAt = "2026-12-07T01:00:00.5Z"
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			in := rvTestInput(t)
			mutate(&in)
			if _, err := BuildRevalidationReport(in); err == nil {
				t.Fatalf("非法输入被接受，want error")
			}
		})
	}
}

// TestRevalidationReportRefAddressable：`report_ref` 必须带 `://` 且能被本服务按 ref 取回
// 同一份报告；别的报告族 / 别的报告类型的 ref 一律当不存在。
func TestRevalidationReportRefAddressable(t *testing.T) {
	svc := newTestService(t, Options{})
	sub, err := svc.RevalidationReport(context.Background(), rvTestInput(t))
	if err != nil {
		t.Fatalf("RevalidationReport: %v", err)
	}
	if !strings.Contains(sub.ReportRef, "://") {
		t.Fatalf("report_ref = %q 必须含 ://", sub.ReportRef)
	}

	view, err := svc.GetRevalidationReport(context.Background(), sub.ReportRef)
	if err != nil {
		t.Fatalf("GetRevalidationReport: %v", err)
	}
	if view.Report.ReportID != sub.Report.ReportID || view.ReportHash != sub.ReportHash {
		t.Fatalf("按 ref 回读的坐标 = %+v，want %+v", view, sub)
	}
	if string(view.Report.Body) != string(sub.Report.Body) {
		t.Fatalf("按 ref 回读的报告体与首次不一致")
	}

	// 别的报告族的 ref：不解析成「某个报告的 id」。
	if _, err := svc.GetRevalidationReport(context.Background(),
		"analysis://actual-vs-expected-reports/"+sub.Report.ReportID); err == nil {
		t.Fatalf("别的报告族 ref 被接受，want error")
	}
	// ref 指向既有但类型不同的报告：视作不存在。
	if err := svc.store.PutReport(context.Background(), Report{
		ReportID:       "not-a-revalidation-report",
		RunID:          "r1",
		AnalysisType:   TypeMetrics,
		Status:         ReportCompleted,
		MetricsVersion: MetricsVersion,
		Body:           json.RawMessage(`{}`),
	}); err != nil {
		t.Fatalf("PutReport: %v", err)
	}
	if _, err := svc.GetRevalidationReport(context.Background(),
		RevalidationReportRef("not-a-revalidation-report")); !errors.Is(err, ErrReportNotFound) {
		t.Fatalf("类型不符的 ref 错误 = %v, want ErrReportNotFound", err)
	}
}

// TestRevalidationReplayDoesNotReland：同输入第二次调用走重放，不重复落行，回执坐标与首次
// 逐字节一致；换一条触发事实 ⇒ 新报告。
func TestRevalidationReplayDoesNotReland(t *testing.T) {
	store := &countingStore{Memory: NewMemory()}
	svc := newTestService(t, Options{Store: store})

	first, err := svc.RevalidationReport(context.Background(), rvTestInput(t))
	if err != nil {
		t.Fatalf("first: %v", err)
	}
	second, err := svc.RevalidationReport(context.Background(), rvTestInput(t))
	if err != nil {
		t.Fatalf("second: %v", err)
	}
	if store.puts != 1 {
		t.Fatalf("PutReport 调了 %d 次，want 1（同键重放不再落行）", store.puts)
	}
	if first.Report.ReportID != second.Report.ReportID ||
		first.ReportRef != second.ReportRef || first.ReportHash != second.ReportHash {
		t.Fatalf("重放坐标漂移：%+v / %+v", first, second)
	}

	changed := rvTestInput(t)
	changed.Triggers[2] = rvTrigger(t, "66666666666666666666666666666666", lifecycle.TriggerLabelChanged,
		lifecycle.TriggerFired, "report://analytics/label/v3", "2026-12-06T09:00:00Z", "")
	third, err := svc.RevalidationReport(context.Background(), changed)
	if err != nil {
		t.Fatalf("third: %v", err)
	}
	if third.ReportHash == first.ReportHash {
		t.Fatalf("触发事实变了但报告指纹没变（改了内容却没换 hash）")
	}
	if third.Report.ReportID == first.Report.ReportID {
		t.Fatalf("触发事实变了但复用了同一 report_id")
	}
}
