# AGENTS.md

本仓库的落地约定，AI 开工前必读。架构决策见 [docs/architecture.md](docs/architecture.md)，决策用 D 加数字编号。

## 工程约定

- 钉死版本和写法：Nuxt 4.x，只用 `<script setup>` 加 TypeScript，不用 Options API。Go 1.26，标准库 `net/http` 路由（D42）。爬虫另有对应条款，定了再补。
- 前端不写业务接口：数据只走从 OpenAPI 生成的类型化客户端（D2），业务逻辑全在 Go。
- 登录态归 Go：会话 cookie 由 Go 签发（HttpOnly），前端只转发，每个接口由 Go 自己校验。
- SSR 输出里不得出现个人数据：个人状态只从浏览器侧补取，不在组件里直接 `useFetch('/me/...')` 再靠水合兜底。
- 让 AI 自己验收：类型检查、lint、Playwright 测试跑绿才算完。爬虫本来就要用 Playwright，可以共用。
- 配置三段式透传：配置文件里的 `${VAR}` 占位、`.env.example`、compose 的 `environment:` 三处一起改，漏第三处只会在生产上炸。
- 生成的代码不手改：OpenAPI 生成的客户端和服务端骨架，以及以后的数据库访问层，都算生成物，lint 排除它们。lint 规则从 warn 起步，逐步收紧。
- 文本文件一律 LF，靠根目录的 `.gitattributes` 保证。两台机器检出要一致，不然 bash 脚本在 Windows 上跑不起来。

## 本步钉死的版本

- 两台机器轮流开发，环境会漂移：一台 Windows，一台 Ubuntu 22.04。下面记的是两台各自的实测值（2026-12-10），前一个 Ubuntu，后一个 Windows。换机器先把本机状态补齐：`cp .env.example .env`、`npm ci`、`bash scripts/dev-db.sh`。
- Go：go1.26.5 / go1.26.2，`go.mod` 只写 `go 1.26`。生成类工具（oapi-codegen、sqlc）到用的那一步钉进 `tools/go.mod`。
- goose v3.30.2：`go install github.com/pressly/goose/v3/cmd/goose@v3.30.2`，装在 `GOPATH/bin`，Windows 上那个目录不一定在 PATH 里。迁移在 `backend/db/migrations/`，本机跑 `goose -dir backend/db/migrations postgres "$DATABASE_URL" up`。
- 样例数据不是迁移，在 `backend/db/seed/`。从空库到有数据是一条命令，两台机器用法相同：`bash scripts/dev-db.sh`，它会清库重建。
- Node：v24.18.0 / v24.17.0，npm 11.16.0 / 11.13.0，不引入 pnpm。Nuxt `^4.0.0`。
- PostgreSQL：`postgres:16-alpine`（根目录 docker-compose.yml），本机端口 5434（5432/5433 被占）。
- 每一步开工时先钉死这一步用到的工具和版本，更新这一节。

## 红线

- `.env` 永不进 git；服务器上的 secret 和备份快照，AI 不读（D44）。
- 不在 `docs/architecture-rewrite` 分支上写代码。
