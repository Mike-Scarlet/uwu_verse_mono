#!/usr/bin/env bash
# 爬虫回灌的实验库：同一个 db 容器里另开一个库，只建表结构，数据靠实验自己灌。
# 在仓库根目录跑，Windows 的 Git Bash 和 Ubuntu 用法一样：bash scripts/dev-db-crawler.sh
# 加 --reset 是推倒重来：先删库再建。
#
# 和开发库的分界：开发库 uwuverse 归 scripts/dev-db.sh（它每次清库灌样例数据），这个脚本只管
# 自己的库——从不清库，dev-db.sh 和两个验收脚本也不碰它。实验数据随容器 volume 留着，要连数据
# 一起清是 docker compose down -v（开发库也一起没了）。
#
# 库里只有表结构、没有样例数据。迁移是直改的（AGENTS.md），旧实验库会和最新表结构漂移，
# goose up 不报错；灌数据报「关系不存在」或列对不上就用 --reset。
set -euo pipefail

cd "$(dirname "$0")/.."

RESET=0
case "${1:-}" in
    "") ;;
    --reset) RESET=1 ;;
    *)
        echo "不认识的参数：$1（只有 --reset 一个）" >&2
        exit 1
        ;;
esac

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
case "${CRAWLER_DATABASE_URL:-}" in
    *@127.0.0.1:* | *@localhost:*) ;;
    *)
        echo "CRAWLER_DATABASE_URL 不是本机 compose 的库（.env.example 有默认值），停。" >&2
        exit 1
        ;;
esac

# 建库走容器里的 psql，goose 连的是连接串里的实例——两处必须是同一个实例，不然库建进了容器、
# 数据灌去了别处
endpoint() {
    local rest="${1#*://}"
    printf '%s' "${rest%%/*}"
}
if [ "$(endpoint "$DATABASE_URL")" != "$(endpoint "$CRAWLER_DATABASE_URL")" ]; then
    echo "CRAWLER_DATABASE_URL 和 DATABASE_URL 不是同一个实例（host:端口要一致），停。" >&2
    exit 1
fi

# 库名取连接串末段。库名拼在库里查重和建库的 SQL 里，只放行字母数字下划线
db_name() {
    local rest="${1%%\?*}"
    printf '%s' "${rest##*/}"
}
DB_NAME="$(db_name "$CRAWLER_DATABASE_URL")"
if [ -z "$DB_NAME" ] || [ "$DB_NAME" != "$(printf '%s' "$DB_NAME" | tr -cd 'A-Za-z0-9_')" ]; then
    echo "从 CRAWLER_DATABASE_URL 里取不出干净的库名：$DB_NAME，停。" >&2
    exit 1
fi
if [ "$DB_NAME" = "$(db_name "$DATABASE_URL")" ]; then
    echo "CRAWLER_DATABASE_URL 和 DATABASE_URL 是同一个库，实验会灌进开发库，停。" >&2
    exit 1
fi

# goose 装在 GOPATH/bin 下，Windows 上那个目录不一定在 PATH 里
GOOSE="$(command -v goose || true)"
if [ -z "$GOOSE" ]; then
    GOOSE="$(go env GOPATH)/bin/goose"
fi

docker compose up -d --wait db

if [ "$RESET" = 1 ]; then
    docker compose exec -T db psql -U uwu -d postgres -c "DROP DATABASE IF EXISTS \"$DB_NAME\""
fi

# 还没有就建。容器内 psql 走本地 socket 免密，README「常见问题」里同款用法
if [ "$(docker compose exec -T db psql -U uwu -d postgres -tAc \
        "SELECT count(*) FROM pg_database WHERE datname = '$DB_NAME'")" = "0" ]; then
    docker compose exec -T db psql -U uwu -d postgres -c "CREATE DATABASE \"$DB_NAME\""
    echo "建了实验库 $DB_NAME。"
else
    echo "实验库 $DB_NAME 已经在，里面的数据不动。"
fi

# 空库补表结构，已有库升到最新。不清也不回滚：实验数据在库里，回滚会删表
"$GOOSE" -dir backend/db/migrations postgres "$CRAWLER_DATABASE_URL" up

echo
echo "实验库 $DB_NAME 就绪：只有表结构。灌数据是实验自己的事（爬虫侧或手工 SQL）。"
echo "想用页面上看效果：先 bash scripts/dev-down.sh，再照 README「本机跑起来」单个起，"
echo "后端那条把 DATABASE_URL 换成 \$CRAWLER_DATABASE_URL。看完 bash scripts/dev-up.sh 回开发库。"
