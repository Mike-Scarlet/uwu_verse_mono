

import json
import os
import time
from enum import IntEnum
from typing import Optional

from python_general_lib.database.sqlite3_wrap.multiple_models_sqlite_database import \
    MultipleModelsSQLiteDatabase

from uwu_crawler.storage.models import MediaItem, ScrapeMeta


class MediaStat(IntEnum):
  """媒体行状态机（语义见 models.py MediaItem stat 字段 docstring）"""
  PENDING = 0             # 已登记候选，商店页未取
  RESOLVED = 1            # 商店页已取 + 封面本体已落盘
  RESOLVED_NO_THUMB = 2   # 商店页已取但商店没有封面（合法终态）
  WORK_GONE = 3           # 作品页 404（下架/删除）：终态，不再重开页面（2026-12-12 拍板）
  RESOLVE_FAILED = -1     # 商店页打不开/结构超规，可重跑
  THUMB_FAILED = -2       # thumb_url 已入库但本体没抓到：只补图可重试


# 终态集合：resolve 跑到这两态就跳过，不再开页面（IntEnum 类体内挂不了元组，放模块级）
MEDIA_DONE_STATS = (MediaStat.RESOLVED, MediaStat.RESOLVED_NO_THUMB)
# 处理完毕集合（含下架）：work_gone 没有页面数据也算处理完，批量层判断帖子可否
# 收编用它（2026-12-12 站长拍板：下架终态，对齐 post 侧 404 -> out_of_scope）
MEDIA_PROCESSED_STATS = (MediaStat.RESOLVED, MediaStat.RESOLVED_NO_THUMB, MediaStat.WORK_GONE)


def is_processed(cur) -> bool:
  """该媒体行是否处理完毕（resolved 两态要有标题；work_gone 无页面数据也算）"""
  if cur is None:
    return False
  if cur.stat == int(MediaStat.WORK_GONE):
    return True
  return cur.stat in MEDIA_DONE_STATS and bool(cur.title)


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
    item.released_at = parsed.get("released_at") or ""
    item.work_formats = json.dumps(parsed.get("work_formats") or [], ensure_ascii=False)
    item.file_formats = json.dumps(parsed.get("file_formats") or [], ensure_ascii=False)
    item.genres = json.dumps(parsed.get("genres") or [], ensure_ascii=False)
    item.stat = stat
    self.db.RecordFieldChanged(item, ["platform", "code", "url", "title",
                                      "circle_name", "circle_url",
                                      "price", "currency", "thumb_url",
                                      "released_at", "work_formats",
                                      "file_formats", "genres", "stat"])
    self.db.Commit()

  def mark_thumb_ok(self, media_key: str):
    """补图成功：THUMB_FAILED -> RESOLVED（封面本体已落盘）"""
    item = MediaItem(media_key=media_key)
    item.stat = int(MediaStat.RESOLVED)
    self.db.RecordFieldChanged(item, ["stat"])
    self.db.Commit()

  def save_webp_key(self, media_key: str, webp_key: str):
    """成品 WebP 已上传图床：回填 webp_key（D54）。
    key 按内容 SHA-256 算，同内容同 key，重传天然幂等；源图变了（换封面重抓）
    key 会跟着变，以最后一次上传为准直接覆盖。"""
    item = MediaItem(media_key=media_key)
    item.webp_key = webp_key
    self.db.RecordFieldChanged(item, ["webp_key"])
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

  def mark_work_gone(self, media_key: str):
    """作品页 404（下架/删除）-> WORK_GONE 终态，不再重开页面（2026-12-12 拍板）"""
    item = MediaItem(media_key=media_key)
    item.stat = int(MediaStat.WORK_GONE)
    self.db.RecordFieldChanged(item, ["stat"])
    self.db.Commit()

  def pending_resolve(self) -> list[MediaItem]:
    """待处理的媒体：PENDING（没取过）+ RESOLVE_FAILED（页面失败）+ THUMB_FAILED（只补图）"""
    stats = (int(MediaStat.PENDING), int(MediaStat.RESOLVE_FAILED), int(MediaStat.THUMB_FAILED))
    marks = ",".join("?" for _ in stats)
    return self.db.QueryRecords(MediaItem, where=f"stat in ({marks})", params=stats)

  def close(self):
    self.db.Close()
