# W4-analytics · v2.0 W4 压力/合成数据与研究增强登记

- 会话/任务：analytics 侧 W4（`I-V14.P1/P3/P4/P5` 压力与合成数据 / `I-V08.P5` regime 研究 /
  `I-V38.P3` 必亏环境 OOS 研究 / `I-V14.P6` 使用纪律）
- 登记日：2026-12-01
- 来源：`tellurion-docs:docs/design/v2-0-implementation-design.md` §2.2 W4 与 §3 验收矩阵

## [R]/[Q] 登记项

- `E-V14-1` — 风格化事实通过或明确记录降级（I-V14.P1/P3/P4/P5）：同目录 `stylized-facts.md`（五种事实逐条实测：源 vs moving_block vs stationary vs iid 正态）+ `metrics.json`（同一次计算的指标）+ `mutation.log`（改坏/还原证据）。外仓腿归属：`tellurion-kit:statistics/process`（`I-V06.P1` 估计器库 → `I-V14.P2` GARCH/GJR；kit `v0.6.0` 已交付，本仓 GARCH/GJR 两行已在报告中）、`tellurion:pkg/risk`（`I-V08.P3` 真实 regime 标签，未交付 ⇒ 条件生成走回退分支）。
- `E-V14-2` — 数千路径生存率（I-V14.P1/P5）：同目录 `survival.md`（5000 条移动块路径的生存率与路径分布）+ `metrics.json` + `mutation.log`。外仓腿：无（本仓只做生成与判定；真实数据复验需 data 服务供数，本仓不抓数）。
- `E-V14-3` — 复现性 + 合成数据用途纪律（I-V14.P6）：同目录 `reproducibility.md`（同参两次同一报告身份/同一字节、换 seed 必不同、非压力用途 400 拒绝）+ `metrics.json` + `mutation.log`。外仓腿：无。说明：设计 §3 标 `[T]`，本仓按 `[R]` 登记并补实测报告，强度不低于原验收。
- `E-V08-3` — OOS 增益或回退记录（I-V08.P5）：同目录 `regime-study.md`（稳定性诊断 + IS 选包 + OOS ΔSharpe 与区间 + 两份夹具的 adopted/keep_rules 结论）+ `metrics.json` + `mutation.log`。外仓腿归属：`tellurion:pkg/risk`（`I-V08.P1/P3/P4`，`TestRegimeRouting` 未建）、`tellurion-kit:statistics/process`（`I-V08.P2/P6` HMM 与滚动重估，未交付）。
- `E-V38-1` — 必亏环境 OOS 识别（I-V38.P3）：同目录 `failure-regime.md`（逐期混淆矩阵 + **段级判定**：三段失败环境在 OOS 内的识别/滞后/未识别原因、特征缺失段的「无法判定」点名）+ `metrics.json` + `mutation.log`。输入是合成夹具（报告头已声明不是市场数据）。外仓腿已于 2026-12-01 交付：`tellurion:pkg/risk`（`I-V38.P1` 特征 `TestFailureFeatures`、`I-V38.P4/P5` 滞后确认 `TestRegimeConfirmation` 与影子记录 `TestDormancyShadow`）、`tellurion-risk:internal/rule`（`I-V38.P2` 阈值登记 `TestFailureRegimeRule`）、`tellurion-risk:internal/event`（`I-V38.P6` 审计 `TestRegimeAudit`）。

## 挂起与外仓腿（非登记，便于 cross-ref）

- `I-V14.P2`（GARCH/GJR）：**2026-12-01 已收口**。kit `v0.6.0` 交付 `statistics/process`（GBM/OU 估计 + 诊断）后，本仓在 `internal/analysis/stress/garch.go` 落 GARCH(1,1)/GJR 的高斯 MLE（kit 明确不含 GARCH 与通用迭代优化器）+ 条件波动路径生成 + `EvaluateGARCHFacts` 接线；`E-V14-1` 报告新增 GARCH/GJR 两行（两者均因 `fat_tails` 未通过而不采用——高斯新息不复制跳空厚尾，如实记录）。
- `E-V06-2`（真实数据校准报告）：**2026-12-01 已收口**（`475be84`）。取数走 data 数据集面（`/datasets/resolve` → `/identity` → `/datasets/{hash}`，跨重启走 `/export`），估计器取 kit `v0.6.0`；产物与登记见 `COVERAGE.d/w4-analytics-calibration.md`。`BenchmarkReader` 仍是 benchmark 语义，未作校准输入。
- `I-V08.P1/P2/P3/P4/P6`、`I-V38.P1/P2/P4/P5/P6`：归 `tellurion` / `tellurion-kit` / `tellurion-risk`，本会话不越界。
- `V-07` / `V-15`：整体仍挂起，本会话未触碰。
