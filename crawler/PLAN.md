# crawler 待办

状态快照（2026-12-11）：MVP 骨架已搭好并提交——多站 adapter 布局、sqlite 状态机、
无人值守登录壳、fantia 匿名 fetch 走通、纯逻辑 parse（JSON-LD 打底）。硬结论：
**fantia 匿名连全年齢帖的正文都拿不到，登录是硬需求**（D48）。

## 卡点（下一步，需要站长参与）

1. 登录：`python scripts/login_fantia.py`——窗口里登录 + 点年龄确认，轮询自动收尾
2. 登录态重抓 4363318：`python scripts/fetch_post.py --id 4363318`（这次应有完整正文）
3. 按真实 HTML 细化 `uwu_crawler/sites/fantia/parse.py` 的正文/档位/R18 提取
   （`playground/_inspect_html.py` 探查脚本可复用）
4. 真实 HTML 存 fixture：`uwu_crawler/tests/fixtures/fantia_post_4363318.html`
   （全年齢帖可进库，R18 页面 HTML 只留 data/），补解析单测，
   `python -m pytest uwu_crawler/tests -q` 跑绿
5. `python scripts/parse_post.py --id 4363318` 出第一份结构化 JSON
   （`data/fantia/parsed/`）——解析规则设计的底稿
6. 清理 playground 探查脚本（使命完成）

## 然后（顺序大致按依赖排）

- **R18 帖试抓**：`--id 4346870`。正文要账号加入对应 plan 才可见——入哪些档是运营决策
- **fanclub collect**：翻 `/fanclubs/287291/posts?page=N` 全量落 meta（批量纪律：先报
  数量）；列表卡「更新」时间戳做增量信号，变新重置 stat 重走
- **番号识别规则**：`media_guess` 现在只记录；规则定下来才能判 stat 5（= D10 的 todo）
- **创作者钩子**：287291 ミラ的「タイムシート一覧表」索引帖（post 1464630）专项解析，
  `sites/fantia/creators.py` 的 HOOKS 留好了缝
- **submit 契约**：爬虫交什么结构、怎么认证给 Go——跟写侧设计一起定（架构文档 §12
  挂起），之后补 stat 3 submitted 流转
- **Fanbox / Patreon adapter**：等 fantia 全链路跑通再铺（Fanbox 是 SPA，数据形状单独看）
