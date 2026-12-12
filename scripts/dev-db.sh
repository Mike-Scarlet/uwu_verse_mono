#!/usr/bin/env bash
# 第 2 步的完成标志：一条命令从空库跑到有数据。
# 在仓库根目录跑，Windows 的 Git Bash 和 Ubuntu 用法一样：bash scripts/dev-db.sh
#
# 做四件事：起数据库容器 → 表结构回滚到零再升到最新，等于一个空库 → 灌样例数据 → 占位图传给本机图床。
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

# 样例数据引用的缩略图 key，图床上要有文件页面上才看得到图（docs/image-host.md 第 3 节第 9 条）：
# 按库里的 key 逐个造占位图，走图床的上传接口。前提是本机图床在跑（cd imghost && go run .）。
# 没在跑时数据库照常就绪，只是缩略图会 404，所以只提示、不中断；退出码 3 是生成器约定的「图床连不上」。
# 不用 go run：它把程序的退出码吞成 1，只打印一行 exit status，先编出来直接跑才拿得到
BUILD_DIR="$(mktemp -d)"
trap 'rm -rf "$BUILD_DIR"' EXIT
SEEDTHUMBS="$BUILD_DIR/seedthumbs$(go env GOEXE)"
(cd backend && go build -o "$SEEDTHUMBS" ./cmd/seedthumbs)
SEEDTHUMBS_STATUS=0
"$SEEDTHUMBS" || SEEDTHUMBS_STATUS=$?
case "$SEEDTHUMBS_STATUS" in
    0) ;;
    3)
        echo "提示：本机图床没在跑，样例数据的占位图没有上传，缩略图会是 404。" >&2
        echo "      起图床后重跑本脚本就补上：cd imghost && go run ." >&2
        ;;
    *) exit "$SEEDTHUMBS_STATUS" ;;
esac
