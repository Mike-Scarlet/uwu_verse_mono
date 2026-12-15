#!/usr/bin/env bash
# 第 7 步的整体验收（D60）：生产构建的前端 + Go 反向代理 + 后端 + 图床整套跑起来，
# 全量端到端对着它过一遍，再用「改数据、看内容」实证 swr 缓存的三个结论。
# 在仓库根目录跑，Windows 的 Git Bash 和 Ubuntu 用法一样：bash scripts/test-acceptance.sh
#
# 和计划原文的差异（2026-12-15 站长拍的）：「docker compose 一键起全套」按脚本形态落地，
# compose 继续只管数据库；容器化和发布另走管线（部署拓扑 D41，明确挂起，不抢跑）。
#
# - 库：容器里另开一个 uwuverse_accept，每次重建（同 uwuverse_test 的模式），不碰开发库。
#   缓存检查要改数据，改在验收库里随便折腾。跑完不删，下次重建兜底。
# - 四样服务都从当前源码现编现起，跑完全停：后端 8082、前端生产构建 3003、反向代理
#   3002（backend/cmd/devproxy：/api 转后端，其余转前端；发布管线的代理按 D41 另选）。
#   这三个端口必须是本脚本自己起的进程——重启检查要杀要启，端口被占直接停。
#   图床共用 8090，在跑就复用（同 test-frontend.sh 的规矩），所以这套和日常、e2e 两套并存。
# - 前端是 npm run build 的生产构建：swr 页面缓存只在生产里生效（nuxt.config.ts 的开发期开关），
#   缓存检查验的就是它。搜索页是 ssr:false 全靠浏览器取数，反代正是这一步交付的东西（AGENTS.md）。
# - e2e：PLAYWRIGHT_BASE_URL 指向 3002，Playwright 不再自己起开发服务器
#   （playwright.config.ts 现成的钩子），全量用例 + 走查对着生产栈跑。
# - 缓存检查（node http 内容对比，D38 玩具页同一验证法；Nitro 不发 x-nitro-cache 头，验证靠内容）：
#   参数不串（/ 与 /?page=2、/media/2 与 ?author= 各占一份）→ swr 先旧后新（TTL 60 秒，
#   实际等 62 秒）→ 重启 Nuxt 缓存清空。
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

ACCEPT_WEB_PORT="${ACCEPT_WEB_PORT:-3002}"
ACCEPT_API_PORT="${ACCEPT_API_PORT:-8082}"
ACCEPT_SSR_PORT="${ACCEPT_SSR_PORT:-3003}"

# 验收库：连接串从 DATABASE_URL 推（同实例同账号，换库名），推不出来就停
ACCEPT_DATABASE_URL="$(printf '%s' "$DATABASE_URL" | sed 's|/uwuverse?|/uwuverse_accept?|')"
if [ "$ACCEPT_DATABASE_URL" = "$DATABASE_URL" ]; then
    echo "从 DATABASE_URL 推不出验收库地址（应该是 …/uwuverse?…），停。" >&2
    exit 1
fi

BASE="http://127.0.0.1:$ACCEPT_WEB_PORT"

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

port_busy() {
    (echo > "/dev/tcp/127.0.0.1/$1") 2> /dev/null
}

for port in "$ACCEPT_WEB_PORT" "$ACCEPT_API_PORT" "$ACCEPT_SSR_PORT"; do
    if port_busy "$port"; then
        echo "端口 $port 被占。这三个端口（代理/后端/前端）必须由本脚本自己起、自己停，" >&2
        echo "先停掉占端口的进程再跑。" >&2
        exit 1
    fi
done

# goose 装在 GOPATH/bin 下，Windows 上那个目录不一定在 PATH 里
GOOSE="$(command -v goose || true)"
if [ -z "$GOOSE" ]; then
    GOOSE="$(go env GOPATH)/bin/goose"
fi

docker compose up -d --wait db

# 验收库每次推倒重建。WITH (FORCE) 把上次中途崩掉残留的连接一起断掉（PostgreSQL 13+）
docker compose exec -T db psql -v ON_ERROR_STOP=1 -U uwu -d postgres \
    -c "DROP DATABASE IF EXISTS uwuverse_accept WITH (FORCE)" \
    -c "CREATE DATABASE uwuverse_accept" > /dev/null
