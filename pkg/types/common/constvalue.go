package common

import (
	"time"
)

const HTMLTimeOut = 1 * 60 * time.Second            // HttpClient 超时时间
const BrowserTimeOut = 6 * 60 * time.Second         // Browser 超时时间
const OneMovieProcessTimeOut = 5 * 60 * time.Second // 一部电影，最多的处理时间
const OneSeriesProcessTimeOut = 30 * 60             // 一部连续剧，最多的处理时间
const ScanPlayedSubTimeOut = 60 * 60                // 扫描已经播放的字幕进行缓存的时间
const DownloadSubsPerSite = 1                       // 默认，每个网站下载一个字幕，允许额外传参调整
const EmbyApiGetItemsLimitMin = 50
const EmbyApiGetItemsLimitMax = 1000000

const (
	SubSiteChineseSubFinder = "csf"
	SubSiteZiMuKu           = "zimuku"
	SubSiteSubHd            = "subhd"
	SubSiteShooter          = "shooter"
	SubSiteXunLei           = "xunlei"
	// SubSiteXunLeiSearch 迅雷影音的字幕搜索源（按名字搜，和上面的哈希源是两个源）
	SubSiteXunLeiSearch     = "xunlei_search"
	SubSiteAssrt            = "assrt"
	SubSiteA4K              = "a4k"
	SubSiteSubtitleBest     = "subtitle_best"
)

const (
	VideoExtMp4  = ".mp4"
	VideoExtMkv  = ".mkv"
	VideoExtRmvb = ".rmvb"
	VideoExtIso  = ".iso"
	VideoExtM2ts = ".m2ts"
	// PATCH(strm): .strm 播放列表文件（cloud-media-sync / onestrm 等生成的 Emby strm 库），
	// 默认纳入视频扩展名，这样目录扫描会把它当作一个待处理视频。
	VideoExtStrm = ".strm"
)

const (
	FileBDMV = "id.bdmv" // 蓝光文件，CERTIFICATE 这个中的
)

const (
	TimeFormatPoint2 = "15:04:05.00"
	TimeFormatPoint3 = "15:04:05,000"
	TimeFormatPoint4 = "15:04:05,0000"
)

const Ignore = ".ignore"

const (
	NotifyStringTellUserWait = "If you have a lot of videos, it may take a lot of time, just wait..."
)

const QueueName = "Queue"

const StaticFileName00 = "c31ViaG5Q.txt"

const OnceLogPrefix = "Once-"
