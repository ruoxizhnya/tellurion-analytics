# M0-01 · `LabelSpec` owner 纵切（V3.0 M0，analytics 腿）

- 设计：`tellurion-docs:docs/design/v3-0-m0-implementation-design.md` §2.3 / §3 / §4.3 / §7.3 / §9.1。
- 实现：`internal/analysis/labelspec.go`（契约 + 校验 + canonical/hash）、`analysis.label_specs` DDL、`PG.RegisterLabelSpec` / `GetLabelSpec`、`internal/httpapi/labelspec.go`（三条内部端点）。
- 契约正文：`docs/api-schema.md` §9；表结构：`docs/db-schema.md` §1。
- 本报告只证明**产物契约、不可变存储与门禁可失败**，不证明任何研究协议已被重放、也不证明 core 指标被重算（本仓不重算）。

## 1. 范围与边界（先写清）

| 做 | 不做 |
|---|---|
| `LabelSpec` v1 的 wire 形状与 fail-closed 校验 | 标签生成 / 训练标签 |
| canonical TEXT + `content_hash`（域标签 + 逐字节 canonical） | 训练/验证切分、purge/embargo 计算 |
| 不可变版本表 `analysis.label_specs`（只插不改） | 模型训练 |
| 三条内部端点（登记 / 读回 / 口径引用） | 复制 core WFA 指标算法（只引用 `core.walkforward.metrics/v1`） |

**形状归属（已切真实 tag）**：设计 §8 把 `research` 纯形状包归 `tellurion-contracts`。该包已发版为 **`v0.25.1`**（tag commit `4208b17`），本仓 `go.mod` 直接钉该版本，**零 `replace` / 零 `go.work` / 零伪版本**。`LabelSpec` 的形状 / canonical / hash 全部委托 `research.LabelSpec`；本仓只保留 owner 侧策略（口径闭集、错误哨兵、PG 存储）。`engine` 包只用于 `FillTiming` 词表（契约依赖，不是指标算法）。

## 2. canonical 与 hash（设计 §3）

- 域标签：`tellurion.research.label_spec/v1`。
- `content_hash = lower_hex(sha256(domain_tag + "\n" + canonical))`。
- canonical：UTF-8 无 BOM、只 `\n`、字段按声明顺序、无 HTML 转义（`SetEscapeHTML(false)`）、无尾随换行；数组必须已升序（未排序直接拒绝，服务端不替你排序——排序后再重算会让客户端提交的 hash 失去意义）。
- `content_hash` **不参与** canonical 计算（否则自指）。
- `benchmark_ref` 为 `*string`：`null` = 无基准，显式区分于空串。

`TestLabelSpecCanonicalGolden` 用固定字段钉住**逐字节** canonical 与 64 位小写 hex 的 hash；改字段序 / 改转义 / 加尾随换行 / 把 hash 编进 canonical 任一发生即红。

## 3. 不可变存储（设计 §4.3）

```sql
CREATE TABLE IF NOT EXISTS analysis.label_specs (
  label_id TEXT NOT NULL,
  version TEXT NOT NULL CHECK (version = 'v1'),
  content_hash CHAR(64) NOT NULL,
  canonical TEXT NOT NULL,              -- 字节真相：不用 JSONB（会重排键、改写数字）
  label_type TEXT NOT NULL CHECK (label_type = 'rule_strategy_evaluation'),
  return_definition_ref TEXT NOT NULL,
  metric_caliber_ref TEXT NOT NULL,
  created_at TIMESTAMPTZ NOT NULL,
  PRIMARY KEY (label_id, version),
  UNIQUE (content_hash)
)
```

- 只插不改：`ON CONFLICT (label_id, version) DO NOTHING` → 回读判同 hash（no-op）/ 异 hash（`ErrLabelSpecConflict`）。
- `23505`（含 `content_hash` 全局唯一冲突）映射为 `ErrLabelSpecConflict`，不落 500。
- `/readyz` 的存储腿扩到**六张表**（含 `label_specs`）：迁移没跑就不就绪。

