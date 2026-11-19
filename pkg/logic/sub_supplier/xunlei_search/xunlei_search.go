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
	"github.com/ChineseSubFinder/ChineseSubFinder/pkg/xunlei_oracle"
	"github.com/sirupsen/logrus"
)

const (
	// 每个关键词最多取几条候选
	perKeywordTopN = 4
	// 一个视频最多下载几份候选：时长/语言排序需要多个候选才有意义，但每份都要花一次请求配额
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

	type hit struct {
		item xunlei_oracle.Item
		lang types_language.MyLanguage
	}
	hits := make([]hit, 0, perKeywordTopN*len(keywords))
	seen := make(map[string]bool)

	for _, keyword := range keywords {
		items, err := xunlei_oracle.Search(keyword)
		if err != nil {
			s.log.Warningln(s.GetSupplierName(), "search", keyword, err)
			continue
		}
		s.log.Infoln(s.GetSupplierName(), "search by name:", keyword, "->", len(items), "results")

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
			hits = append(hits, hit{item: item, lang: tmpLang})
			taken++
			if taken >= perKeywordTopN {
				break
			}
		}
	}

	if len(hits) == 0 {
		return nil, nil
	}

	// 中文优先，其次按接口自己的打分
	sort.SliceStable(hits, func(i, j int) bool {
		ci, cj := language.HasChineseLang(hits[i].lang), language.HasChineseLang(hits[j].lang)
		if ci != cj {
			return ci
		}
		return hits[i].item.Score > hits[j].item.Score
	})
	if len(hits) > maxDownloadPerVideo {
		hits = hits[:maxDownloadPerVideo]
	}

	videoFileName := filepath.Base(filePath)
	out := make([]supplier.SubInfo, 0, len(hits))
	for i, h := range hits {
		subInfo, err := s.fileDownloader.Get(s.GetSupplierName(), int64(i), videoFileName,
			h.item.Url, h.item.Score, 0, h.item.Cid)
		if err != nil {
			s.log.Errorln(s.GetSupplierName(), "download", h.item.Name, err)
			continue
		}
		out = append(out, *subInfo)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%s downloaded nothing for %s", s.GetSupplierName(), strings.Join(keywords, " / "))
	}
	return out, nil
}
