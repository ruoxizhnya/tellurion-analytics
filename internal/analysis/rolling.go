package analysis

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// v2 P1c 门禁的滚动相关性口径（机器证据，不是决策）。
//
// 初始默认：窗口 60 个交易日、步长 20、最小有效样本 40、阈值 0.5。
// 任何口径调整都必须升 RollingMethodVersion 并随响应回传，调用方据此存证；
// pass 只表示「|滚动相关| 全部 < threshold」，采用 / 拒绝由门禁记录裁决。
const (
	// DefaultCorrelationWindow 是滚动窗口长度（收益点 / 交易日）。
	DefaultCorrelationWindow = 60
	// RollingStep 是滚动步长。
	RollingStep = 20
	// MinRollingSamples 是窗口允许的最小有效样本数。
	MinRollingSamples = 40
	// DefaultRollingThreshold 是 P1c 判据阈值（|corr| < threshold ⇒ pass）。
	DefaultRollingThreshold = 0.5
	// RollingMethodVersion 标识当前滚动口径；口径调整必须升版本。
	RollingMethodVersion = "rolling-pearson.v1"
)

// RollingWindow 是一次窗口内候选策略与某条基线的 Pearson 相关。
// WindowStart / WindowEnd 是共同收益序列上的下标（闭区间）。
type RollingWindow struct {
	BaselineRunID string  `json:"baseline_run_id"`
	WindowStart   int     `json:"window_start"`
	WindowEnd     int     `json:"window_end"`
	Correlation   float64 `json:"correlation"`
}

// RollingSpec 是校验并归一化后的滚动参数（缺省值已填入）。
type RollingSpec struct {
	BaselineRunIDs []string
	CandidateRunID string
	Window         int
	Threshold      float64
}

// correlationRollingParams 是滚动模式的 params_hash 形状（进 report_id）：
// 参数变化必须产生新报告，避免复用旧结论。
type correlationRollingParams struct {
	RunIDs         []string `json:"run_ids"`
	BaselineRunIDs []string `json:"baseline_run_ids"`
	CandidateRunID string   `json:"candidate_run_id"`
	Window         int      `json:"window"`
	Threshold      float64  `json:"threshold"`
	MethodVersion  string   `json:"method_version"`
}

// rollingSpec 校验滚动参数；一个滚动字段都没给 ⇒ nil（纯矩阵模式，行为不变）。
func (r CorrelationRequest) rollingSpec() (*RollingSpec, error) {
	if len(r.BaselineRunIDs) == 0 && r.CandidateRunID == "" && r.Window == 0 && r.Threshold == 0 {
		return nil, nil
	}
	if len(r.BaselineRunIDs) == 0 {
		return nil, invalidf("baseline_run_ids is required for rolling correlation")
	}
	candidate := strings.TrimSpace(r.CandidateRunID)
	if candidate == "" {
		return nil, invalidf("candidate_run_id is required for rolling correlation")
	}

	baselines := dedupeIDs(r.BaselineRunIDs)
	for _, id := range baselines {
		if strings.TrimSpace(id) == "" {
			return nil, invalidf("baseline_run_ids must not contain empty values")
		}
		if id == candidate {
			return nil, invalidf("candidate_run_id must not appear in baseline_run_ids")
		}
	}
	sort.Strings(baselines)

	window, err := rollingWindow(r.Window)
	if err != nil {
		return nil, err
	}
	threshold, err := rollingThreshold(r.Threshold)
	if err != nil {
		return nil, err
	}
	return &RollingSpec{
		BaselineRunIDs: baselines,
		CandidateRunID: candidate,
		Window:         window,
		Threshold:      threshold,
	}, nil
}

// rollingWindow 归一化窗口：0 取默认；负数是参数错；
// 低于最小有效样本即 insufficient_sample（不静默放大成默认窗口）。
func rollingWindow(window int) (int, error) {
	if window < 0 {
		return 0, invalidf("window must not be negative")
	}
	if window == 0 {
		return DefaultCorrelationWindow, nil
	}
	if window < MinRollingSamples {
		return 0, fmt.Errorf("%w: window %d < minimum %d", ErrInsufficientSample, window, MinRollingSamples)
	}
	return window, nil
}

// rollingThreshold 归一化阈值：0 取默认，否则必须落在 (0, 1]。
func rollingThreshold(threshold float64) (float64, error) {
	if threshold == 0 {
		return DefaultRollingThreshold, nil
	}
	if threshold < 0 || threshold > 1 {
		return 0, invalidf("threshold must be within (0, 1]")
	}
	return threshold, nil
}

// attachRollingSection 把滚动窗口与判定写进载荷。
//
// 调用方已按 returns 的键校验并加载过全部 run（Service 先走 prepareReturns），
// 这里只做窗口推进：每条基线单独与候选对齐（截断到两者较短序列），窗口按
// RollingStep 前进；max_corr 取全部窗口相关系数绝对值的最大值，
// pass = max_corr < threshold。
func attachRollingSection(payload *CorrelationPayload, spec RollingSpec, returns map[string][]float64) error {
	candidate := returns[spec.CandidateRunID]

	maxCorr := 0.0
	windows := make([]RollingWindow, 0, len(spec.BaselineRunIDs))
	for _, baselineID := range spec.BaselineRunIDs {
		baseline := returns[baselineID]
		common := len(candidate)
		if len(baseline) < common {
			common = len(baseline)
		}
		if common < spec.Window {
			return fmt.Errorf("%w: %s vs %s need >= %d returns, got %d",
				ErrInsufficientSample, spec.CandidateRunID, baselineID, spec.Window, common)
		}
		for start := 0; start+spec.Window <= common; start += RollingStep {
			corr := pearson(candidate[start:start+spec.Window], baseline[start:start+spec.Window])
			if corr != corr { // NaN：窗口内任一序列方差为 0
				return &IncompleteError{
					Missing: fmt.Sprintf("non-degenerate returns of %s / %s", spec.CandidateRunID, baselineID),
					Detail:  fmt.Sprintf("window [%d,%d]", start, start+spec.Window-1),
				}
			}
			windows = append(windows, RollingWindow{
				BaselineRunID: baselineID,
				WindowStart:   start,
				WindowEnd:     start + spec.Window - 1,
				Correlation:   corr,
			})
			if abs := math.Abs(corr); abs > maxCorr {
				maxCorr = abs
			}
		}
	}

	passed := maxCorr < spec.Threshold
	payload.Rolling = windows
	payload.MaxCorr = &maxCorr
	payload.Pass = &passed
	payload.MethodVersion = RollingMethodVersion
	return nil
}
