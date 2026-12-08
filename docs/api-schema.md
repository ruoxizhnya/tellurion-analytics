---
status: active
last-verified: 2026-12-08
verified-by: 2026-12-08 V3.0 M4 T5：新增 `POST /api/analysis/model-evaluation` 与 `GET /api/analysis/model-evaluation-report?report_ref=...`——模型评估（扣费后增量 / 漂移 / 归因）落内容寻址报告（`report_ref = analysis://model-evaluation-reports/<report_id>`，复用既有 `analysis.reports`，`analysis_type=model_evaluation`）；扣费后净增量由本仓算（core 只给基线 / 实际指标），漂移只渲染 core 的 `report_ref + report_hash`，归因复用既有 `AttributionPayload` 与四类闭集；裁决用契约 `model.ModelEvaluation` 四值（无归因 / 无成本 ⇒ `inconclusive`，两侧指标读不到 ⇒ `unavailable` 且不带数值）；`analysis_type` CHECK 扩到 14 值（本单唯一 DDL 变更）；端点面 21 → 23 条（20 条分析面 + 3 条内部面）；contracts pin `v0.31.0` → `v0.32.0`（新增 `model` 窄例外）。此前：2026-12-08 V3.0 M3c T14：新增 `POST /api/analysis/revalidation` 与 `GET /api/analysis/revalidation-report?report_ref=...`——再验证触发（契约 `lifecycle.Trigger`）落内容寻址报告（`report_ref = analysis://revalidation-reports/<report_id>`，复用既有 `analysis.reports`，`analysis_type=revalidation_trigger`，**零 DDL / 零写回**）；`unavailable` 逐字段原样保留、不折算 `not_fired`、不派生退役结论；端点面 19 → 21 条（18 条分析面 + 3 条内部面）；contracts pin `v0.30.0` → `v0.31.0`（新增 `lifecycle` 窄例外）。此前：2026-12-08 V3.0 M3b T9：新增 `POST /api/analysis/actual-vs-expected` 与 `GET /api/analysis/actual-vs-expected-report?report_ref=...`——五维快照（契约 `monitor.ActualVsExpected`）落内容寻址报告（`report_ref = analysis://actual-vs-expected-reports/<report_id>`，复用既有 `analysis.reports`，`analysis_type=actual_vs_expected`，**零 DDL / 零写回**）；TCA 复用既有 `BuildTCAReport`，漂移 / 归因只收可寻址证据，缺输入章节如实 `unavailable`（带 reason，不带数值）；超差且无归因 ⇒ 顶层 `inconclusive`；端点面 17 → 19 条（16 条分析面 + 3 条内部面）；contracts pin `v0.29.0` → `v0.30.0`（新增 `monitor` 窄例外）。此前：2026-12-08 V3.0 M3a T4：新增 `POST /api/analysis/dual-run-diff` 与 `GET /api/analysis/dual-run-diff-report?report_ref=...`——双跑日账（契约 `dualrun.DailyRecord`）落内容寻址报告（`report_ref = analysis://dual-run-diff-reports/<report_id>`，复用既有 `analysis.reports`，`analysis_type=dual_run_diff`，**零 DDL / 零写回**）；四类归因覆盖逐类可复核，超差未归因 ⇒ 该日与窗口都 `inconclusive`；任一链不可用 ⇒ 该日原样 `unavailable`（净值保持 null）；端点面 15 → 17 条（14 条分析面 + 3 条内部面）；contracts pin `v0.25.1` → `v0.29.0`（新增 `dualrun` 窄例外）。此前：2026-12-07 V3.0 M2 T6b：新增 `POST /api/analysis/investment-validation` 与 `POST /api/analysis/technical-validation`——投资 / 技术双重复核**证据链报告**持久化（同一 C-6 模式：内容寻址、复用既有 `analysis.reports`、`report_ref = analysis://investment-validation-reports/<report_id>` / `analysis://technical-validation-reports/<report_id>`）；复核清单两条链各 5 项**闭集**（缺项必须显式 `absent` 条目）；`review_status` 由 items 机械派生（unavailable 优先 > absent ⇒ incomplete > complete），**不走调用方自报**；报告只产证据链、**不产批准**（结论四态归 orchestration 复核声明，C-4）；端点面 13 → 15 条（12 条分析面 + 3 条内部面）；wire 键 `review_status` 与信封作业态 `status` 分名。此前：2026-12-07 V3.0 M2 T6a（裁决 C-6）：新增 `POST /api/analysis/batch-event-diff`——M1 差异归因结果**先持久化**成内容寻址报告（`report_ref = analysis://batch-event-diff-reports/<report_id>`，`report_hash` = 报告体结构体 canonical sha256），复用既有 `analysis.reports`（`analysis_type=batch_event_diff`，**无新表 / 零 DDL**）；三态结论原样、`inconclusive` 必带非空 `unattributed[]`；端点面 12 → 13 条（10 条分析面 + 3 条内部面）。此前：2026-12-06 V3.0 M0-01（以设计 `f435309` 为准复核）：新增 §9「LabelSpec owner 内部面」——三条内部端点、canonical/hash（**排除 `content_hash` / `created_at`**）、引用三分型（对象引用 / 版本化外部引用 / 可空外部引用）、闭集与失败码（`unknown_field` / `unknown_enum` / `unknown_ref` / `hash_mismatch` / `label_spec_not_found` / `label_spec_conflict`）；此前：2026-12-04 I-V40.P4 / E-V40-2：新增 §8「技能诊断产物 `SkillReport` v1」——schema id `analysis.skill_report` / 版本 `v1`，字段与 fail-closed 判据、owner（本仓）、版本策略与门禁锚点；此前：2026-12-01 B2 前置腿（影子对照证据载荷改用 `tellurion-contracts/evidence`，`v0.18.0`）：新增 §6.4.1「窄例外：证据载荷」——owner 是 orchestration 的证据账本（不是 analysis DTO），白名单只含该包；此前：2026-11-30 ANALYTICS-V2-P1C-ROLLING-CORRELATION：§1 correlation 增滚动判定入参 / 响应（`rolling[]` / `max_corr` / `pass` / `method_version`）与口径默认值（窗口 60 / 步长 20 / 最小有效样本 40 / 阈值 0.5），§2 词表新增 `409 insufficient_sample`，§3 写明滚动参数进 `params_hash` 且纯矩阵模式哈希形状不变；此前：2026-11-12 AN-REPORT-CONFLICT-409：§2 词表新增写侧 `409 report_conflict`（同 `report_id` 已 completed 且内容不同），§3 写死「同键同内容 no-op / 异内容 409 不可重试」；2026-11-11 代码-文档对齐审计（kit pin v0.1.4→v0.2.0、R2 owner/形状口径、QT-43 引用改指归档）；2026-11-10 R1 偏差①收口（core K4 三态码 + 本仓按契约 code 映射，§6.1；§2.2 表补 409 两码来源）；2026-11-07 SVC-AN-G4 补五类上游失败（401 / 404 / 409 / 503 / 超时）的本仓返回码与重试口径（§2.2，超时 = 出站 10s context 上界）；2026-11-07 SVC-AN-G1 补 `GET /readyz`（就绪探针：PG + 迁移 + 上游装配，无鉴权不限流）、按身份限流（429 `rate_limited`）、上游 4xx/5xx 映射表（§2.1）、幂等语义写死（§3）与「无列表面」声明（§1）；2026-10-26 H6（R2 owner 落本仓 + 触发条件成文于 §6.4；`service` 服务间角色入策略表，ADR-0004）与 SVC-AN-G0（`GET /healthz`）
---

# API Schema — tellurion-analytics

> **实现状态（2026-12-08）**：23 个端点全部在 `internal/httpapi` 落盘（20 条分析面 + 3 条 M0 LabelSpec 内部面）；计算面在 `internal/analysis`（纯函数）；**PG Store、启动迁移与四个上游适配器已接线**（`cmd/analyticsservice` 的 `-dsn` / `-core-url` / `-data-url` / `-artifact-url` / `-orchestration-url`，各自也可用同名 `ANALYTICS_*` 环境变量）。
> **未配置的端口**仍 fail-closed 成 `503 dependency_unavailable`，**不伪造结果、不返回空报告**。sensitivity 的父作业队列（X5b / W6）已接：提交建 pending 报告，`GET /reports/{id}` 轮询父汇总并逐点回填。可用性取决于部署配置（历史施工记录见 `docs/archive/tasks-archive-2026-11.md` 的 QT-43 / W8）。

> **契约地位**：HTTP，**全部只读语义**（POST 表示"提交计算"，不改上游）。重计算走异步 job。
> 本文件是**本仓对外接口的唯一真相源**。代码与它不一致时，先判断谁错：契约错 → 改本文 + 立 ADR；实现错 → 改代码。
> 跨仓消费方（core / agent / ui / 其他服务）按本文件编码，**不读本仓实现**。
> **请求 / 响应形状**：本文只冻结**路径、错误码、幂等与兼容**；逐端点的目标签名、DTO 字段与版本策略见 `ARCHITECTURE.md` §9（M8 接口对表），两处必须同步改，不复制形状。
> **鉴权（2026-10-25 已接线，ADR-0003；2026-10-26 加 `service` 档，ADR-0004）**：机制在 kit `auth/httpadapter`（Bearer → `Parse` →
> `kind=access` → 角色 any-of；`v0.1.4` 起 `role=service` 不再要求 subject 是 `int64`，否则裁-17 的 `sub=service:<repo>` 在本仓恒 401；本仓 pin `v0.2.0`），策略表在本仓 `internal/httpapi/policy.go`；**23 条端点全部**过闸且 fail-closed：
> 未装配 Authorizer → 503，无凭证 / 坏 token → 401，越权 → 403。**23 条端点全部**过闸且 fail-closed：16 个 POST = trader（+ admin + **service**），9 个 GET = viewer（+ trader + admin + **service**）。
> 无 secret + 无显式声明 + 回环 = 第 2 态（读公开、写 `503 auth_unavailable`），非回环 = **拒绝启动**；无 secret + 显式声明 = 任何绑定放开（启动 WARN）。现状登记见 §7。
> **前置现状**：sensitivity 的父作业队列走 G7/X5b（`tellurion-orchestration` QT-44，**W6 已落**）；结果读取走 core 的 **R1 持久读面**（B6-3 `8537ffd`，2026-10-25：`backtest_jobs.result_status` 是 `status` 的唯一权威；`completed` 且 `invalid` 仍返 200（本仓映射 409 `run_result_invalid`），2026-11-10 K4 / 裁决 ⑲ 起 pending/running → 409 `run_result_incomplete`、failed → 409 `run_result_failed`，偏差见 §6.1）；基准走 X1b（已落）；holdings / 因子暴露走 interim artifact 面（R2 的 **DTO owner 已裁 = 本仓**，消费端形状冻结在 §6.2；wire 面仍 interim）。缺依赖即报错，不降级出假报告。

## 1. 接口面

