---
status: active
last-verified: 2026-12-08
verified-by: 2026-12-08 V3.0 M4 T5（`ANA-V3-M4-INCREMENT-REPORT`）：§1 的 `analysis_type` CHECK 白名单扩到 **14 值**（加 `model_evaluation`；本单唯一 DDL 变更，`ALTER … DROP CONSTRAINT` + `ADD CONSTRAINT` 前滚一对），§4 记该次前滚；§1 末注登记同期发现的**迁移链回放缺陷**（中间快照语句在含更新类型行的库上拒，属独立 DDL 单）。此前：2026-12-06 V3.0 M0-01（LabelSpec owner 纵切）：§1 增 `analysis.label_specs`（不可变版本表，canonical TEXT + content_hash，只插不改）与 §1.1 写者 / 读者 / 生命周期；此前：2026-11-11（§4 core 迁移口径纠偏：本仓 DDL 唯一真相是 `internal/analysis/ddl.go`）；SVC-AN-G4（`docs/runbook.md` §6 把 §1.1 的报告体生命周期与 90 天保留期落成运维口径，数值不变）；SVC-AN-G2（写者 / 读者 / 生命周期成文 + benchmarks 处置 + 保留期 90 天；迁移重放与跨 schema 写护栏见 `internal/analysis/g2_replay_test.go` / `g2_schema_write_guard_test.go`）
---

# DB Schema — tellurion-analytics

> **所有权声明**：本仓**拥有 `analysis` schema 的 DDL**：报表、基准登记、敏感性、蒙特卡洛批次、归因结果、**不可变 LabelSpec 版本**（V3.0 M0-01）。是这组表的唯一写者。
> 上级依据：`tellurion:docs/design/qt-decoupling/data-service-contract-and-ownership.md` §1 —— **DDL 只有一个 owner**，同一个 PG 实例、每服务一个 schema，将来拆库是"按 schema 搬走"而不是重写。
> 本文件是本仓表结构的**唯一真相源**：代码里的建表语句与它不一致时，**改代码**；要改表结构，先改本文件（结构级变更还要立 ADR）。
> **现状（2026-12-06）**：6 张表的 DDL + `reports_completed_immutable` 触发器在 `internal/analysis/ddl.go`；`PG.Migrate` 在进程启动时单事务按序执行（`cmd/analyticsservice` 的 `-dsn` 有值时）。下表是 DDL 的逐字对表，不是"计划"。

## 1. 归属表

> DDL 唯一来源：`internal/analysis/ddl.go`。`analysis.reports` 的 `UNIQUE NULLS NOT DISTINCT` 需要 **PG15+**：默认唯一约束不拦 NULL 重复，非 MC 报告的 `seed` 为 NULL 时会重复落行。

| 表 | 主键 | 关键列与约束 | 现状 |
|---|---|---|---|
| `analysis.reports` | `report_id` | `run_id`、`analysis_type`（CHECK **十四值**：`metrics` / `benchmark` / `attribution` / `sensitivity` / `montecarlo` / `correlation` / `walkforward` / `batch_event_diff` / `investment_validation` / `technical_validation` / `dual_run_diff` / `actual_vs_expected` / `revalidation_trigger` / `model_evaluation`；逐次经前滚 `ALTER` 加值，2026-12-08 加最后一项）、`status`（CHECK pending/running/completed/failed）、`metrics_version`、`params_hash CHAR(64)`、`input_hash CHAR(64)`、`seed BIGINT`（可空）、`body JSONB`、`error TEXT DEFAULT ''`、`created_at` / `updated_at`；UNIQUE `NULLS NOT DISTINCT (run_id, analysis_type, params_hash, input_hash, seed, metrics_version)`；**CHECK `(status='completed') = (body IS NOT NULL)`**、**CHECK `status<>'failed' OR error<>''`**；`BEFORE UPDATE` 触发器 `reports_completed_immutable` 拒绝改 completed 行（SQLSTATE 55000） | PG 已接线 |
| `analysis.benchmarks` | `(code, adjustment_basis, dataset_hash)` | `source TEXT DEFAULT ''`、`registered_at`；**只存引用，不存行情本体**（行情归 data）；新 `dataset_hash` = 新一行，不覆盖 | PG 已接线，但**写方法生产调用为零**（SVC-AN-G2 处置见 §1.1；K7 于 2026-11-10 随 ADR-0005 挂起） |
| `analysis.sensitivity_runs` | `report_id` → `analysis.reports` | `run_id`、`grid JSONB NOT NULL`、`points JSONB`（逐点结果，可空直到有结果）、`parent_job_id TEXT NOT NULL DEFAULT ''`（X5b 父作业，2026-10-25 加，`ALTER … ADD COLUMN IF NOT EXISTS`） | PG 已接线（提交落行 + 逐点回填已实现） |
| `analysis.mc_runs` | `report_id` → `analysis.reports` | **`seed BIGINT NOT NULL`**、`n INTEGER CHECK (n>0)`、`method`（CHECK bootstrap/shuffle）、`input_hash CHAR(64)`、`summary JSONB NOT NULL` | PG 已接线（写入已实现） |
| `analysis.attribution` | `report_id` → `analysis.reports` | `method`（CHECK brinson/factor）、`contributions JSONB NOT NULL`、**`residual DOUBLE PRECISION NOT NULL`**、`input_hash CHAR(64)` | PG 已接线（写入已实现） |
| `analysis.label_specs` | `(label_id, version)` | `version` CHECK `= 'v1'`、`content_hash CHAR(64)` **UNIQUE**、`canonical TEXT`（**不是 JSONB**：hash 覆盖字节，JSONB 会重排键）、`label_type` CHECK `= 'rule_strategy_evaluation'`、`return_definition_ref`、`metric_caliber_ref`、`created_at`；**只插不改**（无 UPDATE 端点） | PG 已接线（2026-12-06，V3.0 M0-01） |

