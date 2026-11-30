# TASKS 归档 — tellurion-analytics（2026-11）

> **本文件是 `docs/TASKS.md` 的历史归档，进 git、不删除**。归档时间 2026-11-11；收录范围 = 截至 2026-11-10 已收口（✅）的任务原文与当时的施工记录，**逐字搬入、未改写**（原文件 frontmatter 留在新台账；任务标题与正文原样保留）。

> **检索方式**：按任务 ID `grep -n "<ID>" docs/archive/tasks-archive-2026-11.md`；按 commit `grep -n "<sha>" docs/archive/tasks-archive-2026-11.md`；索引表在本节下方，含 ID / 标题 / 收口日期 / commit / 证据链接。

## 检索索引

| ID | 标题 | 收口日期 | commit / 正文所记哈希 | 证据链接 |
|---|---|---|---|---|
| SVC-AN-G0 | 服务就绪门 G0：自有部署与本地启动（ADR-036） | 2026-10-26 | —（原文未记） | [原文](#SVC-AN-G0) |
| SVC-AN-G3 | core/UI 消费与 core 指标实现退役（ADR-036） | 2026-11-10 | —（原文未记） | [原文](#SVC-AN-G3)；[`docs/adr/0005-独立只读参考实现-core不迁移.md`](adr/0005-独立只读参考实现-core不迁移.md) |
| QT-43 | X4 分析服务（基准 / 归因 / 敏感性 / 蒙特卡洛） | 2026-11-10 | `dbe4c68`、`8537ffd`、`ca95f1e` | [原文](#QT-43)；[`ARCHITECTURE.md`](ARCHITECTURE.md) |
| SVC-AN-G1 | 服务就绪门 G1：版本化 · 错误模型闭合 · 幂等 · 分页 · 就绪探针（ADR-036） | 2026-11-07 | `f010606` | [原文](#SVC-AN-G1) |
| SVC-AN-G2 | 服务就绪门 G2：`analysis.*` 唯一 writer 与可重放迁移（ADR-036） | 2026-11-07 | —（原文未记） | [原文](#SVC-AN-G2) |
| SVC-AN-G4 | 服务就绪门 G4：纯函数口径 · 上游失败语义 · runbook（ADR-036） | 2026-11-07 | —（原文未记） | [原文](#SVC-AN-G4) |
| ANALYTICS-METRIC-DRIFT | 与 core 指标实现的漂移检测缺失（ADR-039 T2 前置） | 2026-11-11 | 见本条「施工记录」 | [原文](#ANALYTICS-METRIC-DRIFT)；[`../ARCHITECTURE.md`](../ARCHITECTURE.md) |
| AN-GRACEFUL-SHUTDOWN | 分析服务无优雅停机，SIGTERM 直接掐断在途请求 | 2026-11-12 | 见本条「施工记录」 | [原文](#AN-GRACEFUL-SHUTDOWN)；`tellurion-docs:docs/archive/odr/odr-072-audit-wave5-security-reliability-deps.md` |
| AN-REPORT-CONFLICT-409 | 写侧不可变冲突 `ErrReportConflict` 被误归 500 internal | 2026-11-12 | 见本条「施工记录」 | [原文](#AN-REPORT-CONFLICT-409)；`tellurion-docs:docs/archive/odr/odr-069-audit-wave2-core-architecture.md` |
| X-DEP-BUMP-CONSUMERS | 消费方依赖抬升（kit v0.5.0 / go 1.26.11）+ govulncheck 门 | 2026-11-12 | `19a2246`（pin）、回补见本条 | [施工记录](#X-DEP-BUMP-CONSUMERS) |
| ANALYTICS-CI-GATES | CI 起 PG 16 + 覆盖率门（库侧 9 条 SKIP→PASS；实测 77.1% → 门 72%） | 2026-11-13 | 见本条 | [原文与施工记录](#ANALYTICS-CI-GATES) |
| AN-SERVICE-PROBE-NAME | `SERVICE.md` 探针名 `/health` → `/healthz`（+ runbook 一处现状陈述） | 2026-11-13 | 见本条 | [原文与施工记录](#AN-SERVICE-PROBE-NAME) |
| ANALYTICS-V2-P1C-ROLLING-CORRELATION | 新策略与已有策略集的滚动相关性判定（v2 门禁 P1c） | 2026-11-30 | `4e4eaee` | [原文与施工记录](#ANALYTICS-V2-P1C-ROLLING-CORRELATION) |

---

## 原文归档（逐字）

# TASKS — tellurion-analytics 未完成项

> 本仓**唯一**任务台账。跨仓任务只在 §二 留指针，**不镜像正文**（双写必然漂移）。
> 状态：`⬜ 待做` / `🔶 进行中` / `⛔ 阻塞（有未解除前置）` / `✅ 完成（附日期）`
>
> **台账终扫（2026-11-10）**：任务标题带 `⬜` / `🔶` / `⛔` 的 = **0 条**；正文旧标记以标题与最新「收口记录」为准。**无开放项**。挂起：K7「`RegisterBenchmark` 零生产调用」（`⏸`，重开条件 = 出现基准写消费者时另立单）。
> 每张单六字段（① 目标 ② 上下文 ③ 要求 ④ 约束与非目标 ⑤ 验收 ⑥ 边界），判据见 `tellurion:AGENTS.md` §8.5。
> 完成即标 ✅（附日期）并移入 `docs/archive/TASKS-YYYY-MM-DD-archived.md`；本文件只留未完成项。

> **第三轮裁决指针（2026-10-25）**：⑪ R3 **终态 = 执行侧装配**（core worker 用 `run_id` 锚点从 `backtest_jobs` 回源），本仓 `base_run_spec={run_id}` 是终态、不是 interim ⇒ 该项可标 ✅；⑲ R1 读面改**结论态放行**（pending/running 409 `run_result_incomplete`、failed 409 `run_result_failed`、404 只给不存在）**改在 core**，本仓 wire 码已就绪。正文见 `tellurion:docs/design/qt-decoupling/cross-repo-decision-record-2026-10-25.md` §五。

---


## 一、本仓任务

> **约定变更（2026-10-21）**：原「占位仓不写正式六字段任务单」作废——X 线任务单已展开为本仓正式任务（见下）。M5/M8 开工前置不变。

<a id="SVC-AN-G0"></a>
### SVC-AN-G0 · 服务就绪门 G0：自有部署与本地启动（ADR-036）[P0] ✅（2026-10-26）

- **① 目标**：本仓作为读侧分析服务，能独立构建、启动、被健康检查。
- **② 上下文**：ADR-036 定本仓为服务；今天有 `cmd/analyticsservice` + `analysis.*` 5 表 + 8 端点，但无 `Dockerfile` / `deploy/`，core 侧零调用方。
- **③ 要求**：新增 `Dockerfile`（多阶段、非 root、`curl`、`HEALTHCHECK /healthz`）；新增 `deploy/compose.yaml`（`ANALYTICS_DATABASE_DSN`、`ANALYTICS_CORE_URL`、`ANALYTICS_DATA_URL`、`ANALYTICS_ARTIFACT_URL`、`ANALYTICS_ORCHESTRATION_URL`、`JWT_SECRET`；端口 `:8087`）；补 `config/` 或 env 说明；README 写单仓启动命令。
- **④ 约束与非目标**：不改分析逻辑与 schema；不接 core 消费（G3）；不引入 K8s；不把 core `pkg/backtest/metrics` 复制进本仓。
- **⑤ 验收**：`docker compose -f deploy/compose.yaml config` 通过；单仓启动后 `GET /healthz` 200；无 `replace` / `go.work`。
- **⑥ 边界**：只改本仓 deployment；core 侧消费由 `SVC-AN-G3` 跟踪。

> **施工记录（2026-10-26）**：
> - **落点**：`Dockerfile`（多阶段、非 root、`curl`、`HEALTHCHECK curl -fsS http://127.0.0.1:8087/healthz`）、`deploy/compose.yaml`（服务名 `analytics`、`:8087`、五个 `ANALYTICS_*` 变量 + `JWT_SECRET`、`healthcheck`）；README 补单仓直跑与 compose 启动命令。
> - **验收（真实输出）**：`docker compose -f deploy/compose.yaml config -q` → exit 0；`git ls-files Dockerfile deploy/compose.yaml` → 2 行（各 1 行）；`go build ./...` / `go vet ./...` / `go test ./... -count=1` 全绿（4 包，`cmd/analyticsservice 0.056s`、`internal/analysis 0.072s`、`internal/httpapi 0.096s`、`internal/upstream 0.083s`）；`gofmt -l .` 空。
> - **破坏验证（编排腿，实测订正）**：派发原文指定的「删掉 `services.analytics.build.context`」**不会红**——Compose 允许 build 省略 context（默认 `context: "."`），且本服务还带 `image:`，`config -q` 仍 exit 0（已实测）。改用等价的编排破坏：临时加 `depends_on: missing-svc` → `config -q` 退出 1（`service "analytics" depends on undefined service "missing-svc"`）→ 逐字节还原后复绿（exit 0，SHA256 一致）。
> - **审查修复（2026-10-26，`/healthz` 探针缺失）**：`Dockerfile` / compose 的 `HEALTHCHECK` 打 `http://127.0.0.1:8087/healthz`，但 `internal/httpapi` 没有该路由（8 个业务端点之外全走 `"/"` 兜底）⇒ **容器永远 unhealthy**。修复：`cmd/analyticsservice/main.go` 抽出 `newMux(api)`，在 `httpapi` 之外注册公开 `GET /healthz`（显式判方法，`非 GET` → 405；探针不带鉴权，只报进程在监听，不报上游依赖）；新增 `cmd/analyticsservice/main_test.go`（GET 200 `ok`+content-type、POST 405、业务路径原样委托）；`docs/api-schema.md` frontmatter `verified-by` 与 §1 同步登记「进程探针不属于 8 端点契约」。
> - **破坏验证（探针腿，逐字节还原）**：把注册行改成 `mux.HandleFunc(healthzPath+"-off", …)` → `go test ./cmd/analyticsservice -count=1` 红（`GET /healthz = 404, want 200`；`POST /healthz = 404, want 405`）→ 从备份还原、SHA256 `D3C67B49…9297D1F` 一致 → 同一命令复绿（`ok … 0.056s`）。
> - **容器实测（daemon 本轮可达，订正上一条「不可达」陈述）**：`docker build -t tellurion-analytics:g0-verify .` 成功；以临时容器起（`ANALYTICS_*` 指向临时 PG）后 `curl -sS http://127.0.0.1:8087/healthz` → `200 ok`，`docker inspect -f '{{.State.Health.Status}}'` → `healthy`。
> - **如实登记**：未引 `contracts`（`go.mod` 仍只 pgx + kit）；未改分析口径与 core `/report`；token 签发/分发仍在 core / kit（G3 前置，跨仓腿）；未做 core → 本仓的真实调用链（G3 未开工）。

<a id="SVC-AN-G3"></a>
### SVC-AN-G3 · core/UI 消费与 core 指标实现退役（ADR-036）[P1] ✅（2026-11-10 撤销/关闭：主任裁决 A，见 ADR-0005）

> **2026-11-10 主任裁决 A（关闭本单）**：本仓定位为「独立只读分析服务 / 参考实现」，core 不迁移 `pkg/backtest/metrics` / `reporting`（`SVC-CORE-AN-RETIRE` 结论 = 保留并冻结）；本单从 open 项撤销，不再以「有消费者」为验收目标。K7（`RegisterBenchmark` 零生产调用）**挂起**并保留登记，不伪造消费者。成文见 [`docs/adr/0005-独立只读参考实现-core不迁移.md`](adr/0005-独立只读参考实现-core不迁移.md)。

- **① 目标**：至少一个真实消费者通过 HTTP 调用本仓；core 的重复指标/报告实现退役。
- **② 上下文**：本仓 8 端点已实装，但 core 零调用方；core `cmd/analysis` 仍直接算 metrics/reporting；本轮 S1 不依赖本仓，所以 G3 允许后置。
- **③ 要求**：先确认消费者（core 报告面或 UI）；core 加 HTTP 客户端；同一 run 的本仓结果与 core 现有结果对拍；切读后删 core `pkg/backtest/metrics` / `reporting` 的重复实现（保留引擎自用最小面）。
- **④ 约束与非目标**：不在没有消费者时宣称 G3；不搬回测引擎；不把 `analysis.*` 表迁回 core。
- **⑤ 验收**：core/UI 至少一条真实调用链；同 run 指标一致；core 重复实现删除；`analysis.*` 唯一 writer 是本仓。
- **⑥ 边界**：本仓只保证读侧计算；core 代码删除归 **`SVC-CORE-AN-RETIRE`** 跟踪——条目**已在 core 立单**（2026-10-26 同日补，`tellurion:docs/TASKS.md:148`「六之二、退役执行单」，串行第 8；判据 = B 组材料 §4.5）。⚠️ core 台账 `:26` 那句「不再各自立单」已在同日被 `:28` 推翻，别按旧句判断「这单不存在」。

> **⛔ 开工前置复核（2026-10-26，未开工）**：
> - **无消费方，停写条件不成立**：audit P0-2 实测 core **零调用方**，core 仍在 `cmd/analysis` 直接算指标/报告；没有消费者就无法按 ④「不在没有消费者时宣称 G3」开工。
> - **token 跨仓分发未落**：本仓只校验 token，签发与分发在 core / kit；跨仓腿未闭合。
> - **R1 残留**：~~读面「结论态放行」改在 core（第三轮裁决 ⑲），本仓 wire 码就绪但 core 侧未切。~~ **2026-11-10 已切**：core K4 落地三态码（404 `run_not_found` / 409 `run_result_incomplete` / 409 `run_result_failed`），本仓 `ResultReader` 按 code 映射（不解析文案）；本仓 wire 三态因此首次全量可达。
> - **如实登记**：`go.mod` 无 `tellurion-contracts`，本轮未引入；未动 core `/report` 与分析口径。
>
> **2026-11-09 调用方腿（`SVC-ORCH-G1` 全量 R5 的跨仓部分）**：本仓是 orchestration 的调用方（`POST /api/runs/parents`、`GET /api/runs/parents/{id}`）。`internal/upstream` 新增 `NewSensitivityQueueWithToken`（旧构造函数保留 = 空 token），`cmd/analyticsservice` 新增 `-orchestration-token` / `ANALYTICS_ORCHESTRATION_TOKEN`（缺省读 `ORCHESTRATION_SERVICE_TOKEN`）；`docker-compose.services.yml` 注入空占位。门禁：`go build ./...` / `go vet ./...` / `go test ./... -count=1` 全 0。**token 签发与分发仍不在本仓**（同 ④）。

> **⛔ 前置复核（2026-11-10，仍未开工）**：`tellurion` 非测试 Go 文件对 `analytics-service` / `ANALYTICS_URL` / `8087` **零命中** ⇒ core 仍无 HTTP 消费者；同轮 core `SVC-CORE-AN-RETIRE` 收口结论 = **保留并冻结**（`pkg/backtest/metrics|reporting` 生产 import 恰 3 条、冻结快照护栏），并明确 K7「analytics 的 `analysis.benchmarks` 生产写者为 0」未解除 ⇒ ③「core 加 HTTP 客户端 + 切读」与 ⑤「core 重复实现删除」均不成立。本单按 ④「不在没有消费者时宣称 G3」**如实维持 ⛔**，不硬翻。

<a id="QT-43"></a>
### QT-43 · X4 分析服务（基准 / 归因 / 敏感性 / 蒙特卡洛）[P1] ✅（2026-11-10 收口）

> **迁入说明（2026-10-21）**：本单自 core 仓 `tellurion:docs/TASKS.md`「五、X 线」迁入（任务台账批量重分布：X 线单展开到各服务仓为正式六字段单，「占位仓不写正式任务单」旧约定同时作废）。六字段正文逐字保留、不改写；core 侧同号条目已改为指针。
>
> **M8 前置完成（2026-10-22）**：接口对表见 [`ARCHITECTURE.md`](ARCHITECTURE.md) §9。开工前先读 §9.1 的六条前置事实——结果读取面无 K9-correct 持久读路径（F1）、Brinson / 因子归因缺 holdings / 暴露输入（F2）、sensitivity 依赖 QT-44（F3）、基准面依赖 X1b（F4）、指标不得重算（F5）、`seed=0` 不等于 time-based（F6）。另：② 里「benchmark/attribution 仅一行注释」经实测订正——设计引的那行其实是 cache warming 注释，BE-05/BE-06 生产代码 **0 命中**（§9.1「零实现核对」）。~~本单仍 ⬜：对表是开工前置，不是实现；R1 / R2 / R3 未落地前 X4a / X4b / X4c 各自阻塞。~~（2026-10-23 订正：代码可按消费端端口先行落盘，R1/R2/R3 只决定「谁提供 reader」，不阻塞本仓——见下「施工记录」与 `ARCHITECTURE.md` §9.8。）
> 对表自检（2026-10-22，基线 `dbe4c68`）：35 条 core `path:line` 按 HEAD 逐条命中；C 组 8 端点 / 13 错误码与 `api-schema.md` 双向一致；破坏验证三腿（改错行号 / 删一行端点 / 删一个错误码）各自红，还原后绿。

- **① 目标**：补齐 BE-05/BE-06 的真实缺口，且分析只读 run 结果、零 import 引擎。
- **② 上下文**：`analytics-service-design.md`（D21）；回测族 grep benchmark/attribution 仅一行注释；MC/bootstrap 全无；`mc_runs.seed` 必填。
- **③ 要求**：① 搬现有 metrics/compare/correlation/export；② 新增基准对比 + Brinson/因子归因；③ 参数敏感性（网格）+ 蒙特卡洛/bootstrap（seed 留痕）；④ 只按 `run_id` 拉结果；⑤ `analysis.*` schema 唯一 owner。
- **④ 约束与非目标**：纯函数 + 只读；不 import `pkg/backtest`；不在分析层做交易决策。
- **⑤ 验收**：同一 run + 同一 seed 两次分析结果一致；归因分项和 ≈ 总收益（容差写明）；缺 seed 直接拒绝。
- **⑥ 边界**：只做分析与指标；报表呈现归 UI 仓。

#### 施工记录（2026-10-23，施工 ①：X4a~X4d 代码落盘）

**已落**

- 计算面：metrics / benchmark / attribution / montecarlo / correlation 五类纯函数 + 导出，口径与 core 同式；Brinson-Fachler 恒等式与因子归因 residual 用单测钉在 `1e-8`。
- 报告身份：`report_id = hash(run_id, analysis_type, params_hash, input_hash, seed, metrics_version)`，域标签 `tellurion.analysis_report_id.v1`；同键重放字节一致。
- 端口：`ResultReader` / `BenchmarkReader` / `HoldingsProvider` / `FactorExposureProvider` / `SensitivityQueue`（消费端定义，不 import 上游）。
- Store：`Memory`（单锁 + 出库深拷贝 + `completed` 不可变）；DDL 5 表落 `internal/analysis/ddl.go`（`Migrations()` 副本）。
- HTTP：8 端点 + 严格解码 + 13 词错误码（含 503 `dependency_unavailable`）；`cmd/analyticsservice` 回环进程入口。
- 测试：`internal/analysis/*_test.go` 与 `internal/httpapi/api_test.go`，覆盖三值、seed 规则、幂等、恒等式、30 点边界、导出确定性、wire code。

**未落（后续施工项；2026-10-24 施工 ② 的结清情况见下一条记录）**

1. **PG Store + 启动迁移执行**：`ddl.go` 已定稿，缺连接装配与启动执行（`Memory` 暂替）。
2. **上游读取端口接线**：`ResultReader`（依赖 R1 的 K9-correct 读取面）、`BenchmarkReader`（R4 / X1b 或 interim adapter）、`HoldingsProvider` / `FactorExposureProvider`（R2 artifact 形状冻结后迁 contracts）。
3. **sensitivity 逐点回填**：`SensitivityQueue` 只提交；`analysis.sensitivity_runs.points` 与完成态推进依赖 QT-44（R3）。
4. **鉴权**：QT-50 ④ 统一面（R6）；当前进程仅回环监听。
5. **PDF 导出**：**R5 已裁（2026-10-24）= 非目标**，只承诺 html / csv。
6. **契约迁移**：本地 DTO 镜像待 `tellurion-contracts` 发布 `analysis` 包后迁走。

**验收现状**：⑤ 的三条（同 run + 同 seed 两次结果一致、归因分项和 ≈ 总收益、缺 seed 拒绝）已在单测层面成立；**端到端**验收（真实 run + 真实基准 + 真实 DB）待上述 1/2 接线后才可执行，故本单保持 🔶。

#### 施工记录（2026-10-24，施工 ②：PG 与上游读取端口接线）

**已落**

1. **PG Store + 启动迁移**
   - `internal/analysis/pgstore.go`：`OpenPG` / `PG.Migrate`（单事务按序执行 `Migrations()`，可重入）/ `Store` 五方法；语义与 Memory 对齐（completed 同键同内容 = no-op，异内容 = `ErrReportConflict`；pending/running 可推进）。
   - `completed` 不可变：应用层先判断 + **DB 触发器** `reports_completed_immutable` 兜底（绕过程序直接 `UPDATE` 也被拒，SQLSTATE 55000）。理由与取舍见 `adr/0002-报告不可变由PG触发器兜底.md`。
   - `cmd/analyticsservice`：`-dsn` / `ANALYTICS_DATABASE_DSN` 有值 → 连接 + 启动迁移 + PG Store；空值 → Memory（仅本地/测试，启动日志打 WARNING）。`CHAR(64)` 列读取用 `rtrim`，避免短值被空格污染。
2. **上游读取端口**（`internal/upstream`；端口定义不变，只加适配器）
   - `ResultReader`：`-core-url` / `ANALYTICS_CORE_URL` → `GET /api/backtest/{id}/report`。K9 三值原样映射；**缺 `status` 的异步结果一律 409 `run_result_incomplete`**，不解析错误串。R1 的专用 K9-correct 持久读面尚未落地，故这是 interim 适配器（`ARCHITECTURE.md` §9.7 R1）。（**2026-10-25 更新**：R1 已由 core B6-3 落地，本仓已换面——本行是当时的状态快照，见「R1 换面」记录）
   - `BenchmarkReader`：`-data-url` / `ANALYTICS_DATA_URL` → X1b `GET /datasets/resolve` + `GET /datasets/{hash}`；`adjustment` 按登记口径传入，回包 basis 不一致即 `benchmark_data_unavailable`（不用价格指数冒充全收益）。
   - `HoldingsProvider` / `FactorExposureProvider`：`-artifact-url` / `ANALYTICS_ARTIFACT_URL` → interim artifact 面 `GET /runs/{id}/portfolio-snapshot`、`GET /runs/{id}/factor-exposures`；404 / 空体 → `run_result_incomplete` 并点名缺哪个输入。R2 的 owner / 形状未裁，DTO 仍是本地临时镜像，冻结后迁 contracts。
   - 未配置 URL 的端口保持 nil，对应端点仍 503 —— fail-closed 语义未变。
3. **真库端到端**
   - 命令：`ANALYTICS_TEST_DSN='postgres://postgres:postgres@127.0.0.1:5432/tellurion_analytics_test?sslmode=disable' go test ./... -count=1`（PG 17.5）。
   - 覆盖：同 run 两次 metrics 字节一致；同 run + 同 seed 两次 montecarlo 同一 `report_id` 且报告字节一致；缺 seed → 400 `seed_required`；因子归因 `Σcontributions + residual == total_return`（容差 `1e-8`）；Brinson `Σ分项 == total_return - benchmark_return`（同容差）；基准走 X1b；报告落 PG 后由**另一条连接**读回（排除进程内缓存）。
   - 另：PG 集成用例覆盖迁移幂等、completed 不可变（含触发器直连验证）、seed 的 NULL vs 0、benchmark 最新登记、归因 / MC 的同键冲突。
   - **破坏验证**：把 `ResultReader` 的缺 `status` 分支改成「当作 completed」→ `TestResultReader_K9Mapping/missing_status_fails_closed` 红（`want IncompleteError, got <nil>`）；用备份逐字节还原（文件 SHA-256 改前/还原后同为 `8EE5D88FED09EE50D66061E8FB1ACF9CD7A238937DCBD2B691EE255A30527FD3`）后同一用例绿。

**未落（如实登记，不算完成）**

1. **sensitivity 逐点回填**：`SensitivityQueue` 仍只提交；`analysis.sensitivity_runs.points` 与完成态推进依赖 G7 的 X5b（`tellurion-orchestration` QT-44：等父端点/W6）。按派发要求「不到就停」，本次不预设载荷形状。（2026-10-25 W8 已结清，见下方施工记录）
2. **R1 的 K9-correct 持久读面**：core 侧尚未落地；当前适配器对同步结果可用、对无 `status` 的异步结果 fail-closed。R1 落地后只换 URL/路径，端口与 DTO 不变。（**2026-10-25 R1 换面已结清**，见下方「R1 换面」记录：实际连 URL 都没换。）
3. **R2 artifact 形状与 owner**：wire 形状仍是本地临时镜像，未迁 contracts。
4. **PDF 导出**：**R5 已裁（2026-10-24）= 非目标**，只承诺 html / csv。
5. ~~**鉴权（裁-15，2026-10-25 已定，可开工）**~~ **✅ 已落（2026-10-25，W3）**：QT-50 ④ 的服务侧腿。口径：kit `v0.1.1` 的 net/http 适配（非 gin 中间件）；policy 表：6 个 `POST /api/analysis/*`（计算并落报告）= trader，`GET /api/analysis/reports/{id}` 与 `/export` = viewer；无 secret + 回环 = 开放，无 secret + 非回环 = **拒绝启动**。`AuthStatus = "enforced"`，原 `TestAuthNotWiredCurrentState` 已翻转成 401/403 断言。
   - **出站服务间凭证（裁-17 定稿，2026-10-25）**：三个 upstream reader 已支持 `Bearer`，装配项 `-core-token` / `-data-token` / `-artifact-token`（env `ANALYTICS_CORE_TOKEN` / `DATA_SERVICE_TOKEN` / `ANALYTICS_ARTIFACT_TOKEN`；artifact 缺省复用 core token）。**空值不发 Authorization**（回环 + 无 secret 的开发态仍免密）。上游用 **`service` 角色**长期 token（**不是** `trader`）；本服务作为被调用方暂无 `service` 需求（worker 未落）。
6. **契约迁移**：`tellurion-contracts` 的 `analysis` 包未发布，本地 DTO 镜像未迁走。

**验收现状**：⑤ 三条判据已在**真库 E2E** 层成立（不再是仅单测）；本单保持 🔶 —— sensitivity 逐点回填、R1/R2 契约化、鉴权仍未落（PDF 已裁为非目标），不写成已完成。（其中 sensitivity 逐点回填已由 2026-10-25 W8 结清）

#### 施工记录（2026-10-25，施工 ③：QT-43 收口——R1/R2 契约化 + 鉴权现状登记）

> 依据：R5（PDF）已裁为非目标（2026-10-24），本次只结剩余两项，不碰渲染器。

**已落**

1. **R1/R2 契约化（本地镜像 v1）**
   - `internal/analysis/upstream_contract.go`：`UpstreamContractVersion = "v1"` + 三个校验器 —— `validateResultContract`（R1：`status` 必须是 K9 三值，缺失 / 未知即 `409`，**不解析错误串**）、`validatePortfolioSnapshot`（R2 Brinson）、`validateFactorExposures`（R2 因子）。
   - 接进调用链：`requireResult`（所有读结果的端点）与 `Service.Attribution`。**校验点前移到算 `input_hash` 之前** —— 缺 `dataset_hash` 时同键会复用旧报告，只在计算函数里拦是不够的。
   - 新增必填项（旧实现只查 `holdings` / `factors` 非空）：`holdings.dataset_hash`、`factor_exposures.dataset_hash`、`benchmark_sector_weights`、`benchmark_sector_returns`。理由：前两者进 `input_hash`（缺了假复用）；后两者缺失会被静默按 `0` 算出一份「看起来正常」的归因。
   - 形状钉死：`TestUpstreamContractWireShape` 用 golden JSON 往返比对三个 DTO；`TestUpstreamContractArtifactFailClosed` 逐项钉必填；`TestServiceAttributionRequiresArtifactDatasetHash` 钉「拒算且不落库」。
2. **`run_result_incomplete` 机器可读**
   - `errorBody.Missing`（`omitempty`）：只有 `run_result_incomplete` 带，原样透出 `IncompleteError.Missing`；其余错误码不带。
   - `IncompleteError` 拆成 `Missing`（稳定标识，进 wire）+ `Detail`（人读定位，**不进 wire**）。原先混在 `Missing` 里的人读后缀（`"equity_curve of r2 (need >= 3 points)"`、`"K9 status (...)"`）已拆开，`missing` 现在是**闭集**（`api-schema.md` §6.3，12 个取值）。
   - 用例：`TestIncompleteErrorCarriesMissingField`（400/409 侧断言 `missing=portfolio_values`）。
3. **鉴权现状登记**
   - `internal/httpapi/auth_status.go`：`AuthStatus = "unwired"`；`TestAuthNotWiredCurrentState` 是**可执行锚点** —— 无凭证与伪造 `Bearer` 均断言 `200`，接线鉴权时该用例转红，届时改写而非删除。
   - `api-schema.md` 新增 §7（现状 / 安全边界 / 接线清单），并把 §2 的 401 / 403 两行显式标成「目标态，当前未实现」—— 不让人把目标当现状。
4. **契约文档**
   - `api-schema.md` §6（新增）：R1 结果面 / R2 artifact 面的字段表、必填项、版本策略（加字段 = MINOR，改名 / 删字段 = breaking）、fail-closed 规则；§6.3 是 `missing` 的唯一词表。
   - `api-schema.md` §1 / §4 与 `ARCHITECTURE.md` §8 / §9.7 R5：PDF 记为**已裁非目标**，三处口径一致。

**破坏验证（本次）**

- 改坏：`PortfolioSnapshot.DatasetHash` 的 wire tag 由 `dataset_hash` 改成 `dataset_hash_v2`（`internal/analysis/model.go`）。
- 应红：`go test ./internal/analysis -run TestUpstreamContract -count=1` → `FAIL's TestUpstreamContractWireShape/R2_portfolio_snapshot`，diff 显示重编码后多出 `"dataset_hash_v2":""`、少了 `"dataset_hash":"h1"`。
- 还原：备份逐字节拷回；`model.go` SHA-256 改前 / 还原后同为 `C5C63B682CF57529B5F55162CB9272A0CA9B63A08FC724492E91CDCCB5AAD0DA`。
- 应绿：同一命令 → `ok tellurion-analytics/internal/analysis`。

**未落（如实登记，不算完成；本单仍 🔶）**

1. **R1 的 K9-correct 持久读面**：核心在 core 侧（`ARCHITECTURE.md` §9.7 R1），本仓仍是 interim 适配器（读 core 现有 report 端点）。本次只是把**消费端形状与失败语义**冻结成 v1，不等于 R1 落地。（R1 已于 2026-10-25 结清，见下方「R1 换面」记录）
2. **R2 artifact 的 owner 与最终形状**：本次冻结的是「本仓读它」的契约版本。
   > **✅ owner 已裁（2026-10-25，主任口径）**：**owner = 本仓（analytics），不迁 contracts**；DTO 继续留在 `internal/analysis/model.go`，触发迁移的条件写死为「**core 或 orchestration 出现 import analytics DTO 的 Go 代码**」（HTTP 交互不算）。裁决全文见 `tellurion:docs/design/qt-decoupling/cross-repo-decision-record-2026-10-25.md` ③。
   > **依据（实测）**：contracts `docs/adr/0001-契约只增不破且零实现.md` 决策 ① 原文「**本仓只放被 ≥2 个仓使用的类型 / 接口 / 错误 / 常量**」；实测 core 对 `tellurion-analytics` 的 import = **0 处**（core 内 26 处 `PortfolioSnapshot` / `FactorExposure` 命中**全是 core 自己的私有符号**，core 内 `AnalysisReport` 零命中）；orchestration 与本仓的交互**只经 HTTP**（`internal/upstream/sensitivity.go` 走 `POST /api/runs/parents`）⇒ **没有第二个使用方**；contracts 仓当前包清单实测只有 `dataprotocol` / `domain` / `engine` / `fees`，**无 `analysis` 包**。
   > **口径不变**：`internal/analysis/upstream_contract.go` 的 `UpstreamContractVersion = "v1"` 与三个校验器（`validateResultContract` / `validatePortfolioSnapshot` / `validateFactorExposures`）语义**不动**；将来真迁时**端口方法集与校验语义不变**。
   > **✅ 已成文 + 有守卫（2026-10-26 H6）**：触发条件写进 `api-schema.md` **§6.4**；守卫 `TestUpstreamContractOwnerStaysLocal`（本仓零 contracts import）+ `TestUpstreamContractMigrationTriggerDocumented`（§6.4 在位且含两个要素）。
3. **sensitivity 逐点回填**：`SensitivityQueue` 仍只提交，`analysis.sensitivity_runs.points` 与完成态推进依赖 QT-44（等父端点/W6）。（2026-10-25 W8 已结清）
4. **鉴权**：本次只做**现状登记**（常量 + 可执行锚点 + 文档），**未接线任何鉴权中间件**，不产出 401 / 403；安全边界仍是回环监听。
5. **PDF**：非目标，不做。

**验收现状**：`go build ./...` / `go vet ./...` / `go test ./...` 全绿（输出见提交说明）；⑤ 三条判据维持真库 E2E 层成立。本单保持 🔶，原因已从「R1/R2 契约化 + 鉴权」收窄为「R1 持久读面、R2 owner / contracts 迁移、sensitivity 回填、鉴权接线」。

#### 施工记录（2026-10-25，W3：鉴权接线）

**已落**

1. **机制接 kit**：`internal/httpapi/auth.go` 的 `Authorizer` 由 `NewAuthorizer(*auth.TokenService)` 实现，内部走 kit `v0.1.1` 的 `auth/httpadapter`（Bearer → `Parse` → 拒 `kind!=access` → 校验 subject；角色 any-of）；`requireAuth` 三态：未装配 503、无凭证/坏 token 401、越权 403。
2. **策略表**：`internal/httpapi/policy.go`——6 个 POST = trader，2 个 GET = viewer；路由注册与策略表同源（`routes()`），`New` 逐个包 `requireAuth`。
3. **现状登记翻转**：`AuthStatus = "enforced"`（原 `unwired`）；`TestAuthNotWiredCurrentState` 改写为 `TestAuthEnforcedCurrentState`（无凭证/坏 token 401、6 个 POST viewer 403、trader 可执行、viewer 可读），**不是删除**。
4. **守卫**：`TestRouteTableEqualsPolicyTable` 双向对拍 8 条路由 ≡ 8 条策略。
5. **启动闸**：`cmd/analyticsservice` 新增 `-jwt-secret` / `JWT_SECRET` 与 `-insecure-exposure` / `AUTH_INSECURE_EXPOSURE`；`DecideStartup`——有 secret 开鉴权，无 secret + 回环 = 开放，无 secret + 非回环 = 拒绝启动。
6. **依赖登记**：`github.com/ruoxizhnya/tellurion-kit v0.1.1`。
7. **文档同笔**：`api-schema.md` §2/§7/头部、`ARCHITECTURE.md` §9.4/§9.7 R6/§9.8、ADR-0003 + 索引。

**破坏验证**

删掉 `internal/httpapi/policy.go` 的 `GET /api/analysis/reports/{id}/export` 条目 ⇒ `TestRouteTableEqualsPolicyTable` 红（route 8 vs policy 7）、`TestAuthEnforcedCurrentState` 红（该路由无凭证期望 401 实得 403）；逐字节还原（`sha256 21E9FEF1…`）后两条复跑绿。

**验收**：`go build ./... && go vet ./... && go test ./... -count=1` 全绿。

> **订正（2026-10-25，随 kit `KT-11` / `v0.1.4`）**：上面第 1、6 步写的「kit `v0.1.1`」是**当时的 pin**，今天已升到 `v0.1.4`。
> 升的理由不是「策略表要用 `service` 角色」（`Authorize` 是角色串精确 any-of，`v0.1.1` 就够），而是**同一条 token 过不过得了 `Authenticate`**：
> `v0.1.1` 无条件要求 `claims.UserIDInt64()`，而裁-17 口径的 `sub=service:<repo>` 非数字 ⇒ 服务 token 在进入本仓策略表之前就 401。
> 本仓守卫用例用 `IssueTokens` 签**数字 subject** + `role=service`，因此它当时绿、并不能证明生产形状走得通——详见「QT-43 未落项」第 2 条。
> **本轮验收边界**：写这笔时本机无 Go 工具链（`go` 不在 PATH），上述 `go build/vet/test` 结论**未在本机复跑**；升 pin 这笔的证据取 CI 退出码。
> ⚠️ **2026-10-26 复测订正**：「无 Go 工具链」已不成立——Go **1.25.14 装了**，只是不在默认 Git Bash 的 PATH（`command -v go` 空），
> `export PATH="/c/Users/ruoxi/AppData/Local/Programs/go1.25.14/bin:$PATH"` 后就能本机复跑；本仓今天的真实限制是
> **PG（5432 零监听）与 `-race`（CGO_ENABLED=0）**，不是编译器缺失。统一环境口径见
> `tellurion:docs/design/qt-decoupling/cross-repo-decision-record-2026-10-26.md` §三，别再各仓各写一份。

**未落（本单仍 🔶）**

1. ~~**R1 的 K9-correct 持久读面**：核心在 core 侧，本仓仍是 interim 适配器（见上一条施工记录）。~~（**2026-10-25 已结清**：core B6-3 落了持久读面，本仓已换面，见下方「R1 换面」记录）
2. **R2 artifact 的 owner 与最终形状**：owner 未定、未迁 `tellurion-contracts`。
3. **sensitivity 逐点回填**：依赖 QT-44（等父端点/W6）。（2026-10-25 W8 已结清）
4. **token 分发（跨仓）**：鉴权开启后 core / UI 调用本服务必须持 token（POST trader / GET viewer）；分发不在本仓。
5. **PDF**：非目标，不做。

#### 施工记录（2026-10-25，W8：sensitivity 逐点回填，X5b 父作业）

**已落**

1. **端口加轮询**：`analysis.SensitivityQueue` 从「只 Submit」扩成 `Submit + Status`；新增 `SensitivityChild` / `SensitivityProgress`（顺序 = 计划顺序）。`Status` 语义：父作业不存在 → `ErrSensitivityParentNotFound`（终态失败）；网络 / 非 2xx → `ErrDependencyUnavailable`（保持 pending，可重试）。
2. **HTTP 适配器**：`internal/upstream/sensitivity.go` —— `POST /api/runs/parents`（`kind=batch`，`base_run_spec={"run_id":…}` 作为 interim 锚点，`grid` 为 name→values）；`GET /api/runs/parents/{id}` 读 `counts` + `summary.Tasks`（无 summary 时回落 `children`）。幂等键 `analysis-sensitivity:<report_id>`，父身份仍由 orchestration 的 `plan_hash` 兜底。
3. **逐点回填**：`internal/analysis/sensitivity.go`
   - 提交后落 `analysis.sensitivity_runs`（`grid` + `parent_job_id`，`points` 为 NULL）；报告仍 `pending`。
   - **读路径推进**：`GET /reports/{id}` 对 pending/running 的 sensitivity 报告查一次父作业；父作业 `completed`/`failed` 时回填。无后台 goroutine，进程重启不丢进度、重复读取幂等。
   - 点顺序用本地笛卡尔展开（参数名字典序、最后一维最快，与 `plan.ExpandBatch` 同规则），再与父汇总顺序对齐。
4. **fail-closed（缺 point 不补齐、不猜形状）**
   - 父 `total` ≠ 本地展开点数、或返回点数 < 计划 ⇒ 报告 `failed`，**不写 points**（错误点名「refusing to synthesize」）。
   - 某个点没有 K9 `result_status` ⇒ 失败并点名该点，不写 points。
   - 任一点 `invalid` / `failed` / 结果取不到 ⇒ 写满逐点结论（含逐点 error）但报告 `failed`，不出「看起来完整」的网格。
   - 结果读取端口未接线 ⇒ `503 dependency_unavailable`（不把部署问题写成业务失败）。
5. **DDL / Store**：`analysis.sensitivity_runs` 新增 `parent_job_id TEXT NOT NULL DEFAULT ''`（`ALTER … ADD COLUMN IF NOT EXISTS`，只前滚）；`Store` 加 `PutSensitivity` / `GetSensitivity`，Memory 与 PG 同语义（points 只能从 NULL 写满一次，之后不可变）。
6. **HTTP**：`POST /api/analysis/sensitivity` 的 202 增加可选 `parent_job_id`（montecarlo 不带）；网格展开上限 100 点，超限 400 `invalid_params`（与 orchestration 的 `MaxBatchTasks` 同值）。
7. **装配**：`cmd/analyticsservice` 新增 `-orchestration-url` / `ANALYTICS_ORCHESTRATION_URL`；未配置仍 503。

**E2E（真进程 + 真库）**

- `TestSensitivityEndToEndWithOrchestrationProcess`：`go build` 真 orchestration 进程 + PG 16（WSL）→ 提交 → 父作业 pending → 报告 pending → 执行侧写回汇总（**W8 当时 worker 尚未落地，用 SQL 写 `run.parent_jobs`**；**2026-10-25 H5 已替换**，见下方 H5 记录）→ 报告 completed、逐点回填、参数顺序正确。**PASS**。
- `TestSensitivityEndToEndWithFakeParent`：恒常运行的契约级 E2E（严格按 W6 wire）。
- `TestEndToEndWithPostgres` / `TestPGSensitivityBackfill`：真库下落库与回填不可变。**PASS**。

**破坏验证**

- 改坏：`expandGrid` 的参数排序由字典序改成逆序（`sort.Reverse`）。
- 应红：`TestExpandGridOrderAndCap`（`point 1 = a=2,b=10, want a=1,b=20`）与 `TestServiceSensitivityBackfillsPoints`（`point 1 params = fee=0.02,lookback=10`）。
- 还原：备份逐字节拷回，`sensitivity.go` SHA-256 改前 / 还原后同为 `3D4874C6D3F9AA68E41675862EC10A5E5CC60785C3799360A21CB465FF51F711`。
- 应绿：同两条用例复跑 `ok`。

**门禁（真实输出）**

- Windows（无 DSN，PG / 真进程腿按设计 skip）：`go build ./...` / `go vet ./...` exit 0；`go test ./... -count=1` → `ok internal/analysis 0.064s`、`ok internal/httpapi 0.079s`、`ok internal/upstream 0.064s`。
- WSL（Go 1.25.0 + PG 16.15，`ANALYTICS_TEST_DSN` / `ORCHESTRATION_TEST_DSN` 均设置）：同一组命令全绿；`-run 'TestSensitivityEndToEndWithOrchestrationProcess|TestPGSensitivityBackfill|TestEndToEndWithPostgres' -v` → 三条全 `PASS`（真 orchestration 进程 0.74s）。
- 说明：本机 Windows 进程对 WSL 转发端口的连接受限（PowerShell 可连、Go 被拒），故真库腿在 WSL 内执行；不是代码问题。

**未落（如实）**

1. ~~**执行侧（worker）仍未落地**~~ → **✅ 2026-10-25（H5）**：core 侧 worker 装配已落（`tellurion:cmd/worker` + `tellurion:internal/orchestrationworker`），子 run 上报终态即由编排服务调 `parents.SyncSummary` 真实写回父汇总（`ApplyBatchSummary` 的同源实现）。本仓的真进程 E2E 已改为走 **worker HTTP 协议**（注册 → 领取 → 上报），**不再用 SQL 模拟**；本仓仍然只读、不执行回测。
2. **`base_run_spec` 只有 `run_id`**：完整 RunSpec 的装配属执行侧（R3 未裁），当前锚点只保证计划身份可算、网格可展开。
3. **失败报告的逐点 error 只在 `error` 文本 + `analysis.sensitivity_runs.points`**：报告体仍遵守「completed 才有 body」的 DDL 约束，API 不单独暴露 failed 报告的 points。
4. ~~R1 持久读面~~（**2026-10-25 R1 换面已结清**，见下方记录）、~~R2 owner / contracts 迁移~~（**2026-10-26 H6 已结清**：owner 裁 = 本仓，触发条件成文于 `api-schema.md` §6.4）、token 分发仍按上一条记录未落（**本仓腿已落，跨仓腿未落**，见 H6 记录）。

#### 施工记录（2026-10-25，H5：真进程 E2E 改走 worker HTTP 协议，去掉 SQL 模拟）

**已落**

1. **去模拟**：删除 `sensitivity_e2e_test.go` 的 `seedParentSummary` —— 不再直接用 SQL 改 `run.parent_jobs`。父汇总的推进改为真实链路：本仓注册 worker → 领取子 run → `POST /api/runs/jobs/{id}/result` 上报 `completed` → 编排服务内部调 `parents.SyncSummary` 写回父汇总。
2. **仍然只读**：本仓没有执行回测，`result_uri` 用 `test://<run_id>` 占位；真实执行在 core 的 `cmd/worker`（`tellurion` 仓），本仓不 import 它。
3. **共享队列残留**：worker 把领到的每个子 run 都上报完，只收集属于本次父作业的——上一次失败运行遗留的 pending 子 run 会被后续运行顺手清掉，不再造成假红（清理后**连续两次**运行均 PASS）。

**门禁（真实输出，WSL Go 1.25.0 + PG 16；`ANALYTICS_TEST_DSN` / `ORCHESTRATION_TEST_DSN` / `ORCHESTRATION_REPO` 均设置）**

- `gofmt -l .` 空；`go build ./...` / `go vet ./...` exit 0；`go test ./... -count=1` 全绿：`internal/analysis 0.470s`、`internal/httpapi 2.837s`、`internal/upstream 0.160s`。
- `go test ./internal/httpapi -run 'TestSensitivityEndToEndWith' -v` → `TestSensitivityEndToEndWithFakeParent PASS (0.01s)`、`TestSensitivityEndToEndWithOrchestrationProcess PASS (2.43s)`——**真进程腿实跑，不是 skip**。

**破坏验证（一条腿，改坏 → 红 → 逐字节还原 → 绿）**

- 改坏：`settleParentThroughWorker` 的领取循环在第一次上报后直接 `return`（只报一个子 run）。
- 应红：`TestSensitivityEndToEndWithOrchestrationProcess`（父记录停在 `running` / 逐点回填不足 2 点）。
- 还原：`sensitivity_e2e_test.go` 的 sha256 改前 / 还原后同为 `21e1e67031b459f2a4896b37a0459bdfcebb92feeb445950af8f97ac24bc5930`（逐字节相同），复跑绿。

**未落（如实）**

- 本仓仍不执行回测；E2E 的 worker 用 `test://` 结果 URI。真实引擎 + data-service 的端到端在 core 侧仍是替身引擎（见 `tellurion:docs/TASKS.md` QT-44 记录）。

#### 施工记录（2026-10-25，R1 换面：`ResultReader` 接 core 持久读面）

> **依据（先证伪再动手）**：core B6-3 `8537ffd`（`feat(core): backtest_jobs.result_status 三值持久读面`）实测 `git merge-base --is-ancestor 8537ffd main` = 真 ⇒ R1 前置已解除。R2 仍 ⛔：`go list -m -versions` 实测远端最新 tag 是 `v0.6.0`，且 `v0.6.0` 与 `origin/main` 的业务包只有 `dataprotocol` / `domain` / `engine` / `fees`，**没有 `analysis/`**。

**已落**

1. **消费端换面，但 URL / DTO / 端口方法集零改动**：core 把 K9 结论持久化成 `backtest_jobs.result_status`，`GET /api/backtest/{id}/report` 以该列为 `status` 的唯一权威（回落顺序：列 → 结果体 → `completed`），`completed/invalid` 行返 **200** 不再 404。§9.7 R1 原裁「落地后只换适配器的 URL/路径」——今天验证成立，且实际连路径都没换（core 把权威做进了同一个端点）。
2. **语义改判**：`internal/upstream.ResultReader` 不再是 interim。缺 `status` 从「core 异步结果的旧编码」改判成「上游没升级到 B6-3」，仍然 `409 run_result_incomplete`（`missing=status` 在 §6.3 闭集里不变）、**不解析错误串**这条没动；`IncompleteError.Detail` 与 `validateResultContract` 的文案同批去掉「R1 pending」。
3. **端口注释订正（实现与注释对不上）**：`internal/analysis/ports.go` 原写「pending/running 归 `ErrRunIncomplete`」，实测走的是 `ErrRunNotFound`——core 的端点要求队列态 `status=="completed"`，其余一律 404。按实测改口径，不改行为。
4. **对表用例**：`internal/upstream.TestResultReader_PersistentK9ReadPlane` 按 core 的 overlay 建模（handler 的出处点名到 `core:cmd/analysis/handlers_backtest.go`），6 条子用例钉两轴：异步有效（列 `completed` + 旧结果体无 status）→ 可读；异步 invalid（`completed/invalid` + reasons）→ `InvalidReasonsError`；invalid 但没给 reasons → 裸 `ErrRunInvalid`（不回落 completed）；列与体都无 status → core 回落 `completed`；引擎故障（`failed/failed`）→ 404 → `run_not_found`；还在跑（`running` + NULL）→ 404 → `run_not_found`。
5. **文档同笔**：`api-schema.md`（前置现状 / §6.1 `status` 权威 + 两条偏差 / §6 迁 contracts 的实测前置）、`dataflow.md`（读取边表 + 失败模式表新增「还在跑 / 引擎故障被读成 `run_not_found`」一行）、`ARCHITECTURE.md`（§8 X4a、§9.1 F1 加订正、§9.2 A 组 `ResultReader` 行、§9.7 R1 改 ✅、§9.8 三处 interim 口径与取舍 3）、`AGENTS.md` §1 状态。

**破坏验证（两条腿，实测退出码）**

- 腿 A：删掉 `GetResult` 的 `case analysis.ResultInvalid` 分支 ⇒ `TestResultReader_K9Mapping/invalid_with_reasons`、`TestResultReader_PersistentK9ReadPlane/async_invalid…`、`/invalid_without_reasons…` 三条红（`want InvalidReasonsError[data_gap_skipped], got run result incomplete: missing status`），`LEG_A_EXIT=1`；`cp` 逐字节还原后 `upstream.go` SHA-256 与改前一致（`2462b46afbb6a8c025704ad3e34381d7b25297865e3cc8f6cdb6615a0996748e`），复跑 `ok`（`LEG_A_RESTORED_EXIT=0`）。
- 腿 B：删掉 404 → `ErrRunNotFound` 那条分支 ⇒ `not_found`、`engine_failure…`、`still_running…` 三条红（`want run not found, got dependency unavailable`），`LEG_B_EXIT=1`；同法还原，SHA-256 一致后复跑 `ok`（`LEG_B_RESTORED_EXIT=0`）。

**门禁（真实输出，本机 Windows / Go 1.25.0，无 DSN ⇒ PG 与真进程腿按设计 skip）**

```
gofmt -l .                      → 无输出（GOFMT_EXIT=0）
go build ./...                  → BUILD_EXIT=0
go vet ./...                    → VET_EXIT=0
go test ./... -count=1          → TEST_EXIT=0
  ok  tellurion-analytics/internal/analysis   0.061s
  ok  tellurion-analytics/internal/httpapi    0.084s
  ok  tellurion-analytics/internal/upstream   0.074s
```

**未落（如实登记，本单仍 🔶）**

1. **两条 core 侧残留偏差**（本仓不猜、也不二次调用去补，见 `api-schema.md` §6.1）：① 持久读面按**队列态**放行 ⇒ pending / running 与引擎故障行读成 `404 run_not_found`，K9 的 `failed` 经持久面到不了 `409 run_result_failed`（今天只有 core 内存态路径给得出）；② Migration 059 把迁移前的完成行回填成 `completed`，旧代码写下的 invalid（当时落成 `status=failed`）读不回 invalid。要修先裁「读面按队列态还是结论态放行」，改在 core。
2. **本轮没有真 core 进程 + 真 PG 的 invalid 行端到端**：新用例是契约级对表（httptest 按 core overlay 建模）。代价：core 侧若改了 overlay，本仓这条只能靠「出处注释」提醒同步，不会被真链路自动逮到。
3. **R2 契约迁移仍 ⛔**：`tellurion-contracts` 的 `analysis` 包未发布（实测见上），`PortfolioSnapshot` / `FactorExposures` / `BacktestResponse` 的本地镜像 v1 继续留本仓。
4. token 分发（跨仓）仍不在本仓。

**验收现状**：QT-43 的 ⑤ 三条判据维持**真库 E2E** 层成立（W8 记录）；本单保持 🔶，未落项收窄为「R2 owner / contracts 迁移、token 分发、R1 的两条 core 侧残留偏差、真 core 进程的 invalid 行端到端」。

> **⚠️ 本段已被下方 H6 记录取代（2026-10-26）**：R2 owner 已落本仓（`api-schema.md` §6.4），token 的**本仓腿**已落（`-core-token` / `-data-token`，`ca95f1e`），剩「token 的跨仓签发/注入」；未落项以 H6 记录的收窄版为准。

#### 施工记录（2026-10-26，H6：R2 契约化落在本仓 + token 分发的本仓腿）

> **依据（先证伪再动手）**：派发原文的 R2 腿要求「按裁决 ③ 留在本仓，不迁 contracts」，且**三个校验器语义不动**。实测确认现状与裁决一致：① `internal/analysis/upstream_contract.go` 的 `UpstreamContractVersion = "v1"` 与三个校验器（`validateResultContract` / `validatePortfolioSnapshot` / `validateFactorExposures`）已在本仓落地；② core 对 `tellurion-analytics` 的 Go import 实测 **0 处**（core 内 `PortfolioSnapshot` 26 处命中全是 core 自己的私有符号 `pkg/alert/manager.go:76` 等，`FactorExposure` / `AnalysisReport` 零命中）；③ orchestration 与本仓**只经 HTTP** 交互（`internal/upstream/sensitivity.go` 走 `POST /api/runs/parents`）；④ contracts 仓当前包清单实测只有 `dataprotocol` / `domain` / `engine` / `fees`，**无 `analysis` 包**（远端最新 tag `v0.6.0` 与 `origin/main` 同）⇒ **没有第二个 Go 使用方**，触发条件未命中。

**已落**

1. **R2 契约化：owner 成文（§6.4）**：`docs/api-schema.md` 新增 **§6.4「DTO 的 owner 与「第二个使用方」的触发条件」**——owner = 本仓、不迁 contracts；触发条件写死为「**core 或 orchestration 出现 import analytics DTO 的 Go 代码**」，**HTTP 交互不算**；真触发时按 contracts ADR-0001 ① 迁，**端口方法集与校验语义不变**。同时订正 §6 抬头那句已过期的「仍未迁 contracts（该仓 analysis 包未发布）」——它把「owner 未定」写成了「等发布」，与裁决 ③ 的「不迁」口径不同（§6.4 承接）。
2. **R2 两条可执行判据**（`internal/analysis/upstream_contract_test.go`）：
   - `TestUpstreamContractOwnerStaysLocal`：go/ast 扫**全仓** .go 文件的 import，本仓**不得** import `tellurion-contracts` 的任何包（owner 留在本仓 ⇒ 零跨仓类型依赖）。判据从源码推导而非手写清单——手写清单会在有人新增一条 import 时过期，而那时守卫还是绿的。
   - `TestUpstreamContractMigrationTriggerDocumented`：读 `docs/api-schema.md` 正文，§6.4 必须在位且含两个要素（core / orchestration 的 **import** 措辞 + **HTTP 交互不算**）。防「触发条件只活在某个人脑子里」。
   - **三个校验器的语义与 `UpstreamContractVersion` 一字未动**（派发明令），既有用例 `TestUpstreamContractWireShape` / `TestUpstreamContractArtifactFailClosed` / `TestServiceAttributionRequiresArtifactDatasetHash` 全绿。
3. **`service` 服务间角色入策略表**（裁-17 / 新 ADR-0004）：`internal/httpapi/policy.go` 的 8 条端点全部并列加 `service`（6 个 POST = trader + admin + service；2 个 GET = viewer + trader + admin + service）。**本仓 8 条端点全是分析计算 / 报告读取，没有审批 / 留痕 / 配置 / 交易端点**，不存在 risk 那种「机器凭证代劳人的责任动作」的风险面，故全表开放（理由与代价见 ADR-0004）。**签发与分发不在本仓**——本仓只保证「有 token 就能用」。
4. **三条 `service` 守卫用例**（`internal/httpapi/policy_test.go`）：`TestPolicy_ServiceRoleScope`（service 调 8 条端点都不被闸拦下 **且** viewer 打 POST 仍 403 ⇒ 新增档位不放松既有语义）、`TestPolicy_ServiceRoleCoexistsWithHumanRoles`（service 与真人角色**同在一条 `Roles`**——kit 角色判定 any-of 不排序，顶替真人角色会让真人调用方直接 403）、`TestPolicy_ServiceRoleDeclaredOnEveryRoute`（全表都开；新增端点漏表态即红，逼着做一次显式决定）。
5. **出站凭证用例补齐**（`internal/upstream/upstream_test.go`）：`TestUpstream_SendsServiceToken` 原来注释写「三个 reader 都必须带 Bearer」但**只测了 `ResultReader` 一个**——注释与实现不符。已补齐 `BenchmarkReader`（resolve + snapshot 两次请求）与 `ArtifactReader`（holdings + 因子暴露两次请求），并保留「空 token 不发 Authorization」这一腿。三条出站面现在都被钉住。
6. **文档同笔**：`api-schema.md`（§2 角色行 / §7 鉴权现状登记 / §6 抬头）、`dataflow.md`（§2 时序第 0 步）、`ARCHITECTURE.md`（§5 依赖方向图与实况 / §6 决策索引 / §9.4 鉴权注 / §9.7 R2 + R6 两行 / §9.8 取舍 1 与 4）、`AGENTS.md`（§1 状态 / §4 依赖表 contracts 行与 go.mod 注）、`README.md`（鉴权行）、新增 `docs/adr/0004-service角色在本仓全表开放.md` + ADR 索引。

**破坏验证（三条腿，改坏 → 红 → 逐字节还原 → 绿）**

- 腿 A（文档漂移守卫）：删掉 `docs/api-schema.md` 的 **§6.4 整段** ⇒ `TestUpstreamContractMigrationTriggerDocumented` 红（`找不到 "### 6.4" —— 「第二个使用方的触发条件」必须成文（裁决 ③）`），`LEG_A_EXIT=1`；逐字节还原后 `api-schema.md` 的 sha256 改前 / 还原后同为 `A846E5835659C5C3D37CFB4C654E463381703BEF450168B64FECCA75154DADBF`，复跑绿（`LEG_A_RESTORED_EXIT=0`）。
- 腿 A'（守卫不假绿）：把 §6.4 里的触发措辞弱化（「core 或 orchestration 出现 import analytics DTO 的 Go 代码」→「某些条件下」，「HTTP 交互不算」→「HTTP 交互」）⇒ 同一用例红并**逐条点名**缺哪三个要素（`缺少 "core 或 orchestration"` / `缺少 "import analytics DTO"` / `缺少 "不算"`），`LEG_EXIT=1`；还原后 sha256 一致、复跑绿。
- 腿 B（策略表守卫）：把 `internal/httpapi/policy.go` 8 条端点的 `"service"` 全部去掉 ⇒ `TestPolicy_ServiceRoleDeclaredOnEveryRoute` 红并**逐条点名**哪条路由的 `Roles` 缺 `service`，`LEG_B_EXIT=1`；逐字节还原后 `policy.go` 的 sha256 改前 / 还原后同为 `0393F150DEF7D40D678E944406CB3CD6AF94E5D19AC715AE24C89BB250478C82`，复跑绿（`LEG_B_RESTORED_EXIT=0`）。

**门禁（真实输出，本机 Windows / Go 1.25.0）**

```
gofmt -l .                      → 无输出（GOFMT_EXIT=0）
go build ./...                  → BUILD_EXIT=0
go vet ./...                    → VET_EXIT=0
go test ./... -count=1          → TEST_EXIT=0
  ok  tellurion-analytics/internal/analysis   0.156s
  ok  tellurion-analytics/internal/httpapi    0.180s
  ok  tellurion-analytics/internal/upstream   0.151s
```

**门禁（真实输出，WSL / Go 1.25.0 + **真** PG 16.15；`ANALYTICS_TEST_DSN` 与 `ORCHESTRATION_TEST_DSN` 均设置 ⇒ PG 腿与真进程腿**不是 skip**）**

```
gofmt -l . → GOFMT_EXIT=0 ；go build ./... → BUILD_EXIT=0 ；go vet ./... → VET_EXIT=0
go test ./... -count=1 → TEST_EXIT=0
  ok  tellurion-analytics/internal/analysis   0.344s
  ok  tellurion-analytics/internal/httpapi    2.208s
  ok  tellurion-analytics/internal/upstream   0.038s
PG / 真进程腿逐条实跑（PASS，非 skip）：
  TestPGMigrateIdempotent / TestPGReportLifecycle / TestPGReportSeedRoundTrip /
  TestPGCompletedReportIsImmutableInDB / TestPGBenchmarks / TestPGAttributionAndMonteCarlo /
  TestPGSensitivityBackfill / TestEndToEndWithPostgres / TestSensitivityEndToEndWithOrchestrationProcess
```

**未落（如实登记）**

1. **token 的签发与分发在 core / 运维侧（跨仓，本仓不落）**：本仓只保证「**有 token 就能用**」——不造 token、不存 token、不分发 token、不建服务账号注册表。签发入口是 kit `v0.1.2` 的 `IssueServiceToken`；注入靠 core `deploy/k8s/analytics-deployment.yaml` 的 `secretKeyRef`（core QT-71 ⑦，本仓无部署面）。派发明令**不许在本仓造 token 分发机制**。
2. ~~⚠️ **已知跨仓缺口（不在本仓，本条是本单最需要被下游知道的一条）**：kit `auth/httpadapter.Authenticate`（`v0.1.1` ~ `v0.1.3` 三个版本实测一致）要求 subject 可解析为 `int64`，而裁-17 的生产口径 `sub=service:<repo>` 是**非数字** subject ⇒ 生产 token 会被 kit 判 401「malformed token subject」，**压根到不了本仓的角色判定**。⇒ 本仓的守卫用例证明的是**本仓策略表**正确，**不**证明生产 token 能走通。core 的 `pkg/auth` 已为 service token 开特例（`RoleService` 分支不解析 user id），**net/http 适配这一侧还没有**。该缺口归 kit（放宽 subject 校验）或改裁-17 的 subject 口径，**已报协调者**（与 `tellurion-risk` 的同型缺口同一处，risk 侧记在其 ADR-0006 ④；kit 侧记在其 `docs/TASKS.md` KT-09 结案记录的「跨仓前置（未落）」条）。~~ **✅ 已闭合（2026-10-25，kit `KT-11` / `v0.1.4`，本仓 pin 已升）**：kit 现在只对 `claims.Role == auth.ServiceRole` 豁免「subject 须是 `int64`」，其余非数字 subject 仍 401（不伪造 user id，调用方看到 nil/零 uid）。**本仓动作 = 升 pin `v0.1.1` → `v0.1.4`**（`go.sum` 两行取自 `sum.golang.org`；`v0.1.4/go.mod` hash 与 `v0.1.1` 逐字节相同 ⇒ 依赖图未变）。**闭合的证据是 kit 侧 CI 退出码，不是本机复跑**（本机无 Go 工具链）。**仍然未证的**：本仓守卫用例用的是数字 subject + `role=service`，它证明策略表；「core 真进程 → 本仓真进程 → `sub=service:core` 走通」那条端到端腿仍未跑（第 1 条的配发腿在 core QT-71）。
3. **本仓未消费 contracts**：`go.mod` 零 contracts 依赖（守卫 `TestUpstreamContractOwnerStaysLocal` 钉住）。这不是「等契约发布就迁走」的临时态——owner 已裁 = 本仓（裁决 ③）。
4. **R1 的两条 core 侧残留偏差**（队列态放行 ⇒ pending / running 与引擎故障行读成 `404 run_not_found`；Migration 059 把迁移前的完成行回填成 `completed`）**仍不在本仓**，要修先裁「读面按队列态还是结论态放行」，改在 core。
5. ~~**本轮仍没有真 core 进程 + 真 PG 的 invalid 行端到端**（沿用 R1 换面记录的缺口，本轮两腿都没碰这条链路）。~~ **✅ 已补（2026-11-10）**：真 core `:18085` + 真 PG + 真本仓 `:18087`，200 `status=invalid` → 409 `run_result_invalid` + reasons，反向 404 / 503 各一条；见下方「施工记录（2026-11-10，真 core 进程 + 真 PG 的 invalid 行端到端）」。

**验收现状**：QT-43 的 ⑤ 三条判据维持**真库 E2E** 层成立；本单仍保持 🔶，未落项收窄为「token 分发的跨仓腿 + R1 的两条 core 侧残留偏差」——原列在第 3 项的「kit 的 service token subject 缺口」已由 kit `KT-11` / `v0.1.4` 闭合、本仓 pin 已升（见未落项第 2 条）；原列在这里的「真 core 进程的 invalid 行端到端」已于 2026-11-10 补跑（第 5 项）。

**2026-11-10 末次复核（R1 两条 core 侧残留偏差：卡点已定位到具体 API，仍 🔶）**：读 core `cmd/analysis/handlers_backtest.go` 的 `/api/backtest/:id/report` 持久腿——`job == nil || job.Status != "completed"` 一律 404，即 pending / running / failed 都被读成「不存在」，与第三轮裁决 ⑲「结论态放行（pending/running 409 `run_result_incomplete`、failed 409 `run_result_failed`、404 只给不存在）」不符。**修它需要自定义错误码**，而 kit `httpserver` 只有 `Fail` / `Error` / `Wrap` / `FailCause`，4xx 的 `code` 一律由 `codeForStatus` 派生（`conflict`），**没有注入自定义 code 的出口**（`errors.go:29-39` / `:86-134`）。⇒ 要落 ⑲ 必须先在 kit 新增公共 API（如 `FailCode`）+ 发版 + core/本仓升 pin，属跨仓新单，不在 QT-43 范围；本仓 `internal/upstream` 也只能把 core 的 409 映射成 `ErrDependencyUnavailable`（当前 404→`ErrRunNotFound`、其余非 2xx→503，见 `upstream.go`）。Migration 059 的存量回填（pre-migration 行一律 `completed`）无法反推真实 invalid，属历史数据不可逆。**据此本单不翻 ✅，卡点从「两条 core 侧残留偏差」精确为「kit 缺自定义错误码出口 + 历史回填不可逆」**。

**2026-11-10 复核（无变化，仍 🔶）**：① 核心消费侧仍不存在（core 非测试 Go 对 analytics 零命中，见 `SVC-AN-G3` 同日复核）；② core 的 `SVC-CORE-AN-RETIRE` 结论是「保留并冻结」而非迁移，故 R1 的两条读面偏差仍未被 core 侧裁决修改；③ token 跨仓分发腿本仓无部署面，仍不在本仓。④ 本仓门禁未变（上轮 WSL 真库全绿）。本单未落项与上条一字不差，不新增虚假进度。**（同日后半段已补「真 core + 真 PG invalid 行端到端」，见下条；本条是当次复核的快照，不据此判断当前未落项。）**

#### 施工记录（2026-11-10，真 core 进程 + 真 PG 的 invalid 行端到端）

> 目标：把上一条未落项第 5 条「本轮仍没有真 core 进程 + 真 PG 的 invalid 行端到端」从「未证」变成「有当前证据」。**不翻本单 ✅**——R1 的两条 core 侧残留偏差、token 跨仓分发腿、contracts 迁移仍在。

**环境**：Windows PowerShell 5 / Go 1.25.14 / `CGO_ENABLED=0`；真 PostgreSQL 16.15 @ `127.0.0.1:5432`（用户 `postgres`）；core `dd21d0c`、本仓 `690dfa8`。

**实跑步骤与真实输出**

1. 隔离库：`tellurion_core_invalid_e2e` + `tellurion_analytics_invalid_e2e`（两条 `CREATE DATABASE`，`SETUP_EXIT=0`）。
2. 真 core：`go build -o …\analysis.exe ./cmd/analysis`（`CORE_BUILD_EXIT=0`），以 `DATABASE_URL=postgres://…/tellurion_core_invalid_e2e`、`SERVER_HOST=127.0.0.1`、`SERVER_PORT=18085`、`AUTH_INSECURE=true`、`RISK_SERVICE_RESOLVE_ENABLED=false`（本地无 risk 服务，走配置注释里的 builtin 兜底档）、`ALERT_ENABLED=false` 起进程；`GET /health` → **200** `{"service":"analysis-service","status":"healthy",…}`。
3. 直插结果面 invalid 行（`run.backtest_results`，Migration 063 的表）：`result_status='invalid'`、`result={"status":"invalid","invalid_reasons":["data_gap_skipped"]}` → `INSERT 0 1`，psql 读回 `e2e-invalid-20261110|invalid|{"status": "invalid", "invalid_reasons": ["data_gap_skipped"]}`。
4. core 持久读面：`GET /api/backtest/e2e-invalid-20261110/report` → **200** `{"invalid_reasons":["data_gap_skipped"],"status":"invalid"}`（K9 结论列生效，跑完但无效不再 404）。
5. 真 analytics：`go build -o …\analyticsservice.exe ./cmd/analyticsservice`（`AN_BUILD_EXIT=0`），`-addr 127.0.0.1:18087 -dsn …tellurion_analytics_invalid_e2e -core-url http://127.0.0.1:18085`；启动日志 `postgres store ready (analysis.* migrated)`、`readers wired result=true benchmark=false holdings=false factors=false queue=false`；`/readyz` → **503** `{"status":"not_ready","store":"postgres","missing":["benchmarks","holdings","factors","queue"]}`（PG 与迁移已就绪，未接的三个上游如实点名；本腿只依赖 result 面）。
6. 端到端：`POST /api/analysis/metrics {"run_id":"e2e-invalid-20261110"}` → **409** `{"error":"run result invalid: [data_gap_skipped]","code":"run_result_invalid","invalid_reasons":["data_gap_skipped"]}`。
7. 反向对照（证明 409 不是兜底）：
   - 不存在的 run：同一端点 → **404** `{"error":"run not found","code":"run_not_found"}`。
   - 停掉真 core 后再打同一 run → **503** `{"error":"dependency unavailable: … dial tcp 127.0.0.1:18085: connectex: No connection could be made …","code":"dependency_unavailable"}` ⇒ 上一条 409 确实穿真实 HTTP 到 core、再读真实 PG 行。
8. 清场：停两个进程（`Test-NetConnection` 18085 / 18087 均 `False`）；`DROP DATABASE … WITH (FORCE)` 两库（`DROP_EXIT=0`，`pg_database` 复查无残留）；临时目录（二进制 / 日志 / 请求响应体）已删。

**结论与边界**

- 「真 core 进程 + 真 PG 的 invalid 行 → 本仓 409 `run_result_invalid` + reasons 原样透传」这条链**已有当前证据**，上一条未落项第 5 条据此结清。
- **仍未证 / 不在本仓**：① ~~`pending` / `running` 与引擎故障行仍读成 404~~（**2026-11-10 已结清**，见下条施工记录）；② Migration 059 回填的存量 invalid 读不回（R1 偏差②，裁决 ⑲ 已登记为不可恢复）；③ token 跨仓签发 / 分发；④ R2 不迁 contracts（owner 已裁、守卫在位）。本单仍 🔶。
- 可复现命令已写进 `docs/runbook.md` §9。本腿**不产生自动化守卫**：单仓 checkout 拿不到 core 源码 / 二进制，跨仓 e2e 不进本仓 CI；core overlay 若变，`internal/upstream/upstream.go` 的出处注释是唯一提醒。

#### 施工记录（2026-11-10，R1 三态收口：core K4 + 本仓按 code 映射）

**根因**：core 读面 `job == nil || job.Status != "completed"` 一律 404，把「没跑完」「跑失败」和「不存在」混成 `run_not_found`（R1 偏差①）。

**core 侧（K4 / 裁决 ⑲）**：`cmd/analysis/handlers_backtest.go` 四处读面（report / trades / equity / export）改三态 —— 404 `run_not_found`、409 `run_result_incomplete`（非终态）、409 `run_result_failed`（失败）；`completed`（含 `result_status=invalid`）仍 200。`docs/openapi.yaml` 四处响应码 + `RunNotFound` / `RunResultNotReady` 组件同步。为此在 kit 增加 `httpserver.FailCode`（v0.3.0，只增不改）并升 pin。

**本仓侧**：`internal/upstream.ResultReader` 按**契约 code**（不解析文案）映射 —— 409 `run_result_incomplete` → `IncompleteError{Missing:status}`、409 `run_result_failed` → `FailedError`、未知 409 fail-closed 成 `dependency_unavailable`；404 语义不变。

**门禁（真实输出）**：`gofmt -l internal` 空；`go build ./...` = 0；`go test ./internal/upstream -count=1` = 0（新增 3 条用例：failed / running / 未知 409）。**破坏验证**：把 409 分支改回 `ErrRunNotFound` ⇒ `TestResultReader_PersistentK9ReadPlane` 的 failed 腿与 `TestG4UpstreamFailureSemantics/409 conclusion not ready` 同时红；按备份还原后 `sha256` 一致、复跑绿。

#### 收口记录（2026-11-10，QT-43 → ✅；本仓零代码改动）

> 判定口径：按本单 ⑤ 三条逐条给证据；剩余项逐条对照 ⑥「只做分析与指标；报表呈现归 UI 仓」确认是否在边界内。**结论 = ⑤ 全部满足，剩余项全部在 ⑥ 边界外或属不可逆历史数据 ⇒ 收口。** 与 `tellurion-risk` QT-42 的收口先例同型（四条未落项均在 ⑥ 边界外 ⇒ ✅）。
>
> | ⑤ 判据 | 证据（用例 / 真库腿） |
> |---|---|
> | 同一 run + 同一 seed 两次分析结果一致 | `internal/analysis/report_test.go:TestReportIDIsDeterministicAndKeySensitive`（`report_id` 由 `hash(run_id, analysis_type, params_hash, input_hash, seed, metrics_version)` 决定、同键重放字节一致）、`montecarlo_test.go:TestServiceMonteCarloReplayIsByteIdentical`、`httpapi/g1_test.go:TestSyncPostIsIdempotentOnSameInput`；真库层 `pgstore_test.go:TestPGReportSeedRoundTrip` / `TestPGMigrateIdempotent` |
> | 归因分项和 ≈ 总收益（容差写明） | `attribution_test.go:TestBuildBrinsonAttributionIdentity` / `TestBuildFactorAttributionIdentity`（恒等式钉在 `1e-8`）、`TestServiceAttributionPersistsResidual`（residual 落库可查） |
> | 缺 seed 直接拒绝 | `montecarlo_test.go:TestServiceMonteCarloSeedRules` + `httpapi/api_test.go:TestMonteCarloSeedWireCodes`（wire code 可区分） |
>
> **剩余项逐条定性（都不构成本单未完成）**：
> 1. **token 跨仓签发 / 分发**：本仓无部署面，且本单 / 派发明令「不许在本仓造 token 分发机制」⇒ ⑥ 边界外。本仓侧已落 `NewSensitivityQueueWithToken` + `ANALYTICS_ORCHESTRATION_TOKEN`（2026-11-09）。
> 2. **Migration 059 存量回填不可逆**：历史行一律 `completed`，无法反推真实 invalid；属历史数据，不是分析服务实现缺口 ⇒ 不可逆，非本单可做。
> 3. **R1 偏差①（读面三态）**：**已结清**——core K4 落地 404 `run_not_found` / 409 `run_result_incomplete` / 409 `run_result_failed`，本仓 `ResultReader` 按契约 code 映射（2026-11-10 两条记录）。
> 4. **R2 不迁 contracts**：裁决 ③ 已定 owner = 本仓 + 守卫 `TestUpstreamContractOwnerStaysLocal`，迁移不是本单要求 ⇒ 非未落项。
> 5. **PDF 导出**：R5 已裁为非目标（只承诺 html / csv）。
>
> **同轮复核（SVC-AN-G3 维持 ⛔）**：core 非测试 Go 对 `analytics-service` / `ANALYTICS_URL` / `8087` 仍零命中，`SVC-CORE-AN-RETIRE` 结论「保留并冻结」，K7「`analysis.benchmarks` 生产写者为 0」未解除 ⇒ 无消费者，按 ④ 不宣称 G3。该单已在前述 2026-11-10 复核块记录，本轮无变化。
>
> **门禁（本轮真实输出）**：`gofmt -l .` 空（0）、`go build ./...` = 0、`go vet ./...` = 0、`go test ./... -count=1` = 0（4 包 ok：cmd/analyticsservice / internal/analysis / internal/httpapi / internal/upstream）。

---

> **开工前置（refactor-plan-review M5/M8，2026-10-20 登记；2026-10-22 更新执行状态）**：本表任何单开工前，必须先过 core `tellurion:docs/TASKS.md`「五、X 线」的**公共前置**两条：
> ① ~~**M5 已结案（2026-10-21）** → `tellurion:docs/design/qt-decoupling/repo-inventory.md` §1.2：**六仓 ≠ 六进程**，本仓今天不升格容器~~ → **已被 ADR-036（2026-10-26）取代**：本仓定位为服务，G0 补 `Dockerfile + deploy`；G1~G4 按就绪门推进。旧 M5 记录保留作历史。
> ② **M8 接口对表已落（2026-10-22）** → 本仓 [`ARCHITECTURE.md`](ARCHITECTURE.md) §9（模板 = `tellurion:docs/design/qt-decoupling/data-service-contract-and-ownership.md` §4.1；**本行原指的 `target-module-topology.md` UnifiedDataPoint 节是幻影引用，已订正**）。
> 正文以 core 彼处为准，此处只留指针、不镜像。

<a id="SVC-AN-G1"></a>
### SVC-AN-G1 · 服务就绪门 G1：版本化 · 错误模型闭合 · 幂等 · 分页 · 就绪探针（ADR-036）[P1] ✅（2026-11-07 真库腿补齐）

- **① 目标**：本仓 8 条端点补齐 ADR-036 §3 的 G1 五件（版本化 API / 错误模型 / 鉴权 / 幂等 / 分页·限流），其中鉴权已落、其余四件今天没有判据。
- **② 上下文**：8 条路由实测（`POST /api/analysis/{metrics,benchmark,attribution,sensitivity,montecarlo,correlation}` + `GET /api/analysis/reports/{id}` + `GET .../reports/{id}/export`），全部过鉴权闸（`auth.go` = kit `v0.1.4` 适配、`policy.go` = 策略表，`service` 角色已入表，ADR-0004）；`/healthz` 已随 `f010606` 修好（G0 缺口关闭）；**`/readyz` 全 workspace 代码 0 命中**；实测本仓无 openapi 文件、无分页参数（`limit`/`offset` 0 命中）、无限流；`mc_runs.seed` 必填已是既有约束（幂等的一部分）。**DTO 归属已裁**（裁决 ③：owner = 本仓，`internal/analysis/model.go` 不迁 contracts，触发条件 = core / orchestration 出现 import 本仓 DTO 的 Go 代码；守卫 `TestUpstreamContractOwnerStaysLocal`）⇒ 本单**不**以「进契约」为验收。
- **③ 要求**：① `/readyz`：PG 池可连 + `analysis.*` 迁移已执行 + 上游端口已装配（未配置上游时 `/readyz` 应是 **503** 而不是 200——「进程活着」与「能出报告」是两件事，`/healthz` 已承担前者）；② 错误模型闭合：把「未配置上游 ⇒ 503 `dependency_unavailable`」「输入缺 `holdings`/`factor_exposures` ⇒ 不完整」「缺 `seed` ⇒ 拒绝」「上游 4xx ⇒ 折成本仓哪个码」逐条列进 `api-schema.md`，未列出的视为缺陷；③ 幂等：同一 `(run_id, input_hash)` 的重复 `POST` 返回同一报告 id 还是新建，写死并有用例；④ 分页：`GET /reports` 族（若有列表面）给 `limit`/`cursor`，无列表面则在 `api-schema.md` 显式声明「本仓只有按 id 取回，列表归 UI/core」；⑤ 版本化与兼容策略一行（加字段 MINOR / 改语义 MAJOR）+ `api-schema.md` §6.4 的 DTO 迁移触发条件保持可反查；⑥ 限流按「不打挂自己」量级，429 与 401/403 可区分，探针豁免。
- **④ 约束与非目标**：不把 DTO 迁进 contracts（裁决 ③ 未触发）；不读上游表（只经 HTTP 端口）；不自建 openapi 生成管线（那是 §4 of `tellurion-contracts:docs/design/shape-packages-decision-material.md` 的口径题，未裁）；不改指标公式（指标不得重算 = F5 约束）；不引新依赖。
- **⑤ 验收**：① `/readyz` 三条用例（无 PG → 503、PG 可用但未配上游 → 503 且报文点名缺哪个上游、两者齐 → 200）；② 幂等用例：同输入两次 `POST` ⇒ 断言预期行为（同 id 或明确 409），破坏验证：去掉 input_hash 复用逻辑 ⇒ 红；③ 错误码表逐条对得上实现（抽 3 条）；④ 429 与 401 可区分 + 探针豁免用例；⑤ `go build/vet/test ./...` 三条绿（贴真实退出码）。
- **⑥ 边界**：本仓接口面；归因输入的生产者不在本仓（见 `tellurion:QT-78`，本仓只做「拿不到就 fail-closed」的消费端）；core 指标实现的退役归 `tellurion:SVC-CORE-AN-RETIRE`。
- **⑦ 施工记录（2026-11-07）**：
  - **落地**：① `/readyz` —— `internal/httpapi/api.go` 增 `ReadinessReport` / `ReadinessFunc` / `WithReadiness` 与 `GET /readyz`（直接挂载、不鉴权不限流）；判定 = PG 可连 + `analysis.*` 五表已迁移 + 上游四端口装齐，响应 `{"status":"not_ready","store":"postgres|memory|unwired","missing":[...],"error":"..."}`，memory 恒 503；`internal/analysis/pgstore.go` 增 `PG.Ready`（Ping + `to_regclass` 五表）；`internal/analysis/service.go` 增 `MissingUpstreams()`；`cmd/analyticsservice/main.go` 装配判定（`pg != nil` 走真库腿，否则 memory 未就绪）。② 错误模型闭合写入 `api-schema.md` §2 行 + §2.1 上游折算表（结果面 404→404、其余非 2xx→503；基准任意非 2xx→409；artifact 404→409 `run_result_incomplete`、其余→503；队列提交非 200/202→503；队列查询 404→报告 `failed`、其余保持 `pending`）。③ 幂等语义写死为「同键 ⇒ 同一 `report_id` + 逐字节一致 body，不重算」，并补用例。④ 分页：无列表面，已在 `api-schema.md` §1 显式声明。⑤ 版本策略一行入 `api-schema.md` §4（加字段 MINOR / 改名删字段改语义 MAJOR），§6.4 触发条件保持可反查。⑥ 限流 —— `internal/httpapi/limit.go` 按身份令牌桶（默认 50 rps / burst 200），`requireAuth` 顺序固定「鉴权 → 限流」，超限 429 `rate_limited` + `Retry-After: 1`；探针豁免。
  - **用例**：`internal/httpapi/g1_test.go` —— `TestReadyzThreeVerdicts`（未装配 / memory / PG 故障 / PG 可连但缺上游 / 全齐五态）、`TestReadyzIsExemptFromAuthAndRateLimit`、`TestRateLimitIs429AndDistinctFromAuth`（无凭证恒 401，带凭证超 burst 才 429）、`TestSyncPostIsIdempotentOnSameInput`（`countingStore` 断言 `PutReport` 只 1 次）。
  - **破坏验证（真做真还原）**：① 删 `Service.Metrics` 的 `replay` 早退 ⇒ `TestSyncPostIsIdempotentOnSameInput` 红（`PutReport called 2 times, want 1`），还原后复绿；② 把 `/readyz` 包进 `requireAuth` ⇒ `TestReadyzIsExemptFromAuthAndRateLimit` 红（`/readyz attempt 1 = 403`），还原后复绿。
  - **未执行（当日早先状态，已被下方真库记录替代）**：真 PG 的 `/readyz` 200 腿与 `PG.Ready` 的 `to_regclass` 检查当时**未执行**——本机 Docker 引擎不可用、无可用 PG，`ANALYTICS_TEST_DSN` 未设。handler 级三态已由注入判定覆盖，但**不等同**于「真库 + 真迁移」验证。
  - **真库腿补齐（2026-11-07 晚，本单翻 ✅）**：便携 PostgreSQL 16.2 @ `127.0.0.1:55432`、库 `tellurion_analytics_test`，真二进制 `cmd/analyticsservice`，四上游 URL 全指向自身（`readers wired result=true benchmark=true holdings=true factors=true queue=true`）：
    - **全齐 ⇒ 200**：`GET /readyz` → `200`，body `{"status":"ready","store":"postgres"}`（`PG.Ready` 的 `to_regclass` 五表检查在真库上通过）。
    - **PG 可用但未配上游 ⇒ 503 且点名**：同 DSN、四个上游 env 留空 ⇒ `503`，body `{"status":"not_ready","store":"postgres","missing":["results","benchmarks","holdings","factors","queue"]}`。
    - **停 PG ⇒ 503**：`pg_ctl -D ... stop -m fast`（`STOP_EXIT=0`）后 `GET /readyz` → `503`，body `{"status":"not_ready","store":"postgres","error":"analysis: ping postgres: write failed: write tcp 127.0.0.1:58576->127.0.0.1:55432: wsasend: An existing connection was forcibly closed by the remote host."}`，进程保持存活（`ALIVE_AFTER_STOP=True`），不降级成 200。
    - **恢复 ⇒ 200**：`pg_ctl start`（`START_EXIT=0`）后 `GET /readyz` → `200`，body `{"status":"ready","store":"postgres"}`。
    - 同 DSN 下 `go test ./... -count=1` 退出码 `0`（四包全 ok）；`gofmt -l .` 空输出、`go build`=0、`go vet`=0。
  - **文档**：`docs/api-schema.md`（§1 `/readyz` + 无列表面、§2 429 行、§2.1 上游折算表、§3 幂等冻结、§4 版本策略、§7 限流与 kit 缺口订正）、本节、`AGENTS.md` §1。
  - **门禁（真实退出码）**：`gofmt -l .` 无输出、`go build ./...`=0、`go vet ./...`=0、`go test ./... -count=1`=0（`cmd/analyticsservice` / `internal/analysis` / `internal/httpapi` / `internal/upstream` 全 ok）。

<a id="SVC-AN-G2"></a>
### SVC-AN-G2 · 服务就绪门 G2：`analysis.*` 唯一 writer 与可重放迁移（ADR-036）[P1] ✅（2026-11-07 真库重放腿补跑通过）

> **2026-11-07 真库腿补跑（✅）**：便携 PostgreSQL 16.2 @ `127.0.0.1:55432`；
> `ANALYTICS_TEST_DSN='postgres://postgres@127.0.0.1:55432/tellurion_analytics_test?sslmode=disable' go test ./internal/analysis -run TestG2MigrationReplayIsStable -v -count=1`
> → `--- PASS: TestG2MigrationReplayIsStable (0.04s)`、退出码 0；输出含两次一致的五表行数（`analysis.attribution 3`、`benchmarks 3`、`mc_runs 2`、`reports 13`、`sensitivity_runs 1`）与索引集。
> 同一 DSN 下 `go test ./... -count=1` 退出码 0；⑤①~⑤⑤ 均有真实输出。Docker/容器腿不属于本单。

- **① 目标**：五张 `analysis.*` 表在本仓自证「只有我写、迁移可重放」，并把「谁真的在写 `benchmarks`」这条空账填成有答案的行。
- **② 上下文**：`internal/analysis/pgstore.go` 有 PG 实现与 `analysis.*` DDL，`ANALYTICS_TEST_DSN` 腿可选跑；**实测写面存在但生产调用为零**：`pgstore.go:196` 有 `INSERT INTO analysis.benchmarks`，而 core 侧材料 §4.5 明写「analytics 的 `analysis.benchmarks` 写方法生产零调用 ⇒ 先要有真写者」（本仓台账亦登记基准面依赖 X1b）⇒ 「唯一 writer」当前是**唯一 = 零**，与 ADR-036 §5.2 的「一个 schema 只有一个 owner」不冲突但与「有数据」冲突，必须在 `db-schema.md` 里写明；本仓对上游只读（AGENTS §3 硬约束）。
- **③ 要求**：① 迁移重放自证：同一测试库连跑两次 DDL，行数 / `pg_indexes` / 列集指纹逐位不变（无库 skip，不是 fail）；② 禁跨 schema 写护栏：静态扫本仓 SQL，只允许 `analysis.` 的写语句，出现 `quant.` / `market.` / `run.` / `risk.` 即红（这条把 AGENTS §3「禁止写上游客户」从口头变成机器）；③ `benchmarks` 的写者处置三选一并定死：接 X1b 的基准数据 / 由 UI 手工登记 / 显式声明「表已建、暂不启用」，并把结论写进 `db-schema.md`；④ 每张表的「谁写 / 谁读 / 生命周期」成文（报告是否保留、有无保留期——与 `tellurion:SVC-RETIRE-INDEX` 的 90 天保留期裁决同族，本仓需给自己一个数）。
- **④ 约束与非目标**：不 `DROP` 表；不改上游任何 schema；不为「有写者」而造假数据；不把 `analysis.*` 的报告内容塞进 core 的 `backtest_jobs`；不在本单接归因输入生产者。
- **⑤ 验收**：① 重放腿两次指纹逐位相同（贴输出）；② 破坏验证：往本仓任一 SQL 常量加一行 `UPDATE quant.portfolio_snapshots` ⇒ 护栏红、还原复绿；③ `benchmarks` 的处置有落档且与 `db-schema.md` 一致；④ 保留期数值成文；⑤ 三条命令绿。
- **⑥ 边界**：本仓 schema 自证；上游写者与切读归 core / orchestration 各自单。
- **⑦ 施工记录（2026-11-07）**：
  - **落地**：① 迁移重放自证腿 —— `internal/analysis/g2_replay_test.go` 的 `TestG2MigrationReplayIsStable`：复用 `openTestPG` 跑第一次 `Migrate`，再在 `REPEATABLE READ` 事务里用同一迁移锁（`pg_advisory_xact_lock('tellurion.analysis.migrate')`）重放全部 `Migrations()`，前后各自采集「五表行数 / `pg_indexes` 集合 / 列集（类型·可空·默认值）」，排序成文本后取 sha256 比较；未设 `ANALYTICS_TEST_DSN` ⇒ `t.Skip`（不是 fail）。② 禁跨 schema 写护栏 —— `internal/analysis/g2_schema_write_guard_test.go` 的 `TestG2OnlyAnalysisSchemaIsWritable`：go/ast 扫全仓 `.go` 字符串字面量（跳过 `.git` / `vendor` / `node_modules` / `testdata`），写语句（`INSERT` / `UPDATE` / `DELETE` / `TRUNCATE` / DDL）出现 `quant.` / `market.` / `run.` / `risk.` / `strategy.` / `ai.` / `broker.` / `public.` 即红，数据写目标未限定 schema 也红，只读 `SELECT` 不拦。③④ 文档 —— `docs/db-schema.md` 新增 §1.1（五表谁写 / 谁读 / 生命周期 + 保留期）、`benchmarks` 处置段，并订正 §1 现状列。
  - **`benchmarks` 处置（三选一定死）**：**「显式声明：表已建、暂不启用」**。依据：`PG.RegisterBenchmark` 是唯一写路径，`INSERT INTO analysis.benchmarks` 存在但**生产调用为零**（仅测试 / E2E 装配调用），X1b 基准数据尚未接到本仓。启用前置 = **X1b 基准面接通，或 UI 手工登记（另立单）**；本单**不造**基准数据。
  - **保留期**：**90 天**（五表同数）。理由 = 报告可由输入重算（`input_hash` / `params_hash` / `seed` 留痕），不承担审计留痕义务；与 broker 已裁的 90 天保留期同族（`tellurion:SVC-RETIRE-INDEX`）。数值在 G4 runbook 可调，**调整需同批改 `docs/db-schema.md` §1.1**。
  - **破坏验证（真做真还原）**：在 `internal/analysis/pgstore.go` 临时加常量 `g2Breaker`，值为 `UPDATE quant.portfolio_snapshots SET x=1` ⇒ 护栏红：`g2_schema_write_guard_test.go:76: internal/analysis/pgstore.go:301 写语句引用了禁止的 schema 限定 "quant."`，`go test ./internal/analysis -run TestG2OnlyAnalysisSchemaIsWritable -count=1` 退出码 **1**。用备份逐字节还原，还原前后 sha256 同为 **`e29c3be069e3c41d47870ea5c7dc0bcf5954c973fa6d82f5e8861a0060ae7aa6`**（`git status` 中 `pgstore.go` 已无改动），复绿。
  - **门禁（真实退出码）**：`gofmt -l`（本单改动的两个测试文件）无输出；`go build ./...`=**0**、`go vet ./...`=**0**、`go test ./... -count=1`=**0**（`cmd/analyticsservice` / `internal/analysis` / `internal/httpapi` / `internal/upstream` 全 ok）。
  - **未执行（当日早先状态，已被本节顶部真库记录替代）**：真 PG 的迁移重放腿 `TestG2MigrationReplayIsStable` 当时**未执行**——本机 `127.0.0.1:5432` 无监听、Docker 引擎不可用、`ANALYTICS_TEST_DSN` 未设，用例如实 `SKIP`。静态护栏腿与文档腿已全部真跑。
  - **边界**：本单只做本仓 schema 自证；`benchmarks` 的写者启用与上游切读归 core / orchestration 各自单。

<a id="SVC-AN-G4"></a>
### SVC-AN-G4 · 服务就绪门 G4：纯函数口径 · 上游失败语义 · runbook（ADR-036）[P1] ✅（2026-11-07 真库腿补齐）

> 2026-11-07 施工：①~⑥ 全部落地并真跑；当日早先**真 PG 腿未执行**（本机无 PostgreSQL、Docker 引擎不可用）故记 🔶；**晚间已用便携 PostgreSQL 16.2 补齐 PG 起停 / 迁移重放 / `ANALYTICS_TEST_DSN` 集成腿，本单翻 ✅**。

- **① 目标**：把「本仓可复现」与「上游挂了会怎样」两件事写成可核对文档并演练一次——本仓的设计承诺是**纯函数**，这条承诺今天没有运维面支撑。
- **② 上下文**：SYSTEM-DESIGN §4 批量/分析行的关键约束原文：「分析**纯函数**（不读时钟、不读随机，蒙特卡洛必须带 `seed`）」；上游端口未配置时 fail-closed 成 503 `dependency_unavailable`（已落）；`/healthz` 已 200；**缺 `/readyz`（属 G1）、缺超时/重试口径、缺 runbook**（全 workspace `runbook` 只出现在 ADR-036 正文）；出站三条 reader（Result / Benchmark / Artifact）都要求带 Bearer（`internal/upstream/upstream_test.go` 已钉），但超时上界与「上游 5xx 时是否重试」无文档。
- **③ 要求**：① 纯函数不变量的**机械守卫**：静态扫描本仓计算包，出现 `time.Now()` / `rand.` 即红（`seed` 必须显式传入），把 SYSTEM-DESIGN 那句设计约束变成 CI 判据；② 失败语义表：上游 401 / 404（run 不存在）/ 409（结论未就绪）/ 503（上游自身未配）/ 超时五类，各给本仓返回码与是否重试；③ 出站请求给显式超时上界（core 侧 AUD-56 的同型坑：无 `CommandContext` 的子进程挂 601s；本仓是同一条教训的 HTTP 版）；④ 报告体生命周期与保留期（与 `SVC-AN-G2` ④ 同一个数）；⑤ `docs/runbook.md`：起停、看日志、重放迁移、`ANALYTICS_TEST_DSN` 集成腿怎么跑、上游不可达时的排查顺序；⑥ 一次演练：断开上游 ⇒ 本仓返回 503 且**不产出半成品报告**；恢复后同输入两次结果逐位一致（这条同时兑现 ①）。
- **④ 约束与非目标**：不引 APM；不做高可用/多副本；不把随机性引入（要引入必须带 seed）；不改上游；不在本单实现归因输入生产端。
- **⑤ 验收**：① 纯函数守卫红/绿各一次（破坏验证：临时加一处 `time.Now()` ⇒ 红，还原 ⇒ 绿）；② 失败语义表五类各有用例或注明原因；③ 超时用例：注入永不响应的假上游 ⇒ 到上界即失败且有码（去掉上界 ⇒ 红）；④ 演练记录有真退出码，且「同输入两次逐位一致」有输出；⑤ runbook 每条命令当场执行；⑥ 三条命令绿。
- **⑥ 边界**：本仓运维面与不变量守卫；凭证分发归 `tellurion:QT-77`，上游实现归各自仓。
- **⑦ 施工记录（2026-11-07）**：
  - **① 纯函数机械守卫**：`internal/analysis/g4_purity_guard_test.go` 的 `TestG4PureFunctionInvariants`，用 `go/parser` / `go/ast` 扫 `internal/analysis` 全部非测试 `.go`：`time.Now` 出现即红，唯一豁免 `service.go`（时钟注入边界，时间戳只进 `created_at` / `updated_at`）；`math/rand` / `math/rand/v2` import 出现即红，唯一豁免 `montecarlo.go`，且该文件必须存在 `rand.New(rand.NewSource(seed))`、禁止 `rand.Intn` 之类全局源包级函数。无新依赖。
  - **① 破坏验证（真做真还原）**：在 `internal/analysis/metrics.go` 临时加 `var g4Breaker = time.Now()`（含 `"time"` import）⇒ 红：`g4_purity_guard_test.go:93: 本仓计算包必须保持纯函数… metrics.go:9 读取系统时钟 time.Now（计算必须是输入的纯函数）`，`go test ./internal/analysis -run TestG4PureFunctionInvariants -count=1` 退出码 **1**。用备份逐字节还原，还原前后 sha256 同为 **`17C90C969087C0FCE7591F1895F05EAEA2BFD4AA1380F472055894B482160D9C`**，复绿（退出码 0）。
  - **② 五类失败语义**：口径表落在 `docs/api-schema.md` §2.2（401 / 404 / 409 / 503 / 超时 × R1 / X1b / R2 / X5b + 是否重试）。用例：`internal/upstream/g4_failure_test.go` 钉哨兵（401/409/503 → `ErrDependencyUnavailable`，404 → `ErrRunNotFound`；基准面任意非 2xx → `ErrBenchmarkDataUnavailable`；artifact 404 → `IncompleteError{Missing:"holdings"}`），`internal/httpapi/g4_drill_test.go` 的 `TestG4UpstreamFailureWireCodes` 钉 wire 码（上游 401/409/503 → HTTP 503 `dependency_unavailable`，上游 404 → HTTP 404 `run_not_found`）。超时由 ③ 的用例覆盖，折算同 `ErrDependencyUnavailable` → 503。
  - **③ 出站超时上界**：`internal/upstream` 新增 `outboundTimeout`（生产值 **10s**）与 `boundedContext`，`ResultReader.GetResult`、`BenchmarkReader.getJSON`、`ArtifactReader.getJSON`、`SensitivityQueue.Submit` / `Status` 每次请求都套 `context.WithTimeout`——**注入的 `http.Client` 没有 `Timeout` 也兜得住**。用例 `TestG4OutboundRequestHasTimeoutBound`：永不响应的假上游 + `&http.Client{}`，100ms 上界实跑输出 `failed after 100ms with dependency unavailable: … context deadline exceeded`。
  - **③ 破坏验证（真做真还原）**：删掉 `ResultReader.GetResult` 的 `boundedContext` 两行 ⇒ 红：`g4_timeout_test.go:69: GetResult did not return within 2s: 出站请求缺少显式超时上界…`，退出码 **1**。逐字节还原后 sha256 同为 **`63D865CE93E424AE0C6AED9A195A9DB2D80253BE14F68C13D5EECE6BD56D5EAC`**，复绿（退出码 0）。
  - **④ 报告体生命周期与保留期**：`docs/runbook.md` §6 成文，数值直接引用 `docs/db-schema.md` §1.1 的 **90 天**（与 SVC-AN-G2 ④ 同数，未自造）；`db-schema.md` frontmatter 记 G4 引用，数值未改。
  - **⑤ runbook**：新建 `docs/runbook.md`（起停 / 看日志 / 重放迁移 / `ANALYTICS_TEST_DSN` 集成腿 / 上游不可达排查顺序 / 生命周期 / 演练记录）。当日早先实跑（内存档）：`/healthz` = **200 ok**，`/readyz` = **503** + `{"status":"not_ready","store":"memory","missing":["store: postgres (set -dsn / ANALYTICS_DATABASE_DSN)"]}`；`Stop-Process` 后端口不再监听。**晚间真库补齐**：便携 PG 16.2 同上库，真二进制接 `ANALYTICS_DATABASE_DSN` + 四上游 URL ⇒ `/readyz` `200 {"status":"ready","store":"postgres"}`；`pg_ctl stop -m fast` ⇒ `503`（`ALIVE_AFTER_STOP=True`）；`pg_ctl start` ⇒ `200`。**未执行（如实）**：`docker compose` 容器腿（本机 Docker 引擎不可用，不属本单验收）。
  - **⑥ 演练（httptest 真跑）**：`TestG4DrillUpstreamOutageAndDeterministicReplay`。阶段 1 上游 handler hijack 并关闭 TCP 连接 ⇒ `HTTP 503 code=dependency_unavailable`（error 含 `EOF`），`PutReport=0`（无半成品）；阶段 2 恢复后同输入两次 ⇒ `report_id=76d8f1cc2cb77d4ef385921009eabf38c593293be8c78f53c751ba054cff9d9a`、两次 `len=569`、sha256 均为 **`e020eea2268563b09aa5769642f564017aeaf339872d65868a37144101620112`**、`identical bytes=true`、`PutReport=1`。
  - **门禁（真实退出码）**：`gofmt -l .` 无输出（退出码 **0**）；`go build ./...`=**0**；`go vet ./...`=**0**；`go test ./... -count=1`=**0**（`cmd/analyticsservice` / `internal/analysis` / `internal/httpapi` / `internal/upstream` 全 ok）。
  - **未执行（当日早先状态，已被下方真库腿替代）**：真 PG 的迁移重放 / PG Store 用例与 `ANALYTICS_TEST_DSN` 集成腿当时**未执行**——本机 `127.0.0.1:5432` 无监听、Docker 引擎不可用；`TestG2MigrationReplayIsStable` 当时如实 `SKIP`（`ANALYTICS_TEST_DSN is not set`）。未引 APM、未加依赖、未引入无 seed 随机性、未改上游、未动其它仓。
  - **真库腿补齐（2026-11-07 晚，本单翻 ✅）**：便携 PG 16.2 @ `127.0.0.1:55432` / `tellurion_analytics_test`，`ANALYTICS_TEST_DSN` 下：
    - `go test ./internal/analysis -run 'TestG2MigrationReplayIsStable|TestPG' -v -count=1` → `EXIT=0`；`TestG2MigrationReplayIsStable` PASS，日志 `replayed 11 migration statements; fingerprint stable sha256=d6cf49d3a3e22c3a67498276d6c7084955b94aa9c9a17ce7bb66f3f2b064bd69`（五表行数 + 索引集 + 列集打印齐全）；PG Store 七条（`TestPGMigrateIdempotent` / `TestPGReportLifecycle` / `TestPGReportSeedRoundTrip` / `TestPGCompletedReportIsImmutableInDB` / `TestPGBenchmarks` / `TestPGAttributionAndMonteCarlo` / `TestPGSensitivityBackfill`）全 PASS。
    - `go test ./... -count=1` → `EXIT=0`（四包全 ok）；`gofmt -l .` 空输出、`go build`=0、`go vet`=0。
    - 真二进制起停演练见 ⑤（200→503→200）；`docker compose` 容器腿仍未执行（本机 Docker 引擎不可用），不属本单验收。
  - **边界**：本单只做本仓运维面与不变量守卫；凭证分发归 `tellurion:QT-77`，上游实现归各自仓。


## 施工序（候选单，开工前必须展开成六字段）

> 这张表是**施工顺序**，不是任务台账：每条在执行前要展开成六字段单（目标/上下文/要求/约束/验收/边界），并写明冻结契约的路径与节号。
> 顺序有依赖，**不要跳级**：跳序的代价是返工（例：X1a 的协议没冻结就写 aggregator，等于把协议写死在一个服务里）。
> 2026-10-21：候选单已展开为「一、本仓任务」的正式六字段条目（表中「上游单号」指向的 QT 单正文现在就在本仓）。

| 阶段 | 内容 | 上游单号 | 前置 |
|---|---|---|---|
| X4a | metrics + benchmark（同步，只读上游） | `QT-43` | 本仓立项 |
| X4b | attribution（Brinson / 因子） | `QT-43` | X4a |
| X4c | sensitivity + montecarlo（异步 job，`seed` 必填） | `QT-43` | X4a |
| X4d | 报告导出（html / csv；**pdf 已裁为非目标**，R5 2026-10-24） | `QT-43` | X4b |


## 二、跨仓指针（不在本仓，勿双写）

| 单号 | 主题 | 在哪 |
|---|---|---|
| QT-43 | X4 分析服务（基准 / 归因 / 敏感性 / 蒙特卡洛） | 已迁入本仓「一、本仓任务」（2026-10-21；core `tellurion:docs/TASKS.md` 留同号指针） |
| QT-08 | 本仓 CI / AGENTS / 台账由该单一并补齐 | `tellurion:docs/TASKS.md` |
| CT-04 | 编排提交报文形状已落 contracts（`run.ParentSubmitRequest` / `ParentBatchRequest` / `ParentWalkForwardRequest` / `ParentWindows` + 子 run 幂等键） | `tellurion-contracts:docs/TASKS.md`（✅ 2026-11-07，本地 tag `v0.8.0` **未 push**）；本仓 `internal/upstream/sensitivity.go` 的本地提交 DTO 改用契约类型**待立单**（前置 = tag 推远端后升 pin）；本指针不含正文 |

---

<a id="ANALYTICS-METRIC-DRIFT"></a>
### ANALYTICS-METRIC-DRIFT · 与 core 指标实现的漂移检测缺失 [P1] ✅（2026-11-11）

- **① 目标**：让「core 指标」与「本仓同名指标」的漂移变成**可判定**的事实，而不是靠人工比对；这是跨仓 ADR-039 §3 D4-T2「漂移超限」收敛触发条件的量测前置。
- **② 上下文**：ADR-039 判 core 的 `pkg/backtest/metrics` 是运行时权威、本仓是只读参考实现，并要求「同一 golden fixture 在两侧产出的同名指标，连续两个版本相对差 > 1e-9 / 绝对差 > 0.01 元」判漂移。此前两侧各自有单测，但没有任何一条腿把同一份输入喂给两边做对拍。
- **③ 要求**：① 选一次真实 core run 的 artifact（净值 + 交易 + 持仓）冻结成 fixture；② 用本仓 `internal/analysis` 计算与 core 同名的指标并做阈值判定；③ 差异按 B3「以 core 为准」归因本仓；④ 可单测跑；⑤ fixture 生成方式写进测试注释，不许手改数字。
- **④ 约束与非目标**：不 import core 的 `pkg/backtest/metrics`（ADR-0001）；不把 fixture 当权威；不改两侧任何公式来「让对拍变绿」。
- **⑤ 验收**：`go test ./... -count=1` 全绿且对拍腿实际执行；人为把本仓某个指标改 1e-6 ⇒ 对拍红；还原复绿。
- **⑥ 边界**：本仓测试与 fixture；core 侧只提供 artifact 形状，不改 core 代码。
- **重开条件**：本条不挂起——它是 ADR-039 T2 的前置。

> **施工记录（2026-11-11）**：
> - **fixture**：`internal/analysis/testdata/core-run-metrics.golden.json`。**如实标注为 `kind=synthetic_nav`**：确定性 60 点日净值（2025-01-02 起），`core_metrics` 由 core 权威实现 `tellurion/pkg/backtest/metrics.CalculateMetrics` 在 2026-11-11 生成，**不是捕获的真实 run artifact**。fixture 内容 hash pin 在测试里（`5d76f530…`，CRLF 归一化为 LF 后计算，跨平台一致），手改会先被拦下。
> - **对拍腿**：`TestComputedMetrics_NoDriftAgainstCoreGolden` 用本仓 `buildMetricsPayload` 重算 volatility / var_95 / cvar_95，逐项与 fixture 的 core 值比较；阈值 `rel > 1e-9`，基准为 0 时退化为 `abs > 0.01`。
> - **阈值自身**：`TestIsMetricDrift_Thresholds` 钉住判定边界（含 1e-13 浮点噪声不判漂移、2e-9 判漂移），防止有人放大阈值来「变绿」。
> - **门禁（真实退出码）**：`gofmt -l` 空；`go build ./...` / `go vet ./...` / `go test ./... -count=1` 全绿（4 包 ok）。
> - **破坏验证（真做真还原）**：临时把本仓 `calculateVaR` 的分位改为 `idx+1` ⇒ 对拍腿 **FAIL**（`指标漂移 var_95：analytics=-0.009999999999999962 core=-0.010999999999999956`）；还原后 PASS。
> - **未执行（如实）**：③ 的「真实 core run artifact（净值 + 交易 + 持仓）」腿**未跑**——需要带 seed 数据与行情库的真栈。补齐条件：真栈可复跑一次 completed run 后，把其 artifact 替换/新增为本 fixture（`kind=real_run`，记录 run id + 日期），并按 ADR-039 T2 更新 hash 与基线。该腿未落地前，T2 对「真实 run 的天然漂移」仍只有合成序列覆盖。

<a id="AN-GRACEFUL-SHUTDOWN"></a>
### AN-GRACEFUL-SHUTDOWN · 分析服务无优雅停机，SIGTERM 直接掐断在途请求 [P1] ✅（2026-11-12）

- **① 目标**：`cmd/analyticsservice` 收到 SIGTERM/SIGINT 时先停止接受新连接、给在途请求一个有界 drain 窗口再退出，而不是被信号直接杀死。
- **② 上下文（2026-11-11 全面审查 W5-F2，证据 ODR-072 `tellurion-docs:docs/archive/odr/odr-072-audit-wave5-security-reliability-deps.md`）**：`cmd/analyticsservice/main.go:136` 已建 `http.Server`，`:146` `srv.ListenAndServe()` 带 `err != http.ErrServerClosed` 兜底，但**全文件无 `signal.Notify` / `srv.Shutdown` / `NotifyContext`**（grep 零命中）⇒ `ErrServerClosed` 分支是死代码，SIGTERM 走默认处置直接终止进程。同批四仓（data/risk/analytics/strategy）同形缺陷，见各仓 `*-GRACEFUL-SHUTDOWN` 单；A4 停机演练先行。
- **③ 要求**：① 用 `signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)` 或等价机制捕获终止信号；② 信号到达后调 `srv.Shutdown(drainCtx)`，drain 窗口有界（建议 ≤10s）；③ drain 超时则 `srv.Close()` 兜底并非零退出；④ 正常 `ListenAndServe` 返回 `ErrServerClosed` 时退出码 0（顺手把 `!=` 改 `errors.Is` 更稳）；⑤ 启动日志点名 drain 窗口时长。
- **④ 约束与非目标**：不改路由/鉴权/限流/上游 fail-closed 语义；不引入新依赖（标准库 `os/signal` + `context`）；不动 `ResultReader` 与上游装配；不改成「无限等待在途请求」。
- **⑤ 验收**：真起服务（A4 授权）→ 发一个慢请求 → SIGTERM → 断言该请求在 drain 窗口内正常完成、进程退出码 0；破坏验证 = 去掉信号捕获改回裸 `ListenAndServe` ⇒ 慢请求被掐断（连接 reset / 非零退出），还原复绿。`go build/vet/test ./... -count=1` 全绿。
- **⑥ 边界**：本仓 `cmd/analyticsservice/main.go` 的 run/serve 段；其余三仓停机归各自单。
- **owner**：待定

> **施工记录（2026-11-12）**：
> - **落点**：`cmd/analyticsservice/main.go`——`main` 用 `signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)` 捕获终止信号，`net.Listen` 先建 listener（端口冲突立即失败），新增 `serve(ctx, srv, ln, drain)`：`srv.Serve(ln)` 跑在 goroutine，ctx 取消后 `srv.Shutdown` 有界 drain（`drainTimeout = 10s`），超时 `srv.Close()` 强制断开并返回错误（`main` 经 `log.Fatalf` 非零退出）；`ErrServerClosed` 改用 `errors.Is`，正常关闭返回 nil（退出码 0）；启动日志点名 drain 窗口。
> - **用例**：`cmd/analyticsservice/main_test.go` 新增两条（真 listener + 真 HTTP 请求，用 `cancel()` 等价 SIGTERM；Windows 不支持向子进程投递 SIGTERM/os.Interrupt，故走与 main 相同的 `serve` 路径）：`TestServeDrainsInFlightRequestsOnSignal`（慢请求在 drain 窗口内 200 完成、serve 返回 nil、处理器在 serve 返回前已结束）与 `TestServeDrainTimeoutForcesClose`（drain=10ms 小于处理器 500ms ⇒ serve 非 nil、请求被强制断开，证明窗口有界）。
> - **验收（真实输出）**：`go build ./...` 通过；`go vet ./cmd/analyticsservice` 无输出；`go test ./cmd/analyticsservice -count=1` → `ok tellurion-analytics/cmd/analyticsservice 0.404s`。
> - **破坏验证（真做真还原）**：把 `serve` 的 ctx.Done 分支改成「收到信号立即 `return nil`」（删掉 `Shutdown` 块）⇒ `TestServeDrainsInFlightRequestsOnSignal` 红（`main_test.go:136: serve returned before the in-flight handler finished (request not drained)`）；逐字还原后同一命令复绿。

<a id="AN-REPORT-CONFLICT-409"></a>
### AN-REPORT-CONFLICT-409 · 写侧不可变冲突 `ErrReportConflict` 被误归 500 internal [P3] ✅（2026-11-12）

- **① 目标**：让「同 `report_id` 异内容」这类写侧不可变冲突回 **409**（带稳定 wire code），而不是落进 `classify` 的 `default` 被报成 500 `internal`——调用方据此能区分「我重复提交了不同内容」（不可重试）与「服务真坏了」（可重试）。
- **② 上下文（2026-11-11 全面审查 W2-F12，证据 ODR-069 `tellurion-docs:docs/archive/odr/odr-069-audit-wave2-core-architecture.md`）**：`internal/analysis/errors.go:18` 定义 `ErrReportConflict`；`internal/analysis/pgstore.go:126`（注释「已存在且 completed：只允许同键同内容（no-op），否则 ErrReportConflict」）及 `:194/:267/:295/:349/:354/:360` 多处 `return ErrReportConflict`（PutReport/PutAttribution/PutMonteCarlo 写侧）。但 `internal/httpapi/api.go:357-393` 的 `classify()` switch **没有 `ErrReportConflict` 分支**（grep 零命中）⇒ 落 `default: return http.StatusInternalServerError, "internal", nil`。语义上这是 409 Conflict（资源已存在且不可变），却报成 500。`docs/api-schema.md §2` 的 409 词表（`run_result_*` / `benchmark_data_unavailable` / `report_not_ready`）也未登记写侧冲突码。
- **③ 要求**：① `classify()` 增 `case errors.Is(err, analysis.ErrReportConflict): return http.StatusConflict, "report_conflict", nil`（wire code 名以 api-schema 词表为准，施工时定稿）；② `docs/api-schema.md §2/§3` 登记该 409 码与「同键同内容 no-op / 同键异内容 409 不可重试」的幂等语义；③ 补一条用例：PutReport 同键异内容 ⇒ 409 `report_conflict`（不是 500）。
- **④ 约束与非目标**：不改 `ErrReportConflict` 的触发条件与 pgstore 写侧逻辑（只改 HTTP 归类）；不动读侧 `run_result_*` 三态码；不引入新哨兵；不改 `reports_completed_immutable` 约束。
- **⑤ 验收**：新用例断言写侧冲突 = 409 + 登记码；破坏验证 = 删掉 `classify` 的新分支 ⇒ 用例红（回落 500），还原复绿；`go build/vet/test ./... -count=1` 全绿；api-schema 词表与代码一致。
- **⑥ 边界**：本仓 `internal/httpapi/api.go` 的 `classify` + `docs/api-schema.md` 词表 + 一条用例；写侧领域逻辑不动。
- **owner**：待定

> **施工记录（2026-11-12）**：
> - **落点**：`internal/httpapi/api.go` 的 `classify()` 增 `case errors.Is(err, analysis.ErrReportConflict): return 409, "report_conflict", nil`（wire code 定稿 `report_conflict`，snake_case 与既有词表一致）。写侧领域逻辑、`run_result_*` 读侧三态码、`reports_completed_immutable` 约束均未改。
> - **文档**：`docs/api-schema.md §2` 词表新增「写侧不可变冲突 → 409 `report_conflict`（不可重试）」一行；§3 写死「同键同内容 no-op / 同键异内容 409 不可重试」语义并点名锚点用例；`docs/ARCHITECTURE.md §9.4` 错误码说明补一句「`report_conflict` 对全部写端点生效」，`§9.8` 落地包文件表 13 词 → 14 词（与 api-schema §2 双向一致的如实回填）。
> - **用例**：`internal/httpapi/api_test.go` 新增 `TestReportConflictIs409`：`conflictStore`（嵌入 `analysis.Memory`、`PutReport` 恒返 `ErrReportConflict`）驱动 `POST /api/analysis/metrics`，断言 409 + `code=report_conflict` 且 `error` 不是 `internal error`。
> - **验收（真实输出）**：`go test ./internal/httpapi -run TestReportConflictIs409 -count=1 -v` → `PASS`；全量 `go build ./... && go vet ./... && go test ./... -count=1` 全绿（4 包 ok）。
> - **破坏验证（真做真还原）**：临时删掉 `classify` 的 `ErrReportConflict` 分支 ⇒ 同一用例红（`got 500 map[code:internal error:internal error], want 409 report_conflict`，日志 `httpapi: internal error: report conflict`）；逐字还原后复绿。

<a id="X-DEP-BUMP-CONSUMERS"></a>
### X-DEP-BUMP-CONSUMERS · 消费方依赖抬升（本仓部分，跨仓伞 `tellurion:X-DEP-BUMP-CONSUMERS`）

> **施工记录（2026-11-12）**：
> - **首轮（`19a2246`）**：kit `v0.2.0 → v0.5.0`、`go` directive `1.25.0 → 1.26.11`（pgx 本仓已是 `v5.11.0`，无需再动）；AGENTS §4 同批对齐；CI 增 `-race` 与 `staticcheck`。**但漏了伞单 ③-② 的 `govulncheck` 门** —— 台账当时未单独立条，属「pin 升了、门没加」的半完成。
> - **回补（本次提交）**：`.github/workflows/ci.yml` 在 `Vet` 之后新增 `Govulncheck` 步（`go run golang.org/x/vuln/cmd/govulncheck@latest ./...`），与 core 腿同一做法。
> - **验收（真实输出）**：`govulncheck ./...` → `Your code is affected by 0 vulnerabilities.`，EXIT=0（另有 3 条模块级不可达漏洞，只计数不失败）。
> - **破坏验证（真做真还原）**：`go mod edit` 把 kit 降回 `v0.2.0`、pgx 降回 `v5.7.3` 并 `go mod tidy` ⇒ `govulncheck` 报 `GO-2026-5004`、EXIT=1；从备份逐字节还原 `go.mod` / `go.sum`（SHA256 与降版前一致：`go.mod D11C03BC…F6A1`、`go.sum BDC1D020…6BBB`）后复跑 EXIT=0。
> - **门禁**：`gofmt -l .` 无输出；`go build/vet/test ./... -count=1` 全绿（4 包 ok）。
> - **边界**：只动本仓 CI；其余消费仓由各自伞腿承担。

---

## 2026-11-13 收口

<a id="ANALYTICS-CI-GATES"></a>
### ANALYTICS-CI-GATES · CI 起 PG 并设覆盖率门（3 条 DB 用例不再 skip）[P2] ✅ 2026-11-13

> 档 4（测试）· 来源：03-testing P1-3 / P2-2 · 顺序 4-8 · 依赖：core 伞 `X-COVERAGE-FLOOR`

- **① 目标**：CI 真跑 DB 腿（3 条按设计 skip 的用例），并补覆盖率门。
- **② 上下文**：Test job 无 postgres service / 无 DSN，库侧用例长期 skip；本仓迁移入口与 DSN 变量名施工时以测试代码为准确认。
- **③ 要求**：① 加 `postgres:16` service + healthcheck；② 注入 DSN；③ Test 前应用本仓迁移；④ 本地无 DSN 仍 skip；⑤ 覆盖率门 = 实测 - 5。
- **④ 约束与非目标**：不改业务代码；不把 skip 改成假通过；不把 analytics 拉进主流程。
- **⑤ 验收**：CI 中 DB 用例 PASS（数量 > 0）；删测试 ⇒ 门红；本地无 DSN ⇒ skip 且原因可读。
- **⑥ 边界**：本仓 CI + 测试夹具。

**施工记录（2026-11-13）**：DSN 变量按代码取 `ANALYTICS_TEST_DSN`；迁移入口 = `internal/analysis` 内嵌 DDL，真库用例在 `OpenPG` 后调 `Migrate`，CI 不另设迁移步（避免与内嵌 DDL 双写漂移）。CI 起 `postgres:16` service（`pg_isready -U postgres -d tellurion_analytics_test`）+ 注入 DSN；`Test` 步改 `go test -p 1 ... -coverprofile` + 覆盖率门。`-p 1` 是实测必需：`Migrate` 的 `DROP/CREATE TRIGGER` 需 `reports` AccessExclusive 锁，与其他包并发写会真 deadlock（SQLSTATE 40P01）。**实测（隔离 PG16 容器 55432 / 库 `tellurion_analytics_test`，未碰部署库）**：带 DSN `112 PASS / 1 SKIP`、覆盖率 `77.1%`；无 DSN `103 PASS / 10 SKIP`。单内「3 条」是旧口径，**实测库侧 9 条**由 SKIP 转 PASS，余 1 条 `TestSensitivityEndToEndWithOrchestrationProcess` 需 `ORCHESTRATION_TEST_DSN`+编排进程，按设计 skip。门 = 77 取整 - 5 = **72%**。破坏验证真做真还原：删 `internal/analysis/pgstore_test.go` ⇒ 同包 helper 缺失、测试步 `EXIT=1` 红，`git checkout` 还原后复绿；另实测可编译单文件最大影响 4.6 点（删 `internal/analysis/sensitivity_test.go` ⇒ 72.5%），故 5 点余量按「防累计漂移」定位，已如实写入 `AGENTS.md`。

<a id="AN-SERVICE-PROBE-NAME"></a>
### AN-SERVICE-PROBE-NAME · `SERVICE.md` 探针名改 `/healthz` [P2] ✅ 2026-11-13

> 档 5（文档与代码一致性）· 来源：04-doc-consistency P2-1 · 顺序 5-5 · 依赖：无

- **① 目标**：消除 analytics 仓内两份文档对同一探针的互相矛盾。
- **② 上下文**：`SERVICE.md:80`、`:100` 写 `GET /health`；代码实际注册 `/healthz`（`cmd/analyticsservice/main.go`），同仓 `docs/api-schema.md` §4 也写 `/healthz`。
- **③ 要求**：`SERVICE.md` 两处改为 `/healthz`；全文扫 `/health` 残留（区分"历史记录"与"现状陈述"）；必要时在探针段写"以代码为准"。
- **④ 约束与非目标**：不改代码；不改 `api-schema.md`（已正确）；不动历史归档。
- **⑤ 验收**：仓内活跃文档 0 处把现状探针写成 `/health`；`grep -rn "GET /health\b" SERVICE.md` 0 命中；与代码/契约一致。
- **⑥ 边界**：`tellurion-analytics/SERVICE.md`。

**施工记录（2026-11-13）**：`SERVICE.md:80` 改 `GET /healthz`（注明规范名来自代码 `healthzPath`、容器 `HEALTHCHECK` 消费），`:100` 排障首步同步改 `/healthz`；全文扫描另发现 `docs/runbook.md:236` 的现状陈述写 `/health`，一并改 `/healthz`。归档文件里的历史记录保留原样。复核：`SERVICE.md` 对 `GET /health` 0 命中；活跃文档中仅剩本单原文（已随本节入归档）与历史归档出现旧名。未改代码与 `api-schema.md`。

---

## 2026-11-30 收口

<a id="ANALYTICS-V2-P1C-ROLLING-CORRELATION"></a>
### ANALYTICS-V2-P1C-ROLLING-CORRELATION · 新策略与已有策略集的滚动相关性判定 [P1] ✅（2026-11-30）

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

**施工记录（2026-11-30，commit `4e4eaee`）**：

- **实现**：`internal/analysis/rolling.go`（口径常量 `DefaultCorrelationWindow=60` / `RollingStep=20` / `MinRollingSamples=40` / `DefaultRollingThreshold=0.5` / `RollingMethodVersion="rolling-pearson.v1"`、请求校验归一化、`attachRollingSection` 滚动窗口与 `max_corr` / `pass`）；`correlation.go` 抽出 `prepareReturns` / `equityReturns` 供矩阵与滚动共用；`service.go` 的 `Correlation(ctx, CorrelationRequest)` 接收整份请求（滚动参数进 `params_hash`，纯矩阵模式哈希形状与旧实现一致）；`errors.go` 新增 `ErrInsufficientSample`；`httpapi/api.go` 的 `classify` 映射 `409 insufficient_sample`。滚动模式 `run_ids` 可省略（矩阵取基线与候选并集），`baseline_run_ids` 缺省 / `candidate_run_id` 缺省 / candidate 混入基线 / 阈值越界 ⇒ 400。
- **文档**：`api-schema.md` §1 端点行、§2 词表（`insufficient_sample`）、§3 幂等（滚动参数进 `params_hash`、旧哈希不变）与滚动判定口径小节；`ARCHITECTURE.md` §9.4 correlation 行、§9.6 滚动口径版本策略、§10 P1c 标已落；`dataflow.md` 同步链路与 §4 第 9 条不变量。
- **判据怎么验**：① 三条验收用例 PASS（高相关 `pass=false`、正交对 `pass=true`、样本不足 `ErrInsufficientSample`）；另补 `MidPairThresholdDecides`（窗口相关 0.6：默认阈值 `pass=false`、放宽到 0.7 `pass=true`）钉住阈值分支；`MultipleBaselines` / `DegenerateWindow` / `RollingRunTooShort` / `RequestValidation` 覆盖多基线、窗口退化、点数不足与参数校验。② `TestCorrelation_RollingPayload` 断言响应含四个新字段、`baseline_run_ids` 缺省 400、样本不足 409 `insufficient_sample`，并重复提交核对 `rolling[]` 复算一致。
- **覆盖率（本机隔离 PG 库 `tellurion_analytics_test`，非部署库；`-p 1`）**：`internal/analysis` **81.1%**、`internal/httpapi` **86.8%**、total **78.7%**（CI 门 72%，基线 77.1%）；按 diff 统计新增语句 **111/111 = 100%**。
- **破坏验证（真做真还原，SHA256 校验）**：`DefaultRollingThreshold 0.5 → 0.99` ⇒ `TestRollingCorrelation_MidPairThresholdDecides` 红；删 `payload.MethodVersion = RollingMethodVersion` ⇒ `TestRollingCorrelation_HighPairFails` 与 `TestCorrelation_RollingPayload` 红；`rolling.go` 从备份逐字节还原（SHA256 `7F090F3D…B101` 前后一致）后全绿。注：阈值升到 0.99 不会翻转「相关 0」的用例（0 仍小于 0.99），故以 0.6 的中等相关对作为阈值绊线，语义等价且真能红。
- **门禁**：`gofmt -l .` 无输出；`go build ./... && go vet ./...` 全绿；`go test -p 1 ./... -count=1`（带 DSN）4 包全 ok。
- **边界**：只动本仓；未跨仓查资产库 / run 表，`baseline_run_ids` 由调用方显式传入。
