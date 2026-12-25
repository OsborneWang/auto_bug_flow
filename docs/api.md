# API 参考（v1）

基础路径：`/api/v1`（健康检查在 `/api/health`）。请求/响应均为 UTF-8 JSON（SSE 与会话文件除外）。

## 认证与通用约定

- 登录：`POST /api/v1/auth/login` `{"username":"admin","password":"..."}` → 200 + `Set-Cookie: bugflow_session=<token>; Path=/; HttpOnly; SameSite=Lax; Max-Age=...`。
- 后续请求携带 Cookie；也支持 `Authorization: Bearer <token>`。
- 除 `GET /api/health` 与 `POST /api/v1/auth/login` 外所有 `/api/v1/*` 需认证，否则 `401 {"error":{"code":"unauthorized","message":"未登录或会话已过期"}}`。
- 写操作（POST/PUT/PATCH/DELETE）必须带 `Content-Type: application/json` 且请求体为 JSON（否则 415/400）。没有参数的写操作也传 `{}`。
- 错误格式：

```json
{"error":{"code":"conflict","message":"非法状态迁移：pending_triage（待评估）→ running（执行中）"}}
```

常见错误码：`invalid_body`(400)、`validation_error`(400)、`invalid_id`(400)、`unauthorized`(401)、`invalid_credentials`(401)、`not_found`(404)、`unknown_action`(404)、`conflict`(409)、`invalid_content_type`(415)、`rate_limited`(429)、`internal_error`(500)、`unhealthy`(503)。

- 写操作成功返回 JSON 并包含最新 `ticket`（结构化动作包含 `{ticket, plan?, run?, warning?}`）。
- 页面 API 文档中“认证”列为 ✓ 表示需要登录。

## 认证

| 方法 路径 | 认证 | 请求 | 响应 |
|---|---|---|---|
| GET `/api/health` | 否 | — | `{"status":"ok","version":"1.0.0","time":"..."}` |
| POST `/api/v1/auth/login` | 否 | `{"username","password"}` | `{"user":{"username"},"expires_at"}` + Cookie；失败 401；限速 429 + `Retry-After` |
| POST `/api/v1/auth/logout` | ✓ | `{}` | `{"ok":true}`，吊销服务端会话并清 Cookie |
| PUT `/api/v1/auth/password` | ✓ | `{"current_password","new_password"}` | 校验当前密码后保存新的自定义 bcrypt 散列（覆盖启动配置默认密码，立即生效，无需重启）；新密码至少 8 位、最多 72 字节；保留当前会话并吊销该账号其他会话；返回 `{"ok":true,"password":{"source":"custom","updated_at","updated_by"},"startup"}`；当前密码错误/弱密码 400 |
| GET `/api/v1/auth/me` | ✓ | — | `{"user":{"username"},"expires_at","created_at"}` |
| GET `/api/v1/meta` | ✓ | — | 状态顺序与中文标签、清晰度、思考等级、角色、runtime、版本 |

登录限速：同一 IP+账号 15 分钟内失败累计 5 次起按 120s × 2^(n-5) 指数退避（上限 600s）；成功登录清零；失败/成功写 `audit_log`。

自定义管理员密码存于 SQLite `admin_credentials` 表（仅 bcrypt 散列），优先于 config.yaml / password_file 中的默认密码；`GET /api/v1/settings` 的 `startup.admin_password_source` 为 `custom` / `config` / `password_file`（不回传散列）。若忘记自定义密码，可在服务器执行 `./bin/bugflow reset-password -config config.yaml` 清除自定义密码（同时吊销全部会话）并回退默认密码。

## 工单

### GET `/api/v1/tickets`
查询参数：`status`（状态 key 或 `all`）、`q`（标题/Bug ID/slug/描述 LIKE）、`priority`（1-4）、`severity`（1-4）、`clarity`（unreviewed|clear|needs_clarification）、`assignee`、`sort`（`updated_desc`(默认)|`updated_asc`|`created_desc`|`created_asc`|`priority`|`bug_asc`|`bug_desc`）、`page`（默认 1）、`page_size`（默认 50，最大 200）。

响应：

