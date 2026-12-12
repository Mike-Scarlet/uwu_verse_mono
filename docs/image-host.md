# uwuverse 图床方案

状态：全部点头（2026-12-12），已升进 architecture.md 的决策表（D54）。同日二次拍板：爬虫直连图床（原「经 Go 转交」，D54 跟着改）。实现方案见第 11 节，动工时点等站长发话。最后更新：2026-12-12。

缩略图的大方向在 [architecture.md](architecture.md) 里已经定了：文件本体放图床，库里只存 key，图床域名进 Go 的配置（D9、D31）。契约里也已经有 `thumbnail_url`：媒体卡片和媒体块都带，可空，值是 Go 拼好的完整地址（`openapi/openapi.yaml`，2026-12-12）。这份文档把文件怎么存、怎么进图床、怎么实现展开。

表结构不用动，`media.thumbnail_key` 这一列已经在了。这里的缩略图指媒体的封面，人工贴图（公告、截图）是另一个需求，不在范围内。

## 1. 已经点头的

2026-12-12 在对话里定的，已升进 architecture.md 的决策表（D54）。

- **自己搭，不装图床程序，也不用公共服务。** 图床只做三件事：存文件、发文件、记自己的账（第 12 条）。现成的图床程序自带用户、相册那一整套，图片的增删归它的界面管，在那里删一张，站上就少一张；上传方是程序不是人，这些用不上。
- **Cloudflare 的条款风险先不管，被限制了再改。** 文件在自己的服务器上，域名在 Go 的配置里，真被限制时改的是 DNS 和 Caddy 那一段，文件和库都不用动。依据见第 12 节。

## 2. 总览

```
图床那台机器（自成一体）
  图床服务：上传接口（内部，令牌）＋ 发文件 ＋ sqlite ＋ 图片目录

写
  爬虫 ──resolve 阶段已落盘的封面──Pillow──► 成品 WebP
  爬虫 ──POST /upload（令牌）──► 图床服务：校验、算 key、落文件、记 sqlite
  爬虫 ──submit（带 thumbnail_key）──► Go ──► PostgreSQL

读
  Go 读接口 ── 完整地址 {IMAGE_BASE_URL}/{key} ──► Nuxt 页面
  浏览器 ──► 图床域名 ──► Caddy 反代 ──► 图床服务 ──► 文件
```

图床和后端的联系只剩一条约定：主库里的 key，在 `{IMAGE_BASE_URL}/{key}` 能取到。其余各管各的。

## 3. 默认方案

已全部点头（2026-12-12，记录在第 8 节）。

