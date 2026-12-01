# E-V24-4 · 参数网格 IS/OOS 相关性联动

- 生成方式：`go test ./internal/analysis -run TestPlateauOOS -count=1 -v` 的真实计算结果
  （数字由同一渲染函数从 `CorrelatePlateauOOS` 的输出生成，入库版本逐字节比对）。
- 规则：网格点上 IS 与 OOS 的 Pearson 相关 < 阈值 ⇒ pass=false，必须复核选择规则；
  样本不足（< 5 点）或任一侧方差为 0 ⇒ known=false。

## 1. 两种序列的实测结论

| 序列 | 点数 | 相关系数 | 阈值 | known | pass |
|---|---|---|---|---|---|
| 同向 | 9 | 0.9965 | 0.3000 | true | true |
| 反向 | 9 | -1.0000 | 0.3000 | true | false |

## 2. 网格点对照（顺序 = 预注册网格展开顺序）

| # | 点 | IS Sharpe |
|---|---|---|
| 1 | lookback=5|threshold=0.1 | 0.8000 |
| 2 | lookback=5|threshold=0.2 | 0.9000 |
| 3 | lookback=5|threshold=0.3 | 0.7000 |
| 4 | lookback=10|threshold=0.1 | 1.2000 |
| 5 | lookback=10|threshold=0.2 | 1.4000 |
| 6 | lookback=10|threshold=0.3 | 1.1000 |
| 7 | lookback=20|threshold=0.1 | 0.6000 |
| 8 | lookback=20|threshold=0.2 | 0.7000 |
| 9 | lookback=20|threshold=0.3 | 0.5000 |

## 3. 结论

反向序列未通过（corr -1.0000）：IS/OOS 相关性低于阈值，需复核选择规则
