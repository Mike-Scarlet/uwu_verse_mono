
import argparse, asyncio, os, re, sys, time

sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.abspath(__file__))))

from python_general_lib.environment_setup.logging_setup import *
import logging
logging.basicConfig(level=logging.INFO, format="[%(asctime)s] %(message)s")

from uwu_crawler.browser.session import BrowserSession
from uwu_crawler.sites.fantia.collect import parse_fanclub_list_html
from uwu_crawler.sites.fantia.consts import FantiaDef
from uwu_crawler.sites.fantia.fetch import FantiaPostGone, FantiaPostPage, FantiaRateLimited
from uwu_crawler.sites.fantia.login import guarantee_fantia_login
from uwu_crawler.sites.fantia.store import FantiaPostStore
from config import CRAWLER_DB_PATH, FANTIA_PROXY_SERVER
from collect_fanclub import (_list_html_path, _norm_ts, _posts_page_url,
                             _split_list_date)

# 多创作者编排入口（档位 1，2026-12-14 定）：单 Playwright 会话轮流 collect + fetch，
# 把几家 fanclub 的 post HTML 囤进本地缓存，分析（parse/resolve，纯离线）之后随便
# 什么时候跑。批量纪律：默认 dry-run 只翻每家第 1 页报数量，--execute 才全量；
# 并发 1，列表页和帖子页共用同一只温和间隔表（站方看到的节奏恒定，不因编排翻倍）；
# HTML 缓存优先，重跑零网络跳过已囤的页和帖，可随时中断续跑。
# 风控迹象（验证码/挑战页/内容降级/403 变多）停表报告站长，不硬闯。
#
#   python scripts/harvest_fanclubs.py https://fantia.jp/fanclubs/17183 12345
#   python scripts/harvest_fanclubs.py --execute 17183 12345
#   python scripts/harvest_fanclubs.py --execute --pages 3 …   # 每家限 3 页试跑
#
# collect/fetch 的单家版本（collect_fanclub.py / fetch_fanclub_posts.py）保留，
# 做单站手术用；本脚本是它们的多家编排：两阶段——先每家翻完列表入库（stat 0），
# 报总量，再逐家把 discovered 队列抓成 HTML 落盘（stat 1）。fanclub_id 在
# collect 时就落库（store.upsert_discovered），fetch 队列按它分家。


class _RateGate:
  """全局温和间隔：所有请求共用一只表（爬虫条款并发 1；节奏 =
  上一次请求完成 -> 间隔 -> 下一次请求开始，与单家脚本同口径）"""

  def __init__(self, interval_s: float):
    self.interval_s = interval_s
    self._last_done = 0.0

  async def wait(self):
    gap = self.interval_s - (time.time() - self._last_done)
    if self._last_done and gap > 0:
      await asyncio.sleep(gap)

  def mark(self):
    self._last_done = time.time()


def _parse_fanclub_ref(s: str) -> int:
  """收 id 或完整地址（https://fantia.jp/fanclubs/{id}）都行"""
  m = re.search(r"fanclubs/(\d+)", s)
  if m:
    return int(m.group(1))
  if s.isdigit():
    return int(s)
  raise argparse.ArgumentTypeError(
      f"认不出 fanclub：{s}（要数字 id 或 https://fantia.jp/fanclubs/{{id}}）")


