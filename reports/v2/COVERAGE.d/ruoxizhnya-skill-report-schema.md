# Skill-report-schema · E-V40-2 登记

- 会话/任务：analytics 侧 `I-V40.P4`（`E-V40-2` 的 `SkillReport` schema 腿）
- 登记日：2026-12-04
- 来源：`tellurion-docs:docs/design/v2-0-implementation-design.md` §V-40（由协调单转发；设计正文不在本仓）

## [R]/[Q] 登记项

- `E-V40-2` — 技能诊断产物 schema v1：`internal/analysis/skill_report.go`（`SkillReport` + fail-closed `Validate`，schema id `analysis.skill_report` / 版本 `v1`）；同目录 `report.md`（字段 / 判据 / golden 样本 / 实测输出）+ `metrics.json` + `mutation.log`（两道破坏真做真还原）。判据 `go test ./internal/analysis -run TestSkillReportSchema -v` 与 `go test ./internal/repoguard -run TestV2Evidence -v`（后者真实读取本报告并按生产 `Validate` 校验 golden 样本）。边界：schema 校验通过**不证明**技能已真实执行；执行真实性归执行器回执。
