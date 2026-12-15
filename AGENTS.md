# AGENTS.md

本仓库的落地约定，AI 开工前必读。架构决策见 [docs/architecture.md](docs/architecture.md)，决策用 D 加数字编号。

## 工程约定

- 钉死版本和写法：Nuxt 4.x，只用 `<script setup>` 加 TypeScript，不用 Options API。Go 1.26，标准库 `net/http` 路由（D42）。爬虫是 Python 3.12 + Playwright（D47），条款见下面「爬虫条款」。
- 前端不写业务接口：数据只走从 OpenAPI 生成的类型化客户端（D2），业务逻辑全在 Go。
- 登录态归 Go：会话 cookie 由 Go 签发（HttpOnly），前端只转发，每个接口由 Go 自己校验。
- SSR 输出里不得出现个人数据：个人状态只从浏览器侧补取，不在组件里直接 `useFetch('/me/...')` 再靠水合兜底。
- 让 AI 自己验收：类型检查、lint、Playwright 测试跑绿才算完。后端是 `bash scripts/test-backend.sh`（lint、`go vet`、连真数据库的集成测试）；爬虫侧是纯逻辑模块加 fixture 的 pytest，不碰浏览器（见「爬虫条款」）。
- 未上线，DDL 直改：表结构还没冻结，改表直接改 `backend/db/migrations/` 里的现有迁移文件，不追加新迁移；改完先跑 `bash scripts/gen-db.sh` 重新生成数据库访问层，再 `bash scripts/dev-db.sh` 清库重建验收。本机库停在旧版时 reset 的 Down 可能报错（旧库没有新 Down 要删的表），清 schema 重跑即可。上线有真实数据后改为只增不改。
- 配置三段式透传：配置文件里的 `${VAR}` 占位、`.env.example`、compose 的 `environment:` 三处一起改，漏第三处只会在生产上炸。
- 生成的代码不手改：OpenAPI 生成的客户端和服务端骨架，以及 sqlc 生成的数据库访问层，都算生成物，lint 排除它们。lint 规则从 warn 起步，逐步收紧；Go 这边没有 warn 这一档，做法是先只开 golangci-lint 默认的一组规则（`backend/.golangci.yml`）。
- 文本文件一律 LF，靠根目录的 `.gitattributes` 保证。两台机器检出要一致，不然 bash 脚本在 Windows 上跑不起来。

## 爬虫条款（crawler/）

- 技术栈与骨架：Python 3.12 + Playwright（D47），沿用 ScrapeAll 的模式——每站一个 adapter（`crawler/uwu_crawler/sites/<site>/`）、五段流水线 collect → fetch → parse → resolve → submit（D49）、sqlite 状态机。
- 网络取回全走浏览器页，不走裸 API 端点（D48）：站点内部接口形状随时会变，SSR 页面本身就是数据源。
- 出口 IP 是抓取变量：商店页对被限 IP 只给占位图/降级内容（2026-12-12 dlsite 实证：同页换 IP 后 Product 图片数组从无到有）。抓取结果异常（图片缺失、内容变少）先换出口 IP 再排查代码；config 里各站留了 `*_PROXY_SERVER` 旋钮。批量采集前固化稳定出口，中途换 IP 会造成同站数据不一致。
- 风控迹象（验证码、挑战页、内容突然降级、403/429 变多）停下来报告站长，不硬闯、不加大重试频率；重试走状态机的可重试态（如 media -2 只补图），不重复开页面。
- 批量操作（collect 翻页、多帖 fetch、探活）先报数量、经站长同意才跑；单链接验证例外。跑量脚本默认 dry-run，`--execute` 才真跑。
- 并发默认 1 串行，逐帖温和间隔。
- 登录态是硬需求：每站独立持久 profile（`crawler/browser_session_*/`），人工登录一次长期复用，未登录自动弹窗等人工、轮询登录态自动续（D50）。这些目录和 `crawler/data/` 永不进 git。
- 解析是纯逻辑模块 + HTML fixture 单测（pytest，从 `crawler/` 目录跑）；fixture 用全年齢帖，R18 页面的 HTML 只落 `data/` 不进库。
- 对话与 commit message 不复述敏感原文：成人作品标题/正文片段用占位（如 ⟨作品名⟩），域名打码（如 d***e.com）。仓库代码与 `data/` 不受此限——代码里的域名是功能需要；R18 页面 HTML 只落 `data/`，fixture 用全年齢帖。
- adapter 是单链接契约（一个 URL 进、可中断可重跑），幂等靠状态机；批量遍历属于编排层，动手前回到上面那条批量纪律。

