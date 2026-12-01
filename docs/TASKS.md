---
status: active
last-verified: 2026-11-30
verified-by: 2026-11-30 K7 重开条件复核（不成立：RegisterBenchmark 生产调用方仍为 0，只有定义/测试/core 冻结守卫注释）+ 「动态选包 ADR」引用口径订正（目标 §9 已为「未起草·判定不起草」，不再写「待裁决」）；此前：2026-11-30 ANALYTICS-V2-P1C-ROLLING-CORRELATION ✅（commit `4e4eaee`：扩既有 `POST /api/analysis/correlation` 加滚动判定，响应 `rolling[]`/`max_corr`/`pass`/`method_version`=rolling-pearson.v1，样本不足新增 `409 insufficient_sample`；api-schema / ARCHITECTURE / dataflow 三件同步；analysis 包 81.1%、新增语句 100%，破坏验证真做真还原）；此前：2026-11-30 ODR-075 D3 落账（P1c 滚动相关性判定归本仓：`ANALYTICS-V2-P1C-ROLLING-CORRELATION` ⛔→⬜，扩既有 `POST /api/analysis/correlation` 加滚动窗口/阈值/`pass`/`method_version`，`pass` 仅作机器证据、决定权归门禁记录；Block Bootstrap 不立项——仅启动动态路由时触发，ADR 未立）；此前：2026-11-13 档 4/档 5 两单收口 ✅——`ANALYTICS-CI-GATES`：CI 起 `postgres:16` service + `pg_isready`，注入 `ANALYTICS_TEST_DSN`（临时库 `tellurion_analytics_test`，非部署库），库侧 **9 条**用例由 SKIP 转 PASS（带 DSN 112 PASS/1 SKIP，无 DSN 103 PASS/10 SKIP；余 1 条需 `ORCHESTRATION_TEST_DSN` 按设计 skip），迁移走内嵌 `Migrate`（CI 不另设迁移步），`-p 1` 避免 `Migrate` DDL 与并发事务真 deadlock（40P01 实测）；覆盖率门 **72%** = 隔离 PG 实测 **77.1%** 取整 77 - 5，如实边界：单文件最大影响 4.6 点（`sensitivity_test.go` ⇒ 72.5%），5 点余量防累计漂移、删到破坏编译的测试文件则 CI 步 EXIT=1 红；`AN-SERVICE-PROBE-NAME`：`SERVICE.md:80/:100` 与 `docs/runbook.md:236` 现状陈述改 `/healthz`，活跃文档 0 处把现状探针写成 `/health`。此前：2026-11-13 五角审查档 4 立单（只立单不施工）——新立 `ANALYTICS-CI-GATES`；档 5 新立 `AN-SERVICE-PROBE-NAME`；此前：2026-11-12 挂起任务处置批次（主任指令）——K7 维持 ⏸（零写者未变）；§一 补归档挂起腿指针（ANALYTICS-METRIC-DRIFT 真实 run artifact 腿，ADR-039 T2 前置）。此前： 2026-11-12 `X-DEP-BUMP-CONSUMERS` 回补 `govulncheck` 门（首轮 `19a2246` 只升 pin 未加门，本次补 CI 步并真做降版破坏验证）；W7 两单收口：`AN-GRACEFUL-SHUTDOWN` ✅（`signal.NotifyContext` + 10s 有界 drain + 两条真 listener 用例与真破坏验证）、`AN-REPORT-CONFLICT-409` ✅（`classify` 增 `409 report_conflict` + api-schema §2/§3 词表与幂等语义 + 用例与真破坏验证），原文与施工记录均移入归档；2026-11-11 全面审查 W7 台账立单（A5 授权）——新立 2 条六字段单，证据坐标引 ODR-072 / ODR-069（`tellurion-docs:docs/archive/odr/`）；W5-F6 原派的 `AN-READYZ-PROBE` 经实测证伪撤销（analytics compose 已是 HTTP `/healthz`，弱探针实属 strategy，见 ODR-072 订正注记）。此前 2026-11-11 `ANALYTICS-METRIC-DRIFT` ✅（跨仓 ADR-039 §3 D4-T2 量测前置：`testdata/core-run-metrics.golden.json`（`kind=synthetic_nav`，core 权威实现产出）+ `TestComputedMetrics_NoDriftAgainstCoreGolden` 三指标对拍 + 阈值边界用例；破坏验证真做真还原；真实 run artifact 腿 ⏸ 见归档重开条件）；QT-43 收口 ✅（2026-11-10：⑤ 三条判据逐条点名用例 + 真库/真 core 腿均已成立；剩余项逐条定性为 ⑥ 边界外或不可逆历史数据——token 跨仓分发、Migration 059 存量回填、R2 owner 已裁；SVC-AN-G3 维持 ⛔）；R1 偏差①收口（2026-11-10：core K4 按裁决 ⑲ 落地 404 `run_not_found` / 409 `run_result_incomplete` / 409 `run_result_failed` 三态码，本仓 `ResultReader` 按契约 code 映射、未知 409 fail-closed；3 条新用例 + 一条破坏验证真做真还原）；`SVC-AN-G3` ⛔ 前置复核（2026-11-10：core 非测试 Go 对 analytics 零命中，且 `SVC-CORE-AN-RETIRE` 结论为「保留并冻结」+ K7 生产写者为 0 ⇒ 无消费者，维持 ⛔）；QT-43 真 core 进程 + 真 PG invalid 行端到端实跑（2026-11-10：core 持久读面 200 `status=invalid` → 本仓 409 `run_result_invalid` + reasons 原样透传，反向对照 404 / 503 各一条，库与进程已清）；QT-43 复核（未落项与 2026-10-26 一字不差）；SVC-ORCH-G1 调用方腿（`SensitivityQueue` 携带 service token、`ANALYTICS_ORCHESTRATION_TOKEN` 接线，2026-11-09）；SVC-AN-G1/G2/G4 真库腿补齐（便携 PostgreSQL 16.2 @ 55432：/readyz 200→503→200、迁移重放、全套 -count=1 绿）；**2026-11-10 主任裁决 A（ADR-0005）**：本仓定位独立只读分析服务/参考实现，core `metrics`/`reporting` 不迁移（保留冻结），`SVC-AN-G3` 关闭、K7 挂起
---

