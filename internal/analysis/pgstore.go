package analysis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PG 是 analysis.* 的 PostgreSQL 实现（本仓是该 schema 的唯一写者）。
//
// 语义与 Memory 对齐：completed 是终态，同键同内容 = no-op，同键不同内容 =
// ErrReportConflict。除 Go 侧判断外，数据库还有 reports_completed_immutable
// 触发器兜底（见 ddl.go）——绕过本实现的直接 UPDATE 也会被拒。
type PG struct {
	pool *pgxpool.Pool
}

var _ Store = (*PG)(nil)

// OpenPG 建立连接池并做一次 Ping（fail-fast：连不上就不启动）。
func OpenPG(ctx context.Context, dsn string) (*PG, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("analysis: parse postgres dsn: %w", err)
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("analysis: create postgres pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("analysis: ping postgres: %w", err)
	}
	return &PG{pool: pool}, nil
}

// Close 释放连接池。
func (p *PG) Close() { p.pool.Close() }

// Migrate 按序执行 Migrations()（单事务、幂等、无版本表）。
//
// 与 core / risk 同一取向：每条语句必须能在空库上一次跑完，也可重入；
// 已合并的语句不改，修错靠新增一条（docs/db-schema.md §4）。
func (p *PG) Migrate(ctx context.Context) error {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("analysis: begin migration: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	// 多实例同时启动时串行化迁移（会话级事务锁随事务提交释放）。
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, "tellurion.analysis.migrate"); err != nil {
		return fmt.Errorf("analysis: acquire migration lock: %w", err)
	}
	for i, stmt := range Migrations() {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return fmt.Errorf("analysis: migration %d: %w", i+1, err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("analysis: commit migration: %w", err)
	}
	return nil
}

// Ready 校验持久层就绪：池可连 + analysis.* 五张表已迁移（/readyz 的存储腿）。
//
// 只查存在性不查数据：/readyz 回答「能不能出报告」，不承担数据质量判定。
func (p *PG) Ready(ctx context.Context) error {
	if err := p.pool.Ping(ctx); err != nil {
		return fmt.Errorf("analysis: ping postgres: %w", err)
	}
	for _, table := range []string{"reports", "benchmarks", "sensitivity_runs", "mc_runs", "attribution", "label_specs"} {
		var name *string
		if err := p.pool.QueryRow(ctx, `SELECT to_regclass($1)::text`, "analysis."+table).Scan(&name); err != nil {
			return fmt.Errorf("analysis: check table analysis.%s: %w", table, err)
		}
		if name == nil {
			return fmt.Errorf("analysis: table analysis.%s is missing (migrations not applied)", table)
		}
	}
	return nil
}

const reportColumns = `report_id, run_id, analysis_type, status, metrics_version,
	rtrim(params_hash), rtrim(input_hash), seed, body, error, created_at, updated_at`

// GetReport 读一行报告（body 原样返回）。
func (p *PG) GetReport(ctx context.Context, reportID string) (Report, error) {
	var (
		rep    Report
		typ    string
		status string
		seed   pgtype.Int8
		body   []byte
	)
	err := p.pool.QueryRow(ctx,
		`SELECT `+reportColumns+` FROM analysis.reports WHERE report_id = $1`, reportID).
		Scan(&rep.ReportID, &rep.RunID, &typ, &status, &rep.MetricsVersion,
			&rep.ParamsHash, &rep.InputHash, &seed, &body, &rep.Error,
			&rep.CreatedAt, &rep.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Report{}, ErrReportNotFound
	}
	if err != nil {
		return Report{}, fmt.Errorf("analysis: get report %s: %w", reportID, err)
	}
	rep.AnalysisType = AnalysisType(typ)
	rep.Status = ReportStatus(status)
	if len(body) > 0 {
		rep.Body = json.RawMessage(body)
	}
	if seed.Valid {
		v := seed.Int64
		rep.Seed = &v
	}
	return rep.Clone(), nil
}

// PutReport 写入 / 推进报告状态。
//
// 已存在且 completed：只允许同键同内容（no-op），否则 ErrReportConflict。
// 已存在但未完成：允许推进到 completed / failed（异步 job 的正常路径）。
func (p *PG) PutReport(ctx context.Context, report Report) error {
	for attempt := 0; attempt < 3; attempt++ {
		done, err := p.tryInsertReport(ctx, report)
		if err != nil {
			return err
		}
		if done {
			return nil
		}
		done, err = p.updateReportIfNotCompleted(ctx, report)
		if err != nil {
			return err
		}
		if done {
			return nil
		}
	}
	return fmt.Errorf("analysis: put report %s: concurrent delete", report.ReportID)
}

// tryInsertReport 插入新行；主键冲突返回 (false, nil)。
func (p *PG) tryInsertReport(ctx context.Context, report Report) (bool, error) {
	tag, err := p.pool.Exec(ctx,
		`INSERT INTO analysis.reports
			(report_id, run_id, analysis_type, status, metrics_version,
			 params_hash, input_hash, seed, body, error, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9::jsonb, $10, $11, $12)
		 ON CONFLICT (report_id) DO NOTHING`,
		report.ReportID, report.RunID, string(report.AnalysisType), string(report.Status),
		report.MetricsVersion, report.ParamsHash, report.InputHash, report.Seed,
		jsonParam(report.Body), report.Error, report.CreatedAt, report.UpdatedAt)
	if err != nil {
		return false, fmt.Errorf("analysis: insert report %s: %w", report.ReportID, err)
	}
	return tag.RowsAffected() == 1, nil
}

// updateReportIfNotCompleted 在行存在且未完成时推进状态；completed 行按
// 「同内容 no-op / 异内容冲突」处理。返回 false 表示行已不存在（调用方重试）。
func (p *PG) updateReportIfNotCompleted(ctx context.Context, report Report) (bool, error) {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("analysis: begin put report %s: %w", report.ReportID, err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var (
		status string
		same   bool
	)
	err = tx.QueryRow(ctx,
		`SELECT status,
		        (status = $2 AND body IS NOT DISTINCT FROM $3::jsonb)
		   FROM analysis.reports
		  WHERE report_id = $1
		  FOR UPDATE`,
		report.ReportID, string(report.Status), jsonParam(report.Body)).
		Scan(&status, &same)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("analysis: lock report %s: %w", report.ReportID, err)
	}
	if status == string(ReportCompleted) {
		if !same {
			return false, ErrReportConflict
		}
		return true, tx.Commit(ctx)
	}
	if _, err := tx.Exec(ctx,
		`UPDATE analysis.reports
		    SET status = $2, body = $3::jsonb, error = $4, updated_at = $5
		  WHERE report_id = $1`,
		report.ReportID, string(report.Status), jsonParam(report.Body),
		report.Error, report.UpdatedAt); err != nil {
		return false, fmt.Errorf("analysis: update report %s: %w", report.ReportID, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("analysis: commit report %s: %w", report.ReportID, err)
	}
	return true, nil
}

// RegisterBenchmark 登记基准引用。同键重复登记是 no-op（不覆盖 registered_at）。
func (p *PG) RegisterBenchmark(ctx context.Context, ref BenchmarkRef) error {
	_, err := p.pool.Exec(ctx,
		`INSERT INTO analysis.benchmarks (code, adjustment_basis, dataset_hash, source, registered_at)
		 VALUES ($1, $2, $3, $4, $5)
		 ON CONFLICT (code, adjustment_basis, dataset_hash) DO NOTHING`,
		ref.Code, ref.AdjustmentBasis, ref.DatasetHash, ref.Source, ref.RegisteredAt)
	if err != nil {
		return fmt.Errorf("analysis: register benchmark %s: %w", ref.Code, err)
	}
	return nil
}

// LatestBenchmark 按 code 取「当前」登记：registered_at 最新；同刻按 dataset_hash 定序。
func (p *PG) LatestBenchmark(ctx context.Context, code string) (BenchmarkRef, error) {
	var ref BenchmarkRef
	err := p.pool.QueryRow(ctx,
		`SELECT code, rtrim(adjustment_basis), rtrim(dataset_hash), source, registered_at
		   FROM analysis.benchmarks
		  WHERE code = $1
		  ORDER BY registered_at DESC, dataset_hash DESC
		  LIMIT 1`, code).
		Scan(&ref.Code, &ref.AdjustmentBasis, &ref.DatasetHash, &ref.Source, &ref.RegisteredAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return BenchmarkRef{}, ErrBenchmarkNotRegistered
	}
	if err != nil {
		return BenchmarkRef{}, fmt.Errorf("analysis: latest benchmark %s: %w", code, err)
	}
	return ref, nil
}

// PutAttribution 落归因记录（residual 必须落库）。同键异内容 ⇒ ErrReportConflict。
func (p *PG) PutAttribution(ctx context.Context, rec AttributionRecord) error {
	tag, err := p.pool.Exec(ctx,
		`INSERT INTO analysis.attribution
			(report_id, method, contributions, residual, input_hash, created_at)
		 VALUES ($1, $2, $3::jsonb, $4, $5, $6)
		 ON CONFLICT (report_id) DO NOTHING`,
		rec.ReportID, rec.Method, jsonParam(rec.Contributions), rec.Residual,
		rec.InputHash, rec.CreatedAt)
	if err != nil {
		return fmt.Errorf("analysis: insert attribution %s: %w", rec.ReportID, err)
	}
	if tag.RowsAffected() == 1 {
		return nil
	}
	var same bool
	if err := p.pool.QueryRow(ctx,
		`SELECT (contributions = $2::jsonb AND residual = $3)
		   FROM analysis.attribution WHERE report_id = $1`,
		rec.ReportID, jsonParam(rec.Contributions), rec.Residual).Scan(&same); err != nil {
		return fmt.Errorf("analysis: compare attribution %s: %w", rec.ReportID, err)
	}
	if !same {
		return ErrReportConflict
	}
	return nil
}

// PutMonteCarlo 落蒙特卡洛批次（seed 必填）。同键异内容 ⇒ ErrReportConflict。
func (p *PG) PutMonteCarlo(ctx context.Context, rec MonteCarloRecord) error {
	tag, err := p.pool.Exec(ctx,
		`INSERT INTO analysis.mc_runs
			(report_id, seed, n, method, input_hash, summary, created_at)
		 VALUES ($1, $2, $3, $4, $5, $6::jsonb, $7)
		 ON CONFLICT (report_id) DO NOTHING`,
		rec.ReportID, rec.Seed, rec.N, rec.Method, rec.InputHash,
		jsonParam(rec.Summary), rec.CreatedAt)
	if err != nil {
		return fmt.Errorf("analysis: insert mc run %s: %w", rec.ReportID, err)
	}
	if tag.RowsAffected() == 1 {
		return nil
	}
	var same bool
	if err := p.pool.QueryRow(ctx,
		`SELECT (seed = $2 AND n = $3 AND method = $4)
		   FROM analysis.mc_runs WHERE report_id = $1`,
		rec.ReportID, rec.Seed, rec.N, rec.Method).Scan(&same); err != nil {
		return fmt.Errorf("analysis: compare mc run %s: %w", rec.ReportID, err)
	}
	if !same {
		return ErrReportConflict
	}
	return nil
}

// jsonParam 把 JSON 交给 `$n::jsonb` 落库：空体是 NULL（DDL 的 CHECK 依赖它）。
func jsonParam(raw json.RawMessage) any {
	if len(raw) == 0 {
		return nil
	}
	return string(raw)
}

// PutSensitivity 落敏感性网格行：points 只能从「空」写满一次，之后不可变。
func (p *PG) PutSensitivity(ctx context.Context, rec SensitivityRecord) error {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("analysis: begin put sensitivity %s: %w", rec.ReportID, err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tag, err := tx.Exec(ctx,
		`INSERT INTO analysis.sensitivity_runs
			(report_id, run_id, grid, points, parent_job_id, created_at)
		 VALUES ($1, $2, $3::jsonb, $4::jsonb, $5, $6)
		 ON CONFLICT (report_id) DO NOTHING`,
		rec.ReportID, rec.RunID, jsonParam(rec.Grid), jsonParam(rec.Points),
		rec.ParentJobID, rec.CreatedAt)
	if err != nil {
		return fmt.Errorf("analysis: insert sensitivity %s: %w", rec.ReportID, err)
	}
	if tag.RowsAffected() == 1 {
		return tx.Commit(ctx)
	}

	var (
		runID     string
		sameGrid  bool
		pointsNil bool
		samePts   bool
		parentID  string
	)
	err = tx.QueryRow(ctx,
		`SELECT run_id, (grid = $2::jsonb), (points IS NULL),
		        (points IS NOT DISTINCT FROM $3::jsonb), parent_job_id
		   FROM analysis.sensitivity_runs
		  WHERE report_id = $1
		  FOR UPDATE`,
		rec.ReportID, jsonParam(rec.Grid), jsonParam(rec.Points)).
		Scan(&runID, &sameGrid, &pointsNil, &samePts, &parentID)
	if err != nil {
		return fmt.Errorf("analysis: lock sensitivity %s: %w", rec.ReportID, err)
	}
	if runID != rec.RunID || !sameGrid {
		return ErrReportConflict
	}
	if len(rec.Points) == 0 {
		// 只允许同一父作业的重放；换父作业说明计划身份变了。
		if parentID != rec.ParentJobID {
			return ErrReportConflict
		}
		return tx.Commit(ctx)
	}
	if !pointsNil {
		if !samePts || parentID != rec.ParentJobID {
			return ErrReportConflict
		}
		return tx.Commit(ctx)
	}
	if _, err := tx.Exec(ctx,
		`UPDATE analysis.sensitivity_runs
		    SET points = $2::jsonb, parent_job_id = $3
		  WHERE report_id = $1`,
		rec.ReportID, jsonParam(rec.Points), rec.ParentJobID); err != nil {
		return fmt.Errorf("analysis: backfill sensitivity %s: %w", rec.ReportID, err)
	}
	return tx.Commit(ctx)
}

// GetSensitivity 读网格行。
func (p *PG) GetSensitivity(ctx context.Context, reportID string) (SensitivityRecord, error) {
	var (
		rec  SensitivityRecord
		grid []byte
		pts  []byte
	)
	err := p.pool.QueryRow(ctx,
		`SELECT report_id, run_id, grid, points, parent_job_id, created_at
		   FROM analysis.sensitivity_runs WHERE report_id = $1`, reportID).
		Scan(&rec.ReportID, &rec.RunID, &grid, &pts, &rec.ParentJobID, &rec.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return SensitivityRecord{}, ErrReportNotFound
	}
	if err != nil {
		return SensitivityRecord{}, fmt.Errorf("analysis: get sensitivity %s: %w", reportID, err)
	}
	if len(grid) > 0 {
		rec.Grid = json.RawMessage(grid)
	}
	if len(pts) > 0 {
		rec.Points = json.RawMessage(pts)
	}
	return rec, nil
}

const labelSpecColumns = `label_id, version, rtrim(content_hash), canonical,
	label_type, return_definition_ref, metric_caliber_ref, created_at`

// RegisterLabelSpec 登记不可变版本（M0-01）。
//
// 只插不改：`ON CONFLICT DO NOTHING` 后回读既有行——同 hash = no-op，异 hash =
// ErrLabelSpecConflict。读回而不是信「没插进去就是一样」：唯一键里还有 content_hash
// 以外的冲突可能，必须按 hash 判同一版本是否同内容。
func (p *PG) RegisterLabelSpec(ctx context.Context, rec LabelSpecRecord) error {
	tag, err := p.pool.Exec(ctx,
		`INSERT INTO analysis.label_specs
			(label_id, version, content_hash, canonical, label_type,
			 return_definition_ref, metric_caliber_ref, created_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		 ON CONFLICT (label_id, version) DO NOTHING`,
		rec.LabelID, rec.Version, rec.ContentHash, rec.Canonical, rec.LabelType,
		rec.ReturnDefinitionRef, rec.MetricCaliberRef, rec.CreatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			// content_hash 唯一约束（或并发同键）：按 hash 判「是不是同一份内容」。
			if existing, getErr := p.GetLabelSpec(ctx, rec.LabelID, rec.Version); getErr == nil {
				if existing.ContentHash == rec.ContentHash {
					return nil
				}
				return fmt.Errorf("%w: %s/%s already registered as %s",
					ErrLabelSpecConflict, rec.LabelID, rec.Version, existing.ContentHash)
			}
			return fmt.Errorf("%w: content_hash %s is already registered under another label_id/version",
				ErrLabelSpecConflict, rec.ContentHash)
		}
		return fmt.Errorf("analysis: register label spec %s/%s: %w", rec.LabelID, rec.Version, err)
	}
	if tag.RowsAffected() > 0 {
		return nil
	}
	existing, err := p.GetLabelSpec(ctx, rec.LabelID, rec.Version)
	if err != nil {
		return err
	}
	if existing.ContentHash != rec.ContentHash {
		return fmt.Errorf("%w: %s/%s already registered as %s",
			ErrLabelSpecConflict, rec.LabelID, rec.Version, existing.ContentHash)
	}
	return nil
}

// GetLabelSpec 读回已登记版本（canonical 原样返回，不做二次解析）。
func (p *PG) GetLabelSpec(ctx context.Context, labelID, version string) (LabelSpecRecord, error) {
	var rec LabelSpecRecord
	err := p.pool.QueryRow(ctx,
		`SELECT `+labelSpecColumns+`
		   FROM analysis.label_specs WHERE label_id = $1 AND version = $2`, labelID, version).
		Scan(&rec.LabelID, &rec.Version, &rec.ContentHash, &rec.Canonical,
			&rec.LabelType, &rec.ReturnDefinitionRef, &rec.MetricCaliberRef, &rec.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return LabelSpecRecord{}, ErrLabelSpecNotFound
	}
	if err != nil {
		return LabelSpecRecord{}, fmt.Errorf("analysis: get label spec %s/%s: %w", labelID, version, err)
	}
	return rec, nil
}