## 本步钉死的版本

- 两台机器轮流开发，环境会漂移：一台 Windows，一台 Ubuntu 22.04。下面记的是两台各自的实测值（2026-12-10），前一个 Ubuntu，后一个 Windows。换机器、上新机器先照根目录 [README.md](README.md) 把环境配起来，这里只记版本。
- Go：go1.26.5 / go1.26.2，`go.mod` 写 `go 1.26.0`（2026-12-12 改，原先是 `go 1.26`）：oapi-codegen v2.9.0 和它配套的 runtime 自己声明的是 `go 1.26.0`，主模块写得比它低会被 `go get` 顶上去，改不回去。生成类工具到用的那一步钉进 `tools/go.mod`，用 Go 的 `tool` 指令登记，`go mod tidy` 才不会把它清掉。
- goose v3.30.2：`go install github.com/pressly/goose/v3/cmd/goose@v3.30.2`，装在 `GOPATH/bin`，Windows 上那个目录不一定在 PATH 里。迁移在 `backend/db/migrations/`，本机跑 `goose -dir backend/db/migrations postgres "$DATABASE_URL" up`。
- 样例数据不是迁移，在 `backend/db/seed/`。从空库到有数据是一条命令，两台机器用法相同：`bash scripts/dev-db.sh`，它会清库重建。灌完还会把样例数据用到的缩略图 key 造成占位图，经上传接口传给本机图床（`backend/cmd/seedthumbs`），所以跑它之前先把图床起起来（`cd imghost && go run .`）；图床没起时数据库照常就绪，只是缩略图是 404，起图床后重跑一遍就补上。占位图默认是两层色块；评界面风格时可以换成替身封面（`cd backend && go run ./cmd/seedthumbs -style standin`，按真实封面的聚合统计造的抽象图，没有人物），不带参数重跑一遍或重跑 dev-db.sh 就换回去。script_kind 的清单（D56）不在 seed：它是站点定的基础数据，随迁移 0001 走，生产不灌 seed 也要有。
- Node：v24.18.0 / v24.17.0，npm 11.16.0 / 11.13.0，不引入 pnpm。Nuxt `^4.0.0`，锁文件里是 4.7.1（2026-12-12 核）。它没有 `devProxy` 这个配置项了：顶层的和 `nitro.devProxy` 都不生效，顶层那个 Nuxt 启动时也不报错。开发期把 `/api` 转给后端，用的是 Vite 开发服务器的 `vite.server.proxy`（`frontend/nuxt.config.ts`）。`npm run typecheck:generated` 看不到 `nuxt.config.ts`，整站的 `npm run typecheck` 连它一起查。
- 契约生成（第 3 步，2026-12-12 钉）：契约在 `openapi/openapi.yaml`，改完跑 `bash scripts/gen-api.sh`，它两边一起重新生成、再各编译一遍。生成物不手改：Go 的在 `backend/internal/httpapi/gen/api.go`，前端的在 `frontend/app/generated/api/`。
  - Go 侧 oapi-codegen v2.9.0，钉在 `tools/go.mod`，配置是 `tools/oapi-codegen.yaml`。backend 为此依赖 oapi-codegen/runtime v1.10.0 和 kin-openapi v0.153.0。
  - 前端侧 `@hey-api/openapi-ts` 0.99.0，按它自己的要求钉精确版本。配置是 `frontend/openapi-ts.config.ts`，客户端打包在生成物里，运行时零依赖。要求 Node 22.18 以上。
  - `typescript` 6.0.3：TS 7 换成了原生编译器，不带 JS 版的编译器 API，生成器跑不起来。升 TS 7 之前先确认 hey-api 跟上了。
  - 契约重新生成后的编译检查是 `npm run typecheck:generated`：tsc 跑 Nuxt 的 app 工程，不看 `.vue`，`scripts/gen-api.sh` 用的是它。整站的类型检查是 `npm run typecheck`（`nuxt typecheck`，走 vue-tsc，`.vue` 和 `server/` 都看），见下面第 5 步那一条。
