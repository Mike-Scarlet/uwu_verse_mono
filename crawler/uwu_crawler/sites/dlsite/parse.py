

import json
import re

from bs4 import BeautifulSoup

# 纯逻辑模块：dlsite 作品页 HTML -> 媒体 dict，不依赖 playwright（合成 fixture 单测）。
# 数据源一 = 页面自带的 schema.org Product JSON-LD（2026-12-12 实站勘察确认）：
#   name = 作品注册原名（商店权威，无创作者加工——标题一律取这里，D53）
#   sku = 作品码（RJ/VJ/BJ 开头）
#   brand.name / brand.url = 圆名 + 圆 profile 页（媒体创作者记录的来源）
#   offers.price / priceCurrency / url = 标价 / 币种 / 干净作品页地址
#   image = 图片数组：[0] 主图，[1..] 样品图（thumb_url 取 [0]；没封面的作品
#   这里只有站点占位图或为空——缺缩略图是合法边界，D39）
# <title> 不能用：混着时变促销前缀（【35%OFF】）和站点尾巴。
# 数据源二 = 作品情報表 DOM（LD 里没有日期和分类，2026-12-12 实站勘察）。
# 定位按 dt 文本找行取同行 dd，不依赖 class：新版布局（c-productInfo__*）的
# class 带 data-v 指纹，旧版（_work_outline）两套 class 互不兼容，dt/dd 兄弟
# 结构是两版共有的。四行：
#   販売日 -> released_at（ISO。dd 里的 <a> 是当日新作导航链接，机器可读日期
#   和显示文本差一天——只认 dd 文本；老作品可能带时刻「…日 0時」，只取年月日）
#   作品形式 -> work_formats[]（dd 里的 <a> 文本，可多个；href 含 work_type
#   机器码，要用时再收）
#   ファイル形式 -> file_formats[]（只收 <span> 文本；span 外附注「◤MP3同梱◢」
#   这类装饰文本形状不稳，不收）
#   ジャンル -> genres[]（tag 的原型，提交侧映射；href 含 /genre/NNN 稳定 id，
#   要用时再收）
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


# 販売日文本：2026年8月6日，老作品可能带时刻尾巴（…日 0時），正则只取年月日
_JP_DATE_RE = re.compile(r"(\d{4})年(\d{1,2})月(\d{1,2})日")


def _info_row(soup, label: str):
  """作品情報表按 dt 文本取同行 dd；没有该行返回 None（新旧布局 dt/dd 都是兄弟）"""
  for dt in soup.find_all("dt"):
    if dt.get_text(strip=True) == label:
      return dt.find_next_sibling("dd")
  return None


def _dd_links(dd) -> list[str]:
  """作品情報一格里的 <a> 文本列表（作品形式 / ジャンル 都是链接形态）"""
  return [a.get_text(strip=True) for a in dd.find_all("a") if a.get_text(strip=True)]


def _extract_sale_date(soup) -> str:
  """販売日 -> ISO（2026年8月6日 -> 2026-08-06）；没有这行或解析不了返回空"""
  dd = _info_row(soup, "販売日")
  if dd is None:
    return ""
  m = _JP_DATE_RE.search(dd.get_text(" ", strip=True))
  if not m:
    return ""
  y, mo, d = (int(g) for g in m.groups())
  return f"{y:04d}-{mo:02d}-{d:02d}"


def _extract_work_formats(soup) -> list[str]:
  dd = _info_row(soup, "作品形式")
  return _dd_links(dd) if dd is not None else []


def _extract_file_formats(soup) -> list[str]:
  """ファイル形式：只收 <span> 文本（WAV/PDF 等），span 外附注不收"""
  dd = _info_row(soup, "ファイル形式")
  if dd is None:
    return []
  return [s.get_text(strip=True) for s in dd.find_all("span") if s.get_text(strip=True)]


def _extract_genres(soup) -> list[str]:
  dd = _info_row(soup, "ジャンル")
  return _dd_links(dd) if dd is not None else []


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
      "released_at": _extract_sale_date(soup),
      "work_formats": _extract_work_formats(soup),
      "file_formats": _extract_file_formats(soup),
      "genres": _extract_genres(soup),
  }
