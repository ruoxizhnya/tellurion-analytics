package analysis

// V3.0 M0-01 · LabelSpec owner 纵切的门禁（设计 §9.1 analytics 行）。

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func labelSpecFixture(t *testing.T) LabelSpec {
	t.Helper()
	benchmark := "csi300-v1"
	spec := LabelSpec{
		LabelID:               "label-momentum-v1",
		Version:               LabelSpecVersionV1,
		LabelType:             LabelTypeRuleStrategyEvaluation,
		ReturnDefinitionRef:   "core.walkforward.metrics/v1",
		MetricCaliberRef:      "core.walkforward.metric_caliber/v1",
		PrimaryMetrics:        []string{"avg_test_sharpe", "overall_pass"},
		BenchmarkRef:          &benchmark,
		PredictionHorizonDays: 10,
		HoldingHorizonDays:    10,
		SignalTime:            "same_close",
		ExecutionTime:         "next_open",
		LabelWindow:           LabelWindowTrainTestFold,
		SuspensionPolicy:      "exclude_from_candidates",
		DelistingPolicy:       "retain_until_delisting",
		TradabilityPolicy:     "enter_on_next_open_only",
		CostTreatment:         "core.ledger.fees/v1",
		OverlapPolicy:         "none_no_training_labels",
		RegistrationMode:      RegistrationRetrospectiveReplay,
		EvidenceEligibility:   EvidenceEligibilityResearchOnly,
	}
	hash, err := spec.ComputeHash()
	if err != nil {
		t.Fatalf("ComputeHash: %v", err)
	}
	spec.ContentHash = hash
	return spec
}

// TestLabelSpecCanonicalGolden 钉住 canonical 字节与 hash（设计 §3）。
// 改字段序 / 改转义 / 加尾随换行 / 把 content_hash 编进 canonical ⇒ 本用例红。
func TestLabelSpecCanonicalGolden(t *testing.T) {
	spec := labelSpecFixture(t)
	canonical, err := spec.Canonical()
	if err != nil {
		t.Fatalf("Canonical: %v", err)
	}
	const want = `{"label_id":"label-momentum-v1","version":"v1","label_type":"rule_strategy_evaluation",` +
		`"return_definition_ref":"core.walkforward.metrics/v1","metric_caliber_ref":"core.walkforward.metric_caliber/v1",` +
		`"primary_metrics":["avg_test_sharpe","overall_pass"],"benchmark_ref":"csi300-v1",` +
		`"prediction_horizon_days":10,"holding_horizon_days":10,"signal_time":"same_close",` +
		`"execution_time":"next_open","label_window":"train_test_fold",` +
		`"suspension_policy":"exclude_from_candidates","delisting_policy":"retain_until_delisting",` +
		`"tradability_policy":"enter_on_next_open_only","cost_treatment":"core.ledger.fees/v1",` +
		`"overlap_policy":"none_no_training_labels","registration_mode":"retrospective_replay",` +
		`"evidence_eligibility":"research_only"}`
	if canonical != want {
		t.Fatalf("canonical bytes drifted:\n got %s\nwant %s", canonical, want)
	}
	if strings.Contains(canonical, "content_hash") {
		t.Fatal("content_hash must not be part of canonical bytes (self-reference)")
	}
	if strings.Contains(canonical, "\r") || strings.Contains(canonical, "\n") {
		t.Fatal("canonical must be single-line UTF-8 without CR/LF")
	}
	hash, err := spec.ComputeHash()
	if err != nil {
		t.Fatalf("ComputeHash: %v", err)
	}
	if len(hash) != 64 || hash != strings.ToLower(hash) {
		t.Fatalf("content hash is not 64 lowercase hex: %q", hash)
	}
}

