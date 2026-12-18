package gitops

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"bugflow/internal/settings"
)

func osStat(p string) (os.FileInfo, error) { return os.Stat(p) }

func neturlParse(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("预览链接格式非法: %w", err)
	}
	return u, nil
}

var slugRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
var bugSlugRe = regexp.MustCompile(`^bug-[0-9]+-[a-z0-9-]+$`)

// ValidateSlug enforces the allowed slug charset.
func ValidateSlug(slug string) error {
	if !slugRe.MatchString(slug) || len(slug) > 80 {
		return fmt.Errorf("slug %q 非法：只允许小写字母、数字和中划线，且以字母或数字开头", slug)
	}
	return nil
}

// ValidateBugSlug enforces the accepted-bug worktree naming contract:
// bug-<bugID>-<lowercase ascii name>, <=80 chars.
func ValidateBugSlug(slug string) error {
	if err := ValidateSlug(slug); err != nil {
		return err
	}
	if !bugSlugRe.MatchString(slug) {
		return fmt.Errorf("Bug slug %q 非法：必须形如 bug-<bugID>-<小写名称>（只允许小写字母、数字和中划线）", slug)
	}
	return nil
}

// SlugNameFromTitle extracts a lowercase ascii token suitable for the name
// part of bug-<bugID>-<name>. Non-ascii text is ignored; runs of separators are
// folded to single hyphens, and the result is capped to maxLen characters.
// Titles with no usable ascii fall back to "fix".
func SlugNameFromTitle(title string, maxLen int) string {
	if maxLen <= 0 {
		maxLen = 24
	}
	var b strings.Builder
	lastHyphen := true
	for _, r := range strings.ToLower(title) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			lastHyphen = false
		} else if !lastHyphen {
			b.WriteByte('-')
			lastHyphen = true
		}
	}
	name := strings.Trim(b.String(), "-")
	if len(name) > maxLen {
		name = strings.TrimRight(name[:maxLen], "-")
		// Prefer cutting at the last hyphen in the kept range when that still
		// leaves a meaningful prefix (avoids half-tokens like -v in slugs).
		if i := strings.LastIndexByte(name, '-'); i > maxLen/2 && i > 0 {
			name = strings.TrimRight(name[:i], "-")
		}
	}
	if name == "" {
		return "fix"
	}
	return name
}

// Context carries ticket/slot values for template expansion and cleanup.
type Context struct {
	Root        string
	Slug        string
	Branch      string
	Worktree    string
	DBName      string
	BugID       int
	BugTitle    string
	Slot        int
	PreviewPort int
	BackendPort int
	AcceptedBy  string
	AcceptedAt  string
	Evidence    string
	Repo        string
}

// Placeholders builds the template placeholder map.
func (c Context) Placeholders() Placeholders {
	ports := ""
	if c.PreviewPort > 0 {
		ports = fmt.Sprintf("%d,%d", c.PreviewPort, c.BackendPort)
	}
	return Placeholders{
		"root":             c.Root,
		"slug":             c.Slug,
		"slug_underscored": strings.ReplaceAll(c.Slug, "-", "_"),
		"branch":           c.Branch,
		"worktree":         c.Worktree,
		"db":               c.DBName,
		"bug_id":           fmt.Sprintf("%d", c.BugID),
		"bugID":            fmt.Sprintf("%d", c.BugID),
		"bugTitle":         c.BugTitle,
		"bug_title":        c.BugTitle,
		"slot":             fmt.Sprintf("%d", c.Slot),
		"ports":            ports,
		"preview_port":     fmt.Sprintf("%d", c.PreviewPort),
		"backend_port":     fmt.Sprintf("%d", c.BackendPort),
		"acceptedBy":       c.AcceptedBy,
		"acceptedAt":       c.AcceptedAt,
		"evidence":         c.Evidence,
		"repo":             c.Repo,
	}
}

// CreateWorkspace runs the configured worktree creation command. When no
// project-specific command is configured, it uses the built-in generic adapter:
// create one git worktree per configured repo + an isolated MySQL database.
func CreateWorkspace(ctx context.Context, s settings.BusinessSettings, c Context) CmdResult {
	if len(s.CommandTemplates.WorktreeCreate) == 0 {
		return builtinCreateWorkspace(ctx, s, c)
	}
	argv := ExpandTemplate(s.CommandTemplates.WorktreeCreate, c.Placeholders())
	cctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	return RunCommand(cctx, argv, s.ProjectRoot, nil)
}

