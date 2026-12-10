

import asyncio
import logging
import time

# 登录保证：未登录就开登录页弹窗等人工登录，轮询登录态自动继续，
# 不依赖终端输入（无人值守可用）。移植自 ScrapeAll gmgard 的
# GuaranteeGmgardLogin 模式（轮询页面标记），探测信号用 fantia 每页
# SSR 直出的全局配置 JSON（<script type="application/json"> 里的
# is_logged_in 字段，2026-12-10 勘察确认）。

_POLL_SECONDS = 3


async def _is_logged_in(page) -> bool | None:
  """读当前页全局配置的 is_logged_in；页面没有该配置（如登录页裸态）返回 None"""
  try:
    return await page.evaluate("""() => {
      const el = [...document.querySelectorAll("script[type='application/json']")]
        .find(s => (s.textContent || '').includes('"is_logged_in"'));
      if (!el) return null;
      try { return !!JSON.parse(el.textContent).is_logged_in; } catch (e) { return null; }
    }""")
  except Exception:
    return None   # 页面正在跳转/未加载完：下轮再看


async def guarantee_fantia_login(context, root_url: str, timeout_s: int = 7200):
  """已登录直接返回；未登录开登录页等人工操作（登录+年龄确认都在窗口里做），
  登录态探测到后自动继续。超时抛 TimeoutError（profile 里已写的 cookie 不受影响）。
  等待期间绝不刷新/跳转页面——别把人正在输的密码框刷掉。"""
  page = await context.new_page()
  await page.goto(root_url)
  state = await _is_logged_in(page)
  if state:
    logging.info("fantia 登录态有效，直接复用")
    await page.close()
    return

  logging.info("fantia 未登录：去浏览器窗口里登录（首次看 R18 内容顺带点掉年龄确认）。完成后自动继续…")
  await page.goto(f"{root_url}/sessions/signin")
  deadline = time.time() + timeout_s
  while time.time() < deadline:
    await asyncio.sleep(_POLL_SECONDS)
    state = await _is_logged_in(page)
    if state:
      logging.info("fantia 登录完成 ✓")
      await page.close()
      return
  await page.close()
  raise TimeoutError(f"等待人工登录超时（{timeout_s}s）；profile 里已落的 cookie 不受影响")