| 方法 | 路径 | 入参 → 出参 |
|---|---|---|
| POST | `/api/analysis/metrics` | `{run_id}` → 绩效指标全集（含收益类补齐） |
| POST | `/api/analysis/benchmark` | `{run_id, benchmark_code}` → 超额 / IR / 跟踪误差 / 滚动对比 |
| POST | `/api/analysis/attribution` | `{run_id, method: brinson\|factor}` → 归因表 |
| POST | `/api/analysis/sensitivity` | `{run_id, param_grid}` → 202 `{report_id, status:"pending", parent_job_id}`（**异步 job**；父作业 = X5b） |
| POST | `/api/analysis/montecarlo` | `{run_id, n, seed, purpose?}` → 分布 / 置信区间（**异步 job**） |
| POST | `/api/analysis/correlation` | `{run_ids[]}` → 相关性矩阵；加 `{baseline_run_ids[], candidate_run_id, window?, threshold?}` → 矩阵 + 滚动相关性判定（v2 P1c） |
| POST | `/api/analysis/walkforward-report` | `{parent_job_id}` → **同步**产出 WFA 报告：读编排父记录 → 逐腿结果 → core 聚合 → 落内容寻址 → 回填父记录坐标；响应追加 `report_ref` / `report_hash`（v2 V-27.P3） |
| POST | `/api/analysis/batch-event-diff` | M1 差异归因输入（`definition_hash` / 两侧 run 坐标 / 两侧 metrics / `tolerance` / `attributions`）→ **同步**落内容寻址报告，追加 `report_ref` / `report_hash`；结论三态 + `unattributed[]`（V3.0 M2 T6a / 裁决 C-6） |
| POST | `/api/analysis/investment-validation` | 投资复核链输入（`chain="investment"` / `definition_hash` / 复核清单**恰好 5 项**）→ **同步**落内容寻址报告，追加 `report_ref` / `report_hash`；`review_status` 由 items 机械派生（V3.0 M2 T6b） |
| POST | `/api/analysis/technical-validation` | 技术复核链输入（`chain="technical"` / `definition_hash` / 复核清单**恰好 5 项**）→ **同步**落内容寻址报告，追加 `report_ref` / `report_hash`；`review_status` 由 items 机械派生（V3.0 M2 T6b） |
| POST | `/api/analysis/dual-run-diff` | 双跑日账输入（`dual_run_id` / 两条定义 hash / `tolerance_ref` / 窗口 / 生成元数据 / `days[]` = 契约 `dualrun.DailyRecord`）→ **同步**落内容寻址报告，追加 `report_ref` / `report_hash`；四类归因覆盖 + 未归因落 `inconclusive`（V3.0 M3a T4） |
| GET | `/api/analysis/dual-run-diff-report?report_ref=...` | 按 `report_ref` 只读回读双跑差异报告（同一份 body + 复算的 `report_hash`）（V3.0 M3a T4） |
| POST | `/api/analysis/actual-vs-expected` | 五维快照输入（`paper_id` / `definition_hash` / 窗口 / 生成元数据 / `snapshots[]` = 契约 `monitor.ActualVsExpected`；可选 `tca_records` / `tca_evidence` / `drift_evidence` / `attribution`）→ **同步**落内容寻址报告，追加 `report_ref` / `report_hash`；五维覆盖 + 容差分布 + 未归因落 `inconclusive`（V3.0 M3b T9） |
| GET | `/api/analysis/actual-vs-expected-report?report_ref=...` | 按 `report_ref` 只读回读五维「实际 vs 预期」报告（同一份 body + 复算的 `report_hash`）（V3.0 M3b T9） |
| POST | `/api/analysis/revalidation` | 再验证触发输入（`definition_hash` / 生成元数据 / `triggers[]` = 契约 `lifecycle.Trigger`）→ **同步**落内容寻址报告，追加 `report_ref` / `report_hash`；八类三态计数 + `fired_kinds`，`unavailable` 原样保留、不派生退役结论（V3.0 M3c T14） |
| GET | `/api/analysis/revalidation-report?report_ref=...` | 按 `report_ref` 只读回读再验证触发证据报告（同一份 body + 复算的 `report_hash`）（V3.0 M3c T14） |
| POST | `/api/analysis/model-evaluation` | 模型评估输入（`eval_id` / `artifact_hash` / `definition_hash` / `baseline_ref` / `protocol_ref` / 窗口 / 生成元数据；`baseline_metrics` / `model_metrics` = core 已算指标 + `report_ref + report_hash`；成本 = `tca_records` 或 `cost_bps` 二选一；`drift` / `attribution` 可选）→ **同步**落内容寻址报告，追加 `report_ref` / `report_hash`；报告内 `evaluation` 为契约 `model.ModelEvaluation`（四值裁决 + 扣费后增量 + `content_hash`），无成本 / 无归因 ⇒ `inconclusive`，两侧指标读不到 ⇒ `unavailable`（不带数值）（V3.0 M4 T5） |
| GET | `/api/analysis/model-evaluation-report?report_ref=...` | 按 `report_ref` 只读回读模型评估报告（同一份 body + 复算的 `report_hash`）（V3.0 M4 T5） |
| GET | `/api/analysis/reports/{id}` | 报告（JSON / HTML） |
| GET | `/api/analysis/reports/{id}/export?format=html\|csv` | 导出（**pdf 已裁为非目标**，见 `ARCHITECTURE.md` §9.7 R5） |
| POST | `/internal/research/labels` | **内部写面**（V3.0 M0-01）：登记不可变 `LabelSpec` 版本，`{...label_spec, content_hash}` → 读回形状 + `created_at`；hash 由服务端重算（§9） |
| GET | `/internal/research/labels/{id}/{version}` | **内部读面**：按 `(label_id, version)` 读回已登记版本；不解析「最新版本」 |
| GET | `/internal/research/labels/{id}/{version}/caliber` | **口径引用读面**：只回 `return_definition_ref` / `metric_caliber_ref` / `primary_metrics`，**不重算指标** |

> **两段端点面（2026-12-06，V3.0 M0-01；2026-12-07 加 T6a、T6b；2026-12-08 加 M3a/b/c 与 M4 T5）**：前 20 条是**对外分析面**；末尾 3 条是 **M0 的 LabelSpec owner 内部面**（orchestration / agent 的服务间调用），不在跨仓公开承诺里，但同样过鉴权闸与按身份限流。契约正文见 §9。

> **进程探针（2026-10-26，SVC-AN-G0）**：`GET /healthz` 返回 `200 text/plain "ok"`，挂在 `internal/httpapi` 之外、**不经鉴权**（探针必须无凭证可用）。
> 它只表示进程在监听，**不**表示上游已接线——上游缺失仍是端点级 `503 dependency_unavailable`。Dockerfile / compose 的 `HEALTHCHECK` 消费它。
> 因此上表仍是**20 个分析端点**的契约面（外加 M0 的 3 条内部面）；`/healthz` 是部署面，不参与角色策略表。

> **就绪探针（2026-11-07，SVC-AN-G1；2026-12-06 扩表）**：`GET /readyz` 回答「能不能出报告」，与 `/healthz` 的「进程活着」分工固定：
> ① PG 池可连；② `analysis.*` 六张表（reports / benchmarks / sensitivity_runs / mc_runs / attribution / **label_specs**）已迁移；③ 四个上游端口（results / benchmarks / holdings / factors / queue）装齐。
> 任一不满足 → `503`，响应体 `{"status":"not_ready","store":"postgres|memory|unwired","missing":[...],"error":"..."}` **点名缺什么**；三者齐 → `200 {"status":"ready","store":"postgres"}`。
> `store=memory`（未配 `-dsn`）恒 `503`——结果不落 `analysis.*`，进程活着不等于能出报告。`/readyz` 与 `/healthz` 一样直接挂载、**不经鉴权与限流**。

> **无列表面（2026-11-07）**：本仓只有按 `report_id` 取回（`GET /reports/{id}`）与两种导出，**不提供报告列表端点**，因此也**不提供** `limit` / `cursor` 分页参数。列表归 UI / core；要枚举请从 core 的 run 面出发再按 id 取报告。

**响应公共前缀**：所有**同步计算端点**（metrics / benchmark / attribution / correlation）与 `GET /reports/{id}` 的 2xx 报告体，都以 `{report_id, run_id, analysis_type, status}` 开头，随后才是各类型载荷。异步提交端点（sensitivity / montecarlo）只返回 `{report_id, status:"pending"}`；sensitivity 额外带 `parent_job_id`（X5b 父作业，2026-10-25 加，可缺省），完整信封由 `GET /reports/{id}` 给出。

**sensitivity 的完成语义（2026-10-25，W8）**：
- 提交成功只代表网格已交给父作业，报告 `pending`；`GET /reports/{id}` 会读一次父作业并推进（读路径轮询，无后台线程）。
- 父作业落定后，`analysis.sensitivity_runs.points` 一次性写满，点顺序 = 网格展开顺序（参数名字典序、最后一维最快）；报告只有在**每个点都 completed** 时才 `completed`。
- 任一点 `invalid` / `failed` ⇒ 报告 `failed`（`error` 逐点点名，points 仍完整落库）；**缺失的点不补齐**（父 total / 点数对不上 ⇒ `failed` 且不写 points）。
- 上限 100 点（与 orchestration 的 `MaxBatchTasks` 同值），超限 `400 invalid_params`。

**两处实现口径（契约已同步）**：

- `metrics` 的 `computed` 只有 `volatility / var_95 / cvar_95`；**`beta` 不在 metrics 报告里**——它需要基准序列，归 `benchmark` 报告（`ARCHITECTURE.md` §9.4）。`sources` 标注 `from_result` 与 `computed` 各自的来源。
- `correlation` 的报告 `run_id` 是**去重保序后的逗号拼接**（如 `"r1,r2,r3"`）；矩阵行序即 `strategies` 顺序。滚动模式省略 `run_ids` 时，矩阵取 `baseline_run_ids` 与 `candidate_run_id` 的并集（去重保序）；省略时报告 `run_id` 也按该并集拼接。

**correlation 的滚动判定（2026-11-30，v2 P1c / ODR-075 D3）**：

- 触发：请求带任一滚动字段（`baseline_run_ids` / `candidate_run_id` / `window` / `threshold`）即进入滚动模式；一个都不带 ⇒ 纯矩阵模式，响应与旧版逐字节一致（新字段 `omitempty`）。
- 必填与缺省：滚动模式 `baseline_run_ids`（非空、去重、不得含 `candidate_run_id`）与 `candidate_run_id` 必填；`run_ids` 可省略。`window` 缺省 **60**，`threshold` 缺省 **0.5**（`0` 视为缺省），步长固定 **20**，最小有效样本 **40**。
- 响应追加：`rolling[]`（`{baseline_run_id, window_start, window_end, correlation}`，窗口下标为共同收益序列的闭区间，基线按名字排序、窗口按起点升序）、`max_corr`（全部窗口相关系数绝对值的最大值）、`pass`（`max_corr < threshold`）、`method_version`（当前 `rolling-pearson.v1`）。
- **`pass` 只是机器证据**：采用 / 拒绝由门禁记录裁决，服务不拥有人工决策权。口径（窗口 / 步长 / 最小样本 / 判定式）任何调整都必须升 `method_version` 并回传。
- 有效样本不足（数据短于窗口，或请求的 `window` 低于 40）⇒ `409 insufficient_sample`，**不得**回落成默认通过；任一 run 不可用 / 点数不足沿用原有 4xx，不返回部分矩阵或部分滚动结果。
- 窗口内任一序列方差为 0 ⇒ `409 run_result_incomplete`（`missing` = `non-degenerate returns of <candidate> / <baseline>`）。

**walkforward-report 的报告出口（2026-12-01，v2 V-27.P3 / ADR-039 T1）**：

- **显式同步**：一次 POST 就走完「读编排父记录 → 读逐腿 run 结果 → 调 core `POST /api/walkforward/metrics` 拿汇总 → 组装报告 → 落 `analysis.reports` → `PATCH /api/runs/parents/{id}/report` 回填坐标」。**不排后台任务、不轮询父作业、不挂父作业完成事件**——父作业的完成归编排，报告是本仓的读面产物。
- **无指标算法**：`summary` 是 core 回执逐字段原样（`avg_test_sharpe` / `pass_rate` / `overfit_score` / `prob_no_overfit` / `stability_score` / `folds[].oos_vs_train` / `undefined_metrics`）；逐窗四值（`train_sharpe` / `test_sharpe` / `test_return` / `test_max_drawdown`）取自 run 结果里**上游已算**的字段。本仓不复制任何公式。
- **半份结果不出报告**：父作业未终态、汇总缺窗、任窗 `pending` / `invalid` / `failed` 一律拒绝。`pending` ⇒ 409 `run_result_incomplete`（`missing=walkforward_windows`，`error` 点名折号）；`failed` ⇒ 409 `run_result_failed`（点名折号）；`invalid` ⇒ 409 `run_result_invalid` + `invalid_reasons`（逐窗点名）。
- **内容寻址**：报告体落 `analysis.reports`（`analysis_type='walkforward'`, `run_id=parent_job_id`），`report_ref = analysis://walkforward-reports/<report_id>`，`report_hash` = 报告体**规范化再哈希**（结构体 canonical，不用 JSONB 落库字节——后者会被重排键序 / 改写数字格式）。
- **同值重放幂等、换一份 409**：报告身份 = 父身份（`plan_hash` / 窗锁 / `oos_*`）+ 逐窗输入（run id、K9 状态、结果 hash、core 汇总 hash）。同值重放返回同一 `report_id` 与同一坐标（编排侧 200）；输入变了 ⇒ 新 `report_id`，写回被母记录以 **409 `report_conflict`** 拒掉 ⇒ 本仓原样上抛，**不重试、不覆盖、不删**新报告。
- **父记录只存坐标**：编排的 `parent_jobs` 只记 `report_ref` / `report_hash`，指标内容只在本仓。

**batch-event-diff 的报告出口（2026-12-07，V3.0 M2 T6a / 裁决 C-6）**：

> 设计：`tellurion-docs:docs/design/v3-0-m2-implementation-design.md` §2 C-6、§3.1（`batch_event_diff` 类目生产者 = analytics）。判据本体是 M1 T7 的 `BuildBatchEventDiff`（`internal/analysis/batch_event_diff.go`，四类归因闭集 + 三态结论），**本次不改它的判定逻辑**，只加持久化外壳（`batch_event_diff_report.go`）。

