package runner

import (
	"context"
	"fmt"
	"strings"
	"time"

	"bugflow/internal/gitops"
	"bugflow/internal/settings"
	"bugflow/internal/store"
	"bugflow/internal/ticket"
)

// AcceptTicket moves awaiting_acceptance -> merging and starts merge/push async.
func (s *Service) AcceptTicket(ticketID int64, actor, note string) (*store.Ticket, error) {
	t, err := s.tickets.BeginMerge(ticketID, actor, note)
	if err != nil {
		return nil, err
	}
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		s.mergeWorker(ticketID, actor)
	}()
	return t, nil
}

// RetryTicket retries a failed ticket either by merge or by worker.
func (s *Service) RetryTicket(ticketID int64, actor, mode string) (*store.Ticket, error) {
	t, err := s.st.GetTicket(ticketID)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, store.ErrNotFound
	}
	if t.Status != ticket.StatusFailed {
		return nil, ticket.Conflict("只有失败状态可以重试（当前：%s）", ticketStatusLabel(t.Status))
	}
	if mode == "" || mode == "auto" {
		if t.LastFailureStage == "merge" && t.Worktree != "" {
			if isMergeConflictError(t.LastError) {
				mode = "worker"
			} else {
				mode = "merge"
			}
		} else {
			mode = "worker"
		}
	}
	switch mode {
	case "merge":
		if t.Worktree == "" || t.Branch == "" {
			return nil, ticket.Conflict("该工单没有可重试合并的工作区/分支，请重试 Worker 或取消")
		}
		t2, err := s.tickets.Transition(ticketID, ticket.StatusMerging, actor, "retry_merge", "人工重试合并推送（已推送仓库不会重复推送）", map[string]any{"previous_error": t.LastError})
		if err != nil {
			return nil, err
		}
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			s.mergeWorker(ticketID, actor)
		}()
		return t2, nil
	case "worker":
		note := "人工重试任务，重新进入派单队列"
		if t.LastFailureStage == "merge" && isMergeConflictError(t.LastError) {
			note = "派发 Worker 在隔离 worktree 中解决合并冲突、rebase 到基线并重新提交"
		}
		t2, err := s.tickets.Transition(ticketID, ticket.StatusQueued, actor, "retry", note, map[string]any{"previous_error": t.LastError, "previous_stage": t.LastFailureStage})
		if err != nil {
			return nil, err
		}
		s.Wake()
		return t2, nil
	default:
		return nil, ticket.ValidationError{Msg: "mode 只能是 auto、worker 或 merge"}
	}
}

func isMergeConflictError(msg string) bool {
	if strings.Contains(msg, "主仓库基线分支与远端") {
		return false
	}
	m := strings.ToLower(msg)
	return strings.Contains(m, "合并冲突") || strings.Contains(m, "conflict")
}

func (s *Service) failMerge(ticketID int64, actor, errMsg string) {
	_, _ = s.tickets.MarkFailed(ticketID, actor, "merge", errMsg, "merge_failed", "合并推送失败："+truncateRunes(errMsg, 260))
}

