---
status: active
last-verified: 2026-12-06
verified-by: 2026-12-06 V3.0 M0-01（按设计 `f435309` 复核）：新增 §10.5「LabelSpec owner 纵切」（不可变版本表 + canonical/hash 排除服务端字段 + 引用三分型 + 三条内部端点 + 门禁与边界）；此前：2026-12-04 I-V40.P4 / E-V40-2：新增 §10.4「技能诊断产物 `SkillReport` v1」（schema id / 版本、字段、fail-closed 判据、门禁与边界），`E-V40-2` 的 schema 腿由「⏸」改为已落；此前：2026-12-01 ANALYTICS-V2-W3-WFA-SUMMARY：§10.1 增 `I-V27.P5/P6` 行（OOS 分布 / CI / 参数漂移 / 失效折；两次 WFA 差异分「窗口变了 / 结果变了」；rolling 追加与全量重算逐折 hash 比对），`E-V27-3` 产物 `reports/v2/E-V27-3/`；此前：2026-12-01 ANALYTICS-V2-W3-WFA-RECORD：§10.1 增 `I-V27.P4` 逐折记录行（请求 / 回执 / 逐折记录 / 汇总四层比对与折 hash；`E-V27-2` 产物 `reports/v2/E-V27-2/`）；此前：2026-12-01 ANALYTICS-V2-W3：§10.1 记录 W3 analytics 侧落地现状（TCA / 参数高原与 PBO / 影子增量 / 切片归因 / 边际贡献的内部能力、caliber id、`reports/v2/` 证据与两套 `TestV2Evidence` 门禁、外仓腿归属）；此前：2026-11-30 ANALYTICS-V2-P1C-ROLLING-CORRELATION：§9.4 correlation 行补滚动判定入参 / 响应 / 错误码与口径，§9.6 增滚动口径版本策略；此前：2026-11-30 文档复核（新增 v2 目标指针 / 目标增量节与本次治理修复；仅文档复核，未重验代码现状）；此前：主任裁决 A（ADR-0005）：定位独立只读分析服务/参考实现，core 指标实现不迁移；此前 H6（R2 owner 落本仓（§9.7 R2 + §5 依赖方向）；`service` 服务间角色入策略表，ADR-0004）
---

# 架构 — tellurion-analytics

## 1. 定位

分析服务：基准 / 归因 / 敏感性 / 蒙特卡洛。**纯函数、只读上游**（不写别人的表，只写自己的 `analysis.*`）。

它出仓的理由不是"计算重"（core 也能算），而是这些分析**互相独立、可并行、结果可缓存**，且天然是"给报告用的"，不进入决策热路径。