- **为什么必须持久化**：bundle 不得重算指标（ADR-048 / ADR-053 D10）。纯内存读模型没有 `ref/hash` 可引用，喂不动门禁；因此差异归因**先落成内容寻址报告**，`EvidenceBundle.batch_event_diff` 只引用本报告的 `report_ref` + `report_hash`。
- **请求 = M1 输入形状**（严格解码、拒未知字段）：`definition_hash`（必填，64 位小写 hex）、`batch_run_id` / `event_run_id`（必填，空串即 400）、`batch` / `event`（各四值 `total_return` / `sharpe` / `max_drawdown` / `trade_count`，**调用方给的上游已算好的数**）、`tolerance`（≥0，0 = 严格相等）、`attributions[]`（`{metric, class, amount, evidence_ref}`，可省 = 零归因）。缺坐标一律 `400 invalid_params`，**不用空串补**。
- **响应**：公共信封（`report_id` / `run_id` / `analysis_type=batch_event_diff` / `status=completed`）+ 报告体（`deltas[]` 按指标升序、`attributions[]`、`unattributed[]`、`conclusion`、`caliber=batch_event_diff.v1`、两侧坐标与 metrics）+ 端点级 `report_ref` / `report_hash`。坐标**不进报告体**：`report_hash` 是报告体的指纹，写进体里就是自指。
- **内容寻址**：`report_id` = 既有 `ReportID(run_id=batch_run_id, analysis_type, params_hash, input_hash, seed=nil, metrics_version)`（**不改既有 ID 形状**）；`params_hash` = `definition_hash` + `event_run_id` + `tolerance` + 排好序的归因 + `caliber`；`input_hash` = 两侧指标值。`report_ref = analysis://batch-event-diff-reports/<report_id>`、`report_hash` = 报告体结构体 canonical 的 sha256（既有 `hashJSON`，**不用** JSONB 落库字节——后者会被重排键序）。
- **三态语义原样**：`consistent`（无超容差 delta）/ `inconsistent_attributed`（每条 delta 都被证据-backed 归因覆盖）/ `inconclusive`（有 delta 未归因，**必须**带非空 `unattributed[]`）。落库前再校验一次「结论 ↔ 未归因列表」自洽（`conclusion=inconclusive` 却没有未归因 / 有未归因却宣称一致 = 400，不静默落一份自相矛盾的报告）。
- **只读回读**：`GET /api/analysis/reports/{id}` 复用既有 handler，返回 `{..., analysis_type:"batch_event_diff", status:"completed", report:{...}}`；`report_hash` 可从回读报告体逐字节复算。
- **存储**：落**既有** `analysis.reports` 一行（`analysis_type='batch_event_diff'`，`run_id=batch_run_id`，`input_hash` / `params_hash` 进既有列）。**无新表、零 DDL**；不为它另立一本报告账。
- **幂等**：同输入两次 ⇒ 同 `report_id` / 同 `report_ref` / 同 `report_hash`、响应体逐字节一致，第二次走重放不重复落行；换归因（不同证据）或换指标值 ⇒ 新报告。
- **可执行锚点**：`TestBatchEventDiffReportPersists`、`TestBatchEventDiffReportDeterministic`、`TestBatchEventDiffInconclusiveKeepsUnattributed`、`TestBatchEventDiffRejectsMissingDefinitionHash`（wire）；`TestBatchEventDiffReportHashIgnoresKeyOrder`、`TestBatchEventDiffReplayDoesNotReland`（领域）。

**investment / technical-validation 的报告出口（2026-12-07，V3.0 M2 T6b）**：

> 设计：`tellurion-docs:docs/design/v3-0-m2-implementation-design.md` §1 第 1 条、§3.3、§6（双链报告 owner = analytics，内容寻址 + 只读端点）。持久化外壳照 T6a 同一模式（`internal/analysis/review_chains_report.go`），判据在 `review_chains.go`。

- **报告只产「证据链」，不产「批准」**：报告体只有 `review_status` 三态（complete / incomplete / unavailable）与逐项声明；结论四态（`approved` / `rejected` / `challenged` / `incomplete`）是复核**声明**，归 orchestration 的 `/api/promotions/reviews`（设计 C-4 / T3）。bundle 的 `conclusion=approved` 由调用方在报告齐备后写入编排侧证据行——本仓报告体里**不出现**这四个词，防「报告自己批准自己」。
- **复核清单是闭集**（白皮书 §6.1，不得增删）：投资 `investment` = `hypothesis_economic_mechanism` / `universe_label_baseline_fit` / `oos_cost_capacity_exposure` / `multiple_testing` / `return_concentration`；技术 `technical` = `definition_fidelity` / `artifact_identity` / `test_and_replay_coverage` / `permission_and_rollback` / `batch_event_diff_explained`。
- **请求**（严格解码、拒未知字段，**没有 status 字段**）：`chain`（必须与端点一致，错链 400）、`definition_hash`（必填，64 位小写 hex）、`items[]`（**恰好覆盖该链 5 项闭集**；缺项 = 没查，必须显式 `absent` 条目，省略即 400 并点名缺哪项）。每项：`item` / `status`（present / absent / unavailable 闭集）/ `ref` / `hash` / `note`——`present` 必须带 `ref`（`scheme://` 形式）+ `hash`（64 位小写 hex），`absent` / `unavailable` 必须不带坐标且 `note` 非空（为什么没查 / 为什么拿不到）。重复项、闭集外项一律 400。
- **`review_status` 机械派生（不走调用方自报）**：任一 `unavailable` ⇒ `unavailable`（优先级最高）；否则任一 `absent` ⇒ `incomplete`；否则 `complete`——与 T2 bundle 的 coverage 同判据。输入形状里没有 status 字段；wire 键名用 `review_status` 而不是 `status`，与扁平信封的作业态 `status`（completed / pending / failed）分名，两个「状态」语义互不覆盖。
- **响应**：公共信封（`report_id` / `run_id` / `analysis_type` / `status=completed`）+ 报告体（`chain` / `definition_hash` / `items[]` / `review_status` / `caliber`）+ 端点级 `report_ref` / `report_hash`（坐标不进报告体，防自指）。`report_ref = analysis://investment-validation-reports/<report_id>` 或 `analysis://technical-validation-reports/<report_id>`。
- **内容寻址与幂等**：`report_id` = 既有 `ReportID(run_id=definition_hash, analysis_type, params_hash, input_hash, seed=nil, metrics_version)`；`params_hash` = `chain` + `caliber`；`input_hash` = `items`（按项名升序的内容，输入顺序不同同键）。同输入两次 ⇒ 同 `report_id` / 同 `report_ref` / 同 `report_hash`、不重复落行；换链、换 items（含任一项的坐标或 note）⇒ 新报告。
- **存储**：落**既有** `analysis.reports` 一行（`analysis_type='investment_validation'` / `'technical_validation'`，`run_id` 列放 `definition_hash`——复核没有 run 概念，不造 run id）。**无新表、零 DDL**。本仓不重算指标、不读 core、不写编排侧证据——报告只聚合调用方给的坐标。
- **可执行锚点**：`TestInvestmentValidationReportEndpoint`、`TestTechnicalValidationReportEndpoint`（wire，含「自报 status 被严格解码拒掉」）；`TestReviewChainReportStatusDerivedFromItems`、`TestReviewChainReportPersistsAndReplays`、`TestReviewChainReportRejectsMissingItem`、`TestReviewChainReportRejectsPresentWithoutRef`、`TestReviewChainReportRejectsBadDefinitionHash`（领域）。

**dual-run-diff 的报告出口（2026-12-08，V3.0 M3a T4）**：

> 设计：`tellurion-docs:docs/design/v3-0-m3-implementation-design.md` §4.1（`DailyRecord` / `DiffConclusion`）、§6（三态与 fail-closed）、§7（analytics 内容寻址报告 + 只读端点）、§9.1 T4。持久化外壳照 M2 T6a 同一模式（`internal/analysis/dual_run_diff_report.go`）；形状本体在 contracts `dualrun`（本仓不复制 parallel 形状）。

- **本仓只汇总、不判定**：容差判定与逐日结论归 core T3；本仓不重算指标、不做状态迁移，只核对「上游给的逐日结论是否自相矛盾」并落报告。
- **请求**（严格解码、拒未知字段）：`dual_run_id`（32 位小写 hex）、`candidate_definition_hash` / `authority_definition_hash`（64 位小写 hex）、`tolerance_ref`（非空）、`window_start` / `window_end`（`YYYY-MM-DD`，闭区间，start ≤ end）、`generated_by`（非空）、`generated_at`（UTC 秒、`Z` 结尾，不带小数位）、`days[]`（≥1 条契约 `dualrun.DailyRecord`；`dual_run_id` 必须与报告一致、`trading_day` 落在窗口内且不重复）。缺项 / 越界 / 未知枚举 / 未知字段一律 `400 invalid_params`。
- **强制规则**（fail-closed）：① 存在超差但没有归因 ⇒ 该日只能是 `inconclusive`（宣称 `consistent` 是自相矛盾）；② 任一链 `status != ok` ⇒ 该日原样保留 `unavailable`，净值保持 `null`（不折算 0）；③ `consistent` 日不得带 `exceed_items`（契约钉住）；④ 窗口级结论按 `unavailable > inconclusive > inconsistent_attributed > consistent` 取——任一天不可用 / 未归因，窗口就不宣称一致。
- **响应**：公共信封（`report_id` / `run_id=dual_run_id` / `analysis_type=dual_run_diff` / `status=completed`）+ 报告体（`days[]` 按交易日升序、每日带契约行指纹 `day_hash`；`summary` = 四值结论计数、逐条 `exceed_items`（`trading_day` / `dimension` / `metric` / `actual` / `expected` / `delta`）、四类归因覆盖 `attribution_coverage`（cost / timing / constraint / approximation 的引用日数 + `unused[]`）、窗口 `conclusion`）+ 端点级 `report_ref` / `report_hash`。坐标不进报告体（防 `report_hash` 自指）。
- **内容寻址**：`report_id` = 既有 `ReportID(run_id=dual_run_id, analysis_type, params_hash, input_hash, seed=nil, metrics_version)`；`params_hash` = 身份 + 窗口 + `tolerance_ref` + 生成元数据 + `caliber`；`input_hash` = 规范化后的逐日记录（日序 / 决策号 / 超差条目 / 归因均排集合序）。`report_ref = analysis://dual-run-diff-reports/<report_id>`，`report_hash` = 报告体结构体 canonical 的 sha256（既有 `hashJSON`，不用 JSONB 落库字节）。
- **只读回读**：`GET /api/analysis/dual-run-diff-report?report_ref=...` 按 ref 取回同一份报告并复算 `report_hash`；`GET /api/analysis/reports/{id}` 仍可读同一行（path 与 ref 指向同一份）。ref 指向别的报告族 / 别的报告类型 ⇒ `404 report_not_found`。
- **存储**：落**既有** `analysis.reports` 一行（`analysis_type='dual_run_diff'`）。**无新表、零 DDL、零写回上游**。
- **幂等**：同输入两次 ⇒ 同 `report_id` / 同 `report_ref` / 同 `report_hash`、响应体逐字节一致，第二次走重放不重复落行；换逐日事实 / 换窗口 / 换生成时刻 ⇒ 新报告。
- **可执行锚点**：`TestDualRunDiffReportPersistsAndIsRefAddressable`、`TestDualRunDiffReportDeterministic`、`TestDualRunDiffReportRejectsInvalidInput`（wire）；`TestDualRunDiffReportHashIsDeterministic`、`TestDualRunDiffUnattributedExceedIsInconclusive`、`TestDualRunDiffUnavailableDayIsPreserved`、`TestDualRunDiffRejectsInvalidInput`、`TestDualRunDiffReportRefAddressable`、`TestDualRunDiffReplayDoesNotReland`（领域）。

**actual-vs-expected 的报告出口（2026-12-08，V3.0 M3b T9）**：

> 设计：`tellurion-docs:docs/design/v3-0-m3-implementation-design.md` §4.2（`monitor` 字段与规则）、§5 / §6（canonical / 三态）、§9.2 T9。持久化外壳照 M3a 同一模式（`internal/analysis/actual_vs_expected_report.go`）；形状本体在 contracts `monitor`（本仓不复制 parallel 形状，也不重算 `snapshot_id` / `content_hash`）。

