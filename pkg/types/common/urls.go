package common

const (
	SubXunLeiRootUrlDef  = "http://sub.xmp.sandai.net:8000/subxl/%s.json"
	SubShooterRootUrlDef = "https://www.shooter.cn/api/subapi.php"

	// 迅雷的按名字搜索接口（迅雷影音的「字幕搜索」）。和上面的 cid 哈希接口是两个不同的服务：
	// 哈希接口只有「别人上传过同一份文件」才有结果，覆盖率极低；这个名字接口才是真正可用的搜索。
	SubXunLeiSearchUrlDef = "https://api-shoulei-ssl.xunlei.com/oracle/subtitle?name=%s"

	SubZiMuKuRootUrlDef      = "https://zimuku.org"
	SubZiMuKuSearchFormatUrl = "/search?q=%s"

	SubSubHDRootUrlDef = "https://subhd.tv"
	SubSubHDSearchUrl  = "/search/%s"

	SubAssrtRootUrlDef = "https://api.assrt.net/v1"

	SubA4kRootUrlDef = "https://www.a4k.net"
	SubA4kSearchUrl  = "/search?keyword="

	SubSubtitleBestRootUrlDef                   = "https://api.subtitle.best/share-sub/v1"
	SubSubtitleBestSearchMovieUrl               = "/search-movie"
	SubSubtitleBestSearchTVEpsUrl               = "/search-tv-eps"
	SubSubtitleBestSearchTVSeasonPackageUrl     = "/search-tv-season-package"
	SubSubtitleBestSearchTVSeasonPackageByIDUrl = "/search-tv-season-package-id"
	SubSubtitleBestGetDlURLUrl                  = "/get-dl-url"
)
