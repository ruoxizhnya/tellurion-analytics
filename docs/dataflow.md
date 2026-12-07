---
status: active
last-verified: 2026-12-07
verified-by: 2026-12-07 V3.0 M2 T6b：§1 / §2 增第 11 条链路（`POST /api/analysis/investment-validation` / `/technical-validation` = 投资 / 技术双重复核**证据链报告**持久化，同一 C-6 模式，`report_ref = analysis://investment-validation-reports/<id>` / `analysis://technical-validation-reports/<id>`，**无新表 / 零 DDL**），§3 增「复核缺项被省略 / 状态被自报」失败点，§4 增不变量 12（清单闭集恰好 5 项、缺项显式 absent、`review_status` 机械派生不走自报、报告只产证据链不产批准）。此前：2026-12-07 V3.0 M2 T6a（裁决 C-6）：§1 / §2 增第 10 条链路（`POST /api/analysis/batch-event-diff` = M1 差异归因**先持久化**为内容寻址报告，`report_ref` / `report_hash` 供 bundle 引用，**无新表 / 零 DDL**），§3 增「未归因被写成一致」失败点，§4 增不变量 11。此前：2026-12-06 V3.0 M0-01：§2 增第 9 条 LabelSpec 内部写/读链路（canonical TEXT + hash、只插不改、`/caliber` 只回引用），§4 增不变量 10（hash 覆盖 canonical 且不含自身、同版本单 hash、重启后逐字节一致）；此前：2026-11-30 ANALYTICS-V2-P1C-ROLLING-CORRELATION：correlation 链路补滚动判定（`max_corr` / `pass` / `method_version`，样本不足 409 `insufficient_sample`），§4 增第 9 条不变量；此前：2026-11-10 R1 偏差①收口（读取边 `ResultReader` 按 core K4 契约 code 映射三态；失败模式表「还在跑 / 引擎故障」行改 409）；SVC-AN-G4（读取边补出站 10s 上界 + 五类失败口径指针 §2.2）；R1 换面（读取边 `ResultReader` = core 持久读面）
---

# Dataflow — tellurion-analytics

> 目的：把「数据从哪来、在谁手里变形、到哪去」写死。**任何跨仓数据交换都必须能在本图上找到一条边**；找不到 = 这段代码在偷偷建第二条路。
> **现状（2026-10-25）**：计算边与**读取边**都已实现（`internal/analysis` + `internal/upstream` + `internal/httpapi` 8 端点）；读取边由进程参数配置：`-core-url`（结果）/ `-data-url`（X1b 基准）/ `-artifact-url`（holdings / 因子暴露）/ `-orchestration-url`（X5b 父作业）。**未配置的边**保持 nil，调用即 `503 dependency_unavailable`。sensitivity 的**逐点回填**已接（提交父作业 → 读路径轮询汇总 → 落 `analysis.sensitivity_runs.points`）。

## 1. 主链路

```
回测结果（core / run）        基准行情、因子值（data）
        │                              │
        └──────────┬───────────────────┘
                   ↓  只读
          tellurion-analytics  ── 写 analysis.*
                   │
                   ├── 同步：metrics / benchmark / attribution / correlation / walkforward-report / batch-event-diff / investment-validation / technical-validation
                   └── 异步 job：sensitivity / montecarlo（seed 必填）
                   ↓
              report（JSON / HTML / CSV）──► ui
```

## 2. 关键时序

0. **鉴权闸 → 限流**（2026-10-25 接线，2026-10-26 加 `service` 档，2026-11-07 加按身份限流，2026-11-12 收紧为三态）：每个业务请求先过 `requireAuth`——未装配 Authorizer → 503 `auth_unavailable`；
   无 secret（第 2 态）时读端点直接放行、写端点 503 `auth_unavailable`；无 secret + 显式声明（第 3 态）时任何绑定都放开写面（启动 WARN）；有 secret 时无凭证 / 坏 token → 401，角色不足 → 403；11 个 POST 需 `trader` 及以上（+ admin + **service**），4 个 GET 需 `viewer` 及以上（+ trader + admin + **service**）。
   鉴权通过后按身份令牌桶限流（默认 50 rps / burst 200），超限 429 `rate_limited` + `Retry-After: 1`——顺序固定，故 401/403 与 429 可区分。
   `service` 是**服务间**角色（core 代机器调本仓用，ADR-0004）：本仓 15 条端点全是分析计算 / 报告读取，没有审批 / 留痕 / 配置 / 交易面，
   故全表开放；签发与分发不在本仓。通过后才进入下面的计算 / 读取链路。
   **探针豁免**：`/healthz`（进程活着）与 `/readyz`（PG + 迁移 + 上游装配齐才 200）直接挂载，不过鉴权、不占限流桶。