另有 `reports_run_type_idx`（`run_id, analysis_type`）便于按 run 反查报告。

**completed 不可变（双层）**：应用层 `PG.PutReport` 先判断（同键同内容 no-op、异内容 `ErrReportConflict`）；数据库层 `reports_completed_immutable` 触发器兜底——绕过应用层直接 `UPDATE` 也会被拒。理由与取舍见 [`adr/0002-报告不可变由PG触发器兜底.md`](adr/0002-报告不可变由PG触发器兜底.md)。`CHAR(64)` 列在读取侧用 `rtrim`，避免短值被空格填充污染。

**sensitivity 的 points（2026-10-25）**：提交时只落 `grid` + `parent_job_id`（`points` 为 NULL）；父作业落定后由 `PG.PutSensitivity` 一次写满。写满后不可变（同内容 no-op、异内容 `ErrReportConflict`）。缺 point 时**不写 points**，报告落 `failed`——「半张网格」比没有更危险。

### 1.1 谁写 / 谁读 / 生命周期（SVC-AN-G2，2026-11-07）

**唯一写者**：五张表只由本仓 `internal/analysis.PG` 写（`Memory` 只用于测试与无库本地装配）。这条现在有机器判据：`internal/analysis/g2_schema_write_guard_test.go` 静态扫本仓所有 `.go` 的 SQL 字面量，写语句出现 `quant.` / `market.` / `run.` / `risk.` / `strategy.` / `ai.` / `broker.` / `public.` 即红（只读 SELECT 不拦）。迁移可重放由 `internal/analysis/g2_replay_test.go` 自证：同一库连跑两次全部 `analysis.*` DDL，行数 / `pg_indexes` 集合 / 列集指纹逐位不变（未设 `ANALYTICS_TEST_DSN` 时 skip）。

| 表 | 谁写 | 谁读 | 生命周期 | 保留期 |
|---|---|---|---|---|
| `analysis.reports` | `PG.PutReport`（唯一写路径；`Memory` 仅测试） | 本仓 HTTP 面 `GET /api/analysis/reports/{id}` 与 `/export`；`Service.replay` 做同键幂等复用 | `pending → running → completed / failed`；`completed` 起不可变（同键同内容 no-op、异内容 `ErrReportConflict`） | **90 天**（按 `created_at`） |
| `analysis.benchmarks` | `PG.RegisterBenchmark`（**生产调用为零**，K7 于 2026-11-10 随 ADR-0005 挂起，处置见下） | `Service.Benchmark` 经 `PG.LatestBenchmark` 取登记；行情本体走上游 `BenchmarkReader` | 只增不改：新 `dataset_hash` = 新一行；未登记 ⇒ `ErrBenchmarkNotRegistered`，基准比较 fail-closed | **90 天**（按 `registered_at`；表当前无数据） |
| `analysis.sensitivity_runs` | `PG.PutSensitivity`（提交时落 `grid`，父作业落定后一次写满 `points`） | `Service` 的敏感性回填 / 汇总（`GetSensitivity`）；对外报告体在 `reports.body` | 随父报告；`points` 只能从 NULL 写满一次，之后不可变 | **90 天**（跟随 `reports.created_at`） |
| `analysis.mc_runs` | `PG.PutMonteCarlo`（`seed` 必填） | 本仓当前无独立读取路径；结果经 `reports.body` 返回 | 随报告一次性落行，同键异内容 `ErrReportConflict` | **90 天**（跟随 `reports`） |
| `analysis.attribution` | `PG.PutAttribution`（`residual` 必落库） | 本仓当前无独立读取路径；结果经 `reports.body` 返回 | 随报告一次性落行，同键异内容 `ErrReportConflict` | **90 天**（跟随 `reports`） |
| `analysis.label_specs` | `PG.RegisterLabelSpec`（V3.0 M0-01 唯一写路径） | `PG.GetLabelSpec` → `GET /internal/research/labels/{id}/{version}` 与 `/caliber` | **只增不改**：登记即冻结；同键同 hash = no-op，异 hash = `ErrLabelSpecConflict`；改内容 = 新 `version` | **永久**（协议身份，按 `created_at` 归档需另立单） |

