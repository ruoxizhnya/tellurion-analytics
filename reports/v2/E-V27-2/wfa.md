# E-V27-2 · 滚动前向测试逐折记录（analytics 腿）

> 实测产物：由 `go test ./internal/analysis -run TestWFARecord -count=1` 生成；
> 生成方式：在确定性合成收益序列（固定公式、无随机数）上按折叠计划逐折下发请求，记录执行器回执与逐折结果，再由 `VerifyWFARecords` 四层逐项回验；
> 数字来自本次真实运行，不是从汇总报告反推。重录走 `ANALYTICS_UPDATE_V2_REPORTS=1`。

## 本批数字（实测）

- 折数：6（完成 4 / 不可用 2）
- 交易：4 笔（只落在 completed 折；unusable 折不产交易）
- 不可用折：`fold 4`（身份面 data_version_registered=false：不复用、不产指标）；`fold 5`（测试窗口有效样本不足（10 < 20））

## 判据：每一折记录都对应真实的那一次运行

四层逐项比对（`VerifyWFARecords`），任一处不符即 `ErrWFARecordMismatch`、不产报告：

| 层 | 来源 | 本次 |
|---|---|---|
| 折叠计划 plan | core 的 `WalkForwardSpec`（本仓只消费） | 6 折 |
| 执行器回执 received | runner 收到请求时产出，不由计划推定 | 6 条 |
| 逐折记录 records | request（= 实际下发）+ receipt（= 回执日志）+ 结果 + 折 hash | 6 条 |
| 汇总 summary | 由 records 重算后与记录内汇总比对 | 6 折 / 4 笔 |

- `verified_folds`：6/6；`replayed_folds`：6/6（同计划重跑，逐折 hash 全部相同：`true`）。
- 折 hash 覆盖 request + receipt + 状态 + 指标 + 交易：改任何一个字段都会让该折判红，不能靠改汇总掩盖。

## 逐折记录（实测）

| 折 | 训练区间 | 测试区间 | 参数 | 快照 hash | 身份 | Sharpe | 总收益 | 最大回撤 | 交易 | 折 hash | 状态 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| 0 | 2022-01-03..2022-04-12 | 2022-04-13..2022-05-22 | lookback=5 | `f23f43d79997…` | 已登记 | 12.1996 | 0.2131 | -0.0026 | 1 | `85cd416c8aa4…` | completed |
| 1 | 2022-03-04..2022-06-11 | 2022-06-12..2022-07-21 | lookback=9 | `be6304eafd9c…` | 已登记 | 16.1265 | 0.2142 | 0.0000 | 1 | `f6f147937b2b…` | completed |
| 2 | 2022-05-03..2022-08-10 | 2022-08-11..2022-09-19 | lookback=13 | `2c028ff7651d…` | 已登记 | 18.1848 | 0.2203 | -0.0119 | 1 | `92a4eea55dd1…` | completed |
| 3 | 2022-07-02..2022-10-09 | 2022-10-10..2022-11-18 | lookback=17 | `493be6f5e7d8…` | 已登记 | 9.5661 | 0.1746 | -0.0272 | 1 | `e25bcbe55fe1…` | completed |
| 4 | 2022-08-31..2022-12-08 | 2022-12-09..2023-01-17 | lookback=21 | `25ca0e11d877…` | 未登记 | — | — | — | 0 | `838039cf67d6…` | unusable |
| 5 | 2022-10-30..2023-02-06 | 2023-02-07..2023-02-16 | lookback=25 | `e463bec6c228…` | 已登记 | — | — | — | 0 | `06fecebd289c…` | unusable |

## 不可用折（如实记录，不删行）

- `fold 4`：身份面 data_version_registered=false：不复用、不产指标
- `fold 5`：测试窗口有效样本不足（10 < 20）

## 边界

- 折叠归 core `pkg/backtest/walkforward`（I-V27.P1/P2/P3）；本仓只消费计划，不重算窗口、purge / embargo 与锁。
- 收益序列是确定性合成夹具（固定公式、无随机数），**不是市场数据**；本报告证明记录链路与真实运行一致，不构成策略 OOS 收益结论（后者归 I-V27.P5 / E-V27-3）。
- 身份未登记 / 缺 `dataset_snapshot_hash` 的折记 `unusable`：不产指标、不参与汇总交易，也不声称可重放。
