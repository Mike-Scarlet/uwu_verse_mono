
import json
import os

from uwu_crawler.sites.fantia.parse import parse_post_html

# 解析单测：fixture = 登录态真实抓下来的全年齢帖（4363318，ミラクルブ的公告帖）。
# 状态机流转单测见 test_fantia_store.py（纯 sqlite）。

_FIXTURE = os.path.join(os.path.dirname(os.path.abspath(__file__)),
                        "fixtures", "fantia_post_4363318.html")


def _parse_fixture() -> dict:
  with open(_FIXTURE, encoding="utf-8") as f:
    return parse_post_html(f.read(), post_id=4363318)


def test_json_ld_fields():
  parsed = _parse_fixture()
  assert parsed["post_id"] == 4363318
  assert parsed["url"] == "https://fantia.jp/posts/4363318"
  assert parsed["posted_at"] == "2026-12-07T23:17:20+09:00"
  assert parsed["updated_at"] == "2026-12-07T23:18:27+09:00"
  assert parsed["creator_name"] == "ミラ"
  assert parsed["creator_url"] == "https://fantia.jp/fanclubs/287291"


def test_title_sources():
  """DOM h1 是干净标题；og:title 剥尾巴后带【tag】前缀，进 title_display"""
  parsed = _parse_fixture()
  assert parsed["title"] == ("UwU Player v0.6.3 アップデート：メディアとフォルダの"
                             "削除と「長押しで倍速再生」を追加")
  assert parsed["headline"] == parsed["title"]
  assert parsed["title_display"].startswith("【UwUPlayer】")
  assert parsed["title_display"].endswith("を追加")   # 站点尾巴已剥掉


def test_fanclub_and_tags():
  parsed = _parse_fixture()
  assert parsed["fanclub_id"] == 287291
  assert parsed["fanclub_name"] == "ミラクルブ"
  assert parsed["fanclub_user_name"] == "にゃぅぅぅ～"
  assert "UwUPlayer" in parsed["tags"]


def test_body_and_plans():
  parsed = _parse_fixture()
  assert parsed["is_logged_in"] is True
  assert "いつもUwU Playerをご利用いただき" in parsed["body_text"]
  assert len(parsed["body_sections"]) >= 1
  # fanclub 侧栏档位块
  names = [p["name"] for p in parsed["plans"]]
  assert "ミラクルシャード" in names
  prices = {p["name"]: p["price_per_month"] for p in parsed["plans"]}
  assert prices["ミラクルシャード"].startswith("0円")


def test_body_links():
  """正文链接是媒体识别的输入（D51）：公告帖只有应用官网和站内链接，无商店媒体"""
  parsed = _parse_fixture()
  assert any("uwuplayer.com" in l["url"] for l in parsed["body_links"])
  assert not any("dlsite" in l["url"] for l in parsed["body_links"])


def test_flags():
  parsed = _parse_fixture()
  assert parsed["thumbnail_url"].startswith("https://c.fantia.jp/")
  assert "UwU Player" in parsed["description"]
  # is_r18 / media_guess 已删（D51）：站内不做 R18 评级，番号识别走商店页
  assert "is_r18" not in parsed
  assert "media_guess" not in parsed


def test_output_json_serializable():
  """落盘前确认整个 dict 能 json 序列化（save_parsed_json 的前提）"""
  parsed = _parse_fixture()
  text = json.dumps(parsed, ensure_ascii=False)
  assert "4363318" in text
