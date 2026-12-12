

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
#     .ql-editor（Quill 只读渲染）——页面本就按档位分节，可见的文本节只有一个；
#     档位块 = .module.plan（fanclub 侧栏档位表，每帖相同，不能拿来判帖的付费）
#   - 内容节目录 nav.post-content-nav-items（2026-12-12 勘察）：每帖按可见范围
#     2-5 节，节带平台生成的档位标签（a.post-content-nav-item：is-lock + .state
#     文案）。「一般公開（ファンクラブ会員以外も閲覧可）」= 公开；「{档名}
#     （{N}円）以上限定」= 档位限定，N=0 免费档、N>0 付费档。缓存页里锁节只有
#     锁占位，但节目录的档位标签始终可见——付费判定不依赖登录态能看多深。
#
# 输出 dict 落 data/fantia/parsed/{id}.json，是写侧定契约前的中间产物（§12 挂起项）。
# 番号识别（media_guess）与 is_r18 已删（2026-12-12 定，D53）：标题以商店页权威
# 数据为准（resolve 阶段开商店页取 Product 结构化数据），站内不做 R18 评级；
# 媒体识别的输入 = body_links（商店域名 + URL 模式匹配）。
#
# 帖级两个判定（2026-12-12 站长拍板，爬虫只交数据，展示口径归后端）：
#   access 三档 = 纯免费 free / 纯付费 paid / 免费加付费 mixed——有一节要 >0円
#   档才看得到就含付费侧，有公开或 0円 档节就含免费侧；无内容节的帖（公告、
#   播放器更新、投票、空正文）是 None，它们本来就不进提交。
#   is_script_post = script_kinds 非空（非脚本帖不提交：投票/征集/公告不算）。
# 脚本种类短码（与播放器的轴短码同一套，只从 L0/CYC/PST 选）：tag 映射为主，
# 附件文件名兜底（.funscript -> L0；{设备}_{作品}.csv 按设备映射）；清单外设备词
# （如 UFO 系列、震动轴 V0）不造码，进 script_kind_unknown 由编排层上报站长。
# 已知待细化：付费档节的正文块（锁占位之外的完整形态）还没见过 unlocked 样本，
# 现在只从节目录拿档位标签，够付费判定用。


# og:title 的固定尾巴：" - {fanclub 表示名}の投稿｜ファンティア[Fantia]"。
# 裁剪不写正则，按字面尾巴剥，防误伤标题里自带的连字符（2026-12-11 修正）
_OG_TITLE_SUFFIX = "の投稿｜ファンティア[Fantia]"

_PRICE_RE = re.compile(r"(\d+円(?:\s*\(\s*税込\s*\))?)\s*/\s*月")

# 内容节档位标签（平台生成，两种形态，2026-12-12 全量 162 帖实证无第三种）：
#   「一般公開（ファンクラブ会員以外も閲覧可）」/「{档名}（{N}円）以上限定」
_OPEN_MARK = "一般公開"
_TIER_RE = re.compile(r"^(.+?)（(\d+)円）以上限定$")

# 脚本种类短码映射（与播放器轴短码同一套；key 同时是 tag 值和附件名的设备前缀）。
# 清单外（UFO 系列、震动轴 V0 等）遇到就上报，不在这里加——加码是站长的事
SCRIPT_KIND_MAP = {
    "funscript": "L0",
    "A10ピストンSA": "PST",
    "A10サイクロンSA": "CYC",
}
# 非脚本种类的 tag：格式标记、播放器名、免费标记。既不是短码也不算清单外
_NON_SCRIPT_TAGS = {"CSV", "UwUPlayer", "StreamPulse", "無料"}
# 播放器 tag 单列：播放器更新公告的正文里会出现 funscript 字样（功能说明），
# 这类帖不走附件名兜底路线，否则公告会被误判成脚本帖
_PLAYER_TAGS = {"UwUPlayer", "StreamPulse"}
# 附件名 token：{设备前缀?}_{作品轨迹}.{ext}（设备前缀可缺，取第一个下划线前；
# 裸 .funscript 也认 -> L0）。全角（ 排除防止吃进正文
_SCRIPT_FILE_RE = re.compile(r"([^\s（<>「」]+?)\.(funscript|csv)")
# 震动轴 token（播放器约定 vib/v0 标记振动脚本，V0 在清单外）
_VIB_TOKEN_RE = re.compile(r"(?:^|[^a-z0-9])(v0|vib)(?:[^a-z0-9]|$)", re.IGNORECASE)
# 设备词长得像设备的判断（清单外上报用，避免把作品名当设备误报）：
# 只报含 A10 的前缀和 .vib/.v0 funscript，其余认不出的静默跳过（认不出交空）
_DEVICEISH_RE = re.compile(r"A10")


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
  """页面上的档位块（.module.plan，fanclub 侧栏）。价格形如 '0円(税込) / 月'。
  注意这是 fanclub 的档位表，每帖都一样，与单帖的付费判定无关（判定看 content_sections）"""
  plans = []
  for e in soup.select(".module.plan"):
    name_el = e.select_one("h3")
    m = _PRICE_RE.search(e.get_text(" ", strip=True))
    plans.append({
        "name": name_el.get_text(strip=True) if name_el else "",
        "price_per_month": m.group(1).replace(" ", "") if m else "",
    })
  return plans


