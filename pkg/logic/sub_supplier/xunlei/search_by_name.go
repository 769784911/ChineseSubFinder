package xunlei

import (
	"fmt"
	"net/url"
	"sort"
	"strings"

	"github.com/ChineseSubFinder/ChineseSubFinder/pkg"
	"github.com/ChineseSubFinder/ChineseSubFinder/pkg/language"
	"github.com/ChineseSubFinder/ChineseSubFinder/pkg/settings"
	types_language "github.com/ChineseSubFinder/ChineseSubFinder/pkg/types/language"
	"github.com/ChineseSubFinder/ChineseSubFinder/pkg/types/common"
	"github.com/ChineseSubFinder/ChineseSubFinder/pkg/types/supplier"
)

// 迅雷有两个字幕接口，行为完全不同：
//
//   - subxl/{cid}.json —— 按文件哈希（cid）查。只有「别人上传过同一份文件」才有结果，
//     网盘挂载 / .strm / 自己压制的片源基本永远查不到；.strm 文件只有一百多字节，
//     连哈希都算不出来（getCid 直接返回空）。
//   - oracle/subtitle?name= —— 迅雷影音的字幕搜索，按名字模糊匹配。番号、剧集 SxxExx
//     都能命中，这才是可用的搜索入口。
//
// 这里把两者合起来：先按名字搜（主力），能算出 cid 的再按哈希补一遍（精确匹配优先）。

const (
	// 每个关键词最多取几条候选（够排序用，又不会一次搜索打出几十个下载）
	nameSearchTopN = 4
	// 一个视频最多下载几份候选字幕，用于时长 / 语言 / 站点排序
	nameSearchMaxDownload = 6
)

type oracleItem struct {
	Gcid       string   `json:"gcid"`
	Cid        string   `json:"cid"`
	Url        string   `json:"url"`
	Ext        string   `json:"ext"`
	Name       string   `json:"name"`
	SimpleName string   `json:"simple_name"`
	Duration   int64    `json:"duration"` // 字幕对应的影片时长，单位毫秒
	Languages  []string `json:"languages"`
	Score      int64    `json:"score"`
	ExtraName  string   `json:"extra_name"`
}

type oracleReply struct {
	Code   int          `json:"code"`
	Data   []oracleItem `json:"data"`
	Result string       `json:"result"`
}

func (s *Supplier) searchUrl() string {
	u := ""
	if x := settings.Get().AdvancedSettings.SuppliersSettings.Xunlei; x != nil {
		u = x.SearchUrl
	}
	if strings.TrimSpace(u) == "" {
		u = common.SubXunLeiSearchUrlDef
	}
	return u
}

// SearchByName 调用迅雷的名字搜索接口。keyword 为空或结果为空都不算错误。
func (s *Supplier) SearchByName(keyword string) ([]oracleItem, error) {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return nil, nil
	}
	httpClient, err := pkg.NewHttpClient()
	if err != nil {
		return nil, err
	}
	var reply oracleReply
	resp, err := httpClient.R().
		SetResult(&reply).
		Get(fmt.Sprintf(s.searchUrl(), url.QueryEscape(keyword)))
	if err != nil {
		if resp != nil {
			s.log.Errorln(s.GetSupplierName(), "SearchByName", keyword, err.Error())
		}
		return nil, err
	}
	if reply.Code != 0 {
		s.log.Warningln(s.GetSupplierName(), "SearchByName", keyword, "code =", reply.Code, reply.Result)
		return nil, nil
	}
	return reply.Data, nil
}

// getSubListFromFileByName 按关键词搜索并下载候选字幕，供后续按名字/时长排序。
func (s *Supplier) getSubListFromFileByName(filePath string, keywords []string) ([]supplier.SubInfo, error) {

	if len(keywords) == 0 {
		return nil, nil
	}

	type oneHit struct {
		item oracleItem
		lang types_language.MyLanguage
	}
	hits := make([]oneHit, 0, nameSearchTopN*len(keywords))
	seen := make(map[string]bool)

	for _, keyword := range keywords {
		items, err := s.SearchByName(keyword)
		if err != nil {
			s.log.Warningln(s.GetSupplierName(), "search by name failed:", keyword, err)
			continue
		}
		s.log.Infoln(s.GetSupplierName(), "search by name:", keyword, "->", len(items), "results")
		taken := 0
		for _, item := range items {
			if item.Url == "" || item.Cid == "" {
				continue
			}
			if seen[item.Cid] {
				continue
			}
			langStr := strings.Join(item.Languages, "&")
			tmpLang := language.LangConverter4Sub_Supplier(langStr)
			// 和哈希路径一致：中文优先，非中文只在中文不够时补位
			if language.HasChineseLang(tmpLang) == false && taken >= nameSearchTopN {
				continue
			}
			seen[item.Cid] = true
			hits = append(hits, oneHit{item: item, lang: tmpLang})
			taken++
			if taken >= nameSearchTopN {
				break
			}
		}
	}

	if len(hits) == 0 {
		return nil, nil
	}

	// 中文优先，其次按迅雷自己的打分
	sort.SliceStable(hits, func(i, j int) bool {
		ci := language.HasChineseLang(hits[i].lang)
		cj := language.HasChineseLang(hits[j].lang)
		if ci != cj {
			return ci
		}
		return hits[i].item.Score > hits[j].item.Score
	})
	if len(hits) > nameSearchMaxDownload {
		hits = hits[:nameSearchMaxDownload]
	}

	videoFileName := baseName(filePath)
	out := make([]supplier.SubInfo, 0, len(hits))
	for i, hit := range hits {
		item := hit.item
		subInfo, err := s.fileDownloader.Get(s.GetSupplierName(), int64(i), videoFileName, item.Url, item.Score, 0, item.Cid)
		if err != nil {
			s.log.Errorln(s.GetSupplierName(), "download", item.Name, err)
			continue
		}
		out = append(out, *subInfo)
	}
	return out, nil
}

func baseName(p string) string {
	idx := strings.LastIndexAny(p, `/\`)
	if idx < 0 {
		return p
	}
	return p[idx+1:]
}
