# E-V05-2 · 数据源边际贡献评估

- 生成方式：`go test ./internal/analysis -run TestContribution -count=1 -v` 的真实计算结果
  （数字由同一渲染函数从 `EvaluateContribution` 的输出生成，入库版本逐字节比对）。
- 口径：`contribution.marginal.v1`；IC = 因子值与前瞻收益的 Pearson 相关；
  ΔSharpe/ΔMaxDD/ΔTurnover 均为「含数据源 − 不含」的 bootstrap 1000 次，0.9500 区间。
- 失败语义：样本 < 20 期 ⇒ 不可判定；因子无方差 ⇒ 拒绝出 IC。
- **权威口径提示**：净值/回撤/Sharpe 的唯一定义在 core `pkg/backtest/metrics`（ADR-048 D1），此处是参考实现。

## 1. 实测结果（数据源 `datasource.orderflow.v2`，样本 500 期）

| 指标 | 基线 | 含数据源 | Δ | 区间下限 | 区间上限 |
|---|---|---|---|---|---|
| sharpe | -0.0143 | 0.3447 | 0.3590 | 0.2359 | 0.4892 |
| max_drawdown | 0.1480 | 0.0307 | -0.1173 | -0.2650 | -0.0312 |
| turnover | 0.4384 | 0.3899 | -0.0485 | -0.0523 | -0.0448 |

| IC | 区间 |
|---|---|
| 0.8916 | [0.8746, 0.9070] |

## 2. 结论

- verdict：`contributes`（判据：ΔSharpe 区间下沿 > 0 才算有正贡献）；
- 对照：把增强侧换成纯噪声后的 verdict = `no_evidence`（ΔSharpe 的区间下沿未大于 0：无证据表明有正贡献）。
