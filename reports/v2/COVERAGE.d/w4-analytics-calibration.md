# W4-analytics · E-V06-2 真实数据校准登记

- 会话/任务：analytics 侧 W4 `ANALYTICS-V2-W4-CALIBRATION`（`E-V06-2` 真实数据校准报告）
- 登记日：2026-12-01
- 来源：`tellurion-docs:docs/design/v2-0-implementation-design.md` §1 V-06「校准取数落点」

## [R]/[Q] 登记项

- `E-V06-2` — 真实数据校准报告（GBM / OU）：同目录 `calibration.md`（三问 + 逐票参数与诊断 + 未覆盖项）+ `metrics.json`（同一次计算的指标）+ `mutation.log`（改坏/还原证据）。取数走 data 数据集面（`/datasets/resolve` → `/datasets/{hash}/identity` → `/datasets/{hash}`，跨重启走 `/export`），身份 404 或 `data_version_registered=false` 时不复用、不声称重放一致；夹具见 `internal/analysis/testdata/calibration/<dataset_snapshot_hash>/`。外仓腿归属：`tellurion-kit:statistics/process`（估计器，已交付 `v0.6.0`）、`tellurion-data`（数据集身份面与 export，`aab2361`）。
