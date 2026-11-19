// Package video_duration 提供两个时长：
//   - 视频时长：用来判断一份字幕是不是给这部片子做的
//   - 字幕时长：字幕最后一句台词的结束时间
//
// 对 .strm 这类播放列表，本地没有真正可探测的流，ffprobe 必然失败，所以先看 nfo 里的
// <runtime>（刮削时写入的分钟数）。真实视频文件优先 ffprobe（精确到毫秒），失败再退回 nfo。
package video_duration

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ChineseSubFinder/ChineseSubFinder/pkg/types/common"
	"github.com/ChineseSubFinder/ChineseSubFinder/pkg/types/subparser"
)

var (
	cacheMu sync.RWMutex
	cache   = map[string]int64{} // "path|mtime|size" -> ms

	runtimeRe = regexp.MustCompile(`(?i)<runtime>\s*(\d+)\s*</runtime>`)
)

// Of 返回视频时长（毫秒），未知返回 0。结果按「路径+修改时间+大小」缓存，
// 拖动扫描时不会反复读同一个文件。
func Of(videoFPath string) int64 {
	key := cacheKey(videoFPath)
	if key == "" {
		return 0
	}
	cacheMu.RLock()
	v, ok := cache[key]
	cacheMu.RUnlock()
	if ok {
		return v
	}

	var ms int64
	if strings.EqualFold(filepath.Ext(videoFPath), common.VideoExtStrm) {
		// strm 指向远端流，本地探测没有意义
		ms = fromNfo(videoFPath)
	} else {
		ms = fromFFProbe(videoFPath)
		if ms == 0 {
			ms = fromNfo(videoFPath)
		}
	}

	cacheMu.Lock()
	cache[key] = ms
	cacheMu.Unlock()
	return ms
}

func cacheKey(p string) string {
	fi, err := os.Stat(p)
	if err != nil {
		return ""
	}
	return p + "|" + strconv.FormatInt(fi.ModTime().Unix(), 10) + "|" + strconv.FormatInt(fi.Size(), 10)
}

func fromFFProbe(videoFPath string) int64 {
	// 直接叫 ffprobe：不依赖 ffmpeg_helper（避免它在非 Docker 环境里去找自带的二进制），
	// 并加超时，避免在 SMB/NFS 上的坏文件把扫描卡住。
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "ffprobe",
		"-v", "error",
		"-show_entries", "format=duration",
		"-of", "default=noprint_wrappers=1:nokey=1",
		videoFPath)
	out, err := cmd.Output()
	if err != nil {
		return 0
	}
	sec, err := strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
	if err != nil || sec <= 0 {
		return 0
	}
	return int64(sec * 1000)
}

// fromNfo 从同目录的 nfo 里读 <runtime>（单位：分钟）。
func fromNfo(videoFPath string) int64 {
	dir := filepath.Dir(videoFPath)
	base := strings.TrimSuffix(filepath.Base(videoFPath), filepath.Ext(videoFPath))

	candidates := []string{
		filepath.Join(dir, base+".nfo"),
		filepath.Join(dir, "movie.nfo"),
	}
	// 蓝光目录等情况下 nfo 在上层
	candidates = append(candidates, filepath.Join(filepath.Dir(dir), base+".nfo"))

	for _, nfoPath := range candidates {
		f, err := os.Open(nfoPath)
		if err != nil {
			continue
		}
		buf := make([]byte, 32*1024)
		n, _ := f.Read(buf)
		_ = f.Close()
		if n <= 0 {
			continue
		}
		if m := runtimeRe.FindSubmatch(buf[:n]); m != nil {
			minutes, err := strconv.Atoi(string(m[1]))
			if err == nil && minutes > 0 {
				return int64(minutes) * 60 * 1000
			}
		}
	}
	return 0
}

// OfSubtitle 返回字幕的时长（最后一句台词的结束时间，毫秒），解析不了返回 0。
func OfSubtitle(info subparser.FileInfo) int64 {
	var maxMs int64
	for _, d := range info.Dialogues {
		if ms := parseTime(d.EndTime); ms > maxMs {
			maxMs = ms
		}
	}
	return maxMs
}

// OfSubtitleFile 读取并解析字幕文件后取时长。
func OfSubtitleFile(info *subparser.FileInfo) int64 {
	if info == nil {
		return 0
	}
	return OfSubtitle(*info)
}

// parseTime 解析 "1:02:03.45" / "01:02:03,450" 两种格式（小时可能是 1 位）。
func parseTime(s string) int64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	s = strings.Replace(s, ",", ".", 1)
	parts := strings.Split(s, ":")
	if len(parts) != 3 {
		return 0
	}
	h, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
	m, err2 := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err1 != nil || err2 != nil {
		return 0
	}
	secPart := strings.TrimSpace(parts[2])
	fracMs := int64(0)
	if idx := strings.Index(secPart, "."); idx >= 0 {
		frac := secPart[idx+1:]
		secPart = secPart[:idx]
		// 补齐到毫秒：".5" -> 500, ".45" -> 450, ".450" -> 450
		for len(frac) < 3 {
			frac += "0"
		}
		if len(frac) > 3 {
			frac = frac[:3]
		}
		fracMs, _ = strconv.ParseInt(frac, 10, 64)
	}
	sec, err3 := strconv.Atoi(secPart)
	if err3 != nil {
		return 0
	}
	return (int64(h)*3600+int64(m)*60+int64(sec))*1000 + fracMs
}

// Short 把毫秒格式化成人看的样子：1:59:28 / 2m30s
func Short(ms int64) string {
	neg := ""
	if ms < 0 {
		neg = "-"
		ms = -ms
	}
	total := ms / 1000
	h, m, s := total/3600, (total%3600)/60, total%60
	if h > 0 {
		return fmt.Sprintf("%s%d:%02d:%02d", neg, h, m, s)
	}
	if m > 0 {
		return fmt.Sprintf("%s%dm%02ds", neg, m, s)
	}
	return fmt.Sprintf("%s%ds", neg, s)
}

// Delta 返回「字幕比视频长/短多少」的可读字符串，用于日志
func Delta(videoMs, subMs int64) string {
	if videoMs <= 0 || subMs <= 0 {
		return "未知"
	}
	return Short(subMs-videoMs)
}

// CloseEnough 判断字幕与视频时长是否算同一版（相差 8% 以内）。
// 8% 是权衡：nfo 里的 runtime 只精确到分钟，2 小时的片子理论上允许差 ~2 分钟。
func CloseEnough(videoMs, subMs int64) bool {
	return CloseEnoughWithTolerance(videoMs, subMs, 0.08)
}

// CloseEnoughStrict 用于「字幕文件名里认不出番号」的候选：没有番号佐证，只能靠时长，
// 所以门槛比番号一致的候选更严。用 6% 而不是 2%，是因为大量 JAV 字幕会伪装成普通电影名，
// 时长常因片头片尾裁剪差 3~5%（实测 390JAC-232 的字幕名是 "Tron.Legacy.2010"，差 5.3%）。
func CloseEnoughStrict(videoMs, subMs int64) bool {
	return CloseEnoughWithTolerance(videoMs, subMs, 0.06)
}

// CloseEnoughWithTolerance 相差 pct 以内算同一版；任一侧时长未知时不拦。
func CloseEnoughWithTolerance(videoMs, subMs int64, pct float64) bool {
	if videoMs <= 0 || subMs <= 0 {
		return true // 无法判断时不拦
	}
	diff := videoMs - subMs
	if diff < 0 {
		diff = -diff
	}
	return float64(diff)/float64(videoMs) <= pct
}
