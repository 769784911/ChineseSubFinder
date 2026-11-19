package mark_system

import (
	"path/filepath"
	"regexp"
	"strings"

	language2 "github.com/ChineseSubFinder/ChineseSubFinder/pkg/language"
	"github.com/ChineseSubFinder/ChineseSubFinder/pkg/settings"
	"github.com/ChineseSubFinder/ChineseSubFinder/pkg/types/common"
	"github.com/ChineseSubFinder/ChineseSubFinder/pkg/types/language"
	"github.com/ChineseSubFinder/ChineseSubFinder/pkg/types/subparser"
	"github.com/sirupsen/logrus"
	"github.com/ChineseSubFinder/ChineseSubFinder/pkg/video_duration"
)

// Subtitles are compared in this order, each step only breaking ties of the one before:
//  1. duration: how close the subtitle's last line is to the video's length. This is the only
//     signal that works without a file hash (strm 媒体库、网盘挂载), and the only one that
//     rejects a subtitle for a different cut/film. Skipped when either side is unknown.
//  2. release match: how many release tags (group, web source, source type, resolution)
//     the subtitle name shares with the video name; a matching release is what keeps the
//     timing in sync. Skipped when the setting is off or the video name has no tags.
//  3. language: the preferred one of bilingual / simplified / traditional.
//  4. format: the "字幕格式下载优先级" setting (srt or ass), if set.
//  5. site: position in the configured site order.
// Non-Chinese subtitles are never picked.

type rankKey [5]int