func (s *Service) mergeWorker(ticketID int64, actor string) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	t, err := s.st.GetTicket(ticketID)
	if err != nil || t == nil || t.Status != ticket.StatusMerging {
		return
	}
	cfg := s.sm.Get()
	infos, err := gitops.CollectRepoInfos(ctx, cfg, t.Worktree, t.Branch)
	if err != nil {
		s.failMerge(ticketID, actor, "无法检查分支提交: "+err.Error())
		return
	}
	ms := gitops.ParseMergeState(t.MergeStateJSON)
	changed := []gitops.RepoInfo{}
	for _, info := range infos {
		if !info.Exists {
			continue
		}
		if !info.IsGit {
			s.failMerge(ticketID, actor, fmt.Sprintf("仓库 %s 的 worktree 不是 git 仓库", info.Repo))
			return
		}
		if info.Error != "" {
			s.failMerge(ticketID, actor, fmt.Sprintf("仓库 %s 状态异常: %s", info.Repo, info.Error))
			return
		}
		if info.Dirty {
			s.failMerge(ticketID, actor, fmt.Sprintf("仓库 %s 存在 %d 个未提交改动，验收合并前必须提交干净", info.Repo, info.DirtyFiles))
			return
		}
		prev := ms.Repos[info.Repo]
		hasMergeProgress := prev != nil && (prev.Merged || prev.Pushed)
		// A repo that was already merged locally has Ahead == 0 because its
		// feature branch is now an ancestor of the baseline. Keep it in the
		// retry set so a failed push can still be retried (or skipped when
		// already pushed).
		if info.Ahead > 0 || hasMergeProgress {
			changed = append(changed, info)
		}
	}
	if len(changed) == 0 {
		s.failMerge(ticketID, actor, "分支相对基线没有提交，无法验收合并")
		return
	}
	// Validate commit message template on the tip commit of each repo that
	// still has branch commits to merge. Repos being retried for a push-only
	// step already passed validation (their branch tip is in the baseline).
	for _, info := range changed {
		if info.Ahead == 0 {
			continue
		}
		subject := gitops.LatestCommitSubject(info)
		if err := gitops.CommitSubjectMatches(cfg.CommitMessageTemplate, subject, t.ZentaoBugID, t.Title); err != nil {
			s.failMerge(ticketID, actor, fmt.Sprintf("仓库 %s 的提交信息不合规：%v", info.Repo, err))
			return
		}
	}
	_, _ = s.st.AddTicketEvent(ticketID, "merge_validated", fmt.Sprintf("合并前校验通过：%d 个子仓库待合并/推送且提交信息符合模板", len(changed)), "{}", actor)
	resultSummary := map[string]any{}
	for _, info := range changed {
		// Abort if ticket was cancelled while merging.
		if cur, _ := s.st.GetTicket(ticketID); cur == nil || cur.Status != ticket.StatusMerging {
			if cur != nil {
				_, _ = s.st.AddTicketEvent(ticketID, "merge_aborted", "工单状态已变化，中止后续仓库合并", "{}", "system")
			}
			return
		}
		ctxObj := gitops.Context{
			Root: cfg.ProjectRoot, Slug: t.Slug, Branch: t.Branch, Worktree: t.Worktree, DBName: t.DBName,
			BugID: t.ZentaoBugID, BugTitle: t.Title, Slot: t.Slot, Repo: info.Repo,
		}
		commitMsg := gitops.RenderCommitMessage(cfg.CommitMessageTemplate, ctxObj)
		prev := ms.Repos[info.Repo]
		res := gitops.MergeAndPush(ctx, cfg, info.Repo, t.Branch, commitMsg, prev)
		ms.Repos[info.Repo] = res
		_ = s.st.UpdateTicketMergeState(ticketID, ms.Encode())
		detail := map[string]any{
			"repo": info.Repo, "branch": t.Branch, "before_sha": res.BeforeSHA, "after_sha": res.AfterSHA,
			"merged": res.Merged, "pushed": res.Pushed, "skipped": res.Skipped, "push_output": res.PushOutput, "error": res.Error,
		}
		if res.Error != "" {
			_, _ = s.st.AddTicketEvent(ticketID, "merge_repo_failed", fmt.Sprintf("仓库 %s 合并/推送失败：%s", info.Repo, truncateRunes(res.Error, 300)), marshalString(detail), "system")
			s.failMerge(ticketID, actor, res.Error)
			return
		}
		msg := fmt.Sprintf("仓库 %s 合并推送成功（%s → %s）", info.Repo, shortSHA(res.BeforeSHA), shortSHA(res.AfterSHA))
		if res.Skipped {
			msg = fmt.Sprintf("仓库 %s 已在之前成功推送，跳过重复推送", info.Repo)
		}
		_, _ = s.st.AddTicketEvent(ticketID, "merge_repo", msg, marshalString(detail), "system")
		resultSummary[info.Repo] = detail
	}

	evidence := s.buildAcceptanceEvidence(t, cfg, changed, ms)
	if _, err := s.tickets.Transition(ticketID, ticket.StatusMerged, actor, "merge_succeeded",
		fmt.Sprintf("合并推送成功：%d 个仓库", len(changed)), map[string]any{"repos": resultSummary}); err != nil {
		return
	}
	// Trigger resource cleanup after merge (keeps .workflow/changes/<slug>).
	s.leases.TriggerCleanup(ticketID, evidence)
}

func shortSHA(s string) string {
	if len(s) > 10 {
		return s[:10]
	}
	return s
}

func (s *Service) buildAcceptanceEvidence(t *store.Ticket, cfg settings.BusinessSettings, infos []gitops.RepoInfo, ms *gitops.MergeState) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("# Bug #%d 验收记录\n\n", t.ZentaoBugID))
	b.WriteString(fmt.Sprintf("- 标题: %s\n- slug: %s\n- 分支: %s\n- worktree: %s\n- 端口: %s\n- 数据库: %s\n", t.Title, t.Slug, t.Branch, t.Worktree, t.PortsJSON, t.DBName))
	b.WriteString(fmt.Sprintf("- 验收人: %s\n- 验收时间: %s\n- 预览 URL: %s\n", t.AcceptedBy, t.AcceptedAt, t.PreviewURL))
	b.WriteString("\n## 提交记录\n")
	for _, info := range infos {
		b.WriteString(fmt.Sprintf("\n### %s\n", info.Repo))
		for _, c := range info.Commits {
			b.WriteString(fmt.Sprintf("- `%s` %s (%s, %s)\n", c.SHA, c.Subject, c.Author, c.Date))
		}
		if info.DiffStat != "" {
			b.WriteString("\n```\n" + info.DiffStat + "\n```\n")
		}
	}
	b.WriteString("\n## 合并与推送\n")
	for repo, st := range ms.Repos {
		b.WriteString(fmt.Sprintf("- %s: before=%s after=%s merged=%v pushed=%v\n", repo, st.BeforeSHA, st.AfterSHA, st.Merged, st.Pushed))
	}
	// Latest worker result evidence
	runs, _ := s.st.ListRunsByTicket(t.ID, 20)
	for _, r := range runs {
		if r.Role == "worker" && r.ResultJSON != "" {
			b.WriteString("\n## Worker 测试证据\n")
			b.WriteString("```json\n" + r.ResultJSON + "\n```\n")
			break
		}
	}
	b.WriteString("\n> 本文件由 BugFlow 自动生成，用于保留 `.workflow/changes/<slug>/` 验收材料。\n")
	return b.String()
}
