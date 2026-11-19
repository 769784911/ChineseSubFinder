// Package xunlei_oracle 封装迅雷影音的字幕搜索接口：
//
//	https://api-shoulei-ssl.xunlei.com/oracle/subtitle?name=<关键词>
//
// 它和 subxl/{cid}.json 那个哈希接口完全是两回事：
//   - 哈希接口：只有「别人上传过同一份文件」才有结果，网盘/strm 库基本用不了
//   - 这个接口：按名字模糊匹配，番号、剧集 SxxExx 都能搜到，还带着字幕对应的影片时长
//
// 两个字幕源（xunlei 哈希源、xunlei_search 搜索源）都从这里取，避免各写一份。
package xunlei_oracle

import (
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/ChineseSubFinder/ChineseSubFinder/pkg"
	"github.com/ChineseSubFinder/ChineseSubFinder/pkg/ratelimit"
	"github.com/ChineseSubFinder/ChineseSubFinder/pkg/settings"
	"github.com/ChineseSubFinder/ChineseSubFinder/pkg/types/common"
)

// Item 搜索接口返回的一条字幕
type Item struct {
	Gcid       string   `json:"gcid"`
	Cid        string   `json:"cid"`  // 字幕文件的唯一标识，下载缓存用
	Url        string   `json:"url"`  // 字幕文件的直链
	Ext        string   `json:"ext"`  // srt / ass / ssa
	Name       string   `json:"name"` // 字幕文件名，通常是番号或片名
	SimpleName string   `json:"simple_name"`
	Duration   int64    `json:"duration"`  // 这份字幕对应的影片时长，毫秒
	Languages  []string `json:"languages"` // 简体 / 繁体 / 双语
	Score      int64    `json:"score"`
	ExtraName  string   `json:"extra_name"`
}

// LangString 把 languages 拼成上游语言识别函数认得的字符串
func (i Item) LangString() string {
	return strings.Join(i.Languages, "&")
}

type reply struct {
	Code   int    `json:"code"`
	Data   []Item `json:"data"`
	Result string `json:"result"`
}

// SearchUrl 搜索接口地址，允许用户在配置里改，空则用默认值
func SearchUrl() string {
	if x := settings.Get().AdvancedSettings.SuppliersSettings.XunLeiSearch; x != nil && strings.TrimSpace(x.SearchUrl) != "" {
		return x.SearchUrl
	}
	return common.SubXunLeiSearchUrlDef
}

// Search 按关键词搜索。关键词为空、或者接口返回空列表，都不算错误。
func Search(keyword string) ([]Item, error) {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return nil, nil
	}

	httpClient, err := pkg.NewHttpClient()
	if err != nil {
		return nil, err
	}
	requestURL := fmt.Sprintf(SearchUrl(), url.QueryEscape(keyword))

	var lastErr error
	// 被限流（429/403）时退一步再试一次，别把整轮扫描拖垮
	for attempt := 0; attempt < 2; attempt++ {
		// 同一域名的请求按间隔排队，全库扫描时不会一口气打几十个出去
		ratelimit.WaitSupplier(common.SubSiteXunLeiSearch, requestURL)

		var r reply
		resp, err := httpClient.R().SetResult(&r).Get(requestURL)
		if err != nil {
			if resp != nil {
				return nil, fmt.Errorf("xunlei search %q: %v (status %d)", keyword, err, resp.StatusCode())
			}
			return nil, fmt.Errorf("xunlei search %q: %w", keyword, err)
		}
		if code := resp.StatusCode(); code == 429 || code == 403 {
			lastErr = fmt.Errorf("xunlei search %q: HTTP %d，可能被限流，建议把「请求间隔」调大", keyword, code)
			time.Sleep(retryBackoff(attempt))
			continue
		}
		if r.Code != 0 {
			return nil, fmt.Errorf("xunlei search %q: code %d %s", keyword, r.Code, r.Result)
		}
		return r.Data, nil
	}
	return nil, lastErr
}

// retryBackoff 被限流后的等待时间：5s、10s，最多 10s
func retryBackoff(attempt int) time.Duration {
	d := time.Duration(5*(attempt+1)) * time.Second
	if d > 10*time.Second {
		d = 10 * time.Second
	}
	return d
}
