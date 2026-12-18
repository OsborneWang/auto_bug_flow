// Package zentao implements the read-only ZenTao 12 client used by BugFlow.
// It only logs in, fetches the assigned bug list, and fetches bug detail pages.
// It never writes to ZenTao.
package zentao

import (
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Credentials holds the ZenTao account/password read from the 600 credential file.
type Credentials struct {
	Account  string
	Password string
}

// LoadCredentials reads a two-line credential file (line 1 account, line 2 password).
// The password is never logged or included in returned errors.
func LoadCredentials(path string) (*Credentials, error) {
	if path == "" {
		return nil, errors.New("未配置禅道凭据文件路径")
	}
	st, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("无法读取禅道凭据文件 %s: %w", path, err)
	}
	if st.Mode().Perm()&0o077 != 0 {
		return nil, fmt.Errorf("禅道凭据文件 %s 权限过宽（%o），请设置为 600", path, st.Mode().Perm())
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("无法读取禅道凭据文件 %s: %w", path, err)
	}
	lines := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
	account := strings.TrimSpace(firstLine(lines, 0))
	password := strings.TrimSpace(firstLine(lines, 1))
	if account == "" || password == "" {
		return nil, fmt.Errorf("禅道凭据文件 %s 内容为空或格式错误（需要第 1 行账号、第 2 行密码）", path)
	}
	// Detect template placeholder content.
	placeholder := func(s string) bool {
		low := strings.ToLower(s)
		if strings.Contains(s, "账号") || strings.Contains(s, "密码") {
			return true
		}
		if strings.HasPrefix(low, "<") && strings.HasSuffix(low, ">") {
			return true
		}
		if strings.Contains(low, "your_") || strings.Contains(low, "password") && strings.Contains(low, "here") {
			return true
		}
		return false
	}
	if placeholder(account) || placeholder(password) {
		return nil, fmt.Errorf("禅道凭据文件 %s 仍是模板占位内容，请写入真实账号与密码（权限 600）", path)
	}
	return &Credentials{Account: account, Password: password}, nil
}

func firstLine(lines []string, idx int) string {
	if idx < len(lines) {
		return lines[idx]
	}
	return ""
}

// BugSummary is a row from the assigned-to-me bug list.
type BugSummary struct {
	ID         int    `json:"id"`
	Title      string `json:"title"`
	Priority   int    `json:"priority"`
	Severity   int    `json:"severity"`
	Status     string `json:"status"`
	StatusText string `json:"status_text"`
	Confirmed  string `json:"confirmed"`
	OpenedBy   string `json:"opened_by"`
	OpenedDate string `json:"opened_date"`
	Deadline   string `json:"deadline"`
	AssignedTo string `json:"assigned_to"`
	URL        string `json:"url"`
}

// BugDetail is the parsed view of a bug detail page.
type BugDetail struct {
	ID          int               `json:"id"`
	Title       string            `json:"title"`
	Priority    int               `json:"priority"`
	Severity    int               `json:"severity"`
	Status      string            `json:"status"`
	AssignedTo  string            `json:"assigned_to"`
	OpenedBy    string            `json:"opened_by"`
	OpenedDate  string            `json:"opened_date"`
	Deadline    string            `json:"deadline"`
	Description string            `json:"description_md"`
	RawText     string            `json:"raw_text"`
	BasicInfo   map[string]string `json:"basic_info"`
	History     []string          `json:"history"`
	ContentHash string            `json:"content_hash"`
	Warnings    []string          `json:"warnings"`
}

// Client is a cookie-backed ZenTao HTTP client with explicit no-proxy transport.
type Client struct {
	baseURL      string
	http         *http.Client
	mu           sync.Mutex
	loggedIn     bool
	cookieHeader string
	timeout      time.Duration
}

