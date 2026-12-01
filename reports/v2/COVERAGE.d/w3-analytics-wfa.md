# W3-analytics · E-V27-2 逐折记录登记

- 会话/任务：analytics 侧 W3 `ANALYTICS-V2-W3-WFA-RECORD`（`I-V27.P4` / `E-V27-2` 的 analytics 腿）
- 登记日：2026-12-01
- 来源：`tellurion-docs:docs/design/v2-0-implementation-design.md` §1 V-27「滚动前向测试」+ §3 `E-V27-2`

## [R]/[Q] 登记项

- `E-V27-2` — 逐折记录（analytics 腿）：同目录 `wfa.md`（逐折参数 / 指标 / 交易 / 快照身份 / 折 hash + 「记录 = 真实运行」的四层比对判据）+ `metrics.json`（同一次运行的指标与全长 hash）+ `mutation.log`（改坏 / 逐字节还原 / 复绿）。设计写的产物名是 `folds.md`，本条按任务口径落 `wfa.md`（内容等价）。本仓只消费 core `pkg/backtest/walkforward` 的折叠计划（`I-V27.P1/P2/P3` 的外仓腿），不重算窗口、purge / embargo 与锁；夹具是确定性合成收益序列（固定公式、无随机数），报告内标明不是市场数据。
