
import argparse, asyncio, os, sys

sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.abspath(__file__))))

from python_general_lib.environment_setup.logging_setup import *
import logging
logging.basicConfig(level=logging.INFO, format="[%(asctime)s] %(message)s")

from uwu_crawler.browser.session import BrowserSession
from uwu_crawler.sites.fantia.consts import FantiaDef
from uwu_crawler.sites.fantia.login import guarantee_fantia_login
from config import FANTIA_PROXY_SERVER

# 登录壳：起有头浏览器（持久 profile browser_session_fantia/）。未登录就开登录页
# 等人工登录（顺带点年龄确认），轮询登录态，完成后自动收尾，不用回终端按回车。
# cookie/登录态随 profile 落盘，之后 fetch 直接复用；登录过期重跑本脚本即可。
#
#   python scripts/login_fantia.py [--timeout 7200]
#
# 尽量别叉掉浏览器窗口退出——profile 没写完登录就白做。

async def main():
  parser = argparse.ArgumentParser(description="fantia 登录：人工登录一次写入持久 profile")
  parser.add_argument("--timeout", type=int, default=7200, help="等人工登录的超时秒数")
  args = parser.parse_args()

  async with BrowserSession(user_data_dir=FantiaDef.profile_dir,
                            proxy_server=FANTIA_PROXY_SERVER) as session:
    await guarantee_fantia_login(session.context, FantiaDef.root_url,
                                 timeout_s=args.timeout)
  print("profile 已保存，之后 fetch 直接复用登录态")

asyncio.run(main())
