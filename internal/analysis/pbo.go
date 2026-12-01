package analysis

// I-V24.P4（E-V24-3）：PBO / CSCV（组合对称交叉验证的回测过拟合概率）。
//
// 口径（Bailey et al. 的 CSCV）：把样本期切成 S 个等长块，枚举全部「取一半块做 IS、
// 另一半做 OOS」的组合；每个组合里选出 IS 表现最好的配置，看它在 OOS 的排名，
// 用 logit 变换后统计「IS 最优在 OOS 落到后半区」的比例，即 PBO。
//
// 失败语义（设计 §1 V-24）：PBO 超阈值不晋级 —— `PBOGate` 直接返回错误，
// 调用方拿不到「可以晋级」的布尔值去绕。

import (
	"fmt"
	"math"
	"strconv"
)

const (
	// DefaultPBOSplits 是默认分块数（S 必须为偶数，S/2 与 S/2 对半）。
	DefaultPBOSplits = 10
	// MinPBOSplits 是可做 CSCV 的最小分块数。
	MinPBOSplits = 4
	// DefaultPBOThreshold 是 PBO 的晋级上限。
	DefaultPBOThreshold = 0.5
	// PBOCaliberID 是 PBO 的口径标识。
	PBOCaliberID = "pbo.cscv.sharpe.v1"
)

// PBOMatrix 是 PBO 的输入：每个配置在每段样本期的收益（行 = 配置，列 = 期）。
type PBOMatrix struct {
	Configs []string    `json:"configs"`
	Periods []string    `json:"periods,omitempty"`
	Returns [][]float64 `json:"returns"`
}

// PBOResult 是 PBO 的结论。
type PBOResult struct {
	Caliber      string  `json:"caliber"`
	Configs      int     `json:"configs"`
	Periods      int     `json:"periods"`
	Splits       int     `json:"splits"`
	Combinations int     `json:"combinations"`
	PBOScore     float64 `json:"pbo_score"`
	Threshold    float64 `json:"threshold"`
	Pass         bool    `json:"pass"`
	BestConfig   string  `json:"best_config,omitempty"`
	Note         string  `json:"note,omitempty"`
}