## 4. 端点与失败码（设计 §7.3）

| 端点 | 语义 |
|---|---|
| `POST /internal/research/labels` | 严格解码（`DisallowUnknownFields`）→ 校验 → 只插不改；同键同内容幂等 |
| `GET /internal/research/labels/{id}/{version}` | 按版本身份读回；不回退「最新版本」 |
| `GET /internal/research/labels/{id}/{version}/caliber` | 只回口径引用，**不出现任何指标数值** |

新增 wire 码：`unknown_field`、`unknown_enum`、`unknown_return_definition`、`hash_mismatch`、`label_spec_not_found`、`label_spec_conflict`（其余形状问题 `invalid_params`）。鉴权沿用既有三档：写 = trader/admin/service，读 = viewer/trader/admin/service；路由表与策略表 9 → **12** 双向对拍。

## 5. 实测输出

### 5.1 `go test ./internal/analysis -run 'TestLabelSpec|TestRestartRead|TestPGLabelSpecImmutable|TestUpstreamContract' -count=1 -v`
?? `ANALYTICS_TEST_DSN` = ?? PostgreSQL 16 ? `tellurion_analytics_test`?

```text
=== RUN   TestLabelSpecCanonicalGolden
--- PASS: TestLabelSpecCanonicalGolden (0.00s)
=== RUN   TestLabelSpecRegister
--- PASS: TestLabelSpecRegister (0.00s)
=== RUN   TestLabelSpecUnknownReturnDefinition
--- PASS: TestLabelSpecUnknownReturnDefinition (0.00s)
=== RUN   TestLabelSpecUnknownMetricCaliber
=== RUN   TestLabelSpecUnknownMetricCaliber/wfa.unknown.v1
=== RUN   TestLabelSpecUnknownMetricCaliber/core.walkforward.metrics/v1
=== RUN   TestLabelSpecUnknownMetricCaliber/accepts_core.walkforward.metric_caliber/v1
--- PASS: TestLabelSpecUnknownMetricCaliber (0.00s)
    --- PASS: TestLabelSpecUnknownMetricCaliber/wfa.unknown.v1 (0.00s)
    --- PASS: TestLabelSpecUnknownMetricCaliber/core.walkforward.metrics/v1 (0.00s)
    --- PASS: TestLabelSpecUnknownMetricCaliber/accepts_core.walkforward.metric_caliber/v1 (0.00s)
=== RUN   TestLabelSpecNullableBenchmarkRef
=== RUN   TestLabelSpecNullableBenchmarkRef/rejects_empty_string
=== RUN   TestLabelSpecNullableBenchmarkRef/rejects_blank_string
=== RUN   TestLabelSpecNullableBenchmarkRef/null_is_legal_and_hashes_differently_from_a_code
--- PASS: TestLabelSpecNullableBenchmarkRef (0.00s)
    --- PASS: TestLabelSpecNullableBenchmarkRef/rejects_empty_string (0.00s)
    --- PASS: TestLabelSpecNullableBenchmarkRef/rejects_blank_string (0.00s)
    --- PASS: TestLabelSpecNullableBenchmarkRef/null_is_legal_and_hashes_differently_from_a_code (0.00s)
=== RUN   TestLabelSpecHashExcludesServerFields
--- PASS: TestLabelSpecHashExcludesServerFields (0.00s)
=== RUN   TestLabelSpecHashMismatch
=== RUN   TestLabelSpecHashMismatch/tampered_canonical_without_rehash
=== RUN   TestLabelSpecHashMismatch/missing_hash
=== RUN   TestLabelSpecHashMismatch/uppercase_hash
=== RUN   TestLabelSpecHashMismatch/short_hash
--- PASS: TestLabelSpecHashMismatch (0.00s)
    --- PASS: TestLabelSpecHashMismatch/tampered_canonical_without_rehash (0.00s)
    --- PASS: TestLabelSpecHashMismatch/missing_hash (0.00s)
    --- PASS: TestLabelSpecHashMismatch/uppercase_hash (0.00s)
    --- PASS: TestLabelSpecHashMismatch/short_hash (0.00s)
=== RUN   TestLabelSpecUnknownField
--- PASS: TestLabelSpecUnknownField (0.00s)
=== RUN   TestLabelSpecStrictValidation
=== RUN   TestLabelSpecStrictValidation/missing_label_id
=== RUN   TestLabelSpecStrictValidation/bad_label_id
=== RUN   TestLabelSpecStrictValidation/missing_version
=== RUN   TestLabelSpecStrictValidation/unknown_version
=== RUN   TestLabelSpecStrictValidation/missing_label_type
=== RUN   TestLabelSpecStrictValidation/training_label_type
=== RUN   TestLabelSpecStrictValidation/missing_return_definition
=== RUN   TestLabelSpecStrictValidation/missing_metric_caliber
=== RUN   TestLabelSpecStrictValidation/unversioned_caliber
=== RUN   TestLabelSpecStrictValidation/empty_benchmark_ref
=== RUN   TestLabelSpecStrictValidation/empty_primary_metrics
=== RUN   TestLabelSpecStrictValidation/unsorted_primary_metrics
=== RUN   TestLabelSpecStrictValidation/unknown_primary_metric
=== RUN   TestLabelSpecStrictValidation/non-positive_prediction_horizon
=== RUN   TestLabelSpecStrictValidation/non-positive_holding_horizon
=== RUN   TestLabelSpecStrictValidation/unknown_signal_time
=== RUN   TestLabelSpecStrictValidation/unknown_execution_time
=== RUN   TestLabelSpecStrictValidation/unknown_label_window
=== RUN   TestLabelSpecStrictValidation/missing_suspension_policy
=== RUN   TestLabelSpecStrictValidation/missing_delisting_policy
=== RUN   TestLabelSpecStrictValidation/missing_tradability_policy
=== RUN   TestLabelSpecStrictValidation/missing_cost_treatment
=== RUN   TestLabelSpecStrictValidation/missing_overlap_policy
=== RUN   TestLabelSpecStrictValidation/wrong_registration_mode
=== RUN   TestLabelSpecStrictValidation/wrong_evidence_eligibility
=== RUN   TestLabelSpecStrictValidation/null_benchmark_ref_is_allowed
--- PASS: TestLabelSpecStrictValidation (0.00s)
    --- PASS: TestLabelSpecStrictValidation/missing_label_id (0.00s)
    --- PASS: TestLabelSpecStrictValidation/bad_label_id (0.00s)
    --- PASS: TestLabelSpecStrictValidation/missing_version (0.00s)
    --- PASS: TestLabelSpecStrictValidation/unknown_version (0.00s)
    --- PASS: TestLabelSpecStrictValidation/missing_label_type (0.00s)
    --- PASS: TestLabelSpecStrictValidation/training_label_type (0.00s)
    --- PASS: TestLabelSpecStrictValidation/missing_return_definition (0.00s)
    --- PASS: TestLabelSpecStrictValidation/missing_metric_caliber (0.00s)
    --- PASS: TestLabelSpecStrictValidation/unversioned_caliber (0.00s)
    --- PASS: TestLabelSpecStrictValidation/empty_benchmark_ref (0.00s)
    --- PASS: TestLabelSpecStrictValidation/empty_primary_metrics (0.00s)
    --- PASS: TestLabelSpecStrictValidation/unsorted_primary_metrics (0.00s)
    --- PASS: TestLabelSpecStrictValidation/unknown_primary_metric (0.00s)
    --- PASS: TestLabelSpecStrictValidation/non-positive_prediction_horizon (0.00s)
    --- PASS: TestLabelSpecStrictValidation/non-positive_holding_horizon (0.00s)
    --- PASS: TestLabelSpecStrictValidation/unknown_signal_time (0.00s)
    --- PASS: TestLabelSpecStrictValidation/unknown_execution_time (0.00s)
    --- PASS: TestLabelSpecStrictValidation/unknown_label_window (0.00s)
    --- PASS: TestLabelSpecStrictValidation/missing_suspension_policy (0.00s)
    --- PASS: TestLabelSpecStrictValidation/missing_delisting_policy (0.00s)
    --- PASS: TestLabelSpecStrictValidation/missing_tradability_policy (0.00s)
    --- PASS: TestLabelSpecStrictValidation/missing_cost_treatment (0.00s)
    --- PASS: TestLabelSpecStrictValidation/missing_overlap_policy (0.00s)
    --- PASS: TestLabelSpecStrictValidation/wrong_registration_mode (0.00s)
    --- PASS: TestLabelSpecStrictValidation/wrong_evidence_eligibility (0.00s)
    --- PASS: TestLabelSpecStrictValidation/null_benchmark_ref_is_allowed (0.00s)
=== RUN   TestLabelSpecCaliber
--- PASS: TestLabelSpecCaliber (0.00s)
=== RUN   TestLabelSpecCrossRepoGolden
--- PASS: TestLabelSpecCrossRepoGolden (0.00s)
=== RUN   TestRestartRead
--- PASS: TestRestartRead (0.31s)
=== RUN   TestPGLabelSpecImmutable
--- PASS: TestPGLabelSpecImmutable (0.05s)
=== RUN   TestUpstreamContractWireShape
=== RUN   TestUpstreamContractWireShape/R1_result
=== RUN   TestUpstreamContractWireShape/R2_portfolio_snapshot
=== RUN   TestUpstreamContractWireShape/R2_factor_exposures
--- PASS: TestUpstreamContractWireShape (0.00s)
    --- PASS: TestUpstreamContractWireShape/R1_result (0.00s)
    --- PASS: TestUpstreamContractWireShape/R2_portfolio_snapshot (0.00s)
    --- PASS: TestUpstreamContractWireShape/R2_factor_exposures (0.00s)
=== RUN   TestUpstreamContractResultRequiresK9Status
--- PASS: TestUpstreamContractResultRequiresK9Status (0.00s)
=== RUN   TestUpstreamContractArtifactFailClosed
--- PASS: TestUpstreamContractArtifactFailClosed (0.00s)
=== RUN   TestUpstreamContractOwnerStaysLocal
--- PASS: TestUpstreamContractOwnerStaysLocal (0.01s)
=== RUN   TestUpstreamContractMigrationTriggerDocumented
--- PASS: TestUpstreamContractMigrationTriggerDocumented (0.00s)
PASS
ok  	tellurion-analytics/internal/analysis	0.451s
```

