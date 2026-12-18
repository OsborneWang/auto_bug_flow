package gitops

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"bugflow/internal/settings"
)

// CommitInfo is one commit in a worktree branch.
type CommitInfo struct {
	SHA     string `json:"sha"`
	Subject string `json:"subject"`
	Author  string `json:"author"`
	Date    string `json:"date"`
}

// RepoInfo describes the git state of one sub-repository in the worktree.
type RepoInfo struct {
	Repo          string       `json:"repo"`
	WorktreePath  string       `json:"worktree_path"`
	MainRepoPath  string       `json:"main_repo_path"`
	Exists        bool         `json:"exists"`
	IsGit         bool         `json:"is_git"`
	Branch        string       `json:"branch"`
	CurrentBranch string       `json:"current_branch"`
	BaseRef       string       `json:"base_ref"`
	BaseSHA       string       `json:"base_sha"`
	HeadSHA       string       `json:"head_sha"`
	Ahead         int          `json:"ahead"`
	Commits       []CommitInfo `json:"commits"`
	DiffStat      string       `json:"diff_stat"`
	Dirty         bool         `json:"dirty"`
	DirtyFiles    int          `json:"dirty_files"`
	Error         string       `json:"error,omitempty"`
}

func runGit(ctx context.Context, dir string, args ...string) CmdResult {
	argv := append([]string{"git", "-C", dir}, args...)
	cctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	return RunCommand(cctx, argv, "", []string{"GIT_TERMINAL_PROMPT=0"})
}

// CollectRepoInfos inspects every configured sub-repo present in the worktree.
func CollectRepoInfos(ctx context.Context, s settings.BusinessSettings, worktree, branch string) ([]RepoInfo, error) {
	if worktree == "" {
		return nil, fmt.Errorf("worktree 为空")
	}
	out := []RepoInfo{}
	for _, repo := range s.ProjectRepos {
		info := RepoInfo{
			Repo:         repo,
			WorktreePath: worktree + "/" + repo,
			MainRepoPath: s.ProjectRoot + "/" + repo,
			Branch:       branch,
			Commits:      []CommitInfo{},
		}
		st, err := os.Stat(info.WorktreePath)
		if err != nil || !st.IsDir() {
			continue
		}
		info.Exists = true
		if !isGitDir(info.WorktreePath) {
			info.Error = "worktree 子目录不是 git 仓库"
			out = append(out, info)
			continue
		}
		info.IsGit = true
		// Resolve base reference in the main repo.
		baseRef := s.BaseBranch
		r := runGit(ctx, info.MainRepoPath, "rev-parse", "--verify", "refs/heads/"+s.BaseBranch)
		if r.ExitCode != 0 {
			r = runGit(ctx, info.MainRepoPath, "rev-parse", "--verify", "refs/remotes/"+s.RemoteName+"/"+s.BaseBranch)
			baseRef = s.RemoteName + "/" + s.BaseBranch
		}
		if r.ExitCode == 0 {
			info.BaseRef = baseRef
			info.BaseSHA = strings.TrimSpace(r.Output)
		} else {
			info.Error = "无法解析基线分支 " + s.BaseBranch
		}
		// Current branch
		rb := runGit(ctx, info.WorktreePath, "rev-parse", "--abbrev-ref", "HEAD")
		if rb.ExitCode == 0 {
			info.CurrentBranch = strings.TrimSpace(rb.Output)
		}
		rh := runGit(ctx, info.WorktreePath, "rev-parse", "HEAD")
		if rh.ExitCode == 0 {
			info.HeadSHA = strings.TrimSpace(rh.Output)
		}
		rs := runGit(ctx, info.WorktreePath, "status", "--porcelain")
		if rs.ExitCode == 0 && strings.TrimSpace(rs.Output) != "" {
			info.Dirty = true
			info.DirtyFiles = len(strings.Split(strings.TrimSpace(rs.Output), "\n"))
		}
		if info.BaseSHA != "" && info.HeadSHA != "" {
			rc := runGit(ctx, info.WorktreePath, "rev-list", "--count", info.BaseSHA+"..HEAD")
			if rc.ExitCode == 0 {
				fmt.Sscanf(strings.TrimSpace(rc.Output), "%d", &info.Ahead)
			}
			rl := runGit(ctx, info.WorktreePath, "log", "--format=%H%x1f%s%x1f%an%x1f%aI", info.BaseSHA+"..HEAD")
			if rl.ExitCode == 0 {
				for _, line := range strings.Split(strings.TrimSpace(rl.Output), "\n") {
					if strings.TrimSpace(line) == "" {
						continue
					}
					parts := strings.SplitN(line, "\x1f", 4)
					if len(parts) < 4 {
						continue
					}
					info.Commits = append(info.Commits, CommitInfo{SHA: parts[0], Subject: parts[1], Author: parts[2], Date: parts[3]})
				}
			}
			rd := runGit(ctx, info.WorktreePath, "diff", "--stat", info.BaseSHA+"..HEAD")
			if rd.ExitCode == 0 {
				info.DiffStat = strings.TrimSpace(rd.Output)
			}
		}
		if info.Error == "" && info.CurrentBranch != "" && info.CurrentBranch != branch {
			info.Error = fmt.Sprintf("worktree 当前分支为 %s，期望 %s", info.CurrentBranch, branch)
		}
		out = append(out, info)
	}
	if len(out) == 0 {
		return out, fmt.Errorf("worktree 中未找到任何已配置的仓库目录: %s", worktree)
	}
	return out, nil
}