```json
{
  "items": [{"id":1,"zentao_bug_id":9001,"title":"...","priority":2,"severity":2,"status":"pending_triage","clarity":"unreviewed","zentao_gone":false,"assigned_to":"...","last_synced_at":"...","ports":[8020,8021],"merge_state":{},"...":"..."}],
  "total": 15,
  "page": 1,
  "page_size": 50,
  "counts": {"pending_triage": 15},
  "total_all": 15
}
```

`counts` 忽略 `status` 筛选（用于看板列计数/侧边栏徽标），其它筛选生效。

### GET `/api/v1/tickets/{id}`
返回聚合详情：

```json
{
  "ticket": {"...": "...", "description_md": "...", "raw_snapshot": "...", "ports": [8020,8021], "merge_state": {}},
  "messages": [{"id","ticket_id","role","content","run_id","kind","meta","created_at","attachments":[{id,ticket_id,message_id,filename,mime_type,size_bytes,url,created_at}]}],
  "plans": [{"id","ticket_id","version","content_md","status":"draft|approved|superseded","created_by","approved_by","approved_at","created_at","updated_at"}],
  "runs": [{"id","ticket_id","role":"analyst|worker","kind","profile_name","status","exit_code","error","verification":{},"verification_ok":true,"result":{},"result_json","result_parse_error","final_text","preview_url","ports":[],"session_file","started_at","ended_at","...":"..."}],
  "events": [{"id","ticket_id","type","message","data":"{...}","actor","created_at"}],
  "slot": {"slot":1,"status":"leased","preview_port":8020,"backend_port":8021,"preview_url":"...","slug":"bug-9001","worktree":"...","branch":"...","db_name":"...","pid":1234,"heartbeat_at":"...","error":"","...":"..."}
}
```

`events` 按时间升序；`runs` 按 id 降序（最新在前）。`verification` 结构：`ok`、`runtime`、`expected_provider/model/thinking`、`observed_*`、`session_id/file`、`assistant_messages`、`resolved_model_is_fallback`、`fallback_confirmed`、`checks[{name,ok,detail}]`、`error`、`notes`。

### DELETE `/api/v1/tickets/{id}`
请求：`{"confirm":true}`（缺少 confirm 返回 400）。

仅允许删除 `zentao_gone=true`（禅道侧已关闭、已转派或已不再指派给当前账号）的本地工单；未标记 gone 返回 409。为保护运行与资源安全，若工单仍处于 `queued/running/needs_input/awaiting_acceptance/merging`、仍有排队/运行中的 Analyst/Worker run、资源清理未完成或仍绑定 `leased/cleaning` 槽位，返回 409 并提示先取消/清理。成功后在一个事务中删除本地工单及其消息、计划、runs、附件元数据、事件与相关通知，并清理 `data/attachments/<ticket_id>/`、run 日志目录与会话文件，写 `audit_log`（`ticket_delete`）并推送 `ticket.deleted` SSE；不会修改禅道数据，也不会删除项目中的 worktree/分支/验收材料。响应：`{ok:true, deleted_id, zentao_bug_id}`。

### GET `/api/v1/tickets/{id}/git-info`
返回 worktree 中各存在仓库：`repo`、`worktree_path`、`main_repo_path`、`exists`、`is_git`、`branch`、`current_branch`、`base_ref`、`base_sha`、`head_sha`、`ahead`、`commits[{sha,subject,author,date}]`、`diff_stat`、`dirty`、`dirty_files`、`error`；以及 `slug`、`branch`、`worktree`、`db_name`、`preview_url`、`ports`、`port_busy{preview,backend}`、`preview_ready`、`merge_state`。`preview_ready` 仅在工单为 `awaiting_acceptance`、预览 URL 有效且预览端口（及配置的后端端口）实测监听时为 true。

### POST `/api/v1/tickets/{id}/actions/{action}`

请求体均为 JSON 对象，字段按动作取用（可选字段可省略）：