### 5.2 `go test ./internal/httpapi -run 'TestLabelSpec|TestRouteTableEqualsPolicyTable|TestPolicy_ServiceRoleDeclaredOnEveryRoute' -count=1 -v`

```text
=== RUN   TestRouteTableEqualsPolicyTable
--- PASS: TestRouteTableEqualsPolicyTable (0.00s)
=== RUN   TestLabelSpecEndpointRegisterRead
--- PASS: TestLabelSpecEndpointRegisterRead (0.00s)
=== RUN   TestLabelSpecWireErrors
=== RUN   TestLabelSpecWireErrors/unknown_field
=== RUN   TestLabelSpecWireErrors/unknown_return_definition
=== RUN   TestLabelSpecWireErrors/unknown_metric_caliber
=== RUN   TestLabelSpecWireErrors/empty_benchmark_ref
=== RUN   TestLabelSpecWireErrors/hash_mismatch
=== RUN   TestLabelSpecWireErrors/unknown_enum
=== RUN   TestLabelSpecWireErrors/missing_caliber
=== RUN   TestLabelSpecWireErrors/immutable_conflict
=== RUN   TestLabelSpecWireErrors/not_found
--- PASS: TestLabelSpecWireErrors (0.00s)
    --- PASS: TestLabelSpecWireErrors/unknown_field (0.00s)
    --- PASS: TestLabelSpecWireErrors/unknown_return_definition (0.00s)
    --- PASS: TestLabelSpecWireErrors/unknown_metric_caliber (0.00s)
    --- PASS: TestLabelSpecWireErrors/empty_benchmark_ref (0.00s)
    --- PASS: TestLabelSpecWireErrors/hash_mismatch (0.00s)
    --- PASS: TestLabelSpecWireErrors/unknown_enum (0.00s)
    --- PASS: TestLabelSpecWireErrors/missing_caliber (0.00s)
    --- PASS: TestLabelSpecWireErrors/immutable_conflict (0.00s)
    --- PASS: TestLabelSpecWireErrors/not_found (0.00s)
=== RUN   TestLabelSpecPostIsIdempotent
--- PASS: TestLabelSpecPostIsIdempotent (0.00s)
=== RUN   TestPolicy_ServiceRoleDeclaredOnEveryRoute
--- PASS: TestPolicy_ServiceRoleDeclaredOnEveryRoute (0.00s)
PASS
ok  	tellurion-analytics/internal/httpapi	0.078s
```

