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
