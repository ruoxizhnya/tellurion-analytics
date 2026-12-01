# E-V27-3 · 滚动前向测试汇总与差异（OOS 分布 / rolling 重算）

> 实测产物：由 `go test ./internal/analysis -run TestWFADiff -count=1` 生成；
> 生成方式：同一夹具上两次真实 WFA 运行（前次 6 折 / 本次 7 折），逐折记录先过 `VerifyWFARecords`，再比较差异；rolling 复用旧折、只执行新增折，并与全量重算逐折 hash 比对；
> 数字来自本次真实运行，不是从汇总报告反推。重录走 `ANALYTICS_UPDATE_V2_REPORTS=1`。

## 本批（实测）

- 折数：7（完成 5 / 不可用 2）；交易：5 笔
- OOS Sharpe（完成折 n=5）：均值 11.9844、中位 12.4106、最小 6.3101、最大 17.4370、标准差 4.2678
- 区间：[8.2435, 15.7253]（95% 正态近似（mean ± 1.96·s/√n；n<2 时不可判定））
- 平均区间收益 0.1791；最差单折回撤 -0.0532；不同参数集 5 个
- 失效折：`fold 4`（身份面 data_version_registered=false：不复用、不产指标）；`fold 5`（测试窗口有效样本不足（10 < 20））

## 与上次比较（先说哪几折变了、为什么变）

- 总览：可比折 3（同窗口且有指标）；均值 Sharpe 13.3168→12.0583（Δ -1.2585）；交易 4→5（Δ +1）
- 分类：未变 2 / 窗口变了 1 / 结果变了 3 / 新增 1 / 移除 0
- 好在哪：`fold 0` 12.1996→12.4106（Δ +0.2111）
- 差在哪：`fold 2` 18.1848→14.1981（Δ -3.9867）
- 可疑（|ΔSharpe| > 3.0000）：`fold 2`

### 折窗口变了（切分 / 日历 / 隔离带；不参与结论对比）

- `fold 1`：test.start 2022-06-12→2022-06-13；test.end 2022-07-21→2022-07-22；params.lookback 9.000000→7.000000；metrics.sharpe_ratio 16.126511→17.436982；metrics.total_return 0.214161→0.226629；metrics.max_drawdown 0.000000→0.000000；trades.count 1→1；trades.content [{"symbol":"FIXTURE","entry":"2022-06-25","exit":"2022-07-21","pnl":0.20388130591046005}]→[{"symbol":"FIXTURE","entry":"2022-06-24","exit":"2022-07-22","pnl":0.21890531202751484}]。窗口变了就不能拿前后指标直接比「好坏」，只能当作新口径重新评估。

### 折结果变了（同一窗口）

- `fold 0`：参数变了 / 指标变了 / 交易变了；params.lookback 5.000000→3.000000；metrics.sharpe_ratio 12.199558→12.410633；metrics.total_return 0.213145→0.215490；metrics.max_drawdown -0.002577→-0.000650；trades.count 1→1；trades.content [{"symbol":"FIXTURE","entry":"2022-05-01","exit":"2022-05-22","pnl":0.20536175210940044}]→[{"symbol":"FIXTURE","entry":"2022-05-01","exit":"2022-05-21","pnl":0.20884351780722454}]。
- `fold 2`：参数变了 / 指标变了 / 交易变了；params.lookback 13.000000→25.000000；metrics.sharpe_ratio 18.184812→14.198107；metrics.total_return 0.220337→0.174062；metrics.max_drawdown -0.011866→-0.011866；trades.count 1→1；trades.content [{"symbol":"FIXTURE","entry":"2022-08-18","exit":"2022-09-19","pnl":0.21161588819569888}]→[{"symbol":"FIXTURE","entry":"2022-08-23","exit":"2022-09-19","pnl":0.16572407856396842}]。
- `fold 3`：数据身份变了；snapshot.dataset_snapshot_hash 493be6f5e7d8…→6470a3f2d839…；snapshot.data_version 1d:2026-11-30+n=243#c=493be6f5e7d8ce7d→1d:2026-12-01+n=256#c=6470a3f2d8393bbb。

### 新增 / 移除折

