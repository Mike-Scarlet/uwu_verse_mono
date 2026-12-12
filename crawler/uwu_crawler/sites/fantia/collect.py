

import re

from bs4 import BeautifulSoup

# 纯逻辑模块：fanclub posts 列表页 HTML -> 卡片 meta 列表（collect 阶段，stat 0）。
# 结构来自登录态真实列表页（2026-12-12 勘察，fanclub 287291 第 1 页）：
#   - 卡片 = div.module.post：a.link-block[href=/posts/{id}]（post id 唯一可靠来源，
#     title 属性与卡片标题同文）、h3.post-title（列表展示标题，创作者加工版，
#     只是 stat 0 的占位——详情页 parse 用干净 h1 覆盖）、
#     .post-date 两个 span（时间戳 YYYY-MM-DD HH:MM + 种类「更新」/「投稿」；
#     实站第 1 页 20 卡全为「更新」。「更新」时间戳是增量信号，PLAN fanclub collect）
#   - .post-text 是正文截断预览，stat 0 不收（详情页 parse 有全量）
#   - .icon-r18 是站点自己的角标且恒带 hidden，不收——站内不做 R18 评级（D51/D53）
#   - 分页：a[rel=next] 的 href 给下一页；分页条 a.page-link 里最大 page=N 是
#     总页数线索（估算总量用，翻页终止以 rel=next 为准）
# 真实列表页 HTML 不进库（卡片标题可能含成人作品名），fixture 合成。

_POST_HREF_RE = re.compile(r"/posts/(\d+)")
_PAGE_HREF_RE = re.compile(r"[?&]page=(\d+)")


def parse_fanclub_list_html(html: str, fanclub_id: int | None = None) -> dict:
  soup = BeautifulSoup(html, "lxml")
  cards = []
  for e in soup.select("div.module.post"):
    a = e.select_one("a.link-block[href*='/posts/']")
    if a is None:
      continue
    m = _POST_HREF_RE.search(a.get("href") or "")
    if not m:
      continue
    ts, kind = "", ""
    date_el = e.select_one(".post-date")
    if date_el is not None:
      spans = date_el.find_all("span")
      if spans:
        ts = spans[0].get_text(strip=True)
      if len(spans) > 1:
        kind = spans[1].get_text(strip=True)
    title_el = e.select_one("h3.post-title")
    cards.append({
        "post_id": int(m.group(1)),
        "title": title_el.get_text(strip=True) if title_el else "",
        "date": ts,
        "date_kind": kind,   # 更新 / 投稿；详情页 parse 之前这是唯一的时间线索
    })

  next_page = None
  nxt = soup.select_one("a[rel='next']")
  if nxt is not None:
    m = _PAGE_HREF_RE.search(nxt.get("href") or "")
    if m:
      next_page = int(m.group(1))

  last_page = None
  for a in soup.select("a.page-link[href*='page=']"):
    m = _PAGE_HREF_RE.search(a.get("href") or "")
    if m:
      n = int(m.group(1))
      last_page = n if last_page is None else max(last_page, n)

  return {
      "fanclub_id": fanclub_id,
      "cards": cards,
      "next_page": next_page,   # None = 没有下一页
      "last_page": last_page,   # 分页条最大页码（报告总量用）
  }
