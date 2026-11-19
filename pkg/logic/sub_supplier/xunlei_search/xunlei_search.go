// Package xunlei_search 迅雷影音字幕搜索源（api-shoulei-ssl.xunlei.com/oracle/subtitle）。
//
// 和 xunlei 源的区别：
//   - xunlei（哈希）：算文件 cid 再查，只有别人上传过同一份文件才命中，strm 文件连 cid 都算不出来
//   - xunlei_search（这个）：按名字搜，番号 / 剧名 SxxExx 都能命中，strm 库可用
//
// 关键词由 pkg/sub_keyword 生成：番号 → 标题+年份 → 清洗后的文件名。
package xunlei_search

import (
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/ChineseSubFinder/ChineseSubFinder/pkg"
	"github.com/ChineseSubFinder/ChineseSubFinder/pkg/decode"
	"github.com/ChineseSubFinder/ChineseSubFinder/pkg/language"
	"github.com/ChineseSubFinder/ChineseSubFinder/pkg/logic/file_downloader"
	"github.com/ChineseSubFinder/ChineseSubFinder/pkg/settings"
	"github.com/ChineseSubFinder/ChineseSubFinder/pkg/sub_keyword"
	"github.com/ChineseSubFinder/ChineseSubFinder/pkg/types"
	"github.com/ChineseSubFinder/ChineseSubFinder/pkg/types/common"
	types_language "github.com/ChineseSubFinder/ChineseSubFinder/pkg/types/language"
	"github.com/ChineseSubFinder/ChineseSubFinder/pkg/types/series"
	"github.com/ChineseSubFinder/ChineseSubFinder/pkg/types/supplier"
	"github.com/ChineseSubFinder/ChineseSubFinder/pkg/video_duration"
	"github.com/ChineseSubFinder/ChineseSubFinder/pkg/xunlei_oracle"
	"github.com/sirupsen/logrus"
)

const (
	// 每个关键词最多收集多少条候选（只是内存里的列表，不产生额外请求）
	perKeywordTopN = 30
	// 一个视频最多真正下载几份：每份都要一次请求，所以排序后只下最靠前的几条
	maxDownloadPerVideo = 4
	// 存活探测词：挑一个有稳定结果的片子，不要用番号（很多番号本来就没字幕）
	checkKeyword = "Interstellar 2014"
)

type Supplier struct {
	log            *logrus.Logger
	fileDownloader *file_downloader.FileDownloader
	isAlive        bool
}

func NewSupplier(fileDownloader *file_downloader.FileDownloader) *Supplier {
	return &Supplier{
		log:            fileDownloader.Log,
		fileDownloader: fileDownloader,
		isAlive:        true, // 默认可用，Check 后再调整
	}
}

func (s *Supplier) GetSupplierName() string {
	return common.SubSiteXunLeiSearch
}

func (s *Supplier) GetLogger() *logrus.Logger {
	return s.log
}

func (s *Supplier) IsAlive() bool {
	return s.isAlive
}

func (s *Supplier) OverDailyDownloadLimit() bool {
	if x := settings.Get().AdvancedSettings.SuppliersSettings.XunLeiSearch; x != nil &&
		x.DailyDownloadLimit == 0 {
		s.log.Warningln(s.GetSupplierName(), "DailyDownloadLimit is 0, will Skip Download")
		return true
	}
	return false
}

// CheckAlive 这个源只有一个接口，能搜到东西就算活着。
func (s *Supplier) CheckAlive() (bool, int64) {
	startT := time.Now()
	items, err := xunlei_oracle.Search(checkKeyword)
	if err != nil {
		s.log.Errorln(s.GetSupplierName(), "CheckAlive:", err)
		s.isAlive = false
		return false, 0
	}
	if len(items) < 1 {
		s.log.Errorln(s.GetSupplierName(), "CheckAlive: no result for", checkKeyword)
		s.isAlive = false
		return false, 0
	}
	s.isAlive = true
	return true, time.Since(startT).Milliseconds()
}

func (s *Supplier) GetSubListFromFile4Movie(filePath string) ([]supplier.SubInfo, error) {
	keywords := make([]string, 0)
	if nfo, err := decode.GetVideoNfoInfo4Movie(filePath); err == nil {
		keywords = sub_keyword.ForMovie(filePath, nfo)
	} else {
		s.log.Debugln(s.GetSupplierName(), "no nfo for", filePath, err)
		keywords = sub_keyword.ForMovie(filePath, types.VideoNfoInfo{})
	}
	return s.searchAndDownload(filePath, keywords)
}

func (s *Supplier) GetSubListFromFile4Series(seriesInfo *series.SeriesInfo) ([]supplier.SubInfo, error) {
	return s.download4Series(seriesInfo)
}

func (s *Supplier) GetSubListFromFile4Anime(seriesInfo *series.SeriesInfo) ([]supplier.SubInfo, error) {
	return s.download4Series(seriesInfo)
}

