package runner

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"bugflow/internal/gitops"
	"bugflow/internal/lease"
	"bugflow/internal/settings"
	"bugflow/internal/store"
	"bugflow/internal/ticket"
)

var planFenceRe = regexp.MustCompile("(?s)```bugflow-plan[ \t]*\\r?\\n(.*?)```")

// extractPlanBlock returns the last ```bugflow-plan fenced block if present.
func extractPlanBlock(text string) (string, bool) {
	m := planFenceRe.FindAllStringSubmatch(text, -1)
	if len(m) == 0 {
		return "", false
	}
	plan := strings.TrimSpace(m[len(m)-1][1])
	if plan == "" {
		return "", false
	}
	return plan, true
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "\n…（已截断）"
}

func formatMessages(msgs []store.TicketMessage, limit int) string {
	if len(msgs) > limit {
		msgs = msgs[len(msgs)-limit:]
	}
	var b strings.Builder
	for _, m := range msgs {
		role := m.Role
		switch m.Role {
		case "human":
			role = "人工"
		case "analyst":
			role = "分析师"
		case "worker":
			role = "Worker"
		case "system":
			role = "系统"
		}
		if m.Kind == "note" {
			role += "（备注）"
		} else if m.Kind == "feedback" {
			role += "（退回意见）"
		}
		b.WriteString(fmt.Sprintf("### [%s] %s\n%s\n", role, m.CreatedAt, truncateRunes(m.Content, 3000)))
		for _, a := range m.Attachments {
			b.WriteString(fmt.Sprintf("- 图片附件: %s（%s，%d bytes）本地路径: %s\n", a.Filename, a.MimeType, a.SizeBytes, a.FilePath))
		}
		b.WriteString("\n")
	}
	return b.String()
}

// recentImagePaths returns local image attachment paths from recent messages,
// deduplicated and capped so each run gets relevant pasted images as multimodal
// input without unbounded growth.
func recentImagePaths(msgs []store.TicketMessage, maxMessages, maxImages int) []string {
	if len(msgs) > maxMessages {
		msgs = msgs[len(msgs)-maxMessages:]
	}
	seen := map[string]bool{}
	paths := []string{}
	for _, m := range msgs {
		for _, a := range m.Attachments {
			p := strings.TrimSpace(a.FilePath)
			if p == "" || seen[p] || !strings.HasPrefix(a.MimeType, "image/") {
				continue
			}
			seen[p] = true
			paths = append(paths, p)
			if maxImages > 0 && len(paths) >= maxImages {
				return paths
			}
		}
	}
	return paths
}

func hasMessageAttachments(msgs []store.TicketMessage, limit int) bool {
	if len(msgs) > limit {
		msgs = msgs[len(msgs)-limit:]
	}
	for _, m := range msgs {
		if len(m.Attachments) > 0 {
			return true
		}
	}
	return false
}

func buildAnalystPrompt(t *store.Ticket, cfg settings.BusinessSettings, plan *store.Plan, msgs []store.TicketMessage, instruction string, updatePlan bool) string {
	var b strings.Builder
	b.WriteString("你在 BugFlow 中作为只读分析师处理一张禅道 Bug 工单。\n\n")
	b.WriteString(fmt.Sprintf("## Bug 信息\n- 禅道 Bug ID: %d\n- 标题: %s\n- 优先级: P%d\n- 严重度: %d\n- 禅道状态: %s\n- 指派: %s\n- 来源: %s\n\n", t.ZentaoBugID, t.Title, t.Priority, t.Severity, t.ZentaoStatus, t.AssignedTo, t.SourceURL))
	b.WriteString("## Bug 描述（Markdown）\n")
	if strings.TrimSpace(t.DescriptionMD) == "" {
		b.WriteString("（暂无描述，请将其视为重大缺失信息）\n")
	} else {
		b.WriteString(truncateRunes(t.DescriptionMD, 16000) + "\n")
	}
	b.WriteString("\n## 项目根目录\n")
	b.WriteString(cfg.ProjectRoot + "\n")
	b.WriteString("你可以使用只读工具（read/grep/find/ls）查看该目录源码；禁止修改任何文件。\n")
	if len(msgs) > 0 {
		b.WriteString("\n## 讨论记录（最近）\n")
		b.WriteString(formatMessages(msgs, 12))
		if hasMessageAttachments(msgs, 12) {
			b.WriteString("说明：讨论记录中的图片附件已随本轮运行作为多模态图片附件提供，同时给出了本地路径，必要时可用 read 工具重新查看。\n")
		}
	}
	if plan != nil {
		b.WriteString(fmt.Sprintf("\n## 当前计划草稿 v%d（状态: %s）\n%s\n", plan.Version, plan.Status, truncateRunes(plan.ContentMD, 14000)))
	}
	b.WriteString("\n## 本轮任务\n")
	if updatePlan {
		b.WriteString(instruction)
		if strings.TrimSpace(instruction) == "" {
			b.WriteString("请基于以上 Bug 信息、讨论记录与当前草稿，输出一份完整、可执行、范围受控的更新修复计划。")
		}
		b.WriteString("\n\n请把完整的新版修复计划 Markdown 放在 ```bugflow-plan 代码块中（只放一个），代码块外可简要说明修改点与仍需人工确认的问题。\n")
	} else {
		if strings.TrimSpace(instruction) != "" {
			b.WriteString("人工指示：" + instruction + "\n\n")
		}
		b.WriteString("请基于 Bug 描述、已有讨论与必要的只读源码核对：\n1. 明确指出仍缺失、会影响实现的关键信息（如果存在），向人工提出具体问题；\n2. 如果信息足够，给出修复方案与验证要点；\n3. 如需形成正式计划草稿，请把完整计划放在 ```bugflow-plan 代码块中。\n用中文简洁回复。\n")
	}
	return b.String()
}