1. `POST /api/analysis/metrics {run_id}` → 拉结果 DTO → 分区（`from_result` 原样 / `computed` 补算）→ 落 `analysis.reports`
2. `POST /api/analysis/benchmark {run_id, benchmark_code, window?}` → 查 `analysis.benchmarks` 最新登记 → 取基准序列（data）→ 对齐 → 超额 / TE / IR / beta / 滚动 → 落报告
3. `POST /api/analysis/attribution {run_id, method}` → brinson 读 holdings artifact / factor 读因子暴露 → 分项 + residual → 落 `analysis.reports` + `analysis.attribution`
4. `POST /api/analysis/montecarlo {run_id, n, seed, method?}` → 建 pending 报告 → **本仓异步**重抽样（`math/rand` + 显式 seed）→ 推进 completed / failed → 落 `analysis.mc_runs`
5. `POST /api/analysis/sensitivity {run_id, param_grid}` → 展开网格（≤100 点）→ **把 batch 父作业提交给 X5b**（`POST /api/runs/parents`）→ 落 `analysis.sensitivity_runs`（grid + parent_job_id，points=NULL）+ pending 报告；`GET /reports/{id}` 每次读一次父作业（`GET /api/runs/parents/{id}`），父作业落定后按计划顺序回填 `points` 并推进 completed / failed；**本仓不跑引擎**
6. `POST /api/analysis/correlation {run_ids[]}` → 逐个拉结果 → 对齐截断 → Pearson 矩阵 → 落报告（**不返回部分矩阵**）；带 `baseline_run_ids` / `candidate_run_id` 时再加滚动窗口（步长 20，最小有效样本 40）→ `max_corr` / `pass` / `method_version`（P1c 机器证据，样本不足 `409 insufficient_sample`）
7. `POST /api/analysis/walkforward-report {parent_job_id}`（V-27.P3 报告出口，**显式同步**）→ 读编排父记录（`GET /api/runs/parents/{id}`，只消费 `summary.Windows` 的 run 坐标与结论）→ 逐腿读 run 结果（四值原样）→ 调 core `POST /api/walkforward/metrics` 拿唯一口径的汇总 → 组装报告落 `analysis.reports`（`analysis_type='walkforward'`）→ `PATCH /api/runs/parents/{id}/report` 回填 `report_ref` / `report_hash`。判据：父作业未终态、汇总缺窗、任窗 `pending`/`invalid`/`failed` 一律拒绝并点名折号；写回同值 200、异值 409 `report_conflict`（不重试、不覆盖）
8. `GET /api/analysis/reports/{id}` → 读报告；导出走 `/export?format=html|csv`（确定性渲染）
9. `POST /internal/research/labels`（V3.0 M0-01，**服务间内部面**）→ 严格解码（拒未知字段）→ 形状 / 词表 / 收益口径闭集 / `content_hash` 重算 → 落 `analysis.label_specs`（canonical TEXT + hash，只插不改）。同 `(label_id, version)` 同 hash = no-op，异 hash = `409 label_spec_conflict`；`GET /internal/research/labels/{id}/{version}` 按版本身份读回（不回退最新版本），`/caliber` 只回引用、**不重算指标**。本仓不生成标签、不切分、不训练。
10. `POST /api/analysis/batch-event-diff`（V3.0 M2 T6a，裁决 C-6，**同步**）→ 严格解码成 M1 输入形状 → 纯函数 `BuildBatchEventDiff`（四类归因闭集 + 三态结论，**判定逻辑不动**）→ 组装报告体（输入 + delta + `unattributed[]` + `conclusion`）→ 落**既有** `analysis.reports`（`analysis_type='batch_event_diff'`，`run_id=batch_run_id`）→ 回执 `report_ref = analysis://batch-event-diff-reports/<report_id>`、`report_hash` = 报告体结构体 canonical sha256。**无新表、零 DDL**：bundle 只引用这份报告，不重算指标。未归因 ⇒ `inconclusive` + 非空 `unattributed[]`，不落「宣称一致」的报告。
11. `POST /api/analysis/investment-validation` / `/api/analysis/technical-validation`（V3.0 M2 T6b，**同步**）→ 严格解码成 `ReviewChainInput`（**没有 status 字段**，自报 status 被拒）→ 校验 `chain` 与端点一致、`definition_hash` 64 hex、复核清单**恰好覆盖该链 5 项闭集**（缺项必须显式 `absent` 条目；present 必带 `scheme://` ref + 64 hex hash；absent/unavailable 必带 note 不带坐标）→ `review_status` 机械派生（任一 unavailable ⇒ unavailable > 任一 absent ⇒ incomplete > complete，与 T2 bundle 的 coverage 同判据）→ 落**既有** `analysis.reports`（`analysis_type='investment_validation'` / `'technical_validation'`，`run_id=definition_hash`）→ 回执 `report_ref = analysis://investment-validation-reports/<report_id>` / `analysis://technical-validation-reports/<report_id>`、`report_hash` = 报告体结构体 canonical sha256。**无新表、零 DDL**；本仓不重算指标、不读 core、不写编排侧证据——报告只产证据链，**不产批准**（结论四态 `approved` / `rejected` / `challenged` 归 orchestration 复核声明，C-4）。

