package v1

import (
	"net/http"

	backend2 "github.com/ChineseSubFinder/ChineseSubFinder/pkg/types/backend"
	"github.com/gin-gonic/gin"
)

// ScanNowHandler 手动触发一轮「扫描 + 入队」，和定时任务走同一条链路
// （VideoScanAndRefreshHelper.Start → 扫描目录 → 过滤 → 写进下载队列）。
//
// 之前只能等 cron（默认 6 小时）或者重启容器（run_scan_at_start_up），
// 库页面那个「更新缓存」只刷新展示用的缓存，不会提交下载任务。
func (cb *ControllerBase) ScanNowHandler(c *gin.Context) {
	var err error
	defer func() {
		cb.ErrorProcess(c, "ScanNowHandler", err)
	}()

	req := backend2.ReqScanNow{}
	// 允许不带 body，默认按「补齐缺失」跑
	_ = c.ShouldBindJSON(&req)

	started := cb.cronHelper.ScanNow(req.Force)
	if started == false {
		c.JSON(http.StatusOK, backend2.ReplyScanNow{
			Status:  "already_running",
			Message: "已经有一轮扫描在进行中，等它跑完再试",
		})
		return
	}

	msg := "已开始扫描全库，只补缺失/过期的字幕，可以在「任务」页看队列"
	if req.Force {
		msg = "已开始全库强制扫描，会重新下载并覆盖已有字幕，只按本程序配置的目录扫描"
	}
	cb.log.Infoln("ScanNow by webui, force =", req.Force)
	c.JSON(http.StatusOK, backend2.ReplyScanNow{Status: "running", Message: msg})
}

// ScanStatusHandler 手动扫描的运行状态，前端轮询用
func (cb *ControllerBase) ScanStatusHandler(c *gin.Context) {
	var err error
	defer func() {
		cb.ErrorProcess(c, "ScanStatusHandler", err)
	}()

	running, forced := cb.cronHelper.ScanRunning()
	c.JSON(http.StatusOK, backend2.ReplyScanStatus{
		Running:  running,
		Forced:   forced,
		QueueLen: cb.cronHelper.DownloadQueue.Size(),
		LastErr:  cb.videoScanAndRefreshHelperErrMessage,
	})
}