| action | 请求体 | 前置状态 | 行为 / 响应 |
|---|---|---|---|
| `confirm-clear` | `{"note?"}` | pending_triage / needs_clarification | 清晰度置 clear，备注写讨论线程，状态 → queued，`tickets.Conflict` 409 否则 `{ticket}` |
| `needs-clarification` | `{"note?","trigger_analyst?":false}` | pending_triage | 清晰度置 needs_clarification，状态 → needs_clarification；`trigger_analyst=true` 立即入队分析师首轮（失败在 `warning` 返回） |
| `trigger-analyst` | `{"instruction?","update_plan?":false}` | needs_clarification / plan_review / pending_triage | 入队只读分析师 run（同 ticket 已有活跃分析任务返回 409）；`update_plan=true` 时其完成会自动保存新版计划草稿；返回 `{ticket,run}` |
| `return-to-discussion` | `{"note?","trigger_analyst?":false}` | plan_review | 状态 → needs_clarification，可选触发分析师 |
| `approve-plan` | `{"plan_id?","note?"}` | plan_review | 批准草稿（缺省取最新草稿）→ 冻结版本、记录批准人/时间、状态 → queued；返回 `{ticket,plan}` |
| `accept` | `{"note?"}` | awaiting_acceptance | 记录验收人/时间，状态 → merging，异步执行校验/合并/推送/清理；返回 `{ticket}`（`status=merging`） |
| `reject` | `{"feedback":"...","attachment_ids?:[1]}`（意见或图片至少一项） | awaiting_acceptance | 意见/图片写入讨论线程（kind=feedback），状态 → running，同槽位/会话/worktree 启动 `worker_fix` |
| `terminate` | `{}` | running | 终止活跃 Worker 进程组，状态 → failed（阶段 worker，可重试/取消）；返回 `{ticket}` |
| `retry` | `{"mode?":"auto\|worker\|merge"}` | failed | auto：上次为 merge 失败且有 worktree 时，若为内容冲突转 Worker 解决冲突，否则重试合并；其它失败转 Worker；worker → queued 重新调度（已有租约时复用，merge 冲突时 prompt 指导在 worktree rebase 解决冲突）；merge → merging 仅重试未推送/未合并仓库（已合并未推送只补 push） |
| `cancel` | `{}` | 任意非终态 | 终止活跃/孤儿进程组、标记排队 run、状态 → cancelled、异步清理资源；返回 `{ticket}` |
| `reply-needs-input` | `{"content"}` | needs_input | 等价于发消息 + 自动续跑 Worker |

非法状态迁移返回 409；非法/缺失参数返回 400；未知 action 返回 404 `unknown_action`。

### 平台项目、关闭/恢复、禅道 Cookie、AI 助手与预览

| 方法与路径 | 请求 / 说明 |
|---|---|
| GET `/api/v1/projects` / GET `/api/v1/projects/{id}` | 返回项目适配器配置（第一版单项目，保留 `project_id` 扩展）；`{projects,default_id,platform}` / `{project,versions}` |
| PUT `/api/v1/projects/{id}` | `{name?,root_path?,config:{...}}`；更新项目适配器配置，默认项目同步写入热配置并校验；记录项目配置版本 |
| POST `/api/v1/settings/zentao-cookie` | `{cookie}`（完整 Cookie 头或裸 `zentaosid=...`）；保存到 `<data_dir>/zentao_cookie`（600），不写审计值/不回显 |
| DELETE `/api/v1/settings/zentao-cookie` | `{}`；清空 Cookie |
| POST `/api/v1/zentao/test` | `{cookie?}`；测试禅道地址/Cookie 并返回 `{result:{ok,count,base_url,message}}` |
| POST `/api/v1/tickets/{id}/actions/close` | 仅 `zentao_gone=true`（禅道侧已关闭/转派/不再指派给当前账号）且处于「待启动」或「已完成」列、无运行任务/未清理资源/槽位占用可关闭；软关闭显示到历史 |
| POST `/api/v1/tickets/{id}/actions/restore` | 恢复软关闭工单到看板 |
| POST `/api/v1/tickets/bulk-close` | `{}` 或 `{note?}`；一键关闭所有当前可关闭工单（必须 `zentao_gone=true`，待启动/已完成且无运行任务、无槽位/预览租约、无未完成清理），返回 `{closed_count,ticket_ids}`；列表接口同时返回 `closable_count` |
| GET `/api/v1/tickets?history=1` | 历史任务视图，包含已关闭、已取消、已完成等；默认看板查询排除软关闭与 `cancelled` |
| POST `/api/v1/tickets/{id}/preview/start` | 仅 `awaiting_acceptance`；占用空闲预览槽位（8060/8061 或 8070/8071）并重建轻量容器（后端 JRE + 静态前端 webproxy + 宿主共享 MySQL/Redis 独立前缀） |
| POST `/api/v1/tickets/{id}/preview/stop` | 停止预览容器并释放预览槽位 |
| GET/POST `/api/v1/assistant/sessions` | 助手会话列表/创建 `{project_id?,ticket_id?,kind?,title?,context_json?,initial_message?}` |
| GET `/api/v1/assistant/sessions/{id}` | 会话与消息；AI 建议配置存在 `session.draft_config`（JSON） |
| POST `/api/v1/assistant/sessions/{id}/messages` | `{content}`；异步调用只读 Pi 助手，结果通过 SSE `assistant.updated` / `assistant.message` 推送并持久化 |
| DELETE `/api/v1/assistant/sessions/{id}` | 删除会话及消息 |
| GET `/api/v1/slots` | 额外返回 `preview_slots` 与 `limits.preview_max_concurrency` |