**读取边（`internal/upstream`）**

| 端口 | 上游 | 失败语义 |
|---|---|---|
| `ResultReader` | core `GET /api/backtest/{id}/report`（**R1 持久读面**，core B6-3 `8537ffd`：`backtest_jobs.result_status` 是 `status` 的唯一权威；`completed` 行返 200，其中 `invalid` 也返 200（本仓据此映射 409 `run_result_invalid`，不解析错误串）；2026-11-10 K4 / 裁决 ⑲ 起 pending/running → 409 `run_result_incomplete`、failed → 409 `run_result_failed`） | 404 `run_not_found` → `run_not_found`；409 `run_result_incomplete`（pending / running）→ `409 run_result_incomplete`；409 `run_result_failed` → `409 run_result_failed`；200 + `status=invalid` → `409 run_result_invalid`；缺 `status` → `run_result_incomplete`（**不解析错误串**）；网络 / 5xx → `dependency_unavailable` |
| `BenchmarkReader` | tellurion-data X1b：`GET /datasets/resolve` → `GET /datasets/{hash}` | 任何取不到 / basis 不一致 → `benchmark_data_unavailable` |
| `HoldingsProvider` / `FactorExposureProvider` | interim artifact 面：`GET /runs/{id}/portfolio-snapshot`、`/runs/{id}/factor-exposures` | 404 / 空体 → `run_result_incomplete`（点名缺哪个）；网络 / 5xx → `dependency_unavailable` |
| `SensitivityQueue` | X5b：`POST /api/runs/parents`（batch）+ `GET /api/runs/parents/{id}`（counts + `summary.Tasks`，无 summary 回落 `children`） | 404 → 父作业不存在（报告 failed，终态）；网络 / 非 2xx → `dependency_unavailable`（报告保持 pending，下次读取重试） |
| `WalkForwardParents` | X5b：`GET /api/runs/parents/{id}`（`kind` + 终态 + `summary.Windows` + 窗锁 + `oos_*`）+ `PATCH /api/runs/parents/{id}/report`（坐标写回，成对 ref / hash） | 读 404 → `404 walkforward_parent_not_found`；写 409 `report_conflict` → `409 report_conflict`（**不可覆盖，不重试**）；其他非 2xx / 连接失败 → `dependency_unavailable` |
| `WalkForwardMetrics` | core `POST /api/walkforward/metrics`（逐窗四值 → 汇总；**唯一指标口径**，本仓不复制公式） | 任意非 2xx / 连接失败 / 解码失败 → `dependency_unavailable`（端点未升级或口径不匹配，调用方改不了请求） |

**出站上界（SVC-AN-G4 ③）**：每个读取边请求都套 `context.WithTimeout(10s)`（`internal/upstream.outboundTimeout`），到上界即按上表折算失败语义；即使注入的 `http.Client` 没有 `Timeout` 也成立。五类上游失败（401 / 404 / 409 / 503 / 超时）的码与重试口径见 `api-schema.md` §2.2。

