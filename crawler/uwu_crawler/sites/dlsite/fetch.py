

from playwright.async_api import Page

# dlsite 作品页抓取（resolve 阶段）。就绪锚 = Product JSON-LD script。
# 匿名可看作品页；成人区首次可能弹年龄确认——有就点掉，cookie 随持久 profile
# （browser_session_dlsite/）保存，之后免弹。

_CONTENT_WAIT_TIMEOUT = 15000

# 年龄确认候选（选择器未实站验证过，逐个尝试，命中即点；都不在就跳过）
_AGE_CONFIRM_PROBES = [
    ("button", "はい、18歳以上です"),
    ("button", "18歳以上です"),
    ("button", "はい"),
]


class DlsiteWorkGone(Exception):
  """作品页 404：作品已下架/删除"""


class DlsiteImageGone(Exception):
  """封面图取不到（无封面作品的占位/CDN 缺图/404）：非致命，thumb_url 已记录"""


class DlsiteWorkPage:
  """dlsite 作品页浏览器封装：打开并等结构化数据就绪，返回整页 HTML；
  另带封面本体抓取（浏览器页规则，同会话同 cookie）"""

  def __init__(self, page: Page):
    self.page = page

  async def fetch_html(self, url: str) -> str:
    resp = await self.page.goto(url)
    if resp is not None and resp.status == 404:
      raise DlsiteWorkGone(url)
    await self._dismiss_age_confirm()
    await self.page.wait_for_selector("script[type='application/ld+json']",
                                      timeout=_CONTENT_WAIT_TIMEOUT, state="attached")
    return await self.page.content()

  async def fetch_image(self, url: str) -> bytes:
    """抓图片本体：浏览器导航到图片地址，取响应体（同会话 cookie/指纹）。
    非 200 抛 DlsiteImageGone（无封面作品、CDN 缺图）。"""
    resp = await self.page.goto(url)
    if resp is None or resp.status != 200:
      raise DlsiteImageGone(url)
    return await resp.body()

  async def _dismiss_age_confirm(self):
    """年龄确认墙：候选按钮逐个试，命中就点（cookie 随 profile 持久）；都不在静默跳过"""
    for role, name in _AGE_CONFIRM_PROBES:
      try:
        btn = self.page.get_by_role(role, name=name)
        if await btn.count() == 1:
          await btn.click()
          return
      except Exception:
        continue
