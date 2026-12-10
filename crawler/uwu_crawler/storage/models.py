

from python_general_lib.database.sqlite3_wrap import Field, PySQLModel


@PySQLModel(initialize_fields=True)
class FantiaPostItem:
  """fantia post 记录，post_id 主键去重（D32：平台 post id 就是去重键）

  stat 生命周期（列表卡「更新」时间戳变新 -> 重抓 -> 重置回 FETCHED 重走全程）：
    0 = discovered  已发现（仅列表 meta：占位标题/投稿与更新时间/R18 标；
                    MVP 无 collect，暂不产生，fanclub collect 阶段启用）
    1 = fetched     post 页已抓取保存（data/fantia/posts/{id}.html）
    2 = parsed      已解析（结构化 JSON 落 parsed/ 并回填行字段）
    3 = submitted   解析结果已交 Go 后端（写侧契约定了才启用；终态）
    4 = out_of_scope 工况外（404 删帖等；终态）
    5 = deferred    解析跑过但识别不出媒体（= D10 的 todo，抓取侧管理，不进后端库）：
                    挂起非失败，规则补全后重跑收编
    -1 = fetch 失败  -2 = parse 失败
  """
  post_id: int = Field(primary_key=True)
  fanclub_id: int = Field(not_null=True, default=0)   # parse 阶段回填（埋点 JSON 里有）
  url: str = Field(not_null=True, default="")
  title: str = Field(not_null=True, default="")       # parse 阶段回填（og:title 优先，headline 兜底）
  posted_at: str = Field(not_null=True, default="")   # JSON-LD datePublished，ISO 文本原样保留
  updated_at: str = Field(not_null=True, default="")  # JSON-LD dateModified，增量比较信号
  is_r18: int = Field(not_null=True, default=0)       # 0/1；选择器待真实 HTML 细化
  stat: int = Field(not_null=True, default=0)
  parsed_json: str = Field(not_null=True, default="") # parse 结果全量 JSON（产物另落 parsed/{id}.json）
  first_seen: float = Field(not_null=True)
  last_seen: float = Field(not_null=True)


@PySQLModel(initialize_fields=True)
class ScrapeMeta:
  """抓取元信息 kv（回填完成标志等，沿用 ScrapeAll 惯例）"""
  key: str = Field(primary_key=True)
  value: str = Field(not_null=True)
