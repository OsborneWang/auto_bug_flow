package runner

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"bugflow/internal/agent"
	"bugflow/internal/gitops"
	"bugflow/internal/lease"
	"bugflow/internal/notify"
	"bugflow/internal/store"
	"bugflow/internal/ticket"
)

func (s *Service) newActiveRun(run *store.Run, t *store.Ticket, profile *store.Profile, alloc *lease.Allocation) *activeRun {
	ar := &activeRun{svc: s, run: run, ticket: t, profile: profile, alloc: alloc}
	ar.parser = agent.NewStreamParser(agent.StreamCallbacks{
		OnTextDelta: func(delta string) {
			s.emitOutput(ar, map[string]any{"stream": "text", "delta": delta})
		},
		OnThinkingDelta: func(delta string) {
			s.emitOutput(ar, map[string]any{"stream": "thinking", "delta": delta})
		},
		OnToolStart: func(a agent.ToolAction) {
			s.emitOutput(ar, map[string]any{"stream": "tool_start", "action": a})
		},
		OnToolEnd: func(a agent.ToolAction) {
			s.emitOutput(ar, map[string]any{"stream": "tool_end", "action": a})
		},
		OnAssistant: func(o agent.AssistantObservation) {
			s.emitOutput(ar, map[string]any{"stream": "assistant", "model": o.Model, "provider": o.Provider, "thinking_level": o.ThinkingLevel})
		},
		OnStatus: func(st string) {
			s.emitOutput(ar, map[string]any{"stream": "status", "status": st})
		},
	})
	return ar
}

func (ar *activeRun) setCancelReason(reason string) {
	ar.mu.Lock()
	ar.reason = reason
	ar.mu.Unlock()
}

func (ar *activeRun) getCancelReason() string {
	ar.mu.Lock()
	defer ar.mu.Unlock()
	return ar.reason
}

func (ar *activeRun) setTimedOut() {
	ar.mu.Lock()
	ar.timedOut = true
	ar.mu.Unlock()
}

func (ar *activeRun) isTimedOut() bool {
	ar.mu.Lock()
	defer ar.mu.Unlock()
	return ar.timedOut
}

func (ar *activeRun) kill() {
	if ar.run != nil && ar.run.PID > 0 {
		lease.KillProcessGroup(ar.run.PID)
	}
}

func (ar *activeRun) appendStderr(s string) {
	ar.stderrMu.Lock()
	if ar.stderr.Len() < 128*1024 {
		ar.stderr.WriteString(s)
	}
	ar.stderrMu.Unlock()
}

func (ar *activeRun) stderrString() string {
	ar.stderrMu.Lock()
	defer ar.stderrMu.Unlock()
	return ar.stderr.String()
}

