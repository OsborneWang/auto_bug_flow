package agent

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// Check is a single verification check result.
type Check struct {
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail"`
}

// ToolAction summarizes one tool invocation for the live activity stream.
type ToolAction struct {
	ToolCallID    string  `json:"tool_call_id"`
	Tool          string  `json:"tool"`
	ArgsSummary   string  `json:"args_summary"`
	IsError       bool    `json:"is_error"`
	ResultSummary string  `json:"result_summary,omitempty"`
	DurationMs    float64 `json:"duration_ms,omitempty"`
	Status        string  `json:"status"` // running | done
}

// AssistantObservation captures model/thinking metadata and text of one
// completed assistant message from the runtime event stream.
type AssistantObservation struct {
	Provider      string `json:"provider"`
	Model         string `json:"model"`
	ResponseModel string `json:"response_model,omitempty"`
	ThinkingLevel string `json:"thinking_level"`
	StopReason    string `json:"stop_reason"`
	ErrorMessage  string `json:"error_message,omitempty"`
	Text          string `json:"text"`
	ToolCalls     int    `json:"tool_calls"`
}

// WorkerResult is the structured final report block requested from workers.
type WorkerResult struct {
	Status     string   `json:"status"`
	Summary    string   `json:"summary"`
	PreviewURL string   `json:"preview_url"`
	Ports      []int    `json:"ports"`
	DBName     string   `json:"db_name"`
	Tests      []string `json:"tests"`
	Questions  []string `json:"questions"`
}

// StreamCallbacks receives live events while parsing the runtime JSONL stream.
type StreamCallbacks struct {
	OnTextDelta     func(delta string)
	OnThinkingDelta func(delta string)
	OnToolStart     func(ToolAction)
	OnToolEnd       func(ToolAction)
	OnAssistant     func(AssistantObservation)
	OnStatus        func(status string)
}

type rawEvent struct {
	Type                    string          `json:"type"`
	Version                 int             `json:"version"`
	ID                      string          `json:"id"`
	Timestamp               string          `json:"timestamp"`
	Cwd                     string          `json:"cwd"`
	Message                 json.RawMessage `json:"message"`
	AssistantMessageEvent   json.RawMessage `json:"assistantMessageEvent"`
	ToolCallID              string          `json:"toolCallId"`
	ToolName                string          `json:"toolName"`
	Args                    json.RawMessage `json:"args"`
	Result                  json.RawMessage `json:"result"`
	IsError                 bool            `json:"isError"`
	DurationMs              float64         `json:"durationMs"`
	ResolvedModelIsFallback *bool           `json:"resolvedModelIsFallback"`
	ModelFallback           *bool           `json:"modelFallback"`
	Level                   string          `json:"level"`
}

type rawMessage struct {
	Role          string          `json:"role"`
	Provider      string          `json:"provider"`
	Model         string          `json:"model"`
	ResponseModel string          `json:"responseModel"`
	ThinkingLevel string          `json:"thinkingLevel"`
	StopReason    string          `json:"stopReason"`
	ErrorMessage  string          `json:"errorMessage"`
	Content       json.RawMessage `json:"content"`
}

