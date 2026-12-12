
import os

# 运行配置：机器/用户级旋钮。站点常量与落盘路径在各站 consts.py（仿 ScrapeAll 分工）。
# 当前覆盖 collect/fetch/parse/resolve 四段；批量编排见 scripts/，代理旋钮在上面。

_project_root = os.path.dirname(os.path.abspath(__file__))

# fantia 出口代理；None = 直连。cf_clearance 这类 cookie 绑出口 IP，
# 改代理要重新登录/过挑战（ScrapeAll WORK_RULES 第 5 条同源）
FANTIA_PROXY_SERVER = None

# dlsite 出口代理；None = 直连。实站实证（2026-12-12）：商店页对被限 IP 只给
# 占位图/不给真实内容——出口 IP 影响内容完整性，抓不到图先换出口再排查代码
DLSITE_PROXY_SERVER = None

# 默认创作者（ミラクルブ / ミラ），单帖验证用；以后 fanclub collect 阶段从这里起步
DEFAULT_FANCLUB_ID = 287291

# 状态库与运行数据根（data/ 整体 gitignore）。库里是 post + media 两张状态表，
# media 跨站共享，库不隶属于任何一站，所以叫 crawler.db（原 fantia.db，2026-12-12 改）
DATA_ROOT = os.path.join(_project_root, "data")
CRAWLER_DB_PATH = os.path.join(DATA_ROOT, "crawler.db")

# 媒体商店：body_links 里命中这些域名的链接才算媒体候选（resolve 阶段用）。
# 平台 -> 域名列表；新商店（FANZA / Steam 等）在这里加一行 + sites/ 下建 adapter
MEDIA_SHOPS = {
    "dlsite": ["dlsite.com"],
}

# 图床（imghost，D54）：爬虫直连 POST {IMAGE_HOST_URL}/upload（Bearer 令牌）。
# 地址默认本机起的服务；令牌取 IMGHOST_TOKEN 环境变量（与图床服务读的是同一个
# 变量名同一个值，两边的令牌天然一致）。令牌只进环境/.env，永不进 git。
IMAGE_HOST_URL = os.environ.get("IMAGE_HOST_URL", "http://127.0.0.1:8090")
IMGHOST_TOKEN = os.environ.get("IMGHOST_TOKEN", "")
