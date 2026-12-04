# E-V40-2 · `SkillReport` 诊断产物 schema v1（I-V40.P4）

- 生成方式：`go test ./internal/analysis -run 'TestSkillReportSchema' -count=1 -v` 的实测输出 +
  同目录 `mutation.log`（改坏 → 应红 → 逐字节还原 → 复绿）的真跑记录；schema 常量与校验路径取自
  `internal/analysis/skill_report.go`，报告里的 golden 样本由门禁按生产 `Validate` 真跑一遍。
- 口径：`skill-report.schema.v1`；schema id `analysis.skill_report`，schema 版本 `v1`。
- 边界（先写清）：本产物只证明**形状契约与门禁可失败**。`Validate()` 通过**不证明**某次技能已真实执行，
  也不证明输出内容正确；执行真实性归执行器回执，结论归证据账本。
- owner：本仓（analytics）。agent 侧只消费，不复制第二份；跨仓 wire 共享面未裁决前**不**进 contracts。

## 1. schema 身份与版本化

| 项 | 固定值 | 判据 |
|---|---|---|
| `schema_id` | `analysis.skill_report` | 缺失或不等 ⇒ `unknown schema_id`，拒绝 |
| `schema_version` | `v1` | 缺失或不等（含未来 `v2`）⇒ `unknown schema_version`，拒绝 |

版本策略：改字段名 / 删字段 / 改终态词表 / 改必填集合 = **升版本号**（`v2`），先改
`docs/api-schema.md` §8 再改代码；已入库的 v1 产物继续按 v1 校验，不就地重写。

## 2. 字段（wire 形状）

| 字段 | 必填 | 说明 |
|---|---|---|
| `schema_id` | 是 | 产物 schema 身份 |
| `schema_version` | 是 | 产物 schema 版本 |
| `skill_name` | 是 | 技能名（与 agent 侧声明对齐） |
| `skill_version` | 是 | 技能版本；缺它就不知道是哪一版声明 |
| `run_id` | 是 | 产物归属的执行 id（只做追溯，不是执行成功证明） |
| `terminal_state` | 是 | 闭集 `succeeded` / `failed`；没有「进行中」 |
| `output` | 条件 | 输出负载；`succeeded` 时与 `output_hash` 至少有一个 |
| `output_hash` | 条件 | 输出内容的 sha256（小写 hex）；`succeeded` 时与 `output` 至少有一个 |
| `coordinates` | 是 | 复现坐标对象；下列三个子字段必填，`model` 可空 |
| `coordinates.tool` | 是 | 执行工具 / 载体 |
| `coordinates.model` | 否 | 模型；确定性技能没有模型，留空而不是填占位值 |
| `coordinates.params_hash` | 是 | 本次参数指纹 |
| `coordinates.data_version` | 是 | 数据版本坐标 |
| `error.code` | `failed` 时是 | 结构化错误码 |
| `error.message` | `failed` 时是 | 结构化错误原因 |

## 3. `Validate` 判据（fail-closed，错误正文点名缺项）

1. 缺 `schema_id` / `schema_version`，或取值不是 `analysis.skill_report` / `v1` ⇒ 拒绝；
2. 缺 `skill_name` / `skill_version` ⇒ 拒绝（技能身份不完整就无法与声明对齐）；
3. 缺 `run_id` ⇒ 拒绝（产物无法回溯到一次执行）；
4. `terminal_state` 为空 ⇒ 拒绝；不在 `succeeded` / `failed` 闭集（例如 `running`）⇒ 拒绝；
5. `coordinates.tool` / `coordinates.params_hash` / `coordinates.data_version` 任一为空 ⇒ 拒绝；
6. `succeeded` 但既无 `output` 也无 `output_hash` ⇒ `succeeded report has no output`；
7. `failed` 但无 `error`，或 `error.code` / `error.message` 为空 ⇒ 拒绝；
8. 同时给 `output` 与 `output_hash` 且两者不一致 ⇒ 拒绝（hash 不是装饰）。

两条关键拒绝的可执行判据（本报告引用的子测试名）：

- 缺 `skill_version` ⇒ `TestSkillReportSchema/rejects_missing_skill_version` 红，错误点名 `missing skill_version`；
- `succeeded` 但无输出 ⇒ `TestSkillReportSchema/rejects_succeeded_without_output` 红，错误点名 `succeeded report has no output`。

## 4. 机器可校验 golden 样本

门禁 `internal/repoguard` 的 `TestV2Evidence` 会真实读取本报告，取下列标记后的 JSON 块，
用生产 `analysis.SkillReport.Validate` 校验（不是只检查目录存在，也不是 `-run` 零匹配）。

