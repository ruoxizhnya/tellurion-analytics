package analysis

import (
	"fmt"
	"sort"
)

// MinEquityPoints 是相关性分析要求的最小净值点数（与 core 同口径）。
// 转成收益后是 MinEquityPoints-1 个点，远高于 Pearson 的最小 2 点。
const MinEquityPoints = 30

// MaxCorrelationIDs 是相关性请求允许的最大 run 数。
const MaxCorrelationIDs = 8

// CorrelationRequest 是 POST /api/analysis/correlation 的入参。
//
// 只给 run_ids ⇒ 纯两两矩阵（既有行为不变）。给了任一滚动字段
// （baseline_run_ids / candidate_run_id / window / threshold）⇒ 进入 P1c
// 滚动判定模式：baseline_run_ids 与 candidate_run_id 必填，run_ids 可省略
// （省略时矩阵取基线与候选的并集）。
type CorrelationRequest struct {
	RunIDs         []string `json:"run_ids"`
	BaselineRunIDs []string `json:"baseline_run_ids,omitempty"`
	CandidateRunID string   `json:"candidate_run_id,omitempty"`
	Window         int      `json:"window,omitempty"`
	Threshold      float64  `json:"threshold,omitempty"`
}

// CorrelationPayload 是相关性报告体。
// 口径 frozen：Pearson、按名字排序、截断到最短、对角 1.0。
// 滚动字段只在滚动判定模式下出现（omitempty），旧报告体与旧响应逐字节不变。
type CorrelationPayload struct {
	Strategies    []string        `json:"strategies"`
	Correlations  [][]float64     `json:"correlations"`
	Rolling       []RollingWindow `json:"rolling,omitempty"`
	MaxCorr       *float64        `json:"max_corr,omitempty"`
	Pass          *bool           `json:"pass,omitempty"`
	MethodVersion string          `json:"method_version,omitempty"`
}

// buildCorrelationPayload 计算两两 Pearson 相关。
//
// 任一 run 不可用（缺 / invalid / failed / 点数不足 / 收益退化）即整体拒绝，
// **不返回部分矩阵**（少一行会误导）。
func buildCorrelationPayload(ids []string, results map[string]*BacktestResponse) (CorrelationPayload, error) {
	if len(ids) < 2 {
		return CorrelationPayload{}, invalidf("correlation requires at least 2 run_ids")
	}
	if len(ids) > MaxCorrelationIDs {
		return CorrelationPayload{}, invalidf("correlation accepts at most %d run_ids", MaxCorrelationIDs)
	}

	strategies := append([]string(nil), ids...)
	sort.Strings(strategies)

	returnsByStrategy, minLen, err := prepareReturns(strategies, results)
	if err != nil {
		return CorrelationPayload{}, err
	}

	n := len(strategies)
	matrix := make([][]float64, n)
	for i := range matrix {
		matrix[i] = make([]float64, n)
		matrix[i][i] = 1.0
	}
	for i := 0; i < n; i++ {
		for j := i + 1; j < n; j++ {
			c := pearson(returnsByStrategy[strategies[i]][:minLen], returnsByStrategy[strategies[j]][:minLen])
			if c != c { // NaN：任一序列方差为 0
				return CorrelationPayload{}, &IncompleteError{
					Missing: fmt.Sprintf("non-degenerate returns of %s / %s", strategies[i], strategies[j]),
				}
			}
			matrix[i][j] = c
			matrix[j][i] = c
		}
	}
	return CorrelationPayload{Strategies: strategies, Correlations: matrix}, nil
}

// prepareReturns 把每个 run 的净值曲线转成收益序列，并返回截断到最短后的长度。
// 任一 run 不可用 / 点数不足即整体拒绝（不返回半份输入）。
func prepareReturns(ids []string, results map[string]*BacktestResponse) (map[string][]float64, int, error) {
	returns := make(map[string][]float64, len(ids))
	minLen := -1
	for _, id := range ids {
		resp, ok := results[id]
		if !ok || resp == nil {
			return nil, 0, fmt.Errorf("%w: %s", ErrRunNotFound, id)
		}
		if err := requireResult(resp); err != nil {
			return nil, 0, err
		}
		rets, err := equityReturns(resp, id)
		if err != nil {
			return nil, 0, err
		}
		returns[id] = rets
		if minLen < 0 || len(rets) < minLen {
			minLen = len(rets)
		}
	}
	return returns, minLen, nil
}

// equityReturns 取净值序列并转成收益；点数不足 MinEquityPoints 即拒算。
func equityReturns(resp *BacktestResponse, id string) ([]float64, error) {
	values := make([]float64, 0, len(resp.PortfolioValues))
	for _, pv := range resp.PortfolioValues {
		values = append(values, pv.TotalValue)
	}
	if len(values) < MinEquityPoints {
		return nil, &IncompleteError{
			Missing: "equity_curve",
			Detail:  fmt.Sprintf("run %s (need >= %d points)", id, MinEquityPoints),
		}
	}
	return equityToReturns(values), nil
}

// equityToReturns 把净值曲线转成简单收益；前值为 0 ⇒ 该点收益按 0（与 core 同口径）。
func equityToReturns(equity []float64) []float64 {
	if len(equity) < 2 {
		return nil
	}
	out := make([]float64, 0, len(equity)-1)
	for i := 1; i < len(equity); i++ {
		prev := equity[i-1]
		if prev == 0 {
			out = append(out, 0)
			continue
		}
		out = append(out, (equity[i]-prev)/prev)
	}
	return out
}

// requireResult 把上游三值映射成领域哨兵（原样透传，不重判）。
func requireResult(resp *BacktestResponse) error {
	if err := validateResultContract(resp); err != nil {
		return err
	}
	switch resp.Status {
	case ResultCompleted:
		if len(resp.PortfolioValues) == 0 {
			return &IncompleteError{Missing: "portfolio_values"}
		}
		return nil
	case ResultInvalid:
		return &InvalidReasonsError{Reasons: append([]string(nil), resp.InvalidReasons...)}
	default: // ResultFailed（validateResultContract 已排除其他取值）
		return &FailedError{Message: resp.Error}
	}
}
