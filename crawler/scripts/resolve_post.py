
import argparse, asyncio, json, os, sys

sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.abspath(__file__))))

from python_general_lib.environment_setup.logging_setup import *
import logging
logging.basicConfig(level=logging.INFO, format="[%(asctime)s] %(message)s")

from uwu_crawler.sites.dlsite.resolve import MediaResolver, pick_media_candidates
from uwu_crawler.sites.fantia.store import FantiaPostStore
from uwu_crawler.storage.media_store import MediaStore
from config import CRAWLER_DB_PATH

# resolve 入口（单帖契约，2026-12-12 定，D53）：读 post parsed JSON ->
# pick_media_candidates 挑商店候选 -> MediaResolver 逐个收编 -> post 登记
# medias_json：有媒体 stat 2->3，零媒体 -> 6 deferred（= D10 的 todo）。
# 每媒体语义（缓存优先/浏览器按需/温和间隔/补图）在 sites/dlsite/resolve.py，
# 与批量 resolve_fanclub_posts.py 共用一份实现。
#
#   python scripts/resolve_post.py --id 4346870 [--refresh]

async def main():
  parser = argparse.ArgumentParser(description="fantia resolve：post 的媒体识别（单帖）")
  parser.add_argument("--id", type=int, required=True, help="post id（先 fetch+parse 过）")
  parser.add_argument("--refresh", action="store_true",
                      help="无视本地缓存，强制重新请求商店页和封面（重抓即视为更新）")
  args = parser.parse_args()

  with FantiaPostStore(CRAWLER_DB_PATH) as fstore:
    post = fstore.get_post(args.id)
    if post is None:
      sys.exit(f"库里没有 post {args.id}，先跑 fetch_post.py")
    if not post.parsed_json:
      sys.exit(f"post {args.id} 还没解析（stat={post.stat}），先跑 parse_post.py --id {args.id}")
    parsed = json.loads(post.parsed_json)

  candidates = pick_media_candidates(parsed.get("body_links"))
  print(f"[resolve] {args.id} 媒体候选 {len(candidates)} 个：{sorted(candidates)}")

  if not candidates:
    with FantiaPostStore(CRAWLER_DB_PATH) as fstore:
      fstore.mark_deferred(args.id)
    print(f"[resolve] {args.id} 零媒体 -> stat 6 deferred（D10 的 todo）")
    return

  with MediaStore(CRAWLER_DB_PATH) as mstore:
    resolver = MediaResolver(mstore, refresh=args.refresh)
    try:
      for key in sorted(candidates):
        platform, code, url = candidates[key]
        await resolver.resolve_media(key, platform, code, url)
    finally:
      await resolver.close()

  with FantiaPostStore(CRAWLER_DB_PATH) as fstore:
    fstore.mark_resolved(args.id, sorted(candidates))
  print(f"[resolve] {args.id} -> stat 3 resolved  medias={sorted(candidates)}")

asyncio.run(main())
