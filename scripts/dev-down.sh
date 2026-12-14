#!/usr/bin/env bash
# 停 dev-up.sh 起的服务：前端、后端、图床。数据库容器不在管理范围——起一次就让它跑着，
# 下次 dev-up 直接用。在仓库根目录跑：bash scripts/dev-down.sh
#
# 端口提示用的环境变量和 dev-up.sh 同一组：BACKEND_PORT（默认 8080）、FRONTEND_PORT（默认 3000）。
# 停挪过端口的那套时设一样的值，下面的端口检查才报得准
set -euo pipefail

cd "$(dirname "$0")/.."

RUN_DIR=".run/dev"

BACKEND_PORT="${BACKEND_PORT:-8080}"
FRONTEND_PORT="${FRONTEND_PORT:-3000}"

# stop_one 文件名 显示名：按 pid 文件停一个服务
stop_one() {
    local key="$1" name="$2" pidfile="$RUN_DIR/$1.pid" pid
    if [ ! -f "$pidfile" ]; then
        return 0
    fi
    pid="$(cat "$pidfile")"
    if kill -0 "$pid" 2> /dev/null; then
        # Windows 的 Git Bash：要连进程树一起杀（npm 这类外面还有几层），光 kill 只死最外层
        if [ -f "/proc/$pid/winpid" ]; then
            taskkill //PID "$(cat "/proc/$pid/winpid")" //T //F > /dev/null 2>&1 || true
        else
            kill "$pid" 2> /dev/null || true
        fi
        echo "停了 $name。"
    else
        echo "$name 本来就没在跑。"
    fi
    rm -f "$pidfile"
}

stop_one frontend 前端
stop_one backend 后端
stop_one imghost 图床

# 给刚收到信号的进程一点时间退干净，下面的端口检查才不会误报
sleep 1

# 还有谁在听，报出来（探测地址同 dev-up，前端在 ::1）。dev-up 起的时候端口被别的进程占着
# 它就不记 pid，那些不归这对脚本管
for service in "前端 ::1 $FRONTEND_PORT" "后端 127.0.0.1 $BACKEND_PORT" "图床 127.0.0.1 8090"; do
    read -r name probe port <<< "$service"
    if (echo > "/dev/tcp/$probe/$port") 2> /dev/null; then
        echo "注意：$name 的端口 $port 还有人监听，不是这对脚本记的进程，没动它。" >&2
    fi
done
