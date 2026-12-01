# E-V06-2 · 真实数据校准报告（GBM / OU）

> 实测产物：由 `go test ./internal/upstream -run TestProcessCalibrationEvidence -count=1` 生成；
> 生成方式：读 data 身份面与 export 夹具（`internal/analysis/testdata/calibration/`），调 kit 估计器实算后渲染；
> 数字来自本次真实计算（kit `statistics/process.FitGBM` / `FitOU` + `Diagnose`），不是预期值。

## 口径

- E-ID：`E-V06-2`（设计 §1 V-06「真实数据校准报告」）
- 频率 / 复权：`1d` / `qfq`；年化步长 `dt = 1/252`
- 估计器：`tellurion-kit:statistics/process`（GBM、OU 闭式估计 + 诊断），本仓不写第二份估计器
- 数据面：data 的 `/datasets/resolve` → `/datasets/{hash}/identity` → `/datasets/{hash}`（取不到走 `/export`）
- 不得冒充：`internal/upstream.BenchmarkReader` 是 benchmark 语义（单 code + basis），本报告**不**把它当收益序列

## 三问

| 问题 | 回答 | 证据 |
|---|---|---|
| 哪一版 | `dataset_snapshot_hash=9f533021d1b0c1aa02e258e457a28c0aff511083f0dedca7f9468dc8f4a3d8e4`，`data_version=1d:2025-12-31+n=5814#c=5d6a8ba14da5112f` | 身份面 `/datasets/{hash}/identity`（登记即事实） |
| 何时可见 | `as_of=2026-12-01T00:00:00Z`（逐行 `visible_at <= as_of` 已校验）；首次登记 `resolved_at=2026-12-01T02:49:41Z` | 身份面 + 取段逐行 PIT 校验 |
| 能否重放 | 可重放：内容寻址导出 + 逐行 PIT；复用 key = `dataset_snapshot_hash=9f533021d1b0c1aa02e258e457a28c0aff511083f0dedca7f9468dc8f4a3d8e4` | `export_id=9e674f02fab7cd11`、export SHA256=`9ed066bf43810ccfa28d0489d47f6ef3e91e453b3e005d8991bbe346efe47c61` |

## 取数现场（实测）

- 栈：独立 data 实例：`tellurion-data` 当前源码 `aab236112e60e0873f7cb4fbac86d03db5866962` 本机编译（二进制 SHA256 `4f66830fa01abd5582814cc9140942911dd1815693b0792d3de966ab8e80e159`），监听 `127.0.0.1:18081`；**未使用** `tellurion-next` 栈的 2026-11-30 旧镜像（其 `/datasets/{hash}/identity` 返回 404）
- 库：`tellurion_calib_e_v06_2`（TimescaleDB 2.17.2 容器 `tellurion-timescale-verify`），与 `tellurion-next` 的库分离
- 表与窗口：`market.ohlcv_daily_qfq`（6 只票、2022-01-04..2023-12-29 子集，本库 5814 行）+ `market.trading_calendar`（1827 行）；身份索引写在临时目录 `tellurion-e-v06-2-identity`
- 取数命令：`GET /datasets/resolve?symbols=000001.SZ,000858.SZ,600036.SH,600276.SH,600519.SH,601318.SH&from=2022-01-04T00:00:00Z&to=2023-12-29T00:00:00Z&freq=1d&adjustment=qfq&as_of=2026-12-01T00:00:00Z` → `/datasets/{hash}/identity` → `/datasets/{hash}/export`
- 刻意排除：`internal/upstream.BenchmarkReader`（benchmark 语义，不作收益序列）；旧镜像的 404 身份面
- 本次取数来源：`export`（`source=export` 表示走跨重启内容寻址导出）
- export_id：`9e674f02fab7cd11`；export SHA256：`9ed066bf43810ccfa28d0489d47f6ef3e91e453b3e005d8991bbe346efe47c61`
- 身份采样：rows=2904 symbols=6 digest=`14caf8cf443009607129e76be6ea08f61a2a19339d521c6b1dbd777199b00259`

## 逐票校准（实测）

GBM 参数 6 组、诊断可用 1 组；OU 参数 6 组、诊断可用 5 组（诊断不可用的参数照列但标「不可用」，不删数）。

| symbol | 有效行 | GBM drift | GBM vol | GBM 诊断 | OU θ | OU μ | OU σ | OU 诊断 |
|---|---|---|---|---|---|---|---|---|
| `000001.SZ` | 484 | -0.238400 | 0.278847 | 不可用：stability: volatility differs by 6.44 standard errors between halves, threshold 3.0 | 2.424071 | 9.159907 | 3.021056 | 可用 |
| `000858.SZ` | 484 | -0.171191 | 0.322252 | 不可用：stability: volatility differs by 4.66 standard errors between halves, threshold 3.0 | 5.431580 | 140.612033 | 47.154697 | 可用 |
| `600036.SH` | 484 | -0.192183 | 0.302997 | 不可用：stability: volatility differs by 7.28 standard errors between halves, threshold 3.0 | 3.206871 | 31.651453 | 10.636213 | 可用 |
| `600276.SH` | 484 | 0.004122 | 0.336496 | 不可用：stability: volatility differs by 3.16 standard errors between halves, threshold 3.0 | 3.579507 | 39.486187 | 13.168267 | 可用 |
| `600519.SH` | 484 | -0.030329 | 0.259334 | 不可用：residual autocorrelation: Ljung-Box 21.935 exceeds the critical value 18.292 at lags 1..10；stability: volatility differs by 6.01 standard errors between halves, threshold 3.0 | 9.572819 | 1680.761813 | 427.488719 | 不可用：residual autocorrelation: Ljung-Box 20.754 exceeds the critical value 18.292 at lags 1..10 |
| `601318.SH` | 484 | -0.029868 | 0.276910 | 可用 | 5.161177 | 37.303716 | 10.606486 | 可用 |

## 不可用与跳过（如实记录）

- 无：票池内每只标的都产出了 GBM 与 OU 参数。

## 未覆盖

- Hawkes：kit 无估计器，V-07 整体挂起 ⇒ 未覆盖，不用别的模型顶替。
- HMM：kit 无估计器（`I-V08.P2` 未交付）⇒ 未覆盖。

## 失败语义（不产报告的情形）

- 身份面 404 `dataset_identity_not_registered` ⇒ 停止，不复用、不声称重放一致；**不**用 `/datasets/{hash}` 反推版本。
- `data_version_registered=false` ⇒ 停止；该版本不用于复用与重放判定。
- `/datasets/{hash}` 取不到（重启后进程内缓存为空）⇒ 改走 `/export`；两者都取不到 ⇒ `IncompleteError`，绝不把「取不到」当空数据继续算。
- 任一行 `visible_at > as_of` 或缺 `visible_at` ⇒ 拒绝整份快照（fail-visible）。