### 5.3 `go build ./... && go vet ./... && go test ./...`

```text
$ go build ./...


$ go vet ./...


$ go test ./... -count=1   (with ANALYTICS_TEST_DSN)
?   	tellurion-analytics	[no test files]
ok  	tellurion-analytics/cmd/analyticsservice	0.419s
ok  	tellurion-analytics/internal/analysis	0.973s
ok  	tellurion-analytics/internal/analysis/stress	0.146s
ok  	tellurion-analytics/internal/httpapi	0.306s
ok  	tellurion-analytics/internal/repoguard	0.149s
ok  	tellurion-analytics/internal/upstream	0.246s
```

### 5.4 `go test ./internal/repoguard -run TestV2Evidence -count=1`

```text
ok  	tellurion-analytics/internal/repoguard	0.101s
```

**本机环境如实说明**：本机无 `gcc`（`go test -race` 报 `cgo: C compiler "gcc" not found`），因此 `-race` 与覆盖率门**未在本机跑**，由 CI 的 `go` job 承担（`.github/workflows/ci.yml`：`-race` + 72% 覆盖率门）。本机跑的是 build / vet / 全量 test（带真 PG）+ 定向用例 + 两道证据门禁。

## 6. 破坏验证（摘要，完整日志见同目录 `mutation.log`）
五刀（f435309 复核后重跑），全部在临时副本（`%TEMP%\wt-m0-labelspec`）里做，逐字节还原后复绿：

