package settings

import (
	"time"

	"github.com/ChineseSubFinder/ChineseSubFinder/pkg/types/common"
)

type SuppliersSettings struct {
	Xunlei       *OneSupplierSettings `json:"xunlei"`
	XunLeiSearch *OneSupplierSettings `json:"xunlei_search"`
	Shooter      *OneSupplierSettings `json:"shooter"`
	Assrt        *OneSupplierSettings `json:"assrt"`
	A4k          *OneSupplierSettings `json:"a4k"`
	SubHD        *OneSupplierSettings `json:"subhd"`
	Zimuku       *OneSupplierSettings `json:"zimuku"`
	SubtitleBest *OneSupplierSettings `json:"subtitle_best"`
}

func NewSuppliersSettings() *SuppliersSettings {
	return &SuppliersSettings{
		Xunlei:       NewOneSupplierSettings(common.SubSiteXunLei, common.SubXunLeiRootUrlDef, "", -1),
		XunLeiSearch: NewOneSupplierSettings(common.SubSiteXunLeiSearch, "", common.SubXunLeiSearchUrlDef, -1),
		Shooter:      NewOneSupplierSettings(common.SubSiteShooter, common.SubShooterRootUrlDef, "", -1),
		Assrt:        NewOneSupplierSettings(common.SubSiteAssrt, common.SubAssrtRootUrlDef, "", -1),
		A4k:          NewOneSupplierSettings(common.SubSiteA4K, common.SubA4kRootUrlDef, common.SubA4kSearchUrl, -1),
		SubtitleBest: NewOneSupplierSettings(common.SubSiteSubtitleBest, common.SubSubtitleBestRootUrlDef, common.SubSubtitleBestSearchMovieUrl, -1),
		// 依然需要给出来，用于手动搜索字幕使用
		SubHD:  NewOneSupplierSettings(common.SubSiteSubHd, common.SubSubHDRootUrlDef, common.SubSubHDSearchUrl, 20),
		Zimuku: NewOneSupplierSettings(common.SubSiteZiMuKu, common.SubZiMuKuRootUrlDef, common.SubZiMuKuSearchFormatUrl, 20),
	}
}

// ReSetSearchUrl 因为 SuppliersSettings 中每个网站的 searchUrl 参数没有开放更改，所以如果有变动，需要重新设置。
// 顺便把老配置里缺失的 min_interval_ms 补成站点默认值，界面上能看到实际生效的数字。
func (s *SuppliersSettings) ReSetSearchUrl() {
	for _, one := range []*OneSupplierSettings{
		s.XunLeiSearch, s.Xunlei, s.Shooter, s.Assrt, s.A4k, s.SubHD, s.Zimuku, s.SubtitleBest,
	} {
		if one != nil && one.MinIntervalMs == 0 {
			one.MinIntervalMs = defaultMinIntervalMs(one.Name)
		}
	}
	if s.XunLeiSearch == nil {
		s.XunLeiSearch = NewOneSupplierSettings(common.SubSiteXunLeiSearch, "", common.SubXunLeiSearchUrlDef, -1)
	} else {
		s.XunLeiSearch.SearchUrl = common.SubXunLeiSearchUrlDef
	}
	s.A4k.SearchUrl = common.SubA4kSearchUrl
	s.SubtitleBest.SearchUrl = common.SubSubtitleBestSearchMovieUrl
	s.SubHD.SearchUrl = common.SubSubHDSearchUrl
	s.Zimuku.SearchUrl = common.SubZiMuKuSearchFormatUrl
}

type OneSupplierSettings struct {
	Name               string `json:"name"`
	RootUrl            string `json:"root_url"`
	SearchUrl          string `json:"search_url"`
	DailyDownloadLimit int    `json:"daily_download_limit" default:"-1"` // -1 是无限制
	// MinIntervalMs 同一个域名两次请求之间的最小间隔（毫秒）。
	// 0 或缺省 = 用该站点的默认值；-1 = 不限制（不建议，容易被封）。
	MinIntervalMs int `json:"min_interval_ms"`
}

func NewOneSupplierSettings(name string, rootUrl, searchUrl string, dailyDownloadLimit int) *OneSupplierSettings {
	return &OneSupplierSettings{Name: name, RootUrl: rootUrl, SearchUrl: searchUrl,
		DailyDownloadLimit: dailyDownloadLimit, MinIntervalMs: defaultMinIntervalMs(name)}
}

// defaultMinIntervalMs 各站点的默认请求间隔。迅雷和它的字幕 CDN 最容易被风控，给得保守一些；
// assrt 自己的接口有 20 秒的搜索间隔，不用再加。
func defaultMinIntervalMs(site string) int {
	switch site {
	case common.SubSiteXunLeiSearch:
		return 1000
	case common.SubSiteXunLei:
		return 600
	case common.SubSiteShooter:
		return 800
	case common.SubSiteZiMuKu, common.SubSiteSubHd:
		return 1000
	}
	return 0
}

// EffectiveMinInterval 实际生效的间隔。0/缺省 -> 站点默认值；负数 -> 不限制。
func (s *OneSupplierSettings) EffectiveMinInterval() time.Duration {
	if s == nil {
		return 0
	}
	ms := s.MinIntervalMs
	if ms == 0 {
		ms = defaultMinIntervalMs(s.Name)
	}
	if ms <= 0 {
		return 0
	}
	if ms > 60000 {
		ms = 60000
	}
	return time.Duration(ms) * time.Millisecond
}

// IntervalFor 按站点名找间隔，找不到返回 0（不限制）
func (s *SuppliersSettings) IntervalFor(name string) time.Duration {
	if s == nil {
		return 0
	}
	for _, one := range []*OneSupplierSettings{
		s.XunLeiSearch, s.Xunlei, s.Shooter, s.Assrt, s.A4k, s.SubHD, s.Zimuku, s.SubtitleBest,
	} {
		if one != nil && one.Name == name {
			return one.EffectiveMinInterval()
		}
	}
	return 0
}

func (s *OneSupplierSettings) GetSearchUrl() string {
	return s.RootUrl + s.SearchUrl
}
