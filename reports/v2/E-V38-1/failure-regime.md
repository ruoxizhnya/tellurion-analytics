# E-V38-1 · 必亏环境识别（OOS 识别 + 误报/漏报）

- 生成方式：`go test ./internal/analysis -run TestFailureRegimeStudyEvidence -count=1 -v` 的真实计算结果。
- 口径 `failure_regime.study.v1`：规则全部成立即识别；OOS 段误报率 > 25.0000% 或漏报率 > 25.0000% ⇒ 不采用；无 OOS ⇒ 不采用。
- 输入为 200 期夹具（calm/stress 交替），规则 `volatility >= 阈值`，OOS 段 100 期。

## 1. 三种夹具的判定（实测）

| 夹具 | 规则阈值 | identified | TP | FP | FN | TN | undetermined | 误报率 | 漏报率 | verdict |
|---|---|---|---|---|---|---|---|---|---|---|
| 精准规则 | 0.02 | 60 | 60 | 0 | 0 | 40 | 0 | 0.0000 | 0.0000 | adopted |
| 阈值过低 | 0.005 | 100 | 60 | 40 | 0 | 0 | 0 | 1.0000 | 0.0000 | refused |
| 无可用 OOS | 0.02 | 0 | 0 | 0 | 0 | 0 | 0 | 0.0000 | 0.0000 | refused |

## 2. 拒绝理由

- 阈值过低：误报率 100.00% 超上限 25.00%：不采用。
- 无可用 OOS：无可用 OOS（OOS=2 < 20）：不采用识别规则。
- 精准规则：误报/漏报均为 0，采用（TP=60，TN=40）。

## 3. 未覆盖的外仓腿

- `I-V38.P1`（波动/相关性/流动性/趋势/成本门槛特征）归 `tellurion:pkg/risk`，`TestFailureFeatures` 未建 ⇒ 本报告的 volatility 特征由夹具给出，不声称真实特征可得。
- `I-V38.P2`（规则与阈值进快照 `parameter_bounds`、`TestFailureRegimeRule`）归 `tellurion-risk:internal/rule`，`failure_regime.go` 未创建 ⇒ 本报告的 `failure.cn.v1` 只是研究侧的规则形状，不是已登记阈值。
- `I-V38.P4/P5/P6`（滞后确认、休眠影子记录、审计）分别归 `tellurion:pkg/risk` / `pkg/backtest` / `tellurion-risk:internal/event`，均未交付 ⇒ 本文件不评估切换与审计。
