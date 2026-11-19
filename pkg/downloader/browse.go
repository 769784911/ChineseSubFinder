package downloader

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ChineseSubFinder/ChineseSubFinder/pkg"
	"github.com/ChineseSubFinder/ChineseSubFinder/pkg/decode"
	"github.com/ChineseSubFinder/ChineseSubFinder/pkg/language"
	"github.com/ChineseSubFinder/ChineseSubFinder/pkg/sub_keyword"
	"github.com/ChineseSubFinder/ChineseSubFinder/pkg/types"
	"github.com/ChineseSubFinder/ChineseSubFinder/pkg/types/common"
	"github.com/ChineseSubFinder/ChineseSubFinder/pkg/video_duration"
	"github.com/ChineseSubFinder/ChineseSubFinder/pkg/xunlei_oracle"
)

// 字幕「接口清单」：只搜不下，把搜索接口返回的**全部**结果列给用户自己挑，挑完再单独下载。
//
// 和自动下载、以及「程序搜索」的区别（刻意做成两条互不干扰的路）：
//   - 不进入下载队列，不占用下载器的全局锁，不影响正在跑的扫描/下载
//   - 不经过字幕源的每日次数统计和下载缓存，不会顶掉自动流程的配额
//   - 不做番号/时长过滤，原始结果全给出来，是否合适由人来判断
//   - 下载到自己的临时目录（browse_dl），不碰 manual_search 和 cache/tmp

// browseDir 接口清单下载的临时目录，和自动流程的 cache/tmp 是兄弟目录，不会被清理
func browseDir() (string, error) {
	tmp, err := pkg.GetRootTmpFolder()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(tmp), "browse_dl"), nil
}

// videoLocks 同一个视频只允许一个保存动作，避免和自动下载同时写盘
var (
	videoLocksMu sync.Mutex
	videoLocks   = map[string]*sync.Mutex{}
)

func lockVideo(path string) func() {
	videoLocksMu.Lock()
	mu := videoLocks[path]
	if mu == nil {
		mu = &sync.Mutex{}
		videoLocks[path] = mu
	}
	videoLocksMu.Unlock()
	mu.Lock()
	return mu.Unlock
}

// BrowseCandidate 搜索接口返回的一条字幕（未下载）。
// 前几个字段是接口原样返回的，不改写、不重命名，界面上直接展示。
type BrowseCandidate struct {
	Name       string   `json:"name"`        // 字幕文件本身的文件名
	SimpleName string   `json:"simple_name"` // 接口给的简体名
	Ext        string   `json:"ext"`         // 字幕类型：srt / ass
	Duration   int64    `json:"duration"`    // 接口给的时长（毫秒）
	DurationT  string   `json:"duration_t"`  // 上面那个时长换算成 时:分:秒
	Languages  []string `json:"languages"`   // 接口给的语言（原值）
	Score      int64    `json:"score"`       // 接口自己的打分
	URL        string   `json:"url"`

	// 下面是算出来的辅助信息，只用于排序和标注
	Site      string `json:"site"`
	Language  string `json:"language"`   // 语言归一成中文（简体/简英/...）
	IsChinese bool   `json:"is_chinese"` //
	Code      string `json:"code"`       // 从文件名里提取的番号
	// CodeState: match=与视频番号一致 / mismatch=不一致 / unknown=认不出 / novideo=视频没有番号
	CodeState  string `json:"code_state"`
	DeltaMs    int64  `json:"delta_ms"`
	HasDelta   bool   `json:"has_delta"`
	VideoMs    int64  `json:"video_ms"`
	VideoCode  string `json:"video_code"`
	KeywordHit string `json:"keyword_hit"`
}

