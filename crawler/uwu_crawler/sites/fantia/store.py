

import json
import os
import time
from enum import IntEnum
from typing import Optional

from python_general_lib.database.sqlite3_wrap.multiple_models_sqlite_database import \
    MultipleModelsSQLiteDatabase

from uwu_crawler.storage.models import FantiaPostItem, ScrapeMeta


class Stat(IntEnum):
  """post 处理状态机；重抓（重跑 fetch）即视为更新，重置回 FETCHED 重走全程。
  语义详见 storage/models.py 的 FantiaPostItem docstring（2026-12-12 重排：
  插入 resolved=3，媒体识别完成；deferred 从 5 挪到 6）"""
  DISCOVERED = 0    # collect 刚发现，仅列表 meta（MVP 无 collect，暂不产生）
  FETCHED = 1       # post 页已抓取保存
  PARSED = 2        # 已解析（parsed JSON 已落盘、行字段已回填）
  RESOLVED = 3      # 媒体识别完成（medias_json 已登记；零媒体的进 DEFERRED）
  SUBMITTED = 4     # 解析结果已交 Go 后端（写侧契约定了才启用；终态）
  OUT_OF_SCOPE = 5  # 工况外（404 删帖等；终态）
  DEFERRED = 6      # resolve 没识别出媒体（= D10 的 todo）：挂起非失败，
                    # 规则补全后重跑收编
  FETCH_FAILED = -1
  PARSE_FAILED = -2