// launchWorker freezes the profile, builds the prompt and starts the worker process.
// workerToolPath ensures Worker Pi can find project toolchains even when
// launched by systemd with a minimal user PATH.
func workerToolPath() string {
	home, _ := os.UserHomeDir()
	extras := []string{
		filepath.Join(home, ".local/share/fnm/aliases/default/bin"),
		filepath.Join(home, ".sdkman/candidates/maven/current/bin"),
		filepath.Join(home, ".sdkman/candidates/java/current/bin"),
		filepath.Join(home, ".local/bin"),
	}
	seen := map[string]bool{}
	out := []string{}
	for _, p := range append(extras, strings.Split(os.Getenv("PATH"), ":")...) {
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return strings.Join(out, ":")
}

func (s *Service) launchWorker(t *store.Ticket, alloc *lease.Allocation, kind, userInput, actor string) (*store.Run, error) {
	cfg := s.sm.Get()
	profile, err := s.requireDefaultProfile("worker")
	if err != nil {
		_, _ = s.tickets.MarkFailed(t.ID, actor, "profile", err.Error(), "run_failed", "Worker Profile 不可用："+err.Error())
		return nil, err
	}
	var plan *store.Plan
	if t.PlanApprovedID != 0 {
		plan, _ = s.st.GetPlan(t.ID, t.PlanApprovedID)
	}
	if plan == nil {
		plan, _ = s.st.GetApprovedPlan(t.ID)
	}
	msgs, _ := s.st.ListMessages(t.ID)
	prompt := buildWorkerPrompt(t, cfg, alloc, plan, msgs, kind, userInput, t.LastError)
	sessionID := t.WorkerSessionID
	if sessionID == "" {
		sessionID = alloc.WorkerSession
	}
	if sessionID == "" {
		sessionID = fmt.Sprintf("bf-t%d-w-%s", t.ID, randomToken(4))
	}
	_ = s.st.UpdateTicketSessionID(t.ID, "worker", sessionID)
	t.WorkerSessionID = sessionID
	portsJSON, _ := json.Marshal([]int{alloc.PreviewPort, alloc.BackendPort})
	run := &store.Run{
		TicketID:        t.ID,
		Role:            "worker",
		Kind:            kind,
		ProfileID:       profile.ID,
		ProfileName:     profile.Name,
		ProfileSnapshot: profile.SnapshotJSON(),
		SessionID:       sessionID,
		Status:          "starting",
		PreviewURL:      alloc.PreviewURL,
		PortsJSON:       string(portsJSON),
		Worktree:        alloc.Worktree,
		Branch:          alloc.Branch,
		Slot:            alloc.Slot,
		Prompt:          prompt,
	}
	if _, err := s.st.CreateRun(run); err != nil {
		return nil, err
	}
	runDir := fmt.Sprintf("%s/runs/%d", s.cfg.DataDir, run.ID)
	run.EventsFile = runDir + "/events.jsonl"
	run.LogFile = runDir + "/stderr.log"
	_ = s.st.UpdateRun(run)

	ctxObj := gitops.Context{
		Root: cfg.ProjectRoot, Slug: alloc.Slug, Branch: alloc.Branch, Worktree: alloc.Worktree, DBName: alloc.DBName,
		BugID: t.ZentaoBugID, BugTitle: t.Title, Slot: alloc.Slot, PreviewPort: alloc.PreviewPort, BackendPort: alloc.BackendPort,
	}
	commitMsg := gitops.RenderCommitMessage(cfg.CommitMessageTemplate, ctxObj)
	evidenceDir := gitops.RenderTemplate(cfg.EvidenceDirTemplate, ctxObj)
	envList := envForRun("worker", kind, cfg, t, alloc, commitMsg, evidenceDir)
	envList = append(envList, "PATH="+workerToolPath())
	if exePath, err := os.Executable(); err == nil {
		envList = append(envList, "BUGFLOW_PLATFORM_BIN="+exePath)
	}
	if s.cfg.ConfigPath != "" {
		envList = append(envList, "BUGFLOW_PLATFORM_CONFIG="+s.cfg.ConfigPath)
	}
	exe, args, env, berr := s.profiles.BuildCommand(profile, agent.BuildOptions{
		SessionID:    sessionID,
		SessionDir:   filepath.Join(s.cfg.DataDir, "sessions"),
		Prompt:       prompt,
		GlobalPrompt: cfg.WorkerSystemPrompt,
		Env:          envList,
		ImagePaths:   recentImagePaths(msgs, 4, 8),
	})
	if berr != nil {
		s.failRunLaunch(t, run, "构建 Worker 命令失败: "+berr.Error(), actor)
		return nil, berr
	}
	if st, serr := os.Stat(alloc.Worktree); serr != nil || !st.IsDir() {
		msg := "隔离工作区目录不存在: " + alloc.Worktree
		s.failRunLaunch(t, run, msg, actor)
		return nil, errors.New(msg)
	}
	ar := s.newActiveRun(run, t, profile, alloc)
	if err := s.startProcess(ar, exe, args, alloc.Worktree, env); err != nil {
		s.failRunLaunch(t, run, "启动 Worker 进程失败: "+err.Error(), actor)
		return nil, err
	}
	return run, nil
}

func (s *Service) failRunLaunch(t *store.Ticket, run *store.Run, msg, actor string) {
	run.Status = "failed"
	run.Error = msg
	run.EndedAt = store.Now()
	_ = s.st.UpdateRun(run)
	s.publishRunUpdated(run)
	if t != nil {
		_, _ = s.st.AddTicketEvent(t.ID, "run_failed", "Worker 启动失败："+msg, "{}", "system")
		_, _ = s.tickets.MarkFailed(t.ID, actor, "worker", msg, "run_failed", "Worker 启动失败："+truncateRunes(msg, 200))
	}
}

// startProcess launches the OS process in its own process group, wires JSONL
// readers, and waits for completion.
func (s *Service) startProcess(ar *activeRun, exe string, args []string, cwd string, env []string) error {
	run := ar.run
	cfg := s.sm.Get()
	if st, err := os.Stat(cwd); err != nil || !st.IsDir() {
		return fmt.Errorf("工作目录不存在: %s", cwd)
	}
	if err := os.MkdirAll(filepath.Dir(run.EventsFile), 0o750); err != nil {
		return err
	}
	eventsF, err := os.OpenFile(run.EventsFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	logF, err := os.OpenFile(run.LogFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		eventsF.Close()
		return err
	}
	cmd := exec.Command(exe, args...)
	cmd.Dir = cwd
	cmd.Env = env
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		eventsF.Close()
		logF.Close()
		return err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		eventsF.Close()
		logF.Close()
		return err
	}
	if err := cmd.Start(); err != nil {
		eventsF.Close()
		logF.Close()
		return err
	}
	ar.cmd = cmd
	ar.eventsF = eventsF
	ar.logF = logF
	now := store.Now()
	pid := cmd.Process.Pid
	run.Status = "running"
	run.PID = pid
	run.PGID = pid
	run.StartedAt = now
	run.HeartbeatAt = now
	_ = s.st.UpdateRun(run)
	if ar.alloc != nil && ar.alloc.Slot > 0 {
		s.leases.AttachRun(ar.alloc.Slot, run.ID, pid)
	}
	if ar.ticket != nil {
		_, _ = s.st.AddTicketEvent(ar.ticket.ID, "run_started", fmt.Sprintf("%s 运行开始（#%d，PID %d，%s）", roleLabel(run.Role), run.ID, pid, run.Kind), "{}", "system")
		s.tickets.PublishTicket(ar.ticket)
	}
	s.mu.Lock()
	s.active[run.ID] = ar
	s.mu.Unlock()
	s.publishRunUpdated(run)
	s.emitOutput(ar, map[string]any{"stream": "status", "status": "started", "pid": pid})

	timeoutMin := cfg.WorkerTimeoutMinutes
	if run.Role == "analyst" {
		timeoutMin = cfg.AnalystTimeoutMinutes
	}
	if timeoutMin <= 0 {
		timeoutMin = 60
	}
	ar.timer = time.AfterFunc(time.Duration(timeoutMin)*time.Minute, func() {
		ar.setTimedOut()
		s.emitOutput(ar, map[string]any{"stream": "status", "status": "timeout", "message": fmt.Sprintf("运行超过 %d 分钟，正在终止", timeoutMin)})
		ar.kill()
	})

	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); s.readStdout(ar, stdout) }()
	go func() { defer wg.Done(); s.readStderr(ar, stderr) }()
	go func() {
		wg.Wait()
		exitCode := -1
		if werr := cmd.Wait(); werr != nil {
			if ee, ok := werr.(*exec.ExitError); ok {
				exitCode = ee.ExitCode()
			}
		} else if cmd.ProcessState != nil {
			exitCode = cmd.ProcessState.ExitCode()
		}
		if ar.timer != nil {
			ar.timer.Stop()
		}
		s.finalize(ar, exitCode)
		eventsF.Close()
		logF.Close()
		s.mu.Lock()
		delete(s.active, run.ID)
		s.mu.Unlock()
		s.Wake()
	}()
	return nil
}

