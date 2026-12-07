package httpapi

// V3.0 M0-01 · LabelSpec 内部端点的 wire 判据（设计 §7.3 / §9.1）。

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"tellurion-analytics/internal/analysis"
)

// labelSpecRequestJSON 构造一个 wire 请求体。
//
// 语义：先按**合法形状**派生 hash，再应用 `edit`。因此「改坏形状」的负向用例保留
// 原始 hash（形状拒绝发生在 hash 比对之前），而「改内容」的正向用例必须显式
// 设 `ContentHash` 或走后一个 helper —— 否则服务端会以 `hash_mismatch` 拒（那也是对的）。
func labelSpecRequestJSON(t *testing.T, edit func(*analysis.LabelSpec)) string {
	t.Helper()
	benchmark := "csi300-v1"
	spec := analysis.LabelSpec{
		LabelID:               "label-wire-momentum",
		Version:               analysis.LabelSpecVersionV1,
		LabelType:             analysis.LabelTypeRuleStrategyEvaluation,
		ReturnDefinitionRef:   "core.walkforward.metrics/v1",
		MetricCaliberRef:      "core.walkforward.metric_caliber/v1",
		PrimaryMetrics:        []string{"avg_test_sharpe", "overall_pass"},
		BenchmarkRef:          &benchmark,
		PredictionHorizonDays: 10,
		HoldingHorizonDays:    10,
		SignalTime:            "same_close",
		ExecutionTime:         "next_open",
		LabelWindow:           analysis.LabelWindowTrainTestFold,
		SuspensionPolicy:      "exclude_from_candidates",
		DelistingPolicy:       "retain_until_delisting",
		TradabilityPolicy:     "enter_on_next_open_only",
		CostTreatment:         "core.ledger.fees/v1",
		OverlapPolicy:         "none_no_training_labels",
		RegistrationMode:      analysis.RegistrationRetrospectiveReplay,
		EvidenceEligibility:   analysis.EvidenceEligibilityResearchOnly,
	}
	hash, err := spec.ComputeHash()
	if err != nil {
		t.Fatalf("ComputeHash: %v", err)
	}
	spec.ContentHash = hash
	if edit != nil {
		edit(&spec)
	}
	raw, err := json.Marshal(spec)
	if err != nil {
		t.Fatalf("marshal LabelSpec: %v", err)
	}
	return string(raw)
}

// labelSpecRequestRehashed 先应用编辑再派生 hash：供「内容合法地变了」的用例
// （例如不可变冲突）使用 —— 请求本身必须自洽，服务端才走到冲突判定。
func labelSpecRequestRehashed(t *testing.T, edit func(*analysis.LabelSpec)) string {
	t.Helper()
	base := labelSpecRequestJSON(t, nil)
	var spec analysis.LabelSpec
	if err := json.Unmarshal([]byte(base), &spec); err != nil {
		t.Fatalf("unmarshal base: %v", err)
	}
	edit(&spec)
	hash, err := spec.ComputeHash()
	if err != nil {
		t.Fatalf("ComputeHash(rehashed): %v", err)
	}
	spec.ContentHash = hash
	raw, err := json.Marshal(spec)
	if err != nil {
		t.Fatalf("marshal LabelSpec: %v", err)
	}
	return string(raw)
}

func TestLabelSpecEndpointRegisterRead(t *testing.T) {
	srv, _ := newTestServer(t, analysis.Options{})

	status, body := post(t, srv, "/internal/research/labels", labelSpecRequestJSON(t, nil))
	if status != http.StatusOK {
		t.Fatalf("register label spec: %d %s", status, body)
	}
	m := decode(t, body)
	if m["label_id"] != "label-wire-momentum" || m["content_hash"] == "" {
		t.Fatalf("register response drifted: %v", m)
	}
	if _, ok := m["created_at"]; !ok {
		t.Fatalf("register response must carry created_at: %v", m)
	}
	wantHash := m["content_hash"].(string)

	respRead, readBody := get(t, srv, "/internal/research/labels/label-wire-momentum/v1")
	if respRead.StatusCode != http.StatusOK {
		t.Fatalf("read label spec: %d %s", respRead.StatusCode, readBody)
	}
	got := decode(t, readBody)
	if got["content_hash"] != wantHash {
		t.Fatalf("content_hash drifted on read: %v", got)
	}
	if got["return_definition_ref"] != "core.walkforward.metrics/v1" {
		t.Fatalf("return_definition_ref drifted: %v", got)
	}

	respCaliber, caliberBody := get(t, srv, "/internal/research/labels/label-wire-momentum/v1/caliber")
	if respCaliber.StatusCode != http.StatusOK {
		t.Fatalf("read caliber: %d %s", respCaliber.StatusCode, caliberBody)
	}
	cal := decode(t, caliberBody)
	if cal["metric_caliber_ref"] != "core.walkforward.metric_caliber/v1" || cal["content_hash"] != wantHash {
		t.Fatalf("caliber response drifted: %v", cal)
	}
	// 口径读面只回引用：不得出现任何指标数值。
	for key, value := range cal {
		if _, isNumber := value.(float64); isNumber {
			t.Fatalf("caliber surface must not recompute metrics, got numeric %q", key)
		}
	}
}

