
import json
import os

# fantia 站点常量与落盘路径。HTML 落 data/fantia/posts/{id}.html（fetch），
# 解析 JSON 落 data/fantia/parsed/{id}.json（parse），data/ 整体 gitignore。
# 路径一律算绝对路径，脚本从哪个目录跑都不受影响。

# consts.py -> sites/fantia -> sites -> uwu_crawler -> crawler
_project_root = os.path.dirname(os.path.dirname(os.path.dirname(
    os.path.dirname(os.path.abspath(__file__)))))


class FantiaDef:
  root_url = "https://fantia.jp"
  profile_dir = os.path.join(_project_root, "browser_session_fantia")
  data_dir = os.path.join(_project_root, "data", "fantia")
  posts_dir = os.path.join(data_dir, "posts")
  parsed_dir = os.path.join(data_dir, "parsed")

  @classmethod
  def post_url(cls, post_id: int) -> str:
    return f"{cls.root_url}/posts/{post_id}"

  @classmethod
  def fanclub_url(cls, fanclub_id: int) -> str:
    return f"{cls.root_url}/fanclubs/{fanclub_id}"

  @classmethod
  def post_html_path(cls, post_id: int) -> str:
    return os.path.join(cls.posts_dir, f"{post_id}.html")

  @classmethod
  def parsed_json_path(cls, post_id: int) -> str:
    return os.path.join(cls.parsed_dir, f"{post_id}.json")

  @classmethod
  def save_post_html(cls, post_id: int, html: str):
    os.makedirs(cls.posts_dir, exist_ok=True)
    with open(cls.post_html_path(post_id), "w", encoding="utf-8") as f:
      f.write(html)

  @classmethod
  def load_post_html(cls, post_id: int) -> str:
    with open(cls.post_html_path(post_id), "r", encoding="utf-8") as f:
      return f.read()

  @classmethod
  def save_parsed_json(cls, post_id: int, parsed: dict):
    os.makedirs(cls.parsed_dir, exist_ok=True)
    with open(cls.parsed_json_path(post_id), "w", encoding="utf-8") as f:
      json.dump(parsed, f, ensure_ascii=False, indent=2)
