package mark_system

import (
	"testing"

	"github.com/ChineseSubFinder/ChineseSubFinder/pkg/settings"
	"github.com/ChineseSubFinder/ChineseSubFinder/pkg/types/language"
	"github.com/ChineseSubFinder/ChineseSubFinder/pkg/types/subparser"
)

func sub(site, name string, lang language.MyLanguage) subparser.FileInfo {
	ext := name[len(name)-4:]
	return subparser.FileInfo{FromWhereSite: site, FileFullPath: "/tmp/[" + site + "]_0_" + name, Lang: lang, Ext: ext}
}

func prio(lang string, match bool, order ...string) *settings.SubPriority {
	p := &settings.SubPriority{SiteOrder: order, Language: lang, MatchRelease: &match}
	p.Check()
	return p
}

func TestPickBest(t *testing.T) {
	video := "/media/tv/VisionQuest.S01E01.No.Strings.1080p.DSNP.WEB-DL.DDP5.1.Atmos.H.264-FLUX.mkv"
	other := sub("assrt", "visionquest.s01e01.1080p.web.h264-cakes.chs&eng.ass", language.ChineseSimpleEnglish)
	same := sub("subhd", "VisionQuest.S01E01.No.Strings.1080p.DSNP.WEB-DL.DDP5.1.Atmos.H.264-FLUX.zh.srt", language.ChineseSimple)
	english := sub("subhd", "VisionQuest.S01E01.1080p.DSNP.WEB-DL.H.264-FLUX.en.srt", language.English)
	cases := []struct {
		name string
		subs []subparser.FileInfo
		p    *settings.SubPriority
		vid  string
		want string
	}{
		{"matching release beats language preference", []subparser.FileInfo{other, same, english}, prio("bilingual", true), video, same.FileFullPath},
		{"release match off: bilingual preferred", []subparser.FileInfo{other, same}, prio("bilingual", false), video, other.FileFullPath},
		{"no tags in video name: language decides", []subparser.FileInfo{other, same}, prio("chs", true), "/media/tv/幻视任务 - S01E01 - 第 1 集.mp4", same.FileFullPath},
		{"site order breaks ties", []subparser.FileInfo{
			sub("subhd", "a.ass", language.ChineseSimple), sub("assrt", "b.ass", language.ChineseSimple),
		}, prio("chs", true, "assrt", "subhd"), "/x/a.mkv", "/tmp/[assrt]_0_b.ass"},
		{"english only is never picked", []subparser.FileInfo{english}, prio("bilingual", true), video, ""},
	}
	for _, c := range cases {
		got := pickBest(c.subs, c.vid, 0, c.p, 0, nil)
		gotPath := ""
		if got != nil {
			gotPath = got.FileFullPath
		}
		if gotPath != c.want {
			t.Errorf("%s: got %q want %q", c.name, gotPath, c.want)
		}
	}
}

// 时长是唯一能识破「另一部片子/另一个剪辑」的信号：strm 库没有哈希可用。
func TestDurationTier(t *testing.T) {
	const vid = int64(171 * 60 * 1000) // 171 分钟
	cases := []struct {
		sub  int64
		want int
	}{
		{vid - 500, durTierExact},      // 差 0.5 秒
		{vid + 2000, durTierExact},     // 差 2 秒
		{vid - 20*1000, durTierClose},  // 差 20 秒（≈0.2%）
		{vid - 60*1000, durTierNear},   // 差 1 分钟（≈0.6%）
		{vid - 6*60*1000, durTierFar},  // 差 6 分钟（≈3.5%）
		{86 * 60 * 1000, durTierMismatch}, // 另一部片子
		{0, durTierUnknown},
	}
	for _, c := range cases {
		if got := durationTier(vid, c.sub); got != c.want {
			t.Errorf("durationTier(vid, %d) = %d, want %d", c.sub, got, c.want)
		}
	}
	if got := durationTier(0, vid); got != durTierUnknown {
		t.Errorf("unknown video duration must be neutral, got %d", got)
	}
}

// 时长对得上但发布组不同，应该压过「发布组对得上但时长差 10 分钟」的那份。
func TestPickBestPrefersDuration(t *testing.T) {
	video := "/media/movie/Odyssey.2026.2160p.WEB-DL.H.265-FLUX.mkv"
	withDialogue := func(site, name string, lang language.MyLanguage, end string) subparser.FileInfo {
		s := sub(site, name, lang)
		s.Dialogues = []subparser.OneDialogue{{StartTime: "00:00:01,000", EndTime: end, Lines: []string{"a"}}}
		return s
	}
	rightCut := withDialogue("xunlei", "Odyssey.2026.1080p.WEB-DL.chs.srt", language.ChineseSimple, "02:51:20,000")
	wrongCut := withDialogue("subhd", "Odyssey.2026.2160p.WEB-DL.H.265-FLUX.chs.srt", language.ChineseSimple, "01:26:10,000")

	p := prio(settings.SubLangChs, true)
	got := pickBest([]subparser.FileInfo{wrongCut, rightCut}, video, 0, p, 171*60*1000, nil)
	if got == nil || got.FileFullPath != rightCut.FileFullPath {
		t.Fatalf("duration should win, got %v", got)
	}

	// 关掉时长匹配后回到原来的发布组规则
	off := false
	p.DurationMatch = &off
	got = pickBest([]subparser.FileInfo{wrongCut, rightCut}, video, 0, p, 171*60*1000, nil)
	if got == nil || got.FileFullPath != wrongCut.FileFullPath {
		t.Fatalf("with duration matching off the release match should win, got %v", got)
	}
}

func TestLangTier(t *testing.T) {
	if !(langTier(language.ChineseTraditional, settings.SubLangCht) > langTier(language.ChineseSimpleEnglish, settings.SubLangCht)) {
		t.Fatal("cht preference should put 繁 above 简英")
	}
	if langTier(language.English, settings.SubLangBilingual) != 0 {
		t.Fatal("english must be 0")
	}
}

func TestSubPriorityCheck(t *testing.T) {
	// 配置里给的已知站点保留原顺序，未知站点（a4k）丢掉，缺的按默认顺序补在后面；
	// 老配置里没有 xunlei_search 时，它被放到最前面
	p := &settings.SubPriority{SiteOrder: []string{"xunlei", "a4k", "xunlei"}}
	p.Check()
	want := []string{"xunlei_search", "xunlei", "assrt", "shooter"}
	if len(p.SiteOrder) != len(want) {
		t.Fatalf("order %v, want %v", p.SiteOrder, want)
	}
	for i := range want {
		if p.SiteOrder[i] != want[i] {
			t.Fatalf("order %v, want %v", p.SiteOrder, want)
		}
	}
	if p.Language != settings.SubLangBilingual || p.MatchRelease == nil || !*p.MatchRelease {
		t.Fatalf("defaults %+v", p)
	}
	if p.DurationMatch == nil || !*p.DurationMatch {
		t.Fatalf("duration match should default to on")
	}
}
