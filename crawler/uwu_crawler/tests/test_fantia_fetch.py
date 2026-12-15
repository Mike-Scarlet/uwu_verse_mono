
import asyncio

from uwu_crawler.sites.fantia.fetch import (
    FantiaPostGone,
    FantiaPostPage,
    FantiaRateLimited,
)

# fetch_html 的状态码分诊单测（stub Page，不碰浏览器）：
# 404 -> FantiaPostGone；429/403 -> FantiaRateLimited（限流当场显形，
# 2026-12-15 实证：429 页不显形就要等满 15s 才以超时的面目出现）；200 -> 整页 HTML


class _FakeResp:
  def __init__(self, status: int):
    self.status = status


class _FakeBtn:
  async def count(self) -> int:
    return 0


class _FakePage:
  def __init__(self, status: int, has_ld: bool = True):
    self._status = status
    self._has_ld = has_ld

  async def goto(self, url: str):
    return _FakeResp(self._status)

  async def wait_for_selector(self, *args, **kwargs):
    if not self._has_ld:
      raise TimeoutError("no ld+json")
    return None

  def get_by_role(self, *args, **kwargs):
    return _FakeBtn()

  async def content(self) -> str:
    return "<html><body>real page</body></html>"


def _run(page: _FakePage):
  return asyncio.run(FantiaPostPage(page).fetch_html("https://fantia.jp/posts/1"))


def test_404_raises_gone():
  try:
    _run(_FakePage(404))
    assert False, "should have raised"
  except FantiaPostGone:
    pass


def test_429_and_403_raise_rate_limited():
  for status in (429, 403):
    try:
      _run(_FakePage(status))
      assert False, f"HTTP {status} should have raised"
    except FantiaRateLimited as e:
      assert f"HTTP {status}" in str(e)


def test_200_returns_html():
  html = _run(_FakePage(200))
  assert "real page" in html


def test_200_without_ld_times_out():
  try:
    _run(_FakePage(200, has_ld=False))
    assert False, "should have raised"
  except TimeoutError:
    pass
