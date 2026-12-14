#!/usr/bin/env bash
# 前端的验收：lint、类型检查（vue-tsc）、Playwright 端到端，全绿才算完（AGENTS.md）。
# 在仓库根目录跑，Windows 的 Git Bash 和 Ubuntu 用法一样：bash scripts/test-frontend.sh
#
# 端到端要整套都在跑：装着样例数据的库、图床、后端、前端开发服务器。
# - 库：和后端验收一样只认本机 compose 起的，脚本会把它拉起来。
# - 图床和后端：脚本自己起、跑完停掉。后端起在验收专用的端口（E2E_API_PORT，默认 8081），
#   图床用 8090（两套栈共用一个）；端口上已经有在跑的就用那个。
# - 前端开发服务器：Playwright 自己起（E2E_WEB_PORT，默认 3001），已经在跑就复用
#   （frontend/playwright.config.ts）。
# 验收这套和平时在跑的一套（3000/8080，可能指着别的库）互不打扰，随时能跑，不用先停后起。
# 数据不在这里重建，免得动到开发库：uwuverse 里要先有样例数据（bash scripts/dev-db.sh），
# 缺了在开跑前就报出来（frontend/e2e/global-setup.ts），不让几十个用例各失败一遍。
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

# 验收专用端口。Playwright（起前端）按同一对变量读同一个默认（frontend/playwright.config.ts），
# 两边要对上
E2E_WEB_PORT="${E2E_WEB_PORT:-3001}"
E2E_API_PORT="${E2E_API_PORT:-8081}"

# 等一个端口有人应答。只用 bash 自带的 /dev/tcp，不依赖 curl
wait_port() {
    local attempt
    for attempt in $(seq 1 100); do
        if (echo > "/dev/tcp/127.0.0.1/$1") 2> /dev/null; then
            return 0
        fi
        sleep 0.2
    done
    return 1
}

BUILD_DIR="$(mktemp -d)"
IMGHOST_PID=""
BACKEND_PID=""

cleanup() {
    local status=$?
    [ -z "$IMGHOST_PID" ] || kill "$IMGHOST_PID" 2> /dev/null || true
    [ -z "$BACKEND_PID" ] || kill "$BACKEND_PID" 2> /dev/null || true
    if [ "$status" -ne 0 ]; then
        for log in "$BUILD_DIR"/*.log; do
            [ -f "$log" ] || continue
            echo "--- $(basename "$log") 的最后几行（不含请求日志）" >&2
            grep -v '"msg":"request"' "$log" | tail -n 15 >&2 || true
        done
    fi
    rm -rf "$BUILD_DIR"
}
trap cleanup EXIT

EXE="$(go env GOEXE)"
(cd imghost && go build -o "$BUILD_DIR/imghost$EXE" .)
(cd backend && go build -o "$BUILD_DIR/backend$EXE" .)

# 图床的数据目录和账本是相对 imghost/ 的，所以要从那个目录里起。
# disown：收尾时 kill 掉它们，bash 就不会再打一行 Terminated
(
    cd imghost && exec "$BUILD_DIR/imghost$EXE"
) > "$BUILD_DIR/imghost.log" 2>&1 < /dev/null &
IMGHOST_PID=$!
disown "$IMGHOST_PID"
(
    cd backend && exec env PORT="$E2E_API_PORT" "$BUILD_DIR/backend$EXE"
) > "$BUILD_DIR/backend.log" 2>&1 < /dev/null &
BACKEND_PID=$!
disown "$BACKEND_PID"

for service in "图床 8090 $IMGHOST_PID" "后端 $E2E_API_PORT $BACKEND_PID"; do
    read -r name port pid <<< "$service"
    if ! wait_port "$port"; then
        echo "$name 没起来。" >&2
        exit 1
    fi
    if ! kill -0 "$pid" 2> /dev/null; then
        echo "提示：$port 端口上已经有$name在跑，用的是它。" >&2
    fi
done

(cd frontend && npm run lint && npm run typecheck)
(cd frontend && npm run test:e2e)

echo "前端验收通过：lint、类型检查、端到端测试全绿。"
