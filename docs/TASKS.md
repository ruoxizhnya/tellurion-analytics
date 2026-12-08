---
status: active
last-verified: 2026-12-08
verified-by: 2026-12-08 M4 全面收口轮（`ANA-MIGRATION-REPLAY-ORDER` 修复：三条 analysis_type 快照改 NOT VALID + 链尾 VALIDATE，非空库重放由红转绿、新增 `TestPGAnalysisTypeCheckIsValidated` 并做删 VALIDATE 破坏验证；本仓 `-race` 全绿）；此前：2026-12-08 V3 M3 收口 Phase 0 `ANA-V3-M3-P0B-ANALYSIS-TYPE-CHECK`（analysis_type CHECK 补全、进程内护栏 + 真库落行腿、破坏验证）；2026-12-01 v2.0 W3 `ANALYTICS-V2-W3-WFA-SUMMARY`（`I-V27.P5/P6` / `E-V27-3`）收口 ✅（commit `e69679b`：`wfa_summary.go` 由逐折记录重算 OOS 分布/CI/参数漂移/失效折；`wfa_diff.go` 把差异分成「折窗口变了」与「折结果变了」并给好在哪/差在哪，`RollForwardWFARecords` + `VerifyRollingRecompute` 逐折 hash 比对；产物 `reports/v2/E-V27-3/wfa.md`，本次 7 折/完成 5/不可用 2/5 笔，rolling 7/7 一致，三条破坏验证真做真还原）；2026-12-01 v2.0 W3 `ANALYTICS-V2-W3-WFA-RECORD`（`I-V27.P4` / `E-V27-2` analytics 腿）收口 ✅（commit `b7f6934`：`internal/analysis/wfa_record.go` 消费折叠计划，逐折落请求/回执/指标/交易/快照身份/折 hash，`VerifyWFARecords` 四层比对任一不符即 `ErrWFARecordMismatch`；产物 `reports/v2/E-V27-2/{wfa.md,metrics.json,mutation.log}`，6 折 / 完成 4 / 不可用 2 / 4 笔交易，三条破坏验证真做真还原）；2026-12-01 v2.0 W4 `ANALYTICS-V2-W4-CALIBRATION`（`E-V06-2`）收口 ✅（commit `475be84`：独立 data 实例取真实 1d/qfq 快照，`process_calibration.go` 消费 kit GBM/OU + 诊断，三问报告落 `reports/v2/E-V06-2/calibration.md`；身份 404 / `data_version_registered=false` 时不复用、不声称重放；三条破坏验证真做真还原）；2026-12-01 v2.0 W4 `ANALYTICS-V2-W4-REGIME-STUDY` 缺陷修复（连带 core DD-10）：`regime_study.go` 的 OOS 路由对未登记标签不再 `nil[t]` 越界 panic，改为显式失败并点名可选集合（commit `ff0846b`）；`TestRegimeStudyUnknownLabelFails` / `TestRegimeOOSRoutingGuard` / 正控 `TestRegimeStudyThreeRegimes` 全绿，三条破坏验证真做真还原；2026-12-01 v2.0 W4 `ANALYTICS-V2-W4-GARCH`（`I-V14.P2`）收口 ✅（commit `c684fec`：kit `v0.6.0` 的 `statistics/process` 接上 GARCH/GJR 的 MLE + 条件波动生成 + `EvaluateGARCHFacts`；`E-V14-1` 新增 GARCH/GJR 两行并重录；`TestGARCH` 7 条全绿、stress 包 95.3%、garch.go 97.4%；三条破坏验证真做真还原）；**已知外因红**：并发提交 `3cf0c77`（`I-V23.P4`）新增 `reports/v2/E-V23-2` 但未同步 `analyticsEvidenceIDs`，`go test ./internal/analysis` 的 `TestV2Evidence` 因此红（不属本条改动）；此前：2026-12-01 v2.0 W4 analytics 侧收口（`I-V14.P1/P3/P4/P5` `072de0f`、`I-V14.P6` `4606b35`、`I-V08.P5`+`I-V38.P3` `1c03105`；新证据 `E-V14-1/2/3`、`E-V08-3`、`E-V38-1`，收口跑全量 `go test ./...` 全绿；`I-V14.P2` 与 `E-V06-2` 挂起待 kit `I-V06.P1`）；此前：2026-11-30 K7 重开条件复核（不成立：RegisterBenchmark 生产调用方仍为 0，只有定义/测试/core 冻结守卫注释）+ 「动态选包 ADR」引用口径订正（目标 §9 已为「未起草·判定不起草」，不再写「待裁决」）；此前：2026-11-30 ANALYTICS-V2-P1C-ROLLING-CORRELATION ✅（commit `4e4eaee`：扩既有 `POST /api/analysis/correlation` 加滚动判定，响应 `rolling[]`/`max_corr`/`pass`/`method_version`=rolling-pearson.v1，样本不足新增 `409 insufficient_sample`；api-schema / ARCHITECTURE / dataflow 三件同步；analysis 包 81.1%、新增语句 100%，破坏验证真做真还原）；此前：2026-11-30 ODR-075 D3 落账（P1c 滚动相关性判定归本仓：`ANALYTICS-V2-P1C-ROLLING-CORRELATION` ⛔→⬜，扩既有 `POST /api/analysis/correlation` 加滚动窗口/阈值/`pass`/`method_version`，`pass` 仅作机器证据、决定权归门禁记录；Block Bootstrap 不立项——仅启动动态路由时触发，ADR 未立）；此前：2026-11-13 档 4/档 5 两单收口 ✅——`ANALYTICS-CI-GATES`：CI 起 `postgres:16` service + `pg_isready`，注入 `ANALYTICS_TEST_DSN`（临时库 `tellurion_analytics_test`，非部署库），库侧 **9 条**用例由 SKIP 转 PASS（带 DSN 112 PASS/1 SKIP，无 DSN 103 PASS/10 SKIP；余 1 条需 `ORCHESTRATION_TEST_DSN` 按设计 skip），迁移走内嵌 `Migrate`（CI 不另设迁移步），`-p 1` 避免 `Migrate` DDL 与并发事务真 deadlock（40P01 实测）；覆盖率门 **72%** = 隔离 PG 实测 **77.1%** 取整 77 - 5，如实边界：单文件最大影响 4.6 点（`sensitivity_test.go` ⇒ 72.5%），5 点余量防累计漂移、删到破坏编译的测试文件则 CI 步 EXIT=1 红；`AN-SERVICE-PROBE-NAME`：`SERVICE.md:80/:100` 与 `docs/runbook.md:236` 现状陈述改 `/healthz`，活跃文档 0 处把现状探针写成 `/health`。此前：2026-11-13 五角审查档 4 立单（只立单不施工）——新立 `ANALYTICS-CI-GATES`；档 5 新立 `AN-SERVICE-PROBE-NAME`；此前：2026-11-12 挂起任务处置批次（主任指令）——K7 维持 ⏸（零写者未变）；§一 补归档挂起腿指针（ANALYTICS-METRIC-DRIFT 真实 run artifact 腿，ADR-039 T2 前置）。此前： 2026-11-12 `X-DEP-BUMP-CONSUMERS` 回补 `govulncheck` 门（首轮 `19a2246` 只升 pin 未加门，本次补 CI 步并真做降版破坏验证）；W7 两单收口：`AN-GRACEFUL-SHUTDOWN` ✅（`signal.NotifyContext` + 10s 有界 drain + 两条真 listener 用例与真破坏验证）、`AN-REPORT-CONFLICT-409` ✅（`classify` 增 `409 report_conflict` + api-schema §2/§3 词表与幂等语义 + 用例与真破坏验证），原文与施工记录均移入归档；2026-11-11 全面审查 W7 台账立单（A5 授权）——新立 2 条六字段单，证据坐标引 ODR-072 / ODR-069（`tellurion-docs:docs/archive/odr/`）；W5-F6 原派的 `AN-READYZ-PROBE` 经实测证伪撤销（analytics compose 已是 HTTP `/healthz`，弱探针实属 strategy，见 ODR-072 订正注记）。此前 2026-11-11 `ANALYTICS-METRIC-DRIFT` ✅（跨仓 ADR-039 §3 D4-T2 量测前置：`testdata/core-run-metrics.golden.json`（`kind=synthetic_nav`，core 权威实现产出）+ `TestComputedMetrics_NoDriftAgainstCoreGolden` 三指标对拍 + 阈值边界用例；破坏验证真做真还原；真实 run artifact 腿 ⏸ 见归档重开条件）；QT-43 收口 ✅（2026-11-10：⑤ 三条判据逐条点名用例 + 真库/真 core 腿均已成立；剩余项逐条定性为 ⑥ 边界外或不可逆历史数据——token 跨仓分发、Migration 059 存量回填、R2 owner 已裁；SVC-AN-G3 维持 ⛔）；R1 偏差①收口（2026-11-10：core K4 按裁决 ⑲ 落地 404 `run_not_found` / 409 `run_result_incomplete` / 409 `run_result_failed` 三态码，本仓 `ResultReader` 按契约 code 映射、未知 409 fail-closed；3 条新用例 + 一条破坏验证真做真还原）；`SVC-AN-G3` ⛔ 前置复核（2026-11-10：core 非测试 Go 对 analytics 零命中，且 `SVC-CORE-AN-RETIRE` 结论为「保留并冻结」+ K7 生产写者为 0 ⇒ 无消费者，维持 ⛔）；QT-43 真 core 进程 + 真 PG invalid 行端到端实跑（2026-11-10：core 持久读面 200 `status=invalid` → 本仓 409 `run_result_invalid` + reasons 原样透传，反向对照 404 / 503 各一条，库与进程已清）；QT-43 复核（未落项与 2026-10-26 一字不差）；SVC-ORCH-G1 调用方腿（`SensitivityQueue` 携带 service token、`ANALYTICS_ORCHESTRATION_TOKEN` 接线，2026-11-09）；SVC-AN-G1/G2/G4 真库腿补齐（便携 PostgreSQL 16.2 @ 55432：/readyz 200→503→200、迁移重放、全套 -count=1 绿）；**2026-11-10 主任裁决 A（ADR-0005）**：本仓定位独立只读分析服务/参考实现，core `metrics`/`reporting` 不迁移（保留冻结），`SVC-AN-G3` 关闭、K7 挂起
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
> 跨仓腿（本轮不在本仓做，报告里显式标未覆盖）：`I-V37.P4` → `tellurion:pkg/marketimpact` 成本假设包审批；`I-V24.P6` → `tellurion-orchestration:internal/plan`；`I-V25.P1/P2/P6` → `tellurion-strategy:internal/asset` / `tellurion:pkg/backtest`；`I-V25.P4` → `tellurion-orchestration:internal/queue`；`I-V26.P6` 的消费腿 → `tellurion:pkg/risk`；`I-V27.P1/P2/P3`（窗口切分 / purge-embargo / 测试窗锁定）→ `tellurion:pkg/backtest/walkforward`。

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
- **2026-12-01 补记（B1，`I-V43.P5` 生产者腿）**：新增 `internal/analysis/shadow_evidence.go` 的 `ShadowDeltaReport.BuildComparisonEvidence` —— 把报告折成 orchestration `kind=shadow_comparison` 的入账载荷（键与账本校验一一对应），并给出 `report_hash`（报告 canonical JSON 的 sha256，内容寻址）。三条拒绝：**不完整报告**（`Complete=false`，缺 CI）、**裸 ref**（无 `scheme://`）、**`basis` 词表外**。判据 `go test ./internal/analysis -run TestBuildComparisonEvidence -v`；破坏验证：去掉完整性闸 ⇒ `不完整报告不得构造成证据` 红。**尚未接线**：本仓没有把该载荷投递到 orchestration 的运行时调用点（缺 orch 地址配置与投递作业），当前只保证「报告 → 合格载荷」这一步可复现，投递归 B2/B3 单。
- **2026-12-01 补记（B2 前置腿，载荷收口）**：`BuildComparisonEvidence` 的返回类型改为 `tellurion-contracts v0.18.0` 的 `evidence.ShadowComparisonPayload`，不再自带一份结构；构造后调 `payload.Validate(candidateRunID)` 自检（裸 ref / `basis` 词表外 / 条数越界在生产者即拒）。`basis` 常量改为契约别名的引用（`ShadowEvidenceBasisOutOfSample` / `InSample` 名字保留）。守卫调整：`TestUpstreamContractOwnerStaysLocal` 的白名单**只**含 `tellurion-contracts/evidence`（证据载荷 owner = 证据账本，不是 analysis DTO），裁决依据与代价见 `docs/api-schema.md` §6.4.1；白名单之外任何 contracts 包仍红。破坏验证：去掉契约自检 ⇒ `TestBuildComparisonEvidence_RejectsBareRefAndUnknownBasis` 红。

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

