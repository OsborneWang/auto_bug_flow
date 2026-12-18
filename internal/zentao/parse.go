package zentao

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"html"
	"regexp"
	"strconv"
	"strings"
)

var (
	rowRe        = regexp.MustCompile(`(?s)<tr[^>]*data-id=['"](\d+)['"][^>]*>(.*?)</tr>`)
	titleRe      = regexp.MustCompile(`(?s)class=['"]c-title[^'"]*['"][^>]*title=['"]([^'"]*)['"]`)
	titleAltRe   = regexp.MustCompile(`(?s)class=['"]c-title[^'"]*['"][^>]*>(.*?)</td>`)
	priRe        = regexp.MustCompile(`label-pri-(\d)`)
	sevRe        = regexp.MustCompile(`data-severity=['"](\d)['"]`)
	statusRe     = regexp.MustCompile(`status-bug\s+status-(\w+)`)
	statusTextRe = regexp.MustCompile(`(?s)<td class=['"]c-status[^'"]*['"][^>]*>(.*?)</td>`)
	confirmedRe  = regexp.MustCompile(`(?s)<td class=['"]c-confirmed[^'"]*['"][^>]*>(.*?)</td>`)
	openedByRe   = regexp.MustCompile(`(?s)<td class=['"]c-openedBy['"][^>]*>(.*?)</td>`)
	openedDateRe = regexp.MustCompile(`(?s)<td class=['"]c-openedDate['"][^>]*>(.*?)</td>`)
	deadlineRe   = regexp.MustCompile(`(?s)<td class=['"]c-deadline['"][^>]*>(.*?)</td>`)
	assignedRe   = regexp.MustCompile(`(?s)<td class=['"]c-assignedTo[^'"]*['"][^>]*>(.*?)</td>`)
	pagerRe      = regexp.MustCompile(`recTotal=(\d+)&(?:amp;)?recPerPage=(\d+)`)
	tagRe        = regexp.MustCompile(`(?s)<[^>]+>`)
	wsRe         = regexp.MustCompile(`\s+`)
)

func stripTags(s string) string {
	s = tagRe.ReplaceAllString(s, " ")
	s = html.UnescapeString(s)
	return strings.TrimSpace(wsRe.ReplaceAllString(s, " "))
}

func atoiDefault(s string, def int) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return def
	}
	return n
}

// ParseBugList parses server-rendered <tr data-id='...'> rows.
func ParseBugList(pageHTML, baseURL string) []BugSummary {
	return parseBugList(pageHTML, baseURL)
}

func parseBugList(pageHTML, baseURL string) []BugSummary {
	out := []BugSummary{}
	rows := rowRe.FindAllStringSubmatch(pageHTML, -1)
	for _, m := range rows {
		id, err := strconv.Atoi(m[1])
		if err != nil || id <= 0 {
			continue
		}
		row := m[2]
		b := BugSummary{ID: id}
		b.Title = html.UnescapeString(firstSubmatch(titleRe, row))
		if b.Title == "" {
			b.Title = stripTags(firstSubmatch(titleAltRe, row))
		}
		b.Priority = atoiDefault(firstSubmatch(priRe, row), 3)
		b.Severity = atoiDefault(firstSubmatch(sevRe, row), 3)
		b.Status = firstSubmatch(statusRe, row)
		if b.Status == "" {
			b.Status = "unknown"
		}
		b.StatusText = stripTags(firstSubmatch(statusTextRe, row))
		b.Confirmed = stripTags(firstSubmatch(confirmedRe, row))
		b.OpenedBy = stripTags(firstSubmatch(openedByRe, row))
		b.OpenedDate = stripTags(firstSubmatch(openedDateRe, row))
		b.Deadline = stripTags(firstSubmatch(deadlineRe, row))
		if b.Deadline == "0000-00-00" {
			b.Deadline = ""
		}
		b.AssignedTo = stripTags(firstSubmatch(assignedRe, row))
		b.URL = fmt.Sprintf("%s/index.php?m=bug&f=view&bugID=%d", strings.TrimRight(baseURL, "/"), id)
		out = append(out, b)
	}
	return out
}

func firstSubmatch(re *regexp.Regexp, s string) string {
	m := re.FindStringSubmatch(s)
	if len(m) > 1 {
		return m[1]
	}
	return ""
}

func parsePager(pageHTML string) (int, int) {
	m := pagerRe.FindStringSubmatch(pageHTML)
	if len(m) < 3 {
		return 0, 0
	}
	total, _ := strconv.Atoi(m[1])
	per, _ := strconv.Atoi(m[2])
	return total, per
}

