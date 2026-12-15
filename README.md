# uwuverse

面向 funscript / Vorze 联动脚本的资源整合导航站：站内不放媒体和脚本的本体，只放结构化的总结和指出去的链接。

- 架构决策在 [docs/architecture.md](docs/architecture.md)，图床方案在 [docs/image-host.md](docs/image-host.md)。
- 交给 AI 做的事，开工前先读 [AGENTS.md](AGENTS.md)：工程约定、爬虫条款、每一步钉死的工具版本都在里面。

本文讲环境：一台新机器上装什么、配什么、怎么跑起来、怎么确认配对了。Windows 和 Ubuntu 走同一套步骤，有差别的地方单独标出来。

## 仓库里有什么

| 目录 | 是什么 | 用到的东西 |
|---|---|---|
| `backend/` | 站点后端，现在是读接口 | Go，单独一个 module |
| `frontend/` | 站点前端，服务端渲染 | Nuxt 4 |
| `openapi/` | 接口契约，前后端的代码都从它生成 | OpenAPI |
| `imghost/` | 图床服务，和主站之间只隔一个 HTTP | Go，单独一个 module |
| `crawler/` | 爬虫 | Python 3.12、Playwright |
| `tools/` | 生成代码和 lint 工具的版本登记 | Go module |
| `scripts/` | 重建数据库、重新生成代码、验收 | bash |
| `docs/` | 设计文档 | |

仓库根没有 `go.mod`。Go 的命令要进 `backend/`、`imghost/`、`tools/` 里面跑。

## 配环境

照顺序做，六步。命令都在仓库根目录的 bash 里跑，Windows 用 Git for Windows 自带的 Git Bash；要换目录的地方会写出来。

### 1. 装工具

| 工具 | 要求 | 说明 |
|---|---|---|
| Git | 近期版本 | Windows 装 Git for Windows，它自带 Git Bash |
| Docker | 带 Compose v2，命令是 `docker compose` | 只用来跑 PostgreSQL，不用另装数据库 |
| Go | 1.26 及以上 | 仓库里三个 Go module 都声明 `go 1.26.0` |
| Node、npm | Node 24，最低 22.18 | npm 跟着 Node 来，不用 pnpm。22.18 是生成前端客户端的 `@hey-api/openapi-ts` 定的下限 |
| Python | 3.12 | 只有做爬虫才要，见「爬虫的环境」 |
| Chrome | 系统装的稳定版 | 前端的端到端测试用它，不用跑 `playwright install` |

各台机器实际装的版本号记在 AGENTS.md「本步钉死的版本」。版本以那里为准，这里只写要求。

Ubuntu 上要把用户加进 `docker` 组，脚本里的 `docker compose` 都没带 `sudo`：

```bash
sudo usermod -aG docker "$USER"
```

加完要重新登录才生效。

goose（数据库迁移工具）用 Go 装，钉 v3.30.2：

```bash
go install github.com/pressly/goose/v3/cmd/goose@v3.30.2
```

它装到 `$(go env GOPATH)/bin`。Windows 上这个目录多半不在 PATH 里，不过 `scripts/dev-db.sh` 在 PATH 里找不到时会自己去这个目录拿，不加进 PATH 也行。

生成代码和 lint 用的三个工具（oapi-codegen、sqlc、golangci-lint）不用另装：版本钉在 `tools/go.mod`，脚本用 `go tool` 现场编译。机器上全局装过的同名工具不会被用到。

Windows 上建议再开长路径，前端依赖的目录很深：

```bash
git config --global core.longpaths true
```

装完对一遍，每条都能出版本号：

```bash
git --version
docker compose version
go version
goose -version
node -v
npm -v
```

### 2. 克隆

```bash
git clone <本仓库的地址>
cd uwu_verse_mono
```

文本文件一律 LF，由根目录的 `.gitattributes` 保证，和本机 Git 的 `core.autocrlf` 设成什么无关。编辑器别存成 CRLF，bash 脚本会跑不起来。

### 3. 建 `.env`

```bash
cp .env.example .env
```

`.env` 不进 git（D44），每台机器自己建一份。本机开发用 `.env.example` 里的默认值就够，不用改。

