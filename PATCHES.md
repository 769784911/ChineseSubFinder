# strm 支持补丁

本仓库在 [dianzhaobao/ChineseSubFinder](https://github.com/dianzhaobao/ChineseSubFinder)
的 strm 补丁基础上，把相关改动重新应用到当前维护版（`Tardisyuan/ChineseSubFinder`）上。

上游补丁分支是从 v0.55.2 直接分出来的（`3335a9c9` 之后 6 个提交），
直接 merge 会把这边的维护改动回退掉，所以这里按文件重放了改动内容，语义与上游补丁一致。

## 改动点

1. **`.strm` 纳入默认视频扩展名**
   - `pkg/types/common/constvalue.go`：新增常量 `VideoExtStrm = ".strm"`。
   - `pkg/util.go`：`IsWantedVideoExtDef` 的默认列表（`_defExtMap` / `_wantedExtMap`）加入 `.strm`。
   - 效果：目录扫描把 `.strm` 当作一个待处理视频，strm 媒体库（cloud-media-sync、onestrm 等生成）才能进库。

2. **小文件规则对 `.strm` 放行**
   - `pkg/filter/filter.go`：`SkipFileInfo` 命中 `.strm` 直接返回不跳过。
   - 背景：上游为软链接问题 #558 加了「文件小于 1000 字节则跳过」的规则，而 `.strm`
     是文本播放列表，通常只有一两百字节，于是 strm 库里的影片永远扫不进视频列表。

3. **时间轴校正跳过 `.strm`（本仓库额外加的防御）**
   - `pkg/logic/sub_timeline_fixer/SubTimelineFixerHelperEx.go`：`Process` 入口判断扩展名，
     是 `.strm` 就直接返回成功。
   - 背景：`.strm` 只是指向远端流的播放列表，本地没有可探测的音视频流，ffprobe/ffmpeg 必然失败。
     开启「进阶配置 → 校正字幕时间轴」后，字幕其实已经写入成功，却会因为校正报错把整次下载标记为失败。
     跳过之后行为符合预期：strm 影片照常下载字幕，只是不做时间轴校正。

## 已知限制（未做改动）

- WebUI 里的「字幕时间轴预览」需要 ffmpeg 切 HLS 片段，`.strm` 条目打不开，属预期。
- 内置字幕（视频内部字幕轨）对 `.strm` 没有意义：strm 视频的内封字幕在网盘那一侧，
  本地探测不到。
- 媒体信息（时长、分辨率）来自 nfo / Emby API，不依赖探测本地文件，因此不受影响。

## 验证

- `go vet ./...` 与 `go test ./pkg/filter/... ./pkg/...` 通过（需要 `frontend/dist/spa` 存在，因为前端是 `go:embed` 进二进制的）。
- 实机验证：strm 库目录能被扫描进视频列表，字幕文件写入到同名 `.strm` 旁边，
  Emby 刷新后能识别外挂字幕。