##### ANALYTICS-V2-W3-WFA-RECORD · 滚动前向测试逐折记录 [P1] ✅ 2026-12-01

> 施工记录：`b7f6934`（`internal/analysis/wfa_record.go` + `wfa_record_test.go` + `wfa_evidence_test.go`；产物 `reports/v2/E-V27-2/{wfa.md,metrics.json,mutation.log}`）。外仓腿：折叠 / purge-embargo / 测试窗锁定归 core `pkg/backtest/walkforward`（`I-V27.P1/P2/P3`，折叠腿验收 `E-V27-2` 的 core 命令）；OOS 分布 / CI / 参数漂移与差异解释归 `I-V27.P5/P6`（`E-V27-3`），本条不越界。
>
> - **实测**：6 折（完成 4 / 不可用 2），4 笔交易；不可用折为 `fold 4`（`data_version_registered=false`，不产指标）与 `fold 5`（测试窗 10 < 20 样本不足）。四层比对 `verified_folds=6/6`，同计划重跑 `replayed_folds=6/6` 且逐折 hash 全同。数据是确定性合成序列（固定公式、无随机数），报告内标明不是市场数据。
> - **破坏验证**：临时副本三条（回执校验 / 汇总重算 / 身份闸门）逐条红；逐字节还原后 SHA256 与基线一致、复绿；见 `reports/v2/E-V27-2/mutation.log`。

