
import argparse, os, sys

sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.abspath(__file__))))

from python_general_lib.environment_setup.logging_setup import *
import logging
logging.basicConfig(level=logging.INFO, format="[%(asctime)s] %(message)s")

from uwu_crawler.sites.fantia.consts import FantiaDef
from uwu_crawler.sites.fantia.creators import apply_creator_hooks
from uwu_crawler.sites.fantia.parse import parse_post_html
from uwu_crawler.sites.fantia.store import FantiaPostStore, Stat
from uwu_crawler.storage.models import FantiaPostItem
from config import CRAWLER_DB_PATH

# 批量 parse（编排层）：stat 2 parsed / 1 fetched / -2 parse_failed / 6 deferred
# 队列逐帖离线解析回 stat 2（deferred 也入队：改了解析字段后挂起帖的 parsed_json
# 也要重出，resolve 重跑会重新收编/挂起）。纯本地零网络（HTML 已落盘），不触批量
# 纪律，幂等可重跑——改了解析方案（含创作者钩子）重跑本脚本即整体重出；
# --include-resolved 连 stat 3 的行一起重出（重置回 2，medias_json 由 resolve
# 重建，之后重跑 resolve）。
# 清单外脚本种类（script_kind_unknown）在这里打印上报站长，不造短码（拍板原话）。
#   python scripts/parse_fanclub_posts.py
#   python scripts/parse_fanclub_posts.py --include-resolved   # 重出后需重跑 resolve


def main():
  parser = argparse.ArgumentParser(description="fantia 批量 parse：已抓队列离线重解析")
  parser.add_argument("--include-resolved", action="store_true",
                      help="连 stat 3 resolved 的行一起重解析（重置回 2，resolve 需重跑）")
  args = parser.parse_args()

  stats = [int(Stat.PARSED), int(Stat.FETCHED), int(Stat.PARSE_FAILED),
           int(Stat.DEFERRED)]
  if args.include_resolved:
    stats.append(int(Stat.RESOLVED))
  marks = ",".join("?" for _ in stats)

  ok = fail = skipped = unknown_posts = 0
  with FantiaPostStore(CRAWLER_DB_PATH) as store:
    queue = store.db.QueryRecords(FantiaPostItem, where=f"stat in ({marks})", params=tuple(stats))
    print(f"[parse-all] 待解析 {len(queue)} 帖（纯离线零网络）")
    for post in queue:
      html_path = FantiaDef.post_html_path(post.post_id)
      if not os.path.exists(html_path):
        skipped += 1
        print(f"[parse-all] {post.post_id} 没有 HTML 落盘，跳过（先 fetch）")
        continue
      try:
        html = FantiaDef.load_post_html(post.post_id)
        parsed = parse_post_html(html, post_id=post.post_id)
        apply_creator_hooks(parsed.get("fanclub_id") or 0, parsed)
        FantiaDef.save_parsed_json(post.post_id, parsed)
        store.save_parsed(post.post_id, parsed)
        ok += 1
        if parsed.get("script_kind_unknown"):
          unknown_posts += 1
          print(f"[parse-all] {post.post_id} 清单外脚本种类："
                f"{parsed['script_kind_unknown']}（已记录未造码，报站长）")
      except Exception as e:
        store.mark_parse_failed(post.post_id)
        fail += 1
        print(f"[parse-all] {post.post_id} FAIL -> -2 ({type(e).__name__}: {e})")

  print(f"[parse-all] 完事：ok {ok} / 失败 {fail} / 缺 HTML 跳过 {skipped} / "
        f"清单外上报 {unknown_posts} 帖"
        f"（失败帖修好解析后重跑本脚本自动补；--include-resolved 重出过就接着重跑 resolve）")


main()
