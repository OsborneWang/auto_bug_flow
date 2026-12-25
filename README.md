# BugFlow —— 独立的禅道 Bug 工单与 Worker 管控面板

BugFlow 是一个前后端分离、单二进制部署的小服务：只读同步禅道中「指派给我」的 Bug，把评估、澄清讨论、计划版本、人工审批、Pi Worker 执行、实时输出、模型/思考等级强制核验、槽位租约、验收合并推送与资源清理收敛到一个中文控制台里。它**不再依赖 Orca 排班/派工**，也不向禅道写入任何内容。

- 后端：Go 1.21 + chi + SQLite（纯 Go `modernc.org/sqlite`，WAL + 外键）+ `log/slog`
- 前端：Vue 3 + Vite + TypeScript + Pinia + Vue Router + Naive UI（自定义主题、深浅色/跟随系统、响应式）
- 部署：单个 Go 二进制内嵌 `web/dist`，提供 REST API `/api/v1/*`、SSE `/api/v1/events` 与前端页面
- 运行时：Pi（主）/ OMP（可配置适配器），每次运行后从真实 JSONL 事件与会话文件**失败关闭（fail closed）**核验模型与思考等级

> 安全边界：真实服务默认只读同步禅道；不点击「批准派单 / 验收通过」就不会启动 Worker、不会合并推送 目标项目、不会触碰主库或现有端口。开发测试使用临时沙箱 fixture 与高位临时端口。

---

## 目录