- **① 目标**：`internal/analysis/wfa_record.go` 逐折落参数 / 指标 / 交易 / 快照身份 / 折 hash，并证明每一折的记录对应真实发生的那一次运行。
- **② 上下文**：本仓此前无 WFA / Fold / WalkForward 代码；设计 §1 V-27 的折叠在 core `pkg/backtest/walkforward`，`I-V27.P4` 的落点写的是 analytics `report.go` 的逐折段（本条按同包新文件落，验收命令与语义不变）。
- **③ 要求**：`RunWFARecords` 把计划逐折下发，执行器回执它实际收到的请求（区间 / 参数 hash / 快照 hash），记录层不得按计划补一份；`WFAFoldRecord` = request + receipt + 结果 + 折 hash；`VerifyWFARecords` 比对 plan / received / records / summary 四层，任一处不符即 `ErrWFARecordMismatch`；不可用折必须写原因、不得带指标或交易；完成折必须有已登记快照身份。
- **④ 约束与非目标**：不实现窗口切分、purge / embargo、测试窗锁定（`I-V27.P1/P2/P3`）；不做 OOS 分布 / CI / 参数漂移汇总（`I-V27.P5`）；不把合成夹具说成市场数据。
- **⑤ 验收**：`go test ./internal/analysis -run TestWFARecord -v`；产物 `reports/v2/E-V27-2/wfa.md`（报告头带折数 / 交易数 / 不可用折及原因）+ `metrics.json` + `mutation.log`；两道门禁 `go test ./internal/analysis -run TestV2Evidence` 与 `go test ./internal/repoguard -run TestV2Evidence` 全绿。
- **⑥ 边界**：本仓只消费折叠计划并记录 / 回验；窗口切分、泄漏与锁定归 core。

##### ANALYTICS-V2-W3-WFA-SUMMARY · 滚动前向测试汇总与差异 [P1] ✅ 2026-12-01

> 施工记录：`e69679b`（`internal/analysis/wfa_summary.go` + `wfa_diff.go` + `wfa_diff_test.go` + `wfa_diff_evidence_test.go`；产物 `reports/v2/E-V27-3/{wfa.md,metrics.json,mutation.log}`）。外仓腿：窗口切分 / purge-embargo / 测试窗锁定仍归 core `pkg/backtest/walkforward`（`I-V27.P1/P2/P3`）。
>
> - **实测**：本次 7 折（完成 5 / 不可用 2）、5 笔交易；OOS Sharpe 均值 11.9422、中位 12.1996、最小 6.3101、最大 17.4370，CI95 [8.2050, 15.6794]（正态近似，n=5）。与上次比：可比折 3，均值 13.3168→11.9879（Δ -1.3289）；分类为未变 2 / 窗口变了 1 / 结果变了 3 / 新增 1 / 移除 0；好在 `fold 0`（+0.2111），差在 `fold 2`（-3.9867，超阈值标可疑）。rolling 复用 6 条旧折、只跑新增 1 折，与全量重算 7/7 逐折 hash 一致。
> - **破坏验证**：临时副本三条（窗口分类优先级 / rolling hash 比对 / 旧折前缀拒绝）逐条红；逐字节还原后 SHA256 与基线一致、复绿；见 `reports/v2/E-V27-3/mutation.log`。

- **① 目标**：`wfa_summary.go` 由逐折记录重算 OOS 分布 / CI / 参数漂移 / 失效折；`wfa_diff.go` 比较两次 WFA，并验证 rolling 追加与全量重算一致。
- **② 上下文**：逐折记录由 `I-V27.P4`（`wfa_record.go`）提供，前置 `VerifyWFARecords`；本仓无折叠实现，窗口与隔离带来自 core 计划。
- **③ 要求**：差异必须分开「折窗口变了」（训练 / 测试区间变化，退出结论对比）与「折结果变了」（同窗口下参数 / 数据身份 / 状态 / 指标 / 交易变化，附逐字段 before→after）；报告给出「好在哪 / 差在哪」与 `|ΔSharpe| > 3` 可疑折；`RollForwardWFARecords` 只跑新增折，`VerifyRollingRecompute` 逐折 hash 比对，不一致点名折与字段；旧折前缀（窗口 / 参数 / 快照身份）改动即 `ErrWFARollingPrefixChanged`，拒绝复用。
- **④ 约束与非目标**：不重算折叠与隔离带（`I-V27.P1/P2/P3`）；不做自动采用 / 晋级决策；不把合成夹具说成市场数据。
- **⑤ 验收**：`go test ./internal/analysis -run TestWFADiff -v`；产物 `reports/v2/E-V27-3/wfa.md`（本批分布 / CI + 窗口与结果分栏 + rolling 一致性）+ `metrics.json` + `mutation.log`；两道门禁 `TestV2Evidence`（analysis / repoguard）全绿。
- **⑥ 边界**：汇总是研究证据，采用与晋级仍由门禁记录裁决；CI 为正态近似，完成折很少时只作参考。

##### ANALYTICS-V2-W3-WFA-REPORT · 异步 WFA 报告出口 [P1] ✅ 2026-12-01

> 施工记录：`b1e5d3d`（`internal/analysis/wfa_report.go` + `internal/analysis/ports.go` + `internal/upstream/wfa_report.go` + `internal/httpapi/api.go` + `internal/analysis/ddl.go`；测试 `wfa_report_test.go`（analysis / httpapi / upstream））。外仓前置：core `POST /api/walkforward/metrics`（commit `e0f968e`，指标唯一口径）、编排 `PATCH /api/runs/parents/{id}/report`（commit `73092d2`，不可覆盖语义）。
>
> - **实测**：两窗完成的父作业 ⇒ 一份 `completed` 报告 + 坐标写回一次；同值重放 ⇒ 同一 `report_id`、`PutReport` 只 1 次、坐标两次同值；换输入 ⇒ 新 `report_id` + 写回 409 上抛，新报告仍在库里；invalid / failed / pending 窗逐条点名折号且**不调 core、不落报告**。
> - **渲染**：`report_hash` 走「结构体 canonical 再哈希」，用例模拟 JSONB 重排键序后仍得同值（直接哈希落库字节会假冲突）。

- **① 目标**：把 WFA 父作业的逐窗结果变成一份内容寻址报告，并把 `report_ref` / `report_hash` 写回编排父记录——父记录只存坐标，报告内容住本仓。
- **② 上下文**：本仓已有 `ResultReader`（core R1 读面）与 `SensitivityQueue`（X5b 父作业）；WFA 父作业的汇总此前只有本仓自己的逐折汇总（`wfa_summary.go`），**不是** core 的运行时口径。ADR-039 T1「报告出口单点化」要求指标口径只有一份。
- **③ 要求**：`POST /api/analysis/walkforward-report {parent_job_id}` 显式同步走完「读父记录 → 逐腿结果 → core 聚合 → 落 `analysis.reports`（`analysis_type='walkforward'`）→ `PATCH .../report`」。**不写任何指标算法**；父作业未终态 / 汇总缺窗 / 任窗 `pending`/`invalid`/`failed` 一律拒绝并点名折号；同值重放幂等、异值 409 `report_conflict`（不重试、不覆盖、不删新报告）。
- **④ 约束与非目标**：不轮询父作业、不挂父作业完成事件、不排后台任务；不重算折叠 / 窗口 / 隔离带（`I-V27.P1/P2/P3`）；不改编排的 `parent_jobs` 结构（只调它的 PATCH）。
- **⑤ 验收**：`go test ./internal/analysis -run "TestWalkForward|TestValidateWalkForward" -v`、`go test ./internal/upstream -run TestWalkForward -v`、`go test ./internal/httpapi -run TestWalkForward -v`；路由与策略表双向对拍（9 条）。
- **⑥ 边界**：报告是读面产物；采用 / 晋级裁决仍归门禁记录，本仓只出数与坐标。

>
> **口径变更（2026-12-01，覆盖 2026-11-30 的「不立项」结论）**：2026-11-30 曾按「动态选包 ADR 未立」把 Block Bootstrap 判为不立项（仅在启动动态路由时增加）。`tellurion-docs:docs/design/v2-0-implementation-design.md`（2026-12-01）把 `I-V14.*` 整体列入 **W4** 并落到本仓，且 `E-V14-1/E-V14-2` 写在 §3 验收矩阵里 ⇒ 本轮按 W4 施工单立项并交付，原「不立项」结论作废（不是被绕过）。消费者是 §3 的两个验收项与 `E-V14-3` 的复现性验收，不是「给未来留个接口」。

