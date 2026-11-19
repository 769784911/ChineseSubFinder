package xunlei_search

import (
	"testing"

	"github.com/ChineseSubFinder/ChineseSubFinder/pkg/sub_keyword"
	"github.com/ChineseSubFinder/ChineseSubFinder/pkg/video_duration"
	"github.com/ChineseSubFinder/ChineseSubFinder/pkg/xunlei_oracle"
)

func cand(name string) candidate {
	return candidate{
		item: xunlei_oracle.Item{Name: name, Cid: name + "-cid"},
		code: sub_keyword.Code(name),
	}
}

// 番号一致才保留：搜索结果里混进来的其它番号一律丢掉
func TestSplitByCodeKeepsOnlyMatchingCode(t *testing.T) {
	got, dropped := splitByCode("SONE-499", []candidate{
		cand("SONE-499.srt"),
		cand("SONE-498.srt"),
		cand("SONE-499-C.ass"),
		cand("SONE-500 全集.srt"),
	})
	if len(got) != 2 {
		t.Fatalf("应保留 2 条番号一致的，实际 %d 条", len(got))
	}
	if dropped != 2 {
		t.Fatalf("应丢弃 2 条，实际 %d", dropped)
	}
	for _, c := range got {
		if c.code != "SONE-499" {
			t.Fatalf("保留了错误的番号 %q", c.code)
		}
	}
}

// 一条都对不上时，退而使用「认不出番号」的候选（有些字幕组不起番号名）
func TestSplitByCodeFallsBackToUnknown(t *testing.T) {
	got, dropped := splitByCode("SONE-499", []candidate{
		cand("中文字幕.srt"),
		cand("SONE-498.srt"),
	})
	if len(got) != 1 || got[0].item.Name != "中文字幕.srt" {
		t.Fatalf("应回落到认不出番号的那条，实际 %+v", got)
	}
	if dropped != 1 {
		t.Fatalf("应丢弃 1 条番号不符的，实际 %d", dropped)
	}
}

// 全部番号不符：一条都不留，宁可不下也不下错
func TestSplitByCodeRejectsAllWhenAllMismatch(t *testing.T) {
	got, dropped := splitByCode("SONE-499", []candidate{
		cand("SONE-498.srt"),
		cand("ABP-123.srt"),
	})
	if len(got) != 0 {
		t.Fatalf("都该丢弃，实际留下 %+v", got)
	}
	if dropped != 2 {
		t.Fatalf("应丢弃 2 条，实际 %d", dropped)
	}
}

// 视频本身没有番号（电影/剧集）：不过滤
func TestSplitByCodeNoVideoCode(t *testing.T) {
	in := []candidate{cand("Odyssey.2026.srt"), cand("whatever.ass")}
	got, dropped := splitByCode("", in)
	if len(got) != 2 || dropped != 0 {
		t.Fatalf("没有番号时不应过滤，got %d dropped %d", len(got), dropped)
	}
}

// 时长闸门：同名片但时长差太多的（另一个剪辑/另一部片）要挡掉
func TestDurationGate(t *testing.T) {
	cases := []struct {
		videoMs int64
		subMs   int64
		keep    bool
	}{
		{171 * 60 * 1000, 171*60*1000 - 30*1000, true},  // 差 30 秒
		{171 * 60 * 1000, 173 * 60 * 1000, true},        // nfo 只精确到分钟
		{171 * 60 * 1000, 86 * 60 * 1000, false},        // 另一部同名片
		{171 * 60 * 1000, 0, true},                      // 未知不拦
		{0, 100 * 60 * 1000, true},                      // 视频时长未知不拦
	}
	for _, c := range cases {
		if got := video_duration.CloseEnough(c.videoMs, c.subMs); got != c.keep {
			t.Errorf("CloseEnough(%d,%d) = %v, want %v", c.videoMs, c.subMs, got, c.keep)
		}
	}
}
