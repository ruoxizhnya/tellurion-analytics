package stress

// 包内原语的边界判据：分位夹取、PRNG 退化入参、相对偏差、收益累乘。

import (
	"math"
	"testing"
)

func TestStressPrimitives(t *testing.T) {
	// 分位：空样本 0，p=0 / p=1 夹到两端，不改入参。
	if got := percentile(nil, 0.5); got != 0 {
		t.Fatalf("空样本分位 = %v, want 0", got)
	}
	sorted := []float64{1, 2, 3, 4}
	if percentile(sorted, 0) != 1 || percentile(sorted, 1) != 4 {
		t.Fatalf("端点分位夹取不对：%v/%v", percentile(sorted, 0), percentile(sorted, 1))
	}
	source := []float64{3, 1, 2}
	if got := quantileOf(source, 0.5); got != 2 {
		t.Fatalf("中位 = %v, want 2", got)
	}
	if source[0] != 3 {
		t.Fatal("quantileOf 不得改入参顺序")
	}

	// PRNG：非正上界退化 0，不 panic。
	r := newRNG(1)
	if r.intn(0) != 0 || r.intn(-5) != 0 {
		t.Fatal("intn 对非正上界必须退化为 0")
	}
	// 正态数有限且均值接近 0（同 seed 可复现）。
	sum := 0.0
	for i := 0; i < 4000; i++ {
		v := r.normal()
		if math.IsNaN(v) || math.IsInf(v, 0) {
			t.Fatalf("正态抽样出现非有限值：%v", v)
		}
		sum += v
	}
	if avg := sum / 4000; math.Abs(avg) > 0.05 {
		t.Fatalf("正态抽样均值偏差过大：%v", avg)
	}

	// 相对偏差：源为 0 时退化为绝对比较。
	if !relativeGapOK(0.0001, 0, 0.3) {
		t.Fatal("源为 0 且偏差在容差内应通过")
	}
	if relativeGapOK(0.5, 0, 0.3) {
		t.Fatal("源为 0 且偏差超容差应失败")
	}
	if !relativeGapOK(1.1, 1.0, 0.3) || relativeGapOK(1.5, 1.0, 0.3) {
		t.Fatal("相对偏差判定不对")
	}

	// 收益累乘：+10% 后 -10% 净亏 1%。
	if got := cumulativeReturn([]float64{0.1, -0.1}); math.Abs(got+0.01) > 1e-12 {
		t.Fatalf("累乘收益 = %v, want -0.01", got)
	}
	// 最大回撤：单调上涨为 0。
	if got := maxDrawdownOf([]float64{0.01, 0.02, 0.03}); got != 0 {
		t.Fatalf("单调上涨的最大回撤 = %v, want 0", got)
	}
}