#### 2026-12-01 v2.0 W4 · analytics 侧施工单

> 来源：`tellurion-docs:docs/design/v2-0-implementation-design.md` §2.2 W4 与 §3 验收矩阵；本仓只做落在 analytics 的 I 点。
>
> 跨仓腿（本轮不在本仓做，报告与 `COVERAGE.d/w4-analytics-stress-study.md` 逐条标归属）：`I-V08.P1/P2/P3/P4/P6` → `tellurion:pkg/risk` / `tellurion-kit:statistics/process`；`I-V38.P1/P4/P5` → `tellurion:pkg/risk`，`I-V38.P2` → `tellurion-risk:internal/rule`，`I-V38.P6` → `tellurion-risk:internal/event`。`I-V14.P2` 原列外部腿，**2026-12-01 已在本仓落地**（GARCH/GJR 的 MLE 归本仓，kit 只出 GBM/OU 估计器，见下条）。`V-07` / `V-15` 整体仍挂起，未触碰。
>
> **关键路径（2026-12-01 主任补记；同日解除）**：`tellurion-kit:statistics/process`（`I-V06.P1/P2` 估计器与诊断）是 W4 关键路径，kit 已于 `v0.6.0` 发布（tag `2dcce78` → commit `512b431`），本仓同日升 pin 到 `v0.6.0` 并接上 `I-V14.P2`。`E-V06-1`（kit 侧）随该版收口；`E-V06-2`（真实数据校准报告）同日收口（`475be84`，独立 data 实例取数）。

##### ANALYTICS-V2-W4-STRESS · 压力与合成数据 [P1] ✅ 2026-12-01

> 施工记录：`072de0f`（`stress/{bootstrap,regime,scenarios,facts}.go` 四条 P 腿同一提交）；产物 `reports/v2/E-V14-{1,2}/`。外仓腿：`I-V14.P2` 已于 2026-12-01 在别条施工单落地（见下条），本条的范围不变。

- **① 目标**：给合成数据与压力检验一条可信的生成+检验链：块重抽样、regime 条件生成、版本化场景库、风格化事实检验，并能出「数千路径生存率」与「事实通过/不采用」的实测报告。
- **② 上下文**：本仓此前无 `internal/analysis/stress`；`montecarlo.go` 只有混洗/自助抽样摘要；设计 §1 V-14 要求 `stress/{bootstrap,regime,scenarios,facts}.go`，失败语义为「块长无效拒绝」「regime 缺失回退全样本并标记」「场景版本缺失拒绝」「事实未通过不采用」。
- **③ 要求**：`Bootstrap`（moving_block / stationary）块长、路径数、方法全部校验；`GenerateRegimeConditional` 按源 regime 时间轴抽取、标签不可用则回退并标 `Fallback` + 点名原因；`ScenarioLibrary` 四类场景 + 参数闭集；`EvaluateFacts` 五条事实逐条判、任一不过即 `adopted=false`；`EvaluateSurvival` 判「回撤 ≤ 20% 且期末 ≥ -30%」。
- **④ 约束与非目标**：不读上游、不写表、不进 HTTP；不实现 GARCH（`I-V14.P2` 依赖 kit 估计器，另行挂起）；不把夹具数据说成真实市场数据。
- **⑤ 验收**：`go test ./internal/analysis/stress -run 'TestBootstrap|TestScenarios|TestRegimeConditional|TestStylizedFacts|TestSurvival' -v`；产物 `reports/v2/E-V14-1/stylized-facts.md`、`reports/v2/E-V14-2/survival.md` + `metrics.json` + `mutation.log`（改坏/逐字节还原/复绿）。
- **⑥ 边界**：本仓只生成与检验；regime 标签归 core、估计器归 kit。

##### ANALYTICS-V2-W4-USAGE · 合成数据使用纪律 [P1] ✅ 2026-12-01

> 施工记录：`4606b35`（`montecarlo.go` + `report.go` + `service.go` 用途闸）；产物 `reports/v2/E-V14-3/`。

- **① 目标**：合成数据不得进参数选择 / 调优 / 晋级；报告体必须自证用途，且同一 `(run_id, n, seed)` 逐字节可复现。
- **② 上下文**：`montecarlo.go` 原无用途约束；报告体只有分布摘要，读报告的人无法判断这份数能不能拿去调参。
- **③ 要求**：请求加可选 `purpose`（缺省 `stress_only`）；`ValidateSyntheticUsage` 只放行 `stress_only`，其他用途 400 且不落报告；载荷加 `usage` / `usage_note` / `caliber`；`purpose` 不进 `params` 指纹。
- **④ 约束与非目标**：不新增错误码（复用 `invalid_params`，错误里点名传入值）；不改既有报告身份。
- **⑤ 验收**：`go test ./internal/analysis -run 'TestSyntheticUsage|TestSyntheticReproducibility' -v`；产物 `reports/v2/E-V14-3/{reproducibility.md,metrics.json,mutation.log}`（设计标 `[T]`，本仓按 `[R]` 登记）。
- **⑥ 边界**：用途纪律在本仓入口；参数选择链在 strategy / orchestration。

##### ANALYTICS-V2-W4-REGIME-STUDY · regime 研究增强 [P1] ✅ 2026-12-01

> 施工记录：`1c03105`（`regime_study.go`，与 `failure_regime_study.go` 同一提交）；产物 `reports/v2/E-V08-3/`。外仓腿：`I-V08.P1/P3/P4`（core）与 `I-V08.P2/P6`（kit）未覆盖，报告内标明。
>
> 缺陷修复（2026-12-01，连带 core DD-10）：core 修好 regime 趋势斜率反序后 `bull`/`bear` 首次可达，暴露出 OOS 路由对「未登记标签」的假设——`selected[label]` 对未登记标签返回空串，`PackReturns[pack][t]` 即成 `nil[t]` 越界 panic。已改为**显式失败**：入口校验与路由取键都点名缺失标签并给出可选集合（`(declared labels: …)`，字典序），**不回退默认包**（回退会把「参数包缺失」伪装成「用了别的口径」）。判据 `TestRegimeStudyUnknownLabelFails` / `TestRegimeOOSRoutingGuard`（直接绕入口打路由，防入口守卫把路由守卫遮住）/ 正控 `TestRegimeStudyThreeRegimes`（bull/bear/sideways 齐全必须正常出结果）。破坏验证（commit `ff0846b`）：还原旧的无检查取键 ⇒ `index out of range` panic 复现；改成回退基线包 ⇒ 测试红并暴露 `available=true, improved=true` 的假结论；`declaredLabelSet` 返回空 ⇒ 两条错误信息判据红。

- **① 目标**：给出 regime 的稳定性诊断与 OOS 增量记录，无增益时明确保留规则基线而不是「IS 好看就上」。
- **② 上下文**：core 的 `pkg/risk/regime_filter.go`、`TestRegimeRouting` 均未交付；本仓只能做消费侧研究，标签由调用方注入。
- **③ 要求**：逐 regime 出样本量与 IS/OOS Sharpe、超阈值标不稳定；**只用 IS 选包**，OOS 段按 regime 路由，与基线包比 ΔSharpe 并给 bootstrap 区间；OOS 不足 / 区间下界未过 0 ⇒ `keep_rules` 并记录增量。
- **④ 约束与非目标**：不 import core；不实现滤波与路由；不改 core 的准入。
- **⑤ 验收**：`go test ./internal/analysis -run 'TestRegimeStudy' -v`（含 adopted 与 keep_rules 两份夹具）；产物 `reports/v2/E-V08-3/{regime-study.md,metrics.json,mutation.log}`。
- **⑥ 边界**：本仓出研究结论；决策与路由归 core。