func buildWorkerPrompt(t *store.Ticket, cfg settings.BusinessSettings, alloc *lease.Allocation, plan *store.Plan, msgs []store.TicketMessage, kind, userInput, lastError string) string {
	var b strings.Builder
	b.WriteString("你正在 BugFlow 的隔离工作区中执行一张禅道 Bug 工单。\n\n")
	b.WriteString(fmt.Sprintf("## Bug 信息\n- 禅道 Bug ID: %d\n- 标题: %s\n- 优先级: P%d\n- 严重度: %d\n- 来源: %s\n\n", t.ZentaoBugID, t.Title, t.Priority, t.Severity, t.SourceURL))
	b.WriteString("## Bug 描述（Markdown）\n")
	if strings.TrimSpace(t.DescriptionMD) == "" {
		b.WriteString("（无描述）\n")
	} else {
		b.WriteString(truncateRunes(t.DescriptionMD, 16000) + "\n")
	}
	if len(msgs) > 0 {
		b.WriteString("\n## 讨论记录（最近）\n")
		b.WriteString(formatMessages(msgs, 10))
		if hasMessageAttachments(msgs, 10) {
			b.WriteString("说明：讨论记录中的图片附件已随本轮运行作为多模态图片附件提供，同时给出了本地路径，必要时可用 read 工具重新查看。\n")
		}
	}
	if plan != nil {
		b.WriteString(fmt.Sprintf("\n## 已批准修复计划（v%d，不可变输入）\n%s\n", plan.Version, truncateRunes(plan.ContentMD, 14000)))
	}
	ctxObj := gitops.Context{
		Root: cfg.ProjectRoot, Slug: alloc.Slug, Branch: alloc.Branch, Worktree: alloc.Worktree, DBName: alloc.DBName,
		BugID: t.ZentaoBugID, BugTitle: t.Title, Slot: alloc.Slot, PreviewPort: alloc.PreviewPort, BackendPort: alloc.BackendPort,
	}
	commitMsg := gitops.RenderCommitMessage(cfg.CommitMessageTemplate, ctxObj)
	evidenceDir := gitops.RenderTemplate(cfg.EvidenceDirTemplate, ctxObj)
	b.WriteString("\n## 分配给你的资源（仅可使用这些）\n")
	b.WriteString(fmt.Sprintf("- 隔离 worktree: %s\n- 分支: %s\n- 预览端口: %d（监听 0.0.0.0）\n- 后端端口: %d\n- 专属数据库名: %s\n- 验收预览 URL: %s\n- 验收材料目录: %s\n", alloc.Worktree, alloc.Branch, alloc.PreviewPort, alloc.BackendPort, alloc.DBName, alloc.PreviewURL, evidenceDir))
	b.WriteString(fmt.Sprintf("- 提交信息格式（必须遵守）: %s\n", commitMsg))
	b.WriteString("\n## 执行要求\n")
	b.WriteString("1. 只在上述隔离 worktree 内修改代码，不修改主工作区；不要操作其它槽位、主库或共享数据库。\n")
	b.WriteString("2. 遵循仓库内已有的开发约定（如果存在 AGENTS.md 则阅读；不存在则直接依据源码与 Bug 描述实现）；完成修复后执行必要的静态检查、测试与冒烟验证。\n")
	b.WriteString(fmt.Sprintf("3. 把改动提交到分支 %s，提交信息严格使用：%s；不能留下未提交改动。\n", alloc.Branch, commitMsg))
	if cfg.RuntimeMode == "container" {
		b.WriteString(fmt.Sprintf("4. 按下方「容器运行模式」构建产物并通过平台 runtime helper 启动/重启预览容器，验证 http://%s:%d 可访问（禁止 localhost）。\n", previewHost(alloc.PreviewURL), alloc.PreviewPort))
	} else {
		b.WriteString(fmt.Sprintf("4. 使用分配端口 %d 启动预览服务并保持运行；验证 http://%s:%d 可访问（禁止 localhost）。\n", alloc.PreviewPort, previewHost(alloc.PreviewURL), alloc.PreviewPort))
	}
	b.WriteString(fmt.Sprintf("5. 在 %s 写入验收材料（如 qa/result.md），不要删除该目录。\n", evidenceDir))
	b.WriteString("6. 如果缺少关键信息无法继续，不要臆测：在最终结果块中返回 status=needs_input 并在 questions 中列出问题。\n")
	if cfg.RuntimeMode == "container" {
		b.WriteString("\n## 容器运行模式（平台已统一切换，务必遵守）\n")
		b.WriteString("- 代码修改、构建、测试均在宿主机当前 worktree 内完成（可复用宿主机的 JDK/Maven/Node 工具链）。\n")
		b.WriteString("- 禁止使用旧版 scripts/slug up/frontend 启动宿主机 systemd 服务；服务必须由平台容器运行。\n")
		backendRepo := strings.Split(strings.TrimPrefix(strings.TrimSpace(cfg.ContainerJarPath), "./"), "/")[0]
		frontendRepo := strings.Split(strings.TrimPrefix(strings.TrimSpace(cfg.ContainerDistPath), "./"), "/")[0]
		b.WriteString(fmt.Sprintf("- 后端构建：在 %s/%s 目录执行 `%s`；产物路径：%s\n", alloc.Worktree, backendRepo, strings.Join(cfg.BuildBackendCommand, " "), cfg.ContainerJarPath))
		b.WriteString(fmt.Sprintf("- 前端构建：在 %s/%s 目录执行 `%s`；产物路径：%s\n", alloc.Worktree, frontendRepo, strings.Join(cfg.BuildFrontendCommand, " "), cfg.ContainerDistPath))
		b.WriteString(fmt.Sprintf("- 构建完成后执行：\"$BUGFLOW_PLATFORM_BIN\" runtime -config \"$BUGFLOW_PLATFORM_CONFIG\" -ticket %d restart\n", t.ID))
		b.WriteString(fmt.Sprintf("- 容器启动后验证 http://%s:%d 可访问；之后每次修改构建产物需再次执行上述 restart 命令。\n", previewHost(alloc.PreviewURL), alloc.PreviewPort))
		b.WriteString("- 容器将 worktree 只读挂载，数据库/Redis key 前缀按工单隔离；不要操作其它容器、主库或其它槽位资源。\n")
	}
	switch kind {
	case "worker_resume":
		if strings.TrimSpace(userInput) != "" {
			b.WriteString("\n## 人工补充信息（请据此继续）\n" + truncateRunes(userInput, 6000) + "\n")
		}
		b.WriteString("\n请在同一会话、同一 worktree 中继续完成修复，保持预览运行并再次输出最终结果块。\n")
	case "worker_fix":
		if strings.TrimSpace(userInput) != "" {
			b.WriteString("\n## 人工验收退回意见（必须逐项处理）\n" + truncateRunes(userInput, 6000) + "\n")
		}
		b.WriteString("\n请在同一会话、同一 worktree 中修复上述问题，重新测试并更新预览，再次输出最终结果块。\n")
	case "worker_retry":
		if strings.TrimSpace(lastError) != "" {
			b.WriteString("\n## 上一次失败原因\n" + truncateRunes(lastError, 3000) + "\n")
		}
		if t.LastFailureStage == "merge" {
			base := cfg.BaseBranch
			b.WriteString("\n## 本轮特殊任务：解决验收合并冲突并重新提交\n")
			b.WriteString("上一次验收合并因分支与基线冲突而失败（已安全 abort，主工作区未被改动）。请在隔离 worktree 内完成：\n")
			b.WriteString(fmt.Sprintf("1. 不要修改主工作区、不要直接合并/推送主仓库基线分支；所有解决冲突操作都在当前 worktree 分支 %s 上完成。\n", alloc.Branch))
			b.WriteString(fmt.Sprintf("2. 在每个子仓库先执行 git fetch origin，查看当前分支、git status 与 git log --oneline --decorate -8，确认本地基线分支 %s 与 origin/%s 的关系：若本地 %s 仅落后于 origin/%s，则 rebase 到 origin/%s；否则 rebase 到本地 %s（包含其它已合并工单改动）。\n", base, base, base, base, base, base))
			b.WriteString("3. 逐个解决冲突文件：保留基线已有改动（其它已合并需求）和本工单的有效改动，不能简单丢弃任何一方；解决后 git add 冲突文件并执行 git rebase --continue，直到 rebase 完整结束且 git status 干净。\n")
			b.WriteString(fmt.Sprintf("4. 保持工作区干净并确认分支最新提交主题符合格式：%s（rebase 会保留原提交信息；不要新增不符合模板的 merge 提交）。\n", commitMsg))
			b.WriteString("5. 重新执行相关编译/测试，确认修复功能仍正常，必要时重启预览服务并保持端口监听，再次输出最终结果块。\n")
		} else {
			b.WriteString("\n请检查当前 worktree 状态并继续完成修复，必要时清理残留预览进程后重启，再次输出最终结果块。\n")
		}
	default:
		b.WriteString("\n请开始分析、实现、自测、提交并启动预览，最终输出规定格式的 bugflow-result 代码块。\n")
	}
	b.WriteString("\n## 最终回复协议\n最后一块必须是：\n```bugflow-result\n{\"status\":\"ready_for_acceptance|needs_input|failed\",\"summary\":\"...\",\"preview_url\":\"" + alloc.PreviewURL + "\",\"ports\":[" + fmt.Sprintf("%d,%d", alloc.PreviewPort, alloc.BackendPort) + "],\"db_name\":\"" + alloc.DBName + "\",\"tests\":[\"...\"],\"questions\":[]}\n```\n")
	return b.String()
}