| # | 事项 | 方案 | 理由 |
|---|---|---|---|
| 1 | key | 图床服务收图时算 key：文件内容的 SHA-256，前两位做子目录，形如 `ab/cdef….webp`。固定资源可以指定 key，样例数据的 `thumbs/ssis-001.jpg` 就是这种。主库把 key 当不透明的字符串，原样存、原样拼地址 | 同一张图重复提交只存一份，爬虫重跑、重交不会多出文件，和状态机的幂等是一条线。换图就是换地址，页面缓存和浏览器缓存都不用清。 |
| 2 | 写入方 | 写图床的只有图床服务。爬虫直连上传（二次拍板，原经 Go 转交） | 爬虫也是自家程序，直连让整条图床线不依赖 submit 契约，可以先行。以后浏览器侧（后台、创作者账号）传图经 Go 转交，是第二条路，图床接口不变。 |
| 3 | 规格 | 上传的是成品静图：宽高都不超过 640，单张不超过 512 KiB，格式认 WebP、JPEG、PNG。图床服务只验不加工，验不过就拒 | 校验放在图床，它保证的是自己库里的东西。只用解码就够，不用 cgo。格式的理由见表下。 |
| 4 | 上传入口 | 图床自己的 `POST /upload`（内部接口，令牌认证），不进 `openapi/openapi.yaml`——那份契约是前端和 Go 之间的。先上传拿到 key，再带着 key 去 submit | submit 还是纯 JSON。图传失败不拖累整条提交：媒体照收，缩略图留空，这个边界本来就有（D39）。 |
| 5 | 记账的次序 | 图床先落文件，后记自己的账；主库最后才写。submit 里的 key 在图床里不存在时，按缺缩略图处理 | 图床的账上不会有没有文件的行，主库里不会出现指向不存在的图的 key。多出来的孤儿文件无害，v1 不清理。 |
| 6 | 存储 | 图床那台机器上就是一个图片目录加一个 sqlite 文件，都由图床服务管。Go 那边没有存储驱动，只要 `IMAGE_BASE_URL` | 读写和记账放在一处。不走 S3 协议，也就没有 S3 的选型，也不看 Go 和图床是否同机。 |
| 7 | 读 | `GET {IMAGE_BASE_URL}/{key}`，公开可读，不鉴权，不做防盗链。响应带 `Cache-Control: public, max-age=31536000, immutable` | 缩略图本来就是公开页面上的内容。内容不变，才敢让缓存存一年。 |
| 8 | 前端 | 直接用 `<img>`，懒加载，放进固定宽高比的盒子里，缺缩略图时显示占位。不引入 `@nuxt/image` | 图在入库时已经是成品，请求时没有事要它做。盒子定了宽高比，接口不用返回宽高，页面也不会跳。 |
| 9 | 开发环境 | 本机也起一个图床服务，目录和 sqlite 不进 git。`dev-db.sh` 灌完数据后，按库里的 key 生成占位图，走图床的上传接口 | 两台开发机只要有 Go 就能跑，不用起 S3，也不用起 Caddy。占位图走上传接口，图床的账才是全的。 |
| 10 | 备份 | 图床自己备份：sqlite 和图片目录在同一台机器上，打成一份，走 D43 那条管道（age 加密，传 R2 私有桶） | 各管各的，备份和恢复才能各做各的。sqlite 用它自带的备份接口取一致的快照，不用停服务。 |
| 11 | v1 不做 | 不存原图，不做多尺寸，不删文件 | 以后要给卡片加小图，从已存的那张再派生。不删，主库里的引用就不会失效。 |
| 12 | 图床的账本 | 图床自己记，用 sqlite：key、大小、宽高、格式、上传时间、上传方、源地址 | 图床和主库不在一台机器上（D9），各管各的。主库记的是谁用哪张图，图床记的是自己有哪些文件，两本账记的不是一件事。 |

**为什么是 WebP，由上传方编。** 标准库编不了 WebP，`golang.org/x/image` 里也只有解码器，所以编码不放在 Go。解码器是够用的：`DecodeConfig` 只读文件头就能拿到尺寸，`Decode` 能完整解一遍。同一画质下 WebP 比 JPEG 小三成左右，还带透明通道。

**这样做的代价。** 规格写进了契约，上传方负责做对，图床只负责拦错，不会再替它修。图床存的是上传方编的字节：Pillow 的 EXIF、XMP、ICC 都要显式传参才写进文件，爬虫不传就是干净的；以后有不可信的上传方，再加一道文件块白名单。

**为什么图床自己记账，用 sqlite。** 同一天先说过图床不另起库、要记账记在主库，站长指出两边不在一台机器上，改了过来。各管各的是说：两本账谁也不是谁的副本。好处在出事的时候看得见：图床丢了，主库的引用还在，照着引用重抓补传；主库丢了，图还在，只是暂时没人用。sqlite 够用：图床上只有图床服务一个进程写，一次提交也就几张图，几万行，PostgreSQL 的并发和权限在这里用不上。

**两边怎么对得上。**

- 图床 v1 只增不删，所以主库里的引用不会失效。
- 以后要清理，主库把还在用的 key 全量发给图床，图床对着自己的 sqlite 清。
- 两边各自备份、各自恢复，互不依赖。

## 4. 写入流程