##### ANALYTICS-V2-W4-FAILURE-STUDY · 必亏环境 OOS 研究 [P1] ✅ 2026-12-01

> 施工记录：`1c03105`（`failure_regime_study.go` 逐期混淆矩阵）；本轮补**段级判定**（`FailureEpisode`：失败段在 OOS 内是否被识别 / 识别时点与滞后 / 特征不可得点名），产物 `reports/v2/E-V38-1/` 重录。外仓腿已交付：`I-V38.P1`（core `TestFailureFeatures`）、`I-V38.P2`（risk `failure_regime.go` + `TestFailureRegimeRule`）、`I-V38.P4/P5`（core `TestRegimeConfirmation` / `TestDormancyShadow`）、`I-V38.P6`（risk `TestRegimeAudit`）；本仓仍只用合成夹具，不声称真实行情。

- **① 目标**：在 OOS 段给必亏识别的误报 / 漏报数字，并回答「特征在 OOS 里有没有把每一段失败环境认出来」，无 OOS 或零触发一律不采用。
- **② 上下文**：外仓腿已于 2026-12-01 交付（core 五种特征与滞后确认/影子记录、risk 阈值登记与审计）；本仓拿到的是「版本化规则 + 逐期特征 + 实现收益」。
- **③ 要求**：规则集必须带版本（阈值未登记不允许参与研究）；OOS 段出 TP/FP/FN/TN、误报率、漏报率；特征缺失计 `undetermined` 而非塞进 FP/FN；**另出段级判定**：候选窗 = [max(段起点, OOS 起点), 段终点]，识别时点 = 首次「全部规则成立且特征齐全」，未识别要点名首期不满足的规则项，特征不可得的段标「无法判定」；无 OOS / 零触发 / 误报漏报超 25% ⇒ `refused` 并点名原因。
- **④ 约束与非目标**：不 import 其他仓；不实现特征、滞后确认与审计。
- **⑤ 验收**：`go test ./internal/analysis -run 'TestFailureRegimeStudy|TestFailureRegimeStudyEpisodes' -v`（精准 / 阈值过低 / 无 OOS / 特征缺失四种夹具）；产物 `reports/v2/E-V38-1/{failure-regime.md,metrics.json,mutation.log}`。
- **⑥ 边界**：本仓出识别质量证据；规则登记与审计归 risk，特征与影子记录归 core。

##### ANALYTICS-V2-W4-GARCH · GARCH/GJR 条件生成 [P1] ✅ 2026-12-01

> 施工记录：`c684fec`（`stress/garch.go` 的 MLE + 生成 + `EvaluateGARCHFacts` 接线；`garch_test.go` / `garch_internal_test.go`；`go.mod` 升 kit `v0.6.0`）+ `reports/v2/E-V14-1/stylized-facts.md` 新增 GARCH/GJR 两行与 `metrics.json` 重录 + `mutation.log` 追加三条破坏验证。前提解除：`tellurion-kit` `v0.6.0`（tag `2dcce78` → commit `512b431`）已发布 `statistics/process`。

- **① 目标**：`stress/garch.go` 提供 GARCH(1,1)/GJR 拟合与条件波动路径生成，参与风格化事实检验。
- **② 上下文**：设计 §2.1 的 DAG 显式写 `I-V06.P1 → I-V14.P2`（估计器库先于 GARCH 消费）；kit `statistics/process` 只出 GBM/OU 闭式估计、**明确不含 GARCH 与通用迭代优化器**（kit `KIT-V2-W4-PROCESS-ESTIMATOR` ④ 写明 GARCH 归本仓），所以 GARCH 的 MLE 落本仓，GBM/OU 口径一律取自 kit。
- **③ 要求**：`FitGARCH(prices, dt, spec)` 用高斯 MLE 拟合 `garch11` / `gjr`；收益 `statistics.LogReturns`、均值 `statistics.Mean`、无条件基线 `process.FitGBM` + `Diagnose()` 全部来自 kit；`GenerateGARCH` 按拟合参数生成条件波动路径（同 seed 逐位复现）；`EvaluateGARCHFacts` 接 `EvaluateFacts` 并在此对齐期数。
- **④ 约束与非目标**：**不得**在本仓另写 GBM/OU 估计器替代；不收敛 / 无效域 / 持续性 ≥0.9999 / 样本 <100 期一律 `IncompleteError`（不可评估）且**不返回参数**，不许给「看着合理」的 ω/α/β；不改 kit、不动 core 消费点。
- **⑤ 验收**：`go test ./internal/analysis/stress -run 'TestGARCH' -v` 7 条全绿（参数恢复 / GJR 杠杆项与跨模型似然比较 / 不收敛 / 平稳性闸门 / 非法入参 / 同 seed 复现 / 事实接线）；事实报告出现 GARCH 与 GJR 两行；包覆盖 95.3%、`garch.go` 语句 97.4%。
- **⑥ 边界**：GBM/OU 估计器归 `tellurion-kit:statistics/process`；GARCH/GJR 的 MLE 与生成归本仓；regime 标签归 core。
- **实测**：GARCH(1,1) 在 4000 期已知参数序列上恢复 α 0.09 / β 0.88（容差 0.06）、持续性 0.97（容差 0.05）；GJR 在有杠杆项的序列上 γ>0 且似然高于对称 GARCH；E-V14-1 夹具上两模型 γ 都落到 0（夹具无杠杆效应，GJR 退化为对称），且都**未通过 `fat_tails`**——高斯新息不产生跳空厚尾，源夹具超额峰度 2.64 来自周期性跳空 ⇒ 如实判「不采用」，GARCH 路径只用于替代条件波动结构（`volatility_clustering` 通过）。
- **破坏验证**：临时目录副本中删「不收敛即返回错误」分支 ⇒ `TestGARCHNotConverged` 红；把平稳性闸门改成恒过 ⇒ `TestGARCHStationarityGate` 红；将均值项改为自算 `sum/n` 而非 kit `statistics.Mean` ⇒ `TestGARCHRecovery` 的 kit 对拍红；逐字节还原后全绿。

##### ANALYTICS-V2-W4-CALIBRATION · 真实数据校准报告 [P1] ✅ 2026-12-01

> 施工记录：`475be84`（`internal/analysis/process_calibration.go` + `internal/upstream/calibration.go` + 两份单测 + 证据用例 + 夹具 `internal/analysis/testdata/calibration/9f5330…/` + `reports/v2/E-V06-2/{calibration.md,metrics.json,mutation.log}`）。取数用**当前源码**的独立 data 实例（`tellurion-data` `aab2361`，本机编译，端口 18081、独立库 `tellurion_calib_e_v06_2`），未使用 `tellurion-next` 栈的 2026-11-30 旧镜像（其 `/identity` 为 404）。
> - **实测**：6 只票 / 2904 行 / PIT 0 违例；GBM 6 组参数（诊断可用 1）、OU 6 组（诊断可用 5）；Hawkes / HMM 未交付 ⇒ 报告标「未覆盖」。身份：`dataset_snapshot_hash=9f5330…`、`data_version=1d:2025-12-31+n=5814#c=5d6a8ba14da5112f`、`as_of=2026-12-01T00:00:00Z`、`resolved_at=2026-12-01T02:49:41Z`；复用 key = `dataset_snapshot_hash`，跨重启走 export（`export_id=9e674f02fab7cd11`）。
> - **破坏验证**：临时副本三条（身份 404 闸门 / 缺 symbol 补零 / 逐行 PIT 闸门）逐条红；逐字节还原后 SHA256 与基线一致、复绿；见 `reports/v2/E-V06-2/mutation.log`。

