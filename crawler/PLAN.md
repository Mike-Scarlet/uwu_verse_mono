# crawler 待办

状态快照（2026-12-12）：**fetch → parse → resolve（含封面抓取）全链路已走通**——
fantia 两帖（公告帖 + タイムシート帖）验证完毕：登录（轮询自动续）→ 登录态 fetch →
离线 parse（JSON-LD + Quill 正文 + body_links）→ resolve（dlsite 作品页 Product
结构化数据 → 媒体/圆名/价格/封面入库，封面本体落 data/dlsite/images/）。
pytest 20 个全绿。决策见 D47-D50、D53。
硬结论三条：**fantia 匿名连全年齢帖的正文都拿不到（登录是硬需求）**；
**标题以商店页为准，不用创作者加工版**；**商店页对被限 IP 只给占位图——出口 IP
影响内容完整性，抓不到图先换出口**。

## 已完成

- 骨架：多站 adapter、sqlite 状态机（post 0-6/-1/-2；media 0/1/-1）、无人值守登录壳
- fantia：consts / fetch / parse / store / login / creators（钩子留缝）
- dlsite：consts / fetch / parse（Product JSON-LD 打底，合成中性 fixture 单测）
- resolve：`scripts/resolve_post.py`——商店域名匹配 → 开商店页 → medias 表登记；
  封面本体抓取（Product LD image[0]，浏览器页取字节，落 data/dlsite/images/，
  幂等跳过）；零媒体帖 → stat 6 deferred（= D10 的 todo，已用公告帖实测）
- is_r18 / media_guess 已删（D53）：标题以商店页为准，站内不做 R18 评级

## 下一步（顺序按依赖排）

1. **R18 帖抓取扩样本**：多抓几发不同形态的帖（档位分节、付费墙、合集帖——一个
   post 带多个商店链接）验证 resolve 的多候选路径；付费档位入哪些是运营决策
2. **fanclub collect**：翻 `/fanclubs/287291/posts?page=N` 全量落 meta（批量纪律：
   先报数量）；列表卡「更新」时间戳做增量信号
3. **创作者钩子**：287291 ミラ的「タイムシート一覧表」索引帖（post 1464630）专项
   解析，`sites/fantia/creators.py` 的 HOOKS 留好了缝
4. **submit 契约**：爬虫交什么（post/媒体/圆三层数据怎么映射五记录）、怎么认证给
   Go——跟写侧设计一起定（架构文档 §12 挂起），之后补 stat submitted 流转
5. **Fanbox / Patreon adapter**：等 fantia 全链路跑通再铺（Fanbox 是 SPA，数据形状
   单独看）
