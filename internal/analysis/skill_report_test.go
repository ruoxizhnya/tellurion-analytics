package analysis

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

// TestSkillReportSchema 钉住 E-V40-2 的产物契约（不是「某次技能真的跑过」）：
// 合格形状通过、每个拒绝条件单独红、错误正文点名缺项、wire 字段可往返。
func TestSkillReportSchema(t *testing.T) {
	payload := json.RawMessage(`{"ic":0.12,"samples":60}`)

	t.Run("valid succeeded with payload and matching hash", func(t *testing.T) {
		report := validSkillReport(payload)
		if err := report.Validate(); err != nil {
			t.Fatalf("合格的成功报告被拒：%v", err)
		}
	})

	t.Run("valid succeeded with hash only", func(t *testing.T) {
		report := validSkillReport(nil)
		report.OutputHash = SkillOutputHash(payload)
		if err := report.Validate(); err != nil {
			t.Fatalf("只给内容 hash 的成功报告被拒：%v", err)
		}
	})

	t.Run("valid failed with structured error", func(t *testing.T) {
		report := validSkillReport(nil)
		report.TerminalState = SkillFailed
		report.OutputHash = ""
		report.Error = &SkillReportError{Code: "skill_timeout", Message: "skill exceeded 300s budget"}
		if err := report.Validate(); err != nil {
			t.Fatalf("合格失败报告被拒：%v", err)
		}
	})

	cases := []struct {
		name string
		want string
		edit func(*SkillReport)
	}{
		{
			name: "missing skill identity",
			want: "missing skill_name",
			edit: func(r *SkillReport) { r.SkillName = "" },
		},
		{
			name: "missing skill version",
			want: "missing skill_version",
			edit: func(r *SkillReport) { r.SkillVersion = "" },
		},
		{
			name: "missing run id",
			want: "missing run_id",
			edit: func(r *SkillReport) { r.RunID = "  " },
		},
		{
			name: "missing terminal state",
			want: "missing terminal_state",
			edit: func(r *SkillReport) { r.TerminalState = "" },
		},
		{
			name: "unknown terminal state",
			want: "unknown terminal_state",
			edit: func(r *SkillReport) { r.TerminalState = "running" },
		},
		{
			name: "succeeded without output",
			want: "succeeded report has no output",
			edit: func(r *SkillReport) { r.Output = nil; r.OutputHash = "" },
		},
		{
			name: "failed without error",
			want: "failed report has no error",
			edit: func(r *SkillReport) {
				r.TerminalState = SkillFailed
				r.Output = nil
				r.OutputHash = ""
			},
		},
		{
			name: "failed without error code",
			want: "missing error.code",
			edit: func(r *SkillReport) {
				r.TerminalState = SkillFailed
				r.Output = nil
				r.OutputHash = ""
				r.Error = &SkillReportError{Message: "boom"}
			},
		},
		{
			name: "failed without error message",
			want: "missing error.message",
			edit: func(r *SkillReport) {
				r.TerminalState = SkillFailed
				r.Output = nil
				r.OutputHash = ""
				r.Error = &SkillReportError{Code: "skill_error"}
			},
		},
		{
			name: "missing schema id",
			want: "missing schema_id",
			edit: func(r *SkillReport) { r.SchemaID = "" },
		},
		{
			name: "unknown schema id",
			want: "unknown schema_id",
			edit: func(r *SkillReport) { r.SchemaID = "analysis.other" },
		},
		{
			name: "missing schema version",
			want: "missing schema_version",
			edit: func(r *SkillReport) { r.SchemaVersion = "" },
		},
		{
			name: "unknown schema version",
			want: "unknown schema_version",
			edit: func(r *SkillReport) { r.SchemaVersion = "v2" },
		},
		{
			name: "missing coordinate tool",
			want: "missing coordinates.tool",
			edit: func(r *SkillReport) { r.Coordinates.Tool = "" },
		},
		{
			name: "missing coordinate params hash",
			want: "missing coordinates.params_hash",
			edit: func(r *SkillReport) { r.Coordinates.ParamsHash = "" },
		},
		{
			name: "missing coordinate data version",
			want: "missing coordinates.data_version",
			edit: func(r *SkillReport) { r.Coordinates.DataVersion = "" },
		},
		{
			name: "output hash mismatch",
			want: "output_hash does not match",
			edit: func(r *SkillReport) { r.OutputHash = SkillOutputHash([]byte(`{"ic":0.99}`)) },
		},
	}

	for _, tc := range cases {
		t.Run("rejects "+tc.name, func(t *testing.T) {
			report := validSkillReport(payload)
			tc.edit(&report)
			err := report.Validate()
			if err == nil {
				t.Fatalf("%s 未被拒绝", tc.name)
			}
			if !errors.Is(err, ErrSkillReportInvalid) {
				t.Fatalf("%s 的错误不是 ErrSkillReportInvalid：%v", tc.name, err)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("%s 的错误没有点名缺项 %q：%v", tc.name, tc.want, err)
			}
		})
	}

	t.Run("wire fields round trip", func(t *testing.T) {
		report := validSkillReport(payload)
		raw, err := json.Marshal(report)
		if err != nil {
			t.Fatalf("marshal SkillReport 失败：%v", err)
		}
		for _, field := range []string{
			`schema_id`, `schema_version`, `skill_name`, `skill_version`,
			`run_id`, `terminal_state`, `output`, `output_hash`, `coordinates`, `tool`,
			`params_hash`, `data_version`,
		} {
			if !strings.Contains(string(raw), `"`+field+`"`) {
				t.Fatalf("wire 形状缺字段 %q：%s", field, raw)
			}
		}
		var back SkillReport
		if err := json.Unmarshal(raw, &back); err != nil {
			t.Fatalf("unmarshal SkillReport 失败：%v", err)
		}
		if err := back.Validate(); err != nil {
			t.Fatalf("往返后的 SkillReport 不合格：%v", err)
		}
	})

	t.Run("output hash is content addressed", func(t *testing.T) {
		a := SkillOutputHash([]byte(`{"x":1}`))
		b := SkillOutputHash([]byte(`{"x":2}`))
		if a == b {
			t.Fatalf("不同负载得到同一内容 hash：%s", a)
		}
		if len(a) != 64 {
			t.Fatalf("输出 hash 不是 sha256 十六进制：%q", a)
		}
	})
}

func validSkillReport(payload json.RawMessage) SkillReport {
	report := SkillReport{
		SchemaID:      SkillReportSchemaID,
		SchemaVersion: SkillReportSchemaVersion,
		SkillName:     "factor-contribution-review",
		SkillVersion:  "1.2.0",
		RunID:         "run-20261204-01",
		TerminalState: SkillSucceeded,
		Coordinates: SkillCoordinates{
			Tool:        "analytics.skill-harness",
			Model:       "gpt-5",
			ParamsHash:  "sha256:9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08",
			DataVersion: "datasets/2026-12-01",
		},
	}
	if payload != nil {
		report.Output = payload
		report.OutputHash = SkillOutputHash(payload)
	}
	return report
}