// MergeRepoState records merge/push progress per repository for safe retries.
type MergeRepoState struct {
	Repo       string `json:"repo"`
	Branch     string `json:"branch"`
	BeforeSHA  string `json:"before_sha"`
	AfterSHA   string `json:"after_sha"`
	Merged     bool   `json:"merged"`
	Pushed     bool   `json:"pushed"`
	Skipped    bool   `json:"skipped,omitempty"`
	PushOutput string `json:"push_output,omitempty"`
	Error      string `json:"error,omitempty"`
}

// MergeState is persisted in tickets.merge_state.
type MergeState struct {
	Repos map[string]*MergeRepoState `json:"repos"`
}

// ParseMergeState decodes persisted merge state.
func ParseMergeState(raw string) *MergeState {
	ms := &MergeState{Repos: map[string]*MergeRepoState{}}
	if strings.TrimSpace(raw) == "" {
		return ms
	}
	if err := json.Unmarshal([]byte(raw), ms); err != nil || ms.Repos == nil {
		ms.Repos = map[string]*MergeRepoState{}
	}
	return ms
}

// Encode serializes merge state.
func (m *MergeState) Encode() string {
	b, _ := json.Marshal(m)
	return string(b)
}

// syncBaseWithRemote fetches the remote base branch and brings the local base
// up to date before merging/pushing. Fast-forwards when possible; when local
// unpushed commits (for example a previous merge whose push failed) and remote
// have diverged, safely integrates remote into base or aborts on conflict.
func syncBaseWithRemote(ctx context.Context, mainRepo, remote, base string) error {
	rf := runGit(ctx, mainRepo, "fetch", remote, base)
	if rf.ExitCode != 0 {
		out := strings.TrimSpace(rf.Output + " " + rf.Err)
		return fmt.Errorf("同步远端基线失败（%s %s/%s）: %s", mainRepo, remote, base, truncateOutput(out, 600))
	}
	remoteRef := "refs/remotes/" + remote + "/" + base
	rr := runGit(ctx, mainRepo, "rev-parse", "--verify", remoteRef)
	if rr.ExitCode != 0 {
		// No remote branch yet (initial push); let push create it.
		return nil
	}
	remoteSHA := strings.TrimSpace(rr.Output)
	rh := runGit(ctx, mainRepo, "rev-parse", "HEAD")
	if rh.ExitCode != 0 {
		return fmt.Errorf("无法读取主仓库 HEAD: %s", strings.TrimSpace(rh.Output))
	}
	headSHA := strings.TrimSpace(rh.Output)
	if headSHA == remoteSHA {
		return nil
	}
	// Local base is strictly behind remote: fast-forward.
	if anc := runGit(ctx, mainRepo, "merge-base", "--is-ancestor", "HEAD", remoteRef); anc.ExitCode == 0 {
		rm := runGit(ctx, mainRepo, "merge", "--ff-only", remoteRef)
		if rm.ExitCode != 0 {
			out := strings.TrimSpace(rm.Output + " " + rm.Err)
			return fmt.Errorf("主仓库基线快进到远端 %s/%s 失败: %s", remote, base, truncateOutput(out, 600))
		}
		return nil
	}
	// Local base already contains remote (e.g. retry after local merge but
	// before push): push will publish the local commits.
	if anc := runGit(ctx, mainRepo, "merge-base", "--is-ancestor", remoteRef, "HEAD"); anc.ExitCode == 0 {
		return nil
	}
	// Diverged: integrate remote into local base with a normal merge; abort
	// cleanly if remote changes conflict with local unpushed merge commits.
	msg := fmt.Sprintf("chore: 同步远端基线 %s/%s", remote, base)
	rm := runGit(ctx, mainRepo, "merge", "--no-edit", "-m", msg, remoteRef)
	if rm.ExitCode != 0 {
		out := strings.TrimSpace(rm.Output + " " + rm.Err)
		ab := runGit(ctx, mainRepo, "merge", "--abort")
		conflict := strings.Contains(strings.ToLower(out), "conflict") || strings.Contains(out, "CONFLICT")
		if conflict {
			return fmt.Errorf("主仓库基线分支与远端 %s/%s 分叉且合并冲突，已安全中止；请人工同步主仓库基线后重试（abort: %s）: %s", remote, base, strings.TrimSpace(ab.Output), truncateOutput(out, 800))
		}
		return fmt.Errorf("主仓库基线分支与远端 %s/%s 分叉，同步远端改动失败（已中止）: %s", remote, base, truncateOutput(out, 800))
	}
	return nil
}