- 数据库访问层（第 4 步，2026-12-12 钉）：查询手写在 `backend/db/queries/`，sqlc v1.31.1 从查询和表结构生成 `backend/internal/db/`，钉在 `tools/go.mod`，配置是 `backend/sqlc.yaml`。改了表结构、查询或配置就跑 `bash scripts/gen-db.sh`，它重新生成，再编译检查一遍。
  - sqlc 直接读 `backend/db/migrations/`：它认得 goose 的标记，只读 Up 那一段，不用另抄一份表结构。
  - 类型覆盖的 `db_type` 写不带 schema 的名字（`timestamptz`）。写成 `pg_catalog.timestamptz` 对不上，而且不报错，生成的代码还是老样子。
  - sqlc 推不出的表达式一律当成「不会为空」。视图里可空的列不能写 `min(…)::类型`：生成的类型扫不了 NULL，要到运行时才炸。写成取第一条的子查询，样子见 `visible_script_unit`。
- Go 的 lint（第 4 步，2026-12-12 钉）：golangci-lint v2.16.0，钉在 `tools/go.mod`。它要在 `backend/` 里才认得这个 module；从 `tools/` 里跑会报类型检查的错误，却照样写 `0 issues`。所以 `scripts/test-backend.sh` 先把它编到临时位置，再到 `backend/` 里跑，不要直接 `go tool golangci-lint`。
- 后端的测试（第 4 步，2026-12-12 钉）：一条命令 `bash scripts/test-backend.sh`，lint、`go vet`、集成测试。集成测试连本机 compose 的容器，但在里面另开一个 `uwuverse_test` 库，每次从迁移和样例数据重建，不碰开发库。灌库用的是 goose 的库版 v3.30.2（和命令行同一个版本，只在测试里用）。测试库的地址从 `DATABASE_URL` 推出来，没设或不是本机就报错，不跳过。一次 `go test` 里只能有一个包用它，读接口的测试都放在 `backend/internal/httpapi`。
- 后端本机跑法（第 4 步）：它不读 `.env`，要 `DATABASE_URL` 和 `IMAGE_BASE_URL` 两个环境变量，后者缺了起不来。在仓库根目录 `set -a; source <(tr -d '\r' < .env); set +a`，再 `cd backend && go run .`，监听 8080，端口可用 `PORT` 环境变量换（2026-12-14 加，验收的第二套后端就是这么并存的）。
- PostgreSQL：`postgres:16-alpine`（根目录 docker-compose.yml），本机端口 5434（5432/5433 被占）。
- 图床服务（imghost/，2026-12-12 钉）：单独一个 Go module，`go 1.26.0`。modernc.org/sqlite v1.64.0（不带 cgo；pragma 走 DSN 的 `_pragma` 参数——v1.64 实测赋值型 PRAGMA 有的不返回行，`QueryRow().Scan()` 会撞 ErrNoRows）＋ golang.org/x/image v0.49.0（WebP 只有解码，无编码器）。本机跑法 `cd imghost && go run .`（仓库根没有 go.mod，`go run ./imghost` 起不来），`IMGHOST_TOKEN` 必填、其余有默认值，数据在 `imghost/data/`（已 gitignore）。测试 `cd imghost && go test ./...`；上传接口的验收用例都在里面，webp fixture 已进库，跑测试不用装 Pillow。
- 本地一把起（2026-12-12 加）：`bash scripts/dev-up.sh` 起数据库容器、图床、后端、前端开发服务器，`bash scripts/dev-down.sh` 停（数据库容器不在管理范围）。图床和后端每次从当前源码编一份再起；端口上已有服务在跑就复用，不重复起。日志和 pid 在 `.run/dev/`（gitignore）。灌样例数据仍是 dev-db.sh 的事，它清库，dev-up 不碰数据。
- 爬虫回灌实验库（2026-12-13 加）：同一个 db 容器里另开一个 `uwuverse_crawler`，`bash scripts/dev-db-crawler.sh` 建库并把表结构升到最新（`--reset` 推倒重来）。只有表结构、不灌样例数据，脚本从不清库，dev-db.sh 和两个验收脚本也不碰它。连接串在 `.env` 的 `CRAWLER_DATABASE_URL`（.env.example 有默认值），和 `DATABASE_URL` 同实例同账号；爬虫侧、回灌工具和试看页面的后端从环境变量读它。迁移直改后旧实验库会漂移，形状不对就 `--reset`。
- 回灌实验的导出脚本（2026-12-13 加）：`cd crawler && python scripts/export_backfill.py` 把状态库导成 `data/backfill.json`（纯本地零网络，dry-run 默认、`--execute` 才落盘）。筛帖按 `is_script_post` 不按 stat；下架与形式映射不出的作品剪掉并报明细；`media_type` 按作品形式映射、動画优先——规则都在 docs/backfill.md「导出哪些」，纯逻辑在 `uwu_crawler/export_backfill.py`，有 pytest。
- 回灌实验的灌库工具（2026-12-13 加，契约见 [docs/backfill.md](docs/backfill.md)）：`cd backend && go run ./cmd/backfill -file <爬虫侧导出的 json>`，整库替换式灌进实验库。契约违例（版本、枚举、重复键、引用悬空、必填缺、平台身份矛盾）整份拒；软性问题（坏时间戳、清单外种类码）降级灌并打印。解析在 `internal/backfill` 有单测，灌库不进 go test，靠真库实测。正式写侧接口（D49 submit）落地后这条实验通道退役。
- 搜索（第 6 步，2026-12-15 钉，D59）：`pg_trgm` 1.6 随 `postgres:16-alpine` 自带，迁移 0001 里 `CREATE EXTENSION IF NOT EXISTS`；库的角色 `uwu` 是超级用户，开发库、测试库、回灌库都建得上。这一步没引新工具。
  - 这次改表是纯增量（扩展、六个 GIN 索引、`search_pattern` 函数）。开发库跑 `bash scripts/dev-db.sh` 重建，旧库也回滚得下去（新加的 Down 语句带 `IF EXISTS`）；回灌库不用 `--reset`，把迁移 0001 里新增的那几条语句对着它跑一遍就补上了，goose 记的版本不用动。
  - sqlc（v1.31.1）两条实测：命名参数 `sqlc.arg(名字)` 不能叫 `limit`，是保留字，报 syntax error；命名参数和位置参数不要混用，混了位置参数排 `$1`、命名参数排 `$2`，查询词的类型判不出来（`could not determine data type of parameter $1`）。一条查询里要么全位置、要么全命名，`db/queries/search.sql` 用的全命名。
  - 扩展带来的函数（`similarity`）sqlc 不认得，返回类型推不出来，显式写 `::real`；自己建的函数写在迁移里，sqlc 读迁移文件就认得返回类型。
  - 验索引走没走，在 psql 里要用 `SET enable_seqscan = off`：`\set` 设的是 psql 自己的变量，对服务端不起作用。
