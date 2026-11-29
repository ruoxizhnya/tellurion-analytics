---
status: active
last-verified: 2026-11-30
verified-by: 2026-11-30 ODR-075 D3 落账（P1c 滚动相关性判定归本仓：`ANALYTICS-V2-P1C-ROLLING-CORRELATION` ⛔→⬜，扩既有 `POST /api/analysis/correlation` 加滚动窗口/阈值/`pass`/`method_version`，`pass` 仅作机器证据、决定权归门禁记录；Block Bootstrap 不立项——仅启动动态路由时触发，ADR 未立）；此前：2026-11-13 档 4/档 5 两单收口 ✅——`ANALYTICS-CI-GATES`：CI 起 `postgres:16` service + `pg_isready`，注入 `ANALYTICS_TEST_DSN`（临时库 `tellurion_analytics_test`，非部署库），库侧 **9 条**用例由 SKIP 转 PASS（带 DSN 112 PASS/1 SKIP，无 DSN 103 PASS/10 SKIP；余 1 条需 `ORCHESTRATION_TEST_DSN` 按设计 skip），迁移走内嵌 `Migrate`（CI 不另设迁移步），`-p 1` 避免 `Migrate` DDL 与并发事务真 deadlock（40P01 实测）；覆盖率门 **72%** = 隔离 PG 实测 **77.1%** 取整 77 - 5，如实边界：单文件最大影响 4.6 点（`sensitivity_test.go` ⇒ 72.5%），5 点余量防累计漂移、删到破坏编译的测试文件则 CI 步 EXIT=1 红；`AN-SERVICE-PROBE-NAME`：`SERVICE.md:80/:100` 与 `docs/runbook.md:236` 现状陈述改 `/healthz`，活跃文档 0 处把现状探针写成 `/health`。此前：2026-11-13 五角审查档 4 立单（只立单不施工）——新立 `ANALYTICS-CI-GATES`；档 5 新立 `AN-SERVICE-PROBE-NAME`；此前：2026-11-12 挂起任务处置批次（主任指令）——K7 维持 ⏸（零写者未变）；§一 补归档挂起腿指针（ANALYTICS-METRIC-DRIFT 真实 run artifact 腿，ADR-039 T2 前置）。此前： 2026-11-12 `X-DEP-BUMP-CONSUMERS` 回补 `govulncheck` 门（首轮 `19a2246` 只升 pin 未加门，本次补 CI 步并真做降版破坏验证）；W7 两单收口：`AN-GRACEFUL-SHUTDOWN` ✅（`signal.NotifyContext` + 10s 有界 drain + 两条真 listener 用例与真破坏验证）、`AN-REPORT-CONFLICT-409` ✅（`classify` 增 `409 report_conflict` + api-schema §2/§3 词表与幂等语义 + 用例与真破坏验证），原文与施工记录均移入归档；2026-11-11 全面审查 W7 台账立单（A5 授权）——新立 2 条六字段单，证据坐标引 ODR-072 / ODR-069（`tellurion-docs:docs/archive/odr/`）；W5-F6 原派的 `AN-READYZ-PROBE` 经实测证伪撤销（analytics compose 已是 HTTP `/healthz`，弱探针实属 strategy，见 ODR-072 订正注记）。此前 2026-11-11 `ANALYTICS-METRIC-DRIFT` ✅（跨仓 ADR-039 §3 D4-T2 量测前置：`testdata/core-run-metrics.golden.json`（`kind=synthetic_nav`，core 权威实现产出）+ `TestComputedMetrics_NoDriftAgainstCoreGolden` 三指标对拍 + 阈值边界用例；破坏验证真做真还原；真实 run artifact 腿 ⏸ 见归档重开条件）；QT-43 收口 ✅（2026-11-10：⑤ 三条判据逐条点名用例 + 真库/真 core 腿均已成立；剩余项逐条定性为 ⑥ 边界外或不可逆历史数据——token 跨仓分发、Migration 059 存量回填、R2 owner 已裁；SVC-AN-G3 维持 ⛔）；R1 偏差①收口（2026-11-10：core K4 按裁决 ⑲ 落地 404 `run_not_found` / 409 `run_result_incomplete` / 409 `run_result_failed` 三态码，本仓 `ResultReader` 按契约 code 映射、未知 409 fail-closed；3 条新用例 + 一条破坏验证真做真还原）；`SVC-AN-G3` ⛔ 前置复核（2026-11-10：core 非测试 Go 对 analytics 零命中，且 `SVC-CORE-AN-RETIRE` 结论为「保留并冻结」+ K7 生产写者为 0 ⇒ 无消费者，维持 ⛔）；QT-43 真 core 进程 + 真 PG invalid 行端到端实跑（2026-11-10：core 持久读面 200 `status=invalid` → 本仓 409 `run_result_invalid` + reasons 原样透传，反向对照 404 / 503 各一条，库与进程已清）；QT-43 复核（未落项与 2026-10-26 一字不差）；SVC-ORCH-G1 调用方腿（`SensitivityQueue` 携带 service token、`ANALYTICS_ORCHESTRATION_TOKEN` 接线，2026-11-09）；SVC-AN-G1/G2/G4 真库腿补齐（便携 PostgreSQL 16.2 @ 55432：/readyz 200→503→200、迁移重放、全套 -count=1 绿）；**2026-11-10 主任裁决 A（ADR-0005）**：本仓定位独立只读分析服务/参考实现，core `metrics`/`reporting` 不迁移（保留冻结），`SVC-AN-G3` 关闭、K7 挂起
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

