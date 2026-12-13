
import argparse, json, logging, os, sys

sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.abspath(__file__))))

from python_general_lib.environment_setup.logging_setup import *
import logging
logging.basicConfig(level=logging.INFO, format="[%(asctime)s] %(message)s")

from uwu_crawler.export_backfill import build_dump
from uwu_crawler.sites.fantia.store import FantiaPostStore
from uwu_crawler.storage.media_store import MediaStore
from uwu_crawler.storage.models import FantiaPostItem, MediaItem
from config import CRAWLER_DB_PATH, DATA_ROOT

# 回灌导出（契约 docs/backfill.md）：状态库 -> data/backfill.json，交给后端
# cmd/backfill 灌实验库。筛选与字段映射的规则在 uwu_crawler/export_backfill.py
# （纯逻辑，有单测），本脚本只管读库、打印明细、落盘。
# 纯本地零网络（同 parse_fanclub_posts，不触批量纪律）；照惯例 dry-run 只报
# 明细，--execute 才落盘。幂等：输出只由库里状态决定，重跑结果一样。
#   python scripts/export_backfill.py             # dry-run：报导出/跳过/剪 key 明细
#   python scripts/export_backfill.py --execute   # 写 data/backfill.json

OUTPUT_PATH = os.path.join(DATA_ROOT, "backfill.json")


def _loads(text, default):
  """json 列安全解开：坏数据按空处理，别让一条脏行挡住整份导出"""
  try:
    return json.loads(text) if text else default
  except Exception:
    return default


def _media_rows(db_path):
  rows = []
  with MediaStore(db_path) as mstore:
    for m in mstore.db.QueryRecords(MediaItem):
      rows.append({
          "key": m.media_key,
          "stat": int(m.stat),
          "title": m.title,
          "work_formats": _loads(m.work_formats, []),
          "genres": _loads(m.genres, []),
          "circle_name": m.circle_name,
          "circle_url": m.circle_url,
          "thumbnail_key": m.webp_key,
          "platform": m.platform,
          "url": m.url,
      })
  return rows


def _post_rows(db_path):
  rows = []
  with FantiaPostStore(db_path) as fstore:
    for p in fstore.db.QueryRecords(FantiaPostItem):
      parsed = _loads(p.parsed_json, {}) or {}
      rows.append({
          "post_id": p.post_id,
          "url": p.url,
          "posted_at": p.posted_at,
          "fanclub_id": p.fanclub_id,
          "access": parsed.get("access"),
          "script_kinds": parsed.get("script_kinds") or [],
          "is_script_post": bool(parsed.get("is_script_post")),
          "fanclub_name": parsed.get("fanclub_name") or "",
          "media_keys": _loads(p.medias_json, []),
      })
  return rows


def _print_report(dump, report):
  print(f"[export] 作品 {report['media_kept']} 部、脚本帖 {report['post_kept']} 条"
        f"（非脚本帖 {report['non_script_posts']} 条不导）")
  for key, reason in report["media_skipped"]:
    print(f"[export]   作品跳过 {key}：{reason}")
  for key, reason in report["download_skipped"]:
    print(f"[export]   作品 {key} 的下载方式跳过：{reason}")
  for pid, key, reason in report["pruned_keys"]:
    print(f"[export]   帖 {pid} 剪 key {key}：{reason}")
  for pid, reason in report["post_skipped"]:
    print(f"[export]   帖跳过 {pid}：{reason}")


def main():
  parser = argparse.ArgumentParser(description="回灌导出：状态库 -> data/backfill.json")
  parser.add_argument("--execute", action="store_true",
                      help="落盘（默认 dry-run 只报明细）")
  parser.add_argument("--db", default=CRAWLER_DB_PATH, help="状态库路径（默认 config 里那个）")
  args = parser.parse_args()

  dump, report = build_dump(_media_rows(args.db), _post_rows(args.db))
  _print_report(dump, report)

  if not args.execute:
    print(f"[export] dry-run 不落盘；--execute 写 {OUTPUT_PATH}")
    return
  with open(OUTPUT_PATH, "w", encoding="utf-8") as f:
    json.dump(dump, f, ensure_ascii=False, indent=2)
    f.write("\n")
  print(f"[export] 落盘 {OUTPUT_PATH}：作品 {len(dump['media'])} 部、帖子 {len(dump['posts'])} 条")


if __name__ == "__main__":
  main()
