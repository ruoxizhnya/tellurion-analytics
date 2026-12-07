package analysis

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

// openTestPG 连接真库并跑迁移；未设置 ANALYTICS_TEST_DSN 时跳过。
//
// CI 默认没有 PG，所以这些用例是 opt-in；本地 / 部署验证用：
//
//	ANALYTICS_TEST_DSN='postgres://postgres:postgres@127.0.0.1:5432/tellurion_analytics_test?sslmode=disable' \
//	  go test ./internal/analysis -run PG -count=1 -v
//
// 用例不 TRUNCATE：与 httpapi 包的真库 E2E 并行跑时不能互相清表；所有身份
// 都带本次进程的时间戳后缀，重复运行只增行、不撞键。
func openTestPG(t *testing.T) *PG {
	t.Helper()
	dsn := os.Getenv("ANALYTICS_TEST_DSN")
	if dsn == "" {
		t.Skip("ANALYTICS_TEST_DSN is not set; skipping PostgreSQL store test")
	}
	ctx := context.Background()
	pg, err := OpenPG(ctx, dsn)
	if err != nil {
		t.Fatalf("OpenPG: %v", err)
	}
	t.Cleanup(pg.Close)
	if err := pg.Migrate(ctx); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return pg
}

var (
	pgNow    = time.Date(2026, 10, 24, 9, 0, 0, 0, time.UTC)
	pgSuffix = strconv.FormatInt(time.Now().UnixNano(), 10)
)

func pgID(prefix string) string { return prefix + "-" + pgSuffix }

func reportFixture(id string, status ReportStatus, body string, seed *int64) Report {
	rep := Report{
		ReportID:       id,
		RunID:          "run-" + id,
		AnalysisType:   TypeMetrics,
		Status:         status,
		MetricsVersion: MetricsVersion,
		ParamsHash:     strings.Repeat("p", 64),
		InputHash:      strings.Repeat("i", 64),
		Seed:           seed,
		CreatedAt:      pgNow,
		UpdatedAt:      pgNow,
	}
	if body != "" {
		rep.Body = json.RawMessage(body)
	}
	return rep
}