1. 爬虫在 resolve 阶段把封面本体取回并落盘，扩展名跟源地址走。取不到记成 `thumb_failed`，不算抓取失败，以后可以只补图。这一步已经有了。
2. 爬虫把落盘的图做成成品：摆正 EXIF 方向，缩到宽高都不超过 640，只缩不放，编成 WebP。这一步还没有。用 Pillow，是纯逻辑，拿图片 fixture 单测。
3. 爬虫带令牌调图床的 `POST /upload`。上传认证已定（图床令牌），不再等 submit 契约。
4. 图床服务先读全量查大小上限（超 512 KiB 拒），再只读文件头查格式和尺寸（不是 WebP/JPEG/PNG、任一边超 640 拒），然后完整解码一遍确认能解。都过了才算 key。
5. key 已存在就跳过写入；没有就先落文件，再记一行 sqlite。返回 key。
6. 爬虫把 key 记进解析结果，随 submit 交给 Go。
7. Go 写主库前用 `HEAD {IMAGE_BASE_URL}/{key}` 核对，404 就按缺缩略图处理。核对走公开读，Go 不需要图床的令牌。

爬虫侧的步骤到时写进 `crawler/PLAN.md`，Pillow 进 `crawler/requirements.txt`，版本到做的时候钉。

## 5. 图床服务

自写的一个小程序，运维件照 D42 那一套配齐。

| 接口 | 做什么 |
|---|---|
| `POST /upload` | 内部接口，认上传令牌。multipart 传一个文件，可以带指定的 `key` 和 `source_url`，返回 `{key}` |
| `GET /{key}`、`HEAD /{key}` | 发文件，带一年的 immutable 缓存头。公开 |
| `/health` | 真探 sqlite 和图片目录 |

sqlite 默认的一版，字段可以改：

```sql
CREATE TABLE image (
    key         text PRIMARY KEY,  -- 内容哈希；固定资源用指定的名字
    bytes       integer NOT NULL,
    width       integer NOT NULL,
    height      integer NOT NULL,
    format      text NOT NULL,     -- webp / jpeg / png
    uploaded_at integer NOT NULL,  -- unix 秒
    uploaded_by text NOT NULL,     -- crawler / seed / 以后的后台和创作者账号
    source_url  text               -- 源地址，可缺。丢了重抓时用得上
);
```

## 6. 读

对外只承诺一件事：`GET {IMAGE_BASE_URL}/{key}` 返回文件，带一年的 immutable 缓存头。缓存头由图床服务自己加，开发和线上是同一份代码。线上是图床那台机器的 Caddy 反代给图床服务（D41），不用另写 `file_server` 那一段。Cloudflare 边缘对图片扩展名默认会缓存。

## 7. 配置

| 归谁 | 变量 | 用途 | 开发 |
|---|---|---|---|
| Go | `IMAGE_BASE_URL` | 拼完整地址（D31）；submit 核对 key 也用它 HEAD | `http://127.0.0.1:8090` |
| 爬虫 | `IMAGE_HOST_URL`、`IMAGE_HOST_TOKEN` | 上传目标和令牌。令牌只进 `.env`（D44） | 同 8090，随便填一个 |
| 图床服务 | `IMGHOST_ADDR` | 监听地址 | `127.0.0.1:8090` |
| 图床服务 | `IMGHOST_DIR`、`IMGHOST_DB` | 图片目录和 sqlite 文件，放一起，不进 git | 仓库下 `imghost/data/` |
| 图床服务 | `IMGHOST_TOKEN` | 上传令牌，和爬虫那边的一致 | 同上 |

线上各机各有一份 `.env`，令牌的值要一致。加的时候按 AGENTS.md 的三段式透传；compose 的 `environment` 归部署那一步（D41），到时一起补。

## 8. 点头记录

第 3 节十二条已全部点头（2026-12-12）。其中这几条是明确拍的：