SSE 新增：`assistant.updated`、`assistant.message`、`assistant.output`；`ticket.deleted` 已有。

### 图片附件

| 方法与路径 | 请求 / 说明 |
|---|---|
| POST `/api/v1/tickets/{id}/attachments` | `{"filename":"截图.png","mime_type?":"image/png","data_base64":"..."}`；仅 PNG/JPEG/GIF/WebP，单张 ≤10MB；返回 `{attachment:{id,ticket_id,message_id,filename,mime_type,size_bytes,url,created_at}}`；文件存 `<data_dir>/attachments/<ticket_id>/` |
| GET `/api/v1/attachments/{id}/content` | 需登录 Cookie；以原 MIME 类型内联返回图片内容 |

所有人工输入接口（`POST /messages`、各 `actions/*` 的 `note`/`feedback`/`instruction`、`POST /plans/{planID}/approve` 的 `note`）均接受可选 `attachment_ids:[id...]`（每条消息最多 6 张）；消息内容与图片至少一项非空。附件原子绑定到对应人类消息，并随消息返回 `attachments`，供 UI 展示与 Runtime 多模态输入使用。

### POST `/api/v1/tickets/{id}/messages`
请求：`{"content":"...","trigger_analyst?:false,"attachment_ids?:[1,2]}`（内容 ≤20000 字；内容与图片至少一项非空）。

行为：追加 `human` 消息（终态工单 409）并写事件/SSE；若当时状态为 `needs_input` 自动调用续跑逻辑（状态 → running，复用会话/worktree/租约启动 `worker_resume`，返回 `ticket` 最新状态/`ticket_status`）；若为 `needs_clarification` 且 `trigger_analyst=true` 同时入队分析师（返回 `analyst_run`）；失败信息放 `warning`。响应：`{message, ticket?, analyst_run?, warning?, ticket_status?}`。

### 计划

| 方法与路径 | 请求 | 说明 |
|---|---|---|
| POST `/api/v1/tickets/{id}/plans` | `{"content_md"}` | 新建草稿版本 vN+1（旧 draft 自动 `superseded`）；状态 needs_clarification 会转为 plan_review；返回 `{plan,ticket}` |
| PUT `/api/v1/tickets/{id}/plans/{planID}` | `{"content_md"}` | 仅草稿可编辑，就地更新内容；返回 `{plan,ticket}` |
| POST `/api/v1/tickets/{id}/plans/{planID}/approve` | `{"note?","attachment_ids?:[id...]"}` | 计划 → approved（其它 draft/approved → superseded），ticket → queued；返回 `{plan,ticket}` |

## 运行（Runs）

| 方法与路径 | 说明 |
|---|---|
| GET `/api/v1/runs/{id}` | 完整 run（含 `profile_snapshot`、`prompt`、`verification`、`result`、`ports`、`session_file` 等） |
| GET `/api/v1/runs/{id}/logs` | 从 `events_file` 重新解析：`event_count`、`tool_actions[{tool_call_id,tool,args_summary,is_error,result_summary,duration_ms,status}]`、`assistant_messages`、`final_text`、`stderr`、`verification`、`result`、`run` |
| GET `/api/v1/runs/{id}/session` | 返回会话 JSONL（`Content-Type: application/x-ndjson`）；`?download=1` 触发附件下载；不存在 404 `session_not_found` |