func dedupeSummaries(in []BugSummary) []BugSummary {
	seen := map[int]bool{}
	out := make([]BugSummary, 0, len(in))
	for _, b := range in {
		if seen[b.ID] {
			continue
		}
		seen[b.ID] = true
		out = append(out, b)
	}
	return out
}

// ---- detail parsing ----

var (
	pageTitleTextRe = regexp.MustCompile(`(?s)<div class="page-title">.*?<span class="text"[^>]*title="([^"]*)"`)
	basicInfoRe     = regexp.MustCompile(`(?s)<div class=['"]tab-pane active['"] id=['"]legendBasicInfo['"]>(.*?)</table>`)
	trRe            = regexp.MustCompile(`(?s)<tr[^>]*>(.*?)</tr>`)
	thRe            = regexp.MustCompile(`(?s)<th[^>]*>(.*?)</th>`)
	tdRe            = regexp.MustCompile(`(?s)<td[^>]*>(.*?)</td>`)
	detailBlockRe   = regexp.MustCompile(`(?s)<div class="detail">\s*<div class="detail-title">([^<]*)</div>\s*<div class="detail-content[^"]*">(.*?)</div>\s*</div>`)
	historyListRe   = regexp.MustCompile(`(?s)<ol class=['"]histories-list['"]>(.*?)</ol>`)
	historyLiRe     = regexp.MustCompile(`(?s)<li[^>]*>(.*?)</li>`)
	imgSrcRe        = regexp.MustCompile(`(?s)<img[^>]*src=['"]([^'"]+)['"][^>]*>`)
	linkRe          = regexp.MustCompile(`(?s)<a[^>]*href=['"]([^'"]+)['"][^>]*>(.*?)</a>`)
	stepTitleRe     = regexp.MustCompile(`(?s)<p class="stepTitle">(.*?)</p>`)
	strongRe        = regexp.MustCompile(`(?s)<(?:strong|b)>(.*?)</(?:strong|b)>`)
	codeRe          = regexp.MustCompile(`(?s)<code>(.*?)</code>`)
	brRe            = regexp.MustCompile(`(?i)<br\s*/?>`)
	pRe             = regexp.MustCompile(`(?is)<p[^>]*>(.*?)</p>`)
	liRe            = regexp.MustCompile(`(?is)<li[^>]*>(.*?)</li>`)
	divRe           = regexp.MustCompile(`(?is)</?div[^>]*>`)
	tagAnyRe        = regexp.MustCompile(`(?s)<[^>]+>`)
)

// ParseBugDetail extracts metadata, description and history from a ZenTao 12
// bug detail page. It is tolerant: missing sections produce warnings, not errors.
func ParseBugDetail(pageHTML, baseURL string, bugID int) (*BugDetail, error) {
	if strings.TrimSpace(pageHTML) == "" {
		return nil, fmt.Errorf("详情页为空")
	}
	d := &BugDetail{ID: bugID, BasicInfo: map[string]string{}, History: []string{}}
	d.Title = html.UnescapeString(firstSubmatch(pageTitleTextRe, pageHTML))
	// Basic info table
	if m := basicInfoRe.FindStringSubmatch(pageHTML); len(m) > 1 {
		for _, row := range trRe.FindAllStringSubmatch(m[1], -1) {
			th := stripTags(firstSubmatch(thRe, row[1]))
			tdRaw := firstSubmatch(tdRe, row[1])
			td := stripTags(tdRaw)
			if th != "" {
				d.BasicInfo[th] = td
			}
			switch th {
			case "严重程度":
				if v := firstSubmatch(sevRe, tdRaw); v != "" {
					d.Severity = atoiDefault(v, d.Severity)
				} else if n := atoiDefault(td, 0); n > 0 {
					d.Severity = n
				}
			case "优先级":
				if v := firstSubmatch(priRe, tdRaw); v != "" {
					d.Priority = atoiDefault(v, d.Priority)
				} else if n := atoiDefault(td, 0); n > 0 {
					d.Priority = n
				}
			case "Bug状态":
				if v := firstSubmatch(statusRe, tdRaw); v != "" {
					d.Status = v
				}
			case "是否确认":
				d.BasicInfo["是否确认"] = td
			case "当前指派":
				d.BasicInfo["当前指派"] = td
				// "alice 于 2026-12-10 15:04:45"
				if idx := strings.Index(td, "于"); idx > 0 {
					d.AssignedTo = strings.TrimSpace(td[:idx])
				} else {
					d.AssignedTo = td
				}
			case "截止日期":
				if td != "0000-00-00" {
					d.Deadline = td
				}
			case "所属模块", "Bug类型", "Bug环境", "所属产品":
				// captured in BasicInfo
			}
		}
	} else {
		d.Warnings = append(d.Warnings, "未能定位详情页基本信息区域")
	}
	if d.Priority == 0 {
		d.Priority = 3
	}
	if d.Severity == 0 {
		d.Severity = 3
	}
	// Description block
	var descParts []string
	var rawDesc string
	for _, m := range detailBlockRe.FindAllStringSubmatch(pageHTML, -1) {
		title := strings.TrimSpace(html.UnescapeString(m[1]))
		contentHTML := m[2]
		md := htmlToMarkdown(contentHTML, strings.TrimRight(baseURL, "/"))
		if strings.TrimSpace(md) == "" {
			continue
		}
		if title != "" {
			descParts = append(descParts, "### "+title+"\n\n"+md)
		} else {
			descParts = append(descParts, md)
		}
		rawText := stripTags(contentHTML)
		if rawDesc != "" {
			rawDesc += "\n"
		}
		rawDesc += rawText
	}
	if len(descParts) == 0 {
		d.Warnings = append(d.Warnings, "未能提取重现步骤描述")
	}
	d.Description = strings.TrimSpace(strings.Join(descParts, "\n\n"))
	// History
	if m := historyListRe.FindStringSubmatch(pageHTML); len(m) > 1 {
		for _, li := range historyLiRe.FindAllStringSubmatch(m[1], -1) {
			t := stripTags(li[1])
			if t != "" {
				d.History = append(d.History, t)
			}
		}
	}
	var raw strings.Builder
	raw.WriteString("标题: " + d.Title + "\n")
	if len(d.BasicInfo) > 0 {
		raw.WriteString("基本信息:\n")
		for _, k := range orderedBasicKeys {
			if v, ok := d.BasicInfo[k]; ok && v != "" {
				raw.WriteString(fmt.Sprintf("- %s: %s\n", k, v))
			}
		}
	}
	if rawDesc != "" {
		raw.WriteString("描述原文:\n" + rawDesc + "\n")
	}
	if len(d.History) > 0 {
		raw.WriteString("流转历史:\n")
		for _, h := range d.History {
			raw.WriteString("- " + h + "\n")
		}
	}
	d.RawText = raw.String()
	d.ContentHash = hashDetail(d)
	return d, nil
}

