"""回灌导出纯逻辑的单测（uwu_crawler/export_backfill.py）。
规则与拍板记录见 docs/backfill.md「导出哪些」。"""

from uwu_crawler.export_backfill import build_dump, media_type_of


def _media(key="dlsite:RJ1", stat=1, title="Sample Work", forms=None,
           circle="Sample Circle", genres=None):
  return {
      "key": key, "stat": stat, "title": title,
      "work_formats": ["ボイス・ASMR"] if forms is None else forms,
      "genres": genres or [],
      "circle_name": circle, "circle_url": "https://circle.example",
      "thumbnail_key": "aa/bb.webp", "platform": "dlsite",
      "url": "https://shop.example/RJ1",
  }


def _post(pid=1, keys=None, script=True, access="paid",
          fanclub_id=2001, fanclub_name="Sample Scripter"):
  return {
      "post_id": pid, "url": f"https://fantia.jp/posts/{pid}",
      "posted_at": "2026-01-02T03:04:05+09:00",
      "fanclub_id": fanclub_id, "access": access,
      "script_kinds": ["L0"], "is_script_post": script,
      "fanclub_name": fanclub_name, "media_keys": keys or [],
  }


# media_type 映射（2026-12-13 拍板）：動画优先，表外不造类型
def test_media_type_mapping():
  assert media_type_of(["動画"]) == "video"
  assert media_type_of(["ボイス・ASMR"]) == "audio"
  assert media_type_of(["動画", "ボイス・ASMR"]) == "video"
  assert media_type_of(["マンガ"]) is None
  assert media_type_of(["CG・イラスト", "マンガ"]) is None
  assert media_type_of([]) is None
  assert media_type_of(None) is None


def test_export_shape_and_post_fields():
  dump, report = build_dump(
      [_media(genres=["Voice", "ASMR"])],
      [_post(pid=1001, keys=["dlsite:RJ1"], access="mixed", fanclub_id=2001)])
  assert dump["version"] == 1
  assert len(dump["media"]) == 1 and len(dump["posts"]) == 1
  m = dump["media"][0]
  assert m["media_type"] == "audio"
  assert m["circle"] == {"name": "Sample Circle", "homepage_url": "https://circle.example"}
  assert m["downloads"] == [{"platform": "dlsite", "url": "https://shop.example/RJ1"}]
  p = dump["posts"][0]
  # mixed 含付费分节，is_paid 算 true（D55）
  assert p["is_paid"] is True
  assert p["platform"] == "fantia" and p["platform_post_id"] == "1001"
  assert p["script_creator"]["author_id"] == "2001"
  assert p["script_creator"]["url"] == "https://fantia.jp/fanclubs/2001"
  assert report["media_kept"] == 1 and report["post_kept"] == 1


def test_free_post_is_not_paid_and_placeholder_name():
  dump, _ = build_dump(
      [_media()],
      [_post(pid=2, keys=["dlsite:RJ1"], access="free", fanclub_id=9, fanclub_name="")])
  p = dump["posts"][0]
  assert p["is_paid"] is False
  # fanclub 名拿不到落占位，不卡整条帖
  assert p["script_creator"]["name"] == "fanclub 9"


def test_prunes_gone_and_unmappable_keeps_rest():
  media = [
      _media("dlsite:RJ1"),
      _media("dlsite:RJ2", stat=3),
      _media("dlsite:RJ3", forms=["マンガ"]),
  ]
  dump, report = build_dump(
      media, [_post(pid=1, keys=["dlsite:RJ3", "dlsite:RJ1", "dlsite:RJ2"])])
  # 下架和映射不出的不导，引用它们的 key 剪掉，帖照留
  assert [m["key"] for m in dump["media"]] == ["dlsite:RJ1"]
  assert dump["posts"][0]["media_keys"] == ["dlsite:RJ1"]
  pruned = {(pid, key) for pid, key, _ in report["pruned_keys"]}
  assert pruned == {(1, "dlsite:RJ2"), (1, "dlsite:RJ3")}
  reasons = {key: reason for _, key, reason in report["pruned_keys"]}
  assert "work_gone" in reasons["dlsite:RJ2"]
  assert "media_type" in reasons["dlsite:RJ3"]


def test_emptied_post_dropped():
  dump, report = build_dump(
      [_media("dlsite:RJ1", stat=3)], [_post(pid=1, keys=["dlsite:RJ1"])])
  assert dump["media"] == [] and dump["posts"] == []
  assert any("剪完为空" in reason for _, reason in report["post_skipped"])


def test_zero_ref_post_reported_as_deferred():
  # resolve 零候选挂着（stat 6）的帖：不是被剪，是还没收编，报法要分开
  dump, report = build_dump([_media()], [_post(pid=1, keys=[])])
  assert dump["posts"] == []
  assert any("没有媒体引用" in reason for _, reason in report["post_skipped"])


def test_non_script_post_not_exported():
  dump, report = build_dump(
      [_media()], [_post(pid=1, keys=["dlsite:RJ1"], script=False, access="free")])
  assert dump["posts"] == []
  assert report["non_script_posts"] == 1


def test_access_none_skipped():
  dump, report = build_dump(
      [_media()], [_post(pid=1, keys=["dlsite:RJ1"], access=None)])
  assert dump["posts"] == []
  assert any("access" in reason for _, reason in report["post_skipped"])


def test_unresolved_stat_not_exported():
  dump, report = build_dump(
      [_media("dlsite:RJ1", stat=0)], [_post(pid=1, keys=["dlsite:RJ1"])])
  assert dump["media"] == [] and dump["posts"] == []
  assert any("未收编完" in reason for _, reason in report["media_skipped"])


def test_unresolvable_record_skipped_without_blocking():
  # 缺必填的坏行按软性处理跳过（不挡整份），好行照导
  dump, report = build_dump(
      [_media(key="", title="X"), _media("dlsite:RJ1", title="  ")],
      [])
  assert dump["media"] == []
  assert len(report["media_skipped"]) == 2
