
import os

# 运行配置：机器/用户级旋钮。站点常量与落盘路径在各站 consts.py（仿 ScrapeAll 分工）。
# 当前 MVP：单帖 fetch/parse，无代理、无批量编排。

_project_root = os.path.dirname(os.path.abspath(__file__))

# fantia 出口代理；None = 直连。cf_clearance 这类 cookie 绑出口 IP，
# 改代理要重新登录/过挑战（ScrapeAll WORK_RULES 第 5 条同源）
FANTIA_PROXY_SERVER = None

# 默认创作者（ミラクルブ / ミラ），单帖验证用；以后 fanclub collect 阶段从这里起步
DEFAULT_FANCLUB_ID = 287291

# 状态库与运行数据根（data/ 整体 gitignore）
DATA_ROOT = os.path.join(_project_root, "data")
FANTIA_DB_PATH = os.path.join(DATA_ROOT, "fantia.db")
