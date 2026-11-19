package sub_keyword

import (
	"testing"

	"github.com/ChineseSubFinder/ChineseSubFinder/pkg/types"
)

func TestCode(t *testing.T) {
	cases := map[string]string{
		"SONE-499.mkv":                     "SONE-499",
		"SONE-499.srt":                     "SONE-499",
		"SONE499.strm":                     "SONE-499", // 归一化带连字符，接口两种都认
		"SIVR-063-CD1.strm":                "SIVR-063",
		"IPVR-175-CD3.strm":                "IPVR-175",
		"FC2-5007842-2.strm":               "FC2-5007842",
		"FC2PPV1150001.mp4":                "FC2-1150001",
		"mide-123-C.mp4":                   "MIDE-123",
		"[UHA-WINGS][Grand Blue][01][BDRIP 1920x1080 x264 FLACx2].mkv": "",
		"Odyssey.2026.2160p.WEB-DL.H.265-FLUX.mkv":                     "",
		"The.Long.Season.S01E01.2160p.NF.WEB-DL.H.265.mkv":             "",
		"1080p.mkv":     "",
		"h265-hevc.mkv": "",
	}
	for in, want := range cases {
		if got := Code(in); got != want {
			t.Errorf("Code(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestClean(t *testing.T) {
	cases := map[string]string{
		"Odyssey.2026.2160p.WEB-DL.DDP5.1.H.265-FLUX.mkv": "Odyssey 2026 FLUX",
		"[Studio] SONE-499 [4K 2160p].strm":               "SONE-499",
		"仙逆剧场版：弑仙之战 (2026) - 2160p.H265 10bit.mkv":   "仙逆剧场版：弑仙之战 2026",
	}
	for in, want := range cases {
		if got := Clean(in); got != want {
			t.Errorf("Clean(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestForMovie(t *testing.T) {
	nfo := types.VideoNfoInfo{Title: "奥德赛", OriginalTitle: "The Odyssey", Year: "2026"}
	got := ForMovie("/media/电影/奥德赛 (2026)/Odyssey.2026.2160p.WEB-DL.H.265-FLUX.mkv", nfo)
	want := []string{"奥德赛 2026", "奥德赛", "The Odyssey 2026"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

func TestForEpisode(t *testing.T) {
	nfo := types.VideoNfoInfo{Title: "漫长的季节", Year: "2023"}
	got := ForEpisode("/media/剧/The.Long.Season.S01E01.2160p.NF.WEB-DL.mkv", nfo, 1, 1)
	if len(got) == 0 || got[0] != "The Long Season S01E01" {
		t.Fatalf("first keyword should be the cleaned file name, got %v", got)
	}
}

func TestForJavUsesCode(t *testing.T) {
	got := ForMovie("/media/x/9KG/VR/坂道みる/SIVR-063/SIVR-063-CD1.strm", types.VideoNfoInfo{})
	if len(got) == 0 || got[0] != "SIVR-063" {
		t.Fatalf("code should come first, got %v", got)
	}
}
