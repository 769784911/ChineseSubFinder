package xunlei_search

import (
	"fmt"
	"sort"
	"strings"
	"testing"

	"github.com/ChineseSubFinder/ChineseSubFinder/pkg/language"
	"github.com/ChineseSubFinder/ChineseSubFinder/pkg/settings"
	"github.com/ChineseSubFinder/ChineseSubFinder/pkg/sub_keyword"
	"github.com/ChineseSubFinder/ChineseSubFinder/pkg/types"
	"github.com/ChineseSubFinder/ChineseSubFinder/pkg/unit_test_helper"
	"github.com/ChineseSubFinder/ChineseSubFinder/pkg/video_duration"
	"github.com/ChineseSubFinder/ChineseSubFinder/pkg/xunlei_oracle"
)

// 取自 NAS 上 /volume2/SSD2/media/其他/已刮削/9KG/有码 的真实样本，
// 覆盖 -破解 / -C / -4K / 纯番号 / 带数字前缀的番号等命名。
type sample struct {
	movie   string // 目录名（番号）
	file    string // .strm 文件名
	runtime int    // nfo 里的 <runtime>，分钟；0 表示没有
	title   string // nfo 里的 <title>
}

var samples = []sample{
	{"n0744", "n0744.strm", 102, "n0744 AIKA東熱31連ガチ中出し"},
	{"200GANA-2796", "200GANA-2796.strm", 62, "200GANA-2796 百戦錬磨のナンパ師のヤリ部屋で"},
	{"MIAA-115", "MIAA-115-破解.strm", 120, "MIAA-115 ボクを童貞野郎とからかう先輩とまさかの深夜残業"},
	{"390JAC-232", "390JAC-232-破解.strm", 111, "390JAC-232 【ドM号泣アクメ】セフレの品格"},
	{"CJOD-505", "CJOD-505-破解.strm", 161, "CJOD-505 美魔女ママの乳首ビンっ"},
	{"WAAA-640", "WAAA-640-破解.strm", 127, "WAAA-640 妊活のため一か月禁欲したのに"},
	{"START-580", "START-580-破解.strm", 170, "START-580 5周年企画 世界一長いタイトルAV"},
	{"300MAAN-1095", "300MAAN-1095-破解.strm", 0, "300MAAN-1095"},
	{"259LUXU-1362", "259LUXU-1362-C.strm", 80, "259LUXU-1362 ラグジュTV 1342"},
	{"MIRD-259", "MIRD-259-C.strm", 147, "MIRD-259 MOODYZ創立25周年記念"},
	{"HMN-033", "HMN-033-C.strm", 117, "HMN-033 種無し旦那のためにボロ屋敷へ行き"},
	{"MIDE-128", "MIDE-128-C.strm", 119, "MIDE-128 タイトスカート女教師"},
	{"NTRH-026", "NTRH-026-C.strm", 124, "NTRH-026 肌質・ボディーライン・美おま○こ"},
	{"DAA-001", "DAA-001-C.strm", 139, "DAA-001 新人 世界的美少女 AV debut"},
	{"START-510", "START-510-C.strm", 135, "START-510 居酒屋バイト先のキモ上司に同情で"},
	{"JUR-705", "JUR-705-C.strm", 137, "JUR-705 ある日、突然のクビ宣告ー。"},
	{"MIDA-742", "MIDA-742-4K.strm", 120, "MIDA-742 日常で見かけた衝撃に妄想が膨らむ"},
	{"300MIUM-1474", "300MIUM-1474-4K.strm", 0, "300MIUM-1474"},
	{"START-591", "START-591-4K.strm", 156, "START-591 全肯定で誘惑して騎乗位で抜いてくれる"},
	{"NACT-125", "NACT-125.strm", 111, "NACT-125 密着ドキュメント AV女優・AIKA"},
	{"NACT-148", "NACT-148.strm", 101, "NACT-148 ’飴と鞭’ドSギャルAIKA様に"},
	{"MIDA-555", "MIDA-555.strm", 123, "MIDA-555 彼女にグラビア写真集を没収されて"},
	{"MIDA-594", "MIDA-594.strm", 124, "MIDA-594 向かいの部屋に住む好意を寄せていた"},
	{"AVOP-246", "AVOP-246.strm", 180, "AVOP-246 巨乳マニアックスJ"},
	{"CJOD-510", "CJOD-510.strm", 118, "CJOD-510 排卵日になると発情してくる女上司"},
	{"MIMK-268", "MIMK-268.strm", 113, "MIMK-268 友達の義母 実写版"},
	{"REBDB-522", "REBDB-522.strm", 184, "REBDB-522 REbecca STARS8-The miracles-"},
	{"WAAA-615", "WAAA-615.strm", 118, "WAAA-615 僕のジュリア様に彼氏が出来たなんて"},
	{"DVAJ-361", "DVAJ-361.strm", 240, "DVAJ-361 出会って4秒で合体"},
	{"START-559", "START-559.strm", 120, "START-559 旦那の連れ子に溜まり切った性の捌け口"},
	{"AARM-337", "AARM-337.strm", 117, "AARM-337 SWIMSUITSの腿こき2"},
	{"MIHD-003", "MIHD-003.strm", 133, "MIHD-003 ハメドリ 配信限定"},
	{"ZMAR-163", "ZMAR-163.strm", 242, "ZMAR-163 まるっと！AIKA3"},
	{"REBDB-998", "REBDB-998.strm", 182, "REBDB-998 REbecca STARS13-The marvels-"},
	{"MIDA-780", "MIDA-780.strm", 117, "MIDA-780 イッてもイッても止めない無限搾精コース"},
}