// TestLabelSpecRegister 是设计 §9.1 的登记主用例：登记 → 读回字节一致 →
// 同键同内容幂等 → 同键异内容冲突（不可变）。
func TestLabelSpecRegister(t *testing.T) {
	svc := newLabelSpecService(t)
	spec := labelSpecFixture(t)

	view, err := svc.RegisterLabelSpec(context.Background(), spec)
	if err != nil {
		t.Fatalf("RegisterLabelSpec: %v", err)
	}
	if view.ContentHash != spec.ContentHash || view.LabelID != spec.LabelID {
		t.Fatalf("register view drifted: %+v", view)
	}
	if view.CreatedAt.IsZero() {
		t.Fatal("register view must carry server-side created_at")
	}

	got, err := svc.GetLabelSpec(context.Background(), spec.LabelID, spec.Version)
	if err != nil {
		t.Fatalf("GetLabelSpec: %v", err)
	}
	if got.ContentHash != spec.ContentHash {
		t.Fatalf("content_hash drifted on read: %q", got.ContentHash)
	}
	canonical, err := got.Canonical()
	if err != nil {
		t.Fatalf("Canonical(read): %v", err)
	}
	want, _ := spec.Canonical()
	if canonical != want {
		t.Fatalf("canonical bytes drifted across store round trip:\n got %s\nwant %s", canonical, want)
	}
	if err := got.Validate(); err != nil {
		t.Fatalf("read-back spec no longer validates: %v", err)
	}

	// 幂等：同键同内容 = no-op，created_at 不变。
	again, err := svc.RegisterLabelSpec(context.Background(), spec)
	if err != nil {
		t.Fatalf("idempotent re-register: %v", err)
	}
	if !again.CreatedAt.Equal(view.CreatedAt) {
		t.Fatalf("re-register rewrote created_at: %v -> %v", view.CreatedAt, again.CreatedAt)
	}

	// 不可变：同键异内容 ⇒ ErrLabelSpecConflict。
	changed := spec
	changed.HoldingHorizonDays = 20
	hash, err := changed.ComputeHash()
	if err != nil {
		t.Fatalf("ComputeHash(changed): %v", err)
	}
	changed.ContentHash = hash
	if _, err := svc.RegisterLabelSpec(context.Background(), changed); !errors.Is(err, ErrLabelSpecConflict) {
		t.Fatalf("changed content under same version must conflict, got %v", err)
	}

	// 未登记版本 ⇒ ErrLabelSpecNotFound（不回退「最新版本」）。
	if _, err := svc.GetLabelSpec(context.Background(), spec.LabelID, "v2"); !errors.Is(err, ErrLabelSpecNotFound) {
		t.Fatalf("unregistered version must be not_found, got %v", err)
	}
}

// TestLabelSpecUnknownReturnDefinition 是设计 §9.1 的破坏判据：未知收益口径引用必须红。
//
// 设计 f435309 §3.4 把返回码统一为 `unknown_ref`（不再拆 return_definition 专用码）；
// 语义哨兵仍分开，调用方可按具体口径判定。
func TestLabelSpecUnknownReturnDefinition(t *testing.T) {
	spec := labelSpecFixture(t)
	spec.ReturnDefinitionRef = "core.walkforward.metrics/v9"
	hash, err := spec.ComputeHash()
	if err != nil {
		t.Fatalf("ComputeHash: %v", err)
	}
	spec.ContentHash = hash
	err = spec.Validate()
	if !errors.Is(err, ErrLabelSpecUnknownReturnDefinition) {
		t.Fatalf("unknown return definition must be rejected with the typed sentinel, got %v", err)
	}
	if !errors.Is(err, ErrLabelSpecUnknownRef) {
		t.Fatalf("unknown return definition must also wrap ErrLabelSpecUnknownRef (wire unknown_ref), got %v", err)
	}
	if !strings.Contains(err.Error(), "core.walkforward.metrics/v9") || !strings.Contains(err.Error(), "allowed") {
		t.Fatalf("error must name the offending ref and the allowed set: %v", err)
	}
}

