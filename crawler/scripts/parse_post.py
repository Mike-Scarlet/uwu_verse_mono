
import argparse, os, sys

sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.abspath(__file__))))

from python_general_lib.environment_setup.logging_setup import *
import logging
logging.basicConfig(level=logging.INFO, format="[%(asctime)s] %(message)s")

from uwu_crawler.sites.fantia.consts import FantiaDef
from uwu_crawler.sites.fantia.creators import apply_creator_hooks
from uwu_crawler.sites.fantia.parse import parse_post_html
from uwu_crawler.sites.fantia.store import FantiaPostStore
from config import CRAWLER_DB_PATH

# parse 入口：离线解析已抓的 post HTML -> data/fantia/parsed/{id}.json，stat 1->2
# （没抓过先跑 fetch_post.py）。纯本地零网络，批量不触爬虫条款。
# 识别不出媒体暂不挂 5：番号识别规则本身是下一步要拿真实 JSON 设计的东西，
# MVP 阶段 media_guess 只作记录。
#
#   python scripts/parse_post.py --id 4363318

def main():
  parser = argparse.ArgumentParser(description="fantia parse：离线解析已抓的 post HTML")
  parser.add_argument("--id", type=int, required=True, help="post id（先 fetch 过）")
  args = parser.parse_args()

  html_path = FantiaDef.post_html_path(args.id)
  if not os.path.exists(html_path):
    sys.exit(f"没有 {html_path}，先跑 python scripts/fetch_post.py --id {args.id}")

  html = FantiaDef.load_post_html(args.id)
  parsed = parse_post_html(html, post_id=args.id)
  apply_creator_hooks(parsed.get("fanclub_id") or 0, parsed)
  FantiaDef.save_parsed_json(args.id, parsed)

  with FantiaPostStore(CRAWLER_DB_PATH) as store:
    store.save_parsed(args.id, parsed)

  print(f"[parse] {args.id} -> {FantiaDef.parsed_json_path(args.id)}")
  print(f"  title   = {parsed.get('title')!r}")
  print(f"  times   = posted {parsed.get('posted_at')} / updated {parsed.get('updated_at')}")
  print(f"  creator = {parsed.get('creator_name')!r} (fanclub {parsed.get('fanclub_id')}, {parsed.get('fanclub_name')!r})")
  print(f"  tags    = {parsed.get('tags')}  body_links = {len(parsed.get('body_links') or [])}")
  print(f"  logged_in = {parsed.get('is_logged_in')}  body_chars = {len(parsed.get('body_text') or '')}")

main()