var orderedBasicKeys = []string{"所属产品", "所属模块", "所属计划", "Bug类型", "Bug环境", "严重程度", "优先级", "Bug状态", "是否确认", "当前指派", "截止日期"}

func hashDetail(d *BugDetail) string {
	h := sha256.New()
	for _, part := range []string{
		d.Title,
		strconv.Itoa(d.Priority),
		strconv.Itoa(d.Severity),
		d.Status,
		d.AssignedTo,
		d.Description,
		d.RawText,
	} {
		h.Write([]byte(part))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}

// htmlToMarkdown converts the small subset of HTML used by ZenTao descriptions
// into clean Markdown.
func htmlToMarkdown(in, baseURL string) string {
	s := in
	// images (async image links carry fileID; keep absolute URL)
	s = imgSrcRe.ReplaceAllStringFunc(s, func(tag string) string {
		m := imgSrcRe.FindStringSubmatch(tag)
		if len(m) < 2 {
			return ""
		}
		src := html.UnescapeString(m[1])
		if strings.HasPrefix(src, "/") {
			src = baseURL + src
		}
		return "\n\n![禅道图片](" + src + ")\n\n"
	})
	// links
	s = linkRe.ReplaceAllString(s, "$2")
	// step titles
	s = stepTitleRe.ReplaceAllString(s, "\n\n**$1**\n\n")
	// inline styles
	s = strongRe.ReplaceAllString(s, "**$1**")
	s = codeRe.ReplaceAllString(s, "`$1`")
	// lists
	s = liRe.ReplaceAllString(s, "\n- $1")
	// paragraphs & breaks
	s = brRe.ReplaceAllString(s, "\n")
	s = pRe.ReplaceAllString(s, "$1\n\n")
	s = divRe.ReplaceAllString(s, "\n")
	// strip remaining tags
	s = tagAnyRe.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	// collapse spaces within lines, keep newlines
	lines := strings.Split(s, "\n")
	out := make([]string, 0, len(lines))
	blank := 0
	for _, ln := range lines {
		ln = strings.TrimSpace(strings.ReplaceAll(ln, "\u00a0", " "))
		if ln == "" {
			blank++
			if blank <= 2 {
				out = append(out, "")
			}
			continue
		}
		blank = 0
		out = append(out, ln)
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

// HashFields computes the change-detection hash for a ticket.
func HashFields(title string, priority, severity int, status, assignedTo, description string) string {
	h := sha256.New()
	for _, part := range []string{title, strconv.Itoa(priority), strconv.Itoa(severity), status, assignedTo, description} {
		h.Write([]byte(part))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}
