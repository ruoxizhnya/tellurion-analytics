# W3-analytics · v2.0 W3 分析能力登记

- 会话/任务：analytics 侧 W3（`I-V37.*` TCA / `I-V24.*` 参数高原 / `I-V25` analytics 腿 /
  `I-V26.*` 分行情归因 / `I-V05.P3` 边际贡献）
- 登记日：2026-12-01
- 来源：`tellurion-docs:docs/design/v2-0-implementation-design.md` §2.2 W3 与 §3 验收矩阵

## [R]/[Q] 登记项

- `E-V37-1` — TCA 逐笔流水线与分解归因（I-V37.P1/P3）：同目录 `tca.md`（实测数字与逐笔明细）+ `metrics.json`（同一次计算的指标）+ `mutation.log`（改坏/还原证据）。外仓腿：无（逐笔分解提供方 `tellurion:pkg/ledger` 已落账，本仓只消费）。
- `E-V37-2` — TCA 聚合与月度报告（I-V37.P2/P6）：同目录 `tca.md`（多维聚合 + 按日聚合 + 高滑点标的）+ `metrics.json` + `mutation.log`。外仓腿：无。
- `E-V37-3` — TCA 改进前后对照（I-V37.P5）：同目录 `improvement.md`（前后对照与 verdict）+ `metrics.json` + `mutation.log`。外仓腿归属：`tellurion:pkg/marketimpact` + `tellurion-risk`（`I-V37.P4` 成本假设包版本化与审批，本仓不实现回灌）。
- `E-V24-1` — 参数高原热力图与邻域统计（I-V24.P1/P2）：同目录 `plateau-map.md`（3×3 热力图 + 邻域统计）+ `metrics.json` + `mutation.log`。外仓腿：无。
- `E-V24-2` — 参数高原选择规则（I-V24.P3）：同目录 `plateau.md`（成片高原/孤立尖峰/样本不足三种形态的 verdict 与拒绝理由）+ `metrics.json` + `mutation.log`。外仓腿：无。
- `E-V24-3` — PBO / CSCV（I-V24.P4）：同目录 `pbo.md`（真优势 vs 完全抗相关两种夹具的 PBO 与晋级结论）+ `metrics.json` + `mutation.log`。外仓腿归属：`tellurion-orchestration:internal/plan`（`I-V24.P6` 网格回测预算与缓存）。
- `E-V24-4` — 参数网格 IS/OOS 相关性（I-V24.P5）：同目录 `plateau-oos.md`（同向/取负两种序列的相关系数与复核结论）+ `metrics.json` + `mutation.log`。外仓腿：无。
- `E-V25-2` — 影子对照增量报告（I-V25.P3/P5）：同目录 `delta.md`（ΔSharpe/ΔMaxDD/ΔTurnover/容量 + bootstrap 区间 + 预注册指纹）+ `metrics.json` + `mutation.log`。外仓腿归属：`tellurion:pkg/backtest` 与 `tellurion-strategy`（`I-V25.P1/P2/P6` 基线身份、口径版本化、晋级门禁）、`tellurion-orchestration:internal/queue`（`I-V25.P4` 影子任务与同点回放）。
- `E-V26-1` — 分行情切片指标与归因分解（I-V26.P1/P2/P4）：同目录 `slices.md`（四档切片实测指标 + 行业/风格/成本分解与残差）+ `metrics.json` + `mutation.log`。外仓腿：无（`I-V26.P6` 的 `tellurion:pkg/risk` 消费腿另见 E-V26-3）。
- `E-V26-2` — 切片小样本纪律（I-V26.P3）：同目录 `small-sample.md`（阈值实测 + 夹具各切片判定 + 落证保留情况）+ `metrics.json` + `mutation.log`。外仓腿：无。
- `E-V26-3` — 可复核的切片标准报告与落证（I-V26.P5/P6）：同目录 `reviewable.md`（章节总览 + 交易清单 + 落证候选）+ `metrics.json` + `mutation.log`。外仓腿归属：`tellurion:pkg/risk`（`I-V26.P6` 的必亏环境识别与消费腿，本仓只出切片证据）。
- `E-V05-2` — 数据源边际贡献（I-V05.P3）：同目录 `contribution.md`（IC 与 ΔSharpe/ΔMaxDD/ΔTurnover + bootstrap 区间 + 噪声对照）+ `metrics.json` + `mutation.log`。外仓腿：无（权威净值/回撤口径在 `tellurion:pkg/backtest/metrics`，本仓按 ADR-048 D1 只做参考实现）。
