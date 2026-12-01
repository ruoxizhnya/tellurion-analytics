package analysis

// I-V25.P3（E-V25-2 的注册腿）：预注册指标表的行为判据。
//
// 钉住：每条指标必须带 metric_caliber_id 与方向；封存后改指标被拒；对照时必须
// 带出与注册一致的指纹（否则无法证明「没有跑完再挑指标」）。

import (
	"regexp"
	"strings"
	"testing"
)

func preRegisteredFixture(t *testing.T) *PreRegisteredMetrics {
	t.Helper()
	reg, err := NewPreRegisteredMetrics("shadow-data-pack-v3", MetricSpec{
		Name: "sharpe", CaliberID: "metrics.sharpe.daily.v1", Direction: DirectionHigherIsBetter,
	}, []MetricSpec{
		{Name: "max_drawdown", CaliberID: "metrics.max_drawdown.daily.v1", Direction: DirectionLowerIsBetter},
		{Name: "turnover", CaliberID: "metrics.turnover.daily.v1", Direction: DirectionLowerIsBetter},
		{Name: "capacity", CaliberID: "metrics.capacity.daily.v1", Direction: DirectionHigherIsBetter},
	})
	if err != nil {
		t.Fatalf("NewPreRegisteredMetrics: %v", err)
	}
	return &reg
}

func TestPreRegisteredMetrics(t *testing.T) {
	reg := preRegisteredFixture(t)
	if len(reg.Specs()) != 4 {
		t.Fatalf("specs = %d, want 主 + 3 约束", len(reg.Specs()))
	}
	if _, err := reg.Seal(); err != nil {
		t.Fatalf("Seal: %v", err)
	}
	fingerprint := reg.Fingerprint()
	if !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(fingerprint) {
		t.Fatalf("fingerprint = %q, want 64 位十六进制", fingerprint)
	}
	if err := reg.Verify(fingerprint); err != nil {
		t.Fatalf("Verify(自身指纹): %v", err)
	}
	if _, err := reg.Seal(); err == nil {
		t.Fatal("重复封存必须拒绝")
	}
	if err := reg.Verify(strings.Repeat("0", 64)); err == nil {
		t.Fatal("指纹不一致必须拒绝")
	}

	// 事后改指标：封存后必须拒绝。
	if err := reg.Amend(MetricSpec{Name: "sharpe", CaliberID: "metrics.sharpe.weekly.v2", Direction: DirectionHigherIsBetter}); err == nil {
		t.Fatal("封存后改口径必须拒绝（ADR-048 D3）")
	}
	if delta := reg.Primary.CaliberID; delta != "metrics.sharpe.daily.v1" {
		t.Fatalf("被拒的 Amend 改了主指标口径：%q", delta)
	}

	// 口径变了 ⇒ 指纹必须跟着变（证明指纹覆盖 caliber id）。
	other := preRegisteredFixture(t)
	other.Primary.CaliberID = "metrics.sharpe.weekly.v2"
	if _, err := other.Seal(); err != nil {
		t.Fatalf("Seal(other): %v", err)
	}
	if other.Fingerprint() == fingerprint {
		t.Fatal("改了 metric caliber 但指纹没变：指纹没覆盖口径")
	}

	// 未封存不得 Verify。
	unsealed := preRegisteredFixture(t)
	if err := unsealed.Verify(""); err == nil {
		t.Fatal("未封存注册的 Verify 必须拒绝")
	}

	// 构造校验。
	if _, err := NewPreRegisteredMetrics("", MetricSpec{Name: "sharpe", CaliberID: "c", Direction: DirectionHigherIsBetter}, nil); err == nil {
		t.Fatal("空 registration_id 必须拒绝")
	}
	if _, err := NewPreRegisteredMetrics("r", MetricSpec{Name: "sharpe", Direction: DirectionHigherIsBetter}, nil); err == nil {
		t.Fatal("缺 metric_caliber_id 必须拒绝")
	}
	if _, err := NewPreRegisteredMetrics("r", MetricSpec{Name: "sharpe", CaliberID: "c", Direction: "sideways"}, nil); err == nil {
		t.Fatal("方向不明必须拒绝")
	}
	if _, err := NewPreRegisteredMetrics("r", MetricSpec{Name: "sharpe", CaliberID: "c", Direction: DirectionHigherIsBetter},
		[]MetricSpec{{Name: "sharpe", CaliberID: "c2", Direction: DirectionLowerIsBetter}}); err == nil {
		t.Fatal("约束与主指标重名必须拒绝")
	}
}
