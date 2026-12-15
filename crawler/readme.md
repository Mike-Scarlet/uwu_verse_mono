# uwuverse crawler

爬虫单开任务（D47-D50）。从 Fantia 等平台抓 funscript 创作者的 post，解析成结构化
JSON，为后续写侧（提交 Go 后端）的设计提供底稿。骨架沿用 ScrapeAll 的模式：
每站一个 adapter、五段流水线（collect → fetch → parse → resolve → submit，D49）、
sqlite 状态机、持久 profile 登录态。

## 目录

```
config.py           运行配置：代理、默认 fanclub、data 根、媒体商店域名表
scripts/            入口脚本
  login_fantia.py   人工登录一次写持久 profile（未登录自动弹窗、轮询自动续）
  collect_fanclub.py    fanclub 列表翻页（dry-run 默认，--execute 入库 stat 0）
  fetch_post.py     抓单个 post：整页 HTML 落盘 + 状态库登记
  fetch_fanclub_posts.py  批量 fetch discovered 队列（dry-run 默认，--execute）
  harvest_fanclubs.py   多创作者编排入口（2026-12-14 加）：单 Playwright 会话轮流
                        collect + fetch，把几家 fanclub 的 post HTML 囤进本地缓存；
                        两阶段先列表后帖子，全局共用一只温和间隔表；收 id 或地址，
                        dry-run 默认每家只翻第 1 页报数量
  parse_post.py     离线解析：HTML -> 结构化 JSON
  parse_fanclub_posts.py  批量离线解析（零网络，不触批量纪律；--include-resolved
                          重出 stat 3，之后需重跑 resolve 收口）
  resolve_post.py   媒体识别：正文商店链接 -> 开商店页取权威数据（D53）
  publish_covers.py 封面成品发布：WebP 转换 + 直传图床 + key 回填（D54，dry-run 默认）
  export_backfill.py  回灌导出：状态库 -> data/backfill.json（契约 docs/backfill.md，
                      零网络，dry-run 默认）
uwu_crawler/        核心包
  browser/          Playwright 会话（系统 Chrome + 持久 profile）与登录壳
  storage/          sqlite 模型与 store（post/media 两张状态表，语义见 docstring）
  sites/fantia/     fantia adapter：consts / fetch / parse / store / login / creators
  sites/dlsite/     dlsite adapter：consts / fetch / parse（Product JSON-LD 打底）
  cover_webp.py     封面成品转换纯逻辑（D54）：解码 -> 摆正 -> 缩到 640 -> WebP 收敛 512KiB
  export_backfill.py  回灌导出纯逻辑：筛选 + 字段映射（含 media_type 映射表），有单测
  imghost_upload.py 图床上传客户端（D54）：POST /upload，Bearer IMGHOST_TOKEN，回 key
  tests/            pytest（纯逻辑解析 + fixture，不碰浏览器不碰网络）
playground/         探查脚本（下划线前缀，使命完成就删）
data/               运行数据（gitignore）：HTML、解析 JSON、crawler.db
browser_session_*/  各站登录态 profile（gitignore）
```

## 运行

依赖 Python 3.12（版本钉在根 AGENTS.md「本步钉死的版本」）：

```
pip install -r requirements.txt
```

浏览器走系统安装的 Chrome（`channel: chrome`），不用 playwright 自带下载。

