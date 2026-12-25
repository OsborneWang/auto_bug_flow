# 配置参考

BugFlow 有两类配置：**启动配置**（`config.yaml` + 环境变量，重启生效）与**热配置**（SQLite `settings` 表，前端保存即生效并写审计）。

## 1. 启动配置

文件路径：`-config <path>` 参数 → `BUGFLOW_CONFIG`；`scripts/start.sh` 默认使用仓库根目录 `config.yaml`。示例见 `config.example.yaml`。

| 字段 | 类型 | 默认 | 说明 |
|---|---|---|---|
| `server.listen` | string | `0.0.0.0:8090` | 监听地址 |
| `data_dir` | string | `./data` | 数据目录；SQLite、sessions、runs、锁文件、默认会话密钥 |
| `database_path` | string | `<data_dir>/bugflow.db` | 空则使用 data_dir 下默认路径 |
| `zentao_cred_file` | string | `~/.config/bugflow/zentao_cred` | 旧兼容字段（当前使用平台 Cookie 认证） |
| `pi_bin` | string | `pi` | Pi 默认可执行文件（Profile 可覆盖，需在 PATH 中或填绝对路径） |
| `omp_bin` | string | `omp` | OMP 默认可执行文件 |
| `admin.username` | string | `admin` | 管理员账号 |
| `admin.password_hash` | string | 空 | bcrypt 散列；与 `password_file` 二选一 |
| `admin.password_file` | string | 空 | 权限必须 600/400，首行明文密码 ≥8 位；启动时仅在内存生成 bcrypt |
| `session_secret` | string | 空 | 为空则自动生成并写入 `<data_dir>/.session_secret`（600） |
| `session_ttl_hours` | int | 168 | 会话过期小时数 |
| `log_level` | string | `info` | debug/info/warn/error |

`admin.password_hash` 与 `admin.password_file` 至少提供一个，否则启动失败。生成散列：

```bash
./bin/bugflow hash-password '至少8位密码'
```

Web 端可在「设置 → 账户与密码」设置自定义管理员密码：仅 bcrypt 散列存入 SQLite `admin_credentials` 表，立即生效且无需重启，并覆盖上述启动配置默认密码；修改后保留当前会话、吊销其他会话。忘记自定义密码时执行 `./bin/bugflow reset-password -config config.yaml` 清除自定义覆盖并回退默认密码。

### 环境变量覆盖

`BUGFLOW_CONFIG`、`BUGFLOW_LISTEN`、`BUGFLOW_DATA_DIR`、`BUGFLOW_DB_PATH`、`BUGFLOW_ZENTAO_CRED`、`BUGFLOW_PI_BIN`、`BUGFLOW_OMP_BIN`、`BUGFLOW_ADMIN_USER`、`BUGFLOW_ADMIN_PASSWORD_HASH`、`BUGFLOW_ADMIN_PASSWORD_FILE`、`BUGFLOW_SESSION_SECRET`、`BUGFLOW_LOG_LEVEL`。

`GET /api/v1/settings` 返回 `startup` 只读视图（不包含密码散列或密钥）；设置页标注「重启生效」。

## 2. 热配置（BusinessSettings）

存储于 `settings` 表，每次保存逐 key 写入 `settings_audit`，热加载后新任务立即使用新配置；已启动的 Run 使用冻结的 Profile 快照与租约。

### 禅道同步

| 字段 | 默认 | 说明 |
|---|---|---|
| `zentao_sync_enabled` | `true` | 后台定时同步开关 |
| `zentao_sync_interval_minutes` | `10` | 1–1440 |
| `zentao_product_id` | `1` | 正整数 |
| `zentao_assigned_to` | `demo` | 非空；当前账号在禅道中的指派账号 |
| `zentao_scheme` / `zentao_host` / `zentao_port` | `http` / `zentao.example.com` / `0` | 禅道地址拆分配置；`zentao_base_url` 由三者推导 |
| 禅道 Cookie | 通过设置页保存 | 写入 `<data_dir>/zentao_cookie`（600），不回显、不写审计、不写日志；设置 API 仅返回 `zentao_cookie_configured` |

### 槽位与并发

| 字段 | 默认 | 说明 |
|---|---|---|
| `runtime_mode` | `container` | `container` 或 `legacy` |
| `worker_max_concurrency` | `5` | 1–64，且不超过已启用执行槽位数 |
| `analyst_max_concurrency` | `2` | 1–10，不占 Worker 槽位 |
| `worker_timeout_minutes` / `analyst_timeout_minutes` | `120` / `20` | 1–1440 |
| `slots[]` | 1–5：8010/8011 … 8050/8051 | 1–32 个；槽位号 1–999；端口全局不重复 |
| `preview_slots[]` | P1 8060/8061、P2 8070/8071 | 1–16 个；槽位号 1–99 |
| `preview_max_concurrency` | `2` | 1–已启用预览槽位数 |

