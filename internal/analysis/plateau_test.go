package analysis

// I-V24.P1（E-V24-1）：参数网格预注册的行为判据。
//
// 钉住：网格只能经 `NewParameterGrid` 构造（零值网格拒绝评估）、轴值严格递增
// （邻域依赖下标相邻）、点键稳定、出库即拷贝。

import (
	"strings"
	"testing"
)

func plateauGrid(t *testing.T) ParameterGrid {
	t.Helper()
	grid, err := NewParameterGrid("grid-ma-cross-v1", []GridParam{
		{Name: "lookback", Values: []float64{5, 10, 20}},
		{Name: "threshold", Values: []float64{0.1, 0.2, 0.3}},
	})
	if err != nil {
		t.Fatalf("NewParameterGrid: %v", err)
	}
	return grid
}

func TestPlateauGrid(t *testing.T) {
	grid := plateauGrid(t)
	if !grid.Declared() {
		t.Fatal("构造函数产出的网格必须 Declared")
	}
	cells := grid.Cells()
	if len(cells) != 9 {
		t.Fatalf("cells = %d, want 3×3=9", len(cells))
	}
	if cells[0].Key != "lookback=5|threshold=0.1" {
		t.Fatalf("首点键 = %q, want lookback=5|threshold=0.1", cells[0].Key)
	}
	if got := cells[len(cells)-1].Key; got != "lookback=20|threshold=0.3" {
		t.Fatalf("末点键 = %q", got)
	}
	for _, cell := range cells {
		if len(cell.Index) != 2 {
			t.Fatalf("点 %q 下标维度 = %d, want 2", cell.Key, len(cell.Index))
		}
	}

	// 邻域：中心 9 点；角点 4 点；边中点 6 点。
	center, err := grid.Neighborhood(cells[4].Index)
	if err != nil {
		t.Fatalf("Neighborhood(center): %v", err)
	}
	if len(center) != 9 {
		t.Fatalf("中心邻域 = %d, want 9", len(center))
	}
	corner, err := grid.Neighborhood(cells[0].Index)
	if err != nil {
		t.Fatalf("Neighborhood(corner): %v", err)
	}
	if len(corner) != 4 {
		t.Fatalf("角点邻域 = %d, want 4", len(corner))
	}
	edge, err := grid.Neighborhood(cells[1].Index)
	if err != nil {
		t.Fatalf("Neighborhood(edge): %v", err)
	}
	if len(edge) != 6 {
		t.Fatalf("边中点邻域 = %d, want 6", len(edge))
	}

	// 出库即拷贝：改返回的 Params 不得污染已预注册网格。
	cells[0].Params["lookback"] = 999
	again := grid.Cells()
	if again[0].Params["lookback"] != 5 {
		t.Fatalf("Cells() 未拷贝，网格被调用方改坏：%v", again[0].Params)
	}

	// 零值网格：未预注册，拒绝评估。
	var undeclared ParameterGrid
	if undeclared.Declared() {
		t.Fatal("零值网格不得 Declared")
	}
	if _, err := undeclared.Neighborhood([]int{0}); err == nil {
		t.Fatal("零值网格的邻域必须拒绝")
	}
	if _, err := EvaluateNeighborhood(undeclared, "x", nil); err == nil {
		t.Fatal("零值网格不得评估")
	}
	if _, err := SelectPlateauPoint(undeclared, "x", nil); err == nil {
		t.Fatal("零值网格不得做选择")
	}

	// 构造校验：空 id / 无轴 / 空值 / 重复轴 / 值非严格递增。
	if _, err := NewParameterGrid("", []GridParam{{Name: "a", Values: []float64{1}}}); err == nil {
		t.Fatal("空 grid_id 必须拒绝")
	}
	if _, err := NewParameterGrid("g", nil); err == nil {
		t.Fatal("无轴必须拒绝")
	}
	if _, err := NewParameterGrid("g", []GridParam{{Name: "a"}}); err == nil {
		t.Fatal("空值列必须拒绝")
	}
	if _, err := NewParameterGrid("g", []GridParam{
		{Name: "a", Values: []float64{1}},
		{Name: "a", Values: []float64{2}},
	}); err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("重复轴必须拒绝，got %v", err)
	}
	if _, err := NewParameterGrid("g", []GridParam{{Name: "a", Values: []float64{2, 1}}}); err == nil {
		t.Fatal("值非严格递增必须拒绝（邻域依赖下标相邻）")
	}
}