func previewHost(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return u.Hostname()
}

func envForRun(role, kind string, cfg settings.BusinessSettings, t *store.Ticket, alloc *lease.Allocation, commitMsg, evidenceDir string) []string {
	env := []string{
		"BUGFLOW_RUN_ROLE=" + role,
		"BUGFLOW_RUN_KIND=" + kind,
		"BUGFLOW_TICKET_ID=" + fmt.Sprintf("%d", t.ID),
		"BUGFLOW_BUG_ID=" + fmt.Sprintf("%d", t.ZentaoBugID),
		"BUGFLOW_BUG_TITLE=" + t.Title,
		"BUGFLOW_PROJECT_ROOT=" + cfg.ProjectRoot,
		"BUGFLOW_COMMIT_MSG=" + commitMsg,
		"BUGFLOW_EVIDENCE_DIR=" + evidenceDir,
	}
	if alloc != nil {
		env = append(env,
			"BUGFLOW_SLUG="+alloc.Slug,
			"BUGFLOW_BRANCH="+alloc.Branch,
			"BUGFLOW_WORKTREE="+alloc.Worktree,
			"BUGFLOW_DB="+alloc.DBName,
			"BUGFLOW_SLOT="+fmt.Sprintf("%d", alloc.Slot),
			"BUGFLOW_PREVIEW_PORT="+fmt.Sprintf("%d", alloc.PreviewPort),
			"BUGFLOW_BACKEND_PORT="+fmt.Sprintf("%d", alloc.BackendPort),
			"BUGFLOW_LAN_IP="+previewHost(alloc.PreviewURL),
			"BUGFLOW_PREVIEW_URL="+alloc.PreviewURL,
		)
	}
	return env
}

func marshalString(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// roleLabel returns Chinese display name.
func roleLabel(role string) string {
	if role == "analyst" {
		return "分析师"
	}
	return "Worker"
}

// ticketStatusLabel safely resolves a status label.
func ticketStatusLabel(status string) string {
	if l, ok := ticket.StatusLabels[status]; ok {
		return l
	}
	return status
}