// NewClient creates a client for baseURL (e.g. http://zentao.example.com).
func NewClient(baseURL string, timeout time.Duration) *Client {
	if timeout <= 0 {
		timeout = 25 * time.Second
	}
	jar, _ := cookiejar.New(nil)
	tr := &http.Transport{
		Proxy:                 nil, // explicitly bypass all HTTP proxies
		DisableKeepAlives:     false,
		MaxIdleConns:          4,
		IdleConnTimeout:       60 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: timeout,
	}
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		timeout: timeout,
		http: &http.Client{
			Transport: tr,
			Jar:       jar,
			Timeout:   timeout,
		},
	}
}

var verifyRandRe = regexp.MustCompile(`name=['"]verifyRand['"][^>]*value=['"]([0-9]+)['"]|value=['"]([0-9]+)['"][^>]*name=['"]verifyRand['"]`)

// SetCookieHeader configures direct Cookie-header authentication (platform
// managed cookie mode). When set, login form authentication is not used.
func (c *Client) SetCookieHeader(raw string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.cookieHeader = NormalizeCookie(raw)
}

func (c *Client) hasCookieAuth() bool {
	return strings.TrimSpace(c.cookieHeader) != ""
}

func (c *Client) applyCookie(req *http.Request) {
	if c.cookieHeader != "" {
		req.Header.Set("Cookie", c.cookieHeader)
	}
}

// Login authenticates via form POST using md5(md5(password)+verifyRand).
func (c *Client) Login(cred *Credentials) error {
	if cred == nil {
		return errors.New("禅道凭据为空")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.loginLocked(cred)
}

func (c *Client) loginLocked(cred *Credentials) error {
	loginURL := c.baseURL + "/index.php?m=user&f=login"
	resp, err := c.http.Get(loginURL)
	if err != nil {
		return fmt.Errorf("请求禅道登录页失败: %w", err)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	resp.Body.Close()
	if err != nil {
		return fmt.Errorf("读取禅道登录页失败: %w", err)
	}
	if resp.StatusCode != 200 {
		return fmt.Errorf("请求禅道登录页返回 HTTP %d", resp.StatusCode)
	}
	verifyRand := ""
	if m := verifyRandRe.FindSubmatch(body); m != nil {
		if len(m[1]) > 0 {
			verifyRand = string(m[1])
		} else {
			verifyRand = string(m[2])
		}
	}
	if verifyRand == "" {
		return errors.New("禅道登录页缺少 verifyRand（页面结构可能已变更）")
	}
	h1 := md5.Sum([]byte(cred.Password))
	h2 := md5.Sum([]byte(hex.EncodeToString(h1[:]) + verifyRand))
	payload := url.Values{}
	payload.Set("account", cred.Account)
	payload.Set("password", hex.EncodeToString(h2[:]))
	payload.Set("verifyRand", verifyRand)
	payload.Set("referer", "/")
	payload.Set("keepLogin[]", "on")
	postResp, err := c.http.PostForm(loginURL, payload)
	if err != nil {
		return fmt.Errorf("提交禅道登录请求失败: %w", err)
	}
	pbody, err := io.ReadAll(io.LimitReader(postResp.Body, 1<<20))
	postResp.Body.Close()
	if err != nil {
		return fmt.Errorf("读取禅道登录响应失败: %w", err)
	}
	text := string(pbody)
	if strings.Contains(text, "self.location='/'") || strings.Contains(text, `self.location="/"`) || strings.Contains(text, "self.location='/index.php") {
		c.loggedIn = true
		return nil
	}
	detail := "响应未包含登录成功跳转"
	if strings.Contains(text, "alert") {
		detail = "账号或密码不正确，或登录被拒绝"
	}
	return fmt.Errorf("禅道登录失败：%s", detail)
}

func (c *Client) ensureLogin(cred *Credentials, relogin bool) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cookieHeader != "" {
		return nil
	}
	if c.loggedIn && !relogin {
		return nil
	}
	if cred == nil {
		return errors.New("未配置禅道认证信息（Cookie 模式）")
	}
	return c.loginLocked(cred)
}

// FetchAssignedBugs fetches all pages of the assigntome bug list for a product.
func (c *Client) FetchAssignedBugs(cred *Credentials, productID int, assignedHint string) ([]BugSummary, error) {
	return c.fetchAssignedBugs(cred, productID, assignedHint, true)
}

func (c *Client) fetchAssignedBugs(cred *Credentials, productID int, assignedHint string, allowRetry bool) ([]BugSummary, error) {
	if err := c.ensureLogin(cred, false); err != nil {
		return nil, err
	}
	baseList := c.baseURL + "/index.php?m=bug&f=browse&productid=" + fmt.Sprintf("%d", productID) + "&branch=0&browseType=assigntome"
	body, err := c.getPage(baseList)
	if err != nil {
		return nil, err
	}
	if isLoginPage(body) {
		if c.hasCookieAuth() {
			return nil, errors.New("禅道 Cookie 已失效或权限不足，请更新 Cookie")
		}
		if allowRetry {
			if err := c.Login(cred); err != nil {
				return nil, err
			}
			return c.fetchAssignedBugs(cred, productID, assignedHint, false)
		}
		return nil, errors.New("禅道会话已失效且重新登录后仍被跳转登录页")
	}
	recTotal, recPerPage := parsePager(body)
	summaries := parseBugList(body, c.baseURL)
	if recTotal > 0 && recPerPage > 0 {
		pages := (recTotal + recPerPage - 1) / recPerPage
		for p := 2; p <= pages && p <= 200; p++ {
			u := fmt.Sprintf("%s/index.php?m=bug&f=browse&productid=%d&branch=0&browseType=assigntome&recTotal=%d&recPerPage=%d&pageID=%d",
				c.baseURL, productID, recTotal, recPerPage, p)
			pageBody, err := c.getPage(u)
			if err != nil {
				return summaries, fmt.Errorf("抓取第 %d 页失败: %w", p, err)
			}
			if isLoginPage(pageBody) {
				if c.hasCookieAuth() {
					return nil, errors.New("禅道 Cookie 已失效或权限不足，请更新 Cookie")
				}
				if allowRetry {
					if err := c.Login(cred); err != nil {
						return nil, err
					}
					return c.fetchAssignedBugs(cred, productID, assignedHint, false)
				}
				return nil, errors.New("抓取分页时会话失效")
			}
			summaries = append(summaries, parseBugList(pageBody, c.baseURL)...)
		}
	}
	return dedupeSummaries(summaries), nil
}

func (c *Client) getPage(u string) (string, error) {
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "bugflow/1.0")
	c.mu.Lock()
	c.applyCookie(req)
	c.mu.Unlock()
	resp, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("请求 %s 失败: %w", redactURL(u), err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return "", err
	}
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("请求禅道返回 HTTP %d", resp.StatusCode)
	}
	return string(body), nil
}

