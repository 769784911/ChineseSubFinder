package filter

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sirupsen/logrus"
)

// .strm 是文本播放列表，通常只有一两百字节。它不能被 #558 的「小于 1000 字节」规则跳过，
// 否则 strm 媒体库里的影片永远扫不进视频列表。真实视频文件仍然要按小文件规则跳过。
func TestSkipFileInfoStrmPlaylist(t *testing.T) {
	dir := t.TempDir()

	cases := map[string]struct {
		content string
		skipped bool
	}{
		"movie.strm": {"http://example.com/media/movie.mkv\n", false},
		"MOVIE.STRM": {"https://example.com/b.mkv\n", false},
		"movie.mkv":  {"x", true},
		"movie.mp4":  {"x", true},
	}

	for name, c := range cases {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(c.content), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir: %v", err)
	}

	l := logrus.New()
	for _, entry := range entries {
		fullPath := filepath.Join(dir, entry.Name())
		got := SkipFileInfo(l, entry, fullPath)
		if want := cases[entry.Name()].skipped; got != want {
			t.Errorf("SkipFileInfo(%s) = %v, want %v", entry.Name(), got, want)
		}
	}
}