func (s *Service) readStdout(ar *activeRun, r io.Reader) {
	br := bufio.NewReaderSize(r, 64*1024)
	for {
		line, err := br.ReadString('\n')
		if len(line) > 0 {
			trimmed := strings.TrimRight(line, "\r\n")
			out := line
			if !strings.HasSuffix(out, "\n") {
				out += "\n"
			}
			if ar.eventsF != nil {
				_, _ = ar.eventsF.WriteString(out)
			}
			ar.parser.HandleLine(trimmed)
		}
		if err != nil {
			break
		}
	}
}

func (s *Service) readStderr(ar *activeRun, r io.Reader) {
	buf := make([]byte, 4096)
	for {
		n, err := r.Read(buf)
		if n > 0 {
			chunk := string(buf[:n])
			if ar.logF != nil {
				_, _ = ar.logF.WriteString(chunk)
			}
			ar.appendStderr(chunk)
		}
		if err != nil {
			break
		}
	}
}

func (s *Service) findSessionFile(dataDir, sessionID string) string {
	if sessionID == "" {
		return ""
	}
	dir := filepath.Join(dataDir, "sessions")
	var candidates []string
	_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		name := d.Name()
		if !strings.HasSuffix(name, ".jsonl") {
			return nil
		}
		if strings.Contains(name, sessionID) {
			candidates = append(candidates, path)
			return nil
		}
		f, ferr := os.Open(path)
		if ferr != nil {
			return nil
		}
		line, _ := bufio.NewReader(f).ReadString('\n')
		f.Close()
		var hdr struct {
			Type string `json:"type"`
			ID   string `json:"id"`
		}
		if json.Unmarshal([]byte(strings.TrimSpace(line)), &hdr) == nil && hdr.Type == "session" && hdr.ID == sessionID {
			candidates = append(candidates, path)
		}
		return nil
	})
	if len(candidates) == 0 {
		return ""
	}
	best := candidates[0]
	var bestMod time.Time
	for _, c := range candidates {
		if st, err := os.Stat(c); err == nil {
			if bestMod.IsZero() || st.ModTime().After(bestMod) {
				best = c
				bestMod = st.ModTime()
			}
		}
	}
	return best
}