var safeDBNameRe = regexp.MustCompile(`^[a-zA-Z0-9_]+$`)

func mysqlArgs(s settings.BusinessSettings, sql string) []string {
	host := strings.TrimSpace(s.ContainerDBHost)
	if host == "" {
		host = "127.0.0.1"
	}
	port := s.ContainerDBPort
	if port <= 0 {
		port = 3306
	}
	user := s.ContainerDBUser
	if user == "" {
		user = "root"
	}
	args := []string{"mysql", "--protocol=TCP", "-h", host, "-P", fmt.Sprintf("%d", port), "-u", user, "--default-character-set=utf8mb4"}
	if s.ContainerDBPassword != "" {
		args = append(args, "-p"+s.ContainerDBPassword)
	}
	args = append(args, "-e", sql)
	return args
}

func ensureBuiltinDatabase(ctx context.Context, s settings.BusinessSettings, db string) CmdResult {
	if db == "" {
		return CmdResult{ExitCode: 0}
	}
	if !safeDBNameRe.MatchString(db) || isProtectedDB(db) {
		return CmdResult{ExitCode: 1, Output: "拒绝创建非法或受保护的数据库名: " + db, Err: "数据库名校验失败"}
	}
	cctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	return RunCommand(cctx, mysqlArgs(s, fmt.Sprintf("CREATE DATABASE IF NOT EXISTS `%s` CHARACTER SET utf8mb4 COLLATE utf8mb4_general_ci;", db)), s.ProjectRoot, nil)
}

func dropBuiltinDatabase(ctx context.Context, s settings.BusinessSettings, db string) CmdResult {
	if db == "" || isProtectedDB(db) || !safeDBNameRe.MatchString(db) {
		return CmdResult{ExitCode: 0}
	}
	cctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	return RunCommand(cctx, mysqlArgs(s, fmt.Sprintf("DROP DATABASE IF EXISTS `%s`;", db)), s.ProjectRoot, nil)
}

func repoBaseRef(ctx context.Context, s settings.BusinessSettings, mainRepo string) (string, CmdResult) {
	if r := RunCommand(ctx, []string{"git", "-C", mainRepo, "show-ref", "--verify", "--quiet", "refs/heads/" + s.BaseBranch}, "", nil); r.ExitCode == 0 {
		return s.BaseBranch, r
	}
	remote := s.RemoteName
	if remote == "" {
		remote = "origin"
	}
	ref := remote + "/" + s.BaseBranch
	r := RunCommand(ctx, []string{"git", "-C", mainRepo, "show-ref", "--verify", "--quiet", "refs/remotes/" + ref}, "", nil)
	if r.ExitCode == 0 {
		return ref, r
	}
	return "", r
}

