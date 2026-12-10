
import os

from playwright.async_api import BrowserContext, Page, Playwright, ProxySettings

# crawler/uwu_crawler/browser/session.py -> uwu_crawler/browser -> uwu_crawler -> crawler
_project_root = os.path.dirname(os.path.dirname(os.path.dirname(
    os.path.dirname(os.path.abspath(__file__)))))
_session_save_path = os.path.join(_project_root, "browser_session")

_channel = "chrome"
_headless = False

class BrowserSession:
  """
  playwright 生命周期的唯一持有者：进入时起持久化上下文，退出时全关。
  复用持久 profile 保留登录态（移植自 ScrapeAll scrape_all/browser/session.py）。

  stealth=True 时改用 patchright（playwright 的反检测补丁分支，API 兼容）：
  不发 Runtime.enable、无 --enable-automation 等自动化泄漏，过 Cloudflare
  挑战用的。同一持久化 profile，cookie 互通。

  user_data_dir 传独立 profile 路径可整链路隔离登录态（fantia 用
  browser_session_fantia/），不传则共用 browser_session/。

  并发约定：全链路默认 1 串行（爬虫条款），本类不做并发池。
  """
  def __init__(self, proxy_server: str = None, stealth: bool = False, user_data_dir: str = None):
    self.proxy_server = proxy_server
    self.stealth = stealth
    self.user_data_dir = user_data_dir
    self._playwright: Playwright = None
    self.context: BrowserContext = None

  async def __aenter__(self) -> "BrowserSession":
    if self.stealth:
      from patchright.async_api import async_playwright
    else:
      from playwright.async_api import async_playwright
    proxy_settings = ProxySettings(server=self.proxy_server) if self.proxy_server else None

    self._playwright = await async_playwright().start()
    launch_kwargs = dict(
        channel=_channel,
        headless=_headless,
        user_data_dir=self.user_data_dir or _session_save_path,
        proxy=proxy_settings,
    )
    if self.stealth:
      launch_kwargs["no_viewport"] = True   # patchright 有头模式推荐：随窗口自然视口
    self.context = await self._playwright.chromium.launch_persistent_context(**launch_kwargs)
    return self

  async def __aexit__(self, exc_type, exc, tb):
    if self.context:
      await self.context.close()
    if self._playwright:
      await self._playwright.stop()

  async def new_page(self) -> Page:
    return await self.context.new_page()