// TestLabelSpecUnknownMetricCaliber 钉住「版本化外部引用由 owner 解析」（设计 §3.4）：
// 形状像引用但本仓不认识 ⇒ `ErrLabelSpecUnknownRef`（wire 400 `unknown_ref`），而不是放行。
func TestLabelSpecUnknownMetricCaliber(t *testing.T) {
	for _, caliber := range []string{"wfa.unknown.v1", "core.walkforward.metrics/v1"} {
		t.Run(caliber, func(t *testing.T) {
			spec := labelSpecFixture(t)
			spec.MetricCaliberRef = caliber
			err := spec.Validate()
			if !errors.Is(err, ErrLabelSpecUnknownMetricCaliber) || !errors.Is(err, ErrLabelSpecUnknownRef) {
				t.Fatalf("%s: want unknown metric caliber wrapping unknown ref, got %v", caliber, err)
			}
			if !strings.Contains(err.Error(), caliber) {
				t.Fatalf("error must name the caliber: %v", err)
			}
		})
	}
	// 已登记的三个口径都放行（闭集，不是白名单猜谜）。
	for _, caliber := range knownMetricCalibers {
		t.Run("accepts "+caliber, func(t *testing.T) {
			spec := labelSpecFixture(t)
			spec.MetricCaliberRef = caliber
			hash, err := spec.ComputeHash()
			if err != nil {
				t.Fatalf("ComputeHash: %v", err)
			}
			spec.ContentHash = hash
			if err := spec.Validate(); err != nil {
				t.Fatalf("registered caliber %s must validate: %v", caliber, err)
			}
		})
	}
}

// TestLabelSpecNullableBenchmarkRef 钉住「可空外部引用」的边界（设计 §2 / §3.4）：
// `null` = 无基准（合法）；空串一律拒绝（空串会让「有没有基准」变成猜）。
func TestLabelSpecNullableBenchmarkRef(t *testing.T) {
	empty := ""
	blank := "   "
	for _, tc := range []struct {
		name string
		ref  *string
	}{
		{"empty string", &empty},
		{"blank string", &blank},
	} {
		t.Run("rejects "+tc.name, func(t *testing.T) {
			spec := labelSpecFixture(t)
			spec.BenchmarkRef = tc.ref
			err := spec.Validate()
			if !errors.Is(err, ErrLabelSpecInvalid) || !strings.Contains(err.Error(), "benchmark_ref") {
				t.Fatalf("%s must be rejected naming benchmark_ref, got %v", tc.name, err)
			}
		})
	}
	t.Run("null is legal and hashes differently from a code", func(t *testing.T) {
		withNull := labelSpecFixture(t)
		withNull.BenchmarkRef = nil
		hashNull, err := withNull.ComputeHash()
		if err != nil {
			t.Fatalf("ComputeHash(null): %v", err)
		}
		withNull.ContentHash = hashNull
		if err := withNull.Validate(); err != nil {
			t.Fatalf("null benchmark_ref must validate: %v", err)
		}
		code := labelSpecFixture(t)
		hashCode, err := code.ComputeHash()
		if err != nil {
			t.Fatalf("ComputeHash(code): %v", err)
		}
		if hashNull == hashCode {
			t.Fatal("null benchmark_ref and a benchmark code must not share a hash")
		}
	})
}

// TestLabelSpecHashExcludesServerFields 钉住设计 §3 的排除规则：
// `content_hash` 与 `created_at` 不进 canonical —— 服务端时间变化不得改变登记身份。
func TestLabelSpecHashExcludesServerFields(t *testing.T) {
	spec := labelSpecFixture(t)
	canonical, err := spec.Canonical()
	if err != nil {
		t.Fatalf("Canonical: %v", err)
	}
	for _, field := range []string{"content_hash", "created_at", "frozen_at"} {
		if strings.Contains(canonical, `"`+field+`"`) {
			t.Fatalf("canonical must exclude server field %q: %s", field, canonical)
		}
	}
	// 同内容在不同服务端时间下产出的记录，canonical 身份必须相同。
	a, err := spec.ToRecord(time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("ToRecord(a): %v", err)
	}
	b, err := spec.ToRecord(time.Date(2027, 3, 1, 3, 4, 5, 0, time.UTC))
	if err != nil {
		t.Fatalf("ToRecord(b): %v", err)
	}
	if a.ContentHash != b.ContentHash || a.Canonical != b.Canonical {
		t.Fatal("server-side created_at changed the registered identity")
	}
	if !a.CreatedAt.Equal(time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)) || a.CreatedAt.Equal(b.CreatedAt) {
		t.Fatalf("created_at must be recorded server-side but stay out of canonical: %v / %v", a.CreatedAt, b.CreatedAt)
	}
}