1. **上传方直接交 WebP，图床只验不加工**（第 3 条）。站长提的。
2. **图床自己记账，用 sqlite**（第 12 条）。站长提的，理由是两边不在一台机器上，各管各的。
3. **`dev-db.sh` 生成的占位图走图床的上传接口**（第 9 条）。
4. **图床服务的代码单独一个顶层目录（`imghost/`）、单独一个 Go module**，D26 已经加了这一行。它部署在另一台机器上，依赖（sqlite 驱动）也不该带进主站的接口。
5. **爬虫直连图床**（同日二次拍板，改掉早先的「经 Go 转交」，D54 跟着改）。站长的原话是「图床和实际的后端没有特别大的联系」——两边的联系只剩第 2 节末尾那一条约定。第 2、4 条跟着改成了直连的写法。

其余按默认走。

## 9. 放进 MVP 的哪一步

图床线自己走（第 11 节的实现方案），和 MVP 的交点只有两处：第 4 步 Go 拼 `thumbnail_url`，第 5 步前端 `<img>`。不再依赖 submit 契约。

## 10. 挂起的

- **部署拓扑**（architecture.md 第 12 节挂起的那一项）：图床那台机器按 D41 怎么部署，备份怎么接进 D43 的管道。
- **submit 契约**：payload 里 `thumbnail_key` 的格式。上传认证已定（图床令牌），不再归它管。
- **图床服务的选型**：已定（2026-12-12，第 1–2 步动工时钉进 AGENTS.md）——sqlite 驱动用 modernc.org/sqlite v1.64.0（不带 cgo，WAL），WebP 解码用 golang.org/x/image v0.49.0；本机跑法 `cd imghost && go run .`。

## 11. 实现方案

2026-12-12 成文，同日第 1–2 步完成：`go test` 全绿（同图两次同一 key、只一行一文件、坏 key 404、缓存头在；三种格式过、超 640／超 512 KiB／假图拒、令牌错 401），本机真跑一遍过了 health、上传、发文件。3–4 碰 `crawler/`，注意和进行中的 resolve 工作错开；5–6 等第 4 步。用到的版本已钉进 AGENTS.md「本步钉死的版本」。

### 11.1 模块

`imghost/` 单独一个 Go module（`github.com/mike-scarlet/uwuverse-imghost`，对齐 backend 的命名）：

```
imghost/
  main.go               装配：配置、slog、panic 恢复、请求日志、优雅退出——照 backend/main.go 的模式抄
  internal/store/       文件落盘：Put / Has / Open，key 当相对路径
  internal/catalog/     sqlite 账本：Insert / Has
  internal/imgcheck/    文件头探测（DecodeConfig）＋完整解码＋上限校验＋算 key
  internal/httpapi/     POST /upload（令牌）、GET/HEAD /{key}、/health
```

各层单测放各自包里。依赖两个，都不带 cgo：`modernc.org/sqlite`（驱动）和 `golang.org/x/image`（WebP 解码）。sqlite 开 WAL。

### 11.2 接口

内部服务，错误回简单 JSON（`{"error": "…"}`），不套 D46 的业务码——那是站点接口的约定。

| 接口 | 认证 | 行为 |
|---|---|---|
| `POST /upload` | Bearer 令牌 | multipart 的 `file` 字段；可选 `key`（固定资源，占位图用）、`source_url`、`uploaded_by`（缺省记 crawler，账本第 7 列要它）。回 `{"key"}`。400 multipart 坏／指定的 key 不合法，401 令牌错，413 超大小，415 不是图／解不开／超 640 |
| `GET`、`HEAD /{key}` | 公开 | 命中回文件，带一年 immutable 缓存头，`Content-Type` 按扩展名；没命中 404 |
| `/health` | 公开 | sqlite `SELECT 1` ＋ 目录可写 |

key 的形状只认两种：内容哈希 `ab/<64位十六进制>.<ext>`，固定名 `thumbs/<名>.<ext>`（只给占位图）。其余一律 404——路径穿越（`..`、绝对路径）被这一条挡死。

### 11.3 一次上传的内部次序

令牌 → 读全量（超 512 KiB 拒）→ `DecodeConfig` 拿格式和尺寸（三种格式之外、任一边超 640 拒）→ 完整 `Decode` 一遍（防解一半的坏文件）→ 算 SHA-256 → 账上已有就跳过写入 → 先落文件、后记 sqlite → 回 key。带指定 key 的（占位图）覆盖旧文件，账上 UPSERT。

