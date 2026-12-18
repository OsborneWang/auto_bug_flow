// Package gitops implements LAN preview host detection, project adapter
// commands, git inspection/merge/push, and cleanup verification.
package gitops

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"os/exec"
	"strings"
	"time"

	"bugflow/internal/settings"
)

// Placeholders maps template placeholder names (without braces) to values.
type Placeholders map[string]string

// ExpandTemplate replaces {key} placeholders in argv templates. No shell is
// ever invoked; each template element remains exactly one argv element.
func ExpandTemplate(tpl []string, ph Placeholders) []string {
	out := make([]string, 0, len(tpl))
	for _, a := range tpl {
		s := a
		for k, v := range ph {
			s = strings.ReplaceAll(s, "{"+k+"}", v)
		}
		out = append(out, s)
	}
	return out
}

// previewHostCandidate is an IPv4 candidate scored for automatic LAN preview
// host selection.
type previewHostCandidate struct {
	IP           string
	Private      bool
	Virtual      bool
	PointToPoint bool
	DefaultRoute bool
	HasMAC       bool
}

// isVirtualPreviewInterface reports whether an interface name is typically a
// tunnel/bridge/container/virtual interface that should not be chosen as the
// default LAN preview host when a physical LAN interface is available.
// Note: Linux bridge names like br0 are often the real LAN uplink and are not
// matched; Docker-style names use the "br-" prefix.
func isVirtualPreviewInterface(name string) bool {
	n := strings.ToLower(strings.TrimSpace(name))
	if n == "" {
		return false
	}
	prefixes := []string{
		"tun", "tap", "tailscale", "wg", "utun", "zt", "ppp", "sit", "gre",
		"ip6tnl", "vxlan", "dummy",
		"docker", "veth", "virbr", "vmnet", "cni", "flannel", "kube", "podman",
		"br-", "lxcbr", "lxdbr", "incusbr", "calico", "cilium", "ovs",
	}
	for _, pfx := range prefixes {
		if strings.HasPrefix(n, pfx) {
			return true
		}
	}
	return false
}

// defaultRouteIPv4 asks the kernel which local IPv4 address would be used for
// a default route. UDP connect performs no network I/O but resolves routing.
func defaultRouteIPv4() string {
	conn, err := net.DialTimeout("udp4", "1.1.1.1:80", time.Second)
	if err != nil {
		return ""
	}
	defer conn.Close()
	if a, ok := conn.LocalAddr().(*net.UDPAddr); ok && a.IP != nil {
		if ip4 := a.IP.To4(); ip4 != nil {
			return ip4.String()
		}
	}
	return ""
}

// choosePreviewHost scores candidates so the real LAN interface/default-route
// source wins over VPN tunnels, Tailscale, libvirt/docker bridges, etc.
func choosePreviewHost(cands []previewHostCandidate) string {
	best := ""
	bestScore := -1
	for _, c := range cands {
		score := 10
		if c.Private {
			score += 10
		}
		if c.Virtual {
			score -= 40
		} else {
			score += 70
		}
		if !c.PointToPoint {
			score += 5
		}
		if c.HasMAC {
			score += 1
		}
		if c.DefaultRoute {
			if c.Virtual {
				score += 15
			} else {
				score += 120
			}
		}
		if score > bestScore {
			bestScore = score
			best = c.IP
		}
	}
	return best
}

// ResolvePreviewHost determines the LAN IPv4 address used for preview links.
func ResolvePreviewHost(s settings.BusinessSettings) (string, error) {
	if host := strings.TrimSpace(s.PreviewHost); host != "" {
		if err := settings.ValidatePreviewHost(host); err != nil {
			return "", fmt.Errorf("预览主机配置非法: %w", err)
		}
		return host, nil
	}
	ifaceName := strings.TrimSpace(s.PreviewInterface)
	ifaces, err := net.Interfaces()
	if err != nil {
		return "", fmt.Errorf("枚举网卡失败: %w", err)
	}
	defaultIP := ""
	if ifaceName == "" {
		defaultIP = defaultRouteIPv4()
	}
	cands := []previewHostCandidate{}
	fallback := []previewHostCandidate{}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		if ifaceName != "" && iface.Name != ifaceName {
			continue
		}
		virtual := isVirtualPreviewInterface(iface.Name) || iface.Flags&net.FlagPointToPoint != 0
		p2p := iface.Flags&net.FlagPointToPoint != 0
		hasMAC := len(iface.HardwareAddr) > 0
		addrs, aerr := iface.Addrs()
		if aerr != nil {
			continue
		}
		for _, addr := range addrs {
			ipNet, ok := addr.(*net.IPNet)
			if !ok {
				continue
			}
			ip4 := ipNet.IP.To4()
			if ip4 == nil || ip4.IsLoopback() || ip4.IsLinkLocalUnicast() {
				continue
			}
			ipStr := ip4.String()
			c := previewHostCandidate{
				IP:           ipStr,
				Private:      ip4.IsPrivate(),
				Virtual:      virtual,
				PointToPoint: p2p,
				DefaultRoute: defaultIP != "" && ipStr == defaultIP,
				HasMAC:       hasMAC,
			}
			if virtual && ifaceName == "" {
				fallback = append(fallback, c)
			} else {
				cands = append(cands, c)
			}
		}
	}
	if host := choosePreviewHost(cands); host != "" {
		return host, nil
	}
	if host := choosePreviewHost(fallback); host != "" {
		return host, nil
	}
	return "", errors.New("未找到可用的局域网 IPv4 地址；请在设置中配置预览主机")
}