# TASKS — tellurion-analytics 未完成项

> **归档说明（2026-11-11）**：本文件已瘦身为「只装未做的事」。2026-11-10 及以前已收口（✅）的任务原文、施工记录、验收输出与破坏验证，已逐字移入 [`docs/archive/tasks-archive-2026-11.md`](archive/tasks-archive-2026-11.md)；该文件顶部有「检索索引」表（ID / 标题 / 收口日期 / commit / 证据链接）。检索：`grep -n "<任务ID或commit>" docs/archive/tasks-archive-2026-11.md`。
>
> 状态：`⬜ 待做` / `🔶 进行中` / `⛔ 阻塞（有未解除前置）` / `⏸ 挂起（外部依赖或已裁决暂不实施；**不计入开放项**，重开须另立单并满足该条「重开条件」）` / `✅ 完成（附日期，随即移入归档）`

## 一、未做 / 挂起 / 外部依赖

> 本节 = 本轮（2026-11-11）台账重整后剩下的挂起项（`K7`）。全面审查 W7 新立的 2 单（`AN-GRACEFUL-SHUTDOWN` / `AN-REPORT-CONFLICT-409`）已全部 ✅（2026-11-12，原文与施工记录见归档）；此前已收口 / 已关闭单的正文与施工记录全部在归档文件里。
>
> **归档挂起腿指针（2026-11-12 补）**：`ANALYTICS-METRIC-DRIFT` ✅ 但其**真实 run artifact 腿 ⏸**（合成夹具已落，真实 artifact 对拍是 ADR-039 T2 的前置）——重开条件见归档条目，本节不镜像正文。

### K7 · `RegisterBenchmark` 零生产调用 [P2] ⏸

