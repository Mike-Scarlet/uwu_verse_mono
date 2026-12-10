
import argparse, asyncio, os, sys

sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.abspath(__file__))))

from python_general_lib.environment_setup.logging_setup import *
import logging
logging.basicConfig(level=logging.INFO, format="[%(asctime)s] %(message)s")

from uwu_crawler.browser.session import BrowserSession
from uwu_crawler.sites.fantia.consts import FantiaDef
from uwu_crawler.sites.fantia.fetch import FantiaPostGone, FantiaPostPage
from uwu_crawler.sites.fantia.login import guarantee_fantia_login
from uwu_crawler.sites.fantia.store import FantiaPostStore
from config import FANTIA_DB_PATH, FANTIA_PROXY_SERVER

# fetch 入口：抓单个 post 的整页 HTML 落 data/fantia/posts/{id}.html，行 upsert
# stat->1（失败 -1，404 -> 4 工况外）。单链接契约，可中断可重跑（重抓即视为更新，
# stat 归 1 重走 parse）。
# 登录是硬需求（勘察结论：匿名连全年齢帖的正文都拿不到，DOM 里只有注册宣传块），
# 所以 fetch 前先保证登录：profile 里登录态有效就直接用，过期了自动弹窗等人工
# 登一次、完成自动继续（ScrapeAll 同款无人值守模式）。
#
#   python scripts/fetch_post.py --id 4363318 [--timeout 7200]

async def main():
  parser = argparse.ArgumentParser(description="fantia fetch：抓单个 post 页落盘（先保证登录）")
  parser.add_argument("--id", type=int, required=True, help="post id（如 4363318）")
  parser.add_argument("--timeout", type=int, default=7200, help="等人工登录的超时秒数")
  args = parser.parse_args()

  url = FantiaDef.post_url(args.id)
  async with BrowserSession(user_data_dir=FantiaDef.profile_dir,
                            proxy_server=FANTIA_PROXY_SERVER) as session:
    await guarantee_fantia_login(session.context, FantiaDef.root_url, timeout_s=args.timeout)
    with FantiaPostStore(FANTIA_DB_PATH) as store:
      store.upsert_post(args.id, url)
      page = await session.new_page()
      note = "ok"
      try:
        html = await FantiaPostPage(page).fetch_html(url)
        FantiaDef.save_post_html(args.id, html)
        print(f"[fetch] {args.id} ok -> {FantiaDef.post_html_path(args.id)}")
      except FantiaPostGone:
        store.mark_out_of_scope(args.id)
        note = "404 已删帖 -> 4"
      except Exception as e:
        store.mark_fetch_failed(args.id)
        note = f"FAIL -> -1 ({type(e).__name__}: {e})"
      finally:
        await page.close()
      print(f"[fetch] {args.id} {note}   db -> {FANTIA_DB_PATH}")

asyncio.run(main())
