

import json

from bs4 import BeautifulSoup

# 纯逻辑模块：dlsite 作品页 HTML -> 媒体 dict，不依赖 playwright（合成 fixture 单测）。
# 数据源 = 页面自带的 schema.org Product JSON-LD（2026-12-12 实站勘察确认）：
#   name = 作品注册原名（商店权威，无创作者加工——标题一律取这里，D53）
#   sku = 作品码（RJ/VJ/BJ 开头）
#   brand.name / brand.url = 圆名 + 圆 profile 页（媒体创作者记录的来源）
#   offers.price / priceCurrency / url = 标价 / 币种 / 干净作品页地址
#   image = 图片数组：[0] 主图，[1..] 样品图（thumb_url 取 [0]；没封面的作品
#   这里只有站点占位图或为空——缺缩略图是合法边界，D39）
# <title> 不能用：混着时变促销前缀（【35%OFF】）和站点尾巴。
#
# 实站实证（2026-12-12）：同一作品页对被限制的 IP 只给占位图、不给真实 image 数组
# ——同 URL 不同内容，「走浏览器页」之外再加一条：抓取出口 IP 影响内容完整性。
#
# 真实成人作品页的 HTML 不进库（爬虫条款），单测 fixture 是合成中性页面。


def _product_ld(soup) -> dict:
  """页面 JSON-LD 里的 @type=Product 块（可能和 WebSite/BreadcrumbList 混在一个数组里）"""
  for s in soup.find_all("script", type="application/ld+json"):
    try:
      data = json.loads(s.string or "")
    except (json.JSONDecodeError, TypeError):
      continue
    items = data if isinstance(data, list) else [data]
    for item in items:
      if isinstance(item, dict) and item.get("@type") == "Product":
        return item
  return {}


def parse_work_html(html: str, platform: str = "dlsite") -> dict:
  soup = BeautifulSoup(html, "lxml")
  p = _product_ld(soup)
  brand = p.get("brand") or {}
  offers = p.get("offers") or {}
  images = p.get("image") or []
  if isinstance(images, str):
    images = [images]
  # 占位图过滤：无封面的作品 LD 里塞的是站点默认占位图（no_img_main 等），视同没有
  images = [u for u in images if "no_img" not in u]
  return {
      "platform": platform,
      "code": p.get("sku") or "",
      "title": p.get("name") or "",
      "circle_name": brand.get("name") or "",
      "circle_url": brand.get("url") or "",
      "price": str(offers.get("price") or ""),
      "currency": offers.get("priceCurrency") or "",
      "url": offers.get("url") or "",
      "thumb_url": images[0] if images else "",
  }
