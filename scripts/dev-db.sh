#!/usr/bin/env bash
# 第 2 步的完成标志：一条命令从空库跑到有数据。
# 在仓库根目录跑，Windows 的 Git Bash 和 Ubuntu 用法一样：bash scripts/dev-db.sh
#
# 做三件事：起数据库容器 → 表结构回滚到零再升到最新，等于一个空库 → 灌样例数据。
# 会清掉库里现有的数据，所以只认本机 compose 起的库，别的地址直接停。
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

# goose 装在 GOPATH/bin 下，Windows 上那个目录不一定在 PATH 里
GOOSE="$(command -v goose || true)"
if [ -z "$GOOSE" ]; then
    GOOSE="$(go env GOPATH)/bin/goose"
fi

docker compose up -d --wait db

# 空库上还没有版本表时 reset 会报错；status 不报错，还会顺手把版本表建起来。
# 它的输出没用。连不上的话不在这里停，下一步 reset 会把原因打出来
"$GOOSE" -dir backend/db/migrations postgres "$DATABASE_URL" status > /dev/null 2>&1 || true
"$GOOSE" -dir backend/db/migrations postgres "$DATABASE_URL" reset
"$GOOSE" -dir backend/db/migrations postgres "$DATABASE_URL" up
"$GOOSE" -dir backend/db/seed -no-versioning postgres "$DATABASE_URL" up

echo "数据库就绪：表结构加样例数据。"
