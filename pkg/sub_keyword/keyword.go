// Package sub_keyword 把一个视频文件（或它的 nfo）翻译成若干个搜索关键词。
//
// 字幕站的搜索基本都是「按名字模糊匹配」，所以关键词的质量直接决定能不能搜到。
// 这里按优先级给出候选：
//  1. 番号（SONE-499、FC2-1150001 这类，命中率远高于文件名）
//  2. 标题 + 年份（纯中文标题单发命中率低，带上年份明显更好）
//  3. 清洗过的文件名（去掉分辨率、编码、音轨等发布组标签）
package sub_keyword

import (
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"github.com/ChineseSubFinder/ChineseSubFinder/pkg/types"
)

// 关键词数量上限：每多一个关键词就多一次搜索请求，三个足够覆盖。
const maxKeywords = 3

var (
	// SONE-499 / SONE499 / SIVR-063 / n0744 / 200GANA-2796 / 259LUXU-1362
	// 分组：1=原样番号文本 2=数字前缀（素人系列号）3=字母 4=数字
	codeRe = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])((\d{2,4})?([a-z]{1,6})[-_ ]?(\d{2,6}))(?:[^0-9]|$)`)

	// 这些「字母」不是番号前缀，而是分段/集数标记
	partWords = map[string]bool{"part": true, "pt": true, "cd": true, "disc": true, "ep": true, "vol": true}
	// FC2-1150001 / FC2-PPV-1150001 / FC2PPV1150001
	fc2Re = regexp.MustCompile(`(?i)\bfc2[-_ ]?(?:ppv[-_ ]?)?(\d{5,8})\b`)
	// 多 CD / 分段后缀：SIVR-063-CD1、ABP-123-C、xxx-part2
	partRe = regexp.MustCompile(`(?i)[-_ ]?(?:cd|disc|part|pt)[-_ ]?\d{1,2}$`)

	bracketRe = regexp.MustCompile(`[\[\(（【][^\]\)）】]*[\]\)）】]`)
	braceRe   = regexp.MustCompile(`\{[^}]*\}`)

	// 带数字的编码/音轨标签，先按模式整体去掉，避免被拆成 "H" + "265" 这种碎块
	stripRes = []*regexp.Regexp{
		regexp.MustCompile(`(?i)\b[xh]\.?26[45]\b`),
		regexp.MustCompile(`(?i)\b\d{3,4}[pi]\b`),
		regexp.MustCompile(`(?i)\b\d{1,2}bit\b`),
		regexp.MustCompile(`(?i)\b(ddp|dd|ac3|eac3|dts|truehd|atmos|flac|aac|opus)[\.\s]?\d(?:\.\d)?\b`),
		regexp.MustCompile(`(?i)\b\d+\.\d\b`), // 5.1 / 7.1
	}

	// 发布组/技术标签，出现在文件名里对搜索只有坏处
	noiseTokens = map[string]bool{
		"2160p": true, "1080p": true, "1080i": true, "720p": true, "480p": true, "4k": true, "8k": true,
		"hdr": true, "hdr10": true, "dolby": true, "vision": true, "dovi": true, "sdr": true, "dv": true,
		"h264": true, "h265": true, "hevc": true, "avc": true, "x264": true, "x265": true, "10bit": true, "8bit": true,
		"aac": true, "ac3": true, "eac3": true, "dts": true, "dts-hd": true, "truehd": true, "atmos": true,
		"flac": true, "ddp": true, "dd": true, "ddp5": true, "dd5": true, "5": true, "1": true, "2": true, "0": true,
		"web": true, "webdl": true, "web-dl": true, "webrip": true, "bluray": true, "blu-ray": true,
		"bdrip": true, "brrip": true, "remux": true, "hdtv": true, "dvdrip": true, "uhd": true,
		"hq": true, "repack": true, "proper": true, "extended": true, "complete": true, "internal": true,
		"chs": true, "cht": true, "zh": true, "eng": true, "jpn": true, "multi": true, "subs": true,
		// 流媒体来源缩写，出现在片名里只会干扰搜索
		"nf": true, "dl": true, "dsnp": true, "amzn": true, "atvp": true, "hmax": true, "max": true,
		"hulu": true, "pcok": true, "itunes": true, "cr": true, "stan": true, "ma": true,
	}
)

// 中日的「破解/流出/中文字幕」这类中文后缀，直接按字符串去掉
var codeSuffixWords = []string{"无码破解", "破解版", "破解", "流出", "无码", "中文字幕", "中字", "字幕"}

// Code 从名字里提取番号，返回归一化后的 "ABC-123"；没有则返回空串。
//
// SONE-499-LTX / [破解]SONE-499-C / SONE-499-4K-CD1 都会得到 SONE-499。
func Code(name string) string {
	base := strings.TrimSuffix(name, filepath.Ext(name))
	for _, w := range codeSuffixWords {
		base = strings.ReplaceAll(base, w, " ")
	}

	if m := fc2Re.FindStringSubmatch(base); m != nil {
		return "FC2-" + m[1]
	}
	// 去掉分段后缀，SIVR-063-CD1 的番号是 SIVR-063
	for {
		trimmed := partRe.ReplaceAllString(base, "")
		if trimmed == base {
			break
		}
		base = trimmed
	}
	// 一个文件名里可能有多处像番号的东西（hhd800.com@SONE-499 里的 HHD-800 就是站点前缀），
	// 真正的番号通常在后面，所以取最后一个合格的匹配。
	var found string
	for _, m := range codeRe.FindAllStringSubmatch(base, -1) {
		raw := strings.ToUpper(m[1])
		letters := strings.ToLower(m[3])
		digits := m[4]
		// 排除编码/分辨率这类伪番号：H265 / X264 / PART2 / CD1 ...
		if noiseTokens[letters+digits] || noiseTokens[letters] || partWords[letters] {
			continue
		}
		// 单字母前缀（n0744）至少要有 3 位数字，否则会把 S01E01 当成番号
		if len(letters) == 1 && len(digits) < 3 {
			continue
		}
		found = raw
	}
	return found
}

// Clean 去掉发布组标签，留下人能读的部分：分辨率、编码、音轨、语言标记、
// 方括号里的站点名。SxxExx 与年份保留，它们对搜索有帮助。
func Clean(name string) string {
	// 有番号时，最干净的搜索词就是番号本身：其余部分（-LTX、破解、4K、CD1）只会降低命中率
	if code := Code(name); code != "" {
		return code
	}
	base := strings.TrimSuffix(name, filepath.Ext(name))
	// 方括号里的东西基本都是站点名/字幕组；(2026) 里的年份要留下
	base = braceRe.ReplaceAllString(base, " ")
	base = bracketRe.ReplaceAllStringFunc(base, func(m string) string {
		inner := strings.Trim(m, "[]()（）【】 ")
		if isYear(inner) {
			return " " + inner + " "
		}
		return " "
	})
	// 先按模式干掉编码/音轨这类带数字的标签，剩下的才好按词过滤
	for _, re := range stripRes {
		base = re.ReplaceAllString(base, " ")
	}
	base = strings.NewReplacer(".", " ", "_", " ").Replace(base)

	kept := make([]string, 0, 16)
	for _, tok := range strings.Fields(base) {
		// 去掉标签以后常留下 " -FLUX" 这种前导连字符，组名本身要保留
		tok = strings.Trim(tok, "-")
		low := strings.ToLower(tok)
		if tok == "" || noiseTokens[low] || isPunct(tok) || isChannelNum(tok) {
			continue
		}
		kept = append(kept, tok)
	}
	return strings.Join(kept, " ")
}

// isYear 判断方括号里的是不是年份
func isYear(s string) bool {
	if len(s) != 4 {
		return false
	}
	if !strings.HasPrefix(s, "19") && !strings.HasPrefix(s, "20") {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func isPunct(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

// isChannelNum 1~2 位的纯数字基本是音轨声道（5.1 被拆出来的 5 / 1）或分段号，丢掉；
// 番号里的数字至少三位（SONE-499），年份四位，都要留。
func isChannelNum(s string) bool {
	if len(s) > 2 {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// ForMovie 电影的搜索关键词，按优先级排列并去重。
func ForMovie(videoFPath string, nfo types.VideoNfoInfo) []string {
	base := filepath.Base(videoFPath)
	out := make([]string, 0, maxKeywords)

	if code := Code(base); code != "" {
		out = append(out, code)
	}
	out = append(out, titlesWithYear(nfo)...)
	out = append(out, Clean(base))
	return dedup(out)
}

// ForEpisode 连续剧一集的搜索关键词，"剧名 SxxExx" 这种形式在各站命中率最高。
func ForEpisode(videoFPath string, nfo types.VideoNfoInfo, season, episode int) []string {
	base := filepath.Base(videoFPath)
	out := make([]string, 0, maxKeywords)

	if code := Code(base); code != "" {
		out = append(out, code)
	}
	clean := Clean(base)
	year := strings.TrimSpace(nfo.Year)
	if season > 0 && episode > 0 {
		sn := "S" + pad2(season) + "E" + pad2(episode)
		// 文件名清洗后通常自带 SxxExx，能直接用
		if clean != "" {
			out = append(out, clean)
		}
		for _, t := range []string{nfo.Title, nfo.OriginalTitle} {
			t = strings.TrimSpace(t)
			if t == "" {
				continue
			}
			if year != "" {
				out = append(out, t+" "+sn+" "+year)
			}
			out = append(out, t+" "+sn)
		}
	} else {
		out = append(out, titlesWithYear(nfo)...)
		out = append(out, clean)
	}
	return dedup(out)
}

func titlesWithYear(nfo types.VideoNfoInfo) []string {
	year := strings.TrimSpace(nfo.Year)
	out := make([]string, 0, 4)
	for _, t := range []string{nfo.Title, nfo.OriginalTitle} {
		t = strings.TrimSpace(t)
		if t == "" {
			continue
		}
		if year != "" {
			out = append(out, t+" "+year)
		}
		out = append(out, t)
	}
	return out
}

func pad2(n int) string {
	if n < 10 {
		return "0" + itoa(n)
	}
	return itoa(n)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

func dedup(in []string) []string {
	out := make([]string, 0, len(in))
	seen := make(map[string]bool, len(in))
	for _, s := range in {
		s = strings.Join(strings.Fields(s), " ")
		if s == "" || seen[strings.ToLower(s)] {
			continue
		}
		seen[strings.ToLower(s)] = true
		out = append(out, s)
		if len(out) >= maxKeywords {
			break
		}
	}
	return out
}

// CodeEqual 判断两个番号是不是同一部作品。
// 忽略大小写、分隔符和数字前导 0：SONE-499 / sone499 / SONE-0499 视为相同。
func CodeEqual(a, b string) bool {
	na, nb := normalizeCode(a), normalizeCode(b)
	return na != "" && na == nb
}

func normalizeCode(code string) string {
	code = strings.ToUpper(strings.TrimSpace(code))
	code = strings.NewReplacer("-", "", "_", "", " ", "").Replace(code)
	// 去掉素人系列的数字前缀：300MAAN-1095 和 MAAN-1095 是同一部作品，
	// 迅雷库里存的往往是去掉前缀的写法。
	if i := strings.IndexFunc(code, func(r rune) bool { return r < '0' || r > '9' }); i >= 2 && i <= 4 {
		code = code[i:]
	}
	idx := strings.IndexFunc(code, func(r rune) bool { return r >= '0' && r <= '9' })
	if idx < 0 {
		return code
	}
	digits := strings.TrimLeft(code[idx:], "0")
	return code[:idx] + digits
}
