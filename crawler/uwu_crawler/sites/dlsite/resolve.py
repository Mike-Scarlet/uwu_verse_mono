

import asyncio
import os
import time
from urllib.parse import urlparse

from uwu_crawler.browser.session import BrowserSession
from uwu_crawler.sites.dlsite.consts import DlsiteDef, media_code_from_url
from uwu_crawler.sites.dlsite.fetch import DlsiteImageGone, DlsiteWorkGone, DlsiteWorkPage
from uwu_crawler.sites.dlsite.parse import parse_work_html
from uwu_crawler.storage.media_store import MediaStat, MediaStore, is_processed
from config import DLSITE_PROXY_SERVER, MEDIA_SHOPS

# resolve 阶段复用核心（单帖 resolve_post.py 与批量 resolve_fanclub_posts.py 共用）。
# 每媒体语义（2026-12-12 定，与 D53 一致）：
#   已完成（stat 1/2 且有标题）跳过不重开页面；THUMB_FAILED 只补图（盘上有封面
#   先离线补账）；作品页 HTML 有缓存就离线重解析；--refresh 强制全部重请求；
#   浏览器按需启动，全程离线时不开；网络操作前温和间隔（并发 1）。
# 商店域名匹配（pick_media_candidates）也在这里，批量/单帖共用；
# 新商店（FANZA / Steam 等）在 config.MEDIA_SHOPS 加行 + _CODE_EXTRACTORS 加映射。

# 平台 -> 码抽取函数（新商店在这里加映射 + sites/<shop>/consts 里写抽取函数）
_CODE_EXTRACTORS = {
    "dlsite": media_code_from_url,
}


def pick_media_candidates(body_links: list[dict]) -> dict[str, tuple[str, str, str]]:
  """body_links -> {media_key: (platform, code, url)}，按域名表匹配 + 平台码抽取"""
  out: dict[str, tuple[str, str, str]] = {}
  for link in body_links or []:
    url = link.get("url") or ""
    netloc = (urlparse(url).hostname or "").lower()
    for platform, domains in MEDIA_SHOPS.items():
      if not any(netloc == d or netloc.endswith("." + d) for d in domains):
        continue
      extract = _CODE_EXTRACTORS.get(platform)
      code = extract(url) if extract else None
      if code:
        out[f"{platform}:{code}"] = (platform, code, url)
      break   # 命中一个平台就不再试别的
  return out


