

from python_general_lib.database.sqlite3_wrap import Field, PySQLModel


@PySQLModel(initialize_fields=True)
class FantiaPostItem:
  """fantia post 记录，post_id 主键去重（D32：平台 post id 就是去重键）

  stat 生命周期（列表卡「更新」时间戳变新 -> 重抓 -> 重置回 FETCHED 重走全程）：
    0 = discovered  已发现（仅列表 meta：占位标题/投稿与更新时间；
                    MVP 无 collect，暂不产生，fanclub collect 阶段启用）
    1 = fetched     post 页已抓取保存（data/fantia/posts/{id}.html）
    2 = parsed      已解析（结构化 JSON 落 parsed/ 并回填行字段）
    3 = resolved    媒体识别完成（medias_json 已登记；零媒体的进 6）
    4 = submitted   解析结果已交 Go 后端（写侧契约定了才启用；终态）
    5 = out_of_scope 工况外（404 删帖等；终态）
    6 = deferred    resolve 没识别出媒体（= D10 的 todo，抓取侧管理，不进后端库）：
                    挂起非失败，规则补全后重跑收编
    -1 = fetch 失败  -2 = parse 失败
  """
  post_id: int = Field(primary_key=True)
  fanclub_id: int = Field(not_null=True, default=0)   # collect 时按来源列表页落库；parse 再用埋点 JSON 覆盖（同值）
  url: str = Field(not_null=True, default="")
  title: str = Field(not_null=True, default="")       # parse 阶段回填（DOM h1，干净标题）
  posted_at: str = Field(not_null=True, default="")   # JSON-LD datePublished，ISO 文本原样保留
  updated_at: str = Field(not_null=True, default="")  # JSON-LD dateModified，增量比较信号
  stat: int = Field(not_null=True, default=0)
  medias_json: str = Field(not_null=True, default="") # 引用的 media_key 列表 json（resolve 阶段写入）
  parsed_json: str = Field(not_null=True, default="") # parse 结果全量 JSON（产物另落 parsed/{id}.json）
  first_seen: float = Field(not_null=True)
  last_seen: float = Field(not_null=True)


@PySQLModel(initialize_fields=True)
class MediaItem:
  """媒体识别结果，跨站共享：media_key = "{platform}:{code}"（如 dlsite:RJ01680022）

  标题取商店页的权威数据（schema.org Product 结构化数据），不用创作者加工的
  标题（2026-12-12 定，D53）。stat 生命周期见下方 stat 字段 docstring
  （0/1/2/3/-1/-2）。
  """
  media_key: str = Field(primary_key=True)
  platform: str = Field(not_null=True, default="")    # dlsite / fanza / steam ...
  code: str = Field(not_null=True, default="")        # 平台作品码（RJ01680022 等）
  url: str = Field(not_null=True, default="")         # 干净作品页地址（affiliate 由 Go 拼）
  title: str = Field(not_null=True, default="")       # 商店注册原名（Product.name）
  circle_name: str = Field(not_null=True, default="") # 圆名 = 媒体创作者名
  circle_url: str = Field(not_null=True, default="")  # 圆 profile 页
  price: str = Field(not_null=True, default="")       # 商店标价原样（如 "1072"）
  currency: str = Field(not_null=True, default="")    # 如 "JPY"
  thumb_url: str = Field(not_null=True, default="")   # 商店主图 URL（Product LD image[0]）；
                                                      # 本体落 data/dlsite/images/，进图床是 submit 前的事（D9/D31）
  webp_key: str = Field(not_null=True, default="")    # 图床成品 WebP key（ab/cdef….webp，D54）；
                                                      # 上传成功回填，submit 的 thumbnail_key 从它来。
                                                      # 本地库 ALTER 补列与 released_at 等同套路：
                                                      # python_general_lib 的 Initiate 对缺列自动
                                                      # ALTER TABLE ADD COLUMN，模型加字段即生效
  released_at: str = Field(not_null=True, default="")     # 販売日 ISO（LD 没日期，取作品情報表 DOM）
  work_formats: str = Field(not_null=True, default="")    # 作品形式 json 数组（["ボイス・ASMR"]…）
  file_formats: str = Field(not_null=True, default="")    # ファイル形式 json 数组（["WAV"]…）
  genres: str = Field(not_null=True, default="")          # ジャンル json 数组——tag 原型，提交侧映射
  stat: int = Field(not_null=True, default=0)
  """media stat 生命周期（2026-12-12 细分：封面失败单独成态，批量层按状态分支）：
    0  = pending            已登记候选，商店页未取
    1  = resolved           商店页已取 + 封面本体已落盘（终态）
    2  = resolved_no_thumb  商店页已取但商店没有封面（LD 只有占位图；合法终态，D39）
    3  = work_gone          作品页 404（下架/删除）：终态，不再重开页面；
                            对齐 post 侧 404 -> out_of_scope（2026-12-12 站长拍板）
    -1 = resolve_failed     商店页打不开/结构超规，可重跑
    -2 = thumb_failed       thumb_url 已入库但本体没抓到（常见于出口 IP 被限）；
                            只补图不重开作品页，批量层按它决定换出口重试
  """
  first_seen: float = Field(not_null=True)
  last_seen: float = Field(not_null=True)


@PySQLModel(initialize_fields=True)
class ScrapeMeta:
  """抓取元信息 kv（回填完成标志等，沿用 ScrapeAll 惯例）"""
  key: str = Field(primary_key=True)
  value: str = Field(not_null=True)