func cancelReasonText(reason string) string {
	switch reason {
	case "terminated":
		return "用户终止 Worker"
	case "cancelled":
		return "工单已取消，进程已终止"
	default:
		return "进程已终止（" + reason + "）"
	}
}

func (s *Service) finalize(ar *activeRun, exitCode int) {
	run := ar.run
	parser := ar.parser
	run.ExitCode = exitCode
	run.EndedAt = store.Now()
	run.HeartbeatAt = run.EndedAt
	run.FinalText = parser.FinalText
	run.ResultRaw = parser.FinalText
	run.SessionFile = s.findSessionFile(s.cfg.DataDir, run.SessionID)
	provider, model := agent.SplitModel(ar.profile.Model)
	ver := agent.VerifyRun(agent.VerifyInput{
		Runtime:          ar.profile.Runtime,
		ExpectedProvider: provider,
		ExpectedModel:    model,
		ExpectedThinking: ar.profile.Thinking,
		SessionID:        run.SessionID,
		SessionFile:      run.SessionFile,
		Parser:           parser,
		Stderr:           ar.stderrString(),
	})
	run.VerificationJSON = marshalString(ver)
	run.VerificationOK = ver.OK

	reason := ar.getCancelReason()
	if reason != "" {
		run.Status = "killed"
		run.Error = cancelReasonText(reason)
		run.Orphan = false
		_ = s.st.UpdateRun(run)
		s.publishRunUpdated(run)
		if cur, _ := s.st.GetTicket(run.TicketID); cur != nil {
			s.tickets.PublishTicket(cur)
		}
		return
	}
	if run.Role == "analyst" {
		s.finalizeAnalyst(ar, exitCode, ver)
	} else {
		s.finalizeWorker(ar, exitCode, ver)
	}
}

func stderrTail(stderr string, n int) string {
	stderr = strings.TrimSpace(stderr)
	if stderr == "" {
		return ""
	}
	r := []rune(stderr)
	if len(r) > n {
		r = r[len(r)-n:]
	}
	return string(r)
}

