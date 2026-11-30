# E-V37-1 · TCA 逐笔流水线与分解归因

- 生成方式：`go test ./internal/analysis -run "TestTCAPipeline|TestTCAAttribution" -count=1 -v` 的真实计算结果
  （数字由同一渲染函数从 `BuildTCAReport` / `Attribute` 的输出生成，入库版本逐字节比对；不是手写期望值）。
- 边界（ADR-048 D4/D5）：逐笔分解归 core `pkg/ledger`；本仓只消费账本 bps，**不重算**；
  `arrival_price` 未覆盖的成交计「不可判定」且不进均值。
- 夹具：14 笔合成成交（12 笔完整分解、其中 1 笔故意不平 1bp；1 笔缺 impact；1 笔缺 arrival）。

## 1. 账本消费口径

| 项 | 取值 |
|---|---|
| metric_caliber_id | `tca.notional-weighted.v1` |
| 聚合权重 | `notional`（按成交额加权） |
| 最小可用样本 | 5 笔 |
| 分解恒等式容差 | 1e-06 bps |

## 2. 实测汇总

| 指标 | 实测 |
|---|---|
| 成交笔数 | 14 |
| 可用笔数（arrival 与 total/fee 可判定） | 13 |
| 可分解笔数（timing/impact/residual 全可判定） | 12 |
| 不可判定笔数 | 1 |
| 成交额合计 | 3530000.0000 |
| 加权 total | 22.8831 bps |
| 加权 fee | 1.8436 bps |
| 加权 timing | 7.2838 bps |
| 加权 impact | 11.1838 bps |
| 加权 residual | 4.4838 bps |

## 3. 分解残差（不平的笔）

| 检查笔数 | 不平笔数 | 最大 gap (bps) |
|---|---|---|
| 12 | 1 | 1.0000 |

| fill_id | total | timing+impact+residual | gap |
|---|---|---|---|
| F-300059 | 28.0000 | 27.0000 | 1.0000 |

## 4. 归因分解（冲击 / 时机 / 费用 + 市场 / 行业 / 选股）

| 分项 | 实测 (bps) |
|---|---|
| total | 22.8831 |
| market | 22.8831 |
| selection | -0.0000 |
| impact | 11.1838 |
| timing | 7.2838 |
| fee | 1.8436 |
| residual（账本残差） | 4.4838 |
| 恒等式差额 | 0.0000 |

| 行业 | 笔数 | 成交额 | 行业均值 (bps) | 行业偏差 (bps) |
|---|---|---|---|---|
| bank | 3 | 205000.0000 | 16.5854 | -6.2978 |
| consumer | 4 | 1265000.0000 | 21.8379 | -1.0452 |
| insurance | 2 | 175000.0000 | 15.3429 | -7.5403 |
| tech | 4 | 1820000.0000 | 25.0440 | 2.1608 |

## 5. 逐笔明细

| fill_id | symbol | sector | side | session | size | total | fee | timing | impact | residual | 可判定 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| F-000001 | 000001.SZ | bank | buy | morning | small | 12.0000 | 2.5000 | 3.0000 | 6.0000 | 3.0000 | 是 |
| F-600000 | 600000.SH | bank | sell | morning | mid | 18.0000 | 2.0000 | 5.0000 | 9.0000 | 4.0000 | 是 |
| F-600519 | 600519.SH | consumer | buy | afternoon | large | 25.0000 | 1.8000 | 8.0000 | 12.0000 | 5.0000 | 是 |
| F-000858 | 000858.SZ | consumer | buy | morning | mid | 15.0000 | 2.2000 | 4.0000 | 7.0000 | 4.0000 | 是 |
| F-300750 | 300750.SZ | tech | sell | afternoon | mid | 30.0000 | 1.9000 | 10.0000 | 15.0000 | 5.0000 | 是 |
| F-002594 | 002594.SZ | tech | buy | morning | large | 22.0000 | 1.7000 | 7.0000 | 10.0000 | 5.0000 | 是 |
| F-601318 | 601318.SH | insurance | buy | after_close | mid | 11.0000 | 2.4000 | 2.0000 | 6.0000 | 3.0000 | 是 |
| F-600036 | 600036.SH | bank | sell | afternoon | mid | 16.0000 | 2.1000 | 5.0000 | 8.0000 | 3.0000 | 是 |
| F-000858B | 000858.SZ | consumer | buy | morning | mid | 13.0000 | 1.6000 | 3.0000 | 7.0000 | 3.0000 | 是 |
| F-300059 | 300750.SZ | tech | buy | afternoon | mid | 28.0000 | 2.0000 | 9.0000 | 14.0000 | 4.0000 | 是 |
| F-600030 | 600030.SH | insurance | buy | morning | mid | 19.0000 | 2.3000 | 6.0000 | 9.0000 | 4.0000 | 是 |
| F-002415 | 002594.SZ | tech | sell | afternoon | large | 24.0000 | 1.8000 | 8.0000 | 12.0000 | 4.0000 | 是 |
| F-000651 | 600519.SH | consumer | sell | lunch | mid | 17.0000 | 2.0000 | 6.0000 | 0.0000 | 0.0000 | 部分（impact/residual） |
| F-601888 | 000001.SZ | bank | buy | morning | mid | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 否（arrival_price） |