**保留期数值 = 90 天**（2026-11-07 代裁）：与 broker 已裁的 90 天保留期同族（`tellurion:SVC-RETIRE-INDEX`）；理由是本仓报告**可由输入重算**（`input_hash` / `params_hash` / `seed` 留痕），不承担审计留痕义务。数值在 G4 runbook 可调，**调整需同批改本表**。

**`benchmarks` 的写者处置（2026-11-07 定死）**：**显式声明「表已建、暂不启用」**。事实依据：`PG.RegisterBenchmark` 是唯一写路径，`INSERT INTO analysis.benchmarks` 存在但**生产调用为零**（仅测试 / E2E 装配调用），X1b 基准数据尚未接到本仓。启用前置 = **X1b 基准面接通，或 UI 手工登记（另立单）**。本单**不造**基准数据（不为「有写者」造假数据）；在那之前该表的读路径只返回 `ErrBenchmarkNotRegistered`。

**只读输入**：回测结果（`run` / 内核输出）、基准行情（数据服务）、因子值（数据服务）。**本仓不写它们的表。**

**`analysis_type` CHECK 与新增报告类型（2026-12-08 结清，同日修复回放缺陷）**：2026-12-08 之前，`analysis.reports.analysis_type`
的 CHECK 只允许 `metrics / benchmark / attribution / sensitivity / montecarlo / correlation / walkforward`，而代码侧已有新取值
（`batch_event_diff` / `investment_validation` / `technical_validation` 随 V3.0 M2 T6a/T6b，`dual_run_diff` / `actual_vs_expected` 随 M3a T4/M3b T9，
`revalidation_trigger` 随 M3c T14，`model_evaluation` 随 M4 T5）——这些行在 PG Store 会被约束拒绝。
**现已全量补齐**：`internal/analysis/ddl.go` 尾部经三次前滚（M3 P0-B 七值 → 十三值、M4 T5 → 十四值）把 CHECK 收敛为
`metrics` / `benchmark` / `attribution` / `sensitivity` / `montecarlo` / `correlation` / `walkforward` / `batch_event_diff` /
`investment_validation` / `technical_validation` / `dual_run_diff` / `actual_vs_expected` / `revalidation_trigger` / `model_evaluation`，
与 `internal/analysis/model.go` 的 `AnalysisType` 常量集逐值一致（进程内守卫 `TestAnalysisTypeCheckCoversModelConstants`）。

> **迁移链回放缺陷已修复（2026-12-08，`ANA-MIGRATION-REPLAY-ORDER`）**：DDL 链没有版本表，**每次启动都从头重放全部语句**；
> 而历史上的 CHECK 扩值写成「DROP + ADD（当时的全词表）」。一旦库里有**更新**类型的行（例如已有 `model_evaluation` 行），
> 重放到中间那条「七值 ADD」就会 `is violated by some row` 而失败——即使最终那条「十四值 ADD」本来能通过。
> 修复口径：三条中间快照一律改为 `ADD CONSTRAINT … NOT VALID`（只约束此后写入、不校验存量行），
> 由链尾一条 `ALTER TABLE analysis.reports VALIDATE CONSTRAINT reports_analysis_type_check` 一次性对**最终词表**校验存量行。
> 因此现在**空库首次迁移与非空库重放都绿**；约束的最终状态（14 值 + 已校验）与「直接 ADD 最终词表」等价。
> 护栏：`TestPGMigrateIdempotent` / `TestG2MigrationReplayIsStable`（非空库重放）+ 新增
> **`TestPGAnalysisTypeCheckIsValidated`**（钉 `pg_constraint.convalidated`——删掉末尾 `VALIDATE` 时它是唯一会红的用例，
> 因为重放指纹只看行数 / 索引 / 列，看不见约束是否验证过）。存量行里若真有不合法 `analysis_type`，`VALIDATE` 会显式失败。

> **目标键与写入语义见** `ARCHITECTURE.md` §9.5（M8 对表）。`analysis.reports` 以 `report_id` 为 PK、六元组唯一；`analysis.mc_runs.seed` NOT NULL；`analysis.benchmarks` 的 `adjustment_basis` 与 `dataset_hash` 进登记身份。本文件仍是 **DDL 唯一真相源**。