// PreviewURL builds an http preview URL for host:port.
func PreviewURL(host string, port int) (string, error) {
	if err := settings.ValidatePreviewHost(host); err != nil {
		return "", err
	}
	return fmt.Sprintf("http://%s:%d", host, port), nil
}

// ValidatePreviewURL ensures a worker-provided preview URL is not loopback.
func ValidatePreviewURL(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return errors.New("空预览链接")
	}
	if !strings.HasPrefix(raw, "http://") && !strings.HasPrefix(raw, "https://") {
		return errors.New("预览链接必须以 http:// 或 https:// 开头")
	}
	u, err := neturlParse(raw)
	if err != nil {
		return err
	}
	host := u.Hostname()
	if host == "" {
		return errors.New("预览链接缺少主机")
	}
	return settings.ValidatePreviewHost(host)
}

// PortInUse performs a real listening check on the port without lingering
// bindings: TCP dial probes loopback, `ss -ltn` inspects the kernel listen
// table, and only when ss is unavailable does it fall back to a bind probe.
func PortInUse(port int) bool {
	if port <= 0 || port > 65535 {
		return true
	}
	for _, addr := range []string{fmt.Sprintf("127.0.0.1:%d", port), fmt.Sprintf("[::1]:%d", port)} {
		conn, err := net.DialTimeout("tcp", addr, 150*time.Millisecond)
		if err == nil {
			conn.Close()
			return true
		}
	}
	if out, err := exec.Command("ss", "-ltnH", fmt.Sprintf("sport = :%d", port)).Output(); err == nil {
		return strings.TrimSpace(string(out)) != ""
	}
	ln, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
	if err != nil {
		return true
	}
	ln.Close()
	return false
}

// CmdResult captures an external command invocation.
type CmdResult struct {
	Argv     []string `json:"argv"`
	ExitCode int      `json:"exit_code"`
	Output   string   `json:"output"`
	Err      string   `json:"err,omitempty"`
}

type limitedBuffer struct {
	buf bytes.Buffer
	max int
}

func (l *limitedBuffer) Write(p []byte) (int, error) {
	remain := l.max - l.buf.Len()
	if remain > 0 {
		if len(p) > remain {
			l.buf.Write(p[:remain])
		} else {
			l.buf.Write(p)
		}
	}
	return len(p), nil
}

// RunCommand executes argv directly (no shell) with a context timeout.
func RunCommand(ctx context.Context, argv []string, dir string, env []string) CmdResult {
	res := CmdResult{Argv: argv, ExitCode: -1}
	if len(argv) == 0 {
		res.Err = "命令为空"
		return res
	}
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	if dir != "" {
		cmd.Dir = dir
	}
	if len(env) > 0 {
		cmd.Env = append(cmd.Environ(), env...)
	}
	out := &limitedBuffer{max: 128 * 1024}
	cmd.Stdout = out
	cmd.Stderr = out
	err := cmd.Run()
	res.Output = strings.TrimSpace(out.buf.String())
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			res.ExitCode = ee.ExitCode()
			res.Err = fmt.Sprintf("退出码 %d", ee.ExitCode())
		} else {
			res.ExitCode = -1
			res.Err = err.Error()
		}
		return res
	}
	res.ExitCode = 0
	return res
}

func isGitDir(path string) bool {
	// .git can be a directory (normal repo) or a file (linked worktree).
	_, err := exec.LookPath("git")
	if err != nil {
		return false
	}
	if fi, err := osStat(path + "/.git"); err == nil {
		return fi != nil
	}
	return false
}
