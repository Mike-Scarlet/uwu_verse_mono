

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
  PENDING = 0        # 已登记候选，商店页未取
  RESOLVED = 1       # 商店页已取，字段已回填
  RESOLVE_FAILED = -1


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

  def save_resolved(self, media_key: str, parsed: dict):
    """商店页解析完成：回填字段 + stat=RESOLVED"""
    item = MediaItem(media_key=media_key)
    item.platform = parsed.get("platform") or ""
    item.code = parsed.get("code") or ""
    item.url = parsed.get("url") or ""
    item.title = parsed.get("title") or ""
    item.circle_name = parsed.get("circle_name") or ""
    item.circle_url = parsed.get("circle_url") or ""
    item.price = parsed.get("price") or ""
    item.currency = parsed.get("currency") or ""
    item.stat = int(MediaStat.RESOLVED)
    self.db.RecordFieldChanged(item, ["platform", "code", "url", "title",
                                      "circle_name", "circle_url",
                                      "price", "currency", "stat"])
    self.db.Commit()

  def mark_failed(self, media_key: str):
    item = MediaItem(media_key=media_key)
    item.stat = int(MediaStat.RESOLVE_FAILED)
    self.db.RecordFieldChanged(item, ["stat"])
    self.db.Commit()

  def pending_resolve(self) -> list[MediaItem]:
    """待取商店页的媒体（PENDING + 失败可重试）"""
    stats = (int(MediaStat.PENDING), int(MediaStat.RESOLVE_FAILED))
    return self.db.QueryRecords(MediaItem, where="stat in (?,?)", params=stats)

  def close(self):
    self.db.Close()
