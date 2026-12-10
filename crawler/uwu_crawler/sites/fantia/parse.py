

import json
import re

from bs4 import BeautifulSoup

# 纯逻辑模块：post 页 HTML -> 结构化 dict，不依赖 playwright（fixture 单测仿 ScrapeAll）。
#
# 提取优先级（2026-12-10 实站勘察结论）：
#   1. JSON-LD（@type Article）：headline / datePublished / dateModified /
#      author.name+url / description / mainEntityOfPage —— 服务端直出的结构化字段，
#      最稳，打底
#   2. og 标签：og:title（比 headline 多【tag 前缀】）、og:image（缩略图）、og:url
#   3. 埋点 JSON-LD（event=content_viewed）：fanclub_id / fanclub_name /
#      fanclub_user_name / tag[] / content_id
#   4. 全局配置 JSON（is_logged_in 等）：fetch 时的登录态快照
#   5. DOM：正文文本、档位块（best-effort，选择器待真实 HTML 细化）
#
# 输出 dict 落 data/fantia/parsed/{id}.json。它是写侧定契约前的中间产物：
# 以后「爬虫交什么」的 schema 照着它设计（架构文档 §12 挂起项）。
# 番号识别（media_guess）只作记录：识别规则本身要拿真实 JSON 设计，MVP 不判 deferred。


_CODE_RE = re.compile(r"[A-Za-z]{2,6}[-_]?\d{1,5}(?:[-_]\d{1,2})?")

# og:title 的固定尾巴：" - {fanclub 表示名}の投稿｜ファンティア[Fantia]"。
# 裁剪不写正则，按字面尾巴剥，防误伤标题里自带的连字符（2026-12-11 修正）
_OG_TITLE_SUFFIX = "の投稿｜ファンティア[Fantia]"


def _parse_json_script(soup, tag_type: str) -> list[dict]:
  """收集 <script type=...> 里能解析成 dict 的 JSON"""
  out = []
  for s in soup.find_all("script", type=tag_type):
    try:
      data = json.loads(s.string or "")
    except (json.JSONDecodeError, TypeError):
      continue
    if isinstance(data, dict):
      out.append(data)
  return out


def _article_ld(lds: list[dict]) -> dict:
  for d in lds:
    if d.get("@type") == "Article":
      return d
  return {}


def _event_ld(lds: list[dict]) -> dict:
  """埋点块（event=content_viewed）：fanclub 元信息 + post tag 在这里"""
  for d in lds:
    if d.get("event") == "content_viewed":
      return d
  return {}


def _global_config(soup) -> dict:
  """页面全局配置（brand / is_logged_in / show_adult / locale ...）"""
  for d in _parse_json_script(soup, "application/json"):
    if "is_logged_in" in d:
      return d
  return {}


def _og_tags(soup) -> dict:
  og = {}
  for m in soup.find_all("meta", attrs={"property": re.compile(r"^og:")}):
    og[m["property"]] = m.get("content") or ""
  return og


def _extract_body(soup) -> dict:
  """正文：主容器整段文本。分节/档位块的选择器等真实 HTML 到手再细化，
  MVP 先保证公开部分文本完整可读（解析规则设计的底稿）"""
  container = (soup.select_one(".post-content")
               or soup.select_one("[class*='post-content']")
               or soup.select_one("main")
               or soup.body)
  text = container.get_text("\n", strip=True) if container else ""
  return {"body_text": text, "body_sections": []}


def _extract_plans(soup) -> list[dict]:
  """页面上的档位块（fanclub 侧栏 / post 页内的 plan 信息）"""
  plans = []
  for e in soup.select(".module.plan, .plan-sm"):
    name_el = e.select_one(".plan-name, h3")
    price_el = e.select_one("[class*='price']")
    plans.append({
        "name": name_el.get_text(strip=True) if name_el else "",
        "price": price_el.get_text(strip=True) if price_el else "",
    })
  return plans


def _media_guess(text: str) -> str | None:
  """番号猜测（如 SSIS-001 / SSIS001）：只在标题里找，识别规则以后单独立规"""
  if not text:
    return None
  m = _CODE_RE.search(text)
  return m.group(0) if m else None


def parse_post_html(html: str, post_id: int | None = None) -> dict:
  soup = BeautifulSoup(html, "lxml")
  lds = _parse_json_script(soup, "application/ld+json")
  article = _article_ld(lds)
  event = _event_ld(lds)
  cfg = _global_config(soup)
  og = _og_tags(soup)
  body = _extract_body(soup)

  author = article.get("author") or {}

  def _strip_og_suffix(t: str) -> str:
    """剥掉 og:title 的站点尾巴。格式固定：... - {fanclub 表示名}の投稿｜ファンティア[Fantia]
    先剥字面尾巴，再剥尾巴前的 ' - {表示名}'（用 rsplit，防标题自带 ' - ' 被误伤）。"""
    if not t.endswith(_OG_TITLE_SUFFIX):
      return t.strip()
    t = t[: -len(_OG_TITLE_SUFFIX)]
    if " - " in t:
      t = t.rsplit(" - ", 1)[0]
    return t.strip()

  title = og.get("og:title") or article.get("headline") or ""
  title = _strip_og_suffix(title)

  tags = event.get("tag") or []
  if isinstance(tags, str):
    tags = [tags]

  return {
      "post_id": post_id if post_id is not None else event.get("content_id"),
      "url": og.get("og:url") or article.get("mainEntityOfPage") or "",
      "fanclub_id": event.get("fanclub_id"),
      "fanclub_name": event.get("fanclub_name") or "",
      "fanclub_user_name": event.get("fanclub_user_name") or "",
      "creator_name": author.get("name") or "",
      "creator_url": author.get("url") or "",
      "title": title,
      "headline": article.get("headline") or "",   # JSON-LD 原始 headline（无【tag】前缀、无后缀）
      "posted_at": article.get("datePublished") or "",
      "updated_at": article.get("dateModified") or "",
      "is_r18": bool(soup.select_one("img.icon-r18")) or cfg.get("show_adult") is True,
      "tags": tags,
      "description": article.get("description") or "",
      "thumbnail_url": og.get("og:image") or article.get("image") or "",
      "is_logged_in": bool(cfg.get("is_logged_in")) if "is_logged_in" in cfg else None,
      "media_guess": _media_guess(title),
      "plans": _extract_plans(soup),
      **body,
  }