**定位裁决（2026-11-10，[ADR-0005](adr/0005-独立只读参考实现-core不迁移.md)）**：本仓是**独立只读分析服务 / 参考实现**，不承担 core 迁移目标。**权威关系与收敛条件**由跨仓 [ADR-039](https://github.com/ruoxizhnya/tellurion-docs/blob/main/docs/adr/adr-039-metric-authority-and-dual-implementation.md) 钉死：core 的 `pkg/backtest/metrics` 是运行时权威，本仓只读参考；三条可判定收敛触发见该 ADR §3 D4；其中 T2「漂移超限」已由 `internal/analysis/metrics_drift_test.go` + `testdata/core-run-metrics.golden.json` 落地为常规 `go test` 腿（当前 fixture 为 `kind=synthetic_nav`，真实 run artifact 腿见 `ANALYTICS-METRIC-DRIFT` 归档的重开条件）。core `pkg/backtest/metrics` / `reporting` 保留并冻结（`SVC-CORE-AN-RETIRE`），`SVC-AN-G3` 关闭，K7（`analysis.benchmarks` 生产写者为 0）挂起。若未来产品需要统一分析 API，须新立 ADR + 任务单，不得直接解冻已删/冻结路径。

## 2. 分层

```
上游只读输入（结果 / 基准 / 因子值）
        ↓
   计算层（纯函数 + 显式 seed）
        ├── 同步：metrics · benchmark · attribution · correlation
        └── 异步：sensitivity · montecarlo（job）
        ↓
   analysis.reports / _benchmarks / _sensitivity_runs / _mc_runs / _attribution
```

## 3. 组件职责

| 组件 | 职责 | 不做 |
|---|---|---|
| 指标 | 绩效指标（补齐收益类） | 不改上游已算的值 |
| 基准 | 超额 / IR / 跟踪误差 | 不抓行情 |
| 归因 | Brinson / 因子归因 | 不做因子研究 |
| 敏感性 / 蒙特卡洛 | 网格与分布（异步、seed 显式） | 不读系统时钟做随机 |

## 4. 三份契约（功能的边界就在这三份文件里）

| 维度 | 文件 | 回答什么问题 |
|---|---|---|
| 数据形状 | [`db-schema.md`](db-schema.md) | 本仓拥有哪些表？谁能写？ |
| 接口形状 | [`api-schema.md`](api-schema.md) | 对外暴露什么？错误码与幂等怎么做？ |
| 流向与顺序 | [`dataflow.md`](dataflow.md) | 数据怎么流？哪里 fail-closed？ |

## 5. 依赖方向

```
kit（鉴权机制）+ pgx（PG 驱动）
        ↑
tellurion-analytics ──(只读)──► core / run（结果）
        └──(只读)──► tellurion-data（基准、因子值）
```

**今日实况（2026-11-11 校准）**：`go.mod` 的直接依赖两条——`github.com/jackc/pgx/v5 v5.11.0`（PG Store 与迁移执行）与 `github.com/ruoxizhnya/tellurion-kit v0.2.0`（鉴权机制；2026-10-25 W3 接入时是 `v0.1.1`，同日随 kit `KT-11` 升到 `v0.1.4`，2026-11-10 随 `KT-13` 升到 `v0.2.0`——`v0.1.1` 会把裁-17 的 `sub=service:<repo>` 非数字 subject 判 401，服务间调用读不到本仓策略表）；**内部仓只有 kit 这一条**。**本仓不依赖 `tellurion-contracts`**：R1 / R2 的 DTO owner 已裁 = **本仓**（裁决 ③，2026-10-25 主任口径），本地形状冻结在 `internal/analysis/model.go`（§9.8），触发迁移的条件写死为「core 或 orchestration 出现 import analytics DTO 的 Go 代码」（HTTP 交互不算）——成文见 `api-schema.md` §6.4。

⇒ 依赖方向图里**没有 contracts 那一层**：DTO 只在本仓出现，不向其他仓输出；将来真迁（触发条件命中）时按 contracts ADR-0001 ① 迁，端口方法集与校验语义不变。守卫 `TestUpstreamContractOwnerStaysLocal` 钉住「本仓源码零 contracts import」。

## 6. 关键决策

- [`adr/0001-纯函数只读.md`](adr/0001-纯函数只读.md)
- [`adr/0002-报告不可变由PG触发器兜底.md`](adr/0002-报告不可变由PG触发器兜底.md)
- [`adr/0003-鉴权接入-kit适配与本仓策略表.md`](adr/0003-鉴权接入-kit适配与本仓策略表.md)
- [`adr/0004-service角色在本仓全表开放.md`](adr/0004-service角色在本仓全表开放.md)

## 7. 非目标（明确不做）

- 不做数据抓取
- 不做回测
- 不做因子研究
- 不做实时分析

## 8. 分期与状态

> 更新（2026-10-25，W8）：PG Store、启动迁移与**四个**上游适配器（结果 / X1b 基准 / artifact / X5b 父作业）已接线；未配置上游 URL 的端口仍 fail-closed（503）。sensitivity 的**逐点回填**已落（提交父作业 → 读路径轮询 → points）。详见 §9.8。
> 收口（2026-11-10，QT-43）与校准（2026-11-11 审计）：X4a–X4d 代码与测试均已落盘，`docs/TASKS.md` 只剩 K7 挂起项；下表状态随之改为 ✅。

| 阶段 | 内容 | 状态 |
|---|---|---|
| X4a | metrics + benchmark（同步） | ✅（2026-11-10）代码 + PG Store 已落；`ResultReader` 接 **core R1 持久读面**（`-core-url`，§9.7 R1）、`BenchmarkReader` 接 X1b（`-data-url`），未配置仍 503 |
| X4b | attribution（Brinson / 因子） | ✅（2026-11-10）`HoldingsProvider` / `FactorExposureProvider` 接 interim artifact 面（`-artifact-url`）；R2 的 **DTO owner 已裁 = 本仓**（2026-10-26 裁决 ③），消费端形状冻结在 `api-schema.md` §6.2，wire 面仍 interim |
| X4c | sensitivity + montecarlo（异步 + seed） | ✅（2026-11-10）montecarlo 端到端可用（PG 持久化）；sensitivity 接 X5b（提交 + 逐点回填，W8）。**执行侧 worker 在 core**（`tellurion:cmd/worker`，QT-44 core 腿 2026-10-25，仍在）：本仓 E2E 经真实 worker 协议（注册 / 领取 / 上报）驱动父汇总，不再 SQL 模拟 |
| X4d | 报告导出（html / csv；**pdf 已裁为非目标**，§9.7 R5） | ✅（2026-11-10）html / csv 可用且确定性；pdf 不做 |
| X4e | WFA 报告出口（V-27.P3 读面，同步） | ✅（2026-12-01）`POST /api/analysis/walkforward-report`：读编排父记录 → 逐腿结果 → core `POST /api/walkforward/metrics`（**唯一口径**）→ 落 `analysis.reports`（`analysis_type='walkforward'`）→ `PATCH /api/runs/parents/{id}/report` 回填 `report_ref` / `report_hash`；父记录只存坐标 |
| X4f | Batch/Event 差异归因报告出口（V3.0 M2 T6a，同步） | ✅（2026-12-07）`POST /api/analysis/batch-event-diff`：M1 读模型（四类闭集 + 三态）判定的结果**先持久化**成内容寻址报告（`analysis_type='batch_event_diff'`, `run_id=batch_run_id`），`report_ref = analysis://batch-event-diff-reports/<report_id>`；`GET /reports/{id}` 只读回读。**零 DDL**（复用 `analysis.reports`），不建第二本账 |

## 9. 接口对表（M8 前置 · ✅ 2026-10-22）

> **本节是什么**：`tellurion:docs/TASKS.md`「五、X 线」公共前置 ② 要求的**接口对表本体**（模板 = `tellurion:docs/design/qt-decoupling/data-service-contract-and-ownership.md` §4.1）。逐个 port / DTO / endpoint 列 **签名 + 错误语义 + 版本策略**；缺一列就是没对完表。
> **实测基线**：core `dbe4c68`（2026-10-22；QT-63 已落）。行号一律取 `git show HEAD:<path>`。复核：`git -C ../tellurion show HEAD:<path> | sed -n '<line>p'`。
> **列口径**：「今天」= 源码实测；「契约位」= S1（QT-05）后 contracts 的落点，写 `core-only` 表示今天**不满足** contracts ADR-0001 ① 的「≥2 个仓使用」判据（不是永久留 core）；「版本策略」按 QT-19 的 MAJOR / MINOR / PATCH 判定。
> **M5 口径**：六仓 ≠ 六进程（`tellurion:docs/design/qt-decoupling/repo-inventory.md` §1.2）。本仓今天不升格容器；**X4a 的纯函数迁移不需要容器**，C 组 HTTP 面是升格时的目标形状。

### 9.1 六条前置事实（每条都会改变施工判断）

| # | 事实 | 取证（core `dbe4c68`） | 对施工的后果 |
|---|---|---|---|
| F1 | **结果读取面没有 K9-correct 的持久读路径；`backtest_jobs.result` 有两种不兼容编码。** | 异步路径：invalid 走 `UpdateJobFailed`、**结果体直接丢弃**（`pkg/backtest/job/job.go:490-505`），有效结果才 marshal `domain.BacktestResult`（**无 status**，`pkg/backtest/job/job.go:518`）。同步路径：`SaveSyncResult` 把完整 `contracts.BacktestResponse`（**有 status**）写进同一列（`pkg/backtest/job/job.go:709-741`）。`GET /api/backtest/:id` 返回的是 **job 行**（`cmd/analysis/handlers_backtest.go:160-172`）；`lookupBacktestResponse` 要求 `job.Status=="completed"` 再按 `BacktestResponse` 反序列化（`cmd/analysis/handlers_backtest.go:357-377`）⇒ 异步行的 status 为空、invalid 行直接 404。 | X4a **不能**按今天的读路径安全开工；解析错误串 `"backtest produced an invalid run: ..."` 来还原三值是**禁止项**。需先裁 **R1**：(a) core job 层把 invalid 落成 status=invalid + 保留结果体，或 (b) `run`/artifact 读取面（QT-44 / QT-63）提供 K9-correct 读取。**R1 落地前 QT-43 ⛔。** ⇒ **订正（2026-10-25）**：R1 已按 (a) 落地（core B6-3 `8537ffd` 新增持久列 `result_status`，两轴不合并），本行取证是基线 `dbe4c68` 的历史快照；今天的事实与两条残留偏差见 §9.7 R1。 |
| F2 | **Brinson / 因子归因的输入不在结果 DTO 里。** | `domain.BacktestResult`（`pkg/domain/backtest.go:5-39`）只有聚合的 `PortfolioValues`（`Date / TotalValue / Cash / Positions`，`pkg/domain/backtest.go:41-45`）与 `Trades`——**没有逐标的持仓快照、没有因子暴露**。`BacktestState.Tracker` / `TargetPositions` 只在内存（`pkg/backtest/state/state.go:30-75`），不落结果。 | Brinson 需要**期末持仓 artifact**；因子归因需要**逐期因子值/暴露**。两者都是新的读取输入（**R2**）。**不许**用成交明细倒推持仓（T+1、部分成交、手数、多空都会让 `trades ≠ positions`）。 |
| F3 | **Sensitivity 不是纯函数：它要再跑回测，而本仓「不做回测」。** | 设计 §4 说异步 job；job / batch / walkforward 的 owner 是 X5（`tellurion-orchestration:docs/TASKS.md` QT-44）；`pkg/backtest/batch` + `walkforward` 仍在 core；contracts 仓 `JobQueue` **零命中**。 | X4c 的 sensitivity 必须把参数网格**提交给 X5** 再读结果——依赖 QT-44（**R3**）。只有蒙特卡洛 / bootstrap 是纯函数，可以先落。**不许**在本仓内起回测循环。 |
| F4 | **基准序列的粗粒度读取面尚未建；口径必须先钉住。** | 目标 `/datasets/resolve` + `/datasets/{hash}` 属 X1b（`tellurion:docs/design/qt-decoupling/data-service-contract-and-ownership.md` §4.1 C 组），今天 data-service 只有逐 symbol 面（同文 D 组）；`docs/dataflow.md` §3 已把「全收益 vs 价格」列为超额失真的失败点。 | X4b 的基准输入依赖 X1b，或一个**显式** interim adapter（读逐 symbol OHLCV + 登记 `adjustment_basis`）。本仓**不抓行情**。`analysis.benchmarks` 只登记 `{code, source, adjustment_basis, dataset_hash}`（**R4**）。 |
| F5 | **结果里已有的指标不得重算**（否则同一指标有两个值）。 | `BacktestResult` 已有 Sharpe / Sortino / MDD / Calmar / 交易计数；`metrics.CalculateMetrics` 返回**另一个** `domain.RiskMetrics`，其中也含 Sharpe / Sortino / MDD（`pkg/backtest/metrics/performance.go:13`）。红线见 `docs/db-schema.md` §3-3。 | `metrics` 响应必须**分区**：`from_result`（权威，原样）与 `computed`（补算：Volatility / Beta / VaR95 / CVaR95）+ `metrics_version` + `sources`。禁止用 `RiskMetrics.SharpeRatio` 覆盖结果里的 Sharpe。验收：同一 run 的 Sharpe 与结果**逐位一致**。 |
| F6 | **seed 的零值语义与引擎不同。** | 引擎 `Config.Seed == 0` ⇒ time-based（`pkg/backtest/engine.go:35`、`pkg/backtest/engine.go:309-314`）；`analysis.mc_runs.seed` NOT NULL（`docs/db-schema.md` §1/§3）。 | 本仓 `seed` 是 `*int64`：缺省 / null ⇒ `400 seed_required`；**`0` 是合法的显式种子**（`rand.NewSource(0)`，可复现），**不套用**引擎「0=time-based」。PRNG 冻结为 `math/rand.New(rand.NewSource(seed))`（与引擎同源；换算法 = breaking）。 |

**零实现核对（③-② 的「真实缺口」）**：设计 §2 引的 `engine.go` 第 1059 行只有一行注释——HEAD 对应位置是 **cache warming** 注释（`pkg/backtest/engine.go:1149`），与基准 / 归因无关。生产代码 grep `Brinson|TrackingError|InformationRatio|MonteCarlo|monte_carlo` = **0 命中**；唯一 `sensitivity` 命中是 `pkg/strategy/options/types.go:67` 的期权 Greeks 注释。⇒ BE-05 / BE-06 是**真缺口**，不是「已实现只差搬」；X4a~X4c 是新实现，不是搬迁。

### 9.2 A 组 · 纯函数与 port

| 成员 | 今天（签名 + 取证） | 契约位 | 错误语义 | 版本策略 |
|---|---|---|---|---|
| `ResultReader`（目标） | **已落**（本仓端口 `internal/analysis/ports.go` + 适配器 `internal/upstream/upstream.go`，读 core R1 持久读面，§9.7 R1） | `tellurion-contracts`（新包 `analysis`；core 与本仓两个使用方）——**包未发布**，DTO 仍是本仓本地镜像 v1 | `GetResult(ctx, runID) (*contracts.BacktestResponse, error)`：`ErrRunNotFound` / `ErrRunNotCompleted`（pending/running，**今天未实现**：core 对队列态非 completed 的行一律 404 ⇒ 落 `ErrRunNotFound`）/ `ErrRunInvalid`（携带 `invalid_reasons`）/ `ErrRunFailed`（携带 `error`；持久面读不到，只有 core 内存态路径给得出）/ `ErrRunResultIncomplete`。**三值原样透传，本仓不重判** | 方法集 frozen；加方法 = breaking；`GetResult` 的 wire 形状由 QT-50/openapi 统一 |
| `BenchmarkReader`（目标） | 不存在；今天只能读 data-service 逐 symbol OHLCV（F4） | `contracts/analysis` | `GetSeries(ctx, code, start, end, basis) (Series, error)`：`ErrBenchmarkNotRegistered` / `ErrBenchmarkDataUnavailable`；**不回落「用价格指数冒充全收益」** | 加参数 = MINOR；改 `basis` 语义 = breaking（超额收益不可比） |
| `JobQueue`（目标） | 不存在；contracts 零命中（F3） | **QT-44** 的 port（不属本仓定义） | 提交网格 / 查询状态 / 取结果；失败逐条可归因 | 以 QT-44 对表为准；本仓只消费 |
| `metrics.CalculateMetrics` | `pkg/backtest/metrics/performance.go:13`：`CalculateMetrics(portfolioValues []domain.PortfolioValue, trades []domain.Trade, riskFreeRate float64) domain.RiskMetrics` | 目标：本仓（**搬迁，不 import**；依赖 contracts 的 domain 类型） | 空序列返回零值（`pkg/backtest/metrics/performance.go:15` / `pkg/backtest/metrics/performance.go:21`）——**本仓调用前必须 fail-closed**：空 / 不足 ⇒ 409 `run_result_incomplete`，不把零值当结果 | 指标定义 frozen（`metrics_version`）；改定义 = MAJOR/ADR |
| `metrics.CalculateTradeMetrics` | `pkg/backtest/metrics/performance.go:54` → `TradeMetrics`（`pkg/backtest/metrics/performance.go:44`） | 本仓内部（只有本仓用，按 ADR-0001 **不进 contracts**） | 同 `CalculateMetrics`：空输入返回零值，调用前拦住 | 同上 |
| `reporting.CompareReports` | `pkg/backtest/reporting/compare.go:175`；resolver `pkg/backtest/reporting/compare.go:128` 返回 `backtest.BacktestResponse`（`pkg/backtest/aliases.go:39` 是 contracts 别名） | 本仓（搬迁）；resolver 改为 `ResultReader` | `2 <= len(ids) <= 8`（`pkg/backtest/reporting/compare.go:176-181`，`MaxCompareIDs=8`）；去重保序；**invalid 进 `Invalid` 不进 `Entries`、解析失败进 `Missing`**（`pkg/backtest/reporting/compare.go:20-30` 注释与 `pkg/backtest/reporting/compare.go:175` 实现）；不因单条失败整体报错 | 响应字段只增；`Entries` 的「只含 completed」语义 frozen |
| `reporting.CalculateStrategyCorrelation` | `pkg/backtest/reporting/correlation.go:40` | 本仓（搬迁） | <2 策略 ⇒ error；单条曲线 <30 点（`pkg/backtest/reporting/correlation.go:15` `minEquityPoints`）⇒ error；前值 0 ⇒ 该日收益按 0（`pkg/backtest/reporting/correlation.go:95` 注释） | 矩阵语义 frozen（Pearson、按名字排序、截断到最短、对角 1.0）；改口径 = breaking |
| `reporting.RenderHTML` | `pkg/backtest/reporting/export.go:39`（`HTMLReportOptions` 在 `pkg/backtest/reporting/export.go:21`） | 本仓（X4d 搬迁） | 渲染失败返回 error；**今天只支持 html**——core handler 对非 html 直接 400（`cmd/analysis/handlers_backtest.go:270-272`，提示用浏览器打印成 PDF） | 输出格式只增；模板变更不改报告身份（`report_id` 不含渲染版本，导出按需重渲） |
| `data.FactorAttributor` | `pkg/data/factor_attribution.go:16` `AttributionStore` / `pkg/data/factor_attribution.go:30` `FactorAttributor` | **留 core / 数据服务**（因子研究侧） | 缺缓存 / 交易日不足 ⇒ error（`pkg/data/factor_attribution.go:50-80`） | **不搬进本仓**：它是「因子研究期归因」（IC / 分位），不是「回测结果归因」（Brinson / 因子贡献）。同名不同物，别复制 |

### 9.3 B 组 · DTO / 值对象

| 符号 | 今天（字段 / 取证） | 契约位 | 错误语义 | 版本策略 |
|---|---|---|---|---|
| `contracts.BacktestResponse` | `pkg/backtest/contracts/contracts.go:219`；K9 常量 `pkg/backtest/contracts/contracts.go:299-301`（completed / invalid / failed）；含 status、error、invalid_reasons、portfolio_values、trades | 已属 contracts（S1 后随 `domain` 迁） | status 是**唯一判据**；invalid 必带 reasons、error 空；failed 必带 error、reasons 空 | 字段只增（`omitempty`）；删 / 改名 = breaking；**不得加第四值** |
| `domain.BacktestResult` | `pkg/domain/backtest.go:5`：收益 / 风险 / 交易计数 / `PortfolioValues` / `Trades` / `UniverseMaxSize *int` / `InvalidReasons`；**无 status**（K9 裁决） | `contracts/domain`（S1 整包迁） | — | 加字段 = MINOR（位置化字面量红，QT-19 ③）；指标口径受 SPEC 冻结 |
| `domain.RiskMetrics` | `pkg/domain/types.go:127`：Volatility / Beta / Sharpe / Sortino / MDD / VaR95 / CVaR95 | `contracts/domain` | 零值 ≠ 有效（空输入）；本仓只把**补算**字段交出去 | 同 `BacktestResult`；Sharpe/Sortino/MDD 的重算值**不得**覆盖结果值（F5） |
| `metrics.TradeMetrics` | `pkg/backtest/metrics/performance.go:44` | 本仓内部（单使用方，不进 contracts） | — | 加字段 = MINOR |
| `Report`（目标） | 不存在；`analysis.reports` 待建 | 本仓（wire 形状入 openapi） | 只有 `status=completed` 才有 `report`；failed 带 `error` | `report_id` 的构成 frozen（含 `input_hash`，见 D 组）；加字段 = MINOR |
| `AnalysisJob`（目标） | 不存在 | 本仓 | `status ∈ {pending, running, completed, failed}`——**这是作业态，不是 K9 三值**，两者不许互相映射 | 加状态 = MINOR；语义变更 = ADR |
| `BenchmarkRef`（目标） | 不存在；`analysis.benchmarks` 待建 | 本仓 + data 只读引用 | 未登记 ⇒ `benchmark_not_registered`；登记了但取不到 ⇒ `benchmark_data_unavailable` | `adjustment_basis` 是身份的一部分；改它 = 新登记（新 `dataset_hash`） |
| `seed` | 引擎 `int64`（0 = time-based，F6） | 请求 / DB 列（`mc_runs.seed NOT NULL`） | 缺省 / null ⇒ `seed_required`；`0` 合法 | 显式种子语义 frozen；换 PRNG = breaking |

### 9.4 C 组 · 服务对外 HTTP 面（升格后）

> **鉴权（2026-10-25 已接线，ADR-0003；2026-10-26 加 `service` 档，ADR-0004）**：机制在 kit `auth/httpadapter`（`Parse` + `kind==access` + 角色 any-of + 启动闸；`v0.1.4` 起 `role=service` 豁免 subject 的 `int64` 要求；本仓 pin `v0.2.0`），策略表在本仓 `internal/httpapi/policy.go`。**全部端点** fail-closed：未装配 Authorizer → `503 auth_unavailable`，无 token / 过期 / refresh 当 access → `401 unauthenticated`，角色不足 → `403 forbidden`。6 个 POST = trader（+ admin + **service**），2 个 GET = viewer（+ trader + admin + **service**）；**鉴权三态（2026-11-12 收紧，同日修正第 3 态）**：有 secret = 全闸；无 secret + 无显式声明 = 只读降级（读公开、写 `503 auth_unavailable`），其中非回环绑定拒绝启动；无 secret + 显式声明（`AUTH_INSECURE_EXPOSURE=loopback-published` 或显式 `AUTH_ALLOW_INSECURE=true`）= 任何绑定都开放，启动 WARN 写出「写面无鉴权」+ 绑定地址（非回环额外点名「已对外暴露」）。
> `service` 是**服务间**角色（core 代机器调本仓用）：本仓 9 条端点全是分析计算 / 报告读取，**没有**审批 / 留痕 / 配置 / 交易端点，故全表开放（ADR-0004）。签发与分发**不在本仓**——本仓只保证「有 token 就能用」。
> **wire 契约落点**：core `docs/openapi.yaml`（QT-50 ③-③）。今天它没有下表端点；下表在升格前是目标草案，**不复制进 openapi**。
> **错误码**：与 `docs/api-schema.md` §2 双向一一对应。写侧 `409 report_conflict`（同 `report_id` 已 `completed` 且内容不同）对全部写端点生效——它是不可重试的冲突，不是 `500 internal`（语义见 `api-schema.md` §2 / §3）。

| 端点 | 目标签名（请求 → 响应） | 错误语义 | 幂等 / 版本策略 |
|---|---|---|---|
| `POST /api/analysis/metrics` | `{run_id}` → `200 {report_id, run_id, analysis_type:"metrics", status:"completed", metrics_version, from_result:{...}, computed:{volatility, var_95, cvar_95}, sources}` | `404 run_not_found`；`409 run_result_invalid`（带 `invalid_reasons`）/ `409 run_result_failed` / `409 run_result_incomplete`；`400 invalid_params`；`503 dependency_unavailable`（部署未配置 `-core-url`） | `report_id = hash(run_id, "metrics", params_hash, input_hash, seed, metrics_version)`；`input_hash` = 结果体 hash（同 `run_id` 结果变了 ⇒ 新报告，不复用旧报告）；同键返回已存报告（字节一致）。同步。**`beta` 不在 metrics 报告里**——它需要基准序列，归 `benchmark`（metrics 无基准入参，硬塞会造出无来源的值） |
| `POST /api/analysis/benchmark` | `{run_id, benchmark_code, window?}` → `200 {report_id, benchmark:{code, adjustment_basis, dataset_hash}, excess_return, tracking_error, information_ratio, beta, rolling:{window, series}}` | 上列 + `404 benchmark_not_registered`；`409 benchmark_data_unavailable`（含口径不一致）；`503 dependency_unavailable` | 幂等键含 `benchmark_code` + `window` + 基准 `dataset_hash`（基准数据换版 ⇒ 新报告）；同步。`window` 缺省 20，负数 ⇒ 400 |
| `POST /api/analysis/attribution` | `{run_id, method:"brinson"\|"factor"}` → `200 {report_id, method, contributions:[...], residual, total_return, benchmark_return?}` | `400 method_not_supported`；`409 run_result_incomplete`（缺 holdings / 因子暴露时**点名缺哪个**）；`404 run_not_found`；`409 run_result_invalid` / `run_result_failed`；`503 dependency_unavailable`（部署未配置 `-artifact-url`） | 同步；**不变量**：factor 的 `Σcontributions + residual == total_return`、Brinson 的 `allocation + selection + interaction == portfolio_return - benchmark_return`，容差 `1e-8`；residual **不得**摊进因子贡献，且落 `analysis.attribution`。R2 未裁前按 §9.8 的**临时 artifact 形状**实现（provider 端口不变） |
| `POST /api/analysis/sensitivity` | `{run_id, param_grid:[{name, values[]}]}` → `202 {report_id, status:"pending", parent_job_id?}`；队列未接线 → `503 dependency_unavailable` | `400 invalid_params`（空网格 / 空 name / 空 values / 重名 / >100 点）；`404 run_not_found`；`409 run_result_invalid/failed/incomplete`；`503` | `report_id` 由 `(run_id, grid_canonical_hash)` 派生；同键复用。**异步**；网格作为 batch 父作业提交给 X5b（W6），`GET /reports/{id}` 轮询 `GET /api/runs/parents/{id}` 并按计划顺序回填 `analysis.sensitivity_runs.points`；本仓**只提交与汇总、不执行** |
| `POST /api/analysis/montecarlo` | `{run_id, n, seed, method?:"bootstrap"\|"shuffle"}` → `202 {report_id, status:"pending"}` | `400 seed_required`（缺省 / null）；`400 invalid_params`（`n<=0`、`n>10000`、未知 method）；`404 run_not_found`；`409 run_result_invalid/failed/incomplete` | 幂等键含 `n` + `seed` + `method`；同键同报告；**本仓异步执行**（`Executor`），pending → completed/failed |
| `POST /api/analysis/correlation` | `{run_ids:[...]}` → `200 {report_id, strategies:[...], correlations:[[...]]}`；加 `{baseline_run_ids[], candidate_run_id, window?, threshold?}` → 追加 `rolling:[{baseline_run_id, window_start, window_end, correlation}]`、`max_corr`、`pass`、`method_version` | `400 invalid_params`（2..8 个去重后 ID；滚动模式缺 `baseline_run_ids` / `candidate_run_id`、candidate 混入基线、阈值越界）；`404 run_not_found`（点名 ID）；`409 run_result_invalid/failed`（任一 run 不可分析）；`409 run_result_incomplete`（<30 点 / 窗口内退化）；`409 insufficient_sample`（数据短于窗口，或 `window` < 40） | **不返回部分矩阵**：任一 run 不可用即整体拒绝（与 compare 的「部分视图」不同，矩阵少一行会误导）。同步。滚动口径 `rolling-pearson.v1`：窗口缺省 60 / 步长 20 / 最小有效样本 40 / 阈值 0.5，`pass = max_corr < threshold` **只是机器证据**（采用 / 拒绝由门禁记录裁决）；滚动参数进 `params_hash`（参数变 ⇒ 新报告），纯矩阵模式的哈希形状不变（历史报告可复用） |
| `POST /api/analysis/walkforward-report` | `{parent_job_id}` → `200` 报告信封（`windows[]` 四值原样 + `summary` core 回执原样 + `caliber` / `metrics_source`）+ `report_ref` / `report_hash` | `400 invalid_params`（空 id / batch 父作业）；`404 walkforward_parent_not_found`；`409 run_result_incomplete`（父未终态 / 缺窗 / 窗 pending，`missing=walkforward_windows`）、`409 run_result_invalid` + `invalid_reasons`（点名折号）、`409 run_result_failed`（点名折号）；`409 report_conflict`（父记录已指向另一份，**不可覆盖**）；`503 dependency_unavailable` | **显式同步**：读父 → 逐腿结果 → core 聚合 → 落报告 → 写回坐标，不轮询 / 不挂完成事件。`params_hash` = `plan_hash` + 窗锁 hash + `oos_*`；`input_hash` = 逐窗 run id + K9 状态 + 结果 hash + core 汇总 hash（口径变 ⇒ 新报告）。`report_ref = analysis://walkforward-reports/<report_id>`、`report_hash` = 报告体结构体 canonical 的 sha256（不用 JSONB 落库字节）。同值重放幂等；写回异值 409 不重试 |
| `POST /api/analysis/batch-event-diff` | M1 差异归因输入原形 `{definition_hash, batch_run_id, event_run_id, batch{4 值}, event{4 值}, tolerance, attributions[{metric,class,amount,evidence_ref}]}` → `200` 报告信封（`deltas[]` / `attributions[]` / `unattributed[]` / `conclusion` / `caliber`）+ `report_ref` / `report_hash` | `400 invalid_params`（缺 `definition_hash` / 非 64 位小写 hex / 缺 run 坐标 / `tolerance<0` / 类别越界 / 证据坐标非 hex / 未知字段）；`409 report_conflict`（同 `report_id` 已 completed 但内容不同） | **显式同步 + 内容寻址**：判定走 M1 读模型（四类闭集 + 三态），本端点只加持久化外壳。`params_hash` = `definition_hash` + `event_run_id` + `tolerance` + 归因 + `caliber`；`input_hash` = 两侧指标值（口径变 ⇒ 新报告）。`report_ref = analysis://batch-event-diff-reports/<report_id>`、`report_hash` = 报告体结构体 canonical 的 sha256。未归因 ⇒ `conclusion=inconclusive` + 非空 `unattributed[]`，**不得**写成 `consistent`（V3.0 M2 T6a / 裁决 C-6） |
| `GET /api/analysis/reports/{id}` | → `200 {report_id, run_id, analysis_type, status, report?, error?}` | `404 report_not_found` | 轮询端点：pending / running 也是 200（status 说明），只有 completed 才带 `report`；只读可重试 |
| `GET /api/analysis/reports/{id}/export?format=html\|csv` | → `200` 文件体（`Content-Disposition`） | `404 report_not_found`；`409 report_not_ready`；`400 invalid_params`（不支持的 format） | 同 `report_id` + format 的导出字节一致；**pdf ⛔ R5**（core 现状只有 html，`cmd/analysis/handlers_backtest.go:270-272`） |

### 9.5 D 组 · 写入口径（`analysis.*`）

| 表 | 主键 / 唯一键 | 写入语义 | 幂等 / 失败语义 |
|---|---|---|---|
| `analysis.reports` | PK `report_id`；UNIQUE `(run_id, analysis_type, params_hash, input_hash, seed, metrics_version)` | 只有 completed 才落报告体；**报告一旦 completed 不可变**；`input_hash` 覆盖所有读取输入（结果体 / 基准 dataset_hash / holdings artifact / 因子数据集 / WFA 的逐窗 run 结果 + core 汇总回执） | 同键重复提交返回已存报告（字节一致）；同键不同内容 = fail-loud；体积上限按 `db-schema.md` §5。注意：`seed` 可空时 PG 唯一键**默认不拦 NULL 重复**：建表用 `NULLS NOT DISTINCT`（PG15+）或 0 哨兵 |
| `analysis.benchmarks` | PK `(code, adjustment_basis, dataset_hash)` | 只登记引用（不存行情本体，行情归 data） | 同键同 hash = no-op；同 code + basis 的新 dataset_hash = **新一行**（历史可查，不覆盖）；「当前」按 `registered_at` 取最新 |
| `analysis.sensitivity_runs` | PK `report_id`；`parent_job_id` 指向 X5b 父作业 | 网格 + 每个点的 `run_id` + 指标；父作业统一下发（W6） | 提交即落行（`grid` + `parent_job_id`，`points` NULL）；父作业落定后**一次写满** `points`，写满后不可变；缺 point ⇒ 报告 failed 且不写 points（不出「半张网格」） |
| `analysis.mc_runs` | PK `report_id` | `seed NOT NULL`、`n`、`method`、`input_hash`、结果摘要 | 同 `(run_id, n, seed, method, input_hash)` 复用；seed 缺失 = 拒写（`seed_required`） |
| `analysis.attribution` | PK `report_id` | `method`、`contributions`、`residual`、输入 hash（holdings artifact / factor dataset） | 同键复用；residual 必须落库（不许只在响应里出现） |
| 上游表 | — | **只读**，禁止写入、禁止 join | 跨 schema 取数只走只读 API / 视图（`db-schema.md` §2/§4） |

### 9.6 E 组 · 版本策略汇总（QT-19 口径）

- **frozen（改 = breaking + ADR）**：K9 三值语义与 `BacktestResponse` 字段名；`ResultReader` 的方法集；`report_id` 的构成；PRNG 算法（`math/rand` + 显式 seed）；相关系数矩阵口径（Pearson / 截断 / 对角 1.0）。
- **stable（改 = MINOR + CHANGELOG；语义变更 = MAJOR / ADR）**：既有端点路径与错误码；`Report` / `AnalysisJob` / `BenchmarkRef` 字段集（加字段 MINOR，改名 / 删字段 breaking）。
- **metrics_version**：指标定义变更 ⇒ **新版本**，老报告保留原版本、不重算；加一个指标 = MINOR；改既有指标定义 = MAJOR/ADR。
- **滚动相关性口径**：`method_version`（当前 `rolling-pearson.v1`）随响应回传，窗口 / 步长 / 最小有效样本 / 判定式的任何调整都必须升版本并先改 `api-schema.md`；`pass` 是机器证据，决定权在门禁记录。
- **报告格式**：新格式必须保留旧读取器（历史报告不能失效，`docs/api-schema.md` §4）。
- **作业态 vs K9**：`AnalysisJob.status`（pending/running/completed/failed）是作业态，**不是** K9 三值；报告里的收益数字**不得**用作业态冒充回测 status。
- **路径**：只增不删；废弃走 `Deprecated` 头 + 一个 MINOR 周期。

### 9.7 待裁（R 组）与移交

| # | 事项 | 当前状态 | 建议 / 影响 |
|---|---|---|---|
| R1 | **K9-correct 的结果读取面**（F1） | ✅ **已落（core B6-3 `8537ffd`，2026-10-25）**：`backtest_jobs.result_status` 持久化 K9 结论，`GET /api/backtest/{id}/report` 以该列为 `status` 的唯一权威（列 → 结果体 → completed），`completed/invalid` 行返 200 不再 404。本仓 `internal/upstream.ResultReader` 换到这一面：**URL 与 DTO 都没变**（正是本节原先写的「只换面，端口不变」），缺 `status` 的分支保留但语义改成「上游没升到 B6-3」。**残留偏差**（`api-schema.md` §6.1）：端点仍按**队列态**放行 ⇒ pending / running 与引擎故障行（`failed`/`failed`）读成 `404 run_not_found`，K9 的 `failed` 经持久面到不了 409；Migration 059 把迁移前的完成行回填成 `completed`，旧 invalid 读不回 | 消费端已由 `TestResultReader_PersistentK9ReadPlane` 按 core 的 overlay 建模钉住。要把两条偏差变成正确语义，得先裁「读面按队列态还是结论态放行」——属 core 侧改动，不在本仓猜 |
| R2 | **holdings / 因子暴露 artifact**（F2） | 结果 DTO 无逐标的持仓；`BacktestState` 只在内存。**本仓已按临时形状接 interim artifact 适配器**：`PortfolioSnapshot{holdings, benchmark_sector_weights, benchmark_sector_returns}`、`FactorExposures{factors[], dataset_hash}`（`internal/analysis/model.go`），HTTP 面 `GET /runs/{id}/portfolio-snapshot` / `/factor-exposures`；未配置即 503。消费端形状已冻结为 **`UpstreamContractVersion=v1`**（`api-schema.md` §6.2：`dataset_hash` 与行业权重 / 收益必填） | **owner 已裁 = 本仓（analytics），不迁 contracts**（2026-10-25 主任口径，裁决 ③）：DTO 留在 `internal/analysis/model.go`，触发迁移的条件写死为「core 或 orchestration 出现 import analytics DTO 的 Go 代码」（HTTP 交互不算）——成文见 `api-schema.md` §6.4，守卫 `TestUpstreamContractOwnerStaysLocal` / `TestUpstreamContractMigrationTriggerDocumented`。真迁移时**端口方法集与校验语义不变**，只换 DTO 的 owner |
| R3 | **sensitivity 的 job 队列**（F3） | **已落（2026-10-25，W8）**：orchestration 的 X5b 父端点（W6）已接；本仓 `SensitivityQueue` = `Submit` + `Status`，`analysis.sensitivity_runs.points` 按父汇总逐点回填；未配置 `-orchestration-url` 仍 503 | 执行侧装配不在本仓（仍正确）：`base_run_spec` 只带 `run_id` 锚点，**core worker 的 `AnchorResolver` 负责从 core 的 `backtest_jobs` 恢复完整请求**；锚点形状不变，无需契约变更 |
| R4 | **基准数据面与口径**（F4） | **X1b 已落**（`tellurion-data` `/datasets/resolve` + `/datasets/{hash}`）；本仓 `BenchmarkReader` 已接 X1b，按登记的 `adjustment_basis` 取数，basis 不一致即 409 | 保持 `adjustment_basis` 在登记身份里；若将来改走别的数据面，只换适配器 |
| R5 | **PDF 导出** | **已裁（2026-10-24）= 非目标**：core 现状只有 html（用浏览器打印），无渲染器 | 从目标面移除；只承诺 html / csv（`api-schema.md` §1 / §4）。不引入渲染器、不立 ADR |
| R6 | **鉴权角色矩阵** | **已裁（2026-10-25）**：6 个 POST = trader、2 个 GET = viewer；机制在 kit `auth/httpadapter`，策略表在本仓 `internal/httpapi/policy.go`（ADR-0003）。**2026-10-26 加 `service` 档**（ADR-0004）：本仓 8 条端点全开 `service`（本仓没有审批 / 留痕 / 配置 / 交易端点，不存在「机器凭证代劳人的责任动作」）；签发与分发不在本仓 | 全端点 fail-closed；无 secret 时：无显式声明落只读降级、非回环拒绝启动，显式声明则任何绑定开放并 WARN；`service` 与真人角色**并列**写在同一条 `Roles`（kit 角色判定 any-of 不排序） |

### 9.8 实现现状（2026-10-24，QT-43 施工 ②）

> 本节的目的是让下一个 agent **只看本仓**就能知道「哪些真的能跑、哪些只是接口就位」。

**落地包**

| 路径 | 内容 |
|---|---|
| `internal/analysis/model.go` | 本地 DTO 镜像（`BacktestResponse` / `BenchmarkSeries` / `PortfolioSnapshot` / `FactorExposures`）+ `Report` / `AttributionRecord` / `MonteCarloRecord` |
| `internal/analysis/ports.go` | 5 个消费端端口：`ResultReader` / `BenchmarkReader` / `HoldingsProvider` / `FactorExposureProvider` / `SensitivityQueue`；`Executor`（Inline / Async） |
| `internal/analysis/{metrics,benchmark,attribution,montecarlo,correlation,stats}.go` | 六类纯函数计算；口径与 core 同式（Pearson / 截断最短 / 对角 1.0 / Brinson 三分解） |
| `internal/analysis/sensitivity.go` | 网格展开（≤100 点，与 `plan.ExpandBatch` 同序）、父作业进度推进、逐点回填与 fail-closed |
| `internal/analysis/report.go` | `report_id` 派生（域标签 `tellurion.analysis_report_id.v1` + 长度前缀哈希）、`hashInputs` |
| `internal/analysis/store.go` | `Store` 端口 + `Memory` 实现（单锁、出库深拷贝、`completed` 不可变、同键不同内容 `ErrReportConflict`） |
| `internal/analysis/pgstore.go` | **PG 实现**：`OpenPG` / `PG.Migrate`（单事务按序执行 `Migrations()`）/ `Store` 五方法；completed 同键同内容 no-op、异内容 `ErrReportConflict`；`CHAR(64)` 读取 `rtrim` |
| `internal/analysis/ddl.go` | 5 张表 DDL + `reports_completed_immutable` 触发器（`Migrations()` 返回副本） |
| `internal/analysis/export.go` | 确定性 html / csv 渲染（不读时钟、不读随机） |
| `internal/analysis/service.go` | 门面：读上游 → 纯函数 → 落 `analysis.*`；未接线端口 ⇒ `ErrDependencyUnavailable` |
| `internal/upstream/upstream.go` | **上游 HTTP 适配器**：`ResultReader`（core `/api/backtest/{id}/report` = **R1 持久读面**，`result_status` 是 `status` 权威）、`BenchmarkReader`（X1b resolve + snapshot）、`ArtifactReader`（holdings / 因子暴露，interim） |
| `internal/upstream/sensitivity.go` | **X5b 父作业适配器**：`POST /api/runs/parents`（batch，`base_run_spec={"run_id":…}` 锚点）+ `GET /api/runs/parents/{id}`（`summary.Tasks` 优先，回落 `children`） |
| `internal/httpapi/api.go` | 8 端点（Go 1.22 mux pattern）、严格 JSON 解码（拒未知字段 / 拒尾随 / 1 MiB 上限）、14 词错误码映射 |
| `cmd/analyticsservice/main.go` | 进程入口：`-dsn`（PG + 启动迁移）/ `-core-url` / `-data-url` / `-artifact-url` / `-orchestration-url`；未给 DSN 时 Memory（dev）；Async Executor；回环 `127.0.0.1:8087` |

**端到端可用性**（「已接」= 给了对应 URL 即通；未给仍 503）

| 端点 | 计算 | 上游 | 结论 |
|---|---|---|---|
| metrics | ✅ | `ResultReader` 已接（R1 持久读面） | 已接 |
| benchmark | ✅ | `ResultReader` + `BenchmarkReader`（X1b）已接 | 已接 |
| attribution (brinson) | ✅（临时形状） | `ResultReader` + `HoldingsProvider`（interim artifact）已接 | 已接 |
| attribution (factor) | ✅（临时形状） | `ResultReader` + `FactorExposureProvider`（interim artifact）已接 | 已接 |
| sensitivity | ✅ | `ResultReader` + `SensitivityQueue`（X5b）已接 | 已接（提交 + 逐点回填；执行侧 = core `cmd/worker`，2026-10-25） |
| montecarlo | ✅ | `ResultReader` 已接；**其余本仓自足** | 已接（PG 持久化） |
| correlation | ✅ | `ResultReader` 已接 | 已接 |
| GET report / export | ✅ | 无 | **可用**（需先有报告） |

**故意取舍（不是遗漏）**

1. **内部仓依赖只有 kit 一条**：`go.mod` 的直接依赖是 `pgx v5.11.0`（第三方驱动）+ `tellurion-kit v0.2.0`（鉴权机制，W3 接入 `v0.1.1` → `v0.1.4`，2026-11-10 随 `KT-13` 升 `v0.2.0`）；**contracts 零依赖**——R1 / R2 的 DTO owner 已裁 = **本仓**（裁决 ③，2026-10-25），本地镜像**不是「等契约发布就迁走」的临时态**：触发迁移的条件写死为「core 或 orchestration 出现 import analytics DTO 的 Go 代码」（HTTP 交互不算），成文在 `api-schema.md` §6.4，守卫 `TestUpstreamContractOwnerStaysLocal`（本仓源码零 contracts import）钉住。
2. **PG 是生产 Store，Memory 只做测试 / 无库本地装配**：启动时给了 DSN 就连接 + 迁移；空 DSN 会打 WARNING。`completed` 不可变由应用层 + DB 触发器双保险（ADR-0002）。
3. **R1 已落 ⇒ `ResultReader` 读的是持久读面**（2026-10-25，core B6-3 `8537ffd`）：`status` 的唯一权威是 `backtest_jobs.result_status`，缺 `status` 只剩「上游没升到 R1」一种含义，照旧 fail-closed、**不解析错误串**；URL / DTO / 端口方法集都没动（§9.7 R1 原先的预期成立）。~~残留两条偏差~~ **偏差① 已于 2026-11-10 结清**（core K4 / 裁决 ⑲：pending/running → 409 `run_result_incomplete`、failed → 409 `run_result_failed`、`result_status=invalid` 仍返 200 并由本仓映射 409 `run_result_invalid`；本仓按 code 与 `status` 双轨映射）；**偏差②（Migration 059 存量回填）登记为不可恢复的历史数据**，不再等代码修。
4. **R2 的 DTO owner 已裁 = 本仓（2026-10-25，裁决 ③）**：`GET /runs/{id}/portfolio-snapshot` / `/factor-exposures` 是 **interim wire 形状**（上游 artifact 面尚未由 core 定稿），但**消费端 DTO 的 owner 不再是「待定」**——留在本仓，触发迁移的条件见 `api-schema.md` §6.4。端口方法集与校验语义在真迁移时不变。
5. **sensitivity 的 points 由父汇总驱动（2026-10-25）**：`base_run_spec` 只带 `run_id` 锚点，网格交给 X5b；`points` 只能从 NULL 一次写满，缺 point 就整份失败（不补、不猜）。执行侧 worker 在 core（`cmd/worker`）：它按锚点恢复完整 RunSpec、用 core 引擎执行、把 K9 结论上报编排侧；本仓仍不执行回测。
6. **鉴权已接线（2026-10-25）**：kit `auth/httpadapter` + 本仓策略表，全端点 401/403/503 fail-closed（ADR-0003）；**2026-10-26 加 `service` 服务间角色**（ADR-0004，本仓 8 条端点全开；签发与分发不在本仓）。
7. **`Migrations()` 只返回副本**，没有「按版本号执行 / 回滚」——与 core / risk 同一取向（`docs/db-schema.md` §4）。

**自检（2026-10-25，W8）**：`gofmt -l .` 无输出；`go build ./...`、`go vet ./...`、`go test ./... -count=1` 全绿。带真库 + 真进程：PG 16.15（WSL）上 `ANALYTICS_TEST_DSN` / `ORCHESTRATION_TEST_DSN` 同时设置，`TestSensitivityEndToEndWithOrchestrationProcess` / `TestEndToEndWithPostgres` / `TestPGSensitivityBackfill` 全 `PASS`。测试覆盖：三值 fail-closed、`seed` 规则（nil / 0 / 上界）、同 seed 字节一致、`report_id` 各键敏感性、`completed` 不可变（含触发器直连）、Brinson / 因子恒等式（`1e-8`）、相关性 30 点边界与对角 1.0、导出确定性、13 个 wire code 与 503、PG 迁移幂等与真库 E2E、sensitivity 网格顺序 / 缺 point fail-closed / points 一次写满。

## 10. v2.0 目标增量（目标，非现状）

> 本节只记**本仓在 v2.0 中会多做什么**，是目标而非现状；现行行为以上文与三份契约为准。v2.0 的唯一目标真相在 `tellurion-docs:docs/design/v2-0-target-architecture.md`，本仓不复制其正文；施工只认 `tellurion:docs/TASKS.md` 的工单，所需 ADR 未 `Accepted` 前不得当成已批准，未触发不建设。（2026-11-30 首增；2026-12-01 下推补齐「位置 / 契约边界 / 依赖方向 / 验收指向」四要素）

- **位置（v2 目标）**：只读对照与参考实现——core 是运行时指标权威，本仓只做独立、可复核的参考与压力分析，不接管生产结果（ADR-039 / ADR-048）。v2.0 里本仓承担 16 组 `V-`、43 个 `I-` 点，是除 core 之外最多的一组：TCA、切片、压力与合成、WFA 记录核对、PBO/平台、影子对照都在本仓的**纯函数 + 报告**面。
- **本仓增量**：提供只读对照；启动动态路由后增加显式 `seed` 的压力检验（**2026-12-01 W4 已落**：见 §10.2，`internal/analysis/stress` 的块重抽样 / 场景库 / 风格化事实；动态路由本身仍在 core）。
- **对外契约边界**：DTO 冻结在本仓 `internal/analysis/model.go`（R1/R2 的 owner 已裁 = 本仓），**不依赖 `contracts`**；对外只有 `api-schema.md` 里那几条 HTTP，写入只限 `analysis.*`。v2 目标不新增跨仓形状，也不把 DTO 迁去 contracts——触发条件写死在 `api-schema.md` §6.4（core 或 orchestration 出现 import analytics DTO 的 Go 代码）。
- **依赖方向**：上游 `pgx` + `kit`（鉴权机制）；只读 core / `run` 与 data，不反向调用。v2 不改变——`TestUpstreamContractOwnerStaysLocal` 钉住「本仓源码零 contracts import」。
- **验收判据指向**：16 组 `V-` / 43 个 `I-` 点 / 28 条 `E-`，逐条见 §10.3。其中 V-15 的 6 个 `I-` 点全挂起（TSFM 未立 ADR），`E-V40-2` 的 `SkillReport` schema 腿**本仓已落（2026-12-04，见 §10.4）**；外仓腿（core 账本 / walkforward、risk、orch、kit）逐条登记在 `reports/v2/COVERAGE.d/`。
- **门禁关联**：P1c（策略间滚动相关性判定入口归本仓，ODR-075 D3；**已落 2026-11-30**，`POST /api/analysis/correlation` 增滚动判定）、P2a（规则 / HMM 确定性基线对照，仅启动动态路由时）、P2b。
- **不变边界**：不接管 core 指标权威；纯只读、无 `seed` 的随机禁止；不改回测结果。

### 10.1 2026-12-01 v2.0 W3 analytics 侧落地（现状）

> 本节记 W3 已落的**内部能力**（纯函数 + 报告渲染）；W3 未新增对外 HTTP 路由，验收走 `go test` 与 `reports/v2/` 证据。

| 工单 | 能力（`internal/analysis`） | 口径 id / 常量 | 证据 |
|---|---|---|---|
| I-V37.P1/P2/P3/P5/P6（E-V37-1/2/3） | `tca.go` / `tca_report.go`：消费 core 账本 `SlippageDecomposition` 镜像（wire 无成交价），逐笔透传**不重算**；arrival 未覆盖 ⇒ 整笔不可判定（ADR-048 D5）；分项不平 ⇒ 残差点名到笔；按标的 / 时段 / 算法 / 规模聚合、残差与行业归因、月度章节、改进前后对照 | `tca.notional-weighted.v1`；`MinTCASamples=5`；`TCABalanceToleranceBps=1e-6` | `reports/v2/E-V37-{1,2,3}/` |
| I-V24.P1–P5（E-V24-1~4） | `plateau.go`：网格预注册（轴值严格递增）、邻域统计 / 热力图、拒绝孤立尖峰；`pbo.go`：CSCV PBO 与门禁；OOS 相关性联动 | `plateau.neighborhood.v1`、`pbo.cscv.sharpe.v1`；`MinPlateauSamples=5`、`DefaultPBOSplits=10` | `reports/v2/E-V24-{1,2,3,4}/` |
| I-V25.P3/P5（E-V25-2） | `benchmark.go` 追加预注册指标表（封存指纹、封存后改口径拒绝）；`shadow.go`：ΔSharpe / ΔMaxDD / ΔTurnover / 容量 + bootstrap 区间与主指标 verdict | `shadow.delta.v1`；`MinShadowSamples=20` | `reports/v2/E-V25-2/` |
| I-V26.P1–P6（E-V26-1~3） | `slices.go`：切片定义版本化、按切片指标与 CI、小样本纪律、行业 / 风格 / 成本分解含显式残差、标准报告切片章节与交易清单、切片证据导出 | `slices.regime.v1`；`MinSliceSamples=20`；`SliceAttributionTolerance=1e-9` | `reports/v2/E-V26-{1,2,3}/` |
| I-V05.P3（E-V05-2） | `contribution.go`：数据源 / 因子的边际贡献（IC + CI、ΔSharpe / ΔMaxDD / ΔTurnover），样本不足标「不可判定」 | `contribution.marginal.v1`；`MinContributionSamples=20` | `reports/v2/E-V05-2/` |
| I-V27.P4（E-V27-2） | `wfa_record.go`：消费 core `pkg/backtest/walkforward` 的折叠计划，逐折记录请求 / 执行器回执 / 指标 / 交易 / 快照身份 / 折 hash；`VerifyWFARecords` 比对 plan / received / records / summary 四层，缺回执或改区间 / 参数 / 快照 hash / 折 hash / 汇总任一即 `ErrWFARecordMismatch`（不产报告）；身份未登记或缺 `dataset_snapshot_hash` 的折记 `unusable` 并写原因，不产指标 | —（本层无阈值：`completed` / `unusable`；折 hash = SHA-256(canonical JSON)） | `reports/v2/E-V27-2/` |
| I-V27.P5/P6（E-V27-3） | `wfa_summary.go` 由逐折记录重算 OOS 分布 / 95% CI（正态近似）/ 参数漂移 / 失效折；`wfa_diff.go` 把两次运行差异分成 `window_changed`（窗口 / 隔离带变化，退出结论对比）与 `result_changed`（同窗口下参数 / 快照身份 / 状态 / 指标 / 交易，逐字段 before→after），并给「好在哪 / 差在哪」与可疑折；`RollForwardWFARecords` 复用旧折只跑新折，`VerifyRollingRecompute` 逐折 hash 比对，不一致点名折与字段；旧折前缀改动即 `ErrWFARollingPrefixChanged`（拒绝复用、要求全量重算） | `wfa.diff.v1`；`wfa.oos.v1`；`DefaultWFADiffSharpeThreshold=3.0` | `reports/v2/E-V27-3/` |

**门禁（两套 `TestV2Evidence`）**：`internal/repoguard` 的 R-A~R-G 与 core / data / risk 同源，登记面为 `reports/v2/COVERAGE.md` + `COVERAGE.d/`；`internal/analysis` 的一套管报告含 E-ID、「实测」与生成方式，`metrics.json` 与渲染数字一致，E-ID 目录与代码内清单一一对应。重录走 `ANALYTICS_UPDATE_V2_REPORTS=1 go test ./internal/analysis -run <TestName>`，入库版本逐字节比对（漂移即红）。

**外仓腿（本仓未覆盖，`COVERAGE.d/w3-analytics-analysis.md` 逐条标注归属）**：`I-V37.P4`（core `pkg/marketimpact` + risk 回写审批）、`I-V24.P6`（orchestration 网格预算 / 缓存）、`I-V25.P1/P2/P6`（core `pkg/backtest` + strategy 的基线身份 / 口径锁定 / 晋级门）与 `I-V25.P4`（orchestration 影子任务）、`I-V26.P6` 的 core `pkg/risk` 消费腿、`I-V27.P1/P2/P3`（core `pkg/backtest/walkforward` 的折叠 / purge-embargo / 测试窗锁定）。

**边界（ADR-048）**：账本分解权威在 core `pkg/ledger`，本仓只聚合不重算；净值 / 回撤 / Sharpe 权威在 core `pkg/backtest/metrics`，本仓只做带 `metric_caliber_id` 的参考实现；改公式 = 新 caliber id。

### 10.2 2026-12-01 v2.0 W4 analytics 侧落地（现状）

> 本节记 W4 已落的**内部能力**（纯函数 + 报告渲染）。W4 唯一的对外契约变化是 montecarlo 载荷加 `usage` / `usage_note` / `caliber`（见 `api-schema.md` §1），其余能力走 `go test` 与 `reports/v2/` 证据。

| 工单 | 能力（`internal/analysis`） | 口径 id / 常量 | 证据 |
|---|---|---|---|
| I-V14.P1（E-V14-1/E-V14-2） | `stress/bootstrap.go`：`moving_block` 与平稳（Politis-Romano）块重抽样，块长无效 / 路径数越界 / 未知方法一律 400；`EvaluateSurvival` 按「回撤不越界且期末不跌破」统计数千路径生存率 | `stress.bootstrap.v1`、`stress.survival.v1`；`MaxStressPaths=20000`、`MinBootstrapSamples=2` | `reports/v2/E-V14-{1,2}/` |
| I-V14.P3 | `stress/regime.go`：按源序列 regime 时间轴做块内同 regime 抽取；标签缺版本 / 缺标签 / 期数不符 / 空标签 ⇒ **回退全样本并标 `Fallback` + 点名原因** | `stress.regime.v1` | `reports/v2/E-V14-1/` |
| I-V14.P4 | `stress/scenarios.go`：四类版本化场景（流动性枯竭 / 跳空 / 相关性上升 / 波动突变），参数闭集、窗口越界与缺版本拒绝，入参面板深拷贝 | `stress.scenarios.v1` | `reports/v2/E-V14-1/` |
| I-V14.P5 | `stress/facts.go`：五条风格化事实（均值 / 波动 / 超额峰度 / 左尾 q05 / 波动聚集）逐条判，任一不过即 `adopted=false` | `stress.facts.v1`；`MinFactSourceSamples=60` | `reports/v2/E-V14-1/` |
| I-V14.P2（E-V14-1） | `stress/garch.go`：GARCH(1,1) 与 GJR 的高斯 MLE + 条件波动路径生成，`EvaluateGARCHFacts` 把路径直接交给 `EvaluateFacts`。收敛判据写死在 `GARCHSpec`（单纯形直径 ≤1e-6、目标值相对差 ≤1e-9、迭代上限 400）；不收敛 / 落到无效域 / 持续性 ≥0.9999 / 样本 <100 期 ⇒ `IncompleteError`（`garch_convergence` / `garch_stationarity` / `garch_source_returns`），**失败不返回参数**。估计器口径不重写：收益 `statistics.LogReturns`、均值 `statistics.Mean`、无条件基线 `process.FitGBM` + `Diagnose()` 全部取自 kit | `stress.garch.v1`；`MinGARCHSamples=100`、`defaultGARCHMaxPersistence=0.9999` | `reports/v2/E-V14-1/`（含 GARCH/GJR 两行） |
| I-V14.P6（E-V14-3） | `montecarlo.go` + `report.go`：报告体自证用途（`usage` / `usage_note` / `caliber`）；`ValidateSyntheticUsage` 只放行 `stress_only`，调参 / 晋级用途入口 400 且不落报告；同参复现同一报告身份与字节 | `montecarlo.stress.v1` | `reports/v2/E-V14-3/` |
| I-V08.P5（E-V08-3） | `regime_study.go`：逐 regime 稳定性（样本量与 IS/OOS Sharpe），**只用 IS 选包**、OOS 段按 regime 路由并与规则基线比 ΔSharpe + bootstrap 区间；无增益 / OOS 不足 ⇒ `keep_rules` 并记录增量。**标签闭集**：入口校验未登记标签 ⇒ `invalidf`（点名标签 + 可选集合）；路由处取键同样带检查（`selected[label]` 与 `PackReturns[pack]` 都判存在），**不 panic、不回退默认包**（回退会把「参数包缺失」伪装成「用了别的口径」） | `regime.study.v1`；`MinRegimeSamples=20`、`RegimeStabilityTolerance=0.5` | `reports/v2/E-V08-3/` |
| I-V38.P3（E-V38-1） | `failure_regime_study.go`：版本化识别规则在 OOS 段的 TP/FP/FN/TN、误报率 / 漏报率；**段级判定**（`FailureEpisode`：失败段是否在 OOS 内被识别、识别时点与滞后、未识别时点名首期不满足项、特征不可得标「无法判定」）；特征缺失计入 `undetermined`；无 OOS 或零触发 ⇒ `refused` | `failure_regime.study.v1`；`MinFailureSamples=20`、误报 / 漏报上限各 25% | `reports/v2/E-V38-1/`；`go test ./internal/analysis -run 'TestFailureRegimeStudy|TestFailureRegimeStudyEpisodes' -v` |

**边界（合成数据）**：`internal/analysis/stress` 只生成与检验——不读上游、不写任何表、不进 HTTP 路由；合成数据**只许压力与风险边界**，不得进参数选择 / 调优 / 晋级（I-V14.P6 的拒绝点落在请求的用途字段上，不是文档里的一句劝告）。

**已交付（2026-12-01，`475be84`）**：`E-V06-2`（真实数据校准报告）落本仓 `internal/analysis/process_calibration.go`，取数走 `internal/upstream` 的校准适配器（身份面 → 进程内快照 → 跨重启 export），估计器一律取 kit `statistics/process`（`v0.6.0`）；产物 `reports/v2/E-V06-2/calibration.md` 附 `dataset_snapshot_hash` / `data_version` / `as_of` / `resolved_at`，身份 404 或 `data_version_registered=false` 时不产校准数字。`BenchmarkReader` 仍是 benchmark 语义，不作校准输入。

**外仓腿（本仓未覆盖）**：`I-V08.P1/P3/P4`（core `pkg/risk` 特征、滤波、路由）、`I-V38.P1/P4/P5`（core 特征与滞后确认 / 影子记录）、`I-V38.P2/P6`（risk 规则阈值登记与审计）、`I-V08.P2/P6`（kit `statistics/process` 的 Hawkes/HMM 腿）。

### 10.3 本仓承担的 `V-` 与验收判据指向（指针，2026-12-01 下推）

> 只列 **ID 与落点**，不复述判据正文：判据原文 / 失败条件 / 命令以 `tellurion-docs:docs/design/v2-0-implementation-design.md` §3 为准，落地状态以 `tellurion-docs:docs/design/v2-0-landing-rate.md` 为准。`E-` 取自该点 `验收` 列与 §3 矩阵 `绑定 I-` 列的并集。

| V | 本仓 `I-` 点 | 验收 `E-` |
|---|---|---|
| V-01 | I-V01.P3 | E-V01-3 |
| V-05 | I-V05.P3 | E-V05-2 |
| V-07 | I-V07.P3、P4 | E-V07-2 |
| V-08 | I-V08.P5 | E-V08-3 |
| V-14 | I-V14.P1 ~ P6 | E-V14-1、E-V14-2、E-V14-3 |
| V-15 | I-V15.P1 ~ P6 | E-V15-1、E-V15-2、E-V15-3 |
| V-24 | I-V24.P1 ~ P5 | E-V24-1、E-V24-2、E-V24-3、E-V24-4 |
| V-25 | I-V25.P3、P5 | E-V25-2 |
| V-26 | I-V26.P1 ~ P6 | E-V26-1、E-V26-2、E-V26-3 |
| V-27 | I-V27.P4、P5、P6 | E-V27-2、E-V27-3 |
| V-34 | I-V34.P5 | E-V34-3 |
| V-37 | I-V37.P1、P2、P3、P5、P6 | E-V37-1、E-V37-2、E-V37-3 |
| V-38 | I-V38.P3 | E-V38-1 |
| V-40 | I-V40.P4 | E-V40-2 |
| V-42 | I-V42.P2 | E-V42-1 |
| V-44 | I-V44.P5 | E-V44-2 |

### 10.4 技能诊断产物 `SkillReport` v1（现状，2026-12-04）

> `I-V40.P4` / `E-V40-2` 的 analytics 腿。契约正文在 `docs/api-schema.md` §8；本节只记分层与门禁。

| 层 | 落点 | 说明 |
|---|---|---|
| 产物契约 | `internal/analysis/skill_report.go` | `SkillReport`（schema id `analysis.skill_report` / 版本 `v1`）+ fail-closed `Validate`；拒绝缺技能身份 / 缺版本 / 缺 `run_id` / 未知终态 / 坐标缺项 / `succeeded` 无输出 / `failed` 无结构化原因 / `output` 与 `output_hash` 不一致 |
| 内容寻址 | `SkillOutputHash` | 输出负载的 sha256；`output` 与 `output_hash` 同时给时必须一致 |
| 登记门禁 | `internal/repoguard` 的 `TestV2Evidence` | 真实读取 `reports/v2/E-V40-2/report.md`：正文钉住 schema 身份 / 字段 / 两条拒绝路径；golden JSON 解成 `analysis.SkillReport` 后调生产 `Validate` |
| 统计门禁 | `internal/analysis` 的 `TestV2Evidence` | 同目录 `metrics.json` 的 `eid` / `caliber` + 报告正文的 E-ID /「实测」/「生成方式」 |

**边界**：本仓只做**产物契约与门禁**；`Validate()` 通过不证明某次技能已真实执行，也不证明输出正确。执行真实性归执行器回执，结论归证据账本。agent 侧只消费本契约，不复制第二份；跨仓 wire 共享面未裁决前不进 `tellurion-contracts`。

### 10.5 `LabelSpec` owner 纵切（现状，2026-12-06，V3.0 M0-01）

> 设计：`tellurion-docs:docs/design/v3-0-m0-implementation-design.md` §2.3 / §4.3 / §7.3。契约正文在 `docs/api-schema.md` §9，表结构在 `docs/db-schema.md` §1。

| 层 | 落点 | 说明 |
|---|---|---|
| 产物契约 | `internal/analysis/labelspec.go` | `LabelSpec` v1：**形状 / canonical / hash 的唯一实现在 contracts `research` v0.25.1**（本仓委托 `CanonicalBytes` / `Hash`）；本仓只保留 owner 侧策略（引用闭集、错误哨兵、`unknown_ref`）与 PG 存储。canonical 排除 `content_hash` 与 `created_at` |
| 不可变存储 | `analysis.label_specs` + `PG.RegisterLabelSpec` / `Memory` 同语义 | 主键 `(label_id, version)`、`content_hash` 唯一、`canonical TEXT` 原样存字节；只插不改，同键异 hash = `ErrLabelSpecConflict` |
| 内部端点 | `POST/GET /internal/research/labels[/{id}/{version}[/caliber]]` | 写面过鉴权与限流；读面按版本身份，绝不解析「最新版本」；caliber 只回引用 |
| 门禁 | `TestLabelSpecRegister` / `TestLabelSpecUnknownReturnDefinition` / `TestLabelSpecUnknownMetricCaliber` / `TestLabelSpecHashMismatch` / `TestLabelSpecNullableBenchmarkRef` / `TestLabelSpecHashExcludesServerFields` / `TestRestartRead` / `TestPGLabelSpecImmutable` / `TestLabelSpecCrossRepoGolden` | PG 腿真库跑（`ANALYTICS_TEST_DSN`）；跨仓 golden 证明 canonical/hash 与 contracts `research` 夹具逐字节一致；证据在 `reports/v3/M0-01/` |

**边界**：本仓只做**评估标签**（`rule_strategy_evaluation`）的产物契约与不可变存储，不做标签生成、训练/验证切分、purge/embargo 计算或模型训练；收益口径只**引用** core 的 WFA 指标（`core.walkforward.metrics/v1`），不复制算法（ADR-048 D1）。设计 §8 把 `research` 纯形状包归 `tellurion-contracts`，该包于 2026-12-06 **出现在 contracts 工作树但尚未提交 / 未打 tag**（`research/` 为未跟踪文件）⇒ 今天的 wire 形状仍是过渡期本地镜像；`TestLabelSpecCrossRepoGolden` 已证 canonical/hash 与其 golden 逐字节一致。tag 发布后按 §10.1 机械迁移，不提交 `replace` / `go.work`。
