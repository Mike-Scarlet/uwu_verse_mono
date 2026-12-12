
import argparse
import os
import sys
import time

sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.abspath(__file__))))

from uwu_crawler.sites.dlsite.consts import DlsiteDef
from uwu_crawler.storage.media_store import MediaStat, MediaStore
from uwu_crawler.storage.models import MediaItem
from uwu_crawler.cover_webp import CoverError, to_cover_webp, verify_webp
from uwu_crawler.imghost_upload import ImghostUploadError, upload_cover_webp
from config import CRAWLER_DB_PATH, IMGHOST_TOKEN

# 封面成品发布（D54 第 3 步）：stat 1（resolved，封面本体已落盘）的媒体行 ->
# 转成品 WebP（长边 <=640、单张 <=512 KiB，纯逻辑见 uwu_crawler/cover_webp.py）
# -> 直传图床 POST /upload（Bearer 令牌，见 uwu_crawler/imghost_upload.py）
# -> key 回填 MediaItem.webp_key（submit 的 thumbnail_key 从它来）。
# 幂等：已有 webp_key 且成品文件在盘上的行直接跳过；key 是服务端按内容算的，
# 重传同图只会得到同一个 key，不会多出文件。成品文件按 key 镜像落
# data/dlsite/webp/（data/ 整体 gitignore），与图床目录布局一致。
# 批量纪律（爬虫条款）：默认 dry-run 只报数量，--execute 才真跑。目标是自己
# 的图床服务（默认本机），不碰任何站，无风控面；串行逐张，不带并发。
# 图床没起 / 令牌没配 / 个别张转换或上传失败：单行记账继续，结尾汇总，
# 失败行重跑本脚本自动补。
#   python scripts/publish_covers.py                      # dry-run 报数量
#   python scripts/publish_covers.py --execute --limit 3  # 试传 3 张
#   python scripts/publish_covers.py --execute            # 全量

# 平台 -> 封面/成品落盘常量（新商店在这里加行）；publish 目前只服务 dlsite 封面
_PLATFORM_DEFS = {
    "dlsite": DlsiteDef,
}


def _load_rows():
  """stat 1（封面确定在盘上）+ 各自平台的落盘常量；stat 2 无封面 / 3 下架没有图可发"""
  out = []
  with MediaStore(CRAWLER_DB_PATH) as mstore:
    rows = mstore.db.QueryRecords(MediaItem, where="stat = ?",
                                  params=(int(MediaStat.RESOLVED),))
    for r in rows:
      if not r.thumb_url:
        continue
      defn = _PLATFORM_DEFS.get(r.platform)
      if defn is None:
        print(f"[publish]   跳过 {r.media_key}：没有 {r.platform} 的落盘常量")
        continue
      out.append((r, defn))
  return out


def main():
  sys.stdout.reconfigure(encoding="utf-8", errors="replace")   # Windows 控制台 GBK 兜底

  parser = argparse.ArgumentParser(description="封面成品 WebP 转换 + 图床上传 + key 回填（D54）")
  parser.add_argument("--execute", action="store_true",
                      help="真跑（默认 dry-run 只报数量）")
  parser.add_argument("--limit", type=int, default=0,
                      help="本次最多处理几张（0=全量；试跑用）")
  parser.add_argument("--interval", type=float, default=0.0,
                      help="张间温和间隔秒数（目标是自己的图床，默认不间隔）")
  args = parser.parse_args()

  rows = _load_rows()
  done, todo, missing = 0, [], []
  for r, defn in rows:
    key = r.webp_key or ""
    if key and os.path.exists(defn.webp_path(key)):
      done += 1          # 幂等跳过：key 在账上，成品在盘上
      continue
    if not os.path.exists(defn.work_image_path(r.code, r.thumb_url)):
      missing.append(r.media_key)
      continue
    todo.append((r, defn))

  limited = bool(args.limit) and len(todo) > args.limit
  if limited:
    todo = todo[: args.limit]

  print(f"[publish] resolved {len(rows)} 张：已完成（跳过）{done} / 本次处理 {len(todo)}"
        + ("（限）" if limited else "")
        + (f" / 封面本体缺盘 {len(missing)}" if missing else ""))
  for key in missing:
    print(f"[publish]   缺盘 {key}（resolve 补图后再跑本脚本）")
  if not args.execute:
    print("[publish] dry-run 不跑；--execute 真跑")
    return
  if not IMGHOST_TOKEN:
    print("[publish] IMGHOST_TOKEN 未设置（与图床服务共用同一个值），不跑")
    sys.exit(2)

  uploaded, failures = 0, []
  with MediaStore(CRAWLER_DB_PATH) as mstore:
    for i, (row, defn) in enumerate(todo, 1):
      key = row.media_key
      try:
        with open(defn.work_image_path(row.code, row.thumb_url), "rb") as f:
          source = f.read()
        cover = to_cover_webp(source)
        verify_webp(cover.bytes)   # 上传方负责做对：先自验再上传
        new_key = upload_cover_webp(cover.bytes, source_url=row.thumb_url)
      except (CoverError, ImghostUploadError, OSError) as e:
        failures.append((key, f"{type(e).__name__}: {e}"))
        print(f"[publish] {key} FAIL：{type(e).__name__}: {e}  ({i}/{len(todo)})")
        continue
      if (row.webp_key or "") not in ("", new_key):
        # 源图换过（重抓后内容变了）：key 跟内容走，以最后一次上传为准
        print(f"[publish] {key} key 变了（{row.webp_key[:8]}… -> {new_key[:8]}…），覆盖")
      path = defn.webp_path(new_key)
      os.makedirs(os.path.dirname(path), exist_ok=True)
      with open(path, "wb") as f:
        f.write(cover.bytes)
      mstore.save_webp_key(key, new_key)
      uploaded += 1
      print(f"[publish] {key} ok -> {new_key}  {cover.width}x{cover.height} "
            f"{len(cover.bytes)}B q={cover.quality}  ({i}/{len(todo)})")
      if args.interval and i < len(todo):
        time.sleep(args.interval)

  print(f"[publish] 完事：新上传回填 {uploaded} / 失败 {len(failures)}"
        + (f"（{', '.join(k for k, _ in failures[:5])}"
           f"{' …' if len(failures) > 5 else ''}）" if failures else ""))
  print("[publish] 失败行重跑本脚本自动补（key 同内容同值，图床不会多出文件）")
  if failures:
    sys.exit(1)


if __name__ == "__main__":
  main()
