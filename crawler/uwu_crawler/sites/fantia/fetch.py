

from playwright.async_api import Page

from uwu_crawler.sites.fantia.consts import FantiaDef

# post 页抓取（fetch 阶段）。全站 SSR（Rails 直出），不需要等前端框架水合：
# 就绪锚 = post 页必有的 JSON-LD script（含 @type Article），DOM 附着即整页就绪。

_CONTENT_WAIT_TIMEOUT = 15000

# 匿名访问 R18 相关页面会弹的年龄确认墙按钮（点掉一次，cookie 随持久 profile 保存）
_AGE_CONFIRM_BUTTON = "はい、18歳以上です（続行）"


class FantiaPostGone(Exception):
  """post 页 404：帖子已从站点删除"""


class FantiaPostPage:
  """post 详情页浏览器封装：打开并等 SSR 就绪，返回整页 HTML"""

  def __init__(self, page: Page):
    self.page = page

  async def fetch_html(self, url: str) -> str:
    resp = await self.page.goto(url)
    if resp is not None and resp.status == 404:
      raise FantiaPostGone(url)
    await self._dismiss_age_confirm()
    await self.page.wait_for_selector("script[type='application/ld+json']",
                                      timeout=_CONTENT_WAIT_TIMEOUT, state="attached")
    return await self.page.content()

  async def _dismiss_age_confirm(self):
    """年龄确认墙：在就弹掉（按钮不在时静默跳过）"""
    try:
      btn = self.page.get_by_role("button", name=_AGE_CONFIRM_BUTTON)
      if await btn.count() == 1:
        await btn.click()
    except Exception:
      pass