1. 删「未知 `return_definition_ref` 拒绝」⇒ `TestLabelSpecUnknownReturnDefinition` 红；
2. 删「`content_hash` 重算比对」⇒ `TestLabelSpecHashMismatch` 红（篡改 canonical 仍被放行）；
3. 删「`metric_caliber_ref` 闭集」⇒ `TestLabelSpecUnknownMetricCaliber` 红（不认识的口径被放行）；
4. 删「空 `benchmark_ref` 拒绝」⇒ `TestLabelSpecNullableBenchmarkRef` / `TestLabelSpecStrictValidation` 红；
5. 删严格解码的 `DisallowUnknownFields` ⇒ `TestLabelSpecWireErrors/unknown_field` 红。

基线 SHA256（v0.25.1 落地后的最终版）：`labelspec.go` = `DC0303A3…14F411`，`httpapi/api.go` = `CCB9D585…9D3FB5`；每次还原后逐字节一致。

## 7. 按 f435309 复核（analytics 侧适用项逐条）

| f435309 要求 | 本仓状态 |
|---|---|
| hash 排除 `content_hash` / `frozen_at` / `created_at` | ✅ `labelSpecCanonical` 三里都不含；`SpecContentHash` 与 `TestLabelSpecHashExcludesServerFields` 钉住（换服务端时钟不改登记身份） |
| 小数与时间归一（≤6 位小数、去尾零、禁 `+` / `-0`；秒级 `Z` 时间） | ✅ 适用面为空：v1 `LabelSpec` **不含小数与时间字段**，因此不需要归一器；报告与 `api-schema.md` §9 已写明「新加这类字段必须升版本并先实现归一」，不就地放宽 |
| 对象 / 外部 / 可空引用分型 | ✅ `return_definition_ref` / `metric_caliber_ref` 是**版本化外部引用**（各一闭集，越界 ⇒ `400 unknown_ref`）；`benchmark_ref` 是**可空外部引用**（`null` 合法、空串拒绝、非 null 由 contracts 校验版本形状）。LabelSpec 没有对象引用三元组字段 |
| 冻结词表与 contracts 对齐 | ✅ 已切真实 tag `tellurion-contracts v0.25.1`（`go.mod` 钉版本，无 `replace` / `go.work`）：`LabelSpec` 的形状 / canonical / hash 委托 `research.LabelSpec`；`signal_time` / `execution_time` 用 `engine.FillTiming`；`return_definition_ref` 闭集含 `ashare-metric-v1`。`TestLabelSpecCrossRepoGolden` 与 contracts v0.25.1 的 golden（hash `1ff3d5c9…3922`）逐字节一致 |
| canonical-hash 单一实现 | ✅ 本仓不再自写编码：`Canonical()` / `ComputeHash()` 只做委托；`LabelSpecDomainTag` 是 contracts 常量的别名 |
| WFA 指针默认（`wfa_plan` 四值必填、不许 core 补 250/60/60） | ⛔ 不在 analytics：`wfa_plan` 是 `ResearchProtocol`（orchestration）字段 |
| trial / attempt 计数（重试占预算、只增不减） | ⛔ 不在 analytics：`run.research_trials` 归 orchestration |
| `parent_job_id` 生命周期（协议行不含它、trial 行含） | ⛔ 不在 analytics：两张表都归 orchestration |
| `overall_pass` 与逐折成交数取源（core WFA 响应 / 子 run，不重算） | ⛔ 不在 analytics：本仓只**登记**口径引用（`return_definition_ref` / `metric_caliber_ref` / `primary_metrics`），不读 core 指标 |
| `unavailable` vs `environment_failed` 边界 | ⛔ 不在 analytics：三态映射在 orchestration §6.1；本仓 `caliber` 读面只回引用，不产结论 |

## 8. 不证明什么 / 仍缺什么

- **contracts 已发版**：`v0.25.1`（tag commit `4208b17`）已推 origin，本仓 `go.mod` 直接依赖它并**零 `replace` / 零 `go.work`**。`TestLabelSpecCrossRepoGolden` 用该 tag 的 `research/golden_test.go` 夹具（hash `1ff3d5c9…3922`）逐字节比对通过。**仍缺**：完整跨仓 e2e（ResearchSpec → UniverseSpec → LabelSpec → ResearchProtocol 全 hash 一致、协议重放、trial 计数、OOS 三态）——那些归 orchestration（M0 顺序 2），本仓不冒充「已集成」。
- 不证明协议重放、trial 计数、OOS 三态：那些归 orchestration（M0 顺序 2），见 §7。
- `content_hash` 的 `UNIQUE` 是**全表**口径（设计 §4.3「唯一键同上」）。若后续同一份内容需要在两个 `label_id` 下登记，需按设计流程升版本语义，而不是放宽约束。
