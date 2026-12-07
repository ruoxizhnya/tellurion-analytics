package analysis

// V3.0 M0-01 · `LabelSpec` 的 analytics owner 纵切（不可变版本化 + 严格校验）。
//
// 设计：`tellurion-docs:docs/design/v3-0-m0-implementation-design.md` §2.3 / §3 / §4.3 / §7.3。
//
// 本文件只做**评估标签**（`label_type=rule_strategy_evaluation`）的产物契约与存储，
// 不做标签生成、训练/验证切分、purge/embargo 计算或任何模型训练——那些是协议字段，
// 不是本仓能力。收益口径只以 `return_definition_ref` **引用** core 的 WFA 指标口径，
// 本仓不复制算法（ADR-048 D1）。
//
// 形状归属：设计 §8 顺序 0 把 `research` 纯形状包归 contracts；该包**尚未发版**
// （2026-12-06 实测 contracts worktree 无 `research/` 目录）。因此本文件的 wire 形状
// 是**过渡期本地镜像**，字段序 / 词表 / canonical 规则与设计一致；contracts tag 发布后
// 按 §10.1 做机械迁移（只换类型 owner，校验语义逐字保留），不在这里 import 未发布的包。
//
// 不变量（设计 §1.3 / §3）：
//  1. 登记即冻结：主键 `(label_id, version)`，`content_hash` 唯一；只插不改。
//  2. `content_hash` 是**派生值**不是声明值：客户端提交值必须与服务端重算一致。
//  3. 未知字段 / 未知枚举 / 未知版本 / 缺字段一律拒绝，错误点名缺项。
//  4. hash 缺失或不匹配 ⇒ 拒绝；不用「最新版本」或空串补齐。

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	contracts "github.com/ruoxizhnya/tellurion-contracts/engine"
	"github.com/ruoxizhnya/tellurion-contracts/research"
)

const (
	// LabelSpecDomainTag 是 canonical hash 的域标签（设计 §3.1）：**别名** contracts 常量，
	// 本仓不再自己写一份字符串（换编码 = 换标签 = 新 hash 语义，两处必须同一值）。
	LabelSpecDomainTag = research.DomainLabelSpecHash
	// LabelSpecVersionV1 是 M0 唯一接受的版本。
	LabelSpecVersionV1 = "v1"
	// LabelTypeRuleStrategyEvaluation 是 M0 唯一的标签类型（评估标签，不是训练标签）。
	LabelTypeRuleStrategyEvaluation = "rule_strategy_evaluation"
	// LabelWindowTrainTestFold 是 M0 唯一的标签窗口语义（逐折 test 窗）。
	LabelWindowTrainTestFold = "train_test_fold"

	// M0 只允许「事后协议化重放」与「研究用途」。
	RegistrationRetrospectiveReplay = "retrospective_replay"
	EvidenceEligibilityResearchOnly = "research_only"
)