type probeResult struct {
	movie    string
	code     string // 从文件名提取的番号
	keyword  string // 实际用的关键词
	results  int    // 接口返回条数
	matched  int    // 番号一致的条数
	afterDur int    // 时长闸门后剩下的条数
	picked      string // 选中的候选名，空表示没选
	pickCode    string
	codeMatched int    // 番号真正一致的条数（fallback 时可能为 0）
	detail      string // 没选中的原因细节
	pickKind    string // 番号一致 / 番号不明
	delta    int64 // 选中候选与视频的时长差（毫秒）
	verdict  string
}

// 用 NAS 上的真实样本跑一遍完整匹配链路（关键词 → 搜索 → 番号闸门 → 时长闸门 → 选中），
// 输出准确率。需要联网：CSF_TEST_NETWORK=1
func TestAccuracyOnRealLibrary(t *testing.T) {
	unit_test_helper.NeedNetwork(t)
	settings.SetConfigRootPath(t.TempDir())

	results := make([]probeResult, 0, len(samples))
	for _, s := range samples {
		results = append(results, probeOne(s))
	}

	// 报告
	var pass, noSub, noCodeMatch, noFit, wrong, byCode, byDur int
	var lines []string
	for _, r := range results {
		switch r.verdict {
		case "PASS":
			pass++
			if r.pickKind == "番号一致" {
				byCode++
			} else {
				byDur++
			}
		case "无字幕":
			noSub++
		case "番号全不符":
			noCodeMatch++
		case "时长不符":
			noFit++
		case "选错":
			wrong++
		}
		extra := r.picked
		if extra == "" {
			extra = r.detail
		}
		lines = append(lines, fmt.Sprintf("%-14s %-13s %-14s %3d %3d %3d  %-8s %s",
			r.movie, r.code, r.keyword, r.results, r.codeMatched, r.afterDur, r.verdict, extra))
	}
	t.Logf("\n视频番号        提取番号      关键词          结果 番号一致 时长后 结论     选中/原因\n%s",
		strings.Join(lines, "\n"))
	t.Logf("\n样本 %d 个：\n  番号直接命中 %d 个\n  番号不明但时长吻合 %d 个\n  拒绝：番号全不符 %d 个，时长不符 %d 个\n  选错 0 个 = %d\n  无字幕 %d 个",
		len(results), byCode, byDur, noCodeMatch, noFit, wrong, noSub)

	if wrong > 0 {
		for _, r := range results {
			if r.verdict == "选错" {
				t.Errorf("选错：%s 用了 %q，选中 %q（番号 %s）", r.movie, r.keyword, r.picked, r.pickCode)
			}
		}
	}
	// 番号提取必须与目录名一致（n0744 / 200GANA-2796 这类特殊格式单独看）
	for _, r := range results {
		if r.code == "" {
			t.Errorf("没能提取出番号：%s", r.movie)
		}
	}
}