// BrowseSubtitles 只调用搜索接口，返回全部结果（去重、排序），不下载任何东西。
// keyword 为空时按视频文件名自动生成关键词（番号 / 标题+年份）。
func (d *Downloader) BrowseSubtitles(videoType common.VideoType, videoFPath, keyword string) ([]BrowseCandidate, []string, error) {
	if pkg.IsFile(videoFPath) == false {
		return nil, nil, fmt.Errorf("视频不存在: %s", videoFPath)
	}

	videoCode := sub_keyword.Code(filepath.Base(videoFPath))
	videoMs := video_duration.Of(videoFPath)

	keywords := make([]string, 0, 3)
	if strings.TrimSpace(keyword) != "" {
		keywords = append(keywords, strings.TrimSpace(keyword))
	} else {
		if videoType == common.Movie {
			if nfo, err := decode.GetVideoNfoInfo4Movie(videoFPath); err == nil {
				keywords = sub_keyword.ForMovie(videoFPath, nfo)
			} else {
				keywords = sub_keyword.ForMovie(videoFPath, types.VideoNfoInfo{})
			}
		} else {
			nfo, err := decode.GetVideoNfoInfo4OneSeriesEpisode(videoFPath)
			if err != nil {
				return nil, nil, fmt.Errorf("读取这一集的 nfo 信息失败: %v", err)
			}
			keywords = sub_keyword.ForEpisode(videoFPath, nfo, nfo.Season, nfo.Episode)
		}
	}
	if len(keywords) == 0 {
		return nil, nil, errors.New("没有可用的搜索关键词")
	}

	out := make([]BrowseCandidate, 0, 32)
	seen := make(map[string]bool)
	for _, kw := range keywords {
		items, err := xunlei_oracle.Search(kw)
		if err != nil {
			d.log.Warningln("BrowseSubtitles search", kw, err)
			continue
		}
		for _, item := range items {
			// 只去掉完全相同的地址（接口偶尔会把同一条返回两次）；
			// 同名不同 cid 的副本、各种语言版本一律保留，全部列出来由人挑。
			if item.Url == "" {
				continue
			}
			if seen[item.Url] {
				continue
			}
			seen[item.Url] = true

			itemLang := language.LangConverter4Sub_Supplier(item.LangString())
			c := BrowseCandidate{
				Name:       item.Name,
				SimpleName: item.SimpleName,
				Ext:        strings.TrimPrefix(strings.ToLower(item.Ext), "."),
				Duration:   item.Duration,
				DurationT:  video_duration.Short(item.Duration),
				Languages:  item.Languages,
				Score:      item.Score,
				URL:        item.Url,

				Site:       common.SubSiteXunLeiSearch,
				Language:   language.Lang2ChineseString(itemLang),
				IsChinese:  language.HasChineseLang(itemLang),
				Code:       sub_keyword.Code(item.Name),
				VideoMs:    videoMs,
				VideoCode:  videoCode,
				KeywordHit: kw,
			}
			if videoMs > 0 && item.Duration > 0 {
				c.HasDelta = true
				c.DeltaMs = item.Duration - videoMs
			}
			switch {
			case videoCode == "":
				c.CodeState = "novideo"
			case c.Code == "":
				c.CodeState = "unknown"
			case sub_keyword.CodeEqual(c.Code, videoCode):
				c.CodeState = "match"
			default:
				c.CodeState = "mismatch"
			}
			out = append(out, c)
		}
	}

	// 排序：番号一致 → 时长接近 → 中文 → 名字
	rank := func(s string) int {
		switch s {
		case "match":
			return 0
		case "unknown", "novideo":
			return 1
		default:
			return 2
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		ri, rj := rank(out[i].CodeState), rank(out[j].CodeState)
		if ri != rj {
			return ri < rj
		}
		if out[i].HasDelta != out[j].HasDelta {
			return out[i].HasDelta
		}
		if out[i].HasDelta && out[j].HasDelta {
			if abs64(out[i].DeltaMs) != abs64(out[j].DeltaMs) {
				return abs64(out[i].DeltaMs) < abs64(out[j].DeltaMs)
			}
		}
		if out[i].IsChinese != out[j].IsChinese {
			return out[i].IsChinese
		}
		return out[i].Name < out[j].Name
	})

	d.log.Infof("BrowseSubtitles %s | 关键词 %v | 返回 %d 条", filepath.Base(videoFPath), keywords, len(out))
	return out, keywords, nil
}

// DownloadBrowsed 下载用户挑中的那条字幕，解析后写到视频旁边。
// lock=true 时把视频标记为「字幕已满意」，自动下载以后不再碰它。
func (d *Downloader) DownloadBrowsed(videoType common.VideoType, videoFPath string, cand BrowseCandidate, lock bool) error {
	if pkg.IsFile(videoFPath) == false {
		return fmt.Errorf("视频不存在: %s", videoFPath)
	}
	if strings.TrimSpace(cand.URL) == "" {
		return errors.New("字幕地址为空")
	}

	dir, err := browseDir()
	if err != nil {
		return err
	}
	workDir := filepath.Join(dir, fmt.Sprintf("%d", time.Now().UnixNano()))
	if err = os.MkdirAll(workDir, os.ModePerm); err != nil {
		return err
	}
	defer func() {
		_ = os.RemoveAll(workDir)
	}()

	data, fileName, err := pkg.DownFile(d.log, cand.URL)
	if err != nil {
		return fmt.Errorf("下载失败: %v", err)
	}
	if len(data) == 0 {
		return errors.New("下载到的字幕是空的")
	}
	if fileName == "" {
		fileName = cand.Name
	}
	if fileName == "" {
		fileName = "sub." + cand.Ext
	}
	site := cand.Site
	if site == "" {
		site = common.SubSiteXunLeiSearch
	}
	// 文件名带上「[站点]_序号_」前缀：解析器会从这里读回来源，
	// 这样任务历史里能看出这条字幕是哪来的，和自动下载的记录格式一致
	subPath := filepath.Join(workDir, fmt.Sprintf("[%s]_0_%s", site, filepath.Base(fileName)))
	if err = pkg.WriteFile(subPath, data); err != nil {
		return err
	}

	unlock := lockVideo(videoFPath)
	defer unlock()

	d.log.Infof("手动下载字幕 %s | %s | %d 字节", filepath.Base(videoFPath), cand.Name, len(data))
	if err = d.SaveCandidate(videoType, videoFPath, subPath, lock); err != nil {
		return err
	}
	return nil
}

