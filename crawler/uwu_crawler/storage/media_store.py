

import json
import os
import time
from enum import IntEnum
from typing import Optional

from python_general_lib.database.sqlite3_wrap.multiple_models_sqlite_database import \
    MultipleModelsSQLiteDatabase

from uwu_crawler.storage.models import MediaItem, ScrapeMeta


class MediaStat(IntEnum):
  """媒体行状态机（语义见 models.py MediaItem docstring）"""
  PENDING = 0             # 已登记候选，商店页未取
  RESOLVED = 1            # 商店页已取 + 封面本体已落盘
  RESOLVED_NO_THUMB = 2   # 商店页已取但商店没有封面（合法终态）
  RESOLVE_FAILED = -1     # 商店页打不开/结构超规，可重跑
  THUMB_FAILED = -2       # thumb_url 已入库但本体没抓到：只补图可重试


# 终态集合：resolve 跑到这两态就跳过，不再开页面（IntEnum 类体内挂不了元组，放模块级）
MEDIA_DONE_STATS = (MediaStat.RESOLVED, MediaStat.RESOLVED_NO_THUMB)


class MediaStore:
  """媒体识别结果落库：media_key 去重、stat 流转（同一库与 FantiaPostStore 共存，
  CREATE TABLE IF NOT EXISTS，各自 Initiate 各自的表）"""

  def __init__(self, db_path: str):
    os.makedirs(os.path.dirname(os.path.abspath(db_path)), exist_ok=True)
    self.db = MultipleModelsSQLiteDatabase(db_path, [MediaItem, ScrapeMeta])
    self.db.Initiate()

  def __enter__(self) -> "MediaStore":
    return self

  def __exit__(self, exc_type, exc, tb):
    self.close()

  def get(self, media_key: str) -> Optional[MediaItem]:
    return self.db.QueryOne(MediaItem, where="media_key = ?", params=(media_key,))

  def register(self, platform: str, code: str, url: str, now: Optional[float] = None):
    """resolve 入口：新候选插入 stat=PENDING；已存在的只刷新 last_seen（幂等）"""
    if now is None:
      now = time.time()
    key = f"{platform}:{code}"
    if self.get(key) is None:
      self.db.InsertRecord(MediaItem(
          media_key=key, platform=platform, code=code, url=url,
          stat=int(MediaStat.PENDING), first_seen=now, last_seen=now),
          on_conflict="OR IGNORE")
    else:
      item = MediaItem(media_key=key)
      item.last_seen = now
      self.db.RecordFieldChanged(item, ["last_seen"])
    self.db.Commit()

  def save_resolved(self, media_key: str, parsed: dict, stat: int = int(MediaStat.RESOLVED)):
    """商店页解析完成：回填字段；stat 由调用方按封面结果给
    （图已落盘 RESOLVED / 无封面 RESOLVED_NO_THUMB / 本体没抓到 THUMB_FAILED）"""
    item = MediaItem(media_key=media_key)
    item.platform = parsed.get("platform") or ""
    item.code = parsed.get("code") or ""
    item.url = parsed.get("url") or ""
    item.title = parsed.get("title") or ""
    item.circle_name = parsed.get("circle_name") or ""
    item.circle_url = parsed.get("circle_url") or ""
    item.price = parsed.get("price") or ""
    item.currency = parsed.get("currency") or ""
    item.thumb_url = parsed.get("thumb_url") or ""
    item.stat = stat
    self.db.RecordFieldChanged(item, ["platform", "code", "url", "title",
                                      "circle_name", "circle_url",
                                      "price", "currency", "thumb_url", "stat"])
    self.db.Commit()

  def mark_thumb_ok(self, media_key: str):
    """补图成功：THUMB_FAILED -> RESOLVED（封面本体已落盘）"""
    item = MediaItem(media_key=media_key)
    item.stat = int(MediaStat.RESOLVED)
    self.db.RecordFieldChanged(item, ["stat"])
    self.db.Commit()

  def mark_resolved_no_thumb(self, media_key: str):
    """确定无封面（图片 URL 404 等）：THUMB_FAILED -> RESOLVED_NO_THUMB（合法终态）"""
    item = MediaItem(media_key=media_key)
    item.stat = int(MediaStat.RESOLVED_NO_THUMB)
    self.db.RecordFieldChanged(item, ["stat"])
    self.db.Commit()

  def mark_failed(self, media_key: str):
    item = MediaItem(media_key=media_key)
    item.stat = int(MediaStat.RESOLVE_FAILED)
    self.db.RecordFieldChanged(item, ["stat"])
    self.db.Commit()

  def pending_resolve(self) -> list[MediaItem]:
    """待处理的媒体：PENDING（没取过）+ RESOLVE_FAILED（页面失败）+ THUMB_FAILED（只补图）"""
    stats = (int(MediaStat.PENDING), int(MediaStat.RESOLVE_FAILED), int(MediaStat.THUMB_FAILED))
    marks = ",".join("?" for _ in stats)
    return self.db.QueryRecords(MediaItem, where=f"stat in ({marks})", params=stats)

  def close(self):
    self.db.Close()
