
import argparse, asyncio, os, sys, time

sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.abspath(__file__))))

from python_general_lib.environment_setup.logging_setup import *
import logging
logging.basicConfig(level=logging.INFO, format="[%(asctime)s] %(message)s")

from uwu_crawler.browser.session import BrowserSession
from uwu_crawler.sites.fantia.consts import FantiaDef
from uwu_crawler.sites.fantia.fetch import FantiaPostGone, FantiaPostPage, FantiaRateLimited
from uwu_crawler.sites.fantia.login import guarantee_fantia_login
from uwu_crawler.sites.fantia.store import FantiaPostStore
from config import CRAWLER_DB_PATH, FANTIA_PROXY_SERVER

# 批量 fetch（编排层）：把 collect 出的 stat 0 discovered 队列逐帖抓成 stat 1。
# 批量纪律（爬虫条款）：默认 dry-run 报数量，--execute 才真跑；并发 1，帖间温和
# 间隔；HTML 缓存优先，已有落盘的帖零网络跳过。单帖失败落 -1 不挡队，
# 404 删帖落 5 工况外；风控迹象（验证码/内容降级/403 变多）停，不硬闯。
#   python scripts/fetch_fanclub_posts.py                    # dry-run 报数量
#   python scripts/fetch_fanclub_posts.py --execute --limit 5    # 先试 5 帖
#   python scripts/fetch_fanclub_posts.py --execute          # 全量（先报数量经站长同意）

_INTERVAL_S = 2.0


async def main():
  parser = argparse.ArgumentParser(description="fantia 批量 fetch：discovered 队列 -> fetched")
  parser.add_argument("--fanclub", type=int, default=0, help="只抓这个 fanclub 的帖（0=不过滤）")
  parser.add_argument("--execute", action="store_true", help="真跑（默认 dry-run 只报数量）")
  parser.add_argument("--limit", type=int, default=0, help="最多抓几帖（0=队列全量）")
  parser.add_argument("--interval", type=float, default=_INTERVAL_S, help="帖间温和间隔秒数")
  parser.add_argument("--timeout", type=int, default=7200, help="等人工登录的超时秒数")
  args = parser.parse_args()

  with FantiaPostStore(CRAWLER_DB_PATH) as store:
    queue = store.pending_fetch()
    if args.fanclub:
      queue = [p for p in queue if p.fanclub_id == args.fanclub]
    cached_ids = set()
    for p in queue:
      if os.path.exists(FantiaDef.post_html_path(p.post_id)):
        cached_ids.add(p.post_id)
        # HTML 已在盘上但登记被打断（落盘->登记窗口被杀）：补登记收回流程，零网络
        store.upsert_post(p.post_id, p.url)
    to_fetch = [p for p in queue if p.post_id not in cached_ids]
    if args.limit:
      to_fetch = to_fetch[: args.limit]

  total = len(queue)
  skip = len(cached_ids)
  est_min = len(to_fetch) * (args.interval + 3) / 60
  print(f"[fetch-all] 队列 {total} 帖（缓存已有 {skip} 跳过），拟抓 {len(to_fetch)} 帖，"
        f"串行间隔 {args.interval}s，预计 ≈{est_min:.0f} 分钟")
  if not args.execute:
    print("[fetch-all] dry-run 不抓；--execute 真跑")
    return

  ok = gone = fail = 0
  last_fetch_time = 0.0
  async with BrowserSession(user_data_dir=FantiaDef.profile_dir,
                            proxy_server=FANTIA_PROXY_SERVER) as session:
    await guarantee_fantia_login(session.context, FantiaDef.root_url, timeout_s=args.timeout)
    page = await session.new_page()
    fp = FantiaPostPage(page)
    done = 0
    with FantiaPostStore(CRAWLER_DB_PATH) as store:
      for post in to_fetch:
        gap = args.interval - (time.time() - last_fetch_time)
        if last_fetch_time and gap > 0:
          await asyncio.sleep(gap)
        try:
          html = await fp.fetch_html(post.url)
          last_fetch_time = time.time()
          FantiaDef.save_post_html(post.post_id, html)
          store.upsert_post(post.post_id, post.url)   # 重抓即视为更新：stat -> 1
          ok += 1
          note = "ok"
        except FantiaPostGone:
          store.mark_out_of_scope(post.post_id)
          gone += 1
          note = "404 已删帖 -> 5"
        except Exception as e:
          store.mark_fetch_failed(post.post_id)
          fail += 1
          note = f"FAIL -> -1 ({type(e).__name__}: {e})"
        done += 1
        print(f"[fetch-all] {post.post_id} {note}  ({done}/{len(to_fetch)})")
    await page.close()

  print(f"[fetch-all] 完事：ok {ok} / 404 {gone} / 失败 {fail}；失败帖重跑本脚本自动补"
        f"（缓存优先，成功的不会再请求）")

if __name__ == "__main__":
  try:
    asyncio.run(main())
  except FantiaRateLimited as e:
    print(f"[fetch-all] {e}")
    print("[fetch-all] 被站方限流（429/403）——整批停（爬虫条款），冷却或换出口后重跑本脚本续")
  except KeyboardInterrupt:
    print("[fetch-all] 中断：已落盘的帖都在，重跑本脚本自动续（缓存优先）")
