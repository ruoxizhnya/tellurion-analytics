# E-V24-2 · 参数高原选择规则（拒绝孤立尖峰）

- 生成方式：`go test ./internal/analysis -run TestPlateauSelect -count=1 -v` 的真实计算结果
  （数字由同一渲染函数从 `SelectPlateauPoint` 的输出生成，入库版本逐字节比对）。
- 规则：该点为全域峰值、且邻域（不含自身）均值 < 全域中位数 ⇒ `rejected_isolated_spike`；
  邻域已评估 < 5 点 ⇒ `undetermined`（不给 accepted）。

## 1. 三种形态的实测对照

| 形态 | 中心 Sharpe | 邻域均值 | 全域中位数 | verdict | accepted |
|---|---|---|---|---|---|
| 成片高原 | 1.4000 | 0.8125 | 0.8000 | `accepted_plateau` | true |
| 孤立尖峰 | 2.5000 | 0.3175 | 0.3500 | `rejected_isolated_spike` | false |
| 样本不足 | 1.4000 | 0.9000 | 0.8500 | `undetermined` | false |

## 拒绝理由（原文）

- 孤立尖峰：该点是全域峰值，但邻域均值 (0.3175) 低于全域中位数 (0.3500)：孤立尖峰不算高原
- 样本不足：样本不足：邻域已评估 4 < 5，不可判定