func TestPGMigrateIdempotent(t *testing.T) {
	pg := openTestPG(t)
	ctx := context.Background()
	if err := pg.Migrate(ctx); err != nil {
		t.Fatalf("second Migrate: %v", err)
	}
	var exists bool
	if err := pg.pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM pg_trigger WHERE tgname = 'reports_completed_immutable')`).
		Scan(&exists); err != nil {
		t.Fatalf("query trigger: %v", err)
	}
	if !exists {
		t.Fatal("reports_completed_immutable trigger is missing after migration")
	}
}

func TestPGReportLifecycle(t *testing.T) {
	pg := openTestPG(t)
	ctx := context.Background()

	completedID := pgID("r-completed")
	completed := reportFixture(completedID, ReportCompleted, `{"metrics_version":"v1"}`, nil)
	if err := pg.PutReport(ctx, completed); err != nil {
		t.Fatalf("PutReport(completed): %v", err)
	}
	got, err := pg.GetReport(ctx, completedID)
	if err != nil {
		t.Fatalf("GetReport: %v", err)
	}
	if got.Status != ReportCompleted || string(got.Body) == "" || got.ParamsHash != completed.ParamsHash {
		t.Fatalf("unexpected report: %+v", got)
	}

	// 同键同内容 = no-op；同键异内容 = fail-loud。
	if err := pg.PutReport(ctx, completed); err != nil {
		t.Fatalf("PutReport replay: %v", err)
	}
	conflict := completed
	conflict.Body = json.RawMessage(`{"metrics_version":"v2"}`)
	if err := pg.PutReport(ctx, conflict); !errors.Is(err, ErrReportConflict) {
		t.Fatalf("want ErrReportConflict, got %v", err)
	}

	// pending → completed 是合法的状态推进（异步 job 路径）。
	pendingID := pgID("r-pending")
	pending := reportFixture(pendingID, ReportPending, "", nil)
	if err := pg.PutReport(ctx, pending); err != nil {
		t.Fatalf("PutReport(pending): %v", err)
	}
	pending.Status = ReportCompleted
	pending.Body = json.RawMessage(`{"n":1}`)
	pending.UpdatedAt = pgNow.Add(time.Minute)
	if err := pg.PutReport(ctx, pending); err != nil {
		t.Fatalf("PutReport(complete pending): %v", err)
	}
	got, err = pg.GetReport(ctx, pendingID)
	if err != nil || got.Status != ReportCompleted {
		t.Fatalf("pending→completed: %+v err=%v", got, err)
	}

	if _, err := pg.GetReport(ctx, "missing"); !errors.Is(err, ErrReportNotFound) {
		t.Fatalf("want ErrReportNotFound, got %v", err)
	}
}

func TestPGReportSeedRoundTrip(t *testing.T) {
	pg := openTestPG(t)
	ctx := context.Background()

	seed := int64(0) // 0 是合法显式种子（F6），必须与 NULL 区分。
	seedID := pgID("r-seed")
	rep := reportFixture(seedID, ReportCompleted, `{"seed":0}`, &seed)
	rep.AnalysisType = TypeMonteCarlo
	if err := pg.PutReport(ctx, rep); err != nil {
		t.Fatalf("PutReport: %v", err)
	}
	got, err := pg.GetReport(ctx, seedID)
	if err != nil {
		t.Fatalf("GetReport: %v", err)
	}
	if got.Seed == nil || *got.Seed != 0 {
		t.Fatalf("seed = %v, want explicit 0", got.Seed)
	}

	noSeedID := pgID("r-noseed")
	noSeed := reportFixture(noSeedID, ReportCompleted, `{"seed":null}`, nil)
	if err := pg.PutReport(ctx, noSeed); err != nil {
		t.Fatalf("PutReport(no seed): %v", err)
	}
	got, err = pg.GetReport(ctx, noSeedID)
	if err != nil {
		t.Fatalf("GetReport(no seed): %v", err)
	}
	if got.Seed != nil {
		t.Fatalf("seed = %v, want nil", got.Seed)
	}
}

func TestPGCompletedReportIsImmutableInDB(t *testing.T) {
	pg := openTestPG(t)
	ctx := context.Background()

	rep := reportFixture(pgID("r-immutable"), ReportCompleted, `{"v":1}`, nil)
	if err := pg.PutReport(ctx, rep); err != nil {
		t.Fatalf("PutReport: %v", err)
	}
	// 绕过应用层直接改库：触发器必须拒绝。
	_, err := pg.pool.Exec(ctx,
		`UPDATE analysis.reports SET body = '{"v":2}'::jsonb WHERE report_id = $1`, rep.ReportID)
	if err == nil {
		t.Fatal("direct UPDATE of a completed report was accepted; immutability trigger is missing")
	}
	if !strings.Contains(err.Error(), "immutable") {
		t.Fatalf("unexpected trigger error: %v", err)
	}
}

func TestPGBenchmarks(t *testing.T) {
	pg := openTestPG(t)
	ctx := context.Background()

	code := pgID("000300.SH")
	older := BenchmarkRef{
		Code: code, AdjustmentBasis: "qfq", DatasetHash: "ds-old",
		Source: "test", RegisteredAt: pgNow,
	}
	newer := older
	newer.DatasetHash = "ds-new"
	newer.RegisteredAt = pgNow.Add(time.Hour)

	if err := pg.RegisterBenchmark(ctx, older); err != nil {
		t.Fatalf("RegisterBenchmark(older): %v", err)
	}
	if err := pg.RegisterBenchmark(ctx, older); err != nil {
		t.Fatalf("RegisterBenchmark replay: %v", err)
	}
	if err := pg.RegisterBenchmark(ctx, newer); err != nil {
		t.Fatalf("RegisterBenchmark(newer): %v", err)
	}

	latest, err := pg.LatestBenchmark(ctx, code)
	if err != nil {
		t.Fatalf("LatestBenchmark: %v", err)
	}
	if latest.DatasetHash != "ds-new" {
		t.Fatalf("latest = %s, want ds-new", latest.DatasetHash)
	}
	if _, err := pg.LatestBenchmark(ctx, pgID("missing")); !errors.Is(err, ErrBenchmarkNotRegistered) {
		t.Fatalf("want ErrBenchmarkNotRegistered, got %v", err)
	}
}

func TestPGAttributionAndMonteCarlo(t *testing.T) {
	pg := openTestPG(t)
	ctx := context.Background()

	attrID := pgID("r-attr")
	if err := pg.PutReport(ctx, reportFixture(attrID, ReportCompleted, `{"method":"factor"}`, nil)); err != nil {
		t.Fatalf("PutReport(attr): %v", err)
	}
	attr := AttributionRecord{
		ReportID:      attrID,
		Method:        "factor",
		Contributions: json.RawMessage(`[{"name":"value","contribution":0.08}]`),
		Residual:      0.02,
		InputHash:     strings.Repeat("i", 64),
		CreatedAt:     pgNow,
	}
	if err := pg.PutAttribution(ctx, attr); err != nil {
		t.Fatalf("PutAttribution: %v", err)
	}
	if err := pg.PutAttribution(ctx, attr); err != nil {
		t.Fatalf("PutAttribution replay: %v", err)
	}
	changed := attr
	changed.Residual = 0.03
	if err := pg.PutAttribution(ctx, changed); !errors.Is(err, ErrReportConflict) {
		t.Fatalf("want ErrReportConflict, got %v", err)
	}

	seed := int64(42)
	mcID := pgID("r-mc")
	mcReport := reportFixture(mcID, ReportCompleted, `{"n":10}`, &seed)
	mcReport.AnalysisType = TypeMonteCarlo
	if err := pg.PutReport(ctx, mcReport); err != nil {
		t.Fatalf("PutReport(mc): %v", err)
	}
	mc := MonteCarloRecord{
		ReportID:  mcID,
		Seed:      seed,
		N:         10,
		Method:    MethodBootstrap,
		InputHash: strings.Repeat("i", 64),
		Summary:   json.RawMessage(`{"mean":0.1}`),
		CreatedAt: pgNow,
	}
	if err := pg.PutMonteCarlo(ctx, mc); err != nil {
		t.Fatalf("PutMonteCarlo: %v", err)
	}
	if err := pg.PutMonteCarlo(ctx, mc); err != nil {
		t.Fatalf("PutMonteCarlo replay: %v", err)
	}
	changedMC := mc
	changedMC.Seed = 43
	if err := pg.PutMonteCarlo(ctx, changedMC); !errors.Is(err, ErrReportConflict) {
		t.Fatalf("want ErrReportConflict, got %v", err)
	}
}

func TestPGSensitivityBackfill(t *testing.T) {
	pg := openTestPG(t)
	ctx := context.Background()

	id := pgID("r-sens")
	rep := reportFixture(id, ReportPending, "", nil)
	rep.AnalysisType = TypeSensitivity
	if err := pg.PutReport(ctx, rep); err != nil {
		t.Fatalf("PutReport: %v", err)
	}

	rec := SensitivityRecord{
		ReportID:    id,
		RunID:       rep.RunID,
		Grid:        json.RawMessage(`[{"name":"a","values":[1,2]}]`),
		ParentJobID: "parent-1",
		CreatedAt:   pgNow,
	}
	if err := pg.PutSensitivity(ctx, rec); err != nil {
		t.Fatalf("PutSensitivity: %v", err)
	}
	if err := pg.PutSensitivity(ctx, rec); err != nil {
		t.Fatalf("PutSensitivity replay: %v", err)
	}
	stored, err := pg.GetSensitivity(ctx, id)
	if err != nil {
		t.Fatalf("GetSensitivity: %v", err)
	}
	if stored.ParentJobID != "parent-1" || len(stored.Points) != 0 {
		t.Fatalf("stored = %+v", stored)
	}

	filled := rec
	filled.Points = json.RawMessage(`[{"params":{"a":1},"run_id":"child-1","status":"completed"}]`)
	if err := pg.PutSensitivity(ctx, filled); err != nil {
		t.Fatalf("backfill: %v", err)
	}
	if err := pg.PutSensitivity(ctx, filled); err != nil {
		t.Fatalf("backfill replay: %v", err)
	}
	stored, err = pg.GetSensitivity(ctx, id)
	if err != nil {
		t.Fatalf("GetSensitivity: %v", err)
	}
	if !strings.Contains(string(stored.Points), "child-1") {
		t.Fatalf("points = %s", stored.Points)
	}

	changed := filled
	changed.Points = json.RawMessage(`[{"params":{"a":2},"run_id":"child-2","status":"completed"}]`)
	if err := pg.PutSensitivity(ctx, changed); !errors.Is(err, ErrReportConflict) {
		t.Fatalf("want ErrReportConflict on points rewrite, got %v", err)
	}
}

// TestRestartRead 是 V3.0 M0-01 的 PG 迁移 / 重启读腿：登记 → 关闭连接池 →
// 重开（模拟进程重启）→ 迁移幂等重放 → 读回 canonical 与 hash 逐字节一致。
func TestRestartRead(t *testing.T) {
	dsn := os.Getenv("ANALYTICS_TEST_DSN")
	if dsn == "" {
		t.Skip("ANALYTICS_TEST_DSN is not set; skipping PostgreSQL restart read test")
	}
	ctx := context.Background()

	first, err := OpenPG(ctx, dsn)
	if err != nil {
		t.Fatalf("OpenPG(first): %v", err)
	}
	if err := first.Migrate(ctx); err != nil {
		first.Close()
		t.Fatalf("Migrate(first): %v", err)
	}
	spec := labelSpecFixture(t)
	spec.LabelID = "label-restart-" + pgSuffix
	if len(spec.LabelID) > 64 {
		spec.LabelID = spec.LabelID[:64]
	}
	hash, err := spec.ComputeHash()
	if err != nil {
		first.Close()
		t.Fatalf("ComputeHash: %v", err)
	}
	spec.ContentHash = hash
	rec, err := spec.ToRecord(time.Now())
	if err != nil {
		first.Close()
		t.Fatalf("ToRecord: %v", err)
	}
	if err := first.RegisterLabelSpec(ctx, rec); err != nil {
		first.Close()
		t.Fatalf("RegisterLabelSpec: %v", err)
	}
	first.Close()

	second, err := OpenPG(ctx, dsn)
	if err != nil {
		t.Fatalf("OpenPG(second): %v", err)
	}
	defer second.Close()
	if err := second.Migrate(ctx); err != nil {
		t.Fatalf("Migrate(second): %v", err)
	}

	got, err := second.GetLabelSpec(ctx, rec.LabelID, rec.Version)
	if err != nil {
		t.Fatalf("GetLabelSpec after restart: %v", err)
	}
	if got.ContentHash != rec.ContentHash {
		t.Fatalf("content_hash drifted across restart: %q -> %q", rec.ContentHash, got.ContentHash)
	}
	if got.Canonical != rec.Canonical {
		t.Fatalf("canonical TEXT drifted across restart:\n got %s\nwant %s", got.Canonical, rec.Canonical)
	}
	readBack, err := got.Spec()
	if err != nil {
		t.Fatalf("Spec(): %v", err)
	}
	if err := readBack.Validate(); err != nil {
		t.Fatalf("read-back spec no longer validates after restart: %v", err)
	}
}

// TestPGLabelSpecImmutable 钉住「只插不改」：同键异 hash 在 PG 上也必须是
// ErrLabelSpecConflict，而不是静默覆盖或 500。
func TestPGLabelSpecImmutable(t *testing.T) {
	pg := openTestPG(t)
	ctx := context.Background()
	spec := labelSpecFixture(t)
	spec.LabelID = "label-immutable-" + pgSuffix
	hash, err := spec.ComputeHash()
	if err != nil {
		t.Fatalf("ComputeHash: %v", err)
	}
	spec.ContentHash = hash
	rec, err := spec.ToRecord(time.Now())
	if err != nil {
		t.Fatalf("ToRecord: %v", err)
	}
	if err := pg.RegisterLabelSpec(ctx, rec); err != nil {
		t.Fatalf("RegisterLabelSpec: %v", err)
	}
	// 同键同内容 = 幂等 no-op。
	if err := pg.RegisterLabelSpec(ctx, rec); err != nil {
		t.Fatalf("idempotent re-register must be no-op: %v", err)
	}
	changed := spec
	changed.HoldingHorizonDays = 20
	hash, err = changed.ComputeHash()
	if err != nil {
		t.Fatalf("ComputeHash: %v", err)
	}
	changed.ContentHash = hash
	changedRec, err := changed.ToRecord(time.Now())
	if err != nil {
		t.Fatalf("ToRecord(changed): %v", err)
	}
	if err := pg.RegisterLabelSpec(ctx, changedRec); !errors.Is(err, ErrLabelSpecConflict) {
		t.Fatalf("changed content under same version must conflict in PG, got %v", err)
	}
	// 库里留下的仍是原 hash。
	stored, err := pg.GetLabelSpec(ctx, rec.LabelID, rec.Version)
	if err != nil {
		t.Fatalf("GetLabelSpec: %v", err)
	}
	if stored.ContentHash != rec.ContentHash {
		t.Fatalf("row was overwritten: %q != %q", stored.ContentHash, rec.ContentHash)
	}
	// 版本 CHECK 兜底：绕过 Go 侧直接插 v2 必须被库拒（存在性即可证约束已建）。
	var exists bool
	if err := pg.pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'label_specs_version_check')`).
		Scan(&exists); err != nil {
		t.Fatalf("query constraint: %v", err)
	}
	if !exists {
		t.Fatal("label_specs version CHECK constraint is missing after migration")
	}
}
