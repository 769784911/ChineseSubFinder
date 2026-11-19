package settings

import "github.com/ChineseSubFinder/ChineseSubFinder/pkg/types/common"

// SubPriority decides which downloaded subtitle is kept when several fit.
type SubPriority struct {
	SiteOrder     []string `json:"site_order"`     // subtitle sites, most preferred first
	Language      string   `json:"language"`       // "bilingual" (default), "chs" or "cht"
	MatchRelease  *bool    `json:"match_release"`  // prefer subs whose name matches the video's release tags; nil = true
	DurationMatch *bool    `json:"duration_match"` // prefer subs whose length matches the video; nil = true
}

const (
	SubLangBilingual = "bilingual"
	SubLangChs       = "chs"
	SubLangCht       = "cht"
)

// DefaultSiteOrder is the order used before this setting existed, minus dead sites.
var DefaultSiteOrder = []string{"xunlei_search", "assrt", "shooter", "xunlei"}

func NewSubPriority() *SubPriority {
	on := true
	return &SubPriority{
		SiteOrder:     append([]string{}, DefaultSiteOrder...),
		Language:      SubLangBilingual,
		MatchRelease:  &on,
		DurationMatch: &on,
	}
}

// Check fills defaults for configs saved before this setting existed and keeps the site
// list to known sites: unknown names are dropped, missing ones appended in default order.
func (p *SubPriority) Check() {
	known := map[string]bool{}
	for _, s := range DefaultSiteOrder {
		known[s] = true
	}
	// 老配置里没有 xunlei_search，它比哈希接口有用得多，这种情况默认放到最前面。
	// 用户手动调整过顺序（列表里有）就不再干预。
	hadSearchSite := false
	seen := map[string]bool{}
	order := make([]string, 0, len(DefaultSiteOrder))
	for _, s := range p.SiteOrder {
		if s == common.SubSiteXunLeiSearch {
			hadSearchSite = true
		}
		if known[s] && !seen[s] {
			order = append(order, s)
			seen[s] = true
		}
	}
	for _, s := range DefaultSiteOrder {
		if !seen[s] {
			order = append(order, s)
		}
	}
	if hadSearchSite == false {
		for i, s := range order {
			if s == common.SubSiteXunLeiSearch {
				order = append(order[:i], order[i+1:]...)
				break
			}
		}
		order = append([]string{common.SubSiteXunLeiSearch}, order...)
	}
	p.SiteOrder = order
	if p.Language != SubLangChs && p.Language != SubLangCht {
		p.Language = SubLangBilingual
	}
	if p.MatchRelease == nil {
		on := true
		p.MatchRelease = &on
	}
	if p.DurationMatch == nil {
		on := true
		p.DurationMatch = &on
	}
}