// labelIDPattern 与设计 §2.1 的稳定 ID 规则一致（research/universe/label 共用）。
var labelIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{2,63}$`)

// coreVersionedRefPattern 是**外部 owner**（core）的版本化引用形状，与 contracts
// `research/validate.go` 逐字一致：`core.walkforward.metrics/v1`（路径式）或
// `ashare-metric-v1`（core 现有指标口径 ID）。裸字符串（无 `/vN` 也无 `-vN`）拒绝。
var coreVersionedRefPattern = regexp.MustCompile(`^(?:[a-z0-9][a-z0-9._:-]*/v[0-9]+|[a-z0-9][a-z0-9._:-]*-v[0-9]+)$`)

// versionedRefPattern 是**本仓 owner** 的版本化引用形状：在 core 的两种写法之外
// 也接受本仓既有口径 id 的 `.vN` 形式（`wfa.oos.v1` / `wfa.diff.v1`，
// ARCHITECTURE.md §10.1 已登记）。本仓 caliber 的权威是下面的闭集，形状只是第一道门。
var versionedRefPattern = regexp.MustCompile(`^(?:[a-z0-9][a-z0-9._:-]*/v[0-9]+|[a-z0-9][a-z0-9._:-]*[-.]v[0-9]+)$`)

// fillTimingVocabulary 是 `signal_time` / `execution_time` 的冻结词表：复用
// `engine.FillTiming`（contracts `research` 同源），**不新增** `close` / `open` 这类未登记值。
var fillTimingVocabulary = []string{"same_close", "next_open"}

// knownReturnDefinitions 是**允许**引用的 core WFA 收益口径版本（闭集）。
//
// 这也只是「引用哪个口径」的登记表，不复制算法：主指标含义由 core 的 WFA 聚合端给出。
// 两个取值都来自实测口径：`core.walkforward.metrics/v1`（设计示例）与
// `ashare-metric-v1`（contracts `research` golden 夹具使用的 core 现有指标口径 ID）。
// 新增口径 = 新版本号，先改文档。
var knownReturnDefinitions = []string{"ashare-metric-v1", "core.walkforward.metrics/v1"}

// knownMetricCalibers 是本仓（口径 owner）能解析的显式主指标口径（闭集）。
//
// 设计 §3.4：版本化外部引用「owner 不认识该 ID/版本 ⇒ 400 unknown_ref」。
// 取值必须同时满足 contracts 的版本化引用形状（`.../vN` 或 `...-vN`），
// 因此本仓 v2 的 `wfa.oos.v1` / `wfa.diff.v1`（`....vN` 形式）**不能**直接用作
// LabelSpec 的 caliber ref —— 需要它们时按 contract 形状新登记（如 `wfa.oos/v1`）。
var knownMetricCalibers = []string{"core.walkforward.metric_caliber/v1"}

// primaryMetricVocabulary 是 `primary_metrics` 的闭集（设计 §2.3）。
var primaryMetricVocabulary = []string{
	"avg_degradation",
	"avg_test_return",
	"avg_test_sharpe",
	"overall_pass",
}

var (
	// ErrLabelSpecInvalid 是形状不合格（缺字段 / 非正数 / 未排序等）。
	ErrLabelSpecInvalid = errors.New("label spec invalid")
	// ErrLabelSpecUnknownReturnDefinition 是收益口径引用不在登记闭集。
	ErrLabelSpecUnknownReturnDefinition = errors.New("unknown return definition")
	// ErrLabelSpecUnknownMetricCaliber 是主指标口径引用本仓不认识（设计 §3.4 unknown_ref）。
	ErrLabelSpecUnknownMetricCaliber = errors.New("unknown metric caliber")
	// ErrLabelSpecUnknownRef 是「引用不可解析」的公共哨兵（上面两条都包裹它）。
	ErrLabelSpecUnknownRef = errors.New("unknown label spec reference")
	// ErrLabelSpecUnknownEnum 是终态词表 / 时间词表 / 标签窗口取值越界。
	ErrLabelSpecUnknownEnum = errors.New("unknown label spec enum")
	// ErrLabelSpecUnknownField 是请求体出现未声明字段（DisallowUnknownFields）。
	ErrLabelSpecUnknownField = errors.New("unknown label spec field") // ErrLabelSpecHashMismatch 是提交的 content_hash 与重算值不一致（或缺失 / 非小写）。
	ErrLabelSpecHashMismatch = errors.New("label spec hash mismatch")
	// ErrLabelSpecNotFound 是读回不存在的版本。
	ErrLabelSpecNotFound = errors.New("label spec not found")
	// ErrLabelSpecConflict 是同 `(label_id, version)` 已登记且内容 hash 不同（不可变冲突）。
	ErrLabelSpecConflict = errors.New("label spec conflict")
)

// LabelSpec 是 v1 的 wire 形状。字段**顺序即 canonical 顺序**（设计 §3.2 规则 2）。
//
// `content_hash` 不参与 canonical 计算（否则自指）：canonicalBytes 用不含该字段的
// 镜像结构编码，客户端按同一规则派生后提交。
type LabelSpec struct {
	LabelID               string   `json:"label_id"`
	Version               string   `json:"version"`
	LabelType             string   `json:"label_type"`
	ReturnDefinitionRef   string   `json:"return_definition_ref"`
	MetricCaliberRef      string   `json:"metric_caliber_ref"`
	PrimaryMetrics        []string `json:"primary_metrics"`
	BenchmarkRef          *string  `json:"benchmark_ref"`
	PredictionHorizonDays int      `json:"prediction_horizon_days"`
	HoldingHorizonDays    int      `json:"holding_horizon_days"`
	SignalTime            string   `json:"signal_time"`
	ExecutionTime         string   `json:"execution_time"`
	LabelWindow           string   `json:"label_window"`
	SuspensionPolicy      string   `json:"suspension_policy"`
	DelistingPolicy       string   `json:"delisting_policy"`
	TradabilityPolicy     string   `json:"tradability_policy"`
	CostTreatment         string   `json:"cost_treatment"`
	OverlapPolicy         string   `json:"overlap_policy"`
	RegistrationMode      string   `json:"registration_mode"`
	EvidenceEligibility   string   `json:"evidence_eligibility"`
	ContentHash           string   `json:"content_hash"`
}

// LabelSpecRecord 是 `analysis.label_specs` 的一行（不可变）。
type LabelSpecRecord struct {
	LabelID             string
	Version             string
	ContentHash         string
	Canonical           string
	LabelType           string
	ReturnDefinitionRef string
	MetricCaliberRef    string
	CreatedAt           time.Time
}

// toContract 把本地 wire 形状转成 contracts 的 `research.LabelSpec`。
//
// v0.25.1 起 canonical / hash / 形状校验的**唯一实现**在 contracts
// （`research/label.go` 的 `CanonicalBytes` / `Hash` / `Validate`）；本仓只保留
// owner 侧策略（口径闭集、错误哨兵与 PG 存储），不再自己写一份 canonical 编码 ——
// 两套编码正是「改一边另一边不会红」的病根。
func (s LabelSpec) toContract() research.LabelSpec {
	return research.LabelSpec{
		LabelID:               s.LabelID,
		Version:               s.Version,
		LabelType:             research.LabelType(s.LabelType),
		ReturnDefinitionRef:   s.ReturnDefinitionRef,
		MetricCaliberRef:      s.MetricCaliberRef,
		PrimaryMetrics:        append([]string(nil), s.PrimaryMetrics...),
		BenchmarkRef:          s.BenchmarkRef,
		PredictionHorizonDays: s.PredictionHorizonDays,
		HoldingHorizonDays:    s.HoldingHorizonDays,
		SignalTime:            contracts.FillTiming(s.SignalTime),
		ExecutionTime:         contracts.FillTiming(s.ExecutionTime),
		LabelWindow:           research.LabelWindow(s.LabelWindow),
		SuspensionPolicy:      s.SuspensionPolicy,
		DelistingPolicy:       s.DelistingPolicy,
		TradabilityPolicy:     s.TradabilityPolicy,
		CostTreatment:         s.CostTreatment,
		OverlapPolicy:         s.OverlapPolicy,
		RegistrationMode:      research.RegistrationMode(s.RegistrationMode),
		EvidenceEligibility:   research.EvidenceEligibility(s.EvidenceEligibility),
		ContentHash:           s.ContentHash,
	}
}

// Canonical 返回 contracts 口径的 canonical JSON（无 BOM / 无 CR / 无 HTML 转义 /
// 无尾随换行；数组由校验保证已升序）。
//
// **hash 排除字段**（设计 §3）：`content_hash` 自身与服务端生成的时间字段
// （`created_at`；LabelSpec 没有 `frozen_at`）不进入 canonical —— 排除规则由
// contracts 的 `canonicalBytes` 实现，本仓不再复制。`created_at` 只存在于
// `LabelSpecRecord`，从不进 wire 形状。
func (s LabelSpec) Canonical() (string, error) {
	canonical, err := s.toContract().CanonicalBytes()
	if err != nil {
		return "", fmt.Errorf("label spec: canonical bytes: %w", err)
	}
	return string(canonical), nil
}

// ComputeHash 返回 contracts 派生的 `content_hash`（64 位小写 hex）。
func (s LabelSpec) ComputeHash() (string, error) {
	hash, err := s.toContract().Hash()
	if err != nil {
		return "", fmt.Errorf("label spec: derive hash: %w", err)
	}
	return hash, nil
}

// Validate 是 fail-closed 校验；错误正文点名缺项 / 越界值。
//
// 顺序刻意从身份 → 词表 → 形状 → 引用 → hash：先拒「不知道该是什么」的输入，
// 再拒「知道是什么但填错了」的输入，最后拒「内容被改过但 hash 没改」的输入。
func (s LabelSpec) Validate() error {
	if strings.TrimSpace(s.LabelID) == "" {
		return labelSpecInvalid("missing label_id")
	}
	if !labelIDPattern.MatchString(s.LabelID) {
		return labelSpecInvalid("label_id %q does not match %s", s.LabelID, labelIDPattern)
	}
	if strings.TrimSpace(s.Version) == "" {
		return labelSpecInvalid("missing version")
	}
	if s.Version != LabelSpecVersionV1 {
		return labelSpecUnknownEnum("unknown version %q (want %q)", s.Version, LabelSpecVersionV1)
	}
	if strings.TrimSpace(s.LabelType) == "" {
		return labelSpecInvalid("missing label_type")
	}
	if s.LabelType != LabelTypeRuleStrategyEvaluation {
		return labelSpecUnknownEnum("unknown label_type %q (want %q)", s.LabelType, LabelTypeRuleStrategyEvaluation)
	}

	if strings.TrimSpace(s.ReturnDefinitionRef) == "" {
		return labelSpecInvalid("missing return_definition_ref")
	}
	if !containsString(knownReturnDefinitions, s.ReturnDefinitionRef) {
		return fmt.Errorf("%w: %w: unknown return_definition_ref %q (allowed: %s)",
			ErrLabelSpecUnknownRef, ErrLabelSpecUnknownReturnDefinition,
			s.ReturnDefinitionRef, strings.Join(knownReturnDefinitions, ", "))
	}
	if strings.TrimSpace(s.MetricCaliberRef) == "" {
		return labelSpecInvalid("missing metric_caliber_ref")
	}
	if !versionedRefPattern.MatchString(s.MetricCaliberRef) {
		return labelSpecInvalid("metric_caliber_ref %q is not a versioned reference (want ...vN)", s.MetricCaliberRef)
	}
	if !containsString(knownMetricCalibers, s.MetricCaliberRef) {
		return fmt.Errorf("%w: %w: unknown metric_caliber_ref %q (allowed: %s)",
			ErrLabelSpecUnknownRef, ErrLabelSpecUnknownMetricCaliber,
			s.MetricCaliberRef, strings.Join(knownMetricCalibers, ", "))
	}

	// `benchmark_ref` 是可空**版本化**外部引用（合同 §3.4）：`null` = 无基准（合法），
	// 空串一律拒绝；非 null 的版本形状由下面的 contracts 形状校验兜底
	// （`csi300-v1` 合法，裸 `csi300` 拒），错误正文由 contracts 点名 benchmark_ref。
	if s.BenchmarkRef != nil && strings.TrimSpace(*s.BenchmarkRef) == "" {
		return labelSpecInvalid("benchmark_ref must be null or a versioned reference (empty string is rejected)")
	}

	if len(s.PrimaryMetrics) == 0 {
		return labelSpecInvalid("missing primary_metrics")
	}
	if !sort.StringsAreSorted(s.PrimaryMetrics) {
		return labelSpecInvalid("primary_metrics must be sorted ascending")
	}
	for i, metric := range s.PrimaryMetrics {
		if !containsString(primaryMetricVocabulary, metric) {
			return labelSpecUnknownEnum("unknown primary_metric %q (allowed: %s)",
				metric, strings.Join(primaryMetricVocabulary, ", "))
		}
		if i > 0 && s.PrimaryMetrics[i-1] == metric {
			return labelSpecInvalid("primary_metrics has duplicate %q", metric)
		}
	}

	if s.PredictionHorizonDays <= 0 {
		return labelSpecInvalid("prediction_horizon_days must be positive (got %d)", s.PredictionHorizonDays)
	}
	if s.HoldingHorizonDays <= 0 {
		return labelSpecInvalid("holding_horizon_days must be positive (got %d)", s.HoldingHorizonDays)
	}

	if !oneOf(s.SignalTime, fillTimingVocabulary...) {
		return labelSpecUnknownEnum("unknown signal_time %q (allowed: %s)", s.SignalTime, strings.Join(fillTimingVocabulary, ", "))
	}
	if !oneOf(s.ExecutionTime, fillTimingVocabulary...) {
		return labelSpecUnknownEnum("unknown execution_time %q (allowed: %s)", s.ExecutionTime, strings.Join(fillTimingVocabulary, ", "))
	}
	if s.LabelWindow != LabelWindowTrainTestFold {
		return labelSpecUnknownEnum("unknown label_window %q (want %q)", s.LabelWindow, LabelWindowTrainTestFold)
	}

	for _, field := range []struct{ name, value string }{
		{"suspension_policy", s.SuspensionPolicy},
		{"delisting_policy", s.DelistingPolicy},
		{"tradability_policy", s.TradabilityPolicy},
		{"cost_treatment", s.CostTreatment},
		{"overlap_policy", s.OverlapPolicy},
	} {
		if strings.TrimSpace(field.value) == "" {
			return labelSpecInvalid("missing %s", field.name)
		}
	}

	if s.RegistrationMode != RegistrationRetrospectiveReplay {
		return labelSpecUnknownEnum("unknown registration_mode %q (M0 only allows %q)",
			s.RegistrationMode, RegistrationRetrospectiveReplay)
	}
	if s.EvidenceEligibility != EvidenceEligibilityResearchOnly {
		return labelSpecUnknownEnum("unknown evidence_eligibility %q (M0 only allows %q)",
			s.EvidenceEligibility, EvidenceEligibilityResearchOnly)
	}

	// contracts 的形状兜底（v0.25.1 起 canonical/hash/形状的唯一实现）：本仓已逐项预检
	// 上面那些有专属文案的字段，这里兜住其余形状（如 benchmark_ref 的版本形状）。
	if _, err := s.toContract().CanonicalBytes(); err != nil {
		return fmt.Errorf("%w: %v", ErrLabelSpecInvalid, err)
	}

	if strings.TrimSpace(s.ContentHash) == "" {
		return fmt.Errorf("%w: missing content_hash", ErrLabelSpecHashMismatch)
	}
	if s.ContentHash != strings.ToLower(s.ContentHash) || len(s.ContentHash) != 64 || !isHex(s.ContentHash) {
		return fmt.Errorf("%w: content_hash %q is not 64 lowercase hex", ErrLabelSpecHashMismatch, s.ContentHash)
	}
	computed, err := s.ComputeHash()
	if err != nil {
		return err
	}
	if s.ContentHash != computed {
		return fmt.Errorf("%w: submitted %s, recomputed %s (canonical bytes changed without rehashing)",
			ErrLabelSpecHashMismatch, s.ContentHash, computed)
	}
	return nil
}

// ToRecord 校验并折成可落库的一行（校验失败不产记录）。
func (s LabelSpec) ToRecord(now time.Time) (LabelSpecRecord, error) {
	if err := s.Validate(); err != nil {
		return LabelSpecRecord{}, err
	}
	canonical, err := s.Canonical()
	if err != nil {
		return LabelSpecRecord{}, err
	}
	return LabelSpecRecord{
		LabelID:             s.LabelID,
		Version:             s.Version,
		ContentHash:         s.ContentHash,
		Canonical:           canonical,
		LabelType:           s.LabelType,
		ReturnDefinitionRef: s.ReturnDefinitionRef,
		MetricCaliberRef:    s.MetricCaliberRef,
		CreatedAt:           now.UTC(),
	}, nil
}

// Spec 是读回时的 wire 形状：canonical 原样解回 + 存储侧身份（created_at 只读）。
func (r LabelSpecRecord) Spec() (LabelSpec, error) {
	var spec LabelSpec
	dec := json.NewDecoder(strings.NewReader(r.Canonical))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&spec); err != nil {
		return LabelSpec{}, fmt.Errorf("label spec: decode stored canonical: %w", err)
	}
	spec.ContentHash = r.ContentHash
	return spec, nil
}

// LabelSpecCaliber 是口径读面的响应：只回引用，不重算指标（设计 §7.3）。
type LabelSpecCaliber struct {
	LabelID             string   `json:"label_id"`
	Version             string   `json:"version"`
	ContentHash         string   `json:"content_hash"`
	LabelType           string   `json:"label_type"`
	ReturnDefinitionRef string   `json:"return_definition_ref"`
	MetricCaliberRef    string   `json:"metric_caliber_ref"`
	PrimaryMetrics      []string `json:"primary_metrics"`
}

func labelSpecInvalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrLabelSpecInvalid, fmt.Sprintf(format, args...))
}

func labelSpecUnknownEnum(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrLabelSpecUnknownEnum, fmt.Sprintf(format, args...))
}

func containsString(set []string, value string) bool {
	for _, candidate := range set {
		if candidate == value {
			return true
		}
	}
	return false
}

func oneOf(value string, allowed ...string) bool { return containsString(allowed, value) }

func isHex(s string) bool {
	for _, c := range s {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// SortedPrimaryMetrics 是给调用方的便捷构造（升序去重），不改变校验口径。
func SortedPrimaryMetrics(metrics ...string) []string {
	out := append([]string(nil), metrics...)
	sort.Strings(out)
	dedup := out[:0]
	for i, m := range out {
		if i > 0 && out[i-1] == m {
			continue
		}
		dedup = append(dedup, m)
	}
	return dedup
}

// LabelSpecView 是登记 / 读回的响应形状（wire 字段 + 服务端时间）。
type LabelSpecView struct {
	LabelSpec
	CreatedAt time.Time `json:"created_at"`
}

// RegisterLabelSpec 校验并登记一个不可变版本（登记即冻结）。
//
// 校验失败不落库；同键同 hash 是 no-op（幂等），异 hash 是 ErrLabelSpecConflict。
func (s *Service) RegisterLabelSpec(ctx context.Context, spec LabelSpec) (LabelSpecView, error) {
	rec, err := spec.ToRecord(s.now())
	if err != nil {
		return LabelSpecView{}, err
	}
	if err := s.store.RegisterLabelSpec(ctx, rec); err != nil {
		return LabelSpecView{}, err
	}
	stored, err := s.store.GetLabelSpec(ctx, rec.LabelID, rec.Version)
	if err != nil {
		return LabelSpecView{}, err
	}
	return LabelSpecView{LabelSpec: spec, CreatedAt: stored.CreatedAt}, nil
}

// GetLabelSpec 读回已登记版本（canonical 解回后原样返回，不回退「最新版本」）。
func (s *Service) GetLabelSpec(ctx context.Context, labelID, version string) (LabelSpecView, error) {
	rec, err := s.store.GetLabelSpec(ctx, labelID, version)
	if err != nil {
		return LabelSpecView{}, err
	}
	spec, err := rec.Spec()
	if err != nil {
		return LabelSpecView{}, err
	}
	return LabelSpecView{LabelSpec: spec, CreatedAt: rec.CreatedAt}, nil
}

// GetLabelSpecCaliber 只回口径引用，不重算指标（设计 §7.3）。
func (s *Service) GetLabelSpecCaliber(ctx context.Context, labelID, version string) (LabelSpecCaliber, error) {
	view, err := s.GetLabelSpec(ctx, labelID, version)
	if err != nil {
		return LabelSpecCaliber{}, err
	}
	return LabelSpecCaliber{
		LabelID:             view.LabelID,
		Version:             view.Version,
		ContentHash:         view.ContentHash,
		LabelType:           view.LabelType,
		ReturnDefinitionRef: view.ReturnDefinitionRef,
		MetricCaliberRef:    view.MetricCaliberRef,
		PrimaryMetrics:      view.PrimaryMetrics,
	}, nil
}