| 变量 | 谁读 | 本机填什么 |
|---|---|---|
| `POSTGRES_PASSWORD` | docker compose，起数据库容器 | 默认值 |
| `DATABASE_URL` | 后端；`scripts/dev-db.sh`、`scripts/dev-up.sh`、`scripts/test-backend.sh`、`scripts/test-frontend.sh` | 默认值。密码要和 `POSTGRES_PASSWORD` 一致；四个脚本只认 `@127.0.0.1:` 或 `@localhost:` 的地址，别的直接停 |
| `CRAWLER_DATABASE_URL` | `scripts/dev-db-crawler.sh`、`backend/cmd/backfill`；爬虫侧和拿来试看页面的后端从环境变量读它 | 和 `DATABASE_URL` 同一个实例，库名 `uwuverse_crawler`，只有表结构没有样例数据。脚本从不清库，推倒重来是它的 `--reset` |
| `IMAGE_BASE_URL` | 后端，拿来拼缩略图的完整地址（D31） | 图床的地址 `http://127.0.0.1:8090`，要和 `IMGHOST_ADDR` 对得上 |
| `IMGHOST_TOKEN` | 图床服务的上传令牌；爬虫传封面时读的也是它；`dev-db.sh` 传样例数据的占位图时也是 | 随便填一个，只在本机用 |
| `IMGHOST_ADDR` | 图床服务监听的地址 | 默认值 |
| `IMGHOST_DIR`、`IMGHOST_DB` | 图床服务的图片目录和 sqlite 账本 | 默认值。相对路径是相对 `imghost/` 的，所以图床要在 `imghost/` 里启动 |
| `IMAGE_HOST_URL` | 爬虫，封面上传的目标；`dev-db.sh` 传占位图时读的也是它 | 默认值 |
| `IMAGE_HOST_TOKEN` | 目前没有代码读它 | 留着不碍事。爬虫和 `dev-db.sh` 实际读的是上面那个 `IMGHOST_TOKEN` |

只有六处读 `.env`：docker compose（自动读仓库根的那一份）、`scripts/dev-db.sh`、`scripts/dev-db-crawler.sh`、`scripts/dev-up.sh`、`scripts/test-backend.sh`、`scripts/test-frontend.sh`。后端、图床服务、前端开发服务器、爬虫都不读，启动前要先把 `.env` 导进当前终端，见「本机跑起来」。

### 4. 起数据库，灌样例数据

```bash
bash scripts/dev-db.sh
```

一条命令从空库到有数据：先起数据库容器（第一次会拉 `postgres:16-alpine` 镜像），再把表结构回滚到零、升到最新，最后灌 `backend/db/seed/` 的样例数据。看到「数据库就绪」就是好了。

它还会给样例数据用到的缩略图 key 造占位图，经上传接口传给本机图床，这样页面上看得到图。这一步要图床已经在跑，而新配环境时图床通常还没起，所以第一次会提示「本机图床没在跑，占位图没有上传」。不影响数据库，照「本机跑起来」把图床起起来后补传就行，不用清库：

```bash
set -a; source <(tr -d '\r' < .env); set +a
(cd backend && go run ./cmd/seedthumbs)
```

默认造的是两层色块的占位图。评界面风格时可以换成替身封面：在上面那条命令的末尾加 `-style standin`。它是按真实封面的统计造的抽象图（偏亮的粉调、4:3、标题在上或在下），没有人物。去掉参数重跑，或者重跑 `dev-db.sh`，就换回两层色块。图床的响应带一年期的 `immutable` 缓存，同一个 key 被新图覆盖后，看过的浏览器不会自己换图：换完样式在 DevTools 的 Network 里勾上 Disable cache 再刷新，或者清掉 `127.0.0.1:8090` 的站点数据。

它会清库，所以只认本机地址的 `DATABASE_URL`。

数据库只绑 `127.0.0.1:5434`，数据放在 docker volume 里，容器停了、删了都还在。要连数据一起清掉是 `docker compose down -v`，之后重跑 `dev-db.sh`。

### 5. 装前端依赖

```bash
cd frontend
npm ci
cd ..
```

照 `package-lock.json` 装，装完自动跑 `nuxt prepare`。lint、类型检查、端到端测试用的工具（ESLint、vue-tsc、Playwright）都在这里面，版本钉在 `package.json`，不用另装。

### 6. 验收