- **① 目标**：为「基准登记」这个能力找到真实写消费者，或明确它长期不接。
- **② 上下文**：`SVC-AN-G3` 经 2026-11-10 主任裁决 A（`docs/adr/0005-独立只读参考实现-core不迁移.md`）关闭——本仓定位为独立只读分析服务 / 参考实现，core 不迁移 `metrics` / `reporting`，`SVC-CORE-AN-RETIRE` 结论为「保留并冻结」。因此 `RegisterBenchmark` 至今**没有生产调用方**，登记不伪造消费者。
- **③ 要求**：若重开——先有确定的写入方（core 报告面 / UI / 编排），再补真实调用腿与对拍，最后才把它从挂起转开放。
- **④ 约束与非目标**：不为「消灭零调用」造内部消费者；不因此重启 `SVC-AN-G3`。
- **⑤ 验收**：出现真实调用方且有一条端到端用例。
- **⑥ 边界**：本仓端点；消费者归属由立单时确定。
- **重开条件**：出现基准写消费者时**另立单**。
- **最近复核（2026-11-30）：不成立**。全仓 `RegisterBenchmark` 的命中只有三类——**定义**（`internal/analysis/store.go:18` 接口、`pgstore.go:213` 实现）、**测试**（`api_test.go` / `e2e_test.go` / `pgstore_test.go`）、**core 冻结守卫的注释**（`tellurion:internal/repoguard/analytics_impl_freeze_test.go:7` 明写「生产零调用」）；**生产调用方仍为 0**。没有任何仓新开「基准写入」需求 ⇒ 维持 ⏸。

#### 2026-11-30 v2.0 门禁任务单（已收口）

> 来源：`tellurion-docs:docs/design/v2-0-target-architecture.md` §4/§6。`ANALYTICS-V2-P1C-ROLLING-CORRELATION` 已于 2026-11-30 ✅（commit `4e4eaee`，原文与施工记录见归档「2026-11-30 收口」节）。

#### 2026-12-01 v2.0 W3 · analytics 侧施工单

> 来源：`tellurion-docs:docs/design/v2-0-implementation-design.md` §2.2 W3 施工单与 §3 验收矩阵。顺序按该节依赖（TCA → V-24 → V-25 → V-26 → V-05.P3），组内串行、一单/一点一个 commit。
>
> 跨仓腿（本轮不在本仓做，报告里显式标未覆盖）：`I-V37.P4` → `tellurion:pkg/marketimpact` 成本假设包审批；`I-V24.P6` → `tellurion-orchestration:internal/plan`；`I-V25.P1/P2/P6` → `tellurion-strategy:internal/asset` / `tellurion:pkg/backtest`；`I-V25.P4` → `tellurion-orchestration:internal/queue`；`I-V26.P6` 的消费腿 → `tellurion:pkg/risk`。

##### ANALYTICS-V2-EVIDENCE-GATE · v2 证据门禁接入 [P1] ✅ 2026-12-01

- **① 目标**：让设计 §3 对 analytics 的「统计类验收 = 报告产物 + 门禁」真正可失败，而不是 `go test -run TestV2Evidence` 在用例不存在时以「无匹配用例」exit 0 空跑变绿。
- **② 上下文**：core / data / risk 三仓已有 `internal/repoguard` 的 `TestV2Evidence`（R-A~R-G），本仓此前没有 `internal/repoguard`，§3 多条 analytics 行标「门禁未建」。
- **③ 要求**：照搬三仓同源规则与 `reports/v2/COVERAGE.md` + `COVERAGE.d/` 结构，不自创判定；登记按会话拆文件。
- **④ 约束与非目标**：不改门禁规则；新增 E-ID 目录后必须同时补产物与 `mutation.log`（R-B/R-D/R-E）。
- **⑤ 验收**：`go test ./internal/repoguard -run TestV2Evidence -v` → exit 0；破坏验证在独立 worktree 做并留 `reports/v2/<E-ID>/mutation.log`。
- **⑥ 边界**：`internal/repoguard/**` 只做门禁，不放生产逻辑。

##### ANALYTICS-V2-W3-TCA · 交易成本分析 [P1] ✅ 2026-12-01

> 施工记录：P1 `4d3d54e`、P2 `992a5eb`、P3 `23cf1b1`、P6 `1e4b878`、P5 `1091462`；收口补夹具 `ad71ece`（同标的多笔成交，修聚合/月度判据红）；产物 `reports/v2/E-V37-{1,2,3}/`。外仓腿：`I-V37.P4`（core `pkg/marketimpact` + risk 审批）未覆盖，已在 `E-V37-3/improvement.md` 标明。