- `fold 6`：新增（Sharpe 6.3101、交易 1 笔）。

## 逐折差异（实测）

| 折 | 分类 | Sharpe 前→后（Δ） | 交易 前→后 | 变化字段 |
|---|---|---|---|---|
| 0 | result_changed | 12.1996→12.4106（+0.2111） | 1→1 | params.lookback 5.000000→3.000000；metrics.sharpe_ratio 12.199558→12.410633；metrics.total_return 0.213145→0.215490；metrics.max_drawdown -0.002577→-0.000650；trades.count 1→1；trades.content [{"symbol":"FIXTURE","entry":"2022-05-01","exit":"2022-05-22","pnl":0.20536175210940044}]→[{"symbol":"FIXTURE","entry":"2022-05-01","exit":"2022-05-21","pnl":0.20884351780722454}] |
| 1 | window_changed | 16.1265→17.4370（+1.3105） | 1→1 | test.start 2022-06-12→2022-06-13；test.end 2022-07-21→2022-07-22；params.lookback 9.000000→7.000000；metrics.sharpe_ratio 16.126511→17.436982；metrics.total_return 0.214161→0.226629；metrics.max_drawdown 0.000000→0.000000；trades.count 1→1；trades.content [{"symbol":"FIXTURE","entry":"2022-06-25","exit":"2022-07-21","pnl":0.20388130591046005}]→[{"symbol":"FIXTURE","entry":"2022-06-24","exit":"2022-07-22","pnl":0.21890531202751484}] |
| 2 | result_changed | 18.1848→14.1981（-3.9867） | 1→1 | params.lookback 13.000000→25.000000；metrics.sharpe_ratio 18.184812→14.198107；metrics.total_return 0.220337→0.174062；metrics.max_drawdown -0.011866→-0.011866；trades.count 1→1；trades.content [{"symbol":"FIXTURE","entry":"2022-08-18","exit":"2022-09-19","pnl":0.21161588819569888}]→[{"symbol":"FIXTURE","entry":"2022-08-23","exit":"2022-09-19","pnl":0.16572407856396842}] |
| 3 | result_changed | 9.5661→9.5661（0.0000） | 1→1 | snapshot.dataset_snapshot_hash 493be6f5e7d8…→6470a3f2d839…；snapshot.data_version 1d:2026-11-30+n=243#c=493be6f5e7d8ce7d→1d:2026-12-01+n=256#c=6470a3f2d8393bbb |
| 4 | unchanged | — | 0→0 | — |
| 5 | unchanged | — | 0→0 | — |
| 6 | added | —→6.3101（—） | 0→1 | — |

## 参数漂移与失效折（实测）

- `fold 0`：completed；参数 lookback=3
- `fold 1`：completed；参数 lookback=7
- `fold 2`：completed；参数 lookback=25
- `fold 3`：completed；参数 lookback=17
- `fold 4`：unusable：身份面 data_version_registered=false：不复用、不产指标；参数 lookback=21
- `fold 5`：unusable：测试窗口有效样本不足（10 < 20）；参数 lookback=25
- `fold 6`：completed；参数 lookback=29

参数漂移折（与上一完成折不同）：`fold 1`、`fold 2`、`fold 3`、`fold 6`；不同参数集 5 个。

## rolling 重算一致性（实测）

- rolling 复用旧折 6 条、只执行新增折 1 条；与全量重算比对 7 折。
- 结果：逐折 hash 全部相同（`VerifyRollingRecompute` 无差异）。追加数据没有悄悄改掉旧折结论。
- 不一致时的判据：按字段给出 before→after；若追加计划改动了旧折的窗口 / 参数 / 快照身份，直接 `ErrWFARollingPrefixChanged`，拒绝复用、要求全量重算。

## 边界

- 折叠归 core `pkg/backtest/walkforward`（I-V27.P1/P2/P3）；本仓只消费计划、记录、汇总与差异。
- 收益序列是确定性合成夹具（固定公式、无随机数），**不是市场数据**；本报告证明汇总与差异链路真实成立，不构成策略 OOS 收益结论。
- 汇总 / CI 是研究证据：CI 为正态近似，完成折很少时只作参考；采用与晋级仍由门禁记录裁决。