### 11.4 爬虫侧

1. **编图**：Pillow 摆正 EXIF、等比缩到宽高不超过 640（只缩不放）、编 WebP（quality 80）。纯逻辑，fixture 单测。Pillow 进 `crawler/requirements.txt`。
2. **上传**：`crawler/config.py` 加 `IMAGE_HOST_URL`、`IMAGE_HOST_TOKEN`（值进 `.env`，不进 git）。resolve 之后、submit 之前接一步：本地有封面就编图上传，key 记进解析结果。取不到、编不了、传不上都不挡 submit；`thumb_failed` 的补图重试路径照旧。
3. **批量纪律不新增**：上传跟帖走，一次一张，没有新的批量操作。

### 11.5 dev 与读侧接入

- **占位图生成器**放 `backend/cmd/seedthumbs`（backend module 已有 pgx，imghost 不为这个拉依赖）：读主库 `media.thumbnail_key` 非空的行，逐个生成确定性占位 JPEG，带指定 key POST 给图床。重跑幂等。
- **`dev-db.sh`** 在灌完数据后调它（`go run ./cmd/seedthumbs`）。前提是本机图床在跑（`go run ./imghost`，监听 127.0.0.1:8090），跑法写进 AGENTS.md。
- **Go 读侧**（第 4 步顺带）：`IMAGE_BASE_URL` 进配置，拼 `thumbnail_url`；submit 将来核对 key 用 HEAD 公开地址就行。
- **杂项**：`.gitignore` 加 `imghost/data/`；`.env.example` 加爬虫和图床的变量；compose 的 `environment` 等部署那一步。

### 11.6 步骤与验收

| # | 做什么 | 做完的标志 |
|---|---|---|
| 1 | module 骨架＋store＋catalog＋发文件＋health | `go test`：同图传两次同一 key、只一行一文件；坏 key 404；缓存头在 |
| 2 | 校验＋`POST /upload`＋令牌 | `go test`：三种格式合格件过；超 640、超 512 KiB、假图（文本改扩展名）拒；令牌错 401 |
| 3 | 爬虫编图（Pillow） | pytest：输出宽高不超过 640；EXIF 横拍摆正；有损无损都能编 |
| 4 | 爬虫上传接线 | 对本机图床跑一帖：sqlite 有行、文件在、key 进解析结果；图床不可达时不挡流程 |
| 5 | seedthumbs＋`dev-db.sh` 接线 | `dev-db.sh` 一条命令跑完，GET 每个占位 key 都 200 |
| 6 | Go 拼 `thumbnail_url`（第 4 步）＋前端 `<img>`（第 5 步） | 照 MVP 两步各自的验收，缩略图从本机图床出 |

## 12. 依据

2026-12-12 查的。

- **Cloudflare 的 CDN 条款**：[服务条款页](https://www.cloudflare.com/service-specific-terms-application-services/)标的更新日期是 2026-09-28，里面没有成人内容的条款。保留了一条：用 CDN 大比例分发图片而没买相应的付费服务，有权限制。这是用抓取工具读的，主协议里的使用限制没核实。
- **Go 的 WebP 解码**：[`golang.org/x/image/webp`](https://pkg.go.dev/golang.org/x/image/webp)只有 `Decode` 和 `DecodeConfig` 两个函数，没有编码器，编码的提议见 [golang/go #45121](https://github.com/golang/go/issues/45121)。纯 Go 的编码器查到一个 [`SeriousBug/webp-go-pure`](https://github.com/SeriousBug/webp-go-pure)：MIT，README 自己写着能用 cgo 就用 libwebp，我看到的页面上没有正式 release。所以编码不放在 Go，校验只用解码。
- **Pillow 的 WebP**：[文档](https://pillow.readthedocs.io/en/stable/handbook/image-file-formats.html#webp)写着能读能写，要 libwebp 0.5.0 以上，`quality` 默认 80。EXIF、XMP、ICC 都是传了才写进文件。
