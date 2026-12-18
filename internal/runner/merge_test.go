package runner

import "testing"

func TestIsMergeConflictError(t *testing.T) {
	cases := []struct {
		msg  string
		want bool
	}{
		{"合并冲突，已安全中止合并（backend）: CONFLICT (content)", true},
		{"推送失败: remote rejected", false},
		{"主仓库基线分支与远端 origin/master 分叉且合并冲突，已安全中止", false},
		{"", false},
	}
	for _, c := range cases {
		if got := isMergeConflictError(c.msg); got != c.want {
			t.Errorf("isMergeConflictError(%q) = %v, want %v", c.msg, got, c.want)
		}
	}
}
