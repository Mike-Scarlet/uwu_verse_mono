
import json
import os

from uwu_crawler.sites.fantia.parse import parse_post_html

# 解析单测：fixture = 登录态真实抓下来的全年齢帖（4363318，ミラクルブ的公告帖）。
# 状态机流转单测见 test_fantia_store.py（纯 sqlite）。

_FIXTURE = os.path.join(os.path.dirname(os.path.abspath(__file__)),
                        "fixtures", "fantia_post_4363318.html")


def _parse_fixture() -> dict:
  with open(_FIXTURE, encoding="utf-8") as f:
    return parse_post_html(f.read(), post_id=4363318)


def test_json_ld_fields():
  parsed = _parse_fixture()
  assert parsed["post_id"] == 4363318
  assert parsed["url"] == "https://fantia.jp/posts/4363318"
  assert parsed["posted_at"] == "2026-12-07T23:17:20+09:00"
  assert parsed["updated_at"] == "2026-12-07T23:18:27+09:00"
  assert parsed["creator_name"] == "ミラ"
  assert parsed["creator_url"] == "https://fantia.jp/fanclubs/287291"


def test_title_sources():
  """DOM h1 是干净标题；og:title 剥尾巴后带【tag】前缀，进 title_display"""
  parsed = _parse_fixture()
  assert parsed["title"] == ("UwU Player v0.6.3 アップデート：メディアとフォルダの"
                             "削除と「長押しで倍速再生」を追加")
  assert parsed["headline"] == parsed["title"]
  assert parsed["title_display"].startswith("【UwUPlayer】")
  assert parsed["title_display"].endswith("を追加")   # 站点尾巴已剥掉


def test_fanclub_and_tags():
  parsed = _parse_fixture()
  assert parsed["fanclub_id"] == 287291
  assert parsed["fanclub_name"] == "ミラクルブ"
  assert parsed["fanclub_user_name"] == "にゃぅぅぅ～"
  assert "UwUPlayer" in parsed["tags"]


def test_body_and_plans():
  parsed = _parse_fixture()
  assert parsed["is_logged_in"] is True
  assert "いつもUwU Playerをご利用いただき" in parsed["body_text"]
  assert len(parsed["body_sections"]) >= 1
  # fanclub 侧栏档位块
  names = [p["name"] for p in parsed["plans"]]
  assert "ミラクルシャード" in names
  prices = {p["name"]: p["price_per_month"] for p in parsed["plans"]}
  assert prices["ミラクルシャード"].startswith("0円")


def test_body_links():
  """正文链接是媒体识别的输入（D53）：公告帖只有应用官网和站内链接，无商店媒体"""
  parsed = _parse_fixture()
  assert any("uwuplayer.com" in l["url"] for l in parsed["body_links"])
  assert not any("dlsite" in l["url"] for l in parsed["body_links"])


def test_flags():
  parsed = _parse_fixture()
  assert parsed["thumbnail_url"].startswith("https://c.fantia.jp/")
  assert "UwU Player" in parsed["description"]
  # is_r18 / media_guess 已删（D53）：站内不做 R18 评级，番号识别走商店页
  assert "is_r18" not in parsed
  assert "media_guess" not in parsed


def test_real_fixture_post_level():
  """公告帖（播放器更新）帖级判定：无内容节 -> access None；播放器 tag 不是脚本种类，
  且播放器帖不走文件名兜底（正文里的 funscript 字样是功能说明）-> 非脚本帖"""
  parsed = _parse_fixture()
  assert parsed["content_sections"] == []
  assert parsed["access"] is None
  assert parsed["script_kinds"] == []
  assert parsed["script_kind_unknown"] == []
  assert parsed["is_script_post"] is False


# ---- 内容节档位与帖级判定（2026-12-12 拍板的三档/短码规则）----
# 合成最小 post 页做分支单测：nav 形态照 2026-12-12 实站勘察（a.post-content-nav-item
# + is-lock + .state 文案），内容全年齢無害；真实形态回归在上面 4363318 fixture 里。

def _synth_html(sections, tags=None, files=None) -> str:
  """sections: [(档位标签文案, locked)]；tags: 帖 tag（进埋点 JSON-LD 的位置不关键，
  parse 直接收 list）；files: 附件名（落正文文件一覧）"""
  lis = []
  for i, (state_text, locked) in enumerate(sections, 1):
    lock = " is-lock" if locked else ""
    lis.append(
        f'<li><a href="#post-content-id-{i}" class="post-content-nav-item{lock}">'
        f'<div class="left"><div class="meta"><span class="state">'
        f'<i class="fa fa-heart fa-fw"></i>{state_text}</span></div>'
        f'<div class="title"><span>テストコンテンツ{i}</span></div></div></a></li>')
  body = ""
  if files:
    listing = "\n".join(files)
    body = (f'<div class="wysiwyg-editor"><div class="ql-editor">'
            f'<p>-- ファイル一覧 --</p><p>{listing}</p></div></div>')
  tags_json = json.dumps(tags or [])
  return f"""<html><head><meta charset="utf-8">
<title>テスト</title></head><body>
<h1 class="post-title">テスト投稿</h1>
<script type="application/ld+json">{{"@type": "Article", "headline": "テスト投稿"}}</script>
<script type="application/ld+json">{{"event": "content_viewed", "content_id": 999001,
  "tag": {tags_json}}}</script>
{body}
<nav class="post-content-nav-items mt-30 mb-30"><ul>{"".join(lis)}</ul></nav>
</body></html>"""


