

# 起一个带持久化 profile 的有头浏览器，然后挂住等人工操作（登录/年龄确认墙）：
# cookie/登录态写进同一份 profile，之后抓取直接复用。移植自 ScrapeAll
# scrape_all/browser/login_shell.py。完成方式 = 控制台按回车；
# 尽量别直接叉掉浏览器窗口退出——万一 profile 没写完，登录就白做了。

async def open_and_wait(session, urls):
  """打开 urls 后阻塞等人工操作，回车收尾（Ctrl+C 也行）。
  收尾时打印 profile 里现有 cookie 域，方便确认登录真的落上了。"""
  for url in urls:
    page = await session.new_page()
    try:
      await page.goto(url)
    except Exception as e:
      print(f"打开 {url} 失败：{e}（在窗口里手动访问即可）")

  print("浏览器已就绪，去窗口里完成登录/年龄确认。完成后回这里按回车退出...")
  try:
    input()
  except (KeyboardInterrupt, EOFError):
    pass

  try:
    hosts = sorted({c["domain"] for c in await session.context.cookies()})
    print(f"profile 里现有 cookie 域：{hosts}")
  except Exception:
    pass   # 窗口已被手动关掉时查不了，不影响收尾
