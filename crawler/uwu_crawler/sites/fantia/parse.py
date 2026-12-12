

import json
import re

from bs4 import BeautifulSoup

# （正则番号猜测已随 media_guess 删除）

# 纯逻辑模块：post 页 HTML -> 结构化 dict，不依赖 playwright（fixture 单测仿 ScrapeAll）。
# 结构形状来自登录态真实 HTML（2026-12-11/12 勘察，fixture = 4363318 全年齢帖）：
#   - JSON-LD（@type Article）：headline / datePublished / dateModified / author /
#     description / mainEntityOfPage —— 服务端直出，打底
#   - og 标签：og:title（= 【tag】前缀 + headline + 站点尾巴）、og:image、og:url
#   - 埋点 JSON-LD（event=content_viewed）：fanclub_id / fanclub_name /
#     fanclub_user_name / tag[] / content_id
#   - 全局配置 JSON（"is_logged_in": true，冒号带空格，json.loads 原生可解析）
#   - DOM：标题 = h1.post-title（干净，无前缀无后缀）；正文 = .wysiwyg-editor 下的
#     .ql-editor（Quill 只读渲染），档位分节的 post 有多节；档位块 = .module.plan
#
# 输出 dict 落 data/fantia/parsed/{id}.json，是写侧定契约前的中间产物（§12 挂起项）。
# 番号识别（media_guess）与 is_r18 已删（2026-12-12 定，D51）：标题以商店页权威
# 数据为准（resolve 阶段开商店页取 Product 结构化数据），站内不做 R18 评级；
# 媒体识别的输入 = body_links（商店域名 + URL 模式匹配）。
# 已知待细化：R18 帖的档位分节/文件块结构没见过付费墙形态，等遇到再补。


# og:title 的固定尾巴：" - {fanclub 表示名}の投稿｜ファンティア[Fantia]"。
# 裁剪不写正则，按字面尾巴剥，防误伤标题里自带的连字符（2026-12-11 修正）
_OG_TITLE_SUFFIX = "の投稿｜ファンティア[Fantia]"

_PRICE_RE = re.compile(r"(\d+円(?:\s*\(\s*税込\s*\))?)\s*/\s*月")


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


def _strip_og_suffix(t: str) -> str:
  """剥掉 og:title 的站点尾巴。格式固定：... - {fanclub 表示名}の投稿｜ファンティア[Fantia]
  先剥字面尾巴，再剥尾巴前的 ' - {表示名}'（用 rsplit，防标题自带 ' - ' 被误伤）。"""
  if not t.endswith(_OG_TITLE_SUFFIX):
    return t.strip()
  t = t[: -len(_OG_TITLE_SUFFIX)]
  if " - " in t:
    t = t.rsplit(" - ", 1)[0]
  return t.strip()


def _extract_title(soup, og: dict, article: dict) -> tuple[str, str]:
  """(title, title_display)。title 用 DOM h1（干净）；og:title 剥尾巴后带
  【tag】前缀，是站上展示形态，存 title_display 备用（两者可能不同）。"""
  h1 = soup.select_one("h1.post-title")
  title = (h1.get_text(strip=True) if h1 else "") \
      or article.get("headline") or ""
  title_display = _strip_og_suffix(og.get("og:title") or "")
  return title, title_display


def _extract_body(soup) -> dict:
  """正文：Quill 只读渲染，节 = .wysiwyg-editor 下的 .ql-editor。
  档位分节的 post 有多节（每节一个档位）；fixture 是无分节公告帖，只有一节。
  body_links 收每节的 <a>（href + 锚文本）——タイムシート帖的 DLsite 作品链接
  （媒体识别的关键）和 fantia 商品链接都在这里。"""
  sections = []
  links = []
  for ed in soup.select(".wysiwyg-editor .ql-editor"):
    text = ed.get_text("\n", strip=True)
    if text:
      sections.append(text)
    for a in ed.find_all("a", href=True):
      links.append({"url": a["href"], "text": a.get_text(" ", strip=True)})
  return {"body_text": "\n\n".join(sections), "body_sections": sections,
          "body_links": links}


def _extract_plans(soup) -> list[dict]:
  """页面上的档位块（.module.plan，fanclub 侧栏）。价格形如 '0円(税込) / 月'"""
  plans = []
  for e in soup.select(".module.plan"):
    name_el = e.select_one("h3")
    m = _PRICE_RE.search(e.get_text(" ", strip=True))
    plans.append({
        "name": name_el.get_text(strip=True) if name_el else "",
        "price_per_month": m.group(1).replace(" ", "") if m else "",
    })
  return plans


def parse_post_html(html: str, post_id: int | None = None) -> dict:
  soup = BeautifulSoup(html, "lxml")
  lds = _parse_json_script(soup, "application/ld+json")
  article = _article_ld(lds)
  event = _event_ld(lds)
  cfg = _global_config(soup)
  og = _og_tags(soup)
  body = _extract_body(soup)

  author = article.get("author") or {}
  title, title_display = _extract_title(soup, og, article)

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
      "title_display": title_display,
      "headline": article.get("headline") or "",
      "posted_at": article.get("datePublished") or "",
      "updated_at": article.get("dateModified") or "",
      "tags": tags,
      "description": article.get("description") or "",
      "thumbnail_url": og.get("og:image") or article.get("image") or "",
      "is_logged_in": bool(cfg.get("is_logged_in")) if "is_logged_in" in cfg else None,
      "plans": _extract_plans(soup),
      **body,
  }
