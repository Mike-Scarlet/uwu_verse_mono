
import json

from uwu_crawler.sites.dlsite.consts import DlsiteDef, media_code_from_url
from uwu_crawler.sites.dlsite.parse import parse_work_html

# dlsite 解析单测：合成中性页面（真实成人作品页 HTML 不进库——爬虫条款）。
# 结构按 2026-12-12 实站勘察：作品页 JSON-LD 里有 WebSite/Product 等多块，
# Product 块带 name（商店注册原名）/ sku（作品码）/ brand（圆）/ offers（价格地址）；
# 作品情報表（販売日/作品形式/ファイル形式/ジャンル）在 DOM 里，按 dt 文本
# 定位取同行 dd（新版布局 dt/dd 外面还包一层 div，fixture 照这个形状合成）。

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
</head><body><div class="work_name">テスト作品</div>
<div class="c-productInfoPc__list--outline">
 <div><dt>販売日</dt><dd><a href="/maniax/new/=/year/2026/mon/08/day/07/">2026年8月6日</a></dd></div>
 <div><dt>作品形式</dt><dd><div><a href="/maniax/fsr/=/work_type/SOU/">ボイス・ASMR</a></div></dd></div>
 <div><dt>ファイル形式</dt><dd><div><span>WAV</span> / ◤MP3同梱◢</div></dd></div>
 <div><dt>ジャンル</dt><dd><div>
   <a href="/maniax/fsr/=/genre/042/">SF</a><a href="/maniax/fsr/=/genre/207/">ファンタジー</a><a href="/maniax/fsr/=/genre/311/">コメディ</a>
 </div></dd></div>
</div>
</body></html>"""

# 旧版布局（dl 直下 dt/dd）+ 販売日带时刻尾巴；作品情報其余行缺失
_OLD_LAYOUT_HTML = """<html><head><script type="application/ld+json">
{"@context":"https://schema.org","@type":"Product","name":"テスト作品","sku":"RJ08888888"}
</script></head><body>
<dl class="_work_outline"><dt>販売日</dt><dd>2024年1月5日 0時</dd></dl>
</body></html>"""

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


def test_work_info_rows():
  """作品情報表四行（dt 文本定位，不依赖 class）：
  販売日只认 dd 文本（<a> 机器可读日期差一天，不可信）；ファイル形式只收 span"""
  parsed = parse_work_html(_SYNTHETIC_HTML)
  assert parsed["released_at"] == "2026-08-06"
  assert parsed["work_formats"] == ["ボイス・ASMR"]
  assert parsed["file_formats"] == ["WAV"]   # span 外附注（MP3同梱）不收
  assert parsed["genres"] == ["SF", "ファンタジー", "コメディ"]


def test_info_rows_old_layout_and_missing():
  """旧版布局（dl 直下 dt/dd）通吃；带时刻的販売日只取年月日；缺的行返回空"""
  parsed = parse_work_html(_OLD_LAYOUT_HTML)
  assert parsed["released_at"] == "2024-01-05"
  assert parsed["work_formats"] == [] and parsed["file_formats"] == []
  assert parsed["genres"] == []


def test_placeholder_cover():
  """无封面作品：LD image 只有占位图 -> thumb_url 空（缺缩略图是合法边界，D39）"""
  parsed = parse_work_html(_PLACEHOLDER_HTML)
  assert parsed["title"] == "テスト作品"
  assert parsed["thumb_url"] == ""


def test_no_product_ld():
  """没有 Product 块的页面（改版/异常）：字段全空，resolve 落 -1 可重跑"""
  parsed = parse_work_html("<html><head><title>x</title></head><body></body></html>")
  assert parsed["title"] == "" and parsed["code"] == "" and parsed["price"] == ""
  assert parsed["released_at"] == "" and parsed["genres"] == []


def test_code_from_url():
  assert media_code_from_url("https://www.dlsite.com/maniax/work/=/product_id/RJ01680022.html") == "RJ01680022"
  assert media_code_from_url("https://www.dlsite.com/home/work/=/product_id/VJ01500001.html") == "VJ01500001"
  assert media_code_from_url("https://www.dlsite.com/maniax/circle/profile/=/maker_id/RG01023697.html") is None
  assert media_code_from_url("https://uwuplayer.com/download/") is None


def test_work_url_canonical():
  """resolve 用码拼规范地址，不用正文链接原样（原文可能带 tracking 参数）"""
  assert DlsiteDef.work_url("RJ01680022").endswith("product_id/RJ01680022.html")