func (s *Supplier) download4Series(seriesInfo *series.SeriesInfo) ([]supplier.SubInfo, error) {
	all := make([]supplier.SubInfo, 0)
	for _, eps := range seriesInfo.NeedDlEpsKeyList {
		keywords := make([]string, 0)
		if nfo, err := decode.GetVideoNfoInfo4OneSeriesEpisode(eps.FileFullPath); err == nil {
			keywords = sub_keyword.ForEpisode(eps.FileFullPath, nfo, eps.Season, eps.Episode)
		} else {
			keywords = sub_keyword.ForEpisode(eps.FileFullPath, types.VideoNfoInfo{}, eps.Season, eps.Episode)
		}
		one, err := s.searchAndDownload(eps.FileFullPath, keywords)
		if err != nil {
			s.log.Errorln(s.GetSupplierName(), "searchAndDownload", eps.Season, eps.Episode, err)
			continue
		}
		for i := range one {
			one[i].Season = eps.Season
			one[i].Episode = eps.Episode
		}
		all = append(all, one...)
	}
	return all, nil
}

// searchAndDownload 按关键词搜索并把候选字幕下载到临时目录（交给上层排序挑选）。
func (s *Supplier) searchAndDownload(filePath string, keywords []string) ([]supplier.SubInfo, error) {

	if len(keywords) == 0 {
		return nil, errors.New("no keyword")
	}
	if pkg.IsFile(filePath) == false {
		if bok, _, _ := decode.IsFakeBDMVWorked(filePath); bok == false {
			return nil, errors.New(s.GetSupplierName() + " " + filePath + " not exist")
		}
	}

	hits := make([]candidate, 0, perKeywordTopN*len(keywords))
	seen := make(map[string]bool)

	videoCode := sub_keyword.Code(filepath.Base(filePath))
	for _, keyword := range keywords {
		items, err := xunlei_oracle.Search(keyword)
		if err != nil {
			s.log.Warningln(s.GetSupplierName(), "search", keyword, err)
			continue
		}
		s.log.Infof("%s 关键字 %q 搜到 %d 条", s.GetSupplierName(), keyword, len(items))

		taken := 0
		for _, item := range items {
			if item.Url == "" || item.Cid == "" || seen[item.Cid] {
				continue
			}
			tmpLang := language.LangConverter4Sub_Supplier(item.LangString())
			// 中文优先，非中文只在前几条中文不够时补位
			if language.HasChineseLang(tmpLang) == false && taken >= perKeywordTopN {
				continue
			}
			seen[item.Cid] = true
			hits = append(hits, candidate{
				item: item, lang: tmpLang, code: sub_keyword.Code(item.Name), durMs: item.Duration,
			})
			taken++
			if taken >= perKeywordTopN {
				break
			}
		}
		// 已经攒够候选就够用了，后面的关键词不必再打（每个请求都要花配额）
		if len(hits) >= perKeywordTopN {
			break
		}
	}

	if len(hits) == 0 {
		s.log.Infoln(s.GetSupplierName(), "没有搜到任何字幕:", filepath.Base(filePath))
		return nil, nil
	}

	// ---- 番号校验 ----
	// 迅雷的搜索是模糊匹配，"SONE-499" 也可能返回 SONE-498、SONE-4xx 合辑之类的字幕。
	if videoCode != "" {
		var mismatched int
		hits, mismatched = splitByCode(videoCode, hits)
		s.log.Infoln(s.GetSupplierName(), "番号校验:", videoCode,
			"| 候选", len(hits)+mismatched, "条 → 番号一致", len(hits), "条（丢弃", mismatched, "条）")
		if len(hits) == 0 {
			s.log.Warningln(s.GetSupplierName(), "搜索结果的番号全部对不上，放弃这个视频:", videoCode)
			return nil, nil
		}
	}

	// ---- 时长闸门 ----
	// 搜索接口本身就返回每份字幕对应的影片时长，不用先下载再判断：
	// 差太多的（另一部同名片、另一个剪辑）直接丢掉，既省请求也不会挑错。
	videoMs := video_duration.Of(filePath)
	if videoMs > 0 {
		kept := make([]candidate, 0, len(hits))
		dropped := 0
		for _, h := range hits {
			if h.durMs <= 0 {
				kept = append(kept, h) // 时长未知，先留着，后面靠字幕内容判断
				continue
			}
			// 番号一致的候选可以宽一点；认不出番号的必须有「时长铁证」，否则极容易误收别的片子
			enough := video_duration.CloseEnough(videoMs, h.durMs)
			if h.code == "" {
				enough = video_duration.CloseEnoughStrict(videoMs, h.durMs)
			}
			if !enough {
				dropped++
				s.log.Infoln(s.GetSupplierName(), "候选跳过（时长不符）:", h.item.Name,
					"| 字幕对应时长", video_duration.Short(h.durMs),
					"| 视频时长", video_duration.Short(videoMs),
					"| 相差", video_duration.Delta(videoMs, h.durMs))
				continue
			}
			kept = append(kept, h)
		}
		hits = kept
		s.log.Infoln(s.GetSupplierName(), "时长校验:", "视频", video_duration.Short(videoMs),
			"| 候选", len(hits)+dropped, "条 → 时长对得上", len(hits), "条（丢弃", dropped, "条）")
		if len(hits) == 0 {
			s.log.Warningln(s.GetSupplierName(), "候选中没有时长对得上的，放弃这个视频:", filepath.Base(filePath))
			return nil, nil
		}
	}

	// 排序：时长最接近的优先，其次中文，其次接口自己的打分
	sort.SliceStable(hits, func(i, j int) bool {
		di, dj := durDistance(hits[i].durMs, videoMs), durDistance(hits[j].durMs, videoMs)
		if di != dj {
			return di < dj
		}
		ci, cj := language.HasChineseLang(hits[i].lang), language.HasChineseLang(hits[j].lang)
		if ci != cj {
			return ci
		}
		return hits[i].item.Score > hits[j].item.Score
	})
	// 有中文候选时就不用再下非中文的了：打分阶段语言优先，非中文永远选不上，白花一次请求
	if chineseOnly := filterChinese(hits); len(chineseOnly) > 0 && len(chineseOnly) < len(hits) {
		s.log.Infoln(s.GetSupplierName(), "有中文候选", len(chineseOnly), "条，跳过其余",
			len(hits)-len(chineseOnly), "条非中文候选")
		hits = chineseOnly
	}

	if len(hits) > maxDownloadPerVideo {
		s.log.Infoln(s.GetSupplierName(), "可下载候选", len(hits), "条，按排序只下载前",
			maxDownloadPerVideo, "条（其余不下载，节省请求；需要全量请看「接口清单」）")
		hits = hits[:maxDownloadPerVideo]
	}

	// 把最终要下载的候选打出来：名字、语言、格式、番号、接口给的时长
	for i, h := range hits {
		s.log.Infoln(s.GetSupplierName(), fmt.Sprintf("候选[%d]", i+1), h.item.Name,
			"| 语言", language.Lang2ChineseString(h.lang),
			"|", strings.TrimPrefix(h.item.Ext, "."),
			"| 番号", orNone(h.code),
			"| 时长", formatDuration(h.item.Duration),
			"| 时长差", video_duration.Delta(videoMs, h.item.Duration), "| URL", h.item.Url)
	}

	videoFileName := filepath.Base(filePath)
	out := make([]supplier.SubInfo, 0, len(hits))
	for i, h := range hits {
		subInfo, err := s.fileDownloader.Get(s.GetSupplierName(), int64(i), videoFileName,
			h.item.Url, h.item.Score, 0, h.item.Cid)
		if err != nil {
			s.log.Errorln(s.GetSupplierName(), "下载候选失败", h.item.Name, err)
			continue
		}
		// 候选名必须保留接口返回的字幕文件名，否则几份字幕全都叫视频名，人工挑选时没法区分
		if h.item.Name != "" {
			subInfo.Name = h.item.Name
		}
		out = append(out, *subInfo)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%s downloaded nothing for %s", s.GetSupplierName(), strings.Join(keywords, " / "))
	}
	return out, nil
}

