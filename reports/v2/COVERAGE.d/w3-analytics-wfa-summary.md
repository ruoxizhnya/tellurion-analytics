# W3-analytics · E-V27-3 汇总与差异登记

- 会话/任务：analytics 侧 W3 `ANALYTICS-V2-W3-WFA-SUMMARY`（`I-V27.P5/P6` / `E-V27-3`）
- 登记日：2026-12-01
- 来源：`tellurion-docs:docs/design/v2-0-implementation-design.md` §1 V-27「滚动前向测试」+ §3 `E-V27-3`

## [R]/[Q] 登记项

- `E-V27-3` — 汇总与差异：同目录 `wfa.md`（本批 OOS 分布 / CI / 参数漂移 / 失效折；两次运行逐折差异按「折窗口变了」与「折结果变了」分栏，并给「好在哪 / 差在哪」；rolling 追加与全量重算逐折 hash 比对）+ `metrics.json` + `mutation.log`。差异 / 汇总只从逐折记录重算，前置 `VerifyWFARecords`；rolling 前缀（窗口 / 参数 / 快照）被改动即 `ErrWFARollingPrefixChanged`，拒绝复用。夹具是确定性合成收益序列（固定公式、无随机数），报告内标明不是市场数据。
