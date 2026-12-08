package analysis

import (
	"context"
	"os"
	"strings"
	"testing"
)

// allAnalysisTypeValues 是本仓 AnalysisType 的全部取值（与 model.go 常量一一对应）。
//
// 新增常量时必须同步这里 + ddl.go 的 reports_analysis_type_check；两者都是 DDL/词表
// 的人工登记点，真库行为腿 TestPGAcceptsAllAnalysisTypes 是最终兜底。
var allAnalysisTypeValues = []AnalysisType{
	TypeMetrics,
	TypeBenchmark,
	TypeAttribution,
	TypeSensitivity,
	TypeMonteCarlo,
	TypeCorrelation,
	TypeWalkForward,
	TypeBatchEventDiff,
	TypeInvestmentValidation,
	TypeTechnicalValidation,
	TypeDualRunDiff,
	TypeActualVsExpected,
	TypeRevalidationTrigger,
	// V3.0 M4 T5：模型评估（扣费后增量 / 漂移 / 归因）报告类型。
	TypeModelEvaluation,
}

// lastAnalysisTypeCheck 返回迁移语句里最后一条生效的 analysis_type ADD CONSTRAINT。
func lastAnalysisTypeCheck() string {
	var last string
	for _, stmt := range Migrations() {
		if strings.Contains(stmt, "reports_analysis_type_check") && strings.Contains(stmt, "ADD CONSTRAINT") {
			last = stmt
		}
	}
	return last
}

// TestAnalysisTypeCheckCoversModelConstants 是纯进程内护栏：最后一条生效的
// analysis_type CHECK 必须收录 model.go 的每一个分析种类。防「model 加值、DDL 忘加」
// 导致真库落行被 CHECK 拒（M3 收口发现的 P0-B 缺口）。
func TestAnalysisTypeCheckCoversModelConstants(t *testing.T) {
	stmt := lastAnalysisTypeCheck()
	if stmt == "" {
		t.Fatal("迁移语句里找不到 reports_analysis_type_check 的 ADD CONSTRAINT")
	}
	for _, typ := range allAnalysisTypeValues {
		needle := "'" + string(typ) + "'"
		if !strings.Contains(stmt, needle) {
			t.Errorf("analysis_type CHECK 缺值 %s（最后一条生效语句未包含 %s）", typ, needle)
		}
	}
}

// TestPGAcceptsAllAnalysisTypes 是真库行为腿：每一种 AnalysisType 都要能落一行。
// 未设置 ANALYTICS_TEST_DSN 时跳过——CI 无库，skip 不计入通过。
func TestPGAcceptsAllAnalysisTypes(t *testing.T) {
	if os.Getenv("ANALYTICS_TEST_DSN") == "" {
		t.Skip("ANALYTICS_TEST_DSN is not set; skipping PostgreSQL store test")
	}
	pg := openTestPG(t)
	ctx := context.Background()
	for _, typ := range allAnalysisTypeValues {
		id := pgID("r-type-" + string(typ))
		rep := reportFixture(id, ReportCompleted, `{"probe":true}`, nil)
		rep.AnalysisType = typ
		// 幂等键 (run_id, analysis_type, params_hash, input_hash, seed, metrics_version)：
		// reportFixture 已按 id 生成不同 run_id，跨类型不会撞键。
		if err := pg.PutReport(ctx, rep); err != nil {
			t.Errorf("PutReport(%s): %v", typ, err)
		}
	}
}

// TestPGAnalysisTypeCheckIsValidated 钉住迁移链的「收敛」这一步。
//
// 背景（ANA-MIGRATION-REPLAY-ORDER，2026-12-08）：三条 `analysis_type` 快照都是
// `ADD ... NOT VALID`（为了能在非空库上重放），存量行的校验只由末尾那条
// `VALIDATE CONSTRAINT` 完成。若这条被删掉或被挪到 ADD 之前，约束会停在
// **未验证**状态：新写入照样被拦，但「库里已存在的不合法行」永远不会被发现。
// 重放幂等用例看不见这一点（它的指纹只含行数 / 索引 / 列，不含约束校验状态），
// 所以必须单独钉：删掉 VALIDATE 时本用例红。
func TestPGAnalysisTypeCheckIsValidated(t *testing.T) {
	if os.Getenv("ANALYTICS_TEST_DSN") == "" {
		t.Skip("ANALYTICS_TEST_DSN is not set; skipping PostgreSQL store test")
	}
	pg := openTestPG(t)
	ctx := context.Background()

	var validated bool
	err := pg.pool.QueryRow(ctx,
		`SELECT convalidated FROM pg_constraint
		  WHERE conname = 'reports_analysis_type_check'
		    AND conrelid = 'analysis.reports'::regclass`).Scan(&validated)
	if err != nil {
		t.Fatalf("query pg_constraint（约束不存在或查询失败）: %v", err)
	}
	if !validated {
		t.Fatal("reports_analysis_type_check 停在 NOT VALID：迁移链末尾的 VALIDATE CONSTRAINT 没跑到，" +
			"存量行从未被校验（NOT VALID 只挡新写入）")
	}
}