// TestLabelSpecHashMismatch 是设计 §9.1 的另一条破坏判据：hash 不匹配必须红。
func TestLabelSpecHashMismatch(t *testing.T) {
	cases := []struct {
		name string
		edit func(*LabelSpec)
	}{
		{"tampered canonical without rehash", func(s *LabelSpec) { s.HoldingHorizonDays = 20 }},
		{"missing hash", func(s *LabelSpec) { s.ContentHash = "" }},
		{"uppercase hash", func(s *LabelSpec) { s.ContentHash = strings.ToUpper(s.ContentHash) }},
		{"short hash", func(s *LabelSpec) { s.ContentHash = s.ContentHash[:40] }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			spec := labelSpecFixture(t)
			tc.edit(&spec)
			if err := spec.Validate(); !errors.Is(err, ErrLabelSpecHashMismatch) {
				t.Fatalf("%s: want ErrLabelSpecHashMismatch, got %v", tc.name, err)
			}
		})
	}
	// 登记路径同样拒：不落库、不产记录。
	svc := newLabelSpecService(t)
	spec := labelSpecFixture(t)
	spec.PredictionHorizonDays = 5 // canonical 变了，hash 没换
	if _, err := svc.RegisterLabelSpec(context.Background(), spec); !errors.Is(err, ErrLabelSpecHashMismatch) {
		t.Fatalf("register must reject hash mismatch, got %v", err)
	}
	if _, err := svc.GetLabelSpec(context.Background(), spec.LabelID, spec.Version); !errors.Is(err, ErrLabelSpecNotFound) {
		t.Fatalf("rejected registration must not write a row, got %v", err)
	}
}

// TestLabelSpecUnknownField 钉住严格解码：未声明字段 ⇒ 400 unknown_field 的来源错误。
func TestLabelSpecUnknownField(t *testing.T) {
	raw := `{"label_id":"label-momentum-v1","version":"v1","label_type":"rule_strategy_evaluation",` +
		`"return_definition_ref":"core.walkforward.metrics/v1","metric_caliber_ref":"core.walkforward.metric_caliber/v1",` +
		`"primary_metrics":["overall_pass"],"benchmark_ref":null,"prediction_horizon_days":10,` +
		`"holding_horizon_days":10,"signal_time":"same_close","execution_time":"next_open",` +
		`"label_window":"train_test_fold","suspension_policy":"s","delisting_policy":"d",` +
		`"tradability_policy":"t","cost_treatment":"c","overlap_policy":"o",` +
		`"registration_mode":"retrospective_replay","evidence_eligibility":"research_only",` +
		`"content_hash":"0000000000000000000000000000000000000000000000000000000000000000",` +
		`"unexpected_field":true}`
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	var spec LabelSpec
	err := dec.Decode(&spec)
	if err == nil || !strings.Contains(err.Error(), "unknown field") {
		t.Fatalf("unknown field must be rejected at decode, got %v", err)
	}
	if !strings.Contains(err.Error(), "unexpected_field") {
		t.Fatalf("decode error must name the unknown field: %v", err)
	}
}