def _parse_synth(sections, tags=None, files=None) -> dict:
  return parse_post_html(_synth_html(sections, tags, files), post_id=999001)


_OPEN = "一般公開（ファンクラブ会員以外も閲覧可）"
_T0 = "ミラクルシャード（0円）以上限定"
_T300 = "ミラクルクリスタル（300円）以上限定"
_T100 = "なにか（100円）以上限定"


def test_sections_parsed_with_tiers():
  parsed = _parse_synth([(_OPEN, False), (_T0, True), (_T300, True)])
  ss = parsed["content_sections"]
  assert [s["price_yen"] for s in ss] == [None, 0, 300]
  assert [s["plan_name"] for s in ss] == ["", "ミラクルシャード", "ミラクルクリスタル"]
  assert [s["locked"] for s in ss] == [False, True, True]
  assert ss[0]["state"].startswith("一般公開") and ss[2]["state"].endswith("以上限定")
  assert parsed["access"] == "mixed"   # 纯免费 + 付费档并存 -> 免费加付费


def test_access_three_tiers():
  free = _parse_synth([(_OPEN, False), (_T0, True)])
  assert free["access"] == "free"          # 公开 + 0円档 -> 纯免费
  paid = _parse_synth([(_T300, True)])
  assert paid["access"] == "paid"          # 只有付费档 -> 纯付费
  paid2 = _parse_synth([(_T100, True), (_T300, True)])
  assert paid2["access"] == "paid"         # 两种付费档也只有付费侧
  assert _parse_synth([])["access"] is None   # 无内容节


def test_script_kinds_from_tags():
  parsed = _parse_synth([], tags=["funscript", "A10ピストンSA", "A10サイクロンSA",
                                  "CSV", "無料"])
  assert parsed["script_kinds"] == ["L0", "PST", "CYC"]
  assert parsed["script_kind_unknown"] == []
  assert parsed["is_script_post"] is True


def test_script_kinds_unknown_tag_reported():
  """清单外 tag（如 UFO 系列）：不造码，进 script_kind_unknown 由编排层上报"""
  parsed = _parse_synth([], tags=["funscript", "A10UFO"])
  assert "L0" in parsed["script_kinds"]
  assert parsed["script_kind_unknown"] == ["A10UFO"]


def test_script_kinds_from_filenames():
  """不打 tag 的创作者：附件名兜底。裸 .funscript -> L0；设备前缀 csv -> 按设备映射；
  认不出的 csv 前缀（作品名）静默交空"""
  parsed = _parse_synth([], tags=[], files=[
      "A10ピストンSA_test_work.funscript",
      "A10ピストンSA_test_work.csv",
      "A10サイクロンSA_test_work.csv",
      "somebodys_work_track01.csv",
  ])
  assert parsed["script_kinds"] == ["L0", "PST", "CYC"]
  assert parsed["script_kind_unknown"] == []
  assert parsed["is_script_post"] is True


def test_script_kinds_out_of_list_reported():
  """清单外设备（A10UFO 前缀）与震动轴 token（vib/v0）：上报不造码"""
  parsed = _parse_synth([], tags=[], files=[
      "A10UFO_scene01.csv",
      "A10ピストンSA_sample.vib.funscript",
  ])
  assert sorted(parsed["script_kind_unknown"]) == ["A10UFO", "vib"]
  assert parsed["script_kinds"] == []   # vib 档不记 L0，清单外设备不造码
  assert parsed["is_script_post"] is False


def test_player_post_filename_guard():
  """播放器公告帖：tag 是播放器名（不算清单外），正文里的 funscript 字样
  （功能说明）不得触发文件名兜底"""
  parsed = _parse_synth([], tags=["UwUPlayer"],
                        files=["動画ファイルと同名の .funscript を自動検出します"])
  assert parsed["script_kinds"] == []
  assert parsed["script_kind_unknown"] == []
  assert parsed["is_script_post"] is False


def test_output_json_serializable():
  """落盘前确认整个 dict 能 json 序列化（save_parsed_json 的前提）"""
  parsed = _parse_fixture()
  text = json.dumps(parsed, ensure_ascii=False)
  assert "4363318" in text
