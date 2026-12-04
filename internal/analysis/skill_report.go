package analysis

// I-V40.P4（E-V40-2）· 技能诊断产物 schema v1。
//
// 位置：设计 §V-40 把「技能声明对齐 / 证据门禁」的产物 schema 交给 analytics，
// agent 侧只消费、不复制第二份。本文件只定义**产物契约**与 fail-closed 校验：
// 一份 `SkillReport` 通过 `Validate` 只说明它**是一份形状合格的自述**，
// **不证明**某个技能真的执行过、更不证明输出正确 —— 那是执行器回执与证据账本的职责。
//
// 版本策略（与 docs/api-schema.md §8 一致）：
//   - `schema_id` / `schema_version` 是产物身份，不是可选装饰：校验时与下列常量逐字比对，
//     未知 id / 版本一律拒绝（含「未来版本」与空串）。
//   - 改字段名、删字段、改终态词表、改必填集合 = **新版本号**（`v2`），
//     并在 `docs/api-schema.md` 先登记；已入库的 v1 产物按 v1 校验，不就地重写。

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// 产物身份。两者都进 wire，且都参与校验；`SkillReportSchemaVersion` 单独保留，
// 是为了让「同一 id 的下一版」不必改 id 也能被旧消费端按版本号拒绝。
const (
	SkillReportSchemaID      = "analysis.skill_report"
	SkillReportSchemaVersion = "v1"
)

// SkillTerminalState 是技能终态闭集。只认两种：
// 没有「进行中」——产物只在终态落盘；未终态的执行器没有可校验的产物。
type SkillTerminalState string

const (
	SkillSucceeded SkillTerminalState = "succeeded"
	SkillFailed    SkillTerminalState = "failed"
)

// ErrSkillReportInvalid 是产物形状不合格的唯一哨兵。
// 调用方用 errors.Is 判失败原因，不必解析文本；具体缺项/越界写在错误正文里。
var ErrSkillReportInvalid = errors.New("skill report invalid")

// SkillCoordinates 是复现坐标：谁跑、用什么参数、读的是哪一版数据。
//
// `Model` 可空：确定性技能（纯计算 / 规则）没有模型，硬填一个占位值反而会让
// 「模型是哪一版」变成假坐标。其余三项必填，缺一不可复现。
type SkillCoordinates struct {
	Tool        string `json:"tool"`
	Model       string `json:"model,omitempty"`
	ParamsHash  string `json:"params_hash"`
	DataVersion string `json:"data_version"`
}

// SkillReportError 是失败时的结构化错误。
//
// 用结构化字段而不是一句自由文本：调用方要能按 `code` 聚合失败、按 `message` 定位；
// 只有 message 的错误在门禁里等同于「没说原因」。
type SkillReportError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// SkillReport 是技能自述产物的 v1 形状。
//
// `Output` 是输出负载（原样透传，不在这里解释）；`OutputHash` 是输出内容 hash，
// 二者至少有其一。两者同时给时必须一致（见 Validate）；只给 hash 是允许的
// —— 大输出可以只留内容寻址，不把整份负载塞进诊断行。
type SkillReport struct {
	SchemaID      string             `json:"schema_id"`
	SchemaVersion string             `json:"schema_version"`
	SkillName     string             `json:"skill_name"`
	SkillVersion  string             `json:"skill_version"`
	RunID         string             `json:"run_id"`
	TerminalState SkillTerminalState `json:"terminal_state"`
	Output        json.RawMessage    `json:"output,omitempty"`
	OutputHash    string             `json:"output_hash,omitempty"`
	Coordinates   SkillCoordinates   `json:"coordinates"`
	Error         *SkillReportError  `json:"error,omitempty"`
}

// SkillOutputHash 返回输出负载的内容 hash（sha256，小写十六进制）。
// 与 `Validate` 的比对口径一致：hash 覆盖的是**产出方序列化后的字节**。
func SkillOutputHash(payload []byte) string {
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:])
}

// Validate 对 SkillReport 做 fail-closed 校验，错误正文点名缺项。
//
// 拒绝条件（一条不放宽）：
//  1. `schema_id` / `schema_version` 缺失或不是本版本；
//  2. `skill_name` / `skill_version` 缺失（技能身份不完整就无法对齐声明）；
//  3. `run_id` 缺失（产物无法回溯到一次执行）；
//  4. `terminal_state` 缺失或不在闭集；
//  5. 复现坐标缺 `tool` / `params_hash` / `data_version`；
//  6. `succeeded` 但既无 `output` 也无 `output_hash`；
//  7. `failed` 但没有结构化错误，或错误的 `code` / `message` 为空；
//  8. 同时给 `output` 与 `output_hash` 而两者不一致（hash 不能是随手写的装饰）。
func (r SkillReport) Validate() error {
	if strings.TrimSpace(r.SchemaID) == "" {
		return skillReportInvalid("missing schema_id")
	}
	if r.SchemaID != SkillReportSchemaID {
		return skillReportInvalid("unknown schema_id %q (want %q)", r.SchemaID, SkillReportSchemaID)
	}
	if strings.TrimSpace(r.SchemaVersion) == "" {
		return skillReportInvalid("missing schema_version")
	}
	if r.SchemaVersion != SkillReportSchemaVersion {
		return skillReportInvalid("unknown schema_version %q (want %q)", r.SchemaVersion, SkillReportSchemaVersion)
	}
	if strings.TrimSpace(r.SkillName) == "" {
		return skillReportInvalid("missing skill_name")
	}
	if strings.TrimSpace(r.SkillVersion) == "" {
		return skillReportInvalid("missing skill_version")
	}
	if strings.TrimSpace(r.RunID) == "" {
		return skillReportInvalid("missing run_id")
	}
	switch r.TerminalState {
	case "":
		return skillReportInvalid("missing terminal_state")
	case SkillSucceeded, SkillFailed:
		// 闭集内，继续。
	default:
		return skillReportInvalid("unknown terminal_state %q (want %q or %q)",
			r.TerminalState, SkillSucceeded, SkillFailed)
	}
	if strings.TrimSpace(r.Coordinates.Tool) == "" {
		return skillReportInvalid("missing coordinates.tool")
	}
	if strings.TrimSpace(r.Coordinates.ParamsHash) == "" {
		return skillReportInvalid("missing coordinates.params_hash")
	}
	if strings.TrimSpace(r.Coordinates.DataVersion) == "" {
		return skillReportInvalid("missing coordinates.data_version")
	}

	switch r.TerminalState {
	case SkillSucceeded:
		hasOutput := len(r.Output) > 0
		hasHash := strings.TrimSpace(r.OutputHash) != ""
		if !hasOutput && !hasHash {
			return skillReportInvalid("succeeded report has no output: missing output / output_hash")
		}
		if hasOutput && hasHash && !strings.EqualFold(r.OutputHash, SkillOutputHash(r.Output)) {
			return skillReportInvalid("output_hash does not match output payload")
		}
	case SkillFailed:
		if r.Error == nil {
			return skillReportInvalid("failed report has no error: missing error")
		}
		if strings.TrimSpace(r.Error.Code) == "" {
			return skillReportInvalid("failed report has no error cause: missing error.code")
		}
		if strings.TrimSpace(r.Error.Message) == "" {
			return skillReportInvalid("failed report has no error reason: missing error.message")
		}
	}
	return nil
}

func skillReportInvalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrSkillReportInvalid, fmt.Sprintf(format, args...))
}
