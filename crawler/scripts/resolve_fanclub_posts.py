
import argparse, asyncio, json, os, sys

sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.abspath(__file__))))

from python_general_lib.environment_setup.logging_setup import *
import logging
logging.basicConfig(level=logging.INFO, format="[%(asctime)s] %(message)s")

from uwu_crawler.sites.dlsite.resolve import MediaResolver, pick_media_candidates
from uwu_crawler.sites.fantia.store import FantiaPostStore, Stat
from uwu_crawler.storage.media_store import MediaStore, is_processed
from uwu_crawler.storage.models import FantiaPostItem
from config import CRAWLER_DB_PATH

# 批量 resolve（编排层）：stat 2 已解析帖 -> pick_media_candidates 收集候选
# -> 按 media_key 去重交给 MediaResolver 收编 -> 每帖所有候选都终态才
# mark_resolved，缺的留 stat 2 下次续；零候选帖 sweep 成 stat 6 deferred。
# 批量纪律（爬虫条款）：默认 dry-run 报数量，--execute 才真跑；--limit 限本次
# 收编的作品数（试跑用）；缓存优先，已完成媒体跳过不重开页面；温和间隔在
# MediaResolver 内（并发 1）。风控迹象停，不硬闯。
#   python scripts/resolve_fanclub_posts.py                      # dry-run 报数量
#   python scripts/resolve_fanclub_posts.py --execute --limit 5  # 试 5 个作品
#   python scripts/resolve_fanclub_posts.py --execute            # 全量


def _load_queue():
  """stat 2 帖 + 各自候选 + 独立候选表（按帖子序去重）"""
  posts_cands = []
  all_keys: dict[str, tuple[str, str, str]] = {}
  with FantiaPostStore(CRAWLER_DB_PATH) as fstore:
    queue = fstore.db.QueryRecords(FantiaPostItem, where="stat = ?",
                                   params=(int(Stat.PARSED),))
    for post in queue:
      parsed = json.loads(post.parsed_json or "{}")
      cands = pick_media_candidates(parsed.get("body_links"))
      posts_cands.append((post, cands))
      for k, v in cands.items():
        all_keys.setdefault(k, v)
  return posts_cands, all_keys


def _pending_keys(all_keys) -> set:
  """还没处理完（stat 1/2 有标题 / 3 work_gone 都算完）的媒体 key"""
  pending = set()
  with MediaStore(CRAWLER_DB_PATH) as mstore:
    for k in all_keys:
      if not is_processed(mstore.get(k)):
        pending.add(k)
  return pending


async def main():
  parser = argparse.ArgumentParser(description="fantia 批量 resolve：已解析帖的媒体收编")
  parser.add_argument("--execute", action="store_true",
                      help="真跑（默认 dry-run 只报数量）")
  parser.add_argument("--limit", type=int, default=0,
                      help="本次最多收编几个作品（0=待做全量；试跑用）")
  parser.add_argument("--interval", type=float, default=2.0, help="请求间温和间隔秒数")
  parser.add_argument("--refresh", action="store_true",
                      help="无视本地缓存，强制重新请求商店页和封面")
  args = parser.parse_args()

  posts_cands, all_keys = _load_queue()
  pending = _pending_keys(all_keys)
  zero_cand = [post.post_id for post, cands in posts_cands if not cands]
  work_keys = [k for k in all_keys if k in pending]
  limited = bool(args.limit) and len(work_keys) > args.limit
  if limited:
    work_keys = work_keys[: args.limit]

  est_min = len(work_keys) * (args.interval + 6) / 60   # 每作品约 2 次请求（页+封面）
  print(f"[resolve-all] 候选帖 {sum(1 for _, c in posts_cands if c)} / "
        f"零候选帖 {len(zero_cand)}（将落 deferred）；"
        f"独立作品 {len(all_keys)}（已完成 {len(all_keys) - len(pending)}，待做 {len(pending)}"
        + (f"，本次限 {len(work_keys)}）" if limited else "）"))
  print(f"[resolve-all] 预计 ≈{est_min:.0f} 分钟（串行，每作品约 2 次请求）")
  if not args.execute:
    print("[resolve-all] dry-run 不跑；--execute 真跑")
    return

  with MediaStore(CRAWLER_DB_PATH) as mstore:
    resolver = MediaResolver(mstore, refresh=args.refresh, interval_s=args.interval)
    try:
      for i, key in enumerate(work_keys, 1):
        platform, code, url = all_keys[key]
        note = await resolver.resolve_media(key, platform, code, url)
        print(f"[resolve-all] {key} -> {note}  ({i}/{len(work_keys)})")
    finally:
      await resolver.close()

  # 每帖收口：候选全终态才 mark_resolved；缺的留 stat 2 下次续
  done_now = {}
  with MediaStore(CRAWLER_DB_PATH) as mstore:
    for k in all_keys:
      if is_processed(mstore.get(k)):
        done_now[k] = True
  resolved = partial = 0
  with FantiaPostStore(CRAWLER_DB_PATH) as fstore:
    for post, cands in posts_cands:
      if not cands:
        if int(post.stat) == int(Stat.PARSED):
          fstore.mark_deferred(post.post_id)
        continue
      if all(k in done_now for k in cands):
        fstore.mark_resolved(post.post_id, sorted(cands))
        resolved += 1
      else:
        partial += 1

  print(f"[resolve-all] 完事：整帖收编 {resolved} / 待续（候选未齐）{partial} / "
        f"零候选落 deferred {len(zero_cand)}；待续和失败帖重跑本脚本自动补"
        f"（缓存优先，完成的不会再请求）")

asyncio.run(main())