## 资源 / 槽位

| 方法与路径 | 请求 | 说明 |
|---|---|---|
| GET `/api/v1/slots` | — | 先刷新端口与项目登记健康；返回 `slots`（含 `preview_busy`、`backend_busy`、`blocked_by_port`、`project_registered`、`external_owner`、`external_source`、`external_module_file`、可选 `external_preview_port`/`external_backend_port`/`external_db_name`、`ticket{...}`）、`orphans`（含 `alive`）、`history`（最近 100 条）、`limits{worker_max_concurrency,max_slots}`、`preview_host`、`registry_warnings` |
| GET `/api/v1/slots/history` | query `slot?`, `limit?` | 租约历史 `items` |
| POST `/api/v1/slots/{slot}/cleanup` | `{"confirm":true,"force?":false}` | 一键清理 / 重试清理。`confirm` 缺失 400；槽位绑定非终态工单且 `force!=true` 返回 409；`force=true` 会杀进程组、取消工单再清理；返回 `{slot,ticket?}`（slot 立即进入 cleaning，完成状态通过 SSE/轮询） |
| POST `/api/v1/slots/reclaim-orphans` | `{"confirm":true,"run_id?":0}` | 回收指定 run 或全部孤儿进程（杀进程组、失败 run、取消工单并触发清理）；返回 `{reclaimed:[runId], errors:[]}` |

槽位状态：`free`、`leased`、`cleaning`、`blocked`。`blocked` 可能同时由外部端口监听和项目 `.worktrees/*/module.yaml` 槽位登记触发，错误信息与 `external_owner`/`external_module_file` 明确原因；当前租约自己的登记会按 lease slug/ticket 排除。`lease_history.action`：`leased`、`prepare_failed`（无资源时详情为“无需回滚（未创建任何资源）”，有部分资源时为“已回滚清理”或失败原因）、`prepared`、`cleaning_started`、`cleanup_failed`、`released`。

## Profile（Agent）

| 方法与路径 | 请求 | 说明 |
|---|---|---|
| GET `/api/v1/profiles` | — | `{items:[Profile+availability], runtimes:[{name,executable,availability}]}` |
| POST `/api/v1/profiles` | Profile 字段 | 201 `{profile}`；名称重复/字段非法 400/409；首次写版本 v1 |
| GET `/api/v1/profiles/{id}` | — | `{profile}`（含 availability） |
| PUT `/api/v1/profiles/{id}` | Profile 字段 | 全量更新；版本 +1 并写快照；返回 `{profile}` |
| DELETE `/api/v1/profiles/{id}` | `{}` | 默认 Profile 或被 run 引用 → 409；成功 `{ok:true}` |
| POST `/api/v1/profiles/{id}/duplicate` | `{}` | 201 `{profile}`，名称自动加「副本」/「副本 N」 |
| POST `/api/v1/profiles/{id}/default` | `{}` | 将该角色其它默认取消并设此 Profile 默认（停用的不能设） |
| POST `/api/v1/profiles/{id}/enabled` | `{"enabled":bool}` | 启停；默认 Profile 不可停用（409） |
| GET `/api/v1/profiles/{id}/versions` | — | `{items:[{id,profile_id,version,snapshot,created_by,created_at}]}`（版本降序） |
| POST `/api/v1/profiles/{id}/validate` | `{}` 或 `{"runtime","executable","model","thinking"}` 覆盖未保存字段 | 返回 `{result:{ok,runtime,executable,version,model,thinking,model_found,checks[],message}}`（`ok=false` 仍为 HTTP 200） |

Profile 字段：`name, role(analyst|worker), runtime(pi|omp), executable, model(provider/model), thinking, tools, system_prompt, append_prompt, extra_args[], enabled, is_default`。

## 设置