func orNone(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// formatDuration 接口给的是毫秒
func formatDuration(ms int64) string {
	if ms <= 0 {
		return "-"
	}
	total := ms / 1000
	return fmt.Sprintf("%d:%02d:%02d", total/3600, (total%3600)/60, total%60)
}

// candidate 一条候选字幕，带上从文件名里提取的番号
type candidate struct {
	item  xunlei_oracle.Item
	lang  types_language.MyLanguage
	code  string
	durMs int64 // 接口给出的「这份字幕对应的影片时长」，0 表示未知
}

// splitByCode 只保留番号与视频一致的候选。
//
// 规则（宁可不下，也不下错）：
//   - 番号一致 → 保留
//   - 认不出番号 → 只有在这一批里没有一条一致的，才退而使用（记在返回值里）
//   - 番号不一致 → 一律丢弃
//
// 返回值 kept 是要继续用的候选，dropped 是被丢弃的条数。
func splitByCode(videoCode string, cands []candidate) (kept []candidate, dropped int) {
	if videoCode == "" {
		return cands, 0
	}
	matched := make([]candidate, 0, len(cands))
	unknown := make([]candidate, 0, len(cands))
	for _, c := range cands {
		switch {
		case c.code == "":
			unknown = append(unknown, c)
		case sub_keyword.CodeEqual(c.code, videoCode):
			matched = append(matched, c)
		}
	}
	if len(matched) > 0 {
		return matched, len(cands) - len(matched)
	}
	// 一条都对不上时，只能用认不出番号的（很多字幕组不起番号名）
	return unknown, len(cands) - len(unknown)
}

// durDistance 用于排序：时长相差的绝对值，未知时排最后（返回最大值）
func durDistance(subMs, videoMs int64) int64 {
	if subMs <= 0 || videoMs <= 0 {
		return 1 << 62
	}
	if d := subMs - videoMs; d < 0 {
		return -d
	} else {
		return d
	}
}

// filterChinese 只保留中文候选，没有中文时返回空（调用方据此决定是否回退）
func filterChinese(cands []candidate) []candidate {
	out := make([]candidate, 0, len(cands))
	for _, c := range cands {
		if language.HasChineseLang(c.lang) {
			out = append(out, c)
		}
	}
	return out
}