- **① 目标**：消费 core 权威账本的逐笔分解，产出按标的/时段/算法/规模的聚合、冲击/时机/费用归因、改进前后对照与月度章节。
- **② 上下文**：本仓无 `tca.go`；`attribution.go` 只有因子/Brinson；core 侧 `pkg/ledger` 的 `DecomposeSlippage`（I-V17.P3）已落，`SlippageDecomposition` 的 wire 字段为 `arrival_price/total_bps/fee_bps/timing_bps/impact_bps/residual_bps/*_known/undetermined`。
- **③ 要求**：`internal/analysis/tca.go` 新建 `TCARecord`（core wire 的只读镜像，**不 import core**）与 `BuildTCAReport`；分解缺失/不平走「不可判定 + 残差报告」，**不重算** bps（ADR-048 D4）；`report.go` 增月度 TCA 章节与改进前后对照。
- **④ 约束与非目标**：不重算逐笔分解；不写上游表；`I-V37.P4`（core `pkg/marketimpact` 成本包审批）不在本仓。
- **⑤ 验收**：`go test ./internal/analysis -run TestTCAPipeline -v`、`-run TestTCAAttribution -v`、`-run TestTCAImprovement -v`；产物 `reports/v2/E-V37-1/tca.md`、`reports/v2/E-V37-2/tca.md` + metrics.json、`reports/v2/E-V37-3/improvement.md`。
- **⑥ 边界**：本仓只做聚合与报告；逐笔分解与回灌审批分别归 core 账本与 risk。

##### ANALYTICS-V2-W3-PLATEAU · 参数高原与 PBO [P1] ✅ 2026-12-01

> 施工记录：P1 `844b4f1`、P2 `e3a279f`、P3 `029f80a`、P4 `913e8a4`、P5 `620800b`；产物 `reports/v2/E-V24-{1,2,3,4}/`。外仓腿：`I-V24.P6`（orch 网格预算/缓存）未覆盖，已在 `E-V24-3/pbo.md` 标明。

- **① 目标**：网格预注册、邻域统计、拒绝孤立尖峰、PBO/CSCV、OOS 相关性联动。
- **② 上下文**：只有 `sensitivity.go` 的网格展开；无 `plateau.go` / `pbo.go`。
- **③ 要求**：`internal/analysis/plateau.go`（`ParameterGrid` 预注册 + 均值/方差/最差分位/胜率/换手 + 热力图 + 选择规则 + OOS 相关性）、`internal/analysis/pbo.go`（CSCV PBO）。
- **④ 约束与非目标**：网格未声明拒绝评估；PBO 超阈值不晋级；`I-V24.P6`（orch 预算/缓存）不在本仓。
- **⑤ 验收**：`-run TestPlateauGrid`、`-run TestPlateauSelect`、`-run TestPlateauOOS`；产物 `reports/v2/E-V24-1/plateau-map.md`、`E-V24-2/plateau.md`、`E-V24-3/pbo.md`、`E-V24-4/plateau-oos.md`。
- **⑥ 边界**：本仓只做统计与判定；回测执行与预算归 orchestration。

##### ANALYTICS-V2-W3-SHADOW · 预注册指标与影子增量 [P1] ✅ 2026-12-01

> 施工记录：P3 `3fd8be8`、P5 `dcfe900`；产物 `reports/v2/E-V25-2/`。外仓腿：`I-V25.P1/P2/P6`（core `pkg/backtest` + strategy）与 `I-V25.P4`（orch 影子任务）未覆盖，已在 `E-V25-2/delta.md` 标明。

- **① 目标**：影子对照的 analytics 腿——预注册主/约束指标（带 `metric_caliber_id`，事后改拒绝）与 ΔSharpe/ΔMaxDD/ΔTurnover/容量 + CI 报告。
- **② 上下文**：`benchmark.go:67` 有基准负载但无指标注册；本仓无 `shadow.go`；基线身份/口径锁定/晋级门禁分别在 strategy / core / strategy。
- **③ 要求**：`benchmark.go` 增预注册指标表与封存校验（改公式 = 新 `metric_caliber_id`，ADR-048 D3）；新建 `shadow.go` 出增量与 CI；无 CI 视为报告不完整。
- **④ 约束与非目标**：不实现影子任务调度（`I-V25.P4` 归 orch）、不实现基线身份与晋级门禁（`I-V25.P1/P2/P6`）。
- **⑤ 验收**：`-run TestPreRegisteredMetrics`、`-run TestShadowDelta`；产物 `reports/v2/E-V25-2/delta.md` + metrics.json。
- **⑥ 边界**：本仓只出对照报告；采纳/晋级由 strategy 门禁记录裁决。

##### ANALYTICS-V2-W3-SLICES · 分行情归因 [P1] ✅ 2026-12-01