async def main():
  parser = argparse.ArgumentParser(
      description="fantia 多创作者 harvest：单会话轮流 collect+fetch，囤 HTML 缓存")
  parser.add_argument("fanclubs", type=_parse_fanclub_ref, nargs="+",
                      help="fanclub id 或地址，空格隔开多家")
  parser.add_argument("--execute", action="store_true",
                      help="真跑（默认 dry-run：每家只翻第 1 页报数量，不写库不抓帖）")
  parser.add_argument("--pages", type=int, default=0,
                      help="每家最多翻几页（0=翻完）")
  parser.add_argument("--refresh", action="store_true",
                      help="无视本地列表页缓存，强制重抓")
  parser.add_argument("--interval", type=float, default=2.0,
                      help="请求间温和间隔秒数")
  parser.add_argument("--timeout", type=int, default=7200,
                      help="等人工登录的超时秒数")
  args = parser.parse_args()

  gate = _RateGate(args.interval)
  session = None
  fp: FantiaPostPage | None = None

  async def ensure_browser() -> FantiaPostPage:
    nonlocal session, fp
    if fp is None:
      session = BrowserSession(user_data_dir=FantiaDef.profile_dir,
                               proxy_server=FANTIA_PROXY_SERVER)
      await session.__aenter__()
      await guarantee_fantia_login(session.context, FantiaDef.root_url,
                                   timeout_s=args.timeout)
      page = await session.new_page()
      fp = FantiaPostPage(page)
    return fp

  async def close_browser():
    nonlocal session, fp
    if fp is not None:
      await fp.page.close()
      await session.__aexit__(None, None, None)
      fp = None
      session = None

  collect_stats = {}   # club_id -> {"pages": n, "cards": n, "last_page": hint,
                       #                "new": n, "refreshed": n, "seen": n, "gone": bool}

  async def collect_club(club_id: int, store: FantiaPostStore | None):
    """翻一家 fanclub 的列表页：缓存优先逐页落盘 + 解析。store=None 是 dry-run
    （只看不写库），否则边翻边把卡片 upsert 进库（stat 0，fanclub_id 落家）。"""
    all_cards: dict[int, dict] = {}
    page_no = 1
    last_page_hint = None
    club_gone = False
    while True:
      path = _list_html_path(club_id, page_no)
      if os.path.exists(path) and not args.refresh:
        with open(path, encoding="utf-8") as f:
          html = f.read()
        print(f"[harvest] club {club_id} p{page_no} 缓存命中")
      else:
        await gate.wait()
        fpage = await ensure_browser()
        try:
          html = await fpage.fetch_html(_posts_page_url(club_id, page_no))
        except FantiaPostGone:
          gate.mark()
          print(f"[harvest] club {club_id} p{page_no} 404——fanclub 没了或私密，跳过这家")
          club_gone = True
          break
        gate.mark()
        os.makedirs(os.path.dirname(path), exist_ok=True)
        with open(path, "w", encoding="utf-8") as f:
          f.write(html)
        print(f"[harvest] club {club_id} p{page_no} 抓取落盘")
      data = parse_fanclub_list_html(html, fanclub_id=club_id)
      for c in data["cards"]:
        all_cards.setdefault(c["post_id"], c)
      if last_page_hint is None and data["last_page"]:
        last_page_hint = data["last_page"]
      print(f"[harvest] club {club_id} p{page_no}: {len(data['cards'])} 卡"
            f"  next={data['next_page']}"
            + (f"  last={data['last_page']}" if data["last_page"] else ""))

      if store is None:
        break                       # dry-run 只第 1 页
      if args.pages and page_no >= args.pages:
        break
      if data["next_page"] is None:
        break                       # rel=next 没了 = 最后一页
      if last_page_hint and page_no >= last_page_hint:
        break
      page_no += 1

    stat = {"pages": page_no, "cards": len(all_cards),
            "last_page": last_page_hint, "gone": club_gone,
            "new": 0, "refreshed": 0, "seen": 0, "signals": []}
    if store is not None and not club_gone:
      for card in all_cards.values():
        posted_at, updated_at = _split_list_date(card)
        status = store.upsert_discovered(
            card["post_id"], FantiaDef.post_url(card["post_id"]),
            title=card.get("title") or "", posted_at=posted_at,
            updated_at=updated_at, fanclub_id=club_id, commit=False)
        stat[status] = stat.get(status, 0) + 1
        if status == "seen":
          row = store.get_post(card["post_id"])
          new_ts, old_ts = _norm_ts(updated_at), _norm_ts(row.updated_at)
          if new_ts and old_ts and new_ts != old_ts:
            stat["signals"].append(card["post_id"])
      store.commit()   # 一家攒一批：6000 卡逐条 fsync ≈15 分钟，整批一次提交
    collect_stats[club_id] = stat

  # ---- 阶段 1：每家翻列表（dry-run 只第 1 页报数量） ----
  fetch_stats: dict[int, dict] = {}
  rate_limited = False
  try:
    with FantiaPostStore(CRAWLER_DB_PATH) as store:
      for club_id in args.fanclubs:
        try:
          await collect_club(club_id, store if args.execute else None)
        except FantiaRateLimited as e:
          # 爬虫条款：风控迹象停表报告站长，不硬闯。已落盘的页都在，冷却后续跑
          rate_limited = True
          print(f"[harvest] {e}")
          print("[harvest] 列表页被站方限流（429/403）——整批停，冷却或换出口后重跑本脚本续")
          break
        stat = collect_stats[club_id]
        if stat["gone"]:
          continue
        line = (f"[harvest] club {club_id} collect：翻 {stat['pages']} 页，"
                f"卡片 {stat['cards']} 个")
        if stat["last_page"]:
          line += f"（分页线索 last_page={stat['last_page']}）"
        if args.execute:
          line += (f"；入库 新 {stat['new']} / 刷新 {stat['refreshed']}"
                   f" / 已收编 {stat['seen']}")
          if stat["signals"]:
            line += f"；「更新」时间戳变化 {len(stat['signals'])} 帖（增量信号）"
        print(line)

    if not args.execute:
      est = sum(s["last_page"] * 20 if s["last_page"] else s["cards"]
                for s in collect_stats.values() if not s["gone"])
      print(f"[harvest] dry-run 不写库不抓帖；{len(args.fanclubs)} 家全量预计 ≈{est} 帖以内，"
            f"--execute 全量翻页 + 逐家 fetch 囤缓存")
      return

    # ---- 阶段 2：逐家 fetch discovered 队列（缓存优先，重跑自动续） ----
    with FantiaPostStore(CRAWLER_DB_PATH) as store:
      fpage = await ensure_browser()   # 整个 fetch 阶段共用这一个会话一个页
      for club_id in args.fanclubs:
        if rate_limited or collect_stats[club_id]["gone"]:
          continue
        queue = [p for p in store.pending_fetch() if p.fanclub_id == club_id]
        cached_ids = set()
        for p in queue:
          if os.path.exists(FantiaDef.post_html_path(p.post_id)):
            cached_ids.add(p.post_id)
            # HTML 已在盘上但登记被打断（落盘->登记窗口被杀）：补登记收回流程，零网络
            store.upsert_post(p.post_id, p.url)
        to_fetch = [p for p in queue if p.post_id not in cached_ids]
        est_min = len(to_fetch) * (args.interval + 3) / 60
        print(f"[harvest] club {club_id} fetch：队列 {len(queue)} 帖"
              f"（缓存已有 {len(cached_ids)} 跳过），拟抓 {len(to_fetch)} 帖，"
              f"预计 ≈{est_min:.0f} 分钟")
        fs = {"queue": len(queue), "cached": len(cached_ids),
              "ok": 0, "gone": 0, "fail": 0}
        done = 0
        for post in to_fetch:
          await gate.wait()
          try:
            html = await fpage.fetch_html(post.url)
            gate.mark()
            FantiaDef.save_post_html(post.post_id, html)
            store.upsert_post(post.post_id, post.url)   # 重抓即更新：stat -> 1
            fs["ok"] += 1
            note = "ok"
          except FantiaPostGone:
            gate.mark()
            store.mark_out_of_scope(post.post_id)
            fs["gone"] += 1
            note = "404 已删帖 -> 5"
          except FantiaRateLimited as e:
            # 爬虫条款：风控迹象停表报告站长，不硬闯。此帖和后面未抓的留队列，
            # 冷却（几分钟到几小时）或换出口后重跑同命令自动续
            gate.mark()
            rate_limited = True
            print(f"[harvest] {e}")
            print("[harvest] 帖子页被站方限流（429/403）——整批停，不硬闯")
            break
          except Exception as e:
            gate.mark()
            store.mark_fetch_failed(post.post_id)
            fs["fail"] += 1
            note = f"FAIL -> -1 ({type(e).__name__}: {e})"
          done += 1
          print(f"[harvest] club {club_id} {post.post_id} {note}  ({done}/{len(to_fetch)})")
        fetch_stats[club_id] = fs
  finally:
    await close_browser()

  print("[harvest] ==== 收工汇总 ====")
  for club_id in args.fanclubs:
    cs = collect_stats[club_id]
    if cs["gone"]:
      print(f"  club {club_id}: fanclub 404，全程跳过")
      continue
    line = f"  club {club_id}: 列表 {cs['pages']} 页 / 卡片 {cs['cards']}"
    if club_id in fetch_stats:
      fs = fetch_stats[club_id]
      line += (f"；fetch 抓 {fs['ok']} / 缓存跳过 {fs['cached']}"
               f" / 404 {fs['gone']} / 失败 {fs['fail']}")
    print(line)
  total_fail = sum(fs["fail"] for fs in fetch_stats.values())
  if total_fail:
    print(f"[harvest] 失败 {total_fail} 帖：重跑本脚本自动补（缓存优先，成功的不会再请求）")
  if rate_limited:
    print("[harvest] 因限流提前收批：剩余队列原样在库，冷却后重跑同命令自动续")
  print("[harvest] 下一步（纯离线零网络）：python scripts/parse_fanclub_posts.py")


if __name__ == "__main__":
  try:
    asyncio.run(main())
  except KeyboardInterrupt:
    print("[harvest] 中断：已落盘的页和帖都在，重跑本脚本自动续（缓存优先）")
