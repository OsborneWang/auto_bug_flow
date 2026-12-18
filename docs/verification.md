# 测试与验证

本文档概述仓库的自动化验证范围与容器工作流验证方式，不包含任何私有环境、账号或业务数据。

## 自动化测试

| 范围 | 命令 | 覆盖内容 |
|---|---|---|
| Go 单元/集成测试 | `go test ./...` | 禅道 HTML 解析（合成 fixture）、登录/Cookie/分页/重登、工单状态机、热配置校验与审计、Agent 结果块与 JSONL 核验、git 工作区/合并/冲突中止/清理、槽位租约与端口健康、API 认证/限速/校验/错误格式、沙箱端到端流程 |
| Go 静态检查 | `go vet ./...` | 静态检查通过 |
| 前端类型检查 | `cd web && pnpm typecheck` | `vue-tsc --noEmit` 通过 |
| 前端构建 | `cd web && pnpm build` | Vite 构建生成 `web/dist` |
| 真实 Pi 冒烟（可选） | `./scripts/pi-smoke.sh` | 使用本地 Pi CLI 运行分析师/Worker Profile，校验模型、思考等级与会话 JSONL |

沙箱端到端测试使用临时 Git 仓库、bare origin、fixture 项目适配脚本、mock Pi runtime 和本地模拟禅道服务，不连接真实禅道、不访问真实项目或主数据库。

## 容器工作流验证

平台支持在干净项目目录中仅放置前端与后端代码仓库，不要求目录内存在 `AGENTS.md`、`module.yaml` 或项目脚本：

- `runtime_mode=container` 时，Worker 在宿主机隔离 worktree 中完成代码修改与构建；
- 平台通过内置通用适配器创建 git worktree、隔离 MySQL 数据库，并在清理时移除 worktree/分支/数据库；
- Worker 通过 `bugflow runtime -ticket <id> restart` 启动/重启执行容器；
- 工单进入 `awaiting_acceptance` 后自动停止执行容器并释放执行槽位；
- 待验收阶段按需启动预览容器，占用独立预览槽位，前端与后端端口经容器映射对外提供访问；
- 验收/取消/清理后释放预览槽位并回收资源，保留验收材料目录。

## 隐私与安全基线

- 仓库不包含真实禅道地址、账号、Cookie、管理员凭据、数据库密码或私有网络 IP；
- `config.yaml`、`deploy-credentials.txt`、`data/`、`logs/`、运行产物与依赖目录均在 `.gitignore` 中；
- 测试 fixture 使用合成数据与示例域名/IP（如 `zentao.example.com`、`192.0.2.10`）；
- 平台对禅道只读；不会在未人工确认的情况下启动修复、合并或推送代码。