`container` 模式下执行槽位在工单进入 `awaiting_acceptance` 后释放；预览容器按需占用预览槽位。执行槽位/预览槽位端口全局唯一。`legacy` 模式保留旧行为（含项目 `.worktrees/*/module.yaml` 槽位登记检查）用于兼容历史脚本适配器。

### 容器运行配置

| 字段 | 默认 | 说明 |
|---|---|---|
| `container_image` | `bugflow/runtime:local` | 运行时镜像（`make runtime-image` 构建） |
| `container_internal_frontend_port` / `container_internal_backend_port` | `8000` / `8001` | 容器内部固定端口 |
| `container_jar_path` | `backend/target/app.jar` | 后端产物相对 worktree 路径 |
| `container_dist_path` | `frontend/dist` | 前端静态产物相对 worktree 路径 |
| `container_java_opts` | 内置 JVM 参数 | 传给容器内 Java 进程 |
| `container_memory_mb` | `768` | Docker 内存限制（128–16384 MB） |
| `container_db_host` / `container_db_port` / `container_db_user` / `container_db_password` | `host.docker.internal` / `3306` / `root` / 空 | 共享 MySQL 连接配置；请按实际宿主机环境填写 |
| `container_redis_host` / `container_redis_port` | `host.docker.internal` / `6379` | 共享 Redis 连接配置 |
| `redis_key_prefix_template` | `bugflow:ticket:{slug}:` | 每工单独立 Redis key 前缀 |
| `build_backend_command` | `mvn -DskipTests package` | Worker 在宿主机 worktree 执行的后端构建命令 argv |
| `build_frontend_command` | `pnpm build` | Worker 在宿主机 worktree 执行的前端构建命令 argv |

### 项目适配器

| 字段 | 默认 | 说明 |
|---|---|---|
| `project_root` | `/path/to/project` | 项目根目录（绝对路径）；需修改为实际项目路径 |
| `project_repos` | `[backend, frontend]` | 子仓库目录名；每个子仓库需为独立 git 仓库 |
| `worktree_dir_template` | `{root}/.worktrees/{slug}` | 隔离 worktree 目录模板（可指向项目外） |
| `evidence_dir_template` | `{root}/.workflow/changes/{slug}` | 验收材料目录模板（清理时保留） |
| `worktree_branch_prefix` | `feat/` | 分支 = 前缀 + slug |
| `base_branch` | `master` | 合并基线分支 |
| `remote_name` | `origin` | 推送远端名 |
| `database_name_template` | `bugflow_{slug_underscored}` | 每工单隔离数据库名模板 |
| `commit_message_template` | `fix：{bugID} {bugTitle}` | 必须包含 `{bugID}`；验收时校验变更仓库最新提交主题 |
| `preview_host` / `preview_interface` | 空 / 空 | 留空自动探测局域网 IPv4；禁止 localhost/127.0.0.1 |
| `worker_system_prompt` / `analyst_system_prompt` | 内置中文规则 | 追加到对应角色 Profile 系统提示后 |
| `browser_notification_default` | `false` | 通知偏好默认值 |

### 项目命令模板与内置通用适配器

`command_templates` 包含：`worktree_create`、`worktree_stop`、`db_delete`、`worktree_cleanup`、`cleanup_merged`、`branch_delete`，每个字段是 argv 字符串数组，绝不经过 shell。

**全部留空（默认）时启用平台内置通用适配器**：

- 创建：为 `project_repos` 中每个 git 仓库创建 worktree（分支基于 `base_branch`），通过 MySQL 客户端创建隔离库；若根仓库存在 `node_modules`，自动在 worktree 中建立符号链接；
- 清理：删除隔离库、移除 worktree、删除各仓库分支；
- 合并：`cleanup_merged` 为空时按通用流程（删除隔离库 → 移除 worktree → 删除分支）执行；
- 可选：为特殊项目配置自定义命令模板覆盖对应步骤，可用占位符：`{root}` `{slug}` `{slug_underscored}` `{slot}` `{ports}` `{preview_port}` `{backend_port}` `{db}` `{bug_id}` `{bugID}` `{bugTitle}`/`{bug_title}` `{branch}` `{worktree}` `{repo}` `{acceptedBy}` `{acceptedAt}` `{evidence}`。

清理后统一复查：端口无监听、worktree 不存在、分支不存在；全部通过才释放槽位，否则保持 `cleaning` 并记录错误。

## 3. Profile 配置

Profile 存于 `agent_profiles` 表并写 `profile_versions` 快照，在 Agent 管理页维护：

- `name`（唯一）、`role`（analyst|worker）、`runtime`（pi|omp）、`executable`（留空用启动配置默认）、`model`（`provider/model`）、`thinking`、`tools`（逗号分隔）、`system_prompt`、`append_prompt`、`extra_args`、`enabled`、`is_default`。
- 默认 Profile 不可停用/删除/改角色；被 run 引用不可删除。
- 保存版本 +1；每次 run 冻结完整 Profile 快照到 `runs.profile_snapshot`。
- `POST /profiles/{id}/validate` 校验可执行文件、版本与模型列表（Pi 支持 `--list-models`；OMP 仅做基础检查，运行后仍严格核验）。
