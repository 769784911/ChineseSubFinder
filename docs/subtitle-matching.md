# 字幕命中率改造方案

这次动的是「怎么搜」和「怎么选」两件事。先说结论再讲细节。

## 一、为什么之前一条都搜不到

迅雷这个字幕源在代码里只有**一条路**：算文件哈希，按 cid 去查。

`pkg/logic/sub_supplier/xunlei/xunlei.go` 里 `getCid()` 取文件开头、三分之一处、结尾各 0x5000
字节算 sha1，然后请求 `http://sub.xmp.sandai.net:8000/subxl/{cid}.json`。
这个接口的本质是「**有没有人上传过同一份文件**」——只有同一版蓝光原盘/同一条流才会命中。

实测任务是这么挂掉的（`/config/Logs/Once-006fba...log`，改造前）：

```
Queue 1 xunlei  oneMovieDlSubInOneSite cid is empty
Queue 1 shooter  oneMovieDlSubInOneSite video file is too small
```

- `.strm` 只有一两百字节，`getCid` 里 `fileLength < 0xF000`（60KB）直接返回空 → `cid is empty`
- shooter 同一套逻辑 → `video file is too small`
- 所以 strm 库里的影片，**两个源都在读文件之前就退出了**，一次网络请求都没发出去

而你实测能搜到的 `https://api-shoulei-ssl.xunlei.com/oracle/subtitle?name=SONE-499` 是**另一个接口**
（迅雷影音的名字搜索），项目里从来没调用过。

## 二、改法一：新增一个独立字幕源 `xunlei_search`

迅雷那两个接口的行为差得太远，塞在一个源里既看不清也没法单独排序，所以拆成两个源：

| 源名 | 接口 | 说明 |
|---|---|---|
| `xunlei` | `subxl/{cid}.json` | 哈希匹配，只有别人上传过同一份文件才命中；strm / 小文件直接跳过（不再报错） |
| **`xunlei_search`（新增）** | `oracle/subtitle?name=` | 按名字模糊搜索，番号 / 剧名 SxxExx 都能命中，带字幕对应影片时长 |

`xunlei_search` 是独立实现（`pkg/logic/sub_supplier/xunlei_search`），
客户端在 `pkg/xunlei_oracle`，注册方式和 assrt 一样，所以：

- 会出现在「字幕源可用性检测」和任务历史的站点列里
- 在「进阶配置 → 站点顺序」里可以单独调优先级，**默认排第一**
  （老配置里没有这个站点时，`SubPriority.Check()` 也会把它补到最前面）
- 字幕命名格式里站点段是 `xunlei_search`，例如 `AAA.chinese(简英,xunlei_search).ass`

关键词由 `pkg/sub_keyword` 生成：番号 → 标题+年份 → 清洗后的文件名。

| 输入 | 关键词 |
|---|---|
| `SIVR-063-CD1.strm` | `SIVR-063` |
| `FC2-5007842-2.strm` | `FC2-5007842` |
| `SONE499.strm` | `SONE-499` |
| `Odyssey.2026.2160p.WEB-DL.H.265-FLUX.mkv` | `Odyssey 2026 ...` |

连续剧是 `剧名 SxxExx` + 清洗后的文件名。

一个视频最多下 6 份候选（每个关键词最多 4 条，中文优先），因为后面的时长排序需要多个候选才有意义。
关键词提取有单测（`pkg/sub_keyword/keyword_test.go`），接口有联网单测（`pkg/xunlei_oracle/oracle_test.go`）。


## 三、改法二：用时长选字幕（strm 的关键）

哈希没了，靠什么判断「这份字幕是给这部片子做的」？**时长**。

- 字幕时长：解析字幕内容，取最后一句台词的结束时间，精确到毫秒（`pkg/video_duration`）
- 视频时长：`.strm` 读同目录 nfo 的 `<runtime>`（分钟，刮削写入）；真实视频先 ffprobe
  （精确、带 10s 超时），失败再退回 nfo
- 打分（`pkg/logic/mark_system/ranking.go`）：

| 差值 | 档位 |
|---|---|
| ≤ 3 秒 | 5（同一版源） |
| ≤ 0.5% | 4 |
| ≤ 2% | 3 |
| ≤ 8% | 2 |
| > 8% | 1（另一部片子/另一个剪辑） |
| 任一侧时长未知 | 3（中性，不占便宜也不吃亏） |

时长排在发布组匹配之前。实测价值：`奥德赛 (2026)` 的候选里有 86 分钟的（另一部同名片）和
171 分钟的（nfo runtime 173 分钟），没有时长判断就会随机挑中前者，字幕整体错位一小半。

`设置 → 进阶配置 → 按时长匹配字幕` 可以关掉，关掉后回到原来的发布组/语言/站点规则。

Emby 那边 `.strm` 的 `RunTimeTicks` 是空的（Emby 探测不到远端流），所以不能依赖 Emby，
nfo 才是最稳的来源——这也解释了为什么刮削过的库效果最好。

## 四、任务管理

### 手动触发全库扫描

这三种方式都能让全库跑起来，区别是「要不要等」：

