

import re
from urllib.parse import urlparse

# 创作者级额外解析钩子：某些创作者的 post 需要专项解析，按 fanclub_id 注册在
# HOOKS，parse_post.py / parse_fanclub_posts.py 解析完基础结构后调
# apply_creator_hooks（就地改写 parsed dict）；没注册的创作者原样返回。
#
# 287291 ミラ（ありすほすぴたる，2026-12-12 实测 162 帖）：发帖是模板化的，
# 媒体链接的形态和位置固定——
#   - d***e.com 作品链接：三种形态（锚文本=作品名 / 裸 URL 独占一行 /
#     {dlsite} 字面量做锚文本），一个帖 1~11 个（索引帖最多）
#   - fantia 自家商品页 /products/{id}：每帖恰好一个，product id 随帖不同。
#     站长拍板（2026-12-12）：ミラ的 fantia 商品 <a> 一律跳过、不作媒体候选
#     ——此决策只针对ミラ（钩子按 fanclub_id 注册，天然不外溢）；
#     其他创作者的 fantia 商品怎么处理，等出现再议
#   - 自引用/外围噪声：リクエストフォーム（google forms、form-mailer）、
#     UwU Player 官网、SNS（twitter/pixiv）、FANBOX 帖、帖内 album_image 相对链接
# 钩子把 body_links 重组成 parsed['media_refs'] 三桶，默认字段一律不动；
# 被跳过的 fantia 商品链接落 other 桶（url 保留，body_links 本身也全量留档）。
# 媒体识别主路仍是 resolve 的商店域名表扫描（D53）。

_DLSITE_CODE_RE = re.compile(r"product_id/([A-Z]{2,3}\d+)")


def _classify_links(body_links: list[dict]) -> dict:
  """body_links -> 三桶：dlsite 作品 / FANBOX 帖 / 其余（fantia 商品按拍板跳过，
  连同其他噪声落 other，含 host 标注）"""
  dlsite, fanbox, other = [], [], []
  for link in body_links or []:
    url = link.get("url") or ""
    host = (urlparse(url).hostname or "").lower()
    if host.endswith("dlsite.com"):
      m = _DLSITE_CODE_RE.search(url)
      if m:
        dlsite.append({"code": m.group(1), "url": url})
        continue
    elif host.endswith("fanbox.cc"):
      fanbox.append({"url": url})
      continue
    other.append({"url": url, "host": host or "<relative>"})
  return {"dlsite_works": dlsite, "fanbox_posts": fanbox, "other": other}


class MiraHook:
  """287291：模板化发帖，body_links 分桶进 parsed['media_refs']"""

  def __call__(self, parsed: dict) -> dict:
    parsed["media_refs"] = _classify_links(parsed.get("body_links"))
    return parsed


HOOKS: dict[int, object] = {
    287291: MiraHook(),
}


def apply_creator_hooks(fanclub_id: int, parsed: dict) -> dict:
  """命中 fanclub_id 的钩子就地改写 parsed；没注册的创作者原样返回"""
  hook = HOOKS.get(fanclub_id)
  if hook is not None:
    hook(parsed)
  return parsed
