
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
        "url": "https://www.dlsite.com/maniax/work/=/product_id/RJ01234567.html",
    })
    row = store.get("dlsite:RJ01234567")
    assert row.stat == int(MediaStat.RESOLVED)
    assert row.title == "テスト作品"
    assert row.circle_name == "テストサークル"
    assert row.price == "1072" and row.currency == "JPY"


def test_register_idempotent(tmp_path):
  """重复登记（同作品被多个 post 引用）只刷 last_seen，不冲掉已回填字段"""
  with _mstore(tmp_path) as store:
    store.register("dlsite", "RJ01234567", "u1")
    store.save_resolved("dlsite:RJ01234567", {"platform": "dlsite", "code": "RJ01234567", "title": "t"})
    store.register("dlsite", "RJ01234567", "u2")
    row = store.get("dlsite:RJ01234567")
    assert row.stat == int(MediaStat.RESOLVED) and row.title == "t"


def test_failure_and_pending_queue(tmp_path):
  with _mstore(tmp_path) as store:
    store.register("dlsite", "RJ00000001", "u1")
    store.register("dlsite", "RJ00000002", "u2")
    store.mark_failed("dlsite:RJ00000002")
    keys = sorted(m.media_key for m in store.pending_resolve())
    assert keys == ["dlsite:RJ00000001", "dlsite:RJ00000002"]   # PENDING + 失败都可重试