1. [功能总览](#功能总览)
2. [架构图](#架构图)
3. [快速开始](#快速开始)
4. [配置参考](#配置参考)
5. [部署与运维](#部署与运维)
6. [目录结构](#目录结构)
7. [状态机与工作流](#状态机与工作流)
8. [Agent / Runtime 与模型核验](#agent--runtime-与模型核验)
9. [资源租约与项目命令适配](#资源租约与项目命令适配)
10. [API 摘要](#api-摘要)
11. [测试与验证证据](#测试与验证证据)
12. [常见问题与安全说明](#常见问题与安全说明)
13. [已知限制与后续扩展](#已知限制与后续扩展)

更多文档：[架构细节](docs/architecture.md) · [配置参考](docs/configuration.md) · [运维手册](docs/operations.md) · [API 详情](docs/api.md) · [验证记录](docs/verification.md) · [容器化工作流设计记录](docs/container-workflow-design.md)

---

## 功能总览

- **认证与安全**：管理员 bcrypt 密码散列 / 600 权限密码文件；支持在「设置 → 账户与密码」设置自定义管理员密码（SQLite 仅存 bcrypt 散列，立即生效并覆盖启动配置默认密码，其他会话自动失效）；服务端可吊销会话表；HttpOnly + SameSite=Lax Cookie；登录失败指数退避限速；所有 `/api/*` 除 `/api/health` 与 `/api/v1/auth/login` 外全部认证；写操作强制 JSON；统一 `{error:{code,message}}`；操作审计日志；日志不打印密码/Cookie/凭据。
- **禅道只读同步**：禁用系统代理的 HTTP 客户端 + Cookie Jar；`md5(md5(pw)+verifyRand)` 表单登录；会话过期自动重登一次；解析服务端渲染 `<tr data-id>` 列表与分页；详情页提取重现步骤/期望/流转历史为 Markdown，保留原始文本快照与内容 hash；幂等 upsert；检测标题/状态/优先级/严重度/指派人/描述变化并写时间线事件；禅道侧关闭或转派/不再指派时保留工单并醒目标记，允许人工删除这类本地 gone 工单（需无运行任务与槽位资源；仅删本地数据不改禅道）；记录 `sync_runs` 与同步告警，失败通知。
- **工单状态机**：11 状态服务端强制合法迁移（非法返回 409）；清晰直派、需要澄清、分析师只读讨论（持久 Pi 会话，每 ticket 一个，独立并发上限）、计划草稿版本化/编辑/冻结审批、FIFO 调度、Worker 实时流与工具动作、`needs_input` 人工回复续跑、待验收预览/提交/证据、退回修改同会话修复、验收合并推送、取消/重试/终止进程组。
- **Agent / Runtime 管理**：Profile 列表与编辑、新建、复制、停用、设为默认、删除保护（默认/被运行引用不可删）；保存即版本 +1 并写历史快照；每次 run 冻结 profile 快照；提供「校验模型/环境」；预置分析师（Pi）、Worker（Pi）、OMP（Worker）。
- **Pi 调用与强制核验**：`pi --mode json --session-id ... --session-dir <data>/sessions --model ... --thinking max ...` 一次性运行；禁用扩展/技能/提示模板/上下文/MCP 以保证确定性；解析 JSONL 增量文本、工具动作、退出码与最终报告；从实际事件 + 会话 JSONL 核验模型、思考等级与无回退，任一项无法确认或不符直接失败（不得进入待验收）。
- **资源租约**：默认 5 槽位端口对 `8010/8011 … 8050/8051`；分配前真实监听检查；SQLite 原子抢占；槽位状态 `free/leased/cleaning/blocked`；Worktree/分支/专属库/预览 URL（局域网 IP，禁止 localhost）；清理命令执行后复查端口释放、worktree 移除、分支删除才释放槽位；清理失败进入 `cleaning` 并保留错误，可重试；启动对账 + 周期巡检 + 孤儿进程可见与回收。
- **通知中心**：持久化 `notifications` 表 + SSE 实时推送 + 浏览器桌面通知（可选授权）；顶部铃铛未读计数、列表、全部已读；侧边栏各状态数量徽标。
- **配置热加载**：业务配置存 SQLite，保存即热生效（同步间隔、槽位、并发、模板、提示词、预览网络等），每次修改写设置审计；启动配置（config.yaml / 环境变量）只读展示并标注「重启生效」；支持恢复默认（危险确认）。
- **图片输入**：讨论/待补充回复/澄清/退回修改/备注/分析师指示输入框支持粘贴、拖拽或选择图片（PNG/JPEG/GIF/WebP，单张 ≤10MB，每条消息最多 6 张）；图片随消息缩略图展示，作为多模态附件传入 Pi Runtime（`@file`），并在讨论记录提示中给出本地路径供只读工具复核。
- **平台化与 AI 助手**：项目适配器配置（预留多项目 `project_id`/projects 表）、执行/预览槽位与并发均在平台配置；新增「AI 助手」页面支持只读扫描项目生成项目适配配置草稿（人工确认应用）及工单故障诊断对话；新增「历史任务」页面查看并恢复已关闭工单；禅道连接地址拆分为协议/主机/端口并改为 Cookie 认证安全存储（不再使用账号密码）。
- **前端体验**：登录页、看板/列表切换与多维筛选、工单详情（Markdown 描述/讨论线程/实时日志/计划版本/验收区/活动时间线）、资源管理、Agent 管理、设置、通知中心；深浅色/跟随系统、响应式、加载骨架、空态、错误重试、确认弹窗与 Toast。

---

## 架构图

```mermaid
flowchart LR
  subgraph Browser["浏览器（Vue 3 + Naive UI）"]
    UI["看板 / 详情 / 资源 / Agent / 设置 / 通知"]
    SSEc["EventSource /api/v1/events"]
  end

  subgraph Go["单个 Go 二进制（内嵌 web/dist）"]
    API["chi REST API + 静态资源"]
    AUTH["auth：bcrypt + 会话表 + 登录限速"]
    BUS["events：进程内发布订阅"]
    TICKET["ticket：状态机 / 计划 / 消息"]
    SYNC["syncer：定时/手动只读同步"]
    ZT["zentao：无代理 HTTP + 解析"]
    RUN["runner：调度 / 进程组 / JSONL 解析 / 合并推送"]
    LEASE["lease：槽位事务抢占 / 清理复查 / 对账"]
    AGENT["agent：Profile / Pi·OMP 适配 / 严格核验"]
    GITOPS["gitops：模板命令 / git 合并推送 / 清理"]
    NOTIFY["notify：持久化通知"]
  end

  subgraph Data["本地数据与外部系统"]
    DB[("SQLite（WAL）\n/data/bugflow.db")]
    FS[("data/sessions · data/runs\nworktree · .workflow/changes")]
    ZENTAO["禅道（只读：登录/列表/详情）"]
    PI["Pi CLI（--mode json）\n/OMP CLI"]
    GIT["项目主工作区 + origin"]
  end

  UI --> API
  SSEc <--> BUS
  API --> AUTH
  API --> TICKET
  API --> RUN
  API --> LEASE
  API --> AGENT
  API --> SYNC
  API --> DB
  TICKET --> DB
  TICKET --> NOTIFY
  NOTIFY --> BUS
  SYNC --> ZENTAO
  SYNC --> TICKET
  SYNC --> DB
  RUN --> AGENT
  RUN --> LEASE
  RUN --> GITOPS
  RUN --> PI
  RUN --> FS
  LEASE --> GITOPS
  LEASE --> GIT
  GITOPS --> GIT
  RUN --> DB
  LEASE --> DB
```

请求与事件流：

1. 浏览器登录后建立 SSE 连接；所有写操作走 JSON REST，返回最新工单状态。
2. 后台同步循环（或手动触发）只读抓取禅道，写入 tickets / ticket_events / notifications / sync_runs，并通过 `ticket.updated`、`notification`、`sync.status` 推送。
3. 工单进入 `queued` 后，调度器按 FIFO 在并发上限与空闲槽位内抢占租约、准备 worktree，然后以独立进程组启动 Pi Worker；stdout 的 JSONL 逐行解析，通过 `run.output` 实时推送。
4. 进程结束后，先做模型/思考等级严格核验，再解析 `bugflow-result` 结果块决定进入待验收 / 待补充 / 失败。
5. 人工验收触发合并校验 → 子仓库合并/推送 → `merged` → 自动清理并复查 → 释放槽位。

---

## 快速开始

环境要求：Go ≥ 1.21、Node.js ≥ 20、pnpm、Docker（容器模式）、Pi CLI（默认从 `PATH` 查找 `pi`，可在 Profile 覆盖）。前端构建产物会内嵌进二进制。

```bash
cd /opt/bugflow

# 1) 安装依赖并构建前端 + 二进制（Makefile 已把 /usr/local/go/bin 加入 PATH）
make build

# 2) 准备启动配置（查看完整示例）
cp config.example.yaml config.yaml
chmod 600 config.yaml
# 生成 bcrypt 密码散列，填入 config.yaml 的 admin.password_hash
./bin/bugflow hash-password '你的强密码'

# 3) 启动（后台常驻，带 PID 文件/日志/端口检查）
#    禅道同步在平台设置页配置 Cookie（保存到 data/zentao_cookie，权限 600）
./scripts/start.sh
./scripts/status.sh
# 打开 http://<局域网IP>:8090  （默认 0.0.0.0:8090）

# 5) 停止
./scripts/stop.sh
```

也可以前台运行：`./bin/bugflow -config config.yaml`。开发前端热更新：`cd web && pnpm dev`（Vite 代理 `/api` 到 `127.0.0.1:8090`）。

本地运行路径：

- 访问地址：`http://127.0.0.1:8090`（局域网使用 `http://<本机局域网IP>:8090`）
- 管理员账号与默认密码：由启动配置 `admin` 决定；登录后可在「设置 → 账户与密码」或右上角用户菜单「修改密码」设置自定义密码（立即生效，覆盖默认密码）
- 进程/日志：`data/bugflow.pid`、`logs/bugflow.log`
- 启动配置：`config.yaml`（权限 600，仅放密码散列或密码文件路径）

---

## 配置参考

BugFlow 刻意区分两类配置：

### 1. 启动配置（`config.yaml` + 环境变量，仅启动加载，修改后需重启）

前端「设置 → 启动配置与审计」只读展示并标注「重启生效」。

| 配置项 | 默认值 | 说明 |
|---|---|---|
| `server.listen` | `0.0.0.0:8090` | HTTP 监听地址（REST + SSE + 前端） |
| `data_dir` | `./data` | SQLite、会话 JSONL、运行日志、单实例锁、默认会话密钥 |
| `database_path` | `<data_dir>/bugflow.db` | SQLite 路径（WAL、外键开启） |
| `zentao_cred_file` | `~/.config/bugflow/zentao_cred` | 旧兼容字段（当前使用平台 Cookie 认证） |
| `pi_bin` | `pi` | Pi 默认可执行文件（Profile 可覆盖） |
| `omp_bin` | `omp` | OMP 默认可执行文件 |
| `admin.username` | `admin` | 管理员账号 |
| `admin.password_hash` | — | 默认管理员 bcrypt 散列（用 `bugflow hash-password` 生成），与 `password_file` 二选一；Web 端设置的自定义密码优先于该默认值 |
| `admin.password_file` | — | 600 权限文件，第 1 行为初始明文密码（至少 8 位），服务启动时在内存中生成 bcrypt |
| `session_secret` | 自动生成并持久化到 `<data_dir>/.session_secret` | ≥32 字符；用于会话令牌哈希（更换会使现有会话失效） |
| `session_ttl_hours` | `168` | 会话有效期 |
| `log_level` | `info` | `debug/info/warn/error` |

环境变量覆盖：`BUGFLOW_CONFIG`、`BUGFLOW_LISTEN`、`BUGFLOW_DATA_DIR`、`BUGFLOW_DB_PATH`、`BUGFLOW_ZENTAO_CRED`、`BUGFLOW_PI_BIN`、`BUGFLOW_OMP_BIN`、`BUGFLOW_ADMIN_USER`、`BUGFLOW_ADMIN_PASSWORD_HASH`、`BUGFLOW_ADMIN_PASSWORD_FILE`、`BUGFLOW_SESSION_SECRET`、`BUGFLOW_LOG_LEVEL`。

### 2. 热配置（SQLite `settings` 表，前端可改，保存即生效）

每次保存逐 key 写入 `settings_audit`（旧值/新值/操作人/动作/时间）。新任务立即使用新配置；已启动的 Run 使用其冻结的 Profile 快照与租约。详细字段参见 [docs/configuration.md](docs/configuration.md)。

| 分组 | 关键字段（默认值） |
|---|---|
| 禅道同步 | `zentao_sync_enabled=true`、`zentao_sync_interval_minutes=10`、`zentao_product_id=1`、`zentao_assigned_to=demo`、`zentao_scheme=http`、`zentao_host=zentao.example.com`、`zentao_port=0`；Cookie 在设置页配置 |
| Worker / 槽位 | `runtime_mode=container`、`worker_max_concurrency=5`（1–64）、`analyst_max_concurrency=2`、`worker_timeout_minutes=120`、`analyst_timeout_minutes=20`、`slots` 默认 5 个：1→8010/8011 … 5→8050/8051、`preview_slots` 默认 P1 8060/8061、P2 8070/8071（均可调） |
| 容器运行时 | `container_image=bugflow/runtime:local`、`container_jar_path=backend/target/app.jar`、`container_dist_path=frontend/dist`、`container_db_host=host.docker.internal`、`container_db_port=3306`、`container_redis_host=host.docker.internal`、`container_redis_port=6379`、`redis_key_prefix_template=bugflow:ticket:{slug}:`、构建命令默认 `mvn -DskipTests package` / `pnpm build` |
| 项目适配器 | `project_root=/path/to/project`（请改为实际路径）、`project_repos=[backend,frontend]`、`worktree_dir_template={root}/.worktrees/{slug}`、`evidence_dir_template={root}/.workflow/changes/{slug}`、`worktree_branch_prefix=feat/`、`base_branch=master`、`remote_name=origin`、`database_name_template=bugflow_{slug_underscored}` |
| 提交模板 | `commit_message_template=fix：{bugID} {bugTitle}`（必须包含 `{bugID}`） |
| 命令模板 | `command_templates.worktree_create / worktree_stop / db_delete / worktree_cleanup / cleanup_merged / branch_delete`；全部留空时使用内置通用适配器（git worktree + 隔离数据库 + 分支清理） |
| 预览网络 | `preview_host=""`（留空自动探测局域网 IPv4，禁止 localhost/127.0.0.1）、`preview_interface=""` |
| 提示词 / 通知 | `worker_system_prompt`、`analyst_system_prompt`、`browser_notification_default=false` |

校验约束（服务端 400 返回 `validation_error`）：并发上限 1–64 且不超过启用槽位数；执行槽位 1–32、预览槽位 1–16、端口 1024–65535 且全局不重复；同步间隔 1–1440；项目根目录必须为绝对路径；预览主机禁止回环；提交模板必须含 `{bugID}`；正在租用/清理中的槽位不能移除或改端口（409）。

---

## 部署与运维

- **单实例锁**：启动时对 `<data_dir>/bugflow.lock` 加 `flock` 非阻塞排他锁，同库双开直接拒绝启动。
- **构建**：`make build`（构建前端 → 嵌入二进制 → `bin/bugflow`）；`make deps`、`make test`、`make vet`、`make test-web`、`make pi-smoke`、`make clean`。
- **启停脚本**：`scripts/start.sh`（检查端口占用 → `setsid nohup` 启动 → 写 PID 文件）、`scripts/stop.sh`（SIGTERM 优雅退出，超时 SIGKILL）、`scripts/status.sh`（进程/端口/健康检查）。
- **systemd 示例**：`deploy/bugflow.service`（修改 User/路径后安装到 `/etc/systemd/system/` 或用户单元）。
- **日志**：`logs/bugflow.log`；运行日志在 `data/runs/<runID>/events.jsonl`（原始 JSONL）与 `stderr.log`；会话文件在 `data/sessions/`。
- **备份**：停服后备份 `data/`（至少 `bugflow.db`、`data/sessions/`、`.session_secret`）；WAL 模式下在线拷贝需同时包含 `-wal/-shm` 或使用 `sqlite3 .backup`。
- **启动对账**：服务启动时对 `starting/running/queued` run 做 reconcile：进程已死标记失败/中断（worker 置 failed 可重试，analyst 保留状态并记事件可重试）；进程仍存活标记 `orphan=1` 并在资源页可见，槽位不会重复分配；终态但未清理的槽位自动重新触发清理。
- **周期巡检**：每 15 秒刷新槽位端口健康（占用则 `blocked` 并标注）；每 5 秒检查孤儿进程存活；每 10 秒刷新运行/槽位心跳；每小时清理过期会话。
- **凭据轮换**：禅道 Cookie 在设置页更新并测试连接；管理员密码修改 `config.yaml` 的 `admin.password_hash` 并重启（旧会话仍在有效期内，可退出登录或撤销会话）。

详见 [docs/operations.md](docs/operations.md)。

---

## 目录结构

```text
<repo-root>
├── cmd/bugflow/             # 入口：config 加载、单实例锁、组件装配、优雅退出
├── internal/
│   ├── config/              # 启动配置（YAML + env + bcrypt + 密码文件）
│   ├── settings/            # 热配置模型、默认值、校验、审计、热更新
│   ├── store/               # SQLite 访问层（模型、迁移、tickets/runs/slots/profiles…）
│   ├── auth/                # 登录、bcrypt、会话 Cookie、限速
│   ├── zentao/              # 无代理 HTTP 客户端、登录、列表/详情解析、fixtures
│   ├── syncer/              # 定时/手动只读同步与幂等 upsert
│   ├── ticket/              # 状态机、计划版本、消息、事件、通知触发
│   ├── agent/               # Profile 管理/版本、Pi/OMP 适配、结果块解析、严格核验
│   ├── runner/              # FIFO 调度、进程组、JSONL 流、验收合并推送、取消/重试
│   ├── lease/               # 槽位抢占、工作区准备/清理复查、孤儿回收、对账
│   ├── gitops/              # 模板展开、端口/局域网 IP、git 提交校验/合并推送/清理
│   ├── events/              # 进程内发布订阅（SSE）
│   ├── notify/              # 通知持久化 + SSE
│   ├── assistant/           # AI 助手（只读项目接入配置与工单故障诊断）
│   ├── container/           # 执行/预览容器生命周期
│   └── api/                 # chi 路由、认证/JSON 中间件、所有 REST/SSE 处理器
├── migrations/              # 内嵌 SQL 迁移（0001_init.sql）
├── web/                     # Vue 3 + Vite + TS 前端（源码 + 构建产物 dist + 内嵌）
├── docs/                    # 架构、配置、运维、API、验证记录
├── deploy/                  # systemd 单元示例与容器镜像定义
├── scripts/                 # start.sh / stop.sh / status.sh / pi-smoke.sh
├── config.example.yaml      # 启动配置示例
├── Makefile
├── README.md
└── data/                    # 运行数据（gitignore）：SQLite、sessions、runs、锁文件
```

---

## 状态机与工作流

```mermaid
stateDiagram-v2
  [*] --> pending_triage: 禅道同步新 Bug
  pending_triage --> needs_clarification: 人工标记需要澄清（可触发分析师）
  pending_triage --> queued: 确认清晰并批准派单
  needs_clarification --> plan_review: 保存计划草稿 / 分析师产出计划
  needs_clarification --> queued: 确认清晰并派单
  plan_review --> queued: 批准计划（冻结版本/批准人/时间）
  plan_review --> needs_clarification: 退回继续讨论
  queued --> running: 调度器分配槽位并启动 Worker
  queued --> failed: 工作区准备失败（已回滚释放槽位）
  running --> needs_input: Worker 结果块 status=needs_input
  running --> awaiting_acceptance: 正常退出 + 模型核验通过（含结果块解析失败）
  running --> failed: 退出码/超时/模型核验失败/终止/报告 failed
  needs_input --> running: 人工在讨论线程回复，自动续跑同会话
  awaiting_acceptance --> merging: 验收通过（记录验收人/时间）
  awaiting_acceptance --> running: 退回修改（同会话/worktree/租约）
  merging --> merged: 提交校验通过 + 合并/推送成功
  merging --> failed: 冲突/校验失败/推送失败（保留可重试状态）
  failed --> queued: 重试 Worker（可复用既有租约）
  failed --> merging: 重试合并（已推送仓库跳过）
  pending_triage --> cancelled: 取消
  needs_clarification --> cancelled: 取消
  plan_review --> cancelled: 取消
  queued --> cancelled: 取消
  running --> cancelled: 取消（终止进程组）
  needs_input --> cancelled: 取消
  awaiting_acceptance --> cancelled: 取消
  merging --> cancelled: 取消
  failed --> cancelled: 取消
  merged --> [*]
  cancelled --> [*]
```

关键行为：

- **清晰直派**：`pending_triage → queued`，可附备注（写入讨论线程为备注消息）。
- **澄清 + 计划**：`pending_triage → needs_clarification` 可立即触发只读分析师；每张 ticket 持久一个分析师 Pi 会话（`analyst_session_id`），通过 `--session-id` 续用上下文；分析 run 有独立并发上限（默认 2）与超时，不占 Worker 槽位；失败/超时在工单显示并可重试。分析师输出中的 ```` ```bugflow-plan ```` 代码块或「交给分析师更新计划」会自动保存为新的草稿版本；也支持人工新建/编辑草稿。`plan_review` 批准时冻结版本并记录批准人与时间，版本成为 Worker prompt 的不可变输入。
- **Worker 执行**：`queued` FIFO 调度，原子抢占槽位并准备 worktree/分支/专属库；运行期间 SSE 实时显示文本增量、工具动作（工具名、读写文件/执行命令摘要、退出状态）与错误；可「终止 Worker」（杀整个进程组，进入 `failed`，可重试或取消）。
- **需要输入**：Worker 结果块 `status=needs_input`（或宽松解析到问题）→ `needs_input`；人工在讨论线程回复 → 自动 `running`，复用同会话、同 worktree、同租约，并保留预览。
- **待验收**：Worker 正常退出且模型核验通过 → `awaiting_acceptance`；即使 `bugflow-result` 结果块解析失败也进入待验收，但保留原始最终报告、解析错误标记，由人工判断（校验失败必须 `failed`）。验收区显示局域网预览链接、端口实测、worktree/分支/DB/slug、提交列表与 diffstat、测试证据、完整会话文件入口。
- **退回修改**：填写意见 → 写入讨论线程（`feedback`）→ `running` 同环境继续修复。
- **验收合并**：`awaiting_acceptance → merging`：校验各子仓库 worktree 干净、分支为期望分支；待真正合并的分支相对基线存在提交且最新提交主题符合提交信息模板；主仓库干净且在基线分支。合并/推送前先 `git fetch origin <base>`，把本地基线快进或安全整合到远端最新状态（分叉冲突会 `merge --abort` 并明确失败）；逐仓库 `git merge --no-ff`（冲突自动 `git merge --abort` 并失败）→ `git push origin <base>`；每仓库记录合并前后 SHA、推送结果、是否已跳过；已推送仓库重试跳过，已合并未推送仓库重试只补推送并刷新 AfterSHA；失败进入 `failed` 保留 `merge_state` 可重试；全部成功 → `merged` 并自动触发清理（保留 `.workflow/changes/<slug>` 验收材料）。
- **取消**：任意非终态可取消；终止活跃/孤儿进程组，标记排队 run 终止，清理 worktree/分支/隔离库/预览并复查端口后释放槽位 → `cancelled`。
- **重试**：`failed` 可按失败阶段自动或显式重试 Worker / 合并；合并失败若为内容冲突，`auto`/页面主按钮会派发 Worker 在隔离 worktree 中 rebase 基线并解决冲突，修复后重新验收；已手工解决冲突可直接「重试合并推送」。工作区/槽位不存在时重新分配。
- **活动时间线**：同步、内容变化、禅道标记、状态迁移、审批、计划版本、run 开始/结束、校验、合并、清理、人工操作等全部写入 `ticket_events`。

---

## Agent / Runtime 与模型核验

### Profile 管理

预置 3 个 Profile（首次启动写入并带版本历史 v1）：

| 名称 | 角色 | Runtime | 模型 | 思考 | 工具 |
|---|---|---|---|---|---|
| 分析师（Pi） | analyst（默认） | pi | `openai/gpt-4.1-mini` | `max` | `read,grep,find,ls` |
| Worker（Pi） | worker（默认） | pi | `openai/gpt-4.1-mini` | `max` | `read,bash,edit,write,grep,find,ls` |
| OMP（Worker） | worker | omp | `openai/gpt-4.1-mini` | `max` | `read,bash,edit,write,grep,find,ls` |

- 字段：名称、角色、runtime、可执行文件路径（留空用启动配置默认）、模型 ID（`provider/model`）、思考等级、工具白名单、系统提示（`--system-prompt`）、追加提示（`--append-system-prompt`）、额外启动参数（每行一个 argv）、是否启用、是否默认。
- 保存即 `current_version + 1` 并写入 `profile_versions` 快照；每次 run 把完整 Profile 快照写入 `runs.profile_snapshot`。
- 默认 Profile 不可停用/删除；被运行记录引用的 Profile 不可删除（可停用）；`POST /profiles/{id}/validate` 检查可执行文件、`--version`、`--list-models` 模型是否存在（OMP 无稳定 `--list-models` 接口，只做二进制与思考等级检查，运行后仍严格核验）。
- 运行时可用性实时探测（本机 Pi `1.9.0` 可用，OMP `omp/19.4.6` 可用）；不可用的 Profile 不可派发（派发前检查并清晰失败）。

### Pi 调用方式（确定性 + 可核验）

```text
<pi_bin> --mode json
  --session-id bf-t<id>-w-<rand>  --session-dir <data_dir>/sessions
  --model 'openai/gpt-4.1-mini' --thinking max
  --tools read,bash,edit,write,grep,find,ls
  --system-prompt <Profile 系统提示 + 设置中的全局角色提示>
  --append-system-prompt <Profile 追加提示>
  --no-extensions --no-skills --no-prompt-templates --no-context-files --no-mcp
  [Profile extra_args...]
  -- <本轮 prompt>
```

- 显式传 `--model` 与 `--thinking`，不依赖默认模型；`--thinking max` 对应 Orca 的 `--effort max`。
- 会话文件落在 `<data_dir>/sessions/`（`--session-dir`），不污染用户主目录会话目录；Pi 的鉴权仍读取 `~/.pi/agent`（auth.json/models）。
- 分析 run 以项目根目录为 cwd（只读工具）；Worker run 以隔离 worktree 为 cwd。
- 额外环境变量（结构化上下文，供运行/测试使用）：`BUGFLOW_RUN_ROLE`、`BUGFLOW_RUN_KIND`、`BUGFLOW_TICKET_ID`、`BUGFLOW_BUG_ID`、`BUGFLOW_BUG_TITLE`、`BUGFLOW_PROJECT_ROOT`、`BUGFLOW_SLUG`、`BUGFLOW_BRANCH`、`BUGFLOW_WORKTREE`、`BUGFLOW_DB`、`BUGFLOW_SLOT`、`BUGFLOW_PREVIEW_PORT`、`BUGFLOW_BACKEND_PORT`、`BUGFLOW_LAN_IP`、`BUGFLOW_PREVIEW_URL`、`BUGFLOW_COMMIT_MSG`、`BUGFLOW_EVIDENCE_DIR`。
- 进程以独立进程组（`Setpgid`）运行；stdout JSONL 与 stderr 落盘 `data/runs/<id>/`；超时定时器杀整个进程组；取消/终止同样杀进程组。

### 启动后强制核验（fail closed）

每次运行结束后，结合本次 stdout 事件流与 `data/sessions/*<session-id>*.jsonl` 会话文件核验，并把结果写入 `runs.verification`（UI 可见）：

1. **无模型回退**：事件/字段中出现 `resolvedModelIsFallback=true`（或等价字段）或 stderr 出现 `Could not restore model` / `model fallback` / `falling back` 等回退告警 → 失败（“模型回退”）。
2. **实际模型一致**：本次运行所有 assistant 消息的 `provider` 与 `model` 必须精确匹配 Profile 的 `provider/model`；同时会话文件最新 `model_change` 与最后一条 assistant 消息也必须一致；不一致或缺失 → 失败。
3. **思考等级一致**：本次运行所有 assistant 消息的 `thinkingLevel` 必须等于期望等级（默认 `max`）；同时会话文件最新 `thinking_level_change` 必须一致；缺失或不同 → 失败（“无法确认思考等级”）。
4. **会话落盘**：会话文件存在非空、header id 与运行 session id 一致，且包含 assistant 消息；否则失败。
5. **异常响应**：assistant `stopReason=error/aborted`、运行退出码非 0、超时、模型响应错误 → 失败。

核验结果结构包含 `ok`、期望/实际 provider/model/thinking、`resolved_model_is_fallback`、全部检查项 `checks`、错误说明与说明备注。任何一项失败 Worker 直接进入 `failed`（阶段 `validation`），**不得进入待验收**，也不会开始预览验收。

> **关于 Pi 1.9.0 的等价字段**：实际探明 Pi 1.9.0 的 JSON 事件与会话 JSONL 中**不存在** `resolvedModelIsFallback` 字段；回退行为表现为启动诊断告警 `Warning: Could not restore model ... Using ...`（stderr），而会话 `model_change` / assistant 的 `model`、`provider`、`thinkingLevel` 字段完整可得。BugFlow 的等价确认逻辑为：无回退告警 + `model_change` 与 assistant 的 provider/model 精确匹配期望 + 无 `resolvedModelIsFallback=true` → `resolved_model_is_fallback=false` 且 `fallback_confirmed=true`；若未来版本暴露该字段且为 true 同样直接失败。

### Worker 最终结果协议

Worker 提示词末尾要求最后一块为固定代码块：

````text
```bugflow-result
{"status":"ready_for_acceptance|needs_input|failed","summary":"...","preview_url":"http://<LAN-IP>:<port>","ports":[8020,8021],"db_name":"...","tests":["..."],"questions":["..."]}
```
````

解析器取最后一个 `bugflow-result` 代码块；容错回退搜索最后一个包含 `status`/`summary` 的 JSON 对象；校验 status 枚举与 summary 非空。解析失败不崩溃：保留最终原文，记录 `result_parse_error`，在模型核验通过且退出码为 0 时仍进入 `awaiting_acceptance`，由人工阅读原文判断；预览链接若为 localhost/回环会被拒绝并回退为槽位预览地址。

### Pi 冒烟测试

可选运行 `BUGFLOW_REAL_PI_SMOKE=1 go test ./internal/agent -run TestRealPiSmoke -v`（或 `./scripts/pi-smoke.sh`）验证本机 Pi CLI 的 JSONL、模型、思考等级与会话文件解析。

---

## 资源租约与项目命令适配

### 槽位与租约

- 槽位定义在热配置中（默认 1–5），每个槽位含预览端口与后端端口；全项目上限 5，`worker_max_concurrency` 可配置更小但不能超过启用槽位数。
- 分配流程（`lease.AllocateAndPrepare`）：在串行化锁内刷新端口健康与项目槽位登记 → 找启用、空闲、未被项目登记且两个端口真实可监听的槽位 → `UPDATE ... WHERE status='free'` 原子抢占 → 生成唯一 slug（`bug-<bugID>-<名称>`，名称取标题中的小写 ascii 字母/数字并折叠连字符、最长 24 字符，无可用 ascii 时回退 `fix`，冲突追加 `-2`/`-3` 或短随机后缀；整体必须匹配 `^bug-[0-9]+-[a-z0-9-]+$` 且 ≤80 字符，与 示例项目 `slug-cleanup.sh` 作用域一致）→ 渲染 worktree/db（默认 `bugflow_<slug_下划线>`）/分支（`feat/<slug>`）/预览 URL → 执行工作区创建命令 → 校验实际 `.worktrees/<slug>/module.yaml` 的 `slot/ports/database` 与租约一致（未生成或适配器不支持时容错）→ 失败则回滚已创建资源、清空租约、释放槽位并转 `failed`（阶段 `worktree`）；无空闲且未被登记的槽位时返回 `ErrNoCapacity`，工单保持 `queued` 等待调度器在容量恢复后自动派发。
- **项目槽位登记对齐**：启动对账、周期巡检、资源页刷新与分配路径都会只读扫描 `{project_root}/.worktrees/*/module.yaml` 的顶层 `slug:`/`slot:`；已登记槽位（例如外部 worktree 登记了 slot 1）即使服务 inactive/端口未监听也标为 `blocked`，错误写明 `项目槽位已被 <slug> 占用`，接口/UI 同时返回 `external_owner`、`external_module_file`、`project_registered` 等字段；端口被外部监听时原因合并展示。缺失或损坏的登记文件容错忽略并记日志；外部资源清理后下一次健康刷新自动恢复 `free`。当前工单自己持有租约的 slug 不会被自己的 `.worktrees/<slug>/module.yaml` 反标 `blocked`，重试/退回修改继续复用原槽位。
- **创建失败的准确回滚**：创建脚本在早期拒绝且未生成 worktree/`module.yaml` 时，不执行 `db_delete`/破坏性清理，租约历史记录“无需回滚（未创建任何资源）”，仍释放槽位、清空工单临时租约字段并如实写入工单错误/事件；确有部分资源创建时才执行清理与复查，并记录“已回滚清理”或回滚失败原因，避免把“没有该 slug 的 module.yaml”误报为回滚失败。
- 预览主机：配置优先；留空自动探测局域网 IPv4（优先私有地址；可指定网卡）；禁止 localhost/127.0.0.1；预览 URL 形如 `http://192.0.2.10:8020`。
- 槽位占用期间不能修改端口或移除；资源页显示每个槽位状态、端口实测占用、预览链接、工单关联、worktree/分支/DB/slug、PID/心跳与错误；历史租约写入 `lease_history`。
- **清理与复查**：清理命令流程执行后必须复查 ① 预览/后端端口均可重新绑定（实际 listen 检查，等待最多 6 秒）；② worktree 目录不存在；③ 各子仓库主仓库中该分支已不存在；全部通过才释放槽位为 `free`，否则保持 `cleaning` + 错误信息，资源页标红并提供「重试清理」；清理失败写入工单事件/通知并保留验收材料目录。`cleanup_merged` 非空时用于 `merged` 工单（可执行项目自定义清理器），取消工单走通用流程（`worktree_stop → db_delete → worktree_cleanup → branch_delete`）。
- 清理前对 `merged` 工单自动写入 `<evidence_dir>/acceptance.md`（验收人/时间、预览、提交、合并前后 SHA、Worker 测试证据）；重试清理时保留已有非空 `acceptance.md` 不被覆盖，并保留 `.workflow/changes/<slug>/` 全部验收材料。
- 危险操作（一键清理槽位、强制清理并取消工单、回收孤儿进程）均需 JSON `confirm=true` 且前端二次确认。

### 项目命令模板与内置通用适配器

命令以 argv 数组直接 `exec`，绝不拼接 shell；可用占位符：`{root}` `{slug}` `{slug_underscored}` `{slot}` `{ports}`（`preview,backend`） `{preview_port}` `{backend_port}` `{db}` `{bug_id}` `{bugID}` `{bugTitle}` / `{bug_title}` `{branch}` `{worktree}` `{repo}` `{acceptedBy}` `{acceptedAt}` `{evidence}`。

`command_templates` 全部留空（默认）时使用内置通用适配器：

- 创建：为每个 `project_repos` 子仓库创建 git worktree 与分支，并创建隔离 MySQL 数据库；若根仓库已有 `node_modules` 会自动在 worktree 中建立符号链接；
- 清理：删除隔离数据库、移除 worktree、删除各仓库分支；
- 可选：按项目需要配置 `worktree_create`、`worktree_stop`、`db_delete`、`worktree_cleanup`、`cleanup_merged`、`branch_delete` 覆盖对应步骤。

---

## API 摘要

- 认证：登录后 Cookie `bugflow_session`（HttpOnly、SameSite=Lax、7 天），也支持 `Authorization: Bearer <token>`。所有 `/api/v1/*` 除 `POST /auth/login` 外需认证；`GET /api/health` 公开。
- 写操作（POST/PUT/PATCH/DELETE）必须 `Content-Type: application/json`（否则 415）并提供 JSON body；错误统一 `{"error":{"code":"...","message":"..."}}`。
- 状态码：400 校验失败、401 未登录/凭据错误、404 不存在、409 非法状态迁移/冲突/危险操作未确认、415 非 JSON、429 登录限速、500 内部错误。

| 方法 & 路径 | 说明 |
|---|---|
| `GET /api/health` | 公开健康检查（含 DB ping 与版本） |
| `POST /api/v1/auth/login` | `{username,password}` → 设置会话 Cookie；失败限速 |
| `POST /api/v1/auth/logout` | 吊销当前会话并清 Cookie |
| `PUT /api/v1/auth/password` | `{current_password,new_password}` 设置自定义管理员密码（立即生效，保留当前会话、吊销其他会话；旧密码/新密码校验失败返回 400） |
| `GET /api/v1/auth/me` | 当前登录用户与会话过期时间 |
| `GET /api/v1/meta` | 状态枚举/中文标签/清晰度/思考等级/角色/runtime |
| `GET /api/v1/tickets` | 列表/筛选/搜索/排序/分页：`q,status,priority,severity,clarity,assignee,sort,page,page_size`；返回 `items,total,counts,total_all` |
| `GET /api/v1/tickets/{id}` | 详情聚合：`ticket,messages,plans,runs,events,slot` |
| `DELETE /api/v1/tickets/{id}` | `{confirm:true}`；仅允许删除 `zentao_gone=true` 且无运行中任务/未完成清理/绑定槽位的本地工单；级联清理消息/计划/runs/附件/事件/通知与文件；不改禅道 |
| `GET /api/v1/tickets/{id}/git-info` | worktree 各子仓库当前分支/未提交文件/领先提交列表/diffstat/端口实测/merge_state |
| `POST /api/v1/tickets/{id}/actions/{action}` | `confirm-clear` `{note?}`；`needs-clarification` `{note?,trigger_analyst?}`；`trigger-analyst` `{instruction?,update_plan?}`；`return-to-discussion` `{note?,trigger_analyst?}`；`approve-plan` `{plan_id?,note?}`；`accept` `{note?}`；`reject` `{feedback}`；`terminate`；`retry` `{mode?:auto\|worker\|merge}`（merge 阶段内容冲突时 auto 自动转 Worker 解决冲突；显式 merge 仅重试合并/推送）；`cancel`；`reply-needs-input` `{content}`。均返回 `{ticket,...}` 最新状态 |
| `POST /api/v1/tickets/{id}/messages` | `{content,trigger_analyst?}`；`needs_input` 时自动续跑 Worker；`needs_clarification` 可同时触发分析师 |
| `POST /api/v1/tickets/{id}/plans` | `{content_md}` 新建草稿版本（旧草稿作废）并可转入 `plan_review` |
| `PUT /api/v1/tickets/{id}/plans/{planID}` | `{content_md}` 编辑草稿（已批准/作废不可改） |
| `POST /api/v1/tickets/{id}/plans/{planID}/approve` | `{note?}` 批准草稿 → 冻结版本/批准人/时间 → 排队 |
| `GET /api/v1/runs/{id}` | 完整 run（含冻结 Profile 快照、prompt、核验 JSON、结果、端口、会话文件） |
| `GET /api/v1/runs/{id}/logs` | 从事件文件重放：`tool_actions`、`assistant_messages`、`final_text`、`stderr`、`verification`、`result` |
| `GET /api/v1/runs/{id}/session` | 返回会话 JSONL（`?download=1` 附件） |
| `GET /api/v1/slots` | 槽位列表（含端口实测占用、关联工单、清理状态、项目登记外部占用 `external_owner`/`external_source`、`project_registered`、`blocked_by_port`）、孤儿进程、最近租约历史、并发上限与 `registry_warnings` |
| `GET /api/v1/slots/history` | 租约历史（`slot`, `limit`） |
| `POST /api/v1/slots/{slot}/cleanup` | `{confirm:true, force?}` 一键清理/重试清理；绑定未完成工单需 `force:true`（终止并取消工单） |
| `POST /api/v1/slots/reclaim-orphans` | `{confirm:true, run_id?}` 回收指定或全部孤儿进程并取消工单/触发清理 |
| `GET /api/v1/profiles` | Profile 列表 + runtime 可用性（Pi/OMP）；不返回任何凭据 |
| `POST /api/v1/profiles` | 新建 Profile（名称唯一、字段校验） |
| `GET/PUT/DELETE /api/v1/profiles/{id}` | 读取 / 更新（版本 +1 + 快照）/ 删除（默认或被运行引用返回 409） |
| `POST /api/v1/profiles/{id}/duplicate` | 复制 Profile |
| `POST /api/v1/profiles/{id}/default` | 设为该角色默认 |
| `POST /api/v1/profiles/{id}/enabled` | `{enabled}` 启停；默认 Profile 不可停用 |
| `GET /api/v1/profiles/{id}/versions` | 版本历史快照 |
| `POST /api/v1/profiles/{id}/validate` | 校验可执行文件、版本、模型列表（可带未保存字段覆盖） |
| `GET /api/v1/settings` | 当前热配置、默认值、只读启动配置、设置审计、同步记录/状态、占位符列表 |
| `PUT /api/v1/settings` | 更新热配置（校验 + 审计 + 热加载；占用中的槽位端口不可改） |
| `POST /api/v1/settings/reset` | `{confirm:true}` 恢复默认热配置 |
| `GET /api/v1/settings/audit` | 设置审计（`limit`） |
| `GET /api/v1/sync/status` | 定时开关/间隔/是否运行中/最近一次同步 |
| `POST /api/v1/sync/run` | 手动立即同步（同步执行并返回 `run` 结果；并发调用 409） |
| `GET /api/v1/sync/runs` | 同步历史记录 |
| `GET /api/v1/notifications` | `unread=1&limit=` 通知列表 + 未读数 |
| `GET /api/v1/notifications/unread-count` | 未读数 |
| `POST /api/v1/notifications/{id}/read` | 标记单条已读 |
| `POST /api/v1/notifications/read-all` | 全部已读 |
| `GET /api/v1/audit` | 操作审计日志（登录/登出等，`limit`） |
| `GET /api/v1/events` | SSE 事件流（需认证 Cookie） |

SSE 事件（`data: {"id":..,"type":"..","data":{...},"ts":".."}`）：`ticket.updated`、`ticket.deleted`、`ticket.message`、`ticket.event`、`run.updated`、`run.output`（`stream`: `text|thinking|tool_start|tool_end|status|assistant`）、`slot.updated`、`notification`、`sync.status`、`profile.updated`、`settings.updated`。完整字段见 [docs/api.md](docs/api.md)。

---

## 测试与验证

| 项目 | 命令 | 结果 |
|---|---|---|
| Go 单元/集成测试 | `go test ./...` | 全部通过：禅道解析、状态机、配置热更新与审计、Agent 核验、git 合并推送、槽位租约、API 与沙箱端到端 |
| Go 静态检查 | `go vet ./...` | 通过 |
| 前端类型检查 | `cd web && pnpm typecheck` | 通过 |
| 前端构建 | `cd web && pnpm build` | 通过 |
| 容器工作流 | 干净项目目录（仅前后端代码）+ `runtime_mode=container` | 已验证：宿主机构建 → 执行容器启动 → 待验收释放执行槽位 → 按需预览容器占用预览槽位 → 验收/取消清理资源 |

详细验证范围见 [docs/verification.md](docs/verification.md)。

---

## 常见问题与安全说明

**Q：禅道同步报「尚未配置禅道 Cookie」或 Cookie 失效？**
在「设置 → 禅道同步」粘贴禅道 Cookie 并保存，点击「测试连接」。Cookie 保存在 `<data_dir>/zentao_cookie`（权限 600），不会回显、不写审计、不写日志；失效时更新 Cookie 即可。

**Q：为什么某个槽位显示「端口被占用 / blocked」？**
分配前与周期巡检都会对两个端口做真实 `listen` 检查；被其它进程占用时槽位不可分配并在资源页标红，释放后会自动恢复空闲（也可点「重新检测端口」）。

**Q：Worker 结果模型核验失败怎么办？**
核验是 fail closed：模型不一致/回退、无法确认思考等级、缺少会话 JSONL、响应异常都会直接 `failed`（阶段 `validation`）。检查 Profile 的模型 ID / 思考等级、Pi 是否可用、`--list-models` 是否包含该模型；查看 Run 的核验检查项与 stderr 日志；修复后可重试或取消。

**Q：验收合并失败/冲突怎么办？**
- 分支内容冲突：合并会立即 `git merge --abort` 安全中止并进入 `failed`，保留 `merge_state`。页面会显示「让 Worker 解决冲突并重试」，Worker 在隔离 worktree 中各子仓库 `fetch` 后 rebase 到最新基线、手工合并双方改动、跑测试并重新提交；完成后重新验收。也可人工解决后点「已手工解决，重试合并推送」。
- 远端基线已推进/本地与远端分叉：合并/推送前会自动 `git fetch origin <base>`；仅落后则快进，分叉且无冲突则自动 merge 远端后继续；与本地未推送提交冲突则安全中止并提示人工同步主仓库。重试合并会继续从未推送仓库开始。
- 「已合并未推送」重试：已 `merged=true` 的仓库即使分支已并入基线（`Ahead=0`）也不会再被误判「没有提交」，会保留在重试集合中只补 push；已 `pushed=true` 的仓库跳过不重复推。

**Q：清理失败会释放槽位吗？**
不会。只有在清理命令成功且复查端口空闲、worktree 已移除、分支已删除后才会释放槽位；失败保持 `cleaning` 并标红，可在资源页「重试清理」。清理不删除验收材料目录。

**Q：为什么新派单的 slug 使用 `bug-<bugID>-<名称>`？**
这是平台的工单 worktree 命名约定：名称取标题小写 ascii 字母/数字并折叠连字符、最长 24 字符，无可用 ascii 时回退 `fix`，冲突追加后缀，配合 `^bug-[0-9]+-[a-z0-9-]+$` 校验。

**Q：会向禅道写数据吗？**
不会。代码只实现了登录、抓列表与抓详情（GET/POST 登录表单），没有任何评论/状态/指派写接口；README 将回写列为后续扩展。

**Q：前端/接口如何处理凭据？**
管理员密码只以 bcrypt 散列存在 config / 600 文件或 SQLite `admin_credentials` 表（不保存明文、不回传前端）；会话表只存 token 的 SHA-256（加 session secret）；Cookie HttpOnly + SameSite=Lax；SSE 用同源 Cookie；日志只记录必要事件，不记录密码/Cookie/请求体中的敏感字段；`config.yaml`、`data/`、`logs/`、凭据/密码文件均已 gitignore；`config.example.yaml` 不含任何真实凭据。

**Q：单库能否多实例？**
不能，启动时 `flock` 单实例锁会拒绝第二个实例；SQLite 使用 WAL + busytimeout + 单连接池保证并发安全。

---

## 已知限制与后续扩展

- **禅道回写未做**：只支持只读同步（按安全边界要求）；评论/改状态/改指派列为后续扩展。
- **OMP 支持范围**：本机 OMP 二进制可用（`omp/19.4.6`），已提供 runtime 适配器、Profile 与启动参数构建；但 OMP 没有稳定的非交互 `--list-models` 命令，且其事件流未见 Pi 的 `thinkingLevel` 字段，因此 OMP 运行可能因「无法确认思考等级」被 fail-closed 拒绝（符合严格核验要求）。当前生产默认 Worker/分析师为 Pi。
- **Pi 版本字段差异**：Pi 1.9.0 不暴露 `resolvedModelIsFallback` 字段，使用“无回退告警 + model_change/assistant 精确匹配 + 无 true 字段”的等价确认（见上文与 `docs/verification.md`）。
- **清理失败自动重试**：后台周期巡检刷新端口/孤儿状态，但清理失败保留给人工在资源页重试（避免循环删除）；启动时会自动重新触发终态工单的清理。
- **取消期间正在进行的合并**：合并通常很快；极端并发下取消发生在某个仓库 git 命令执行期间时，已开始的该仓库合并可能完成后再中止后续仓库，已推送仓库无法回滚（会保留记录）。
- **通知渠道**：仅持久化通知 + SSE + 浏览器桌面通知；未集成企业微信/邮件等外部渠道。
- **多管理员/RBAC**：当前为单管理员模型（`admin.username`）；未做多用户与细粒度权限。
- **测试范围**：自动化测试使用本地模拟禅道、mock Pi runtime 和临时 Git 仓库；真实项目修复流程由部署方在独立验证项目中运行。