type contentBlock struct {
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	Thinking  string          `json:"thinking"`
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

func parseContent(raw json.RawMessage) (text string, toolCalls int) {
	if len(raw) == 0 {
		return "", 0
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s, 0
	}
	var blocks []contentBlock
	if err := json.Unmarshal(raw, &blocks); err != nil {
		return "", 0
	}
	var parts []string
	for _, b := range blocks {
		switch b.Type {
		case "text":
			if b.Text != "" {
				parts = append(parts, b.Text)
			}
		case "toolCall", "tool_call", "tool_use":
			toolCalls++
		}
	}
	return strings.Join(parts, ""), toolCalls
}

func parseObservation(msg rawMessage) AssistantObservation {
	text, tools := parseContent(msg.Content)
	return AssistantObservation{
		Provider:      msg.Provider,
		Model:         msg.Model,
		ResponseModel: msg.ResponseModel,
		ThinkingLevel: msg.ThinkingLevel,
		StopReason:    msg.StopReason,
		ErrorMessage:  msg.ErrorMessage,
		Text:          text,
		ToolCalls:     tools,
	}
}

// StreamParser incrementally parses JSONL runtime events and accumulates the
// data needed for live UI updates, final messages, and verification.
type StreamParser struct {
	cb               StreamCallbacks
	SessionID        string
	ModelChanges     []map[string]string
	ThinkingChanges  []string
	Assistant        []AssistantObservation
	ToolActions      []ToolAction
	FinalText        string
	FallbackDetected bool
	RuntimeErrors    []string
	rawLineCount     int
	liveText         strings.Builder
	toolIndex        map[string]int
}

// NewStreamParser creates a parser with optional callbacks.
func NewStreamParser(cb StreamCallbacks) *StreamParser {
	return &StreamParser{cb: cb, toolIndex: map[string]int{}}
}

// HandleLine processes one JSONL line. Non-JSON lines are ignored.
func (p *StreamParser) HandleLine(line string) {
	line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
	if line == "" {
		return
	}
	var ev rawEvent
	if err := json.Unmarshal([]byte(line), &ev); err != nil {
		return
	}
	p.rawLineCount++
	if ev.ResolvedModelIsFallback != nil && *ev.ResolvedModelIsFallback {
		p.FallbackDetected = true
	}
	if ev.ModelFallback != nil && *ev.ModelFallback {
		p.FallbackDetected = true
	}
	switch ev.Type {
	case "session":
		if ev.ID != "" {
			p.SessionID = ev.ID
		}
	case "model_change":
		// Some runtimes emit model metadata on events; ignore unknown shapes.
	case "thinking_level_changed":
		if ev.Level != "" {
			p.ThinkingChanges = append(p.ThinkingChanges, ev.Level)
		}
	case "message_update":
		p.handleMessageUpdate(ev.AssistantMessageEvent)
	case "message_end":
		var msg rawMessage
		if err := json.Unmarshal(ev.Message, &msg); err == nil && msg.Role == "assistant" {
			obs := parseObservation(msg)
			p.Assistant = append(p.Assistant, obs)
			if obs.Text != "" {
				p.FinalText = obs.Text
				p.liveText.Reset()
				p.liveText.WriteString(obs.Text)
			}
			if obs.StopReason == "error" || obs.StopReason == "aborted" {
				msg := obs.ErrorMessage
				if msg == "" {
					msg = "模型响应失败: " + obs.StopReason
				}
				p.RuntimeErrors = append(p.RuntimeErrors, msg)
			}
			if p.cb.OnAssistant != nil {
				p.cb.OnAssistant(obs)
			}
		}
	case "tool_execution_start":
		act := ToolAction{
			ToolCallID:  ev.ToolCallID,
			Tool:        ev.ToolName,
			ArgsSummary: summarizeArgs(ev.ToolName, ev.Args),
			Status:      "running",
		}
		p.toolIndex[ev.ToolCallID] = len(p.ToolActions)
		p.ToolActions = append(p.ToolActions, act)
		if p.cb.OnToolStart != nil {
			p.cb.OnToolStart(act)
		}
	case "tool_execution_end":
		idx, ok := p.toolIndex[ev.ToolCallID]
		act := ToolAction{ToolCallID: ev.ToolCallID, Tool: ev.ToolName, Status: "done"}
		if ok {
			act = p.ToolActions[idx]
		}
		act.IsError = ev.IsError
		act.DurationMs = ev.DurationMs
		act.ResultSummary = summarizeResult(ev.Result)
		act.Status = "done"
		if ok {
			p.ToolActions[idx] = act
		} else {
			act.ArgsSummary = summarizeArgs(ev.ToolName, ev.Args)
			p.ToolActions = append(p.ToolActions, act)
		}
		if p.cb.OnToolEnd != nil {
			p.cb.OnToolEnd(act)
		}
	case "agent_settled":
		if p.cb.OnStatus != nil {
			p.cb.OnStatus("settled")
		}
	case "agent_end":
		if p.cb.OnStatus != nil {
			p.cb.OnStatus("agent_end")
		}
	case "compaction_start", "compaction_end", "auto_retry_start", "auto_retry_end":
		if p.cb.OnStatus != nil {
			p.cb.OnStatus(ev.Type)
		}
	}
}

func (p *StreamParser) handleMessageUpdate(raw json.RawMessage) {
	if len(raw) == 0 {
		return
	}
	var upd struct {
		Type         string          `json:"type"`
		ContentIndex int             `json:"contentIndex"`
		Delta        string          `json:"delta"`
		Content      string          `json:"content"`
		ID           string          `json:"id"`
		ToolName     string          `json:"toolName"`
		ToolCall     json.RawMessage `json:"toolCall"`
		Error        json.RawMessage `json:"error"`
	}
	if err := json.Unmarshal(raw, &upd); err != nil {
		return
	}
	switch upd.Type {
	case "text_delta":
		p.liveText.WriteString(upd.Delta)
		if p.cb.OnTextDelta != nil && upd.Delta != "" {
			p.cb.OnTextDelta(upd.Delta)
		}
	case "thinking_delta":
		if p.cb.OnThinkingDelta != nil && upd.Delta != "" {
			p.cb.OnThinkingDelta(upd.Delta)
		}
	case "error":
		p.RuntimeErrors = append(p.RuntimeErrors, "模型流式响应错误: "+string(upd.Error))
	}
}

func summarizeArgs(tool string, raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return truncate(string(raw), 240)
	}
	pick := func(keys ...string) string {
		for _, k := range keys {
			if v, ok := m[k]; ok {
				switch t := v.(type) {
				case string:
					if t != "" {
						return truncate(t, 240)
					}
				default:
					b, _ := json.Marshal(v)
					return truncate(string(b), 240)
				}
			}
		}
		return ""
	}
	var s string
	switch tool {
	case "bash", "shell":
		s = pick("command", "cmd")
	case "read", "write", "edit":
		s = pick("path", "file_path", "filePath")
	case "grep":
		s = pick("pattern", "query")
		if path := pick("path"); path != "" {
			s += " @ " + path
		}
	case "find":
		s = pick("pattern", "glob")
		if path := pick("path"); path != "" {
			s += " @ " + path
		}
	case "ls":
		s = pick("path")
	default:
		b, _ := json.Marshal(m)
		s = truncate(string(b), 240)
	}
	return s
}