<!-- skill-report:sample:valid -->
```json
{
  "schema_id": "analysis.skill_report",
  "schema_version": "v1",
  "skill_name": "factor-contribution-review",
  "skill_version": "1.2.0",
  "run_id": "run-20261204-01",
  "terminal_state": "succeeded",
  "output": {"ic":0.12,"samples":60},
  "output_hash": "4656f113ae1b902f3f5db6e57dd1bd097bb2f00b11b027976fa82767f57324bb",
  "coordinates": {
    "tool": "analytics.skill-harness",
    "model": "gpt-5",
    "params_hash": "sha256:9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08",
    "data_version": "datasets/2026-12-01"
  }
}
```

## 5. 门禁接线

- `go test ./internal/repoguard -run TestV2Evidence -count=1 -v`：
  `v2CheckSkillReportEvidence` 读 `reports/v2/E-V40-2/report.md`，要求报告出现 schema 身份 /
  字段 / 两条拒绝路径 / 验收命令 / 边界措辞，并把上面的 golden JSON 解成 `analysis.SkillReport`
  后调生产 `Validate`；任一项不满足即红。
- `go test ./internal/analysis -run TestV2Evidence -count=1 -v`：同目录 `metrics.json` 的 `eid`、
  `caliber` 与报告正文的 E-ID / 「实测」/「生成方式」一并校验。
- 登记：`reports/v2/COVERAGE.d/ruoxizhnya-skill-report-schema.md`。

## 6. 实测输出

### 6.1 `go test ./internal/analysis -run 'TestSkillReportSchema' -count=1 -v`

```text
=== RUN   TestSkillReportSchema
=== RUN   TestSkillReportSchema/valid_succeeded_with_payload_and_matching_hash
=== RUN   TestSkillReportSchema/valid_succeeded_with_hash_only
=== RUN   TestSkillReportSchema/valid_failed_with_structured_error
=== RUN   TestSkillReportSchema/rejects_missing_skill_identity
=== RUN   TestSkillReportSchema/rejects_missing_skill_version
=== RUN   TestSkillReportSchema/rejects_missing_run_id
=== RUN   TestSkillReportSchema/rejects_missing_terminal_state
=== RUN   TestSkillReportSchema/rejects_unknown_terminal_state
=== RUN   TestSkillReportSchema/rejects_succeeded_without_output
=== RUN   TestSkillReportSchema/rejects_failed_without_error
=== RUN   TestSkillReportSchema/rejects_failed_without_error_code
=== RUN   TestSkillReportSchema/rejects_failed_without_error_message
=== RUN   TestSkillReportSchema/rejects_missing_schema_id
=== RUN   TestSkillReportSchema/rejects_unknown_schema_id
=== RUN   TestSkillReportSchema/rejects_missing_schema_version
=== RUN   TestSkillReportSchema/rejects_unknown_schema_version
=== RUN   TestSkillReportSchema/rejects_missing_coordinate_tool
=== RUN   TestSkillReportSchema/rejects_missing_coordinate_params_hash
=== RUN   TestSkillReportSchema/rejects_missing_coordinate_data_version
=== RUN   TestSkillReportSchema/rejects_output_hash_mismatch
=== RUN   TestSkillReportSchema/wire_fields_round_trip
=== RUN   TestSkillReportSchema/output_hash_is_content_addressed
--- PASS: TestSkillReportSchema (0.00s)
    --- PASS: TestSkillReportSchema/valid_succeeded_with_payload_and_matching_hash (0.00s)
    --- PASS: TestSkillReportSchema/valid_succeeded_with_hash_only (0.00s)
    --- PASS: TestSkillReportSchema/valid_failed_with_structured_error (0.00s)
    --- PASS: TestSkillReportSchema/rejects_missing_skill_identity (0.00s)
    --- PASS: TestSkillReportSchema/rejects_missing_skill_version (0.00s)
    --- PASS: TestSkillReportSchema/rejects_missing_run_id (0.00s)
    --- PASS: TestSkillReportSchema/rejects_missing_terminal_state (0.00s)
    --- PASS: TestSkillReportSchema/rejects_unknown_terminal_state (0.00s)
    --- PASS: TestSkillReportSchema/rejects_succeeded_without_output (0.00s)
    --- PASS: TestSkillReportSchema/rejects_failed_without_error (0.00s)
    --- PASS: TestSkillReportSchema/rejects_failed_without_error_code (0.00s)
    --- PASS: TestSkillReportSchema/rejects_failed_without_error_message (0.00s)
    --- PASS: TestSkillReportSchema/rejects_missing_schema_id (0.00s)
    --- PASS: TestSkillReportSchema/rejects_unknown_schema_id (0.00s)
    --- PASS: TestSkillReportSchema/rejects_missing_schema_version (0.00s)
    --- PASS: TestSkillReportSchema/rejects_unknown_schema_version (0.00s)
    --- PASS: TestSkillReportSchema/rejects_missing_coordinate_tool (0.00s)
    --- PASS: TestSkillReportSchema/rejects_missing_coordinate_params_hash (0.00s)
    --- PASS: TestSkillReportSchema/rejects_missing_coordinate_data_version (0.00s)
    --- PASS: TestSkillReportSchema/rejects_output_hash_mismatch (0.00s)
    --- PASS: TestSkillReportSchema/wire_fields_round_trip (0.00s)
    --- PASS: TestSkillReportSchema/output_hash_is_content_addressed (0.00s)
PASS
ok  	tellurion-analytics/internal/analysis	0.071s
EXIT=0
```

