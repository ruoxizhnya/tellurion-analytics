# E-V14-1 · 风格化事实检验（合成数据能否采用）

- 生成方式：`go test ./internal/analysis/stress -run TestStylizedFactsEvidence -count=1 -v` 的真实计算结果。
- 口径 `stress.facts.v1`：五条事实逐条判，任一不过即 `adopted=false`（设计 §1 V-14「未通过不采用」）。
- 源序列：`calibrationSource` 标定夹具（**非真实市场数据**，本仓不抓数），300 期；路径数 12，块长 20，seed 20261201。

## 1. 三条结论（实测）

| 生成方式 | 通过/失败 | adopted |
|---|---|---|
| moving_block（本仓采用） | 5/0 | true |
| stationary | 5/0 | true |
| iid 正态（负样例） | 3/2 | false |

## 2. 逐条事实（源 vs 合成）

| 事实 | 源 | moving_block | stationary | iid 正态 | 阈值 |
|---|---|---|---|---|---|
| mean_shift | 0.0000 | 0.0002 | -0.0000 | -0.0001 | 均值偏移绝对值 ≤ 0.0010 |
| volatility_level | 0.0115 | 0.0113 | 0.0113 | 0.0099 | sd 比值偏离 1 不超过 30% |
| fat_tails | 2.6408 | 2.6356 | 2.7585 | -0.1648 | 超额峰度 ≥ 50% × 源 |
| tail_left_q05 | -0.0212 | -0.0196 | -0.0212 | -0.0163 | q05 偏移 ≤ 50% × 源 sd |
| volatility_clustering | 0.2534 | 0.1961 | 0.2166 | -0.0052 | 绝对收益一阶自相关 ≥ 40% × 源 |

## 3. 采用结论与拒绝理由

- `moving_block`：五条事实全部通过 ⇒ **采用**于压力与风险边界。
- `iid 正态`：**不采用** —— 未通过不采用：fat_tails、volatility_clustering（这正是「未通过不采用」的可失败证据）。

## 4. 能力边界（本轮未覆盖）

- `I-V14.P2`（GARCH/GJR）**挂起**：设计 §2.1 DAG 上它依赖 kit `statistics/process`（`I-V06.P1` 估计器库），该包未交付；本仓不另写一份估计器替代（AGENTS.md §3）。⇒ 无 GARCH 路径参与本报告，风格化事实未覆盖 GARCH。
- `I-V14.P3`（regime 条件生成）：生成腿已实现，真实 regime 标签来自 core `pkg/risk/regime_filter.go`（`I-V08.P3`），该文件未交付 ⇒ 当前走「标签缺失回退全样本并标记」分支；本报告不使用条件路径做事实结论。
- `I-V14.P4`（场景库）：版本化场景已实现并可施加；场景化路径本次未纳入事实检验（先保证生成器本身可信）。
- 事实检验阈值属口径：调整必须升 `stress.facts.v1` 并重录本文件。
