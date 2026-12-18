# 架构说明

## 组件与职责

| 包 / 目录 | 职责 |
|---|---|
| `cmd/bugflow` | 解析启动参数与配置、获取单实例 `flock`、打开 SQLite、装配并启动各组件、HTTP 服务与优雅退出（SIGTERM/SIGINT）、`hash-password` 子命令 |
| `internal/config` | 启动配置 YAML、环境变量覆盖、bcrypt 密码/600 密码文件解析、会话密钥持久化 |
| `internal/settings` | 热配置结构、默认值、严格校验、按 key 持久化到 `settings` 并写 `settings_audit`、内存热更新 |
| `internal/store` | SQLite 连接（WAL、外键、busy_timeout、单连接池）、内嵌迁移执行、全部表模型与查询（tickets/messages/plans/runs/slots/lease_history/profiles/profile_versions/events/notifications/settings_audit/sync_runs/sessions/audit_log） |
| `internal/auth` | 管理员 bcrypt 登录、登录失败指数退避限速、随机会话 token（仅存 SHA-256）、HttpOnly+SameSite=Lax Cookie、会话吊销与过期清理、审计 |
| `internal/zentao` | 禁用代理的 HTTP Transport（`Proxy=nil`）+ Cookie Jar、`verifyRand` 登录、`md5(md5(pw)+rand)`、列表分页解析、详情 Markdown/原始快照/内容 hash、容错与警告 |
| `internal/syncer` | 2s 轮询检查热配置间隔触发 auto 同步；手动同步互斥；幂等 upsert；字段/描述变化检测事件；关闭/转派保留标记；`sync_runs` 记录与失败通知 |
| `internal/ticket` | 状态机 `CanTransition`、动作（确认清晰、需澄清、计划保存/编辑/批准/退回、讨论消息、验收开始、失败记录）与事件/通知/SSE 发布 |
| `internal/agent` | Profile CRUD/默认/版本快照/复制/删除保护/运行可用性；Pi/OMP 命令构建；JSONL 流式解析（文本/思考/工具动作/assistant）；`bugflow-result` 解析；会话 JSONL 读取与严格核验 |
| `internal/lease` | 槽位健康检查（端口 + 项目 `.worktrees/*/module.yaml` 槽位登记）与 `blocked` 标记、按 lease slug/ticket 排除自身登记、原子抢占、`bug-<bugID>-<名称>` slug 生成与冲突后缀、worktree 准备与创建后 module.yaml 校验、无容量 `ErrNoCapacity` 排队、按实际资源存在性回滚（早期拒绝不触发 db_delete）、异步清理（写/保留验收证据 → 执行内置适配器或项目命令模板 → 复查端口/worktree/分支 → 释放）、强制清理、孤儿回收、启动/周期对账、进程组终止 |
| `internal/gitops` | 命令模板展开（无 shell）、局域网 IP 探测与预览 URL 校验、真实端口绑定检查、项目 `.worktrees/*/module.yaml` 槽位登记只读解析与容错告警、slug 格式与名称提取、外部命令执行与输出截断、提交模板正则校验、worktree git 信息采集、逐仓库合并/推送（冲突中止、幂等跳过、状态持久化）、清理与复查 |
| `internal/runner` | FIFO 调度器（Worker 并发 + 槽位容量；分析师独立并发）、进程组启动、stdout JSONL/ stderr 落盘、SSE 实时输出、超时与取消、启动对账、孤儿巡检、心跳、验收合并任务、重试/终止/取消、分析师自动计划草稿保存 |
| `internal/events` | 进程内发布订阅，慢订阅者丢弃最旧事件避免阻塞；每个订阅独立缓冲通道 |
| `internal/notify` | 持久化通知并推送 `notification` SSE（含未读数） |
| `internal/api` | chi 路由；JSON 内容类型/认证中间件；统一错误；REST 处理器；SSE；内嵌前端静态资源与 SPA fallback |
| `web` | Vue 3 + Vite + TypeScript + Pinia + Router + Naive UI 前端源码与构建产物 `web/dist`（`//go:embed all:dist`） |

## 数据模型（SQLite）