class FantiaPostStore:
  """fantia 抓取状态落库：post_id 主键去重、stat 流转（仿 ScrapeAll sites/*/store.py）"""

  def __init__(self, db_path: str):
    os.makedirs(os.path.dirname(os.path.abspath(db_path)), exist_ok=True)
    self.db = MultipleModelsSQLiteDatabase(db_path, [FantiaPostItem, ScrapeMeta])
    self.db.Initiate()

  def __enter__(self) -> "FantiaPostStore":
    return self

  def __exit__(self, exc_type, exc, tb):
    self.close()

  # ---- fetch / parse / resolve 各阶段的取队与状态流转 ----

  def upsert_post(self, post_id: int, url: str, now: Optional[float] = None):
    """fetch 入口：新行插入 stat=FETCHED；已存在行（含 PARSED/RESOLVED/DEFERRED）
    重置回 FETCHED 重走 parse/resolve（重抓即视为更新，幂等可重跑）"""
    if now is None:
      now = time.time()
    if self.get_post(post_id) is None:
      self.db.InsertRecord(FantiaPostItem(
          post_id=post_id, url=url, stat=int(Stat.FETCHED),
          first_seen=now, last_seen=now), on_conflict="OR IGNORE")
    else:
      item = FantiaPostItem(post_id=post_id)
      item.stat = int(Stat.FETCHED)
      item.last_seen = now
      self.db.RecordFieldChanged(item, ["stat", "last_seen"])
    self.db.Commit()

  def get_post(self, post_id: int) -> Optional[FantiaPostItem]:
    return self.db.QueryOne(FantiaPostItem, where="post_id = ?", params=(post_id,))

  def commit(self):
    """显式落盘：攒批提交时由调用方在批尾调（sqlite 每次 COMMIT 一次 fsync，
    6057 卡逐条提交 ≈15 分钟，攒批后整批一次）"""
    self.db.Commit()

  def upsert_discovered(self, post_id: int, url: str, title: str = "",
                        posted_at: str = "", updated_at: str = "",
                        fanclub_id: int = 0,
                        now: Optional[float] = None,
                        commit: bool = True) -> str:
    """collect 入口（stat 0）：新行插入列表 meta；stat 0 旧行刷新列表 meta
    （列表标题是占位，「更新」时间戳变新是增量信号）；已过 collect 的行
    （stat>0）meta 不动——详情页字段比列表卡权威，只刷新 last_seen。
    fanclub_id 在 collect 时就落库（post 详情页地址里没有 club，只有列表页
    知道它出自哪家）——批量层按 club 分 fetch 队列靠这个字段；parse 阶段会
    用详情页埋点 JSON 的同值覆盖，两边天然一致。
    commit=False 跳过内部提交，攒批由调用方批尾 store.commit()（代价：批间
    被杀丢一批卡，重走缓存页即可补回）。同连接的后续读（get_post 对增量
    信号的比对）看得见未提交写，不受影响。
    返回 "new" / "refreshed" / "seen"。"""
    if now is None:
      now = time.time()
    cur = self.get_post(post_id)
    if cur is None:
      self.db.InsertRecord(FantiaPostItem(
          post_id=post_id, url=url, title=title, posted_at=posted_at,
          updated_at=updated_at, fanclub_id=fanclub_id,
          stat=int(Stat.DISCOVERED),
          first_seen=now, last_seen=now), on_conflict="OR IGNORE")
      if commit:
        self.db.Commit()
      return "new"
    if int(cur.stat) == int(Stat.DISCOVERED):
      item = FantiaPostItem(post_id=post_id)
      item.title = title
      item.posted_at = posted_at
      item.updated_at = updated_at
      item.fanclub_id = fanclub_id
      item.last_seen = now
      self.db.RecordFieldChanged(item, ["title", "posted_at", "updated_at",
                                        "fanclub_id", "last_seen"])
      if commit:
        self.db.Commit()
      return "refreshed"
    item = FantiaPostItem(post_id=post_id)
    item.last_seen = now
    self.db.RecordFieldChanged(item, ["last_seen"])
    if commit:
      self.db.Commit()
    return "seen"

  def pending_fetch(self) -> list[FantiaPostItem]:
    """collect 出的待抓队列（stat 0 discovered + -1 fetch 失败；wrapper 按主键
    升序 = 旧帖在前）。失败帖一起入队，重跑 fetch 才兑现「失败帖重跑自动补」——
    upsert_post 会把它重置回 FETCHED 重走；-1 且 HTML 已落盘的由缓存优先兜底跳过"""
    return self.db.QueryRecords(FantiaPostItem,
                                where="stat in (?, ?)",
                                params=(int(Stat.DISCOVERED), int(Stat.FETCH_FAILED)))

  def pending_parse(self, include_deferred: bool = False) -> list[FantiaPostItem]:
    """待解析的 post（FETCHED，页面已存本地，可离线重试）；
    include_deferred 连挂起帖一起取"""
    stats = [int(Stat.FETCHED)] + ([int(Stat.DEFERRED)] if include_deferred else [])
    marks = ",".join("?" for _ in stats)
    return self.db.QueryRecords(FantiaPostItem, where=f"stat in ({marks})", params=tuple(stats))

  def save_parsed(self, post_id: int, parsed: dict, stat: int = int(Stat.PARSED)):
    """parse 阶段写入：回填行字段 + parsed_json 全量"""
    item = FantiaPostItem(post_id=post_id)
    item.title = parsed.get("title") or ""
    item.posted_at = parsed.get("posted_at") or ""
    item.updated_at = parsed.get("updated_at") or ""
    item.fanclub_id = int(parsed.get("fanclub_id") or 0)
    item.parsed_json = json.dumps(parsed, ensure_ascii=False)
    item.stat = stat
    self.db.RecordFieldChanged(item, ["title", "posted_at", "updated_at",
                                      "fanclub_id", "parsed_json", "stat"])
    self.db.Commit()

  def mark_resolved(self, post_id: int, media_keys: list[str]):
    """resolve 完成：登记引用的 media_key 列表（json），媒体识别完成"""
    item = FantiaPostItem(post_id=post_id)
    item.medias_json = json.dumps(media_keys, ensure_ascii=False)
    item.stat = int(Stat.RESOLVED)
    self.db.RecordFieldChanged(item, ["medias_json", "stat"])
    self.db.Commit()

  def mark_fetch_failed(self, post_id: int):
    item = FantiaPostItem(post_id=post_id)
    item.stat = int(Stat.FETCH_FAILED)
    self.db.RecordFieldChanged(item, ["stat"])
    self.db.Commit()

  def mark_parse_failed(self, post_id: int):
    item = FantiaPostItem(post_id=post_id)
    item.stat = int(Stat.PARSE_FAILED)
    self.db.RecordFieldChanged(item, ["stat"])
    self.db.Commit()

  def mark_deferred(self, post_id: int):
    """resolve 没识别出媒体：挂起（= D10 的 todo，抓取侧管理），规则补全后重跑"""
    item = FantiaPostItem(post_id=post_id)
    item.stat = int(Stat.DEFERRED)
    self.db.RecordFieldChanged(item, ["stat"])
    self.db.Commit()

  def mark_out_of_scope(self, post_id: int):
    """工况外（404 删帖等）：终态"""
    item = FantiaPostItem(post_id=post_id)
    item.stat = int(Stat.OUT_OF_SCOPE)
    self.db.RecordFieldChanged(item, ["stat"])
    self.db.Commit()

  def close(self):
    self.db.Close()
