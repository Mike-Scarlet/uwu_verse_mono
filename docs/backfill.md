# 回灌实验：爬虫侧导出 → 实验库

爬虫的数据要进站点，正式通道是写侧接口（D49 的 submit，OpenAPI 契约，还没做）。这条是它的替身，
只为了实验：爬虫侧把 storage 里的结构化结果导出成一份 JSON，后端侧的灌库工具整库替换式灌进
本机实验库 `uwuverse_crawler`，然后用页面直接看真实数据长什么样。

- 实验库怎么来：`bash scripts/dev-db-crawler.sh`（见 README「本机跑起来」）。库里只有表结构，
  灌库每次整库替换，重灌几遍都干净；想推倒重来 `--reset`。
- 灌库工具在 `backend/cmd/backfill`（逻辑在 `backend/internal/backfill`，解析部分有单测；
  灌库本身不进 go test，靠真库实测）。
- 文件放哪由爬虫侧定，惯例 `crawler/data/backfill.json`（`data/` 不进 git，真实标题可以落）。
- 全字段样例（全年齢占位标题）：`backend/internal/backfill/testdata/valid.json`。

## 导出哪些

文件格式只管形状。挑哪些记录进文件是爬虫侧的事，规则写在这里，导出脚本照着做：

- **帖子按 `is_script_post` 筛，不按 stat。** stat 6 是 resolve 没识别出媒体。带商店链接的投票、
  征集帖，resolve 照样收编成 stat 3，和脚本帖是同一个状态。本机状态库里 stat 3 的 70 帖有 5 帖
  不是脚本帖，它们引用的 20 部作品里有 8 部没有任何脚本帖引用过——按 stat 挑，这 8 部会挂上
  一个空的脚本单元（2026-12-13 核）。
- **下架的作品不导出。** 爬虫侧 media 表里 stat 3（work_gone）的没有标题，导出来整份拒。
  `media[]` 只放 stat 1 / 2 的。一篇帖引用的作品里有下架的，从它的 `media_keys` 里去掉这个
  key；去掉之后媒体全没了的帖不导出。`media_keys` 里只能是 `media[]` 里有的 key。
- **`media_type` 按作品形式映射（2026-12-13 拍板）。** 形式标签里有「動画」算 `video`，只有
  「ボイス・ASMR」算 `audio`，两样都占算 `video`——動画优先，有视频的作品按视频算，视频本身
  带音轨。映射表就这两条：表外的形式标签（漫画/CG/游戏等，现状为零）不造类型，作品不导出、
  引用帖的 `media_keys` 剪掉并报出来，和下架作品同一路子；真出现新标签时人工看过再扩表。
  本机库实证（2026-12-13）：70 部里形式只有这两种（ボイス 54 / 動画 16），没有混合也没有表外。

## 文件格式

顶层三件：`version`（必须是 1）、`media[]`、`posts[]`。未知字段一律忽略，爬虫侧加字段不用等这边。
列表字段都是集合：完全相同的两项按一项算。

**media[]——一部作品**，爬虫侧一条 `MediaItem` 一条：

| 字段 | 必填 | 进哪张表 | 说明 |
|---|---|---|---|
| `key` | ✓ | （挂接用） | 就是爬虫侧的 `media_key`，形如 `dlsite:RJ01680022`；文件内唯一 |
| `title` | ✓ | `media.title` | 商店注册原名（D53） |
| `media_type` | ✓ | `media.media_type` | `video` / `audio`。按作品形式映射，规则见「导出哪些」；不设缺省值——真实数据约四分之三是语音，缺省成 `video` 多半是错的 |
| `thumbnail_key` | | `media.thumbnail_key` | 图床成品 key（爬虫侧 `webp_key`）；商店没封面就空，库里就是 NULL——合法，页面有缺图边界 |
| `circle.name` | ✓ | `media_creator.name` | 圆名；同名圆并成同一位创作者，各条作品上的 `homepage_url` / `aliases` / `platforms` 都并到这一位上 |
| `circle.homepage_url` | | `media_creator.homepage_url` | 同名圆给了不同的值时取先到的非空值，丢掉的报出来 |
| `circle.aliases` | | `media_creator_alias` | source 记 `crawler`，language 固定 `en`（v1 简化） |
| `circle.platforms[]` | | `media_creator_platform` | 平台身份（D33）：`platform` + `author_id` 缺了这一条不灌、报出来；`url` 可缺 |
| `aliases[]` | | `media_alias` | 同上，进媒体别名 |
| `genres[]` | | `tag` + `media_tag` | 原文进 `tag.name`；归一后相同的两个写法落到同一条 tag |
| `downloads[]` | | `media_download` | `platform` + `url` 缺了这一条不灌、报出来；`affiliate_url` 可缺——推广地址站长回填（D57），爬虫不造 |