- `schema_migrations(version, applied_at)`：`migrations/*.sql` 内嵌迁移，按文件名排序执行一次。
- `settings(key, value, updated_at)` + `settings_audit(id, key, old_value, new_value, action, actor, created_at)`：热配置每个顶层字段一行 JSON，同时存 `business` 聚合快照；每次变更逐 key 审计。
- `sessions(id, username, created_at, expires_at, revoked_at, last_seen_at, ip, user_agent)`：`id` 为 token 的 HMAC/SHA 后摘要，不存明文。
- `tickets`：禅道字段（bug id 唯一、标题、优先级、严重度、状态、清晰度、禅道状态/关闭转派标记、指派/创建人/日期/截止）、描述 Markdown、原始快照、内容 hash、最后同步时间、排队时间、已批准计划 id、分析师/Worker 会话 id、slug/分支/worktree/db/槽位/预览 URL/端口 JSON、失败阶段与错误、合并状态 JSON、清理状态/错误/时间、验收人/时间、合并时间、创建/更新时间。
- `ticket_messages`：角色 `human/analyst/worker/system`、内容、run_id、kind（`discussion/note/feedback/result/report`）、meta、时间。
- `plans(ticket_id, version, content_md, status draft|approved|superseded, created_by, approved_by, approved_at, ...)`：`UNIQUE(ticket_id, version)`；新草稿自动作废旧草稿；批准时作废其它 draft/approved 并冻结批准人/时间。
- `agent_profiles` + `profile_versions`：Profile 当前字段 + 每次保存（含初始化）快照。
- `runs`：role analyst|worker、kind、profile_id/name/冻结快照、session_id/session_file、pid/pgid、状态、退出码、错误、核验 JSON/是否通过、结果 JSON/原文/解析错误、最终文本、预览 URL/端口、worktree/分支/slot、prompt、events_file/log_file、orphan、开始/结束/心跳/创建时间。
- `slots`：槽位号、预览/后端端口、启用、状态、绑定的工单/run/slug/worktree/分支/预览 URL/db/pid/心跳/错误。
- `lease_history`：分配、准备、准备失败回滚、开始清理、清理失败、释放等动作与详情。
- `ticket_events`：时间线事件类型、消息、结构化 data、actor、时间。
- `notifications`：类型、标题、正文、ticket_id、read_at、时间。
- `sync_runs`：触发方式、起止时间、状态、新增/更新数、错误/告警、detail JSON。
- `audit_log`：登录/登出等操作审计。

## 并发与一致性

- SQLite 连接池 `SetMaxOpenConns(1)`，所有访问串行化，配合 WAL 与 busy_timeout 避免 SQLITE_BUSY；事务用于原子抢占槽位、Profile 保存 + 版本快照、设置批量写入 + 审计。
- `lease.AllocateAndPrepare` 与槽位清理操作受服务级互斥锁保护，避免 slug 竞争与同槽位重复清理；`ClaimSlot` 仍使用条件 `UPDATE ... WHERE status='free' AND enabled=1` 做最终原子保证。
- 调度器单 goroutine 顺序决策；派发准备放到独立 goroutine 并记录 `dispatchingTickets` 与计数，防止同一工单重复派发与超并发；准备完成后再做 `queued → running` 迁移。
- 取消/终止通过 `activeRun.cancelReason` 原子设置后再杀进程组；finalize 检测取消原因只落 run 状态不覆盖人工已做的工单迁移，避免竞态。
- 所有状态迁移集中在 `ticket.Service` 互斥锁内；非法迁移返回 409 并保持原状态。
- SSE 订阅通道缓冲 512，满时丢弃最旧一个再写入，不阻塞业务事务。

## 运行时事件解析与核验

- stdout 逐行按 LF 切分（`bufio.Reader.ReadString`，避免 Scanner 行长度限制），原始行追加写 `data/runs/<id>/events.jsonl`，同时交给 `agent.StreamParser`。
- 解析事件：`session` 头、`message_update`（text_delta/thinking_delta/error）、`message_end`（assistant 的 provider/model/responseModel/thinkingLevel/stopReason/content）、`tool_execution_start/end`（工具名、参数摘要、结果摘要、isError、耗时）、`agent_settled`/`agent_end`/重试/压缩事件。
- 工具摘要：`bash` 取 command，`read/write/edit` 取 path，`grep` 取 pattern+path，`find` 取 pattern+path，`ls` 取 path，结果取 content 文本前 500 字。
- 进程结束后定位会话文件（按 `<session-id>` 文件名或首行 header id 匹配，取最新），读取 `model_change`、`thinking_level_change`、最近 assistant 消息，与本次事件流交叉核验（见 README）。
- `result_json` / `result_raw` / `result_parse_error` 全部落库；预览 URL 禁止回环，否则回退槽位预览地址并记录事件。

## 启动对账与恢复

1. `runner.reconcileOnStartup`：`starting/running` run 若 PID 存活标记 `orphan=1`（资源页可见、槽位不重新分配）；PID 不存在标记失败并给 running 工单置 `failed`（可重试）；`queued` worker run 标记失败，`queued` analyst run 保留给调度器。
2. `lease.ReconcileOnStartup`：同步槽位定义、刷新端口健康、对终态但 `cleanup_status != cleaned` 的工单重新触发清理。
3. `orphanLoop`：每 5 秒检查孤儿进程是否退出；退出则标记失败/事件；同时周期刷新槽位健康。
4. 服务停止不主动杀运行中的 Worker（由重启对账接管）；用户取消/终止即时杀进程组。