### 6.2 `go test ./internal/repoguard -run TestV2Evidence -count=1 -v`

```text
=== RUN   TestV2Evidence
--- PASS: TestV2Evidence (0.05s)
=== RUN   TestV2EvidenceNoneScope
=== RUN   TestV2EvidenceNoneScope/跨文件：A_文件_none、B_文件有_[R]_产物_⇒_不报
=== RUN   TestV2EvidenceNoneScope/同文件：none_与_[R]_并存_⇒_必报
=== RUN   TestV2EvidenceNoneScope/none_缺原因_⇒_必报
=== RUN   TestV2EvidenceNoneScope/显式_[R]_none_行：解析出_none_+_原因，且不算产物
=== RUN   TestV2EvidenceNoneScope/none_之后的条目行仍按条目算（单文件矛盾抓得住）
--- PASS: TestV2EvidenceNoneScope (0.00s)
    --- PASS: TestV2EvidenceNoneScope/跨文件：A_文件_none、B_文件有_[R]_产物_⇒_不报 (0.00s)
    --- PASS: TestV2EvidenceNoneScope/同文件：none_与_[R]_并存_⇒_必报 (0.00s)
    --- PASS: TestV2EvidenceNoneScope/none_缺原因_⇒_必报 (0.00s)
    --- PASS: TestV2EvidenceNoneScope/显式_[R]_none_行：解析出_none_+_原因，且不算产物 (0.00s)
    --- PASS: TestV2EvidenceNoneScope/none_之后的条目行仍按条目算（单文件矛盾抓得住） (0.00s)
=== RUN   TestV2EvidenceParserCounting
=== RUN   TestV2EvidenceParserCounting/正文里指向证据的路径不算登记
=== RUN   TestV2EvidenceParserCounting/续行里的_E-ID_不算第二条登记
=== RUN   TestV2EvidenceParserCounting/注释与代码块里的_E-ID_不算登记
=== RUN   TestV2EvidenceParserCounting/none_理由里点名_E-ID_仍算理由
=== RUN   TestV2EvidenceParserCounting/行首条目照常计（含_[R]_前缀与星号）
=== RUN   TestV2EvidenceParserCounting/同一文件两条真条目计两条并报_R-F
--- PASS: TestV2EvidenceParserCounting (0.00s)
    --- PASS: TestV2EvidenceParserCounting/正文里指向证据的路径不算登记 (0.00s)
    --- PASS: TestV2EvidenceParserCounting/续行里的_E-ID_不算第二条登记 (0.00s)
    --- PASS: TestV2EvidenceParserCounting/注释与代码块里的_E-ID_不算登记 (0.00s)
    --- PASS: TestV2EvidenceParserCounting/none_理由里点名_E-ID_仍算理由 (0.00s)
    --- PASS: TestV2EvidenceParserCounting/行首条目照常计（含_[R]_前缀与星号） (0.00s)
    --- PASS: TestV2EvidenceParserCounting/同一文件两条真条目计两条并报_R-F (0.00s)
PASS
ok  	tellurion-analytics/internal/repoguard	0.108s
EXIT=0
```

### 6.3 `go build ./... && go vet ./... && go test ./...`

```text
$ go build ./...
EXIT=0

$ go vet ./...
EXIT=0

$ go test ./... -count=1
?   	tellurion-analytics	[no test files]
ok  	tellurion-analytics/cmd/analyticsservice	0.429s
ok  	tellurion-analytics/internal/analysis	0.351s
ok  	tellurion-analytics/internal/analysis/stress	0.163s
ok  	tellurion-analytics/internal/httpapi	0.151s
ok  	tellurion-analytics/internal/repoguard	0.161s
ok  	tellurion-analytics/internal/upstream	0.264s
EXIT=0
```

## 7. 破坏验证（摘要，完整日志见 `mutation.log`）

1. 删「缺 `skill_version` 拒绝」⇒ `TestSkillReportSchema/rejects_missing_skill_version` 红；
2. 删「`succeeded` 但无输出拒绝」⇒ `TestSkillReportSchema/rejects_succeeded_without_output` 红；
3. 逐字节还原后复绿，SHA256 前后一致。

## 8. 不证明什么

- 不证明某个技能真实执行过：`run_id` 只是追溯坐标，不是回执；
- 不证明输出正确：`output_hash` 只做内容寻址，正确性归指标口径与评审；
- 不把「schema 校验通过」写成「技能已执行」；本仓只做产物契约与门禁。