- **本仓只汇总、不重算**：actual = core 执行账、expected = ForwardPaper spec / 基线，五维计算归 core T8；本仓逐条调契约 `Validate` 复核（伪造 hash / 缺维 / `unavailable` 带数值一律 `400`，不纠正），只做覆盖统计 + TCA / 漂移 / 归因章节 + 落报告（ADR-048）。
- **请求**（严格解码、拒未知字段）：`paper_id`（非空，报告 `run_id` 列）、`definition_hash`（64 位小写 hex）、`window_start` / `window_end`（`YYYY-MM-DD`，闭区间，start ≤ end）、`generated_by`（非空）、`generated_at`（UTC 秒、`Z` 结尾，不带小数位）、`snapshots[]`（≥1 条契约 `monitor.ActualVsExpected`；`definition_hash` 必须与报告一致、周期落在窗口内、`snapshot_id` 不重复）。可选：`tca_records[]`（core 权威账本逐笔分解的只读镜像）、`tca_evidence` / `drift_evidence`（`report_ref` 带 `://` + `report_hash` 64 位小写 hex）、`attribution`（`attributed_to[]` 四类闭集 / `payload` = 既有归因报告体 / `evidence`）。
- **TCA / 漂移 / 归因三节**：给了 `tca_records` ⇒ 调**既有** `BuildTCAReport`（`tca.go`，不复制成本公式）汇总；只给 `tca_evidence` ⇒ 章节 `present` 但本报告不复算数字。`drift_evidence` 缺省 ⇒ `unavailable`（本仓没有漂移检测实现，不发明口径）。`attribution` 缺省或三样都空 ⇒ `unavailable`。**`unavailable` 章节不带任何数值，`reason` 必填**（不得省略成「没有问题」）。
- **强制规则**（fail-closed）：① 存在超差且没有任何归因覆盖 ⇒ 顶层 `conclusion=inconclusive`（「未归因不得宣称一致」）；② 任一快照 `coverage=unavailable` ⇒ 顶层不得 `consistent`（窗口 `coverage` 与 `conclusion` 都落 `unavailable`）；③ 有超差且已归因 ⇒ `inconsistent_attributed`；④ 全在容差内 ⇒ `consistent`。结论四值**复用双跑词表**（`dualrun.Conclusion`），不新造第三套三态。
- **响应**：公共信封（`report_id` / `run_id=paper_id` / `analysis_type=actual_vs_expected` / `status=completed`）+ 报告体（`snapshots[]` = 规范化后快照原文（周期升序、维度内指标按 name 升序）、`summary` = 逐快照汇总行 / 五维覆盖计数（present / absent / unavailable / metrics / within / exceeded / tolerance_unavailable，按设计 §4.2 的 returns / exposure / fills / risk / stability 排列）/ `unresolved` 合集 / 容差分布 / 窗口 `coverage` / `tca` / `drift` / `attribution` / 窗口 `conclusion`）+ 端点级 `report_ref` / `report_hash`。坐标不进报告体（防 `report_hash` 自指）。
- **内容寻址**：`report_id` = 既有 `ReportID(run_id=paper_id, analysis_type, params_hash, input_hash, seed=nil, metrics_version)`；`params_hash` = `paper_id` + `definition_hash` + 窗口 + 生成元数据 + `caliber`；`input_hash` = 规范化后的快照 + 三个证据章节。`report_ref = analysis://actual-vs-expected-reports/<report_id>`，`report_hash` = 报告体结构体 canonical 的 sha256（既有 `hashJSON`，不用 JSONB 落库字节）。
- **只读回读**：`GET /api/analysis/actual-vs-expected-report?report_ref=...` 按 ref 取回同一份报告并复算 `report_hash`；`GET /api/analysis/reports/{id}` 仍可读同一行（path 与 ref 指向同一份）。ref 指向别的报告族 / 别的报告类型 ⇒ `404 report_not_found`。
- **存储**：落**既有** `analysis.reports` 一行（`analysis_type='actual_vs_expected'`）。**无新表、零 DDL、零写回上游**（CHECK 未扩的缺口见 `db-schema.md` §1）。
- **幂等**：同输入两次 ⇒ 同 `report_id` / 同 `report_ref` / 同 `report_hash`、响应体逐字节一致，第二次走重放不重复落行；换快照事实 / 换证据 / 换窗口 / 换生成时刻 ⇒ 新报告。
- **可执行锚点**：`TestActualVsExpectedReportPersistsAndIsRefAddressable`、`TestActualVsExpectedReportDeterministic`、`TestActualVsExpectedReportRejectsInvalidInput`（wire）；`TestActualVsExpectedReportCarriesSnapshotsAndSummary`、`TestActualVsExpectedReportHashIsDeterministic`、`TestActualVsExpectedUnattributedExceedIsInconclusive`、`TestActualVsExpectedMissingEvidenceIsUnavailable`、`TestActualVsExpectedRejectsInvalidInput`、`TestActualVsExpectedReportRefAddressable`、`TestActualVsExpectedReplayDoesNotReland`（领域）。

**revalidation 的报告出口（2026-12-08，V3.0 M3c T14）**：

> 设计：`tellurion-docs:docs/design/v3-0-m3-implementation-design.md` §4.3（`lifecycle.Trigger` 字段）、§5 / §6（canonical / 三态）、§8.4（再验证触发纪律）、§9.3 T14；裁决 D-5 / D-7。持久化外壳照 M3a / M3b 同一模式（`internal/analysis/revalidation_report.go`）；形状本体在 contracts `lifecycle`（本仓不复制 parallel 形状，也不重算 `trigger_hash`）。

- **本仓只陈述观测事实**：八类触发的可观测源与判据归 orchestration T13，退役状态机归 strategy T12；本仓逐条调契约 `Validate` 复核（伪造 `trigger_hash` / 未知 kind / 状态越界 / `unavailable` 缺 reason 一律 `400`，不纠正），只做规范化 + 三态计数 + 落报告。报告**不含**「是否退役 / 是否该暂停」的结论字段（触发不产生状态迁移，设计 §4.3 规则 6 / D-5）。
- **请求**（严格解码、拒未知字段）：`definition_hash`（64 位小写 hex，报告主体）、`generated_by`（非空）、`generated_at`（UTC 秒、`Z` 结尾，不带小数位）、`triggers[]`（≥1 条契约 `lifecycle.Trigger`；每条 `definition_hash` 必须与报告一致、`trigger_hash` 不重复）。触发形状**没有 `to` 字段**，报文里带 `to` 会被严格解码的未知字段门拒掉（从形状上排除「触发即迁移」）。
- **`unavailable` 原样保留**（fail-closed）：`state` / `reason` / `source_ref` / `observed_at` / `trigger_hash` 逐字段照抄，**不得**折算成 `not_fired`，也不得裁剪 reason（设计 §8.4）。汇总里 `unavailable` 单独计数。
- **规范化**：触发按 `(observed_at 升序, 八类冻结顺序, trigger_id 升序)` 排序——同一输入换书写顺序不产生第二份报告 / 第二个 `report_hash`。八类冻结顺序：`snapshot_changed` / `label_changed` / `definition_changed` / `execution_semantics_changed` / `drift_detected` / `cost_capacity_invalid` / `dependency_upgraded` / `dormant_restart`（设计 §4.3）。
- **响应**：公共信封（`report_id` / `run_id=definition_hash` / `analysis_type=revalidation_trigger` / `status=completed`）+ 报告体（`definition_hash` / `generated_by` / `generated_at` / `caliber` / `triggers[]` = 规范化后的触发原文 / `summary` = `trigger_count` + 三态总计数 + 八类逐类 `{kind, fired, not_fired, unavailable}`（冻结顺序）+ `fired_kinds`（冻结顺序））+ 端点级 `report_ref` / `report_hash`。坐标不进报告体（防 `report_hash` 自指）。
- **内容寻址**：`report_id` = 既有 `ReportID(run_id=definition_hash, analysis_type, params_hash, input_hash, seed=nil, metrics_version)`；`params_hash` = `definition_hash` + `generated_by` + `generated_at` + `caliber`；`input_hash` = **规范化后**的触发原文。`report_ref = analysis://revalidation-reports/<report_id>`，`report_hash` = 报告体结构体 canonical 的 sha256（既有 `hashJSON`，不用 JSONB 落库字节）。
- **只读回读**：`GET /api/analysis/revalidation-report?report_ref=...` 按 ref 取回同一份报告并复算 `report_hash`；`GET /api/analysis/reports/{id}` 仍可读同一行（path 与 ref 指向同一份）。ref 指向别的报告族 / 不存在的坐标 ⇒ `404 report_not_found`（不在本族地址空间里就是不存在）。
- **存储**：落**既有** `analysis.reports` 一行（`analysis_type='revalidation_trigger'`）。**无新表、零 DDL、零写回上游**（CHECK 未扩的缺口见 `db-schema.md` §1）。
- **幂等**：同输入两次 ⇒ 同 `report_id` / 同 `report_ref` / 同 `report_hash`、响应体逐字节一致，第二次走重放不重复落行；换触发事实 / 换生成时刻 ⇒ 新报告。
- **可执行锚点**：`TestRevalidationReportPersistsAndIsRefAddressable`、`TestRevalidationReportDeterministic`、`TestRevalidationReportRejectsInvalidInput`（wire）；`TestRevalidationReportCarriesTriggersAndSummary`、`TestRevalidationUnavailableIsPreservedVerbatim`、`TestRevalidationReportHashIsDeterministic`、`TestRevalidationRejectsInvalidInput`、`TestRevalidationReportRefAddressable`、`TestRevalidationReplayDoesNotReland`（领域）。

**model-evaluation 的报告出口（2026-12-08，V3.0 M4 T5）**：

> 设计：`tellurion-docs:docs/design/v3-0-m4-implementation-design.md` §2.1 / §5.4（`model.ModelEvaluation` 字段）、§6（canonical / 数字 ≤6 位小数 / 三态）、§7（`report_ref + report_hash` 存储表）、§9（漂移 / 归因纪律）、§10 T5、§11 出口 1 与出口 3；裁决 D-3。持久化外壳照 M3a / M3b / M3c 同一模式（`internal/analysis/model_evaluation_report.go`）；形状本体在 contracts `model`（本仓不复制 parallel 形状，也不重算 core 的基线 / 实际指标——ADR-048）。

- **计算分工（D-3）**：**只有扣费后净增量由本仓算**（`gross = model.total_return − baseline.total_return`；`net = gross − cost_bps/10000`，按契约 canonical 量化到 ≤6 位小数）。两侧 `total_return` / `oos_metrics` 与漂移结论都是 core / orchestration 的产物，本仓**只渲染**（漂移只承载 core 的 `report_ref + report_hash`，不建第二套指标实现）。
- **请求**（严格解码、拒未知字段）：`eval_id`（32 位小写 hex）/ `artifact_hash` / `definition_hash`（64 位小写 hex，`definition_hash` 是报告主体 `run_id`）/ `baseline_ref` / `protocol_ref`（`scheme://`）/ `window_start`·`window_end`（`YYYY-MM-DD`，倒置即 `400`）/ `generated_by`（非空）/ `generated_at`（UTC 秒、`Z` 结尾、不带小数位）；`baseline_metrics`·`model_metrics`（各含 `report_ref + report_hash + total_return`，模型侧可带 `oos_metrics`；基线侧带 `oos_metrics` ⇒ `400`）**可缺**（缺 = 读不到，不是 0）；成本 `tca_records`（走既有 `BuildTCAReport`）与 `cost_bps`（显式口径）**二选一**，同时给 ⇒ `400`；`drift`（`report_ref + report_hash` 或 `unavailable_reason`，二选一，只给 ref 不给 hash ⇒ `400`）；`attribution`（`attributed_to` ∈ 四类闭集 / `payload` = 既有 `AttributionPayload`（`brinson` / `factor`）/ `evidence`）。
- **裁决（契约四值、fail-closed 优先级）**：两侧指标读不到 ⇒ `unavailable`（**不带任何数值**，`oos_metrics` 写空数组）；缺成本口径 ⇒ `inconclusive`（扣费后增量算不出，不得 `passed`）；**缺归因覆盖 ⇒ `inconclusive`**（增量未归因不得标 `passed`）；缺样本外指标 ⇒ `inconclusive`；`net > 0` ⇒ `passed`；否则 `failed`。`inconclusive` / `unavailable` 一律带 `reason`。
- **响应**：公共信封（`report_id` / `run_id=definition_hash` / `analysis_type=model_evaluation` / `status=completed`）+ 报告体（评估身份与窗口 / `caliber` / `evaluation` = 契约 `model.ModelEvaluation`（含派生 `content_hash`，本仓逐字段 `Validate` 复核）/ `summary` = `baseline`·`model`·`cost`·`increment`·`drift`·`attribution` 六个章节）+ 端点级 `report_ref` / `report_hash`。坐标不进报告体（防 `report_hash` 自指）。
- **内容寻址**：`report_id` = 既有 `ReportID(run_id=definition_hash, analysis_type=model_evaluation, params_hash, input_hash, seed=nil, metrics_version)`；`params_hash` = `eval_id` + `artifact_hash` + `definition_hash` + `baseline_ref` + `protocol_ref` + 窗口 + `generated_by` + `generated_at` + `caliber`；`input_hash` = **规范化后**的六个章节 + `oos_metrics`（按 `name` 升序）。`report_ref = analysis://model-evaluation-reports/<report_id>`，`report_hash` = 报告体结构体 canonical 的 sha256（既有 `hashJSON`）。
- **只读回读**：`GET /api/analysis/model-evaluation-report?report_ref=...` 按 ref 取回同一份报告并复算 `report_hash`；ref 指向别的报告族 / 不存在的坐标 ⇒ `404 report_not_found`。
- **存储**：落**既有** `analysis.reports` 一行（`analysis_type='model_evaluation'`）。**无新表、零写回上游**；本单唯一 DDL 变更是把 `analysis_type` 的 CHECK 白名单扩到 14 值（见 `db-schema.md` §1 / §4）。
- **幂等**：同输入两次 ⇒ 同 `report_id` / 同 `report_ref` / 同 `report_hash`、响应体逐字节一致，第二次走重放不重复落行；`oos_metrics` 书写顺序不改变报告身份；换增量事实 / 换生成时刻 ⇒ 新报告。
- **可执行锚点**：`TestModelEvaluationReportPersistsAndIsRefAddressable`、`TestModelEvaluationReportIsIdempotentOnWire`、`TestModelEvaluationReportWireRejections`（wire）；`TestNetOfCostIncrementReport`、`TestIncrementReportWithoutAttributionIsInconclusive`、`TestIncrementReportWithoutCostIsInconclusive`、`TestDriftReportRecomputable`、`TestIncrementReportUnavailableCarriesNoNumbers`、`TestIncrementReportOOSMetricsNormalized`、`TestIncrementReportRejectsMalformedInput`（领域）。

