# W2 analytics · E-V34-3 容量-成本曲线登记

## [R]/[Q] 登记项

- `E-V34-3` — V-34「ADT 口径一致 / 容量报告」的 analytics 腿（I-V34.P5）。
  产物：`reports/v2/E-V34-3/capacity.md`（容量 = 净收益过零点，含两种不可判定出口）+ `metrics.json`；
  判据命令：`go test ./internal/analysis -run "TestCapacityCurve|TestCapacityEvidence" -count=1 -v`。
  破坏验证：改坏容量结论恒真 / 把参与率截断当容量 / 缺 ADT 当 0 股，三处均须红，见同目录 `mutation.log`。
  分工：core `pkg/risk` 的取数口（`ResolveADT` + `pkg/backtest.ADTProvider`）提供 ADT；
  `TestParticipationCap`（E-V34-2）只钉单笔截断，**不**顶替本条容量结论。
