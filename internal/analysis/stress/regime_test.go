package stress

// I-V14.P3（E-V14-1）的行为判据：条件生成、缺失回退并标记、可复现。

import (
	"reflect"
	"strings"
	"testing"
)

// twoRegimeSource 造一个两个 regime 值域不重叠的源：
// calm 期收益恒为正、crisis 期恒为显著负——这样「块内同 regime」可被逐点验证。
func twoRegimeSource() ([]float64, []string) {
	source := make([]float64, 120)
	labels := make([]string, 120)
	for i := 0; i < 120; i++ {
		if i < 60 {
			source[i] = 0.001 + 0.0001*float64(i%3)
			labels[i] = "calm"
			continue
		}
		source[i] = -0.02 - 0.0001*float64(i%3)
		labels[i] = "crisis"
	}
	return source, labels
}

func TestRegimeConditional(t *testing.T) {
	source, labels := twoRegimeSource()
	spec := RegimeConditionalSpec{
		Bootstrap: BootstrapSpec{Method: MethodMovingBlock, BlockLength: 10, Paths: 4, Seed: 5},
		Regimes: RegimeSeries{
			DefinitionID: "regime.cn.v1",
			Version:      "1",
			Labels:       labels,
		},
	}
	res, err := GenerateRegimeConditional(source, spec)
	if err != nil {
		t.Fatalf("GenerateRegimeConditional: %v", err)
	}
	if res.Fallback {
		t.Fatalf("标签可用时不得回退：%+v", res)
	}
	if res.Caliber != RegimeCaliberID {
		t.Fatalf("caliber = %q, want %q", res.Caliber, RegimeCaliberID)
	}
	if res.DefinitionID != "regime.cn.v1" || res.Version != "1" {
		t.Fatalf("定义身份丢失：%q/%q", res.DefinitionID, res.Version)
	}
	if res.Counts["calm"] != 60 || res.Counts["crisis"] != 60 {
		t.Fatalf("regime 期数 = %v, want calm=60 crisis=60", res.Counts)
	}
	if len(res.Samples) != spec.Bootstrap.Paths {
		t.Fatalf("路径数 = %d, want %d", len(res.Samples), spec.Bootstrap.Paths)
	}
	for p, path := range res.Samples {
		if len(path) != len(source) {
			t.Fatalf("路径 %d 长度 = %d, want %d", p, len(path), len(source))
		}
		for idx, v := range path {
			if labels[idx] == "calm" && v <= 0 {
				t.Fatalf("路径 %d 第 %d 期 (calm) 取到了非 calm 收益 %v", p, idx, v)
			}
			if labels[idx] == "crisis" && v >= -0.01 {
				t.Fatalf("路径 %d 第 %d 期 (crisis) 取到了非 crisis 收益 %v", p, idx, v)
			}
		}
	}
	// 同一 seed 逐位一致。
	again, err := GenerateRegimeConditional(source, spec)
	if err != nil {
		t.Fatalf("GenerateRegimeConditional(again): %v", err)
	}
	if !reflect.DeepEqual(res.Samples, again.Samples) {
		t.Fatal("同一 seed 两次条件生成必须逐位一致")
	}
}

// TestRegimeConditionalFallback 钉住「regime 缺失回退全样本并标记」。
func TestRegimeConditionalFallback(t *testing.T) {
	source := calibrationSource(90)
	base := BootstrapSpec{Method: MethodMovingBlock, BlockLength: 15, Paths: 3, Seed: 9}
	cases := []struct {
		name    string
		regimes RegimeSeries
		wantMsg string
	}{
		{"缺版本", RegimeSeries{DefinitionID: "regime.cn.v1", Labels: make([]string, len(source))}, "版本"},
		{"缺标签", RegimeSeries{DefinitionID: "regime.cn.v1", Version: "1"}, "标签"},
		{"长度不符", RegimeSeries{DefinitionID: "regime.cn.v1", Version: "1", Labels: []string{"calm"}}, "期数"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res, err := GenerateRegimeConditional(source, RegimeConditionalSpec{Bootstrap: base, Regimes: tc.regimes})
			if err != nil {
				t.Fatalf("标签不可用时必须回退而不是报错：%v", err)
			}
			if !res.Fallback {
				t.Fatal("必须标 Fallback=true（不得当成已条件化）")
			}
			if !strings.Contains(res.Note, "回退全样本") || !strings.Contains(res.Note, tc.wantMsg) {
				t.Fatalf("回退说明未点名原因：%q（want 含 %q）", res.Note, tc.wantMsg)
			}
			if len(res.Samples) != base.Paths || len(res.Samples[0]) != len(source) {
				t.Fatalf("回退后的路径形状不对：%d×%d", len(res.Samples), len(res.Samples[0]))
			}
			if res.Counts != nil {
				t.Fatalf("回退时不得伪造 regime 计数：%v", res.Counts)
			}
		})
	}

	// 空标签也走回退。
	empty := RegimeSeries{DefinitionID: "regime.cn.v1", Version: "1", Labels: make([]string, len(source))}
	res, err := GenerateRegimeConditional(source, RegimeConditionalSpec{Bootstrap: base, Regimes: empty})
	if err != nil {
		t.Fatalf("空标签必须回退：%v", err)
	}
	if !res.Fallback || !strings.Contains(res.Note, "空 regime 标签") {
		t.Fatalf("空标签回退说明不对：%+v", res)
	}
}

func TestRegimeConditionalRejectsBadSpec(t *testing.T) {
	source, labels := twoRegimeSource()
	// horizon 与标签时间轴不一致 ⇒ 拒绝（否则标签与期号错位）。
	_, err := GenerateRegimeConditional(source, RegimeConditionalSpec{
		Bootstrap: BootstrapSpec{Method: MethodMovingBlock, BlockLength: 10, Paths: 2, Horizon: 50, Seed: 1},
		Regimes:   RegimeSeries{DefinitionID: "regime.cn.v1", Version: "1", Labels: labels},
	})
	if err == nil || !strings.Contains(err.Error(), "horizon") {
		t.Fatalf("horizon 与标签轴不一致必须拒绝：%v", err)
	}
	// bootstrap 规格非法 ⇒ 拒绝。
	_, err = GenerateRegimeConditional(source, RegimeConditionalSpec{
		Bootstrap: BootstrapSpec{Method: MethodMovingBlock, BlockLength: 0, Paths: 2},
		Regimes:   RegimeSeries{DefinitionID: "regime.cn.v1", Version: "1", Labels: labels},
	})
	if err == nil {
		t.Fatal("块长为零必须拒绝")
	}
}
