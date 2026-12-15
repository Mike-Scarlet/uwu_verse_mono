
import argparse, asyncio, os, sys, time
from datetime import datetime

sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.abspath(__file__))))

from python_general_lib.environment_setup.logging_setup import *
import logging
logging.basicConfig(level=logging.INFO, format="[%(asctime)s] %(message)s")

from uwu_crawler.browser.session import BrowserSession
from uwu_crawler.sites.fantia.collect import parse_fanclub_list_html
from uwu_crawler.sites.fantia.consts import FantiaDef
from uwu_crawler.sites.fantia.fetch import FantiaPostPage, FantiaRateLimited
from uwu_crawler.sites.fantia.login import guarantee_fantia_login
from uwu_crawler.sites.fantia.store import FantiaPostStore
from config import CRAWLER_DB_PATH, DEFAULT_FANCLUB_ID, FANTIA_PROXY_SERVER

# collect 入口：翻 fanclub posts 列表页，落 stat 0 discovered 行（列表 meta：
# 占位标题 + 「更新」时间戳——增量重抓信号，PLAN fanclub collect 一条）。
# 批量纪律：默认 dry-run 只看第 1 页报数量不写库，--execute 才全量翻页入库；
# 并发 1，页间温和间隔。列表页 HTML 缓存优先落 data/fantia/fanclub/{fanclub}_p{n}.html，
# --refresh 强制重抓（缓存命中页零网络）。
# 列表时间戳（分钟精度 JST）与详情页 JSON-LD（ISO +09:00）格式不同，
# 增量比对在入库时归一到 naive datetime 再比。
#
#   python scripts/collect_fanclub.py                  # dry-run：第 1 页 + 报数量
#   python scripts/collect_fanclub.py --execute        # 全量翻页入库
#   python scripts/collect_fanclub.py --execute --pages 3   # 限页数试跑

_PAGE_INTERVAL_S = 2.0   # 页间温和间隔（爬虫条款：并发 1，逐页温和）


def _posts_page_url(fanclub_id: int, page_no: int) -> str:
  return f"{FantiaDef.root_url}/fanclubs/{fanclub_id}/posts?page={page_no}"


def _list_html_path(fanclub_id: int, page_no: int) -> str:
  return os.path.join(FantiaDef.data_dir, "fanclub", f"{fanclub_id}_p{page_no}.html")


def _norm_ts(s: str) -> datetime | None:
  """列表卡 '2026-12-07 23:18' 与 JSON-LD '2026-12-07T23:18:27+09:00' 归一成
  naive datetime（两边都是站方 JST 显示时间，去时区后同钟点可比）。
  列表只有分钟精度，截到分钟比，免得秒级差异误报增量信号"""
  if not s:
    return None
  s = s.strip().replace("T", " ")
  for fmt in ("%Y-%m-%d %H:%M:%S%z", "%Y-%m-%d %H:%M:%S", "%Y-%m-%d %H:%M", "%Y-%m-%d"):
    try:
      dt = datetime.strptime(s, fmt)
      return dt.replace(tzinfo=None, second=0, microsecond=0)
    except ValueError:
      continue
  return None


def _split_list_date(card: dict) -> tuple[str, str]:
  """卡片时间戳按种类分到 posted_at / updated_at（没见过的种类先当更新时间收）"""
  if card.get("date_kind") == "投稿":
    return card.get("date") or "", ""
  return "", card.get("date") or ""