- Python（crawler/，2026-12-11 钉）：3.12.10（pyenv-win）。依赖 `pip install -r crawler/requirements.txt`（playwright==1.62.0、patchright==1.62.3、beautifulsoup4、lxml、pytest、Pillow==11.0.0——最后这个 2026-12-12 随封面成品 WebP 转换钉）；自有库不在 pypi，两台机器各自 `pip install -e <本机 python_general_lib 路径>`。浏览器走系统安装的 Chrome（`channel: chrome`），不用 playwright 自带下载。测试：`cd crawler && python -m pytest uwu_crawler/tests -q`。
- 前端的工具链（第 5 步，2026-12-12 钉，都钉精确版本在 `frontend/package.json`）：vue-tsc 3.4.1（和 typescript 6.0.3 对得上）、`@nuxt/eslint` 1.17.0、eslint 10.17.0、`@playwright/test` 1.66.0。`vue-router` 声明改成 `^5.6.1`（原先是脚手架留下的 `^4.5.0`）：Nuxt 4.7.1 自己依赖的是 `^5.5.3`，照旧的声明 node_modules 里会有两份路由库，整站类型检查还会报两段找不到 volar 插件的堆栈。
  - 整站类型检查 `cd frontend && npm run typecheck`。lint `npm run lint`，规则是 `@nuxt/eslint` 的默认一组，生成物（`app/generated/`）不 lint；另加了一条 D37 的规则：`app/` 里出现 `/me` 开头的地址字面量直接报错。
  - 端到端测试 `npm run test:e2e`，用系统装的 Chrome（`channel: 'chrome'`，同爬虫），固定两个 worker——开发服务器按需编译，多了会超时。用例在 `frontend/e2e/`，样例数据的 id 和条数集中写在 `e2e/sample.ts`。服务端渲染的页面刚打开时应用还没接管，这时操作表单走的是浏览器原生提交；要测接管之后的行为，先调 `e2e/fixtures.ts` 的 `settle(page)` 等接管完。
  - 前端的验收是一条命令 `bash scripts/test-frontend.sh`：lint、类型检查、端到端。脚本自己起图床和后端、跑完停掉，开发服务器由 Playwright 起（已在跑就复用）。它不重建数据，开发库里要先有样例数据，缺了开跑前就报出来。这套验收用自己的端口（2026-12-14 加）：后端 `E2E_API_PORT`（默认 8081）、前端 `E2E_WEB_PORT`（默认 3001），和平时在跑的一套（3000/8080，可能指着别的库）互不打扰，验收随时能跑、不用先停后起；平时那套的端口用 `BACKEND_PORT`/`FRONTEND_PORT` 换（dev-up.sh/dev-down.sh 同一组）。