class MediaResolver:
  """每媒体 resolve：MediaStore 由调用方持有并负责 close；本类只管流程。
  resolve_media 返回结果码供批量层统计：
  done / resolved / no_thumb / thumb_ok / thumb_failed / failed"""

  def __init__(self, mstore: MediaStore, refresh: bool = False,
               interval_s: float = 2.0):
    self.mstore = mstore
    self.refresh = refresh
    self.interval_s = interval_s
    self._browser = None
    self._wp: DlsiteWorkPage | None = None
    self._last_fetch = 0.0

  async def _pace(self):
    gap = self.interval_s - (time.time() - self._last_fetch)
    if self._last_fetch and gap > 0:
      await asyncio.sleep(gap)

  async def ensure_browser(self) -> DlsiteWorkPage:
    if self._wp is None:
      self._browser = BrowserSession(user_data_dir=DlsiteDef.profile_dir,
                                     proxy_server=DLSITE_PROXY_SERVER)
      await self._browser.__aenter__()
      page = await self._browser.new_page()
      self._wp = DlsiteWorkPage(page)
    return self._wp

  async def close(self):
    if self._wp is not None:
      await self._wp.page.close()
      await self._browser.__aexit__(None, None, None)
      self._wp = None
      self._browser = None

  async def resolve_media(self, key: str, platform: str, code: str, url: str) -> str:
    """单个媒体候选，返回结果码供批量层统计：
    done / resolved / no_thumb / thumb_ok / thumb_failed / work_gone / failed"""
    self.mstore.register(platform, code, url)
    cur = self.mstore.get(key)

    # 已处理（stat 1/2 且有标题 / 3 work_gone）：跳过不重开页面
    if is_processed(cur):
      print(f"[resolve] {key} 已处理（stat={cur.stat}），跳过")
      return "done"

    # 只补图（THUMB_FAILED：页面数据是好的，常见于出口 IP 被限）；盘上有封面先离线补账
    if cur is not None and cur.stat == int(MediaStat.THUMB_FAILED) \
        and cur.thumb_url and cur.title:
      img_path = DlsiteDef.work_image_path(code, cur.thumb_url)
      if os.path.exists(img_path):
        self.mstore.mark_thumb_ok(key)
        print(f"[resolve] {key} 封面已在盘上（补账 -> stat 1）  {img_path}")
        return "thumb_ok"
      wp = await self.ensure_browser()
      await self._pace()
      try:
        img = await wp.fetch_image(cur.thumb_url)
        self._last_fetch = time.time()
        path = DlsiteDef.save_work_image(code, cur.thumb_url, img)
        self.mstore.mark_thumb_ok(key)
        print(f"[resolve] {key} 补图 ok -> {path}  ({len(img)} bytes)")
        return "thumb_ok"
      except DlsiteImageGone:
        self._last_fetch = time.time()
        self.mstore.mark_resolved_no_thumb(key)
        print(f"[resolve] {key} 补图 404（图真不存在）-> stat 2")
        return "no_thumb"
      except Exception as e:
        self._last_fetch = time.time()
        print(f"[resolve] {key} 补图仍失败，保持 stat -2：{type(e).__name__}: {e}")
        return "thumb_failed"

    # 缓存优先：作品页 HTML 在盘上不开页面，离线重解析
    if not self.refresh and os.path.exists(DlsiteDef.work_html_path(code)):
      work = parse_work_html(DlsiteDef.load_work_html(code), platform=platform)
      return await self._finish_from_parsed(key, code, work, offline=True)

    # 全新候选 / --refresh / 上次页面失败过：开商店页完整走
    wp = await self.ensure_browser()
    try:
      await self._pace()
      html = await wp.fetch_html(DlsiteDef.work_url(code))
      self._last_fetch = time.time()
    except DlsiteWorkGone:
      self.mstore.mark_work_gone(key)
      print(f"[resolve] {key} 404 作品已下架 -> 3 work_gone（终态，不再重开）")
      return "work_gone"
    except Exception as e:
      self.mstore.mark_failed(key)
      print(f"[resolve] {key} FAIL -> -1 ({type(e).__name__}: {e})")
      return "failed"
    work = parse_work_html(html, platform=platform)
    DlsiteDef.save_work_html(code, html)
    return await self._finish_from_parsed(key, code, work, offline=False)

  async def _finish_from_parsed(self, key: str, code: str, work: dict,
                                offline: bool) -> str:
    """解析产物 -> 封面判定 -> save_resolved；offline=True 封面缺时只补图"""
    tag = "缓存重解析" if offline else "ok"
    if not work.get("thumb_url"):
      self.mstore.save_resolved(key, work, stat=int(MediaStat.RESOLVED_NO_THUMB))
      print(f"[resolve] {key} {tag}（无封面 -> stat 2）  title={work['title'][:40]}…  "
            f"circle={work['circle_name']!r} price={work['price']}{work['currency']}")
      return "no_thumb"
    if os.path.exists(DlsiteDef.work_image_path(code, work["thumb_url"])):
      self.mstore.save_resolved(key, work, stat=int(MediaStat.RESOLVED))
      print(f"[resolve] {key} {tag}（封面已在盘上 -> stat 1）  title={work['title'][:40]}…  "
            f"circle={work['circle_name']!r} price={work['price']}{work['currency']}")
      return "resolved"

    wp = await self.ensure_browser()
    await self._pace()
    stat = int(MediaStat.THUMB_FAILED)
    try:
      img = await wp.fetch_image(work["thumb_url"])
      self._last_fetch = time.time()
      path = DlsiteDef.save_work_image(code, work["thumb_url"], img)
      stat = int(MediaStat.RESOLVED)
      print(f"[resolve] {key} thumb ok -> {path}  ({len(img)} bytes)")
    except DlsiteImageGone:
      self._last_fetch = time.time()
      stat = int(MediaStat.RESOLVED_NO_THUMB)
      print(f"[resolve] {key} thumb 404（图真不存在）-> stat 2")
    except Exception as e:
      self._last_fetch = time.time()
      print(f"[resolve] {key} thumb FAIL -> stat -2（可只补图重试）：{type(e).__name__}: {e}")
    self.mstore.save_resolved(key, work, stat=stat)
    if not offline:
      print(f"[resolve] {key} ok  title={work['title'][:40]}…  "
            f"circle={work['circle_name']!r} price={work['price']}{work['currency']}")
    if stat == int(MediaStat.RESOLVED):
      return "resolved"
    return "no_thumb" if stat == int(MediaStat.RESOLVED_NO_THUMB) else "thumb_failed"