func (a rankKey) better(b rankKey) bool {
	for i := range a {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return false
}

// pickBest returns the highest-ranked Chinese subtitle, or nil.
//
// 两个硬性排除，避免「随便挑一个」：
//  1. 非中文（一直如此）
//  2. 时长明显对不上（视频和字幕都能读出时长、且相差超过 8%）—— 多半是另一部片子/另一个剪辑
//
// 选中和排除都打日志：关键字、候选明细在下载阶段已经打过，这里负责说清楚「最后选了哪个、为什么」。
func pickBest(infos []subparser.FileInfo, videoPath string, subTypePriority int, prio *settings.SubPriority, videoMs int64, log *logrus.Logger) *subparser.FileInfo {
	videoTags := releaseTags(filepath.Base(videoPath))
	useDuration := prio.DurationMatch == nil || *prio.DurationMatch
	var best *subparser.FileInfo
	var bestKey rankKey
	var rejectedByDuration int
	for i := range infos {
		lt := langTier(infos[i].Lang, prio.Language)
		if lt == 0 {
			if log != nil {
				log.Debugln("候选跳过（非中文）:", filepath.Base(infos[i].FileFullPath))
			}
			continue
		}
		subMs := video_duration.OfSubtitle(infos[i])
		durTier := durTierUnknown
		if useDuration {
			durTier = durationTier(videoMs, subMs)
			if videoMs > 0 && subMs > 0 && durTier == durTierMismatch {
				rejectedByDuration++
				if log != nil {
					log.Infoln("候选跳过（时长不符）:", filepath.Base(infos[i].FileFullPath),
						"| 字幕", video_duration.Short(subMs), "| 视频", video_duration.Short(videoMs))
				}
				continue
			}
		}
		key := rankKey{durTier, 0, lt, formatScore(infos[i].Ext, subTypePriority), siteScore(infos[i].FromWhereSite, prio.SiteOrder)}
		if prio.MatchRelease == nil || *prio.MatchRelease {
			key[1] = releaseScore(videoTags, releaseTags(filepath.Base(infos[i].FileFullPath)))
		}
		if log != nil {
			log.Debugln("候选打分:", filepath.Base(infos[i].FileFullPath),
				"| 时长档", durTier, "| 发布组匹配", key[1], "| 语言档", lt,
				"| 格式", key[3], "| 站点", key[4], "| 时长差", video_duration.Delta(videoMs, subMs))
		}
		if best == nil || key.better(bestKey) {
			best, bestKey = &infos[i], key
		}
	}
	if best == nil {
		if log != nil && rejectedByDuration > 0 {
			log.Warningln("没有可用的中文字幕：", len(infos), "个候选里有", rejectedByDuration, "个时长不符，其余不是中文")
		}
		return nil
	}
	if log != nil {
		log.Infoln("最终选择:", filepath.Base(best.FileFullPath),
			"| 站点", best.FromWhereSite,
			"| 语言", language2.Lang2ChineseString(best.Lang),
			"| 时长差", video_duration.Delta(videoMs, video_duration.OfSubtitle(*best)),
			"| 打分", bestKey)
	}
	return best
}

// Duration tiers. Unknown on either side is neutral (3) rather than bad, so a library
// without nfo/runtime still falls back to the release/language rules as before.
const (
	durTierMismatch = 1
	durTierFar      = 2
	durTierNear     = 3
	durTierUnknown  = 3 // 时长未知时按「差不多」处理，不让它吃亏
	durTierClose    = 4
	durTierExact    = 5
)

// durationTier scores how well a subtitle length matches the video length.
//
//	<= 3s   exact   (同一版源，字幕末尾通常差几帧到几秒)
//	<= 0.5% close
//	<= 2%   near
//	<= 8%   far
//	>  8%   mismatch (多半是另一部片子/另一个剪辑)
func durationTier(videoMs, subMs int64) int {
	if videoMs <= 0 || subMs <= 0 {
		return durTierUnknown
	}
	diff := videoMs - subMs
	if diff < 0 {
		diff = -diff
	}
	if diff <= 3000 {
		return durTierExact
	}
	pct := float64(diff) / float64(videoMs)
	switch {
	case pct <= 0.005:
		return durTierClose
	case pct <= 0.02:
		return durTierNear
	case pct <= 0.08:
		return durTierFar
	}
	return durTierMismatch
}

// langTier: 4 = preferred ... 1 = least preferred Chinese, 0 = no Chinese.
func langTier(l language.MyLanguage, pref string) int {
	simple, trad, bilingual := false, false, false
	switch l {
	case language.ChineseSimple:
		simple = true
	case language.ChineseTraditional:
		trad = true
	case language.ChineseSimpleEnglish, language.ChineseSimpleJapanese, language.ChineseSimpleKorean:
		simple, bilingual = true, true
	case language.ChineseTraditionalEnglish, language.ChineseTraditionalJapanese, language.ChineseTraditionalKorean:
		trad, bilingual = true, true
	default:
		return 0
	}
	switch pref {
	case settings.SubLangChs: // 简 > 简双语 > 繁 > 繁双语
		return pick(simple && !bilingual, simple, trad && !bilingual)
	case settings.SubLangCht: // 繁 > 繁双语 > 简 > 简双语
		return pick(trad && !bilingual, trad, simple && !bilingual)
	default: // 简双语 > 繁双语 > 简 > 繁
		return pick(simple && bilingual, trad && bilingual, simple)
	}
}

// pick maps the first true condition to 4, 3, 2; anything else Chinese is 1.
func pick(first, second, third bool) int {
	switch {
	case first:
		return 4
	case second:
		return 3
	case third:
		return 2
	}
	return 1
}

func formatScore(ext string, subTypePriority int) int {
	ext = strings.ToLower(ext)
	switch subTypePriority {
	case 1:
		if ext == common.SubExtSRT {
			return 1
		}
	case 2:
		if ext == common.SubExtASS || ext == common.SubExtSSA {
			return 1
		}
	}
	return 0
}

func siteScore(site string, order []string) int {
	for i, s := range order {
		if s == site {
			return len(order) - i
		}
	}
	return 0
}

var (
	tagSplit     = regexp.MustCompile(`[\s._\[\]()]+`)
	resolutions  = map[string]bool{"2160p": true, "1080p": true, "1080i": true, "720p": true, "576p": true, "480p": true}
	webSources   = map[string]bool{"dsnp": true, "amzn": true, "nf": true, "atvp": true, "hmax": true, "max": true, "hulu": true, "pcok": true, "itunes": true, "cr": true, "pmtp": true, "stan": true, "bcore": true}
	sourceTypes  = map[string]string{"web-dl": "webdl", "webdl": "webdl", "webrip": "webrip", "bluray": "bluray", "blu-ray": "bluray", "bdrip": "bdrip", "brrip": "bdrip", "remux": "remux", "hdtv": "hdtv", "dvdrip": "dvdrip", "uhd": "uhd"}
	groupPattern = regexp.MustCompile(`-([A-Za-z0-9]{2,})$`)
)

type tags struct {
	group   string
	set     map[string]int // tag -> weight
	present bool
}

// releaseTags pulls release group, web source, source type and resolution out of a
// scene-style name such as "Show.S01E01.1080p.DSNP.WEB-DL.DDP5.1.H.264-FLUX".
func releaseTags(name string) tags {
	base := strings.TrimSuffix(name, filepath.Ext(name))
	// subtitle names often end in a language tag: ".zh", ".chs&eng", ".en"
	for {
		ext := strings.ToLower(filepath.Ext(base))
		if ext == "" || len(ext) > 9 || strings.ContainsAny(ext, "0123456789") {
			break
		}
		if strings.Contains("|.zh|.chs|.cht|.en|.eng|.sc|.tc|.zh-en|.chs&eng|.cht&eng|.default|.forced|", "|"+ext+"|") {
			base = strings.TrimSuffix(base, filepath.Ext(base))
			continue
		}
		break
	}
	t := tags{set: map[string]int{}}
	// a release group has letters; "-2013" or "-1" is not one
	if m := groupPattern.FindStringSubmatch(base); m != nil && strings.ContainsAny(strings.ToLower(m[1]), "abcdefghijklmnopqrstuvwxyz") {
		t.group = strings.ToLower(m[1])
	}
	for _, tok := range tagSplit.Split(strings.ToLower(base), -1) {
		if resolutions[tok] {
			t.set[tok] = 1
		}
		if webSources[tok] {
			t.set[tok] = 2
		}
		if v, ok := sourceTypes[tok]; ok {
			t.set[v] = 2
		}
		// "web-dl" survives the split; "WEB-DL-FLUX" style tails do not, so check prefixes too
		for k, v := range sourceTypes {
			if strings.HasPrefix(tok, k+"-") {
				t.set[v] = 2
			}
		}
	}
	t.present = t.group != "" || len(t.set) > 0
	return t
}

// releaseScore weighs shared tags: release group 4, web source / source type 2, resolution 1.
func releaseScore(video, sub tags) int {
	if !video.present {
		return 0
	}
	score := 0
	if video.group != "" && video.group == sub.group {
		score += 4
	}
	for k, w := range video.set {
		if _, ok := sub.set[k]; ok {
			score += w
		}
	}
	return score
}
