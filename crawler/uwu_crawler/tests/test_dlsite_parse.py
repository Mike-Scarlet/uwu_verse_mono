
import json

from uwu_crawler.sites.dlsite.consts import DlsiteDef, media_code_from_url
from uwu_crawler.sites.dlsite.parse import parse_work_html

# dlsite 解析单测：合成中性页面（真实成人作品页 HTML 不进库——爬虫条款）。
# 结构按 2026-12-12 实站勘察：作品页 JSON-LD 里有 WebSite/Product 等多块，
# Product 块带 name（商店注册原名）/ sku（作品码）/ brand（圆）/ offers（价格地址）。

_SYNTHETIC_HTML = """<!DOCTYPE html>
<html><head>
<title>【35%OFF】テスト作品 [テストサークル] | テスト同人</title>
<script type="application/ld+json">
[{"@context":"https://schema.org","@type":"WebSite","name":"DLsite","url":"https://www.dlsite.com/"},
 {"@context":"https://schema.org","@type":"Product",
  "name":"テスト作品",
  "sku":"RJ01234567",
  "brand":{"@type":"Brand","name":"テストサークル",
           "url":"https://www.dlsite.com/maniax/circle/profile/=/maker_id/RG01234567.html"},
  "image":["https://img.dlsite.jp/modpub/images2/work/doujin/RJ01235000/RJ01234567_img_main.jpg",
           "https://img.dlsite.jp/modpub/images2/work/doujin/RJ01235000/RJ01234567_img_smp1.jpg"],
  "offers":{"@type":"Offer","availability":"https://schema.org/InStock",
            "price":"1072","priceCurrency":"JPY",
            "url":"https://www.dlsite.com/maniax/work/=/product_id/RJ01234567.html"}}]
</script>
</head><body><div class="work_name">テスト作品</div></body></html>"""

# 无封面作品：LD image 只有站点占位图（实案 2026-12-12，视同没有）
_PLACEHOLDER_HTML = """<html><head><script type="application/ld+json">
{"@context":"https://schema.org","@type":"Product","name":"テスト作品","sku":"RJ09999999",
 "image":["https://www.dlsite.com/images/web/home/no_img_main.gif"]}
</script></head><body></body></html>"""


def test_product_ld_fields():
  parsed = parse_work_html(_SYNTHETIC_HTML, platform="dlsite")
  assert parsed["platform"] == "dlsite"
  assert parsed["code"] == "RJ01234567"
  assert parsed["title"] == "テスト作品"          # Product.name，无促销前缀无站点尾巴
  assert parsed["circle_name"] == "テストサークル"
  assert parsed["circle_url"].endswith("RG01234567.html")
  assert parsed["price"] == "1072"
  assert parsed["currency"] == "JPY"
  assert parsed["url"].endswith("product_id/RJ01234567.html")
  assert parsed["thumb_url"] == ("https://img.dlsite.jp/modpub/images2/work/doujin/"
                                 "RJ01235000/RJ01234567_img_main.jpg")   # LD image[0]


def test_placeholder_cover():
  """无封面作品：LD image 只有占位图 -> thumb_url 空（缺缩略图是合法边界，D39）"""
  parsed = parse_work_html(_PLACEHOLDER_HTML)
  assert parsed["title"] == "テスト作品"
  assert parsed["thumb_url"] == ""


def test_no_product_ld():
  """没有 Product 块的页面（改版/异常）：字段全空，resolve 落 -1 可重跑"""
  parsed = parse_work_html("<html><head><title>x</title></head><body></body></html>")
  assert parsed["title"] == "" and parsed["code"] == "" and parsed["price"] == ""


def test_code_from_url():
  assert media_code_from_url("https://www.dlsite.com/maniax/work/=/product_id/RJ01680022.html") == "RJ01680022"
  assert media_code_from_url("https://www.dlsite.com/home/work/=/product_id/VJ01500001.html") == "VJ01500001"
  assert media_code_from_url("https://www.dlsite.com/maniax/circle/profile/=/maker_id/RG01023697.html") is None
  assert media_code_from_url("https://uwuplayer.com/download/") is None


def test_work_url_canonical():
  """resolve 用码拼规范地址，不用正文链接原样（原文可能带 tracking 参数）"""
  assert DlsiteDef.work_url("RJ01680022").endswith("product_id/RJ01680022.html")
