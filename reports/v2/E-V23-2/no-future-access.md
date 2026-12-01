# E-V23-2 · analytics 前视静态守卫的实测面

## 实测

判据命令（design §3 对 `I-V23.P4` 的入口）：

```
go test ./internal/repoguard -run TestNoFutureAccess -v
```

2026-12-01 实跑（本仓 HEAD 时点）：

```
=== RUN   TestNoFutureAccess
    no_future_access_test.go:146: 前视静态守卫：扫描 33 个文件 / 238 个函数/方法/闭包，命中 1 处
    no_future_access_test.go:161: 已裁决（白名单）：internal/analysis/benchmark.go:113 [FA-1] obs[i+1]
                                  —— 滚动超额收益点上的 obs[i+1].date 是该窗口末端（已实现）的观测日期，
                                     只作这条滚动点的日期标签；收益本身由 returns[start:i+1] 这段已实现区间算出
--- PASS: TestNoFutureAccess (0.01s)
=== RUN   TestNoFutureAccessSelfTest
--- PASS: TestNoFutureAccessSelfTest (0.00s)
PASS
ok  	tellurion-analytics/internal/repoguard	0.064s
```

- 扫描面：`internal/analysis`，33 个生产 .go 文件 / 238 个函数、方法、闭包；
- 命中：1 处（FA-1），经裁决进白名单，理由与复核条件写在守卫的 `noFutureAllow`；
- 白名单陈旧条目：0（条目不再命中会被报成「陈旧豁免」）；
- 破坏验证（独立 worktree 注入 `xs[i+1:]` → 红 → 还原 → 绿，前后 SHA256 逐字节一致）见同目录 `mutation.log`。

## 生成方式

1. `TestNoFutureAccess` 用 `go/ast` 遍历 `noFutureScopes` 指定的目录，跳过 `*_test.go`；
2. 判三类语法形态：FA-1 `xs[i+1]`（`i` 为循环下标或 `int` 参数）、FA-2 `xs[i+1:]`、
   FA-3 `time.Now()` 进比较或作 `Before/After/Equal/Sub/Since/Until` 的接收者/实参；
   字符串类操作按声明类型排除（`s[i+1:]` 不是时间下标）；
3. 命中逐条打印「文件:行 + 函数 + 源码片段」，未被白名单覆盖即红；
4. 计数（扫描文件数 / 函数数 / 命中数 / 白名单条目）由同一次运行的 `-v` 输出取得，
   抄进本目录的 `metrics.json`（口径 `repoguard.future-access-static.v1`）。

## 与其他门禁的分工

- `internal/analysis` 的 `TestV2Evidence`（本仓统计类口径）：每个 E-ID 必须有 `metrics.json`
  与带实测数字的报告；本条目按该口径补齐 `metrics.json` 与本报告。
- `internal/repoguard` 的 `TestV2Evidence`（W1-00 产物门禁）：管 `reports/v2/COVERAGE.d/` 登记、
  `mutation.log` 四要素与「目录 ↔ 登记」一一对应。
- `e2e/v2` 的 `TestLookaheadCases`（E-V23-1）是**运行时**反例套件，与本静态守卫不等价：
  运行时用例要红得先有一根能被它抓到的前视，静态守卫在代码写下的那一刻就红。