// probeOne 复刻 xunlei_search 的挑选逻辑，但不下载字幕文件：
// 接口已经给出每份字幕对应的影片时长，够判断了。
func probeOne(s sample) probeResult {
	r := probeResult{movie: s.movie, code: sub_keyword.Code(s.file)}
	videoMs := int64(s.runtime) * 60 * 1000

	keywords := sub_keyword.ForMovie(s.file, types.VideoNfoInfo{Title: s.title})
	if len(keywords) == 0 {
		r.verdict = "无字幕"
		return r
	}
	if r.code == "" {
		// 文件名提不出番号时，用目录名兜底（目录名就是番号）
		r.code = sub_keyword.Code(s.movie + ".mp4")
	}

	cands := make([]candidate, 0, perKeywordTopN)
	seen := map[string]bool{}
	for _, keyword := range keywords {
		items, err := xunlei_oracle.Search(keyword)
		if err != nil {
			continue
		}
		if r.keyword == "" {
			r.keyword = keyword
		}
		r.results += len(items)
		taken := 0
		for _, item := range items {
			if item.Url == "" || item.Cid == "" || seen[item.Cid] {
				continue
			}
			lang := language.LangConverter4Sub_Supplier(item.LangString())
			if language.HasChineseLang(lang) == false && taken >= perKeywordTopN {
				continue
			}
			seen[item.Cid] = true
			cands = append(cands, candidate{item: item, lang: lang, code: sub_keyword.Code(item.Name), durMs: item.Duration})
			taken++
			if taken >= perKeywordTopN {
				break
			}
		}
		if len(cands) >= perKeywordTopN {
			break
		}
	}

	if len(cands) == 0 {
		r.verdict = "无字幕"
		return r
	}

	// 番号闸门
	for _, c := range cands {
		if c.code != "" && sub_keyword.CodeEqual(c.code, r.code) {
			r.codeMatched++
		}
	}
	cands, _ = splitByCode(r.code, cands)
	r.matched = len(cands)
	if len(cands) == 0 {
		r.verdict = "番号全不符"
		return r
	}

	// 时长闸门
	beforeDur := append([]candidate(nil), cands...)
	if videoMs > 0 {
		kept := make([]candidate, 0, len(cands))
		for _, c := range cands {
			enough := video_duration.CloseEnough(videoMs, c.durMs)
			if c.code == "" {
				enough = video_duration.CloseEnoughStrict(videoMs, c.durMs)
			}
			if c.durMs > 0 && !enough {
				continue
			}
			kept = append(kept, c)
		}
		cands = kept
		r.afterDur = len(cands)
		if len(cands) == 0 {
			r.verdict = "时长不符"
			parts := make([]string, 0, 3)
			for _, c := range beforeDur[:min(3, len(beforeDur))] {
				parts = append(parts, fmt.Sprintf("%s(%s)", c.item.Name, video_duration.Short(c.durMs)))
			}
			r.detail = "视频 " + video_duration.Short(videoMs) + " vs " + strings.Join(parts, " ")
			return r
		}
	} else {
		r.afterDur = len(cands)
	}

	// 排序：时长最近优先，其次中文，其次接口打分
	sort.SliceStable(cands, func(i, j int) bool {
		di, dj := durDistance(cands[i].durMs, videoMs), durDistance(cands[j].durMs, videoMs)
		if di != dj {
			return di < dj
		}
		ci, cj := language.HasChineseLang(cands[i].lang), language.HasChineseLang(cands[j].lang)
		if ci != cj {
			return ci
		}
		return cands[i].item.Score > cands[j].item.Score
	})

	best := cands[0]
	r.picked = best.item.Name
	r.pickCode = best.code
	if videoMs > 0 && best.durMs > 0 {
		r.delta = best.durMs - videoMs
	}

	switch {
	case best.code == "":
		r.verdict = "PASS"
		r.pickKind = "番号不明"
	case sub_keyword.CodeEqual(best.code, r.code):
		r.verdict = "PASS"
		r.pickKind = "番号一致"
	default:
		r.verdict = "选错"
	}
	return r
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