"$GOOSE" -dir backend/db/migrations postgres "$ACCEPT_DATABASE_URL" up
"$GOOSE" -dir backend/db/seed -no-versioning postgres "$ACCEPT_DATABASE_URL" up
echo "验收库就绪：uwuverse_accept（迁移 + 样例数据）。"

BUILD_DIR="$(mktemp -d)"
IMGHOST_PID=""
BACKEND_PID=""
FRONTEND_PID=""
PROXY_PID=""

cleanup() {
    local status=$?
    for pid in "$PROXY_PID" "$FRONTEND_PID" "$BACKEND_PID" "$IMGHOST_PID"; do
        [ -z "$pid" ] || kill "$pid" 2> /dev/null || true
    done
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
(cd backend && go build -o "$BUILD_DIR/backend$EXE" .)
(cd imghost && go build -o "$BUILD_DIR/imghost$EXE" .)
(cd backend && go build -o "$BUILD_DIR/devproxy$EXE" ./cmd/devproxy)
echo "Go 三样编好了。"

# 构建绕开 dev 服务器锁（NUXT_IGNORE_LOCK=1）：日常那套的开发服务器可能开着，.nuxt 各方都圈在
# watch.ignored 里（nuxt.config.ts），并发写 .nuxt 是 typecheck 以来的既成先例，不用先停后起
(cd frontend && NUXT_IGNORE_LOCK=1 npm run build)
echo "前端生产构建好了（frontend/.output）。"

# 图床：在跑就复用（文件都在 imghost/data/，谁起的都一样）；没在跑就起一个，收尾停掉
if port_busy 8090; then
    echo "图床：8090 上已经有在跑的，用那个。"
else
    (
        cd imghost && exec "$BUILD_DIR/imghost$EXE"
    ) > "$BUILD_DIR/imghost.log" 2>&1 < /dev/null &
    IMGHOST_PID=$!
    disown "$IMGHOST_PID"
    if ! wait_port 8090; then
        echo "图床没起来。" >&2
        exit 1
    fi
    echo "图床：起来了（8090）。"
fi

# 缩略图占位图给验收库的 key 传一份。dev-db.sh 对图床连不上只警告，这里不行：
# e2e 的 global-setup 开跑前就要取到一张缩略图，缺了是硬前提
(cd backend && go build -o "$BUILD_DIR/seedthumbs$EXE" ./cmd/seedthumbs)
SEEDTHUMBS_STATUS=0
DATABASE_URL="$ACCEPT_DATABASE_URL" "$BUILD_DIR/seedthumbs$EXE" || SEEDTHUMBS_STATUS=$?
if [ "$SEEDTHUMBS_STATUS" -ne 0 ]; then
    echo "占位图没传上去（seedthumbs 退出码 $SEEDTHUMBS_STATUS，3 = 图床连不上）。验收硬前提，停。" >&2
    exit 1
fi

(
    cd backend && exec env PORT="$ACCEPT_API_PORT" DATABASE_URL="$ACCEPT_DATABASE_URL" IMAGE_BASE_URL="${IMAGE_BASE_URL:-http://127.0.0.1:8090}" "$BUILD_DIR/backend$EXE"
) > "$BUILD_DIR/backend.log" 2>&1 < /dev/null &
BACKEND_PID=$!
disown "$BACKEND_PID"

(
    cd frontend && exec env HOST=127.0.0.1 PORT="$ACCEPT_SSR_PORT" NUXT_API_INTERNAL_URL="http://127.0.0.1:$ACCEPT_API_PORT" node .output/server/index.mjs
) > "$BUILD_DIR/frontend.log" 2>&1 < /dev/null &
FRONTEND_PID=$!
disown "$FRONTEND_PID"

(
    exec env DEVPROXY_ADDR="127.0.0.1:$ACCEPT_WEB_PORT" DEVPROXY_API_UPSTREAM="http://127.0.0.1:$ACCEPT_API_PORT" DEVPROXY_WEB_UPSTREAM="http://127.0.0.1:$ACCEPT_SSR_PORT" "$BUILD_DIR/devproxy$EXE"
) > "$BUILD_DIR/proxy.log" 2>&1 < /dev/null &
PROXY_PID=$!
disown "$PROXY_PID"

for service in "后端 $ACCEPT_API_PORT" "前端（生产构建） $ACCEPT_SSR_PORT" "反向代理 $ACCEPT_WEB_PORT"; do
    read -r name port <<< "$service"
    if ! wait_port "$port"; then
        echo "$name 没起来。" >&2
        exit 1
    fi
done
echo "整套起来了：代理 $BASE（/api → $ACCEPT_API_PORT，其余 → $ACCEPT_SSR_PORT）。"

# 整链路探一口：代理 → 后端 → 验收库。条数对不对由 e2e 的 global-setup 严格查，这里只确认通
TOTALS="$(node -e "fetch('$BASE/api/script_units?page=1').then(async r => { if (!r.ok) process.exit(2); const b = await r.json(); console.log(b.total_items) }).catch(() => process.exit(3))")" || {
    echo "整链路不通：GET $BASE/api/script_units 没拿到数据。看上面各服务的日志。" >&2
    exit 1
}
echo "整链路通了（脚本单元 $TOTALS 条）。"

(cd frontend && PLAYWRIGHT_BASE_URL="$BASE" NUXT_API_INTERNAL_URL="http://127.0.0.1:$ACCEPT_API_PORT" npm run test:e2e)
echo "全量端到端全绿（对着生产栈）。"

# ── 缓存检查 ─────────────────────────────────────────────
# 取回一个页面并提取信息的小工具：状态码、Location（301）、正则首匹配、正文长度。
# Node 的 fetch 按规范吞掉 3xx，拿不到 Location，所以直接用 http.get 不跟重定向
cat > "$BUILD_DIR/fetchraw.mjs" << 'EOF'
import http from 'node:http'
const [rawUrl, regexRaw] = process.argv.slice(2)
const u = new URL(rawUrl)
const req = http.get(u, { headers: { 'user-agent': 'test-acceptance' } }, (res) => {
    const chunks = []
    res.on('data', (c) => chunks.push(c))
    res.on('end', () => {
        const body = Buffer.concat(chunks).toString('utf8')
        console.log(`STATUS=${res.statusCode}`)
        if (res.headers.location) console.log(`LOCATION=${res.headers.location}`)
        console.log(`LENGTH=${Buffer.byteLength(body)}`)
        if (regexRaw) {
            const m = body.match(new RegExp(regexRaw))
            console.log(`MATCH=${m ? m[0] : ''}`)
        }
    })
})
req.on('error', (e) => {
    console.log('STATUS=0')
    console.log(`ERR=${e.message}`)
})
EOF

fetch_field() {
    node "$BUILD_DIR/fetchraw.mjs" "$1" "$2" | sed -n "s/^$3=//p"
}

fail() {
    echo "缓存检查失败：$1" >&2
    exit 1
}

# 首页正文里第一个 /media 链接：第一条脚本单元的媒体卡标题链接，缓存新旧看它换没换
FIRST_MEDIA='href="/media/[0-9]+"'

echo "缓存检查开始（这一段约 70 秒）。"

# 1) 带参数的缓存不串：/ 和 /?page=2 各占一份；媒体页的 ?author= 范围同理
HOME_H1="$(fetch_field "$BASE/" "$FIRST_MEDIA" MATCH)"
[ -n "$HOME_H1" ] || fail "首页没取到媒体链接"
[ "$(fetch_field "$BASE/" "$FIRST_MEDIA" MATCH)" = "$HOME_H1" ] || fail "首页两次取回不一致，像是没进缓存"
HOME_H2="$(fetch_field "$BASE/?page=2" "$FIRST_MEDIA" MATCH)"
[ -n "$HOME_H2" ] || fail "第 2 页没取到媒体链接"
if [ "$HOME_H1" = "$HOME_H2" ]; then
    fail "第 1 页和第 2 页第一条媒体相同（$HOME_H1），参数像串了或数据不对"
fi
[ "$(fetch_field "$BASE/?page=2" "$FIRST_MEDIA" MATCH)" = "$HOME_H2" ] || fail "第 2 页两次取回不一致，像是没进缓存"

MEDIA_LEN="$(fetch_field "$BASE/media/2" '' LENGTH)"
MEDIA_AUTHOR_LEN="$(fetch_field "$BASE/media/2?author=2" '' LENGTH)"
if [ "$MEDIA_LEN" = "$MEDIA_AUTHOR_LEN" ]; then
    fail "/media/2 和 /media/2?author=2 正文长度相同，范围像没分开"
fi
[ "$(fetch_field "$BASE/media/2" '' LENGTH)" = "$MEDIA_LEN" ] || fail "/media/2 两次取回不一致，像是没进缓存"

# 2) canonicalize 在生产栈活着：规范外的参数 301 掉
CANON_STATUS="$(fetch_field "$BASE/?page=1" '' STATUS)"
[ "$CANON_STATUS" = "301" ] || fail "GET /?page=1 回了 $CANON_STATUS，像 301 掉才对"
[ "$(fetch_field "$BASE/?page=1" '' LOCATION)" = "/" ] || fail "GET /?page=1 的 Location 不对"

# 3) swr 生效：改了库，缓存里的旧页面先顶着；TTL 过期先旧后新
# （|| true 放在替换里：让下面的 [ ] 检查有机会把话说清，而不是 set -e 直接把脚本带走）
MUTATE1="$( { docker compose exec -T db psql -q -U uwu -d uwuverse_accept \
    -c "UPDATE post SET published_at = now() WHERE script_unit_id = 2" >/dev/null && echo ok; } || true )"
[ "$MUTATE1" = "ok" ] || fail "改库失败（把单元 2 的发布时间改成现在）"
[ "$(fetch_field "$BASE/" "$FIRST_MEDIA" MATCH)" = "$HOME_H1" ] || fail "改库后首页立刻变了——缓存没接住"
[ "$(fetch_field "$BASE/?page=2" "$FIRST_MEDIA" MATCH)" = "$HOME_H2" ] || fail "改库后第 2 页立刻变了——缓存没接住"

sleep 62
STALE_H1="$(fetch_field "$BASE/" "$FIRST_MEDIA" MATCH)"
if [ "$STALE_H1" != "$HOME_H1" ]; then
    fail "TTL 过期后第一次取回就变新了，没有「先发旧的」这一步，swr 的语义不对"
fi
FRESH_H1="$STALE_H1"
for _ in 1 2 3; do
    sleep 1
    FRESH_H1="$(fetch_field "$BASE/" "$FIRST_MEDIA" MATCH)"
    if [ "$FRESH_H1" != "$HOME_H1" ]; then
        break
    fi
done
if [ "$FRESH_H1" = "$HOME_H1" ]; then
    fail "TTL 过期后取了 4 次还是旧内容，后台重渲染没发生"
fi
echo "  swr 先旧后新：过期后第一发是旧的，紧接着换了（$HOME_H1 → $FRESH_H1）。"

# 4) 重启清缓存：再改一次库，烤住旧内容，重启 Nuxt 后一发就是新。
# 换单元 4 不换单元 3：它俩首页首条的链接要看的是媒体 id，单元 2、3 的媒体都是 media 2，
# 两次改成一样的首条，重启那步「变没变」就没法定了；单元 4 的媒体是 media 3
MUTATE2="$( { docker compose exec -T db psql -q -U uwu -d uwuverse_accept \
    -c "UPDATE post SET published_at = now() WHERE script_unit_id = 4" >/dev/null && echo ok; } || true )"
[ "$MUTATE2" = "ok" ] || fail "改库失败（把单元 4 的发布时间改成现在）"
[ "$(fetch_field "$BASE/" "$FIRST_MEDIA" MATCH)" = "$FRESH_H1" ] || fail "第二次改库后首页立刻变了——缓存没接住"

kill "$FRONTEND_PID" 2> /dev/null || true
for _ in $(seq 1 50); do
    port_busy "$ACCEPT_SSR_PORT" || break
    sleep 0.2
done
if port_busy "$ACCEPT_SSR_PORT"; then
    fail "前端进程杀了端口还在，重启检查没法继续"
fi
(
    cd frontend && exec env HOST=127.0.0.1 PORT="$ACCEPT_SSR_PORT" NUXT_API_INTERNAL_URL="http://127.0.0.1:$ACCEPT_API_PORT" node .output/server/index.mjs
) >> "$BUILD_DIR/frontend.log" 2>&1 < /dev/null &
FRONTEND_PID=$!
disown "$FRONTEND_PID"
wait_port "$ACCEPT_SSR_PORT" || fail "前端重启后没起来"

RESTART_H1="$(fetch_field "$BASE/" "$FIRST_MEDIA" MATCH)"
if [ "$RESTART_H1" = "$FRESH_H1" ]; then
    fail "重启前端后首页还是旧内容（$RESTART_H1）——缓存重启该清空的，或数据没重取"
fi
echo "  重启清空：重启后一发就是新内容（$FRESH_H1 → $RESTART_H1）。"

echo
echo "第 7 步整体验收通过：全量端到端全绿，swr 生效、带参数的缓存不串、重启清空。"
