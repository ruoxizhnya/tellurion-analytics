# E-V08-3 · regime 研究（稳定性 + OOS 增量）

- 生成方式：`go test ./internal/analysis -run TestRegimeStudyEvidence -count=1 -v` 的真实计算结果。
- 口径 `regime.study.v1`：选包只看 IS，结论只看 OOS；OOS 区间下界不过 0 ⇒ `keep_rules`。
- 输入为 240 期夹具（calm/crisis 交替），三包 `risk_on` / `risk_off` / `rules_fixed`（基线）。

## 1. 稳定性（基线包，IS/OOS 各半）

| regime | 样本 | IS | OOS | Sharpe | 波动 | IS Sharpe | OOS Sharpe | stable | 说明 |
|---|---|---|---|---|---|---|---|---|---|
| calm | 120 | 60 | 60 | 2.1001 | 0.0002 | 2.2246 | 1.9760 | true |  |
| crisis | 120 | 60 | 60 | 1.0070 | 0.0002 | 0.8972 | 1.1271 | true |  |

## 2. OOS 增量（实测，只用 IS 选包）

| 夹具 | 选包 | routed Sharpe | 基线 Sharpe | ΔSharpe | 区间 | improved | verdict |
|---|---|---|---|---|---|---|---|
| 结构性优势稳定 | calm→risk_on；crisis→risk_off | 4.1968 | 1.4328 | 2.7641 | [2.2349, 3.3638] | true | adopted |
| OOS 优势翻转 | calm→risk_on；crisis→risk_off | -0.4962 | 1.4328 | -1.9290 | [-2.2704, -1.6405] | false | keep_rules |

## 3. 结论

- 稳定夹具：adopted（ΔSharpe=2.7641）。
- 翻转夹具：keep_rules —— 无 OOS 增益（ΔSharpe=-1.9290，区间下界未过 0）：保留规则基线并记录本次增量。
- 两份夹具共用同一实现：同一套代码既能采用、也会拒绝，说明结论不是写死的。

## 4. 未覆盖的外仓腿

- `I-V08.P1`（特征与因果标准化）与 `I-V08.P3`（在线滤波）归 `tellurion:pkg/risk`，两份文件均未交付 ⇒ 本报告用夹具标签，**不**声称真实 regime 序列可得。
- `I-V08.P4`（regime→参数包路由，`TestRegimeRouting`）归 `tellurion:pkg/risk`，未交付 ⇒ 本报告只给研究结论，不改 core 的路由实现。
- `I-V08.P2/P6`（HMM 拟合与滚动重估稳定性）归 `tellurion-kit:statistics/process`，该包不存在 ⇒ 挂起。