- 第 7 步整体验收（2026-12-15 加，D60）是一条命令 `bash scripts/test-acceptance.sh`：生产构建的前端 + Go 反向代理 + 后端 + 图床整套起来，全量端到端对着生产栈跑一遍（`PLAYWRIGHT_BASE_URL` 指过去，Playwright 就不起自己的开发服务器），再用「改数据、看内容」实证 swr——带参数的缓存不串、过期先旧后新（TTL 60 秒，等 62 秒）、重启 Nuxt 缓存清空。前端构建带 `NUXT_IGNORE_LOCK=1` 绕开 dev 服务器锁：日常那套开着也能跑，`.nuxt` 各方都圈在 watch.ignored 里，并发写是 typecheck 以来的既成先例。反向代理是 `backend/cmd/devproxy`（Go 标准库，`/api` 前缀转后端、其余转前端，路径不改；旋钮 `DEVPROXY_ADDR`/`DEVPROXY_API_UPSTREAM`/`DEVPROXY_WEB_UPSTREAM` 都有默认值），发布管线的代理按部署拓扑（D41）另选。它自己的端口：代理 `ACCEPT_WEB_PORT`（默认 3002）、后端 `ACCEPT_API_PORT`（默认 8082）、前端 `ACCEPT_SSR_PORT`（默认 3003）——这三个必须由脚本自己起自己停（重启检查要杀要启），被占直接报错；图床共用 8090，在跑就复用。库是容器里另开的 `uwuverse_accept`，每次重建、不碰开发库，缓存检查改数据随便折腾；跑完进程全停，验收库留着、下次重建兜底。单次约 6–10 分钟（构建 + 全量 e2e + 62 秒的 TTL 等待）。
- 前端取数怎么接 Go（第 5 步，2026-12-12 定，D28 的落地）：分两半。浏览器那次同源、带 `/api` 前缀，开发期经 Vite 代理、线上经反向代理；服务端渲染那次不经代理，直接找 Go 的内部地址（`nuxt.config.ts` 的 `runtimeConfig.apiInternalUrl`，线上的值用环境变量 `NUXT_API_INTERNAL_URL` 覆盖，到第 7 步和 compose 一起三处补上）。两半都从 `app/plugins/api.ts` 拿生成的客户端，页面取数只走 `useApi()`（`app/composables/useApi.ts`）。内部地址不放进 `runtimeConfig.public`，不会随页面发给浏览器。本机直接跑生产构建（`npm run build` 后 `node .output/server/index.mjs`）时浏览器那一半没人转发 `/api`，只有整页加载可用——这层反向代理是第 7 步交付的：`backend/cmd/devproxy`（上面「第 7 步整体验收」那条），验收脚本和本机直跑生产构建都用它。
  - 接口报错到页面的换算在 `app/utils/apiError.ts`：40401、40402、40001 都是 404，Go 自己出错是 502，连不上 Go 是 503。
  - 页面参数的白名单在 `server/middleware/canonicalize.ts`，路由改了要跟着改。每个参数一条规则，规则给出规范写法；规则表用 `Map`，普通对象上 `?constructor=x` 这种参数名会查到原型上的东西。
  - 页面缓存（D13）只在生产构建里生效，生产 60 秒；开发期整个关掉（`nuxt.config.ts` 里那个模块）。开着的话改完代码第一次刷新拿到的还是旧页面，浏览器加载的却是新代码，两边对不上，刚改完就跑的端到端也会假失败。
  - 搜索结果页整页不渲染（`routeRules` 里 `/search` 是 `ssr: false`，D17），取数只在浏览器里发生，开发期也一样生效——上面关掉的只是 `swr`。
- 每一步开工时先钉死这一步用到的工具和版本，更新这一节。

## 红线

- `.env` 永不进 git；服务器上的 secret 和备份快照，AI 不读（D44）。
- 不在 `docs/architecture-rewrite` 分支上写代码。
