# E-V24-1 · 参数高原热力图与邻域统计

- 生成方式：`go test ./internal/analysis -run TestPlateauNeighborhood -count=1 -v` 的真实计算结果
  （数字由同一渲染函数从 `EvaluateNeighborhood` 的输出生成，入库版本逐字节比对）。
- 网格（预注册，改轴/改值 = 新 `grid_id`）：`grid-ma-cross-v1`；轴序 lookback × threshold。
- 失败语义：邻域已评估点数 < 5 时 `usable=false`，只给热力图不下结论。

## 1. 邻域统计（中心 `lookback=10|threshold=0.2`）

| 指标 | 实测 |
|---|---|
| metric_caliber_id | `plateau.neighborhood.v1` |
| 邻域点数 / 已评估 | 9 / 9 |
| 均值 Sharpe | 0.8778 |
| 标准差 | 0.2991 |
| 最差分位（p10） | 0.5800 |
| 胜率均值 | 0.5322 |
| 换手均值 | 0.3144 |

## 2. 热力图（Sharpe，`*` = 中心，`-` = 未评估）

| lookback \ threshold | 0.1000 | 0.2000 | 0.3000 |
|---|---|---|---|
| 5.0000 | 0.8000 | 0.9000 | 0.7000 |
| 10.0000 | 1.2000 | 1.4000* | 1.1000 |
| 20.0000 | 0.6000 | 0.7000 | 0.5000 |

## 3. 结论

邻域可下结论：均值 0.8778、最差分位 0.5800，形态是成片高原而非单点尖峰（选择规则见 E-V24-2）。
