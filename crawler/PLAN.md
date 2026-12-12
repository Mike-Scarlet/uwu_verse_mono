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
- 缓存优先（2026-12-12）：fetch/resolve 本地 HTML 命中不请求页面（`--refresh` 强制
  重抓），封面本体按盘上文件判、缺了只补图；全程离线时浏览器不启动——改解析方案
  重跑 parse/resolve 即可，零网络。商店页四字段入库：販売日/作品形式/ファイル形式/
  ジャンル（ジャンル是 tag 原型，提交侧映射）。状态库 fantia.db 改名 crawler.db
  （media 跨站共享，库不隶属任何一站）
- fanclub collect（2026-12-12，D49 collect 段落地）：collect_fanclub.py 列表翻页
  （缓存优先，rel=next 终止，页间 2s），287291 全量 9 页 162 帖落 stat 0；列表卡
  「更新」时间戳做增量信号（与 JSON-LD 归一到分钟精度比对，免秒级误报）。
  批量编排备好：fetch_fanclub_posts.py（dry-run 默认）+ parse_fanclub_posts.py
  （纯离线）
- **fanclub 全量抓解析完（2026-12-12）**：162 帖 fetch 162/162、parse 全量离线重出
  零失败。形态：159 帖可见文本节只有一个（页面本就按档位分节，内容节目录每帖
  1-5 节——2026-12-12 勘察修正，早期「无档位分节」的说法是只见到了可见文本节）、
  3 帖空正文（合法，非付费墙）、5 帖多作品帖（最多一帖 11 作品。2026-12-12 读
  正文确认：4 帖投票/征集（征集列表/投票结果公示×2/投票页本体）、1 帖真脚本
  合集帖 1489161；**8 个作品只出现在投票/征集帖里**——submit 按「非脚本帖不
  提交」挡住，media 行不回滚）。502 条正文链接
  域名普查：d***e.com 87（75 独立作品）/ fantia 商品 174（78 独立 product）/
  FANBOX 67 / 噪声（forms/UwU/SNS/帖内贴图）其余
- 创作者钩子 287291 落地：ミラ发帖模板化，钩子把 body_links 分桶进
  parsed['media_refs']（dlsite 作品 / FANBOX / 其余三桶）。fantia 商品链接每帖
  恰一个且 product_id 随帖不同；**站长拍板（2026-12-12）：ミラ的 fantia 商品
  `<a>` 一律跳过、不作媒体候选——决策只针对ミラ**，跳过的落 other 桶留档
  （82 帖 / 78 product，其中 23 帖只有商品没 d***e 链接，现在会正确落 deferred）。
  改钩子重跑 parse_fanclub_posts.py 即整体重出（队列默认含 stat 2）
- **resolve 全量落地（2026-12-12）**：75 个独立作品全部处理——70 resolved
  （封面本体全落 data/dlsite/images/）+ 5 work_gone（下架 404）。post 侧 70 帖
  收编 stat 3、92 帖 deferred（零 d***e 候选池：公告/周边/FANBOX-only，= D10
  池）、0 卡住。批量 resolve_fanclub_posts.py（dry-run 默认 / --limit 试跑 /
  收口 sweep / 候选全终态才收编）；每媒体逻辑抽到 sites/dlsite/resolve.py 单帖
  批量共用。**站长拍板：MediaStat.WORK_GONE = 3 终态**（下架不再重开页面，
  对齐 post 侧 out_of_scope）。曾遇 1 次 ERR_ABORTED 瞬时封面失败落 -2，
  重跑只补图即收编——补图路径实测通过