```bash
bash scripts/test-backend.sh
bash scripts/test-frontend.sh
bash scripts/test-acceptance.sh
```

第一条跑后端的 lint、`go vet` 和连真数据库的集成测试。这一条过了，Go、Docker、数据库、`.env` 就都对了。

第二条跑前端的 lint、类型检查和端到端测试。它要库里已经有样例数据（第 4 步），图床和后端由脚本自己起、跑完停掉，前端开发服务器由它拉起来。样例数据不在库里，它开跑前就会报出来，不会让几十个用例各失败一遍。

第三条是第 7 步的整体验收：生产构建的前端 + Go 反向代理（`backend/cmd/devproxy`）+ 后端 + 图床整套起来，全量端到端对着生产栈跑，再实证 swr 页面缓存（带参数不串、过期先旧后新、重启清空）。它用容器里另开的 `uwuverse_accept` 库（每次重建，不碰开发库），自己的端口 3002/3003/8082，和平时在跑的一套互不打扰；跑完全部进程自动停掉。单次约 6–10 分钟。

其余几块的验收命令在「改了东西之后跑什么」。

生成出来的代码（接口骨架、前端的类型化客户端、数据库访问层）都进了 git，新克隆下来就能编译，不用先跑生成的脚本。

## 本机跑起来

一把起、一把停：

```bash
bash scripts/dev-up.sh     # 数据库容器、图床、后端、前端开发服务器
bash scripts/dev-down.sh   # 停后三个，数据库容器不停
```

它从当前源码编图床和后端再起，改完 Go 代码重跑一遍就是新的；已经在跑的服务不重复起，日志在 `.run/dev/`。数据库它只负责拉起来，灌样例数据还是上一节 `dev-db.sh` 的事（第一次配环境先跑那个）。

爬虫回灌的实验库另开了一个库，还在这个容器里：`bash scripts/dev-db-crawler.sh` 把它建出来并升到最新表结构（`--reset` 推倒重来）。只有表结构、没有样例数据，脚本从不清库，`dev-db.sh` 和两个验收脚本也不碰它；实验数据随容器 volume 留着，`docker compose down -v` 才会连数据一起没。往里灌数据用回灌工具：`cd backend && go run ./cmd/backfill -file <爬虫侧导出的 json>`，整库替换，契约和用法见 [docs/backfill.md](docs/backfill.md)。

想用页面看实验库里的东西：`bash scripts/dev-down.sh`，再照下面单个起，后端那条把 `DATABASE_URL` 换成 `$CRAWLER_DATABASE_URL`。看完 `bash scripts/dev-up.sh` 回开发库——8080 上同时只能有一个后端。

想单个服务自己起（比如盯着一个的实时日志），照下面来。每个服务开一个终端。后端、图床服务、爬虫不读 `.env`，开终端先在仓库根目录导一遍：

```bash
set -a; source <(tr -d '\r' < .env); set +a
```

带着 `tr -d '\r'` 是防 `.env` 是 CRLF 行尾：有的编辑器会存成 CRLF，直接 `source` 会把 `\r` 带进值里。脚本读 `.env` 时也是这么处理的。

**后端**，监听 8080。接口都在 `/api/` 下面。

```bash
cd backend && go run .
```

```bash
curl http://127.0.0.1:8080/health        # {"status":"ok"}，数据库连不上时是 503
curl http://127.0.0.1:8080/api/media/1   # 样例数据里的一个媒体
```

**图床**，监听 8090。`IMGHOST_TOKEN` 缺了起不来。

```bash
cd imghost && go run .
```

```bash
curl http://127.0.0.1:8090/health        # {"status":"ok"}
```

**前端**，监听 3000。它不读 `.env`。浏览器发的 `/api` 请求会转给 8080 上的后端（D28），所以要和后端一起开着。

```bash
cd frontend && npm run dev
```

