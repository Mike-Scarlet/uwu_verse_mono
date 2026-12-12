#!/usr/bin/env bash
# 数据库访问层改完跑这个：重新生成 backend/internal/db/，再编译检查一遍。
# 在仓库根目录跑，Windows 的 Git Bash 和 Ubuntu 用法一样：bash scripts/gen-db.sh
#
# 改了表结构（backend/db/migrations/）、查询（backend/db/queries/）或 backend/sqlc.yaml 就要跑。
# 生成物不手改：backend/internal/db/
set -euo pipefail

cd "$(dirname "$0")/.."

# sqlc 钉在 tools/go.mod，要从 tools/ 目录跑才用得上那份 go.mod。
# 配置里的路径相对 backend/sqlc.yaml 所在的目录
(cd tools && go tool sqlc -f ../backend/sqlc.yaml generate)

# 查询写坏了在这里当场暴露：能生成出来，不等于编译得过
(cd backend && go build ./... && go vet ./...)

echo "数据库访问层重新生成完毕，编译通过。"