// MergeAndPush merges branch into base in the main repo and pushes to remote.
// It is idempotent per repo: already pushed repos are skipped, merged-but-not-
// pushed repos only retry the push. Remote base is fetched and synchronized
// before merging/pushing so a stale main repo does not fail at push time.
// Conflicts are aborted cleanly.
func MergeAndPush(ctx context.Context, s settings.BusinessSettings, repo, branch, commitMessage string, prev *MergeRepoState) *MergeRepoState {
	st := &MergeRepoState{Repo: repo, Branch: branch}
	if prev != nil {
		cp := *prev
		st = &cp
	}
	if st.Repo == "" {
		st.Repo = repo
	}
	if st.Branch == "" {
		st.Branch = branch
	}
	if st.Pushed {
		st.Skipped = true
		return st
	}
	mainRepo := s.ProjectRoot + "/" + repo
	if !isGitDir(mainRepo) {
		st.Error = fmt.Sprintf("主仓库不存在或不是 git 仓库: %s", mainRepo)
		return st
	}
	st.Error = ""
	st.Skipped = false
	// Require clean main workspace and on base branch for merge and push retries.
	rb := runGit(ctx, mainRepo, "rev-parse", "--abbrev-ref", "HEAD")
	if rb.ExitCode != 0 {
		st.Error = "无法读取主仓库当前分支: " + rb.Output
		return st
	}
	cur := strings.TrimSpace(rb.Output)
	if cur != s.BaseBranch {
		st.Error = fmt.Sprintf("主仓库 %s 当前分支为 %s，期望基线分支 %s；请先切换后再验收", repo, cur, s.BaseBranch)
		return st
	}
	rs := runGit(ctx, mainRepo, "status", "--porcelain")
	if rs.ExitCode != 0 {
		st.Error = "无法检查主仓库状态: " + rs.Output
		return st
	}
	if strings.TrimSpace(rs.Output) != "" {
		st.Error = fmt.Sprintf("主仓库 %s 存在未提交改动，拒绝合并", repo)
		return st
	}
	if err := syncBaseWithRemote(ctx, mainRepo, s.RemoteName, s.BaseBranch); err != nil {
		st.Error = err.Error()
		return st
	}
	// A previous merge may have been recorded, but if the feature branch has
	// since gained commits not contained in base (e.g. Worker conflict fix),
	// re-open the merge step so those commits are included.
	if st.Merged {
		if rv := runGit(ctx, mainRepo, "rev-parse", "--verify", "refs/heads/"+branch); rv.ExitCode == 0 {
			if anc := runGit(ctx, mainRepo, "merge-base", "--is-ancestor", branch, "HEAD"); anc.ExitCode != 0 {
				if rh := runGit(ctx, mainRepo, "rev-parse", "HEAD"); rh.ExitCode == 0 {
					st.BeforeSHA = strings.TrimSpace(rh.Output)
				}
				st.Merged = false
			}
		}
	}
	if !st.Merged {
		rh := runGit(ctx, mainRepo, "rev-parse", "HEAD")
		if rh.ExitCode != 0 {
			st.Error = "无法读取主仓库 HEAD"
			return st
		}
		st.BeforeSHA = strings.TrimSpace(rh.Output)
		// Verify branch exists and is not the same as base.
		rv := runGit(ctx, mainRepo, "rev-parse", "--verify", "refs/heads/"+branch)
		if rv.ExitCode != 0 {
			st.Error = fmt.Sprintf("主仓库 %s 中找不到分支 %s", repo, branch)
			return st
		}
		rm := runGit(ctx, mainRepo, "merge", "--no-ff", branch, "-m", commitMessage)
		if rm.ExitCode != 0 {
			out := strings.TrimSpace(rm.Output + " " + rm.Err)
			// Safely abort any in-progress merge/conflict.
			ab := runGit(ctx, mainRepo, "merge", "--abort")
			conflict := strings.Contains(strings.ToLower(out), "conflict") || strings.Contains(out, "CONFLICT")
			if conflict {
				st.Error = fmt.Sprintf("合并冲突，已安全中止合并（%s）: %s", repo, truncateOutput(out, 1000))
			} else {
				st.Error = fmt.Sprintf("合并失败（%s）: %s（abort: %s）", repo, truncateOutput(out, 1000), ab.Output)
			}
			return st
		}
		st.Merged = true
	}
	// Refresh AfterSHA: push-only retries may have integrated remote commits.
	if ra := runGit(ctx, mainRepo, "rev-parse", "HEAD"); ra.ExitCode == 0 {
		st.AfterSHA = strings.TrimSpace(ra.Output)
	}
	// Push
	rp := runGit(ctx, mainRepo, "push", s.RemoteName, s.BaseBranch)
	st.PushOutput = truncateOutput(strings.TrimSpace(rp.Output+" "+rp.Err), 2000)
	if rp.ExitCode != 0 {
		st.Error = fmt.Sprintf("推送失败（%s -> %s/%s）: %s", repo, s.RemoteName, s.BaseBranch, truncateOutput(rp.Output+" "+rp.Err, 1200))
		return st
	}
	st.Pushed = true
	st.PushOutput = truncateOutput(strings.TrimSpace(rp.Output), 2000)
	return st
}

// LatestCommitSubject returns the tip commit subject for a repo worktree.
func LatestCommitSubject(info RepoInfo) string {
	if len(info.Commits) == 0 {
		return ""
	}
	return info.Commits[0].Subject // git log returns newest first
}