func (s *Service) finalizeAnalyst(ar *activeRun, exitCode int, ver agent.Verification) {
	run := ar.run
	t := ar.ticket
	parser := ar.parser
	var errMsg string
	if ar.isTimedOut() {
		errMsg = "分析师运行超时"
	} else if exitCode != 0 {
		errMsg = fmt.Sprintf("分析师进程退出码 %d", exitCode)
		if tail := stderrTail(ar.stderrString(), 400); tail != "" {
			errMsg += "：" + tail
		}
	} else if len(parser.RuntimeErrors) > 0 {
		errMsg = "模型响应错误：" + strings.Join(parser.RuntimeErrors, "; ")
	} else if !ver.OK {
		errMsg = "模型/思考等级核验失败（fail closed）：" + ver.Error
	} else if strings.TrimSpace(parser.FinalText) == "" {
		errMsg = "分析师未返回任何内容"
	}
	if errMsg != "" {
		run.Status = "failed"
		run.Error = errMsg
		_ = s.st.UpdateRun(run)
		s.publishRunUpdated(run)
		if t != nil {
			_, _ = s.st.AddTicketEvent(t.ID, "analyst_failed", "分析师运行失败："+errMsg, "{}", "system")
			notify.Create(s.st, s.bus, "failed", fmt.Sprintf("分析师执行失败：Bug #%d", t.ZentaoBugID), errMsg, t.ID)
			if cur, _ := s.st.GetTicket(t.ID); cur != nil {
				s.tickets.PublishTicket(cur)
			}
		}
		return
	}
	finalText := strings.TrimSpace(parser.FinalText)
	run.Status = "completed"
	run.Error = ""
	_ = s.st.UpdateRun(run)
	if t != nil {
		msg, _ := s.tickets.AddRoleMessage(t.ID, "analyst", finalText, run.ID, "discussion")
		_ = msg
		s.tickets.Event(t, "analyst_run_completed", fmt.Sprintf("分析师完成回复（run #%d）", run.ID), "system", map[string]any{"run_id": run.ID})
		planContent, hasPlan := extractPlanBlock(finalText)
		if run.Kind == "analyst_plan_update" {
			if !hasPlan {
				planContent = finalText
			}
			if plan, _, perr := s.tickets.SavePlanDraft(t.ID, "analyst", planContent); perr != nil {
				s.tickets.Event(t, "plan_auto_save_failed", "分析师更新计划自动保存失败："+perr.Error(), "system", map[string]any{"run_id": run.ID})
			} else {
				s.tickets.Event(t, "plan_saved", fmt.Sprintf("分析师生成计划草稿 v%d", plan.Version), "analyst", map[string]any{"plan_id": plan.ID, "version": plan.Version, "run_id": run.ID})
			}
		} else if hasPlan {
			if plan, _, perr := s.tickets.SavePlanDraft(t.ID, "analyst", planContent); perr == nil {
				s.tickets.Event(t, "plan_saved", fmt.Sprintf("分析师输出计划草稿 v%d", plan.Version), "analyst", map[string]any{"plan_id": plan.ID, "version": plan.Version, "run_id": run.ID})
			}
		}
	}
	s.publishRunUpdated(run)
	if cur, _ := s.st.GetTicket(run.TicketID); cur != nil {
		s.tickets.PublishTicket(cur)
	}
}

