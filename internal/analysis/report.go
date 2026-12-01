package analysis

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
)

// reportIDDomain 是 report_id 哈希的域标签（防止与其他仓的哈希串用）。
const reportIDDomain = "tellurion.analysis_report_id.v1"

// ReportID 派生确定性报告身份。
//
// 构成 frozen（docs/ARCHITECTURE.md §9.6）：(run_id, analysis_type, params_hash,
// input_hash, seed, metrics_version)。同键 ⇒ 同 report_id ⇒ 复用已存报告。
func ReportID(runID string, typ AnalysisType, paramsHash, inputHash string, seed *int64, metricsVersion string) string {
	h := sha256.New()
	writeHashField(h, reportIDDomain)
	writeHashField(h, string(typ))
	writeHashField(h, runID)
	writeHashField(h, paramsHash)
	writeHashField(h, inputHash)
	writeHashField(h, seedCanonical(seed))
	writeHashField(h, metricsVersion)
	return hex.EncodeToString(h.Sum(nil))
}

// seedCanonical 把 *int64 编码成无歧义的字符串：nil ≠ 0（F6）。
func seedCanonical(seed *int64) string {
	if seed == nil {
		return "nil"
	}
	return fmt.Sprintf("s:%d", *seed)
}

// hashJSON 对任意可序列化值做 canonical（结构体字段序固定）SHA-256。
func hashJSON(v any) (string, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}

// hashInputs 把多个输入哈希/原值拼成一个 input_hash（长度前缀，避免歧义）。
func hashInputs(parts ...string) string {
	h := sha256.New()
	for _, p := range parts {
		writeHashField(h, p)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func writeHashField(h interface{ Write([]byte) (int, error) }, s string) {
	fmt.Fprintf(h, "%d:%s\n", len(s), s)
}

// I-V14.P6（E-V14-3）：合成数据的用途纪律。
//
// 合成数据（蒙特卡洛 / 压力路径）**只能用于压力与风险边界**，不得作为参数选择、
// 调优或晋级的输入：用合成数据调参会把「生成器的假设」直接焊进参数，之后无论
// OOS 多好看都证明不了真实数据上的边际。因此用途不是「文档里写一句」，而是入参
// 上的可拒绝字段 + 报告体上的显式标记。
const (
	// SyntheticUsageStressOnly 是唯一允许的用途。
	SyntheticUsageStressOnly = "stress_only"
	// SyntheticUsageTuning 是必须被拒绝的用途（用它就说明合成数据进了调参链）。
	SyntheticUsageTuning = "tuning"
)

// ErrSyntheticUsageForbidden 是「合成数据被用于调参/晋级」的拒绝原因。
var ErrSyntheticUsageForbidden = errors.New("synthetic data is stress-only: parameter tuning is rejected")

// ValidateSyntheticUsage 只放行压力用途；其他用途一律 400 拒绝并点名传入值。
//
// 同时包裹 ErrInvalidParams 与 ErrSyntheticUsageForbidden：前者让 HTTP 层给出 400，
// 后者让调用方（含用例）能按语义判定失败原因，不必解析文本。
func ValidateSyntheticUsage(usage string) error {
	if usage == "" || usage == SyntheticUsageStressOnly {
		return nil
	}
	return fmt.Errorf("%w: %w: usage %q", ErrInvalidParams, ErrSyntheticUsageForbidden, usage)
}
