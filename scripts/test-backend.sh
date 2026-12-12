#!/usr/bin/env bash
# 后端的验收：lint、类型检查（go vet）、集成测试，全绿才算完（AGENTS.md）。
# 在仓库根目录跑，Windows 的 Git Bash 和 Ubuntu 用法一样：bash scripts/test-backend.sh
#
# 集成测试要连本机 compose 的库。它用的是容器里另开的一个测试库，每次重建（backend/internal/testdb），
# 不碰开发库 uwuverse。测试库的地址从 DATABASE_URL 推出来，所以要先读 .env；只认本机 compose 起的库。
set -euo pipefail

cd "$(dirname "$0")/.."

if [ ! -f .env ]; then
    echo "缺 .env，先跑：cp .env.example .env" >&2
    exit 1
fi

# .env 在 Windows 上检出来可能带 CRLF，去掉 \r 再导出
set -a
# shellcheck disable=SC1091
source <(tr -d '\r' < .env)
set +a

case "${DATABASE_URL:-}" in
    *@127.0.0.1:* | *@localhost:*) ;;
    *)
        echo "DATABASE_URL 不是本机 compose 的库，停。" >&2
        exit 1
        ;;
esac

docker compose up -d --wait db

# lint 也钉在 tools/go.mod，但它要在 backend/ 里才认得 backend 这个 module，
# 从 tools/ 里跑会报「目录不在本 module 里」的类型检查错误，然后照样写 0 issues。
# 所以先把它编到临时位置，再到 backend/ 里跑
LINT_DIR="$(mktemp -d)"
trap 'rm -rf "$LINT_DIR"' EXIT
(cd tools && go build -o "$LINT_DIR/golangci-lint" github.com/golangci/golangci-lint/v2/cmd/golangci-lint)
(cd backend && "$LINT_DIR/golangci-lint" run ./...)

(cd backend && go vet ./... && go test ./...)

echo "后端验收通过：lint、vet、测试全绿。"
