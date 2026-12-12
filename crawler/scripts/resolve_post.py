
import argparse, asyncio, json, os, sys
from urllib.parse import urlparse

sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.abspath(__file__))))

from python_general_lib.environment_setup.logging_setup import *
import logging
logging.basicConfig(level=logging.INFO, format="[%(asctime)s] %(message)s")

from uwu_crawler.browser.session import BrowserSession
from uwu_crawler.sites.dlsite.consts import DlsiteDef, media_code_from_url
from uwu_crawler.sites.dlsite.fetch import DlsiteWorkGone, DlsiteWorkPage
from uwu_crawler.sites.dlsite.parse import parse_work_html
from uwu_crawler.sites.fantia.store import FantiaPostStore, Stat
from uwu_crawler.storage.media_store import MediaStat, MediaStore
from config import FANTIA_DB_PATH, MEDIA_SHOPS

# resolve 入口：媒体识别（2026-12-12 定，D51）。
# 读 post 的 parsed JSON -> 扫 body_links，按商店域名（config.MEDIA_SHOPS）挑媒体
# 候选 -> 逐个开商店页取 Product 结构化数据登记 medias 表（已 resolved 的幂等跳过）
# -> post 行登记 medias_json：有媒体 stat 2->3，零媒体 -> 6（= D10 的 todo）。
# 商店页抓取失败记在 media 行（-1，可重跑），不拖 post。
# 单链接契约：--id 一帖；候选的商店页抓取在该帖范围内串行。
#
#   python scripts/resolve_post.py --id 4346870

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


async def main():
  parser = argparse.ArgumentParser(description="fantia resolve：post 的媒体识别")
  parser.add_argument("--id", type=int, required=True, help="post id（先 fetch+parse 过）")
  parser.add_argument("--timeout", type=int, default=7200, help="等人工登录的超时秒数（dlsite 一般用不上）")
  args = parser.parse_args()

  with FantiaPostStore(FANTIA_DB_PATH) as fstore:
    post = fstore.get_post(args.id)
    if post is None:
      sys.exit(f"库里没有 post {args.id}，先跑 fetch_post.py")
    if not post.parsed_json:
      sys.exit(f"post {args.id} 还没解析（stat={post.stat}），先跑 parse_post.py --id {args.id}")
    parsed = json.loads(post.parsed_json)

  candidates = pick_media_candidates(parsed.get("body_links"))
  print(f"[resolve] {args.id} 媒体候选 {len(candidates)} 个：{sorted(candidates)}")

  if not candidates:
    with FantiaPostStore(FANTIA_DB_PATH) as fstore:
      fstore.mark_deferred(args.id)
    print(f"[resolve] {args.id} 零媒体 -> stat 6 deferred（D10 的 todo）")
    return

  media_keys = sorted(candidates)
  async with BrowserSession(user_data_dir=DlsiteDef.profile_dir) as session:
    with MediaStore(FANTIA_DB_PATH) as mstore:
      page = await session.new_page()
      wp = DlsiteWorkPage(page)
      for key in media_keys:
        platform, code, url = candidates[key]
        mstore.register(platform, code, url)
        cur = mstore.get(key)
        if cur is not None and cur.stat == int(MediaStat.RESOLVED) and cur.title:
          print(f"[resolve] {key} 已识别过，跳过（{cur.title[:40]}…）")
          continue
        note = "ok"
        try:
          html = await wp.fetch_html(DlsiteDef.work_url(code))
          work = parse_work_html(html, platform=platform)
          DlsiteDef.save_work_html(code, html)
          mstore.save_resolved(key, work)
          print(f"[resolve] {key} ok  title={work['title'][:40]}…  "
                f"circle={work['circle_name']!r} price={work['price']}{work['currency']}")
        except DlsiteWorkGone:
          mstore.mark_failed(key)
          note = "404 作品已下架 -> -1"
        except Exception as e:
          mstore.mark_failed(key)
          note = f"FAIL -> -1 ({type(e).__name__}: {e})"
        if note != "ok":
          print(f"[resolve] {key} {note}")
      await page.close()

  with FantiaPostStore(FANTIA_DB_PATH) as fstore:
    fstore.mark_resolved(args.id, media_keys)
  print(f"[resolve] {args.id} -> stat 3 resolved  medias={media_keys}")

asyncio.run(main())