| 方法与路径 | 请求 | 说明 |
|---|---|---|
| GET `/api/v1/settings` | — | `{settings, defaults, startup, audit, sync_runs, sync_status, meta{version,placeholders}}` |
| PUT `/api/v1/settings` | BusinessSettings 或 `{"settings":{...}}` | 校验（失败 400 `validation_error`）、占用中槽位保护（409）、写 settings + 逐 key 审计、热更新、同步槽位定义、唤醒调度；返回 `{settings, changed[], startup}` |
| POST `/api/v1/settings/reset` | `{"confirm":true}` | 无 confirm 400；恢复默认热配置并审计（action=reset）；返回 `{settings, changed[]}` |
| GET `/api/v1/settings/audit` | query `limit?` | `{items:[{id,key,old_value,new_value,action,actor,created_at}]}` |

BusinessSettings 字段详见 [configuration.md](configuration.md)。

## 同步

| 方法与路径 | 说明 |
|---|---|
| GET `/api/v1/sync/status` | `{enabled, interval_minutes, running, last_run: SyncRun\|null}` |
| POST `/api/v1/sync/run` | 请求 `{}`；同步执行一轮（抓列表/详情/upsert）；成功或业务失败均返回 `{run, status, error?}`（业务失败 `run.status=failed`、`run.errors` 为原因）；已有同步进行中返回 409 |
| GET `/api/v1/sync/runs` | `{items:[SyncRun...]}`（`limit?` 默认 50） |

SyncRun 字段：`id, trigger(auto|manual), started_at, finished_at, status(success|warning|failed|running), added, updated, errors, detail`（detail JSON 含 `listed`、`added_ids`、`updated_ids`、`warnings`）。

## 通知与审计

| 方法与路径 | 请求 | 说明 |
|---|---|---|
| GET `/api/v1/notifications` | query `unread?=1`, `limit?` | `{items:[{id,type,title,body,ticket_id,read_at,created_at}], unread}` |
| GET `/api/v1/notifications/unread-count` | — | `{unread}` |
| POST `/api/v1/notifications/{id}/read` | `{}` | 标记已读，返回 `{unread}` |
| POST `/api/v1/notifications/read-all` | `{}` | 全部已读，`{unread:0}` |
| GET `/api/v1/audit` | query `limit?` | 操作审计 `{items:[{id,actor,action,target,detail,ip,created_at}]}` |

通知类型：`new_bug`、`plan_review`、`awaiting_acceptance`、`needs_input`、`failed`、`sync_failed`、`zentao_gone`。

## SSE：GET `/api/v1/events`

- 需登录 Cookie（同源 EventSource 自动携带）。响应 `text/event-stream`，每 15 秒 `: ping` 心跳。
- 每条消息：`data: {"id":123,"type":"ticket.updated","data":{...},"ts":"..."}\n\n`。

| type | data 摘要 |
|---|---|
| `ticket.updated` | `id, zentao_bug_id, title, status, clarity, priority, severity, updated_at, preview_url, last_error, cleanup_status` |
| `ticket.deleted` | `id, zentao_bug_id, title, actor` |
| `ticket.message` | `{ticket_id, message:{...}}` |
| `ticket.event` | `{ticket_id, event:{...}}` |
| `run.updated` | `id, ticket_id, role, kind, status, exit_code, error, verification_ok, verification, preview_url, result_json, result_raw, result_parse_error, final_text, session_file, started_at, ended_at` |
| `run.output` | `run_id, ticket_id, role, kind, stream`：`text`/`thinking` 带 `delta`；`tool_start`/`tool_end` 带 `action`；`status` 带 `status`（started/settled/agent_end/timeout/…）/`pid`；`assistant` 带 provider/model/thinking_level |
| `slot.updated` | 空对象或 `{reason:"health"}`（前端收到后刷新 /slots） |
| `notification` | `{notification:{...}, unread}` |
| `sync.status` | `{status:"running|success|warning|failed", run:SyncRun}` |
| `profile.updated` | `{profile}` 或 `{deleted_id}` |
| `settings.updated` | `{changed:[...], actor, action}` |

## 静态资源

- `/`、`/tickets` 等非 `/api` 路径由内嵌 `web/dist` 提供；未匹配静态文件回退 `index.html`（SPA 路由）。
- `/assets/*` 带 `Cache-Control: public, max-age=31536000, immutable`；`index.html` 不缓存。
- 未知 `/api/*` 返回 JSON 404 `not_found`。
