#!/usr/bin/env bash
# Show BugFlow process/port/health status.
set -uo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PIDFILE="$ROOT/data/bugflow.pid"
LISTEN="${BUGFLOW_LISTEN:-0.0.0.0:8090}"
PORT="${LISTEN##*:}"
if [ -f "$PIDFILE" ]; then
  PID="$(cat "$PIDFILE" 2>/dev/null || true)"
  if [ -n "${PID:-}" ] && kill -0 "$PID" 2>/dev/null; then
    echo "进程: 运行中 (PID $PID)"
  else
    echo "进程: 未运行 (PID 文件残留)"
  fi
else
  echo "进程: 未通过脚本启动"
fi
echo "端口:"
ss -ltnp "sport = :$PORT" 2>/dev/null || ss -ltn "sport = :$PORT" 2>/dev/null || true
echo "健康检查:"
curl -sS --noproxy '*' --max-time 3 "http://127.0.0.1:$PORT/api/health" || echo "（无响应）"
echo
