package analysis

// migrationStatements 是本仓 DDL 的唯一真相（取向 ①：Go 数组 + 启动时按序执行、
// 幂等、无版本表，与 core / risk 一致）。
//
// 每条都必须能在空库上一次跑完，且可重入。执行入口是 PG.Migrate（由
// cmd/analyticsservice 在启动时调用）；Memory Store 只用于测试与无库本地装配。
// 结构变更必须同步 docs/db-schema.md，结构级变更还要立 ADR。
//
// 注意：reports 的唯一键用 PG15+ 的 NULLS NOT DISTINCT —— 默认唯一约束不拦
// NULL 重复，seed 为 NULL 的非 MC 报告会重复落行。
var migrationStatements = []string{
	`CREATE SCHEMA IF NOT EXISTS analysis`,

	`CREATE TABLE IF NOT EXISTS analysis.reports (
		report_id       TEXT PRIMARY KEY,
		run_id          TEXT NOT NULL,
		analysis_type   TEXT NOT NULL CHECK (analysis_type IN
			('metrics','benchmark','attribution','sensitivity','montecarlo','correlation')),
		status          TEXT NOT NULL CHECK (status IN ('pending','running','completed','failed')),
		metrics_version TEXT NOT NULL,
		params_hash     CHAR(64) NOT NULL,
		input_hash      CHAR(64) NOT NULL,
		seed            BIGINT,
		body            JSONB,
		error           TEXT NOT NULL DEFAULT '',
		created_at      TIMESTAMPTZ NOT NULL,
		updated_at      TIMESTAMPTZ NOT NULL,
		UNIQUE NULLS NOT DISTINCT (run_id, analysis_type, params_hash, input_hash, seed, metrics_version),
		CHECK ((status = 'completed') = (body IS NOT NULL)),
		CHECK (status <> 'failed' OR error <> '')
	)`,

	`CREATE TABLE IF NOT EXISTS analysis.benchmarks (
		code             TEXT NOT NULL,
		adjustment_basis TEXT NOT NULL,
		dataset_hash     CHAR(64) NOT NULL,
		source           TEXT NOT NULL DEFAULT '',
		registered_at    TIMESTAMPTZ NOT NULL,
		PRIMARY KEY (code, adjustment_basis, dataset_hash)
	)`,

	`CREATE TABLE IF NOT EXISTS analysis.sensitivity_runs (
		report_id  TEXT PRIMARY KEY REFERENCES analysis.reports(report_id),
		run_id     TEXT NOT NULL,
		grid       JSONB NOT NULL,
		points     JSONB,
		created_at TIMESTAMPTZ NOT NULL
	)`,

	`CREATE TABLE IF NOT EXISTS analysis.mc_runs (
		report_id  TEXT PRIMARY KEY REFERENCES analysis.reports(report_id),
		seed       BIGINT NOT NULL,
		n          INTEGER NOT NULL CHECK (n > 0),
		method     TEXT NOT NULL CHECK (method IN ('bootstrap','shuffle')),
		input_hash CHAR(64) NOT NULL,
		summary    JSONB NOT NULL,
		created_at TIMESTAMPTZ NOT NULL
	)`,

	`CREATE TABLE IF NOT EXISTS analysis.attribution (
		report_id     TEXT PRIMARY KEY REFERENCES analysis.reports(report_id),
		method        TEXT NOT NULL CHECK (method IN ('brinson','factor')),
		contributions JSONB NOT NULL,
		residual      DOUBLE PRECISION NOT NULL,
		input_hash    CHAR(64) NOT NULL,
		created_at    TIMESTAMPTZ NOT NULL
	)`,

	`CREATE INDEX IF NOT EXISTS reports_run_type_idx
		ON analysis.reports (run_id, analysis_type)`,

	// completed 报告一旦落库即不可变：应用层（PG.PutReport）先判断并返回
	// ErrReportConflict；这条触发器是绕过应用层时的兜底（直接 UPDATE 也会被拒）。
	// 只前滚：改这段只能新增语句，不改上面已有语句。
	`CREATE OR REPLACE FUNCTION analysis.reports_completed_immutable()
		RETURNS trigger
		LANGUAGE plpgsql
		AS $fn$
		BEGIN
			IF OLD.status = 'completed' THEN
				RAISE EXCEPTION 'analysis.reports: completed report % is immutable', OLD.report_id
					USING ERRCODE = '55000';
			END IF;
			RETURN NEW;
		END
		$fn$`,

	`DROP TRIGGER IF EXISTS reports_completed_immutable ON analysis.reports`,

	`CREATE TRIGGER reports_completed_immutable
		BEFORE UPDATE ON analysis.reports
		FOR EACH ROW EXECUTE FUNCTION analysis.reports_completed_immutable()`,

	// 父作业指针（X5b，QT-44）：敏感性网格提交给 orchestration 后，本仓要靠它
	// 轮询汇总。用 ALTER 而不是改上面 CREATE TABLE 原文——迁移只前滚
	// （docs/db-schema.md §4）。
	`ALTER TABLE analysis.sensitivity_runs
		ADD COLUMN IF NOT EXISTS parent_job_id TEXT NOT NULL DEFAULT ''`,

	// WFA 报告出口（V-27.P3）：`analysis_type` 新增 `walkforward` 取值。
	// PG 不支持给已有 CHECK 「加一个值」，只能 DROP + ADD；约束名用 CREATE TABLE
	// 内联 CHECK 时 PG 自动生成的 `reports_analysis_type_check`，与原始那条指同一个
	// 约束（DROP IF EXISTS 让空库 / 老库都能跑）。
	//
	// **ADD ... NOT VALID（2026-12-08，ANA-MIGRATION-REPLAY-ORDER）**：这条与下面两条
	// 都是「当时的全词表」快照。DDL 链无版本表、每次启动全量重放，在**非空库**上重放
	// 到中间快照时，库里已有后来才加的类型行（如 `model_evaluation`），验证式 ADD 会
	// `check constraint ... is violated by some row` 直接失败。NOT VALID 只约束此后
	// 的写入、不校验存量行，让中间快照可以穿过已有数据；收敛由末尾那条
	// `VALIDATE CONSTRAINT` 一次性完成（对最终词表校验存量行）。
	`ALTER TABLE analysis.reports DROP CONSTRAINT IF EXISTS reports_analysis_type_check`,

	`ALTER TABLE analysis.reports ADD CONSTRAINT reports_analysis_type_check
		CHECK (analysis_type IN
			('metrics','benchmark','attribution','sensitivity','montecarlo','correlation','walkforward')) NOT VALID`,

	// V3.0 M0-01：LabelSpec 的 analytics owner 版本表（设计 §4.3 / §7.3）。
	// canonical 存 TEXT（不是 JSONB）：hash 覆盖的是**字节**，JSONB 会重排键、
	// 丢掉原始编码，读回就不是登记时的那份字节了。唯一键同时钉 version 与内容身份；
	// 无 UPDATE 端点的应用侧（RegisterLabelSpec）与这条唯一约束一起落实「只插不改」。
	`CREATE TABLE IF NOT EXISTS analysis.label_specs (
		label_id             TEXT NOT NULL,
		version              TEXT NOT NULL CHECK (version = 'v1'),
		content_hash         CHAR(64) NOT NULL,
		canonical            TEXT NOT NULL,
		label_type           TEXT NOT NULL CHECK (label_type = 'rule_strategy_evaluation'),
		return_definition_ref TEXT NOT NULL,
		metric_caliber_ref   TEXT NOT NULL,
		created_at           TIMESTAMPTZ NOT NULL,
		PRIMARY KEY (label_id, version),
		UNIQUE (content_hash)
	)`,

	// V3.0 M3 收口（P0-B）：`analysis_type` 词表对齐 `model.go` 的 `AnalysisType` 常量。
	// 此前生效的 CHECK（上方 V-27.P3 那条）只有 7 值，M2 的 `batch_event_diff` /
	// `investment_validation` / `technical_validation` 与 M3 的 `dual_run_diff` /
	// `actual_vs_expected` / `revalidation_trigger` 在真库落行都会被拒。DDL 是唯一
	// 真相，必须与常量同源。迁移只前滚：不改上方语句，新增 DROP+ADD 覆盖全词表。
	`ALTER TABLE analysis.reports DROP CONSTRAINT IF EXISTS reports_analysis_type_check`,

	`ALTER TABLE analysis.reports ADD CONSTRAINT reports_analysis_type_check
		CHECK (analysis_type IN
			('metrics','benchmark','attribution','sensitivity','montecarlo','correlation','walkforward',
			 'batch_event_diff','investment_validation','technical_validation',
			 'dual_run_diff','actual_vs_expected','revalidation_trigger')) NOT VALID`,

	// V3.0 M4 T5（`ANA-V3-M4-INCREMENT-REPORT`）：`analysis_type` 扩 `model_evaluation`
	// ——模型评估（扣费后增量 / 漂移 / 归因）内容寻址报告的报告类型（设计 §4.0 第 2 条：
	// 该值在本单扩，不混进 M3 三值）。迁移只前滚：不改上方语句，新增 DROP+ADD 覆盖全词表。
	// 护栏：`TestAnalysisTypeCheckCoversModelConstants`（进程内）+ `TestPGAcceptsAllAnalysisTypes`
	// （真库逐类落行，需 `ANALYTICS_TEST_DSN`）。
	`ALTER TABLE analysis.reports DROP CONSTRAINT IF EXISTS reports_analysis_type_check`,

	`ALTER TABLE analysis.reports ADD CONSTRAINT reports_analysis_type_check
		CHECK (analysis_type IN
			('metrics','benchmark','attribution','sensitivity','montecarlo','correlation','walkforward',
			 'batch_event_diff','investment_validation','technical_validation',
			 'dual_run_diff','actual_vs_expected','revalidation_trigger','model_evaluation')) NOT VALID`,

	// 收敛：把上面三条 NOT VALID 快照一次性验成**最终词表**上的有效约束。
	// 存量行逐行校验，任何不在 14 值里的 `analysis_type` 都会在这里显式失败（那才是
	// 真数据问题）；正常库在这里通过后，约束状态与「直接 ADD 最终词表」等价。
	// 顺序不可动：它必须是 analysis_type 相关语句的最后一条。
	`ALTER TABLE analysis.reports VALIDATE CONSTRAINT reports_analysis_type_check`,
}

// Migrations 返回迁移语句的副本（调用方不能改到内部数组）。
func Migrations() []string {
	out := make([]string, len(migrationStatements))
	copy(out, migrationStatements)
	return out
}