func redactURL(u string) string {
	if i := strings.Index(u, "?"); i > 0 {
		return u[:i]
	}
	return u
}

func isLoginPage(body string) bool {
	if strings.Contains(body, "m=user&f=login") && strings.Contains(body, "verifyRand") {
		return true
	}
	return false
}

// FetchBugDetail fetches and parses a bug detail page.
func (c *Client) FetchBugDetail(cred *Credentials, bugID int) (*BugDetail, error) {
	return c.fetchBugDetail(cred, bugID, true)
}

func (c *Client) fetchBugDetail(cred *Credentials, bugID int, allowRetry bool) (*BugDetail, error) {
	if err := c.ensureLogin(cred, false); err != nil {
		return nil, err
	}
	u := fmt.Sprintf("%s/index.php?m=bug&f=view&bugID=%d", c.baseURL, bugID)
	body, err := c.getPage(u)
	if err != nil {
		return nil, err
	}
	if isLoginPage(body) {
		if c.hasCookieAuth() {
			return nil, errors.New("禅道 Cookie 已失效或权限不足，请更新 Cookie")
		}
		if allowRetry {
			if err := c.Login(cred); err != nil {
				return nil, err
			}
			return c.fetchBugDetail(cred, bugID, false)
		}
		return nil, errors.New("会话失效，重新登录后仍无法访问 Bug 详情")
	}
	d, err := ParseBugDetail(body, c.baseURL, bugID)
	if err != nil {
		return nil, err
	}
	return d, nil
}
