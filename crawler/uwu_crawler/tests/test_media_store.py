
from uwu_crawler.storage.media_store import MediaStat, MediaStore


def _mstore(tmp_path) -> MediaStore:
  return MediaStore(str(tmp_path / "test_media.db"))


def test_register_and_resolve(tmp_path):
  with _mstore(tmp_path) as store:
    store.register("dlsite", "RJ01234567", "https://www.dlsite.com/maniax/work/=/product_id/RJ01234567.html")
    row = store.get("dlsite:RJ01234567")
    assert row.stat == int(MediaStat.PENDING)
    assert row.code == "RJ01234567"

    store.save_resolved("dlsite:RJ01234567", {
        "platform": "dlsite", "code": "RJ01234567",
        "title": "テスト作品", "circle_name": "テストサークル",
        "circle_url": "https://www.dlsite.com/maniax/circle/profile/=/maker_id/RG01234567.html",
        "price": "1072", "currency": "JPY",
        "thumb_url": "https://img.dlsite.jp/modpub/images2/work/doujin/RJ01235000/RJ01234567_img_main.jpg",
        "url": "https://www.dlsite.com/maniax/work/=/product_id/RJ01234567.html",
    })
    row = store.get("dlsite:RJ01234567")
    assert row.stat == int(MediaStat.RESOLVED)
    assert row.title == "テスト作品"
    assert row.circle_name == "テストサークル"
    assert row.price == "1072" and row.currency == "JPY"
    assert row.thumb_url.endswith("_img_main.jpg")


def test_register_idempotent(tmp_path):
  """重复登记（同作品被多个 post 引用）只刷 last_seen，不冲掉已回填字段"""
  with _mstore(tmp_path) as store:
    store.register("dlsite", "RJ01234567", "u1")
    store.save_resolved("dlsite:RJ01234567", {"platform": "dlsite", "code": "RJ01234567", "title": "t"})
    store.register("dlsite", "RJ01234567", "u2")
    row = store.get("dlsite:RJ01234567")
    assert row.stat == int(MediaStat.RESOLVED) and row.title == "t"


def test_thumb_state_branches(tmp_path):
  """封面状态细分（D53）：-2 只补图可重试 -> 1；确定无图 -> 2 终态；终态不再进待办队列"""
  from uwu_crawler.storage.media_store import MediaStat

  def _parsed(thumb_url):
    return {"platform": "dlsite", "code": "RJ01234567", "title": "テスト作品",
            "thumb_url": thumb_url}

  with _mstore(tmp_path) as store:
    key = "dlsite:RJ01234567"
    store.register("dlsite", "RJ01234567", "u")

    # 图本体没抓到（如出口 IP 被限）：-2，字段已入库
    store.save_resolved(key, _parsed("https://img.example/x.jpg"),
                        stat=int(MediaStat.THUMB_FAILED))
    row = store.get(key)
    assert row.stat == int(MediaStat.THUMB_FAILED)
    assert row.thumb_url == "https://img.example/x.jpg"
    assert any(m.media_key == key for m in store.pending_resolve())

    # 补图成功：-2 -> 1，出队
    store.mark_thumb_ok(key)
    assert store.get(key).stat == int(MediaStat.RESOLVED)
    assert all(m.media_key != key for m in store.pending_resolve())

    # 补图时确认图真不存在（404）：-> 2 合法终态，同样出队
    store.mark_resolved_no_thumb(key)
    assert store.get(key).stat == int(MediaStat.RESOLVED_NO_THUMB)
    assert all(m.media_key != key for m in store.pending_resolve())


def test_failure_and_pending_queue(tmp_path):
  with _mstore(tmp_path) as store:
    store.register("dlsite", "RJ00000001", "u1")
    store.register("dlsite", "RJ00000002", "u2")
    store.mark_failed("dlsite:RJ00000002")
    keys = sorted(m.media_key for m in store.pending_resolve())
    assert keys == ["dlsite:RJ00000001", "dlsite:RJ00000002"]   # PENDING + 失败都可重试


def test_work_gone_terminal(tmp_path):
  """下架作品（404）-> stat 3 work_gone 终态（2026-12-12 拍板）：
  不再进待办队列，批量层算处理完毕（无页面数据也收编帖子）"""
  from uwu_crawler.storage.media_store import MEDIA_PROCESSED_STATS, is_processed

  with _mstore(tmp_path) as store:
    key = "dlsite:RJ00000003"
    store.register("dlsite", "RJ00000003", "u")
    store.mark_work_gone(key)
    row = store.get(key)
    assert row.stat == int(MediaStat.WORK_GONE)
    assert all(m.media_key != key for m in store.pending_resolve())  # 不再重试
    assert is_processed(row)
    assert int(MediaStat.WORK_GONE) in [int(s) for s in MEDIA_PROCESSED_STATS]
    assert not is_processed(None)