func summarizeResult(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var r struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := json.Unmarshal(raw, &r); err == nil {
		var parts []string
		for _, c := range r.Content {
			if c.Type == "text" || c.Type == "" {
				if c.Text != "" {
					parts = append(parts, c.Text)
				}
			}
		}
		if len(parts) > 0 {
			return truncate(strings.Join(parts, "\n"), 500)
		}
	}
	return truncate(string(raw), 400)
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

// ---- result block parsing ----

var resultFenceRe = regexp.MustCompile("(?s)```bugflow-result[ \t]*\\r?\\n(.*?)```")

// ParseResultBlock extracts the final ```bugflow-result JSON block.
func ParseResultBlock(text string) (*WorkerResult, error) {
	matches := resultFenceRe.FindAllStringSubmatch(text, -1)
	if len(matches) > 0 {
		body := strings.TrimSpace(matches[len(matches)-1][1])
		res, err := decodeResult(body)
		if err != nil {
			return nil, fmt.Errorf("bugflow-result 代码块解析失败: %w", err)
		}
		return res, nil
	}
	// Tolerant fallback: find the last JSON object containing a status field.
	if res, ok := findLooseJSONResult(text); ok {
		return res, nil
	}
	return nil, errors.New("未找到 bugflow-result 代码块")
}

func decodeResult(body string) (*WorkerResult, error) {
	var res WorkerResult
	if err := json.Unmarshal([]byte(body), &res); err != nil {
		return nil, err
	}
	if err := validateResult(&res); err != nil {
		return nil, err
	}
	if res.Ports == nil {
		res.Ports = []int{}
	}
	if res.Tests == nil {
		res.Tests = []string{}
	}
	if res.Questions == nil {
		res.Questions = []string{}
	}
	return &res, nil
}

func validateResult(res *WorkerResult) error {
	switch res.Status {
	case "ready_for_acceptance", "needs_input", "failed":
	default:
		return fmt.Errorf("status 必须为 ready_for_acceptance|needs_input|failed，实际为 %q", res.Status)
	}
	if strings.TrimSpace(res.Summary) == "" {
		return errors.New("summary 不能为空")
	}
	return nil
}

// findLooseJSONResult scans for the last JSON object that parses as a WorkerResult.
func findLooseJSONResult(text string) (*WorkerResult, bool) {
	// Search from the end for '}' then walk backwards to a matching '{'.
	for end := len(text) - 1; end > 0; end-- {
		if text[end] != '}' {
			continue
		}
		depth := 0
		inStr := false
		esc := false
		for start := end; start >= 0; start-- {
			ch := text[start]
			if inStr {
				if esc {
					esc = false
				} else if ch == '\\' {
					esc = true
				} else if ch == '"' {
					inStr = false
				}
				continue
			}
			switch ch {
			case '"':
				inStr = true
			case '}':
				depth++
			case '{':
				depth--
				if depth == 0 {
					candidate := text[start : end+1]
					if strings.Contains(candidate, `"status"`) && strings.Contains(candidate, `"summary"`) {
						if res, err := decodeResult(candidate); err == nil {
							return res, true
						}
					}
					start = -1
				}
			}
			if start == 0 {
				break
			}
		}
	}
	return nil, false
}