```
# 登录一次（登录过期重跑即可；窗口里登录+点年龄确认，完成后自动收尾）
python scripts/login_fantia.py

# 多家创作者一起囤：先每家翻完列表入库（stat 0，fanclub_id 落家），再逐家把
# discovered 队列抓成 HTML（stat 1）。单会话、全局温和间隔；dry-run 默认，
# --execute 真跑；中断重跑自动续（页和帖都缓存优先）
python scripts/harvest_fanclubs.py --execute https://fantia.jp/fanclubs/17183 12345

# 抓一个 post（登录是硬需求：匿名连全年齢帖正文都拿不到）
# 缓存优先：本地已有 HTML 就不请求页面（改解析方案时重跑 parse 即可），--refresh 强制重抓
python scripts/fetch_post.py --id 4363318

# 离线解析（纯本地零网络）-> data/fantia/parsed/{id}.json
# 含帖级判定（2026-12-12 拍板）：content_sections 节级档位 + access 三档
# （free/paid/mixed，展示口径归后端）+ script_kinds 短码（L0/PST/CYC，清单外
# 进 script_kind_unknown 上报不造码）+ is_script_post（非脚本帖不提交）
python scripts/parse_post.py --id 4363318

# 媒体识别（D53）：正文商店链接 -> 商店页取 Product 结构化数据 -> medias 表；
# 商店页同样缓存优先（封面本体按盘上文件判，缺了只补图）；零媒体的帖进 stat 6 deferred
python scripts/resolve_post.py --id 4346870

# 封面成品发布（D54 第 3 步）：stat 1 媒体的封面 -> 成品 WebP（长边 <=640、
# 单张 <=512 KiB，不写 EXIF/XMP/ICC）-> 直传图床 POST /upload -> webp_key 回填。
# 幂等：key 在账上且成品在盘上的行跳过；成品按 key 镜像落 data/dlsite/webp/。
# 图床用本机的（先 `cd imghost && go run .`），IMGHOST_TOKEN 与图床服务同一个值
python scripts/publish_covers.py                      # dry-run 报数量
python scripts/publish_covers.py --execute --limit 3  # 试传 3 张
python scripts/publish_covers.py --execute            # 全量

# 回灌导出（契约 docs/backfill.md）：状态库 -> data/backfill.json，后端
# cmd/backfill 拿去灌实验库。纯本地零网络，不触批量纪律；幂等，重跑结果一样。
# 帖子按 is_script_post 筛，下架/形式映射不出 media_type 的作品剪掉并报明细
python scripts/export_backfill.py             # dry-run 报明细（导出数/跳过/剪 key）
python scripts/export_backfill.py --execute   # 落盘 data/backfill.json

# 单测（纯逻辑 + fixture，不碰浏览器不碰网络）
python -m pytest uwu_crawler/tests -q
```

## 硬约束（全文见根 AGENTS.md「爬虫条款」）

- 网络取回全走浏览器页，不走裸 API 端点。
- 批量操作先报数量、经站长同意；跑量脚本默认 dry-run，`--execute` 才真跑。
- 并发默认 1 串行。
- `data/`、`browser_session_*/` 永不进 git；R18 页面 HTML 只落 `data/`，进库的
  fixture 用全年齢帖。

## 流水线与状态机

collect → fetch → parse → resolve → submit（D49）。当前 MVP 覆盖 fetch → parse →
resolve；collect（fanclub 翻页）和 submit（交 Go 后端，契约挂起在架构文档 §12）后续接。
状态机：0 discovered / 1 fetched / 2 parsed / 3 resolved / 4 submitted /
5 out_of_scope / 6 deferred（= D10 的 todo，识别不出媒体的挂起）/
-1 fetch 失败 / -2 parse 失败。
抓取默认缓存优先：本地 HTML 命中就不请求页面，`--refresh` 才强制重抓（重抓即视为
更新，重置回 1 重走 parse）。parse/resolve 的重跑是纯离线的，改解析方案不用重新请求。

## 创作者级解析钩子

某些创作者的特定 post 需要专项解析。注册在 `uwu_crawler/sites/fantia/creators.py`
的 `HOOKS`，按 fanclub_id 生效。287291 ミラ已落地（2026-12-12）：其发帖模板化，
钩子把 body_links 分桶进 `media_refs`（dlsite 作品 / FANBOX 帖 / 其余三桶；
fantia 商品 `<a>` 按站长拍板跳过、只落其余桶且仅限ミラ），默认字段不动；
改钩子后重跑 `parse_fanclub_posts.py` 即整体重出。
