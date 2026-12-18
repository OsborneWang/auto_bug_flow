#!/usr/bin/env bash
# Stop the background BugFlow instance started by scripts/start.sh.
set -uo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PIDFILE="$ROOT/data/bugflow.pid"
if [ ! -f "$PIDFILE" ]; then
  echo "未找到 PID 文件 $PIDFILE（可能未通过脚本启动）"
  exit 0
fi
PID="$(cat "$PIDFILE" 2>/dev/null || true)"
if [ -z "${PID:-}" ] || ! kill -0 "$PID" 2>/dev/null; then
  echo "进程已不存在，清理 PID 文件"
  rm -f "$PIDFILE"
  exit 0
fi
kill -TERM "$PID" 2>/dev/null || true
for _ in $(seq 1 30); do
  if ! kill -0 "$PID" 2>/dev/null; then
    break
  fi
  sleep 0.3
done
if kill -0 "$PID" 2>/dev/null; then
  echo "优雅退出超时，发送 SIGKILL"
  kill -KILL "$PID" 2>/dev/null || true
fi
rm -f "$PIDFILE"
echo "BugFlow 已停止（PID $PID）"