**错误体（本轮契约化）**：`run_result_incomplete` 的响应带机器可读 `missing`（缺哪个输入），取值词表见 §6；其他错误码不带该字段。调用方**不应**解析 `error` 文本。

**montecarlo 的合成数据用途纪律（2026-12-01，v2 W4 / I-V14.P6）**：

- 请求新增可选 `purpose`：缺省 = `stress_only`（唯一允许值）；`tuning` / 参数搜索 / 晋级等任何其他值 ⇒ **`400 invalid_params`**，且**不落报告**（不能留一份「看起来正常」的报告再解释用途）。
- 报告载荷新增三项，缺一即视为旧版：`usage`（恒 `stress_only`）、`usage_note`（人读的用途声明）、`caliber`（`montecarlo.stress.v1`）。
- `purpose` **不进** `params` 指纹：它是纪律标记而非计算输入，显式 `stress_only` 与缺省必须是同一 `report_id`。同一 `(run_id, n, seed)` ⇒ 同一报告身份与同一字节（`reports/v2/E-V14-3/reproducibility.md` 有实测）。

## 2. 错误码与 fail-closed 语义

> 错误码与 `ARCHITECTURE.md` §9.4 **双向一一对应**；本节是 code 的**唯一词表**，新增 code 必须先改这里。

| 情况 | 返回 | 说明 |
|---|---|---|
| 无凭证 / token 过期 | 401 `unauthenticated` | 不重试，补齐凭证。✅ 全部端点（2026-10-25） |
| 角色不足（读 viewer / 写 trader / 服务间 service） | 403 `forbidden` | 不重试。✅ 全部端点（2026-10-25；`service` 档 2026-10-26） |
| 鉴权闸未装配 | 503 `auth_unavailable` | 不重试；服务端装配问题。✅ |
| 请求体 / 参数非法（含 `n<=0`、空网格、ID 数越界、batch-event-diff 缺 `definition_hash` / 非 64 位小写 hex / 缺 run 坐标 / 未归因却宣称一致；双链报告错链 / 缺项省略 / 闭集外项 / present 缺 `ref`+`hash` / `absent`·`unavailable` 带坐标或缺 note / `definition_hash` 非 64 hex / 自报 `status` 未知字段；双跑差异缺 `dual_run_id` / 非小写 hex / 缺 `tolerance_ref` / 窗口越界或倒置 / `generated_at` 非 UTC 秒 / `days` 为空·越窗·重复·未知结论枚举；五维报告缺 `paper_id` / 快照过不了契约 `Validate`（缺维 / 伪造 `snapshot_id`·`content_hash` / `unavailable` 带数值）/ 快照越窗或重复 / 证据引用缺 `report_hash` 或非 `scheme://` / 归因类别出四类闭集 / `tca_records` 非法；再验证报告缺 `definition_hash` 或非 64 hex / `generated_at` 非 UTC 秒 / `triggers` 为空 / 触发过不了契约 `Validate`（未知 kind / 状态越界 / `unavailable` 缺 reason / 伪造 `trigger_hash` / 带 `to`）/ 触发定义与报告不一致 / `trigger_hash` 重复；模型评估缺 `eval_id`·`artifact_hash`·`definition_hash` 或非小写 hex / `baseline_ref`·`protocol_ref` 非 `scheme://` / `generated_at` 非 UTC 秒 / 窗口越界或倒置 / 两侧指标引用缺 `report_hash` 或非 `scheme://` / 基线侧带 `oos_metrics` / `oos_metrics` 重名 / `tca_records` 与 `cost_bps` 同时给 / 漂移坐标缺一半或与 `unavailable_reason` 并存 / 归因类别出四类闭集） | 400 `invalid_params` | 修正后重试 |
| 归因方法不支持 | 400 `method_not_supported` | 只接受 `brinson` / `factor` |
| 缺 `seed`（蒙特卡洛） | 400 `seed_required` | **fail-closed**：没有种子就不算（`seed=0` 是合法显式种子） |
| `run_id` 不存在 | 404 `run_not_found` | 不返回空报告（空报告会被误读为"零收益"） |
| 基准未登记 | 404 `benchmark_not_registered` | 不自动抓数据 |
| 报告不存在 | 404 `report_not_found` | 不重试 |
| WFA 父作业不存在（`walkforward-report`） | 404 `walkforward_parent_not_found` | 不重试：换 `parent_job_id`（父作业 id 拼错或已被清理都是终态） |
| 回测结果 **invalid** | 409 `run_result_invalid` + `invalid_reasons` | **拒算**；不得当 completed（K9 三值原样透传） |
| 回测结果 **failed** | 409 `run_result_failed` + `error` | 拒算；不当"可重试成功" |
| 上游结果不完整（缺曲线 / holdings / 因子暴露 / artifact 口径） | 409 `run_result_incomplete` + `missing` | 拒算，不猜；`missing` 点名缺哪个输入（词表见 §6） |
| 滚动相关性有效样本不足（数据短于窗口 / `window` 低于 40） | 409 `insufficient_sample` | **fail-visible**：不返回默认通过、不静默放大窗口；缩短窗口或换更长 run 后重试 |
| 基准已登记但取不到序列 | 409 `benchmark_data_unavailable` | 不回落别的基准 / 不拿价格指数冒充全收益 |
| 报告未完成（导出 / 读取报告体） | 409 `report_not_ready` | 轮询 `GET /reports/{id}` |
| 写侧不可变冲突（同 `report_id` 已 `completed` 且内容不同） | 409 `report_conflict` | **不可重试**：同键同内容仍是 no-op（§3），异内容才冲突；不回落 500 |
| 依赖端口未配置 / 未接线（QT-44 队列；或部署未给上游 URL） | 503 `dependency_unavailable` | **不降级**：不伪造结果、不返回空报告、不回落别的数据源；补齐配置或接线后重试 |
| 超过按身份限流（默认 50 rps / burst 200） | 429 `rate_limited` + `Retry-After: 1` | 退避重试。**鉴权先于限流**：无凭证恒 401、越权恒 403，不会被 429 掩盖。✅ 8 端点（2026-11-07，SVC-AN-G1）；探针 `/healthz`、`/readyz` 豁免 |
| LabelSpec 请求体含未声明字段（M0-01） | 400 `unknown_field` | 修请求：字段名点名。**不**静默忽略（忽略等于让拼错的字段变成「用了默认值」） |
| LabelSpec 枚举越界（`label_type` / `signal_time` / `execution_time` / `label_window` / `registration_mode` / `evidence_eligibility` / `primary_metrics` / `version`） | 400 `unknown_enum` | 修请求：错误点名越界值与允许集合 |
| LabelSpec 的版本化外部引用本仓不认识（`return_definition_ref` / `metric_caliber_ref`，设计 §3.4） | 400 `unknown_ref` | 修请求：两处引用各有闭集（`return_definition_ref` 只有 `core.walkforward.metrics/v1`；`metric_caliber_ref` 见 §9）；本仓不复制算法，也不猜口径 |
| LabelSpec 的 `content_hash` 缺失 / 非 64 位小写 hex / 与重算值不一致 | 400 `hash_mismatch` | 修请求：canonical 字节改了就必须重算 hash；服务端**不**代填、**不**信任自报值 |
| LabelSpec 其余形状不合格（缺字段 / 非正整数 / 数组未升序 / 口径非版本化引用） | 400 `invalid_params` | 修请求：错误点名缺项 |
| LabelSpec 版本不存在 | 404 `label_spec_not_found` | 不重试；**不**回退「最新版本」 |
| LabelSpec 同 `(label_id, version)` 已登记且 hash 不同 | 409 `label_spec_conflict` | **不可重试**：登记即冻结，改内容 = 新版本号；同键同内容仍是 no-op |

**原则**：宁可报错，也不产出一份"看起来正常"的错误报告。`invalid` / `failed` / `incomplete` 三者**分开报**——它们对调用方的处置完全不同（换 run / 修上游 / 等数据）。`503` 是**部署态**问题（代码在、依赖没接），与业务错误分开，调用方应重试或联系运维，**不应**把它当"该 run 没数据"。

**来源（2026-11-10 起）**：表中 `run_result_incomplete` / `run_result_failed` 由 core 读面以**同名 code** 回 409（core K4 / 裁决 ⑲），本仓 `ResultReader` 按契约 code 映射（不解析文案）；未知 409 一律 fail-closed 成 `503 dependency_unavailable`。

### 2.1 上游 4xx/5xx ⇒ 本仓哪个码（闭集）

> 「未配置上游 ⇒ 503」「缺 holdings / factor_exposures ⇒ 409 + `missing`」「缺 `seed` ⇒ 400」已在 §2 / §6.3，本节补齐**上游真返回 4xx/5xx 时**的折算。
> 实现是唯一真相：`internal/upstream/upstream.go`、`internal/upstream/sensitivity.go`；改折算必须先改本节。

| 上游（端口） | 上游条件 | 本仓返回 |
|---|---|---|
| core R1 结果面（`ResultReader`） | `404`（`code=run_not_found`） | `404 run_not_found` |
| core R1 结果面 | `409` + `code=run_result_incomplete` / `run_result_failed`（core K4 起） | 同名 409（`missing=status` / `error` 取自上游） |
| core R1 结果面 | 其他非 2xx（含未知 409 code）/ 连接失败 / 解码失败 | `503 dependency_unavailable`（fail-closed，不猜语义） |
| data X1b 基准（`BenchmarkReader`） | **任意**非 2xx / 连接失败 / 解码失败 | `409 benchmark_data_unavailable` |
| artifact 面（`Holdings` / `Factors`） | `404` | `409 run_result_incomplete` + `missing=holdings` / `factor_exposures` |
| artifact 面 | 其他非 2xx / 连接失败 / 解码失败 | `503 dependency_unavailable` |
| orchestration X5b 提交（`SensitivityQueue.Submit`） | 非 `200`/`202` / 连接失败 / 空 `parent_job_id` | `503 dependency_unavailable` |
| orchestration X5b 查询（`SensitivityQueue.Status`） | `404` | 报告落 `failed`（父作业不存在是终态，**不是** wire 4xx） |
| orchestration X5b 查询 | 其他非 2xx / 连接失败 | 保持 `pending`（瞬时故障不写成终态，下次读继续推进） |
| orchestration 父记录读取（`WalkForwardParents.Get`） | `404` | `404 walkforward_parent_not_found` |
| orchestration 父记录读取 | 其他非 2xx / 连接失败 / 解码失败 | `503 dependency_unavailable` |
| orchestration 报告坐标写回（`WalkForwardParents.SetReport`） | `409` + `code=report_conflict` | `409 report_conflict`（不可覆盖，**不重试**） |
| orchestration 报告坐标写回 | `404` | `404 walkforward_parent_not_found` |
| orchestration 报告坐标写回 | 其他非 2xx（含未知 409 code）/ 连接失败 | `503 dependency_unavailable` |
| core WFA 聚合（`WalkForwardMetrics.Aggregate`） | **任意**非 2xx / 连接失败 / 解码失败 | `503 dependency_unavailable`（本仓已按契约给齐四值，仍失败 ⇒ 端点未升级 / 口径不匹配，调用方改不了请求） |

