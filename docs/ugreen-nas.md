# 绿联 NAS 部署说明（Emby + strm 库）

这份文档里的路径不是示例，是按当前 NAS 的实际情况核对过的：共享文件夹、
两个 Emby 容器里的媒体路径、strm 库的位置都来自实机查询。

## 一、环境事实

| 项 | 值 |
|---|---|
| NAS 架构 | x86_64（镜像用 `linux/amd64`） |
| Emby（主用） | 容器名 `emby`，镜像 `amilys/embyserver`，WebUI `http://192.168.31.46:8096` |
| Emby 2 | 容器名 `emby2`，镜像 `lscr.io/linuxserver/emby`，WebUI `http://192.168.31.46:28096` |
| PUID / PGID | 两个 Emby 容器都是 `0:0`（root） |
| strm 产生方 | `cloud-media-sync`（容器 `cloud-media-sync`），把网盘内容写成 `.strm` 给 Emby 用 |
| strm 库位置 | `/volume2/SSD2/media/其他/已刮削`（`FC2 / VR / 无码 / 有码 / 里番` 等子库） |

## 二、路径映射表

同一个真实目录，三个容器里看到的名字都不一样。CSF 写字幕是直接写到真实目录里，
所以只要“宿主机路径”一致，Emby 就能看到；但 CSF 用 Emby API 取片单时，
要把 Emby 的路径换算成自己的路径，这就依赖下表最后一列。

| 宿主机（真实路径） | CSF 容器内 | Emby（`emby`）容器内 | Emby2 容器内 |
|---|---|---|---|
| `/volume3/HDD1/media` | `/media/hdd1` | `/data/hdd1/media` | — |
| `/volume4/HDD2/media` | `/media/hdd2` | `/data/hdd2/media` | — |
| `/volume5/HDD3/media` | `/media/hdd3` | `/data/hdd3/media` | — |
| `/volume6/HDD4/media` | `/media/hdd4` | `/data/hdd4/media` | — |
| `/volume1/SSD1/media` | `/media/ssd1` | `/data/ssd1/media` | `/data/ssd1/media` |
| `/volume2/SSD2/media` | `/media/ssd2` | `/data/ssd2/media` | `/data/ssd2/media` |

所以 strm 库在两个 Emby 里的路径分别是：

- `emby`：`/data/ssd2/media/其他/已刮削`
- `emby2`：`/data/ssd2/media/其他/已刮削`
- CSF：`/media/ssd2/其他/已刮削`

## 三、部署

### 1. 把镜像放到 NAS 上

镜像已构建为 `chinesesubfinder-strm:latest`（`linux/amd64`），产物是 `chinesesubfinder-strm-amd64.tar`。
两种导入方式，任选一种。

**方式 A：NAS WebUI 导入（不需要仓库账号）**

1. 把 tar 包传到 NAS，例如 `/volume1/docker/ChineseSubFinder/chinesesubfinder-strm-amd64.tar`。
2. 绿联「Docker → 镜像 → 导入」，选择该 tar 包，导入后会显示 `chinesesubfinder-strm:latest`。

**方式 B：推到自己的镜像仓库再拉**

```bash
# 本机
docker tag chinesesubfinder-strm:latest <你的仓库>/chinesesubfinder-strm:latest
docker push <你的仓库>/chinesesubfinder-strm:latest

# 让 NAS 拉
unc docker pull <你的仓库>/chinesesubfinder-strm:latest
```

### 2. 建目录、放 compose

```bash
# NAS 上
mkdir -p /volume1/docker/ChineseSubFinder
```

把仓库里的 `docker-compose.yml` 放到 `/volume1/docker/ChineseSubFinder/docker-compose.yaml`，
然后在同目录执行：

```bash
docker compose up -d
```

也可以让 CLI 直接创建 compose 项目（项目名不能用已有的）：

```bash
unc docker compose up --name chinesesubfinder \
  --path /volume1/docker/ChineseSubFinder \
  --from-file ./docker-compose.yml --run --yes
```

### 3. 首次访问

浏览器打开 `http://192.168.31.46:19035`，设置账号密码。

## 四、程序里的设置

**媒体库设置 → Emby**

- 地址：`http://192.168.31.46:8096`（容器用 bridge 网络，走宿主 IP 即可）
- API Key：Emby 后台「高级 → API 密钥」新建一个
- 类型：Emby

**目录**

- 电影目录：`/media/hdd4/电影`、`/media/hdd1/电影`、`/media/ssd2/电影` ……按实际有的都加上
- strm 库：`/media/ssd2/其他/已刮削` 加到**电影目录**。这一层是“一个 `.strm` + 同名 `.nfo`，很多片放在同一个文件夹”的平铺结构，
  CSF 按文件名找 nfo，能正常识别，不需要一个片子一个文件夹。
- 连续剧目录：`/media/hdd4/电视剧`、`/media/hdd4/动漫` 等

**路径映射（只有“手动”模式才需要）**

默认的「自动（按 IMDB ID 匹配）」模式不用填映射。如果要用手动模式，把
`emby_settings.movie_paths_mapping` / `series_paths_mapping` 按下面的关系填
（键是 CSF 路径，值是 Emby 路径）：

```json
{
  "/media/hdd1": "/data/hdd1/media",
  "/media/hdd2": "/data/hdd2/media",
  "/media/hdd3": "/data/hdd3/media",
  "/media/hdd4": "/data/hdd4/media",
  "/media/ssd1": "/data/ssd1/media",
  "/media/ssd2": "/data/ssd2/media"
}
```

> 如果要对接的是 `emby2`（28096），它只挂了两个 SSD 卷，映射里也只需要
> `/media/ssd1`、`/media/ssd2` 两条。

**strm 相关的开关**

- 「进阶配置 → 校正字幕时间轴」对 `.strm` 无效，程序会直接跳过（见 `PATCHES.md`），
  开着也不会把任务判失败，但没必要为它开。
- 内置字幕轨探测同样对 `.strm` 无意义：strm 的音视频流在网盘那一侧，本地没有。

## 五、排错

| 现象 | 原因 / 处理 |
|---|---|
| strm 影片扫不进视频列表 | 确认镜像是本仓库构建的（带 strm 补丁）；旧镜像会把 `.strm` 当成小于 1000 字节的垃圾文件跳过 |
| 字幕写不进去 | `PUID/PGID` 与 Emby 一致为 `0:0`；宿主媒体目录权限是 `770 root:root`，用非 root 会写失败 |
| Emby 里看不到新字幕 | Emby 需要刷新媒体库条目；在 CSF「媒体库设置」里开启下载完成后通知刷新 |
| 首轮扫描很久 | 六个媒体目录、上万条目，属正常；可在「任务」页看进度 |
| 19037 端口 | WebUI 列表的封面图用，别映射到公网 |
