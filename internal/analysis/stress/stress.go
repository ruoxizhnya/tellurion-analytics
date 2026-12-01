// Package stress 是 v2.0 V-14「合成数据与压力测试」的 analytics 腿。
//
// 落点（设计 §1 V-14）：`I-V14.P1` bootstrap.go（Block Bootstrap）、`I-V14.P3`
// regime.go（regime 条件生成）、`I-V14.P4` scenarios.go（压力场景库）、`I-V14.P5`
// facts.go（风格化事实检验）；`I-V14.P6`（使用纪律）落在 `internal/analysis`。
//
// 边界（AGENTS.md §3）：本包只做生成与检验——纯函数、不读上游、不写任何表；
// 生成结果**只用于压力与风险边界**，不得用于参数选择、调优或晋级（I-V14.P6）。
//
// 未覆盖的外仓腿：`I-V14.P2`（GARCH/GJR 估计）在设计 §2.1 的 DAG 上依赖 kit
// `statistics/process`（`I-V06.P1` 估计器库），该包未交付 ⇒ 挂起，不在本仓另写
// 一份估计器替代；`I-V14.P3` 的真实 regime 标签来自 core `pkg/risk/regime_filter.go`
// （`I-V08.P3`），同样未交付 ⇒ 本包只实现「标签缺失回退全样本并标记」的生成腿。
package stress

import (
	"fmt"
	"math"
	"sort"

	"tellurion-analytics/internal/analysis"
)

// invalidf 构造 400 invalid_params（词表与 `docs/api-schema.md` §2 一致）。
func invalidf(format string, args ...any) error {
	return fmt.Errorf("%w: %s", analysis.ErrInvalidParams, fmt.Sprintf(format, args...))
}

// incomplete 点名缺哪个输入（不产半份结果）。
func incomplete(missing, detail string) error {
	return &analysis.IncompleteError{Missing: missing, Detail: detail}
}

// rng 是确定性 PRNG（SplitMix64），保证同一 seed 同一结果。
type rng struct{ state uint64 }

func newRNG(seed uint64) *rng { return &rng{state: seed} }

func (r *rng) next() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *rng) intn(n int) int {
	if n <= 0 {
		return 0
	}
	return int(r.next() % uint64(n))
}

// float 返回 [0,1) 均匀数（53 位精度）。
func (r *rng) float() float64 {
	return float64(r.next()>>11) / float64(1<<53)
}

// normal 返回标准正态数（Box-Muller；cos 分支，避免耗用两次 uniform 产生耦合）。
func (r *rng) normal() float64 {
	u1 := r.float()
	if u1 <= 0 {
		u1 = math.SmallestNonzeroFloat64
	}
	u2 := r.float()
	return math.Sqrt(-2*math.Log(u1)) * math.Cos(2*math.Pi*u2)
}

// mean 返回算术均值；空切片为 0（与 analysis 包同口径）。
func mean(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sum := 0.0
	for _, v := range values {
		sum += v
	}
	return sum / float64(len(values))
}

// sampleStdDev 返回样本标准差（n-1）；少于 2 个点为 0。
func sampleStdDev(values []float64) float64 {
	n := len(values)
	if n < 2 {
		return 0
	}
	m := mean(values)
	sumSq := 0.0
	for _, v := range values {
		d := v - m
		sumSq += d * d
	}
	return math.Sqrt(sumSq / float64(n-1))
}

// cumulativeReturn 把收益序列累乘成区间总收益：Π(1+r)-1。
func cumulativeReturn(returns []float64) float64 {
	product := 1.0
	for _, r := range returns {
		product *= 1 + r
	}
	return product - 1
}

// percentile 取最近秩：idx = round(p × (n-1))，越界夹到两端。
func percentile(sorted []float64, p float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	idx := int(math.Round(p * float64(len(sorted)-1)))
	if idx < 0 {
		idx = 0
	}
	if idx >= len(sorted) {
		idx = len(sorted) - 1
	}
	return sorted[idx]
}

// quantileOf 对未排序样本取分位（内部排序，不改入参）。
func quantileOf(values []float64, p float64) float64 {
	sorted := append([]float64(nil), values...)
	sort.Float64s(sorted)
	return percentile(sorted, p)
}