- **封面成品发布落地（2026-12-12，image-host.md §11 第 3 步，D54）**：70 张
  resolved 封面全部转成品 WebP（等比缩长边 <=640、quality 从高往低试到
  <=512 KiB、不写 EXIF/XMP/ICC）并直传本机图床，webp_key 回填 media 表
  （本地库由 python_general_lib 的 Initiate 自动 ALTER 补列，同 released_at
  套路）。纯逻辑 `uwu_crawler/cover_webp.py`（CoverDecodeError /
  CoverTooLargeError 明确异常）+ `uwu_crawler/imghost_upload.py`（标准库
  multipart，Bearer IMGHOST_TOKEN——与图床服务同一个变量同一个值，key 以
  图床响应为准）+ `scripts/publish_covers.py` 编排（dry-run 默认 / --execute /
  --limit，幂等：webp_key 在且成品在盘上就跳过；成品按 key 镜像落
  data/dlsite/webp/，单行失败不挡整批、重跑自动补）。70/70 上传成功，全部
  q=90 收敛、max 111 KiB / 560x420，GET 抽查可取回且无元数据；幂等复跑
  70/70 跳过、零上传请求。pytest 45 全绿（+13：转换/收敛/异常分支/multipart/
  上传错误分流）。Pillow==11.0.0 钉进 requirements 与根 AGENTS.md
- **帖级判定与脚本种类落地（2026-12-12，站长拍板：三档/短码/非脚本帖不提交）**：
  parse 新增四个字段——content_sections（内容节目录的节级档位：公開 / 0円档 /
  N円档 + locked；标签恒可见，判定不依赖登录态能看多深）、access 三档（free
  纯免费 52 / paid 纯付费 1 / mixed 免费加付费 84 / None 无内容节 25，爬虫只交
  数据，展示口径归后端）、script_kinds 短码清单（只从 L0/CYC/PST 选：tag 映射
  为主 funscript->L0 / A10ピストンSA->PST / A10サイクロンSA->CYC，不打 tag 的
  创作者走附件名兜底——裸 .funscript -> L0、{设备}_{作品}.csv 按设备映射、认不
  出的交空；播放器公告帖不走兜底，正文里的 funscript 字样是功能说明）、
  script_kind_unknown（清单外设备词 / 震动轴 vib/v0 token：上报不造码，批量
  parse 结尾打印；全量 162 帖实测 0 命中——UFO/V0 等词只出现在播放器更新公告
  正文里）+ is_script_post（=有短码，135 帖；投票/征集/公告 27 帖不算脚本帖）。
  plans 字段注释写明是 fanclub 侧栏档位表、不能拿来判帖。pytest 53 全绿
  （+8：三档分支/短码映射/清单外上报/播放器护栏）。162 帖 --include-resolved
  离线重出（parse 队列补 stat 6 deferred，挂起帖的 parsed_json 也带上新字段）
  + resolve 重跑收口，零网络，状态复原（70 resolved + 92 deferred）。顺手：
  D51 误引五处纠成 D53，readme「四段流水线」/config 过时注释更新

## 下一步（顺序按依赖排）

1. **submit 契约**：爬虫交什么（post/媒体/圆三层数据怎么映射五记录）、怎么认证给
   Go——跟写侧设计一起定（架构文档 §12 挂起），之后补 stat submitted 流转。
   collect → fetch → parse → resolve 已全量贯通（2026-12-12），数据底稿齐了；
   封面成品已先行发布进图床（media.webp_key 已回填），契约里的 thumbnail_key
   直接从它取；帖级判定就绪（access 三档 / script_kinds 短码 / is_script_post
   非脚本帖闸门，2026-12-12 拍板），submit 侧直接取用
2. **媒体范围后续决策**：fantia 商品页ミラ已拍板跳过（仅限ミラ）；其他创作者出现
   fantia 商品 / FANZA / Getchu 等新形态时再议进不进 MEDIA_SHOPS（D53 旋钮）
3. **索引帖正文专项**（可选）：2106102 类一覧表帖正文有 ~15 条目是纯文本（只 1 条
   带链接），钩子拿到了链接但文本条目要专项提取——作品多有自己的单帖，优先级低
4. **FANBOX adapter**：27 帖带 FANBOX 链接（PLAN 第 5 步，SPA 数据形状单独看）
