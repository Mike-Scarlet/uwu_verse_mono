
from uwu_crawler.sites.fantia.creators import apply_creator_hooks

# 创作者钩子单测：合成 parsed dict（真实帖正文不进库——爬虫条款）。
# 模板按 2026-12-12 实测 162 帖：d***e 作品链接三种形态、每帖一个 fantia
# /products/ 链接（站长拍板：ミラ的一律跳过不作媒体候选，只落 other）、
# 自引用噪声（forms/UwU/SNS/FANBOX/帖内 album_image 相对链接）。

_SYNTHETIC_LINKS = [
    {"url": "https://docs.google.com/forms/d/e/1FAIpQLSeOvzo/viewform", "text": "リクエストフォーム"},
    {"url": "https://fantia.jp/products/1092023", "text": "タイムシート製品リンク"},
    {"url": "https://www.uwuplayer.com/", "text": "無料連動アプリ"},
    {"url": "https://www.dlsite.com/maniax/work/=/product_id/RJ01680022.html", "text": "⟨作品名⟩"},
    {"url": "/posts/4278047/album_image?query=abc", "text": ""},
    {"url": "https://sample.fanbox.cc/posts/81349", "text": ""},
    # 裸 URL 锚文本形态（索引帖）+ maniax-touch 路径变体
    {"url": "https://www.dlsite.com/maniax-touch/work/=/product_id/RJ384898.html", "text": "https://www.dlsite.com/…"},
    # fantia 站内但不是商品页（帖子互链）-> other
    {"url": "https://fantia.jp/posts/4363318", "text": ""},
]


def test_hook_classifies_media_refs():
  parsed = {"fanclub_id": 287291, "body_links": _SYNTHETIC_LINKS}
  out = apply_creator_hooks(287291, parsed)
  refs = out["media_refs"]
  assert [w["code"] for w in refs["dlsite_works"]] == ["RJ01680022", "RJ384898"]
  assert refs["fanbox_posts"] == [{"url": "https://sample.fanbox.cc/posts/81349"}]
  # ミラ拍板：fantia 商品 <a> 跳过，落 other 不作媒体候选（url 仍留档）
  assert "fantia_products" not in refs
  skipped = [o for o in refs["other"] if o["url"].endswith("/products/1092023")]
  assert len(skipped) == 1 and skipped[0]["host"] == "fantia.jp"
  hosts = sorted(o["host"] for o in refs["other"])
  assert hosts == ["<relative>", "docs.google.com", "fantia.jp", "fantia.jp",
                   "www.uwuplayer.com"]


def test_hook_keeps_default_fields():
  """钩子只加 media_refs，默认字段不动"""
  parsed = {"fanclub_id": 287291, "body_links": _SYNTHETIC_LINKS, "title": "t"}
  out = apply_creator_hooks(287291, parsed)
  assert out["title"] == "t" and out["body_links"] == _SYNTHETIC_LINKS


def test_hook_skips_other_creators():
  parsed = {"fanclub_id": 999, "body_links": _SYNTHETIC_LINKS}
  out = apply_creator_hooks(999, parsed)
  assert "media_refs" not in out


def test_hook_handles_empty_body():
  parsed = {"fanclub_id": 287291, "body_links": []}
  out = apply_creator_hooks(287291, parsed)
  assert out["media_refs"] == {"dlsite_works": [], "fanbox_posts": [], "other": []}