func builtinCreateWorkspace(ctx context.Context, s settings.BusinessSettings, c Context) CmdResult {
	res := CmdResult{ExitCode: 1}
	if strings.TrimSpace(c.Worktree) == "" || strings.TrimSpace(c.Branch) == "" {
		res.Err = "worktree 或 branch 为空"
		return res
	}
	if len(s.ProjectRepos) == 0 {
		res.Err = "项目未配置任何子仓库（project_repos）"
		return res
	}
	var logs []string
	if err := os.MkdirAll(filepath.Dir(c.Worktree), 0o755); err != nil {
		res.Err = "创建 worktree 父目录失败: " + err.Error()
		return res
	}
	created := []string{}
	rollback := func() {
		for _, repo := range created {
			mainRepo := filepath.Join(s.ProjectRoot, repo)
			_ = RunCommand(context.Background(), []string{"git", "-C", mainRepo, "worktree", "remove", "--force", filepath.Join(c.Worktree, repo)}, "", nil)
			_ = RunCommand(context.Background(), []string{"git", "-C", mainRepo, "branch", "-D", c.Branch}, "", nil)
		}
		_ = os.RemoveAll(c.Worktree)
	}
	for _, repo := range s.ProjectRepos {
		mainRepo := filepath.Join(s.ProjectRoot, repo)
		if !isGitDir(mainRepo) {
			res.Err = fmt.Sprintf("主仓库不存在或不是 git 仓库: %s", mainRepo)
			rollback()
			res.Output = strings.Join(logs, "\n")
			return res
		}
		baseRef, br := repoBaseRef(ctx, s, mainRepo)
		if baseRef == "" {
			res.Err = fmt.Sprintf("无法解析基线分支 %s（%s）: %s", s.BaseBranch, repo, br.Output+" "+br.Err)
			rollback()
			res.Output = strings.Join(logs, "\n")
			return res
		}
		wtPath := filepath.Join(c.Worktree, repo)
		args := []string{"git", "-C", mainRepo, "worktree", "add", "-B", c.Branch, wtPath, baseRef}
		r := RunCommand(ctx, args, "", []string{"GIT_TERMINAL_PROMPT=0"})
		logs = append(logs, fmt.Sprintf("%s %s -> %s", repo, c.Branch, baseRef))
		if r.ExitCode != 0 {
			res.Err = fmt.Sprintf("%s worktree 创建失败: %s", repo, r.Output+" "+r.Err)
			rollback()
			res.Output = strings.Join(logs, "\n")
			return res
		}
		// Link preinstalled dependencies from the clean baseline repo when present,
		// so a fresh worktree can build without a network dependency install.
		rootNM := filepath.Join(mainRepo, "node_modules")
		wtNM := filepath.Join(wtPath, "node_modules")
		if st, err := os.Stat(rootNM); err == nil && st.IsDir() {
			if _, err := os.Lstat(wtNM); os.IsNotExist(err) {
				_ = os.Symlink(rootNM, wtNM)
			}
		}
		created = append(created, repo)
	}
	dbRes := ensureBuiltinDatabase(ctx, s, c.DBName)
	if dbRes.ExitCode != 0 {
		res.Err = "创建隔离数据库失败: " + dbRes.Output + " " + dbRes.Err
		rollback()
		res.Output = strings.Join(logs, "\n")
		return res
	}
	if c.DBName != "" {
		logs = append(logs, "隔离数据库就绪: "+c.DBName)
	}
	res.ExitCode = 0
	res.Output = strings.Join(logs, "\n")
	return res
}

func builtinRemoveWorktree(ctx context.Context, s settings.BusinessSettings, worktree string) error {
	if strings.TrimSpace(worktree) == "" {
		return nil
	}
	for _, repo := range s.ProjectRepos {
		mainRepo := filepath.Join(s.ProjectRoot, repo)
		if !isGitDir(mainRepo) {
			continue
		}
		wtPath := filepath.Join(worktree, repo)
		if _, err := os.Stat(wtPath); err == nil {
			r := RunCommand(ctx, []string{"git", "-C", mainRepo, "worktree", "remove", "--force", wtPath}, "", nil)
			if r.ExitCode != 0 {
				// Fall back to filesystem removal + prune; verification below checks final state.
				_ = os.RemoveAll(wtPath)
			}
		}
		_ = RunCommand(ctx, []string{"git", "-C", mainRepo, "worktree", "prune"}, "", nil)
	}
	_ = os.RemoveAll(worktree)
	if _, err := os.Stat(worktree); err == nil {
		return fmt.Errorf("worktree 仍存在: %s", worktree)
	}
	return nil
}

func builtinDeleteBranches(ctx context.Context, s settings.BusinessSettings, branch string) []CleanupStep {
	steps := []CleanupStep{}
	if strings.TrimSpace(branch) == "" {
		return steps
	}
	for _, repo := range s.ProjectRepos {
		mainRepo := filepath.Join(s.ProjectRoot, repo)
		if !isGitDir(mainRepo) {
			continue
		}
		argv := []string{"git", "-C", mainRepo, "branch", "-D", branch}
		r := RunCommand(ctx, argv, "", nil)
		steps = append(steps, CleanupStep{Name: "branch_delete:" + repo, Argv: argv, ExitCode: r.ExitCode, Output: truncateOutput(r.Output, 1000)})
	}
	return steps
}

// RenderTemplate expands placeholders in a plain string.
func RenderTemplate(tpl string, c Context) string {
	out := tpl
	for k, v := range c.Placeholders() {
		out = strings.ReplaceAll(out, "{"+k+"}", v)
	}
	return out
}

// RenderCommitMessage renders the configured commit message template.
func RenderCommitMessage(tpl string, c Context) string {
	return RenderTemplate(tpl, c)
}