async def main():
  parser = argparse.ArgumentParser(description="fantia collect：fanclub 列表翻页，落 discovered meta")
  parser.add_argument("--fanclub", type=int, default=DEFAULT_FANCLUB_ID, help="fanclub id")
  parser.add_argument("--execute", action="store_true",
                      help="真跑：全量翻页入库（默认 dry-run 只看第 1 页报数量）")
  parser.add_argument("--pages", type=int, default=0, help="最多翻几页（0=翻完）")
  parser.add_argument("--refresh", action="store_true", help="无视本地列表页缓存，强制重抓")
  args = parser.parse_args()

  all_cards: dict[int, dict] = {}   # post_id -> card（跨页去重，页序保留）
  page_no = 1
  last_page_hint = None
  last_fetch_time = 0.0

  # 浏览器按需启动：所有要看的页都有缓存时，一次都不开（登录检查也跳过）
  session = None
  fp: FantiaPostPage | None = None

  async def ensure_browser() -> FantiaPostPage:
    nonlocal session, fp
    if fp is None:
      session = BrowserSession(user_data_dir=FantiaDef.profile_dir,
                               proxy_server=FANTIA_PROXY_SERVER)
      await session.__aenter__()
      await guarantee_fantia_login(session.context, FantiaDef.root_url, timeout_s=7200)
      page = await session.new_page()
      fp = FantiaPostPage(page)
    return fp

  async def get_page_html(n: int) -> str:
    """列表页取 HTML：缓存优先；真请求前温和间隔（离上次请求 _PAGE_INTERVAL_S）"""
    nonlocal last_fetch_time
    path = _list_html_path(args.fanclub, n)
    if os.path.exists(path) and not args.refresh:
      with open(path, encoding="utf-8") as f:
        html = f.read()
      print(f"[collect] p{n} 缓存命中（{os.path.basename(path)}）")
      return html
    gap = time.time() - last_fetch_time
    if last_fetch_time and gap < _PAGE_INTERVAL_S:
      await asyncio.sleep(_PAGE_INTERVAL_S - gap)
    fpage = await ensure_browser()
    html = await fpage.fetch_html(_posts_page_url(args.fanclub, n))
    last_fetch_time = time.time()
    os.makedirs(os.path.dirname(path), exist_ok=True)
    with open(path, "w", encoding="utf-8") as f:
      f.write(html)
    print(f"[collect] p{n} 抓取落盘")
    return html

  while True:
    html = await get_page_html(page_no)
    data = parse_fanclub_list_html(html, fanclub_id=args.fanclub)
    for c in data["cards"]:
      all_cards.setdefault(c["post_id"], c)
    if last_page_hint is None and data["last_page"]:
      last_page_hint = data["last_page"]
    print(f"[collect] p{page_no}: {len(data['cards'])} 卡  next={data['next_page']}"
          + (f"  分页线索 last={data['last_page']}" if data["last_page"] else ""))

    if not args.execute:
      break                       # dry-run 只第 1 页
    if args.pages and page_no >= args.pages:
      break
    if data["next_page"] is None:
      break                       # rel=next 没了 = 最后一页
    if last_page_hint and page_no >= last_page_hint:
      break
    page_no += 1

  if fp is not None:
    await fp.page.close()
    await session.__aexit__(None, None, None)

  report = (f"[collect] fanclub {args.fanclub} 共翻 {page_no} 页，卡片去重 {len(all_cards)} 个"
            + (f"（分页线索 last_page={last_page_hint}）" if last_page_hint else ""))
  if not args.execute:
    approx = last_page_hint * 20 if last_page_hint else len(all_cards)
    print(f"{report}  dry-run 不写库")
    print(f"[collect] 全量预计 ≈{approx} 帖以内；--execute 全量翻页入库")
    return

  with FantiaPostStore(CRAWLER_DB_PATH) as store:
    counts = {"new": 0, "refreshed": 0, "seen": 0}
    update_signals = []
    for card in all_cards.values():
      posted_at, updated_at = _split_list_date(card)
      status = store.upsert_discovered(
          card["post_id"], FantiaDef.post_url(card["post_id"]),
          title=card.get("title") or "", posted_at=posted_at, updated_at=updated_at,
          fanclub_id=args.fanclub, commit=False)
      counts[status] = counts.get(status, 0) + 1
      if status == "seen":
        row = store.get_post(card["post_id"])
        new_ts, old_ts = _norm_ts(updated_at), _norm_ts(row.updated_at)
        if new_ts and old_ts and new_ts != old_ts:
          update_signals.append(card["post_id"])
    store.commit()   # 全量攒一批提交（逐条 fsync 在大 club 上要十几分钟）

  print(f"{report}")
  print(f"[collect] 入库：新 {counts.get('new', 0)} / 列表刷新 {counts.get('refreshed', 0)}"
        f" / 已收编（meta 不动）{counts.get('seen', 0)}")
  if update_signals:
    print(f"[collect] 「更新」时间戳有变化 {len(update_signals)} 帖（增量信号，重抓决定权在批量层）："
          f"{sorted(update_signals)}")

if __name__ == "__main__":
  try:
    asyncio.run(main())
  except FantiaRateLimited as e:
    print(f"[collect] {e}")
    print("[collect] 列表页被站方限流（429/403）——整批停（爬虫条款），冷却或换出口后重跑本脚本续")
  except KeyboardInterrupt:
    print("[collect] 中断：已落盘的页都在，重跑本脚本自动续（缓存优先）")