**不向上游透传 401/403**：上游凭证配错在调用方看来是 `503`（部署态）或 `409`（数据态），调用方不需要、也不应该知道上游鉴权细节——那是运维面。**唯一例外**是上游 404 的语义差异（结果 = 该 run 不存在；artifact = 该输入缺失），上表已分开。

### 2.2 五类上游失败：本仓返回码与重试口径（SVC-AN-G4 ②）

> 这张表是 §2.1 的**验收切片**：401 / 404 / 409 / 503 / 超时各一行，给本仓码与重试口径。
> 锚点：`internal/upstream/g4_failure_test.go`（哨兵）、`internal/httpapi/g4_drill_test.go`（wire 码）、
> `internal/upstream/g4_timeout_test.go`（超时上界）。

| 上游条件 | R1 结果面 | X1b 基准面 | R2 artifact 面 | X5b 队列 | 本仓重试口径 |
|---|---|---|---|---|---|
| **401**（凭证错） | `503 dependency_unavailable` | `409 benchmark_data_unavailable` | `503 dependency_unavailable` | Submit → `503`；Status → 保持 `pending` | **不自动重试**：属配置错误，改凭证 / 部署参数后重试 |
| **404**（run 不存在） | `404 run_not_found` | `409 benchmark_data_unavailable`（基准按 dataset 取，不按 run） | `409 run_result_incomplete` + `missing` | Status 404 ⇒ 报告落 `failed`（终态） | **不重试**：run 不存在是终态 |
| **409**（结论未就绪 / 上游冲突） | `503 dependency_unavailable` | `409 benchmark_data_unavailable` | `503 dependency_unavailable` | Submit → `503`；Status → 保持 `pending` | **退避重试**：上游尚未定论，属瞬时态 |
| **503**（上游自身未配） | `503 dependency_unavailable` | `409 benchmark_data_unavailable` | `503 dependency_unavailable` | Submit → `503`；Status → 保持 `pending` | **退避重试**：部署态，补齐上游接线后可恢复 |
| **超时**（出站 10s 上界） | `503 dependency_unavailable` | `409 benchmark_data_unavailable` | `503 dependency_unavailable` | Submit → `503`；Status → 保持 `pending` | **退避重试**：超时视为上游不可用，不是"该 run 没数据" |

**超时上界**：`internal/upstream` 对**每次**出站请求套 `context.WithTimeout(10s)`（`outboundTimeout`，生产值 10s）。
它作用在 context 上，因此**即使注入的 `http.Client` 没有 `Timeout`** 也成立；到上界即返回 `503 dependency_unavailable`，
不无限挂住请求。破坏验证：删掉 `boundedContext` ⇒ `TestG4OutboundRequestHasTimeoutBound` 红。

## 3. 幂等性与重试

- 计算类端点按 `(run_id, analysis_type, params_hash, input_hash, seed, metrics_version)` 派生**确定性** `report_id`：同键重复提交复用已有报告（字节一致），不重复计算。
- **同键重复 POST 的冻结行为（2026-11-07 写死）**：返回**同一** `report_id` 与**逐字节一致**的响应体（复用已存报告，不重算、不落第二行），**不是** `409`。锚点 = `internal/httpapi.TestSyncPostIsIdempotentOnSameInput`（断言 `PutReport` 只发生一次）；去掉 `Service.*` 的 replay 早退 ⇒ 该用例红。
- **写侧不可变冲突（2026-11-12 写死）**：报告 `completed` 后不可变（ADR-0002）——同键同内容重复提交是 no-op（上一条），同键**异内容**回 `409 report_conflict`，**不是** `500 internal`：那是调用方提交了不可重试的冲突内容，不是服务内部故障。锚点 = `internal/httpapi.TestReportConflictIs409`（删掉 `classify` 的 `ErrReportConflict` 分支 ⇒ 回落 500，该用例红）。
- **`POST /batch-event-diff` 的报告身份（2026-12-07，V3.0 M2 T6a）**：`run_id` 列 = `batch_run_id`；`params_hash` = `definition_hash` + `event_run_id` + `tolerance` + 排好序的归因 + `caliber`；`input_hash` = 两侧指标值。同输入重放 ⇒ 同一 `report_id` / `report_ref` / `report_hash`、响应体逐字节一致、**不重复落行**（锚点 = `TestBatchEventDiffReportDeterministic`、`TestBatchEventDiffReplayDoesNotReland`）；换归因或换指标值 ⇒ 新报告。
- **`POST /investment-validation` / `/technical-validation` 的报告身份（2026-12-07，V3.0 M2 T6b）**：`run_id` 列 = `definition_hash`；`params_hash` = `chain` + `caliber`；`input_hash` = `items`（按项名升序的内容）。同输入重放 ⇒ 同一 `report_id` / `report_ref` / `report_hash`、**不重复落行**（锚点 = `TestReviewChainReportPersistsAndReplays`）；换链、换任一项的声明或坐标 ⇒ 新报告。`review_status` 是派生值，不在幂等键里自报。
- `input_hash` 覆盖所有读取输入（结果体 / 基准 `dataset_hash` / holdings artifact / 因子数据集）：**输入换版 ⇒ 新报告**，不复用旧结论。
- `params_hash` 是请求参数（基准代码 / 归因方法 / 网格 / n 等）的 canonical hash；不同参数 ⇒ 不同 `report_id`。
- 异步 job 的提交返回 `{report_id, status:"pending", parent_job_id?}`，轮询用 `GET /reports/{id}`；**作业态（pending/running/completed/failed）不是 K9 三值**，报告只在 completed 时存在。
- sensitivity 的父作业幂等键 = `analysis-sensitivity:<report_id>`；orchestration 侧再按 `plan_hash` 去重，同网格重复提交只会有同一个父作业。`points` 只能从空写满一次（写满后不可变）。
- `seed` 是 `*int64`：缺省 / `null` ⇒ `400 seed_required`；**`0` 是合法的显式种子**（可复现），不套用引擎「0 = time-based」语义（`ARCHITECTURE.md` §9.1 F6）。
- `POST /correlation` **不返回部分矩阵**：任一 run 不可用（缺 / invalid / failed / 点数不足）即整体拒绝。
- `POST /correlation` 的滚动参数（`baseline_run_ids` / `candidate_run_id` / `window` / `threshold` / 口径版本）全部进 `params_hash`：参数一变就是新报告，不复用旧判定；纯矩阵模式的哈希形状不变（历史报告仍可复用）。
- 归因报告里的 `residual` 是**独立字段**，不得摊进 `contributions`；它同时落 `analysis.attribution`（`db-schema.md` §1）。
- `POST /walkforward-report` 的报告身份 = 父身份（`plan_hash` / 测试窗锁 hash / `oos_status` / `oos_valid`）+ 逐窗输入（run id、K9 状态、结果 hash）+ core 汇总 hash。同值重放 ⇒ 同一 `report_id` 与同一坐标，**不重复落行**；core 口径变了（同一批逐窗输入算出不同汇总）⇒ 新报告，写回被父记录 409 拒掉——这是要的响度，不是 bug。
- 写回父记录（`PATCH /api/runs/parents/{id}/report`）的语义是**不可覆盖**：同值 200、异值 409 `report_conflict`。本仓**不重试**、不覆盖、也不删除刚按内容寻址落库的新报告（它有独立 `report_id`，是这次输入的真实产物）。
- 只读 GET 与导出可任意重试；导出未完成报告 → 409。

## 4. 版本与兼容

> 逐端点 / 逐符号的版本策略见 `ARCHITECTURE.md` §9.6；本节只留总则。

- **版本策略一行（2026-11-07 冻结）**：**加字段 = MINOR**（`omitempty`，消费端忽略未知字段）；**改名 / 删字段 / 改语义 = MAJOR**，先改本节与 `ARCHITECTURE.md` §9.6 再改代码。DTO 迁移到 `tellurion-contracts` 的**唯一**触发条件见 §6.4（core 或 orchestration 出现 import analytics DTO 的 Go 代码；HTTP 交互不算）。
- 报告**格式**演进要保留旧版本读取（历史报告不能失效）。
- 指标定义变更算 breaking：老报告不重算，新报告注明口径版本（`metrics_version`）。
- 端点只增不删。导出格式：html / csv 稳定；**pdf 已裁为非目标**（R5，2026-10-24），不再列入承诺面。

## 5. 不提供什么（边界）

- 不做数据抓取（基准行情归数据服务）
- 不做回测 / 策略执行；sensitivity 只把网格**提交给 X5**，不在本仓跑引擎
- 不做因子研究（`ic_analysis` / `factor_returns` 那套留在 core；两表实为 **public 无前缀**，不写 `quant.`）
- 不做实时分析（全部按 run 的离线计算）
- **不解析 job 错误串还原三值**：结果读取必须走 K9-correct 的读取面（`ARCHITECTURE.md` §9.1 F1 / R1），本仓不靠 `"backtest produced an invalid run: ..."` 这种字符串猜状态。

## 6. 上游读取契约（R1 结果面 / R2 artifact 面）v1

> 这不是对外 API，但它是**本仓读上游**的冻结形状——`409 / 404 / 503` 的归因全靠它，所以同样按契约管理。
> 契约版本：`analysis.UpstreamContractVersion = "v1"`（`internal/analysis/upstream_contract.go`）；形状镜像在 `internal/analysis/model.go`。
> **owner = 本仓（analytics），不迁 `tellurion-contracts`**：该仓至今**没有** `analysis` 包——实测（2026-10-26）远端最新 tag `v0.6.0` 与 `origin/main` 的业务包只有 `dataprotocol` / `domain` / `engine` / `fees`。迁移的**触发条件**与实测依据见 **§6.4**。
> **版本策略**：加字段 = MINOR（`omitempty`，消费端忽略未知字段）；**改名 / 删字段 / 改语义 = breaking**，先改本节再改代码。
> **钉死方式**：`TestUpstreamContractWireShape` 用 golden JSON 往返比对（字段名被改 / 被删即红）；`TestUpstreamContractArtifactFailClosed` 钉必填项；`TestUpstreamContractOwnerStaysLocal` / `TestUpstreamContractMigrationTriggerDocumented` 钉 owner 与触发条件（§6.4）。

### 6.1 R1 结果面 — `BacktestResponse`

| 字段 | 类型 | 必填 | 说明 |
|---|---|---|---|
| `id` | string | 否 | run id（幂等键来自请求，不依赖它） |
| `status` | `completed \| invalid \| failed` | **是** | K9 三值，**原样透传**；上游权威是 core 的持久列 `backtest_jobs.result_status`（overlay 顺序：列 → 结果体 → completed）；缺失 / 未知 ⇒ `409 run_result_incomplete`（`missing=status`），**不解析错误串** |
| `error` | string | failed 时 | 上游原文透传（`run_result_failed`） |
| `invalid_reasons` | string[] | invalid 时 | 原样透传（`run_result_invalid`） |
| `start_date` / `end_date` | string | 否 | 期间 |
| `total_return` / `annual_return` / `sharpe_ratio` / `sortino_ratio` / `max_drawdown` / `win_rate` / `avg_holding_days` / `calmar_ratio` | number | 否 | 上游指标，本仓只读 |
| `max_drawdown_date` | string | 否 | 同上 |
| `total_trades` / `win_trades` / `lose_trades` | int | 否 | 同上 |
| `portfolio_values` | `{date, total_value}[]` | completed 时 | 净值曲线；空 ⇒ `409 run_result_incomplete`（`missing=portfolio_values`） |

**fail-closed 规则**：`status` 不在三值内 ⇒ 拒算。B6-3 之后「无 status」**不再是异步结果的合法旧编码**，出现它只意味着上游部署没升到 R1 —— 照样 409，不当 completed、不猜状态。**禁止**从 `"backtest produced an invalid run: ..."` 之类字符串反推状态。

**残留偏差与处置**（core 侧）：

