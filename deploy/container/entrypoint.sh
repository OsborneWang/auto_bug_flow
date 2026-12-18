#!/bin/sh
set -e
FRONT_PORT="${BUGFLOW_FRONTEND_PORT:-8000}"
BACK_PORT="${BUGFLOW_BACKEND_PORT:-8001}"
JAR_PATH="${BUGFLOW_JAR_PATH:-/workspace/app.jar}"
DIST_PATH="${BUGFLOW_DIST_PATH:-/workspace/dist}"
/usr/local/bin/bugflow-webproxy -listen "0.0.0.0:${FRONT_PORT}" -dist "${DIST_PATH}" -backend "http://127.0.0.1:${BACK_PORT}" &
JDBC="jdbc:mysql://${BUGFLOW_DB_HOST}:${BUGFLOW_DB_PORT}/${BUGFLOW_DB_NAME}?useSSL=false&serverTimezone=Asia/Shanghai&allowPublicKeyRetrieval=true&nullCatalogMeansCurrent=true&rewriteBatchedStatements=true"
# shellcheck disable=SC2086
exec java ${BUGFLOW_JAVA_OPTS} -jar "${JAR_PATH}" \
  --server.port="${BACK_PORT}" \
  --logging.level.root=info \
  --spring.datasource.dynamic.datasource.master.url="${JDBC}" \
  --spring.datasource.dynamic.datasource.slave.url="${JDBC}" \
  --spring.datasource.dynamic.datasource.master.username="${BUGFLOW_DB_USER:-root}" \
  --spring.datasource.dynamic.datasource.master.password="${BUGFLOW_DB_PASSWORD:-}" \
  --spring.datasource.dynamic.datasource.slave.username="${BUGFLOW_DB_USER:-root}" \
  --spring.datasource.dynamic.datasource.slave.password="${BUGFLOW_DB_PASSWORD:-}" \
  --spring.data.redis.host="${BUGFLOW_REDIS_HOST:-127.0.0.1}" \
  --spring.data.redis.port="${BUGFLOW_REDIS_PORT:-6379}" \
  --spring.data.redis.password="${BUGFLOW_REDIS_PASSWORD:-}" \
  --spring.data.redis.database=0 \
  --yudao.redis.key-prefix="${BUGFLOW_REDIS_PREFIX:-bugflow:ticket:unknown}"
