package v1

import (
	"net/http"

	"github.com/ChineseSubFinder/ChineseSubFinder/pkg/downloader"
	"github.com/ChineseSubFinder/ChineseSubFinder/pkg/types/common"
	"github.com/gin-gonic/gin"
)

// 字幕「接口清单」：把搜索接口返回的全部结果列出来，由人挑一条再下载。
// 和自动下载完全隔离：不入队、不占下载器全局锁、不走字幕源的每日次数和下载缓存。

type reqSubBrowse struct {
	VideoFPath string `json:"video_f_path" binding:"required"`
	VideoType  int    `json:"video_type"` // 0 电影 1 连续剧
	Keyword    string `json:"keyword"`    // 可留空，留空则按文件名自动生成
}

type replySubBrowse struct {
	Candidates []downloader.BrowseCandidate `json:"candidates"`
	Keywords   []string                     `json:"keywords"`
	VideoCode  string                       `json:"video_code"`
	VideoMs    int64                        `json:"video_ms"`
}

// SubBrowseListHandler 只搜索，不下载
func (cb *ControllerBase) SubBrowseListHandler(c *gin.Context) {
	var err error
	defer func() {
		cb.ErrorProcess(c, "SubBrowseListHandler", err)
	}()

	req := reqSubBrowse{}
	if err = c.ShouldBindJSON(&req); err != nil {
		return
	}

	candidates, err := cb.cronHelper.Downloader.BrowseSubtitles(common.VideoType(req.VideoType), req.VideoFPath, req.Keyword)
	if err != nil {
		return
	}

	videoCode := ""
	videoMs := int64(0)
	if len(candidates) > 0 {
		videoCode = candidates[0].VideoCode
		videoMs = candidates[0].VideoMs
	}
	keywords := make([]string, 0, 1)
	if len(candidates) > 0 {
		keywords = append(keywords, candidates[0].KeywordHit)
	}

	c.JSON(http.StatusOK, replySubBrowse{
		Candidates: candidates,
		Keywords:   keywords,
		VideoCode:  videoCode,
		VideoMs:    videoMs,
	})
}

type reqSubBrowseDownload struct {
	VideoFPath string `json:"video_f_path" binding:"required"`
	VideoType  int    `json:"video_type"`
	Candidate  struct {
		Name string `json:"name"`
		URL  string `json:"url" binding:"required"`
		Ext  string `json:"ext"`
	} `json:"candidate" binding:"required"`
	Lock bool `json:"lock"` // 保存后锁定视频，自动下载不再改动
}

// SubBrowseDownloadHandler 下载用户挑中的那一条并保存到视频旁
func (cb *ControllerBase) SubBrowseDownloadHandler(c *gin.Context) {
	var err error
	defer func() {
		cb.ErrorProcess(c, "SubBrowseDownloadHandler", err)
	}()

	req := reqSubBrowseDownload{}
	if err = c.ShouldBindJSON(&req); err != nil {
		return
	}

	cand := downloader.BrowseCandidate{Name: req.Candidate.Name, URL: req.Candidate.URL,
		Ext: req.Candidate.Ext, Site: common.SubSiteXunLeiSearch}
	if err = cb.cronHelper.Downloader.DownloadBrowsed(common.VideoType(req.VideoType), req.VideoFPath, cand, req.Lock); err != nil {
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "ok"})
}