| 方式 | 入口 | 说明 |
|---|---|---|
| 手动扫描（新增） | 库页面「立即扫描」按钮 / `POST /v1/video/list/scan` | 立刻跑一轮，和定时任务同一条链路 |
| 定时任务 | cron，默认 `@every 6h` | 不用管，到点自己跑 |
| 重启容器 | `run_scan_at_start_up = true` | 启动时跑一轮 |

「立即扫描」有两种模式：

- **补齐缺失**（`{"force": false}`）：和定时任务完全一样，只处理缺字幕、发布/修改在
  `expiration_time`（90 天）内的视频。
- **全库重下**（`{"force": true}`）：忽略「已有中文字幕」「时间窗」「跳过中文」这些规则，
  对配置里的所有目录重新下载并覆盖已有字幕；**只按本程序配置的目录扫描，不再查 Emby 片单**
  （否则 Emby 里没收录的目录永远进不了队列，而且强制模式要拉全库详情，几千条能卡几分钟）。

状态查询：`GET /v1/video/list/scan-status` 返回 `{running, forced, queue_len}`，前端按钮会轮询它。

注意：库页面那个「更新缓存」（`refresh_main_list`）只刷新展示用的列表缓存，**不会提交下载任务**，
这也是之前「怎么让它跑起来」容易踩空的地方。

### 其它

- **删除任务**：`POST /v1/jobs/delete`，任务列表每行的垃圾桶按钮；
  正在下载的任务也能删，但已开始的那次下载会跑完。
- **删除任务**这次补上了：`POST /v1/jobs/delete`，任务列表每一行多了个垃圾桶按钮。
  删除会连同 `Once-*.log` 一起删掉。正在下载的任务也能删，但**已开始的那一次下载会继续跑完**
  （没有做线程级 interrupt，因为下载器是单个 goroutine 串行消费队列，强行打断会把
  临时文件和缓存搞脏）。
- 说明：队列里原本只有「忽略」，忽略的任务会一直留在列表里，这是让人难受的根源。

## 五、请求限流

字幕站没有配额文档，但「被限流 / 封 IP」的代价很高：全库扫描时 6 个并发线程打同一家站点，
几秒钟就是几十个请求。原来的情况是**只有 assrt 自己有个 20 秒的搜索间隔，其它源完全没有节流**
（`DailyDownloadLimit` 只管「每天下几个」，不管速率）。

现在加了一层按域名的节流（`pkg/ratelimit`）：同一个域名两次请求之间至少隔一个间隔，
按调用顺序排队，并发安全。覆盖三个出口：

| 出口 | 用哪个站点的间隔 |
|---|---|
| 迅雷名字搜索 `oracle/subtitle` | `xunlei_search` |
| 迅雷哈希 `subxl/{cid}.json` | `xunlei` |
| 射手 `shooter.cn` | `shooter` |
| 字幕文件下载（`FileDownloader.Get` → CDN） | 对应字幕源的间隔 |

默认值：`xunlei_search` 1000ms、`xunlei` 600ms、`shooter` 800ms、字幕库/SubHD 1000ms、
`assrt` 走它自己的 20 秒。**0 或缺省 = 用默认值，-1 = 不限制**（不建议）。

界面上可以改：「进阶配置 → 站点顺序」每一行下面有「请求间隔」输入框（毫秒）。

被限流时（HTTP 429/403）会等 5~10 秒重试一次，还不行就跳过这个视频并在日志里写
「可能被限流，建议把请求间隔调大」，不会把整轮扫描搞崩。

另外一个降载措施：每个视频最多下 4 份候选（原来 6 份），配合时长排序已经够用。

## 六、手动搜索下载

这个功能在维护版里已经有了：库页面 → 某个视频 → 搜索图标 → 「程序搜索」。
它跑真实字幕源、把候选文件全部下载到临时目录、列出语言/站点/格式和**新增的时长差**，
点「使用」即保存到视频旁，可选「保存后锁定」。

这次增强的部分：
- 候选现在会经过迅雷名字搜索，strm 影片也能出候选
- 每个候选显示时长差（`+2s` / `-1m30s`），颜色分级；排序也按时长差
- 「外部网站」标签的搜索关键词也会带上番号

## 七、验证

端到端（本机 amd64 镜像 + 真实 `.strm`）：

```
xunlei_search Check Alive = true
Alive Supplier: xunlei_search          ← 站点顺序里排第一
Queue 1 xunlei_search .../SONE-499.strm
xunlei_search search by name: SONE-499 -> 20 results
xunlei skip .strm, hash is not computable   ← 老源不再报错
下 4 份候选 → 存 SONE-499.zh.srt（119.5 分钟，nfo 119 分钟，差 28 秒）
任务历史 site = xunlei_search
```

## 八、还没做的

- **取消正在跑的下载**：需要给下载器加 context 取消链，改动面比这次大，留着。
- **VR 类番号**：`SIVR-063`、`IPVR-175` 这类在迅雷上确实没有字幕（实测 0 条），
  不是提取逻辑的问题。这类库建议直接关掉自动下载，或换成别的源。
- **时长来源还可以更好**：如果 Emby/Jellyfin 能给出时长（非 strm 的普通库），
  可以接进 `video_duration.Of` 作为第三来源，目前只用了 ffprobe 和 nfo。