// TestLabelSpecStrictValidation 逐条钉住形状拒绝（缺项点名）。
func TestLabelSpecStrictValidation(t *testing.T) {
	cases := []struct {
		name string
		want string
		edit func(*LabelSpec)
	}{
		{"missing label_id", "missing label_id", func(s *LabelSpec) { s.LabelID = "" }},
		{"bad label_id", "does not match", func(s *LabelSpec) { s.LabelID = "Label ID" }},
		{"missing version", "missing version", func(s *LabelSpec) { s.Version = "" }},
		{"unknown version", "unknown version", func(s *LabelSpec) { s.Version = "v2" }},
		{"missing label_type", "missing label_type", func(s *LabelSpec) { s.LabelType = "" }},
		{"training label type", "unknown label_type", func(s *LabelSpec) { s.LabelType = "training_label" }},
		{"missing return definition", "missing return_definition_ref", func(s *LabelSpec) { s.ReturnDefinitionRef = "" }},
		{"missing metric caliber", "missing metric_caliber_ref", func(s *LabelSpec) { s.MetricCaliberRef = "" }},
		{"unversioned caliber", "not a versioned reference", func(s *LabelSpec) { s.MetricCaliberRef = "wfa" }},
		{"empty benchmark ref", "benchmark_ref must be null or a versioned reference", func(s *LabelSpec) {
			empty := ""
			s.BenchmarkRef = &empty
		}},
		{"empty primary metrics", "missing primary_metrics", func(s *LabelSpec) { s.PrimaryMetrics = nil }},
		{"unsorted primary metrics", "sorted ascending", func(s *LabelSpec) {
			s.PrimaryMetrics = []string{"overall_pass", "avg_test_sharpe"}
		}},
		{"unknown primary metric", "unknown primary_metric", func(s *LabelSpec) {
			s.PrimaryMetrics = []string{"total_return"}
		}},
		{"non-positive prediction horizon", "prediction_horizon_days must be positive", func(s *LabelSpec) { s.PredictionHorizonDays = 0 }},
		{"non-positive holding horizon", "holding_horizon_days must be positive", func(s *LabelSpec) { s.HoldingHorizonDays = -1 }},
		{"unknown signal_time", "unknown signal_time", func(s *LabelSpec) { s.SignalTime = "midday" }},
		{"unknown execution_time", "unknown execution_time", func(s *LabelSpec) { s.ExecutionTime = "close" }},
		{"unknown label window", "unknown label_window", func(s *LabelSpec) { s.LabelWindow = "full_period" }},
		{"missing suspension policy", "missing suspension_policy", func(s *LabelSpec) { s.SuspensionPolicy = " " }},
		{"missing delisting policy", "missing delisting_policy", func(s *LabelSpec) { s.DelistingPolicy = "" }},
		{"missing tradability policy", "missing tradability_policy", func(s *LabelSpec) { s.TradabilityPolicy = "" }},
		{"missing cost treatment", "missing cost_treatment", func(s *LabelSpec) { s.CostTreatment = "" }},
		{"missing overlap policy", "missing overlap_policy", func(s *LabelSpec) { s.OverlapPolicy = "" }},
		{"wrong registration mode", "unknown registration_mode", func(s *LabelSpec) { s.RegistrationMode = "prospective" }},
		{"wrong evidence eligibility", "unknown evidence_eligibility", func(s *LabelSpec) { s.EvidenceEligibility = "champion_eligible" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// 保留 fixture 的原始 hash：本表测的是**形状拒绝**，而形状检查在 hash 比对之前，
			// 所以故意 stale 的 hash 不会掩盖要测的那条（且 isValid 的形状改动本就该重算）。
			spec := labelSpecFixture(t)
			tc.edit(&spec)
			err := spec.Validate()
			if err == nil {
				t.Fatalf("%s: not rejected", tc.name)
			}
			if !isLabelSpecShapeError(err) {
				t.Fatalf("%s: wrong sentinel: %v", tc.name, err)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("%s: error does not name the problem %q: %v", tc.name, tc.want, err)
			}
		})
	}

	// benchmark_ref 是「可空但必填」：null 合法（空 = 无基准，不猜），与空串区分。
	t.Run("null benchmark ref is allowed", func(t *testing.T) {
		spec := labelSpecFixture(t)
		spec.BenchmarkRef = nil
		hash, err := spec.ComputeHash()
		if err != nil {
			t.Fatalf("ComputeHash: %v", err)
		}
		spec.ContentHash = hash
		if err := spec.Validate(); err != nil {
			t.Fatalf("null benchmark_ref must validate: %v", err)
		}
	})
}

// TestLabelSpecCaliber 钉住口径读面：只回引用，不重算指标。
func TestLabelSpecCaliber(t *testing.T) {
	svc := newLabelSpecService(t)
	spec := labelSpecFixture(t)
	if _, err := svc.RegisterLabelSpec(context.Background(), spec); err != nil {
		t.Fatalf("RegisterLabelSpec: %v", err)
	}
	caliber, err := svc.GetLabelSpecCaliber(context.Background(), spec.LabelID, spec.Version)
	if err != nil {
		t.Fatalf("GetLabelSpecCaliber: %v", err)
	}
	if caliber.ReturnDefinitionRef != "core.walkforward.metrics/v1" ||
		caliber.MetricCaliberRef != "core.walkforward.metric_caliber/v1" ||
		caliber.ContentHash != spec.ContentHash {
		t.Fatalf("caliber drifted: %+v", caliber)
	}
	if _, err := svc.GetLabelSpecCaliber(context.Background(), spec.LabelID, "v9"); !errors.Is(err, ErrLabelSpecNotFound) {
		t.Fatalf("unknown caliber version must be not_found, got %v", err)
	}
}