1. ~~report 端点仍要求**队列态** `status=="completed"` 才可读 ⇒ pending / running 与引擎故障行一律 **404**。~~
   **2026-11-10 已结清（core K4 / 裁决 ⑲）**：core 读面改成三态 —— 404 `run_not_found`、
   409 `run_result_incomplete`（pending / running）、409 `run_result_failed`（failed）。
   本仓 `ResultReader` 按契约 `code` 映射（不解析错误文案）：前两者 → `409 run_result_incomplete`
   （`missing=status`）/ `409 run_result_failed`，未知 409 仍 fail-closed 成 `503 dependency_unavailable`。
2. Migration 059 把迁移前的完成行回填成 `completed`（旧代码当时把 invalid 写成 `status=failed`），
   那批历史行读不回 invalid —— **按裁决 ⑲ 登记为不可恢复**（信息已丢，不做二次推断）。

偏差 2 有一条用例钉住（`internal/upstream.TestResultReader_PersistentK9ReadPlane`）；三态映射另有
`engine failure: 409 run_result_failed` / `still running: 409 run_result_incomplete` /
`unknown 409 code fails closed` 三条用例。

### 6.2 R2 artifact 面 — `PortfolioSnapshot` / `FactorExposures`

`PortfolioSnapshot`（Brinson 输入）：

| 字段 | 类型 | 必填 | 说明 |
|---|---|---|---|
| `holdings` | `{symbol, sector, weight, period_return}[]` | **是** | 期末持仓；为空 ⇒ `missing=holdings` |
| `benchmark_sector_weights` | `{sector: number}` | **是** | 基准分行业权重；缺失 ⇒ `missing=benchmark_sector_weights` |
| `benchmark_sector_returns` | `{sector: number}` | **是** | 基准分行业收益；缺失 ⇒ `missing=benchmark_sector_returns` |
| `benchmark_return` | number | 否 | 基准期收益（Brinson 算术用） |
| `dataset_hash` | string | **是** | artifact 版本身份，**进 `input_hash`**；缺失 ⇒ `missing=holdings.dataset_hash` |

`FactorExposures`（因子归因输入）：

| 字段 | 类型 | 必填 | 说明 |
|---|---|---|---|
| `factors` | `{name, exposure, factor_return}[]` | **是** | 为空 ⇒ `missing=factor_exposures` |
| `dataset_hash` | string | **是** | 同上，进 `input_hash`；缺失 ⇒ `missing=factor_exposures.dataset_hash` |

**为什么 `dataset_hash` 必填**：它参与派生 `report_id` 的 `input_hash`（§3）。缺了就无法区分 artifact 换版，同键会**复用旧结论**。校验点必须在算 `input_hash` **之前**（`Service.Attribution`），不能只在计算函数里。
**为什么行业权重 / 收益必填**：缺失会被静默按 `0` 算出一份「看起来正常」的归因——必须拒算，不用成交明细倒推持仓（`ARCHITECTURE.md` §9.1 F2）。

### 6.3 `missing` 词表（闭集）

`run_result_incomplete` 的 `missing` 只能取下列标识；`IncompleteError.Detail` 的人读定位**不进 wire**。

| `missing` | 缺什么 |
|---|---|
| `run result` | 上游根本没返回结果体 |
| `status` | 结果缺 K9 `status`，或取值不在三值内 |
| `portfolio_values` | 净值曲线为空 |
| `portfolio_returns` | 收益序列不足（指标 / 蒙特卡洛） |
| `equity_curve` | 相关性输入的点数不足（`Detail` 带 run id 与下限） |
| `benchmark_series` | 已登记基准取不到序列 |
| `holdings` | Brinson 的持仓 artifact 为空 |
| `holdings.dataset_hash` | 持仓 artifact 缺版本身份 |
| `benchmark_sector_weights` | 基准分行业权重缺失 |
| `benchmark_sector_returns` | 基准分行业收益缺失 |
| `factor_exposures` | 因子暴露为空 |
| `factor_exposures.dataset_hash` | 因子数据集缺版本身份 |
| `walkforward_windows` | WFA 父作业未终态 / 汇总缺窗 / 有窗 `pending`（`Detail` 与 wire `error` 点名折号）；逐腿 run 读取失败也归这条 |

新增标识必须先改本节（`writeError` 原样透出 `IncompleteError.Missing`，无兜底映射）。

### 6.4 DTO 的 owner 与「第二个使用方」的触发条件

**owner = 本仓（analytics）**，不迁 `tellurion-contracts`。裁决原文见
`tellurion:docs/design/qt-decoupling/cross-repo-decision-record-2026-10-25.md` ③（跨仓决策的
真相源在 core 仓；本仓只留指针与可执行判据）。

**触发条件（唯一）**：**core 或 orchestration 出现 import analytics DTO 的 Go 代码**。

- **HTTP 交互不算**：core / orchestration 只经 HTTP 调本服务（wire 形状一致即可）**不构成**
  第二个使用方——那是**传输**依赖，不是 **Go 类型**依赖。
- 触发时怎么迁：按 contracts ADR-0001 ① 把 DTO 迁到 `tellurion-contracts` 的 `analysis` 包；
  **端口方法集与校验语义不变**（`validateResultContract` / `validatePortfolioSnapshot` /
  `validateFactorExposures` 三者逐字保留，只换 DTO 的 owner）。
- **不迁的代价**（接受）：DTO 留在 `internal/analysis/model.go`，本仓与第二个使用方之间只能靠
  wire 契约对齐，不能靠编译器——所以 wire 形状由 §6.1 / §6.2 的 golden 用例钉死。

**实测依据（2026-10-26，本仓可自证的部分）**：

| 事实 | 实测 |
|---|---|
| core 对 `tellurion-analytics` 的 Go import | **0 处** |
| core 内 `PortfolioSnapshot` 命中 | 26 处，**全是 core 自己的私有符号**（`pkg/alert/manager.go:76` 等） |
| core 内 `FactorExposure` / `AnalysisReport` 命中 | **0 处** |
| orchestration 与本仓的交互 | **只经 HTTP**（`internal/upstream/sensitivity.go` 走 `POST /api/runs/parents`） |
| `tellurion-contracts` 的业务包清单 | `dataprotocol` / `domain` / `engine` / `fees`——**无 `analysis` 包** |

⇒ **当前没有第二个使用方**，触发条件未命中。

**钉死方式**（`internal/analysis/upstream_contract_test.go`）：

- `TestUpstreamContractOwnerStaysLocal`：本仓源码**不得** import `tellurion-contracts` 的任何包
  （owner 留在本仓 ⇒ 零跨仓类型依赖）。这条是本仓能自己证的**最强**判据：一旦有人把 DTO 挪进
  contracts 并改用它的类型，本仓就会有 contracts import ⇒ 红。
- `TestUpstreamContractMigrationTriggerDocumented`：本节（§6.4）必须在 `docs/api-schema.md` 里
  存在且含触发条件的两个要素（`core` / `orchestration` 的 **import** 措辞 + **HTTP 交互不算**）。
  防止「触发条件只活在某个人的脑子里」——裁决改了而文档没跟上 ⇒ 红。

### 6.4.1 窄例外：证据载荷（2026-12-01，B2）

`shadow_comparison` 的**证据载荷**自 `v0.18.0` 起引用 `tellurion-contracts/evidence`，这是
§6.4 的唯一例外，**不改变**「`analysis` DTO owner = 本仓」的裁决：

- **它不是 analysis DTO**：载荷描述的是证据账本一行（`run.run_evidence` 的
  `kind=shadow_comparison`），owner 是 orchestration；本仓只是**生产者**。
- **为什么必须共享**：此前键名与完成判据在本仓（`BuildComparisonEvidence`）与 orch
  （`validate*`）各有一份，改一边另一边不会红，只能事后对账
  （`tellurion-orchestration:docs/adr/0007-evidence-assembly-ownership.md` 的「两套真相」代价）。
- **口径归属**：`report_ref` 必须 `scheme://`、`report_hash` 必填、`complete` 必须 true、
  `metrics_total > 0` 且 `metrics_failed ∈ [0, total]`、`basis` 二值 —— 这些判据只住在
  contracts，本仓构造完调 `Validate` 自检，不再复制第二份。
- **判据**（`TestUpstreamContractOwnerStaysLocal`）：白名单只含
  `github.com/ruoxizhnya/tellurion-contracts/evidence`、`.../research`（V3.0 M0 的
  `LabelSpec` 等四对象纯形状包，ADR-053 D1 认定 ≥2 使用方 ⇒ owner = contracts）与其依赖的
  `.../engine`（`FillTiming` 词表），以及 `.../dualrun`（V3.0 M3a 的双跑纯形状包：
  `DailyRecord` / `DiffConclusion` / `ExceedItem` / `Attribution`，设计 §4.1 定 owner =
  contracts；本仓只消费形状，不复制 parallel 形状，见 ANA-V3-M3A-DIFF-REPORT）与
  `.../monitor`（V3.0 M3b 的五维纯形状包：`ActualVsExpected` / `Dimension` /
  `MetricPair`，设计 §4.2 定 owner = contracts；本仓只消费形状做内容寻址报告，见
  ANA-V3-M3B-FIVE-DIM-REPORT）与 `.../lifecycle`（V3.0 M3c 的再验证纯形状包：
  `Trigger` / `Transition` / 八态与八类触发，设计 §4.3 定 owner = contracts；本仓只消费
  `Trigger` 做内容寻址报告、不裁决状态迁移，见 ANA-V3-M3C-REVALIDATION-REPORT）与
  `.../model`（V3.0 M4 的模型纯形状包：`ModelEvaluation` 四值裁决 / `OOSMetric` /
  表示层 `content_hash`，设计 §5 / §6 定 owner = contracts；本仓只消费该形状做扣费后
  增量报告，见 ANA-V3-M4-INCREMENT-REPORT）；
  任何**其它** contracts 包仍一律红。放宽白名单必须先改本节与裁决记录。

## 7. 鉴权现状登记（2026-10-26）

> 本节记录**今天的事实**。目标口径见 `ARCHITECTURE.md` §9.7 R6；两者不得混读。

- **代码登记**：`httpapi.AuthStatus = "enforced"`（`internal/httpapi/auth_status.go`）。改鉴权必须同时改这个常量、重写 `TestAuthEnforcedCurrentState`，并同步 docs/api-schema.md §7
  与 docs/TASKS.md——不要只改代码。
- **事实**：`Server` 的每个端点都过 `requireAuth`（kit `auth/httpadapter`）：未装配 Authorizer → 503，无凭证 / 坏 token → 401，角色不足 → 403。策略表：16 个 POST = trader（+ admin + **service**），9 个 GET = viewer（+ trader + admin + **service**）（`internal/httpapi/policy.go`）。
- **可执行锚点**：`TestAuthEnforcedCurrentState` —— 23 条路由无凭证一律 401、16 个 POST 的 viewer 一律 403、trader 可执行、viewer 可读；`TestRouteTableEqualsPolicyTable` 钉住路由表 ≡ 策略表。
- **`service` 服务间角色（2026-10-26，裁-17 / ADR-0004）**：core 代机器调本仓时用 `service` 角色的长期 token。本仓 23 条端点**全部**开这一档——本仓没有审批 / 留痕 / 配置 / 交易端点，不存在「机器凭证代劳人的责任动作」这条风险面（详见 ADR-0004 的理由与代价）。
  - **签发与分发不在本仓**：本仓只保证「**有 token 就能用**」——不造 token、不存 token、不分发 token。签发入口是 kit `v0.1.2` 的 `IssueServiceToken`；签发与注入属 core QT-71 与 `deploy/k8s/` 部署清单（**跨仓腿**）。
  - **守卫**：`TestPolicy_ServiceRoleScope`（service 调 23 条端点都不被闸拦下 + viewer 打 POST 仍 403）、`TestPolicy_ServiceRoleCoexistsWithHumanRoles`（service 与真人角色并列写在同一条 `Roles`）、`TestPolicy_ServiceRoleDeclaredOnEveryRoute`（全表都开，新增端点漏表态即红）。
  - ~~**已知跨仓缺口**：kit `Authenticate` 要求 subject 可解析为 `int64`，裁-17 的 `sub=service:<repo>` 会被判 401。~~ **已于 kit `v0.1.4`（KT-11）修复**：`role=service` 的非数字 subject 不再 401（本仓 `go.mod` 已 pin `v0.2.0`，见 `AGENTS.md` §4）。本仓策略表守卫仍只证「本仓判定正确」，生产 token 能否签发 / 分发归 `tellurion:QT-77`。