## 2. 只读输入（不属于本仓，禁止写入）

| 数据 | 真实 owner |
|---|---|
| 回测结果 / 指标 | core / `run` |
| 基准行情 | `tellurion-data` |
| 因子值 | `tellurion`（core；ADR-037：消费点按需求值，不新增 DB 写者） |
| 规则快照 | `tellurion-risk` |

本仓按 `run_id` 拉结果，**零 import `pkg/backtest` 引擎**（只依赖结果 DTO）。

## 3. 红线

1. **只读上游**：POST 只是"提交计算"，不改上游任何数据。
2. **确定性红线**：蒙特卡洛 / bootstrap 必须种子化留痕（`mc_runs.seed` NOT NULL），否则同参不可复现（ADR-D15 的 Seed 治理）。
3. **不重算上游已算的指标**：绩效指标以结果里的为准，缺失的才补算，并标注来源。
4. 重计算必须异步（不得阻塞 HTTP 请求）。

## 4. 建表与迁移

**现状（必须先知道）**：本仓 `analysis.*` 的 DDL 唯一真相是 `internal/analysis/ddl.go` 的 `migrationStatements`（下一节「本仓约定」）。core 的启动迁移口径（`pkg/storage/postgres.go` 的 `migrationStatements()`、无版本表/无 down）只覆盖 **core 自有表**（`quant.*` / `run.*` / `public.stock_fundamentals` 等），与本仓无关；本仓没有、也不执行 `.sql` 历史镜像。

**本仓约定**（从建仓第一天执行）：

- **执行机制已定：取向 ①（core 式）**——DDL 是 Go 数组 `internal/analysis/ddl.go: migrationStatements`，由 `PG.Migrate` 在进程启动时单事务按序执行，幂等、无版本表、无 down。**不建 `migrations/*.sql`**（本仓没有历史镜像要维护）。
- **只前滚**：已合并的语句不改；修错靠新增一条。
- 每条必须可重入（`IF NOT EXISTS` / `IF EXISTS` / `CREATE OR REPLACE`），且能在空库上一次跑完。
- 跨 schema 取数只走**只读视图或 API**；出现 `join` 别人的表就是边界腐化的第一信号。
- **CHECK 扩值只能 DROP + ADD**：PG 没有「给已有 CHECK 加一个取值」的语法。`analysis_type` 扩到七值（`walkforward`，2026-12-01，V-27.P3）就是一对
  `ALTER TABLE analysis.reports DROP CONSTRAINT IF EXISTS reports_analysis_type_check` +
  `ADD CONSTRAINT reports_analysis_type_check CHECK (...)`；约束名与 `CREATE TABLE` 内联 CHECK 时 PG 自动生成的名字一致，`DROP IF EXISTS` 让空库与老库都能跑。
- **2026-12-08（V3 M3 收口 P0-B）**：再补 M2 的 `batch_event_diff` / `investment_validation` / `technical_validation` 与 M3 的 `dual_run_diff` / `actual_vs_expected` / `revalidation_trigger`（十三值）。
- **2026-12-08（V3 M4 T5，`ANA-V3-M4-INCREMENT-REPORT`）**：末尾再接一对 DROP + ADD，补 `model_evaluation`（模型评估的扣费后增量 / 漂移 / 归因报告），
  `reports_analysis_type_check` 与 `internal/analysis/model.go` 的 **14 个** `AnalysisType` 常量同源。护栏同前（`TestAnalysisTypeCheckCoversModelConstants` + 真库 `TestPGAcceptsAllAnalysisTypes`）。
  同批登记了**迁移链回放缺陷**（见 §1 末注）：中间快照语句在「库里已有更新类型行」时会拒。
- **2026-12-08（`ANA-MIGRATION-REPLAY-ORDER`）**：修复上一行登记的缺陷——三条 `analysis_type` 快照统一改为
  `ADD CONSTRAINT … NOT VALID`，并新增链尾 `VALIDATE CONSTRAINT reports_analysis_type_check` 收敛（对最终 14 值校验存量行）。
  非空库重放由红转绿（`TestPGMigrateIdempotent` / `TestG2MigrationReplayIsStable`）；新增 `TestPGAnalysisTypeCheckIsValidated`
  钉「约束已校验」这一状态（删掉末尾 `VALIDATE` 时唯一会红的用例）。**最终约束形状不变**。
- 结构变更的同步义务：本文件 + `docs/ARCHITECTURE.md` 的「数据归属」节必须同一次提交里更新。

## 5. 待定

- 报告体体积上限（`body JSONB`）：`api-schema.md` 只限请求体 1 MiB；报告体上限与超限处置（拒绝 vs 外部对象存储）尚未裁决。
