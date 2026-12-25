# 运维手册

## 启停

```bash
cd /opt/bugflow

# 构建（前端 + Go 单二进制）
make build

# 后台启动（自动检查 8090 端口、写 data/bugflow.pid、日志 logs/bugflow.log）
./scripts/start.sh

# 查看进程 / 端口 / 健康检查
./scripts/status.sh

# 停止（SIGTERM 优雅退出，等待后 SIGKILL）
./scripts/stop.sh
```

`scripts/start.sh` 使用 `setsid nohup` 脱离终端；重复执行会识别已有 PID。若 8090 被占用会拒绝启动并提示检查端口。也可以使用 `deploy/bugflow.service` 作为 systemd 单元（按实际环境修改 User、WorkingDirectory、配置路径后安装）。

## 日志与数据

| 路径 | 内容 |
|---|---|
| `logs/bugflow.log` | 服务日志（slog text），不记录密码、Cookie、凭据 |
| `data/bugflow.db` (+`-wal`/`-shm`) | SQLite 主库 |
| `data/bugflow.lock` | 单实例 flock 文件 |
| `data/.session_secret` | 自动生成的会话密钥（600） |
| `data/sessions/*.jsonl` | Pi/OMP 会话文件 |
| `data/runs/<runID>/events.jsonl` | 运行 stdout 原始 JSONL 事件流 |
| `data/runs/<runID>/stderr.log` | 运行 stderr |
| `<worktree_dir>/{slug}/` | Worker 隔离工作区（清理时移除） |
| `<evidence_dir>/{slug}/` | 验收材料（`qa/result.md`、`acceptance.md` 等；清理保留） |

日志轮转由外部工具处理；服务不内置轮转。

## 备份与恢复

- 推荐停服后整体备份 `data/`（DB、sessions、`.session_secret`）与启动配置。
- 运行中备份 SQLite 请使用 `sqlite3 data/bugflow.db ".backup '/backup/bugflow-$(date +%F).db'"` 或同时复制 `-wal/-shm`。
- 恢复：停服 → 替换数据库与 `data/sessions/` → 启动。会话密钥变化会使旧会话失效。

## 启动对账与异常恢复

1. **重启时仍显示运行中**：启动 reconcile 会把已死进程的 run 标记 `failed`，Worker 工单转为 `failed`（可重试或取消清理）；仍存活的旧进程标记 `orphan=1` 并保持槽位占用，资源页展示 PID/存活状态，可回收并触发清理。
2. **清理失败**：槽位保持 `cleaning` + 错误信息，工单 `cleanup_status=failed`；在资源页修复根因后重试清理。清理失败期间槽位不会再次分配。
3. **创建 worktree 失败**：早期拒绝且未生成资源时跳过破坏性清理，记录“无需回滚”；确有必要时执行回滚并复查。
4. **项目槽位被外部登记占用**：`legacy` 模式下资源页/API 会显示 `blocked` 与 `external_owner`（来自 `.worktrees/*/module.yaml`）；`container` 模式下槽位可复用，忽略项目登记占用。
5. **合并/推送失败**：工单进入 `failed`（阶段 `merge`），`merge_state` 保留每仓库进度（`merged`/`pushed`/SHA/错误），可按页面提示重试合并或派发 Worker 解决冲突。
6. **进程超时**：Runner 到点终止整个进程组并标记超时失败。
7. **禁止双开**：同 `data_dir` 第二个实例启动即失败（flock）。

## 安全运维

- 启动配置、管理员密码文件、Cookie 文件与部署凭据必须限制权限（推荐 600）且不要提交到版本库。
- 管理员密码轮换：登录后在「设置 → 账户与密码」设置自定义密码（SQLite 存 bcrypt 散列，立即生效并覆盖默认密码，无重启）；默认密码仍可用 `./bin/bugflow hash-password '<新密码>'` → 替换配置中的 `admin.password_hash` 或密码文件 → 重启。若忘记自定义密码，执行 `./bin/bugflow reset-password -config config.yaml` 清除自定义覆盖并吊销全部会话，回退使用启动配置默认密码。
- 禅道认证仅使用 Cookie：在平台设置中保存，写入数据目录下的 `zentao_cookie`（600），不回显、不写审计、不写日志；`GET /api/v1/settings` 仅返回 `zentao_cookie_configured`。
- 预览 URL 禁止 localhost/127.0.0.1；外部命令以 argv 执行、无 shell 拼接；派单 slug 强制 `^bug-[0-9]+-[a-z0-9-]+$` 且 ≤80 字符。
- 验收合并会写入主仓库并推送远端；未经人工确认不会执行。
- 危险操作需要 JSON `confirm=true`：恢复默认热配置、清理槽位、回收孤儿进程；清理绑定非终态工单的槽位需 `force=true`。

## 同步故障排查

- 查看「设置 → 禅道同步」最近同步状态与错误；`GET /api/v1/sync/runs` 有历史与 warnings。
- 常见原因：未配置/过期 Cookie → 在设置中更新 Cookie 并点击测试连接；网络/代理问题 → 客户端显式禁用代理，需能直连禅道地址。
- 单个 Bug 详情页解析失败不会中断整轮同步：保留列表字段并记录 warnings。
- 关闭自动同步：设置页关闭开关或调整间隔；手动「立即同步」仍可用。
- 禅道侧 Bug 关闭/转派：工单保留并标记 `zentao_gone`；仅在 `zentao_gone=true` 且无运行任务、无槽位占用、无未完成清理时可关闭/删除本地记录。

## 测试与健康检查

```bash
go test ./...
go vet ./...
(cd web && pnpm typecheck && pnpm build)
./scripts/pi-smoke.sh
curl -sS --noproxy '*' http://127.0.0.1:8090/api/health
```

## 升级步骤

```bash
cd /opt/bugflow
./scripts/stop.sh
git status
make build
./scripts/start.sh
./scripts/status.sh
```

数据库迁移会在启动时自动执行；请先备份数据目录。升级二进制前应等待运行中的 Worker 结束，或准备好到资源页回收孤儿进程。