- **限流（2026-11-07，SVC-AN-G1）**：鉴权通过后按身份（用户名，其次 subject；开放访问归同一桶）做令牌桶，默认 **50 rps / burst 200**（`internal/httpapi/limit.go`）；超限 `429 rate_limited` + `Retry-After: 1`。顺序固定「鉴权 → 限流」，因此 `401` / `403` 与 `429` 可区分。锚点 = `TestRateLimitIs429AndDistinctFromAuth`、`TestReadyzIsExemptFromAuthAndRateLimit`；探针 `/healthz`（cmd）与 `/readyz`（httpapi 直接注册）都豁免鉴权与限流。
- **启动闸与三态（2026-11-12 收紧，同日修正第 3 态）**：`allowInsecure` 来自配置（`AUTH_ALLOW_INSECURE` / `-allow-insecure`，默认 true），不再硬编码。
  1. **有 `JWT_SECRET`** → 全闸：所有端点 401 / 403（同 §7 上文）。
  2. **无 secret + 无显式声明** → **回环绑定**：进程能起，**只读降级**——读端点（GET）公开，写端点（POST/PUT/PATCH/DELETE）一律 `503 auth_unavailable`；
     **非回环绑定**：拒绝启动。
  3. **无 secret + 显式声明**（`AUTH_INSECURE_EXPOSURE=loopback-published`，或显式 `AUTH_ALLOW_INSECURE=true` / `-allow-insecure=true`）→
     **任何绑定都放开**（写面无鉴权），启动 WARN 必须同时写出「写面无鉴权」与绑定地址；非回环绑定 WARN 额外点名「已对外暴露」。
     未知声明值 / `AUTH_ALLOW_INSECURE=false` 且无 secret → 拒绝启动。
  容器形态（绑 `0.0.0.0`、发布层 `127.0.0.1`）**缺省**落在第 2 态：读面公开、写面 503；要写必须注入 secret，或由部署者显式给出开放声明并接受启动 WARN。
  锚点 = `TestAuthPostureThreeStates`（三态状态码 + code）、`TestResolveAuthMode`（启动裁决与拒绝条件）、`TestLogAuthPosture`（第 3 态 WARN 两件事齐）、
  `TestAuthState3NonLoopbackServesWrites`（非回环 + 显式声明 → 能起且写面 200）。
- **接线清单（已完成）**：① `AuthStatus` 常量与用例；② 本节与 §2 两行；③ `ARCHITECTURE.md` §9.7 R6；④ 台账「鉴权」条目（已归档到 `docs/archive/tasks-archive-2026-11.md`）；⑤ `service` 档（策略表 + 三条守卫用例 + ADR-0004 + 本节登记）。

## 8. 技能诊断产物 `SkillReport` v1（2026-12-04，I-V40.P4 / E-V40-2）

> 这不是对外 HTTP 端点，而是**技能执行器写、门禁读**的诊断产物契约；与 §6 的上游读取面同属「不进 HTTP 但按契约管理」。
> 实现：`internal/analysis/skill_report.go`（`SkillReport` + `Validate`）；证据：`reports/v2/E-V40-2/`。
> **owner = 本仓（analytics）**：agent 侧只消费，不复制第二份；跨仓 wire 共享面未裁决前**不**进 `tellurion-contracts`。

**schema 身份**：`schema_id = analysis.skill_report`，`schema_version = v1`。校验时与常量逐字比对；未知 id / 版本（含空串与「未来版本」）一律拒绝。

| 字段 | 必填 | 说明 |
|---|---|---|
| `schema_id` / `schema_version` | 是 | 产物身份；缺失或不等 ⇒ 拒绝 |
| `skill_name` / `skill_version` | 是 | 技能名与版本；缺任一 ⇒ 拒绝（无法与 agent 侧声明对齐） |
| `run_id` | 是 | 产物归属的执行 id（追溯坐标，**不是**执行成功证明） |
| `terminal_state` | 是 | 闭集 `succeeded` / `failed`；没有「进行中」 |
| `output` | 条件 | 输出负载；`succeeded` 时与 `output_hash` 至少有一个 |
| `output_hash` | 条件 | 输出内容的 sha256（小写 hex）；与 `output` 同时给时必须一致 |
| `coordinates.tool` / `params_hash` / `data_version` | 是 | 执行工具、参数指纹、数据版本；缺一不可复现 |
| `coordinates.model` | 否 | 确定性技能没有模型，留空而非填占位值 |
| `error.code` / `error.message` | `failed` 时是 | 结构化错误；缺 error 或缺任一子字段 ⇒ 拒绝 |

**fail-closed 判据（`Validate`，错误正文点名缺项）**：缺技能身份 / 缺版本 / 缺 `run_id` / 未知终态 / 坐标缺项 / `succeeded` 但无输出 / `failed` 但无结构化原因 / `output` 与 `output_hash` 不一致，一律返回 `ErrSkillReportInvalid`。

**版本策略**：加字段 = MINOR（`omitempty`，消费端忽略未知字段）；**改字段名 / 删字段 / 改终态词表 / 改必填集合 = MAJOR**——升 `schema_version`（如 `v2`），先改本节再改代码；已入库的 v1 产物继续按 v1 校验，不就地重写。

**边界**：`Validate()` 通过只说明**产物形状合格**，**不证明**某次技能已真实执行、更不证明输出正确；执行真实性归执行器回执，结论归证据账本。

**可执行锚点**：`TestSkillReportSchema`（`go test ./internal/analysis -run TestSkillReportSchema -v`）逐条钉住拒绝条件；`internal/repoguard` 的 `TestV2Evidence` **真实读取** `reports/v2/E-V40-2/report.md`，把报告里的 golden JSON 样本解成 `analysis.SkillReport` 后调生产 `Validate`（不是只检查目录存在，也不是 `-run` 零匹配）。

## 9. `LabelSpec` owner 内部面（2026-12-06，V3.0 M0-01）

> 设计：`tellurion-docs:docs/design/v3-0-m0-implementation-design.md` §2.3 / §3 / §4.3 / §7.3。
> 这不是对外分析端点：它是 **orchestration / agent 在冻结研究协议时写、之后读回**的服务间面。
> **形状归属**：设计 §8 顺序 0 把 `research` 纯形状包归 `tellurion-contracts`；该包**尚未发版**（2026-12-06 实测 contracts worktree 无 `research/` 目录），所以今天的 wire 形状是本仓 `internal/analysis/labelspec.go` 的**过渡期本地镜像**（字段序 / 词表 / canonical 与设计一致）。contracts tag 发布后按 §10.1 机械迁移：只换类型 owner，校验语义逐字保留。**本仓不 import 未发布包、不提交 replace / go.work。**

**`LabelSpec` v1 字段**（顺序即 canonical 顺序）：

| 字段 | 取值 | 必填 | 说明 |
|---|---|---|---|
| `label_id` / `version` | `[a-z0-9][a-z0-9._-]{2,63}` / `v1` | 是 | 版本化身份；M0 只接受 `v1` |
| `label_type` | `rule_strategy_evaluation` | 是 | **评估标签**，不是训练标签 |
| `return_definition_ref` | `core.walkforward.metrics/v1` / `ashare-metric-v1` | 是 | 引用 core 收益口径；闭集，**不复制算法** |
| `metric_caliber_ref` | 版本化引用（以 `vN` 结尾） | 是 | 显式主指标口径版本 |
| `primary_metrics` | `avg_test_sharpe` / `avg_test_return` / `avg_degradation` / `overall_pass` 的升序非空子集 | 是 | 由 core 的 WFA 聚合口径解释 |
| `benchmark_ref` | 版本化引用或 `null` | 是 | `null` = 无基准（不猜）；非 null 必须带版本（`csi300-v1` 合法，裸 `csi300` / 空串拒绝） |
| `prediction_horizon_days` / `holding_horizon_days` | 正整数 | 是 | 与协议一致 |
| `signal_time` / `execution_time` | `same_close` / `next_open` | 是 | 复用引擎成交时点词表（与 contracts `research` 同源），不新增 `close` 等未登记值 |
| `label_window` | `train_test_fold` | 是 | M0 语义：逐折 test 窗 |
| `suspension_policy` / `delisting_policy` / `tradability_policy` / `cost_treatment` / `overlap_policy` | 非空文本 | 是 | 规则 / 口径引用；M0 无训练标签也要写明重叠处理 |
| `registration_mode` | `retrospective_replay` | 是 | M0 只允许事后协议化重放 |
| `evidence_eligibility` | `research_only` | 是 | 不具备 champion 资格 |
| `content_hash` | 64 位小写 hex | 是 | **派生值**：`lower_hex(sha256("tellurion.research.label_spec/v1" + "\n" + canonical))` |

**canonical 规则**（设计 `f435309` §3.2，**实现 owner = contracts `research` v0.25.1**）：UTF-8 无 BOM、只 `\n`、字段按契约声明顺序、无 HTML 转义、无尾随换行、整数不带科学计数法、数组升序；`content_hash` 与 `created_at` **不参与** canonical。本仓 `LabelSpec.Canonical()` / `ComputeHash()` 直接委托 `research.LabelSpec.CanonicalBytes()` / `Hash()`，不再自写第二份编码。`TestLabelSpecHashExcludesServerFields` 钉住排除规则，`TestLabelSpecCrossRepoGolden` 与 contracts 的 golden 逐字节比对。

**引用三分型**（设计 §2 / §3.4）：

| 类型 | 本字段 | 校验 |
|---|---|---|
| 版本化外部引用（core owner） | `return_definition_ref` / `benchmark_ref`（非 null 时） | 形状与取值由 contracts `research` 校验（`.../vN` 或 `...-vN`）；`return_definition_ref` 另须在本仓登记闭集内（`ashare-metric-v1` / `core.walkforward.metrics/v1`），越界 ⇒ `400 unknown_ref` |
| 版本化外部引用（本仓 owner） | `metric_caliber_ref` | 形状须满足 contracts 版本化引用（**不接受** `wfa.oos.v1` 这类 `....vN`），且在 in-repo 闭集内（当前 `core.walkforward.metric_caliber/v1`）；不认识 ⇒ `400 unknown_ref` |
| 可空外部引用 | `benchmark_ref` | `null` = 无基准（合法）；空串 / 空白串一律拒绝（本仓 owner 文案）；非 null 的版本形状由 contracts 校验 |

`return_definition_ref` 闭集 = `ashare-metric-v1` / `core.walkforward.metrics/v1`；`metric_caliber_ref` 闭集 = `core.walkforward.metric_caliber/v1`。本仓 v2 既有口径 id（`wfa.oos.v1` / `wfa.diff.v1`）形状不合契约，**不能**直接用作 LabelSpec caliber；需要时按契约形状重新登记（如 `wfa.oos/v1`）。

**小数与时间归一（设计 §3.2 规则 4 / 6）**：canonical 要求十进制定点 ≤6 位小数、去尾零、禁 `+` / 禁 `-0`，时间只允许 `YYYY-MM-DD` 或秒级 `Z` 结尾的 RFC3339。**M0 的 v1 `LabelSpec` 不含小数与时间字段**（`benchmark_ref` 是代码不是时点、没有 `created_at` 的 wire 字段），所以这两条规则今天不需要归一器；一旦加入这类字段必须**升 `schema_version`** 并先实现归一，不得就地放宽。`TestLabelSpecHashExcludesServerFields` 与 golden 用例共同钉住现状。

**端点语义**：

- `POST /internal/research/labels`：严格解码（`DisallowUnknownFields`）→ 形状 / 词表 / 引用 / hash 全校验 → 只插不改。同键同内容 = no-op（幂等，返回同一 `created_at`）；同键异内容 = `409 label_spec_conflict`。
- `GET /internal/research/labels/{id}/{version}`：读回 `canonical` 解出的 wire 形状 + `created_at`；不存在 `404 label_spec_not_found`。
- `GET /internal/research/labels/{id}/{version}/caliber`：只回 `return_definition_ref` / `metric_caliber_ref` / `primary_metrics` / `content_hash`，**不出现任何指标数值**（本仓不重算 core 指标）。

**明确不做**：标签生成、训练/验证切分、purge/embargo 计算、模型训练；也不接管 core 指标。`purge/embargo` 是协议字段（orchestration），不在本仓。

**可执行锚点**：`TestLabelSpecRegister` / `TestLabelSpecUnknownReturnDefinition` / `TestLabelSpecHashMismatch` / `TestRestartRead`（PG）；wire 层 `TestLabelSpecWireErrors`、`TestLabelSpecPostIsIdempotent`。**跨仓对齐**：`TestLabelSpecCrossRepoGolden` 用 contracts `research/golden_test.go` 的 LabelSpec golden 夹具验证 canonical 与 hash **逐字节**一致（2026-12-06 实测通过）——不 import 未发布包，但两边的 hash 语义相同，tag 发布后切类型不致既有登记字节失配。证据在 `reports/v3/M0-01/`。
