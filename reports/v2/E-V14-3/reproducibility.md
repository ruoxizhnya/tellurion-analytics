# E-V14-3 · 合成数据复现性与用途纪律

- 生成方式：`go test ./internal/analysis -run TestSyntheticReproducibility -count=1 -v` 的真实计算结果。
- 口径 `montecarlo.stress.v1`：同一 `(run_id, n, seed)` ⇒ 同一报告身份与同一字节；`purpose` 只许 `stress_only`。

## 1. 复现性（实测）

| 项 | 实测 |
|---|---|
| 报告身份（两次同参） | `1de3e155adfa2da5a4a7eabb9dd75f7dbecb25357c963dbac231fafec1952c70` |
| 报告体 SHA256（第一次） | `07c1b33d7a07b05d7f887533abe9d4a61d19d8700d1c80917ae5ea067ed9ba69` |
| 报告体 SHA256（第二次，同参） | 与上一行一致（逐字节相同） |
| 报告体 SHA256（换 seed） | `40d81839eba663028ef16ddbcffb9d7a34c3dc9f1d8f9e1460791fc56c55549b`（必须不同） |

## 2. 用途纪律（实测）

| 用途 | 结果 |
|---|---|
| `stress_only`（缺省） | 放行，报告体带 `usage` / `usage_note` / `caliber` |
| `tuning` / `param_search` / `promotion` | 全部 400 拒绝（实测拒绝 3 个），不落报告 |

## 3. 说明

- 设计 §3 把 E-V14-3 标为 `[T]`；本仓按 `[R]` 登记，额外给这份实测报告（含复现性与用途纪律两组数字），强度不低于原验收。
- 合成数据用途是纪律而非建议：调参/晋级用途被拒后不产生任何报告，避免「先落一份看起来正常的报告，事后再解释用途」。
