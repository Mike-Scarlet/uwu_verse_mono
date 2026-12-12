#!/usr/bin/env bash
# 契约（openapi/openapi.yaml）改完跑这个：两边一起重新生成，再各编译一遍。
# 在仓库根目录跑，Windows 的 Git Bash 和 Ubuntu 用法一样：bash scripts/gen-api.sh
#
# 生成物不手改（D2）：backend/internal/httpapi/gen/api.go、frontend/app/generated/api/
set -euo pipefail

cd "$(dirname "$0")/.."

# Go 的生成器钉在 tools/go.mod，要从 tools/ 目录跑才用得上那份 go.mod
(cd tools && go tool oapi-codegen --config oapi-codegen.yaml ../openapi/openapi.yaml)
(cd frontend && npm run gen:api --silent)

# 契约写坏了在这里当场暴露：生成代码能生成出来，不等于两边编译得过
(cd backend && go build ./... && go vet ./...)
(cd frontend && npm run typecheck:generated --silent)

echo "契约重新生成完毕，两边都编译通过。"