// CommitSubjectMatches validates a commit subject against the template.
// Supported placeholders: {bugID} (exact bug id digits), {bugTitle} (non-empty).
func CommitSubjectMatches(tpl, subject string, bugID int, bugTitle string) error {
	r := CommitTemplateRegex(tpl, bugID)
	if r.MatchString(subject) {
		return nil
	}
	expected := strings.ReplaceAll(strings.ReplaceAll(tpl, "{bugID}", fmt.Sprintf("%d", bugID)), "{bugTitle}", bugTitle)
	return fmt.Errorf("提交信息不符合模板：期望形如 %q，实际为 %q", expected, subject)
}

// CommitTemplateRegex compiles the template into an anchored regex.
func CommitTemplateRegex(tpl string, bugID int) *regexp.Regexp {
	var b strings.Builder
	b.WriteString("^")
	rest := tpl
	for {
		i := strings.Index(rest, "{")
		if i < 0 {
			b.WriteString(regexp.QuoteMeta(rest))
			break
		}
		j := strings.Index(rest[i:], "}")
		if j < 0 {
			b.WriteString(regexp.QuoteMeta(rest))
			break
		}
		b.WriteString(regexp.QuoteMeta(rest[:i]))
		key := rest[i+1 : i+j]
		switch key {
		case "bugID", "bug_id":
			b.WriteString(fmt.Sprintf("%d", bugID))
		case "bugTitle", "bug_title":
			b.WriteString(".+")
		default:
			b.WriteString(regexp.QuoteMeta("{" + key + "}"))
		}
		rest = rest[i+j+1:]
	}
	b.WriteString("$")
	re, err := regexp.Compile(b.String())
	if err != nil {
		return regexp.MustCompile(`^$`)
	}
	return re
}

// CleanupStep is one command executed during cleanup.
type CleanupStep struct {
	Name     string   `json:"name"`
	Argv     []string `json:"argv"`
	ExitCode int      `json:"exit_code"`
	Output   string   `json:"output"`
	Skipped  bool     `json:"skipped,omitempty"`
}

// CleanupResult describes the outcome of resource cleanup.
type CleanupResult struct {
	OK       bool          `json:"ok"`
	Steps    []CleanupStep `json:"steps"`
	Warnings []string      `json:"warnings"`
	Error    string        `json:"error,omitempty"`
}