#### 2026-11-30 v2.0 门禁任务单（只立单不施工）

> 来源：`tellurion-docs:docs/design/v2-0-target-architecture.md` §4/§6。本仓目标增量 = 只读对照；仅启动动态路由时加显式 `seed` 的压力检验。

### ANALYTICS-V2-P1C-ROLLING-CORRELATION · 新策略与已有策略集的滚动相关性判定 [P1] ⬜ 可开工（owner 已裁：本仓）

> 档 5（v2 门禁）· 来源：v2 目标 §6 P1c「新增策略与已有策略滚动相关性 `< 0.5`」· 裁决：ODR-075 D3 · 依赖：无

- **① 目标**：给 P1c 出口一个机器可判定的入口：新策略与已有策略集的滚动相关性 `< 0.5`，判据可复算。
- **② 上下文（实测）**：本仓**已有** `POST /api/analysis/correlation`（`internal/httpapi/api.go:69`、`internal/analysis/correlation.go:15-36`：入参 `run_ids`、输出两两 Pearson 矩阵、任一 run 不可用整体拒绝）——缺的只是**滚动窗口、阈值结论与「已有策略集」的显式化**，不是缺统计引擎。orchestration 侧不解释结果（`tellurion-orchestration:internal/plan/plan.go:3-12`）。
- **③ 裁决结论（2026-11-30，ODR-075 D3）**：**归本仓**。理由贴 v2 边界：analytics = 只读参考与压力分析、不接管生产结果（§2/§4）；orchestration = 只调度、不解释结果（§4），把判定放调度侧会违反它自己的边界条款并引入统计依赖。
  - **接口边界（扩既有端点，不新造端点族）**：请求加 `baseline_run_ids` / `candidate_run_id` / `window` / `threshold`；响应加 `rolling[]` / `max_corr` / `pass` / `method_version`。`baseline_run_ids` 由调用方显式传入（取自 strategy 资产面已 promoted 的 V1 与在册策略对应的 run），本仓不跨仓查资产库或 run 表。
  - **决定权不在本仓**：`pass` 只是**机器证据**；采用/拒绝是门禁记录的决定（`tellurion:docs/TASKS.md` 与 ODR），服务不拥有人工决策权（目标 §7.1）。
  - **明确不做**：不做策略选包、不改回测结果、不接管 core 指标；不引 `seed` 随机过程。
- **④ 要求**：滚动口径**初始默认**= 窗口 60 个交易日 / 步长 20 / 最小有效样本 40（不足即 `insufficient_sample`，不返回默认通过）；`method_version` 形如 `rolling-pearson.v1`，任何参数调整都必须升版本并回传；输入不足或 run 不可用一律 fail-visible（4xx，不返回空矩阵）。
- **⑤ 验收**（可机械执行）：① `go test ./internal/analysis -run 'TestRollingCorrelation_HighPairFails|TestRollingCorrelation_LowPairPasses|TestRollingCorrelation_InsufficientSample' -count=1` PASS（高相关对 → `pass=false`；低相关对 → `pass=true`；样本不足 → 错误码）；② `go test ./internal/httpapi -run TestCorrelation_RollingPayload -count=1` PASS（响应含 `rolling[]`、`max_corr`、`pass`、`method_version`，且 `baseline_run_ids` 缺省时 400）；③ 破坏验证：把阈值临时改成 0.99 ⇒ 低相关对用例红；把 `method_version` 去掉 ⇒ ② 红；④ 复算一致性：同输入两次调用 `rolling[]` 逐元素相等。
- **⑥ 边界**：统计口径与判定入口在本仓；策略集清单归 `tellurion-strategy` 资产面；调度与证据坐标归 `tellurion-orchestration`（只调用 `pass` 存证、不解释其业务含义）；退市标的腿归 `tellurion`（`CORE-V2-P1C-DELISTED-UNIVERSE`）。

> **不立项**：Block Bootstrap / 其他带 `seed` 的压力检验 —— 仅在**启动动态路由时**增加（目标 §6 P2a），且需「动态选包、隐私、校准与回退」ADR Accepted（目标 §9，现状 = 无文件 / 待裁决）。今天立单会变成无消费者的实现。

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
