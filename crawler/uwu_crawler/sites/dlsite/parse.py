

import json

from bs4 import BeautifulSoup

# 纯逻辑模块：dlsite 作品页 HTML -> 媒体 dict，不依赖 playwright（合成 fixture 单测）。
# 数据源 = 页面自带的 schema.org Product JSON-LD（2026-12-12 实站勘察确认）：
#   name = 作品注册原名（商店权威，无创作者加工——标题一律取这里，D51）
#   sku = 作品码（RJ/VJ/BJ 开头）
#   brand.name / brand.url = 圆名 + 圆 profile 页（媒体创作者记录的来源）
#   offers.price / priceCurrency / url = 标价 / 币种 / 干净作品页地址
# <title> 不能用：混着时变促销前缀（【35%OFF】）和站点尾巴。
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
  return {
      "platform": platform,
      "code": p.get("sku") or "",
      "title": p.get("name") or "",
      "circle_name": brand.get("name") or "",
      "circle_url": brand.get("url") or "",
      "price": str(offers.get("price") or ""),
      "currency": offers.get("priceCurrency") or "",
      "url": offers.get("url") or "",
  }