**状态推进**：同步端点一步到 `completed`；异步端点先落 `pending`，由执行器推进到 `completed` 或 `failed`。sensitivity 的推进器是**读路径**（`GET /reports/{id}` 查父作业），没有后台 goroutine。`completed` 是**终态、不可变**——同键重复提交返回已存报告（字节一致）。

## 3. 失败模式（每一处 fail-closed 都要能指名）

| 失败点 | 症状 | 兜底 |
|---|---|---|
| 鉴权闸未装配 / 角色不足 | 分析面被匿名调用 | 统一 fail-closed：未装配 503，无凭证 401，越权 403（2026-10-25） |
| 缺 seed | 结果不可复现 | 400 `seed_required`，拒算 |
| 上游结果不完整 | 指标算出来是错的 | 409 `run_result_incomplete`，点名缺哪个输入（`portfolio_values` / `benchmark_series` / `run result`） |
| 结果读取面把 invalid / failed 当 completed | 产出「看起来正常」的假报告 | 三值分别拒算（`ARCHITECTURE.md` §9.1 F1）；**不解析 job 错误串**；缺 `status` 直接 409 |
| 上游没升到 R1（结果体没有 `status`） | 同上 | `ResultReader` 只接受带 K9 `status` 的结果（见上表）。core B6-3 之后读面恒带 `status`，这条腿今天只剩防御作用 |
| run 还在跑 / 引擎故障 | 本仓报 `409 run_result_incomplete` / `409 run_result_failed` | **2026-11-10 已按裁决 ⑲ 落地**（core K4 三态码 + 本仓按 code 映射，`api-schema.md` §6.1）：不再把「没跑完」读成「不存在」 |
| 上游端口未配置 | 端点不可用 | 503 `dependency_unavailable`（进程启动日志会列出哪些端口已接线）；**不伪造结果、不返回空报告** |
| sensitivity 没有父作业队列 | 网格跑不出来 | 503 `dependency_unavailable`；**不在本仓起回测循环**（R3） |
| 父作业给的点少于计划 / 某点没有 K9 状态 / 父 total 与展开数不符 | 出「半张网格」被当成完整结论 | 报告 `failed` + 点名缺哪个点；**不写 points、不补齐、不猜形状** |
| 某个点 invalid / failed / 结果取不到 | 网格看起来完整 | points 写满（含逐点 error），报告 `failed`；不把 invalid 折叠成 completed |
| WFA 父作业未终态 / 有窗 pending / invalid / failed | 半份结果被当成完整样本外报告 | 拒绝出报告并点名折号：`pending` ⇒ 409 `run_result_incomplete`（`missing=walkforward_windows`）、`invalid` ⇒ 409 `run_result_invalid` + `invalid_reasons`、`failed` ⇒ 409 `run_result_failed` |
| WFA 父记录已指向另一份报告 | 覆盖掉前一份证据 | 409 `report_conflict`：本仓不重试、不覆盖、不删新报告（新报告按内容寻址独立存在） |
| Brinson 没有 holdings artifact | 归因算不出来 | provider 未配置 ⇒ 503；配置了但 artifact 缺失 ⇒ 409 `run_result_incomplete`；**不用成交明细倒推持仓**（R2） |
| 基准口径不同（全收益 vs 价格） | 超额失真 | 409 `benchmark_data_unavailable`（登记口径 vs 序列口径不一致即拒）；基准登记时钉住口径 + hash |
| 报告格式变更 | 历史报告打不开 | 保留旧读取器 |
| 有 delta 却无归因 | 差异被写成「一致」 | `conclusion=inconclusive` + 非空 `unattributed[]`；落库前再校验「结论 ↔ 未归因列表」自洽，矛盾即 400（不落自相矛盾的报告） |
| 双链复核清单缺项被省略 | 「少查一项」被静默升格成「查齐了」 | 400 并点名缺哪项：没查必须显式 `absent` 条目（`review_chains.go` 闭集校验，V3.0 M2 T6b） |
| 双链复核状态被调用方自报 | 报告间互借状态 / 报告替复核人背书 | 输入形状没有 status 字段（wire 严格解码拒未知字段）；`review_status` 只由 items 机械派生（unavailable > absent > present），锚点 = `TestReviewChainReportStatusDerivedFromItems` |
| 双链报告被写成「批准」 | 报告自己批准自己 | 报告体只有 complete / incomplete / unavailable 三态；结论四态归 orchestration 复核声明（C-4） |
| 报告未完成就导出 | 半成品外流 | 409 `report_not_ready` |