- **① 目标**：`internal/analysis/process_calibration.go` + `reports/v2/E-V06-2/calibration.md`，在真实数据上校准 GBM / OU / Hawkes / HMM。
- **② 上下文**：设计 §1 V-06 要求这份报告落本仓，但它校准的对象是 `I-V06.P1/P2` 的估计器与诊断输出；kit 侧已于 `v0.6.0` 交付（GBM/OU + 诊断，Hawkes/HMM 仍未交付），**估计器这一半前提已解除**。真实数据供给仍缺：本仓没有任何面向校准的行情入口（唯一读面 `internal/upstream.BenchmarkReader` 是为 benchmark 比较设计的 `code/basis/window` 语义），且真实行情快照入库属数据治理决策，不是本仓能单方面拍板的。
- **③ 要求**：重开后按 kit 口径（`process.FitGBM` / `process.FitOU` + `Diagnose`）校准并出报告，报告头带 caliber、数据集 hash、`data_version`、`as_of` 与取数时点；Hawkes / HMM 未交付的腿在报告里显式标「未覆盖」，不得用别的模型顶替。
- **④ 约束与非目标**：不伪造校准数字、不自建估计器、不在本仓抓数或落真实行情快照。
- **⑤ 验收**：重开后 `-run 'TestProcessCalibration'` + `reports/v2/E-V06-2/calibration.md`；产物随附数据集身份（hash + data_version），无身份不得声称校准过。
- **⑥ 边界**：估计器归 kit，数据归 data；本仓只做校准报告与判定。
- **重开条件（2026-12-01 收窄）**：① kit 估计器口径 —— **已满足**（`v0.6.0`）；② 真实数据供给 —— **未满足**，需先有「校准用行情入口 + 快照落库口径」的立项：本机实测 data 服务可解析真实数据集（`dataset_hash=b6622413…`、`data_version=1d:2026-11-13+n=6355816#c=83443035e3106a2a`），但把该快照引入本仓（含许可与留存口径）需数据侧授权，故维持挂起，不提前伪造校准数字。
- **2026-12-01 收口补记**：条件②由 data `aab2361`（`/datasets/{hash}/identity` + `/export`）解除；本仓按设计 V-06 口径接入（每行 `visible_at <= as_of`、`pit_eligible=true`、缺 symbol 不补零、复用 key = `dataset_snapshot_hash`），`BenchmarkReader` 仍只作 benchmark 语义，未冒充收益序列。


#### 2026-11-13 五角审查 · 档 4 / 档 5（已收口）

> `ANALYTICS-CI-GATES` 与 `AN-SERVICE-PROBE-NAME` 均已 ✅（2026-11-13），原文与施工记录在归档「2026-11-13 收口」节，索引见归档顶部检索表。

## 二、V3.0 M3 施工单（2026-12-08，已授权）

> 来源：`tellurion-docs:docs/design/v3-0-m3-implementation-design.md` §4 / §7 / §9（T4 / T9 / T14）；用户 2026-12-08 授权 M3。三单均只做**内容寻址只读报告**：零 DDL、零写回、不重算 core 指标（ADR-048）。报告模式沿用 M2 T6a `internal/analysis/batch_event_diff_report.go` 的 `report_ref + report_hash`。

### ANA-V3-M3A-DIFF-REPORT · 双跑差异报告（四类归因）[P0] ✅ 2026-12-08（`a6cda58`）

- **① 目标**：新增 `internal/analysis/dual_run_diff_report.go`：消费双跑日账 / 差异结论，产出内容寻址只读报告；未归因落 `inconclusive`，不得标 `consistent`（设计 §4.1、§9.1 T4）。
- **② 上下文**：差异结论与容差形状来自 `CT-V3-M3-DUALRUN-SHAPES`（消费时升 contracts pin）；归因四类（cost/timing/constraint/approximation）沿用 M1 词表；持久化 / 回读模式照抄 `batch_event_diff_report.go`。
- **③ 要求**：① 报告含 `report_ref` + `report_hash`（同输入两次逐字相等）；② 四类归因逐项可复核；无归因的差异一律 `inconclusive`；③ 只读端点供 orchestration / core 引用；④ 零 DDL、零写回。
- **④ 约束与非目标**：不重算指标、不判定状态迁移、不改 core 报告面；不建第二套归因词表。
- **⑤ 验收**：`go build ./...` / `go vet ./...` / `gofmt -l .` 空 / `go test ./... -count=1 -p 1` 全绿；同输入两次 hash 相等；无归因 `inconclusive`。破坏验证 2 条（无归因标 consistent / 报告 hash 不稳）。
- **⑥ 边界**：报告在本仓；控制面归 orchestration；执行与对比归 core；形状归 contracts。
- **收口（2026-12-08，`a6cda58`）**：`internal/analysis/dual_run_diff_report.go` + 两端点（`POST /api/analysis/dual-run-diff`、`GET …/dual-run-diff-report?report_ref=`）；pin `v0.29.0`；两条破坏验证（无归因标 consistent / hash 掺时间戳）真红真还原。**已知缺口**：`analysis.reports.analysis_type` 的 DDL CHECK 未扩 `dual_run_diff`（零 DDL 约束），已登记 `docs/db-schema.md`，需独立 DDL 单。

### ANA-V3-M3B-FIVE-DIM-REPORT · 五维 TCA / 漂移 / 归因报告 [P1] ✅ 2026-12-08（`1387ce5`）

