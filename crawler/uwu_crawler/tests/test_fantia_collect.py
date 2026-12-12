
from uwu_crawler.sites.fantia.collect import parse_fanclub_list_html

# collect 解析单测：合成中性列表页（真实列表页的卡片标题可能含成人作品名，
# 不进库——爬虫条款）。结构按 2026-12-12 实站勘察（fanclub 287291 第 1 页）：
# div.module.post 卡片 + a.link-block[href=/posts/{id}] + h3.post-title +
# .post-date 两 span（时间戳 + 「更新」/「投稿」）+ a[rel=next] / a.page-link 分页。

_SYNTHETIC_LIST = """<html><body>
<div class="module post"><div class="post-body"><h3 class="post-title">テスト投稿A</h3>
 <div class="post-date"><span class="mr-5">2026-12-07 23:18</span><span>更新</span></div></div>
 <a class="link-block" href="/posts/4363318" title="テスト投稿A"></a></div>
<div class="module post"><div class="post-body"><h3 class="post-title">テスト投稿B</h3>
 <div class="post-date"><span class="mr-5">2026-01-05 08:00</span><span>投稿</span></div></div>
 <a class="link-block" href="/posts/4346870" title="テスト投稿B"></a></div>
<div class="module post"><div class="post-body"><h3 class="post-title"></h3>
 <a class="link-block" href="/posts/4078821"></a></div>
<ul class="pagination">
 <li><a class="page-link" href="/fanclubs/1/posts?page=1">1</a></li>
 <li><a class="page-link" href="/fanclubs/1/posts?page=2">2</a></li>
 <li><a class="page-link" href="/fanclubs/1/posts?page=3">3</a></li>
 <li><a rel="next" class="page-link" href="/fanclubs/1/posts?page=2">次へ</a></li>
</ul>
</body></html>"""


def test_list_cards():
  data = parse_fanclub_list_html(_SYNTHETIC_LIST, fanclub_id=287291)
  assert data["fanclub_id"] == 287291
  assert [c["post_id"] for c in data["cards"]] == [4363318, 4346870, 4078821]
  a, b, c = data["cards"]
  assert a["title"] == "テスト投稿A"
  assert a["date"] == "2026-12-07 23:18" and a["date_kind"] == "更新"
  assert b["date"] == "2026-01-05 08:00" and b["date_kind"] == "投稿"
  assert c["title"] == "" and c["date"] == "" and c["date_kind"] == ""   # 缺日期卡兜底


def test_list_pagination():
  data = parse_fanclub_list_html(_SYNTHETIC_LIST)
  assert data["next_page"] == 2
  assert data["last_page"] == 3


def test_list_last_page_no_next():
  """最后一页：没有 rel=next -> next_page None（翻页终止条件）"""
  html = _SYNTHETIC_LIST.replace(' rel="next"', "")
  data = parse_fanclub_list_html(html)
  assert data["next_page"] is None
  assert data["last_page"] == 3