## 4. 不变量（可被测试钉住的）

1. 同 `(run_id, analysis_type, params_hash, input_hash, seed, metrics_version)` → 同 `report_id`；重放返回**已存的**同一份报告（字节一致，不重算）。PG 上 completed 行不可变（应用层 + 触发器双保险，见 `db-schema.md` §1 / ADR-0002）。
2. 本仓不修改上游任何表（只读，可用事务权限验证）。
3. 任何报告都能追溯到 `run_id` + `metrics_version`。
4. 归因恒等式成立（容差 `1e-8`）：factor 的 `Σcontributions + residual == total_return`；brinson 的 `Σ(allocation+selection+interaction) == total_return - benchmark_return`。residual **不摊进**贡献，且必须落 `analysis.attribution.residual`。
5. 同 seed ⇒ 蒙特卡洛报告**字节一致**（`math/rand.New(rand.NewSource(seed))`，不读时钟）。
6. 相关性矩阵对称、对角 `1.0`；任一 run 不可用即整体拒绝，**不返回部分矩阵**。
7. 未接线端口不会产出任何报告（失败只返回错误，不落行）。
8. sensitivity 的 `points` 要么为空，要么**完整覆盖计划的所有点**（顺序 = 网格展开顺序）；报告 `completed` ⇔ 父作业落定且所有点 completed。写满后不可变；同网格重试只有同一个父作业。
9. 滚动相关性：`rolling[]` 按基线名字、窗口起点确定性排序，同输入两次调用逐元素相等；`pass = max_corr < threshold`，`method_version` 随响应回传；有效样本不足必须 `409 insufficient_sample`，不得回落成默认通过。
10. LabelSpec（V3.0 M0-01）：`content_hash = lower_hex(sha256("tellurion.research.label_spec/v1" + "\n" + canonical))`，且 canonical **不含** `content_hash`；同 `(label_id, version)` 只允许一个 hash（同 hash 幂等、异 hash 冲突），读回 canonical 与登记字节逐字节一致（含进程重启后）。
11. Batch/Event 差异归因报告（V3.0 M2 T6a）：`report_id` 走既有派生（`run_id=batch_run_id` + `params_hash`（`definition_hash`/`event_run_id`/`tolerance`/归因/`caliber`）+ `input_hash`（两侧指标值））；`report_hash` = 报告体结构体 canonical 的 sha256，对 JSONB 键序重排**不敏感**（同输入两次逐字节相等）；`conclusion=inconclusive` ⇔ `unattributed[]` 非空，**不得**把未归因写成 `consistent`。
12. 双链复核证据链报告（V3.0 M2 T6b）：复核清单两条链各**恰好 5 项闭集**（白皮书 §6.1），缺项必须显式 `absent` 条目；`review_status = 派生(items)`（任一 `unavailable` ⇒ `unavailable`，否则任一 `absent` ⇒ `incomplete`，否则 `complete`），输入里没有 status 字段；`report_id` 走既有派生（`run_id=definition_hash` + `params_hash`（`chain`/`caliber`）+ `input_hash`（items 按项名升序的内容））；`report_hash` = 报告体结构体 canonical 的 sha256，对 JSONB 键序重排不敏感；报告体**不含**结论四态（approved/rejected/challenged）——报告只产证据链，不产批准。

> 上述不变量在 `internal/analysis/*_test.go`、`internal/upstream/*_test.go` 与 `internal/httpapi/api_test.go` 里各自有钉住的用例（恒等式、seed 复现、`report_id` 敏感性、`completed` 不可变、503 线码、缺 point fail-closed）；`internal/httpapi/e2e_test.go` 与 `sensitivity_e2e_test.go` 在真库 / 真 orchestration 进程上复验同一组红线。

## 5. 与契约文档的关系

- 表结构 → `docs/db-schema.md`
- 接口形状 → `docs/api-schema.md`
- 本文件只讲**流向与顺序**，不重复字段定义。
