"""回灌导出纯逻辑（契约 docs/backfill.md）：状态库行 -> 导出 JSON 的 dict。

只做筛选与字段映射，不碰库不碰网络；sqlite 读取和落盘在 scripts/export_backfill.py。
导出规则见契约「导出哪些」：帖子按 is_script_post 筛不按 stat；作品只导 stat 1/2，
下架（work_gone）与映射不出 media_type 的不导、从引用帖剪 key；剪空的帖不导；
access 判不了的帖 is_paid 没法填（契约不设缺省值），同样不导并报出来。
"""

from uwu_crawler.sites.fantia.consts import FantiaDef

# 作品形式 -> media_type 的映射表（2026-12-13 站长拍板）。只收拍过板的两条，
# 别的标签（漫画/CG/游戏等）不造类型：跳过并上报，真出现再看要不要扩表。
VIDEO_FORMS = {"動画"}
AUDIO_FORMS = {"ボイス・ASMR"}

# 只导收编完的作品：1 resolved（有封面）/ 2 resolved_no_thumb（商店没封面，合法）。
# 3 work_gone 下架、0/-1/-2 还没收编完，都不导。
EXPORTABLE_STATS = (1, 2)


def media_type_of(work_formats):
  """作品形式标签列表 -> "video" / "audio"；映射表外交 None（调用方跳过并上报）"""
  forms = set(work_formats or [])
  if forms & VIDEO_FORMS:
    return "video"   # 動画优先：有视频按视频算，视频本身带音轨
  if forms & AUDIO_FORMS:
    return "audio"
  return None


def build_dump(media_rows, post_rows):
  """把状态库的行变成契约形状的 dict，返回 (dump, report)。

  media_rows：全部 MediaItem 行的 dict，键 key/stat/title/work_formats/genres/
  circle_name/circle_url/thumbnail_key/platform/url（json 列已在脚本层解开）。
  post_rows：全部 FantiaPostItem 行的 dict，键 post_id/url/posted_at/fanclub_id/
  access/script_kinds/is_script_post/fanclub_name/media_keys（parsed_json 已解开）。

  report 汇总导出数与跳过/剪 key 的明细，由脚本层打印：
    media_kept / post_kept / non_script_posts
    media_skipped [(key, 原因)] / download_skipped [(key, 原因)]
    pruned_keys [(post_id, key, 原因)] / post_skipped [(post_id, 原因)]
  """
  report = {
      "media_kept": 0, "post_kept": 0, "non_script_posts": 0,
      "media_skipped": [], "download_skipped": [],
      "pruned_keys": [], "post_skipped": [],
  }

  # 作品这关先过：过不了的原因记下，剪 key 时引用它说清为什么剪
  skip_reason = {}
  media_out = []
  for m in media_rows:
    key = (m.get("key") or "").strip()
    if not key:
      report["media_skipped"].append(("<无 key>", "记录没有 key"))
      continue
    stat = int(m.get("stat") or 0)
    if stat not in EXPORTABLE_STATS:
      skip_reason[key] = "下架（work_gone）" if stat == 3 else f"未收编完（stat {stat}）"
      report["media_skipped"].append((key, skip_reason[key]))
      continue
    if not (m.get("title") or "").strip():
      skip_reason[key] = "缺标题（商店页没取到注册原名）"
      report["media_skipped"].append((key, skip_reason[key]))
      continue
    if not (m.get("circle_name") or "").strip():
      skip_reason[key] = "缺圆名"
      report["media_skipped"].append((key, skip_reason[key]))
      continue
    media_type = media_type_of(m.get("work_formats"))
    if media_type is None:
      labels = "、".join(m.get("work_formats") or []) or "（形式为空）"
      skip_reason[key] = f"作品形式映射不出 media_type：{labels}"
      report["media_skipped"].append((key, skip_reason[key]))
      continue
    entry = {
        "key": key,
        "title": m["title"].strip(),
        "media_type": media_type,
        "thumbnail_key": m.get("thumbnail_key") or "",
        "circle": {"name": m["circle_name"].strip(), "homepage_url": m.get("circle_url") or ""},
        "genres": list(m.get("genres") or []),
    }
    if (m.get("platform") or "") and (m.get("url") or ""):
      entry["downloads"] = [{"platform": m["platform"], "url": m["url"]}]
    else:
      report["download_skipped"].append((key, "缺 platform 或 url"))
    media_out.append(entry)
    report["media_kept"] += 1
  media_out.sort(key=lambda e: e["key"])
  exported = {e["key"] for e in media_out}

  # 帖子这关：非脚本帖整体不导；引用的作品一个个对上面那关的结果，剪完为空不导
  posts_out = []
  for p in post_rows:
    pid = p.get("post_id")
    if not p.get("is_script_post"):
      report["non_script_posts"] += 1
      continue
    if not (p.get("url") or ""):
      report["post_skipped"].append((pid, "缺 url"))
      continue
    fanclub_id = p.get("fanclub_id")
    if not fanclub_id:
      report["post_skipped"].append((pid, "没有 fanclub id，认不了脚本创作者"))
      continue
    access = p.get("access")
    if access not in ("free", "paid", "mixed"):
      report["post_skipped"].append((pid, f"access 判不了（{access!r}），is_paid 没法填"))
      continue
    kept = [k for k in (p.get("media_keys") or []) if k in exported]
    for k in (p.get("media_keys") or []):
      if k not in exported:
        report["pruned_keys"].append((pid, k, skip_reason.get(k, "不在本份作品清单里")))
    if not kept:
      if not (p.get("media_keys") or []):
        # resolve 零候选挂着（stat 6 deferred）的帖：收编后重跑导出就能进来
        report["post_skipped"].append((pid, "没有媒体引用（resolve 零候选挂着，收编后重跑导出）"))
      else:
        report["post_skipped"].append((pid, f"引用的作品剪完为空（{len(p.get('media_keys') or [])} 个引用全被剪）"))
      continue
    fanclub_id = int(fanclub_id)
    posts_out.append({
        "url": p["url"],
        "platform": "fantia",
        "platform_post_id": str(pid),
        "published_at": p.get("posted_at") or "",
        "is_paid": access in ("paid", "mixed"),   # 含付费分节的都算，mixed 也是（D55）
        "kinds": list(p.get("script_kinds") or []),
        "script_creator": {
            "platform": "fantia",
            "author_id": str(fanclub_id),
            # 名字拿不到落占位——契约认这个占位，别让整条帖为一个名字卡住
            "name": (p.get("fanclub_name") or "").strip() or f"fanclub {fanclub_id}",
            "url": FantiaDef.fanclub_url(fanclub_id),
        },
        "media_keys": kept,
    })
    report["post_kept"] += 1
  posts_out.sort(key=lambda e: int(e["platform_post_id"]))

  return {"version": 1, "media": media_out, "posts": posts_out}, report