// CleanupWorkspace executes the project adapter cleanup commands and verifies
// that ports are released, the worktree is removed, and the branch is deleted.
// It never releases the slot itself: the lease service does that only on OK.
func CleanupWorkspace(ctx context.Context, s settings.BusinessSettings, c Context, merged bool) CleanupResult {
	res := CleanupResult{Steps: []CleanupStep{}, Warnings: []string{}}
	ph := c.Placeholders()
	runStep := func(name string, tpl []string, ignoreErr bool, ignorePatterns []string) error {
		if len(tpl) == 0 {
			return nil
		}
		argv := ExpandTemplate(tpl, ph)
		cctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		defer cancel()
		r := RunCommand(cctx, argv, s.ProjectRoot, nil)
		st := CleanupStep{Name: name, Argv: argv, ExitCode: r.ExitCode, Output: truncateOutput(r.Output, 4000)}
		res.Steps = append(res.Steps, st)
		if r.ExitCode == 0 {
			return nil
		}
		low := strings.ToLower(r.Output + " " + r.Err)
		for _, p := range ignorePatterns {
			if strings.Contains(low, strings.ToLower(p)) {
				res.Warnings = append(res.Warnings, fmt.Sprintf("%s 忽略可容忍错误: %s", name, r.Err))
				return nil
			}
		}
		if ignoreErr {
			res.Warnings = append(res.Warnings, fmt.Sprintf("%s 失败（已忽略）: %s %s", name, r.Err, truncateOutput(r.Output, 300)))
			return nil
		}
		return fmt.Errorf("%s失败（退出码 %d）: %s", name, r.ExitCode, truncateOutput(r.Output+" "+r.Err, 800))
	}
	// 1. stop preview service (best effort; service may not be running)
	if err := runStep("stop", s.CommandTemplates.WorktreeStop, true, nil); err != nil {
		res.Error = err.Error()
		return res
	}
	if merged && len(s.CommandTemplates.CleanupMerged) > 0 {
		// Project-specific merged cleanup (optional cleanup_merged template)
		// handles DB, service, worktree and branch atomically with evidence.
		if err := runStep("cleanup_merged", s.CommandTemplates.CleanupMerged, false, nil); err != nil {
			res.Error = err.Error()
			return res
		}
	} else {
		// 2. delete isolated database (skip known non-existent database errors)
		if c.DBName != "" && !isProtectedDB(c.DBName) {
			if len(s.CommandTemplates.DBDelete) > 0 {
				if err := runStep("db_delete", s.CommandTemplates.DBDelete, false, []string{"unknown database", "doesn't exist", "does not exist"}); err != nil {
					res.Error = err.Error()
					return res
				}
			} else {
				r := dropBuiltinDatabase(ctx, s, c.DBName)
				res.Steps = append(res.Steps, CleanupStep{Name: "db_delete", Argv: mysqlArgs(s, "DROP DATABASE IF EXISTS `"+c.DBName+"`;"), ExitCode: r.ExitCode, Output: truncateOutput(r.Output, 4000)})
				if r.ExitCode != 0 {
					res.Error = fmt.Sprintf("db_delete失败（退出码 %d）: %s", r.ExitCode, truncateOutput(r.Output+" "+r.Err, 800))
					return res
				}
			}
		}
		// 3. main cleanup command
		if len(s.CommandTemplates.WorktreeCleanup) > 0 {
			if err := runStep("cleanup", s.CommandTemplates.WorktreeCleanup, false, nil); err != nil {
				res.Error = err.Error()
				return res
			}
		} else {
			if err := builtinRemoveWorktree(ctx, s, c.Worktree); err != nil {
				res.Error = err.Error()
				return res
			}
			res.Steps = append(res.Steps, CleanupStep{Name: "cleanup", Argv: []string{"builtin:git-worktree-remove"}, ExitCode: 0, Output: "removed " + c.Worktree})
		}
		// 4. branch deletion per repo
		if len(s.CommandTemplates.BranchDelete) > 0 {
			for _, repo := range s.ProjectRepos {
				mainRepo := s.ProjectRoot + "/" + repo
				st, err := os.Stat(mainRepo)
				if err != nil || !st.IsDir() || !isGitDir(mainRepo) {
					continue
				}
				ph["repo"] = repo
				if err := runStep("branch_delete:"+repo, s.CommandTemplates.BranchDelete, true, []string{"not found", "not a valid", "no such branch"}); err != nil {
					res.Error = err.Error()
					return res
				}
			}
		} else {
			steps := builtinDeleteBranches(ctx, s, c.Branch)
			res.Steps = append(res.Steps, steps...)
			for _, st := range steps {
				if st.ExitCode != 0 && !strings.Contains(strings.ToLower(st.Output), "not found") && !strings.Contains(strings.ToLower(st.Output), "no such branch") {
					res.Error = fmt.Sprintf("%s失败（退出码 %d）: %s", st.Name, st.ExitCode, truncateOutput(st.Output, 800))
					return res
				}
			}
		}
	}
	// 5. verification: ports released
	deadline := time.Now().Add(6 * time.Second)
	for {
		pBusy := c.PreviewPort > 0 && PortInUse(c.PreviewPort)
		bBusy := c.BackendPort > 0 && PortInUse(c.BackendPort)
		if !pBusy && !bBusy {
			break
		}
		if time.Now().After(deadline) {
			var busy []int
			if pBusy {
				busy = append(busy, c.PreviewPort)
			}
			if bBusy {
				busy = append(busy, c.BackendPort)
			}
			res.Error = fmt.Sprintf("清理后端口仍被占用: %v", busy)
			return res
		}
		time.Sleep(300 * time.Millisecond)
	}
	// 6. verification: worktree removed
	if c.Worktree != "" {
		if _, err := os.Stat(c.Worktree); err == nil {
			res.Error = fmt.Sprintf("清理后 worktree 仍然存在: %s", c.Worktree)
			return res
		}
	}
	// 7. verification: branch removed in main repos
	if c.Branch != "" {
		for _, repo := range s.ProjectRepos {
			mainRepo := s.ProjectRoot + "/" + repo
			if !isGitDir(mainRepo) {
				continue
			}
			r := RunCommand(ctx, []string{"git", "-C", mainRepo, "show-ref", "--verify", "--quiet", "refs/heads/" + c.Branch}, "", nil)
			if r.ExitCode == 0 {
				res.Error = fmt.Sprintf("清理后分支仍然存在: %s 中的 %s", repo, c.Branch)
				return res
			}
		}
	}
	res.OK = true
	return res
}

func isProtectedDB(db string) bool {
	switch strings.ToLower(db) {
	case "mysql", "information_schema", "performance_schema", "sys":
		return true
	}
	return false
}

func truncateOutput(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
