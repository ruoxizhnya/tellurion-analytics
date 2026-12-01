# E-V25-2 · 影子对照增量报告（ΔSharpe / ΔMaxDD / ΔTurnover / 容量）

- 生成方式：`go test ./internal/analysis -run TestShadowDelta -count=1 -v` 的真实计算结果
  （数字由同一渲染函数从 `EvaluateShadow` 的输出生成，入库版本逐字节比对）。
- 口径：`shadow.delta.v1`；指标注册 `shadow-data-pack-v3`，指纹 `8284ddff63b3923938fc4efedf93452f70dde8c1dd097efaede0b9539e35926c`（封存后不可改，ADR-048 D3）。
- 失败语义：样本 < 20 期或未封存/指纹不符一律拒绝出报告（缺 CI 即不完整）。

## 1. 实测增量（候选 − 基线，bootstrap 1000 次，0.9500 区间）

| 指标 | metric_caliber_id | 基线 | 候选 | Δ | 区间下限 | 区间上限 |
|---|---|---|---|---|---|---|
| sharpe | `metrics.sharpe.daily.v1` | 0.0672 | 0.2963 | 0.2291 | 0.0476 | 0.3964 |
| max_drawdown | `metrics.max_drawdown.daily.v1` | 0.1248 | 0.0649 | -0.0599 | -0.1353 | 0.0175 |
| turnover | `metrics.turnover.daily.v1` | 0.5392 | 0.3399 | -0.1993 | -0.2048 | -0.1940 |
| capacity | `metrics.capacity.daily.v1` | 4963435.5333 | 7979927.0574 | 3016491.5241 | 2958208.7915 | 3076836.1711 |

## 2. 结论

- 主指标 verdict：`improved`（方向按预注册 `higher_is_better`）；
- 约束指标全部满足：`true`；
- 报告完整（四条区间齐备）：`true`。

## 3. 未覆盖的外仓腿

- `I-V25.P1/P2`（基线身份与口径版本化 / 影子撮合与账本同模式）归 `tellurion:pkg/backtest` 与 strategy；
- `I-V25.P4`（影子任务调度与同点回放）归 `tellurion-orchestration`；
- `I-V25.P6`（晋级门禁）归 `tellurion-strategy`。本文件只覆盖 analytics 侧的增量报告腿。