func TestLabelSpecWireErrors(t *testing.T) {
	srv, _ := newTestServer(t, analysis.Options{})

	t.Run("unknown field", func(t *testing.T) {
		body := strings.Replace(labelSpecRequestJSON(t, nil), `"label_type"`,
			`"unexpected_field":true,"label_type"`, 1)
		status, resp := post(t, srv, "/internal/research/labels", body)
		wantCode(t, status, resp, http.StatusBadRequest, "unknown_field")
		if msg := decode(t, resp)["error"].(string); !strings.Contains(msg, "unexpected_field") {
			t.Fatalf("unknown_field error must name the field: %s", msg)
		}
	})

	t.Run("unknown return definition", func(t *testing.T) {
		body := labelSpecRequestJSON(t, func(s *analysis.LabelSpec) {
			s.ReturnDefinitionRef = "core.walkforward.metrics/v9"
		})
		status, resp := post(t, srv, "/internal/research/labels", body)
		wantCode(t, status, resp, http.StatusBadRequest, "unknown_ref")
	})

	t.Run("unknown metric caliber", func(t *testing.T) {
		body := labelSpecRequestJSON(t, func(s *analysis.LabelSpec) {
			s.MetricCaliberRef = "wfa.unknown.v1"
		})
		status, resp := post(t, srv, "/internal/research/labels", body)
		wantCode(t, status, resp, http.StatusBadRequest, "unknown_ref")
	})

	t.Run("empty benchmark ref", func(t *testing.T) {
		body := labelSpecRequestJSON(t, func(s *analysis.LabelSpec) {
			empty := ""
			s.BenchmarkRef = &empty
		})
		status, resp := post(t, srv, "/internal/research/labels", body)
		wantCode(t, status, resp, http.StatusBadRequest, "invalid_params")
	})

	t.Run("hash mismatch", func(t *testing.T) {
		body := labelSpecRequestJSON(t, func(s *analysis.LabelSpec) {
			// 故意把提交值写死成另一个 64 位小写 hex：canonical 与它不一致。
			s.ContentHash = strings.Repeat("0", 64)
		})
		status, resp := post(t, srv, "/internal/research/labels", body)
		wantCode(t, status, resp, http.StatusBadRequest, "hash_mismatch")
	})

	t.Run("unknown enum", func(t *testing.T) {
		body := labelSpecRequestJSON(t, func(s *analysis.LabelSpec) {
			s.RegistrationMode = "prospective"
		})
		status, resp := post(t, srv, "/internal/research/labels", body)
		wantCode(t, status, resp, http.StatusBadRequest, "unknown_enum")
	})

	t.Run("missing caliber", func(t *testing.T) {
		body := labelSpecRequestJSON(t, func(s *analysis.LabelSpec) {
			s.MetricCaliberRef = ""
		})
		status, resp := post(t, srv, "/internal/research/labels", body)
		wantCode(t, status, resp, http.StatusBadRequest, "invalid_params")
		if msg := decode(t, resp)["error"].(string); !strings.Contains(msg, "metric_caliber_ref") {
			t.Fatalf("missing caliber error must name the field: %s", msg)
		}
	})

	t.Run("immutable conflict", func(t *testing.T) {
		first := labelSpecRequestJSON(t, nil)
		if status, resp := post(t, srv, "/internal/research/labels", first); status != http.StatusOK {
			t.Fatalf("seed register: %d %s", status, resp)
		}
		changed := labelSpecRequestRehashed(t, func(s *analysis.LabelSpec) {
			s.HoldingHorizonDays = 20
		})
		status, resp := post(t, srv, "/internal/research/labels", changed)
		wantCode(t, status, resp, http.StatusConflict, "label_spec_conflict")
	})

	t.Run("not found", func(t *testing.T) {
		respMissing, respBody := get(t, srv, "/internal/research/labels/label-wire-momentum/v2")
		wantCode(t, respMissing.StatusCode, respBody, http.StatusNotFound, "label_spec_not_found")
		respCaliberMissing, caliberBody := get(t, srv, "/internal/research/labels/label-wire-momentum/v2/caliber")
		wantCode(t, respCaliberMissing.StatusCode, caliberBody, http.StatusNotFound, "label_spec_not_found")
	})
}

func TestLabelSpecPostIsIdempotent(t *testing.T) {
	srv, _ := newTestServer(t, analysis.Options{})
	body := labelSpecRequestJSON(t, nil)
	firstStatus, firstBody := post(t, srv, "/internal/research/labels", body)
	secondStatus, secondBody := post(t, srv, "/internal/research/labels", body)
	if firstStatus != http.StatusOK || secondStatus != http.StatusOK {
		t.Fatalf("idempotent posts: %d / %d", firstStatus, secondStatus)
	}
	if string(firstBody) != string(secondBody) {
		t.Fatalf("same key + same content must replay byte-identical:\n%s\n%s", firstBody, secondBody)
	}
}