> 施工记录：P1/P2/P4 `1f1ce52`、P3 `0b4869f`、P5/P6 `91f8d4d`；产物 `reports/v2/E-V26-{1,2,3}/`。外仓腿：`I-V26.P6` 的 `pkg/risk` 消费腿未覆盖，已在 `E-V26-3/reviewable.md` 标明。

- **① 目标**：切片定义版本化、按切片出指标与 CI、小样本纪律、行业/风格/成本分解与残差、标准报告切片章节与交易清单、切片结果落证据供 V-38 消费。
- **② 上下文**：`attribution.go` 有因子/Brinson、`metrics.go:70` 有全局指标、`stats.go:18` 有样本标准差、`report.go:17` 有报告 ID、`export.go` 有 HTML/CSV；无切片定义。
- **③ 要求**：`SliceDefinition`（波动分位/趋势/流动性/regime，版本化，缺失拒绝出报告）；按切片输出收益/回撤/胜率/换手/暴露/样本量/CI；小样本标「不可判定」；分解不平出残差报告；报告必须带交易清单。
- **④ 约束与非目标**：`I-V26.P6` 的 `pkg/risk` 消费腿不在本仓；不另立指标口径（ADR-048 D1）。
- **⑤ 验收**：`-run TestSliceDefinition`、`-run TestSmallSample`、`-run TestAttributionBreakdown`、`-run TestSliceReport`；产物 `reports/v2/E-V26-1/slices.md`、`E-V26-2/small-sample.md`、`E-V26-3/reviewable.md`。
- **⑥ 边界**：本仓出切片证据；必亏环境识别与消费归 V-38 / core `pkg/risk`。

##### ANALYTICS-V2-W3-CONTRIBUTION · 边际贡献评估 [P1] ✅ 2026-12-01

> 施工记录：P3 `6be6473`；产物 `reports/v2/E-V05-2/`。外仓腿：无（权威净值口径在 core `pkg/backtest/metrics`，本仓只做参考实现并标 caliber）。

- **① 目标**：评估数据源/因子的边际贡献（IC / Sharpe / 回撤 / 换手 + CI），样本不足标「不可判定」。
- **② 上下文**：本仓无 `contribution.go`；`benchmark.go`/`report.go`/`stats.go` 可复用。
- **③ 要求**：`internal/analysis/contribution.go` 新建 `EvaluateContribution`：给「有/无该数据源」两组收益与因子值，出 Δ 指标与置信区间；样本不足显式不可判定。
- **④ 约束与非目标**：不重算 core 权威净值/回撤/Sharpe 定义（ADR-048 D1，本仓是参考实现，须标 `metric_caliber_id`）；不做数据采集。
- **⑤ 验收**：`go test ./internal/analysis -run TestContribution -v`；产物 `reports/v2/E-V05-2/contribution.md` + metrics.json。
- **⑥ 边界**：本仓只做评估；数据接入与目录归 data。
>
> **不立项**：Block Bootstrap / 其他带 `seed` 的压力检验 —— 仅在**启动动态路由时**增加（目标 §6 P2a），且需「动态选包、隐私、校准与回退」ADR Accepted（目标 §9，**2026-11-30 口径：未起草——该 ADR 已被判定「不起草」并入触发式登记，立项条件 = `CORE-V2-P2A-MONITOR-WIRING` ✅ 且有可复核校准证据**）。今天立单会变成无消费者的实现。

#### 2026-11-13 五角审查 · 档 4 / 档 5（已收口）

> `ANALYTICS-CI-GATES` 与 `AN-SERVICE-PROBE-NAME` 均已 ✅（2026-11-13），原文与施工记录在归档「2026-11-13 收口」节，索引见归档顶部检索表。

## 二、跨仓指针（不在本仓，勿双写）

| 事项 | 去哪 |
|---|---|
| core 侧指标/报告实现（保留冻结）与退役结论 | `tellurion:docs/TASKS.md` |
| 编排侧调用与 token | `tellurion-orchestration:docs/TASKS.md` |

## 维护本文件

- **新增单**：写全六字段；六字段里必须显式引用**冻结契约的路径与节号**（契约仓的包路径、设计文档的节号），不许写"参考相关实现"。
- **派工前先证伪前提**：读码核对工单写的前提；不符就停下回报 + 给拆法，不硬做、不扩范围。
- **跨仓引用写 `repo:path`**（如 `tellurion:docs/TASKS.md`），不做可点击相对链接。
- **顺序纪律**：同一波次内撞同一批文件的单按单号串行，一单一 commit。
