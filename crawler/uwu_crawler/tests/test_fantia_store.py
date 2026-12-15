
import os

from uwu_crawler.sites.fantia.store import FantiaPostStore, Stat

# 状态机流转单测（纯 sqlite，不碰浏览器）；
# 解析单测见 test_fantia_parse.py（fixture = 真实抓下来的全年齢帖）。


def _store(tmp_path) -> FantiaPostStore:
  return FantiaPostStore(str(tmp_path / "test_fantia.db"))


def test_fetch_then_parse_flow(tmp_path):
  with _store(tmp_path) as store:
    store.upsert_post(1, "https://fantia.jp/posts/1")
    assert store.get_post(1).stat == int(Stat.FETCHED)

    store.save_parsed(1, {
        "title": "UwU Player v0.6.3 アップデート",
        "posted_at": "2026-12-07T23:17:20+09:00",
        "updated_at": "2026-12-07T23:18:27+09:00",
        "fanclub_id": 287291,
        "is_r18": False,
    })
    row = store.get_post(1)
    assert row.stat == int(Stat.PARSED)
    assert row.title == "UwU Player v0.6.3 アップデート"
    assert row.fanclub_id == 287291
    assert row.posted_at.startswith("2026-12-07")


def test_refetch_resets_to_fetched(tmp_path):
  """重抓即视为更新：PARSED/DEFERRED 行重置回 FETCHED 重走 parse"""
  with _store(tmp_path) as store:
    store.upsert_post(1, "https://fantia.jp/posts/1")
    store.save_parsed(1, {"title": "t", "fanclub_id": 2})
    assert store.get_post(1).stat == int(Stat.PARSED)

    store.upsert_post(1, "https://fantia.jp/posts/1")
    row = store.get_post(1)
    assert row.stat == int(Stat.FETCHED)
    # 解析产物字段保留（历史留档），stat 重走
    assert row.title == "t"


def test_failure_marks(tmp_path):
  with _store(tmp_path) as store:
    store.upsert_post(2, "https://fantia.jp/posts/2")
    store.mark_fetch_failed(2)
    assert store.get_post(2).stat == int(Stat.FETCH_FAILED)

    # 失败行重跑 fetch 恢复
    store.upsert_post(2, "https://fantia.jp/posts/2")
    assert store.get_post(2).stat == int(Stat.FETCHED)

    store.mark_out_of_scope(2)
    assert store.get_post(2).stat == int(Stat.OUT_OF_SCOPE)


def test_resolve_flow(tmp_path):
  """resolve：登记 medias_json -> stat RESOLVED；零媒体 -> DEFERRED（D10 的 todo）"""
  import json
  with _store(tmp_path) as store:
    store.upsert_post(1, "https://fantia.jp/posts/1")
    store.save_parsed(1, {"title": "t", "fanclub_id": 287291})
    store.mark_resolved(1, ["dlsite:RJ01680022"])
    row = store.get_post(1)
    assert row.stat == int(Stat.RESOLVED)
    assert json.loads(row.medias_json) == ["dlsite:RJ01680022"]

    # 零媒体帖
    store.upsert_post(2, "https://fantia.jp/posts/2")
    store.save_parsed(2, {"title": "公告", "fanclub_id": 287291})
    store.mark_deferred(2)
    assert store.get_post(2).stat == int(Stat.DEFERRED)


def test_pending_parse_queue(tmp_path):
  with _store(tmp_path) as store:
    store.upsert_post(1, "https://fantia.jp/posts/1")
    store.upsert_post(2, "https://fantia.jp/posts/2")
    store.mark_deferred(2)
    assert [p.post_id for p in store.pending_parse()] == [1]
    assert sorted(p.post_id for p in store.pending_parse(include_deferred=True)) == [1, 2]


def test_pending_fetch_includes_failed(tmp_path):
  """fetch 队列收 -1 失败帖：重跑自动补（缓存优先跳过已囤的，剩下的 upsert_post 重置回 1）"""
  with _store(tmp_path) as store:
    store.upsert_post(1, "https://fantia.jp/posts/1")
    store.mark_fetch_failed(1)
    assert [p.post_id for p in store.pending_fetch()] == [1]
    store.upsert_post(1, "https://fantia.jp/posts/1")
    assert store.get_post(1).stat == int(Stat.FETCHED)


def test_deferred_commit_batches(tmp_path):
  """攒批提交：commit=False 只写不落盘（新连接看不见），store.commit() 后才持久。
  同连接的读（增量信号比对用的 get_post）看得见未提交写"""
  import sqlite3 as sq3
  db_path = str(tmp_path / "test_fantia.db")
  with FantiaPostStore(db_path) as store:
    store.upsert_discovered(1, "https://fantia.jp/posts/1", title="t",
                            fanclub_id=17183, commit=False)
    assert store.get_post(1).title == "t"   # 同连接看得见
    outsider = sq3.connect(db_path)
    assert outsider.execute("select count(*) from FantiaPostItem").fetchone()[0] == 0
    outsider.close()
    store.commit()
  outsider = sq3.connect(db_path)
  assert outsider.execute("select title from FantiaPostItem").fetchone() == ("t",)
  outsider.close()


def test_discovered_flow(tmp_path):
  """collect：stat 0 新行/刷新；已处理行 meta 不动（列表占位标题不覆盖干净标题）"""
  with _store(tmp_path) as store:
    assert store.upsert_discovered(9, "https://fantia.jp/posts/9",
                                   title="リスト占位", updated_at="2026-12-07 23:18",
                                   fanclub_id=17183) == "new"
    row = store.get_post(9)
    assert row.stat == int(Stat.DISCOVERED) and row.title == "リスト占位"
    assert row.fanclub_id == 17183   # collect 时落家（fetch 队列按它分队）

    assert store.upsert_discovered(9, "https://fantia.jp/posts/9",
                                   title="リスト占位2", updated_at="2026-12-08 00:00",
                                   fanclub_id=17183) == "refreshed"
    assert store.get_post(9).title == "リスト占位2"

    # 走到 PARSED 后再 collect：列表 meta 不覆盖解析产物，只刷 last_seen
    store.upsert_post(9, "https://fantia.jp/posts/9")
    store.save_parsed(9, {"title": "干净标题", "fanclub_id": 287291})
    assert store.upsert_discovered(9, "https://fantia.jp/posts/9",
                                   title="リスト占位3", fanclub_id=17183) == "seen"
    row = store.get_post(9)
    assert row.stat == int(Stat.PARSED) and row.title == "干净标题"
    assert row.fanclub_id == 287291   # seen 分支不动 meta（parse 落的更权威）