// ComputePBO 计算 PBO（splits/threshold 传 0 用默认值）。
func ComputePBO(matrix PBOMatrix, splits int, threshold float64) (PBOResult, error) {
	if len(matrix.Configs) < 2 {
		return PBOResult{}, invalidf("pbo requires at least 2 configs, got %d", len(matrix.Configs))
	}
	if len(matrix.Returns) != len(matrix.Configs) {
		return PBOResult{}, invalidf("pbo returns rows = %d, want %d (one per config)", len(matrix.Returns), len(matrix.Configs))
	}
	periods := len(matrix.Returns[0])
	if periods == 0 {
		return PBOResult{}, invalidf("pbo returns have no periods")
	}
	seen := make(map[string]bool, len(matrix.Configs))
	for _, name := range matrix.Configs {
		if name == "" {
			return PBOResult{}, invalidf("pbo config name is required")
		}
		if seen[name] {
			return PBOResult{}, invalidf("duplicate pbo config %q", name)
		}
		seen[name] = true
	}
	for i, row := range matrix.Returns {
		if len(row) != periods {
			return PBOResult{}, invalidf("pbo config %q has %d periods, want %d", matrix.Configs[i], len(row), periods)
		}
	}
	if splits == 0 {
		splits = DefaultPBOSplits
	}
	if splits < MinPBOSplits || splits%2 != 0 {
		return PBOResult{}, invalidf("pbo splits must be even and >= %d, got %d", MinPBOSplits, splits)
	}
	if periods%splits != 0 {
		return PBOResult{}, invalidf("pbo periods (%d) must be divisible by splits (%d)", periods, splits)
	}
	if threshold == 0 {
		threshold = DefaultPBOThreshold
	}
	if threshold <= 0 || threshold >= 1 {
		return PBOResult{}, invalidf("pbo threshold must be within (0, 1), got %v", threshold)
	}

	blockSize := periods / splits
	combos := blockCombinations(splits, splits/2)
	overfit := 0
	for _, isBlocks := range combos {
		inSample := make([]bool, splits)
		for _, b := range isBlocks {
			inSample[b] = true
		}
		isBest := 0
		bestSharpe := math.Inf(-1)
		oosSharpe := make([]float64, len(matrix.Configs))
		for c, row := range matrix.Returns {
			isRet := sampleBlocks(row, blockSize, inSample, true)
			oosRet := sampleBlocks(row, blockSize, inSample, false)
			if s := sharpeOf(isRet); s > bestSharpe {
				bestSharpe = s
				isBest = c
			}
			oosSharpe[c] = sharpeOf(oosRet)
		}
		// OOS 排名：1 = 最差；并列按「不低于」计，避免并列被算成过拟合。
		rank := 1
		for c, s := range oosSharpe {
			if c != isBest && s < oosSharpe[isBest] {
				rank++
			}
		}
		omega := float64(rank) / float64(len(matrix.Configs)+1)
		logit := math.Log(omega / (1 - omega))
		if logit <= 0 {
			overfit++
		}
	}

	result := PBOResult{
		Caliber:      PBOCaliberID,
		Configs:      len(matrix.Configs),
		Periods:      periods,
		Splits:       splits,
		Combinations: len(combos),
		PBOScore:     float64(overfit) / float64(len(combos)),
		Threshold:    threshold,
		BestConfig:   bestByMeanSharpe(matrix),
	}
	result.Pass = result.PBOScore <= threshold
	if !result.Pass {
		result.Note = "PBO " + strconv.FormatFloat(result.PBOScore, 'f', 4, 64) +
			" 超过阈值 " + strconv.FormatFloat(threshold, 'f', 4, 64) + "：不晋级"
	}
	return result, nil
}

// PBOGate 是晋级门：PBO 超阈值直接拒绝，不返回可绕过的布尔值。
func PBOGate(result PBOResult) error {
	if result.Pass {
		return nil
	}
	return fmt.Errorf("pbo gate rejected: score %.4f > threshold %.4f (%d configs × %d combos)",
		result.PBOScore, result.Threshold, result.Configs, result.Combinations)
}

// sampleBlocks 按块拼接收益；inSample=true 取标记块，false 取补集。
func sampleBlocks(row []float64, blockSize int, inSample []bool, want bool) []float64 {
	out := make([]float64, 0, len(row)/2)
	for block, take := range inSample {
		if take != want {
			continue
		}
		out = append(out, row[block*blockSize:(block+1)*blockSize]...)
	}
	return out
}

// sharpeOf 是块内收益的 Sharpe（均值/样本标准差，无风险利率 0）。
func sharpeOf(returns []float64) float64 {
	if len(returns) < 2 {
		return 0
	}
	std := sampleStdDev(returns)
	if std == 0 {
		return 0
	}
	return mean(returns) / std
}

// bestByMeanSharpe 取全样本 Sharpe 最高的配置（诊断用，不参与 PBO）。
func bestByMeanSharpe(matrix PBOMatrix) string {
	best := ""
	bestSharpe := math.Inf(-1)
	for i, row := range matrix.Returns {
		if s := sharpeOf(row); s > bestSharpe {
			bestSharpe = s
			best = matrix.Configs[i]
		}
	}
	return best
}

// blockCombinations 枚举从 n 个块里取 k 个的全部组合（升序，稳定）。
func blockCombinations(n, k int) [][]int {
	out := make([][]int, 0, 252)
	combo := make([]int, 0, k)
	var walk func(start int)
	walk = func(start int) {
		if len(combo) == k {
			out = append(out, append([]int(nil), combo...))
			return
		}
		for i := start; i <= n-(k-len(combo)); i++ {
			combo = append(combo, i)
			walk(i + 1)
			combo = combo[:len(combo)-1]
		}
	}
	walk(0)
	return out
}
