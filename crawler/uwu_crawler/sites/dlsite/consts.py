
import os
import re
from urllib.parse import urlparse

# dlsite 站点常量与落盘路径。作品页 HTML 落 data/dlsite/works/{code}.html
# （R18 页面 HTML 只留 data/，不进库——爬虫条款）。路径一律绝对路径。

# consts.py -> sites/dlsite -> sites -> uwu_crawler -> crawler
_project_root = os.path.dirname(os.path.dirname(os.path.dirname(
    os.path.dirname(os.path.abspath(__file__)))))


class DlsiteDef:
  root_url = "https://www.dlsite.com"
  profile_dir = os.path.join(_project_root, "browser_session_dlsite")
  data_dir = os.path.join(_project_root, "data", "dlsite")
  works_dir = os.path.join(data_dir, "works")
  images_dir = os.path.join(data_dir, "images")   # 封面本体（进图床是 submit 前的事，D9/D31）
  webp_dir = os.path.join(data_dir, "webp")       # 成品 WebP，按图床 key 镜像落盘（D54）

  @classmethod
  def work_url(cls, code: str) -> str:
    """作品码 -> 规范作品页地址（用码拼，不用正文链接原样——原文可能带 tracking 参数）"""
    return f"{cls.root_url}/maniax/work/=/product_id/{code}.html"

  @classmethod
  def work_html_path(cls, code: str) -> str:
    return os.path.join(cls.works_dir, f"{code}.html")

  @classmethod
  def webp_path(cls, key: str) -> str:
    """成品 WebP 落盘路径：与图床目录布局一致（key 形如 ab/cdef….webp，含一级子目录）"""
    return os.path.join(cls.webp_dir, *key.split("/"))

  @classmethod
  def work_image_path(cls, code: str, url: str) -> str:
    """封面本体落盘路径：扩展名跟 URL 走（.jpg/.webp/.png）"""
    ext = os.path.splitext(urlparse(url).path)[1] or ".jpg"
    return os.path.join(cls.images_dir, f"{code}{ext}")

  @classmethod
  def save_work_html(cls, code: str, html: str):
    os.makedirs(cls.works_dir, exist_ok=True)
    with open(cls.work_html_path(code), "w", encoding="utf-8") as f:
      f.write(html)

  @classmethod
  def load_work_html(cls, code: str) -> str:
    with open(cls.work_html_path(code), "r", encoding="utf-8") as f:
      return f.read()

  @classmethod
  def save_work_image(cls, code: str, url: str, data: bytes) -> str:
    """封面本体落盘，返回落盘路径。已存在则跳过（幂等）"""
    os.makedirs(cls.images_dir, exist_ok=True)
    path = cls.work_image_path(code, url)
    if os.path.exists(path):
      return path
    with open(path, "wb") as f:
      f.write(data)
    return path


# 作品码：product_id/ 后的 2-3 位字母 + 数字（RJ/VJ/BJ 开头为主）
_CODE_RE = re.compile(r"product_id/([A-Z]{2,3}\d+)")


def media_code_from_url(url: str) -> str | None:
  """商店链接 -> 作品码；不是作品页链接返回 None（resolve 阶段的域名匹配后调用）"""
  m = _CODE_RE.search(url or "")
  return m.group(1) if m else None