func (s *Service) finalizeWorker(ar *activeRun, exitCode int, ver agent.Verification) {
	run := ar.run
	t := ar.ticket
	parser := ar.parser
	if t == nil {
		return
	}
	fail := func(stage, msg string) {
		run.Status = "failed"
		run.Error = msg
		_ = s.st.UpdateRun(run)
		s.publishRunUpdated(run)
		if strings.TrimSpace(parser.FinalText) != "" {
			_, _ = s.tickets.AddRoleMessage(t.ID, "worker", parser.FinalText, run.ID, "report")
		}
		_, _ = s.tickets.MarkFailed(t.ID, "system", stage, msg, "run_failed", "Worker 运行失败："+truncateRunes(msg, 300))
	}
	if ar.isTimedOut() {
		fail("worker", "Worker 运行超时")
		return
	}
	if exitCode != 0 {
		msg := fmt.Sprintf("Worker 进程退出码 %d", exitCode)
		if tail := stderrTail(ar.stderrString(), 500); tail != "" {
			msg += "：" + tail
		}
		fail("worker", msg)
		return
	}
	if len(parser.RuntimeErrors) > 0 {
		fail("worker", "模型响应错误："+strings.Join(parser.RuntimeErrors, "; "))
		return
	}
	if !ver.OK {
		fail("validation", "模型/思考等级核验失败（fail closed）："+ver.Error)
		return
	}
	finalText := strings.TrimSpace(parser.FinalText)
	if finalText == "" {
		fail("worker", "Worker 未输出最终报告")
		return
	}
	// Parse structured result block (tolerant; parse failure still goes to acceptance).
	res, perr := agent.ParseResultBlock(finalText)
	if perr != nil {
		run.ResultParseError = perr.Error()
	} else {
		run.ResultJSON = marshalString(res)
		run.ResultParseError = ""
	}
	previewURL := ""
	portsJSON := ""
	if ar.alloc != nil {
		previewURL = ar.alloc.PreviewURL
		portsJSON = run.PortsJSON
		if portsJSON == "" {
			b, _ := json.Marshal([]int{ar.alloc.PreviewPort, ar.alloc.BackendPort})
			portsJSON = string(b)
		}
	}
	if res != nil {
		if strings.TrimSpace(res.PreviewURL) != "" {
			if verr := gitops.ValidatePreviewURL(res.PreviewURL); verr == nil {
				previewURL = strings.TrimSpace(res.PreviewURL)
			} else {
				_, _ = s.st.AddTicketEvent(t.ID, "result_warning", "Worker 提供的预览链接无效（"+verr.Error()+"），已回退使用槽位预览地址", "{}", "system")
			}
		}
		if len(res.Ports) > 0 {
			b, _ := json.Marshal(res.Ports)
			portsJSON = string(b)
		}
	}
	run.PreviewURL = previewURL
	if portsJSON != "" {
		run.PortsJSON = portsJSON
	}
	if previewURL != "" {
		_ = s.st.UpdateTicketPreview(t.ID, previewURL, run.PortsJSON)
	}
	if ar.alloc != nil && ar.alloc.Slot > 0 {
		if sl, _ := s.st.GetSlot(ar.alloc.Slot); sl != nil && sl.TicketID == t.ID {
			if previewURL != "" {
				sl.PreviewURL = previewURL
				_ = s.st.UpdateSlot(sl)
			}
		}
	}
	// Persist final worker report in the discussion thread.
	msgKind := "result"
	if res == nil {
		msgKind = "report"
	}
	_, _ = s.tickets.AddRoleMessage(t.ID, "worker", finalText, run.ID, msgKind)

	data := map[string]any{"run_id": run.ID, "preview_url": previewURL}
	if res != nil {
		data["result_status"] = res.Status
		data["summary"] = res.Summary
		data["questions"] = res.Questions
	}
	if res != nil && res.Status == "needs_input" {
		run.Status = "completed"
		run.Error = ""
		_ = s.st.UpdateRun(run)
		s.publishRunUpdated(run)
		_, _ = s.tickets.Transition(t.ID, ticket.StatusNeedsInput, "worker", "run_completed", "Worker 完成本轮并请求人工补充信息："+truncateRunes(res.Summary, 180), data)
		return
	}
	if res != nil && res.Status == "failed" {
		run.Status = "failed"
		run.Error = "Worker 报告失败：" + res.Summary
		_ = s.st.UpdateRun(run)
		s.publishRunUpdated(run)
		_, _ = s.tickets.MarkFailed(t.ID, "system", "worker", "Worker 报告失败："+res.Summary, "run_failed", "Worker 报告失败："+truncateRunes(res.Summary, 300))
		return
	}
	// ready_for_acceptance or result parse failure -> awaiting_acceptance (human judges).
	run.Status = "completed"
	run.Error = ""
	_ = s.st.UpdateRun(run)
	s.publishRunUpdated(run)
	if perr != nil {
		_, _ = s.st.AddTicketEvent(t.ID, "result_parse_failed", "Worker 结果块解析失败，已进入待验收，请人工判断："+perr.Error(), "{}", "system")
		data["result_parse_error"] = perr.Error()
	}
	_, terr := s.tickets.Transition(t.ID, ticket.StatusAwaitingAcceptance, "worker", "run_completed", "Worker 完成修复并通过模型核验，等待人工验收", data)
	if terr == nil && s.sm.Get().RuntimeMode == "container" {
		// One-shot cutover: awaiting_acceptance releases the execution slot
		// immediately; worktree/DB/Redis/evidence remain until acceptance cleanup.
		stopErr := error(nil)
		if s.containers != nil {
			stopErr = s.containers.StopExecution(t.ID)
		}
		if stopErr != nil {
			s.logger.Error("进入待验收时停止执行容器失败，暂缓释放执行槽位", "ticket_id", t.ID, "error", stopErr)
			_, _ = s.st.AddTicketEvent(t.ID, "execution_stop_failed", "执行容器停止失败，暂不释放槽位："+stopErr.Error(), "{}", "system")
			if cur, _ := s.st.GetTicket(t.ID); cur != nil {
				s.tickets.PublishTicket(cur)
			}
			return
		}
		if ar.alloc != nil && ar.alloc.Slot > 0 {
			_ = s.st.ReleaseSlot(ar.alloc.Slot)
			_ = s.st.AddLeaseHistory(&store.LeaseHistory{
				Slot: ar.alloc.Slot, TicketID: t.ID, RunID: run.ID, Slug: ar.alloc.Slug, Worktree: ar.alloc.Worktree,
				Branch: ar.alloc.Branch, PreviewPort: ar.alloc.PreviewPort, BackendPort: ar.alloc.BackendPort,
				DBName: ar.alloc.DBName, Action: "execution_released", Detail: "进入待验收，停止执行容器并释放执行槽位",
			})
			if s.bus != nil {
				s.bus.Publish("slot.updated", map[string]any{"reason": "execution_released"})
			}
		}
		if cur, _ := s.st.GetTicket(t.ID); cur != nil {
			s.tickets.PublishTicket(cur)
		}
		s.Wake()
	}
}