- **① 目标**：新增 `internal/analysis/actual_vs_expected_report.go`，把 core 的五维快照做成内容寻址只读报告，复用既有 TCA / 归因实现（设计 §4.2、§9.2 T9）。
- **② 上下文**：五维形状来自 `CT-V3-M3-MONITOR-SHAPES`；既有实现 `internal/analysis/tca.go`、`attribution.go`；core 计算（`CORE-V3-M3B-ACTUAL-EXPECTED`）不算第二遍。
- **③ 要求**：① 五维逐项渲染 `present / absent / unavailable`，`unavailable` 不得折算 0；② 复用 `tca.go` / `attribution.go`，不另写指标；③ `report_ref + report_hash` 可复算；④ 只读、零 DDL、零写回。
- **④ 约束与非目标**：不重算 core 指标；不把缺输入写成一致；不新增第二套漂移口径。
- **⑤ 验收**：同输入 hash 相等；无归因 `inconclusive`；`go test ./internal/analysis/... -count=1` 绿。破坏验证 2 条（重复实现指标 / 报告不可复算）。
- **⑥ 边界**：报告在本仓；计算归 core；调度入账归 orchestration。
- **收口（2026-12-08，`1387ce5`）**：`internal/analysis/actual_vs_expected_report.go` + 领域用例 + 两端点（`POST /api/analysis/actual-vs-expected`、`GET …/actual-vs-expected-report?report_ref=`）+ wire 用例；pin `v0.29.0` → `v0.30.0`（新增 `monitor` 窄例外，守卫白名单同步）。坐标：`report_ref = analysis://actual-vs-expected-reports/<report_id>`、`report_hash` = 报告体 canonical sha256（既有 `hashJSON`）；落既有 `analysis.reports`（`analysis_type=actual_vs_expected`），端点面 17 → 19 条。两条破坏验证（无归因标 consistent / hash 掺计算时刻）在独立 worktree 真红、逐字节还原后复绿。**已知缺口**：`analysis.reports.analysis_type` 的 DDL CHECK 未扩 `actual_vs_expected`（零 DDL 约束），已登记 `docs/db-schema.md`，需独立 DDL 单（与 M3a `dual_run_diff` 同一笔）。
  - **实施选择（设计节号 → 落地）**：§4.2 五维 → 直接用契约 `monitor.ActualVsExpected`，逐条 `Validate`（伪造 / 形状错拒，不纠正）；§5 canonical → 报告体存规范化后的快照原文（周期升序、维度内指标按 name 升序），保证同内容不产生第二个 `report_hash`；§6 三态 → 窗口 `coverage` 走 fail-closed 合并（任一 `unavailable` ⇒ `unavailable`），顶层结论复用双跑四值词表（`dualrun.Conclusion`），不新造第三套。TCA 复用 `BuildTCAReport`（`tca.go`）；漂移 / 归因本仓无实现 ⇒ 只收可寻址证据（`report_ref + report_hash`）与四类闭集（`dualrun.Attribution`）+ 既有 `AttributionPayload` 透传；缺输入一律 `unavailable` 带 reason、不带数值。
  - **未做 / 未验证**：未接 orchestration 的 `run_evidence`（T10）；真库腿未跑（本机无 `TEST_DATABASE_DSN`，`analysis.reports` 的 PG 落行未实测）；`-race` 未跑；报告消费方（bundle / 读面）未接。

### ANA-V3-M3C-REVALIDATION-REPORT · 再验证证据报告 [P1] ✅ 2026-12-08

- **① 目标**：新增再验证触发证据的内容寻址只读报告，供 strategy 生命周期与 orchestration 评估器引用（设计 §4.3、§9.3 T14）。
- **② 上下文**：触发形状来自 `CT-V3-M3-LIFECYCLE-SHAPES`；触发事件由 `ORCH-V3-M3C-REVALIDATION` 产出；本仓只做报告，不做裁决。
- **③ 要求**：① 报告逐条列触发类型 / `state` / `source_ref` / `observed_at`，`unavailable` 原样保留；② `report_ref + report_hash` 可复算，结论不得被报告改写；③ 只读、零 DDL、零写回。
- **④ 约束与非目标**：不判定是否退役、不自动迁移、不写 `strategy.*`。
- **⑤ 验收**：同输入 hash 相等；报告可被 lifecycle / orchestration 引用；`go test ./internal/analysis/... -count=1` 绿。破坏验证 2 条（报告不可复算 / 结论被改写）。
- **⑥ 边界**：报告在本仓；触发评估归 orchestration；状态迁移归 strategy。
- **收口（2026-12-08，`7a15ee3`）**：`internal/analysis/revalidation_report.go` + 领域用例 + 两端点（`POST /api/analysis/revalidation`、`GET …/revalidation-report?report_ref=`）+ wire 用例；pin `v0.30.0` → `v0.31.0`（新增 `lifecycle` 窄例外，守卫白名单同步）。坐标：`report_ref = analysis://revalidation-reports/<report_id>`、`report_hash` = 报告体 canonical sha256（既有 `hashJSON`）；落既有 `analysis.reports`（`analysis_type=revalidation_trigger`），端点面 19 → 21 条。规范化 `(observed_at 升序, 八类冻结顺序, trigger_id 升序)`；`unavailable` 逐字段原样保留、不折算 `not_fired`、报告不派生退役结论。两条破坏验证（`unavailable` 折成 `not_fired` / 报告体删掉 `triggers`）在独立 worktree 真红、逐字节还原后复绿。**已知缺口**：`analysis.reports.analysis_type` 的 DDL CHECK 未扩 `revalidation_trigger`（零 DDL 约束，与 M3a `dual_run_diff` / M3b `actual_vs_expected` 同一笔），已登记 `docs/db-schema.md` §1，需独立 DDL 单；真库落行未验证（本机无 `ANALYTICS_TEST_DSN`）。
  - **未做 / 未验证**：未接 orchestration 的 `run_evidence`（`kind=revalidation_trigger` 的入账在 orchestration T13）；真库腿未跑；`-race` 未跑；lifecycle / orchestration 消费 `report_ref + report_hash` 的联调未做。

#### ANA-V3-M3-P0B-ANALYSIS-TYPE-CHECK · `analysis_type` CHECK 词表补全 [P0] ✅ 2026-12-08

- **① 目标**：把 `analysis.reports.reports_analysis_type_check` 从 7 值补到与 `internal/analysis/model.go` 的 13 个 `AnalysisType` 常量同源，使 M2 / M3 六类报告能在真库落行。
- **② 上下文**：M3 收口报告（`tellurion-docs:docs/reviews/2026-12-08/v3-m3-result.md` §7 / §9 #4）指出 CHECK 只含 7 个旧值；另核对发现 M2 的 `batch_event_diff` / `investment_validation` / `technical_validation` 同样未收录。DDL 唯一真相在 `internal/analysis/ddl.go` 的 `migrationStatements`。
- **③ 要求**：迁移只前滚——不改上方已有 `ADD CONSTRAINT`，末尾追加一对 `DROP CONSTRAINT IF EXISTS` + `ADD CONSTRAINT ... CHECK` 覆盖 13 值。
- **④ 约束与非目标**：不改 `model.go` 词表；不动 M3a/b/c 报告实现；不新增表。
- **⑤ 验收**：`TestAnalysisTypeCheckCoversModelConstants`（进程内）绿；有 `ANALYTICS_TEST_DSN` 时 `TestPGAcceptsAllAnalysisTypes` 逐类落行绿；破坏验证（删 CHECK 中一个值）真红、还原后复绿；`go build/vet/gofmt` 干净。
- **⑥ 边界**：只改 analytics DDL + 测试 + `docs/db-schema.md` §4。
- **收口（2026-12-08）**：`internal/analysis/ddl.go` 末尾追加覆盖 13 值的 `reports_analysis_type_check`；新增 `internal/analysis/analysis_type_ddl_test.go`（进程内词表护栏 + 真库逐类落行腿）；`docs/db-schema.md` §4 同步。破坏验证已做（删 `revalidation_trigger` → `TestAnalysisTypeCheckCoversModelConstants` 红 → 还原复绿）。**真库腿本轮未跑**：无 `ANALYTICS_TEST_DSN`，`TestPGAcceptsAllAnalysisTypes` 按设计 SKIP，未计入通过；有 DSN 时按该用例逐类落行。

### ANA-V3-M4-INCREMENT-REPORT · 扣费后增量 / 漂移 / 归因内容寻址报告 [P1] ✅ 2026-12-08