**posts[]——一条投稿**，爬虫侧一条 `FantiaPostItem` 一条；导出哪些见上面「导出哪些」：

| 字段 | 必填 | 进哪张表 | 说明 |
|---|---|---|---|
| `url` | ✓ | `post.url` | |
| `platform` | ✓ | `post.platform` | |
| `platform_post_id` | ✓ | `post.platform_post_id` | 去重键（D32）；文件内 (platform, platform_post_id) 唯一 |
| `published_at` | | `post.published_at` | RFC3339；解析不了降级成 NULL 并报出来 |
| `is_paid` | ✓ | `post.is_paid` | 三档 access 判成是否付费（D55，含付费分节的都算，`mixed` 也是），爬虫判、这边只收。不设缺省值：缺省成 `false` 会把漏字段错当成免费帖 |
| `kinds[]` | | `script_unit_kind` | 脚本种类短码（D56）；清单外的码丢掉并报出来。一个单元下几条帖的种类不一样时取并集——单元记的是「提供了哪几种」 |
| `script_creator.platform` / `author_id` | ✓ | `script_creator_platform` | 同账号按 (platform, author_id) 认，Fantia 就是 fanclub id |
| `script_creator.name` | ✓ | `script_creator.name` | fanclub 名；拿不到就填 `fanclub {id}` 这类占位。同一账号的各帖给了不同的名字时取先到的，丢掉的报出来 |
| `script_creator.url` / `homepage_url` / `aliases` | | 相应列 | 同一账号的各帖并到同一位上，取法同名字 |
| `media_keys[]` | ✓ | （挂接用） | 帖子驱动哪些作品；每个 (脚本创作者 × 媒体) 生成一个 `script_unit`，post 在各单元下各挂一条——合集帖就是这么存的 |

帖子标题不收：`post` 表没有标题列，媒体标题以商店页为准（D53）。

## 校验和灌库行为

- **整份拒**（灌库工具退出非 0，什么都不灌；违例一次报全，不只报第一条）：版本不对；`media_type`
  或 `is_paid` 缺失、`media_type` 出枚举；key / (platform, platform_post_id) 重复；`media_keys`
  为空或引用悬空；必填缺失；平台身份自相矛盾——同一个平台账号挂在两个圆名下，或者一个圆在
  同一个平台上两个账号（库上一个账号只属于一位创作者，反过来一位创作者在一个平台上只有一个
  身份，D33）。这些是导出侧的 bug，修完再导。
- **降级并报出来**（照灌）：坏时间戳 → NULL；清单外的种类码 → 丢；`circle.platforms[]`、
  `downloads[]` 里缺必填项的那一条 → 丢；同一记录的同一字段给了不同的值 → 取先到的非空值；
  归一后才相同的别名（`SC1` 和 `sc 1`）→ 留先到的那条。真实数据会长成各种样子，这几类不该
  挡住整份。
- **整库替换**：先清空所有数据表再灌（`script_kind` 清单是站点定的基础数据，不动），一个事务
  包到底，失败回滚——实验库要么是上一份要么是这一份。id 从 1 重排。
- 同一份文件重复灌结果一样，当「重灌一遍」用就行。

## 怎么跑、怎么看

```bash
set -a; source <(tr -d '\r' < .env); set +a     # 工具读 CRAWLER_DATABASE_URL，不读 .env
cd backend && go run ./cmd/backfill -file ../crawler/data/backfill.json
```

工具会拒绝把 `CRAWLER_DATABASE_URL` 指到开发库同名库上。看页面：`bash scripts/dev-down.sh`
之后照 README「本机跑起来」单个起，后端那条把 `DATABASE_URL` 换成 `$CRAWLER_DATABASE_URL`；
缩略图走图床（爬虫的封面本来就在上面），`IMAGE_BASE_URL` 照旧。看完 `dev-up` 回开发库。

职责边界：爬虫侧只管导出这份 JSON；实验库、灌库工具、契约的这边一半归后端侧。契约改了
（加必填、改语义）两边各改各的半边，版本号留在 1，等到正式写侧契约把这条实验通道换掉。