func newLabelSpecService(t *testing.T) *Service {
	t.Helper()
	svc, err := New(Options{
		Store: NewMemory(),
		Now:   func() time.Time { return time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC) },
	})
	if err != nil {
		t.Fatalf("analysis.New: %v", err)
	}
	return svc
}

// TestLabelSpecCrossRepoGolden 用 contracts `research` 包的 LabelSpec golden 夹具
// （`research/golden_test.go` 的 `wantCanonical` / `wantHash`，contracts 分支
//
//	`ruoxizhnya-m0-research-contracts` 于 2026-12-06 的未发版版本）
//
// 验证本仓过渡期镜像的 canonical 与 hash **逐字节**一致。
//
// 这是联调的最小可证部分：不 import 未发布包，但两边的 hash 语义必须相同 ——
// 否则 contracts tag 发布后切类型时，既有登记字节会全部失配。
func TestLabelSpecCrossRepoGolden(t *testing.T) {
	benchmark := "csi300-v1"
	spec := LabelSpec{
		LabelID:               "wfa-eval-v1",
		Version:               "v1",
		LabelType:             "rule_strategy_evaluation",
		ReturnDefinitionRef:   "ashare-metric-v1",
		MetricCaliberRef:      "core.walkforward.metric_caliber/v1",
		PrimaryMetrics:        []string{"avg_test_return", "avg_test_sharpe", "overall_pass"},
		BenchmarkRef:          &benchmark,
		PredictionHorizonDays: 10,
		HoldingHorizonDays:    10,
		SignalTime:            "same_close",
		ExecutionTime:         "next_open",
		LabelWindow:           "train_test_fold",
		SuspensionPolicy:      "mark suspended days as not tradable",
		DelistingPolicy:       "force exit on the last tradable day",
		TradabilityPolicy:     "exclude limit-up/limit-down fills",
		CostTreatment:         "commission_rate=0.0003, slippage_rate=0.001",
		OverlapPolicy:         "no training labels in M0; fold-level evaluation only",
		RegistrationMode:      "retrospective_replay",
		EvidenceEligibility:   "research_only",
	}
	const wantCanonical = `{"label_id":"wfa-eval-v1","version":"v1","label_type":"rule_strategy_evaluation",` +
		`"return_definition_ref":"ashare-metric-v1",` +
		`"metric_caliber_ref":"core.walkforward.metric_caliber/v1",` +
		`"primary_metrics":["avg_test_return","avg_test_sharpe","overall_pass"],"benchmark_ref":"csi300-v1",` +
		`"prediction_horizon_days":10,"holding_horizon_days":10,"signal_time":"same_close",` +
		`"execution_time":"next_open","label_window":"train_test_fold",` +
		`"suspension_policy":"mark suspended days as not tradable",` +
		`"delisting_policy":"force exit on the last tradable day",` +
		`"tradability_policy":"exclude limit-up/limit-down fills",` +
		`"cost_treatment":"commission_rate=0.0003, slippage_rate=0.001",` +
		`"overlap_policy":"no training labels in M0; fold-level evaluation only",` +
		`"registration_mode":"retrospective_replay","evidence_eligibility":"research_only"}`
	const wantHash = "1ff3d5c9f52dfa066cb059053effb9dea1f2f685c36bda0fc9658cf299db3922"

	canonical, err := spec.Canonical()
	if err != nil {
		t.Fatalf("Canonical: %v", err)
	}
	if canonical != wantCanonical {
		t.Fatalf("contracts golden canonical mismatch:\n got %s\nwant %s", canonical, wantCanonical)
	}
	hash, err := spec.ComputeHash()
	if err != nil {
		t.Fatalf("ComputeHash: %v", err)
	}
	if hash != wantHash {
		t.Fatalf("contracts golden hash mismatch: got %s want %s", hash, wantHash)
	}
}

func isLabelSpecShapeError(err error) bool {
	return errors.Is(err, ErrLabelSpecInvalid) || errors.Is(err, ErrLabelSpecUnknownEnum)
}
