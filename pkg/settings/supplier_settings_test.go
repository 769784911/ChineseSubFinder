package settings

import (
	"testing"
	"time"

	"github.com/ChineseSubFinder/ChineseSubFinder/pkg/types/common"
)

// 新装环境：每个站点都有自己的默认间隔，迅雷系最保守
func TestDefaultMinIntervals(t *testing.T) {
	s := NewSuppliersSettings()
	cases := map[string]time.Duration{
		common.SubSiteXunLeiSearch: 1000 * time.Millisecond,
		common.SubSiteXunLei:       600 * time.Millisecond,
		common.SubSiteShooter:      800 * time.Millisecond,
		common.SubSiteAssrt:        0, // assrt 自己有 20 秒搜索间隔
	}
	for site, want := range cases {
		if got := s.IntervalFor(site); got != want {
			t.Errorf("IntervalFor(%s) = %v, want %v", site, got, want)
		}
	}
}

// 老配置里没有 min_interval_ms 字段：0 要落回站点默认值，不能变成「不限速」
func TestZeroMeansDefaultNotUnlimited(t *testing.T) {
	one := &OneSupplierSettings{Name: common.SubSiteXunLeiSearch, MinIntervalMs: 0}
	if got := one.EffectiveMinInterval(); got != time.Second {
		t.Fatalf("zero should fall back to the site default, got %v", got)
	}
}

// 负数才表示明确关闭限流
func TestNegativeDisables(t *testing.T) {
	one := &OneSupplierSettings{Name: common.SubSiteXunLeiSearch, MinIntervalMs: -1}
	if got := one.EffectiveMinInterval(); got != 0 {
		t.Fatalf("-1 should disable, got %v", got)
	}
}

// 自定义值生效，并限制在 1 分钟以内
func TestCustomIntervalClamped(t *testing.T) {
	one := &OneSupplierSettings{Name: common.SubSiteXunLeiSearch, MinIntervalMs: 2500}
	if got := one.EffectiveMinInterval(); got != 2500*time.Millisecond {
		t.Fatalf("got %v", got)
	}
	one.MinIntervalMs = 999999
	if got := one.EffectiveMinInterval(); got != time.Minute {
		t.Fatalf("should clamp to 1 minute, got %v", got)
	}
}