- **① 目标**：新增 `internal/analysis/model_evaluation_report.go`，把「相对基线的扣费后净增量 + core 的漂移坐标 + 归因覆盖」落成内容寻址只读报告，并把 `analysis_type` CHECK 扩到含 `model_evaluation`（设计 `tellurion-docs:docs/design/v3-0-m4-implementation-design.md` §2.1 / §5.4 / §7 / §9 / §10 T5 / §11 出口 1 与出口 3，裁决 D-3）。
- **② 上下文**：契约 `github.com/ruoxizhnya/tellurion-contracts@v0.32.0` 的 `model` 包（`ModelEvaluation` 四值裁决 / `OOSMetric` / 表示层 `content_hash`）；既有内容寻址实现 `tca.go` / `attribution.go` / `batch_event_diff_report.go` / `actual_vs_expected_report.go` / `revalidation_report.go`；DDL 唯一真相 `internal/analysis/ddl.go` 的 `migrationStatements`。
- **③ 要求**：① 扣费后净增量由本仓算（`(model.total_return − baseline.total_return) − cost_bps/10000`），两侧指标只渲染、漂移只承载 core 的 `report_ref + report_hash`；② 无归因 ⇒ `inconclusive`（不得 `passed`）；两侧指标读不到 ⇒ `unavailable` 且不带数值；③ `report_ref + report_hash` 可复算、同输入两次相同；④ `analysis_type` CHECK 扩到 14 值。
- **④ 约束与非目标**：不重算 core 基线 / 实际指标（ADR-048）；不建第二套漂移 / 归因实现；不新增表、不写回上游；不裁决是否晋级（晋级入账归 orchestration T3）。
- **⑤ 验收**：同输入 hash 相等；无归因 `inconclusive` 不得 `passed`；报告可被 T3/T2 按 ref 引用；CHECK 含 `model_evaluation`；破坏验证 2 条（无归因标 `passed` / 同输入 hash 不稳定）；`go build/vet/gofmt` 干净。
- **⑥ 边界**：报告在本仓；指标计算归 core；评估入账归 orchestration；制品版本归 strategy。
- **收口（2026-12-08）**：`internal/analysis/model_evaluation_report.go`（`BuildModelEvaluationReport` + `Service.ModelEvaluationReport` / `GetModelEvaluationReport` + `ModelEvaluationReportHash{,FromBody}` + `ModelEvaluationReportIDFromRef`）+ 领域用例 7 条 + 两端点（`POST /api/analysis/model-evaluation`、`GET …/model-evaluation-report?report_ref=`）+ wire 用例 3 条；pin `v0.31.0` → `v0.32.0`（新增 `model` 窄例外，守卫白名单与 `api-schema.md` §6.4.1 同步）；`analysis_type` CHECK 经一对 `DROP + ADD` 扩到 14 值（`ddl.go` 末尾，本单唯一 DDL 变更），端点面 21 → 23 条。
  - **坐标与落库**：`report_ref = analysis://model-evaluation-reports/<report_id>`，`report_hash` = 报告体 canonical sha256（既有 `hashJSON`）；`run_id = definition_hash`；落既有 `analysis.reports`（`analysis_type=model_evaluation`）。
  - **裁决派生（fail-closed 优先级）**：两侧指标读不到 ⇒ `unavailable`（清空数值与 OOS 指标）→ 缺成本口径 ⇒ `inconclusive` → 缺归因覆盖 ⇒ `inconclusive` → 缺 OOS 指标 ⇒ `inconclusive` → `net > 0` ⇒ `passed` → 否则 `failed`。增量按契约 canonical 量化到 ≤6 位小数（`quantizeIncrement`），裁决与报告 / 指纹看到的是同一个数。
  - **未做 / 未验证**：未接 orchestration 的 `run_evidence(kind=model_evaluation)` 入账（T3）；未接 strategy T2 的制品版本引用；`-race` **已补跑**（2026-12-08 收口轮：本仓 `go test ./... -race -count=1 -p 1` 全绿）；**真库全量腿在非空库上红**的既有缺陷已在下方 `ANA-MIGRATION-REPLAY-ORDER` 修复（修后非空库重放绿，本轮实测）；真库落行已在空库与**含 14 类行的非空库**上实测通过（`TestPGAcceptsAllAnalysisTypes`）。

### ANA-MIGRATION-REPLAY-ORDER · DDL 链回放顺序缺陷（中间快照 CHECK 会拒）[P1] ✅ 2026-12-08（M4 全面收口轮）

- **① 目标**：让 `PG.Migrate` 在**非空库**上也能重放成功（此前只有空库首次迁移可过）。
- **② 上下文**：`internal/analysis/ddl.go` 的 `migrationStatements` 无版本表、每次启动全量重放；历史上的 CHECK 扩值是「DROP + ADD（当时的全词表）」快照。M4 T5 施工时实测：库里已有新类型行后，重放到 M3 P0-B 的「七值 ADD」即 `check constraint ... is violated by some row`（复现：`analysis: migration 13` · SQLSTATE 23514）。
- **③ 要求**：中间快照语句改为 `ADD CONSTRAINT … NOT VALID`（由末条 `VALIDATE CONSTRAINT` 收敛）。
- **④ 约束与非目标**：不改 `model.go` 词表与报告实现；不动既有约束名；最终约束形状（14 值 + 已校验）不变。
- **⑤ 验收**：在含全部 14 类报告行的库上 `PG.Migrate` 连跑两次绿；`TestPGMigrateIdempotent` / `TestG2MigrationReplayIsStable` 在**非空库**上绿；破坏验证（把末条 `VALIDATE` 删掉）真红。
- **⑥ 边界**：只改 `ddl.go` 的 CHECK 段落 + 对应真库用例 + `docs/db-schema.md` §1 / §4。
- **收口记录（2026-12-08）**：三条 `analysis_type` 快照（7 / 13 / 14 值）统一加 ` NOT VALID`，链尾新增
  `ALTER TABLE analysis.reports VALIDATE CONSTRAINT reports_analysis_type_check`。隔离库 `tellurion_analytics_m4_replay`
  （先由 `TestPGAcceptsAllAnalysisTypes` 落满 14 类行）上：修前 `TestPGMigrateIdempotent` **红**（`migration 13 … violated by some row`），
  修后 `TestPGMigrateIdempotent` / `TestG2MigrationReplayIsStable` / `TestPGAcceptsAllAnalysisTypes` / `TestAnalysisTypeCheckCoversModelConstants` 全绿；
  `TestG2MigrationReplayIsStable` 报 `replayed 19 migration statements; fingerprint stable`。
  新增护栏 **`TestPGAnalysisTypeCheckIsValidated`**（查 `pg_constraint.convalidated`）——重放指纹只看行数 / 索引 / 列，
  看不见「约束是否验证过」，删掉末尾 `VALIDATE` 时**只有这一条会红**；破坏验证在隔离 worktree 里做（删 `VALIDATE` ⇒
  `TestPGAnalysisTypeCheckIsValidated` FAIL、exit 1；还原后 sha256 `d504c8bf…a3ec7` 与改坏前逐字节一致，复跑 exit 0）。
- **重开条件**：下一次动 `analysis_type` 词表时，仍需保留末尾 `VALIDATE`（否则约束会停在 NOT VALID）。

## 三、跨仓指针（不在本仓，勿双写）

| 事项 | 去哪 |
|---|---|
| core 侧指标/报告实现（保留冻结）与退役结论 | `tellurion:docs/TASKS.md` |
| 编排侧调用与 token | `tellurion-orchestration:docs/TASKS.md` |

## 维护本文件

- **新增单**：写全六字段；六字段里必须显式引用**冻结契约的路径与节号**（契约仓的包路径、设计文档的节号），不许写"参考相关实现"。
- **派工前先证伪前提**：读码核对工单写的前提；不符就停下回报 + 给拆法，不硬做、不扩范围。
- **跨仓引用写 `repo:path`**（如 `tellurion:docs/TASKS.md`），不做可点击相对链接。
- **顺序纪律**：同一波次内撞同一批文件的单按单号串行，一单一 commit。