然后开 [http://localhost:3000](http://localhost:3000)。地址写 `localhost`，别写 `127.0.0.1`：实测（Windows、Node 24）开发服务器只监听 IPv6 回环 `::1`，`127.0.0.1` 连不上。

页面取数分两半，所以后端必须开着：拼页面那一次由 Nuxt 的服务器进程直接找 8080 上的后端；页面激活之后在浏览器里再取的那一次走同源的 `/api`，由开发服务器转给后端。

开发期不开页面缓存，改完页面一刷新就是新的。缓存只在生产构建里生效（60 秒）。

## 不进 git 的东西

每台机器各自一份，新机器上按右边的办法来：

| 东西 | 新机器上怎么来 |
|---|---|
| `.env` | 配环境第 3 步，从 `.env.example` 复制 |
| `frontend/node_modules/`、`frontend/.nuxt/`、`frontend/.output/` | 配环境第 5 步，`npm ci`；`.output/` 是 `npm run build` 的产物 |
| `frontend/test-results/`、`frontend/playwright-report/` | 端到端测试跑出来的，失败时里面有现场的 trace，可以删 |
| `imghost/data/` | 图床第一次启动时自己建。里面的图是爬虫传上去的，新机器上是空的 |
| `.run/dev/` | `dev-up.sh` 起服务时的日志、pid 和编出来的二进制，可以删 |
| `crawler/data/` | 爬虫跑出来的（抓到的页面、状态库、封面），新机器上从空的开始 |
| `crawler/browser_session_*/` | 各站的登录态，要重新人工登录，见「爬虫的环境」 |

## 爬虫的环境

不做爬虫就不用配这一节。

```bash
cd crawler
python --version                     # 要是 3.12
pip install -r requirements.txt
pip install -e <本机 python_general_lib 的路径>
python -m pytest uwu_crawler/tests -q
```

- **一定在 `crawler/` 目录里跑。** 目录里的 `.python-version` 钉着 `3.12.10`，装了 pyenv 的话进来就自动切过去；在别的目录，`python` 可能是机器上的另一个版本。
- **`python_general_lib` 是站长自己的库，不在 PyPI 上。** 先在本机放一份，再 `pip install -e` 它。路径每台机器不一样。
- **浏览器用系统装的 Chrome**，不用跑 `playwright install`。
- **登录态要重新登。** 浏览器 profile 在 `crawler/browser_session_<站名>/`，不进 git。Fantia 先人工登录一次，登录过期了重跑同一条：

  ```bash
  python scripts/login_fantia.py
  ```

- **传封面之前**先把图床起起来，再导一遍 `.env`：爬虫从环境变量读 `IMGHOST_TOKEN`，自己不读 `.env`。
- **回灌实验库**用 `CRAWLER_DATABASE_URL`，也是从环境变量读。库本身用 `bash scripts/dev-db-crawler.sh` 建，见「本机跑起来」。
- **出口代理不是环境变量**，在 `crawler/config.py` 里改（`FANTIA_PROXY_SERVER`、`DLSITE_PROXY_SERVER`）。cookie 绑着出口 IP，换代理要重新登录。

流水线各条命令怎么跑见 [crawler/readme.md](crawler/readme.md)，纪律见 AGENTS.md「爬虫条款」。

## 端口

| 端口 | 谁 | 备注 |
|---|---|---|
| 5434 | PostgreSQL | 只绑回环。用 5434 是因为开发机的 5432、5433 被别的数据库占了 |
| 8080 | 后端 | |
| 8090 | 图床 | e2e 和整体验收共用这一个 |
| 3000 | 前端开发服务器 | Nuxt 的默认值 |
| 8081 | e2e 验收的后端 | `test-frontend.sh` 自己起自己停 |
| 3001 | e2e 验收的前端开发服务器 | 同上，Playwright 起 |
| 8082 | 整体验收的后端 | `test-acceptance.sh` 自己起自己停 |
| 3003 | 整体验收的前端（生产构建） | 同上 |
| 3002 | 整体验收的反向代理 | 对外的入口，e2e 打的就是它 |

5434 被占的话要改两处：`docker-compose.yml` 里 `ports` 的前一个数字，和 `.env` 里 `DATABASE_URL` 的端口。

## 改了东西之后跑什么

| 改了什么 | 跑什么 |
|---|---|
| 表结构（`backend/db/migrations/`）、查询（`backend/db/queries/`）、`backend/sqlc.yaml` | `bash scripts/gen-db.sh` |
| 接口契约（`openapi/openapi.yaml`） | `bash scripts/gen-api.sh` |
| 表结构或样例数据 | 再跑 `bash scripts/dev-db.sh`，清库重建 |
| 样例数据用到的缩略图在图床上没有 | 起图床后补传占位图，命令见配环境第 4 步 |
| 后端代码 | `bash scripts/test-backend.sh` |
| 图床服务 | `cd imghost && go test ./...` |
| 前端 | `bash scripts/test-frontend.sh`（lint、类型检查、端到端）。只想查类型是 `cd frontend && npm run typecheck` |
| 爬虫 | `cd crawler && python -m pytest uwu_crawler/tests -q` |

生成的代码不手改。改了契约或查询，跑对应的脚本重新生成。

## 常见问题

- **`DATABASE_URL 不是本机 compose 的库，停。`**：`.env` 里的地址不是 `@127.0.0.1:` 或 `@localhost:`。
- **`dev-db.sh` 在 reset 那一步报 `does not exist`**：本机的库还停在旧版的表结构上。表结构还没冻结，迁移文件是直接改的，旧库里没有新的 Down 要删的东西。把 schema 删掉再跑一次：

  ```bash
  docker compose exec db psql -U uwu -d uwuverse -c 'DROP SCHEMA public CASCADE; CREATE SCHEMA public;'
  bash scripts/dev-db.sh
  ```

- **实验库灌数据报「关系不存在」或列对不上**：迁移是直改的，旧实验库还停在老表结构，`goose up` 不会回头改已经建好的表。推倒重来：`bash scripts/dev-db-crawler.sh --reset`。
- **服务起不来，日志里有 `is required`**（`DATABASE_URL`、`IMAGE_BASE_URL`、`IMGHOST_TOKEN`）：这个终端没导 `.env`。`IMAGE_BASE_URL` 是后加的，老的 `.env` 里没有，照 `.env.example` 补上。
- **在仓库根跑 `go run .`，报 `cannot find main module`**：根目录没有 `go.mod`，进 `backend/` 或 `imghost/` 再跑。
- **图床的图片目录、账本建到了别的目录**：`IMGHOST_DIR`、`IMGHOST_DB` 是相对路径，跟着启动时所在的目录走，要在 `imghost/` 里启动。
- **bash 脚本报 `$'\r': command not found`**：脚本成了 CRLF 行尾。新克隆不会这样，是本机的检出早于 `.gitattributes`，或者被编辑器改过。查是哪些：`git ls-files --eol | grep w/crlf`，把它们删掉再 `git checkout -- <文件>` 重新检出。
- **别直接 `go tool golangci-lint`**：它要在 `backend/` 里才认得这个 module。从 `tools/` 里跑会报类型检查的错误，却照样写 `0 issues`。用 `bash scripts/test-backend.sh`。
- **同一台机器放了第二份检出，起数据库报端口冲突**：compose 的项目名跟着目录名走。目录名不同就是另一套容器和 volume，会和第一份抢 5434。
- **样例数据的缩略图取不到（404）**：跑 `dev-db.sh` 的时候图床没在跑，占位图没有传上去。不是环境没配对。起图床后补传，命令见配环境第 4 步。
- **`test-frontend.sh` 开跑就报 `库里的脚本单元是 … 条`**：库里的不是这一版样例数据（空库，或者改过样例）。先跑 `bash scripts/dev-db.sh`。
- **`test-frontend.sh` 开跑就报 `前端到后端这一段不通`**：后端没起来，或者起来的那个终端没导 `.env`。
- **爬虫报 `No module named python_general_lib`**：站长的库没装。**`python` 不是 3.12**：没在 `crawler/` 目录里跑。
- **爬虫测试挂了 `test_upload_missing_token_fails_before_request`，别的一个没挂**：这个终端里导过 `.env`，环境里有 `IMGHOST_TOKEN`。这个用例要环境里没有令牌才过，换一个没导 `.env` 的终端跑。

国内网络拉不下依赖时，本机在用的镜像是这两个：

```bash
go env -w GOPROXY=https://goproxy.cn,direct
npm config set registry https://registry.npmmirror.com/
```

Docker 镜像的加速地址在 Docker Desktop 的设置里配（Docker Engine 那一页的 `registry-mirrors`）。

## 加配置项的时候

AGENTS.md 的「配置三段式透传」要求三处一起改：compose 文件里的 `${VAR}` 占位、`.env.example`、compose 的 `environment:`。

本文再加一处：上面「配环境」第 3 步的变量表。漏了 `.env.example` 或变量表，下一台机器就不知道要配它。
