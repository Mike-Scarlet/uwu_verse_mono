#!/usr/bin/env bash
# 本地一把起：数据库容器、图床、后端、前端开发服务器。对应的一把停是 scripts/dev-down.sh。
# 在仓库根目录跑，Windows 的 Git Bash 和 Ubuntu 用法一样：bash scripts/dev-up.sh
#
# - 库：docker compose 拉起来，等它健康。不清库也不灌数据，那是 dev-db.sh 的事（它清库）；
#   新配的机器先跑一遍 dev-db.sh，再来起这套。
# - 图床和后端：每次从当前源码编一份再起（go build 有缓存，热的只要几秒），改完 Go 代码重跑一遍就是新的。
# - 前端开发服务器：npm run dev。
# 日志和 pid 落在 .run/dev/（gitignore）。端口上已经有服务在跑的不重复起，直接用那个，
# 和 test-frontend.sh 一个规矩——所以这套和验收脚本可以同时开着。
#
# 端口可用环境变量换：BACKEND_PORT（默认 8080）、FRONTEND_PORT（默认 3000），停的时候
# dev-down.sh 读同一对。图床不在其列：它的地址跟着 .env 的 IMGHOST_ADDR 走，还得和后端的
# IMAGE_BASE_URL 对上，单独挪容易错位。
set -euo pipefail

cd "$(dirname "$0")/.."
ROOT="$(pwd)"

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

BACKEND_PORT="${BACKEND_PORT:-8080}"
FRONTEND_PORT="${FRONTEND_PORT:-3000}"

RUN_DIR="$ROOT/.run/dev"
mkdir -p "$RUN_DIR/bin"

docker compose up -d --wait db

# 探一个端口有没有人应答。只用 bash 自带的 /dev/tcp，不依赖 curl。
# 探测地址按服务给一组（空格隔开），挨个试、谁应答都算有人：前端开发服务器绑哪个回环跟着
# 系统走——Windows 上只听 ::1（Node 24 实测，见 README「本机跑起来」），Linux 上只听
# 127.0.0.1（2026-12-15 实测），写死哪边另一台都会像没人应答一样起不来。
# 图床和后端两边都在 127.0.0.1。探测落空的连接在 Windows 上要耗两秒才报错，所以不做双栈扫
port_busy() {
    local addr
    for addr in $1; do
        (echo > "/dev/tcp/$addr/$2") 2> /dev/null && return 0
    done
    return 1
}

# start_service 文件名 显示名 探测地址 端口 目录 命令…：起一个服务，pid 记到 .run/dev/<文件名>.pid。
# 目录是服务的工作目录：图床的数据目录、后端读配置都跟着启动时所在的目录走（README「本机跑起来」）
start_service() {
    local key="$1" name="$2" probe="$3" port="$4" dir="$5"
    shift 5
    local logfile="$RUN_DIR/$key.log" pidfile="$RUN_DIR/$key.pid" pid attempt

    if port_busy "$probe" "$port"; then
        if [ -f "$pidfile" ] && kill -0 "$(cat "$pidfile")" 2> /dev/null; then
            echo "$name：已经在跑（端口 $port），跳过。"
        else
            echo "$name：端口 $port 被别的进程占着，不起，接着用那个。"
        fi
        return 0
    fi

    (
        cd "$dir" && exec "$@"
    ) > "$logfile" 2>&1 < /dev/null &
    pid=$!
    disown "$pid"
    echo "$pid" > "$pidfile"

    # 等端口有人应答；进程死了还不开端口就是起失败，不干等
    for attempt in $(seq 1 60); do
        port_busy "$probe" "$port" && break
        kill -0 "$pid" 2> /dev/null || break
        sleep 0.5
    done

    if ! port_busy "$probe" "$port"; then
        echo "$name 没起来。日志：$logfile，最后几行：" >&2
        tail -n 15 "$logfile" >&2 || true
        return 1
    fi
    echo "$name：起来了（端口 $port，日志 $logfile）。"
}

EXE="$(go env GOEXE)"
(cd imghost && go build -o "$RUN_DIR/bin/imghost$EXE" .)
(cd backend && go build -o "$RUN_DIR/bin/backend$EXE" .)

FAILED=0
start_service imghost 图床 127.0.0.1 8090 imghost "$RUN_DIR/bin/imghost$EXE" || FAILED=1
start_service backend 后端 127.0.0.1 "$BACKEND_PORT" backend env PORT="$BACKEND_PORT" "$RUN_DIR/bin/backend$EXE" || FAILED=1
start_service frontend 前端 "::1 127.0.0.1" "$FRONTEND_PORT" frontend env NUXT_DEV_API_URL="http://127.0.0.1:$BACKEND_PORT" npm run dev -- --port "$FRONTEND_PORT" || FAILED=1

if [ "$FAILED" -ne 0 ]; then
    echo "有服务没起来，日志位置在上面，起好了的不动。" >&2
    exit 1
fi

echo
echo "都起来了：前端 http://localhost:$FRONTEND_PORT（写 localhost；Windows 实测 127.0.0.1 连不上，Linux 上两个都通）"
echo "停：bash scripts/dev-down.sh（数据库容器不停）"
