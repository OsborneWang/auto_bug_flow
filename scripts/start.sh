#!/usr/bin/env bash
# Start BugFlow in the background (single instance, PID file, log file).
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BIN="$ROOT/bin/bugflow"
CONF="${BUGFLOW_CONFIG:-$ROOT/config.yaml}"
PIDFILE="$ROOT/data/bugflow.pid"
LOGDIR="$ROOT/logs"
LOG="$LOGDIR/bugflow.log"
LISTEN="${BUGFLOW_LISTEN:-0.0.0.0:8090}"

if [ ! -x "$BIN" ]; then
  echo "错误: 未找到可执行文件 $BIN，请先运行 make build" >&2
  exit 1
fi
if [ ! -f "$CONF" ]; then
  echo "错误: 未找到配置文件 $CONF" >&2
  exit 1
fi
mkdir -p "$LOGDIR" "$ROOT/data"

if [ -f "$PIDFILE" ]; then
  OLD_PID="$(cat "$PIDFILE" 2>/dev/null || true)"
  if [ -n "${OLD_PID:-}" ] && kill -0 "$OLD_PID" 2>/dev/null; then
    echo "BugFlow 已在运行（PID $OLD_PID）"
    exit 0
  fi
  rm -f "$PIDFILE"
fi

PORT="${LISTEN##*:}"
if ss -ltn "sport = :$PORT" 2>/dev/null | grep -q LISTEN; then
  echo "错误: 端口 $PORT 已被占用，拒绝启动。请先检查: ss -ltnp 'sport = :$PORT'" >&2
  exit 1
fi

cd "$ROOT"
setsid nohup "$BIN" -config "$CONF" >>"$LOG" 2>&1 < /dev/null &
NEW_PID=$!
echo "$NEW_PID" > "$PIDFILE"
sleep 1
if ! kill -0 "$NEW_PID" 2>/dev/null; then
  echo "启动失败，最近日志：" >&2
  tail -n 30 "$LOG" >&2 || true
  rm -f "$PIDFILE"
  exit 1
fi
echo "BugFlow 已启动：PID $NEW_PID，监听 $LISTEN，日志 $LOG"