def _extract_sections(soup) -> list[dict]:
  """内容节目录（nav 里的 a.post-content-nav-item）：每帖按可见范围 2-5 节。
  locked 只是抓取时刻的可见性（登录态加没加档），档位标签本身恒可见。
  标签形态没匹配上时归公开侧（price_yen=None）但原样留 raw——形态变了会从这里看出来"""
  sections = []
  for a in soup.select("a.post-content-nav-item"):
    state_el = a.select_one(".state")
    title_el = a.select_one(".title")
    raw = state_el.get_text(" ", strip=True) if state_el else ""
    m = _TIER_RE.match(raw)
    if m:
      plan_name, price_yen = m.group(1), int(m.group(2))
    elif _OPEN_MARK in raw:
      plan_name, price_yen = "", None
    else:
      plan_name, price_yen = "", None   # 未知形态：按公开侧记，raw 留档供发现
    sections.append({
        "title": title_el.get_text(" ", strip=True) if title_el else "",
        "locked": "is-lock" in (a.get("class") or []),
        "plan_name": plan_name,
        "price_yen": price_yen,
        "state": raw,
    })
  return sections


def _access_verdict(sections: list[dict]) -> str | None:
  """帖级三档：free 纯免费 / paid 纯付费 / mixed 免费加付费（2026-12-12 拍板）。
  只看节档位：有 >0円 限定节即含付费侧，有公开或 0円 档节即含免费侧。
  无内容节的帖返回 None（公告/播放器更新/投票等，本来就不进提交）"""
  if not sections:
    return None
  has_free = any(s["price_yen"] is None or s["price_yen"] == 0 for s in sections)
  has_paid = any((s["price_yen"] or 0) > 0 for s in sections)
  if has_free and has_paid:
    return "mixed"
  return "paid" if has_paid else "free"


def _script_kinds(tags: list[str], body_text: str) -> tuple[list[str], list[str]]:
  """脚本种类短码清单（只从 L0/CYC/PST 选）+ 清单外上报项。
  tag 映射为主（打 tag 的创作者）；不打 tag 的从附件文件名认：.funscript -> L0，
  {设备}_{作品}.csv 按设备映射；认不出的交空（不造码）。
  清单外两种上报：tag 不在映射也不在非脚本集合里；设备味前缀（含 A10）不在映射里。
  funscript 文件名带 vib/v0 token（震动轴 V0）算清单外，不记 L0。"""
  codes: list[str] = []
  unknown: list[str] = []

  def _add(code: str):
    if code not in codes:
      codes.append(code)

  for t in tags or []:
    if t in SCRIPT_KIND_MAP:
      _add(SCRIPT_KIND_MAP[t])
    elif t in _NON_SCRIPT_TAGS:
      continue
    else:
      unknown.append(t)

  if not codes and not (set(tags or []) & _PLAYER_TAGS):   # 播放器公告不走文件名兜底
    for m in _SCRIPT_FILE_RE.finditer(body_text or ""):
      token, ext = m.group(1), m.group(2)
      if "_" in token:
        dev, rest = token.split("_", 1)
      else:
        dev, rest = "", token
      if ext == "funscript":
        vib = _VIB_TOKEN_RE.search(f"_{rest.lower()}_")
        if vib:
          if vib.group(1).lower() not in unknown:
            unknown.append(vib.group(1).lower())   # 震动轴 V0：清单外，上报不造码
          continue
        _add("L0")
      code = SCRIPT_KIND_MAP.get(dev)
      if code:
        _add(code)
      elif dev and _DEVICEISH_RE.search(dev) and dev not in unknown:
        unknown.append(dev)   # A10 系清单外设备（如 UFO 系列）：上报不造码
      # 其余前缀（多为作品名本身）认不出，静默交空
  return codes, unknown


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

  sections = _extract_sections(soup)
  script_kinds, script_kind_unknown = _script_kinds(tags, body["body_text"])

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
      "content_sections": sections,
      "access": _access_verdict(sections),
      "script_kinds": script_kinds,
      "script_kind_unknown": script_kind_unknown,
      "is_script_post": bool(script_kinds),
      **body,
  }
